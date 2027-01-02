package api

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
)

// Interfeys tillari (2026-09-19): katalog butunligi, endpoint'lar, til paketlari.

func loadCore(t *testing.T, tag string) map[string]string {
	t.Helper()
	m := coreCatalog(tag)
	if m == nil {
		t.Fatalf("yadro katalogi topilmadi: %s", tag)
	}
	return m
}

var placeholderRe = regexp.MustCompile(`\{[^}]*\}`)

// Barcha yadro kataloglarida kalitlar to'plami VA har kalitdagi {o'rinbosarlar}
// bir xil bo'lishi shart — aks holda biror tilda matn yo'qolib yoki buzilib qoladi.
func TestI18n_CoreCatalogsParity(t *testing.T) {
	en := loadCore(t, "en")
	for _, l := range coreLanguages {
		cat := loadCore(t, l.Tag)
		for k, enV := range en {
			v, ok := cat[k]
			if !ok {
				t.Errorf("%s: %q kaliti yo'q", l.Tag, k)
				continue
			}
			if strings.TrimSpace(v) == "" {
				t.Errorf("%s: %q bo'sh", l.Tag, k)
			}
			a, b := placeholderRe.FindAllString(enV, -1), placeholderRe.FindAllString(v, -1)
			sort.Strings(a)
			sort.Strings(b)
			if strings.Join(a, ",") != strings.Join(b, ",") {
				t.Errorf("%s: %q o'rinbosarlari en bilan mos emas: %v != %v", l.Tag, k, b, a)
			}
		}
		for k := range cat {
			if _, ok := en[k]; !ok {
				t.Errorf("%s: %q kaliti en'da yo'q (en — manba)", l.Tag, k)
			}
		}
	}
}

// Yangi o'zbek lotin alifbosida sh/ch/o'/g' raqamlari (digraflar) bo'lmasligi
// kerak: ş, ç, ö, ğ ishlatiladi; tutuq belgisi — U+02BC (ASCII ' EMAS).
func TestI18n_UzLatnUsesNewAlphabet(t *testing.T) {
	// alfavit.uz (2026): ' va ’ o'rniga tutuq ʼ (U+02BC); o'zlashma so'zlarda ц -> s (-tsiya -> -siya).
	bad := regexp.MustCompile("(?i)(sh|ch|o'|g'|'|’|ʻ|tsiya|tsion)")
	for k, v := range loadCore(t, "uz-Latn") {
		text := placeholderRe.ReplaceAllString(v, "")
		text = strings.NewReplacer("irmoqapi -schema", "", "CSV", "", "PDF", "", "YAML", "", "IRMOQ", "", "Launcher", "", "Shift+F11", "").Replace(text)
		if m := bad.FindString(text); m != "" {
			t.Errorf("uz-Latn %q eski alifbo izini saqlagan (%q): %s", k, m, v)
		}
	}
}

// cfgKeepRe — Konfigurator matnlaridagi o'zgarmas atamalar (kind nomlari, klavishlar,
// YAML kalitlari): ular tarjima qilinmaydi.
var cfgKeepRe = regexp.MustCompile(`Ctrl\+Enter|Enter|Catalog|Document|Report|Ctrl\+S|group_by|totals|decimal|runtime|Monaco|\.tengo|\.yaml|documents/x\.tengo|StockReport|Products|Order|RLS|Tengo|progress|tests/|Ctrl|Shift\+F11|F5|F1[01]|http, (?:mail, )?ai|\bID\b`)

