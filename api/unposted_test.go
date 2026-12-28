package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Ötkazilgan hujjat tahriri uzilib qolsa (aloqa uzildi, dastur majburan öçirildi) hujjat jimgina qoralamada qolmaydi (0.62).
// Avval bekor qiliş yozilib bölgan, yangi yoziş va eskisini tiklaş esa bekor bölgan sörov bilan yiqilardi: posted=false,
// navbatda ham, xabarda ham yöq.

func onRepostBases(t *testing.T, run func(t *testing.T, e *repostEnv)) {
	onRepostBasesWith(t, nil, run)
}

// onRepostBasesWith - edit bilan özgartirilgan sxemada.
func onRepostBasesWith(t *testing.T, edit func(fstest.MapFS), run func(t *testing.T, e *repostEnv)) {
	t.Run("SQLite", func(t *testing.T) {
		var srv *Server
		ts := testServerSQLiteReg(t, repostReg(t, edit), nil, func(s *Server) { srv = s })
		run(t, newRepostEnv(t, ts, srv))
	})
	t.Run("PostgreSQL", func(t *testing.T) {
		var srv *Server
		ts := testServerPostgresReg(t, repostReg(t, edit), nil, func(s *Server) { srv = s })
		run(t, newRepostEnv(t, ts, srv))
	})
}

// direct - sörov tarmoqsiz, öz konteksti bilan: test uni istalgan paytda uzadi. Işlov hodisasi runtime.Goexit bilan
// töxtatilsa (dastur öçirilgandek, undan keyingi heç bir qadam bajarilmaydi) javob böş qoladi.
func (e *repostEnv) direct(ctx context.Context, method, path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		e.t.Fatal(err)
	}
	req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(string(raw))).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr, req.Host = "127.0.0.1:1", "127.0.0.1:8080"
	rec, done := httptest.NewRecorder(), make(chan struct{})
	h := e.srv.Routes()
	go func() {
		defer close(done)
		h.ServeHTTP(rec, req)
	}()
	<-done
	return rec
}

// restart - dastur qayta işga tuşdi: öşa bazada yangi server, sörovlar hali qabul qilinmagan.
func (e *repostEnv) restart() {
	e.t.Helper()
	e.srv = NewServer(e.srv.reg(), e.srv.Store)
	e.ts = httptest.NewServer(e.srv.Routes())
	e.t.Cleanup(e.ts.Close)
	e.srv.RestoreUnposted(e.t.Context(), e.t.Logf)
}

func (e *repostEnv) amount(name, id string) string {
	e.t.Helper()
	h := e.get(name, id)
	return fmt.Sprintf("posted=%v amount=%v", h["posted"], h["amount"])
}

func (e *repostEnv) want(name, id, want string) {
	e.t.Helper()
	if got := e.amount(name, id); got != want {
		e.t.Errorf("%s: %s, kutilgan %s", name, got, want)
	}
}

func (e *repostEnv) cash() string {
	e.t.Helper()
	resp, rows := doJSONArray(e.t, "GET", e.ts.URL+"/api/v1/registers/Cash/balances", nil)
	if resp.StatusCode != 200 {
		e.t.Fatalf("qoldiq: %d", resp.StatusCode)
	}
	if len(rows) == 0 {
		return "0"
	}
	return fmt.Sprint(rows[0]["resources"].(map[string]any)["amount"])
}

// status - GET /repost: ötkazilmagan hujjatlar soni va sabablari (kod, hujjat).
func (e *repostEnv) status() (pending int, failed []string) {
	e.t.Helper()
	code, b := e.call("GET", "repost", nil)
	if code != 200 {
		e.t.Fatalf("holat: %d %v", code, b)
	}
	if last, ok := b["last"].(map[string]any); ok {
		for _, f := range last["failed_list"].([]any) {
			f := f.(map[string]any)
			failed = append(failed, fmt.Sprintf("%v %v", f["code"], f["id"]))
		}
	}
	return int(b["pending"].(float64)), failed
}

