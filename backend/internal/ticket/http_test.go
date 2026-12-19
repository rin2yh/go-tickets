package ticket_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rin2yh/go-tickets/internal/auth"
	"github.com/rin2yh/go-tickets/internal/test/store"
	"github.com/rin2yh/go-tickets/internal/ticket"
	httpx "github.com/rin2yh/go-tickets/x/http"
	"github.com/rin2yh/go-tickets/x/test"
)

// queryReturning は、どの読み取りも err を返す ticket.QueryMock を返す。券種の状況は申込 1 件で満席、
// 自分の申込は有効な 1 件、管理者の申込一覧は 1 件。
func queryReturning(err error) *ticket.QueryMock {
	return &ticket.QueryMock{
		StatusFunc: func(_ context.Context, typeID int64) (ticket.Status, error) {
			return ticket.Status{TicketTypeID: typeID, Capacity: 1, Reserved: 1}, err
		},
		RegistrationsFunc: func(context.Context, string) ([]ticket.Registration, error) {
			return []ticket.Registration{{TicketTypeID: 1, EventName: "event", TicketName: "ticket", Status: "active"}}, err
		},
		AdminRegistrationsFunc: func(context.Context, int64, string, string, int) (ticket.RegistrationPage, error) {
			return ticket.RegistrationPage{
				Items:  []ticket.AdminRegistration{{UserID: "user_1", Name: "Ada", TicketTypeID: 1, TicketName: "ticket", CreatedAt: "2027-01-01 00:00:00"}},
				Total:  1,
				Active: 1, Capacity: 3,
			}, err
		},
	}
}

// commandReturning は、どの書き込みも err を返す ticket.CommandMock を返す。作成した券種の ID は 2。
func commandReturning(err error) *ticket.CommandMock {
	return &ticket.CommandMock{
		RegisterFunc:         func(context.Context, int64, string) error { return err },
		CancelFunc:           func(context.Context, int64, string) error { return err },
		CreateTicketTypeFunc: func(context.Context, int64, ticket.TicketTypeInput) (int64, error) { return 2, err },
		UpdateTicketTypeFunc: func(context.Context, int64, ticket.TicketTypeInput) error { return err },
		DeleteTicketTypeFunc: func(context.Context, int64) error { return err },
	}
}

// profileReturning は、参加者名として name と err を返す ticket.ParticipantProfileMock を返す。
func profileReturning(name string, err error) *ticket.ParticipantProfileMock {
	return &ticket.ParticipantProfileMock{
		NameFunc: func(context.Context, string) (string, error) { return name, err },
	}
}

func TestPublicHandler(t *testing.T) {
	type input struct{ path string }
	type want struct {
		status int
		body   string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("Clerk config is public", input{path: "/api/auth/config"}, want{http.StatusOK, `{"publishableKey":"pk_test_example"}` + "\n"}),
		testx.NewCase("my registrations", input{path: "/api/registrations"}, want{http.StatusOK, `[{"ticket_type_id":1,"event_name":"event","ticket_name":"ticket","status":"active","checked_in_at":null}]` + "\n"}),
		testx.NewCase("legacy registrations path is gone", input{path: "/registrations"}, want{http.StatusNotFound, "404 page not found\n"}),
	).Run(func(t *testing.T, in input, want want) {
		r := httptest.NewRequest(http.MethodGet, in.path, nil)
		r = asUser(r, "user_Authenticated")
		w := httptest.NewRecorder()
		testPublicMux(queryReturning(nil), commandReturning(nil)).ServeHTTP(w, r)
		if w.Code != want.status || w.Body.String() != want.body {
			t.Fatalf("response = %d %q, want %d %q", w.Code, w.Body.String(), want.status, want.body)
		}
	})
}

func TestRegisterHandler(t *testing.T) {
	type input struct {
		body string
		err  error
	}
	type want struct {
		status int
		body   string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("ignores body user id", input{body: `{"ticket_type_id":1,"user_id":"user_Attacker"}`}, want{http.StatusCreated, `{"status":"registered"}` + "\n"}),
		testx.NewCase("sold out", input{body: `{"ticket_type_id":1}`, err: ticket.ErrSoldOut}, want{http.StatusConflict, `{"error":"sold_out"}` + "\n"}),
		testx.NewCase("duplicate", input{body: `{"ticket_type_id":1}`, err: ticket.ErrDuplicate}, want{http.StatusConflict, `{"error":"duplicate_registration"}` + "\n"}),
	).Run(func(t *testing.T, in input, want want) {
		command := commandReturning(in.err)
		r := httptest.NewRequest(http.MethodPost, "/api/registrations", strings.NewReader(in.body))
		r = asUser(r, "user_Authenticated")
		w := httptest.NewRecorder()
		testPublicMux(queryReturning(nil), command).ServeHTTP(w, r)
		if w.Code != want.status || w.Body.String() != want.body {
			t.Fatalf("response = %d %q, want %d %q", w.Code, w.Body.String(), want.status, want.body)
		}
		if calls := command.RegisterCalls(); len(calls) != 1 || calls[0].UserID != "user_Authenticated" || calls[0].TypeID != 1 {
			t.Fatalf("Register calls = %+v", calls)
		}
	})
}

