package query

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

func demoReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadDir("../cmd/irmoqdemo/schema")
	if err != nil {
		t.Fatalf("demo sxema: %v", err)
	}
	return reg
}

func TestResolve_Dumps(t *testing.T) {
	reg := demoReg(t)
	cases := []struct{ name, src, want string }{
		{"oddiy tanlash (docs 1-misol)",
			`SELECT i.title, i.price FROM Catalog.Items AS i WHERE i.price >= &MinPrice ORDER BY i.title`,
			`SELECT i.title AS title, i.price AS price FROM catalog:Items AS i WHERE (i.price >= &MinPrice:decimal(18,2)) ORDER BY i.title`},
		{"JOIN + guruhlash + HAVING (docs 3-misol)",
			`SELECT c.title AS supplier, SUM(e.amount) AS total FROM Document.Expense AS e INNER JOIN Catalog.Counterparties AS c ON e.supplier = c.id WHERE e.posted GROUP BY c.title HAVING SUM(e.amount) > 0 ORDER BY total DESC`,
			`SELECT c.title AS supplier, SUM(e.amount) AS total FROM document:Expense AS e INNER JOIN catalog:Counterparties AS c ON (e.supplier = c.id) WHERE e.posted GROUP BY c.title HAVING (SUM(e.amount) > 0) ORDER BY #1(total) DESC`},
		{"havola bo'ylab o'tish — yashirin LEFT JOIN",
			`SELECT e.supplier.title AS supplier, SUM(e.amount) AS total FROM Document.Expense AS e WHERE e.posted GROUP BY e.supplier.title`,
			`SELECT _n1.title AS supplier, SUM(e.amount) AS total FROM document:Expense AS e LEFT JOIN catalog:Counterparties AS _n1 ON (e.supplier = _n1.id) WHERE e.posted GROUP BY _n1.title`},
		{"ikki pog'onali o'tish, bir xil yo'l bitta JOIN",
			`SELECT l.debit_account.parent_id.title AS g, l.debit_account.code AS c FROM Ledger.Journal AS l`,
			`SELECT _n2.title AS g, _n1.code AS c FROM ledger:Journal AS l LEFT JOIN chart:Main AS _n1 ON (l.debit_account = _n1.id) LEFT JOIN chart:Main AS _n2 ON (_n1.parent_id = _n2.id)`},
		{"katta-kichik harf va standart taxallus",
			`select I.TITLE from catalog.items as I`,
			`SELECT I.title AS title FROM catalog:Items AS I`},
		{"tabel qismi",
			`SELECT r.item, r.quantity FROM Document.Sale.rows AS r WHERE r.line_no = 1`,
			`SELECT r.item AS item, r.quantity AS quantity FROM document_section:Sale.rows AS r WHERE (r.line_no = 1)`},
		{"ichki so'rov va EXISTS",
			`SELECT x.id FROM (SELECT id FROM Catalog.Items) AS x WHERE EXISTS (SELECT 1 FROM Register.Stock AS s WHERE s.item = x.id)`,
			`SELECT x.id AS id FROM (SELECT Items.id AS id FROM catalog:Items AS Items) AS x WHERE EXISTS(SELECT 1 AS col1 FROM register:Stock AS s WHERE (s.item = x.id))`},
	}
	for _, c := range cases {
		pq, err := Prepare(c.src, reg)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := pq.Dump(); got != c.want {
			t.Errorf("%s:\n got:  %s\n want: %s", c.name, got, c.want)
		}
	}
}

func TestResolve_ColumnTypesAreExact(t *testing.T) {
	reg := demoReg(t)
	pq, err := Prepare(`SELECT i.price AS p, i.price * 2 AS x, i.price + i.price AS s, i.price / 3 AS d, SUM(i.price) AS t, COUNT(*) AS n,
		ROUND(i.price, 1) AS r, i.title + 'x' AS c, LENGTH(i.title) AS len FROM Catalog.Items AS i GROUP BY i.price, i.title`, reg)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"p": "decimal(18,2)", "x": "decimal(37,2)", "s": "decimal(19,2)", "d": "decimal(38,6)", "t": "decimal(28,2)",
		"n": "int", "r": "decimal(18,1)", "c": "string", "len": "int",
	}
	for _, c := range pq.Columns {
		if w, ok := want[c.Name]; !ok || c.Type.String() != w {
			t.Errorf("%s turi %s, %s kutilgan edi", c.Name, c.Type, w)
		}
	}
}

