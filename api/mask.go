package api

import (
	"fmt"
	"net/http"

	"github.com/Debetuz/irmoqdev/metadata"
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
