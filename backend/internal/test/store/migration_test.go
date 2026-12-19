package store_test

import (
	"testing"

	"github.com/rin2yh/go-tickets/internal/test/store"
)

// 0003 の移行は、それより前の形で入っていたイベント・券種・申込を残したまま、新しい列を埋める。
func TestEventMigrationPreservesLegacyRecords(t *testing.T) {
	db := store.Open(t)
	store.Migrate(t, db, "0001_init.sql")
	if _, err := db.Exec(`INSERT INTO events(id, name) VALUES (1, 'Legacy event'); INSERT INTO ticket_types(id, event_id, name, capacity) VALUES (2, 1, 'Legacy ticket', 3); INSERT INTO registrations(id, ticket_type_id, user_id) VALUES (4, 2, 'user_legacy')`); err != nil {
		t.Fatal(err)
	}
	store.Migrate(t, db, "0003_event_details_and_registration_periods.sql")
	var eventName, publicationStatus, registrationStatus string
	var capacity, reserved int64
	var createdAt string
	if err := db.QueryRow(`SELECT e.name, e.publication_status, e.created_at, t.capacity, t.reserved, r.status FROM events e JOIN ticket_types t ON t.event_id=e.id JOIN registrations r ON r.ticket_type_id=t.id WHERE e.id=1`).Scan(&eventName, &publicationStatus, &createdAt, &capacity, &reserved, &registrationStatus); err != nil {
		t.Fatal(err)
	}
	if eventName != "Legacy event" || publicationStatus != "draft" || capacity != 3 || reserved != 1 || registrationStatus != "active" || createdAt == "" {
		t.Fatalf("migrated legacy record: event=%q status=%q created=%q capacity=%d reserved=%d registration=%q", eventName, publicationStatus, createdAt, capacity, reserved, registrationStatus)
	}
}
