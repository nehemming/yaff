package yaff

import (
	"bytes"
	"encoding"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"time"
)

// listSeparator goes between the elements of a list in one cell. A comma would
// force quotes in CSV, and a space is common inside elements.
const listSeparator = "; "

var errCycle = errors.New("value contains itself")

// cellText returns the text of a single cell. A nil value is empty.
func cellText(rv reflect.Value) (string, error) {
	if rv.Kind() == reflect.String && isPredeclared(rv.Type()) {
		return rv.String(), nil
	}
	var buf [64]byte
	text, err := appendCell(buf[:0], rv, nil)
	return string(text), err
}

// cellBuffer turns values into cells. It collects the text of many cells and
// makes one string of it, so that a cell does not cost an allocation of its own.
type cellBuffer struct {
	text    []byte
	pending []pendingCell
}

// pendingCell is a cell whose text is still in the buffer, ending at end. It
// starts where the one before it ends.
type pendingCell struct {
	cell *string
	end  int
}

// cellBufferSize is how much text a cellBuffer collects before making a string.
const cellBufferSize = 4 << 10

// set stores the text of rv in cell, at the latest when flush is called.
func (b *cellBuffer) set(cell *string, rv reflect.Value) error {
	if rv.Kind() == reflect.String && isPredeclared(rv.Type()) {
		*cell = rv.String()
		return nil
	}
	text, err := appendCell(b.text, rv, nil)
	if err != nil {
		return err
	}
	b.text = text
	b.pending = append(b.pending, pendingCell{cell: cell, end: len(text)})
	if len(text) >= cellBufferSize {
		b.flush()
	}
	return nil
}

// flush stores the text that is still in the buffer.
func (b *cellBuffer) flush() {
	text, start := string(b.text), 0
	for _, p := range b.pending {
		*p.cell = text[start:p.end]
		start = p.end
	}
	b.text, b.pending = b.text[:0], b.pending[:0]
}

// listID identifies a list while its elements are being written: a slice, or an
// array by the pointer that led to it. The type tells an array from its first
// element, which has the same address.
type listID struct {
	typ    reflect.Type
	data   uintptr
	length int
}

// appendCell appends the text of rv to dst. The active set holds the lists that
// rv is inside, to stop at one that contains itself.
func appendCell(dst []byte, rv reflect.Value, active map[listID]bool) ([]byte, error) {
	var pointer reflect.Value // the last one followed
	// Look for a text method at each pointer, since many types, such as big.Int
	// and url.URL, have theirs on the pointer.
	for range maxPointers {
		isRef := rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface
		if !rv.IsValid() || isRef && rv.IsNil() {
			return dst, nil
		}
		if text, ok, err := appendMethodText(dst, rv); ok {
			return text, err
		}
		if !isRef {
			// An array can only contain itself through a pointer.
			if rv.Kind() == reflect.Array && pointer.IsValid() {
				id := listID{typ: pointer.Type(), data: pointer.Pointer()}
				return appendTracked(dst, rv, id, active)
			}
			return appendKind(dst, rv, active)
		}
		if rv.Kind() == reflect.Pointer {
			pointer = rv
		}
		rv = rv.Elem()
	}
	return dst, errCycle
}

// appendMethodText appends the text rv gives for itself. It returns false if rv
// has no method for that.
func appendMethodText(dst []byte, rv reflect.Value) ([]byte, bool, error) {
	if isPredeclared(rv.Type()) {
		return dst, false, nil
	}
	if rv.CanAddr() && rv.Kind() != reflect.Pointer && rv.Kind() != reflect.Interface {
		rv = rv.Addr()
	}
	switch v := rv.Interface().(type) {
	case json.RawMessage:
		return append(dst, v...), true, nil
	case *json.RawMessage:
		return append(dst, *v...), true, nil
	case *time.Time:
		// The same text as MarshalText below, without its allocation. Do not extend
		// this to every encoding.TextAppender: a type that embeds time.Time and has
		// its own MarshalText still has the AppendText of time.Time.
		text, err := v.AppendText(dst)
		if err != nil {
			return dst, true, fmt.Errorf("AppendText: %w", err)
		}
		return text, true, nil
	case encoding.TextMarshaler:
		text, err := v.MarshalText()
		if err != nil {
			return dst, true, fmt.Errorf("MarshalText: %w", err)
		}
		return append(dst, text...), true, nil
	case error, fmt.Stringer:
		// fmt also handles a method that panics.
		return fmt.Append(dst, v), true, nil
	}
	return dst, false, nil
}

