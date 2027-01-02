package sqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
)

// TestSQLite_Count - Count shartga mos qatorlar sonini beradi; Limit/Offset/OrderBy e'tiborga olinmaydi (B38).
func TestSQLite_Count(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	table := CatalogTable("Warehouses")

	for i := 0; i < 5; i++ {
		seedCatalogRow(t, ctx, e, "Warehouses", newUUID(), map[string]any{"code": fmt.Sprintf("WH%d", i), "title": fmt.Sprintf("Ombor %d", i)})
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
}

// O172: hujjatlar röyxati sana indeksidan öqiladi. `deleted = ?` bölsa SQLite qiymatni bilmaydi, şart kam qator qoldiradi deb
// öylaydi va butun jadvalni öqib saralaydi (57 000 sotuvda 128 ms).
func TestSQLite_Find_ListUsesDateIndex(t *testing.T) {
	plain, _ := testutil.SectionIndexSchemas(t)
	e, err := Open(filepath.Join(testutil.TempDir(t), "list.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	ddl, err := GenerateDDL(plain)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyDDL(context.Background(), e.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	cols, err := e.tableColumns(context.Background(), e.db, "document_sale")
	if err != nil {
		t.Fatal(err)
	}
	eq := func(col string, v any) storage.Condition {
		return storage.Condition{Column: col, Op: storage.OpEq, Value: v}
	}
	for name, where := range map[string][]storage.Condition{
		"hamma":      {eq("deleted", false)},
		"ötkazilgan": {eq("deleted", false), eq("posted", true)},
	} {
		clause, args, err := buildWhere("document_sale", cols, where)
		if err != nil {
			t.Fatal(err)
		}
		q, err := findSQL(cols, storage.Query{Table: "document_sale", OrderBy: []string{"date", "id"}, OrderDesc: true, Limit: 50}, clause)
		if err != nil {
			t.Fatal(err)
		}
		var id, parent, notUsed int
		var plan string
		if err := e.DB().QueryRow("EXPLAIN QUERY PLAN "+q, args...).Scan(&id, &parent, &notUsed, &plan); err != nil || !strings.Contains(plan, "idx_document_sale_date") {
			t.Errorf("%s: sana indeksi işlatilmadi: %q %v\n%s", name, plan, err, q)
		}
	}
}
