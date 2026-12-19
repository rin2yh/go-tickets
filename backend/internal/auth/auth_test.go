package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/go-jose/go-jose/v4"
	"github.com/rin2yh/go-tickets/internal/test/store"
	httpx "github.com/rin2yh/go-tickets/x/http"
	"github.com/rin2yh/go-tickets/x/test"
)

func TestAuthenticator(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	// clerk-sdk-go は JWKS を Clerk の URL と秘密鍵ごとにプロセスの中で 1 時間覚える。
	// 走るたびに新しい鍵を作るので、kid も変えて覚えた古い鍵に当たらないようにする（-count=2 など）。
	keyID := "auth-test-key-" + rand.Text()
	jwkSet, err := json.Marshal(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: keyID, Algorithm: string(jose.RS256), Use: "sig"}}})
	if err != nil {
		t.Fatal(err)
	}
	clerkAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/jwks" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer sk_test_unit" {
			http.Error(w, "missing Clerk API authorization", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jwkSet)
	}))
	defer clerkAPI.Close()

	validToken := signToken(t, key, keyID, map[string]any{
		"iss": "https://sample.clerk.accounts.dev",
		"sub": "user_Valid123",
		"sid": "sess_test",
		"azp": "http://localhost:8787",
		"iat": time.Now().Unix(),
		"nbf": time.Now().Add(-time.Second).Unix(),
		"exp": time.Now().Add(time.Minute).Unix(),
	})
	tokenParts := strings.Split(validToken, ".")
	signature := []byte(tokenParts[2])
	if signature[0] == 'A' {
		signature[0] = 'B'
	} else {
		signature[0] = 'A'
	}
	tamperedToken := tokenParts[0] + "." + tokenParts[1] + "." + string(signature)

	tests := []struct {
		name  string
		token string
		path  string
		want  int
		user  string
	}{
		{name: "valid", token: validToken, path: "/api/registrations", want: http.StatusNoContent, user: "user_Valid123"},
		{name: "missing token", path: "/api/registrations", want: http.StatusUnauthorized},
		{name: "health is public", path: "/health", want: http.StatusNoContent},
		{name: "event list is public", path: "/api/events", want: http.StatusNoContent},
		{name: "event detail is public", path: "/api/events/1", want: http.StatusNoContent},
		{name: "Clerk config is public", path: "/api/auth/config", want: http.StatusNoContent},
		{name: "invalid signature", token: tamperedToken, path: "/api/registrations", want: http.StatusUnauthorized},
		{name: "wrong party", token: signToken(t, key, keyID, map[string]any{
			"iss": "https://sample.clerk.accounts.dev", "sub": "user_Valid123", "sid": "sess_test", "azp": "https://attacker.example",
			"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
		}), path: "/api/registrations", want: http.StatusUnauthorized},
		{name: "expired", token: signToken(t, key, keyID, map[string]any{
			"iss": "https://sample.clerk.accounts.dev", "sub": "user_Valid123", "sid": "sess_test", "azp": "http://localhost:8787",
			"iat": time.Now().Add(-time.Hour).Unix(), "exp": time.Now().Add(-time.Minute).Unix(),
		}), path: "/api/registrations", want: http.StatusUnauthorized},
		{name: "issued slightly in the future", token: signToken(t, key, keyID, map[string]any{
			"iss": "https://sample.clerk.accounts.dev", "sub": "user_Valid123", "sid": "sess_test", "azp": "http://localhost:8787",
			"iat": time.Now().Add(3 * time.Second).Unix(), "exp": time.Now().Add(time.Minute).Unix(),
		}), path: "/api/registrations", want: http.StatusNoContent, user: "user_Valid123"},
		{name: "issued beyond the leeway", token: signToken(t, key, keyID, map[string]any{
			"iss": "https://sample.clerk.accounts.dev", "sub": "user_Valid123", "sid": "sess_test", "azp": "http://localhost:8787",
			"iat": time.Now().Add(10 * time.Second).Unix(), "exp": time.Now().Add(time.Minute).Unix(),
		}), path: "/api/registrations", want: http.StatusUnauthorized},
		{name: "expired within the leeway", token: signToken(t, key, keyID, map[string]any{
			"iss": "https://sample.clerk.accounts.dev", "sub": "user_Valid123", "sid": "sess_test", "azp": "http://localhost:8787",
			"iat": time.Now().Add(-time.Minute).Unix(), "exp": time.Now().Add(-2 * time.Second).Unix(),
		}), path: "/api/registrations", want: http.StatusNoContent, user: "user_Valid123"},
		{name: "expired beyond the leeway", token: signToken(t, key, keyID, map[string]any{
			"iss": "https://sample.clerk.accounts.dev", "sub": "user_Valid123", "sid": "sess_test", "azp": "http://localhost:8787",
			"iat": time.Now().Add(-time.Minute).Unix(), "exp": time.Now().Add(-10 * time.Second).Unix(),
		}), path: "/api/registrations", want: http.StatusUnauthorized},
		{name: "missing authorized party", token: signToken(t, key, keyID, map[string]any{
			"iss": "https://sample.clerk.accounts.dev", "sub": "user_Valid123", "sid": "sess_test",
			"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
		}), path: "/api/registrations", want: http.StatusUnauthorized},
		{name: "invalid subject", token: signToken(t, key, keyID, map[string]any{
			"iss": "https://sample.clerk.accounts.dev", "sub": "not-a-clerk-user", "sid": "sess_test", "azp": "http://localhost:8787",
			"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
		}), path: "/api/registrations", want: http.StatusUnauthorized},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			authenticator, err := New("sk_test_unit", []string{" http://localhost:8787 "}, http.DefaultClient, clerkAPI.URL+"/v1")
			if err != nil {
				t.Fatal(err)
			}
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := httpx.UserID(r); got != tc.user {
					t.Errorf("authenticated user = %q, want %q", got, tc.user)
				}
				w.WriteHeader(http.StatusNoContent)
			})
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			response := httptest.NewRecorder()
			authenticator.Wrap(next).ServeHTTP(response, req)
			if response.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", response.Code, tc.want, response.Body.String())
			}
		})
	}
}

func TestNewRequiresConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, secret string
		parties      []string
		client       *http.Client
	}{
		{name: "missing secret", parties: []string{"http://localhost"}, client: http.DefaultClient},
		{name: "missing party", secret: "sk_test", client: http.DefaultClient},
		{name: "empty party", secret: "sk_test", parties: []string{" "}, client: http.DefaultClient},
		{name: "missing client", secret: "sk_test", parties: []string{"http://localhost"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := New(tc.secret, tc.parties, tc.client, ""); err == nil {
				t.Fatal("New returned nil error for invalid config")
			}
		})
	}
}

func TestIsAdmin(t *testing.T) {
	db := store.NewDB(t)
	store.Seed(t, db)
	for _, tc := range []struct {
		name   string
		userID string
		want   bool
	}{
		{name: "administrator", userID: "admin", want: true},
		{name: "regular user", userID: "user", want: false},
		{name: "unknown user", userID: "missing", want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := isAdmin(context.Background(), db, tc.userID)
			if err != nil || got != tc.want {
				t.Fatalf("isAdmin(%q) = %t, %v; want %t", tc.userID, got, err, tc.want)
			}
		})
	}
}

func signToken(t *testing.T, key *rsa.PrivateKey, keyID string, claims map[string]any) string {
	t.Helper()
	options := (&jose.SignerOptions{}).WithType("JWT")
	options.WithHeader("kid", keyID)
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, options)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := signer.Sign(payload)
	if err != nil {
		t.Fatal(err)
	}
	compact, err := signed.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(compact, ".") != 2 {
		t.Fatal("invalid compact token")
	}
	return compact
}

func TestAdminOnly(t *testing.T) {
	type input struct {
		userID   string
		closedDB bool
	}
	type want struct {
		status int
		body   string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("administrator", input{userID: "admin"}, want{status: http.StatusNoContent}),
		testx.NewCase("regular user", input{userID: "user"}, want{http.StatusForbidden, `{"error":"forbidden"}` + "\n"}),
		testx.NewCase("unauthenticated", input{}, want{http.StatusUnauthorized, `{"error":"unauthorized"}` + "\n"}),
		testx.NewCase("unauthenticated skips the lookup", input{closedDB: true}, want{http.StatusUnauthorized, `{"error":"unauthorized"}` + "\n"}),
		testx.NewCase("lookup failure", input{userID: "admin", closedDB: true}, want{http.StatusInternalServerError, `{"error":"database_error"}` + "\n"}),
	).Run(func(t *testing.T, in input, want want) {
		db := store.NewDB(t)
		store.Seed(t, db)
		if in.closedDB {
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
		}
		r := httptest.NewRequest(http.MethodGet, "/api/admin/events", nil)
		if in.userID != "" {
			r = r.WithContext(httpx.WithUserID(r.Context(), in.userID))
		}
		w := httptest.NewRecorder()
		AdminOnly(db)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})).ServeHTTP(w, r)
		if w.Code != want.status || w.Body.String() != want.body {
			t.Fatalf("response = %d %q, want %d %q", w.Code, w.Body.String(), want.status, want.body)
		}
	})
}

