-- E2E 専用の券種。registration-flow が使う定員 1 の 'Free Local Test' とは分ける。
-- 2・3 は QR 受付の E2E 用で、受付するものとキャンセルするもの。
-- 4 は public-event-mobile 用。registration-flow が 'Free Local Test' を埋めている間も「受付中」のままにする。
INSERT OR IGNORE INTO ticket_types(id, event_id, name, capacity, registration_starts_at, registration_ends_at) VALUES (2, 1, 'QR Check-in Local Test', 5, '2000-01-01T00:00:00Z', '2099-01-01T00:00:00Z');
INSERT OR IGNORE INTO ticket_types(id, event_id, name, capacity, registration_starts_at, registration_ends_at) VALUES (3, 1, 'QR Cancel Local Test', 5, '2000-01-01T00:00:00Z', '2099-01-01T00:00:00Z');
INSERT OR IGNORE INTO ticket_types(id, event_id, name, capacity, registration_starts_at, registration_ends_at) VALUES (4, 1, 'Mobile Browse Local Test', 5, '2000-01-01T00:00:00Z', '2099-01-01T00:00:00Z');
