package api

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
)

func catalogPrintFS(t *testing.T) fstest.MapFS {
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	var tpl bytes.Buffer
	if err := xlsx.Write(&tpl, "Blank", []string{"{title}"}, [][]xlsx.Cell{{{Text: "{price}"}, {Text: "{unit}"}}}); err != nil {
		t.Fatal(err)
	}
	return fstest.MapFS{
		"img/tag.xlsx":        &fstest.MapFile{Data: tpl.Bytes()},
		"catalogs/units.yaml": f("kind: catalog\nname: Units\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: code, type: string, length: 10}\n"),
		"catalogs/items.yaml": f(`kind: catalog
name: Items
attributes:
  - {name: title, type: string, length: 50}
  - {name: region, type: string, length: 10}
  - {name: unit, type: ref, ref: Catalog.Units}
  - {name: price, type: decimal, precision: 18, scale: 2}
  - {name: cost, type: decimal, precision: 18, scale: 2}
command_panel: {more: ["print:Tag"]}
form:
  html:
    - {name: Card, template: "<b>{{.Header.title}} {{index .Header \"unit.code\"}} [{{.Header.cost}}]</b>"}
print_forms:
  - {name: Simple, heading: "{title}: {unit.code} {words:price}"}
  - {name: Blank, template: img/tag.xlsx}
  - {name: Page, html: "<h1>{{.Header.title}}</h1>{{index .Header \"unit.code\"}} [{{.Header.cost}}]"}
  - name: Tag
    layout:
      columns: [40]
      areas:
        - name: tag
          rows: [{cells: [{text: "{title} {price} / {unit.code} [{cost}]"}]}]
  - name: Script
    layout:
      columns: [40]
      areas: [{name: tag, rows: [{cells: [{text: "{v}"}]}]}]
      script: |
        for i := 0; i < 3; i++ { sheet.put(layout.area("tag", {v: header.title + " " + string(i)})) }
`),
		"processors/pdf.yaml": f("kind: processor\nname: Pdf\nparams:\n  - {name: item, type: string, length: 40}\nscript_inline: |\n  f := print.pdf(\"Catalog.Items\", params.item, \"Tag\")\n  log(string(f.bytes[0:4]), f.name)\n"),
		"roles/north.yaml":    f("kind: role\nname: North\npermissions:\n  catalogs: {Items: [read], Units: [read]}\nrow_access:\n  catalogs:\n    Items:\n      - {field: region, user_attr: region}\nhidden_fields:\n  catalogs: {Items: [cost], Units: [code]}\n"),
		"roles/none.yaml":     f("kind: role\nname: None\npermissions:\n  catalogs: {Units: [read]}\n"),
	}
}

