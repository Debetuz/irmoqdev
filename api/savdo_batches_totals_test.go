package api

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

// Partiyalar registri jamlanmadan öqiladi; jamlanmasi hali yöq eski baza oçilganda u harakatlardan töldiriladi va tannarx
// özgarmaydi (O139).
func TestSavdo_BatchesTotalsFilled(t *testing.T) {
	for _, pg := range []bool{false, true} {
		t.Run(fmt.Sprintf("pg=%v", pg), func(t *testing.T) {
			e, srv := savdoStore(t, pg)
			if !srv.reg().Registers["Batches"].Totals {
				t.Fatal("Batches: jamlanma yoqilmagan")
			}
			e.mustPost("Purchase", e.doc("Purchase", "10", "100.00"), "2026-01-05T09:00:00Z")
			e.mustPost("Purchase", e.doc("Purchase", "10", "120.00"), "2026-02-09T09:00:00Z")
			e.mustPost("Sale", e.doc("Sale", "4", "150.00"), "2026-02-10T09:00:00Z")
			st := srv.Store.(interface {
				DB() *sql.DB
				SyncTotals(context.Context) error
				CheckTotals(context.Context) ([]storage.TotalsMismatch, error)
			})
			if _, err := st.DB().Exec("DELETE FROM totals_batches"); err != nil { // jamlanma yoqilmagan eski baza
				t.Fatal(err)
			}
			if err := st.SyncTotals(context.Background()); err != nil {
				t.Fatal(err)
			}
			var n int
			if err := st.DB().QueryRow("SELECT COUNT(*) FROM totals_batches").Scan(&n); err != nil || n == 0 {
				t.Fatalf("jamlanma tölmadi: %d %v", n, err)
			}
			if bad, err := st.CheckTotals(context.Background()); err != nil || len(bad) > 0 {
				t.Fatalf("jamlanma harakatlardan farq qiladi: %v %v", bad, err)
			}
			// Birinçi partiyadan 6 dona (600.00) va ikkinçisidan 2 dona (240.00).
			sale := e.doc("Sale", "8", "150.00")
			e.mustPost("Sale", sale, "2026-03-10T09:00:00Z")
			_, rows := doJSONArray(t, http.MethodGet, e.ts.URL+"/api/v1/registers/GrossProfit?recorder_id="+sale, nil)
			var cost string
			for _, r := range rows {
				if r["recorder_id"] == sale {
					cost = fmt.Sprint(r["cost"])
				}
			}
			if cost != "840.00" {
				t.Errorf("tannarx %q, kutilgan 840.00 (%v)", cost, rows)
			}
			if bad, err := st.CheckTotals(context.Background()); err != nil || len(bad) > 0 {
				t.Errorf("sotuvdan keyin jamlanma farqi: %v %v", bad, err)
			}
		})
	}
}
