package printdoc

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Excel blankdan maket (2027-01-01, O109). Natija - `print_forms[].layout` ning boşlangiç körinişi: matn, birlaştiriş, çegara, fon, ustun
// kengligi, qator balandligi va sahifa köçadi, jadval qatori `each` sohasiga aylanadi. Köçmagani - Notes: jim yöqolmaydi.

// Draft - yasalgan maket.
type Draft struct {
	Layout DraftLayout `json:"layout"`
	Notes  []xlsx.Note `json:"notes"`
}

// DraftLayout - YAML'dagi `layout:` ning özi (metadata rawLayout).
type DraftLayout struct {
	Page     DraftPage             `json:"page"`
	Columns  []float64             `json:"columns"`
	FontSize float64               `json:"font_size,omitempty"`
	Areas    []metadata.LayoutArea `json:"areas"`
}

type DraftPage struct {
	Size      string    `json:"size"`
	Landscape bool      `json:"landscape,omitempty"`
	Margins   []float64 `json:"margins"`
}

const (
	// blankFont - örnatilgan şrift (DejaVu) Excel'dagi Calibri va Arial'dan keng: harf şunça kiçrayadi, matn avvalgi eniga siğadi.
	blankFont       = 0.85
	blankMaxCells   = 2000
	blankMaxColumns = 40
	blankMaxWork    = 5_000_000
	blankMinSide    = 35 // mm: hoşiyalardan keyin qoladigan joy
)

var blankPlaceholder = regexp.MustCompile(`\{([A-Za-z0-9_#:.]+)\}`)

// placed - maket katagi: joyi blankning özidagi (yaşirinlar olib taşlangan) ustun va qatorlarda.
type placed struct {
	row, col, rows, cols int
	cell                 metadata.LayoutCell
	size                 float64
	wrap, auto           bool // auto - tekisligi berilmagan
	merged               bool
}

type fromBlank struct {
	b     *xlsx.Blank
	o     *metadata.PrintOwner
	cols  []int       // körinadigan ustunlar
	colAt map[int]int // blank ustuni -> cols indeksi
	notes []xlsx.Note
	noted map[string]bool // "kod katak": takrori yozilmaydi
	work  int             // birlaşgan kataklarda körilgan joylar
	check func(ph string) string
}

func (f *fromBlank) note(code, cell string) {
	if f.noted == nil {
		f.noted = map[string]bool{}
		for _, n := range f.notes {
			for _, c := range n.Cells {
				f.noted[n.Code+" "+c] = true
			}
		}
	}
	seen := f.noted[code+" "+cell]
	f.noted[code+" "+cell] = true
	for i := range f.notes {
		if f.notes[i].Code == code {
			if cell != "" && !seen {
				f.notes[i].Cells = append(f.notes[i].Cells, cell)
			}
			return
		}
	}
	n := xlsx.Note{Code: code}
	if cell != "" {
		n.Cells = []string{cell}
	}
	f.notes = append(f.notes, n)
}

