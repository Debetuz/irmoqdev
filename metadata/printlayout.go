package metadata

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg" // maket rasmi: JPEG
	_ "image/png"  // maket rasmi: PNG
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
//
// 2027-01-01 (O108):
//
//	- name: caption
//	  repeat: true                                                    # jadval şapkasi har yangi sahifada takrorlanadi
//	  rows:
//	    - cells: [{image: "{const.logo}", rowspan: 2}, {text: "Miqdor", span: 2}]   # rowspan - pastga birlaştiriş
//	    - cells: [{text: "dona"}, {text: "kg"}]                       # rowspan band qilgan ustun taşlab ketiladi (HTML kabi)
//
// `image` - sxema papkasidagi .png/.jpg fayl yoki `format: image` maydoni/konstantasining örinbosari. `{sum:rows.amount}` -
// jadval qismi ustunining yig'indisi. `{today}` - çop etilgan kun.

// LayoutDef — maket.
type LayoutDef struct {
	Page     LayoutPage   `json:"page"`
	Columns  []float64    `json:"columns"`
	FontSize float64      `json:"font_size"`
	Areas    []LayoutArea `json:"areas"`
	Script   string       `json:"-"`
	// Images - katak rasmlarining fayllari (yöl -> mazmun), sxema yuklanganda öqiladi.
	Images map[string][]byte `json:"-"`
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
	Name string `json:"name"`
	Each string `json:"each,omitempty"`
	// Repeat - jadval şapkasi: jadval keyingi sahifaga ötganda uning boşida takrorlanadi.
	Repeat bool        `json:"repeat,omitempty"`
	Rows   []LayoutRow `json:"rows"`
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
	// RowSpan - katak neçta qatorni egallaydi (0, 1 - bitta); keyingi qatorlarda uning ustunlari taşlab ketiladi.
	RowSpan int `json:"rowspan,omitempty"`
	// Image - rasm: sxema papkasidagi fayl yoki bitta örinbosar; matn bilan birga bölmaydi.
	Image string `json:"image,omitempty"`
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
	Name   string         `yaml:"name"`
	Each   string         `yaml:"each"`
	Repeat bool           `yaml:"repeat"`
	Rows   []rawLayoutRow `yaml:"rows"`
}

type rawLayoutRow struct {
	Height float64         `yaml:"height"`
	Cells  []rawLayoutCell `yaml:"cells"`
}

type rawLayoutCell struct {
	Text    string  `yaml:"text"`
	Span    int     `yaml:"span"`
	Bold    bool    `yaml:"bold"`
	Italic  bool    `yaml:"italic"`
	Size    float64 `yaml:"size"`
	Align   string  `yaml:"align"`
	Border  string  `yaml:"border"`
	Fill    string  `yaml:"fill"`
	RowSpan int     `yaml:"rowspan"`
	Image   string  `yaml:"image"`
}

// PageSizes — nomli sahifa o'lchamlari (mm, kitob holatida).
var PageSizes = map[string][2]float64{"A3": {297, 420}, "A4": {210, 297}, "A5": {148, 210}, "A6": {105, 148}, "LETTER": {216, 279}}

