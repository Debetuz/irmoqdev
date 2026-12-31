package query

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/storage"
)

// O100: röyxat parametri - `IN (&Ids)`, `Ids` = massiv. Ikkala backend'da natija bir xil.

func TestExec_ListParam(t *testing.T) {
	const titles = `SELECT i.title AS t FROM Catalog.Items AS i WHERE `
	ids := func(n ...int) []any {
		out := make([]any, len(n))
		for i, x := range n {
			out[i] = itemID(x)
		}
		return out
	}
	const all = "  pad  \nApple\nBanana\napple\nРучка\nТетрадь"
	runBoth(t, setupBackends(t, demoReg(t)), []qcase{
		{name: "uuid", src: titles + `i.id IN (&Ids) ORDER BY t`, args: map[string]any{"Ids": ids(1, 5)}, want: "Banana\nРучка"},
		{name: "katta harfli uuid", src: titles + `i.id IN (&Ids)`, args: map[string]any{"Ids": []string{strings.ToUpper(itemID(5))}}, want: "Banana"},
		{name: "takror element", src: titles + `i.id IN (&Ids)`, args: map[string]any{"Ids": ids(5, 5, 5)}, want: "Banana"},
		{name: "NOT IN", src: titles + `i.id NOT IN (&Ids) ORDER BY t`, args: map[string]any{"Ids": ids(1, 2, 3, 4)}, want: "  pad  \nBanana"},
		{name: "böş - heç narsa", src: titles + `i.id IN (&Ids)`, args: map[string]any{"Ids": []any{}}, want: ""},
		{name: "böş NOT IN - hammasi", src: titles + `i.id NOT IN (&Ids) ORDER BY t`, args: map[string]any{"Ids": []any{}}, want: all},
		{name: "böş element hisobga olinmaydi", src: titles + `i.id NOT IN (&Ids) ORDER BY t`, args: map[string]any{"Ids": append(ids(1, 2, 3, 4), nil)}, want: "  pad  \nBanana"},
		{name: "faqat böş element", src: titles + `i.id IN (&Ids)`, args: map[string]any{"Ids": []any{nil, ""}}, want: ""},
		{name: "matn", src: titles + `i.title IN (&T) ORDER BY t`, args: map[string]any{"T": []any{"apple", "Ручка", `a"b\c'd`, "{x,y}", ""}}, want: "apple\nРучка"},
		{name: "decimal: 10.5 = 10.50", src: titles + `i.price IN (&P) ORDER BY t`, args: map[string]any{"P": []any{"10.5", "100.000", decimal.RequireFromString("2.25"), 7}},
			want: "  pad  \nApple\nBanana\nРучка"},
		{name: "decimal: ortiqça aniqlik yaxlitlanmaydi", src: titles + `i.price IN (&P)`, args: map[string]any{"P": []any{"10.501", "0.1"}}, want: "Тетрадь"},
		{name: "butun", src: titles + `LENGTH(i.title) IN (&N) ORDER BY t`, args: map[string]any{"N": []any{float64(6), int64(7), 9007199254740993}}, want: "  pad  \nBanana\nТетрадь"},
		{name: "butun ifoda decimal parametr bilan", src: titles + `LENGTH(i.title) IN (&N) AND i.price > 0 AND i.price NOT IN (&N) ORDER BY t`, args: map[string]any{"N": []any{6, 7}}, want: "  pad  \nBanana\nТетрадь"},
		{name: "mantiqiy", src: titles + `(i.price > 100) IN (&B)`, args: map[string]any{"B": []any{true}}, want: "apple"},
		{name: "vaqt", src: `SELECT e.number AS n FROM Document.Expense AS e WHERE e.created_at IN (&D) ORDER BY n`,
			args: map[string]any{"D": []any{"2026-01-15T15:00:00+05:00", time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)}}, want: "XAR-2026-000002\nXAR-2026-000004"},
		{name: "qiymatlar bilan aralaş", src: titles + `i.title IN ('apple', &One, &Many) ORDER BY t`, args: map[string]any{"One": "Apple", "Many": []any{"Banana", "yöq"}}, want: "Apple\nBanana\napple"},
		{name: "aralaş NOT IN", src: titles + `i.title NOT IN ('apple', &One, &Many) ORDER BY t`, args: map[string]any{"One": "Apple", "Many": []any{"Banana", "yöq"}}, want: "  pad  \nРучка\nТетрадь"},
		{name: "ikki röyxat", src: titles + `i.id IN (&A, &B) ORDER BY t`, args: map[string]any{"A": ids(1), "B": ids(5)}, want: "Banana\nРучка"},
		{name: "bitta qiymat avvalgidek", src: titles + `i.id IN (&Ids)`, args: map[string]any{"Ids": itemID(5)}, want: "Banana"},
		{name: "ikki joyda", src: titles + `i.id IN (&Ids) AND NOT (i.id NOT IN (&Ids)) ORDER BY t`, args: map[string]any{"Ids": ids(1, 5)}, want: "Banana\nРучка"},
		{name: "havola böylab, CASE, HAVING", src: `SELECT i.unit.title AS u, SUM(CASE WHEN i.id IN (&Ids) THEN 1 ELSE 0 END) AS n FROM Catalog.Items AS i GROUP BY i.unit.title HAVING i.unit.title IN (&U) ORDER BY u`,
			args: map[string]any{"Ids": ids(1, 3, 5), "U": []any{"kg", "dona"}}, want: "dona | 1\nkg | 2"},
		{name: "NULL ustun: IN yolğon, NOT IN nomaʼlum", src: `SELECT COUNT(*) AS n FROM Catalog.Items AS i LEFT JOIN Catalog.Units AS u ON u.title = 'yöq' WHERE u.id IN (&U) OR u.id NOT IN (&U)`,
			args: map[string]any{"U": []any{uUnitKg}}, want: "0"},
		{name: "NULL ustun, böş röyxat", src: `SELECT COUNT(*) AS n FROM Catalog.Items AS i LEFT JOIN Catalog.Units AS u ON u.title = 'yöq' WHERE u.id NOT IN (&U)`,
			args: map[string]any{"U": []any{}}, want: "6"},
	})
}

