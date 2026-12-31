package printdoc

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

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
	d, err := FromBlank(data, billOwner)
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
	d, err := FromBlank(blankOf(t, sheet, nil), billOwner)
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
	if _, err := FromBlank(blankOf(t, `<sheetData/>`, nil), billOwner); err == nil || !strings.Contains(err.Error(), "böş") {
		t.Errorf("böş blank: %v", err)
	}
	var wide strings.Builder
	for i := range 41 {
		wide.WriteString(cellXML(xlsx.CellRef(1, i), 2, "x"))
	}
	if _, err := FromBlank(blankOf(t, `<sheetData><row r="1">`+wide.String()+`</row></sheetData>`, nil), billOwner); err == nil || !strings.Contains(err.Error(), "41") {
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
				d, err := FromBlank(data, o)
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
