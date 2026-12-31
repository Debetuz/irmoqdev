package query

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// O91: matn konstruktor holatiga qanday bölinadi. Töliq aylaniş (matn -> holat -> matn) - internal/uitest/queryopen_test.go.
func TestBuilder(t *testing.T) {
	b, err := Open(`-- oylik
SELECT DISTINCT i.title, sum(r.qty * r.price) AS "Order", COUNT(*) AS n, 'x''y' AS k, YEAR(d.date) AS y
FROM Register.Stock.Turnover(&From, NULL, Month, item = &Item) s /* omb */
JOIN (SELECT a.id AS id, a.code FROM Catalog.Items a) AS i ON s.item = i.id
WHERE NOT i.deleted AND i.code NOT LIKE '--%' AND (s.a = 1 OR s.b IN (1, 2)) AND i.kind IN (&A, &B) AND (i.x > 1 AND i.y < 2)
GROUP BY i.title, YEAR(d.date) HAVING SUM(r.qty) > 0 ORDER BY 2 DESC LIMIT 0 OFFSET 9007199254740993 TOTALS SUM("Order") BY OVERALL`)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(b)
	want := `{"distinct":true,"fields":[` +
		`{"expr":"i.title","agg":"","alias":"","raw":false,"has_agg":false,"nogroup":false},` +
		`{"expr":"r.qty * r.price","agg":"SUM","alias":"\"Order\"","raw":true,"has_agg":false,"nogroup":false},` +
		`{"expr":"COUNT(*)","agg":"","alias":"n","raw":true,"has_agg":true,"nogroup":true},` +
		`{"expr":"'x''y'","agg":"","alias":"k","raw":true,"has_agg":false,"nogroup":true},` +
		`{"expr":"YEAR(d.date)","agg":"","alias":"y","raw":true,"has_agg":false,"nogroup":false}],` +
		`"tables":[{"path":"Register.Stock","virtual":"Turnover","args":["\u0026From","NULL"],"period":"Month","rest":"item = \u0026Item","alias":"s","join":"","on":""},` +
		`{"path":"","virtual":"","period":"","rest":"","alias":"i","join":"INNER","on":"s.item = i.id","sub":"SELECT a.id AS id, a.code FROM Catalog.Items AS a","columns":["id","code"]}],` +
		`"where":[{"expr":"","op":"","value":"","raw":"NOT i.deleted"},{"expr":"i.code","op":"NOT LIKE","value":"'--%'","raw":""},` +
		`{"expr":"","op":"","value":"","raw":"s.a = 1 OR s.b IN (1, 2)"},{"expr":"i.kind","op":"IN","value":"(\u0026A, \u0026B)","raw":""},` +
		`{"expr":"","op":"","value":"","raw":"i.x \u003e 1 AND i.y \u003c 2"}],` +
		`"group":["i.title","YEAR(d.date)"],"having":"SUM(r.qty) \u003e 0","order":[{"alias":"2","desc":true}],"limit":"0","offset":"9007199254740993",` +
		`"totals":"SUM(\"Order\") BY OVERALL","comments":["-- oylik","/* omb */"]}`
	if string(got) != want {
		t.Errorf("holat:\n%s\nkutilgan:\n%s", got, want)
	}
	for src, want := range map[string]error{
		"SELECT a FROM T UNION ALL SELECT b FROM U": ErrBuilderUnion,
		"SELECT 'a\nb' AS x FROM T":                 ErrBuilderNewline,
	} {
		if _, err := Open(src); !errors.Is(err, want) {
			t.Errorf("%q: %v", src, err)
		}
	}
	if _, err := Open("SELECT a FROM"); err == nil {
		t.Error("buzuq sörov oçildi")
	}
}

// Same har qanday farqni sezadi: asl sörovdan bitta narsa olinsa ham - boşqa sörov.
func TestSame(t *testing.T) {
	const base = "SELECT DISTINCT SUM(a.x) AS s, a.k FROM Catalog.A AS a LEFT JOIN Register.R.Balance(&D) AS r ON r.a = a.id WHERE a.b = 1 AND NOT a.c GROUP BY a.k HAVING SUM(a.x) > 1 ORDER BY s DESC LIMIT 5 OFFSET 2 TOTALS SUM(s) BY OVERALL, k HIERARCHY"
	parse := func(s string) *Query {
		t.Helper()
		q, err := Parse(s)
		if err != nil {
			t.Fatalf("%s: %v", s, err)
		}
		return q
	}
	if !Same(parse(base), parse(strings.ReplaceAll(strings.ReplaceAll(base, " ", "\n "), "SUM", "sum"))) {
		t.Error("böşliq va funksiya nomi harfi farq deb olindi")
	}
	if Same(parse("SELECT RANK() OVER (ORDER BY a.k) AS n FROM Catalog.A AS a"), parse("SELECT RAN\u212a() OVER (ORDER BY a.k) AS n FROM Catalog.A AS a")) {
		t.Error("Kelvin belgisi K harfi deb olindi: Resolve bunday funksiyani tanimaydi")
	}
	for _, cut := range [][2]string{{"DISTINCT ", ""}, {" AS s", " AS z"}, {"LEFT", "RIGHT"}, {"&D", "&E"}, {"&D", "NULL"}, {"Balance(&D)", "Balance"}, {" AND NOT a.c", ""}, {"NOT ", ""},
		{"b = 1", "b = 1.0"}, {"b = 1", "b = '1'"}, {" HAVING SUM(a.x) > 1", ""}, {" DESC", ""}, {" OFFSET 2", ""}, {" LIMIT 5 OFFSET 2", ""}, {"OVERALL, ", ""}, {" HIERARCHY", ""},
		{" TOTALS SUM(s) BY OVERALL, k HIERARCHY", ""}, {", a.k FROM", " FROM"}} {
		if !strings.Contains(base, cut[0]) {
			t.Fatalf("namunada yöq: %q", cut[0])
		}
		if Same(parse(base), parse(strings.Replace(base, cut[0], cut[1], 1))) {
			t.Errorf("farq sezilmadi: %q -> %q", cut[0], cut[1])
		}
	}
}
