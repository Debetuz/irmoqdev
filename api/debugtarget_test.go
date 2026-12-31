package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
)

func debugFS() fstest.MapFS {
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	return fstest.MapFS{
		"modules/calc.tengo": file("base := import(\"base\")\r\nexport {\r\n  sum: func(rows) {\r\n    total := base.zero()\r\n    for r in rows {\r\n      total += r.qty_num\r\n    }\r\n    return total\r\n  },\r\n  code: func(title) { return \"C-\" + title }\r\n}\r\n"),
		"modules/base.tengo": file("zero := func() {\n  return 0\n}\nexport {zero: zero}\n"),
		"catalogs/clients.yaml": file(`kind: catalog
name: Clients
attributes:
  - {name: title, type: string, length: 50}
  - {name: code, type: string, length: 20, optional: true}
  - {name: credit, type: decimal, precision: 15, scale: 2, optional: true}
  - {name: vip, type: bool}
before_write: |
  calc := import("calc")
  if object.title == "yomon" {
    why := "nom " + object.title
    reject(why)
  }
  if object.code == "" { set({code: calc.code(object.title)}) }
  user_message((is_new ? "yangi " : "eski ") + id + string(object.vip))
before_delete: |
  if object.vip { reject("vip: " + object.title) }
`),
		"registers/turn.yaml": file("kind: register\nname: Turn\ntype: turnover\ndimensions:\n  - {name: client, type: ref, ref: Catalog.Clients}\nresources:\n  - {name: qty, type: decimal, precision: 15, scale: 2}\n"),
		"documents/deal.yaml": file(`kind: document
name: Deal
header:
  - {name: client, type: ref, ref: Catalog.Clients}
  - {name: note, type: string, length: 40, optional: true}
  - {name: urgent, type: bool}
tabular_sections:
  rows:
    - {name: qty, type: decimal, precision: 15, scale: 2}
    - {name: qty_num, type: int}
numbering: {prefix: "D-", length: 6}
post_registers: [Turn]
script_inline: |
  calc := import("calc")
  n := calc.sum(rows)
  if n > 0 {
    movements.Turn.add({client: header.client, qty: decimal(n), movement_kind: "receipt"})
  }
before_write: |
  set({note: object.note + "+" + string(len(rows)) + (is_new ? "n" : "e")})
post_question: |
  if len(rows) > 1 { ask("Köp qator: " + object.note) }
before_delete: |
  user_message("delete " + object.number)
before_unpost: |
  reject("unpost " + object.number + string(object.posted))
on_open: |
  if is_new { set_header({note: user + "|" + header.note + "|" + header.date}) } else { user_message(id + string(header.urgent)) }
on_change:
  client: |
    set_header({note: "mijoz " + string(len(header.client))})
  rows.qty: |
    set_row({qty_num: 7})
    user_message(row.qty + "/" + row.qty_num + "/" + string(len(section_rows("rows"))))
form_commands:
  - name: fill
    script: |
      add_row("rows", {qty: decimal("1"), qty_num: 1})
  - name: loop
    script: |
      for true { }
  - name: busy
    script: |
      i := 0
      for {
        i++
      }
  - name: tick
    every: 1m
    script: |
      stop_timer()
  - name: pair
    script: |
      f := func(x) {
        return x + 1
      }
      n := f(1) + f(2); m := n
      n = m
`),
		"modules/spin.tengo": file("i := 0\nfor {\n  i++\n}\nexport {i: i}\n"),
		"documents/pure.yaml": file("kind: document\nname: Pure\nheader:\n  - {name: client, type: ref, ref: Catalog.Clients, optional: true}\nform_commands:\n" +
			"  - name: spin\n    script: |\n      s := import(\"spin\")\n"),
		"document_extensions/pure_ext.yaml": file("kind: document_extension\nname: PureExt\nextends: Pure\npost_registers: [Turn]\nscript_inline: |\n" +
			"  c := header.client\n  movements.Turn.add({client: c, qty: decimal(\"4\"), movement_kind: \"receipt\"})\n"),
		"document_extensions/extra.yaml": file("kind: document_extension\nname: Extra\nextends: Deal\npost_registers: [Turn]\nscript_inline: |\n  calc := import(\"calc\")\n  movements.Turn.add({client: header.client, qty: decimal(calc.sum(rows)), movement_kind: \"receipt\"})\n"),
	}
}

