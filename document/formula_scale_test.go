package document

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/formula"
	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Formula va şartli majburiylik bazaga YOZILADIGAN qiymatni köradi: maydon xonasidan ortiq kasr avval yaxlitlanadi.
// decimal(10,2) ga "0.004" berilsa bazada 0.00 turadi - 1 / divisor = 250 emas, nolga böliş.
const scaleDoc = `kind: document
name: Scale
header:
  - {name: divisor, type: decimal, precision: 10, scale: 2}
  - {name: ratio, type: decimal, precision: 18, scale: 2, optional: true, formula: "1 / divisor"}
  - {name: total, type: decimal, precision: 18, scale: 2, formula: "sum(rows.amount)"}
  - {name: note, type: string, length: 20, optional: true, required_when: [{field: divisor, gt: 0}]}
tabular_sections:
  rows:
    - {name: quantity, type: decimal, precision: 10, scale: 2}
    - {name: amount, type: decimal, precision: 18, scale: 2, formula: "quantity * 1000"}
    - {name: unit, type: decimal, precision: 18, scale: 2, optional: true, formula: "10 / quantity"}
`

const scaleStrictDoc = `kind: document
name: ScaleStrict
header:
  - {name: divisor, type: decimal, precision: 10, scale: 2}
  - {name: ratio, type: decimal, precision: 18, scale: 2, formula: "1 / divisor"}
`

func TestFormula_StoredScale(t *testing.T) {
	onBothBases(t, fstest.MapFS{"documents/a.yaml": {Data: []byte(scaleDoc)}, "documents/b.yaml": {Data: []byte(scaleStrictDoc)}}, runFormulaStoredScale)
}

// onBothBases - test avval SQLite'da, keyin PostgreSQL'da (IRMOQ_TEST_DATABASE_URL), yangi bazada.
func onBothBases(t *testing.T, files fstest.MapFS, run func(t *testing.T, e storage.Engine, reg *metadata.SchemaRegistry)) {
	t.Helper()
	reg, err := metadata.LoadFS(files, ".")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("sqlite", func(t *testing.T) {
		e, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "d.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = e.Close() })
		ddl, err := sqlite.GenerateDDL(reg)
		if err == nil {
			err = sqlite.ApplyDDL(context.Background(), e.DB(), ddl.Statements())
		}
		if err != nil {
			t.Fatal(err)
		}
		run(t, e, reg)
	})
	t.Run("postgres", func(t *testing.T) {
		db := testDB(t)
		freshSchema(t, db, reg)
		run(t, postgres.NewEngine(db), reg)
	})
}

func runFormulaStoredScale(t *testing.T, e storage.Engine, reg *metadata.SchemaRegistry) {
	ctx := context.Background()
	doc, _ := reg.Document("Scale")
	rows := func(quantity string) map[string][]map[string]any {
		return map[string][]map[string]any{"rows": {{"quantity": quantity}}}
	}
	id, err := Create(ctx, e, doc, map[string]any{"divisor": "0.004"}, rows("0.004"))
	if err != nil {
		t.Fatal(err)
	}
	check := func(what string, want map[string]string, amount, unit string) {
		t.Helper()
		val := func(v any) string {
			if v == nil {
				return "NULL"
			}
			return metadata.ValueString(v)
		}
		h, err := e.Find(ctx, storage.Query{Table: postgres.DocumentTable("Scale"), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}})
		if err != nil || len(h) != 1 {
			t.Fatalf("%s: %v %v", what, err, h)
		}
		for k, w := range want {
			if got := val(h[0].Fields[k]); got != w {
				t.Errorf("%s: %s = %s, kutilgan %s", what, k, got, w)
			}
		}
		r, err := e.Find(ctx, storage.Query{Table: postgres.DocumentSectionTable("Scale", "rows"), Where: []storage.Condition{{Column: "doc_id", Op: storage.OpEq, Value: id}}})
		if err != nil || len(r) != 1 || val(r[0].Fields["amount"]) != amount || val(r[0].Fields["unit"]) != unit {
			t.Errorf("%s: qator %+v %v, kutilgan amount=%s unit=%s", what, r, err, amount, unit)
		}
	}
	check("yaratiş", map[string]string{"divisor": "0.00", "ratio": "NULL", "total": "0.00"}, "0.00", "NULL")
	if err := Update(ctx, e, doc, id, map[string]any{"divisor": "0.005", "note": "bor"}, rows("0.005")); err != nil { // 0.01 ga yaxlitlanadi
		t.Fatal(err)
	}
	check("tahrir 0.005", map[string]string{"divisor": "0.01", "ratio": "100.00", "total": "10.00"}, "10.00", "1000.00")
	if err := Update(ctx, e, doc, id, map[string]any{"divisor": "-0.0049", "note": ""}, nil); err != nil {
		t.Fatal(err)
	}
	check("tahrir -0.0049", map[string]string{"divisor": "0.00", "ratio": "NULL", "total": "10.00"}, "10.00", "1000.00")

	header, sections := map[string]any{"divisor": "0.004"}, rows("0.004")
	if err := PreviewFormulas(doc, header, sections); err != nil || header["ratio"] != nil || header["total"] != "0.00" || sections["rows"][0]["unit"] != nil {
		t.Errorf("forma hisobi: %v %v %v", err, header, sections)
	}

	strict, _ := reg.Document("ScaleStrict")
	var fe *FieldError
	if _, err := Create(ctx, e, strict, map[string]any{"divisor": "0.004"}, nil); !errors.Is(err, formula.ErrDivByZero) || !errors.As(err, &fe) || fe.Reason != ReasonDivByZero {
		t.Errorf("majburiy maydon: %v", err)
	}
	if _, err := Create(ctx, e, strict, map[string]any{"divisor": "1e-30000000"}, nil); err == nil {
		t.Error("xavfli darajali son rad etilişi kerak")
	}
}

