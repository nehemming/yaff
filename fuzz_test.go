package yaff

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// FuzzWrite feeds arbitrary JSON documents to every format and checks the shape
// of the output.
func FuzzWrite(f *testing.F) {
	for _, seed := range []string{
		`[{"a":1,"b":"x\ny"},{"b":[1,[2,null]],"c":{"d":"\u001b[2J"}}]`,
		`{"=1+1":"@x","|":"a|b\\"}`, "[\"\u009b2J\\u202e\x9b\"]", `[1,"two",null,[3],{}]`, `"\u202e"`, `null`, `[[]]`, `{"":""}`, `{bad`,
		`{"a":1}{"a":2}`,
	} {
		f.Add([]byte(seed), 20)
	}
	f.Fuzz(func(t *testing.T, doc []byte, maxWidth int) {
		valid := len(doc) == 0 || json.Valid(doc)
		out := make(map[Format]string)
		for format := FormatTable; format.IsValid(); format++ {
			var buf bytes.Buffer
			err := (&Writer{MaxWidth: maxWidth}).Write(&buf, format, doc)
			if valid != (err == nil) && !errors.Is(err, ErrTooSparse) {
				t.Fatalf("%v: document valid = %v, err = %v", format, valid, err)
			}
			if err != nil {
				return
			}
			out[format] = buf.String()
		}
		for _, format := range []Format{FormatTable, FormatJSON, FormatCompact, FormatPlain, FormatMarkdown, FormatHTML} {
			for _, r := range out[format] {
				isBreak := r == '\n' || r == '\t' || r == '\r' && format == FormatHTML
				if !isBreak && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)) {
					t.Fatalf("%v output holds %q", format, r)
				}
			}
		}
		if !json.Valid([]byte(out[FormatJSON])) || !json.Valid([]byte(out[FormatCompact])) {
			t.Fatal("JSON output is not JSON")
		}
		if valid && len(doc) > 0 {
			want, err := decodeJSON(doc)
			if err != nil {
				t.Fatal(err)
			}
			got, err := decodeJSON([]byte(out[FormatJSON]))
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("JSON output holds %v, want %v (%v)", got, want, err)
			}
		}

		headers, rows, err := extractRows(doc)
		if err != nil {
			t.Fatal(err)
		}
		if len(headers) == 0 {
			if out[FormatTable] != "" {
				t.Fatalf("no columns, but the table is %q", out[FormatTable])
			}
			return
		}
		for format, extra := range map[Format]int{FormatTable: 4, FormatPlain: 1, FormatMarkdown: 2} {
			if got, want := strings.Count(out[format], "\n"), len(rows)+extra; got != want {
				t.Fatalf("%v has %d lines, want %d", format, got, want)
			}
		}
		// Data that added a tag would bring a "<" of its own.
		if got, want := strings.Count(out[FormatHTML], "<"), 10+2*len(rows)+2*len(headers)*(len(rows)+1)-2; got != want {
			t.Fatalf("HTML has %d tags, want %d", got, want)
		}
		lineWidth := -1
		for line := range strings.Lines(out[FormatTable]) {
			width := textWidth(strings.TrimSuffix(line, "\n"))
			if lineWidth >= 0 && width != lineWidth {
				t.Fatalf("table lines are %d and %d wide", lineWidth, width)
			}
			lineWidth = width
		}
		for line := range strings.Lines(out[FormatPlain]) {
			if got := strings.Count(line, "\t"); got != len(headers)-1 {
				t.Fatalf("plain line %q has %d tabs, want %d", line, got, len(headers)-1)
			}
		}
	})
}

// FuzzCSVText checks that no cell can start a formula, and that only the start
// of a cell is ever removed.
func FuzzCSVText(f *testing.F) {
	for _, seed := range []string{"=1", " \t=+cmd|x!A0", "-5", "＝A(", "\ufeff@", "+44 (0)20", ""} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got := csvText(s)
		if !strings.HasSuffix(s, got) {
			t.Fatalf("csvText(%q) = %q, which is not the end of the input", s, got)
		}
		if again := csvText(got); again != got {
			t.Fatalf("csvText(%q) = %q, and again gives %q", s, got, again)
		}
		start := strings.TrimLeftFunc(got, isBlank)
		if strings.HasPrefix(start, "=") || strings.HasPrefix(start, "@") {
			t.Fatalf("csvText(%q) = %q is still a formula", s, got)
		}
		if (strings.HasPrefix(start, "+") || strings.HasPrefix(start, "-")) && canHarmAsFormula(got) {
			t.Fatalf("csvText(%q) = %q is still a harmful formula", s, got)
		}
	})
}

// FuzzCSVRoundTrip checks that a CSV reader gets back every cell as written.
func FuzzCSVRoundTrip(f *testing.F) {
	f.Add("a,b", "c\"d", "e\nf")
	f.Fuzz(func(t *testing.T, a, b, c string) {
		var buf bytes.Buffer
		if err := Write(&buf, FormatCSV, []map[string]string{{"a": a, "b": b, "c": c}}); err != nil {
			t.Fatal(err)
		}
		records, err := csv.NewReader(&buf).ReadAll()
		if err != nil || len(records) != 2 {
			t.Fatalf("%d records, %v", len(records), err)
		}
		for i, cell := range []string{a, b, c} {
			// csv.Reader turns \r\n inside a quoted cell into \n.
			want := strings.ReplaceAll(csvText(cell), "\r\n", "\n")
			if records[1][i] != want {
				t.Fatalf("cell %d = %q, want %q", i, records[1][i], want)
			}
		}
	})
}

// FuzzTruncate checks that a shortened cell fits, and is still valid text.
func FuzzTruncate(f *testing.F) {
	f.Add("hello world", 5)
	f.Add("日本語 e\u0301", 4)
	f.Fuzz(func(t *testing.T, s string, limit int) {
		if limit < 1 {
			t.Skip()
		}
		s = visible(s)
		got, width := shorten(s, limit)
		if width > limit || width != textWidth(got) || !utf8.ValidString(got) {
			t.Fatalf("shorten(%q, %d) = %q, %d", s, limit, got, width)
		}
		if got != s && (textWidth(s) <= limit || !strings.HasPrefix(s, strings.TrimSuffix(got, "…"))) {
			t.Fatalf("shorten(%q, %d) = %q", s, limit, got)
		}
	})
}

// FuzzFitWidths compares fitWidths with the plain rule it implements: narrow the
// widest column by one until the table fits.
func FuzzFitWidths(f *testing.F) {
	f.Add([]byte{20, 5, 40}, uint8(30))
	f.Add([]byte{255, 255}, uint8(0))
	f.Fuzz(func(t *testing.T, sizes []byte, maxWidth uint8) {
		if len(sizes) == 0 || len(sizes) > 50 {
			t.Skip()
		}
		got := make([]int, len(sizes))
		for i, size := range sizes {
			got[i] = max(int(size), 1)
		}
		want := slices.Clone(got)
		for {
			line, widest := 1, -1
			for i, width := range want {
				line += width + 3
				floor := minColumn
				if i == 0 {
					floor = minFirstColumn
				}
				if width > floor && (widest < 0 || width > want[widest]) {
					widest = i
				}
			}
			if line <= int(maxWidth) || widest < 0 {
				break
			}
			want[widest]--
		}
		fitWidths(got, int(maxWidth))
		if !slices.Equal(got, want) {
			t.Fatalf("fitWidths(%v, %d) = %v, want %v", sizes, maxWidth, got, want)
		}
	})
}
