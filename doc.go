// Package yaff (yet another flexible formatter) writes Go values as tables,
// JSON, CSV, tab-separated text, Markdown or HTML. It uses only the standard
// library. Package web helps to show values in web pages.
//
//	type Service struct {
//	    Name   string `json:"name"`
//	    Status string `json:"status"`
//	}
//
//	services := []Service{{"api", "running"}, {"db", "stopped"}}
//	err := yaff.Write(os.Stdout, yaff.FormatTable, services)
//
// Output:
//
//	+------+---------+
//	| name | status  |
//	+------+---------+
//	| api  | running |
//	| db   | stopped |
//	+------+---------+
//
// # Choosing a format
//
//	FormatTable     people reading a terminal
//	FormatJSON      indented JSON
//	FormatCompact   JSON on one line, for JSON Lines and logs
//	FormatCSV       spreadsheets and data tools
//	FormatPlain     tab-separated text, for tools such as cut and awk
//	FormatMarkdown  GitHub issues and documents
//	FormatHTML      web pages, styled with your own CSS
//
// To let the user of a command choose, make the format a flag:
//
//	var format yaff.Format
//	flag.TextVar(&format, "output", yaff.FormatTable, "table, json or csv")
//	flag.Parse()
//	err := yaff.Write(os.Stdout, format, services)
//
// With another flag package, read a string and pass it to [ParseFormat].
//
// # Settings
//
// [Write] needs no settings. Use a [Writer] to change the width of a table or
// the CSS classes of HTML:
//
//	w := yaff.Writer{MaxWidth: 120}
//	err := w.Write(os.Stdout, yaff.FormatTable, services)
//
// # Web pages
//
// Package [github.com/nehemming/yaff/web] adds {{table .Services}} to
// html/template, and sends a value as an HTML response.
//
// # Rows and columns
//
// A slice or array gives one row per element, a struct or map gives one row,
// and any other value gives a single "value" column. A [json.RawMessage] or
// []byte holds a JSON document, which is decoded first. An empty slice writes
// nothing in the row-based formats, and [] in JSON.
//
// Struct columns follow the encoding/json rules: json tag names, "-" to skip a
// field, and embedded structs flattened. Map columns are sorted by key. When
// the rows differ, the output has every column found in any of them, and a cell
// is empty where its row lacks that column.
//
// # Cells
//
// A cell uses the value's MarshalText, Error or String method when it has one.
// Lists are joined with "; ", a []byte is base64, and a nested struct or map is
// compact JSON. A value JSON cannot represent, such as a channel or a structure
// that contains itself, is an error.
//
// The row-based formats read a row struct's exported fields directly. They do
// not call the row's own MarshalJSON, so do not rely on that method to hide a
// field: tag it `json:"-"`.
//
// # Errors
//
// Write reads every row before it writes anything. A value that cannot be shown
// is an error that names its row and column, and leaves the output untouched. An
// error from the output, such as a full disk, is always returned.
//
// # Untrusted text
//
// Tables, plain text and Markdown show control characters, line breaks and
// text-direction overrides as escapes such as \n and \x1b, so data cannot drive
// the terminal or forge a row. Markdown also escapes markup. CSV removes the
// leading characters that make a spreadsheet run a cell as a formula, see
// [FormatCSV]. HTML escapes markup, and keeps line breaks. JSON writes the same
// characters as \u escapes, which leaves its data unchanged.
package yaff
