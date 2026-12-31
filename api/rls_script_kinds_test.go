package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
)

// A1: har skript turida `query` foydalanuvçi doirasida, `query.privileged` - doirasiz; ötkaziş skripti doim doirasiz.
// Bazada 3 dökon: 2 tasi "north", 1 tasi "south". Skript "öziniki/hammasi" ni yozadi.

const rlsCount = `own := query.run("SELECT COUNT(*) AS n FROM Catalog.Shops AS s")[0].n
all := query.privileged.run("SELECT COUNT(*) AS n FROM Catalog.Shops AS s")[0].n
seen := string(own) + "/" + string(all)
`

func rlsKindsReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	script := func(pad, tail string) string { // YAML blok skalyariga mos çekiniş
		return pad + strings.ReplaceAll(strings.TrimRight(rlsCount+tail, "\n"), "\n", "\n"+pad) + "\n"
	}
	header := "header:\n  - {name: shop, type: ref, ref: Catalog.Shops}\n  - {name: note, type: string, length: 50, optional: true}\n"
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/shops.yaml": {Data: []byte("kind: catalog\nname: Shops\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: region, type: string, length: 20}\n")},
		"catalogs/notes.yaml": {Data: []byte("kind: catalog\nname: Notes\nattributes:\n  - {name: title, type: string, length: 50}\nbefore_write: |\n" + script("  ", "set({title: seen})"))},
		"registers/turn.yaml": {Data: []byte("kind: register\nname: Turn\ntype: turnover\ndimensions:\n  - {name: shop, type: ref, ref: Catalog.Shops}\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n")},
		"documents/order.yaml": {Data: []byte("kind: document\nname: Order\n" + header + "post_registers: [Turn]\n" +
			"on_change:\n  shop: |\n" + script("    ", "set_header({note: seen})") +
			"form_commands:\n  - name: count\n    script: |\n" + script("      ", "set_header({note: seen})") +
			"before_write: |\n" + script("  ", "set({note: seen})") +
			"post_question: |\n" + script("  ", `ask("savol " + seen)`) +
			"print_forms:\n  - name: Script\n    layout:\n      columns: [80]\n      areas:\n        - name: a\n          rows:\n            - cells: [{text: \"{x}\"}]\n      script: |\n" +
			script("        ", `sheet.put(layout.area("a", {x: "maket " + seen}))`) +
			"script_inline: |\n" + script("  ", `movements.Turn.add({shop: header.shop, amount: decimal(own * 100 + all), movement_kind: "receipt"})`))},
		"documents/bill.yaml": {Data: []byte("kind: document\nname: Bill\n" + header +
			"based_on:\n  - source: Order\n    script_inline: |\n" + script("      ", "fill.header.set({shop: source.shop, note: seen})"))},
		"processors/count.yaml": {Data: []byte("kind: processor\nname: Count\nresult:\n  - {name: seen, type: string, length: 20}\nscript_inline: |\n" +
			script("  ", `result.add("1", {seen: seen})`+"\n"+`log(seen)`))},
		"datasets/copy.yaml": {Data: []byte("kind: dataset\nname: Copy\nsource: script\nfields:\n  - {name: region, type: string, length: 20}\n")},
		"datasets/live.yaml": {Data: []byte("kind: dataset\nname: Live\nquery: |\n  SELECT s.region AS region FROM Catalog.Shops AS s\n")},
		"roles/reader.yaml":  {Data: []byte("kind: role\nname: Reader\npermissions:\n  datasets: {Copy: [read]}\nrow_access:\n  datasets:\n    Copy:\n      - {field: region, value: north}\n")},
		"roles/seller.yaml": {Data: []byte("kind: role\nname: Seller\npermissions:\n  catalogs: {\"*\": [read, write]}\n  documents: {\"*\": [read, write, post]}\n  processors: {\"*\": [run]}\n" +
			"row_access:\n  catalogs:\n    Shops:\n      - {field: region, user_attr: region}\n")},
		"roles/north.yaml": {Data: []byte("kind: role\nname: North\npermissions:\n  catalogs: {Shops: [read]}\nrow_access:\n  catalogs:\n    Shops:\n      - {field: region, value: north}\n")},
		"roles/chief.yaml": {Data: []byte("kind: role\nname: Chief\npermissions:\n  catalogs: {Shops: [read]}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_RLS_EveryScriptKind(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runRLSEveryScriptKind(t, testServerSQLiteReg(t, rlsKindsReg(t), nil, func(s *Server) { s.AuthPath = authPath }))
}

func TestIntegration_RLS_EveryScriptKind(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runRLSEveryScriptKind(t, testServerPostgresReg(t, rlsKindsReg(t), nil, func(s *Server) { s.AuthPath = authPath }))
}

func runRLSEveryScriptKind(t *testing.T, ts *httptest.Server) {
	api := ts.URL + "/api/v1/"
	const pw = "correct-horse-1"
	rbacCall(t, "POST", api+"users", "", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, ts.URL, "boss", pw)
	shops := map[string]string{}
	for title, region := range map[string]string{"N1": "north", "N2": "north", "S1": "south"} {
		_, b := rbacCall(t, "POST", api+"catalogs/Shops", admin, map[string]any{"title": title, "region": region})
		shops[region], _ = b["id"].(string)
	}

	for _, u := range []struct {
		name  string
		roles []string
		attrs map[string]string
		want  string // "" - administrator
		shop  string
	}{
		{"boss", nil, nil, "3/3", "south"},
		{"south", []string{"Seller"}, map[string]string{"region": "south"}, "1/3", "south"},
		{"noattr", []string{"Seller"}, nil, "0/3", "south"},                                          // atribut berilmagan
		{"both", []string{"Seller", "North"}, map[string]string{"region": "south"}, "3/3", "south"},  // rollar YOKI bilan
		{"twice", []string{"Seller", "North"}, nil, "2/3", "north"},                                  // faqat North qoidasi yaroqli
		{"chief", []string{"Seller", "Chief"}, map[string]string{"region": "south"}, "3/3", "south"}, // çeklovsiz rol ustun
		{"inject", []string{"Seller"}, map[string]string{"region": "x' OR '1'='1"}, "0/3", "south"},  // qiymat SQL bölib ketmaydi
	} {
		t.Run(u.name, func(t *testing.T) {
			if u.roles != nil {
				if code, b := rbacCall(t, "POST", api+"users", admin, map[string]any{"name": u.name, "password": pw, "roles": u.roles, "attrs": u.attrs}); code != http.StatusCreated {
					t.Fatalf("user: %d %v", code, b)
				}
			}
			tok := rbacLogin(t, ts.URL, u.name, pw)
			got := map[string]string{}
			call := func(kind, method, path string, body any, pick func(map[string]any) any) {
				t.Helper()
				code, b := rbacCall(t, method, api+path, tok, body)
				v := pick(b)
				if v == nil {
					raw, _ := json.Marshal(b)
					t.Errorf("%s: %d %s", kind, code, raw)
					return
				}
				got[kind] = fmt.Sprint(v)
			}
			note := func(b map[string]any) any { h, _ := b["header"].(map[string]any); return h["note"] }
			head := map[string]any{"shop": shops[u.shop]}
			call("on_change", "POST", "documents/Order/on-change", map[string]any{"field": "shop", "header": head}, note)
			call("form_command", "POST", "documents/Order/command", map[string]any{"command": "count", "header": head}, note)

			var order, item string
			call("before_write yangi hujjat", "POST", "documents/Order", map[string]any{"header": head, "sections": map[string]any{}}, func(b map[string]any) any { order, _ = b["id"].(string); return b["id"] })
			call("before_write hujjat", "GET", "documents/Order/"+order, nil, note)
			delete(got, "before_write yangi hujjat")
			call("before_write yangi maʼlumotnoma", "POST", "catalogs/Notes", map[string]any{"title": "x"}, func(b map[string]any) any { item, _ = b["id"].(string); return b["id"] })
			call("before_write maʼlumotnoma", "GET", "catalogs/Notes/"+item, nil, func(b map[string]any) any {
				if f, ok := b["fields"].(map[string]any); ok {
					return f["title"]
				}
				return b["title"]
			})
			delete(got, "before_write yangi maʼlumotnoma")
			call("based_on", "POST", "documents/Bill/based-on", map[string]any{"source": "Order", "source_id": order}, note)
			call("çop maketi", "GET", "documents/Order/"+order+"/print-sheet?form=Script", nil, func(b map[string]any) any {
				raw, _ := json.Marshal(b)
				if m := regexp.MustCompile(`maket (\d+/\d+)`).FindSubmatch(raw); m != nil {
					return string(m[1])
				}
				return nil
			})
			call("post_question", "POST", "documents/Order/"+order+"/post", map[string]any{"period": "2026-12-01T10:00:00Z", "interactive": true}, func(b map[string]any) any {
				q, _ := b["question"].(string)
				if _, v, ok := strings.Cut(q, "savol "); ok {
					return v
				}
				return nil
			})
			call("işlov", "POST", "processors/Count/run", map[string]any{"params": map[string]any{}, "selected": []string{"1"}}, func(b map[string]any) any {
				if l, _ := b["log"].([]any); len(l) > 0 {
					return l[0]
				}
				return nil
			})
			call("işlov natijasini öqiş", "POST", "processors/Count/run", map[string]any{"params": map[string]any{}, "mode": "preview"}, func(b map[string]any) any {
				if l, _ := b["log"].([]any); len(l) > 0 {
					return l[0]
				}
				return nil
			})
			if len(got) != 9 {
				t.Errorf("skript turlari töliq emas: %v", got)
			}
			for kind, v := range got {
				if v != u.want {
					t.Errorf("%s: %s (kutilgan %s)", kind, v, u.want)
				}
			}

			// Ötkaziş: harakat kim ötkazganiga bog'liq emas - 3 ta dökon körinadi (own*100+all = 303).
			if code, b := rbacCall(t, "POST", api+"documents/Order/"+order+"/post", tok, map[string]any{"period": "2026-12-01T10:00:00Z", "interactive": true, "confirmed": true}); code != http.StatusOK {
				t.Fatalf("ötkaziş: %d %v", code, b)
			}
			_, moves := rbacCallArr(t, api+"registers/Turn", admin)
			mine := []string{}
			for _, mv := range moves {
				raw, _ := json.Marshal(mv)
				if m := regexp.MustCompile(`"amount":"(\d+)`).FindSubmatch(raw); m != nil && strings.Contains(string(raw), order) {
					mine = append(mine, string(m[1]))
				}
			}
			if fmt.Sprint(mine) != "[303]" {
				t.Errorf("şu hujjat harakatlari: %v (303 kutilgan)", mine)
			}
		})
	}
}

// Har namuna rol: skript sörovi REST röyxati bilan bir xil qatorlarni köradi.
func TestSQLite_RLS_ScriptMatchesLists(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	var srv *Server
	runRLSScriptMatchesLists(t, testServerSQLiteDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath; srv = s }), &srv)
}