// leftovers - bazada qolgan "vaqtinça bekor qilingan" yozuvlari.
func (e *repostEnv) leftovers() (out []string) {
	e.t.Helper()
	all, err := e.srv.Store.(storage.SettingsLister).AllSettings(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	for k, v := range all {
		if strings.HasPrefix(k, "unposted/") {
			out = append(out, k+"="+v)
		}
	}
	return out
}

func (e *repostEnv) clean(what string) {
	e.t.Helper()
	if left := e.leftovers(); len(left) > 0 {
		e.t.Errorf("%s: yozuv qolib ketgan: %v", what, left)
	}
}

func TestEditInterrupted(t *testing.T) {
	const jan2, jan5 = "2026-01-02T09:00:00Z", "2026-01-05T09:00:00Z"
	edit := func(v string) map[string]any { return map[string]any{"header": map[string]any{"amount": v}} }
	bg := context.Background()

	t.Run("aloqa uzildi", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			e.doc("CashIn", "10", jan2, true)
			out := e.doc("CashOut", "4", jan5, true)
			ctx, cancel := context.WithCancel(bg)
			e.srv.editPause = cancel
			e.direct(ctx, "POST", "documents/CashOut/"+out+"/repost", edit("6"))
			if ctx.Err() == nil {
				t.Fatal("tahrir boşlanmadi")
			}
			e.srv.editPause = nil
			e.want("CashOut", out, "posted=true amount=6.00")
			if c := e.cash(); c != "4.00" {
				t.Errorf("qoldiq %s, kutilgan 4.00", c)
			}
			e.clean("tahrir tugagaç")
		})
	})

	t.Run("dastur xatosi", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			e.doc("CashIn", "10", jan2, true)
			out := e.doc("CashOut", "4", jan5, true)
			e.srv.editWritten = func() { panic("sinov") }
			if code, b := e.call("POST", "documents/CashOut/"+out+"/repost", edit("6")); code != http.StatusInternalServerError {
				t.Errorf("javob: %d %v", code, b)
			}
			e.want("CashOut", out, "posted=true amount=4.00")
			e.clean("xatodan keyin")
		})
	})

	// Dastur öçirildi: bekor qilingaç va yangi mazmun yozilgaç, ötkazilişdan oldin.
	for name, hook := range map[string]func(*Server) *func(){
		"öçirildi, bekor qilingaç": func(s *Server) *func() { return &s.editPause },
		"öçirildi, yozilgaç":       func(s *Server) *func() { return &s.editWritten },
	} {
		t.Run(name, func(t *testing.T) {
			onRepostBases(t, func(t *testing.T, e *repostEnv) {
				e.doc("CashIn", "10", jan2, true)
				out := e.doc("CashOut", "4", jan5, true)
				*hook(e.srv) = runtime.Goexit
				path := "documents/CashOut/" + out
				e.direct(bg, "POST", path+"/repost", map[string]any{"header": map[string]any{"amount": "6", "date": "2026-01-07T09:00:00Z"}})
				if n := len(e.leftovers()); n != 1 {
					t.Errorf("yozuvlar soni %d, kutilgan 1", n)
				}
				e.restart()
				e.want("CashOut", out, "posted=true amount=4.00")
				if d := e.get("CashOut", out)["date"]; d != jan5 {
					t.Errorf("sana %v, kutilgan %s", d, jan5)
				}
				if c := e.cash(); c != "6.00" {
					t.Errorf("qoldiq %s, kutilgan 6.00", c)
				}
				e.clean("tiklangaç")
				// Ataylab bekor qilingan hujjat keyingi işga tuşişda qayta ötkazilmaydi.
				if code, b := e.call("POST", path+"/unpost", nil); code != http.StatusNoContent {
					t.Fatalf("bekor qiliş: %d %v", code, b)
				}
				e.restart()
				e.want("CashOut", out, "posted=false amount=4.00")
			})
		})
	}

	// Tiklab bölmasa hujjat yöqolmaydi: qayta ötkaziş navbatida, sababi bilan.
	t.Run("tiklab bölmadi", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			e.doc("CashIn", "10", jan2, true)
			out := e.doc("CashOut", "4", jan5, true)
			e.srv.editPause = runtime.Goexit
			e.direct(bg, "POST", "documents/CashOut/"+out+"/repost", edit("6"))
			e.srv.editPause = nil
			e.doc("CashOut", "8", jan5, true) // boşqa çiqim qoldiqni işlatib qöydi
			e.restart()
			e.queued(out, "4.00")
		})
	})
	t.Run("tahrir ham, tiklaş ham rad etildi", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			e.doc("CashIn", "10", jan2, true)
			out := e.doc("CashOut", "4", jan5, true)
			other := e.doc("CashOut", "8", jan5, false)
			e.srv.editPause = func() {
				if code, b := e.call("POST", "documents/CashOut/"+other+"/post", map[string]any{}); code != 200 {
					t.Errorf("oradagi hujjat: %d %v", code, b)
				}
			}
			code, b := e.call("POST", "documents/CashOut/"+out+"/repost", edit("6"))
			e.srv.editPause = nil
			if info, _ := b["info"].(map[string]any); code != http.StatusUnprocessableEntity || info["unposted"] != true {
				t.Errorf("javob: %d %v", code, b)
			}
			e.queued(out, "4.00")
		})
	})
}

