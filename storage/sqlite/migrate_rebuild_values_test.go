package sqlite

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Tekşiruv M5 (2026-12-20): SQLite jadvalni qayta qurişda (buzuvçi rejim, tur özgarişi)
// (a) avval qöşilgan, eski qatorlarda NULL bölgan ustun yangi NOT NULL taʼrifiga tuşib qayta quriş yiqilardi;
// (b) tur özgargan ustundagi qiymat yangi turga mos kelmasa (matn "abc" -> butun son) jim saqlanardi.
func TestSQLite_MigrateSchema_RebuildKeepsNullsAndValidatesValues(t *testing.T) {
	load := func(t *testing.T, attrs string) *metadata.SchemaRegistry {
		r, err := metadata.LoadFS(fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n" + attrs)}}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	insert := func(t *testing.T, e *Engine, code string) {
		if _, err := e.db.ExecContext(context.Background(), "INSERT INTO catalog_items (id, title, code, deleted, version, created_at, updated_at) VALUES ('a','A',?,0,1,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')", code); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()

	t.Run("NULL ustun saqlanadi", func(t *testing.T) {
		e := openMigTestEngine(t)
		if _, err := MigrateSchema(ctx, e, load(t, "  - name: code\n    type: string\n    length: 20\n"), false); err != nil {
			t.Fatal(err)
		}
		insert(t, e, "12")
		// Keyin qöşilgan rekvizit: eski qatorda NULL.
		if _, err := MigrateSchema(ctx, e, load(t, "  - name: code\n    type: string\n    length: 20\n  - name: note\n    type: string\n    length: 20\n"), false); err != nil {
			t.Fatal(err)
		}
		// code turini özgartiriş jadvalni qayta quradi.
		if _, err := MigrateSchemaOpts(ctx, e, load(t, "  - name: code\n    type: int\n  - name: note\n    type: string\n    length: 20\n"), false, true); err != nil {
			t.Fatalf("qayta quriş yiqildi: %v", err)
		}
		var code int64
		var note *string
		if err := e.db.QueryRowContext(ctx, "SELECT code, note FROM catalog_items WHERE id='a'").Scan(&code, &note); err != nil || code != 12 || note != nil {
			t.Fatalf("qator: %v %v %v", code, note, err)
		}
	})

	for name, c := range map[string]struct{ old, typ string }{
		"butun son": {"abc", "  - name: code\n    type: int\n"},
		"bool":      {"ha", "  - name: code\n    type: bool\n"},
		"sana":      {"kecha", "  - name: code\n    type: timestamp\n"},
	} {
		t.Run(name, func(t *testing.T) {
			e := openMigTestEngine(t)
			if _, err := MigrateSchema(ctx, e, load(t, "  - name: code\n    type: string\n    length: 20\n"), false); err != nil {
				t.Fatal(err)
			}
			insert(t, e, c.old)
			_, err := MigrateSchemaOpts(ctx, e, load(t, c.typ), false, true)
			if err == nil || !strings.Contains(err.Error(), c.old) {
				t.Fatalf("mos kelmagan qiymat rad etilişi kerak edi: %v", err)
			}
			var got string
			if err := e.db.QueryRowContext(ctx, "SELECT code FROM catalog_items WHERE id='a'").Scan(&got); err != nil || got != c.old {
				t.Fatalf("jadval özgarmasligi kerak edi: %q %v", got, err)
			}
		})
	}
}
