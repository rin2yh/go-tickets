package ticket

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rin2yh/go-tickets/x/http"
)

type Handler struct {
	queries             Query
	commands            Command
	authenticatedUserID func(*http.Request) string
	profiles            ParticipantProfile
}

type ParticipantProfile interface {
	Name(context.Context, string) (string, error)
}

func NewHandler(queries Query, commands Command, authenticatedUserID func(*http.Request) string, profiles ParticipantProfile) *Handler {
	return &Handler{queries: queries, commands: commands, authenticatedUserID: authenticatedUserID, profiles: profiles}
}

func (h *Handler) Health(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) AuthConfig(publishableKey string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"publishableKey": publishableKey})
	}
}

func (h *Handler) Registrations(w http.ResponseWriter, r *http.Request) {
	userID := h.authenticatedUserID(r)
	registrations, err := h.queries.Registrations(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "database_error")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, registrations)
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var input struct {
		TicketTypeID int64 `json:"ticket_type_id"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.TicketTypeID <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	userID := h.authenticatedUserID(r)
	if h.profiles == nil {
		httpx.WriteError(w, http.StatusBadGateway, "profile_unavailable")
		return
	}
	name, err := h.profiles.Name(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadGateway, "profile_unavailable")
		return
	}
	if name == "" {
		httpx.WriteError(w, http.StatusForbidden, "participant_name_required")
		return
	}
	err = h.commands.Register(r.Context(), input.TicketTypeID, userID)
	switch {
	case err == nil:
		httpx.WriteJSON(w, http.StatusCreated, map[string]string{"status": "registered"})
	case errors.Is(err, ErrTicketTypeNotFound):
		httpx.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrSoldOut), errors.Is(err, ErrDuplicate), errors.Is(err, ErrUnpublished), errors.Is(err, ErrRegistrationNotStarted), errors.Is(err, ErrRegistrationEnded), errors.Is(err, ErrEventEnded):
		httpx.WriteJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "database_error")
	}
}

func (h *Handler) CancelRegistration(w http.ResponseWriter, r *http.Request) {
	var input struct {
		TicketTypeID int64 `json:"ticket_type_id"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.TicketTypeID <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	err := h.commands.Cancel(r.Context(), input.TicketTypeID, h.authenticatedUserID(r))
	switch {
	case err == nil:
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
	case errors.Is(err, ErrNotFound):
		httpx.WriteJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrCheckedIn):
		httpx.WriteJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "database_error")
	}
}

func (h *Handler) TicketTypeStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", "invalid_ticket_type_id")
	if !ok {
		return
	}
	status, err := h.queries.Status(r.Context(), id)
	switch {
	case err == nil:
		httpx.WriteJSON(w, http.StatusOK, status)
	case errors.Is(err, sql.ErrNoRows):
		httpx.WriteError(w, http.StatusNotFound, "not_found")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "database_error")
	}
}

func (h *Handler) AdminRegistrations(w http.ResponseWriter, r *http.Request) {
	eventID, ok := pathID(w, r, "id", "invalid_event_id")
	if !ok {
		return
	}
	page := 1
	if raw := r.URL.Query().Get("page"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_page")
			return
		}
		page = value
	}
	result, err := h.queries.AdminRegistrations(r.Context(), eventID, r.URL.Query().Get("status"), r.URL.Query().Get("ticket"), page)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "database_error")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) CreateTicketType(w http.ResponseWriter, r *http.Request) {
	eventID, ok := pathID(w, r, "id", "invalid_event_id")
	if !ok {
		return
	}
	var input struct {
		Name                 string  `json:"name"`
		Capacity             int64   `json:"capacity"`
		RegistrationStartsAt *string `json:"registration_starts_at"`
		RegistrationEndsAt   *string `json:"registration_ends_at"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	name := strings.TrimSpace(input.Name)
	if code := ticketTypeInputError(name, input.Capacity, input.RegistrationStartsAt, input.RegistrationEndsAt); code != "" {
		httpx.WriteError(w, http.StatusBadRequest, code)
		return
	}
	id, err := h.commands.CreateTicketType(r.Context(), eventID, TicketTypeInput{Name: name, Capacity: input.Capacity, RegistrationStartsAt: input.RegistrationStartsAt, RegistrationEndsAt: input.RegistrationEndsAt})
	if err != nil {
		writeAdminMutationResult(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]int64{"id": id})
}

func (h *Handler) UpdateTicketType(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", "invalid_ticket_type_id")
	if !ok {
		return
	}
	var input struct {
		Name                 string  `json:"name"`
		Capacity             int64   `json:"capacity"`
		RegistrationStartsAt *string `json:"registration_starts_at"`
		RegistrationEndsAt   *string `json:"registration_ends_at"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	name := strings.TrimSpace(input.Name)
	if code := ticketTypeInputError(name, input.Capacity, input.RegistrationStartsAt, input.RegistrationEndsAt); code != "" {
		httpx.WriteError(w, http.StatusBadRequest, code)
		return
	}
	writeAdminMutationResult(w, h.commands.UpdateTicketType(r.Context(), id, TicketTypeInput{Name: name, Capacity: input.Capacity, RegistrationStartsAt: input.RegistrationStartsAt, RegistrationEndsAt: input.RegistrationEndsAt}))
}

func (h *Handler) DeleteTicketType(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id", "invalid_ticket_type_id")
	if !ok {
		return
	}
	err := h.commands.DeleteTicketType(r.Context(), id)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ErrTicketTypeNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, ErrHasRegistrations), errors.Is(err, ErrLastTicketOfPublished):
		httpx.WriteError(w, http.StatusConflict, err.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "database_error")
	}
}

func pathID(w http.ResponseWriter, r *http.Request, key, errorCode string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(key), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, errorCode)
		return 0, false
	}
	return id, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(dst); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	return true
}

// ticketTypeInputError は、誤った項目が分かるエラーコードを返す。入力が正しければ空文字を返す。
func ticketTypeInputError(name string, capacity int64, start, end *string) string {
	switch {
	case !validName(name):
		return "invalid_ticket_name"
	case capacity < 0:
		return "invalid_capacity"
	case !validTimestamp(start) || !validTimestamp(end):
		return "invalid_registration_datetime"
	case invalidRange(start, end):
		return "invalid_registration_period"
	default:
		return ""
	}
}

func validName(name string) bool { return name != "" && utf8.RuneCountInString(name) <= 200 }
func validTimestamp(value *string) bool {
	if value == nil {
		return true
	}
	_, err := time.Parse(time.RFC3339, *value)
	return err == nil && strings.HasSuffix(*value, "Z")
}
func invalidRange(start, end *string) bool {
	if start == nil || end == nil {
		return false
	}
	startTime, startErr := time.Parse(time.RFC3339Nano, *start)
	endTime, endErr := time.Parse(time.RFC3339Nano, *end)
	return startErr != nil || endErr != nil || !startTime.Before(endTime)
}

func writeAdminMutationResult(w http.ResponseWriter, err error) {
	if err == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "updated"})
		return
	}
	if errors.Is(err, ErrNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "not_found")
		return
	}
	if strings.Contains(err.Error(), "CHECK constraint failed") {
		httpx.WriteError(w, http.StatusConflict, "capacity_below_reserved_or_invalid_event")
		return
	}
	if strings.Contains(err.Error(), "invalid_registration_period") {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_registration_period")
		return
	}
	if strings.Contains(err.Error(), "FOREIGN KEY constraint failed") {
		httpx.WriteError(w, http.StatusNotFound, "event_not_found")
		return
	}
	httpx.WriteError(w, http.StatusInternalServerError, "database_error")
}
