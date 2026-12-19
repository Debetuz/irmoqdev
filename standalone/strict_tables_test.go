package standalone

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// Registr va maʼlumot registri jadvallarida ustun turi, kalit va CHECK özgarişi (2026-12-19, tekşiruv H3): avval
// standalone faqat "bazadagi har bir ustun sxemada bormi"ni tekşirib, bunday özgarişni "0 özgariş" deb qabul qilardi,
// keyin har ötkaziş xato berardi yoki hisobot jim notöğri çiqardi. Endi dastur oçilmaydi va nima özgarganini aytadi.
// Xavfsiz özgarişlar (yangi resurs, yangi rekvizit) avvalgidek qabul qilinadi.
func strictSchema(v map[string]string) fstest.MapFS {
	get := func(k, def string) string {
		if s, ok := v[k]; ok {
			return s
		}
		return def
	}
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	return fstest.MapFS{
		"catalogs/items.yaml":  file("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 100}\n"),
		"catalogs/stores.yaml": file("kind: catalog\nname: Stores\nattributes:\n  - {name: title, type: string, length: 100}\n"),
		"registers/stock.yaml": file("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n" +
			get("stock_dims", "") + "lock_order: [" + get("stock_lock", "item") + "]\ntotals:\n  enabled: true\nresources:\n" +
			"  - {name: quantity, type: decimal, precision: 18, scale: " + get("stock_scale", "3") + "}\n" + get("stock_res", "")),
		"registers/moves.yaml": file("kind: register\nname: Moves\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n" +
			get("moves_dims", "") + "lock_order: [" + get("moves_lock", "item") + "]\nresources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3}\n" +
			get("moves_res", "") + "attributes:\n  - {name: kind, type: enum, values: [" + get("moves_enum", "a, b") + "]}\n" + get("moves_attr", "")),
		"information_registers/prices.yaml": file("kind: information_register\nname: Prices\nperiodic: true\ndimensions:\n" +
			"  - {name: item, type: ref, ref: Catalog.Items}\n" + get("prices_dims", "") +
			"fields:\n  - {name: price, type: decimal, precision: 18, scale: 2}\n"),
	}
}

func TestRun_StrictTableCheck(t *testing.T) {
	cases := []struct {
		name   string
		change map[string]string
		want   string // bös - qabul qilinadi; aks holda xabarda bölişi kerak
	}{
		{"resurs aniqligi 3->2", map[string]string{"stock_scale": "2"}, "quantity"},
		{"resurs aniqligi 3->4", map[string]string{"stock_scale": "4"}, "quantity"},
		{"jamlanmali registrga yangi ölçov", map[string]string{"stock_dims": "  - {name: store, type: ref, ref: Catalog.Stores}\n", "stock_lock": "item, store"}, "store"},
		{"jamlanmasiz registrga yangi ölçov", map[string]string{"moves_dims": "  - {name: store, type: ref, ref: Catalog.Stores}\n", "moves_lock": "item, store"}, "store"},
		{"maʼlumot registriga yangi ölçov", map[string]string{"prices_dims": "  - {name: store, type: ref, ref: Catalog.Stores}\n"}, "store"},
		{"enum qiymati qöşildi", map[string]string{"moves_enum": "a, b, c"}, ""},
		{"yangi resurs (jamlanmasiz)", map[string]string{"moves_res": "  - {name: amount, type: decimal, precision: 18, scale: 2}\n"}, ""},
		{"yangi resurs (jamlanmali)", map[string]string{"stock_res": "  - {name: amount, type: decimal, precision: 18, scale: 2}\n"}, ""},
		{"yangi rekvizit", map[string]string{"moves_attr": "  - {name: note, type: string, length: 50}\n"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dbPath := filepath.Join(testutil.TempDir(t), "app.db")
			_, stop := startApp(t, strictSchema(nil), dbPath)
			if err := stop(); err != nil {
				t.Fatal(err)
			}
			if c.want == "" {
				_, stop := startApp(t, strictSchema(c.change), dbPath)
				if err := stop(); err != nil {
					t.Fatal(err)
				}
				return
			}
			// Rad etilmasa Run tinglaşda kutib qoladi - vaqt çegarasi bilan (bu holda xato "context deadline" emas, nil).
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			err := Run(ctx, strictSchema(c.change), Options{Addr: "127.0.0.1:0", DBPath: dbPath, Logf: func(string, ...any) {}})
			if err == nil || !errors.Is(err, ErrSchemaIncompatible) || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("rad etilişi kerak edi (%q), olingan: %v", c.want, err)
			}
		})
	}
}