// Uzun röyxat bazaning parametr soni çegarasiga (PostgreSQL 65535, SQLite 32766) urilmaydi.
func TestExec_ListParam_Long(t *testing.T) {
	long := make([]any, 0, 70001)
	for i := 0; i < 70000; i++ {
		long = append(long, "yöq")
	}
	long = append(long, "Banana")
	runBoth(t, setupBackends(t, demoReg(t)), []qcase{
		{name: "70001 element", src: `SELECT i.title AS t FROM Catalog.Items AS i WHERE i.title IN (&T)`, args: map[string]any{"T": long}, want: "Banana"},
	})
}

func TestExec_ListParam_Virtual(t *testing.T) {
	reg := demoReg(t)
	at := "2026-03-31T23:59:59Z"
	runCases(t, reg, setupVirtual(t, reg, demoSeedWithStock(reg)), []qcase{
		// Sana parametri SQL'da qolmaydi: röyxat parametri qayta raqamlanadi.
		{name: "Balance", src: `SELECT i.title AS t, b.quantity_balance AS q FROM Register.Stock.Balance(&AsOf, item IN (&Items)) AS b JOIN Catalog.Items AS i ON b.item = i.id WHERE i.title <> &X ORDER BY t`,
			args: map[string]any{"AsOf": at, "Items": []any{itemID(1), itemID(2), itemID(6)}, "X": "x"}, want: "Ручка | 7.500\nТетрадь | 0.250"},
		{name: "Balance NOT IN", src: `SELECT b.quantity_balance AS q FROM Register.Stock.Balance(&AsOf, item NOT IN (&Items)) AS b`,
			args: map[string]any{"AsOf": at, "Items": []any{itemID(1), itemID(2)}}, want: "7.125"},
		{name: "Balance böş", src: `SELECT COUNT(*) AS n FROM Register.Stock.Balance(&AsOf, item IN (&Items)) AS b`,
			args: map[string]any{"AsOf": at, "Items": []any{}}, want: "0"},
		{name: "Turnover", src: `SELECT r.quantity_receipt AS rc, r.quantity_expense AS ex FROM Register.Stock.Turnover(&From, &To, item IN (&Items)) AS r`,
			args: map[string]any{"From": "2026-01-01T00:00:00Z", "To": at, "Items": []any{itemID(1)}}, want: "12.000 | 4.500"},
		{name: "BalanceAndTurnover", src: `SELECT r.quantity_closing AS c FROM Register.Stock.BalanceAndTurnover(&From, &To, item IN (&Items)) AS r`,
			args: map[string]any{"From": "2026-02-01T00:00:00Z", "To": at, "Items": []any{itemID(1)}}, want: "7.500"},
	})
}

