package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// "Asosida kiritish" (2026-09-26) — demo sxema: Sale, Receipt asosida.
// Javob SAQLANMAGAN ma'lumot: uni odatdagi POST bilan saqlab, o'tkazsa bo'ladi.

func TestSQLite_BasedOn(t *testing.T) { runBasedOn(t, testServerSQLiteDemo(t, fixedNow)) }

func TestIntegration_BasedOn(t *testing.T) { runBasedOn(t, testServerPostgresDemo(t, fixedNow)) }

func runBasedOn(t *testing.T, ts *httptest.Server) {
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	item := func(title, price string) string {
		resp, it := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": title, "unit": unit["id"], "price": price})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("item: %d %v", resp.StatusCode, it)
		}
		return it["id"].(string)
	}
	itemA, itemB := item("A tovar", "100.00"), item("B tovar", "50.00")
	cp := demoCounterparty(t, ts, "Alfa MChJ")

	// Manba: kirim hujjati (ikki qator), o'tkazilgan.
	resp, rec := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt", map[string]any{
		"header": map[string]any{"supplier": cp},
		"sections": map[string]any{"rows": []map[string]any{
			{"item": itemA, "quantity": "5.000", "price": "100.00"},
			{"item": itemB, "quantity": "2.000", "price": "50.00"},
		}},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Receipt: %d %v", resp.StatusCode, rec)
	}
	recID := rec["id"].(string)
	if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt/"+recID+"/post",
		map[string]any{"period": "2026-01-10T10:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("Receipt post: %d %v", resp.StatusCode, body)
	}

	// /metadata: Sale'da based_on: [Receipt] (UI teskari yo'nalishni shundan quradi).
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	var saleMeta map[string]any
	for _, d := range meta["documents"].([]any) {
		if m := d.(map[string]any); m["name"] == "Sale" {
			saleMeta = m
		}
	}
	if bo, _ := saleMeta["based_on"].([]any); len(bo) != 1 || bo[0] != "Receipt" {
		t.Fatalf("Sale.based_on: %v", saleMeta["based_on"])
	}

	// Asosida kiritish: javob to'ldirilgan, LEKIN saqlanmagan.
	resp, filled := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/based-on",
		map[string]any{"source": "Receipt", "source_id": recID})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("based-on: %d %v", resp.StatusCode, filled)
	}
	header := filled["header"].(map[string]any)
	if header["customer"] != cp {
		t.Errorf("kontragent ko'chirilishi kerak: %v", header)
	}
	rows := filled["sections"].(map[string]any)["rows"].([]any)
	if len(rows) != 2 {
		t.Fatalf("ikki qator kutilgandi: %v", rows)
	}
	first := rows[0].(map[string]any)
	if first["item"] != itemA || first["quantity"] != "5" || first["price"] != "100" {
		t.Errorf("birinchi qator: %v", first)
	}
	// Hech narsa saqlanmagan: Sale ro'yxati hamon bo'sh.
	if _, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/documents/Sale", nil); len(list) != 0 {
		t.Errorf("based-on hech narsa saqlamasligi kerak: %v", list)
	}

	// To'ldirilgan ma'lumot bilan haqiqiy hujjat yaratiladi va o'tkaziladi.
	resp, sale := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale", map[string]any{
		"header": header, "sections": filled["sections"],
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Sale: %d %v", resp.StatusCode, sale)
	}
	if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+sale["id"].(string)+"/post",
		map[string]any{"period": "2026-01-11T10:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("Sale post: %d %v", resp.StatusCode, body)
	}

	// Xato holatlari.
	for name, c := range map[string]struct {
		doc    string
		body   map[string]any
		status int
	}{
		"noma'lum manba":      {"Sale", map[string]any{"source": "Expense", "source_id": recID}, http.StatusBadRequest},
		"manba topilmadi":     {"Sale", map[string]any{"source": "Receipt", "source_id": "01a0cf92-0000-7000-8000-0000000000ff"}, http.StatusNotFound},
		"bo'sh so'rov":        {"Sale", map[string]any{}, http.StatusBadRequest},
		"based_on'siz hujjat": {"Receipt", map[string]any{"source": "Sale", "source_id": recID}, http.StatusBadRequest},
		"noma'lum hujjat":     {"Yoq", map[string]any{"source": "Receipt", "source_id": recID}, http.StatusNotFound},
	} {
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+c.doc+"/based-on", c.body)
		if resp.StatusCode != c.status {
			t.Errorf("%s: %d kutilgandi, olingani %d %v", name, c.status, resp.StatusCode, body)
		}
	}
}

// Skript sörovida &Now/&Today server vaqtidan töladi; berilgan qiymat almaşmaydi, boşqa nomlar töldirilmaydi.
func TestScriptQuery_NowParams(t *testing.T) {
	s := &Server{Now: func() time.Time { return time.Date(2026, 3, 12, 10, 30, 5, 0, time.UTC) }}
	given := map[string]interface{}{"Item": "x"}
	got := s.withNowParams("SELECT 1 WHERE a <= &Now AND b >= &Today AND c = &Item AND d < &To AND e = &NowX", given)
	if got["Now"] != "2026-03-12T10:30:05Z" || got["Today"] != "2026-03-12T00:00:00Z" || got["Item"] != "x" || len(got) != 3 {
		t.Errorf("parametrlar: %v", got)
	}
	if len(given) != 1 {
		t.Errorf("çaqiruvçi karta özgardi: %v", given)
	}
	if got := s.withNowParams("&Now", map[string]interface{}{"Now": "2020-01-01T00:00:00Z"}); got["Now"] != "2020-01-01T00:00:00Z" {
		t.Errorf("berilgan qiymat almaşdi: %v", got)
	}
}