func TestPublicHandlerInvalidRequestBodies(t *testing.T) {
	type input struct{ path, body string }
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("register", input{"/api/registrations", `{`}, want{status: http.StatusBadRequest}),
		testx.NewCase("cancel", input{"/api/registrations/cancel", `{`}, want{status: http.StatusBadRequest}),
		testx.NewCase("cancel zero ticket id", input{"/api/registrations/cancel", `{"ticket_type_id":0}`}, want{status: http.StatusBadRequest}),
		testx.NewCase("cancel negative ticket id", input{"/api/registrations/cancel", `{"ticket_type_id":-1}`}, want{status: http.StatusBadRequest}),
	).Run(func(t *testing.T, in input, want want) {
		r := httptest.NewRequest(http.MethodPost, in.path, strings.NewReader(in.body))
		r = asUser(r, "user_Authenticated")
		w := httptest.NewRecorder()
		// 本文の解析で止まるので Command は呼ばれない（呼ばれると生成物が panic する）。
		testPublicMux(&ticket.QueryMock{}, &ticket.CommandMock{}).ServeHTTP(w, r)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d", w.Code, want.status)
		}
		var response map[string]string
		decoder := json.NewDecoder(w.Body)
		if err := decoder.Decode(&response); err != nil {
			t.Fatalf("error response is not JSON: %v", err)
		}
		if response["error"] != "invalid_request" {
			t.Fatalf("error response = %#v", response)
		}
		if err := decoder.Decode(&response); !errors.Is(err, io.EOF) {
			t.Fatalf("error response contains additional data: %v", err)
		}
	})
}

func TestCancelRegistrationHandler(t *testing.T) {
	type input struct{ err error }
	type want struct {
		status int
		body   string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("uses authenticated user id", input{}, want{http.StatusOK, `{"status":"cancelled"}` + "\n"}),
		testx.NewCase("not found", input{err: ticket.ErrNotFound}, want{http.StatusNotFound, `{"error":"registration_not_found"}` + "\n"}),
		testx.NewCase("checked in", input{err: ticket.ErrCheckedIn}, want{http.StatusConflict, `{"error":"checked_in"}` + "\n"}),
		testx.NewCase("database error", input{err: errors.New("db")}, want{http.StatusInternalServerError, `{"error":"database_error"}` + "\n"}),
	).Run(func(t *testing.T, in input, want want) {
		command := commandReturning(in.err)
		r := httptest.NewRequest(http.MethodPost, "/api/registrations/cancel", strings.NewReader(`{"ticket_type_id":1,"user_id":"user_Attacker"}`))
		r = asUser(r, "user_Authenticated")
		w := httptest.NewRecorder()
		testPublicMux(queryReturning(nil), command).ServeHTTP(w, r)
		if w.Code != want.status || w.Body.String() != want.body {
			t.Fatalf("response = %d %q, want %d %q", w.Code, w.Body.String(), want.status, want.body)
		}
		if calls := command.CancelCalls(); len(calls) != 1 || calls[0].UserID != "user_Authenticated" || calls[0].TypeID != 1 {
			t.Fatalf("Cancel calls = %+v", calls)
		}
	})
}

