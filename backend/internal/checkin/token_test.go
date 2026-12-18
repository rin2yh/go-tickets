package checkin_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/rin2yh/go-tickets/internal/auth"
	"github.com/rin2yh/go-tickets/internal/checkin"
	"github.com/rin2yh/go-tickets/internal/ticket"
	"github.com/rin2yh/go-tickets/x/test"
)

// testKey builds a key whose secret is fixed per version.
func testKey(version string) *checkin.Key {
	secret := sha256.Sum256([]byte("secret of " + version))
	return &checkin.Key{Version: version, Secret: secret[:]}
}

// issueToken issues the token of registration 1 (event 1, ticket type 12, "user").
func issueToken(t *testing.T, db *sql.DB, key *checkin.Key) string {
	t.Helper()
	token, err := (checkin.SQLTokens{DB: db}).Issue(context.Background(), "user", 12, key)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	return token
}

func storedVersion(t *testing.T, db *sql.DB) string {
	t.Helper()
	var version string
	if err := db.QueryRow(`SELECT key_version FROM check_in_tokens WHERE registration_id = 1`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	return version
}

func resolveToken(db *sql.DB, eventID int64, token string) (checkin.Resolution, error) {
	return (checkin.SQLTokens{DB: db}).Resolve(context.Background(), eventID, token)
}

func TestIssueReturnsTheSameTokenForTheCurrentKey(t *testing.T) {
	db := seededDB(t)
	key := testKey("k1")
	first := issueToken(t, db, key)
	if len(first) != 22 {
		t.Fatalf("token %q; want 22 base64url characters", first)
	}
	for range 2 {
		if again := issueToken(t, db, key); again != first {
			t.Fatalf("token changed from %q to %q", first, again)
		}
	}
	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM check_in_tokens`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("check_in_tokens rows = %d, %v; want 1", rows, err)
	}
}

func TestIssueStoresNoPlaintextToken(t *testing.T) {
	db := seededDB(t)
	token := issueToken(t, db, testKey("k1"))
	var version, salt, hash string
	if err := db.QueryRow(`SELECT key_version, salt, token_hash FROM check_in_tokens WHERE registration_id = 1`).Scan(&version, &salt, &hash); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(token))
	if hash != hex.EncodeToString(sum[:]) {
		t.Fatalf("token_hash = %q; want SHA-256 of the token", hash)
	}
	for _, value := range []string{version, salt, hash} {
		if strings.Contains(value, token) {
			t.Fatalf("stored value %q contains the token", value)
		}
	}
}

func TestIssueReplacesTokensOfOtherVersions(t *testing.T) {
	db := seededDB(t)
	old := issueToken(t, db, testKey("k1"))
	// Resolving needs no key, so the old token works until it is replaced.
	if _, err := resolveToken(db, 1, old); err != nil {
		t.Fatalf("resolve before rotation: %v", err)
	}
	// The old key is not needed: the row is re-derived with the current key.
	rotated := issueToken(t, db, testKey("k2"))
	if rotated == old || storedVersion(t, db) != "k2" {
		t.Fatalf("token %q (version %s); want a new k2 token", rotated, storedVersion(t, db))
	}
	if again := issueToken(t, db, testKey("k2")); again != rotated {
		t.Fatalf("token after rotation changed from %q to %q", rotated, again)
	}
	if _, err := resolveToken(db, 1, old); !errors.Is(err, checkin.ErrTokenNotFound) {
		t.Fatalf("resolve old token error = %v; want %v", err, checkin.ErrTokenNotFound)
	}
	if got, err := resolveToken(db, 1, rotated); err != nil || got.RegistrationID != 1 {
		t.Fatalf("resolve new token = %#v, %v", got, err)
	}
}

func TestIssueRecordsTheCurrentVersionOnce(t *testing.T) {
	db := seededDB(t)
	issueToken(t, db, testKey("k1"))
	var fingerprint, activatedAt string
	if err := db.QueryRow(`SELECT fingerprint, activated_at FROM check_in_key_versions WHERE version = 'k1'`).Scan(&fingerprint, &activatedAt); err != nil {
		t.Fatal(err)
	}
	if len(fingerprint) != 16 || strings.Contains(hex.EncodeToString(testKey("k1").Secret), fingerprint) {
		t.Fatalf("fingerprint = %q; want 8 bytes in hex that are not part of the key", fingerprint)
	}
	if _, err := db.Exec(`UPDATE check_in_key_versions SET activated_at = '2000-01-01 00:00:00'`); err != nil {
		t.Fatal(err)
	}
	issueToken(t, db, testKey("k1"))
	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM check_in_key_versions WHERE activated_at = '2000-01-01 00:00:00'`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("recorded versions kept = %d, %v; want the first record unchanged", rows, err)
	}
}

