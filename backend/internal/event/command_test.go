package event_test

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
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
	if _, err := db.ExecContext(ctx, `INSERT INTO ticket_types(event_id, name, capacity, registration_starts_at, registration_ends_at) VALUES (?, 'General', 1, '2000-01-01T00:00:00Z', '2099-01-01T00:00:00Z')`, id); err != nil {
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

const draftEventSeed = `INSERT INTO events(id, name) VALUES (4, 'Draft'); INSERT INTO ticket_types(id, event_id, name, capacity) VALUES (41, 4, 'General', 1), (42, 4, 'VIP', 1);`

func TestDeleteDraftEvent(t *testing.T) {
	db := seededDB(t, draftEventSeed)
	command := event.SQLCommand{DB: db}
	ctx := context.Background()
	if err := command.DeleteEvent(ctx, 4); err != nil {
		t.Fatalf("DeleteEvent() error = %v", err)
	}
	if events, tickets := eventRows(t, db, 4); events != 0 || tickets != 0 {
		t.Fatalf("remaining events = %d, ticket types = %d", events, tickets)
	}
	if err := command.DeleteEvent(ctx, 4); !errors.Is(err, event.ErrNotFound) {
		t.Fatalf("second DeleteEvent() error = %v; want not found", err)
	}
}

func TestDeleteEventRejected(t *testing.T) {
	type input struct {
		setup string
		id    int64
	}
	type want struct {
		err    error
		events int
	}
	testx.NewTable[input, want](t,
		testx.NewCase("published event", input{id: 1}, want{err: event.ErrPublished, events: 1}),
		testx.NewCase("draft event with cancelled registration", input{setup: draftEventSeed + `INSERT INTO registrations(ticket_type_id, user_id, status) VALUES (42, 'user', 'cancelled')`, id: 4}, want{err: event.ErrHasRegistrations, events: 1}),
		testx.NewCase("missing event", input{id: 404}, want{err: event.ErrNotFound}),
	).Run(func(t *testing.T, in input, want want) {
		db := seededDB(t, in.setup)
		if err := (event.SQLCommand{DB: db}).DeleteEvent(context.Background(), in.id); !errors.Is(err, want.err) {
			t.Fatalf("DeleteEvent() error = %v; want %v", err, want.err)
		}
		if events, _ := eventRows(t, db, in.id); events != want.events {
			t.Fatalf("remaining events = %d; want %d", events, want.events)
		}
	})
}

// TestUpdateEventPublishRejected は、公開への更新をトリガーが拒んだとき、その Err を返し、下書きのまま残すことを確かめる。
func TestUpdateEventPublishRejected(t *testing.T) {
	type input struct {
		setup string
		id    int64
	}
	testx.NewTable[input, error](t,
		testx.NewCase("event without ticket types", input{setup: `INSERT INTO events(id, name) VALUES (5, 'Empty')`, id: 5}, event.ErrTicketTypesRequired),
		testx.NewCase("ticket types without registration period", input{setup: draftEventSeed, id: 4}, event.ErrInvalidRegistrationPeriod),
	).Run(func(t *testing.T, in input, want error) {
		db := seededDB(t, in.setup)
		start, end := "2099-01-01T00:00:00Z", "2099-01-02T00:00:00Z"
		input := event.EventInput{Name: "Event", Description: "Details", StartsAt: &start, EndsAt: &end, PublicationStatus: "published"}
		if err := (event.SQLCommand{DB: db}).UpdateEvent(context.Background(), in.id, input); !errors.Is(err, want) {
			t.Fatalf("UpdateEvent() error = %v; want %v", err, want)
		}
		assertStoredStatus(t, db, strconv.FormatInt(in.id, 10), "draft")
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

func eventRows(t *testing.T, db *sql.DB, id int64) (events, tickets int) {
	t.Helper()
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM events WHERE id = ?), (SELECT count(*) FROM ticket_types WHERE event_id = ?)`, id, id).Scan(&events, &tickets); err != nil {
		t.Fatal(err)
	}
	return events, tickets
}

// TestCreatePublishedEvent は、公開状態を指定した作成でその状態を保存することを確かめる（空のときだけ下書きにする）。
// 公開での作成は API が入力で拒むが、SQLCommand は渡された状態をそのまま書く。
func TestCreatePublishedEvent(t *testing.T) {
	db := store.NewDB(t)
	ctx := context.Background()
	start, end := "2099-01-01T00:00:00Z", "2099-01-02T00:00:00Z"
	id, err := (event.SQLCommand{DB: db}).CreateEvent(ctx, event.EventInput{Name: "Event", Description: "Details", StartsAt: &start, EndsAt: &end, PublicationStatus: "published"})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := (event.SQLQuery{DB: db}).AdminEvent(ctx, id); err != nil || got.PublicationStatus != "published" {
		t.Fatalf("created event = %#v, %v", got, err)
	}
}

// TestUpdateEventDefaultsToDraft は、公開状態を空で更新すると下書きに戻すことを確かめる。
func TestUpdateEventDefaultsToDraft(t *testing.T) {
	db := seededDB(t, "")
	ctx := context.Background()
	if err := (event.SQLCommand{DB: db}).UpdateEvent(ctx, 1, event.EventInput{Name: "Later"}); err != nil {
		t.Fatal(err)
	}
	assertStoredStatus(t, db, "1", "draft")
}

// TestCommandDatabaseErrors は、DB の失敗を、見つからない・公開済み・申込ありのどれとも取り違えずに返すことを確かめる。
func TestCommandDatabaseErrors(t *testing.T) {
	db := store.NewDB(t)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	command, ctx := event.SQLCommand{DB: db}, context.Background()
	id, createErr := command.CreateEvent(ctx, event.EventInput{Name: "Event"})
	if id != 0 {
		t.Fatalf("CreateEvent() id = %d; want 0", id)
	}
	known := []error{event.ErrNotFound, event.ErrPublished, event.ErrHasRegistrations, event.ErrIncomplete, event.ErrTicketTypesRequired, event.ErrInvalidRegistrationPeriod}
	// 表に無い誤りは、操作の名前を前に付けて包んで返す。
	for prefix, err := range map[string]error{
		"create event: ": createErr,
		"update event: ": command.UpdateEvent(ctx, 1, event.EventInput{Name: "Event"}),
		"delete event: ": command.DeleteEvent(ctx, 1),
	} {
		if err == nil || !strings.HasPrefix(err.Error(), prefix) {
			t.Fatalf("error = %v; want a database error starting with %q", err, prefix)
		}
		for _, k := range known {
			if errors.Is(err, k) {
				t.Fatalf("error = %v; want a database error, not %v", err, k)
			}
		}
	}
}
