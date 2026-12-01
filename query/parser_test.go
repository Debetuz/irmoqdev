package query

import (
	"errors"
	"strings"
	"testing"
)

// Parser'ning asosiy xossasi: Parse(Format(Parse(s))) daraxti Parse(s) bilan bir xil matnga ega (round-trip).
var validQueries = []string{
	`SELECT i.title, i.unit.title AS unit_title FROM Catalog.Items AS i WHERE i.price >= 10.50 AND i.title LIKE 'A%' ORDER BY i.title DESC LIMIT 10 OFFSET 5`,
	`SELECT s.item, SUM(s.quantity) AS qty FROM Register.Stock.Balance(&AsOf, warehouse = &W) AS s GROUP BY s.item HAVING SUM(s.quantity) > 0`,
	`SELECT a FROM Catalog.A UNION ALL SELECT b FROM Catalog.B UNION SELECT c FROM Catalog.C ORDER BY 1`,
	`SELECT x.id FROM (SELECT id FROM Catalog.A) AS x WHERE x.id IN (SELECT ref FROM Document.D.rows) AND EXISTS (SELECT 1 FROM Catalog.B AS b WHERE b.id = x.id)`,
	`SELECT s.item, s.warehouse, SUM(s.quantity) AS qty FROM Register.Stock AS s GROUP BY s.item, s.warehouse TOTALS SUM(qty) AS total BY OVERALL, item, warehouse`,
	`SELECT CASE WHEN a > 0 THEN 'p' WHEN a < 0 THEN 'n' ELSE 'z' END AS sign, COALESCE(b.x, 0) FROM Catalog.A AS a LEFT OUTER JOIN Catalog.B AS b ON b.id = a.ref WHERE a.d BETWEEN &From AND &To AND a.n IS NOT NULL AND a.k NOT IN (1, 2, 3)`,
	`SELECT o.id FROM Catalog."Order" AS o`,
	"SELECT a -- izoh\nFROM /* blok\nizoh */ Catalog.A",
	`SELECT 'it''s' AS s FROM Catalog.A`,
	`SELECT COUNT(*), COUNT(DISTINCT x), MAX(y) FROM Catalog.A`,
	`SELECT -a + b * (c - d) % 3, - -e, a - -b FROM Catalog.A`,
	`SELECT a FROM Catalog.A WHERE NOT a = 1 AND NOT (b OR c) OR d`,
	`SELECT DISTINCT a.*, b.x.* FROM Catalog.A a INNER JOIN Catalog.B b ON a.id = b.id RIGHT JOIN Catalog.C c ON c.id = b.id FULL OUTER JOIN Catalog.D d ON d.id = c.id`,
	`SELECT * FROM Register.Stock.Turnover(&From, &To, month, item = &X)`,
	`SELECT (SELECT MAX(p.price) FROM InfoRegister.Prices AS p WHERE p.item = i.id) AS price FROM Catalog.Items AS i`,
	`SELECT CASE i.state WHEN 'a' THEN 1 ELSE 0 END FROM Catalog.Items AS i`,
	`(SELECT a FROM Catalog.A) UNION ALL (SELECT b FROM Catalog.B);`,
	`select a from catalog.a as x where x.a is null`,
	`SELECT a FROM Register.Stock.Balance()`,
	`SELECT 0.001, 100, 12.50 FROM Catalog.A`,
}

func TestParse_RoundTrip(t *testing.T) {
	for _, src := range validQueries {
		q1, err := Parse(src)
		if err != nil {
			t.Errorf("Parse(%q): %v", src, err)
			continue
		}
		f1 := Format(q1)
		q2, err := Parse(f1)
		if err != nil {
			t.Errorf("Format natijasi qayta o'qilmadi:\n src: %s\n fmt: %s\n xato: %v", src, f1, err)
			continue
		}
		if f2 := Format(q2); f1 != f2 {
			t.Errorf("round-trip barqaror emas:\n 1: %s\n 2: %s", f1, f2)
		}
	}
}

