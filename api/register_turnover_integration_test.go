package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// GET /registers/{name}/turnover — registr "qoldiq va aylanmalar" (1C: ОстаткиИОбороты,
// 2026-09-19), demo sxema (Stock jamlanmasi yoqilgan), ikkala backend.

func TestSQLite_RegisterTurnover(t *testing.T) {
	runRegisterTurnover(t, testServerSQLiteDemo(t, fixedNow))
}

func TestIntegration_RegisterTurnover(t *testing.T) {
	runRegisterTurnover(t, testServerPostgresDemo(t, fixedNow))
}

func runRegisterTurnover(t *testing.T, ts *httptest.Server) {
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
	post("Sale", map[string]any{"customer": customer}, b, "5", "2026-09-02T09:00:00Z")

	type quad struct{ open, in, out, closing string }
	get := func(q string) (int, map[string]quad) {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock/turnover"+q, nil)
		out := map[string]quad{}
		if resp.StatusCode != http.StatusOK {
			return resp.StatusCode, out
		}
		for _, r := range rows {
			key := r["key"].(map[string]any)["item"].(string)
			f := func(part string) string { return trimDec(r[part].(map[string]any)["quantity"].(string)) }
			out[key] = quad{f("opening"), f("receipt"), f("expense"), f("closing")}
		}
		return resp.StatusCode, out
	}

	// Butun sentabr: C sentabrda harakatsiz — natijada yo'q.
	code, got := get("?from=2026-09-01T00:00:00Z&to=2026-09-30T23:59:59Z")
	if code != http.StatusOK || len(got) != 2 {
		t.Fatalf("sentabr: %d %v", code, got)
	}
	if got[a] != (quad{"0", "10", "4", "6"}) || got[b] != (quad{"0", "5", "5", "0"}) {
		t.Errorf("sentabr: A=%v B=%v, kutilgan A={0 10 4 6} B={0 5 5 0}", got[a], got[b])
	}
	// Davr 2-sentabrdan: kirim endi boshlang'ich qoldiqda.
	_, got = get("?from=2026-09-02T00:00:00Z&to=2026-09-30T23:59:59Z")
	if got[a] != (quad{"10", "0", "4", "6"}) || got[b] != (quad{"5", "0", "5", "0"}) {
		t.Errorf("2-sentabrdan: A=%v B=%v", got[a], got[b])
	}
	// Davrdan keyingi: hammasi boshlang'ich qoldiqda; hide_zero nol qoldiqli B ni yashiradi.
	_, got = get("?from=2026-10-15T00:00:00Z&hide_zero=true")
	if len(got) != 2 || got[a] != (quad{"6", "0", "0", "6"}) || got[c] != (quad{"2", "0", "0", "2"}) {
		t.Errorf("davrdan keyin, hide_zero: %v (A=6, C=2 qolishi, B yashirilishi kerak)", got)
	}
	// Butun tarix (from/to yo'q): hammasi davr ichida.
	_, got = get("")
	if len(got) != 3 || got[c] != (quad{"0", "2", "0", "2"}) || got[a] != (quad{"0", "10", "4", "6"}) {
		t.Errorf("hammasi: %v", got)
	}
	// Filtr va sahifalash.
	if _, got = get("?item=" + c); len(got) != 1 || got[c].closing != "2" {
		t.Errorf("filtr: %v", got)
	}
	if _, got = get("?limit=1&offset=1"); len(got) != 1 {
		t.Errorf("limit/offset: %v", got)
	}
	// Xatolar.
	for _, q := range []string{"?from=2026-09-30T00:00:00Z&to=2026-09-01T00:00:00Z", "?from=kecha", "?limit=-1", "?nomalum=1", "?resources=yoq"} {
		if code, _ := get(q); code != http.StatusBadRequest {
			t.Errorf("%s: %d, kutilgan 400", q, code)
		}
	}
	if resp, _ := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Yoq/turnover", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("noma'lum registr: %d, kutilgan 404", resp.StatusCode)
	}

	// Davr bo'yicha bo'lish (period-turnover): Обороты(..., Периодичность).
	type trio struct{ in, out, net string }
	period := func(q string) (int, map[string]trio, []map[string]any) {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock/period-turnover"+q, nil)
		out := map[string]trio{}
		if resp.StatusCode != http.StatusOK {
			return resp.StatusCode, out, nil
		}
		for _, r := range rows {
			f := func(part string) string { return trimDec(r[part].(map[string]any)["quantity"].(string)) }
			k := r["period"].(string)
			if key, _ := r["key"].(map[string]any); key["item"] != nil {
				k += "|" + key["item"].(string)
			}
			out[k] = trio{f("receipt"), f("expense"), f("turnover")}
		}
		return resp.StatusCode, out, rows
	}
	if code, got, _ := period("?period=month"); code != http.StatusOK || len(got) != 2 ||
		got["2026-09"] != (trio{"15", "9", "6"}) || got["2026-10"] != (trio{"2", "0", "2"}) {
		t.Errorf("oy: %d %v", code, got)
	}
	if _, got, _ := period("?period=quarter"); got["2026-Q3"] != (trio{"15", "9", "6"}) || got["2026-Q4"] != (trio{"2", "0", "2"}) {
		t.Errorf("chorak: %v", got)
	}
	// 2026-09-01 — seshanba: hafta boshi dushanba 2026-08-31 (sentabr harakatlari bir haftada).
	if _, got, _ := period("?period=week&to=2026-09-30T23:59:59Z"); len(got) != 1 || got["2026-08-31"] != (trio{"15", "9", "6"}) {
		t.Errorf("hafta: %v", got)
	}
	if _, got, _ := period("?period=year"); got["2026"] != (trio{"17", "9", "8"}) {
		t.Errorf("yil: %v", got)
	}
	if _, got, _ := period("?period=day&by=item&item=" + a); len(got) != 2 || got["2026-09-01|"+a] != (trio{"10", "0", "10"}) || got["2026-09-02|"+a] != (trio{"0", "4", "-4"}) {
		t.Errorf("kun, tovar kesimida, filtr: %v", got)
	}
	code, _, rows := period("?period=recorder")
	if code != http.StatusOK || len(rows) != 5 || rows[0]["recorder_type"] == nil || rows[0]["recorder_type"] == "" {
		t.Errorf("hujjat bo'yicha: %d %v", code, rows)
	}
	// balances=true: har davr uchun boshlang'ich/oxirgi qoldiq. Sentabr: A kirim 10 (9/1), chiqim 4 (9/2); B 5/5; C oktabrda.
	resp, brows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock/period-turnover?period=day&by=item&balances=true&item="+a, nil)
	if resp.StatusCode != http.StatusOK || len(brows) != 2 {
		t.Fatalf("balances=true: %d %v", resp.StatusCode, brows)
	}
	q := func(r map[string]any, part string) string {
		return trimDec(r[part].(map[string]any)["quantity"].(string))
	}
	if q(brows[0], "opening") != "0" || q(brows[0], "closing") != "10" || q(brows[1], "opening") != "10" || q(brows[1], "closing") != "6" {
		t.Errorf("kunlik qoldiqlar: %v", brows)
	}
	resp, brows = doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock/period-turnover?period=month&balances=true&from=2026-09-15T00:00:00Z", nil)
	if resp.StatusCode != http.StatusOK || len(brows) != 1 || brows[0]["period"] != "2026-10" || q(brows[0], "opening") != "6" || q(brows[0], "closing") != "8" {
		t.Errorf("oy, from oraliq boshida: %d %v", resp.StatusCode, brows)
	}
	// fill=true: harakatsiz davrlar ham. A tovar: kun oralig'i 09-01..09-04 — 09-03, 09-04 harakatsiz, qoldiq 6 ko'chiriladi.
	resp, frows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock/period-turnover?period=day&by=item&item="+a+"&balances=true&fill=true&from=2026-09-01T00:00:00Z&to=2026-09-04T23:59:59Z", nil)
	if resp.StatusCode != http.StatusOK || len(frows) != 4 {
		t.Fatalf("fill=true: %d %v", resp.StatusCode, frows)
	}
	if frows[2]["period"] != "2026-09-03" || frows[3]["period"] != "2026-09-04" || trimDec(frows[3]["opening"].(map[string]any)["quantity"].(string)) != "6" || trimDec(frows[3]["closing"].(map[string]any)["quantity"].(string)) != "6" || trimDec(frows[3]["receipt"].(map[string]any)["quantity"].(string)) != "0" {
		t.Errorf("harakatsiz davrlar: %v", frows[2:])
	}
	for _, q := range []string{"", "?period=soat", "?period=month&by=yoq", "?period=month&from=2026-09-30T00:00:00Z&to=2026-09-01T00:00:00Z", "?period=month&nomalum=1", "?period=recorder&balances=true", "?period=recorder&fill=true", "?period=day&fill=x", "?period=month&balances=x"} {
		if code, _, _ := period(q); code != http.StatusBadRequest {
			t.Errorf("period-turnover%s: %d, kutilgan 400", q, code)
		}
	}
	if code, _ := get("?period=month"); code != http.StatusBadRequest {
		t.Errorf("/turnover?period: %d, kutilgan 400", code)
	}
}
