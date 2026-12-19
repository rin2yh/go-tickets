package checkin

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/stephenafamo/bob"

	"github.com/rin2yh/go-tickets/internal/checkin/query"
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
	checkedInAt, err := query.CheckedInAt(registrationID, eventID).One(ctx, bob.NewDB(s.DB))
	if errors.Is(err, sql.ErrNoRows) {
		return CheckIn{}, ErrNotFound
	}
	if err != nil {
		return CheckIn{}, fmt.Errorf("check in lookup: %w", err)
	}
	return CheckIn{RegistrationID: registrationID, CheckedInAt: checkedInAt}, nil
}

// Undo removes the check-in. Undoing a registration that is not checked in succeeds,
// so a retried request after a lost response does not fail.
func (s SQLCommand) Undo(ctx context.Context, eventID, registrationID int64) error {
	_, err := query.EventRegistration(registrationID, eventID).One(ctx, bob.NewDB(s.DB))
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("undo check-in lookup: %w", err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM check_ins WHERE registration_id = ?`, registrationID); err != nil {
		return fmt.Errorf("undo check-in: %w", err)
	}
	return nil
}