func TestResolve_ParamsGetTypesFromContext(t *testing.T) {
	reg := demoReg(t)
	pq, err := Prepare(`SELECT i.title FROM Catalog.Items AS i WHERE i.price BETWEEN &From AND &To AND i.title LIKE &Pat AND i.id IN (&A, &B) AND i.deleted = &Flag`, reg)
	if err != nil {
		t.Fatal(err)
	}
	dec := storage.ColType{Kind: storage.ValDecimal, Precision: 18, Scale: 2}
	want := []storage.PlanParam{
		{Name: "From", Type: dec},
		{Name: "To", Type: dec},
		{Name: "Pat", Type: storage.ColType{Kind: storage.ValString}},
		{Name: "A", Type: storage.ColType{Kind: storage.ValUUID}, Ref: "Catalog.Items"}, // i.id — elementga havola (2026-12-15)
		{Name: "B", Type: storage.ColType{Kind: storage.ValUUID}, Ref: "Catalog.Items"},
		{Name: "Flag", Type: storage.ColType{Kind: storage.ValBool}},
	}
	if len(pq.Params) != len(want) {
		t.Fatalf("parametrlar: %+v", pq.Params)
	}
	for i, w := range want {
		if !reflect.DeepEqual(pq.Params[i], w) {
			t.Errorf("parametr %d: %+v, %+v kutilgan edi", i, pq.Params[i], w)
		}
	}
	// Bir parametr ikki joyda — bitta yozuv, turlari mos.
	pq, err = Prepare(`SELECT i.title FROM Catalog.Items AS i WHERE i.price >= &X AND i.price <= &X`, reg)
	if err != nil || len(pq.Params) != 1 {
		t.Errorf("takroriy parametr: %v %+v", err, pq)
	}
}

func TestResolve_UnionTypes(t *testing.T) {
	reg := demoReg(t)
	pq, err := Prepare(`SELECT price FROM Catalog.Items UNION ALL SELECT 1 FROM Catalog.Units ORDER BY 1`, reg)
	if err != nil {
		t.Fatal(err)
	}
	if got := pq.Columns[0].Type.String(); got != "decimal(21,2)" || pq.Columns[0].Name != "price" {
		t.Errorf("UNION ustuni: %+v", pq.Columns[0])
	}
	if _, ok := pq.OrderBy[0].Expr.(*storage.PResultColumn); !ok {
		t.Errorf("ORDER BY 1 natija ustuniga bog'lanishi kerak: %#v", pq.OrderBy[0].Expr)
	}
}

func TestResolve_Errors(t *testing.T) {
	reg := demoReg(t)
	cases := []struct{ src, msg string }{
		{`SELECT a FROM Catalog.Nomalum`, "Catalog.Nomalum topilmadi (mavjud: Counterparties, Employees, Items, Units)"},
		{`SELECT a FROM Fantom.X`, "noma'lum manba turi"},
		{`SELECT i.nomalum FROM Catalog.Items AS i`, "i.nomalum topilmadi (Catalog.Items ustunlari: id, title"},
		{`SELECT title FROM Catalog.Items AS i JOIN Catalog.Units AS u ON i.unit = u.id`, `ustun "title" bir nechta manbada bor (i, u)`},
		{`SELECT i.title, COUNT(*) FROM Catalog.Items AS i`, "i.title ustuni GROUP BY'da ham, agregat funksiya ichida ham emas"},
		{`SELECT i.title FROM Catalog.Items AS i WHERE COUNT(*) > 1`, "agregat funksiya WHERE ichida"},
		{`SELECT SUM(SUM(i.price)) FROM Catalog.Items AS i`, "agregat funksiya ichida agregat"},
		{`SELECT FOO(i.title) FROM Catalog.Items AS i`, `noma'lum funksiya "FOO"`},
		{`SELECT i.title FROM Catalog.Items AS i WHERE i.price = 'x'`, "decimal(18,2) va string ni solishtirib bo'lmaydi"},
		{`SELECT i.title FROM Catalog.Items AS i WHERE i.created_at >= '2026-01-01'`, "timestamp va string"},
		{`SELECT i.title FROM Catalog.Items AS i WHERE i.deleted > 1`, "solishtirib bo'lmaydi"},
		{`SELECT i.title FROM Catalog.Items AS i WHERE i.price`, "WHERE sharti mantiqiy ifoda bo'lishi kerak"},
		{`SELECT &P FROM Catalog.Items AS i`, "&P parametri turi aniqlanmadi"},
		{`SELECT i.title FROM Catalog.Items AS i WHERE &A = &B`, "turi aniqlanmadi"},
		{`SELECT i.title FROM Catalog.Items AS i WHERE i.unit = i.id`, "ref(catalog.Units) va ref(catalog.Items)"},
		{`SELECT price FROM Catalog.Items UNION SELECT title, id FROM Catalog.Units`, "ustunlar soni mos emas"},
		{`SELECT price FROM Catalog.Items UNION SELECT title FROM Catalog.Units`, "turlari mos emas"},
		{`SELECT price FROM Catalog.Items UNION SELECT price FROM Catalog.Items ORDER BY price * 2`, "UNION'da ORDER BY"},
		{`SELECT i.title FROM Catalog.Items AS i JOIN Catalog.Units AS i ON 1 = 1`, `taxallus "i" takrorlandi`},
		{`SELECT _x.title FROM Catalog.Items AS _x`, "'_' bilan boshlanmasin"},
		{`SELECT s.item FROM Register.Stock.Balance AS s`, "qavs bilan"},
		{`SELECT i.title FROM Catalog.Items(1) AS i`, "argumentlar faqat virtual jadvalda"},
		{`SELECT i.title FROM Catalog.Items AS i TOTALS BY i.title`, "natija ustuni"},
		{`SELECT i.title FROM Catalog.Items AS i JOIN Catalog.Units AS u ON i.unit.title = u.title`, "JOIN … ON ichida qo'llanmaydi"},
		{`SELECT i.price.x FROM Catalog.Items AS i`, "havola emas"},
		{`SELECT e.supplier.nomalum FROM Document.Expense AS e`, `"nomalum" ustuni yo'q`},
		{`SELECT ROUND(i.price, &n) FROM Catalog.Items AS i`, "literal bo'lishi kerak"},
		{`SELECT i.title FROM Catalog.Items AS i WHERE i.id IN (SELECT title, id FROM Catalog.Units)`, "bitta ustun qaytarishi kerak"},
		{`SELECT * FROM Catalog.Items AS i JOIN Catalog.Units AS u ON i.unit = u.id`, "takrorlandi"},
		{`SELECT i.title AS a, i.price AS A FROM Catalog.Items AS i`, "takrorlandi"},
		{`SELECT i.title FROM Catalog.Items AS i ORDER BY 5`, "1..1 oralig'ida"},
		{`SELECT i.title + 1 FROM Catalog.Items AS i`, "amali faqat sonlar"},
		{`SELECT i.price % 2 FROM Catalog.Items AS i`, "faqat butun sonlar"},
		{`SELECT i.title FROM Catalog.Items AS i WHERE i.title LIKE 5`, "LIKE"},
		{`SELECT SUM(i.title) FROM Catalog.Items AS i`, "SUM 1-argumenti son bo'lishi kerak"},
		{`SELECT COUNT(*, i.title) FROM Catalog.Items AS i`, ""},
	}
	for _, c := range cases {
		_, err := Prepare(c.src, reg)
		if c.msg == "" {
			if err == nil {
				t.Errorf("%q: xato kutilgan edi", c.src)
			}
			continue
		}
		var re *ResolveError
		if !errors.As(err, &re) {
			t.Errorf("%q: *ResolveError kutilgan edi, xato: %v", c.src, err)
			continue
		}
		if !strings.Contains(re.Msg, c.msg) {
			t.Errorf("%q:\n xabar: %s\n kutilgan: ...%s...", c.src, re.Msg, c.msg)
		}
	}
}

