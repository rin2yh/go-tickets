package ticket

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/stephenafamo/bob"
	"github.com/stephenafamo/bob/dialect/sqlite"
	"github.com/stephenafamo/bob/dialect/sqlite/dialect"
	"github.com/stephenafamo/bob/dialect/sqlite/sm"
	"github.com/stephenafamo/scan"

	"github.com/rin2yh/go-tickets/internal/dbmodel"
	"github.com/rin2yh/go-tickets/internal/ticket/query"
)

// adminRegistrationsPageSize は、Admin の申込一覧の 1 ページの件数。
const adminRegistrationsPageSize = 50

func (s SQLQuery) Status(ctx context.Context, typeID int64) (Status, error) {
	ticketType, err := dbmodel.FindTicketType(ctx, bob.NewDB(s.DB), typeID, "id", "capacity", "reserved")
	if errors.Is(err, sql.ErrNoRows) {
		return Status{}, ErrTicketTypeNotFound
	}
	if err != nil {
		return Status{}, fmt.Errorf("status: %w", err)
	}
	return Status{TicketTypeID: ticketType.ID, Capacity: ticketType.Capacity, Reserved: ticketType.Reserved}, nil
}

// registrationCounts は、イベントの申込の件数（全体・有効・取消）。
type registrationCounts struct {
	Total     int64 `db:"total"`
	Active    int64 `db:"active"`
	Cancelled int64 `db:"cancelled"`
}

// AdminRegistrations returns one page of registrations and event-level counts.
func (s SQLQuery) AdminRegistrations(ctx context.Context, eventID int64, status, ticketID string, page int) (RegistrationPage, error) {
	db := bob.NewDB(s.DB)
	var result RegistrationPage
	capacity, err := bob.One(ctx, db, sqlite.Select(
		sm.Columns(sqlite.F("COALESCE", sqlite.F("SUM", dbmodel.TicketTypes.Columns.Capacity), sqlite.Raw("0"))),
		sm.From(dbmodel.TicketTypes.Name()),
		sm.Where(dbmodel.TicketTypes.Columns.EventID.EQ(sqlite.Arg(eventID))),
	), scan.SingleColumnMapper[int64])
	if err != nil {
		return result, err
	}
	result.Capacity = capacity
	counts, err := bob.One(ctx, db, sqlite.Select(
		sm.Columns(
			sqlite.F("COUNT", sqlite.Raw("*"))().As("total"),
			countStatus("active").As("active"),
			countStatus("cancelled").As("cancelled"),
		),
		sm.From(dbmodel.Registrations.Name()),
		sm.InnerJoin(dbmodel.TicketTypes.Name()).OnEQ(dbmodel.TicketTypes.Columns.ID, dbmodel.Registrations.Columns.TicketTypeID),
		sm.Where(dbmodel.TicketTypes.Columns.EventID.EQ(sqlite.Arg(eventID))),
	), scan.StructMapper[registrationCounts]())
	if err != nil {
		return result, err
	}
	result.Active, result.Cancelled = counts.Active, counts.Cancelled
	if status != "active" && status != "cancelled" {
		status = "active"
	}
	var filters []bob.Mod[*dialect.SelectQuery]
	if ticketID != "" && ticketID != "all" {
		filters = append(filters, sm.Where(sqlite.Quote("t", "id").EQ(sqlite.Arg(ticketID))))
	}
	total, err := bob.One(ctx, db, sqlite.Select(
		sm.Columns(sqlite.F("COUNT", sqlite.Raw("*"))),
		sm.From(query.AdminRegistrations(eventID, status).With(filters...)),
	), scan.SingleColumnMapper[int64])
	if err != nil {
		return result, err
	}
	result.Total = total
	rows, err := query.AdminRegistrations(eventID, status).With(append(filters,
		sm.OrderBy(sqlite.Quote("r", "created_at")).Asc(),
		sm.OrderBy(sqlite.Quote("r", "id")).Asc(),
		sm.Limit(adminRegistrationsPageSize),
		sm.Offset((page-1)*adminRegistrationsPageSize),
	)...).All(ctx, db)
	if err != nil {
		return result, err
	}
	result.Items = make([]AdminRegistration, 0, len(rows))
	for _, row := range rows {
		result.Items = append(result.Items, AdminRegistration{UserID: row.UserID, Name: row.Name.GetOr(""), TicketTypeID: row.TicketTypeID, TicketName: row.TicketName, CreatedAt: row.CreatedAt})
	}
	return result, nil
}

// countStatus は、申込のうち状態が status のものの件数。申込が無いときも 0 を返す。
func countStatus(status string) *dialect.Function {
	isStatus := sqlite.Case().When(dbmodel.Registrations.Columns.Status.EQ(sqlite.S(status)), sqlite.Raw("1")).Else(sqlite.Raw("0"))
	return sqlite.F("COALESCE", sqlite.F("SUM", isStatus), sqlite.Raw("0"))()
}

func (s SQLQuery) Registrations(ctx context.Context, userID string) ([]Registration, error) {
	rows, err := query.Registrations(userID).All(ctx, bob.NewDB(s.DB))
	if err != nil {
		return nil, fmt.Errorf("registrations: %w", err)
	}
	result := make([]Registration, 0, len(rows))
	for _, row := range rows {
		result = append(result, Registration{TicketTypeID: row.TicketTypeID, EventName: row.EventName, TicketName: row.TicketName, Status: row.Status, CheckedInAt: row.CheckedInAt.Ptr()})
	}
	return result, nil
}
