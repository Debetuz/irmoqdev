package query

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	_ "github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// So'rov tilini HAQIQIY bazalarda bajarish (3-bosqich): bir xil ma'lumot PostgreSQL va SQLite'ga yoziladi, har so'rov ikkalasida
// bajariladi va natijalar QATORMA-QATOR bir xil bo'lishi shart (decimal aniqligi, satr tartibi, NULL tartibi, LIKE registri, bo'lish
// yaxlitlashi). Bundan tashqari "oltin" qiymatlar shopspring bilan mustaqil hisoblanadi — ikkala backend BIR XIL XATO qilmasligi uchun.

var (
	uUnitPcs = "00000000-0000-4000-8000-000000000001"
	uUnitKg  = "00000000-0000-4000-8000-000000000002"
	uCpA     = "00000000-0000-4000-8000-0000000000a1"
	uCpB     = "00000000-0000-4000-8000-0000000000a2"
)

func itemID(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-0000000001%02d", n) }

// seedRows — ikkala backend'ga yoziladigan qatorlar.
func seedRows(reg *metadata.SchemaRegistry) []storage.Record {
	ts := func(s string) time.Time {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			panic(err)
		}
		return t
	}
	chart := reg.ChartsOfAccounts["Main"]
	acc1, acc2 := chart.AccountID("acc_9410").String(), chart.AccountID("acc_9420").String()

	var recs []storage.Record
	add := func(table, id string, f map[string]any) {
		recs = append(recs, storage.Record{Table: table, ID: id, Fields: f})
	}
	add(postgres.CatalogTable("Units"), uUnitPcs, map[string]any{"title": "dona"})
	add(postgres.CatalogTable("Units"), uUnitKg, map[string]any{"title": "kg"})
	add(postgres.CatalogTable("Counterparties"), uCpA, map[string]any{"title": "Alfa MChJ", "tin": "111"})
	add(postgres.CatalogTable("Counterparties"), uCpB, map[string]any{"title": "Бета ООО", "tin": "222"})
	items := []struct {
		title, price, unit string
	}{
		{"Ручка", "10.50", uUnitPcs}, {"Тетрадь", "0.10", uUnitPcs}, {"apple", "9999.99", uUnitKg},
		{"Apple", "2.25", uUnitKg}, {"Banana", "100.00", uUnitKg}, {"  pad  ", "10.50", uUnitPcs},
	}
	for i, it := range items {
		add(postgres.CatalogTable("Items"), itemID(i+1), map[string]any{"title": it.title, "price": it.price, "unit": it.unit})
	}
	exps := []struct {
		n, supplier, acc, amount, at string
	}{
		{"1", uCpA, acc1, "1000.50", "2025-12-31T23:30:00Z"}, {"2", uCpA, acc2, "250.25", "2026-01-15T10:00:00Z"},
		{"3", uCpB, acc1, "99.99", "2026-01-15T12:00:00Z"}, {"4", uCpB, acc1, "0.01", "2026-02-01T00:00:00Z"},
		{"5", uCpA, acc2, "-40.00", "2026-03-10T08:00:00Z"},
	}
	for _, e := range exps {
		add(postgres.DocumentTable("Expense"), fmt.Sprintf("00000000-0000-4000-8000-0000000002%02s", e.n), map[string]any{
			"supplier": e.supplier, "account": e.acc, "amount": e.amount, "note": "n" + e.n,
			"number": "XAR-2026-00000" + e.n, "created_at": ts(e.at), "updated_at": ts(e.at),
		})
	}
	mov := []struct {
		item          int
		kind, qty, at string
	}{
		{1, "receipt", "10.000", "2026-01-01T00:00:00Z"}, {1, "expense", "3.500", "2026-01-05T00:00:00Z"},
		{2, "receipt", "0.250", "2026-01-02T00:00:00Z"}, {3, "receipt", "7.125", "2026-02-02T00:00:00Z"},
	}
	for i, m := range mov {
		add(postgres.RegisterTable("Stock"), fmt.Sprintf("00000000-0000-4000-8000-0000000003%02d", i+1), map[string]any{
			"recorder_id": fmt.Sprintf("00000000-0000-4000-8000-0000000004%02d", i+1), "recorder_type": "Receipt", "line_no": int64(1),
			"period": ts(m.at), "movement_kind": m.kind, "item": itemID(m.item), "quantity": m.qty,
		})
	}
	return recs
}

