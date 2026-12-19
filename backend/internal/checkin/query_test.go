package checkin_test

import (
	"context"
	"testing"

	"github.com/rin2yh/go-tickets/internal/checkin"
	"github.com/rin2yh/go-tickets/internal/ticket"
	"github.com/rin2yh/go-tickets/x/test"
)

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

// 名前の無い参加者は、空文字の名前として返し、名前のある参加者より前に並べる。
func TestSQLQueryAttendeesWithoutName(t *testing.T) {
	ctx := context.Background()
	db := seededDB(t)
	if _, err := db.Exec(`DELETE FROM participant_profiles WHERE user_id = 'user'`); err != nil {
		t.Fatal(err)
	}
	page, err := (checkin.SQLQuery{DB: db}).Attendees(ctx, 1, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Items[0].RegistrationID != 1 || page.Items[0].Name != "" || page.Items[1].Name != "100%_Grace" {
		t.Fatalf("Attendees() items = %#v", page.Items)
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
