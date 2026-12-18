//go:build js && wasm

package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	clerkuser "github.com/clerk/clerk-sdk-go/v2/user"
	"github.com/rin2yh/go-tickets/internal/auth"
	"github.com/rin2yh/go-tickets/internal/checkin"
	"github.com/rin2yh/go-tickets/internal/event"
	"github.com/rin2yh/go-tickets/internal/profile"
	"github.com/rin2yh/go-tickets/internal/ticket"
	"github.com/syumai/workers-go"
	"github.com/syumai/workers-go/cloudflare"
	"github.com/syumai/workers-go/cloudflare/cron"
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
	clerkSecret := cloudflare.Getenv("CLERK_SECRET_KEY")
	clerkUsers := clerkuser.NewClient(&clerk.ClientConfig{BackendConfig: clerk.BackendConfig{Key: &clerkSecret, HTTPClient: client}})
	profiles := profile.NewStore(clerkUsers, db)
	handler := ticket.NewHandler(ticket.SQLQuery{DB: db}, ticket.SQLCommand{DB: db}, auth.UserID, profiles)
	profileHandler := profile.Handler{Store: profiles, UserID: auth.UserID}
	events := event.NewHandler(event.SQLQuery{DB: db}, event.SQLCommand{DB: db})
	key := checkInTokenKey(cloudflare.Getenv("CHECK_IN_TOKEN_KEY"), cloudflare.Getenv("CHECK_IN_TOKEN_KEYS"))
	tokens := checkin.NewTokenHandler(checkin.SQLTokens{DB: db}, key, auth.UserID)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", handler.Health)
	mux.Handle("GET /api/auth/config", handler.AuthConfig(cloudflare.Getenv("CLERK_PUBLISHABLE_KEY")))
	mux.HandleFunc("GET /api/events", events.Events)
	mux.HandleFunc("GET /api/events/{id}", events.Event)
	protected := auth.Authenticated(auth.UserID)
	mux.Handle("GET /api/registrations", protected(http.HandlerFunc(handler.Registrations)))
	mux.Handle("GET /api/profile", protected(http.HandlerFunc(profileHandler.Get)))
	mux.Handle("PUT /api/profile", protected(http.HandlerFunc(profileHandler.Save)))
	mux.Handle("POST /api/registrations", protected(http.HandlerFunc(handler.Register)))
	mux.Handle("POST /api/registrations/cancel", protected(http.HandlerFunc(handler.CancelRegistration)))
	mux.Handle("POST /api/check-in-token", protected(http.HandlerFunc(tokens.Issue)))
	cron.ScheduleTaskNonBlock(func(ctx context.Context) error {
		deleteRetiredTokens(ctx, checkin.SQLTokens{DB: db}, key)
		return nil
	})
	workers.Serve(authenticator.Wrap(mux))
}

// deleteRetiredTokens runs from the daily Cron Trigger. It only logs counts and
// version names, never tokens or keys, and never returns an error: workers-go
// panics on a failed task.
func deleteRetiredTokens(ctx context.Context, tokens checkin.SQLTokens, key *checkin.Key) {
	cleanup, err := tokens.DeleteRetired(ctx, key)
	switch {
	case errors.Is(err, checkin.ErrKeyVersionReused):
		log.Printf("retired check-in tokens: skipped because version %q is already recorded with a different key; register the new key under a new version name", key.Version)
	case errors.Is(err, checkin.ErrKeysUnavailable):
		log.Print("retired check-in tokens: skipped because the key is unavailable")
	case err != nil:
		log.Printf("retired check-in tokens: %v", err)
	case cleanup.RetainedUntil != "":
		log.Printf("retired check-in tokens: kept until %s UTC, 30 days after version %q was first recorded", cleanup.RetainedUntil, key.Version)
	case cleanup.Postponed:
		log.Print("retired check-in tokens: postponed because an event is in progress or starts within two days")
	default:
		log.Printf("retired check-in tokens: deleted %d rows", cleanup.Deleted)
	}
}
