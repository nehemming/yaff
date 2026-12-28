package yaff

import "testing"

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
