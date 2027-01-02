package metadata

import (
	"fmt"
	"sort"
	"strings"
)

// Almashuv rejasi (2026-12-07; 1C "План обмена"): filiallar yoki mobil qurilmalar bilan qaysi obyektlar
// almashinishini e'lon qiladi. Bazaga sxema jadvali qo'shmaydi: o'zgarishlar saqlash qatlamida `irmoq_changes`
// jurnaliga yoziladi (faqat shu rejaga kirgan obyektlar uchun), tugunlar va qabul qilish holati -
// `irmoq_settings`da (api/exchange.go).
//
//	kind: exchange_plan
//	name: Branches
//	synonyms: {ru: "Филиалы"}
//	content: [Catalog.Units, Catalog.Items, Document.Sale]
//
// Hozircha tarkibda faqat ma'lumotnoma va hujjat. Registr harakatlari ATAYLAB uzatilmaydi: hujjat qabul
// qiluvchi bazada qayta o'tkaziladi (harakatlar o'sha bazada hosil bo'ladi).
type ExchangePlanDef struct {
	Name     string
	Synonyms LocalizedString
	Content  []ExchangeItem
}

// ExchangeItem — rejadagi obyekt.
type ExchangeItem struct {
	Kind   string // catalog | document
	Object string
}

// Has — obyekt shu reja tarkibidami.
func (p *ExchangePlanDef) Has(kind, object string) bool {
	for _, it := range p.Content {
		if it.Kind == kind && strings.EqualFold(it.Object, object) {
			return true
		}
	}
	return false
}

type rawExchangePlan struct {
	Kind     string            `yaml:"kind"`
	Name     string            `yaml:"name"`
	Synonyms map[string]string `yaml:"synonyms"`
	Content  []string          `yaml:"content"`
}

func parseExchangePlan(el errorList, rp rawExchangePlan) *ExchangePlanDef {
	if !checkObjectName(el, "name", "ExchangePlan", rp.Name) {
		return nil
	}
	p := &ExchangePlanDef{Name: rp.Name, Synonyms: parseSynonyms(el, "synonyms", "ExchangePlan."+rp.Name, rp.Synonyms)}
	if len(rp.Content) == 0 {
		el.addf("content", "ExchangePlan.%s: content bo'sh (kamida bitta Catalog.X yoki Document.X)", rp.Name)
	}
	seen := map[string]bool{}
	for i, s := range rp.Content {
		path := fmt.Sprintf("content[%d]", i)
		kind, obj, ok := strings.Cut(s, ".")
		switch {
		case !ok || obj == "":
			el.addf(path, "ExchangePlan.%s: %q - Catalog.Nom yoki Document.Nom kutilgan", rp.Name, s)
			continue
		case kind == "Catalog":
			kind = "catalog"
		case kind == "Document":
			kind = "document"
		default:
			el.addf(path, "ExchangePlan.%s: %q - almashuvda hozircha faqat Catalog va Document", rp.Name, s)
			continue
		}
		key := kind + "." + strings.ToLower(obj)
		if seen[key] {
			el.addf(path, "ExchangePlan.%s: %s takrorlangan", rp.Name, s)
			continue
		}
		seen[key] = true
		p.Content = append(p.Content, ExchangeItem{Kind: kind, Object: obj})
	}
	return p
}

// linkExchangePlans — tarkibdagi obyektlar mavjudligi; nom katta-kichik harfi sxemadagidek tiklanadi.
func linkExchangePlans(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.ExchangePlans) {
		p := reg.ExchangePlans[name]
		fel := el.withFile(fileOf["ExchangePlan."+name])
		for i := range p.Content {
			it := &p.Content[i]
			found := ""
			if it.Kind == "catalog" {
				for n := range reg.Catalogs {
					if strings.EqualFold(n, it.Object) {
						found = n
					}
				}
			} else {
				for n := range reg.Documents {
					if strings.EqualFold(n, it.Object) {
						found = n
					}
				}
			}
			if found == "" {
				fel.addf(fmt.Sprintf("content[%d]", i), "ExchangePlan.%s: %s.%s topilmadi", name, strings.ToUpper(it.Kind[:1])+it.Kind[1:], it.Object)
				continue
			}
			it.Object = found
			if d := reg.Documents[found]; it.Kind == "document" && d != nil && d.Numbering != nil {
				d.Numbering.BasePrefix = true // rejadagi hujjat raqami har bazada öz prefiksi bilan: aks holda ikki baza bir xil raqam beradi
			}
		}
	}
}

// ExchangeObjects — barcha almashuv rejalaridagi obyektlar (kind -> nomlar to'plami); storage o'zgarishlar
// jurnalini faqat shular uchun yuritadi.
func (r *SchemaRegistry) ExchangeObjects() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	names := make([]string, 0, len(r.ExchangePlans))
	for n := range r.ExchangePlans {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		for _, it := range r.ExchangePlans[n].Content {
			if out[it.Kind] == nil {
				out[it.Kind] = map[string]bool{}
			}
			out[it.Kind][it.Object] = true
		}
	}
	return out
}
