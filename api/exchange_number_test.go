package api

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/storage"
)

func (e *repostEnv) bill(amount string) (id, number string) {
	e.t.Helper()
	id = e.doc("CashBill", amount, "2026-01-10T10:00:00Z", true)
	return id, e.numberOf(id)
}

func (e *repostEnv) numberOf(id string) string {
	e.t.Helper()
	n, _ := e.ok("GET", "documents/CashBill/"+id, nil)["header"].(map[string]any)["number"].(string)
	return n
}

// bills - hujjatlar: id -> raqam, summa va ötkazilgani.
func (e *repostEnv) bills() map[string]string {
	e.t.Helper()
	recs, err := e.srv.Store.Find(e.t.Context(), storage.Query{Table: "document_cashbill"})
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[string]string{}
	for _, r := range recs {
		out[r.ID] = fmt.Sprint(r.Fields["number"], " ", r.Fields["amount"], " ", r.Fields["posted"])
	}
	return out
}

func sameBills(t *testing.T, what string, hq, br *repostEnv) {
	t.Helper()
	if a, b := hq.bills(), br.bills(); fmt.Sprint(a) != fmt.Sprint(b) {
		t.Errorf("%s: bazalar farqli\n%v\n%v", what, a, b)
	}
}

func (e *repostEnv) syncServer() map[string]any {
	e.t.Helper()
	return e.ok("POST", "exchange/Branches/nodes/SERVER/sync", nil)
}

func (e *repostEnv) renumberedIn(id string) bool {
	e.t.Helper()
	_, ev := rbacCallList(e.t, e.ts.URL+"/api/v1/history/document/CashBill/"+id, "")
	b, _ := json.Marshal(ev)
	return strings.Contains(string(b), `"renumbered"`)
}

// Kod bilan ulangan kompyuter öz prefiksi bilan raqam beradi. Avval hisoblagiçi 1 dan boşlanib, serverdan kelgan hujjatlar raqamiga
// töğri kelardi: bitta ham hujjat yozib bölmasdi.
func TestExchangeLink_Numbers(t *testing.T) {
	onLinkBases(t, func(t *testing.T, hq, br *repostEnv) {
		hq.bill("1")
		hq.bill("2")
		br.ok("POST", "exchange/join", map[string]any{"code": hq.invite(hq.ts.URL), "fresh": true})
		_, mine := br.bill("3")
		_, theirs := hq.bill("4")
		if mine != "SOT-K1-2026-000001" || theirs != "SOT-2026-000003" {
			t.Fatalf("raqamlar: %s, %s", mine, theirs)
		}
		br.syncServer()
		sameBills(t, "sinxronlaş", hq, br)
		if len(hq.bills()) != 4 {
			t.Errorf("hujjatlar: %v", hq.bills())
		}

		// Qayta ulanganda yangi prefiks: oldingisi bilan yozilgan hujjatlar serverda qolgan. Odam qöygan prefiks almaşmaydi.
		relink := func(want string) {
			t.Helper()
			for _, n := range hq.ok("GET", "exchange", nil)["plans"].([]any)[0].(map[string]any)["nodes"].([]any) {
				hq.ok("DELETE", "exchange/Branches/nodes/"+n.(map[string]any)["code"].(string), nil)
			}
			br.ok("DELETE", "exchange/Branches/nodes/SERVER", nil)
			br.ok("POST", "exchange/join", map[string]any{"code": hq.invite(hq.ts.URL)})
			if got := br.ok("GET", "exchange", nil)["base_prefix"]; got != want {
				t.Errorf("qayta ulangandagi prefiks %v, kutilgan %s", got, want)
			}
		}
		hq.ok("PUT", "exchange/base-prefix", map[string]any{"prefix": "K2"}) // serverniki band
		relink("K3")
		br.ok("PUT", "exchange/base-prefix", map[string]any{"prefix": "FIL"})
		relink("FIL")
	})
}

