package query

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/storage"
)

// O101: qatorlar jadvali parametr sifatida - `FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS r`. Ikkala backend'da natija bir xil.

func row(kv ...any) map[string]any {
	m := map[string]any{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

func TestExec_RowsParam(t *testing.T) {
	const src = `&Rows(item Catalog.Items, qty decimal(15,3)) AS r`
	rows := map[string]any{"Rows": []any{row("item", itemID(1), "qty", "2"), row("item", itemID(5), "qty", "0.125"), row("item", itemID(1), "qty", 3)}}
	runBoth(t, setupBackends(t, demoReg(t)), []qcase{
		{name: "özi", src: `SELECT r.item AS i, r.qty AS q FROM ` + src + ` ORDER BY q`, args: rows,
			want: itemID(5) + " | 0.125\n" + itemID(1) + " | 2.000\n" + itemID(1) + " | 3.000"},
		{name: "havola böylab", src: `SELECT r.item.title AS t, r.item.unit.title AS u, r.qty * r.item.price AS s FROM ` + src + ` ORDER BY s`, args: rows,
			want: "Banana | kg | 12.50000\nРучка | dona | 21.00000\nРучка | dona | 31.50000"},
		{name: "JOIN va guruh", src: `SELECT i.title AS t, SUM(r.qty) AS q, COUNT(*) AS n FROM ` + src + ` JOIN Catalog.Items AS i ON i.id = r.item GROUP BY i.title ORDER BY t`, args: rows,
			want: "Banana | 0.125 | 1\nРучка | 5.000 | 2"},
		{name: "öng tomonda", src: `SELECT i.title AS t, r.qty AS q FROM Catalog.Items AS i LEFT JOIN ` + src + ` ON r.item = i.id AND r.qty > 2 WHERE i.price > 5 ORDER BY t`, args: rows,
			want: "  pad   | NULL\nBanana | NULL\napple | NULL\nРучка | 3.000"},
		{name: "taxallussiz", src: `SELECT Rows.qty AS q FROM &Rows(item Catalog.Items, qty decimal(15,3)) WHERE rows.qty < 1`, args: rows, want: "0.125"},
		{name: "yulduzça", src: `SELECT * FROM ` + src + ` WHERE r.qty = 3`, args: rows, want: itemID(1) + " | 3.000"},
		{name: "ikki marta va içki sörovda", src: `SELECT r.qty AS q FROM ` + src + ` WHERE r.qty = (SELECT MAX(x.qty) FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS x) AND r.item IN (SELECT y.item FROM &Rows(ITEM catalog.items, qty decimal(15,3)) AS y)`,
			args: rows, want: "3.000"},
		{name: "böş jadval", src: `SELECT i.title AS t, r.qty AS q FROM Catalog.Items AS i LEFT JOIN ` + src + ` ON r.item = i.id WHERE i.price = 100`, args: map[string]any{"Rows": []any{}}, want: "Banana | NULL"},
		{name: "böş qiymat - NULL, ortiqça kalit eʼtiborsiz", src: `SELECT COUNT(*) AS n, COUNT(r.item) AS i, COUNT(r.qty) AS q FROM ` + src,
			args: map[string]any{"Rows": []map[string]any{{"item": nil, "qty": "1", "note": []any{1.5}}, {"item": itemID(1), "qty": nil}}}, want: "2 | 1 | 1"},
		{name: "boşqa parametrlar bilan", src: `SELECT r.qty + &Add AS q FROM ` + src + ` WHERE r.item IN (&Ids) AND r.qty > &Min ORDER BY q LIMIT 1`,
			args: map[string]any{"Rows": rows["Rows"], "Add": "0.0001", "Ids": []any{itemID(1), itemID(2)}, "Min": "1"}, want: "2.0001"},
		{name: "ikki jadval", src: `SELECT a.n AS n, b.t AS t FROM &A(n int) AS a JOIN &B(n int, t string) AS b ON a.n = b.n`,
			args: map[string]any{"A": []any{row("n", 1), row("n", int64(9007199254740993))}, "B": []any{row("n", "9007199254740993", "t", "katta"), row("n", 2, "t", "x")}},
			want: "9007199254740993 | katta"},
		{name: "UNION", src: `SELECT r.qty AS q FROM ` + src + ` UNION SELECT i.price FROM Catalog.Items AS i WHERE i.price = 100 ORDER BY q`, args: rows, want: "0.125\n2.000\n3.000\n100.000"},
	})
}

func TestExec_RowsParam_Types(t *testing.T) {
	src := `SELECT r.s AS s, r.n AS n, r.d AS d, r.b AS b, r.at AS a, r.u AS u, r.doc.number AS dn, r.acc.code AS ac FROM ` +
		`&R(s string, n int, d decimal(18,2), b bool, at timestamp, u uuid, doc Document.Expense, acc Chart.Main, "order" int) AS r ORDER BY r."order"`
	reg := demoReg(t)
	acc := reg.ChartsOfAccounts["Main"].AccountID("acc_9410").String()
	code := reg.ChartsOfAccounts["Main"].Accounts["acc_9410"].Code
	text := `a"b\c'd {x} <&> ` + "\n\t" + ` ўқ`
	args := map[string]any{"R": []any{
		row("s", text, "n", json.Number("-5"), "d", decimal.RequireFromString("-0.10"), "b", true, "at", "2026-01-15T15:00:00+05:00", "u", strings.ToUpper(itemID(1)), "doc", "00000000-0000-4000-8000-000000000201", "acc", acc, "order", 1),
		row("s", "", "n", "", "d", "", "b", false, "at", time.Date(2026, 2, 1, 0, 0, 0, 123456000, time.UTC), "u", nil, "doc", "", "acc", nil, "order", 2),
	}}
	runBoth(t, setupBackends(t, reg), []qcase{
		{name: "hamma tur", src: src, args: args,
			want: text + " | -5 | -0.10 | true | 2026-01-15T10:00:00Z | " + itemID(1) + " | XAR-2026-000001 | " + code + "\n" +
				" | NULL | NULL | false | 2026-02-01T00:00:00.123456Z | NULL | NULL | NULL"},
		{name: "solişturiş", src: `SELECT COUNT(*) AS n FROM &R(s string, n int, d decimal(18,2), b bool, at timestamp) AS r WHERE (r.b AND r.at < &D AND r.n < 0 AND r.d = -0.1) OR (NOT r.b AND r.s = '' AND r.at > &D)`,
			args: map[string]any{"R": args["R"], "D": "2026-01-20T00:00:00Z"}, want: "2"},
	})
}

// Asosiy maqsad: tsikldagi har qatorga alohida sörov örniga bitta sörov - hujjat qatorlari va qoldiq.
func TestExec_RowsParam_Balance(t *testing.T) {
	reg := demoReg(t)
	rows := []any{row("item", itemID(1), "qty", "8"), row("item", itemID(2), "qty", "0.2"), row("item", itemID(4), "qty", "1")}
	args := map[string]any{"Rows": rows, "AsOf": "2026-03-31T23:59:59Z"}
	runCases(t, reg, setupVirtual(t, reg, demoSeedWithStock(reg)), []qcase{
		{name: "yetmaganlar", src: `SELECT r.item.title AS t, r.qty AS need, COALESCE(b.quantity_balance, 0) AS have
			FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS r LEFT JOIN Register.Stock.Balance(&AsOf) AS b ON b.item = r.item
			WHERE COALESCE(b.quantity_balance, 0) < r.qty ORDER BY t`, args: args, want: "Apple | 1.000 | 0.000\nРучка | 8.000 | 7.500"},
	})
}

// Virtual jadval şartida içki sörov: qoldiq faqat kerakli kalitlar uçun hisoblanadi (1C: `Номенклатура В (ВЫБРАТЬ ...)`).
func TestExec_VirtualCondSubquery(t *testing.T) {
	reg := demoReg(t)
	at := "2026-03-31T23:59:59Z"
	rows := []any{row("item", itemID(1)), row("item", itemID(3)), row("item", itemID(3))}
	runCases(t, reg, setupVirtual(t, reg, scopeSeed(reg)), []qcase{
		{name: "Balance", src: `SELECT b.quantity_balance AS q FROM Register.Stock.Balance(&AsOf, item IN (SELECT r.item FROM &Rows(item Catalog.Items) AS r)) AS b ORDER BY q`,
			args: map[string]any{"AsOf": at, "Rows": rows}, want: "7.125\n7.500"},
		{name: "Balance NOT IN, jadvaldan", src: `SELECT b.quantity_balance AS q FROM Register.Stock.Balance(&AsOf, item NOT IN (SELECT i.id FROM Catalog.Items AS i WHERE i.unit.title = &U)) AS b ORDER BY q`,
			args: map[string]any{"AsOf": at, "U": "kg"}, want: "0.250\n7.500"},
		{name: "Turnover", src: `SELECT r.quantity_receipt AS rc FROM Register.Stock.Turnover(&From, &To, item IN (SELECT r.item FROM &Rows(item Catalog.Items) AS r)) AS r ORDER BY rc`,
			args: map[string]any{"From": "2026-01-01T00:00:00Z", "To": at, "Rows": rows}, want: "7.125\n12.000"},
		{name: "BalanceAndTurnover", src: `SELECT r.quantity_closing AS c FROM Register.Stock.BalanceAndTurnover(&From, &To, item IN (SELECT r.item FROM &Rows(item Catalog.Items) AS r)) AS r ORDER BY c`,
			args: map[string]any{"From": "2026-02-10T00:00:00Z", "To": at, "Rows": rows}, want: "7.125\n7.500"},
		{name: "içma-iç virtual jadval", src: `SELECT b.quantity_balance AS q FROM Register.Stock.Balance(&AsOf, item IN (SELECT x.item FROM Register.Stock.Balance(&Old, item <> &Not) AS x)) AS b ORDER BY q`,
			args: map[string]any{"AsOf": at, "Old": "2026-01-31T00:00:00Z", "Not": itemID(3)}, want: "0.250\n7.500"},
		{name: "skalyar", src: `SELECT b.quantity_balance AS q FROM Register.Stock.Balance(&AsOf, item = (SELECT i.id FROM Catalog.Items AS i WHERE i.title = 'Ручка')) AS b`,
			args: map[string]any{"AsOf": at}, want: "7.500"},
		{name: "Ledger.Balance, subconto", src: `SELECT l.amount_credit AS k FROM Ledger.Journal.Balance(&AsOf, Counterparties, account IN (SELECT a.id FROM Chart.Main AS a WHERE a.code = &Code) AND Counterparties IN (SELECT r.cp FROM &Cps(cp Catalog.Counterparties) AS r)) AS l`,
			args: map[string]any{"AsOf": at, "Code": "6010", "Cps": []any{row("cp", uCpB)}}, want: "40.00"},
		{name: "Ledger.Turnover", src: `SELECT l.amount_debit AS d FROM Ledger.Journal.Turnover(&From, &To, Items, Items IN (SELECT r.item FROM &Rows(item Catalog.Items) AS r)) AS l`,
			args: map[string]any{"From": "2026-01-01T00:00:00Z", "To": at, "Rows": rows}, want: "1040.50"},
		{name: "Ledger.TurnoverDrCr", src: `SELECT l.amount_turnover AS s FROM Ledger.Journal.TurnoverDrCr(&From, &To, debit_account IN (SELECT a.id FROM Chart.Main AS a WHERE a.code = '4010')) AS l`,
			args: map[string]any{"From": "2026-01-01T00:00:00Z", "To": at}, want: "300.00"},
		{name: "Ledger.BalanceAndTurnover", src: `SELECT l.amount_opening AS o, l.amount_closing AS c FROM Ledger.Journal.BalanceAndTurnover(&From, &To, account IN (SELECT a.id FROM Chart.Main AS a WHERE a.code = '6010')) AS l`,
			args: map[string]any{"From": "2026-02-01T00:00:00Z", "To": at}, want: "-1250.75 | -1290.75"},
	})
}

// Qator çeklovi: qatorlar jadvali özi çeklanmaydi (uni skript beradi), ulangan manbalar va içki sörov esa çeklanadi.
func TestExec_RowsParam_Scoped(t *testing.T) {
	reg := demoReg(t)
	scope := scopes{"register:Stock": one("item", itemID(1)), "catalog:Items": one("unit", uUnitKg)}
	rows := []any{row("item", itemID(1), "qty", "1.5"), row("item", itemID(3), "qty", "2.25")}
	for _, b := range setupVirtual(t, reg, scopeSeed(reg)) {
		for src, want := range map[string]string{
			`SELECT r.qty AS q, r.item.title AS t FROM &Rows(item Catalog.Items, qty decimal(15,2)) AS r ORDER BY q`:                                                             "1.50 | NULL\n2.25 | apple",
			`SELECT b.item AS i FROM &Rows(item Catalog.Items, qty decimal(15,2)) AS r JOIN Register.Stock.Balance(NULL) AS b ON b.item = r.item`:                                itemID(1),
			`SELECT b.item AS i FROM Register.Stock.Balance(NULL, item IN (SELECT r.item FROM &Rows(item Catalog.Items) AS r)) AS b`:                                             itemID(1),
			`SELECT r.qty * &K AS q FROM &Rows(item Catalog.Items, qty decimal(15,2)) AS r JOIN Catalog.Items AS i ON i.id = r.item`:                                             "2.25225",
			`SELECT COUNT(*) AS n FROM Register.Stock.Balance(NULL, item IN (SELECT i.id FROM Catalog.Items AS i)) AS b`:                                                         "0",
			`SELECT COUNT(*) AS n FROM Register.Stock.Balance(NULL, item NOT IN (SELECT i.id FROM Catalog.Items AS i WHERE i.id IN (SELECT j.id FROM Catalog.Items AS j))) AS b`: "1",
		} {
			args := map[string]any{}
			if strings.Contains(src, "&Rows") {
				args["Rows"] = rows
			}
			if strings.Contains(src, "&K") {
				args["K"] = "1.001"
			}
			res, err := RunScoped(context.Background(), b.eng, reg, src, args, scope.fn, storage.QueryOptions{})
			if err != nil {
				t.Errorf("[%s] %s: %v", b.name, src, err)
				continue
			}
			_, got, _ := strings.Cut(dumpRows(&storage.QueryResult{Columns: res.Columns, Rows: res.Rows}), "\n")
			if got != want {
				t.Errorf("[%s] %s:\n%s\nkutilgan:\n%s", b.name, src, got, want)
			}
		}
	}
}

// Köp qator: vaqt qatorlar soniga mutanosib qolsin (öng tomonda ham), bitta bind.
func TestExec_RowsParam_Long(t *testing.T) {
	long := make([]any, 0, 20000)
	for i := 0; i < 20000; i++ {
		long = append(long, row("n", i, "t", "x"))
	}
	start := time.Now()
	runBoth(t, setupBackends(t, demoReg(t)), []qcase{
		{name: "20000 x 20000", src: `SELECT COUNT(*) AS c, SUM(b.n) AS s FROM &A(n int, t string) AS a LEFT JOIN &A(n int, t string) AS b ON b.n = a.n`, args: map[string]any{"A": long}, want: "20000 | 199990000"},
	})
	if d := time.Since(start); d > 60*time.Second {
		t.Errorf("juda sekin: %s", d)
	}
}

func TestExec_RowsParam_Errors(t *testing.T) {
	reg := demoReg(t)
	const src = `SELECT r.qty AS q FROM &Rows(item Catalog.Items, qty decimal(15,3), n int) AS r`
	good := func() map[string]any { return row("item", itemID(1), "qty", "1", "n", 1) }
	with := func(k string, v any) []any { m := good(); m[k] = v; return []any{good(), m} }
	noQty := good()
	delete(noQty, "qty")
	noQty["qyt"] = "1"
	tooLong := make([]any, 100001)
	for i := range tooLong {
		tooLong[i] = good()
	}
	for _, b := range setupBackends(t, reg) {
		for _, c := range []struct {
			name string
			v    any
			want []string
		}{
			{"yöq ustun", []any{good(), noQty}, []string{"&Rows", "2-qator", `"qty"`, "qyt"}},
			{"float", with("qty", 1.5), []string{"&Rows", "2-qator", `"qty"`, "float"}},
			{"notöğri uuid", with("item", "abc"), []string{"2-qator", `"item"`, "uuid"}},
			{"ortiqça kasr xona", with("qty", "1.2345"), []string{"2-qator", `"qty"`, "1.2345", "decimal(15,3)"}},
			{"katta son", with("qty", "1234567890123"), []string{"2-qator", `"qty"`, "decimal(15,3)"}},
			{"butun emas", with("n", "1.5"), []string{"2-qator", `"n"`, "butun"}},
			{"qator map emas", []any{itemID(1)}, []string{"&Rows", "1-qator", "{item: "}},
			{"bitta qiymat", itemID(1), []string{"&Rows", "{item: "}},
			{"böş", nil, []string{"&Rows", "{item: "}},
			{"bitta map", good(), []string{"&Rows", "{item: "}},
			{"juda uzun", tooLong, []string{"&Rows", "100001", "100000"}},
		} {
			_, err := Run(context.Background(), b.eng, reg, src, map[string]any{"Rows": c.v}, storage.QueryOptions{})
			if err == nil {
				t.Errorf("%s [%s]: xato kutilgan edi", c.name, b.name)
				continue
			}
			for _, w := range c.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("%s [%s]: xatoda %q yöq: %v", c.name, b.name, w, err)
				}
			}
		}
	}
}

