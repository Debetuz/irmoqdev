package query

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/storage"
)

// 0.60 sinovida topilgan backend farqlari: har sörov query.Run orqali (API, hisobot va skript yöli) ikkala backend'da
// bajariladi; kutilgan qiymat qölda hisoblangan, natija esa qatorma-qator bir xil bölişi şart.

func runBoth(t *testing.T, backends []backend, cases []qcase) {
	t.Helper()
	reg := demoReg(t)
	for _, c := range cases {
		var first string
		for i, b := range backends {
			res, err := Run(context.Background(), b.eng, reg, c.src, c.args, storage.QueryOptions{})
			if err != nil {
				t.Errorf("%s [%s]: %v", c.name, b.name, err)
				continue
			}
			got := dumpRows(&storage.QueryResult{Columns: res.Columns, Rows: res.Rows})
			_, body, _ := strings.Cut(got, "\n")
			if body != c.want {
				t.Errorf("%s [%s]:\n  got:\n%s\n  want:\n%s", c.name, b.name, body, c.want)
			}
			if i == 0 {
				first = got
			} else if first != "" && got != first {
				t.Errorf("%s: backend'lar FARQ qiladi:\n [%s]\n%s\n [%s]\n%s", c.name, backends[0].name, first, b.name, got)
			}
		}
	}
}

// C-F5: oyna yiğindisi argument turiga (decimal(5,2)) qisilmaydi. 6 qator x 305.25 = 1831.50 - decimal(5,2)'ga siğmaydi.
func TestExec_WindowSumWiderThanArgument(t *testing.T) {
	const p = `CAST(305.25 AS decimal(5,2))`
	runBoth(t, setupBackends(t, demoReg(t)), []qcase{
		{name: "SUM OVER", src: `SELECT SUM(` + p + `) OVER () AS s FROM Catalog.Items AS i LIMIT 1`, want: "1831.50"},
		// 305.25 / 1831.50 = 1/6 = 0.166667 (şkala 6, yarimdan yuqoriga)
		{name: "ulush", src: `SELECT ` + p + ` / SUM(` + p + `) OVER () AS s FROM Catalog.Items AS i LIMIT 1`, want: "0.166667"},
		{name: "AVG OVER", src: `SELECT AVG(` + p + `) OVER () AS a FROM Catalog.Items AS i LIMIT 1`, want: "305.250000"},
		{name: "yiğma jami", src: `SELECT SUM(` + p + `) OVER (ORDER BY i.price, i.title) AS s FROM Catalog.Items AS i ORDER BY s DESC LIMIT 2`,
			want: "1831.50\n1526.25"},
	})
}

// C-F13: oynadagi MIN/MAX satrda ikkilik tartibda (oddiy agregat va ORDER BY kabi): "B" (0x42) < "a" (0x61).
func TestExec_WindowMinMaxTextBinary(t *testing.T) {
	runBoth(t, setupBackends(t, demoReg(t)), []qcase{
		{name: "MAX/MIN", src: `SELECT MAX(i.title) OVER () AS mx, MIN(i.title) OVER () AS mn FROM Catalog.Items AS i WHERE i.title IN ('apple', 'Banana') LIMIT 1`,
			want: "apple | Banana"},
		{name: "MIN(TRIM)", src: `SELECT MIN(TRIM(i.title)) OVER () AS mn, MAX(i.title) OVER () AS mx FROM Catalog.Items AS i LIMIT 1`, want: "Apple | Тетрадь"},
		{name: "guruhlangan", src: `SELECT MAX(MAX(i.title)) OVER () AS mx FROM Catalog.Items AS i WHERE i.title IN ('apple', 'Banana') GROUP BY i.title LIMIT 1`, want: "apple"},
	})
}

