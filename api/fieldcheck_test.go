package api

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/internal/schemacheck"
	"github.com/Debetuz/irmoqdev/metadata"
)

// `irmoq check` maydon nomini schemacheck.FieldsAt röyxati böyiça tekşiradi. Röyxat bajaruvçi beradigan kalitlardan ajralsa,
// yolğon ogohlantiriş çiqadi yoki xato jim ötadi - şuning uçun har joyda kalitlarni skriptning özi aytadi.
func TestFieldsMatchRunners(t *testing.T) {
	dump := func(expr string) string {
		return fmt.Sprintf("s := \"\"\nfor k, v in %s { s += k + \" \" }\nreject(\"<\" + s + \">\")\n", expr)
	}
	in := func(n int, src string) string {
		return strings.ReplaceAll("\n"+strings.TrimSpace(src), "\n", "\n"+strings.Repeat(" ", n)) + "\n"
	}
	head := `kind: document
name: %s
header:
  - {name: note, type: string, length: 20, optional: true}
  - {name: item, type: ref, ref: Catalog.Items}
  - {name: sign, type: string, length: 20, optional: true}
tabular_sections:
  goods:
    - {name: item, type: ref, ref: Catalog.Items}
    - {name: qty, type: decimal, precision: 12, scale: 3}
numbering: {prefix: "%s-", length: 6}
states: [draft, done]
`
	fsys := fstest.MapFS{"catalogs/items.yaml": {Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"catalogs/bad.yaml":  {Data: []byte("kind: catalog\nname: Bad\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: rate, type: int}\nbefore_write: |" + in(2, dump("object")))},
		"catalogs/keep.yaml": {Data: []byte("kind: catalog\nname: Keep\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: rate, type: int, optional: true}\nbefore_delete: |" + in(2, dump("object")))},
		"processors/p.yaml":  {Data: []byte("kind: processor\nname: P\nparams:\n  - {name: a, type: string, length: 5}\n  - {name: b, type: int, optional: true}\nscript_inline: |" + in(2, dump("params")))},
	}
	doc := func(name, tail string) {
		fsys["documents/"+strings.ToLower(name)+".yaml"] = &fstest.MapFile{Data: []byte(fmt.Sprintf(head, name, name) + tail)}
	}
	ext := func(prepare string) string {
		return "post_external:\n  result_fields: [sign]\n  prepare: |" + in(4, prepare) + "  finish: |\n    result({sign: \"x\"})\n"
	}
	doc("Plain", "")
	doc("PostH", "script_inline: |"+in(2, dump("header")))
	doc("PostR", "script_inline: |"+in(2, dump("goods[0]")))
	doc("WriteH", "before_write: |"+in(2, dump("object")))
	doc("WriteR", "before_write: |"+in(2, dump("goods[0]")))
	doc("AskH", "post_question: |"+in(2, dump("object")))
	doc("AskR", "post_question: |"+in(2, dump("goods[0]")))
	doc("DelH", "before_delete: |"+in(2, dump("object")))
	doc("DelR", "before_delete: |"+in(2, dump("goods[0]")))
	doc("UnpH", "before_unpost: |"+in(2, dump("object")))
	doc("UnpR", "before_unpost: |"+in(2, dump("goods[0]")))
	doc("OpenH", "on_open: |"+in(2, dump("header")))
	doc("OpenR", "on_open: |"+in(2, dump("section_rows(\"goods\")[0]")))
	doc("ExtH", ext(dump("object")))
	doc("ExtR", ext(dump("goods[0]")))
	doc("FillH", "based_on:\n  - source: Plain\n    script_inline: |"+in(6, dump("source")))
	doc("FillR", "based_on:\n  - source: Plain\n    script_inline: |"+in(6, dump("goods[0]")))
	sheet := func(script string) string {
		return "print_forms:\n  - name: S\n    layout:\n      columns: [80]\n      areas:\n        - name: a\n          rows:\n            - cells: [{text: \"{x}\"}]\n      script: |" + in(8, script)
	}
	doc("PrintH", sheet(dump("header")))
	doc("PrintR", sheet(dump("goods[0]")))
	reg, err := metadata.LoadFS(fsys, ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, nil, nil)
	base := ts.URL + "/api/v1/"

	keys := func(name string, body map[string]any) []string {
		t.Helper()
		_, list, ok := strings.Cut(fmt.Sprint(body), "<")
		list, _, ok2 := strings.Cut(list, ">")
		if !ok || !ok2 {
			t.Fatalf("%s: skript kalitlarni aytmadi: %v", name, body)
		}
		out := strings.Fields(list)
		slices.Sort(out)
		return out
	}
	same := func(name string, got, want []string) {
		t.Helper()
		want = slices.Clone(want)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s: skript kördi %v, tekşiruv biladi %v", name, got, want)
		}
	}

	_, item := doJSON(t, http.MethodPost, base+"catalogs/Items", map[string]any{"title": "A"})
	body := map[string]any{"header": map[string]any{"item": item["id"]}, "sections": map[string]any{"goods": []map[string]any{{"item": item["id"], "qty": "1"}}}}
	create := func(name string) map[string]any {
		_, d := doJSON(t, http.MethodPost, base+"documents/"+name, body)
		return d
	}
	post := func(name string) map[string]any {
		_, d := doJSON(t, http.MethodPost, fmt.Sprintf("%sdocuments/%s/%v/post", base, name, create(name)["id"]), map[string]any{"interactive": true})
		return d
	}
	sheetOf := func(name string) map[string]any {
		_, d := doJSON(t, http.MethodGet, fmt.Sprintf("%sdocuments/%s/%v/print-sheet?form=S", base, name, create(name)["id"]), nil)
		return d
	}
	fill := func(name string) map[string]any {
		_, d := doJSON(t, http.MethodPost, base+"documents/"+name+"/based-on", map[string]any{"source": "Plain", "source_id": create("Plain")["id"]})
		return d
	}
	mark := func(name string) map[string]any {
		_, d := doJSON(t, http.MethodPost, fmt.Sprintf("%sdocuments/%s/%v/deletion-mark", base, name, create(name)["id"]), map[string]any{"deleted": true})
		return d
	}
	unpost := func(name string) map[string]any {
		at := fmt.Sprintf("%sdocuments/%s/%v/", base, name, create(name)["id"])
		if resp, d := doJSON(t, http.MethodPost, at+"post", map[string]any{}); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %v", name, resp.StatusCode, d)
		}
		_, d := doJSON(t, http.MethodPost, at+"unpost", nil)
		return d
	}
	open := func(name string) map[string]any {
		_, d := doJSON(t, http.MethodPost, base+"documents/"+name+"/on-open", map[string]any{"header": map[string]any{"note": "", "item": item["id"], "sign": "", "date": "2026-03-01T10:00:00Z"},
			"sections": body["sections"]})
		return d
	}
	for _, c := range []struct {
		name, key, parent string
		run               func(string) map[string]any
	}{
		{"Post", "script_inline", "", post}, {"Write", "before_write", "", create}, {"Ask", "post_question", "", post},
		{"Del", "before_delete", "", mark}, {"Unp", "before_unpost", "", unpost}, {"Open", "on_open", "", open},
		{"Ext", "prepare", "post_external", post}, {"Fill", "script_inline", "based_on", fill}, {"Print", "script", "layout", sheetOf},
	} {
		pl := schemacheck.FieldsAt(reg, schemacheck.Where{Kind: "document", Name: c.name + "H", Parent: c.parent, Key: c.key, Source: "Plain"})
		for _, s := range pl.Vars {
			same(c.name+" sarlavha", keys(c.name+"H", c.run(c.name+"H")), s.Names)
		}
		rows := pl.Rows["goods"]
		if rows == nil {
			rows = pl.Sections["goods"] // section_rows("goods")
		}
		same(c.name+" qator", keys(c.name+"R", c.run(c.name+"R")), rows.Names)
	}
	_, d := doJSON(t, http.MethodPost, base+"catalogs/Bad", map[string]any{"title": "A", "rate": 1})
	same("maʼlumotnoma", keys("Bad", d), schemacheck.FieldsAt(reg, schemacheck.Where{Kind: "catalog", Name: "Bad", Key: "before_write"}).Vars["object"].Names)
	_, kept := doJSON(t, http.MethodPost, base+"catalogs/Keep", map[string]any{"title": "A"})
	_, d = doJSON(t, http.MethodPost, fmt.Sprintf("%scatalogs/Keep/%v/deletion-mark", base, kept["id"]), map[string]any{"deleted": true})
	same("maʼlumotnomani öçiriş", keys("Keep", d), schemacheck.FieldsAt(reg, schemacheck.Where{Kind: "catalog", Name: "Keep", Key: "before_delete"}).Vars["object"].Names)
	_, d = doJSON(t, http.MethodPost, base+"processors/P/run", map[string]any{"params": map[string]any{"a": "x"}})
	same("işlov", keys("P", d), schemacheck.FieldsAt(reg, schemacheck.Where{Kind: "processor", Name: "P", Key: "script_inline"}).Vars["params"].Names)

	failed := func(err error) map[string]any { return map[string]any{"error": fmt.Sprint(err)} }
	_, err = businesslogic.RunHTTPService(reg, businesslogic.HTTPServiceContext{Service: &metadata.HTTPServiceDef{Name: "S"}, Handler: &metadata.HTTPHandlerDef{TengoScript: dump("request")}})
	same("HTTP servis", keys("request", failed(err)), schemacheck.FieldsAt(reg, schemacheck.Where{Kind: "http_service", Name: "S", Key: "script_inline"}).Vars["request"].Names)
	_, err = businesslogic.RunExternalFinish(reg, dump("response"), businesslogic.HookContext{Name: "ExtH"}, businesslogic.ExternalResponse{Status: 200}, []string{"sign"})
	same("taşqi çaqiruv javobi", keys("response", failed(err)), schemacheck.FieldsAt(reg, schemacheck.Where{Kind: "document", Name: "ExtH", Parent: "post_external", Key: "finish"}).Vars["response"].Names)
}

