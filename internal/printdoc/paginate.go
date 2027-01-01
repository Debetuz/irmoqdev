package printdoc

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Sahifalaş (2027-01-01, O108): matn qatorlari, qator balandligi, sahifa çegarasi va takrorlanadigan şapka FAQAT şu yerda
// hisoblanadi. Brauzer va PDF tayyor natijani çizadi - ikkalasida sahifalar bir xil.
//
// Qoidalar: rowspan bilan boğlangan qatorlar bitta blok va bir sahifada turadi (sahifadan baland blok qatorlar orasidan
// bölinadi, davomi keyingi sahifaga ötadi); sahifadan baland qator matn qatorlari orasidan bölinadi; şapka (`repeat`)
// keyingi qatordan ajralib sahifa oxirida qolmaydi va sahifa jadval qatori bilan boşlansa takrorlanadi.

// item - sahifalaşdan oldingi qator.
type item struct {
	Row
	block     int // blokning birinçi qatori (items içida)
	repeat    bool
	from, til int // takrorlanadigan şapka qatorlari (items içida); from == til - yöq
	headH     float64
}

const eps = 0.01 // mm

func usableHeight(p metadata.LayoutPage) float64 {
	return math.Max(p.Height-p.Margins[0]-p.Margins[2], 10)
}

// Build - çiqarişlar röyxatidan tayyor varaq. Nomaʼlum soha - xato; parametrsiz örinbosar - böş. load - rasm mazmuni
// (fayl yöli yoki yuklangan rasm id'si böyiça; nil - rasm yöq, katak böş qoladi).
func Build(l *metadata.LayoutDef, puts []Put, load func(ref string) []byte) (*Sheet, error) {
	s := &Sheet{Page: l.Page, Columns: l.Columns, FontSize: l.FontSize}
	usable := usableHeight(l.Page)
	b := &builder{l: l, imgs: images{load: load, sheet: s}}
	count := map[string]int{}
	for _, p := range puts {
		count[strings.ToLower(p.Area)]++
	}
	places := map[string][][]int{}
	var items []item
	pending := false
	var from, til int // joriy şapka
	used := false     // şapkadan keyin jadval qatori çiqqanmi
	head := ""        // şapka sohasi
	for _, p := range puts {
		if p.NewPage {
			pending = len(items) > 0
			continue
		}
		a := l.Area(p.Area)
		if a == nil {
			return nil, fmt.Errorf("maketda %q sohasi yo'q", p.Area)
		}
		at := places[a.Name]
		if at == nil {
			at = metadata.PlaceCells(a.Rows, len(l.Columns))
			places[a.Name] = at
		}
		base := len(items)
		if l.Script == "" && !a.Repeat && tableBetween(l, head, a.Name) { // jadval böş bölsa ham tugagan: şapka keyingisiniki emas
			from, til = 0, 0
		}
		it := item{repeat: a.Repeat}
		switch body := a.Each != "" || count[strings.ToLower(p.Area)] > 1; {
		case a.Repeat:
			if til != base || til == from || pending { // yangi betdagi şapka oldingisiga qöşilmaydi
				from = base
			}
			used, head = false, a.Name
		case body:
			used = true
			it.from, it.til = from, til
			for _, h := range items[from:til] {
				it.headH += h.Height
			}
		case used && l.Script == "":
			from, til = 0, 0 // jadval tugadi
		}
		rows, err := b.area(a, at, p.Params)
		if err != nil {
			return nil, err
		}
		if it.headH > 0 {
			line, block := tallest(rows, l.FontSize)
			if it.headH+line > usable || it.headH > usable/2 && it.headH+block > usable { // şapka bilan qator birga siğmaydi
				it.from, it.til, it.headH = 0, 0, 0
			}
		}
		rows = splitTall(rows, usable-it.headH, l.FontSize)
		if base+len(rows) > maxRows {
			return nil, fmt.Errorf("varaq %d qatordan katta", maxRows)
		}
		reach, block := 0, 0
		for j, r := range rows {
			if j >= reach {
				block = j
			}
			for _, c := range r.Cells {
				reach = max(reach, j+max(c.RowSpan, 1))
			}
			x := it
			x.Row, x.block = r, base+block
			x.PageBreak, pending = pending, false
			items = append(items, x)
		}
		if a.Repeat {
			til = len(items)
		}
	}
	rows, err := paginate(items, usable, l.FontSize)
	s.Rows = rows
	return s, err
}

