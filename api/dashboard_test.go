package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Dashbord (2026-09-18): /api/v1/metadata vidjetlarni beradi (DB kerak emas).
func TestMetadata_Dashboards(t *testing.T) {
	ts := httptest.NewServer(NewServer(demoSchema(t), nil).Routes())
	t.Cleanup(ts.Close)

	resp, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("metadata: %d", resp.StatusCode)
	}
	ds, _ := meta["dashboards"].([]any)
	if len(ds) != 1 {
		t.Fatalf("1 ta dashbord kutilgandi: %v", meta["dashboards"])
	}
	d := ds[0].(map[string]any)
	ws, _ := d["widgets"].([]any)
	if d["name"] != "Main" || len(ws) != 3 {
		t.Fatalf("Main dashbordi: %v", d)
	}
	w0 := ws[0].(map[string]any)
	if w0["report"] != "StockByItem" || w0["view"] != "total" || w0["value"] != "quantity" {
		t.Errorf("birinchi vidjet: %v", w0)
	}
}
