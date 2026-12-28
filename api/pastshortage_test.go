package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Orqa sanali çiqim (0.59, pastshortage.go): joriy qoldiq yetadi, hujjat sanasida esa yetmaydi - hujjat ötadi, javobda
// `warnings` bor. Qayta ötkazişda (POST /repost) ogohlantiriş yöq: u yerda öz `late` röyxati bor.

var pastNow = time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)

type pastEnv struct {
	t                  *testing.T
	base, token, place string
}

func pastServer(t *testing.T, pg bool, fs fstest.MapFS) *pastEnv {
	t.Helper()
	reg, err := metadata.LoadFS(fs, ".")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "auth.json")
	set := func(s *Server) { s.AuthPath, s.Now = path, func() time.Time { return pastNow } }
	var ts *httptest.Server
	if pg {
		ts = testServerPostgresReg(t, reg, nil, set)
	} else {
		ts = testServerSQLiteReg(t, reg, nil, set)
	}
	e := &pastEnv{t: t, base: ts.URL}
	e.place = e.mk("catalogs/Places", map[string]any{"title": "Asosiy"})
	return e
}

func (e *pastEnv) call(method, path string, body any, want int) map[string]any {
	e.t.Helper()
	code, b := rbacCall(e.t, method, e.base+"/api/v1/"+path, e.token, body)
	if code != want {
		e.t.Fatalf("%s %s: %d %v", method, path, code, b)
	}
	return b
}

func (e *pastEnv) mk(path string, body map[string]any) string {
	e.t.Helper()
	return e.call("POST", path, body, http.StatusCreated)["id"].(string)
}

func (e *pastEnv) item(title string) string {
	return e.mk("catalogs/Items", map[string]any{"title": title, "kind": "goods"})
}

// body - qatorlar: tovar, miqdor, tovar, miqdor...
func (e *pastEnv) body(date string, rows ...string) map[string]any {
	rs := []map[string]any{}
	for i := 0; i < len(rows); i += 2 {
		rs = append(rs, map[string]any{"item": rows[i], "quantity": rows[i+1]})
	}
	return map[string]any{"header": map[string]any{"place": e.place, "secret": "x", "date": date}, "sections": map[string]any{"rows": rs}}
}

func (e *pastEnv) post(doc, date string, rows ...string) (string, []map[string]any) {
	e.t.Helper()
	id := e.mk("documents/"+doc, e.body(date, rows...))
	return id, warningsOf(e.t, e.call("POST", "documents/"+doc+"/"+id+"/post", map[string]any{}, 200))
}

func warningsOf(t *testing.T, b map[string]any) []map[string]any {
	t.Helper()
	var out []map[string]any
	list, _ := b["warnings"].([]any)
	for _, w := range list {
		m := w.(map[string]any)
		info, _ := m["info"].(map[string]any)
		sh, _ := info["shortage"].(map[string]any)
		if m["code"] != "past_shortage" && m["code"] != "past_negative" || sh != nil && (sh["at"] != nil) != (m["code"] == "past_negative") {
			t.Errorf("ogohlantiriş kodi: %v", m)
		}
		if info != nil {
			info["code"] = m["code"]
		}
		out = append(out, info)
	}
	return out
}

// short - ogohlantirişdagi yetişmovçilik; tovar va miqdor kutilgandek bölişi kerak.
func (e *pastEnv) short(what string, info map[string]any, item, missing string) {
	e.t.Helper()
	sh, _ := info["shortage"].(map[string]any)
	if sh == nil {
		e.t.Fatalf("%s: shortage yöq: %v", what, info)
	}
	if sh["register"] != "Stock" || sh["resource"] != "quantity" || trimDec(sh["missing"].(string)) != missing {
		e.t.Errorf("%s: %v, kutilgan yetişmovçilik %s", what, sh, missing)
	}
	dims, _ := json.Marshal(sh["dims"])
	if !strings.Contains(string(dims), item) {
		e.t.Errorf("%s: tovar yöq: %s", what, dims)
	}
}

func bothBackends(t *testing.T, run func(t *testing.T, pg bool)) {
	t.Run("sqlite", func(t *testing.T) { run(t, false) })
	t.Run("postgres", func(t *testing.T) { run(t, true) })
}

