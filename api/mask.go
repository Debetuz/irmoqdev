package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Maydonni yashirish — maskalash (2026-10-02). Rolda `hidden_fields: {catalogs|documents|info_registers:
// {Obyekt: [maydon, ...]}}`: maydon javoblardan olib tashlanadi (ro'yxat, bitta yozuv, /metadata, forma),
// uni yozishga urinish — 403, uni ishlatadigan manbali hisobot — 403. Maydon yashirin, agar o'qishga ruxsat
// beruvchi BARCHA rollar uni yashirsa (bitta ochiq rol — maydon ko'rinadi). Admin va ochiq rejim — yashirish yo'q.
// So'rov tili/konsoli yashirishni aylanib o'tadi — cheklangan foydalanuvchiga berilmaydi (restricted()).

// hiddenSet — p uchun group/object ustida yashirin maydonlar (nil — yo'q).
func (p *principal) hiddenSet(group, object string) map[string]bool {
	if p == nil || p.Admin {
		return nil
	}
	var hidden map[string]bool
	granted := false
	for _, d := range p.defs {
		if !d.Can(group, object, metadata.ActionRead) && !d.Can(group, object, metadata.ActionWrite) {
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

// maskMap — yashirin maydonlarni javob xaritasidan olib tashlaydi.
func maskMap(m map[string]any, hidden map[string]bool) map[string]any {
	for f := range hidden {
		delete(m, f)
	}
	return m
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

// writeHiddenOK — yozish tanasida yashirin maydon bo'lsa false (javob yozilgan: 403).
func (s *Server) writeHiddenOK(w http.ResponseWriter, r *http.Request, group, object string, fields map[string]any) bool {
	for f := range s.hiddenFor(r, group, object) {
		if _, ok := fields[f]; ok {
			writeRowForbidden(w, fmt.Errorf("%q maydoni siz uchun yashirin — uni yozib bo'lmaydi", f))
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

// maskMetadata — /metadata'dagi katalog/hujjat/ma'lumot registri yozuvlaridan yashirin maydonlarni olib tashlaydi
// (forma guruhlari ham).
func (s *Server) maskMetadata(p *principal, group string, list []map[string]any, fieldsKey string) {
	if p == nil || p.Admin {
		return
	}
	for _, it := range list {
		name, _ := it["name"].(string)
		hidden := p.hiddenSet(group, name)
		if len(hidden) == 0 {
			continue
		}
		if fs, ok := it[fieldsKey].([]fieldJSON); ok {
			it[fieldsKey] = filterFieldJSON(fs, hidden)
		}
		if names, ok := it["search_fields"].([]string); ok && names != nil { // hammasi yaşirin bölsa [] - ekranda qidiruv öçiq
			keep := make([]string, 0, len(names))
			for _, n := range names {
				if !hidden[n] { // "qism.maydon" yaşirilmaydi - hidden_fields faqat sarlavha maydonlari
					keep = append(keep, n)
				}
			}
			it["search_fields"] = keep
		}
		if form, ok := it["form"].(map[string]any); ok {
			if groups, ok := form["groups"].([]map[string]any); ok {
				for _, g := range groups {
					if names, ok := g["fields"].([]string); ok {
						keep := make([]string, 0, len(names))
						for _, n := range names {
							if !hidden[n] {
								keep = append(keep, n)
							}
						}
						g["fields"] = keep
					}
				}
			}
		}
	}
}
