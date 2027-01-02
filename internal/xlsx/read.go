package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Read — .xlsx kitobning BIRINCHI varag'ini matn jadvali sifatida o'qiydi (2026-12-01, Excel import).
// Qiymatlar o'zgartirilmaydi: son — XML'dagi matni (decimal aniqligi saqlanadi), mantiqiy — "true"/"false",
// sana formatidagi son — "YYYY-MM-DD" (vaqti bo'lsa "YYYY-MM-DDTHH:MM:SS"). Bo'sh qatorlar tashlanadi,
// qatorlar bir xil uzunlikka keltiriladi. maxRows — qatorlar chegarasi (oshsa xato).
func Read(data []byte, maxRows int) ([][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("xlsx fayl emas: %w", err)
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	read := func(name string) ([]byte, error) {
		f, ok := files[name]
		if !ok {
			return nil, nil
		}
		if f.UncompressedSize64 > 64<<20 {
			return nil, fmt.Errorf("%s juda katta", name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(io.LimitReader(rc, 64<<20))
	}
	sheetPath, err := firstSheet(read)
	if err != nil {
		return nil, err
	}
	shared, err := sharedStrings(read)
	if err != nil {
		return nil, err
	}
	dateStyles, err := dateStyleSet(read)
	if err != nil {
		return nil, err
	}
	raw, err := read(sheetPath)
	if err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, fmt.Errorf("varaq topilmadi (%s)", sheetPath)
	}
	wb, err := read("xl/workbook.xml")
	if err != nil {
		return nil, err
	}
	shift := 0.0
	if date1904(wb) {
		shift = days1904
	}
	return parseSheet(raw, shared, dateStyles, shift, maxRows)
}

func firstSheet(read func(string) ([]byte, error)) (string, error) {
	wb, err := read("xl/workbook.xml")
	if err != nil {
		return "", err
	}
	rels, err := read("xl/_rels/workbook.xml.rels")
	if err != nil {
		return "", err
	}
	if wb != nil && rels != nil {
		var w struct {
			Sheets []struct {
				RID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
			} `xml:"sheets>sheet"`
		}
		var rl struct {
			Rels []struct {
				ID     string `xml:"Id,attr"`
				Target string `xml:"Target,attr"`
			} `xml:"Relationship"`
		}
		if xml.Unmarshal(wb, &w) == nil && xml.Unmarshal(rels, &rl) == nil && len(w.Sheets) > 0 {
			for _, r := range rl.Rels {
				if r.ID == w.Sheets[0].RID {
					t := strings.TrimPrefix(r.Target, "/")
					if !strings.HasPrefix(t, "xl/") {
						t = path.Join("xl", t)
					}
					return t, nil
				}
			}
		}
	}
	return "xl/worksheets/sheet1.xml", nil
}

func sharedStrings(read func(string) ([]byte, error)) ([]string, error) {
	raw, err := read("xl/sharedStrings.xml")
	if err != nil || raw == nil {
		return nil, err
	}
	var sst struct {
		SI []struct {
			T string `xml:"t"`
			R []struct {
				T string `xml:"t"`
			} `xml:"r"`
		} `xml:"si"`
	}
	if err := xml.Unmarshal(raw, &sst); err != nil {
		return nil, fmt.Errorf("sharedStrings: %w", err)
	}
	out := make([]string, len(sst.SI))
	for i, si := range sst.SI {
		if len(si.R) > 0 {
			var b strings.Builder
			for _, r := range si.R {
				b.WriteString(r.T)
			}
			out[i] = b.String()
		} else {
			out[i] = si.T
		}
	}
	return out, nil
}

// dateStyleSet — sana formatidagi uslub (cellXfs) indekslari: o'rnatilgan formatlar 14-22, 45-47 va
// formatCode'da kun/oy/yil belgisi bo'lgan maxsus formatlar.
func dateStyleSet(read func(string) ([]byte, error)) (map[int]bool, error) {
	raw, err := read("xl/styles.xml")
	if err != nil || raw == nil {
		return nil, err
	}
	var st struct {
		NumFmts []struct {
			ID   int    `xml:"numFmtId,attr"`
			Code string `xml:"formatCode,attr"`
		} `xml:"numFmts>numFmt"`
		Xfs []struct {
			NumFmtID int `xml:"numFmtId,attr"`
		} `xml:"cellXfs>xf"`
	}
	if err := xml.Unmarshal(raw, &st); err != nil {
		return nil, nil // uslublar o'qilmasa — sanalar son bo'lib qoladi
	}
	custom := map[int]bool{}
	for _, f := range st.NumFmts {
		c := strings.ToLower(f.Code)
		// Qo'shtirnoq ichidagi matn va [rang] bloklarini olib tashlash.
		var b strings.Builder
		inQ, inB := false, false
		for _, r := range c {
			switch {
			case r == '"':
				inQ = !inQ
			case r == '[' && !inQ:
				inB = true
			case r == ']' && !inQ:
				inB = false
			case !inQ && !inB:
				b.WriteRune(r)
			}
		}
		cc := b.String()
		if strings.ContainsAny(cc, "dy") { // kun yoki yil bor — sana formati ("m" yolg'iz — daqiqa ham bo'lishi mumkin)
			custom[f.ID] = true
		}
	}
	out := map[int]bool{}
	for i, x := range st.Xfs {
		id := x.NumFmtID
		if (id >= 14 && id <= 22) || (id >= 45 && id <= 47) || custom[id] {
			out[i] = true
		}
	}
	return out, nil
}

// parseSheet - dateShift: 1904 tizimidagi kitobda sana raqamiga qöşiladigan kunlar.
func parseSheet(raw []byte, shared []string, dateStyles map[int]bool, dateShift float64, maxRows int) ([][]string, error) {
	var ws struct {
		Rows []struct {
			Cells []struct {
				Ref   string `xml:"r,attr"`
				Type  string `xml:"t,attr"`
				Style int    `xml:"s,attr"`
				V     string `xml:"v"`
				IS    struct {
					T string `xml:"t"`
					R []struct {
						T string `xml:"t"`
					} `xml:"r"`
				} `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal(raw, &ws); err != nil {
		return nil, fmt.Errorf("varaq: %w", err)
	}
	var out [][]string
	width := 0
	for _, row := range ws.Rows {
		var cells []string
		next := 0
		for _, c := range row.Cells {
			col := next
			if c.Ref != "" {
				if n, ok := colIndex(c.Ref); ok {
					col = n
				}
			}
			var v string
			switch c.Type {
			case "s":
				i, err := strconv.Atoi(strings.TrimSpace(c.V))
				if err == nil && i >= 0 && i < len(shared) {
					v = shared[i]
				}
			case "inlineStr":
				if len(c.IS.R) > 0 {
					for _, r := range c.IS.R {
						v += r.T
					}
				} else {
					v = c.IS.T
				}
			case "b":
				v = map[bool]string{true: "true", false: "false"}[strings.TrimSpace(c.V) == "1"]
			case "e":
				v = ""
			default: // n, str, d
				v = c.V
				if (c.Type == "" || c.Type == "n") && dateStyles[c.Style] {
					if f, err := strconv.ParseFloat(v, 64); err == nil {
						v = excelDate(f + dateShift)
					}
				} else if c.Type == "" || c.Type == "n" {
					v = PlainNumber(strings.TrimSpace(v))
				}
			}
			for len(cells) < col {
				cells = append(cells, "")
			}
			cells = append(cells, strings.TrimSpace(v))
			next = col + 1
		}
		empty := true
		for _, c := range cells {
			if c != "" {
				empty = false
				break
			}
		}
		if empty {
			continue
		}
		if maxRows > 0 && len(out) >= maxRows {
			return nil, fmt.Errorf("varaqda %d dan ortiq qator", maxRows)
		}
		out = append(out, cells)
		if len(cells) > width {
			width = len(cells)
		}
	}
	for i := range out {
		for len(out[i]) < width {
			out[i] = append(out[i], "")
		}
	}
	return out, nil
}

// colIndex — "BC12" -> 54 (0'dan).
func colIndex(ref string) (int, bool) {
	n := 0
	i := 0
	for ; i < len(ref); i++ {
		c := ref[i]
		if c < 'A' || c > 'Z' {
			break
		}
		if n = n*26 + int(c-'A'+1); n > maxBlankCol {
			return 0, false
		}
	}
	if i == 0 {
		return 0, false
	}
	return n - 1, true
}

var expNumberRe = regexp.MustCompile(`^([+-]?)([0-9]+)(?:\.([0-9]+))?[eE]([+-]?[0-9]{1,3})$`)

// PlainNumber - eksponentali son oddiy önlik yozuvda: "1.2E-2" -> "0.012". Nuqta matnda suriladi, float yöq. Boşqa matn
// özgarmaydi. Excel xlsx ichida kiçik va juda katta sonni şunday saqlaydi.
func PlainNumber(s string) string {
	m := expNumberRe.FindStringSubmatch(s)
	if m == nil {
		return s
	}
	exp, err := strconv.Atoi(m[4])
	if err != nil {
		return s
	}
	digits, point := m[2]+m[3], len(m[2])+exp
	if point < 0 {
		digits, point = strings.Repeat("0", -point)+digits, 0
	}
	if point > len(digits) {
		digits += strings.Repeat("0", point-len(digits))
	}
	whole, frac := strings.TrimLeft(digits[:point], "0"), strings.TrimRight(digits[point:], "0")
	if whole == "" {
		whole = "0"
	}
	if frac != "" {
		whole += "." + frac
	}
	if m[1] == "-" && whole != "0" {
		whole = "-" + whole
	}
	return whole
}

// excelDate — 1900 tizimidagi seriya raqami -> sana (vaqti nol bo'lmasa — bilan).
func excelDate(f float64) string {
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	days := math.Floor(f)
	secs := math.Round((f - days) * 86400)
	t := base.AddDate(0, 0, int(days)).Add(time.Duration(secs) * time.Second)
	if secs == 0 {
		return t.Format("2006-01-02")
	}
	return t.Format("2006-01-02T15:04:05")
}

// ReadCSV — CSV (UTF-8, BOM ixtiyoriy; ajratgich ";" yoki "," — birinchi qatordan aniqlanadi).
func ReadCSV(data []byte, maxRows int) ([][]string, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		return nil, errors.New("CSV UTF-8 kodlashda emas (Excel'da \"CSV UTF-8\" sifatida saqlang)")
	}
	first := data
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		first = data[:i]
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	if bytes.Count(first, []byte(";")) > bytes.Count(first, []byte(",")) {
		r.Comma = ';'
	}
	var out [][]string
	width := 0
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("CSV: %w", err)
		}
		empty := true
		for i := range rec {
			rec[i] = strings.TrimSpace(rec[i])
			if rec[i] != "" {
				empty = false
			}
		}
		if empty {
			continue
		}
		if maxRows > 0 && len(out) >= maxRows {
			return nil, fmt.Errorf("faylda %d dan ortiq qator", maxRows)
		}
		out = append(out, rec)
		if len(rec) > width {
			width = len(rec)
		}
	}
	for i := range out {
		for len(out[i]) < width {
			out[i] = append(out[i], "")
		}
	}
	return out, nil
}
