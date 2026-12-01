package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Ma'lumot registri (2026-09-14): DDL (DB'siz), Upsert cheklovlari (DB'siz) va
// integratsion ssenariylar.

func TestGenerateDDL_InformationRegister(t *testing.T) {
	ddl, err := GenerateDDL(mustLoadIntegrationSchema(t))
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	all := strings.Join(ddl.Statements(), "\n")
	for _, want := range []string{
		"CREATE TABLE info_prices (",
		"period TIMESTAMPTZ NOT NULL",
		"PRIMARY KEY (item, period)",
		"CREATE TABLE info_itemdefaultwarehouse (",
		"PRIMARY KEY (item)",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("DDL'da %q yo'q:\n%s", want, all)
		}
	}
}

func auditTrailSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n")},
		"information_registers/x.yaml": &fstest.MapFile{Data: []byte("kind: information_register\nname: Audited\nperiodic: false\naudit_trail: true\n" +
			"dimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\nfields:\n  - name: note\n    type: string\n")},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

func TestGenerateDDL_InformationRegister_AuditTrail(t *testing.T) {
	ddl, err := GenerateDDL(auditTrailSchema(t))
	if err != nil {
		t.Fatalf("audit_trail endi DDL'ni rad etmasligi kerak: %v", err)
	}
	all := strings.Join(ddl.CreateTables, "\n")
	if !strings.Contains(all, "CREATE TABLE sys_audit_log (") {
		t.Errorf("sys_audit_log jadvali yo'q:\n%s", all)
	}
}

// Audit izi: INSERT (barcha maydonlar), o'zgargan ustunlar (eski -> yangi), o'zgarishsiz UPSERT yozilmaydi, foydalanuvchi nomi.
func TestIntegration_AuditTrail(t *testing.T) {
	db := testDB(t)
	reg := auditTrailSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	e.ConfigureTotals(reg)
	ctx := context.Background()
	item := newUUID()
	if err := e.Insert(ctx, storage.Record{Table: CatalogTable("Items"), ID: item, Fields: map[string]any{"title": "A"}}); err != nil {
		t.Fatal(err)
	}
	table := InfoRegisterTable("Audited")
	up := func(user, note string) {
		t.Helper()
		if err := e.Upsert(storage.WithAuditUser(ctx, user), storage.Record{Table: table, Fields: map[string]any{"item": item, "note": note}}, []string{"item"}); err != nil {
			t.Fatal(err)
		}
	}
	up("ali", "bir")
	up("vali", "ikki")
	up("vali", "ikki") // o'zgarishsiz — yozilmaydi
	log, err := e.ListAudit(ctx, storage.AuditQuery{Table: table})
	if err != nil || len(log) != 2 {
		t.Fatalf("jurnal: %d yozuv, %v (2 kutilgan)", len(log), err)
	}
	upd, ins := log[0], log[1] // eng yangisi birinchi
	if ins.Action != "INSERT" || ins.User != "ali" || fmt.Sprint(ins.PK["item"]) != item {
		t.Errorf("INSERT: %+v", ins)
	}
	d, _ := upd.Diff["note"].(map[string]any)
	if upd.Action != "UPDATE" || upd.User != "vali" || d["old"] != "bir" || d["new"] != "ikki" || len(upd.Diff) != 1 {
		t.Errorf("UPDATE: %+v", upd)
	}
	// Jurnal Append-Only: o'zgartirish/o'chirish rad etiladi.
	if err := e.Update(ctx, storage.AuditTable, log[0].ID, map[string]any{"user_name": "x"}, -1); !errors.Is(err, storage.ErrAppendOnly) {
		t.Errorf("Update: %v", err)
	}
	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.DeleteWhere(ctx, storage.AuditTable, []storage.Condition{{Column: "id", Op: storage.OpEq, Value: log[0].ID}}); !errors.Is(err, storage.ErrAppendOnly) {
		t.Errorf("DeleteWhere: %v", err)
	}
	_ = tx.Rollback(ctx)
}

func TestUpsert_Guards(t *testing.T) {
	e := NewEngine(nil) // cheklovlar DB'ga murojaatdan oldin
	ctx := context.Background()
	if err := e.Upsert(ctx, storage.Record{Table: CatalogTable("Items"), Fields: map[string]any{"title": "x"}}, []string{"title"}); err == nil {
		t.Error("info_ bo'lmagan jadval uchun xato kutilgandi")
	}
	if err := e.Upsert(ctx, storage.Record{Table: InfoRegisterTable("X"), ID: "abc", Fields: map[string]any{"item": "a"}}, []string{"item"}); err == nil {
		t.Error("Record.ID bilan xato kutilgandi")
	}
	if err := e.Upsert(ctx, storage.Record{Table: InfoRegisterTable("X"), Fields: map[string]any{"item": "a", "period": time.Now()}}, []string{"item", "period"}); !errors.Is(err, storage.ErrAppendOnly) {
		t.Errorf("period kalit bilan ErrAppendOnly kutilgandi: %v", err)
	}
	if err := e.Update(ctx, InfoRegisterTable("X"), "abc", map[string]any{"price": "1"}, -1); !errors.Is(err, storage.ErrAppendOnly) {
		t.Errorf("info_ jadvalida Update ErrAppendOnly bo'lishi kerak: %v", err)
	}
}