// 公開の読み取り（GET の /health・/api/auth/config・/api/events・/api/events/{id}）の外は、トークンが無ければ 401 を返す。
func TestAuthenticatorRequiresTokenOutsidePublicReads(t *testing.T) {
	type input struct{ method, path string }
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("health accepts only GET", input{http.MethodPost, "/health"}, want{http.StatusUnauthorized}),
		testx.NewCase("event list accepts only GET", input{http.MethodDelete, "/api/events"}, want{http.StatusUnauthorized}),
		testx.NewCase("admin events", input{http.MethodGet, "/api/admin/events"}, want{http.StatusUnauthorized}),
		testx.NewCase("profile", input{http.MethodGet, "/api/profile"}, want{http.StatusUnauthorized}),
		testx.NewCase("unknown path", input{http.MethodGet, "/metrics"}, want{http.StatusUnauthorized}),
		testx.NewCase("event detail without an ID", input{http.MethodGet, "/api/events/"}, want{http.StatusUnauthorized}),
		testx.NewCase("event sub-resource", input{http.MethodGet, "/api/events/1/registrations"}, want{http.StatusUnauthorized}),
	).Run(func(t *testing.T, in input, want want) {
		authenticator, err := New("sk_test_unit", []string{"http://localhost:8787"}, http.DefaultClient, "http://127.0.0.1:0/v1")
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		authenticator.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})).ServeHTTP(w, httptest.NewRequest(in.method, in.path, nil))
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
		}
		if got := w.Header().Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}
		if got := w.Body.String(); got != `{"error":"unauthorized"}`+"\n" {
			t.Errorf("body = %q, want {\"error\":\"unauthorized\"}\\n", got)
		}
	})
}

// Clerk の検証を素通しにして、Wrap が claims の主体と azp を自分でも確かめることを試す。
func TestWrapChecksSessionClaims(t *testing.T) {
	type input struct {
		claims    *clerk.SessionClaims
		hasClaims bool
	}
	type want struct {
		status int
		user   string
	}
	validClaims := func(subject, party string) *clerk.SessionClaims {
		return &clerk.SessionClaims{
			RegisteredClaims: clerk.RegisteredClaims{Subject: subject},
			Claims:           clerk.Claims{AuthorizedParty: party},
		}
	}
	testx.NewTable[input, want](t,
		testx.NewCase("valid", input{claims: validClaims("user_Valid123", "http://localhost:8787"), hasClaims: true}, want{http.StatusNoContent, "user_Valid123"}),
		testx.NewCase("missing claims", input{}, want{status: http.StatusUnauthorized}),
		testx.NewCase("nil claims", input{hasClaims: true}, want{status: http.StatusUnauthorized}),
		testx.NewCase("invalid subject", input{claims: validClaims("not-a-clerk-user", "http://localhost:8787"), hasClaims: true}, want{status: http.StatusUnauthorized}),
		testx.NewCase("unknown authorized party", input{claims: validClaims("user_Valid123", "https://attacker.example"), hasClaims: true}, want{status: http.StatusUnauthorized}),
	).Run(func(t *testing.T, in input, want want) {
		authenticator := &Authenticator{
			verify:          func(next http.Handler) http.Handler { return next },
			authorizedParty: map[string]struct{}{"http://localhost:8787": {}},
		}
		r := httptest.NewRequest(http.MethodGet, "/api/registrations", nil)
		if in.hasClaims {
			r = r.WithContext(clerk.ContextWithSessionClaims(r.Context(), in.claims))
		}
		w := httptest.NewRecorder()
		authenticator.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got := httpx.UserID(r); got != want.user {
				t.Errorf("authenticated user = %q, want %q", got, want.user)
			}
			w.WriteHeader(http.StatusNoContent)
		})).ServeHTTP(w, r)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
		}
	})
}

// recordingTransport は、送り先を記録して JWKS を返す。外には出ない。
type recordingTransport struct {
	jwkSet []byte
	hosts  []string
}

func (rt *recordingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	rt.hosts = append(rt.hosts, r.URL.Host)
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(rt.jwkSet)),
		Request:    r,
	}, nil
}

func TestNewUsesClerkAPIByDefault(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	// 既定の URL と固定の秘密鍵では JWKS のキャッシュの範囲が毎回同じになるので、kid を走るたびに変える。
	keyID := "auth-default-url-key-" + rand.Text()
	jwkSet, err := json.Marshal(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: keyID, Algorithm: string(jose.RS256), Use: "sig"}}})
	if err != nil {
		t.Fatal(err)
	}
	transport := &recordingTransport{jwkSet: jwkSet}
	authenticator, err := New("sk_test_default_url", []string{"http://localhost:8787"}, &http.Client{Transport: transport}, "")
	if err != nil {
		t.Fatal(err)
	}
	token := signToken(t, key, keyID, map[string]any{
		"iss": "https://sample.clerk.accounts.dev", "sub": "user_Valid123", "sid": "sess_test", "azp": "http://localhost:8787",
		"iat": time.Now().Unix(), "nbf": time.Now().Add(-time.Second).Unix(), "exp": time.Now().Add(time.Minute).Unix(),
	})
	req := httptest.NewRequest(http.MethodGet, "/api/registrations", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	authenticator.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(response, req)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusNoContent, response.Body.String())
	}
	if len(transport.hosts) != 1 || transport.hosts[0] != "api.clerk.com" {
		t.Fatalf("JWKS hosts = %q, want [api.clerk.com]", transport.hosts)
	}
}

func TestConfigHandler(t *testing.T) {
	w := httptest.NewRecorder()
	ConfigHandler("pk_test_example").ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/auth/config", nil))
	if w.Code != http.StatusOK || w.Body.String() != `{"publishableKey":"pk_test_example"}`+"\n" {
		t.Fatalf("response = %d %q", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
}