func TestRegisterHandlerUnauthenticated(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/api/registrations", strings.NewReader(`{"ticket_type_id":1,"user_id":"user_Forged"}`))
	w := httptest.NewRecorder()
	testPublicMux(&ticket.QueryMock{}, &ticket.CommandMock{}).ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestAdminHandler(t *testing.T) {
	type input struct {
		path, user string
		err        error
	}
	type want struct {
		status int
		body   string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("invalid ticket type id", input{path: "/api/ticket-types/nope/status", user: "user_admin"}, want{http.StatusBadRequest, `{"error":"invalid_ticket_type_id"}` + "\n"}),
		testx.NewCase("non-positive ticket type id", input{path: "/api/ticket-types/0/status", user: "user_admin"}, want{http.StatusBadRequest, `{"error":"invalid_ticket_type_id"}` + "\n"}),
		testx.NewCase("negative ticket type id", input{path: "/api/ticket-types/-1/status", user: "user_admin"}, want{http.StatusBadRequest, `{"error":"invalid_ticket_type_id"}` + "\n"}),
		testx.NewCase("ticket type id beyond int64", input{path: "/api/ticket-types/9223372036854775808/status", user: "user_admin"}, want{http.StatusBadRequest, `{"error":"invalid_ticket_type_id"}` + "\n"}),
		testx.NewCase("missing ticket type", input{path: "/api/ticket-types/1/status", user: "user_admin", err: ticket.ErrTicketTypeNotFound}, want{http.StatusNotFound, `{"error":"not_found"}` + "\n"}),
		testx.NewCase("database error", input{path: "/api/ticket-types/1/status", user: "user_admin", err: errors.New("db")}, want{http.StatusInternalServerError, `{"error":"database_error"}` + "\n"}),
		testx.NewCase("general user", input{path: "/api/ticket-types/1/status", user: "user_regular"}, want{http.StatusForbidden, `{"error":"forbidden"}` + "\n"}),
	).Run(func(t *testing.T, in input, want want) {
		r := httptest.NewRequest(http.MethodGet, in.path, nil)
		r = asUser(r, in.user)
		w := httptest.NewRecorder()
		testAdminMux(t, adminDB(t), queryReturning(in.err), commandReturning(nil)).ServeHTTP(w, r)
		if w.Code != want.status || w.Body.String() != want.body {
			t.Fatalf("response = %d %q, want %d %q", w.Code, w.Body.String(), want.status, want.body)
		}
	})

	legacy := httptest.NewRecorder()
	testAdminMux(t, adminDB(t), queryReturning(nil), commandReturning(nil)).ServeHTTP(legacy, asUser(httptest.NewRequest(http.MethodGet, "/ticket-types/1/status", nil), "user_admin"))
	if legacy.Code != http.StatusNotFound {
		t.Fatalf("legacy status path = %d, want %d", legacy.Code, http.StatusNotFound)
	}

	type statusInput struct{ path string }
	type statusWant struct {
		status   int
		ticketID int64
	}
	testx.NewTable[statusInput, statusWant](t,
		testx.NewCase("admin status", statusInput{path: "/api/ticket-types/1/status"}, statusWant{status: http.StatusOK, ticketID: 1}),
		testx.NewCase("requested type id", statusInput{path: "/api/ticket-types/2/status"}, statusWant{status: http.StatusOK, ticketID: 2}),
		testx.NewCase("decimal type id", statusInput{path: "/api/ticket-types/10/status"}, statusWant{status: http.StatusOK, ticketID: 10}),
		testx.NewCase("largest int64 type id", statusInput{path: "/api/ticket-types/9223372036854775807/status"}, statusWant{status: http.StatusOK, ticketID: 9223372036854775807}),
	).Run(func(t *testing.T, in statusInput, want statusWant) {
		query := queryReturning(nil)
		r := httptest.NewRequest(http.MethodGet, in.path, nil)
		r = asUser(r, "user_admin")
		w := httptest.NewRecorder()
		testAdminMux(t, adminDB(t), query, commandReturning(nil)).ServeHTTP(w, r)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d", w.Code, want.status)
		}
		if got, wantBody := w.Body.String(), fmt.Sprintf(`{"ticket_type_id":%d,"capacity":1,"reserved":1}`+"\n", want.ticketID); got != wantBody {
			t.Fatalf("status body = %q, want %q", got, wantBody)
		}
		if calls := query.StatusCalls(); len(calls) != 1 || calls[0].TypeID != want.ticketID {
			t.Fatalf("Status calls = %+v", calls)
		}
	})
	t.Run("administrator lookup error", func(t *testing.T) {
		w := httptest.NewRecorder()
		testAdminMux(t, closedDB(t), &ticket.QueryMock{}, &ticket.CommandMock{}).ServeHTTP(w, asUser(httptest.NewRequest(http.MethodGet, "/api/ticket-types/1/status", nil), "user_admin"))
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
	})
	t.Run("unauthenticated", func(t *testing.T) {
		// 判定の DB を閉じておく。認証より先に管理者の判定が走れば 500 になる。
		w := httptest.NewRecorder()
		testAdminMux(t, closedDB(t), &ticket.QueryMock{}, &ticket.CommandMock{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/ticket-types/1/status", nil))
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", w.Code)
		}
	})
}

func TestAdminRegistrationsHandler(t *testing.T) {
	type input struct {
		path string
		err  error
	}
	type want struct {
		status       int
		body         string
		page         int
		eventID      int64
		filterStatus string
		ticket       string
	}
	page := `{"items":[{"name":"Ada","ticket_type_id":1,"ticket_name":"ticket","created_at":"2027-01-01 00:00:00"}],"total":1,"active":1,"cancelled":0,"capacity":3}` + "\n"
	testx.NewTable[input, want](t,
		testx.NewCase("defaults page and filters", input{path: "/api/admin/events/7/registrations"}, want{status: http.StatusOK, body: page, page: 1, eventID: 7}),
		testx.NewCase("accepts the first page", input{path: "/api/admin/events/7/registrations?page=1"}, want{status: http.StatusOK, body: page, page: 1, eventID: 7}),
		testx.NewCase("forwards filters and page", input{path: "/api/admin/events/7/registrations?status=cancelled&ticket=12&page=3"}, want{status: http.StatusOK, body: page, page: 3, eventID: 7, filterStatus: "cancelled", ticket: "12"}),
		testx.NewCase("rejects invalid event id", input{path: "/api/admin/events/0/registrations"}, want{status: http.StatusBadRequest, body: `{"error":"invalid_event_id"}` + "\n"}),
		testx.NewCase("rejects nonnumeric page", input{path: "/api/admin/events/7/registrations?page=abc"}, want{status: http.StatusBadRequest, body: `{"error":"invalid_page"}` + "\n"}),
		testx.NewCase("rejects page below one", input{path: "/api/admin/events/7/registrations?page=0"}, want{status: http.StatusBadRequest, body: `{"error":"invalid_page"}` + "\n"}),
		testx.NewCase("reports query errors", input{path: "/api/admin/events/7/registrations", err: errors.New("db")}, want{status: http.StatusInternalServerError, body: `{"error":"database_error"}` + "\n"}),
	).Run(func(t *testing.T, in input, want want) {
		query := queryReturning(in.err)
		req := httptest.NewRequest(http.MethodGet, in.path, nil)
		req = asUser(req, "user_admin")
		w := httptest.NewRecorder()
		testAdminMux(t, adminDB(t), query, commandReturning(nil)).ServeHTTP(w, req)
		if w.Code != want.status || w.Body.String() != want.body {
			t.Fatalf("response = %d %q, want %d %q", w.Code, w.Body.String(), want.status, want.body)
		}
		if want.status != http.StatusOK {
			return
		}
		if calls := query.AdminRegistrationsCalls(); len(calls) != 1 || calls[0].EventID != want.eventID || calls[0].Page != want.page || calls[0].Status != want.filterStatus || calls[0].TicketID != want.ticket {
			t.Fatalf("AdminRegistrations calls = %+v", calls)
		}
	})
}

func TestRegisterCommandErrors(t *testing.T) {
	type input struct{ err error }
	type want struct {
		status int
		body   string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("sold out", input{err: ticket.ErrSoldOut}, want{http.StatusConflict, `{"error":"sold_out"}` + "\n"}),
		testx.NewCase("duplicate", input{err: ticket.ErrDuplicate}, want{http.StatusConflict, `{"error":"duplicate_registration"}` + "\n"}),
		testx.NewCase("unpublished", input{err: ticket.ErrUnpublished}, want{http.StatusConflict, `{"error":"event_unpublished"}` + "\n"}),
		testx.NewCase("registration not started", input{err: ticket.ErrRegistrationNotStarted}, want{http.StatusConflict, `{"error":"registration_not_started"}` + "\n"}),
		testx.NewCase("registration ended", input{err: ticket.ErrRegistrationEnded}, want{http.StatusConflict, `{"error":"registration_ended"}` + "\n"}),
		testx.NewCase("event ended", input{err: ticket.ErrEventEnded}, want{http.StatusConflict, `{"error":"event_ended"}` + "\n"}),
		testx.NewCase("ticket type deleted concurrently", input{err: ticket.ErrTicketTypeNotFound}, want{http.StatusNotFound, `{"error":"ticket_type_not_found"}` + "\n"}),
		testx.NewCase("unexpected database error", input{err: errors.New("db")}, want{http.StatusInternalServerError, `{"error":"database_error"}` + "\n"}),
	).Run(func(t *testing.T, in input, want want) {
		req := httptest.NewRequest(http.MethodPost, "/api/registrations", strings.NewReader(`{"ticket_type_id":1}`))
		req = asUser(req, "user_1")
		w := httptest.NewRecorder()
		testPublicMux(queryReturning(nil), commandReturning(in.err)).ServeHTTP(w, req)
		if w.Code != want.status || w.Body.String() != want.body {
			t.Fatalf("response = %d %q, want %d %q", w.Code, w.Body.String(), want.status, want.body)
		}
	})
}

func TestAdminTicketMutationErrors(t *testing.T) {
	type input struct {
		method, path, body string
		err                error
	}
	type want struct {
		status int
		body   string
	}
	valid := `{"name":"General","capacity":1}`
	testx.NewTable[input, want](t,
		testx.NewCase("create rejects foreign key", input{method: http.MethodPost, path: "/api/events/1/ticket-types", body: valid, err: ticket.ErrEventNotFound}, want{http.StatusNotFound, `{"error":"event_not_found"}` + "\n"}),
		testx.NewCase("create rejects invalid registration period", input{method: http.MethodPost, path: "/api/events/1/ticket-types", body: valid, err: ticket.ErrInvalidRegistrationPeriod}, want{http.StatusBadRequest, `{"error":"invalid_registration_period"}` + "\n"}),
		testx.NewCase("create maps capacity constraint", input{method: http.MethodPost, path: "/api/events/1/ticket-types", body: valid, err: ticket.ErrCapacityBelowReserved}, want{http.StatusConflict, `{"error":"capacity_below_reserved_or_invalid_event"}` + "\n"}),
		testx.NewCase("create rejects invalid event id", input{method: http.MethodPost, path: "/api/events/0/ticket-types", body: valid}, want{http.StatusBadRequest, `{"error":"invalid_event_id"}` + "\n"}),
		testx.NewCase("create rejects malformed JSON", input{method: http.MethodPost, path: "/api/events/1/ticket-types", body: `{`}, want{http.StatusBadRequest, `{"error":"invalid_request"}` + "\n"}),
		testx.NewCase("update maps missing ticket type", input{method: http.MethodPut, path: "/api/ticket-types/1", body: valid, err: ticket.ErrTicketTypeNotFound}, want{http.StatusNotFound, `{"error":"not_found"}` + "\n"}),
		testx.NewCase("update reports database failure", input{method: http.MethodPut, path: "/api/ticket-types/1", body: valid, err: errors.New("db")}, want{http.StatusInternalServerError, `{"error":"database_error"}` + "\n"}),
		testx.NewCase("update rejects invalid ticket type id", input{method: http.MethodPut, path: "/api/ticket-types/0", body: valid}, want{http.StatusBadRequest, `{"error":"invalid_ticket_type_id"}` + "\n"}),
		testx.NewCase("update rejects malformed JSON", input{method: http.MethodPut, path: "/api/ticket-types/1", body: `{`}, want{http.StatusBadRequest, `{"error":"invalid_request"}` + "\n"}),
	).Run(func(t *testing.T, in input, want want) {
		req := httptest.NewRequest(in.method, in.path, strings.NewReader(in.body))
		req = asUser(req, "user_admin")
		w := httptest.NewRecorder()
		testAdminMux(t, adminDB(t), queryReturning(nil), commandReturning(in.err)).ServeHTTP(w, req)
		if w.Code != want.status || w.Body.String() != want.body {
			t.Fatalf("response = %d %q, want %d %q", w.Code, w.Body.String(), want.status, want.body)
		}
	})
}

func TestAdminDeleteTicketTypeHandler(t *testing.T) {
	type input struct {
		path, user string
		err        error
	}
	type want struct {
		status int
		code   string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("ticket type deleted", input{path: "/api/ticket-types/1", user: "user_admin"}, want{status: http.StatusNoContent}),
		testx.NewCase("ticket type rejects regular user", input{path: "/api/ticket-types/1", user: "user_regular"}, want{status: http.StatusForbidden, code: "forbidden"}),
		testx.NewCase("ticket type already deleted", input{path: "/api/ticket-types/1", user: "user_admin", err: ticket.ErrTicketTypeNotFound}, want{status: http.StatusNotFound, code: "not_found"}),
		testx.NewCase("ticket type has registrations", input{path: "/api/ticket-types/1", user: "user_admin", err: ticket.ErrHasRegistrations}, want{status: http.StatusConflict, code: "has_registrations"}),
		testx.NewCase("last ticket type of published event", input{path: "/api/ticket-types/1", user: "user_admin", err: ticket.ErrLastTicketOfPublished}, want{status: http.StatusConflict, code: "last_ticket_of_published_event"}),
		testx.NewCase("ticket type database error", input{path: "/api/ticket-types/1", user: "user_admin", err: errors.New("db")}, want{status: http.StatusInternalServerError, code: "database_error"}),
		testx.NewCase("ticket type invalid id", input{path: "/api/ticket-types/0", user: "user_admin"}, want{status: http.StatusBadRequest, code: "invalid_ticket_type_id"}),
	).Run(func(t *testing.T, in input, want want) {
		req := httptest.NewRequest(http.MethodDelete, in.path, nil)
		req = asUser(req, in.user)
		w := httptest.NewRecorder()
		testAdminMux(t, adminDB(t), queryReturning(nil), commandReturning(in.err)).ServeHTTP(w, req)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
		}
		if want.code != "" && !strings.Contains(w.Body.String(), `"`+want.code+`"`) {
			t.Fatalf("body = %s, want code %q", w.Body.String(), want.code)
		}
	})
}