// tableBetween - eʼlon tartibida şapka va soha orasida `each` sohasi bormi.
func tableBetween(l *metadata.LayoutDef, head, name string) bool {
	in := false
	for _, a := range l.Areas {
		switch {
		case a.Name == name:
			return false
		case a.Name == head:
			in = true
		case in && a.Each != "":
			return true
		}
	}
	return false
}

// tallest - eng baland harf qatori va eng baland blok (rowspan bilan boğlangan qatorlar).
func tallest(rows []Row, base float64) (line, block float64) {
	reach, sum := 0, 0.0
	for j, r := range rows {
		if j >= reach {
			sum = 0
		}
		sum += r.Height
		block = math.Max(block, sum)
		for _, c := range r.Cells {
			reach = max(reach, j+max(c.RowSpan, 1))
			line = math.Max(line, lineHeight(c, base)+2*cellPad)
		}
	}
	return line, block
}

type builder struct {
	l    *metadata.LayoutDef
	imgs images
}

func fontSize(c Cell, base float64) float64 {
	if c.Size > 0 {
		return c.Size
	}
	return base
}

func lineHeight(c Cell, base float64) float64 { return fontSize(c, base) * ptToMM * lineRatio }

func (c Cell) textHeight(base float64) float64 {
	return float64(max(len(c.Lines), 1))*lineHeight(c, base) + 2*cellPad
}

// area - sohaning tayyor qatorlari: matn qatorlarga bölingan, balandliklar hisoblangan.
func (b *builder) area(a *metadata.LayoutArea, at [][]int, params map[string]string) ([]Row, error) {
	fill := func(text string) string {
		return placeholderRe.ReplaceAllStringFunc(text, func(m string) string { return params[m[1:len(m)-1]] })
	}
	rows := make([]Row, len(a.Rows))
	for j, r := range a.Rows {
		row := Row{Height: r.Height, Cells: make([]Cell, 0, len(r.Cells))}
		for k, lc := range r.Cells {
			if at[j][k] < 0 {
				continue
			}
			c := Cell{LayoutCell: lc, Col: at[j][k]}
			c.Span = max(c.Span, 1)
			width := b.width(c.Col, c.Span) - 2*cellPad
			c.Text = printable(fill(lc.Text))
			if c.Text != "" {
				c.Lines = splitText(c.Text, c.Bold, c.Italic, fontSize(c, b.l.FontSize), width)
			}
			need := c.textHeight(b.l.FontSize)
			if lc.Image != "" {
				img, err := b.imgs.get(fill(lc.Image), width)
				if err != nil {
					return nil, err
				}
				c.Image = ""
				if img != nil {
					c.ImageKey = img.key
					fixed := false
					for _, x := range a.Rows[j:min(j+max(c.RowSpan, 1), len(a.Rows))] {
						fixed = fixed || x.Height > 0
					}
					if !fixed {
						need = math.Min(width*float64(img.H)/float64(img.W), autoImageHeight) + 2*cellPad
					}
				}
			}
			if c.RowSpan > 1 {
				c.need = need
			} else if need > row.Height {
				row.Height = need
			}
			row.Cells = append(row.Cells, c)
		}
		if row.Height == 0 {
			row.Height = b.l.FontSize*ptToMM*lineRatio + 2*cellPad
		}
		rows[j] = row
	}
	// Böyi bir neçta qatorli katakka joy yetmasa - oxirgi qatori balandlaşadi.
	for j := range rows {
		for _, c := range rows[j].Cells {
			if c.RowSpan > 1 {
				if d := c.need - heights(rows[j:j+c.RowSpan]); d > 0 {
					rows[j+c.RowSpan-1].Height += d
				}
			}
		}
	}
	return rows, nil
}

