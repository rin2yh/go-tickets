package main

import (
	"net/http"

	httpx "github.com/rin2yh/go-tickets/x/http"
)

// health は、Worker が動いていることを示す。
func health(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
