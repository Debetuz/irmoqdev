// Package metadata IRMOQ platformasining 1-qatlami: In-Memory Metadata Schema.
//
// Bu paket faqat "nima yozish kerak"ni biladi: sxema, tiplar, validatsiya,
// obyektlar orasidagi bog'lanishlar. SQL sintaksisi, tranzaksiya, dialekt —
// bularning hech biri bu yerda yo'q (ular StorageEngine'ning ishi).
//
// Yuklash ikki bosqichli: Parse -> Link. Link bosqichida topilmagan har qanday
// havola serverni darhol (fail-fast) yiqitadi, runtime'da emas.
package metadata

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Debetuz/irmoqdev/formula"
)

// DataType — sxema darajasidagi neytral tip. DB tipiga (numeric, varchar, uuid...)
// aylantirish StorageEngine'ning vazifasi.
type DataType uint8

const (
	TypeUnknown DataType = iota
	TypeString
	TypeInt64
	TypeDecimal
	TypeBool
	TypeTimestamp
	TypeUUID
	TypeRef
	TypeEnum
)

var typeNames = map[DataType]string{
	TypeUnknown:   "unknown",
	TypeString:    "string",
	TypeInt64:     "int",
	TypeDecimal:   "decimal",
	TypeBool:      "bool",
	TypeTimestamp: "timestamp",
	TypeUUID:      "uuid",
	TypeRef:       "ref",
	TypeEnum:      "enum",
}

var typeByName = func() map[string]DataType {
	m := make(map[string]DataType, len(typeNames))
	for t, n := range typeNames {
		if t != TypeUnknown {
			m[n] = t
		}
	}
	// qulaylik uchun taqiqlanmagan sinonimlar
	m["int64"] = TypeInt64
	m["integer"] = TypeInt64
	m["boolean"] = TypeBool
	m["datetime"] = TypeTimestamp
	return m
}()

func (t DataType) String() string {
	if n, ok := typeNames[t]; ok {
		return n
	}
	return fmt.Sprintf("DataType(%d)", uint8(t))
}

// ParseDataType matnli tip nomini DataType'ga aylantiradi.
func ParseDataType(s string) (DataType, bool) {
	t, ok := typeByName[s]
	return t, ok
}

// IsNumeric — resurs sifatida ishlatilishi mumkin bo'lgan tiplar.
func (t DataType) IsNumeric() bool { return t == TypeInt64 || t == TypeDecimal }

// IsDimensionable — registr o'lchovi (Dimension) sifatida ishlatilishi mumkin
// bo'lgan tiplar. Faqat DISKRET tiplarga ruxsat: UUID, Int64, String, Timestamp,
// Bool, Ref (Ref — DB darajasida UUID FK bo'lgani uchun diskret hisoblanadi).
//
// TypeDecimal ATAYLAB chiqarib tashlangan: qat'iy qaror (2026-08-20, muzlatilgan).
// Sabab — ikki qatlamli xavf:
//  1. Tenglik: DECIMAL(p,s) qiymatlarini "=" bo'yicha solishtirish trailing-zero
//     va scale normalizatsiyasi tufayli register/DB motoriga qarab beqaror bo'lishi
//     mumkin — GROUP BY / composite index bo'yicha noaniq guruhlash xavfi.
//  2. Deterministic Lock Ordering: lock kaliti = dim qiymatlaridan hash. Decimal
//     qiymat hash'ga kirsa, xuddi shu miqdorning ikki xil matnli/ikkilik ko'rinishi
//     (masalan "10.50" va "10.5000") boshqa hash berib, deadlock nazariy nolga
//     tushishi kafolatlanmay qoladi.
func (t DataType) IsDimensionable() bool {
	switch t {
	case TypeUUID, TypeInt64, TypeString, TypeTimestamp, TypeBool, TypeRef, TypeEnum:
		return true
	default:
		return false
	}
}

