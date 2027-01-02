package storage

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Record — neytral yozuv: jadval nomi + ustun->qiymat xaritasi.
//
// ID Metadata Engine tomonidan (UUIDv7, RAM'da, yozishdan OLDIN) generatsiya
// qilinadi — StorageEngine hech qachon RETURNING id kutmaydi (§1.3). Fields
// FAQAT biznes ustunlarni o'z ichiga oladi (dimension/resource/attribute);
// version, created_at, updated_at kabi ichki ustunlarni backend o'zi
// boshqaradi — chaqiruvchi ularga tegmaydi.
//
// ID BO'SH ("") — jadvalda sinтетик "id" ustuni UMUMAN yo'q degani (2026-09-05
// qarori, Document Lifecycle): hujjat tabel qismi jadvallari kompozit
// PRIMARY KEY (doc_id, line_no) bilan aniqlanadi, alohida id kerak emas —
// Fields ichida "doc_id" va "line_no" oddiy ustun sifatida beriladi. Bunday
// holda backend "id" ustunini o'qishga/yozishga umuman urinmaydi.
//
// Qiymat turlari (backend buni o'z dialektiga tarjima qiladi):
//
//	string        -> matn ustun, YOKI decimal ustun uchun ANIQ o'nlik matn
//	                 ("123.450") — float64 QABUL QILINMAYDI, chunki suzuvchi
//	                 nuqta pulni buzadi.
//	int64         -> butun son
//	bool          -> mantiqiy
//	time.Time     -> timestamp
//	nil           -> NULL
type Record struct {
	Table  string
	ID     string
	Fields map[string]any
}

// Field - maydon qiymati sxemadagi nomi böyiça. Bazadan öqilgan yozuvda ustun nomi kiçik harfda keladi, sxemada esa `taxAmount`
// bölişi mumkin: Fields[f.Name] unda jimgina nil berardi.
func (r Record) Field(name string) any { return r.Fields[r.Key(name)] }

// Key - Fields dagi kalit: sxemadagi nom yoki uning kiçik harfdagisi.
func (r Record) Key(name string) string {
	if _, ok := r.Fields[name]; ok {
		return name
	}
	return strings.ToLower(name)
}

// Op — shart operatori.
type Op uint8

const (
	OpEq Op = iota
	OpNeq
	OpGt
	OpGte
	OpLt
	OpLte
	OpIn
	// OpAnyOf — YOKI: Value ([]Condition) dagi shartlardan BIRORTASI bajarilsa (RLS: "debet YOKI kredit hisobi
	// ruxsat etilganlardan"). Column ishlatilmaydi. Ichki shartlar oddiy shartlar (Eq/In/...), AND bilan
	// tashqi shartlarga birlashadi.
	OpAnyOf
	// OpJSONHas — JSON (JSONB/matn) ustunida xususiyat qiymati: Value = [2]any{kalit string, qiymat (string | bool | int64)}.
	// PostgreSQL: `col @> {"kalit": qiymat}` (GIN indeksdan foydalanadi), SQLite: json_extract tengligi. ПВХ xususiyati bo'yicha filtr.
	OpJSONHas
	// OpContains — matn ustunida qism-satr, katta-kichik harfga sezgir emas (Unicode; 2026-12-01,
	// tanlov maydonida server tomonida qidiruv). Value — string. PostgreSQL: strpos(lower()),
	// SQLite: instr(irm_lower()). % va _ maxsus belgi emas (LIKE ishlatilmaydi).
	OpContains
	// OpChildContains — bog'liq (tabel qismi) jadvalda qism-satr (2026-12-17, `search_fields`): asosiy qator
	// `id` si `Value.(ChildContains)` jadvalining `Key` ustunida uçraydi va şu qatorning `Column` ustunida
	// `Needle` bor (OpContains qoidasi bilan). Column (asosiy jadval) ishlatilmaydi. Bir neçta mos qator
	// asosiy qatorni bir marta beradi (IN).
	OpChildContains
	// OpIsNull - ustunda qiymat yöq (NULL). Value işlatilmaydi.
	OpIsNull
	// OpNot - Value ([]Condition) dagi şartlar HAMMASI birga bajarilmagan qatorlar. NULL ustun bilan solişturiş "nomaʼlum"
	// beradi va bunday qator ham çiqadi ("teng emas" da böş qiymatlar yöqolmaydi). Column işlatilmaydi.
	OpNot
	// OpInTree - ustundagi havola Value.(Tree).IDs dan biri yoki ularning istalgan pastki darajasidagi element (guruh içi).
	OpInTree
)

// Tree - OpInTree qiymati: daraxt jadvali (id ustuni bor), ota ustuni va boşlangʼiç elementlar (UUID matni). Where - daraxtning
// qaysi qatorlari köriniş mumkin (foydalanuvçi doirasi, faqat matn qiymatli tenglik va röyxat): boşqasi orqali pastga tuşilmaydi.
type Tree struct {
	Table  string
	Parent string
	IDs    []string
	Where  []Condition
}

// ChildContains — OpChildContains qiymati. Table/Key/Column - identifikatorlar (backend tekşiradi).
type ChildContains struct {
	Table  string
	Key    string
	Column string
	Needle string
	Member string // böş bölmasa: Column - JSON (xususiyatlar), şu kalitining qiymati Needle ga teng (OpJSONHas qoidasi)
}

// Condition — bitta WHERE sharti. StorageEngine buni o'z dialektiga tarjima
// qiladi; Metadata Engine va undan yuqori qatlamlar hech qachon SQL matnini
// ko'rmaydi.
type Condition struct {
	Column string
	Op     Op
	Value  any
}

