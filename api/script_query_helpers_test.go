package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Skriptdagi query.get / rows / find / title / slice_last va umumiy yordamchilar haqiqiy so'rov tili
// va baza ustida (2026-12-07): soxta runner SQL matni sintaksisga mosligini isbotlamaydi.

func TestSQLite_ScriptQueryHelpers(t *testing.T)      { runScriptQueryHelpers(t, false) }
func TestIntegration_ScriptQueryHelpers(t *testing.T) { runScriptQueryHelpers(t, true) }

func runScriptQueryHelpers(t *testing.T, pg bool) {
	reg, err := metadata.LoadDir(filepath.Join("..", "storage", "postgres", "testdata", "schema"))
	if err != nil {
		t.Fatal(err)
	}
	var srv *Server
	mod := func(s *Server) { srv = s }
	var ts *httptest.Server
	if pg {
		ts = testServerPostgresReg(t, reg, nil, mod)
	} else {
		ts = testServerSQLiteReg(t, reg, nil, mod)
	}
	_, wh := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Warehouses", map[string]any{"code": "W1", "title": "Asosiy"})
	_, a := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"code": "A-1", "title": "Olma"})
	_, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"code": "B-2", "title": "Behi"})
	resp, doc := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/GoodsReceipt", map[string]any{
		"header": map[string]any{"number": "K-1", "doc_date": "2026-03-01T10:00:00Z", "warehouse": wh["id"], "quality": "New"},
		"sections": map[string]any{"items": []map[string]any{
			{"product": a["id"], "quantity": "2.500", "price": "10.00"},
			{"product": b["id"], "quantity": "1", "price": "4.50"},
			{"product": a["id"], "quantity": "1.5", "price": "10.00"},
		}}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("hujjat: %d %v", resp.StatusCode, doc)
	}
	for _, p := range []map[string]any{
		{"item": a["id"], "price": "10.00", "period": "2026-01-10T00:00:00Z"},
		{"item": a["id"], "price": "12.00", "period": "2026-03-01T00:00:00Z"},
		{"item": b["id"], "price": "4.00", "period": "2026-02-01T00:00:00Z"},
	} {
		if resp, out := doJSON(t, http.MethodPost, ts.URL+"/api/v1/info-registers/Prices", p); resp.StatusCode != http.StatusCreated {
			t.Fatalf("narx: %d %v", resp.StatusCode, out)
		}
	}

	src := `d := query.get("Document.GoodsReceipt", params.doc)
log("get: " + d.number + " " + fmt_date(d.doc_date))
rows := query.rows("Document.GoodsReceipt.items", params.doc)
g := group_sum(rows, "product", ["quantity"])
for r in sort_by(g, "quantity", true) { log("qty: " + query.title("Catalog.Items", r.product) + "=" + fmt_num(r.quantity, 3)) }
f := query.find("Catalog.Items", {code: "B-2"})
log("find: " + string(len(f)) + " " + f[0].title)
log("none: " + string(len(query.find("Catalog.Items", {code: "Z"}))) + " " + string(query.get("Catalog.Items", params.missing)))
for p in sort_by(query.slice_last("InfoRegister.Prices", undefined, "2026-02-15"), "price") { log("feb: " + query.title("Catalog.Items", p.item) + "=" + string(p.price)) }
last := query.slice_last("InfoRegister.Prices", {item: params.a})
log("last: " + string(last[0].price) + " " + amount_in_words(last[0].price * 1000, "ru"))`
	res, err := businesslogic.RunProcessor(srv.reg(), businesslogic.ProcessorContext{
		Processor: &metadata.ProcessorDef{Name: "T", TengoScript: src},
		Params:    map[string]interface{}{"doc": doc["id"], "a": a["id"], "missing": "00000000-0000-7000-8000-000000000000"},
		Query:     srv.scriptQuery(context.Background()),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"get: K-1 01.03.2026",
		"qty: Olma=4,000",
		"qty: Behi=1,000",
		"find: 1 Behi",
		"none: 0 <undefined>",
		"feb: Behi=4",
		"feb: Olma=10",
		"last: 12 Двенадцать тысяч сумов 00 тийинов",
	}
	if got := strings.Join(res.Log, "\n"); got != strings.Join(want, "\n") {
		t.Errorf("log:\n%s\nkutilgan:\n%s", got, strings.Join(want, "\n"))
	}
}
