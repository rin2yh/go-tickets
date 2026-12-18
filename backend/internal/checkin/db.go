package checkin

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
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

// mimic v0.1.1 は -o で interface と同じディレクトリに出すと、-pkg checkin_test でも出力先を checkin と
// 見なして checkin.Page などの修飾を落とすため、標準出力をリダイレクトする。mimic の版を上げるときに見直す。
//go:generate sh -c "go tool mimic gen -pkg checkin_test . Query Command > mock_gen_test.go"

type Query interface {
	Attendees(ctx context.Context, eventID int64, q string, page int) (Page, error)
}

type Command interface {
	CheckIn(ctx context.Context, eventID, registrationID int64, adminUserID, method string) (CheckIn, error)
	Undo(ctx context.Context, eventID, registrationID int64) error
}

type SQLQuery struct{ DB *sql.DB }
type SQLCommand struct{ DB *sql.DB }

// Attendees returns one page of active registrations of the event whose participant
// name contains q, together with event-wide check-in counts.
func (s SQLQuery) Attendees(ctx context.Context, eventID int64, q string, page int) (Page, error) {
	var result Page
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(c.registration_id) FROM registrations r JOIN ticket_types t ON t.id = r.ticket_type_id LEFT JOIN check_ins c ON c.registration_id = r.id WHERE t.event_id = ? AND r.status = 'active'`, eventID).Scan(&result.Active, &result.CheckedIn); err != nil {
		return result, fmt.Errorf("check-in counts: %w", err)
	}
	from := ` FROM registrations r JOIN ticket_types t ON t.id = r.ticket_type_id LEFT JOIN participant_profiles p ON p.user_id = r.user_id LEFT JOIN check_ins c ON c.registration_id = r.id WHERE t.event_id = ? AND r.status = 'active' AND COALESCE(p.name, '') LIKE ? ESCAPE '\'`
	args := []any{eventID, "%" + escapeLike(q) + "%"}
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*)`+from, args...).Scan(&result.Total); err != nil {
		return result, fmt.Errorf("check-in total: %w", err)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, COALESCE(p.name, ''), t.id, t.name, c.checked_in_at`+from+` ORDER BY COALESCE(p.name, '') ASC, r.id ASC LIMIT ? OFFSET ?`, append(args, pageSize, (page-1)*pageSize)...)
	if err != nil {
		return result, fmt.Errorf("check-in attendees: %w", err)
	}
	defer func() { _ = rows.Close() }()
	result.Items = []Attendee{}
	for rows.Next() {
		var item Attendee
		if err := rows.Scan(&item.RegistrationID, &item.Name, &item.TicketTypeID, &item.TicketName, &item.CheckedInAt); err != nil {
			return result, fmt.Errorf("check-in attendees scan: %w", err)
		}
		result.Items = append(result.Items, item)
	}
	return result, rows.Err()
}

func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

// CheckIn records the check-in once, with the method (name search or QR) it came
// from. Repeating it returns the original record, so concurrent operations from
// several devices converge on a single row.
func (s SQLCommand) CheckIn(ctx context.Context, eventID, registrationID int64, adminUserID, method string) (CheckIn, error) {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO check_ins(registration_id, checked_in_by, method) SELECT r.id, ?, ? FROM registrations r JOIN ticket_types t ON t.id = r.ticket_type_id WHERE r.id = ? AND t.event_id = ? ON CONFLICT(registration_id) DO NOTHING`, adminUserID, method, registrationID, eventID)
	if err != nil {
		if strings.Contains(err.Error(), "registration_not_active") {
			return CheckIn{}, ErrNotActive
		}
		return CheckIn{}, fmt.Errorf("check in: %w", err)
	}
	result := CheckIn{RegistrationID: registrationID}
	err = s.DB.QueryRowContext(ctx, `SELECT c.checked_in_at FROM check_ins c JOIN registrations r ON r.id = c.registration_id JOIN ticket_types t ON t.id = r.ticket_type_id WHERE c.registration_id = ? AND t.event_id = ?`, registrationID, eventID).Scan(&result.CheckedInAt)
	if errors.Is(err, sql.ErrNoRows) {
		return CheckIn{}, ErrNotFound
	}
	if err != nil {
		return CheckIn{}, fmt.Errorf("check in lookup: %w", err)
	}
	return result, nil
}

// Undo removes the check-in. Undoing a registration that is not checked in succeeds,
// so a retried request after a lost response does not fail.
func (s SQLCommand) Undo(ctx context.Context, eventID, registrationID int64) error {
	var exists bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM registrations r JOIN ticket_types t ON t.id = r.ticket_type_id WHERE r.id = ? AND t.event_id = ?)`, registrationID, eventID).Scan(&exists); err != nil {
		return fmt.Errorf("undo check-in lookup: %w", err)
	}
	if !exists {
		return ErrNotFound
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM check_ins WHERE registration_id = ?`, registrationID); err != nil {
		return fmt.Errorf("undo check-in: %w", err)
	}
	return nil
}
