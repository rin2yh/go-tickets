package checkin

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/rin2yh/go-tickets/x/http"
)

const (
	saltLength = 16
	// maxRotationAttempts bounds the retries when other requests keep replacing the
	// same row; each lost race re-reads the winner's row, so one retry normally ends it.
	maxRotationAttempts = 3
)

var (
	ErrEventEnded      = errors.New("event_ended")
	ErrTokenNotFound   = errors.New("token_not_found")
	ErrTokenOtherEvent = errors.New("token_other_event")
	ErrKeysUnavailable = errors.New("check_in_token_unavailable")
	// ErrKeyVersionReused means the recorded fingerprint of the current version differs
	// from the configured key: a new key was registered under a version name already in use.
	ErrKeyVersionReused = fmt.Errorf("%w: key version reused with a different key", ErrKeysUnavailable)
)

// Resolution is what the check-in desk sees after scanning a QR code.
type Resolution struct {
	RegistrationID int64   `json:"registration_id"`
	Name           string  `json:"name"`
	TicketName     string  `json:"ticket_name"`
	CheckedInAt    *string `json:"checked_in_at"`
}

// SQLTokens stores one token per registration as its salt, key version and SHA-256
// hash. The token itself is never stored and is re-derived on each issue.
type SQLTokens struct{ DB *sql.DB }

// Issue returns the participant's token for the ticket type. The same token is
// returned while the row uses the current key; a row of any other version is moved
// to the current key with a new salt, which invalidates the old token.
func (s SQLTokens) Issue(ctx context.Context, userID string, ticketTypeID int64, key *Key) (string, error) {
	if key == nil {
		return "", ErrKeysUnavailable
	}
	if err := s.recordKey(ctx, *key); err != nil {
		return "", err
	}
	current := *key
	var registrationID int64
	var active, open bool
	err := s.DB.QueryRowContext(ctx, `SELECT r.id, r.status = 'active', COALESCE(julianday(e.ends_at) > julianday('now'), 0) FROM registrations r JOIN ticket_types t ON t.id = r.ticket_type_id JOIN events e ON e.id = t.event_id WHERE r.ticket_type_id = ? AND r.user_id = ?`, ticketTypeID, userID).Scan(&registrationID, &active, &open)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", ErrNotFound
	case err != nil:
		return "", fmt.Errorf("check-in token registration: %w", err)
	case !active:
		return "", ErrNotFound
	case !open:
		return "", ErrEventEnded
	}
	salt, token, err := newToken(current, registrationID)
	if err != nil {
		return "", err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO check_in_tokens(registration_id, key_version, salt, token_hash) SELECT r.id, ?, ?, ? FROM registrations r WHERE r.id = ? AND r.user_id = ? AND r.status = 'active' ON CONFLICT(registration_id) DO NOTHING`, current.Version, salt, hashToken(token), registrationID, userID); err != nil {
		return "", fmt.Errorf("check-in token insert: %w", err)
	}
	for range maxRotationAttempts {
		token, settled, err := s.currentToken(ctx, current, registrationID, userID)
		if err != nil || settled {
			return token, err
		}
	}
	return "", fmt.Errorf("check-in token of registration %d did not settle after %d attempts", registrationID, maxRotationAttempts)
}

// currentToken reads the row and returns its token when it uses the current key.
// Otherwise it moves the row to the current key; settled is false when another
// request replaced the row first, so the caller reads the winner's row again.
func (s SQLTokens) currentToken(ctx context.Context, current Key, registrationID int64, userID string) (string, bool, error) {
	var version, storedSalt string
	err := s.DB.QueryRowContext(ctx, `SELECT k.key_version, k.salt FROM check_in_tokens k JOIN registrations r ON r.id = k.registration_id WHERE k.registration_id = ? AND r.user_id = ? AND r.status = 'active'`, registrationID, userID).Scan(&version, &storedSalt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, ErrNotFound
	}
	if err != nil {
		return "", false, fmt.Errorf("check-in token lookup: %w", err)
	}
	if version == current.Version {
		salt, err := base64.RawURLEncoding.DecodeString(storedSalt)
		if err != nil {
			return "", false, fmt.Errorf("check-in token salt of registration %d: %w", registrationID, err)
		}
		return deriveToken(current.Secret, salt, registrationID), true, nil
	}
	salt, token, err := newToken(current, registrationID)
	if err != nil {
		return "", false, err
	}
	// The condition on the previous version and salt lets exactly one concurrent
	// request replace the row.
	result, err := s.DB.ExecContext(ctx, `UPDATE check_in_tokens SET key_version = ?, salt = ?, token_hash = ?, created_at = CURRENT_TIMESTAMP WHERE registration_id = ? AND key_version = ? AND salt = ?`, current.Version, salt, hashToken(token), registrationID, version, storedSalt)
	if err != nil {
		return "", false, fmt.Errorf("check-in token rotate: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return "", false, fmt.Errorf("check-in token rotate: %w", err)
	}
	if changed != 1 {
		return "", false, nil
	}
	return token, true, nil
}

// recordKey records the first sighting of the current version, which starts the
// retention period of the other versions' tokens. A version recorded with another
// fingerprint returns ErrKeyVersionReused, so tokens are never derived from a key
// that does not match the rows of its version.
func (s SQLTokens) recordKey(ctx context.Context, key Key) error {
	if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO check_in_key_versions(version, fingerprint) VALUES (?, ?)`, key.Version, key.fingerprint()); err != nil {
		return fmt.Errorf("check-in key version record: %w", err)
	}
	var fingerprint string
	if err := s.DB.QueryRowContext(ctx, `SELECT fingerprint FROM check_in_key_versions WHERE version = ?`, key.Version).Scan(&fingerprint); err != nil {
		return fmt.Errorf("check-in key version lookup: %w", err)
	}
	if fingerprint != key.fingerprint() {
		return ErrKeyVersionReused
	}
	return nil
}

