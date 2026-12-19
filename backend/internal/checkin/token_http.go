package checkin

import (
	"errors"
	"log"
	"net/http"

	httpx "github.com/rin2yh/go-tickets/x/http"
)

// TokenHandler issues QR check-in tokens to participants (Public) and resolves
// scanned tokens to registrations (Admin). Admin needs no key.
type TokenHandler struct {
	tokens SQLTokens
	key    *Key
}

func NewTokenHandler(tokens SQLTokens, key *Key) *TokenHandler {
	return &TokenHandler{tokens: tokens, key: key}
}

// Issue handles POST /api/check-in-token.
func (h *TokenHandler) Issue(w http.ResponseWriter, r *http.Request) {
	var input struct {
		TicketTypeID int64 `json:"ticket_type_id"`
	}
	if !decodeJSON(w, r, &input) || input.TicketTypeID <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	token, err := h.tokens.Issue(r.Context(), httpx.UserID(r), input.TicketTypeID, h.key)
	switch {
	case err == nil:
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"token": token})
	case errors.Is(err, ErrKeyVersionReused):
		log.Printf("QR check-in tokens unavailable: version %q is already recorded with a different key; register the new key under a new version name", h.key.Version)
		httpx.WriteError(w, http.StatusServiceUnavailable, ErrKeysUnavailable.Error())
	case errors.Is(err, ErrKeysUnavailable):
		httpx.WriteError(w, http.StatusServiceUnavailable, ErrKeysUnavailable.Error())
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, ErrNotFound.Error())
	case errors.Is(err, ErrEventEnded):
		httpx.WriteError(w, http.StatusConflict, ErrEventEnded.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "database_error")
	}
}

// Resolve handles POST /api/admin/events/{id}/check-in-tokens/resolve. It only looks
// the registration up; checking in is a separate request.
func (h *TokenHandler) Resolve(w http.ResponseWriter, r *http.Request) {
	eventID, ok := pathID(w, r, "id", "invalid_event_id")
	if !ok {
		return
	}
	var input struct {
		Token string `json:"token"`
	}
	if !decodeJSON(w, r, &input) {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	result, err := h.tokens.Resolve(r.Context(), eventID, input.Token)
	switch {
	case err == nil:
		httpx.WriteJSON(w, http.StatusOK, result)
	case errors.Is(err, ErrTokenNotFound):
		httpx.WriteError(w, http.StatusNotFound, ErrTokenNotFound.Error())
	case errors.Is(err, ErrTokenOtherEvent), errors.Is(err, ErrNotActive), errors.Is(err, ErrEventEnded):
		httpx.WriteError(w, http.StatusConflict, err.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "database_error")
	}
}
