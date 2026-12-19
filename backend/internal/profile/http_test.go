package profile_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rin2yh/go-tickets/internal/profile"
	httpx "github.com/rin2yh/go-tickets/x/http"
	"github.com/rin2yh/go-tickets/x/test"
)

func TestProfileHandler(t *testing.T) {
	t.Run("Get returns the profile name", func(t *testing.T) {
		s, _ := newStore(t, &profile.ClerkUsersMock{GetFunc: userWithMetadata(`{"participant_name":"Ada"}`)})
		w := httptest.NewRecorder()
		profile.NewHandler(s).Get(w, asUser(httptest.NewRequest(http.MethodGet, "/profile", nil)))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"name":"Ada"`) {
			t.Fatalf("response = %d %s", w.Code, w.Body.String())
		}
	})
	t.Run("Save persists and returns a trimmed name", func(t *testing.T) {
		s, db := newStore(t, &profile.ClerkUsersMock{UpdateMetadataFunc: updated})
		w := httptest.NewRecorder()
		profile.NewHandler(s).Save(w, asUser(httptest.NewRequest(http.MethodPost, "/profile", strings.NewReader(`{"name":"  Ada  "}`))))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"name":"Ada"`) {
			t.Fatalf("response = %d %s", w.Code, w.Body.String())
		}
		var name string
		if err := db.QueryRow(`SELECT name FROM participant_profiles WHERE user_id='user_1'`).Scan(&name); err != nil || name != "Ada" {
			t.Fatalf("projection = %q, %v", name, err)
		}
	})
	t.Run("Get maps Clerk errors to bad gateway", func(t *testing.T) {
		s, _ := newStore(t, &profile.ClerkUsersMock{GetFunc: clerkFails})
		w := httptest.NewRecorder()
		profile.NewHandler(s).Get(w, asUser(httptest.NewRequest(http.MethodGet, "/profile", nil)))
		if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "profile_unavailable") {
			t.Fatalf("response = %d %s", w.Code, w.Body.String())
		}
	})

	type input struct{ body string }
	type want struct {
		status int
		code   string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("Save malformed JSON", input{body: `{`}, want{status: http.StatusBadRequest, code: "invalid_request"}),
		testx.NewCase("Save missing name", input{body: `{"name":"  "}`}, want{status: http.StatusBadRequest, code: "invalid_name"}),
		testx.NewCase("Save name over 100 characters", input{body: `{"name":"` + strings.Repeat("a", 101) + `"}`}, want{status: http.StatusBadRequest, code: "invalid_name"}),
		testx.NewCase("Save 100 Japanese characters", input{body: `{"name":"` + strings.Repeat("あ", 100) + `"}`}, want{status: http.StatusOK}),
		testx.NewCase("Save 101 Japanese characters", input{body: `{"name":"` + strings.Repeat("あ", 101) + `"}`}, want{status: http.StatusBadRequest, code: "invalid_name"}),
		testx.NewCase("Save body over size limit", input{body: `{"name":"` + strings.Repeat("a", 4096) + `"}`}, want{status: http.StatusBadRequest, code: "invalid_request"}),
		testx.NewCase("Save body of exactly 4096 bytes", input{body: bodyOfSize(4096)}, want{status: http.StatusOK}),
		testx.NewCase("Save body of 4097 bytes", input{body: bodyOfSize(4097)}, want{status: http.StatusBadRequest, code: "invalid_request"}),
	).Run(func(t *testing.T, in input, want want) {
		s, _ := newStore(t, &profile.ClerkUsersMock{UpdateMetadataFunc: updated})
		w := httptest.NewRecorder()
		profile.NewHandler(s).Save(w, asUser(httptest.NewRequest(http.MethodPost, "/profile", strings.NewReader(in.body))))
		// 成功の本文には error が無いので、code は空と比べる。
		var body struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != want.status || body.Error != want.code {
			t.Fatalf("response = %d %s, want %d error %q", w.Code, w.Body.String(), want.status, want.code)
		}
	})
	t.Run("Save maps Clerk errors to bad gateway", func(t *testing.T) {
		s, _ := newStore(t, &profile.ClerkUsersMock{UpdateMetadataFunc: updateFails})
		w := httptest.NewRecorder()
		profile.NewHandler(s).Save(w, asUser(httptest.NewRequest(http.MethodPost, "/profile", strings.NewReader(`{"name":"Ada"}`))))
		if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "profile_unavailable") {
			t.Fatalf("response = %d %s", w.Code, w.Body.String())
		}
	})
}

// bodyOfSize は、名前 "Ada" と、長さを合わせる詰め物のフィールドを持つ、ちょうど n バイトの JSON を返す。
func bodyOfSize(n int) string {
	const head, tail = `{"name":"Ada","pad":"`, `"}`
	return head + strings.Repeat("a", n-len(head)-len(tail)) + tail
}

// asUser は、認証を通った request と同じく、利用者 ID を context に入れる。
func asUser(r *http.Request) *http.Request {
	return r.WithContext(httpx.WithUserID(r.Context(), "user_1"))
}
