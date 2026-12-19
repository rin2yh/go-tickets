package checkin

import (
	"context"
	"database/sql"
	"errors"
)

const pageSize = 50

// Check-in methods recorded in check_ins.method.
const (
	MethodName = "name"
	MethodQR   = "qr"
)

var (
	ErrNotFound  = errors.New("registration_not_found")
	ErrNotActive = errors.New("registration_not_active")
)

type Attendee struct {
	RegistrationID int64   `json:"registration_id"`
	Name           string  `json:"name"`
	TicketTypeID   int64   `json:"ticket_type_id"`
	TicketName     string  `json:"ticket_name"`
	CheckedInAt    *string `json:"checked_in_at"`
}

type Page struct {
	Items     []Attendee `json:"items"`
	Total     int64      `json:"total"`
	Active    int64      `json:"active"`
	CheckedIn int64      `json:"checked_in"`
}

type CheckIn struct {
	RegistrationID int64  `json:"registration_id"`
	CheckedInAt    string `json:"checked_in_at"`
}

//go:generate go tool mimic gen -o mock_gen_test.go . Query Command

type Query interface {
	Attendees(ctx context.Context, eventID int64, q string, page int) (Page, error)
}

type Command interface {
	CheckIn(ctx context.Context, eventID, registrationID int64, adminUserID, method string) (CheckIn, error)
	Undo(ctx context.Context, eventID, registrationID int64) error
}

type SQLQuery struct{ DB *sql.DB }
type SQLCommand struct{ DB *sql.DB }
