package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

var demoDir = filepath.Join("..", "..", "cmd", "irmoqdemo", "schema")

// session - so'rovlarni ketma-ket yuboradi va id bo'yicha javoblarni qaytaradi.
func session(t *testing.T, opts Options, lines ...string) map[string]map[string]any {
	t.Helper()
	srv, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := srv.Serve(context.Background(), strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	res := map[string]map[string]any{}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("javob JSON emas: %q", line)
		}
		if m["jsonrpc"] != "2.0" {
			t.Fatalf("jsonrpc: %v", m)
		}
		res[string(mustJSON(m["id"]))] = m
	}
	return res
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func call(id int, name, args string) string {
	return `{"jsonrpc":"2.0","id":` + string(mustJSON(id)) + `,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
}

func text(t *testing.T, m map[string]any) (string, bool) {
	t.Helper()
	r, ok := m["result"].(map[string]any)
	if !ok {
		t.Fatalf("result yo'q: %v", m)
	}
	return r["content"].([]any)[0].(map[string]any)["text"].(string), r["isError"].(bool)
}

func TestMCP_ProtocolAndTools(t *testing.T) {
	res := session(t, Options{SchemaDirs: []string{demoDir}},
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"ping"}`,
		call(4, "check", `{}`),
		call(5, "describe", `{}`),
		call(6, "describe", `{"source":"Document.Sale"}`),
		call(7, "query", `{"query":"SELECT i.title FROM Catalog.Items AS i WHERE i.price >= &Min"}`),
		call(8, "query", `{"query":"SELECT x FROM Catalog.Nope"}`),
		call(9, "langref", `{"context":"posting"}`),
		call(10, "check_script", `{"code":"a := 1\nif a { b := (\n"}`),
		call(11, "check_script", `{"code":"for row in rows { x := decimal(row.qty) }"}`),
		call(12, "nope", `{}`),
		`{"jsonrpc":"2.0","id":13,"method":"resources/list"}`,
		`not json`,
	)
	init := res["1"]["result"].(map[string]any)
	if init["protocolVersion"] != "2025-03-26" || init["serverInfo"].(map[string]any)["name"] != "irmoq" {
		t.Fatalf("initialize: %v", init)
	}
	tools := res["2"]["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 5 || tools[0].(map[string]any)["inputSchema"] == nil {
		t.Fatalf("tools/list: %v", tools)
	}
	if res["3"]["result"] == nil {
		t.Fatal("ping")
	}
	if txt, isErr := text(t, res["4"]); isErr || !strings.HasPrefix(txt, "OK. Schema version ") || !strings.Contains(txt, "catalogs: ") {
		t.Fatalf("check: %q", txt)
	}
	if txt, _ := text(t, res["5"]); !strings.Contains(txt, "Register.Stock  [virtual: Balance") || !strings.Contains(txt, "roles: Role.") {
		t.Fatalf("describe: %q", txt)
	}
	if txt, _ := text(t, res["6"]); !strings.Contains(txt, "Document.Sale.rows") || !strings.Contains(txt, "customer: uuid -> catalog Counterparties") {
		t.Fatalf("describe source: %q", txt)
	}
	if txt, isErr := text(t, res["7"]); isErr || !strings.Contains(txt, "Query is valid") || !strings.Contains(txt, "&Min") {
		t.Fatalf("query (tekshiruv): %q", txt)
	}
	if _, isErr := text(t, res["8"]); !isErr {
		t.Fatal("noto'g'ri so'rov xato bo'lishi kerak")
	}
	if txt, _ := text(t, res["9"]); !strings.Contains(txt, "movements") || !strings.Contains(txt, "reject") {
		t.Fatalf("langref: %q", txt)
	}
	if txt, isErr := text(t, res["10"]); !isErr || !strings.Contains(txt, "syntax errors") {
		t.Fatalf("check_script xato: %q", txt)
	}
	if txt, isErr := text(t, res["11"]); isErr || !strings.HasPrefix(txt, "OK") {
		t.Fatalf("check_script: %q", txt)
	}
	if res["12"]["error"] == nil || res["13"]["error"].(map[string]any)["code"] != float64(-32601) {
		t.Fatalf("xatolar: %v %v", res["12"], res["13"])
	}
	if res["null"]["error"].(map[string]any)["code"] != float64(-32700) {
		t.Fatalf("parse xatosi: %v", res["null"])
	}
	if len(res) != 14 { // 13 ta id + parse xatosi; bildirishnomaga javob yo'q
		t.Fatalf("javoblar soni: %d", len(res))
	}
}

