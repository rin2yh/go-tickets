package checkin_test

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/rin2yh/go-tickets/internal/checkin"
	"github.com/rin2yh/go-tickets/x/test"
)

// encodedKey returns a base64 key of the given length filled with b.
func encodedKey(b byte, length int) string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, length))
}

func TestParseKey(t *testing.T) {
	key, err := checkin.ParseKey(" k20261218:" + encodedKey(2, 48) + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if key.Version != "k20261218" || !bytes.Equal(key.Secret, bytes.Repeat([]byte{2}, 48)) {
		t.Fatalf("key = %#v; want version k20261218 with 48 bytes", key)
	}
}

func TestParseKeyRejects(t *testing.T) {
	type input struct{ raw string }
	type want struct{ message string }
	testx.NewTable[input, want](t,
		testx.NewCase("empty", input{""}, want{"is empty"}),
		testx.NewCase("blank", input{"  "}, want{"is empty"}),
		testx.NewCase("legacy key ring", input{"k2:" + encodedKey(2, 32) + ",k1:" + encodedKey(1, 32)}, want{"comma-separated key ring is no longer supported"}),
		testx.NewCase("trailing comma", input{"k1:" + encodedKey(1, 32) + ","}, want{"comma-separated key ring is no longer supported"}),
		testx.NewCase("key without version", input{encodedKey(1, 32)}, want{"has no version"}),
		testx.NewCase("whole line with the variable name", input{"CHECK_IN_TOKEN_KEY=k1:" + encodedKey(1, 32)}, want{"includes a variable name"}),
		testx.NewCase("whole line with the legacy variable name", input{"CHECK_IN_TOKEN_KEYS=k1:" + encodedKey(1, 32)}, want{"includes a variable name"}),
		testx.NewCase("placeholder", input{"k20261218:<openssl rand -base64 32>"}, want{"still a <placeholder>"}),
		testx.NewCase("empty version", input{":" + encodedKey(1, 32)}, want{"version must be"}),
		testx.NewCase("invalid version", input{"k 1:" + encodedKey(1, 32)}, want{"version must be"}),
		testx.NewCase("long version", input{strings.Repeat("k", 33) + ":" + encodedKey(1, 32)}, want{"version must be"}),
		testx.NewCase("not base64", input{"k1:not-base64!" + encodedKey(1, 32)}, want{"is not base64"}),
		testx.NewCase("short key", input{"k1:" + encodedKey(1, 31)}, want{"shorter than 32 bytes"}),
	).Run(func(t *testing.T, in input, want want) {
		key, err := checkin.ParseKey(in.raw)
		if err == nil || key != nil || !strings.Contains(err.Error(), want.message) {
			t.Fatalf("ParseKey() = %v, %v; want error containing %q", key, err, want.message)
		}
		for _, entry := range strings.Split(in.raw, ",") {
			if _, secret, ok := strings.Cut(entry, ":"); ok && len(secret) > 8 && strings.Contains(err.Error(), secret) {
				t.Fatalf("error %q contains key material", err)
			}
		}
	})
}