// FieldDef — har qanday maydon (rekvizit, o'lchov, resurs) ta'rifi.
//
// MUHIM: resolved maydoni Link bosqichida to'ldiriladi. Shu sababli barcha
// lookup map'lar (attrMap, dimMap, ...) FAQAT Link tugagandan keyin quriladi —
// aks holda map ichidagi nusxalarda resolved bo'sh qolib ketadi.
type FieldDef struct {
	Name string
	// ID — ustuvor (barqaror) identifikator (2026-09-26, OneBase'dagi field-id
	// restructuring'idan ilhomlangan, TORROQ ko'lamda — qarang storage/postgres/
	// migrate.go, storage/sqlite/migrate.go). IXTIYORIY: bo'sh bo'lsa (standart),
	// maydon FAQAT qo'shiladigan deb hisoblanadi — nomi o'zgarsa eski ustun
	// "yetim" qoladi (avvalgi, hamon amaldagi xatti-harakat). `id:` berilsa,
	// nomi keyinchalik o'zgarganda ham storage migratsiyasi ustunni QAYTA
	// NOMLAYDI (ma'lumot saqlanadi) — chunki `irmoq_schema_fields` xaritasida
	// shu id qaysi ustunga tegishli ekani eslab qolinadi. Faqat Catalog
	// atributlari va Document sarlavha/tabel qism maydonlarida ma'noli
	// (migratsiya faqat shu ikkitasini qamraydi).
	ID string
	// Synonyms — ko'rinadigan nom tillar bo'yicha (2026-09-19, qarang synonyms.go).
	Synonyms  LocalizedString
	Type      DataType
	RefTarget string   // xom: "Catalog.Items" yoki "Document.*" — Link bosqichida hal qilinadi
	Refs      []string // P10: tarkibiy hujjat havolasi ("refs: [Document.Sale, Document.ServiceAct]")
	resolved  any      // Link'dan keyin: *CatalogDef, *DocumentDef yoki "Document.*"
	Length    int
	Precision int
	Scale     int
	IsIndexed bool
	// Optional — ixtiyoriy maydon (2026-12-01, Savdo: izoh): yaratishda berilmasa
	// yoki bo'sh bo'lsa "" saqlanadi, UI majburiy deb talab qilmaydi. Hozircha
	// faqat string (ustun NOT NULL qoladi, NULL semantikasi kerak emas).
	Optional bool
	// DefaultConstant — yangi hujjat/element formasida maydon shu konstanta qiymati
	// bilan to'ldiriladi (2026-12-01; faqat UI, saqlashda tekshirilmaydi). Konstanta
	// turi va havolasi maydonnikiga teng bo'lishi shart (Link tekshiradi).
	DefaultConstant string
	// Multiline — ko'p qatorli matn (2026-12-01; izoh, manzil): faqat string, formada textarea.
	Multiline bool
	// AutoSingle — 1C "Несколько организаций" (2026-12-06): faqat `ref: Catalog.X`. Ma'lumotnomada aynan
	// bitta faol (o'chirishga belgilanmagan, guruh emas) element bo'lsa, forma uni yangi yozuvga o'zi qo'yadi
	// va maydonni yashiradi (qiymat baribir saqlanadi). 0 yoki 2+ element, yoki yozuvda boshqa qiymat bo'lsa -
	// maydon odatdagidek. Faqat interfeys; bazaga va API tekshiruviga ta'siri yo'q.
	AutoSingle bool
	// NonNegative — qoldiq registri resursi uchun (2026-12-19, nonnegative.go): true - qoldiq manfiy bo'lishi
	// mumkin emas (tovar, kassa), false - mumkin (qarzlar) va bu ongli tanlov, nil - e'lon qilinmagan (`irmoq check`
	// maslahat beradi). Platforma uni har yozuvda (o'tkazish, bekor qilish) tekshiradi.
	NonNegative *bool
	// NonNegativeUnless — `non_negative: {unless: <konstanta>}` (2026-12-19): bool konstanta yoqilgan bo'lsa tekshiruv
	// o'chadi (1C UT "Контролировать остатки" sozlamasi kabi - mijoz administratori dasturda tanlaydi). Bo'sh - shartsiz.
	NonNegativeUnless string
	// NonNegativeUnlessDefault — o'sha konstantaning `default` qiymati (yuklashda yoziladi; konstanta bazada hali
	// saqlanmagan bo'lsa shu ishlatiladi).
	NonNegativeUnlessDefault bool
	// DeadlineWarn — muddat maydoni (2026-12-17, deadline.go): sana maydonida muddatgaça şuncha daqiqa qolsa
	// sariq, ötgan bo'lsa qizil. 0 - yo'q. Faqat interfeys.
	DeadlineWarn int
	// Format — string maydonning ko'rinishi (B69): FormatImage - rasm (qiymat - rasm identifikatori, mazmuni
	// irmoq_attachments da), FormatRichText - formatlangan matn (xavfsiz HTML qismi, server tozalaydi).
	Format string
	// GroupOptional — ierarxik ma'lumotnoma guruhida bo'sh bo'lishi mumkin (2026-12-01): nom maydonidan
	// boshqa majburiy rekvizitlar. Bazada ustun bo'sh qabul qiladi; element uchun majburiylikni API tekshiradi.
	GroupOptional bool

	// Values — §12.2 "Перечисления": faqat Type == TypeEnum uchun, qat'iy
	// ruxsat etilgan qiymatlar ro'yxati (e'lon qilingan tartibda). MAHALLIY —
	// Document.States'ga o'xshab, har maydon o'z ro'yxatini e'lon qiladi;
	// bir nechta maydon orasida QAYTA ISHLATILADIGAN, nomlangan enum
	// (masalan "ChartOfCharacteristics"ga o'xshash mustaqil kind) 2026-08-21
	// qarori bilan ATAYLAB qurilmadi — hozircha shunga extiyoj yo'q edi.
	// Pattern (B61) — string qiymat formati: anchorli (^...$) RE2 ifoda; yozishda tekshiriladi (CheckPattern).
	Pattern        string
	PatternMessage LocalizedString
	pattern        *regexp.Regexp
	Values         []string
	// ValueSynonyms — enum qiymati -> ko'rinadigan nom (tillar bo'yicha); faqat
	// TypeEnum uchun, kalitlar Values'da bo'lishi shart (2026-09-19).
	ValueSynonyms map[string]LocalizedString
	// ChoiceFilter — tanlov cheklovi (2026-10-01, OneBase `choice_filter` tajribasi): faqat type: ref
	// (Catalog; 0.44 dan ChartOfAccounts - faqat in_hierarchy) maydon uchun. Shartlar VA bilan birlashadi: UI tanlov ro'yxatida faqat shartga mos
	// elementlarni ko'rsatadi. FAQAT interfeys yordamchisi — saqlashda tekshirilmaydi (qoidaning
	// o'zi, agar kerak bo'lsa, hujjat skriptida reject() bilan).
	ChoiceFilter []ChoiceCondition
	// Formula — hisoblanadigan maydon (2026-12-07, qarang fieldlogic.go): faqat hujjat maydonida, server har
	// yozuvda hisoblaydi.
	Formula *formula.Expr
	// VisibleWhen / RequiredWhen / ReadonlyWhen — shartli ko'rinish, majburiylik, faqat o'qish (2026-12-07).
	VisibleWhen  []FieldCondition
	RequiredWhen []FieldCondition
	ReadonlyWhen []FieldCondition
}

// ChoiceCondition — bitta tanlov sharti: nishon ma'lumotnoma elementining Field rekviziti yoki shu
// obyektning EqualsField maydonining joriy qiymatiga, yoki Value o'zgarmas qiymatga teng bo'lishi
// kerak (ikkalasidan aynan bittasi beriladi). EqualsField maydoni bo'sh bo'lsa shart qo'llanmaydi.
type ChoiceCondition struct {
	Field       string
	EqualsField string
	Value       string
	HasValue    bool // Value aniq berilgan (bo'sh qator ham qiymat bo'lishi mumkin)
	// InHierarchy (0.44) — hisoblar rejasiga havola: tanlanadigan hisob shu hisoblardan biri yoki ularning ichida
	// (ota zanjiri bo'yicha) bo'lishi kerak; ro'yxat ichida YOKI, shartlar orasida VA. Nomlar Link'da hisob
	// nomiga keltiriladi (kod ham yozilishi mumkin). UI tanlovni toraytiradi, query.account tekshiradi.
	InHierarchy []string
	// Except (0.67) - InHierarchy içidan çiqarib taşlanadigan hisoblar (özi yoki ota zanjiridagi biri şu röyxatda).
	Except []string
	// Required — bog'lovchi maydon bo'sh bo'lsa ro'yxat BO'SH (B70, egasi tanlanmagan bo'ysunuvchi ma'lumotnoma:
	// to'liq ro'yxat "boshqa kontragentning shartnomasini" tanlashga olib kelardi).
	Required bool
}

// Resolved — havola qilingan obyekt (*CatalogDef yoki *DocumentDef), yoki nil.
func (f FieldDef) Resolved() any { return f.resolved }

// RefCatalog — maydon spravochnikka havola qilsa, o'sha spravochnikni qaytaradi.
func (f FieldDef) RefCatalog() (*CatalogDef, bool) {
	c, ok := f.resolved.(*CatalogDef)
	return c, ok
}

// RefDocument — maydon hujjatga havola qilsa, o'sha hujjatni qaytaradi.
func (f FieldDef) RefDocument() (*DocumentDef, bool) {
	d, ok := f.resolved.(*DocumentDef)
	return d, ok
}

// IsAnyDocRef — P10 (2026-12-02): maydon har qanday hujjatga (`ref: Document.*`) yoki
// hujjatlar ro'yxatiga (`refs: [Document.A, ...]`) tarkibiy havolami.
func (f FieldDef) IsAnyDocRef() bool {
	return f.Type == TypeRef && (f.RefTarget == "Document.*" || len(f.Refs) > 0)
}

