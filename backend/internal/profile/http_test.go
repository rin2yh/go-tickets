package profile_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"
	clerkuser "github.com/clerk/clerk-sdk-go/v2/user"
	"github.com/rin2yh/go-tickets/internal/profile"
	"github.com/rin2yh/go-tickets/internal/test/store"
	httpx "github.com/rin2yh/go-tickets/x/http"
	"github.com/rin2yh/go-tickets/x/test"
)

var errClerk = errors.New("clerk unavailable")

func newStore(t *testing.T, users *profile.ClerkUsersMock) (*profile.Store, *sql.DB) {
	t.Helper()
	db := store.NewDB(t)
	return profile.NewStore(users, db), db
}

// userWithMetadata は Clerk の Get が返すユーザー。metadata が空なら public_metadata を持たない。
func userWithMetadata(metadata string) func(context.Context, string) (*clerk.User, error) {
	return func(context.Context, string) (*clerk.User, error) {
		user := &clerk.User{ID: "user_1"}
		if metadata != "" {
			user.PublicMetadata = json.RawMessage(metadata)
		}
		return user, nil
	}
}

func clerkFails(context.Context, string) (*clerk.User, error) { return nil, errClerk }

func updated(context.Context, string, *clerkuser.UpdateMetadataParams) (*clerk.User, error) {
	return &clerk.User{ID: "user_1"}, nil
}

func updateFails(context.Context, string, *clerkuser.UpdateMetadataParams) (*clerk.User, error) {
	return nil, errClerk
}

// savedName は UpdateMetadata に渡した public_metadata の participant_name を返す。
func savedName(t *testing.T, call profile.ClerkUsersMockUpdateMetadataCall) string {
	t.Helper()
	if call.UserID != "user_1" || call.Params == nil || call.Params.PublicMetadata == nil {
		t.Fatalf("UpdateMetadata call = %q %#v", call.UserID, call.Params)
	}
	var metadata map[string]string
	if err := json.Unmarshal(*call.Params.PublicMetadata, &metadata); err != nil {
		t.Fatalf("decode metadata update: %v", err)
	}
	return metadata["participant_name"]
}

func TestStoreNameFromClerkMetadata(t *testing.T) {
	type input struct{ metadata string }
	type want struct {
		name     string
		hasError bool
	}
	testx.NewTable[input, want](t,
		testx.NewCase("reads and trims Clerk metadata", input{metadata: `{"participant_name":"  Ada Lovelace  "}`}, want{name: "Ada Lovelace"}),
		testx.NewCase("missing name is empty", input{}, want{}),
		testx.NewCase("non-object metadata is rejected", input{metadata: `["unexpected"]`}, want{hasError: true}),
		testx.NewCase("one-byte scalar metadata is rejected", input{metadata: `1`}, want{hasError: true}),
	).Run(func(t *testing.T, in input, want want) {
		users := &profile.ClerkUsersMock{GetFunc: userWithMetadata(in.metadata)}
		s, db := newStore(t, users)
		got, err := s.Name(context.Background(), "user_1")
		if (err != nil) != want.hasError || got != want.name {
			t.Fatalf("Name() = %q, %v; want %q, hasError=%t", got, err, want.name, want.hasError)
		}
		if calls := users.GetCalls(); len(calls) != 1 || calls[0].UserID != "user_1" {
			t.Fatalf("Get calls = %#v", calls)
		}
		if calls := users.UpdateMetadataCalls(); len(calls) != 0 {
			t.Fatalf("UpdateMetadata calls = %d, want 0", len(calls))
		}
		if want.name != "" {
			var projected string
			if err := db.QueryRow(`SELECT name FROM participant_profiles WHERE user_id='user_1'`).Scan(&projected); err != nil || projected != want.name {
				t.Fatalf("projection = %q, %v; want %q", projected, err, want.name)
			}
		}
	})
}

func TestStoreNameMigratesLegacyProfile(t *testing.T) {
	type input struct{ legacy string }
	type want struct{ name string }
	testx.NewTable[input, want](t,
		testx.NewCase("migrates the legacy name to Clerk", input{legacy: "Grace Hopper"}, want{name: "Grace Hopper"}),
		testx.NewCase("trims the legacy name before migrating", input{legacy: "  Grace Hopper  "}, want{name: "Grace Hopper"}),
	).Run(func(t *testing.T, in input, want want) {
		users := &profile.ClerkUsersMock{GetFunc: userWithMetadata(""), UpdateMetadataFunc: updated}
		s, db := newStore(t, users)
		if _, err := db.Exec(`INSERT INTO participant_profiles(user_id,name) VALUES('user_1',?)`, in.legacy); err != nil {
			t.Fatal(err)
		}

		got, err := s.Name(context.Background(), "user_1")
		if err != nil || got != want.name {
			t.Fatalf("Name() = %q, %v; want %q", got, err, want.name)
		}
		calls := users.UpdateMetadataCalls()
		if len(calls) != 1 {
			t.Fatalf("UpdateMetadata calls = %d, want 1: legacy profile was not migrated to Clerk metadata", len(calls))
		}
		if got := savedName(t, calls[0]); got != want.name {
			t.Fatalf("migrated name = %q, want %q", got, want.name)
		}
		var projected string
		if err := db.QueryRow(`SELECT name FROM participant_profiles WHERE user_id='user_1'`).Scan(&projected); err != nil || projected != want.name {
			t.Fatalf("projection = %q, %v; want %q", projected, err, want.name)
		}
	})
}

