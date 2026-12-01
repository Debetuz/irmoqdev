package metadata

import (
	"fmt"
	"time"
)

// Hujjat raqami (2026-09-17, 1C'dagi "Номер" tengdoshi).
//
// Raqam hujjat YARATILGANDA beriladi (foydalanuvchi qarori, 1C bilan bir xil:
// qoralama ham raqamli bo'ladi, raqam UI'da darhol ko'rinadi). Buning tabiiy
// natijasi — hujjat o'chirilsa yoki tashlab ketilsa raqamlar orasida UZILISH
// bo'lishi mumkin; uzilishsiz (gapless) ketma-ketlik talab qilinsa, u
// alohida, o'tkazishga bog'langan mexanizm sifatida qurilishi kerak bo'ladi.
//
// PAY-AS-YOU-GO: `numbering:` e'lon qilinmagan hujjatda `number` ustuni
// UMUMAN yaratilmaydi (qarang: storage/postgres/ddl.go, documentDDL).

// NumberingPeriod — hisoblagich qachon noldan boshlanishi.
type NumberingPeriod uint8

const (
	// NumberingNone — hech qachon: bitta uzluksiz ketma-ketlik.
	NumberingNone NumberingPeriod = iota
	// NumberingYear — har yil boshida (1C'dagi standart).
	NumberingYear
	// NumberingMonth — har oy boshida.
	NumberingMonth
)

var numberingPeriodNames = map[NumberingPeriod]string{
	NumberingNone:  "none",
	NumberingYear:  "year",
	NumberingMonth: "month",
}

func (p NumberingPeriod) String() string {
	if n, ok := numberingPeriodNames[p]; ok {
		return n
	}
	return "none"
}

// ParseNumberingPeriod — YAML'dagi `period:` qiymatini o'qiydi.
func ParseNumberingPeriod(s string) (NumberingPeriod, bool) {
	switch s {
	case "none", "never":
		return NumberingNone, true
	case "year", "yearly":
		return NumberingYear, true
	case "month", "monthly":
		return NumberingMonth, true
	}
	return NumberingNone, false
}

// NumberingDef — bitta hujjat turining raqamlash qoidasi.
//
// Raqam shakli: Prefix + davr kaliti (Period != none bo'lsa, "-" bilan) +
// Length xonali, nol bilan to'ldirilgan tartib raqami. Masalan
// `prefix: "SAL-"`, `length: 6`, `period: year` -> "SAL-2026-000012".
//
// Davr kaliti raqamning O'ZIGA kiritiladi (faqat hisoblagich kaliti sifatida
// emas) — aks holda yil almashganda "SAL-000001" takrorlanar va jadvaldagi
// UNIQUE cheklov buzilardi. Bu, qo'shimcha ravishda, raqamning o'zini
// o'qiganda qaysi davrga tegishli ekani ko'rinib turishini beradi.
type NumberingDef struct {
	Prefix string
	Length int
	Period NumberingPeriod

	// AssignOnPost — raqam yaratishda EMAS, hujjat O'TKAZILGANDA beriladi (`assign: post`,
	// 2026-10-01; qonuniy uzluksiz/gapless ketma-ketlik — Fransiya, Italiya, Saudiya ZATCA):
	// raqam o'tkazish tranzaksiyasi ichida ajratiladi, shuning uchun o'tkazish bekor bo'lsa
	// (Rollback) raqam sarflanmaydi va ketma-ketlikda TESHIK qolmaydi. Qoralama raqamsiz
	// (number = NULL). Bir marta berilgan raqam hujjat bilan qoladi: Unpost uni qaytarmaydi va
	// qayta o'tkazishda o'zgarmaydi (qonun: berilgan raqam qayta ishlatilmaydi). Davr kaliti —
	// o'tkazish sanasi (posting.Input.Period).
	AssignOnPost bool
}

// maxNumberingPrefix — prefiks uzunligi chegarasi (ustun kengligi va
// o'qilishi uchun; identifikator emas, shuning uchun erkin belgilar).
const maxNumberingPrefix = 20

// maxNumberingLength — tartib raqamining maksimal xona soni (int64 sig'imi
// doirasida, amaliy chegara).
const maxNumberingLength = 18

// PeriodKey — berilgan vaqt uchun hisoblagich kaliti ("" — davrsiz,
// "2026" — yillik, "2026-09" — oylik). Hisoblagich jadvalidagi kalit ham,
// raqam ichidagi matn ham AYNAN shu.
func (n *NumberingDef) PeriodKey(t time.Time) string {
	switch n.Period {
	case NumberingYear:
		return fmt.Sprintf("%04d", t.Year())
	case NumberingMonth:
		return fmt.Sprintf("%04d-%02d", t.Year(), int(t.Month()))
	default:
		return ""
	}
}

// Format — tartib raqamidan (1'dan boshlanadi) hujjat raqamini quradi.
// Tartib raqami Length xonaga sig'masa — XATO (jim ravishda uzunroq raqam
// qaytarish `number` ustuni kengligiga sig'masdi; sxema muallifi `length`ni
// oshirishi kerak).
func (n *NumberingDef) Format(seq int64, t time.Time) (string, error) {
	if seq < 1 {
		return "", fmt.Errorf("metadata: raqam tartibi 1'dan kichik bo'lishi mumkin emas (%d)", seq)
	}
	digits := fmt.Sprintf("%0*d", n.Length, seq)
	if len(digits) > n.Length {
		return "", fmt.Errorf(
			"metadata: hujjat raqami %d ta xonaga sig'madi (tartib %d) — sxemada numbering.length'ni oshiring",
			n.Length, seq,
		)
	}
	key := n.PeriodKey(t)
	if key != "" {
		key += "-"
	}
	return n.Prefix + key + digits, nil
}

// MaxLen — `number` ustunining kengligi (VARCHAR): prefiks + davr kaliti
// (va uning "-" ajratgichi) + tartib xonalari.
func (n *NumberingDef) MaxLen() int {
	periodPart := 0
	switch n.Period {
	case NumberingYear:
		periodPart = len("2026-")
	case NumberingMonth:
		periodPart = len("2026-09-")
	}
	return len(n.Prefix) + periodPart + n.Length
}