// AllowedDocType — P10: `docType` (masalan "Document.Sale") ushbu maydon uchun ruxsat etilganmi.
func (f FieldDef) AllowedDocType(reg *SchemaRegistry, docType string) bool {
	if !f.IsAnyDocRef() {
		return false
	}
	kind, name, ok := strings.Cut(docType, ".")
	if !ok || kind != "Document" || name == "" {
		return false
	}
	if _, exists := reg.Documents[name]; !exists {
		return false
	}
	if f.RefTarget == "Document.*" {
		return true
	}
	for _, r := range f.Refs {
		if r == docType {
			return true
		}
	}
	return false
}

// RefChartOfCharacteristics — maydon Plan vidov harakteristik'ka (ПВХ) havola
// qilsa, o'sha chart'ni qaytaradi (masalan Catalog.Items'ning bitta atributi
// "qaysi ПВХ orqali dinamik xususiyatlarga ega" deb e'lon qiladi).
func (f FieldDef) RefChartOfCharacteristics() (*ChartOfCharacteristicsDef, bool) {
	c, ok := f.resolved.(*ChartOfCharacteristicsDef)
	return c, ok
}

// RefChartOfAccounts — maydon hisoblar rejasiga havola qilsa (2026-09-18),
// o'sha hisoblar rejasini qaytaradi. Qiymat — hisob ID'si (UUID).
func (f FieldDef) RefChartOfAccounts() (*ChartOfAccountsDef, bool) {
	c, ok := f.resolved.(*ChartOfAccountsDef)
	return c, ok
}

// CatalogDef — spravochnik (1С: Справочник).
type CatalogDef struct {
	Name       string
	Synonyms   LocalizedString
	Attributes []FieldDef
	// ListFormat — şartli rang (2026-12-07, listformat.go).
	ListFormat []ListFormatRule

	// Form — forma joylashuvi (2026-09-18, ixtiyoriy). nil — UI eski,
	// flat maydonlar ro'yxatini avtomatik chizadi (pay-as-you-go).
	Form *FormDef
	// ListForm — röyxat formasi (0.31, listform.go): ustunlar tartibi va yaşirinlari.
	ListForm *ListFormDef
	// CommandPanel — forma buyruqlar paneli (0.31, cmdpanel.go).
	CommandPanel *CommandPanelDef

	// Hierarchical — guruhlar bilan ma'lumotnoma (2026-12-01): Attributes oxirida implicit `parent` va
	// `is_group` (HierarchyParent, HierarchyIsGroup). Element yaratishda is_group berilmasa — false.
	Hierarchical bool

	// History — o'zgarishlar tarixi (2026-12-07, 1C BSP "Версионирование объектов"): har yozuvdan keyin
	// elementning to'liq holati shu tranzaksiyada `sys_object_versions`ga yoziladi (qarang storage/history.go).
	// Ixtiyoriy (pay-as-you-go): yoqilmagan obyektga xarajat yo'q.
	History bool

	// Owner — bo'ysunuvchi ma'lumotnoma egasi (B70, 1C "Владельцы"): ma'lumotnoma nomi; elementda yashirin
	// OwnerField rekviziti (majburiy havola).
	Owner string
	// OrderBy — ro'yxat va tanlovning standart tartibi (B65); foydalanuvchi ustunni tanlasa - uniki.
	OrderBy []OrderKey
	// SearchFields / SearchSet — ro'yxat qidiruvi maydonlari (2026-12-17, searchfields.go). SearchSet false -
	// standart (barça matn rekvizitlari); true va bo'ş ro'yxat - qidiruv öçiq.
	SearchFields []SearchPath
	SearchSet    bool
	// Related - formadagi bog'liq röyxat/hisobot tugmalari (2026-12-18, related.go).
	Related []RelatedDef
	// PrintForms - bosma şakllar: narxnoma, kartoçka (O110, printowner.go).
	PrintForms []PrintFormDef
	// Indexes — e'lon qilingan indekslar va noyoblik (B66).
	Indexes []IndexDef
	// BeforeWrite — yozishdan oldingi tekshiruv skripti (B67, Tengo; bo'sh - yo'q).
	BeforeWrite string
	// BeforeDelete - foydalanuvçi öçirişga belgilaşidan oldin; reject() belgilaşni töxtatadi.
	BeforeDelete string
	// OneC — 1C bilan sinxronlash e'loni (2026-12-07, onec_sync.go); nil - yo'q.
	OneC *OneCSyncDef

	attrMap map[string]FieldDef // O(1) lookup, Link'dan keyin quriladi
}

// ListTotalDef — hujjatlar ro'yxatidagi summa ustuni: Section qismining Field maydoni yig'indisi.
type ListTotalDef struct {
	Section string
	Field   FieldDef
}

// Key — API javobidagi kalit ("rows.amount").
func (l ListTotalDef) Key() string { return l.Section + "." + l.Field.Name }

// CatalogLabelField — elementning nomi sifatida ko'rsatiladigan maydon (UI `labelField` bilan bir xil):
// title | name | description, bo'lmasa birinchi matn maydoni.
func CatalogLabelField(attrs []FieldDef) string {
	first := ""
	for _, f := range attrs {
		if f.Type != TypeString {
			continue
		}
		if f.Name == "title" || f.Name == "name" || f.Name == "description" {
			return f.Name
		}
		if first == "" {
			first = f.Name
		}
	}
	return first
}

// Ierarxik ma'lumotnomaning implicit rekvizitlari (2026-12-01).
const (
	HierarchyParent = "parent"
	// OwnerField — bo'ysunuvchi ma'lumotnomaning egasi rekviziti (B70, `owner:`).
	OwnerField       = "owner"
	HierarchyIsGroup = "is_group"
)

// Attr — rekvizitni nomi bo'yicha O(1) topadi.
func (c *CatalogDef) Attr(name string) (FieldDef, bool) {
	f, ok := c.attrMap[name]
	return f, ok
}

