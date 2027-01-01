package metadata

import "github.com/google/uuid"

// Buxgalteriya yadrosi (Accounting Engine).
//
// 1С ning "3 ta subconto" cheklovini olib tashlash uchun bu qatlam alohida
// modellashtirilgan — oddiy RegisterDef (statik Dimensions ro'yxati) bilan
// ifodalanmaydi, chunki:
//
//  1. Har provodka ikkita hisobga (Debet/Kredit) ega, va
//  2. Har hisobga BOG'LIQ (polimorf) subconto to'plami bor — hisob o'zgarsa,
//     talab qilinadigan subconto turlari ham o'zgaradi.
//
// Uch yangi obyekt turi:
//   - SubcontoTypeDef      — subconto turi: qaysi spravochnik/hujjatlarga ref
//     bo'lishi mumkinligini belgilaydi (POLIMORF: bir nechta maqsad mumkin).
//   - ChartOfAccountsDef   — hisoblar rejasi: ierarxik hisoblar ro'yxati, har
//     biriga majburiy subconto turlari biriktirilgan.
//   - AccountingRegisterDef — provodka registri (Buxgalteriya registri).
//     RegisterDef'dan MUSTAQIL.
//
// MUHIM: bu yerda faqat SXEMA (qaysi hisobga qaysi subconto majburiy) bor.
// Haqiqiy provodka yozilayotganda (runtime, POST vaqtida) hisob qiymati va
// unga mos subconto'larning shu sxemaga mosligini QATTIY tekshirish — Business
// Logic / Tengo qatlamining vazifasi (hali qurilmagan, "Hali ochiq" bo'limiga
// qarang). subconto_dt/subconto_ct DB'da JSON(B) sifatida saqlanadi, lekin bu
// faqat SERIALIZATSIYA formati — mazmuni schemasiz emas.

// SubcontoTypeDef — subconto turi. 1С'dagi "составной тип" mantig'iga mos:
// bitta subconto turi bir nechta spravochnik/hujjatga ishora qilishi mumkin
// (masalan "Kontragentlar" turi HAM Catalog.Counterparties'ga HAM
// Catalog.Contracts'ga ishora qila oladi).
type SubcontoTypeDef struct {
	Name string
	// Synonyms (2026-12-01) - ko'rinadigan nom tilma-til; yo'q bo'lsa UI yagona ma'lumotnoma sinonimini oladi.
	Synonyms    LocalizedString
	AllowedRefs []string // xom: ["Catalog.X", "Document.Y"], Link'da hal qilinadi

	allowedTargets []any // Link'dan keyin: *CatalogDef / *DocumentDef aralash
}

// Accepts — berilgan pointer (*CatalogDef yoki *DocumentDef) shu subconto
// turi uchun ruxsat etilgan maqsadlardan biri ekanini tekshiradi. Business
// Logic qatlami POST vaqtida shuni chaqiradi.
func (s *SubcontoTypeDef) Accepts(target any) bool {
	for _, t := range s.allowedTargets {
		if t == target {
			return true
		}
	}
	return false
}

// AllowedTargets — Link'dan keyin, ruxsat etilgan barcha nishonlar (tartib
// AllowedRefs bilan bir xil).
func (s *SubcontoTypeDef) AllowedTargets() []any { return s.allowedTargets }

// AccountDef — hisoblar rejasidagi bitta hisob (guruh yoki leaf).
type AccountDef struct {
	Name     string // identifikator (masalan "10_01")
	Code     string // ko'rinadigan kod (masalan "10.01") — identifikator emas
	Title    string
	IsGroup  bool // true — faqat guruh, unga PROVODKA YOZILMAYDI
	IsActive bool // yaroqsiz bo'lsa true (default: true, agar ko'rsatilmasa)

	ParentName string // xom, bo'sh bo'lishi mumkin (ildiz hisob)
	parent     *AccountDef
	children   []*AccountDef

	// RequiredSubconto — TARTIB muhim (1С'dagi "виды субконто" tartibiga mos,
	// provodka validatsiyasi va UI shu tartibga tayanadi).
	RequiredSubconto []string // xom: SubcontoTypeDef nomlari
	requiredSubconto []*SubcontoTypeDef

	// OffBalance - balansdan taşqari hisob (ijaradagi mulk, saqlaşga olingan tovar): provodkada boşqa tomoni bölmasligi
	// mumkin, balans hisobi bilan korrespondensiya qilmaydi. Guruhdagi belgi ostidagi hammasiga ötadi (Link).
	OffBalance bool
	offBalance *bool // xom: YAML'da yozilgani
}

// Parent — ota hisob (bo'lsa).
func (a *AccountDef) Parent() (*AccountDef, bool) { return a.parent, a.parent != nil }

// Children — shu hisobning bevosita bolalari.
func (a *AccountDef) Children() []*AccountDef { return a.children }

// RequiredSubcontoDefs — Link'dan keyin, e'lon qilingan tartib bilan.
func (a *AccountDef) RequiredSubcontoDefs() []*SubcontoTypeDef { return a.requiredSubconto }

