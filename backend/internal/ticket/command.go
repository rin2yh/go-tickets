package ticket

import (
	"context"
	"fmt"
	"strings"

	"github.com/stephenafamo/bob/dialect/sqlite/im"
)

func (s SQLCommand) CreateTicketType(ctx context.Context, eventID int64, input TicketTypeInput) (int64, error) {
	result, err := s.DB.ExecContext(ctx, `INSERT INTO ticket_types(event_id, name, capacity, registration_starts_at, registration_ends_at) VALUES (?, ?, ?, ?, ?)`, eventID, input.Name, input.Capacity, input.RegistrationStartsAt, input.RegistrationEndsAt)
	if err != nil {
		return 0, fmt.Errorf("create ticket type: %w", err)
	}
	return result.LastInsertId()
}

func (s SQLCommand) UpdateTicketType(ctx context.Context, id int64, input TicketTypeInput) error {
	result, err := s.DB.ExecContext(ctx, `UPDATE ticket_types SET name = ?, capacity = ?, registration_starts_at = ?, registration_ends_at = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, input.Name, input.Capacity, input.RegistrationStartsAt, input.RegistrationEndsAt, id)
	if err != nil {
		return fmt.Errorf("update ticket type: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteTicketType physically deletes a ticket type. The
// ticket_types_guard_delete trigger rejects ticket types with registrations
// (including cancelled ones) and the last ticket type of a published event.
func (s SQLCommand) DeleteTicketType(ctx context.Context, id int64) error {
	result, err := s.DB.ExecContext(ctx, `DELETE FROM ticket_types WHERE id = ?`, id)
	if err != nil {
		switch {
		case strings.Contains(err.Error(), "has_registrations"):
			return ErrHasRegistrations
		case strings.Contains(err.Error(), "last_ticket_of_published_event"):
			return ErrLastTicketOfPublished
		}
		return fmt.Errorf("delete ticket type: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrTicketTypeNotFound
	}
	return nil
}

func (s SQLCommand) Register(ctx context.Context, typeID int64, userID string) error {
	// The trigger performs the conditional counter update in the same SQLite statement.
	// RAISE(ABORT) rolls the INSERT back when the UPDATE affects zero rows.
	_, err := exec(ctx, s.DB, insertQuery(im.Into("registrations", "ticket_type_id", "user_id"), im.Values(arg(typeID, userID))))
	if err != nil {
		if strings.Contains(err.Error(), "sold_out") {
			return ErrSoldOut
		}
		if strings.Contains(err.Error(), "event_unpublished") {
			return ErrUnpublished
		}
		if strings.Contains(err.Error(), "registration_not_started") {
			return ErrRegistrationNotStarted
		}
		if strings.Contains(err.Error(), "registration_ended") {
			return ErrRegistrationEnded
		}
		if strings.Contains(err.Error(), "event_ended") {
			return ErrEventEnded
		}
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return ErrDuplicate
		}
		// The ticket type may have been deleted after the participant opened the page.
		if strings.Contains(err.Error(), "ticket_type_not_found") || strings.Contains(err.Error(), "FOREIGN KEY constraint failed") {
			return ErrTicketTypeNotFound
		}
		return fmt.Errorf("register: %w", err)
	}
	return nil
}

func (s SQLCommand) Cancel(ctx context.Context, typeID int64, userID string) error {
	result, err := s.DB.ExecContext(ctx, `UPDATE registrations SET status = 'cancelled', updated_at = CURRENT_TIMESTAMP WHERE ticket_type_id = ? AND user_id = ? AND status = 'active'`, typeID, userID)
	if err != nil {
		if strings.Contains(err.Error(), "checked_in") {
			return ErrCheckedIn
		}
		return fmt.Errorf("cancel: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("cancel rows affected: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
