package event_test

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rin2yh/go-tickets/internal/event"
	"github.com/rin2yh/go-tickets/x/test"
)

// queryReturning は、どの読み取りも同じ結果を返す event.QueryMock を返す。
func queryReturning(e event.Event, events []event.Event, err error) *event.QueryMock {
	return &event.QueryMock{
		EventsFunc:      func(context.Context) ([]event.Event, error) { return events, err },
		AdminEventsFunc: func(context.Context) ([]event.Event, error) { return events, err },
		EventFunc:       func(context.Context, int64) (event.Event, error) { return e, err },
		AdminEventFunc:  func(context.Context, int64) (event.Event, error) { return e, err },
	}
}

// commandReturning は、どの書き込みも err を返す event.CommandMock を返す。作成したイベントの ID は 42。
func commandReturning(err error) *event.CommandMock {
	return &event.CommandMock{
		CreateEventFunc: func(context.Context, event.EventInput) (int64, error) { return 42, err },
		UpdateEventFunc: func(context.Context, int64, event.EventInput) error { return err },
		DeleteEventFunc: func(context.Context, int64) error { return err },
	}
}

func TestHandlerListEndpoints(t *testing.T) {
	type input struct {
		admin bool
		query *event.QueryMock
	}
	type want struct {
		status     int
		containsID bool
	}
	testx.NewTable[input, want](t,
		testx.NewCase("public list", input{query: queryReturning(event.Event{}, []event.Event{{ID: 1, Name: "Published"}}, nil)}, want{status: http.StatusOK, containsID: true}),
		testx.NewCase("public list database error", input{query: queryReturning(event.Event{}, nil, errors.New("db"))}, want{status: http.StatusInternalServerError}),
		testx.NewCase("admin list includes drafts", input{admin: true, query: queryReturning(event.Event{}, []event.Event{{ID: 2, PublicationStatus: "draft"}}, nil)}, want{status: http.StatusOK, containsID: true}),
		testx.NewCase("admin list database error", input{admin: true, query: queryReturning(event.Event{}, nil, errors.New("db"))}, want{status: http.StatusInternalServerError}),
	).Run(func(t *testing.T, in input, want want) {
		h := event.NewHandler(in.query, &event.CommandMock{})
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/events", nil)
		if in.admin {
			h.AdminEvents(w, r)
		} else {
			h.Events(w, r)
		}
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d", w.Code, want.status)
		}
		if want.containsID && !strings.Contains(w.Body.String(), `"id":`) {
			t.Fatalf("response = %s", w.Body.String())
		}
	})
}

func TestHandlerAdminEvent(t *testing.T) {
	type input struct {
		query *event.QueryMock
		id    string
	}
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("returns draft", input{query: queryReturning(event.Event{ID: 2, Name: "Draft"}, nil, nil), id: "2"}, want{status: http.StatusOK}),
		testx.NewCase("not found", input{query: queryReturning(event.Event{}, nil, sql.ErrNoRows), id: "2"}, want{status: http.StatusNotFound}),
		testx.NewCase("database failure", input{query: queryReturning(event.Event{}, nil, errors.New("db")), id: "2"}, want{status: http.StatusInternalServerError}),
		testx.NewCase("invalid id", input{query: &event.QueryMock{}, id: "bad"}, want{status: http.StatusBadRequest}),
	).Run(func(t *testing.T, in input, want want) {
		r := httptest.NewRequest(http.MethodGet, "/events/"+in.id, nil)
		r.SetPathValue("id", in.id)
		w := httptest.NewRecorder()
		event.NewHandler(in.query, &event.CommandMock{}).AdminEvent(w, r)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
		}
		if calls := in.query.AdminEventCalls(); in.id != "bad" && (len(calls) != 1 || calls[0].ID != 2) {
			t.Fatalf("calls = %+v", calls)
		}
	})
}

func TestHandlerEvent(t *testing.T) {
	type input struct {
		id  string
		err error
	}
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("invalid id", input{id: "0"}, want{status: http.StatusBadRequest}),
		testx.NewCase("not found", input{id: "1", err: sql.ErrNoRows}, want{status: http.StatusNotFound}),
		testx.NewCase("database error", input{id: "1", err: errors.New("db")}, want{status: http.StatusInternalServerError}),
	).Run(func(t *testing.T, in input, want want) {
		r := httptest.NewRequest(http.MethodGet, "/events/"+in.id, nil)
		r.SetPathValue("id", in.id)
		w := httptest.NewRecorder()
		event.NewHandler(queryReturning(event.Event{}, nil, in.err), &event.CommandMock{}).Event(w, r)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
		}
	})
}

