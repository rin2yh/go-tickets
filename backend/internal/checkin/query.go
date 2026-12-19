package checkin

import (
	"context"
	"fmt"
	"strings"
)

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