type debugEnv struct{ eventsEnv }

func (e debugEnv) start(body map[string]any) (string, map[string]any) {
	e.t.Helper()
	b, _ := e.ok("start", http.MethodPost, "configurator/debug", body)
	sid := b["id"].(string)
	return sid, e.wait(sid, 0)
}

// wait - skript töxtagunça yoki tugagunça.
func (e debugEnv) wait(sid string, since int) map[string]any {
	e.t.Helper()
	st := waitDebug(e.t, e.ts, sid, since)
	for st["status"] == "running" {
		st = waitDebug(e.t, e.ts, sid, ver(st))
	}
	return st
}

func (e debugEnv) cmd(sid, op string, st map[string]any) map[string]any {
	e.t.Helper()
	e.ok(op, http.MethodPost, "configurator/debug/"+sid+"/command", map[string]any{"op": op})
	return e.wait(sid, ver(st))
}

// pauseAt - «Pauza», skript want joyiga yetgunça. Pauza skript boşlanmasdan ham yetib borişi mumkin: u holda birinçi qatorda
// töxtaydi, bu ham töğri.
func (e debugEnv) pauseAt(sid string, st map[string]any, want string) map[string]any {
	e.t.Helper()
	for range 50 {
		if st = e.cmd(sid, "pause", st); st["status"] != "paused" || debugAt(st) == want {
			break
		}
		e.ok("continue", http.MethodPost, "configurator/debug/"+sid+"/command", map[string]any{"op": "continue"})
	}
	return st
}

func (e debugEnv) expect(what string, st map[string]any, want string) {
	e.t.Helper()
	if got := debugAt(st); got != want {
		e.t.Fatalf("%s: %s, kutilgan %s\n%v", what, got, want, st)
	}
}

// debugAt - holat, joy va çaqiruvlar steki: "paused module:calc:3 < :1".
func debugAt(st map[string]any) string {
	got := fmt.Sprint(st["status"])
	if st["line"] != nil {
		got += fmt.Sprintf(" %v:%v", st["file"], st["line"])
		for _, c := range st["stack"].([]any)[1:] {
			c := c.(map[string]any)
			got += fmt.Sprintf(" < %v:%v", c["file"], c["line"])
		}
	}
	return got
}

func (e debugEnv) run(body map[string]any) (map[string]any, string) {
	e.t.Helper()
	_, st := e.start(body)
	res, _ := st["result"].(map[string]any)
	return res, fmt.Sprint(st["status"], " ", st["error"])
}

func onDebugServers(t *testing.T, run func(e debugEnv, client, deal string)) {
	onDebugServersWith(t, func(e debugEnv, _ *Server, client, deal string) { run(e, client, deal) })
}

func onDebugServersWith(t *testing.T, run func(e debugEnv, srv *Server, client, deal string)) {
	onServers(t, debugFS(), false, func(t *testing.T, ts *httptest.Server, srv *Server) {
		e := debugEnv{eventsEnv{t, ts}}
		c, _ := e.ok("mijoz", http.MethodPost, "catalogs/Clients", map[string]any{"title": "Ali", "vip": true})
		d, _ := e.ok("hujjat", http.MethodPost, "documents/Deal", map[string]any{
			"header":   map[string]any{"client": c["id"], "urgent": true},
			"sections": map[string]any{"rows": []map[string]any{{"qty": "1.5", "qty_num": 2}, {"qty": "2", "qty_num": 3}}},
		})
		run(e, srv, c["id"].(string), d["id"].(string))
	})
}

