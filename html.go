package yaff

import (
	"bufio"
	"strings"
)

// HTML sets how [FormatHTML] looks. The zero value writes a plain <table> with
// no classes. Class fields hold one or more CSS class names separated by spaces.
type HTML struct {
	// Grid writes <div> and <span> elements instead of a <table>, for layouts such
	// as CSS grid. ARIA roles tell screen readers that it is still a table.
	Grid bool

	Class       string // the whole table
	HeaderClass string // the header row
	RowClass    string // each row of data
	CellClass   string // each cell of data

	// ColumnClasses holds extra classes for the cells of a column, its header
	// included. The key is the column name, as shown in the header.
	ColumnClasses map[string]string
}

// htmlTags holds the elements and attributes of one layout.
type htmlTags struct {
	table, tableAttr   string
	head, headEnd      string
	row, rowAttr       string
	header, headerAttr string
	cell, cellAttr     string
	end                string
}

var (
	tableTags = htmlTags{
		table: "table",
		head:  "<thead>\n", headEnd: "</thead>\n<tbody>\n",
		row:    "tr",
		header: "th", headerAttr: ` scope="col"`,
		cell: "td",
		end:  "</tbody>\n",
	}
	gridTags = htmlTags{
		table: "div", tableAttr: ` role="table"`,
		row: "div", rowAttr: ` role="row"`,
		header: "span", headerAttr: ` role="columnheader"`,
		cell: "span", cellAttr: ` role="cell"`,
	}
)

// htmlEscaper makes text safe in an element and in a quoted attribute.
var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&#34;", "'", "&#39;")

// writeHTML writes a table as an HTML fragment.
func writeHTML(w *bufio.Writer, headers []string, rows [][]string, style HTML) {
	tags := tableTags
	if style.Grid {
		tags = gridTags
	}
	// The tags are the same on every row, so they are made once.
	headerOpen := make([]string, len(headers))
	cellOpen := make([]string, len(headers))
	for i, name := range headers {
		class := style.ColumnClasses[name]
		headerOpen[i] = openTag(tags.header, tags.headerAttr, class)
		cellOpen[i] = openTag(tags.cell, tags.cellAttr, style.CellClass, class)
	}
	rowClose := "</" + tags.row + ">\n"
	writeRow := func(open string, cellOpen []string, cellClose string, cells []string) {
		w.WriteString(open)
		for i, cell := range cells {
			w.WriteString(cellOpen[i])
			writeHTMLText(w, cell)
			w.WriteString(cellClose)
		}
		w.WriteString(rowClose)
	}

	w.WriteString(openTag(tags.table, tags.tableAttr, style.Class) + "\n" + tags.head)
	writeRow(openTag(tags.row, tags.rowAttr, style.HeaderClass), headerOpen, "</"+tags.header+">", headers)
	w.WriteString(tags.headEnd)
	rowOpen, cellClose := openTag(tags.row, tags.rowAttr, style.RowClass), "</"+tags.cell+">"
	for _, row := range rows {
		writeRow(rowOpen, cellOpen, cellClose, row)
	}
	w.WriteString(tags.end + "</" + tags.table + ">\n")
}

// openTag returns an opening tag with the given attributes and classes.
func openTag(name, attr string, classes ...string) string {
	class := strings.Join(strings.Fields(strings.Join(classes, " ")), " ")
	if class != "" {
		attr += ` class="` + htmlEscaper.Replace(visible(class)) + `"`
	}
	return "<" + name + attr + ">"
}

// writeHTMLText writes s as text. It keeps line breaks and tabs, which cannot do
// harm in HTML and which a style sheet can show. Other unsafe characters are
// escaped as in the other formats.
func writeHTMLText(w *bufio.Writer, s string) {
	for s != "" {
		i := strings.IndexAny(s, "\r\n\t")
		if i < 0 {
			i = len(s)
		}
		_, _ = htmlEscaper.WriteString(w, visible(s[:i])) // w keeps the error
		if i == len(s) {
			return
		}
		w.WriteByte(s[i])
		s = s[i+1:]
	}
}