func TestIntegration_RLS_ScriptMatchesLists(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	var srv *Server
	runRLSScriptMatchesLists(t, testServerPostgresDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath; srv = s }), &srv)
}

func runRLSScriptMatchesLists(t *testing.T, ts *httptest.Server, srv **Server) {
	base := ts.URL
	const pw = "correct-horse-1"
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, base, "boss", pw)
	create := func(path string, body map[string]any) string {
		t.Helper()
		code, b := rbacCall(t, "POST", base+"/api/v1/"+path, admin, body)
		if code != http.StatusCreated {
			t.Fatalf("%s: %d %v", path, code, b)
		}
		return b["id"].(string)
	}
	post := func(doc, id string) {
		t.Helper()
		if code, b := rbacCall(t, "POST", base+"/api/v1/documents/"+doc+"/"+id+"/post", admin, map[string]any{"period": "2026-01-05T09:00:00Z"}); code != http.StatusOK {
			t.Fatalf("%s: %d %v", doc, code, b)
		}
	}
	unit := create("catalogs/Units", map[string]any{"title": "dona"})
	var items, cps []string
	for _, n := range []string{"A", "B"} {
		items = append(items, create("catalogs/Items", map[string]any{"title": n, "unit": unit, "price": "10.00"}))
		cps = append(cps, mkCounterparty(t, base, admin, n))
	}
	_, accs := rbacCallArr(t, base+"/api/v1/charts/Main", admin)
	acc := map[string]string{}
	for _, a := range accs {
		m := a.(map[string]any)
		acc[m["code"].(string)], _ = m["id"].(string)
	}
	for i := range items {
		post("Receipt", create("documents/Receipt", map[string]any{"header": map[string]any{"supplier": cps[i]}, "sections": map[string]any{"rows": []map[string]any{{"item": items[i], "quantity": "5", "price": "1.00"}}}}))
		post("Sale", create("documents/Sale", map[string]any{"header": map[string]any{"customer": cps[i]}, "sections": map[string]any{"rows": []map[string]any{{"item": items[i], "quantity": "1", "price": "2.00"}}}}))
	}
	post("Expense", create("documents/Expense", map[string]any{"header": map[string]any{"supplier": cps[0], "account": acc["9410"], "amount": "30.00", "note": "n"}, "sections": map[string]any{}}))

	reg := (*srv).reg()
	attrs := map[string]string{"customer": cps[0], "item": items[0], "extra_accounts": "2910"}
	restricted := 0
	for role, def := range reg.Roles {
		for i, at := range []map[string]string{attrs, nil} {
			name := fmt.Sprintf("%s%d", strings.ToLower(role), i)
			if code, b := rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": name, "password": pw, "roles": []string{role}, "attrs": at}); code != http.StatusCreated {
				t.Fatalf("user: %d %v", code, b)
			}
			tok := rbacLogin(t, base, name, pw)
			ctx := context.WithValue(context.Background(), principalKey{}, &principal{Name: name, Roles: []string{role}, Attrs: at, defs: []*metadata.RoleDef{def}})
			for _, o := range []struct{ group, name, path, src string }{
				{metadata.PermDocuments, "Sale", "documents/Sale", "Document.Sale"},
				{metadata.PermRegisters, "Stock", "registers/Stock", "Register.Stock"},
				{metadata.PermAccountingRegisters, "Journal", "ledgers/Journal", "Ledger.Journal"},
			} {
				if len(def.RowRules(o.group, o.name)) == 0 {
					continue
				}
				restricted++
				code, list := rbacCallArr(t, base+"/api/v1/"+o.path, tok)
				if code != http.StatusOK {
					t.Fatalf("%s %s: %d", name, o.path, code)
				}
				rows, err := (*srv).scriptQuery(ctx)("SELECT COUNT(*) AS n FROM "+o.src+" AS t", nil)
				if err != nil {
					t.Errorf("%s %s: %v", name, o.src, err)
					continue
				}
				if got := fmt.Sprint(rows[0]["n"]); got != fmt.Sprint(len(list)) {
					t.Errorf("%s %s: skript %s qator, röyxat %d", name, o.src, got, len(list))
				}
				all, err := (*srv).scriptQueryPrivileged(ctx)("SELECT COUNT(*) AS n FROM "+o.src+" AS t", nil)
				if err != nil {
					t.Fatal(err)
				}
				if at == nil && role != "ExpenseAccountant" && len(list) != 0 || fmt.Sprint(all[0]["n"]) == fmt.Sprint(len(list)) {
					t.Errorf("%s %s: röyxat %d, hammasi %v - namuna çeklovni körsatmaydi", name, o.src, len(list), all[0]["n"])
				}
			}
		}
	}
	if restricted != 8 { // RegionalSeller (Sale, Stock), ExpenseAccountant, CounterpartyAccountant x ikki foydalanuvçi
		t.Errorf("tekşirilgan juftlik %d (8 kutilgan): yangi rol qoidasini yuqoridagi röyxatga qöşing", restricted)
	}
}