func (b *builder) width(col, span int) float64 {
	w := 0.0
	for i := col; i < col+span && i < len(b.l.Columns); i++ {
		w += b.l.Columns[i]
	}
	return w
}

func heights(rows []Row) float64 {
	h := 0.0
	for _, r := range rows {
		h += r.Height
	}
	return h
}

// splitTall - sahifaga siğmaydigan qatorni sahifa balandligidagi bölaklarga ajratadi: matn qatorlar orasidan bölinadi,
// uni kesib ötgan rowspan kataklar şunça qatorga uzayadi.
func splitTall(rows []Row, page, base float64) []Row {
	for j := 0; j < len(rows); j++ {
		r := rows[j]
		if r.Height <= page+eps {
			continue
		}
		parts := int(math.Ceil((r.Height - eps) / page))
		perPage := func(c Cell) int { return max(int((page-2*cellPad+eps)/lineHeight(c, base)), 1) }
		for _, c := range r.Cells {
			if c.RowSpan <= 1 && len(c.Lines) > 0 {
				parts = max(parts, (len(c.Lines)+perPage(c)-1)/perPage(c))
			}
		}
		chunks := make([]Row, parts)
		for p := range chunks {
			chunks[p] = Row{Height: page}
		}
		last := &chunks[parts-1]
		last.Height = math.Max(r.Height-page*float64(parts-1), base*ptToMM*lineRatio+2*cellPad)
		for _, c := range r.Cells {
			if c.RowSpan > 1 {
				c.RowSpan += parts - 1
				chunks[0].Cells = append(chunks[0].Cells, c)
				continue
			}
			n, lines := perPage(c), c.Lines
			for p := range chunks {
				x := c
				x.setLines(lines[min(p*n, len(lines)):min((p+1)*n, len(lines))])
				if p > 0 {
					x.ImageKey = ""
				}
				chunks[p].Cells = append(chunks[p].Cells, x)
				if p == parts-1 {
					last.Height = math.Min(math.Max(last.Height, x.textHeight(base)), page)
				}
			}
		}
		for q := 0; q < j; q++ {
			for k := range rows[q].Cells {
				if c := &rows[q].Cells[k]; q+c.RowSpan > j {
					c.RowSpan += parts - 1
				}
			}
		}
		rows = append(rows[:j:j], append(chunks, rows[j+1:]...)...)
		j += parts - 1
	}
	return rows
}

func (c *Cell) setLines(lines []string) {
	c.Lines, c.Text = lines, strings.Join(lines, "\n")
}

