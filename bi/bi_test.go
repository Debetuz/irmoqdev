package bi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	_ "github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

const biDataset = `kind: dataset
name: Sales
date_field: date
query: |
  SELECT s.date AS date, s.customer AS customer, s.amount AS amount, s.cost AS cost
  FROM Document.Sale AS s WHERE s.deleted = FALSE
measures:
  revenue: SUM(amount)
  margin: SUM(amount - cost)
  orders: COUNT(*)
  margin_pct: {expr: "margin / revenue * 100", scale: 1}
  revenue_py: PREV_YEAR(revenue)
  revenue_pp: PREV_PERIOD(revenue)
  revenue_ytd: YTD(revenue)
  growth: {expr: "(revenue - revenue_py) / revenue_py * 100", scale: 1}
  share: SHARE(SUM(amount))
  running: RUNNING(SUM(amount))
`

func biFS(dataset string) fstest.MapFS {
	return fstest.MapFS{
		"catalogs/customers.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Customers\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"documents/sale.yaml": &fstest.MapFile{Data: []byte(`kind: document
name: Sale
header:
  - {name: customer, type: ref, ref: Catalog.Customers}
  - {name: amount, type: decimal, precision: 18, scale: 2}
  - {name: cost, type: decimal, precision: 18, scale: 2}
`)},
		"datasets/sales.yaml": &fstest.MapFile{Data: []byte(dataset)},
	}
}

const (
	cA = "00000000-0000-4000-8000-0000000000a1"
	cB = "00000000-0000-4000-8000-0000000000b2"
)

type backend struct {
	name string
	eng  storage.Engine
}

func setup(t *testing.T) (*metadata.SchemaRegistry, []backend) {
	t.Helper()
	reg, err := metadata.LoadFS(biFS(biDataset), ".")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	ts := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	recs := []storage.Record{
		{Table: postgres.CatalogTable("Customers"), ID: cA, Fields: map[string]any{"title": "Alfa"}},
		{Table: postgres.CatalogTable("Customers"), ID: cB, Fields: map[string]any{"title": "Beta"}},
	}
	sales := []struct{ id, cust, date, amount, cost string }{
		{"1", cA, "2025-03-10T10:00:00Z", "100.00", "60.00"}, {"2", cA, "2026-01-15T10:00:00Z", "200.00", "150.00"},
		{"3", cA, "2026-03-05T10:00:00Z", "300.00", "200.00"}, {"4", cB, "2025-03-20T10:00:00Z", "50.00", "10.00"},
		{"5", cB, "2026-03-25T10:00:00Z", "100.00", "50.00"},
	}
	for _, s := range sales {
		recs = append(recs, storage.Record{Table: postgres.DocumentTable("Sale"), ID: "00000000-0000-4000-8000-00000000020" + s.id,
			Fields: map[string]any{"customer": s.cust, "amount": s.amount, "cost": s.cost, "date": ts(s.date), "created_at": ts(s.date), "updated_at": ts(s.date)}})
	}
	sq, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "bi.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sq.Close() })
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlite.ApplyDDL(ctx, sq.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	out := []backend{{"sqlite", sq}}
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
			t.Fatal(err)
		}
		out = append(out, backend{"postgres", postgres.NewEngine(db)})
	}
	for _, b := range out {
		for _, r := range recs {
			if err := b.eng.Insert(ctx, r); err != nil {
				t.Fatalf("%s: %v", b.name, err)
			}
		}
	}
	return reg, out
}

func month(y int, m time.Month) *Period {
	s := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	return &Period{Start: s, End: s.AddDate(0, 1, 0), Unit: "month"}
}

func dump(res *Result) string {
	var b strings.Builder
	for i, r := range res.Rows {
		if i > 0 {
			b.WriteString("\n")
		}
		for j, v := range r {
			if j > 0 {
				b.WriteString(" | ")
			}
			switch x := v.(type) {
			case nil:
				b.WriteString("NULL")
			case time.Time:
				b.WriteString(x.UTC().Format("2006-01"))
			default:
				b.WriteString(fmt.Sprint(x))
			}
		}
	}
	return b.String()
}

func TestRun(t *testing.T) {
	reg, backends := setup(t)
	ds := reg.Datasets["Sales"]
	q1 := Period{Start: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC), Unit: "quarter"}
	cases := []struct {
		name string
		req  Request
		want string
	}{
		{"KPI: qiymat, marja, ötgan yil, ötgan davr, YTD, ösiş", Request{Period: month(2026, 3),
			Measures: []string{"revenue", "margin", "orders", "margin_pct", "revenue_py", "revenue_pp", "revenue_ytd", "growth"}},
			"400.00 | 150.00 | 2 | 37.5 | 150.00 | NULL | 600.00 | 166.7"},
		{"mijoz böyiça, ulush, ötgan yil", Request{Period: month(2026, 3), Dimensions: []string{"customer"}, Measures: []string{"revenue", "share", "revenue_py"},
			Sort: []Sort{{Key: "revenue", Desc: true}}},
			cA + " | 300.00 | 0.750000 | 100.00\n" + cB + " | 100.00 | 0.250000 | 50.00"},
		{"oylar, yiğma jami, ötgan yil (sana ölçovi surilgan)", Request{Period: &q1, Dimensions: []string{"date:month"}, Measures: []string{"revenue", "running", "revenue_py"}},
			"2026-01 | 200.00 | 200.00 | NULL\n2026-03 | 400.00 | 600.00 | 150.00"},
		{"filtr eq", Request{Dimensions: []string{"date:year"}, Measures: []string{"revenue"}, Filters: []Filter{{Field: "customer", Op: "eq", Value: cB}}},
			"2025-01 | 50.00\n2026-01 | 100.00"},
		{"filtr in va gte, davrsiz", Request{Measures: []string{"orders", "revenue"}, Filters: []Filter{{Field: "customer", Op: "in", Values: []any{cA, cB}}, {Field: "amount", Op: "gte", Value: "200"}}},
			"2 | 500.00"},
		{"ölçov kesimi va limit", Request{Dimensions: []string{"customer", "date:year"}, Measures: []string{"revenue"}, Sort: []Sort{{Key: "revenue", Desc: true}}, Limit: 1},
			cA + " | 2026-01 | 500.00"},
	}
	for _, c := range cases {
		var first string
		for i, b := range backends {
			res, err := Run(context.Background(), b.eng, reg, ds, c.req)
			if err != nil {
				t.Errorf("%s [%s]: %v", c.name, b.name, err)
				continue
			}
			got := dump(res)
			if got != c.want {
				t.Errorf("%s [%s]:\n got: %s\nwant: %s", c.name, b.name, got, c.want)
			}
			if i == 0 {
				first = got
			} else if got != first {
				t.Errorf("%s: backend'lar farq qiladi", c.name)
			}
		}
	}
	// Ustunlar: ölçov, ko'rsatkiç turi va shkalasi.
	res, err := Run(context.Background(), backends[0].eng, reg, ds, Request{Period: month(2026, 3), Dimensions: []string{"customer"}, Measures: []string{"revenue", "orders", "margin_pct"}})
	if err != nil {
		t.Fatal(err)
	}
	c := res.Columns
	if c[0].Kind != "dimension" || c[0].Field.RefTarget == "" || c[1].Field.Scale != 2 || c[2].Field.Type != metadata.TypeInt64 || c[3].Field.Scale != 1 {
		t.Errorf("ustunlar: %+v", c)
	}
}

func TestRun_Errors(t *testing.T) {
	reg, backends := setup(t)
	ds := reg.Datasets["Sales"]
	cases := []struct {
		req  Request
		want string
	}{
		{Request{}, "kamida bitta"},
		{Request{Measures: []string{"nope"}}, "\"nope\""},
		{Request{Dimensions: []string{"nope"}, Measures: []string{"revenue"}}, "ölçov \"nope\""},
		{Request{Dimensions: []string{"customer:month"}, Measures: []string{"revenue"}}, "faqat sana ustunida"},
		{Request{Measures: []string{"revenue_py"}}, "davr (period)"},
		{Request{Period: month(2026, 3), Dimensions: []string{"date:month"}, Measures: []string{"revenue_pp"}}, "PREV_PERIOD sana ölçovi"},
		{Request{Period: month(2026, 3), Dimensions: []string{"date:week"}, Measures: []string{"revenue_py"}}, "month, quarter, year"},
		{Request{Measures: []string{"revenue"}, Filters: []Filter{{Field: "amount", Op: "like", Value: "1"}}}, "op \"like\""},
		{Request{Measures: []string{"revenue"}, Filters: []Filter{{Field: "x; DROP", Op: "eq", Value: "1"}}}, "bunday ustun yo'q"},
		{Request{Measures: []string{"revenue"}, Sort: []Sort{{Key: "zzz"}}}, "saralaş"},
	}
	for _, c := range cases {
		_, err := Run(context.Background(), backends[0].eng, reg, ds, c.req)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %q kutilgan, olingan: %v", c.req, c.want, err)
		}
		if err != nil && strings.Contains(c.want, "\"") && !errors.Is(err, ErrBadRequest) {
			t.Errorf("%+v: ErrBadRequest kutilgan", c.req)
		}
	}
}

func TestDatasetValidation(t *testing.T) {
	head := "kind: dataset\nname: Sales\ndate_field: date\nquery: |\n  SELECT s.date AS date, s.amount AS amount, s.customer AS customer FROM Document.Sale AS s\nmeasures:\n"
	cases := []struct{ name, body, want string }{
		{"agregatsiz", "  a: amount\n", "agregat kerak"},
		{"halqa", "  a: b + 1\n  b: a * 2\n", "halqa"},
		{"noma'lum ustun", "  a: SUM(nope)\n", "ko'rsatkiç a"},
		{"OVER", "  a: SUM(amount) OVER ()\n", "OVER"},
		{"vaqt funksiyasi argumenti", "  a: PREV_YEAR(amount)\n", "ko'rsatkiç nomi"},
		{"son emas", "  a: MAX(date)\n", "son bo'lishi kerak"},
		{"ustun nomi bilan bir xil", "  amount: SUM(amount)\n", "ustun nomi bilan bir xil"},
		{"format", "  a: {expr: \"SUM(amount)\", format: euro}\n", "format \"euro\""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := metadata.LoadFS(biFS(head+c.body), ".")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%q kutilgan, olingan: %v", c.want, err)
			}
		})
	}
	noDate := strings.Replace(head, "date_field: date\n", "", 1) + "  a: SUM(amount)\n  b: PREV_YEAR(a)\n"
	if _, err := metadata.LoadFS(biFS(noDate), "."); err == nil || !strings.Contains(err.Error(), "date_field kerak") {
		t.Errorf("date_field'siz vaqt funksiyasi: %v", err)
	}
	bad := "kind: dataset\nname: S\ndate_field: amount\nquery: |\n  SELECT s.amount AS amount FROM Document.Sale AS s WHERE s.amount > &bi_x\n"
	if _, err := metadata.LoadFS(biFS(bad), "."); err == nil || !strings.Contains(err.Error(), "date_field") || !strings.Contains(err.Error(), "bi_") {
		t.Errorf("date_field turi va bi_ parametri: %v", err)
	}
}
