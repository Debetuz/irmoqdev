package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// "Ketma-ketlik buzildi" belgisi (0.58) faqat natijasi hujjatlar tartibiga bog'liq registrda qöyiladi: `lock_by` bor
// (FIFO partiya) - şu guruhda keyin çiqim bölsa; `sequence: true` - keyin istalgan harakat bölsa; `false` - hamişa yöq.

func sequenceFS(batches, cash string) fstest.MapFS {
	yml := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	doc := func(name, body string) *fstest.MapFile {
		return yml("kind: document\nname: " + name + "\nheader:\n  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: quantity, type: decimal, precision: 18, scale: 2}\n" + body)
	}
	cashMove := func(kind string) string {
		return "post_registers: [Cash]\nscript_inline: |\n  movements.Cash.add({movement_kind: \"" + kind + "\", item: header.item, note: undefined, amount: header.quantity})\n"
	}
	return fstest.MapFS{
		"catalogs/items.yaml": yml("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"),
		"registers/cash.yaml": yml("kind: register\nname: Cash\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: note, type: string, length: 20, optional: true}\n" +
			"lock_order: [item, note]\n" + cash + "resources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n"),
		"registers/batches.yaml": yml("kind: register\nname: Batches\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: batch_date, type: timestamp}\n" +
			"lock_order: [item, batch_date]\nlock_by: [item]\n" + batches + "resources:\n  - {name: quantity, type: decimal, precision: 18, scale: 2}\n"),
		"documents/cash_in.yaml":  doc("CashIn", cashMove("receipt")),
		"documents/cash_out.yaml": doc("CashOut", cashMove("expense")),
		"documents/receipt.yaml": doc("Receipt", "post_registers: [Batches]\nscript_inline: |\n"+
			"  movements.Batches.add({movement_kind: \"receipt\", item: header.item, batch_date: period, quantity: header.quantity})\n"),
		"documents/sale.yaml": doc("Sale", "post_registers: [Batches]\nscript_inline: |\n  need := decimal(header.quantity)\n  zero := decimal(\"0\")\n"+
			"  for b in balances.Batches.list({item: header.item}) {\n      if need <= zero || b.quantity <= zero { continue }\n"+
			"      q := need\n      if q > b.quantity { q = b.quantity }\n"+
			"      movements.Batches.add({movement_kind: \"expense\", item: header.item, batch_date: b.batch_date, quantity: q})\n      need = need - q\n  }\n"),
	}
}

func TestSQLite_SequenceMark(t *testing.T) {
	runSequenceMark(t, func(t *testing.T, reg *metadata.SchemaRegistry) *httptest.Server {
		return testServerSQLiteReg(t, reg, nil, nil)
	})
}

func TestIntegration_SequenceMark(t *testing.T) {
	pgOnly(t)
	runSequenceMark(t, func(t *testing.T, reg *metadata.SchemaRegistry) *httptest.Server {
		return testServerPostgresReg(t, reg, nil, nil)
	})
}

type seqEnv struct {
	t   *testing.T
	url string
}

func newSeqEnv(t *testing.T, open func(*testing.T, *metadata.SchemaRegistry) *httptest.Server, batches, cash string) *seqEnv {
	t.Helper()
	reg, err := metadata.LoadFS(sequenceFS(batches, cash), ".")
	if err != nil {
		t.Fatal(err)
	}
	return &seqEnv{t: t, url: open(t, reg).URL + "/api/v1/"}
}

func (e *seqEnv) call(path string, body map[string]any, want int) map[string]any {
	e.t.Helper()
	resp, b := doJSON(e.t, http.MethodPost, e.url+path, body)
	if resp.StatusCode != want {
		e.t.Fatalf("%s: %d %v", path, resp.StatusCode, b)
	}
	return b
}

func (e *seqEnv) item(title string) string {
	e.t.Helper()
	return e.call("catalogs/Items", map[string]any{"title": title}, http.StatusCreated)["id"].(string)
}

