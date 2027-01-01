package api

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

func (e *repostEnv) exec(stmts ...string) {
	e.t.Helper()
	for _, q := range stmts {
		if _, err := e.srv.Store.(interface{ DB() *sql.DB }).DB().ExecContext(e.t.Context(), q); err != nil {
			e.t.Fatalf("%s: %v", q, err)
		}
	}
}

// fault - jadvalga yozişni baza rad etadi (disk töldi, aloqa uzildi); qaytargani nosozlikni tuzatadi.
func (e *repostEnv) fault(table, cond string) func() {
	e.t.Helper()
	if _, ok := e.srv.Store.(*sqlite.Engine); ok {
		e.exec(fmt.Sprintf("CREATE TRIGGER broken BEFORE INSERT ON %s WHEN %s BEGIN SELECT RAISE(ABORT, 'disk tölgan'); END", table, cond))
		return func() { e.exec("DROP TRIGGER broken") }
	}
	e.exec("CREATE FUNCTION broken() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'disk tölgan'; END $$",
		fmt.Sprintf("CREATE TRIGGER broken BEFORE INSERT ON %s FOR EACH ROW WHEN (%s) EXECUTE FUNCTION broken()", table, cond))
	return func() { e.exec("DROP TRIGGER broken ON "+table, "DROP FUNCTION broken()") }
}

func openingHandler(script string) func(fstest.MapFS) {
	return func(m fstest.MapFS) {
		m["app.yaml"] = &fstest.MapFile{Data: []byte("kind: app\nversion: \"1.1.0\"\n")}
		m["opening.yaml"] = &fstest.MapFile{Data: []byte("kind: processor\nname: Opening\nscript_inline: |\n  " + script + "\n")}
		m["opening_update.yaml"] = &fstest.MapFile{Data: []byte("kind: update_handler\nname: Opening\nversion: \"1.1.0\"\nprocessor: Opening\n")}
	}
}

// Yangilaş işlovçisining rad etilgan hujjati qoralama qoladi va jurnalda aytiladi; heç narsa yozmagan işlovçi ham belgilanadi.
func TestAppUpdate_HandlerWithoutPosting(t *testing.T) {
	for script, wantLog := range map[string]string{
		`documents.CashOut.add({header: {date: "2026-03-01T09:00:00Z", amount: "5"}, post: true})`: "1 ta hujjat ötmadi",
		`log("bajarildi")`: "0 yaratildi",
	} {
		onRepostBasesWith(t, openingHandler(script), func(t *testing.T, e *repostEnv) {
			ss, err := e.srv.settings()
			if err != nil {
				t.Fatal(err)
			}
			if err := ss.SetSetting(t.Context(), settingAppVersion, "1.0.0"); err != nil {
				t.Fatal(err)
			}
			var log strings.Builder
			if err := e.srv.ApplyAppUpdate(t.Context(), func(f string, a ...any) { fmt.Fprintf(&log, f+"\n", a...) }); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(log.String(), wantLog) {
				t.Errorf("jurnalda %q yöq: %s", wantLog, log.String())
			}
			if v, _, err := ss.Setting(t.Context(), "update_done:1.1.0:Opening"); err != nil || v == "" {
				t.Errorf("işlovçi belgilanmadi: %q %v", v, err)
			}
			if left := e.leftovers(); len(left) > 0 {
				t.Errorf("tiklaş yozuvlari qoldi: %s", strings.Join(left, "; "))
			}
		})
	}
}

