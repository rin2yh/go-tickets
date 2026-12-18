package checkin_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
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
	if decoded, err := base64.RawURLEncoding.DecodeString(salt); err != nil || len(decoded) != 16 {
		t.Fatalf("salt = %q, %v; want 16 random bytes in base64url", salt, err)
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

// 版の名前の大小に関わらず、いまの版と違う行は置き換える。
func TestIssueReplacesTokensOfOtherVersions(t *testing.T) {
	type input struct{ from, to string }
	type want struct{}
	testx.NewTable[input, want](t,
		testx.NewCase("to a later version name", input{"k1", "k2"}, want{}),
		testx.NewCase("to an earlier version name", input{"k2", "k1"}, want{}),
	).Run(func(t *testing.T, in input, _ want) {
		db := seededDB(t)
		old := issueToken(t, db, testKey(in.from))
		// Resolving needs no key, so the old token works until it is replaced.
		if _, err := resolveToken(db, 1, old); err != nil {
			t.Fatalf("resolve before rotation: %v", err)
		}
		// The old key is not needed: the row is re-derived with the current key.
		rotated := issueToken(t, db, testKey(in.to))
		if rotated == old || storedVersion(t, db) != in.to {
			t.Fatalf("token %q (version %s); want a new %s token", rotated, storedVersion(t, db), in.to)
		}
		if again := issueToken(t, db, testKey(in.to)); again != rotated {
			t.Fatalf("token after rotation changed from %q to %q", rotated, again)
		}
		if _, err := resolveToken(db, 1, old); !errors.Is(err, checkin.ErrTokenNotFound) {
			t.Fatalf("resolve old token error = %v; want %v", err, checkin.ErrTokenNotFound)
		}
		if got, err := resolveToken(db, 1, rotated); err != nil || got.RegistrationID != 1 {
			t.Fatalf("resolve new token = %#v, %v", got, err)
		}
	})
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
		if token, err := (checkin.SQLTokens{DB: db}).Issue(context.Background(), in.user, in.ticketTypeID, in.key); !errors.Is(err, want.err) || token != "" {
			t.Fatalf("Issue() = %q, %v; want no token and %v", token, err, want.err)
		}
		var rows int
		if err := db.QueryRow(`SELECT COUNT(*) FROM check_in_tokens`).Scan(&rows); err != nil || rows != 0 {
			t.Fatalf("check_in_tokens rows = %d, %v; want none", rows, err)
		}
	})
}

// errDatabase は、どの番兵の誤りにも当たらない誤り（データベースの失敗）を表す。
var errDatabase = errors.New("database error")

// issueErrorKind は、Issue の誤りを呼び手が見分ける番兵に分ける。
func issueErrorKind(err error) error {
	for _, sentinel := range []error{checkin.ErrNotFound, checkin.ErrEventEnded, checkin.ErrKeysUnavailable} {
		if errors.Is(err, sentinel) {
			return sentinel
		}
	}
	if err != nil {
		return errDatabase
	}
	return nil
}

// TestIssueFailures は、registration 1 に k1 のトークンを配ったあと setup でデータベースを壊し、
// もう一度配るときの失敗を確かめる。トリガーで、他の要求との競合や書き込みの失敗をまねる。
func TestIssueFailures(t *testing.T) {
	type input struct {
		setup string
		key   *checkin.Key
	}
	type want struct{ err error }
	testx.NewTable[input, want](t,
		testx.NewCase("recording the key version fails",
			input{`CREATE TRIGGER fail BEFORE INSERT ON check_in_key_versions BEGIN SELECT RAISE(ABORT, 'record fails'); END`, testKey("k2")},
			want{errDatabase}),
		testx.NewCase("the recorded key version vanishes",
			input{`CREATE TRIGGER vanish AFTER INSERT ON check_in_key_versions BEGIN DELETE FROM check_in_key_versions WHERE version = NEW.version; END`, testKey("k2")},
			want{errDatabase}),
		testx.NewCase("looking the registration up fails",
			input{`ALTER TABLE events RENAME TO events_gone`, testKey("k1")},
			want{errDatabase}),
		testx.NewCase("inserting the token fails",
			input{`DELETE FROM check_in_tokens; CREATE TRIGGER fail BEFORE INSERT ON check_in_tokens BEGIN SELECT RAISE(ABORT, 'insert fails'); END`, testKey("k1")},
			want{errDatabase}),
		testx.NewCase("the token row is deleted by another request",
			input{`DELETE FROM check_in_tokens; CREATE TRIGGER vanish AFTER INSERT ON check_in_tokens BEGIN DELETE FROM check_in_tokens WHERE registration_id = NEW.registration_id; END`, testKey("k1")},
			want{checkin.ErrNotFound}),
		testx.NewCase("the stored salt is broken",
			input{`UPDATE check_in_tokens SET salt = '!'`, testKey("k1")},
			want{errDatabase}),
		testx.NewCase("rotating the row fails",
			input{`CREATE TRIGGER fail BEFORE UPDATE ON check_in_tokens BEGIN SELECT RAISE(ABORT, 'rotate fails'); END`, testKey("k2")},
			want{errDatabase}),
	).Run(func(t *testing.T, in input, want want) {
		db := tokenDB(t, "")
		issueToken(t, db, testKey("k1"))
		if _, err := db.Exec(in.setup); err != nil {
			t.Fatal(err)
		}
		token, err := (checkin.SQLTokens{DB: db}).Issue(context.Background(), "user", 12, in.key)
		if got := issueErrorKind(err); got != want.err || token != "" {
			t.Fatalf("Issue() = %q, %v (%v); want no token and %v", token, err, got, want.err)
		}
	})
}

