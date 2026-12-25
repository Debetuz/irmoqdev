package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Obyekt ustida amallar (2026-12-26): nusxa, nom, öçiriş, qidiruv - haqiqiy papkada, SQLite baza bilan.

func refsServer(t *testing.T) (base, dir string) {
	t.Helper()
	dir = testutil.TempDir(t)
	for p, c := range map[string]string{
		"catalogs/price_items.yaml": "kind: catalog\nname: PriceItems   # tovar\nattributes:\n  - {name: title, type: string, length: 50}\n",
		"documents/sale.yaml": "kind: document\nname: Sale\nheader:\n  - {name: note, type: string, length: 20, optional: true}\ntabular_sections:\n  rows:\n" +
			"    - {name: item, type: ref, ref: Catalog.PriceItems}\n    - {name: quantity, type: decimal, precision: 10, scale: 2}\npost_registers: [Stock]\n" +
			"script_inline: |\n  // Stock\n  for r in rows { movements.Stock.add({item: r.item, quantity: r.quantity, movement_kind: \"receipt\"}) }\n  k := \"Stock\"\n",
		"registers/stock.yaml":       "kind: register\nname: Stock\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.PriceItems}\nlock_order: [item]\nresources:\n  - {name: quantity, type: decimal, precision: 10, scale: 2}\n",
		"reports/r.yaml":             "kind: report\nname: StockNow\nsource: Register.Stock\ncolumns: [item, quantity]\n",
		"help/registers/Stock.ru.md": "Остатки\n",
	} {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, nil, func(s *Server) { s.SchemaDir = dir })
	return ts.URL + "/api/v1", dir
}

