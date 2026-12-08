package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Forma muharriri 2 (0.31): PUT .../form {layout} - YAML'ga tur kaliti bilan yoziladi, eski groups olib taşlanadi,
// html bloklar saqlanadi, noto'g'ri daraxt - 400 va fayl o'zgarmaydi.
func TestConfiguratorForm_Layout(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	url := ts.URL + "/api/v1/configurator/documents/Sale/form"
	layout := []map[string]any{
		{"kind": "group", "name": "head", "direction": "horizontal", "synonyms": map[string]string{"ru": "Шапка"}, "items": []map[string]any{
			{"kind": "field", "name": "customer", "width": 30, "hint": "Xaridor"},
		}},
		{"kind": "label", "text": "Qatorlar pastda", "style": "note"},
		{"kind": "section", "name": "rows"},
	}
	resp, body := doJSON(t, http.MethodPut, url, map[string]any{"layout": layout})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, body)
	}
	rel, _ := findSchemaFile(os.DirFS(dir), "documents", "Sale")
	data, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	y := string(data)
	for _, want := range []string{"layout:", "- group: head", "direction: horizontal", "{field: customer, width: 30, hint: Xaridor}", "{label: Qatorlar pastda, style: note}", "{section: rows}"} {
		if !strings.Contains(y, want) {
			t.Errorf("YAML'da %q yo'q:\n%s", want, y)
		}
	}
	if strings.Contains(y, "groups:") {
		t.Errorf("eski groups qolgan:\n%s", y)
	}
	_, got := doJSON(t, http.MethodGet, url, nil)
	if l := got["form"].(map[string]any)["layout"].([]any); len(l) != 3 || l[0].(map[string]any)["items"].([]any)[0].(map[string]any)["width"].(float64) != 30 {
		t.Errorf("GET layout: %v", got["form"])
	}
	// Majburiy maydonni yaşiriş - 400, fayl o'zgarmaydi.
	bad := []map[string]any{{"kind": "field", "name": "customer", "hidden": true}}
	if resp, _ := doJSON(t, http.MethodPut, url, map[string]any{"layout": bad}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("majburiy yaşirin: %d", resp.StatusCode)
	}
	after, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if string(after) != y {
		t.Error("xatoli PUT faylni özgartirdi")
	}
}