func TestParse_CanonicalForm(t *testing.T) {
	cases := []struct{ src, want string }{
		{`select a from catalog.a as x where x.a is null`,
			`SELECT a FROM catalog.a AS x WHERE x.a IS NULL`},
		{`SELECT a FROM Catalog.A a WHERE a.n != 1`,
			`SELECT a FROM Catalog.A AS a WHERE a.n <> 1`},
		{`SELECT a-b-c, a-(b-c), a+b*c, (a+b)*c FROM Catalog.T`,
			`SELECT a - b - c, a - (b - c), a + b * c, (a + b) * c FROM Catalog.T`},
		{`SELECT a FROM Catalog.T WHERE a = 1 OR b = 2 AND c = 3`,
			`SELECT a FROM Catalog.T WHERE a = 1 OR b = 2 AND c = 3`},
		{`SELECT a FROM Catalog.T WHERE (a = 1 OR b = 2) AND c = 3`,
			`SELECT a FROM Catalog.T WHERE (a = 1 OR b = 2) AND c = 3`},
		{`SELECT - -a FROM Catalog.T`, `SELECT -(-a) FROM Catalog.T`},
		{`SELECT o.id FROM Catalog."Order" AS o`, `SELECT o.id FROM Catalog."Order" AS o`},
		{`SELECT "my col" FROM Catalog.T`, `SELECT "my col" FROM Catalog.T`},
		{`SELECT a FROM Catalog.T LEFT JOIN Catalog.U ON 1 = 1`, `SELECT a FROM Catalog.T LEFT JOIN Catalog.U ON 1 = 1`},
		{`SELECT a FROM Catalog.T JOIN Catalog.U ON 1 = 1`, `SELECT a FROM Catalog.T INNER JOIN Catalog.U ON 1 = 1`},
	}
	for _, c := range cases {
		q, err := Parse(c.src)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.src, err)
			continue
		}
		if got := Format(q); got != c.want {
			t.Errorf("Format(%q):\n got:  %s\n want: %s", c.src, got, c.want)
		}
	}
}

func TestParse_Structure(t *testing.T) {
	q, err := Parse(`SELECT s.item, SUM(s.qty) AS q FROM Register.Stock.Balance(&AsOf, w = &W) AS s WHERE s.qty <> 0 GROUP BY s.item ORDER BY q DESC LIMIT 5`)
	if err != nil {
		t.Fatal(err)
	}
	sel := q.Selects[0]
	ts, ok := sel.From.(*TableSource)
	if !ok || strings.Join(ts.Path, ".") != "Register.Stock.Balance" || !ts.HasArgs || len(ts.Args) != 2 || ts.Alias != "s" {
		t.Fatalf("manba: %+v", sel.From)
	}
	if p, ok := ts.Args[0].(*Param); !ok || p.Name != "AsOf" {
		t.Errorf("1-argument: %#v", ts.Args[0])
	}
	if b, ok := ts.Args[1].(*Binary); !ok || b.Op != "=" {
		t.Errorf("2-argument shart bo'lishi kerak: %#v", ts.Args[1])
	}
	if len(sel.Items) != 2 || sel.Items[1].Alias != "q" {
		t.Errorf("elementlar: %+v", sel.Items)
	}
	if c, ok := sel.Items[1].Expr.(*Call); !ok || c.Name != "SUM" || len(c.Args) != 1 {
		t.Errorf("agregat: %#v", sel.Items[1].Expr)
	}
	if q.Limit == nil || *q.Limit != 5 || !q.OrderBy[0].Desc {
		t.Errorf("ORDER/LIMIT: %+v %v", q.OrderBy, q.Limit)
	}
	if sel.Position() != (Pos{1, 1}) {
		t.Errorf("SELECT joyi: %v", sel.Position())
	}
}

func TestParse_LiteralsStayExact(t *testing.T) {
	q, err := Parse(`SELECT 12.50, 0.10, 100 FROM Catalog.A`)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		kind LitKind
		text string
	}{{LitDecimal, "12.50"}, {LitDecimal, "0.10"}, {LitInt, "100"}}
	for i, w := range want {
		l, ok := q.Selects[0].Items[i].Expr.(*Literal)
		if !ok || l.Kind != w.kind || l.Text != w.text {
			t.Errorf("literal %d: %#v, %v %q kutilgan", i, q.Selects[0].Items[i].Expr, w.kind, w.text)
		}
	}
}

