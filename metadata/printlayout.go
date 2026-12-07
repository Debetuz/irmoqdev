package metadata

import (
	"fmt"
	"regexp"
	"strings"
)

// Bosma shakl maketi (2026-12-07; 1C табличный документ / макет, B76). Hujjat `print_forms[].layout:` da:
//
//	layout:
//	  page: {size: A4, landscape: false, margins: [10, 10, 10, 10]}   # yoki {width: 80, height: 200} - chek (mm)
//	  columns: [10, 95, 25, 25, 35]                                     # ustunlar kengligi, mm
//	  font_size: 9
//	  areas:
//	    - name: header
//	      rows:
//	        - cells: [{text: "Nakladnoy № {number}", span: 5, bold: true, size: 14, align: center}]
//	    - name: row
//	      each: rows                                                    # skriptsiz: tabel qismining har qatori
//	      rows:
//	        - cells: [{text: "{n}", border: all}, {text: "{item}", border: all}, {text: "{quantity}", border: all, align: right}]
//	  script: |                                                         # ixtiyoriy - 1C kabi imperativ chiqarish
//	    sheet.put(layout.area("header", {number: header.number}))
//	    for r in rows { sheet.put(layout.area("row", {item: query.title("Catalog.Items", r.item)})) }
//
// Maket TUZILMALI: undan brauzerda HTML jadval va serverda PDF (o'rnatilgan shrift) chiqadi - bir xil natija.
// Skriptsiz maket sohalarni e'lon qilingan tartibda chiqaradi: `each` sohasi tabel qismining har qatori uchun
// (qator ustunlari + `{n}`), boshqalari bir marta (sarlavha maydonlari, `{number}`, `{date}`, `{const.x}`,
// `{words:x}`, `{a.b}` havola yo'li). Skript bo'lsa - chiqarishni skript boshqaradi (`sheet.put`, `sheet.new_page`).

// LayoutDef — maket.
type LayoutDef struct {
	Page     LayoutPage   `json:"page"`
	Columns  []float64    `json:"columns"`
	FontSize float64      `json:"font_size"`
	Areas    []LayoutArea `json:"areas"`
	Script   string       `json:"-"`
}

// LayoutPage — sahifa (mm). Width/Height - aniqlangan o'lcham (Size va Landscape hisobga olingan).
type LayoutPage struct {
	Size      string     `json:"size,omitempty"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Landscape bool       `json:"landscape,omitempty"`
	Margins   [4]float64 `json:"margins"` // yuqori, o'ng, past, chap
}

// LayoutArea — nomli soha (qatorlar).
type LayoutArea struct {
	Name string      `json:"name"`
	Each string      `json:"each,omitempty"`
	Rows []LayoutRow `json:"rows"`
}

// LayoutRow — maket qatori.
type LayoutRow struct {
	Height float64      `json:"height,omitempty"` // eng kichik balandlik, mm (0 - matnga qarab)
	Cells  []LayoutCell `json:"cells"`
}

// LayoutCell — katak.
type LayoutCell struct {
	Text   string  `json:"text,omitempty"`
	Span   int     `json:"span,omitempty"`
	Bold   bool    `json:"bold,omitempty"`
	Italic bool    `json:"italic,omitempty"`
	Size   float64 `json:"size,omitempty"`
	Align  string  `json:"align,omitempty"`  // left | center | right
	Border string  `json:"border,omitempty"` // "" | all | chiziqlar: T, R, B, L birikmasi ("TB", "LR")
	Fill   string  `json:"fill,omitempty"`   // fon rangi #rrggbb
}

type rawLayout struct {
	Page     rawLayoutPage   `yaml:"page"`
	Columns  []float64       `yaml:"columns"`
	FontSize float64         `yaml:"font_size"`
	Areas    []rawLayoutArea `yaml:"areas"`
	Script   string          `yaml:"script"`
}

type rawLayoutPage struct {
	Size      string    `yaml:"size"`
	Width     float64   `yaml:"width"`
	Height    float64   `yaml:"height"`
	Landscape bool      `yaml:"landscape"`
	Margins   []float64 `yaml:"margins"`
}

type rawLayoutArea struct {
	Name string         `yaml:"name"`
	Each string         `yaml:"each"`
	Rows []rawLayoutRow `yaml:"rows"`
}

type rawLayoutRow struct {
	Height float64         `yaml:"height"`
	Cells  []rawLayoutCell `yaml:"cells"`
}

type rawLayoutCell struct {
	Text   string  `yaml:"text"`
	Span   int     `yaml:"span"`
	Bold   bool    `yaml:"bold"`
	Italic bool    `yaml:"italic"`
	Size   float64 `yaml:"size"`
	Align  string  `yaml:"align"`
	Border string  `yaml:"border"`
	Fill   string  `yaml:"fill"`
}

// PageSizes — nomli sahifa o'lchamlari (mm, kitob holatida).
var PageSizes = map[string][2]float64{"A3": {297, 420}, "A4": {210, 297}, "A5": {148, 210}, "A6": {105, 148}, "LETTER": {216, 279}}

var (
	layoutAreaRe  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,39}$`)
	layoutParamRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	layoutBorder  = regexp.MustCompile(`^(all|[TRBL]{1,4})$`)
	layoutFill    = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

