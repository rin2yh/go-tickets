package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	_ "modernc.org/sqlite"
)

// NewDB は、migrations の移行をすべて当てた SQLite を返す。
func NewDB(t testing.TB) *sql.DB {
	t.Helper()
	db := Open(t)
	for _, name := range Migrations(t) {
		Migrate(t, db, name)
	}
	return db
}

// Open は、移行を当てていない空の SQLite を返す。外部キーの検査は有効にする。
func Open(t testing.TB) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "ticket.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// Migrations は、migrations/*.sql のファイル名を名前の順に返す。
func Migrations(t testing.TB) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(migrationsDir(t), "*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no migrations found")
	}
	names := make([]string, len(paths))
	for i, path := range paths {
		names[i] = filepath.Base(path)
	}
	return names
}

// Migrate は、migrations の name の移行を db に当てる。
func Migrate(t testing.TB, db *sql.DB, name string) {
	t.Helper()
	migration, err := os.ReadFile(filepath.Join(migrationsDir(t), name))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(migration)); err != nil {
		t.Fatalf("apply %s: %v", name, err)
	}
}

func migrationsDir(t testing.TB) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate store helper")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "migrations")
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
