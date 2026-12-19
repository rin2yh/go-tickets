package checkin_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rin2yh/go-tickets/internal/auth"
	"github.com/rin2yh/go-tickets/internal/checkin"
	"github.com/rin2yh/go-tickets/internal/ticket"
	httpx "github.com/rin2yh/go-tickets/x/http"
	"github.com/rin2yh/go-tickets/x/test"
)

func testMux(db *sql.DB, queries checkin.Query, commands checkin.Command) *http.ServeMux {
	h := checkin.NewHandler(queries, commands)
	adminOnly := auth.AdminOnly(db)
	mux := http.NewServeMux()
	mux.Handle("GET /api/admin/events/{id}/check-ins", adminOnly(http.HandlerFunc(h.Attendees)))
	mux.Handle("PUT /api/admin/events/{id}/registrations/{registrationId}/check-in", adminOnly(http.HandlerFunc(h.CheckIn)))
	mux.Handle("DELETE /api/admin/events/{id}/registrations/{registrationId}/check-in", adminOnly(http.HandlerFunc(h.Undo)))
	return mux
}

func serve(mux *http.ServeMux, method, path, user string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, asUser(r, user))
	return w
}

// asUser は、認証を通った request と同じく、利用者 ID を context に入れる。user が空なら認証していない request のまま返す。
func asUser(r *http.Request, user string) *http.Request {
	if user == "" {
		return r
	}
	return r.WithContext(httpx.WithUserID(r.Context(), user))
}

func sqlMux(t *testing.T) (*sql.DB, *http.ServeMux) {
	t.Helper()
	db := seededDB(t)
	if err := (ticket.SQLCommand{DB: db}).Cancel(context.Background(), 11, "other"); err != nil {
		t.Fatal(err)
	}
	return db, testMux(db, checkin.SQLQuery{DB: db}, checkin.SQLCommand{DB: db})
}

