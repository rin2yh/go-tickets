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
		// 文字列の大小で比べる変異を殺すため、"draft" より前と "published" より後の値も確かめる。
		testx.NewCase("publication status before draft", input{`{"name":"Event","publication_status":"archived"}`}, want{"invalid_publication_status"}),
		testx.NewCase("publication status after published", input{`{"name":"Event","publication_status":"scheduled"}`}, want{"invalid_publication_status"}),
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

// TestHandlerErrorCodes は、読み取りの失敗と見つからないときに、利用者に返すエラーコードを確かめる。
func TestHandlerErrorCodes(t *testing.T) {
	type input struct {
		serve func(*event.Handler, http.ResponseWriter, *http.Request)
		err   error
	}
	type want struct {
		status int
		code   string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("public list database error", input{(*event.Handler).Events, errors.New("db")}, want{http.StatusInternalServerError, "database_error"}),
		testx.NewCase("admin list database error", input{(*event.Handler).AdminEvents, errors.New("db")}, want{http.StatusInternalServerError, "database_error"}),
		testx.NewCase("public detail not found", input{(*event.Handler).Event, sql.ErrNoRows}, want{http.StatusNotFound, "not_found"}),
		testx.NewCase("public detail database error", input{(*event.Handler).Event, errors.New("db")}, want{http.StatusInternalServerError, "database_error"}),
		testx.NewCase("admin detail not found", input{(*event.Handler).AdminEvent, sql.ErrNoRows}, want{http.StatusNotFound, "not_found"}),
		testx.NewCase("admin detail database error", input{(*event.Handler).AdminEvent, errors.New("db")}, want{http.StatusInternalServerError, "database_error"}),
	).Run(func(t *testing.T, in input, want want) {
		r := httptest.NewRequest(http.MethodGet, "/events/1", nil)
		r.SetPathValue("id", "1")
		w := httptest.NewRecorder()
		in.serve(event.NewHandler(queryReturning(event.Event{}, nil, in.err), &event.CommandMock{}), w, r)
		assertError(t, w, want.status, want.code)
	})
}

// TestHandlerEventJSON は、イベントと券種を JSON にするときのキーを確かめる。
func TestHandlerEventJSON(t *testing.T) {
	start, end, venue, address := "2099-01-01T00:00:00Z", "2099-01-02T00:00:00Z", "Hall", "Tokyo"
	regStart, regEnd, count := "2000-01-01T00:00:00Z", "2099-01-01T00:00:00Z", int64(3)
	item := event.Event{ID: 1, Name: "Event", Description: "Details", StartsAt: &start, EndsAt: &end, VenueName: &venue, VenueAddress: &address, PublicationStatus: "published", TicketTypes: []event.TicketType{{ID: 11, Name: "General", Capacity: 5, Reserved: 2, RegistrationStartsAt: &regStart, RegistrationEndsAt: &regEnd, RegistrationCount: &count}}}
	r := httptest.NewRequest(http.MethodGet, "/events/1", nil)
	r.SetPathValue("id", "1")
	w := httptest.NewRecorder()
	event.NewHandler(queryReturning(item, nil, nil), &event.CommandMock{}).AdminEvent(w, r)
	const want = `{"id":1,"name":"Event","description":"Details","starts_at":"2099-01-01T00:00:00Z","ends_at":"2099-01-02T00:00:00Z","venue_name":"Hall","venue_address":"Tokyo","publication_status":"published","ticket_types":[{"id":11,"name":"General","capacity":5,"reserved":2,"registration_starts_at":"2000-01-01T00:00:00Z","registration_ends_at":"2099-01-01T00:00:00Z","registration_count":3}]}`
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != want {
		t.Fatalf("response = %d %s\nwant %s", w.Code, w.Body.String(), want)
	}
}

