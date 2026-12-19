package profile

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/clerk/clerk-sdk-go/v2"
	clerkuser "github.com/clerk/clerk-sdk-go/v2/user"
)

const metadataKey = "participant_name"

//go:generate go tool mimic gen -o mock_gen_test.go . ClerkUsers

// ClerkUsers is the part of the Clerk Backend API users client the store uses.
// *clerkuser.Client satisfies it.
type ClerkUsers interface {
	Get(ctx context.Context, userID string) (*clerk.User, error)
	UpdateMetadata(ctx context.Context, userID string, params *clerkuser.UpdateMetadataParams) (*clerk.User, error)
}

// Store treats Clerk public metadata as the source of truth. The D1 row is a
// query projection so attendee pages can join names without per-row API calls.
type Store struct {
	users ClerkUsers
	db    *sql.DB
}

func NewStore(users ClerkUsers, db *sql.DB) *Store {
	return &Store{users: users, db: db}
}

func (s *Store) Name(ctx context.Context, userID string) (string, error) {
	user, err := s.users.Get(ctx, userID)
	if err != nil {
		return "", err
	}
	var metadata map[string]any
	if len(user.PublicMetadata) > 0 {
		if err := json.Unmarshal(user.PublicMetadata, &metadata); err != nil {
			return "", err
		}
	}
	name, _ := metadata[metadataKey].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil
	}
	return name, s.syncProjection(ctx, userID, name)
}

func (s *Store) Save(ctx context.Context, userID, name string) error {
	if err := s.writeMetadata(ctx, userID, name); err != nil {
		return err
	}
	return s.syncProjection(ctx, userID, name)
}

// writeMetadata stores the name in the user's Clerk public metadata.
func (s *Store) writeMetadata(ctx context.Context, userID, name string) error {
	metadata, err := json.Marshal(map[string]string{metadataKey: name})
	if err != nil {
		return err
	}
	_, err = s.users.UpdateMetadata(ctx, userID, &clerkuser.UpdateMetadataParams{PublicMetadata: (*json.RawMessage)(&metadata)})
	return err
}

func (s *Store) syncProjection(ctx context.Context, userID, name string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO participant_profiles(user_id,name) VALUES(?,?) ON CONFLICT(user_id) DO UPDATE SET name=excluded.name,updated_at=CURRENT_TIMESTAMP`, userID, name)
	return err
}
