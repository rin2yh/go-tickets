package checkin_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/rin2yh/go-tickets/internal/checkin"
	"github.com/rin2yh/go-tickets/internal/test/store"
	"github.com/rin2yh/go-tickets/internal/ticket"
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

func TestSQLCommandCheckInIsIdempotent(t *testing.T) {
	ctx := context.Background()
	db := seededDB(t)
	c := checkin.SQLCommand{DB: db}
	first, err := c.CheckIn(ctx, 1, 1, "admin", checkin.MethodName)
	if err != nil {
		t.Fatal(err)
	}
	if first.RegistrationID != 1 || first.CheckedInAt == "" {
		t.Fatalf("first check-in = %#v", first)
	}
	second, err := c.CheckIn(ctx, 1, 1, "another_admin", checkin.MethodName)
	if err != nil {
		t.Fatal(err)
	}
	if second != first {
		t.Fatalf("repeated check-in = %#v; want %#v", second, first)
	}
	var count int
	var checkedInBy string
	if err := db.QueryRow(`SELECT COUNT(*), MAX(checked_in_by) FROM check_ins`).Scan(&count, &checkedInBy); err != nil {
		t.Fatal(err)
	}
	if count != 1 || checkedInBy != "admin" {
		t.Fatalf("check_ins rows = %d, checked_in_by = %q; want one row by admin", count, checkedInBy)
	}
}

