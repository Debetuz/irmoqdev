package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// A1, ikkinçi röyxat (2026-12-27 dagi taşqi körik): rls_script_kinds_test.go da yöq skript turlari, ota guruh orqali
// hisob, nusxa datasetga yoziş, faqat yozadigan rol, katta harfli UUID atributi.

func rlsMoreReg(t *testing.T, extURL string) *metadata.SchemaRegistry {
	t.Helper()
	script := func(pad, tail string) string {
		return pad + strings.ReplaceAll(strings.TrimRight(rlsCount+tail, "\n"), "\n", "\n"+pad) + "\n"
	}
	doc := func(name, transport string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("kind: document\nname: " + name + "\nheader:\n  - {name: shop, type: ref, ref: Catalog.Shops}\n  - {name: note, type: string, length: 50, optional: true}\n" +
			"post_external:\n  transport: " + transport + "\n  timeout: 5s\n  result_fields: [note]\n  prepare: |\n" + script("    ", `request({url: "`+extURL+`", body: {seen: seen}})`) +
			"  finish: |\n" + script("    ", `result({note: seen})`))}
	}
	reg, err := metadata.LoadFS(fstest.MapFS{
		"app.yaml":             {Data: []byte("kind: app\nonec_sources:\n  - {name: buh, synonyms: {en: Buh}}\n")},
		"catalogs/shops.yaml":  {Data: []byte("kind: catalog\nname: Shops\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: region, type: string, length: 20}\n")},
		"documents/check.yaml": doc("Check", "server"),
		"documents/bill.yaml": {Data: []byte("kind: document\nname: Bill\nheader:\n  - {name: note, type: string, length: 50, optional: true}\n  - {name: onec_id, type: string, length: 36, optional: true}\n" +
			"based_on:\n  - onec: buh\n    object: Document_Счет\n    filter: Posted eq true\n    list: {number: Number, date: Date}\n    key: onec_id\n    missing: auto\n    script_inline: |\n" +
			script("      ", "fill.header.set({note: seen})"))},
		"processors/bg.yaml":   {Data: []byte("kind: processor\nname: Bg\nbackground: true\nscript_inline: |\n" + script("  ", "log(seen)"))},
		"processors/tool.yaml": {Data: []byte("kind: processor\nname: Tool\nai_tool: {description: counts shops, mode: read}\nscript_inline: |\n" + script("  ", "log(seen)"))},
		"processors/fill.yaml": {Data: []byte("kind: processor\nname: Fill\nparams:\n  - {name: whole, type: bool}\nscript_inline: |\n  q := params.whole ? query.privileged : query\n  out := []\n" +
			"  for r in q.run(\"SELECT s.title AS t FROM Catalog.Shops AS s\") {\n    out = append(out, {k: r.t})\n  }\n  catalogs.Shops.add({title: \"new\", region: \"north\"})\n  dataset.put(\"Plan\", out)\n")},
		"datasets/plan.yaml": {Data: []byte("kind: dataset\nname: Plan\nsource: script\nfields:\n  - {name: k, type: string, length: 50}\nmeasures:\n  n: COUNT(*)\n")},
		"http_services/hs.yaml": {Data: []byte("kind: http_service\nname: Hs\nhandlers:\n  - method: GET\n    path: count\n    script_inline: |\n" +
			script("      ", "respond(200, {seen: seen})"))},
		"roles/seller.yaml": {Data: []byte("kind: role\nname: Seller\npermissions:\n  catalogs: {\"*\": [read, write]}\n  documents: {\"*\": [read, write, post]}\n  processors: {\"*\": [run]}\n  http_services: {\"*\": [run]}\n" +
			"row_access:\n  catalogs:\n    Shops:\n      - {field: region, user_attr: region}\n")},
		"roles/writer.yaml": {Data: []byte("kind: role\nname: Writer\npermissions:\n  catalogs: {Shops: [write]}\n  processors: {\"*\": [run]}\n" +
			"row_access:\n  catalogs:\n    Shops:\n      - {field: region, value: north}\n")},
		"roles/caller.yaml": {Data: []byte("kind: role\nname: Caller\npermissions:\n  processors: {\"*\": [run]}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

type rlsMore struct {
	t     *testing.T
	ts    *httptest.Server
	srv   *Server
	admin string
	shop  string
	sent  map[string]any // taşqi xizmatga oxirgi yuborilgan tana
}

func (m *rlsMore) call(method, path, token string, body any) (int, map[string]any) {
	return rbacCall(m.t, method, m.ts.URL+path, token, body)
}

func (m *rlsMore) user(name string, attrs map[string]string, roles ...string) string {
	m.t.Helper()
	const pw = "correct-horse-1"
	if code, b := m.call("POST", "/api/v1/users", m.admin, map[string]any{"name": name, "password": pw, "roles": roles, "attrs": attrs}); code != http.StatusCreated {
		m.t.Fatalf("user %s: %d %v", name, code, b)
	}
	return rbacLogin(m.t, m.ts.URL, name, pw)
}

func newRLSMore(t *testing.T, open func(*metadata.SchemaRegistry, func(*Server)) *httptest.Server) *rlsMore {
	t.Helper()
	m := &rlsMore{t: t}
	ext := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		m.sent = nil
		_ = json.Unmarshal(b, &m.sent)
		_, _ = w.Write([]byte(`{"ok": true}`))
	}))
	t.Cleanup(ext.Close)
	authPath := filepath.Join(t.TempDir(), "auth.json")
	m.ts = open(rlsMoreReg(t, ext.URL), func(s *Server) { s.AuthPath = authPath; m.srv = s })
	const pw = "correct-horse-1"
	m.call("POST", "/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	m.admin = rbacLogin(t, m.ts.URL, "boss", pw)
	for title, region := range map[string]string{"N1": "north", "N2": "north", "S1": "south"} {
		_, b := m.call("POST", "/api/v1/catalogs/Shops", m.admin, map[string]any{"title": title, "region": region})
		if region == "south" {
			m.shop, _ = b["id"].(string)
		}
	}
	return m
}

func eachRLSMore(t *testing.T, run func(t *testing.T, m *rlsMore)) {
	t.Run("sqlite", func(t *testing.T) {
		run(t, newRLSMore(t, func(reg *metadata.SchemaRegistry, set func(*Server)) *httptest.Server {
			return testServerSQLiteReg(t, reg, nil, set)
		}))
	})
	t.Run("postgres", func(t *testing.T) {
		run(t, newRLSMore(t, func(reg *metadata.SchemaRegistry, set func(*Server)) *httptest.Server {
			return testServerPostgresReg(t, reg, nil, set)
		}))
	})
}

func TestRLS_MoreScriptKinds(t *testing.T) {
	eachRLSMore(t, func(t *testing.T, m *rlsMore) {
		one := &fake1CData{rows: map[string][]map[string]any{}}
		src := fake1CSync(t, one)
		one.set("Document_Счет", map[string]any{"Ref_Key": g(100), "Number": "1", "Date": "2026-03-10T15:00:00", "Posted": true, "DeletionMark": false})
		if code, b := m.call("PUT", "/api/v1/onec/sources/buh", m.admin, map[string]any{"url": src.URL + "/Buh"}); code != http.StatusOK {
			t.Fatalf("1C manzili: %d %v", code, b)
		}
		south := m.user("south", map[string]string{"region": "south"}, "Seller")
		for _, u := range []struct{ name, token, want string }{{"south", south, "1/3"}, {"boss", m.admin, "3/3"}} {
			check := func(kind string, code int, b map[string]any, v any) {
				t.Helper()
				if fmt.Sprint(v) != u.want {
					raw, _ := json.Marshal(b)
					t.Errorf("%s, %s: %v (kutilgan %s): %d %s", u.name, kind, v, u.want, code, raw)
				}
			}
			code, b := m.call("POST", "/api/v1/processors/Bg/run", u.token, map[string]any{"params": map[string]any{}})
			job, _ := b["job"].(string)
			var seen any
			for i := 0; i < 100 && job != "" && seen == nil; i++ {
				time.Sleep(20 * time.Millisecond)
				code, b = m.call("GET", "/api/v1/background/"+job, u.token, nil)
				raw, _ := json.Marshal(b)
				if s := regexp.MustCompile(`"(\d+/\d+)"`).FindSubmatch(raw); s != nil {
					seen = string(s[1])
				}
			}
			check("fon işi", code, b, seen)

			code, b = m.call("POST", "/api/v1/documents/Bill/based-on", u.token, map[string]any{"onec": "buh", "object": "Document_Счет", "key": g(100)})
			h, _ := b["header"].(map[string]any)
			check("1C hujjati asosida", code, b, h["note"])

			// Ötkazişning bir qismi: taşqi xizmatga ketadigan maʼlumot kim ötkazganiga bog'liq emas.
			code, b = m.call("POST", "/api/v1/documents/Check", m.admin, map[string]any{"header": map[string]any{"shop": m.shop}, "sections": map[string]any{}})
			id, _ := b["id"].(string)
			if id == "" {
				t.Fatalf("Check: %d %v", code, b)
			}
			m.sent = nil
			if code, b := m.call("POST", "/api/v1/documents/Check/"+id+"/post", u.token, map[string]any{}); code != http.StatusOK || fmt.Sprint(m.sent["seen"]) != "3/3" {
				t.Errorf("%s, post_external prepare: %v (3/3 kutilgan): %d %v", u.name, m.sent, code, b)
			}
			if _, b := m.call("GET", "/api/v1/documents/Check/"+id, m.admin, nil); fmt.Sprint(b["header"].(map[string]any)["note"]) != "3/3" {
				t.Errorf("%s, post_external finish: %v", u.name, b["header"])
			}
		}

		// HTTP xizmat va 1C dan ommaviy yuklaş çeklangan foydalanuvçiga umuman oçilmaydi.
		if code, b := m.call("GET", "/hs/Hs/count", m.admin, nil); fmt.Sprint(b["seen"]) != "3/3" {
			t.Errorf("HTTP xizmat, administrator: %d %v", code, b)
		}
		if code, b := m.call("GET", "/hs/Hs/count", south, nil); code != http.StatusForbidden {
			t.Errorf("HTTP xizmat, çeklangan: %d %v", code, b)
		}
		if code, b := m.call("POST", "/api/v1/documents/Bill/onec-sync", south, map[string]any{"onec": "buh", "object": "Document_Счет", "from": "2026-03-01", "to": "2026-03-31"}); code != http.StatusForbidden {
			t.Errorf("1C dan yuklaş, çeklangan: %d %v", code, b)
		}

		reg := m.srv.reg()
		p := &principal{Name: "south", Roles: []string{"Seller"}, Attrs: map[string]string{"region": "south"}, defs: []*metadata.RoleDef{reg.Roles["Seller"]}}
		out, err := (&aiSession{s: m.srv, p: p, reg: reg}).runProcessorTool(context.WithValue(context.Background(), principalKey{}, p), reg.Processors["Tool"], json.RawMessage(`{}`))
		if err != nil || !strings.Contains(out, `1/3`) {
			t.Errorf("SI asbobi: %s %v", out, err)
		}
	})
}

// Nusxa dataset hamma uçun bitta: çeklangan foydalanuvçi uni faqat öz qatorlari bilan almaştirib qöymaydi.
func TestRLS_DatasetPut(t *testing.T) {
	eachRLSMore(t, func(t *testing.T, m *rlsMore) {
		plan := func() string {
			t.Helper()
			code, b := m.call("POST", "/api/v1/bi/datasets/Plan/query", m.admin, map[string]any{"measures": []string{"n"}})
			raw, _ := json.Marshal(b["rows"])
			if code != http.StatusOK {
				t.Fatalf("Plan: %d %v", code, b)
			}
			return string(raw)
		}
		shops := func() int { _, l := rbacCallArr(t, m.ts.URL+"/api/v1/catalogs/Shops", m.admin); return len(l) }
		run := func(token string, whole bool) (int, map[string]any) {
			return m.call("POST", "/api/v1/processors/Fill/run", token, map[string]any{"params": map[string]any{"whole": whole}})
		}
		if code, b := run(m.admin, false); code != http.StatusOK || !strings.Contains(fmt.Sprint(b["log"]), "3 qator") {
			t.Fatalf("administrator: %d %v", code, b)
		}
		south := m.user("south", map[string]string{"region": "south"}, "Seller")
		before, n := plan(), shops()
		code, b := run(south, false)
		if msg := fmt.Sprint(b["error"]); code == http.StatusOK || !strings.Contains(msg, "Dataset.Plan") || !strings.Contains(msg, "query.privileged") {
			t.Errorf("çeklangan foydalanuvçi: %d %v", code, b)
		}
		if got := plan(); got != before || shops() != n {
			t.Errorf("rad etilgan işlov yozdi: dataset %s -> %s, dökonlar %d -> %d", before, got, n, shops())
		}
		if code, b := run(south, true); code != http.StatusOK || !strings.Contains(plan(), "4") {
			t.Errorf("query.privileged bilan: %d %v %s", code, b, plan())
		}
	})
}

// Rolda obyektga faqat `write` bölsa ham skript uning qoidasi doirasida öqiydi (avval heç narsa körmasdi).
func TestRLS_WriteOnlyRole(t *testing.T) {
	eachRLSMore(t, func(t *testing.T, m *rlsMore) {
		for _, u := range []struct {
			name  string
			roles []string
			want  string
		}{{"writer", []string{"Writer"}, "2/3"}, {"caller", []string{"Caller"}, "3/3"}, {"both", []string{"Writer", "Caller"}, "2/3"}, {"mixed", []string{"Writer", "Seller"}, "1/3"}} {
			tok := m.user(u.name, map[string]string{"region": "south"}, u.roles...)
			if code, b := m.call("POST", "/api/v1/processors/Tool/run", tok, map[string]any{"params": map[string]any{}}); fmt.Sprint(b["log"]) != "["+u.want+"]" {
				t.Errorf("%s: %d %v (kutilgan %s)", u.name, code, b, u.want)
			}
		}
	})
}

// query.account: guruh çeklangan foydalanuvçiga yaşirin bölsa ham hisob ötkazişdagi bilan bir xil. Faqat hisob ID'si qaytadi.
func TestRLS_AccountThroughHiddenGroup(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"charts/main.yaml": {Data: []byte("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: goods, code: \"2910\", title: G}\n  - {name: other, code: \"2990\", title: O}\n")},
		"catalogs/items.yaml": {Data: []byte("kind: catalog\nname: Items\nhierarchical: true\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: region, type: string, length: 20, optional: true}\n" +
			"  - {name: account, type: ref, ref: ChartOfAccounts.Main, optional: true}\n")},
		"processors/acc.yaml": {Data: []byte("kind: processor\nname: Acc\nscript_inline: |\n  for it in query.find(\"Catalog.Items\", {title: \"item\"}) {\n    log(query.account(\"Catalog.Items\", it.id, \"account\", \"other\"))\n" +
			"    log(query.privileged.account(\"Catalog.Items\", it.id, \"account\", \"other\"))\n  }\n")},
		"roles/seller.yaml": {Data: []byte("kind: role\nname: Seller\npermissions:\n  catalogs: {\"*\": [read, write]}\n  processors: {\"*\": [run]}\nrow_access:\n  catalogs:\n    Items:\n      - {field: region, value: north}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	authPath := filepath.Join(t.TempDir(), "auth.json")
	m := &rlsMore{t: t, ts: testServerSQLiteReg(t, reg, nil, func(s *Server) { s.AuthPath = authPath })}
	const pw = "correct-horse-1"
	m.call("POST", "/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	m.admin = rbacLogin(t, m.ts.URL, "boss", pw)
	goods := reg.ChartsOfAccounts["Main"].AccountID("goods").String()
	_, group := m.call("POST", "/api/v1/catalogs/Items", m.admin, map[string]any{"title": "group", "is_group": true, "account": goods})
	if code, b := m.call("POST", "/api/v1/catalogs/Items", m.admin, map[string]any{"title": "item", "region": "north", "parent": group["id"]}); code != http.StatusCreated {
		t.Fatalf("item: %d %v", code, b)
	}
	for name, token := range map[string]string{"boss": m.admin, "north": m.user("north", nil, "Seller")} {
		code, b := m.call("POST", "/api/v1/processors/Acc/run", token, map[string]any{"params": map[string]any{}})
		if got := fmt.Sprint(b["log"]); got != fmt.Sprint([]string{goods, goods}) {
			t.Errorf("%s: %d %s (kutilgan ikki marta %s)", name, code, got, goods)
		}
	}
}

// Havola maydonidagi atribut katta harfda yozilgan bölsa ham bir xil doira: bazadagi UUID kiçik harfda.
func TestRLS_UpperCaseRefAttr(t *testing.T) {
	reg := demoSchema(t)
	id := "0198a1b2-0000-7000-8000-00000000abcd"
	p := &principal{Attrs: map[string]string{"customer": strings.ToUpper(id), "item": strings.ToUpper(id)}, defs: []*metadata.RoleDef{reg.Roles["RegionalSeller"]}}
	sc := p.scope(metadata.PermDocuments, "Sale", metadata.ActionRead)
	if fmt.Sprint(sc.sets) != fmt.Sprint([][]rowCond{{{"customer", id}}}) || !sc.matches(map[string]any{"customer": id}) {
		t.Errorf("Sale doirasi: %+v", sc)
	}
	// Matn maydonida harf almaştirilmaydi.
	kinds := rlsKindsReg(t)
	p = &principal{Attrs: map[string]string{"region": "South"}, defs: []*metadata.RoleDef{kinds.Roles["Seller"]}}
	if sc := p.scope(metadata.PermCatalogs, "Shops", metadata.ActionRead); fmt.Sprint(sc.sets) != "[[{region South}]]" {
		t.Errorf("Shops doirasi: %+v", sc)
	}
}