// Işlov hujjati yozilib, hali ötkazilmay dastur öçsa, keyingi işga tuşişda u BIRINÇI marta ötkaziladi: kelişuv talab qilinadigan
// hujjat kelişuvsiz ötmaydi va qayta ötkaziş navbatiga ham tuşmaydi - qoralama qoladi.
func TestAppUpdate_RestoredPostNeedsApproval(t *testing.T) {
	for _, approval := range []string{"", "approval:\n  require_for_post: true\n  steps:\n    - {name: head, role: Manager}\n"} {
		schema := openingHandler(`documents.CashIn.add({header: {date: "2026-03-01T09:00:00Z", amount: "100"}, post: true})`)
		edit := func(m fstest.MapFS) {
			schema(m)
			m["roles/Manager.yaml"] = &fstest.MapFile{Data: []byte("kind: role\nname: Manager\npermissions:\n  documents:\n    CashIn: [read, post]\n")}
			for p, f := range m {
				if strings.Contains(string(f.Data), "name: CashIn\n") {
					m[p] = &fstest.MapFile{Data: append([]byte(strings.TrimRight(string(f.Data), "\n")+"\n"), approval...)}
				}
			}
		}
		onRepostBasesWith(t, edit, func(t *testing.T, e *repostEnv) {
			ctx := t.Context()
			pending := map[string]string{}
			once := withOneTimeRun(ctx, func(ctx context.Context, tx storage.Tx) error {
				rd, err := storage.ReaderOf(tx)
				if err != nil {
					return err
				}
				recs, err := rd.Find(ctx, storage.Query{Table: storage.SettingsTable})
				for _, r := range recs {
					if k := fmt.Sprint(r.Fields["key"]); strings.HasPrefix(k, unpostedPrefix) {
						pending[k] = fmt.Sprint(r.Fields["value"])
					}
				}
				return err
			})
			if _, err := e.srv.execProcessor(once, e.srv.reg().Processors["Opening"], nil); err != nil {
				t.Fatal(err)
			}
			if len(pending) != 1 {
				t.Fatalf("ötkaziladigan hujjat yozuvi: %v", pending)
			}
			want := "100.00"
			if approval != "" {
				want = "0"
			}
			if got := e.cash(); got != want {
				t.Fatalf("işlovdan keyin qoldiq %s, kutilgan %s", got, want)
			}
			if approval == "" {
				return
			}
			ss, err := e.srv.settings() // dastur hujjat yozilgaç, ötkazişdan oldin öçgandagi holat
			if err != nil {
				t.Fatal(err)
			}
			for k, v := range pending {
				if err := ss.SetSetting(ctx, k, v); err != nil {
					t.Fatal(err)
				}
			}
			e.restart()
			if got := e.cash(); got != "0" {
				t.Errorf("kelişilmagan hujjat tiklaşda ötib ketdi: qoldiq %s", got)
			}
			if left := e.leftovers(); len(left) > 0 {
				t.Errorf("tiklaş yozuvlari qoldi: %s", strings.Join(left, "; "))
			}
			if n, failed := e.status(); n != 0 {
				t.Errorf("heç qaçon ötmagan hujjat qayta ötkaziş navbatida: %v", failed)
			}
		})
	}
}

// dataset.put natijasi işlovçi yozgan elementlar va "bajarildi" belgisi bilan bitta tranzaksiyada: taşqi kalit böyiça havola yangi
// elementni topadi, belgi yozilmasa nusxa ham özgarmaydi, qayta urinişda esa bir marta tuşadi.
func TestAppUpdate_DatasetWithMark(t *testing.T) {
	edit := func(m fstest.MapFS) {
		openingHandler(`catalogs.Goods.add({title: "Olma", ext_id: "7c1f2a0e-4b7d-4c57-9a52-1d3a5b6c7d8e"})
  dataset.put("Plan", [{k: "a", good: "7c1f2a0e-4b7d-4c57-9a52-1d3a5b6c7d8e", v: "10"}])`)(m)
		m["app.yaml"] = &fstest.MapFile{Data: []byte("kind: app\nversion: \"1.1.0\"\nonec_sources:\n  - {name: buh}\n")}
		m["catalogs/goods.yaml"] = &fstest.MapFile{Data: []byte("kind: catalog\nname: Goods\nonec: {source: buh, object: Catalog_A, key: ext_id, fields: {title: Description}}\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: ext_id, type: string, length: 36, optional: true}\nindexes:\n  - {fields: [ext_id], unique: true}\n")}
		m["datasets/plan.yaml"] = &fstest.MapFile{Data: []byte("kind: dataset\nname: Plan\nsource: script\nfields:\n  - {name: k, type: string, length: 10}\n  - {name: good, type: ref, ref: Catalog.Goods, lookup: onec}\n  - {name: v, type: decimal, precision: 18, scale: 2}\nmeasures:\n  s: SUM(v)\n")}
	}
	onRepostBasesWith(t, edit, func(t *testing.T, e *repostEnv) {
		ctx := t.Context()
		ss, err := e.srv.settings()
		if err != nil {
			t.Fatal(err)
		}
		if err := ss.SetSetting(ctx, settingAppVersion, "1.0.0"); err != nil {
			t.Fatal(err)
		}
		ds := e.srv.reg().Datasets["Plan"]
		state := func() string {
			t.Helper()
			goods, err := e.srv.Store.Find(ctx, storage.Query{Table: postgres.CatalogTable("Goods")})
			if err != nil {
				t.Fatal(err)
			}
			m, err := e.srv.biMeta(ctx, ds)
			if err != nil {
				t.Fatal(err)
			}
			if m != nil && m.Error != "" {
				return m.Error
			}
			if m == nil || m.LoadedAt.IsZero() {
				return fmt.Sprintf("elementlar %d, nusxa yöq", len(goods))
			}
			rows, err := e.srv.Store.Find(ctx, storage.Query{Table: postgres.DatasetTable("Plan")})
			if err != nil {
				t.Fatal(err)
			}
			linked := 0
			for _, r := range rows {
				if len(goods) > 0 && fmt.Sprint(r.Fields["good"]) == goods[0].ID {
					linked++
				}
			}
			return fmt.Sprintf("elementlar %d, qatorlar %d, bog'langani %d", len(goods), len(rows), linked)
		}
		for _, key := range []string{"update_done:", settingBISnapshot} {
			fixed := e.fault("irmoq_settings", "NEW.key LIKE '"+key+"%'")
			if err := e.srv.ApplyAppUpdate(ctx, t.Logf); err == nil {
				t.Fatalf("%s yozilmadi, lekin yangilaş ötdi", key)
			}
			fixed()
			if got := state(); got != "elementlar 0, nusxa yöq" {
				t.Errorf("%s yozilmagandan keyin: %s", key, got)
			}
		}
		if err := e.srv.ApplyAppUpdate(ctx, t.Logf); err != nil {
			t.Fatal(err)
		}
		if got := state(); got != "elementlar 1, qatorlar 1, bog'langani 1" {
			t.Errorf("qayta urinişdan keyin: %s", got)
		}
	})
}

