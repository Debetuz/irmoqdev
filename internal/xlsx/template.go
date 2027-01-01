package xlsx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"html"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Excel blank (B30, 2026-12-01; 1C "макет" ning Excel ko'rinishi): foydalanuvchi Excel'da chizgan .xlsx
// shablonni hujjat ma'lumoti bilan to'ldiradi. Birinchi varaqdagi kataklarda o'rinbosarlar:
//
//	{nom}             - skalyar (sarlavha maydoni, {number}, {today}, {sum:rows.amount} ...)
//	{bo'lim.maydon}   - qatorlar bloki: shunday o'rinbosari bor QATOR bo'limning har bir qatori uchun
//	                    takrorlanadi ({rows.#} - qator raqami); keyingi qatorlar pastga suriladi
//
// Kataklarning uslubi (shrift, chegara, format) saqlanadi. Katakda faqat bitta o'rinbosar bo'lsa va qiymat
// son bo'lsa - katak son bo'ladi (Excel hisoblay oladi), aks holda matn. Surilgan qatorlardagi birlashtirilgan
// kataklar (mergeCells) ham suriladi; FORMULALAR suriladigan qatorlarga havolasini o'zgartirmaydi - jami
// uchun {sum:...} ishlating. calcChain.xml olib tashlanadi (Excel qayta quradi).

// Value - o'rinbosar qiymati: Num=true bo'lsa Text son ("1234.50").
type Value struct {
	Text string
	Num  bool
}

// TemplateData - to'ldirish ma'lumoti.
type TemplateData struct {
	Scalars  map[string]Value
	Sections map[string][]map[string]Value // bo'lim -> qatorlar (kalit - maydon nomi, "#" - raqam)
}

var placeholderRe = regexp.MustCompile(`\{([A-Za-z0-9_#:.]+)\}`)

type tplCell struct {
	attrs string // `r="A5" s="3"` (t va r dan tashqari)
	col   string
	raw   string // asl XML (o'rinbosarsiz katak o'zgarmaydi)
	text  string // matn (o'rinbosar qidirish uchun); bo'lmasa ""
}

type tplRow struct {
	attrs string // r dan tashqari
	num   int
	cells []tplCell
	raw   string
}

var (
	rowRe     = regexp.MustCompile(`(?s)<row\b([^>]*?)(?:/>|>(.*?)</row>)`)
	cellRe    = regexp.MustCompile(`(?s)<c\b([^>]*?)(?:/>|>(.*?)</c>)`)
	attrRRe   = regexp.MustCompile(`\s*\br="([A-Z]+)?(\d+)"`)
	attrTRe   = regexp.MustCompile(`\s*\bt="([^"]*)"`)
	vRe       = regexp.MustCompile(`(?s)<v>(.*?)</v>`)
	isTRe     = regexp.MustCompile(`(?s)<t\b[^>]*>(.*?)</t>`)
	mergeRe   = regexp.MustCompile(`<mergeCell ref="([A-Z]+)(\d+):([A-Z]+)(\d+)"\s*/>`)
	dimRe     = regexp.MustCompile(`<dimension\b[^>]*/>`)
	sheetData = regexp.MustCompile(`(?s)<sheetData\s*/>|<sheetData>(.*?)</sheetData>`)
)

// xmlUnescape - XML matnidagi belgilar: nomli (&lt; &amp; ...) va sonli (&#1057; &#x41;) - openpyxl
// kabi vositalar kirillni sonli belgi bilan yozadi.
func xmlUnescape(s string) string { return html.UnescapeString(s) }

const maxUnzipped = 50 << 20

type tplBook struct {
	files     map[string][]byte
	order     []string
	sheetPath string
	shared    []string
}

func openTemplate(tpl []byte) (*tplBook, error) {
	zr, err := zip.NewReader(bytes.NewReader(tpl), int64(len(tpl)))
	if err != nil {
		return nil, fmt.Errorf("xlsx shablon: %w", err)
	}
	b := &tplBook{files: map[string][]byte{}}
	left := int64(maxUnzipped) // siqilgan kiçik fayl oçilganda xotirani töldirmasin
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, left+1))
		rc.Close()
		if err != nil {
			return nil, err
		}
		if left -= int64(len(data)); left < 0 {
			return nil, fmt.Errorf("xlsx shablon: oçilgan hajmi %d MB dan katta", maxUnzipped>>20)
		}
		b.files[f.Name] = data
		b.order = append(b.order, f.Name)
	}
	read := func(name string) ([]byte, error) { return b.files[name], nil }
	if b.sheetPath, err = firstSheet(read); err != nil {
		return nil, err
	}
	if b.files[b.sheetPath] == nil {
		return nil, fmt.Errorf("xlsx shablon: varaq topilmadi (%s)", b.sheetPath)
	}
	if b.shared, err = sharedStrings(read, MaxCells); err != nil {
		return nil, err
	}
	return b, nil
}

