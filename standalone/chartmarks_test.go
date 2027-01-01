package standalone

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Rad etilgan belgi qatlamda saqlanib qoladi. Dastur baribir oçiladi: bazadagi eski belgi işlaydi, administrator ogohlantiriş
// köradi va xalaqit bergan hujjatni bekor qilib, sxemani özgartirmasdan "▶" bosadi. Avval dastur umuman oçilmasdi.
func TestRun_RejectedChartMark(t *testing.T) {
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	chart := func(mark, extra string) string {
		return "kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: a, code: \"5010\", title: A" + mark + "}\n  - {name: b, code: \"8500\", title: B}\n" + extra
	}
	const rent = "  - {name: c, code: \"001\", title: C, off_balance: true}\n"
	schema := fstest.MapFS{
		"charts/main.yaml":               f(chart("", "")),
		"accounting_registers/main.yaml": f("kind: accounting_register\nname: Journal\nchart: Main\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n"),
		"documents/entry.yaml": f("kind: document\nname: Entry\nheader:\n  - {name: debit, type: string, length: 20}\n  - {name: credit, type: string, length: 20, optional: true}\n" +
			"post_ledgers: [Journal]\nscript_inline: |\n  entries.Journal.add({debit: header.debit, credit: header.credit, amount: decimal(\"5.00\")})\n"),
	}
	dbPath := filepath.Join(testutil.TempDir(t), "app.db")
	base, stop := startApp(t, schema, dbPath)
	call := func(method, path, body string, want int) map[string]any {
		t.Helper()
		code, m := doReq(t, method, base+"/api/v1/"+path, body)
		if code != want {
			t.Fatalf("%s %s: %d %v", method, path, code, m)
		}
		return m
	}
	entry := func(debit, credit string, want int) string {
		t.Helper()
		id := call(http.MethodPost, "documents/Entry", fmt.Sprintf(`{"header":{"debit":%q,"credit":%q}}`, debit, credit), http.StatusCreated)["id"].(string)
		call(http.MethodPost, "documents/Entry/"+id+"/post", `{"period":"2026-07-05T09:00:00Z"}`, want)
		return id
	}
	put := func(text string) {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"content": text})
		call(http.MethodPut, "configurator/file?path=charts/main.yaml", string(b), http.StatusOK)
	}
	restart := func() {
		t.Helper()
		if err := stop(); err != nil {
			t.Fatal(err)
		}
		base, stop = startApp(t, schema, dbPath)
	}
	problems := func() string {
		return fmt.Sprint(call(http.MethodGet, "metadata", "", http.StatusOK)["chart_problems"])
	}

	id := entry("a", "b", http.StatusOK)
	put(chart(", off_balance: true", ""))
	call(http.MethodPost, "configurator/reload", "", http.StatusConflict)
	for range 2 { // har oçilişda qayta sinaladi
		restart()
		if got := problems(); !strings.Contains(got, "Dt 5010 Kt 8500") || !strings.Contains(got, "Main: 5010") {
			t.Errorf("ogohlantiriş: %s", got)
		}
	}
	id2 := entry("a", "b", http.StatusOK)
	for _, d := range []string{id, id2} {
		call(http.MethodPost, "documents/Entry/"+d+"/unpost", "", http.StatusNoContent)
	}
	call(http.MethodPost, "configurator/reload", "", http.StatusOK)
	entry("a", "b", http.StatusUnprocessableEntity)
	entry("a", "", http.StatusOK)
	restart()
	if got := problems(); got != "<nil>" {
		t.Errorf("belgi yozilgandan keyin: %s", got)
	}

	// Qatlam yuklanmasa dastur asos sxema bilan oçiladi: undagi hisoblarda belgi yöq, bazadagisi esa olib taşlanmaydi.
	put(chart(", off_balance: true", rent))
	call(http.MethodPost, "configurator/reload", "", http.StatusOK)
	entry("c", "", http.StatusOK)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := eng.PutConfigLayerFile(context.Background(), storage.ConfigLayerFile{Path: "charts/main.yaml", Content: []byte("kind: chart_of_accounts\nname: Main\naccounts: buzuq\n")}); err != nil {
		t.Fatal(err)
	}
	_ = eng.Close()
	base, stop = startApp(t, schema, dbPath)
	defer func() { _ = stop() }()
	entry("a", "", http.StatusOK)
	entry("001", "", http.StatusOK)
	entry("a", "b", http.StatusUnprocessableEntity)
}

