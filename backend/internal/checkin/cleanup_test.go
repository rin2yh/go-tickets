package checkin_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/rin2yh/go-tickets/internal/checkin"
	"github.com/rin2yh/go-tickets/x/test"
)

// cleanupDB has token rows of versions k1 (registration 1, event 1) and k0
// (registration 2, event 2), both recorded in check_in_key_versions.
func cleanupDB(t *testing.T) *sql.DB {
	t.Helper()
	db := seededDB(t)
	ctx := context.Background()
	if _, err := (checkin.SQLTokens{DB: db}).Issue(ctx, "user", 12, testKey("k1")); err != nil {
		t.Fatal(err)
	}
	if _, err := (checkin.SQLTokens{DB: db}).Issue(ctx, "user", 21, testKey("k0")); err != nil {
		t.Fatal(err)
	}
	return db
}

func storedVersions(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT key_version FROM check_in_tokens ORDER BY key_version`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	versions := []string{}
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			t.Fatal(err)
		}
		versions = append(versions, version)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return versions
}

func timestamp(offset time.Duration) string {
	return time.Now().UTC().Add(offset).Format(time.RFC3339)
}

// ageCurrentVersion records the key's version and moves its activated_at by the
// SQLite modifier, minus one minute.
func ageCurrentVersion(t *testing.T, db *sql.DB, key *checkin.Key, modifier string) {
	t.Helper()
	if _, err := (checkin.SQLTokens{DB: db}).DeleteRetired(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE check_in_key_versions SET activated_at = datetime('now', ?, '-1 minute') WHERE version = ?`, modifier, key.Version); err != nil {
		t.Fatal(err)
	}
}

