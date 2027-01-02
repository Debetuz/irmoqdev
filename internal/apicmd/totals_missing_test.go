package apicmd

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"
)

// Jamlanma (`totals`) keyin yoqilgan: eski bazada uning jadvali yöq. Server uni özi yaratadi va harakatlardan töldiradi, -totals
// buyruqlari ham işlaydi (O202). Avval server "jadval yöq" xatosi bilan oçilmasdi.
func TestRun_TotalsEnabledLater(t *testing.T) {
	schema := func(totals string) string {
		return writeSchema(t, map[string]string{
			"stock.yaml": "kind: register\nname: Stock\ntype: balance\n" + totals + "dimensions:\n  - {name: code, type: string, length: 20}\nlock_order: [code]\n" +
				"resources:\n  - {name: qty, type: decimal, precision: 15, scale: 3}\n",
			"chart.yaml":  "kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: cash, code: \"5010\", title: A}\n  - {name: capital, code: \"8500\", title: B}\n",
			"ledger.yaml": "kind: accounting_register\nname: Journal\nchart: Main\n" + totals + "resources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n",
		})
	}
	const on = "totals: {enabled: true}\n"
	for _, cmd := range []string{"", "check", "rebuild"} {
		t.Run("totals="+cmd, func(t *testing.T) {
			eachBackend(t, func(t *testing.T, backend, dsn string, db *sql.DB) {
				if err := run(context.Background(), schema(""), backend, dsn, "", "uz-Latn", true, "check", ""); err != nil {
					t.Fatal(err)
				}
				const at = "2026-01-05T09:00:00.000000000Z"
				if _, err := db.Exec("INSERT INTO register_stock (id, line_no, code, qty, period, movement_kind, recorder_type, recorder_id, created_at) VALUES " +
					"('01a2ba99-2dc8-785a-9b44-4a90e610fd05', 1, 'A', '7.500', '" + at + "', 'receipt', 'X', '01a2ba99-2dc8-785a-9b44-4a90e610fd06', '" + at + "')"); err != nil {
					t.Fatal(err)
				}
				switch cmd {
				case "rebuild":
					if err := run(context.Background(), schema(on), backend, dsn, "", "uz-Latn", false, cmd, ""); err != nil {
						t.Fatal(err)
					}
				case "check": // faqat solişturadi: jadval yaratildi, hali tölmagan
					if err := run(context.Background(), schema(on), backend, dsn, "", "uz-Latn", false, cmd, ""); err == nil || !strings.Contains(err.Error(), "-totals rebuild") {
						t.Fatalf("tölmagan jamlanma aytilişi kerak: %v", err)
					}
					return
				}
				var qty float64
				if cmd == "" {
					ctx, cancel := context.WithCancel(context.Background())
					defer cancel()
					done := make(chan error, 1)
					go func() { done <- run(ctx, schema(on), backend, dsn, "127.0.0.1:0", "uz-Latn", false, "", "") }()
					for end := time.Now().Add(15 * time.Second); qty == 0 && len(done) == 0 && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
						_ = db.QueryRow("SELECT qty FROM totals_stock WHERE code = 'A'").Scan(&qty) // jadval hali yöq bölişi mumkin
					}
					cancel()
					if err := <-done; err != nil {
						t.Fatal(err)
					}
				} else if err := db.QueryRow("SELECT qty FROM totals_stock WHERE code = 'A'").Scan(&qty); err != nil {
					t.Fatal(err)
				}
				if qty != 7.5 {
					t.Errorf("jamlanma: %v, 7.5 kutilgan", qty)
				}
				var n int
				if err := db.QueryRow("SELECT COUNT(*) FROM ltotals_journal").Scan(&n); err != nil {
					t.Errorf("buxgalteriya registri jamlanmasi: %v", err)
				}
			})
		})
	}
}