func fileText(t *testing.T, dir, p string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func treeNames(t *testing.T, base, kind string) string {
	t.Helper()
	_, tree := doJSON(t, http.MethodGet, base+"/configurator/tree", nil)
	var out []string
	for _, g := range tree["groups"].([]any) {
		if g := g.(map[string]any); g["kind"] == kind {
			for _, it := range g["items"].([]any) {
				out = append(out, it.(map[string]any)["name"].(string))
			}
		}
	}
	return strings.Join(out, ",")
}

func TestConfigurator_RenameObject(t *testing.T) {
	base, dir := refsServer(t)
	obj := base + "/configurator/objects/register/Stock"
	_, u := doJSON(t, http.MethodGet, obj+"/usages", nil)
	if u["path"] != "registers/stock.yaml" || len(u["usages"].([]any)) != 4 {
		t.Fatalf("3 ta aniq va 1 ta ehtimol joy kutilgan: %v", u)
	}
	if resp, b := doJSON(t, http.MethodPost, obj+"/rename", map[string]any{"name": "Goods balance"}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("notöğri nom: %d %v", resp.StatusCode, b)
	}
	resp, b := doJSON(t, http.MethodPost, obj+"/rename", map[string]any{"name": "GoodsBalance"})
	if resp.StatusCode != http.StatusOK || b["path"] != "registers/goods_balance.yaml" || b["replaced"] != float64(3) || len(b["problems"].([]any)) != 0 {
		t.Fatalf("nom: %d %v", resp.StatusCode, b)
	}
	sale := fileText(t, dir, "documents/sale.yaml")
	for _, want := range []string{"post_registers: [GoodsBalance]", "movements.GoodsBalance.add(", "// Stock\n", "k := \"Stock\""} {
		if !strings.Contains(sale, want) {
			t.Errorf("%q yöq:\n%s", want, sale)
		}
	}
	if !strings.Contains(fileText(t, dir, "reports/r.yaml"), "source: Register.GoodsBalance") || fileText(t, dir, "help/registers/GoodsBalance.ru.md") != "Остатки\n" {
		t.Error("hisobot yoki yordam fayli köçmadi")
	}
	if _, err := os.Stat(filepath.Join(dir, "registers", "stock.yaml")); err == nil {
		t.Error("eski fayl qoldi")
	}
	// Daraxt "▶" gaça ham yangi holatni körsatadi.
	if n := treeNames(t, base, "register"); n != "GoodsBalance" {
		t.Errorf("daraxt: %s", n)
	}
	if _, tree := doJSON(t, http.MethodGet, base+"/configurator/tree", nil); tree["pending"] != true {
		t.Error("pending kutilgan")
	}
	// Amaldan oldingi surat.
	var versions []configVersion
	if data, err := os.ReadFile(filepath.Join(dir, historyDir, "index.json")); err != nil || json.Unmarshal(data, &versions) != nil || len(versions) != 1 {
		t.Errorf("surat: %v %v", versions, err)
	}
}

func TestConfigurator_RenameKeepsData(t *testing.T) {
	base, dir := refsServer(t)
	if resp, b := doJSON(t, http.MethodPost, base+"/catalogs/PriceItems", map[string]any{"title": "Non"}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("%d %v", resp.StatusCode, b)
	}
	obj := base + "/configurator/objects/catalog/PriceItems"
	if _, u := doJSON(t, http.MethodGet, obj+"/usages", nil); u["rows"] != float64(1) {
		t.Errorf("rows: %v", u["rows"])
	}
	before := fileText(t, dir, "documents/sale.yaml")
	if resp, b := doJSON(t, http.MethodPost, obj+"/rename", map[string]any{"name": "Goods"}); resp.StatusCode != http.StatusConflict || b["code"] != "has_data" {
		t.Errorf("maʼlumoti bor obyekt: %d %v", resp.StatusCode, b)
	}
	if fileText(t, dir, "documents/sale.yaml") != before {
		t.Error("fayl özgargan")
	}
}

func TestConfigurator_CopyAndDeleteObject(t *testing.T) {
	base, dir := refsServer(t)
	obj := base + "/configurator/objects/catalog/PriceItems"
	resp, b := doJSON(t, http.MethodPost, obj+"/copy", map[string]any{"name": "Spare"})
	if resp.StatusCode != http.StatusCreated || b["path"] != "catalogs/spare.yaml" {
		t.Fatalf("nusxa: %d %v", resp.StatusCode, b)
	}
	if s := fileText(t, dir, "catalogs/spare.yaml"); !strings.Contains(s, "name: Spare   # tovar\n") {
		t.Errorf("matn saqlanmadi:\n%s", s)
	}
	if resp, _ := doJSON(t, http.MethodPost, obj+"/copy", map[string]any{"name": "spare"}); resp.StatusCode != http.StatusConflict {
		t.Errorf("band nom: %d", resp.StatusCode)
	}
	// Işlatilayotgan obyekt öçmaydi va fayl joyida qoladi.
	if resp, b := doJSON(t, http.MethodDelete, obj, nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("işlatilayotgan: %d %v", resp.StatusCode, b)
	}
	if n := treeNames(t, base, "catalog"); n != "PriceItems,Spare" {
		t.Errorf("daraxt: %s", n)
	}
	if resp, b := doJSON(t, http.MethodDelete, base+"/configurator/objects/catalog/Spare", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("öçiriş: %d %v", resp.StatusCode, b)
	}
	if n := treeNames(t, base, "catalog"); n != "PriceItems" {
		t.Errorf("daraxt: %s", n)
	}
	if resp, _ := doJSON(t, http.MethodDelete, base+"/configurator/objects/catalog/Spare", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("yöq obyekt: %d", resp.StatusCode)
	}
}

func TestConfigurator_Search(t *testing.T) {
	base, _ := refsServer(t)
	count := func(q string) int {
		t.Helper()
		resp, b := doJSON(t, http.MethodGet, base+"/configurator/search?q="+q, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %v", q, resp.StatusCode, b)
		}
		return len(b["matches"].([]any))
	}
	if a, b, c := count("stock"), count("stock&case=1"), count("Stock&case=1&word=1"); a != 7 || b != 0 || c != 6 {
		t.Errorf("stock: %d, case %d, word %d", a, b, c)
	}
	if n := count("%D0%9E%D0%A1%D0%A2%D0%90%D0%A2"); n != 1 { // ОСТАТ
		t.Errorf("kirill: %d", n)
	}
	_, f := doJSON(t, http.MethodGet, base+"/configurator/files", nil)
	if len(f["files"].([]any)) != 5 {
		t.Errorf("fayllar: %v", f)
	}
}
