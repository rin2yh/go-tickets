-- Attendees
SELECT r.id AS registration_id, p.name, t.id AS ticket_type_id, t.name AS ticket_name, c.checked_in_at
FROM registrations r
INNER JOIN ticket_types t ON t.id = r.ticket_type_id
LEFT JOIN participant_profiles p ON p.user_id = r.user_id
LEFT JOIN check_ins c ON c.registration_id = r.id
WHERE t.event_id = ? AND r.status = 'active';

-- CheckedInAt
SELECT c.checked_in_at
FROM check_ins c
INNER JOIN registrations r ON r.id = c.registration_id
INNER JOIN ticket_types t ON t.id = r.ticket_type_id
WHERE c.registration_id = ? AND t.event_id = ?;

-- EventRegistration
SELECT r.id
FROM registrations r
INNER JOIN ticket_types t ON t.id = r.ticket_type_id
WHERE r.id = ? AND t.event_id = ?;

-- ActiveToken
SELECT k.key_version, k.salt
FROM check_in_tokens k
INNER JOIN registrations r ON r.id = k.registration_id
WHERE k.registration_id = ? AND r.user_id = ? AND r.status = 'active';
