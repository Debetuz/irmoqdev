package query

import (
	"fmt"
	"strings"
	"testing"
)

// O103: 1C'dan ötgan dasturçi adaşadigan joylar aytiladi, töğri yozilgan sörovda eslatma yöq.
func TestHints(t *testing.T) {
	demo, info := demoReg(t), infoSchema(t)
	const dim, slice = "vt_dimension 1:%d Register.Stock.Balance %s", "slice_filter 1:%d InfoRegister.Prices.SliceLast %s"
	for _, c := range []struct{ src, mark, want string }{
		{`SELECT b.item AS i FROM Register.Stock.Balance(NULL) AS b WHERE b.item = &I AND b.quantity_balance > 0`, "b.item =", fmt.Sprintf(dim, 0, "item")},
		{`SELECT item FROM register.stock.balance(NULL) WHERE Item IN (&I)`, "Item IN", fmt.Sprintf(dim, 0, "Item")},
		{`SELECT x.i FROM (SELECT b.item AS i FROM Register.Stock.Balance(NULL) AS b WHERE b.item = &I) AS x`, "b.item =", fmt.Sprintf(dim, 0, "item")},
		{`SELECT b.item AS i FROM Register.Stock.Balance(NULL, item = &I) AS b WHERE b.quantity_balance > 0`, "", ""},
		{`SELECT i.title FROM Catalog.Items AS i LEFT JOIN Register.Stock.Balance(NULL) AS b ON b.item = i.id WHERE b.item IS NULL`, "", ""},
		{`SELECT i.title FROM Catalog.Items AS i JOIN Register.Stock.Balance(NULL) AS b ON b.item = i.id WHERE i.title = &T`, "", ""},
		{`SELECT b.item AS i FROM Register.Stock.Balance(NULL) AS b WHERE b.item.title = &T`, "", ""},
		{`SELECT b.item AS i FROM Register.Stock.Balance(NULL) AS b WHERE b.item = &I OR b.quantity_balance > 0`, "", ""},
		{`SELECT p.price FROM InfoRegister.Prices.SliceLast(NULL) AS p WHERE p.price > 100`, "p.price >", fmt.Sprintf(slice, 0, "price")},
		{`SELECT p.price FROM InfoRegister.Prices.SliceLast(NULL) AS p WHERE p.period > &F`, "p.period >", fmt.Sprintf(slice, 0, "period")},
		{`SELECT p.price FROM InfoRegister.Prices.SliceLast(NULL, price > 100) AS p`, "", ""},
		{`SELECT p.price FROM InfoRegister.Prices AS p WHERE p.price > 100`, "", ""},
		{`SELECT i.title FROM Catalog.Items AS i LEFT JOIN InfoRegister.Prices.SliceLast(NULL) AS p ON p.item = i.id WHERE p.price > 100`, "p.price >", fmt.Sprintf(slice, 0, "price")},
		{`SELECT i.title FROM Catalog.Items AS i LEFT JOIN InfoRegister.Prices.SliceLast(NULL) AS p ON p.item = i.id WHERE p.item = &I`, "", ""},
		{`SELECT i.title FROM Catalog.Items AS i LEFT JOIN InfoRegister.Prices.SliceLast(NULL) AS p ON p.item = i.id WHERE p.price IS NULL`, "", ""},
		{`SELECT i.title FROM Catalog.Items AS i LEFT JOIN InfoRegister.Prices.SliceLast(NULL) AS p ON p.item = i.id WHERE COALESCE(p.price, 0) = 0`, "", ""},
		// Taxallussiz ustun, IN, BETWEEN va mantiqiy ustun ham topilmagan qatorni taşlaydi; OR ... IS NULL esa qoldiradi.
		{`SELECT i.title FROM Catalog.Items AS i JOIN InfoRegister.Prices.SliceLast(NULL) AS p ON p.item = i.id WHERE price > 100`, "price >", fmt.Sprintf(slice, 0, "price")},
		{`SELECT i.title FROM Catalog.Items AS i JOIN InfoRegister.Prices.SliceLast(NULL) AS p ON p.item = i.id WHERE title = &T`, "", ""},
		{`SELECT i.title FROM Catalog.Items AS i LEFT JOIN InfoRegister.Prices.SliceLast(NULL) AS p ON p.item = i.id WHERE p.price IN (100, 200)`, "p.price IN", fmt.Sprintf(slice, 0, "price")},
		{`SELECT i.title FROM Catalog.Items AS i LEFT JOIN InfoRegister.Prices.SliceLast(NULL) AS p ON p.item = i.id WHERE p.price BETWEEN 1 AND 2`, "p.price BETWEEN", fmt.Sprintf(slice, 0, "price")},
		{`SELECT i.title FROM Catalog.Items AS i LEFT JOIN InfoRegister.Prices.SliceLast(NULL) AS p ON p.item = i.id WHERE p.price > 5 OR p.item IS NULL`, "", ""},
		// Böş massivli NOT IN qatorni qoldiradi: massiv sörov matnidan bilinmaydi, şuning uçun eslatma yöq.
		{`SELECT i.title FROM Catalog.Items AS i LEFT JOIN InfoRegister.Prices.SliceLast(NULL) AS p ON p.item = i.id WHERE p.price NOT IN (&P)`, "", ""},
		{`SELECT i.title FROM Catalog.Items AS i LEFT JOIN InfoRegister.Prices.SliceLast(NULL) AS p ON p.item = i.id WHERE p.price NOT IN (5, 6)`, "p.price NOT", fmt.Sprintf(slice, 0, "price")},
		{`SELECT i.title FROM Catalog.Items AS i LEFT JOIN InfoRegister.Prices.SliceLast(NULL) AS p ON p.item = i.id WHERE NOT p.price > 5`, "p.price >", fmt.Sprintf(slice, 0, "price")},
		{`SELECT i.title FROM Catalog.Items AS i LEFT JOIN InfoRegister.Prices.SliceLast(NULL) AS p ON p.item = i.id WHERE NOT (p.price > 5 AND p.item IS NOT NULL)`, "", ""},
		{`SELECT i.title FROM Catalog.Items AS i WHERE EXISTS (SELECT price FROM InfoRegister.Prices.SliceLast(NULL) WHERE title = &T)`, "", ""},
	} {
		reg := demo
		if strings.Contains(c.src, "Prices") {
			reg = info
		}
		if _, err := Prepare(c.src, reg); err != nil {
			t.Fatalf("%s: %v", c.src, err)
		}
		var got []string
		for _, h := range Hints(c.src, reg) {
			got = append(got, fmt.Sprintf("%s %d:%d %s %s", h.Code, h.Line, h.Column, h.Source, h.Field))
		}
		want := strings.Replace(c.want, "1:0", fmt.Sprintf("1:%d", strings.LastIndex(c.src, c.mark)+1), 1)
		if g := strings.Join(got, "; "); g != want {
			t.Errorf("%s\nçiqdi:    %q\nkutilgan: %q", c.src, g, want)
		}
	}
}
