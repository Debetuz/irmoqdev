package schemacheck

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const fieldsSale = `kind: document
name: Sale
header:
  - {name: note, type: string, length: 50}
  - {name: item, type: ref, ref: Catalog.Items}
tabular_sections:
  goods:
    - {name: item, type: ref, ref: Catalog.Items}
    - {name: qty, type: decimal, precision: 12, scale: 3}
`

func fieldsCheck(t *testing.T, tail string, more ...string) []Problem {
	t.Helper()
	m := map[string]string{"catalogs/items.yaml": itemsYAML, "documents/sale.yaml": fieldsSale + tail}
	for i := 0; i+1 < len(more); i += 2 {
		m[more[i]] = more[i+1]
	}
	return Check(fsOf(m))
}

func block(key, src string) string {
	return key + ": |\n  " + strings.ReplaceAll(strings.TrimSpace(src), "\n", "\n  ") + "\n"
}

// Sxemada yöq maydon Tengo'da jim `undefined` beradi - tekşiruv uni yozilgan qatorida aytadi.
func TestCheck_FieldUnknown(t *testing.T) {
	onChange := func(key, src string) string {
		return "on_change:\n  " + key + ": |\n    " + strings.ReplaceAll(src, "\n", "\n    ") + "\n"
	}
	for _, c := range []struct{ name, tail, want string }{
		{"header", block("script_inline", `x := header.notee`), "header.notee"},
		{"header[]", block("script_inline", `x := header["notee"]`), "header.notee"},
		{"nusxa", block("script_inline", "h := copy(header)\nx := h.notee"), "h.notee"},
		{"qator", block("script_inline", "for r in goods {\n  x := r.qtyy\n}"), "r.qtyy"},
		{"indeksli qator", block("script_inline", "for i, r in goods {\n  x := r.qtyy\n}"), "r.qtyy"},
		{"birinçi qator", block("script_inline", `x := goods[0].qtyy`), "qtyy"},
		{"funksiya içida", block("script_inline", "f := func() { return header.notee }\nf()"), "header.notee"},
		{"object", block("before_write", `if object.notee == "" { reject("x") }`), "object.notee"},
		{"object.header", block("before_write", `x := object.header`), "object.header"},
		{"öçirişdan oldin", block("before_delete", `if object.notee == "" { reject("x") }`), "object.notee"},
		{"öçirişdan oldin qator", block("before_delete", "for r in goods {\n  x := r.qtyy\n}"), "r.qtyy"},
		{"bekor qilişdan oldin", block("before_unpost", `x := object.notee`), "object.notee"},
		{"raqamlanmagan hujjatda number", block("before_unpost", `x := object.number`), "object.number"},
		{"forma oçilganda", block("on_open", `x := header.notee`), "header.notee"},
		{"forma oçilganda qator", block("on_open", "for r in section_rows(\"goods\") { x := r.qtyy }"), "r.qtyy"},
		{"savol", block("post_question", `x := object.notee`), "object.notee"},
		{"on_change sarlavha", onChange("item", "x := header.notee"), "header.notee"},
		{"on_change qator", onChange("goods.item", "x := row.qtyy"), "row.qtyy"},
		{"section_rows", onChange("item", "for r in section_rows(\"goods\") { x := r.qtyy }"), "r.qtyy"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ps := fieldsCheck(t, c.tail)
			if len(ps) != 1 || ps[0].Severity != "warning" || !strings.Contains(ps[0].Message, c.want) || ps[0].Line == 0 {
				t.Fatalf("bitta %q ogohlantirişi kutilgan: %+v", c.want, ps)
			}
		})
	}
}

func TestCheck_FieldPosition(t *testing.T) {
	ps := fieldsCheck(t, "script_inline: |\n  a := 1\n  x := header.notee\n")
	one(t, ps, "documents/sale.yaml", 12, 15, "warning", "balki note")
}

