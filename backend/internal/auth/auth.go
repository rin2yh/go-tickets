package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	clerkhttp "github.com/clerk/clerk-sdk-go/v2/http"
	"github.com/clerk/clerk-sdk-go/v2/jwks"

	httpx "github.com/rin2yh/go-tickets/x/http"
)

var validUserID = regexp.MustCompile(`^user_[A-Za-z0-9]{1,123}$`)

// clockSkewLeeway absorbs clock differences between Clerk and the Worker.
// Without it, a token issued a moment "after" the request time (iat in the
// future) is rejected. It also accepts expired tokens for up to this long;
// Clerk session tokens live for 60 seconds.
const clockSkewLeeway = 5 * time.Second

// Authenticator verifies Clerk session tokens and stores the verified user ID
// in the request context.
type Authenticator struct {
	verify          func(http.Handler) http.Handler
	authorizedParty map[string]struct{}
}

// New creates an authenticator that uses Clerk's JWKS endpoint to verify tokens.
func New(secretKey string, authorizedParties []string, client *http.Client, clerkAPIURL string) (*Authenticator, error) {
	if strings.TrimSpace(secretKey) == "" {
		return nil, errors.New("clerk secret key is required")
	}
	parties := make(map[string]struct{}, len(authorizedParties))
	partyList := make([]string, 0, len(authorizedParties))
	for _, party := range authorizedParties {
		if party = strings.TrimSpace(party); party != "" {
			if _, exists := parties[party]; !exists {
				parties[party] = struct{}{}
				partyList = append(partyList, party)
			}
		}
	}
	if len(parties) == 0 {
		return nil, errors.New("at least one Clerk authorized party is required")
	}
	if client == nil {
		return nil, errors.New("clerk JWKS HTTP client is required")
	}

	key := secretKey
	backend := clerk.BackendConfig{Key: &key, HTTPClient: client}
	if clerkAPIURL != "" {
		backend.URL = &clerkAPIURL
	}
	config := &clerk.ClientConfig{BackendConfig: backend}
	jwksClient := jwks.NewClient(config)
	verify := clerkhttp.WithHeaderAuthorization(
		clerkhttp.JWKSClient(jwksClient),
		clerkhttp.AuthorizedPartyMatches(partyList...),
		clerkhttp.Leeway(clockSkewLeeway),
		clerkhttp.AuthorizationFailureHandler(http.HandlerFunc(unauthorized)),
	)
	return &Authenticator{verify: verify, authorizedParty: parties}, nil
}

// Wrap protects API requests while leaving these GET requests public: /health,
// /api/auth/config, /api/events and /api/events/{id}.
func (a *Authenticator) Wrap(next http.Handler) http.Handler {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isPublicRead(r) {
			next.ServeHTTP(w, r)
			return
		}
		claims, ok := clerk.SessionClaimsFromContext(r.Context())
		if !ok || claims == nil || !validUserID.MatchString(claims.Subject) || !a.hasAuthorizedParty(claims.AuthorizedParty) {
			unauthorized(w, r)
			return
		}
		ctx := httpx.WithUserID(r.Context(), claims.Subject)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
	return a.verify(handler)
}

func isPublicRead(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if r.URL.Path == "/health" || r.URL.Path == "/api/auth/config" || r.URL.Path == "/api/events" {
		return true
	}
	if !strings.HasPrefix(r.URL.Path, "/api/events/") {
		return false
	}
	segment := strings.TrimPrefix(r.URL.Path, "/api/events/")
	return segment != "" && !strings.Contains(segment, "/")
}

func (a *Authenticator) hasAuthorizedParty(party string) bool {
	_, ok := a.authorizedParty[party]
	return ok
}

// isAdmin reports whether the Clerk user ID is present in the administrators table.
func isAdmin(ctx context.Context, db *sql.DB, userID string) (bool, error) {
	var admin bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM administrators WHERE clerk_user_id = ?)", userID).Scan(&admin)
	return admin, err
}

func unauthorized(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
}

// ConfigHandler は、フロントエンドが Clerk を初期化するための公開鍵を返す。
func ConfigHandler(publishableKey string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"publishableKey": publishableKey})
	}
}

// Authenticated requires a user identity established by the Clerk authenticator.
func Authenticated(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if httpx.UserID(r) == "" {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// AdminOnly requires an authenticated user that is present in the administrators table.
func AdminOnly(db *sql.DB) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return Authenticated(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			admin, err := isAdmin(r.Context(), db, httpx.UserID(r))
			if err != nil {
				httpx.WriteError(w, http.StatusInternalServerError, "database_error")
				return
			}
			if !admin {
				httpx.WriteError(w, http.StatusForbidden, "forbidden")
				return
			}
			next.ServeHTTP(w, r)
		}))
	}
}
