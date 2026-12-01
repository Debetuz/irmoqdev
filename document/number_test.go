package document

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Hujjat raqami (2026-09-17): Create raqamni SHU tranzaksiyada ajratadi;
// raqam `numbering:` e'lon qilinmagan hujjatda UMUMAN yo'q.

func numberedSchema(t *testing.T, numbering string) *metadata.SchemaRegistry {
	t.Helper()
	doc := "kind: document\nname: Invoice\nheader:\n  - name: customer\n    type: string\n    length: 50\n" +
		"tabular_sections:\n  rows:\n    - name: note\n      type: string\n      length: 50\n" + numbering
	reg, err := metadata.LoadFS(fstest.MapFS{
		"documents/invoice.yaml": &fstest.MapFile{Data: []byte(doc)},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

func TestIntegration_Create_AssignsNumber(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	reg := numberedSchema(t, "numbering:\n  prefix: \"INV-\"\n  length: 4\n  period: year\n")
	freshSchema(t, db, reg)
	e := postgres.NewEngine(db)
	doc, _ := reg.Document("Invoice")

	year := time.Now().Year()
	for i := 1; i <= 3; i++ {
		id, err := Create(ctx, e, doc, map[string]any{"customer": fmt.Sprintf("Mijoz %d", i)},
			map[string][]map[string]any{"rows": {{"note": "x"}}})
		if err != nil {
			t.Fatalf("Create %d: %v", i, err)
		}
		want := fmt.Sprintf("INV-%04d-%04d", year, i)
		if got := readNumber(t, ctx, e, doc, id); got != want {
			t.Errorf("raqam = %q, %q kutilgandi", got, want)
		}
	}
}

// `numbering:` yo'q — `number` ustuni ham yo'q (pay-as-you-go), Create
// o'zgarishsiz ishlaydi.
func TestIntegration_Create_WithoutNumbering(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	reg := numberedSchema(t, "")
	freshSchema(t, db, reg)
	e := postgres.NewEngine(db)
	doc, _ := reg.Document("Invoice")

	id, err := Create(ctx, e, doc, map[string]any{"customer": "Mijoz"}, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	recs, err := e.Find(ctx, storage.Query{
		Table: postgres.DocumentTable("Invoice"),
		Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}},
	})
	if err != nil || len(recs) != 1 {
		t.Fatalf("Find: %v (%d qator)", err, len(recs))
	}
	if _, ok := recs[0].Fields["number"]; ok {
		t.Errorf("raqamlashsiz hujjatda `number` ustuni bo'lmasligi kerak: %v", recs[0].Fields)
	}
}

// Raqam Length'ga sig'masa — Create ANIQ xato beradi va hujjat YOZILMAYDI
// (jim ravishda kesilgan/uzun raqam o'rniga).
func TestIntegration_Create_NumberOverflow(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	reg := numberedSchema(t, "numbering:\n  prefix: \"I-\"\n  length: 1\n  period: none\n")
	freshSchema(t, db, reg)
	e := postgres.NewEngine(db)
	doc, _ := reg.Document("Invoice")

	for i := 1; i <= 9; i++ {
		if _, err := Create(ctx, e, doc, map[string]any{"customer": "M"}, nil); err != nil {
			t.Fatalf("Create %d: %v", i, err)
		}
	}
	_, err := Create(ctx, e, doc, map[string]any{"customer": "M"}, nil)
	if err == nil || !strings.Contains(err.Error(), "numbering.length") {
		t.Fatalf("10-hujjat uchun aniq xato kutilgandi: %v", err)
	}
	recs, err := e.Find(ctx, storage.Query{Table: postgres.DocumentTable("Invoice")})
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(recs) != 9 {
		t.Errorf("xatolik bo'lgan hujjat yozilmasligi kerak edi: %d qator", len(recs))
	}
}

func readNumber(t *testing.T, ctx context.Context, e *postgres.Engine, doc *metadata.DocumentDef, id string) string {
	t.Helper()
	recs, err := e.Find(ctx, storage.Query{
		Table: postgres.DocumentTable(doc.Name),
		Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}},
	})
	if err != nil || len(recs) != 1 {
		t.Fatalf("Find: %v (%d qator)", err, len(recs))
	}
	s, _ := recs[0].Fields["number"].(string)
	return s
}