// 他の要求が置き換えに勝ち続けると、決まった回数だけ読み直して諦める。
func TestIssueGivesUpWhenTheRotationNeverSettles(t *testing.T) {
	db := tokenDB(t, "")
	issueToken(t, db, testKey("k1"))
	// RAISE(IGNORE) は UPDATE を 0 行にする。負けた要求と同じく、置き換えられなかったことになる。
	if _, err := db.Exec(`CREATE TABLE rotation_attempts(n INTEGER);
CREATE TRIGGER lose BEFORE UPDATE ON check_in_tokens BEGIN INSERT INTO rotation_attempts VALUES (1); SELECT RAISE(IGNORE); END`); err != nil {
		t.Fatal(err)
	}
	token, err := (checkin.SQLTokens{DB: db}).Issue(context.Background(), "user", 12, testKey("k2"))
	if issueErrorKind(err) != errDatabase || token != "" {
		t.Fatalf("Issue() = %q, %v; want no token and an error", token, err)
	}
	var attempts int
	if err := db.QueryRow(`SELECT COUNT(*) FROM rotation_attempts`).Scan(&attempts); err != nil || attempts != 3 {
		t.Fatalf("rotation attempts = %d, %v; want 3", attempts, err)
	}
}

// イベントの ID の大小に関わらず、別のイベントのトークンは断る（event 2 のトークンを event 1 で読む）。
func TestResolveRejectsATokenOfALaterEvent(t *testing.T) {
	db := tokenDB(t, "")
	token, err := (checkin.SQLTokens{DB: db}).Issue(context.Background(), "user", 21, testKey("k1"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := resolveToken(db, 1, token); !errors.Is(err, checkin.ErrTokenOtherEvent) {
		t.Fatalf("resolve event 2 token at event 1 = %#v, %v; want %v", got, err, checkin.ErrTokenOtherEvent)
	}
}

func TestResolveHandlerRejectsAnInvalidBody(t *testing.T) {
	db := tokenDB(t, "")
	status, body := post(tokenMux(db, nil), "/api/admin/events/1/check-in-tokens/resolve", "admin", `{`)
	if status != http.StatusBadRequest || body["error"] != "invalid_request" {
		t.Fatalf("response = %d %v; want 400 invalid_request", status, body)
	}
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

func TestCheckInHandlerRecordsTheMethod(t *testing.T) {
	type input struct{ body string }
	type want struct {
		status int
		method string
		error  string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("no body keeps name search", input{""}, want{http.StatusOK, checkin.MethodName, ""}),
		testx.NewCase("empty object keeps name search", input{`{}`}, want{http.StatusOK, checkin.MethodName, ""}),
		testx.NewCase("name search", input{`{"method":"name"}`}, want{http.StatusOK, checkin.MethodName, ""}),
		testx.NewCase("QR", input{`{"method":"qr"}`}, want{http.StatusOK, checkin.MethodQR, ""}),
		testx.NewCase("unknown method", input{`{"method":"face"}`}, want{http.StatusBadRequest, "", "invalid_method"}),
		testx.NewCase("method sorted after both known methods", input{`{"method":"zzz"}`}, want{http.StatusBadRequest, "", "invalid_method"}),
		testx.NewCase("body of exactly 4096 bytes", input{paddedJSON(`{"method":"qr","pad":"`, 4096)}, want{http.StatusOK, checkin.MethodQR, ""}),
		testx.NewCase("body of 4097 bytes", input{paddedJSON(`{"method":"qr","pad":"`, 4097)}, want{http.StatusBadRequest, "", "invalid_request"}),
		testx.NewCase("invalid body", input{`{`}, want{http.StatusBadRequest, "", "invalid_request"}),
	).Run(func(t *testing.T, in input, want want) {
		db, mux := sqlMux(t)
		r := httptest.NewRequest(http.MethodPut, "/api/admin/events/1/registrations/1/check-in", bytes.NewBufferString(in.body))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, asUser(r, "admin"))
		var body struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != want.status || body.Error != want.error {
			t.Fatalf("response = %d %s; want %d %q", w.Code, w.Body.String(), want.status, want.error)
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

// paddedJSON は、head に続けて詰め物の文字列を置き、ちょうど n バイトの JSON にする。head は文字列の値を開いたところで終える。
func paddedJSON(head string, n int) string {
	const tail = `"}`
	return head + strings.Repeat("a", n-len(head)-len(tail)) + tail
}