func TestParse_Errors(t *testing.T) {
	cases := []struct {
		src  string
		line int
		col  int // 0 — tekshirilmaydi
		msg  string
	}{
		{``, 1, 1, "SELECT kutilgan"},
		{`SELECT FROM Catalog.A`, 1, 8, "ifoda kutilgan"},
		{`SELECT a Catalog.A`, 1, 17, "FROM kutilgan"},
		{`SELECT a FROM`, 1, 14, "jadval nomi kutilgan"},
		{`SELECT a FROM Catalog.A WHERE`, 1, 30, "ifoda kutilgan"},
		{`SELECT 'abc FROM x`, 1, 8, "satr yopilmagan"},
		{`SELECT 1x FROM y`, 1, 9, "raqam"},
		{`SELECT a FROM (SELECT b FROM c)`, 1, 32, "taxallus"},
		{`SELECT a FROM (SELECT b FROM c TOTALS BY b) AS t`, 1, 32, "TOTALS faqat eng tashqi"},
		{`SELECT a FROM Catalog.A LIMIT x`, 1, 31, "butun son"},
		{`SELECT a FROM Catalog.A x extra`, 1, 27, "kutilmagan"},
		{`SELECT a FROM Catalog.A WHERE a = 1 = 2`, 1, 37, "kutilmagan"},
		{`SELECT a /* yopilmagan`, 1, 10, "izoh yopilmagan"},
		{`SELECT & FROM x`, 1, 8, "parametr nomi"},
		{`SELECT a FROM Catalog.A LEFT Catalog.B ON 1 = 1`, 1, 30, "JOIN kutilgan"},
		{`SELECT a FROM Catalog.A JOIN Catalog.B`, 1, 39, "ON kutilgan"},
		{`SELECT CASE END FROM Catalog.A`, 1, 13, "kamida bitta WHEN"},
		{`SELECT a FROM Catalog.A WHERE a IS 5`, 1, 36, "NULL kutilgan"},
		{`SELECT a FROM Catalog.A WHERE a BETWEEN 1 OR 2`, 1, 43, "AND kutilgan"},
		{"SELECT a\nFROM Catalog.A\nWHERE a >", 3, 10, "ifoda kutilgan"},
		{`SELECT "" FROM x`, 1, 8, "bo'sh identifikator"},
		{`SELECT a # b FROM x`, 1, 10, "tushunarsiz belgi"},
		{`SELECT COUNT( FROM x`, 1, 15, "ifoda kutilgan"},
		{`SELECT a FROM Catalog.A TOTALS *`, 1, 32, "TOTALS'da"},
	}
	for _, c := range cases {
		_, err := Parse(c.src)
		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("Parse(%q): *SyntaxError kutilgan edi, xato: %v", c.src, err)
			continue
		}
		if se.Pos.Line != c.line || (c.col != 0 && se.Pos.Col != c.col) {
			t.Errorf("Parse(%q): joy %v, %d:%d kutilgan edi (%s)", c.src, se.Pos, c.line, c.col, se.Msg)
		}
		if !strings.Contains(se.Msg, c.msg) {
			t.Errorf("Parse(%q): xabar %q, %q bo'lishi kerak", c.src, se.Msg, c.msg)
		}
	}
}

func TestReservedWordsNeedQuoting(t *testing.T) {
	if _, err := Parse(`SELECT a FROM Catalog.Order`); err == nil {
		t.Error("zaxiralangan ORDER qo'shtirnoqsiz identifikator bo'la olmaydi")
	}
	q, err := Parse(`SELECT a FROM Catalog."Order"`)
	if err != nil {
		t.Fatal(err)
	}
	if got := q.Selects[0].From.(*TableSource).Path[1]; got != "Order" {
		t.Errorf("yo'l: %q", got)
	}
}

// Chidamlilik: har bir to'g'ri so'rovning HAR BIR prefiksi panic'siz qayta ishlanadi va faqat *SyntaxError qaytaradi.
func TestParse_PrefixesNeverPanic(t *testing.T) {
	for _, src := range validQueries {
		rs := []rune(src)
		for n := 0; n <= len(rs); n++ {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("panic (%v): %q", r, string(rs[:n]))
					}
				}()
				_, err := Parse(string(rs[:n]))
				var se *SyntaxError
				if err != nil && !errors.As(err, &se) {
					t.Errorf("%q: kutilmagan xato turi %T", string(rs[:n]), err)
				}
			}()
		}
	}
}
