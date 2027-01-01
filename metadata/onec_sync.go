package metadata

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/shopspring/decimal"
	"gopkg.in/yaml.v3"
)

// Ma'lumotnomani 1C bilan sinxronlash e'loni (2026-12-07, docs/onec_bux_reja_2026-12-06.md, 3-bosqich):
//
//	kind: catalog
//	name: Items
//	onec:
//	  source: buh                       # app.yaml onec_sources
//	  object: Catalog_Номенклатура      # 1C OData obyekti
//	  key: onec_id                      # 1C Ref_Key saqlanadigan maydon: string(36+), noyob indeks
//	  filter: "DeletionMark eq false"   # ixtiyoriy, OData $filter
//	  groups: true                      # 1C IsFolder/Parent_Key -> IRMOQ is_group/parent (hierarchical)
//	  fields:
//	    title: Description              # oddiy xossa
//	    unit: {ref: ЕдиницаИзмерения_Key}   # havola: nishon ma'lumotnoma ham onec: e'lon qilgan
//	    vat_rate: {value: СтавкаНДС, map: {НДС12: "12", БезНДС: "0"}}
//	  match: [sku]                      # onec_id bo'sh mavjud elementni biriktirish (tartib bo'yicha)
//
// Faqat o'qish: IRMOQ 1C'ga hech narsa yozmaydi. Bu yerda e'lon tekshiriladi; sinxronlashning o'zi -
// api/onec_sync.go (OData'ni platforma biladi, 1C konfiguratsiyasiga xos moslash - shu YAML).

// OneCSyncDef - ma'lumotnomaning `onec:` bo'limi.
type OneCSyncDef struct {
	Source string
	Object string
	Key    string // IRMOQ maydoni (1C Ref_Key)
	Filter string
	Groups bool
	Fields []OneCFieldMap
	Match  []string
}

// OneCFieldMap - bitta IRMOQ rekviziti qayerdan to'ldiriladi.
type OneCFieldMap struct {
	Field string            // IRMOQ rekviziti
	Prop  string            // 1C xossasi (OData nomi)
	Ref   bool              // Prop - havola GUID (..._Key); nishon ma'lumotnoma onec_id bo'yicha
	Map   map[string]string // 1C qiymati -> IRMOQ qiymati (enum, string, decimal)
}

// OneCField - Field bo'yicha moslash qoidasi.
func (d *OneCSyncDef) OneCField(name string) (OneCFieldMap, bool) {
	for _, f := range d.Fields {
		if f.Field == name {
			return f, true
		}
	}
	return OneCFieldMap{}, false
}

type rawOneCSync struct {
	Source string     `yaml:"source"`
	Object string     `yaml:"object"`
	Key    string     `yaml:"key"`
	Filter string     `yaml:"filter"`
	Groups bool       `yaml:"groups"`
	Fields yaml.Node  `yaml:"fields"`
	Match  stringList `yaml:"match"`
}

// rawOneCFieldMap - `fields` qiymatining xarita körinişi.
type rawOneCFieldMap struct {
	Ref   string            `yaml:"ref"`
	Value string            `yaml:"value"`
	Map   map[string]string `yaml:"map"`
}

// oneCPropRe - OData xossa va obyekt nomi (1C identifikatori; internal/onec.ValidEntity bilan bir xil).
var oneCPropRe = regexp.MustCompile(`^[\p{L}_][\p{L}\p{N}_]{0,250}$`)

