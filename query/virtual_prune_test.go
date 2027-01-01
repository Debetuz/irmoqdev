package query

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// O159: sqlgen virtual jadvalning sörovga kerak bölmagan resurs va ölçovlarini hisoblamaydi. Natija özgarmasligi şart: har sörov şu
// jadvalning töliq nusxasi (hamma ustunini tanlagan içki sörov) ustidagi natijasi bilan soliştiriladi.
func TestExec_VirtualTables_Pruned(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(infoSchemaItems)},
		"registers/batches.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Batches\ntype: balance\nlock_order: [item, store, lot]\ntotals: {enabled: true}\ndimensions:\n" +
			"  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: store, type: string, length: 10}\n  - {name: lot, type: string, length: 10}\n" +
			"resources:\n  - {name: qty, type: decimal, precision: 15, scale: 3}\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n")},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	var recs []storage.Record
	item := func(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-0000000000a%d", n) }
	for n := range 3 {
		recs = append(recs, storage.Record{Table: postgres.CatalogTable("Items"), ID: item(n), Fields: map[string]any{"title": "T" + string(rune('A'+n))}})
	}
	rnd := rand.New(rand.NewSource(1))
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 120 {
		recs = append(recs, storage.Record{Table: postgres.RegisterTable("Batches"), ID: fmt.Sprintf("00000000-0000-4000-8000-%012d", 1000+i), Fields: map[string]any{
			"recorder_id": fmt.Sprintf("00000000-0000-4000-8000-%012d", 5000+i), "recorder_type": "Receipt", "line_no": int64(1),
			"period": start.Add(time.Duration(i*18) * time.Hour), "movement_kind": []string{"receipt", "receipt", "expense"}[rnd.Intn(3)], "item": item(rnd.Intn(3)),
			"store": fmt.Sprint("s", rnd.Intn(2)), "lot": fmt.Sprint("l", rnd.Intn(4)),
			"qty": fmt.Sprintf("%d.%03d", rnd.Intn(90), rnd.Intn(1000)), "amount": fmt.Sprintf("%d.%02d", rnd.Intn(9000), rnd.Intn(100)),
		}})
	}
	backends := setupVirtual(t, reg, recs)
	dates := map[string]string{"D": "2026-02-20T05:00:00Z", "E": "2026-03-15T00:00:00Z"}

	sources := []struct{ table, suffix, extra string }{
		{"Balance(NULL)", "balance", ""},
		{"Balance(&D)", "balance", ""},
		{"Turnover(&D, &E)", "turnover", ""},
		{"Turnover(&D, &E, month)", "receipt", "period"},
		{"BalanceAndTurnover(&D, &E)", "closing", ""},
		{"BalanceAndTurnover(&D, &E, month)", "closing", "period"},
	}
	for _, src := range sources {
		cols := "x.item AS item, x.store AS store, x.lot AS lot, x.qty_" + src.suffix + " AS q, x.amount_" + src.suffix + " AS a"
		if src.extra != "" {
			cols += ", x.period AS period"
		}
		direct := "Register.Batches." + src.table + " AS b"
		full := "(SELECT " + cols + " FROM Register.Batches." + src.table + " AS x) AS b"
		queries := []string{
			`SELECT COALESCE(SUM(b.A), 0) AS s FROM $B`,
			`SELECT SUM(b.Q) AS q, SUM(b.A) AS a FROM $B`,
			`SELECT SUM(b.Q) AS q, COUNT(*) AS n FROM $B`,
			`SELECT COUNT(*) AS n FROM $B`,
			`SELECT COUNT(DISTINCT b.lot) AS n FROM $B`,
			`SELECT MAX(b.A) AS m, MIN(b.Q) AS n, AVG(b.A) AS v FROM $B`,
			`SELECT SUM(b.A) AS s FROM $B WHERE b.Q > 20`,
			`SELECT SUM(b.A) AS s FROM $B WHERE b.store = 's1'`,
			`SELECT SUM(b.A * 2) AS s FROM $B`,
			`SELECT SUM(CASE WHEN b.A > 1000 THEN b.A ELSE 0 END) AS s FROM $B`,
			`SELECT b.store AS k, SUM(b.A) AS s FROM $B GROUP BY b.store ORDER BY k`,
			`SELECT b.store AS k, SUM(b.A) AS s FROM $B GROUP BY b.store HAVING SUM(b.Q) > 50 ORDER BY s DESC, k`,
			`SELECT b.store AS k FROM $B GROUP BY b.store ORDER BY SUM(b.Q)`,
			`SELECT DISTINCT b.lot AS k FROM $B ORDER BY k`,
			`SELECT b.A AS a FROM $B ORDER BY b.A, b.Q`,
			`SELECT i.title AS t, SUM(b.A) AS s FROM $B JOIN Catalog.Items AS i ON b.item = i.id GROUP BY i.title ORDER BY t`,
			`SELECT i.title AS t, SUM(b.Q) AS s FROM Catalog.Items AS i LEFT JOIN $B ON b.item = i.id AND b.store = 's0' GROUP BY i.title ORDER BY t`,
			`SELECT SUM(b.A) AS s, SUM(c.amount_balance) AS c FROM $B JOIN Register.Batches.Balance(NULL) AS c ON b.item = c.item`,
			`SELECT SUM(b.A) AS s FROM $B WHERE b.item IN (SELECT i.id FROM Catalog.Items AS i WHERE i.title <> 'TA')`,
			`SELECT SUM(b.A) AS s FROM $B WHERE EXISTS (SELECT i.id FROM Catalog.Items AS i WHERE i.id = b.item AND b.lot = 'l1')`,
			`SELECT b.lot AS k, SUM(b.A) AS s, SUM(SUM(b.A)) OVER (ORDER BY b.lot) AS r FROM $B GROUP BY b.lot ORDER BY k`,
			`SELECT SUM(b.A) AS s FROM $B UNION ALL SELECT SUM(b.Q) AS s FROM $B ORDER BY s`,
		}
		if src.extra != "" {
			queries = append(queries, `SELECT b.period AS p, SUM(b.A) AS s FROM $B GROUP BY b.period ORDER BY p`)
		}
		for _, q := range queries {
			fill := func(table, a, qty string) string {
				return strings.NewReplacer("$B", table, "b.A", "b."+a, "b.Q", "b."+qty).Replace(q)
			}
			var got [2]string
			for i, text := range []string{fill(direct, "amount_"+src.suffix, "qty_"+src.suffix), fill(full, "a", "q")} {
				plan, err := Prepare(text, reg)
				if err != nil {
					t.Fatalf("%s: %v", text, err)
				}
				args := map[string]any{}
				for _, p := range plan.Params {
					args[p.Name] = dates[p.Name]
				}
				for _, b := range backends {
					res, err := b.eng.RunQuery(t.Context(), plan, args, storage.QueryOptions{})
					if err != nil {
						t.Fatalf("[%s] %s: %v", b.name, text, err)
					}
					_, rows, _ := strings.Cut(dumpRows(res), "\n")
					if got[i] == "" {
						got[i] = rows
					} else if got[i] != rows {
						t.Errorf("[%s] %s: %s bilan farq qiladi\n%s\n---\n%s", b.name, text, backends[0].name, rows, got[i])
					}
				}
			}
			if got[0] != got[1] || got[0] == "" {
				t.Errorf("%s (%s): natija töliq jadvaldagidan farq qiladi\n%s\n--- töliq\n%s", q, src.table, got[0], got[1])
			}
		}
	}
}