// Tizim ustunlari har joyda berilmaydi: bor joyida jim, yöq joyida örniga nima işlatiliş aytiladi.
func TestCheck_FieldSystem(t *testing.T) {
	if ps := fieldsCheck(t, block("script_inline", `x := [header.date, header.posted, header.version, header.created_at]`)); len(ps) != 0 {
		t.Fatalf("bular ötkaziş skriptida bor: %+v", ps)
	}
	for _, tail := range []string{
		block("before_delete", `x := [object.date, object.posted, object.note]`) + block("before_unpost", `x := [object.date, object.posted, goods[0].qty]`),
		"numbering: {prefix: \"S-\", length: 6}\nstates: [draft, done]\n" + block("before_unpost", `x := [object.number, object.state]`),
		block("on_open", `if is_new { set_header({note: user}) } else { x := [id, header.date] }`),
	} {
		if ps := fieldsCheck(t, tail); len(ps) != 0 {
			t.Errorf("bular hodisa skriptida bor: %s\n%+v", tail, ps)
		}
	}
	for _, c := range []struct{ tail, want string }{
		{block("before_unpost", `x := object.id`), "`id`"},
		{block("before_delete", `x := object.version`), "berilmaydi"},
		{block("script_inline", `x := header.id`), "document_id"},
		{block("before_write", `x := object.date`), "berilmaydi"},
		{block("before_write", `x := object.id`), "`id`"},
		{block("script_inline", `for r in goods { x := r.line_no }`), "berilmaydi"},
	} {
		if ps := fieldsCheck(t, c.tail); len(ps) != 1 || !strings.Contains(ps[0].Message, c.want) {
			t.Errorf("%q kutilgan: %+v", c.want, ps)
		}
	}
}

// Şakli aniq bölmagan qiymat haqida gapirilmaydi: yolğon ogohlantiriş tekşiruvni keraksiz qiladi.
func TestCheck_FieldNoFalseAlarm(t *testing.T) {
	for _, src := range []string{
		"header.extra = 1\nx := header.extra",
		"for r in goods { r.total = 1 }\nfor r in goods { x := r.total }",
		"f := func(header) { return header.boshqa }\nf({boshqa: 1})",
		"for header in [{boshqa: 1}] { x := header.boshqa }",
		"h := header\nh = {boshqa: 1}\nx := h.boshqa",
		"k := \"boshqa\"\nheader[k] = 1\nx := header.boshqa",
		"m := import(\"enrich\")\nm.run(goods)\nfor r in goods { x := r.from_module }",
		"if true {\n  r := {boshqa: 1}\n  x := r.boshqa\n}",
		"x := header.note.boshqa",
		"rows := query.run(\"SELECT i.title AS t FROM Catalog.Items AS i\")\nfor r in rows { x := r.t }",
	} {
		ps := fieldsCheck(t, block("script_inline", src), "modules/enrich.tengo", "export {run: func(rows) { for r in rows { r.from_module = 1 } }}\n")
		if len(ps) != 0 {
			t.Errorf("%s\n%+v", src, ps)
		}
	}
}

// Bitta fayl ikki hujjatda işlatilsa: maydon hammasida yöq bölsagina ogohlantiriladi.
func TestCheck_FieldSharedFile(t *testing.T) {
	other := "kind: document\nname: Move\nheader:\n  - {name: reason, type: string, length: 50}\nscript: shared.tengo\n"
	ps := fieldsCheck(t, "script: shared.tengo\n", "documents/move.yaml", other,
		"shared.tengo", "a := header.note\nb := header.reason\nc := header.hechqaysi\n")
	one(t, ps, "shared.tengo", 3, 0, "warning", "header.hechqaysi")
}

