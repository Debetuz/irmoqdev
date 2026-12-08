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
	// Result — natija jadvali ustunlari (2026-12-08). Berilsa ishlov ikki bosqichli: avval "o'qish" (preview:
	// skript `result.add(key, {...})` bilan qatorlarni ko'rsatadi, hech narsa yozilmaydi), foydalanuvchi
	// qatorlarni belgilaydi, so'ng "bajarish" - skript qayta ishlaydi va `selected(key)` belgilanganlarni beradi.
	Result []FieldDef
	// AITool — SI asbobi (2026-12-08, IRMOQ 0.29): nil - SI bu ishlovni chaqira olmaydi.
	AITool *ProcessorAITool

	paramMap map[string]FieldDef // O(1) lookup, Link'dan keyin quriladi
}

// ProcessorAITool — `ai_tool: {description, mode}`: SI yordamchi ishlovni asbob sifatida chaqiradi.
// Mode "read" - SI o'zi bajaradi, ishlov bazaga yozmasligi kerak (yozmoqchi bo'lsa natija rad etiladi);
// "write" - SI faqat amal TAYYORLAYDI (natija jadvali bo'lsa o'qish bosqichi bilan), bajarish foydalanuvchining
// "Tasdiqlash" tugmasi bilan, odatdagi ishga tushirish yo'li orqali.
type ProcessorAITool struct {
	Description string
	Mode        string
}

// AI tool rejimlari.
const (
	AIToolRead  = "read"
	AIToolWrite = "write"
)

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

// Natija qatori holatlari (2026-12-08, ishlovning `result:` jadvali): new - yangi (standart belgilangan),
// exists - bazada bor (belgilanmagan), attention - e'tibor kerak (belgilangan, "Только требующие внимания"
// filtri), error - bajarib bo'lmaydi (belgilab bo'lmaydi, `selected(key)` doim false).
const (
	ResultStatusNew       = "new"
	ResultStatusExists    = "exists"
	ResultStatusAttention = "attention"
	ResultStatusError     = "error"
)

// ResultStatuses — ruxsat etilgan holatlar.
var ResultStatuses = []string{ResultStatusNew, ResultStatusExists, ResultStatusAttention, ResultStatusError}

// ResultField — natija jadvali ustuni nomi bo'yicha.
func (p *ProcessorDef) ResultField(name string) (FieldDef, bool) {
	for _, f := range p.Result {
		if f.Name == name {
			return f, true
		}
	}
	return FieldDef{}, false
}