func TestIssueRejectsANewKeyUnderARecordedVersion(t *testing.T) {
	db := seededDB(t)
	first := issueToken(t, db, testKey("k1"))
	reused := &checkin.Key{Version: "k1", Secret: testKey("k2").Secret}
	if _, err := (checkin.SQLTokens{DB: db}).Issue(context.Background(), "user", 12, reused); !errors.Is(err, checkin.ErrKeyVersionReused) || !errors.Is(err, checkin.ErrKeysUnavailable) {
		t.Fatalf("Issue() error = %v; want %v", err, checkin.ErrKeyVersionReused)
	}
	if got, err := resolveToken(db, 1, first); err != nil || got.RegistrationID != 1 {
		t.Fatalf("resolve token after the rejected key = %#v, %v", got, err)
	}
}

func TestIssueConvergesOnTheRotationWinner(t *testing.T) {
	db := seededDB(t)
	old := issueToken(t, db, testKey("k1"))
	// One connection interleaves the requests statement by statement, so the losers
	// of the conditional UPDATE re-read the winner's row.
	db.SetMaxOpenConns(1)
	key := testKey("k2")
	tokens := make([]string, 8)
	errs := make([]error, len(tokens))
	var wg sync.WaitGroup
	for i := range tokens {
		wg.Go(func() {
			tokens[i], errs[i] = (checkin.SQLTokens{DB: db}).Issue(context.Background(), "user", 12, key)
		})
	}
	wg.Wait()
	for i := range tokens {
		if errs[i] != nil || tokens[i] != tokens[0] || tokens[i] == old {
			t.Fatalf("tokens = %q, errors = %v; want one new token for every request", tokens, errs)
		}
	}
	if got, err := resolveToken(db, 1, tokens[0]); err != nil || got.RegistrationID != 1 {
		t.Fatalf("resolve winner token = %#v, %v", got, err)
	}
}

