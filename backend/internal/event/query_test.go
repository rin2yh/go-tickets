package event_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/rin2yh/go-tickets/internal/event"
	"github.com/rin2yh/go-tickets/internal/test/store"
)

func TestEvents(t *testing.T) {
	db := store.NewDB(t)
	store.Seed(t, db)
	ctx := context.Background()
	query := event.SQLQuery{DB: db}
	start, end := "2099-01-01T00:00:00Z", "2099-01-02T00:00:00Z"
	regStart, regEnd := "2000-01-01T00:00:00Z", "2099-01-01T00:00:00Z"
	want := []event.Event{
		{ID: 1, Name: "Later", Description: "Description", StartsAt: &start, EndsAt: &end, PublicationStatus: "published", TicketTypes: []event.TicketType{{ID: 11, Name: "Alpha", Capacity: 2, Reserved: 1, RegistrationStartsAt: &regStart, RegistrationEndsAt: &regEnd}, {ID: 12, Name: "Zed", Capacity: 3, Reserved: 1, RegistrationStartsAt: &regStart, RegistrationEndsAt: &regEnd}}},
		{ID: 2, Name: "Earlier", Description: "Description", StartsAt: &start, EndsAt: &end, PublicationStatus: "published", TicketTypes: []event.TicketType{{ID: 21, Name: "General", Capacity: 1, Reserved: 1, RegistrationStartsAt: &regStart, RegistrationEndsAt: &regEnd}, {ID: 30, Name: "No registrations", Capacity: 0, Reserved: 0, RegistrationStartsAt: &regStart, RegistrationEndsAt: &regEnd}}},
		{ID: 3, Name: "Empty", Description: "Description", StartsAt: &start, EndsAt: &end, PublicationStatus: "published", TicketTypes: []event.TicketType{}},
	}
	t.Run("Event omits registration counts for the public", func(t *testing.T) {
		got, err := query.Event(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, ticketType := range got.TicketTypes {
			if ticketType.RegistrationCount != nil {
				t.Fatalf("public ticket type %d exposes registration count %d", ticketType.ID, *ticketType.RegistrationCount)
			}
		}
	})
	t.Run("Event returns a published event", func(t *testing.T) {
		got, err := query.Event(ctx, 1)
		if err != nil || !reflect.DeepEqual(got, want[0]) {
			t.Fatalf("Event() = %#v, %v; want %#v", got, err, want[0])
		}
	})

	draftID, err := (event.SQLCommand{DB: db}).CreateEvent(ctx, event.EventInput{Name: "Draft"})
	if err != nil {
		t.Fatal(err)
	}
	// 下書きを足したあとでも、公開の一覧は公開中のイベントだけを返す。
	t.Run("Events returns published events and ticket types", func(t *testing.T) {
		got, err := query.Events(ctx)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("Events() = %#v, %v; want %#v", got, err, want)
		}
	})
	t.Run("AdminEvents includes drafts", func(t *testing.T) {
		got, err := query.AdminEvents(ctx)
		if err != nil || len(got) != len(want)+1 || got[len(got)-1].ID != draftID {
			t.Fatalf("AdminEvents() = %#v, %v", got, err)
		}
	})
	t.Run("AdminEvent counts cancelled registrations", func(t *testing.T) {
		if _, err := db.Exec(`UPDATE registrations SET status = 'cancelled' WHERE ticket_type_id = 11`); err != nil {
			t.Fatal(err)
		}
		got, err := query.AdminEvent(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		counts := map[int64]int64{}
		for _, ticketType := range got.TicketTypes {
			if ticketType.RegistrationCount == nil {
				t.Fatalf("ticket type %d has no registration count", ticketType.ID)
			}
			counts[ticketType.ID] = *ticketType.RegistrationCount
		}
		if want := map[int64]int64{11: 1, 12: 1}; !reflect.DeepEqual(counts, want) {
			t.Fatalf("registration counts = %v; want %v", counts, want)
		}
	})
	t.Run("AdminEvent returns drafts", func(t *testing.T) {
		got, err := query.AdminEvent(ctx, draftID)
		if err != nil || got.ID != draftID || got.PublicationStatus != "draft" {
			t.Fatalf("AdminEvent() = %#v, %v", got, err)
		}
	})
	if _, err := query.Event(ctx, draftID); !errors.Is(err, event.ErrNotFound) {
		t.Fatalf("public draft lookup error = %v", err)
	}
}

// TestQueryRegistrationCounts は、申込の件数を管理者の読み取りでだけ読むことを確かめる。
// registrations を読めない DB で、公開の読み取りは通り、管理者の読み取りは誤りを返す。
func TestQueryRegistrationCounts(t *testing.T) {
	db := store.NewDB(t)
	store.Seed(t, db)
	for _, table := range []string{"check_in_tokens", "check_ins", "registrations"} {
		if _, err := db.Exec("DROP TABLE " + table); err != nil {
			t.Fatal(err)
		}
	}
	query, ctx := event.SQLQuery{DB: db}, context.Background()
	if _, err := query.Events(ctx); err != nil {
		t.Fatalf("Events() error = %v; want no registrations read", err)
	}
	if _, err := query.Event(ctx, 1); err != nil {
		t.Fatalf("Event() error = %v; want no registrations read", err)
	}
	if got, err := query.AdminEvents(ctx); err == nil || got != nil {
		t.Fatalf("AdminEvents() = %#v, %v; want an error", got, err)
	}
	if _, err := query.AdminEvent(ctx, 1); err == nil || errors.Is(err, event.ErrNotFound) {
		t.Fatalf("AdminEvent() error = %v; want a database error", err)
	}
}

// TestQueryDatabaseErrors は、DB の失敗を、見つからない（ErrNotFound）と取り違えずに返すことを確かめる。
func TestQueryDatabaseErrors(t *testing.T) {
	db := store.NewDB(t)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	query, ctx := event.SQLQuery{DB: db}, context.Background()
	if got, err := query.Events(ctx); err == nil || got != nil {
		t.Fatalf("Events() = %#v, %v; want an error", got, err)
	}
	if _, err := query.Event(ctx, 1); err == nil || errors.Is(err, event.ErrNotFound) {
		t.Fatalf("Event() error = %v; want a database error", err)
	}
}