func TestCheck_FieldOtherKinds(t *testing.T) {
	ps := fieldsCheck(t, "", "processors/p.yaml", "kind: processor\nname: P\nparams:\n  - {name: item, type: ref, ref: Catalog.Items}\nscript_inline: |\n  x := params.item\n  y := params.itm\n")
	one(t, ps, "processors/p.yaml", 7, 0, "warning", "params.itm")

	ps = fieldsCheck(t, "", "documents/back.yaml", "kind: document\nname: Back\nheader:\n  - {name: note, type: string, length: 50}\nbased_on:\n  - source: Sale\n    script_inline: |\n      a := [source.id, source.note, source.date]\n      for r in goods { b := r.qtyy }\n      c := source.notee\n")
	if len(ps) != 2 || !strings.Contains(ps[0].Message, "r.qtyy") || !strings.Contains(ps[1].Message, "source.notee") {
		t.Fatalf("manba hujjat maydonlari: %+v", ps)
	}
	for _, key := range []string{"before_write", "before_delete"} {
		cat := strings.TrimRight(itemsYAML, "\n") + "\n" + key + ": |\n  x := object.titlee\n"
		ps = Check(fsOf(map[string]string{"catalogs/items.yaml": cat}))
		if len(ps) != 1 || !strings.Contains(ps[0].Message, "object.titlee") {
			t.Fatalf("maʼlumotnoma %s: %+v", key, ps)
		}
	}
}

// Sörov matnidagi xato ham oldindan körinadi, qatori - matn içidagi joy.
func TestCheck_QueryText(t *testing.T) {
	src := "rows := query.run(`SELECT i.title AS t\n  FROM Catalog.Items AS i\n  WHERE i.titlee = &T`, {T: 1})"
	one(t, fieldsCheck(t, block("script_inline", src)), "documents/sale.yaml", 13, 0, "warning", "titlee")

	for _, c := range []struct{ src, want string }{
		{`x := query.run("SELECT i.titlee FROM Catalog.Items AS i")`, "titlee"},
		{`x := query.run("SELECT i.titlee " + "FROM Catalog.Items AS i")`, "titlee"},
		{"q := \"SELECT i.titlee FROM Catalog.Items AS i\"\nx := query.run(q)", "titlee"},
		{`x := query.privileged.run("SELECT i.titlee FROM Catalog.Items AS i")`, "titlee"},
		{`x := query.run("SELECT FROM")`, "query.run"},
		{`x := query.run("SELECT r.item.titlee FROM &Rows(item Catalog.Items) AS r", {Rows: []})`, "titlee"},
		{`x := query.run("SELECT r.item FROM &Rows AS r", {Rows: []})`, "&Rows(item"},
		{`x := query.get("Catalog.Itemz", header.item)`, "Itemz"},
		{`x := query.rows("Document.Sale.gods", document_id)`, "gods"},
		{`x := query.find("Catalog.Items", {titlee: "A"})`, "titlee"},
	} {
		ps := fieldsCheck(t, block("script_inline", c.src))
		if len(ps) != 1 || ps[0].Severity != "warning" || !strings.Contains(ps[0].Message, c.want) {
			t.Errorf("%s\n%q kutilgan: %+v", c.src, c.want, ps)
		}
	}
	for _, src := range []string{
		`x := query.run("SELECT i.title FROM Catalog.Items AS i WHERE i." + header.note + " = 1")`,
		"q := \"SELECT i.titlee\"\nq += \" FROM Catalog.Items AS i\"\nx := query.run(q)",
		`x := query.find("Catalog.Items", {title: "A"}, 5)`,
		`x := query.get(header.note, header.item)`,
	} {
		if ps := fieldsCheck(t, block("script_inline", src)); len(ps) != 0 {
			t.Errorf("%s\n%+v", src, ps)
		}
	}
	ps := fieldsCheck(t, "", "modules/m.tengo", "export {f: func(query) { return query.run(\"SELECT i.titlee FROM Catalog.Items AS i\") }}\n")
	one(t, ps, "modules/m.tengo", 1, 0, "warning", "titlee")
}

