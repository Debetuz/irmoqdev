package metadata

import (
	"errors"
	"strings"

	"github.com/shopspring/decimal"
)

// Matn va son qiymatining bazadan mustaqil qoidalari (2026-12-27 sinovi, C-F28..C-F30).

// ErrNULText - PostgreSQL matnda 0 kodli belgini saqlamaydi, SQLite esa saqlaydi: baza köçirilganda xato çiqmasin deb
// ikkalasida ham rad etiladi.
var ErrNULText = errors.New("matnda körinmas 0 kodli (NUL) belgi bor - uni olib taşlang")

// CheckText - matnni ikkala baza ham saqlay oladimi.
func CheckText(s string) error {
	if strings.IndexByte(s, 0) >= 0 {
		return ErrNULText
	}
	return nil
}

// BlankValue - qiymat kiritilmagan: nil yoki faqat böş joylardan iborat matn (1C dagi "заполнено" kabi).
func BlankValue(v any) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) == ""
}

// OnlySpaces - majburiy matn maydoniga faqat böş joy yozilgan. Aniq böş matn ("") bunga kirmaydi: uni API orqali
// yozgan integratsiyalar avvalgidek işlaydi.
func (f FieldDef) OnlySpaces(v any) bool {
	s, ok := v.(string)
	return ok && s != "" && f.Type == TypeString && !f.Optional && !f.GroupOptional && strings.TrimSpace(s) == ""
}

// DecimalFits - son (yaxlitlangandan keyin) maydon xonalariga sigʼadimi.
func (f FieldDef) DecimalFits(s string) bool {
	d, err := decimal.NewFromString(s)
	return err != nil || f.Precision <= 0 || d.Round(int32(f.Scale)).Abs().LessThan(decimal.New(1, int32(f.Precision-f.Scale)))
}

// RoundDecimal - sonni maydon xonasigaça yaxlitlaydi, bazadagi bilan bir xil (yarmi noldan uzoqqa). Son bölmasa özgarmaydi.
func (f FieldDef) RoundDecimal(s string) string {
	d, err := decimal.NewFromString(s)
	if err != nil || f.Precision <= 0 {
		return s
	}
	return d.StringFixed(int32(f.Scale))
}