// C-F3: decimal parametr şkalasi QIYMATDAN olinadi - natija aniq, jim yaxlitlaş yöq.
// Demo narxlar: 10.50, 0.10, 9999.99, 2.25, 100.00, 10.50 (yiğindi 10123.34).
func TestExec_DecimalParamKeepsScale(t *testing.T) {
	backends := setupBackends(t, demoReg(t))
	const one = ` FROM Catalog.Items AS i WHERE i.title = 'Banana'` // 100.00
	runBoth(t, backends, []qcase{
		// 0.10 * 1.12345 = 0.112345 -> şkala 2+5 = 7
		{name: "narx * R", src: `SELECT i.price * &R AS x FROM Catalog.Items AS i WHERE i.price = 0.1`, args: map[string]any{"R": "1.12345"}, want: "0.1123450"},
		// 10123.34 * 1.12345 = 10123.34 + 10123.34*0.12345 = 10123.34 + 1249.726323 = 11373.066323
		{name: "SUM(narx * R)", src: `SELECT SUM(i.price * &R) AS x FROM Catalog.Items AS i`, args: map[string]any{"R": "1.12345"}, want: "11373.0663230"},
		{name: "SUM(narx * R) OVER", src: `SELECT SUM(i.price * &R) OVER () AS x FROM Catalog.Items AS i LIMIT 1`, args: map[string]any{"R": "1.12345"}, want: "11373.0663230"},
		// 6 * 24.69 = 148.14
		{name: "SUM(P)", src: `SELECT SUM(&P) AS x FROM Catalog.Items AS i`, args: map[string]any{"P": "24.69"}, want: "148.14"},
		{name: "SUM(P) butun qiymat", src: `SELECT SUM(&P) AS x FROM Catalog.Items AS i`, args: map[string]any{"P": "12"}, want: "72"},
		{name: "SUM(P) NULL", src: `SELECT SUM(&P) AS x FROM Catalog.Items AS i`, args: map[string]any{"P": nil}, want: "NULL"},
		{name: "-P", src: `SELECT i.price + &P AS y, -&P AS x` + one, args: map[string]any{"P": "12.345"}, want: "112.345 | -12.345"},
		{name: "P özi", src: `SELECT i.price + &P AS y, i.price - &P AS z, &P AS x FROM Catalog.Items AS i WHERE i.price > &P AND i.price < 101`,
			args: map[string]any{"P": "12.345"}, want: "112.345 | 87.655 | 12.345"},
		{name: "AVG(P) OVER", src: `SELECT AVG(&P) OVER () AS x, SUM(&P) OVER () AS s FROM Catalog.Items AS i LIMIT 1`, args: map[string]any{"P": "12.345"}, want: "12.345000 | 74.070"},
		{name: "ROUND va ABS", src: `SELECT ROUND(&P, 2) AS r, ABS(&P) AS a` + one, args: map[string]any{"P": "-12.345"}, want: "-12.35 | 12.345"},
		{name: "MAX(P)", src: `SELECT SUM(&P * i.price * 0) AS z, MAX(&P) AS m FROM Catalog.Items AS i`, args: map[string]any{"P": "1.2345"}, want: "0.000000 | 1.2345"},
		{name: "COALESCE, CASE, LAG standarti", src: `SELECT COALESCE(NULL, &P, i.price) AS c, CASE WHEN i.price > 1 THEN &P ELSE i.price END AS k, LAG(i.price, 1, &P) OVER (ORDER BY i.title) AS l` + one,
			args: map[string]any{"P": "1.2345"}, want: "1.2345 | 1.2345 | 1.2345"},
		{name: "UNION", src: `SELECT i.price AS x FROM Catalog.Items AS i WHERE i.price = 100 UNION ALL SELECT j.price * 0 + &P FROM Catalog.Items AS j WHERE j.price = 100 ORDER BY x`,
			args: map[string]any{"P": "0.125"}, want: "0.125\n100.000"},
		{name: "taqqoslaş aniq", src: `SELECT COUNT(*) AS n FROM Catalog.Items AS i WHERE i.price >= &P OR i.price IN (&P) OR i.price BETWEEN &P AND &P`, args: map[string]any{"P": "10.50001"}, want: "2"},
		{name: "CAST aniq qiymatdan", src: `SELECT CAST(&P AS decimal(18,2)) AS x, CAST(&P AS decimal(18,2)) * i.price AS y` + one, args: map[string]any{"P": "1.005"}, want: "1.01 | 101.0000"},
		// Qiymat ustun şkalasiga siğsa natija turi özgarmaydi.
		{name: "şkala toraymaydi", src: `SELECT i.price * &R AS x` + one, args: map[string]any{"R": "2"}, want: "200.0000"},
		{name: "ortiqça nol", src: `SELECT i.price * &R AS x` + one, args: map[string]any{"R": "1.50000"}, want: "150.0000"},
		{name: "içki sörov va guruh", src: `SELECT x.t AS t, SUM(x.v) AS s FROM (SELECT i.unit.title AS t, i.price * &R AS v FROM Catalog.Items AS i WHERE i.price < 50) AS x GROUP BY x.t ORDER BY t`,
			args: map[string]any{"R": "0.001"}, want: "dona | 0.02110\nkg | 0.00225"},
	})
}

