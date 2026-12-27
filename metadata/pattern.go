package metadata

import (
	"fmt"
	"regexp"
	"regexp/syntax"
	"slices"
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
	if tree, err := syntax.Parse(rf.Pattern, syntax.Perl); err == nil && (!anchored(tree, syntax.OpBeginText) || !anchored(tree, syntax.OpEndText)) {
		el.addf(p+".pattern", "maydon %s: pattern ^ bilan boshlanib $ bilan tugashi shart, | bölsa har bir variant ham - masalan ^(a|b)$ (anchorsiz ifoda qiymatning bir qismiga mos kelib qoladi): %q", rf.Name, rf.Pattern)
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

// anchored - har bir mos keliş matn boşidan (edge = OpBeginText) yoki oxirida (OpEndText) böladimi. Birinçi va
// oxirgi belgiga qaraş yetmaydi: "^a|b$" da "a" bilan boşlangan har qanday matn mos kelardi (C-F41).
func anchored(re *syntax.Regexp, edge syntax.Op) bool {
	switch re.Op {
	case edge:
		return true
	case syntax.OpCapture, syntax.OpPlus:
		return anchored(re.Sub[0], edge)
	case syntax.OpRepeat:
		return re.Min > 0 && anchored(re.Sub[0], edge)
	case syntax.OpConcat:
		// Çegara yonidagi \b kabi nol uzunlikdagi bölak matn olmaydi - undan keyingisi (oxirida - oldingisi) qaraladi.
		for i := range re.Sub {
			s := re.Sub[i]
			if edge == syntax.OpEndText {
				s = re.Sub[len(re.Sub)-1-i]
			}
			if anchored(s, edge) {
				return true
			}
			if !zeroWidth(s) {
				return false
			}
		}
		return false
	case syntax.OpAlternate:
		for _, s := range re.Sub {
			if !anchored(s, edge) {
				return false
			}
		}
		return true
	}
	return false
}

// zeroWidth - ifoda faqat joyni tekşiradi, birorta belgi olmaydi (\b, (?m:^), böş guruh).
func zeroWidth(re *syntax.Regexp) bool {
	switch re.Op {
	case syntax.OpEmptyMatch, syntax.OpBeginLine, syntax.OpEndLine, syntax.OpBeginText, syntax.OpEndText, syntax.OpWordBoundary, syntax.OpNoWordBoundary:
		return true
	case syntax.OpCapture, syntax.OpStar, syntax.OpPlus, syntax.OpQuest, syntax.OpRepeat, syntax.OpConcat, syntax.OpAlternate:
		return !slices.ContainsFunc(re.Sub, func(s *syntax.Regexp) bool { return !zeroWidth(s) })
	}
	return false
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