func (b *tplBook) rows() (prefix, suffix string, rows []tplRow, err error) {
	sheet := string(b.files[b.sheetPath])
	loc := sheetData.FindStringSubmatchIndex(sheet)
	if loc == nil {
		return "", "", nil, fmt.Errorf("xlsx shablon: sheetData yo'q")
	}
	prefix, suffix = sheet[:loc[0]], sheet[loc[1]:]
	if loc[2] < 0 {
		return prefix, suffix, nil, nil
	}
	for _, m := range rowRe.FindAllStringSubmatch(sheet[loc[2]:loc[3]], -1) {
		rr := attrRRe.FindStringSubmatch(m[1])
		if rr == nil {
			return "", "", nil, fmt.Errorf("xlsx shablon: qator raqamisiz <row>")
		}
		n, _ := strconv.Atoi(rr[2])
		row := tplRow{attrs: attrRRe.ReplaceAllString(m[1], ""), num: n, raw: m[0]}
		for _, c := range cellRe.FindAllStringSubmatch(m[2], -1) {
			cr := attrRRe.FindStringSubmatch(c[1])
			if cr == nil {
				return "", "", nil, fmt.Errorf("xlsx shablon: katak manzilsiz <c>")
			}
			cell := tplCell{attrs: attrRRe.ReplaceAllString(c[1], ""), col: cr[1], raw: c[0]}
			t := ""
			if tm := attrTRe.FindStringSubmatch(c[1]); tm != nil {
				t = tm[1]
			}
			switch t {
			case "s":
				if v := vRe.FindStringSubmatch(c[2]); v != nil {
					if i, err := strconv.Atoi(strings.TrimSpace(v[1])); err == nil && i >= 0 && i < len(b.shared) {
						cell.text = b.shared[i]
					}
				}
			case "inlineStr":
				var sb strings.Builder
				for _, tt := range isTRe.FindAllStringSubmatch(c[2], -1) {
					sb.WriteString(xmlUnescape(tt[1]))
				}
				cell.text = sb.String()
			}
			row.cells = append(row.cells, cell)
		}
		rows = append(rows, row)
	}
	return prefix, suffix, rows, nil
}

