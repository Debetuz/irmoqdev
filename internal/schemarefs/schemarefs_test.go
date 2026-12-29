package schemarefs

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/internal/schemacheck"
	"github.com/Debetuz/irmoqdev/metadata"
)

func reader(files map[string]string) ([]string, func(string) ([]byte, error)) {
	var names []string
	for p := range files {
		names = append(names, p)
	}
	sort.Strings(names)
	return names, func(p string) ([]byte, error) {
		if c, ok := files[p]; ok {
			return []byte(c), nil
		}
		return nil, fs.ErrNotExist
	}
}

func TestFind_Kinds(t *testing.T) {
	files, read := reader(map[string]string{
		"catalogs/sale.yaml": "kind: catalog\nname: Sale\nsynonyms: {en: \"Sale\"}\n",
		"documents/sale.yaml": "kind: document\nname: Sale\nheader:\n  - {name: Sale, type: ref, ref: Catalog.Sale}\npost_registers: [Sale, Stock]\n" +
			"based_on:\n  - source: Sale\n    script_inline: |\n      movements.Sale.add({x: header.Sale})\n      q := query.run(\"SELECT * FROM Document.Sale.rows, Register.Sale\")\n" +
			"      s := \"Sale\"\n      r := onec_ref(\"Sale\", 1)\n",
		"roles/r.yaml": "kind: role\nname: R\npermissions:\n  documents:\n    Sale: [read]\n  catalogs: {Sale: [read]}\n",
	})
	at := func(kind string, sure bool) string {
		var out []string
		for _, u := range Find(files, read, kind, "Sale") {
			if u.Sure == sure {
				out = append(out, strings.TrimSuffix(filepath.Base(u.Path), ".yaml")+":"+u.Text)
			}
		}
		return strings.Join(out, "\n")
	}
	for kind, want := range map[string][]string{
		"catalog":  {"sale:- {name: Sale, type: ref, ref: Catalog.Sale}", "sale:r := onec_ref(\"Sale\", 1)", "r:catalogs: {Sale: [read]}"},
		"document": {"sale:- source: Sale", "sale:q := query.run(\"SELECT * FROM Document.Sale.rows, Register.Sale\")", "r:Sale: [read]"},
		"register": {"sale:post_registers: [Sale, Stock]", "sale:movements.Sale.add({x: header.Sale})", "sale:q := query.run(\"SELECT * FROM Document.Sale.rows, Register.Sale\")"},
	} {
		got := at(kind, true)
		if strings.Count(got, "\n")+1 != len(want) {
			t.Errorf("%s: %d ta joy kutilgan, olindi:\n%s", kind, len(want), got)
		}
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q topilmadi:\n%s", kind, w, got)
			}
		}
		if m := at(kind, false); !strings.Contains(m, "s := \"Sale\"") {
			t.Errorf("%s: skriptdagi matn ehtimol bölişi kerak:\n%s", kind, m)
		}
	}
}

func TestReplace_KeepsText(t *testing.T) {
	files, read := reader(map[string]string{"p.yaml": "# izoh  Document.Sale\r\na:   Document.Sale   # Sale\r\n"})
	out, err := Replace(read, Find(files, read, "document", "Sale"), "Sale", "Shipment")
	if err != nil || string(out["p.yaml"]) != "# izoh  Document.Shipment\r\na:   Document.Shipment   # Sale\r\n" {
		t.Fatalf("%v %q", err, out["p.yaml"])
	}
	if got, ok := SetName([]byte("kind: x\nname: \"Sale\"  # nom\n"), "Order"); !ok || string(got) != "kind: x\nname: \"Order\"  # nom\n" {
		t.Fatalf("%v %q", ok, got)
	}
}

var folderKind = map[string]string{"catalogs": "catalog", "documents": "document", "registers": "register", "charts": "chart_of_accounts",
	"accounting_registers": "accounting_register", "information_registers": "information_register", "subconto_types": "subconto_type", "reports": "report",
	"dashboards": "dashboard", "tasks": "task", "processors": "processor", "charts_of_characteristics": "chart_of_characteristics",
	"charts_of_calculations": "chart_of_calculations", "calculation_registers": "calculation_register", "chart_of_accounts_mappings": "chart_of_accounts_mapping",
	"roles": "role", "journals": "journal", "subsystems": "subsystem", "http_services": "http_service",
	"datasets": "dataset", "bi_charts": "chart", "exchange_plans": "exchange_plan", "scheduled": "scheduled_job", "updates": "update_handler",
	"extensions": "document_extension"}