func TestDebugTarget_Source(t *testing.T) {
	onDebugServers(t, func(e debugEnv, client, deal string) {
		list := func(path string) string {
			b, _ := e.ok(path, http.MethodGet, "configurator/debug/source?"+path, nil)
			var out []string
			for _, x := range b["scripts"].([]any) {
				x := x.(map[string]any)
				out = append(out, fmt.Sprint(x["name"], map[bool]string{true: "*"}[x["input"] == true]))
			}
			s := strings.Join(out, " ") + " |" + b["script"].(string)
			for _, f := range b["files"].([]any) {
				f := f.(map[string]any)
				s += fmt.Sprintf(" [%v]%v", f["name"], f["lines"])
			}
			return s
		}
		for path, want := range map[string]string{
			"kind=document&name=Deal": "posting before_write* post_question before_delete before_unpost on_open* on_change:client* on_change:rows.qty* command:fill* command:loop* command:busy* command:tick* command:pair* |posting" +
				" [][1 2 3 4] [module:calc][1 2 4 5 6 8 10] [module:base][1 2 4] [extension:Extra][1 2]",
			"kind=document&name=Deal&script=on_open":    "|on_open [][1]",
			"kind=catalog&name=Clients":                 "before_write* before_delete |before_write [][1 2 3 4 6 7] [module:calc][1 2 4 5 6 8 10] [module:base][1 2 4]",
			"kind=catalog&name=Clients&script=":         "|before_write",
			"kind=document&name=Deal&script=on_change:": "XATO 404",
			"kind=catalog&name=Yoq":                     "XATO 404",
			"kind=report&name=Deal":                     "XATO 400",
		} {
			if code, _, _ := e.call(http.MethodGet, "configurator/debug/source?"+path, nil); strings.HasPrefix(want, "XATO") {
				if want != fmt.Sprint("XATO ", code) {
					e.t.Errorf("%s: %d, kutilgan %s", path, code, want)
				}
			} else if got := list(path); !strings.Contains(got, want) {
				e.t.Errorf("%s:\n%s\nkutilgan:\n%s", path, got, want)
			}
		}
	})
}

// Ötkaziş skripti: modul va kengaytma içida töxtaydi, stek va çaqirgan funksiya özgaruvçilari körinadi. Töxtab turganda
// boşqa foydalanuvçi şu hujjatni saqlaydi, ötkazadi va bekor qiladi: tranzaksiya ham, qulf ham yöq.
func TestDebugTarget_PostingStack(t *testing.T) {
	onDebugServers(t, func(e debugEnv, client, deal string) {
		sid, st := e.start(map[string]any{"kind": "document", "name": "Deal", "id": deal, "breakpoints": []map[string]any{
			{"file": "module:calc", "line": 6, "condition": "r.qty_num == 3"}, {"file": "extension:Extra", "line": 2}}})
		e.expect("modul", st, "paused module:calc:6 < :2")

		done := make(chan struct{})
		go func() {
			defer close(done)
			e.ok("saqlaş", http.MethodPut, "documents/Deal/"+deal, map[string]any{"header": map[string]any{"note": "boşqa"}})
			e.ok("ötkaziş", http.MethodPost, "documents/Deal/"+deal+"/post", map[string]any{})
			e.ok("mijoz", http.MethodPut, "catalogs/Clients/"+client, map[string]any{"title": "Vali", "version": 1})
		}()
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Fatal("skript töxtab turganda boşqa yozuvlar kutib qoldi")
		}
		if _, moves := doJSONArray(t, http.MethodGet, e.ts.URL+"/api/v1/registers/Turn", nil); len(moves) != 2 {
			t.Errorf("faqat haqiqiy ötkazişning harakatlari bölişi kerak: %v", moves)
		}

		vars := func(level int) string {
			b, _ := e.ok("vars", http.MethodGet, fmt.Sprintf("configurator/debug/%s/vars?level=%d", sid, level), nil)
			out := ""
			for _, v := range b["vars"].([]any) {
				v := v.(map[string]any)
				out += fmt.Sprint(v["name"], "=", v["value"], ";")
			}
			return out
		}
		if v := vars(0); !strings.Contains(v, "total=2;") || !strings.Contains(v, "r={") || strings.Contains(v, "header=") {
			t.Errorf("joriy funksiya: %s", v)
		}
		if v := vars(1); !strings.Contains(v, "header={") || strings.Contains(v, "total=") {
			t.Errorf("çaqirgan matn: %s", v)
		}
		if b, _ := e.ok("eval", http.MethodPost, "configurator/debug/"+sid+"/eval", map[string]any{"expr": "len(rows) + 1", "level": 1}); b["value"] != "3" {
			t.Errorf("çaqirgan darajada ifoda: %v", b)
		}

		st = e.cmd(sid, "step_out", st)
		e.expect("funksiyadan çiqiş", st, "paused :3")
		st = e.cmd(sid, "step_over", st)
		e.expect("ustidan ötiş", st, "paused :4")
		st = e.cmd(sid, "step_over", st)
		e.expect("kengaytmaning birinçi qatori", st, "paused extension:Extra:1")
		st = e.cmd(sid, "step", st) // import modul matniga kirmaydi
		e.expect("import ustidan", st, "paused extension:Extra:2")
		st = e.cmd(sid, "step", st)
		e.expect("funksiya içiga", st, "paused module:calc:4 < extension:Extra:2")
		st = e.cmd(sid, "step", st)
		e.expect("içkarigi modulga", st, "paused module:base:2 < module:calc:4 < extension:Extra:2")
		st = e.cmd(sid, "step_over", st)
		e.expect("qaytiş", st, "paused module:calc:5 < extension:Extra:2")
		st = e.cmd(sid, "continue", st)
		e.expect("şartli nuqta yana", st, "paused module:calc:6 < extension:Extra:2")
		st = e.cmd(sid, "continue", st)
		e.expect("tugaş", st, "done")
		if n := len(st["result"].(map[string]any)["movements"].([]any)); n != 2 {
			t.Errorf("asos va kengaytma harakatlari: %d", n)
		}
		if _, moves := doJSONArray(t, http.MethodGet, e.ts.URL+"/api/v1/registers/Turn", nil); len(moves) != 2 {
			t.Errorf("otladka bazaga yozdi: %v", moves)
		}
		if code, _, _ := e.call(http.MethodGet, "configurator/debug/"+sid+"/vars", nil); code != http.StatusConflict {
			t.Errorf("tugagan skript özgaruvçilari: %d", code)
		}
	})
}

