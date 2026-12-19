package checkin_test

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"testing"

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

// resolveToken は、event 1 の受付として token を読む。
func resolveToken(db *sql.DB, token string) (checkin.Resolution, error) {
	return (checkin.SQLTokens{DB: db}).Resolve(context.Background(), 1, token)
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
		if _, err := resolveToken(db, old); err != nil {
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
		if _, err := resolveToken(db, old); !errors.Is(err, checkin.ErrTokenNotFound) {
			t.Fatalf("resolve old token error = %v; want %v", err, checkin.ErrTokenNotFound)
		}
		if got, err := resolveToken(db, rotated); err != nil || got.RegistrationID != 1 {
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
	if got, err := resolveToken(db, first); err != nil || got.RegistrationID != 1 {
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
	if got, err := resolveToken(db, tokens[0]); err != nil || got.RegistrationID != 1 {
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
	if _, err := resolveToken(db, old); !errors.Is(err, checkin.ErrTokenNotFound) {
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
		if got := issueErrorKind(err); !errors.Is(got, want.err) || token != "" {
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
	if !errors.Is(issueErrorKind(err), errDatabase) || token != "" {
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
	if got, err := resolveToken(db, token); !errors.Is(err, checkin.ErrTokenOtherEvent) {
		t.Fatalf("resolve event 2 token at event 1 = %#v, %v; want %v", got, err, checkin.ErrTokenOtherEvent)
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
