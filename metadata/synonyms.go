package metadata

import (
	"fmt"
	"maps"
	"regexp"
	"sort"
	"unicode/utf8"
)

// LocalizedString — ko'rinadigan nom tillar bo'yicha (til belgisi -> matn),
// 1C'dagi "Синоним" tengdoshi (2026-09-19, qarang CLAUDE.md "Til (i18n)").
// Identifikator (`name`) HECH QACHON tarjima qilinmaydi — u kod, YAML va API
// uchun; ko'rinadigan nom esa shu yerda, tilma-til beriladi:
//
//	name: Sale
//	synonyms: {ru: Продажа, uz-Cyrl: Сотув, uz-Latn: Sotuv, en: Sale}
//
// Til zanjiri (UI'da): tanlangan til -> en -> identifikator. Sxemada e'lon
// qilinmagan til ham bo'lishi mumkin (til paketi — `i18n/<til>.json`).
type LocalizedString map[string]string

// maxSynonymLen — bitta nomning uzunligi (belgi, rune).
const maxSynonymLen = 200

var synonymLangRe = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// Get — berilgan til uchun nom; yo'q bo'lsa en; u ham yo'q bo'lsa "".
func (ls LocalizedString) Get(lang string) string {
	if v := ls[lang]; v != "" {
		return v
	}
	return ls["en"]
}

// parseSynonyms — `synonyms:` bo'limini tekshiradi (til belgisi formati,
// bo'sh bo'lmagan va uzun bo'lmagan matn). Bo'sh xarita — nil.
func parseSynonyms(el errorList, path, owner string, raw map[string]string) LocalizedString {
	if len(raw) == 0 {
		return nil
	}
	langs := make([]string, 0, len(raw))
	for l := range raw {
		langs = append(langs, l)
	}
	sort.Strings(langs)
	out := make(LocalizedString, len(raw))
	for _, l := range langs {
		v := raw[l]
		switch {
		case !synonymLangRe.MatchString(l):
			el.addf(path, "%s: synonyms'da til belgisi noto'g'ri: %q (masalan ru, uz-Latn, uz-Cyrl, en)", owner, l)
			continue
		case v == "":
			el.addf(path, "%s: synonyms[%s] bo'sh", owner, l)
			continue
		case utf8.RuneCountInString(v) > maxSynonymLen:
			el.addf(path, "%s: synonyms[%s] juda uzun (ruxsat: %d belgi)", owner, l, maxSynonymLen)
			continue
		}
		out[l] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// MergeSynonyms - over tillari own ustiga qöyiladi (yangi xarita: own maydon yoki platforma bilan umumiy).
func MergeSynonyms(own, over LocalizedString) LocalizedString {
	if len(over) == 0 {
		return own
	}
	out := make(LocalizedString, len(own)+len(over))
	maps.Copy(out, own)
	maps.Copy(out, over)
	return out
}

// parseSectionSynonyms — hujjatning `section_synonyms:` bo'limi: kalit —
// mavjud tabel qismi nomi.
func parseSectionSynonyms(el errorList, docName string, raw map[string]map[string]string, sections map[string][]rawField) map[string]LocalizedString {
	if len(raw) == 0 {
		return nil
	}
	out := make(map[string]LocalizedString, len(raw))
	for _, sec := range sortedKeys(raw) {
		if _, ok := sections[sec]; !ok {
			el.addf("section_synonyms."+sec, "Document.%s: section_synonyms'da %q — bunday tabel qismi yo'q", docName, sec)
			continue
		}
		if ls := parseSynonyms(el, "section_synonyms."+sec, fmt.Sprintf("Document.%s tabel qismi %s", docName, sec), raw[sec]); ls != nil {
			out[sec] = ls
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// parseValueSynonyms — enum qiymatlari (`value_synonyms:`) va hujjat holatlari
// (`state_synonyms:`) uchun: kalit — e'lon qilingan qiymat/holat nomi. `what` —
// xato matnida ("enum qiymati" / "holat").
func parseValueSynonyms(el errorList, path, owner, what string, raw map[string]map[string]string, allowed []string) map[string]LocalizedString {
	if len(raw) == 0 {
		return nil
	}
	// allowed == nil — kalitlar ro'yxati HALI ma'lum emas (masalan `query:`
	// hisobotining ustunlari finalize'dan keyin aniqlanadi): tekshiruv
	// chaqiruvchida, keyinroq bajariladi.
	ok := make(map[string]bool, len(allowed))
	for _, a := range allowed {
		ok[a] = true
	}
	out := make(map[string]LocalizedString, len(raw))
	for _, k := range sortedKeys(raw) {
		if allowed != nil && !ok[k] {
			el.addf(path+"."+k, "%s: %s'da %q — bunday %s yo'q", owner, path, k, what)
			continue
		}
		if ls := parseSynonyms(el, path+"."+k, fmt.Sprintf("%s (%s %s)", owner, what, k), raw[k]); ls != nil {
			out[k] = ls
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
