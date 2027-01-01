package api

import (
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/storage"
)

// O118: «asosida kiritilgan» bog'laniş hujjat bilan birga almaşinadi. Avval qabul qilgan bazada ikkala hujjat bor, daraxt esa böş edi.
func TestExchange_DocLinks(t *testing.T) {
	onExchangeBasesWith(t, func(fs fstest.MapFS) {
		fs["documents/cashout.yaml"].Data = append(fs["documents/cashout.yaml"].Data, "based_on:\n  - source: CashIn\n    script_inline: |\n      fill.header.set({amount: source.amount})\n"...)
		fs["documents/receipt.yaml"].Data = append(fs["documents/receipt.yaml"].Data, "based_on:\n  - source: CashIn\n    script_inline: |\n      fill.header.set({note: source.number})\n"...)
		fs["exchange/branches.yaml"] = rvFile("kind: exchange_plan\nname: Branches\ncontent: [Document.CashIn, Document.CashOut]\n")
	}, func(t *testing.T, hq, br *repostEnv) {
		links := func(e *repostEnv, id string) []storage.DocLink {
			t.Helper()
			ls, err := e.srv.Store.(storage.DocLinkStore).DocLinks(t.Context(), []string{id})
			if err != nil {
				t.Fatal(err)
			}
			return ls
		}
		in := hq.create("documents/CashIn", map[string]any{"header": map[string]any{"amount": "10"}, "sections": map[string]any{}})
		based := map[string]any{"source": "CashIn", "source_id": in}
		out := hq.create("documents/CashOut", map[string]any{"header": map[string]any{"amount": "4"}, "sections": map[string]any{}, "based_on": based})
		want := storage.DocLink{Child: storage.DocKey{Doc: "CashOut", ID: out}, Parent: storage.DocKey{Doc: "CashIn", ID: in}}
		has := func(what string, e *repostEnv) {
			t.Helper()
			if ls := links(e, out); len(ls) != 1 || ls[0] != want {
				t.Fatalf("%s: %v, kutilgan %v", what, ls, want)
			}
		}
		has("manba", hq)
		send(hq, br)
		has("qabul qilgan baza", br)
		if got := structureText(br.ok("GET", "documents/CashIn/"+in+"/structure", nil)["roots"].([]any)); got != "CashIn*(CashOut)" {
			t.Errorf("daraxt: %s", got)
		}

		// Ilgari bog'lanişsiz ötgan hujjatlar: töliq xabarda mazmuni bir xil, bog'laniş esa qöşiladi.
		if err := br.srv.Store.(storage.DocLinkStore).DeleteDocLinksOf(t.Context(), want.Child); err != nil {
			t.Fatal(err)
		}
		res := br.ok("POST", "exchange/Branches/nodes/HQ/import", hq.ok("GET", "exchange/Branches/nodes/B1/export?full=true", nil))
		if res["applied"] != float64(0) {
			t.Errorf("mazmuni bir xil hujjat qayta yozildi: %v", res)
		}
		has("töliq xabardan keyin", br)

		// Filialda yaratilgani markazga ham ötadi.
		out = br.create("documents/CashOut", map[string]any{"header": map[string]any{"amount": "1"}, "sections": map[string]any{}, "based_on": based})
		want.Child.ID = out
		send(br, hq)
		has("markaz", hq)

		// Rejaga kirmagan ota: u hujjat narigi bazada heç qaçon bölmaydi, bog'laniş ham ketmaydi. Notöğri bog'laniş rad etiladi.
		msg := hq.ok("GET", "exchange/Branches/nodes/B1/export?full=true", nil)
		obj := msg["objects"].([]any)[0].(map[string]any)
		obj["based_on"] = []any{map[string]any{"doc": "Receipt", "id": in}}
		if code, b := br.call("POST", "exchange/Branches/nodes/HQ/import", msg); code < 400 {
			t.Errorf("rejaga kirmagan ota qabul qilindi: %v", b)
		}
	})
}
