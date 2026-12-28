package yaff_test

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"math/big"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/nehemming/yaff"
)

// The simplest use is to write a list of structs as a table.
func Example() {
	type service struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	services := []service{{"api", "running"}, {"db", "stopped"}}

	if err := yaff.Write(os.Stdout, yaff.FormatTable, services); err != nil {
		log.Fatal(err)
	}
	// Output:
	// +------+---------+
	// | name | status  |
	// +------+---------+
	// | api  | running |
	// | db   | stopped |
	// +------+---------+
}

// A bordered table, for people reading a terminal.
func ExampleWrite_table() {
	type server struct {
		Name   string `json:"name"`
		Port   int    `json:"port"`
		Active bool   `json:"active"`
	}
	servers := []server{{"api", 8080, true}, {"db", 5432, false}}

	if err := yaff.Write(os.Stdout, yaff.FormatTable, servers); err != nil {
		log.Fatal(err)
	}
	// Output:
	// +------+------+--------+
	// | name | port | active |
	// +------+------+--------+
	// | api  | 8080 | true   |
	// | db   | 5432 | false  |
	// +------+------+--------+
}

// Indented JSON, as encoding/json writes it.
func ExampleWrite_json() {
	type server struct {
		Name   string `json:"name"`
		Port   int    `json:"port"`
		Active bool   `json:"active"`
	}
	servers := []server{{"api", 8080, true}, {"db", 5432, false}}

	if err := yaff.Write(os.Stdout, yaff.FormatJSON, servers[0]); err != nil {
		log.Fatal(err)
	}
	// Output:
	// {
	//   "name": "api",
	//   "port": 8080,
	//   "active": true
	// }
}

// Each call writes one line, so a loop writes JSON Lines.
func ExampleWrite_compact() {
	type server struct {
		Name   string `json:"name"`
		Port   int    `json:"port"`
		Active bool   `json:"active"`
	}
	servers := []server{{"api", 8080, true}, {"db", 5432, false}}

	for _, s := range servers {
		if err := yaff.Write(os.Stdout, yaff.FormatCompact, s); err != nil {
			log.Fatal(err)
		}
	}
	// Output:
	// {"name":"api","port":8080,"active":true}
	// {"name":"db","port":5432,"active":false}
}

// CSV with a header row, for spreadsheets and data tools.
func ExampleWrite_csv() {
	type server struct {
		Name   string `json:"name"`
		Port   int    `json:"port"`
		Active bool   `json:"active"`
	}
	servers := []server{{"api", 8080, true}, {"db", 5432, false}}

	if err := yaff.Write(os.Stdout, yaff.FormatCSV, servers); err != nil {
		log.Fatal(err)
	}
	// Output:
	// name,port,active
	// api,8080,true
	// db,5432,false
}

// Plain text puts a tab between cells, ready for tools such as cut and awk.
func ExampleWrite_plain() {
	type server struct {
		Name   string `json:"name"`
		Port   int    `json:"port"`
		Active bool   `json:"active"`
	}
	servers := []server{{"api", 8080, true}, {"db", 5432, false}}

	var out strings.Builder
	if err := yaff.Write(&out, yaff.FormatPlain, servers); err != nil {
		log.Fatal(err)
	}
	fmt.Print(strings.ReplaceAll(out.String(), "\t", "<tab>"))
	// Output:
	// name<tab>port<tab>active
	// api<tab>8080<tab>true
	// db<tab>5432<tab>false
}

// A Markdown table, for GitHub issues, pull requests and documents.
func ExampleWrite_markdown() {
	type server struct {
		Name   string `json:"name"`
		Port   int    `json:"port"`
		Active bool   `json:"active"`
	}
	servers := []server{{"api", 8080, true}, {"db", 5432, false}}

	if err := yaff.Write(os.Stdout, yaff.FormatMarkdown, servers); err != nil {
		log.Fatal(err)
	}
	// Output:
	// | name | port | active |
	// | --- | --- | --- |
	// | api | 8080 | true |
	// | db | 5432 | false |
}

// A single struct is a table with one row.
func ExampleWrite_struct() {
	type server struct {
		Name   string `json:"name"`
		Port   int    `json:"port"`
		Active bool   `json:"active"`
	}
	servers := []server{{"api", 8080, true}, {"db", 5432, false}}

	if err := yaff.Write(os.Stdout, yaff.FormatTable, servers[0]); err != nil {
		log.Fatal(err)
	}
	// Output:
	// +------+------+--------+
	// | name | port | active |
	// +------+------+--------+
	// | api  | 8080 | true   |
	// +------+------+--------+
}

