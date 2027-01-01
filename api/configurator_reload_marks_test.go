package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// marksServer - balansdan taşqari hisobli kiçik sxema papkada va uning serveri; ikkala saqlaş turida.
type marksServer struct {
	t   *testing.T
	dir string
	srv *Server
	db  *sql.DB
	url string
}

func eachMarksServer(t *testing.T, fn func(t *testing.T, m *marksServer)) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			m := &marksServer{t: t, dir: testutil.TempDir(t)}
			for _, d := range []string{"charts", "accounting_registers", "documents", "datasets"} {
				if err := os.MkdirAll(filepath.Join(m.dir, d), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			m.write("charts/main.yaml", marksChart("", "", ", off_balance: true"))
			m.write("accounting_registers/journal.yaml", "kind: accounting_register\nname: Journal\nchart: Main\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n")
			m.write("documents/entry.yaml", marksDoc("note"))
			reg, err := metadata.LoadDir(m.dir)
			if err != nil {
				t.Fatal(err)
			}
			var store storage.Engine
			if backend == "sqlite" {
				eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "marks.db"))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = eng.Close() })
				ddl, err := sqlite.GenerateDDL(reg)
				if err != nil {
					t.Fatal(err)
				}
				if err := sqlite.ApplyDDL(context.Background(), eng.DB(), ddl.Statements()); err != nil {
					t.Fatal(err)
				}
				if err := sqlite.SeedAllChartsOfAccounts(context.Background(), eng.DB(), reg); err != nil {
					t.Fatal(err)
				}
				store, m.db = eng, eng.DB()
			} else {
				m.db = testDB(t)
				freshSchema(t, m.db, reg)
				store = postgres.NewEngine(m.db)
			}
			m.srv = NewServer(reg, store)
			m.srv.SchemaDir = m.dir
			ts := httptest.NewServer(m.srv.Routes())
			t.Cleanup(ts.Close)
			m.url = ts.URL + "/api/v1/"
			fn(t, m)
		})
	}
}

func marksChart(cash, capital, off string) string {
	return "kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: cash, code: \"5010\", title: Kassa" + cash + "}\n  - {name: capital, code: \"8500\", title: Kapital" + capital +
		"}\n  - {name: rent, code: \"001\", title: Ijara" + off + "}\n"
}

func marksDoc(note string) string {
	return "kind: document\nname: Entry\nheader:\n  - {name: debit, type: string, length: 20, optional: true}\n  - {name: credit, type: string, length: 20, optional: true}\n" +
		"  - {name: " + note + ", id: note-id, type: string, length: 20, optional: true}\npost_ledgers: [Journal]\nscript_inline: |\n" +
		"  entries.Journal.add({debit: header.debit, credit: header.credit, amount: decimal(\"5.00\")})\n"
}

func (m *marksServer) write(name, text string) {
	m.t.Helper()
	if err := os.WriteFile(filepath.Join(m.dir, name), []byte(text), 0o644); err != nil {
		m.t.Fatal(err)
	}
}

func (m *marksServer) entry(debit, credit string, want int) string {
	m.t.Helper()
	hdr := map[string]any{"note": "x"}
	for k, v := range map[string]string{"debit": debit, "credit": credit} {
		if v != "" {
			hdr[k] = v
		}
	}
	resp, d := doJSON(m.t, http.MethodPost, m.url+"documents/Entry", map[string]any{"header": hdr})
	if resp.StatusCode != http.StatusCreated {
		m.t.Fatalf("hujjat: %d %v", resp.StatusCode, d)
	}
	id := d["id"].(string)
	if resp, d := doJSON(m.t, http.MethodPost, m.url+"documents/Entry/"+id+"/post", map[string]any{"period": "2026-07-05T09:00:00Z"}); resp.StatusCode != want {
		m.t.Fatalf("ötkaziş Dt %q Kt %q: %d %v", debit, credit, resp.StatusCode, d)
	}
	return id
}

func (m *marksServer) reload(destructive bool, want int) string {
	m.t.Helper()
	resp, b := doJSON(m.t, http.MethodPost, m.url+"configurator/reload", map[string]any{"allow_destructive": destructive})
	if resp.StatusCode != want {
		m.t.Fatalf("▶: %d %v", resp.StatusCode, b)
	}
	return fmt.Sprint(b["error"], b["note"])
}

func (m *marksServer) marks() string {
	m.t.Helper()
	_, list := doJSONArray(m.t, http.MethodGet, m.url+"charts/Main", nil)
	var s []string
	for _, a := range list {
		if a["off_balance"] == true {
			s = append(s, a["code"].(string))
		}
	}
	return strings.Join(s, " ")
}

