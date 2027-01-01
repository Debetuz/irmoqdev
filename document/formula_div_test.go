package document

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/formula"
	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Formulada nolga böliş (C-F54, loyiha qarori 2026-12-27): ixtiyoriy maydon böş qoladi va hujjat saqlanadi, majburiy maydonda
// saqlaş rad etiladi va qaysi maydon ekani aytiladi. Böş maydon keyingi formulada va jamida nol.
const divDoc = `kind: document
name: Div
header:
  - {name: months, type: int}
  - {name: total, type: decimal, precision: 18, scale: 2, formula: "sum(rows.amount)"}
  - {name: monthly, type: decimal, precision: 18, scale: 2, optional: true, formula: "round(total / months, 2)"}
  - {name: twice, type: decimal, precision: 18, scale: 2, formula: "monthly * 2 + 1"}
  - {name: units, type: int, optional: true, formula: "total / months"}
  - {name: sum_unit, type: decimal, precision: 18, scale: 2, formula: "sum(rows.unit)"}
tabular_sections:
  rows:
    - {name: amount, type: decimal, precision: 18, scale: 2}
    - {name: quantity, type: decimal, precision: 15, scale: 3}
    - {name: unit, type: decimal, precision: 18, scale: 2, optional: true, formula: "amount / quantity"}
`

const divStrictDoc = `kind: document
name: Strict
header:
  - {name: total, type: decimal, precision: 18, scale: 2}
  - {name: months, type: int}
  - {name: monthly, type: decimal, precision: 18, scale: 2, formula: "total / months"}
tabular_sections:
  rows:
    - {name: amount, type: decimal, precision: 18, scale: 2}
    - {name: quantity, type: decimal, precision: 15, scale: 3}
    - {name: unit, type: decimal, precision: 18, scale: 2, formula: "amount / quantity"}
`

func divSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{"documents/div.yaml": {Data: []byte(divDoc)}, "documents/strict.yaml": {Data: []byte(divStrictDoc)}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_FormulaDivByZero(t *testing.T) {
	reg := divSchema(t)
	e, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "d.db"))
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
	runFormulaDivByZero(t, e, reg)
}

func TestIntegration_FormulaDivByZero(t *testing.T) {
	db := testDB(t)
	reg := divSchema(t)
	freshSchema(t, db, reg)
	runFormulaDivByZero(t, postgres.NewEngine(db), reg)
}

func runFormulaDivByZero(t *testing.T, e storage.Engine, reg *metadata.SchemaRegistry) {
	ctx := context.Background()
	doc, _ := reg.Document("Div")
	id, err := Create(ctx, e, doc, map[string]any{"months": int64(0)}, map[string][]map[string]any{"rows": {
		{"amount": "100.00", "quantity": "0"},
		{"amount": "50.00", "quantity": "4.000"},
	}})
	if err != nil {
		t.Fatalf("ixtiyoriy maydonda nolga böliş saqlaşni töxtatdi: %v", err)
	}
	check := func(what string, want map[string]string, units ...string) {
		t.Helper()
		h, err := e.Find(ctx, storage.Query{Table: postgres.DocumentTable("Div"), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}})
		if err != nil || len(h) != 1 {
			t.Fatalf("%s: %v %v", what, err, h)
		}
		val := func(v any) string {
			if v == nil {
				return "NULL"
			}
			return metadata.ValueString(v)
		}
		for k, w := range want {
			if got := val(h[0].Fields[k]); got != w {
				t.Errorf("%s: %s = %s, kutilgan %s", what, k, got, w)
			}
		}
		rows, err := e.Find(ctx, storage.Query{Table: postgres.DocumentSectionTable("Div", "rows"), Where: []storage.Condition{{Column: "doc_id", Op: storage.OpEq, Value: id}}, OrderBy: []string{"line_no"}})
		if err != nil || len(rows) != len(units) {
			t.Fatalf("%s: qatorlar %v %v", what, err, rows)
		}
		for i, w := range units {
			if got := val(rows[i].Fields["unit"]); got != w {
				t.Errorf("%s: %d-qator unit = %s, kutilgan %s", what, i+1, got, w)
			}
		}
	}
	check("yaratiş", map[string]string{"total": "150.00", "monthly": "NULL", "twice": "1.00", "units": "NULL", "sum_unit": "12.50"}, "NULL", "12.50")
	// Böluvçi kiritilgaç hisoblanadi, yana nol bölsa eski son qolib ketmaydi.
	if err := Update(ctx, e, doc, id, map[string]any{"months": int64(3)}, nil); err != nil {
		t.Fatal(err)
	}
	check("böluvçi 3", map[string]string{"monthly": "50.00", "twice": "101.00", "units": "50"}, "NULL", "12.50")
	if err := Update(ctx, e, doc, id, map[string]any{"months": int64(0)}, map[string][]map[string]any{"rows": {{"amount": "7.00", "quantity": "0"}}}); err != nil {
		t.Fatal(err)
	}
	check("böluvçi yana nol", map[string]string{"total": "7.00", "monthly": "NULL", "twice": "1.00", "units": "NULL", "sum_unit": "0.00"}, "NULL")

	strict, _ := reg.Document("Strict")
	refused := func(what string, err error, field, section string, row int) {
		t.Helper()
		var fe *FieldError
		if !errors.Is(err, formula.ErrDivByZero) || !errors.As(err, &fe) {
			t.Errorf("%s: maydon xatosi kutilgan edi: %v", what, err)
			return
		}
		if fe.Object != "Strict" || fe.Field != field || fe.Section != section || fe.Row != row || fe.Reason != ReasonDivByZero || !strings.Contains(err.Error(), field) {
			t.Errorf("%s: %+v: %v", what, fe, err)
		}
	}
	good := map[string][]map[string]any{"rows": {{"amount": "1.00", "quantity": "1"}}}
	_, err = Create(ctx, e, strict, map[string]any{"total": "10.00", "months": int64(0)}, good)
	refused("majburiy sarlavha maydoni", err, "monthly", "", 0)
	_, err = Create(ctx, e, strict, map[string]any{"total": "10.00", "months": int64(1)}, map[string][]map[string]any{"rows": {{"amount": "1.00", "quantity": "1"}, {"amount": "1.00", "quantity": "0"}}})
	refused("majburiy qator maydoni", err, "unit", "rows", 2)
	if n, err := e.Count(ctx, storage.Query{Table: postgres.DocumentTable("Strict")}); err != nil || n != 0 {
		t.Errorf("rad etilgan hujjat saqlanib qoldi: %d, %v", n, err)
	}
	sid, err := Create(ctx, e, strict, map[string]any{"total": "10.00", "months": int64(2)}, good)
	if err != nil {
		t.Fatal(err)
	}
	refused("tahrir: sarlavha", Update(ctx, e, strict, sid, map[string]any{"months": int64(0)}, nil), "monthly", "", 0)
	refused("tahrir: qator", Update(ctx, e, strict, sid, nil, map[string][]map[string]any{"rows": {{"amount": "1.00", "quantity": "0"}}}), "unit", "rows", 1)
}
