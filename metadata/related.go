package metadata

import (
	"fmt"
	"regexp"
	"strings"
)

// Bog'liq röyxat va hisobotlar (2026-12-18; OneBase "Открыть список или отчёт с отбором из кода", 1C "Перейти"):
// maʼlumotnoma va hujjat formasida tugma - boşqa obyektning röyxati yoki hisoboti şu yozuv böyiça отбор bilan oçiladi.
//
//	related:
//	  - name: sales
//	    synonyms: {ru: "Продажи клиента"}
//	    open: Document.Sale          # Catalog | Document | Task | Register | InfoRegister | Report
//	    filter: {customer: $id}      # qiymat: $id (joriy yozuv), $<maydon> (joriy yozuv maydoni) yoki matn
//
// Faqat taqdimot: tugma "#/document/Sale?customer=<id>" havolasini oçadi, ruxsat va qator çeklovi serverda
// odatdagidek tekşiriladi. Tugma kaliti buyruqlar panelida - `related:<nom>`.

// RelatedDef - bitta bog'liq röyxat/hisobot tugmasi.
type RelatedDef struct {
	Name     string
	Synonyms LocalizedString
	Open     string            // "Document.Sale"
	Kind     string            // UI marşruti: catalog | document | task | register | info | report
	Object   string            // "Sale"
	Filter   map[string]string // kalit -> "$id" | "$maydon" | matn
}

type rawRelated struct {
	Name     string            `yaml:"name"`
	Synonyms map[string]string `yaml:"synonyms"`
	Open     string            `yaml:"open"`
	Filter   map[string]string `yaml:"filter"`
}

var relatedNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// LinkKinds - havola obyekt turi ("Document") -> UI marşruti ("document").
var LinkKinds = map[string]string{"Catalog": "catalog", "Document": "document", "Task": "task", "Register": "register",
	"InfoRegister": "info", "InformationRegister": "info", "Report": "report"}

// parseRelated - parse bosqiçi: nom, takror, `open` şakli, `$maydon` manba maydonlarida borligi. Nişon obyekt va
// uning отбор kalitlari - linkRelated'da (hamma obyektlar yuklangandan keyin).
func parseRelated(el errorList, who string, raw []rawRelated, srcField func(string) bool) []RelatedDef {
	var out []RelatedDef
	seen := map[string]bool{}
	for i, r := range raw {
		p := fmt.Sprintf("related[%d]", i)
		name := strings.TrimSpace(r.Name)
		if !relatedNameRe.MatchString(name) {
			el.addf(p+".name", "%s: related[%d].name %q - lotin harf bilan boshlanadigan identifikator bo'lishi kerak", who, i, r.Name)
			continue
		}
		if seen[strings.ToLower(name)] {
			el.addf(p+".name", "%s: related: %q nomi takrorlanmoqda", who, name)
			continue
		}
		seen[strings.ToLower(name)] = true
		kindTitle, obj, _ := strings.Cut(strings.TrimSpace(r.Open), ".")
		kind := LinkKinds[kindTitle]
		if kind == "" || obj == "" {
			el.addf(p+".open", "%s: related.%s.open %q - Catalog.X, Document.X, Task.X, Register.X, InfoRegister.X yoki Report.X bo'lishi kerak", who, name, r.Open)
			continue
		}
		if len(r.Filter) == 0 {
			el.addf(p+".filter", "%s: related.%s: filter bo'sh (kamida bitta shart kerak, masalan {customer: $id})", who, name)
		}
		for k, v := range r.Filter {
			if strings.HasPrefix(v, "$") && v != "$id" && !srcField(v[1:]) {
				el.addf(p+".filter."+k, "%s: related.%s: %q - bu obyektda %q maydoni yo'q ($id yoki $<maydon>)", who, name, v, v[1:])
			}
		}
		out = append(out, RelatedDef{Name: name, Synonyms: parseSynonyms(el, p+".synonyms", who, r.Synonyms),
			Open: kindTitle + "." + obj, Kind: kind, Object: obj, Filter: r.Filter})
	}
	return out
}

