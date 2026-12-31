package query

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Virtual jadvallar (4-bosqich) HAQIQIY bazalarda: har backend IKKI Engine bilan — jamlanma yoqilgan (totals yo'li) va yoqilmagan
// ("lyotda" yo'li). Hammasi bir xil natija berishi shart, va natijalar MAVJUD generatorlar (ListBalances, ListRegisterTurnover,
// SliceLast) bilan mos bo'lishi shart — qoldiq ta'rifi bitta.

type vBackend struct {
	name string
	eng  storage.Engine
}

// setupVirtual — sxemani ikkala backend'ga qo'llaydi, recs'ni JAMLANMA YOQILGAN Engine orqali yozadi (jamlanma jadvali yuritiladi),
// so'ng har backend uchun ikkita Engine qaytaradi: jamlanma bilan va jamlanmasiz.
func setupVirtual(t *testing.T, reg *metadata.SchemaRegistry, recs []storage.Record) []vBackend {
	t.Helper()
	ctx := context.Background()
	var out []vBackend

	path := filepath.Join(testutil.TempDir(t), "v.db")
	sqSeed, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqSeed.Close() })
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlite.ApplyDDL(ctx, sqSeed.DB(), ddl.Statements()); err != nil {
		t.Fatalf("sqlite DDL: %v", err)
	}
	if err := sqlite.SeedAllChartsOfAccounts(ctx, sqSeed.DB(), reg); err != nil {
		t.Fatal(err)
	}
	if err := sqSeed.ConfigureTotals(reg); err != nil {
		t.Fatal(err)
	}
	for _, r := range recs {
		if err := sqSeed.Insert(ctx, r); err != nil {
			t.Fatalf("sqlite seed %s: %v", r.Table, err)
		}
	}
	sqPlain, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqPlain.Close() })
	out = append(out, vBackend{"sqlite", sqPlain}, vBackend{"sqlite+totals", sqSeed})

	if dsn := os.Getenv("IRMOQ_TEST_DATABASE_URL"); dsn != "" {
		db, err := sql.Open("postgres", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		if _, err := db.ExecContext(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
			t.Fatal(err)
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
		pgT := postgres.NewEngine(db)
		pgT.ConfigureTotals(reg)
		for _, r := range recs {
			if err := pgT.Insert(ctx, r); err != nil {
				t.Fatalf("pg seed %s: %v", r.Table, err)
			}
		}
		out = append(out, vBackend{"postgres", postgres.NewEngine(db)}, vBackend{"postgres+totals", pgT})
	}
	return out
}

func stockMovements() []storage.Record {
	ts := func(s string) time.Time {
		tm, err := time.Parse(time.RFC3339, s)
		if err != nil {
			panic(err)
		}
		return tm
	}
	rows := []struct {
		item          int
		kind, qty, at string
	}{
		{1, "receipt", "10.000", "2026-01-01T00:00:00Z"},
		{1, "expense", "3.500", "2026-01-05T00:00:00Z"},
		{2, "receipt", "0.250", "2026-01-02T00:00:00Z"},
		{3, "receipt", "7.125", "2026-02-02T00:00:00Z"},
		{1, "receipt", "2.000", "2026-03-15T00:00:00Z"},
		{1, "expense", "1.000", "2026-03-20T12:00:00Z"},
	}
	var recs []storage.Record
	for i, m := range rows {
		recs = append(recs, storage.Record{Table: postgres.RegisterTable("Stock"), ID: fmt.Sprintf("00000000-0000-4000-8000-0000000003%02d", i+1), Fields: map[string]any{
			"recorder_id": fmt.Sprintf("00000000-0000-4000-8000-0000000004%02d", i+1), "recorder_type": "Receipt", "line_no": int64(1),
			"period": ts(m.at), "movement_kind": m.kind, "item": itemID(m.item), "quantity": m.qty,
		}})
	}
	return recs
}

func demoSeedWithStock(reg *metadata.SchemaRegistry) []storage.Record {
	var recs []storage.Record
	for _, r := range seedRows(reg) {
		if r.Table != postgres.RegisterTable("Stock") {
			recs = append(recs, r)
		}
	}
	return append(recs, stockMovements()...)
}

func runCases(t *testing.T, reg *metadata.SchemaRegistry, backends []vBackend, cases []qcase) {
	t.Helper()
	ctx := context.Background()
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
				if i := strings.Index(got, "\n"); i >= 0 {
					body = got[i+1:]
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

func TestExec_VirtualTables_Register(t *testing.T) {
	reg := demoReg(t)
	backends := setupVirtual(t, reg, demoSeedWithStock(reg))

	bal := `SELECT i.title AS t, b.quantity_balance AS q FROM Register.Stock.Balance(&AsOf) AS b JOIN Catalog.Items AS i ON b.item = i.id ORDER BY t`
	turn := `SELECT i.title AS t, r.quantity_receipt AS rc, r.quantity_expense AS ex, r.quantity_turnover AS tn FROM Register.Stock.Turnover(&From, &To) AS r JOIN Catalog.Items AS i ON r.item = i.id ORDER BY t`
	cases := []qcase{
		{name: "qoldiq 31.01", src: bal, args: map[string]any{"AsOf": "2026-01-31T23:59:59Z"}, want: "Ручка | 6.500\nТетрадь | 0.250"},
		{name: "qoldiq 15.02", src: bal, args: map[string]any{"AsOf": "2026-02-15T00:00:00Z"}, want: "apple | 7.125\nРучка | 6.500\nТетрадь | 0.250"},
		{name: "qoldiq aynan harakat lahzasida (<=)", src: bal, args: map[string]any{"AsOf": "2026-03-15T00:00:00Z"}, want: "apple | 7.125\nРучка | 8.500\nТетрадь | 0.250"},
		{name: "qoldiq oy oxirida", src: bal, args: map[string]any{"AsOf": "2026-03-31T23:59:59Z"}, want: "apple | 7.125\nРучка | 7.500\nТетрадь | 0.250"},
		{name: "qoldiq NULL parametr", src: bal, args: map[string]any{"AsOf": nil}, want: "apple | 7.125\nРучка | 7.500\nТетрадь | 0.250"},
		{name: "qoldiq NULL literal", src: `SELECT i.title AS t, b.quantity_balance AS q FROM Register.Stock.Balance(NULL) AS b JOIN Catalog.Items AS i ON b.item = i.id ORDER BY t`,
			want: "apple | 7.125\nРучка | 7.500\nТетрадь | 0.250"},
		{name: "qoldiq bo'sh davr", src: bal, args: map[string]any{"AsOf": "2025-01-01T00:00:00Z"}, want: ""},
		{name: "qoldiq sharti (tenglik)", src: `SELECT b.quantity_balance AS q FROM Register.Stock.Balance(&AsOf, item = &Item) AS b`,
			args: map[string]any{"AsOf": "2026-03-31T23:59:59Z", "Item": itemID(1)}, want: "7.500"},
		{name: "qoldiq sharti (IN, OR)", src: `SELECT COUNT(*) AS n FROM Register.Stock.Balance(&AsOf, item IN (&A, &B) OR item = &A) AS b`,
			args: map[string]any{"AsOf": "2026-03-31T23:59:59Z", "A": itemID(1), "B": itemID(2)}, want: "2"},
		{name: "qoldiq ustida agregat va filtr", src: `SELECT SUM(b.quantity_balance) AS s, COUNT(*) AS n FROM Register.Stock.Balance(&AsOf) AS b WHERE b.quantity_balance > 1`,
			args: map[string]any{"AsOf": "2026-03-31T23:59:59Z"}, want: "14.625 | 2"},
		{name: "aylanma yanvar", src: turn, args: map[string]any{"From": "2026-01-01T00:00:00Z", "To": "2026-01-31T23:59:59Z"},
			want: "Ручка | 10.000 | 3.500 | 6.500\nТетрадь | 0.250 | 0.000 | 0.250"},
		{name: "aylanma NULL, NULL (hammasi)", src: `SELECT r.quantity_receipt AS rc, r.quantity_expense AS ex, r.quantity_turnover AS tn FROM Register.Stock.Turnover(NULL, NULL, item = &Item) AS r`,
			args: map[string]any{"Item": itemID(1)}, want: "12.000 | 4.500 | 7.500"},
		{name: "aylanma oy bo'yicha", src: `SELECT r.period AS p, i.title AS t, r.quantity_receipt AS rc, r.quantity_expense AS ex, r.quantity_turnover AS tn FROM Register.Stock.Turnover(&From, &To, month) AS r JOIN Catalog.Items AS i ON r.item = i.id ORDER BY p, t`,
			args: map[string]any{"From": "2026-01-01T00:00:00Z", "To": "2026-03-31T23:59:59Z"},
			want: "2026-01 | Ручка | 10.000 | 3.500 | 6.500\n2026-01 | Тетрадь | 0.250 | 0.000 | 0.250\n2026-02 | apple | 7.125 | 0.000 | 7.125\n2026-03 | Ручка | 2.000 | 1.000 | 1.000"},
		{name: "aylanma kun bo'yicha, jami", src: `SELECT r.period AS p, SUM(r.quantity_turnover) AS s FROM Register.Stock.Turnover(&From, &To, day) AS r GROUP BY r.period ORDER BY p`,
			args: map[string]any{"From": "2026-03-01T00:00:00Z", "To": "2026-03-31T23:59:59Z"}, want: "2026-03-15 | 2.000\n2026-03-20 | -1.000"},
		{name: "virtual jadval ichki so'rovda", src: `SELECT x.t FROM (SELECT i.title AS t, b.quantity_balance AS q FROM Register.Stock.Balance(&AsOf) AS b JOIN Catalog.Items AS i ON b.item = i.id) AS x WHERE x.q > 7 ORDER BY x.t`,
			args: map[string]any{"AsOf": "2026-03-31T23:59:59Z"}, want: "apple\nРучка"},
	}
	runCases(t, reg, backends, cases)

	// Mavjud generatorlar bilan bir xil ta'rif: ListBalances / ListRegisterTurnover.
	ctx := context.Background()
	balQ, err := Prepare(`SELECT b.item AS i, b.quantity_balance AS q FROM Register.Stock.Balance(&AsOf) AS b`, reg)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []string{"2026-01-01T00:00:00Z", "2026-01-05T00:00:00Z", "2026-01-31T23:59:59.999999999Z", "2026-02-02T00:00:00Z", "2026-03-15T00:00:00Z", "2026-03-20T12:00:00Z", "2026-04-01T00:00:00Z"} {
		tm, _ := time.Parse(time.RFC3339Nano, at)
		for _, b := range backends {
			want, err := b.eng.ListBalances(ctx, storage.ListBalancesQuery{Register: "Stock", Dimensions: []string{"item"}, Resources: []string{"quantity"}, AsOf: &tm})
			if err != nil {
				t.Fatalf("[%s] ListBalances: %v", b.name, err)
			}
			res, err := b.eng.RunQuery(ctx, balQ, map[string]any{"AsOf": tm}, storage.QueryOptions{})
			if err != nil {
				t.Fatalf("[%s] RunQuery: %v", b.name, err)
			}
			wantM := map[string]decimal.Decimal{}
			for _, r := range want {
				wantM[fmt.Sprint(r.Dims["item"])] = decimal.RequireFromString(r.Resources["quantity"])
			}
			gotM := map[string]decimal.Decimal{}
			for _, r := range res.Rows {
				gotM[fmt.Sprint(r[0])] = decimal.RequireFromString(r[1].(string))
			}
			if len(wantM) != len(gotM) {
				t.Errorf("[%s] AsOf=%s: kalitlar soni %d (so'rov) va %d (ListBalances)", b.name, at, len(gotM), len(wantM))
			}
			for k, w := range wantM {
				if g, ok := gotM[k]; !ok || !g.Equal(w) {
					t.Errorf("[%s] AsOf=%s: %s qoldig'i %v (so'rov), %s (ListBalances)", b.name, at, k, gotM[k], w)
				}
			}
		}
	}

	turnQ, err := Prepare(`SELECT r.item AS i, r.quantity_receipt AS rc, r.quantity_expense AS ex FROM Register.Stock.Turnover(&From, &To) AS r`, reg)
	if err != nil {
		t.Fatal(err)
	}
	from, _ := time.Parse(time.RFC3339, "2026-01-05T00:00:00Z")
	to, _ := time.Parse(time.RFC3339, "2026-03-15T00:00:00Z")
	for _, b := range backends {
		want, err := b.eng.ListRegisterTurnover(ctx, storage.RegisterTurnoverQuery{Register: "Stock", Dimensions: []string{"item"}, Resources: []string{"quantity"}, From: &from, To: &to})
		if err != nil {
			t.Fatalf("[%s] ListRegisterTurnover: %v", b.name, err)
		}
		res, err := b.eng.RunQuery(ctx, turnQ, map[string]any{"From": from, "To": to}, storage.QueryOptions{})
		if err != nil {
			t.Fatalf("[%s] RunQuery: %v", b.name, err)
		}
		wantM := map[string][2]decimal.Decimal{}
		for _, r := range want {
			if decimal.RequireFromString(r.Receipt["quantity"]).IsZero() && decimal.RequireFromString(r.Expense["quantity"]).IsZero() {
				continue // davrda harakati yo'q kalitlar (faqat boshlang'ich qoldiqli) virtual jadvalda chiqmaydi
			}
			wantM[fmt.Sprint(r.Dims["item"])] = [2]decimal.Decimal{decimal.RequireFromString(r.Receipt["quantity"]), decimal.RequireFromString(r.Expense["quantity"])}
		}
		if len(res.Rows) != len(wantM) {
			t.Errorf("[%s] aylanma: qatorlar %d (so'rov), %d (ListRegisterTurnover)", b.name, len(res.Rows), len(wantM))
		}
		for _, r := range res.Rows {
			w, ok := wantM[fmt.Sprint(r[0])]
			if !ok || !decimal.RequireFromString(r[1].(string)).Equal(w[0]) || !decimal.RequireFromString(r[2].(string)).Equal(w[1]) {
				t.Errorf("[%s] aylanma %v: %v, kutilgan %v", b.name, r, r, w)
			}
		}
	}
}

const infoSchemaItems = "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n"

func infoSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(infoSchemaItems)},
		"information_registers/prices.yaml": &fstest.MapFile{Data: []byte("kind: information_register\nname: Prices\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
			"  - name: shop\n    type: string\n    length: 10\nfields:\n  - name: price\n    type: decimal\n    precision: 18\n    scale: 2\n")},
		"information_registers/default.yaml": &fstest.MapFile{Data: []byte("kind: information_register\nname: Default\nperiodic: false\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\nfields:\n  - name: note\n    type: string\n    length: 10\n")},
		"registers/sales.yaml":               &fstest.MapFile{Data: []byte("kind: register\nname: Sales\ntype: turnover\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\nresources:\n  - name: amount\n    type: decimal\n    precision: 18\n    scale: 2\n")},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

func TestExec_VirtualTables_SliceLast(t *testing.T) {
	reg := infoSchema(t)
	ts := func(s string) time.Time {
		tm, _ := time.Parse(time.RFC3339, s)
		return tm
	}
	a, b := "00000000-0000-4000-8000-0000000000a1", "00000000-0000-4000-8000-0000000000a2"
	recs := []storage.Record{
		{Table: postgres.CatalogTable("Items"), ID: a, Fields: map[string]any{"title": "A"}},
		{Table: postgres.CatalogTable("Items"), ID: b, Fields: map[string]any{"title": "B"}},
	}
	for _, p := range []struct {
		item, shop, at, price string
	}{{a, "s1", "2026-01-01T00:00:00Z", "10.00"}, {a, "s1", "2026-01-10T00:00:00Z", "12.50"}, {a, "s2", "2026-01-03T00:00:00Z", "9.99"}, {b, "s1", "2026-01-05T00:00:00Z", "7.00"}} {
		recs = append(recs, storage.Record{Table: postgres.InfoRegisterTable("Prices"), Fields: map[string]any{"item": p.item, "shop": p.shop, "period": ts(p.at), "price": p.price}})
	}
	backends := setupVirtual(t, reg, recs)

	q := `SELECT i.title AS t, p.shop AS s, p.price AS pr FROM InfoRegister.Prices.SliceLast(&AsOf) AS p JOIN Catalog.Items AS i ON p.item = i.id ORDER BY t, s`
	cases := []qcase{
		{name: "10.01 holati", src: q, args: map[string]any{"AsOf": "2026-01-07T00:00:00Z"}, want: "A | s1 | 10.00\nA | s2 | 9.99\nB | s1 | 7.00"},
		{name: "aynan davr lahzasi (<=)", src: q, args: map[string]any{"AsOf": "2026-01-10T00:00:00Z"}, want: "A | s1 | 12.50\nA | s2 | 9.99\nB | s1 | 7.00"},
		{name: "NULL — eng so'nggi", src: q, args: map[string]any{"AsOf": nil}, want: "A | s1 | 12.50\nA | s2 | 9.99\nB | s1 | 7.00"},
		{name: "birinchi yozuvdan oldin", src: q, args: map[string]any{"AsOf": "2025-12-31T00:00:00Z"}, want: ""},
		{name: "sharti (o'lchov va maydon)", src: `SELECT p.price AS pr FROM InfoRegister.Prices.SliceLast(&AsOf, item = &I AND shop = 's1' AND price > 5) AS p`,
			args: map[string]any{"AsOf": "2026-01-07T00:00:00Z", "I": a}, want: "10.00"},
		{name: "içki sörov, ikki ölçovli jadval", src: `SELECT p.price AS pr FROM &Rows(item Catalog.Items, shop string) AS r JOIN InfoRegister.Prices.SliceLast(&AsOf, item IN (SELECT x.item FROM &Rows(item Catalog.Items, shop string) AS x)) AS p ON p.item = r.item AND p.shop = r.shop ORDER BY pr`,
			args: map[string]any{"AsOf": nil, "Rows": []any{row("item", a, "shop", "s2"), row("item", b, "shop", "s1"), row("item", b, "shop", "s2")}}, want: "7.00\n9.99"},
		{name: "noperiodik registr oddiy jadval", src: `SELECT COUNT(*) AS n FROM InfoRegister.Default AS d`, want: "0"},
	}
	runCases(t, reg, backends, cases)

	// SliceLast bilan mavjud generator (Engine.SliceLast) bir xil.
	ctx := context.Background()
	tm := ts("2026-01-07T00:00:00Z")
	pq, err := Prepare(`SELECT p.item AS i, p.shop AS s, p.price AS pr FROM InfoRegister.Prices.SliceLast(&AsOf) AS p`, reg)
	if err != nil {
		t.Fatal(err)
	}
	for _, be := range backends {
		want, err := be.eng.SliceLast(ctx, storage.SliceLastQuery{Register: "Prices", Dimensions: []string{"item", "shop"}, AsOf: &tm})
		if err != nil {
			t.Fatalf("[%s] SliceLast: %v", be.name, err)
		}
		res, err := be.eng.RunQuery(ctx, pq, map[string]any{"AsOf": tm}, storage.QueryOptions{})
		if err != nil {
			t.Fatalf("[%s] RunQuery: %v", be.name, err)
		}
		if len(res.Rows) != len(want) {
			t.Errorf("[%s] SliceLast qatorlari %d (so'rov), %d (Engine.SliceLast)", be.name, len(res.Rows), len(want))
		}
	}
}

func TestResolve_VirtualErrors(t *testing.T) {
	reg := infoSchema(t)
	cases := []struct{ src, msg string }{
		{`SELECT b.item FROM Register.Sales.Balance(&A) AS b`, "faqat balance turidagi registr uchun"},
		{`SELECT p.price FROM InfoRegister.Default.SliceLast(&A) AS p`, "noperiodik"},
		{`SELECT p.price FROM InfoRegister.Prices.SliceLast AS p`, "qavs bilan"},
		{`SELECT p.price FROM InfoRegister.Prices.SliceLast() AS p`, "sana (&Param yoki NULL) argumenti kerak"},
		{`SELECT p.price FROM InfoRegister.Prices.SliceLast('2026-01-01') AS p`, "&Param yoki NULL bo'lishi kerak"},
		{`SELECT p.price FROM InfoRegister.Prices.SliceLast(&A, price > 1, 2) AS p`, "ortiqcha argument"},
		{`SELECT p.price FROM InfoRegister.Prices.SliceLast(&A, nomalum = 1) AS p`, "topilmadi"},
		{`SELECT p.price FROM InfoRegister.Prices.SliceLast(&A, item.title = 'x') AS p`, "havola"},
		{`SELECT p.price FROM InfoRegister.Prices.SliceLast(&A, EXISTS (SELECT i.id FROM Catalog.Items AS i WHERE i.id = item)) AS p`, "topilmadi"},
		{`SELECT p.price FROM InfoRegister.Prices.SliceLast(&A, SUM(price) > 1) AS p`, "agregat"},
		{`SELECT p.price FROM InfoRegister.Prices.SliceLast(&A, price) AS p`, "mantiqiy ifoda"},
		{`SELECT p.price FROM InfoRegister.Prices.Nomalum(&A) AS p`, "noma'lum virtual jadval"},
	}
	for _, c := range cases {
		_, err := Prepare(c.src, reg)
		if err == nil || !strings.Contains(err.Error(), c.msg) {
			t.Errorf("%s:\n  xato %v, %q kutilgan", c.src, err, c.msg)
		}
	}
	// Balance: shartda resurs bo'lishi mumkin emas (faqat o'lchovlar).
	dreg := demoReg(t)
	if _, err := Prepare(`SELECT b.item FROM Register.Stock.Balance(&A, quantity > 0) AS b`, dreg); err == nil || !strings.Contains(err.Error(), "topilmadi") {
		t.Errorf("shartda resurs: %v", err)
	}
	// To'g'ri yozuvlar reja beradi va turlari to'g'ri: sana parametri timestamp.
	pq, err := Prepare(`SELECT b.item, b.quantity_balance FROM Register.Stock.Balance(&AsOf, item = &X) AS b`, dreg)
	if err != nil {
		t.Fatal(err)
	}
	if len(pq.Params) != 2 || pq.Params[0].Type.Kind != storage.ValTimestamp || pq.Params[1].Type.Kind != storage.ValUUID {
		t.Errorf("parametr turlari: %+v", pq.Params)
	}
	if got := pq.Columns[1].Type.String(); got != "decimal(28,3)" {
		t.Errorf("quantity_balance turi %s", got)
	}
	if !strings.Contains(pq.Dump(), "virtual:register_balance:Stock(") {
		t.Errorf("dump: %s", pq.Dump())
	}
}

// Register.X.BalanceAndTurnover (2026-09-24, 1C "ОстаткиИОбороты"): natija MAVJUD
// generator (ListRegisterTurnover) bilan bir xil bo'lishi shart — ta'rif bitta.
func TestExec_VirtualTables_BalanceAndTurnover(t *testing.T) {
	reg := demoReg(t)
	backends := setupVirtual(t, reg, demoSeedWithStock(reg))
	ctx := context.Background()

	q, err := Prepare(`SELECT r.item AS i, r.quantity_opening AS op, r.quantity_receipt AS rc,
	                          r.quantity_expense AS ex, r.quantity_closing AS cl
	                   FROM Register.Stock.BalanceAndTurnover(&From, &To) AS r ORDER BY i`, reg)
	if err != nil {
		t.Fatal(err)
	}
	for _, span := range [][2]string{
		{"2026-01-05T00:00:00Z", "2026-03-15T00:00:00Z"},
		{"2026-02-01T00:00:00Z", "2026-02-28T23:59:59Z"},
		{"2026-01-01T00:00:00Z", "2026-12-31T00:00:00Z"},
	} {
		from, _ := time.Parse(time.RFC3339, span[0])
		to, _ := time.Parse(time.RFC3339, span[1])
		for _, b := range backends {
			want, err := b.eng.ListRegisterTurnover(ctx, storage.RegisterTurnoverQuery{
				Register: "Stock", Dimensions: []string{"item"}, Resources: []string{"quantity"}, From: &from, To: &to})
			if err != nil {
				t.Fatalf("[%s] ListRegisterTurnover: %v", b.name, err)
			}
			res, err := b.eng.RunQuery(ctx, q, map[string]any{"From": from, "To": to}, storage.QueryOptions{})
			if err != nil {
				t.Fatalf("[%s] RunQuery: %v", b.name, err)
			}
			type row struct{ op, rc, ex, cl decimal.Decimal }
			wantM := map[string]row{}
			for _, r := range want {
				d := func(m map[string]string) decimal.Decimal { return decimal.RequireFromString(m["quantity"]) }
				w := row{d(r.Opening), d(r.Receipt), d(r.Expense), d(r.Closing)}
				// Virtual jadval faqat manbada QATORI bor kalitlarni beradi (HAVING COUNT(*) > 0):
				// hamma ko'rsatkichi nol bo'lgan kalit ikkala yo'lda ham ma'nosiz.
				if w.op.IsZero() && w.rc.IsZero() && w.ex.IsZero() && w.cl.IsZero() {
					continue
				}
				wantM[fmt.Sprint(r.Dims["item"])] = w
			}
			if len(res.Rows) != len(wantM) {
				t.Errorf("[%s] %s..%s: qatorlar %d (so'rov), %d (ListRegisterTurnover)", b.name, span[0], span[1], len(res.Rows), len(wantM))
			}
			for _, r := range res.Rows {
				w, ok := wantM[fmt.Sprint(r[0])]
				if !ok {
					t.Errorf("[%s] kutilmagan kalit %v", b.name, r[0])
					continue
				}
				got := []decimal.Decimal{
					decimal.RequireFromString(r[1].(string)), decimal.RequireFromString(r[2].(string)),
					decimal.RequireFromString(r[3].(string)), decimal.RequireFromString(r[4].(string)),
				}
				if !got[0].Equal(w.op) || !got[1].Equal(w.rc) || !got[2].Equal(w.ex) || !got[3].Equal(w.cl) {
					t.Errorf("[%s] %s..%s %v: %v, kutilgan {%s %s %s %s}", b.name, span[0], span[1], r[0], got, w.op, w.rc, w.ex, w.cl)
				}
			}
		}
	}

	// From berilmasa — boshlang'ich nol; To berilmasa — yuqori chegara yo'q.
	q2, err := Prepare(`SELECT r.quantity_opening AS op, r.quantity_closing AS cl FROM Register.Stock.BalanceAndTurnover(NULL, NULL) AS r WHERE r.item = &It`, reg)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range backends {
		bal, err := b.eng.ListBalances(ctx, storage.ListBalancesQuery{Register: "Stock", Dimensions: []string{"item"}, Resources: []string{"quantity"}})
		if err != nil {
			t.Fatalf("[%s] ListBalances: %v", b.name, err)
		}
		item := fmt.Sprint(bal[0].Dims["item"])
		res, err := b.eng.RunQuery(ctx, q2, map[string]any{"It": item}, storage.QueryOptions{})
		if err != nil {
			t.Fatalf("[%s] RunQuery: %v", b.name, err)
		}
		if len(res.Rows) != 1 {
			t.Fatalf("[%s] bitta qator kutilgandi: %v", b.name, res.Rows)
		}
		op := decimal.RequireFromString(res.Rows[0][0].(string))
		cl := decimal.RequireFromString(res.Rows[0][1].(string))
		if !op.IsZero() {
			t.Errorf("[%s] From'siz boshlang'ich nol bo'lishi kerak: %s", b.name, op)
		}
		if !cl.Equal(decimal.RequireFromString(bal[0].Resources["quantity"])) {
			t.Errorf("[%s] oxirgi qoldiq ListBalances bilan mos emas: %s != %s", b.name, cl, bal[0].Resources["quantity"])
		}
	}
}

// Davr bo'yicha BalanceAndTurnover (2026-09-26, 1C `ОстаткиИОбороты(..., Периодичность)`):
// natija MAVJUD generator (ListRegisterPeriodTurnover + WithBalances) bilan bir xil bo'lishi shart.
func TestExec_VirtualTables_BalanceAndTurnover_Period(t *testing.T) {
	reg := demoReg(t)
	backends := setupVirtual(t, reg, demoSeedWithStock(reg))
	ctx := context.Background()

	for _, level := range []string{"day", "month", "quarter", "year"} {
		q, err := Prepare(`SELECT r.period AS p, r.item AS i, r.quantity_opening AS op, r.quantity_receipt AS rc,
		                          r.quantity_expense AS ex, r.quantity_closing AS cl
		                   FROM Register.Stock.BalanceAndTurnover(&From, &To, `+level+`) AS r ORDER BY p, i`, reg)
		if err != nil {
			t.Fatalf("[%s] Prepare: %v", level, err)
		}
		for _, span := range [][2]string{
			{"2026-01-05T00:00:00Z", "2026-03-15T00:00:00Z"},
			{"2026-02-01T00:00:00Z", "2026-12-31T23:59:59Z"},
			{"2026-01-01T00:00:00Z", "2026-03-31T23:59:59Z"},
		} {
			from, _ := time.Parse(time.RFC3339, span[0])
			to, _ := time.Parse(time.RFC3339, span[1])
			for _, b := range backends {
				want, err := b.eng.ListRegisterPeriodTurnover(ctx, storage.RegisterPeriodTurnoverQuery{
					Register: "Stock", Period: level, Dimensions: []string{"item"}, Resources: []string{"quantity"},
					From: &from, To: &to, WithBalances: true})
				if err != nil {
					t.Fatalf("[%s] ListRegisterPeriodTurnover: %v", b.name, err)
				}
				res, err := b.eng.RunQuery(ctx, q, map[string]any{"From": from, "To": to}, storage.QueryOptions{})
				if err != nil {
					t.Fatalf("[%s/%s] RunQuery: %v\n  reja: %s", b.name, level, err, q.Dump())
				}
				type row struct{ op, rc, ex, cl decimal.Decimal }
				wantM := map[string]row{}
				for _, w := range want {
					d := func(m map[string]string) decimal.Decimal {
						if m == nil || m["quantity"] == "" {
							return decimal.Zero
						}
						return decimal.RequireFromString(m["quantity"])
					}
					wantM[w.Period+"|"+fmt.Sprint(w.Dims["item"])] = row{d(w.Opening), d(w.Receipt), d(w.Expense), d(w.Closing)}
				}
				if len(res.Rows) != len(wantM) {
					t.Errorf("[%s/%s] %s..%s: qatorlar %d (so'rov), %d (generator)", b.name, level, span[0], span[1], len(res.Rows), len(wantM))
				}
				for _, r := range res.Rows {
					key := fmt.Sprint(r[0]) + "|" + fmt.Sprint(r[1])
					w, ok := wantM[key]
					if !ok {
						t.Errorf("[%s/%s] kutilmagan qator %v", b.name, level, key)
						continue
					}
					got := []decimal.Decimal{
						decimal.RequireFromString(r[2].(string)), decimal.RequireFromString(r[3].(string)),
						decimal.RequireFromString(r[4].(string)), decimal.RequireFromString(r[5].(string)),
					}
					if !got[0].Equal(w.op) || !got[1].Equal(w.rc) || !got[2].Equal(w.ex) || !got[3].Equal(w.cl) {
						t.Errorf("[%s/%s] %s: %v, kutilgan {%s %s %s %s}", b.name, level, key, got, w.op, w.rc, w.ex, w.cl)
					}
				}
			}
		}
	}

	// Davrsiz variant bilan bog'liqlik: oylik qatorlarning kirim/chiqim yig'indisi davrsiz natijaga teng,
	// birinchi davr boshlang'ichi va oxirgi davr oxirgisi ham mos.
	qm, err := Prepare(`SELECT r.period AS p, r.quantity_opening AS op, r.quantity_receipt AS rc, r.quantity_expense AS ex, r.quantity_closing AS cl
	                    FROM Register.Stock.BalanceAndTurnover(&From, &To, month, item = &It) AS r ORDER BY p`, reg)
	if err != nil {
		t.Fatal(err)
	}
	qt, err := Prepare(`SELECT r.quantity_opening AS op, r.quantity_receipt AS rc, r.quantity_expense AS ex, r.quantity_closing AS cl
	                    FROM Register.Stock.BalanceAndTurnover(&From, &To, item = &It) AS r`, reg)
	if err != nil {
		t.Fatal(err)
	}
	from, _ := time.Parse(time.RFC3339, "2026-01-01T00:00:00Z")
	to, _ := time.Parse(time.RFC3339, "2026-12-31T23:59:59Z")
	args := map[string]any{"From": from, "To": to, "It": itemID(1)}
	for _, b := range backends {
		months, err := b.eng.RunQuery(ctx, qm, args, storage.QueryOptions{})
		if err != nil {
			t.Fatalf("[%s] oylik: %v", b.name, err)
		}
		total, err := b.eng.RunQuery(ctx, qt, args, storage.QueryOptions{})
		if err != nil || len(total.Rows) != 1 {
			t.Fatalf("[%s] davrsiz: %v %v", b.name, err, total)
		}
		rc, ex := decimal.Zero, decimal.Zero
		for _, r := range months.Rows {
			rc = rc.Add(decimal.RequireFromString(r[2].(string)))
			ex = ex.Add(decimal.RequireFromString(r[3].(string)))
		}
		dec := func(v any) decimal.Decimal { return decimal.RequireFromString(v.(string)) }
		if !rc.Equal(dec(total.Rows[0][1])) || !ex.Equal(dec(total.Rows[0][2])) {
			t.Errorf("[%s] oylik yig'indi != davrsiz: %s/%s vs %s/%s", b.name, rc, ex, total.Rows[0][1], total.Rows[0][2])
		}
		if len(months.Rows) > 0 {
			if !dec(months.Rows[0][1]).Equal(dec(total.Rows[0][0])) {
				t.Errorf("[%s] birinchi davr boshlang'ichi != davrsiz boshlang'ich", b.name)
			}
			last := months.Rows[len(months.Rows)-1]
			if !dec(last[4]).Equal(dec(total.Rows[0][3])) {
				t.Errorf("[%s] oxirgi davr oxirgisi != davrsiz oxirgi", b.name)
			}
		}
	}
}