// Query — oddiy tanlov so'rovi.
//
// Offset (2026-09-14, API pagination) — natijaning boshidan o'tkazib
// yuboriladigan qatorlar soni (0 — o'tkazilmaydi). Offset > 0 bo'lsa OrderBy
// MAJBURIY: tartibsiz so'rovda "N-qatordan keyingi sahifa" aniqlanmagan
// (backend har safar boshqa tartib qaytarishi mumkin) — backend buni xato
// bilan rad etadi, jim noto'g'ri sahifa qaytarmaydi. Sahifalar orasida
// takrorlanish/tushib qolish bo'lmasligi uchun OrderBy TO'LIQ (unikal)
// tartib berishi kerak (masalan oxirida "id") — bu chaqiruvchining ishi.
//
// OrderDesc (2026-09-19, UI sahifalash) — OrderBy'ning HAMMA ustunlari kamayish
// tartibida (DESC): "eng yangisi birinchi" ro'yxat + Limit/Offset uchun (butun
// ro'yxatni olib teskarilash o'rniga). OrderBy bo'sh bo'lsa ma'nosiz.
type Query struct {
	Table     string
	Where     []Condition
	OrderBy   []string
	OrderDesc bool
	// OrderKeys (B65) - sxemaning standart tartibi (`order_by`), OrderBy'dan OLDIN; bo'sh qiymatlar oxirida.
	// OrderDesc ularning yo'nalishini ham teskarilaydi.
	OrderKeys []OrderKey
	Limit     int
	Offset    int
}

// BalanceKey — bitta o'lchov kombinatsiyasi (masalan warehouse+product).
//
// Qiymatlar turi metadata.DataType.IsDimensionable() bilan mos: string
// (uuid/ref/string), int64, bool, time.Time. Ustun tartibi ahamiyatsiz —
// Hash() kalit nomlari bo'yicha o'zi saralaydi (deterministik).
// Registr kaliti RegisterKeys.Key orqali tuziladi - Hash() qiymat yozuvini özgartirmaydi.
type BalanceKey struct {
	Dims map[string]any
}

// Hash — kalitning barqaror, deterministik matnli ko'rinishi.
//
// MUHIM: bu yerda decimal QATNASHMAYDI (dimension sifatida decimal metadata
// qatlamida allaqachon taqiqlangan — §1-qavat, "IsDimensionable"), shuning
// uchun bu funksiya decimal-tenglik beqarorligi muammosidan xoli. Har bir
// qiymat TUR TEGI bilan formatlanadi (masalan "s:" — string, "i:" — int64),
// aks holda string("1") va int64(1) bir xil hash berib qo'yishi mumkin edi.
func (k BalanceKey) Hash() string {
	names := make([]string, 0, len(k.Dims))
	for n := range k.Dims {
		names = append(names, n)
	}
	sort.Strings(names)

	var b strings.Builder
	for i, n := range names {
		if i > 0 {
			b.WriteByte('|')
		}
		b.WriteString(n)
		b.WriteByte('=')
		writeTaggedValue(&b, k.Dims[n])
	}
	return b.String()
}

func writeTaggedValue(b *strings.Builder, v any) {
	switch x := v.(type) {
	case string:
		b.WriteString("s:")
		// Matn qanday bölsa şunday: "A" va "a" - ikki kalit. UUID yozuvini bir xil qiliş ustun turini talab qiladi, uni
		// RegisterKeys (registerkey.go) bajaradi. Avval hamma matn şu yerda kiçik harfga ötkazilar edi va `non_negative`
		// "a" partiyaning minusini "A" qoldig'i bilan yopib yuborardi (2026-12-27).
		b.WriteString(x)
	case int64:
		b.WriteString("i:")
		fmt.Fprintf(b, "%d", x)
	case int:
		b.WriteString("i:")
		fmt.Fprintf(b, "%d", x)
	case bool:
		b.WriteString("b:")
		fmt.Fprintf(b, "%t", x)
	case time.Time:
		b.WriteString("t:")
		fmt.Fprintf(b, "%d", x.UTC().UnixNano())
	case nil:
		b.WriteString("n:")
	default:
		// Kutilmagan tur — jim qolib ketmasin, aniq belgi bilan.
		b.WriteString("?:")
		fmt.Fprintf(b, "%v", x)
	}
}

// BalanceQuery — bir nechta kalit uchun BITTA bulk so'rovda joriy qoldiqni
// o'qiydi (§3.2 Prefetch + Snapshot). AsOf berilsa — shu vaqtgacha (nogacha,
// dona) bo'lgan harakatlar yig'indisi (Point-in-Time); nil bo'lsa — joriy
// (barcha vaqt) qoldiq.
type BalanceQuery struct {
	Register  string
	Resources []string // yig'indisi kerak bo'lgan resurs ustunlari (masalan ["quantity","amount"])
	Keys      []BalanceKey
	AsOf      *time.Time
}

// Balance — bitta kalit uchun resurslar yig'indisi.
//
// Qiymatlar ATAYLAB string (PostgreSQL NUMERIC'dan xom matn holida
// qaytariladi) — float64 EMAS. Sabab bir xil: suzuvchi nuqta yig'indi
// hisoblashda xatolik to'playdi, buxgalteriyada bu qabul qilinmaydi. Aniq
// arifmetika kerak bo'lganda (Tengo qatlamida) shu matn decimal
// kutubxonasiga o'tkaziladi — bu paketning ishi emas.
type Balance struct {
	Resources map[string]string
	At        time.Time // faqat FirstNegative: qoldiq minusga tuşgan payt
}

// NegativeQuery - Tx.FirstNegative sörovi: Keys qoldiqlari [From, To) oralig'ida qaçon minusga tuşgan.
type NegativeQuery struct {
	Register string
	Resource string
	Keys     []BalanceKey
	From     time.Time  // şu paytdagi qoldiq ham (undagi harakatlar bilan)
	To       *time.Time // nil - oxirgi harakatgaça
}