func TestTicketTypeNameLengthCountsCharacters(t *testing.T) {
	type input struct{ method, path, name string }
	type want struct {
		status int
		code   string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("create with 200 Japanese characters", input{http.MethodPost, "/api/events/1/ticket-types", strings.Repeat("あ", 200)}, want{status: http.StatusCreated}),
		testx.NewCase("create with 201 Japanese characters", input{http.MethodPost, "/api/events/1/ticket-types", strings.Repeat("あ", 201)}, want{status: http.StatusBadRequest, code: "invalid_ticket_name"}),
		testx.NewCase("update with 200 Japanese characters", input{http.MethodPut, "/api/ticket-types/1", strings.Repeat("あ", 200)}, want{status: http.StatusOK}),
		testx.NewCase("update with 201 Japanese characters", input{http.MethodPut, "/api/ticket-types/1", strings.Repeat("あ", 201)}, want{status: http.StatusBadRequest, code: "invalid_ticket_name"}),
	).Run(func(t *testing.T, in input, want want) {
		req := httptest.NewRequest(in.method, in.path, strings.NewReader(`{"name":"`+in.name+`","capacity":1}`))
		req = asUser(req, "user_admin")
		w := httptest.NewRecorder()
		testAdminMux(t, adminDB(t), queryReturning(nil), commandReturning(nil)).ServeHTTP(w, req)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
		}
		if want.code != "" && !strings.Contains(w.Body.String(), `"error":"`+want.code+`"`) {
			t.Fatalf("body = %s, want code %q", w.Body.String(), want.code)
		}
	})
}

