package metadata

// Forma buyruqlari (2026-12-07, P2: 1C "команды формы" - "Qoldiq bo'yicha to'ldirish", "Narxlarni qayta hisoblash").
// Hujjat YAML'ida:
//
//	form_commands:
//	  - name: fill_by_balance
//	    synonyms: {ru: "Заполнить по остаткам", uz-Latn: "Qoldiq böyiça töldiriş"}
//	    script: |
//	      set_rows("rows", query.run("SELECT b.item AS item, b.quantity_balance AS quantity FROM Register.Stock.Balance(&D) AS b", {D: header.date}))
//
// Skript on_change bilan bir xil muhitda bajariladi (header, section_rows, set_header, set_rows, add_row,
// clear_rows, query, constants); natija formaga qo'llanadi, bazaga hech narsa yozilmaydi.
//
// Forma taymeri (2026-12-31; 1C "ПодключитьОбработчикОжидания"): `every: 10s` bölsa şu buyruq forma oçiq turganda özi ham
// takrorlanadi, skriptdagi stop_timer() uni töxtatadi. `button: false` - tugmasiz, faqat vaqt böyiça.

import (
	"strings"
	"time"
)

// Taymer oralig'i çegaralari: 1 soniyadan tez sörov serverni bekorga band qiladi, bir kundan uzoği formada maʼnosiz.
const (
	minCommandEvery = time.Second
	maxCommandEvery = 24 * time.Hour
)

// FormCommandDef — bitta forma buyrug'i.
type FormCommandDef struct {
	Name     string
	Synonyms LocalizedString
	Script   string
	Every    time.Duration // 0 - faqat tugma bilan
	NoButton bool          // `button: false`
}

type rawFormCommand struct {
	Name     string            `yaml:"name"`
	Synonyms map[string]string `yaml:"synonyms"`
	Script   string            `yaml:"script"`
	Every    *string           `yaml:"every"`
	Button   *bool             `yaml:"button"` // nil = true
}

func parseFormCommands(el errorList, docName string, raw []rawFormCommand) []FormCommandDef {
	var out []FormCommandDef
	seen := map[string]bool{}
	for i, rc := range raw {
		p := "form_commands"
		if !identRe.MatchString(rc.Name) {
			el.addf(p, "Document.%s: %d-buyruq nomi %q noto'g'ri (lotin harf, raqam, _)", docName, i+1, rc.Name)
			continue
		}
		if seen[strings.ToLower(rc.Name)] {
			el.addf(p, "Document.%s: buyruq %s takrorlangan", docName, rc.Name)
			continue
		}
		seen[strings.ToLower(rc.Name)] = true
		if strings.TrimSpace(rc.Script) == "" {
			el.addf(p, "Document.%s: buyruq %s: script bo'sh", docName, rc.Name)
			continue
		}
		var every time.Duration
		if rc.Every != nil {
			d, err := time.ParseDuration(*rc.Every)
			if err != nil || d < minCommandEvery || d > maxCommandEvery {
				el.addf(p, "Document.%s: buyruq %s: every: %q - 1s dan 24h gaça davomiylik bölişi kerak (masalan 10s, 5m)", docName, rc.Name, *rc.Every)
				continue
			}
			every = d
		}
		if rc.Button != nil && !*rc.Button && every == 0 {
			el.addf(p, "Document.%s: buyruq %s: button: false faqat every bilan - aks holda buyruq heç qaçon bajarilmaydi", docName, rc.Name)
			continue
		}
		out = append(out, FormCommandDef{
			Name:     rc.Name,
			Synonyms: parseSynonyms(el, p+"."+rc.Name+".synonyms", "Document."+docName+"."+rc.Name, rc.Synonyms),
			Script:   rc.Script,
			Every:    every,
			NoButton: rc.Button != nil && !*rc.Button,
		})
	}
	return out
}

// FormCommand — nom bo'yicha buyruq.
func (d *DocumentDef) FormCommand(name string) (*FormCommandDef, bool) {
	for i := range d.FormCommands {
		if strings.EqualFold(d.FormCommands[i].Name, name) {
			return &d.FormCommands[i], true
		}
	}
	return nil, false
}
