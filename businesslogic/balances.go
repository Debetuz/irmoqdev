package businesslogic

import (
	"fmt"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// BalanceReader — skript `balances.<Registr>.get(dims)` chaqirganda
// registrning JORIY qoldig'ini o'qiydigan callback (2026-09-16, qoldiq
// nazorati). businesslogic bazani bilmaydi (storage'ni import qilmaydi —
// qarang doc.go, "Decoupled Engine"): o'qishni chaqiruvchi (posting) beradi va
// o'qilgan kalitlarni o'zi eslab qoladi — qulflash va micro-check uchun.
//
// dims — registrning BARCHA o'lchovlari, convertFieldValue'dan o'tgan
// kanonik qiymatlar (Movement.Fields'dagi bilan bir xil shakl — shuning uchun
// qulf kaliti harakat yozgan kalit bilan mos tushadi). Natija — resurs nomi ->
// kanonik decimal matn; qatori yo'q kalit uchun bo'sh map (nol qoldiq).
type BalanceReader func(register string, dims map[string]interface{}) (map[string]string, error)

// BalanceAtReader — sanaga ko'ra qoldiq (2026-12-01, S3): asOf lahzasigacha (u ham kiradi) harakatlar.
type BalanceAtReader func(register string, dims map[string]interface{}, asOf time.Time) (map[string]string, error)

// validateBalanceDims — `balances.<Registr>.get(dims)` argumentini tekshiradi:
// faqat qoldiq registri (turnover registrda 1C'dagidek qoldiq tushunchasi
// yo'q), BARCHA o'lchovlar berilgan, boshqa (resurs/rekvizit/noma'lum) maydon
// yo'q. To'liq kalit talab qilinadi: qisman kalit bo'yicha yig'indi qulflash
// kaliti bilan mos kelmaydi (qulf — to'liq o'lchovlar to'plami bo'yicha).
func validateBalanceDims(r *metadata.RegisterDef, raw map[string]interface{}) (map[string]interface{}, error) {
	if r.Kind != metadata.KindBalance {
		return nil, fmt.Errorf("businesslogic: balances.%s.get: registr turi %q — qoldiq faqat balance registrda bor", r.Name, r.Kind)
	}
	out := make(map[string]interface{}, len(r.Dimensions))
	for name, v := range raw {
		f, ok := r.Dim(name)
		if !ok {
			return nil, fmt.Errorf("businesslogic: balances.%s.get: %q o'lchov emas (faqat o'lchovlar beriladi)", r.Name, name)
		}
		converted, err := convertFieldValue(f, v)
		if err != nil {
			return nil, fmt.Errorf("businesslogic: balances.%s.get: Register.%s.%s: %w", r.Name, r.Name, name, err)
		}
		out[name] = converted
	}
	for _, d := range r.Dimensions {
		if _, ok := out[d.Name]; !ok {
			return nil, fmt.Errorf("businesslogic: balances.%s.get: o'lchov %q berilmagan (barcha o'lchovlar majburiy)", r.Name, d.Name)
		}
	}
	return out, nil
}

// BalanceListRow — `balances.<Registr>.list(filter)` natijasining bir qatori:
// o'lchov qiymatlari (kanonik Go: string, int64, bool, time.Time) va resurslar
// (kanonik decimal matn).
type BalanceListRow struct {
	Dims      map[string]interface{}
	Resources map[string]string
}

// BalanceLister — skript `balances.<Registr>.list(filter)` chaqirganda filtr
// (qism-kalit) bo'yicha BARCHA nolmas qoldiq qatorlarini o'qiydigan callback
// (2026-12-01, FIFO partiyalari). Tartib — registr o'lchovlari tartibida
// (masalan [item, warehouse, batch_date, batch] — partiyalar sana bo'yicha).
// O'qish chaqiruvchida (posting) eslab qolinadi: filtr qulflanadi va qulfdan
// keyin qayta o'qiladi (farq — Smart Retry), xuddi get() kabi.
type BalanceLister func(register string, filter map[string]interface{}) ([]BalanceListRow, error)

// validateBalanceFilter — `balances.<Registr>.list(filter)` argumentini
// tekshiradi: faqat balance registr, faqat o'lchovlar, va filtr qulf kalitining
// BARCHA o'lchovlarini (RegisterDef.LockDims — lock_by yoki hammasi) o'z ichiga
// olishi SHART. Aks holda o'qilgan qatorlar to'plami bitta qulf bilan
// himoyalanmaydi va parallel o'tkazish uni jim o'zgartira oladi.
func validateBalanceFilter(r *metadata.RegisterDef, raw map[string]interface{}) (map[string]interface{}, error) {
	if r.Kind != metadata.KindBalance {
		return nil, fmt.Errorf("businesslogic: balances.%s.list: registr turi %q — qoldiq faqat balance registrda bor", r.Name, r.Kind)
	}
	out := make(map[string]interface{}, len(raw))
	for name, v := range raw {
		f, ok := r.Dim(name)
		if !ok {
			return nil, fmt.Errorf("businesslogic: balances.%s.list: %q o'lchov emas (filtrda faqat o'lchovlar beriladi)", r.Name, name)
		}
		converted, err := convertFieldValue(f, v)
		if err != nil {
			return nil, fmt.Errorf("businesslogic: balances.%s.list: Register.%s.%s: %w", r.Name, r.Name, name, err)
		}
		out[name] = converted
	}
	for _, n := range r.LockDims() {
		if _, ok := out[n]; !ok {
			return nil, fmt.Errorf("businesslogic: balances.%s.list: filtrda %q o'lchovi berilmagan — filtr qulf kalitini (lock_by: %v) to'liq qamrashi shart; qism-kalit bo'yicha o'qish uchun registrda lock_by e'lon qiling", r.Name, n, r.LockDims())
		}
	}
	return out, nil
}
