package document

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Hisoblanadigan maydonlar va required_when (2026-12-07): server hisoblaydi (mijoz qiymati e'tiborsiz), tahrirda
// faqat tabel qismi o'zgarsa ham sarlavha jamisi yangilanadi, shartli majburiy maydon bo'sh bo'lsa rad etiladi.

const formulaDoc = `kind: document
name: Inv
header:
  - {name: kind, type: enum, values: [goods, service]}
  - {name: note, type: string, length: 50, optional: true, required_when: [{field: kind, equals: goods}]}
  - {name: rate, type: decimal, precision: 5, scale: 2}
  - {name: total, type: decimal, precision: 18, scale: 2, formula: "sum(rows.amount)"}
  - {name: vat, type: decimal, precision: 18, scale: 2, formula: "total * rate / (100 + rate)"}
  - {name: lines, type: int, formula: "sum(rows.one)"}
tabular_sections:
  rows:
    - {name: quantity, type: decimal, precision: 15, scale: 3}
    - {name: price, type: decimal, precision: 15, scale: 2}
    - {name: amount, type: decimal, precision: 18, scale: 2, formula: "quantity * price"}
    - {name: one, type: int, formula: "1"}
`

func formulaSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{"documents/inv.yaml": {Data: []byte(formulaDoc)}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_Formulas(t *testing.T) {
	reg := formulaSchema(t)
	e, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "f.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlite.ApplyDDL(context.Background(), e.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	runFormulas(t, e, reg)
}

func TestIntegration_Formulas(t *testing.T) {
	db := testDB(t)
	reg := formulaSchema(t)
	freshSchema(t, db, reg)
	runFormulas(t, postgres.NewEngine(db), reg)
}

func runFormulas(t *testing.T, e storage.Engine, reg *metadata.SchemaRegistry) {
	ctx := context.Background()
	doc, _ := reg.Document("Inv")
	// Mijoz amount va total yubormaydi; required_when: kind=service - note shart emas.
	id, err := Create(ctx, e, doc, map[string]any{"kind": "service", "rate": "12.00"}, map[string][]map[string]any{"rows": {
		{"quantity": "2.500", "price": "1000.10"},
		{"quantity": "1.000", "price": "0.05"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	get := func() (map[string]any, []storage.Record) {
		h, err := e.Find(ctx, storage.Query{Table: postgres.DocumentTable("Inv"), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}})
		if err != nil || len(h) != 1 {
			t.Fatalf("find: %v %v", err, h)
		}
		rows, err := e.Find(ctx, storage.Query{Table: postgres.DocumentSectionTable("Inv", "rows"), Where: []storage.Condition{{Column: "doc_id", Op: storage.OpEq, Value: id}}, OrderBy: []string{"line_no"}})
		if err != nil {
			t.Fatal(err)
		}
		return h[0].Fields, rows
	}
	dec := func(v any) string { return metadata.ValueString(v) }
	h, rows := get()
	// 2.5 * 1000.10 = 2500.25; 1 * 0.05 = 0.05; jami 2500.30; QQS 2500.30*12/112 = 267.889... -> 267.89
	if dec(rows[0].Fields["amount"]) != "2500.25" || dec(rows[1].Fields["amount"]) != "0.05" {
		t.Errorf("qator summalari: %v %v", rows[0].Fields["amount"], rows[1].Fields["amount"])
	}
	if dec(h["total"]) != "2500.30" || dec(h["vat"]) != "267.89" || dec(h["lines"]) != "2" {
		t.Errorf("sarlavha: total=%v vat=%v lines=%v", h["total"], h["vat"], h["lines"])
	}

	// Faqat tabel qismi o'zgaradi - jami ham yangilanadi; mijoz yuborgan amount e'tiborsiz.
	if err := Update(ctx, e, doc, id, nil, map[string][]map[string]any{"rows": {{"quantity": "3.000", "price": "10.00", "amount": "999.00"}}}); err != nil {
		t.Fatal(err)
	}
	h, rows = get()
	if len(rows) != 1 || dec(rows[0].Fields["amount"]) != "30.00" || dec(h["total"]) != "30.00" || dec(h["vat"]) != "3.21" || dec(h["lines"]) != "1" {
		t.Errorf("tahrirdan keyin: rows=%v total=%v vat=%v lines=%v", rows, h["total"], h["vat"], h["lines"])
	}
	// Faqat sarlavha (stavka) o'zgaradi - QQS bazadagi qatorlar bo'yicha qayta hisoblanadi.
	if err := Update(ctx, e, doc, id, map[string]any{"rate": "20.00"}, nil); err != nil {
		t.Fatal(err)
	}
	if h, _ = get(); dec(h["vat"]) != "5.00" || dec(h["total"]) != "30.00" {
		t.Errorf("stavka o'zgargach: total=%v vat=%v", h["total"], h["vat"])
	}

	// required_when: kind=goods bo'lsa note shart.
	_, err = Create(ctx, e, doc, map[string]any{"kind": "goods", "rate": "0"}, nil)
	if !errors.Is(err, ErrRequiredWhen) {
		t.Errorf("goods + note yo'q: %v", err)
	}
	if _, err := Create(ctx, e, doc, map[string]any{"kind": "goods", "rate": "0", "note": "ok"}, nil); err != nil {
		t.Errorf("goods + note: %v", err)
	}
	// Tahrirda: kind goods'ga o'tadi, note bo'sh - rad etiladi (joriy qiymatlar bilan birlashtiriladi).
	if err := Update(ctx, e, doc, id, map[string]any{"kind": "goods"}, nil); !errors.Is(err, ErrRequiredWhen) {
		t.Errorf("tahrir goods + note yo'q: %v", err)
	}
	// Nolga bo'lish - aniq xato, hech narsa yozilmaydi.
	if _, err := Create(ctx, e, doc, map[string]any{"kind": "service", "rate": "-100"}, nil); err == nil {
		t.Error("100 + rate = 0 - nolga bo'lish xato bo'lishi kerak")
	}
}
