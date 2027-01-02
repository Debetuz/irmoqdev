package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/historytest"
)

// O160: versiya maʼlumoti siqib yoziladi, format 4 dagi siqilmagan yozuvlar esa avvalgidek öqiladi va taqqoslanadi.
func TestSQLite_VersionData(t *testing.T) {
	ctx := context.Background()
	reg := historytest.Schema(t)
	e, err := Open(filepath.Join(testutil.TempDir(t), "v.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	ddl, err := GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyDDL(ctx, e.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	if err := e.ConfigureTotals(reg); err != nil {
		t.Fatal(err)
	}
	const sale = "01900000-0000-7000-8000-000000000003"
	uid := func(n int) string {
		return fmt.Sprintf("0190%04x-%04x-7%03x-8%03x-%012x", n*7919%65536, n*104729%65536, n*31%4096, n*17%4096, n*15485863)
	}
	rows := make([]storage.Record, 5)
	for i := range rows {
		if err := e.Insert(ctx, storage.Record{Table: CatalogTable("Items"), ID: uid(100 + i), Fields: map[string]any{"title": "T", "price": "1.00", "deleted": false}}); err != nil {
			t.Fatal(err)
		}
		rows[i] = storage.Record{Table: DocumentSectionTable("Sale", "rows"), Fields: map[string]any{"doc_id": sale, "line_no": int64(i + 1), "item": uid(100 + i), "qty": "1.000"}}
	}
	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.BulkInsert(ctx, DocumentTable("Sale"), []storage.Record{{Table: DocumentTable("Sale"), ID: sale, Fields: map[string]any{"note": "eski", "posted": false, "deleted": false}}}); err != nil {
		t.Fatal(err)
	}
	if err := tx.BulkInsert(ctx, rows[0].Table, rows); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	list := func() []storage.ObjectVersion {
		t.Helper()
		vs, err := e.ListVersions(ctx, "document", "Sale", sale)
		if err != nil {
			t.Fatal(err)
		}
		return vs
	}
	size := func() (n int) {
		t.Helper()
		if err := e.DB().QueryRow("SELECT length(CAST(data AS BLOB)) FROM "+storage.VersionsTable+" WHERE object_id = ? ORDER BY version DESC LIMIT 1", sale).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	first := list()[0].Data
	if !json.Valid(first) || size()*3 > len(first)*2 {
		t.Errorf("5 qatorli hujjat versiyasi siqilmagan: bazada %d bayt, öziniki %d: %s", size(), len(first), first)
	}

	// Format 4 dagi yozuv: JSON matn.
	if _, err := e.DB().Exec("UPDATE "+storage.VersionsTable+" SET data = ? WHERE object_id = ?", string(first), sale); err != nil {
		t.Fatal(err)
	}
	update := func(note string) {
		t.Helper()
		if err := e.Update(ctx, DocumentTable("Sale"), sale, map[string]any{"note": note}, -1); err != nil {
			t.Fatal(err)
		}
	}
	update("eski")
	if vs := list(); len(vs) != 1 || string(vs[0].Data) != string(first) {
		t.Fatalf("özgarişsiz saqlaş eski yozuvdan keyin yangi versiya yozdi: %d", len(vs))
	}
	update("yangi")
	vs := list()
	if len(vs) != 2 || string(vs[0].Data) != string(first) || !strings.Contains(string(vs[1].Data), `"note":"yangi"`) {
		t.Fatalf("eski va yangi versiya birga öqilmadi: %+v", vs)
	}

	// Köçiriş: versiya boşqa bazaga özgarmay ötadi, juda qisqa maʼlumot matnligiça qoladi.
	for i, data := range []string{string(vs[1].Data), `{}`} {
		if err := e.AppendVersion(ctx, storage.ObjectVersion{ID: uid(900 + i), Kind: "document", Object: "Sale", ObjectID: uid(800), Version: int64(i + 1), User: "ali", Data: []byte(data)}); err != nil {
			t.Fatal(err)
		}
	}
	all, err := e.AllVersions(ctx)
	if err != nil || len(all) != 9 {
		t.Fatalf("AllVersions: %d %v", len(all), err)
	}
	moved, err := e.ListVersions(ctx, "document", "Sale", uid(800))
	if err != nil || len(moved) != 2 || string(moved[0].Data) != string(vs[1].Data) || string(moved[1].Data) != `{}` {
		t.Fatalf("köçirilgan versiyalar: %+v %v", moved, err)
	}

	// Buzuq yozuv hujjatni saqlaşga tösiq bölmaydi.
	if _, err := e.DB().Exec("UPDATE "+storage.VersionsTable+" SET data = x'01FFFF' WHERE object_id = ? AND version = 2", sale); err != nil {
		t.Fatal(err)
	}
	update("keyingi")
}