// Konfigurator xossalar oynasi (faylsiz skript) ham şu ogohlantirişlarni beradi.
func TestCheckText_Fields(t *testing.T) {
	fsys := fsOf(map[string]string{"catalogs/items.yaml": itemsYAML, "documents/sale.yaml": fieldsSale})
	ps := CheckText(fsys, "x := header.notee\n", Where{Kind: "document", Name: "Sale", Key: "script_inline"})
	if len(ps) != 1 || ps[0].Line != 1 || !strings.Contains(ps[0].Message, "header.notee") {
		t.Fatalf("%+v", ps)
	}
	if ps := CheckText(fsys, "x := header.notee\n", Where{}); len(ps) != 0 {
		t.Fatalf("joyi nomaʼlum: %+v", ps)
	}
}

// Içki `q := q + "..."` taşqi q ni öqiydi: matn eʼlon paytidagi nomlar bilan yiğiladi. Aks holda tekşiruv özini çeksiz
// çaqirib, serverni ham yiqitardi (stack overflow'ni recover uşlamaydi).
func TestCheck_QueryTextScope(t *testing.T) {
	for _, src := range []string{
		"q := \"SELECT i.title FROM Catalog.Items AS i\"\nif true {\n  q := q + \"\"\n  x := query.run(q)\n}",
		"p := \"SELECT \"\nq := p + \"i.title FROM Catalog.Items AS i\"\nif true {\n  p := \"garbage \"\n  x := [p, query.run(q)]\n}",
	} {
		if ps := fieldsCheck(t, block("script_inline", src)); len(ps) != 0 {
			t.Errorf("%s\n%+v", src, ps)
		}
	}
	src := "s0 := \"\"\n"
	for i := 1; i <= 40; i++ {
		src += fmt.Sprintf("s%d := s%d + s%d\n", i, i-1, i-1)
	}
	at := time.Now()
	if ps := fieldsCheck(t, block("script_inline", src)); len(ps) != 0 || time.Since(at) > 5*time.Second {
		t.Errorf("har qatorda ikki karra ösadigan satr: %v %+v", time.Since(at), ps)
	}
}

// Qöşma literalda xato qaysi bölakda bölsa, öşa qator aytiladi; ustun - baytda (kirill harfi 2 bayt).
func TestCheck_QueryTextFragment(t *testing.T) {
	src := "x := query.run(\"SELECT i.title FROM Catalog.Items AS i \" +\n  \"WHERE i.titlee = &T\", {T: 1})"
	one(t, fieldsCheck(t, block("script_inline", src)), "documents/sale.yaml", 12, 12, "warning", "titlee")
	src = "x := query.run(`SELECT i.title AS t\n  FROM Catalog.Items AS i\n  WHERE i.title = 'ғ' AND i.titlee = &T`, {T: 1})"
	one(t, fieldsCheck(t, block("script_inline", src)), "documents/sale.yaml", 13, 30, "warning", "titlee")
}

// Kalitlari nomaʼlum bölib qolgan obyekt jim, boşqalari tekşirilaveradi.
func TestCheck_FieldUncertainty(t *testing.T) {
	enrich := "export {fill: func(rows, k) { for r in rows { r[k] = 1 } }, sum: func(rows) { return len(rows) }}\n"
	for _, src := range []string{
		"goods[0] = {bonus: 1}\nx := goods[0].bonus",
		"m := import(\"enrich\")\nm.fill(goods, \"extra\")\nfor r in goods { x := r.extra }",
		"put := func(m, k) { m[k] = 1 }\nput(header, \"extra\")\nx := header.extra",
		"h := {other: 1}\nfor i := 0; i < 1; h := header {\n  x := h.other\n  break\n}",
		"m := import(\"enrich\")\nx := m.query.run(\"hello\")",
	} {
		if ps := fieldsCheck(t, block("script_inline", src), "modules/enrich.tengo", enrich); len(ps) != 0 {
			t.Errorf("yolğon ogohlantiriş: %s\n%+v", src, ps)
		}
	}
	for _, c := range []struct{ src, want string }{
		{"k := \"a\"\nh := copy(header)\nh[k] = 1\nfor r in goods { x := r.qtyy }", "r.qtyy"},
		{"m := import(\"enrich\")\nm.fill([{}], \"k\")\nx := [m.sum(1), header.notee]", "header.notee"},
		{"totals := {}\nfor r in goods { totals[string(r.item)] = r.qtyy }", "r.qtyy"},
	} {
		if ps := fieldsCheck(t, block("script_inline", c.src), "modules/enrich.tengo", enrich); len(ps) != 1 || !strings.Contains(ps[0].Message, c.want) {
			t.Errorf("%s\n%q kutilgan: %+v", c.src, c.want, ps)
		}
	}
	ps := fieldsCheck(t, block("on_open", `for r in section_rows("gods") { x := r.qty }`))
	if len(ps) != 1 || !strings.Contains(ps[0].Message, "balki goods") {
		t.Errorf("yöq jadval qismi: %+v", ps)
	}
}