// ChartOfCharacteristicsDef — Plan vidov harakteristik (ПВХ, 1С: План видов
// характеристик, §7.1). Dinamik xususiyatlar (masalan "Rang", "O'lcham")
// ro'yxatini e'lon qiladi: DB sxemasini o'zgartirmasdan, katalog/hujjat
// elementlariga turli guruhlarda turlicha bo'ladigan qo'shimcha (EAV)
// xususiyat biriktirish imkonini beradi (masalan kiyimda "Rang" bor, lekin
// televizorda "Ekran o'lchami" bor — bittasi ikkalasini ham ushlab
// turmaydi).
//
// Har bir xususiyat oddiy FieldDef bilan ifodalanadi — CatalogDef.Attributes
// bilan bir xil mexanizm (parseFields, validateFieldShape, Link'dagi Ref hal
// qilish) qayta ishlatiladi: xususiyat qiymati istalgan tipda (shu jumladan
// ref) bo'lishi mumkin, decimal'ga hech qanday cheklov yo'q (Register.Dimensions
// dan farqli — xususiyat lock/guruhlash kaliti sifatida ishlatilmaydi).
//
// MUHIM: bu yerda faqat SXEMA (qaysi xususiyatlar mavjud va ularning tipi)
// bor. Haqiqiy element-xususiyat-qiymat (EAV) saqlash va runtime validatsiyasi
// — StorageEngine/Business Logic qatlamining vazifasi (hali qurilmagan).
type ChartOfCharacteristicsDef struct {
	Name            string
	Characteristics []FieldDef

	charMap map[string]FieldDef // O(1) lookup, Link'dan keyin quriladi
}

// Characteristic — xususiyatni nomi bo'yicha O(1) topadi.
func (c *ChartOfCharacteristicsDef) Characteristic(name string) (FieldDef, bool) {
	f, ok := c.charMap[name]
	return f, ok
}

// RegisterKind — registr turi.
// Registr harakatining yo'nalishi (2026-09-19, Ibrohim qarori — OneBase
// namunasi, inglizcha nomlar; 1C English: RecordType.Receipt / Expense).
// Accumulation registr jadvalida `movement_kind` ustuni; resurs qiymati
// "kiritilgan ko'rinishda" (manfiy ham bo'lishi mumkin — sторно), qoldiq
// esa yo'nalish bo'yicha ishoralanadi: receipt = +, expense = −.
const (
	MovementReceipt = "receipt"
	MovementExpense = "expense"
)

// MovementKinds — ruxsat etilgan yo'nalishlar (DDL CHECK va skript validatsiyasi).
var MovementKinds = []string{MovementReceipt, MovementExpense}

// MovementKindColumn — registr jadvalidagi yo'nalish ustuni va skript
// `movements.X.add({movement_kind: ...})` kaliti nomi.
const MovementKindColumn = "movement_kind"

type RegisterKind uint8

const (
	KindUnknown  RegisterKind = iota
	KindBalance               // Регистр накопления (Остатки)
	KindTurnover              // Регистр накопления (Обороты)
)

var kindNames = map[RegisterKind]string{
	KindUnknown:  "unknown",
	KindBalance:  "balance",
	KindTurnover: "turnover",
}

func (k RegisterKind) String() string {
	if n, ok := kindNames[k]; ok {
		return n
	}
	return "unknown"
}

// ParseRegisterKind matnli registr turini aylantiradi.
func ParseRegisterKind(s string) (RegisterKind, bool) {
	switch s {
	case "balance", "Balance", "остатки":
		return KindBalance, true
	case "turnover", "Turnover", "обороты":
		return KindTurnover, true
	}
	return KindUnknown, false
}

// RegisterDef — jamg'aruvchi registr.
type RegisterDef struct {
	Name       string
	Synonyms   LocalizedString
	Kind       RegisterKind
	Dimensions []FieldDef
	Resources  []FieldDef
	Attributes []FieldDef

	// Totals — ixtiyoriy jamlanmalar (2026-09-19, OneBase namunasi): `totals:
	// {enabled: true}`. Yoqilsa registr uchun `totals_<Nom>` jadvali (o'lchovlar
	// x oy (UTC, YYYY-MM) x oylik sof aylanma) yuritiladi — qoldiq shu jadvaldan
	// va oy "dumi"dan o'qiladi. Faqat balance turi. pay-as-you-go: yoqilmasa
	// jadval yaratilmaydi.
	Totals bool

	// LockDimensionOrder — faqat TARTIB. Deterministic lock ordering shu tartibga
	// tayanadi: lock kaliti = RegisterName + shu tartibdagi dim qiymatlari hash'i.
	// Balance registrlar uchun majburiy va o'lchovlar to'plamining aynan
	// permutatsiyasi bo'lishi shart.
	LockDimensionOrder []string

	// LockBy — qulf granulyarligi (2026-12-01, FIFO): `lock_by: [item, warehouse]`.
	// Berilsa, registrning BARCHA qulf kalitlari (harakat yozish, balances.get/list,
	// Unpost) faqat shu o'lchovlardan tuziladi — yirikroq qulf. Bu shart: skript
	// `balances.X.list({item, warehouse})` bilan barcha partiyalarni o'qisa, sotuv
	// partiya-darajali harakat yozadigan boshqa hujjat bilan AYNAN bir qulfni olishi
	// kerak, aks holda ikki parallel o'tkazish bitta partiyani ikki marta hisobdan
	// chiqaradi. Bo'sh — barcha o'lchovlar (avvalgi xatti-harakat).
	LockBy []string

	// Sequence - `sequence: true|false` (0.58): shu registr natijasi hujjatlar tartibiga bog'liqmi, yaʼni orqa sanali
	// hujjat "ketma-ketlik buzildi" belgisini qöyadimi (document.MarkSequence). nil - yozilmagan, qarang SequenceRule.
	Sequence *bool

	// SequenceBy - `sequence_by: [warehouse]` (0.59): ketma-ketlik guruhi, LockDims ölçovlarining bir qismi. Eʼlon maʼnosi:
	// hujjat natijasi faqat özi harakat yozgan guruhlardagi harakatlarga boğliq. Böş - butun registr bitta guruh.
	SequenceBy []string

	dimMap  map[string]FieldDef
	resMap  map[string]FieldDef
	attrMap map[string]FieldDef

	recorders map[string]*DocumentDef // şu registrga yozadigan hujjatlar (Link'da)
}

// Recorder - registrga yozadigan hujjat (post_registers), harakatning recorder_type'i böyiça; nil - bunday hujjat yöq.
func (r *RegisterDef) Recorder(name string) *DocumentDef { return r.recorders[name] }

// SequenceRule - ketma-ketlik belgisi qoidasi. on - registr tekşiriladimi; expenseOnly - faqat keyingi çiqim
// hisobga olinadimi. Yozilmagan bölsa `lock_by` borligiga qaraladi: bunday registrda skript guruhdagi hamma partiyani
// öqib tanlaydi (FIFO), şuning uçun keyingi çiqimning tannarxi eskiradi; oddiy qoldiqda (kassa, qarz) tartib taʼsir
// qilmaydi. `sequence: true` - keyingi istalgan harakat (örtaça tannarx, qarama-qarşi işorali hisob-kitob).
func (r *RegisterDef) SequenceRule() (on, expenseOnly bool) {
	if r.Kind != KindBalance {
		return false, false
	}
	if r.Sequence != nil {
		return *r.Sequence, false
	}
	return len(r.LockBy) > 0, true
}

