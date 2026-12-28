package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Forma dizayneri (2026-09-18) — strukturalangan JSON orqali `form:`
// bo'limini YAML faylga yozish/o'chirish. Demo sxemaning `name: Items`
// katalogi `catalogs/items.yaml` (kichik harf) faylda yashaydi — bu
// findSchemaFile'ning katta-kichik harfga sezgir BO'LMAGAN qidiruvini
// ham sinaydi (aniq nom bilan fayl topilmasa).

func TestConfiguratorForm_SetGetDelete(t *testing.T) {
	ts, dir := testConfiguratorServer(t)

	payload := map[string]any{
		"groups": []map[string]any{
			{"title": "Asosiy", "fields": []string{"title", "unit"}, "columns": 2, "page": "Umumiy"},
		},
	}
	resp, body := doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/catalogs/Items/form", payload)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT form: %d %v", resp.StatusCode, body)
	}

	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatalf("yozilgan sxema noto'g'ri: %v", err)
	}
	c, ok := reg.Catalogs["Items"]
	if !ok || c.Form == nil || len(c.Form.Groups) != 1 || c.Form.Groups[0].Columns != 2 || c.Form.Groups[0].Page != "Umumiy" {
		t.Fatalf("Items.Form kutilganidek emas: %+v", c.Form)
	}

	// Faylning qolgan qismi (masalan `price` atributi) saqlanib qolgani —
	// yaml.Node qisman tahriri qolgan kalitlarga tegmasligi kerak.
	if _, ok := c.Attr("price"); !ok {
		t.Error("mavjud 'price' atributi yo'qolgan (form yozish boshqa kalitlarga tegmasligi kerak edi)")
	}

	// Noto'g'ri forma (mavjud bo'lmagan maydon) — 400, fayl ESKI holatiga qaytadi.
	bad := map[string]any{"groups": []map[string]any{{"fields": []string{"notfound"}}}}
	resp, body = doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/catalogs/Items/form", bad)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("noto'g'ri forma: 400 kutilgandi, olingani %d %v", resp.StatusCode, body)
	}
	if reg, err = metadata.LoadDir(dir); err != nil {
		t.Fatalf("noto'g'ri PUT'dan keyin sxema buzilgan: %v", err)
	}
	if reg.Catalogs["Items"].Form == nil || len(reg.Catalogs["Items"].Form.Groups) != 1 {
		t.Error("noto'g'ri PUT'dan keyin eski forma saqlanmagan")
	}

	// O'chirish — guruhlar va ustunlar yo'qoladi; HTML bloklar (demo Items: Card) saqlanadi.
	resp, body = doJSON(t, http.MethodDelete, ts.URL+"/api/v1/configurator/catalogs/Items/form", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE form: %d %v", resp.StatusCode, body)
	}
	if reg, err = metadata.LoadDir(dir); err != nil || reg.Catalogs["Items"].Form == nil || len(reg.Catalogs["Items"].Form.Groups) != 0 || len(reg.Catalogs["Items"].Form.HTML) != 1 {
		t.Fatalf("o'chirishdan keyin faqat HTML blok qolishi kerak edi: %v, %v", reg.Catalogs["Items"].Form, err)
	}

	// Ikkinchi DELETE — form allaqachon yo'q, xato emas (idempotent).
	resp, _ = doJSON(t, http.MethodDelete, ts.URL+"/api/v1/configurator/catalogs/Items/form", nil)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("takroriy DELETE: 200 kutilgandi, olingani %d", resp.StatusCode)
	}
}

func TestConfiguratorForm_Document_SectionsColumns(t *testing.T) {
	ts, dir := testConfiguratorServer(t)

	payload := map[string]any{
		"groups": []map[string]any{
			{"fields": []string{"customer"}},
		},
		"sections": map[string]any{
			"rows": map[string]any{"columns": []string{"item", "quantity"}},
		},
	}
	resp, body := doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/documents/Sale/form", payload)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT form: %d %v", resp.StatusCode, body)
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatalf("sxema noto'g'ri: %v", err)
	}
	d := reg.Documents["Sale"]
	if d.Form == nil || len(d.Form.Groups) != 1 {
		t.Fatalf("Sale.Form.Groups: %+v", d.Form)
	}
	sec, ok := d.Form.Sections["rows"]
	if !ok || len(sec.Columns) != 2 {
		t.Fatalf("Sale.Form.Sections[rows]: %+v (ok=%v)", sec, ok)
	}
}

func TestConfiguratorForm_UnknownObject(t *testing.T) {
	ts, _ := testConfiguratorServer(t)
	resp, body := doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/catalogs/NotFound/form",
		map[string]any{"groups": []map[string]any{}})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("noma'lum katalog: 400 kutilgandi, olingani %d %v", resp.StatusCode, body)
	}
}

func TestConfiguratorForm_DisabledWithoutSchemaDir(t *testing.T) {
	srv := NewServer(demoSchema(t), nil)
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	resp, body := doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/catalogs/Items/form", map[string]any{"groups": []map[string]any{}})
	if resp.StatusCode != http.StatusNotImplemented {
		t.Fatalf("501 kutilgandi, olingani %d %v", resp.StatusCode, body)
	}
}