// TOTALS ham aniq qiymatlar ustida: 10123.34 * 0.001 = 10.12334.
func TestExec_DecimalParamTotals(t *testing.T) {
	reg := demoReg(t)
	for _, b := range setupBackends(t, reg) {
		res, err := Run(context.Background(), b.eng, reg, `SELECT i.price * &R AS v FROM Catalog.Items AS i TOTALS SUM(v) AS s BY OVERALL`,
			map[string]any{"R": "0.001"}, storage.QueryOptions{})
		if err != nil {
			t.Fatalf("%s: %v", b.name, err)
		}
		if got := res.Totals.Root.Totals[0]; got != "10.12334" {
			t.Errorf("%s: %v", b.name, got)
		}
	}
}

// Aniq natija imkonsiz bölsa - ikkala backend'da bir xil, parametr nomi va CAST maslahati bilan xato.
func TestExec_DecimalParamRefused(t *testing.T) {
	reg := demoReg(t)
	backends := setupBackends(t, reg)
	long := "0." + strings.Repeat("1", 37)
	for _, c := range []struct {
		name, src string
		args      map[string]any
	}{
		{"köpaytma şkalasi 38'dan oşadi", `SELECT i.price * &R AS x FROM Catalog.Items AS i`, map[string]any{"R": long}},
		{"qiymat 38 raqamga siğmaydi", `SELECT i.price + &R AS x FROM Catalog.Items AS i`, map[string]any{"R": "123456789" + long[1:]}},
	} {
		var first string
		for i, b := range backends {
			_, err := Run(context.Background(), b.eng, reg, c.src, c.args, storage.QueryOptions{})
			if err == nil || !strings.Contains(err.Error(), "&R") || !strings.Contains(err.Error(), "CAST(&R") {
				t.Errorf("%s [%s]: &R va CAST aytilgan xato kutilgandi, olingan: %v", c.name, b.name, err)
				continue
			}
			if i == 0 {
				first = err.Error()
			} else if err.Error() != first {
				t.Errorf("%s: xatolar farq qiladi:\n%s\n%v", c.name, first, err)
			}
		}
	}
	// Tayyor reja bilan bevosita Engine.RunQuery (query.RunPlan'siz): qiymat şkalaga siğmasa jim yaxlitlanmaydi.
	plan, err := Prepare(`SELECT i.price * &R AS x FROM Catalog.Items AS i WHERE i.price > &R`, reg)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range backends {
		if _, err := b.eng.RunQuery(context.Background(), plan, map[string]any{"R": "1.12345"}, storage.QueryOptions{}); err == nil || !strings.Contains(err.Error(), "CAST(&R") {
			t.Errorf("%s: bevosita RunQuery: xato kutilgandi, olingan: %v", b.name, err)
		}
	}
	// Taqqoslaşda esa şkala ahamiyatsiz - uzun qiymat ham işlaydi.
	runBoth(t, backends, []qcase{{name: "taqqoslaş", src: `SELECT COUNT(*) AS n FROM Catalog.Items AS i WHERE i.price < &R`,
		args: map[string]any{"R": "123456789" + long[1:]}, want: "6"}})
}

// SQLite oynasi int64'da hisoblaydi: siğmagan qiymat jim 9223372036854775807 ga qisilmasin.
// 9999.99 * 0.1234567890123456 = 1234.567890123456 - 0.01 * 0.1234567890123456 = 1234.567890123456 - 0.001234567890123456
// = 1234.566655555565876544; şkala 18 - butun son 1.2 x 10^21 > 2^63 (9.2 x 10^18), SQLite'da xato bölişi kerak.
func TestExec_WindowExactOrError(t *testing.T) {
	reg := demoReg(t)
	const want = "1234.566655555565876544"
	for _, b := range setupBackends(t, reg) {
		for _, fn := range []string{"MAX", "SUM"} {
			res, err := Run(context.Background(), b.eng, reg, `SELECT `+fn+`(i.price * &R) OVER () AS m FROM Catalog.Items AS i WHERE i.title = 'apple'`,
				map[string]any{"R": "0.1234567890123456"}, storage.QueryOptions{})
			if err != nil {
				if b.name != "sqlite" || !strings.Contains(err.Error(), "to'lib ketdi") {
					t.Errorf("%s %s: %v", b.name, fn, err)
				}
				continue
			}
			if got := res.Rows[0][0]; got != want {
				t.Errorf("%s %s: %v, %s kutilgandi", b.name, fn, got, want)
			}
		}
	}
}

