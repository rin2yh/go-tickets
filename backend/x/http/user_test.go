package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	httpx "github.com/rin2yh/go-tickets/x/http"
	"github.com/rin2yh/go-tickets/x/test"
)

func TestUserID(t *testing.T) {
	type input struct{ userID *string }
	type want struct{ userID string }
	testx.NewTable[input, want](t,
		testx.NewCase("returns the stored user", input{new("user_1")}, want{"user_1"}),
		testx.NewCase("empty without a user", input{nil}, want{""}),
	).Run(func(t *testing.T, in input, want want) {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		if in.userID != nil {
			r = r.WithContext(httpx.WithUserID(r.Context(), *in.userID))
		}
		if got := httpx.UserID(r); got != want.userID {
			t.Fatalf("UserID = %q, want %q", got, want.userID)
		}
	})
}