const (
	layoutMaxColumns = 40
	layoutMaxCells   = 2000
)

// parseLayout — `print_forms[i].layout` (nil - maket yo'q).
func parseLayout(el errorList, path, owner string, raw *rawLayout) *LayoutDef {
	if raw == nil {
		return nil
	}
	ld := &LayoutDef{FontSize: raw.FontSize, Script: raw.Script}
	if ld.FontSize == 0 {
		ld.FontSize = 9
	}
	if ld.FontSize < 5 || ld.FontSize > 36 {
		el.addf(path+".font_size", "%s: font_size 5..36 oralig'ida bo'lishi kerak", owner)
	}
	// Sahifa.
	pg := raw.Page
	ld.Page.Size, ld.Page.Landscape = strings.ToUpper(strings.TrimSpace(pg.Size)), pg.Landscape
	switch {
	case pg.Width > 0 || pg.Height > 0:
		if pg.Width < 30 || pg.Width > 1000 || pg.Height < 30 || pg.Height > 3000 || ld.Page.Size != "" {
			el.addf(path+".page", "%s: page - yoki size (A4, A5 ...), yoki width/height mm (30..1000 x 30..3000)", owner)
		}
		ld.Page.Size = ""
		ld.Page.Width, ld.Page.Height = pg.Width, pg.Height
	default:
		if ld.Page.Size == "" {
			ld.Page.Size = "A4"
		}
		wh, ok := PageSizes[ld.Page.Size]
		if !ok {
			el.addf(path+".page.size", "%s: noma'lum sahifa o'lchami %q (A3, A4, A5, A6, LETTER yoki width/height)", owner, pg.Size)
			wh = PageSizes["A4"]
		}
		ld.Page.Width, ld.Page.Height = wh[0], wh[1]
	}
	if ld.Page.Landscape {
		ld.Page.Width, ld.Page.Height = ld.Page.Height, ld.Page.Width
	}
	switch len(pg.Margins) {
	case 0:
		ld.Page.Margins = [4]float64{10, 10, 10, 10}
	case 1:
		ld.Page.Margins = [4]float64{pg.Margins[0], pg.Margins[0], pg.Margins[0], pg.Margins[0]}
	case 4:
		copy(ld.Page.Margins[:], pg.Margins)
	default:
		el.addf(path+".page.margins", "%s: margins - 1 yoki 4 ta son (yuqori, o'ng, past, chap), mm", owner)
	}
	for _, m := range ld.Page.Margins {
		if m < 0 || m > 50 {
			el.addf(path+".page.margins", "%s: margins 0..50 mm", owner)
			break
		}
	}
	// Ustunlar.
	if len(raw.Columns) == 0 || len(raw.Columns) > layoutMaxColumns {
		el.addf(path+".columns", "%s: columns - 1..%d ta ustun kengligi (mm)", owner, layoutMaxColumns)
	}
	total := 0.0
	for i, w := range raw.Columns {
		if w <= 0 {
			el.addf(fmt.Sprintf("%s.columns[%d]", path, i), "%s: ustun kengligi musbat bo'lishi kerak", owner)
		}
		total += w
	}
	ld.Columns = raw.Columns
	if avail := ld.Page.Width - ld.Page.Margins[1] - ld.Page.Margins[3]; total > avail+0.01 {
		el.addf(path+".columns", "%s: ustunlar jami %.1f mm - sahifaga sig'maydi (chekkalardan keyin %.1f mm)", owner, total, avail)
	}
	// Sohalar.
	if len(raw.Areas) == 0 {
		el.addf(path+".areas", "%s: kamida bitta soha (areas) kerak", owner)
	}
	seen := map[string]bool{}
	cells := 0
	for i, ra := range raw.Areas {
		ap := fmt.Sprintf("%s.areas[%d]", path, i)
		if !layoutAreaRe.MatchString(ra.Name) {
			el.addf(ap+".name", "%s: soha nomi %q - lotin harf bilan boshlanadigan identifikator", owner, ra.Name)
			continue
		}
		if seen[strings.ToLower(ra.Name)] {
			el.addf(ap+".name", "%s: soha %q takrorlangan", owner, ra.Name)
			continue
		}
		seen[strings.ToLower(ra.Name)] = true
		area := LayoutArea{Name: ra.Name, Each: ra.Each}
		if len(ra.Rows) == 0 {
			el.addf(ap+".rows", "%s: soha %s - kamida bitta qator", owner, ra.Name)
		}
		for j, rr := range ra.Rows {
			rp := fmt.Sprintf("%s.rows[%d]", ap, j)
			if rr.Height < 0 || rr.Height > 300 {
				el.addf(rp+".height", "%s: qator balandligi 0..300 mm", owner)
			}
			row := LayoutRow{Height: rr.Height}
			span := 0
			for k, rc := range rr.Cells {
				cp := fmt.Sprintf("%s.cells[%d]", rp, k)
				c := LayoutCell{Text: rc.Text, Span: rc.Span, Bold: rc.Bold, Italic: rc.Italic, Size: rc.Size, Align: strings.ToLower(rc.Align), Border: rc.Border, Fill: rc.Fill}
				if c.Span == 0 {
					c.Span = 1
				}
				if c.Span < 0 {
					el.addf(cp+".span", "%s: span musbat bo'lishi kerak", owner)
					c.Span = 1
				}
				span += c.Span
				switch c.Align {
				case "", "left", "center", "right":
				default:
					el.addf(cp+".align", "%s: align - left, center yoki right", owner)
				}
				if c.Border != "" && !layoutBorder.MatchString(c.Border) {
					el.addf(cp+".border", "%s: border - all yoki T, R, B, L harflari (masalan TB)", owner)
				}
				if c.Fill != "" && !layoutFill.MatchString(c.Fill) {
					el.addf(cp+".fill", "%s: fill - #rrggbb rang", owner)
				}
				if c.Size != 0 && (c.Size < 5 || c.Size > 72) {
					el.addf(cp+".size", "%s: size 5..72", owner)
				}
				for _, ph := range printPlaceholderRe.FindAllStringSubmatch(c.Text, -1) {
					if !layoutParamRe.MatchString(ph[1]) && !strings.HasPrefix(ph[1], "const.") && !strings.HasPrefix(ph[1], "words:") && !strings.Contains(ph[1], ".") {
						el.addf(cp+".text", "%s: {%s} - noto'g'ri o'rinbosar", owner, ph[1])
					}
				}
				row.Cells = append(row.Cells, c)
				cells++
			}
			if span > len(raw.Columns) {
				el.addf(rp, "%s: soha %s: qatordagi kataklar (span bilan) %d ta - ustunlar %d ta", owner, ra.Name, span, len(raw.Columns))
			}
			area.Rows = append(area.Rows, row)
		}
		ld.Areas = append(ld.Areas, area)
	}
	if cells > layoutMaxCells {
		el.addf(path, "%s: kataklar %d tadan ko'p", owner, layoutMaxCells)
	}
	return ld
}

