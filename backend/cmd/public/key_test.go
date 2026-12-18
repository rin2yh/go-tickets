package main

import (
	"bytes"
	"encoding/base64"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/rin2yh/go-tickets/x/test"
)

func TestCheckInTokenKey(t *testing.T) {
	valid := "k1:" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32))
	type input struct{ raw, legacy string }
	type want struct {
		ok   bool
		logs []string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("current key", input{valid, ""}, want{ok: true}),
		testx.NewCase("only the legacy variable", input{"", valid}, want{logs: []string{"CHECK_IN_TOKEN_KEYS is no longer read", "QR check-in tokens unavailable: CHECK_IN_TOKEN_KEY is not set"}}),
		testx.NewCase("both variables", input{valid, valid}, want{ok: true, logs: []string{"delete CHECK_IN_TOKEN_KEYS"}}),
		testx.NewCase("missing key", input{"", ""}, want{logs: []string{"QR check-in tokens unavailable: CHECK_IN_TOKEN_KEY: check-in token key is empty"}}),
		testx.NewCase("legacy key ring", input{valid + "," + valid, ""}, want{logs: []string{"QR check-in tokens unavailable", "no longer supported"}}),
	).Run(func(t *testing.T, in input, want want) {
		var logs bytes.Buffer
		log.SetOutput(&logs)
		t.Cleanup(func() { log.SetOutput(os.Stderr) })
		if key := checkInTokenKey(in.raw, in.legacy); (key != nil) != want.ok {
			t.Fatalf("checkInTokenKey() = %v; want a key: %v", key, want.ok)
		}
		assertLogs(t, logs.String(), want.logs, valid)
	})
}

// assertLogs checks that every wanted line is logged and that the key never is.
func assertLogs(t *testing.T, logs string, lines []string, key string) {
	t.Helper()
	for _, line := range lines {
		if !strings.Contains(logs, line) {
			t.Fatalf("logs = %q; want %q", logs, line)
		}
	}
	if _, secret, _ := strings.Cut(key, ":"); strings.Contains(logs, secret) {
		t.Fatalf("logs %q contain key material", logs)
	}
}