// Töliq sverka: repodagi har konfiguratsiyada har obyekt nomi almaştiriladi - faqat aniq havolalar bilan sxema
// yuklanişi va skriptlar tekşiruvdan ötişi kerak. Qamralmagan kalit şu yerda çiqadi.
func TestRename_AllObjectsInRepo(t *testing.T) {
	dirs := []string{"../../cmd/irmoqdemo/schema"}
	for _, pat := range []string{"../../configs/*", "../../examples/*", "../../examples/*/schema"} {
		m, _ := filepath.Glob(pat)
		dirs = append(dirs, m...)
	}
	var renamed, configs atomic.Int32
	t.Run("all", func(t *testing.T) {
		for _, dir := range dirs {
			t.Run(filepath.Base(dir), func(t *testing.T) {
				t.Parallel()
				if n := renameAll(t, dir); n > 0 {
					renamed.Add(int32(n))
					configs.Add(1)
				}
			})
		}
	})
	if renamed.Load() < 300 || configs.Load() < 8 {
		t.Fatalf("kam tekşirildi: %d obyekt, %d konfiguratsiya", renamed.Load(), configs.Load())
	}
}

// renameAll - bitta konfiguratsiyaning har obyekti (navbat bilan); tekşirilgan obyektlar soni.
func renameAll(t *testing.T, dir string) (renamed int) {
	fsys, err := schemacheck.DirFS(dir)
	if err != nil {
		return 0
	}
	reg, err := metadata.LoadFS(fsys, ".")
	if err != nil || len(reg.Documents)+len(reg.Catalogs) == 0 {
		return 0 // qatlam yoki konfiguratsiya emas
	}
	content := map[string]string{}
	files := Files(fsys)
	for _, p := range files {
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			t.Fatal(err)
		}
		content[p] = string(b)
	}
	_, read := reader(content)
	for _, def := range files {
		kind := folderKind[strings.SplitN(def, "/", 2)[0]]
		var head struct {
			Kind string `yaml:"kind"`
			Name string `yaml:"name"`
		}
		if kind == "" || yaml.Unmarshal([]byte(content[def]), &head) != nil || head.Kind != kind {
			continue
		}
		var sure []Usage
		for _, u := range Find(files, read, kind, head.Name) {
			if u.Sure {
				sure = append(sure, u)
			} else {
				t.Logf("%s %s: ehtimol %s:%d %s", kind, head.Name, u.Path, u.Line, u.Text)
			}
		}
		newName := "Zz" + head.Name
		changed, err := Replace(read, sure, head.Name, newName)
		if err != nil {
			t.Fatal(err)
		}
		src := []byte(content[def])
		if c, ok := changed[def]; ok {
			src = c
		}
		src, ok := SetName(src, newName)
		if !ok {
			t.Fatalf("%s: nom almaştirilmadi", def)
		}
		changed[def] = src
		over := fstest.MapFS{}
		var only []string // skriptlar faqat özgargan fayllarda: qolganlari schemacheck testida toza
		for p, c := range changed {
			over[p] = &fstest.MapFile{Data: c}
			only = append(only, p)
		}
		renamed++
		for _, p := range schemacheck.Check(metadata.NewOverlayFS(fsys, over), only...) {
			t.Errorf("%s %s -> %s: %s:%d %s", kind, head.Name, newName, p.Path, p.Line, p.Message)
		}
	}
	return renamed
}

func TestExcerpt(t *testing.T) {
	long := "    hides: [" + strings.Repeat("Catalog.Biror, ", 20) + "Register.Stock]"
	for _, c := range []struct {
		line string
		col  int
	}{{"  post: [Stock]", 10}, {"Stock", 1}, {long, strings.Index(long, "Stock") + 1}} {
		text, at := Excerpt(c.line, c.col)
		if r := []rune(text); at+5 > len(r) || string(r[at:at+5]) != "Stock" || len(r) > 302 {
			t.Errorf("%q: %q, at=%d", c.line, text, at)
		}
	}
}
