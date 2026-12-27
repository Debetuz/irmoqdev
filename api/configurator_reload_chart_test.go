package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// 0.43: Konfiguratorda sxemaga qo'shilgan oldindan belgilangan hisob qayta yuklashdan keyin DARHOL bazada
// (0.42 gacha faqat yangi bazada yoki dastur versiyasi o'zgarganda paydo bo'lardi).
func TestConfiguratorReload_SeedsNewPredefinedAccount(t *testing.T) {
	ts, dir := testConfiguratorServer(t)

	chart := filepath.Join(dir, "charts", "main.yaml")
	raw, err := os.ReadFile(chart)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	text = strings.Replace(text, `title: "Ma'muriy xarajatlar"`, `title: "Boshqaruv xarajatlari"`, 1)
	text += "\n  - name: acc_9430\n    code: \"9430\"\n    title: \"Boshqa xarajatlar\"\n    parent: acc_94\n"
	if err := os.WriteFile(chart, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	mp := filepath.Join(dir, "chart_of_accounts_mappings", "national_to_ifrs.yaml")
	rawMp, err := os.ReadFile(mp)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mp, []byte(strings.Replace(string(rawMp), "[acc_9410, acc_9420]", "[acc_9410, acc_9420, acc_9430]", 1)), 0o644); err != nil {
		t.Fatal(err)
	}

	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", nil)
	if resp.StatusCode != http.StatusOK || body["changed"] != true {
		t.Fatalf("reload: %d %v", resp.StatusCode, body)
	}
	resp, acc := doJSON(t, http.MethodGet, ts.URL+"/api/v1/charts/Main/9430", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("yangi hisob 9430 bazada yo'q: %d %v", resp.StatusCode, acc)
	}
	if acc["predefined"] != true || acc["parent_code"] != "9400" || acc["name"] != "acc_9430" {
		t.Errorf("9430: %v", acc)
	}
	_, old := doJSON(t, http.MethodGet, ts.URL+"/api/v1/charts/Main/9420", nil)
	if old["title"] != "Boshqaruv xarajatlari" {
		t.Errorf("oldindan belgilangan hisob sarlavhasi yangilanmadi: %v", old["title"])
	}
}

// Ishga tushishda (versiya o'zgarmagan) yetishmagan oldindan belgilangan hisoblar qo'shiladi; mavjudlariga va
// dasturda qo'shilgan hisob band qilgan kodga tegilmaydi.
func TestSeedMissingChartAccounts(t *testing.T) {
	ctx := context.Background()
	reg, err := metadata.LoadDir("../cmd/irmoqdemo/schema")
	if err != nil {
		t.Fatal(err)
	}
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "seed.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlite.ApplyDDL(ctx, eng.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	if err := sqlite.SeedAllChartsOfAccounts(ctx, eng.DB(), reg); err != nil {
		t.Fatal(err)
	}
	main := reg.ChartsOfAccounts["Main"]
	db := eng.DB()
	id9410 := main.AccountID("acc_9410").String()
	id9420 := main.AccountID("acc_9420").String()
	// 9410 yo'qolgan (0.42 holati), 9420 sarlavhasi foydalanuvchi tomonidan o'zgartirilgan.
	if _, err := db.Exec("DELETE FROM chart_main WHERE id = ?", id9410); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE chart_main SET title = 'Foydalanuvchi nomi' WHERE id = ?", id9420); err != nil {
		t.Fatal(err)
	}
	skipped, err := sqlite.SeedMissingChartAccounts(ctx, db, reg)
	if err != nil || len(skipped) != 0 {
		t.Fatalf("seed: %v %v", skipped, err)
	}
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM chart_main WHERE id = ? AND predefined = 1", id9410).Scan(&n); err != nil || n != 1 {
		t.Fatalf("9410 tiklanmadi: %d %v", n, err)
	}
	var title string
	if err := db.QueryRow("SELECT title FROM chart_main WHERE id = ?", id9420).Scan(&title); err != nil || title != "Foydalanuvchi nomi" {
		t.Fatalf("mavjud hisobga tegilmasligi kerak edi: %q %v", title, err)
	}

	// Kod dasturda qo'shilgan hisobda band: hisob o'tkazib yuboriladi, xato yo'q.
	if _, err := db.Exec("DELETE FROM chart_main WHERE id = ?", id9410); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO chart_main (id, name, code, title, is_group, is_active, parent_id, predefined, required_subconto, created_at, updated_at)
VALUES ('00000000-0000-7000-8000-000000000001', NULL, '9410', 'Dasturda', 0, 1, ?, 0, '[]', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`, main.AccountID("acc_94").String()); err != nil {
		t.Fatal(err)
	}
	skipped, err = sqlite.SeedMissingChartAccounts(ctx, db, reg)
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 1 || skipped[0] != "Main.acc_9410" {
		t.Fatalf("band kodli hisob o'tkazib yuborilishi kerak edi: %v", skipped)
	}
}
