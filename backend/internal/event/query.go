package event

import (
	"context"
	"fmt"

	"github.com/stephenafamo/bob"
	"github.com/stephenafamo/bob/dialect/sqlite"
	"github.com/stephenafamo/bob/dialect/sqlite/dialect"
	"github.com/stephenafamo/bob/dialect/sqlite/sm"
	"github.com/stephenafamo/scan"

	"github.com/rin2yh/go-tickets/internal/dbmodel"
	"github.com/rin2yh/go-tickets/internal/event/query"
)

func (s SQLQuery) Events(ctx context.Context) ([]Event, error) {
	return s.read(ctx, nil, false)
}

func (s SQLQuery) Event(ctx context.Context, id int64) (Event, error) {
	return s.one(ctx, id, false)
}

func (s SQLQuery) AdminEvents(ctx context.Context) ([]Event, error) {
	return s.read(ctx, nil, true)
}

func (s SQLQuery) AdminEvent(ctx context.Context, id int64) (Event, error) {
	return s.one(ctx, id, true)
}

func (s SQLQuery) one(ctx context.Context, id int64, admin bool) (Event, error) {
	items, err := s.read(ctx, &id, admin)
	if err != nil {
		return Event{}, fmt.Errorf("event query: %w", err)
	}
	if len(items) == 0 {
		return Event{}, ErrNotFound
	}
	return items[0], nil
}

func (s SQLQuery) read(ctx context.Context, id *int64, admin bool) ([]Event, error) {
	db := bob.NewDB(s.DB)
	var filters []bob.Mod[*dialect.SelectQuery]
	if id != nil {
		filters = append(filters, sm.Where(sqlite.Quote("e", "id").EQ(sqlite.Arg(*id))))
	}
	if !admin {
		filters = append(filters, sm.Where(sqlite.Quote("e", "publication_status").EQ(sqlite.S(StatusPublished))))
	}
	rows, err := query.Events().With(filters...).All(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("events query: %w", err)
	}
	// 申込の件数は管理者にだけ返す。公開の読み取りでは registrations を読まない。
	var counts map[int64]int64
	if admin {
		counts, err = registrationCounts(ctx, db, id)
		if err != nil {
			return nil, fmt.Errorf("registration counts: %w", err)
		}
	}
	items := []Event{}
	for _, row := range rows {
		if len(items) == 0 || items[len(items)-1].ID != row.ID {
			items = append(items, Event{ID: row.ID, Name: row.Name, Description: row.Description, StartsAt: row.StartsAt.Ptr(), EndsAt: row.EndsAt.Ptr(), VenueName: row.VenueName.Ptr(), VenueAddress: row.VenueAddress.Ptr(), PublicationStatus: row.PublicationStatus, TicketTypes: []TicketType{}})
		}
		ticketID, ok := row.TicketTypeID.Get()
		if !ok {
			continue
		}
		ticketType := TicketType{ID: ticketID, Name: row.TicketName.GetOrZero(), Capacity: row.Capacity.GetOrZero(), Reserved: row.Reserved.GetOrZero(), RegistrationStartsAt: row.RegistrationStartsAt.Ptr(), RegistrationEndsAt: row.RegistrationEndsAt.Ptr()}
		if admin {
			count := counts[ticketID]
			ticketType.RegistrationCount = &count
		}
		items[len(items)-1].TicketTypes = append(items[len(items)-1].TicketTypes, ticketType)
	}
	return items, nil
}

// registrationCount は、券種ごとの申込の件数（取消を含む）。
type registrationCount struct {
	TicketTypeID int64 `db:"ticket_type_id"`
	Count        int64 `db:"count"`
}

// registrationCounts は、券種 ID ごとの申込の件数を返す。eventID があればそのイベントの券種に絞る。
// 申込の無い券種は含まない。
func registrationCounts(ctx context.Context, db bob.Executor, eventID *int64) (map[int64]int64, error) {
	mods := []bob.Mod[*dialect.SelectQuery]{
		sm.Columns(dbmodel.Registrations.Columns.TicketTypeID, sqlite.F("COUNT", sqlite.Raw("*"))().As("count")),
		sm.From(dbmodel.Registrations.Name()),
		sm.GroupBy(dbmodel.Registrations.Columns.TicketTypeID),
	}
	if eventID != nil {
		mods = append(mods,
			sm.InnerJoin(dbmodel.TicketTypes.Name()).OnEQ(dbmodel.TicketTypes.Columns.ID, dbmodel.Registrations.Columns.TicketTypeID),
			sm.Where(dbmodel.TicketTypes.Columns.EventID.EQ(sqlite.Arg(*eventID))),
		)
	}
	rows, err := bob.All(ctx, db, sqlite.Select(mods...), scan.StructMapper[registrationCount]())
	if err != nil {
		return nil, err
	}
	counts := make(map[int64]int64, len(rows))
	for _, row := range rows {
		counts[row.TicketTypeID] = row.Count
	}
	return counts, nil
}
