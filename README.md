# yaff

[![Build](https://github.com/nehemming/yaff/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/nehemming/yaff/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/nehemming/yaff.svg)](https://pkg.go.dev/github.com/nehemming/yaff)
[![codecov](https://codecov.io/gh/nehemming/yaff/branch/main/graph/badge.svg)](https://codecov.io/gh/nehemming/yaff)
[![License](https://img.shields.io/github/license/nehemming/yaff)](https://github.com/nehemming/yaff/blob/main/LICENSE)

Yet another flexible formatter: a small Go package that writes your values as a table,
JSON, CSV, tab-separated text, Markdown or HTML.

- **One call.** `yaff.Write(os.Stdout, yaff.FormatTable, services)` works for structs, maps,
  lists of either, single values and raw JSON.
- **No dependencies.** It uses only the Go standard library.
- **Safe with untrusted data.** Text cannot send commands to a terminal, a CSV cell
  cannot run as a spreadsheet formula, and data cannot add markup to a web page.

Contents: [Install](#install) · [Quick start](#quick-start) · [Formats](#formats) ·
[Recipes](#recipes) · [What you can write](#what-you-can-write) ·
[How values look](#how-values-look) · [Table width](#table-width) · [Web pages](#web-pages) ·
[Errors](#errors) · [Untrusted data](#untrusted-data) · [Performance](#performance) ·
[Development](#development)

## Install

```bash
go get github.com/nehemming/yaff
```

yaff needs Go 1.27 or later. Build with Go 1.27.5 or newer if you can: earlier 1.27
releases have known vulnerabilities in the standard library.

It is tested on Linux (amd64 and arm64) and Windows, and is plain Go, so it compiles on
other platforms too.

## Quick start

A command that lets its user choose the output format:

```go
package main

import (
	"flag"
	"log"
	"os"

	"github.com/nehemming/yaff"
)

type service struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

func main() {
	var format yaff.Format
	flag.TextVar(&format, "output", yaff.FormatTable, "table, json, compact, csv, plain, markdown or html")
	flag.Parse()

	services := []service{{"api", "running"}, {"db", "stopped"}}
	if err := yaff.Write(os.Stdout, format, services); err != nil {
		log.Fatal(err)
	}
}
```

```text
$ list
+------+---------+
| name | status  |
+------+---------+
| api  | running |
| db   | stopped |
+------+---------+

$ list -output csv
name,status
api,running
db,stopped
```

With another flag package, read the flag as a string and call `yaff.ParseFormat`. An
unknown name gives an error that wraps `yaff.ErrUnknownFormat`.

## Formats

| Name | Constant | Use it for |
| --- | --- | --- |
| `table` | `FormatTable` | People reading a terminal. Shortened to fit the width |
| `json` | `FormatJSON` | Indented JSON |
| `compact` | `FormatCompact` | JSON on one line per call, for JSON Lines and log pipelines |
| `csv` | `FormatCSV` | Spreadsheets and data tools |
| `plain` | `FormatPlain` | `cut`, `awk` and other tools that split on tabs |
| `markdown` | `FormatMarkdown` | GitHub issues, pull requests and documents |
| `html` | `FormatHTML` | [Web pages](#web-pages), styled with your own CSS |

Every row format has a header line. Only `table` ever shortens a cell. The zero value,
`FormatUnknown`, writes JSON.

The same two services in the other formats:

```text
json                         compact
[                            [{"name":"api","status":"running"},{"name":"db","status":"stopped"}]
  {
    "name": "api",           plain (cells are separated by a tab)
    "status": "running"      name    status
  },                         api     running
  {                          db      stopped
    "name": "db",
    "status": "stopped"      markdown
  }                          | name | status |
]                            | --- | --- |
                             | api | running |
                             | db | stopped |
```

## Recipes

Each of these assumes a list such as `services` from the quick start. `Write` takes any
`io.Writer`, so the same call works for a file, a string or a web response.

**Get the output as a string**

```go
var sb strings.Builder
if err := yaff.Write(&sb, yaff.FormatMarkdown, services); err != nil {
	return err
}
text := sb.String()
```

**Save a CSV file**

```go
file, err := os.Create("services.csv")
if err != nil {
	return err
}
if err := yaff.Write(file, yaff.FormatCSV, services); err != nil {
	file.Close()
	return err
}
return file.Close()
```

**Offer a CSV download from a web server**

```go
func download(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="services.csv"`)
	if err := yaff.Write(w, yaff.FormatCSV, services); err != nil {
		w.Header().Del("Content-Disposition") // show the error, do not download it
		http.Error(w, "cannot export the services", http.StatusInternalServerError)
	}
}
```

**Print one JSON document per line**

```go
for _, service := range services {
	if err := yaff.Write(os.Stdout, yaff.FormatCompact, service); err != nil {
		return err
	}
}
```

**Show an API response without writing a type for it**

```go
body, err := io.ReadAll(response.Body)
if err != nil {
	return err
}
return yaff.Write(os.Stdout, yaff.FormatTable, body)
```

**Choose or rename the columns**

Make a small struct with only the fields to show. Its `json` tags are the column names:

```go
type row struct {
	Service string `json:"Service name"`
	State   string `json:"State"`
}
var rows []row
for _, s := range services {
	rows = append(rows, row{s.Name, s.Status})
}
return yaff.Write(os.Stdout, yaff.FormatTable, rows)
```

**Show a table in a web page**

```html
{{table .Services}}
```

See [Web pages](#web-pages) for a complete program.

## What you can write

| Value | Rows | Columns |
| --- | --- | --- |
| A slice or array | One for each element | Every column that any element has |
| A struct | One | One for each exported field |
| A map, with keys of any type | One | One for each key, sorted |
| `json.RawMessage` or `[]byte` | Decoded as a JSON document first | As above. Large numbers keep every digit |
| Anything else | One | A single column called `value` |

Pointers are followed. A nil element is an empty row. An empty list writes nothing in the
row formats, and `[]` in JSON.

**Structs** follow the `encoding/json` rules:

```go
type user struct {
	Audit                          // embedded: its fields become columns
	ID       int    `json:"id"`    // the tag names the column
	Role     string                // no tag: the column is "Role"
	Password string `json:"-"`     // never shown
}
```

**Lists can be uneven.** A cell is empty where its row has no such field or key:

```go
yaff.Write(os.Stdout, yaff.FormatTable, []map[string]any{
	{"id": 1, "name": "Alice"},
	{"id": 2, "email": "bob@example.com"},
})
```

```text
+-----------------+----+-------+
| email           | id | name  |
+-----------------+----+-------+
|                 | 1  | Alice |
| bob@example.com | 2  |       |
+-----------------+----+-------+
```

**Raw JSON** needs no Go types, which suits API responses:

```go
body := json.RawMessage(`[{"id": 9007199254740993, "tags": ["new", "web"]}]`)
yaff.Write(os.Stdout, yaff.FormatTable, body)
```

```text
+------------------+----------+
| id               | tags     |
+------------------+----------+
| 9007199254740993 | new; web |
+------------------+----------+
```

## How values look

Every format except JSON uses this text for its cells. JSON output comes from
`encoding/json`.

| Value | Example | Cell |
| --- | --- | --- |
| String, bool, integer | `"hello"`, `true`, `-5` | `hello`, `true`, `-5` |
| Float | `1234567.5`, `1e21` | `1234567.5`, `1e+21` |
| Complex number | `1 + 2i` | `(1+2i)` |
| `nil` of any type | `nil` | empty |
| Slice or array | `[]string{"a", "b"}` | `a; b` |
| `[]byte` | `[]byte("hi")` | `aGk=` (base64, as in JSON) |
| Map or struct inside a cell | `map[string]int{"a": 1}` | `{"a":1}` |
| `json.RawMessage`, `json.Number` | `json.Number("1.50")` | `1.50` |
| `time.Time` | | `2026-01-02T15:04:05Z` |
| `time.Duration` | `90 * time.Second` | `1m30s` |
| A type with `MarshalText`, `Error` or `String` | `big.Int`, `netip.Addr`, `url.URL`, your own types | The method's text |

Give a type its own look by adding a `String` or `MarshalText` method. `MarshalText` wins if
it has both, because JSON uses it too.

[example_test.go](example_test.go) has a tested example of every format and every kind of
value here. They also appear in the package documentation: `go doc -all github.com/nehemming/yaff`.

## Table width

A table fits the terminal, or 80 columns when the output is a file, a pipe or a buffer. To
choose the width, use a `Writer`:

```go
w := yaff.Writer{MaxWidth: 20} // -1 means no limit
err := w.Write(os.Stdout, yaff.FormatTable, rows)
```

```text
+----+-------------+
| id | note        |
+----+-------------+
| x  | a long not… |
+----+-------------+
```

The widest columns are shortened first. No column goes below 3 characters, and the first
column keeps up to 12, because it usually names the row. A table with a lot of columns can
therefore be wider than the limit. East Asian text and emoji count as two columns.

The terminal width is read on Linux, macOS and Windows. Other systems use 80.

## Web pages

The `web` package shows a value in an `html/template` page. Add its functions, then write
`{{table .Products}}`:

```go
package main

import (
	"bytes"
	"html/template"
	"log"
	"net/http"

	"github.com/nehemming/yaff/web"
)

var page = template.Must(template.New("page").Funcs(web.Funcs()).Parse(`<!doctype html>
<html lang="en">
<meta charset="utf-8">
<title>Products</title>
<style>
  .products    { border-collapse: collapse; font-family: sans-serif; }
  .products th { text-align: left; background: #eee; }
  .products th, .products td { padding: 0.4rem 0.8rem; white-space: pre-line; }
</style>
<h1>Products</h1>
{{table . "products"}}
</html>`))

type product struct {
	Name  string  `json:"name"`
	Price float64 `json:"price"`
}

func main() {
	http.HandleFunc("GET /products", func(w http.ResponseWriter, _ *http.Request) {
		products := []product{{"Pen", 1.5}, {"Ink & nib", 12}}
		var body bytes.Buffer // so that an error does not leave half a page
		if err := page.Execute(&body, products); err != nil {
			http.Error(w, "cannot show the products", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = body.WriteTo(w)
	})
	log.Fatal(http.ListenAndServe("127.0.0.1:8080", nil))
}
```

| To | Use |
| --- | --- |
| Show a `<table>` in a template | `{{table .Products}}` |
| Show it as `<div>` and `<span>` elements, for CSS grid or cards | `{{grid .Products}}` |
| Set CSS classes on one table | `{{table .Products "products wide"}}` |
| Set classes on every table's rows, cells or columns | `web.FuncsWith(yaff.HTML{...})` |
| Answer a request with only the table, for a script to insert | `web.Write(w, products)` |
| Write HTML anywhere else | `yaff.Write(file, yaff.FormatHTML, products)` |

`yaff.HTML` holds the classes. A column's classes go on its header too:

```go
funcs := web.FuncsWith(yaff.HTML{
	Class:         "data",
	HeaderClass:   "data-header",
	RowClass:      "data-row",
	CellClass:     "data-cell",
	ColumnClasses: map[string]string{"price": "number"}, // .number { text-align: right; }
})
```

A grid needs a little CSS to line up its columns, for example:

```css
.data                  { display: table; }
.data > div            { display: table-row; }
.data > div > span     { display: table-cell; padding: 0.4rem 0.8rem; }
```

yaff writes no styles or scripts of its own, so it works with a strict content security
policy. An empty list writes nothing: use `{{if .Products}}` to show a message instead.

## Errors

`Write` returns an error, and writes nothing, when:

- a cell holds something JSON cannot represent, such as a channel, a function or a value
  that contains itself. The error names the row and column;
- raw JSON is not valid;
- the rows have too few columns in common (`ErrTooSparse`, see below).

An error from the output itself, such as a full disk, is always returned. Use `errors.Is` to
test for it.

## Untrusted data

- **Terminals.** Tables, plain text and Markdown show control characters, line breaks and
  text-direction overrides as escapes such as `\n` and `\x1b`. Data cannot send commands to
  the terminal or fake an extra row. JSON writes the same characters as `\u` escapes, so a
  program that reads it still gets the original text.
- **Spreadsheets.** CSV cells lose a leading `=` or `@`. They lose a leading `+` or `-` only
  if the rest could be a harmful formula, so `-5`, `+44 (0)20` and `-Fund` are kept. This
  assumes the file is opened with commas as the separator. A spreadsheet told to split on
  another character, such as `;`, can still find a formula inside a cell. CSV is a data
  format, so control characters inside a cell are kept.
- **Markdown.** Markup in the data is escaped. Bare web addresses may still become links.
- **Web pages.** HTML escapes every cell, column name and class name.
- **Memory.** Rows that share almost no columns are refused with `ErrTooSparse`, because a
  small JSON document could otherwise become a huge table. yaff holds all the rows in
  memory, so limit the size of the input yourself. The output can still be about 100 times
  larger than the input. With a negative `MaxWidth` it can be far larger, because every row
  is as wide as the longest cell: keep a limit when the data is untrusted.
- **Hidden fields.** The row formats read a row's exported fields and do not call its
  `MarshalJSON`. Use `json:"-"` to hide a field.

## Performance

The time grows in line with the number of rows. On an Apple M4 Pro, a table of 10,000 rows
with six columns takes about 6 ms, or 0.6 µs a row. Cells share memory, so that table needs
about 140 allocations in all, not one or more for every cell. Run `make bench` to measure
your own machine.

## Development

| Command | What it does |
| --- | --- |
| `make check` | Everything CI runs, in a few minutes |
| `make test` | The tests and examples |
| `make cover` | The same, and fails if coverage is below 99% |
| `make fuzz` | Each fuzz test for 15 seconds. Set `FUZZTIME` to change that |
| `make bench` | The benchmarks |
| `make lint` | golangci-lint |
| `make vuln` | A scan for known vulnerabilities |

GitHub Actions runs the tests on Linux amd64, Linux arm64 and Windows for every pull request.
To report a bug or suggest a change, [open an issue](https://github.com/nehemming/yaff/issues).

The API changed completely after v0.2.0. Programs that use the older one can stay on that
version. [CHANGELOG.md](CHANGELOG.md) lists what changed in each release.

## License

[MIT](LICENSE).
