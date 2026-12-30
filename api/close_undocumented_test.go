package api

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Oy yopilayotganda hujjatsiz yozilgan maʼlumot (O49): skript uni query.run bilan öqib bölgan, davr esa eski jam bilan yopiladi.
// Yopiliş faqat hujjatlar izini solişturadi (posting/closecheck.go).
func TestClosing_UndocumentedWriteMeanwhile(t *testing.T) {
	t.Skip("O49 hali tuzatilmagan: tuzatilgaç şu qator olinadi")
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
				var srv *Server
				h := &stepStore{}
				ts := b.open(t, undocumentedReg(t, tc.query), func(s *Server) { srv = s; h.wrap(s) })
				e := &mapEnv{repostEnv: &repostEnv{t: t, ts: ts, srv: srv}, h: h, acc: map[string]string{}}
				e.supplier = demoCounterparty(t, ts, "K")
				_, accs := doJSONArray(t, "GET", ts.URL+"/api/v1/charts/Main", nil)
				for _, a := range accs {
					e.acc[a["code"].(string)] = a["id"].(string)
				}
				e.expense("9410", "10.00")
				id := e.create("documents/Close", closeBody("2026-01-31T10:00:00Z", "a"))
				e.fire("begin", func() { h.at = nil; tc.write(e) }, func() { e.ok("POST", "documents/Close/"+id+"/post", map[string]any{}) })
				sum := func(table, col string) string {
					recs, err := h.Engine.Find(t.Context(), storage.Query{Table: table})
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
	files["information_registers/closed.yaml"] = rvFile("kind: information_register\nname: Closed\nperiodic: false\nrecorder: true\n" + dims)
	files["documents/close.yaml"] = rvFile("kind: document\nname: Close\ncloses_period: true\nheader:\n  - {name: key, type: string, length: 10}\npost_info_registers: [Closed]\n" +
		"script_inline: |\n  s := decimal(\"0\")\n  for r in query.run(\"" + query + "\", {}) { s += r.s }\n  records.Closed.add({k: header.key, v: s})\n")
	return rvLoad(t, files)
}
