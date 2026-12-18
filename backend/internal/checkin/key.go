package checkin

import (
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

// Key is the current QR check-in key. Version is stored with each token row and
// in check_in_key_versions; Secret never leaves the Worker.
type Key struct {
	Version string
	Secret  []byte
}

// ParseKey reads one "version:base64key" value. Errors describe the shape of the
// mistake only, so the key material never reaches logs.
func ParseKey(raw string) (*Key, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("check-in token key is empty; want version:base64key")
	}
	if strings.Contains(raw, ",") {
		return nil, errors.New("check-in token key has a comma: the comma-separated key ring is no longer supported; set only the current version:base64key")
	}
	version, encoded, ok := strings.Cut(raw, ":")
	switch {
	case !ok:
		return nil, errors.New("check-in token key has no version; want version:base64key")
	case strings.Contains(version, "="):
		return nil, errors.New("check-in token key includes a variable name (NAME=); set only version:base64key as the value")
	case !validVersion(version):
		return nil, errors.New("check-in token key version must be 1-32 characters of A-Z, a-z, 0-9, '-' or '_'")
	case strings.ContainsAny(encoded, "<>"):
		return nil, errors.New("check-in token key is still a <placeholder>; replace it with the output of openssl rand -base64 32")
	}
	secret, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errors.New("check-in token key is not base64")
	}
	if len(secret) < minKeyLength {
		return nil, fmt.Errorf("check-in token key is shorter than %d bytes", minKeyLength)
	}
	return &Key{Version: version, Secret: secret}, nil
}

// fingerprint identifies the key material recorded for a version without revealing
// it: the first 8 bytes of HMAC-SHA256(secret, "fingerprint"), hex encoded.
func (k Key) fingerprint() string {
	mac := hmac.New(sha256.New, k.Secret)
	mac.Write([]byte("fingerprint"))
	return hex.EncodeToString(mac.Sum(nil)[:8])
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
