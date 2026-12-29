package yaff

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
)

// ErrUnknownFormat is wrapped by the errors for a format that is not declared
// in this package.
var ErrUnknownFormat = errors.New("yaff: unknown format")

// Format selects how a value is written. Its text form is the lowercase name,
// such as "table". It implements [encoding.TextMarshaler] and
// [encoding.TextUnmarshaler], so it works with [flag.TextVar] and in JSON.
type Format int

const (
	// FormatUnknown is the zero value. [Writer.Write] treats it as [FormatJSON].
	FormatUnknown Format = iota

	// FormatTable is a bordered text table, fitted to the terminal width.
	// See [Writer.MaxWidth].
	FormatTable

	// FormatJSON is indented JSON. Characters that could change how a terminal
	// shows it are written as \u escapes, which stand for the same data.
	FormatJSON

	// FormatCSV is RFC 4180 CSV with a header row.
	//
	// Spreadsheets run cells that look like formulas, so leading "=" and "@"
	// characters are removed. A leading "+" or "-" is removed only when the cell
	// also has a letter and one of "(", "|" or "!", which a harmful formula
	// needs: numbers, phone numbers and names like "-Fund" are kept as they are.
	FormatCSV

	// FormatPlain is tab-separated text with a header row. Nothing is truncated.
	FormatPlain

	// FormatCompact is JSON on a single line, one document per call.
	FormatCompact

	// FormatMarkdown is a GitHub-style Markdown table. Nothing is truncated.
	FormatMarkdown

	// FormatHTML is an HTML table, with every cell escaped. It is a fragment to
	// place in a page, not a whole page. See [Writer.HTML] for its CSS classes,
	// and package web for use with html/template and net/http.
	FormatHTML
)

// formatNames holds the text form of each format, indexed by its value.
var formatNames = [...]string{
	FormatTable:    "table",
	FormatJSON:     "json",
	FormatCSV:      "csv",
	FormatPlain:    "plain",
	FormatCompact:  "compact",
	FormatMarkdown: "markdown",
	FormatHTML:     "html",
}

// IsValid reports whether f is a declared format other than [FormatUnknown].
func (f Format) IsValid() bool {
	return f > FormatUnknown && int(f) < len(formatNames)
}

// TryString returns the text form of f, or an error wrapping
// [ErrUnknownFormat] when f is not valid.
func (f Format) TryString() (string, error) {
	if !f.IsValid() {
		return "", fmt.Errorf("Format(%d): %w", int(f), ErrUnknownFormat)
	}
	return formatNames[f], nil
}

// String returns the text form of f, or "" when f is not valid.
func (f Format) String() string {
	if !f.IsValid() {
		return ""
	}
	return formatNames[f]
}

// MarshalText returns the text form of f. [FormatUnknown] is empty text.
func (f Format) MarshalText() ([]byte, error) {
	if f == FormatUnknown {
		return []byte{}, nil
	}
	s, err := f.TryString()
	return []byte(s), err
}

// UnmarshalText sets f from its text form. Empty text is [FormatUnknown].
func (f *Format) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*f = FormatUnknown
		return nil
	}
	parsed, err := ParseFormat(string(text))
	if err != nil {
		return err
	}
	*f = parsed
	return nil
}

// ParseFormat returns the format named s. Names are lowercase. Any other text
// is an error wrapping [ErrUnknownFormat].
func ParseFormat(s string) (Format, error) {
	for f := FormatTable; f.IsValid(); f++ {
		if formatNames[f] == s {
			return f, nil
		}
	}
	return FormatUnknown, fmt.Errorf("ParseFormat(%q): %w", s, ErrUnknownFormat)
}

// Write writes v to w in the given format, with the default settings. The value
// can be a struct, a map, a list of either, a single value or a JSON document:
//
//	err := yaff.Write(os.Stdout, yaff.FormatTable, services)
//
// See the package documentation for how a value becomes rows and columns, and
// [Writer.Write] for errors. Use a [Writer] to change the settings.
func Write(w io.Writer, format Format, v any) error {
	return (&Writer{}).Write(w, format, v)
}

// Writer writes values with optional settings. The zero value is ready to use,
// and a Writer may be used by several goroutines at once.
type Writer struct {
	// MaxWidth is the widest a [FormatTable] line should be, in terminal columns.
	// Zero means the terminal's width, or 80 when the output is not a terminal.
	// A negative value means no limit. Every row is then as wide as the longest
	// cells, so one long cell in untrusted data can make the output huge.
	//
	// The widest column is shortened first, and shortened cells end in "…". No
	// column goes below 3, and the first column, which usually names the row,
	// keeps up to 12. A table with every column at its minimum can be wider than
	// MaxWidth.
	MaxWidth int

	// HTML sets the layout and CSS classes of [FormatHTML].
	HTML HTML
}