type backend struct {
	name string
	eng  storage.Engine
}

func setupBackends(t *testing.T, reg *metadata.SchemaRegistry) []backend {
	t.Helper()
	ctx := context.Background()
	recs := seedRows(reg)

	sq, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "q.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { _ = sq.Close() })
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlite.ApplyDDL(ctx, sq.DB(), ddl.Statements()); err != nil {
		t.Fatalf("sqlite DDL: %v", err)
	}
	if err := sqlite.SeedAllChartsOfAccounts(ctx, sq.DB(), reg); err != nil {
		t.Fatal(err)
	}
	out := []backend{{"sqlite", sq}}

	if dsn := os.Getenv("IRMOQ_TEST_DATABASE_URL"); dsn != "" {
		db, err := sql.Open("postgres", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		if _, err := db.ExecContext(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
			t.Fatalf("pg schema: %v", err)
		}
		pddl, err := postgres.GenerateDDL(reg)
		if err != nil {
			t.Fatal(err)
		}
		if err := postgres.ApplyDDL(ctx, db, pddl.Statements()); err != nil {
			t.Fatalf("pg DDL: %v", err)
		}
		if err := postgres.SeedAllChartsOfAccounts(ctx, db, reg); err != nil {
			t.Fatal(err)
		}
		out = append(out, backend{"postgres", postgres.NewEngine(db)})
	}
	for _, b := range out {
		for _, r := range recs {
			if err := b.eng.Insert(ctx, r); err != nil {
				t.Fatalf("%s: seed %s: %v", b.name, r.Table, err)
			}
		}
	}
	return out
}

func norm(v any) string {
	if t, ok := v.(time.Time); ok {
		return t.UTC().Format(time.RFC3339Nano)
	}
	return fmt.Sprintf("%v", v)
}

func dumpRows(res *storage.QueryResult) string {
	var b strings.Builder
	for _, c := range res.Columns {
		b.WriteString(c.Name + ":" + c.Type.String() + " ")
	}
	for _, row := range res.Rows {
		b.WriteString("\n")
		for i, v := range row {
			if i > 0 {
				b.WriteString(" | ")
			}
			if v == nil {
				b.WriteString("NULL")
			} else {
				b.WriteString(norm(v))
			}
		}
	}
	return b.String()
}

type qcase struct {
	name string
	src  string
	args map[string]any
	want string // ixtiyoriy oltin natija (qatorlar `|` bilan ajratilgan, qatorlar orasi \n); bo'sh — faqat backend'lar bir xilligi
}

func TestExec_BackendsAgree(t *testing.T) {
	reg := demoReg(t)
	backends := setupBackends(t, reg)
	ctx := context.Background()

	cases := []qcase{
		{name: "decimal tartibi", src: `SELECT i.title, i.price FROM Catalog.Items AS i ORDER BY i.price DESC, i.title`,
			want: "apple | 9999.99\nBanana | 100.00\n  pad   | 10.50\nРучка | 10.50\nApple | 2.25\nТетрадь | 0.10"},
		{name: "decimal filtr, matn shakli farqli", src: `SELECT i.title FROM Catalog.Items AS i WHERE i.price >= &P ORDER BY i.title`,
			args: map[string]any{"P": "10.5"}, want: "  pad  \nBanana\napple\nРучка"},
		{name: "decimal tenglik 10.5 = 10.50", src: `SELECT COUNT(*) AS n FROM Catalog.Items AS i WHERE i.price = &P`,
			args: map[string]any{"P": "10.5"}, want: "2"},
		{name: "decimal BETWEEN va IN", src: `SELECT i.title FROM Catalog.Items AS i WHERE i.price BETWEEN 2 AND 10.50 AND i.price IN (10.5, 2.25, 7) ORDER BY i.title`,
			want: "  pad  \nApple\nРучка"},
		{name: "decimal NOT IN", src: `SELECT COUNT(*) AS n FROM Catalog.Items AS i WHERE i.price NOT IN (10.5, 0.1)`, want: "3"},
		{name: "aylantirish va arifmetika", src: `SELECT i.price * 2 AS x, i.price + 0.05 AS y, -i.price AS z, ABS(-i.price) AS a FROM Catalog.Items AS i WHERE i.title = 'Ручка'`,
			want: "21.00 | 10.55 | -10.50 | 10.50"},
		{name: "bo'lish yarimdan yuqoriga", src: `SELECT 1 / 3 AS a, 2 / 3 AS b, 10.005 / 2 AS c, -1 / 3 AS d FROM Catalog.Units AS u WHERE u.title = 'kg'`,
			want: "0.333333 | 0.666667 | 5.002500 | -0.333333"},
		{name: "ROUND", src: `SELECT ROUND(i.price / 3, 2) AS a, ROUND(i.price, 1) AS b, ROUND(i.price, 0) AS c FROM Catalog.Items AS i WHERE i.title = 'apple'`,
			want: "3333.33 | 10000.0 | 10000"},
		{name: "agregatlar", src: `SELECT SUM(i.price) AS s, AVG(i.price) AS a, MIN(i.price) AS mn, MAX(i.price) AS mx, COUNT(*) AS c FROM Catalog.Items AS i`,
			want: "10123.34 | 1687.223333 | 0.10 | 9999.99 | 6"},
		{name: "guruhlash + havola o'tish + HAVING", src: `SELECT i.unit.title AS u, COUNT(*) AS n, SUM(i.price) AS s FROM Catalog.Items AS i GROUP BY i.unit.title HAVING COUNT(*) > 2 ORDER BY u`,
			want: "dona | 3 | 21.10\nkg | 3 | 10102.24"},
		{name: "COUNT DISTINCT va DISTINCT", src: `SELECT COUNT(DISTINCT i.price) AS n FROM Catalog.Items AS i`, want: "5"},
		{name: "SELECT DISTINCT", src: `SELECT DISTINCT i.price FROM Catalog.Items AS i ORDER BY i.price`, want: "0.10\n2.25\n10.50\n100.00\n9999.99"},
		{name: "satr amallari (Unicode)", src: `SELECT LOWER(i.title) AS l, UPPER(i.title) AS u, LENGTH(i.title) AS n, TRIM(i.title) AS t, i.title + '!' AS c FROM Catalog.Items AS i WHERE i.title = 'Ручка'`,
			want: "ручка | РУЧКА | 5 | Ручка | Ручка!"},
		{name: "SUBSTRING", src: `SELECT SUBSTRING(i.title, 2, 3) AS a, SUBSTRING(i.title, 3) AS b FROM Catalog.Items AS i WHERE i.title = 'Banana'`, want: "ana | nana"},
		{name: "LIKE registrga sezgir", src: `SELECT i.title FROM Catalog.Items AS i WHERE i.title LIKE 'a%' OR i.title LIKE '%an_na' ORDER BY i.title`, want: "Banana\napple"},
		{name: "NOT LIKE", src: `SELECT COUNT(*) AS n FROM Catalog.Items AS i WHERE i.title NOT LIKE 'A%'`, want: "5"},
		{name: "satr tartibi (ikkilik)", src: `SELECT i.title FROM Catalog.Items AS i ORDER BY i.title`, want: "  pad  \nApple\nBanana\napple\nРучка\nТетрадь"},
		{name: "CASE decimal va int", src: `SELECT i.title, CASE WHEN i.price > 50 THEN i.price ELSE 0 END AS v FROM Catalog.Items AS i ORDER BY i.title`,
			want: "  pad   | 0.00\nApple | 0.00\nBanana | 100.00\napple | 9999.99\nРучка | 0.00\nТетрадь | 0.00"},
		{name: "oddiy CASE", src: `SELECT CASE i.price WHEN 10.5 THEN 'a' WHEN 0.1 THEN 'b' ELSE 'c' END AS k, COUNT(*) AS n FROM Catalog.Items AS i GROUP BY CASE i.price WHEN 10.5 THEN 'a' WHEN 0.1 THEN 'b' ELSE 'c' END ORDER BY k`,
			want: "a | 2\nb | 1\nc | 3"},
		{name: "COALESCE NULL", src: `SELECT COALESCE((SELECT MAX(u.title) FROM Catalog.Units AS u WHERE u.title = 'zzz'), 'yo''q') AS a, COALESCE((SELECT SUM(i.price) FROM Catalog.Items AS i WHERE i.title = 'zzz'), 0) AS b FROM Catalog.Units AS u WHERE u.title = 'kg'`,
			want: "yo'q | 0.00"},
		{name: "UNION ALL turlari", src: `SELECT i.price AS p FROM Catalog.Items AS i WHERE i.title = 'Ручка' UNION ALL SELECT 1 FROM Catalog.Units AS u WHERE u.title = 'kg' ORDER BY 1`,
			want: "1.00\n10.50"},
		{name: "UNION takrorlarsiz", src: `SELECT i.price AS p FROM Catalog.Items AS i UNION SELECT i.price FROM Catalog.Items AS i ORDER BY p`, want: "0.10\n2.25\n10.50\n100.00\n9999.99"},
		{name: "hujjat guruhi (yashirin JOIN)", src: `SELECT e.supplier.title AS s, SUM(e.amount) AS t, MIN(e.amount) AS mn, MAX(e.amount) AS mx FROM Document.Expense AS e GROUP BY e.supplier.title ORDER BY s`,
			want: "Alfa MChJ | 1210.75 | -40.00 | 1000.50\nБета ООО | 100.00 | 0.01 | 99.99"},
		{name: "vaqt bo'laklari (UTC) va parametr", src: `SELECT YEAR(e.created_at) AS y, MONTH(e.created_at) AS m, DAY(e.created_at) AS d FROM Document.Expense AS e WHERE e.created_at >= &T ORDER BY e.created_at`,
			args: map[string]any{"T": "2026-01-15T11:00:00Z"}, want: "2026 | 1 | 15\n2026 | 2 | 1\n2026 | 3 | 10"},
		{name: "yil chegarasi UTC", src: `SELECT YEAR(e.created_at) AS y, MONTH(e.created_at) AS m FROM Document.Expense AS e WHERE e.number = 'XAR-2026-000001'`, want: "2025 | 12"},
		{name: "ichki so'rov, IN, EXISTS", src: `SELECT x.title FROM (SELECT i.title, i.id FROM Catalog.Items AS i WHERE i.price > 5) AS x WHERE x.id IN (SELECT s.item FROM Register.Stock AS s) AND EXISTS (SELECT 1 FROM Catalog.Units AS u WHERE u.title = 'dona') ORDER BY x.title`,
			want: "apple\nРучка"},
		{name: "skalyar ichki so'rov decimal", src: `SELECT i.title FROM Catalog.Items AS i WHERE i.price > (SELECT AVG(j.price) FROM Catalog.Items AS j) ORDER BY i.title`, want: "apple"},
		{name: "registr yig'indisi", src: `SELECT s.item.title AS t, SUM(s.quantity) AS q FROM Register.Stock AS s WHERE s.movement_kind = 'receipt' GROUP BY s.item.title ORDER BY t`,
			want: "apple | 7.125\nРучка | 10.000\nТетрадь | 0.250"},
		{name: "LIMIT OFFSET", src: `SELECT i.title FROM Catalog.Items AS i ORDER BY i.price DESC, i.title LIMIT 2 OFFSET 1`, want: "Banana\n  pad  "},
		{name: "bool va uuid parametr", src: `SELECT COUNT(*) AS n FROM Catalog.Items AS i WHERE i.deleted = &F AND i.id <> &Id`,
			args: map[string]any{"F": false, "Id": itemID(1)}, want: "5"},
		{name: "butun son arifmetikasi", src: `SELECT COUNT(*) * 2 + 1 AS a, COUNT(*) % 4 AS b FROM Catalog.Items AS i`, want: "13 | 2"},
		{name: "NULL tartibi", src: `SELECT u.title FROM Catalog.Units AS u ORDER BY (SELECT MAX(i.title) FROM Catalog.Items AS i WHERE i.unit = u.id AND i.title = 'yo''q')`,
			want: "dona\nkg"},
	}

	for _, c := range cases {
		plan, err := Prepare(c.src, reg)
		if err != nil {
			t.Errorf("%s: Prepare: %v", c.name, err)
			continue
		}
		var first string
		for i, b := range backends {
			res, err := b.eng.RunQuery(ctx, plan, c.args, storage.QueryOptions{})
			if err != nil {
				t.Errorf("%s [%s]: %v\n  reja: %s", c.name, b.name, err, plan.Dump())
				break
			}
			got := dumpRows(res)
			if c.want != "" {
				body := got
				if i := strings.Index(got, "\n"); i >= 0 {
					body = got[i+1:]
				} else {
					body = ""
				}
				if body != c.want {
					t.Errorf("%s [%s]: kutilgan natija bilan farq:\n  got:\n%s\n  want:\n%s", c.name, b.name, body, c.want)
				}
			}
			if i == 0 {
				first = got
			} else if got != first {
				t.Errorf("%s: backend'lar natijasi FARQ qiladi:\n [%s]\n%s\n [%s]\n%s", c.name, backends[0].name, first, b.name, got)
			}
		}
	}
}

// Nolga bo'lish, noto'g'ri parametr, natija chegarasi — ikkala backend'da xato.
func TestExec_ErrorsAgree(t *testing.T) {
	reg := demoReg(t)
	backends := setupBackends(t, reg)
	ctx := context.Background()
	cases := []struct {
		name string
		src  string
		args map[string]any
		opts storage.QueryOptions
		want string
	}{
		{"nolga bo'lish", `SELECT i.price / (i.price - i.price) AS x FROM Catalog.Items AS i`, nil, storage.QueryOptions{}, "bo'lish"},
		{"parametr yo'q", `SELECT i.title FROM Catalog.Items AS i WHERE i.price > &P`, nil, storage.QueryOptions{}, "&P parametri qiymati berilmagan"},
		{"ortiqcha parametr", `SELECT i.title FROM Catalog.Items AS i`, map[string]any{"X": 1}, storage.QueryOptions{}, "&X parametri so'rovda yo'q"},
		{"float pul uchun taqiq", `SELECT i.title FROM Catalog.Items AS i WHERE i.price > &P`, map[string]any{"P": 10.5}, storage.QueryOptions{}, "float qabul qilinmaydi"},
		{"natija chegarasi", `SELECT i.title FROM Catalog.Items AS i`, nil, storage.QueryOptions{MaxRows: 3}, "juda katta"},
	}
	for _, c := range cases {
		plan, err := Prepare(c.src, reg)
		if err != nil {
			t.Errorf("%s: Prepare: %v", c.name, err)
			continue
		}
		for _, b := range backends {
			_, err := b.eng.RunQuery(ctx, plan, c.args, c.opts)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(c.want)) {
				t.Errorf("%s [%s]: %q xato kutilgan edi, olingan: %v", c.name, b.name, c.want, err)
			}
		}
	}
}