// TestHandlerRejectsBeforeCallingStore は、id や本文が不正なときに、エラーを 1 つだけ返し、Query・Command を呼ばないことを確かめる。
// 空の生成物は呼ばれると panic する。
func TestHandlerRejectsBeforeCallingStore(t *testing.T) {
	type input struct {
		serve    func(*event.Handler, http.ResponseWriter, *http.Request)
		id, body string
	}
	type want struct{ code string }
	testx.NewTable[input, want](t,
		testx.NewCase("detail with invalid id", input{serve: (*event.Handler).Event, id: "nope"}, want{"invalid_event_id"}),
		testx.NewCase("admin detail with invalid id", input{serve: (*event.Handler).AdminEvent, id: "0"}, want{"invalid_event_id"}),
		testx.NewCase("create with malformed body", input{serve: (*event.Handler).CreateEvent, body: `{`}, want{"invalid_request"}),
		testx.NewCase("update with negative id", input{serve: (*event.Handler).UpdateEvent, id: "-1", body: `{"name":"Event"}`}, want{"invalid_event_id"}),
		testx.NewCase("update with malformed body", input{serve: (*event.Handler).UpdateEvent, id: "1", body: `{`}, want{"invalid_request"}),
		testx.NewCase("delete with invalid id", input{serve: (*event.Handler).DeleteEvent, id: "-1"}, want{"invalid_event_id"}),
		testx.NewCase("create published without description", input{serve: (*event.Handler).CreateEvent, body: `{"name":"Event","publication_status":"published"}`}, want{"description_required"}),
		testx.NewCase("create published without datetime", input{serve: (*event.Handler).CreateEvent, body: `{"name":"Event","description":"Details","publication_status":"published"}`}, want{"event_datetime_required"}),
		testx.NewCase("create published with details", input{serve: (*event.Handler).CreateEvent, body: publishedBody}, want{"ticket_types_required"}),
		testx.NewCase("update published without description", input{serve: (*event.Handler).UpdateEvent, id: "1", body: `{"name":"Event","description":" ","publication_status":"published"}`}, want{"description_required"}),
		testx.NewCase("update published without datetime", input{serve: (*event.Handler).UpdateEvent, id: "1", body: `{"name":"Event","description":"Details","publication_status":"published","starts_at":"2099-02-01T00:00:00Z"}`}, want{"event_datetime_required"}),
		testx.NewCase("start with an invalid date", input{serve: (*event.Handler).CreateEvent, body: `{"name":"Event","starts_at":"2027-13-01T00:00:00Z"}`}, want{"invalid_starts_at"}),
	).Run(func(t *testing.T, in input, want want) {
		r := httptest.NewRequest(http.MethodPost, "/events/"+in.id, strings.NewReader(in.body))
		r.SetPathValue("id", in.id)
		w := httptest.NewRecorder()
		in.serve(event.NewHandler(&event.QueryMock{}, &event.CommandMock{}), w, r)
		assertError(t, w, http.StatusBadRequest, want.code)
	})
}

