package printdoc

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
	_ "github.com/Debetuz/irmoqdev/query"
)

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprint(w, body)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// blankOf - bitta varaqli blank; uslublar: 0 oddiy, 1 qalin 14 örtada, 2 çegara, 3 çegara va fon, 4 çegara "0.0", 5 köçmaydigan bezak,
// 6 öngga, 7 sana.
func blankOf(t *testing.T, sheet string, extra map[string]string) []byte {
	files := map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"xl/workbook.xml": `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
<sheets><sheet name="Bill" sheetId="1" r:id="rId1"/><sheet name="Izoh" sheetId="2" r:id="rId2"/></sheets>
<definedNames><definedName name="_xlnm.Print_Titles" localSheetId="0">Bill!$4:$5</definedName></definedNames></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/styles.xml": `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><numFmts><numFmt numFmtId="170" formatCode="0.0"/></numFmts>
<fonts><font><sz val="11"/></font><font><b/><sz val="14"/></font><font><u/><color rgb="FFFF0000"/><sz val="11"/></font></fonts>
<fills><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill><fill><patternFill patternType="solid"><fgColor theme="0" tint="-0.25"/></patternFill></fill></fills>
<borders><border/><border><left style="thin"/><right style="thin"/><top style="thin"/><bottom style="thin"/></border><border><bottom style="double"/></border></borders>
<cellXfs><xf/><xf fontId="1"><alignment horizontal="center"/></xf><xf borderId="1"/><xf borderId="1" fillId="2"/><xf borderId="1" numFmtId="170"/>
<xf fontId="2" borderId="2"><alignment textRotation="90"/></xf><xf><alignment horizontal="right"/></xf><xf numFmtId="14"/></cellXfs></styleSheet>`,
		"xl/worksheets/sheet1.xml": `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` + sheet + `</worksheet>`,
	}
	for k, v := range extra {
		files[k] = v
	}
	return zipOf(t, files)
}

func cellXML(ref string, style int, text string) string {
	return fmt.Sprintf(`<c r="%s" s="%d" t="inlineStr"><is><t>%s</t></is></c>`, ref, style, text)
}

var billOwner = &metadata.PrintOwner{Label: "Document.Bill", Name: "Bill", Dated: true, Numbered: true,
	Fields: []metadata.FieldDef{{Name: "title", Type: metadata.TypeString}, {Name: "total", Type: metadata.TypeDecimal, Scale: 2}},
	Sections: map[string][]metadata.FieldDef{
		"rows":  {{Name: "item", Type: metadata.TypeString}, {Name: "qty", Type: metadata.TypeDecimal, Scale: 1}, {Name: "amount", Type: metadata.TypeDecimal, Scale: 2}},
		"taxes": {{Name: "rate", Type: metadata.TypeInt64}},
	}}

func TestFromBlank(t *testing.T) {
	sheet := `<cols><col min="1" max="1" width="5"/><col min="2" max="2" width="30"/><col min="3" max="3" width="9" hidden="1"/><col min="4" max="5" width="12"/></cols><sheetData>
<row r="1" ht="30" customHeight="1">` + cellXML("A1", 1, "Hisob {number}") + `</row>
<row r="2">` + cellXML("A2", 0, "Firma: {const:firm}") + cellXML("E2", 6, "{today}") + `</row>
<row r="4">` + cellXML("A4", 3, "№") + cellXML("B4", 3, "Nomi") + cellXML("D4", 3, "Son") + `<c r="E4" s="3"/></row>
<row r="5"><c r="A5" s="3"/><c r="B5" s="3"/>` + cellXML("D5", 3, "dona") + cellXML("E5", 3, "{jami}") + `</row>
<row r="6">` + cellXML("A6", 2, "{rows.#}") + cellXML("B6", 2, "{rows.item}") + cellXML("D6", 4, "{rows.qty}") + cellXML("E6", 4, "{rows.amount} {taxes.rate}") + `</row>
<row r="7">` + cellXML("A7", 0, "Jami") + cellXML("D7", 5, "{sum:rows.qty}") + `<c r="E7"><f>SUM(E6:E6)</f><v>5</v></c></row>
<row r="8"><c r="A8" s="7"><v>46023</v></c></row></sheetData>
<mergeCells><mergeCell ref="A1:E1"/><mergeCell ref="A4:A5"/><mergeCell ref="B4:B5"/><mergeCell ref="D4:E4"/><mergeCell ref="B7:B8"/></mergeCells>
<pageMargins left="0.5" right="0.5" top="1" bottom="1"/><pageSetup paperSize="11" orientation="landscape"/><headerFooter><oddFooter>&amp;P</oddFooter></headerFooter><drawing/>`
	data := blankOf(t, sheet, map[string]string{
		"xl/worksheets/_rels/sheet1.xml.rels": `<Relationships><Relationship Type="http://x/drawing" Target="../drawings/drawing1.xml"/></Relationships>`,
		"xl/drawings/drawing1.xml":            `<wsDr><twoCellAnchor><from><col>3</col><row>1</row></from><pic/></twoCellAnchor></wsDr>`,
	})
	d, err := FromBlank(data, billOwner, nil)
	if err != nil {
		t.Fatal(err)
	}
	type c = metadata.LayoutCell
	fill := "#bfbfbf"
	want := []metadata.LayoutArea{
		{Name: "header", Rows: []metadata.LayoutRow{
			{Height: 10.6, Cells: []c{{Text: "Hisob {number}", Span: 4, Bold: true, Size: 12, Align: "center"}}},
			{Cells: []c{{Text: "Firma: {const.firm}", Span: 2}, {Text: "{today}", Span: 2, Align: "right"}}},
			{Cells: []c{}}}},
		{Name: "caption", Repeat: true, Rows: []metadata.LayoutRow{
			{Cells: []c{{Text: "№", RowSpan: 2, Border: "all", Fill: fill}, {Text: "Nomi", RowSpan: 2, Border: "all", Fill: fill}, {Text: "Son", Span: 2, Border: "all", Fill: fill}}},
			{Cells: []c{{Text: "dona", Border: "all", Fill: fill}, {Text: "{jami}", Border: "all", Fill: fill}}}}},
		{Name: "rows", Each: "rows", Rows: []metadata.LayoutRow{
			{Cells: []c{{Text: "{n}", Align: "right", Border: "all"}, {Text: "{item}", Border: "all"}, {Text: "{qty}", Align: "right", Border: "all"}, {Text: "{amount} ", Border: "all"}}}}},
		{Name: "footer", Rows: []metadata.LayoutRow{
			{Cells: []c{{Text: "Jami"}, {RowSpan: 2}, {Text: "{sum:rows.qty}", Align: "right", Border: "B"}}},
			{Cells: []c{{Text: "01.01.2026", Align: "right"}}}}},
	}
	for i, a := range d.Layout.Areas {
		if i >= len(want) || !reflect.DeepEqual(a, want[i]) {
			got, _ := json.Marshal(a)
			exp, _ := json.Marshal(want[min(i, len(want)-1)])
			t.Errorf("soha %d\n got %s\nwant %s", i, got, exp)
		}
	}
	if !reflect.DeepEqual(d.Layout.Page, DraftPage{Size: "A5", Landscape: true, Margins: []float64{25.4, 12.7, 25.4, 12.7}}) {
		t.Errorf("sahifa: %+v", d.Layout.Page)
	}
	if len(d.Layout.Columns) != 4 || d.Layout.Columns[1] < 50 || d.Layout.FontSize != 9.5 {
		t.Errorf("ustunlar %v, şrift %v", d.Layout.Columns, d.Layout.FontSize)
	}
	notes := map[string]string{}
	for _, n := range d.Notes {
		notes[n.Code] = strings.Join(n.Cells, "; ")
	}
	for code, cells := range map[string]string{"formula": "E7 =SUM(E6:E6)", "font_color": "D7", "font_effect": "D7", "rotation": "D7", "border_style": "D7", "picture": "D2",
		"hidden": "C", "header_footer": "", "other_sheets": "Izoh", "number_format": "E6", "other_section": "E6 {taxes.rate}"} {
		if got, ok := notes[code]; !ok || got != cells {
			t.Errorf("eslatma %s: %q, kutilgani %q", code, got, cells)
		}
		delete(notes, code)
	}
	if len(notes) > 0 {
		t.Errorf("ortiqça eslatmalar: %v", notes)
	}
}

// Siğmaydigan ustunlar kiçrayadi, tor ustunlar birlaşadi, soha çegarasidan ötgan birlaşgan katak bölinadi.
func TestFromBlank_Squeeze(t *testing.T) {
	row := func(r int, from, to string) string {
		return fmt.Sprintf(`<row r="%d">%s%s</row>`, r, cellXML(fmt.Sprint("A", r), 2, from), cellXML(fmt.Sprint("CV", r), 2, to))
	}
	sheet := `<sheetFormatPr defaultColWidth="3"/><sheetData>` + row(1, "{salom}", "b") + row(2, "{rows.item}", "{total}") + row(3, "e", "f") + `</sheetData>
<mergeCells><mergeCell ref="A1:CU1"/><mergeCell ref="A2:CU3"/></mergeCells>`
	d, err := FromBlank(blankOf(t, sheet, nil), billOwner, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Layout.Columns) != 2 {
		t.Fatalf("ustunlar: %v", d.Layout.Columns)
	}
	sum := d.Layout.Columns[0] + d.Layout.Columns[1]
	if avail := 210 - 2*17.8; sum > avail || sum < avail-1 {
		t.Errorf("eni %.1f, joy %.1f", sum, avail)
	}
	var codes []string
	for _, n := range d.Notes {
		codes = append(codes, n.Code)
	}
	if !strings.Contains(strings.Join(codes, " "), "merge_split") || !strings.Contains(strings.Join(codes, " "), "scaled") {
		t.Errorf("eslatmalar: %v", codes)
	}
	if _, err := FromBlank(blankOf(t, `<sheetData/>`, nil), billOwner, nil); err == nil || !strings.Contains(err.Error(), "böş") {
		t.Errorf("böş blank: %v", err)
	}
	var wide strings.Builder
	for i := range 41 {
		wide.WriteString(cellXML(xlsx.CellRef(1, i), 2, "x"))
	}
	if _, err := FromBlank(blankOf(t, `<sheetData><row r="1">`+wide.String()+`</row></sheetData>`, nil), billOwner, nil); err == nil || !strings.Contains(err.Error(), "41") {
		t.Errorf("köp ustun: %v", err)
	}
}

// Repozitoriydagi hamma blank maketga aylanadi, sxema tekşiruvidan ötadi va varaq çizadi.
func TestFromBlank_Configs(t *testing.T) {
	files, _ := filepath.Glob("../../configs/*/templates/*.xlsx")
	if len(files) == 0 {
		t.Fatal("blank topilmadi")
	}
	regs := map[string]*metadata.SchemaRegistry{}
	for _, file := range files {
		root := filepath.Dir(filepath.Dir(file))
		if regs[root] == nil {
			reg, err := metadata.LoadDirs(root)
			if err != nil {
				t.Fatal(err)
			}
			regs[root] = reg
		}
		used := 0
		for _, doc := range regs[root].Documents {
			o := doc.PrintOwner()
			for _, pf := range o.Forms {
				if pf.Template != "templates/"+filepath.Base(file) {
					continue
				}
				used++
				data, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				d, err := FromBlank(data, o, nil)
				if err != nil {
					t.Fatalf("%s: %v", file, err)
				}
				raw, _ := json.Marshal(d.Layout)
				var layout any
				_ = json.Unmarshal(raw, &layout)
				form, err := metadata.ParsePrintForm(regs[root], o, map[string]any{"name": "Draft", "layout": layout}, os.ReadFile)
				if err != nil {
					t.Fatalf("%s: %v\n%s", file, err, raw)
				}
				if _, err := Build(form.Layout, Declarative(form.Layout, nil, map[string][]map[string]string{"rows": {{}, {}}}), nil); err != nil {
					t.Fatalf("%s: %v", file, err)
				}
			}
		}
		if used == 0 {
			t.Errorf("%s heç qaysi şaklda işlatilmagan", file)
		}
	}
}

// Har eslatma turining matni katalogda bor (qolgan tillar tengligini i18n testi tekşiradi).
func TestFromBlank_NoteTexts(t *testing.T) {
	raw, err := os.ReadFile("../../api/ui/i18n/uz-Latn.json")
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, file := range []string{"fromblank.go", "../xlsx/blank.go"} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`(?:note\(|code := |code = |lost, |lose\(.*, )"([a-z_]+)"`).FindAllStringSubmatch(string(src), -1) {
			seen++
			if !strings.Contains(string(raw), `"cfg.lx_`+m[1]+`"`) {
				t.Errorf("%s: %s matni yöq", file, m[1])
			}
		}
	}
	if seen < 25 {
		t.Errorf("faqat %d ta eslatma topildi", seen)
	}
}

func notesOf(t *testing.T, sheet string, extra map[string]string) (*Draft, map[string]string) {
	t.Helper()
	owner := *billOwner
	owner.Sections = map[string][]metadata.FieldDef{"rows": {{Name: "n", Type: metadata.TypeString}}}
	d, err := FromBlank(blankOf(t, sheet, extra), &owner, nil)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, n := range d.Notes {
		out[n.Code] = strings.Join(n.Cells, "; ")
	}
	return d, out
}

// Jim yöqoladigan narsa qolmaydi: çizma, varaq foni, jadval uslubi, pastga tekislangan matn va nomdoş ustun röyxatda aytiladi.
func TestFromBlank_NothingSilent(t *testing.T) {
	d, notes := notesOf(t, `<sheetData><row r="1" ht="60" customHeight="1">`+cellXML("A1", 0, "past")+`</row><row r="2" ht="0" customHeight="1">`+cellXML("A2", 0, "yaşirin")+
		`</row><row r="3">`+cellXML("A3", 0, "{rows.n}")+`</row></sheetData><picture r:id="r"/><tableParts count="1"><tablePart r:id="rId1"/></tableParts>`,
		map[string]string{
			"xl/workbook.xml": `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="B, C" sheetId="1" r:id="rId1"/></sheets>
<definedNames><definedName name="_xlnm.Print_Area" localSheetId="0">'B, C'!$A$1:$B$3</definedName></definedNames></workbook>`,
			"xl/worksheets/_rels/sheet1.xml.rels": `<Relationships><Relationship Type="http://x/drawing" Target="../drawings/drawing1.xml"/></Relationships>`,
			"xl/drawings/drawing1.xml":            `<wsDr xmlns:mc="m"><mc:AlternateContent><mc:Choice><twoCellAnchor><from><col>3</col><row>1</row></from></twoCellAnchor></mc:Choice><mc:Fallback><twoCellAnchor><from><col>3</col><row>1</row></from><pic/></twoCellAnchor></mc:Fallback></mc:AlternateContent></wsDr>`,
		})
	for code, cells := range map[string]string{"valign": "A1", "hidden": "2", "name_clash": "A3 {rows.n}", "picture": "", "table_style": "", "drawing": "D2"} {
		if got, ok := notes[code]; !ok || got != cells {
			t.Errorf("%s: %q (bor: %v), kutilgani %q", code, got, ok, cells)
		}
		delete(notes, code)
	}
	if len(notes) > 0 {
		t.Errorf("ortiqça eslatmalar: %v", notes)
	}
	if n := len(d.Layout.Areas[0].Rows); n != 1 {
		t.Errorf("balandligi 0 qator yaşirin: %d qator", n)
	}
}

// Buzuq yoki ataylab yasalgan fayl: panik ham, uzoq hisob ham yöq.
func TestFromBlank_Hostile(t *testing.T) {
	one := `<sheetData><row r="1">` + cellXML("A1", 0, "x") + `</row></sheetData>`
	var braces strings.Builder
	for i := 1; i <= 400; i++ {
		fmt.Fprintf(&braces, `<row r="%d">`, i)
		for c := range 200 {
			braces.WriteString(cellXML(xlsx.CellRef(i, c), 0, "{"))
		}
		braces.WriteString("</row>")
	}
	for name, c := range map[string]struct {
		sheet string
		fail  bool
	}{
		"ustun nomi":  {`<sheetData><row r="1"><c r="` + strings.Repeat("Z", 14) + `1" t="str"><v>x</v></c></row></sheetData>`, true},
		"col":         {`<cols>` + strings.Repeat(`<col min="1" max="16384"/>`, 200000) + `</cols>` + one, true},
		"birlaştiriş": {`<sheetData><row r="1">` + cellXML("A1", 0, "x") + `</row><row r="1999">` + cellXML("A1999", 0, "x") + `</row></sheetData><mergeCells>` + strings.Repeat(`<mergeCell ref="B2:B1998"/>`, 300000) + `</mergeCells>`, true},
		"qavslar":     {`<sheetData>` + braces.String() + `</sheetData>`, true},
		"NaN kenglik": {`<cols><col min="1" max="1" width="NaN"/><col min="2" max="2" width="Inf"/></cols><sheetData><row r="1" ht="NaN" customHeight="1">` + cellXML("A1", 0, "x") + cellXML("B1", 0, "y") + `</row></sheetData>`, false},
		"NaN hoşiya":  {one + `<pageMargins left="NaN" right="1" top="1e300" bottom="1"/>`, false},
		"ustma-ust":   {`<sheetData><row r="1">` + cellXML("A1", 2, "a") + cellXML("B1", 2, "b") + cellXML("C1", 2, "c") + `</row></sheetData><mergeCells><mergeCell ref="B1:C2"/><mergeCell ref="A1:B2"/></mergeCells>`, false},
		"past hoşiya": {one + `<pageMargins left="2" right="2" top="2" bottom="2"/><pageSetup paperSize="70" orientation="landscape"/>`, false},
		"böş":         {`<sheetData/>`, true},
	} {
		start := time.Now()
		d, err := FromBlank(blankOf(t, c.sheet, nil), billOwner, nil)
		if took := time.Since(start); took > 8*time.Second {
			t.Errorf("%s: %v", name, took)
		}
		if c.fail != (err != nil) {
			t.Errorf("%s: xato %v", name, err)
			continue
		}
		if err == nil {
			if err := draftOK(d); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

// draftOK - maket sxema tekşiruvidan ötadi va varaq çizadi.
func draftOK(d *Draft) error { return draftFits(d, billOwner) }

func draftFits(d *Draft, o *metadata.PrintOwner) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	pf, err := metadata.ParsePrintForm(&metadata.SchemaRegistry{}, o, map[string]any{"name": "X", "layout": m["layout"]}, nil)
	if err != nil {
		return err
	}
	_, err = Build(pf.Layout, Declarative(pf.Layout, nil, map[string][]map[string]string{"rows": {{}, {}}}), nil)
	return err
}

// Tasodifiy blanklar: tor ustunlar va keng hoşiyalarda ham çiqqan maketni saqlab böladi.
func TestFromBlank_AlwaysValid(t *testing.T) {
	texts := []string{"{rows.item}", "{rows.qty}", "{sum:rows.amount}", "{number}", "x", "", "uzun matn uzun matn"}
	made := 0
	for seed := range int64(1500) {
		r := rand.New(rand.NewSource(seed))
		nc, nr := 1+r.Intn(40), 1+r.Intn(8)
		var b strings.Builder
		b.WriteString("<cols>")
		for c := 1; c <= nc; c++ {
			fmt.Fprintf(&b, `<col min="%d" max="%d" width="%s"/>`, c, c, []string{"0.1", "0.3", "1", "10", "255"}[r.Intn(5)])
		}
		b.WriteString("</cols><sheetData>")
		for i := 1; i <= nr; i++ {
			fmt.Fprintf(&b, `<row r="%d">`, i)
			for c := range nc {
				if r.Intn(3) > 0 {
					b.WriteString(cellXML(xlsx.CellRef(i, c), r.Intn(8), texts[r.Intn(len(texts))]))
				}
			}
			b.WriteString("</row>")
		}
		m := func() string { return []string{"0", "0.5", "1", "2", "5"}[r.Intn(5)] }
		fmt.Fprintf(&b, `</sheetData><pageMargins left="%s" right="%s" top="%s" bottom="%s"/><pageSetup paperSize="%d" orientation="%s"/>`,
			m(), m(), m(), m(), []int{9, 11, 70}[r.Intn(3)], []string{"portrait", "landscape"}[r.Intn(2)])
		d, err := FromBlank(blankOf(t, b.String(), nil), billOwner, nil)
		if err != nil {
			continue
		}
		made++
		if err := draftOK(d); err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
	}
	if made < 1000 {
		t.Errorf("faqat %d ta maket yasaldi", made)
	}
}

// Yaşirin ustundagi örinbosar qatorni takrorlatmaydi; körinadigan ustunga yetgan birlaşma esa - takrorlatadi.
func TestFromBlank_HiddenPlaceholder(t *testing.T) {
	for _, c := range []struct{ merge, each string }{{"", ""}, {`<mergeCells><mergeCell ref="A1:B1"/></mergeCells>`, "rows"}} {
		d, _ := notesOf(t, `<cols><col min="1" max="1" width="9" hidden="1"/><col min="2" max="3" width="30"/></cols><sheetData>
<row r="1">`+cellXML("A1", 0, "{rows.n}")+cellXML("C1", 0, "Matn")+`</row></sheetData>`+c.merge, nil)
		if got := d.Layout.Areas[0].Each; got != c.each {
			t.Errorf("%q: each %q, kutilgani %q", c.merge, got, c.each)
		}
	}
}
