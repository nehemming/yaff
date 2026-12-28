package yaff

import (
	"bufio"
	"io"
	"os"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	// defaultWidth is the table width when the output is not a terminal.
	defaultWidth = 80
	// minColumn is the narrowest a column is made to fit the table width.
	minColumn = 3
	// minFirstColumn is the same limit for the first column, which usually names
	// the row. Cutting it further would make rows impossible to tell apart.
	minFirstColumn = 12
	// ellipsis ends a shortened cell. It is one column wide.
	ellipsis = "…"
)

// writeTable writes a bordered table, shortening cells to fit maxWidth. No
// limit applies when maxWidth is negative. It changes headers and rows.
func writeTable(w *bufio.Writer, headers []string, rows [][]string, maxWidth int) {
	widths := make([]int, len(headers))
	prepare := func(cells []string) {
		for i, cell := range cells {
			cells[i] = visible(cell)
			widths[i] = max(widths[i], textWidth(cells[i]), 1)
		}
	}
	prepare(headers)
	for _, row := range rows {
		prepare(row)
	}
	if maxWidth >= 0 {
		fitWidths(widths, maxWidth)
	}

	border := borderLine(widths)
	w.WriteString(border)
	writeTableRow(w, headers, widths)
	w.WriteString(border)
	for _, row := range rows {
		writeTableRow(w, row, widths)
	}
	w.WriteString(border)
}

// fitWidths narrows widths until the table line is at most maxWidth or every
// column is at its minimum. The widest columns are narrowed first, to a common
// width.
func fitWidths(widths []int, maxWidth int) {
	// A line is "|" and then " cell |" for each column.
	available := maxWidth - (1 + 3*len(widths))
	// limited returns the width of column i when no column may exceed limit.
	limited := func(i, limit int) int {
		floor := minColumn
		if i == 0 {
			floor = minFirstColumn
		}
		return min(widths[i], max(floor, limit))
	}
	total := func(limit int) int {
		sum := 0
		for i := range widths {
			sum += limited(i, limit)
		}
		return sum
	}

	widest := slices.Max(widths)
	if total(widest) <= available {
		return
	}
	// Find the largest limit that fits: lo always fits, or is the minimum.
	lo, hi := minColumn, widest
	for hi-lo > 1 {
		if mid := lo + (hi-lo)/2; total(mid) <= available {
			lo = mid
		} else {
			hi = mid
		}
	}
	// Less than one column's worth of space per column is left. Give it to the
	// last columns that can use it.
	spare := available - total(lo)
	for i := len(widths) - 1; i >= 0; i-- {
		narrow, wide := limited(i, lo), limited(i, lo+1)
		if wide > narrow && spare > 0 {
			narrow = wide
			spare--
		}
		widths[i] = narrow
	}
}

// borderLine returns a "+----+----+" line for the given column widths.
func borderLine(widths []int) string {
	var sb strings.Builder
	sb.WriteByte('+')
	for _, width := range widths {
		sb.WriteString(strings.Repeat("-", width+2))
		sb.WriteByte('+')
	}
	sb.WriteByte('\n')
	return sb.String()
}

// writeTableRow writes a "| cell | cell |" line.
func writeTableRow(w *bufio.Writer, cells []string, widths []int) {
	w.WriteByte('|')
	for i, cell := range cells {
		text, width, cut := truncate(cell, widths[i])
		w.WriteByte(' ')
		w.WriteString(text)
		if cut {
			w.WriteString(ellipsis)
			width++
		}
		for range widths[i] - width {
			w.WriteByte(' ')
		}
		w.WriteString(" |")
	}
	w.WriteByte('\n')
}

// truncate returns the part of s to show in at most limit terminal columns, and
// its width. If it reports a cut, there is room for the ellipsis that must follow.
// The limit is at least 1.
func truncate(s string, limit int) (text string, width int, cut bool) {
	end, endWidth := 0, 0 // where to cut so that the ellipsis still fits
	for i, r := range s {
		w := runeWidth(r)
		if width+w > limit {
			return s[:end], endWidth, true
		}
		width += w
		if width < limit {
			end, endWidth = i+utf8.RuneLen(r), width
		}
	}
	return s, width, false
}

// outputWidth returns the width of the terminal behind w, or defaultWidth when
// w is not a terminal.
func outputWidth(w io.Writer) int {
	if f, ok := w.(*os.File); ok {
		if width := terminalWidth(f); width > 0 {
			return width
		}
	}
	return defaultWidth
}
