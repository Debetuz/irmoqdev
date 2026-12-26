package standalone

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
	_ "modernc.org/sqlite"
)

func ownerSchema(optional bool) fstest.MapFS {
	fs := itemsSchema(false)
	opt := ""
	if optional {
		opt = ", optional: true"
	}
	fs["catalogs/partners.yaml"] = &fstest.MapFile{Data: []byte("kind: catalog\nname: Partners\nattributes:\n  - {name: title, type: string, length: 50}\n")}
	fs["documents/cashout.yaml"] = &fstest.MapFile{Data: []byte("kind: document\nname: CashOut\nheader:\n  - {name: counterparty, type: ref, ref: Catalog.Partners" + opt + "}\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n")}
	return fs
}

func postCashOut(t *testing.T, base string) {
	t.Helper()
	resp, err := http.Post(base+"/api/v1/documents/CashOut", "application/json", bytes.NewBufferString(`{"header":{"amount":"5"}}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("maydon böş qoldirildi: %d %s", resp.StatusCode, body)
	}
}

func backups(t *testing.T, dbPath string) int {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(filepath.Dir(dbPath), "*before-update*.db"))
	if err != nil {
		t.Fatal(err)
	}
	return len(m)
}

// Maydon ixtiyoriy qilingan yangi reliz (2026-12-26): eski baza oçilganda ustun böş qiymat qabul qiladi.
func TestRun_FieldBecomesOptional(t *testing.T) {
	dbPath := filepath.Join(testutil.TempDir(t), "app.db")
	_, stop := startApp(t, ownerSchema(false), dbPath)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	base, stop := startApp(t, ownerSchema(true), dbPath)
	postCashOut(t, base)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

// Baza 0.58 da allaqaçon yangi sxemaga ötgan (versiyasi teng), NOT NULL esa qolgan: birinçi oçilişda zaxira bilan
// tuzatiladi, keyingi oçiliş heç narsa qilmaydi.
func TestRun_OptionalFieldLeftNotNull(t *testing.T) {
	dbPath := filepath.Join(testutil.TempDir(t), "app.db")
	_, stop := startApp(t, ownerSchema(false), dbPath)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	reg, err := metadata.LoadFS(ownerSchema(true), ".")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE "+metaTable+" SET value = ? WHERE key = ?", reg.Version, metaSchemaVersion); err != nil {
		t.Fatal(err)
	}
	db.Close()

	base, stop := startApp(t, ownerSchema(true), dbPath)
	postCashOut(t, base)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	if n := backups(t, dbPath); n != 1 {
		t.Errorf("tuzatişdan oldin bitta zaxira kerak: %d", n)
	}
	base, stop = startApp(t, ownerSchema(true), dbPath)
	postCashOut(t, base)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	if n := backups(t, dbPath); n != 1 {
		t.Errorf("ikkinçi oçilişda yangi zaxira: %d", n)
	}
}

// Yangi bazada ortiqça NOT NULL yöq: repodagi har konfiguratsiya uçun tekşiruv ham, migratsiya ham heç narsa topmaydi.
func TestOptionalColumns_FreshDatabasesClean(t *testing.T) {
	dirs := []string{"../cmd/irmoqdemo/schema"}
	for _, pat := range []string{"../configs/*", "../examples/*"} {
		m, _ := filepath.Glob(pat)
		dirs = append(dirs, m...)
	}
	n := 0
	for _, dir := range dirs {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		reg, err := metadata.LoadDir(dir)
		if err != nil {
			t.Errorf("%s: %v", dir, err)
			continue
		}
		n++
		ctx := context.Background()
		eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "app.db"))
		if err != nil {
			t.Fatal(err)
		}
		ddl, err := sqlite.GenerateDDL(reg)
		if err != nil {
			t.Fatal(err)
		}
		if err := sqlite.ApplyDDL(ctx, eng.DB(), ddl.Statements()); err != nil {
			t.Fatal(err)
		}
		if cs, err := eng.RelaxOptionalColumns(ctx, reg, func() error { t.Errorf("%s: keraksiz zaxira", dir); return nil }); err != nil || len(cs) != 0 {
			t.Errorf("%s: %v, %v", dir, cs, err)
		}
		if cs, err := sqlite.MigrateSchema(ctx, eng, reg, false); err != nil || len(cs) != 0 {
			t.Errorf("%s: %v, %v", dir, cs, err)
		}
		eng.Close()
	}
	if n < 3 {
		t.Fatalf("konfiguratsiyalar topilmadi: %d", n)
	}
}