// findSchemaFile'ning katta-kichik harfga sezgir bo'lmagan qidiruvini
// AYNAN shu funksiya darajasida ham tekshiramiz (demo sxemada
// `catalogs/items.yaml` — kichik harf, `name: Items` — katta harf).
func TestFindSchemaFile_CaseInsensitive(t *testing.T) {
	dir := copySchemaToTemp(t)
	if _, err := os.Stat(filepath.Join(dir, "catalogs", "items.yaml")); err != nil {
		t.Fatalf("demo sxema kutilganidek emas: %v", err)
	}
	got, err := findSchemaFile(os.DirFS(dir), "catalogs", "Items")
	if err != nil {
		t.Fatalf("findSchemaFile: %v", err)
	}
	// Windows'da NTFS katta-kichik harfga sezgir emas, shuning uchun aniq
	// "Items.yaml" so'rovi ham to'g'ridan-to'g'ri topilishi mumkin — faqat
	// katta-kichik harfsiz solishtiramiz (ikkala platformada ham to'g'ri).
	if !strings.EqualFold(got, "catalogs/items.yaml") {
		t.Errorf("kutilgan catalogs/items.yaml (katta-kichik harfsiz), olingani %s", got)
	}
	if _, err := findSchemaFile(os.DirFS(dir), "catalogs", "MavjudEmas"); err == nil {
		t.Error("mavjud bo'lmagan nom uchun xato kutilgandi")
	}
}

// GET .../form DISKDAGI joriy holatni qaytaradi (ishlayotgan serverning
// xotiradagi s.Reg'i esa jarayon boshida yuklangan va o'zgarmas) — dizayner
// saqlangan formani qayta ochganda eski holatni ko'rmasligi uchun.
func TestConfiguratorForm_GetReflectsDiskNotStaleRegistry(t *testing.T) {
	ts, _ := testConfiguratorServer(t)

	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/catalogs/Items/form", nil)
	// Demo Items'da faqat HTML blok bor (form.html: Card), guruhlar yo'q.
	if f0, _ := body["form"].(map[string]any); resp.StatusCode != http.StatusOK || f0 == nil || len(f0["groups"].([]any)) != 0 {
		t.Fatalf("boshida guruhsiz form kutilgan edi: %d %v", resp.StatusCode, body)
	}
	if f, _ := body["fields"].([]any); len(f) != 4 {
		t.Fatalf("Items 4 ta maydonli bo'lishi kerak: %v", body["fields"])
	}

	payload := map[string]any{"groups": []map[string]any{{"title": "Asosiy", "fields": []string{"title", "unit"}, "columns": 2}}}
	if resp, body = doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/catalogs/Items/form", payload); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, body)
	}

	resp, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/catalogs/Items/form", nil)
	form, _ := body["form"].(map[string]any)
	groups, _ := form["groups"].([]any)
	if resp.StatusCode != http.StatusOK || len(groups) != 1 {
		t.Fatalf("saqlangandan keyin GET yangi formani ko'rsatishi kerak: %d %v", resp.StatusCode, body)
	}
	if hb, _ := form["html"].([]any); len(hb) != 1 {
		t.Fatalf("dizayner HTML blokni saqlab qolishi kerak edi: %v", form)
	}
	// "Formani tozalash" ham HTML blokni o'chirmaydi.
	if resp, body = doJSON(t, http.MethodDelete, ts.URL+"/api/v1/configurator/catalogs/Items/form", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE: %d %v", resp.StatusCode, body)
	}
	_, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/catalogs/Items/form", nil)
	if f2, _ := body["form"].(map[string]any); f2 == nil || len(f2["groups"].([]any)) != 0 || len(f2["html"].([]any)) != 1 {
		t.Fatalf("tozalashdan keyin faqat HTML blok qolishi kerak: %v", body["form"])
	}

	// Ishlayotgan reyestr (metadata endpoint'i) hamon eski — dizayner shunga
	// tayanmasligining sababi.
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	for _, c := range meta["catalogs"].([]any) {
		if cm := c.(map[string]any); cm["name"] == "Items" && cm["form"] != nil && len(cm["form"].(map[string]any)["groups"].([]any)) != 0 {
			t.Error("ishlayotgan reyestrda form paydo bo'lmasligi kerak edi (restart talab qilinadi)")
		}
	}

	resp, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/documents/Sale/form", nil)
	if resp.StatusCode != http.StatusOK || len(body["sections"].([]any)) != 1 {
		t.Fatalf("Sale GET: %d %v", resp.StatusCode, body)
	}
	if resp, _ = doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/catalogs/NotFound/form", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("noma'lum katalog: 404 kutilgandi, %d", resp.StatusCode)
	}
}

// Tuzilmasiz sörov faqat `form.gap` ni özgartiradi: guruhlar va izohlar faylda qoladi, `gap` siz sörov uni olib taşlaydi.
func TestConfiguratorForm_GapOnly(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	path := filepath.Join(dir, "documents", "receipt.yaml")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const groups = "- {title: Kimdan, fields: [supplier]} # izoh"
	put := func(body map[string]any) string {
		t.Helper()
		if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/documents/Receipt/form", body); resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT %v: %d %v", body, resp.StatusCode, b)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if got := put(map[string]any{"gap": 12}); !strings.Contains(got, "form:\n  gap: 12") {
		t.Errorf("formasiz hujjatga oraliq yozilmadi:\n%s", got)
	}
	if got := put(map[string]any{}); strings.Contains(got, "form:") {
		t.Errorf("böş form qoldi:\n%s", got)
	}
	if err := os.WriteFile(path, append(src, []byte("\nform:\n  groups:\n    "+groups+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		body map[string]any
		gap  bool
	}{{map[string]any{"gap": 12}, true}, {map[string]any{"gap": 0}, true}, {map[string]any{}, false}} {
		if got := put(c.body); !strings.Contains(got, groups) || strings.Contains(got, "gap:") != c.gap {
			t.Errorf("%v: guruhlar yoki oraliq notöğri:\n%s", c.body, got[strings.Index(got, "form:"):])
		}
	}
	if resp, _ := doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/documents/Receipt/form", map[string]any{"gap": 13}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("rad etilişi kerak bölgan oraliq: %d", resp.StatusCode)
	}
}
