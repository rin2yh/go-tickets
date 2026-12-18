package httpx

import (
	"context"
	"net/http"
)

type userIDKey struct{}

// WithUserID は、認証で確かめた利用者 ID を ctx に入れる。入れるのは認証（auth.Authenticator.Wrap）だけで、
// テストはこれで request の context に入れる。
func WithUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, userIDKey{}, userID)
}

// UserID は、WithUserID で入れた利用者 ID を返す。認証していない request では空を返す。
func UserID(r *http.Request) string {
	userID, _ := r.Context().Value(userIDKey{}).(string)
	return userID
}
