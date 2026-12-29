package yaff

import (
	"bytes"
	"encoding/json"
	"maps"
	"strings"
	"testing"
)

func TestVisible(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"":                       "",
		"plain ~":                "plain ~",
		"日本 é 👩‍💻":               "日本 é 👩‍💻",
		"\ufffd":                 "\ufffd",
		"a\nb\tc\r":              `a\nb\tc\r`,
		"\x1b]0;title\x07":       `\x1b]0;title\a`,
		"\x7f\x00":               `\x7f\x00`,
		"\u009b31m":              `\u009b31m`,
		"a\u2028b\u2029":         `a\u2028b\u2029`,
		"\u202egnp.exe\u2066":    `\u202egnp.exe\u2066`,
		"bad\xffbyte":            `bad\xffbyte`,
		`C:\new`:                 `C:\new`,
		"\nfirst and last é\x1b": `\nfirst and last é\x1b`,
	} {
		if got := visible(in); got != want {
			t.Errorf("visible(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEscapeMarkdown(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"plain text, 1.5":       "plain text, 1.5",
		"user_id":               "user_id",
		"_id":                   `\_id`,
		"id_":                   `id\_`,
		"a__b":                  `a\_\_b`,
		"a|b":                   `a\|b`,
		`a\|b`:                  `a\\\|b`,
		"<script>":              `\<script\>`,
		"![x](http://e.com)":    `\!\[x\](http://e.com)`,
		"`c` *b* ~~s~~ &amp; #": "\\`c\\` \\*b\\* \\~\\~s\\~\\~ \\&amp; \\#",
		"a\nb":                  `a\\nb`,
	} {
		if got := escapeMarkdown(in); got != want {
			t.Errorf("escapeMarkdown(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTextWidth(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]int{
		"":            0,
		"abc":         3,
		"é":           1,
		"e\u0301":     1,
		"日本語":         6,
		"한글":          4,
		"ＡＢ":          4,
		"…":           1,
		"→":           1,
		"🚀":           2,
		"\u200b":      0,
		"\U000200002": 3,
		"\U000f0000":  1,
	} {
		if got := textWidth(in); got != want {
			t.Errorf("textWidth(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestEscapeJSON(t *testing.T) {
	for in, want := range map[string]string{
		`{"a":"plain é 日本"}`:      `{"a":"plain é 日本"}`,
		"[\"\u009b2J\"]":          `["\u009b2J"]`,
		"[\"\x7f\u202ex\u2066\"]": `["\u007f\u202ex\u2066"]`,
		"[\"a\x9bb\"]":            `["a\ufffdb"]`, // not UTF-8
		"[\"\ufffd\"]":            "[\"\ufffd\"]", // a real U+FFFD is kept
	} {
		if got := string(escapeJSON([]byte(in))); got != want {
			t.Errorf("escapeJSON(%q) = %q, want %q", in, got, want)
		}
	}
}

// The escapes stand for the same text, so a reader gets back what was written.
func TestWrite_JSONIsSafeAndUnchanged(t *testing.T) {
	want := map[string]string{"\u009b2J": "\u202e\x7f\x1b[2J é"}
	for _, format := range []Format{FormatJSON, FormatCompact} {
		var buf bytes.Buffer
		if err := Write(&buf, format, want); err != nil {
			t.Fatal(err)
		}
		if strings.ContainsAny(buf.String(), "\u009b\u202e\x7f\x1b") {
			t.Errorf("%v output holds a control character: %q", format, buf.String())
		}
		var got map[string]string
		if err := json.Unmarshal(buf.Bytes(), &got); err != nil || !maps.Equal(got, want) {
			t.Errorf("%v reads back as %q, %v; want %q", format, got, err, want)
		}
	}
}

// jsonWriter relies on json.Encoder writing a document of any size in one call.
func TestWrite_JSONIsOneWrite(t *testing.T) {
	doc := []string{strings.Repeat("é\u009b", 1<<20), strings.Repeat("日", 1<<20)}
	for _, format := range []Format{FormatJSON, FormatCompact} {
		var w countingWriter
		if err := Write(&w, format, doc); err != nil || w != 1 {
			t.Errorf("%v: %d writes, %v; want 1", format, w, err)
		}
	}
}

// countingWriter counts the calls to Write.
type countingWriter int

func (c *countingWriter) Write(p []byte) (int, error) {
	*c++
	return len(p), nil
}
