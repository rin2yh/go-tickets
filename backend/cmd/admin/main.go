//go:build js && wasm

package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/rin2yh/go-tickets/internal/auth"
	"github.com/rin2yh/go-tickets/internal/checkin"
	"github.com/rin2yh/go-tickets/internal/event"
	"github.com/rin2yh/go-tickets/internal/ticket"
	"github.com/syumai/workers-go"
	"github.com/syumai/workers-go/cloudflare"
	"github.com/syumai/workers-go/cloudflare/d1"
	"github.com/syumai/workers-go/cloudflare/fetch"
)

func main() {
	connector, err := d1.OpenConnector("DB")
	if err != nil {
		log.Fatal(err)
	}
	db := sql.OpenDB(connector)
	client := fetch.NewClient().HTTPClient(fetch.RedirectModeFollow)
	client.Timeout = 5 * time.Second
	authenticator, err := auth.New(
		cloudflare.Getenv("CLERK_SECRET_KEY"),
		strings.Split(cloudflare.Getenv("CLERK_AUTHORIZED_PARTIES"), ","),
		client,
		"",
	)
	if err != nil {
		log.Fatal(err)
	}
	handler := ticket.NewHandler(ticket.SQLQuery{DB: db}, ticket.SQLCommand{DB: db}, auth.UserID, nil)
	events := event.NewHandler(event.SQLQuery{DB: db}, event.SQLCommand{DB: db})
	checkIns := checkin.NewHandler(checkin.SQLQuery{DB: db}, checkin.SQLCommand{DB: db}, auth.UserID)
	adminOnly := auth.AdminOnly(auth.UserID, func(ctx context.Context, userID string) (bool, error) { return auth.IsAdmin(ctx, db, userID) })
	tokens := checkin.NewTokenHandler(checkin.SQLTokens{DB: db}, nil, auth.UserID)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", handler.Health)
	mux.Handle("GET /api/auth/config", handler.AuthConfig(cloudflare.Getenv("CLERK_PUBLISHABLE_KEY")))
	mux.Handle("GET /api/admin/events", adminOnly(http.HandlerFunc(events.AdminEvents)))
	mux.Handle("GET /api/admin/events/{id}", adminOnly(http.HandlerFunc(events.AdminEvent)))
	mux.Handle("GET /api/admin/events/{id}/registrations", adminOnly(http.HandlerFunc(handler.AdminRegistrations)))
	mux.Handle("GET /api/ticket-types/{id}/status", adminOnly(http.HandlerFunc(handler.TicketTypeStatus)))
	mux.Handle("POST /api/events", adminOnly(http.HandlerFunc(events.CreateEvent)))
	mux.Handle("PUT /api/events/{id}", adminOnly(http.HandlerFunc(events.UpdateEvent)))
	mux.Handle("POST /api/events/{id}/ticket-types", adminOnly(http.HandlerFunc(handler.CreateTicketType)))
	mux.Handle("PUT /api/ticket-types/{id}", adminOnly(http.HandlerFunc(handler.UpdateTicketType)))
	mux.Handle("DELETE /api/events/{id}", adminOnly(http.HandlerFunc(events.DeleteEvent)))
	mux.Handle("DELETE /api/ticket-types/{id}", adminOnly(http.HandlerFunc(handler.DeleteTicketType)))
	mux.Handle("GET /api/admin/events/{id}/check-ins", adminOnly(http.HandlerFunc(checkIns.Attendees)))
	mux.Handle("PUT /api/admin/events/{id}/registrations/{registrationId}/check-in", adminOnly(http.HandlerFunc(checkIns.CheckIn)))
	mux.Handle("DELETE /api/admin/events/{id}/registrations/{registrationId}/check-in", adminOnly(http.HandlerFunc(checkIns.Undo)))
	mux.Handle("POST /api/admin/events/{id}/check-in-tokens/resolve", adminOnly(http.HandlerFunc(tokens.Resolve)))
	workers.Serve(authenticator.Wrap(mux))
}
