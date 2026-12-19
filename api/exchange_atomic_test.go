package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Almaşuv qabuli atomik (2026-12-20, tekşiruv: "unpost -> apply -> repost" atomik emas edi). Xabar qöllanişi
// yiqilsa (bu yerda: hujjat qatori mavjud bölmagan tovarga havola qiladi - maʼlumot tranzaksiyasi FK xatosi bilan
// yiqiladi), qabul qiluvçi baza xabardan oldingi holatda qoladi: avval ötkazişdan çiqarilgan hujjat qayta ötkazilgan,
// qoldiq va mazmun özgarmagan, xabar "qabul qilingan" deb belgilanmaydi. Avval hujjat ötkazilmagan (qoldiq 0) qolardi.
func TestSQLite_ExchangeApplyAtomic(t *testing.T) {
	reg := exchangeSchema(t)
	runExchangeApplyAtomic(t, testServerSQLiteReg(t, reg, nil, nil), testServerSQLiteReg(t, reg, nil, nil))
}

// Qabul qiluvçi - PostgreSQL.
func TestIntegration_ExchangeApplyAtomic(t *testing.T) {
	reg := exchangeSchema(t)
	runExchangeApplyAtomic(t, testServerSQLiteReg(t, reg, nil, nil), testServerPostgresReg(t, reg, nil, nil))
}

func runExchangeApplyAtomic(t *testing.T, hq, br *httptest.Server) {
	H, B := hq.URL+"/api/v1", br.URL+"/api/v1"
	exDo(t, "hq self", "PUT", H+"/exchange/Branches/self", map[string]any{"code": "HQ", "title": "Markaz"})
	exDo(t, "br self", "PUT", B+"/exchange/Branches/self", map[string]any{"code": "B1", "title": "Filial"})
	exDo(t, "hq node", "PUT", H+"/exchange/Branches/nodes/B1", map[string]any{"title": "Filial", "url": br.URL}, http.StatusCreated)
	exDo(t, "br node", "PUT", B+"/exchange/Branches/nodes/HQ", map[string]any{"title": "Markaz"}, http.StatusCreated)

	_, item := exCall(t, "POST", H+"/catalogs/Items", map[string]any{"title": "Olma"})
	itemID := item["id"].(string)
	rows := func(qty string) map[string]any {
		return map[string]any{"rows": []map[string]any{{"item": itemID, "qty": qty}}}
	}
	_, rc := exCall(t, "POST", H+"/documents/Receipt", map[string]any{"header": map[string]any{"note": "hq"}, "sections": rows("5.000")})
	rcID := rc["id"].(string)
	exDo(t, "hq post", "POST", H+"/documents/Receipt/"+rcID+"/post", map[string]any{})
	exDo(t, "sync", "POST", H+"/exchange/Branches/nodes/B1/sync", map[string]any{})
	if got := stockOf(t, br.URL, itemID); got != "5.000" && got != "5" {
		t.Fatalf("filial qoldig'i: %s", got)
	}

	// Markazda hujjat özgaradi: 5 -> 7.
	exDo(t, "hq unpost", "POST", H+"/documents/Receipt/"+rcID+"/unpost", nil)
	_, cur := exCall(t, "GET", H+"/documents/Receipt/"+rcID, nil)
	exDo(t, "hq edit", "PUT", H+"/documents/Receipt/"+rcID, map[string]any{"version": cur["header"].(map[string]any)["version"],
		"header": map[string]any{"note": "hq"}, "sections": rows("7.000")})
	exDo(t, "hq repost", "POST", H+"/documents/Receipt/"+rcID+"/post", map[string]any{})

	msg := exDo(t, "export", "GET", H+"/exchange/Branches/nodes/B1/export", nil)
	raw, _ := json.Marshal(msg)
	var bad map[string]any
	_ = json.Unmarshal(raw, &bad)
	broken := false
	for _, o := range bad["objects"].([]any) {
		obj := o.(map[string]any)
		if obj["kind"] == "document" && obj["id"] == rcID {
			for _, r := range obj["sections"].(map[string]any)["rows"].([]any) {
				r.(map[string]any)["item"] = "01a29000-0000-7000-8000-000000000000"
				broken = true
			}
		}
	}
	if !broken {
		t.Fatalf("xabarda hujjat topilmadi: %s", raw)
	}
	if code, b := exCall(t, "POST", B+"/exchange/Branches/nodes/HQ/import", bad); code < 400 {
		t.Fatalf("buzuq xabar qabul qilindi: %d %v", code, b)
	}
	_, bdoc := exCall(t, "GET", B+"/documents/Receipt/"+rcID, nil)
	if bdoc["header"].(map[string]any)["posted"] != true {
		t.Fatalf("yiqilgan xabardan keyin hujjat ötkazilmagan qoldi: %v", bdoc["header"])
	}
	if got := stockOf(t, br.URL, itemID); got != "5.000" && got != "5" {
		t.Fatalf("yiqilgan xabardan keyin qoldiq: %s", got)
	}

	// Tözatilgan (asl) xabar - qöllanadi.
	exDo(t, "import", "POST", B+"/exchange/Branches/nodes/HQ/import", msg)
	if got := stockOf(t, br.URL, itemID); got != "7.000" && got != "7" {
		t.Fatalf("asl xabardan keyin qoldiq: %s", got)
	}
}
