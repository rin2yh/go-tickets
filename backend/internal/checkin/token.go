package checkin

import (
	"net/http"

	"github.com/rin2yh/go-tickets/x/http"
)

// TokenHandler issues QR check-in tokens to participants (Public) and resolves
// scanned tokens to registrations (Admin).
type TokenHandler struct{}

// Issue handles POST /api/check-in-token.
func (h *TokenHandler) Issue(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteError(w, http.StatusNotImplemented, "not_implemented")
}

// Resolve handles POST /api/admin/events/{id}/check-in-tokens/resolve.
func (h *TokenHandler) Resolve(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteError(w, http.StatusNotImplemented, "not_implemented")
}