// TestDeletingOldVersionRowsEndsTheirTokens follows the leak procedure: a new
// version is registered and the old rows are deleted by hand.
func TestDeletingOldVersionRowsEndsTheirTokens(t *testing.T) {
	db := seededDB(t)
	old := issueToken(t, db, testKey("k1"))
	if _, err := db.Exec(`DELETE FROM check_in_tokens WHERE key_version = 'k1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveToken(db, 1, old); !errors.Is(err, checkin.ErrTokenNotFound) {
		t.Fatalf("resolve deleted token error = %v; want %v", err, checkin.ErrTokenNotFound)
	}
	next := issueToken(t, db, testKey("k2"))
	if next == old || storedVersion(t, db) != "k2" {
		t.Fatalf("token %q (version %s); want a new k2 token", next, storedVersion(t, db))
	}
}

func TestIssueRejects(t *testing.T) {
	type input struct {
		user         string
		ticketTypeID int64
		key          *checkin.Key
		setup        string
	}
	type want struct{ err error }
	testx.NewTable[input, want](t,
		testx.NewCase("missing key", input{"user", 12, nil, ""}, want{checkin.ErrKeysUnavailable}),
		testx.NewCase("registration of another user", input{"stranger", 12, testKey("k1"), ""}, want{checkin.ErrNotFound}),
		testx.NewCase("cancelled registration", input{"other", 11, testKey("k1"), ""}, want{checkin.ErrNotFound}),
		testx.NewCase("missing ticket type", input{"user", 404, testKey("k1"), ""}, want{checkin.ErrNotFound}),
		testx.NewCase("ended event", input{"user", 12, testKey("k1"), endEvent1}, want{checkin.ErrEventEnded}),
	).Run(func(t *testing.T, in input, want want) {
		db := tokenDB(t, in.setup)
		if _, err := (checkin.SQLTokens{DB: db}).Issue(context.Background(), in.user, in.ticketTypeID, in.key); !errors.Is(err, want.err) {
			t.Fatalf("Issue() error = %v; want %v", err, want.err)
		}
		var rows int
		if err := db.QueryRow(`SELECT COUNT(*) FROM check_in_tokens`).Scan(&rows); err != nil || rows != 0 {
			t.Fatalf("check_in_tokens rows = %d, %v; want none", rows, err)
		}
	})
}

// recordK0 records version k0 with the fingerprint of another key.
const recordK0 = `INSERT INTO check_in_key_versions(version, fingerprint) VALUES ('k0', '0000000000000000')`

const endEvent1 = `UPDATE events SET starts_at = '2000-01-01T00:00:00Z', ends_at = '2000-01-02T00:00:00Z' WHERE id = 1`

// tokenDB returns the seeded database with registration 3 ("other") cancelled,
// after running setup.
func tokenDB(t *testing.T, setup string) *sql.DB {
	t.Helper()
	db := seededDB(t)
	if err := (ticket.SQLCommand{DB: db}).Cancel(context.Background(), 11, "other"); err != nil {
		t.Fatal(err)
	}
	if setup != "" {
		if _, err := db.Exec(setup); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func tokenMux(db *sql.DB, key *checkin.Key) *http.ServeMux {
	h := checkin.NewTokenHandler(checkin.SQLTokens{DB: db}, key, testUserID)
	adminOnly := auth.AdminOnly(testUserID, func(ctx context.Context, userID string) (bool, error) { return auth.IsAdmin(ctx, db, userID) })
	mux := http.NewServeMux()
	mux.Handle("POST /api/check-in-token", auth.Authenticated(testUserID)(http.HandlerFunc(h.Issue)))
	mux.Handle("POST /api/admin/events/{id}/check-in-tokens/resolve", adminOnly(http.HandlerFunc(h.Resolve)))
	return mux
}

func post(mux http.Handler, path, user, body string) (int, map[string]any) {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if user != "" {
		r.Header.Set("X-Test-Authenticated-User", user)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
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
		testx.NewCase("invalid body", input{"user", `{`, testKey("k1"), ""}, want{http.StatusBadRequest, "invalid_request"}),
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

func TestCheckInHandlerRecordsTheMethod(t *testing.T) {
	type input struct{ body string }
	type want struct {
		status int
		method string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("no body keeps name search", input{""}, want{http.StatusOK, checkin.MethodName}),
		testx.NewCase("empty object keeps name search", input{`{}`}, want{http.StatusOK, checkin.MethodName}),
		testx.NewCase("name search", input{`{"method":"name"}`}, want{http.StatusOK, checkin.MethodName}),
		testx.NewCase("QR", input{`{"method":"qr"}`}, want{http.StatusOK, checkin.MethodQR}),
		testx.NewCase("unknown method", input{`{"method":"face"}`}, want{http.StatusBadRequest, ""}),
		testx.NewCase("invalid body", input{`{`}, want{http.StatusBadRequest, ""}),
	).Run(func(t *testing.T, in input, want want) {
		db, mux := sqlMux(t)
		r := httptest.NewRequest(http.MethodPut, "/api/admin/events/1/registrations/1/check-in", bytes.NewBufferString(in.body))
		r.Header.Set("X-Test-Authenticated-User", "admin")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want.status {
			t.Fatalf("status = %d %s; want %d", w.Code, w.Body.String(), want.status)
		}
		var method string
		err := db.QueryRow(`SELECT method FROM check_ins WHERE registration_id = 1`).Scan(&method)
		if want.method == "" {
			if !errors.Is(err, sql.ErrNoRows) {
				t.Fatalf("check_ins method = %q, %v; want no row", method, err)
			}
			return
		}
		if err != nil || method != want.method {
			t.Fatalf("check_ins method = %q, %v; want %q", method, err, want.method)
		}
	})
}
