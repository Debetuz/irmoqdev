package query

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// `query:` manbali hisobot (2026-09-23): metadata hook'i shu paket orqali ishlaydi
// (init), shuning uchun haqiqiy so'rov matni bilan tekshiriladi.

func TestReportQuery_DemoSchema(t *testing.T) {
	reg := demoReg(t) // demo sxemada SalesByCustomer — `query:` manbali
	r, ok := reg.Reports["SalesByCustomer"]
	if !ok {
		t.Fatal("demo sxemada SalesByCustomer hisoboti yo'q")
	}
	if r.Query == "" || r.Source != "" {
		t.Fatalf("query manbasi kutilgandi: query=%q source=%q", r.Query, r.Source)
	}
	cols := r.EffectiveColumns()
	if len(cols) != 3 || cols[0] != "customer" || cols[1] != "amount" || cols[2] != "lines" {
		t.Fatalf("ustunlar: %v", cols)
	}
	if f, _ := r.Field("amount"); f.Type != metadata.TypeDecimal || f.Scale != 5 {
		t.Errorf("amount = miqdor(3) * narx(2) -> decimal shkalasi 5: %+v", f)
	}
	if f, _ := r.Field("lines"); f.Type != metadata.TypeInt64 {
		t.Errorf("COUNT(*) butun son bo'lishi kerak: %+v", f)
	}
	ps := r.QueryParams()
	if len(ps) != 1 || ps[0].Name != "From" || ps[0].Type != metadata.TypeTimestamp {
		t.Errorf("parametrlar: %+v", ps)
	}
}

// reportQuerySchemaFor — sxemaga `query:` hisobotini qo'shib yuklaydi (xatolar
// yuklash vaqtida, fail-fast — bu qoida query manbasida ham amal qiladi).
func loadWithQueryReport(t *testing.T, query string) error {
	t.Helper()
	base := `kind: register
name: Stock
type: balance
dimensions:
  - name: item
    type: string
    length: 50
resources:
  - name: quantity
    type: decimal
    precision: 18
    scale: 3
lock_order: [item]
`
	_, err := metadata.LoadFS(fstest.MapFS{
		"registers/stock.yaml": &fstest.MapFile{Data: []byte(base)},
		"reports/r.yaml":       &fstest.MapFile{Data: []byte("kind: report\nname: R\nquery: " + query + "\n")},
	}, ".")
	return err
}

func TestReportQuery_LoadErrors(t *testing.T) {
	for _, c := range []struct{ query, want string }{
		{"SELECT FROM", "so'rov 1:"},                                                  // sintaksis, joyi bilan
		{"SELECT x.a FROM Catalog.Nomalum AS x", "topilmadi"},                         // sxema
		{"SELECT s.item, s.quantity FROM Register.Stock AS s", ""},                    // to'g'ri
		{"SELECT s.item AS a, s.quantity AS a FROM Register.Stock AS s", "takrorlan"}, // bir xil nomli ikki ustun
	} {
		err := loadWithQueryReport(t, c.query)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%q: kutilmagan xato %v", c.query, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%q: xato %v, %q kutilgandi", c.query, err, c.want)
		}
	}
}