func TestCheckInHandler(t *testing.T) {
	type input struct{ method, path, user string }
	type want struct {
		status int
		error  string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("checks in an active registration", input{http.MethodPut, "/api/admin/events/1/registrations/1/check-in", "admin"}, want{status: http.StatusOK}),
		testx.NewCase("rejects a registration of another event", input{http.MethodPut, "/api/admin/events/1/registrations/2/check-in", "admin"}, want{http.StatusNotFound, "registration_not_found"}),
		testx.NewCase("rejects a missing registration", input{http.MethodPut, "/api/admin/events/1/registrations/404/check-in", "admin"}, want{http.StatusNotFound, "registration_not_found"}),
		testx.NewCase("rejects a cancelled registration", input{http.MethodPut, "/api/admin/events/1/registrations/3/check-in", "admin"}, want{http.StatusConflict, "registration_not_active"}),
		testx.NewCase("rejects an invalid registration id", input{http.MethodPut, "/api/admin/events/1/registrations/0/check-in", "admin"}, want{http.StatusBadRequest, "invalid_registration_id"}),
		testx.NewCase("rejects an invalid event id", input{http.MethodPut, "/api/admin/events/x/registrations/1/check-in", "admin"}, want{http.StatusBadRequest, "invalid_event_id"}),
		testx.NewCase("rejects a regular user", input{http.MethodPut, "/api/admin/events/1/registrations/1/check-in", "user"}, want{http.StatusForbidden, "forbidden"}),
		testx.NewCase("rejects an unauthenticated request", input{http.MethodPut, "/api/admin/events/1/registrations/1/check-in", ""}, want{http.StatusUnauthorized, "unauthorized"}),
		testx.NewCase("undo rejects a registration of another event", input{http.MethodDelete, "/api/admin/events/1/registrations/2/check-in", "admin"}, want{http.StatusNotFound, "registration_not_found"}),
		testx.NewCase("undo rejects a regular user", input{http.MethodDelete, "/api/admin/events/1/registrations/1/check-in", "user"}, want{http.StatusForbidden, "forbidden"}),
		testx.NewCase("list rejects a regular user", input{http.MethodGet, "/api/admin/events/1/check-ins", "user"}, want{http.StatusForbidden, "forbidden"}),
		testx.NewCase("list rejects an invalid page", input{http.MethodGet, "/api/admin/events/1/check-ins?page=0", "admin"}, want{http.StatusBadRequest, "invalid_page"}),
		testx.NewCase("list accepts the first page", input{http.MethodGet, "/api/admin/events/1/check-ins?page=1", "admin"}, want{status: http.StatusOK}),
		testx.NewCase("list rejects an invalid event id", input{http.MethodGet, "/api/admin/events/x/check-ins", "admin"}, want{http.StatusBadRequest, "invalid_event_id"}),
		testx.NewCase("list accepts a 100-character query", input{http.MethodGet, "/api/admin/events/1/check-ins?q=" + strings.Repeat("a", 100), "admin"}, want{status: http.StatusOK}),
		testx.NewCase("list rejects a 101-character query", input{http.MethodGet, "/api/admin/events/1/check-ins?q=" + strings.Repeat("a", 101), "admin"}, want{http.StatusBadRequest, "invalid_query"}),
		testx.NewCase("rejects a negative event id", input{http.MethodPut, "/api/admin/events/-1/registrations/1/check-in", "admin"}, want{http.StatusBadRequest, "invalid_event_id"}),
		testx.NewCase("reads ids in base 10", input{http.MethodPut, "/api/admin/events/9/registrations/1/check-in", "admin"}, want{http.StatusNotFound, "registration_not_found"}),
		testx.NewCase("rejects a non-decimal id", input{http.MethodPut, "/api/admin/events/1a/registrations/1/check-in", "admin"}, want{http.StatusBadRequest, "invalid_event_id"}),
		testx.NewCase("accepts the largest 64-bit id", input{http.MethodPut, "/api/admin/events/9223372036854775807/registrations/1/check-in", "admin"}, want{http.StatusNotFound, "registration_not_found"}),
		testx.NewCase("undo rejects an invalid registration id", input{http.MethodDelete, "/api/admin/events/1/registrations/0/check-in", "admin"}, want{http.StatusBadRequest, "invalid_registration_id"}),
	).Run(func(t *testing.T, in input, want want) {
		_, mux := sqlMux(t)
		w := serve(mux, in.method, in.path, in.user)
		var body map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("response is not JSON: %s", w.Body.String())
		}
		if w.Code != want.status || (want.error != "" && body["error"] != want.error) {
			t.Fatalf("response = %d %s; want %d %q", w.Code, w.Body.String(), want.status, want.error)
		}
	})
}