// Butun sonli formula natijasi int64'ga sig'masa jim boşqa son yozilmaydi: maydon xatosi, formada esa böş qoladi.
const wholeDoc = `kind: document
name: Whole
header:
  - {name: boxes, type: int}
  - {name: pieces, type: int, optional: true, formula: "boxes * 2"}
  - {name: total, type: int, formula: "sum(rows.pieces)"}
tabular_sections:
  rows:
    - {name: boxes, type: int}
    - {name: pieces, type: int, formula: "boxes * 2"}
`

func TestFormula_IntegerOverflow(t *testing.T) {
	onBothBases(t, fstest.MapFS{"documents/w.yaml": {Data: []byte(wholeDoc)}}, func(t *testing.T, e storage.Engine, reg *metadata.SchemaRegistry) {
		ctx := context.Background()
		doc, _ := reg.Document("Whole")
		const half = int64(1) << 62 // half * 2 = 2^63 - int64'dan bittaga katta
		create := func(header int64, rows ...int64) (string, error) {
			list := make([]map[string]any, len(rows))
			for i, n := range rows {
				list[i] = map[string]any{"boxes": n}
			}
			return Create(ctx, e, doc, map[string]any{"boxes": header}, map[string][]map[string]any{"rows": list})
		}
		field := func(id string) any {
			t.Helper()
			h, err := e.Find(ctx, storage.Query{Table: postgres.DocumentTable("Whole"), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}})
			if err != nil || len(h) != 1 {
				t.Fatalf("%v %v", err, h)
			}
			return h[0].Fields["pieces"]
		}
		refused := func(what string, err error, name, section string, row int) {
			t.Helper()
			var fe *FieldError
			if !errors.As(err, &fe) || fe.Object != "Whole" || fe.Field != name || fe.Section != section || fe.Row != row || fe.Reason != ReasonInvalid {
				t.Errorf("%s: maydon xatosi kutilgan edi: %v", what, err)
			}
		}
		// Çegaraning özi sig'adi.
		id, err := create(-half, half-1)
		if err != nil {
			t.Fatal(err)
		}
		if got := field(id); got != -2*half {
			t.Errorf("çegara: %v", got)
		}
		_, err = create(half)
		refused("sarlavha", err, "pieces", "", 0)
		_, err = create(1, 5, -half-1)
		refused("qator", err, "pieces", "rows", 2)
		_, err = create(1, half-1, half-1)
		refused("jami", err, "total", "", 0)
		refused("tahrir", Update(ctx, e, doc, id, map[string]any{"boxes": half}, nil), "pieces", "", 0)
		if got := field(id); got != -2*half {
			t.Errorf("rad etilgan tahrirdan keyin: %v", got)
		}
		header := map[string]any{"boxes": half}
		if err := PreviewFormulas(doc, header, nil); err != nil || header["pieces"] != nil {
			t.Errorf("forma hisobi: %v %v", err, header)
		}
	})
}