// C-F18: özgarmas böyiça guruhlaş/tartiblaş va guruhlanmagan sörovda ORDER BY agregati sxema tekşiruvida rad etiladi.
func TestResolve_ConstantGroupAndOrder(t *testing.T) {
	reg := demoReg(t)
	for _, c := range []struct{ src, want string }{
		{`SELECT 'Jami' AS a, SUM(i.price) AS s FROM Catalog.Items AS i GROUP BY 'Jami'`, "GROUP BY'da özgarmas"},
		{`SELECT SUM(i.price) AS s FROM Catalog.Items AS i GROUP BY 3`, "GROUP BY'da özgarmas"},
		{`SELECT SUM(i.price) AS s FROM Catalog.Items AS i GROUP BY i.unit, 1`, "GROUP BY'da özgarmas"},
		{`SELECT SUM(i.price) AS s FROM Catalog.Items AS i GROUP BY -1`, "GROUP BY'da özgarmas"},
		{`SELECT SUM(i.price) AS s FROM Catalog.Items AS i GROUP BY TRUE`, "GROUP BY'da özgarmas"},
		{`SELECT SUM(i.price) AS s FROM Catalog.Items AS i GROUP BY NULL`, "GROUP BY'da özgarmas"},
		{`SELECT i.title FROM Catalog.Items AS i ORDER BY 'x'`, "ORDER BY'da özgarmas"},
		{`SELECT i.title FROM Catalog.Items AS i ORDER BY 1.5`, "ORDER BY'da özgarmas"},
		{`SELECT i.title FROM Catalog.Items AS i ORDER BY -1`, "ORDER BY'da özgarmas"},
		{`SELECT i.title FROM Catalog.Items AS i ORDER BY TRUE`, "ORDER BY'da özgarmas"},
		{`SELECT i.title FROM Catalog.Items AS i ORDER BY SUM(i.price)`, "guruhlanmagan sörovda"},
		{`SELECT i.title FROM Catalog.Items AS i ORDER BY COUNT(*) DESC`, "guruhlanmagan sörovda"},
	} {
		if _, err := Prepare(c.src, reg); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s\n  %q xato kutilgan edi, olingan: %v", c.src, c.want, err)
		}
	}
	// Ruxsat etilganlar avvalgidek işlaydi.
	runBoth(t, setupBackends(t, reg), []qcase{
		{name: "ORDER BY agregat (guruhlangan)", src: `SELECT i.unit.title AS u FROM Catalog.Items AS i GROUP BY i.unit.title ORDER BY SUM(i.price) DESC`, want: "kg\ndona"},
		{name: "ORDER BY tartib raqami", src: `SELECT u.title FROM Catalog.Units AS u ORDER BY 1 DESC`, want: "kg\ndona"},
		{name: "ifoda böyiça guruh", src: `SELECT i.price > 50 AS q, COUNT(*) AS n FROM Catalog.Items AS i GROUP BY i.price > 50 ORDER BY n`, want: "true | 2\nfalse | 4"},
		{name: "parametr böyiça guruh", src: `SELECT COUNT(*) AS n FROM Catalog.Items AS i WHERE i.title <> &T GROUP BY &T`, args: map[string]any{"T": "Jami"}, want: "6"},
		{name: "oynada özgarmas", src: `SELECT COUNT(*) OVER (PARTITION BY 1 ORDER BY 1) AS n FROM Catalog.Items AS i LIMIT 1`, want: "6"},
	})
}

