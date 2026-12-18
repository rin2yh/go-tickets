package checkin

import (
	"context"
	"fmt"
	"strings"
)

// DeleteRetired deletes the token rows whose key version has left the key ring, so
// their tokens stop resolving. It postpones the deletion while a published event is
// in progress or starts within two days, because participants may still hold QR
// codes of the retired key. An empty key ring deletes nothing.
func (s SQLTokens) DeleteRetired(ctx context.Context, keys KeyRing) (deleted int64, postponed bool, err error) {
	if len(keys) == 0 {
		return 0, false, ErrKeysUnavailable
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM events WHERE publication_status = 'published' AND julianday(ends_at) > julianday('now') AND julianday(starts_at) < julianday('now', '+2 days'))`).Scan(&postponed); err != nil {
		return 0, false, fmt.Errorf("retired check-in tokens: upcoming events: %w", err)
	}
	if postponed {
		return 0, true, nil
	}
	versions := make([]any, len(keys))
	for i, key := range keys {
		versions[i] = key.Version
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(keys)), ", ")
	result, err := s.DB.ExecContext(ctx, `DELETE FROM check_in_tokens WHERE key_version NOT IN (`+placeholders+`)`, versions...)
	if err != nil {
		return 0, false, fmt.Errorf("retired check-in tokens: delete: %w", err)
	}
	deleted, err = result.RowsAffected()
	if err != nil {
		return 0, false, fmt.Errorf("retired check-in tokens: delete: %w", err)
	}
	return deleted, false, nil
}
