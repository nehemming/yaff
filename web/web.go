// Package web shows Go values as HTML tables in web pages. It connects package
// yaff to html/template and net/http.
//
// # In a page
//
// Give your template the functions from [Funcs], then write {{table}} where the
// table should go:
//
//	var page = template.Must(template.New("page").Funcs(web.Funcs()).Parse(`
//	    <h1>Orders</h1>
//	    {{table .Orders "orders"}}
//	`))
//
// Call Funcs before Parse, or the template will not know the functions. The text
// after the value is optional, and holds CSS classes for the table.
//
// Execute the page into a buffer first. If a value cannot be shown, you can then
// send an error instead of half a page:
//
//	func showOrders(w http.ResponseWriter, r *http.Request) {
//	    var body bytes.Buffer
//	    if err := page.Execute(&body, data); err != nil {
//	        http.Error(w, "cannot show the orders", http.StatusInternalServerError)
//	        return
//	    }
//	    w.Header().Set("Content-Type", "text/html; charset=utf-8")
//	    body.WriteTo(w)
//	}
//
// # As a response
//
// [Write] answers a request with only the table, for a script to place in a page
// that is already open:
//
//	func ordersTable(w http.ResponseWriter, r *http.Request) {
//	    if err := web.Write(w, orders); err != nil {
//	        http.Error(w, "cannot show the orders", http.StatusInternalServerError)
//	    }
//	}
//
// # Styling
//
// The output has no styles of its own. Set the classes of rows, cells and columns
// with [FuncsWith] or [WriteWith], and write the CSS for them in your style sheet.
//
// # What it accepts
//
// Any value that [yaff.Write] accepts will do. Every cell is escaped, so data
// cannot add markup or scripts to the page. An empty list gives no output: use
// {{if .Orders}} to show a message instead.
//
// This is a package of its own so that a program which only prints to a
// terminal does not have to include html/template and net/http.
package web

import (
	"fmt"
	"html/template"
	"io"
	"net/http"
	"strings"

	"github.com/nehemming/yaff"
)

// Funcs returns the template functions:
//
//   - {{table .Orders}} writes a <table>.
//   - {{grid .Orders}} writes the same with <div> and <span> elements.
//
// Both take CSS classes for the whole table after the value, as in
// {{table .Orders "orders wide"}}.
func Funcs() template.FuncMap { return FuncsWith(yaff.HTML{}) }

// FuncsWith is like [Funcs], and uses the classes in style for every table.
// Classes given in the template are added to style.Class. The function decides
// between a table and a grid, so style.Grid is not used.
func FuncsWith(style yaff.HTML) template.FuncMap {
	render := func(grid bool) func(any, ...string) (template.HTML, error) {
		return func(v any, classes ...string) (template.HTML, error) {
			s := style
			s.Grid = grid
			s.Class = strings.Join(append([]string{style.Class}, classes...), " ")
			return Render(v, s)
		}
	}
	return template.FuncMap{"table": render(false), "grid": render(true)}
}

// Render returns v as HTML that a template inserts as it is.
func Render(v any, style yaff.HTML) (template.HTML, error) {
	var sb strings.Builder
	if err := (&yaff.Writer{HTML: style}).Write(&sb, yaff.FormatHTML, v); err != nil {
		return "", fmt.Errorf("web: %w", err)
	}
	return template.HTML(sb.String()), nil //nolint:gosec // yaff escapes every cell and class
}

// Write sends v as an HTML response. See [WriteWith] to set CSS classes.
func Write(w http.ResponseWriter, v any) error { return WriteWith(w, v, yaff.HTML{}) }

// WriteWith sends v as an HTML response that uses style. The response is only
// the table, not a whole page.
//
// If v cannot be shown, it returns an error and sends nothing, so the caller can
// still answer with [http.Error].
func WriteWith(w http.ResponseWriter, v any, style yaff.HTML) error {
	doc, err := Render(v, style)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := io.WriteString(w, string(doc)); err != nil {
		return fmt.Errorf("web: writing the response: %w", err)
	}
	return nil
}