func TestSQLCommandCheckInRejects(t *testing.T) {
	type input struct{ eventID, registrationID int64 }
	type want struct{ err error }
	testx.NewTable[input, want](t,
		testx.NewCase("registration of another event", input{eventID: 1, registrationID: 2}, want{err: checkin.ErrNotFound}),
		testx.NewCase("missing event", input{eventID: 404, registrationID: 1}, want{err: checkin.ErrNotFound}),
		testx.NewCase("missing registration", input{eventID: 1, registrationID: 404}, want{err: checkin.ErrNotFound}),
		testx.NewCase("cancelled registration", input{eventID: 1, registrationID: 3}, want{err: checkin.ErrNotActive}),
	).Run(func(t *testing.T, in input, want want) {
		ctx := context.Background()
		db := seededDB(t)
		if err := (ticket.SQLCommand{DB: db}).Cancel(ctx, 11, "other"); err != nil {
			t.Fatal(err)
		}
		if _, err := (checkin.SQLCommand{DB: db}).CheckIn(ctx, in.eventID, in.registrationID, "admin", checkin.MethodName); !errors.Is(err, want.err) {
			t.Fatalf("CheckIn() error = %v; want %v", err, want.err)
		}
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM check_ins`).Scan(&count); err != nil || count != 0 {
			t.Fatalf("check_ins rows = %d, %v; want none", count, err)
		}
	})
}

func TestCancelAfterCheckIn(t *testing.T) {
	ctx := context.Background()
	db := seededDB(t)
	c := checkin.SQLCommand{DB: db}
	tickets := ticket.SQLCommand{DB: db}
	if _, err := c.CheckIn(ctx, 1, 1, "admin", checkin.MethodName); err != nil {
		t.Fatal(err)
	}
	if err := tickets.Cancel(ctx, 12, "user"); !errors.Is(err, ticket.ErrCheckedIn) {
		t.Fatalf("Cancel() after check-in error = %v; want ticket.ErrCheckedIn", err)
	}
	var status string
	var reserved int
	if err := db.QueryRow(`SELECT r.status, t.reserved FROM registrations r JOIN ticket_types t ON t.id = r.ticket_type_id WHERE r.id = 1`).Scan(&status, &reserved); err != nil {
		t.Fatal(err)
	}
	if status != "active" || reserved != 1 {
		t.Fatalf("after rejected cancel: status = %q, reserved = %d", status, reserved)
	}
	if err := c.Undo(ctx, 1, 1); err != nil {
		t.Fatal(err)
	}
	if err := c.Undo(ctx, 1, 1); err != nil {
		t.Fatalf("repeated Undo() error = %v", err)
	}
	if err := tickets.Cancel(ctx, 12, "user"); err != nil {
		t.Fatalf("Cancel() after undo error = %v", err)
	}
}

func TestSQLCommandUndoRejectsOtherEvent(t *testing.T) {
	ctx := context.Background()
	db := seededDB(t)
	c := checkin.SQLCommand{DB: db}
	if _, err := c.CheckIn(ctx, 2, 2, "admin", checkin.MethodName); err != nil {
		t.Fatal(err)
	}
	if err := c.Undo(ctx, 1, 2); !errors.Is(err, checkin.ErrNotFound) {
		t.Fatalf("Undo() error = %v; want checkin.ErrNotFound", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM check_ins`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("check_ins rows = %d, %v; want the check-in kept", count, err)
	}
}

func TestSQLQueryAttendees(t *testing.T) {
	ctx := context.Background()
	db := seededDB(t)
	if _, err := (checkin.SQLCommand{DB: db}).CheckIn(ctx, 1, 1, "admin", checkin.MethodName); err != nil {
		t.Fatal(err)
	}
	type input struct {
		q    string
		page int
	}
	type want struct {
		total int64
		ids   []int64
	}
	testx.NewTable[input, want](t,
		testx.NewCase("lists active registrations by name", input{page: 1}, want{total: 2, ids: []int64{3, 1}}),
		testx.NewCase("searches participant name", input{q: "love", page: 1}, want{total: 1, ids: []int64{1}}),
		testx.NewCase("treats LIKE wildcards literally", input{q: "%_G", page: 1}, want{total: 1, ids: []int64{3}}),
		testx.NewCase("wildcard does not match other names", input{q: "a%e", page: 1}, want{total: 0, ids: []int64{}}),
		testx.NewCase("percent sign alone matches only names with it", input{q: "%", page: 1}, want{total: 1, ids: []int64{3}}),
		testx.NewCase("backslash matches no name", input{q: `\`, page: 1}, want{total: 0, ids: []int64{}}),
		testx.NewCase("pages past the end", input{page: 2}, want{total: 2, ids: []int64{}}),
	).Run(func(t *testing.T, in input, want want) {
		page, err := (checkin.SQLQuery{DB: db}).Attendees(ctx, 1, in.q, in.page)
		if err != nil {
			t.Fatal(err)
		}
		ids := []int64{}
		for _, item := range page.Items {
			ids = append(ids, item.RegistrationID)
		}
		// 一件も無いページも、JSON で null ではなく [] になるよう空の slice を返す。
		if page.Items == nil || page.Total != want.total || page.Active != 2 || page.CheckedIn != 1 || !equalIDs(ids, want.ids) {
			t.Fatalf("Attendees() = total %d, active %d, checked in %d, ids %v; want total %d, ids %v", page.Total, page.Active, page.CheckedIn, ids, want.total, want.ids)
		}
	})
}

func TestSQLQueryAttendeesExcludesCancelled(t *testing.T) {
	ctx := context.Background()
	db := seededDB(t)
	if err := (ticket.SQLCommand{DB: db}).Cancel(ctx, 11, "other"); err != nil {
		t.Fatal(err)
	}
	page, err := (checkin.SQLQuery{DB: db}).Attendees(ctx, 1, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Active != 1 || page.CheckedIn != 0 || len(page.Items) != 1 || page.Items[0].RegistrationID != 1 || page.Items[0].CheckedInAt != nil {
		t.Fatalf("Attendees() = %#v", page)
	}
	if page.Items[0].Name != "Ada Lovelace" || page.Items[0].TicketTypeID != 12 || page.Items[0].TicketName != "Zed" {
		t.Fatalf("attendee = %#v", page.Items[0])
	}
}

func equalIDs(got, want []int64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// 1 ページは 50 件。event 1 の有効な申し込みを 52 件にして、2 ページ目に残りの 2 件が出ることを確かめる。
func TestSQLQueryAttendeesPageSize(t *testing.T) {
	ctx := context.Background()
	db := seededDB(t)
	if _, err := db.Exec(`UPDATE ticket_types SET capacity = 100 WHERE id = 12;
WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 50)
INSERT INTO registrations(ticket_type_id, user_id) SELECT 12, 'bulk_' || i FROM n`); err != nil {
		t.Fatal(err)
	}
	type input struct{ page int }
	type want struct{ items int }
	testx.NewTable[input, want](t,
		testx.NewCase("first page is full", input{1}, want{50}),
		testx.NewCase("second page has the rest", input{2}, want{2}),
	).Run(func(t *testing.T, in input, want want) {
		page, err := (checkin.SQLQuery{DB: db}).Attendees(ctx, 1, "", in.page)
		if err != nil || page.Total != 52 || len(page.Items) != want.items {
			t.Fatalf("Attendees(page %d) = total %d, %d items, %v; want total 52, %d items", in.page, page.Total, len(page.Items), err, want.items)
		}
	})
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
		if err := in.call(db); sqlErrorKind(err) != errDatabase {
			t.Fatalf("error = %v; want a database error", err)
		}
	})
}