// post - hujjatni yaratib, yanvarning day-kunida ötkazadi.
func (e *seqEnv) post(doc, item, qty string, day int) string {
	e.t.Helper()
	at := fmt.Sprintf("2026-01-%02dT09:00:00Z", day)
	id := e.call("documents/"+doc, map[string]any{"header": map[string]any{"item": item, "quantity": qty, "date": at}}, http.StatusCreated)["id"].(string)
	e.call("documents/"+doc+"/"+id+"/post", map[string]any{"period": at}, http.StatusOK)
	return id
}

func (e *seqEnv) unpost(doc, id string) {
	e.t.Helper()
	e.call("documents/"+doc+"/"+id+"/unpost", nil, http.StatusNoContent)
}

// mark - belgi yanvarning day-kunida (0 - belgi yöq); belgi bölsa keyin qayta ötkazib tozalaydi.
func (e *seqEnv) mark(what string, day int) {
	e.t.Helper()
	resp, st := doJSON(e.t, http.MethodGet, e.url+"repost", nil)
	if resp.StatusCode != http.StatusOK {
		e.t.Fatalf("repost: %d %v", resp.StatusCode, st)
	}
	var want any
	if day > 0 {
		want = fmt.Sprintf("2026-01-%02dT09:00:00Z", day)
	}
	if st["sequence_from"] != want {
		e.t.Errorf("%s: sequence_from = %v, kutilgan %v", what, st["sequence_from"], want)
	}
	if st["sequence_from"] != nil {
		if b := e.call("repost", map[string]any{}, http.StatusOK); b["done"] != true {
			e.t.Fatalf("%s: qayta ötkaziş: %v", what, b)
		}
	}
}

func runSequenceMark(t *testing.T, open func(*testing.T, *metadata.SchemaRegistry) *httptest.Server) {
	t.Run("standart", func(t *testing.T) {
		e := newSeqEnv(t, open, "", "")
		a, b := e.item("Olma"), e.item("Nok")

		// Oddiy pul qoldig'i: orqa sana tartibga taʼsir qilmaydi.
		e.post("CashIn", a, "100", 10)
		e.post("CashIn", a, "50", 5)
		out := e.post("CashOut", a, "30", 6)
		e.mark("kassa, orqa sana", 0)
		e.unpost("CashOut", out)
		e.mark("kassa, bekor qiliş", 0)
		in := e.post("CashIn", a, "5", 4)
		e.call("documents/CashIn/"+in+"/repost", map[string]any{"header": map[string]any{"quantity": "7"}}, http.StatusOK)
		e.mark("kassa, tahrirlab qayta ötkaziş", 0)

		// Partiya: keyin çiqim yöq ekan, orqa sanali kirim hisobni özgartirmaydi.
		e.post("Receipt", a, "10", 10)
		e.post("Receipt", a, "10", 5)
		e.mark("partiya, keyin çiqim yöq", 0)
		e.post("Sale", a, "5", 20)
		e.mark("partiya, oxirgi sotuv", 0)
		late := e.post("Receipt", a, "3", 25)
		e.mark("sotuvdan keyingi kirim", 0)
		e.unpost("Receipt", late)
		e.post("Receipt", b, "3", 7)
		e.mark("boşqa tovar kirimi", 0)
		e.post("Receipt", a, "3", 15)
		e.mark("sotuvdan oldingi kirim", 15)
		mid := e.post("Sale", a, "2", 17)
		e.mark("sotuvdan oldingi sotuv", 17)
		e.unpost("Sale", mid)
		e.mark("sotuvdan oldingi sotuv bekor qilindi", 17)
		c := e.item("Uzum")
		e.post("Receipt", c, "5", 10)
		e.post("Sale", c, "2", 8)
		e.mark("sotuv keyin kelgan partiyadan olgan", 8)
	})
	t.Run("sequence qölda", func(t *testing.T) {
		e := newSeqEnv(t, open, "sequence: false\n", "sequence: true\n")
		a, b := e.item("Olma"), e.item("Nok")
		e.post("Receipt", a, "10", 10)
		e.post("Sale", a, "5", 20)
		e.post("Receipt", a, "3", 15)
		e.mark("sequence: false", 0)
		e.post("CashIn", a, "100", 10)
		e.post("CashIn", b, "100", 5)
		e.mark("sequence: true, boşqa kalit", 0)
		e.post("CashOut", a, "10", 5)
		e.mark("sequence: true, keyin kirim bor", 5)
	})
}
