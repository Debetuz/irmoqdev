package xlsx

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Blankning körinişi (2027-01-01, O109): undan bosma şakl maketi yasaladi (internal/printdoc, FromBlank). Birinçi varaqning kataklari,
// uslubi, birlaştirilgani, ustun kengligi va sahifasi neytral körinişda; maketga köçmaydigan narsalar Notes röyxatida.

// Blank - birinçi varaq.
type Blank struct {
	Page       BlankPage
	Cols       []float64 // kengligi, mm; yaşirin ustun - 0
	Rows       map[int]*BlankRow
	MaxRow     int
	Merges     []BlankRange
	Area       BlankRange // çop etiş sohasi (yöq bölsa böş)
	TitleFrom  int        // har sahifada takrorlanadigan qatorlar (Print_Titles); 0 - yöq
	TitleTo    int
	DefaultCol float64
	Notes      []Note
}

// Note - maketga köçmagan narsa: Code - turi, Cells - joyi ("E11 =SUM(...)").
type Note struct {
	Code  string   `json:"code"`
	Cells []string `json:"cells,omitempty"`
}

// BlankPage - sahifa: Size böş bölsa ölçami nomaʼlum (Paper - Excel raqami).
type BlankPage struct {
	Size      string
	Paper     int
	Landscape bool
	Margins   [4]float64 // yuqori, öng, past, çap, mm
	Scale     float64    // 1 - 100 %
	Fit       bool       // Excel varaqni eniga siğdiradi
}

type BlankRow struct {
	Height float64 // qölda berilgan balandlik, mm (0 - matnga qarab)
	Hidden bool
	Cells  map[int]*BlankCell
}

type BlankCell struct {
	Text  string
	Num   bool // qiymati son
	Style BlankStyle
}

type BlankStyle struct {
	Bold, Italic, Wrap bool
	Size               float64
	Align              string // "", left, center, right
	Border             string // "TRBL" dan
	Fill               string // #rrggbb
	NumFmt             string // "" - umumiy
	bottom             bool   // pastga tekislangan (Excel'ning odatdagisi)
	date               bool
	lost               []string // köçmaydigan bezak (Note.Code)
}

// BlankRange - kataklar oraliği, çegaralari kiradi; qatorlar 1 dan, ustunlar 0 dan.
type BlankRange struct{ R1, C1, R2, C2 int }

// CellRef - "B12".
func CellRef(row, col int) string { return colName(col) + strconv.Itoa(row) }

const (
	maxBlankRow = 1 << 20
	maxBlankCol = 16384
	maxMerges   = 20000
	// Blank - çop etiladigan bitta varaq: undan kattasi maketga baribir siğmaydi, server xotirasini esa töldiradi.
	maxNodes     = 600_000 // varaq XML elementlari
	maxTextNodes = 2_000_000
	maxBlankText = 8 << 20 // hamma kataklar matni, bayt
	days1904     = 1462    // 1904 tizimidagi (eski Mac) kitobda sana raqami şunça kun kam
	ptMM         = 25.4 / 72
)

var (
	rangeRe    = regexp.MustCompile(`^\$?([A-Z]{1,3})\$?(\d+)(?::\$?([A-Z]{1,3})\$?(\d+))?$`)
	rowRangeRe = regexp.MustCompile(`^\$?(\d+):\$?(\d+)$`)
	// papers - Excel qoğoz raqamlari.
	papers = map[int]string{1: "LETTER", 8: "A3", 9: "A4", 11: "A5", 70: "A6"}
)

func parseRange(s string) (BlankRange, bool) {
	m := rangeRe.FindStringSubmatch(s)
	if m == nil {
		return BlankRange{}, false
	}
	var r BlankRange
	r.C1, _ = colIndex(m[1])
	r.R1, _ = strconv.Atoi(m[2])
	r.C2, r.R2 = r.C1, r.R1
	if m[3] != "" {
		r.C2, _ = colIndex(m[3])
		r.R2, _ = strconv.Atoi(m[4])
	}
	return r, r.R1 >= 1 && r.R2 >= r.R1 && r.C2 >= r.C1 && r.R2 <= maxBlankRow && r.C2 < maxBlankCol
}

// xlNum - atributdagi son: NaN, çeksiz va aqlga siğmaydigan qiymat yozilmagan deb olinadi.
type xlNum float64

