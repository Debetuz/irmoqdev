package metadata

import (
	"strings"
)

// Ro'yxat qidiruvi maydonlari `search_fields:` (2026-12-17, OneBase "Поиск клиента по контактам в табличной части").
//
// Kalit yo'q - avvalgi tarkib: barça matn (string) rekvizitlari (hujjatda raqam ham). Kalit bor - aynan
// şu maydonlar; `search_fields: []` - qidiruv öçiq. Ma'lumotnomada - matn rekvizitlari; hujjatda - sarlavha
// matn maydonlari, `number` (raqamlanadigan hujjat) va tabel qismi matn maydoni `qism.maydon` (masalan
// `rows.note` yoki `contacts.value`). Tabel qismi böyiça qidiruv hujjatni bir marta beradi, sahifalaş,
// sanaş va ruxsatlar (RLS) özgarmaydi; katta hajmda qimmatroq - yoqiş aniq e'lon bilan. Nomlar
// katta-kiçik harfga sezgir emas; havola, takror va noma'lum yöl yuklaşda xato.
//
//	search_fields: [title, tin, contacts.value]

// SearchPath — bitta qidiruv maydoni: Section bo'ş - sarlavha (yoki rekvizit), aks holda tabel qismi.
type SearchPath struct {
	Section string
	Field   string
}

// String — YAML ko'rinişi ("maydon" yoki "qism.maydon").
func (p SearchPath) String() string {
	if p.Section == "" {
		return p.Field
	}
	return p.Section + "." + p.Field
}

// parseSearchFields — raw nil bo'lsa (nil, false): standart tarkib.
func parseSearchFields(el errorList, path string, raw *stringList, header []FieldDef, extra []string, sections map[string][]FieldDef) ([]SearchPath, bool) {
	if raw == nil {
		return nil, false
	}
	find := func(fields []FieldDef, name string) (FieldDef, bool) {
		for _, f := range fields {
			if strings.EqualFold(f.Name, name) {
				return f, true
			}
		}
		return FieldDef{}, false
	}
	out := []SearchPath{}
	seen := map[string]bool{}
	for _, item := range *raw {
		item = strings.TrimSpace(item)
		var sp SearchPath
		if sec, fld, dotted := strings.Cut(item, "."); dotted {
			var secName string
			for n := range sections {
				if strings.EqualFold(n, sec) {
					secName = n
				}
			}
			if secName == "" {
				el.addf(path, "search_fields: %q - %q tabel qismi yo'q", item, sec)
				continue
			}
			f, ok := find(sections[secName], fld)
			if !ok {
				el.addf(path, "search_fields: %q - %q tabel qismida %q maydoni yo'q", item, secName, fld)
				continue
			}
			if f.Type != TypeString {
				el.addf(path, "search_fields: %q - faqat matn (string) maydon", item)
				continue
			}
			sp = SearchPath{Section: secName, Field: f.Name}
		} else {
			name := ""
			for _, x := range extra {
				if strings.EqualFold(x, item) {
					name = x
				}
			}
			if name == "" {
				f, ok := find(header, item)
				if !ok {
					el.addf(path, "search_fields: noma'lum maydon %q", item)
					continue
				}
				if f.Type != TypeString {
					el.addf(path, "search_fields: %q - faqat matn (string) maydon", item)
					continue
				}
				name = f.Name
			}
			sp = SearchPath{Field: name}
		}
		key := strings.ToLower(sp.String())
		if seen[key] {
			el.addf(path, "search_fields: %q ikki marta", item)
			continue
		}
		seen[key] = true
		out = append(out, sp)
	}
	return out, true
}