// Belgi rad etilib, tuzilma yangi sxemaga ötgan bazada eski fayllar qaytarilsa ham moslaştiriş yuradi: avval bazadagi versiya
// eskiligiça qolib, u ötkazib yuborilardi va maydon eski nomi bilan topilmasdi.
func TestRun_RejectedMarkThenOldFiles(t *testing.T) {
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	schema := func(mark, field string) fstest.MapFS {
		return fstest.MapFS{
			"charts/main.yaml":               f("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: a, code: \"5010\", title: A" + mark + "}\n  - {name: b, code: \"8500\", title: B}\n"),
			"accounting_registers/main.yaml": f("kind: accounting_register\nname: Journal\nchart: Main\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n"),
			"catalogs/items.yaml":            f("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 40}\n  - {name: " + field + ", id: note-id, type: string, length: 40, optional: true}\n"),
			"documents/entry.yaml":           f("kind: document\nname: Entry\nheader:\n  - {name: x, type: string, length: 20, optional: true}\npost_ledgers: [Journal]\nscript_inline: |\n  entries.Journal.add({debit: \"a\", credit: \"b\", amount: decimal(\"5.00\")})\n"),
		}
	}
	dbPath := filepath.Join(testutil.TempDir(t), "app.db")
	var base string
	call := func(path, body string, want int) map[string]any {
		t.Helper()
		code, m := doReq(t, http.MethodPost, base+"/api/v1/"+path, body)
		if code != want {
			t.Fatalf("%s: %d %v", path, code, m)
		}
		return m
	}
	for i, s := range []fstest.MapFS{schema("", "note"), schema(", off_balance: true", "remark"), schema("", "note")} {
		var stop func() error
		base, stop = startApp(t, s, dbPath)
		call("catalogs/Items", []string{`{"title":"1","note":"x"}`, `{"title":"2","remark":"x"}`, `{"title":"3","note":"x"}`}[i], http.StatusCreated)
		if i == 0 {
			id := call("documents/Entry", `{"header":{}}`, http.StatusCreated)["id"].(string)
			call("documents/Entry/"+id+"/post", `{"period":"2026-07-05T09:00:00Z"}`, http.StatusOK)
		}
		if err := stop(); err != nil {
			t.Fatal(err)
		}
	}
}