// A map is one row, with a column for each key in sorted order.
func ExampleWrite_map() {
	if err := yaff.Write(os.Stdout, yaff.FormatTable, map[string]int{"warnings": 7, "errors": 2}); err != nil {
		log.Fatal(err)
	}
	// Output:
	// +--------+----------+
	// | errors | warnings |
	// +--------+----------+
	// | 2      | 7        |
	// +--------+----------+
}

// Keys can be of any type. These are integers.
func ExampleWrite_mapKeys() {
	if err := yaff.Write(os.Stdout, yaff.FormatTable, map[int]string{404: "not found", 200: "ok"}); err != nil {
		log.Fatal(err)
	}
	// Output:
	// +-----+-----------+
	// | 200 | 404       |
	// +-----+-----------+
	// | ok  | not found |
	// +-----+-----------+
}

// Maps in a list need not have the same keys. A missing one is an empty cell.
func ExampleWrite_maps() {
	rows := []map[string]any{
		{"id": 1, "name": "Alice"},
		{"id": 2, "email": "bob@example.com"},
	}
	if err := yaff.Write(os.Stdout, yaff.FormatTable, rows); err != nil {
		log.Fatal(err)
	}
	// Output:
	// +-----------------+----+-------+
	// | email           | id | name  |
	// +-----------------+----+-------+
	// |                 | 1  | Alice |
	// | bob@example.com | 2  |       |
	// +-----------------+----+-------+
}

// Values that are not structs or maps go in a column called "value".
func ExampleWrite_scalars() {
	if err := yaff.Write(os.Stdout, yaff.FormatTable, []string{"red", "green"}); err != nil {
		log.Fatal(err)
	}
	if err := yaff.Write(os.Stdout, yaff.FormatPlain, 42); err != nil {
		log.Fatal(err)
	}
	// Output:
	// +-------+
	// | value |
	// +-------+
	// | red   |
	// | green |
	// +-------+
	// value
	// 42
}

// Pointers are followed. A nil pointer is an empty cell, or an empty row.
func ExampleWrite_pointers() {
	type task struct {
		Name  string
		Owner *string
	}
	owner := "Alice"
	if err := yaff.Write(os.Stdout, yaff.FormatCSV, []*task{{"build", &owner}, {"test", nil}, nil}); err != nil {
		log.Fatal(err)
	}
	// Output:
	// Name,Owner
	// build,Alice
	// test,
	// ,
}

// A list can mix types. It has every column that any element needs.
func ExampleWrite_mixed() {
	type disk struct{ Name, Size string }
	type network struct{ Name, Address string }
	rows := []any{
		disk{"root", "50 GB"},
		network{"eth0", "192.0.2.1"},
	}
	if err := yaff.Write(os.Stdout, yaff.FormatTable, rows); err != nil {
		log.Fatal(err)
	}
	// Output:
	// +------+-------+-----------+
	// | Name | Size  | Address   |
	// +------+-------+-----------+
	// | root | 50 GB |           |
	// | eth0 |       | 192.0.2.1 |
	// +------+-------+-----------+
}

// A json.RawMessage or []byte holds a JSON document, such as an API response.
// Every digit of a large number is kept.
func ExampleWrite_rawJSON() {
	response := json.RawMessage(`[
		{"id": 9007199254740993, "tags": ["new", "web"]},
		{"id": 2, "address": {"city": "Leeds"}}
	]`)
	if err := yaff.Write(os.Stdout, yaff.FormatTable, response); err != nil {
		log.Fatal(err)
	}
	// Output:
	// +------------------+------------------+----------+
	// | address          | id               | tags     |
	// +------------------+------------------+----------+
	// |                  | 9007199254740993 | new; web |
	// | {"city":"Leeds"} | 2                |          |
	// +------------------+------------------+----------+
}

// The json tags name the columns and hide fields.
func ExampleWrite_tags() {
	type user struct {
		ID       int    `json:"id"`
		Email    string `json:"email,omitempty"`
		Password string `json:"-"` // never shown
		Role     string // no tag, so the field name is used
		session  string // unexported, never shown
	}
	if err := yaff.Write(os.Stdout, yaff.FormatTable, user{1, "alice@example.com", "hunter2", "admin", "s1"}); err != nil {
		log.Fatal(err)
	}
	// Output:
	// +----+-------------------+-------+
	// | id | email             | Role  |
	// +----+-------------------+-------+
	// | 1  | alice@example.com | admin |
	// +----+-------------------+-------+
}

