package checkin_test

import (
	"context"
	"errors"
	"testing"

	"github.com/rin2yh/go-tickets/internal/checkin"
	"github.com/rin2yh/go-tickets/internal/ticket"
	"github.com/rin2yh/go-tickets/x/test"
)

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
