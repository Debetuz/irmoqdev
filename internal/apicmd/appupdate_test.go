package apicmd

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/api"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Eski baza yangi konfiguratsiya bilan `run` da oçilsa, tuzilma moslaştirilmaguniça yangi reliz deb belgilanmaydi.
func TestApplyAppUpdate_IncompleteStructure(t *testing.T) {
	ctx := context.Background()
	orgs := "kind: catalog\nname: Orgs\nattributes:\n  - {name: title, type: string, length: 50}\n"
	schema := func(ver string, extra map[string]string) (string, *metadata.SchemaRegistry) {
		files := map[string]string{"app.yaml": "kind: app\nversion: \"" + ver + "\"\n", "orgs.yaml": orgs}
		for k, v := range extra {
			files[k] = v
		}
		dir := writeSchema(t, files)
		reg, err := metadata.LoadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		return dir, reg
	}
	oldDir, oldReg := schema("1.0.0", nil)
	_, sameReg := schema("1.1.0", nil)
	_, tableReg := schema("1.2.0", map[string]string{"units.yaml": "kind: catalog\nname: Units\nattributes:\n  - {name: title, type: string, length: 50}\n"})
	_, columnReg := schema("1.3.0", map[string]string{"orgs.yaml": orgs + "  - {name: note, type: string, length: 50, optional: true}\n"})

	eachBackend(t, func(t *testing.T, backend, dsn string, db *sql.DB) {
		if err := run(ctx, oldDir, backend, dsn, "", "uz-Latn", true, "check", ""); err != nil {
			t.Fatal(err)
		}
		var store interface {
			storage.Engine
			storage.SettingsStore
		}
		if backend == "sqlite" {
			eng, err := sqlite.Open(dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer eng.Close()
			store = eng
		} else {
			store = postgres.NewEngine(db)
		}
		open := func(reg *metadata.SchemaRegistry) (ver, logs string) {
			t.Helper()
			var b strings.Builder
			if err := applyAppUpdate(ctx, api.NewServer(reg, store), store, reg, func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }); err != nil {
				t.Fatal(err)
			}
			ver, _, err := store.Setting(ctx, "app_version")
			if err != nil {
				t.Fatal(err)
			}
			return ver, b.String()
		}
		if v, l := open(oldReg); v != "1.0.0" || strings.Contains(l, "DIQQAT") {
			t.Fatalf("yangi baza: %q, log %q", v, l)
		}
		if v, l := open(sameReg); v != "1.1.0" || strings.Contains(l, "DIQQAT") {
			t.Errorf("tuzilmasi bir xil yangi reliz: %q, log %q", v, l)
		}
		for what, reg := range map[string]*metadata.SchemaRegistry{"catalog_units": tableReg, "catalog_orgs.note": columnReg} {
			if v, l := open(reg); v != "1.1.0" || !strings.Contains(l, "DIQQAT") || !strings.Contains(l, what) {
				t.Errorf("%s yöq bazada: reliz %q, log %q", what, v, l)
			}
		}
		// Moslaştirilgaç (dasturning oçişi yoki "▶") reliz odatdagidek yoziladi.
		var err error
		if eng, ok := any(store).(*sqlite.Engine); ok {
			_, err = sqlite.MigrateSchema(ctx, eng, tableReg, false)
		} else {
			_, err = postgres.MigrateSchema(ctx, db, tableReg, false)
		}
		if err != nil {
			t.Fatal(err)
		}
		if v, l := open(tableReg); v != "1.2.0" || strings.Contains(l, "DIQQAT") {
			t.Errorf("moslaştirilgaç: %q, log %q", v, l)
		}
	})
}
