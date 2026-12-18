package main

import (
	"log"

	"github.com/rin2yh/go-tickets/internal/checkin"
)

// checkInTokenKey parses CHECK_IN_TOKEN_KEY. A missing or invalid key only disables
// token issuance (503); the logs describe the mistake, never the key.
func checkInTokenKey(raw, legacy string) *checkin.Key {
	if legacy != "" {
		log.Print("CHECK_IN_TOKEN_KEYS is no longer read; register the current key as CHECK_IN_TOKEN_KEY and delete CHECK_IN_TOKEN_KEYS")
		if raw == "" {
			log.Print("QR check-in tokens unavailable: CHECK_IN_TOKEN_KEY is not set")
			return nil
		}
	}
	key, err := checkin.ParseKey(raw)
	if err != nil {
		log.Printf("QR check-in tokens unavailable: CHECK_IN_TOKEN_KEY: %v", err)
		return nil
	}
	return key
}
