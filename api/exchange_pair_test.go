package api

import (
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// onExchangeBases - ikki baza: markaz (SQLite) va qabul qiluvçi filial (SQLite, keyin PostgreSQL). Kassa hujjatlari almaşiladi.
func onExchangeBases(t *testing.T, run func(t *testing.T, hq, br *repostEnv)) {
	for name, start := range map[string]func(*testing.T, *metadata.SchemaRegistry, func(*Server)) *httptest.Server{
		"SQLite": func(t *testing.T, reg *metadata.SchemaRegistry, mod func(*Server)) *httptest.Server {
			return testServerSQLiteReg(t, reg, nil, mod)
		},
		"PostgreSQL": func(t *testing.T, reg *metadata.SchemaRegistry, mod func(*Server)) *httptest.Server {
			return testServerPostgresReg(t, reg, nil, mod)
		},
	} {
		t.Run(name, func(t *testing.T) {
			reg := repostReg(t, func(fs fstest.MapFS) {
				fs["exchange/branches.yaml"] = &fstest.MapFile{Data: []byte("kind: exchange_plan\nname: Branches\ncontent: [Document.CashIn, Document.CashOut]\n")}
			})
			hq, br := &repostEnv{t: t}, &repostEnv{t: t}
			hq.ts = testServerSQLiteReg(t, reg, nil, func(s *Server) { hq.srv = s })
			br.ts = start(t, reg, func(s *Server) { br.srv = s })
			hq.ok("PUT", "exchange/Branches/self", map[string]any{"code": "HQ", "title": "Markaz"})
			br.ok("PUT", "exchange/Branches/self", map[string]any{"code": "B1", "title": "Filial"})
			hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"title": "Filial"})
			br.ok("PUT", "exchange/Branches/nodes/HQ", map[string]any{"title": "Markaz"})
			run(t, hq, br)
		})
	}
}

func (e *repostEnv) ok(method, path string, body any) map[string]any {
	e.t.Helper()
	code, b := e.call(method, path, body)
	if code >= 300 {
		e.t.Fatalf("%s %s: %d %v", method, path, code, b)
	}
	return b
}

// send - from bazasining xabarini to qabul qiladi (fayl orqali almaşuv). Natija: import javobi.
func send(from, to *repostEnv) map[string]any {
	from.t.Helper()
	code := map[bool][2]string{true: {"HQ", "B1"}, false: {"B1", "HQ"}}[from.node() == "HQ"]
	msg := from.ok("GET", "exchange/Branches/nodes/"+code[1]+"/export", nil)
	return to.ok("POST", "exchange/Branches/nodes/"+code[0]+"/import", msg)
}

// node - bazaning almaşuvdagi kodi.
func (e *repostEnv) node() string {
	e.t.Helper()
	self, err := e.srv.exchangeSelf(e.t.Context(), "Branches")
	if err != nil {
		e.t.Fatal(err)
	}
	return self.Code
}