func TestHandlerCreateEvent(t *testing.T) {
	type input struct{ body string }
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("creates a draft", input{body: `{"name":"Draft"}`}, want{status: http.StatusCreated}),
		testx.NewCase("published event requires description", input{body: `{"name":"Event","publication_status":"published"}`}, want{status: http.StatusBadRequest}),
		testx.NewCase("malformed body", input{body: `{`}, want{status: http.StatusBadRequest}),
	).Run(func(t *testing.T, in input, want want) {
		r := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(in.body))
		w := httptest.NewRecorder()
		event.NewHandler(&event.QueryMock{}, commandReturning(nil)).CreateEvent(w, r)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
		}
	})
}

func TestHandlerUpdateEventErrors(t *testing.T) {
	r := httptest.NewRequest(http.MethodPut, "/events/1", strings.NewReader(`{"name":"Draft"}`))
	r.SetPathValue("id", "1")
	w := httptest.NewRecorder()
	event.NewHandler(&event.QueryMock{}, commandReturning(event.ErrNotFound)).UpdateEvent(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestCreateEventValidationAndErrors(t *testing.T) {
	type input struct {
		body       string
		commandErr error
	}
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("name too long", input{body: `{"name":"` + strings.Repeat("n", 201) + `"}`}, want{status: http.StatusBadRequest}),
		testx.NewCase("unknown publication status", input{body: `{"name":"Event","publication_status":"private"}`}, want{status: http.StatusBadRequest}),
		testx.NewCase("invalid datetime", input{body: `{"name":"Event","starts_at":"tomorrow"}`}, want{status: http.StatusBadRequest}),
		testx.NewCase("non UTC datetime", input{body: `{"name":"Event","starts_at":"2027-01-01T00:00:00+09:00"}`}, want{status: http.StatusBadRequest}),
		testx.NewCase("published event without start", input{body: `{"name":"Event","description":"Details","publication_status":"published","ends_at":"2027-01-02T00:00:00Z"}`}, want{status: http.StatusBadRequest}),
		testx.NewCase("event incomplete", input{body: `{"name":"Event"}`, commandErr: errors.New("event_incomplete")}, want{status: http.StatusBadRequest}),
		testx.NewCase("registration period missing", input{body: `{"name":"Event"}`, commandErr: errors.New("invalid_registration_period")}, want{status: http.StatusBadRequest}),
		testx.NewCase("unexpected command error", input{body: `{"name":"Event"}`, commandErr: errors.New("db")}, want{status: http.StatusInternalServerError}),
	).Run(func(t *testing.T, in input, want want) {
		r := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(in.body))
		w := httptest.NewRecorder()
		event.NewHandler(&event.QueryMock{}, commandReturning(in.commandErr)).CreateEvent(w, r)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
		}
	})
}

func TestEventNameLengthCountsCharacters(t *testing.T) {
	type input struct{ name string }
	type want struct {
		status int
		code   string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("200 Japanese characters", input{strings.Repeat("あ", 200)}, want{status: http.StatusCreated}),
		testx.NewCase("201 Japanese characters", input{strings.Repeat("あ", 201)}, want{status: http.StatusBadRequest, code: "invalid_name"}),
		testx.NewCase("200 ASCII characters", input{strings.Repeat("n", 200)}, want{status: http.StatusCreated}),
		testx.NewCase("201 ASCII characters", input{strings.Repeat("n", 201)}, want{status: http.StatusBadRequest, code: "invalid_name"}),
	).Run(func(t *testing.T, in input, want want) {
		w := httptest.NewRecorder()
		event.NewHandler(&event.QueryMock{}, commandReturning(nil)).CreateEvent(w, httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(`{"name":"`+in.name+`"}`)))
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
		}
		if want.code != "" && !strings.Contains(w.Body.String(), `"error":"`+want.code+`"`) {
			t.Fatalf("body = %s, want code %q", w.Body.String(), want.code)
		}
	})
}

