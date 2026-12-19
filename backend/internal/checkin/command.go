package checkin

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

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
