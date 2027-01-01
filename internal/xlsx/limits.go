package xlsx

import (
	"fmt"
	"slices"
	"strings"
)

// MaxCellText - bitta katakdagi matn çegarasi (UTF-16 birligida): undan uzun matnli faylni Excel buzilgan deb oçadi.
const MaxCellText = 32767

// maxDigits - Excel sonda saqlaydigan maʼnoli raqamlar; ortiqçasini jimgina 0 ga aylantiradi.
const maxDigits = 15

// CellTextError - matn katakka siğmaydi. Matn qirqilmaydi: fayl umuman yozilmaydi, xato qaysi katak ekanini aytadi.
type CellTextError struct {
	Ref    string // "B3"
	Row    int    // varaqdagi qator, 1 dan
	Column string // ustun sarlavhasi; şablonda böş
}

func (e *CellTextError) Error() string {
	where := e.Ref
	if e.Column != "" {
		where += fmt.Sprintf(" (%s)", e.Column)
	}
	return fmt.Sprintf("xlsx: %s katagidagi matn %d belgidan uzun", where, MaxCellText)
}

// excelNumber - matn Excel'da son bölib yozilsa qiymati özgarmaydimi: oddiy önlik son va köpi bilan 15 ta maʼnoli raqam.
// Undan uzun son matn bölib yoziladi: raqamlari yöqolgandan köra formulada qatnaşmagani maʼqul.
func excelNumber(s string) bool {
	s = strings.TrimPrefix(s, "-")
	whole, frac, dot := strings.Cut(s, ".")
	if whole == "" || dot && frac == "" {
		return false
	}
	if len(whole) > 300 { // Excel sonining çegarasi ~1e308
		return false
	}
	digits := whole + frac
	for _, r := range digits {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(strings.Trim(digits, "0")) <= maxDigits
}

// textFits - matn katakka siğadimi.
func textFits(s string) bool {
	if len(s) <= MaxCellText { // UTF-16 birligi UTF-8 baytidan köp bölmaydi
		return true
	}
	n := 0
	for _, r := range s {
		if n++; r > 0xFFFF {
			n++
		}
	}
	return n <= MaxCellText
}

// MaxCells - öqiladigan jadvaldagi kataklar (qator x ustun) odatdagi çegarasi: kiçik fayl ham bitta keng qator yoki uzoq katak bilan
// server xotirasini töldirişi mumkin edi.
const MaxCells = 2_000_000

// maxScanCells - varaqdan kelgan kataklar, böşlari bilan. Faqat formatlangan böş katak jadvalga kirmaydi, lekin öqişga vaqt ketadi;
// 64 MB lik varaqda (ReadLimit) haqiqiy kataklar bundan kam.
const maxScanCells = 2 * MaxCells

// maxCellBytes - matnning umumiy hajmi (jsonLen) çegarasi bir katakka örtaça şunça bayt: bitta uzun satrga minglab katak havola qilsa,
// xotirada u bitta turadi, JSON javobda esa har birida takrorlanadi.
const maxCellBytes = 32

// jsonLen - matn JSON javobda egallaydigan joy, kami bilan emas: encoding/json bitta belgini 6 baytgaça uzaytiradi.
func jsonLen(s string) int {
	n := len(s)
	for i := range len(s) {
		switch c := s[i]; {
		case c < 0x20 || c == '<' || c == '>' || c == '&':
			n += 5
		case c == '"' || c == '\\':
			n++
		case c == 0xE2: // U+2028, U+2029
			n += 3
		}
	}
	return n
}

// TooLargeError - jadval çegaradan katta: Rows yoki Cells.
type TooLargeError struct {
	Rows  int // qatorlar çegarasi; 0 - kataklar yoki matn hajmi oşdi
	Cells int
}

func (e *TooLargeError) Error() string {
	if e.Rows > 0 {
		return fmt.Sprintf("jadvalda %d dan ortiq qator", e.Rows)
	}
	return fmt.Sprintf("jadval juda katta: qator x ustun %d katakdan oşmasin", e.Cells)
}

// grid - öqilayotgan jadval. Çegara tenglaştirişdan oldin, har qatorda tekşiriladi.
type grid struct {
	rows              [][]string
	width, bytes      int
	maxRows, maxCells int
}

// add - qator qöşadi. Oxiridagi böş kataklar hisobga olinmaydi, böş qator taşlanadi.
func (g *grid) add(cells []string) error {
	n := len(cells)
	for n > 0 && cells[n-1] == "" {
		n--
	}
	if n == 0 {
		return nil
	}
	if g.maxRows > 0 && len(g.rows) >= g.maxRows {
		return &TooLargeError{Rows: g.maxRows}
	}
	for _, c := range cells[:n] {
		g.bytes += jsonLen(c)
	}
	// Nusxa: qirqilgan qator oxiridagi böş kataklar massivini ham xotirada uşlab turardi.
	g.rows, g.width = append(g.rows, slices.Clone(cells[:n])), max(g.width, n)
	if len(g.rows)*g.width > g.maxCells || g.bytes > g.maxCells*maxCellBytes {
		return &TooLargeError{Cells: g.maxCells}
	}
	return nil
}

// done - hamma qator eng kengi bilan teng uzunlikda.
func (g *grid) done() [][]string {
	for i, r := range g.rows {
		if len(r) < g.width {
			g.rows[i] = append(r, make([]string, g.width-len(r))...)
		}
	}
	return g.rows
}
