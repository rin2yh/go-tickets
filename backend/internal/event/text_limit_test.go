package event_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rin2yh/go-tickets/internal/event"
	"github.com/rin2yh/go-tickets/x/test"
)

// mixedText は絵文字と日本語を交互に並べた n 文字の文字列を返す。UTF-16 やバイトの長さでは上限と食い違う。
func mixedText(n int) string {
	runes := []rune(strings.Repeat("😀あ", n/2+1))
	return string(runes[:n])
}

func TestEventTextLengthLimits(t *testing.T) {
	type input struct{ field, value string }
	type want struct{ code string }
	cases := []testx.Case[input, want]{
		testx.NewCase("description at limit", input{"description", mixedText(10000)}, want{}),
		testx.NewCase("description over limit", input{"description", mixedText(10001)}, want{"invalid_description"}),
		testx.NewCase("short venue name", input{"venue_name", mixedText(1)}, want{}),
		testx.NewCase("venue name at limit", input{"venue_name", mixedText(200)}, want{}),
		testx.NewCase("venue name over limit", input{"venue_name", mixedText(201)}, want{"invalid_venue_name"}),
		testx.NewCase("venue name spaces are counted", input{"venue_name", mixedText(199) + "  "}, want{"invalid_venue_name"}),
		testx.NewCase("short venue address", input{"venue_address", mixedText(1)}, want{}),
		testx.NewCase("venue address at limit", input{"venue_address", mixedText(200)}, want{}),
		testx.NewCase("venue address over limit", input{"venue_address", mixedText(201)}, want{"invalid_venue_address"}),
	}
	t.Run("create", func(t *testing.T) {
		testx.NewTable[input, want](t, cases...).Run(func(t *testing.T, in input, want want) {
			w := httptest.NewRecorder()
			event.NewHandler(&event.QueryMock{}, commandReturning(nil)).CreateEvent(w, httptest.NewRequest(http.MethodPost, "/events", textBody(t, in.field, in.value)))
			assertTextLimit(t, w, http.StatusCreated, want.code)
		})
	})
	t.Run("update", func(t *testing.T) {
		testx.NewTable[input, want](t, cases...).Run(func(t *testing.T, in input, want want) {
			r := httptest.NewRequest(http.MethodPut, "/events/1", textBody(t, in.field, in.value))
			r.SetPathValue("id", "1")
			w := httptest.NewRecorder()
			event.NewHandler(&event.QueryMock{}, commandReturning(nil)).UpdateEvent(w, r)
			assertTextLimit(t, w, http.StatusOK, want.code)
		})
	})
}

func textBody(t *testing.T, field, value string) *strings.Reader {
	t.Helper()
	body, err := json.Marshal(map[string]string{"name": "Event", field: value})
	if err != nil {
		t.Fatal(err)
	}
	return strings.NewReader(string(body))
}

// assertTextLimit は code が空なら成功の status を、あれば 400 とそのコードを確かめる。
func assertTextLimit(t *testing.T, w *httptest.ResponseRecorder, ok int, code string) {
	t.Helper()
	if code == "" {
		if w.Code != ok {
			t.Fatalf("status = %d, want %d: %s", w.Code, ok, w.Body.String())
		}
		return
	}
	assertErrorCode(t, w, code)
}
