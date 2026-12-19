package event

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// 公開状態。events.publication_status の値。
const (
	StatusDraft     = "draft"
	StatusPublished = "published"
)

var (
	ErrNotFound         = errors.New("event_not_found")
	ErrPublished        = errors.New("event_published")
	ErrHasRegistrations = errors.New("has_registrations")
	// ErrIncomplete は、メッセージに event_incomplete を含む誤り。いまのスキーマにこのメッセージを出すトリガー・制約は無い。
	ErrIncomplete = errors.New("event_incomplete")
	// 公開への更新で、トリガーが拒んだもの。
	ErrTicketTypesRequired       = errors.New("ticket_types_required")
	ErrInvalidRegistrationPeriod = errors.New("invalid_registration_period")
)

// dbErrors は、トリガーの RAISE(ABORT, '<メッセージ>') のメッセージを Err に対応させる。
// D1 と modernc の SQLite はどちらもエラーの文にメッセージを含めるので、文字列で照らす。
var dbErrors = []struct {
	message string
	err     error
}{
	{"event_published", ErrPublished},
	{"has_registrations", ErrHasRegistrations},
	{"event_incomplete", ErrIncomplete},
	{"ticket_types_required", ErrTicketTypesRequired},
	{"invalid_registration_period", ErrInvalidRegistrationPeriod},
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

type TicketType struct {
	ID                   int64   `json:"id"`
	Name                 string  `json:"name"`
	Capacity             int64   `json:"capacity"`
	Reserved             int64   `json:"reserved"`
	RegistrationStartsAt *string `json:"registration_starts_at"`
	RegistrationEndsAt   *string `json:"registration_ends_at"`
	// RegistrationCount includes cancelled registrations and is returned only to administrators.
	RegistrationCount *int64 `json:"registration_count,omitempty"`
}

type Event struct {
	ID                int64        `json:"id"`
	Name              string       `json:"name"`
	Description       string       `json:"description"`
	StartsAt          *string      `json:"starts_at"`
	EndsAt            *string      `json:"ends_at"`
	VenueName         *string      `json:"venue_name"`
	VenueAddress      *string      `json:"venue_address"`
	PublicationStatus string       `json:"publication_status"`
	TicketTypes       []TicketType `json:"ticket_types"`
}

type EventInput struct {
	Name              string
	Description       string
	StartsAt          *string
	EndsAt            *string
	VenueName         *string
	VenueAddress      *string
	PublicationStatus string
}

//go:generate go tool mimic gen -o mock_gen_test.go . Query Command

type Query interface {
	Events(ctx context.Context) ([]Event, error)
	Event(ctx context.Context, id int64) (Event, error)
	AdminEvents(ctx context.Context) ([]Event, error)
	AdminEvent(ctx context.Context, id int64) (Event, error)
}

type Command interface {
	CreateEvent(ctx context.Context, input EventInput) (int64, error)
	UpdateEvent(ctx context.Context, id int64, input EventInput) error
	DeleteEvent(ctx context.Context, id int64) error
}

type SQLQuery struct{ DB *sql.DB }
type SQLCommand struct{ DB *sql.DB }
