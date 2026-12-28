package yaff_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"strings"
	"testing"

	"github.com/nehemming/yaff"
)

type service struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

var services = []service{{"api", "running"}, {"db", "stopped"}}

var allFormats = []yaff.Format{
	yaff.FormatTable, yaff.FormatJSON, yaff.FormatCSV,
	yaff.FormatPlain, yaff.FormatCompact, yaff.FormatMarkdown, yaff.FormatHTML,
}

var errDiskFull = errors.New("disk full")

// failingWriter accepts limit bytes and then fails.
type failingWriter struct{ limit int }

func (w *failingWriter) Write(p []byte) (int, error) {
	if len(p) > w.limit {
		n := w.limit
		w.limit = 0
		return n, errDiskFull
	}
	w.limit -= len(p)
	return len(p), nil
}

// write formats v and fails the test on an error.
func write(t *testing.T, format yaff.Format, v any) string {
	t.Helper()
	var buf bytes.Buffer
	if err := yaff.Write(&buf, format, v); err != nil {
		t.Fatalf("Write(%v, %#v): %v", format, v, err)
	}
	return buf.String()
}

func TestWrite(t *testing.T) {
	t.Parallel()
	type row struct {
		A string `json:"a"`
		B string `json:"b"`
	}
	hostile := []row{{"x\ty\nz", "\x1b[31m|<b>"}}
	for _, tc := range []struct {
		name   string
		format yaff.Format
		v      any
		want   string
	}{
		{"json", yaff.FormatJSON, services[0], "{\n  \"name\": \"api\",\n  \"status\": \"running\"\n}\n"},
		{"json raw message", yaff.FormatJSON, json.RawMessage(`{"a":1}`), "{\n  \"a\": 1\n}\n"},
		{"json bytes are a document", yaff.FormatJSON, []byte(`{"a":1}`), "{\n  \"a\": 1\n}\n"},
		{"json nil slice", yaff.FormatJSON, []service(nil), "[]\n"},
		{"json nil", yaff.FormatJSON, nil, "null\n"},
		{"unknown is json", yaff.FormatUnknown, []int{1}, "[\n  1\n]\n"},
		{"undeclared is json", yaff.Format(99), 1, "1\n"},
		{"compact", yaff.FormatCompact, services, `[{"name":"api","status":"running"},{"name":"db","status":"stopped"}]` + "\n"},
		{"compact nil slice", yaff.FormatCompact, []service(nil), "[]\n"},
		{"compact nil raw message", yaff.FormatCompact, json.RawMessage(nil), "null\n"},
		{"compact empty bytes", yaff.FormatCompact, []byte{}, "null\n"},
		{"csv", yaff.FormatCSV, services, "name,status\napi,running\ndb,stopped\n"},
		{"csv quoting", yaff.FormatCSV, []row{{`a,"b"`, "c\nd"}}, "a,b\n\"a,\"\"b\"\"\",\"c\nd\"\n"},
		{"csv formulas", yaff.FormatCSV, map[string]string{"=k": "@SUM(A1)"}, "k\nSUM(A1)\n"},
		{"plain", yaff.FormatPlain, services, "name\tstatus\napi\trunning\ndb\tstopped\n"},
		{"plain hostile", yaff.FormatPlain, hostile, "a\tb\n" + `x\ty\nz` + "\t" + `\x1b[31m|<b>` + "\n"},
		{"markdown", yaff.FormatMarkdown, services, "| name | status |\n| --- | --- |\n| api | running |\n| db | stopped |\n"},
		{"markdown hostile", yaff.FormatMarkdown, hostile, "| a | b |\n| --- | --- |\n" + `| x\\ty\\nz | \\x1b\[31m\|\<b\> |` + "\n"},
		{
			"table hostile", yaff.FormatTable, hostile,
			"+---------+--------------+\n| a       | b            |\n+---------+--------------+\n" +
				`| x\ty\nz | \x1b[31m|<b> |` + "\n+---------+--------------+\n",
		},
		{"table wide text", yaff.FormatTable, []string{"日本", "e\u0301"}, "+-------+\n| value |\n+-------+\n| 日本  |\n| e\u0301     |\n+-------+\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := write(t, tc.format, tc.v); got != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}

func TestWrite_NothingToShow(t *testing.T) {
	t.Parallel()
	for _, format := range []yaff.Format{yaff.FormatTable, yaff.FormatCSV, yaff.FormatPlain, yaff.FormatMarkdown, yaff.FormatHTML} {
		for _, v := range []any{
			nil, []service{}, []service(nil), []*service{nil}, map[string]int{},
			struct{}{}, (*service)(nil), json.RawMessage(nil), json.RawMessage("null"), []byte{},
		} {
			if got := write(t, format, v); got != "" {
				t.Errorf("Write(%v, %#v) = %q, want nothing", format, v, got)
			}
		}
	}
}

func TestWrite_InvalidJSON(t *testing.T) {
	t.Parallel()
	for _, format := range allFormats {
		for _, doc := range []string{`{bad}`, `{"a":1`, `{"a":1} {"a":2}`, `{"a":1}]`} {
			for _, v := range []any{[]byte(doc), json.RawMessage(doc)} {
				var buf bytes.Buffer
				if err := yaff.Write(&buf, format, v); err == nil {
					t.Errorf("Write(%v, %T %s): no error", format, v, doc)
				}
				if buf.Len() != 0 {
					t.Errorf("Write(%v, %T %s) wrote %q", format, v, doc, &buf)
				}
			}
		}
	}
}

// A failure at any point of the output must be reported, never swallowed.
func TestWrite_ReportsWriteErrors(t *testing.T) {
	t.Parallel()
	big := []service{{strings.Repeat("n", 5000), "x"}, {"y", strings.Repeat("s", 9000)}}
	for _, format := range allFormats {
		for _, v := range []any{services, big} {
			size := len(write(t, format, v))
			for limit := 0; limit < size; limit += 1 + size/50 {
				if err := yaff.Write(&failingWriter{limit}, format, v); !errors.Is(err, errDiskFull) {
					t.Fatalf("Write(%v) failing after %d of %d bytes: err = %v", format, limit, size, err)
				}
			}
		}
	}
}

func TestWriter_MaxWidth(t *testing.T) {
	t.Parallel()
	data := []service{{"api", strings.Repeat("x", 200)}}
	for _, tc := range []struct{ maxWidth, want int }{
		{0, 80}, // not a terminal
		{40, 40},
		{1, 1 + 3*2 + len("name") + 3}, // both columns at their minimum
		{-1, 1 + 3*2 + len("name") + 200},
	} {
		var buf bytes.Buffer
		if err := (&yaff.Writer{MaxWidth: tc.maxWidth}).Write(&buf, yaff.FormatTable, data); err != nil {
			t.Fatal(err)
		}
		line, _, _ := strings.Cut(buf.String(), "\n")
		if len(line) != tc.want {
			t.Errorf("MaxWidth %d: line is %d wide, want %d", tc.maxWidth, len(line), tc.want)
		}
	}
}

func TestFormat_Text(t *testing.T) {
	t.Parallel()
	for format, name := range map[yaff.Format]string{
		yaff.FormatTable: "table", yaff.FormatJSON: "json", yaff.FormatCSV: "csv",
		yaff.FormatPlain: "plain", yaff.FormatCompact: "compact", yaff.FormatMarkdown: "markdown",
	} {
		if !format.IsValid() || format.String() != name {
			t.Errorf("%d: IsValid = %v, String = %q, want true, %q", format, format.IsValid(), format, name)
		}
		if got, err := format.TryString(); got != name || err != nil {
			t.Errorf("TryString(%s) = %q, %v", name, got, err)
		}
		if got, err := yaff.ParseFormat(name); got != format || err != nil {
			t.Errorf("ParseFormat(%q) = %v, %v", name, got, err)
		}
		doc, err := json.Marshal(format)
		if err != nil || string(doc) != `"`+name+`"` {
			t.Errorf("Marshal(%s) = %s, %v", name, doc, err)
		}
		var back yaff.Format
		if err := json.Unmarshal(doc, &back); err != nil || back != format {
			t.Errorf("Unmarshal(%s) = %v, %v", doc, back, err)
		}
	}
}

func TestFormat_Unknown(t *testing.T) {
	t.Parallel()
	for _, format := range []yaff.Format{yaff.FormatUnknown, -1, 99} {
		if format.IsValid() || format.String() != "" {
			t.Errorf("Format(%d): IsValid = %v, String = %q", int(format), format.IsValid(), format.String())
		}
		if _, err := format.TryString(); !errors.Is(err, yaff.ErrUnknownFormat) {
			t.Errorf("Format(%d).TryString: %v", int(format), err)
		}
	}
	for _, name := range []string{"", "yaml", "TABLE", " table", "table\n"} {
		if got, err := yaff.ParseFormat(name); got != yaff.FormatUnknown || !errors.Is(err, yaff.ErrUnknownFormat) {
			t.Errorf("ParseFormat(%q) = %v, %v", name, got, err)
		}
	}

	if text, err := yaff.FormatUnknown.MarshalText(); len(text) != 0 || err != nil {
		t.Errorf("FormatUnknown.MarshalText = %q, %v", text, err)
	}
	if _, err := yaff.Format(99).MarshalText(); !errors.Is(err, yaff.ErrUnknownFormat) {
		t.Errorf("Format(99).MarshalText: %v", err)
	}
	format := yaff.FormatCSV
	if err := format.UnmarshalText([]byte("yaml")); !errors.Is(err, yaff.ErrUnknownFormat) || format != yaff.FormatCSV {
		t.Errorf("UnmarshalText(yaml) = %v, format is now %v", err, format)
	}
	if err := format.UnmarshalText(nil); err != nil || format != yaff.FormatUnknown {
		t.Errorf("UnmarshalText(nil) = %v, format is now %v", err, format)
	}
}

func TestFormat_Flag(t *testing.T) {
	t.Parallel()
	var format yaff.Format
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.TextVar(&format, "output", yaff.FormatTable, "output format")
	if format != yaff.FormatTable {
		t.Errorf("default = %v", format)
	}
	if err := fs.Parse([]string{"-output", "csv"}); err != nil || format != yaff.FormatCSV {
		t.Errorf("Parse = %v, format %v", err, format)
	}
}