// O110: maʼlumotnoma elementining bosma şakli hujjatniki bilan bir xil yöldan - maket, skript, HTML, Excel, oddiy; huquqlar ham.
func TestPrintCatalog(t *testing.T) {
	onServers(t, catalogPrintFS(t), true, func(t *testing.T, ts *httptest.Server, srv *Server) {
		base := ts.URL + "/api/v1/"
		const pw = "correct-horse-1"
		must := func(token, method, path string, body any) map[string]any {
			t.Helper()
			code, m := rbacCall(t, method, base+path, token, body)
			if code >= 300 {
				t.Fatalf("%s %s: %d %v", method, path, code, m)
			}
			return m
		}
		must("", "POST", "auth/setup", map[string]any{"username": "pcboss", "password": pw})
		admin := rbacLogin(t, ts.URL, "pcboss", pw)
		must(admin, "POST", "users", map[string]any{"name": "pcnorth", "password": pw, "roles": []string{"North"}, "attrs": map[string]string{"region": "N"}})
		must(admin, "POST", "users", map[string]any{"name": "pcnone", "password": pw, "roles": []string{"None"}})
		north, none := rbacLogin(t, ts.URL, "pcnorth", pw), rbacLogin(t, ts.URL, "pcnone", pw)
		unit := must(admin, "POST", "catalogs/Units", map[string]any{"title": "dona", "code": "PCS"})["id"]
		item := func(region string) string {
			return must(admin, "POST", "catalogs/Items", map[string]any{"title": "Non", "region": region, "unit": unit, "price": "1500.00", "cost": "900.00"})["id"].(string)
		}
		id, south := item("N"), item("S")
		raw := func(token, path string) (int, []byte) {
			req, _ := http.NewRequest("GET", base+path, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			b, _ := io.ReadAll(resp.Body)
			return resp.StatusCode, b
		}
		text := func(m map[string]any) string {
			var out []string
			for _, r := range m["rows"].([]any) {
				for _, c := range r.(map[string]any)["cells"].([]any) {
					out = append(out, c.(map[string]any)["text"].(string))
				}
			}
			return strings.Join(out, "|")
		}
		at := "catalogs/Items/" + id + "/"
		if got := text(must(admin, "GET", at+"print-sheet?form=Tag&lang=ru", nil)); got != "Non 1 500,00 / PCS [900,00]" {
			t.Errorf("maket: %s", got)
		}
		if got := text(must(north, "GET", at+"print-sheet?form=Tag&lang=ru", nil)); got != "Non 1 500,00 /  []" {
			t.Errorf("yaşirin maydonlar: %s", got)
		}
		if got := text(must(admin, "GET", at+"print-sheet?form=Script", nil)); got != "Non 0|Non 1|Non 2" {
			t.Errorf("skript: %s", got)
		}
		if m := must(admin, "GET", at+"print-values?form=Simple&lang=ru", nil)["values"].(map[string]any); m["unit.code"] != "PCS" || !strings.Contains(fmt.Sprint(m["words:price"]), "ысяча") {
			t.Errorf("oddiy: %v", m)
		}
		for path, want := range map[string]string{
			"print.pdf?form=Tag": "%PDF-", "print.html?form=Page": "<h1>Non</h1>PCS [900", "form-html/Card": "<b>Non PCS [900"} {
			if code, b := raw(admin, at+path); code != 200 || !bytes.Contains(b, []byte(want)) {
				t.Errorf("%s: %d %.300s", path, code, b)
			}
		}
		if code, b := raw(north, at+"form-html/Card"); code != 200 || !bytes.Contains(b, []byte("<b>Non  []")) {
			t.Errorf("forma bloki yaşirin maydon bilan: %d %s", code, b)
		}
		_, b := raw(admin, at+"print/Blank.xlsx?lang=ru")
		if got, err := xlsx.Read(b, 10); err != nil || got[0][0] != "Non" || !strings.HasPrefix(got[1][0], "1500") || got[1][1] != "dona" {
			t.Errorf("Excel: %v %v", got, err)
		}
		// Huquqlar hujjatdagidek: turning özi yopiq - 403, qator doirasidan taşqari - 404, şakl yöq - 404.
		for _, p := range []string{"print-sheet?form=Tag", "print.pdf?form=Tag", "print.html?form=Page", "print-values?form=Simple", "print/Blank.xlsx"} {
			if code, b := raw(none, at+p); code != http.StatusForbidden {
				t.Errorf("huquqsiz %s: %d %s", p, code, b)
			}
			if code, b := raw(north, "catalogs/Items/"+south+"/"+p); code != http.StatusNotFound {
				t.Errorf("begona qator %s: %d %s", p, code, b)
			}
			if code, b := raw(admin, "catalogs/Units/"+unit.(string)+"/"+p); code != http.StatusNotFound {
				t.Errorf("şaklsiz %s: %d %s", p, code, b)
			}
		}
		if log := must(admin, "POST", "processors/Pdf/run", map[string]any{"params": map[string]any{"item": id}})["log"]; fmt.Sprint(log) != "[%PDF Tag.pdf]" {
			t.Errorf("print.pdf: %v", log)
		}
		// Konfigurator «Köriş»: oddiy şaklda yozuv va havola nomlari, foydalanuvçi nomidan - yaşirin maydonsiz.
		srv.SchemaDir = t.TempDir()
		pv := must(admin, "POST", "configurator/print-preview/catalog/Items/"+id+"?lang=ru", map[string]any{"user": "pcnorth", "form": map[string]any{"name": "New", "fields": []string{"title", "cost"}}})
		head := pv["record"].(map[string]any)["header"].(map[string]any)
		if head["title"] != "Non" || head["cost"] != nil || pv["refs"].(map[string]any)["Units"] == nil || fmt.Sprint(pv["hidden"]) != "[cost]" {
			t.Errorf("köriş: %v %v", head, pv["refs"])
		}
		// Metadata: UI menyuni şundan quradi.
		for _, c := range must(admin, "GET", "metadata", nil)["catalogs"].([]any) {
			m := c.(map[string]any)
			if n := len(m["print_forms"].([]any)); m["name"] == "Items" && n != 5 || m["name"] == "Units" && n != 0 {
				t.Errorf("metadata %v: %d şakl", m["name"], n)
			}
		}
	})
}

func TestPrintCatalog_SchemaErrors(t *testing.T) {
	src := string(catalogPrintFS(t)["catalogs/items.yaml"].Data)
	for name, c := range map[string][3]string{
		"sana yöq":    {"{title}: {unit.code}", "{date}: {unit.code}", "o'rinbosar {date}"},
		"raqam yöq":   {"[{cost}]\"", "[{number}]\"", "{number}"},
		"qism yöq":    {"{name: tag, rows: [{cells: [{text: \"{v}\"}]}]}", "{name: tag, each: rows, rows: [{cells: [{text: \"x\"}]}]}", "rows"},
		"notöğri yöl": {"{title}: {unit.code}", "{title}: {unit.zzz}", "zzz"},
		"panel":       {"print:Tag", "print:Nope", "print:Nope"},
	} {
		fs := catalogPrintFS(t)
		bad := strings.Replace(src, c[0], c[1], 1)
		if bad == src {
			t.Fatalf("%s: almaşmadi", name)
		}
		fs["catalogs/items.yaml"] = &fstest.MapFile{Data: []byte(bad)}
		if _, err := metadata.LoadFS(fs, "."); err == nil || !strings.Contains(err.Error(), c[2]) || !strings.Contains(err.Error(), "Catalog.Items") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Maʼlumotnomaning özida `number` va `date` nomli maydon bölişi mumkin; xususiyatlar esa JSON emas, "nom: qiymat" bölib çiqadi.
func TestPrintCatalog_OwnNames(t *testing.T) {
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	var tpl bytes.Buffer
	if err := xlsx.Write(&tpl, "Blank", []string{"{number}"}, [][]xlsx.Cell{{{Text: "{date}"}}, {{Text: "{props}"}}}); err != nil {
		t.Fatal(err)
	}
	fs := fstest.MapFS{
		"t/c.xlsx": &fstest.MapFile{Data: tpl.Bytes()},
		"charts_of_characteristics/props.yaml": f("kind: chart_of_characteristics\nname: Props\ncharacteristics:\n" +
			"  - {name: weight, type: decimal, precision: 10, scale: 1, synonyms: {ru: Вес}}\n  - {name: color, type: string, length: 20}\n"),
		"catalogs/contracts.yaml": f(`kind: catalog
name: Contracts
attributes:
  - {name: title, type: string, length: 50}
  - {name: number, type: string, length: 20}
  - {name: date, type: timestamp}
  - {name: props, type: ref, ref: ChartOfCharacteristics.Props}
print_forms:
  - {name: X, template: t/c.xlsx}
  - name: L
    layout:
      columns: [80]
      areas: [{name: a, rows: [{cells: [{text: "{number} [{props}]"}]}]}]
`),
	}
	onServers(t, fs, false, func(t *testing.T, ts *httptest.Server, _ *Server) {
		base := ts.URL + "/api/v1/catalogs/Contracts"
		for want, props := range map[string]any{"Вес: 1,5, color: qizil": map[string]any{"color": "qizil", "weight": "1.5"}, "": map[string]any{}} {
			_, c := doJSON(t, http.MethodPost, base, map[string]any{"title": "A", "number": "Ş-7", "date": "2026-05-06T14:35:00Z", "props": props})
			at := fmt.Sprintf("%s/%v/", base, c["id"])
			resp, err := http.Get(at + "print/X.xlsx?lang=ru")
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			got, err := xlsx.Read(b, 10)
			if err != nil || got[0][0] != "Ş-7" || got[1][0] != "06.05.2026 14:35" || want != "" && (len(got) < 3 || got[2][0] != want) || want == "" && len(got) > 2 {
				t.Errorf("Excel: %q %v", got, err)
			}
			_, m := doJSON(t, http.MethodGet, at+"print-sheet?form=L&lang=ru", nil)
			if text := m["rows"].([]any)[0].(map[string]any)["cells"].([]any)[0].(map[string]any)["text"]; text != "Ş-7 ["+want+"]" {
				t.Errorf("maket: %v", text)
			}
		}
	})
}