// TestHandlerWriteSuccess は、作成・更新・削除が成功したときの応答と、Command に渡す値を確かめる。
func TestHandlerWriteSuccess(t *testing.T) {
	t.Run("create", func(t *testing.T) {
		command := commandReturning(nil)
		w := httptest.NewRecorder()
		event.NewHandler(&event.QueryMock{}, command).CreateEvent(w, httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(`{"name":" Event ","venue_name":"Hall"}`)))
		if w.Code != http.StatusCreated || strings.TrimSpace(w.Body.String()) != `{"id":42}` {
			t.Fatalf("response = %d %s", w.Code, w.Body.String())
		}
		if calls := command.CreateEventCalls(); len(calls) != 1 || calls[0].Input.Name != "Event" || calls[0].Input.PublicationStatus != "draft" || calls[0].Input.VenueName == nil || *calls[0].Input.VenueName != "Hall" {
			t.Fatalf("CreateEvent calls = %+v", calls)
		}
	})
	t.Run("update", func(t *testing.T) {
		command := commandReturning(nil)
		r := httptest.NewRequest(http.MethodPut, "/events/19", strings.NewReader(publishedBody))
		r.SetPathValue("id", "19")
		w := httptest.NewRecorder()
		event.NewHandler(&event.QueryMock{}, command).UpdateEvent(w, r)
		if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"status":"updated"}` {
			t.Fatalf("response = %d %s", w.Code, w.Body.String())
		}
		if calls := command.UpdateEventCalls(); len(calls) != 1 || calls[0].ID != 19 || calls[0].Input.PublicationStatus != "published" {
			t.Fatalf("UpdateEvent calls = %+v", calls)
		}
	})
	t.Run("delete accepts the largest id", func(t *testing.T) {
		command := commandReturning(nil)
		r := httptest.NewRequest(http.MethodDelete, "/events/9223372036854775807", nil)
		r.SetPathValue("id", "9223372036854775807")
		w := httptest.NewRecorder()
		event.NewHandler(&event.QueryMock{}, command).DeleteEvent(w, r)
		if w.Code != http.StatusNoContent {
			t.Fatalf("status = %d", w.Code)
		}
		if calls := command.DeleteEventCalls(); len(calls) != 1 || calls[0].ID != 9223372036854775807 {
			t.Fatalf("DeleteEvent calls = %+v", calls)
		}
	})
}

// TestHandlerWriteErrorCodes は、Command の失敗を、利用者に返すエラーコードに対応付けることを確かめる。
func TestHandlerWriteErrorCodes(t *testing.T) {
	type input struct {
		update bool
		err    error
	}
	type want struct {
		status int
		code   string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("create not found", input{err: event.ErrNotFound}, want{http.StatusNotFound, "not_found"}),
		testx.NewCase("create event incomplete", input{err: errors.New("CHECK constraint failed: event_incomplete")}, want{http.StatusBadRequest, "event_incomplete"}),
		testx.NewCase("create registration period missing", input{err: errors.New("invalid_registration_period")}, want{http.StatusBadRequest, "ticket_registration_period_required"}),
		testx.NewCase("create database error", input{err: errors.New("db")}, want{http.StatusInternalServerError, "database_error"}),
		testx.NewCase("update not found", input{update: true, err: event.ErrNotFound}, want{http.StatusNotFound, "not_found"}),
		testx.NewCase("update ticket types required", input{update: true, err: errors.New("ticket_types_required")}, want{http.StatusBadRequest, "ticket_types_required"}),
	).Run(func(t *testing.T, in input, want want) {
		h := event.NewHandler(&event.QueryMock{}, commandReturning(in.err))
		w := httptest.NewRecorder()
		if in.update {
			r := httptest.NewRequest(http.MethodPut, "/events/1", strings.NewReader(`{"name":"Event"}`))
			r.SetPathValue("id", "1")
			h.UpdateEvent(w, r)
		} else {
			h.CreateEvent(w, httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(`{"name":"Event"}`)))
		}
		assertError(t, w, want.status, want.code)
	})
}

// TestHandlerBodySizeLimit は、本文の上限（1 MiB）ちょうどは読み、1 バイトでも超えれば invalid_request にすることを確かめる。
func TestHandlerBodySizeLimit(t *testing.T) {
	const limit = 1 << 20
	body := func(size int) string {
		const head, tail = `{"name":"Event"`, `}`
		return head + strings.Repeat(" ", size-len(head)-len(tail)) + tail
	}
	t.Run("at limit", func(t *testing.T) {
		w := httptest.NewRecorder()
		event.NewHandler(&event.QueryMock{}, commandReturning(nil)).CreateEvent(w, httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(body(limit))))
		if w.Code != http.StatusCreated {
			t.Fatalf("status = %d: %s", w.Code, w.Body.String())
		}
	})
	t.Run("over limit", func(t *testing.T) {
		w := httptest.NewRecorder()
		event.NewHandler(&event.QueryMock{}, &event.CommandMock{}).CreateEvent(w, httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(body(limit+1))))
		assertError(t, w, http.StatusBadRequest, "invalid_request")
	})
}

// assertError は、status と、本文がエラーコード code だけの JSON であることを確かめる。
func assertError(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if w.Code != status || strings.TrimSpace(w.Body.String()) != `{"error":"`+code+`"}` {
		t.Fatalf("response = %d %s, want %d %q", w.Code, w.Body.String(), status, code)
	}
}
