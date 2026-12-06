package metadata

import "time"

// ProcessorDef — Обработка (Data Processor, §8.2). DocumentDef'ga o'xshaydi
// (Params — CatalogDef.Attributes/DocumentDef.HeaderFields bilan bir xil
// FieldDef mexanizmi, bitta Tengo skripti), lekin TUBDAN farq qiladi: bazada
// HECH QACHON saqlanmaydi — na jadval, na qator. Faqat ma'lum vazifani bir
// martalik bajaruvchi algoritm (Excel import, ommaviy tahrirlash).
//
// Params — kirish parametrlari: UI forma shulardan avtomatik generatsiya
// qilinadi (masalan fayl yo'li, maqsad katalog, sana oralig'i). TengoScript —
// majburiy (Processor'ning butun mazmuni shu skriptda): u boshqa
// obyektlarning skriptlaridan farqli, hech qanday shartga bog'liq emas —
// har doim talab qilinadi.
type ProcessorDef struct {
	Name        string
	Synonyms    LocalizedString
	Params      []FieldDef
	TengoScript string
	// Background — fon ishi (2026-12-07): ishga tushirish darhol ish (job) identifikatorini qaytaradi, skript
	// alohida bajariladi, `progress(...)` bilan holatini bildiradi, foydalanuvchi bekor qila oladi.
	Background bool
	// Timeout — fon ishining vaqt chegarasi (0 - DefaultBackgroundTimeout). Oddiy ishlovda berilmaydi.
	Timeout time.Duration

	paramMap map[string]FieldDef // O(1) lookup, Link'dan keyin quriladi
}

// DefaultBackgroundTimeout / MaxBackgroundTimeout — fon ishlovining standart va eng katta vaqt chegarasi.
const (
	DefaultBackgroundTimeout = time.Hour
	MaxBackgroundTimeout     = 24 * time.Hour
)

// RunTimeout — fon ishlovining amaldagi vaqt chegarasi.
func (p *ProcessorDef) RunTimeout() time.Duration {
	if p.Timeout > 0 {
		return p.Timeout
	}
	return DefaultBackgroundTimeout
}

// Param — kirish parametrini nomi bo'yicha O(1) topadi.
func (p *ProcessorDef) Param(name string) (FieldDef, bool) {
	f, ok := p.paramMap[name]
	return f, ok
}