// Tizim işi (reglament, migratsiya, Telegram işlovçisi) va administrator - çeklovsiz; nusxa dataset - faqat qoidasi bilan.
func TestRowScopes_Principals(t *testing.T) {
	reg := rlsKindsReg(t)
	s := &Server{Reg: reg}
	seller := []*metadata.RoleDef{reg.Roles["Seller"]}
	for name, p := range map[string]*principal{"tizim": nil, "administrator": {Admin: true, defs: seller}, "çeklovsiz rol": {defs: []*metadata.RoleDef{reg.Roles["Chief"]}}} {
		ctx := context.Background()
		if p != nil {
			ctx = context.WithValue(ctx, principalKey{}, p)
		}
		if s.rowScopes(ctx) != nil {
			t.Errorf("%s: çeklov bölmasligi kerak", name)
		}
	}
	scopeOf := func(kind, name string, roles ...string) (*query.RowScope, error) {
		p := &principal{Attrs: map[string]string{"region": "south"}}
		for _, r := range roles {
			p.defs = append(p.defs, reg.Roles[r])
		}
		return s.rowScopes(context.WithValue(context.Background(), principalKey{}, p))(reg, storage.SourceRef{Kind: kind, Name: name})
	}
	if sc, err := scopeOf("catalog", "Shops", "Seller"); err != nil || sc == nil || fmt.Sprint(sc.Sets) != "[[{region south}]]" {
		t.Errorf("Shops: %+v %v", sc, err)
	}
	for _, free := range [][2]string{{"catalog", "Notes"}, {"document", "Order"}, {"dataset", "Live"}, {"chart", "Main"}} { // qoidasi yöq obyekt
		if sc, err := scopeOf(free[0], free[1], "Seller"); err != nil || sc != nil {
			t.Errorf("%v: %+v %v", free, sc, err)
		}
	}
	if _, err := scopeOf("dataset", "Copy", "Seller"); err == nil || !strings.Contains(err.Error(), "row_access.datasets") {
		t.Errorf("qoidasiz nusxa dataset oçilmasligi kerak: %v", err)
	}
	if sc, err := scopeOf("dataset", "Copy", "Seller", "Reader"); err != nil || sc == nil || fmt.Sprint(sc.Sets) != "[[{region north}]]" {
		t.Errorf("Copy: %+v %v", sc, err)
	}
}

