package api

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Maydonni yashirish — maskalash (2026-10-02). Rolda `hidden_fields: {catalogs|documents|info_registers:
// {Obyekt: [maydon, ...]}}`: maydon javoblardan olib tashlanadi (ro'yxat, bitta yozuv, /metadata, forma),
// uni yozishga urinish — 403, uni ishlatadigan manbali hisobot — 403. Maydon yashirin, agar o'qishga ruxsat
// beruvchi BARCHA rollar uni yashirsa (bitta ochiq rol — maydon ko'rinadi). Yoziş alohida hisoblanadi, faqat yoziş
// huquqini bergan rollar böyiça (O115): faqat yozadigan rol öqişda maydonni oçmaydi, faqat öqiydigani - yozişda.
// Admin va ochiq rejim — yashirish yo'q.
// So'rov tili/konsoli yashirishni aylanib o'tadi — cheklangan foydalanuvchiga berilmaydi (restricted()).

// hiddenSet — p uchun group/object ustida o'qishda yashirin maydonlar (nil — yo'q). Öqiş huquqi umuman yöq bölsa (yoziş
// yoki ötkaziş javobi), biror rol yaşirgan hamma maydon: maydonni oçadigan rol yöq.
func (p *principal) hiddenSet(group, object string) map[string]bool {
	if p == nil || p.Admin {
		return nil
	}
	if p.can(group, object, metadata.ActionRead) {
		return p.hiddenBy(group, object, metadata.ActionRead)
	}
	hidden := map[string]bool{}
	for _, d := range p.defs {
		for _, f := range d.HiddenFields(group, object) {
			hidden[f] = true
		}
	}
	return hidden
}

// lockedSet - p yoza olmaydigan maydonlar: yoziş huquqini bergan hamma rol ularni yaşiradi. Öqişda körinişi mumkin.
func (p *principal) lockedSet(group, object string) map[string]bool {
	return p.hiddenBy(group, object, metadata.ActionWrite)
}

// hiddenBy - action huquqini bergan rollarning hammasi yaşirgan maydonlar.
func (p *principal) hiddenBy(group, object, action string) map[string]bool {
	if p == nil || p.Admin {
		return nil
	}
	var hidden map[string]bool
	granted := false
	for _, d := range p.defs {
		if !d.Can(group, object, action) {
			continue
		}
		fields := d.HiddenFields(group, object)
		if len(fields) == 0 {
			return nil // bitta ochiq rol — hammasi ko'rinadi
		}
		cur := make(map[string]bool, len(fields))
		for _, f := range fields {
			cur[f] = true
		}
		if !granted {
			hidden, granted = cur, true
			continue
		}
		for f := range hidden { // kesishma: hamma rol yashirgan maydonlar
			if !cur[f] {
				delete(hidden, f)
			}
		}
	}
	return hidden
}

// maskMap — yashirin maydonlarni javob xaritasidan olib tashlaydi. Harfning katta-kiçikligi farq qilmaydi: hidden sxemadagi
// nom (`purchasePrice`), baza esa ustun nomini kiçik harf bilan qaytaradi (O134).
func maskMap[V any](m map[string]V, hidden map[string]bool) map[string]V {
	if len(hidden) == 0 {
		return m
	}
	for name := range m {
		if hidden[name] || hiddenFold(hidden, name) {
			delete(m, name)
		}
	}
	return m
}

func hiddenFold(hidden map[string]bool, name string) bool {
	for f := range hidden {
		if strings.EqualFold(f, name) {
			return true
		}
	}
	return false
}

func (s *Server) hiddenFor(r *http.Request, group, object string) map[string]bool {
	return principalOf(r).hiddenSet(group, s.canonicalName(group, object))
}

// maskList — recordJSON ro'yxatini maskalaydi (hidden bo'sh bo'lsa o'zgarishsiz).
func maskList(list []map[string]any, hidden map[string]bool) []map[string]any {
	if len(hidden) == 0 {
		return list
	}
	for _, m := range list {
		maskMap(m, hidden)
	}
	return list
}

// writeHiddenOK — yozish tanasida yozib bölmaydigan maydon (lockedSet) bo'lsa false (javob yozilgan: 403).
func (s *Server) writeHiddenOK(w http.ResponseWriter, r *http.Request, group, object string, fields map[string]any) bool {
	for f := range principalOf(r).lockedSet(group, s.canonicalName(group, object)) {
		if _, ok := fields[f]; ok {
			writeRowForbidden(w, fmt.Errorf("%q maydonini yozişga ruxsatingiz yöq", f))
			return false
		}
	}
	return true
}

// errHiddenField - röyxat parametri yaşirin maydonga murojaat qilgan (403).
var errHiddenField = errors.New("maydon siz uchun yashirin")

// hideListFields - yaşirin maydonlarni röyxat sörovidan çiqaradi: ular böyiça filtr, oraliq va saralaş - errHiddenField
// (aks holda "topildi / topilmadi" javobi qiymatni taxmin qilişga imkon beradi); `q` qidiruvi (known va paths) va sxemaning
// standart tartibi (order_by) ularni hisobga olmaydi. applyListFilters'dan OLDIN çaqiriladi.
func hideListFields(q *storage.Query, r *http.Request, hidden map[string]bool, known map[string]metadata.FieldDef,
	paths []metadata.SearchPath) ([]metadata.SearchPath, error) {
	if len(hidden) == 0 {
		return paths, nil
	}
	for key, vals := range r.URL.Query() {
		names := []string{key}
		if key == "sort" {
			names = append(names, vals...)
		}
		if base, _, ok := strings.Cut(key, "."); ok {
			names = append(names, base)
		}
		if base, ok := strings.CutSuffix(key, "__in"); ok {
			names = append(names, base)
		}
		if base, _, ok := rangeKey(key); ok {
			names = append(names, base)
		}
		for _, n := range names {
			if hidden[n] {
				return nil, fmt.Errorf("%w: %q bo'yicha filtrlab yoki saralab bo'lmaydi", errHiddenField, n)
			}
		}
	}
	for f := range hidden {
		delete(known, f)
	}
	var keys []storage.OrderKey
	for _, k := range q.OrderKeys {
		if !hidden[k.Column] {
			keys = append(keys, k)
		}
	}
	q.OrderKeys = keys
	return hideSearchPaths(paths, hidden), nil
}

func hideSearchPaths(paths []metadata.SearchPath, hidden map[string]bool) []metadata.SearchPath {
	out := make([]metadata.SearchPath, 0, len(paths))
	for _, p := range paths {
		if p.Section != "" || !hidden[p.Field] {
			out = append(out, p)
		}
	}
	return out
}

// writeListError - röyxat parametrlari xatosi: yaşirin maydon - 403, qolgani odatdagidek.
func writeListError(w http.ResponseWriter, err error) {
	if errors.Is(err, errHiddenField) {
		writeRowForbidden(w, err)
		return
	}
	writeError(w, err)
}

// metaFieldNames — /metadata javobidagi maydon ro'yxatidan yashirinlarini olib tashlaydi.
func filterFieldJSON(fs []fieldJSON, hidden map[string]bool) []fieldJSON {
	if len(hidden) == 0 {
		return fs
	}
	out := make([]fieldJSON, 0, len(fs))
	for _, f := range fs {
		if !hidden[f.Name] {
			out = append(out, f)
		}
	}
	return out
}

// lockFieldJSON - körinadigan, lekin yozib bölmaydigan maydonlarga `locked` belgisi; asl röyxat özgarmaydi.
func lockFieldJSON(fs []fieldJSON, locked map[string]bool) []fieldJSON {
	if len(locked) == 0 {
		return fs
	}
	out := append([]fieldJSON(nil), fs...)
	for i := range out {
		out[i].Locked = locked[out[i].Name]
	}
	return out
}

// hiddenName - maydon şartidagi nom: sxema uni katta-kiçik harfga qaramay topadi.
func hiddenName(hidden map[string]bool, name string) bool {
	for n := range hidden {
		if hidden[n] && strings.EqualFold(n, name) {
			return true
		}
	}
	return false
}

// maskConds - yaşirin maydonga qöyilgan şart örniga uning natijasi: qiymat formada yöq, şuning uçun natija doim bitta (app.js condMatch ham
// uni böş deb oladi). Maydon nomi va çegarasi şunda oşkor bölmaydi; asl röyxat özgarmaydi.
func maskConds(fs []fieldJSON, hidden map[string]bool) []fieldJSON {
	if len(hidden) == 0 {
		return fs
	}
	out := slices.Clone(fs)
	for i := range out {
		for _, conds := range []*[]condJSON{&out[i].VisibleWhen, &out[i].RequiredWhen, &out[i].ReadonlyWhen} {
			*conds = slices.Clone(*conds)
			for j, c := range *conds {
				if hiddenName(hidden, c.Field) {
					met := metadata.FieldCondition{Field: c.Field, Op: c.Op, Values: c.Values}.Match(nil, nil)
					(*conds)[j] = condJSON{Op: metadata.CondEmpty, Values: []string{strconv.FormatBool(met)}}
				}
			}
		}
	}
	return out
}

// maskMetadata — /metadata'dagi katalog/hujjat/ma'lumot registri yozuvlaridan yashirin maydonlarni olib tashlaydi
// (forma guruhlari ham), yozib bölmaydiganini belgilaydi.
func (s *Server) maskMetadata(p *principal, group string, list []map[string]any, fieldsKey string) {
	if p == nil || p.Admin {
		return
	}
	for _, it := range list {
		name, _ := it["name"].(string)
		hidden := p.hiddenSet(group, name)
		if fs, ok := it[fieldsKey].([]fieldJSON); ok {
			locked := maps.Clone(p.lockedSet(group, name))
			if doc, ok := s.reg().Document(name); ok && group == metadata.PermDocuments && doc.PostExternal != nil {
				if locked == nil {
					locked = map[string]bool{}
				}
				for _, f := range doc.PostExternal.ResultFields { // ularni taşqi çaqiruv yozadi (externalResultInput)
					locked[f] = true
				}
			}
			it[fieldsKey] = maskConds(lockFieldJSON(filterFieldJSON(fs, hidden), locked), hidden)
		}
		if len(hidden) == 0 {
			continue
		}
		if names, ok := it["search_fields"].([]string); ok && names != nil { // hammasi yaşirin bölsa [] - ekranda qidiruv öçiq
			it["search_fields"] = dropNames(names, hidden) // "qism.maydon" yaşirilmaydi - hidden_fields faqat sarlavha maydonlari
		}
		if names, ok := it["on_change"].([]string); ok {
			it["on_change"] = dropNames(names, hidden)
		}
		if lf, ok := it["list_form"].(map[string]any); ok {
			lf["columns"], lf["hidden"] = dropNames(lf["columns"].([]string), hidden), dropNames(lf["hidden"].([]string), hidden)
		}
		if keys, ok := it["order_by"].([]map[string]any); ok && len(keys) > 0 {
			if keys = slices.DeleteFunc(keys, func(k map[string]any) bool { return hidden[k["field"].(string)] }); len(keys) == 0 {
				keys = nil // tartib qolmadi - UI standartini qöyadi
			}
			it["order_by"] = keys
		}
		if rules, ok := it["list_format"].([]map[string]any); ok { // şarti yaşirin maydonda: qiymati kelmaydi, rang ham bölmaydi
			it["list_format"] = slices.DeleteFunc(rules, func(rl map[string]any) bool {
				return rl["section"] == "" && (hidden[rl["field"].(string)] || // tabel qismi qoidasida nomlar uning öz ustunlari
					slices.ContainsFunc(rl["when"].([]condJSON), func(c condJSON) bool { return hidden[c.Field] }))
			})
		}
		if form, ok := it["form"].(map[string]any); ok {
			if groups, ok := form["groups"].([]map[string]any); ok {
				for _, g := range groups {
					if names, ok := g["fields"].([]string); ok {
						g["fields"] = dropNames(names, hidden)
					}
				}
			}
			if items, ok := form["layout"].([]map[string]any); ok {
				form["layout"] = dropFormFields(items, hidden)
			}
		}
	}
}

// dropFormFields - forma daraxtidan yaşirin maydonlarni oladi (formItemsJSON natijasi har sörovda yangi).
func dropFormFields(items []map[string]any, hidden map[string]bool) []map[string]any {
	keep := make([]map[string]any, 0, len(items))
	for _, it := range items {
		if it["kind"] == "field" && hidden[it["name"].(string)] {
			continue
		}
		if sub, ok := it["items"].([]map[string]any); ok {
			it["items"] = dropFormFields(sub, hidden)
		}
		keep = append(keep, it)
	}
	return keep
}
