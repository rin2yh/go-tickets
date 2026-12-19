package profile_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"
	clerkuser "github.com/clerk/clerk-sdk-go/v2/user"
	"github.com/rin2yh/go-tickets/internal/profile"
	"github.com/rin2yh/go-tickets/internal/test/store"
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

// D1 の participant_profiles は Clerk の名前の写しで、名前の出どころにはしない。
func TestStoreNameIgnoresProjectionWithoutClerkName(t *testing.T) {
	users := &profile.ClerkUsersMock{GetFunc: userWithMetadata("")}
	s, db := newStore(t, users)
	if _, err := db.Exec(`INSERT INTO participant_profiles(user_id,name) VALUES('user_1','Grace Hopper')`); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Name(context.Background(), "user_1"); err != nil || got != "" {
		t.Fatalf("Name() = %q, %v; want empty name without an error", got, err)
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