// Kirill katalogda lotin harflari qolmasligi kerak (qisqartmalar va o'rinbosarlardan tashqari).
func TestI18n_UzCyrlHasNoLatinLetters(t *testing.T) {
	latin := regexp.MustCompile(`[A-Za-z]`)
	for k, v := range loadCore(t, "uz-Cyrl") {
		if strings.HasPrefix(k, "fmt.") { // YYYY/MM/DD — sana namunasi tokenlari
			continue
		}
		text := placeholderRe.ReplaceAllString(v, "")
		text = strings.NewReplacer("irmoqapi -schema", "", "CSV", "", "PDF", "", "Excel", "", "PNG", "", "JPG", "", "A4", "", "YAML", "", "IRMOQ", "", "1C", "", "PostgreSQL", "", "SQLite", "", "-transfer-to", "", "DSN", "", "JSON", "", "Debugger", "", "LIMIT", "", "OpenAPI", "", "API", "", "Bearer", "", "Ctrl+C", "", "Ctrl+V", "", "OData", "", "http://server/Buh", "", "/odata/standard.odata", "", "app.yaml onec_sources", "", "INSERT", "", "UPDATE", "", "DELETE", "", "before_write", "", "HTML", "", "Go ", "", "S3", "", "Launcher", "", "Markdown", "", "pos:", "", "F2", "", "F4", "", "Del", "", "Esc", "").Replace(text)
		if strings.HasPrefix(k, "cfg.") { // Konfigurator: kind va sxema kalitlari — o'zgarmas texnik atamalar
			text = cfgKeepRe.ReplaceAllString(text, "")
		}
		if latin.MatchString(text) {
			t.Errorf("uz-Cyrl %q ichida lotin harfi bor: %s", k, v)
		}
	}
}

func testI18nServer(t *testing.T, mutate func(*Server)) *httptest.Server {
	t.Helper()
	srv := NewServer(demoSchema(t), nil)
	if mutate != nil {
		mutate(srv)
	}
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	return ts
}

func TestI18n_IndexDefaultsToRussian(t *testing.T) {
	ts := testI18nServer(t, nil)
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/i18n", nil)
	if resp.StatusCode != http.StatusOK || body["default"] != "ru" {
		t.Fatalf("standart til ru bo'lishi kerak: %d %v", resp.StatusCode, body)
	}
	langs, _ := body["languages"].([]any)
	if len(langs) != 4 || langs[0].(map[string]any)["tag"] != "ru" {
		t.Errorf("4 ta yadro tili, ru birinchi: %v", langs)
	}
}

func TestI18n_DefaultLangConfigurable(t *testing.T) {
	ts := testI18nServer(t, func(s *Server) { s.DefaultLang = "uz-Latn" })
	_, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/i18n", nil)
	if body["default"] != "uz-Latn" {
		t.Errorf("uz-Latn standart bo'lishi kerak: %v", body["default"])
	}
	// Noma'lum til — jim ravishda ru'ga qaytadi (server ishga tushmay qolmasin).
	ts2 := testI18nServer(t, func(s *Server) { s.DefaultLang = "zz" })
	_, body = doJSON(t, http.MethodGet, ts2.URL+"/api/v1/i18n", nil)
	if body["default"] != "ru" {
		t.Errorf("noma'lum til ru'ga qaytishi kerak: %v", body["default"])
	}
}

func TestI18n_CatalogEndpoint(t *testing.T) {
	ts := testI18nServer(t, nil)
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/i18n/ru.json", nil)
	if resp.StatusCode != http.StatusOK || body["nav.home"] != "Главная" {
		t.Fatalf("ru.json: %d %v", resp.StatusCode, body["nav.home"])
	}
	for _, bad := range []string{"xx.json", "ru", "..%2Fx.json"} {
		if resp, _ = doJSON(t, http.MethodGet, ts.URL+"/api/v1/i18n/"+bad, nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s: 404 kutilgandi, %d", bad, resp.StatusCode)
		}
	}
}

