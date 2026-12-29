package yaff

import (
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"net/netip"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

type (
	color  int
	label  string
	broken struct{ X int }
	secret struct{ X string }
)

func (c color) String() string              { return "color!" }
func (broken) MarshalText() ([]byte, error) { return nil, errBad }
func (*secret) MarshalJSON() ([]byte, error) {
	return []byte(`{"X":"***"}`), nil
}

type panics struct{ X int }

func (panics) String() string { panic("boom") }

func TestCellText(t *testing.T) {
	t.Parallel()
	link := &url.URL{Scheme: "https", Host: "example.com"}
	secrets := []secret{{"s"}}
	for _, tc := range []struct {
		name string
		v    any
		want string
	}{
		{"nil", nil, ""},
		{"nil pointer", (*string)(nil), ""},
		{"nil pointer with a method", (*big.Int)(nil), ""},
		{"nil map", map[string]int(nil), ""},
		{"string", "hello", "hello"},
		{"named string", label("l"), "l"},
		{"pointer to string", ptr("p"), "p"},
		{"bool", true, "true"},
		{"int", int8(-5), "-5"},
		{"uint", uint64(math.MaxUint64), "18446744073709551615"},
		{"complex", 1 + 2i, "(1+2i)"},
		{"float", 3.14, "3.14"},
		{"float32", float32(0.1), "0.1"},
		{"whole float has no exponent", 1234567.0, "1234567"},
		{"huge float", 1e21, "1e+21"},
		{"tiny float", 1e-7, "1e-07"},
		{"zero float", 0.0, "0"},
		{"not a number", math.NaN(), "NaN"},
		{"stringer", color(1), "color!"},
		{"stringer that panics", panics{}, "%!v(PANIC=String method: boom)"},
		{"error", errBad, "bad value"},
		{"duration", 90 * time.Second, "1m30s"},
		{"time", time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC), "2026-01-02T03:04:05.000000006Z"},
		{"text marshaler", netip.MustParseAddr("192.0.2.1"), "192.0.2.1"},
		{"method on the pointer", big.NewInt(42), "42"},
		{"stringer on the pointer", link, "https://example.com"},
		{"addressable stringer", &[]url.URL{*link}, "https://example.com"},
		{"json number", json.Number("1.50"), "1.50"},
		{"raw message", json.RawMessage(`{"k":1}`), `{"k":1}`},
		{"addressable raw messages", []json.RawMessage{json.RawMessage(`1`), nil}, "1; "},
		{"bytes", []byte("hi"), "aGk="},
		{"list", []string{"a b", "c"}, "a b; c"},
		{"empty list", []string{}, ""},
		{"array", [2]int{1, 2}, "1; 2"},
		{"nested lists", [][]int{{1, 2}, nil, {3}}, "1; 2; ; 3"},
		{"list of any", []any{1, nil, "x"}, "1; ; x"},
		{"map", map[string]int{"b": 2, "a": 1}, `{"a":1,"b":2}`},
		{"struct", struct{ P *int }{ptr(5)}, `{"P":5}`},
		{"markup is not escaped", map[string]string{"k": "<&>"}, `{"k":"<&>"}`},
		{"marshals to a string", redacted{"s"}, "[redacted]"},
		{"json method on the pointer", secrets, `{"X":"***"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := cellText(reflect.ValueOf(tc.v))
			if err != nil || got != tc.want {
				t.Errorf("got %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}

func TestCellText_Errors(t *testing.T) {
	t.Parallel()
	list := []any{1, nil, nil}
	list[1], list[2] = list, list // twice, so following it would grow exponentially
	dict := map[string]any{}
	dict["self"] = dict
	type self *self
	var loop self
	loop = &loop
	var array [2]any
	array[0], array[1] = &array, &array
	var boxed any
	boxed = [1]any{&boxed} // an array that has no address of its own

	for name, tc := range map[string]struct {
		v    any
		want error
	}{
		"list in itself":    {list, errCycle},
		"pointer to itself": {loop, errCycle},
		"array in itself":   {&array, errCycle},
		"boxed array":       {boxed, errCycle},
		"map in itself":     {dict, nil},
		"channel":           {make(chan int), nil},
		"function":          {func() {}, nil},
		"nested channel":    {[]any{map[string]any{"c": make(chan int)}}, nil},
		"text method fails": {broken{}, errBad},
		"year too large":    {ptr(time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)), nil},
	} {
		_, err := cellText(reflect.ValueOf(tc.v))
		if err == nil || tc.want != nil && !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
}

// The same slice twice side by side is not a cycle.
func TestCellText_SharedSlice(t *testing.T) {
	t.Parallel()
	shared := []any{"x"}
	got, err := cellText(reflect.ValueOf([]any{shared, shared}))
	if err != nil || got != "x; x" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestCellText_DeepNesting(t *testing.T) {
	t.Parallel()
	const depth = 5000
	doc := strings.Repeat("[", depth) + "7" + strings.Repeat("]", depth)
	v, err := decodeJSON([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := cellText(reflect.ValueOf(v)); err != nil || got != "7" {
		t.Errorf("got %q, %v", got, err)
	}
}

// An array has the address of its first element, but does not contain itself.
func TestCellText_NestedArrays(t *testing.T) {
	number := 7
	inner := [1]*int{&number}
	outer := [2]any{&inner, &inner}
	got, err := cellText(reflect.ValueOf(&outer))
	if err != nil || got != "7; 7" {
		t.Errorf("got %q, %v; want 7; 7", got, err)
	}
}
