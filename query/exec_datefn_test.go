package query

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Sana arifmetikasi va matn funksiyalari (2026-12-07): har backend natijasi storage/datefn.go (Go) bilan
// aynan bir xil bo'lishi shart - chegaraviy sanalarda (oy oxiri, kabisa yili, yil almashuvi, manfiy son).

var dateFnSamples = []time.Time{
	time.Date(2024, 1, 31, 23, 59, 59, 0, time.UTC),
	time.Date(2024, 2, 29, 12, 30, 0, 0, time.UTC),
	time.Date(2025, 12, 31, 23, 59, 59, 123456000, time.UTC),
	time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	time.Date(2026, 3, 31, 8, 15, 30, 0, time.UTC),
	time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
	time.Date(2026, 12, 7, 14, 5, 9, 0, time.UTC),  // yakshanba emas: dushanba
	time.Date(2026, 12, 13, 23, 0, 0, 0, time.UTC), // yakshanba
}

func runScalar(t *testing.T, backends []backend, src string, args map[string]any) []string {
	t.Helper()
	plan, err := Prepare(src, demoReg(t))
	if err != nil {
		t.Fatalf("Prepare %s: %v", src, err)
	}
	var out []string
	for _, b := range backends {
		res, err := b.eng.RunQuery(context.Background(), plan, args, storage.QueryOptions{})
		if err != nil {
			t.Fatalf("[%s] %s: %v", b.name, src, err)
		}
		if len(res.Rows) != 1 {
			t.Fatalf("[%s] %s: %d qator", b.name, src, len(res.Rows))
		}
		v := res.Rows[0][0]
		if v == nil {
			out = append(out, "NULL")
		} else {
			out = append(out, norm(v))
		}
	}
	return out
}

func TestExec_DateFunctions(t *testing.T) {
	reg := demoReg(t)
	backends := setupBackends(t, reg)
	const from = ` FROM Catalog.Units AS u WHERE u.title = 'kg'`
	check := func(src string, args map[string]any, want string) {
		t.Helper()
		for i, got := range runScalar(t, backends, src, args) {
			if got != want {
				t.Errorf("[%s] %s %v: got %s, want %s", backends[i].name, src, args, got, want)
			}
		}
	}
	for _, d := range dateFnSamples {
		for _, u := range storage.PeriodUnits {
			b, _ := storage.BeginOfPeriod(d, u)
			e, _ := storage.EndOfPeriod(d, u)
			check(`SELECT BEGINOFPERIOD(&D, '`+u+`') AS r`+from, map[string]any{"D": d}, norm(b))
			check(`SELECT ENDOFPERIOD(&D, '`+u+`') AS r`+from, map[string]any{"D": d}, norm(e))
		}
		for _, u := range storage.AddUnits {
			for _, n := range []int64{1, -1, 13, -25} {
				r, _ := storage.DateAdd(d, u, n)
				check(fmt.Sprintf(`SELECT DATEADD(&D, '%s', %d) AS r`, u, n)+from, map[string]any{"D": d}, norm(r))
			}
		}
		for _, d2 := range dateFnSamples {
			for _, u := range storage.DiffUnits {
				r, _ := storage.DateDiff(d, d2, u)
				check(`SELECT DATEDIFF(&A, &B, '`+u+`') AS r`+from, map[string]any{"A": d, "B": d2}, fmt.Sprint(r))
			}
		}
	}
	// Oltin qiymatlar (Go'ning o'zini tekshirish uchun).
	golden := map[string]string{
		`SELECT DATEADD(&D, 'month', 1) AS r` + from:       "2024-02-29T23:59:59Z",
		`SELECT DATEADD(&D, 'year', 1) AS r` + from:        "2025-01-31T23:59:59Z",
		`SELECT ENDOFPERIOD(&D, 'month') AS r` + from:      "2024-01-31T23:59:59Z",
		`SELECT BEGINOFPERIOD(&D, 'halfyear') AS r` + from: "2024-01-01T00:00:00Z",
		`SELECT DATEDIFF(&D, &E, 'day') AS r` + from:       "1",
		`SELECT DATEDIFF(&D, &E, 'month') AS r` + from:     "1",
		`SELECT DATEDIFF(&D, &E, 'second') AS r` + from:    "1",
	}
	for src, want := range golden {
		args := map[string]any{"D": dateFnSamples[0]}
		if strings.Contains(src, "&E") {
			args["E"] = time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)
		}
		check(src, args, want)
	}
	check(`SELECT DATEADD(&D, 'month', 1) AS r`+from, map[string]any{"D": time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC)}, "2026-02-28T10:00:00Z")
	check(`SELECT BEGINOFPERIOD(&D, 'week') AS r`+from, map[string]any{"D": time.Date(2026, 12, 13, 23, 0, 0, 0, time.UTC)}, "2026-12-07T00:00:00Z")
	check(`SELECT BEGINOFPERIOD(NULL, 'day') AS r`+from, nil, "NULL")

	// Matn funksiyalari.
	check(`SELECT REPLACE('Ручка-Ручка', 'Ручка', 'Qalam') AS r`+from, nil, "Qalam-Qalam")
	check(`SELECT REPLACE('abc', '', 'x') AS r`+from, nil, "abc")
	check(`SELECT STRPOS('Ўзбекистон', 'бек') AS r`+from, nil, "3")
	check(`SELECT STRPOS('abc', 'z') AS r`+from, nil, "0")
	check(`SELECT COUNT(*) AS n FROM Catalog.Items AS i WHERE STRPOS(i.title, 'уч') > 0`, nil, "1")

	// Sxema xatolari.
	for src, want := range map[string]string{
		`SELECT BEGINOFPERIOD(&D, 'decade') AS r` + from: "birlik",
		`SELECT BEGINOFPERIOD(&D, &U) AS r` + from:       "literali",
		`SELECT DATEADD(&D, 'halfyear', 1) AS r` + from:  "birlik",
		`SELECT DATEADD(&D, 'day', 1.5) AS r` + from:     "butun son",
		`SELECT DATEDIFF(&D, 'x', 'day') AS r` + from:    "vaqt",
		`SELECT REPLACE(u.title, 'a') AS r` + from:       "argument",
		`SELECT STRPOS(u.title, 1) AS r` + from:          "satr",
	} {
		if _, err := Prepare(src, reg); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %q kutilgandi, %v", src, want, err)
		}
	}
}