func TestResolve_ErrorHasPosition(t *testing.T) {
	reg := demoReg(t)
	_, err := Prepare("SELECT i.title\nFROM Catalog.Items AS i\nWHERE i.nomalum = 1", reg)
	var re *ResolveError
	if !errors.As(err, &re) || re.Pos.Line != 3 {
		t.Fatalf("3-qatordagi xato kutilgan edi: %v", err)
	}
}

func TestResolve_GroupedOK(t *testing.T) {
	reg := demoReg(t)
	for _, src := range []string{
		`SELECT COUNT(*) FROM Catalog.Items`,
		`SELECT i.unit, COUNT(*) AS n, SUM(i.price) AS s FROM Catalog.Items AS i GROUP BY i.unit HAVING COUNT(*) > 1 ORDER BY n DESC`,
		`SELECT i.unit.title AS u, MAX(i.price) AS m FROM Catalog.Items AS i GROUP BY i.unit.title ORDER BY i.unit.title`,
		`SELECT CASE WHEN SUM(i.price) > 100 THEN 'a' ELSE 'b' END AS k FROM Catalog.Items AS i`,
		`SELECT COALESCE(SUM(i.price), 0) AS s FROM Catalog.Items AS i`,
		`SELECT i.title FROM Catalog.Items AS i WHERE i.price > (SELECT AVG(j.price) FROM Catalog.Items AS j)`,
		`SELECT i.title FROM Catalog.Items AS i WHERE EXISTS (SELECT 1 FROM Register.Stock AS s WHERE s.item = i.id AND s.quantity > 0)`,
		`SELECT DISTINCT i.unit FROM Catalog.Items AS i`,
		`SELECT YEAR(e.created_at) AS y, COUNT(DISTINCT e.supplier) AS n FROM Document.Expense AS e GROUP BY YEAR(e.created_at)`,
	} {
		if _, err := Prepare(src, reg); err != nil {
			t.Errorf("%s\n  xato: %v", src, err)
		}
	}
}

func TestDocsExamplesResolve(t *testing.T) {
	reg := demoReg(t)
	resolved := 0
	for _, src := range readDocsBlocks(t) {
		_, err := Prepare(src, reg)
		if err != nil {
			var re *ResolveError
			// Hujjatdagi 2-misol virtual jadval (4-bosqich) va TOTALS (5-bosqich) — hozircha kutilgan cheklov.
			if errors.As(err, &re) && (strings.Contains(re.Msg, "virtual jadval") || strings.Contains(re.Msg, "TOTALS")) {
				continue
			}
			t.Errorf("hujjat misoli sxema bilan tekshiruvdan o'tmadi: %v\n%s", err, src)
			continue
		}
		resolved++
	}
	if resolved < 2 {
		t.Errorf("hujjatdagi kamida 2 ta misol resolver'dan o'tishi kerak, o'tdi %d", resolved)
	}
}