// Mustaqil oltin hisob: yig'indi va o'rtacha shopspring bilan (ikkala backend BIR XIL XATO qilmasligi uchun).
func TestExec_GoldenDecimalsIndependent(t *testing.T) {
	reg := demoReg(t)
	backends := setupBackends(t, reg)
	prices := []string{"10.50", "0.10", "9999.99", "2.25", "100.00", "10.50"}
	sum := decimal.Zero
	for _, p := range prices {
		sum = sum.Add(decimal.RequireFromString(p))
	}
	avg := sum.DivRound(decimal.NewFromInt(int64(len(prices))), 6)
	plan, err := Prepare(`SELECT SUM(i.price) AS s, AVG(i.price) AS a FROM Catalog.Items AS i`, reg)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range backends {
		res, err := b.eng.RunQuery(context.Background(), plan, nil, storage.QueryOptions{})
		if err != nil {
			t.Fatalf("%s: %v", b.name, err)
		}
		if got := res.Rows[0][0]; got != sum.StringFixed(2) {
			t.Errorf("%s: SUM %v, %s kutilgan", b.name, got, sum.StringFixed(2))
		}
		if got := res.Rows[0][1]; got != avg.StringFixed(6) {
			t.Errorf("%s: AVG %v, %s kutilgan", b.name, got, avg.StringFixed(6))
		}
	}
}

