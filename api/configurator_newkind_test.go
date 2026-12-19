package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// Konfigurator "Play": sxemaga YANGI obyekt (topshiriq, registr) qo'shilsa — baza moslashadi (409 emas), obyekt darhol ishlaydi (2026-10-02).
func TestConfiguratorReload_NewKindsMigrate(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tasks/note.yaml", "kind: task\nname: Note\nheader:\n  - name: title\n    type: string\n    length: 50\n")
	write("registers/counter.yaml", "kind: register\nname: Counter\ntype: balance\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\nlock_order: [item]\nresources:\n  - name: qty\n    type: decimal\n    precision: 18\n    scale: 3\n")

	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", nil)
	if resp.StatusCode != http.StatusOK || body["changed"] != true || body["migrated"] == nil || body["migrated"].(float64) < 2 {
		t.Fatalf("reload: %d %v", resp.StatusCode, body)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/tasks/Note", map[string]any{"title": "salom"}); resp.StatusCode != http.StatusCreated {
		t.Errorf("yangi topshiriq: %d %v", resp.StatusCode, b)
	}
	if resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Counter", nil); resp.StatusCode != http.StatusOK || len(rows) != 0 {
		t.Errorf("yangi registr: %d %v", resp.StatusCode, rows)
	}
	// Mavjud registrga ustun qo'shish — migratsiya.
	write("registers/counter.yaml", "kind: register\nname: Counter\ntype: balance\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\nlock_order: [item]\nresources:\n  - name: qty\n    type: decimal\n    precision: 18\n    scale: 3\n  - name: extra\n    type: decimal\n    precision: 18\n    scale: 3\n")
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("mavjud registrga yangi ustun migratsiya bo'lishi kerak: %d %v", resp.StatusCode, b)
	}
	// Ustunni olib taşlaş - 2026-12-20 dan (tekşiruv M6) qabul qilinadi: ustun maʼlumoti bilan saqlanadi.
	write("registers/counter.yaml", "kind: register\nname: Counter\ntype: balance\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\nlock_order: [item]\nresources:\n  - name: qty\n    type: decimal\n    precision: 18\n    scale: 3\n")
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("registr ustunini olib tashlash: %d %v", resp.StatusCode, b)
	}
}
