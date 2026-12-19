-- Events
SELECT e.id, e.name, e.description, e.starts_at, e.ends_at, e.venue_name, e.venue_address, e.publication_status, t.id AS ticket_type_id, t.name AS ticket_name, t.capacity, t.reserved, t.registration_starts_at, t.registration_ends_at
FROM events e
LEFT JOIN ticket_types t ON t.event_id = e.id
ORDER BY e.id ASC, t.id ASC;
