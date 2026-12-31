package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tur almaşganda eski turga xos, muharrirda körinmaydigan kalitlar (pattern, value_synonyms, deadline_warn ...) ham ketadi:
// aks holda server saqlaşni rad etadi va foydalanuvçi sababini köra olmaydi. Umumiy kalitlar (id, synonyms) qoladi.
func TestConfiguratorFields_TypeChangeDropsOldKeys(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "catalogs", "zz_keys.yaml")
	const attrs = `kind: catalog
name: ZzKeys
attributes:
  - {name: title, type: string, length: 50}
  - {name: text, id: text_id, type: string, length: 20, optional: true, pattern: "^[0-9]+$", pattern_message: {ru: "Цифры"}, synonyms: {ru: "Код"}}
  - {name: long, type: string, multiline: true}
  - {name: pic, type: string, format: image}
  - {name: kind, type: enum, values: [a, b], value_synonyms: {a: {ru: "А"}, b: {ru: "Б"}}}
  - {name: due, type: timestamp, optional: true, deadline_warn: 3d}
  - {name: owner, type: ref, ref: Catalog.ZzKeys, optional: true, auto_single: true, choice_filter: [{field: title, value: x}]}
`
	if err := os.WriteFile(file, []byte(attrs), 0o644); err != nil {
		t.Fatal(err)
	}
	url := ts.URL + "/api/v1/configurator/fields/catalog/ZzKeys"
	put := func(types map[string]string) string {
		t.Helper()
		if err := os.WriteFile(file, []byte(attrs), 0o644); err != nil {
			t.Fatal(err)
		}
		_, b := doJSON(t, http.MethodGet, url, nil)
		fields, _ := b["fields"].([]any)
		if len(fields) != 7 {
			t.Fatalf("maydonlar: %v", b)
		}
		for _, x := range fields {
			f := x.(map[string]any)
			if n := types[f["name"].(string)]; n != "" {
				f["type"] = n
				for _, k := range []string{"length", "precision", "scale", "ref", "values"} {
					delete(f, k)
				}
			}
		}
		if resp, b := doJSON(t, http.MethodPut, url, map[string]any{"fields": fields}); resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT: %d %v", resp.StatusCode, b)
		}
		after, _ := os.ReadFile(file)
		return string(after)
	}
	got := put(map[string]string{"text": "bool", "long": "int64", "pic": "int64", "kind": "string", "due": "bool", "owner": "string"})
	for _, k := range []string{"pattern", "multiline", "format", "value_synonyms", "deadline_warn", "auto_single", "choice_filter"} {
		if strings.Contains(got, k) {
			t.Errorf("%s qoldi:\n%s", k, got)
		}
	}
	for _, k := range []string{"text_id", "Код"} {
		if !strings.Contains(got, k) {
			t.Errorf("%s yöqoldi:\n%s", k, got)
		}
	}
	// Tur özgarmagan maydonning kalitlariga tegilmaydi.
	got = put(map[string]string{"long": "int64"})
	for _, k := range []string{"pattern_message", "format: image", "value_synonyms", "deadline_warn", "auto_single", "choice_filter"} {
		if !strings.Contains(got, k) {
			t.Errorf("tegilmagan maydondan %s yöqoldi:\n%s", k, got)
		}
	}
}
