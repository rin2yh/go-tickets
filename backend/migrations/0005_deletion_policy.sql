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
