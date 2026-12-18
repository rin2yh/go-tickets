package checkin

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const (
	minKeyLength = 32
	tokenLength  = 16
	// TokenPrefix marks the QR payload so a scanner can tell check-in tokens from other codes.
	TokenPrefix = "GTCI1:"
)

// Key is one entry of the key ring. Version is stored with each token row so the
// token can be re-derived, and Secret never leaves the Worker.
type Key struct {
	Version string
	Secret  []byte
}

// KeyRing lists the keys in priority order: the first key issues new tokens and the
// rest only name versions that are being replaced.
type KeyRing []Key

// ParseKeyRing reads "version:base64key" entries separated by commas, the current key
// first. Errors name the entry position only, so the key material never reaches logs.
func ParseKeyRing(raw string) (KeyRing, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, errors.New("check-in token key ring is empty")
	}
	entries := strings.Split(raw, ",")
	keys := make(KeyRing, 0, len(entries))
	for i, entry := range entries {
		version, encoded, ok := strings.Cut(strings.TrimSpace(entry), ":")
		if !ok || !validVersion(version) {
			return nil, fmt.Errorf("check-in token key %d: want version:base64key", i+1)
		}
		secret, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, fmt.Errorf("check-in token key %d: key is not base64", i+1)
		}
		if len(secret) < minKeyLength {
			return nil, fmt.Errorf("check-in token key %d: key is shorter than %d bytes", i+1, minKeyLength)
		}
		for _, key := range keys {
			if key.Version == version || bytes.Equal(key.Secret, secret) {
				return nil, fmt.Errorf("check-in token key %d: duplicate version or key", i+1)
			}
		}
		keys = append(keys, Key{Version: version, Secret: secret})
	}
	return keys, nil
}

func validVersion(version string) bool {
	if version == "" || len(version) > 32 {
		return false
	}
	for _, r := range version {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// deriveToken returns base64url(HMAC-SHA256(secret, salt || registrationID)[:16]),
// with the registration ID as 8 big-endian bytes.
func deriveToken(secret, salt []byte, registrationID int64) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write(salt)
	_ = binary.Write(mac, binary.BigEndian, registrationID)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:tokenLength])
}

// hashToken is the only form of the token stored in the database.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// normalizeToken accepts the QR payload with or without its prefix and reports
// whether the rest has the shape of an issued token.
func normalizeToken(raw string) (string, bool) {
	token := strings.TrimPrefix(strings.TrimSpace(raw), TokenPrefix)
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	return token, err == nil && len(decoded) == tokenLength
}
