// Package configs - namuna konfiguratsiyalarning umumiy tekşiruvi (kodi yöq, faqat test).
package configs

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
	_ "github.com/Debetuz/irmoqdev/query" // `query:` hisobotlari uçun sörov tili
)

var langs = []string{"ru", "uz-Cyrl", "uz-Latn", "en"}

// oldLatin - eski lotin izlari: sh, ch, o', g', oddiy apostrof va "ts" (yangi yozuv: ş ç ö ğ ʼ, ц -> s). api/i18n_test.go bilan bir xil.
var oldLatin = regexp.MustCompile("(?i)(sh|ch|tsi|['’‘ʻ`])")

var placeholder = regexp.MustCompile(`\{[^{}]*\}`) // {words:amount:cash_account.currency.code} - matn emas

// builtinDates - nomi platformaning özida bor sana parametrlari (api/metadata.go, builtinDateParamSynonyms).
var builtinDates = map[string]bool{
	"Now": true, "Today": true, "MonthStart": true, "From": true, "DateFrom": true, "Begin": true, "NextMonthStart": true,
	"To": true, "DateTo": true, "End": true, "QuarterStart": true, "YearStart": true,
}

// D-F12: foydalanuvçi texnik nomni (profit_tax, BeginOfPeriod) körmasin, özbek lotin yozuvi bir xil bölsin.
func TestNames_TranslatedAndOneAlphabet(t *testing.T) {
	for _, cfg := range []string{"korxona", "savdo"} {
		t.Run(cfg, func(t *testing.T) {
			err := filepath.WalkDir(cfg, func(path string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() || filepath.Ext(path) != ".yaml" {
					return err
				}
				raw, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				var doc yaml.Node
				if err := yaml.Unmarshal(raw, &doc); err != nil {
					return err
				}
				checkNode(t, filepath.ToSlash(path), &doc)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			reg, err := metadata.LoadDir(cfg)
			if err != nil {
				t.Fatal(err)
			}
			for name, rep := range reg.Reports {
				for _, f := range rep.QueryParams() {
					if !builtinDates[f.Name] {
						checkSynonyms(t, "Report."+name+": &"+f.Name, f.Synonyms)
					}
				}
				for _, c := range append(rep.EffectiveSourceFields(), rep.EffectiveColumns()...) {
					if f, ok := rep.Field(c); ok {
						checkSynonyms(t, "Report."+name+": "+c, f.Synonyms)
					}
				}
			}
		})
	}
}

func checkSynonyms(t *testing.T, what string, syn map[string]string) {
	t.Helper()
	var miss []string
	for _, l := range langs {
		if strings.TrimSpace(syn[l]) == "" {
			miss = append(miss, l)
		}
	}
	if len(miss) > 0 {
		t.Errorf("%s: nomi yöq (%s)", what, strings.Join(miss, ", "))
	}
}

// checkNode - `uz-Latn` matnlarining yozuvi va enum qiymatlarining nomlari.
func checkNode(t *testing.T, path string, n *yaml.Node) {
	if n.Kind == yaml.MappingNode {
		m := map[string]*yaml.Node{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			m[n.Content[i].Value] = n.Content[i+1]
		}
		if v := m["uz-Latn"]; v != nil {
			checkLatin(t, path, v)
		}
		if typ, vals := m["type"], m["values"]; typ != nil && typ.Value == "enum" && vals != nil {
			var syn map[string]map[string]string
			if s := m["value_synonyms"]; s != nil {
				if err := s.Decode(&syn); err != nil {
					t.Errorf("%s:%d: %v", path, s.Line, err)
				}
			}
			for _, v := range vals.Content {
				checkSynonyms(t, path+": "+v.Value, syn[v.Value])
			}
		}
	}
	for _, c := range n.Content {
		checkNode(t, path, c)
	}
}

func checkLatin(t *testing.T, path string, n *yaml.Node) {
	if n.Kind == yaml.ScalarNode {
		if bad := oldLatin.FindString(placeholder.ReplaceAllString(n.Value, "")); bad != "" {
			t.Errorf("%s:%d: eski lotin yozuvi (%q): %s", path, n.Line, bad, n.Value)
		}
	}
	for i, c := range n.Content {
		if n.Kind != yaml.MappingNode || i%2 == 1 { // kalitlar (title, heading) - matn emas
			checkLatin(t, path, c)
		}
	}
}

// Tölov uçun hisob (Excel blanki) har tilda bir xil hujjat: har katakda rusça blankdagi yozuvning tarjimasi yoki öşa
// maydonning özi turadi. Katak örni ham tekşiriladi: narx va miqdor ustuni almaşib qolsa test yiqiladi.
func TestInvoiceTemplate_EveryLanguage(t *testing.T) {
	blanks := []string{"InvoiceExcelUzCyrl", "InvoiceExcelUzLatn", "InvoiceExcelEn"}
	words := map[string][]string{ // rusça yozuv -> blanks tartibida
		"Счет на оплату № {number}":  {"Тўлов учун ҳисоб № {number}", "Tölov uçun hisob № {number}", "Invoice No. {number}"},
		"Дата печати: {today}":       {"Чоп этилган сана: {today}", "Çop etilgan sana: {today}", "Print date: {today}"},
		"Покупатель:":                {"Харидор:", "Xaridor:", "Customer:"},
		"Склад:":                     {"Омбор:", "Ombor:", "Warehouse:"},
		"Товар":                      {"Товар", "Tovar", "Item"},
		"Кол-во":                     {"Миқдор", "Miqdor", "Quantity"},
		"Цена":                       {"Нарх", "Narx", "Price"},
		"Сумма":                      {"Сумма", "Summa", "Amount"},
		"НДС %":                      {"ҚҚС %", "QQS %", "VAT %"},
		"НДС":                        {"ҚҚС", "QQS", "VAT"},
		"Итого:":                     {"Жами:", "Jami:", "Total:"},
		"Руководитель: ____________": {"Раҳбар: ____________", "Rahbar: ____________", "Director: ____________"},
		"Бухгалтер: ____________":    {"Ҳисобчи: ____________", "Hisobçi: ____________", "Accountant: ____________"},
	}
	under := map[string]string{ // ustun nomi -> ostidagi maydon
		"Товар": "{rows.item}", "Кол-во": "{rows.quantity}", "Цена": "{rows.price}", "Сумма": "{rows.amount}", "НДС %": "{rows.vat_rate}", "НДС": "{rows.vat_amount}",
	}
	for _, cfg := range []string{"korxona", "savdo"} {
		reg, err := metadata.LoadDir(cfg)
		if err != nil {
			t.Fatal(err)
		}
		grids := map[string][][]string{}
		for _, pf := range reg.Documents["Sale"].PrintForms {
			if pf.TemplateData == nil {
				continue
			}
			if grids[pf.Name], err = xlsx.Read(pf.TemplateData, 100); err != nil {
				t.Fatal(err)
			}
		}
		seen := map[string]bool{}
		for r, row := range grids["InvoiceExcel"] {
			for c, ru := range row {
				if words[ru] != nil {
					seen[ru] = true
				}
				if f := under[ru]; f != "" && !strings.HasPrefix(grids["InvoiceExcel"][r+1][c], f) {
					t.Errorf("%s: «%s» ustuni ostida %q", cfg, ru, grids["InvoiceExcel"][r+1][c])
				}
				for i, name := range blanks {
					want := ru
					if words[ru] != nil {
						want = words[ru][i]
					}
					got := "(katak yöq)"
					if g := grids[name]; r < len(g) && c < len(g[r]) {
						got = g[r][c]
					}
					if got != want {
						t.Errorf("%s: %s blanki, %d-qator %d-ustun: %q, kutilgan %q", cfg, name, r+1, c+1, got, want)
					}
				}
			}
		}
		if len(seen) != len(words) {
			t.Errorf("%s: rusça blankda %d ta yozuv topildi, kutilgan %d", cfg, len(seen), len(words))
		}
		for _, name := range blanks {
			if len(grids[name]) != len(grids["InvoiceExcel"]) {
				t.Errorf("%s: %s blankida ortiqça yoki yetişmagan qator", cfg, name)
			}
		}
	}
}