func TestCheckInHandlerIsIdempotent(t *testing.T) {
	db, mux := sqlMux(t)
	var first, second checkin.CheckIn
	for _, result := range []*checkin.CheckIn{&first, &second} {
		w := serve(mux, http.MethodPut, "/api/admin/events/1/registrations/1/check-in", "admin")
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d: %s", w.Code, w.Body.String())
		}
		if err := json.Unmarshal(w.Body.Bytes(), result); err != nil {
			t.Fatal(err)
		}
	}
	if first.CheckedInAt == "" || second != first {
		t.Fatalf("check-ins = %#v, %#v; want the original record twice", first, second)
	}
	var checkedInBy string
	if err := db.QueryRow(`SELECT checked_in_by FROM check_ins WHERE registration_id = 1`).Scan(&checkedInBy); err != nil || checkedInBy != "admin" {
		t.Fatalf("checked_in_by = %q, %v", checkedInBy, err)
	}

	list := serve(mux, http.MethodGet, "/api/admin/events/1/check-ins?q=Ada", "admin")
	var page checkin.Page
	if err := json.Unmarshal(list.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Active != 1 || page.CheckedIn != 1 || len(page.Items) != 1 || page.Items[0].CheckedInAt == nil || *page.Items[0].CheckedInAt != first.CheckedInAt {
		t.Fatalf("list = %s", list.Body.String())
	}

	for range 2 {
		if w := serve(mux, http.MethodDelete, "/api/admin/events/1/registrations/1/check-in", "admin"); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"checked_in_at":null,"registration_id":1}` {
			t.Fatalf("undo = %d %s", w.Code, w.Body.String())
		}
	}
	if err := (ticket.SQLCommand{DB: db}).Cancel(context.Background(), 12, "user"); err != nil {
		t.Fatalf("cancel after undo: %v", err)
	}
}

func emptyAttendees(context.Context, int64, string, int) (checkin.Page, error) {
	return checkin.Page{Items: []checkin.Attendee{}}, nil
}

func TestAttendeesHandlerForwardsQuery(t *testing.T) {
	type input struct{ path string }
	type want struct {
		status int
		q      string
		page   int
	}
	testx.NewTable[input, want](t,
		testx.NewCase("defaults page", input{"/api/admin/events/7/check-ins"}, want{http.StatusOK, "", 1}),
		testx.NewCase("trims query and forwards page", input{"/api/admin/events/7/check-ins?q=%20Ada%20&page=3"}, want{http.StatusOK, "Ada", 3}),
	).Run(func(t *testing.T, in input, want want) {
		db := seededDB(t)
		query := &checkin.QueryMock{AttendeesFunc: emptyAttendees}
		w := serve(testMux(db, query, &checkin.CommandMock{}), http.MethodGet, in.path, "admin")
		calls := query.AttendeesCalls()
		if w.Code != want.status || len(calls) != 1 {
			t.Fatalf("status = %d, calls = %d", w.Code, len(calls))
		}
		if got := calls[0]; got.EventID != 7 || got.Q != want.q || got.Page != want.page {
			t.Fatalf("args = %d %q %d", got.EventID, got.Q, got.Page)
		}
	})
}

func TestCheckInHandlerDatabaseErrors(t *testing.T) {
	type input struct{ method, path string }
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("list", input{http.MethodGet, "/api/admin/events/1/check-ins"}, want{http.StatusInternalServerError}),
		testx.NewCase("check in", input{http.MethodPut, "/api/admin/events/1/registrations/1/check-in"}, want{http.StatusInternalServerError}),
		testx.NewCase("undo", input{http.MethodDelete, "/api/admin/events/1/registrations/1/check-in"}, want{http.StatusInternalServerError}),
	).Run(func(t *testing.T, in input, want want) {
		db := seededDB(t)
		failure := errors.New("db")
		query := &checkin.QueryMock{AttendeesFunc: func(context.Context, int64, string, int) (checkin.Page, error) {
			return checkin.Page{}, failure
		}}
		command := &checkin.CommandMock{
			CheckInFunc: func(context.Context, int64, int64, string, string) (checkin.CheckIn, error) {
				return checkin.CheckIn{}, failure
			},
			UndoFunc: func(context.Context, int64, int64) error { return failure },
		}
		w := serve(testMux(db, query, command), in.method, in.path, "admin")
		if w.Code != want.status || !strings.Contains(w.Body.String(), `"database_error"`) {
			t.Fatalf("response = %d %s; want %d database_error", w.Code, w.Body.String(), want.status)
		}
	})
}

// 応答の JSON の名前は Admin の画面が読む。名前を変えると画面が値を読めなくなる。
func TestHandlerResponseFields(t *testing.T) {
	checkedInAt := "2026-12-18 10:00:00"
	query := &checkin.QueryMock{AttendeesFunc: func(context.Context, int64, string, int) (checkin.Page, error) {
		return checkin.Page{Items: []checkin.Attendee{{RegistrationID: 1, Name: "Ada", TicketTypeID: 12, TicketName: "Zed", CheckedInAt: &checkedInAt}}, Total: 1, Active: 2, CheckedIn: 1}, nil
	}}
	command := &checkin.CommandMock{CheckInFunc: func(context.Context, int64, int64, string, string) (checkin.CheckIn, error) {
		return checkin.CheckIn{RegistrationID: 1, CheckedInAt: checkedInAt}, nil
	}}
	type input struct{ method, path string }
	type want struct{ body string }
	testx.NewTable[input, want](t,
		testx.NewCase("attendees", input{http.MethodGet, "/api/admin/events/1/check-ins"},
			want{`{"items":[{"registration_id":1,"name":"Ada","ticket_type_id":12,"ticket_name":"Zed","checked_in_at":"2026-12-18 10:00:00"}],"total":1,"active":2,"checked_in":1}`}),
		testx.NewCase("check in", input{http.MethodPut, "/api/admin/events/1/registrations/1/check-in"},
			want{`{"registration_id":1,"checked_in_at":"2026-12-18 10:00:00"}`}),
	).Run(func(t *testing.T, in input, want want) {
		w := serve(testMux(seededDB(t), query, command), in.method, in.path, "admin")
		if got := strings.TrimSpace(w.Body.String()); w.Code != http.StatusOK || got != want.body {
			t.Fatalf("response = %d %s; want %s", w.Code, got, want.body)
		}
	})
}

func TestCheckInHandlerRecordsTheMethod(t *testing.T) {
	type input struct{ body string }
	type want struct {
		status int
		method string
		error  string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("no body keeps name search", input{""}, want{http.StatusOK, checkin.MethodName, ""}),
		testx.NewCase("empty object keeps name search", input{`{}`}, want{http.StatusOK, checkin.MethodName, ""}),
		testx.NewCase("name search", input{`{"method":"name"}`}, want{http.StatusOK, checkin.MethodName, ""}),
		testx.NewCase("QR", input{`{"method":"qr"}`}, want{http.StatusOK, checkin.MethodQR, ""}),
		testx.NewCase("unknown method", input{`{"method":"face"}`}, want{http.StatusBadRequest, "", "invalid_method"}),
		testx.NewCase("method sorted after both known methods", input{`{"method":"zzz"}`}, want{http.StatusBadRequest, "", "invalid_method"}),
		testx.NewCase("body of exactly 4096 bytes", input{paddedJSON(`{"method":"qr","pad":"`, 4096)}, want{http.StatusOK, checkin.MethodQR, ""}),
		testx.NewCase("body of 4097 bytes", input{paddedJSON(`{"method":"qr","pad":"`, 4097)}, want{http.StatusBadRequest, "", "invalid_request"}),
		testx.NewCase("invalid body", input{`{`}, want{http.StatusBadRequest, "", "invalid_request"}),
	).Run(func(t *testing.T, in input, want want) {
		db, mux := sqlMux(t)
		r := httptest.NewRequest(http.MethodPut, "/api/admin/events/1/registrations/1/check-in", bytes.NewBufferString(in.body))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, asUser(r, "admin"))
		var body struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != want.status || body.Error != want.error {
			t.Fatalf("response = %d %s; want %d %q", w.Code, w.Body.String(), want.status, want.error)
		}
		var method string
		err := db.QueryRow(`SELECT method FROM check_ins WHERE registration_id = 1`).Scan(&method)
		if want.method == "" {
			if !errors.Is(err, sql.ErrNoRows) {
				t.Fatalf("check_ins method = %q, %v; want no row", method, err)
			}
			return
		}
		if err != nil || method != want.method {
			t.Fatalf("check_ins method = %q, %v; want %q", method, err, want.method)
		}
	})
}

// paddedJSON は、head に続けて詰め物の文字列を置き、ちょうど n バイトの JSON にする。head は文字列の値を開いたところで終える。
func paddedJSON(head string, n int) string {
	const tail = `"}`
	return head + strings.Repeat("a", n-len(head)-len(tail)) + tail
}