// Ötkaziş kodi faqat kengaytmada: asosiy matn yöq, kengaytma vkladkasi va ötkaziş natijasi bor.
func TestDebugTarget_ExtensionOnly(t *testing.T) {
	onDebugServers(t, func(e debugEnv, client, _ string) {
		src, _ := e.ok("manba", http.MethodGet, "configurator/debug/source?kind=document&name=Pure", nil)
		var names []string
		for _, f := range src["files"].([]any) {
			names = append(names, fmt.Sprint(f.(map[string]any)["name"]))
		}
		if src["script"] != "posting" || !same(names, "extension:PureExt") {
			t.Fatalf("skript %v, fayllar %v", src["script"], names)
		}
		d, _ := e.ok("hujjat", http.MethodPost, "documents/Pure", map[string]any{"header": map[string]any{"client": client}})
		sid, st := e.start(map[string]any{"kind": "document", "name": "Pure", "id": d["id"], "breakpoints": []map[string]any{{"file": "extension:PureExt", "line": 2}}})
		e.expect("nuqta", st, "paused extension:PureExt:2")
		st = e.cmd(sid, "continue", st)
		if n := len(st["result"].(map[string]any)["movements"].([]any)); n != 1 {
			t.Errorf("harakatlar: %d", n)
		}
	})
}

// Bir vaqtda kelgan ikki qadam buyruğidan bittasi ötadi, ikkinçisi darhol 409: skript ikki qator oldinga ketmaydi.
func TestDebugTarget_ConcurrentSteps(t *testing.T) {
	onDebugServersWith(t, func(e debugEnv, srv *Server, _, _ string) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		d := &debugSession{id: "ikki", cmds: make(chan debugCmd), cancel: cancel, ctx: ctx, changed: make(chan struct{}), status: "paused", seen: time.Now()}
		if err := srv.debug.add(d); err != nil {
			t.Fatal(err)
		}
		codes := make(chan int, 2)
		for range 2 {
			go func() {
				code, _, _ := e.call(http.MethodPost, "configurator/debug/ikki/command", map[string]any{"op": "step"})
				codes <- code
			}()
		}
		taken := 0
		for wait := time.After(2 * time.Second); wait != nil; {
			select {
			case <-d.cmds:
				taken++
			case <-wait:
				wait = nil
			}
		}
		if taken != 1 {
			t.Fatalf("skript %d ta buyruq oldi, kutilgan 1", taken)
		}
		if a, b := <-codes, <-codes; a+b != http.StatusOK+http.StatusConflict {
			t.Errorf("javoblar: %d, %d", a, b)
		}
	})
}

