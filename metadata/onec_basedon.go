package metadata

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// "1C'dan to'ldirish" (2026-12-07, docs/onec_bux_reja_2026-12-06.md, 4-bosqich): hujjatning based_on
// manbasi IRMOQ hujjati emas, 1C hujjati (OData orqali):
//
//	based_on:
//	  - onec: buh                               # app.yaml onec_sources
//	    object: Document_РеализацияТоваровУслуг   # 1C OData obyekti
//	    filter: Posted eq true                    # ixtiyoriy: tanlash oynasidagi qo'shimcha shart
//	    expand: Контрагент                        # ixtiyoriy: ro'yxat va hujjatni o'qishda $expand
//	    list: {number: Number, date: Date, counterparty: Контрагент/Description, amount: СуммаДокумента}
//	    key: onec_id                              # ixtiyoriy: 1C hujjat GUID'i yoziladigan sarlavha maydoni
//	    missing: ask                              # auto | ask | sync (standart ask)
//	    script_inline: |
//	      fill.header.set({customer: onec_ref("Counterparties", source.Контрагент_Key)})
//
// Skriptda `source` - 1C hujjati (sonlar Decimal, tabel qismlari massiv), `onec_ref(ma'lumotnoma, guid)` -
// IRMOQ elementi id'si (ma'lumotnomada onec: bo'lishi shart). Topilmagan element `missing` siyosati bo'yicha:
// auto - hujjat saqlanganda 1C ma'lumoti bilan yaratiladi, ask - formada har biri uchun tanlov, sync - avval
// ma'lumotnoma sinxronlanadi. To'ldirish bazaga hech narsa yozmaydi (based_on qoidasi).

// OneC missing siyosatlari.
const (
	OneCMissingAuto = "auto"
	OneCMissingAsk  = "ask"
	OneCMissingSync = "sync"
)

// OneCListColumn - tanlash oynasidagi ustun: nomi va 1C xossasi yo'li (masalan Контрагент/Description).
type OneCListColumn struct {
	Name string
	Path string
}

// OneCBasedOn - based_on manbasi 1C hujjati bo'lganda.
type OneCBasedOn struct {
	Source  string
	Object  string
	Filter  string
	Expand  string
	List    []OneCListColumn
	Key     string // nishon hujjat sarlavha maydoni (ixtiyoriy)
	Missing string
}

// parseOneCBasedOn - based_on[i] dagi onec qismini o'qiydi (manba va kalit maydoni Link'da tekshiriladi).
func parseOneCBasedOn(el errorList, obj, p string, rb rawBasedOn) *OneCBasedOn {
	d := &OneCBasedOn{
		Source:  strings.TrimSpace(rb.OneC),
		Object:  strings.TrimSpace(rb.Object),
		Filter:  strings.TrimSpace(rb.Filter),
		Expand:  strings.TrimSpace(rb.Expand),
		Key:     strings.TrimSpace(rb.Key),
		Missing: strings.TrimSpace(rb.Missing),
	}
	if rb.Source != "" {
		el.addf(p+".source", "%s: %s: source (IRMOQ hujjati) va onec (1C hujjati) birga berilmaydi", obj, p)
	}
	if !oneCPropRe.MatchString(d.Object) || !strings.HasPrefix(d.Object, "Document_") {
		el.addf(p+".object", "%s: %s.object %q - 1C OData obyekti nomi (masalan Document_РеализацияТоваровУслуг)", obj, p, rb.Object)
	}
	if len(d.Filter) > 1000 {
		el.addf(p+".filter", "%s: %s.filter juda uzun (1000 belgidan ko'p)", obj, p)
	}
	if d.Expand != "" {
		for _, e := range strings.Split(d.Expand, ",") {
			if !oneCPathOK(strings.TrimSpace(e)) {
				el.addf(p+".expand", "%s: %s.expand: 1C xossasi nomi noto'g'ri: %q", obj, p, e)
			}
		}
	}
	switch d.Missing {
	case "":
		d.Missing = OneCMissingAsk
	case OneCMissingAuto, OneCMissingAsk, OneCMissingSync:
	default:
		el.addf(p+".missing", "%s: %s.missing %q - auto, ask yoki sync", obj, p, rb.Missing)
	}
	n := &rb.List
	switch n.Kind {
	case 0:
		d.List = []OneCListColumn{{Name: "number", Path: "Number"}, {Name: "date", Path: "Date"}}
	case yaml.MappingNode:
		seen := map[string]bool{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			name, path := n.Content[i].Value, strings.TrimSpace(n.Content[i+1].Value)
			if !identRe.MatchString(name) || n.Content[i+1].Kind != yaml.ScalarNode || !oneCPathOK(path) {
				el.addf(p+".list."+name, "%s: %s.list.%s: {ustun: 1C xossasi yoki Xossa/IchkiXossa} kutiladi", obj, p, name)
				continue
			}
			if seen[name] {
				el.addf(p+".list."+name, "%s: %s.list.%s ikki marta", obj, p, name)
				continue
			}
			seen[name] = true
			d.List = append(d.List, OneCListColumn{Name: name, Path: path})
		}
	default:
		el.addf(p+".list", "%s: %s.list - {ustun: 1C xossasi} ko'rinishidagi xarita", obj, p)
	}
	return d
}

// oneCPathOK - "Xossa" yoki "Xossa/IchkiXossa" (ikki darajagacha).
func oneCPathOK(s string) bool {
	parts := strings.Split(s, "/")
	if len(parts) > 3 {
		return false
	}
	for _, x := range parts {
		if !oneCPropRe.MatchString(x) {
			return false
		}
	}
	return true
}

// linkOneCBasedOn - manba ulanishi va kalit maydoni (Link bosqichi).
func linkOneCBasedOn(el errorList, reg *SchemaRegistry, d *DocumentDef, i int, b *OneCBasedOn) {
	p := fmt.Sprintf("based_on[%d]", i)
	if b.Source == "" || reg.OneCSource(b.Source) == nil {
		el.addf(p+".onec", "Document.%s: %s.onec %q app.yaml onec_sources da e'lon qilinmagan", d.Name, p, b.Source)
	}
	if b.Key != "" {
		var f FieldDef
		ok := false
		for _, hf := range d.HeaderFields { // Link bosqichi: lookup map'lar hali qurilmagan
			if hf.Name == b.Key {
				f, ok = hf, true
			}
		}
		switch {
		case !ok:
			el.addf(p+".key", "Document.%s: %s.key %q - sarlavhada bunday maydon yo'q", d.Name, p, b.Key)
		case f.Type != TypeString || f.Length < 36 || !f.Optional:
			el.addf(p+".key", "Document.%s: %s.key %q - 1C GUID uchun string (uzunligi >= 36, optional: true) maydon kerak", d.Name, p, b.Key)
		}
	}
}

// OneCBasedOnFor - nishon hujjatning 1C manbasi (ulanish va obyekt nomi bo'yicha, katta-kichik harf farqsiz).
func (d *DocumentDef) OneCBasedOnFor(source, object string) (*OneCBasedOn, string) {
	for _, b := range d.BasedOn {
		if b.OneC != nil && strings.EqualFold(b.OneC.Source, source) && strings.EqualFold(b.OneC.Object, object) {
			return b.OneC, b.FillScript
		}
	}
	return nil, ""
}