// Yangilaniş tuzilmani özgartirib, keyin maʼlumot migratsiyasida yiqildi (yoki "▶" oxirgi qadamda). Eski dastur va eski fayllar
// qaytarilsa, baza ularga moslaşadi: avval bazadagi versiya eskiligiça qolib, moslaştiriş ötkazib yuborilardi, ustun esa yangi
// nomda edi.
func TestRun_FailedUpdateThenOldFiles(t *testing.T) {
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	items := func(field string) string {
		return "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 40}\n  - {name: " + field + ", id: note-id, type: string, length: 40, optional: true}\n"
	}
	old := fstest.MapFS{"app.yaml": f("kind: app\nversion: \"1.0.0\"\n"), "catalogs/items.yaml": f(items("note"))}
	add := func(t *testing.T, base, field string) {
		t.Helper()
		if code, m := doReq(t, http.MethodPost, base+"/api/v1/catalogs/Items", `{"title":"x","`+field+`":"y"}`); code != http.StatusCreated {
			t.Fatalf("%s: %d %v", field, code, m)
		}
	}

	t.Run("yangi dastur", func(t *testing.T) {
		dbPath := filepath.Join(testutil.TempDir(t), "app.db")
		base, stop := startApp(t, old, dbPath)
		add(t, base, "note")
		if err := stop(); err != nil {
			t.Fatal(err)
		}
		next := fstest.MapFS{"app.yaml": f("kind: app\nversion: \"2.0.0\"\nmigrations:\n  - {version: \"2.0.0\", script: migrations/m.tengo}\n"), "catalogs/items.yaml": f(items("remark")),
			"migrations/m.tengo": f("reject(\"qoldiq mos emas\")\n")}
		for range 2 {
			err := Run(context.Background(), next, Options{Addr: "127.0.0.1:0", DBPath: dbPath, Logf: func(string, ...any) {}})
			if err == nil || !strings.Contains(err.Error(), "qoldiq mos emas") {
				t.Fatalf("yangilaniş: %v", err)
			}
		}
		base, stop = startApp(t, old, dbPath)
		add(t, base, "note")
		if err := stop(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("▶", func(t *testing.T) {
		dbPath := filepath.Join(testutil.TempDir(t), "app.db")
		base, stop := startApp(t, old, dbPath)
		add(t, base, "note")
		put := func(text string) {
			t.Helper()
			b, _ := json.Marshal(map[string]string{"content": text})
			if code, m := doReq(t, http.MethodPut, base+"/api/v1/configurator/file?path=catalogs/items.yaml", string(b)); code != http.StatusOK {
				t.Fatalf("fayl: %d %v", code, m)
			}
		}
		exec := func(q string) {
			t.Helper()
			db, err := sql.Open("sqlite", dbPath)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if _, err := db.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		// Oxirgi qadam (sxema versiyasini yoziş) yiqiladi, moslaştirişning özi - yöq.
		exec("CREATE TRIGGER stuck BEFORE UPDATE ON " + metaTable + " WHEN NEW.key = '" + metaSchemaVersion + "' AND NEW.value NOT LIKE '%" + unfinished + "' BEGIN SELECT RAISE(ABORT, 'disk tölgan'); END")
		put(items("remark"))
		if code, m := doReq(t, http.MethodPost, base+"/api/v1/configurator/reload", ""); code != http.StatusInternalServerError || !strings.Contains(fmt.Sprint(m["error"]), "disk tölgan") {
			t.Fatalf("▶: %d %v", code, m)
		}
		add(t, base, "remark")
		exec("DROP TRIGGER stuck")
		put(items("note")) // "▶" bosilmadi, dastur yopildi
		if err := stop(); err != nil {
			t.Fatal(err)
		}
		base, stop = startApp(t, old, dbPath)
		add(t, base, "note")
		if err := stop(); err != nil {
			t.Fatal(err)
		}
	})
}

// Yangilaş işlovçisi rad etilgan belgilarni kutadi va "▶" belgilarni yozgaç bajariladi. Işlovçi xato bersa (yoki "▶" yarmida
// qolsa) keyingi "▶" uni qayta bajaradi: sxema özgarmagani uni ötkazib yuborişga sabab emas.
func TestRun_HandlersWaitForMarks(t *testing.T) {
	for _, badLayer := range []bool{false, true} { // true - belgi rad etilmagan, lekin qatlam yuklanmagani uçun yozilmagan
		t.Run(fmt.Sprintf("qatlam buzuq=%v", badLayer), func(t *testing.T) { handlersWaitForMarks(t, badLayer) })
	}
}

func handlersWaitForMarks(t *testing.T, badLayer bool) {
	const good = "kind: report\nname: List\nquery: |\n  SELECT i.title AS title FROM Catalog.Items AS i\n"
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	schema := func(version, mark string) fstest.MapFS {
		out := fstest.MapFS{
			"app.yaml":                       f("kind: app\nsynonyms: {en: Shop}\nversion: \"" + version + "\"\n"),
			"charts/main.yaml":               f("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: a, code: \"5010\", title: A" + mark + "}\n  - {name: b, code: \"8500\", title: B}\n"),
			"accounting_registers/main.yaml": f("kind: accounting_register\nname: Journal\nchart: Main\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n"),
			"catalogs/items.yaml":            f("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 40}\n"),
			"documents/entry.yaml": f("kind: document\nname: Entry\nheader:\n  - {name: debit, type: string, length: 20}\n  - {name: credit, type: string, length: 20, optional: true}\n" +
				"post_ledgers: [Journal]\nscript_inline: |\n  entries.Journal.add({debit: header.debit, credit: header.credit, amount: decimal(\"5.00\")})\n"),
		}
		if mark != "" {
			out["processors/count.yaml"] = f("kind: processor\nname: Count\nscript_inline: |\n  rows := query.run(\"SELECT a.code AS code FROM Chart.Main AS a WHERE a.off_balance = true\", {})\n" +
				"  if len(query.run(\"SELECT i.title AS title FROM Catalog.Items AS i WHERE i.title = 'band'\", {})) > 0 { reject(\"avval band yozuvni öçiring\") }\n" +
				"  for r in rows { catalogs.Items.add({title: \"belgili \" + r.code}) }\n")
			out["updates/count.yaml"] = f("kind: update_handler\nname: Count\nversion: \"1.1.0\"\nprocessor: Count\n")
		}
		return out
	}
	dbPath := filepath.Join(testutil.TempDir(t), "app.db")
	base, stop := startApp(t, schema("1.0.0", ""), dbPath)
	call := func(method, path, body string, want int) map[string]any {
		t.Helper()
		code, m := doReq(t, method, base+"/api/v1/"+path, body)
		if code != want {
			t.Fatalf("%s %s: %d %v", method, path, code, m)
		}
		return m
	}
	busy := call(http.MethodPost, "catalogs/Items", `{"title":"band"}`, http.StatusCreated)["id"].(string)
	id := call(http.MethodPost, "documents/Entry", `{"header":{"debit":"a","credit":"b"}}`, http.StatusCreated)["id"].(string)
	call(http.MethodPost, "documents/Entry/"+id+"/post", `{"period":"2026-07-05T09:00:00Z"}`, http.StatusOK)
	put := func(text string) {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"content": text})
		call(http.MethodPut, "configurator/file?path=reports/list.yaml", string(b), http.StatusOK)
	}
	if badLayer {
		put(good)
		call(http.MethodPost, "configurator/reload", "", http.StatusOK)
		call(http.MethodPost, "documents/Entry/"+id+"/unpost", "", http.StatusNoContent) // provodka xalaqit bermaydi, sabab - faqat qatlam
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	if badLayer {
		eng, err := sqlite.Open(dbPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := eng.PutConfigLayerFile(context.Background(), storage.ConfigLayerFile{Path: "reports/list.yaml", Content: []byte("kind: report\nname: List\nquery: buzuq\n")}); err != nil {
			t.Fatal(err)
		}
		_ = eng.Close()
	}
	base, stop = startApp(t, schema("1.1.0", ", off_balance: true"), dbPath)
	defer func() { _ = stop() }()
	items := func() string {
		t.Helper()
		resp, err := http.Get(base + "/api/v1/catalogs/Items")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var list []map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
			t.Fatal(err)
		}
		var s []string
		for _, r := range list {
			s = append(s, fmt.Sprint(r["title"]))
		}
		return strings.Join(s, ",")
	}
	if got := items(); got != "band" {
		t.Errorf("işlovçi belgilarni kutmadi: %q", got)
	}
	if badLayer {
		put(good)
	} else {
		call(http.MethodPost, "documents/Entry/"+id+"/unpost", "", http.StatusNoContent)
	}
	res := call(http.MethodPost, "configurator/reload", "", http.StatusOK)
	if got := items(); got != "band" || !strings.Contains(fmt.Sprint(res["note"]), "avval band yozuvni") {
		t.Errorf("işlovçining xatosi: %q (%v)", got, res)
	}
	call(http.MethodPut, "catalogs/Items/"+busy, `{"title":"böş","version":1}`, http.StatusNoContent)
	res = call(http.MethodPost, "configurator/reload", "", http.StatusOK)
	if got := items(); !strings.HasSuffix(got, "belgili 5010") {
		t.Errorf("qayta bajarilmadi: %q (%v)", got, res)
	}
	if res = call(http.MethodPost, "configurator/reload", "", http.StatusOK); res["changed"] != false {
		t.Errorf("uçinçi ▶: %v", res)
	}
}

// Qatlam buzuq: yangi asos reliz hisobdan belgini olib taşlagan, baza esa belgilar bilan qolgan. Yangilaş işlovçisi qatlam
// tuzatilguniça kutadi - avval u eski belgini körib xato berardi va dastur oçilmasdi.
func TestRun_BadLayerHoldsUpdateHandlers(t *testing.T) {
	for _, remove := range []bool{false, true} { // administrator faylni tuzatadi yoki qatlamdan olib taşlaydi (sxema özgarmaydi)
		t.Run(fmt.Sprintf("fayl öçirildi=%v", remove), func(t *testing.T) { badLayerHoldsUpdateHandlers(t, remove) })
	}
}

// Qatlam buzuq: yangi asos reliz registrga ölçov qöşgan, eski harakatlarni esa `migrations:` skripti töldiradi. Qatlam "▶" bilan
// tuzatilsa ham skript keyingi oçilişda bajariladi - versiya "qöllandi" deb yozilib, u ötkazib yuborilmasin.
func TestRun_BadLayerKeepsDataMigration(t *testing.T) {
	const good = "kind: report\nname: List\nquery: |\n  SELECT i.title AS title FROM Catalog.Items AS i\n"
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	schema := func(version, migrations, dims, lock string) fstest.MapFS {
		return fstest.MapFS{
			"app.yaml":             f("kind: app\nsynonyms: {en: Shop}\nversion: \"" + version + "\"\n" + migrations),
			"catalogs/items.yaml":  f("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 40}\n"),
			"catalogs/places.yaml": f("kind: catalog\nname: Places\nattributes:\n  - {name: title, type: string, length: 40}\n"),
			"registers/stock.yaml": f("kind: register\nname: Stock\ntype: balance\ntotals: {enabled: true}\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n" + dims +
				"lock_order: [" + lock + "]\nresources:\n  - {name: qty, type: decimal, precision: 18, scale: 3}\n"),
			"documents/receipt.yaml": f("kind: document\nname: Receipt\nheader:\n  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: place, type: ref, ref: Catalog.Places, optional: true}\n" +
				"post_registers: [Stock]\nscript_inline: |\n  r := {item: header.item, movement_kind: \"receipt\", qty: decimal(\"5.000\")}\n" +
				map[bool]string{true: "  r.place = header.place\n"}[dims != ""] + "  movements.Stock.add(r)\n"),
			"updates/check.yaml": f("kind: update_handler\nname: Check\nversion: \"1.1.0\"\nprocessor: Check\n"),
			"processors/check.yaml": f("kind: processor\nname: Check\nscript_inline: |\n  for p in query.run(\"SELECT p.title AS title FROM Catalog.Places AS p\", {}) {\n" +
				"    catalogs.Items.add({title: \"işlovçi \" + p.title})\n  }\n"),
		}
	}
	oldSchema := schema("1.0.0", "", "", "item")
	delete(oldSchema, "updates/check.yaml")
	newSchema := schema("1.1.0", "migrations:\n  - {version: \"1.1.0\", script: migrations/1_1_0.tengo}\n", "  - {name: place, type: ref, ref: Catalog.Places}\n", "item, place")
	newSchema["migrations/1_1_0.tengo"] = f("w := migrate.ensure_catalog(\"Places\", \"title\", \"W1\")\nmigrate.fill_null(\"Register.Stock\", \"place\", w)\n")
	dbPath := filepath.Join(testutil.TempDir(t), "app.db")
	var base string
	var stop func() error
	call := func(method, path, body string) map[string]any {
		t.Helper()
		code, m := doReq(t, method, base+"/api/v1/"+path, body)
		if code >= 300 {
			t.Fatalf("%s %s: %d %v", method, path, code, m)
		}
		return m
	}
	put := func(text string) {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"content": text})
		call(http.MethodPut, "configurator/file?path=reports/list.yaml", string(b))
	}
	items := func() (out []string) {
		t.Helper()
		resp, err := http.Get(base + "/api/v1/catalogs/Items")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var list []map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
			t.Fatal(err)
		}
		for _, it := range list {
			out = append(out, fmt.Sprint(it["title"]))
		}
		slices.Sort(out)
		return out
	}
	base, stop = startApp(t, oldSchema, dbPath)
	item, _ := call(http.MethodPost, "catalogs/Items", `{"title":"Un"}`)["id"].(string)
	doc, _ := call(http.MethodPost, "documents/Receipt", `{"header":{"item":"`+item+`"}}`)["id"].(string)
	call(http.MethodPost, "documents/Receipt/"+doc+"/post", `{"period":"2026-07-05T09:00:00Z"}`)
	put(good)
	call(http.MethodPost, "configurator/reload", "")
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := eng.PutConfigLayerFile(t.Context(), storage.ConfigLayerFile{Path: "reports/list.yaml", Content: []byte("kind: report\nname: List\nquery: buzuq\n")}); err != nil {
		t.Fatal(err)
	}
	_ = eng.Close()

	base, stop = startApp(t, newSchema, dbPath)
	put(good)
	for range 2 {
		if note := fmt.Sprint(call(http.MethodPost, "configurator/reload", "")["note"]); !strings.Contains(note, "qayta işga tuşiring") {
			t.Errorf("▶ kutayotgan migratsiyani aytmadi: %s", note)
		}
	}
	if got := items(); !slices.Equal(got, []string{"Un"}) {
		t.Errorf("yangilaş işlovçisi migratsiyani kutmadi: %v", got)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}

	base, stop = startApp(t, newSchema, dbPath)
	defer func() { _ = stop() }()
	if got := items(); !slices.Equal(got, []string{"Un", "işlovçi W1"}) {
		t.Errorf("oçilişda migratsiya va işlovçi bajarilmadi: %v", got)
	}
	bal := call(http.MethodPost, "query", `{"query":"SELECT s.place.title AS p, s.qty_balance AS q FROM Register.Stock.Balance(NULL) AS s"}`)
	if s := fmt.Sprint(bal["rows"]); !strings.Contains(s, "W1") || !strings.Contains(s, "5.000") {
		t.Errorf("qoldiq: %v", bal)
	}
	if note := fmt.Sprint(call(http.MethodPost, "configurator/reload", "")["note"]); !strings.Contains(note, "o'zgarmagan") {
		t.Errorf("migratsiyadan keyingi ▶: %s", note)
	}
}

