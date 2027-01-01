package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Maydonlar muharriri (2026-10-08): ro'yxat almashtiriladi, mavjud maydonning id/synonyms kalitlari saqlanadi, xatoda fayl qaytadi.
func TestConfiguratorFields_RoundTrip(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "processors", "bulk_items.yaml")
	if _, err := os.Stat(file); err != nil {
		t.Skip("demo sxemada BulkItems fayli yo'q")
	}
	url := ts.URL + "/api/v1/configurator/fields/processor/BulkItems"
	resp, body := doJSON(t, http.MethodGet, url, nil)
	if resp.StatusCode != http.StatusOK || body["key"] != "params" || len(body["fields"].([]any)) < 2 {
		t.Fatalf("GET: %d %v", resp.StatusCode, body)
	}
	fields := body["fields"].([]any)
	// Yangi maydon qo'shamiz, mavjudlari o'zgarishsiz qaytariladi.
	fields = append(fields, map[string]any{"name": "extra", "type": "string", "length": 40})
	resp, body = doJSON(t, http.MethodPut, url, map[string]any{"fields": fields})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, body)
	}
	after, _ := os.ReadFile(file)
	if !strings.Contains(string(after), "extra") || !strings.Contains(string(after), "synonyms") || !strings.Contains(string(after), "script") {
		t.Errorf("yangi maydon, sinonimlar va skript saqlanishi kerak:\n%s", after)
	}
	// Ishlov skripti va sinonimlar.
	scriptText := "log(1)" + "\n"
	resp, body = doJSON(t, http.MethodPut, url, map[string]any{"fields": fields, "script_inline": scriptText, "synonyms": map[string]any{"ru": "Тест"}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT script: %d %v", resp.StatusCode, body)
	}
	_, body = doJSON(t, http.MethodGet, url, nil)
	if body["script_inline"] != scriptText || body["synonyms"].(map[string]any)["ru"] != "Тест" {
		t.Errorf("skript/sinonim: %v %v", body["script_inline"], body["synonyms"])
	}
	// Noma'lum tur — 400, fayl o'zgarmaydi.
	cur, _ := os.ReadFile(file)
	resp, _ = doJSON(t, http.MethodPut, url, map[string]any{"fields": []any{map[string]any{"name": "x", "type": "bogus"}}})
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri tur: %d", resp.StatusCode)
	}
	if now, _ := os.ReadFile(file); string(now) != string(cur) {
		t.Error("xatoda fayl eski holatida qolishi kerak")
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/fields/role/X", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("qo'llab-quvvatlanmagan tur: %d", resp.StatusCode)
	}
}

