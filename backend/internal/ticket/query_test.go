package ticket_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/rin2yh/go-tickets/internal/test/store"
	"github.com/rin2yh/go-tickets/internal/ticket"
	"github.com/rin2yh/go-tickets/x/test"
)

func TestSQLQuery(t *testing.T) {
	ctx := context.Background()
	db := store.NewDB(t)
	q := ticket.SQLQuery{DB: db}
	store.Seed(t, db)

	t.Run("status", func(t *testing.T) {
		got, err := q.Status(ctx, 12)
		if err != nil || got != (ticket.Status{TicketTypeID: 12, Capacity: 3, Reserved: 1}) {
			t.Fatalf("ticket.Status() = %#v, %v", got, err)
		}
	})
	t.Run("registrations joins ordering and zero rows", func(t *testing.T) {
		got, err := q.Registrations(ctx, "user")
		want := []ticket.Registration{{TicketTypeID: 12, EventName: "Later", TicketName: "Zed", Status: "active"}, {TicketTypeID: 21, EventName: "Earlier", TicketName: "General", Status: "active"}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("Registrations() = %#v, %v; want %#v", got, err, want)
		}
		got, err = q.Registrations(ctx, "missing")
		if err != nil || len(got) != 0 {
			t.Fatalf("empty Registrations() = %#v, %v", got, err)
		}
	})
	t.Run("missing ids", func(t *testing.T) {
		if _, err := q.Status(ctx, 404); !errors.Is(err, ticket.ErrTicketTypeNotFound) {
			t.Errorf("ticket.Status missing error = %v", err)
		}
	})
	{
		type input struct {
			status, ticketID string
			page             int
		}
		type want struct {
			total, capacity, active int64
			ticketTypeID            int64
			ticketName              string
		}
		testx.NewTable[input, want](t,
			testx.NewCase("active all tickets", input{status: "active", ticketID: "all", page: 1}, want{total: 2, capacity: 5, active: 2}),
			testx.NewCase("one ticket", input{status: "active", ticketID: "12", page: 1}, want{total: 1, capacity: 5, active: 2, ticketTypeID: 12, ticketName: "Zed"}),
			testx.NewCase("cancelled", input{status: "cancelled", ticketID: "all", page: 1}, want{capacity: 5, active: 2}),
			testx.NewCase("invalid status defaults to active", input{status: "unknown", page: 1}, want{total: 2, capacity: 5, active: 2}),
		).Run(func(t *testing.T, in input, want want) {
			got, err := q.AdminRegistrations(ctx, 1, in.status, in.ticketID, in.page)
			if err != nil {
				t.Fatal(err)
			}
			if got.Total != want.total || got.Capacity != want.capacity || got.Active != want.active || len(got.Items) != int(want.total) {
				t.Fatalf("AdminRegistrations() = %#v; want total=%d capacity=%d active=%d", got, want.total, want.capacity, want.active)
			}
			if want.ticketTypeID != 0 && (got.Items[0].TicketTypeID != want.ticketTypeID || got.Items[0].TicketName != want.ticketName) {
				t.Fatalf("ticket-filtered items = %#v; want ticket type %d (%s)", got.Items, want.ticketTypeID, want.ticketName)
			}
		})
	}
	if _, err := db.Exec(`UPDATE ticket_types SET capacity=100 WHERE id=12`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 51; i++ {
		if _, err := db.Exec(`INSERT INTO registrations(ticket_type_id,user_id) VALUES(12,?)`, fmt.Sprintf("pagination_%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	type pageInput struct{ page int }
	type pageWant struct{ items int }
	testx.NewTable[pageInput, pageWant](t,
		testx.NewCase("admin registrations page 1", pageInput{page: 1}, pageWant{items: 50}),
		testx.NewCase("admin registrations page 2", pageInput{page: 2}, pageWant{items: 3}),
		testx.NewCase("admin registrations page 3 is empty", pageInput{page: 3}, pageWant{items: 0}),
	).Run(func(t *testing.T, in pageInput, want pageWant) {
		got, err := q.AdminRegistrations(ctx, 1, "active", "all", in.page)
		if err != nil {
			t.Fatal(err)
		}
		if got.Total != 53 || got.Active != 53 || len(got.Items) != want.items {
			t.Fatalf("page %d = total %d, active %d, items %d; want 53, 53, %d", in.page, got.Total, got.Active, len(got.Items), want.items)
		}
	})
}

func TestSQLQueryRegistrationsCheckedInAt(t *testing.T) {
	// Seeded registrations: 1 = "user" / ticket 12, 2 = "user" / ticket 21, 3 = "other" / ticket 11.
	type input struct{ checkIns string }
	type want struct{ checkedInAt map[int64]*string }
	at := "2026-12-18 10:00:00"
	testx.NewTable[input, want](t,
		testx.NewCase("not checked in is null", input{""}, want{map[int64]*string{12: nil, 21: nil}}),
		testx.NewCase("checked in has the time", input{`INSERT INTO check_ins(registration_id, checked_in_by, checked_in_at) VALUES (1, 'admin', '` + at + `')`}, want{map[int64]*string{12: &at, 21: nil}}),
		testx.NewCase("another user's check-in is not mixed in", input{`INSERT INTO check_ins(registration_id, checked_in_by, checked_in_at) VALUES (3, 'admin', '` + at + `')`}, want{map[int64]*string{12: nil, 21: nil}}),
	).Run(func(t *testing.T, in input, want want) {
		db := store.NewDB(t)
		store.Seed(t, db)
		if _, err := db.Exec(in.checkIns); err != nil {
			t.Fatal(err)
		}
		got, err := (ticket.SQLQuery{DB: db}).Registrations(context.Background(), "user")
		if err != nil || len(got) != len(want.checkedInAt) {
			t.Fatalf("Registrations() = %#v, %v; want %d rows", got, err, len(want.checkedInAt))
		}
		for _, registration := range got {
			if !reflect.DeepEqual(registration.CheckedInAt, want.checkedInAt[registration.TicketTypeID]) {
				t.Fatalf("ticket type %d checked_in_at = %v; want %v", registration.TicketTypeID, registration.CheckedInAt, want.checkedInAt[registration.TicketTypeID])
			}
		}
	})
}

// TestSQLQueryDatabaseErrors は、各段の読み取りの失敗を返すことを確かめる。
func TestSQLQueryDatabaseErrors(t *testing.T) {
	ctx := context.Background()
	type input struct{ setup string }
	type want struct{}
	testx.NewTable[input, want](t,
		testx.NewCase("capacity query fails", input{`DROP TABLE check_ins; DROP TABLE check_in_tokens; DROP TABLE registrations; DROP TABLE ticket_types`}, want{}),
		testx.NewCase("count query fails", input{`DROP TABLE check_ins; DROP TABLE check_in_tokens; DROP TABLE registrations`}, want{}),
		testx.NewCase("filtered count fails", input{`DROP TABLE participant_profiles`}, want{}),
	).Run(func(t *testing.T, in input, _ want) {
		db := store.NewDB(t)
		store.Seed(t, db)
		if _, err := db.Exec(in.setup); err != nil {
			t.Fatal(err)
		}
		if got, err := (ticket.SQLQuery{DB: db}).AdminRegistrations(ctx, 1, "active", "all", 1); err == nil {
			t.Fatalf("AdminRegistrations() = %#v; want an error", got)
		}
	})
	t.Run("status on a closed database", func(t *testing.T) {
		db := store.NewDB(t)
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		if got, err := (ticket.SQLQuery{DB: db}).Status(ctx, 1); err == nil || err.Error() != "status: sql: database is closed" || got != (ticket.Status{}) {
			t.Fatalf("Status() = %#v, %v; want a database error", got, err)
		}
	})
	t.Run("registrations on a closed database", func(t *testing.T) {
		db := store.NewDB(t)
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		if got, err := (ticket.SQLQuery{DB: db}).Registrations(ctx, "user"); err == nil || err.Error() != "registrations: sql: database is closed" || got != nil {
			t.Fatalf("Registrations() = %#v, %v; want nil and an error", got, err)
		}
	})
}

// TestSQLQueryAdminRegistrationFilters は、不明な状態と券種の絞り込みの扱いを確かめる。
func TestSQLQueryAdminRegistrationFilters(t *testing.T) {
	db := store.NewDB(t)
	store.Seed(t, db)
	q := ticket.SQLQuery{DB: db}
	type input struct{ status, ticketID string }
	type want struct{ total int }
	testx.NewTable[input, want](t,
		testx.NewCase("empty status defaults to active", input{"", "all"}, want{2}),
		testx.NewCase("unknown status before cancelled defaults to active", input{"bogus", "all"}, want{2}),
		testx.NewCase("empty ticket means all tickets", input{"active", ""}, want{2}),
		testx.NewCase("unknown ticket matches nothing", input{"active", "x"}, want{0}),
	).Run(func(t *testing.T, in input, want want) {
		got, err := q.AdminRegistrations(context.Background(), 1, in.status, in.ticketID, 1)
		if err != nil || got.Total != int64(want.total) || len(got.Items) != want.total || got.Items == nil {
			t.Fatalf("AdminRegistrations(%q, %q) = %#v, %v; want %d items", in.status, in.ticketID, got, err, want.total)
		}
	})
}

// TestSQLQueryAdminRegistrationItems は、申込一覧の中身と並び、取消の件数を確かめる。
// 申込の ID の順と申込日時の順をずらし、名前のある参加者と無い参加者を混ぜておく。
// Seed の申込: 1 = "user" / 券種 12、3 = "other" / 券種 11（どちらもイベント 1）。
func TestSQLQueryAdminRegistrationItems(t *testing.T) {
	db := store.NewDB(t)
	store.Seed(t, db)
	for _, statement := range []string{
		`UPDATE registrations SET created_at = '2026-01-02 00:00:00' WHERE id = 1`,
		`UPDATE registrations SET created_at = '2026-01-01 00:00:00' WHERE id = 3`,
		`INSERT INTO participant_profiles(user_id, name) VALUES ('other', 'Other')`,
		`INSERT INTO registrations(ticket_type_id, user_id) VALUES (12, 'gone')`,
		`UPDATE registrations SET status = 'cancelled' WHERE user_id = 'gone'`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	got, err := (ticket.SQLQuery{DB: db}).AdminRegistrations(context.Background(), 1, "active", "all", 1)
	want := []ticket.AdminRegistration{
		{UserID: "other", Name: "Other", TicketTypeID: 11, TicketName: "Alpha", CreatedAt: "2026-01-01 00:00:00"},
		{UserID: "user", Name: "", TicketTypeID: 12, TicketName: "Zed", CreatedAt: "2026-01-02 00:00:00"},
	}
	if err != nil || got.Active != 2 || got.Cancelled != 1 || !reflect.DeepEqual(got.Items, want) {
		t.Fatalf("AdminRegistrations() = %#v, %v; want active=2 cancelled=1 items=%#v", got, err, want)
	}
}

// TestSQLQueryRegistrationsOrder は、申込をイベントの ID、券種の ID の順に返すことを確かめる。
// 申込の順と券種の ID の順をイベントの ID の順とずらしておく。
func TestSQLQueryRegistrationsOrder(t *testing.T) {
	db := store.NewDB(t)
	store.Seed(t, db)
	for _, statement := range []string{
		`INSERT INTO ticket_types(id, event_id, name, capacity, registration_starts_at, registration_ends_at) VALUES (5, 2, 'Early', 1, '2000-01-01T00:00:00Z', '2099-01-01T00:00:00Z')`,
		`INSERT INTO registrations(ticket_type_id, user_id) VALUES (12, 'ordered'), (5, 'ordered'), (11, 'ordered')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	got, err := (ticket.SQLQuery{DB: db}).Registrations(context.Background(), "ordered")
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, 0, len(got))
	for _, item := range got {
		ids = append(ids, item.TicketTypeID)
	}
	if want := []int64{11, 12, 5}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("ticket type order = %v; want %v", ids, want)
	}
}
