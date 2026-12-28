package yaff

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

type (
	Inner struct {
		A string
		B string
	}
	Common struct{ X string }
	Left   struct{ Common }
	Right  struct{ Common }
	hidden struct{ X string }
	Node   struct {
		*Node
		Value string
	}
	Tagged struct {
		Y string `json:"X"`
	}
	redacted struct{ secret string }
)

func (redacted) MarshalJSON() ([]byte, error) { return []byte(`"[redacted]"`), nil }

func TestExtractRows(t *testing.T) {
	t.Parallel()
	when := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	type self *self
	var loop self
	loop = &loop

	for _, tc := range []struct {
		name    string
		v       any
		headers []string
		rows    [][]string
	}{
		{"struct", Inner{"1", "2"}, []string{"A", "B"}, [][]string{{"1", "2"}}},
		{"pointer to pointer", ptr(&Inner{"1", "2"}), []string{"A", "B"}, [][]string{{"1", "2"}}},
		{"slice", []Inner{{"1", "2"}, {"3", "4"}}, []string{"A", "B"}, [][]string{{"1", "2"}, {"3", "4"}}},
		{"array", [1]Inner{{"1", "2"}}, []string{"A", "B"}, [][]string{{"1", "2"}}},
		{"nil elements", []*Inner{nil, {"1", "2"}, nil}, []string{"A", "B"}, [][]string{{"", ""}, {"1", "2"}, {"", ""}}},
		{"map", map[string]int{"b": 2, "a": 1}, []string{"a", "b"}, [][]string{{"1", "2"}}},
		{"int keys", map[int]string{2: "b", 1: "a"}, []string{"1", "2"}, [][]string{{"a", "b"}}},
		{"stringer keys", map[time.Weekday]int{time.Monday: 1}, []string{"Monday"}, [][]string{{"1"}}},
		{"struct values", map[string]Inner{"k": {"1", "2"}}, []string{"k"}, [][]string{{`{"A":"1","B":"2"}`}}},
		{"any keys", map[any]int{"k": 1, 2: 2}, []string{"2", "k"}, [][]string{{"2", "1"}}},
		{"maps with different keys", []map[string]int{{"b": 1}, {"a": 2}}, []string{"a", "b"}, [][]string{{"", "1"}, {"2", ""}}},
		{
			"mixed kinds", []any{Inner{"1", "2"}, 7, map[string]any{"k": true, "A": "m"}, Common{"x"}},
			[]string{"A", "B", "value", "X", "k"},
			[][]string{{"1", "2", "", "", ""}, {"", "", "7", "", ""}, {"m", "", "", "", "true"}, {"", "", "", "x", ""}},
		},
		{"scalar", 42, []string{"value"}, [][]string{{"42"}}},
		{"scalars", []int{1, 2}, []string{"value"}, [][]string{{"1"}, {"2"}}},
		{"time", when, []string{"value"}, [][]string{{"2026-01-02T03:04:05Z"}}},
		{"times", []time.Time{when}, []string{"value"}, [][]string{{"2026-01-02T03:04:05Z"}}},
		{"json marshaler without fields", redacted{"s"}, []string{"value"}, [][]string{{"[redacted]"}}},
		{"raw message", json.RawMessage(`[{"k":"v"},{"j":null}]`), []string{"j", "k"}, [][]string{{"", "v"}, {"", ""}}},
		{"bytes", []byte(`{"z":"99"}`), []string{"z"}, [][]string{{"99"}}},
		{"pointer to raw message", ptr(json.RawMessage(`7`)), []string{"value"}, [][]string{{"7"}}},
		{"exact numbers", json.RawMessage(`{"n":9007199254740993,"m":1234567}`), []string{"m", "n"}, [][]string{{"1234567", "9007199254740993"}}},
		{"nil", nil, nil, nil},
		{"empty slice", []Inner{}, nil, nil},
		{"empty maps", []map[string]int{{}, nil}, nil, nil},
		{"no columns", []struct{ x int }{{1}}, nil, nil},
		{"pointer to itself", loop, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			headers, rows, err := extractRows(tc.v)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(headers, tc.headers) || !reflect.DeepEqual(rows, tc.rows) {
				t.Errorf("got  %q %q\nwant %q %q", headers, rows, tc.headers, tc.rows)
			}
		})
	}
}

type badKey struct{ N int }

func (k badKey) MarshalText() ([]byte, error) { return nil, fmt.Errorf("key %d: %w", k.N, errBad) }

// changingKey has a text form the first time only.
type changingKey struct{ calls *int }

func (k changingKey) MarshalText() ([]byte, error) {
	*k.calls++
	if *k.calls > 1 {
		return nil, errBad
	}
	return []byte("k"), nil
}

var errBad = errors.New("bad value")