// The fields of an embedded struct become columns, as they do in JSON. A tag
// name keeps the struct in one column.
func ExampleWrite_embedded() {
	type Audit struct {
		CreatedBy string `json:"created_by"`
	}
	type Limits struct {
		CPU int `json:"cpu"`
	}
	type job struct {
		Audit
		Limits `json:"limits"`
		Name   string `json:"name"`
	}
	if err := yaff.Write(os.Stdout, yaff.FormatTable, job{Audit{"alice"}, Limits{4}, "backup"}); err != nil {
		log.Fatal(err)
	}
	// Output:
	// +------------+-----------+--------+
	// | created_by | limits    | name   |
	// +------------+-----------+--------+
	// | alice      | {"cpu":4} | backup |
	// +------------+-----------+--------+
}

// status is a type with its own text form.
type status int

func (s status) String() string { return [...]string{"stopped", "running"}[s] }

// version is a type that encodes itself as text.
type version struct{ Major, Minor int }

func (v version) MarshalText() ([]byte, error) {
	return fmt.Appendf(nil, "v%d.%d", v.Major, v.Minor), nil
}

// This is how each kind of value looks in a cell. Tables, CSV, plain text and
// Markdown all use the same text.
func ExampleWrite_cells() {
	type cell struct {
		Kind  string
		Value any
	}
	number := 7
	rows := []cell{
		{"string", "hello"},
		{"bool", true},
		{"int", -5},
		{"uint", uint8(255)},
		{"float", 1234567.5},
		{"huge float", 1e21},
		{"complex", 1 + 2i},
		{"nil", nil},
		{"pointer", &number},
		{"slice", []string{"a", "b"}},
		{"array", [3]int{1, 2, 3}},
		{"nested slice", [][]int{{1, 2}, {3}}},
		{"bytes", []byte("hi")},
		{"map", map[string]int{"b": 2, "a": 1}},
		{"struct", struct{ X, Y int }{1, 2}},
		{"raw JSON", json.RawMessage(`{"ok":true}`)},
		{"JSON number", json.Number("1.50")},
		{"String method", status(1)},
		{"MarshalText", version{1, 2}},
		{"error", errors.New("not found")},
		{"time", time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)},
		{"duration", 90 * time.Second},
		{"big number", new(big.Int).Lsh(big.NewInt(1), 70)},
		{"IP address", netip.MustParseAddr("2001:db8::1")},
		{"URL", &url.URL{Scheme: "https", Host: "example.com", Path: "/a"}},
	}
	if err := yaff.Write(os.Stdout, yaff.FormatTable, rows); err != nil {
		log.Fatal(err)
	}
	// Output:
	// +---------------+------------------------+
	// | Kind          | Value                  |
	// +---------------+------------------------+
	// | string        | hello                  |
	// | bool          | true                   |
	// | int           | -5                     |
	// | uint          | 255                    |
	// | float         | 1234567.5              |
	// | huge float    | 1e+21                  |
	// | complex       | (1+2i)                 |
	// | nil           |                        |
	// | pointer       | 7                      |
	// | slice         | a; b                   |
	// | array         | 1; 2; 3                |
	// | nested slice  | 1; 2; 3                |
	// | bytes         | aGk=                   |
	// | map           | {"a":1,"b":2}          |
	// | struct        | {"X":1,"Y":2}          |
	// | raw JSON      | {"ok":true}            |
	// | JSON number   | 1.50                   |
	// | String method | running                |
	// | MarshalText   | v1.2                   |
	// | error         | not found              |
	// | time          | 2026-01-02T15:04:05Z   |
	// | duration      | 1m30s                  |
	// | big number    | 1180591620717411303424 |
	// | IP address    | 2001:db8::1            |
	// | URL           | https://example.com/a  |
	// +---------------+------------------------+
}

// Columns line up for East Asian text and emoji, which are two columns wide.
func ExampleWrite_unicode() {
	rows := []map[string]string{
		{"city": "Zürich", "note": "ok"},
		{"city": "東京", "note": "🚀 fast"},
	}
	if err := yaff.Write(os.Stdout, yaff.FormatTable, rows); err != nil {
		log.Fatal(err)
	}
	// Output:
	// +--------+---------+
	// | city   | note    |
	// +--------+---------+
	// | Zürich | ok      |
	// | 東京   | 🚀 fast |
	// +--------+---------+
}

// An empty list writes nothing in the row formats, and [] in JSON.
func ExampleWrite_empty() {
	none := []string{}
	if err := yaff.Write(os.Stdout, yaff.FormatTable, none); err != nil {
		log.Fatal(err)
	}
	if err := yaff.Write(os.Stdout, yaff.FormatJSON, none); err != nil {
		log.Fatal(err)
	}
	// Output: []
}

