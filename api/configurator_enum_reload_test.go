package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// Tekşiruv H6 (2026-12-20): Konfigurator "▶" dan keyin hujjatning yangi holati ham, registrning yangi enum qiymati ham
// işlaydi - migratsiya bazadagi çeklovni yangilaydi. Avval "▶" ötardi, lekin yangi qiymat eski CHECK bilan rad etilardi.
func TestConfiguratorReload_EnumValuesWidened(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	reload := func() {
		t.Helper()
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("reload: %d %v", resp.StatusCode, body)
		}
	}
	doc := filepath.Join(dir, "documents", "ticket.yaml")
	write := func(states string) {
		t.Helper()
		if err := os.WriteFile(doc, []byte("kind: document\nname: Ticket\nheader:\n  - {name: note, type: string, length: 50}\nstates: ["+states+"]\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("open, closed")
	reload()
	resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Ticket", map[string]any{"header": map[string]any{"note": "x"}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("yaratiş: %d %v", resp.StatusCode, b)
	}
	id := b["id"].(string)
	setState := func(s string) (int, map[string]any) {
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Ticket/"+id+"/state", map[string]any{"state": s})
		return resp.StatusCode, b
	}
	if code, b := setState("closed"); code >= 300 {
		t.Fatalf("closed: %d %v", code, b)
	}

	write("open, closed, archived")
	reload()
	if code, b := setState("archived"); code >= 300 {
		t.Fatalf("yangi holat \"archived\" rad etildi: %d %v", code, b)
	}
}
