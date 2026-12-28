package yaff

import (
	"encoding"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
)

// ErrTooSparse is returned for rows with so few columns in common that the
// output would be far larger than the data. It protects a program that formats
// JSON it did not write: without it, a small document of rows that each use a
// different key would fill the memory.
var ErrTooSparse = errors.New("yaff: rows have too few columns in common")

const (
	// valueColumn is the column that holds values with no columns of their own.
	valueColumn = "value"
	// maxSparseCells is the size up to which a grid may be as sparse as it likes.
	maxSparseCells = 1 << 20
	// maxSparseRatio is how many cells a larger grid may have per value.
	maxSparseRatio = 64
	// maxPointers is how many pointers are followed to reach a value. Only a
	// pointer that leads back to itself has more.
	maxPointers = 1000
)

var (
	bytesType         = reflect.TypeFor[[]byte]()
	rawMessageType    = reflect.TypeFor[json.RawMessage]()
	jsonMarshalerType = reflect.TypeFor[json.Marshaler]()
	textMarshalerType = reflect.TypeFor[encoding.TextMarshaler]()
)

// extractRows returns the column names of v and one row of cells per element,
// each as long as the header. It returns no headers when there is nothing to
// show.
func extractRows(v any) (headers []string, rows [][]string, err error) {
	rv := deref(reflect.ValueOf(v))
	if rv.IsValid() && (rv.Type() == bytesType || rv.Type() == rawMessageType) {
		decoded, err := decodeJSON(rv.Bytes())
		if err != nil {
			return nil, nil, err
		}
		rv = deref(reflect.ValueOf(decoded))
	}
	if !rv.IsValid() {
		return nil, nil, nil
	}

	if isList(rv) {
		elems := make([]reflect.Value, rv.Len())
		for i := range elems {
			elems[i] = deref(rv.Index(i))
		}
		return buildRows(elems)
	}
	return buildRows([]reflect.Value{rv})
}

// isList reports whether rv gives a row per element rather than a single row.
func isList(rv reflect.Value) bool {
	return (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array) && !implements(rv.Type(), textMarshalerType)
}

// buildRows makes a row from each element. An invalid element is a nil one,
// which gives an empty row.
func buildRows(elems []reflect.Value) ([]string, [][]string, error) {
	headers, values, err := collectColumns(elems)
	if err != nil || len(headers) == 0 {
		return nil, nil, err
	}
	size := int64(len(elems)) * int64(len(headers))
	if size > maxSparseCells && size/maxSparseRatio > int64(values) {
		return nil, nil, fmt.Errorf("%w: %d values in %d rows and %d columns", ErrTooSparse, values, len(elems), len(headers))
	}

	index := make(map[string]int, len(headers))
	for i, name := range headers {
		index[name] = i
	}
	grid := make([]string, size)
	rows := make([][]string, len(elems))
	var buf cellBuffer
	for i, elem := range elems {
		rows[i], grid = grid[:len(headers):len(headers)], grid[len(headers):]
		if err := fillRow(rows[i], index, elem, &buf); err != nil {
			return nil, nil, fmt.Errorf("yaff: row %d: %w", i+1, err)
		}
	}
	buf.flush()
	return headers, rows, nil
}

// collectColumns returns every column any element has, and how many values the
// elements hold in total. Struct columns come first in field order, then map
// keys in sorted order.
func collectColumns(elems []reflect.Value) (headers []string, values int, err error) {
	seen := make(map[string]bool)
	add := func(names []string, name string) []string {
		if seen[name] {
			return names
		}
		seen[name] = true
		return append(names, name)
	}

	var keys []string
	var lastType reflect.Type // consecutive elements usually share a type
	width := 0
	for _, elem := range elems {
		switch kindOf(elem) {
		case rowNone:
		case rowMap:
			for iter := newMapIter(elem); iter.next(); {
				name, err := cellText(iter.key)
				if err != nil {
					return nil, 0, fmt.Errorf("yaff: map key: %w", err)
				}
				keys = add(keys, name)
			}
			values += elem.Len()
		case rowStruct:
			if elem.Type() != lastType {
				lastType = elem.Type()
				cols := structColumns(lastType)
				width = len(cols)
				for _, col := range cols {
					headers = add(headers, col.name)
				}
			}
			values += width
		case rowScalar:
			headers = add(headers, valueColumn)
			values++
		}
	}
	slices.Sort(keys)
	return append(headers, keys...), values, nil
}

// fillRow writes the cells of elem to row, using index to find each column. The
// row is complete once buf is flushed.
func fillRow(row []string, index map[string]int, elem reflect.Value, buf *cellBuffer) error {
	set := func(name string, v reflect.Value) error {
		if err := buf.set(&row[index[name]], v); err != nil {
			return fmt.Errorf("column %q: %w", name, err)
		}
		return nil
	}

	switch kindOf(elem) {
	case rowNone:
	case rowMap:
		for iter := newMapIter(elem); iter.next(); {
			name, err := cellText(iter.key)
			if err != nil {
				return fmt.Errorf("map key: %w", err)
			}
			if err := set(name, iter.value); err != nil {
				return err
			}
		}
	case rowStruct:
		for _, col := range structColumns(elem.Type()) {
			if err := set(col.name, fieldAt(elem, col.index)); err != nil {
				return err
			}
		}
	case rowScalar:
		return set(valueColumn, elem)
	}
	return nil
}

// mapIter goes through a map. Where it can, it copies each key and value into
// the same variable, because reflect otherwise allocates a new one every time.
type mapIter struct {
	iter                 *reflect.MapIter
	key, value           reflect.Value
	reuseKey, reuseValue bool
}

