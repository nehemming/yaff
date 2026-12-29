package yaff

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxEscape is the longest quoted escape of one character, such as "\U000e0001".
const maxEscape = 12

// visible returns s with every character that could move the cursor, break a
// line, reorder text or send a terminal command shown as an escape.
func visible(s string) string {
	start := 0
	var sb strings.Builder
	for i := 0; i < len(s); {
		r, size := rune(s[i]), 1
		if r >= utf8.RuneSelf {
			r, size = utf8.DecodeRuneInString(s[i:])
		}
		if !isUnsafe(r, size) {
			i += size
			continue
		}
		if start == 0 {
			sb.Grow(len(s) + len(s)/2 + maxEscape)
		}
		sb.WriteString(s[start:i])
		var buf [maxEscape]byte
		quoted := strconv.AppendQuoteToASCII(buf[:0], s[i:i+size])
		sb.Write(quoted[1 : len(quoted)-1])
		i += size
		start = i
	}
	if start == 0 {
		return s
	}
	sb.WriteString(s[start:])
	return sb.String()
}

// isUnsafe reports whether a rune, size bytes long, must be escaped by visible.
func isUnsafe(r rune, size int) bool {
	switch {
	case r < utf8.RuneSelf:
		return r < ' ' || r == 0x7f
	case r == utf8.RuneError:
		return size == 1 // a byte that is not UTF-8, not a real U+FFFD
	default:
		return r <= 0x9f || // C1 controls
			r == '\u2028' || r == '\u2029' || // line and paragraph separators
			unicode.Is(unicode.Bidi_Control, r)
	}
}

// escapeJSON returns the JSON document doc with every unsafe character that
// encoding/json leaves as it is written as a \u escape. Those characters can only
// be inside a string, so the document still holds the same data.
func escapeJSON(doc []byte) []byte {
	var out []byte // nil until something needs an escape
	start := 0
	for i := 0; i < len(doc); {
		if doc[i] < 0x7f { // encoding/json has escaped the controls below a space
			i++
			continue
		}
		r, size := utf8.DecodeRune(doc[i:])
		if isUnsafe(r, size) {
			out = append(out, doc[start:i]...)
			out = fmt.Appendf(out, `\u%04x`, r) // none is above U+FFFF
			start = i + size
		}
		i += size
	}
	if start == 0 {
		return doc
	}
	return append(out, doc[start:]...)
}

// escapeMarkdown returns s as Markdown text that shows s without markup: no
// extra table cells, HTML, images or styling. A bare web address can still
// become a link.
func escapeMarkdown(s string) string {
	const markup = "\\`*[]<>|!&~#_"
	s = visible(s)
	if !strings.ContainsAny(s, markup) {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s) + len(s)/2 + 1)
	for i := range len(s) {
		c := s[i]
		// An underscore inside a word, as in user_id, is never markup.
		inWord := c == '_' && i > 0 && i < len(s)-1 && isASCIIAlnum(s[i-1]) && isASCIIAlnum(s[i+1])
		if strings.IndexByte(markup, c) >= 0 && !inWord {
			sb.WriteByte('\\')
		}
		sb.WriteByte(c)
	}
	return sb.String()
}

// textWidth returns how many terminal columns s takes.
func textWidth(s string) int {
	width := 0
	for _, r := range s {
		width += runeWidth(r)
	}
	return width
}

// wideRunes holds the blocks that terminals draw two columns wide. It covers
// East Asian text and emoji by block, not every entry in the Unicode tables.
var wideRunes = [...]struct{ lo, hi rune }{
	{0x1100, 0x115f},   // Hangul Jamo
	{0x2e80, 0x303e},   // CJK radicals and punctuation
	{0x3041, 0xa4cf},   // Kana, CJK ideographs, Yi
	{0xa960, 0xa97f},   // Hangul Jamo Extended-A
	{0xac00, 0xd7a3},   // Hangul syllables
	{0xf900, 0xfaff},   // CJK compatibility ideographs
	{0xfe30, 0xfe6f},   // CJK compatibility forms
	{0xff00, 0xff60},   // fullwidth forms
	{0xffe0, 0xffe6},   // fullwidth signs
	{0x1f300, 0x1f64f}, // pictographs and emoticons
	{0x1f680, 0x1f6ff}, // transport symbols
	{0x1f900, 0x1f9ff}, // supplemental pictographs
	{0x20000, 0x3fffd}, // CJK extensions
}

// runeWidth returns how many terminal columns r takes: 0, 1 or 2.
func runeWidth(r rune) int {
	if r < 0x300 {
		return 1
	}
	if unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf) {
		return 0 // combines with the character before it
	}
	for _, block := range wideRunes {
		if r < block.lo {
			return 1
		}
		if r <= block.hi {
			return 2
		}
	}
	return 1
}
