package web_test

import (
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/http/httptest"
	"os"

	"github.com/nehemming/yaff"
	"github.com/nehemming/yaff/web"
)

type product struct {
	Name  string  `json:"name"`
	Price float64 `json:"price"`
}

var products = []product{{"Pen", 1.5}, {"Ink & nib", 12}}

// Show a list in a page made with html/template.
func ExampleFuncs() {
	page := template.Must(template.New("page").Funcs(web.Funcs()).Parse(`<h1>{{.Title}}</h1>
{{table .Products "products"}}`))

	err := page.Execute(os.Stdout, map[string]any{"Title": "Products", "Products": products})
	if err != nil {
		log.Fatal(err)
	}
	// Output:
	// <h1>Products</h1>
	// <table class="products">
	// <thead>
	// <tr><th scope="col">name</th><th scope="col">price</th></tr>
	// </thead>
	// <tbody>
	// <tr><td>Pen</td><td>1.5</td></tr>
	// <tr><td>Ink &amp; nib</td><td>12</td></tr>
	// </tbody>
	// </table>
}

// Give every table in the site the same classes.
func ExampleFuncsWith() {
	funcs := web.FuncsWith(yaff.HTML{
		RowClass:      "row",
		ColumnClasses: map[string]string{"price": "number"},
	})
	page := template.Must(template.New("page").Funcs(funcs).Parse(`{{grid . "products"}}`))
	if err := page.Execute(os.Stdout, products[:1]); err != nil {
		log.Fatal(err)
	}
	// Output:
	// <div role="table" class="products">
	// <div role="row"><span role="columnheader">name</span><span role="columnheader" class="number">price</span></div>
	// <div role="row" class="row"><span role="cell">Pen</span><span role="cell" class="number">1.5</span></div>
	// </div>
}

// Answer a request with just the table.
func ExampleWrite() {
	handler := func(w http.ResponseWriter, _ *http.Request) {
		if err := web.Write(w, products[:1]); err != nil {
			http.Error(w, "cannot show the products", http.StatusInternalServerError)
		}
	}

	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodGet, "/products", nil))
	fmt.Println(rec.Header().Get("Content-Type"))
	fmt.Print(rec.Body)
	// Output:
	// text/html; charset=utf-8
	// <table>
	// <thead>
	// <tr><th scope="col">name</th><th scope="col">price</th></tr>
	// </thead>
	// <tbody>
	// <tr><td>Pen</td><td>1.5</td></tr>
	// </tbody>
	// </table>
}