// Özgaruvçi sörovi yuborilgunça skript boşqa joyga ötib töxtagan: u yerdagi qiymat eskisi örnida qaytmaydi.
func TestDebugSession_LookIsBoundToPause(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := &debugSession{cmds: make(chan debugCmd), cancel: cancel, ctx: ctx, changed: make(chan struct{}), status: "paused", pauses: 1}
	ask := func(next int) error {
		out := make(chan error, 1)
		go func() { out <- d.look(func(businesslogic.DebugFrame) {}) }()
		c := <-d.cmds
		d.mu.Lock()
		d.pauses = next
		d.mu.Unlock()
		d.answer(c, businesslogic.DebugFrame{})
		return <-out
	}
	if err := ask(1); err != nil {
		t.Errorf("şu töxtaşda: %v", err)
	}
	if err := ask(2); !errors.Is(err, errDebugState) {
		t.Errorf("keyingi töxtaşda: %v, kutilgan errDebugState", err)
	}
}

// Bitta ifodada ikki çaqiruv va bitta qatorda ikki bayonot: «ustidan ötiş» keyingi qatorga ötadi.
func TestDebugTarget_StepOverSiblingCall(t *testing.T) {
	onDebugServers(t, func(e debugEnv, _, _ string) {
		sid, st := e.start(map[string]any{"kind": "document", "name": "Deal", "script": "command:pair", "breakpoints": []map[string]any{
			{"line": 2, "condition": "x == 1"}, {"line": 4}}})
		e.expect("qator boşi", st, "paused :4")
		st = e.cmd(sid, "continue", st)
		e.expect("birinçi çaqiruv", st, "paused :2 < :4")
		st = e.cmd(sid, "step_over", st)
		e.expect("ikkinçi çaqiruvga kirmaydi", st, "paused :4")
		st = e.cmd(sid, "step_over", st)
		e.expect("keyingi qator", st, "paused :5")
		e.expect("tugaş", e.cmd(sid, "continue", st), "done")

		sid, st = e.start(map[string]any{"kind": "document", "name": "Deal", "script": "command:pair", "breakpoints": []map[string]any{{"line": 4}}})
		e.expect("nuqta", st, "paused :4")
		e.expect("nuqta qatorda bir marta", e.cmd(sid, "continue", st), "done")
	})
}

