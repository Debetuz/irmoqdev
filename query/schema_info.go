package query

import (
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// So'rov tili sxemasi tashqariga (2026-09-24) — muharrirning avtoto'ldirishi
// uchun. Manba YAGONA: relations.go'dagi haqiqiy jadval tavsiflari, ya'ni
// takliflar til bilan hech qachon ajralib ketmaydi (UI'da ro'yxatni qo'lda
// takrorlash xavfi yo'q qilinadi).

// RelationInfo — so'rovda manba bo'la oladigan bitta jadval.
type RelationInfo struct {
	Name    string       `json:"name"`              // "Catalog.Items", "Document.Sale.rows", "Register.Stock"
	Kind    string       `json:"kind"`              // catalog | document | section | register | inforegister | ledger | chart
	Virtual []string     `json:"virtual,omitempty"` // shu manba uchun virtual jadvallar: "Balance", "Turnover", ...
	Columns []ColumnInfo `json:"columns"`
}

// ColumnInfo — ustun: nomi, turi va (havola bo'lsa) qaysi obyektga ishora qilishi
// (havola bo'ylab o'tish — `e.supplier.title` — shu orqali taklif qilinadi).
type ColumnInfo struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	RefKind string `json:"ref_kind,omitempty"`
	RefName string `json:"ref_name,omitempty"`
}

// SchemaInfo — muharrirga kerak bo'lgan hamma narsa.
type SchemaInfo struct {
	Relations []RelationInfo `json:"relations"`
	Functions []string       `json:"functions"`
	Keywords  []string       `json:"keywords"`
	Reserved  []string       `json:"reserved"` // qöştirnoqsiz nom böla olmaydigan sözlar
}

// keywordList — tilning kalit so'zlari (lexer/parser bilan bir xil ro'yxat emas —
// bu FAQAT taklif uchun, shuning uchun eng ko'p ishlatiladiganlar).
var keywordList = []string{
	"SELECT", "DISTINCT", "AS", "FROM", "JOIN", "LEFT JOIN", "RIGHT JOIN", "FULL JOIN", "INNER JOIN", "ON",
	"WHERE", "GROUP BY", "HAVING", "ORDER BY", "ASC", "DESC", "LIMIT", "OFFSET",
	"UNION", "UNION ALL", "TOTALS", "BY", "OVERALL", "CASE", "WHEN", "THEN", "ELSE", "END",
	"AND", "OR", "NOT", "IN", "IS NULL", "IS NOT NULL", "BETWEEN", "LIKE", "EXISTS", "TRUE", "FALSE", "NULL", "CAST",
}

// Schema — sxemadagi barcha manbalar va ularning ustunlari.
func Schema(reg *metadata.SchemaRegistry) SchemaInfo {
	ix := newSchemaIndex(reg)
	out := SchemaInfo{Keywords: keywordList}
	for f := range funcs {
		out.Functions = append(out.Functions, f)
	}
	sort.Strings(out.Functions)
	out.Reserved = slices.Sorted(maps.Keys(reserved))

	names := func(m map[string]string) []string { // asl nomlar, alifbo tartibida
		out := make([]string, 0, len(m))
		for _, v := range m {
			out = append(out, v)
		}
		sort.Strings(out)
		return out
	}
	add := func(kind, label string, rel *relation, virtual ...string) {
		if rel == nil {
			return
		}
		ri := RelationInfo{Name: label, Kind: kind, Virtual: virtual}
		for _, c := range rel.cols {
			ri.Columns = append(ri.Columns, ColumnInfo{Name: c.name, Type: c.t.ColType.String(), RefKind: c.t.refKind, RefName: c.t.refName})
		}
		out.Relations = append(out.Relations, ri)
	}
	for _, n := range names(ix.catalogs) {
		add("catalog", "Catalog."+n, ix.catalog(n))
	}
	for _, n := range names(ix.documents) {
		add("document", "Document."+n, ix.document(n))
		doc := reg.Documents[n]
		for _, s := range doc.TabularOrder {
			add("section", "Document."+n+"."+s, ix.section(n, s))
		}
	}
	for _, n := range names(ix.registers) {
		var virt []string
		if reg.Registers[n].Kind == metadata.KindBalance {
			virt = []string{"Balance", "Turnover", "BalanceAndTurnover"}
		}
		add("register", "Register."+n, ix.register(n), virt...)
	}
	for _, n := range names(ix.infoRegs) {
		var virt []string
		if reg.InformationRegisters[n].Periodic {
			virt = []string{"SliceLast"}
		}
		add("inforegister", "InfoRegister."+n, ix.infoRegister(n), virt...)
	}
	for _, n := range names(ix.ledgers) {
		add("ledger", "Ledger."+n, ix.ledger(n), "Balance", "Turnover", "TurnoverDrCr", "BalanceAndTurnover")
	}
	for _, n := range names(ix.charts) {
		add("chart", "Chart."+n, ix.chart(n))
	}
	sort.Slice(out.Relations, func(i, j int) bool {
		return strings.ToLower(out.Relations[i].Name) < strings.ToLower(out.Relations[j].Name)
	})
	return out
}
