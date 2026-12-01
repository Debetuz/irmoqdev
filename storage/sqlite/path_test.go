package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
)

// TestSQLite_Open_NonASCIIPath — buxgalter dasturni kirillcha, bo'sh joyli
// yoki maxsus belgili papkada ishga tushirishi realistik (standalone dastur
// .db faylini o'z yonida yaratadi): fayl aynan ko'rsatilgan joyda paydo
// bo'lishi, yozilgan ma'lumot qayta ochishda o'qilishi kerak.
func TestSQLite_Open_NonASCIIPath(t *testing.T) {
	for _, dirName := range []string{"Бухгалтерия 2026", "Ҳисоб #1 (test)", "o'zbek_ma'lumot", "100% tayyor", "a%23b"} {
		t.Run(dirName, func(t *testing.T) {
			dir := filepath.Join(testutil.TempDir(t), dirName)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "ma'lumot.db")
			ctx := context.Background()
			reg := mustLoadDDLTestdata(t)

			e, err := Open(path)
			if err != nil {
				t.Fatalf("Open(%q): %v", path, err)
			}
			ddl, err := GenerateDDL(reg)
			if err != nil {
				t.Fatal(err)
			}
			if err := ApplyDDL(ctx, e.DB(), ddl.Statements()); err != nil {
				_ = e.Close()
				t.Fatalf("ApplyDDL: %v", err)
			}
			id := newUUID()
			if err := e.Insert(ctx, storage.Record{Table: CatalogTable("Warehouses"), ID: id, Fields: map[string]any{"code": "W1", "title": "Ombor"}}); err != nil {
				_ = e.Close()
				t.Fatalf("Insert: %v", err)
			}
			if err := e.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}

			if _, err := os.Stat(path); err != nil {
				entries, _ := os.ReadDir(dir)
				t.Fatalf("fayl ko'rsatilgan joyda yaratilmagan (%v); papkada: %v", err, entries)
			}

			e2, err := Open(path)
			if err != nil {
				t.Fatalf("qayta Open: %v", err)
			}
			defer func() { _ = e2.Close() }()
			recs, err := e2.Find(ctx, storage.Query{Table: CatalogTable("Warehouses")})
			if err != nil || len(recs) != 1 || recs[0].ID != id {
				t.Fatalf("qayta ochishda ma'lumot topilmadi: %+v %v", recs, err)
			}
		})
	}
}
