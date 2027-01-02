package api

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Oy yopilayotganda hujjatsiz yozilgan maʼlumot (O49): skript uni query.run bilan öqib bölgan, davr esa eski jam bilan yopiladi.
// Yopiliş ularning izini ham solişturadi (posting/closecheck.go).
func TestClosing_UndocumentedWriteMeanwhile(t *testing.T) {
	for _, tc := range []struct {
		name, query, table, col string
		write                   func(e *mapEnv)
	}{
		{"qölda yozilgan davriy registr", "SELECT m.v AS s FROM InfoRegister.Rate AS m", postgres.InfoRegisterTable("Rate"), "v", func(e *mapEnv) {
			if c, r := e.call("POST", "info-registers/Rate", map[string]any{"k": "a", "v": "5", "period": "2026-01-10T00:00:00Z"}); c != 201 {
				e.t.Errorf("yoziş: %d %v", c, r)
			}
		}},
		{"mapping natijasi", "SELECT m.amount AS s FROM Ledger.JournalIFRS AS m", postgres.LedgerTable("JournalIFRS"), "amount", func(e *mapEnv) { e.materialize() }},
	} {
		for _, b := range rvBackends() {
			t.Run(tc.name+", "+b.name, func(t *testing.T) {
				e := undocumentedEnv(t, b, tc.query)
				e.expense("9410", "10.00")
				id := e.create("documents/Close", closeBody("2026-01-31T10:00:00Z", "a"))
				e.fire("begin", func() { e.h.at = nil; tc.write(e) }, func() { e.ok("POST", "documents/Close/"+id+"/post", map[string]any{}) })
				sum := func(table, col string) string {
					recs, err := e.h.Engine.Find(t.Context(), storage.Query{Table: table})
					if err != nil {
						t.Fatal(err)
					}
					s := rvD("0")
					for _, r := range recs {
						s = s.Add(rvD(fmt.Sprint(r.Fields[col])))
					}
					return s.String()
				}
				e.is("yopilgan jam", sum(postgres.InfoRegisterTable("Closed"), "v"), sum(tc.table, tc.col))
			})
		}
	}
}

// Yoziş boşlangaç (sana tekşirilgan) oy yopildi: qator yopilgan davrga tuşmaydi. Keyingi oyga yoziş esa ötadi.
func TestClosing_RegisterWriteMeanwhile(t *testing.T) {
	const q = "SELECT m.v AS s FROM InfoRegister.Rate AS m"
	row := func(period string) map[string]any { return map[string]any{"k": "a", "v": "5", "period": period} }
	for name, write := range map[string]func(e *mapEnv, period string) (int, map[string]any){
		"qölda": func(e *mapEnv, period string) (int, map[string]any) {
			return e.call("POST", "info-registers/Rate", row(period))
		},
		"import": func(e *mapEnv, period string) (int, map[string]any) {
			return e.call("POST", "info-registers/Rate/import", map[string]any{"rows": []any{row("2026-03-01T00:00:00Z"), row(period)}})
		},
	} {
		for _, b := range rvBackends() {
			t.Run(name+", "+b.name, func(t *testing.T) {
				e := undocumentedEnv(t, b, q)
				id := e.create("documents/Close", closeBody("2026-01-31T10:00:00Z", "a"))
				e.fire("begin", func() { e.h.at = nil; e.ok("POST", "documents/Close/"+id+"/post", map[string]any{}) }, func() {
					if c, r := write(e, "2026-01-10T00:00:00Z"); c != 409 || r["code"] != "period_locked" {
						t.Errorf("yopilgan oyga yozildi: %d %v", c, r)
					}
				})
				if recs, err := e.h.Engine.Find(t.Context(), storage.Query{Table: postgres.InfoRegisterTable("Rate")}); err != nil || len(recs) != 0 {
					t.Errorf("registrda %d qator, %v", len(recs), err)
				}
				if c, r := write(e, "2026-02-01T00:00:00Z"); c >= 300 {
					t.Errorf("oçiq oy: %d %v", c, r)
				}
			})
		}
	}
}