// Yangilaş işlovçisi bir marta bajariladi: natijasi va "bajarildi" belgisi bitta tranzaksiyada (0.67).
func TestAppUpdate_HandlerEffectsOnce(t *testing.T) {
	schema := openingHandler(`documents.CashIn.add({header: {date: "2026-03-01T09:00:00Z", amount: "100"}, post: true})`)
	onRepostBasesWith(t, schema, func(t *testing.T, e *repostEnv) {
		ctx := t.Context()
		ss, err := e.srv.settings()
		if err != nil {
			t.Fatal(err)
		}
		reset := func() {
			t.Helper()
			if err := ss.SetSetting(ctx, settingAppVersion, "1.0.0"); err != nil {
				t.Fatal(err)
			}
			e.exec("DELETE FROM irmoq_settings WHERE key LIKE 'update_done:%'")
		}
		reset()

		fixed := e.fault("irmoq_settings", "NEW.key LIKE 'update_done:%'")
		if err := e.srv.ApplyAppUpdate(ctx, t.Logf); err == nil {
			t.Fatal("belgi yozilmadi, lekin yangilaş ötdi")
		}
		fixed()
		if got := e.cash(); got != "0" {
			t.Errorf("belgi yozilmagan işlovçining natijasi bazada qoldi: qoldiq %s", got)
		}
		for range 2 {
			if err := e.srv.ApplyAppUpdate(ctx, t.Logf); err != nil {
				t.Fatal(err)
			}
		}
		if got := e.cash(); got != "100.00" {
			t.Errorf("qayta urinişdan keyin qoldiq %s, kutilgan 100 (bitta tuzatiş)", got)
		}

		// Belgi bazada, hujjatni ötkazişda baza javob bermadi: işlovçi takrorlanmaydi, hujjat esa keyingi işga tuşişda ötadi.
		reset()
		fixed = e.fault("register_cash", "TRUE")
		if err := e.srv.ApplyAppUpdate(ctx, t.Logf); err != nil {
			t.Fatal(err)
		}
		fixed()
		e.restart()
		if err := e.srv.ApplyAppUpdate(ctx, t.Logf); err != nil {
			t.Fatal(err)
		}
		if got := e.cash(); got != "200.00" {
			t.Errorf("ötkaziş uzilgandan keyin qoldiq %s, kutilgan 200", got)
		}
		if left := e.leftovers(); len(left) > 0 {
			t.Errorf("tiklaş yozuvlari qoldi: %s", strings.Join(left, "; "))
		}
	})
}