// paginate - qatorlarni sahifalarga böladi va takrorlanadigan şapkalarni qöyadi.
func paginate(items []item, usable, base float64) ([]Row, error) {
	out := make([]Row, 0, len(items))
	y := 0.0
	newPage := func(i int) {
		first := len(out)
		y = 0
		for _, h := range items[items[i].from:items[i].til] {
			h.PageBreak, h.Repeated = false, true
			out = append(out, h.Row)
			y += h.Height
		}
		if len(out) > first {
			out[first].PageBreak = first > 0
			items[i].PageBreak = false
		} else {
			items[i].PageBreak = first > 0
		}
	}
	for i := 0; i < len(items); {
		end, block := i, 0.0
		for ; end < len(items) && items[end].block == items[i].block; end++ {
			block += items[end].Height
		}
		need := block
		if items[i].repeat && (i == 0 || !items[i-1].repeat) { // şapka keyingi blok bilan birga
			k := end
			for ; k < len(items) && items[k].repeat; k++ {
				need += items[k].Height
			}
			for n := k; n < len(items) && items[n].block == items[k].block; n++ {
				need += items[n].Height
			}
		}
		fresh := usable - items[i].headH
		if need > fresh+eps {
			need = block
		}
		if need > fresh+eps {
			need = items[i].Height
		}
		if y > 0 && (items[i].PageBreak || y+need > usable+eps) {
			newPage(i)
		} else {
			items[i].PageBreak = false
		}
		for r := i; r < end; r++ {
			if r > i && y+items[r].Height > usable+eps {
				items = cutSpans(items, i, r, fresh, base)
				for end < len(items) && items[end].block == items[i].block {
					end++
				}
				newPage(r)
			}
			out = append(out, items[r].Row)
			y += items[r].Height
		}
		if len(out) > maxRows {
			return nil, fmt.Errorf("varaq %d qatordan katta", maxRows)
		}
		i = end
	}
	for i := range out {
		out[i].Height = math.Round(out[i].Height*1000) / 1000
	}
	return out, nil
}

// cutSpans - blok r-qatordan oldin bölinadi: r'ni kesib ötgan kataklar ikkiga ajraladi, siğmagan matni davomida. Davomiga blokning
// qolgan qatorlari yetmasa, yangi qatorlar qöşiladi.
func cutSpans(items []item, from, r int, page, base float64) []item {
	added := len(items[r].Cells)
	for q := from; q < r; q++ {
		for k := range items[q].Cells {
			c := &items[q].Cells[k]
			if q+c.RowSpan <= r {
				continue
			}
			rest := *c
			rest.RowSpan, c.RowSpan = q+c.RowSpan-r, r-q
			rest.ImageKey = ""
			top := 0.0
			for _, x := range items[q:r] {
				top += x.Height
			}
			n := min(max(int((top-2*cellPad+eps)/lineHeight(*c, base)), 0), len(c.Lines))
			rest.setLines(c.Lines[n:])
			c.setLines(c.Lines[:n])
			items[r].Cells = append(items[r].Cells, rest)
		}
	}
	// Qator hamma davom köçgandan keyin qöşiladi: growBlock ularning hammasini uzaytiradi.
	for k := added; k < len(items[r].Cells); k++ {
		rest := items[r].Cells[k]
		end, have := r+rest.RowSpan, 0.0
		for _, x := range items[r:end] {
			have += x.Height
		}
		if d := rest.textHeight(base) - have; d > 0 {
			more := math.Min(d, math.Max(page-items[end-1].Height, 0))
			items[end-1].Height += more
			if d -= more; d > eps {
				items = growBlock(items, r, end, d, page)
			}
		}
	}
	sort.SliceStable(items[r].Cells, func(a, b int) bool { return items[r].Cells[a].Col < items[r].Cells[b].Col })
	return items
}

// growBlock - end-qatordan oldin jami d mm böş qator qöşadi; şu joyda tugaydigan yoki uni kesib ötadigan kataklar pastga uzayadi.
func growBlock(items []item, r, end int, d, page float64) []item {
	var more []item
	for ; d > eps; d -= page {
		x := items[end-1]
		x.Cells, x.PageBreak = []Cell{}, false
		x.Height = math.Min(d, page)
		more = append(more, x)
	}
	for q := r; q < end; q++ {
		for k := range items[q].Cells {
			if c := &items[q].Cells[k]; q+max(c.RowSpan, 1) >= end {
				c.RowSpan = max(c.RowSpan, 1) + len(more)
			}
		}
	}
	for i := end; i < len(items); i++ { // blok va şapka raqamlari - items indekslari
		if items[i].block >= end {
			items[i].block += len(more)
		}
		if items[i].from >= end {
			items[i].from, items[i].til = items[i].from+len(more), items[i].til+len(more)
		}
	}
	return slices.Insert(items, end, more...)
}
