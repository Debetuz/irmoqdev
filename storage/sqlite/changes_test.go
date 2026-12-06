package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// O'zgarishlar jurnali (almashuv rejalari): faqat rejadagi obyektlar, tranzaksiya bilan birga, manba tugun.
func TestSQLite_ChangeLog(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/a.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Units\nattributes:\n  - {name: title, type: string, length: 20}\n")},
		"catalogs/b.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Notes\nattributes:\n  - {name: title, type: string, length: 20}\n")},
		"exchange/p.yaml": &fstest.MapFile{Data: []byte("kind: exchange_plan\nname: P\ncontent: [Catalog.Units]\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	e, err := Open(filepath.Join(testutil.TempDir(t), "chg.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	ddl, err := GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := ApplyDDL(ctx, e.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	if err := e.ConfigureTotals(reg); err != nil {
		t.Fatal(err)
	}
	ins := func(ctx context.Context, table, id string, commit bool) {
		t.Helper()
		tx, err := e.BeginTx(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.BulkInsert(ctx, table, []storage.Record{{Table: table, ID: id, Fields: map[string]any{"title": id}}}); err != nil {
			t.Fatal(err)
		}
		if commit {
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
		} else {
			_ = tx.Rollback(ctx)
		}
	}
	ins(ctx, CatalogTable("Units"), "u1", true)
	ins(ctx, CatalogTable("Units"), "u2", false)                                                         // bekor - jurnalda yo'q
	ins(ctx, CatalogTable("Notes"), "n1", true)                                                          // rejada emas
	ins(storage.WithChangeOrigin(ctx, "B1"), CatalogTable("Units"), "u3", true)                          // boshqa tugundan
	if err := e.Update(ctx, CatalogTable("Units"), "u1", map[string]any{"title": "x"}, -1); err != nil { // Engine.Update ham
		t.Fatal(err)
	}
	chs, err := e.ChangesAfter(ctx, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(chs) != 3 || chs[0].ObjectID != "u1" || chs[1].ObjectID != "u3" || chs[1].Origin != "B1" || chs[2].ObjectID != "u1" || chs[0].Kind != "catalog" || chs[0].Object != "Units" {
		t.Fatalf("jurnal: %+v", chs)
	}
	max, err := e.MaxChangeSeq(ctx)
	if err != nil || max != chs[2].Seq {
		t.Fatalf("max: %d %v", max, err)
	}
	if err := e.PurgeChanges(ctx, max); err != nil {
		t.Fatal(err)
	}
	if chs, _ := e.ChangesAfter(ctx, 0, 100); len(chs) != 0 {
		t.Fatalf("tozalangandan keyin: %+v", chs)
	}
	if m, _ := e.MaxChangeSeq(ctx); m != max {
		t.Fatalf("tozalash raqamni qaytarmasligi kerak: %d", m)
	}
}
