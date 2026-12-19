package event

import "context"

func (s SQLCommand) CreateEvent(ctx context.Context, input EventInput) (int64, error) {
	if input.PublicationStatus == "" {
		input.PublicationStatus = StatusDraft
	}
	result, err := s.DB.ExecContext(ctx, `INSERT INTO events(name, description, starts_at, ends_at, venue_name, venue_address, publication_status) VALUES (?, ?, ?, ?, ?, ?, ?)`, input.Name, input.Description, input.StartsAt, input.EndsAt, input.VenueName, input.VenueAddress, input.PublicationStatus)
	if err != nil {
		return 0, dbError("create event", err)
	}
	return result.LastInsertId()
}

func (s SQLCommand) UpdateEvent(ctx context.Context, id int64, input EventInput) error {
	if input.PublicationStatus == "" {
		input.PublicationStatus = StatusDraft
	}
	result, err := s.DB.ExecContext(ctx, `UPDATE events SET name = ?, description = ?, starts_at = ?, ends_at = ?, venue_name = ?, venue_address = ?, publication_status = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, input.Name, input.Description, input.StartsAt, input.EndsAt, input.VenueName, input.VenueAddress, input.PublicationStatus, id)
	if err != nil {
		return dbError("update event", err)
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

// DeleteEvent physically deletes a draft event and its ticket types. The
// events_guard_delete trigger rejects published events and ticket types with
// registrations, so the check and the deletion happen in one statement.
func (s SQLCommand) DeleteEvent(ctx context.Context, id int64) error {
	result, err := s.DB.ExecContext(ctx, `DELETE FROM events WHERE id = ?`, id)
	if err != nil {
		return dbError("delete event", err)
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