func TestTicketTypeInputErrorCodes(t *testing.T) {
	type input struct{ body string }
	type want struct{ code string }
	cases := []testx.Case[input, want]{
		testx.NewCase("empty name", input{`{"name":" ","capacity":1}`}, want{"invalid_ticket_name"}),
		testx.NewCase("name too long", input{`{"name":"` + strings.Repeat("n", 201) + `","capacity":1}`}, want{"invalid_ticket_name"}),
		testx.NewCase("negative capacity", input{`{"name":"General","capacity":-1}`}, want{"invalid_capacity"}),
		testx.NewCase("malformed registration start", input{`{"name":"General","capacity":1,"registration_starts_at":"tomorrow"}`}, want{"invalid_registration_datetime"}),
		testx.NewCase("invalid registration end ending with Z", input{`{"name":"General","capacity":1,"registration_ends_at":"2027-13-01T00:00:00Z"}`}, want{"invalid_registration_datetime"}),
		testx.NewCase("non UTC registration end", input{`{"name":"General","capacity":1,"registration_ends_at":"2027-01-01T00:00:00+09:00"}`}, want{"invalid_registration_datetime"}),
		testx.NewCase("registration end not after start", input{`{"name":"General","capacity":1,"registration_starts_at":"2027-01-02T00:00:00Z","registration_ends_at":"2027-01-01T00:00:00Z"}`}, want{"invalid_registration_period"}),
		testx.NewCase("name is checked before capacity", input{`{"name":"","capacity":-1}`}, want{"invalid_ticket_name"}),
		testx.NewCase("capacity is checked before datetime", input{`{"name":"General","capacity":-1,"registration_starts_at":"tomorrow"}`}, want{"invalid_capacity"}),
		testx.NewCase("equal registration datetime boundary", input{`{"name":"General","capacity":1,"registration_starts_at":"2027-01-01T00:00:00.000Z","registration_ends_at":"2027-01-01T00:00:00Z"}`}, want{"invalid_registration_period"}),
	}
	for _, target := range []struct{ method, path string }{
		{http.MethodPost, "/api/events/1/ticket-types"},
		{http.MethodPut, "/api/ticket-types/1"},
	} {
		t.Run(target.method, func(t *testing.T) {
			testx.NewTable[input, want](t, cases...).Run(func(t *testing.T, in input, want want) {
				req := httptest.NewRequest(target.method, target.path, strings.NewReader(in.body))
				req = asUser(req, "user_admin")
				w := httptest.NewRecorder()
				// 入力の検証で止まるので Command は呼ばれない（呼ばれると生成物が panic する）。
				testAdminMux(t, adminDB(t), &ticket.QueryMock{}, &ticket.CommandMock{}).ServeHTTP(w, req)
				if w.Code != http.StatusBadRequest {
					t.Fatalf("status = %d, want 400: %s", w.Code, w.Body.String())
				}
				var body struct{ Error string }
				if err := json.NewDecoder(w.Body).Decode(&body); err != nil || body.Error != want.code {
					t.Fatalf("code = %q (%v), want %q", body.Error, err, want.code)
				}
			})
		})
	}
}