// SequenceDims - harakatning ketma-ketlik guruhi: ölçov -> qiymati matn körinişida (böşi nil). nil - registr guruhlarga
// bölinmagan (storage.SequenceKey).
func (r *RegisterDef) SequenceDims(fields map[string]any) map[string]any {
	if len(r.SequenceBy) == 0 {
		return nil
	}
	out := make(map[string]any, len(r.SequenceBy))
	for _, n := range r.SequenceBy {
		if out[n] = fields[n]; out[n] != nil {
			out[n] = fmt.Sprint(out[n])
		}
	}
	return out
}

// LockDims — qulf kaliti tuziladigan o'lchov nomlari: LockBy yoki barcha o'lchovlar.
func (r *RegisterDef) LockDims() []string {
	if len(r.LockBy) > 0 {
		return r.LockBy
	}
	out := make([]string, len(r.Dimensions))
	for i, d := range r.Dimensions {
		out[i] = d.Name
	}
	return out
}

// LockKeyDims — o'lchov qiymatlari xaritasidan qulf kaliti qismini ajratadi
// (LockDims bo'yicha). dims'da yo'q o'lchov natijaga kirmaydi.
func (r *RegisterDef) LockKeyDims(dims map[string]any) map[string]any {
	names := r.LockDims()
	out := make(map[string]any, len(names))
	for _, n := range names {
		if v, ok := dims[n]; ok {
			out[n] = v
		}
	}
	return out
}

// Dim — o'lchovni nomi bo'yicha O(1) topadi.
func (r *RegisterDef) Dim(name string) (FieldDef, bool) {
	f, ok := r.dimMap[name]
	return f, ok
}

// Res — resursni nomi bo'yicha O(1) topadi.
func (r *RegisterDef) Res(name string) (FieldDef, bool) {
	f, ok := r.resMap[name]
	return f, ok
}

// Attr — registr rekvizitini nomi bo'yicha O(1) topadi.
func (r *RegisterDef) Attr(name string) (FieldDef, bool) {
	f, ok := r.attrMap[name]
	return f, ok
}