// parseOneCSync - `onec:` bo'limini o'qiydi (sxema bilan bog'liq tekshiruvlar - linkOneCSync).
func parseOneCSync(el errorList, obj string, r *rawOneCSync) *OneCSyncDef {
	if r == nil {
		return nil
	}
	d := &OneCSyncDef{
		Source: strings.TrimSpace(r.Source),
		Object: strings.TrimSpace(r.Object),
		Key:    strings.TrimSpace(r.Key),
		Filter: strings.TrimSpace(r.Filter),
		Groups: r.Groups,
		Match:  []string(r.Match),
	}
	if d.Source == "" {
		el.addf("onec.source", "%s: onec.source - app.yaml onec_sources dagi ulanish nomi", obj)
	}
	if !oneCPropRe.MatchString(d.Object) {
		el.addf("onec.object", "%s: onec.object %q - 1C OData obyekti nomi (masalan Catalog_Номенклатура)", obj, r.Object)
	}
	if d.Key == "" {
		el.addf("onec.key", "%s: onec.key - 1C Ref_Key saqlanadigan maydon nomi (masalan onec_id)", obj)
	}
	if len(d.Filter) > 1000 {
		el.addf("onec.filter", "%s: onec.filter juda uzun (1000 belgidan ko'p)", obj)
	}
	n := &r.Fields
	if n.Kind == 0 {
		el.addf("onec.fields", "%s: onec.fields bo'sh - kamida bitta rekvizit moslanishi kerak", obj)
		return d
	}
	if n.Kind != yaml.MappingNode {
		el.addf("onec.fields", "%s: onec.fields - {rekvizit: 1C xossasi} ko'rinishidagi xarita", obj)
		return d
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		name := n.Content[i].Value
		v := n.Content[i+1]
		path := "onec.fields." + name
		m := OneCFieldMap{Field: name}
		switch v.Kind {
		case yaml.ScalarNode:
			m.Prop = strings.TrimSpace(v.Value)
		case yaml.MappingNode:
			var rv rawOneCFieldMap
			if err := v.Decode(&rv); err != nil {
				el.addf(path, "%s: %s: %v", obj, path, err)
				continue
			}
			switch {
			case rv.Ref != "" && (rv.Value != "" || rv.Map != nil):
				el.addf(path, "%s: %s: ref va value/map birga berilmaydi", obj, path)
				continue
			case rv.Ref != "":
				m.Prop, m.Ref = strings.TrimSpace(rv.Ref), true
			case rv.Value != "":
				m.Prop, m.Map = strings.TrimSpace(rv.Value), rv.Map
			default:
				el.addf(path, "%s: %s: {ref: X} yoki {value: X, map: {...}} kutiladi", obj, path)
				continue
			}
		default:
			el.addf(path, "%s: %s: 1C xossasi nomi yoki {ref|value: ...} kutiladi", obj, path)
			continue
		}
		if !oneCPropRe.MatchString(m.Prop) {
			el.addf(path, "%s: %s: 1C xossasi nomi noto'g'ri: %q", obj, path, m.Prop)
			continue
		}
		if _, dup := d.OneCField(name); dup {
			el.addf(path, "%s: %s ikki marta", obj, path)
			continue
		}
		d.Fields = append(d.Fields, m)
	}
	return d
}