// Mapping skriptidagi `entry` da manba registrning resurslari ham bor: tekşiruv ularni yöq demasin.
func TestFieldsMatchRunners_MappingEntry(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"charts/main.yaml":               rvFile("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: a, code: \"5010\", title: A}\n  - {name: b, code: \"8500\", title: B}\n"),
		"charts/target.yaml":             rvFile("kind: chart_of_accounts\nname: Target\naccounts:\n  - {name: x, code: \"100\", title: X}\n  - {name: y, code: \"200\", title: Y}\n"),
		"accounting_registers/main.yaml": rvFile("kind: accounting_register\nname: Journal\nchart: Main\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n"),
		"mappings/m.yaml": rvFile("kind: chart_of_accounts_mapping\nname: M\nsource_chart: Main\ntarget_chart: Target\nentries:\n  - source: [a]\n    target: x\n" +
			"    script_inline: |\n      s := \"\"\n      for k, v in entry { s += k + \" \" }\n      reject(\"<\" + s + \">\")\n  - {source: [b], target: y}\n"),
		"documents/entry.yaml": rvFile("kind: document\nname: Entry\nheader:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\npost_ledgers: [Journal]\nscript_inline: |\n  entries.Journal.add({debit: \"a\", credit: \"b\", amount: decimal(header.amount)})\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, fixedNow, nil)
	base := ts.URL + "/api/v1/"
	_, d := doJSON(t, http.MethodPost, base+"documents/Entry", map[string]any{"header": map[string]any{"amount": "5.00"}})
	if resp, b := doJSON(t, http.MethodPost, base+fmt.Sprintf("documents/Entry/%v/post", d["id"]), map[string]any{"period": "2026-07-05T09:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("ötkaziş: %d %v", resp.StatusCode, b)
	}
	_, b := doJSON(t, http.MethodGet, base+"chart-mappings/M/translate?ledger=Journal", nil)
	_, list, _ := strings.Cut(fmt.Sprint(b["untranslated"]), "<")
	list, _, _ = strings.Cut(list, ">")
	got := strings.Fields(list)
	want := slices.Clone(schemacheck.FieldsAt(reg, schemacheck.Where{Kind: "chart_of_accounts_mapping", Name: "M", Parent: "entries", Key: "script_inline"}).Vars["entry"].Names)
	slices.Sort(got)
	slices.Sort(want)
	if len(got) == 0 || !slices.Equal(got, want) {
		t.Errorf("skript kördi %v, tekşiruv biladi %v (%v)", got, want, b)
	}
}