var (
	layoutAreaRe  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,39}$`)
	layoutParamRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	layoutBorder  = regexp.MustCompile(`^(all|[TRBL]{1,4})$`)
	layoutFill    = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	layoutImageRe = regexp.MustCompile(`^\{[^{}]+\}$`)
)

const (
	layoutMaxColumns = 40
	layoutMinPage    = 10            // mm: hoşiyalardan keyingi balandlik
	layoutLineMM     = 0.3528 * 1.25 // bir punktli harf qatori, mm (internal/printdoc)
	layoutMaxCells   = 2000
	layoutMaxImage   = 5 << 20  // bayt
	layoutMaxPixels  = 40 << 20 // rasm nuqtalari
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
	if !(ld.FontSize >= 5 && ld.FontSize <= 36) { // NaN ham ötmasin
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
		if !(m >= 0 && m <= 50) {
			el.addf(path+".page.margins", "%s: margins 0..50 mm", owner)
			break
		}
	}
	usable := ld.Page.Height - ld.Page.Margins[0] - ld.Page.Margins[2]
	if usable < layoutMinPage {
		el.addf(path+".page.margins", "%s: yuqori va pastki hoşiyadan keyin %.0f mm qoladi (kamida %d mm kerak)", owner, usable, layoutMinPage)
	}
	// Ustunlar.
	if len(raw.Columns) == 0 || len(raw.Columns) > layoutMaxColumns {
		el.addf(path+".columns", "%s: columns - 1..%d ta ustun kengligi (mm)", owner, layoutMaxColumns)
	}
	total := 0.0
	for i, w := range raw.Columns {
		if !(w > 0) {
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
	overflow := false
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
		area := LayoutArea{Name: ra.Name, Each: ra.Each, Repeat: ra.Repeat}
		if ra.Repeat && ra.Each != "" {
			el.addf(ap+".repeat", "%s: soha %s: repeat va each birga bölmaydi - takrorlanadigan soha jadval şapkasi", owner, ra.Name)
		}
		if len(ra.Rows) == 0 {
			el.addf(ap+".rows", "%s: soha %s - kamida bitta qator", owner, ra.Name)
		}
		for j, rr := range ra.Rows {
			rp := fmt.Sprintf("%s.rows[%d]", ap, j)
			if !(rr.Height >= 0 && rr.Height <= 300) {
				el.addf(rp+".height", "%s: qator balandligi 0..300 mm", owner)
			}
			row := LayoutRow{Height: rr.Height}
			span := 0
			for k, rc := range rr.Cells {
				cp := fmt.Sprintf("%s.cells[%d]", rp, k)
				c := LayoutCell{Text: rc.Text, Span: rc.Span, Bold: rc.Bold, Italic: rc.Italic, Size: rc.Size, Align: strings.ToLower(rc.Align), Border: rc.Border, Fill: rc.Fill,
					RowSpan: rc.RowSpan, Image: strings.TrimSpace(rc.Image)}
				if c.Span == 0 {
					c.Span = 1
				}
				if c.Span < 0 {
					el.addf(cp+".span", "%s: span musbat bo'lishi kerak", owner)
					c.Span = 1
				}
				if c.RowSpan < 0 || c.RowSpan > len(ra.Rows)-j {
					el.addf(cp+".rowspan", "%s: soha %s: rowspan %d - şu qatordan soha oxirigaça %d ta qator bor", owner, ra.Name, rc.RowSpan, len(ra.Rows)-j)
					c.RowSpan = 0
				}
				if c.RowSpan == 1 {
					c.RowSpan = 0
				}
				if c.Image != "" {
					if c.Text != "" {
						el.addf(cp+".image", "%s: katakda text va image birga bölmaydi", owner)
					}
					if strings.Contains(c.Image, "{") {
						if !layoutImageRe.MatchString(c.Image) {
							el.addf(cp+".image", "%s: image %q - bitta örinbosar ({const.logo}) yoki sxema ichidagi .png/.jpg yöl", owner, c.Image)
						}
					} else if !layoutImagePath(c.Image) {
						el.addf(cp+".image", "%s: image %q - sxema ichidagi nisbiy .png yoki .jpg yöl bölişi kerak", owner, c.Image)
					}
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
				if c.Size != 0 && !(c.Size >= 5 && c.Size <= 72) {
					el.addf(cp+".size", "%s: size 5..72", owner)
				} else if need := max(c.Size, ld.FontSize)*layoutLineMM + 2; c.Text != "" && need > usable && usable >= layoutMinPage {
					el.addf(cp+".size", "%s: harf balandligi (%.0f mm) sahifaga siğmaydi (%.0f mm)", owner, need, usable)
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
				overflow = true
			}
			area.Rows = append(area.Rows, row)
		}
		if !overflow {
			for j, at := range PlaceCells(area.Rows, len(raw.Columns)) {
				for k, col := range at {
					if col < 0 {
						el.addf(fmt.Sprintf("%s.rows[%d].cells[%d]", ap, j, k), "%s: soha %s: katakka joy yöq (span %d) - ustunlarni yuqoridagi rowspan band qilgan", owner, ra.Name, area.Rows[j].Cells[k].Span)
					}
				}
			}
		}
		ld.Areas = append(ld.Areas, area)
	}
	if cells > layoutMaxCells {
		el.addf(path, "%s: kataklar %d tadan ko'p", owner, layoutMaxCells)
	}
	return ld
}

// freeColumn - navbatdagi katakning ustuni, HTML jadvaldagidek: oxirgi qöyilgan katakdan keyingi birinçi böş ustun;
// span undan boşlab böş ustunlarga sig'işi kerak. -1 - joy yöq. busy: 0 - böş, manfiy - şu qatorda qöyilgan, musbat -
// yuqoridagi rowspan.
func freeColumn(busy []int, span int) int {
	at := 0
	for i, n := range busy {
		if n < 0 {
			at = i + 1
		}
	}
	for at < len(busy) && busy[at] != 0 {
		at++
	}
	for k := at; k < at+span; k++ {
		if k >= len(busy) || busy[k] != 0 {
			return -1
		}
	}
	return at
}

// PlaceCells - soha qatorlaridagi har katakning birinçi ustuni (qator böyiça); joy topilmagan katak - -1.
func PlaceCells(rows []LayoutRow, columns int) [][]int {
	busy := make([]int, columns)
	out := make([][]int, len(rows))
	for j, r := range rows {
		out[j] = make([]int, len(r.Cells))
		for k, c := range r.Cells {
			out[j][k] = freeColumn(busy, max(c.Span, 1))
			for i := out[j][k]; i >= 0 && i < out[j][k]+max(c.Span, 1); i++ {
				busy[i] = -max(c.RowSpan, 1)
			}
		}
		for i, n := range busy {
			switch {
			case n > 0:
				busy[i]--
			case n < 0:
				busy[i] = -n - 1
			}
		}
	}
	return out
}

func layoutImagePath(p string) bool {
	low := strings.ToLower(p)
	return schemaAssetPath(p) && (strings.HasSuffix(low, ".png") || strings.HasSuffix(low, ".jpg") || strings.HasSuffix(low, ".jpeg"))
}

// schemaAssetPath - sxema papkasi içidagi nisbiy yöl (Excel blank, rasm).
func schemaAssetPath(p string) bool {
	return p != "" && !strings.HasPrefix(p, "/") && !strings.Contains(p, "\\") && !strings.Contains(p, "..") && !strings.Contains(p, ":")
}

// loadLayoutImages - maket kataklaridagi rasm fayllari.
func loadLayoutImages(el errorList, o *PrintOwner, pf *PrintFormDef, read func(string) ([]byte, error)) {
	if pf.Layout == nil {
		return
	}
	for _, a := range pf.Layout.Areas {
		for _, r := range a.Rows {
			for _, c := range r.Cells {
				if c.Image == "" || strings.Contains(c.Image, "{") || pf.Layout.Images[c.Image] != nil {
					continue
				}
				data, err := read(c.Image)
				if err != nil {
					el.addf("print_forms", "%s: bosma şakl %s: rasm fayli topilmadi: %s", o.Label, pf.Name, c.Image)
					continue
				}
				if err := CheckPrintImage(data); err != nil {
					el.addf("print_forms", "%s: bosma şakl %s: rasm %s: %v", o.Label, pf.Name, c.Image, err)
					continue
				}
				if pf.Layout.Images == nil {
					pf.Layout.Images = map[string][]byte{}
				}
				pf.Layout.Images[c.Image] = data
			}
		}
	}
}

// CheckPrintImage - maketga qöyiladigan rasm fayli: PNG yoki JPEG, ölçami çegarada.
func CheckPrintImage(data []byte) error {
	if len(data) > layoutMaxImage {
		return fmt.Errorf("fayl %d MB dan katta", layoutMaxImage>>20)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "png" && format != "jpeg" {
		return fmt.Errorf("PNG yoki JPEG emas")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > layoutMaxPixels/cfg.Height {
		return fmt.Errorf("ölçami %dx%d nuqta - juda katta", cfg.Width, cfg.Height)
	}
	return nil
}

// layoutImageField - örinbosar rasm maydonimi (format: image); "" - töğri.
func layoutImageField(reg *SchemaRegistry, o *PrintOwner, section []FieldDef, ph string) string {
	f, found := findField(section, ph)
	if !found {
		f, found = findField(o.Fields, ph)
	}
	if !found {
		px, ok := ParsePrintExtra(o, ph)
		switch {
		case ok && px.Kind == "const":
			var c ConstantDef
			if c, found = reg.Constant(px.Path[0]); found {
				f = c.Field
			}
		case ok && px.Kind == "ref":
			fields, _, msg := RefPathFields(o, px.Path)
			if msg != "" {
				return msg
			}
			f, found = fields[len(fields)-1], true
		}
	}
	if !found {
		return "bunday maydon yöq"
	}
	if f.Format != FormatImage {
		return "rasm maydoni emas (type: string, format: image)"
	}
	return ""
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
func checkLayoutDoc(reg *SchemaRegistry, o *PrintOwner, pf *PrintFormDef) []string {
	l := pf.Layout
	if l == nil {
		return nil
	}
	var msgs []string
	headerSet := map[string]bool{"number": o.Numbered, "date": o.Dated, "today": true}
	for _, f := range o.Fields {
		headerSet[f.Name] = true
	}
	for _, a := range l.Areas {
		var cols map[string]bool
		var section []FieldDef
		if a.Each != "" {
			fs, ok := o.Sections[a.Each]
			if !ok {
				msgs = append(msgs, fmt.Sprintf("soha %s: each %q - bunday tabel qismi yo'q", a.Name, a.Each))
				continue
			}
			section = fs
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
				if strings.Contains(c.Image, "{") {
					if msg := layoutImageField(reg, o, section, strings.Trim(c.Image, "{}")); msg != "" {
						msgs = append(msgs, fmt.Sprintf("soha %s: image %s - %s", a.Name, c.Image, msg))
					}
				}
				for _, m := range printPlaceholderRe.FindAllStringSubmatch(c.Text, -1) {
					ph := m[1]
					if cols[ph] || headerSet[ph] {
						continue
					}
					if handled, msg := checkPrintExtra(reg, o, ph); handled {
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