// ListBalancesQuery — registr qoldiqlarini o'lchov kalitlari bo'yicha SAHIFALAB
// o'qish (2026-09-19; 1C: Остатки virtual jadvali). BatchGetBalances kalitlarni
// chaqiruvchi beradi; bu yerda esa kalitlar registrning o'zidan olinadi
// (GROUP BY o'lchovlar), shuning uchun "barcha qoldiqlar" ro'yxati uchun.
//
// Qoldiq generatori BITTA (loyiha qarori): BatchGetBalances va ListBalances
// bir xil SQL quruvchidan foydalanadi (yo'nalish bo'yicha ishoralangan
// yig'indi), shuning uchun natijalari hech qachon ajralib ketmaydi.
type ListBalancesQuery struct {
	Register   string
	Dimensions []string // registrning BARCHA o'lchov nomlari (metadata tartibida) — GROUP BY va tartib
	Resources  []string
	Filter     map[string]any // o'lchov -> qiymat (tenglik); kalit Dimensions'da bo'lishi shart
	AsOf       *time.Time     // nil — hozirgacha (cheklovsiz)
	HideZero   bool           // barcha resurslari nol bo'lgan kalitlarni yashirish
	Limit      int            // 0 — cheklovsiz
	Offset     int
}

// BalanceRow — ListBalances natijasining bir qatori: o'lchov qiymatlari va
// resurslar (decimal matn). Tartib: o'lchovlar (Dimensions tartibida).
type BalanceRow struct {
	Dims      map[string]any
	At        time.Time // Balance.At
	Resources map[string]string
}

// LedgerBalanceQuery — BatchGetBalances'ning ledger (AccountingRegister)
// tengdoshi (Bosqich E kengaytmasi, 2026-09-09): bir nechta hisob uchun
// BITTA so'rovda debit/kredit/farq (Net) qoldig'ini o'qiydi. Registr
// balansidan farqli o'laroq bu yerda kalit BalanceKey (dimensiyalar
// kombinatsiyasi) emas, balki Account (UUID matni) — ledger jadvali
// dimensiya emas, ikkita hisob ustuniga (debit_account/credit_account)
// ega, shuning uchun alohida so'rov shakli kerak.
type LedgerBalanceQuery struct {
	Ledger    string
	Resources []string
	Accounts  []string // AccountID (UUID matni) ro'yxati — metadata.ChartOfAccountsDef.AccountID(...).String()
	AsOf      *time.Time
}

// LedgerBalance — bitta hisob uchun debit/kredit/farq (Net) yig'indisi,
// resurs nomi bo'yicha xaritalangan (masalan "amount").
//
// Balance'dagi kabi qiymatlar ATAYLAB string — float64 EMAS. Net HAM
// string, lekin bu paketning Go darajasida decimal ayirish bajarishi
// degani EMAS: Net backend tomonidan to'g'ridan-to'g'ri SQL NUMERIC
// ayirish orqali hisoblanadi (masalan storage/postgres'dagi
// batchGetLedgerBalances), BatchGetBalances'ning o'zi ham xuddi shunday
// SQL SUM(...) (Go darajasida EMAS) ishlatadi — Balance'ning doc-izohidagi
// "aniq arifmetika bu paketning ishi emas" qoidasi Go-darajasidagi
// matn-arifmetikaga tegishli, DB dvigatelining o'z NUMERIC turi ustida
// bajaradigan amaliga emas.
type LedgerBalance struct {
	Debit  map[string]string
	Credit map[string]string
	Net    map[string]string
}

// LedgerTurnoverQuery — aylanma-saldo ("оборотно-сальдовая ведомость") so'rovi,
// SUBKONTO kesimida (2026-09-19). BatchGetLedgerBalances faqat hisob bo'yicha
// beradi; buxgalter uchun asosiy hisobot esa "kontragent bo'yicha 62-hisob
// qoldig'i" kabi subconto kesimidagi qoldiq va aylanma.
//
// Har provodka IKKI "yarim"ga ajratiladi: debit tomon (debit_account +
// subconto_dt) va kredit tomon (credit_account + subconto_ct); guruhlash shu
// yarimlar bo'yicha. SubcontoBy — guruhlanadigan subconto turlari (tartib
// saqlanadi; hisobda bunday tur bo'lmasa qiymat bo'sh); Subconto — filtr
// (tur -> qiymat, ikkala tomonda ham). Davr: opening = From'dan OLDIN (net
// Dt−Kt), aylanma = [From, To], closing = To gacha (= opening + Dt − Kt).
// From nil — ochilish 0; To nil — cheklovsiz. Tartib: hisob, keyin subconto
// qiymatlari (barqaror sahifalash uchun). Limit/Offset — sahifalash.
type LedgerTurnoverQuery struct {
	Ledger     string
	Resources  []string
	Accounts   []string          // AccountID (UUID matni); bo'sh — barcha hisoblar
	SubcontoBy []string          // guruhlanadigan subconto turlari (identifikator)
	Subconto   map[string]string // filtr: subconto turi -> qiymat
	From       *time.Time
	To         *time.Time
	HideZero   bool // opening, aylanma va closing nol bo'lgan qatorlarni yashirish
	Limit      int
	Offset     int
}

// LedgerTurnoverRow — aylanma-saldoning bitta qatori. Opening/Closing — net
// (Debit − Kredit; manfiy = kredit qoldig'i), resurs nomi -> decimal matn.
type LedgerTurnoverRow struct {
	Account        string            // AccountID (UUID matni)
	Subconto       map[string]string // SubcontoBy turlari bo'yicha qiymat ("" — yo'q)
	Opening        map[string]string
	DebitTurnover  map[string]string
	CreditTurnover map[string]string
	Closing        map[string]string
}

