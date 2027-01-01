package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Almashuv rejalari: markaz (HQ) va filial (B1) - HTTP orqali sinxronlash, hujjatni qabul qiluvchida qayta
// o'tkazish, raqam prefikslari, qayta yuborilmaslik (origin), eski xabar, fayl orqali eksport/import.

func exchangeSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/units.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Units\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nhierarchical: true\nattributes:\n  - {name: title, type: string, length: 50}\n" +
			"  - {name: unit, type: ref, ref: Catalog.Units, optional: true}\n")},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\nlock_order: [item]\n" +
			"dimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\nresources:\n  - {name: qty, type: decimal, precision: 15, scale: 3}\n")},
		"documents/receipt.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Receipt\nnumbering: {prefix: \"R-\", base_prefix: true}\n" +
			"header:\n  - {name: note, type: string, length: 50}\n" +
			"tabular_sections:\n  rows:\n    - {name: item, type: ref, ref: Catalog.Items}\n    - {name: qty, type: decimal, precision: 15, scale: 3}\n" +
			"post_registers: [Stock]\nscript_inline: |\n  for r in rows {\n    movements.Stock.add({movement_kind: \"receipt\", item: r.item, qty: decimal(r.qty)})\n  }\n")},
		"exchange/branches.yaml": &fstest.MapFile{Data: []byte("kind: exchange_plan\nname: Branches\nsynonyms: {ru: \"Филиалы\"}\ncontent: [Catalog.Units, Catalog.Items, Document.Receipt]\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_Exchange(t *testing.T) {
	reg := exchangeSchema(t)
	runExchange(t, testServerSQLiteReg(t, reg, nil, nil), testServerSQLiteReg(t, reg, nil, nil))
}

func TestIntegration_Exchange(t *testing.T) {
	reg := exchangeSchema(t)
	// Markaz - SQLite, filial - PostgreSQL: format backend'ga bog'liq emas.
	runExchange(t, testServerSQLiteReg(t, reg, nil, nil), testServerPostgresReg(t, reg, nil, nil))
}

func exCall(t *testing.T, method, url string, body any) (int, map[string]any) {
	t.Helper()
	return rbacCall(t, method, url, "", body)
}

func exDo(t *testing.T, what, method, url string, body any, want ...int) map[string]any {
	t.Helper()
	code, b := exCall(t, method, url, body)
	return exOK(t, what, code, b, want...)
}

func exOK(t *testing.T, what string, code int, b map[string]any, want ...int) map[string]any {
	t.Helper()
	ok := code == http.StatusOK || code == http.StatusCreated || code == http.StatusNoContent
	if len(want) > 0 {
		ok = code == want[0]
	}
	if !ok {
		t.Fatalf("%s: %d %v", what, code, b)
	}
	return b
}

func stockOf(t *testing.T, base, item string) string {
	t.Helper()
	_, rows := rbacCallList(t, base+"/api/v1/registers/Stock/balances?item="+item, "")
	if len(rows) == 0 {
		return "0"
	}
	return rows[0]["resources"].(map[string]any)["qty"].(string)
}

func runExchange(t *testing.T, hq, br *httptest.Server) {
	H, B := hq.URL+"/api/v1", br.URL+"/api/v1"
	exDo(t, "hq prefix", "PUT", H+"/exchange/base-prefix", map[string]any{"prefix": "hq"})
	exDo(t, "br prefix", "PUT", B+"/exchange/base-prefix", map[string]any{"prefix": "B1"})
	if code, _ := exCall(t, "PUT", B+"/exchange/base-prefix", map[string]any{"prefix": "toolong"}); code != http.StatusBadRequest {
		t.Fatalf("uzun prefiks: %d", code)
	}
	// Kodsiz eksport - sozlanmagan.
	if code, b := exCall(t, "GET", H+"/exchange/Branches/nodes/B1/export", nil); code != http.StatusConflict && code != http.StatusNotFound {
		t.Fatalf("sozlanmagan: %d %v", code, b)
	}
	exDo(t, "hq self", "PUT", H+"/exchange/Branches/self", map[string]any{"code": "HQ", "title": "Markaz"})
	exDo(t, "br self", "PUT", B+"/exchange/Branches/self", map[string]any{"code": "B1", "title": "Filial"})
	exDo(t, "hq node", "PUT", H+"/exchange/Branches/nodes/B1", map[string]any{"title": "Filial", "url": br.URL}, http.StatusCreated)
	exDo(t, "br node", "PUT", B+"/exchange/Branches/nodes/HQ", map[string]any{"title": "Markaz"}, http.StatusCreated)
	if code, _ := exCall(t, "PUT", H+"/exchange/Branches/nodes/HQ", map[string]any{}); code != http.StatusBadRequest {
		t.Fatalf("o'z kodi tugun sifatida: %d", code)
	}

	// Markazda ma'lumot.
	_, unit := exCall(t, "POST", H+"/catalogs/Units", map[string]any{"title": "dona"})
	_, grp := exCall(t, "POST", H+"/catalogs/Items", map[string]any{"title": "Guruh", "is_group": true})
	_, item := exCall(t, "POST", H+"/catalogs/Items", map[string]any{"title": "Olma", "unit": unit["id"], "parent": grp["id"]})
	if item["id"] == nil {
		t.Fatalf("item: %v", item)
	}
	itemID := item["id"].(string)
	_, rc := exCall(t, "POST", H+"/documents/Receipt", map[string]any{"header": map[string]any{"note": "hq"},
		"sections": map[string]any{"rows": []map[string]any{{"item": itemID, "qty": "5.000"}}}})
	rcID := rc["id"].(string)
	exDo(t, "hq post", "POST", H+"/documents/Receipt/"+rcID+"/post", map[string]any{})
	_, hdoc := exCall(t, "GET", H+"/documents/Receipt/"+rcID, nil)
	if num, _ := hdoc["header"].(map[string]any)["number"].(string); !strings.HasPrefix(num, "R-HQ-") {
		t.Fatalf("markaz raqami: %v", hdoc["header"])
	}

	// 1) Birinchi sinxronlash (to'liq).
	_, sync := exCall(t, "POST", H+"/exchange/Branches/nodes/B1/sync", map[string]any{})
	if sync["sent"] == nil {
		t.Fatalf("sync: %v", sync)
	}
	if got := stockOf(t, br.URL, itemID); got != "5.000" && got != "5" {
		t.Fatalf("filial qoldig'i: %s (sync %v)", got, sync)
	}
	// Filialning birinchi (to'liq) javobi markazdan olinganlarni qaytaradi - ular qo'llanmaydi.
	for _, r := range sync["received"].([]any) {
		if r.(map[string]any)["applied"] != float64(0) || r.(map[string]any)["posted"] != float64(0) {
			t.Fatalf("qaytgan to'liq xabar qo'llandi: %v", r)
		}
	}
	code, bdoc := exCall(t, "GET", B+"/documents/Receipt/"+rcID, nil)
	if code != http.StatusOK || bdoc["header"].(map[string]any)["posted"] != true || bdoc["header"].(map[string]any)["number"] != hdoc["header"].(map[string]any)["number"] {
		t.Fatalf("filialdagi hujjat: %d %v", code, bdoc)
	}

	// 2) Filialda yangi hujjat va element nomi o'zgaradi; markaz sinxronlaydi.
	func() {
		code, b := func() (int, map[string]any) {
			_, cur := exCall(t, "GET", B+"/catalogs/Items/"+itemID, nil)
			return exCall(t, "PUT", B+"/catalogs/Items/"+itemID, map[string]any{"version": cur["version"], "title": "Olma (yashil)", "unit": unit["id"], "parent": grp["id"], "is_group": false})
		}()
		exOK(t, "br item edit", code, b)
	}()
	// Filial hujjati markaznikidan OLDINGI sanada: keyin markazda birinchi hujjatni bekor qilish keyingi hujjat
	// bilan to'silmasin (bekor qilish qoidasi almashuvga ham amal qiladi).
	_, rc2 := exCall(t, "POST", B+"/documents/Receipt", map[string]any{"header": map[string]any{"note": "b1", "date": "2026-01-02T10:00:00Z"},
		"sections": map[string]any{"rows": []map[string]any{{"item": itemID, "qty": "2.500"}}}})
	rc2ID := rc2["id"].(string)
	exDo(t, "br post", "POST", B+"/documents/Receipt/"+rc2ID+"/post", map[string]any{})
	_, sync = exCall(t, "POST", H+"/exchange/Branches/nodes/B1/sync", map[string]any{})
	if got := stockOf(t, hq.URL, itemID); got != "7.500" && got != "7.5" {
		t.Fatalf("markaz qoldig'i: %s (%v)", got, sync)
	}
	_, hi := exCall(t, "GET", H+"/catalogs/Items/"+itemID, nil)
	if hi["title"] != "Olma (yashil)" {
		t.Fatalf("markazda element: %v", hi)
	}
	_, h2 := exCall(t, "GET", H+"/documents/Receipt/"+rc2ID, nil)
	if num, _ := h2["header"].(map[string]any)["number"].(string); !strings.HasPrefix(num, "R-B1-") {
		t.Fatalf("filial raqami markazda: %v", h2["header"])
	}

	// 3) Qayta yuborilmaslik: keyingi sinxronlashda hech narsa ketmaydi va kelmaydi.
	_, sync = exCall(t, "POST", H+"/exchange/Branches/nodes/B1/sync", map[string]any{})
	if n := exchangeObjectsIn(sync); n != 0 {
		t.Fatalf("takroriy sinxronlashda obyektlar: %d (%v)", n, sync)
	}
	_, list := exCall(t, "GET", H+"/exchange", nil)
	nodes := list["plans"].([]any)[0].(map[string]any)["nodes"].([]any)
	if p := nodes[0].(map[string]any)["pending"]; p != float64(0) {
		t.Fatalf("kutilayotganlar: %v", nodes[0])
	}

	// 4) Markazda o'tkazilgan hujjat o'zgaradi (bekor - tahrir - o'tkazish): filialda qayta o'tkaziladi.
	exDo(t, "hq unpost", "POST", H+"/documents/Receipt/"+rcID+"/unpost", map[string]any{})
	func() {
		code, b := func() (int, map[string]any) {
			return exCall(t, "PUT", H+"/documents/Receipt/"+rcID, map[string]any{"header": map[string]any{"note": "hq2"},
				"sections": map[string]any{"rows": []map[string]any{{"item": itemID, "qty": "8.000"}}}})
		}()
		exOK(t, "hq edit", code, b)
	}()
	exDo(t, "hq repost", "POST", H+"/documents/Receipt/"+rcID+"/post", map[string]any{})
	// Fayl orqali: eksport -> import (HTTP sinxronlashsiz).
	code, msg := exCall(t, "GET", H+"/exchange/Branches/nodes/B1/export", nil)
	if code != http.StatusOK || len(msg["objects"].([]any)) != 1 {
		t.Fatalf("eksport: %d %v", code, msg)
	}
	raw, _ := json.Marshal(msg)
	code, res := exCall(t, "POST", B+"/exchange/Branches/nodes/HQ/import", json.RawMessage(raw))
	if code != http.StatusOK || res["posted"] != float64(1) {
		t.Fatalf("import: %d %v", code, res)
	}
	if got := stockOf(t, br.URL, itemID); got != "10.500" && got != "10.5" {
		t.Fatalf("filial qoldig'i qayta o'tkazilgandan keyin: %s", got)
	}
	// Shu xabar ikkinchi marta - eski, qo'llanmaydi.
	if code, res := exCall(t, "POST", B+"/exchange/Branches/nodes/HQ/import", json.RawMessage(raw)); code != http.StatusOK || res["skipped"] != true {
		t.Fatalf("takroriy import: %d %v", code, res)
	}
	// Boshqa tugunga mo'ljallangan / boshqa konfiguratsiya - rad etiladi.
	msg["to"] = "B2"
	raw2, _ := json.Marshal(msg)
	if code, _ := exCall(t, "POST", B+"/exchange/Branches/nodes/HQ/import", json.RawMessage(raw2)); code != http.StatusBadRequest {
		t.Fatalf("boshqa tugunga: %d", code)
	}
	msg["to"], msg["schema"] = "B1", "boshqa"
	raw3, _ := json.Marshal(msg)
	if code, b := exCall(t, "POST", B+"/exchange/Branches/nodes/HQ/import", json.RawMessage(raw3)); code != http.StatusConflict || b["code"] != "exchange_version" {
		t.Fatalf("boshqa sxema: %d %v", code, b)
	}
	// Filial javob xabari tasdiq beradi.
	code, back := exCall(t, "GET", B+"/exchange/Branches/nodes/HQ/export", nil)
	if code != http.StatusOK {
		t.Fatalf("filial eksporti: %d %v", code, back)
	}
	rawBack, _ := json.Marshal(back)
	exDo(t, "hq import", "POST", H+"/exchange/Branches/nodes/B1/import", json.RawMessage(rawBack))
	_, list = exCall(t, "GET", H+"/exchange", nil)
	n0 := list["plans"].([]any)[0].(map[string]any)["nodes"].([]any)[0].(map[string]any)
	if n0["pending"] != float64(0) || n0["full_pending"] != false {
		t.Fatalf("tasdiqdan keyin: %v", n0)
	}
	// Admin bo'lmagan rejimda ham ro'yxat ishlaydi (ochiq rejim) - tugunni o'chirish.
	if code, _ := exCall(t, "DELETE", H+"/exchange/Branches/nodes/B1", nil); code != http.StatusNoContent {
		t.Fatalf("o'chirish: %d", code)
	}
}

func exchangeObjectsIn(sync map[string]any) int {
	n := 0
	for _, key := range []string{"sent", "received"} {
		for _, r := range sync[key].([]any) {
			n += int(r.(map[string]any)["applied"].(float64))
		}
	}
	return n
}

func TestExchangePlanValidation(t *testing.T) {
	base := fstest.MapFS{"catalogs/u.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Units\nattributes:\n  - {name: title, type: string, length: 10}\n")}}
	for name, plan := range map[string]string{
		"bo'sh":    "content: []\n",
		"noma'lum": "content: [Catalog.Nope]\n",
		"registr":  "content: [Register.Stock]\n",
		"takroriy": "content: [Catalog.Units, Catalog.units]\n",
		"nuqtasiz": "content: [Units]\n",
	} {
		fs := fstest.MapFS{}
		for k, v := range base {
			fs[k] = v
		}
		fs["exchange/p.yaml"] = &fstest.MapFile{Data: []byte("kind: exchange_plan\nname: P\n" + plan)}
		if _, err := metadata.LoadFS(fs, "."); err == nil {
			t.Errorf("%s: xato kutilgan", name)
		}
	}
}
