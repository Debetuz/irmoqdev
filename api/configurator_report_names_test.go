package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// O121: dizayner nomlar va tartibni yozadi, qölda yozilgan izohlar va {til: nom} ködinişi joyida qoladi.
func TestConfiguratorReport_NamesKeepComments(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	url := ts.URL + "/api/v1/configurator/reports/Names"
	file := filepath.Join(dir, "reports", "names.yaml")
	text := `kind: report
name: Names
# sarlavha izohi
title: Narxlar
synonyms: {ru: "Цены"} # hisobot nomi
source: Catalog.Items
columns: [title, price] # tartib
column_synonyms:
  # tovar nomi
  title: {ru: "Товар", en: Item}
  price: {ru: "Цена"}
calculated:
  # ikki barobar
  - name: dbl
    synonyms: {ru: "Двойная"} # ifoda nomi
    expr: price * 2
`
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, got := doJSON(t, http.MethodGet, url, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET: %d %v", resp.StatusCode, got)
	}
	rep := got["report"].(map[string]any)
	rep["rev"] = got["rev"]
	rep["synonyms"] = map[string]any{"ru": "Цены", "en": "Prices"}
	rep["columns"] = []any{"price", "title"}
	rep["column_synonyms"] = map[string]any{"title": map[string]any{"ru": "Наименование", "en": "Item"}, "unit": map[string]any{"uz-Latn": "Birlik"}}
	rep["calculated"].([]any)[0].(map[string]any)["synonyms"] = map[string]any{"ru": "Двойная", "en": "Double"}
	if resp, b := doJSON(t, http.MethodPut, url, rep); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, b)
	}
	out, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"# sarlavha izohi", "# hisobot nomi", "# tartib", "# tovar nomi", "# ikki barobar", "# ifoda nomi",
		`synonyms: {ru: "Цены", en: Prices}`, "columns: [price, title]", `title: {ru: "Наименование", en: Item}`,
		"unit: {uz-Latn: Birlik}", `synonyms: {ru: "Двойная", en: Double}`,
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("faylda %q yöq:\n%s", want, out)
		}
	}
	if strings.Contains(string(out), "Цена") {
		t.Errorf("olib taşlangan nom qoldi:\n%s", out)
	}
}

// O121: sörov parametrlarining nomi dizaynerdan yoziladi; yuborilmasa - fayldagisi qoladi, böş bölsa - olib taşlanadi.
func TestConfiguratorReport_ParamNames(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	url := ts.URL + "/api/v1/configurator/reports/Params"
	file := filepath.Join(dir, "reports", "params.yaml")
	query := "SELECT s.number AS n FROM Document.Sale AS s WHERE s.number = &No OR s.date >= &From"
	text := "kind: report\nname: Params\nquery: " + query + "\nparam_synonyms:\n  # hujjat raqami\n  No: {ru: Номер}\n"
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	save := func(set func(map[string]any)) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodGet, url, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET: %d %v", resp.StatusCode, got)
		}
		rep := got["report"].(map[string]any)
		rep["rev"] = got["rev"]
		if rep["param_synonyms"] == nil {
			t.Fatalf("GET param_synonyms bermadi: %v", rep)
		}
		set(rep)
		if resp, b := doJSON(t, http.MethodPut, url, rep); resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT: %d %v", resp.StatusCode, b)
		}
		out, _ := os.ReadFile(file)
		return string(out)
	}
	out := save(func(r map[string]any) {
		r["param_synonyms"] = map[string]any{"No": map[string]any{"ru": "Номер", "en": "Number"}, "From": map[string]any{"uz-Latn": "Boşlaniş"}, "Gone": map[string]any{"ru": "X"}}
	})
	for _, want := range []string{"# hujjat raqami", "No: {ru: Номер, en: Number}", "From: {uz-Latn: Boşlaniş}"} {
		if !strings.Contains(out, want) {
			t.Errorf("faylda %q yöq:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Gone") {
		t.Errorf("sörovda yöq parametr yozildi:\n%s", out)
	}
	// Platformaning sana nomlari özgartirilmagan tillarda qoladi.
	_, pv := doJSON(t, http.MethodPost, url+"/preview", map[string]any{"report": map[string]any{"query": query, "param_synonyms": map[string]any{"From": map[string]any{"uz-Latn": "Boşlaniş"}}}})
	found := false
	for _, f := range pv["report"].(map[string]any)["filters"].([]any) {
		if m := f.(map[string]any); m["name"] == "From" {
			syn := m["synonyms"].(map[string]any)
			found = syn["uz-Latn"] == "Boşlaniş" && syn["ru"] == "Период с"
		}
	}
	if !found {
		t.Errorf("From nomi: %v", pv["report"])
	}
	if out = save(func(r map[string]any) { delete(r, "param_synonyms") }); !strings.Contains(out, "Boşlaniş") {
		t.Errorf("yuborilmagan param_synonyms öçdi:\n%s", out)
	}
	if out = save(func(r map[string]any) { r["param_synonyms"] = map[string]any{} }); strings.Contains(out, "param_synonyms") {
		t.Errorf("böş param_synonyms öçirmadi:\n%s", out)
	}
}

// O121 (Codex): yangi hisobotda ham sörovdan ketgan parametrning nomi yozilmaydi - aks holda na köriş, na saqlaş ötadi.
func TestConfiguratorReport_NewReportDropsStaleParamNames(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	url := ts.URL + "/api/v1/configurator/reports/Yangi"
	rep := map[string]any{"query": "SELECT i.title AS title FROM Catalog.Items AS i", "param_synonyms": map[string]any{"Min": map[string]any{"ru": "Мин"}}}
	if _, pv := doJSON(t, http.MethodPost, url+"/preview", map[string]any{"report": rep}); pv["error"] != nil {
		t.Errorf("köriş: %v", pv["error"])
	}
	if resp, b := doJSON(t, http.MethodPut, url, rep); resp.StatusCode != http.StatusCreated {
		t.Fatalf("PUT: %d %v", resp.StatusCode, b)
	}
	if out, _ := os.ReadFile(filepath.Join(dir, "reports", "Yangi.yaml")); strings.Contains(string(out), "param_synonyms") {
		t.Errorf("ketgan parametr nomi yozildi:\n%s", out)
	}
}
