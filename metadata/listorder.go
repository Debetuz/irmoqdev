package metadata

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// Ro'yxatning standart tartibi `order_by:` (B65) va istalgan rekvizit bo'yicha noyoblik/indeks `indexes:` (B66),
// 2026-12-01, OneBase namunasi. Ma'lumotnoma va hujjat sarlavhasi uchun, ikkalasi ham ixtiyoriy.
//
//	order_by: [report_order, title desc]     # yoki bitta qator: order_by: title
//	indexes:
//	  - fields: [sku]
//	    unique: true                           # bo'sh matn noyoblikka kirmaydi
//	  - fields: [title]                        # oddiy indeks (qidiruv/saralash tezlashadi)

// OrderKey — standart tartibning bitta maydoni.
type OrderKey struct {
	Field string
	Desc  bool
}

// IndexDef — e'lon qilingan indeks.
type IndexDef struct {
	Section string // hujjatning jadval qismi ("rows.item"); böş - sarlavha
	Fields  []string
	Unique  bool
}

// stringList — YAML'da bitta qator ham, ro'yxat ham bo'lishi mumkin.
type stringList []string

// UnmarshalYAML — yaml.Unmarshaler.
func (s *stringList) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		var one string
		if err := n.Decode(&one); err != nil {
			return err
		}
		*s = stringList{one}
		return nil
	}
	var many []string
	if err := n.Decode(&many); err != nil {
		return err
	}
	*s = many
	return nil
}

type rawIndex struct {
	Fields []string `yaml:"fields"`
	Unique bool     `yaml:"unique"`
}

// orderableType — standart tartibda ishlatiladigan turlar (havola va ПВХ — UUID/JSON, tartibi ma'nosiz).
func orderableType(t DataType) bool {
	switch t {
	case TypeString, TypeInt64, TypeDecimal, TypeBool, TypeTimestamp, TypeEnum:
		return true
	}
	return false
}

// parseOrderBy — `order_by`: "maydon" | "maydon asc" | "maydon desc". extra — hujjatning tizim ustunlari
// (number, created_at ...).
func parseOrderBy(el errorList, path string, raw stringList, fields []FieldDef, extra map[string]DataType) []OrderKey {
	types := map[string]DataType{}
	for k, v := range extra {
		types[k] = v
	}
	for _, f := range fields {
		types[f.Name] = f.Type
	}
	var out []OrderKey
	seen := map[string]bool{}
	for _, item := range raw {
		parts := strings.Fields(item)
		if len(parts) == 0 || len(parts) > 2 {
			el.addf(path, "order_by: %q — \"maydon\" yoki \"maydon desc\" bo'lishi kerak", item)
			continue
		}
		k := OrderKey{Field: parts[0]}
		if len(parts) == 2 {
			switch strings.ToLower(parts[1]) {
			case "asc":
			case "desc":
				k.Desc = true
			default:
				el.addf(path, "order_by: %q — yo'nalish asc yoki desc", item)
				continue
			}
		}
		t, ok := types[k.Field]
		if !ok {
			el.addf(path, "order_by: noma'lum maydon %q", k.Field)
			continue
		}
		if !orderableType(t) {
			el.addf(path, "order_by: %q maydoni bo'yicha saralab bo'lmaydi (%s)", k.Field, t)
			continue
		}
		if seen[k.Field] {
			el.addf(path, "order_by: %q ikki marta", k.Field)
			continue
		}
		seen[k.Field] = true
		out = append(out, k)
	}
	return out
}

// parseIndexes — `indexes:` bo'limi. sections - hujjatning jadval qismlari: maydoni "rows.item" şaklida yoziladi, bitta
// indeksda faqat bitta jadvalning maydonlari bölişi mumkin.
func parseIndexes(el errorList, path string, raw []rawIndex, fields []FieldDef, sections map[string][]FieldDef) []IndexDef {
	byName := map[string]FieldDef{}
	for _, f := range fields {
		byName[f.Name] = f
	}
	for name, sec := range sections {
		for _, f := range sec {
			byName[name+"."+f.Name] = f
		}
	}
	var out []IndexDef
	seen := map[string]bool{}
	for i, ri := range raw {
		p := fmt.Sprintf("%s[%d]", path, i)
		if len(ri.Fields) == 0 {
			el.addf(p, "indexes: fields bo'sh bo'lmasligi kerak")
			continue
		}
		ok := true
		used := map[string]bool{}
		def := IndexDef{Unique: ri.Unique}
		for i, name := range ri.Fields {
			f, found := byName[name]
			section, col, inSection := strings.Cut(name, ".")
			if !inSection {
				section, col = "", name
			}
			if i == 0 {
				def.Section = section
			}
			def.Fields = append(def.Fields, col)
			switch {
			case !found:
				el.addf(p, "indexes: noma'lum maydon %q", name)
				ok = false
			case used[name]:
				el.addf(p, "indexes: %q bitta indeksda ikki marta", name)
				ok = false
			case f.Type == TypeBool || strings.HasPrefix(f.RefTarget, "ChartOfCharacteristics."):
				el.addf(p, "indexes: %q maydonini indekslab bo'lmaydi (%s)", name, f.Type)
				ok = false
			case section != def.Section:
				el.addf(p, "indexes: %v - bitta indeksda faqat bitta jadvalning maydonlari böladi (sarlavha va jadval qismi aralaşmaydi)", ri.Fields)
				ok = false
			case ri.Unique && inSection:
				el.addf(p, "indexes: %q - jadval qismida unique yöq", name)
				ok = false
			}
			used[name] = true
		}
		if !ok {
			continue
		}
		key := strings.Join(ri.Fields, ",")
		if seen[key] {
			el.addf(p, "indexes: %v maydonlari bo'yicha indeks ikki marta e'lon qilingan", ri.Fields)
			continue
		}
		seen[key] = true
		out = append(out, def)
	}
	return out
}

// checkHookScript — B67 skripti: bo'sh qator bilan berilsa xato (kalit yozilgan, mazmun yo'q).
func checkHookScript(el errorList, path, script string) string {
	if script != "" && strings.TrimSpace(script) == "" {
		el.addf(path, "skript bo'sh")
	}
	return strings.TrimSpace(script)
}

// Maydon formatlari (B69).
const (
	FormatImage    = "image"
	FormatRichText = "richtext"
	// FormatFile — ishlov parametri `type: file` (2026-12-08): faqat ishlovda, checkFieldFormat uni qabul
	// qilmaydi (boshqa obyektlarda fayl saqlanmaydi). Qiymat - {name, size, text, bytes}.
	FormatFile = "file"
)

// checkFieldFormat — `format:` faqat string maydonda; rasm maydoni uzunligi identifikatorga yetarli.
func checkFieldFormat(el errorList, path string, f *FieldDef) {
	switch f.Format {
	case "":
		return
	case FormatImage:
		if f.Length == 0 {
			f.Length = 36
		} else if f.Length < 36 {
			el.addf(path, "format: image - length kamida 36 (rasm identifikatori) yoki berilmasin")
		}
	case FormatRichText:
	default:
		el.addf(path, "format: %q noma'lum (image yoki richtext)", f.Format)
		return
	}
	if f.Type != TypeString {
		el.addf(path, "format: %s faqat type: string maydonda", f.Format)
	}
	if f.Multiline || f.Pattern != "" {
		el.addf(path, "format: %s bilan multiline va pattern birga ishlatilmaydi", f.Format)
	}
}
