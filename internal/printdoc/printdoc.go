// Package printdoc — bosma shakl maketidan (metadata.LayoutDef) chop etish varag'i (Sheet) va PDF (2026-12-07, B76).
//
// Varaq neytral: qatorlar, kataklar, uslub, sahifa o'lchami. Brauzer uni HTML jadval qilib chizadi (api/ui/app.js),
// server - PDF (go-pdf/fpdf, o'rnatilgan DejaVu shrifti: lotin, kirill, o'zbek ş ç ö ğ ʼ ў қ ғ ҳ). Ikkalasi bir xil
// varaqdan - ko'rinish bir xil.
package printdoc

import (
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-pdf/fpdf"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Put — bitta chiqarish: soha va parametrlar (skriptdagi `doc.put`), yoki yangi sahifa.
type Put struct {
	Area    string            `json:"area,omitempty"`
	Params  map[string]string `json:"params,omitempty"`
	NewPage bool              `json:"new_page,omitempty"`
}

// Sheet — tayyor varaq.
type Sheet struct {
	Page     metadata.LayoutPage `json:"page"`
	Columns  []float64           `json:"columns"`
	FontSize float64             `json:"font_size"`
	Rows     []Row               `json:"rows"`
}

// Row — varaq qatori. PageBreak - shu qatordan oldin yangi sahifa.
type Row struct {
	Height    float64               `json:"height,omitempty"`
	PageBreak bool                  `json:"page_break,omitempty"`
	Cells     []metadata.LayoutCell `json:"cells"`
}

const maxRows = 100000

var placeholderRe = regexp.MustCompile(`\{([^{}]*)\}`)

// Build — chiqarishlar ro'yxatidan varaq. Noma'lum soha - xato; parametrsiz o'rinbosar - bo'sh.
func Build(l *metadata.LayoutDef, puts []Put) (*Sheet, error) {
	s := &Sheet{Page: l.Page, Columns: l.Columns, FontSize: l.FontSize}
	pending := false
	for _, p := range puts {
		if p.NewPage {
			pending = len(s.Rows) > 0
			continue
		}
		a := l.Area(p.Area)
		if a == nil {
			return nil, fmt.Errorf("maketda %q sohasi yo'q", p.Area)
		}
		for _, r := range a.Rows {
			if len(s.Rows) >= maxRows {
				return nil, fmt.Errorf("varaq %d qatordan katta", maxRows)
			}
			row := Row{Height: r.Height, PageBreak: pending, Cells: make([]metadata.LayoutCell, len(r.Cells))}
			pending = false
			for i, c := range r.Cells {
				c.Text = placeholderRe.ReplaceAllStringFunc(c.Text, func(m string) string { return p.Params[m[1:len(m)-1]] })
				row.Cells[i] = c
			}
			s.Rows = append(s.Rows, row)
		}
	}
	return s, nil
}

// Declarative — skriptsiz maket: sohalar e'lon tartibida; `each` sohasi tabel qismining har qatori uchun
// (qator parametrlari + n + sarlavha parametrlari), qolganlari bir marta (sarlavha parametrlari).
func Declarative(l *metadata.LayoutDef, header map[string]string, sections map[string][]map[string]string) []Put {
	var out []Put
	for _, a := range l.Areas {
		if a.Each == "" {
			out = append(out, Put{Area: a.Name, Params: header})
			continue
		}
		for i, row := range sections[a.Each] {
			p := make(map[string]string, len(header)+len(row)+1)
			for k, v := range header {
				p[k] = v
			}
			for k, v := range row {
				p[k] = v
			}
			p["n"] = strconv.Itoa(i + 1)
			out = append(out, Put{Area: a.Name, Params: p})
		}
	}
	return out
}

//go:embed fonts/DejaVuSans.ttf
var fontRegular []byte

//go:embed fonts/DejaVuSans-Bold.ttf
var fontBold []byte

//go:embed fonts/DejaVuSans-Oblique.ttf
var fontItalic []byte

const (
	cellPad   = 1.0 // mm
	ptToMM    = 0.3528
	lineRatio = 1.25 // qator balandligi / shrift o'lchami
)

// PDF — varaqni PDF qilib yozadi.
func PDF(s *Sheet, w io.Writer) error {
	orient := "P"
	if s.Page.Width > s.Page.Height {
		orient = "L"
	}
	pdf := fpdf.NewCustom(&fpdf.InitType{UnitStr: "mm", OrientationStr: orient, Size: fpdf.SizeType{Wd: s.Page.Width, Ht: s.Page.Height}})
	pdf.SetCompression(true)
	pdf.AddUTF8FontFromBytes("dv", "", fontRegular)
	pdf.AddUTF8FontFromBytes("dv", "B", fontBold)
	pdf.AddUTF8FontFromBytes("dv", "I", fontItalic)
	pdf.AddUTF8FontFromBytes("dv", "BI", fontBold) // qalin kursiv - qalin (alohida shrift ataylab o'rnatilmagan)
	top, right, bottom, left := s.Page.Margins[0], s.Page.Margins[1], s.Page.Margins[2], s.Page.Margins[3]
	pdf.SetMargins(left, top, right)
	pdf.SetAutoPageBreak(false, bottom)
	pdf.AddPage()
	y := top
	style := func(c metadata.LayoutCell) (string, float64) {
		st := ""
		if c.Bold {
			st += "B"
		}
		if c.Italic {
			st += "I"
		}
		size := c.Size
		if size == 0 {
			size = s.FontSize
		}
		return st, size
	}
	for _, r := range s.Rows {
		// Kataklar joylashuvi va balandlik.
		type placed struct {
			x, w  float64
			lines []string
			lh    float64
			c     metadata.LayoutCell
		}
		var cells []placed
		col, x := 0, left
		rowH := r.Height
		for _, c := range r.Cells {
			if col >= len(s.Columns) {
				break
			}
			wd := 0.0
			for k := 0; k < c.Span && col < len(s.Columns); k++ {
				wd += s.Columns[col]
				col++
			}
			st, size := style(c)
			pdf.SetFont("dv", st, size)
			lh := size * ptToMM * lineRatio
			var lines []string
			for _, part := range strings.Split(c.Text, "\n") {
				if part == "" {
					lines = append(lines, "")
					continue
				}
				lines = append(lines, pdf.SplitText(part, math.Max(wd-2*cellPad, 1))...)
			}
			if h := float64(len(lines))*lh + 2*cellPad; h > rowH {
				rowH = h
			}
			cells = append(cells, placed{x: x, w: wd, lines: lines, lh: lh, c: c})
			x += wd
		}
		if rowH == 0 {
			rowH = s.FontSize*ptToMM*lineRatio + 2*cellPad
		}
		if (r.PageBreak || y+rowH > s.Page.Height-bottom) && y > top+0.01 {
			pdf.AddPage()
			y = top
		}
		for _, p := range cells {
			if p.c.Fill != "" {
				var rr, gg, bb int
				_, _ = fmt.Sscanf(p.c.Fill, "#%02x%02x%02x", &rr, &gg, &bb)
				pdf.SetFillColor(rr, gg, bb)
				pdf.Rect(p.x, y, p.w, rowH, "F")
			}
			if b := p.c.Border; b != "" {
				if b == "all" {
					b = "TRBL"
				}
				pdf.SetLineWidth(0.2)
				if strings.Contains(b, "T") {
					pdf.Line(p.x, y, p.x+p.w, y)
				}
				if strings.Contains(b, "B") {
					pdf.Line(p.x, y+rowH, p.x+p.w, y+rowH)
				}
				if strings.Contains(b, "L") {
					pdf.Line(p.x, y, p.x, y+rowH)
				}
				if strings.Contains(b, "R") {
					pdf.Line(p.x+p.w, y, p.x+p.w, y+rowH)
				}
			}
			st, size := style(p.c)
			pdf.SetFont("dv", st, size)
			align := "L"
			switch p.c.Align {
			case "center":
				align = "C"
			case "right":
				align = "R"
			}
			for i, line := range p.lines {
				pdf.SetXY(p.x+cellPad, y+cellPad+float64(i)*p.lh)
				pdf.CellFormat(p.w-2*cellPad, p.lh, line, "", 0, align, false, 0, "")
			}
		}
		y += rowH
	}
	if err := pdf.Error(); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return err
	}
	_, err := w.Write(buf.Bytes())
	return err
}