func insertEvent(t *testing.T, db *sql.DB, event []any) {
	t.Helper()
	if event == nil {
		return
	}
	if _, err := db.Exec(`INSERT INTO events(name, description, publication_status, starts_at, ends_at) VALUES ('Soon', 'Description', ?, ?, ?)`, event...); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteRetiredRecordsANewVersionAndKeepsOldRows(t *testing.T) {
	db := cleanupDB(t)
	cleanup, err := (checkin.SQLTokens{DB: db}).DeleteRetired(context.Background(), testKey("k2"))
	if err != nil || cleanup.RetainedUntil == "" || cleanup.Deleted != 0 {
		t.Fatalf("DeleteRetired() = %+v, %v; want the retention period of k2", cleanup, err)
	}
	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM check_in_key_versions WHERE version = 'k2'`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("recorded k2 rows = %d, %v; want 1", rows, err)
	}
	if versions := storedVersions(t, db); !slices.Equal(versions, []string{"k0", "k1"}) {
		t.Fatalf("remaining versions = %v; want k0 and k1", versions)
	}
}

func TestDeleteRetired(t *testing.T) {
	type input struct {
		key *checkin.Key
		// activated moves the current version's activated_at by this SQLite modifier.
		activated string
		event     []any
	}
	type want struct {
		deleted   int64
		postponed bool
		retained  bool
		versions  []string
	}
	day := 24 * time.Hour
	old := "-30 days"
	testx.NewTable[input, want](t,
		testx.NewCase("keeps old rows within 30 days", input{key: testKey("k2"), activated: "-29 days"}, want{retained: true, versions: []string{"k0", "k1"}}),
		testx.NewCase("deletes other versions after 30 days", input{key: testKey("k2"), activated: old}, want{deleted: 2, versions: []string{}}),
		testx.NewCase("keeps the current version", input{key: testKey("k1"), activated: old}, want{deleted: 1, versions: []string{"k1"}}),
		testx.NewCase("postpones during an event", input{key: testKey("k2"), activated: old, event: []any{"published", timestamp(-time.Hour), timestamp(time.Hour)}}, want{postponed: true, versions: []string{"k0", "k1"}}),
		testx.NewCase("postpones before an event within two days", input{key: testKey("k2"), activated: old, event: []any{"published", timestamp(47 * time.Hour), timestamp(50 * time.Hour)}}, want{postponed: true, versions: []string{"k0", "k1"}}),
		testx.NewCase("ignores an event more than two days ahead", input{key: testKey("k2"), activated: old, event: []any{"published", timestamp(3 * day), timestamp(4 * day)}}, want{deleted: 2, versions: []string{}}),
		testx.NewCase("ignores an ended event", input{key: testKey("k2"), activated: old, event: []any{"published", timestamp(-2 * day), timestamp(-time.Hour)}}, want{deleted: 2, versions: []string{}}),
		testx.NewCase("ignores a draft event", input{key: testKey("k2"), activated: old, event: []any{"draft", timestamp(-time.Hour), timestamp(time.Hour)}}, want{deleted: 2, versions: []string{}}),
	).Run(func(t *testing.T, in input, want want) {
		db := cleanupDB(t)
		ageCurrentVersion(t, db, in.key, in.activated)
		insertEvent(t, db, in.event)
		cleanup, err := (checkin.SQLTokens{DB: db}).DeleteRetired(context.Background(), in.key)
		if err != nil || cleanup.Deleted != want.deleted || cleanup.Postponed != want.postponed || (cleanup.RetainedUntil != "") != want.retained {
			t.Fatalf("DeleteRetired() = %+v, %v; want deleted %d, postponed %v, retained %v", cleanup, err, want.deleted, want.postponed, want.retained)
		}
		if versions := storedVersions(t, db); !slices.Equal(versions, want.versions) {
			t.Fatalf("remaining versions = %v; want %v", versions, want.versions)
		}
	})
}

func TestDeleteRetiredWithoutAUsableKey(t *testing.T) {
	type input struct{ key *checkin.Key }
	type want struct{ err error }
	testx.NewTable[input, want](t,
		testx.NewCase("no key", input{nil}, want{checkin.ErrKeysUnavailable}),
		testx.NewCase("new key under a recorded version", input{&checkin.Key{Version: "k1", Secret: testKey("k2").Secret}}, want{checkin.ErrKeyVersionReused}),
	).Run(func(t *testing.T, in input, want want) {
		db := cleanupDB(t)
		if _, err := db.Exec(`UPDATE check_in_key_versions SET activated_at = '2000-01-01 00:00:00'`); err != nil {
			t.Fatal(err)
		}
		if cleanup, err := (checkin.SQLTokens{DB: db}).DeleteRetired(context.Background(), in.key); cleanup != (checkin.Cleanup{}) || !errors.Is(err, want.err) {
			t.Fatalf("DeleteRetired() = %+v, %v; want %v", cleanup, err, want.err)
		}
		if versions := storedVersions(t, db); !slices.Equal(versions, []string{"k0", "k1"}) {
			t.Fatalf("remaining versions = %v; want k0 and k1", versions)
		}
	})
}

// TestDeleteRetiredFailures は、k2 の保持の期間が過ぎたあと setup でデータベースを壊し、古い行を消さずに失敗を返すことを確かめる。
func TestDeleteRetiredFailures(t *testing.T) {
	type input struct{ setup string }
	type want struct{}
	testx.NewTable[input, want](t,
		testx.NewCase("the activation time cannot be read", input{`UPDATE check_in_key_versions SET activated_at = 'broken' WHERE version = 'k2'`}, want{}),
		testx.NewCase("looking upcoming events up fails", input{`ALTER TABLE events RENAME TO events_gone`}, want{}),
		testx.NewCase("deleting the rows fails", input{`CREATE TRIGGER fail BEFORE DELETE ON check_in_tokens BEGIN SELECT RAISE(ABORT, 'delete fails'); END`}, want{}),
	).Run(func(t *testing.T, in input, _ want) {
		db := cleanupDB(t)
		ageCurrentVersion(t, db, testKey("k2"), "-30 days")
		if _, err := db.Exec(in.setup); err != nil {
			t.Fatal(err)
		}
		if cleanup, err := (checkin.SQLTokens{DB: db}).DeleteRetired(context.Background(), testKey("k2")); err == nil || cleanup != (checkin.Cleanup{}) {
			t.Fatalf("DeleteRetired() = %+v, %v; want an error", cleanup, err)
		}
		if versions := storedVersions(t, db); !slices.Equal(versions, []string{"k0", "k1"}) {
			t.Fatalf("remaining versions = %v; want k0 and k1", versions)
		}
	})
}
