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
// (registration 2, event 2), issued before k2 became current.
func cleanupDB(t *testing.T) *sql.DB {
	t.Helper()
	db := seededDB(t)
	ctx := context.Background()
	if _, err := (checkin.SQLTokens{DB: db}).Issue(ctx, "user", 12, keyRing("k1")); err != nil {
		t.Fatal(err)
	}
	if _, err := (checkin.SQLTokens{DB: db}).Issue(ctx, "user", 21, keyRing("k0")); err != nil {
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

func TestDeleteRetired(t *testing.T) {
	type input struct {
		keys  checkin.KeyRing
		event []any
	}
	type want struct {
		deleted   int64
		postponed bool
		err       error
		versions  []string
	}
	day := 24 * time.Hour
	testx.NewTable[input, want](t,
		testx.NewCase("deletes versions missing from the key ring", input{keys: keyRing("k2", "k1")}, want{deleted: 1, versions: []string{"k1"}}),
		testx.NewCase("keeps the current version and old versions in the key ring", input{keys: keyRing("k1", "k0")}, want{versions: []string{"k0", "k1"}}),
		testx.NewCase("deletes every retired version", input{keys: keyRing("k2")}, want{deleted: 2, versions: []string{}}),
		testx.NewCase("postpones during an event", input{keys: keyRing("k2"), event: []any{"published", timestamp(-time.Hour), timestamp(time.Hour)}}, want{postponed: true, versions: []string{"k0", "k1"}}),
		testx.NewCase("postpones before an event within two days", input{keys: keyRing("k2"), event: []any{"published", timestamp(47 * time.Hour), timestamp(50 * time.Hour)}}, want{postponed: true, versions: []string{"k0", "k1"}}),
		testx.NewCase("ignores an event more than two days ahead", input{keys: keyRing("k2"), event: []any{"published", timestamp(3 * day), timestamp(4 * day)}}, want{deleted: 2, versions: []string{}}),
		testx.NewCase("ignores an ended event", input{keys: keyRing("k2"), event: []any{"published", timestamp(-2 * day), timestamp(-time.Hour)}}, want{deleted: 2, versions: []string{}}),
		testx.NewCase("ignores a draft event", input{keys: keyRing("k2"), event: []any{"draft", timestamp(-time.Hour), timestamp(time.Hour)}}, want{deleted: 2, versions: []string{}}),
		testx.NewCase("does nothing without a key ring", input{keys: nil}, want{err: checkin.ErrKeysUnavailable, versions: []string{"k0", "k1"}}),
	).Run(func(t *testing.T, in input, want want) {
		db := cleanupDB(t)
		if in.event != nil {
			if _, err := db.Exec(`INSERT INTO events(name, description, publication_status, starts_at, ends_at) VALUES ('Soon', 'Description', ?, ?, ?)`, in.event...); err != nil {
				t.Fatal(err)
			}
		}
		deleted, postponed, err := (checkin.SQLTokens{DB: db}).DeleteRetired(context.Background(), in.keys)
		if deleted != want.deleted || postponed != want.postponed || !errors.Is(err, want.err) {
			t.Fatalf("DeleteRetired() = %d, %v, %v; want %d, %v, %v", deleted, postponed, err, want.deleted, want.postponed, want.err)
		}
		if versions := storedVersions(t, db); !slices.Equal(versions, want.versions) {
			t.Fatalf("remaining versions = %v; want %v", versions, want.versions)
		}
	})
}