func TestIntegration_InfoRegister_PeriodicSliceLast(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	itemA, itemB := newUUID(), newUUID()
	seedCatalogRow(t, ctx, e, "Items", itemA, map[string]any{"code": "A", "title": "A"})
	seedCatalogRow(t, ctx, e, "Items", itemB, map[string]any{"code": "B", "title": "B"})
	day := func(d int) time.Time { return time.Date(2026, 9, d, 0, 0, 0, 0, time.UTC) }
	table := InfoRegisterTable("Prices")
	for _, row := range []map[string]any{
		{"item": itemA, "period": day(1), "price": "10.00"},
		{"item": itemA, "period": day(10), "price": "12.00"},
		{"item": itemB, "period": day(5), "price": "7.00"},
	} {
		if err := e.Insert(ctx, storage.Record{Table: table, Fields: row}); err != nil {
			t.Fatalf("Insert %v: %v", row, err)
		}
	}
	if err := e.Insert(ctx, storage.Record{Table: table, Fields: map[string]any{"item": itemA, "period": day(1), "price": "1.00"}}); !errors.Is(err, storage.ErrDuplicate) {
		t.Errorf("bir xil period+o'lchov uchun ErrDuplicate kutilgandi: %v", err)
	}

	slice := func(q storage.SliceLastQuery) map[string]string {
		t.Helper()
		q.Register, q.Dimensions = "Prices", []string{"item"}
		recs, err := e.SliceLast(ctx, q)
		if err != nil {
			t.Fatalf("SliceLast: %v", err)
		}
		out := map[string]string{}
		for _, r := range recs {
			out[r.Fields["item"].(string)] = r.Fields["price"].(string)
		}
		return out
	}
	if got := slice(storage.SliceLastQuery{}); len(got) != 2 || got[itemA] != "12.00" || got[itemB] != "7.00" {
		t.Errorf("joriy: %v", got)
	}
	asOf := day(6)
	if got := slice(storage.SliceLastQuery{AsOf: &asOf}); got[itemA] != "10.00" || got[itemB] != "7.00" {
		t.Errorf("AsOf=6: %v", got)
	}
	if got := slice(storage.SliceLastQuery{AsOf: &asOf, Keys: []storage.BalanceKey{{Dims: map[string]any{"item": itemA}}}}); len(got) != 1 || got[itemA] != "10.00" {
		t.Errorf("Keys+AsOf: %v", got)
	}
	early := day(0)
	if got := slice(storage.SliceLastQuery{AsOf: &early}); len(got) != 0 {
		t.Errorf("qiymat bo'lmagan sana: %v", got)
	}
	if _, err := e.SliceLast(ctx, storage.SliceLastQuery{Register: "Prices", Dimensions: []string{"item"}, Keys: []storage.BalanceKey{{Dims: map[string]any{"yoq": "x"}}}}); err == nil {
		t.Error("noto'g'ri kalit o'lchovlari uchun xato kutilgandi")
	}
}

func TestIntegration_InfoRegister_NonPeriodicUpsert(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	item, wh1, wh2 := newUUID(), newUUID(), newUUID()
	seedCatalogRow(t, ctx, e, "Items", item, map[string]any{"code": "A", "title": "A"})
	seedCatalogRow(t, ctx, e, "Warehouses", wh1, map[string]any{"code": "W1", "title": "W1"})
	seedCatalogRow(t, ctx, e, "Warehouses", wh2, map[string]any{"code": "W2", "title": "W2"})
	table := InfoRegisterTable("ItemDefaultWarehouse")

	for _, wh := range []string{wh1, wh2} {
		if err := e.Upsert(ctx, storage.Record{Table: table, Fields: map[string]any{"item": item, "warehouse": wh}}, []string{"item"}); err != nil {
			t.Fatalf("Upsert: %v", err)
		}
	}
	recs, err := e.Find(ctx, storage.Query{Table: table})
	if err != nil || len(recs) != 1 || recs[0].Fields["warehouse"] != wh2 {
		t.Fatalf("bitta joriy qator (wh2) kutilgandi: %+v %v", recs, err)
	}
	if err := e.Insert(ctx, storage.Record{Table: table, Fields: map[string]any{"item": item, "warehouse": wh1}}); !errors.Is(err, storage.ErrDuplicate) {
		t.Errorf("Insert dublikati ErrDuplicate bo'lishi kerak: %v", err)
	}
	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.DeleteWhere(ctx, table, []storage.Condition{{Column: "item", Op: storage.OpEq, Value: item}}); !errors.Is(err, storage.ErrAppendOnly) {
		t.Errorf("info_ jadvalida DeleteWhere ErrAppendOnly bo'lishi kerak: %v", err)
	}
}