// -db bilan: so'rov haqiqiy SQLite bazada bajariladi; buzuq sxema `check` da xato beradi.
func TestMCP_QueryOnDatabaseAndBrokenSchema(t *testing.T) {
	reg, err := metadata.LoadDir(demoDir)
	if err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(testutil.TempDir(t), "m.db")
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := sqlite.ApplyDDL(ctx, eng.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	if err := eng.Insert(ctx, storage.Record{Table: "catalog_units", ID: "11111111-1111-7111-8111-111111111111", Fields: map[string]any{"title": "dona"}}); err != nil {
		t.Fatal(err)
	}
	_ = eng.Close()

	res := session(t, Options{SchemaDirs: []string{demoDir}, DBPath: dbPath},
		call(1, "query", `{"query":"SELECT u.title FROM Catalog.Units AS u WHERE u.title = &T","params":{"T":"dona"}}`))
	if txt, isErr := text(t, res["1"]); isErr || !strings.Contains(txt, `"rows":[["dona"]]`) {
		t.Fatalf("query: %q", txt)
	}

	// Röyxat parametri; JSON sonlar matnga aylanadi, float bölib ketmaydi (O100).
	res = session(t, Options{SchemaDirs: []string{demoDir}, DBPath: dbPath},
		call(1, "query", `{"query":"SELECT u.title FROM Catalog.Units AS u WHERE u.title IN (&T) AND LENGTH(u.title) * 1.5 IN (&N)","params":{"T":["dona","kg"],"N":[6.0,7.5]}}`))
	if txt, isErr := text(t, res["1"]); isErr || !strings.Contains(txt, `"rows":[["dona"]]`) {
		t.Fatalf("röyxat parametri: %q", txt)
	}
	// Jadval parametri; içki sonlar ham matnga aylanadi (O101).
	res = session(t, Options{SchemaDirs: []string{demoDir}, DBPath: dbPath},
		call(1, "query", `{"query":"SELECT u.title, r.k AS k FROM &Rows(title string, k decimal(9,2)) AS r JOIN Catalog.Units AS u ON u.title = r.title","params":{"Rows":[{"title":"dona","k":1.10},{"title":"yoq","k":2}]}}`))
	if txt, isErr := text(t, res["1"]); isErr || !strings.Contains(txt, `"rows":[["dona","1.10"]]`) {
		t.Fatalf("jadval parametri: %q", txt)
	}

	bad := testutil.TempDir(t)
	if err := os.MkdirAll(filepath.Join(bad, "catalogs"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(bad, "catalogs", "x.yaml"), []byte("kind: catalog\nname: X\nattributes:\n  - name: a\n    type: nope\n"), 0o644)
	res = session(t, Options{SchemaDirs: []string{bad}}, call(1, "check", `{}`))
	if txt, isErr := text(t, res["1"]); !isErr || !strings.Contains(txt, "x.yaml") {
		t.Fatalf("buzuq sxema: %q", txt)
	}
	if _, err := New(Options{SchemaDirs: []string{filepath.Join(bad, "yoq")}}); err == nil {
		t.Fatal("mavjud bo'lmagan papka rad etilishi kerak")
	}
	if _, err := New(Options{SchemaDirs: []string{bad}, DBPath: filepath.Join(bad, "yoq.db")}); err == nil {
		t.Fatal("mavjud bo'lmagan baza rad etilishi kerak (yangi fayl yaratilmasin)")
	}
}

// describe va check konfiguratsiyaning HAMMA obyekt turini körsatadi (avval faqat hisobot, işlov va rol sanalardi);
// ustuni yöq obyekt söralsa, "topilmadi" emas, u nima ekani aytiladi.
func TestMCP_DescribeListsEveryKind(t *testing.T) {
	dir := filepath.Join("..", "..", "configs", "korxona")
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	subsystem := ""
	for name := range reg.Subsystems {
		subsystem = name
	}
	res := session(t, Options{SchemaDirs: []string{dir}}, call(1, "describe", `{}`), call(2, "check", `{}`), call(3, "describe", `{"source":"subsystem.`+subsystem+`"}`),
		call(4, "describe", `{"source":"Journal.Yoq"}`))
	list, _ := text(t, res["1"])
	counts, _ := text(t, res["2"])
	kinds := 0
	for _, g := range reg.ObjectGroups() {
		kinds++
		for _, n := range g.Names {
			if !strings.Contains(list, g.Prefix+"."+n) {
				t.Errorf("describe: %s.%s yöq", g.Prefix, n)
			}
		}
		if !strings.Contains(counts, fmt.Sprintf("%s: %d", g.Kind, len(g.Names))) {
			t.Errorf("check: %s %d yöq:\n%s", g.Kind, len(g.Names), counts)
		}
	}
	if kinds < 12 {
		t.Fatalf("namunada turlar kam: %d", kinds)
	}
	if txt, isErr := text(t, res["3"]); isErr || !strings.Contains(txt, "no queryable columns") {
		t.Errorf("sorovsiz obyekt: %v %q", isErr, txt)
	}
	if txt, isErr := text(t, res["4"]); !isErr || !strings.Contains(txt, "not found") {
		t.Errorf("yöq obyekt: %v %q", isErr, txt)
	}
}