// Sxema tekşiruvi (irmoq check) qiymatlarsiz işlaydi: ustun va turlar sörov matnidan maʼlum.
func TestResolve_RowsParam(t *testing.T) {
	reg := demoReg(t)
	plan, err := Prepare(`SELECT r.item AS i, r.qty AS q FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS r WHERE r.item = &Item`, reg)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Params) != 2 || plan.Params[0].Name != "Rows" || plan.Params[0].Type.String() != "rows" || len(plan.Params[0].Rows) != 2 ||
		plan.Params[0].Rows[0].Ref != "Catalog.Items" || plan.Params[1].Ref != "Catalog.Items" {
		t.Errorf("parametrlar: %+v", plan.Params)
	}
	if plan.Columns[0].Ref != "Catalog.Items" || plan.Columns[1].Type.String() != "decimal(15,3)" {
		t.Errorf("ustunlar: %+v", plan.Columns)
	}
	if s := storage.PlanSources(plan); len(s) != 0 {
		t.Errorf("qatorlar jadvali ruxsat manbasi emas: %+v", s)
	}
	for src, want := range map[string][]string{
		`SELECT r.x FROM &Rows AS r`:                                                                             {"&Rows", "&Rows(item Catalog.Items, qty decimal(15,3))"},
		`SELECT r.x FROM &Rows() AS r`:                                                                           {"ustun nomi"},
		`SELECT r.x FROM &Rows(x) AS r`:                                                                          {"x", "tur"},
		`SELECT r.x FROM &Rows(x money) AS r`:                                                                    {"money", "decimal(15,3)", "Catalog."},
		`SELECT r.x FROM &Rows(x decimal) AS r`:                                                                  {"decimal(15,3)"},
		`SELECT r.x FROM &Rows(x decimal(50,3)) AS r`:                                                            {"1..38"},
		`SELECT r.x FROM &Rows(x decimal(5,6)) AS r`:                                                             {"0..5"},
		`SELECT r.x FROM &Rows(x string(50)) AS r`:                                                               {"string", "decimal(p,s)"},
		`SELECT r.x FROM &Rows(x Catalog.Items(5,2)) AS r`:                                                       {"Catalog.Items", "decimal(p,s)"},
		`SELECT r.x FROM &Rows(x Catalog.Itemz) AS r`:                                                            {"Catalog.Itemz", "Items"},
		`SELECT r.x FROM &Rows(x Register.Stock) AS r`:                                                           {"Register.Stock", "Catalog."},
		`SELECT r.x FROM &Rows(x Document.Receipt.rows) AS r`:                                                    {"Document.Receipt.rows"},
		`SELECT r.x FROM &Rows(x int, X string) AS r`:                                                            {`"X"`, "takror"},
		`SELECT r.y FROM &Rows(x int) AS r`:                                                                      {"y", "&Rows ustunlari: x"},
		`SELECT r.x.title FROM &Rows(x int) AS r`:                                                                {"havola emas"},
		`SELECT a.x FROM &Rows(x int) AS a JOIN &Rows(x string) AS b ON a.x = LENGTH(b.x)`:                       {"&Rows", "bir xil"},
		`SELECT a.x FROM &Rows(x int) AS a WHERE a.x = &Rows`:                                                    {"&Rows", "FROM"},
		`SELECT a.x FROM &Rows(x int) AS a WHERE a.x IN (&Rows)`:                                                 {"&Rows", "FROM"},
		`SELECT &Rows AS v FROM &Rows(x int) AS a`:                                                               {"&Rows", "FROM"},
		`SELECT i.id FROM Catalog.Items AS i WHERE i.price = &P AND i.price IN (SELECT p.x FROM &P(x int) AS p)`: {"&P", "bitta qiymat"},
		`SELECT a.x FROM &Rows(x int) AS a JOIN &Rows(x int) AS a ON a.x = a.x`:                                  {"takror"},
		`SELECT b.item FROM Register.Stock.Balance(&Rows) AS b JOIN &Rows(x int) AS a ON a.x = 1`:                {"&Rows", "bitta qiymat"},
		`SELECT b.item FROM Register.Stock.Balance(NULL, item IN (SELECT i.id FROM Catalog.Items AS i WHERE i.id = item)) AS b`: {"item", "topilmadi"},
		`SELECT b.item FROM Register.Stock.Balance(NULL, SUM(item) = 1) AS b`:                                                   {"agregat"},
	} {
		_, err := Prepare(src, reg)
		if err == nil {
			t.Errorf("%s: xato kutilgan edi", src)
			continue
		}
		for _, w := range want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: xatoda %q yöq: %v", src, w, err)
			}
		}
	}
}

