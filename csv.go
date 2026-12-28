package yaff

import (
	"encoding/csv"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

// writeCSV writes RFC 4180 records. A write error stays in w for the caller.
func writeCSV(w io.Writer, headers []string, rows [][]string) {
	enc := csv.NewWriter(w)
	record := make([]string, len(headers))
	writeRecord := func(cells []string) {
		for i, cell := range cells {
			record[i] = csvText(cell)
		}
		_ = enc.Write(record) // csv.Writer and w both keep the first error
	}
	writeRecord(headers)
	for _, row := range rows {
		writeRecord(row)
	}
	enc.Flush()
}

// csvText returns s without the leading characters that make a spreadsheet run
// it as a formula. [FormatCSV] documents the rule.
func csvText(s string) string {
	// Most cells start with a plain letter or digit and need no work.
	if s == "" || isASCIIAlnum(s[0]) {
		return s
	}
	harmful := canHarmAsFormula(s)
	for {
		s = strings.TrimLeftFunc(s, unicode.IsControl)
		// A spreadsheet may ignore blanks before a formula, so look past them.
		// They are removed only together with a formula character.
		text := strings.TrimLeftFunc(s, isBlank)
		first, size := utf8.DecodeRuneInString(text)
		switch first {
		case '=', '@', '＝', '＠':
		case '+', '-', '＋', '－':
			if !harmful {
				return s
			}
		default:
			return s
		}
		s = text[size:]
	}
}

// canHarmAsFormula reports whether s could call a function, reach another
// workbook or start a program if it ran as a formula.
func canHarmAsFormula(s string) bool {
	return strings.ContainsAny(s, "(|!") && strings.ContainsFunc(s, unicode.IsLetter)
}

// isBlank reports whether r shows as empty space or nothing.
func isBlank(r rune) bool {
	return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
}

// isASCIIAlnum reports whether b is an ASCII letter or digit.
func isASCIIAlnum(b byte) bool {
	return '0' <= b && b <= '9' || 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z'
}