func TestAdminTicketTypeManagement(t *testing.T) {
	type input struct{ method, path, body string }
	type want struct {
		status int
		body   string
		id     int64
	}
	testx.NewTable[input, want](t,
		testx.NewCase("create ticket type", input{http.MethodPost, "/api/events/1/ticket-types", `{"name":"General","capacity":20}`}, want{http.StatusCreated, `{"id":2}` + "\n", 1}),
		testx.NewCase("edit ticket type", input{http.MethodPut, "/api/ticket-types/3", `{"name":"General","capacity":20}`}, want{http.StatusOK, `{"status":"updated"}` + "\n", 3}),
	).Run(func(t *testing.T, in input, want want) {
		command := commandReturning(nil)
		req := httptest.NewRequest(in.method, in.path, strings.NewReader(in.body))
		req = asUser(req, "user_admin")
		w := httptest.NewRecorder()
		testAdminMux(t, adminDB(t), queryReturning(nil), command).ServeHTTP(w, req)
		if w.Code != want.status || w.Body.String() != want.body {
			t.Fatalf("response = %d %q, want %d %q", w.Code, w.Body.String(), want.status, want.body)
		}
		created, updated := command.CreateTicketTypeCalls(), command.UpdateTicketTypeCalls()
		switch {
		case len(created) == 1 && created[0].EventID == want.id && created[0].Input.Name == "General" && created[0].Input.Capacity == 20:
		case len(updated) == 1 && updated[0].ID == want.id && updated[0].Input.Name == "General" && updated[0].Input.Capacity == 20:
		default:
			t.Fatalf("create calls = %+v, update calls = %+v", created, updated)
		}
	})
}

