-- Registrations
SELECT r.ticket_type_id, e.name AS event_name, t.name AS ticket_name, r.status, c.checked_in_at
FROM registrations r
INNER JOIN ticket_types t ON t.id = r.ticket_type_id
INNER JOIN events e ON e.id = t.event_id
LEFT JOIN check_ins c ON c.registration_id = r.id
WHERE r.user_id = ?
ORDER BY e.id ASC, t.id ASC;

-- AdminRegistrations
SELECT r.user_id, p.name, t.id AS ticket_type_id, t.name AS ticket_name, r.created_at
FROM registrations r
INNER JOIN ticket_types t ON t.id = r.ticket_type_id
LEFT JOIN participant_profiles p ON p.user_id = r.user_id
WHERE t.event_id = ? AND r.status = ?;