// Majburiylik belgisi (Қ3, O153): onec: bloki bor maʼlumotnomaga faqat ixtiyoriy maydon qöşiladi - usiz Savdo'ning mahsulot va
// omborlariga Konfiguratordan heç narsa qöşib bölmasdi. Kaliti kelmagan (eski mijoz) maydonning belgisi özgarmaydi.
func TestConfiguratorFields_Optional(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "catalogs", "zz_goods.yaml")
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte("kind: app\nonec_sources:\n  - {name: buh}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`kind: catalog
name: ZzGoods
attributes:
  - {name: title, type: string, length: 200}
  - {name: note, type: string, length: 20, optional: true}
  - {name: onec_id, type: string, length: 36, optional: true}
indexes:
  - {fields: [onec_id], unique: true}
onec: {source: buh, object: Catalog_X, key: onec_id, fields: {title: Description}}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	url := ts.URL + "/api/v1/configurator/fields/catalog/ZzGoods"
	_, b := doJSON(t, http.MethodGet, url, nil)
	fields, _ := b["fields"].([]any)
	if len(fields) != 3 || fields[0].(map[string]any)["optional"] != false || fields[1].(map[string]any)["optional"] != true {
		t.Fatalf("GET: %v", b)
	}
	put := func(want int, fields ...any) string {
		t.Helper()
		if resp, b := doJSON(t, http.MethodPut, url, map[string]any{"fields": fields}); resp.StatusCode != want {
			t.Fatalf("PUT %v: %d %v", fields, resp.StatusCode, b)
		}
		after, _ := os.ReadFile(file)
		return string(after)
	}
	color := func(set map[string]any) map[string]any {
		f := map[string]any{"name": "color", "type": "string", "length": 50}
		for k, v := range set {
			f[k] = v
		}
		return f
	}
	put(http.StatusBadRequest, append(fields, color(nil))...)
	if got := put(http.StatusOK, append(fields, color(map[string]any{"optional": true}))...); !strings.Contains(got, "name: color") || strings.Count(got, "optional: true") != 3 {
		t.Errorf("ixtiyoriy maydon yozilmadi:\n%s", got)
	}
	// Kalitsiz sörov (eski mijoz) belgini saqlaydi, false - olib taşlaydi.
	if got := put(http.StatusOK, append(fields, color(map[string]any{"length": 60}))...); strings.Count(got, "optional: true") != 3 || !strings.Contains(got, "60") {
		t.Errorf("kalitsiz sörov belgini özgartirdi:\n%s", got)
	}
	put(http.StatusBadRequest, append(fields, color(map[string]any{"optional": false}))...)
	// Yangi bayroqça: optional unda yöq, 1C'dan yangi element false bilan yaratiladi.
	if got := put(http.StatusOK, append(fields, color(map[string]any{"type": "bool", "length": 0}))...); strings.Count(got, "optional: true") != 2 {
		t.Errorf("bool maydonda optional qoldi:\n%s", got)
	}
}

// Maydonning körinadigan nomlari (Қ11, O156): kelmasa özgarmaydi, faylda bori öz yozilişida qoladi, böş xarita olib taşlaydi.
func TestConfiguratorFields_Synonyms(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "catalogs", "zz_goods.yaml")
	const src = `kind: catalog
name: ZzGoods
attributes:
  - name: title
    synonyms: {ru: "Наименование", en: "Name"} # izoh
    type: string
    length: 200
`
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	url := ts.URL + "/api/v1/configurator/fields/catalog/ZzGoods"
	put := func(f map[string]any) string {
		t.Helper()
		for k, v := range map[string]any{"name": "title", "type": "string", "length": 200} {
			f[k] = v
		}
		if resp, b := doJSON(t, http.MethodPut, url, map[string]any{"fields": []any{f}}); resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT: %d %v", resp.StatusCode, b)
		}
		after, _ := os.ReadFile(file)
		return strings.ReplaceAll(string(after), "\r\n", "\n")
	}
	_, b := doJSON(t, http.MethodGet, url, nil)
	if syn, _ := b["fields"].([]any)[0].(map[string]any)["synonyms"].(map[string]any); syn["ru"] != "Наименование" {
		t.Errorf("GET: %v", b["fields"])
	}
	for _, c := range []struct {
		set  map[string]any
		want string
	}{
		{map[string]any{}, `synonyms: {ru: "Наименование", en: "Name"}`},
		{map[string]any{"synonyms": map[string]any{"ru": "Название", "en": "Name", "uz-Cyrl": "Номи"}}, `synonyms: {ru: "Название", en: "Name", uz-Cyrl: "Номи"}`},
		{map[string]any{"synonyms": map[string]any{"en": "Name"}}, `synonyms: {en: "Name"}`},
	} {
		if got := put(c.set); !strings.Contains(got, c.want) {
			t.Errorf("%v:\n%s", c.set, got)
		}
	}
	if got := put(map[string]any{"synonyms": map[string]any{}}); strings.Contains(got, "synonyms") {
		t.Errorf("sinonim olib taşlanmadi:\n%s", got)
	}
	if got := put(map[string]any{"synonyms": map[string]any{"uz-Latn": "Nomi: a", "ru": "Имя"}}); !strings.Contains(got, `synonyms: {ru: "Имя", uz-Latn: "Nomi: a"}`) {
		t.Errorf("yangi sinonim:\n%s", got)
	}
}
