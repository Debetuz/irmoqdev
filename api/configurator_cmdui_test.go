package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// "Командный интерфейс" vkladkasi (2026-12-07): podsistema tarkibi, important, hide_create - subsystems/*.yaml ga.
func TestConfiguratorCmdUI_Subsystem(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	sub := filepath.Join(dir, "subsystems", "sales.yaml")
	if err := os.MkdirAll(filepath.Dir(sub), 0o755); err != nil {
		t.Fatal(err)
	}
	orig := "kind: subsystem\nname: Sales\n# bo'lim izohi\nsynonyms: {ru: \"Продажи\"}\nicon: cart\ngroups:\n  - name: docs\n    synonyms: {ru: \"Документы\"}\n    items: [Document.Sale]\n  - name: refs\n    items: [Catalog.Items, Catalog.Units]\n"
	if err := os.WriteFile(sub, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	url := ts.URL + "/api/v1/configurator/object/subsystem/Sales"
	resp, body := doJSON(t, http.MethodGet, url, nil)
	if resp.StatusCode != http.StatusOK || jsonText(body["prop_keys"]) != jsonText([]any{"groups", "important", "hide_create"}) || len(body["props"].(map[string]any)["groups"].([]any)) != 2 {
		t.Fatalf("GET: %d %v", resp.StatusCode, body)
	}

	// Tartib almashdi, Items hujjatlar guruhiga ko'chdi, important va hide_create.
	set := map[string]any{
		"groups": []any{
			map[string]any{"name": "docs", "synonyms": map[string]any{"en": "Docs", "ru": "Документы"}, "items": []any{"Catalog.Items", "Document.Sale"}},
			map[string]any{"name": "refs", "items": []any{"Catalog.Units"}},
		},
		"important":   []any{"Catalog.Items"},
		"hide_create": []any{"Document.Sale"},
	}
	if resp, b := doJSON(t, http.MethodPut, url, map[string]any{"set": set}); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, b)
	}
	raw, _ := os.ReadFile(sub)
	text := string(raw)
	for _, want := range []string{"items: [Catalog.Items, Document.Sale]", "synonyms: {ru: Документы, en: Docs}", "important: [Catalog.Items]", "hide_create: [Document.Sale]", "icon: cart", "bo'lim izohi"} {
		if !strings.Contains(text, want) {
			t.Errorf("faylda %q yo'q:\n%s", want, text)
		}
	}
	if i, j, k := strings.Index(text, "name: docs"), strings.Index(text, "Документы"), strings.Index(text, "items: [Catalog.Items"); !(i < j && j < k) {
		t.Errorf("guruh kalitlari name, synonyms, items tartibida bo'lishi kerak:\n%s", text)
	}

	// Noto'g'ri: hide_create faqat hujjat - sxema rad etadi, fayl o'zgarmaydi.
	if resp, _ := doJSON(t, http.MethodPut, url, map[string]any{"set": map[string]any{"hide_create": []any{"Catalog.Units"}}}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("hide_create katalog: %d", resp.StatusCode)
	}
	if now, _ := os.ReadFile(sub); string(now) != text {
		t.Error("xatoda fayl o'zgarmasligi kerak")
	}
	if resp, _ := doJSON(t, http.MethodPut, url, map[string]any{"set": map[string]any{"icon": "box"}}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("ruxsat etilmagan kalit: %d", resp.StatusCode)
	}

	// "Общие": menyu uslubi - app.yaml yo'q, yaratiladi.
	appURL := ts.URL + "/api/v1/configurator/app-ui"
	resp, body = doJSON(t, http.MethodGet, appURL, nil)
	if resp.StatusCode != http.StatusOK || body["path"] != "" || len(body["values"].(map[string]any)) != 0 {
		t.Fatalf("app-ui GET: %d %v", resp.StatusCode, body)
	}
	if resp, b := doJSON(t, http.MethodPut, appURL, map[string]any{"nav_style": "popover", "density": "compact"}); resp.StatusCode != http.StatusOK || b["path"] != "app.yaml" {
		t.Fatalf("app-ui PUT: %d %v", resp.StatusCode, b)
	}
	appRaw, _ := os.ReadFile(filepath.Join(dir, "app.yaml"))
	if !strings.Contains(string(appRaw), "kind: app") || !strings.Contains(string(appRaw), "nav_style: popover") || !strings.Contains(string(appRaw), "density: compact") {
		t.Fatalf("app.yaml:\n%s", appRaw)
	}
	if _, b := doJSON(t, http.MethodGet, appURL, nil); b["values"].(map[string]any)["nav_style"] != "popover" {
		t.Errorf("app-ui GET qiymat: %v", b)
	}
	for _, bad := range []map[string]any{{"nav_style": "tabs"}, {"density": "tight"}, {"number_group": "space"}} {
		if resp, _ := doJSON(t, http.MethodPut, appURL, bad); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%v: %d", bad, resp.StatusCode)
		}
	}

	// ▶ - runtime /metadata: menyu uslubi va hide_create.
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", map[string]any{}); resp.StatusCode != http.StatusOK {
		t.Fatalf("reload: %d %v", resp.StatusCode, b)
	}
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if mu := meta["ui"].(map[string]any); mu["nav_style"] != "popover" || mu["density"] != "compact" {
		t.Errorf("metadata ui: %v", meta["ui"])
	}
	subs := meta["subsystems"].([]any)
	if len(subs) != 1 || jsonText(subs[0].(map[string]any)["hide_create"]) != jsonText([]any{"Sale"}) {
		t.Errorf("metadata subsystems: %v", subs)
	}

	// Standartga qaytarish - ui: bo'limi olib tashlanadi.
	if resp, b := doJSON(t, http.MethodPut, appURL, map[string]any{"nav_style": "", "density": ""}); resp.StatusCode != http.StatusOK {
		t.Fatalf("app-ui reset: %d %v", resp.StatusCode, b)
	}
	if appRaw, _ := os.ReadFile(filepath.Join(dir, "app.yaml")); strings.Contains(string(appRaw), "ui:") {
		t.Errorf("bo'sh ui: qolmasligi kerak:\n%s", appRaw)
	}
}
