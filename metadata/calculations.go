package metadata

// Ish haqi va murakkab hisob-kitoblar (§9): План видов расчета (ПВР) va
// Регистр расчета.
//
// Bu — Buxgalteriya yadrosiga (accounting.go) OPPOZIT muammoni yechadi: u
// yerda "qaysi hisobga qaysi subconto majburiy" statik edi, bu yerda esa
// "qaysi hisob-kitob turi qaysi birini davr kesishganda SIQIB CHIQARADI"
// (Вытесняющие виды расчета) — dinamik ustuvorlik grafigi.
//
// MUHIM (§9 skopi, 2026-08-21 qarori, TengoScript 2026-08-21'da qo'shildi):
// hisob-kitob turlari, ularning siqib chiqarish grafigi VA (ixtiyoriy)
// formula matni (.tengo) e'lon qilinadi — lekin formula HALI BAJARILMAYDI,
// faqat matn sifatida saqlanadi (xuddi Document.TengoScript/Processor.
// TengoScript kabi — bajarish PostDocument orkestratsiyasi ishi).
// Quyidagilar ATAYLAB QURILMAGAN, PostDocument orkestratsiyasidan keyinga
// qoldirilgan (§6.1/6.2 bilan bir xil sabab):
//   - Kesishishlarni (davr ustma-ust tushishi) avtomatik aniqlash (runtime).
//   - Window Function orqali bazaviy davr qiymatlarini tezkor yig'ish
//     (StorageEngine).
//   - Formula skriptining o'zini BAJARISH (runtime, Tengo interpretatori).
//   - Grafikda sikl (cycle) borligini tekshirish — 2026-09-05'da QO'SHILDI
//     (loader.go, link() bosqichi, 3-holatli DFS; ChartOfAccounts'dagi
//     bitta-ota daraxtidan farqli, bu umumiy yo'naltirilgan graf).
//
// Shuningdek "Bazaviy davr" (базовые виды расчета — formulada boshqa turlarning
// oldingi natijalariga tayanish) ro'yxati HAM hozircha e'lon qilinmaydi — §9
// matnida faqat "Вытесняющие" grafigi sxema sifatida so'ralgan edi.

// CalculationTypeDef — bitta hisob-kitob turi (masalan "Oklad", "Bemorlik
// varag'i", "Ta'til").
type CalculationTypeDef struct {
	Name     string
	Synonyms LocalizedString

	// Prorate — yozuv summasi amal qilish davri ichidagi HAQIQIY (siqib chiqarilmagan) qismga mutanosib hisoblanadi
	// (Перерасчет, 2026-10-02): `POST .../recalculate` farqni tuzatish yozuvi sifatida yozadi.
	Prorate bool

	// Displaces — shu chart ichidagi boshqa hisob-kitob turlari nomlari:
	// ularning amal qilish davri shu tur bilan kesishsa, ULAR siqib chiqariladi
	// (masalan "Bemorlik varag'i" "Oklad"ni siqib chiqaradi).
	Displaces []string // xom, Link bosqichida hal qilinadi
	displaces []*CalculationTypeDef

	// TengoScript — hisob-kitob formulasi (§9, "Мантиқ ва Формулалар").
	// IXTIYORIY (Processor'dan farqli, shartsiz majburiy emas) — hisob-kitob
	// turi formulasiz ham e'lon qilinishi mumkin (masalan faqat Вытесняющие
	// grafigi uchun; formula keyinroq, alohida qadamda qo'shiladi).
	TengoScript string
}

// DisplacesDefs — shu tur siqib chiqaradigan boshqa turlar (Link'dan keyin,
// e'lon qilingan tartib bilan).
func (c *CalculationTypeDef) DisplacesDefs() []*CalculationTypeDef { return c.displaces }

// ChartOfCalculationsDef — План видов расчета (ПВР): hisob-kitob turlari
// ro'yxati va ularning siqib chiqarish grafigi.
type ChartOfCalculationsDef struct {
	Name     string
	Synonyms LocalizedString
	Types    map[string]*CalculationTypeDef // key = Name

	order []string // deterministik (nom) tartib
}

// Type — hisob-kitob turini nomi bo'yicha O(1) topadi.
func (c *ChartOfCalculationsDef) Type(name string) (*CalculationTypeDef, bool) {
	t, ok := c.Types[name]
	return t, ok
}

// Prorates - qayta hisoblaş tuzatiş yozadigan tur bormi.
func (c *ChartOfCalculationsDef) Prorates() bool {
	for _, t := range c.Types {
		if t.Prorate {
			return true
		}
	}
	return false
}

// OrderedTypes — nom bo'yicha saralangan, deterministik ro'yxat.
func (c *ChartOfCalculationsDef) OrderedTypes() []*CalculationTypeDef {
	out := make([]*CalculationTypeDef, 0, len(c.order))
	for _, n := range c.order {
		out = append(out, c.Types[n])
	}
	return out
}

// CalculationRegisterDef — Регистр расчета. AccountingRegisterDef'ga o'xshab
// oddiy RegisterDef'dan MUSTAQIL: implicit ustunlari bor —
//
//	calculation_type              — Ref -> shu registr bog'langan ChartOfCalculations
//	period_start, period_end      — amal qilish davri (Период действия)
//	registration_period           — ro'yxatga olish davri (Период регистрации,
//	                                 amal qilish davridan MUSTAQIL — retroaktiv
//	                                 qayta hisoblash vaqtini boshqarish uchun)
//
// Bular Go tomonidan qat'iy modellashtiriladi, YAML'da e'lon QILINMAYDI va
// foydalanuvchi Resources/Attributes'da shu nomlarni ishlata olmaydi — xuddi
// AccountingRegisterDef'dagi debit_account/credit_account/subconto_dt/subconto_ct
// kabi.
type CalculationRegisterDef struct {
	Name      string
	Synonyms  LocalizedString
	ChartName string // xom, Link'da hal qilinadi
	chart     *ChartOfCalculationsDef

	// DisplaceBy — siqib chiqarish guruhlanadigan rekvizitlar (masalan xodim): bir xil qiymatli yozuvlar
	// o'rtasida davr kesishsa Displaces grafi qo'llanadi. Bo'sh — barcha rekvizitlar bo'yicha.
	DisplaceBy []string

	// Resources — hisoblangan qiymatlar (masalan summa, kunlar soni). Faqat
	// son (int | decimal) — qolgan registrlar bilan bir xil resurs intizomi.
	Resources  []FieldDef
	Attributes []FieldDef

	resMap  map[string]FieldDef
	attrMap map[string]FieldDef
}

// Chart — shu registr bog'langan ПВР (Link'dan keyin).
func (r *CalculationRegisterDef) Chart() *ChartOfCalculationsDef { return r.chart }

// Res — resursni nomi bo'yicha O(1) topadi.
func (r *CalculationRegisterDef) Res(name string) (FieldDef, bool) {
	f, ok := r.resMap[name]
	return f, ok
}

// Attr — rekvizitni nomi bo'yicha O(1) topadi.
func (r *CalculationRegisterDef) Attr(name string) (FieldDef, bool) {
	f, ok := r.attrMap[name]
	return f, ok
}

// implicitCalculationColumns — CalculationRegisterDef'ning Resources/Attributes'ida
// ishlatib bo'lmaydigan, engine o'zi qo'shadigan ustunlar.
var implicitCalculationColumns = map[string]struct{}{
	"calculation_type": {}, "period_start": {}, "period_end": {}, "registration_period": {}, "source_id": {},
}