// DocumentDef — hujjat (1С: Документ).
type DocumentDef struct {
	Name            string
	Synonyms        LocalizedString
	HeaderFields    []FieldDef
	TabularSections map[string][]FieldDef
	// SectionSynonyms — tabel qismi nomi -> ko'rinadigan nom (tillar bo'yicha).
	SectionSynonyms map[string]LocalizedString
	// StateSynonyms — holat nomi (States) -> ko'rinadigan nom (tillar bo'yicha).
	StateSynonyms map[string]LocalizedString
	// StateRoute — bosqichlar marshruti (B71): ruxsat etilgan o'tishlar, rollar, muddat; nil - grafsiz (har qanday bosqich).
	StateRoute *StateRoute
	// Approval — kelishuv (2026-12-07, qarang approval.go); nil - kelishuvsiz.
	Approval *ApprovalDef
	// PostExternal — ötkazişdan oldin taşqi çaqiruv (K1, 2026-12-12, postexternal.go); nil - yo'q.
	PostExternal *PostExternalDef
	// Pos — kassir (tez kiritiş) ekrani (K2, 2026-12-12, pos.go); nil - yo'q.
	Pos *PosDef

	// TabularOrder — tabel qismlarining deterministik (alifbo) tartibi.
	// Map bo'yicha iteratsiya Go'da tasodifiy bo'lgani uchun DDL generatsiyasi,
	// hash va xato xabarlari shu ro'yxatga tayanishi kerak.
	TabularOrder []string

	PostRegisters []string
	// PostLedgers — AccountingRegister'lar (Bosqich B, 2026-09-05), Document
	// TengoScript'i ichida `entries.<Nom>.add(...)` orqali provodka yozishga
	// haqli bo'lgan ro'yxat. PostRegisters'dan ATAYLAB alohida maydon: ikkisi
	// turli map'larga (SchemaRegistry.Registers / .AccountingRegisters)
	// bog'lanadi va turli Tengo adapteriga mos keladi (movements.<Nom> /
	// entries.<Nom>, qarang businesslogic/adapter.go) — birlashtirilgan
	// ro'yxat ikki xil turdagi obyektni bitta nomlar makonida aralashtirib,
	// tip xavfsizligini yo'qotgan bo'lardi.
	PostLedgers []string
	// PostInfoRegisters — hujjatga bo'ysunuvchi ma'lumot registrlari
	// (InformationRegisterDef.Recorder, 2026-09-14): skript `records.<Nom>.
	// add(...)` orqali yozishga haqli ro'yxat. PostLedgers bilan bir xil sabab
	// bilan alohida maydon (nomlar faqat o'z kind'i ichida unikal).
	PostInfoRegisters []string
	// PostCalcRegisters — hujjat hisob-kitob yozuvlarini yozadigan CalculationRegister'lar
	// (2026-10-02): skript `calculations.<Nom>.add(...)` bilan yozishga haqli ro'yxat.
	PostCalcRegisters []string
	TengoScript       string

	// BasedOn — "Асосида яратиш": ushbu hujjat qaysi boshqa hujjat turlari
	// ASOSIDA yaratilishi mumkinligi va har biri uchun to'ldirish (fill)
	// skripti. E'TIBOR: bu — metadata darajasidagi deklarativ construct
	// (UI/orkestratsiya uchun), oddiy data-darajasidagi Ref(Document.X)
	// maydonidan (masalan Sale.base_doc) FARQ QILADI — o'sha maydon faqat
	// "qaysi hujjatdan yaratilgan edi" izini saqlaydi, bu yerda esa "qaysi
	// hujjatlardan yaratish MUMKIN va qanday to'ldiriladi" e'lon qilinadi.
	BasedOn []BasedOnDef
	// OrderBy / Indexes — standart ro'yxat tartibi (B65) va sarlavha indekslari (B66).
	OrderBy []OrderKey
	// SearchFields / SearchSet — ro'yxat qidiruvi (2026-12-17, searchfields.go): sarlavha, `number` va
	// `qism.maydon` (tabel qismi). SearchSet false - standart (sarlavha matn maydonlari va raqam).
	SearchFields []SearchPath
	SearchSet    bool
	// Related - formadagi bog'liq röyxat/hisobot tugmalari (2026-12-18, related.go).
	Related []RelatedDef
	Indexes []IndexDef
	// BeforeWrite / PostQuestion — yozishdan oldingi tekshiruv va o'tkazishdan oldingi savol (B67, Tengo).
	BeforeWrite  string
	PostQuestion string
	// BeforeDelete, BeforeUnpost - foydalanuvçi öçirişga belgilaşidan va ötkazişni bekor qilişidan oldin, reject() amalni
	// töxtatadi (businesslogic/hooks.go). OnOpen - hujjat formasi oçilganda, OnChange muhitida.
	BeforeDelete string
	BeforeUnpost string
	OnOpen       string
	// ClosesPeriod (B57, 2026-12-01) — davr yopuvchi hujjat (1C "Закрытие месяца"): o'tkazishdan oldin ketma-ketlik
	// tiklangan bo'lishi shart, o'tkazilgach taqiqlash sanasi hujjat sanasiga qo'yiladi; o'tkazishdan chiqarish
	// faqat eng so'nggi yopilish uchun mumkin va avvalgi taqiqlash sanasini qaytaradi (oy qayta ochiladi).
	ClosesPeriod bool
	// Sequence - `sequence: true|false` (0.59): qayta ötkaziş navbatiga kirişini qölda beriş (nil - OrderDependent aniqlaydi).
	Sequence *bool
	// Posting - `posting: true|false` (0.59): qölda berilgan Postable. Postable - ötkaziş maʼnoli (docposting.go); false -
	// interfeys ötkaziş tugmalarini körsatmaydi.
	Posting  *bool
	Postable bool
	// TimeOfDay - `time_of_day` (0.59): formada kun almaştirilganda qöyiladigan soat, "HH:MM:SS"; böş - tegilmaydi (daytime.go).
	TimeOfDay string
	// IncompleteDrafts - `incomplete_drafts` (0.60, draft.go): qoralama majburiy maydonlari böş saqlanadi, ötkaziş hammasini
	// talab qiladi. draft - uning saqlaş qoidalari (DraftView).
	IncompleteDrafts bool
	draft            *DocumentDef
	// OnChange — maydon o'zgarganda formada bajariladigan skriptlar (1C ПриИзменении,
	// 2026-12-01): kalit "maydon" (sarlavha) yoki "qism.maydon"; qiymat — Tengo matni.
	OnChange map[string]string
	// FormCommands — forma buyruqlari (2026-12-07): on_change muhitida bajariladigan tugmalar.
	FormCommands []FormCommandDef
	// Picks — подбор (2026-12-07, pick.go): tabel qismiga ko'plab element tanlash.
	Picks []PickDef
	// ListFormat — şartli rang (2026-12-07, listformat.go).
	ListFormat []ListFormatRule
	// ListTotals — ro'yxatda ko'rsatiladigan hujjat summalari (2026-12-01, B23): har biri tabel qismining
	// decimal maydoni yig'indisi ("rows.amount"). Faqat ko'rinish uchun, bazada saqlanmaydi.
	ListTotals []ListTotalDef
	// Extensions — shu hujjatning kengaytmalari (B40, extension.go): asos skriptdan keyin nom
	// tartibida bajariladi. Bo'sh — kengaytma yo'q.
	Extensions []*DocumentExtensionDef

	// States — State Machine (§10.1, "og'ir BPMN emas, yengil"): hujjatning
	// harakatlanish zanjiri, e'lon qilingan TARTIBDA (birinchisi = boshlang'ich
	// holat). Bu FAQAT nomlar ro'yxati — ChartOfCalculations.Displaces'dan
	// farqli, strukturaviy o'tish grafigi (qaysi holatdan qaysi holatga
	// o'tish mumkin) METADATA darajasida YO'Q (2026-08-21 qaror) — buni
	// TengoScript o'zi nazorat qiladi. Implicit `state` ustuni (qarang:
	// reservedFieldNames) shu ro'yxatga tayanadi. IXTIYORIY — bo'sh bo'lsa,
	// hujjatda State Machine yo'q (oddiy hujjat).
	States []string

	// History — o'zgarishlar tarixi (2026-12-07): har yozuvdan keyin hujjatning to'liq holati (sarlavha va
	// tabel qismlari) shu tranzaksiyada versiya bo'lib yoziladi; qarang CatalogDef.History.
	History bool

	// InteractiveCreate — hujjatni qölda (ro'yxatdagi "Создать", nusxa olish) yaratiş mumkinmi (2026-12-17,
	// 1C "Интерактивное добавление", OneBase `interactive_create`). YAML'da `interactive_create: false` -
	// hujjat faqat boşqa hujjat asosida (`based_on`) yoki kod orqali yaratiladi; qölda yaratiş uçun rolga
	// `create` amali kerak (administrator doim yarata oladi). Standart - true.
	InteractiveCreate bool

	// Numbering — hujjat raqami (2026-09-17, qarang numbering.go). IXTIYORIY:
	// nil bo'lsa, hujjatda raqam YO'Q va `number` ustuni ham yaratilmaydi
	// (pay-as-you-go). Raqam hujjat YARATILGANDA beriladi (document.Create).
	Numbering *NumberingDef

	// Form — forma joylashuvi (2026-09-18, ixtiyoriy). nil — UI eski,
	// flat maydonlar ro'yxatini avtomatik chizadi (pay-as-you-go).
	Form *FormDef
	// ListForm — röyxat formasi (0.31, listform.go): ustunlar tartibi va yaşirinlari.
	ListForm *ListFormDef
	// CommandPanel — forma buyruqlar paneli (0.31, cmdpanel.go).
	CommandPanel *CommandPanelDef

	// PrintForms — bosma shakllar (2026-09-18, qarang printform.go). Bo'sh —
	// hujjatda bosma shakl yo'q (pay-as-you-go).
	PrintForms []PrintFormDef

	headerMap map[string]FieldDef
	tableMaps map[string]map[string]FieldDef

	postRegs    []*RegisterDef           // Link'dan keyin
	postLedgers []*AccountingRegisterDef // Link'dan keyin (Bosqich B)

	postInfoRegs []*InformationRegisterDef // Link'dan keyin (2026-09-14)
	postCalcRegs []*CalculationRegisterDef // Link'dan keyin (2026-10-02)

	// dependsOn/dependents — Боғланиш дарахти (§6.4). Deyarli bepul: Header
	// va TabularSections'dagi Ref(Document.X) maydonlari Link bosqichida
	// allaqachon *DocumentDef pointer'iga hal qilingan (RefDocument()) —
	// Finalize bosqichida shu pointer'lar shunchaki yig'ib, deduplikatsiya
	// qilinadi. O'z-o'ziga ishora (self-loop) ATAYLAB chiqarib tashlanadi.
	dependsOn  []*DocumentDef
	dependents []*DocumentDef
}

// DependsOn — ushbu hujjat to'g'ridan-to'g'ri Ref() orqali ishora qiladigan
// boshqa hujjat turlari (nomi bo'yicha alifbo tartibida, deterministik).
func (d *DocumentDef) DependsOn() []*DocumentDef { return d.dependsOn }

// Dependents — ushbu hujjatga Ref() orqali ishora qiladigan boshqa hujjat
// turlari (teskari qirralar, nomi bo'yicha alifbo tartibida).
func (d *DocumentDef) Dependents() []*DocumentDef { return d.dependents }

// Header — sarlavha maydonini O(1) topadi.
func (d *DocumentDef) Header(name string) (FieldDef, bool) {
	f, ok := d.headerMap[name]
	return f, ok
}

