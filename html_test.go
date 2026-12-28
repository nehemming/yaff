package yaff_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/nehemming/yaff"
)

func writeHTML(t *testing.T, style yaff.HTML, v any) string {
	t.Helper()
	var buf bytes.Buffer
	if err := (&yaff.Writer{HTML: style}).Write(&buf, yaff.FormatHTML, v); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestWrite_HTML(t *testing.T) {
	t.Parallel()
	styled := yaff.HTML{
		Class: "list  wide", HeaderClass: "head", RowClass: "row", CellClass: "cell",
		ColumnClasses: map[string]string{"status": "state", "missing": "unused"},
	}
	grid := styled
	grid.Grid = true

	for name, tc := range map[string]struct {
		style yaff.HTML
		want  string
	}{
		"plain table": {yaff.HTML{}, `<table>
<thead>
<tr><th scope="col">name</th><th scope="col">status</th></tr>
</thead>
<tbody>
<tr><td>api</td><td>running</td></tr>
<tr><td>db</td><td>stopped</td></tr>
</tbody>
</table>
`},
		"styled table": {styled, `<table class="list wide">
<thead>
<tr class="head"><th scope="col">name</th><th scope="col" class="state">status</th></tr>
</thead>
<tbody>
<tr class="row"><td class="cell">api</td><td class="cell state">running</td></tr>
<tr class="row"><td class="cell">db</td><td class="cell state">stopped</td></tr>
</tbody>
</table>
`},
		"plain grid": {yaff.HTML{Grid: true}, `<div role="table">
<div role="row"><span role="columnheader">name</span><span role="columnheader">status</span></div>
<div role="row"><span role="cell">api</span><span role="cell">running</span></div>
<div role="row"><span role="cell">db</span><span role="cell">stopped</span></div>
</div>
`},
		"styled grid": {grid, `<div role="table" class="list wide">
<div role="row" class="head"><span role="columnheader">name</span><span role="columnheader" class="state">status</span></div>
<div role="row" class="row"><span role="cell" class="cell">api</span><span role="cell" class="cell state">running</span></div>
<div role="row" class="row"><span role="cell" class="cell">db</span><span role="cell" class="cell state">stopped</span></div>
</div>
`},
	} {
		if got := writeHTML(t, tc.style, services); got != tc.want {
			t.Errorf("%s: got\n%s\nwant\n%s", name, got, tc.want)
		}
	}
}

// Neither data, column names nor class names may add markup or attributes.
func TestWrite_HTMLHostile(t *testing.T) {
	t.Parallel()
	style := yaff.HTML{Class: `x" onclick="y`, ColumnClasses: map[string]string{"<k>": "'><script>"}}
	got := writeHTML(t, style, map[string]string{"<k>": "a & <b>\"'\nc\td\r\x1b\u202e\xff"})
	for _, want := range []string{
		`<table class="x&#34; onclick=&#34;y">`,
		`<th scope="col" class="&#39;&gt;&lt;script&gt;">&lt;k&gt;</th>`,
		`">a &amp; &lt;b&gt;&#34;&#39;` + "\nc\td\r" + `\x1b\u202e\xff</td>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("got\n%s\nwithout %s", got, want)
		}
	}
}