// C-F24: SUBSTRING(s, boş, uzunlik) - [boş, boş+uzunlik) örinlari matn bilan kesişmasi; manfiy uzunlik - böş matn.
func TestExec_SubstringOutOfRange(t *testing.T) {
	const from = ` FROM Catalog.Items AS i WHERE i.title = 'Banana'`
	runBoth(t, setupBackends(t, demoReg(t)), []qcase{
		// -1, 0, 1-örinlar: matnda faqat 1-örin bor -> "B"; 0, 1, 2 -> "Ba"
		{name: "literal", src: `SELECT SUBSTRING(i.title, -1, 3) AS a, SUBSTRING(i.title, 0, 3) AS b, SUBSTRING(i.title, -5, 3) AS c, SUBSTRING(i.title, -2) AS d, SUBSTRING(i.title, 3, -2) AS e` + from,
			want: "B | Ba |  | Banana | "},
		{name: "parametr", src: `SELECT SUBSTRING(i.title, &S, &N) AS a` + from, args: map[string]any{"S": -1, "N": 4}, want: "Ba"},
		{name: "ifoda: topilmagan belgi", src: `SELECT SUBSTRING(i.title, 1, STRPOS(i.title, ' ') - 1) AS a, SUBSTRING(i.title, STRPOS(i.title, 'n') - 1, 2) AS b` + from, want: " | an"},
		{name: "NULL", src: `SELECT SUBSTRING(i.title, &S, &N) AS a, SUBSTRING(i.title, -1, &N) AS b` + from, args: map[string]any{"S": nil, "N": nil}, want: "NULL | NULL"},
	})
}

// O10: boş eng kiçik int64. Uzunlik 0 yoki manfiy bölsa PostgreSQL `uzunlik + boş - 1` da "bigint out of range" berardi.
func TestExec_SubstringMinStart(t *testing.T) {
	const from = ` FROM Catalog.Items AS i WHERE i.title = 'Banana'`
	s := int64(math.MinInt64)
	runBoth(t, setupBackends(t, demoReg(t)), []qcase{
		{name: "uzunlik 0", src: `SELECT SUBSTRING('abc', &S, 0) AS a` + from, args: map[string]any{"S": s}, want: ""},
		{name: "uzunlik manfiy", src: `SELECT SUBSTRING('abc', &S, &N) AS a` + from, args: map[string]any{"S": s, "N": -5}, want: ""},
		{name: "ikkalasi eng kiçik", src: `SELECT SUBSTRING('abc', &S, &N) AS a` + from, args: map[string]any{"S": s, "N": s}, want: ""},
		{name: "uzunlik ifoda, 0", src: `SELECT SUBSTRING(i.title, &S, LENGTH(i.title) - 6) AS a` + from, args: map[string]any{"S": s}, want: ""},
		{name: "uzunlik 1", src: `SELECT SUBSTRING('abc', &S, 1) AS a` + from, args: map[string]any{"S": s}, want: ""},
		{name: "uzunlik eng katta", src: `SELECT SUBSTRING('abc', &S, &N) AS a` + from, args: map[string]any{"S": s, "N": int64(math.MaxInt64)}, want: ""},
		{name: "uzunliksiz", src: `SELECT SUBSTRING('abc', &S) AS a` + from, args: map[string]any{"S": s}, want: "abc"},
		{name: "uzunlik NULL", src: `SELECT SUBSTRING('abc', &S, &N) AS a` + from, args: map[string]any{"S": s, "N": nil}, want: "NULL"},
		{name: "boş NULL, uzunlik 0", src: `SELECT SUBSTRING('abc', &S, 0) AS a` + from, args: map[string]any{"S": nil}, want: "NULL"},
	})
}