func TestStoreNameErrors(t *testing.T) {
	type input struct {
		clerkFails bool
		metadata   string
		dropTable  bool
	}
	// name は失敗とともに返る名前。Clerk の名前を読めたあとの projection の失敗だけ、名前も返る（ハンドラは使わない）。
	type want struct{ name string }
	testx.NewTable[input, want](t,
		testx.NewCase("Clerk request failure", input{clerkFails: true}, want{}),
		testx.NewCase("legacy profile lookup error", input{dropTable: true}, want{}),
		testx.NewCase("projection update error", input{metadata: `{"participant_name":"Ada"}`, dropTable: true}, want{name: "Ada"}),
	).Run(func(t *testing.T, in input, want want) {
		users := &profile.ClerkUsersMock{GetFunc: userWithMetadata(in.metadata)}
		if in.clerkFails {
			users.GetFunc = clerkFails
		}
		s, db := newStore(t, users)
		if in.dropTable {
			if _, err := db.Exec(`DROP TABLE participant_profiles`); err != nil {
				t.Fatal(err)
			}
		}
		if got, err := s.Name(context.Background(), "user_1"); err == nil || got != want.name {
			t.Fatalf("Name() = %q, %v; want %q and an error", got, err, want.name)
		}
	})
}

// SQLite の trim() は空白（U+0020）しか削らないので、タブ・改行・全角空白だけの古い名前は CHECK 制約を通って D1 に残りうる。
func TestStoreNameIgnoresBlankLegacyProfile(t *testing.T) {
	type input struct{ legacy string }
	type want struct{}
	testx.NewTable[input, want](t,
		testx.NewCase("tab only", input{legacy: "\t"}, want{}),
		testx.NewCase("newline and full-width space", input{legacy: "\n\u3000"}, want{}),
	).Run(func(t *testing.T, in input, _ want) {
		users := &profile.ClerkUsersMock{GetFunc: userWithMetadata(""), UpdateMetadataFunc: updated}
		s, db := newStore(t, users)
		if _, err := db.Exec(`INSERT INTO participant_profiles(user_id,name) VALUES('user_1',?)`, in.legacy); err != nil {
			t.Fatal(err)
		}
		if got, err := s.Name(context.Background(), "user_1"); err != nil || got != "" {
			t.Fatalf("Name() = %q, %v; want empty name without an error", got, err)
		}
		if calls := users.UpdateMetadataCalls(); len(calls) != 0 {
			t.Fatalf("UpdateMetadata calls = %d, want 0: a blank legacy name must not be migrated", len(calls))
		}
	})
}

func TestStoreNameMigrationClerkFailure(t *testing.T) {
	users := &profile.ClerkUsersMock{GetFunc: userWithMetadata(""), UpdateMetadataFunc: updateFails}
	s, db := newStore(t, users)
	if _, err := db.Exec(`INSERT INTO participant_profiles(user_id,name) VALUES('user_1','Grace Hopper')`); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Name(context.Background(), "user_1"); err == nil || got != "" {
		t.Fatalf("Name() = %q, %v; want empty name and an error", got, err)
	}
}

func TestStoreSave(t *testing.T) {
	type input struct{ clerkFails bool }
	type want struct{ hasError bool }
	testx.NewTable[input, want](t,
		testx.NewCase("updates metadata and projection", input{}, want{}),
		testx.NewCase("returns Clerk failure", input{clerkFails: true}, want{hasError: true}),
	).Run(func(t *testing.T, in input, want want) {
		users := &profile.ClerkUsersMock{UpdateMetadataFunc: updated}
		if in.clerkFails {
			users.UpdateMetadataFunc = updateFails
		}
		s, db := newStore(t, users)
		err := s.Save(context.Background(), "user_1", "Ada")
		if (err != nil) != want.hasError {
			t.Fatalf("Save() error = %v, wantError=%t", err, want.hasError)
		}
		calls := users.UpdateMetadataCalls()
		if len(calls) != 1 || savedName(t, calls[0]) != "Ada" {
			t.Fatalf("UpdateMetadata calls = %#v", calls)
		}
		if !want.hasError {
			var name string
			if err := db.QueryRow(`SELECT name FROM participant_profiles WHERE user_id='user_1'`).Scan(&name); err != nil || name != "Ada" {
				t.Fatalf("projection = %q, %v", name, err)
			}
		}
	})
}

func TestProfileHandler(t *testing.T) {
	t.Run("Get returns the profile name", func(t *testing.T) {
		s, _ := newStore(t, &profile.ClerkUsersMock{GetFunc: userWithMetadata(`{"participant_name":"Ada"}`)})
		w := httptest.NewRecorder()
		profile.Handler{Store: s}.Get(w, asUser(httptest.NewRequest(http.MethodGet, "/profile", nil)))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"name":"Ada"`) {
			t.Fatalf("response = %d %s", w.Code, w.Body.String())
		}
	})
	t.Run("Save persists and returns a trimmed name", func(t *testing.T) {
		s, db := newStore(t, &profile.ClerkUsersMock{UpdateMetadataFunc: updated})
		w := httptest.NewRecorder()
		profile.Handler{Store: s}.Save(w, asUser(httptest.NewRequest(http.MethodPost, "/profile", strings.NewReader(`{"name":"  Ada  "}`))))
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
		profile.Handler{Store: s}.Get(w, asUser(httptest.NewRequest(http.MethodGet, "/profile", nil)))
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
		profile.Handler{Store: s}.Save(w, asUser(httptest.NewRequest(http.MethodPost, "/profile", strings.NewReader(in.body))))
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
		profile.Handler{Store: s}.Save(w, asUser(httptest.NewRequest(http.MethodPost, "/profile", strings.NewReader(`{"name":"Ada"}`))))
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