func TestPastShortage_Post(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		e := pastServer(t, pg, errInfoFS())
		un, sut := e.item("Un"), e.item("Sut")
		if _, w := e.post("Receipt", "2026-03-10T15:00:00Z", un, "5"); len(w) != 0 {
			t.Errorf("kirim uçun ogohlantiriş: %v", w)
		}
		e.post("Receipt", "2026-03-01T09:00:00Z", sut, "10")

		// Kirimdan oldingi vaqt: ötadi, faqat yetmagan tovar aytiladi.
		id, w := e.post("Sale", "2026-03-10T10:00:00Z", un, "4", sut, "3")
		if len(w) != 1 {
			t.Fatalf("bitta ogohlantiriş kutilgan: %v", w)
		}
		e.short("orqa sana", w[0], un, "4")
		if doc := e.call("GET", "documents/Sale/"+id, nil, 200); doc["header"].(map[string]any)["posted"] != true {
			t.Errorf("hujjat ötkazilmagan: %v", doc["header"])
		}
		// Öz sanasida yetadi; aynan kirim vaqtida ham yetadi.
		if _, w := e.post("Sale", "2026-03-11T10:00:00Z", sut, "1"); len(w) != 0 {
			t.Errorf("yetarli qoldiqda ogohlantiriş: %v", w)
		}
		if _, w := e.post("Sale", "2026-03-10T15:00:00Z", un, "1"); len(w) != 0 {
			t.Errorf("kirim vaqtining özida ogohlantiriş: %v", w)
		}
		// Bugungi hujjat tekşirilmaydi.
		choy := e.item("Çoy")
		e.post("Receipt", "2026-03-20T11:00:00Z", choy, "5")
		if _, w := e.post("Sale", "2026-03-20T09:00:00Z", choy, "2"); len(w) != 0 {
			t.Errorf("bugungi hujjatda ogohlantiriş: %v", w)
		}
		// Joriy qoldiq yetmasa - avvalgidek rad etiladi, ogohlantiriş emas.
		over := e.mk("documents/Sale", e.body("2026-03-10T10:00:00Z", un, "100"))
		if b := e.call("POST", "documents/Sale/"+over+"/post", map[string]any{}, 422); b["code"] != "insufficient_stock" || b["warnings"] != nil {
			t.Errorf("rad etiş özgardi: %v", b)
		}
	})
}

// Ötkazilgan hujjatni tahrirlab saqlaş ham foydalanuvçining ötkazişi; umumiy qayta ötkaziş esa yöq.
func TestPastShortage_EditAndRepost(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		e := pastServer(t, pg, errInfoFS())
		un := e.item("Un")
		e.post("Receipt", "2026-03-10T15:00:00Z", un, "5")
		id, w := e.post("Sale", "2026-03-11T10:00:00Z", un, "2")
		if len(w) != 0 {
			t.Fatalf("yetarli qoldiqda: %v", w)
		}
		if w = warningsOf(t, e.call("POST", "documents/Sale/"+id+"/repost", e.body("2026-03-11T11:00:00Z", un, "3"), 200)); len(w) != 0 {
			t.Errorf("tahrir, sana joyida: %v", w)
		}
		w = warningsOf(t, e.call("POST", "documents/Sale/"+id+"/repost", e.body("2026-03-09T10:00:00Z", un, "3"), 200))
		if len(w) != 1 {
			t.Fatalf("tahrirda sana orqaga surildi: %v", w)
		}
		e.short("tahrir", w[0], un, "3")
		// Ötmagan tahrir: hujjat eski holatida qoladi, javob - faqat xato.
		if b := e.call("POST", "documents/Sale/"+id+"/repost", e.body("2026-03-09T10:00:00Z", un, "50"), 422); b["warnings"] != nil {
			t.Errorf("rad etilgan tahrirda ogohlantiriş: %v", b)
		}

		res := e.call("POST", "repost", map[string]any{"from": "2026-03-01T00:00:00Z", "all": true}, 200) // Stock - oddiy qoldiq, tor navbatga kirmaydi
		raw, _ := json.Marshal(res)
		if late, _ := res["late"].([]any); len(late) != 1 || strings.Contains(string(raw), "past_shortage") || res["warnings"] != nil {
			t.Errorf("qayta ötkaziş: late bitta, ogohlantiriş yöq bölişi kerak: %s", raw)
		}
	})
}

