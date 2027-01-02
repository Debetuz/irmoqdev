package metadata

import (
	"slices"
	"strings"
)

// ReportFilterOps - manbali hisobotda maydon şartlari (O127, api/report_filter.go).
var ReportFilterOps = []string{"eq", "ne", "in", "has", "gt", "lt", "empty", "filled"}

// SplitReportCond - `maydon__şart` yoki `maydon:şart` kalitini ajratadi. Ikkinçi yozuv nomi `__ne` kabi tugaydigan maydon ham bor
// manba uçun: maydon nomida ikki nuqta bölmaydi, adaşiş yöq.
func SplitReportCond(key string) (field, op string, ok bool) {
	i, n := strings.LastIndex(key, "__"), 2
	if j := strings.LastIndex(key, ":"); j > i {
		i, n = j, 1
	}
	if i <= 0 || !slices.Contains(ReportFilterOps, key[i+n:]) {
		return "", "", false
	}
	return key[:i], key[i+n:], true
}

// Filterable - manbali hisobotda shu maydon böyiça tanlaş mumkinmi: aylanma hisobotida faqat registr ölçovi (qolgani hisob
// natijasi), boşqasida har manba maydoni; hisoblanadigan körsatkiç heç qaçon.
func (r *ReportDef) Filterable(name string) bool {
	if r.SourceKind == "register_turnover" {
		return slices.Contains(r.dims, name)
	}
	return slices.Contains(r.order, name)
}