// Sxema sörov paytida almaşsa (issiq qayta yuklaş) çeklov reja tuzilgan sxemadan olinadi, yöqolgan manba esa panika emas,
// xato beradi (Codex topilmasi, 2026-12-27).
func TestRowScopes_SchemaReload(t *testing.T) {
	load := func(extra bool) *metadata.SchemaRegistry {
		fs := fstest.MapFS{
			"catalogs/shops.yaml": {Data: []byte("kind: catalog\nname: Shops\nattributes:\n  - {name: region, type: string, length: 20}\n")},
			"charts/main.yaml":    {Data: []byte("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: cash, code: \"5010\", title: Kassa}\n")},
		}
		if extra {
			fs["datasets/copy.yaml"] = &fstest.MapFile{Data: []byte("kind: dataset\nname: Copy\nsource: script\nfields:\n  - {name: region, type: string, length: 20}\n")}
			fs["accounting_registers/ledger.yaml"] = &fstest.MapFile{Data: []byte("kind: accounting_register\nname: Ledger\nchart: Main\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n")}
			fs["roles/seller.yaml"] = &fstest.MapFile{Data: []byte("kind: role\nname: Seller\npermissions:\n  datasets: {Copy: [read]}\n  accounting_registers: {Ledger: [read]}\n" +
				"row_access:\n  datasets:\n    Copy:\n      - {field: region, value: north}\n  accounting_registers:\n    Ledger:\n      - {accounts: [\"5010\"]}\n")}
		}
		reg, err := metadata.LoadFS(fs, ".")
		if err != nil {
			t.Fatal(err)
		}
		return reg
	}
	before, after := load(true), load(false)
	s := &Server{Reg: before, Store: &reloadStore{}}
	ctx := context.WithValue(context.Background(), principalKey{}, &principal{defs: []*metadata.RoleDef{before.Roles["Seller"]}})
	scope := s.rowScopes(ctx)
	s.regv.Store(after)
	for _, src := range []storage.SourceRef{{Kind: "dataset", Name: "Copy"}, {Kind: "ledger", Name: "Ledger"}} {
		if _, err := scope(before, src); err != nil {
			t.Errorf("%v: %v", src, err)
		}
		if _, err := scope(after, src); !errors.Is(err, storage.ErrNotFound) {
			t.Errorf("%v: yöq manba - ErrNotFound kutilgan: %v", src, err)
		}
	}
}

// reloadStore - faqat hisoblar rejasini öqiydigan böş baza.
type reloadStore struct{ storage.Engine }

func (*reloadStore) Find(context.Context, storage.Query) ([]storage.Record, error) { return nil, nil }

// Yangi skript işga tuşiruvçi ikkala sörovni ham berişi kerak: unutilsa query.privileged işlamaydi.
func TestScriptQueryRunnersPaired(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	total := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		count := func(re string) int { return len(regexp.MustCompile(re).FindAll(src, -1)) }
		plain, priv := count(`\bQuery(:| =)\s+s\.scriptQuery(Noting|Privileged)?\(`), count(`\bQueryPrivileged(:| =)\s+s\.scriptQueryPrivileged\(`)
		if plain != priv {
			t.Errorf("%s: scriptQuery %d, scriptQueryPrivileged %d", f, plain, priv)
		}
		total += plain
	}
	if total < 12 {
		t.Errorf("işga tuşiruvçilar topilmadi (%d) - qidiruv eskirgan", total)
	}
}
