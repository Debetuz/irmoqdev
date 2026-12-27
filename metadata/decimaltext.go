package metadata

import (
	"fmt"
	"strconv"
	"strings"
)

// Taşqaridan kelgan decimal matni çegaralari (2026-12-27 sinovi). `shopspring/decimal` har qanday darajani qabul
// qiladi: "1e30000000" - 10 belgi, lekin birinçi arifmetik amal yoki matnga aylantirişda 30 million raqamli son
// hosil böladi. Bitta şunday qiymat (REST maydoni, sörov parametri, skriptdagi decimal("...")) serverni daqiqalab
// band qilar, SQLite'da esa yoziş tranzaksiyasi içida hisoblangani uçun boşqa hamma yozuvçini toxtatib qöyar edi.
const (
	DecimalTextMaxLen = 80 // belgilar: eng katta maydon (precision 38) işora, nuqta va boşliqlar bilan ham sig'adi
	DecimalTextMaxExp = 40 // |daraja|: 1e40 dan katta yoki 1e-40 dan kiçik qiymat heç bir maydonga sig'maydi
)

// DecimalTextOK - decimal.NewFromString'dan OLDIN çaqiriladi: matn uzunligi va darajasi çegarada bölsa nil.
// Sonning toğri yozilganini tekşirmaydi (buni decimal.NewFromString qiladi) - faqat xavfli hajmni kesadi.
func DecimalTextOK(s string) error {
	if len(s) > DecimalTextMaxLen {
		return fmt.Errorf("son matni juda uzun (%d belgi, ruxsat: %d)", len(s), DecimalTextMaxLen)
	}
	i := strings.IndexAny(s, "eE")
	if i < 0 {
		return nil
	}
	exp, err := strconv.Atoi(strings.TrimPrefix(s[i+1:], "+"))
	if err != nil {
		return nil // noto'g'ri yozuv: decimal.NewFromString o'zi rad etadi
	}
	if exp > DecimalTextMaxExp || exp < -DecimalTextMaxExp {
		return fmt.Errorf("son darajasi juda katta (e%d, ruxsat: e-%d dan e%d gacha)", exp, DecimalTextMaxExp, DecimalTextMaxExp)
	}
	return nil
}