// queued - hujjat eski mazmuni bilan navbatda körinadi; sababi tuzatilgaç «Davom etiş» uni ötkazadi.
func (e *repostEnv) queued(id, amount string) {
	e.t.Helper()
	e.want("CashOut", id, "posted=false amount="+amount)
	if n, failed := e.status(); n != 1 || len(failed) != 1 || failed[0] != "insufficient_stock "+id {
		e.t.Errorf("navbat: %d %v", n, failed)
	}
	e.clean("navbatga tuşgaç")
	e.doc("CashIn", "5", "2026-01-03T09:00:00Z", true)
	if code, b := e.call("POST", "repost", map[string]any{"continue": true}); code != 200 || b["done"] != true {
		e.t.Fatalf("davom etiş: %d %v", code, b)
	}
	e.want("CashOut", id, "posted=true amount="+amount)
	if n, failed := e.status(); n != 0 || len(failed) != 0 {
		e.t.Errorf("tugagaç navbat: %d %v", n, failed)
	}
}

// Kelişuvli hujjat: uzilgan tahrirdan keyin ötkazilgan mazmuni kelişuvsiz qaytadi, navbatga tuşib özgartirilgani esa
// kelişuvsiz ötmaydi.
func TestEditInterrupted_Approval(t *testing.T) {
	for name, start := range map[string]func(*testing.T, func(*Server)) *httptest.Server{
		"SQLite": func(t *testing.T, mod func(*Server)) *httptest.Server {
			return testServerSQLiteReg(t, boundReg(t), nil, mod)
		},
		"PostgreSQL": func(t *testing.T, mod func(*Server)) *httptest.Server {
			return testServerPostgresReg(t, boundReg(t), nil, mod)
		},
	} {
		t.Run(name, func(t *testing.T) {
			var srv *Server
			ts := start(t, func(s *Server) { srv = s })
			b := boundEnv{t: t, base: ts.URL}
			kill := func(hook *func()) string {
				id := b.mk("5")
				b.approve(id)
				b.ok("POST", id, "/post", map[string]any{})
				*hook = runtime.Goexit
				(&repostEnv{t: t, srv: srv}).direct(context.Background(), "POST", "documents/Purchase/"+id+"/repost", map[string]any{"header": map[string]any{"title": "x"}})
				*hook = nil
				return id
			}
			one, two := kill(&srv.editPause), kill(&srv.editWritten)
			next := NewServer(srv.reg(), srv.Store)
			next.RestoreUnposted(t.Context(), t.Logf)
			for _, id := range []string{one, two} {
				if h := b.header(id); h["posted"] != true || h["amount"] != "5.00" {
					t.Errorf("tiklangan hujjat: %v", h)
				}
			}

			// Davr yopilgan: hujjat navbatga tuşadi, keyin mazmuni özgartiriladi.
			id := kill(&srv.editPause)
			set := func(day string) {
				if err := srv.Store.(storage.SettingsStore).SetSetting(context.Background(), storage.SettingLockDate, day); err != nil {
					t.Fatal(err)
				}
			}
			set("2026-12-31")
			next.RestoreUnposted(t.Context(), t.Logf)
			set("")
			if h := b.header(id); h["posted"] != false {
				t.Fatalf("yopiq davrga ötib ketdi: %v", h)
			}
			b.ok("PUT", id, "", map[string]any{"header": map[string]any{"amount": "900"}})
			code, res := rbacCall(t, "POST", ts.URL+"/api/v1/repost", "", map[string]any{"continue": true})
			if failed, _ := res["failed"].(map[string]any); code != 200 || res["done"] != false || failed["code"] == nil || !strings.HasPrefix(fmt.Sprint(failed["code"]), "approval_") {
				t.Errorf("davom etiş: %d %v", code, res)
			}
			if h := b.header(id); h["posted"] != false {
				t.Errorf("özgargan mazmun kelişuvsiz ötdi: %v", h)
			}
		})
	}
}

// flakyStore - baza bir muddat javob bermaydi (PostgreSQL qayta işga tuşdi): tranzaksiya oçilmaydi.
type flakyStore struct {
	storage.Engine
	storage.SettingsStore
	down func() bool
}

func (f *flakyStore) BeginTx(ctx context.Context) (storage.Tx, error) {
	if f.down() {
		return nil, storage.ErrDriver
	}
	return f.Engine.BeginTx(ctx)
}

