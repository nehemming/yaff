package yaff

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestFitWidths(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		widths   []int
		maxWidth int
		want     []int
	}{
		{"already fits", []int{5, 5}, 17, []int{5, 5}},
		{"widest first", []int{2, 20}, 22, []int{2, 13}},
		{"equal share", []int{20, 20, 20}, 55, []int{15, 15, 15}},
		{"spare goes to the last columns", []int{20, 20, 20}, 57, []int{15, 16, 16}},
		{"first column keeps 12", []int{30, 30}, 25, []int{12, 6}},
		{"short first column is untouched", []int{8, 14, 14}, 10, []int{8, 3, 3}},
		{"no room at all", []int{30, 30}, 0, []int{12, 3}},
		{"narrow columns are never widened", []int{1, 2, 40}, 20, []int{1, 2, 7}},
	} {
		got := slices.Clone(tc.widths)
		fitWidths(got, tc.maxWidth)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: fitWidths(%v, %d) = %v, want %v", tc.name, tc.widths, tc.maxWidth, got, tc.want)
		}
	}
}

func TestTruncate(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in    string
		limit int
		want  string
		width int
	}{
		{"hello", 10, "hello", 5},
		{"hello", 5, "hello", 5},
		{"hello world", 7, "hello …", 7},
		{"hello", 1, "…", 1},
		{"日本語", 6, "日本語", 6},
		{"日本語", 5, "日本…", 5},
		{"日本語", 4, "日…", 3},
		{"e\u0301e\u0301e\u0301", 2, "e\u0301…", 2},
		{"", 3, "", 0},
	} {
		if got, width := shorten(tc.in, tc.limit); got != tc.want || width != tc.width {
			t.Errorf("shorten(%q, %d) = %q, %d, want %q, %d", tc.in, tc.limit, got, width, tc.want, tc.width)
		}
	}
}

// shorten returns the text and width that writeTableRow shows for a cell.
func shorten(s string, limit int) (string, int) {
	text, width, cut := truncate(s, limit)
	if cut {
		return text + ellipsis, width + 1
	}
	return text, width
}

func TestWrite_DoesNotChangeItsInput(t *testing.T) {
	t.Parallel()
	in := []map[string]string{{"a\n": "b\n"}, {"a\n": "\tc"}}
	want := []map[string]string{{"a\n": "b\n"}, {"a\n": "\tc"}}
	for f := FormatTable; f.IsValid(); f++ {
		if err := Write(io.Discard, f, in); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(in, want) {
			t.Fatalf("%v: the input is now %q", f, in)
		}
	}
}

// TestWrite_AllocsPerRow keeps the cost of a row from creeping up: its cells
// share their memory, so a row costs far less than one allocation per cell.
func TestWrite_AllocsPerRow(t *testing.T) {
	type row struct {
		ID    int
		Name  string
		Ratio float64
		Tags  []string
		When  time.Time
	}
	const count = 1000
	rows := make([]row, count)
	for i := range rows {
		rows[i] = row{i, "name", float64(i) / 8, []string{"a", "b"}, time.Unix(int64(i), 0).UTC()}
	}
	for _, f := range []Format{FormatTable, FormatCSV, FormatPlain, FormatMarkdown, FormatHTML} {
		allocs := testing.AllocsPerRun(5, func() {
			if err := Write(io.Discard, f, rows); err != nil {
				t.Fatal(err)
			}
		})
		if perRow := allocs / count; perRow > 1.5 {
			t.Errorf("%v: %.2f allocations per row", f, perRow)
		}
	}
}

func TestOutputWidth_NotATerminal(t *testing.T) {
	t.Parallel()
	file, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	if got := outputWidth(file); got != defaultWidth {
		t.Errorf("regular file: %d, want %d", got, defaultWidth)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if got := outputWidth(file); got != defaultWidth {
		t.Errorf("closed file: %d, want %d", got, defaultWidth)
	}
	if got := outputWidth((*os.File)(nil)); got != defaultWidth {
		t.Errorf("nil file: %d, want %d", got, defaultWidth)
	}
	if got := outputWidth(&bytes.Buffer{}); got != defaultWidth {
		t.Errorf("buffer: %d, want %d", got, defaultWidth)
	}
}
