package postgres

import (
	"context"
	"fmt"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

// TestIntegration_Count - Count shartga mos qatorlar sonini beradi; Limit/Offset/OrderBy e'tiborga olinmaydi (B38).
func TestIntegration_Count(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()
	table := CatalogTable("Warehouses")

	firstID := newUUID()
	for i, id := range []string{firstID, newUUID(), newUUID(), newUUID(), newUUID()} {
		seedCatalogRow(t, ctx, e, "Warehouses", id, map[string]any{"code": fmt.Sprintf("WH%d", i), "title": fmt.Sprintf("Ombor %d", i)})
	}
	count := func(q storage.Query) int64 {
		t.Helper()
		n, err := e.Count(ctx, q)
		if err != nil {
			t.Fatalf("Count(%+v): %v", q, err)
		}
		return n
	}
	if n := count(storage.Query{Table: table}); n != 5 {
		t.Errorf("hammasi = %d, kutilgan 5", n)
	}
	if n := count(storage.Query{Table: table, Where: []storage.Condition{{Column: "code", Op: storage.OpEq, Value: "WH2"}}}); n != 1 {
		t.Errorf("code=WH2: %d", n)
	}
	if n := count(storage.Query{Table: table, Where: []storage.Condition{{Column: "deleted", Op: storage.OpEq, Value: true}}}); n != 0 {
		t.Errorf("deleted=true: %d", n)
	}
	if n := count(storage.Query{Table: table, Limit: 2, Offset: 3, OrderBy: []string{"id"}}); n != 5 {
		t.Errorf("Limit/Offset e'tiborga olinmasligi kerak: %d", n)
	}
	if _, err := e.Count(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "yoq_ustun", Op: storage.OpEq, Value: 1}}}); err == nil {
		t.Errorf("noma'lum ustun: xato kutilgan")
	}

	// CountFlags (O173) - bitta sörovda bir neça sanoq; filtr ham qöllanadi.
	if err := e.Update(ctx, table, firstID, map[string]any{"deleted": true}, -1); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		where []storage.Condition
		want  string
	}{{nil, "[4 1]"}, {[]storage.Condition{{Column: "code", Op: storage.OpEq, Value: "WH2"}}, "[1 0]"}, {[]storage.Condition{{Column: "id", Op: storage.OpEq, Value: "bunday-id-yoq"}}, "[0 0]"}} {
		n, err := e.CountFlags(ctx, storage.Query{Table: table, Where: tc.where}, map[string]bool{"deleted": false}, map[string]bool{"deleted": true})
		if err != nil || fmt.Sprint(n) != tc.want {
			t.Errorf("CountFlags %v: %v %v, kutilgan %s", tc.where, n, err, tc.want)
		}
	}
	for _, set := range []map[string]bool{{"deleted = 1 --": true}, {}} {
		if _, err := e.CountFlags(ctx, storage.Query{Table: table}, set); err == nil {
			t.Errorf("CountFlags notöğri tuzilmani qabul qildi: %v", set)
		}
	}
}
