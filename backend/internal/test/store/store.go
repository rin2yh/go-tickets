package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	_ "modernc.org/sqlite"
)

func NewDB(t testing.TB) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "ticket.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate store helper")
	}
	migrationsDir := filepath.Join(filepath.Dir(file), "..", "..", "..", "migrations")
	for _, name := range []string{"0001_init.sql", "0002_administrators.sql", "0003_event_details_and_registration_periods.sql", "0004_participant_profiles.sql", "0005_deletion_policy.sql", "0006_check_ins.sql", "0007_check_in_tokens.sql", "0008_check_in_key_versions.sql", "0009_publish_requires_ticket_types.sql"} {
		migration, err := os.ReadFile(filepath.Join(migrationsDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(migration)); err != nil {
			t.Fatalf("apply %s: %v", name, err)
		}
	}
	return db
}

func Seed(t testing.TB, db *sql.DB) {
	t.Helper()
	for _, statement := range []string{
		`INSERT INTO events(id, name, description, starts_at, ends_at, publication_status) VALUES (1, 'Later', 'Description', '2099-01-01T00:00:00Z', '2099-01-02T00:00:00Z', 'published'), (2, 'Earlier', 'Description', '2099-01-01T00:00:00Z', '2099-01-02T00:00:00Z', 'published'), (3, 'Empty', 'Description', '2099-01-01T00:00:00Z', '2099-01-02T00:00:00Z', 'published')`,
		`INSERT INTO ticket_types(id, event_id, name, capacity, registration_starts_at, registration_ends_at) VALUES (12, 1, 'Zed', 3, '2000-01-01T00:00:00Z', '2099-01-01T00:00:00Z'), (11, 1, 'Alpha', 2, '2000-01-01T00:00:00Z', '2099-01-01T00:00:00Z'), (21, 2, 'General', 1, '2000-01-01T00:00:00Z', '2099-01-01T00:00:00Z'), (30, 2, 'No registrations', 0, '2000-01-01T00:00:00Z', '2099-01-01T00:00:00Z')`,
		`INSERT INTO registrations(ticket_type_id, user_id) VALUES (12, 'user'), (21, 'user'), (11, 'other')`,
		`INSERT INTO administrators(clerk_user_id) VALUES ('admin')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("seed database: %v", err)
		}
	}
}
