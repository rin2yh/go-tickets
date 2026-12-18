package checkin

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rin2yh/go-tickets/x/http"
)

const maxSearchLength = 100

type Handler struct {
	queries             Query
	commands            Command
	authenticatedUserID func(*http.Request) string
}

func NewHandler(queries Query, commands Command, authenticatedUserID func(*http.Request) string) *Handler {
	return &Handler{queries: queries, commands: commands, authenticatedUserID: authenticatedUserID}
}

func (h *Handler) Attendees(w http.ResponseWriter, r *http.Request) {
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
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) > maxSearchLength {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_query")
		return
	}
	result, err := h.queries.Attendees(r.Context(), eventID, q, page)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "database_error")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) CheckIn(w http.ResponseWriter, r *http.Request) {
	eventID, registrationID, ok := pathIDs(w, r)
	if !ok {
		return
	}
	// The body is optional so clients that predate QR check-in keep working.
	var input struct {
		Method string `json:"method"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil && !errors.Is(err, io.EOF) {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	method := input.Method
	if method == "" {
		method = MethodName
	}
	if method != MethodName && method != MethodQR {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_method")
		return
	}
	result, err := h.commands.CheckIn(r.Context(), eventID, registrationID, h.authenticatedUserID(r), method)
	if err != nil {
		writeCommandError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) Undo(w http.ResponseWriter, r *http.Request) {
	eventID, registrationID, ok := pathIDs(w, r)
	if !ok {
		return
	}
	if err := h.commands.Undo(r.Context(), eventID, registrationID); err != nil {
		writeCommandError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"registration_id": registrationID, "checked_in_at": nil})
}

func writeCommandError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, ErrNotFound.Error())
	case errors.Is(err, ErrNotActive):
		httpx.WriteError(w, http.StatusConflict, ErrNotActive.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "database_error")
	}
}

func pathIDs(w http.ResponseWriter, r *http.Request) (int64, int64, bool) {
	eventID, ok := pathID(w, r, "id", "invalid_event_id")
	if !ok {
		return 0, 0, false
	}
	registrationID, ok := pathID(w, r, "registrationId", "invalid_registration_id")
	return eventID, registrationID, ok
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
	return json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(dst) == nil
}