// Yopiliş sozlamalar qulfini olib, izni solişturayotganda boşlangan yoziş kutadi va yopilgan oyga tuşmaydi.
func TestClosing_RegisterWriteWaitsForLock(t *testing.T) {
	pgOnly(t) // SQLite'da yozuvçi bitta: yoziş yopilişning butun tranzaksiyasini kutadi
	e := undocumentedEnv(t, rvBackends()[1], "SELECT m.v AS s FROM InfoRegister.Rate AS m")
	id := e.create("documents/Close", closeBody("2026-01-31T10:00:00Z", "a"))
	var write chan timed
	e.fire("settings", func() {
		write = e.timed("POST", "info-registers/Rate", map[string]any{"k": "a", "v": "5", "period": "2026-01-10T00:00:00Z"})
		select {
		case a := <-write:
			t.Errorf("yoziş qulfni kutmadi: %d %v", a.code, a.body)
			write <- a
		case <-time.After(500 * time.Millisecond):
		}
	}, func() {
		e.ok("POST", "documents/Close/"+id+"/post", map[string]any{})
		if write != nil { // yoziş ham h.at ni öqiydi: fire uni faqat yoziş tugagaç tozalasin
			a := <-write
			write <- a
		}
	})
	if a := <-write; a.code != 409 || a.body["code"] != "period_locked" {
		t.Errorf("yopilgan oyga yozildi: %d %v", a.code, a.body)
	}
}

// Keyingi oyga yozilgani va davrsiz registr yopilişni qayta boşlatmaydi: band bazada u tugamay qolmasin.
func TestClosing_UndocumentedOutsidePeriod(t *testing.T) {
	for name, write := range map[string]func(e *mapEnv){
		"keyingi oy": func(e *mapEnv) {
			e.ok("POST", "info-registers/Rate", map[string]any{"k": "a", "v": "5", "period": "2026-02-01T00:00:00Z"})
		},
		"davrsiz": func(e *mapEnv) { e.ok("POST", "info-registers/Plain", map[string]any{"k": "a", "v": "5"}) },
	} {
		for _, b := range rvBackends() {
			t.Run(name+", "+b.name, func(t *testing.T) {
				e := undocumentedEnv(t, b, "SELECT m.v AS s FROM InfoRegister.Rate AS m")
				id := e.create("documents/Close", closeBody("2026-01-31T10:00:00Z", "a"))
				e.fire("begin", func() { e.h.at = nil; write(e) }, func() {
					if r := e.ok("POST", "documents/Close/"+id+"/post", map[string]any{}); r["attempts"] != float64(1) {
						t.Errorf("urinişlar: %v", r["attempts"])
					}
				})
			})
		}
	}
}

func undocumentedEnv(t *testing.T, b rvBackend, query string) *mapEnv {
	t.Helper()
	var srv *Server
	h := &stepStore{}
	ts := b.open(t, undocumentedReg(t, query), func(s *Server) { srv = s; h.wrap(s) })
	e := &mapEnv{repostEnv: &repostEnv{t: t, ts: ts, srv: srv}, h: h, acc: map[string]string{}}
	e.supplier = demoCounterparty(t, ts, "K")
	_, accs := doJSONArray(t, "GET", ts.URL+"/api/v1/charts/Main", nil)
	for _, a := range accs {
		e.acc[a["code"].(string)] = a["id"].(string)
	}
	return e
}

// undocumentedReg - demo sxema va oyni yopib, query jamini Closed registriga yozadigan hujjat.
func undocumentedReg(t *testing.T, query string) *metadata.SchemaRegistry {
	files, root := fstest.MapFS{}, os.DirFS(filepath.Join("..", "cmd", "irmoqdemo", "schema"))
	if err := fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(root, p)
		files[p] = &fstest.MapFile{Data: b}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	const dims = "dimensions:\n  - {name: k, type: string, length: 10}\nfields:\n  - {name: v, type: decimal, precision: 15, scale: 2}\n"
	files["information_registers/rate.yaml"] = rvFile("kind: information_register\nname: Rate\nperiodic: true\n" + dims)
	files["information_registers/plain.yaml"] = rvFile("kind: information_register\nname: Plain\nperiodic: false\n" + dims)
	files["information_registers/closed.yaml"] = rvFile("kind: information_register\nname: Closed\nperiodic: false\nrecorder: true\n" + dims)
	files["documents/close.yaml"] = rvFile("kind: document\nname: Close\ncloses_period: true\nheader:\n  - {name: key, type: string, length: 10}\npost_info_registers: [Closed]\n" +
		"script_inline: |\n  s := decimal(\"0\")\n  for r in query.run(\"" + query + "\", {}) { s += r.s }\n  records.Closed.add({k: header.key, v: s})\n")
	return rvLoad(t, files)
}