// Rad etilgan "▶" bazani ham özgartirmaydi: maydonning yangi nomi va hisob belgisi bitta tranzaksiyada. Avval ustun
// nomi saqlanib, dastur eski sxemada qolardi va har yoziş "nomaʼlum ustun" bilan yiqilardi.
func TestConfiguratorReload_RejectedMarkKeepsStructure(t *testing.T) {
	eachMarksServer(t, func(t *testing.T, m *marksServer) {
		m.entry("cash", "capital", http.StatusOK)
		m.write("documents/entry.yaml", marksDoc("remark"))
		m.write("charts/main.yaml", marksChart(", off_balance: true", "", ", off_balance: true"))
		if msg := m.reload(false, http.StatusConflict); !strings.Contains(msg, "Dt 5010 Kt 8500") {
			t.Errorf("sabab: %s", msg)
		}
		// Buzuvçi rejim ham yordam bermaydi: kodi boşqa, Konfigurator uni taklif qilmaydi.
		if _, b := doJSON(t, http.MethodPost, m.url+"configurator/reload", nil); b["code"] != "chart_marks" {
			t.Errorf("xato kodi: %v", b["code"])
		}
		m.entry("cash", "capital", http.StatusOK)
		if got := m.marks(); got != "001" {
			t.Errorf("belgilar: %q", got)
		}
		// Ikkala tomon birga belgilansa eski provodka balansni buzmaydi.
		m.write("charts/main.yaml", marksChart(", off_balance: true", ", off_balance: true", ", off_balance: true"))
		if msg := m.reload(false, http.StatusOK); !strings.Contains(msg, "5010 endi balansdan") || !strings.Contains(msg, "remark") {
			t.Errorf("hisobot: %s", msg)
		}
		if got := m.marks(); got != "001 5010 8500" {
			t.Errorf("belgilar: %q", got)
		}
	})
}

