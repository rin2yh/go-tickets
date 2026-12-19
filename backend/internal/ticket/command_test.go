package ticket_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/rin2yh/go-tickets/internal/event"
	"github.com/rin2yh/go-tickets/internal/test/store"
	"github.com/rin2yh/go-tickets/internal/ticket"
	"github.com/rin2yh/go-tickets/x/test"
)

func TestSQLCommand(t *testing.T) {
	ctx := context.Background()
	t.Run("updates missing rows", func(t *testing.T) {
		db := store.NewDB(t)
		c := ticket.SQLCommand{DB: db}
		if err := c.UpdateTicketType(ctx, 404, ticketInput("missing", 1)); !errors.Is(err, ticket.ErrTicketTypeNotFound) {
			t.Errorf("ticket update error = %v", err)
		}
	})
	t.Run("register inserts active row and cancel updates it", func(t *testing.T) {
		db := store.NewDB(t)
		c := ticket.SQLCommand{DB: db}
		eventID, err := (event.SQLCommand{DB: db}).CreateEvent(ctx, eventInput("Conference"))
		if err != nil {
			t.Fatal(err)
		}
		typeID, err := c.CreateTicketType(ctx, eventID, ticketInput("General", 5))
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Register(ctx, typeID, "user"); err != nil {
			t.Fatal(err)
		}
		assertRegistrationStatus(t, db, typeID, "user", "active")
		if err := c.Cancel(ctx, typeID, "user"); err != nil {
			t.Fatal(err)
		}
		assertRegistrationStatus(t, db, typeID, "user", "cancelled")
	})
	t.Run("cancel missing registration", func(t *testing.T) {
		c := ticket.SQLCommand{DB: store.NewDB(t)}
		if err := c.Cancel(ctx, 404, "missing"); !errors.Is(err, ticket.ErrNotFound) {
			t.Fatalf("Cancel() error = %v; want ticket.ErrNotFound", err)
		}
	})
	t.Run("drafts and registration boundaries are enforced by the database", func(t *testing.T) {
		db := store.NewDB(t)
		eq, ec, c := event.SQLQuery{DB: db}, event.SQLCommand{DB: db}, ticket.SQLCommand{DB: db}
		eventID, err := ec.CreateEvent(ctx, event.EventInput{Name: "Draft"})
		if err != nil {
			t.Fatal(err)
		}
		typeID, err := c.CreateTicketType(ctx, eventID, ticket.TicketTypeInput{Name: "Ticket", Capacity: 2})
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Register(ctx, typeID, "user"); !errors.Is(err, ticket.ErrUnpublished) {
			t.Fatalf("draft registration error = %v", err)
		}
		if _, err := eq.Event(ctx, eventID); !errors.Is(err, event.ErrNotFound) {
			t.Fatalf("public draft lookup error = %v", err)
		}
		if _, err := eq.AdminEvent(ctx, eventID); err != nil {
			t.Fatalf("admin draft lookup: %v", err)
		}
		publicEvents, err := eq.Events(ctx)
		if err != nil || len(publicEvents) != 0 {
			t.Fatalf("public events include draft: %#v, %v", publicEvents, err)
		}
		adminEvents, err := eq.AdminEvents(ctx)
		if err != nil || len(adminEvents) != 1 {
			t.Fatalf("admin events omit draft: %#v, %v", adminEvents, err)
		}
		start := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
		end := time.Now().UTC().Add(3 * time.Hour).Format(time.RFC3339)
		input := event.EventInput{Name: "Published", Description: "Details", StartsAt: new(time.Now().UTC().Add(4 * time.Hour).Format(time.RFC3339)), EndsAt: new(time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)), PublicationStatus: "published"}
		publishedID, err := ec.CreateEvent(ctx, input)
		if err != nil {
			t.Fatal(err)
		}
		periodID, err := c.CreateTicketType(ctx, publishedID, ticket.TicketTypeInput{Name: "Timed", Capacity: 1, RegistrationStartsAt: &start, RegistrationEndsAt: &end})
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Register(ctx, periodID, "early"); !errors.Is(err, ticket.ErrRegistrationNotStarted) {
			t.Fatalf("early registration error = %v", err)
		}
		start = time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
		if err := c.UpdateTicketType(ctx, periodID, ticket.TicketTypeInput{Name: "Timed", Capacity: 1, RegistrationStartsAt: &start, RegistrationEndsAt: &end}); err != nil {
			t.Fatal(err)
		}
		if err := c.Register(ctx, periodID, "first"); err != nil {
			t.Fatalf("in-window registration: %v", err)
		}
		if err := c.Register(ctx, periodID, "first"); !errors.Is(err, ticket.ErrDuplicate) {
			t.Fatalf("duplicate registration error = %v", err)
		}
		if err := c.Register(ctx, periodID, "second"); !errors.Is(err, ticket.ErrSoldOut) {
			t.Fatalf("full registration error = %v; want sold out", err)
		}
		pastStart := time.Now().UTC().Add(-2 * time.Hour).Format(time.RFC3339)
		atEnd := time.Now().UTC().Format(time.RFC3339)
		endedWindowID, err := c.CreateTicketType(ctx, publishedID, ticket.TicketTypeInput{Name: "Ended window", Capacity: 1, RegistrationStartsAt: &pastStart, RegistrationEndsAt: &atEnd})
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Register(ctx, endedWindowID, "late"); !errors.Is(err, ticket.ErrRegistrationEnded) {
			t.Fatalf("registration at end boundary error = %v", err)
		}
		finishedEvent := event.EventInput{Name: "Finished", Description: "Details", StartsAt: new(time.Now().UTC().Add(-2 * time.Hour).Format(time.RFC3339)), EndsAt: new(time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)), PublicationStatus: "published"}
		finishedID, err := ec.CreateEvent(ctx, finishedEvent)
		if err != nil {
			t.Fatal(err)
		}
		finishedType, err := c.CreateTicketType(ctx, finishedID, ticketInput("Finished ticket", 1))
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Register(ctx, finishedType, "after-event"); !errors.Is(err, ticket.ErrEventEnded) {
			t.Fatalf("post-event registration error = %v", err)
		}
	})
}