// Yozişdan oldingi va forma skriptlari: maʼlumot kiritiladi yoki bazadagi yozuvdan olinadi, natija körinadi, hech narsa yozilmaydi.
func TestDebugTarget_Hooks(t *testing.T) {
	onDebugServers(t, func(e debugEnv, client, deal string) {
		doc, _ := e.ok("hujjat", http.MethodGet, "documents/Deal/"+deal, nil)
		head := doc["header"].(map[string]any)
		number, note := fmt.Sprint(head["number"]), fmt.Sprint(head["note"])
		on := func(kind, name, script, id string, input any) map[string]any {
			return map[string]any{"kind": kind, "name": name, "script": script, "id": id, "input": input}
		}
		vals := func(h map[string]any, rows ...map[string]any) map[string]any {
			return map[string]any{"header": h, "sections": map[string]any{"rows": rows}, "row": 1}
		}
		for _, c := range []struct {
			what       string
			body       map[string]any
			want, text string // natija (yoki xato) içida bölişi kerak
		}{
			{"yangi mijoz", on("catalog", "Clients", "before_write", "", vals(map[string]any{"title": "Guli", "vip": true, "credit": "5"})), "done", "map[messages:[yangi true] set:map[code:C-Guli]]"},
			{"saqlangan mijoz", on("catalog", "Clients", "before_write", client, nil), "done", "map[messages:[eski " + client + "true] set:<nil>]"},
			{"rad etilgan nom", on("catalog", "Clients", "before_write", client, vals(map[string]any{"title": "yomon"})), "error", "nom yomon"},
			{"notöğri tur", on("catalog", "Clients", "before_write", client, vals(map[string]any{"credit": "abc"})), "400", ""},
			{"majburiy maydon", on("catalog", "Clients", "before_write", "", vals(map[string]any{"title": "Guli"})), "400", ""},
			{"mijozni öçiriş", on("catalog", "Clients", "before_delete", client, nil), "error", "vip: Ali"},
			{"öçiriş uçun yozuv şart", on("catalog", "Clients", "before_delete", "", nil), "404", ""},
			{"hujjat yoziş", on("document", "Deal", "before_write", deal, nil), "done", "note:" + note + "+2e"},
			{"yangi hujjat", on("document", "Deal", "", "", nil), "404", ""},
			{"yangi hujjat yoziş", on("document", "Deal", "before_write", "", vals(map[string]any{"note": "x"}, map[string]any{"qty": "1", "qty_num": 1})), "done", "note:x+1n"},
			{"savol", on("document", "Deal", "post_question", deal, nil), "done", "map[question:Köp qator: " + note + "]"},
			{"hujjat öçiriş", on("document", "Deal", "before_delete", deal, nil), "done", "map[messages:[delete " + number + "]]"},
			{"bekor qiliş", on("document", "Deal", "before_unpost", deal, nil), "error", "unpost " + number + "false"},
			{"yangi forma", on("document", "Deal", "on_open", "", nil), "done", "header:map[note:||]"},
			{"saqlangan forma", on("document", "Deal", "on_open", deal, nil), "done", "messages:[" + deal + "true]"},
			{"sarlavha maydoni", on("document", "Deal", "on_change:client", deal, nil), "done", "header:map[note:mijoz 36]"},
			{"qator maydoni", on("document", "Deal", "on_change:rows.qty", deal, nil), "done", "messages:[1.50/2/2] row:map[qty_num:7]"},
			{"yangi hujjat qatori", on("document", "Deal", "on_change:rows.qty", "", nil), "done", "messages:[//1] row:map[qty_num:7]"},
			{"yöq qator", on("document", "Deal", "on_change:rows.qty", deal, vals(nil)), "400", ""},
			{"forma buyruği", on("document", "Deal", "command:fill", deal, nil), "done", "rows:[map[qty:1 qty_num:1]]"},
			{"forma taymeri", on("document", "Deal", "command:tick", deal, nil), "done", "stop_timer:true"},
			{"qatorda notöğri tur", on("document", "Deal", "before_write", "", vals(nil, map[string]any{"qty": "abc", "qty_num": 1})), "400", ""},
			{"yöq skript", on("document", "Deal", "command:yoq", deal, nil), "404", ""},
		} {
			if code, b, _ := e.call(http.MethodPost, "configurator/debug", c.body); code != http.StatusOK {
				if fmt.Sprint(code) != c.want {
					t.Errorf("%s: %d %v, kutilgan %s", c.what, code, b, c.want)
				}
				continue
			} else if st := e.wait(b["id"].(string), 0); st["status"] != c.want || !strings.Contains(fmt.Sprint(st["result"], st["error"]), c.text) {
				t.Errorf("%s: %v %v %v, kutilgan %s %s", c.what, st["status"], st["result"], st["error"], c.want, c.text)
			}
		}
		// Davr berilmasa - hujjat sanasi, haqiqiy ötkazişdagi kabi.
		for period, want := range map[string]string{"": "2026-03-05", "2026-04-01T00:00:00Z": "2026-04-01"} {
			old, _ := e.ok("eski hujjat", http.MethodPost, "documents/Deal", map[string]any{"header": map[string]any{"client": client, "urgent": true, "date": "2026-03-05T10:00:00Z"}})
			sid, _ := e.start(map[string]any{"kind": "document", "name": "Deal", "id": old["id"], "period": period, "stop_on_entry": true})
			if v, _ := e.ok("davr", http.MethodPost, "configurator/debug/"+sid+"/eval", map[string]any{"expr": "period"}); !strings.Contains(fmt.Sprint(v["value"]), want) {
				t.Errorf("davr %q: %v, kutilgan %s", period, v, want)
			}
			e.ok("stop", http.MethodPost, "configurator/debug/"+sid+"/command", map[string]any{"op": "stop"})
		}
		after, _ := e.ok("hujjat", http.MethodGet, "documents/Deal/"+deal, nil)
		if fmt.Sprint(after) != fmt.Sprint(doc) {
			t.Errorf("otladka hujjatni özgartirdi:\n%v\n%v", doc, after)
		}
		if _, list := doJSONArray(t, http.MethodGet, e.ts.URL+"/api/v1/catalogs/Clients", nil); len(list) != 1 {
			t.Errorf("otladka element yozdi: %v", list)
		}

		// Boşlanğiç maʼlumot: API'dagi şaklda, on_change uçun qator bilan.
		in, _ := e.ok("maʼlumot", http.MethodGet, "configurator/debug/input?kind=document&name=Deal&script=on_change:rows.qty", nil)
		if got := fmt.Sprint(in); got != "map[header:map[client:<nil> date:<nil> note:<nil> urgent:false] row:1 sections:map[rows:[map[qty:<nil> qty_num:<nil>]]]]" {
			t.Errorf("yangi hujjat maʼlumoti: %s", got)
		}
		in, _ = e.ok("maʼlumot", http.MethodGet, "configurator/debug/input?kind=document&name=Deal&script=before_write&id="+deal, nil)
		if h := in["header"].(map[string]any); h["client"] != client || h["urgent"] != true || len(in["sections"].(map[string]any)["rows"].([]any)) != 2 {
			t.Errorf("saqlangan hujjat maʼlumoti: %v", in)
		}
		if code, _, _ := e.call(http.MethodGet, "configurator/debug/input?kind=document&name=Deal&script=posting&id="+deal, nil); code != http.StatusBadRequest {
			t.Errorf("ötkazişga maʼlumot kiritilmaydi: %d", code)
		}
	})
}

