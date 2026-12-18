package event_test

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rin2yh/go-tickets/internal/event"
	"github.com/rin2yh/go-tickets/x/test"
)

const (
	publishedBody = `{"name":"Event","description":"Details","starts_at":"2099-02-01T00:00:00Z","ends_at":"2099-02-02T00:00:00Z","publication_status":"published"}`
	draftBody     = `{"name":"Event","description":"Details","starts_at":"2099-02-01T00:00:00Z","ends_at":"2099-02-02T00:00:00Z","publication_status":"draft"}`
	emptyDraft    = `INSERT INTO events(id, name) VALUES (4, 'Draft');`
	draftWithTick = emptyDraft + `INSERT INTO ticket_types(id, event_id, name, capacity, registration_starts_at, registration_ends_at) VALUES (41, 4, 'General', 1, '2000-01-01T00:00:00Z', '2099-01-01T00:00:00Z');`
)

// 券種が 0 件のイベントは公開できない。作成は API が入力で拒み、更新は trigger の拒否を API が同じコードで返す。
func TestPublishRequiresTicketTypes(t *testing.T) {
	type input struct {
		setup string
		id    string
		body  string
	}
	type want struct {
		status int
		code   string
		stored string
	}
	testx.NewTable[input, want](t,
		testx.NewCase("create published", input{body: publishedBody}, want{status: http.StatusBadRequest, code: "ticket_types_required"}),
		testx.NewCase("create draft", input{body: draftBody}, want{status: http.StatusCreated}),
		testx.NewCase("publish without ticket types", input{setup: emptyDraft, id: "4", body: publishedBody}, want{status: http.StatusBadRequest, code: "ticket_types_required", stored: "draft"}),
		testx.NewCase("publish with a ticket type", input{setup: draftWithTick, id: "4", body: publishedBody}, want{status: http.StatusOK, stored: "published"}),
		testx.NewCase("save draft without ticket types", input{setup: emptyDraft, id: "4", body: draftBody}, want{status: http.StatusOK, stored: "draft"}),
		testx.NewCase("published event without ticket types stays unsaved", input{id: "3", body: publishedBody}, want{status: http.StatusBadRequest, code: "ticket_types_required", stored: "published"}),
	).Run(func(t *testing.T, in input, want want) {
		db := seededDB(t, in.setup)
		w := servePublish(event.NewHandler(event.SQLQuery{DB: db}, event.SQLCommand{DB: db}), in.id, in.body)
		if w.Code != want.status || !strings.Contains(w.Body.String(), want.code) {
			t.Fatalf("response = %d %s, want %d %q", w.Code, w.Body.String(), want.status, want.code)
		}
		assertStoredStatus(t, db, in.id, want.stored)
	})
}

// servePublish は id が空なら作成、あれば更新として送る。
func servePublish(h *event.Handler, id, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	if id == "" {
		h.CreateEvent(w, httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(body)))
		return w
	}
	r := httptest.NewRequest(http.MethodPut, "/events/"+id, strings.NewReader(body))
	r.SetPathValue("id", id)
	h.UpdateEvent(w, r)
	return w
}

// assertStoredStatus は更新したイベントの公開状態を確かめる。作成（id が空）では確かめない。
func assertStoredStatus(t *testing.T, db *sql.DB, id, want string) {
	t.Helper()
	if id == "" {
		return
	}
	var got string
	if err := db.QueryRow(`SELECT publication_status FROM events WHERE id = ?`, id).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("publication_status = %q, want %q", got, want)
	}
}