// Placeholders - shablondagi barcha o'rinbosarlar (tartiblangan, takrorsiz): schema yuklanganda tekshirish uchun.
func Placeholders(tpl []byte) ([]string, error) {
	b, err := openTemplate(tpl)
	if err != nil {
		return nil, err
	}
	_, _, rows, err := b.rows()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, r := range rows {
		for _, c := range r.cells {
			for _, m := range placeholderRe.FindAllStringSubmatch(c.text, -1) {
				seen[m[1]] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out, nil
}

// blockSection - qator qaysi bo'lim blokiga tegishli ("" - oddiy qator).
func blockSection(r tplRow, sections map[string][]map[string]Value) string {
	for _, c := range r.cells {
		for _, m := range placeholderRe.FindAllStringSubmatch(c.text, -1) {
			if i := strings.IndexByte(m[1], '.'); i > 0 && !strings.Contains(m[1], ":") {
				if _, ok := sections[m[1][:i]]; ok {
					return m[1][:i]
				}
			}
		}
	}
	return ""
}

// emptyMark - böş örinbosar belgisi (XML matnida uçramaydigan belgi).
const emptyMark = "\x00"

func cellOut(c tplCell, rowNum int, lookup func(string) (Value, bool)) (string, error) {
	ref := fmt.Sprintf("%s%d", c.col, rowNum)
	if !placeholderRe.MatchString(c.text) {
		// O'rinbosarsiz katak - faqat manzili yangilanadi.
		return attrRRe.ReplaceAllStringFunc(c.raw, func(string) string { return ` r="` + ref + `"` }), nil
	}
	attrs := attrTRe.ReplaceAllString(c.attrs, "")
	if m := placeholderRe.FindStringSubmatch(c.text); m != nil && m[0] == strings.TrimSpace(c.text) {
		if v, ok := lookup(m[1]); ok && v.Num && excelNumber(v.Text) {
			return fmt.Sprintf(`<c r="%s"%s><v>%s</v></c>`, ref, attrs, v.Text), nil
		}
	}
	text := placeholderRe.ReplaceAllStringFunc(c.text, func(p string) string {
		if v, ok := lookup(p[1 : len(p)-1]); ok && v.Text != "" {
			return v.Text
		}
		return emptyMark
	})
	// "{rows.item} {rows.variant} {rows.pack}": böş qiymat yonidagi bitta probel bilan birga tuşib qoladi.
	text = strings.ReplaceAll(text, " "+emptyMark, "")
	text = strings.ReplaceAll(text, emptyMark+" ", "")
	text = strings.ReplaceAll(text, emptyMark, "")
	if text == "" {
		return fmt.Sprintf(`<c r="%s"%s/>`, ref, attrs), nil
	}
	if !textFits(text) {
		return "", &CellTextError{Ref: ref, Row: rowNum}
	}
	return fmt.Sprintf(`<c r="%s"%s t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, attrs, esc(text)), nil
}

// writeRow - şablon qatorini n-qator qilib, qiymatlari bilan yozadi.
func writeRow(out *strings.Builder, r tplRow, n int, lookup func(string) (Value, bool)) error {
	fmt.Fprintf(out, `<row r="%d"%s>`, n, r.attrs)
	for _, c := range r.cells {
		s, err := cellOut(c, n, lookup)
		if err != nil {
			return err
		}
		out.WriteString(s)
	}
	out.WriteString("</row>")
	return nil
}

// Fill - shablonni to'ldirib, yangi .xlsx qaytaradi.
func Fill(tpl []byte, d TemplateData) ([]byte, error) {
	b, err := openTemplate(tpl)
	if err != nil {
		return nil, err
	}
	prefix, suffix, rows, err := b.rows()
	if err != nil {
		return nil, err
	}
	scalar := func(k string) (Value, bool) { v, ok := d.Scalars[k]; return v, ok }
	var out strings.Builder
	offset := 0
	type shift struct{ after, by int } // asl qator raqamidan keyingi qatorlar shuncha suriladi
	var shifts []shift
	for _, r := range rows {
		sec := blockSection(r, d.Sections)
		if sec == "" {
			if err := writeRow(&out, r, r.num+offset, scalar); err != nil {
				return nil, err
			}
			continue
		}
		items := d.Sections[sec]
		for i, item := range items {
			n := r.num + offset + i
			look := func(k string) (Value, bool) {
				if strings.HasPrefix(k, sec+".") {
					f := k[len(sec)+1:]
					if f == "#" {
						return Value{Text: strconv.Itoa(i + 1), Num: true}, true
					}
					v, ok := item[f]
					return v, ok
				}
				return scalar(k)
			}
			if err := writeRow(&out, r, n, look); err != nil {
				return nil, err
			}
		}
		by := len(items) - 1
		if by != 0 {
			shifts = append(shifts, shift{after: r.num, by: by})
		}
		offset += by
	}
	shiftRow := func(n int) int {
		s := n
		for _, sh := range shifts {
			if n > sh.after {
				s += sh.by
			}
		}
		return s
	}
	tail := mergeRe.ReplaceAllStringFunc(suffix, func(m string) string {
		p := mergeRe.FindStringSubmatch(m)
		a, _ := strconv.Atoi(p[2])
		z, _ := strconv.Atoi(p[4])
		return fmt.Sprintf(`<mergeCell ref="%s%d:%s%d"/>`, p[1], shiftRow(a), p[3], shiftRow(z))
	})
	sheet := dimRe.ReplaceAllString(prefix, "") + "<sheetData>" + out.String() + "</sheetData>" + tail
	b.files[b.sheetPath] = []byte(sheet)

	// calcChain - surilgan kataklarga havola qilishi mumkin; Excel uni o'zi qayta quradi.
	if _, ok := b.files["xl/calcChain.xml"]; ok {
		delete(b.files, "xl/calcChain.xml")
		b.files["[Content_Types].xml"] = regexp.MustCompile(`<Override[^>]*calcChain[^>]*/>`).ReplaceAll(b.files["[Content_Types].xml"], nil)
		b.files["xl/_rels/workbook.xml.rels"] = regexp.MustCompile(`<Relationship[^>]*calcChain[^>]*/>`).ReplaceAll(b.files["xl/_rels/workbook.xml.rels"], nil)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range b.order {
		data, ok := b.files[name]
		if !ok {
			continue
		}
		fw, err := zw.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := fw.Write(data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
