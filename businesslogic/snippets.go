package businesslogic

// Tayyor kod namunalari (O90, 1C «Шаблоны текста» namunasi). Konfigurator ularni avtotöldirişda va «Namuna qöyiş»
// oynasida körsatadi; sarlavhasi - UI katalogida `cfg.snip_<id>`. Body - Monaco snippet sintaksisi: ${1:matn}, $0.
// Snippets_test har namunani tahlil qiladi va faqat körsatilgan kontekstlarda bor nomlar işlatilganini tekşiradi.

// Snippet - bitta namuna.
type Snippet struct {
	ID       string   `json:"id"`
	Contexts []string `json:"contexts"`
	Body     string   `json:"body"`
}

var (
	queryCtx = []string{CtxPosting, CtxFill, CtxOnChange, CtxProcessor, CtxHTTP, CtxWrite, CtxQuestion, CtxDelete, CtxUnpost, CtxOpen, CtxPrint, CtxExternal}
	msgCtx   = []string{CtxPosting, CtxOnChange, CtxProcessor, CtxWrite, CtxDelete, CtxUnpost, CtxOpen}
)

// Snippets - namunalar, körsatiş tartibida.
var Snippets = []Snippet{
	{"if", everyCtx, "if ${1:shart} {\n\t$0\n}"},
	{"if_else", everyCtx, "if ${1:shart} {\n\t$2\n} else {\n\t$0\n}"},
	{"for_rows", allCtx, "for ${1:r} in ${2:rows} {\n\t$0\n}"},
	{"rows_total", []string{CtxPosting}, "total := decimal(\"0\")\nfor r in ${1:rows} { total = total + decimal(r.${2:amount}) }$0"},
	{"reject_empty", []string{CtxWrite}, "if !is_filled(object.${1:title}) { reject(\"${2:Maydonni töldiring}\") }$0"},
	{"unique_title", []string{CtxWrite},
		"same := query.run(\"SELECT t.id AS id FROM Catalog.${1:Items} AS t WHERE t.title = &Title AND t.deleted = FALSE\", {Title: object.title})\n" +
			"for s in same {\n\tif is_new || s.id != id { reject(\"${2:Bunday nom bor}\") }\n}$0"},
	{"positive_amount", []string{CtxPosting},
		"amount := decimal(header.${1:amount})\nif amount <= decimal(\"0\") { reject(\"${2:Summa musbat bölişi kerak}\") }$0"},
	{"query", queryCtx,
		"${1:list} := query.run(\"SELECT t.title AS title FROM ${2:Catalog.Items} AS t WHERE t.id = &Id\", {Id: ${3:qiymat}})\n" +
			"for x in ${1:list} {\n\t$0\n}"},
	{"movement_rows", []string{CtxPosting},
		"for r in ${1:rows} {\n\tmovements.${2:Stock}.add({movement_kind: \"${3:receipt}\", ${4:item}: r.${4:item}, ${5:qty}: decimal(r.${5:qty})})\n}$0"},
	{"ledger_entry", []string{CtxPosting},
		"entries.${1:Accounting}.add({debit: \"${2:1010}\", credit: \"${3:6010}\", ${4:amount}: decimal(header.${4:amount})})$0"},
	{"ask_confirm", []string{CtxQuestion}, "if ${1:shart} { ask(\"${2:Davom etamizmi?}\") }$0"},
	{"new_document", []string{CtxOpen}, "if is_new {\n\tset_header({${1:note}: ${2:user}})\n}$0"},
	{"row_amount", []string{CtxOnChange}, "set_row({${1:amount}: decimal(row.${2:qty}) * decimal(row.${3:price})})$0"},
	{"message", msgCtx, "user_message(\"${1:Xabar}\")$0"},
	{"log_rows", []string{CtxProcessor},
		"for x in query.run(\"SELECT t.title AS title FROM Catalog.${1:Items} AS t\") {\n\tlog(x.title)\n}$0"},
}