func TestExtractRows_Errors(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		v    any
		want string
	}{
		"struct field": {[]any{1, struct{ C chan int }{make(chan int)}}, `yaff: row 2: column "C": `},
		"map value":    {map[string]any{"f": func() {}}, `yaff: row 1: column "f": `},
		"scalar":       {[]chan int{make(chan int)}, `yaff: row 1: column "value": `},
		"map key":      {map[badKey]int{{1}: 1}, `yaff: map key: MarshalText: key 1: bad value`},
		"unstable key": {map[changingKey]int{{new(int)}: 1}, `yaff: row 1: map key: MarshalText: bad value`},
		"invalid json": {json.RawMessage(`{`), `yaff: decoding JSON: `},
	} {
		if _, _, err := extractRows(tc.v); err == nil || !strings.HasPrefix(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want prefix %q", name, err, tc.want)
		}
	}
}

// Rows that each use a new key must not make the output grow with the square of
// the input.
func TestExtractRows_TooSparse(t *testing.T) {
	sparse := make([]map[string]int, 5000)
	for i := range sparse {
		sparse[i] = map[string]int{fmt.Sprint("key", i): i}
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, _, err := extractRows(sparse)
	runtime.ReadMemStats(&after)
	if !errors.Is(err, ErrTooSparse) {
		t.Fatalf("err = %v, want ErrTooSparse", err)
	}
	if used := after.TotalAlloc - before.TotalAlloc; used > 20<<20 {
		t.Errorf("refusing the rows used %d MB", used>>20)
	}
	// The same shape is accepted when it is small.
	if _, rows, err := extractRows(sparse[:1000]); err != nil || len(rows) != 1000 {
		t.Errorf("1000 sparse rows: %d rows, %v", len(rows), err)
	}
	// Many rows with the same columns are accepted at any size.
	if _, _, err := extractRows(make([]Inner, maxSparseCells)); err != nil {
		t.Errorf("dense rows: %v", err)
	}
}

func TestStructColumns(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		v    any
		want []string
	}{
		{"tags", struct {
			Foo   string `json:"foo"`
			Skip  string `json:"-"`
			Dash  string `json:"-,"` //nolint:staticcheck // SA5008: the name "-" is the case under test
			Omit  string `json:"o,omitempty"`
			Plain string `json:",omitempty"`
			None  string
			priv  string
		}{}, []string{"foo", "-", "o", "Plain", "None"}},
		{"embedded", struct {
			Inner
			C int
		}{}, []string{"A", "B", "C"}},
		{"embedded pointer", struct {
			*Inner
			C int
		}{}, []string{"A", "B", "C"}},
		{"embedded unexported type", struct{ hidden }{}, []string{"X"}},
		{"embedded with a tag name", struct {
			Inner `json:"inner"`
		}{}, []string{"inner"}},
		{"embedded and skipped", struct {
			Inner `json:"-"`
			C     int
		}{}, []string{"C"}},
		{"embedded marshaler", struct {
			time.Time
			C int
		}{}, []string{"Time", "C"}},
		{"embedded non-struct", struct{ time.Duration }{}, []string{"Duration"}},
		{"less nested wins", struct {
			Common
			X string
		}{}, []string{"X"}},
		{"ambiguous names are dropped", struct {
			Common
			hidden
			C int
		}{}, []string{"C"}},
		{"ambiguous through two paths", struct {
			Left
			Right
		}{}, []string{}},
		{"tagged wins at the same depth", struct {
			Common
			Tagged
		}{}, []string{"X"}},
		{"embeds itself", Node{}, []string{"Value"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := []string{}
			for _, col := range structColumns(reflect.TypeOf(tc.v)) {
				got = append(got, col.name)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
			if tc.name == "embedded marshaler" {
				return // encoding/json writes the whole struct as the time
			}
			if want := jsonNames(t, tc.v); !slices.Equal(slices.Sorted(slices.Values(got)), want) {
				t.Errorf("got %q, but encoding/json has %q", got, want)
			}
		})
	}
}

// jsonNames returns the names encoding/json gives the fields of v, sorted. Every
// field is set first, so that omitempty and nil pointers hide nothing.
func jsonNames(t *testing.T, v any) []string {
	t.Helper()
	rv := reflect.New(reflect.TypeOf(v)).Elem()
	for i := range rv.NumField() {
		f := rv.Field(i)
		switch {
		case !f.CanSet():
		case f.Kind() == reflect.String:
			f.SetString("x")
		case f.Kind() == reflect.Pointer:
			f.Set(reflect.New(f.Type().Elem()))
		}
	}
	doc, err := json.Marshal(rv.Interface())
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(doc, &fields); err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for name := range fields {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func TestExtractRows_EmbeddedValues(t *testing.T) {
	t.Parallel()
	type outer struct {
		*Inner
		hidden
		Common `json:"nested"`
	}
	headers, rows, err := extractRows([]outer{
		{&Inner{"1", "2"}, hidden{"h"}, Common{"n"}},
		{nil, hidden{"h"}, Common{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"A", "B", "X", "nested"}; !slices.Equal(headers, want) {
		t.Errorf("headers = %q, want %q", headers, want)
	}
	if want := [][]string{{"1", "2", "h", `{"X":"n"}`}, {"", "", "h", `{"X":""}`}}; !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %q, want %q", rows, want)
	}
}

func ptr[T any](v T) *T { return &v }
