// Package printdoc — bosma shakl maketidan (metadata.LayoutDef) chop etish varag'i (Sheet) va PDF (2026-12-07, B76).
//
// Varaq neytral: qatorlar, kataklar, uslub, sahifa o'lchami. Brauzer uni HTML jadval qilib chizadi (api/ui/app.js),
// server - PDF (go-pdf/fpdf, o'rnatilgan DejaVu shrifti: lotin, kirill, o'zbek ş ç ö ğ ʼ ў қ ғ ҳ). Qatorlar, balandlik va
// sahifalar shu paketda hisoblanadi (paginate.go), ikkalasi tayyor varaqni chizadi - ko'rinish bir xil.
package printdoc

import (
	"bytes"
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
	Images   map[string]*Image   `json:"images,omitempty"`
}

// Row - varaq qatori. PageBreak - şu qatordan oldin yangi sahifa; Repeated - takrorlangan şapka.
type Row struct {
	Height    float64 `json:"height"` // tayyor balandlik, mm
	PageBreak bool    `json:"page_break,omitempty"`
	Repeated  bool    `json:"repeated,omitempty"`
	Cells     []Cell  `json:"cells"`
}

// Cell - joyiga qöyilgan katak: Col - birinçi ustuni, Lines - qatorlarga bölingan matn, ImageKey - Sheet.Images kaliti.
type Cell struct {
	metadata.LayoutCell
	Col      int      `json:"col"`
	Lines    []string `json:"lines,omitempty"`
	ImageKey string   `json:"image_key,omitempty"`
	need     float64  // rowspan katakka kerakli balandlik
}

const maxRows = 100000

var placeholderRe = regexp.MustCompile(`\{([^{}]*)\}`)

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

const (
	cellPad   = 1.0 // mm
	ptToMM    = 0.3528
	lineRatio = 1.25 // qator balandligi / shrift o'lchami
	lineWidth = 0.2  // mm
)

// box - sahifadagi katak (mm, sahifa çetidan).
type box struct {
	x, y, w, h float64
	c          Cell
}

// pages - har sahifaning kataklari.
func (s *Sheet) pages() [][]box {
	out := [][]box{nil}
	y := s.Page.Margins[0]
	for i, r := range s.Rows {
		if r.PageBreak {
			out = append(out, nil)
			y = s.Page.Margins[0]
		}
		for _, c := range r.Cells {
			b := box{x: s.Page.Margins[3], y: y, c: c}
			for k, w := range s.Columns {
				if k < c.Col {
					b.x += w
				} else if k < c.Col+max(c.Span, 1) {
					b.w += w
				}
			}
			b.h = heights(s.Rows[i:min(i+max(c.RowSpan, 1), len(s.Rows))])
			out[len(out)-1] = append(out[len(out)-1], b)
		}
		y += r.Height
	}
	return out
}

// PDF — varaqni PDF qilib yozadi. Joylaşuv Build'da tayyor: bu yerda faqat çiziladi (fon, çiziqlar, mazmun tartibida).
func PDF(s *Sheet, w io.Writer) error {
	// Ölçam yakuniy: "L" berilsa fpdf eni va böyini yana almaştirardi, yotiq varaq tik betda kesilib çiqardi.
	pdf := fpdf.NewCustom(&fpdf.InitType{UnitStr: "mm", OrientationStr: "P", Size: fpdf.SizeType{Wd: s.Page.Width, Ht: s.Page.Height}})
	pdf.SetCompression(true)
	addFonts(pdf)
	pdf.SetMargins(0, 0, 0)
	pdf.SetCellMargin(0)
	pdf.SetAutoPageBreak(false, 0)
	pdf.SetLineWidth(lineWidth)
	for key, img := range s.Images {
		pdf.RegisterImageOptionsReader(key, fpdf.ImageOptions{ImageType: strings.TrimPrefix(img.Type, "image/")}, bytes.NewReader(img.Data))
	}
	for _, page := range s.pages() {
		pdf.AddPage()
		for _, b := range page {
			if b.c.Fill != "" {
				var rr, gg, bb int
				_, _ = fmt.Sscanf(b.c.Fill, "#%02x%02x%02x", &rr, &gg, &bb)
				pdf.SetFillColor(rr, gg, bb)
				pdf.Rect(b.x, b.y, b.w, b.h, "F")
			}
		}
		for _, b := range page {
			sides := b.c.Border
			if sides == "all" {
				sides = "TRBL"
			}
			for _, side := range sides {
				switch side {
				case 'T':
					pdf.Line(b.x, b.y, b.x+b.w, b.y)
				case 'B':
					pdf.Line(b.x, b.y+b.h, b.x+b.w, b.y+b.h)
				case 'L':
					pdf.Line(b.x, b.y, b.x, b.y+b.h)
				case 'R':
					pdf.Line(b.x+b.w, b.y, b.x+b.w, b.y+b.h)
				}
			}
		}
		for _, b := range page {
			drawContent(pdf, s, b)
		}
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

func drawContent(pdf *fpdf.Fpdf, s *Sheet, b box) {
	x, y, w, h := b.x+cellPad, b.y+cellPad, b.w-2*cellPad, b.h-2*cellPad
	if img := s.Images[b.c.ImageKey]; img != nil && w > 0 && h > 0 {
		k := math.Min(w/float64(img.W), h/float64(img.H))
		iw, ih := float64(img.W)*k, float64(img.H)*k
		switch b.c.Align {
		case "center":
			x += (w - iw) / 2
		case "right":
			x += w - iw
		}
		pdf.ImageOptions(b.c.ImageKey, x, y, iw, ih, false, fpdf.ImageOptions{}, 0, "")
		return
	}
	style, align := "", "L"
	if b.c.Bold {
		style += "B"
	}
	if b.c.Italic {
		style += "I"
	}
	switch b.c.Align {
	case "center":
		align = "C"
	case "right":
		align = "R"
	}
	pdf.SetFont("dv", style, fontSize(b.c, s.FontSize))
	lh := lineHeight(b.c, s.FontSize)
	for i, line := range b.c.Lines {
		pdf.SetXY(x, y+float64(i)*lh)
		pdf.CellFormat(w, lh, pdfText(line), "", 0, align, false, 0, "")
	}
}