// Qator çeklovi röyxat parametri bilan ham kengaymaydi.
func TestExec_ListParam_Scoped(t *testing.T) {
	reg := demoReg(t)
	scope := scopes{"register:Stock": one("item", itemID(1)), "catalog:Items": one("unit", uUnitKg)}
	for _, b := range setupVirtual(t, reg, scopeSeed(reg)) {
		for src, want := range map[string]string{
			`SELECT b.item AS i FROM Register.Stock.Balance(NULL, item IN (&Items)) AS b`:         itemID(1),
			`SELECT i.id AS i FROM Catalog.Items AS i WHERE i.id IN (&Items) OR i.id IN (&Items)`: itemID(3),
		} {
			res, err := RunScoped(context.Background(), b.eng, reg, src, map[string]any{"Items": []any{itemID(1), itemID(2), itemID(3)}}, scope.fn, storage.QueryOptions{})
			if err != nil {
				t.Errorf("[%s] %s: %v", b.name, src, err)
				continue
			}
			if len(res.Rows) != 1 || res.Rows[0][0] != want {
				t.Errorf("[%s] %s: %v, kutilgan %s", b.name, src, res.Rows, want)
			}
		}
	}
}

func TestExec_ListParam_Errors(t *testing.T) {
	reg := demoReg(t)
	tooLong := make([]any, 100001)
	for _, b := range setupBackends(t, reg) {
		for _, c := range []struct {
			name, src string
			args      map[string]any
			want      []string
		}{
			{"notöğri uuid", `SELECT i.id FROM Catalog.Items AS i WHERE i.id IN (&Ids)`, map[string]any{"Ids": []any{itemID(1), "abc"}}, []string{"&Ids", "2-element", "uuid"}},
			{"float", `SELECT i.id FROM Catalog.Items AS i WHERE i.price IN (&P)`, map[string]any{"P": []any{10.5}}, []string{"&P", "1-element", "float"}},
			{"içma-iç röyxat", `SELECT i.id FROM Catalog.Items AS i WHERE i.id IN (&Ids)`, map[string]any{"Ids": []any{[]any{itemID(1)}}}, []string{"&Ids", "1-element"}},
			{"IN emas", `SELECT i.id FROM Catalog.Items AS i WHERE i.id = &Ids`, map[string]any{"Ids": []any{itemID(1)}}, []string{"&Ids", "IN (&Ids)"}},
			{"IN çap tomoni", `SELECT i.id FROM Catalog.Items AS i WHERE &T IN (i.title, 'x')`, map[string]any{"T": []any{"x"}}, []string{"&T", "IN (&T)"}},
			{"IN içidagi ifoda", `SELECT i.id FROM Catalog.Items AS i WHERE i.price IN (&P + 1)`, map[string]any{"P": []any{"1"}}, []string{"&P", "IN (&P)"}},
			{"BETWEEN", `SELECT i.id FROM Catalog.Items AS i WHERE i.price BETWEEN &P AND 5`, map[string]any{"P": []any{"1"}}, []string{"&P", "IN (&P)"}},
			{"virtual jadval sanasi", `SELECT b.item FROM Register.Stock.Balance(&D) AS b`, map[string]any{"D": []any{"2026-01-01T00:00:00Z"}}, []string{"&D", "IN (&D)"}},
			{"juda uzun", `SELECT i.id FROM Catalog.Items AS i WHERE i.id IN (&Ids)`, map[string]any{"Ids": tooLong}, []string{"&Ids", "100000"}},
		} {
			_, err := Run(context.Background(), b.eng, reg, c.src, c.args, storage.QueryOptions{})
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
