-- One QR token per registration. Only the salt and SHA-256 of the token are
-- stored; the token itself is re-derived from the key named by key_version.
CREATE TABLE check_in_tokens (
  registration_id INTEGER PRIMARY KEY REFERENCES registrations(id),
  key_version TEXT NOT NULL,
  salt TEXT NOT NULL,
  token_hash TEXT NOT NULL UNIQUE,
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE check_ins ADD COLUMN method TEXT NOT NULL DEFAULT 'name' CHECK (method IN ('name', 'qr'));
