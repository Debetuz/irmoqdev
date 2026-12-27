package query

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Qator çeklovi sörov rejasida (scope.go): haqiqiy bazalarda (SQLite va PostgreSQL, jamlanmali va jamlanmasiz) har manba turi.

// scopes - "kind:Nom" -> doira; röyxatda yöq manba çeklanmagan.
type scopes map[string]*RowScope

func (m scopes) fn(src storage.SourceRef) (*RowScope, error) { return m[src.Kind+":"+src.Name], nil }

func one(field, value string) *RowScope { return &RowScope{Sets: [][]RowCond{{{field, value}}}} }

var nothing = &RowScope{}

type scopeCase struct {
	name  string
	src   string
	args  map[string]any
	scope scopes
	want  string // "" - qator yöq
}

func scopeSeed(reg *metadata.SchemaRegistry) []storage.Record {
	recs := append(demoSeedWithStock(reg), ledgerRows(reg)...)
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, r := range []struct {
		supplier string
		item     int
		qty      string
	}{{uCpA, 1, "10.000"}, {uCpB, 2, "0.250"}} {
		id := fmt.Sprintf("00000000-0000-4000-8000-0000000007%02d", i+1)
		recs = append(recs, storage.Record{Table: postgres.DocumentTable("Receipt"), ID: id, Fields: map[string]any{
			"supplier": r.supplier, "number": fmt.Sprintf("KIR-%d", i+1), "created_at": at, "updated_at": at}},
			storage.Record{Table: postgres.DocumentSectionTable("Receipt", "rows"), Fields: map[string]any{
				"doc_id": id, "line_no": int64(1), "item": itemID(r.item), "quantity": r.qty, "price": "1.00"}})
	}
	return recs
}

