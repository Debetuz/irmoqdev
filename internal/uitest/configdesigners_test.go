package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Dizaynerlar (rol, maydonlar, hisobot, forma, röyxat, buyruqlar, jurnal, huquqlar, sinonim, yordam) boşqa oynada özgargan
// qismni öçirmaydi: saqlaş rad etiladi, tahrir ekranda qoladi. Ziddiyatsiz ketma-ket saqlaş esa ötadi (O114).
func TestUI_ConfigDesignersStale(t *testing.T) {
	a := errAppWith(t, map[string]string{})
	write := func(rel, text string) {
		t.Helper()
		file := filepath.Join(a.schema, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(file), 0o755)
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(a.schema, filepath.FromSlash(rel)))
		return string(b)
	}
	write("documents/opened.yaml", openedDoc)
	write("roles/uiseller.yaml", "kind: role\nname: UiSeller\npermissions:\n  documents:\n    Opened: [read]\n")
	write("reports/uirep.yaml", "kind: report\nname: UiRep\ntitle: Bir\nquery: SELECT o.note AS n FROM Document.Opened AS o\n")
	write("journals/uijournal.yaml", "kind: journal\nname: UiJournal\ndocuments: [Opened]\ncolumns: [note]\n")
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	p.expectError("409")

	for _, c := range []struct {
		name, open, ready, model, edit, save string
		file, mine, from, to                 string // mine - saqlangaç faylda bölişi kerak; from -> to - boşqa oynaning özgarişi
	}{
		{"rol", `openRoleDesigner("UiSeller")`, `roled?.name === "UiSeller"`, `roled`, `roled.system = roled.system.length ? [] : ["query"]`, `saveRoleDesigner()`,
			"roles/uiseller.yaml", "- query", "- read", "- write"},
		{"maydonlar", `openFieldsEditor("document", "Opened")`, `fe?.name === "Opened"`, `fe`, `fe.fields[0].length += 1`, `saveFieldsEditor()`,
			"documents/opened.yaml", "length: 61", "length: 63", "length: 70"},
		{"hisobot", `openReportDesigner("UiRep")`, `rd?.name === "UiRep"`, `rd`, `rd.p.title += "!"`, `saveReportDesigner()`,
			"reports/uirep.yaml", "title: Bir!", "title: Bir!", "title: Begona"},
		{"forma", `openFormDesigner("document", "Opened")`, `ft?.name === "Opened"`, `ft`, `ft.layout.push({kind: "label", text: "L" + ft.layout.length})`, `ftSave()`,
			"documents/opened.yaml", "label: L", "label: L", "label: B"},
		{"röyxat", `openListFormDesigner("document", "Opened")`, `lf?.cols.length > 1`, `lf`, `lf.hidden.has("note") ? lf.hidden.delete("note") : lf.hidden.add("note")`, `lfSave()`,
			"documents/opened.yaml", "list_form:", "\nlist_form:\n", "\nlist_form:\n  page_size: 7\n"},
		{"buyruqlar", `openCmdPanelDesigner("document", "Opened")`, `cp?.cmds.length > 1`, `cp`, `cp.hidden.has("copy") ? cp.hidden.delete("copy") : cp.hidden.add("copy")`, `cpSave()`,
			"documents/opened.yaml", "command_panel:", "\ncommand_panel:\n", "\ncommand_panel:\n  begona: 1\n"},
		{"jurnal", `openJournalDesigner("UiJournal")`, `jd?.name === "UiJournal"`, `jd`, `jd.props.date_only = !jd.props.date_only`, `jdSave()`,
			"journals/uijournal.yaml", "date_only: true", "date_only: true\n", ""},
	} {
		dialogs := len(p.dialogs())
		p.do(c.open)
		p.until(c.name+" oçildi", c.ready)
		p.do(`(() => { ` + c.edit + `; ` + c.model + `.dirty = true; })()`)
		p.do(c.save)
		if d := p.dialogs(); len(d) != dialogs || !strings.Contains(read(c.file), c.mine) || p.str(c.model+`.dirty`) != "false" {
			t.Fatalf("%s: saqlanmadi: %v\n%s", c.name, d, read(c.file))
		}
		// Ikkinçi saqlaş javobdagi belgi bilan ötadi.
		p.do(`(() => { ` + c.edit + `; ` + c.edit + `; ` + c.model + `.dirty = true; })()`)
		p.do(c.save)
		if d := p.dialogs(); len(d) != dialogs {
			t.Fatalf("%s: ketma-ket saqlaş: %v", c.name, d)
		}
		now := read(c.file)
		if !strings.Contains(now, c.from) {
			t.Fatalf("%s: %q yöq:\n%s", c.name, c.from, now)
		}
		alien := strings.Replace(now, c.from, c.to, 1)
		write(c.file, alien)
		p.do(`(() => { ` + c.edit + `; ` + c.model + `.dirty = true; })()`)
		p.do(c.save)
		if d := p.dialogs(); len(d) != dialogs+1 || strings.Contains(d[len(d)-1], "stale") || p.str(c.model+`.dirty`) != "true" {
			t.Errorf("%s: ogohlantiriş: %v, dirty %s", c.name, d, p.str(c.model+`.dirty`))
		}
		if got := read(c.file); got != alien {
			t.Errorf("%s: boşqa oynaning özgarişi yöqoldi:\n%s", c.name, got)
		}
		write(c.file, now)
		p.do(`resetDesigners()`)
	}
	p.screenshot("conflict")

	// Huquqlar vkladkasi: çekka bosiladi, javob kutilayotganda yana bosiladi.
	p.do(`openObject("document", "Opened", "rights")`)
	box := func(n string) string {
		return `[...document.querySelectorAll(".ow-grid.rights tr")].find((r) => r.textContent.includes("UiSeller")).querySelectorAll("input")[` + n + `]`
	}
	p.until("huquqlar", `!!document.querySelector(".ow-grid.rights input")`)
	p.hold("roles/UiSeller")
	p.click("birinçi", box("1"))
	p.click("saqlaş", `document.querySelector(".ow-save")`)
	p.until("yuborildi", `gates.length === 1`)
	p.click("ikkinçi", box("2"))
	p.do(`gates[0]()`)
	p.until("ikkinçisi saqlanmagan", `ow.rights.dirty && ow.rights.roles.filter((r) => r.dirty).length === 1`)
	before := len(p.dialogs())
	write("roles/uiseller.yaml", strings.Replace(read("roles/uiseller.yaml"), "- query\n", "", 1)+"\n")
	p.click("saqlaş", `document.querySelector(".ow-save")`)
	p.until("yuborildi", `gates.length === 2`)
	p.do(`gates[1]()`)
	p.settle()
	if d := p.dialogs(); len(d) != before+1 || !strings.Contains(d[before], "UiSeller") || strings.Contains(read("roles/uiseller.yaml"), "- query") {
		t.Errorf("huquqlar: %v\n%s", d[before:], read("roles/uiseller.yaml"))
	}

	// Sinonim va yordam matni.
	p.do(`openObject("document", "Opened", "main")`)
	syn := `document.querySelectorAll(".ow-pane .ow-row input:not([readonly])")[0]`
	p.until("sinonim", `!!(`+syn+`)`)
	p.fill("ru", syn, "Мой")
	write("documents/opened.yaml", strings.Replace(read("documents/opened.yaml"), "Открытие", "Чужое", 1))
	n := len(p.dialogs())
	p.click("saqlaş", `document.querySelector(".ow-save")`)
	p.settle()
	if d := p.dialogs(); len(d) != n+1 || !strings.Contains(read("documents/opened.yaml"), "Чужое") {
		t.Errorf("sinonim: %v", d[n:])
	}
	p.do(`ow.mainDirty = false, openObject("document", "CashOut", "main"), openObject("document", "Opened", "help")`)
	area := `document.querySelector(".help-text")`
	p.until("yordam", `!!`+area)
	p.fill("matn", area, "bir")
	p.click("saqlaş", `document.querySelector(".help-edit .ow-save")`)
	p.until("saqlandi", `document.querySelector(".help-edit .ow-save").disabled && !ow.mainDirty`)
	help, _ := filepath.Glob(filepath.Join(a.schema, "help", "documents", "Opened.*.md"))
	if len(help) != 1 {
		t.Fatalf("yordam fayllari: %v", help)
	}
	if err := os.WriteFile(help[0], []byte("begona\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p.fill("matn", area, "ikki")
	p.click("saqlaş", `document.querySelector(".help-edit .ow-save")`)
	p.settle()
	if b, _ := os.ReadFile(help[0]); string(b) != "begona\n" || p.str(area+".value") != "ikki" {
		t.Errorf("yordam matni: %q", b)
	}
}