// query.run natijasidagi ustun nomlari tekşiriladi: notoğri nom ogohlantiriş beradi.
func TestCheck_QueryRunColumns(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"notoğri ustun", `rows := query.run("SELECT i.title AS t FROM Catalog.Items AS i")` + "\n" + `for r in rows { x := r.tt }`, "r.tt"},
		{"birinçi qator", `rows := query.run("SELECT i.title AS t FROM Catalog.Items AS i")` + "\n" + `x := rows[0].tt`, "tt"},
		{"privileged", `rows := query.privileged.run("SELECT i.title AS t FROM Catalog.Items AS i")` + "\n" + `for r in rows { x := r.tt }`, "r.tt"},
		{"qöşma matn", `q := "SELECT i.title AS t FROM Catalog.Items AS i"` + "\n" + `for r in query.run(q) { x := r.tt }`, "r.tt"},
		{"ikki ustun", `rows := query.run("SELECT i.title AS t, i.id AS id FROM Catalog.Items AS i")` + "\n" + `for r in rows { x := r.idd }`, "r.idd"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ps := fieldsCheck(t, block("script_inline", c.src))
			if len(ps) != 1 || ps[0].Severity != "warning" || !strings.Contains(ps[0].Message, c.want) {
				t.Fatalf("%q kutilgan: %+v", c.want, ps)
			}
		})
	}
	for _, c := range []struct{ name, src string }{
		{"toğri ustun", `rows := query.run("SELECT i.title AS t FROM Catalog.Items AS i")` + "\n" + `for r in rows { x := r.t }`},
		{"dinamik sörov", `rows := query.run(header.note)` + "\n" + `for r in rows { x := r.boshqa }`},
		{"öz funksiyasi", "q := func() { return query }\nrows := q().run(\"SELECT 1 AS a\")\nfor r in rows { x := r.b }"},
		{"copy natijasi", `rows := copy(query.run("SELECT i.title AS t FROM Catalog.Items AS i"))` + "\n" + `for r in rows { x := r.t }`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if ps := fieldsCheck(t, block("script_inline", c.src)); len(ps) != 0 {
				t.Errorf("yolğon ogohlantiriş: %+v", ps)
			}
		})
	}
}

func TestCheck_HTTPServiceRequest(t *testing.T) {
	hs := `kind: http_service
name: API
handlers:
  - method: GET
    path: test
    script_inline: |
      x := request.metod
`
	ps := fieldsCheck(t, "", "http_services/api.yaml", hs)
	one(t, ps, "http_services/api.yaml", 7, 0, "warning", "request.metod")

	hsOK := `kind: http_service
name: API
handlers:
  - method: GET
    path: test
    script_inline: |
      x := [request.method, request.path, request.params, request.query, request.body, request.user]
`
	if ps := fieldsCheck(t, "", "http_services/api.yaml", hsOK); len(ps) != 0 {
		t.Fatalf("yolğon ogohlantiriş: %+v", ps)
	}
}