func TestParse_RowsParam(t *testing.T) {
	for src, want := range map[string]string{
		`select r.x from &Rows(x INT, item catalog.Items, q Decimal ( 15 , 3 ), "order" string) r`: `SELECT r.x FROM &Rows(x int, item catalog.Items, q decimal(15,3), "order" string) AS r`,
		`SELECT x FROM &Rows(x int)`: `SELECT x FROM &Rows(x int) AS Rows`,
	} {
		q, err := Parse(src)
		if err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		if got := Format(q); got != want {
			t.Errorf("%s:\n%s\nkutilgan:\n%s", src, got, want)
		}
		again, err := Parse(Format(q))
		if err != nil || !Same(q, again) {
			t.Errorf("%s: qayta öqilganda boşqa sörov (%v)", src, err)
		}
	}
	// Turi özgargan sörov - boşqa sörov (konstruktor matnni jim almaştirmaydi).
	a, _ := Parse(`SELECT r.x FROM &Rows(x int) AS r`)
	b, _ := Parse(`SELECT r.x FROM &Rows(x string) AS r`)
	if Same(a, b) {
		t.Error("ustun turi farqi sezilmadi")
	}
}

// Hisobot va dataset parametrlari formadan (matn) keladi: jadvalni u yerda berib bölmaydi.
func TestReportQuery_RowsParamRefused(t *testing.T) {
	_, err := reportQuerySchema(`SELECT r.x AS x FROM &Rows(x int) AS r`, demoReg(t))
	if err == nil || !strings.Contains(err.Error(), "&Rows") || !strings.Contains(err.Error(), "query.run") {
		t.Errorf("tuşunarli xato kutilgan edi: %v", err)
	}
}

func TestBuilder_RowsParam(t *testing.T) {
	b, err := Open(`SELECT r.item.title, SUM(r.qty) AS q FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS r LEFT JOIN Register.Stock.Balance(&D, item IN (SELECT x.item FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS x)) AS b ON b.item = r.item GROUP BY r.item.title`)
	if err != nil {
		t.Fatal(err)
	}
	if tb := b.Tables[0]; tb.Path != "&Rows(item Catalog.Items, qty decimal(15,3))" || tb.Alias != "r" || strings.Join(tb.Columns, ",") != "item,qty" {
		t.Errorf("jadval: %+v", tb)
	}
}
