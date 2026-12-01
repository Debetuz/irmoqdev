package standalone

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// B51a: v0.7.0 dan keyingi har bir saqlash formati uchun yangilash qadami bo'lishi shart.
func TestFormatUpgradesComplete(t *testing.T) {
	cur, err := strconv.Atoi(metadata.StorageFormat)
	if err != nil {
		t.Fatal(err)
	}
	if cur < baselineStorageFormat {
		t.Fatalf("StorageFormat %d boshlang'ich %d dan kichik", cur, baselineStorageFormat)
	}
	for f := baselineStorageFormat + 1; f <= cur; f++ {
		if formatUpgrades[f] == nil {
			t.Errorf("saqlash formati %d uchun yangilash qadami yo'q (standalone/formatup.go, AGENTS.md 18-qoida)", f)
		}
	}
	for f := range formatUpgrades {
		if f <= baselineStorageFormat || f > cur {
			t.Errorf("ortiqcha yangilash qadami: %d", f)
		}
	}
}

// Haqiqiy baza: soxta "4-format" qadami - muvaffaqiyatli, xatoli va yo'q qadam.
func TestUpgradeStorageFormat(t *testing.T) {
	dir := testutil.TempDir(t)
	dbPath := filepath.Join(dir, "savdo.db")
	url, stop := startApp(t, itemsSchema(false), dbPath)
	resp, err := http.Post(url+"/api/v1/catalogs/Items", "application/json", bytes.NewBufferString(`{"title":"Daftar"}`))
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("element yaratilmadi: %v %v", resp, err)
	}
	resp.Body.Close()
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	reg, err := metadata.LoadFS(itemsSchema(false), ".")
	if err != nil {
		t.Fatal(err)
	}
	format := func() string {
		var v string
		_ = eng.DB().QueryRowContext(ctx, "SELECT value FROM irmoq_meta WHERE key = 'storage_format'").Scan(&v)
		return v
	}
	now := time.Date(2026, 12, 1, 14, 0, 0, 0, time.Local)
	quiet := func(string, ...any) {}

	// Qadam yo'q - hech narsa qilinmaydi, zaxira ham olinmaydi.
	if _, err := upgradeStorageFormat(ctx, eng, dbPath, reg, 3, 4, map[int]formatUpgrade{}, now, quiet); err == nil || !strings.Contains(err.Error(), "qadami dasturda yo'q") {
		t.Fatalf("qadamsiz: %v", err)
	}

	// Xatoli qadam - o'zgarish qaytariladi, format eski, zaxira qoladi.
	failing := map[int]formatUpgrade{4: func(ctx context.Context, tx *sql.Tx, _ *metadata.SchemaRegistry) error {
		if _, err := tx.ExecContext(ctx, "CREATE TABLE irmoq_x (a TEXT)"); err != nil {
			return err
		}
		return errors.New("sinov xatosi")
	}}
	backup, err := upgradeStorageFormat(ctx, eng, dbPath, reg, 3, 4, failing, now, quiet)
	if err == nil || !strings.Contains(err.Error(), "baza o'zgartirilmadi") {
		t.Fatalf("xatoli qadam: %v", err)
	}
	if _, serr := os.Stat(backup); serr != nil {
		t.Fatalf("zaxira yo'q: %v", serr)
	}
	var n int
	if eng.DB().QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE name = 'irmoq_x'").Scan(&n); n != 0 || format() != metadata.StorageFormat {
		t.Fatalf("xatodan keyin o'zgarish qoldi: jadval=%d format=%s", n, format())
	}

	// Muvaffaqiyatli qadam - ma'lumot saqlanadi, format yangilanadi.
	ok := map[int]formatUpgrade{4: func(ctx context.Context, tx *sql.Tx, _ *metadata.SchemaRegistry) error {
		_, err := tx.ExecContext(ctx, "ALTER TABLE catalog_items ADD COLUMN note TEXT")
		return err
	}}
	if _, err := upgradeStorageFormat(ctx, eng, dbPath, reg, 3, 4, ok, now.Add(time.Second), quiet); err != nil {
		t.Fatal(err)
	}
	if format() != "4" {
		t.Fatalf("format: %s", format())
	}
	var title string
	if err := eng.DB().QueryRowContext(ctx, "SELECT title FROM catalog_items").Scan(&title); err != nil || title != "Daftar" {
		t.Fatalf("ma'lumot saqlanmadi: %q %v", title, err)
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, "savdo.before-format-3-*.db")); len(matches) != 2 {
		t.Fatalf("zaxiralar: %v", matches)
	}
}
