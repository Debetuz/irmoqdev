package apicmd

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

func writeSchema(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := testutil.TempDir(t)
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const goodsYAML = "kind: catalog\nname: Goods\nattributes:\n  - name: name\n    type: string\n    length: 50\n"

const stockYAML = "kind: register\nname: Stock\ntype: balance\ntotals:\n  enabled: true\ndimensions:\n  - name: goods\n    type: ref\n    ref: Catalog.Goods\n" +
	"lock_order: [goods]\nresources:\n  - name: qty\n    type: decimal\n    precision: 15\n    scale: 3\n"

// Yangi böş bazada `-apply-ddl` unutilsa "no such table: totals_..." emas, nima qiliş kerakligi aytiladi va böş fayl
// qolmaydi (yöl xato yozilgan bölişi ham mumkin). -totals check server köteriladigan yölgaça bir xil yuradi.
func TestRun_EmptyBaseWithoutApplyDDL(t *testing.T) {
	ctx := context.Background()
	schema := writeSchema(t, map[string]string{"goods.yaml": goodsYAML, "stock.yaml": stockYAML})
	open := func(db string, ddl bool) error {
		return run(ctx, schema, "sqlite", db, "127.0.0.1:0", "uz-Latn", ddl, "check", "")
	}
	hint := func(err error, want ...string) {
		t.Helper()
		if err == nil {
			t.Fatal("xato kutilgan edi")
		}
		for _, w := range want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("xabarda %q yöq: %v", w, err)
			}
		}
		if strings.Contains(err.Error(), "no such table") {
			t.Errorf("tuşunarsiz xabar: %v", err)
		}
	}
	db := filepath.Join(testutil.TempDir(t), "yangi.db")

	hint(open(db, false), "-apply-ddl", "yangi.db")
	if _, err := os.Stat(db); !os.IsNotExist(err) {
		t.Errorf("baza fayli yaratilib qoldi: %v", err)
	}
	// Oldingi platforma qoldirgan böş fayl: avvalgi muvaffaqiyatsiz uriniş, faqat xizmat jadvali bor.
	eng, err := sqlite.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.DB().Exec("CREATE TABLE irmoq_schema_fields (id TEXT)"); err != nil {
		t.Fatal(err)
	}
	hint(open(db, false), "-apply-ddl")
	// Boşqa dasturning bazasi: qaysi jadvallar turgani körinadi.
	if _, err := eng.DB().Exec("DROP TABLE irmoq_schema_fields; CREATE TABLE catalog_other (id TEXT)"); err != nil {
		t.Fatal(err)
	}
	hint(open(db, false), "boşqa dasturning jadvallari", "catalog_other", "-db")
	if _, err := eng.DB().Exec("DROP TABLE catalog_other"); err != nil {
		t.Fatal(err)
	}
	_ = eng.Close()

	if err := open(db, true); err != nil {
		t.Fatalf("-apply-ddl bilan: %v", err)
	}
	if err := open(db, false); err != nil {
		t.Fatalf("tayyor baza oçilmadi: %v", err)
	}
	// Konfiguratsiyaga keyin qöşilgan jadval (bittasi yöq) - bu böş baza emas, bizning xabar çiqmaydi.
	more := writeSchema(t, map[string]string{"goods.yaml": goodsYAML, "stock.yaml": stockYAML, "unit.yaml": strings.ReplaceAll(goodsYAML, "Goods", "Unit")})
	if err := run(ctx, more, "sqlite", db, "", "uz-Latn", false, "check", ""); err != nil {
		t.Fatalf("bitta jadvali yetişmagan baza: %v", err)
	}
}

// Konfigurator bir neçta faylni almaştirayotganda dastur uzilgan (tok öçgan): sxema yarim yangi va yuklanmaydi. Keyingi işga
// tuşiş yozişni oxiriga yetkazadi.
func TestRun_FinishesSchemaWrite(t *testing.T) {
	plan, err := json.Marshal(map[string]any{"writes": map[string][]byte{"goods.yaml": []byte(goodsYAML), "stock.yaml": []byte(stockYAML)}, "removes": []string{"old.yaml"}})
	if err != nil {
		t.Fatal(err)
	}
	schema := writeSchema(t, map[string]string{"stock.yaml": stockYAML, "old.yaml": strings.ReplaceAll(goodsYAML, "Goods", "Old") + "bogus: 1\n", ".irmoq-history/pending.json": string(plan)})
	// Haqiqiy yozişda reja eski fayllardan keyin yoziladi (yangiroq faylga tegilmaydi), writeSchema esa tartibni kafolatlamaydi.
	before := time.Now().Add(-time.Minute)
	for _, name := range []string{"stock.yaml", "old.yaml"} {
		if err := os.Chtimes(filepath.Join(schema, name), before, before); err != nil {
			t.Fatal(err)
		}
	}
	if err := run(context.Background(), schema, "sqlite", filepath.Join(testutil.TempDir(t), "a.db"), "127.0.0.1:0", "uz-Latn", true, "check", ""); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"goods.yaml": true, "stock.yaml": true, "old.yaml": false, ".irmoq-history/pending.json": false} {
		if _, err := os.Stat(filepath.Join(schema, filepath.FromSlash(name))); (err == nil) != want {
			t.Errorf("%s: %v, bölişi kerak: %v", name, err, want)
		}
	}
}