// IsLeaf — shu hisobga provodka yozish mumkinmi (guruh emasmi).
func (a *AccountDef) IsLeaf() bool { return !a.IsGroup }

// ChartOfAccountsDef — hisoblar rejasi: barcha hisoblar, ierarxiya bilan.
type ChartOfAccountsDef struct {
	Name     string
	Synonyms LocalizedString
	Accounts map[string]*AccountDef // key = Name

	byCode map[string]*AccountDef
	order  []string // deterministik (kod, keyin nom) tartib — DDL/hash uchun

	kept    bool // belgilar bazadagidek qoldirilgan (KeepOffBalance)
	offKept bool // şunda bazada balansdan taşqari hisob bor (dasturda qöşilgani ham)
}

// Account — nomi bo'yicha O(1) topadi.
func (c *ChartOfAccountsDef) Account(name string) (*AccountDef, bool) {
	a, ok := c.Accounts[name]
	return a, ok
}

// HasOffBalance - rejada balansdan taşqari hisob bormi. Yöq bölsa hisoblar jadvalida ustun ham, provodkada böş tomon
// ham yöq: jadvallar va qoidalar avvalgidek.
func (c *ChartOfAccountsDef) HasOffBalance() bool {
	if c.offKept {
		return true
	}
	for _, a := range c.Accounts {
		if a.OffBalance {
			return true
		}
	}
	return false
}

// DeclaresOffBalance - SXEMADA kamida bitta hisob balansdan taşqari deb yozilganmi. HasOffBalance dan farqi: belgilar bazadagidek
// qoldirilgan bölsa ham javob özgarmaydi. Yöq bölsa keyingi "▶" hamma belgini oladi.
func (c *ChartOfAccountsDef) DeclaresOffBalance() bool {
	for _, a := range c.Accounts {
		if a.offBalance != nil && *a.offBalance {
			return true
		}
	}
	return false
}

// KeepOffBalance - belgilar bazadagidek qoladi: sxemadagisi hali yozilmagan yoki eski provodka tufayli rad etilgan. marks -
// hisob ID si -> belgi (nil - bazada ustun yöq). Bazada hali yöq hisob otasining belgisini oladi. Belgisi farq qilgan
// hisoblarning kodi qaytadi. Reyestr hali hamma uçun oçilmagan paytda çaqiriladi: qulf yöq.
func (c *ChartOfAccountsDef) KeepOffBalance(marks map[string]bool) []string {
	var mark func(a *AccountDef) bool
	mark = func(a *AccountDef) bool {
		if off, ok := marks[c.AccountID(a.Name).String()]; ok || marks == nil {
			return off
		}
		if a.parent != nil {
			return mark(a.parent)
		}
		return a.OffBalance
	}
	var differ []string
	for _, a := range c.OrderedAccounts() {
		if off := mark(a); off != a.OffBalance {
			a.OffBalance = off
			differ = append(differ, a.Code)
		}
	}
	c.kept = len(differ) > 0
	for _, off := range marks {
		c.offKept = c.offKept || off
	}
	return differ
}

// Kept - sxemadagi belgilar bazadagidan farq qildi va bazadagilari qoldirildi (KeepOffBalance).
func (c *ChartOfAccountsDef) Kept() bool { return c.kept }

// AccountByCode — ko'rinadigan kod bo'yicha O(1) topadi.
func (c *ChartOfAccountsDef) AccountByCode(code string) (*AccountDef, bool) {
	a, ok := c.byCode[code]
	return a, ok
}

// chartAccountUUIDNamespace — `chart_<Nom>` jadvalidagi hisob qatorlarining
// `id` (UUID PRIMARY KEY, qarang storage/postgres/ddl.go, chartDDL) ustuni
// uchun DETERMINISTIK identifikatorlar hosil qilishning MUZLATILGAN asosi
// (RFC 4122 UUIDv5 "namespace", 2026-09-05 qarori — qarang CLAUDE.md,
// "Bosqich B — AccountingRegister"). Bir marta hisoblab QOTIRILGAN literal:
//
//	uuid.NewSHA1(uuid.NameSpaceURL, []byte("https://github.com/Debetuz/irmoqdev/chart-of-accounts"))
//
// DIQQAT: bu qiymatni O'ZGARTIRISH — barcha mavjud ledger_* yozuvlarining
// debit_account/credit_account FK'larini "yetim" (referentsial jihatdan
// noto'g'ri) qoldiradi. Hech qachon o'zgartirilmasin.
var chartAccountUUIDNamespace = uuid.MustParse("6d1e3d1b-e4ae-561b-b566-22746371c3ba")

