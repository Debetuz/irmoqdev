package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// stretch (2026-12-20, forma dizayni 2-bosqiç): gorizontal guruhdagi maydon xossasi YAML'ga yoziladi, /metadata va
// GET qaytaradi; gorizontal guruhdan taşqarida - 400 va fayl özgarmaydi.
func TestConfiguratorForm_Stretch(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	url := ts.URL + "/api/v1/configurator/documents/Sale/form"
	layout := []map[string]any{
		{"kind": "group", "name": "head", "direction": "horizontal", "hide_title": true, "items": []map[string]any{
			{"kind": "field", "name": "date"},
			{"kind": "field", "name": "customer", "stretch": true},
		}},
		{"kind": "section", "name": "rows"},
	}
	if resp, body := doJSON(t, http.MethodPut, url, map[string]any{"layout": layout}); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, body)
	}
	rel, _ := findSchemaFile(os.DirFS(dir), "documents", "Sale")
	path := filepath.Join(dir, filepath.FromSlash(rel))
	data, _ := os.ReadFile(path)
	y := string(data)
	if !strings.Contains(y, "{field: customer, stretch: true}") || strings.Contains(y, "{field: date, stretch") {
		t.Fatalf("YAML:\n%s", y)
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if it := reg.Documents["Sale"].Form.Layout[0].Items[1]; !it.Stretch {
		t.Fatalf("stretch öqilmadi: %+v", it)
	}
	_, got := doJSON(t, http.MethodGet, url, nil)
	items := got["form"].(map[string]any)["layout"].([]any)[0].(map[string]any)["items"].([]any)
	if items[1].(map[string]any)["stretch"] != true || items[0].(map[string]any)["stretch"] != false {
		t.Errorf("GET stretch: %v", items)
	}
	bad := []map[string]any{{"kind": "field", "name": "customer", "stretch": true}, {"kind": "section", "name": "rows"}}
	if resp, _ := doJSON(t, http.MethodPut, url, map[string]any{"layout": bad}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("guruhdan taşqari stretch: %d", resp.StatusCode)
	}
	if after, _ := os.ReadFile(path); string(after) != y {
		t.Error("xatoli PUT faylni özgartirdi")
	}
}