func TestRegistrationListDatabaseError(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/registrations", nil)
	req = asUser(req, "user_1")
	w := httptest.NewRecorder()
	testPublicMux(queryReturning(errors.New("db")), commandReturning(nil)).ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError || w.Body.String() != `{"error":"database_error"}`+"\n" {
		t.Fatalf("response = %d %q, want %d database_error", w.Code, w.Body.String(), http.StatusInternalServerError)
	}
}

func TestHealthEndpoint(t *testing.T) {
	w := httptest.NewRecorder()
	testPublicMux(&ticket.QueryMock{}, &ticket.CommandMock{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"status":"ok"`) {
		t.Fatalf("response = %d %s", w.Code, w.Body.String())
	}
}

func TestRegisterProfileRequirements(t *testing.T) {
	type input struct{ profile ticket.ParticipantProfile }
	type want struct {
		status int
		body   string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("profile store unavailable", input{profile: nil}, want{http.StatusBadGateway, `{"error":"profile_unavailable"}` + "\n"}),
		testx.NewCase("profile lookup fails", input{profile: profileReturning("", errors.New("Clerk unavailable"))}, want{http.StatusBadGateway, `{"error":"profile_unavailable"}` + "\n"}),
		testx.NewCase("participant name missing", input{profile: profileReturning("", nil)}, want{http.StatusForbidden, `{"error":"participant_name_required"}` + "\n"}),
	).Run(func(t *testing.T, in input, want want) {
		command := commandReturning(nil)
		h := ticket.NewHandler(queryReturning(nil), command, in.profile)
		req := httptest.NewRequest(http.MethodPost, "/api/registrations", strings.NewReader(`{"ticket_type_id":1}`))
		req = asUser(req, "user_1")
		w := httptest.NewRecorder()
		h.Register(w, req)
		if w.Code != want.status || w.Body.String() != want.body || len(command.RegisterCalls()) != 0 {
			t.Fatalf("response = %d %q, Register calls = %+v; want %d %q and no registration", w.Code, w.Body.String(), command.RegisterCalls(), want.status, want.body)
		}
	})
}

func TestRegistrationInputValidation(t *testing.T) {
	type input struct{ body string }
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("malformed JSON", input{body: `{`}, want{status: http.StatusBadRequest}),
		testx.NewCase("zero ticket id", input{body: `{"ticket_type_id":0}`}, want{status: http.StatusBadRequest}),
		testx.NewCase("negative ticket id", input{body: `{"ticket_type_id":-1}`}, want{status: http.StatusBadRequest}),
	).Run(func(t *testing.T, in input, want want) {
		command := commandReturning(nil)
		h := ticket.NewHandler(queryReturning(nil), command, profileReturning("Ada", nil))
		req := httptest.NewRequest(http.MethodPost, "/api/registrations", strings.NewReader(in.body))
		w := httptest.NewRecorder()
		h.Register(w, req)
		if w.Code != want.status || w.Body.String() != `{"error":"invalid_request"}`+"\n" || len(command.RegisterCalls()) != 0 {
			t.Fatalf("response = %d %q, Register calls = %+v; want status %d invalid_request", w.Code, w.Body.String(), command.RegisterCalls(), want.status)
		}
	})
}

// TestRegistrationsHandlerSendsCheckedInAt keeps checked_in_at in every item, as null
// before check-in, so the client can tell "not checked in" from a missing field.
func TestRegistrationsHandlerSendsCheckedInAt(t *testing.T) {
	query := queryReturning(nil)
	r := httptest.NewRequest(http.MethodGet, "/api/registrations", nil)
	r = asUser(r, "user_Authenticated")
	w := httptest.NewRecorder()
	testPublicMux(query, commandReturning(nil)).ServeHTTP(w, r)
	var items []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &items); err != nil || len(items) != 1 {
		t.Fatalf("response = %d %s, %v", w.Code, w.Body.String(), err)
	}
	if value, ok := items[0]["checked_in_at"]; !ok || value != nil {
		t.Fatalf("checked_in_at = %v (present %v); want null", value, ok)
	}
	if calls := query.RegistrationsCalls(); len(calls) != 1 || calls[0].UserID != "user_Authenticated" {
		t.Fatalf("Registrations calls = %+v", calls)
	}
}

func TestAdminDeleteTicketTypeStopsAtInvalidID(t *testing.T) {
	req := httptest.NewRequest(http.MethodDelete, "/api/ticket-types/0", nil)
	req = asUser(req, "user_admin")
	w := httptest.NewRecorder()
	// ID の検証で止まるので Command は呼ばれない（呼ばれると生成物が panic する）。
	testAdminMux(t, adminDB(t), &ticket.QueryMock{}, &ticket.CommandMock{}).ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest || w.Body.String() != `{"error":"invalid_ticket_type_id"}`+"\n" {
		t.Fatalf("response = %d %q, want 400 invalid_ticket_type_id", w.Code, w.Body.String())
	}
}

// TestTicketTypeAcceptsBoundaryInputs は、境の値の入力を通すことを確かめる。
func TestTicketTypeAcceptsBoundaryInputs(t *testing.T) {
	type input struct{ body string }
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("zero capacity", input{`{"name":"General","capacity":0}`}, want{http.StatusCreated}),
		testx.NewCase("registration start only", input{`{"name":"General","capacity":1,"registration_starts_at":"2027-01-01T00:00:00Z"}`}, want{http.StatusCreated}),
		testx.NewCase("registration end only", input{`{"name":"General","capacity":1,"registration_ends_at":"2027-01-01T00:00:00Z"}`}, want{http.StatusCreated}),
		testx.NewCase("registration end after start", input{`{"name":"General","capacity":1,"registration_starts_at":"2027-01-01T00:00:00Z","registration_ends_at":"2027-01-02T00:00:00Z"}`}, want{http.StatusCreated}),
	).Run(func(t *testing.T, in input, want want) {
		req := httptest.NewRequest(http.MethodPost, "/api/events/1/ticket-types", strings.NewReader(in.body))
		req = asUser(req, "user_admin")
		w := httptest.NewRecorder()
		testAdminMux(t, adminDB(t), queryReturning(nil), commandReturning(nil)).ServeHTTP(w, req)
		if w.Code != want.status || w.Body.String() != `{"id":2}`+"\n" {
			t.Fatalf("response = %d %q, want %d", w.Code, w.Body.String(), want.status)
		}
	})
}

// TestRequestBodyLimit は、本文を 4096 バイトまで読むことを確かめる。
func TestRequestBodyLimit(t *testing.T) {
	type input struct{ size int }
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("4096 bytes", input{4096}, want{http.StatusCreated}),
		testx.NewCase("4097 bytes", input{4097}, want{http.StatusBadRequest}),
	).Run(func(t *testing.T, in input, want want) {
		prefix, suffix := `{"ticket_type_id":1,"padding":"`, `"}`
		body := prefix + strings.Repeat("x", in.size-len(prefix)-len(suffix)) + suffix
		req := httptest.NewRequest(http.MethodPost, "/api/registrations", strings.NewReader(body))
		req = asUser(req, "user_1")
		w := httptest.NewRecorder()
		testPublicMux(queryReturning(nil), commandReturning(nil)).ServeHTTP(w, req)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
		}
	})
}

// testPublicMux は、cmd/public と同じ形で ticket のハンドラをルートに載せる。参加者名は Attendee。
func testPublicMux(query ticket.Query, command ticket.Command) *http.ServeMux {
	h := ticket.NewHandler(query, command, profileReturning("Attendee", nil))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", h.Health)
	mux.Handle("GET /api/auth/config", h.AuthConfig("pk_test_example"))
	protected := auth.Authenticated
	mux.Handle("GET /api/registrations", protected(http.HandlerFunc(h.Registrations)))
	mux.Handle("POST /api/registrations", protected(http.HandlerFunc(h.Register)))
	mux.Handle("POST /api/registrations/cancel", protected(http.HandlerFunc(h.CancelRegistration)))
	return mux
}

// testAdminMux は、cmd/admin と同じ形で ticket のハンドラをルートに載せる。管理者の判定は db で行う。
func testAdminMux(t *testing.T, db *sql.DB, query ticket.Query, command ticket.Command) *http.ServeMux {
	t.Helper()
	h := ticket.NewHandler(query, command, nil)
	adminOnly := auth.AdminOnly(db)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", h.Health)
	mux.Handle("GET /api/admin/events/{id}/registrations", adminOnly(http.HandlerFunc(h.AdminRegistrations)))
	mux.Handle("GET /api/ticket-types/{id}/status", adminOnly(http.HandlerFunc(h.TicketTypeStatus)))
	mux.Handle("POST /api/events/{id}/ticket-types", adminOnly(http.HandlerFunc(h.CreateTicketType)))
	mux.Handle("PUT /api/ticket-types/{id}", adminOnly(http.HandlerFunc(h.UpdateTicketType)))
	mux.Handle("DELETE /api/ticket-types/{id}", adminOnly(http.HandlerFunc(h.DeleteTicketType)))
	return mux
}

// adminDB は、user_admin だけを administrators に入れた本物の SQLite を返す。
func adminDB(t *testing.T) *sql.DB {
	t.Helper()
	db := store.NewDB(t)
	if _, err := db.Exec(`INSERT INTO administrators(clerk_user_id) VALUES ('user_admin')`); err != nil {
		t.Fatal(err)
	}
	return db
}

// closedDB は、閉じた SQLite を返す。管理者の判定を 500 にするため。
func closedDB(t *testing.T) *sql.DB {
	t.Helper()
	db := store.NewDB(t)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return db
}

// asUser は、認証を通った request と同じく、利用者 ID を context に入れる。
func asUser(r *http.Request, userID string) *http.Request {
	return r.WithContext(httpx.WithUserID(r.Context(), userID))
}
