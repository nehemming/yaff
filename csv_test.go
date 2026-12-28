package yaff

import (
	"strings"
	"testing"
	"time"
)

func TestCSVText(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"":            "",
		"Acme - Main": "Acme - Main",
		"a=b":         "a=b",
		"_x":          "_x",

		"=SUM(A1)":          "SUM(A1)",
		"@cmd":              "cmd",
		"==@=HYPERLINK()":   "HYPERLINK()",
		"＝SUM(A1)":          "SUM(A1)",
		"＠cmd":              "cmd",
		" =SUM(A1)":         "SUM(A1)",
		"\ufeff=SUM(A1)":    "SUM(A1)",
		"\u00a0\u200b=1":    "1",
		"\x00=SUM(A1)":      "SUM(A1)",
		"\x1b@cmd":          "cmd",
		"\u0085=1":          "1",
		"\tx":               "x",
		"\rx":               "x",
		"\n=1":              "1",
		"=-5":               "-5",
		"  indented":        "  indented",
		" ":                 " ",
		"-2+3+cmd|' /C'!A0": "2+3+cmd|' /C'!A0",
		"+HYPERLINK(\"x\")": "HYPERLINK(\"x\")",
		"=+-+cmd|x!A0":      "cmd|x!A0",
		"＋SUM(A1)":          "SUM(A1)",
		"－SUM(A1)":          "SUM(A1)",

		"+1":                 "+1",
		"-2":                 "-2",
		"-1,234.50":          "-1,234.50",
		"-5%":                "-5%",
		"-1e-7":              "-1e-7",
		"+44 (0)20 7946 000": "+44 (0)20 7946 000",
		"-Fund":              "-Fund",
		"-":                  "-",
	} {
		if got := csvText(in); got != want {
			t.Errorf("csvText(%q) = %q, want %q", in, got, want)
		}
	}
}

// A long run of formula characters must not take quadratic time.
func TestCSVText_LongPrefix(t *testing.T) {
	t.Parallel()
	start := time.Now()
	if got := csvText(strings.Repeat(" +", 1<<20) + "a("); got != "a(" {
		t.Errorf("got %d bytes, want 2", len(got))
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %v", took)
	}
}
