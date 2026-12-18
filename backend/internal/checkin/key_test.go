package checkin_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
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
	type input struct{ raw string }
	type want struct {
		version string
		secret  []byte
	}
	testx.NewTable[input, want](t,
		testx.NewCase("trims spaces around the value", input{" k20261218:" + encodedKey(2, 48) + "\n"}, want{"k20261218", bytes.Repeat([]byte{2}, 48)}),
		testx.NewCase("32-byte key is long enough", input{"k1:" + encodedKey(1, 32)}, want{"k1", bytes.Repeat([]byte{1}, 32)}),
		testx.NewCase("32-character version with every allowed kind of character", input{"azAZ09-_" + strings.Repeat("k", 24) + ":" + encodedKey(1, 32)}, want{"azAZ09-_" + strings.Repeat("k", 24), bytes.Repeat([]byte{1}, 32)}),
	).Run(func(t *testing.T, in input, want want) {
		key, err := checkin.ParseKey(in.raw)
		if err != nil || key.Version != want.version || !bytes.Equal(key.Secret, want.secret) {
			t.Fatalf("ParseKey() = %#v, %v; want version %q with %d bytes", key, err, want.version, len(want.secret))
		}
	})
}

// 版の名前に使えない文字は、許す文字の範囲（0-9・A-Z・a-z）のすぐ外側と、'-'・'_' の前後の文字で確かめる。
func TestParseKeyRejectsVersionCharacters(t *testing.T) {
	type input struct{ char string }
	type want struct{}
	testx.NewTable[input, want](t,
		testx.NewCase("before 0", input{"/"}, want{}),
		testx.NewCase("before A", input{"@"}, want{}),
		testx.NewCase("after Z", input{"["}, want{}),
		testx.NewCase("before a", input{"`"}, want{}),
		testx.NewCase("after z", input{"{"}, want{}),
		testx.NewCase("before -", input{"+"}, want{}),
		testx.NewCase("after -", input{"."}, want{}),
		testx.NewCase("before _", input{"^"}, want{}),
		testx.NewCase("far after _", input{"~"}, want{}),
	).Run(func(t *testing.T, in input, _ want) {
		version := "k" + in.char + "1"
		key, err := checkin.ParseKey(version + ":" + encodedKey(1, 32))
		if err == nil || !strings.Contains(err.Error(), "version must be") {
			t.Fatalf("ParseKey(version %q) = %v, %v; want a version error", version, key, err)
		}
	})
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

// QR の読み取りは、この前置きでチェックインのトークンを見分ける。値を変えると配った QR が読めなくなる。
func TestTokenPrefix(t *testing.T) {
	if checkin.TokenPrefix != "GTCI1:" {
		t.Fatalf("TokenPrefix = %q, want GTCI1:", checkin.TokenPrefix)
	}
}

func hmacSHA256(secret []byte, parts ...[]byte) []byte {
	mac := hmac.New(sha256.New, secret)
	for _, part := range parts {
		mac.Write(part)
	}
	return mac.Sum(nil)
}

func TestKeyFingerprint(t *testing.T) {
	key := checkin.Key{Version: "k1", Secret: bytes.Repeat([]byte{7}, 32)}
	want := hex.EncodeToString(hmacSHA256(key.Secret, []byte("fingerprint"))[:8])
	if got := key.Fingerprint(); got != want {
		t.Fatalf("Fingerprint() = %q, want %q", got, want)
	}
}

func TestDeriveToken(t *testing.T) {
	secret, salt := bytes.Repeat([]byte{7}, 32), bytes.Repeat([]byte{9}, 16)
	id := binary.BigEndian.AppendUint64(nil, 42)
	want := base64.RawURLEncoding.EncodeToString(hmacSHA256(secret, salt, id)[:16])
	if got := checkin.DeriveToken(secret, salt, 42); got != want {
		t.Fatalf("DeriveToken() = %q, want %q", got, want)
	}
}

func TestNormalizeToken(t *testing.T) {
	ofBytes := func(n int) string { return base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{5}, n)) }
	type input struct{ raw string }
	type want struct {
		token string
		ok    bool
	}
	testx.NewTable[input, want](t,
		testx.NewCase("16-byte token", input{ofBytes(16)}, want{ofBytes(16), true}),
		testx.NewCase("QR payload with spaces", input{" " + checkin.TokenPrefix + ofBytes(16) + "\n"}, want{ofBytes(16), true}),
		testx.NewCase("15-byte token", input{ofBytes(15)}, want{ofBytes(15), false}),
		testx.NewCase("17-byte token", input{ofBytes(17)}, want{ofBytes(17), false}),
		testx.NewCase("not base64url", input{ofBytes(16)[:21] + "!"}, want{ofBytes(16)[:21] + "!", false}),
	).Run(func(t *testing.T, in input, want want) {
		if token, ok := checkin.NormalizeToken(in.raw); token != want.token || ok != want.ok {
			t.Fatalf("NormalizeToken(%q) = %q, %v; want %q, %v", in.raw, token, ok, want.token, want.ok)
		}
	})
}
