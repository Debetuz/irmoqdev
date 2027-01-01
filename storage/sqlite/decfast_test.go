package sqlite

import (
	"database/sql/driver"
	"math/rand"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage/sqlgen"
)

// decSamples - tez yölga tuşadigan va tuşmaydigan qiymatlar: boşqa şkala, int64 çegarasi, manfiy nol, ortiqça nollar.
func decSamples(r *rand.Rand) string {
	fixed := []string{"0", "0.00", "-0.00", "-0.01", "5", "-7.5", "007.25", "12.345", "9999999999999999.99", "-9999999999999999.99",
		"99999999999999999.99", "92233720368547758.07", "-92233720368547758.08", "123456789012345678901234567890.12"}
	if r.Intn(4) == 0 {
		return fixed[r.Intn(len(fixed))]
	}
	return decimal.New(r.Int63n(1_000_000_000)-500_000_000, -2).StringFixed(2)
}

// O159: yiğindi, örtaça, işora va taqqoslaşning tez yöli shopspring/decimal natijasi bilan belgisigaça bir xil.
func TestDecFuncs_FastPathExact(t *testing.T) {
	e, err := Open(filepath.Join(testutil.TempDir(t), "f.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	r := rand.New(rand.NewSource(7))
	for range 300 {
		vals := make([]string, 1+r.Intn(12))
		sum := decimal.Zero
		for i := range vals {
			vals[i] = decSamples(r)
			sum = sum.Add(decimal.RequireFromString(vals[i]))
		}
		from := " FROM (SELECT '" + strings.Join(vals, "' AS x UNION ALL SELECT '") + "' AS x)"
		x, y := decimal.RequireFromString(vals[0]), decimal.RequireFromString(vals[len(vals)-1])
		for _, c := range []struct {
			sql  string
			want any
		}{
			{"SELECT irm_dec_sum_s2(x)" + from, sum.StringFixed(2)},
			{"SELECT irm_dec_avg_s6(x)" + from, sum.DivRound(decimal.NewFromInt(int64(len(vals))), 6).StringFixed(6)},
			{"SELECT irm_dec_neg('" + vals[0] + "', 2)", x.Neg().StringFixed(2)},
			{"SELECT ('" + vals[0] + "' COLLATE IRM_DEC < '" + vals[len(vals)-1] + "') || ('" + vals[0] + "' COLLATE IRM_DEC = '" + vals[len(vals)-1] + "')",
				map[int]string{-1: "10", 0: "01", 1: "00"}[x.Cmp(y)]},
		} {
			var got string
			if err := e.db.QueryRow(c.sql).Scan(&got); err != nil || got != c.want {
				t.Fatalf("%s = %q (%v), kutilgani %q", c.sql, got, err, c.want)
			}
		}
	}
	// int64 toşsa yiğindi aniq yölga ötadi.
	a := &decAgg{kind: aggSum, scale: 2}
	for range 100_000 {
		if err := a.Step(nil, []driver.Value{"9999999999999999.99"}); err != nil {
			t.Fatal(err)
		}
	}
	if v, _ := a.WindowValue(nil); v != "999999999999999999000.00" {
		t.Fatalf("katta yiğindi: %v", v)
	}
}

// Yiğindi har qatorda xotira olmaydi: million qatorli registrda SUM ning vaqti asosan şunga ketar edi. Vaqt ölçanmaydi.
func TestDecFuncs_SumNoAllocs(t *testing.T) {
	a, row := &decAgg{kind: aggSum, scale: 2}, []driver.Value{"12345.67"}
	if n := testing.AllocsPerRun(1000, func() { _ = a.Step(nil, row) }); n != 0 {
		t.Errorf("har qatorda %v marta xotira olindi", n)
	}
}

// Sörovga bitta jami kerak bölsa qoldiq ölçovlar böyiça guruhlanmaydi va boşqa resurs hisoblanmaydi.
func TestVirtual_OnlyNeeded(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{"registers/batches.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Batches\ntype: balance\nlock_order: [store, lot]\ndimensions:\n" +
		"  - {name: store, type: string, length: 10}\n  - {name: lot, type: string, length: 10}\n" +
		"resources:\n  - {name: qty, type: decimal, precision: 15, scale: 3}\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n")}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	for src, c := range map[string]struct{ has, hasNot []string }{
		"SELECT SUM(b.amount_balance) AS s FROM Register.Batches.Balance(NULL) AS b":                                          {nil, []string{"qty", "GROUP BY"}},
		"SELECT b.lot AS l, SUM(b.amount_balance) AS s FROM Register.Batches.Balance(NULL) AS b GROUP BY b.lot":               {[]string{`GROUP BY "lot"`}, []string{"qty", "store"}},
		"SELECT COUNT(*) AS n FROM Register.Batches.Balance(NULL) AS b":                                                       {[]string{`GROUP BY "store", "lot"`}, []string{"amount"}},
		"SELECT SUM(b.amount_balance) AS s FROM Register.Batches.Balance(NULL) AS b WHERE b.qty_balance > 0":                  {[]string{`GROUP BY "store", "lot"`, "qty"}, nil},
		"SELECT b.store AS k, b.lot AS l, b.qty_balance AS q, b.amount_balance AS a FROM Register.Batches.Balance(NULL) AS b": {[]string{`GROUP BY "store", "lot"`, "qty", "amount"}, nil},
	} {
		plan, err := query.Prepare(src, reg)
		if err != nil {
			t.Fatal(err)
		}
		q, err := sqlgen.Generate(plan, sqliteDialect{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range c.has {
			if !strings.Contains(q.SQL, s) {
				t.Errorf("%s: SQL'da %q yöq:\n%s", src, s, q.SQL)
			}
		}
		for _, s := range c.hasNot {
			if strings.Contains(q.SQL, s) {
				t.Errorf("%s: SQL'da ortiqça %q:\n%s", src, s, q.SQL)
			}
		}
	}
}
