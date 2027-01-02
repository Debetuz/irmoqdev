package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Registr hisoboti yig'indisi bazada hisoblanadi (O145): natija harakatlarni öqib yig'iş bilan bir xil, harakatlar
// reportMaxRows dan köp bölsa ham hisobot oçiladi (avval "filtr bering" xatosi edi).

func TestSQLite_ReportGroupedInDB(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { srv = s })
	runReportGrouped(t, ts, srv, `printf('%08x-%04x-4000-8000-%012d', abs(random()) % 4294967296, abs(random()) % 65536, abs(random()) % 1000000000000)`, "WITH RECURSIVE n(v) AS (SELECT 1 UNION ALL SELECT v + 1 FROM n WHERE v < 60)")
}

func TestIntegration_ReportGroupedInDB(t *testing.T) {
	var srv *Server
	ts := testServerPostgresSavdoWith(t, func(s *Server) { srv = s })
	runReportGrouped(t, ts, srv, "gen_random_uuid()", "WITH n(v) AS (SELECT generate_series(1, 60))")
}

func runReportGrouped(t *testing.T, ts *httptest.Server, srv *Server, newID, numbers string) {
	e := newSavdoEnv(t, ts)
	ctx := context.Background()
	mk := func(cat string, body map[string]any) string {
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/"+cat, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, resp.StatusCode, got)
		}
		return got["id"].(string)
	}
	customers := []string{e.partner, mk("Counterparties", map[string]any{"title": "Ikkinçi", "tin": "223456789"}), mk("Counterparties", map[string]any{"title": "Uçinçi", "tin": "323456789"})}
	orgs, err := srv.Store.Find(ctx, storage.Query{Table: postgres.CatalogTable("Organizations"), Limit: 1})
	if err != nil || len(orgs) != 1 {
		t.Fatalf("taşkilot: %v %v", orgs, err)
	}
	org := orgs[0].ID

	// Ikki yönaliş, manfiy va nol summa, oy çegarasidagi soniya ulushlari.
	rnd := rand.New(rand.NewSource(7))
	table := postgres.RegisterTable("GrossProfit")
	var recs []storage.Record
	for i := 0; i < 2000; i++ {
		at := time.Date(2026, time.Month(1+rnd.Intn(8)), 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(rnd.Intn(3)-1) * time.Millisecond)
		if i%2 == 0 {
			at = at.Add(time.Duration(rnd.Intn(28*24)) * time.Hour)
		}
		kind := metadata.MovementReceipt
		if rnd.Intn(4) == 0 {
			kind = metadata.MovementExpense
		}
		recs = append(recs, storage.Record{Table: table, ID: uuid.NewString(), Fields: map[string]any{
			"recorder_id": uuid.NewString(), "recorder_type": "Sale", "line_no": i, "period": at, "movement_kind": kind,
			"item": e.item, "customer": customers[rnd.Intn(3)], "org": org, "variant": nil,
			"quantity": fmt.Sprintf("%d.%03d", rnd.Intn(50), rnd.Intn(1000)), "revenue": fmt.Sprintf("%d.%02d", rnd.Intn(99999)-20000, rnd.Intn(100)), "cost": fmt.Sprintf("%d.%02d", rnd.Intn(99999), rnd.Intn(100))}})
	}
	// 2025-yil: uç xaridorning foydasi teng - saralaşda tartibni birinçi harakat hal qiladi.
	for i, c := range slices.Backward(slices.Sorted(slices.Values(customers))) {
		recs = append(recs, storage.Record{Table: table, ID: uuid.NewString(), Fields: map[string]any{
			"recorder_id": uuid.NewString(), "recorder_type": "Sale", "line_no": 0, "period": time.Date(2025, 3, 9-i, 0, 0, 0, 0, time.UTC), "movement_kind": metadata.MovementReceipt,
			"item": e.item, "customer": c, "org": org, "variant": nil, "quantity": "1.000", "revenue": "1000000.50", "cost": "7.25"}})
	}
	tx, err := srv.Store.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.BulkInsert(ctx, table, recs); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	from, _ := time.Parse(time.RFC3339, "2026-03-01T00:00:00Z")
	eq := func(col string, v any) storage.Condition {
		return storage.Condition{Column: col, Op: storage.OpEq, Value: v}
	}
	filters := map[string][]storage.Condition{
		"hammasi":  nil,
		"xaridor":  {eq("customer", customers[1])},
		"davr":     {{Column: "period", Op: storage.OpGte, Value: from}, {Column: "period", Op: storage.OpLte, Value: from.AddDate(0, 2, 0)}},
		"ikki rol": {{Column: "customer", Op: storage.OpIn, Value: customers[:2]}}, // qator çeklovi şunday keladi (rls.go)
		"yönaliş":  {eq("movement_kind", "expense")},
		"böş":      {eq("customer", uuid.NewString())},
		"teng":     {{Column: "period", Op: storage.OpLte, Value: time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)}},
	}
	reports := map[string]*metadata.ReportDef{}
	variant := func(name string, by, totals []string, pivot ...string) {
		rep, err := srv.reg().Reports[name].Regroup(by, totals)
		if err == nil && pivot != nil {
			rep, err = rep.WithPivot(pivot[0], pivot[1])
		}
		if err != nil {
			t.Fatal(err)
		}
		reports[fmt.Sprint(name, by, pivot)] = rep
	}
	reports["SalesByMonth"], reports["ProfitByCustomer"] = srv.reg().Reports["SalesByMonth"], srv.reg().Reports["ProfitByCustomer"]
	for _, unit := range []string{"day", "month", "year"} {
		variant("SalesByMonth", []string{"customer", "period:" + unit}, []string{"revenue"})
	}
	variant("SalesByMonth", []string{"customer", "period:month"}, []string{"revenue"}, "period", "revenue")
	variant("ProfitByCustomer", []string{"variant", "item"}, []string{"quantity", "cost"})
	reg := srv.reg().Registers["GrossProfit"]
	for rn, rep := range reports {
		for fn, where := range filters {
			old, err := srv.Store.Find(ctx, storage.Query{Table: table, Where: where, OrderBy: []string{"period", "id"}})
			if err != nil {
				t.Fatal(err)
			}
			fast, n, ok, err := srv.groupedInDB(ctx, rep, where)
			if !ok {
				t.Errorf("%s / %s: bazada yig'ilmadi: %v", rn, fn, err)
				continue
			}
			signRegisterResources(reg, old)
			signRegisterResources(reg, fast)
			want, _, err := buildReportResult(rep, old, len(old), nil)
			if err != nil {
				t.Fatal(err)
			}
			got, _, err := buildReportResult(rep, fast, n, nil)
			if err != nil {
				t.Fatal(err)
			}
			w, _ := json.Marshal(want)
			g, _ := json.Marshal(got)
			if string(w) != string(g) {
				t.Errorf("%s / %s farq:\n eski %.400s\n yangi %.400s", rn, fn, w, g)
			}
		}
	}

	// Kasr filtri harakatlarni öqigandagidek işlaydi (SQLite uni ustun aniqligiga yaxlitlaydi).
	dec := []storage.Condition{eq("revenue", "1000000.501")}
	old, err := srv.Store.Find(ctx, storage.Query{Table: table, Where: dec})
	if err != nil {
		t.Fatal(err)
	}
	if _, b := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/ProfitByCustomer?revenue=1000000.501", nil); b["source_rows"] != float64(len(old)) {
		t.Errorf("kasr filtri: %v qator, kutilgan %d", b["source_rows"], len(old))
	}
	// Vaqt tugasa xato qaytadi, harakatlar qayta öqilmaydi.
	late, cancel := context.WithDeadline(ctx, time.Now().Add(-time.Second))
	defer cancel()
	if _, _, ok, err := srv.groupedInDB(late, reports["ProfitByCustomer"], nil); ok || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("vaqt tugadi: %v %v", ok, err)
	}

	// 122 183 harakat: avval xato edi.
	get := func(path string) map[string]any {
		t.Helper()
		start := time.Now()
		resp, b := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/"+path, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %v", path, resp.StatusCode, b)
		}
		t.Logf("%s: %v qator, %v", path, b["source_rows"], time.Since(start).Round(time.Millisecond))
		return b
	}
	before := get("ProfitByCustomer")
	var db *sql.DB = srv.Store.(interface{ DB() *sql.DB }).DB()
	cols := "recorder_id, recorder_type, line_no, period, movement_kind, item, customer, org, variant, quantity, revenue, cost, created_at"
	if _, err := db.ExecContext(ctx, numbers+" INSERT INTO "+table+" (id, "+cols+") SELECT "+newID+", "+cols+" FROM "+table+" m CROSS JOIN n"); err != nil {
		t.Fatal(err)
	}
	after := get("ProfitByCustomer")
	if after["source_rows"] != float64(len(recs)*61) {
		t.Errorf("manba qatorlari: %v", after["source_rows"])
	}
	a, _ := toDecimal(before["totals"].(map[string]any)["revenue"])
	b, _ := toDecimal(after["totals"].(map[string]any)["revenue"])
	if a.IsZero() || !a.Mul(decimal.NewFromInt(61)).Equal(b) {
		t.Errorf("jami: %s x 61 != %s", a, b)
	}
	get("SalesByMonth?period__from=" + url.QueryEscape("2026-03-01T00:00:00Z"))

	// 50 001 kun, har birida kirim va çiqim: bazadan 100 002 qator keladi, guruhlar esa çegaradan kam.
	day := "datetime('2030-01-01', '+' || v || ' days')"
	if strings.Contains(numbers, "generate_series") {
		day = "TIMESTAMPTZ '2030-01-01 00:00:00+00' + v * INTERVAL '1 day'"
	} else {
		day = "strftime('%Y-%m-%dT%H:%M:%fZ', " + day + ")"
	}
	days := strings.NewReplacer("v < 60", "v < 50001", "1, 60", "1, 50001").Replace(numbers + " INSERT INTO " + table + " (id, " + cols + ") SELECT " + newID +
		", recorder_id, recorder_type, line_no, " + day + ", k.kind, item, customer, org, variant, quantity, revenue, cost, created_at FROM " +
		"(SELECT * FROM " + table + " LIMIT 1) m CROSS JOIN n CROSS JOIN (SELECT 'receipt' AS kind UNION ALL SELECT 'expense') k")
	if _, err := db.ExecContext(ctx, days); err != nil {
		t.Fatal(err)
	}
	if b := get("SalesByMonth?_group=period:day&_totals=revenue&period__from=" + url.QueryEscape("2030-01-01T00:00:00Z")); b["source_rows"] != float64(100002) || len(b["rows"].([]any)) != 50001 {
		t.Errorf("50 001 kun: %v harakat, %d qator", b["source_rows"], len(b["rows"].([]any)))
	}
}
