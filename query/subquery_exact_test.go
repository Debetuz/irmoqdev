package query

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Codex tekşiruvi (O100, O101): ikkala bazada natija ham, xato ham bir xil bölişi kerak.
func TestExec_SubqueryExact(t *testing.T) {
	a := func(v string) map[string]any {
		return map[string]any{"A": []any{row("q", v)}, "B": []any{row("n", 1), row("n", 2)}}
	}
	const in = `SELECT a.q AS q FROM &A(q decimal(20,16)) AS a WHERE a.q IN (SELECT b.n FROM &B(n int) AS b)`
	const back = `SELECT b.n AS n FROM &B(n int) AS b WHERE b.n IN (SELECT a.q FROM &A(q decimal(20,16)) AS a)`
	runBoth(t, setupBackends(t, demoReg(t)), []qcase{
		{name: "decimal IN int, teng emas", src: `SELECT COUNT(*) AS n FROM (` + in + `) AS x`, args: a("1.0000000000000001"), want: "0"},
		{name: "decimal IN int, teng", src: in, args: a("2"), want: "2.0000000000000000"},
		{name: "int IN decimal, teng emas", src: `SELECT COUNT(*) AS n FROM (` + back + `) AS x`, args: a("1.0000000000000001"), want: "0"},
		{name: "int IN decimal, teng", src: back, args: a("2"), want: "2"},
		{name: "int IN (decimal literal)", src: `SELECT b.n AS n FROM &B(n int) AS b WHERE b.n IN (2.0, 7.5)`, args: map[string]any{"B": a("1")["B"]}, want: "2"},
		{name: "skalyar: bitta qator", src: `SELECT (SELECT b.n FROM &B(n int) AS b WHERE b.n > 1) AS n FROM Catalog.Items AS i WHERE i.price = 100`, args: map[string]any{"B": a("1")["B"]}, want: "2"},
		{name: "skalyar: qatorsiz", src: `SELECT (SELECT b.n FROM &B(n int) AS b WHERE b.n > 5) AS n FROM Catalog.Items AS i WHERE i.price = 100`, args: map[string]any{"B": a("1")["B"]}, want: "NULL"},
		{name: "skalyar: LIMIT 1", src: `SELECT (SELECT b.n FROM &B(n int) AS b ORDER BY b.n DESC LIMIT 1) AS n FROM Catalog.Items AS i WHERE i.price = 100`, args: map[string]any{"B": a("1")["B"]}, want: "2"},
		{name: "skalyar: boğlangan", src: `SELECT b.n AS n, (SELECT c.n FROM &B(n int) AS c WHERE c.n = b.n + 1) AS k FROM &B(n int) AS b ORDER BY n`, args: map[string]any{"B": a("1")["B"]}, want: "1 | 2\n2 | NULL"},
		{name: "kalit katta-kiçik harfda", src: `SELECT a.qty AS x, b.qty AS y FROM &R(Qty int) AS a JOIN &R(qty int) AS b ON a.qty = b.qty`, args: map[string]any{"R": []any{row("qty", json.Number("2"))}}, want: "2 | 2"},
	})
}

func TestExec_SubqueryExact_Errors(t *testing.T) {
	long := strings.Repeat("a", 63)
	two := []any{row("n", 1), row("n", 2)}
	for _, b := range setupBackends(t, demoReg(t)) {
		for _, c := range []struct {
			name, src, want string
			args            map[string]any
		}{
			{"köp qator", `SELECT (SELECT b.n FROM &B(n int) AS b) AS n FROM Catalog.Items AS i`, storage.ErrTextManyRows, map[string]any{"B": two}},
			{"köp qator, virtual jadval", `SELECT b.item AS i FROM Register.Stock.Balance(NULL, item = (SELECT i.id FROM Catalog.Items AS i ORDER BY i.id)) AS b`, storage.ErrTextManyRows, map[string]any{}},
			{"kasr", `SELECT r.n AS n FROM &R(n int) AS r`, "butun son", map[string]any{"R": []any{row("n", json.Number("1.0000000000000001"))}}},
			{"float", `SELECT r.n AS n FROM &R(n int) AS r`, "float", map[string]any{"R": []any{row("n", 1.0)}}},
			{"decimal JSON soni", `SELECT r.n AS n FROM &R(n decimal(5,2)) AS r`, `"1.25"`, map[string]any{"R": []any{row("n", json.Number("1.25"))}}},
			{"NUL", `SELECT r.s AS s FROM &R(s string) AS r`, "NUL", map[string]any{"R": []any{row("s", "a\x00b")}}},
			{"uzun nom", `SELECT r.* FROM &R(` + long + `x int, ` + long + `y int) AS r`, "juda uzun", map[string]any{"R": []any{}}},
			{"ikki kalit, biri aynan", `SELECT r.qty AS q FROM &R(qty int) AS r`, "ikki kalit", map[string]any{"R": []any{row("Qty", 1, "qty", 2)}}},
			{"ikki kalit", `SELECT r.qty AS q FROM &R(QTY int) AS r`, "ikki kalit", map[string]any{"R": []any{row("Qty", 1, "qty", 2)}}},
		} {
			_, err := Run(context.Background(), b.eng, demoReg(t), c.src, c.args, storage.QueryOptions{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s [%s]: %v, kutilgan %q", c.name, b.name, err, c.want)
			}
		}
	}
}

// JSON boğlangan içki sörovda ham bir marta öqiladi: aks holda 3000 x 3000 qator daqiqalar olardi.
func TestExec_RowsParam_Correlated(t *testing.T) {
	rows := make([]any, 3000)
	for i := range rows {
		rows[i] = row("n", i)
	}
	backends := setupBackends(t, demoReg(t))
	start := time.Now()
	runBoth(t, backends, []qcase{{name: "eng kattasi", src: `SELECT COUNT(*) AS c FROM &A(n int) AS a WHERE a.n = (SELECT MAX(b.n) FROM &A(n int) AS b WHERE b.n >= a.n)`,
		args: map[string]any{"A": rows}, want: "1"}})
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("juda sekin: %s", d)
	}
	t.Log(time.Since(start))
}
