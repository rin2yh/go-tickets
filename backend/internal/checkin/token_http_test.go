package checkin_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rin2yh/go-tickets/internal/auth"
	"github.com/rin2yh/go-tickets/internal/checkin"
	"github.com/rin2yh/go-tickets/x/test"
)

func TestResolveHandlerRejectsAnInvalidBody(t *testing.T) {
	db := tokenDB(t, "")
	status, body := post(tokenMux(db, nil), "/api/admin/events/1/check-in-tokens/resolve", "admin", `{`)
	if status != http.StatusBadRequest || body["error"] != "invalid_request" {
		t.Fatalf("response = %d %v; want 400 invalid_request", status, body)
	}
}

func tokenMux(db *sql.DB, key *checkin.Key) *http.ServeMux {
	h := checkin.NewTokenHandler(checkin.SQLTokens{DB: db}, key)
	adminOnly := auth.AdminOnly(db)
	mux := http.NewServeMux()
	mux.Handle("POST /api/check-in-token", auth.Authenticated(http.HandlerFunc(h.Issue)))
	mux.Handle("POST /api/admin/events/{id}/check-in-tokens/resolve", adminOnly(http.HandlerFunc(h.Resolve)))
	return mux
}

func post(mux http.Handler, path, user, body string) (int, map[string]any) {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, asUser(r, user))
	var decoded map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &decoded)
	return w.Code, decoded
}

func TestIssueHandler(t *testing.T) {
	type input struct {
		user, body string
		key        *checkin.Key
		setup      string
	}
	type want struct {
		status int
		error  string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("issues a token", input{"user", `{"ticket_type_id":12}`, testKey("k1"), ""}, want{http.StatusOK, ""}),
		testx.NewCase("invalid key", input{"user", `{"ticket_type_id":12}`, nil, ""}, want{http.StatusServiceUnavailable, "check_in_token_unavailable"}),
		testx.NewCase("new key under a recorded version", input{"user", `{"ticket_type_id":12}`, &checkin.Key{Version: "k0", Secret: testKey("k1").Secret}, recordK0}, want{http.StatusServiceUnavailable, "check_in_token_unavailable"}),
		testx.NewCase("another user's registration", input{"stranger", `{"ticket_type_id":12}`, testKey("k1"), ""}, want{http.StatusNotFound, "registration_not_found"}),
		testx.NewCase("cancelled registration", input{"other", `{"ticket_type_id":11}`, testKey("k1"), ""}, want{http.StatusNotFound, "registration_not_found"}),
		testx.NewCase("ended event", input{"user", `{"ticket_type_id":12}`, testKey("k1"), endEvent1}, want{http.StatusConflict, "event_ended"}),
		testx.NewCase("missing ticket type id", input{"user", `{}`, testKey("k1"), ""}, want{http.StatusBadRequest, "invalid_request"}),
		testx.NewCase("negative ticket type id", input{"user", `{"ticket_type_id":-1}`, testKey("k1"), ""}, want{http.StatusBadRequest, "invalid_request"}),
		testx.NewCase("smallest valid ticket type id", input{"user", `{"ticket_type_id":1}`, testKey("k1"), ""}, want{http.StatusNotFound, "registration_not_found"}),
		testx.NewCase("database failure", input{"user", `{"ticket_type_id":12}`, testKey("k1"), `ALTER TABLE events RENAME TO events_gone`}, want{http.StatusInternalServerError, "database_error"}),
		testx.NewCase("invalid body", input{"user", `{`, testKey("k1"), ""}, want{http.StatusBadRequest, "invalid_request"}),
		testx.NewCase("body of exactly 4096 bytes", input{"user", paddedJSON(`{"ticket_type_id":12,"pad":"`, 4096), testKey("k1"), ""}, want{http.StatusOK, ""}),
		testx.NewCase("body of 4097 bytes", input{"user", paddedJSON(`{"ticket_type_id":12,"pad":"`, 4097), testKey("k1"), ""}, want{http.StatusBadRequest, "invalid_request"}),
		testx.NewCase("unauthenticated", input{"", `{"ticket_type_id":12}`, testKey("k1"), ""}, want{http.StatusUnauthorized, "unauthorized"}),
	).Run(func(t *testing.T, in input, want want) {
		db := tokenDB(t, in.setup)
		status, body := post(tokenMux(db, in.key), "/api/check-in-token", in.user, in.body)
		if status != want.status || (want.error != "" && body["error"] != want.error) {
			t.Fatalf("response = %d %v; want %d %q", status, body, want.status, want.error)
		}
		if want.status == http.StatusOK {
			token, _ := body["token"].(string)
			if _, err := resolveToken(db, 1, token); err != nil {
				t.Fatalf("issued token %q does not resolve: %v", token, err)
			}
		}
	})
}

