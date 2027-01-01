package standalone

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/autobackup"
	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

func itemsSchema(extraAttr bool) fstest.MapFS {
	yaml := "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 100\n"
	if extraAttr {
		yaml += "  - name: code\n    type: string\n    length: 20\n"
	}
	return fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte(yaml)}}
}

// startApp — Run'ni fonda ishga tushiradi va tayyor bo'lgach bazaviy URL'ni
// qaytaradi; stop — ctx'ni bekor qilib Run natijasini kutadi.
func startApp(t *testing.T, schema fs.FS, dbPath string) (string, func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, schema, Options{
			Addr:   "127.0.0.1:0",
			DBPath: dbPath,
			Ready:  func(addr string) { ready <- addr },
			Logf:   func(string, ...any) {},
		})
	}()
	select {
	case addr := <-ready:
		stop := func() error {
			cancel()
			select {
			case err := <-done:
				return err
			case <-time.After(time.Minute): // -race bilan CI'da ketayotgan iş 10 soniyadan uzoq tugaydi
				return errors.New("Run bir daqiqada to'xtamadi")
			}
		}
		return "http://" + addr, stop
	case err := <-done:
		cancel()
		t.Fatalf("Run ishga tushmadi: %v", err)
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("Run 10 soniyada tayyor bo'lmadi")
	}
	return "", nil
}

func TestRun_FreshDB_ServesAPI_AndPersistsAcrossRestart(t *testing.T) {
	dbPath := filepath.Join(testutil.TempDir(t), "app.db")

	base, stop := startApp(t, itemsSchema(false), dbPath)
	resp, err := http.Get(base + "/api/v1/schema")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /schema: %v %v", resp, err)
	}
	resp.Body.Close()
	resp, err = http.Post(base+"/api/v1/catalogs/Items", "application/json", bytes.NewBufferString(`{"title":"Noutbuk"}`))
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /catalogs/Items: %v %v", resp, err)
	}
	resp.Body.Close()
	if err := stop(); err != nil {
		t.Fatalf("to'xtatish: %v", err)
	}

	// Qayta ishga tushirish — o'sha fayl, o'sha sxema: DDL qayta qo'llanmaydi,
	// ma'lumot saqlangan.
	base, stop = startApp(t, itemsSchema(false), dbPath)
	defer func() {
		if err := stop(); err != nil {
			t.Errorf("to'xtatish: %v", err)
		}
	}()
	resp, err = http.Get(base + "/api/v1/catalogs/Items")
	if err != nil {
		t.Fatalf("GET /catalogs/Items: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var items []map[string]any
	if err := json.Unmarshal(body, &items); err != nil || len(items) != 1 || items[0]["title"] != "Noutbuk" {
		t.Fatalf("qayta ishga tushirishdan keyin ma'lumot saqlanmagan: %s (%v)", body, err)
	}
}

// TestRun_CatalogFieldAdded_MigratesInstead — 2026-09-27'dan beri Catalog/
// Document DDL o'zgarishi endi rad etilmaydi, YANGI baza yaratmasdan
// migratsiya qilinadi (qarang checkSchemaVersion/otherTablesMatch).
func TestRun_CatalogFieldAdded_MigratesInstead(t *testing.T) {
	dbPath := filepath.Join(testutil.TempDir(t), "app.db")
	base, stop := startApp(t, itemsSchema(false), dbPath)
	resp, err := http.Post(base+"/api/v1/catalogs/Items", "application/json", bytes.NewBufferString(`{"title":"Noutbuk"}`))
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /catalogs/Items: %v %v", resp, err)
	}
	resp.Body.Close()
	if err := stop(); err != nil {
		t.Fatalf("to'xtatish: %v", err)
	}

	// Qayta ishga tushirish yangi maydon bilan — rad etilmasligi, ustun
	// qo'shilgan holda ishlashi kerak; eski qatorning `title`i saqlangan.
	var logs []string
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, itemsSchema(true), Options{
			Addr: "127.0.0.1:0", DBPath: dbPath,
			Ready: func(addr string) { ready <- addr },
			Logf:  func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) },
		})
	}()
	var base2 string
	select {
	case addr := <-ready:
		base2 = "http://" + addr
	case err := <-done:
		t.Fatalf("yangi maydon bilan ishga tushish rad etildi (migratsiya kutilgandi): %v", err)
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("Run 10 soniyada tayyor bo'lmadi")
	}
	defer func() {
		cancel()
		<-done
	}()

	resp, err = http.Get(base2 + "/api/v1/catalogs/Items")
	if err != nil {
		t.Fatalf("GET /catalogs/Items: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var items []map[string]any
	if err := json.Unmarshal(body, &items); err != nil || len(items) != 1 || items[0]["title"] != "Noutbuk" {
		t.Fatalf("migratsiyadan keyin eski ma'lumot saqlanmagan: %s (%v)", body, err)
	}
	if code, ok := items[0]["code"]; ok && code != nil {
		t.Errorf("yangi ustun eski qatorda NULL bo'lishi kerak, olingani: %v", code)
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "moslashtirildi") {
		t.Errorf("migratsiya log'i kutilgandi, olingani: %q", joined)
	}
}

// registerSchema — Register bilan sxema (append-only, migratsiya
// QAMRAMAYDI): rejectSchemaChange testida ishlatiladi.
func registerSchema(extraResource bool) fstest.MapFS {
	cat := "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 100\n"
	res := "  - name: quantity\n    type: decimal\n    precision: 18\n    scale: 3\n"
	if extraResource {
		res += "  - name: batch\n    type: decimal\n    precision: 18\n    scale: 3\n"
	}
	reg := "kind: register\nname: Stock\ntype: balance\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\nlock_order: [item]\nresources:\n" + res
	return fstest.MapFS{
		"catalogs/items.yaml":  &fstest.MapFile{Data: []byte(cat)},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte(reg)},
	}
}

