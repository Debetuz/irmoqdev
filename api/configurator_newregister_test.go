package api

import (
	"net/http"
	"strings"
	"testing"
)

// «+ Yangi registr» yozgan şablon sxemadan ötadi, ▶ dan keyin jadvali ulanadi va registr darhol oçiladi.
func TestConfiguratorNewObject_Register(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	objects := ts.URL + "/api/v1/configurator/objects"
	resp, b := doJSON(t, http.MethodPost, objects, map[string]any{"kind": "register", "name": "Deposits"})
	if resp.StatusCode != http.StatusCreated || b["path"] != "registers/Deposits.yaml" {
		t.Fatalf("yangi registr: %d %v", resp.StatusCode, b)
	}
	if got := fileText(t, dir, "registers/Deposits.yaml"); !strings.Contains(got, "name: Deposits\n") || !strings.Contains(got, "non_negative: true") {
		t.Errorf("şablon:\n%s", got)
	}
	if resp, b := doJSON(t, http.MethodPost, objects, map[string]any{"kind": "register", "name": "Deposits"}); resp.StatusCode != http.StatusConflict {
		t.Errorf("takroriy nom: %d %v (kutilgan 409)", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("qayta yuklaş: %d %v", resp.StatusCode, b)
	}
	if resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Deposits", nil); resp.StatusCode != http.StatusOK || len(rows) != 0 {
		t.Errorf("registr oçilmadi: %d %v", resp.StatusCode, rows)
	}
}
