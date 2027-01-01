package printdoc

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Yaşirin ustun va qator işlatilgan çegarani kengaytirmaydi, lekin röyxatda aytiladi.
func TestFromBlank_HiddenOutside(t *testing.T) {
	d, notes := notesOf(t, `<cols><col min="16384" max="16384" width="9" hidden="1"/></cols><sheetData><row r="1">`+cellXML("A1", 0, "bor")+cellXML("XFD1", 0, "yaşirin")+
		`</row><row r="9000" hidden="1">`+cellXML("A9000", 0, "yaşirin")+`</row></sheetData>`, nil)
	if len(d.Layout.Columns) != 1 || len(d.Layout.Areas) != 1 || len(d.Layout.Areas[0].Rows) != 1 {
		t.Errorf("maket: %+v", d.Layout)
	}
	if notes["hidden"] != "XFD; 9000" {
		t.Errorf("yaşirin: %q", notes["hidden"])
	}
}

// Töliq yaşirin yoki çop sohasidan taşqaridagi birlaşmalar çegarani ham, iş hajmini ham oşirmaydi.
func TestFromBlank_UnseenMerges(t *testing.T) {
	d, _ := notesOf(t, `<cols><col min="16384" max="16384" width="9" hidden="1"/></cols><sheetData><row r="1">`+cellXML("A1", 0, "bor")+cellXML("XFD1", 0, "yaşirin")+
		`</row></sheetData><mergeCells><mergeCell ref="XFD1:XFD2"/></mergeCells>`, nil)
	if len(d.Layout.Columns) != 1 || len(d.Layout.Areas[0].Rows) != 1 {
		t.Errorf("maket: %+v", d.Layout)
	}
	rows := []int{1}
	f := &fromBlank{b: &xlsx.Blank{Rows: map[int]*xlsx.BlankRow{}}, colAt: map[int]int{}}
	for c := range 1000 {
		f.cols, f.colAt[c] = append(f.cols, c), c
	}
	for i := range 6000 {
		f.b.Merges = append(f.b.Merges, xlsx.BlankRange{R1: 1, R2: 1, C1: 1000 + 2*i, C2: 1001 + 2*i})
	}
	f.cells(rows, "")
	if f.work > 1000 {
		t.Errorf("körinmaydigan birlaşmalar işi: %d", f.work)
	}
}

// 1904 tizimidagi sana va ustma-ust tuşgan birlaştiriş.
func TestFromBlank_Date1904AndOverlap(t *testing.T) {
	d, notes := notesOf(t, `<sheetData><row r="1"><c r="A1" s="7"><v>1</v></c></row><row r="2">`+cellXML("A2", 2, "a")+cellXML("B2", 2, "b")+cellXML("C2", 2, "c")+
		`</row></sheetData><mergeCells><mergeCell ref="A2:B2"/><mergeCell ref="B2:C2"/></mergeCells>`, map[string]string{
		"xl/workbook.xml": `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><workbookPr date1904="1"/><sheets><sheet name="B" sheetId="1" r:id="rId1"/></sheets></workbook>`})
	if got := d.Layout.Areas[0].Rows[0].Cells[0].Text; got != "02.01.1904" {
		t.Errorf("1904: %q", got)
	}
	if notes["merge_overlap"] != "B2:C2" {
		t.Errorf("ustma-ust: %v", notes)
	}
}

