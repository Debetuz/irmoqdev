package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/llm"
)

// B56: Konfiguratordagi SI yordamçi - takliflar yozilmaydi, apply bir yo'la yozadi va tekşiradi, xatoda hech narsa qolmaydi.
func TestConfiguratorAI_ProposeAndApply(t *testing.T) {
	fake := &scriptedAI{}
	ts, dir := testConfiguratorServerWith(t, func(s *Server) {
		s.AIClient = func(llm.Config) (llm.Client, error) { return fake, nil }
	})
	base := ts.URL + "/api/v1"
	if resp, b := doJSON(t, http.MethodPut, base+"/ai/settings", map[string]any{"enabled": true, "protocol": "anthropic", "model": "m", "api_key": "k"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("ai/settings: %d %v", resp.StatusCode, b)
	}
	brands := "kind: catalog\nname: Brands\nattributes:\n  - name: title\n    type: string\n    length: 100\n"
	broken := "kind: catalog\nname: Broken\nattributes:\n  - name: x\n    type: nosuchtype\n"
	args := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	fake.calls = [][2]string{
		{"list_files", `{}`},
		{"read_file", args(map[string]string{"path": "catalogs/units.yaml"})},
		{"read_file", args(map[string]string{"path": "../secret.yaml"})},
		{"propose_file", args(map[string]string{"path": "catalogs/brands.yaml", "content": brands})},
		{"propose_file", args(map[string]string{"path": "catalogs/broken.yaml", "content": broken})},
		{"read_file", args(map[string]string{"path": "catalogs/brands.yaml"})},
	}
	resp, out := doJSON(t, "POST", base+"/configurator/ai", map[string]any{"prompt": "Brendlar ma'lumotnomasini qo'sh"})
	if resp.StatusCode != 200 {
		t.Fatalf("ai: %d %v", resp.StatusCode, out)
	}
	text := out["text"].(string)
	for _, want := range []string{"catalogs/units.yaml", "kind: catalog", "noto'g'ri fayl yo'li", "Sxema tekşiruvi: OK", "tekşiruvidan ötmadi", "name: Brands"} {
		if !strings.Contains(text, want) {
			t.Fatalf("asbob natijasida %q yöq:\n%s", want, text)
		}
	}
	props := out["proposals"].([]any)
	if len(props) != 2 || props[0].(map[string]any)["path"] != "catalogs/brands.yaml" || props[0].(map[string]any)["created"] != true {
		t.Fatalf("takliflar: %v", props)
	}
	if out["check"] == "" {
		t.Fatal("buzuq taklif bilan umumiy tekşiruv xato berişi kerak edi")
	}
	if _, err := os.Stat(filepath.Join(dir, "catalogs", "brands.yaml")); err == nil {
		t.Fatal("taklif qabul qilinmasdan yozilib qoldi")
	}
	if !strings.Contains(fake.last.System, "Nothing is written until the administrator accepts") {
		t.Fatal("tizim ko'rsatmasi berilmadi")
	}

	// Buzuq fayl bilan apply - hech narsa yozilmaydi.
	resp, b := doJSON(t, "POST", base+"/configurator/ai/apply", map[string]any{"files": []map[string]string{
		{"path": "catalogs/brands.yaml", "content": brands}, {"path": "catalogs/broken.yaml", "content": broken}}})
	if resp.StatusCode != 400 {
		t.Fatalf("buzuq apply: %d %v", resp.StatusCode, b)
	}
	for _, f := range []string{"brands.yaml", "broken.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, "catalogs", f)); err == nil {
			t.Fatalf("%s qaytarilmadi", f)
		}
	}
	// Faqat yaroqli taklif - yoziladi; ▶ dan keyin menyuda.
	resp, b = doJSON(t, "POST", base+"/configurator/ai/apply", map[string]any{"files": []map[string]string{{"path": "catalogs/brands.yaml", "content": brands}}})
	if resp.StatusCode != 200 {
		t.Fatalf("apply: %d %v", resp.StatusCode, b)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "catalogs", "brands.yaml")); string(data) != brands {
		t.Fatalf("yozilgan mazmun: %q", data)
	}
	if resp, b := doJSON(t, "POST", base+"/configurator/reload", map[string]any{}); resp.StatusCode != 200 {
		t.Fatalf("reload: %d %v", resp.StatusCode, b)
	}
	if resp, _ := doJSON(t, "GET", base+"/catalogs/Brands", nil); resp.StatusCode != 200 {
		t.Fatalf("yangi ma'lumotnoma işlamayapti: %d", resp.StatusCode)
	}
	// Yöl tekşiruvi va bo'ş tavsif.
	if resp, _ := doJSON(t, "POST", base+"/configurator/ai/apply", map[string]any{"files": []map[string]string{{"path": "../x.yaml", "content": "a"}}}); resp.StatusCode != 400 {
		t.Fatalf("yöl: %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, "POST", base+"/configurator/ai", map[string]any{"prompt": " "}); resp.StatusCode != 400 {
		t.Fatalf("bo'ş prompt: %d", resp.StatusCode)
	}
}
