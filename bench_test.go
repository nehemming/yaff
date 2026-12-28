package yaff_test

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/nehemming/yaff"
)

type order struct {
	ID       int64     `json:"id"`
	Customer string    `json:"customer"`
	Total    float64   `json:"total"`
	Paid     bool      `json:"paid"`
	Tags     []string  `json:"tags"`
	Created  time.Time `json:"created"`
}

func orders(n int) []order {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	rows := make([]order, n)
	for i := range rows {
		rows[i] = order{int64(i), fmt.Sprintf("customer %d", i), float64(i) * 1.25, i%2 == 0, []string{"new", "web"}, created}
	}
	return rows
}

func benchmarkWrite(b *testing.B, format yaff.Format, v any) {
	b.Helper()
	b.ReportAllocs()
	for b.Loop() {
		if err := yaff.Write(io.Discard, format, v); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkWrite_Structs writes rows of structs in every format.
func BenchmarkWrite_Structs(b *testing.B) {
	for _, n := range []int{1, 100, 10_000} {
		rows := orders(n)
		for _, format := range allFormats {
			b.Run(fmt.Sprintf("%v/rows=%d", format, n), func(b *testing.B) { benchmarkWrite(b, format, rows) })
		}
	}
}

// BenchmarkWrite_RawJSON decodes a JSON document and writes its rows.
func BenchmarkWrite_RawJSON(b *testing.B) {
	doc, err := json.Marshal(orders(1000))
	if err != nil {
		b.Fatal(err)
	}
	for _, format := range allFormats {
		b.Run(format.String(), func(b *testing.B) { benchmarkWrite(b, format, json.RawMessage(doc)) })
	}
}

// BenchmarkWrite_Text writes cells that need escaping, or are far too wide.
func BenchmarkWrite_Text(b *testing.B) {
	for name, cell := range map[string]string{
		"ascii":   strings.Repeat("plain text ", 10),
		"unicode": strings.Repeat("日本語 text ", 10),
		"escapes": strings.Repeat("a\tb\x1b[0m|", 10),
		"huge":    strings.Repeat("x", 1<<16),
	} {
		rows := make([]string, 100)
		for i := range rows {
			rows[i] = cell
		}
		for _, format := range []yaff.Format{yaff.FormatTable, yaff.FormatCSV, yaff.FormatPlain, yaff.FormatMarkdown} {
			b.Run(name+"/"+format.String(), func(b *testing.B) { benchmarkWrite(b, format, rows) })
		}
	}
}

// BenchmarkWrite_WideTable fits many wide columns to the terminal width.
func BenchmarkWrite_WideTable(b *testing.B) {
	row := make(map[string]string)
	for i := range 100 {
		row[fmt.Sprintf("column%d", i)] = strings.Repeat("x", 100*i)
	}
	benchmarkWrite(b, yaff.FormatTable, []map[string]string{row, row})
}
