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
		if page.Total != want.total || page.Active != 2 || page.CheckedIn != 1 || !equalIDs(ids, want.ids) {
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
