package metadata

import "sort"

// MissingName — tanlangan tilda ko'rinadigan nomi (sinonimi) yo'q element (2026-12-06): foydalanuvchiga
// identifikator ("rows", "MonthlyRevenue") ko'rinadigan joylar. Administrator ogohlantirishi va
// Konfigurator tekshiruvi uchun.
type MissingName struct {
	Object string `json:"object"` // "Document.MonthlyRevenue"
	What   string `json:"what"`   // object | field | section
	Name   string `json:"name"`   // maydon yoki tabel qismi nomi (object uchun - bo'sh)
}

// MissingNames — `lang` tilida (zaxira: en) nomi yo'q obyektlar, maydonlar va tabel qismlari; foydalanuvchi
// ko'radigan turlar bo'yicha (ma'lumotnoma, hujjat, registrlar, hisobot, jurnal, topshiriq, ishlov).
// Tizim qo'shadigan implicit maydonlar (parent, is_group, owner) tekshirilmaydi.
func (r *SchemaRegistry) MissingNames(lang string) []MissingName {
	var out []MissingName
	obj := func(path string, syn LocalizedString, title string) {
		if syn.Get(lang) == "" && title == "" {
			out = append(out, MissingName{Object: path, What: "object"})
		}
	}
	fields := func(path string, fs ...[]FieldDef) {
		for _, list := range fs {
			for _, f := range list {
				if implicitNamed[f.Name] || f.Synonyms.Get(lang) != "" {
					continue
				}
				out = append(out, MissingName{Object: path, What: "field", Name: f.Name})
			}
		}
	}
	for _, n := range sortedKeys(r.Catalogs) {
		c := r.Catalogs[n]
		obj("Catalog."+n, c.Synonyms, "")
		fields("Catalog."+n, c.Attributes)
	}
	for _, n := range sortedKeys(r.Documents) {
		d := r.Documents[n]
		p := "Document." + n
		obj(p, d.Synonyms, "")
		fields(p, d.HeaderFields)
		for _, sec := range d.TabularOrder {
			if d.SectionSynonyms[sec].Get(lang) == "" {
				out = append(out, MissingName{Object: p, What: "section", Name: sec})
			}
			fields(p+"."+sec, d.TabularSections[sec])
		}
	}
	for _, n := range sortedKeys(r.Registers) {
		g := r.Registers[n]
		obj("Register."+n, g.Synonyms, "")
		fields("Register."+n, g.Dimensions, g.Resources, g.Attributes)
	}
	for _, n := range sortedKeys(r.InformationRegisters) {
		g := r.InformationRegisters[n]
		obj("InformationRegister."+n, g.Synonyms, "")
		fields("InformationRegister."+n, g.Dimensions, g.Fields)
	}
	for _, n := range sortedKeys(r.Reports) {
		obj("Report."+n, r.Reports[n].Synonyms, r.Reports[n].Title)
	}
	for _, n := range sortedKeys(r.Journals) {
		obj("Journal."+n, r.Journals[n].Synonyms, "")
	}
	for _, n := range sortedKeys(r.Tasks) {
		obj("Task."+n, r.Tasks[n].Synonyms, "")
		fields("Task."+n, r.Tasks[n].HeaderFields)
	}
	for _, n := range sortedKeys(r.Processors) {
		obj("Processor."+n, r.Processors[n].Synonyms, "")
		fields("Processor."+n, r.Processors[n].Params)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Object < out[j].Object })
	return out
}

// implicitNamed — tizim qo'shadigan maydonlar (UI ularga o'z nomini beradi).
var implicitNamed = map[string]bool{"parent": true, "is_group": true, "owner": true}