// FromBlank - blankdan maket. check - blankdagi örinbosarning xatosi ("" - töğri); nil - tekşirilmaydi.
func FromBlank(data []byte, o *metadata.PrintOwner, check func(ph string) string) (*Draft, error) {
	b, err := xlsx.ReadBlank(data)
	if err != nil {
		return nil, err
	}
	f := &fromBlank{b: b, o: o, colAt: map[int]int{}, notes: b.Notes, check: check}
	rows, err := f.used()
	if err != nil {
		return nil, err
	}
	page, scale := f.page()

	d := &Draft{Layout: DraftLayout{Page: page}}
	names := map[string]bool{}
	type part struct {
		area  metadata.LayoutArea
		cells []placed
		rows  []int
	}
	var parts []*part
	kind := ""
	for i, r := range rows {
		sec := f.section(r)
		k := "text"
		switch {
		case sec != "":
			k = fmt.Sprintf("each:%d", i) // Excel har qatorni alohida takrorlaydi
		case b.TitleFrom > 0 && r >= b.TitleFrom && r <= b.TitleTo:
			k = "title"
		}
		if k != kind {
			kind = k
			base := "footer"
			switch {
			case sec != "":
				base = areaName(sec)
			case k == "title":
				base = "caption"
			case i == 0 || !slices.ContainsFunc(parts, func(p *part) bool { return p.area.Each != "" }):
				base = "header"
			}
			name := base
			for n := 2; names[strings.ToLower(name)]; n++ {
				name = fmt.Sprintf("%s%d", base, n)
			}
			names[strings.ToLower(name)] = true
			parts = append(parts, &part{area: metadata.LayoutArea{Name: name, Each: sec, Repeat: k == "title"}})
		}
		p := parts[len(parts)-1]
		p.rows = append(p.rows, r)
	}
	total := 0
	for _, p := range parts {
		p.cells = f.cells(p.rows, p.area.Each)
		if f.work > blankMaxWork {
			return nil, fmt.Errorf("birlaştirilgan kataklar ustma-ust tuşgan: blank fayli buzuq")
		}
		if total += len(p.cells); total > blankMaxCells {
			return nil, fmt.Errorf("blankda %d tadan köp katak: maketga siğmaydi", blankMaxCells)
		}
	}
	if total == 0 {
		return nil, fmt.Errorf("blank böş: birinçi varaqda matn ham, çegara ham yöq")
	}

	// Ustunlar: hamma soha uçun umumiy; heç bir katak boşlanmaydigan yoki tugamaydigan çegara keraksiz (tor ustunli blanklar uçun).
	bound := map[int]bool{0: true, len(f.cols): true}
	for _, p := range parts {
		for _, c := range p.cells {
			bound[c.col], bound[c.col+c.cols] = true, true
		}
	}
	at := make([]int, len(f.cols)+1) // eski çegara -> yangi ustun
	width := 0.0
	for i := range at {
		if i > 0 {
			width += f.width(i-1) * scale
		}
		at[i] = len(d.Layout.Columns)
		if i > 0 && bound[i] {
			d.Layout.Columns = append(d.Layout.Columns, math.Max(math.Floor(width*10+1e-6)/10, 0.1))
			width = 0
			at[i]++
		}
	}
	fitColumns(d.Layout.Columns, metadata.PageSizes[page.Size], page)
	if n := len(d.Layout.Columns); n > blankMaxColumns {
		return nil, fmt.Errorf("blankda %d ta ustun kerak, maketda köpi bilan %d ta: kataklarni birlaştiring yoki blankni özini işlating", n, blankMaxColumns)
	}

	// Eng köp uçragan ölçam - maketning umumiy şrifti.
	count := map[float64]int{}
	size := func(s float64) float64 { return math.Max(math.Round(s*blankFont*scale*2)/2, 5) }
	for _, p := range parts {
		for _, c := range p.cells {
			if c.cell.Text != "" {
				count[size(c.size)]++
			}
		}
	}
	d.Layout.FontSize = 9
	for s, n := range count {
		if best := count[d.Layout.FontSize]; s <= 36 && (n > best || n == best && s < d.Layout.FontSize) {
			d.Layout.FontSize = s
		}
	}

	cells := 0
	for _, p := range parts {
		for i := range p.cells {
			c := &p.cells[i]
			from := at[c.col]
			c.cols = at[c.col+c.cols] - from
			c.col = from
			if s := size(c.size); c.cell.Text != "" && s != d.Layout.FontSize {
				c.cell.Size = min(s, 72)
			}
		}
		p.area.Rows = layoutRows(p.cells, len(p.rows), len(d.Layout.Columns))
		for i, r := range p.rows {
			if row := b.Rows[r]; row != nil && row.Height > 0 {
				p.area.Rows[i].Height = math.Min(math.Round(row.Height*scale*10)/10, 300)
			}
			cells += len(p.area.Rows[i].Cells)
		}
		d.Layout.Areas = append(d.Layout.Areas, p.area)
	}
	if cells > blankMaxCells {
		return nil, fmt.Errorf("blankda %d ta katak, maketda köpi bilan %d ta", cells, blankMaxCells)
	}
	d.Notes = f.notes
	return d, nil
}