func TestResolveHandler(t *testing.T) {
	type input struct {
		eventID string
		token   func(issued string) string
		user    string
		setup   string
	}
	type want struct {
		status int
		error  string
	}
	issued := func(token string) string { return token }
	testx.NewTable[input, want](t,
		testx.NewCase("resolves a token", input{"1", issued, "admin", ""}, want{http.StatusOK, ""}),
		testx.NewCase("resolves the QR payload", input{"1", func(token string) string { return checkin.TokenPrefix + token }, "admin", ""}, want{http.StatusOK, ""}),
		testx.NewCase("token of another event", input{"2", issued, "admin", ""}, want{http.StatusConflict, "token_other_event"}),
		testx.NewCase("cancelled registration", input{"1", issued, "admin", `DELETE FROM check_ins; UPDATE registrations SET status = 'cancelled' WHERE id = 1`}, want{http.StatusConflict, "registration_not_active"}),
		testx.NewCase("ended event", input{"1", issued, "admin", endEvent1}, want{http.StatusConflict, "event_ended"}),
		testx.NewCase("unknown token", input{"1", func(string) string { return strings.Repeat("A", 22) }, "admin", ""}, want{http.StatusNotFound, "token_not_found"}),
		testx.NewCase("malformed token", input{"1", func(token string) string { return token + "!" }, "admin", ""}, want{http.StatusNotFound, "token_not_found"}),
		testx.NewCase("empty token", input{"1", func(string) string { return "" }, "admin", ""}, want{http.StatusNotFound, "token_not_found"}),
		testx.NewCase("invalid event id", input{"x", issued, "admin", ""}, want{http.StatusBadRequest, "invalid_event_id"}),
		testx.NewCase("database failure", input{"1", issued, "admin", `ALTER TABLE participant_profiles RENAME TO participant_profiles_gone`}, want{http.StatusInternalServerError, "database_error"}),
		testx.NewCase("regular user", input{"1", issued, "user", ""}, want{http.StatusForbidden, "forbidden"}),
	).Run(func(t *testing.T, in input, want want) {
		db := tokenDB(t, "")
		token := issueToken(t, db, testKey("k1"))
		if in.setup != "" {
			if _, err := db.Exec(in.setup); err != nil {
				t.Fatal(err)
			}
		}
		payload, _ := json.Marshal(map[string]string{"token": in.token(token)})
		// The Admin Worker has no keys; resolving works from the stored hash alone.
		status, body := post(tokenMux(db, nil), "/api/admin/events/"+in.eventID+"/check-in-tokens/resolve", in.user, string(payload))
		if status != want.status || (want.error != "" && body["error"] != want.error) {
			t.Fatalf("response = %d %v; want %d %q", status, body, want.status, want.error)
		}
		if want.status != http.StatusOK && len(body) != 1 {
			t.Fatalf("error response %v carries more than the error code", body)
		}
	})
}

func TestResolveHandlerReturnsTheRegistration(t *testing.T) {
	db := tokenDB(t, "")
	token := issueToken(t, db, testKey("k1"))
	mux := tokenMux(db, nil)
	path := "/api/admin/events/1/check-in-tokens/resolve"
	body, _ := json.Marshal(map[string]string{"token": token})
	status, before := post(mux, path, "admin", string(body))
	if status != http.StatusOK || before["registration_id"] != float64(1) || before["name"] != "Ada Lovelace" || before["ticket_name"] != "Zed" || before["checked_in_at"] != nil {
		t.Fatalf("resolve = %d %v", status, before)
	}
	var checkIns int
	if err := db.QueryRow(`SELECT COUNT(*) FROM check_ins`).Scan(&checkIns); err != nil || checkIns != 0 {
		t.Fatalf("check_ins rows = %d, %v; resolving must not check in", checkIns, err)
	}
	if _, err := (checkin.SQLCommand{DB: db}).CheckIn(context.Background(), 1, 1, "admin", checkin.MethodQR); err != nil {
		t.Fatal(err)
	}
	if _, after := post(mux, path, "admin", string(body)); after["checked_in_at"] == nil {
		t.Fatalf("resolve after check-in = %v; want checked_in_at", after)
	}
}
