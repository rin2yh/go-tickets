package checkin_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/rin2yh/go-tickets/internal/checkin"
	"github.com/rin2yh/go-tickets/internal/test/store"
	"github.com/rin2yh/go-tickets/x/test"
)

// Seeded registrations: 1 = event 1 / ticket 12 / "user", 2 = event 2 / ticket 21 / "user",
// 3 = event 1 / ticket 11 / "other".
func seededDB(t *testing.T) *sql.DB {
	t.Helper()
	db := store.NewDB(t)
	store.Seed(t, db)
	if _, err := db.Exec(`INSERT INTO participant_profiles(user_id, name) VALUES ('user', 'Ada Lovelace'), ('other', '100%_Grace')`); err != nil {
		t.Fatal(err)
	}
	return db
}

// sqlErrorKind は、SQLCommand・SQLQuery の誤りを呼び手が見分ける番兵に分ける。番兵でない誤りは errDatabase。
func sqlErrorKind(err error) error {
	for _, sentinel := range []error{checkin.ErrNotFound, checkin.ErrNotActive} {
		if errors.Is(err, sentinel) {
			return sentinel
		}
	}
	if err != nil {
		return errDatabase
	}
	return nil
}

// TestSQLFailures は、setup でデータベースを壊したときに、各操作が番兵でない誤りを返すことを確かめる。
// check_ins.checked_in_at の名前を変えると、その列を読む問い合わせだけが失敗する。
func TestSQLFailures(t *testing.T) {
	const renameCheckedInAt = `ALTER TABLE check_ins RENAME COLUMN checked_in_at TO checked_in_at_gone`
	attendees := func(db *sql.DB) error {
		_, err := (checkin.SQLQuery{DB: db}).Attendees(context.Background(), 1, "", 1)
		return err
	}
	checkIn := func(db *sql.DB) error {
		_, err := (checkin.SQLCommand{DB: db}).CheckIn(context.Background(), 1, 1, "admin", checkin.MethodName)
		return err
	}
	undo := func(db *sql.DB) error { return (checkin.SQLCommand{DB: db}).Undo(context.Background(), 1, 1) }
	type input struct {
		setup string
		call  func(*sql.DB) error
	}
	type want struct{}
	testx.NewTable[input, want](t,
		testx.NewCase("listing attendees fails", input{renameCheckedInAt, attendees}, want{}),
		testx.NewCase("recording a check-in fails", input{`CREATE TRIGGER fail BEFORE INSERT ON check_ins BEGIN SELECT RAISE(ABORT, 'insert fails'); END`, checkIn}, want{}),
		testx.NewCase("reading the recorded check-in fails", input{renameCheckedInAt, checkIn}, want{}),
		testx.NewCase("looking the registration up for undo fails", input{`ALTER TABLE ticket_types RENAME TO ticket_types_gone`, undo}, want{}),
		testx.NewCase("deleting the check-in fails", input{`INSERT INTO check_ins(registration_id, checked_in_by) VALUES (1, 'admin'); CREATE TRIGGER fail BEFORE DELETE ON check_ins BEGIN SELECT RAISE(ABORT, 'delete fails'); END`, undo}, want{}),
	).Run(func(t *testing.T, in input, _ want) {
		db := seededDB(t)
		if _, err := db.Exec(in.setup); err != nil {
			t.Fatal(err)
		}
		if err := in.call(db); !errors.Is(sqlErrorKind(err), errDatabase) {
			t.Fatalf("error = %v; want a database error", err)
		}
	})
}

// TestCommandDatabaseErrorPrefix は、表に無い書き込みの誤りを、操作の名前を前に付けて包んで返すことを確かめる。
func TestCommandDatabaseErrorPrefix(t *testing.T) {
	checkIn := func(db *sql.DB) error {
		_, err := (checkin.SQLCommand{DB: db}).CheckIn(context.Background(), 1, 1, "admin", checkin.MethodName)
		return err
	}
	undo := func(db *sql.DB) error { return (checkin.SQLCommand{DB: db}).Undo(context.Background(), 1, 1) }
	type input struct {
		setup string
		call  func(*sql.DB) error
	}
	type want struct{ prefix string }
	testx.NewTable[input, want](t,
		testx.NewCase("recording a check-in", input{`CREATE TRIGGER fail BEFORE INSERT ON check_ins BEGIN SELECT RAISE(ABORT, 'insert fails'); END`, checkIn}, want{"check in: "}),
		testx.NewCase("deleting the check-in", input{`INSERT INTO check_ins(registration_id, checked_in_by) VALUES (1, 'admin'); CREATE TRIGGER fail BEFORE DELETE ON check_ins BEGIN SELECT RAISE(ABORT, 'delete fails'); END`, undo}, want{"undo check-in: "}),
	).Run(func(t *testing.T, in input, want want) {
		db := seededDB(t)
		if _, err := db.Exec(in.setup); err != nil {
			t.Fatal(err)
		}
		if err := in.call(db); err == nil || !strings.HasPrefix(err.Error(), want.prefix) {
			t.Fatalf("error = %v; want a database error starting with %q", err, want.prefix)
		}
	})
}
