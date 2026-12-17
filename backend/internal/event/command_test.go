package event_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rin2yh/go-tickets/internal/event"
	"github.com/rin2yh/go-tickets/internal/test/store"
	"github.com/rin2yh/go-tickets/x/test"
)

func TestCreateEvent(t *testing.T) {
	db := store.NewDB(t)
	command := event.SQLCommand{DB: db}
	id, err := command.CreateEvent(context.Background(), event.EventInput{Name: "Draft"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := (event.SQLQuery{DB: db}).AdminEvent(context.Background(), id)
	if err != nil || got.Name != "Draft" || got.PublicationStatus != "draft" {
		t.Fatalf("created draft = %#v, %v", got, err)
	}
}

func TestUpdateEvent(t *testing.T) {
	db := store.NewDB(t)
	command, query := event.SQLCommand{DB: db}, event.SQLQuery{DB: db}
	ctx := context.Background()
	id, err := command.CreateEvent(ctx, event.EventInput{Name: "Draft"})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	end := time.Now().UTC().Add(2 * time.Hour).Format(time.RFC3339)
	input := event.EventInput{Name: "Published", Description: "Details", StartsAt: &start, EndsAt: &end, PublicationStatus: "published"}
	if err := command.UpdateEvent(ctx, id, input); err != nil {
		t.Fatal(err)
	}
	got, err := query.Event(ctx, id)
	if err != nil || got.Name != "Published" || got.Description != "Details" {
		t.Fatalf("updated event = %#v, %v", got, err)
	}
	if err := command.UpdateEvent(ctx, 404, input); !errors.Is(err, event.ErrNotFound) {
		t.Fatalf("missing event update error = %v", err)
	}
}

func TestDeleteEventPolicy(t *testing.T) {
	type input struct {
		setup string
		id    int64
	}
	type want struct{ err error }
	const draft = `INSERT INTO events(id, name) VALUES (4, 'Draft'); INSERT INTO ticket_types(id, event_id, name, capacity) VALUES (41, 4, 'General', 1), (42, 4, 'VIP', 1);`
	testx.NewTable[input, want](t,
		testx.NewCase("published event", input{id: 1}, want{err: event.ErrPublished}),
		testx.NewCase("draft event deletes ticket types", input{setup: draft, id: 4}, want{}),
		testx.NewCase("draft event with cancelled registration", input{setup: draft + `INSERT INTO registrations(ticket_type_id, user_id, status) VALUES (42, 'user', 'cancelled')`, id: 4}, want{err: event.ErrHasRegistrations}),
		testx.NewCase("missing event", input{id: 404}, want{err: event.ErrNotFound}),
	).Run(func(t *testing.T, in input, want want) {
		db := store.NewDB(t)
		store.Seed(t, db)
		if in.setup != "" {
			if _, err := db.Exec(in.setup); err != nil {
				t.Fatal(err)
			}
		}
		command := event.SQLCommand{DB: db}
		ctx := context.Background()
		if err := command.DeleteEvent(ctx, in.id); !errors.Is(err, want.err) {
			t.Fatalf("DeleteEvent() error = %v; want %v", err, want.err)
		}
		var events, tickets int
		if err := db.QueryRow(`SELECT (SELECT count(*) FROM events WHERE id = ?), (SELECT count(*) FROM ticket_types WHERE event_id = ?)`, in.id, in.id).Scan(&events, &tickets); err != nil {
			t.Fatal(err)
		}
		if want.err == nil {
			if events != 0 || tickets != 0 {
				t.Fatalf("remaining events = %d, ticket types = %d", events, tickets)
			}
			if err := command.DeleteEvent(ctx, in.id); !errors.Is(err, event.ErrNotFound) {
				t.Fatalf("second DeleteEvent() error = %v; want not found", err)
			}
			return
		}
		if !errors.Is(want.err, event.ErrNotFound) && events != 1 {
			t.Fatalf("event %d was deleted despite %v", in.id, want.err)
		}
	})
}