var areaNameRe = regexp.MustCompile(`[A-Za-z][A-Za-z0-9_]*`)

// areaName - jadval qismi nomidan soha nomi: soha harfdan boşlanadi va 40 belgidan oşmaydi (oxirida tartib raqami bölişi mumkin).
func areaName(section string) string {
	name := areaNameRe.FindString(section)
	if name == "" {
		return "rows"
	}
	return name[:min(len(name), 35)]
}

// pageSide - varaqning eni (0) yoki böyi (1) yotiqligi hisobga olinib.
func pageSide(size [2]float64, landscape bool, i int) float64 {
	if landscape {
		return size[1-i]
	}
	return size[i]
}

// fitColumns - 0,1 mm gaça kattalaştirilgan tor ustunlar uçun joy eng kengidan olinadi: jami varaqqa siğişi şart.
func fitColumns(columns []float64, size [2]float64, page DraftPage) {
	over := -int(math.Floor((pageSide(size, page.Landscape, 0)-page.Margins[1]-page.Margins[3])*10 + 1e-6))
	for _, c := range columns {
		over += int(math.Round(c * 10))
	}
	for ; over > 0; over-- {
		i := slices.Index(columns, slices.Max(columns))
		columns[i] = math.Round(columns[i]*10-1) / 10
	}
}

func (f *fromBlank) width(i int) float64 {
	if c := f.cols[i]; c < len(f.b.Cols) {
		return f.b.Cols[c]
	}
	return f.b.DefaultCol
}

func visible(c *xlsx.BlankCell) bool {
	return c != nil && (c.Text != "" || c.Style.Border != "" || c.Style.Fill != "")
}

func columnName(c int) string { return strings.TrimRight(xlsx.CellRef(0, c), "0") }

// shown - oraliqda yaşirin bölmagan qator yoki ustun bormi.
func shown(from, to int, hidden func(int) bool) bool {
	for i := from; i <= to; i++ {
		if !hidden(i) {
			return true
		}
	}
	return false
}