// CAST (1C `ВЫРАЗИТЬ`, 2026-09-24): son turini ANIQ o'zgartirish. Yaxlitlash
// ikkala backend'da bir xil ("yarmi noldan uzoqqa"), natija aniq decimal.
func TestExec_Cast(t *testing.T) {
	reg := demoReg(t)
	backends := setupBackends(t, reg)
	ctx := context.Background()

	cases := []qcase{
		{name: "shkalani oshirish", src: `SELECT CAST(i.price AS decimal(18,4)) AS p FROM Catalog.Items AS i WHERE i.title = 'Ручка'`, want: "10.5000"},
		{name: "yaxlitlash", src: `SELECT CAST(&V AS decimal(18,2)) AS p FROM Catalog.Units AS u WHERE u.title = 'kg'`,
			args: map[string]any{"V": "10.125"}, want: "10.13"},
		{name: "manfiy yaxlitlash", src: `SELECT CAST(&V AS decimal(18,2)) AS p FROM Catalog.Units AS u WHERE u.title = 'kg'`,
			args: map[string]any{"V": "-10.125"}, want: "-10.13"},
		{name: "butun sondan", src: `SELECT CAST(7 AS decimal(18,3)) AS p FROM Catalog.Units AS u WHERE u.title = 'kg'`, want: "7.000"},
		{name: "hisob natijasini yaxlitlash", src: `SELECT CAST(i.price / 3 AS decimal(18,2)) AS p FROM Catalog.Items AS i WHERE i.title = 'Ручка'`, want: "3.50"},
		{name: "agregat ichida", src: `SELECT SUM(CAST(i.price AS decimal(18,1))) AS s FROM Catalog.Items AS i WHERE i.price < 100`, want: "23.4"},
		{name: "NULL", src: `SELECT CAST(NULL AS decimal(18,2)) AS p FROM Catalog.Units AS u WHERE u.title = 'kg'`, want: "NULL"},
		// 10.50 -> 11 ("yarmi noldan uzoqqa"), 10.5 bo'lgan ikki tovar.
		{name: "shart ichida", src: `SELECT COUNT(*) AS n FROM Catalog.Items AS i WHERE CAST(i.price AS decimal(18,0)) = 11`, want: "2"},
	}
	for _, c := range cases {
		plan, err := Prepare(c.src, reg)
		if err != nil {
			t.Errorf("%s: Prepare: %v", c.name, err)
			continue
		}
		var first string
		for i, b := range backends {
			res, err := b.eng.RunQuery(ctx, plan, c.args, storage.QueryOptions{})
			if err != nil {
				t.Errorf("%s [%s]: %v\n  reja: %s", c.name, b.name, err, plan.Dump())
				break
			}
			got := dumpRows(res)
			body := ""
			if j := strings.Index(got, "\n"); j >= 0 {
				body = got[j+1:]
			}
			if body != c.want {
				t.Errorf("%s [%s]: got %q, want %q", c.name, b.name, body, c.want)
			}
			if i == 0 {
				first = got
			} else if got != first {
				t.Errorf("%s: backend'lar FARQ qiladi:\n%s\n---\n%s", c.name, first, got)
			}
		}
	}

	// Round-trip: kanonik matn qayta o'qiladi.
	q, err := Parse(`SELECT CAST(i.price / 3 AS decimal(18,2)) AS p FROM Catalog.Items AS i`)
	if err != nil {
		t.Fatal(err)
	}
	if f := Format(q); f != `SELECT CAST(i.price / 3 AS decimal(18,2)) AS p FROM Catalog.Items AS i` {
		t.Errorf("Format: %s", f)
	}

	// Xato holatlari.
	for _, c := range []struct{ src, want string }{
		{`SELECT CAST(i.title AS decimal(18,2)) AS x FROM Catalog.Items AS i`, "faqat son ustida"},
		{`SELECT CAST(i.price AS string) AS x FROM Catalog.Items AS i`, "faqat decimal(p,s)"},
		{`SELECT CAST(i.price AS decimal(0,0)) AS x FROM Catalog.Items AS i`, "aniqligi 1..38"},
		{`SELECT CAST(i.price AS decimal(5,9)) AS x FROM Catalog.Items AS i`, "shkalasi 0..5"},
		{`SELECT CAST(i.price) AS x FROM Catalog.Items AS i`, "AS kutilgan edi"},
		{`SELECT CAST(i.price AS decimal) AS x FROM Catalog.Items AS i`, "tur aniqligi kerak"},
	} {
		if _, err := Prepare(c.src, reg); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: xato %v, %q kutilgandi", c.src, err, c.want)
		}
	}
}