func (n *xlNum) UnmarshalXMLAttr(a xml.Attr) error {
	f, _ := parseNum(a.Value)
	*n = xlNum(f)
	return nil
}

func parseNum(s string) (float64, bool) {
	if f, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil && math.Abs(f) <= 1e6 {
		return f, true
	}
	return 0, false
}

type xlRun struct {
	T   string `xml:"t"`
	RPr struct {
		XML string `xml:",innerxml"`
	} `xml:"rPr"`
}

type xlText struct {
	T string  `xml:"t"`
	R []xlRun `xml:"r"`
}

func (x xlText) text() (string, bool) {
	if len(x.R) == 0 {
		return x.T, false
	}
	var b strings.Builder
	mixed := false
	for _, r := range x.R {
		b.WriteString(r.T)
		mixed = mixed || r.RPr.XML != x.R[0].RPr.XML
	}
	return b.String(), mixed
}

type xlSheet struct {
	Pr struct {
		Setup struct {
			Fit string `xml:"fitToPage,attr"`
		} `xml:"pageSetUpPr"`
	} `xml:"sheetPr"`
	Format struct {
		Width xlNum `xml:"defaultColWidth,attr"`
	} `xml:"sheetFormatPr"`
	Cols []struct {
		Min    int    `xml:"min,attr"`
		Max    int    `xml:"max,attr"`
		Width  xlNum  `xml:"width,attr"`
		Hidden string `xml:"hidden,attr"`
	} `xml:"cols>col"`
	Rows []struct {
		R      int    `xml:"r,attr"`
		Ht     string `xml:"ht,attr"`
		Custom string `xml:"customHeight,attr"`
		Hidden string `xml:"hidden,attr"`
		Cells  []struct {
			R  string  `xml:"r,attr"`
			S  int     `xml:"s,attr"`
			T  string  `xml:"t,attr"`
			F  *string `xml:"f"`
			V  string  `xml:"v"`
			Is xlText  `xml:"is"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
	Merges []struct {
		Ref string `xml:"ref,attr"`
	} `xml:"mergeCells>mergeCell"`
	Cond []struct {
		Ref string `xml:"sqref,attr"`
	} `xml:"conditionalFormatting"`
	Margins *struct {
		L xlNum `xml:"left,attr"`
		R xlNum `xml:"right,attr"`
		T xlNum `xml:"top,attr"`
		B xlNum `xml:"bottom,attr"`
	} `xml:"pageMargins"`
	Setup struct {
		Paper  int    `xml:"paperSize,attr"`
		Scale  xlNum  `xml:"scale,attr"`
		Orient string `xml:"orientation,attr"`
		FitW   string `xml:"fitToWidth,attr"`
	} `xml:"pageSetup"`
	HeadFoot struct {
		XML string `xml:",innerxml"`
	} `xml:"headerFooter"`
	RowBreaks []struct {
		ID int `xml:"id,attr"`
	} `xml:"rowBreaks>brk"`
	ColBreaks []struct {
		ID int `xml:"id,attr"`
	} `xml:"colBreaks>brk"`
	Back   *struct{} `xml:"picture"` // varaq foni
	Tables []struct {
	} `xml:"tableParts>tablePart"`
}

func xlTrue(s string) bool { return s == "1" || strings.EqualFold(s, "true") }

// colMM - Excel ustun kengligi (belgi) -> mm: 11 punktli standart şriftda bitta belgi 7 piksel, 96 dpi.
func colMM(w float64) float64 { return math.Trunc((256*w+18)/256*7) * 25.4 / 96 }

// ReadBlank - blankning birinçi varag'i.
func ReadBlank(data []byte) (*Blank, error) {
	b, err := openTemplate(data)
	if err != nil {
		return nil, err
	}
	var sh xlSheet
	if bytes.Count(b.files[b.sheetPath], []byte("<")) > maxNodes || bytes.Count(b.files["xl/sharedStrings.xml"], []byte("<")) > maxTextNodes {
		return nil, errBlankLarge
	}
	if err := xml.Unmarshal(b.files[b.sheetPath], &sh); err != nil {
		return nil, fmt.Errorf("xlsx blank: varaq öqilmadi: %w", err)
	}
	var sst struct {
		SI []xlText `xml:"si"`
	}
	if raw := b.files["xl/sharedStrings.xml"]; raw != nil {
		if err := xml.Unmarshal(raw, &sst); err != nil {
			return nil, fmt.Errorf("xlsx blank: sharedStrings: %w", err)
		}
	}
	// Umumiy matn bir marta yiğiladi: unga minglab katak murojaat qilişi mumkin.
	type sharedText struct {
		text        string
		mixed, done bool
	}
	texts := make([]sharedText, len(sst.SI))
	shared := func(i int) (string, bool) {
		x := &texts[i]
		if !x.done {
			x.text, x.mixed = sst.SI[i].text()
			x.text, x.done = strings.ReplaceAll(x.text, "\r\n", "\n"), true
		}
		return x.text, x.mixed
	}
	shift := 0.0
	if b.date1904() {
		shift = days1904
	}
	size := 0
	styles := readStyles(b.files["xl/styles.xml"], b.themeColors())
	style := func(i int) BlankStyle {
		if i >= 0 && i < len(styles) {
			return styles[i]
		}
		return BlankStyle{Size: 11, bottom: true}
	}

	out := &Blank{Rows: map[int]*BlankRow{}, DefaultCol: colMM(9.14)}
	notes := map[string][]string{}
	note := func(code, cell string) {
		if _, ok := notes[code]; !ok {
			notes[code] = nil
		}
		if cell != "" {
			notes[code] = append(notes[code], cell)
		}
	}
	if sh.Format.Width > 0 {
		out.DefaultCol = colMM(float64(sh.Format.Width))
	}
	if len(sh.Merges) > maxMerges {
		return nil, fmt.Errorf("xlsx blank: %d ta birlaştirilgan katak, köpi bilan %d ta", len(sh.Merges), maxMerges)
	}
	span := 0
	for _, c := range sh.Cols {
		if c.Min < 1 || c.Max < c.Min {
			continue
		}
		last := min(c.Max, maxBlankCol)
		if span += max(last-c.Min+1, 1); span > 2*maxBlankCol { // töğri faylda ustunlar takrorlanmaydi
			return nil, fmt.Errorf("xlsx blank: ustunlar tavsifi (cols) buzuq")
		}
		for i := c.Min; i <= last; i++ {
			for len(out.Cols) < i {
				out.Cols = append(out.Cols, out.DefaultCol)
			}
			switch {
			case xlTrue(c.Hidden):
				out.Cols[i-1] = 0
			case c.Width > 0:
				out.Cols[i-1] = colMM(float64(c.Width))
			}
		}
	}
	next := 1
	for _, r := range sh.Rows {
		if r.R == 0 {
			r.R = next
		}
		if r.R < 1 || r.R > maxBlankRow {
			return nil, fmt.Errorf("xlsx blank: qator raqami %d", r.R)
		}
		next = r.R + 1
		row := &BlankRow{Hidden: xlTrue(r.Hidden), Cells: map[int]*BlankCell{}}
		ht := 0.0
		if n, ok := parseNum(r.Ht); ok && xlTrue(r.Custom) {
			ht = n
			row.Height = ht * ptMM
			row.Hidden = row.Hidden || ht == 0
		}
		col := -1
		for _, c := range r.Cells {
			col++
			if c.R != "" {
				i, ok := colIndex(c.R)
				if !ok || i >= maxBlankCol {
					return nil, fmt.Errorf("xlsx blank: katak manzili %q", c.R)
				}
				col = i
			}
			ref := CellRef(r.R, col)
			cell := &BlankCell{Style: style(c.S)}
			mixed := false
			switch c.T {
			case "s":
				if i, err := strconv.Atoi(strings.TrimSpace(c.V)); err == nil && i >= 0 && i < len(sst.SI) {
					cell.Text, mixed = shared(i)
				}
			case "inlineStr":
				cell.Text, mixed = c.Is.text()
			case "b":
				cell.Text = map[string]string{"1": "TRUE", "0": "FALSE"}[strings.TrimSpace(c.V)]
			case "", "n":
				if cell.Text = strings.TrimSpace(c.V); cell.Text != "" {
					cell.Num = true
					if f, err := strconv.ParseFloat(cell.Text, 64); err == nil && cell.Style.date {
						cell.Text = blankDate(f + shift)
					} else if cell.Style.NumFmt != "" {
						note("number_format", ref)
					}
				}
			default: // str, e
				cell.Text = c.V
			}
			if c.F != nil {
				note("formula", strings.TrimSpace(ref+" ="+*c.F))
				cell.Text, cell.Num = "", false
			}
			cell.Text = strings.ReplaceAll(cell.Text, "\r\n", "\n")
			if size += len(cell.Text); size > maxBlankText {
				return nil, errBlankLarge
			}
			if !row.Hidden && (col >= len(out.Cols) || out.Cols[col] > 0) {
				if mixed {
					note("rich_text", ref)
				}
				if cell.Text != "" && cell.Style.bottom && !cell.Style.Wrap && ht >= 2.5*cell.Style.Size {
					note("valign", ref) // baland qatorda matn Excel'da pastda, maketda tepada turadi
				}
				for _, code := range cell.Style.lost {
					if cell.Text != "" || code == "border_style" || code == "fill_pattern" {
						note(code, ref)
					}
				}
			}
			row.Cells[col] = cell
		}
		out.Rows[r.R] = row
		out.MaxRow = max(out.MaxRow, r.R)
	}
	for _, m := range sh.Merges {
		if r, ok := parseRange(m.Ref); ok {
			out.Merges = append(out.Merges, r)
		}
	}
	for _, c := range sh.Cond {
		note("conditional", c.Ref)
	}
	if strings.TrimSpace(sh.HeadFoot.XML) != "" {
		note("header_footer", "")
	}
	for _, r := range sh.RowBreaks {
		note("page_break", CellRef(r.ID+1, 0))
	}
	for _, r := range sh.ColBreaks {
		note("page_break", CellRef(1, r.ID))
	}
	if sh.Back != nil {
		note("picture", "")
	}
	if len(sh.Tables) > 0 {
		note("table_style", "")
	}
	b.pictures(note)
	b.definedNames(out, note)

	out.Page = BlankPage{Size: "A4", Paper: sh.Setup.Paper, Landscape: sh.Setup.Orient == "landscape", Scale: 1, Margins: [4]float64{19.1, 17.8, 19.1, 17.8},
		Fit: xlTrue(sh.Pr.Setup.Fit) && sh.Setup.FitW != "0"}
	if sh.Setup.Paper != 0 {
		out.Page.Size = papers[sh.Setup.Paper]
	}
	if m := sh.Margins; m != nil {
		out.Page.Margins = [4]float64{float64(m.T) * 25.4, float64(m.R) * 25.4, float64(m.B) * 25.4, float64(m.L) * 25.4}
	}
	if s := sh.Setup.Scale; s >= 10 && s <= 400 && !xlTrue(sh.Pr.Setup.Fit) {
		out.Page.Scale = float64(s) / 100
	}
	for _, code := range sortedNotes(notes) {
		out.Notes = append(out.Notes, Note{Code: code, Cells: notes[code]})
	}
	return out, nil
}

var errBlankLarge = errors.New("blank juda katta: birinçi varaqda kataklar yoki matn haddan taşqari köp")

// date1904 - kitob sanalari 1904-yildan sanaladi (eski Mac Excel).
func (b *tplBook) date1904() bool { return date1904(b.files["xl/workbook.xml"]) }

func date1904(workbook []byte) bool {
	var wb struct {
		Pr struct {
			On string `xml:"date1904,attr"`
		} `xml:"workbookPr"`
	}
	return xml.Unmarshal(workbook, &wb) == nil && xlTrue(wb.Pr.On)
}

func sortedNotes(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func blankDate(f float64) string {
	s := excelDate(f)
	if len(s) < 10 {
		return s
	}
	d := s[8:10] + "." + s[5:7] + "." + s[:4]
	if len(s) >= 16 {
		d += " " + s[11:16]
	}
	return d
}

// definedNames - çop etiş sohasi va takrorlanadigan qatorlar; boşqa varaqlar bor bölsa - eslatma.
func (b *tplBook) definedNames(out *Blank, note func(code, cell string)) {
	var wb struct {
		Sheets []struct {
			Name  string `xml:"name,attr"`
			State string `xml:"state,attr"`
		} `xml:"sheets>sheet"`
		Names []struct {
			Name  string `xml:"name,attr"`
			Sheet string `xml:"localSheetId,attr"`
			Ref   string `xml:",chardata"`
		} `xml:"definedNames>definedName"`
	}
	if xml.Unmarshal(b.files["xl/workbook.xml"], &wb) != nil {
		return
	}
	for i, s := range wb.Sheets {
		if i > 0 && s.State == "" {
			note("other_sheets", s.Name)
		}
	}
	for _, n := range wb.Names {
		if n.Sheet != "0" {
			continue
		}
		for _, part := range splitRefs(n.Ref) {
			part = part[strings.LastIndexByte(part, '!')+1:]
			switch n.Name {
			case "_xlnm.Print_Area":
				if r, ok := parseRange(part); ok && out.Area.R1 == 0 {
					out.Area = r
				} else {
					note("print_area", part)
				}
			case "_xlnm.Print_Titles":
				if m := rowRangeRe.FindStringSubmatch(part); m != nil {
					out.TitleFrom, _ = strconv.Atoi(m[1])
					out.TitleTo, _ = strconv.Atoi(m[2])
				} else {
					note("print_titles", part)
				}
			}
		}
	}
}

// splitRefs - vergul bilan ajratilgan oraliqlar; varaq nomidagi vergul (`'B, C'!$A$1`) ajratmaydi.
func splitRefs(s string) []string {
	quoted := false
	return strings.FieldsFunc(s, func(r rune) bool {
		if r == '\'' {
			quoted = !quoted
		}
		return r == ',' && !quoted
	})
}

// pictures - rasm, diagramma va izohlar joyi.
func (b *tplBook) pictures(note func(code, cell string)) {
	dir, file := path.Split(b.sheetPath)
	var rels struct {
		Rels []struct {
			Type   string `xml:"Type,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if xml.Unmarshal(b.files[dir+"_rels/"+file+".rels"], &rels) != nil {
		return
	}
	for _, r := range rels.Rels {
		target := strings.TrimPrefix(r.Target, "/")
		if !strings.HasPrefix(r.Target, "/") {
			target = path.Join(dir, r.Target)
		}
		switch path.Base(r.Type) {
		case "comments":
			var c struct {
				List []struct {
					Ref string `xml:"ref,attr"`
				} `xml:"commentList>comment"`
			}
			if xml.Unmarshal(b.files[target], &c) == nil {
				for _, x := range c.List {
					note("comment", x.Ref)
				}
			}
		case "drawing":
			type anchor struct {
				From struct {
					Col int `xml:"col"`
					Row int `xml:"row"`
				} `xml:"from"`
				Pic *struct{} `xml:"pic"`
			}
			type anchors struct {
				Two []anchor `xml:"twoCellAnchor"`
				One []anchor `xml:"oneCellAnchor"`
				Abs []anchor `xml:"absoluteAnchor"`
			}
			var d struct {
				anchors
				Alt []struct {
					Choice anchors `xml:"Choice"`
				} `xml:"AlternateContent"`
			}
			if xml.Unmarshal(b.files[target], &d) != nil {
				note("picture", "")
				continue
			}
			all := append(append(d.Two, d.One...), d.Abs...)
			for _, x := range d.Alt {
				all = append(append(append(all, x.Choice.Two...), x.Choice.One...), x.Choice.Abs...)
			}
			for _, a := range all {
				code := "drawing"
				if a.Pic != nil {
					code = "picture"
				}
				note(code, CellRef(a.From.Row+1, max(a.From.Col, 0)))
			}
		}
	}
}

type xlColor struct {
	RGB     string `xml:"rgb,attr"`
	Theme   *int   `xml:"theme,attr"`
	Indexed *int   `xml:"indexed,attr"`
	Tint    xlNum  `xml:"tint,attr"`
}

type xlLine struct {
	Style string `xml:"style,attr"`
}

type xlVal struct {
	Val *string `xml:"val,attr"`
}

func (v *xlVal) on() bool { return v != nil && (v.Val == nil || xlTrue(*v.Val)) }

// indexedColors - Excel'ning eski palitrasi, 8..63.
const indexedColors = "000000FFFFFFFF000000FF000000FFFFFF00FF00FF00FFFF8000000080000000808080008000800080" +
	"80C0C0C08080809999FF993366FFFFCCCCFFFF660066FF80800066CCCCCCFF000080FF00FFFFFF0000FFFF800080800000008080" +
	"0000FF00CCFFCCFFFFCCFFCCFFFF9999CCFFFF99CCCC99FFFFCC993366FF33CCCC99CC00FFCC00FF9900FF6600666699969696" +
	"003366339966003300333300993300993366333399333333"

// hex - "#rrggbb"; "" - avtomatik yoki nomaʼlum rang.
func (c *xlColor) hex(theme []string) string {
	if c == nil {
		return ""
	}
	rgb := ""
	switch {
	case len(c.RGB) == 8:
		rgb = c.RGB[2:]
	case len(c.RGB) == 6:
		rgb = c.RGB
	case c.Theme != nil && *c.Theme >= 0 && *c.Theme < len(theme):
		rgb = theme[*c.Theme]
	case c.Indexed != nil && *c.Indexed >= 0 && *c.Indexed < 64:
		i := *c.Indexed
		if i >= 8 {
			i -= 8
		}
		rgb = indexedColors[i*6 : i*6+6]
	}
	n, err := strconv.ParseUint(rgb, 16, 32)
	if len(rgb) != 6 || err != nil {
		return ""
	}
	ch := [3]float64{float64(n >> 16), float64(n >> 8 & 255), float64(n & 255)}
	for i, v := range ch {
		if t := math.Max(-1, math.Min(1, float64(c.Tint))); t < 0 {
			ch[i] = v * (1 + t)
		} else {
			ch[i] = v + (255-v)*t
		}
	}
	return fmt.Sprintf("#%02x%02x%02x", int(math.Round(ch[0])), int(math.Round(ch[1])), int(math.Round(ch[2])))
}

// themeColors - mavzu ranglari Excel tartibida (lt1, dk1, lt2, dk2, accent1..6, ...).
func (b *tplBook) themeColors() []string {
	type clr struct {
		Sys struct {
			Last string `xml:"lastClr,attr"`
		} `xml:"sysClr"`
		RGB struct {
			Val string `xml:"val,attr"`
		} `xml:"srgbClr"`
	}
	var th struct {
		Scheme struct {
			Colors []struct {
				clr
				XMLName xml.Name
			} `xml:",any"`
		} `xml:"themeElements>clrScheme"`
	}
	if raw := b.files["xl/theme/theme1.xml"]; raw == nil || xml.Unmarshal(raw, &th) != nil {
		return []string{"FFFFFF", "000000"}
	}
	by := map[string]string{}
	for _, c := range th.Scheme.Colors {
		by[c.XMLName.Local] = c.RGB.Val + c.Sys.Last
	}
	out := make([]string, 0, 12)
	for _, k := range []string{"lt1", "dk1", "lt2", "dk2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink"} {
		out = append(out, by[k])
	}
	return out
}

// builtinFormats - raqamli örnatilgan formatlar.
var builtinFormats = map[int]string{1: "0", 2: "0.00", 3: "#,##0", 4: "#,##0.00", 9: "0%", 10: "0.00%", 11: "0.00E+00", 12: "# ?/?", 13: "# ??/??",
	37: "#,##0", 38: "#,##0", 39: "#,##0.00", 40: "#,##0.00", 41: "#,##0", 42: "#,##0", 43: "#,##0.00", 44: "#,##0.00", 48: "##0.0E+0"}

// readStyles - cellXfs böyiça tayyor uslublar.
func readStyles(raw []byte, theme []string) []BlankStyle {
	var st struct {
		NumFmts []struct {
			ID   int    `xml:"numFmtId,attr"`
			Code string `xml:"formatCode,attr"`
		} `xml:"numFmts>numFmt"`
		Fonts []struct {
			B      *xlVal `xml:"b"`
			I      *xlVal `xml:"i"`
			U      *xlVal `xml:"u"`
			Strike *xlVal `xml:"strike"`
			Sz     struct {
				Val xlNum `xml:"val,attr"`
			} `xml:"sz"`
			Color *xlColor `xml:"color"`
			Vert  struct {
				Val string `xml:"val,attr"`
			} `xml:"vertAlign"`
		} `xml:"fonts>font"`
		Fills []struct {
			Pattern struct {
				Type string   `xml:"patternType,attr"`
				Fg   *xlColor `xml:"fgColor"`
			} `xml:"patternFill"`
			Gradient *struct{} `xml:"gradientFill"`
		} `xml:"fills>fill"`
		Borders []struct {
			Up    string `xml:"diagonalUp,attr"`
			Down  string `xml:"diagonalDown,attr"`
			Left  xlLine `xml:"left"`
			Right xlLine `xml:"right"`
			Top   xlLine `xml:"top"`
			Bot   xlLine `xml:"bottom"`
		} `xml:"borders>border"`
		Xfs []struct {
			NumFmt int `xml:"numFmtId,attr"`
			Font   int `xml:"fontId,attr"`
			Fill   int `xml:"fillId,attr"`
			Border int `xml:"borderId,attr"`
			Align  struct {
				H      string `xml:"horizontal,attr"`
				V      string `xml:"vertical,attr"`
				Wrap   string `xml:"wrapText,attr"`
				Rotate int    `xml:"textRotation,attr"`
				Indent int    `xml:"indent,attr"`
				Shrink string `xml:"shrinkToFit,attr"`
			} `xml:"alignment"`
		} `xml:"cellXfs>xf"`
	}
	if raw == nil || xml.Unmarshal(raw, &st) != nil {
		return nil
	}
	dates, _ := dateStyleSet(func(string) ([]byte, error) { return raw, nil })
	custom := map[int]string{}
	for _, f := range st.NumFmts {
		custom[f.ID] = f.Code
	}
	out := make([]BlankStyle, len(st.Xfs))
	for i, x := range st.Xfs {
		s := BlankStyle{Size: 11, date: dates[i], Wrap: xlTrue(x.Align.Wrap), bottom: x.Align.V == "" || x.Align.V == "bottom"}
		if code, ok := custom[x.NumFmt]; ok && !strings.EqualFold(code, "general") && code != "@" {
			s.NumFmt = code
		} else if !ok {
			s.NumFmt = builtinFormats[x.NumFmt]
		}
		lose := func(on bool, code string) {
			if on {
				s.lost = append(s.lost, code)
			}
		}
		if x.Font >= 0 && x.Font < len(st.Fonts) {
			f := st.Fonts[x.Font]
			s.Bold, s.Italic = f.B.on(), f.I.on()
			if f.Sz.Val > 0 {
				s.Size = float64(f.Sz.Val)
			}
			lose(f.U != nil && (f.U.Val == nil || *f.U.Val != "none") || f.Strike.on() || f.Vert.Val == "superscript" || f.Vert.Val == "subscript", "font_effect")
			if c := f.Color.hex(theme); c != "" && c != "#000000" {
				s.lost = append(s.lost, "font_color")
			}
		}
		if x.Fill >= 0 && x.Fill < len(st.Fills) {
			f := st.Fills[x.Fill]
			switch f.Pattern.Type {
			case "solid":
				if s.Fill = f.Pattern.Fg.hex(theme); s.Fill == "#ffffff" {
					s.Fill = ""
				}
			case "", "none":
			default:
				lose(x.Fill > 1, "fill_pattern")
			}
			lose(f.Gradient != nil, "fill_pattern")
		}
		if x.Border >= 0 && x.Border < len(st.Borders) {
			b := st.Borders[x.Border]
			other := xlTrue(b.Up) || xlTrue(b.Down)
			for _, side := range []struct {
				key  string
				line xlLine
			}{{"T", b.Top}, {"R", b.Right}, {"B", b.Bot}, {"L", b.Left}} {
				if side.line.Style != "" && side.line.Style != "none" {
					s.Border += side.key
					other = other || side.line.Style != "thin" && side.line.Style != "hair"
				}
			}
			lose(other, "border_style")
		}
		switch x.Align.H {
		case "left", "center", "right":
			s.Align = x.Align.H
		case "centerContinuous":
			s.Align = "center"
			lose(true, "align")
		case "justify", "distributed", "fill":
			lose(true, "align")
		}
		lose(x.Align.V == "center" || x.Align.V == "distributed" || x.Align.V == "justify", "valign")
		lose(x.Align.Rotate != 0, "rotation")
		lose(x.Align.Indent != 0, "indent")
		lose(xlTrue(x.Align.Shrink), "shrink")
		out[i] = s
	}
	return out
}
