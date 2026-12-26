package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Konfigurator xossalar oynasi (2026-12-03): "Основные" (sinonimlar) va hujjatning sarlavha va tabel qismlari maydonlari.
func TestConfiguratorObject_Synonyms(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	url := ts.URL + "/api/v1/configurator/object/document/Sale"
	resp, body := doJSON(t, http.MethodGet, url, nil)
	if resp.StatusCode != http.StatusOK || body["synonyms_supported"] != true || body["synonyms"].(map[string]any)["ru"] != "Продажа" {
		t.Fatalf("GET: %d %v", resp.StatusCode, body)
	}
	path := body["path"].(string)
	resp, body = doJSON(t, http.MethodPut, url, map[string]any{"synonyms": map[string]any{"ru": "Реализация", "en": "Sale", "uz-Cyrl": ""}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, body)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(path)))
	text := string(raw)
	if !strings.Contains(text, "Реализация") || strings.Contains(text, "Сотув") || !strings.Contains(text, "tabular_sections") || !strings.Contains(text, "based_on") {
		t.Fatalf("sinonim almashishi, qolgan kalitlar saqlanishi kerak:\n%s", text)
	}
	// Noto'g'ri til belgisi - sxema rad etadi, fayl qaytadi.
	if resp, _ := doJSON(t, http.MethodPut, url, map[string]any{"synonyms": map[string]any{"!!": "x"}}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri til: %d", resp.StatusCode)
	}
	if now, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(path))); string(now) != text {
		t.Error("xatoda fayl eski holatida qolishi kerak")
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/object/bogus/X", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noma'lum tur: %d", resp.StatusCode)
	}
}

func TestConfiguratorFields_DocumentSections(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	base := ts.URL + "/api/v1/configurator/fields/document/Sale"
	resp, body := doJSON(t, http.MethodGet, base, nil)
	if resp.StatusCode != http.StatusOK || body["key"] != "header" || jsonText(body["sections"]) != jsonText([]any{"rows"}) {
		t.Fatalf("sarlavha: %d %v", resp.StatusCode, body)
	}
	resp, body = doJSON(t, http.MethodGet, base+"?section=rows", nil)
	if resp.StatusCode != http.StatusOK || body["key"] != "rows" || len(body["fields"].([]any)) != 3 {
		t.Fatalf("rows: %d %v", resp.StatusCode, body)
	}
	fields := append(body["fields"].([]any), map[string]any{"name": "discount", "type": "decimal", "precision": 18, "scale": 2})
	if resp, b := doJSON(t, http.MethodPut, base+"?section=rows", map[string]any{"fields": fields}); resp.StatusCode != http.StatusOK {
		t.Fatalf("rows PUT: %d %v", resp.StatusCode, b)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "documents", "sale.yaml"))
	if !strings.Contains(string(raw), "discount") || !strings.Contains(string(raw), "Количество") {
		t.Fatalf("yangi ustun qo'shilishi, sinonimlar saqlanishi kerak:\n%s", raw)
	}
	// Yangi tabel qismi.
	if resp, b := doJSON(t, http.MethodPut, base+"?section=extras", map[string]any{"fields": []any{map[string]any{"name": "note", "type": "string", "length": 50}}}); resp.StatusCode != http.StatusOK {
		t.Fatalf("yangi qism: %d %v", resp.StatusCode, b)
	}
	_, body = doJSON(t, http.MethodGet, base, nil)
	if !strings.Contains(jsonText(body["sections"]), "extras") {
		t.Fatalf("yangi qism ro'yxatda yo'q: %v", body["sections"])
	}
	for _, q := range []string{"?section=nope", "?section=bad%20name"} {
		if resp, _ := doJSON(t, http.MethodGet, base+q, nil); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d", q, resp.StatusCode)
		}
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/fields/catalog/Items?section=x", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("ma'lumotnomada qism: %d", resp.StatusCode)
	}
}