// Buzuvçi rejim off_balance ustunini belgilar soliştirilmasdan öçirib yubormaydi.
func TestConfiguratorReload_DestructiveChecksMarks(t *testing.T) {
	eachMarksServer(t, func(t *testing.T, m *marksServer) {
		m.entry("rent", "", http.StatusOK)
		m.write("charts/main.yaml", marksChart("", "", ""))
		for _, destructive := range []bool{true, false} {
			if msg := m.reload(destructive, http.StatusConflict); !strings.Contains(msg, "Dt 001 Kt -") {
				t.Errorf("destructive=%v, sabab: %s", destructive, msg)
			}
			if got := m.marks(); got != "001" {
				t.Errorf("destructive=%v, belgilar: %q", destructive, got)
			}
		}
		m.entry("rent", "", http.StatusOK)
		if _, err := m.db.Exec("DELETE FROM ledger_journal"); err != nil {
			t.Fatal(err)
		}
		// Oxirgi belgi olinadi va birinçisi yana qöyiladi: ikkala yönaliş oddiy "▶" bilan ham ötadi.
		for _, destructive := range []bool{false, true} {
			m.write("charts/main.yaml", marksChart("", "", ""))
			m.reload(destructive, http.StatusOK)
			if got := m.marks(); got != "" {
				t.Errorf("destructive=%v, provodkasiz: %q", destructive, got)
			}
			m.entry("cash", "capital", http.StatusOK)
			m.entry("rent", "", http.StatusBadRequest)
			m.write("charts/main.yaml", marksChart("", "", ", off_balance: true"))
			m.reload(false, http.StatusOK)
			m.entry("rent", "", http.StatusOK)
			if _, err := m.db.Exec("DELETE FROM ledger_journal"); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// Server sxemadagi belgilar bazaga yozilmagan holda oçilgan (SetChartProblems): sxema özgarmagan bölsa ham "▶" ularni
// yozadi va ogohlantiriş yöqoladi.
func TestConfiguratorReload_AppliesPendingMarks(t *testing.T) {
	eachMarksServer(t, func(t *testing.T, m *marksServer) {
		problems := func() string {
			_, b := doJSON(t, http.MethodGet, m.url+"metadata", nil)
			return fmt.Sprint(b["chart_problems"])
		}
		m.write("charts/main.yaml", marksChart(", off_balance: true", ", off_balance: true", ""))
		reg, err := metadata.LoadDir(m.dir)
		if err != nil {
			t.Fatal(err)
		}
		list, err := m.srv.Store.(interface {
			KeepChartMarks(context.Context, *metadata.SchemaRegistry) ([]string, error)
		}).KeepChartMarks(context.Background(), reg)
		if err != nil || fmt.Sprint(list) != "[Main: 001, 5010, 8500]" {
			t.Fatalf("farq: %v %v", list, err)
		}
		m.srv.regv.Store(reg)
		m.srv.SetChartProblems(list)
		if got := problems(); !strings.Contains(got, "5010") {
			t.Errorf("ogohlantiriş: %s", got)
		}
		id := m.entry("rent", "", http.StatusOK) // qoida bazadagi belgiga tayanadi
		if msg := m.reload(false, http.StatusConflict); !strings.Contains(msg, "Dt 001 Kt -") {
			t.Errorf("sabab: %s", msg)
		}
		if resp, b := doJSON(t, http.MethodPost, m.url+"documents/Entry/"+id+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("bekor qiliş: %d %v", resp.StatusCode, b)
		}
		m.reload(false, http.StatusOK)
		if got := m.marks(); got != "5010 8500" || problems() != "<nil>" {
			t.Errorf("belgilar %q, ogohlantiriş %s", got, problems())
		}
	})
}

// COMMIT javobi yöqoldi: baza yangi tuzilmada, server esa eskisida. Administrator eski faylni qaytarib "▶" bossa, sxema
// "özgarmagan" deyilmasin - baza ham eski tuzilmaga qaytadi.
func TestConfiguratorReload_UnknownCommitThenOldSchema(t *testing.T) {
	eachMarksServer(t, func(t *testing.T, m *marksServer) {
		eng, ok := m.srv.Store.(*sqlite.Engine)
		if !ok {
			t.Skip("nomaʼlum COMMIT faqat SQLite ilgagi bilan taqlid qilinadi")
		}
		if err := eng.SyncFieldIDs(context.Background(), m.srv.reg()); err != nil {
			t.Fatal(err)
		}
		m.entry("5010", "8500", http.StatusOK)
		m.write("documents/entry.yaml", marksDoc("remark"))
		m.srv.OnSchemaMigrated = func(context.Context, *sql.Tx, *metadata.SchemaRegistry) error { return storage.ErrCommitUnknown }
		if msg := m.reload(false, http.StatusInternalServerError); !strings.Contains(msg, "nomaʼlum") {
			t.Fatalf("test şarti: %s", msg)
		}
		m.srv.OnSchemaMigrated = nil
		reg, err := metadata.LoadDir(m.dir)
		if err != nil {
			t.Fatal(err)
		}
		if cs, err := sqlite.MigrateSchema(context.Background(), eng, reg, false); err != nil || len(cs) != 1 || cs[0].Kind != sqlite.MigrateRenameColumn { // aslida saqlangan edi
			t.Fatalf("test şarti: %v %v", cs, err)
		}
		m.write("documents/entry.yaml", marksDoc("note"))
		m.reload(false, http.StatusOK)
		m.entry("5010", "8500", http.StatusOK)
		if msg := m.reload(false, http.StatusOK); !strings.Contains(msg, "o'zgarmagan") {
			t.Errorf("ikkinçi ▶: %s", msg)
		}
	})
}

// Tasdiqlangan buzuvçi "▶" ning COMMIT javobi yöqoldi (jurnal aniqligi 3 xonadan 2 ga tuşdi), keyin eski fayl qaytarildi. Oddiy
// "▶" jurnal turini özgartirmaydi: u "tiklandi" deyilsa, provodka 1.24, jamlanma esa 1.235 bölib yozilardi.
func TestConfiguratorReload_UnknownCommitLedgerScale(t *testing.T) {
	eachMarksServer(t, func(t *testing.T, m *marksServer) {
		ctx := context.Background()
		journal := func(scale int) {
			m.write("accounting_registers/journal.yaml", fmt.Sprintf("kind: accounting_register\nname: Journal\nchart: Main\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: %d}\n", scale))
		}
		load := func() *metadata.SchemaRegistry {
			reg, err := metadata.LoadDir(m.dir)
			if err != nil {
				t.Fatal(err)
			}
			return reg
		}
		amountType := func() (typ string) {
			q := "SELECT type FROM pragma_table_info('ledger_journal') WHERE name = 'amount'"
			if _, ok := m.srv.Store.(*postgres.Engine); ok {
				q = "SELECT format_type(atttypid, atttypmod) FROM pg_attribute WHERE attrelid = 'ledger_journal'::regclass AND attname = 'amount'"
			}
			if err := m.db.QueryRow(q).Scan(&typ); err != nil {
				t.Fatal(err)
			}
			return strings.ReplaceAll(typ, " ", "")
		}
		journal(3)
		m.reload(true, http.StatusOK)
		three := amountType()
		old := m.srv.reg()

		journal(2)
		if _, ok := m.srv.Store.(*sqlite.Engine); ok {
			m.srv.OnSchemaMigrated = func(context.Context, *sql.Tx, *metadata.SchemaRegistry) error { return storage.ErrCommitUnknown }
			m.reload(true, http.StatusInternalServerError)
			m.srv.OnSchemaMigrated = nil
		} else { // PostgreSQL Commit'ini uzadigan ilgak yöq: "▶" qoldiradigan holat qölda qöyiladi
			m.srv.reloadFrom.Store(old)
			m.srv.reloadUnknown.Store(true)
		}
		if _, err := m.srv.migrateCatalogsAndDocuments(ctx, load(), false, true); err != nil { // aslida saqlangan edi
			t.Fatal(err)
		}
		if got := amountType(); got == three {
			t.Fatalf("test şarti: %s", got)
		}

		journal(3)
		for range 2 { // tasdiqsiz har safar rad etiladi
			if msg := m.reload(false, http.StatusConflict); !strings.Contains(msg, "ledger_journal.amount") {
				t.Errorf("sabab: %s", msg)
			}
		}
		m.reload(true, http.StatusOK)
		if got := amountType(); got != three {
			t.Errorf("jurnal turi %s, kutilgani %s", got, three)
		}
		if msg := m.reload(false, http.StatusOK); !strings.Contains(msg, "o'zgarmagan") {
			t.Errorf("tiklangandan keyingi ▶: %s", msg)
		}

		// Baza aslida özgarmagan yoki farqni oddiy rejimning özi tuzatadigan (matn ustunini kengaytiriş) bölsa, tasdiq söralmaydi.
		if _, ok := m.srv.Store.(*postgres.Engine); ok {
			if _, err := m.db.Exec("ALTER TABLE ledger_journal ALTER COLUMN recorder_type TYPE VARCHAR(7)"); err != nil {
				t.Fatal(err)
			}
		}
		m.srv.reloadFrom.Store(m.srv.reg())
		m.srv.reloadUnknown.Store(true)
		m.reload(false, http.StatusOK)
		if m.srv.reloadUnknown.Load() {
			t.Error("nomaʼlum holat belgisi olinmadi")
		}
	})
}

// Taşqi fayl va bazadagi diagramma naşri ham sxemani qayta yuklaydi. Yangi sxema qabul qilinib, oxirgi qadam yiqilsa, fayllar
// ortga qaytarilmaydi: xotirada yangi sxema, diskda eskisi qolib, keyingi "▶" uni jimgina olib taşlardi.
func TestConfiguratorReload_UnfinishedKeepsFiles(t *testing.T) {
	eachMarksServer(t, func(t *testing.T, m *marksServer) {
		fail := false
		m.srv.OnSchemaReloaded = func(context.Context, *metadata.SchemaRegistry) error {
			if fail {
				fail = false
				return errors.New("disk tölgan")
			}
			return nil
		}
		unfinished := func(path string, body map[string]any) {
			t.Helper()
			fail = true
			if resp, b := doJSON(t, http.MethodPost, m.url+path, body); resp.StatusCode != http.StatusInternalServerError || b["code"] != "reload_unfinished" {
				t.Errorf("%s: %d %v", path, resp.StatusCode, b)
			}
		}
		has := func(file, group, name string) {
			t.Helper()
			if _, err := os.Stat(filepath.Join(m.dir, filepath.FromSlash(file))); err != nil {
				t.Errorf("fayl qaytarilgan: %v", err)
			}
			for range 2 { // darhol va qolgan qadamlarni tugatgan "▶" dan keyin
				_, meta := doJSON(t, http.MethodGet, m.url+"metadata", nil)
				if !strings.Contains(fmt.Sprint(meta[group]), "name:"+name+" ") {
					t.Errorf("%s sxemada yöq: %v", name, meta[group])
				}
				m.reload(false, http.StatusOK)
			}
		}
		unfinished("ext-files", map[string]any{"content": "kind: report\nname: Extra\nquery: |\n  SELECT e.id AS id FROM Document.Entry AS e\n"})
		has("external/Extra.yaml", "reports", "Extra")

		m.write("datasets/docs.yaml", "kind: dataset\nname: Docs\nquery: |\n  SELECT e.note AS note FROM Document.Entry AS e\nmeasures:\n  n: COUNT(*)\n")
		m.reload(false, http.StatusOK)
		if resp, b := doJSON(t, http.MethodPut, m.url+"bi/objects/chart/Pie", map[string]any{"spec": map[string]any{"dataset": "Docs", "type": "pie", "dimensions": []string{"note"},
			"measures": []string{"n"}}}); resp.StatusCode >= 300 {
			t.Fatalf("diagramma: %d %v", resp.StatusCode, b)
		}
		unfinished("bi/objects/chart/Pie/publish", nil)
		has("bi_charts/Pie.yaml", "bi_charts", "Pie")
		if resp, b := doJSON(t, http.MethodGet, m.url+"bi/objects/chart/Pie", nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("naşr qilingan diagramma bazada ham qoldi: %d %v", resp.StatusCode, b)
		}
	})
}

// Ikki "▶" (yoki ▶ va taşqi fayl) bir vaqtda: ikkinçisi birinçisini kutadi. Avval sekinroq birinçisi oxirida öz eski sxemasini
// yangisining ustiga qöyardi - bazada bir ustun, xotirada boşqasi.
func TestConfiguratorReload_OneAtATime(t *testing.T) {
	eachMarksServer(t, func(t *testing.T, m *marksServer) {
		started, release := make(chan struct{}), make(chan struct{})
		var calls atomic.Int32
		m.srv.OnSchemaReloaded = func(context.Context, *metadata.SchemaRegistry) error {
			if calls.Add(1) == 1 {
				close(started)
				<-release
			}
			return nil
		}
		post := func(done chan<- string) {
			resp, err := http.Post(m.url+"configurator/reload", "application/json", nil)
			if err != nil {
				done <- err.Error()
				return
			}
			resp.Body.Close()
			done <- resp.Status
		}
		first, second := make(chan string, 1), make(chan string, 1)
		m.write("documents/entry.yaml", marksDoc("remark"))
		go post(first)
		<-started
		m.write("documents/entry.yaml", marksDoc("comment"))
		go post(second)
		select {
		case s := <-second:
			t.Errorf("ikkinçi ▶ birinçisini kutmadi: %s", s)
			second <- s
		case <-time.After(300 * time.Millisecond):
		}
		close(release)
		if a, b := <-first, <-second; a != "200 OK" || b != "200 OK" {
			t.Fatalf("%s, %s", a, b)
		}
		if resp, d := doJSON(t, http.MethodPost, m.url+"documents/Entry", map[string]any{"header": map[string]any{"comment": "x"}}); resp.StatusCode != http.StatusCreated {
			t.Errorf("oxirgi sxema işlamayapti: %d %v", resp.StatusCode, d)
		}
	})
}

// Baza yangi sxemaga ötgandan keyingi qadam yiqilsa yoki brauzer sörovni uzsa, eski reyestr bilan qolib bölmaydi: maydonning
// yangi nomi bazada. Yangi reyestr qabul qilinadi, qolgan qadamlarni keyingi "▶" tugatadi.
func TestConfiguratorReload_FailureAfterMigration(t *testing.T) {
	eachMarksServer(t, func(t *testing.T, m *marksServer) {
		ctx, cancel := context.WithCancel(context.Background())
		calls := 0
		m.srv.OnSchemaReloaded = func(c context.Context, _ *metadata.SchemaRegistry) error {
			calls++
			cancel()
			if err := c.Err(); err != nil {
				t.Errorf("uzilgan sörov qolgan qadamlarni töxtatdi: %v", err)
			}
			if calls == 1 {
				return errors.New("disk tölgan")
			}
			return nil
		}
		m.write("documents/entry.yaml", marksDoc("remark"))
		rec, req := httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v1/configurator/reload", nil).WithContext(ctx)
		req.RemoteAddr, req.Host = "127.0.0.1:5000", "127.0.0.1"
		m.srv.Routes().ServeHTTP(rec, req)
		if body := rec.Body.String(); rec.Code != http.StatusInternalServerError || !strings.Contains(body, "disk tölgan") || !strings.Contains(body, `"code":"reload_unfinished"`) {
			t.Errorf("birinçi: %d %s", rec.Code, body)
		}
		if resp, d := doJSON(t, http.MethodPost, m.url+"documents/Entry", map[string]any{"header": map[string]any{"remark": "x"}}); resp.StatusCode != http.StatusCreated {
			t.Errorf("yangi maydon: %d %v", resp.StatusCode, d)
		}
		m.reload(false, http.StatusOK)
		if msg := m.reload(false, http.StatusOK); calls != 2 || !strings.Contains(msg, "özgarmagan") && !strings.Contains(msg, "o'zgarmagan") {
			t.Errorf("qadamlar %d marta, uçinçi ▶: %s", calls, msg)
		}
	})
}