// TableField — tabel qismi maydonini O(1) topadi.
func (d *DocumentDef) TableField(section, name string) (FieldDef, bool) {
	m, ok := d.tableMaps[section]
	if !ok {
		return FieldDef{}, false
	}
	f, ok := m[name]
	return f, ok
}

// PostRegisterDefs — hujjat harakat yozadigan registrlar (Link'dan keyin).
func (d *DocumentDef) PostRegisterDefs() []*RegisterDef { return d.postRegs }

// PostLedgerDefs — hujjat provodka yozadigan AccountingRegister'lar
// (Link'dan keyin, Bosqich B — 2026-09-05).
func (d *DocumentDef) PostLedgerDefs() []*AccountingRegisterDef { return d.postLedgers }

// PostInfoRegisterDefs — hujjat qator yozadigan (recorder: true) ma'lumot
// registrlari (Link'dan keyin, 2026-09-14).
func (d *DocumentDef) PostInfoRegisterDefs() []*InformationRegisterDef { return d.postInfoRegs }

// PostCalcRegisterDefs — hujjat yozuv yozadigan hisob-kitob registrlari (Link'dan keyin).
func (d *DocumentDef) PostCalcRegisterDefs() []*CalculationRegisterDef { return d.postCalcRegs }

// BasedOnDef — bitta manba hujjat turi va unga mos "to'ldirish" (fill) Tengo
// skripti ("Асосида яратиш", §6.5). Masalan Sale hujjati GoodsReceipt
// ASOSIDA yaratilishi mumkin bo'lsa: SourceName="GoodsReceipt", FillScript —
// GoodsReceipt'ning tabel qismidan Sale'ning tabel qismini to'ldiruvchi Tengo
// kodi. Bu — PostRegisters/TengoScript (provodka skripti)dan MUSTAQIL,
// alohida maqsad uchun alohida skript.
type BasedOnDef struct {
	SourceName string // xom: "GoodsReceipt" — Link bosqichida hal qilinadi
	FillScript string
	// OneC - manba 1C hujjati (2026-12-07, onec_basedon.go); SourceName bo'sh.
	OneC *OneCBasedOn

	source *DocumentDef
}

// Source — manba hujjat turi (Link'dan keyin).
func (b BasedOnDef) Source() (*DocumentDef, bool) { return b.source, b.source != nil }

// InformationRegisterDef — Ma'lumot registri (1С: Регистр сведений, §6.3).
// PeriodicRegisterDef'ning o'rnini bosadi (2026-08-21 qaror, CLAUDE.md'dagi
// "Qaror qilingan dizaynlar" bo'limiga qarang) — 1С'dagi kabi IKKI rejimda
// ishlaydi:
//
//   - Periodic: true (standart) — ORQAGA QARAB HOLAT: "shu o'lchov(lar) uchun
//     berilgan sanadagi eng so'nggi ma'lum qiymat qanday edi?" (valyuta kursi,
//     narx). Append-only (faqat INSERT), tarix jadvalning o'zida saqlanadi.
//     get_slice_last() semantikasi runtime'da (StorageEngine, hali
//     qurilmagan) dims + period bo'yicha DESC saralab, birinchi mos yozuvni
//     oladi.
//   - Periodic: false — 1С/OneBase'dagi HAQIQIY nоperiodik xulq: jadvalda har
//     doim faqat 1 ta joriy qator (UPSERT, `period` ustuni yo'q). Masalan
//     "tovarning birlamchi ombori". AuditTrail: true bo'lsa, o'zgarish
//     bo'lganda diff sys_audit_log'ga yoziladi (StorageEngine, hali
//     qurilmagan) — GoBD/SOX talabini asosiy jadvalni append-only qilmasdan
//     qoplaydi.
//
// RegisterDef (Balance/Turnover) bilan ikkita muhim farq o'zgarmaydi:
//  1. Kind (Balance/Turnover) yo'q — bu konsepsiya ma'lumot registriga
//     tegishli emas.
//  2. Fields (Resources emas) ISTALGAN tipda bo'lishi mumkin — faqat son
//     emas (narx/kurs son bo'lishi mumkin, lekin masalan "valyuta kodi"
//     yoki "shartnoma holati" ham bo'lishi mumkin).
type InformationRegisterDef struct {
	Name       string
	Synonyms   LocalizedString
	Dimensions []FieldDef
	Fields     []FieldDef
	Periodic   bool // standart: true (parseInformationRegister'da o'rnatiladi)
	AuditTrail bool // faqat Periodic == false bo'lganda ma'noli

	// Recorder — hujjatga bo'ysunuvchi registr (1C: "подчинён регистратору",
	// YAML `recorder: true`, 2026-09-14): qatorlarni FAQAT hujjat skripti
	// (`records.<Nom>.add`, Document.PostInfoRegisters) yozadi, Unpost ularni
	// o'chiradi; API orqali to'g'ridan-to'g'ri yozish taqiqlangan. Jadvalda
	// recorder_id/recorder_type/line_no ustunlari bor, lekin PK o'zgarmaydi
	// (bir xil o'lchov+period ikkinchi hujjat tomonidan yozilsa — xato).
	Recorder bool

	dimMap   map[string]FieldDef
	fieldMap map[string]FieldDef
}

// Dim — o'lchovni nomi bo'yicha O(1) topadi.
func (r *InformationRegisterDef) Dim(name string) (FieldDef, bool) {
	f, ok := r.dimMap[name]
	return f, ok
}

// Field — maydonni nomi bo'yicha O(1) topadi.
func (r *InformationRegisterDef) Field(name string) (FieldDef, bool) {
	f, ok := r.fieldMap[name]
	return f, ok
}