// Area — nom bo'yicha soha (katta-kichik harfga sezgir emas); yo'q bo'lsa nil.
func (l *LayoutDef) Area(name string) *LayoutArea {
	if l == nil {
		return nil
	}
	for i := range l.Areas {
		if strings.EqualFold(l.Areas[i].Name, name) {
			return &l.Areas[i]
		}
	}
	return nil
}

// checkLayoutDoc — skriptsiz maketda `each` va o'rinbosarlar hujjat maydonlariga tekshiriladi (Link'dan keyin).
func checkLayoutDoc(reg *SchemaRegistry, d *DocumentDef, pf *PrintFormDef) []string {
	l := pf.Layout
	if l == nil {
		return nil
	}
	var msgs []string
	headerSet := map[string]bool{"number": d.Numbering != nil, "date": true}
	for _, f := range d.HeaderFields {
		headerSet[f.Name] = true
	}
	for _, a := range l.Areas {
		var cols map[string]bool
		if a.Each != "" {
			fs, ok := d.TabularSections[a.Each]
			if !ok {
				msgs = append(msgs, fmt.Sprintf("soha %s: each %q - hujjatda bunday tabel qismi yo'q", a.Name, a.Each))
				continue
			}
			cols = map[string]bool{"n": true}
			for _, f := range fs {
				cols[f.Name] = true
			}
		}
		if l.Script != "" {
			continue // parametrlarni skript beradi
		}
		for _, r := range a.Rows {
			for _, c := range r.Cells {
				for _, m := range printPlaceholderRe.FindAllStringSubmatch(c.Text, -1) {
					ph := m[1]
					if cols[ph] || headerSet[ph] {
						continue
					}
					if handled, msg := checkPrintExtra(reg, d, ph); handled {
						if msg != "" {
							msgs = append(msgs, fmt.Sprintf("soha %s: {%s} - %s", a.Name, ph, msg))
						}
						continue
					}
					msgs = append(msgs, fmt.Sprintf("soha %s: {%s} - sarlavha maydoni ham, qator ustuni ham emas", a.Name, ph))
				}
			}
		}
	}
	return msgs
}
