CREATE TABLE check_ins (
  registration_id INTEGER PRIMARY KEY REFERENCES registrations(id),
  checked_in_by TEXT NOT NULL,
  checked_in_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Only active registrations can be checked in. A conflicting insert for an
-- already checked-in registration also passes through here, which is safe
-- because a checked-in registration cannot become cancelled.
CREATE TRIGGER check_in_validate BEFORE INSERT ON check_ins
BEGIN
  SELECT RAISE(ABORT, 'registration_not_active') WHERE NOT EXISTS (
    SELECT 1 FROM registrations r WHERE r.id = NEW.registration_id AND r.status = 'active'
  );
END;

-- BEFORE triggers run ahead of registration_cancel (AFTER UPDATE), so the
-- reserved counter is never decremented for a rejected cancellation.
CREATE TRIGGER registration_cancel_checked_in BEFORE UPDATE OF status ON registrations
WHEN OLD.status = 'active' AND NEW.status = 'cancelled'
BEGIN
  SELECT RAISE(ABORT, 'checked_in') WHERE EXISTS (
    SELECT 1 FROM check_ins c WHERE c.registration_id = OLD.id
  );
END;
