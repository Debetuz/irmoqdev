package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Bir qismini saqlaş qolgan qismlarning eskisini yangi deb belgilamaydi: boşqa oynada özgargan tuzilma, sinonim yoki ustunlar
// ikkinçi saqlaşda ham öçmaydi, tegilmagani esa ziddiyat bölmaydi (Codex, O114).
func TestUI_ConfigPartialSave(t *testing.T) {
	a := errAppWith(t, map[string]string{})
	path := func(rel string) string { return filepath.Join(a.schema, filepath.FromSlash(rel)) }
	write := func(rel, text string) {
		t.Helper()
		_ = os.MkdirAll(filepath.Dir(path(rel)), 0o755)
		if err := os.WriteFile(path(rel), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(rel string) string { b, _ := os.ReadFile(path(rel)); return string(b) }
	const doc, journal, role = "documents/opened.yaml", "journals/uijournal.yaml", "roles/uiseller.yaml"
	write(doc, openedDoc+"form:\n  gap: 6\n  layout:\n    - label: Boş\n    - {field: note}\n")
	write(journal, "kind: journal\nname: UiJournal\ndocuments: [Opened]\ncolumns: [note, place]\n")
	write(role, "kind: role\nname: UiSeller\npermissions:\n  documents:\n    Opened: [read]\n")
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	p.expectError("409", "400")
	p.do(`(() => { const real = window.fetch; window.puts = []; window.fetch = (u, o) => { if (o && o.method === "PUT") puts.push(o.body); return real(u, o); }; })()`)
	edit := func(rel, from, to string) {
		t.Helper()
		if now := read(rel); !strings.Contains(now, from) {
			t.Fatalf("%q yöq:\n%s", from, now)
		} else {
			write(rel, strings.Replace(now, from, to, 1))
		}
	}
	// save - özgartirib saqlaydi; conflict - 409 kutiladi.
	save := func(what, js string, conflict bool) {
		t.Helper()
		n := len(p.dialogs())
		p.do(js)
		if got := len(p.dialogs()) > n; got != conflict {
			t.Errorf("%s: ziddiyat %v, kutilgani %v: %v", what, got, conflict, p.dialogs()[n:])
		}
	}

	// Forma: oraliq saqlandi, orada tuzilma boşqa oynada özgardi.
	p.do(`openFormDesigner("document", "Opened")`)
	p.until("forma", `ft?.name === "Opened"`)
	edit(doc, "label: Boş", "label: Begona")
	save("oraliq", `ft.gap = 10, ft.dirty = true, ftSave()`, false)
	save("eski tuzilma", `ft.layout.push({kind: "label", text: "Meniki"}), ft.dirty = true, ftSave()`, true)
	if got := read(doc); !strings.Contains(got, "Begona") || strings.Contains(got, "Meniki") || !strings.Contains(got, "gap: 10") {
		t.Errorf("forma:\n%s", got)
	}
	// Faqat tuzilma saqlanadi: oraliq boşqa oynada özgargani xalaqit bermaydi va qoladi.
	p.do(`resetDesigners(), openFormDesigner("document", "Opened")`)
	p.until("forma", `ft?.name === "Opened"`)
	edit(doc, "gap: 10", "gap: 6")
	save("tuzilma", `ft.layout.push({kind: "label", text: "Meniki"}), ft.dirty = true, ftSave()`, false)
	if got := read(doc); !strings.Contains(got, "Meniki") || !strings.Contains(got, "gap: 6") {
		t.Errorf("forma:\n%s", got)
	}

	// Maydonlar va sinonimlar; nomi almaşgan maydon sozlamalarini saqlaydi.
	p.do(`resetDesigners(), openFieldsEditor("document", "Opened")`)
	p.until("maydonlar", `fe?.name === "Opened"`)
	edit(doc, "Открытие", "Чужое")
	save("maydon", `fe.fields[0].name = "remark", fe.dirty = true, saveFieldsEditor()`, true) // `note` formada turibdi: sxema rad etadi
	save("maydon", `fe.fields[0].name = "note", fe.fields[0].length = 70, fe.dirty = true, saveFieldsEditor()`, false)
	save("eski sinonim", `fe.synonyms.en = "Mine", fe.dirty = true, saveFieldsEditor()`, true)
	if got := read(doc); !strings.Contains(got, "Чужое") || !strings.Contains(got, "length: 70") {
		t.Errorf("maydonlar:\n%s", got)
	}
	p.do(`resetDesigners(), openFieldsEditor("document", "Opened", "goods")`)
	p.until("qism", `fe?.section === "goods"`)
	save("yangi maydon", `fe.fields.push({name: "extra", type: "int"}), fe.dirty = true, saveFieldsEditor()`, false)
	save("maydon nomi", `fe.fields[1].name = "extra2", fe.dirty = true, saveFieldsEditor()`, false)
	if got := read(doc); !strings.Contains(got, "extra2") || strings.Count(got, "extra") != 1 {
		t.Errorf("qism:\n%s", got)
	}
	// Ikki bir xil maydonning nomi ham, joyi ham almaşdi: röyxat körinişi avvalgidek, lekin sozlamalar boşqa nomga ötdi.
	save("nusxa", `fe.fields.push({...fe.fields[0], name: "qty2", synonyms: undefined}), fe.dirty = true, saveFieldsEditor()`, false)
	save("nomlar almaşdi", `(() => { const [a, x, b] = fe.fields; a.name = "qty2"; b.name = "quantity"; fe.fields = [b, x, a]; fe.dirty = true; return saveFieldsEditor(); })()`, false)
	for _, line := range strings.Split(read(doc), "\n") {
		if strings.Contains(line, "Количество") && !strings.Contains(line, "name: qty2") {
			t.Errorf("sinonim eski nomda qoldi: %s", line)
		}
	}
	p.do(`puts.length = 0, saveFieldsEditor()`)
	if p.str(`puts.length`) != "0" {
		t.Errorf("saqlangandan keyin özgarişsiz sörov ketdi: %s", p.str(`puts`))
	}

	// Jurnal: ustunlar boşqa oynada özgardi, bu yerda faqat davr va sana.
	p.do(`resetDesigners(), openJournalDesigner("UiJournal")`)
	p.until("jurnal", `jd?.name === "UiJournal"`)
	p.do(`puts.length = 0, jdSave()`)
	if p.str(`puts.length`) != "0" {
		t.Errorf("özgarişsiz saqlaş sörov yubordi: %s", p.str(`puts`))
	}
	edit(journal, "[note, place]", "[place, note]")
	save("davr", `jd.props.period = "month", jd.dirty = true, jdSave()`, false)
	save("sana", `jd.props.date_only = true, jd.dirty = true, jdSave()`, false)
	if got := read(journal); !strings.Contains(got, "[place, note]") || !strings.Contains(got, "date_only: true") || !strings.Contains(got, "period: month") {
		t.Errorf("jurnal:\n%s", got)
	}

	// Rol: yaşirin maydon boşqa oynada qöşildi, bu yerda faqat ruxsat.
	p.do(`resetDesigners(), openRoleDesigner("UiSeller")`)
	p.until("rol", `roled?.name === "UiSeller"`)
	write(role, read(role)+"hidden_fields:\n  documents:\n    Opened: [amount]\n")
	save("ruxsat", `roled.system = ["query"], roled.dirty = true, saveRoleDesigner()`, false)
	if got := read(role); !strings.Contains(got, "amount") || !strings.Contains(got, "- query") {
		t.Errorf("rol:\n%s", got)
	}

	// Ustunlar kelmasdan saqlaş sozlamani öçirmaydi; yaşirilgan, formadan kelmagan tugma sozlamasi qoladi.
	write(doc, read(doc)+"list_form:\n  hidden: [note]\ncommand_panel:\n  hidden: [moves, \"based_on:CashOut\"]\n")
	was := read(doc)
	p.do(`resetDesigners(), openListFormDesigner("document", "Opened").then(() => lfSave())`)
	if read(doc) != was {
		t.Errorf("röyxat sozlamasi özgardi:\n%s", read(doc))
	}
	p.do(`resetDesigners(), openCmdPanelDesigner("document", "Opened").then(() => { cp.hidden.add("copy"); cp.dirty = true; return cpSave(); })`)
	p.do(`api("GET", "/api/v1/configurator/object/document/Opened").then((o) => { window.hid = o.props.command_panel.hidden.slice().sort().join(); })`)
	if got := p.str("hid"); got != "based_on:CashOut,copy,moves" {
		t.Errorf("yaşirilgan tugmalar: %s", got)
	}
	p.do(`resetDesigners()`)

	// Böşliqdan iborat yordam matni, keyin yangisi.
	p.do(`openObject("document", "Opened", "help")`)
	area, saveBtn := `document.querySelector(".help-text")`, `document.querySelector(".help-edit .ow-save")`
	p.until("yordam", `!!`+area)
	dialogs := len(p.dialogs())
	for _, text := range []string{"bir", "   ", "ikki"} {
		p.fill("matn", area, text)
		p.click("saqlaş", saveBtn)
		p.until("saqlandi", saveBtn+`.disabled && !ow.mainDirty`)
	}
	if d := p.dialogs(); len(d) != dialogs {
		t.Errorf("yordam: %v", d[dialogs:])
	}

	// Umumiy interfeys sozlamalari.
	p.do(`openCommonSettings()`)
	sel := `[...$formDesigner.querySelectorAll("select")].at(-1)`
	p.until("sozlamalar", `!!(`+sel+`)`)
	p.do(`api("PUT", "/api/v1/configurator/app-ui", { form_gap: "6" })`)
	p.do(`(() => { const s = ` + sel + `; s.value = "10"; s.dispatchEvent(new Event("change")); $formDesigner.querySelector(".ow-save").click(); })()`)
	p.settle()
	if d := p.dialogs(); len(d) != dialogs+1 {
		t.Errorf("sozlamalar ziddiyati aytilmadi: %v", d[dialogs:])
	}
}
