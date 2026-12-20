package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Maydon körinişi (`view:`, 2026-12-20): Konfigurator PUT .../form {layout} uni YAML'ga yozadi (input - standart,
// yozilmaydi), GET va /metadata qaytaradi; turga mos kelmagan view - 400 va fayl özgarmaydi.
func TestConfiguratorForm_FieldView(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	rel, err := findSchemaFile(os.DirFS(dir), "documents", "Accrual")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, filepath.FromSlash(rel))
	// Demo sxemada ixtiyoriy maydon yöq - label uçun ixtiyoriy izoh va bool belgisi qöşiladi.
	orig, _ := os.ReadFile(path)
	src := strings.ReplaceAll(string(orig), "\r\n", "\n")
	src = strings.Replace(src, "header:\n", "header:\n  - {name: note, type: string, length: 200, optional: true}\n  - {name: urgent, type: bool}\n", 1)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	url := ts.URL + "/api/v1/configurator/documents/Accrual/form"
	layout := []map[string]any{
		{"kind": "field", "name": "employee", "view": "input"},
		{"kind": "field", "name": "calc_type", "view": "radio"},
		{"kind": "field", "name": "urgent", "view": "radio"},
		{"kind": "field", "name": "note", "view": "label"},
		{"kind": "field", "name": "amount"},
	}
	resp, body := doJSON(t, http.MethodPut, url, map[string]any{"layout": layout})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, body)
	}
	data, _ := os.ReadFile(path)
	y := string(data)
	for _, want := range []string{"{field: calc_type, view: radio}", "{field: urgent, view: radio}", "{field: note, view: label}", "{field: employee}", "{field: amount}"} {
		if !strings.Contains(y, want) {
			t.Errorf("YAML'da %q yo'q:\n%s", want, y)
		}
	}
	if strings.Contains(y, "view: input") {
		t.Errorf("standart view yozilmasligi kerak:\n%s", y)
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatalf("yozilgan sxema: %v", err)
	}
	if l := reg.Documents["Accrual"].Form.Layout; len(l) != 5 || l[1].View != "radio" || l[3].View != "label" || l[0].View != "input" {
		t.Fatalf("qayta öqilgan daraxt: %+v", l)
	}
	_, got := doJSON(t, http.MethodGet, url, nil)
	items := got["form"].(map[string]any)["layout"].([]any)
	views := []string{}
	for _, it := range items {
		views = append(views, it.(map[string]any)["view"].(string))
	}
	if strings.Join(views, ",") != "input,radio,radio,label,input" {
		t.Errorf("GET view: %v", views)
	}
	// Turga mos kelmagan view, noma'lum view, majburiy maydonni label qiliş - 400, fayl özgarmaydi.
	for _, bad := range []map[string]any{
		{"kind": "field", "name": "employee", "view": "radio"},
		{"kind": "field", "name": "amount", "view": "radio"},
		{"kind": "field", "name": "calc_type", "view": "switch"},
		{"kind": "field", "name": "amount", "view": "label"},
		{"kind": "field", "name": "note", "view": "label", "readonly": true},
	} {
		resp, b := doJSON(t, http.MethodPut, url, map[string]any{"layout": []map[string]any{bad}})
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%v: 400 kutilgan, %d %v", bad, resp.StatusCode, b)
		}
		after, _ := os.ReadFile(path)
		if string(after) != y {
			t.Fatalf("%v: xatoli PUT faylni özgartirdi", bad)
		}
	}
}

// /metadata forma elementlari bilan view'ni beradi (yozilmagan - "input").
func TestMetadata_FormFieldView(t *testing.T) {
	f := formJSON(&metadata.FormDef{Layout: []metadata.FormItem{
		{Kind: "field", Name: "a", View: metadata.FieldViewLabel},
		{Kind: "field", Name: "b", View: metadata.FieldViewInput},
	}}).(map[string]any)
	l := f["layout"].([]map[string]any)
	if l[0]["view"] != "label" || l[1]["view"] != "input" {
		t.Fatalf("formJSON view: %v", l)
	}
}