// used - çop etiladigan qatorlar va ustunlar: çop etiş sohasi yoki işlatilgan kataklar.
func (f *fromBlank) used() ([]int, error) {
	b := f.b
	area := b.Area
	if area.R1 == 0 {
		area = xlsx.BlankRange{R1: 1, C1: 0, R2: 0, C2: -1}
		hidden := func(c int) bool { return c < len(b.Cols) && b.Cols[c] == 0 }
		lostCols, lostRows := map[int]bool{}, map[int]bool{} // yaşirin, lekin içida maʼlumot bor
		for r, row := range b.Rows {
			for c, cell := range row.Cells {
				switch {
				case !visible(cell):
				case row.Hidden:
					lostRows[r] = true
				case hidden(c):
					lostCols[c] = true
				default:
					area.R2, area.C2 = max(area.R2, r), max(area.C2, c)
				}
			}
		}
		for _, m := range b.Merges { // birlaşgan katakning matni birinçisida, eni esa oxirigaça
			seen := shown(m.C1, m.C2, hidden) && shown(m.R1, m.R2, func(r int) bool { return b.Rows[r] != nil && b.Rows[r].Hidden })
			if row := b.Rows[m.R1]; seen && row != nil && visible(row.Cells[m.C1]) {
				area.R2, area.C2 = max(area.R2, m.R2), max(area.C2, m.C2)
			}
		}
		for area.C2 >= 0 && hidden(area.C2) {
			area.C2--
		}
		for area.R2 > 0 && b.Rows[area.R2] != nil && b.Rows[area.R2].Hidden {
			area.R2--
		}
		for _, c := range slices.Sorted(maps.Keys(lostCols)) {
			f.note("hidden", columnName(c))
		}
		for _, r := range slices.Sorted(maps.Keys(lostRows)) {
			f.note("hidden", fmt.Sprint(r))
		}
	}
	if area.R2 < 1 {
		return nil, fmt.Errorf("blank böş: birinçi varaqda matn ham, çegara ham yöq")
	}
	if area.R2-area.R1 >= blankMaxCells || area.C2-area.C1 >= 1000 {
		return nil, fmt.Errorf("blank juda katta: %d qator, %d ustun", area.R2-area.R1+1, area.C2-area.C1+1)
	}
	for c := area.C1; c <= area.C2; c++ {
		if c < len(b.Cols) && b.Cols[c] == 0 {
			f.note("hidden", columnName(c))
			continue
		}
		f.colAt[c] = len(f.cols)
		f.cols = append(f.cols, c)
	}
	var rows []int
	for r := area.R1; r <= area.R2; r++ {
		if row := b.Rows[r]; row != nil && row.Hidden {
			f.note("hidden", fmt.Sprint(r))
			continue
		}
		rows = append(rows, r)
	}
	if len(f.cols) == 0 || len(rows) == 0 {
		return nil, fmt.Errorf("blankning hamma ustuni yoki qatori yaşirin")
	}
	return rows, nil
}

// page - sahifa va masştab: ustunlar siğmasa kiçrayadi (Excel ularni keyingi betga ötkazardi).
func (f *fromBlank) page() (DraftPage, float64) {
	p := f.b.Page
	if p.Size == "" {
		f.note("paper", fmt.Sprint(p.Paper))
		p.Size = "A4"
	}
	out := DraftPage{Size: p.Size, Landscape: p.Landscape}
	for _, m := range p.Margins {
		out.Margins = append(out.Margins, math.Round(math.Max(0, math.Min(m, 50))*10)/10)
	}
	// Kiçik qoğozda keng hoşiya matnga joy qoldirmasligi mumkin: hoşiyalar teng kiçrayadi.
	size := metadata.PageSizes[p.Size]
	w := pageSide(size, p.Landscape, 0)
	for i, side := range []float64{pageSide(size, p.Landscape, 1), w} {
		if a, b := &out.Margins[i], &out.Margins[i+2]; side-*a-*b < blankMinSide {
			k := (side - blankMinSide) / (*a + *b)
			*a, *b = math.Floor(*a*k*10)/10, math.Floor(*b*k*10)/10
		}
	}
	avail, total := w-out.Margins[1]-out.Margins[3], 0.0
	for i := range f.cols {
		total += f.width(i)
	}
	scale := p.Scale
	if total*scale > avail {
		scale = avail / total
		if !p.Fit {
			f.note("scaled", fmt.Sprintf("%d%%", int(math.Round(scale*100))))
		}
	}
	return out, scale
}

// section - qator qaysi jadval qismiga tegişli (xlsx.Fill qoidasi: birinçi `{qism.maydon}`).
func (f *fromBlank) section(r int) string {
	row := f.b.Rows[r]
	if row == nil {
		return ""
	}
	for _, c := range sortedCols(row.Cells) {
		for _, m := range blankPlaceholder.FindAllStringSubmatch(row.Cells[c].Text, -1) {
			if sec, _, ok := strings.Cut(m[1], "."); ok && !strings.Contains(m[1], ":") && f.o.Sections[sec] != nil && f.shown(r, c) {
				return sec
			}
		}
	}
	return ""
}

