-- Physical deletion is allowed only when no registration (active or cancelled)
-- references the ticket type. Events can be deleted only while in draft, and
-- their ticket types are deleted with them under the same guard.
CREATE TRIGGER ticket_types_guard_delete BEFORE DELETE ON ticket_types
BEGIN
  SELECT RAISE(ABORT, 'has_registrations') WHERE EXISTS (
    SELECT 1 FROM registrations r WHERE r.ticket_type_id = OLD.id
  );
  SELECT RAISE(ABORT, 'last_ticket_of_published_event') WHERE EXISTS (
    SELECT 1 FROM events e WHERE e.id = OLD.event_id AND e.publication_status = 'published'
  ) AND NOT EXISTS (
    SELECT 1 FROM ticket_types t WHERE t.event_id = OLD.event_id AND t.id != OLD.id
  );
END;

CREATE TRIGGER events_guard_delete BEFORE DELETE ON events
BEGIN
  SELECT RAISE(ABORT, 'event_published') WHERE OLD.publication_status = 'published';
  DELETE FROM ticket_types WHERE event_id = OLD.id;
END;

-- Registering for a ticket type that was deleted must report the missing ticket
-- type instead of a publication or capacity error. Recreate the validation
-- trigger so the existence check runs first.
DROP TRIGGER registration_validate;
CREATE TRIGGER registration_validate BEFORE INSERT ON registrations
WHEN NEW.status = 'active'
BEGIN
  SELECT RAISE(ABORT, 'ticket_type_not_found') WHERE NOT EXISTS (
    SELECT 1 FROM ticket_types t WHERE t.id = NEW.ticket_type_id
  );
  SELECT RAISE(ABORT, 'event_unpublished') WHERE NOT EXISTS (
    SELECT 1 FROM ticket_types t JOIN events e ON e.id = t.event_id
    WHERE t.id = NEW.ticket_type_id AND e.publication_status = 'published'
  );
  SELECT RAISE(ABORT, 'event_ended') WHERE EXISTS (
    SELECT 1 FROM ticket_types t JOIN events e ON e.id = t.event_id
    WHERE t.id = NEW.ticket_type_id AND e.publication_status = 'published'
      AND julianday(e.ends_at) <= julianday('now')
  );
  SELECT RAISE(ABORT, 'registration_not_started') WHERE EXISTS (
    SELECT 1 FROM ticket_types t JOIN events e ON e.id = t.event_id
    WHERE t.id = NEW.ticket_type_id AND e.publication_status = 'published'
      AND (t.registration_starts_at IS NULL OR julianday(t.registration_starts_at) > julianday('now'))
  );
  SELECT RAISE(ABORT, 'registration_ended') WHERE EXISTS (
    SELECT 1 FROM ticket_types t JOIN events e ON e.id = t.event_id
    WHERE t.id = NEW.ticket_type_id AND e.publication_status = 'published'
      AND t.registration_ends_at IS NOT NULL AND julianday(t.registration_ends_at) <= julianday('now')
  );
  SELECT RAISE(ABORT, 'registration_not_started') WHERE NOT EXISTS (
    SELECT 1 FROM ticket_types t JOIN events e ON e.id = t.event_id
    WHERE t.id = NEW.ticket_type_id AND e.publication_status = 'published'
      AND t.registration_starts_at IS NOT NULL AND t.registration_ends_at IS NOT NULL
      AND julianday(t.registration_starts_at) <= julianday('now')
      AND julianday(t.registration_ends_at) > julianday('now')
      AND julianday(e.ends_at) > julianday('now')
  );
END;
