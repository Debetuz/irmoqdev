package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Fon ishlovi (2026-12-07): `background: true` - 202 {job}, holat /background/{id}, progress(...), bekor qilish,
// natija yozilishi; bekor qilingan ishda hech narsa yozilmaydi.

func backgroundOpeningStock(s *Server) {
	p, _ := s.reg().Processor("OpeningStock")
	p.Background = true
	p.TengoScript = `progress(0, 3, "boshlandi")
item := catalogs.Items.add({title: params.item, unit: params.unit, price: decimal(params.price)})
progress(2, 3, "element")
log("tayyor")`
}

func endlessProcessor(s *Server) {
	p, _ := s.reg().Processor("OpeningStock")
	p.Background = true
	p.TengoScript = `catalogs.Items.add({title: params.item, unit: params.unit, price: decimal(params.price)})
for i := 0; true; i++ { if i % 100000 == 0 { progress(i, 0, "aylanmoqda") } }`
}

func TestSQLite_BackgroundProcessor(t *testing.T) {
	runBackgroundProcessor(t, testServerSQLiteDemoWith(t, nil, backgroundOpeningStock))
	runBackgroundCancel(t, testServerSQLiteDemoWith(t, nil, endlessProcessor))
}

func TestIntegration_BackgroundProcessor(t *testing.T) {
	runBackgroundProcessor(t, testServerPostgresDemoWith(t, nil, backgroundOpeningStock))
	runBackgroundCancel(t, testServerPostgresDemoWith(t, nil, endlessProcessor))
}

func bgParams(t *testing.T, ts *httptest.Server) map[string]any {
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	return map[string]any{"params": map[string]any{"unit": unit["id"], "supplier": "T", "item": "Qalam", "quantity": "1", "price": "1.00", "sell": "0"}}
}

// waitJob — ish holatini kutadi (running bo'lmaguncha yoki shart bajarilguncha).
func waitJob(t *testing.T, ts *httptest.Server, id string, until func(map[string]any) bool) map[string]any {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		resp, j := doJSON(t, http.MethodGet, ts.URL+"/api/v1/background/"+id, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET job: %d %v", resp.StatusCode, j)
		}
		if until(j) {
			return j
		}
		if time.Now().After(deadline) {
			t.Fatalf("ish kutilgan holatga kelmadi: %v", j)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func runBackgroundProcessor(t *testing.T, ts *httptest.Server) {
	url := ts.URL + "/api/v1/processors/OpeningStock/run"
	// Parametr yetishmasa - darhol 400, ish yaratilmaydi.
	if resp, out := doJSON(t, http.MethodPost, url, map[string]any{"params": map[string]any{}}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("parametrsiz: %d %v", resp.StatusCode, out)
	}
	resp, out := doJSON(t, http.MethodPost, url, bgParams(t, ts))
	if resp.StatusCode != http.StatusAccepted || out["job"] == nil {
		t.Fatalf("run: %d %v", resp.StatusCode, out)
	}
	id := out["job"].(string)
	j := waitJob(t, ts, id, func(j map[string]any) bool { return j["state"] != "running" })
	if j["state"] != "done" || j["kind"] != "processor" || j["object"] != "OpeningStock" {
		t.Fatalf("ish: %v", j)
	}
	if j["done"] != float64(3) || j["total"] != float64(3) || j["message"] != "element" {
		t.Errorf("progress: %v", j)
	}
	res, _ := j["result"].(map[string]any)
	if res["created"] != float64(1) {
		t.Errorf("natija: %v", res)
	}
	if log, _ := res["log"].([]any); len(log) != 1 || log[0] != "tayyor" {
		t.Errorf("log: %v", res["log"])
	}
	if _, items := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items", nil); len(items) != 1 {
		t.Errorf("element yozilishi kerak: %v", items)
	}
	_, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/background", nil)
	if len(list) != 1 {
		t.Errorf("ro'yxat: %v", list)
	}
	// Tugagan ishni bekor qilib bo'lmaydi.
	if resp, out := doJSON(t, http.MethodPost, ts.URL+"/api/v1/background/"+id+"/cancel", map[string]any{}); resp.StatusCode != http.StatusConflict || out["code"] != "job_finished" {
		t.Errorf("tugagan ishni bekor qilish: %d %v", resp.StatusCode, out)
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/background/yoq", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("yo'q ish: %d", resp.StatusCode)
	}
}

func runBackgroundCancel(t *testing.T, ts *httptest.Server) {
	resp, out := doJSON(t, http.MethodPost, ts.URL+"/api/v1/processors/OpeningStock/run", bgParams(t, ts))
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("run: %d %v", resp.StatusCode, out)
	}
	id := out["job"].(string)
	waitJob(t, ts, id, func(j map[string]any) bool { return j["message"] == "aylanmoqda" })
	if resp, out := doJSON(t, http.MethodPost, ts.URL+"/api/v1/background/"+id+"/cancel", map[string]any{}); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("cancel: %d %v", resp.StatusCode, out)
	}
	j := waitJob(t, ts, id, func(j map[string]any) bool { return j["state"] != "running" })
	if j["state"] != "canceled" {
		t.Fatalf("bekor qilingan ish: %v", j)
	}
	if _, items := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items", nil); len(items) != 0 {
		t.Errorf("bekor qilingan ishda element yozilmasligi kerak: %v", items)
	}
}

// Konfigurator: ishlovning "Прочее" vkladkasi background/timeout ni yozadi; noto'g'ri timeout - 400, fayl o'zgarmaydi.
func TestConfiguratorObject_ProcessorBackground(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	url := ts.URL + "/api/v1/configurator/object/processor/OpeningStock"
	resp, b := doJSON(t, http.MethodPut, url, map[string]any{"set": map[string]any{"background": true, "timeout": "30m"}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, b)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "processors", "opening_stock.yaml"))
	if !strings.Contains(string(raw), "background: true") || !strings.Contains(string(raw), "timeout: 30m") {
		t.Fatalf("fayl:\n%s", raw)
	}
	if resp, b := doJSON(t, http.MethodPut, url, map[string]any{"set": map[string]any{"background": false, "timeout": "30m"}}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("background'siz timeout: %d %v", resp.StatusCode, b)
	}
	if raw2, _ := os.ReadFile(filepath.Join(dir, "processors", "opening_stock.yaml")); string(raw2) != string(raw) {
		t.Error("xatoda fayl o'zgarmasligi kerak")
	}
}