// shown - katak maketga kiradimi: ustuni körinadi yoki undan boşlangan birlaşma körinadigan ustunga yetadi. Yaşirin yoki çop
// sohasidan taşqaridagi örinbosar qatorni takrorlatmaydi.
func (f *fromBlank) shown(r, c int) bool {
	if _, ok := f.colAt[c]; ok {
		return true
	}
	return slices.ContainsFunc(f.b.Merges, func(m xlsx.BlankRange) bool {
		return m.R1 == r && m.C1 == c && slices.ContainsFunc(f.cols, func(k int) bool { return k > c && k <= m.C2 })
	})
}

func sortedCols(m map[int]*xlsx.BlankCell) []int {
	out := make([]int, 0, len(m))
	for c := range m {
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}

// cells - bitta sohaning kataklari. Birlaşgan katak soha çegarasidan ötsa bölinadi, matni birinçi bölagida.
func (f *fromBlank) cells(rows []int, each string) []placed {
	var out []placed
	busy := map[[2]int]bool{} // soha qatori, ustun
	index := map[int]int{}
	for i, r := range rows {
		index[r] = i
	}
	get := func(r, c int) *xlsx.BlankCell {
		if row := f.b.Rows[r]; row != nil {
			return row.Cells[c]
		}
		return nil
	}
	add := func(p placed, src *xlsx.BlankCell, ref string) {
		s := src.Style
		p.cell.Bold, p.cell.Italic, p.cell.Fill, p.cell.Align = s.Bold, s.Italic, s.Fill, s.Align
		p.size, p.wrap, p.auto = s.Size, s.Wrap, s.Align == ""
		var num bool
		p.cell.Text, num = f.text(src, each, ref)
		if p.auto && num {
			p.cell.Align = "right"
		}
		if p.cell.Align == "left" {
			p.cell.Align = ""
		}
		if p.cell.Border == "TRBL" {
			p.cell.Border = "all"
		}
		if p.cell.Text == "" { // bezak faqat matnniki
			p.cell.Bold, p.cell.Italic, p.cell.Align = false, false, ""
		}
		if p.cell.Text == "" && p.cell.Border == "" && p.cell.Fill == "" && !p.merged {
			return
		}
		for i := p.row; i < p.row+p.rows; i++ {
			for k := p.col; k < p.col+p.cols; k++ {
				busy[[2]int{i, k}] = true
			}
		}
		out = append(out, p)
	}
	for _, m := range f.b.Merges {
		var rs, cs []int
		if len(f.cols) == 0 || m.C2 < f.cols[0] || m.C1 > f.cols[len(f.cols)-1] { // çop sohasidan taşqarida
			continue
		}
		for _, r := range rows {
			if r >= m.R1 && r <= m.R2 {
				rs = append(rs, r)
			}
		}
		if len(rs) == 0 || f.work > blankMaxWork {
			continue
		}
		for _, c := range f.cols {
			if c >= m.C1 && c <= m.C2 {
				cs = append(cs, c)
			}
		}
		if f.work += len(f.cols) + len(rs)*len(cs); len(cs) == 0 || f.work > blankMaxWork {
			continue
		}
		if slices.ContainsFunc(rs, func(r int) bool { // ustma-ust tuşgani - buzuq faylda
			return slices.ContainsFunc(cs, func(c int) bool { return busy[[2]int{index[r], f.colAt[c]}] })
		}) {
			f.note("merge_overlap", xlsx.CellRef(m.R1, m.C1)+":"+xlsx.CellRef(m.R2, m.C2))
			continue
		}
		src := &xlsx.BlankCell{Style: xlsx.BlankStyle{Size: 11}}
		if first := get(m.R1, m.C1); first != nil {
			*src = *first
		}
		if rs[0] != f.first(m.R1) { // davomi: matni oldingi sohada qoldi
			f.note("merge_split", xlsx.CellRef(m.R1, m.C1)+":"+xlsx.CellRef(m.R2, m.C2))
			src.Text = ""
		}
		p := placed{row: index[rs[0]], col: f.colAt[cs[0]], rows: len(rs), cols: len(cs), merged: true}
		side := func(key string, r, c []int) { // çegara - birlaşgan kataklarning çet tomonidagisi
			for _, i := range r {
				for _, k := range c {
					if x := get(i, k); x != nil && strings.Contains(x.Style.Border, key) {
						p.cell.Border += key
						return
					}
				}
			}
		}
		side("T", rs[:1], cs)
		side("R", rs, cs[len(cs)-1:])
		side("B", rs[len(rs)-1:], cs)
		side("L", rs, cs[:1])
		add(p, src, xlsx.CellRef(m.R1, m.C1))
	}
	for i, r := range rows {
		row := f.b.Rows[r]
		if row == nil {
			continue
		}
		for _, c := range sortedCols(row.Cells) {
			k, ok := f.colAt[c]
			if !ok || busy[[2]int{i, k}] {
				continue
			}
			p := placed{row: i, col: k, rows: 1, cols: 1}
			p.cell.Border = row.Cells[c].Style.Border
			add(p, row.Cells[c], xlsx.CellRef(r, c))
		}
	}
	slices.SortFunc(out, func(a, b placed) int {
		if a.row != b.row {
			return a.row - b.row
		}
		return a.col - b.col
	})
	f.overflow(out, busy)
	return out
}

// first - m qatoridan boşlab birinçi körinadigan qator.
func (f *fromBlank) first(r int) int {
	if f.b.Area.R1 > r {
		r = f.b.Area.R1
	}
	for ; f.b.Rows[r] != nil && f.b.Rows[r].Hidden; r++ {
	}
	return r
}

// overflow - Excel'da uzun matn yonidagi böş kataklar ustiga çiqib turadi; maketda şu ustunlar katakning öziga qöşiladi.
func (f *fromBlank) overflow(cells []placed, busy map[[2]int]bool) {
	for i := range cells {
		c := &cells[i]
		if c.merged || c.wrap || c.cell.Text == "" || c.cell.Border != "" || c.cell.Fill != "" {
			continue
		}
		free := func(k int) bool { return k >= 0 && k < len(f.cols) && !busy[[2]int{c.row, k}] }
		switch c.cell.Align {
		case "right":
			for free(c.col - 1) {
				c.col--
				c.cols++
				busy[[2]int{c.row, c.col}] = true
			}
		case "":
			// Yonida öngga tekislangan matn bölsa, böş joy ikkalasiga bölinadi: çapdagisi öz eniniça oladi.
			until := math.Inf(1)
			if i+1 < len(cells) && cells[i+1].row == c.row && cells[i+1].cell.Align == "right" && !cells[i+1].merged {
				until = float64(len([]rune(c.cell.Text))) * c.size * ptToMM * 0.6
			}
			w := f.width(c.col)
			for free(c.col+c.cols) && w < until {
				w += f.width(c.col + c.cols)
				busy[[2]int{c.row, c.col + c.cols}] = true
				c.cols++
			}
		}
	}
}

// text - katak matni maket örinbosarlari bilan; num - son çiqadi (Excel uni öngga tekislaydi).
func (f *fromBlank) text(c *xlsx.BlankCell, each, ref string) (string, bool) {
	num := c.Num
	text := blankPlaceholder.ReplaceAllStringFunc(c.Text, func(m string) string {
		ph := m[1 : len(m)-1]
		whole := strings.TrimSpace(c.Text) == m
		number := func(d metadata.FieldDef) {
			if d.Type.IsNumeric() {
				num = num || whole
				if c.Style.NumFmt != "" && !sameScale(c.Style.NumFmt, d) {
					f.note("number_format", ref)
				}
			}
		}
		if f.check != nil && f.check(ph) != "" { // saqlab bölmaydigan örinbosar: oddiy matn bölib qoladi
			f.note("unknown_field", ref+" "+m)
			return "(" + ph + ")"
		}
		if name, ok := strings.CutPrefix(ph, "const:"); ok {
			return "{const." + name + "}"
		}
		if rest, ok := strings.CutPrefix(ph, "sum:"); ok {
			sec, col, _ := strings.Cut(rest, ".")
			for _, d := range f.o.Sections[sec] {
				if d.Name == col {
					number(d)
				}
			}
			return m
		}
		if sec, col, ok := strings.Cut(ph, "."); ok && !strings.Contains(ph, ":") && f.o.Sections[sec] != nil {
			if sec != each { // Excel bunday katakni böş qoldiradi
				f.note("other_section", ref+" "+m)
				return ""
			}
			if col == "#" {
				num = num || whole
				return "{n}"
			}
			for _, d := range f.o.Sections[sec] {
				if d.Name == col {
					number(d)
					if col == "n" { // maketda {n} - doim qator raqami
						f.note("name_clash", ref+" "+m)
					}
				}
			}
			return "{" + col + "}"
		}
		for _, d := range f.o.Sections[each] {
			if d.Name == ph { // maketda qator ustuni sarlavha maydonidan ustun
				f.note("name_clash", ref+" "+m)
			}
		}
		for _, d := range f.o.Fields {
			if d.Name == ph {
				number(d)
			}
		}
		return m
	})
	// Örinbosar bölmagan qavs maketda örinbosar deb öqiladi.
	if strings.ContainsAny(blankPlaceholder.ReplaceAllString(text, ""), "{}") {
		f.note("braces", ref)
		var b strings.Builder
		from := 0
		plain := strings.NewReplacer("{", "(", "}", ")")
		for _, m := range blankPlaceholder.FindAllStringIndex(text, -1) {
			b.WriteString(plain.Replace(text[from:m[0]]))
			b.WriteString(text[m[0]:m[1]])
			from = m[1]
		}
		b.WriteString(plain.Replace(text[from:]))
		text = b.String()
	}
	if strings.TrimSpace(text) == "" {
		text = ""
	}
	return text, num
}

// sameScale - Excel formati sonni maketdagidek çiqaradimi: kasr xonalari maydonniki bilan teng, qöşimça belgi yöq.
func sameScale(format string, f metadata.FieldDef) bool {
	format, _, _ = strings.Cut(format, ";")
	_, frac, _ := strings.Cut(format, ".")
	scale := 0
	if f.Type == metadata.TypeDecimal {
		scale = f.Scale
	}
	return strings.Trim(format, "#0,. ") == "" && frac == strings.Repeat("0", scale)
}

// layoutRows - kataklar maket qatorlariga (metadata.PlaceCells qoidasi): oradagi böş ustunlarga böş katak, rowspan band qilgani taşlanadi.
func layoutRows(cells []placed, rows, columns int) []metadata.LayoutRow {
	out := make([]metadata.LayoutRow, rows)
	busy := make([]int, columns) // şu qatorgaça (kirmaydi) band
	next := 0
	for r := range out {
		out[r].Cells = []metadata.LayoutCell{}
		gap := 0
		at := 0
		flush := func() {
			if gap > 0 {
				c := metadata.LayoutCell{}
				if gap > 1 {
					c.Span = gap
				}
				out[r].Cells = append(out[r].Cells, c)
				gap = 0
			}
		}
		skip := func(to int) {
			for ; at < to; at++ {
				if busy[at] > r {
					flush()
				} else {
					gap++
				}
			}
		}
		for ; next < len(cells) && cells[next].row == r; next++ {
			c := cells[next]
			if c.cols == 0 {
				continue
			}
			skip(c.col)
			flush()
			if c.cols > 1 {
				c.cell.Span = c.cols
			}
			if c.rows > 1 {
				c.cell.RowSpan = c.rows
			}
			out[r].Cells = append(out[r].Cells, c.cell)
			for ; at < c.col+c.cols; at++ {
				busy[at] = r + c.rows
			}
		}
	}
	return out
}