func TestExec_Scoped(t *testing.T) {
	reg := demoReg(t)
	acc := func(n string) string { return reg.ChartsOfAccounts["Main"].AccountID(n).String() }
	year := map[string]any{"From": "2026-01-01T00:00:00Z", "To": "2026-12-31T23:59:59Z"}
	own := scopes{"register:Stock": one("item", itemID(1))}
	kg := scopes{"catalog:Items": one("unit", uUnitKg)}
	alfa := scopes{"catalog:Counterparties": one("title", "Alfa MChJ")}
	docA := scopes{"document:Receipt": one("supplier", uCpA)}
	cpB := scopes{"ledger:Journal": {Subconto: []RowCond{{"Counterparties", uCpB}}}}
	acc4010 := scopes{"ledger:Journal": {Accounts: []string{acc("acc_4010")}}}

	cases := []scopeCase{
		{name: "malumotnoma", src: `SELECT i.title AS t FROM Catalog.Items AS i ORDER BY t`, scope: kg, want: "Apple\nBanana\napple"},
		{name: "ikki rol - YOKI", src: `SELECT i.title AS t FROM Catalog.Items AS i ORDER BY t`,
			scope: scopes{"catalog:Items": {Sets: [][]RowCond{{{"unit", uUnitKg}, {"title", "apple"}}, {{"title", "Ручка"}}}}}, want: "apple\nРучка"},
		{name: "sörovning öz YOKI şarti çeklovni kengaytirmaydi", src: `SELECT i.title AS t FROM Catalog.Items AS i WHERE i.title = 'Banana' OR 1 = 1 ORDER BY t`, scope: kg, want: "Apple\nBanana\napple"},
		{name: "heç narsa", src: `SELECT i.title AS t FROM Catalog.Items AS i`, scope: scopes{"catalog:Items": nothing}},
		{name: "heç narsa - jami", src: `SELECT COUNT(*) AS n, SUM(i.price) AS s FROM Catalog.Items AS i`, scope: scopes{"catalog:Items": nothing}, want: "0 | NULL"},
		{name: "UUID bölmagan atribut", src: `SELECT i.title AS t FROM Catalog.Items AS i`, scope: scopes{"catalog:Items": one("unit", "x' OR '1'='1")}},
		{name: "matnda qöştirnoq", src: `SELECT i.title AS t FROM Catalog.Items AS i`, scope: scopes{"catalog:Items": one("title", "x' OR '1'='1")}},
		{name: "katta harfli UUID", src: `SELECT COUNT(*) AS n FROM Register.Stock AS s`, scope: scopes{"register:Stock": one("item", strings.ToUpper(itemID(1)))}, want: "4"},

		{name: "hujjat", src: `SELECT r.number AS n FROM Document.Receipt AS r`, scope: docA, want: "KIR-1"},
		{name: "tabel qismi", src: `SELECT r.quantity AS q FROM Document.Receipt.rows AS r`, scope: docA, want: "10.000"},
		{name: "tabel qismi - atributsiz", src: `SELECT r.quantity AS q FROM Document.Receipt.rows AS r`, scope: scopes{"document:Receipt": nothing}},
		{name: "tabel qismidan hujjatga", src: `SELECT r.doc_id.number AS n, r.item.title AS t FROM Document.Receipt.rows AS r`, scope: docA, want: "KIR-1 | Ручка"},

		{name: "havola böyiça yaşirin JOIN: begona nom NULL, qator qoladi", src: `SELECT e.number AS n, e.supplier.title AS t FROM Document.Expense AS e ORDER BY n LIMIT 3`,
			scope: alfa, want: "XAR-2026-000001 | Alfa MChJ\nXAR-2026-000002 | Alfa MChJ\nXAR-2026-000003 | NULL"},
		{name: "LEFT JOIN: asosiy qator qoladi", src: `SELECT e.number AS n, c.title AS t FROM Document.Expense AS e LEFT JOIN Catalog.Counterparties AS c ON c.id = e.supplier ORDER BY n LIMIT 3`,
			scope: alfa, want: "XAR-2026-000001 | Alfa MChJ\nXAR-2026-000002 | Alfa MChJ\nXAR-2026-000003 | NULL"},
		{name: "INNER JOIN", src: `SELECT e.number AS n FROM Document.Expense AS e JOIN Catalog.Counterparties AS c ON c.id = e.supplier ORDER BY n`,
			scope: alfa, want: "XAR-2026-000001\nXAR-2026-000002\nXAR-2026-000005"},
		{name: "IN içki sörov", src: `SELECT e.number AS n FROM Document.Expense AS e WHERE e.supplier IN (SELECT c.id AS id FROM Catalog.Counterparties AS c) ORDER BY n`,
			scope: alfa, want: "XAR-2026-000001\nXAR-2026-000002\nXAR-2026-000005"},
		{name: "EXISTS", src: `SELECT u.title AS t FROM Catalog.Units AS u WHERE EXISTS (SELECT i.id AS id FROM Catalog.Items AS i WHERE i.unit = u.id)`, scope: kg, want: "kg"},
		{name: "skalyar içki sörov", src: `SELECT u.title AS t, (SELECT COUNT(*) AS n FROM Catalog.Items AS i WHERE i.unit = u.id) AS n FROM Catalog.Units AS u ORDER BY t`, scope: kg, want: "dona | 0\nkg | 3"},
		{name: "FROM içidagi sörov", src: `SELECT COUNT(*) AS n FROM (SELECT i.title AS t FROM Catalog.Items AS i) AS x`, scope: kg, want: "3"},
		{name: "UNION", src: `SELECT i.title AS t FROM Catalog.Items AS i UNION ALL SELECT c.title AS t FROM Catalog.Counterparties AS c ORDER BY t`,
			scope: scopes{"catalog:Items": one("title", "Banana"), "catalog:Counterparties": one("tin", "111")}, want: "Alfa MChJ\nBanana"},

		{name: "registr harakatlari", src: `SELECT COUNT(*) AS n FROM Register.Stock AS s`, scope: own, want: "4"},
		{name: "qoldiq", src: `SELECT b.item.title AS t, b.quantity_balance AS q FROM Register.Stock.Balance(NULL) AS b`, scope: own, want: "Ручка | 7.500"},
		{name: "qoldiq sanaga", src: `SELECT b.quantity_balance AS q FROM Register.Stock.Balance(&At) AS b`, args: map[string]any{"At": "2026-02-10T00:00:00Z"}, scope: own, want: "6.500"},
		{name: "qoldiq: begona kalit soralsa", src: `SELECT b.quantity_balance AS q FROM Register.Stock.Balance(NULL, item = &I) AS b`, args: map[string]any{"I": itemID(3)}, scope: own},
		{name: "qoldiq: öz şarti YOKI bilan", src: `SELECT b.quantity_balance AS q FROM Register.Stock.Balance(NULL, item = &I OR item <> &I) AS b`, args: map[string]any{"I": itemID(3)}, scope: own, want: "7.500"},
		{name: "aylanma", src: `SELECT s.quantity_receipt AS r, s.quantity_expense AS e FROM Register.Stock.Turnover(&From, &To) AS s`, args: year, scope: own, want: "12.000 | 4.500"},
		{name: "aylanma oylar böyiça", src: `SELECT s.period AS p, s.quantity_receipt AS r FROM Register.Stock.Turnover(&From, &To, month) AS s ORDER BY p`, args: year, scope: own, want: "2026-01 | 10.000\n2026-03 | 2.000"},
		{name: "qoldiq va aylanma", src: `SELECT s.quantity_closing AS c FROM Register.Stock.BalanceAndTurnover(&From, &To) AS s`, args: year, scope: own, want: "7.500"},
		{name: "qoldiq - heç narsa", src: `SELECT b.quantity_balance AS q FROM Register.Stock.Balance(NULL) AS b`, scope: scopes{"register:Stock": nothing}},

		{name: "provodkalar hisob böyiça", src: `SELECT l.amount AS a FROM Ledger.Journal AS l`, scope: acc4010, want: "300.00"},
		{name: "provodkalar subconto böyiça", src: `SELECT l.amount AS a FROM Ledger.Journal AS l ORDER BY a`, scope: cpB, want: "40.00\n300.00"},
		{name: "provodkalar hisob YOKI subconto", src: `SELECT l.amount AS a FROM Ledger.Journal AS l ORDER BY a`,
			scope: scopes{"ledger:Journal": {Accounts: []string{acc("acc_9020")}, Subconto: []RowCond{{"Items", itemID(2)}}}}, want: "250.25\n300.00"},
		{name: "provodkalar - heç narsa", src: `SELECT l.amount AS a FROM Ledger.Journal AS l`, scope: scopes{"ledger:Journal": nothing}},
		{name: "hisob qoldig'i", src: `SELECT l.account.code AS c, l.amount_balance AS b FROM Ledger.Journal.Balance(NULL) AS l`, scope: acc4010, want: "4010 | 300.00"},
		{name: "hisob qoldig'i subconto bilan", src: `SELECT l.account.code AS c, l.amount_balance AS b FROM Ledger.Journal.Balance(NULL, Counterparties) AS l ORDER BY c`, scope: cpB, want: "4010 | 300.00\n6010 | -40.00"},
		{name: "hisob aylanmasi", src: `SELECT l.account.code AS c, l.amount_debit AS d FROM Ledger.Journal.Turnover(&From, &To) AS l`, args: year, scope: acc4010, want: "4010 | 300.00"},
		{name: "hisob qoldiq va aylanma", src: `SELECT l.account.code AS c, l.amount_closing AS d FROM Ledger.Journal.BalanceAndTurnover(&From, &To) AS l`, args: year, scope: acc4010, want: "4010 | 300.00"},
		{name: "korrespondensiya", src: `SELECT l.debit_account.code AS d, l.credit_account.code AS k, l.amount_turnover AS a FROM Ledger.Journal.TurnoverDrCr(&From, &To) AS l`, args: year, scope: acc4010, want: "4010 | 9020 | 300.00"},
		{name: "korrespondensiya subconto", src: `SELECT l.debit_account.code AS d, l.amount_turnover AS a FROM Ledger.Journal.TurnoverDrCr(&From, &To, Counterparties) AS l ORDER BY d`, args: year, scope: cpB, want: "2910 | 40.00\n4010 | 300.00"},

		{name: "parametr turi kengayganda ham (reja qayta tuziladi)", src: `SELECT i.title AS t, i.price * &R AS s FROM Catalog.Items AS i ORDER BY t`, args: map[string]any{"R": "1.12345"},
			scope: scopes{"catalog:Items": one("title", "Banana")}, want: "Banana | 112.3450000"},
	}
	backends := setupVirtual(t, reg, scopeSeed(reg))
	for _, c := range cases {
		for _, b := range backends {
			res, err := RunScoped(context.Background(), b.eng, reg, c.src, c.args, c.scope.fn, storage.QueryOptions{})
			if err != nil {
				t.Errorf("%s [%s]: %v", c.name, b.name, err)
				continue
			}
			_, got, _ := strings.Cut(dumpRows(&storage.QueryResult{Columns: res.Columns, Rows: res.Rows}), "\n")
			if got != c.want {
				t.Errorf("%s [%s]:\n olindi:\n%s\n kutilgan:\n%s", c.name, b.name, got, c.want)
			}
		}

		// Töliqlik: hamma manba taqiqlansa rejada şartsiz manba qolmaydi.
		plan, err := Prepare(c.src, reg)
		if err != nil {
			t.Fatal(err)
		}
		if err := applyScope(plan, reg, func(src storage.SourceRef) (*RowScope, error) {
			if src.Kind == "chart" {
				return nil, nil
			}
			return nothing, nil
		}); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		nodes, _ := planSourceNodes(plan)
		for _, n := range nodes {
			switch x := n.(type) {
			case *storage.PlanTable:
				if x.Filter == nil && x.Kind != "chart" && x.Alias != "_d" {
					t.Errorf("%s: %s:%s şartsiz qoldi", c.name, x.Kind, x.Name)
				}
			case *storage.PlanSubquery:
				if x.Dataset != "" && x.Filter == nil {
					t.Errorf("%s: Dataset.%s şartsiz qoldi", c.name, x.Dataset)
				}
			case *storage.PlanVirtual:
				if x.Cond == nil {
					t.Errorf("%s: %s:%s şartsiz qoldi", c.name, x.Kind, x.Register)
				}
			}
		}
	}

	// Tabel qismi şarti har qatorda hujjatni ID böyiça tekşiradi: hamma ruxsat etilgan hujjatlar röyxati yiğilmaydi.
	rowsPlan, err := Prepare(`SELECT r.quantity AS q FROM Document.Receipt.rows AS r WHERE r.doc_id = &Id`, reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := applyScope(rowsPlan, reg, docA.fn); err != nil {
		t.Fatal(err)
	}
	if got, want := rowsPlan.Dump(), "EXISTS(SELECT _d.id AS id FROM document:Receipt AS _d WHERE ((_d.id = r.doc_id) AND (_d.supplier = '"+uCpA+"')))"; !strings.Contains(got, want) {
		t.Errorf("tabel qismi rejasi:\n%s\nkutilgan qism:\n%s", got, want)
	}

	// Jamlanma ota zanjiri (TOTALS ... HIERARCHY) ham manba: uning sörovi ham doiradan ötadi.
	plan, err := Prepare(`SELECT l.account AS a, l.amount_debit AS d FROM Ledger.Journal.Balance(NULL) AS l TOTALS SUM(d) BY a HIERARCHY`, reg)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	if err := applyScope(plan, reg, func(src storage.SourceRef) (*RowScope, error) { seen[src.Kind+":"+src.Name] = true; return nil, nil }); err != nil {
		t.Fatal(err)
	}
	if !seen["chart:Main"] || !seen["ledger:Journal"] {
		t.Errorf("manbalar töliq emas: %v", seen)
	}
}

// Çeklovni qöyib bölmasa sörov bajarilmaydi (jim çeklovsiz öqiş yöq).
func TestScoped_Refused(t *testing.T) {
	reg := demoReg(t)
	for _, c := range []struct {
		name, src, want string
		scope           ScopeFunc
	}{
		{"ustun yöq", `SELECT i.title AS t FROM Catalog.Items AS i`, `"yoq" ustuni yöq`, scopes{"catalog:Items": one("yoq", "1")}.fn},
		{"subconto argumentda yöq", `SELECT l.amount_balance AS b FROM Ledger.Journal.Balance(NULL) AS l`, "argumentlarga Counterparties qöşing",
			scopes{"ledger:Journal": {Subconto: []RowCond{{"Counterparties", uCpA}}}}.fn},
		{"doira xatosi", `SELECT i.title AS t FROM Catalog.Items AS i`, "ruxsat yöq", func(storage.SourceRef) (*RowScope, error) { return nil, fmt.Errorf("ruxsat yöq") }},
	} {
		plan, err := Prepare(c.src, reg)
		if err != nil {
			t.Fatal(err)
		}
		if err := applyScope(plan, reg, c.scope); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v (kutilgan: %s)", c.name, err, c.want)
		}
	}
}