func badLayerHoldsUpdateHandlers(t *testing.T, remove bool) {
	const good = "kind: report\nname: List\nquery: |\n  SELECT i.title AS title FROM Catalog.Items AS i\n"
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	schema := func(version, markA string) fstest.MapFS {
		out := fstest.MapFS{
			"app.yaml": f("kind: app\nsynonyms: {en: Shop}\nversion: \"" + version + "\"\n"),
			"charts/main.yaml": f("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: a, code: \"5010\", title: A" + markA +
				"}\n  - {name: b, code: \"8500\", title: B, off_balance: true}\n"),
			"accounting_registers/main.yaml": f("kind: accounting_register\nname: Journal\nchart: Main\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n"),
			"catalogs/items.yaml":            f("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 40}\n"),
			"processors/check.yaml": f("kind: processor\nname: Check\nscript_inline: |\n  for a in query.run(\"SELECT a.code AS code FROM Chart.Main AS a WHERE a.off_balance = true\", {}) {\n" +
				"    if a.code == \"5010\" { reject(\"belgi hali turibdi\") }\n  }\n  catalogs.Items.add({title: \"bajarildi\"})\n"),
		}
		if markA == "" {
			out["updates/check.yaml"] = f("kind: update_handler\nname: Check\nversion: \"1.1.0\"\nprocessor: Check\n")
		}
		return out
	}
	dbPath := filepath.Join(testutil.TempDir(t), "app.db")
	base, stop := startApp(t, schema("1.0.0", ", off_balance: true"), dbPath)
	call := func(method, path, body string) map[string]any {
		t.Helper()
		code, m := doReq(t, method, base+"/api/v1/"+path, body)
		if code != http.StatusOK {
			t.Fatalf("%s %s: %d %v", method, path, code, m)
		}
		return m
	}
	put := func(text string) {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"content": text})
		call(http.MethodPut, "configurator/file?path=reports/list.yaml", string(b))
	}
	put(good)
	call(http.MethodPost, "configurator/reload", "")
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := eng.PutConfigLayerFile(t.Context(), storage.ConfigLayerFile{Path: "reports/list.yaml", Content: []byte("kind: report\nname: List\nquery: buzuq\n")}); err != nil {
		t.Fatal(err)
	}
	_ = eng.Close()

	base, stop = startApp(t, schema("1.1.0", ""), dbPath)
	defer func() { _ = stop() }()
	done := func() int {
		t.Helper()
		resp, err := http.Get(base + "/api/v1/catalogs/Items")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var list []map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	if n := done(); n != 0 {
		t.Errorf("işlovçi qatlam tuzatilişini kutmadi: %d", n)
	}
	if remove {
		call(http.MethodPost, "configurator/layer/resolve", `{"path":"reports/list.yaml","keep":"vendor"}`)
	} else {
		put(good)
	}
	res := call(http.MethodPost, "configurator/reload", "")
	if n := done(); n != 1 {
		t.Errorf("qatlam tuzatilgaç işlovçi bajarilmadi: %d (%v)", n, res)
	}
}
