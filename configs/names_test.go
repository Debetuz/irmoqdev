// Package configs - namuna konfiguratsiyalarning umumiy tekşiruvi (kodi yöq, faqat test).
package configs

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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

// Hisob-faktura Excel blanki har tilda bor: blankning öz yozuvlari tanlangan tilda, maydonlari hammasida bir xil.
func TestInvoiceTemplate_EveryLanguage(t *testing.T) {
	forms := map[string][]string{ // şakl nomi -> blankdagi yozuvlar
		"InvoiceExcel":       {"Счет на оплату № {number}", "Покупатель:", "Товар", "Кол-во", "НДС", "Итого:"},
		"InvoiceExcelUzCyrl": {"Ҳисоб-фактура № {number}", "Харидор:", "Омбор:", "Миқдор", "ҚҚС", "Жами:"},
		"InvoiceExcelUzLatn": {"Hisob-faktura № {number}", "Xaridor:", "Ombor:", "Miqdor", "QQS", "Jami:"},
		"InvoiceExcelEn":     {"Invoice No. {number}", "Customer:", "Warehouse:", "Quantity", "VAT", "Total:"},
	}
	cyrillic := regexp.MustCompile(`[А-Яа-яЎўҚқҒғҲҳЁё]`)
	for _, cfg := range []string{"korxona", "savdo"} {
		reg, err := metadata.LoadDir(cfg)
		if err != nil {
			t.Fatal(err)
		}
		tpl := map[string][]byte{}
		for _, pf := range reg.Documents["Sale"].PrintForms {
			tpl[pf.Name] = pf.TemplateData
		}
		base, err := xlsx.Placeholders(tpl["InvoiceExcel"])
		if err != nil {
			t.Fatal(err)
		}
		for name, want := range forms {
			if tpl[name] == nil {
				t.Errorf("%s: Sale.%s blanki yöq", cfg, name)
				continue
			}
			grid, err := xlsx.Read(tpl[name], 100)
			if err != nil {
				t.Fatal(err)
			}
			var text strings.Builder
			for _, row := range grid {
				text.WriteString(strings.Join(row, "|") + "\n")
			}
			for _, w := range want {
				if !strings.Contains(text.String(), w) {
					t.Errorf("%s: %s blankida %q yöq:\n%s", cfg, name, w, text.String())
				}
			}
			if latin := name == "InvoiceExcelUzLatn" || name == "InvoiceExcelEn"; latin && cyrillic.MatchString(text.String()) {
				t.Errorf("%s: %s blankida kirill yozuvi qolgan:\n%s", cfg, name, text.String())
			}
			if got, err := xlsx.Placeholders(tpl[name]); err != nil || !slices.Equal(got, base) {
				t.Errorf("%s: %s maydonlari %v, asosiy blankda %v (%v)", cfg, name, got, base, err)
			}
		}
	}
}
