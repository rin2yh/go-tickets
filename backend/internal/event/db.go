package event

import (
	"context"
	"database/sql"
	"errors"
)

var (
	ErrNotFound         = errors.New("event_not_found")
	ErrPublished        = errors.New("event_published")
	ErrHasRegistrations = errors.New("has_registrations")
)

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

// mimic v0.1.1 は -o で interface と同じディレクトリに出すと、-pkg event_test でも出力先を event と
// 見なして event.Event などの修飾を落とすため、標準出力をリダイレクトする。mimic の版を上げるときに見直す。
//go:generate sh -c "go tool mimic gen -pkg event_test . Query Command > mock_gen_test.go"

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
