package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Bosma shakllar (2026-09-18): /api/v1/metadata hujjat bosma shakllarini
// beradi (DB kerak emas — metadata endpoint'i storage'ni ishlatmaydi).
func TestMetadata_PrintForms(t *testing.T) {
	ts := httptest.NewServer(NewServer(demoSchema(t), nil).Routes())
	t.Cleanup(ts.Close)

	resp, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("metadata: %d", resp.StatusCode)
	}
	docs, _ := meta["documents"].([]any)
	found := false
	for _, d := range docs {
		dm := d.(map[string]any)
		pfs, _ := dm["print_forms"].([]any)
		switch dm["name"] {
		case "Sale":
			if len(pfs) != 4 {
				t.Fatalf("Sale 4 ta bosma shaklli bo'lishi kerak: %v", pfs)
			}
			pf := pfs[0].(map[string]any)
			if pf["name"] != "Invoice" || pf["heading"] != "Hisob-faktura {number}" || pf["layout"] != false {
				t.Errorf("Invoice: %v", pf)
			}
			for i, name := range []string{"Waybill", "Receipt80"} {
				m := pfs[i+1].(map[string]any)
				if m["name"] != name || m["layout"] != true {
					t.Errorf("%s: %v", name, m)
				}
			}
			found = true
		default:
			if len(pfs) != 0 {
				t.Errorf("%v: bosma shakl bo'lmasligi kerak (bo'sh massiv): %v", dm["name"], pfs)
			}
		}
	}
	if !found {
		t.Fatal("Sale metadata'da topilmadi")
	}
}
