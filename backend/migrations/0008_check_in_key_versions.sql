-- QR check-in key versions as first seen by the Public Worker. activated_at starts
-- the retention period of the previous versions' tokens, and fingerprint (8 bytes of
-- an HMAC of the key, never the key) detects a new key registered under an old name.
CREATE TABLE check_in_key_versions (
  version TEXT PRIMARY KEY,
  fingerprint TEXT NOT NULL,
  activated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
