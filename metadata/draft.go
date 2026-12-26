package metadata

import "maps"

// Töliq bölmagan qoralama (0.60, A3; 1C «Записать» va «Провести» farqi): `incomplete_drafts: true` hujjatni majburiy
// maydonlari böş holda ham saqlaşga ruxsat beradi, ötkaziş esa hammasini talab qiladi (document.CheckComplete).
//
// Qoralama uçun qoidalar alohida yozilmagan: DraftView - şu hujjatning barça maydonlari ixtiyoriy bölgan nusxasi, saqlaş yöli
// va jadval ustunlari uni oddiy ixtiyoriy maydon kabi işlaydi. Böş matn - "", qolganlari - NULL.

// DraftView - qoralamani saqlaş qoidalari bilan hujjat; `incomplete_drafts` yöq bölsa hujjatning özi.
func (d *DocumentDef) DraftView() *DocumentDef {
	if d.draft == nil {
		return d
	}
	return d.draft
}

// setDraftViews - Link va Postable'dan keyin.
func setDraftViews(el errorList, fileOf map[string]string, reg *SchemaRegistry) {
	for _, name := range sortedKeys(reg.Documents) {
		d := reg.Documents[name]
		if !d.IncompleteDrafts {
			continue
		}
		if !d.Postable {
			el.withFile(fileOf["Document."+name]).addf("incomplete_drafts",
				"Document.%s: incomplete_drafts faqat ötkaziladigan hujjatda - maydonlar töldirilgani ötkazişda tekşiriladi", name)
			continue
		}
		v := *d
		v.HeaderFields = draftFields(d.HeaderFields)
		v.headerMap = indexFields(v.HeaderFields)
		v.TabularSections = maps.Clone(d.TabularSections)
		v.tableMaps = make(map[string]map[string]FieldDef, len(d.TabularSections))
		for sec, fields := range d.TabularSections {
			v.TabularSections[sec] = draftFields(fields)
			v.tableMaps[sec] = indexFields(v.TabularSections[sec])
		}
		d.draft = &v
	}
}

// draftFields - fields nusxasi, tölmasligi mumkin bölgan maydonlar ixtiyoriy. Bool doim qiymatli, xususiyatlar tölami
// (ПВХ) özi ixtiyoriy, formulani server hisoblaydi.
func draftFields(fields []FieldDef) []FieldDef {
	out := make([]FieldDef, len(fields))
	for i, f := range fields {
		f.RequiredWhen = nil
		if f.CanBeBlank() {
			f.Optional = true
		}
		out[i] = f
	}
	return out
}

// CanBeBlank - maydon böş qolişi mumkin bölgan turda (bool, formula va xususiyatlar tölami - yöq).
func (f FieldDef) CanBeBlank() bool {
	if f.Formula != nil || f.Type == TypeBool {
		return false
	}
	_, chars := f.RefChartOfCharacteristics()
	return !chars
}