// Sxema papkasidagi til paketi: yangi til (kk) qo'shiladi, yadro tilining
// kalitlari esa paket bilan qayta yoziladi.
func TestI18n_LanguagePack(t *testing.T) {
	pack := fstest.MapFS{
		"i18n/kk.json": &fstest.MapFile{Data: mustJSON(t, map[string]string{"_name": "Қазақша", "nav.home": "Басты бет"})},
		"i18n/ru.json": &fstest.MapFile{Data: mustJSON(t, map[string]string{"nav.home": "Начало"})},
	}
	ts := testI18nServer(t, func(s *Server) { s.PackFS = pack; s.DefaultLang = "kk" })

	_, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/i18n", nil)
	if body["default"] != "kk" {
		t.Errorf("paketdagi til standart bo'la olishi kerak: %v", body["default"])
	}
	found := false
	for _, l := range body["languages"].([]any) {
		lm := l.(map[string]any)
		if lm["tag"] == "kk" {
			found = lm["name"] == "Қазақша" && lm["pack"] == true
		}
	}
	if !found {
		t.Errorf("kk paketi ro'yxatda bo'lishi kerak: %v", body["languages"])
	}
	_, kk := doJSON(t, http.MethodGet, ts.URL+"/api/v1/i18n/kk.json", nil)
	if kk["nav.home"] != "Басты бет" {
		t.Errorf("kk.json: %v", kk)
	}
	// ru: paket nav.home'ni qayta yozadi, qolgan kalitlar yadrodan.
	_, ru := doJSON(t, http.MethodGet, ts.URL+"/api/v1/i18n/ru.json", nil)
	if ru["nav.home"] != "Начало" || ru["nav.documents"] != "Документы" {
		t.Errorf("ru birlashuvi: %v %v", ru["nav.home"], ru["nav.documents"])
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Xato kodlari (2026-09-19, i18n 3-bosqich): classify'dagi kodlar to'plami va
// kataloglardagi `err.<kod>` kalitlari BIR XIL bo'lishi shart.
func TestI18n_ErrorCodesMatchCatalog(t *testing.T) {
	en := loadCore(t, "en")
	want := map[string]bool{}
	for _, c := range errorCodes {
		want["err."+c] = true
		if _, ok := en["err."+c]; !ok {
			t.Errorf("katalogda %q yo'q", "err."+c)
		}
	}
	for k := range en {
		if strings.HasPrefix(k, "err.") && !want[k] {
			t.Errorf("%q katalogda bor, lekin errorCodes'da yo'q", k)
		}
	}
}

// Ruscha ot songa qarab turlanadi ("у 1 элементов" böladi), shuning uçun son otdan keyin yoziladi: "документов: {n}" (O197).
// Bundan mustasno - doimiy çegara ("первые {n} строк"), u hech qaçon 1 emas.
func TestI18n_RussianCounts(t *testing.T) {
	limits := map[string]bool{"query.dml_sample": true, "report.first_rows": true, "onec.dsync_limit": true, "cfg.find_more": true}
	bad := regexp.MustCompile(`\{n\} [а-яё]+`)
	for k, v := range loadCore(t, "ru") {
		if m := bad.FindString(v); m != "" && !limits[k] && m != "{n} из" && m != "{n} не" {
			t.Errorf("%s: %q - sondan keyin ot turlanmaydi: %s", k, m, v)
		}
	}
}

// Raqam/sana namunalari (2026-09-19): har yadro tilida bor va yaroqli — aks holda
// UI'da fmtDec()/wall() buziladi.
func TestI18n_FormatKeys(t *testing.T) {
	for _, l := range coreLanguages {
		cat := loadCore(t, l.Tag)
		if d := cat["fmt.decimal"]; d != "," && d != "." {
			t.Errorf("%s: fmt.decimal = %q (\",\" yoki \".\" kutilgan)", l.Tag, d)
		}
		if g := cat["fmt.group"]; g == cat["fmt.decimal"] || (g != "space" && len(g) != 1) {
			t.Errorf("%s: fmt.group = %q (\"space\" yoki bitta belgi, kasr ajratgichidan farqli bo'lishi kerak)", l.Tag, g)
		}
		date := cat["fmt.date"]
		for _, tok := range []string{"YYYY", "MM", "DD"} {
			if strings.Count(date, tok) != 1 {
				t.Errorf("%s: fmt.date = %q — %s tokeni aynan bir marta bo'lishi kerak", l.Tag, date, tok)
			}
		}
	}
}

// Sxema sinonimlari (Savdo va demo) ham yangi alifboda bo'lishi kerak (2026-12-01, alfavit.uz).
func TestSchemaSynonyms_UzLatnNewAlphabet(t *testing.T) {
	bad := regexp.MustCompile("(?i)(sh|ch|o'|g'|'|’|ʻ|tsiya|tsion)")
	val := regexp.MustCompile(`uz-Latn: (?:"([^"\n]*)"|([^,}\n"]+))`)
	for _, root := range []string{filepath.Join("..", "configs", "savdo"), filepath.Join("..", "cmd", "irmoqdemo", "schema")} {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".yaml") {
				return err
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			for _, m := range val.FindAllStringSubmatch(string(data), -1) {
				v := m[1] + m[2]
				if w := bad.FindString(strings.NewReplacer("IRMOQ", "", "CSV", "").Replace(v)); w != "" {
					t.Errorf("%s: uz-Latn %q eski imlo (%q)", p, v, w)
				}
			}
			return nil
		})
	}
}