// Text from outside cannot send commands to the terminal or fake a row, and in
// CSV it cannot run as a formula.
func ExampleWrite_untrusted() {
	if err := yaff.Write(os.Stdout, yaff.FormatTable, map[string]string{"note": "\x1b[2Jhi\nbye"}); err != nil {
		log.Fatal(err)
	}
	if err := yaff.Write(os.Stdout, yaff.FormatCSV, map[string]string{"change": "-5", "note": "=1+1", "phone": "+44 20 7946 0000"}); err != nil {
		log.Fatal(err)
	}
	// Output:
	// +----------------+
	// | note           |
	// +----------------+
	// | \x1b[2Jhi\nbye |
	// +----------------+
	// change,note,phone
	// -5,1+1,+44 20 7946 0000
}

// A value that cannot be shown is an error, and nothing is written.
func ExampleWrite_errors() {
	if err := yaff.Write(os.Stdout, yaff.FormatTable, []map[string]any{{"id": 1}, {"id": make(chan int)}}); err != nil {
		fmt.Println(err)
	}
	if err := yaff.Write(os.Stdout, yaff.FormatCSV, []byte(`{"id": 1`)); err != nil {
		fmt.Println(err)
	}
	// Output:
	// yaff: row 2: column "id": encoding as JSON: json: unsupported type: chan int
	// yaff: decoding JSON: unexpected EOF
}

// MaxWidth sets the table width. By default a table fits the terminal, or 80
// columns when the output is not a terminal.
func ExampleWriter_Write() {
	rows := []map[string]string{{"id": "x", "note": "a long note about nothing"}}
	for _, width := range []int{20, -1} { // -1 means no limit
		w := yaff.Writer{MaxWidth: width}
		if err := w.Write(os.Stdout, yaff.FormatTable, rows); err != nil {
			log.Fatal(err)
		}
	}
	// Output:
	// +----+-------------+
	// | id | note        |
	// +----+-------------+
	// | x  | a long not… |
	// +----+-------------+
	// +----+---------------------------+
	// | id | note                      |
	// +----+---------------------------+
	// | x  | a long note about nothing |
	// +----+---------------------------+
}

// A Format works as a command-line flag with the standard flag package.
func ExampleFormat_UnmarshalText() {
	type server struct {
		Name   string `json:"name"`
		Port   int    `json:"port"`
		Active bool   `json:"active"`
	}
	servers := []server{{"api", 8080, true}, {"db", 5432, false}}

	var format yaff.Format
	flags := flag.NewFlagSet("list", flag.ContinueOnError)
	flags.TextVar(&format, "output", yaff.FormatTable, "output format")

	if err := flags.Parse([]string{"-output", "csv"}); err != nil {
		log.Fatal(err)
	}
	if err := yaff.Write(os.Stdout, format, servers); err != nil {
		log.Fatal(err)
	}
	// Output:
	// name,port,active
	// api,8080,true
	// db,5432,false
}

// A Format in a settings file is written and read as its name.
func ExampleFormat_MarshalText() {
	type settings struct {
		Output yaff.Format `json:"output"`
	}
	if err := yaff.Write(os.Stdout, yaff.FormatCompact, settings{yaff.FormatMarkdown}); err != nil {
		log.Fatal(err)
	}
	// Output: {"output":"markdown"}
}

// Turn a name typed by a user into a Format.
func ExampleParseFormat() {
	format, err := yaff.ParseFormat("csv")
	fmt.Println(format, err)

	_, err = yaff.ParseFormat("yaml")
	fmt.Println(errors.Is(err, yaff.ErrUnknownFormat))
	// Output:
	// csv <nil>
	// true
}

// HTML is a fragment for a web page, with your own CSS classes. See package web
// for the simplest way to use it with html/template.
func ExampleWriter_Write_html() {
	type service struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	services := []service{{"api", "running"}}

	w := yaff.Writer{HTML: yaff.HTML{
		Class:         "services",
		ColumnClasses: map[string]string{"status": "state"},
	}}
	if err := w.Write(os.Stdout, yaff.FormatHTML, services); err != nil {
		log.Fatal(err)
	}
	// Output:
	// <table class="services">
	// <thead>
	// <tr><th scope="col">name</th><th scope="col" class="state">status</th></tr>
	// </thead>
	// <tbody>
	// <tr><td>api</td><td class="state">running</td></tr>
	// </tbody>
	// </table>
}

// Any io.Writer will do. Use a strings.Builder to get the output as a string.
func ExampleWrite_string() {
	var sb strings.Builder
	if err := yaff.Write(&sb, yaff.FormatCompact, map[string]int{"done": 3, "failed": 0}); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%q\n", sb.String())
	// Output: "{\"done\":3,\"failed\":0}\n"
}
