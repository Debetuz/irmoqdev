package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Дата va Номер formada (2026-12-20): Konfigurator GET .../form ularni system_fields'da beradi, PUT layout ularni
// guruhga yonma-yon yozadi, raqamlaşsiz hujjatda number - 400 va fayl özgarmaydi.
func TestConfiguratorForm_SystemFields(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	url := ts.URL + "/api/v1/configurator/documents/Sale/form"
	_, got := doJSON(t, http.MethodGet, url, nil)
	var names []string
	for _, f := range got["system_fields"].([]any) {
		names = append(names, f.(map[string]any)["name"].(string))
	}
	if strings.Join(names, ",") != "date,number" {
		t.Fatalf("Sale system_fields: %v", names)
	}
	layout := []map[string]any{
		{"kind": "group", "name": "head", "direction": "horizontal", "hide_title": true, "items": []map[string]any{
			{"kind": "field", "name": "date"},
			{"kind": "field", "name": "number"},
		}},
		{"kind": "field", "name": "customer"},
		{"kind": "section", "name": "rows"},
	}
	if resp, body := doJSON(t, http.MethodPut, url, map[string]any{"layout": layout}); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, body)
	}
	rel, _ := findSchemaFile(os.DirFS(dir), "documents", "Sale")
	data, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	y := string(data)
	for _, want := range []string{"- group: head", "{field: date}", "{field: number}"} {
		if !strings.Contains(y, want) {
			t.Errorf("YAML'da %q yo'q:\n%s", want, y)
		}
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if head := reg.Documents["Sale"].Form.Layout[0]; len(head.Items) != 2 || head.Items[0].Name != "date" || head.Items[1].Name != "number" {
		t.Fatalf("daraxt: %+v", head)
	}

	// Raqamlaşsiz hujjat (demo sxemada hammasi raqamlangan - vaqtinçalik nusxaga qöşiladi): faqat date.
	plain := "PlainNote"
	src := "kind: document\nname: PlainNote\nheader:\n  - {name: memo, type: string, length: 100}\n"
	if err := os.WriteFile(filepath.Join(dir, "documents", "plain_note.yaml"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	purl := ts.URL + "/api/v1/configurator/documents/" + plain + "/form"
	_, pg := doJSON(t, http.MethodGet, purl, nil)
	if sf := pg["system_fields"].([]any); len(sf) != 1 || sf[0].(map[string]any)["name"] != "date" {
		t.Fatalf("%s system_fields: %v", plain, sf)
	}
	prel, _ := findSchemaFile(os.DirFS(dir), "documents", plain)
	before, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(prel)))
	if resp, _ := doJSON(t, http.MethodPut, purl, map[string]any{"layout": []map[string]any{{"kind": "field", "name": "number"}}}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("raqamlaşsiz hujjatda number: %d", resp.StatusCode)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(prel))); string(after) != string(before) {
		t.Error("xatoli PUT faylni özgartirdi")
	}
}