// AccountID — shu hisoblar rejasidagi `accountName` nomli hisobning
// storage darajasidagi (chart_<Nom> jadvali, `id` ustuni VA ledger_<Nom>
// jadvalidagi debit_account/credit_account FK'lari) barqaror identifikatori.
//
// ATAYLAB deterministik (ChartOfAccountsDef.Name + AccountDef.Name'dan
// UUIDv5 orqali hisoblanadi) — HECH QANDAY bazaga murojaatsiz, istalgan
// qatlamda (seed yozuvchi, posting, kelajakdagi SQLite backend) BIR XIL
// natija beradi. Bu — ChartOfAccounts qatorlarini boshqa StorageEngine
// obyektlaridan (Catalog, Document) FARQLI qiladi: ular UUIDv7 (tasodifiy,
// vaqt tartibli, `posting`/`document` paketlarida) bilan yaratiladi, chunki
// ular FOYDALANUVCHI MA'LUMOTI (runtime'da yaratiladi/o'chiriladi); Hisoblar
// rejasi esa SXEMANING O'ZI (YAML'da e'lon qilinadi, deploy vaqtida
// "seed" qilinadi — qarang storage/postgres/seed.go) — shuning uchun uning
// identifikatori sxema bilan BIR XIL, barqaror manbadan kelishi tabiiy.
//
// accountName mavjud/mavjud emasligi BU YERDA tekshirilmaydi (chaqiruvchi
// — masalan businesslogic.extractAccount yoki seed.go — buni ALLAQACHON
// Account(name) orqali tasdiqlagan bo'lishi kutiladi); mavjud bo'lmagan
// nom uchun ham (hech kim ishlatmaydigan) bir xil, hisoblab bo'ladigan
// UUID qaytadi — bu funksiyaning o'zi xato qaytarmaydigan qilib ATAYLAB
// soddalashtirilgan.
func (c *ChartOfAccountsDef) AccountID(accountName string) uuid.UUID {
	return uuid.NewSHA1(chartAccountUUIDNamespace, []byte(c.Name+"/"+accountName))
}

// OrderedAccounts — kod (keyin nom) bo'yicha saralangan, deterministik ro'yxat.
func (c *ChartOfAccountsDef) OrderedAccounts() []*AccountDef {
	out := make([]*AccountDef, 0, len(c.order))
	for _, n := range c.order {
		out = append(out, c.Accounts[n])
	}
	return out
}

// AccountingRegisterDef — Provodka registri (Buxgalteriya registri).
//
// Oddiy RegisterDef'dan ATAYLAB mustaqil: statik Dimensions ro'yxati o'rniga
// har yozuvda ikkita hisobga (Debet/Kredit) va hisobga BOG'LIQ (polimorf)
// subconto to'plamiga ega — bu narsa statik FieldDef ro'yxati bilan
// ifodalanmaydi.
//
// Har bir yozuv (movement) quyidagi implicit ustunlarga ega — булар Go
// tomonidan qat'iy modellashtiriladi, YAML'da e'lon QILINMAYDI va foydalanuvchi
// Resources/Attributes'da shu nomlarni ishlata olmaydi:
//
//	debit_account, credit_account   — Ref → shu registr bog'langan ChartOfAccounts
//	subconto_dt, subconto_ct        — kanonik (barqaror kalitli) JSON; Go
//	                                   tomonidan seriализация qilinadi, Tengo'ga
//	                                   erkin JSON yozish huquqi berilmaydi
type AccountingRegisterDef struct {
	Name      string
	Synonyms  LocalizedString
	ChartName string // xom, Link'da hal qilinadi
	chart     *ChartOfAccountsDef

	// Resources — statik, har yozuv uchun bir xil sonli ustunlar (masalan
	// amount). Faqat son (int | decimal) — qolgan registrlar bilan bir xil
	// resurs intizomi.
	Resources []FieldDef
	// Attributes — statik qo'shimcha maydonlar (masalan valyuta, asos hujjat).
	Attributes []FieldDef

	// Totals — ixtiyoriy jamlanmalar (2026-09-19): `totals: {enabled: true}`.
	// Yoqilsa `ltotals_<Nom>` jadvali (hisob x subconto x oy (UTC) x oylik
	// debet/kredit aylanmasi) yuritiladi — qoldiq va aylanma-saldo shu jadvaldan
	// va oy "dumi"dan o'qiladi. pay-as-you-go: yoqilmasa jadval yaratilmaydi.
	Totals bool

	resMap  map[string]FieldDef
	attrMap map[string]FieldDef
}

// Chart — shu registr bog'langan hisoblar rejasi (Link'dan keyin).
func (r *AccountingRegisterDef) Chart() *ChartOfAccountsDef { return r.chart }

// Res — resursni nomi bo'yicha O(1) topadi.
func (r *AccountingRegisterDef) Res(name string) (FieldDef, bool) {
	f, ok := r.resMap[name]
	return f, ok
}

// Attr — rekvizitni nomi bo'yicha O(1) topadi.
func (r *AccountingRegisterDef) Attr(name string) (FieldDef, bool) {
	f, ok := r.attrMap[name]
	return f, ok
}

// implicitAccountingColumns — AccountingRegisterDef'ning Resources/Attributes'ida
// ishlatib bo'lmaydigan, engine o'zi qo'shadigan ustunlar.
var implicitAccountingColumns = map[string]struct{}{
	"debit_account": {}, "credit_account": {},
	"subconto_dt": {}, "subconto_ct": {},
}