func TestEventInputErrorCodes(t *testing.T) {
	type input struct{ body string }
	type want struct{ code string }
	cases := []testx.Case[input, want]{
		testx.NewCase("name too long", input{`{"name":"` + strings.Repeat("n", 201) + `"}`}, want{"invalid_name"}),
		testx.NewCase("empty draft name", input{`{"name":""}`}, want{"invalid_name"}),
		testx.NewCase("whitespace only draft name", input{`{"name":"   "}`}, want{"invalid_name"}),
		testx.NewCase("missing draft name", input{`{}`}, want{"invalid_name"}),
		testx.NewCase("unknown publication status", input{`{"name":"Event","publication_status":"private"}`}, want{"invalid_publication_status"}),
		testx.NewCase("malformed start", input{`{"name":"Event","starts_at":"tomorrow"}`}, want{"invalid_starts_at"}),
		testx.NewCase("non UTC start", input{`{"name":"Event","starts_at":"2027-01-01T00:00:00+09:00"}`}, want{"invalid_starts_at"}),
		testx.NewCase("malformed end", input{`{"name":"Event","ends_at":"tomorrow"}`}, want{"invalid_ends_at"}),
		testx.NewCase("non UTC end", input{`{"name":"Event","starts_at":"2027-01-01T00:00:00Z","ends_at":"2027-01-02T00:00:00+09:00"}`}, want{"invalid_ends_at"}),
		testx.NewCase("start is checked before end", input{`{"name":"Event","starts_at":"tomorrow","ends_at":"tomorrow"}`}, want{"invalid_starts_at"}),
		testx.NewCase("end not after start", input{`{"name":"Event","starts_at":"2027-01-02T00:00:00Z","ends_at":"2027-01-01T00:00:00Z"}`}, want{"invalid_event_period"}),
	}
	t.Run("create", func(t *testing.T) {
		testx.NewTable[input, want](t, cases...).Run(func(t *testing.T, in input, want want) {
			w := httptest.NewRecorder()
			// 入力の検証で止まるので Command は呼ばれない（呼ばれると生成物が panic する）。
			event.NewHandler(&event.QueryMock{}, &event.CommandMock{}).CreateEvent(w, httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(in.body)))
			assertErrorCode(t, w, want.code)
		})
	})
	t.Run("update", func(t *testing.T) {
		testx.NewTable[input, want](t, cases...).Run(func(t *testing.T, in input, want want) {
			r := httptest.NewRequest(http.MethodPut, "/events/1", strings.NewReader(in.body))
			r.SetPathValue("id", "1")
			w := httptest.NewRecorder()
			event.NewHandler(&event.QueryMock{}, &event.CommandMock{}).UpdateEvent(w, r)
			assertErrorCode(t, w, want.code)
		})
	})
}

func assertErrorCode(t *testing.T, w *httptest.ResponseRecorder, code string) {
	t.Helper()
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"error":"`+code+`"`) {
		t.Fatalf("body = %s, want code %q", w.Body.String(), code)
	}
}

func TestUpdateEventInputErrors(t *testing.T) {
	type input struct {
		id, body   string
		commandErr error
	}
	type want struct{ status int }
	testx.NewTable[input, want](t,
		testx.NewCase("valid update", input{id: "4", body: `{"name":"Updated"}`}, want{status: http.StatusOK}),
		testx.NewCase("invalid id", input{id: "-1", body: `{}`}, want{status: http.StatusBadRequest}),
		testx.NewCase("invalid body", input{id: "4", body: `{`}, want{status: http.StatusBadRequest}),
		testx.NewCase("database error", input{id: "4", body: `{"name":"Updated"}`, commandErr: errors.New("db")}, want{status: http.StatusInternalServerError}),
	).Run(func(t *testing.T, in input, want want) {
		r := httptest.NewRequest(http.MethodPut, "/events/"+in.id, strings.NewReader(in.body))
		r.SetPathValue("id", in.id)
		w := httptest.NewRecorder()
		command := commandReturning(in.commandErr)
		event.NewHandler(&event.QueryMock{}, command).UpdateEvent(w, r)
		if w.Code != want.status {
			t.Fatalf("status = %d, want %d: %s", w.Code, want.status, w.Body.String())
		}
		if calls := command.UpdateEventCalls(); want.status == http.StatusOK && (len(calls) != 1 || calls[0].ID != 4 || calls[0].Input.Name != "Updated") {
			t.Fatalf("calls = %+v", calls)
		}
	})
}