// linkOneCSync - e'lonni sxema bilan solishtiradi (FINALIZE'dan keyin: Attr va havola nishonlari tayyor).
func linkOneCSync(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	deps := map[string][]string{}
	for _, name := range sortedKeys(reg.Catalogs) {
		c := reg.Catalogs[name]
		d := c.OneC
		if d == nil {
			continue
		}
		obj := "Catalog." + name
		fel := el.withFile(fileOf[obj])
		if d.Source != "" && reg.OneCSource(d.Source) == nil {
			fel.addf("onec.source", "%s: onec.source %q app.yaml onec_sources da e'lon qilinmagan", obj, d.Source)
		}
		if d.Groups && !c.Hierarchical {
			fel.addf("onec.groups", "%s: onec.groups: true faqat hierarchical: true ma'lumotnomada", obj)
		}
		if d.Key != "" {
			kf, ok := c.Attr(d.Key)
			switch {
			case !ok:
				fel.addf("onec.key", "%s: onec.key %q - rekvizit topilmadi", obj, d.Key)
			case kf.Type != TypeString || (kf.Length > 0 && kf.Length < 36):
				fel.addf("onec.key", "%s: onec.key %q - string, uzunligi kamida 36 (1C GUID) bo'lishi kerak", obj, d.Key)
			case !kf.Optional:
				fel.addf("onec.key", "%s: onec.key %q - optional: true bo'lishi kerak (qo'lda yaratilgan elementda bo'sh)", obj, d.Key)
			}
			unique := false
			for _, ix := range c.Indexes {
				if ix.Unique && len(ix.Fields) == 1 && ix.Fields[0] == d.Key {
					unique = true
				}
			}
			if ok && !unique {
				fel.addf("onec.key", "%s: onec.key %q uchun noyob indeks kerak: indexes: [{fields: [%s], unique: true}]", obj, d.Key, d.Key)
			}
		}
		for _, m := range d.Fields {
			path := "onec.fields." + m.Field
			f, ok := c.Attr(m.Field)
			switch {
			case !ok:
				fel.addf(path, "%s: %q - rekvizit topilmadi", obj, m.Field)
				continue
			case m.Field == d.Key:
				fel.addf(path, "%s: %q - onec.key maydoni (u Ref_Key bilan to'ldiriladi)", obj, m.Field)
				continue
			case c.Hierarchical && (m.Field == HierarchyParent || m.Field == HierarchyIsGroup):
				fel.addf(path, "%s: %q - guruh maydonlari onec.groups bilan to'ldiriladi", obj, m.Field)
				continue
			}
			if _, isChars := f.RefChartOfCharacteristics(); isChars {
				fel.addf(path, "%s: %q - ПВХ xususiyatlari sinxronlanmaydi", obj, m.Field)
				continue
			}
			if m.Ref {
				tc, isCat := f.RefCatalog()
				switch {
				case f.Type != TypeRef || !isCat:
					fel.addf(path, "%s: %q - {ref: ...} faqat ma'lumotnomaga havola maydonida", obj, m.Field)
				case tc.OneC == nil:
					fel.addf(path, "%s: %q - Catalog.%s da onec: e'lon qilinmagan (havola onec_id bo'yicha topiladi)", obj, m.Field, tc.Name)
				case tc.Name != name:
					deps[name] = append(deps[name], tc.Name)
				}
				continue
			}
			if f.Type == TypeRef {
				fel.addf(path, "%s: %q - havola maydoni {ref: <1C xossasi>_Key} bilan moslanadi", obj, m.Field)
				continue
			}
			if m.Map != nil {
				switch f.Type {
				case TypeEnum:
					for k, v := range m.Map {
						if !slices.Contains(f.Values, v) {
							fel.addf(path, "%s: %q: map %q -> %q: enum qiymati emas (%v)", obj, m.Field, k, v, f.Values)
						}
					}
				case TypeDecimal:
					for k, v := range m.Map {
						if _, err := decimal.NewFromString(v); err != nil {
							fel.addf(path, "%s: %q: map %q -> %q: son emas", obj, m.Field, k, v)
						}
					}
				case TypeString:
				default:
					fel.addf(path, "%s: %q: map faqat enum, string va decimal maydonda", obj, m.Field)
				}
			}
		}
		// Yangi element yaratiladi - majburiy rekvizitlar moslangan bo'lishi kerak. Moslanmagan bool - false (optional unda yöq).
		for _, f := range c.Attributes {
			if f.Optional || f.Type == TypeBool || f.Name == d.Key || f.Name == HierarchyIsGroup || f.Name == HierarchyParent {
				continue
			}
			if _, isChars := f.RefChartOfCharacteristics(); isChars {
				continue
			}
			if _, ok := d.OneCField(f.Name); !ok {
				fel.addc("onec.fields", "onec_required", []any{"name", f.Name}, "%s: majburiy rekvizit %q onec.fields da yo'q (1C'dan yangi element yaratib bo'lmaydi)", obj, f.Name)
			}
		}
		for i, mname := range d.Match {
			path := fmt.Sprintf("onec.match[%d]", i)
			f, ok := c.Attr(mname)
			switch {
			case !ok:
				fel.addf(path, "%s: match %q - rekvizit topilmadi", obj, mname)
			case mname == d.Key:
				fel.addf(path, "%s: match %q - onec.key emas, boshqa maydon", obj, mname)
			case f.Type != TypeString:
				fel.addf(path, "%s: match %q - faqat string maydon", obj, mname)
			default:
				if m, ok := d.OneCField(mname); !ok || m.Ref || m.Map != nil {
					fel.addf(path, "%s: match %q - onec.fields da oddiy xossa bilan moslangan bo'lishi kerak", obj, mname)
				}
			}
		}
	}
	// Havolalar zanjirida halqa bo'lmasin (sinxronlash tartibi - avval bog'liq ma'lumotnomalar).
	state := map[string]int{}
	var visit func(n string, path []string) bool
	visit = func(n string, path []string) bool {
		switch state[n] {
		case 1:
			el.withFile(fileOf["Catalog."+n]).addf("onec", "Catalog.%s: onec havolalari halqa hosil qiladi: %s", n, strings.Join(append(path, n), " -> "))
			return false
		case 2:
			return true
		}
		state[n] = 1
		for _, d := range deps[n] {
			if !visit(d, append(path, n)) {
				return false
			}
		}
		state[n] = 2
		return true
	}
	for _, n := range sortedKeys(deps) {
		visit(n, nil)
	}
}

// OneCSyncOrder - name va u havola qiladigan (onec:) ma'lumotnomalar, bog'liqlar avval.
func (r *SchemaRegistry) OneCSyncOrder(name string) []string {
	var out []string
	seen := map[string]bool{}
	var visit func(n string)
	visit = func(n string) {
		if seen[n] {
			return
		}
		seen[n] = true
		c, ok := r.Catalogs[n]
		if !ok || c.OneC == nil {
			return
		}
		for _, m := range c.OneC.Fields {
			if !m.Ref {
				continue
			}
			if f, ok := c.Attr(m.Field); ok {
				if tc, ok := f.RefCatalog(); ok && tc.Name != n {
					visit(tc.Name)
				}
			}
		}
		out = append(out, n)
	}
	visit(name)
	return out
}
