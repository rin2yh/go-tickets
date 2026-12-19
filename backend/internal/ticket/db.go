package ticket

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/stephenafamo/bob"
	sqdialect "github.com/stephenafamo/bob/dialect/sqlite/dialect"
	"github.com/stephenafamo/bob/expr"
)

var (
	ErrSoldOut                = errors.New("sold_out")
	ErrDuplicate              = errors.New("duplicate_registration")
	ErrNotFound               = errors.New("registration_not_found")
	ErrUnpublished            = errors.New("event_unpublished")
	ErrRegistrationNotStarted = errors.New("registration_not_started")
	ErrRegistrationEnded      = errors.New("registration_ended")
	ErrEventEnded             = errors.New("event_ended")
	ErrTicketTypeNotFound     = errors.New("ticket_type_not_found")
	ErrHasRegistrations       = errors.New("has_registrations")
	ErrLastTicketOfPublished  = errors.New("last_ticket_of_published_event")
	ErrCheckedIn              = errors.New("checked_in")
	// 券種の作成・更新で、DB の制約とトリガーが拒んだもの。
	ErrEventNotFound             = errors.New("event_not_found")
	ErrInvalidRegistrationPeriod = errors.New("invalid_registration_period")
	ErrCapacityBelowReserved     = errors.New("capacity_below_reserved_or_invalid_event")
)

// dbErrors は、トリガーの RAISE(ABORT, '<メッセージ>') と制約の誤りのメッセージを Err に対応させる。
// D1 と modernc の SQLite はどちらもエラーの文にメッセージを含めるので、文字列で照らす。
// 外部キーの誤りは券種の作成（events への参照）でだけ起きる。申込（ticket_types への参照）は、
// 先に registration_validate のトリガーが ticket_type_not_found で拒む。
var dbErrors = []struct {
	message string
	err     error
}{
	{"sold_out", ErrSoldOut},
	{"event_unpublished", ErrUnpublished},
	{"registration_not_started", ErrRegistrationNotStarted},
	{"registration_ended", ErrRegistrationEnded},
	{"event_ended", ErrEventEnded},
	{"ticket_type_not_found", ErrTicketTypeNotFound},
	{"has_registrations", ErrHasRegistrations},
	{"last_ticket_of_published_event", ErrLastTicketOfPublished},
	{"checked_in", ErrCheckedIn},
	{"invalid_registration_period", ErrInvalidRegistrationPeriod},
	{"UNIQUE constraint failed", ErrDuplicate},
	{"CHECK constraint failed", ErrCapacityBelowReserved},
	{"FOREIGN KEY constraint failed", ErrEventNotFound},
}

// dbError は、DB の誤りを dbErrors の Err に変える。表に無い誤りは op を前に付けて包む。
func dbError(op string, err error) error {
	for _, known := range dbErrors {
		if strings.Contains(err.Error(), known.message) {
			return known.err
		}
	}
	return fmt.Errorf("%s: %w", op, err)
}

type Status struct {
	TicketTypeID int64 `json:"ticket_type_id"`
	Capacity     int64 `json:"capacity"`
	Reserved     int64 `json:"reserved"`
}

type TicketTypeInput struct {
	Name                 string
	Capacity             int64
	RegistrationStartsAt *string
	RegistrationEndsAt   *string
}

type Registration struct {
	TicketTypeID int64  `json:"ticket_type_id"`
	EventName    string `json:"event_name"`
	TicketName   string `json:"ticket_name"`
	Status       string `json:"status"`
	// CheckedInAt is when the registration was checked in, or null before check-in.
	CheckedInAt *string `json:"checked_in_at"`
}

type AdminRegistration struct {
	UserID       string `json:"-"`
	Name         string `json:"name"`
	TicketTypeID int64  `json:"ticket_type_id"`
	TicketName   string `json:"ticket_name"`
	CreatedAt    string `json:"created_at"`
}
type RegistrationPage struct {
	Items     []AdminRegistration `json:"items"`
	Total     int64               `json:"total"`
	Active    int64               `json:"active"`
	Cancelled int64               `json:"cancelled"`
	Capacity  int64               `json:"capacity"`
}

// ParticipantProfile は http.go にあるが、生成物を 1 つのファイルにまとめるため、ここでいっしょに生成する。
//go:generate go tool mimic gen -o mock_gen_test.go . Query Command ParticipantProfile

type Command interface {
	Register(ctx context.Context, typeID int64, userID string) error
	Cancel(ctx context.Context, typeID int64, userID string) error
	CreateTicketType(ctx context.Context, eventID int64, input TicketTypeInput) (int64, error)
	UpdateTicketType(ctx context.Context, id int64, input TicketTypeInput) error
	DeleteTicketType(ctx context.Context, id int64) error
}

type Query interface {
	Status(ctx context.Context, typeID int64) (Status, error)
	Registrations(ctx context.Context, userID string) ([]Registration, error)
	AdminRegistrations(ctx context.Context, eventID int64, status, ticketID string, page int) (RegistrationPage, error)
}

type SQLCommand struct{ DB *sql.DB }
type SQLQuery struct{ DB *sql.DB }

var sqliteExpr = expr.Builder[sqdialect.Expression, sqdialect.Expression]{}

func arg(values ...any) sqdialect.Expression { return sqliteExpr.Arg(values...) }

func quote(names ...string) sqdialect.Expression { return sqliteExpr.Quote(names...) }

func selectQuery(mods ...bob.Mod[*sqdialect.SelectQuery]) bob.BaseQuery[*sqdialect.SelectQuery] {
	q := &sqdialect.SelectQuery{}
	for _, mod := range mods {
		mod.Apply(q)
	}
	return bob.BaseQuery[*sqdialect.SelectQuery]{Expression: q, Dialect: sqdialect.Dialect, QueryType: bob.QueryTypeSelect}
}

func insertQuery(mods ...bob.Mod[*sqdialect.InsertQuery]) bob.BaseQuery[*sqdialect.InsertQuery] {
	q := &sqdialect.InsertQuery{}
	for _, mod := range mods {
		mod.Apply(q)
	}
	return bob.BaseQuery[*sqdialect.InsertQuery]{Expression: q, Dialect: sqdialect.Dialect, QueryType: bob.QueryTypeInsert}
}

func exec(ctx context.Context, db *sql.DB, query bob.Query) (sql.Result, error) {
	sqlText, args, err := bob.Build(ctx, query)
	if err != nil {
		return nil, err
	}
	return db.ExecContext(ctx, sqlText, args...)
}
