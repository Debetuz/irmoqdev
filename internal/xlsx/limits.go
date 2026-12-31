package xlsx

import (
	"fmt"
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
