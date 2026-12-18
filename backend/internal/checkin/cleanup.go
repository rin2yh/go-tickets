package checkin

import (
	"context"
	"fmt"
)

const (
	// retentionDays is how long the other versions' tokens keep resolving after the
	// current version is first recorded, so participants can reopen their QR code.
	retentionDays = 30
	// postponeDays postpones the deletion while a published event starts within this
	// many days, because participants may still hold QR codes of the old key.
	postponeDays = 2
)

// Cleanup is the outcome of one DeleteRetired run.
type Cleanup struct {
	Deleted int64
	// Postponed is true when an event is in progress or starts within postponeDays.
	Postponed bool
	// RetainedUntil is set while the retention period runs: the UTC time after which
	// the other versions' rows are deleted.
	RetainedUntil string
}

// DeleteRetired deletes the token rows of every version other than the current one,
// so their tokens stop resolving, once retentionDays have passed since the current
// version was first recorded. It records the current version itself, so the period
// starts at most one Cron interval after the key changes even without issuance.
func (s SQLTokens) DeleteRetired(ctx context.Context, key *Key) (Cleanup, error) {
	if key == nil {
		return Cleanup{}, ErrKeysUnavailable
	}
	if err := s.recordKey(ctx, *key); err != nil {
		return Cleanup{}, err
	}
	retention := fmt.Sprintf("+%d days", retentionDays)
	var retained bool
	var until string
	if err := s.DB.QueryRowContext(ctx, `SELECT julianday(activated_at, ?) > julianday('now'), datetime(activated_at, ?) FROM check_in_key_versions WHERE version = ?`, retention, retention, key.Version).Scan(&retained, &until); err != nil {
		return Cleanup{}, fmt.Errorf("retired check-in tokens: activation: %w", err)
	}
	if retained {
		return Cleanup{RetainedUntil: until}, nil
	}
	var postponed bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM events WHERE publication_status = 'published' AND julianday(ends_at) > julianday('now') AND julianday(starts_at) < julianday('now', ?))`, fmt.Sprintf("+%d days", postponeDays)).Scan(&postponed); err != nil {
		return Cleanup{}, fmt.Errorf("retired check-in tokens: upcoming events: %w", err)
	}
	if postponed {
		return Cleanup{Postponed: true}, nil
	}
	result, err := s.DB.ExecContext(ctx, `DELETE FROM check_in_tokens WHERE key_version <> ?`, key.Version)
	if err != nil {
		return Cleanup{}, fmt.Errorf("retired check-in tokens: delete: %w", err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return Cleanup{}, fmt.Errorf("retired check-in tokens: delete: %w", err)
	}
	return Cleanup{Deleted: deleted}, nil
}