// 2-bosqich: Нумерация, Движения, Макеты, Ввод на основании, Прочее - `set` bilan YAML kalitlari.
func TestConfiguratorObject_SetProps(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	url := ts.URL + "/api/v1/configurator/object/document/Sale"
	_, body := doJSON(t, http.MethodGet, url, nil)
	props := body["props"].(map[string]any)
	if props["numbering"] == nil || props["based_on"] == nil || props["script_inline"] == nil || props["post_registers"] == nil {
		t.Fatalf("props: %v", props)
	}
	file := filepath.Join(dir, "documents", "sale.yaml")
	script := props["script_inline"].(string) + "// izoh\n"
	resp, b := doJSON(t, http.MethodPut, url, map[string]any{"set": map[string]any{
		"numbering":         map[string]any{"prefix": "S-", "length": 8, "period": "month", "assign": "create"},
		"script_inline":     script,
		"order_by":          []any{"created_at desc"},
		"indexes":           []any{},
		"closes_period":     false,
		"incomplete_drafts": true,
	}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, b)
	}
	raw, _ := os.ReadFile(file)
	text := string(raw)
	for _, want := range []string{"prefix: S-", "length: 8", "period: month", "// izoh", "created_at desc", "script_inline: |", "incomplete_drafts: true"} {
		if !strings.Contains(text, want) {
			t.Fatalf("%q yo'q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "closes_period") || strings.Contains(text, "indexes") {
		t.Fatalf("bo'sh qiymat kalitni olib tashlashi kerak:\n%s", text)
	}
	// Noto'g'ri qiymat (mavjud bo'lmagan registr) - 400 va fayl o'zgarmaydi; ruxsatsiz kalit - 400.
	for _, set := range []map[string]any{{"post_registers": []any{"Nope"}}, {"name": "X"}, {"numbering": map[string]any{"period": "week"}}} {
		if resp, _ := doJSON(t, http.MethodPut, url, map[string]any{"set": set}); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%v: %d", set, resp.StatusCode)
		}
	}
	if now, _ := os.ReadFile(file); string(now) != text {
		t.Error("xatoda fayl eski holatida qolishi kerak")
	}
	// Ma'lumotnoma: hierarchical va order_by.
	cat := ts.URL + "/api/v1/configurator/object/catalog/Units"
	if resp, b := doJSON(t, http.MethodPut, cat, map[string]any{"set": map[string]any{"hierarchical": true, "order_by": []any{"title"}}}); resp.StatusCode != http.StatusOK {
		t.Fatalf("catalog PUT: %d %v", resp.StatusCode, b)
	}
	_, body = doJSON(t, http.MethodGet, cat, nil)
	if p := body["props"].(map[string]any); p["hierarchical"] != true || jsonText(p["order_by"]) != jsonText([]any{"title"}) {
		t.Fatalf("catalog props: %v", body["props"])
	}
	if resp, _ := doJSON(t, http.MethodPut, cat, map[string]any{"set": map[string]any{"numbering": map[string]any{"prefix": "X"}}}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("ma'lumotnomada numbering: %d", resp.StatusCode)
	}
}

// Maket muharriri (2026-12-07): print_forms JSON'dan yoziladi - kalitlar tartibi, kataklar bir qatorda, HTML blok
// matn; GET-PUT aylanişi sxemani buzmaydi; noto'g'ri maket - 400 va fayl o'zgarmaydi.
func TestConfiguratorObject_PrintFormsLayout(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	url := ts.URL + "/api/v1/configurator/object/document/Sale"
	_, body := doJSON(t, http.MethodGet, url, nil)
	pfs := body["props"].(map[string]any)["print_forms"].([]any)
	if len(pfs) != 4 {
		t.Fatalf("print_forms: %v", pfs)
	}
	// Aylaniş: GET qiymatini özgarişsiz qaytarish.
	if resp, b := doJSON(t, http.MethodPut, url, map[string]any{"set": map[string]any{"print_forms": pfs}}); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT (aylaniş): %d %v", resp.StatusCode, b)
	}
	pfs = append(pfs, map[string]any{"title": "Yangi", "name": "Small", "layout": map[string]any{
		"areas":   []any{map[string]any{"rows": []any{map[string]any{"cells": []any{map[string]any{"span": 2, "text": "{number}", "bold": true}}}}, "name": "head"}},
		"columns": []any{40, 40}, "page": map[string]any{"size": "A6", "margins": []any{5}}}})
	if resp, b := doJSON(t, http.MethodPut, url, map[string]any{"set": map[string]any{"print_forms": pfs}}); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, b)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "documents", "sale.yaml"))
	text := string(raw)
	for _, want := range []string{"- name: Small\n    title: Yangi\n    layout:\n      page: {margins: [5], size: A6}\n      columns: [40, 40]",
		"- {text: '{number}', span: 2, bold: true}", "html: |", "- name: Waybill\n"} {
		if !strings.Contains(text, want) {
			t.Fatalf("%q yo'q:\n%s", want, text)
		}
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if pf := reg.Documents["Sale"].PrintForms[4]; pf.Layout == nil || pf.Layout.Page.Width != 105 || pf.Layout.Page.Margins[2] != 5 {
		t.Fatalf("Small: %+v", pf.Layout)
	}
	// Ustunlar sahifaga sig'maydi - 400, fayl özgarmaydi.
	bad := append([]any{}, pfs...)
	bad[4] = map[string]any{"name": "Small", "layout": map[string]any{"columns": []any{500}, "areas": []any{map[string]any{"name": "a", "rows": []any{}}}}}
	if resp, _ := doJSON(t, http.MethodPut, url, map[string]any{"set": map[string]any{"print_forms": bad}}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("noto'g'ri maket: %d", resp.StatusCode)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "documents", "sale.yaml")); string(after) != text {
		t.Fatal("noto'g'ri maketdan keyin fayl özgardi")
	}
}
