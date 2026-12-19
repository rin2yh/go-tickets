package profile

import (
	"encoding/json"
	"net/http"
	"strings"

	httpx "github.com/rin2yh/go-tickets/x/http"
)

type Handler struct {
	store *Store
}

func NewHandler(store *Store) *Handler {
	return &Handler{store: store}
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	name, err := h.store.Name(r.Context(), httpx.UserID(r))
	if err != nil {
		httpx.WriteError(w, http.StatusBadGateway, "profile_unavailable")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"name": name})
}

func (h *Handler) Save(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len([]rune(name)) > 100 {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_name")
		return
	}
	if err := h.store.Save(r.Context(), httpx.UserID(r), name); err != nil {
		httpx.WriteError(w, http.StatusBadGateway, "profile_unavailable")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"name": name})
}