// TestRun_RegisterChanged_RefusesToStart — Register resursi aniqligining özgarişi migratsiya qamrovidan tashqarida —
// rad etiladi (ustun QO'SHISH ruxsat, 2026-10-08; ustunni OLIB TAŞLAŞ ham 2026-12-20 dan ruxsat - tekşiruv M6,
// ustun maʼlumoti bilan saqlanadi).
func TestRun_RegisterChanged_RefusesToStart(t *testing.T) {
	dbPath := filepath.Join(testutil.TempDir(t), "app.db")
	_, stop := startApp(t, registerSchema(false), dbPath)
	if err := stop(); err != nil {
		t.Fatalf("to'xtatish: %v", err)
	}
	changed := registerSchema(false)
	changed["registers/stock.yaml"] = &fstest.MapFile{Data: []byte(strings.Replace(string(changed["registers/stock.yaml"].Data), "scale: 3", "scale: 2", 1))}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := Run(ctx, changed, Options{Addr: "127.0.0.1:0", DBPath: dbPath, Logf: func(string, ...any) {}})
	if err == nil || !strings.Contains(err.Error(), "migratsiya qamrovidan tashqarida") || !errors.Is(err, ErrSchemaIncompatible) {
		t.Fatalf("register o'zgarishi rad etilishi kerak edi, olingan: %v", err)
	}
	// GUI taklifi (2026-12-01): eski fayl zaxira nomiga o'tadi, yangi baza bilan ishga tushadi.
	backup, err := backupDBFiles(dbPath)
	if err != nil {
		t.Fatalf("backupDBFiles: %v", err)
	}
	if _, err := os.Stat(backup); err != nil {
		t.Errorf("zaxira fayl yo'q: %v", err)
	}
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Errorf("asl fayl joyida qolgan: %v", err)
	}
	_, stop = startApp(t, changed, dbPath)
	if err := stop(); err != nil {
		t.Fatalf("yangi baza bilan ishga tushmadi: %v", err)
	}
}

// registerSchemaWithCatalogField — registerSchema bilan bir xil, faqat
// Catalog'ga ixtiyoriy qo'shimcha maydon qo'shadi (Register O'ZGARMAYDI).
func registerSchemaWithCatalogField(extraCatalogField bool) fstest.MapFS {
	cat := "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 100\n"
	if extraCatalogField {
		cat += "  - name: code\n    type: string\n    length: 20\n"
	}
	reg := "kind: register\nname: Stock\ntype: balance\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\nlock_order: [item]\nresources:\n  - name: quantity\n    type: decimal\n    precision: 18\n    scale: 3\n"
	return fstest.MapFS{
		"catalogs/items.yaml":  &fstest.MapFile{Data: []byte(cat)},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte(reg)},
	}
}