// Tekşiruv H7 (2026-12-19): eski saqlaş formatidagi baza va qöllab bölmaydigan sxema özgarişi - dastur oçilmaydi
// va baza HECH özgarmaydi. Avval saqlaş formati tuzilma tekşiruvidan OLDIN yangilanardi: dastur rad etsa ham baza
// yangi formatda qolardi va eski dastur ("faylda yangiroq format") ham uni oçmasdi.
func TestRun_RefusedChangeKeepsStorageFormat(t *testing.T) {
	dir := testutil.TempDir(t)
	dbPath := filepath.Join(dir, "app.db")
	_, stop := startApp(t, strictSchema(nil), dbPath)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	setFormat := func(v string) {
		t.Helper()
		db, err := sql.Open("sqlite", dbPath)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.Exec("UPDATE "+metaTable+" SET value = ? WHERE key = ?", v, metaStorageFormat); err != nil {
			t.Fatal(err)
		}
	}
	format := func() string {
		t.Helper()
		db, err := sql.Open("sqlite", dbPath)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var v string
		if err := db.QueryRow("SELECT value FROM "+metaTable+" WHERE key = ?", metaStorageFormat).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	setFormat("3")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := Run(ctx, strictSchema(map[string]string{"stock_scale": "2"}), Options{Addr: "127.0.0.1:0", DBPath: dbPath, Logf: func(string, ...any) {}})
	if err == nil || !errors.Is(err, ErrSchemaIncompatible) {
		t.Fatalf("rad etilişi kerak edi, olingan: %v", err)
	}
	if got := format(); got != "3" {
		t.Fatalf("rad etilgan oçişdan keyin saqlaş formati %s (3 qolişi kerak edi)", got)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "*.before-format-*")); len(m) != 0 {
		t.Fatalf("rad etilgan oçişda format zaxirasi olingan: %v", m)
	}

	// Sxema özgarmagan bölsa format odatdagidek yangilanadi.
	_, stop = startApp(t, strictSchema(nil), dbPath)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	if got := format(); got == "3" {
		t.Fatalf("mos sxema bilan format yangilanmadi: %s", got)
	}
}

// Formatni yangilaş va mos kelmagan moslaştiriş (2026-12-20): tuzilma tekşiruvidan ötgan özgariş moslaştirişning özida
// xato bersa (masalan ishlatilgan enum qiymati olib taşlangan), şu oçişda yangilangan saqlaş formati ham bekor bölişi
// kerak - baza format yangilanişidan oldingi zaxiradan avtomatik tiklanadi va eski dastur uni oçadi. Avval baza yangi
// formatda, lekin eski sxema versiyasida qolardi: yangi dastur moslaştiraolmasdi, eski dastur "yangiroq format" derdi.
func TestRun_FailedMigrationRestoresStorageFormat(t *testing.T) {
	dir := testutil.TempDir(t)
	dbPath := filepath.Join(dir, "app.db")
	schema := func(kinds string) fstest.MapFS {
		return fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n" +
			"  - {name: title, type: string, length: 50}\n  - {name: kind, type: enum, values: [" + kinds + "]}\n")}}
	}
	url, stop := startApp(t, schema("a, b"), dbPath)
	compatClient{t, url}.do("POST", "/api/v1/catalogs/Items", map[string]any{"title": "X", "kind": "b"})
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	meta := func(key string) string {
		t.Helper()
		db, err := sql.Open("sqlite", dbPath)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var v string
		if err := db.QueryRow("SELECT value FROM "+metaTable+" WHERE key = ?", key).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE "+metaTable+" SET value = '3' WHERE key = ?", metaStorageFormat); err != nil {
		t.Fatal(err)
	}
	db.Close()
	version := meta(metaSchemaVersion)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err = Run(ctx, schema("a"), Options{Addr: "127.0.0.1:0", DBPath: dbPath, Logf: func(string, ...any) {}})
	if err == nil || !strings.Contains(err.Error(), "1 ta yozuvda") || !strings.Contains(err.Error(), "tiklandi") {
		t.Fatalf("moslaştiriş xatosi va tiklaş haqida xabar kutilgan edi: %v", err)
	}
	if got := meta(metaStorageFormat); got != "3" {
		t.Fatalf("saqlaş formati tiklanmadi: %s", got)
	}
	if got := meta(metaSchemaVersion); got != version {
		t.Fatalf("sxema versiyasi özgarib qolgan: %s", got)
	}
	// Eski dastur (eski sxema) bazani oçadi, maʼlumot joyida.
	url, stop = startApp(t, schema("a, b"), dbPath)
	defer func() { _ = stop() }()
	if out := (compatClient{t, url}).do("GET", "/api/v1/catalogs/Items?limit=10", nil); out == nil {
		t.Fatal("eski dastur bazani oçmadi")
	}
}
