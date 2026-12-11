package api

import (
	"bytes"
	"io"
	"net/http"
	"testing"
	"time"
)

// B75: hisobot fonda Excel'ga yiğiladi, tayyor fayl yuklab olinadi; noma'lum hisobot - 404, tayyor bo'lmagan fayl - 404.
func TestReportExport_Background(t *testing.T) {
	ts := testServerSQLiteDemo(t, time.Now)
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/reports/StockByItem/export?lang=ru&_group=period:month&_totals=quantity", nil)
	if resp.StatusCode != http.StatusAccepted || body["job"] == nil {
		t.Fatalf("export: %d %v", resp.StatusCode, body)
	}
	id := body["job"].(string)
	var job map[string]any
	for i := 0; i < 100; i++ {
		_, job = doJSON(t, http.MethodGet, ts.URL+"/api/v1/background/"+id, nil)
		if job["state"] != "running" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if job["state"] != "done" || job["kind"] != "export" || job["object"] != "StockByItem" {
		t.Fatalf("job: %v", job)
	}
	res := job["result"].(map[string]any)
	if res["file"] == "" || res["size"].(float64) < 100 {
		t.Fatalf("result: %v", res)
	}
	fr, err := http.Get(ts.URL + "/api/v1/background/" + id + "/file")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(fr.Body)
	fr.Body.Close()
	if fr.StatusCode != http.StatusOK || !bytes.HasPrefix(data, []byte("PK")) || fr.Header.Get("Content-Disposition") == "" {
		t.Fatalf("file: %d %q %q", fr.StatusCode, data[:min(len(data), 20)], fr.Header.Get("Content-Disposition"))
	}

	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/reports/NoSuchReport/export", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("noma'lum hisobot: %d", resp.StatusCode)
	}
	if fr, _ := http.Get(ts.URL + "/api/v1/background/00000000-0000-0000-0000-000000000000/file"); fr.StatusCode != http.StatusNotFound {
		t.Fatalf("yo'q iş: %d", fr.StatusCode)
	}

	// Xato hisobot (noma'lum filtr) - iş "failed", fayl yo'q.
	_, body = doJSON(t, http.MethodPost, ts.URL+"/api/v1/reports/StockByItem/export?nosuchfield=1", nil)
	id2 := body["job"].(string)
	for i := 0; i < 100; i++ {
		_, job = doJSON(t, http.MethodGet, ts.URL+"/api/v1/background/"+id2, nil)
		if job["state"] != "running" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if job["state"] != "failed" || job["error"] == "" {
		t.Fatalf("xato: %v", job)
	}
	if fr, _ := http.Get(ts.URL + "/api/v1/background/" + id2 + "/file"); fr.StatusCode != http.StatusNotFound {
		t.Fatalf("xato işning fayli: %d", fr.StatusCode)
	}
}