// TestRun_CatalogChanged_RegisterUnchanged_DoesNotFalselyReject — regressiya:
// qo'lda (brauzer/exe) sinovda topilgan bug — `otherTablesMatch` Register
// haqiqatan O'ZGARMAGAN bo'lsa ham "o'zgargan" deb topgan edi, chunki SQLite
// `sqlite_master.sql` saqlashda YAKUNIY `;`ni OLIB TASHLAYDI, generator esa
// uni matnga qo'shadi — solishtirishda ";" farqi soxta ziddiyat sifatida
// ko'rinardi. Faqat Catalog o'zgarganda (Register bir xil qolganda) ham
// migratsiya muvaffaqiyatli o'tishi kerak.
func TestRun_CatalogChanged_RegisterUnchanged_DoesNotFalselyReject(t *testing.T) {
	dbPath := filepath.Join(testutil.TempDir(t), "app.db")
	_, stop := startApp(t, registerSchemaWithCatalogField(false), dbPath)
	if err := stop(); err != nil {
		t.Fatalf("to'xtatish: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, registerSchemaWithCatalogField(true), Options{
			Addr: "127.0.0.1:0", DBPath: dbPath,
			Ready: func(addr string) { ready <- addr },
			Logf:  func(string, ...any) {},
		})
	}()
	select {
	case <-ready:
		cancel()
		<-done
	case err := <-done:
		if err != nil && strings.Contains(err.Error(), "register_stock") {
			t.Fatalf("Register o'zgarmagan bo'lsa ham soxta ziddiyat topildi: %v", err)
		}
		t.Fatalf("faqat Catalog o'zgarishi migratsiya bilan qabul qilinishi kerak edi: %v", err)
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("Run 10 soniyada tayyor bo'lmadi")
	}
}

func TestRun_InvalidSchema_CreatesNoFile(t *testing.T) {
	dbPath := filepath.Join(testutil.TempDir(t), "app.db")
	bad := fstest.MapFS{"catalogs/x.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nattributes: []\n")}}
	if err := Run(context.Background(), bad, Options{Addr: "127.0.0.1:0", DBPath: dbPath, Logf: func(string, ...any) {}}); err == nil {
		t.Fatal("noto'g'ri sxema uchun xato kutilgandi")
	}
	if _, err := os.Stat(dbPath); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("noto'g'ri sxemada ma'lumotlar fayli yaratilmasligi kerak edi: %v", err)
	}
}

func TestRun_ForeignSQLiteFile_Rejected(t *testing.T) {
	dbPath := filepath.Join(testutil.TempDir(t), "begona.db")
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	if _, err := eng.DB().Exec("CREATE TABLE boshqa (x TEXT)"); err != nil {
		t.Fatalf("jadval: %v", err)
	}
	_ = eng.Close()

	err = Run(context.Background(), itemsSchema(false), Options{Addr: "127.0.0.1:0", DBPath: dbPath, Logf: func(string, ...any) {}})
	if err == nil || !strings.Contains(err.Error(), "IRMOQ ilovasi ma'lumotlar fayli emas") {
		t.Fatalf("begona SQLite fayli rad etilishi kerak edi, olingan: %v", err)
	}
}