// LinkFilterKeys - nişon obyekt röyxatining (yoki hisobotining) отбор kalitlari; obyekt yöq bo'lsa ok=false.
// Sana oralig'i `<maydon>__from` / `__to` - asosiy maydon kalitlari ičida tekşiriladi.
func (reg *SchemaRegistry) LinkFilterKeys(kind, name string) (keys map[string]bool, ok bool) {
	keys = map[string]bool{}
	add := func(fs []FieldDef) {
		for _, f := range fs {
			keys[f.Name] = true
		}
	}
	switch kind {
	case "catalog":
		c, found := reg.Catalogs[name]
		if !found {
			return nil, false
		}
		add(c.Attributes)
		keys["parent"], keys["owner"], keys["is_group"] = true, true, true
	case "document":
		d, found := reg.Documents[name]
		if !found {
			return nil, false
		}
		add(d.HeaderFields)
		keys["posted"], keys["state"], keys["number"], keys["date"] = true, true, true, true
	case "task":
		t, found := reg.Tasks[name]
		if !found {
			return nil, false
		}
		add(t.HeaderFields)
		keys["completed"] = true
	case "register":
		r, found := reg.Registers[name]
		if !found {
			return nil, false
		}
		add(r.Dimensions)
		add(r.Resources)
		add(r.Attributes)
		keys["recorder_id"], keys["movement_kind"], keys["period"] = true, true, true
	case "info":
		r, found := reg.InformationRegisters[name]
		if !found {
			return nil, false
		}
		add(r.Dimensions)
		add(r.Fields)
		keys["recorder_id"], keys["period"] = true, true
	case "report":
		r, found := reg.Reports[name]
		if !found {
			return nil, false
		}
		if r.Query != "" {
			add(r.QueryParams())
		} else {
			for _, n := range r.EffectiveSourceFields() {
				keys[n] = true
				if r.Filterable(n) {
					keys[n+condKeyMark] = true
				}
			}
		}
	default:
		return nil, false
	}
	return keys, true
}

// LinkFilterKeyOK - kalit nişonda bormi (`__from` / `__to` qöşimçasi bilan ham).
func LinkFilterKeyOK(keys map[string]bool, k string) bool {
	if keys[k] {
		return true
	}
	if f, _, ok := SplitReportCond(k); ok && keys[f+condKeyMark] {
		return true
	}
	base := strings.TrimSuffix(strings.TrimSuffix(k, "__from"), "__to")
	return base != k && keys[base]
}

// condKeyMark - LinkFilterKeys'da "bu maydonga şart ham qöyiladi" belgisi; maydon nomida ikki nuqta bölmaydi.
const condKeyMark = ":*"

func linkRelatedList(el errorList, reg *SchemaRegistry, who string, list []RelatedDef) {
	for i, r := range list {
		p := fmt.Sprintf("related[%d]", i)
		keys, ok := reg.LinkFilterKeys(r.Kind, r.Object)
		if !ok {
			el.addf(p+".open", "%s: related.%s: %s topilmadi", who, r.Name, r.Open)
			continue
		}
		for _, k := range sortedKeys(r.Filter) {
			if !LinkFilterKeyOK(keys, k) {
				el.addf(p+".filter."+k, "%s: related.%s: %s'da %q filtri yo'q", who, r.Name, r.Open, k)
			}
		}
	}
}

// linkRelated - hamma obyektlar (va so'rov hisobotlari parametrlari) tayyor bo'lgaç.
func linkRelated(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.Catalogs) {
		linkRelatedList(el.withFile(fileOf["Catalog."+name]), reg, "Catalog."+name, reg.Catalogs[name].Related)
	}
	for _, name := range sortedKeys(reg.Documents) {
		linkRelatedList(el.withFile(fileOf["Document."+name]), reg, "Document."+name, reg.Documents[name].Related)
	}
}
