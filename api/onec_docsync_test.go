package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 1C hujjatlarini ommaviy sinxronlash (5-bosqich) - sun'iy OData va Savdo konfiguratsiyasi (ikkala backend).

func TestSQLite_OneCDocSync(t *testing.T) { runOneCDocSync(t, testServerSQLiteSavdo(t)) }

func TestPostgres_OneCDocSync(t *testing.T) { runOneCDocSync(t, testServerPostgresSavdo(t)) }

func runOneCDocSync(t *testing.T, ts *httptest.Server) {
	data := &fake1CData{rows: map[string][]map[string]any{}}
	one := fake1CSync(t, data)
	base := ts.URL + "/api/v1"
	if code, b := rbacCall(t, "PUT", base+"/onec/sources/buh", "", map[string]any{"url": one.URL + "/Buh"}); code != http.StatusOK {
		t.Fatalf("ulanish: %d %v", code, b)
	}
	bank := "Document_ПоступлениеНаРасчетныйСчет"
	data.set("Catalog_Контрагенты",
		el1C(20, "ООО Бухоро Савдо", map[string]any{"IsFolder": false, "ИНН": "200000001", "ПИНФЛ": ""}),
		el1C(21, "ООО Тошкент Электро", map[string]any{"IsFolder": false, "ИНН": "300000002", "ПИНФЛ": ""}))
	doc := func(n int, date string, posted bool, cp int, sum string) map[string]any {
		return map[string]any{"Ref_Key": g(n), "Number": fmt.Sprintf("0000-%06d", n), "Date": date, "Posted": posted, "DeletionMark": false,
			"Контрагент": g(cp), "Контрагент_Type": "StandardODATA.Catalog_Контрагенты", "СуммаДокумента": num(sum), "НазначениеПлатежа": fmt.Sprint("Оплата ", n)}
	}
	data.set(bank,
		doc(300, "2026-02-01T15:00:00", true, 20, "300000000"),
		doc(301, "2026-02-15T10:00:00", true, 21, "1500000.50"),
		doc(302, "2026-02-20T11:00:00", true, 20, "-5"),         // o'tkazishda skript rad etadi - qoralama qoladi
		doc(303, "2026-02-21T11:00:00", false, 20, "7"),         // 1C'da o'tkazilmagan - e'lon filtri
		doc(304, "2026-03-05T09:00:00", true, 20, "1000000.00"), // davrdan tashqari
	)
	count := func(path string) int {
		_, arr := rbacCallArr(t, base+"/"+path, "")
		return len(arr)
	}
	mk := func(cat string, body map[string]any) string {
		code, b := rbacCall(t, "POST", base+"/catalogs/"+cat, "", body)
		if code != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, code, b)
		}
		return fmt.Sprint(b["id"])
	}
	bankAcc := mk("CashAccounts", map[string]any{"title": "Hisob raqam", "kind": "bank"})
	flow := mk("CashFlowItems", map[string]any{"title": "Xaridordan tushum", "kind": "settlements"})

	url := base + "/documents/CashIn/onec-sync"
	call := func(body map[string]any) (int, map[string]any) {
		t.Helper()
		body["onec"], body["object"] = "buh", bank
		return rbacCall(t, "POST", url, "", body)
	}
	feb := map[string]any{"from": "2026-02-01", "to": "2026-02-28"}
	with := func(extra map[string]any) map[string]any {
		m := map[string]any{}
		for k, v := range feb {
			m[k] = v
		}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}

	// 1) Tekshiruv standart qiymatlarsiz: skript kassa/hisob va moddani to'ldirmaydi - hammasi xato, hech narsa yozilmaydi.
	code, b := call(with(map[string]any{"dry_run": true}))
	if code != http.StatusOK {
		t.Fatalf("dry_run: %d %v", code, b)
	}
	mf := b["missing_fields"].(map[string]any)
	if fmt.Sprint(b["read"], b["new"], b["existing"], b["ready"], b["errors_count"]) != "3 3 0 0 3" || mf["flow_item"] != float64(3) || mf["cash_account"] != float64(3) {
		t.Fatalf("dry_run hisobot: %v", b)
	}
	if ce := b["create_elements"].(map[string]any); ce["Counterparties"] != float64(2) {
		t.Errorf("yaratiladigan kontragentlar 2 ta (bir xil element bir marta): %v", ce)
	}
	if !strings.Contains(fmt.Sprint(b["errors"]), "flow_item") {
		t.Errorf("xato matnida maydon nomi yo'q: %v", b["errors"])
	}
	if count("catalogs/Counterparties?limit=100") != 0 || count("documents/CashIn?limit=100") != 0 {
		t.Fatalf("dry_run yozdi")
	}

	// 2) Standart qiymatlar bilan tekshiruv - hammasi tayyor.
	defs := map[string]any{"cash_account": bankAcc, "flow_item": flow}
	code, b = call(with(map[string]any{"dry_run": true, "defaults": defs}))
	if code != http.StatusOK || fmt.Sprint(b["ready"], b["errors_count"]) != "3 0" {
		t.Fatalf("dry_run defaults bilan: %d %v", code, b)
	}

	// 3) Sinxronlash va o'tkazish: 3 ta yaratiladi, manfiy summali hujjat qoralama qoladi.
	code, b = call(with(map[string]any{"defaults": defs, "post": true}))
	if code != http.StatusOK {
		t.Fatalf("sync: %d %v", code, b)
	}
	if fmt.Sprint(b["created"], b["posted"], b["errors_count"]) != "3 2 0" {
		t.Fatalf("sync hisobot: %v", b)
	}
	postErr := 0
	for _, x := range b["documents"].([]any) {
		m := x.(map[string]any)
		if m["post_error"] != nil {
			postErr++
			if m["key"] != g(302) || m["posted"] != false {
				t.Errorf("o'tkazilmagan hujjat: %v", m)
			}
		}
	}
	if postErr != 1 {
		t.Errorf("post_error 1 ta kutilgandi: %v", b["documents"])
	}
	if count("catalogs/Counterparties?limit=100") != 2 {
		t.Errorf("kontragentlar yaratilmadi")
	}
	_, docs := rbacCallArr(t, base+"/documents/CashIn?limit=100", "")
	if len(docs) != 3 {
		t.Fatalf("hujjatlar: %v", docs)
	}
	for _, x := range docs {
		m := x.(map[string]any)
		if m["onec_id"] == g(301) && (m["posted"] != true || m["amount"] != "1500000.50" || m["cash_account"] != bankAcc || !strings.HasPrefix(fmt.Sprint(m["date"]), "2026-02-15T10:00:00")) {
			t.Errorf("301-hujjat: %v", m)
		}
	}
	_, bal := rbacCallArr(t, base+"/registers/Cash/balances", "")
	if len(bal) != 1 || !strings.Contains(fmt.Sprint(bal), "301500000.5") {
		t.Errorf("Cash qoldig'i (300 000 000 + 1 500 000.50): %v", bal)
	}

	// 4) Takror: avval olinganlar qayta yaratilmaydi.
	code, b = call(with(map[string]any{"defaults": defs, "post": true}))
	if code != http.StatusOK || fmt.Sprint(b["read"], b["new"], b["existing"], b["created"]) != "3 0 3 0" {
		t.Fatalf("takror: %d %v", code, b)
	}
	if count("documents/CashIn?limit=100") != 3 {
		t.Errorf("takror hujjat yaratdi")
	}

	// 5) Noto'g'ri so'rovlar.
	for name, body := range map[string]map[string]any{
		"davrsiz":           {"dry_run": true},
		"to < from":         {"from": "2026-03-01", "to": "2026-02-01"},
		"noma'lum default":  with(map[string]any{"defaults": map[string]any{"nope": "x"}}),
		"1C kaliti default": with(map[string]any{"defaults": map[string]any{"onec_id": g(1)}}),
		"noto'g'ri tur":     with(map[string]any{"defaults": map[string]any{"amount": 5}}),
		"noma'lum maydon":   with(map[string]any{"x": 1}),
	} {
		if code, b := call(body); code != http.StatusBadRequest {
			t.Errorf("%s: %d %v", name, code, b)
		}
	}
	if code, _ := rbacCall(t, "POST", url, "", map[string]any{"onec": "buh", "object": "Document_Нет", "from": "2026-02-01", "to": "2026-02-28"}); code != http.StatusBadRequest {
		t.Errorf("e'lon qilinmagan obyekt: %d", code)
	}
}