// SliceLastQuery — periodik ma'lumot registridan "berilgan sanadagi eng so'nggi
// qiymat" (1C: СрезПоследних) so'rovi (2026-09-14).
type SliceLastQuery struct {
	Register   string       // InformationRegisterDef.Name
	Dimensions []string     // registrning BARCHA o'lchov nomlari (metadata tartibida)
	Keys       []BalanceKey // bo'sh bo'lsa — barcha o'lchov kombinatsiyalari; aks holda har kalit Dimensions to'plamiga ega bo'lishi shart
	AsOf       *time.Time   // nil — joriy (eng so'nggi)
}

// LockKey — bitta registr ichidagi bitta balans kalitini Deterministic Lock
// Ordering uchun belgilaydi (2026-09-05 qarori, qarang: Tx.Lock).
type LockKey struct {
	Register string
	Key      BalanceKey
}

// Tx — bitta tranzaksiya. Doim Commit() yoki Rollback() bilan tugaydi.
type Tx interface {
	// Lock — berilgan BARCHA kalitlarni GLOBAL DETERMINISTIK tartibda
	// (Register+BalanceKey.Hash() bo'yicha alifbo tartibida saralab)
	// tranzaksiya doirasida qulflaydi (2026-09-05 qarori — Deterministic Lock
	// Ordering, `posting` paketi PostDocument orkestratsiyasi uchun).
	//
	// MUHIM: registr jadvallari Append-Only (§1.4, Conflict Resolution) —
	// ularda "joriy qoldiq"ni ifodalovchi YAGONA, mutatsiyalanadigan qator
	// jismonan MAVJUD EMAS (qoldiq har doim tarixiy qatorlar bo'yicha
	// SUM(...) orqali hisoblanadi, qarang: BatchGetBalances). Shu sababli
	// klassik "SELECT ... FOR UPDATE" (bitta qatorni qulflash) bu yerda
	// jismonan qo'llanilmaydi — backend buning o'rniga MANTIQIY qulf
	// (masalan PostgreSQL'da pg_advisory_xact_lock) ishlatishi kerak,
	// tranzaksiya Commit()/Rollback() bo'lganda avtomatik bo'shaydigan.
	//
	// Chaqiruvchi BARCHA kerakli kalitlarni BITTA chaqiruvda berishi SHART:
	// "avval A, keyin alohida B" tartibidagi ikkita chaqiruv boshqa
	// tranzaksiya bilan teskari tartibda mos kelib, deadlock xavfini qaytarib
	// qo'yadi — global tartiblash faqat BITTA ro'yxat ICHIDA kafolatlanadi.
	Lock(ctx context.Context, keys []LockKey) error

	// BatchGetBalances — Engine.BatchGetBalances bilan BIR XIL semantika,
	// lekin USHBU tranzaksiya ichida ishlaydi. PostDocument'ning
	// "micro-check" qadami buni Lock()dan KEYIN chaqirib, prefetch paytida
	// o'qilgan qiymatlar hali ham to'g'riligini (ErrStaleState — Smart Retry)
	// tekshiradi.
	BatchGetBalances(ctx context.Context, q BalanceQuery) (map[string]Balance, error)

	// FirstNegative - har kalitning qoldig'i q oralig'ida birinçi marta minus bölgan payt (Balance.At) va şu paytdagi
	// qoldiq; minus bölmagan kalit natijada yöq. Bir paytdagi harakatlar birga hisoblanadi. Natija kaliti -
	// BatchGetBalances dagidek (O31: past_negative ogohlantirişi).
	FirstNegative(ctx context.Context, q NegativeQuery) (map[string]Balance, error)

	// ListBalances — Engine.ListBalances bilan BIR XIL semantika, USHBU
	// tranzaksiya ichida (2026-12-01, FIFO: skript `balances.X.list(...)` bilan
	// qism-kalit bo'yicha o'qigan partiyalar qulfdan keyin qayta o'qiladi).
	ListBalances(ctx context.Context, q ListBalancesQuery) ([]BalanceRow, error)

	// BatchGetLedgerBalances — Engine.BatchGetLedgerBalances bilan BIR XIL semantika, lekin USHBU tranzaksiya ichida
	// (2026-10-02: skript `ledger_balances.<Ledger>.get` o'qigan hisoblarni micro-check qilish uchun).
	BatchGetLedgerBalances(ctx context.Context, q LedgerBalanceQuery) (map[string]LedgerBalance, error)

	// ListLedgerTurnover — Engine.ListLedgerTurnover bilan BIR XIL semantika, USHBU tranzaksiya içida: skript
	// `ledger_balances.<Ledger>.list` bilan öqigan subkonto qoldiqlari qulfdan keyin şu sörov bilan qayta öqiladi.
	ListLedgerTurnover(ctx context.Context, q LedgerTurnoverQuery) ([]LedgerTurnoverRow, error)

	// BulkInsert — COPY (yoki backend mos keladigan eng tez usul) orqali
	// ko'p yozuvni bitta zarbda yozadi (§1.4: "Bulk Insert/COPY bilan darhol
	// Commit()"). Barcha recs bitta jadvalga tegishli bo'lishi kerak.
	BulkInsert(ctx context.Context, table string, recs []Record) error

	// Update — Engine.Update bilan BIR XIL semantika (optimistic concurrency,
	// Append-Only jadvalda ErrAppendOnly), lekin USHBU tranzaksiya ichida
	// (2026-09-05 qarori, Document Lifecycle — `document` paketi). Kerak
	// bo'lish sababi: PostDocument muvaffaqiyatli Commit qilishdan OLDIN
	// hujjatning o'zini "posted=true" deb belgilashi SHART — bu Movement
	// BulkInsert bilan BIR XIL tranzaksiyada bo'lmasa, nazariy jihatdan
	// "harakatlar yozildi, lekin hujjat 'ўтказилмаган' bo'lib qoldi" degan
	// yarim-holat paydo bo'lishi mumkin edi.
	Update(ctx context.Context, table, id string, fields map[string]any, expectVersion int64) error

	// DeleteWhere — shartlarga mos qatorlarni o'chiradi, o'chirilgan qatorlar
	// sonini qaytaradi (2026-09-05 qarori — Unpost, `document` paketi).
	//
	// MUHIM CHEKLOV (Append-Only, AGENTS.md rule 8'ning 2026-09-05'da
	// ONGLI ravishda qayta ko'rib chiqilgan qismi — qarang: CLAUDE.md,
	// "Unpost va Append-Only qoidasi"): agar table Register/AccountingRegister
	// (Append-Only) bo'lsa, backend implementatsiyasi where'ning FAQAT
	// "recorder_id" (va ixtiyoriy "recorder_type") ustunlariga tegishli
	// tenglik shartlaridan iborat ekanini MAJBURIY tekshirishi kerak — aks
	// holda ErrAppendOnly qaytarilishi shart. Bu — Append-Only qoidasidan
	// bitta, tor, nazorat qilinadigan istisno: "faqat shu hujjat yozgan
	// qatorlarni, faqat Unpost operatsiyasi doirasida" o'chirish mumkin,
	// erkin/keng qamrovli DELETE emas. Append-Only bo'lmagan jadvallarda
	// (masalan hujjat tabel qism jadvallari) bu cheklov qo'llanilmaydi.
	DeleteWhere(ctx context.Context, table string, where []Condition) (int64, error)

	// HasLaterMovement — Unpost xavfsizlik sharti (2026-09-05 qarori, qarang:
	// CLAUDE.md "Unpost va Append-Only qoidasi"): har bir LaterMovementCheck
	// uchun, ko'rsatilgan (registr, kalit) bo'yicha, BERILGAN davrda yoki undan
	// KEYINGI davrda VA BOSHQA recorder_id'dan yozilgan harakat bor-yo'qligini
	// tekshiradi. Natija — checks bilan BIR XIL uzunlik va tartibdagi
	// LaterMovement slice; Found bo'lsa, BlockingRecorderID chaqiruvchiga
	// (masalan `document.Unpost`) ANIQ xato xabari ("avval QAYSI hujjatni
	// bekor qilish kerak") berish imkonini beradi.
	//
	// Bu — to'liq Sequence Tracker/bog'lanish grafigi (hali qurilmagan) EMAS,
	// balki tor, oraliq tekshiruv: faqat "period" ustuni bo'yicha solishtiradi.
	// BIR XIL davrdagi boshqa hujjat ham "keyingi" hisoblanadi, agar u KEYINROQ
	// o'tkazilgan bo'lsa (harakat id'si - UUIDv7 - kattaroq; AfterID, 2026-12-19):
	// avval faqat `period >` edi va bir daqiqada yozilgan kirim/sotuvni ko'rmasdi -
	// kirim bekor qilinib qoldiq manfiy bo'lardi. Oddiy `>=` emas: unda bir xil
	// davrdagi ikki hujjat bir-birini to'sib, ikkalasini ham bekor qilib
	// bo'lmasdi. Orqa sanali iste'molchi (sotuv 5-sanada, kirim 10-sanada) bu
	// tekshiruvga ko'rinmaydi - uni `non_negative` (registr resursi) ushlaydi.
	HasLaterMovement(ctx context.Context, checks []LaterMovementCheck) ([]LaterMovement, error)

	// HasLaterLedgerEntry — HasLaterMovement'ning `ledger_*` (AccountingRegister)
	// jadvallari uchun tengdoshi (Bosqich B, 2026-09-05). Register'lardagi
	// LaterMovementCheck bilan BIR XIL maqsad ("Unpost xavfsiz — shu kalitga
	// undan keyin hech kim yozmaganmi"), lekin ledger jadvalining ASIMMETRIK
	// tuzilishiga (bitta qator IKKI hisobga — debit_account VA credit_account —
	// tegishli, har biriga o'z subconto'si bilan) mos, ALOHIDA so'rov shakli
	// bilan: har LaterLedgerEntryCheck BITTA "tomon" (bitta hisob + o'sha
	// tomonning subconto to'plami)ni tekshiradi — chaqiruvchi (`document.
	// Unpost`) debit va credit tomonlarini IKKITA alohida Check sifatida
	// beradi. Natija — checks bilan BIR XIL uzunlik/tartibdagi LaterMovement
	// slice (HasLaterMovement bilan bir xil natija turi qayta ishlatiladi).
	HasLaterLedgerEntry(ctx context.Context, checks []LaterLedgerEntryCheck) ([]LaterMovement, error)

	// NextNumber — hujjat raqamlari hisoblagichidan (docType, periodKey)
	// juftligi uchun KEYINGI tartib raqamini oladi (2026-09-17). Birinchi
	// chaqiruvda 1, keyin 2, 3, ... — qator yo'q bo'lsa o'zi yaratiladi.
	//
	// Tranzaksiya ICHIDA bajariladi va shu qatorni qulflaydi: ikki parallel
	// hujjat yaratish bir xil raqam ololmaydi (ikkinchisi birinchisining
	// Commit/Rollback'ini kutadi). Rollback bo'lsa raqam QAYTIB kelmaydi —
	// hisoblagich oshgan holicha qoladi degani emas: rollback butun UPSERT'ni
	// bekor qiladi, ya'ni o'sha raqam keyingi hujjatga beriladi.
	//
	// docType — metadata.DocumentDef.Name, periodKey — metadata.NumberingDef.
	// PeriodKey(...) natijasi ("" — davrsiz, "2026", "2026-09").
	NextNumber(ctx context.Context, docType, periodKey string) (int64, error)

	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// LaterMovementCheck — Tx.HasLaterMovement uchun bitta so'rov: "Register
// ichida, Key bo'yicha, AfterPeriod'dan keyin, ExcludeRecorderID'dan BOSHQA
// recorder yozgan harakat bormi?" (Unpost xavfsizlik sharti, 2026-09-05).
type LaterMovementCheck struct {
	Register          string
	Key               BalanceKey
	AfterPeriod       time.Time
	ExcludeRecorderID string
	// AfterID (2026-12-19) - shu hujjatning AfterPeriod'dagi eng keyingi harakati id'si. Berilsa, AfterPeriod bilan
	// BIR XIL davrdagi harakat ham "keyingi" hisoblanadi, agar uning id'si kattaroq bo'lsa: harakat id'lari o'tkazish
	// paytida UUIDv7 bilan yaratiladi, ya'ni o'tkazish tartibini beradi. Bo'sh bo'lsa - faqat `period > AfterPeriod`.
	AfterID string
	// ExpenseOnly (0.60.1) - faqat çiqim "keyingi" hisoblanadi: undan keyingi yana bir kirim bu yozuvga tayanmaydi.
	ExpenseOnly bool
}

// LaterLedgerEntryCheck — Tx.HasLaterLedgerEntry uchun bitta so'rov: "Ledger
// ichida, Account (VA uning Subconto to'plami) bo'yicha, AfterPeriod'dan
// keyin, ExcludeRecorderID'dan BOSHQA recorder debit_account YOKI
// credit_account sifatida shu hisobga (mos subconto bilan) yozganmi?"
// (Bosqich B, 2026-09-05).
//
// Account — hisobning storage darajasidagi barqaror identifikatori
// (metadata.ChartOfAccountsDef.AccountID(name).String() — UUID matni),
// AccountDef.Name emas: ledger jadvalining debit_account/credit_account
// ustunlari aynan shu qiymatni saqlaydi (qarang: metadata/accounting.go,
// AccountID doc-izohi).
//
// Subconto — solishtiriladigan tomonning subconto xaritasi (kalit —
// SubcontoTypeDef.Name, qiymat — ref identifikatori) — canonical JSON
// tenglik sifatida solishtiriladi (PostgreSQL JSONB'ning o'zi strukturaviy
// tenglikni ta'minlaydi, matn darajasidagi kalit tartibi ahamiyatsiz).
// Bo'sh/nil bo'lishi mumkin (hisob hech qanday subconto talab qilmasa).
type LaterLedgerEntryCheck struct {
	Ledger            string
	Account           string
	Subconto          map[string]string
	AfterPeriod       time.Time
	ExcludeRecorderID string
	// AfterID - LaterMovementCheck.AfterID bilan bir xil qoida (provodka id'si, UUIDv7, o'tkazish tartibi).
	AfterID string
}

// LaterMovement — Tx.HasLaterMovement'ning bitta natijasi.
type LaterMovement struct {
	Found bool

	// BlockingRecorderID — Found bo'lsa, misol sifatida topilgan (LIMIT 1)
	// keyingi harakatni yozgan hujjatning recorder_id'si — "avval ANIQ
	// QAYSI hujjatni Unpost qilish kerak" degan aniq xato xabari uchun.
	// Found == false bo'lsa — bo'sh.
	BlockingRecorderID string
}

// Engine — StorageEngine kontrakti (§1.1, Master Decision Log).
//
//	type StorageEngine interface {
//	    Insert(ctx, rec) error
//	    Update(ctx, table, id, fields) error
//	    Find(ctx, q) ([]Record, error)
//	    BeginTx(ctx) (Transaction, error)
//	}
//
// Dastlabki hujjatdagi to'rttaga BatchGetBalances qo'shildi: §3.2'dagi
// Prefetch + Snapshot oqimi buni ALOHIDA, bulk operatsiya sifatida talab
// qiladi — oddiy Find bilan N ta alohida so'rov qilish N marta round-trip
// degani, bu aynan oldini olmoqchi bo'lgan narsa.
type Engine interface {
	BeginTx(ctx context.Context) (Tx, error)

	// TimePrecision - baza vaqtni şu aniqlikkaça yaxlitlab saqlaydi (0 - nanosekund, yaxlitlanmaydi). RegisterKeys shu
	// aniqlik bilan kalit tuzadi: bazada bitta bölgan ikki vaqt qulfda ham bitta bölişi şart.
	TimePrecision() time.Duration

	// Insert — bitta yozuvni tranzaksiyasiz yozadi (masalan admin/AI
	// Configurator qo'lda spravochnik qo'shganda). Ko'p yozuv — Tx.BulkInsert.
	Insert(ctx context.Context, rec Record) error

	// Update — mavjud yozuvni yangilaydi. expectVersion >= 0 bo'lsa,
	// optimistic concurrency tekshiriladi: DB'dagi joriy version mos
	// kelmasa ErrStaleState qaytadi (§1.4, Smart Retry). expectVersion < 0
	// bo'lsa, tekshiruvsiz yoziladi (faqat ichki/administrativ ishlatish
	// uchun — oddiy oqim doim versiyani tekshirishi kerak).
	//
	// table Append-Only bo'lsa (Register / AccountingRegister harakatlari),
	// ErrAppendOnly qaytadi — bu jadvallarga UPDATE strukturaviy jihatdan
	// taqiqlangan (Conflict Resolution: Append-Only, Sync Decision Log).
	Update(ctx context.Context, table, id string, fields map[string]any, expectVersion int64) error

	// Find — oddiy shartlar bo'yicha qidiradi.
	Find(ctx context.Context, q Query) ([]Record, error)

	// Count - q.Where shartiga mos qatorlar soni (B38, 2026-12-01: ro'yxat sanagichlari).
	// Limit/Offset/OrderBy e'tiborga olinmaydi.
	Count(ctx context.Context, q Query) (int64, error)

	// BatchGetBalances — bir nechta kalit uchun BITTA so'rovda qoldiqlarni
	// o'qiydi. Natijada topilmagan kalit UMUMAN yo'q (nol emas) — chaqiruvchi
	// "harakat bo'lmagan" bilan "qoldiq nolga teng"ni farqlay olishi kerak.
	BatchGetBalances(ctx context.Context, q BalanceQuery) (map[string]Balance, error)

	// BatchGetLedgerBalances — BatchGetBalances'ning ledger (AccountingRegister)
	// tengdoshi: bir nechta hisob uchun BITTA so'rovda debit/kredit/net
	// qoldig'ini o'qiydi. Natijada topilmagan hisob UMUMAN yo'q (nol emas) —
	// BatchGetBalances bilan bir xil semantika. Tx'da SIBLING YO'Q — `posting`
	// paketi ledger uchun prefetch/micro-check mexanizmini ATAYLAB
	// ishlatmaydi (qarang: posting/post.go, lockKeysForLedgers doc-izohi),
	// shuning uchun bu metod faqat tranzaksiyasiz o'qish uchun (masalan
	// `api` paketining hisobot/balans endpoint'i) kerak.
	BatchGetLedgerBalances(ctx context.Context, q LedgerBalanceQuery) (map[string]LedgerBalance, error)

	// ListBalances — registr qoldiqlari o'lchov kalitlari bo'yicha, sahifalanadigan
	// (ListBalancesQuery). BatchGetBalances bilan BIR generator.
	ListBalances(ctx context.Context, q ListBalancesQuery) ([]BalanceRow, error)

	// ListLedgerTurnover — aylanma-saldo, subconto kesimida, sahifalanadigan
	// (LedgerTurnoverQuery). Yig'indilar backend'da aniq (PostgreSQL NUMERIC,
	// SQLite butun son) — Go'da float yo'q.
	ListLedgerTurnover(ctx context.Context, q LedgerTurnoverQuery) ([]LedgerTurnoverRow, error)

	// ListRegisterTurnover — balance registr uchun "qoldiq va aylanmalar"
	// (1C: ОстаткиИОбороты): har o'lchov kaliti uchun davr boshidagi qoldiq,
	// davr ichidagi kirim va chiqim, davr oxiridagi qoldiq. Bitta generator
	// (RegisterTurnoverQuery doc-izohi).
	ListRegisterTurnover(ctx context.Context, q RegisterTurnoverQuery) ([]RegisterTurnoverRow, error)

	// ListRegisterPeriodTurnover — balance registr aylanmalari davr bo'yicha bo'lingan
	// (kun/hafta/oy/chorak/yil/hujjat; RegisterPeriodTurnoverQuery). Faqat harakatlardan.
	ListRegisterPeriodTurnover(ctx context.Context, q RegisterPeriodTurnoverQuery) ([]RegisterPeriodTurnoverRow, error)

	// RunQuery — so'rov tilining neytral rejasini (PlanQuery, query paketi yasagan) bajaradi: backend rejadan O'Z SQL'ini yasaydi
	// (storage/sqlgen), qiymatlar parametr (bind) bo'lib boradi, natija rejadagi turlarga keltiriladi (decimal — aniq matn).
	// FAQAT O'QISH: PostgreSQL'da read-only tranzaksiya. args — nom -> qiymat (turi rejadagi parametr turiga mos bo'lishi shart).
	RunQuery(ctx context.Context, plan *PlanQuery, args map[string]any, opts QueryOptions) (*QueryResult, error)

	// Upsert — noperiodik ma'lumot registri (`info_` jadvallari, 2026-09-14):
	// keyColumns (o'lchovlar) bo'yicha qator bo'lsa qolgan ustunlar
	// yangilanadi, bo'lmasa qo'shiladi (jadvalda har kalit uchun doim bitta
	// joriy qator). FAQAT `info_` jadvallari; Record.ID bo'sh bo'lishi shart
	// (bu jadvallarda sintetik id yo'q). keyColumns "period"ni o'z ichiga olsa
	// — ErrAppendOnly: periodik registr tarixi qayta yozilmaydi. `info_`
	// jadvallarida Update/DeleteWhere ham ErrAppendOnly qaytaradi — periodik
	// qator faqat Insert, noperiodik faqat Upsert orqali yoziladi.
	Upsert(ctx context.Context, rec Record, keyColumns []string) error

	// SliceLast — periodik ma'lumot registri: har bir o'lchov kombinatsiyasi
	// uchun `period <= AsOf` bo'lgan eng so'nggi qator (AsOf nil — eng
	// so'nggisi). Natija o'lchovlar bo'yicha tartiblangan; hech qanday qatori
	// bo'lmagan kalit natijada umuman yo'q.
	SliceLast(ctx context.Context, q SliceLastQuery) ([]Record, error)
}

// RegisterTurnoverQuery — balance registr uchun "qoldiq va aylanmalar"
// (2026-09-19, OneBase `ОстаткиИОбороты` usuli, 1C mantig'i).
//
//   - Boshlang'ich qoldiq — From'dan OLDINGI barcha harakatlar (yo'nalish bo'yicha
//     ishoralangan). Jamlanma yoqilgan bo'lsa: From oyidan oldingi oylar jamlanmadan
//   - oy boshidan From'gacha bo'lgan "dum" harakatlardan (qoldiq generatori bilan
//     bir xil g'oya). From nil — boshlang'ich qoldiq yo'q (nol), butun tarix davr.
//   - Kirim/chiqim — [From, To] (ikkala chegara ham kiradi) oralig'idagi harakatlardan
//     (receipt / expense alohida yig'iladi; jamlanma sof ishorali, kirim/chiqimni
//     ajratmaydi, shuning uchun bu qism DOIM harakatlardan — O(davr harakatlari)).
//   - Oxirgi qoldiq = boshlang'ich + kirim − chiqim (To'gacha).
//
// Tartib — o'lchovlar (to'liq, barqaror sahifalash). Yig'indilar backend'da aniq.
type RegisterTurnoverQuery struct {
	Register   string
	Dimensions []string // registrning BARCHA o'lchov nomlari (metadata tartibida)
	Resources  []string
	Filter     map[string]any // o'lchov -> qiymat (tenglik)
	From, To   *time.Time     // To nil — yuqori chegarasiz
	HideZero   bool           // boshlang'ich, kirim va chiqimi nol bo'lgan kalitlarni yashirish
	Limit      int            // 0 — cheklovsiz
	Offset     int
}

// RegisterTurnoverRow — bitta o'lchov kaliti uchun qoldiq va aylanmalar
// (resurs nomi -> decimal matn).
type RegisterTurnoverRow struct {
	Dims    map[string]any
	Opening map[string]string
	Receipt map[string]string
	Expense map[string]string
	Closing map[string]string
}

// Davr bo'yicha bo'lish darajalari (RegisterPeriodTurnoverQuery.Period), UTC ("devor
// soati"). Kalit ko'rinishi: day "2026-09-05", week — HAFTA BOSHI (dushanba) sanasi
// "2026-09-07", month "2026-09", quarter "2026-Q3", year "2026", recorder — hujjat id.
const (
	PeriodDay      = "day"
	PeriodWeek     = "week"
	PeriodMonth    = "month"
	PeriodQuarter  = "quarter"
	PeriodYear     = "year"
	PeriodRecorder = "recorder"
)

// PeriodLevels — ruxsat etilgan darajalar (tartib bilan).
var PeriodLevels = []string{PeriodDay, PeriodWeek, PeriodMonth, PeriodQuarter, PeriodYear, PeriodRecorder}

// RegisterPeriodTurnoverQuery — balance registr "aylanmalari" davr bo'yicha (1C:
// Обороты(Начало, Конец, Периодичность), OneBase `Обороты()` darajasi): har (davr,
// tanlangan o'lchovlar) uchun kirim, chiqim va aylanma (kirim − chiqim). Hisob
// FAQAT harakatlardan (jamlanma sof ishorali, kirim/chiqimni ajratmaydi); harakati
// bo'lmagan davr qatori chiqmaydi (bo'shliqlar to'ldirilmaydi). Boshlang'ich/oxirgi
// qoldiq YO'Q (u yig'ma qoldiq talab qiladi — RegisterTurnoverQuery). Tartib: davr
// (recorder darajasida — hujjatning birinchi harakati vaqti), keyin o'lchovlar.
type RegisterPeriodTurnoverQuery struct {
	Register   string
	Period     string   // PeriodLevels'dan biri
	Dimensions []string // guruhlanadigan o'lchovlar (bo'sh — davr bo'yicha jami)
	Resources  []string
	Filter     map[string]any // o'lchov -> qiymat (tenglik); istalgan registr o'lchovi
	Where      []Condition    // ölçovlarga murakkab şartlar (Filter bilan VA), ustunlari - faqat registr ölçovi
	From, To   *time.Time
	HideZero   bool // kirim ham, chiqim ham nol qatorlarni yashirish
	// WithBalances — har (davr, o'lchovlar) qatori uchun davr boshidagi va oxiridagi qoldiqni
	// ham hisoblash (1C: ОстаткиИОбороты(..., Периодичность)): boshlang'ich = From'dan oldingi
	// qoldiq (jamlanma bo'lsa undan) + oldingi davrlar aylanmasi (oyna funksiyasi), oxirgi =
	// boshlang'ich + kirim − chiqim. PeriodRecorder bilan mos emas. HideZero bu holda
	// boshlang'ich, kirim va chiqimi nol qatorlarni yashiradi.
	WithBalances bool
	// FillGaps — harakatsiz davr qatorlari ham chiqadi (1C МетодДополнения): oraliqdagi (From/To yoki
	// natijadagi eng erta/eng kech davr) har davr uchun har o'lchov guruhi qatori; harakatsiz davrda
	// kirim/chiqim nol, qoldiq oldingi davr oxiridan ko'chiriladi (FillPeriodGaps). Sahifalash va HideZero
	// to'ldirishdan KEYIN Go'da qo'llanadi (davrlar soni MaxFillPeriods bilan cheklangan). PeriodRecorder bilan mos emas.
	FillGaps bool
	Limit    int
	Offset   int
}

// RegisterPeriodTurnoverRow — bitta (davr, o'lchovlar) qatori. RecorderType faqat
// PeriodRecorder darajasida to'ldiriladi (Period — recorder_id).
type RegisterPeriodTurnoverRow struct {
	Period       string
	RecorderType string
	Dims         map[string]any
	Receipt      map[string]string
	Expense      map[string]string
	Turnover     map[string]string
	// Opening/Closing — faqat WithBalances bo'lganda to'ldiriladi.
	Opening map[string]string
	Closing map[string]string
}

// QueryOptions — so'rov bajarilish chegaralari.
type QueryOptions struct {
	// MaxRows — natija qatorlari chegarasi (0 — DefaultMaxQueryRows). Oshsa ErrResultTooLarge.
	MaxRows int
}

// DefaultMaxQueryRows — QueryOptions.MaxRows standart qiymati (xotira himoyasi).
const DefaultMaxQueryRows = 100000

// QueryResult — so'rov natijasi: ustunlar (rejadan) va qatorlar (o'rin bo'yicha). Qiymat turlari: decimal — string (reja shkalasida),
// int — int64, bool, timestamp — time.Time (UTC), uuid/string — string, NULL — nil.
type QueryResult struct {
	Columns []PlanColumn
	Rows    [][]any
}

// NumberRaiser - hisoblagiçni kamida last gaça kötaradi (pasaytirmaydi): zaxiradan tiklangan bazaga undagidan keyingi raqamli
// hujjatlar narigi bazadan qaytganda (api/exchange_restored.go). Ikkala backend tranzaksiyasi bajaradi.
type NumberRaiser interface {
	RaiseNumber(ctx context.Context, docType, periodKey string, last int64) error
}
