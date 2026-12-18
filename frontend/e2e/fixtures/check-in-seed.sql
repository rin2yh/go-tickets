-- QR 受付の E2E 用。registration-flow が使う券種とは分け、受付するものとキャンセルするものを用意する。
INSERT OR IGNORE INTO ticket_types(id, event_id, name, capacity, registration_starts_at, registration_ends_at) VALUES (2, 1, 'QR Check-in Local Test', 5, '2000-01-01T00:00:00Z', '2099-01-01T00:00:00Z');
INSERT OR IGNORE INTO ticket_types(id, event_id, name, capacity, registration_starts_at, registration_ends_at) VALUES (3, 1, 'QR Cancel Local Test', 5, '2000-01-01T00:00:00Z', '2099-01-01T00:00:00Z');
