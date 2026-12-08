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

// Röyxat formasi (list_form) va jurnal formasi (0.31): umumiy obyekt API orqali yoziladi, /metadata'da ko'rinadi,
// noto'g'ri ustun - 400; jurnalning jonli körinişi uçun tekşiruv endpoint'i.
func TestConfigurator_ListAndJournalForm(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	base := ts.URL + "/api/v1/configurator"
	if resp, b := doJSON(t, http.MethodPut, base+"/object/document/Sale", map[string]any{"set": map[string]any{
		"list_form": map[string]any{"columns": []string{"number", "date", "customer"}, "hidden": []string{"posted"}}}}); resp.StatusCode != http.StatusOK {
		t.Fatalf("list_form: %d %v", resp.StatusCode, b)
	}
	if resp, _ := doJSON(t, http.MethodPut, base+"/object/document/Sale", map[string]any{"set": map[string]any{
		"list_form": map[string]any{"columns": []string{"nope"}}}}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noma'lum ustun: %d", resp.StatusCode)
	}
	rel, _ := findSchemaFile(os.DirFS(dir), "documents", "Sale")
	data, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if !strings.Contains(string(data), "list_form:") || !strings.Contains(string(data), "- customer") {
		t.Errorf("YAML:\n%s", data)
	}
	// Jurnal jonli körinişi: to'g'ri - jurnal JSON, noto'g'ri hujjat - 400.
	resp, j := doJSON(t, http.MethodPost, base+"/journals/X/preview", map[string]any{"documents": []string{"Sale"}, "columns": []string{"customer"}, "date_only": true})
	if resp.StatusCode != http.StatusOK || j["date_only"] != true || len(j["columns"].([]any)) != 1 {
		t.Errorf("preview: %d %v", resp.StatusCode, j)
	}
	if resp, _ := doJSON(t, http.MethodPost, base+"/journals/X/preview", map[string]any{"documents": []string{"Nope"}}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noma'lum hujjat: %d", resp.StatusCode)
	}
	// Jurnal buyruqlar paneli: create:<hujjat>, processor:<commands'dagi>; boşqasi - 400.
	resp, j = doJSON(t, http.MethodPost, base+"/journals/X/preview", map[string]any{"documents": []string{"Sale"},
		"commands": []string{"Processor.ImportCounterparties"},
		"command_panel": map[string]any{"order": []string{"processor:ImportCounterparties", "create:Sale"}, "more": []string{"create:Sale"},
			"titles": map[string]any{"create:Sale": map[string]string{"ru": "Новая продажа"}}}})
	if cp, _ := j["command_panel"].(map[string]any); resp.StatusCode != http.StatusOK || cp == nil || len(cp["more"].([]any)) != 1 {
		t.Errorf("panel: %d %v", resp.StatusCode, j)
	}
	if cp, _ := j["command_panel"].(map[string]any); cp == nil || cp["titles"].(map[string]any)["create:Sale"].(map[string]any)["ru"] != "Новая продажа" {
		t.Errorf("titles: %v", j["command_panel"])
	}
	for _, bad := range []map[string]any{{"titles": map[string]any{"report:Nope": map[string]string{"ru": "x"}}},
		{"titles": map[string]any{"create:Sale": map[string]string{"ru": ""}}}} {
		resp, _ := doJSON(t, http.MethodPost, base+"/journals/X/preview", map[string]any{"documents": []string{"Sale"}, "command_panel": bad})
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%v: %d", bad, resp.StatusCode)
		}
	}
	for _, bad := range []string{"create:Receipt", "report:Nope", "save"} {
		resp, _ := doJSON(t, http.MethodPost, base+"/journals/X/preview", map[string]any{"documents": []string{"Sale"},
			"command_panel": map[string]any{"hidden": []string{bad}}})
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, resp.StatusCode)
		}
	}
}