func eventInput(name string) event.EventInput {
	start := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	end := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	return event.EventInput{Name: name, Description: "Description", StartsAt: &start, EndsAt: &end, PublicationStatus: "published"}
}
func ticketInput(name string, capacity int64) ticket.TicketTypeInput {
	start := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	end := time.Now().UTC().Add(12 * time.Hour).Format(time.RFC3339)
	return ticket.TicketTypeInput{Name: name, Capacity: capacity, RegistrationStartsAt: &start, RegistrationEndsAt: &end}
}

func assertRegistrationStatus(t *testing.T, db *sql.DB, typeID int64, userID, want string) {
	t.Helper()
	var got string
	if err := db.QueryRow("SELECT status FROM registrations WHERE ticket_type_id = ? AND user_id = ?", typeID, userID).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("registration status = %q; want %q", got, want)
	}
}

func TestDeleteTicketTypeAllowed(t *testing.T) {
	type input struct {
		setup string
		id    int64
	}
	type want struct{}
	testx.NewTable[input, want](t,
		testx.NewCase("unregistered ticket type with sibling", input{id: 30}, want{}),
		testx.NewCase("last ticket type of draft event", input{setup: `INSERT INTO events(id, name) VALUES (4, 'Draft'); INSERT INTO ticket_types(id, event_id, name, capacity) VALUES (41, 4, 'Only', 1)`, id: 41}, want{}),
	).Run(func(t *testing.T, in input, _ want) {
		db := seededDB(t, in.setup)
		c := ticket.SQLCommand{DB: db}
		ctx := context.Background()
		if err := c.DeleteTicketType(ctx, in.id); err != nil {
			t.Fatalf("DeleteTicketType() error = %v", err)
		}
		if remaining := ticketTypeRows(t, db, in.id); remaining != 0 {
			t.Fatalf("ticket type %d remaining = %d", in.id, remaining)
		}
		if err := c.DeleteTicketType(ctx, in.id); !errors.Is(err, ticket.ErrTicketTypeNotFound) {
			t.Fatalf("second DeleteTicketType() error = %v; want not found", err)
		}
	})
}

func TestDeleteTicketTypeRejected(t *testing.T) {
	type input struct {
		setup string
		id    int64
	}
	type want struct {
		err       error
		remaining int
	}
	testx.NewTable[input, want](t,
		testx.NewCase("active registration", input{id: 12}, want{err: ticket.ErrHasRegistrations, remaining: 1}),
		testx.NewCase("cancelled registration only", input{setup: `UPDATE registrations SET status = 'cancelled' WHERE ticket_type_id = 11`, id: 11}, want{err: ticket.ErrHasRegistrations, remaining: 1}),
		testx.NewCase("last ticket type of published event", input{setup: `INSERT INTO ticket_types(id, event_id, name, capacity, registration_starts_at, registration_ends_at) VALUES (31, 3, 'Only', 1, '2000-01-01T00:00:00Z', '2099-01-01T00:00:00Z')`, id: 31}, want{err: ticket.ErrLastTicketOfPublished, remaining: 1}),
		testx.NewCase("missing ticket type", input{id: 404}, want{err: ticket.ErrTicketTypeNotFound}),
	).Run(func(t *testing.T, in input, want want) {
		db := seededDB(t, in.setup)
		if err := (ticket.SQLCommand{DB: db}).DeleteTicketType(context.Background(), in.id); !errors.Is(err, want.err) {
			t.Fatalf("DeleteTicketType() error = %v; want %v", err, want.err)
		}
		if remaining := ticketTypeRows(t, db, in.id); remaining != want.remaining {
			t.Fatalf("ticket type %d remaining = %d; want %d", in.id, remaining, want.remaining)
		}
	})
}

func seededDB(t *testing.T, setup string) *sql.DB {
	t.Helper()
	db := store.NewDB(t)
	store.Seed(t, db)
	if _, err := db.Exec(setup); err != nil {
		t.Fatal(err)
	}
	return db
}

