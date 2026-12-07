package api

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/textenc"
)

// Ishlovning fayl parametri va natija jadvali (2026-12-08): demo ImportCounterparties - "o'qish" hech narsa
// yozmaydi, qatorlar holati bilan qaytadi; "bajarish" faqat belgilanganlarni yaratadi, xato qator belgilansa ham
// yaratilmaydi.

func TestSQLite_ProcessorResult(t *testing.T) { runProcessorResult(t, testServerSQLiteDemo(t, nil)) }

func TestIntegration_ProcessorResult(t *testing.T) {
	runProcessorResult(t, testServerPostgresDemo(t, nil))
}

func runProcessorResult(t *testing.T, ts *httptest.Server) {
	url := ts.URL + "/api/v1/processors/ImportCounterparties/run"
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Counterparties", map[string]any{"title": "Bor MChJ", "tin": "111"}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("kontragent: %d %v", resp.StatusCode, b)
	}
	// Fayl Windows-1251 da: kirill matni to'g'ri o'qilishi kerak.
	src := "Янги МЧЖ;305123456\r\nBor MChJ;111\r\nQisqa;123\r\n;222\r\nYomon;12a\r\n"
	enc, ok := textenc.EncodeCP1251(src)
	if !ok {
		t.Fatal("1251 ga o'girib bo'lmadi")
	}
	file := map[string]any{"name": "kontragentlar.csv", "data": base64.StdEncoding.EncodeToString(enc)}
	params := map[string]any{"file": file}

	// Natija jadvalisiz so'rov rad etiladi: avval o'qish kerak.
	if resp, b := doJSON(t, http.MethodPost, url, map[string]any{"params": params}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("selected'siz bajarish 400 bo'lishi kerak: %d %v", resp.StatusCode, b)
	}

	// 1) O'qish.
	resp, out := doJSON(t, http.MethodPost, url, map[string]any{"params": params, "mode": "preview"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("preview: %d %v", resp.StatusCode, out)
	}
	rows, _ := out["rows"].([]any)
	if len(rows) != 5 {
		t.Fatalf("5 qator kutilgan: %v", out)
	}
	want := []struct {
		key, status, title string
		mark               bool
	}{
		{"1", "new", "Янги МЧЖ", true}, {"2", "exists", "Bor MChJ", false}, {"3", "attention", "Qisqa", true},
		{"4", "error", "", false}, {"5", "error", "Yomon", false},
	}
	for i, w := range want {
		r := rows[i].(map[string]any)
		f, _ := r["fields"].(map[string]any)
		if r["key"] != w.key || r["status"] != w.status || r["mark"] != w.mark || f["title"] != w.title {
			t.Errorf("qator %d: %v, kutilgan %+v", i, r, w)
		}
	}
	if log, _ := out["log"].([]any); len(log) != 1 || !strings.Contains(log[0].(string), "windows-1251") {
		t.Errorf("log: %v", out["log"])
	}
	if _, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Counterparties", nil); len(list) != 1 {
		t.Fatalf("o'qish hech narsa yozmasligi kerak: %v", list)
	}

	// 2) Bajarish: 1 va 3 belgilangan, 5 (xato) ham yuborilgan - u yaratilmaydi.
	resp, out = doJSON(t, http.MethodPost, url, map[string]any{"params": params, "selected": []string{"1", "3", "5"}})
	if resp.StatusCode != http.StatusOK || out["created"] != float64(2) {
		t.Fatalf("bajarish: %d %v", resp.StatusCode, out)
	}
	_, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Counterparties", nil)
	titles := map[string]bool{}
	for _, x := range list {
		titles[x["title"].(string)] = true
	}
	if len(list) != 3 || !titles["Янги МЧЖ"] || !titles["Qisqa"] || titles["Yomon"] {
		t.Errorf("kontragentlar: %v", list)
	}

	// Xato so'rovlar.
	for name, body := range map[string]map[string]any{
		"bo'sh selected":      {"params": params, "selected": []string{}},
		"noto'g'ri mode":      {"params": params, "mode": "apply"},
		"mode va selected":    {"params": params, "mode": "preview", "selected": []string{"1"}},
		"fayl base64 emas":    {"params": map[string]any{"file": map[string]any{"name": "x", "data": "@@@"}}, "mode": "preview"},
		"fayl obyekt emas":    {"params": map[string]any{"file": "matn"}, "mode": "preview"},
		"fayl data'siz":       {"params": map[string]any{"file": map[string]any{"name": "x"}}, "mode": "preview"},
		"parametr berilmagan": {"params": map[string]any{}, "mode": "preview"},
	} {
		if resp, b := doJSON(t, http.MethodPost, url, body); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: 400 kutilgan, %d %v", name, resp.StatusCode, b)
		}
	}
	// Natija jadvalisiz ishlovga mode/selected berilmaydi.
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/processors/BulkItems/run", map[string]any{"params": map[string]any{}, "mode": "preview"}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("BulkItems mode: %d %v", resp.StatusCode, b)
	}

	// /metadata: fayl parametri va natija ustunlari.
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	for _, x := range meta["processors"].([]any) {
		p := x.(map[string]any)
		if p["name"] != "ImportCounterparties" {
			continue
		}
		f := p["fields"].([]any)[0].(map[string]any)
		if f["format"] != "file" || len(p["result"].([]any)) != 2 {
			t.Errorf("metadata: %v", p)
		}
	}
}
