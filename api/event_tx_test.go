package api

import (
	"fmt"
	"net/http"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Tarix hodisasi va ketma-ketlik belgisi amalning öz tranzaksiyasida: baza ularni yozmasa amal ham yozilmaydi, yozsa ikkalasi
// bor (M9, T7). Yozuvni baza triggeri rad etadi - işlab turgan bazada disk tölgani yoki qulf kutib qolgani kabi.

func eventTxReg(t *testing.T) *metadata.SchemaRegistry {
	return rvLoad(t, fstest.MapFS{
		"catalogs/item.yaml": rvFile("kind: catalog\nname: Item\nattributes:\n  - {name: name, type: string, length: 20}\n"),
		"registers/lots.yaml": rvFile("kind: register\nname: Lots\ntype: balance\ndimensions:\n  - {name: item, type: string, length: 10}\n" +
			"  - {name: lot, type: int, optional: true}\nlock_order: [item, lot]\nlock_by: [item]\nsequence_by: [item]\nresources:\n  - {name: qty, type: decimal, precision: 18, scale: 2}\n"),
		"documents/move.yaml": rvFile("kind: document\nname: Move\nheader:\n  - {name: kind, type: string, length: 10}\n  - {name: item, type: string, length: 10}\nstates: [new, done]\n" +
			"post_registers: [Lots]\nscript_inline: |\n  movements.Lots.add({movement_kind: header.kind, item: header.item, lot: 1, qty: decimal(\"1\")})\n"),
	})
}

func (e *repostEnv) moveDoc(item, kind, day string) string {
	e.t.Helper()
	return e.create("documents/Move", map[string]any{"header": map[string]any{"kind": kind, "item": item, "date": "2026-01-" + day + "T09:00:00Z"}})
}

// markFrom - ketma-ketlik belgisining sanasi; böş - belgi yöq.
func (e *repostEnv) markFrom() string {
	e.t.Helper()
	m, err := storage.ReadSequence(e.t.Context(), e.srv.Store.(storage.SettingsStore))
	if err != nil {
		e.t.Fatal(err)
	}
	if m.From.IsZero() {
		return ""
	}
	return m.From.Format("2006-01-02")
}

// Orqa sanali hujjat ötsa yoki bekor qilinsa belgi şu tranzaksiyada: belgi yozilmasa amal ham bekor. Avval amal yozilib,
// belgi jimgina yöqolardi - oy eskirgan tannarx bilan yopilardi.
func TestSequence_MarkInDocumentTx(t *testing.T) {
	eachStore(t, eventTxReg, func(t *testing.T, e *repostEnv, _ bool) {
		e.t = t
		post := func(id string) (int, map[string]any) {
			return e.call("POST", "documents/Move/"+id+"/post", map[string]any{})
		}
		first := e.moveDoc("a", "receipt", "01")
		late := e.moveDoc("a", "expense", "20")
		for _, id := range []string{first, late} {
			if c, b := post(id); c != http.StatusOK {
				t.Fatalf("ötmadi: %d %v", c, b)
			}
		}
		if m := e.markFrom(); m != "" {
			t.Fatalf("tartib bilan ötgan hujjatlar belgi qöydi: %s", m)
		}
		back := e.moveDoc("a", "expense", "10")
		allow := e.fault("irmoq_settings", "NEW.key = 'sequence_from'")
		if c, b := post(back); c == http.StatusOK {
			t.Errorf("belgi yozilmadi, hujjat esa ötdi: %v", b)
		}
		if e.get("Move", back)["posted"] != false {
			t.Error("rad etilgan hujjat ötkazilgan bölib qoldi")
		}
		allow()
		if c, b := post(back); c != http.StatusOK {
			t.Fatalf("ötmadi: %d %v", c, b)
		}
		if m := e.markFrom(); m != "2026-01-10" {
			t.Fatalf("belgi %q, 2026-01-10 bölişi kerak", m)
		}

		if err := storage.SetSequence(t.Context(), e.srv.Store, storage.SequenceMark{}); err != nil {
			t.Fatal(err)
		}
		allow = e.fault("irmoq_settings", "NEW.key = 'sequence_from'")
		if c, b := e.call("POST", "documents/Move/"+back+"/unpost", map[string]any{}); c < 300 {
			t.Errorf("belgi yozilmadi, hujjat esa bekor qilindi: %d %v", c, b)
		}
		if e.get("Move", back)["posted"] != true {
			t.Error("bekor qiliş rad etildi, hujjat esa ötkazilmagan")
		}
		allow()
		if c, b := e.call("POST", "documents/Move/"+back+"/unpost", map[string]any{}); c >= 300 {
			t.Fatalf("bekor bölmadi: %d %v", c, b)
		}
		if m := e.markFrom(); m != "2026-01-10" {
			t.Fatalf("bekor qilgandan keyin belgi %q, 2026-01-10 bölişi kerak", m)
		}
	})
}

// Bir vaqtda ötgan orqa sanali hujjatlarning hammasi belgida: har biri öz tranzaksiyasida yozadi, hammasi bitta sozlamani.
func TestSequence_MarkParallel(t *testing.T) {
	eachStore(t, eventTxReg, func(t *testing.T, e *repostEnv, _ bool) {
		e.t = t
		const n = 8
		var ids []string
		for i := range n {
			item := fmt.Sprint("i", i)
			for _, id := range []string{e.moveDoc(item, "receipt", "01"), e.moveDoc(item, "expense", "20")} {
				e.ok("POST", "documents/Move/"+id+"/post", map[string]any{})
			}
			ids = append(ids, e.moveDoc(item, "expense", "1"+fmt.Sprint(i)))
		}
		for _, action := range []string{"post", "unpost"} {
			if err := storage.SetSequence(t.Context(), e.srv.Store, storage.SequenceMark{}); err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			for _, id := range ids {
				wg.Go(func() {
					if code, b := callCtx(t.Context(), "POST", e.ts.URL+"/api/v1/documents/Move/"+id+"/"+action, map[string]any{}); code >= 300 {
						t.Errorf("%s: %d %v", action, code, b)
					}
				})
			}
			wg.Wait()
			m, err := storage.ReadSequence(t.Context(), e.srv.Store.(storage.SettingsStore))
			if err != nil {
				t.Fatal(err)
			}
			if len(m.Keys) != n || m.From.Day() != 10 {
				t.Errorf("%s: belgida %d ta guruh (%s), %d ta bölişi kerak: %v", action, len(m.Keys), m.From, n, m.Keys)
			}
		}
	})
}

// Har bir amal: hodisa yozilmasa amal ham yozilmaydi; yozilsa bitta hodisa, töğri amal nomi bilan.
func TestHistory_EventInObjectTx(t *testing.T) {
	eachStore(t, eventTxReg, func(t *testing.T, e *repostEnv, _ bool) {
		e.t = t
		doc := e.moveDoc("a", "receipt", "05")
		item := e.create("catalogs/Item", map[string]any{"name": "bir"})
		el := e.srv.Store.(storage.EventLog)
		events := func(kind, object, id string) []storage.ObjectEvent {
			evs, err := el.ListEvents(t.Context(), kind, object, id, 0)
			if err != nil {
				t.Fatal(err)
			}
			return evs
		}
		version := func() any {
			_, b := e.call("GET", "catalogs/Item/"+item, nil)
			return b["version"]
		}
		count := func(table string) int {
			recs, err := e.srv.Store.Find(t.Context(), storage.Query{Table: table})
			if err != nil {
				t.Fatal(err)
			}
			return len(recs)
		}
		d, c := "documents/Move/"+doc, "catalogs/Item/"+item
		for _, s := range []struct {
			name, method, path string
			body               func() map[string]any
			kind, object, id   string
			action, detail     string
		}{
			{"hujjat tahriri", "PUT", d, func() map[string]any { return map[string]any{"header": map[string]any{"kind": "receipt"}} }, "document", "Move", doc, "update", ""},
			{"ötkaziş", "POST", d + "/post", func() map[string]any { return map[string]any{"period": "2026-01-05T09:00:00Z"} }, "document", "Move", doc, "post", "2026-01-05T09:00:00Z"},
			{"ötkazilganini tahrirlaş", "POST", d + "/repost", func() map[string]any { return map[string]any{"header": map[string]any{"kind": "receipt"}} }, "document", "Move", doc, "post", "2026-01-05T09:00:00Z"},
			{"bekor qiliş", "POST", d + "/unpost", func() map[string]any { return map[string]any{} }, "document", "Move", doc, "unpost", ""},
			{"bosqiç", "POST", d + "/state", func() map[string]any { return map[string]any{"state": "done"} }, "document", "Move", doc, "state", "new → done"},
			{"belgi", "POST", d + "/deletion-mark", func() map[string]any { return map[string]any{"deleted": true} }, "document", "Move", doc, "mark", ""},
			{"belgini oliş", "POST", d + "/deletion-mark", func() map[string]any { return map[string]any{"deleted": false} }, "document", "Move", doc, "unmark", ""},
			{"element tahriri", "PUT", c, func() map[string]any { return map[string]any{"name": "ikki", "version": version()} }, "catalog", "Item", item, "update", ""},
			{"element belgisi", "POST", c + "/deletion-mark", func() map[string]any { return map[string]any{"deleted": true} }, "catalog", "Item", item, "mark", ""},
		} {
			was := len(events(s.kind, s.object, s.id))
			allow := e.fault("irmoq_events", "1 = 1")
			_, before := e.call("GET", s.kind+"s/"+s.object+"/"+s.id, nil)
			if code, b := e.call(s.method, s.path, s.body()); code < 300 {
				t.Errorf("%s: hodisa yozilmadi, amal esa bajarildi: %d %v", s.name, code, b)
			}
			_, after := e.call("GET", s.kind+"s/"+s.object+"/"+s.id, nil)
			if fmt.Sprint(before) != fmt.Sprint(after) {
				t.Errorf("%s: rad etilgan amal izi qoldi:\n%v\n%v", s.name, before, after)
			}
			allow()
			if t.Failed() {
				return
			}
			if code, b := e.call(s.method, s.path, s.body()); code >= 300 {
				t.Fatalf("%s: %d %v", s.name, code, b)
			}
			evs := events(s.kind, s.object, s.id)
			if len(evs) != was+1 || evs[0].Action != s.action || evs[0].Detail != s.detail {
				t.Fatalf("%s: hodisalar %d -> %d, oxirgisi %+v; %s %q bölişi kerak", s.name, was, len(evs), evs[0], s.action, s.detail)
			}
		}

		docs, items := count(postgres.DocumentTable("Move")), count(postgres.CatalogTable("Item"))
		allow := e.fault("irmoq_events", "1 = 1")
		if code, b := e.call("POST", "documents/Move", map[string]any{"header": map[string]any{"kind": "receipt", "item": "a"}}); code < 300 {
			t.Errorf("hujjat yaratildi, hodisasi yöq: %v", b)
		}
		if code, b := e.call("POST", "catalogs/Item", map[string]any{"name": "uç"}); code < 300 {
			t.Errorf("element yaratildi, hodisasi yöq: %v", b)
		}
		allow()
		if a, b := count(postgres.DocumentTable("Move")), count(postgres.CatalogTable("Item")); a != docs || b != items {
			t.Errorf("rad etilgan yaratiş izi qoldi: hujjatlar %d -> %d, elementlar %d -> %d", docs, a, items, b)
		}
	})
}
