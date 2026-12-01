package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// GET /registers/{name}/balances — sahifalanadigan "barcha qoldiqlar" (2026-09-19),
// demo sxema, ikkala backend.

func TestSQLite_ListBalances(t *testing.T) { runListBalances(t, testServerSQLiteDemo(t, fixedNow)) }

func TestIntegration_ListBalances(t *testing.T) {
	runListBalances(t, testServerPostgresDemo(t, fixedNow))
}

func runListBalances(t *testing.T, ts *httptest.Server) {
	resp, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("unit: %d %v", resp.StatusCode, unit)
	}
	newItem := func(title string) string {
		resp, it := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": title, "unit": unit["id"], "price": "1000.00"})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("item: %d %v", resp.StatusCode, it)
		}
		return it["id"].(string)
	}
	a, b, c := newItem("A"), newItem("B"), newItem("C")
	supplier := demoCounterparty(t, ts, "Yetkazuvchi")
	customer := demoCounterparty(t, ts, "Xaridor")
	post := func(doc string, header map[string]any, item, qty, period string) {
		t.Helper()
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc, map[string]any{
			"header": header, "sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": qty, "price": "1000.00"}}},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", doc, resp.StatusCode, body)
		}
		resp, body = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc+"/"+body["id"].(string)+"/post", map[string]any{"period": period})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s post: %d %v", doc, resp.StatusCode, body)
		}
	}
	post("Receipt", map[string]any{"supplier": supplier}, a, "10", "2026-09-01T09:00:00Z")
	post("Receipt", map[string]any{"supplier": supplier}, b, "5", "2026-09-01T09:00:00Z")
	post("Receipt", map[string]any{"supplier": supplier}, c, "2", "2026-10-01T09:00:00Z")
	post("Sale", map[string]any{"customer": customer}, a, "4", "2026-09-02T09:00:00Z")
	post("Sale", map[string]any{"customer": customer}, b, "5", "2026-09-02T09:00:00Z") // B qoldig'i 0

	get := func(q string) (int, []map[string]any) {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock/balances"+q, nil)
		return resp.StatusCode, rows
	}
	qtyOf := func(rows []map[string]any) map[string]string {
		out := map[string]string{}
		for _, r := range rows {
			key := r["key"].(map[string]any)
			res := r["resources"].(map[string]any)
			out[key["item"].(string)] = trimDec(res["quantity"].(string))
		}
		return out
	}

	code, rows := get("")
	if code != http.StatusOK || len(rows) != 3 {
		t.Fatalf("hammasi: %d %v", code, rows)
	}
	if got := qtyOf(rows); got[a] != "6" || got[b] != "0" || got[c] != "2" {
		t.Errorf("qoldiqlar = %v, kutilgan A=6 B=0 C=2", got)
	}
	if _, rows = get("?hide_zero=true"); len(rows) != 2 {
		t.Errorf("hide_zero: %d qator, kutilgan 2 (B nol)", len(rows))
	}
	if _, rows = get("?item=" + c); len(rows) != 1 || qtyOf(rows)[c] != "2" {
		t.Errorf("filtr item=C: %v", rows)
	}
	if _, rows = get("?as_of=2026-09-15T00:00:00Z"); len(rows) != 2 || qtyOf(rows)[c] != "" {
		t.Errorf("as_of sentyabr: %v (C oktyabrda kirgan, bo'lmasligi kerak)", rows)
	}
	if _, rows = get("?resources=quantity"); len(rows) != 3 {
		t.Errorf("resources=quantity: %d qator", len(rows))
	}
	// Sahifalash: limit=2 + offset=2 = jami 3, kesishmaydi.
	_, p1 := get("?limit=2")
	_, p2 := get("?limit=2&offset=2")
	if len(p1) != 2 || len(p2) != 1 {
		t.Fatalf("sahifalash: %d + %d", len(p1), len(p2))
	}
	seen := map[string]bool{}
	for _, r := range append(p1, p2...) {
		id := r["key"].(map[string]any)["item"].(string)
		if seen[id] {
			t.Errorf("%s ikki sahifada takrorlandi", id)
		}
		seen[id] = true
	}
	// Xatolar.
	for name, q := range map[string]string{
		"noma'lum parametr": "?nosuch=1", "noto'g'ri limit": "?limit=-1", "noto'g'ri sana": "?as_of=kecha",
		"noma'lum resurs": "?resources=zzz", "noto'g'ri hide_zero": "?hide_zero=ha",
	} {
		if code, _ := get(q); code != http.StatusBadRequest {
			t.Errorf("%s: status=%d, kutilgan 400", name, code)
		}
	}
	if resp, _ := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Nope/balances", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("noma'lum registr: %d, kutilgan 404", resp.StatusCode)
	}
}