func newToken(key Key, registrationID int64) (string, string, error) {
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", "", fmt.Errorf("check-in token salt: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(salt), deriveToken(key.Secret, salt, registrationID), nil
}

// Resolve finds the registration of a scanned token by its hash, so it needs no key
// and still matches tokens of an older key version. A token of
// another event is rejected before anything about its participant is returned.
func (s SQLTokens) Resolve(ctx context.Context, eventID int64, raw string) (Resolution, error) {
	token, ok := normalizeToken(raw)
	if !ok {
		return Resolution{}, ErrTokenNotFound
	}
	var result Resolution
	var tokenEventID int64
	var active, open bool
	err := s.DB.QueryRowContext(ctx, `SELECT r.id, COALESCE(p.name, ''), t.name, c.checked_in_at, t.event_id, r.status = 'active', COALESCE(julianday(e.ends_at) > julianday('now'), 0) FROM check_in_tokens k JOIN registrations r ON r.id = k.registration_id JOIN ticket_types t ON t.id = r.ticket_type_id JOIN events e ON e.id = t.event_id LEFT JOIN participant_profiles p ON p.user_id = r.user_id LEFT JOIN check_ins c ON c.registration_id = r.id WHERE k.token_hash = ?`, hashToken(token)).Scan(&result.RegistrationID, &result.Name, &result.TicketName, &result.CheckedInAt, &tokenEventID, &active, &open)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Resolution{}, ErrTokenNotFound
	case err != nil:
		return Resolution{}, fmt.Errorf("check-in token resolve: %w", err)
	case tokenEventID != eventID:
		return Resolution{}, ErrTokenOtherEvent
	case !active:
		return Resolution{}, ErrNotActive
	case !open:
		return Resolution{}, ErrEventEnded
	}
	return result, nil
}

// TokenHandler issues QR check-in tokens to participants (Public) and resolves
// scanned tokens to registrations (Admin). Admin needs no key.
type TokenHandler struct {
	tokens              SQLTokens
	key                 *Key
	authenticatedUserID func(*http.Request) string
}

func NewTokenHandler(tokens SQLTokens, key *Key, authenticatedUserID func(*http.Request) string) *TokenHandler {
	return &TokenHandler{tokens: tokens, key: key, authenticatedUserID: authenticatedUserID}
}

// Issue handles POST /api/check-in-token.
func (h *TokenHandler) Issue(w http.ResponseWriter, r *http.Request) {
	var input struct {
		TicketTypeID int64 `json:"ticket_type_id"`
	}
	if !decodeJSON(w, r, &input) || input.TicketTypeID <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	token, err := h.tokens.Issue(r.Context(), h.authenticatedUserID(r), input.TicketTypeID, h.key)
	switch {
	case err == nil:
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"token": token})
	case errors.Is(err, ErrKeyVersionReused):
		log.Printf("QR check-in tokens unavailable: version %q is already recorded with a different key; register the new key under a new version name", h.key.Version)
		httpx.WriteError(w, http.StatusServiceUnavailable, ErrKeysUnavailable.Error())
	case errors.Is(err, ErrKeysUnavailable):
		httpx.WriteError(w, http.StatusServiceUnavailable, ErrKeysUnavailable.Error())
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, ErrNotFound.Error())
	case errors.Is(err, ErrEventEnded):
		httpx.WriteError(w, http.StatusConflict, ErrEventEnded.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "database_error")
	}
}

// Resolve handles POST /api/admin/events/{id}/check-in-tokens/resolve. It only looks
// the registration up; checking in is a separate request.
func (h *TokenHandler) Resolve(w http.ResponseWriter, r *http.Request) {
	eventID, ok := pathID(w, r, "id", "invalid_event_id")
	if !ok {
		return
	}
	var input struct {
		Token string `json:"token"`
	}
	if !decodeJSON(w, r, &input) {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	result, err := h.tokens.Resolve(r.Context(), eventID, input.Token)
	switch {
	case err == nil:
		httpx.WriteJSON(w, http.StatusOK, result)
	case errors.Is(err, ErrTokenNotFound):
		httpx.WriteError(w, http.StatusNotFound, ErrTokenNotFound.Error())
	case errors.Is(err, ErrTokenOtherEvent), errors.Is(err, ErrNotActive), errors.Is(err, ErrEventEnded):
		httpx.WriteError(w, http.StatusConflict, err.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "database_error")
	}
}