// C-F25: namuna oxiridagi yakka "\" - oddiy belgi (qoçiradigan narsasi yöq).
func TestExec_LikeTrailingBackslash(t *testing.T) {
	const from = ` FROM Catalog.Units AS u WHERE u.title = 'kg' AND `
	runBoth(t, setupBackends(t, demoReg(t)), []qcase{
		{name: "literal", src: `SELECT COUNT(*) AS n` + from + `u.title + '\' LIKE 'kg\'`, want: "1"},
		{name: "literal mos emas", src: `SELECT COUNT(*) AS n` + from + `u.title LIKE 'kg\'`, want: "0"},
		{name: "juft", src: `SELECT COUNT(*) AS n` + from + `u.title + '\' LIKE 'k%\\'`, want: "1"},
		{name: "parametr", src: `SELECT COUNT(*) AS n` + from + `u.title + '\' LIKE &P`, args: map[string]any{"P": `%\`}, want: "1"},
		{name: "parametr NOT", src: `SELECT COUNT(*) AS n` + from + `u.title NOT LIKE &P`, args: map[string]any{"P": `k\`}, want: "1"},
		{name: "ifoda", src: `SELECT COUNT(*) AS n` + from + `'kg\' LIKE u.title + '\'`, want: "1"},
		{name: "qoçiriş saqlanadi", src: `SELECT COUNT(*) AS n` + from + `'50%' LIKE &P`, args: map[string]any{"P": `50\%`}, want: "1"},
	})
}

// C-F26: LAG/LEAD matn literali bilan (PostgreSQL'da literal turi aniqlanmas edi).
func TestExec_LagLiteral(t *testing.T) {
	runBoth(t, setupBackends(t, demoReg(t)), []qcase{
		{name: "matn", src: `SELECT LAG('a%', 1) OVER (ORDER BY u.title) AS a, LEAD('b', 1, '-') OVER (ORDER BY u.title) AS b FROM Catalog.Units AS u ORDER BY u.title`,
			want: "NULL | b\na% | -"},
		{name: "NULL va son", src: `SELECT LAG(NULL) OVER (ORDER BY u.title) AS a, LAG(1.5) OVER (ORDER BY u.title) AS b, LAG(NULL, 1, 7) OVER (ORDER BY u.title) AS c FROM Catalog.Units AS u ORDER BY u.title`,
			want: "NULL | NULL | 7\nNULL | 1.5 | NULL"},
	})
}

// C-F2: "1e30000000" (10 belgi) - 30 million raqamli son: parametr bazaga bormasdan darhol rad etiladi, "1e2" esa işlaydi.
func TestExec_DecimalParamHugeExponent(t *testing.T) {
	reg := demoReg(t)
	backends := setupBackends(t, reg)
	for _, src := range []string{
		`SELECT i.title FROM Catalog.Items AS i WHERE i.price > &P`,
		`SELECT i.price * &P AS x FROM Catalog.Items AS i`,
		`SELECT SUM(&P) AS x FROM Catalog.Items AS i`,
	} {
		for _, b := range backends {
			for _, v := range []any{"1e30000000", "1e-30000000", decimal.New(1, 30000000), decimal.New(1, -30000000)} {
				start := time.Now()
				_, err := Run(context.Background(), b.eng, reg, src, map[string]any{"P": v}, storage.QueryOptions{})
				if err == nil || !strings.Contains(err.Error(), "&P") || !strings.Contains(err.Error(), "darajasi juda katta") {
					t.Errorf("%s: %s: rad etilişi kerak edi: %v", b.name, src, err)
				}
				if d := time.Since(start); d > 2*time.Second {
					t.Errorf("%s: %s: %s davom etdi", b.name, src, d)
				}
			}
		}
	}
	runBoth(t, backends, []qcase{
		{name: "1e2 taqqoslaş", src: `SELECT i.title FROM Catalog.Items AS i WHERE i.price >= &P ORDER BY i.price`, args: map[string]any{"P": "1e2"}, want: "Banana\napple"},
		{name: "1e-3 aniq", src: `SELECT i.price * &P AS x FROM Catalog.Items AS i WHERE i.title = 'Banana'`, args: map[string]any{"P": "1e-3"}, want: "0.10000"},
	})
}

// 6.5 № 4: DISTINCT natijasida yöq ifoda böyiça tartib noaniq (bitta natija qatoriga bir neçta qiymat töğri keladi). PostgreSQL xom
// xato berardi, SQLite tasodifiy qatorni olardi. Endi ikkalasida bir xil tuşunarli xato; natijada bor ifoda işlaydi.
func TestExec_DistinctOrderBy(t *testing.T) {
	reg := demoReg(t)
	for _, src := range []string{
		`SELECT DISTINCT i.unit AS u FROM Catalog.Items AS i ORDER BY i.price`,
		`SELECT DISTINCT i.unit.title AS u FROM Catalog.Items AS i ORDER BY u, i.price DESC`,
		`SELECT DISTINCT i.price AS p FROM Catalog.Items AS i ORDER BY i.price * 2`,
		`SELECT DISTINCT i.unit.title AS u FROM Catalog.Items AS i GROUP BY i.unit.title, i.price ORDER BY SUM(i.price)`,
		`SELECT x.u FROM (SELECT DISTINCT i.unit.title AS u FROM Catalog.Items AS i ORDER BY i.price LIMIT 1) AS x`,
	} {
		if _, err := Prepare(src, reg); err == nil || !strings.Contains(err.Error(), "SELECT DISTINCT") {
			t.Errorf("%s\n  xato kutilgan edi, olingan: %v", src, err)
		}
	}
	runBoth(t, setupBackends(t, reg), []qcase{
		{name: "natija nomi", src: `SELECT DISTINCT i.unit.title AS u FROM Catalog.Items AS i ORDER BY u DESC`, want: "kg\ndona"},
		{name: "tartib raqami", src: `SELECT DISTINCT i.unit.title AS u FROM Catalog.Items AS i ORDER BY 1`, want: "dona\nkg"},
		{name: "satr ustuni", src: `SELECT DISTINCT u.title FROM Catalog.Units AS u ORDER BY u.title`, want: "dona\nkg"},
		{name: "boşqa nomli ustun", src: `SELECT DISTINCT i.unit.title AS u FROM Catalog.Items AS i ORDER BY i.unit.title DESC`, want: "kg\ndona"},
		{name: "ifoda", src: `SELECT DISTINCT i.price > 50 AS q FROM Catalog.Items AS i ORDER BY i.price > 50`, want: "false\ntrue"},
		{name: "agregat", src: `SELECT DISTINCT i.unit.title AS u, COUNT(*) AS n FROM Catalog.Items AS i WHERE i.title = 'apple' GROUP BY i.unit.title ORDER BY COUNT(*)`, want: "kg | 1"},
	})
}

// 6.5 № 5: CAST nişon turiga siğmagan sonni ikkala bazada rad etadi (SQLite avval 123456.00 qaytarardi).
func TestExec_CastTooBig(t *testing.T) {
	reg := demoReg(t)
	backends := setupBackends(t, reg)
	const from = ` AS x FROM Catalog.Units AS u WHERE u.title = 'kg'`
	for _, c := range []struct {
		expr string
		args map[string]any
	}{
		{`CAST(123456 AS decimal(5,2))`, nil},
		{`CAST(-1000 AS decimal(5,2))`, nil},
		{`CAST(999.995 AS decimal(5,2))`, nil}, // yaxlitlangaç 1000.00
		{`CAST(1 AS decimal(2,2))`, nil},
		{`CAST(&P AS decimal(5,2))`, map[string]any{"P": "123456"}},
	} {
		for _, b := range backends {
			res, err := Run(context.Background(), b.eng, reg, `SELECT `+c.expr+from, c.args, storage.QueryOptions{})
			var ve *storage.ValueError
			if !errors.As(err, &ve) || !strings.Contains(ve.Msg, "son juda katta") {
				t.Errorf("%s [%s]: «son juda katta» xatosi kutilgan edi, olingan: %v %v", c.expr, b.name, res, err)
			}
		}
	}
	runBoth(t, backends, []qcase{
		{name: "çegarada", src: `SELECT CAST(999.994 AS decimal(5,2)) AS a, CAST(-999.99 AS decimal(5,2)) AS b, CAST(0.99 AS decimal(2,2)) AS c` +
			strings.TrimPrefix(from, " AS x"), want: "999.99 | -999.99 | 0.99"},
	})
}

// 6.5 № 6: matndan uzun boş yoki uzunlik (int4'dan katta) - xato emas, matn oxirigaça; PostgreSQL "integer out of range" berardi.
func TestExec_SubstringHuge(t *testing.T) {
	const from = ` FROM Catalog.Items AS i WHERE i.title = 'Banana'`
	runBoth(t, setupBackends(t, demoReg(t)), []qcase{
		{name: "literal", src: `SELECT SUBSTRING(i.title, 1, 9999999999) AS a, SUBSTRING(i.title, 3, 2147483647) AS b, SUBSTRING(i.title, 9999999999) AS c, SUBSTRING(i.title, 9999999999, 9999999999) AS d, SUBSTRING(i.title, -9999999999, 5) AS e` + from,
			want: "Banana | nana |  |  | "},
		{name: "parametr", src: `SELECT SUBSTRING(i.title, &S, &N) AS a` + from, args: map[string]any{"S": 2, "N": int64(9223372036854775807)}, want: "anana"},
		{name: "ustun", src: `SELECT SUBSTRING(i.title, 2, LENGTH(i.title) * 9999999999) AS a` + from, want: "anana"},
		{name: "NULL", src: `SELECT SUBSTRING(i.title, 1, &N) AS a, SUBSTRING(i.title, &S) AS b` + from, args: map[string]any{"S": nil, "N": nil}, want: "NULL | NULL"},
	})
}
