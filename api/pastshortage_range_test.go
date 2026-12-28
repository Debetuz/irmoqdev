package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
)

// Eski harakat olingan yoki kamaytirilganda (tahrir, bekor qiliş, öçirişga belgilaş) keyingi sanalarda paydo bölgan minus (O31):
// amal ötadi, javobda minus boşlangan birinçi payt aytiladi.

func rangeFS() fstest.MapFS {
	fs := errInfoFS()
	f := fs["registers/stock.yaml"]
	f.Data = []byte(strings.Replace(string(f.Data), "sequence: true\n", "", 1)) // keyingi sotuv bekor qilişni tösmaydi
	return fs
}

func (e *pastEnv) repost(doc, id, date string, rows ...string) []map[string]any {
	e.t.Helper()
	return warningsOf(e.t, e.call("POST", "documents/"+doc+"/"+id+"/repost", e.body(date, rows...), 200))
}

// drop - ötkazişni bekor qiliş (mark - öçirişga belgilaş bilan). Ogohlantiriş bölmasa javob avvalgidek 204.
func (e *pastEnv) drop(doc, id string, mark bool) []map[string]any {
	e.t.Helper()
	path, body := "/unpost", any(nil)
	if mark {
		path, body = "/deletion-mark", map[string]any{"deleted": true}
	}
	code, b := rbacCall(e.t, "POST", e.base+"/api/v1/documents/"+doc+"/"+id+path, e.token, body)
	w := warningsOf(e.t, b)
	if want := map[bool]int{true: http.StatusOK, false: http.StatusNoContent}[len(w) > 0]; code != want {
		e.t.Fatalf("%s: %d %v", path, code, b)
	}
	return w
}

// one - bitta ogohlantiriş: tovar, miqdor va minus boşlangan payt (böş - hujjatning öz sanasi). item böş - ogohlantiriş yöq.
func (e *pastEnv) one(what string, w []map[string]any, item, missing, at string) {
	e.t.Helper()
	if item == "" {
		if len(w) != 0 {
			e.t.Errorf("%s: ortiqça ogohlantiriş: %v", what, w)
		}
		return
	}
	if len(w) != 1 {
		e.t.Errorf("%s: bitta ogohlantiriş kutilgan: %v", what, w)
		return
	}
	e.short(what, w[0], item, missing)
	if got, _ := w[0]["shortage"].(map[string]any)["at"].(string); got != at {
		e.t.Errorf("%s: payt %q, kutilgan %q", what, got, at)
	}
}

func TestPastShortage_ReceiptChanged(t *testing.T) {
	const (
		d1, d5, d10 = "2026-03-01T09:00:00Z", "2026-03-05T10:00:00Z", "2026-03-10T09:00:00Z"
		today       = "2026-03-20T11:00:00Z"
	)
	type op func(e *pastEnv, id, item string) []map[string]any
	edit := func(date, qty string) op {
		return func(e *pastEnv, id, item string) []map[string]any { return e.repost("Receipt", id, date, item, qty) }
	}
	for _, c := range []struct {
		name        string
		first, next string // 1-martdagi va 10-martdagi kirim; sotuv 5-martda 8 ta
		op          op
		missing, at string
	}{
		{"sana sotuvdan keyinga", "10", "", edit(d10, "10"), "8", d5},
		{"sana bugunga", "10", "", edit(today, "10"), "8", d5},
		{"sana sotuvgaça", "10", "", edit("2026-03-05T09:59:00Z", "10"), "", ""},
		{"sana sotuv paytiga", "10", "", edit(d5, "10"), "", ""},
		{"sana keyinga, qoldiqni boşqasi yopadi", "10", "20", edit("2026-03-12T09:00:00Z", "10"), "8", d5},
		{"miqdor kamaydi", "15", "20", edit(d1, "3"), "5", d5},
		{"miqdor kamaydi, yetadi", "15", "20", edit(d1, "8"), "", ""},
		{"miqdor köpaydi", "15", "20", edit(d1, "16"), "", ""},
		{"qator öçirildi", "15", "20", func(e *pastEnv, id, item string) []map[string]any {
			return e.repost("Receipt", id, d1, e.item("Boşqa"), "1")
		}, "8", d5},
		{"hamma qator öçirildi", "15", "20", func(e *pastEnv, id, item string) []map[string]any {
			return e.repost("Receipt", id, d1)
		}, "8", d5},
		{"bekor qiliş", "15", "20", func(e *pastEnv, id, item string) []map[string]any { return e.drop("Receipt", id, false) }, "8", d5},
		{"öçirişga belgilaş", "15", "20", func(e *pastEnv, id, item string) []map[string]any { return e.drop("Receipt", id, true) }, "8", d5},
	} {
		t.Run(c.name, func(t *testing.T) {
			bothBackends(t, func(t *testing.T, pg bool) {
				e := pastServer(t, pg, rangeFS())
				un, sut := e.item("Un"), e.item("Sut")
				e.post("Receipt", "2026-02-01T09:00:00Z", sut, "1") // boşqa tovar: aralaşmaydi
				id, _ := e.post("Receipt", d1, un, c.first)
				e.post("Sale", d5, un, "5")
				e.post("Sale", d5, un, "3") // bir paytdagi harakatlar birga hisoblanadi
				if c.next != "" {
					e.post("Receipt", d10, un, c.next)
				}
				e.post("Receipt", "2026-03-19T09:00:00Z", un, "0.001")
				item := un
				if c.missing == "" {
					item = ""
				}
				e.one(c.name, c.op(e, id, un), item, c.missing, c.at)
			})
		})
	}
}