// appendKind appends the text of a value that has no text method of its own.
func appendKind(dst []byte, rv reflect.Value, active map[listID]bool) ([]byte, error) {
	switch rv.Kind() {
	case reflect.String:
		return append(dst, rv.String()...), nil
	case reflect.Bool:
		return strconv.AppendBool(dst, rv.Bool()), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.AppendInt(dst, rv.Int(), 10), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return strconv.AppendUint(dst, rv.Uint(), 10), nil
	case reflect.Float32, reflect.Float64:
		return appendFloat(dst, rv.Float(), rv.Type().Bits()), nil
	case reflect.Complex64, reflect.Complex128:
		return fmt.Append(dst, rv.Complex()), nil
	case reflect.Slice:
		return appendSlice(dst, rv, active)
	case reflect.Array:
		return appendList(dst, rv, active)
	case reflect.Map:
		if rv.IsNil() {
			return dst, nil
		}
		return appendJSON(dst, rv)
	default:
		return appendJSON(dst, rv)
	}
}

// appendFloat writes f as encoding/json does, with an exponent only for very
// large and very small numbers. Unlike JSON it accepts NaN and infinities.
func appendFloat(dst []byte, f float64, bits int) []byte {
	format := byte('f')
	if size := math.Abs(f); size != 0 && (size < 1e-6 || size >= 1e21) {
		format = 'g'
	}
	return strconv.AppendFloat(dst, f, format, -1, bits)
}

func appendSlice(dst []byte, rv reflect.Value, active map[listID]bool) ([]byte, error) {
	if rv.Type().Elem().Kind() == reflect.Uint8 {
		return base64.StdEncoding.AppendEncode(dst, rv.Bytes()), nil
	}
	if rv.Len() == 0 {
		return dst, nil
	}
	return appendTracked(dst, rv, listID{typ: rv.Type(), data: rv.Pointer(), length: rv.Len()}, active)
}

// appendTracked appends the elements of the list rv, unless it is already being
// written.
func appendTracked(dst []byte, rv reflect.Value, id listID, active map[listID]bool) ([]byte, error) {
	// Only a list whose elements can hold another list can contain itself.
	if isPredeclared(rv.Type().Elem()) {
		return appendList(dst, rv, active)
	}
	if active[id] {
		return dst, errCycle
	}
	if active == nil {
		active = make(map[listID]bool)
	}
	active[id] = true
	defer delete(active, id)
	return appendList(dst, rv, active)
}

func appendList(dst []byte, rv reflect.Value, active map[listID]bool) ([]byte, error) {
	var err error
	for i := range rv.Len() {
		if i > 0 {
			dst = append(dst, listSeparator...)
		}
		if dst, err = appendCell(dst, rv.Index(i), active); err != nil {
			return dst, err
		}
	}
	return dst, nil
}

// appendJSON appends rv as compact JSON, or as plain text if it encodes to a
// JSON string.
func appendJSON(dst []byte, rv reflect.Value) ([]byte, error) {
	if rv.CanAddr() {
		rv = rv.Addr() // so that a MarshalJSON method on the pointer is used
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(rv.Interface()); err != nil {
		return dst, fmt.Errorf("encoding as JSON: %w", err)
	}
	doc := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	var text string
	if doc[0] == '"' && json.Unmarshal(doc, &text) == nil {
		return append(dst, text...), nil
	}
	return append(dst, doc...), nil
}

// isPredeclared reports whether t is a type such as string or int, which has no
// methods. The interface types any and error are not included.
func isPredeclared(t reflect.Type) bool {
	return t.PkgPath() == "" && t.Name() != "" && t.Kind() != reflect.Interface
}
