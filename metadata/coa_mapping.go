package metadata

// Ко'п Hisoblar Rejasi (Multi-COA) tarjima mexanizmi (§?, CLAUDE.md "Ochiq
// ziddiyatlar" #4, 2026-09-05 hal qilindi).
//
// Muammo: bir nechta parallel ChartOfAccountsDef (masalan milliy + IFRS)
// strukturaviy jihatdan allaqachon mumkin edi (SchemaRegistry.ChartsOfAccounts
// — oddiy map), lekin ular orasida provodka TARJIMA qilish mexanizmi yo'q
// edi. ChartOfAccountsMappingDef shu bo'shliqni to'ldiradi — Document.BasedOn
// naqshiga o'xshab, kichik, qo'shimcha construct sifatida.
//
// Dizayn qarorlari (2026-09-05):
//   - N:1 KARDINALLIK: bitta mapping yozuvida bir nechta manba hisob bitta
//     nishon hisobga tushishi mumkin (masalan milliy COA'dagi 10 ta batafsil
//     subhisob — IFRS'da bitta umumiy hisobga). 1:1 ЕТАРЛИ ЭМАС edi — bu
//     real ko'p-COA holatlarining aksariyati.
//   - MAJBURIY TO'LIQ QAMROV: manba chart'dagi HAR BIR leaf (provodka
//     yoziladigan) hisob albatta biror mapping yozuvida ishtirok etishi
//     SHART — aks holda schema xatosi. Bu "jimgina tarjima qilinmay qolgan
//     provodka" xavfini runtime'gacha kutmasdan, YUKLASH vaqtida ushlaydi.
//   - Har bir yozuv uchun IXTIYORIY TengoScript (Processor'dan farqli,
//     shartsiz majburiy emas — CalculationTypeDef.TengoScript/Document.
//     BasedOn.FillScript'dagi kabi) — oddiy N:1 yetarli bo'lmagan murakkab
//     holatlar uchun (masalan subconto qiymatiga qarab shartli bo'linish).
//     Formula matni saqlanadi, lekin HALI BAJARILMAYDI (xuddi §9/§6.5'dagi
//     kabi — bajarish PostDocument orkestratsiyasi ishi).
//   - Faqat LEAF hisoblar ruxsat etiladi (ham manba, ham nishon tomonida) —
//     guruh hisoblarga provodka yozilmaydi, shuning uchun ularni tarjima
//     qilishning ma'nosi yo'q (xuddi ChartOfAccountsDef.RequiredSubconto'dagi
//     "guruh + required_subconto ma'nosiz" mantig'iga o'xshab).
//   - Runtime (haqiqiy provodka tarjimasi, PostDocument orkestratsiyasi
//     vaqtida) ATAYLAB QURILMAGAN — bu StorageEngine/Business Logic
//     qatlamining vazifasi, §6.1/6.2 bilan bir xil sabab bilan keyinga
//     qoldirilgan.

// AccountMappingDef — bitta mapping yozuvi: bir nechta manba hisob (N) bitta
// nishon hisobga (1) tushadi.
type AccountMappingDef struct {
	SourceNames []string // xom, kamida bitta; Link bosqichida hal qilinadi
	TargetName  string   // xom, majburiy

	sources []*AccountDef
	target  *AccountDef

	// TengoScript — ixtiyoriy, oddiy N:1 nusxalash yetarli bo'lmagan
	// holatlar uchun (masalan subconto asosida shartli mantiq). Matn
	// sifatida saqlanadi, HALI BAJARILMAYDI.
	TengoScript string
}

// Sources — Link'dan keyin, e'lon qilingan tartib bilan manba hisoblar.
func (m AccountMappingDef) Sources() []*AccountDef { return m.sources }

// Target — Link'dan keyin nishon hisob.
func (m AccountMappingDef) Target() (*AccountDef, bool) { return m.target, m.target != nil }

// ChartOfAccountsMappingDef — ikkita ChartOfAccountsDef orasidagi provodka
// tarjima sxemasi: SourceChart'dan TargetChart'ga, bir yo'nalishli.
type ChartOfAccountsMappingDef struct {
	Name            string
	SourceChartName string // xom, Link bosqichida hal qilinadi
	TargetChartName string // xom

	sourceChart *ChartOfAccountsDef
	targetChart *ChartOfAccountsDef

	Entries []AccountMappingDef

	// bySource — Finalize'dan keyin, O(1) qidiruv: manba hisob nomi ->
	// shu hisob kiruvchi mapping yozuvi indeksi (Entries ichida).
	bySource map[string]int
}

// SourceChart — tarjima manbasi (Link'dan keyin).
func (m *ChartOfAccountsMappingDef) SourceChart() *ChartOfAccountsDef { return m.sourceChart }

// TargetChart — tarjima nishoni (Link'dan keyin).
func (m *ChartOfAccountsMappingDef) TargetChart() *ChartOfAccountsDef { return m.targetChart }

// TargetFor — berilgan manba hisob NOMI uchun tarjima yozuvini topadi
// (Finalize'dan keyin, O(1)). To'liq qamrov majburiy bo'lgani uchun,
// SourceChart'dagi har bir leaf hisob uchun bu HAR DOIM topiladi.
func (m *ChartOfAccountsMappingDef) TargetFor(sourceAccountName string) (AccountMappingDef, bool) {
	i, ok := m.bySource[sourceAccountName]
	if !ok {
		return AccountMappingDef{}, false
	}
	return m.Entries[i], true
}