// Jadval qismi nomi soha nomi uçun yaramasa (pastki çiziqdan boşlansa) soha boşqa nom oladi, each özgarmaydi.
func TestFromBlank_AreaName(t *testing.T) {
	owner := *billOwner
	long := "r" + strings.Repeat("x", 45)
	owner.Sections = map[string][]metadata.FieldDef{"_lines": {{Name: "item", Type: metadata.TypeString}}, long: {{Name: "item", Type: metadata.TypeString}}}
	d, err := FromBlank(blankOf(t, `<sheetData><row r="1">`+cellXML("A1", 0, "{_lines.item}")+`</row><row r="2">`+cellXML("A2", 0, "{"+long+".item}")+`</row></sheetData>`, nil), &owner, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d.Layout.Areas[0].Each != "_lines" || d.Layout.Areas[1].Each != long {
		t.Errorf("each: %+v", d.Layout.Areas)
	}
	if err := draftFits(d, &owner); err != nil {
		t.Error(err)
	}
}

// Bir necha yuz kilobaytlik fayl yuzlab megabayt xotira olmaydi: bitta uzun matnga minglab murojaat ham, soni köp katak ham.
func TestFromBlank_Memory(t *testing.T) {
	refs := func(n int, cell string) string {
		var b strings.Builder
		b.WriteString("<sheetData>")
		for i := range n {
			if i%100 == 0 {
				if i > 0 {
					b.WriteString("</row>")
				}
				fmt.Fprintf(&b, `<row r="%d">`, i/100+1)
			}
			b.WriteString(cell)
		}
		return b.String() + "</row></sheetData>"
	}
	rich := `<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><si>` + strings.Repeat(`<r><t>`+strings.Repeat("a", 100)+`</t></r>`, 300) + `</si></sst>`
	var wide strings.Builder // ustma-ust keng birlaştirişlar: har biri katta soha
	for i := range 15000 {
		fmt.Fprintf(&wide, `<mergeCell ref="A1:ALL%d"/>`, 1990-i%500)
	}
	for name, c := range map[string]struct{ sheet, sst string }{
		"umumiy matn": {refs(50000, `<c t="s"><v>0</v></c>`), rich},
		"köp katak":   {refs(900000, `<c/>`), ""},
		"birlaştiriş": {`<sheetData><row r="1">` + cellXML("A1", 0, "x") + `</row><row r="1999">` + cellXML("ALL1999", 0, "x") + `</row></sheetData><mergeCells><mergeCell ref="ALL1:ALL1"/>` + wide.String() + `</mergeCells>`, ""},
		"köp bezakli": {refs(90000, `<c s="2"/>`), ""},
	} {
		extra := map[string]string{}
		if c.sst != "" {
			extra["xl/sharedStrings.xml"] = c.sst
		}
		data := blankOf(t, c.sheet, extra)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		_, err := FromBlank(data, billOwner, nil)
		runtime.ReadMemStats(&after)
		if mb, took := (after.TotalAlloc-before.TotalAlloc)>>20, time.Since(start); err == nil || mb > 300 || took > 5*time.Second {
			t.Errorf("%s: %d MB, %v, xato %v", name, mb, took, err)
		}
	}
}

// growBlock qöşgan qatorni kesib ötadigan rowspan ham uzayadi.
func TestGrowBlock_CrossingSpan(t *testing.T) {
	crossing := Cell{}
	crossing.RowSpan = 2
	items := []item{{Row: Row{Height: 5}}, {Row: Row{Height: 5, Cells: []Cell{crossing, {Col: 1}}}}, {Row: Row{Height: 5}}}
	got := growBlock(items, 1, 2, 5, 30)
	if len(got) != 4 || got[1].Cells[0].RowSpan != 3 || got[1].Cells[1].RowSpan != 2 {
		t.Errorf("%d qator, %+v", len(got), got[1].Cells)
	}
}

// Böşliq faqat butun son içida bölinmaydi: kod va artikulda u oddiy böşliq.
// Bir joyda bölingan ikki katak: birinçisiga qöşilgan qator ikkinçisining davomiga ham kiradi.
func TestCutSpans_TwoCells(t *testing.T) {
	lines := make([]string, 12)
	tall, fill := Cell{Lines: lines}, Cell{Col: 1}
	tall.RowSpan, fill.RowSpan, fill.Fill = 2, 3, "#eeeeee"
	items := []item{{Row: Row{Height: 20, Cells: []Cell{tall, fill}}}, {Row: Row{Height: 30}}, {Row: Row{Height: 10}}}
	got := cutSpans(items, 0, 1, 30, 9)
	rest := got[1].Cells
	if len(got) < 4 || len(rest) != 2 || 1+rest[1].RowSpan != len(got) {
		t.Errorf("qatorlar %d, davomi: %+v", len(got), rest)
	}
}

func TestThousands(t *testing.T) {
	for text, want := range map[string]bool{"3 600": true, "-3 600,50": true, "(3 600)": true, "jami 3 600.": true, "R1 234X": false, "R1 234": false, "1 234X": false, "2026 100": false, "1 2345": false} {
		s := []rune(text)
		at := strings.LastIndex(text, " ")
		if got := thousands(s, at); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
	if s := []rune("3 600 000,00"); !thousands(s, 1) || !thousands(s, 5) {
		t.Error("3 600 000,00 bölinadi")
	}
}

// Tor va juda uzun rasm: oraliq xotira manba balandligiga bog'liq emas.
func TestPrepareImage_ThinTall(t *testing.T) {
	data := pngGray(t, image.Rect(0, 0, 1, 4_000_000))
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if _, err := prepareImage(data, 100); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if mb := (after.TotalAlloc - before.TotalAlloc) >> 20; mb > 60 {
		t.Errorf("%d MB", mb)
	}
}

func pngGray(t *testing.T, r image.Rectangle) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(r)); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
