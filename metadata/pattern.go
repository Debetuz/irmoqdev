package metadata

import (
	"fmt"
	"regexp"
	"strings"
)

// Maydon formati (B61, 2026-12-01; Friedl "Mastering Regular Expressions"): string maydonda ixtiyoriy
//
//	pattern: "^([0-9]{9}|[0-9]{14})?$"
//	pattern_message: {ru: "ИНН - 9 цифр", uz-Cyrl: "СТИР - 9 рақам", ...}
//
// Ifoda Go `regexp` (RE2): vaqt har doim chiziqli, halokatli ortga qaytish (catastrophic backtracking) yo'q.
// Anchor (^ va $) MAJBURIY - anchorsiz ifoda qiymatning bir qismiga mos kelib qoladi ("12345abc" ham "[0-9]+"ga
// mos), bu Fridlning asosiy ogohlantirishi. Tekshiruv faqat YOZISHDA (API, import, skript): bazadagi eski
// qiymatlar o'qiladi va o'zgartirilmaguncha qoladi (expand/contract). Mamlakatga xos format Go'da emas, YAML'da.

const maxPatternLen = 500

func parseFieldPattern(el errorList, p string, f *FieldDef, t DataType, rf rawField) {
	if rf.Pattern == "" {
		if len(rf.PatternMessage) > 0 {
			el.addf(p+".pattern_message", "maydon %s: pattern_message faqat pattern bilan birga", rf.Name)
		}
		return
	}
	if t != TypeString {
		el.addf(p+".pattern", "maydon %s: pattern faqat type: string uchun (tip: %s)", rf.Name, t)
		return
	}
	if len(rf.Pattern) > maxPatternLen {
		el.addf(p+".pattern", "maydon %s: pattern juda uzun (%d belgi, ruxsat %d)", rf.Name, len(rf.Pattern), maxPatternLen)
		return
	}
	if !strings.HasPrefix(rf.Pattern, "^") || !strings.HasSuffix(rf.Pattern, "$") || strings.HasSuffix(rf.Pattern, `\$`) {
		el.addf(p+".pattern", "maydon %s: pattern ^ bilan boshlanib $ bilan tugashi shart (anchorsiz ifoda qiymatning bir qismiga mos kelib qoladi): %q", rf.Name, rf.Pattern)
		return
	}
	re, err := regexp.Compile(rf.Pattern)
	if err != nil {
		el.addf(p+".pattern", "maydon %s: pattern noto'g'ri: %v", rf.Name, err)
		return
	}
	f.Pattern, f.pattern = rf.Pattern, re
	f.PatternMessage = parseSynonyms(el, p+".pattern_message", "maydon "+rf.Name, rf.PatternMessage)
}

// CheckPattern — qiymat formatga mos kelmasa xato (xabarda pattern_message, bo'lmasa ifodaning o'zi).
// Ixtiyoriy maydonning bo'sh qiymati tekshirilmaydi.
func (f FieldDef) CheckPattern(v string) error {
	if f.pattern == nil || (v == "" && (f.Optional || f.GroupOptional)) {
		return nil
	}
	if f.pattern.MatchString(v) {
		return nil
	}
	msg := f.PatternMessage.Get("uz-Latn")
	if msg == "" {
		msg = "format: " + f.Pattern
	}
	return fmt.Errorf("%q formatga mos emas (%s)", v, msg)
}
