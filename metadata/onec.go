package metadata

import (
	"regexp"
	"strconv"
	"strings"
)

// 1C bazalari bilan ulanish (2026-12-06, docs/onec_bux_reja_2026-12-06.md, 2-bosqich). `kind: app` da:
//
//	onec_sources:
//	  - name: buh
//	    synonyms: {ru: "1С:Бухгалтерия", uz-Latn: "1C: Buxgalteriya"}
//
// Sxema faqat ulanish NOMINI e'lon qiladi (skriptda `onec.buh.list(...)`, keyingi bosqichlarda
// `based_on: [{source: "1C:..."}]`). Manzil, login va parol - o'rnatishga xos, sxemada EMAS:
// ularni administrator "Система -> Подключение к 1С" sahifasida kiritadi (bazadagi sozlama).

// OneCSourceDef - bitta 1C bazasi ulanishi.
type OneCSourceDef struct {
	Name     string
	Synonyms LocalizedString
}

type rawOneCSource struct {
	Name     string            `yaml:"name"`
	Synonyms map[string]string `yaml:"synonyms"`
}

// oneCSourceNameRe - skriptda `onec.<nom>` bo'lib ishlatiladi: lotin harf bilan boshlanadi.
var oneCSourceNameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,39}$`)

func parseOneCSources(el errorList, raw []rawOneCSource) []OneCSourceDef {
	var out []OneCSourceDef
	seen := map[string]bool{}
	for i, r := range raw {
		name := strings.TrimSpace(r.Name)
		path := "onec_sources[" + strconv.Itoa(i) + "]"
		if !oneCSourceNameRe.MatchString(name) {
			el.addf(path+".name", "App: onec_sources[%d].name %q - lotin harf bilan boshlanadigan identifikator bo'lishi kerak (masalan buh)", i, r.Name)
			continue
		}
		if seen[strings.ToLower(name)] {
			el.addf(path+".name", "App: onec_sources: %q nomi takrorlanmoqda", name)
			continue
		}
		seen[strings.ToLower(name)] = true
		out = append(out, OneCSourceDef{Name: name, Synonyms: parseSynonyms(el, path+".synonyms", "App", r.Synonyms)})
	}
	return out
}

// OneCSource - e'lon qilingan 1C ulanishi (katta-kichik harfga sezgir emas); yo'q bo'lsa nil.
func (r *SchemaRegistry) OneCSource(name string) *OneCSourceDef {
	if r == nil || r.App == nil {
		return nil
	}
	for i := range r.App.OneCSources {
		if strings.EqualFold(r.App.OneCSources[i].Name, name) {
			return &r.App.OneCSources[i]
		}
	}
	return nil
}

// OneCSources - e'lon qilingan barcha 1C ulanishlari.
func (r *SchemaRegistry) OneCSources() []OneCSourceDef {
	if r == nil || r.App == nil {
		return nil
	}
	return r.App.OneCSources
}
