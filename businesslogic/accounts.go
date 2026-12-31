package businesslogic

import (
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Hisoblar rejasi — 1C modeli (2026-09-18): ikki tur hisob.
//
//   - Oldindan belgilangan (predefined) — sxemada (YAML) e'lon qilinadi,
//     `name` identifikatori bor (masalan "acc_2910"), skript unga nom bilan
//     murojaat qiladi.
//   - Buxgalter dasturda qo'shgan — faqat bazada, identifikatori yo'q; skript
//     unga KOD bilan ("2910.01") yoki hujjat maydonidagi qiymat (ID) bilan
//     murojaat qiladi.
//
// businesslogic bazani bilmaydi (storage'ni import qilmaydi): hisobni
// chaqiruvchi beradigan AccountResolver orqali topadi — posting uni bazadan
// quradi; berilmasa, faqat sxemadagi hisoblar bilan ishlaydigan
// MetadataAccountResolver qo'llanadi.

// AccountInfo — provodka uchun kerakli hisob ma'lumoti.
type AccountInfo struct {
	ID               string   // bazadagi UUID (matn, kichik harf)
	Name             string   // oldindan belgilangan hisob identifikatori; dasturda qo'shilganda ""
	Code             string   // ko'rinadigan kod ("2910.01")
	IsGroup          bool     // guruh hisobga provodka yozilmaydi
	IsActive         bool     // nofaol hisobga provodka yozilmaydi
	RequiredSubconto []string // subkonto turlari nomlari, e'lon qilingan tartibda
	OffBalance       bool     // balansdan taşqari hisob: provodkada yolğiz turişi mumkin
}

// Ref — xato xabarlari va Entry.DebitAccount/CreditAccount uchun o'qiladigan
// ko'rinish: oldindan belgilangan bo'lsa nomi, aks holda kodi.
func (a AccountInfo) Ref() string {
	if a.Name != "" {
		return a.Name
	}
	return a.Code
}

// AccountResolver — chart (ChartOfAccountsDef.Name) ichida ref bo'yicha
// hisobni topadi. ref — oldindan belgilangan hisob NOMI, istalgan hisob KODI
// yoki ID (UUID); shu tartibda qidiriladi. Topilmasa — (_, false, nil).
type AccountResolver func(chart, ref string) (AccountInfo, bool, error)

// MetadataAccountResolver — faqat sxemadagi (oldindan belgilangan) hisoblar
// bo'yicha qidiradi: bazaga murojaat yo'q. Dasturda qo'shilgan hisoblarni
// bilmaydi — ular uchun chaqiruvchi (posting) bazadan qurilgan resolver
// beradi.
func MetadataAccountResolver(reg *metadata.SchemaRegistry) AccountResolver {
	return func(chartName, ref string) (AccountInfo, bool, error) {
		chart, ok := reg.ChartsOfAccounts[chartName]
		if !ok {
			return AccountInfo{}, false, fmt.Errorf("noma'lum hisoblar rejasi %q", chartName)
		}
		acc, ok := chart.Account(ref)
		if !ok {
			acc, ok = chart.AccountByCode(ref)
		}
		if !ok {
			low := strings.ToLower(ref)
			for name, a := range chart.Accounts {
				if chart.AccountID(name).String() == low {
					acc, ok = a, true
					break
				}
			}
		}
		if !ok {
			return AccountInfo{}, false, nil
		}
		return AccountInfo{
			ID:               chart.AccountID(acc.Name).String(),
			Name:             acc.Name,
			Code:             acc.Code,
			IsGroup:          acc.IsGroup,
			IsActive:         acc.IsActive,
			RequiredSubconto: append([]string(nil), acc.RequiredSubconto...),
			OffBalance:       acc.OffBalance,
		}, true, nil
	}
}
