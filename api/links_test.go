package api

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// Havola bilan отбор (2026-12-18): open_list işlov javobida, manzildagi отбор server filtri bilan bir xil.
func TestSQLite_ProcessorOpenList(t *testing.T) {
	ts := testServerSQLiteDemo(t, time.Now)
	base := ts.URL + "/api/v1"
	resp, c := doJSON(t, http.MethodPost, base+"/catalogs/Counterparties", map[string]any{"title": "Ali", "tin": "1"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("catalog: %d %v", resp.StatusCode, c)
	}
	id := c["id"].(string)
	resp, b := doJSON(t, http.MethodPost, base+"/processors/CustomerSales/run", map[string]any{"params": map[string]any{"customer": id}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("run: %d %v", resp.StatusCode, b)
	}
	if got := fmt.Sprint(b["open"]); got != "[#/document/Sale?customer="+id+"]" {
		t.Fatalf("open: %s", got)
	}
	// Havoladagi отбор - odatdagi ro'yxat filtri.
	lr, err := http.Get(base + "/documents/Sale?customer=" + id)
	if err != nil || lr.StatusCode != http.StatusOK {
		t.Fatalf("list: %v %v", err, lr)
	}
	lr.Body.Close()
}
