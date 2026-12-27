package query

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// 6.5 № 7: 18 raqamdan uzun qoldiqda virtual jadvallar yo aniq son, yo storage.ValueError beradi. Davr böyiça
// BalanceAndTurnover SQLite'da int64 oynasida hisoblanadi: avval jim 92233720368547758.07 çiqardi.
func TestExec_VirtualTables_BigNumbers(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(infoSchemaItems)},
		"registers/cash.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Cash\ntype: balance\nlock_order: [item]\ntotals: {enabled: true}\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
			"resources:\n  - name: amount\n    type: decimal\n    precision: 25\n    scale: 2\n")},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	const item = "00000000-0000-4000-8000-0000000000a1"
	recs := []storage.Record{{Table: postgres.CatalogTable("Items"), ID: item, Fields: map[string]any{"title": "A"}}}
	for i, m := range []struct{ at, kind, amount string }{
		{"2026-01-10T00:00:00Z", "receipt", "60000000000000000.00"},
		{"2026-01-11T00:00:00Z", "receipt", "100000000000000000.01"}, // bir özi int64'ga siğmaydi
		{"2026-02-10T00:00:00Z", "receipt", "5.00"},
		{"2026-02-11T00:00:00Z", "expense", "100000000000000000.00"},
	} {
		at, _ := time.Parse(time.RFC3339, m.at)
		recs = append(recs, storage.Record{Table: postgres.RegisterTable("Cash"), ID: "00000000-0000-4000-8000-00000000030" + string(rune('1'+i)), Fields: map[string]any{
			"recorder_id": "00000000-0000-4000-8000-00000000040" + string(rune('1'+i)), "recorder_type": "Receipt", "line_no": int64(1),
			"period": at, "movement_kind": m.kind, "item": item, "amount": m.amount,
		}})
	}
	single := []storage.Record{recs[0], recs[2]} // siğmaydigan son yakka: hisobda toşiş yöq, faqat matndan songa ötişda
	const cols = `b.amount_opening AS o, b.amount_receipt AS r, b.amount_expense AS e, b.amount_closing AS c`
	dates := map[string]string{"From": "2026-02-01T00:00:00Z", "To": "2026-02-28T00:00:00Z", "All": "2026-01-01T00:00:00Z"}
	byMonth := `SELECT ` + cols + ` FROM Register.Cash.BalanceAndTurnover(&All, &To, month) AS b ORDER BY b.period`
	for _, c := range []struct {
		qcase
		recs []storage.Record
	}{
		{qcase{name: "qoldiq", src: `SELECT b.amount_balance AS q FROM Register.Cash.Balance(NULL) AS b`, want: "60000000000000005.01"}, recs},
		{qcase{name: "qoldiq sanaga", src: `SELECT b.amount_balance AS q FROM Register.Cash.Balance(&From) AS b`, want: "160000000000000000.01"}, recs},
		{qcase{name: "aylanma", src: `SELECT b.amount_receipt AS r, b.amount_turnover AS t FROM Register.Cash.Turnover(&All, &To) AS b`, want: "160000000000000005.01 | 60000000000000005.01"}, recs},
		{qcase{name: "qoldiq va aylanma", src: `SELECT ` + cols + ` FROM Register.Cash.BalanceAndTurnover(&From, &To) AS b`,
			want: "160000000000000000.01 | 5.00 | 100000000000000000.00 | 60000000000000005.01"}, recs},
		{qcase{name: "oy böyiça, fevral", src: `SELECT ` + cols + ` FROM Register.Cash.BalanceAndTurnover(&From, &To, month) AS b`,
			want: "160000000000000000.01 | 5.00 | 100000000000000000.00 | 60000000000000005.01"}, recs},
		{qcase{name: "oy böyiça, hammasi", src: byMonth,
			want: "0.00 | 160000000000000000.01 | 0.00 | 160000000000000000.01\n160000000000000000.01 | 5.00 | 100000000000000000.00 | 60000000000000005.01"}, recs},
		{qcase{name: "oy böyiça, bitta katta son", src: byMonth,
			want: "0.00 | 100000000000000000.01 | 0.00 | 100000000000000000.01"}, single},
	} {
		plan, err := Prepare(c.src, reg)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		args := map[string]any{}
		for n, v := range dates {
			if strings.Contains(c.src, "&"+n) {
				args[n] = v
			}
		}
		for _, b := range setupVirtual(t, reg, c.recs) {
			res, err := b.eng.RunQuery(context.Background(), plan, args, storage.QueryOptions{})
			var ve *storage.ValueError
			if err != nil {
				if !strings.HasPrefix(b.name, "sqlite") || !errors.As(err, &ve) {
					t.Errorf("%s [%s]: %v", c.name, b.name, err)
				}
				continue
			}
			_, got, _ := strings.Cut(dumpRows(res), "\n")
			if got != c.want {
				t.Errorf("%s [%s]:\n%s\nkutilgan:\n%s", c.name, b.name, got, c.want)
			}
		}
	}
}