// Qoida öçirilgan registrda tekşiruv ham yöq: `non_negative: false` va yoqilgan `unless` konstantasi.
func TestPastShortage_RuleOff(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		rule := func(nn string) fstest.MapFS {
			fs := errInfoFS()
			f := fs["registers/stock.yaml"]
			f.Data = []byte(strings.Replace(string(f.Data), "non_negative: true", "non_negative: "+nn, 1))
			fs["constants/base.yaml"] = &fstest.MapFile{Data: []byte("kind: constants\nconstants:\n  - {name: allow_negative, type: bool, default: false}\n")}
			return fs
		}
		run := func(e *pastEnv) int {
			t.Helper()
			un := e.item("Un")
			e.post("Receipt", "2026-03-10T15:00:00Z", un, "5")
			_, w := e.post("Sale", "2026-03-10T10:00:00Z", un, "4")
			return len(w)
		}
		if n := run(pastServer(t, pg, rule("false"))); n != 0 {
			t.Errorf("non_negative: false - %d ta ogohlantiriş", n)
		}
		e := pastServer(t, pg, rule("{unless: allow_negative}"))
		if n := run(e); n != 1 {
			t.Errorf("konstanta öçiq - %d ta ogohlantiriş, kutilgan 1", n)
		}
		e.call("PUT", "constants", map[string]any{"values": map[string]any{"allow_negative": true}, "version": 0}, 200)
		if n := run(e); n != 0 {
			t.Errorf("konstanta yoqiq - %d ta ogohlantiriş", n)
		}
	})
}

func TestPastShortage_Rights(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		const pw = "correct-horse-1"
		e := pastServer(t, pg, errInfoFS())
		un, sut, boshqa := e.item("Un"), e.item("Sut"), e.item("Boşqa")
		e.post("Receipt", "2026-03-10T15:00:00Z", un, "50", sut, "50")
		e.call("POST", "users", map[string]any{"name": "boss", "password": pw}, http.StatusCreated)
		admin := rbacLogin(t, e.base, "boss", pw)
		sale := func(role string, attrs map[string]string) ([]map[string]any, string) {
			t.Helper()
			e.token = admin
			id := e.mk("documents/Sale", e.body("2026-03-10T10:00:00Z", un, "1", sut, "1"))
			e.call("POST", "users", map[string]any{"name": "u" + role, "password": pw, "roles": []string{role}, "attrs": attrs}, http.StatusCreated)
			e.token = rbacLogin(t, e.base, "u"+role, pw)
			b := e.call("POST", "documents/Sale/"+id+"/post", map[string]any{}, 200)
			raw, _ := json.Marshal(b["warnings"])
			return warningsOf(t, b), string(raw)
		}
		for role, attrs := range map[string]map[string]string{"Blind": nil, "Rowed": {"item": boshqa}} {
			w, raw := sale(role, attrs)
			if len(w) != 1 || w[0]["restricted"] != true || w[0]["shortage"] != nil || w[0]["code"] != "past_shortage" {
				t.Errorf("%s: bitta yaşirin ogohlantiriş kutilgan: %s", role, raw)
			}
			for _, secret := range []string{"Stock", "quantity", un, sut, "missing"} {
				if strings.Contains(raw, secret) {
					t.Errorf("%s: %q oçilib qoldi: %s", role, secret, raw)
				}
			}
		}
		if w, raw := sale("Half", nil); len(w) != 2 || strings.Contains(raw, e.place) || !strings.Contains(raw, un) {
			t.Errorf("Half: joy nomi yaşirin, tovar körinişi kerak: %s", raw)
		}
	})
}

// Işlov (masalan bank köçirmasini yuklaş) yaratib ötkazgan hujjatlar ham.
func TestPastShortage_Processor(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		fs := errInfoFS()
		fs["processors/load.yaml"] = &fstest.MapFile{Data: []byte("kind: processor\nname: Load\nparams:\n  - {name: place, type: ref, ref: Catalog.Places}\n  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: at, type: string, length: 40}\n" +
			"script_inline: |\n  documents.Sale.add({header: {date: params.at, place: params.place, secret: \"x\"}, sections: {rows: [{item: params.item, quantity: \"2\"}]}, post: true})\n")}
		e := pastServer(t, pg, fs)
		un := e.item("Un")
		e.post("Receipt", "2026-03-10T15:00:00Z", un, "5")
		run := func(at string) map[string]any {
			t.Helper()
			res := e.call("POST", "processors/Load/run", map[string]any{"params": map[string]any{"place": e.place, "item": un, "at": at}}, 200)
			it := res["items"].([]any)[0].(map[string]any)
			if it["posted"] != true {
				t.Fatalf("işlov hujjati ötmadi: %v", it)
			}
			return it
		}
		if w := warningsOf(t, run("2026-03-10T10:00:00Z")); len(w) != 1 {
			t.Errorf("işlov: %v", w)
		} else {
			e.short("işlov", w[0], un, "2")
		}
		if w := warningsOf(t, run("2026-03-12T10:00:00Z")); len(w) != 0 {
			t.Errorf("işlov, qoldiq yetadi: %v", w)
		}
	})
}
