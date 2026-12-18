package event_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rin2yh/go-tickets/internal/auth"
	"github.com/rin2yh/go-tickets/internal/event"
	"github.com/rin2yh/go-tickets/internal/test/store"
	httpx "github.com/rin2yh/go-tickets/x/http"
	"github.com/rin2yh/go-tickets/x/test"
)

// eventMux は、cmd/public・cmd/admin と同じ形で event のハンドラをルートに載せる。管理者の判定は本物の SQLite で行い、
// user_admin だけを administrators に入れる。
func eventMux(t *testing.T, query event.Query, command event.Command) *http.ServeMux {
	t.Helper()
	db := store.NewDB(t)
	if _, err := db.Exec(`INSERT INTO administrators(clerk_user_id) VALUES ('user_admin')`); err != nil {
		t.Fatal(err)
	}
	h := event.NewHandler(query, command)
	adminOnly := auth.AdminOnly(db)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/events", h.Events)
	mux.HandleFunc("GET /api/events/{id}", h.Event)
	mux.Handle("GET /api/admin/events", adminOnly(http.HandlerFunc(h.AdminEvents)))
	mux.Handle("GET /api/admin/events/{id}", adminOnly(http.HandlerFunc(h.AdminEvent)))
	mux.Handle("POST /api/events", adminOnly(http.HandlerFunc(h.CreateEvent)))
	mux.Handle("PUT /api/events/{id}", adminOnly(http.HandlerFunc(h.UpdateEvent)))
	mux.Handle("DELETE /api/events/{id}", adminOnly(http.HandlerFunc(h.DeleteEvent)))
	return mux
}

// serveAs は、user が空でなければ認証を通った request と同じく利用者 ID を context に入れて mux に渡す。
func serveAs(mux http.Handler, method, path, body, user string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if user != "" {
		r = r.WithContext(httpx.WithUserID(r.Context(), user))
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

func TestEventRoutes(t *testing.T) {
	type input struct{ method, path, body, user string }
	type want struct {
		status int
		code   string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("events are public", input{method: http.MethodGet, path: "/api/events"}, want{status: http.StatusOK}),
		testx.NewCase("event detail is public", input{method: http.MethodGet, path: "/api/events/1"}, want{status: http.StatusOK}),
		testx.NewCase("admin events are restricted", input{method: http.MethodGet, path: "/api/admin/events", user: "user_admin"}, want{status: http.StatusOK}),
		testx.NewCase("admin events reject regular users", input{method: http.MethodGet, path: "/api/admin/events", user: "user_regular"}, want{status: http.StatusForbidden, code: "forbidden"}),
		testx.NewCase("admin events reject unauthenticated", input{method: http.MethodGet, path: "/api/admin/events"}, want{status: http.StatusUnauthorized}),
		testx.NewCase("create event", input{method: http.MethodPost, path: "/api/events", body: `{"name":" GoConf "}`, user: "user_admin"}, want{status: http.StatusCreated}),
		testx.NewCase("draft requires event name", input{method: http.MethodPost, path: "/api/events", body: `{}`, user: "user_admin"}, want{status: http.StatusBadRequest}),
		testx.NewCase("published event requires details", input{method: http.MethodPost, path: "/api/events", body: `{"publication_status":"published"}`, user: "user_admin"}, want{status: http.StatusBadRequest}),
		testx.NewCase("reject equal event datetime boundary", input{method: http.MethodPost, path: "/api/events", body: `{"name":"Event","description":"Details","starts_at":"2027-01-01T00:00:00.000Z","ends_at":"2027-01-01T00:00:00Z","publication_status":"published"}`, user: "user_admin"}, want{status: http.StatusBadRequest}),
		testx.NewCase("management requires administrator", input{method: http.MethodPost, path: "/api/events", body: `{"name":"GoConf"}`, user: "user_regular"}, want{status: http.StatusForbidden, code: "forbidden"}),
		testx.NewCase("edit event", input{method: http.MethodPut, path: "/api/events/1", body: `{"name":"GoConf 2027"}`, user: "user_admin"}, want{status: http.StatusOK}),
		testx.NewCase("event deleted", input{method: http.MethodDelete, path: "/api/events/1", user: "user_admin"}, want{status: http.StatusNoContent}),
		testx.NewCase("delete rejects regular user", input{method: http.MethodDelete, path: "/api/events/1", user: "user_regular"}, want{status: http.StatusForbidden, code: "forbidden"}),
		testx.NewCase("delete rejects invalid id", input{method: http.MethodDelete, path: "/api/events/nope", user: "user_admin"}, want{status: http.StatusBadRequest, code: "invalid_event_id"}),
	).Run(func(t *testing.T, in input, want want) {
		query := queryReturning(event.Event{ID: 1, Name: "Event"}, []event.Event{{ID: 1, Name: "Event"}}, nil)
		w := serveAs(eventMux(t, query, commandReturning(nil)), in.method, in.path, in.body, in.user)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
		}
		if want.code != "" && !strings.Contains(w.Body.String(), `"error":"`+want.code+`"`) {
			t.Fatalf("body = %s, want code %q", w.Body.String(), want.code)
		}
	})
}

func TestDeleteEventErrors(t *testing.T) {
	type input struct{ err error }
	type want struct {
		status int
		code   string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("already deleted", input{event.ErrNotFound}, want{http.StatusNotFound, "not_found"}),
		testx.NewCase("published", input{event.ErrPublished}, want{http.StatusConflict, "event_published"}),
		testx.NewCase("has registrations", input{event.ErrHasRegistrations}, want{http.StatusConflict, "has_registrations"}),
		testx.NewCase("database error", input{errors.New("db")}, want{http.StatusInternalServerError, "database_error"}),
	).Run(func(t *testing.T, in input, want want) {
		command := commandReturning(in.err)
		w := serveAs(eventMux(t, &event.QueryMock{}, command), http.MethodDelete, "/api/events/1", "", "user_admin")
		if w.Code != want.status || !strings.Contains(w.Body.String(), `"error":"`+want.code+`"`) {
			t.Fatalf("response = %d %s, want %d %q", w.Code, w.Body.String(), want.status, want.code)
		}
		if calls := command.DeleteEventCalls(); len(calls) != 1 || calls[0].ID != 1 {
			t.Fatalf("DeleteEvent calls = %+v", calls)
		}
	})
}