func ticketTypeRows(t *testing.T, db *sql.DB, id int64) int {
	t.Helper()
	var remaining int
	if err := db.QueryRow(`SELECT count(*) FROM ticket_types WHERE id = ?`, id).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	return remaining
}

func TestRegisterDeletedTicketType(t *testing.T) {
	db := store.NewDB(t)
	store.Seed(t, db)
	c := ticket.SQLCommand{DB: db}
	ctx := context.Background()
	if err := c.DeleteTicketType(ctx, 30); err != nil {
		t.Fatal(err)
	}
	if err := c.Register(ctx, 30, "late"); !errors.Is(err, ticket.ErrTicketTypeNotFound) {
		t.Fatalf("Register() error = %v; want ticket type not found", err)
	}
}

// TestSQLCommandDatabaseErrors は、DB の失敗を業務のエラーに取り違えず、操作の名前を前に付けて返すことを確かめる。
func TestSQLCommandDatabaseErrors(t *testing.T) {
	ctx := context.Background()
	db := store.NewDB(t)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	c := ticket.SQLCommand{DB: db}
	type input struct{ call func() error }
	type want struct{ message string }
	testx.NewTable[input, want](t,
		testx.NewCase("create", input{func() error {
			id, err := c.CreateTicketType(ctx, 1, ticketInput("General", 1))
			if id != 0 {
				return fmt.Errorf("id = %d: %w", id, err)
			}
			return err
		}}, want{"create ticket type: sql: database is closed"}),
		testx.NewCase("update", input{func() error { return c.UpdateTicketType(ctx, 1, ticketInput("General", 1)) }}, want{"update ticket type: sql: database is closed"}),
		testx.NewCase("delete", input{func() error { return c.DeleteTicketType(ctx, 1) }}, want{"delete ticket type: sql: database is closed"}),
		testx.NewCase("register", input{func() error { return c.Register(ctx, 1, "user") }}, want{"register: sql: database is closed"}),
		testx.NewCase("cancel", input{func() error { return c.Cancel(ctx, 1, "user") }}, want{"cancel: sql: database is closed"}),
	).Run(func(t *testing.T, in input, want want) {
		if err := in.call(); err == nil || err.Error() != want.message {
			t.Fatalf("error = %v; want %q", err, want.message)
		}
	})
}

func TestCancelCheckedInRegistration(t *testing.T) {
	db := store.NewDB(t)
	store.Seed(t, db)
	if _, err := db.Exec(`INSERT INTO check_ins(registration_id, checked_in_by) SELECT id, 'staff' FROM registrations WHERE ticket_type_id = 12 AND user_id = 'user'`); err != nil {
		t.Fatal(err)
	}
	if err := (ticket.SQLCommand{DB: db}).Cancel(context.Background(), 12, "user"); !errors.Is(err, ticket.ErrCheckedIn) {
		t.Fatalf("Cancel() error = %v; want checked in", err)
	}
	assertRegistrationStatus(t, db, 12, "user", "active")
}

// TestSQLCommandTicketTypeConstraints は、券種の作成・更新を DB の制約とトリガーが拒んだときに、
// それぞれの sentinel を返すことを確かめる。store.Seed のイベント 1 は公開で、券種 12 は申込が 1 件ある。
func TestSQLCommandTicketTypeConstraints(t *testing.T) {
	start, end := "2000-01-01T00:00:00Z", "2099-01-01T00:00:00Z"
	period := ticket.TicketTypeInput{Name: "General", Capacity: 1, RegistrationStartsAt: &start, RegistrationEndsAt: &end}
	type input struct {
		update   bool
		id       int64
		capacity int64
		noDates  bool
	}
	type want struct{ err error }
	testx.NewTable[input, want](t,
		testx.NewCase("create on a missing event", input{id: 99, capacity: 1}, want{ticket.ErrEventNotFound}),
		testx.NewCase("create with negative capacity", input{id: 1, capacity: -1}, want{ticket.ErrCapacityBelowReserved}),
		testx.NewCase("create without a period on a published event", input{id: 1, capacity: 1, noDates: true}, want{ticket.ErrInvalidRegistrationPeriod}),
		testx.NewCase("update below reserved", input{update: true, id: 12, capacity: 0}, want{ticket.ErrCapacityBelowReserved}),
		testx.NewCase("update without a period on a published event", input{update: true, id: 12, capacity: 3, noDates: true}, want{ticket.ErrInvalidRegistrationPeriod}),
	).Run(func(t *testing.T, in input, want want) {
		db := store.NewDB(t)
		store.Seed(t, db)
		c := ticket.SQLCommand{DB: db}
		value := period
		value.Capacity = in.capacity
		if in.noDates {
			value.RegistrationStartsAt, value.RegistrationEndsAt = nil, nil
		}
		var err error
		if in.update {
			err = c.UpdateTicketType(context.Background(), in.id, value)
		} else {
			_, err = c.CreateTicketType(context.Background(), in.id, value)
		}
		if !errors.Is(err, want.err) {
			t.Fatalf("error = %v; want %v", err, want.err)
		}
	})
}
