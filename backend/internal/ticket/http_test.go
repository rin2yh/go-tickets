package ticket_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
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
// 自分の申込は有効な 1 件、管理者の申込一覧は空。
func queryReturning(err error) *ticket.QueryMock {
	return &ticket.QueryMock{
		StatusFunc: func(_ context.Context, typeID int64) (ticket.Status, error) {
			return ticket.Status{TicketTypeID: typeID, Capacity: 1, Reserved: 1}, err
		},
		RegistrationsFunc: func(context.Context, string) ([]ticket.Registration, error) {
			return []ticket.Registration{{TicketTypeID: 1, EventName: "event", TicketName: "ticket", Status: "active"}}, err
		},
		AdminRegistrationsFunc: func(context.Context, int64, string, string, int) (ticket.RegistrationPage, error) {
			return ticket.RegistrationPage{Items: []ticket.AdminRegistration{}}, err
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
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("Clerk config is public", input{path: "/api/auth/config"}, want{status: http.StatusOK}),
		testx.NewCase("my registrations", input{path: "/api/registrations"}, want{status: http.StatusOK}),
		testx.NewCase("legacy registrations path is gone", input{path: "/registrations"}, want{status: http.StatusNotFound}),
	).Run(func(t *testing.T, in input, want want) {
		r := httptest.NewRequest(http.MethodGet, in.path, nil)
		r = asUser(r, "user_Authenticated")
		w := httptest.NewRecorder()
		testPublicMux(queryReturning(nil), commandReturning(nil)).ServeHTTP(w, r)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
		}
	})
}

func TestRegisterHandler(t *testing.T) {
	type input struct {
		body string
		err  error
	}
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("ignores body user id", input{body: `{"ticket_type_id":1,"user_id":"user_Attacker"}`}, want{status: http.StatusCreated}),
		testx.NewCase("sold out", input{body: `{"ticket_type_id":1}`, err: ticket.ErrSoldOut}, want{status: http.StatusConflict}),
		testx.NewCase("duplicate", input{body: `{"ticket_type_id":1}`, err: ticket.ErrDuplicate}, want{status: http.StatusConflict}),
	).Run(func(t *testing.T, in input, want want) {
		command := commandReturning(in.err)
		r := httptest.NewRequest(http.MethodPost, "/api/registrations", strings.NewReader(in.body))
		r = asUser(r, "user_Authenticated")
		w := httptest.NewRecorder()
		testPublicMux(queryReturning(nil), command).ServeHTTP(w, r)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
		}
		if calls := command.RegisterCalls(); len(calls) != 1 || calls[0].UserID != "user_Authenticated" || calls[0].TypeID != 1 {
			t.Fatalf("Register calls = %+v", calls)
		}
	})
}

