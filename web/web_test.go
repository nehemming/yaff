package web_test

import (
	"errors"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nehemming/yaff"
	"github.com/nehemming/yaff/web"
)

type order struct {
	ID   int    `json:"id"`
	Note string `json:"note"`
}

var orders = []order{{1, "<script>alert(1)</script>"}}

func TestFuncs(t *testing.T) {
	t.Parallel()
	style := yaff.HTML{Class: "base", CellClass: "cell", Grid: true}
	for name, tc := range map[string]struct {
		funcs template.FuncMap
		text  string
		want  string
	}{
		"table":         {web.Funcs(), `{{table .}}`, "<table>\n"},
		"table class":   {web.Funcs(), `{{table . "orders wide"}}`, `<table class="orders wide">`},
		"grid":          {web.Funcs(), `{{grid .}}`, `<div role="table">`},
		"style":         {web.FuncsWith(style), `{{table .}}`, `<table class="base">`},
		"style adds up": {web.FuncsWith(style), `{{grid . "a" "b"}}`, `<div role="table" class="base a b">`},
		"escaped once":  {web.Funcs(), `{{table .}}`, `<td>&lt;script&gt;alert(1)&lt;/script&gt;</td>`},
	} {
		page := template.Must(template.New("page").Funcs(tc.funcs).Parse(tc.text))
		var sb strings.Builder
		if err := page.Execute(&sb, orders); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if !strings.Contains(sb.String(), tc.want) || strings.Contains(sb.String(), "<script>") {
			t.Errorf("%s: got\n%s\nwant %s", name, &sb, tc.want)
		}
	}
}

func TestFuncs_Error(t *testing.T) {
	t.Parallel()
	page := template.Must(template.New("page").Funcs(web.Funcs()).Parse(`{{table .}}`))
	if err := page.Execute(&strings.Builder{}, make(chan int)); err == nil {
		t.Error("no error for a channel")
	}
}

func TestWrite(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	if err := web.WriteWith(rec, orders, yaff.HTML{Class: "orders"}); err != nil {
		t.Fatal(err)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	if !strings.HasPrefix(rec.Body.String(), `<table class="orders">`) {
		t.Errorf("body = %s", rec.Body)
	}
}

// After an error the caller must still be able to send its own response.
func TestWrite_ValueError(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	if err := web.Write(rec, make(chan int)); err == nil {
		t.Error("no error for a channel")
	}
	if rec.Body.Len() != 0 || len(rec.Header()) != 0 {
		t.Errorf("sent %v %q", rec.Header(), rec.Body)
	}
}

var errClosed = errors.New("connection closed")

type closedResponse struct{ http.ResponseWriter }

func (closedResponse) Write([]byte) (int, error) { return 0, errClosed }

func TestWrite_ResponseError(t *testing.T) {
	t.Parallel()
	if err := web.Write(closedResponse{httptest.NewRecorder()}, orders); !errors.Is(err, errClosed) {
		t.Errorf("err = %v, want %v", err, errClosed)
	}
}
