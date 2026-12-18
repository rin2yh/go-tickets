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

func TestParseKeyRing(t *testing.T) {
	keys, err := checkin.ParseKeyRing(" k2:" + encodedKey(2, 32) + " , k1:" + encodedKey(1, 48))
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys[0].Version != "k2" || !bytes.Equal(keys[0].Secret, bytes.Repeat([]byte{2}, 32)) || keys[1].Version != "k1" || len(keys[1].Secret) != 48 {
		t.Fatalf("keys = %#v; want k2 (current) then k1", keys)
	}
}

func TestParseKeyRingRejects(t *testing.T) {
	type input struct{ raw string }
	type want struct{ message string }
	testx.NewTable[input, want](t,
		testx.NewCase("empty", input{""}, want{"empty"}),
		testx.NewCase("blank", input{"  "}, want{"empty"}),
		testx.NewCase("duplicate version", input{"k1:" + encodedKey(1, 32) + ",k1:" + encodedKey(2, 32)}, want{"key 2: duplicate"}),
		testx.NewCase("duplicate key", input{"k1:" + encodedKey(1, 32) + ",k2:" + encodedKey(1, 32)}, want{"key 2: duplicate"}),
		testx.NewCase("short key", input{"k1:" + encodedKey(1, 31)}, want{"key 1: key is shorter"}),
		testx.NewCase("missing version", input{":" + encodedKey(1, 32)}, want{"key 1: want version:base64key"}),
		testx.NewCase("missing separator", input{encodedKey(1, 32)}, want{"key 1: want version:base64key"}),
		testx.NewCase("invalid version", input{"k 1:" + encodedKey(1, 32)}, want{"key 1: want version:base64key"}),
		testx.NewCase("empty entry", input{"k1:" + encodedKey(1, 32) + ","}, want{"key 2: want version:base64key"}),
		testx.NewCase("not base64", input{"k1:not-base64!" + encodedKey(1, 32)}, want{"key 1: key is not base64"}),
	).Run(func(t *testing.T, in input, want want) {
		keys, err := checkin.ParseKeyRing(in.raw)
		if err == nil || keys != nil || !strings.Contains(err.Error(), want.message) {
			t.Fatalf("ParseKeyRing() = %v, %v; want error containing %q", keys, err, want.message)
		}
		for _, entry := range strings.Split(in.raw, ",") {
			if _, secret, ok := strings.Cut(entry, ":"); ok && secret != "" && strings.Contains(err.Error(), secret) {
				t.Fatalf("error %q contains key material", err)
			}
		}
	})
}
