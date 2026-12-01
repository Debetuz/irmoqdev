package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Buxgalteriya demo (2026-09-18) — demo sxemaning O'ZI ustida: Receipt
// Dt 2910 / Kt 6010, Sale Dt 4010 / Kt 9020 provodkalari haqiqiy skriptlar
// orqali yoziladi, ledger balansi va Unpost tekshiriladi. Ikkala backend.

func TestSQLite_AccountingDemo(t *testing.T) { runAccountingDemo(t, testServerSQLiteDemo(t, fixedNow)) }

func TestIntegration_AccountingDemo(t *testing.T) {
	runAccountingDemo(t, testServerPostgresDemo(t, fixedNow))
}

// trimDec — backend'lar shkalani turlicha qaytarishi mumkin ("50000.00" /
// "50000"); solishtirish uchun ortiqcha nollar olib tashlanadi.
func trimDec(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

func runAccountingDemo(t *testing.T, ts *httptest.Server) {
	resp, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("unit: %d %v", resp.StatusCode, unit)
	}
	resp, item := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Daftar", "unit": unit["id"], "price": "6000.00"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("item: %d %v", resp.StatusCode, item)
	}
	itemID := item["id"].(string)
	supplier := demoCounterparty(t, ts, "Ta'minotchi MChJ")
	customer := demoCounterparty(t, ts, "Xaridor MChJ")

	createAndPost := func(doc string, header map[string]any, rows []map[string]any, period string) string {
		t.Helper()
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc, map[string]any{
			"header": header, "sections": map[string]any{"rows": rows},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", doc, resp.StatusCode, body)
		}
		id := body["id"].(string)
		resp, body = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc+"/"+id+"/post", map[string]any{"period": period})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s post: %d %v", doc, resp.StatusCode, body)
		}
		return id
	}
	balances := func() map[string]map[string]any {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodPost, ts.URL+"/api/v1/ledgers/Journal/balances", map[string]any{
			"resources": []string{"amount"},
			"accounts":  []string{"acc_2910", "acc_6010", "acc_4010", "acc_9020"},
		})
		if resp.StatusCode != http.StatusOK || len(rows) != 4 {
			t.Fatalf("ledger balansi: %d %v", resp.StatusCode, rows)
		}
		out := map[string]map[string]any{}
		for _, r := range rows {
			out[r["account"].(string)] = r
		}
		return out
	}
	net := func(b map[string]map[string]any, acc string) string {
		t.Helper()
		if b[acc]["found"] != true {
			return "yo'q"
		}
		n, _ := b[acc]["net"].(map[string]any)
		s, _ := n["amount"].(string)
		return trimDec(s)
	}

	// Kirim: 10 x 5000 = 50000 va 1.5 x 3333.33 = 4999.995 -> 5000.00
	// (skriptdagi .round(2)); jami 55000.
	rcp := createAndPost("Receipt", map[string]any{"supplier": supplier}, []map[string]any{
		{"item": itemID, "quantity": "10", "price": "5000.00"},
		{"item": itemID, "quantity": "1.5", "price": "3333.33"},
	}, "2026-09-01T09:00:00Z")

	resp, entries := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/ledgers/Journal?recorder_id="+rcp, nil)
	if resp.StatusCode != http.StatusOK || len(entries) != 2 {
		t.Fatalf("kirim provodkalari: %d %v", resp.StatusCode, entries)
	}
	amounts := []string{trimDec(entries[0]["amount"].(string)), trimDec(entries[1]["amount"].(string))}
	if !(amounts[0] == "50000" && amounts[1] == "5000") && !(amounts[0] == "5000" && amounts[1] == "50000") {
		t.Errorf("provodka summalari (yaxlitlash bilan): %v", amounts)
	}

	// Sotuv (o'tgan sana — qoldiq nazorati yo'q): 4 x 6000 = 24000.
	sale := createAndPost("Sale", map[string]any{"customer": customer}, []map[string]any{
		{"item": itemID, "quantity": "4", "price": "6000.00"},
	}, "2026-09-02T09:00:00Z")

	b := balances()
	for acc, want := range map[string]string{
		"acc_2910": "55000",  // tovarlar — debet
		"acc_6010": "-55000", // ta'minotchi oldidagi qarz — kredit
		"acc_4010": "24000",  // xaridorning qarzi — debet
		"acc_9020": "-24000", // daromad — kredit
	} {
		if got := net(b, acc); got != want {
			t.Errorf("%s net = %s, %s kutilgandi", acc, got, want)
		}
	}

	// Subconto — provodkada ta'minotchi va tovar saqlangan.
	resp, saleEntries := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/ledgers/Journal?recorder_id="+sale, nil)
	if resp.StatusCode != http.StatusOK || len(saleEntries) != 1 {
		t.Fatalf("sotuv provodkasi: %d %v", resp.StatusCode, saleEntries)
	}
	if !strings.Contains(anyString(saleEntries[0]["subconto_dt"]), customer) {
		t.Errorf("sotuv provodkasida xaridor subconto'si yo'q: %v", saleEntries[0])
	}

	// Sotuvni bekor qilish — 4010/9020 provodkalari yo'qoladi, kirimniki qoladi.
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+sale+"/unpost", nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unpost: %d %v", resp.StatusCode, body)
	}
	b = balances()
	if net(b, "acc_4010") != "yo'q" || net(b, "acc_9020") != "yo'q" {
		t.Errorf("unpost'dan keyin 4010/9020 bo'sh bo'lishi kerak: %v", b)
	}
	if net(b, "acc_2910") != "55000" {
		t.Errorf("kirim provodkasi saqlanishi kerak edi: %v", b["acc_2910"])
	}

	// Hisoblar rejasi — sxemadan: guruh (2900) va barg hisoblar.
	resp, chart := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/Main", nil)
	if resp.StatusCode != http.StatusOK || len(chart) != 8 {
		t.Fatalf("hisoblar rejasi: %d %v", resp.StatusCode, chart)
	}
}

func anyString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}