// Minus şu amaldan paydo bölmagan yoki özgarmagan bölsa, u haqida aytilmaydi; çuqurlaşgan bölsa - aytiladi.
func TestPastShortage_OldMinus(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		e := pastServer(t, pg, rangeFS())
		un := e.item("Un")
		base, _ := e.post("Receipt", "2026-03-01T09:00:00Z", un, "2")
		late, _ := e.post("Receipt", "2026-03-10T09:00:00Z", un, "20")
		sale, w := e.post("Sale", "2026-03-05T10:00:00Z", un, "8")
		e.one("yangi sotuv", w, un, "6", "")
		small, w := e.post("Sale", "2026-03-15T10:00:00Z", un, "1")
		e.one("keyingi sotuv", w, "", "", "")

		e.one("eski minusga tegmaydigan tahrir", e.repost("Receipt", late, "2026-03-10T09:00:00Z", un, "19"), "", "", "")
		e.one("minusni qisqartirgan tahrir", e.repost("Receipt", late, "2026-03-08T09:00:00Z", un, "19"), "", "", "")
		e.one("minusni uzaytirgan tahrir", e.repost("Receipt", late, "2026-03-12T09:00:00Z", un, "19"), un, "6", "2026-03-08T09:00:00Z")
		e.one("sotuvni kamaytirgan tahrir", e.repost("Sale", sale, "2026-03-05T10:00:00Z", un, "7"), un, "5", "") // hujjatning özi hali ham kirimdan oldin
		e.one("sotuvni köpaytirgan tahrir", e.repost("Sale", sale, "2026-03-05T10:00:00Z", un, "9"), un, "7", "")
		e.one("mazmuni özgarmagan tahrir", e.repost("Sale", sale, "2026-03-05T10:00:00Z", un, "9"), un, "7", "")
		e.one("minusni çuqurlaştirgan bekor qiliş", e.drop("Receipt", base, false), un, "9", "2026-03-05T10:00:00Z")
		e.one("sotuvni bekor qiliş", e.drop("Sale", small, false), "", "", "")
		e.one("minus sotuvni bekor qiliş", e.drop("Sale", sale, true), "", "", "")

		// Hozirgi qoldiq minusga tuşsa - avvalgidek rad etiladi.
		sold, _ := e.post("Sale", "2026-03-16T10:00:00Z", un, "19")
		if b := e.call("POST", "documents/Receipt/"+late+"/unpost", nil, 422); b["code"] != "insufficient_stock" || b["warnings"] != nil {
			t.Errorf("rad etiş özgardi: %v", b)
		}
		e.drop("Sale", sold, false)
	})
}

// Sotuv oldinga surilsa, tekşiruv eski sanasigaça bölgan oraliqqa ham qaraydi: öz sanasida yetadi, keyingi sotuv paytida - yöq.
func TestPastShortage_SaleMovedEarlier(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		e := pastServer(t, pg, rangeFS())
		un := e.item("Un")
		e.post("Receipt", "2026-03-01T09:00:00Z", un, "10")
		e.post("Sale", "2026-03-05T10:00:00Z", un, "10")
		e.post("Receipt", "2026-03-10T09:00:00Z", un, "10")
		id, w := e.post("Sale", "2026-03-12T10:00:00Z", un, "4")
		e.one("yangi sotuv", w, "", "", "")
		e.one("oldinga surildi", e.repost("Sale", id, "2026-03-03T10:00:00Z", un, "4"), un, "4", "2026-03-05T10:00:00Z")
	})
}

func TestPastShortage_UnpostRights(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		const pw = "correct-horse-1"
		fs := rangeFS()
		e := pastServer(t, pg, fs)
		un := e.item("Un")
		id, _ := e.post("Receipt", "2026-03-01T09:00:00Z", un, "10")
		e.post("Sale", "2026-03-05T10:00:00Z", un, "8")
		e.post("Receipt", "2026-03-10T09:00:00Z", un, "10")
		e.call("POST", "users", map[string]any{"name": "boss", "password": pw}, http.StatusCreated)
		e.token = rbacLogin(t, e.base, "boss", pw)
		e.call("POST", "users", map[string]any{"name": "u", "password": pw, "roles": []string{"Blind"}}, http.StatusCreated)
		e.token = rbacLogin(t, e.base, "u", pw)
		w := e.drop("Receipt", id, false)
		raw, _ := json.Marshal(w)
		if len(w) != 1 || w[0]["restricted"] != true || w[0]["shortage"] != nil || w[0]["code"] != "past_negative" || strings.Contains(string(raw), "2026") || strings.Contains(string(raw), un) {
			t.Errorf("yaşirin registr oçilib qoldi: %s", raw)
		}
	})
}

// `unless` konstantasi tekşiruvni öçirgan bölsa bekor qiliş ham, tahrir ham heç narsa aytmaydi.
func TestPastShortage_RangeRuleOff(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		fs := rangeFS()
		f := fs["registers/stock.yaml"]
		f.Data = []byte(strings.Replace(string(f.Data), "non_negative: true", "non_negative: {unless: allow_negative}", 1))
		fs["constants/base.yaml"] = &fstest.MapFile{Data: []byte("kind: constants\nconstants:\n  - {name: allow_negative, type: bool, default: true}\n")}
		e := pastServer(t, pg, fs)
		un := e.item("Un")
		id, _ := e.post("Receipt", "2026-03-01T09:00:00Z", un, "10")
		e.post("Sale", "2026-03-05T10:00:00Z", un, "8")
		e.one("tahrir", e.repost("Receipt", id, "2026-03-10T09:00:00Z", un, "10"), "", "", "")
		e.one("bekor qiliş", e.drop("Receipt", id, false), "", "", "")
	})
}
