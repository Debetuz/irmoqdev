package standalone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Konfiguratsiyaning yangi relizi jamlanmasi yoqilgan registrga RESURS qo'shadi (2026-12-19). Eski baza yangi
// dastur bilan ochilgach: eski kalit va oyga hujjat o'tkazish ham, yangilashdan oldin o'tkazilgan hujjatni bekor
// qilish ham ishlashi kerak. Avval ikkalasi ham "kutilmagan qiymat turi <nil>" xatosi bilan to'xtardi: jamlanma
// jadvaliga qo'shilgan ustun mavjud qatorlarda NULL edi.
func TestRun_TotalsRegister_ResourceAddedLater(t *testing.T) {
	dbPath := filepath.Join(testutil.TempDir(t), "newres.db")
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	items := file("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 100\n")
	stock := "kind: register\nname: Stock\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n" +
		"lock_order: [item]\ntotals:\n  enabled: true\nresources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3}\n"
	receipt := func(extra string) *fstest.MapFile {
		return file("kind: document\nname: Receipt\nheader:\n  - {name: item, type: ref, ref: Catalog.Items}\n" +
			"  - {name: qty, type: decimal, precision: 18, scale: 3}\npost_registers: [Stock]\nscript_inline: |\n" +
			"  movements.Stock.add({movement_kind: \"receipt\", item: header.item, quantity: decimal(header.qty)" + extra + "})\n")
	}
	v1 := fstest.MapFS{"catalogs/items.yaml": items, "registers/stock.yaml": file(stock), "documents/receipt.yaml": receipt("")}
	v2 := fstest.MapFS{"catalogs/items.yaml": items,
		"registers/stock.yaml":   file(stock + "  - {name: amount, type: decimal, precision: 18, scale: 2}\n"),
		"documents/receipt.yaml": receipt(", amount: \"10.00\"")}

	post := func(c compatClient, item any, qty, period string) string {
		t.Helper()
		id := fmt.Sprint(c.do("POST", "/api/v1/documents/Receipt", map[string]any{"header": map[string]any{"item": item, "qty": qty}})["id"])
		c.do("POST", "/api/v1/documents/Receipt/"+id+"/post", map[string]any{"period": period})
		return id
	}
	rd := decimal.RequireFromString
	// expect - registr qoldiqlari (API): tovar -> {quantity, amount}; amount "" bo'lsa resurs tekshirilmaydi.
	expect := func(c compatClient, stage string, want map[string][2]string) {
		t.Helper()
		resp, err := http.Get(c.url + "/api/v1/registers/Stock/balances")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: qoldiqlar %d %s", stage, resp.StatusCode, data)
		}
		var rows []map[string]any
		if err := json.Unmarshal(data, &rows); err != nil {
			t.Fatalf("%s: %v: %s", stage, err, data)
		}
		if len(rows) != len(want) {
			t.Fatalf("%s: qatorlar soni %d, kutilgan %d: %s", stage, len(rows), len(want), data)
		}
		for _, r := range rows {
			key, _ := r["key"].(map[string]any)
			res, _ := r["resources"].(map[string]any)
			w, ok := want[fmt.Sprint(key["item"])]
			if !ok {
				t.Fatalf("%s: kutilmagan kalit: %s", stage, data)
			}
			if got := fmt.Sprint(res["quantity"]); !rd(got).Equal(rd(w[0])) {
				t.Errorf("%s: quantity %s, kutilgan %s", stage, got, w[0])
			}
			if w[1] != "" {
				if got := fmt.Sprint(res["amount"]); !rd(got).Equal(rd(w[1])) {
					t.Errorf("%s: amount %s, kutilgan %s", stage, got, w[1])
				}
			}
		}
	}

	// Eski reliz: ikki tovar bo'yicha kirim.
	url, stop := startApp(t, v1, dbPath)
	c := compatClient{t, url}
	itemA := fmt.Sprint(c.do("POST", "/api/v1/catalogs/Items", map[string]any{"title": "Un"})["id"])
	itemB := fmt.Sprint(c.do("POST", "/api/v1/catalogs/Items", map[string]any{"title": "Shakar"})["id"])
	post(c, itemA, "5.000", "2026-11-10T10:00:00Z")
	docB := post(c, itemB, "3.000", "2026-11-10T11:00:00Z")
	expect(c, "eski reliz", map[string][2]string{itemA: {"5.000", ""}, itemB: {"3.000", ""}})
	if err := stop(); err != nil {
		t.Fatal(err)
	}

	// Yangi reliz: registrga `amount` resursi qo'shildi.
	url, stop = startApp(t, v2, dbPath)
	c = compatClient{t, url}
	expect(c, "yangilangach", map[string][2]string{itemA: {"5.000", "0"}, itemB: {"3.000", "0"}})
	// Eski kalit va oyga yangi hujjat.
	docA2 := post(c, itemA, "2.000", "2026-11-20T10:00:00Z")
	expect(c, "eski kalitga kirim", map[string][2]string{itemA: {"7.000", "10.00"}, itemB: {"3.000", "0"}})
	// Yangilashdan OLDIN o'tkazilgan hujjatni bekor qilish.
	c.do("POST", "/api/v1/documents/Receipt/"+docB+"/unpost", nil)
	expect(c, "eski hujjat bekor qilingach", map[string][2]string{itemA: {"7.000", "10.00"}})
	// Yangi hujjatni bekor qilish: qoldiq avvalgi holatga qaytadi.
	c.do("POST", "/api/v1/documents/Receipt/"+docA2+"/unpost", nil)
	expect(c, "yangi hujjat bekor qilingach", map[string][2]string{itemA: {"5.000", "0"}})
	if err := stop(); err != nil {
		t.Fatal(err)
	}

	// Jamlanma harakatlarga mos (to'liq solishtirish).
	reg, err := metadata.LoadFS(v2, ".")
	if err != nil {
		t.Fatal(err)
	}
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = eng.Close() }()
	if err := eng.ConfigureTotals(reg); err != nil {
		t.Fatal(err)
	}
	if mm, err := eng.CheckTotals(context.Background()); err != nil || len(mm) != 0 {
		t.Fatalf("CheckTotals: %+v err=%v", mm, err)
	}
}