// SchemaRegistry — butun konfiguratsiyaning immutable snapshot'i.
// Yuklangandan keyin HECH QACHON o'zgartirilmaydi; yangilash = yangi registry
// qurib, atomic swap qilish (qarang: SchemaHolder).
type SchemaRegistry struct {
	// Packages — ulangan konfiguratsiya paketlari (2026-12-12, packages.go); LoadDirs töldiradi.
	Packages []PackageInfo
	// NeededPlatform — işlatilgan YAML kalitlari talab qiladigan eng past IRMOQ (2026-12-22, platformneed.go).
	NeededPlatform PlatformNeed
	Version        string // barcha sxema fayllari mazmunidan olingan deterministik hash
	// Modules — umumiy skript modullari (2026-12-01; OneBase `.module.os` tengdoshi):
	// sxemadagi `modules/<nom>.tengo` fayllari, nom -> manba matn. Skriptda
	// `m := import("nom")` bilan ulanadi (Tengo source module). Bo'sh — modul yo'q.
	Modules map[string]string
	// Constants — konstantalar (2026-12-01, qarang constants.go), e'lon tartibida.
	Constants []ConstantDef
	// Subsystems / App — interfeys bo'limlari va dastur sarlavhasi (2026-12-01, subsystem.go).
	Subsystems   map[string]*SubsystemDef
	HTTPServices map[string]*HTTPServiceDef // HTTP servislar (2026-12-01, httpservice.go)
	Journals     map[string]*JournalDef     // hujjatlar jurnallari (2026-12-01, journal.go)
	// Help - foydalanuvchi qo'llanmasi (B80, help.go): "index" yoki "<guruh>/<Obyekt>" -> til -> Markdown.
	Help         map[string]HelpText
	HelpWarnings []string
	// ExchangePlans — almashuv rejalari (2026-12-07, exchange.go).
	ExchangePlans map[string]*ExchangePlanDef
	// ScheduledJobs — reglament ishlari (B28, scheduled.go).
	ScheduledJobs map[string]*ScheduledJobDef
	// UpdateHandlers — yangilash ishlovchilari (B50b, update.go).
	UpdateHandlers map[string]*UpdateHandlerDef
	// DocumentExtensions — hujjat kengaytmalari (B40, extension.go); bo'lmasa nil.
	DocumentExtensions map[string]*DocumentExtensionDef
	App                *AppDef
	AppEdition         *AppEditionDef // `kind: app_edition` (B44): app.edition/version'ni almashtiradi
	Documents          map[string]*DocumentDef
	Registers          map[string]*RegisterDef
	Catalogs           map[string]*CatalogDef

	// InformationRegisters — Ma'lumot registrlari (§6.3, qarang:
	// InformationRegisterDef).
	InformationRegisters map[string]*InformationRegisterDef

	// ChartsOfCharacteristics — Планы видов характеристик (§7.1, qarang:
	// ChartOfCharacteristicsDef).
	ChartsOfCharacteristics map[string]*ChartOfCharacteristicsDef

	// Processors — Обработки, bazada saqlanmaydigan algoritmlar (§8.2, qarang:
	// processors.go).
	Processors map[string]*ProcessorDef

	// Reports — Hisobotlar (2026-09-18, qarang report.go). Bazada saqlanmaydi.
	Reports map[string]*ReportDef

	// Dashboards — Dashbordlar (2026-09-18, qarang dashboard.go). Bazada saqlanmaydi.
	Dashboards map[string]*DashboardDef

	// Datasets — BI maʼlumot tüplamlari (0.30 BI-0, dataset.go). Bazada saqlanmaydi (BI-0: jonli so'rov).
	Datasets map[string]*DatasetDef

	// Charts — BI diagrammalari (0.30 BI-2, chart.go). Bazada saqlanmaydi.
	Charts map[string]*ChartDef

	// Roles — Rollar (2026-10-01, qarang role.go). Bazada saqlanmaydi.
	Roles map[string]*RoleDef

	// Ish haqi va hisob-kitoblar (§9, qarang: calculations.go).
	ChartsOfCalculations map[string]*ChartOfCalculationsDef
	CalculationRegisters map[string]*CalculationRegisterDef

	// Tasks — Ички Топшириқлар (§10.2, qarang: tasks.go). Bazada saqlanadi
	// (Processor'dan farqli), lekin Document'dan TUBDAN sodda: TabularSections/
	// PostRegisters/BasedOn yo'q.
	Tasks map[string]*TaskDef

	// Buxgalteriya yadrosi (qarang: accounting.go).
	ChartsOfAccounts    map[string]*ChartOfAccountsDef
	SubcontoTypes       map[string]*SubcontoTypeDef
	AccountingRegisters map[string]*AccountingRegisterDef

	// ChartsOfAccountsMappings — Ko'p Hisoblar Rejasi (Multi-COA) tarjima
	// sxemalari (qarang: coa_mapping.go).
	ChartsOfAccountsMappings map[string]*ChartOfAccountsMappingDef
}

// Document — hujjatni nomi bo'yicha topadi.
func (s *SchemaRegistry) Document(name string) (*DocumentDef, bool) {
	d, ok := s.Documents[name]
	return d, ok
}

// Register — registrni nomi bo'yicha topadi.
func (s *SchemaRegistry) Register(name string) (*RegisterDef, bool) {
	r, ok := s.Registers[name]
	return r, ok
}

// Catalog — spravochnikni nomi bo'yicha topadi.
func (s *SchemaRegistry) Catalog(name string) (*CatalogDef, bool) {
	c, ok := s.Catalogs[name]
	return c, ok
}

// InformationRegister — ma'lumot registrini nomi bo'yicha topadi.
func (s *SchemaRegistry) InformationRegister(name string) (*InformationRegisterDef, bool) {
	r, ok := s.InformationRegisters[name]
	return r, ok
}

// ChartOfCharacteristics — ПВХ'ni nomi bo'yicha topadi.
func (s *SchemaRegistry) ChartOfCharacteristics(name string) (*ChartOfCharacteristicsDef, bool) {
	c, ok := s.ChartsOfCharacteristics[name]
	return c, ok
}

// Processor — Обработка'ni nomi bo'yicha topadi.
func (s *SchemaRegistry) Processor(name string) (*ProcessorDef, bool) {
	p, ok := s.Processors[name]
	return p, ok
}

// Task — Топшириқ'ni nomi bo'yicha topadi.
func (s *SchemaRegistry) Task(name string) (*TaskDef, bool) {
	t, ok := s.Tasks[name]
	return t, ok
}

// ChartOfCalculations — ПВР'ni nomi bo'yicha topadi.
func (s *SchemaRegistry) ChartOfCalculations(name string) (*ChartOfCalculationsDef, bool) {
	c, ok := s.ChartsOfCalculations[name]
	return c, ok
}

// CalculationRegister — Регистр расчета'ni nomi bo'yicha topadi.
func (s *SchemaRegistry) CalculationRegister(name string) (*CalculationRegisterDef, bool) {
	r, ok := s.CalculationRegisters[name]
	return r, ok
}

// ChartOfAccounts — hisoblar rejasini nomi bo'yicha topadi.
func (s *SchemaRegistry) ChartOfAccounts(name string) (*ChartOfAccountsDef, bool) {
	c, ok := s.ChartsOfAccounts[name]
	return c, ok
}

// SubcontoType — subconto turini nomi bo'yicha topadi.
func (s *SchemaRegistry) SubcontoType(name string) (*SubcontoTypeDef, bool) {
	t, ok := s.SubcontoTypes[name]
	return t, ok
}

// AccountingRegister — provodka registrini nomi bo'yicha topadi.
func (s *SchemaRegistry) AccountingRegister(name string) (*AccountingRegisterDef, bool) {
	r, ok := s.AccountingRegisters[name]
	return r, ok
}

// ChartOfAccountsMapping — Multi-COA tarjima sxemasini nomi bo'yicha topadi.
func (s *SchemaRegistry) ChartOfAccountsMapping(name string) (*ChartOfAccountsMappingDef, bool) {
	m, ok := s.ChartsOfAccountsMappings[name]
	return m, ok
}
