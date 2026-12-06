package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// "Синхронизировать всё" (2026-12-07): ma'lumotnomalar, keyin hujjat manbalari - fon ishi, holat so'rovi bilan.

func TestSQLite_OneCSyncAll(t *testing.T) { runOneCSyncAll(t, testServerSQLiteSavdo(t)) }

func TestPostgres_OneCSyncAll(t *testing.T) { runOneCSyncAll(t, testServerPostgresSavdo(t)) }

func runOneCSyncAll(t *testing.T, ts *httptest.Server) {
	data := &fake1CData{rows: map[string][]map[string]any{}}
	one := fake1CSync(t, data)
	base := ts.URL + "/api/v1"
	if code, b := rbacCall(t, "PUT", base+"/onec/sources/buh", "", map[string]any{"url": one.URL + "/Buh"}); code != http.StatusOK {
		t.Fatalf("ulanish: %d %v", code, b)
	}
	code, plan := rbacCall(t, "GET", base+"/onec/sources/buh/sync-plan", "", nil)
	if code != http.StatusOK {
		t.Fatalf("plan: %d %v", code, plan)
	}
	cats := fmt.Sprint(plan["catalogs"])
	if !strings.Contains(cats, "Counterparties") || !strings.Contains(cats, "Items") || strings.Index(cats, "Units") > strings.Index(cats, "Items") {
		t.Errorf("ma'lumotnomalar bog'liqlik tartibida (Units - Items dan oldin): %s", cats)
	}
	bank := "Document_ПоступлениеНаРасчетныйСчет"
	hasBank := false
	for _, x := range plan["documents"].([]any) {
		m := x.(map[string]any)
		data.set(fmt.Sprint(m["object"])) // bo'sh to'plam - 1C da hujjat yo'q
		hasBank = hasBank || (m["document"] == "CashIn" && m["object"] == bank)
	}
	if !hasBank {
		t.Fatalf("rejada CashIn/%s yo'q: %v", bank, plan["documents"])
	}
	for _, e := range []string{"Catalog_КлассификаторЕдиницИзмерения", "Catalog_Номенклатура", "Catalog_Склады", "Catalog_ДоговорыКонтрагентов"} {
		data.set(e)
	}
	data.set("Catalog_Контрагенты",
		el1C(20, "ООО Бухоро Савдо", map[string]any{"IsFolder": false, "ИНН": "200000001", "ПИНФЛ": ""}),
		el1C(21, "ООО Тошкент Электро", map[string]any{"IsFolder": false, "ИНН": "300000002", "ПИНФЛ": ""}))
	doc := func(n int, date string, cp int, sum string) map[string]any {
		return map[string]any{"Ref_Key": g(n), "Number": fmt.Sprintf("0000-%06d", n), "Date": date, "Posted": true, "DeletionMark": false,
			"Контрагент": g(cp), "Контрагент_Type": "StandardODATA.Catalog_Контрагенты", "СуммаДокумента": num(sum), "НазначениеПлатежа": "Оплата"}
	}
	data.set(bank, doc(300, "2026-02-01T15:00:00", 20, "100"), doc(301, "2026-02-15T10:00:00", 21, "50.50"))

	mk := func(cat string, body map[string]any) string {
		code, b := rbacCall(t, "POST", base+"/catalogs/"+cat, "", body)
		if code != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, code, b)
		}
		return fmt.Sprint(b["id"])
	}
	acc := mk("CashAccounts", map[string]any{"title": "Bank", "kind": "bank"})
	flow := mk("CashFlowItems", map[string]any{"title": "Tushum", "kind": "settlements"})

	start := func(body map[string]any) map[string]any {
		t.Helper()
		code, b := rbacCall(t, "POST", base+"/onec/sources/buh/sync-all", "", body)
		if code != http.StatusAccepted {
			t.Fatalf("sync-all: %d %v", code, b)
		}
		deadline := time.Now().Add(20 * time.Second)
		for {
			_, st := rbacCall(t, "GET", base+"/onec/sync-all/"+fmt.Sprint(b["job"]), "", nil)
			if st["state"] != "running" {
				return st
			}
			if time.Now().After(deadline) {
				t.Fatalf("ish tugamadi: %v", st)
			}
			time.Sleep(30 * time.Millisecond)
		}
	}
	bankRep := func(st map[string]any) map[string]any {
		for _, x := range st["documents"].([]any) {
			if m := x.(map[string]any); m["document"] == "CashIn" && m["object"] == bank {
				return m
			}
		}
		t.Fatalf("hisobotda CashIn/bank yo'q: %v", st)
		return nil
	}
	catRep := func(st map[string]any, name string) map[string]any {
		for _, x := range st["catalogs"].([]any) {
			if m := x.(map[string]any); m["catalog"] == name {
				return m
			}
		}
		t.Fatalf("hisobotda Catalog.%s yo'q: %v", name, st)
		return nil
	}
	feb := map[string]any{"from": "2026-02-01", "to": "2026-02-28"}
	with := func(extra map[string]any) map[string]any {
		m := map[string]any{"from": feb["from"], "to": feb["to"]}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}

	// 1) Tekshiruv: hech narsa yozilmaydi; bank hujjatlarida kassa/hisob va modda yo'q.
	st := start(with(map[string]any{"dry_run": true}))
	if st["state"] != "done" || st["step"] != st["steps"] {
		t.Fatalf("dry_run holati: %v", st)
	}
	if c := catRep(st, "Counterparties"); c["read"] != float64(2) || c["created"] != float64(2) {
		t.Errorf("Counterparties: %v", c)
	}
	br := bankRep(st)
	if br["new"] != float64(2) || br["ready"] != float64(0) || br["missing_fields"].(map[string]any)["flow_item"] != float64(2) {
		t.Errorf("bank (dry_run): %v", br)
	}
	if _, cps := rbacCallArr(t, base+"/catalogs/Counterparties?limit=100", ""); len(cps) != 0 {
		t.Fatalf("dry_run yozdi")
	}

	// 2) Haqiqiy: standart qiymatlar shu manba uchun, o'tkazish bilan.
	defs := map[string]any{"CashIn/" + bank: map[string]any{"cash_account": acc, "flow_item": flow}}
	st = start(with(map[string]any{"defaults": defs, "post": true}))
	if st["state"] != "done" {
		t.Fatalf("sync-all: %v", st)
	}
	if c := catRep(st, "Counterparties"); c["created"] != float64(2) {
		t.Errorf("Counterparties: %v", c)
	}
	if br := bankRep(st); br["created"] != float64(2) || br["posted"] != float64(2) || br["errors_count"] != float64(0) {
		t.Errorf("bank: %v", br)
	}
	if _, docs := rbacCallArr(t, base+"/documents/CashIn?limit=100", ""); len(docs) != 2 {
		t.Errorf("CashIn hujjatlari: %v", docs)
	}
	_, bal := rbacCallArr(t, base+"/registers/Cash/balances", "")
	if len(bal) != 1 || !strings.Contains(fmt.Sprint(bal), "150.5") {
		t.Errorf("Cash qoldig'i 150.50: %v", bal)
	}

	// 3) Takror: yangi narsa yo'q.
	st = start(with(map[string]any{"defaults": defs, "post": true}))
	if c := catRep(st, "Counterparties"); c["created"] != float64(0) || c["unchanged"] != float64(2) {
		t.Errorf("takror Counterparties: %v", c)
	}
	if br := bankRep(st); br["created"] != float64(0) || br["existing"] != float64(2) {
		t.Errorf("takror bank: %v", br)
	}

	// 4) Noto'g'ri so'rovlar - ish boshlanmaydi.
	for name, body := range map[string]map[string]any{
		"davrsiz":                 {"dry_run": true},
		"rejada yo'q":             with(map[string]any{"defaults": map[string]any{"Nope": map[string]any{}}}),
		"noto'g'ri maydon":        with(map[string]any{"defaults": map[string]any{"CashIn": map[string]any{"nope": "x"}}}),
		"noma'lum so'rov maydoni": with(map[string]any{"x": 1}),
	} {
		if code, b := rbacCall(t, "POST", base+"/onec/sources/buh/sync-all", "", body); code != http.StatusBadRequest {
			t.Errorf("%s: %d %v", name, code, b)
		}
	}
	if code, _ := rbacCall(t, "POST", base+"/onec/sources/zup/sync-all", "", with(nil)); code != http.StatusNotFound {
		t.Errorf("e'lon qilinmagan ulanish: %d", code)
	}
	if code, _ := rbacCall(t, "GET", base+"/onec/sync-all/nope", "", nil); code != http.StatusNotFound {
		t.Errorf("noma'lum ish: %d", code)
	}
}
