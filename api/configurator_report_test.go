package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Hisobot konstruktori (2026-09-18): strukturalangan JSON -> reports/*.yaml,
// butun sxema validatsiyasi va xatoda ESKI holatga qaytarish.

func TestConfiguratorReport_GetSourcesAndCurrent(t *testing.T) {
	ts, _ := testConfiguratorServer(t)

	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/reports/StockByItem", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET: %d %v", resp.StatusCode, body)
	}
	rep, _ := body["report"].(map[string]any)
	if rep == nil || rep["source"] != "Register.Stock" || rep["chart"] == nil {
		t.Fatalf("joriy hisobot: %v", body["report"])
	}
	found := false
	for _, s := range body["sources"].([]any) {
		sm := s.(map[string]any)
		if sm["ref"] == "Register.Stock" {
			found = true
			hasPeriod := false
			for _, f := range sm["fields"].([]any) {
				if f.(map[string]any)["name"] == "period" {
					hasPeriod = true
				}
			}
			if !hasPeriod {
				t.Error("registr manbasida period bo'lishi kerak")
			}
		}
	}
	if !found {
		t.Error("Register.Stock manbalar ro'yxatida yo'q")
	}

	// Yangi (mavjud bo'lmagan) hisobot — report null, manbalar baribir keladi.
	resp, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/reports/Yangi", nil)
	if resp.StatusCode != http.StatusOK || body["report"] != nil || len(body["sources"].([]any)) == 0 {
		t.Fatalf("yangi hisobot GET: %d %v", resp.StatusCode, body)
	}
}

func TestConfiguratorReport_CreateOverwriteInvalidDelete(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	url := ts.URL + "/api/v1/configurator/reports/ByUnit"

	good := map[string]any{
		"title": "Tovarlar", "source": "Catalog.Items", "group_by": []string{"unit"}, "totals": []string{"price"},
		"format": []map[string]any{{"field": "price", "op": "gt", "value": "100", "style": "warn"}},
		"chart":  map[string]any{"type": "bar", "label": "unit", "value": "price"},
	}
	resp, body := doJSON(t, http.MethodPut, url, good)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("yaratish: %d %v", resp.StatusCode, body)
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatalf("yozilgan sxema noto'g'ri: %v", err)
	}
	r := reg.Reports["ByUnit"]
	if r == nil || !r.Grouped() || r.Chart == nil || len(r.Format) != 1 || r.Title != "Tovarlar" {
		t.Fatalf("ByUnit: %+v", r)
	}

	// Qayta yozish (mavjud) — 200, mazmun almashadi.
	good["title"] = "Yangi sarlavha"
	if resp, body = doJSON(t, http.MethodPut, url, good); resp.StatusCode != http.StatusOK {
		t.Fatalf("qayta yozish: %d %v", resp.StatusCode, body)
	}
	reg, _ = metadata.LoadDir(dir)
	if reg.Reports["ByUnit"].Title != "Yangi sarlavha" {
		t.Error("sarlavha almashmagan")
	}

	// Noto'g'ri qayta yozish — 400, ESKI fayl qoladi.
	bad := map[string]any{"source": "Catalog.Items", "columns": []string{"zzz"}}
	if resp, body = doJSON(t, http.MethodPut, url, bad); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("noto'g'ri hisobot: 400 kutilgandi, %d %v", resp.StatusCode, body)
	}
	reg, err = metadata.LoadDir(dir)
	if err != nil || reg.Reports["ByUnit"].Title != "Yangi sarlavha" {
		t.Fatalf("noto'g'ri PUT'dan keyin eski holat saqlanmadi: %v", err)
	}

	// Noto'g'ri YANGI hisobot — fayl umuman qolmaydi.
	if resp, _ = doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/reports/Bad", bad); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("noto'g'ri yangi: %d", resp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(dir, "reports", "Bad.yaml")); err == nil {
		t.Error("noto'g'ri yangi hisobot fayli qolib ketgan")
	}

	// Noto'g'ri nom — 400.
	if resp, _ = doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/reports/1x", good); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri nom: %d", resp.StatusCode)
	}

	// O'chirish.
	if resp, _ = doJSON(t, http.MethodDelete, url, nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("o'chirish: %d", resp.StatusCode)
	}
	if reg, _ = metadata.LoadDir(dir); reg.Reports["ByUnit"] != nil {
		t.Error("hisobot o'chirilmagan")
	}
	if resp, _ = doJSON(t, http.MethodDelete, url, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("mavjud emasni o'chirish: 404 kutilgandi, %d", resp.StatusCode)
	}
}

// Dashbord havola qilgan hisobotni o'chirib bo'lmaydi — sxema validatsiyasi
// rad etadi va fayl qaytariladi.
func TestConfiguratorReport_DeleteReferencedByDashboardRestored(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	resp, body := doJSON(t, http.MethodDelete, ts.URL+"/api/v1/configurator/reports/StockByItem", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("400 kutilgandi: %d %v", resp.StatusCode, body)
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil || reg.Reports["StockByItem"] == nil {
		t.Fatalf("fayl qaytarilmadi: %v", err)
	}
}

// Daraxtdagi yo'l HAQIQIY fayl bilan mos kelishi kerak: stock_by_item.yaml
// ichida `name: StockByItem` (avval konvensiyadagi reports/StockByItem.yaml
// berilib, fayl ochilmasdi).
func TestConfigurator_TreePathResolvesRealFile(t *testing.T) {
	ts, _ := testConfiguratorServer(t)
	_, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/tree", nil)
	for _, g := range body["groups"].([]any) {
		gm := g.(map[string]any)
		if gm["kind"] != "report" {
			continue
		}
		for _, it := range gm["items"].([]any) {
			im := it.(map[string]any)
			if im["name"] == "StockByItem" {
				if im["path"] != "reports/stock_by_item.yaml" {
					t.Errorf("yo'l haqiqiy fayl bo'lishi kerak: %v", im["path"])
				}
				return
			}
		}
	}
	t.Error("StockByItem daraxtda topilmadi")
}

// RegisterTurnover manbasi Konfiguratorda (2026-09-19): manba ro'yxatda, period saqlanadi va qaytadi.
func TestConfiguratorReport_RegisterTurnoverSource(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/reports/StockTurnoverByMonth", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET: %d %v", resp.StatusCode, body)
	}
	if rep, _ := body["report"].(map[string]any); rep == nil || rep["period"] != "month" || rep["source"] != "RegisterTurnover.Stock" {
		t.Fatalf("joriy hisobot: %v", body["report"])
	}
	var fields []string
	for _, s := range body["sources"].([]any) {
		if sm := s.(map[string]any); sm["ref"] == "RegisterTurnover.Stock" {
			if sm["kind"] != "register_turnover" {
				t.Errorf("kind: %v", sm["kind"])
			}
			for _, f := range sm["fields"].([]any) {
				fields = append(fields, f.(map[string]any)["name"].(string))
			}
		}
	}
	want := map[string]bool{"period": false, "item": false, "quantity_receipt": false, "quantity_expense": false, "quantity_turnover": false}
	for _, n := range fields {
		want[n] = true
	}
	for n, ok := range want {
		if !ok {
			t.Errorf("manba maydoni %q yo'q: %v", n, fields)
		}
	}

	url := ts.URL + "/api/v1/configurator/reports/MyTurnover"
	payload := map[string]any{
		"title": "Aylanma", "source": "RegisterTurnover.Stock", "period": "day",
		"group_by": []string{"period"}, "totals": []string{"quantity_turnover"},
	}
	if resp, body = doJSON(t, http.MethodPut, url, payload); resp.StatusCode != http.StatusCreated {
		t.Fatalf("PUT: %d %v", resp.StatusCode, body)
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil || reg.Reports["MyTurnover"] == nil || reg.Reports["MyTurnover"].Period != "day" {
		t.Fatalf("saqlangan hisobot: %v %v", err, reg.Reports["MyTurnover"])
	}
	// period'siz — sxema rad etadi, fayl qolmaydi.
	delete(payload, "period")
	if resp, _ = doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/reports/NoPeriod", payload); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("period'siz: %d, kutilgan 400", resp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(dir, "reports", "NoPeriod.yaml")); err == nil {
		t.Error("rad etilgan hisobot fayli qolmasligi kerak")
	}
}

// `query:` manbali hisobot konstruktorda (2026-09-23): matn saqlanadi, qayta
// o'qiladi va noto'g'ri so'rov ESKI holatni buzmaydi.
func TestConfiguratorReport_QuerySource(t *testing.T) {
	ts, dir := testConfiguratorServer(t)

	put := func(body map[string]any) (int, map[string]any) {
		t.Helper()
		resp, out := doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/reports/QRep", body)
		return resp.StatusCode, out
	}
	const q = "SELECT i.title AS t, i.price AS p FROM Catalog.Items AS i ORDER BY p DESC"
	if code, out := put(map[string]any{"title": "So'rov hisoboti", "query": q,
		"chart": map[string]any{"type": "bar", "label": "t", "value": "p"}}); code != http.StatusCreated {
		t.Fatalf("PUT: %d %v", code, out)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "reports", "QRep.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if s := string(raw); !strings.Contains(s, "query:") || strings.Contains(s, "source:") {
		t.Errorf("faylda query bo'lishi, source bo'lmasligi kerak:\n%s", s)
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	if r := reg.Reports["QRep"]; r == nil || r.Query == "" || len(r.EffectiveColumns()) != 2 {
		t.Fatalf("yuklangan hisobot: %+v", reg.Reports["QRep"])
	}

	// Sinonimlar konstruktor orqali saqlanadi (tahrirlanmaydi, lekin yo'qolmaydi ham).
	resp0, body0 := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/reports/StockByItem", nil)
	cur0 := body0["report"].(map[string]any)
	if resp0.StatusCode != http.StatusOK || cur0["synonyms"] == nil {
		t.Fatalf("StockByItem sinonimlari GET'da bo'lishi kerak: %v", body0["report"])
	}
	resp0, body0 = doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/reports/StockByItem", map[string]any{
		"title": cur0["title"], "synonyms": cur0["synonyms"], "source": cur0["source"],
		"group_by": cur0["group_by"], "totals": cur0["totals"], "chart": cur0["chart"], "format": cur0["format"],
	})
	if resp0.StatusCode != http.StatusOK {
		t.Fatalf("StockByItem PUT: %d %v", resp0.StatusCode, body0)
	}
	if reg2, err := metadata.LoadDir(dir); err != nil {
		t.Fatal(err)
	} else if got := reg2.Reports["StockByItem"].Synonyms.Get("ru"); got == "" {
		t.Errorf("saqlangandan keyin ruscha sinonim yo'qoldi")
	}

	// GET — matn qaytadi.
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/reports/QRep", nil)
	rep, _ := body["report"].(map[string]any)
	if resp.StatusCode != http.StatusOK || rep == nil || !strings.Contains(rep["query"].(string), "FROM Catalog.Items") {
		t.Fatalf("GET: %d %v", resp.StatusCode, body)
	}

	// Noto'g'ri so'rov — rad etiladi, fayl o'zgarmaydi.
	if code, out := put(map[string]any{"title": "x", "query": "SELECT x.a FROM Catalog.Nomalum AS x"}); code != http.StatusBadRequest {
		t.Errorf("noto'g'ri so'rov: %d %v", code, out)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "reports", "QRep.yaml"))
	if string(after) != string(raw) {
		t.Errorf("xatodan keyin fayl eski holatda qolishi kerak:\n%s", after)
	}

	// query + source — darhol rad etiladi.
	if code, _ := put(map[string]any{"query": q, "source": "Register.Stock"}); code != http.StatusBadRequest {
		t.Errorf("query+source: %d", code)
	}
}

// calculated (2026-12-01) konstruktor saqlaganda yo'qolmaydi.
func TestConfiguratorReport_CalculatedRoundTrip(t *testing.T) {
	ts, _ := testConfiguratorServer(t)
	body := map[string]any{
		"title": "Hisob", "source": "Register.Stock", "group_by": []string{"item"}, "totals": []string{"quantity"},
		"calculated": []map[string]any{{"name": "double", "expr": "quantity * 2", "scale": 3}},
		"pivot":      map[string]any{"field": "item", "value": "quantity"},
	}
	if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/reports/CalcRep", body); resp.StatusCode != http.StatusCreated {
		t.Fatalf("PUT: %d %v", resp.StatusCode, b)
	}
	_, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/reports/CalcRep", nil)
	cs, _ := got["report"].(map[string]any)["calculated"].([]any)
	if len(cs) != 1 || cs[0].(map[string]any)["expr"] != "quantity * 2" {
		t.Errorf("calculated = %v", got["report"])
	}
	if pv, _ := got["report"].(map[string]any)["pivot"].(map[string]any); pv["field"] != "item" {
		t.Errorf("pivot = %v", got["report"])
	}
}

// B31: diagramma turi (line/pie) konstruktor orqali saqlanadi va qayta o'qiladi.
func TestConfiguratorReport_ChartTypeRoundTrip(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	url := ts.URL + "/api/v1/configurator/reports/ByUnitChart"
	for _, typ := range []string{"line", "pie", "bar"} {
		body := map[string]any{
			"title": "Tovarlar", "source": "Catalog.Items", "group_by": []string{"unit"}, "totals": []string{"price"},
			"chart": map[string]any{"type": typ, "label": "unit", "value": "price"},
		}
		if resp, out := doJSON(t, http.MethodPut, url, body); resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: PUT: %d %v", typ, resp.StatusCode, out)
		}
		reg, err := metadata.LoadDir(dir)
		if err != nil {
			t.Fatalf("%s: sxema: %v", typ, err)
		}
		if r := reg.Reports["ByUnitChart"]; r == nil || r.Chart == nil || r.Chart.Type != typ {
			t.Fatalf("%s: yuklangan diagramma: %+v", typ, r)
		}
		_, got := doJSON(t, http.MethodGet, url, nil)
		ch, _ := got["report"].(map[string]any)["chart"].(map[string]any)
		if ch == nil || ch["type"] != typ {
			t.Fatalf("%s: GET diagramma: %v", typ, got["report"])
		}
	}
	// Noma'lum tur rad etiladi.
	bad := map[string]any{"title": "x", "source": "Catalog.Items", "group_by": []string{"unit"}, "totals": []string{"price"},
		"chart": map[string]any{"type": "donut", "label": "unit", "value": "price"}}
	if resp, _ := doJSON(t, http.MethodPut, url, bad); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noma'lum tur: kutilgan 400, olingan %d", resp.StatusCode)
	}
}

// 0.35: "Отбор" formasi (filter_form) konstruktor orqali saqlanadi, qayta öqiladi, /metadata da beriladi; noto'g'ri - 400.
func TestConfiguratorReport_FilterFormRoundTrip(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	url := ts.URL + "/api/v1/configurator/reports/FfRep"
	body := map[string]any{"title": "Qoldiq", "source": "Register.Stock", "group_by": []string{"item"}, "totals": []string{"quantity"},
		"filter_form": map[string]any{"columns": 2, "order": []string{"period", "item"}, "hidden": []string{"movement_kind"}}}
	if resp, b := doJSON(t, http.MethodPut, url, body); resp.StatusCode != http.StatusCreated {
		t.Fatalf("PUT: %d %v", resp.StatusCode, b)
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if ff := reg.Reports["FfRep"].FilterForm; ff == nil || ff.Columns != 2 || len(ff.Order) != 2 || ff.Hidden[0] != "movement_kind" {
		t.Fatalf("yuklangan filter_form: %+v", ff)
	}
	_, got := doJSON(t, http.MethodGet, url, nil)
	if ff, _ := got["report"].(map[string]any)["filter_form"].(map[string]any); ff == nil || ff["columns"] != float64(2) {
		t.Fatalf("GET filter_form: %v", got["report"])
	}
	// Noto'g'ri filter_form (ustunlar 0..4 dan taşqari, takroriy nom) - 400, fayl özgarmaydi.
	for _, bad := range []map[string]any{{"columns": 7}, {"order": []string{"item", "item"}}} {
		b2 := map[string]any{"title": "Qoldiq", "source": "Register.Stock", "group_by": []string{"item"}, "totals": []string{"quantity"}, "filter_form": bad}
		if resp, _ := doJSON(t, http.MethodPut, url, b2); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%v: %d (400 kutilgan)", bad, resp.StatusCode)
		}
	}
}