// Xato bilan tugagan skriptda töxtagan joy, özgaruvçilar va ifoda qoladi.
func TestDebugTarget_ErrorPlace(t *testing.T) {
	onDebugServers(t, func(e debugEnv, client, deal string) {
		sid, st := e.start(map[string]any{"kind": "catalog", "name": "Clients", "script": "before_write", "id": client,
			"input": map[string]any{"header": map[string]any{"title": "yomon"}}})
		e.expect("rad etiş", st, "error :4")
		if v, _ := e.ok("eval", http.MethodPost, "configurator/debug/"+sid+"/eval", map[string]any{"expr": "why"}); v["value"] != `"nom yomon"` {
			t.Errorf("xatodan keyingi ifoda: %v", v)
		}
	})
}

// Töxtovsiz skript: "stop" uni darhol tugatadi, "pause" qayerda aylanayotganini körsatadi, ega yöq sessiya özi yopiladi.
func TestDebugTarget_Runaway(t *testing.T) {
	onDebugServersWith(t, func(e debugEnv, srv *Server, client, deal string) {
		begin := func(script string) (string, map[string]any) {
			b, _ := e.ok("start", http.MethodPost, "configurator/debug", map[string]any{"kind": "document", "name": "Deal", "script": script})
			return b["id"].(string), waitDebug(t, e.ts, b["id"].(string), -1)
		}
		sid, st := begin("command:loop") // böş tsikl: bayonot yöq
		if st["status"] != "running" {
			t.Fatalf("yurişi kerak edi: %v", st)
		}
		from := time.Now()
		if st = e.cmd(sid, "stop", st); st["status"] != "stopped" || time.Since(from) > 5*time.Second {
			t.Errorf("töxtatiş: %v, %s", st, time.Since(from))
		}
		sid, st = begin("command:busy")
		st = e.pauseAt(sid, st, "paused :3")
		e.expect("töxtatib qaraş", st, "paused :3")
		e.cmd(sid, "stop", st)

		// Modul yuklanişida (import qatorida) aylanib qolgan skriptda ham «Pauza» işlaydi.
		b, _ := e.ok("start", http.MethodPost, "configurator/debug", map[string]any{"kind": "document", "name": "Pure", "script": "command:spin"})
		sid = b["id"].(string)
		st = waitDebug(t, e.ts, sid, -1)
		e.expect("modul içida pauza", e.pauseAt(sid, st, "paused module:spin:3 < :1"), "paused module:spin:3 < :1")
		e.ok("stop", http.MethodPost, "configurator/debug/"+sid+"/command", map[string]any{"op": "stop"})

		srv.debug.abandoned = 200 * time.Millisecond
		sid, _ = begin("command:busy")
		time.Sleep(time.Second)
		if st := waitDebug(t, e.ts, sid, -1); st["status"] != "stopped" {
			t.Errorf("egasiz sessiya: %v", st)
		}
	})
}