func TestPublicHandlerInvalidRequestBodies(t *testing.T) {
	type input struct{ path string }
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("register", input{path: "/api/registrations"}, want{status: http.StatusBadRequest}),
		testx.NewCase("cancel", input{path: "/api/registrations/cancel"}, want{status: http.StatusBadRequest}),
	).Run(func(t *testing.T, in input, want want) {
		r := httptest.NewRequest(http.MethodPost, in.path, strings.NewReader(`{`))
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
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("uses authenticated user id", input{}, want{status: http.StatusOK}),
		testx.NewCase("not found", input{err: ticket.ErrNotFound}, want{status: http.StatusNotFound}),
		testx.NewCase("checked in", input{err: ticket.ErrCheckedIn}, want{status: http.StatusConflict}),
		testx.NewCase("database error", input{err: errors.New("db")}, want{status: http.StatusInternalServerError}),
	).Run(func(t *testing.T, in input, want want) {
		command := commandReturning(in.err)
		r := httptest.NewRequest(http.MethodPost, "/api/registrations/cancel", strings.NewReader(`{"ticket_type_id":1,"user_id":"user_Attacker"}`))
		r = asUser(r, "user_Authenticated")
		w := httptest.NewRecorder()
		testPublicMux(queryReturning(nil), command).ServeHTTP(w, r)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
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
		code   string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("invalid ticket type id", input{path: "/api/ticket-types/nope/status", user: "user_admin"}, want{status: http.StatusBadRequest, code: "invalid_ticket_type_id"}),
		testx.NewCase("non-positive ticket type id", input{path: "/api/ticket-types/0/status", user: "user_admin"}, want{status: http.StatusBadRequest, code: "invalid_ticket_type_id"}),
		testx.NewCase("database error", input{path: "/api/ticket-types/1/status", user: "user_admin", err: errors.New("db")}, want{status: http.StatusInternalServerError}),
		testx.NewCase("general user", input{path: "/api/ticket-types/1/status", user: "user_regular"}, want{status: http.StatusForbidden}),
	).Run(func(t *testing.T, in input, want want) {
		r := httptest.NewRequest(http.MethodGet, in.path, nil)
		r = asUser(r, in.user)
		w := httptest.NewRecorder()
		testAdminMux(t, adminDB(t), queryReturning(in.err), commandReturning(nil)).ServeHTTP(w, r)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d", w.Code, want.status)
		}
		if want.code != "" && !strings.Contains(w.Body.String(), `"error":"`+want.code+`"`) {
			t.Fatalf("body = %s, want code %q", w.Body.String(), want.code)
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
	).Run(func(t *testing.T, in statusInput, want statusWant) {
		query := queryReturning(nil)
		r := httptest.NewRequest(http.MethodGet, in.path, nil)
		r = asUser(r, "user_admin")
		w := httptest.NewRecorder()
		testAdminMux(t, adminDB(t), query, commandReturning(nil)).ServeHTTP(w, r)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d", w.Code, want.status)
		}
		var status ticket.Status
		if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil || status.Reserved != 1 || status.TicketTypeID != want.ticketID {
			t.Fatalf("status body: %s: %v", w.Body.String(), err)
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
		page         int
		eventID      int64
		filterStatus string
		ticket       string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("defaults page and filters", input{path: "/api/admin/events/7/registrations"}, want{status: http.StatusOK, page: 1, eventID: 7}),
		testx.NewCase("forwards filters and page", input{path: "/api/admin/events/7/registrations?status=cancelled&ticket=12&page=3"}, want{status: http.StatusOK, page: 3, eventID: 7, filterStatus: "cancelled", ticket: "12"}),
		testx.NewCase("rejects invalid event id", input{path: "/api/admin/events/0/registrations"}, want{status: http.StatusBadRequest}),
		testx.NewCase("rejects nonnumeric page", input{path: "/api/admin/events/7/registrations?page=abc"}, want{status: http.StatusBadRequest}),
		testx.NewCase("rejects page below one", input{path: "/api/admin/events/7/registrations?page=0"}, want{status: http.StatusBadRequest}),
		testx.NewCase("reports query errors", input{path: "/api/admin/events/7/registrations", err: errors.New("db")}, want{status: http.StatusInternalServerError}),
	).Run(func(t *testing.T, in input, want want) {
		query := queryReturning(in.err)
		req := httptest.NewRequest(http.MethodGet, in.path, nil)
		req = asUser(req, "user_admin")
		w := httptest.NewRecorder()
		testAdminMux(t, adminDB(t), query, commandReturning(nil)).ServeHTTP(w, req)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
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
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("sold out", input{err: ticket.ErrSoldOut}, want{status: http.StatusConflict}),
		testx.NewCase("duplicate", input{err: ticket.ErrDuplicate}, want{status: http.StatusConflict}),
		testx.NewCase("unpublished", input{err: ticket.ErrUnpublished}, want{status: http.StatusConflict}),
		testx.NewCase("registration not started", input{err: ticket.ErrRegistrationNotStarted}, want{status: http.StatusConflict}),
		testx.NewCase("registration ended", input{err: ticket.ErrRegistrationEnded}, want{status: http.StatusConflict}),
		testx.NewCase("event ended", input{err: ticket.ErrEventEnded}, want{status: http.StatusConflict}),
		testx.NewCase("ticket type deleted concurrently", input{err: ticket.ErrTicketTypeNotFound}, want{status: http.StatusNotFound}),
		testx.NewCase("unexpected database error", input{err: errors.New("db")}, want{status: http.StatusInternalServerError}),
	).Run(func(t *testing.T, in input, want want) {
		req := httptest.NewRequest(http.MethodPost, "/api/registrations", strings.NewReader(`{"ticket_type_id":1}`))
		req = asUser(req, "user_1")
		w := httptest.NewRecorder()
		testPublicMux(queryReturning(nil), commandReturning(in.err)).ServeHTTP(w, req)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
		}
	})
}

func TestAdminTicketMutationErrors(t *testing.T) {
	type input struct {
		method, path string
		err          error
	}
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("create rejects foreign key", input{method: http.MethodPost, path: "/api/events/1/ticket-types", err: errors.New("FOREIGN KEY constraint failed")}, want{status: http.StatusNotFound}),
		testx.NewCase("create rejects invalid registration period", input{method: http.MethodPost, path: "/api/events/1/ticket-types", err: errors.New("invalid_registration_period")}, want{status: http.StatusBadRequest}),
		testx.NewCase("create maps capacity constraint", input{method: http.MethodPost, path: "/api/events/1/ticket-types", err: errors.New("CHECK constraint failed")}, want{status: http.StatusConflict}),
		testx.NewCase("update maps missing ticket type", input{method: http.MethodPut, path: "/api/ticket-types/1", err: ticket.ErrNotFound}, want{status: http.StatusNotFound}),
		testx.NewCase("update reports database failure", input{method: http.MethodPut, path: "/api/ticket-types/1", err: errors.New("db")}, want{status: http.StatusInternalServerError}),
	).Run(func(t *testing.T, in input, want want) {
		req := httptest.NewRequest(in.method, in.path, strings.NewReader(`{"name":"General","capacity":1}`))
		req = asUser(req, "user_admin")
		w := httptest.NewRecorder()
		testAdminMux(t, adminDB(t), queryReturning(nil), commandReturning(in.err)).ServeHTTP(w, req)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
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
		id     int64
	}
	testx.NewTable[input, want](t,
		testx.NewCase("create ticket type", input{http.MethodPost, "/api/events/1/ticket-types", `{"name":"General","capacity":20}`}, want{http.StatusCreated, 1}),
		testx.NewCase("edit ticket type", input{http.MethodPut, "/api/ticket-types/3", `{"name":"General","capacity":20}`}, want{http.StatusOK, 3}),
	).Run(func(t *testing.T, in input, want want) {
		command := commandReturning(nil)
		req := httptest.NewRequest(in.method, in.path, strings.NewReader(in.body))
		req = asUser(req, "user_admin")
		w := httptest.NewRecorder()
		testAdminMux(t, adminDB(t), queryReturning(nil), command).ServeHTTP(w, req)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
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
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusInternalServerError)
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
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("profile store unavailable", input{profile: nil}, want{status: http.StatusBadGateway}),
		testx.NewCase("profile lookup fails", input{profile: profileReturning("", errors.New("Clerk unavailable"))}, want{status: http.StatusBadGateway}),
		testx.NewCase("participant name missing", input{profile: profileReturning("", nil)}, want{status: http.StatusForbidden}),
	).Run(func(t *testing.T, in input, want want) {
		command := commandReturning(nil)
		h := ticket.NewHandler(queryReturning(nil), command, in.profile)
		req := httptest.NewRequest(http.MethodPost, "/api/registrations", strings.NewReader(`{"ticket_type_id":1}`))
		req = asUser(req, "user_1")
		w := httptest.NewRecorder()
		h.Register(w, req)
		if w.Code != want.status || len(command.RegisterCalls()) != 0 {
			t.Fatalf("status = %d, Register calls = %+v; want %d and no registration", w.Code, command.RegisterCalls(), want.status)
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
		if w.Code != want.status || len(command.RegisterCalls()) != 0 {
			t.Fatalf("status = %d, Register calls = %+v; want status %d", w.Code, command.RegisterCalls(), want.status)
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