func newMapIter(m reflect.Value) *mapIter {
	it := &mapIter{iter: m.MapRange()}
	// A variable is addressable and a map entry is not, which would bring in the
	// methods of a pointer type. These types have none.
	canReuse := func(t reflect.Type) bool { return isPredeclared(t) || t.Kind() == reflect.Interface }
	if t := m.Type().Key(); canReuse(t) {
		it.key, it.reuseKey = reflect.New(t).Elem(), true
	}
	if t := m.Type().Elem(); canReuse(t) {
		it.value, it.reuseValue = reflect.New(t).Elem(), true
	}
	return it
}

// next moves to the next entry, and returns false after the last.
func (it *mapIter) next() bool {
	if !it.iter.Next() {
		return false
	}
	if it.reuseKey {
		it.key.SetIterKey(it.iter)
	} else {
		it.key = it.iter.Key()
	}
	if it.reuseValue {
		it.value.SetIterValue(it.iter)
	} else {
		it.value = it.iter.Value()
	}
	return true
}

// rowKind says how an element supplies its cells.
type rowKind int

const (
	rowNone   rowKind = iota // nothing to show
	rowScalar                // a single value
	rowMap                   // a column per key
	rowStruct                // a column per field
)

func kindOf(elem reflect.Value) rowKind {
	switch elem.Kind() {
	case reflect.Invalid:
		return rowNone
	case reflect.Map:
		return rowMap
	case reflect.Struct:
		t := elem.Type()
		// A type such as time.Time has no exported fields, but it has a text form.
		if len(structColumns(t)) == 0 {
			if implements(t, textMarshalerType) || implements(t, jsonMarshalerType) {
				return rowScalar
			}
			return rowNone
		}
		return rowStruct
	default:
		return rowScalar
	}
}

// column is a struct field that gives a column.
type column struct {
	name   string
	index  []int // the path to the field, as for reflect.Value.FieldByIndex
	tagged bool  // the name comes from a json tag
}

// columnCache maps a struct's reflect.Type to its []column.
var columnCache sync.Map

// structColumns returns the columns of struct type t in field order.
func structColumns(t reflect.Type) []column {
	if cached, ok := columnCache.Load(t); ok {
		return cached.([]column) //nolint:errcheck,forcetypeassert // only []column is stored
	}
	cols := resolveNames(collectFields(nil, t, nil, []reflect.Type{t}))
	columnCache.Store(t, cols)
	return cols
}

// collectFields appends the fields of t to cols, flattening embedded structs.
// Names can repeat. The path holds the types being flattened, so that a struct
// which embeds a pointer to itself ends the recursion.
func collectFields(cols []column, t reflect.Type, index []int, path []reflect.Type) []column {
	for i := range t.NumField() {
		f := t.Field(i)
		fieldIndex := append(slices.Clone(index), i)
		// This comes before the exported check because an embedded struct of an
		// unexported type can still have exported fields.
		if embedded, ok := flattened(f); ok {
			if !slices.Contains(path, embedded) {
				cols = collectFields(cols, embedded, fieldIndex, append(slices.Clone(path), embedded))
			}
			continue
		}
		tag := f.Tag.Get("json")
		if !f.IsExported() || tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		tagged := name != ""
		if !tagged {
			name = f.Name
		}
		cols = append(cols, column{name: name, index: fieldIndex, tagged: tagged})
	}
	return cols
}

// flattened reports whether the fields of f become columns of the struct that
// embeds it, and returns the struct type to flatten. As in encoding/json, a tag
// name keeps f as a single column. So does a MarshalJSON method, because the
// type's fields are then not its content: time.Time is an example.
func flattened(f reflect.StructField) (reflect.Type, bool) {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	if !f.Anonymous || name != "" {
		return nil, false
	}
	t := f.Type
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t, t.Kind() == reflect.Struct && !implements(t, jsonMarshalerType)
}

// resolveNames keeps one column per name, as encoding/json does: the least
// nested wins, then the one named by a tag. If that leaves several, the name is
// ambiguous and none is kept.
func resolveNames(cols []column) []column {
	byName := make(map[string][]column, len(cols))
	for _, c := range cols {
		byName[c.name] = append(byName[c.name], c)
	}
	resolved := make([]column, 0, len(byName))
	for _, c := range cols {
		same, ok := byName[c.name]
		if !ok {
			continue // this name is already settled
		}
		delete(byName, c.name)
		if winner, ok := dominant(same); ok {
			resolved = append(resolved, winner)
		}
	}
	return resolved
}

// dominant returns the column that wins among those with the same name.
func dominant(cols []column) (column, bool) {
	rank := func(c column) int {
		r := 2 * len(c.index)
		if !c.tagged {
			r++
		}
		return r
	}
	best, unique := cols[0], true
	for _, c := range cols[1:] {
		switch {
		case rank(c) < rank(best):
			best, unique = c, true
		case rank(c) == rank(best):
			unique = false
		}
	}
	return best, unique
}

// fieldAt returns the field of rv at index, or an invalid value when it is
// inside a nil embedded pointer.
func fieldAt(rv reflect.Value, index []int) reflect.Value {
	for _, i := range index {
		rv = deref(rv)
		if !rv.IsValid() {
			return rv
		}
		rv = rv.Field(i)
	}
	return rv
}

// deref follows pointers and interfaces to a value. It returns an invalid value
// for nil, and for a pointer that only leads back to itself.
func deref(rv reflect.Value) reflect.Value {
	for range maxPointers {
		if rv.Kind() != reflect.Pointer && rv.Kind() != reflect.Interface {
			return rv
		}
		rv = rv.Elem()
	}
	return reflect.Value{}
}

// implements reports whether t or *t implements the interface type iface.
func implements(t, iface reflect.Type) bool {
	return t.Implements(iface) || reflect.PointerTo(t).Implements(iface)
}
