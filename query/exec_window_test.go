package query

import (
	"context"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

// Oyna funksiyalari (0.30): bir xil ma'lumotda SQLite va PostgreSQL natijasi QATORMA-QATOR bir xil va qo'lda
// hisoblangan oltin qiymatga teng (decimal aniq: SQLite'da matn tartibi/yig'indisi emas, butun son arifmetikasi).
func TestExec_WindowFunctions(t *testing.T) {
	reg := demoReg(t)
	backends := setupBackends(t, reg)
	ctx := context.Background()

	cases := []qcase{
		{name: "ROW_NUMBER", src: `SELECT i.title, ROW_NUMBER() OVER (ORDER BY i.price DESC, i.title) AS n FROM Catalog.Items AS i ORDER BY n`,
			want: "apple | 1\nBanana | 2\n  pad   | 3\nРучка | 4\nApple | 5\nТетрадь | 6"},
		{name: "RANK va DENSE_RANK (teng narx)", src: `SELECT i.title, RANK() OVER (ORDER BY i.price DESC) AS r, DENSE_RANK() OVER (ORDER BY i.price DESC) AS d FROM Catalog.Items AS i ORDER BY r, i.title`,
			want: "apple | 1 | 1\nBanana | 2 | 2\n  pad   | 3 | 3\nРучка | 3 | 3\nApple | 5 | 4\nТетрадь | 6 | 5"},
		{name: "yig'ma jami (ABC) va umumiy jami", src: `SELECT i.title, SUM(i.price) OVER (ORDER BY i.price DESC) AS c, SUM(i.price) OVER () AS t FROM Catalog.Items AS i ORDER BY c, i.title`,
			want: "apple | 9999.99 | 10123.34\nBanana | 10099.99 | 10123.34\n  pad   | 10120.99 | 10123.34\nРучка | 10120.99 | 10123.34\nApple | 10123.24 | 10123.34\nТетрадь | 10123.34 | 10123.34"},
		{name: "ulush (yig'ma / jami)", src: `SELECT i.title, SUM(i.price) OVER (ORDER BY i.price DESC) / SUM(i.price) OVER () AS share FROM Catalog.Items AS i ORDER BY share, i.title`},
		{name: "PARTITION BY: SUM, COUNT, AVG", src: `SELECT i.title, SUM(i.price) OVER (PARTITION BY i.unit) AS s, COUNT(*) OVER (PARTITION BY i.unit) AS n, AVG(i.price) OVER (PARTITION BY i.unit) AS a FROM Catalog.Items AS i ORDER BY i.title`,
			want: "  pad   | 21.10 | 3 | 7.033333\nApple | 10102.24 | 3 | 3367.413333\nBanana | 10102.24 | 3 | 3367.413333\napple | 10102.24 | 3 | 3367.413333\nРучка | 21.10 | 3 | 7.033333\nТетрадь | 21.10 | 3 | 7.033333"},
		{name: "MIN/MAX decimal (matn tartibi emas)", src: `SELECT i.title, MIN(i.price) OVER (PARTITION BY i.unit) AS mn, MAX(i.price) OVER (PARTITION BY i.unit) AS mx FROM Catalog.Items AS i ORDER BY i.title`,
			want: "  pad   | 0.10 | 10.50\nApple | 2.25 | 9999.99\nBanana | 2.25 | 9999.99\napple | 2.25 | 9999.99\nРучка | 0.10 | 10.50\nТетрадь | 0.10 | 10.50"},
		{name: "LAG va LEAD (standart qiymat)", src: `SELECT i.title, LAG(i.price) OVER (ORDER BY i.price, i.title) AS p, LEAD(i.title, 1, '-') OVER (ORDER BY i.price, i.title) AS nx, LAG(i.price, 2, 0) OVER (ORDER BY i.price, i.title) AS p2 FROM Catalog.Items AS i ORDER BY i.price, i.title`,
			want: "Тетрадь | NULL | Apple | 0.00\nApple | 0.10 |   pad   | 0.00\n  pad   | 2.25 | Ручка | 0.10\nРучка | 10.50 | Banana | 2.25\nBanana | 10.50 | apple | 10.50\napple | 100.00 | - | 10.50"},
		{name: "hujjatlar: bo'lak, oldingi qiymat, tartib raqami, yig'ma (manfiy ham)", src: `SELECT e.number, LAG(e.amount) OVER (PARTITION BY e.supplier ORDER BY e.created_at) AS prev, ROW_NUMBER() OVER (PARTITION BY e.supplier ORDER BY e.created_at) AS n, SUM(e.amount) OVER (PARTITION BY e.supplier ORDER BY e.created_at) AS run FROM Document.Expense AS e ORDER BY e.number`,
			want: "XAR-2026-000001 | NULL | 1 | 1000.50\nXAR-2026-000002 | 1000.50 | 2 | 1250.75\nXAR-2026-000003 | NULL | 1 | 99.99\nXAR-2026-000004 | 99.99 | 2 | 100.00\nXAR-2026-000005 | 250.25 | 3 | 1210.75"},
		{name: "guruhlangan so'rovda oyna (guruh ulushi)", src: `SELECT i.unit.title AS u, SUM(i.price) AS s, SUM(SUM(i.price)) OVER () AS t FROM Catalog.Items AS i GROUP BY i.unit.title ORDER BY u`,
			want: "dona | 21.10 | 10123.34\nkg | 10102.24 | 10123.34"},
		{name: "ichki so'rovdagi oyna bo'yicha filtr (TOP-N)", src: `SELECT x.title FROM (SELECT i.title, ROW_NUMBER() OVER (ORDER BY i.price DESC, i.title) AS n FROM Catalog.Items AS i) AS x WHERE x.n <= 2 ORDER BY x.n`,
			want: "apple\nBanana"},
		{name: "hujjatdagi ABC misoli (docs/query_language.md)", src: `SELECT e.supplier.title AS s, SUM(e.amount) AS total, SUM(SUM(e.amount)) OVER (ORDER BY SUM(e.amount) DESC) / SUM(SUM(e.amount)) OVER () AS share_cum, ROW_NUMBER() OVER (ORDER BY SUM(e.amount) DESC) AS place FROM Document.Expense AS e GROUP BY e.supplier.title ORDER BY place`,
			want: "Alfa MChJ | 1210.75 | 0.923708 | 1\nБета ООО | 100.00 | 1.000000 | 2"},
		{name: "decimal bo'lak (10.5 va 10.50 bitta)", src: `SELECT i.title, COUNT(*) OVER (PARTITION BY i.price) AS n FROM Catalog.Items AS i ORDER BY i.title`,
			want: "  pad   | 2\nApple | 1\nBanana | 1\napple | 1\nРучка | 2\nТетрадь | 1"},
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
				body := ""
				if j := strings.Index(got, "\n"); j >= 0 {
					body = got[j+1:]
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

func TestResolve_WindowErrors(t *testing.T) {
	reg := demoReg(t)
	cases := []struct{ src, want string }{
		{`SELECT ROW_NUMBER() AS n FROM Catalog.Items AS i`, "faqat OVER"},
		{`SELECT ROW_NUMBER() OVER () AS n FROM Catalog.Items AS i`, "ORDER BY majburiy"},
		{`SELECT LAG(i.price) OVER (PARTITION BY i.unit) AS n FROM Catalog.Items AS i`, "ORDER BY majburiy"},
		{`SELECT i.title FROM Catalog.Items AS i WHERE ROW_NUMBER() OVER (ORDER BY i.price) <= 2`, "WHERE ichida"},
		{`SELECT i.unit, COUNT(*) AS n FROM Catalog.Items AS i GROUP BY i.unit HAVING ROW_NUMBER() OVER (ORDER BY i.unit) = 1`, "HAVING ichida"},
		{`SELECT i.title FROM Catalog.Items AS i ORDER BY ROW_NUMBER() OVER (ORDER BY i.price)`, "AS bilan nomlang"},
		{`SELECT SUM(ROW_NUMBER() OVER (ORDER BY i.price)) AS s FROM Catalog.Items AS i`, "ichida oyna funksiyasi"},
		{`SELECT SUM(i.price) OVER (ORDER BY ROW_NUMBER() OVER (ORDER BY i.title)) AS s FROM Catalog.Items AS i`, "ichida oyna funksiyasi"},
		{`SELECT LOWER(i.title) OVER () AS s FROM Catalog.Items AS i`, "OVER bilan ishlamaydi"},
		{`SELECT SUM(DISTINCT i.price) OVER () AS s FROM Catalog.Items AS i`, "DISTINCT"},
		{`SELECT i.unit, SUM(i.price) OVER (PARTITION BY i.title) AS s FROM Catalog.Items AS i GROUP BY i.unit`, "GROUP BY'da ham"},
		{`SELECT LAG(i.price, i.price) OVER (ORDER BY i.title) AS s FROM Catalog.Items AS i`, "literal"},
		{`SELECT ROW_NUMBER(i.title) OVER (ORDER BY i.title) AS s FROM Catalog.Items AS i`, "argumentsiz"},
		{`SELECT LAG(i.price, 1, 'x') OVER (ORDER BY i.title) AS s FROM Catalog.Items AS i`, "mos emas"},
	}
	for _, c := range cases {
		_, err := Prepare(c.src, reg)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s\n  %q xato kutilgan edi, olingan: %v", c.src, c.want, err)
		}
	}
}

// OVER/PARTITION zaxiralangan so'z emas: sxemada shu nomdagi taxallus/ustun buzilmaydi; Format barqaror.
func TestParse_WindowRoundTrip(t *testing.T) {
	srcs := []string{
		`SELECT i.title, SUM(i.price) OVER (PARTITION BY i.unit, i.title ORDER BY i.price DESC, i.title) AS s FROM Catalog.Items AS i`,
		`SELECT ROW_NUMBER() OVER (ORDER BY i.price) AS n, COUNT(*) OVER () AS c, LAG(i.price, 2, 0) OVER (ORDER BY i.title) AS p FROM Catalog.Items AS i`,
		`SELECT over.title AS partition FROM Catalog.Items AS over`,
	}
	for _, s := range srcs {
		q, err := Parse(s)
		if err != nil {
			t.Fatalf("%s: %v", s, err)
		}
		f1 := Format(q)
		q2, err := Parse(f1)
		if err != nil {
			t.Fatalf("qayta parse %s: %v", f1, err)
		}
		if f2 := Format(q2); f1 != f2 {
			t.Errorf("Format barqaror emas:\n%s\n%s", f1, f2)
		}
	}
	reg := demoReg(t)
	if _, err := Prepare(srcs[2], reg); err != nil {
		t.Errorf("over/partition nomlari: %v", err)
	}
}