func setMeta(t *testing.T, dbPath, key, value string) {
	t.Helper()
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	var stmt string
	if value == "" {
		stmt = "DELETE FROM irmoq_meta WHERE key = ?"
		_, err = eng.DB().Exec(stmt, key)
	} else {
		_, err = eng.DB().Exec("INSERT INTO irmoq_meta (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", key, value)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func getMeta(t *testing.T, dbPath, key string) string {
	t.Helper()
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	var v string
	_ = eng.DB().QueryRow("SELECT value FROM irmoq_meta WHERE key = ?", key).Scan(&v)
	return v
}

// Dasturdan YANGIROQ saqlash formatidagi baza ochilmaydi va o'zgartirilmaydi — sxema versiyasi
// farq qilsa ham eski dastur uni "migratsiya" qilishga urinmaydi.
func TestRun_NewerStorageFormat_Refused(t *testing.T) {
	dbPath := filepath.Join(testutil.TempDir(t), "app.db")
	_, stop := startApp(t, itemsSchema(false), dbPath)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	setMeta(t, dbPath, "storage_format", "99")
	setMeta(t, dbPath, "schema_version", "boshqa-versiya")

	err := Run(context.Background(), itemsSchema(false), Options{Addr: "127.0.0.1:0", DBPath: dbPath, Logf: func(string, ...any) {}})
	if err == nil || !strings.Contains(err.Error(), "yangiroq saqlash formatida") {
		t.Fatalf("yangiroq format rad etilishi kerak edi: %v", err)
	}
	if got := getMeta(t, dbPath, "schema_version"); got != "boshqa-versiya" {
		t.Errorf("rad etilgan bazaga tegilmasligi kerak, schema_version=%q", got)
	}
}

// Format yozuvi yöq yoki 1-2 formatdagi (v0.7.0 dan oldingi, pilotdan oldingi) baza oçilmaydi va özgartirilmaydi
// (tekşiruv M4, 2026-12-20). Avval u joriy format deb belgilanib, yangi format qadamlarisiz (masalan hujjat sanasi
// ustunisiz) buzuq holda oçilardi. B51a: bu formatlar qöllab-quvvatlanmaydi.
func TestRun_LegacyStorageFormat_Refused(t *testing.T) {
	for _, legacy := range []string{"", "2"} {
		dbPath := filepath.Join(testutil.TempDir(t), "app.db")
		_, stop := startApp(t, itemsSchema(false), dbPath)
		if err := stop(); err != nil {
			t.Fatal(err)
		}
		setMeta(t, dbPath, "storage_format", legacy)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := Run(ctx, itemsSchema(false), Options{Addr: "127.0.0.1:0", DBPath: dbPath, Logf: func(string, ...any) {}})
		cancel()
		if err == nil || !strings.Contains(err.Error(), "qo'llab-quvvatlanmaydi") {
			t.Fatalf("format %q rad etilişi kerak edi: %v", legacy, err)
		}
		if got := getMeta(t, dbPath, "storage_format"); got != legacy {
			t.Errorf("rad etilgan bazaga tegilmasligi kerak, storage_format=%q", got)
		}
	}
}

// Zaxira foydalanuvchilar/rollar faylini ham saqlaydi va tiklaydi (aks holda boshqa kompyuterda
// tiklangan baza ochiq rejimda qolardi).
func TestBackupRestore_CarriesAuthFile(t *testing.T) {
	dir := testutil.TempDir(t)
	dbPath := filepath.Join(dir, "app.db")
	_, stop := startApp(t, itemsSchema(false), dbPath)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(autobackup.AuthFile(dbPath), []byte(`{"users":{"boss":{"hash":"x","roles":["admin"]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := autobackup.Command(ctx, dbPath, autobackup.AuthFile(dbPath), filepath.Join(dir, "bk")+string(filepath.Separator), 0, ""); err != nil {
		t.Fatalf("backup: %v", err)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "bk", "*.db"))
	if len(matches) != 1 {
		t.Fatalf("nusxa topilmadi: %v", matches)
	}
	if _, err := os.Stat(autobackup.AuthFile(matches[0])); err != nil {
		t.Fatalf("zaxira yonida foydalanuvchilar fayli yo'q: %v", err)
	}
	// Joriy auth o'zgarib ketgan deb tasavvur qilamiz, tiklash uni zaxiradagisi bilan almashtiradi.
	if err := os.WriteFile(autobackup.AuthFile(dbPath), []byte(`{"users":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := autobackup.Command(ctx, dbPath, autobackup.AuthFile(dbPath), "", 0, matches[0]); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if e, err := sqlite.Open(dbPath); err != nil {
		t.Fatal(err)
	} else {
		v, _, err := e.Setting(ctx, storage.SettingRestored) // baza almaşuvi tiklanganini şundan biladi
		if _ = e.Close(); err != nil || v == "" {
			t.Errorf("tiklangan baza belgisi: %q %v", v, err)
		}
	}
	got, _ := os.ReadFile(autobackup.AuthFile(dbPath))
	if !strings.Contains(string(got), "boss") {
		t.Errorf("foydalanuvchilar fayli tiklanmadi: %s", got)
	}
	if olds, _ := filepath.Glob(autobackup.AuthFile(dbPath) + ".before-restore-*"); len(olds) != 1 {
		t.Errorf("eski auth fayli chetga surilmagan: %v", olds)
	}
}

// AllowDestructive: registrdan olib tashlangan ustun ma'lumoti bilan o'chiriladi (2026-10-08); bayroqsiz - rad etiladi.
func TestRun_AllowDestructive_DropsRemovedColumn(t *testing.T) {
	dbPath := filepath.Join(testutil.TempDir(t), "app.db")
	_, stop := startApp(t, registerSchema(true), dbPath)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	var logs []string
	go func() {
		done <- Run(ctx, registerSchema(false), Options{Addr: "127.0.0.1:0", DBPath: dbPath, AllowDestructive: true,
			Ready: func(a string) { ready <- a }, Logf: func(f string, a ...any) { logs = append(logs, f) }})
	}()
	select {
	case <-ready:
	case err := <-done:
		t.Fatalf("AllowDestructive bilan ishga tushishi kerak edi: %v", err)
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("tayyor bo'lmadi")
	}
	cancel()
	<-done
	if !strings.Contains(strings.Join(logs, "\n"), "moslashtirildi") {
		t.Errorf("log: %v", logs)
	}
}
