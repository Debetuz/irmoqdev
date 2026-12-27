package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// waitDebug - holat versiyasi since dan katta bo'lguncha kutadi.
func waitDebug(t *testing.T, ts *httptest.Server, sid string, since int) map[string]any {
	t.Helper()
	resp, st := doJSON(t, http.MethodGet, fmt.Sprintf("%s/api/v1/configurator/debug/%s?since=%d", ts.URL, sid, since), nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("holat: %d %v", resp.StatusCode, st)
	}
	return st
}

func ver(st map[string]any) int { return int(st["version"].(float64)) }

// B53: hujjat o'tkazish skriptini qadamlab bajarish; bazaga hech narsa yozilmaydi.
func TestDebugger_DocumentScript(t *testing.T) {
	ts := testServerSQLiteDemo(t, fixedNow)
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	_, item := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Daftar", "unit": unit["id"], "price": "5000.00"})
	cp := demoCounterparty(t, ts, "Kontragent")
	resp, doc := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt", map[string]any{
		"header": map[string]any{"supplier": cp},
		"sections": map[string]any{"rows": []map[string]any{
			{"item": item["id"], "quantity": "2", "price": "1500.50"},
			{"item": item["id"], "quantity": "3", "price": "10.00"},
		}},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("hujjat: %d %v", resp.StatusCode, doc)
	}
	docID := doc["id"].(string)
	base := ts.URL + "/api/v1/configurator/debug"

	// Skript matni (to'xtash nuqtasini qöyiş uçun).
	if resp, src := doJSON(t, http.MethodGet, base+"/source?kind=document&name=Receipt", nil); resp.StatusCode != http.StatusOK || !strings.Contains(src["source"].(string), "movements.Stock") {
		t.Fatalf("source: %d %v", resp.StatusCode, src)
	}
	if resp, _ := doJSON(t, http.MethodGet, base+"/source?kind=processor&name=Yoq", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("yöq işlov: %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodGet, base+"/source?kind=report&name=Receipt", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("begona tur: %d", resp.StatusCode)
	}
	// Shartli to'xtash nuqtasi: 8-qator (movements.Stock.add), faqat ikkinchi qatorda (qty == 3).
	resp, start := doJSON(t, http.MethodPost, base, map[string]any{
		"kind": "document", "name": "Receipt", "id": docID,
		"breakpoints": []map[string]any{{"line": 8, "condition": `qty == decimal("3")`}},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("start: %d %v", resp.StatusCode, start)
	}
	sid := start["id"].(string)
	st := waitDebug(t, ts, sid, 0)
	for st["status"] == "running" {
		st = waitDebug(t, ts, sid, ver(st))
	}
	if st["status"] != "paused" || st["line"] != float64(8) {
		t.Fatalf("shartli to'xtash kutilgan edi: %v", st)
	}
	resp, ev := doJSON(t, http.MethodPost, base+"/"+sid+"/eval", map[string]any{"expr": `qty * decimal(row.price)`})
	if resp.StatusCode != http.StatusOK || ev["value"] != "30" {
		t.Fatalf("eval: %d %v", resp.StatusCode, ev)
	}
	if resp, bad := doJSON(t, http.MethodPost, base+"/"+sid+"/eval", map[string]any{"expr": `nomalum +`}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("noto'g'ri ifoda: %d %v", resp.StatusCode, bad)
	}

	// Qadam: keyingi bayonot (9-qator, entries.Journal.add).
	resp, _ = doJSON(t, http.MethodPost, base+"/"+sid+"/command", map[string]any{"op": "step"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("step: %d", resp.StatusCode)
	}
	st = waitDebug(t, ts, sid, ver(st))
	for st["status"] == "running" {
		st = waitDebug(t, ts, sid, ver(st))
	}
	if st["status"] != "paused" || st["line"] != float64(9) {
		t.Fatalf("qadamdan keyin 9-qator kutilgan edi: %v", st)
	}

	// Davom etish - oxirigacha; natijada 2 harakat va 2 provodka.
	doJSON(t, http.MethodPost, base+"/"+sid+"/command", map[string]any{"op": "continue"})
	for st["status"] == "paused" || st["status"] == "running" {
		st = waitDebug(t, ts, sid, ver(st))
	}
	if st["status"] != "done" {
		t.Fatalf("tugash kutilgan edi: %v", st)
	}
	res := st["result"].(map[string]any)
	if len(res["movements"].([]any)) != 2 || len(res["entries"].([]any)) != 2 {
		t.Fatalf("natija: %v", res)
	}
	// Bazaga hech narsa yozilmagan, hujjat o'tkazilmagan.
	_, moves := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock", nil)
	if len(moves) != 0 {
		t.Fatalf("otladka bazaga yozdi: %v", moves)
	}
	_, d := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Receipt/"+docID, nil)
	if d["header"].(map[string]any)["posted"] != false {
		t.Fatalf("hujjat o'tkazilgan bo'lib qoldi: %v", d)
	}
	// Tugagan sessiyaga buyruq - 409.
	if resp, _ := doJSON(t, http.MethodPost, base+"/"+sid+"/command", map[string]any{"op": "step"}); resp.StatusCode != http.StatusConflict {
		t.Fatalf("tugagan sessiya: %d", resp.StatusCode)
	}

	// To'xtatish: boshidan to'xtab, "stop".
	_, start = doJSON(t, http.MethodPost, base, map[string]any{"kind": "document", "name": "Receipt", "id": docID, "stop_on_entry": true})
	sid = start["id"].(string)
	st = waitDebug(t, ts, sid, 0)
	for st["status"] == "running" {
		st = waitDebug(t, ts, sid, ver(st))
	}
	if st["status"] != "paused" {
		t.Fatalf("boshida to'xtash: %v", st)
	}
	doJSON(t, http.MethodPost, base+"/"+sid+"/command", map[string]any{"op": "stop"})
	for st["status"] == "paused" || st["status"] == "running" {
		st = waitDebug(t, ts, sid, ver(st))
	}
	if st["status"] != "stopped" {
		t.Fatalf("to'xtatilgan holat kutilgan edi: %v", st)
	}

	// Xatolar: noma'lum tur, noma'lum hujjat, noma'lum sessiya.
	if resp, _ := doJSON(t, http.MethodPost, base, map[string]any{"kind": "x", "name": "Receipt"}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("noma'lum tur: %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodPost, base, map[string]any{"kind": "document", "name": "Receipt", "id": "00000000-0000-0000-0000-000000000000"}); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("noma'lum hujjat: %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodGet, base+"/nope", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("noma'lum sessiya: %d", resp.StatusCode)
	}
}

// Ishlov: elementlar yaratilmaydi, faqat natijada ko'rinadi; skript xatosi "error" holati.
func TestDebugger_Processor(t *testing.T) {
	ts := testServerSQLiteDemo(t, fixedNow)
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	base := ts.URL + "/api/v1/configurator/debug"
	run := func(count int) map[string]any {
		resp, start := doJSON(t, http.MethodPost, base, map[string]any{"kind": "processor", "name": "BulkItems",
			"params": map[string]any{"unit": unit["id"], "prefix": "T", "count": count, "price": "10.00"}})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("start: %d %v", resp.StatusCode, start)
		}
		sid := start["id"].(string)
		st := waitDebug(t, ts, sid, 0)
		for st["status"] == "running" {
			st = waitDebug(t, ts, sid, ver(st))
		}
		return st
	}
	st := run(3)
	if st["status"] != "done" || len(st["result"].(map[string]any)["creates"].([]any)) != 3 {
		t.Fatalf("ishlov natijasi: %v", st)
	}
	_, items := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items", nil)
	if len(items) != 0 {
		t.Fatalf("otladka elementlarni yaratdi: %v", items)
	}
	if st := run(0); st["status"] != "error" {
		t.Fatalf("reject xatosi kutilgan edi: %v", st)
	}
}