func TestCheck_PostExternalResponse(t *testing.T) {
	extDoc := `kind: document
name: Fiscal
header:
  - {name: total, type: decimal, precision: 15, scale: 2}
  - {name: fiscal_sign, type: string, length: 50, optional: true}
post_external:
  result_fields: [fiscal_sign]
  prepare: |
    request({url: "http://test", method: "POST", body: object.total})
  finish: |
    x := response.statuz
`
	ps := fieldsCheck(t, "", "documents/fiscal.yaml", extDoc)
	if len(ps) != 1 || ps[0].Severity != "warning" || !strings.Contains(ps[0].Message, "response.statuz") {
		t.Fatalf("response.statuz kutilgan: %+v", ps)
	}

	extDocOK := `kind: document
name: Fiscal
header:
  - {name: total, type: decimal, precision: 15, scale: 2}
  - {name: fiscal_sign, type: string, length: 50, optional: true}
post_external:
  result_fields: [fiscal_sign]
  prepare: |
    request({url: "http://test", method: "POST", body: object.total})
  finish: |
    x := [response.status, response.body, response.json]
`
	if ps := fieldsCheck(t, "", "documents/fiscal.yaml", extDocOK); len(ps) != 0 {
		t.Fatalf("yolğon ogohlantiriş: %+v", ps)
	}
}

func TestCheck_MappingEntry(t *testing.T) {
	mapping := `kind: chart_of_accounts_mapping
name: NatToIFRS
source_chart: National
target_chart: IFRS
entries:
  - source: [cash]
    target: cash_ifrs
    script_inline: |
      x := entry.debet
`
	charts := `kind: chart_of_accounts
name: National
accounts:
  - {name: cash, code: "50", title: Kassa}
`
	chartsT := `kind: chart_of_accounts
name: IFRS
accounts:
  - {name: cash_ifrs, code: "50", title: Cash}
`
	ps := fieldsCheck(t, "", "chart_of_accounts_mappings/nat.yaml", mapping, "charts/national.yaml", charts, "charts/ifrs.yaml", chartsT)
	one(t, ps, "chart_of_accounts_mappings/nat.yaml", 9, 0, "warning", "entry.debet")

	mappingOK := `kind: chart_of_accounts_mapping
name: NatToIFRS
source_chart: National
target_chart: IFRS
entries:
  - source: [cash]
    target: cash_ifrs
    script_inline: |
      x := [entry.period, entry.debit, entry.credit, entry.subconto_dt, entry.subconto_ct]
`
	if ps := fieldsCheck(t, "", "chart_of_accounts_mappings/nat.yaml", mappingOK, "charts/national.yaml", charts, "charts/ifrs.yaml", chartsT); len(ps) != 0 {
		t.Fatalf("yolğon ogohlantiriş: %+v", ps)
	}

	// Resurslar - manba rejadagi registrlarniki; nişon rejadagi registrniki skriptga berilmaydi.
	ledger := func(name, chart, res string) string {
		return fmt.Sprintf("kind: accounting_register\nname: %s\nchart: %s\nresources:\n  - {name: %s, type: decimal, precision: 18, scale: 2}\n", name, chart, res)
	}
	with := func(script string) []Problem {
		return fieldsCheck(t, "", "chart_of_accounts_mappings/nat.yaml", strings.Replace(mapping, "x := entry.debet", script, 1), "charts/national.yaml", charts,
			"charts/ifrs.yaml", chartsT, "accounting_registers/a.yaml", ledger("Journal", "National", "amount"),
			"accounting_registers/b.yaml", ledger("Second", "National", "amount_currency"), "accounting_registers/c.yaml", ledger("Other", "IFRS", "fair_value"))
	}
	if ps := with("emit({amount: entry.amount, amount_currency: entry.amount_currency})"); len(ps) != 0 {
		t.Fatalf("resurs uçun yolğon ogohlantiriş: %+v", ps)
	}
	one(t, with("x := entry.amaunt"), "chart_of_accounts_mappings/nat.yaml", 9, 0, "warning", "balki amount")
	one(t, with("x := entry.fair_value"), "chart_of_accounts_mappings/nat.yaml", 9, 0, "warning", "entry.fair_value")
}