// Periodik maʼlumot registri (SliceLast), jonli va nusxa dataset.
func TestExec_Scoped_InfoRegisterAndDataset(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(infoSchemaItems)},
		"information_registers/prices.yaml": &fstest.MapFile{Data: []byte("kind: information_register\nname: Prices\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
			"  - name: shop\n    type: string\n    length: 10\nfields:\n  - name: price\n    type: decimal\n    precision: 18\n    scale: 2\n")},
		"datasets/live.yaml": &fstest.MapFile{Data: []byte("kind: dataset\nname: Live\nquery: |\n  SELECT p.shop AS shop, p.price AS price FROM InfoRegister.Prices AS p\n")},
		"datasets/copy.yaml": &fstest.MapFile{Data: []byte("kind: dataset\nname: Copy\nsource: script\nfields:\n  - {name: shop, type: string, length: 10}\n  - {name: price, type: decimal, precision: 18, scale: 2}\n")},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	var recs []storage.Record
	recs = append(recs, storage.Record{Table: postgres.CatalogTable("Items"), ID: itemID(1), Fields: map[string]any{"title": "A"}})
	for _, p := range []struct{ shop, price, at string }{{"S1", "10.00", "2026-01-01"}, {"S1", "12.00", "2026-02-01"}, {"S2", "99.00", "2026-01-15"}} {
		at, _ := time.Parse("2006-01-02", p.at)
		recs = append(recs, storage.Record{Table: postgres.InfoRegisterTable("Prices"),
			Fields: map[string]any{"item": itemID(1), "shop": p.shop, "price": p.price, "period": at}})
	}
	s1 := scopes{"info_register:Prices": one("shop", "S1")}
	backends := setupVirtual(t, reg, recs)
	for _, c := range []scopeCase{
		{name: "registr", src: `SELECT p.price AS p FROM InfoRegister.Prices AS p ORDER BY p`, scope: s1, want: "10.00\n12.00"},
		{name: "oxirgi qiymat", src: `SELECT p.shop AS s, p.price AS p FROM InfoRegister.Prices.SliceLast(NULL) AS p`, scope: s1, want: "S1 | 12.00"},
		{name: "oxirgi qiymat: begona kalit", src: `SELECT p.price AS p FROM InfoRegister.Prices.SliceLast(NULL, shop = &S) AS p`, args: map[string]any{"S": "S2"}, scope: s1},
		{name: "jonli dataset: asos registr çeklovi", src: `SELECT d.price AS p FROM Dataset.Live AS d ORDER BY p`, scope: s1, want: "10.00\n12.00"},
		{name: "jonli dataset: dataset çeklovi", src: `SELECT d.price AS p FROM Dataset.Live AS d ORDER BY p`, scope: scopes{"dataset:Live": one("shop", "S2")}, want: "99.00"},
	} {
		for _, b := range backends {
			res, err := RunScoped(context.Background(), b.eng, reg, c.src, c.args, c.scope.fn, storage.QueryOptions{})
			if err != nil {
				t.Errorf("%s [%s]: %v", c.name, b.name, err)
				continue
			}
			_, got, _ := strings.Cut(dumpRows(&storage.QueryResult{Columns: res.Columns, Rows: res.Rows}), "\n")
			if got != c.want {
				t.Errorf("%s [%s]:\n olindi:\n%s\n kutilgan:\n%s", c.name, b.name, got, c.want)
			}
		}
	}
	plan, err := Prepare(`SELECT d.price AS p FROM Dataset.Copy AS d`, reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := applyScope(plan, reg, scopes{"dataset:Copy": one("shop", "S1")}.fn); err != nil {
		t.Fatal(err)
	}
	if got, want := plan.Dump(), "SELECT d.price AS p FROM dataset:Copy AS d FILTER (d.shop = 'S1')"; got != want {
		t.Errorf("nusxa dataset:\n%s\nkutilgan:\n%s", got, want)
	}
}
