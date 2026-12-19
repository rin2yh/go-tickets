package checkin

import (
	"context"
	"fmt"
	"strings"

	"github.com/stephenafamo/bob"
	"github.com/stephenafamo/bob/dialect/sqlite"
	"github.com/stephenafamo/bob/dialect/sqlite/dialect"
	"github.com/stephenafamo/bob/dialect/sqlite/sm"
	"github.com/stephenafamo/scan"

	"github.com/rin2yh/go-tickets/internal/checkin/query"
	"github.com/rin2yh/go-tickets/internal/dbmodel"
)

// checkInCounts は、イベントの有効な申込の件数と、そのうち受付済みの件数。
type checkInCounts struct {
	Active    int64 `db:"active"`
	CheckedIn int64 `db:"checked_in"`
}

// Attendees returns one page of active registrations of the event whose participant
// name contains q, together with event-wide check-in counts.
func (s SQLQuery) Attendees(ctx context.Context, eventID int64, q string, page int) (Page, error) {
	db := bob.NewDB(s.DB)
	var result Page
	counts, err := bob.One(ctx, db, sqlite.Select(
		sm.Columns(
			sqlite.F("COUNT", sqlite.Raw("*"))().As("active"),
			sqlite.F("COUNT", dbmodel.CheckIns.Columns.RegistrationID)().As("checked_in"),
		),
		sm.From(dbmodel.Registrations.Name()),
		sm.InnerJoin(dbmodel.TicketTypes.Name()).OnEQ(dbmodel.TicketTypes.Columns.ID, dbmodel.Registrations.Columns.TicketTypeID),
		sm.LeftJoin(dbmodel.CheckIns.Name()).OnEQ(dbmodel.CheckIns.Columns.RegistrationID, dbmodel.Registrations.Columns.ID),
		sm.Where(dbmodel.TicketTypes.Columns.EventID.EQ(sqlite.Arg(eventID))),
		sm.Where(dbmodel.Registrations.Columns.Status.EQ(sqlite.S("active"))),
	), scan.StructMapper[checkInCounts]())
	if err != nil {
		return result, fmt.Errorf("check-in counts: %w", err)
	}
	result.Active, result.CheckedIn = counts.Active, counts.CheckedIn
	// 名前の無い参加者は空文字として絞り込み・並べる。
	name := sqlite.F("COALESCE", sqlite.Quote("p", "name"), sqlite.S(""))()
	var filter bob.Mod[*dialect.SelectQuery] = sm.Where(sqlite.Raw(`? LIKE ? ESCAPE '\'`, name, "%"+escapeLike(q)+"%"))
	total, err := bob.One(ctx, db, sqlite.Select(
		sm.Columns(sqlite.F("COUNT", sqlite.Raw("*"))),
		sm.From(query.Attendees(eventID).With(filter)),
	), scan.SingleColumnMapper[int64])
	if err != nil {
		return result, fmt.Errorf("check-in total: %w", err)
	}
	result.Total = total
	rows, err := query.Attendees(eventID).With(
		filter,
		sm.OrderBy(name).Asc(),
		sm.OrderBy(sqlite.Quote("r", "id")).Asc(),
		sm.Limit(pageSize),
		sm.Offset((page-1)*pageSize),
	).All(ctx, db)
	if err != nil {
		return result, fmt.Errorf("check-in attendees: %w", err)
	}
	result.Items = make([]Attendee, 0, len(rows))
	for _, row := range rows {
		result.Items = append(result.Items, Attendee{RegistrationID: row.RegistrationID, Name: row.Name.GetOr(""), TicketTypeID: row.TicketTypeID, TicketName: row.TicketName, CheckedInAt: row.CheckedInAt.Ptr()})
	}
	return result, nil
}

func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}