// Baza tahrir ortasida uzildi: dastur işlayveradi va baza qaytgaç hujjatni özi tiklaydi, qayta işga tuşiriş kerak emas.
func TestEditInterrupted_DatabaseDown(t *testing.T) {
	onRepostBases(t, func(t *testing.T, e *repostEnv) {
		e.doc("CashIn", "10", "2026-01-02T09:00:00Z", true)
		out := e.doc("CashOut", "4", "2026-01-05T09:00:00Z", true)
		var until time.Time
		real := e.srv.Store
		e.srv.Store = &flakyStore{Engine: real, SettingsStore: real.(storage.SettingsStore), down: func() bool { return time.Now().Before(until) }}
		e.srv.editPause = func() { until = time.Now().Add(300 * time.Millisecond) }
		code, b := e.call("POST", "documents/CashOut/"+out+"/repost", map[string]any{"header": map[string]any{"amount": "6"}})
		if code < 500 {
			t.Errorf("javob: %d %v", code, b)
		}
		e.want("CashOut", out, "posted=true amount=4.00") // öqiş tiklaniş tugaşini kutadi (docgate.go)
		if n, failed := e.status(); n != 0 || len(failed) != 0 {
			t.Errorf("navbat: %d %v", n, failed)
		}
	})
}

// Hamma turdagi maydon va tabel qatorlari yozuvdan özgarişsiz qaytadi: matn, son, sana, havola, xususiyat, böş qiymat.
func TestEditInterrupted_AllTypes(t *testing.T) {
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml":                  file("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"),
		"charts_of_characteristics/props.yaml": file("kind: chart_of_characteristics\nname: Props\ncharacteristics:\n  - {name: weight, type: decimal, precision: 10, scale: 3}\n  - {name: color, type: string, length: 20}\n"),
		"documents/full.yaml": file(`kind: document
name: Full
header:
  - {name: title, type: string, length: 50}
  - {name: note, type: string, length: 50, optional: true}
  - {name: totalAmount, type: decimal, precision: 15, scale: 2}
  - {name: count, type: int, optional: true}
  - {name: urgent, type: bool}
  - {name: due, type: timestamp, optional: true}
  - {name: item, type: ref, ref: Catalog.Items, optional: true}
  - {name: kind, type: enum, values: [a, b], optional: true}
  - {name: props, type: ref, ref: ChartOfCharacteristics.Props}
tabular_sections:
  rows:
    - {name: item, type: ref, ref: Catalog.Items, optional: true}
    - {name: qty, type: decimal, precision: 15, scale: 3}
    - {name: lineNote, type: string, length: 50, optional: true}
  extra:
    - {name: text, type: string, length: 50}
script_inline: |
  x := 1
`),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	run := func(t *testing.T, e *repostEnv) {
		id := e.create("documents/Full", map[string]any{
			"header": map[string]any{"date": "2026-01-05T09:00:00.123456Z", "title": "Qoğoz \"A4\"", "totalAmount": "12345678901.50", "count": 7, "urgent": true, "due": "2026-02-28T20:00:00.5Z",
				"item": e.item, "kind": "a", "props": map[string]any{"color": "oq", "weight": "1.5"}},
			"sections": map[string]any{"rows": []map[string]any{{"item": e.item, "qty": "2.5"}, {"qty": "1", "lineNote": "ikkinçi"}}, "extra": []map[string]any{{"text": "x"}}},
		})
		path := "documents/Full/" + id
		if code, b := e.call("POST", path+"/post", map[string]any{}); code != 200 {
			t.Fatalf("ötkaziş: %d %v", code, b)
		}
		state := func() string {
			_, b := e.call("GET", path, nil)
			h := b["header"].(map[string]any)
			delete(h, "version")
			delete(h, "updated_at")
			out, _ := json.Marshal(map[string]any{"h": h, "s": b["sections"]})
			return string(out)
		}
		before := state()
		e.srv.editWritten = runtime.Goexit
		e.direct(context.Background(), "POST", path+"/repost", map[string]any{
			"header":   map[string]any{"date": "2026-03-01T09:00:00Z", "title": "yangi", "note": "yangi", "totalAmount": "1", "count": nil, "urgent": false, "due": nil, "item": nil, "kind": "b", "props": map[string]any{"color": "qora"}},
			"sections": map[string]any{"rows": []map[string]any{{"qty": "9"}}, "extra": []map[string]any{}},
		})
		if state() == before {
			t.Fatal("yangi mazmun yozilmagan - test özi tekşirmayapti")
		}
		e.restart()
		if after := state(); after != before {
			t.Errorf("mazmun özgardi:\n%s\n%s", before, after)
		}
	}
	t.Run("SQLite", func(t *testing.T) {
		var srv *Server
		ts := testServerSQLiteReg(t, reg, nil, func(s *Server) { srv = s })
		run(t, newRepostEnv(t, ts, srv))
	})
	t.Run("PostgreSQL", func(t *testing.T) {
		var srv *Server
		ts := testServerPostgresReg(t, reg, nil, func(s *Server) { srv = s })
		run(t, newRepostEnv(t, ts, srv))
	})
}
