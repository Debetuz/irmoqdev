package api

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// midStore - table'dan keyingi birinçi öqişni test özi olib boradi (on): undan oldin va keyin istalgan amalni bajaradi.
// read - öqişning özi. reads - id'li hujjat neça marta öqilgani (tranzaksiya içidagi öqişlar sanalmaydi).
type midStore struct {
	storage.Engine
	storage.SettingsStore
	storage.ChangeLog // almaşuv importi uçraşgan tahrirni şu jurnaldan izlaydi
	table, id         string
	on                atomic.Pointer[func(read func())]
	reads             atomic.Int32
}

func (f *midStore) Find(ctx context.Context, q storage.Query) (recs []storage.Record, err error) {
	if q.Table == f.table {
		if len(q.Where) == 1 && q.Where[0].Value == f.id {
			f.reads.Add(1)
		}
		if on := f.on.Swap(nil); on != nil {
			(*on)(func() { recs, err = f.Engine.Find(ctx, q) })
			return recs, err
		}
	}
	return f.Engine.Find(ctx, q)
}

func (e *repostEnv) mid(table, id string, on func(read func())) *midStore {
	fs := &midStore{Engine: e.srv.Store, SettingsStore: e.srv.Store.(storage.SettingsStore), ChangeLog: e.srv.Store.(storage.ChangeLog), table: table, id: id}
	fs.on.Store(&on)
	e.srv.Store = fs
	return fs
}

// Hujjat öqilayotganda uning tahriri boşlanib, tugab ham ulgurdi: öqilgani oldingi ötkazilgan holat, oraliq "qoralama" esa heç
// qaçon körinmaydi (0.63, tahrir bitta tranzaksiyada). Avval (0.62, tekşiruv B2) şu qoralama foydalanuvçiga oçilardi.
func TestDocumentGet_EditDuringRead(t *testing.T) {
	table := postgres.DocumentTable("CashIn")
	onRepostBases(t, func(t *testing.T, e *repostEnv) {
		id := e.doc("CashIn", "10", "2026-01-02T09:00:00Z", true)
		paused, goOn, edited := make(chan struct{}), make(chan struct{}), make(chan struct{})
		e.srv.editPause = func() { close(paused); <-goOn }
		fs := e.mid(table, id, func(read func()) {
			go func() {
				defer close(edited)
				e.ok("POST", "documents/CashIn/"+id+"/repost", map[string]any{"header": map[string]any{"amount": "11"}})
			}()
			<-paused
			read()
			close(goOn)
			<-edited
		})
		e.want("CashIn", id, "posted=true amount=10.00")
		e.srv.editPause = nil
		n := fs.reads.Load()
		e.want("CashIn", id, "posted=true amount=11.00")
		if n = fs.reads.Load() - n; n != 1 {
			t.Errorf("hujjat %d marta öqildi, 1 kutilgan", n)
		}
	})
}

// Hujjat öqilayotganda şu hujjatni özgartiradigan almaşuv xabari boşlanib, tugab ham ulgurdi: öqilgani oraliq "qoralama" edi,
// lekin tekşirilganda almaşuv allaqaçon yöq - hujjat qayta öqiladi (docGate.read).
func TestDocumentGet_ImportDuringRead(t *testing.T) {
	table := postgres.DocumentTable("CashIn")
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		id := hq.doc("CashIn", "10", "2026-01-02T09:00:00Z", true)
		other := hq.doc("CashIn", "1", "2026-01-03T09:00:00Z", true)
		send(hq, br)
		plain := br.srv.Store
		change := func(id, v string) map[string]any {
			hq.ok("POST", "documents/CashIn/"+id+"/repost", map[string]any{"header": map[string]any{"amount": v}})
			return hq.ok("GET", "exchange/Branches/nodes/B1/export", nil)
		}
		take := func(m map[string]any) { br.ok("POST", exImport, m) }

		// Almaşuv öqişdan oldin bekor qiladi, öqiş tugagaç yozib ötkazadi va tugaydi - hammasi GET'ning birinçi öqişi içida.
		var seen any
		paused, goOn, taken := make(chan struct{}), make(chan struct{}), make(chan struct{})
		m := change(id, "11")
		br.srv.editPause = func() { close(paused); <-goOn }
		var fs *midStore
		fs = br.mid(table, id, func(read func()) {
			go func() { defer close(taken); take(m) }()
			<-paused
			read()
			recs, err := plain.Find(t.Context(), storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}})
			if err != nil {
				t.Error(err)
			} else {
				seen = recs[0].Fields["posted"]
			}
			close(goOn)
			<-taken
			fs.reads.Store(1) // almaşuvning öz öqişlari hisobga kirmasin
		})
		br.want("CashIn", id, "posted=true amount=11.00")
		if seen != false {
			t.Fatalf("tuzoq işlamadi: öqiş paytida posted=%v", seen)
		}
		if n := fs.reads.Load(); n != 2 {
			t.Errorf("hujjat %d marta öqildi, 2 kutilgan", n)
		}

		// Boşqa hujjatlar almaşuvi buni qayta öqitmaydi.
		br.srv.Store, br.srv.editPause = plain, nil
		send(br, hq) // tasdiq: keyingi xabarda faqat boşqa hujjat
		m = change(other, "2")
		fs = br.mid(table, id, func(read func()) {
			read()
			take(m)
		})
		br.want("CashIn", id, "posted=true amount=11.00")
		if n := fs.reads.Load(); n != 1 {
			t.Errorf("boşqa hujjat almaşilganda %d marta öqildi, 1 kutilgan", n)
		}

		br.srv.docs.mu.Lock()
		defer br.srv.docs.mu.Unlock()
		if len(br.srv.docs.docs) != 0 {
			t.Errorf("tugagan hujjatlar xotirada qoldi: %v", br.srv.docs.docs)
		}
	})
}

// Sarlavha öqilgaç, jadval qismidan oldin hujjat saqlandi: javobda eski sarlavha bilan yangi qatorlar birga kelmasin.
func TestDocumentGet_OneState(t *testing.T) {
	body := func(v string) map[string]any {
		return map[string]any{"header": map[string]any{"note": "v" + v}, "sections": map[string]any{"rows": []any{map[string]any{"qty": v}}}}
	}
	onRepostBasesWith(t, func(fs fstest.MapFS) {
		fs["documents/order.yaml"] = &fstest.MapFile{Data: []byte("kind: document\nname: Order\nheader:\n  - {name: note, type: string, length: 50}\n" +
			"tabular_sections:\n  rows:\n    - {name: qty, type: decimal, precision: 18, scale: 0}\n")}
	}, func(t *testing.T, e *repostEnv) {
		id := e.create("documents/Order", body("1"))
		e.mid(postgres.DocumentSectionTable("Order", "rows"), id, func(read func()) {
			if code, b := e.call("PUT", "documents/Order/"+id, body("2")); code != http.StatusNoContent {
				t.Errorf("saqlaş: %d %v", code, b)
			}
			read()
		})
		b := e.ok("GET", "documents/Order/"+id, nil)
		note, rows := b["header"].(map[string]any)["note"], fmt.Sprint(b["sections"])
		if note != "v2" || rows != "map[rows:[map[qty:2]]]" {
			t.Errorf("sarlavha %v, qatorlar %v", note, rows)
		}
	})
}