// Ikkala bazada ham hujjat bor: serverniki raqamini saqlaydi, kompyuterniki yangisini oladi, almaşuv töxtamaydi.
func TestExchangeLink_NumbersMerge(t *testing.T) {
	onLinkBases(t, func(t *testing.T, hq, br *repostEnv) {
		first, _ := hq.bill("1")
		var own []string
		for _, sum := range []string{"10", "20", "30"} {
			id, _ := br.bill(sum)
			own = append(own, id)
		}
		if got := br.ok("POST", "exchange/join", map[string]any{"code": hq.invite(hq.ts.URL)}); got["synced"] != true {
			t.Fatalf("ulaniş: %v", got)
		}
		sameBills(t, "birlaşuv", hq, br)
		if n := hq.numberOf(first); n != "SOT-2026-000001" {
			t.Errorf("serverdagi raqam almaşdi: %s", n)
		}
		if got := []string{br.numberOf(own[0]), br.numberOf(own[1]), br.numberOf(own[2])}; !slices.Equal(got, []string{"SOT-2026-000004", "SOT-2026-000002", "SOT-2026-000003"}) {
			t.Errorf("kompyuterdagi raqamlar: %v", got)
		}
		if !hq.renumberedIn(own[0]) || !br.renumberedIn(own[0]) || br.renumberedIn(own[1]) {
			t.Error("raqam almaşgani tarixda töğri körinmaydi")
		}
		_, a := hq.bill("2") // hisoblagiç kelgan raqamlardan orqada qolmagan
		_, b := br.bill("40")
		if a != "SOT-2026-000005" || b != "SOT-K1-2026-000004" {
			t.Errorf("keyingi raqamlar: %s, %s", a, b)
		}
		br.syncServer()
		sameBills(t, "keyingi sinxronlaş", hq, br)
		before := hq.bills()
		br.syncServer()
		if fmt.Sprint(before) != fmt.Sprint(hq.bills()) {
			t.Error("özgarmagan hujjatlar yana almaşdi")
		}
	})
}

// Ikkala bazaga qölda bir xil prefiks qöyilgan, keyin serverniki almaşgan: kelgan raqam serverning hozirgi qatoridan emas, lekin band.
// Yangi raqam hujjat sanasi davridan beriladi.
func TestExchangeLink_NumbersSamePrefix(t *testing.T) {
	onLinkBases(t, func(t *testing.T, hq, br *repostEnv) {
		br.ok("POST", "exchange/join", map[string]any{"code": hq.invite(hq.ts.URL), "fresh": true})
		for _, e := range []*repostEnv{hq, br} {
			e.ok("PUT", "exchange/base-prefix", map[string]any{"prefix": "A"})
		}
		theirs, a := hq.bill("1")
		mine, b := br.bill("2")
		if a != "SOT-A-2026-000001" || a != b {
			t.Fatalf("raqamlar: %s, %s", a, b)
		}
		hq.ok("PUT", "exchange/base-prefix", map[string]any{"prefix": ""})
		br.syncServer()
		sameBills(t, "sinxronlaş", hq, br)
		if x, y := br.numberOf(theirs), br.numberOf(mine); x != a || y != "SOT-2026-000002" {
			t.Errorf("raqamlar: %s, %s", x, y)
		}
	})
}

// Markazsiz ikki baza (fayl orqali, prefikssiz): kelgan hujjat raqami qoladi, şu bazadagisi yangisini oladi va narigi bazaga ham boradi.
func TestExchange_NumbersNoCenter(t *testing.T) {
	onExchangeBasesWith(t, func(fs fstest.MapFS) {
		fs["documents/bill.yaml"] = rvFile(billYAML)
		fs["exchange/branches.yaml"] = rvFile("kind: exchange_plan\nname: Branches\ncontent: [Document.CashBill]\n")
	}, func(t *testing.T, hq, br *repostEnv) {
		a, _ := hq.bill("1")
		b, _ := br.bill("2")
		send(hq, br)
		if x, y := br.numberOf(a), br.numberOf(b); x != "SOT-2026-000001" || y != "SOT-2026-000002" {
			t.Errorf("raqamlar: %s, %s", x, y)
		}
		for range 3 {
			send(br, hq)
			send(hq, br)
		}
		sameBills(t, "almaşuv", hq, br)
		if len(hq.bills()) != 2 || !br.renumberedIn(b) {
			t.Errorf("hujjatlar: %v", hq.bills())
		}
		if _, n := hq.bill("3"); n != "SOT-2026-000003" {
			t.Errorf("keyingi raqam: %s", n)
		}
	})
}