// Write writes v to w in the given format. A format that is not declared in
// this package is written as [FormatJSON].
//
// Rows are read in full before anything is written, so a value that cannot be
// formatted leaves w untouched. A failure from w can leave partial output.
func (wr *Writer) Write(w io.Writer, format Format, v any) error {
	switch format {
	case FormatTable, FormatCSV, FormatPlain, FormatMarkdown, FormatHTML:
		headers, rows, err := extractRows(v)
		if err != nil {
			return err
		}
		if len(headers) == 0 {
			return nil
		}
		return wr.writeRows(w, format, headers, rows)
	case FormatCompact:
		return writeJSON(w, v, "")
	default:
		return writeJSON(w, v, "  ")
	}
}

// writeRows writes the header and rows in one of the row-based formats.
func (wr *Writer) writeRows(w io.Writer, format Format, headers []string, rows [][]string) error {
	// A bufio.Writer keeps its first error and returns it from Flush, so the
	// functions below do not check each write.
	bw := bufio.NewWriter(w)
	switch format {
	case FormatCSV:
		writeCSV(bw, headers, rows)
	case FormatPlain:
		writePlain(bw, headers, rows)
	case FormatMarkdown:
		writeMarkdown(bw, headers, rows)
	case FormatHTML:
		writeHTML(bw, headers, rows, wr.HTML)
	default:
		maxWidth := wr.MaxWidth
		if maxWidth == 0 {
			maxWidth = outputWidth(w)
		}
		writeTable(bw, headers, rows, maxWidth)
	}
	if err := bw.Flush(); err != nil {
		return fmt.Errorf("yaff: writing %s: %w", format, err)
	}
	return nil
}

// writeJSON writes v as one JSON document followed by a newline.
func writeJSON(w io.Writer, v any, indent string) error {
	enc := json.NewEncoder(jsonWriter{w})
	enc.SetIndent("", indent)
	if err := enc.Encode(jsonValue(v)); err != nil {
		return fmt.Errorf("yaff: writing JSON: %w", err)
	}
	return nil
}

// jsonWriter escapes what a json.Encoder writes. The encoder writes a whole
// document at once, so no character is split between two calls.
type jsonWriter struct{ w io.Writer }

func (j jsonWriter) Write(doc []byte) (int, error) {
	if _, err := j.w.Write(escapeJSON(doc)); err != nil {
		return 0, err //nolint:wrapcheck // writeJSON wraps it
	}
	return len(doc), nil
}

// jsonValue adjusts the two values encoding/json would write unhelpfully: a nil
// slice becomes an empty list rather than null, and a []byte is the JSON
// document it holds rather than base64.
func jsonValue(v any) any {
	if doc, ok := v.([]byte); ok {
		if len(doc) == 0 {
			return nil
		}
		return json.RawMessage(doc)
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice || !rv.IsNil() || rv.Type().Elem().Kind() == reflect.Uint8 {
		return v
	}
	return reflect.MakeSlice(rv.Type(), 0, 0).Interface()
}

// decodeJSON decodes a single JSON document, keeping numbers exactly as written.
func decodeJSON(doc []byte) (any, error) {
	if len(doc) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("yaff: decoding JSON: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errTrailingJSON
	}
	return v, nil
}

var errTrailingJSON = errors.New("yaff: decoding JSON: unexpected data after the document")

// writePlain writes tab-separated lines.
func writePlain(w *bufio.Writer, headers []string, rows [][]string) {
	writeLine := func(cells []string) {
		for i, cell := range cells {
			if i > 0 {
				w.WriteByte('\t')
			}
			w.WriteString(visible(cell))
		}
		w.WriteByte('\n')
	}
	writeLine(headers)
	for _, row := range rows {
		writeLine(row)
	}
}

// writeMarkdown writes a GitHub-style Markdown table.
func writeMarkdown(w *bufio.Writer, headers []string, rows [][]string) {
	writeLine := func(cells []string) {
		w.WriteByte('|')
		for _, cell := range cells {
			w.WriteByte(' ')
			w.WriteString(escapeMarkdown(cell))
			w.WriteString(" |")
		}
		w.WriteByte('\n')
	}
	writeLine(headers)
	w.WriteByte('|')
	w.WriteString(strings.Repeat(" --- |", len(headers)))
	w.WriteByte('\n')
	for _, row := range rows {
		writeLine(row)
	}
}
