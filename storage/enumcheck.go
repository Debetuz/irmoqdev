package storage

import (
	"regexp"
	"sort"
	"strings"
)

// EnumCheck - jadval taʼrifidagi `CHECK (ustun IN ('a', 'b'))` çeklovi: enum maydoni, hujjat holatlari, harakat turi.
// Ruxsat etilgan qiymatlar sxemadan keladi; ular özgarganda (tekşiruv H6, 2026-12-20) migratsiya bazadagi çeklovni
// yangilaydi - aks holda yangi qiymat eski çeklov bilan rad etilardi.
type EnumCheck struct {
	Column string
	Values []string
	Text   string // taʼrifdagi aniq matn (SQLite jadvalni qayta qurişda almaştirişi uçun)
}

var (
	enumCheckRe = regexp.MustCompile(`(?i)CHECK\s*\(\s*"?([A-Za-z_][A-Za-z0-9_]*)"?\s+IN\s*\(((?:\s*'(?:[^']|'')*'\s*,?)*)\)\s*\)`)
	quotedRe    = regexp.MustCompile(`'((?:[^']|'')*)'`)
)

// EnumChecks - taʼrifdagi barça `CHECK (ustun IN (...))` çeklovlari, kalit - ustun nomi kiçik harfda.
func EnumChecks(stmt string) map[string]EnumCheck {
	out := map[string]EnumCheck{}
	for _, m := range enumCheckRe.FindAllStringSubmatch(stmt, -1) {
		out[strings.ToLower(m[1])] = EnumCheck{Column: m[1], Values: QuotedValues(m[2]), Text: m[0]}
	}
	return out
}

// QuotedValues - matndagi qöştirnoqli literallar (ikkita apostrof - bitta apostrof). PostgreSQL saqlagan çeklov körinişidan
// (`... = ANY (ARRAY['a'::character varying, ...])`) ham qiymatlarni şu oladi.
func QuotedValues(s string) []string {
	var out []string
	for _, m := range quotedRe.FindAllStringSubmatch(s, -1) {
		out = append(out, strings.ReplaceAll(m[1], "''", "'"))
	}
	return out
}

// SameValues - ikki qiymatlar töplami bir xilmi (tartib ahamiyatsiz).
func SameValues(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	x := append([]string(nil), a...)
	y := append([]string(nil), b...)
	sort.Strings(x)
	sort.Strings(y)
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// RemovedValues - old'da bor, new'da yöq qiymatlar (sxemadan olib taşlangan).
func RemovedValues(oldVals, newVals []string) []string {
	have := map[string]bool{}
	for _, v := range newVals {
		have[v] = true
	}
	var out []string
	for _, v := range oldVals {
		if !have[v] {
			out = append(out, v)
		}
	}
	return out
}

// NormalizeEnumChecks - `CHECK (ustun IN (...))` dagi qiymatlar röyxatini bir xil belgi bilan almaştiradi. Konfigurator
// "▶" taʼriflarni qator böyiça soliştiradi: enum qiymatlari özgarişi endi migratsiya bilan qöllanadi, uni "jadval
// tuzilişi özgardi" deb rad etmaslik kerak.
func NormalizeEnumChecks(s string) string {
	return enumCheckRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := enumCheckRe.FindStringSubmatch(m)
		return "CHECK (" + sub[1] + " IN (*))"
	})
}
