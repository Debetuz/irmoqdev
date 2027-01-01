package posting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/internal/sequence"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// defaultMaxAttempts — Smart Retry chegarasi (Input.MaxAttempts berilmasa).
// storage.ErrStaleState uzluksiz qaytaversa ham (masalan juda yuqori
// raqobat), oqim ABADIY aylanib qolmasligi uchun aniq chegara kerak.
const defaultMaxAttempts = 5

// ErrAlreadyPosted — hujjat allaqachon o'tkazilgan (posted=true): qayta Post
// harakat va provodkalarni IKKILANTIRARDI (2026-09-14'da API testi bilan
// qayta hosil qilingan xato). Qayta o'tkazish uchun avval document.Unpost.
var ErrAlreadyPosted = errors.New("hujjat allaqachon o'tkazilgan (posted)")

// ErrMarkedForDeletion — hujjat o'chirishga belgilangan (deleted=true,
// 2026-09-18): 1C'dagidek bunday hujjatni o'tkazib bo'lmaydi — avval belgini
// olib tashlash kerak (document.SetDeletionMark).
var ErrMarkedForDeletion = errors.New("hujjat o'chirishga belgilangan")

// Input — bitta PostDocument chaqiruvi uchun barcha kirish ma'lumotlari.
//
// DIQQAT (2026-09-05 qarori): Period va DocumentID bu yerda ATAYLAB oddiy
// maydon sifatida berilgan — Document.HeaderFields'dan avtomatik "shu
// maydon = sana" deb topilmaydi. Sabab: metadata darajasida "period" nomi
// reservedFieldNames'da (metadata/loader.go) — hech qanday HeaderField
// "period" deb nomlana olmaydi, va hozircha "qaysi header maydon hujjat
// sanasini bildiradi" degan ALOHIDA metadata konstruktsiyasi yo'q (bu —
// hali qurilmagan, kelajakdagi hujjat life-cycle qatlamining ishi). Shu
// sababli bu ma'lumotni ANIQ BILGAN chaqiruvchi (masalan kelajakdagi
// "PostSale" business-oqimi, u Sale.date maydoni borligini o'zi biladi)
// uzatishi — PostDocument esa buni HAR QANDAY hujjat turi uchun bir xilda,
// taxmin qilmasdan qabul qiladi.
type Input struct {
	// Document — qaysi hujjat turi ekanini (TengoScript, PostRegisterDefs,
	// ...) bildiruvchi metadata ta'rifi.
	Document *metadata.DocumentDef

	// DocumentID — ushbu KONKRET hujjat nusxasining ID'si (recorder_id
	// sifatida yoziladi). Hujjatning o'zi ALLAQACHON mavjud deb qabul
	// qilinadi (uni yaratish — hali qurilmagan hujjat life-cycle qatlamining
	// ishi, "Провести" faqat MAVJUD hujjat ustida ishlaydi).
	DocumentID string

	// Period — registr harakatlariga yoziladigan "davr" (colPeriod).
	// Chaqiruvchi tomonidan aniq beriladi (qarang: Input doc-izohi).
	Period time.Time

	// Header/Sections — businesslogic.ScriptContext.Header/.Sections bilan
	// bir xil shakl va ma'no.
	Header   map[string]interface{}
	Sections map[string][]map[string]interface{}

	// ExpectVersion — Header/Sections o'qilgan paytdagi hujjat versiyasi (2026-12-19). > 0 bo'lsa hujjat faqat
	// shu versiyada turgan bo'lsa o'tkaziladi; boshqa versiya — storage.ErrStaleState (o'qish va o'tkazish
	// orasida tahrir bo'lgan, berilgan mazmun eskirgan). 0 — tekshirilmaydi (eski chaqiruvchilar).
	ExpectVersion int64

	// Prefetch — skript ishga tushishidan OLDIN o'qilishi kerak bo'lgan
	// registr qoldiqlari so'rovlari. Har bir storage.BalanceQuery HAR BIR
	// urinishda (shu jumladan Smart Retry qayta urinishlarida) qaytadan
	// bajariladi — qarang: doc.go, "Kanonik oqim", 1-qadam.
	Prefetch []storage.BalanceQuery

	// Operative — 1C'dagi operativ o'tkazish rejimi (2026-09-16): skriptga
	// `operative` global sifatida beriladi. Qaysi holat operativ ekanini
	// chaqiruvchi belgilaydi (api: hujjat sanasi bugun bo'lsa) — Period kabi,
	// bu paket soat/vaqt zonasini taxmin qilmaydi.
	Operative bool

	// BalancesUpTo - qoldiqlar şu paytgaça öqiladi (upto.go): sanagaça tiklaş, undan keyingi hujjatlar ötkazilgan holda.
	BalancesUpTo *time.Time

	// CheckPast - oldingi sanalardagi qoldiq ham tekşirilsin (storage.PastShortages): hujjat sanasida (Operative bölmasa) va
	// WithReplaced harakatlari olingan oraliqda. Natija - Result.PastShortages, ötkazişga tösiq emas. Foydalanuvçi ötkazayotganda
	// yoqiladi; qayta ötkazişda (api/repost.go) yoqilmaydi - u yerda tartibni navbatning özi tekşiradi.
	CheckPast bool

	// OwnSequence - ketma-ketlik belgisini çaqiruvçining özi yuritadi (qayta ötkaziş navbati, api/repost.go). Aks holda orqa
	// sanali hujjat undan keyin eskirgan guruhlarni öz tranzaksiyasida belgilaydi.
	OwnSequence bool

	// Check - çaqiruvçining öz tekşiruvi (masalan kelişuv, api/approval_print.go). Ötkaziş tranzaksiyasi içida, hujjat qatori
	// ExpectVersion'da "ötkazilgan" deb belgilangandan keyin çaqiriladi: hujjat Commit'gaça özgara olmaydi. Xato - Rollback.
	// Faqat tx orqali öqiydi (store boşqa ulaniş).
	Check func(ctx context.Context, tx storage.Tx) error

	// MaxAttempts — Smart Retry chegarasi. 0 (yoki manfiy) bo'lsa,
	// defaultMaxAttempts ishlatiladi.
	MaxAttempts int
}

// Result — muvaffaqiyatli Post() natijasi.
type Result struct {
	// Movements — bazaga YOZILGAN harakatlar (audit/log uchun; ular
	// allaqachon Commit qilingan).
	Movements []businesslogic.Movement

	// Entries — bazaga YOZILGAN provodkalar (Bosqich B, 2026-09-05;
	// AccountingRegister — qarang businesslogic.Entry).
	Entries []businesslogic.Entry

	// Records — bazaga YOZILGAN, hujjatga bo'ysunuvchi ma'lumot registri
	// qatorlari (2026-09-14; qarang businesslogic.InfoRecord).
	Records []businesslogic.InfoRecord

	// Number — o'tkazishda ajratilgan hujjat raqami (faqat `numbering.assign: post` va raqam hali
	// berilmagan bo'lsa; aks holda bo'sh).
	Number string

	// Attempts — nechinchi urinishda muvaffaqiyatga erishilgani (1 —
	// birinchi urinishdayoq, qayta urinish bo'lmagan).
	Attempts int

	// Notifications — skriptdagi `notify(...)` (B72); chaqiruvchi Commit'dan keyin yuboradi.
	Notifications []businesslogic.Notification
	// Messages — skriptdagi `user_message(...)` (2026-12-07); Commit'dan keyin foydalanuvchiga.
	Messages []string
	// Outbox — o'tkazishda navbatga qo'yilgan xabarlar soni (2026-12-07); chaqiruvchi yuboruvchini uyg'otadi.
	Outbox int
	// PastShortages - Input.CheckPast: hujjat ötdi, lekin öz sanasida yoki undan keyin (ShortageError.At) qoldiq yetmaydi.
	PastShortages []*storage.ShortageError
}

// Post — PostDocument orkestratsiyasi (qarang: doc.go, "Kanonik oqim").
// engine parametri orqali skript motori almashtirilishi mumkin (qarang:
// businesslogic.Engine) — oddiy chaqiruvlar uchun businesslogic.NewTengoEngine()
// yetarli (qarang: PostDocument, quyida).
func Post(ctx context.Context, reg *metadata.SchemaRegistry, store storage.Engine, engine businesslogic.Engine, in Input) (*Result, error) {
	if err := validateInput(reg, in); err != nil {
		return nil, err
	}
	// Taqiqlash sanasi (2026-12-01, B2; 1C "Дата запрета изменения"): yopilgan davrga o'tkazib bo'lmaydi.
	if err := storage.CheckPeriodLock(ctx, store, in.Period); err != nil {
		return nil, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
	}

	// Davr yopuvchi hujjat (B57): ketma-ketlik shu sanagacha tiklangan bo'lishi shart (FIFO tannarxi to'g'ri).
	if in.Document.ClosesPeriod {
		if err := storage.CheckSequence(ctx, store, in.Period); err != nil {
			return nil, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
		}
		if err := checkUnposted(ctx, reg, store, in); err != nil {
			return nil, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
		}
	}

	maxAttempts := in.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = defaultMaxAttempts
	}

	exclusive := in.Document.ClosesPeriod // sozlamalar qulfi (storage.LockSettings); davr yopuvçi sanani özi yozadi
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		var number string
		closedInTx := false
		var past []*storage.ShortageError
		res, committed, err := postAttempt(ctx, reg, store, engine, in, &number, &closedInTx, &exclusive, &past)
		if err != nil {
			return nil, err
		}
		// Taqiqlaş sanasi odatda Commit'dan oldin şu tranzaksiyada yoziladi (6.9-qadam); sozlamalarni tranzaksiyada
		// saqlamaydigan Engine uçun (test soxtalari) - avvalgidek Commit'dan keyin.
		if committed && in.Document.ClosesPeriod && !closedInTx {
			if err := storage.ClosePeriod(ctx, store, in.DocumentID, in.Period); err != nil {
				return nil, fmt.Errorf("posting: %s o'tkazildi, lekin taqiqlash sanasi qo'yilmadi (qo'lda qo'ying): %w", in.Document.Name, err)
			}
		}
		if committed {
			return &Result{Movements: res.Movements, Entries: res.Entries, Records: res.Records, Number: number, Attempts: attempt, Notifications: res.Notifications, Messages: res.Messages, Outbox: len(res.Outbox), PastShortages: past}, nil
		}
		// committed == false, err == nil: micro-check eskirgan holatni topdi
		// (storage.ErrStaleState sinfidagi vaziyat) — Smart Retry, butun
		// oqim (prefetch'dan) qaytadan.
	}
	return nil, fmt.Errorf(
		"posting: Post: %d marta urinildi, baribir eskirgan holat (Smart Retry chegarasiga yetildi — %w)",
		maxAttempts, storage.ErrStaleState,
	)
}

// PostDocument — qulaylik uchun: bevosita businesslogic.NewTengoEngine()
// bilan ishga tushiradi (hozirgi yagona skript motori). Yangi kod Post()ni
// Engine interfeysi orqali chaqirishi TAVSIYA ETILADI (testlar va kelajakdagi
// muqobil motorlar uchun) — lekin oddiy chaqiruvchilar uchun bu funksiya
// qulayroq.
func PostDocument(ctx context.Context, reg *metadata.SchemaRegistry, store storage.Engine, in Input) (*Result, error) {
	return Post(ctx, reg, store, businesslogic.NewTengoEngine(), in)
}

func validateInput(reg *metadata.SchemaRegistry, in Input) error {
	if reg == nil {
		return fmt.Errorf("posting: Post: reg (SchemaRegistry) nil bo'lishi mumkin emas")
	}
	if in.Document == nil {
		return fmt.Errorf("posting: Post: Input.Document nil bo'lishi mumkin emas")
	}
	if in.DocumentID == "" {
		return fmt.Errorf("posting: Post: Input.DocumentID bo'sh bo'lishi mumkin emas")
	}
	if in.Period.IsZero() {
		return fmt.Errorf("posting: Post: Input.Period berilmagan (nol vaqt)")
	}
	for i, q := range in.Prefetch {
		if _, ok := reg.Register(q.Register); !ok {
			return fmt.Errorf("posting: Post: Input.Prefetch[%d]: noma'lum registr %q", i, q.Register)
		}
	}
	return nil
}

// postAttempt — Smart Retry tsiklining BITTA urinishi. Qaytarilgan
// (nil, false, nil) — micro-check eskirgan holatni topdi, tashqi tsikl qayta
// urinishi kerak. (nil, false, err) — tuzatib bo'lmaydigan xato (Rollback
// allaqachon bajarilgan). (res, true, nil) — muvaffaqiyatli Commit, res —
// yozilgan harakat/provodka/ma'lumot registri qatorlari.
func postAttempt(ctx context.Context, reg *metadata.SchemaRegistry, store storage.Engine, engine businesslogic.Engine, in Input, assigned *string, closedInTx, exclusive *bool, past *[]*storage.ShortageError) (*businesslogic.RunResult, bool, error) {
	// ---- 0-qadam: hujjat holati (2026-09-14) ----
	//
	// O'tkazilgan hujjat rad etiladi (ErrAlreadyPosted) — skript ham ishga
	// tushmaydi. O'qilgan version 6.5-qadamda tx.Update'ga beriladi: o'qish va
	// yozish orasida hujjat boshqa tranzaksiya tomonidan o'tkazilsa yoki
	// tahrirlansa — storage.ErrStaleState va Rollback. Bu holat Smart Retry
	// qilinmaydi: Input.Header/Sections chaqiruvchidan kelgan, hujjat
	// o'zgargan bo'lsa ular eskirgan — qayta urinish eski ma'lumotni o'tkazardi.
	docTable := postgres.DocumentTable(in.Document.Name)
	docVersion, docNumber, err := readUnpostedVersion(ctx, store, docTable, in)
	if err != nil {
		return nil, false, err
	}

	// ---- 1-qadam: Prefetch (tranzaksiyasiz, Engine darajasida) ----
	prefetchSnapshot := make([]map[string]storage.Balance, len(in.Prefetch))
	scriptPrefetch := make(map[string]interface{}, len(in.Prefetch))
	for i, q := range in.Prefetch {
		bal, err := store.BatchGetBalances(ctx, q)
		if err != nil {
			return nil, false, fmt.Errorf("posting: prefetch (registr %q): %w", q.Register, err)
		}
		prefetchSnapshot[i] = bal
		scriptPrefetch[q.Register] = balancesToScriptValue(bal)
	}

	// ---- 2-qadam: Tengo ----
	//
	// `balances.<Registr>.get(dims)` (2026-09-16) — Prefetch'ning skript o'zi
	// so'raydigan shakli: o'qilgan har bir kalit reads'da qoladi, 4-qadamda
	// qulflanadi va 5-qadamda qayta tekshiriladi (Prefetch bilan bir xil
	// kafolat, lekin skript kalitlarni oldindan e'lon qilmaydi).
	closing := &closingReads{reg: reg, in: in}
	sctx, reads, lreads, err := scriptContext(ctx, reg, store, in, scriptPrefetch, closing)
	if err != nil {
		return nil, false, err
	}
	res, err := engine.Run(reg, in.Document.TengoScript, sctx)
	// Hujjat kengaytmalari (B40, 2026-12-01): asos skriptdan keyin, xuddi shu kontekstda, nom tartibida;
	// har biri oldingi natijani `doc_movements` sifatida ko'radi, natijalari qo'shiladi.
	for _, ext := range in.Document.Extensions {
		if err != nil {
			break
		}
		xctx := sctx
		xctx.Prior = res
		var xres *businesslogic.RunResult
		xres, err = engine.Run(reg, ext.TengoScript, xctx)
		if err != nil {
			err = fmt.Errorf("kengaytma %s: %w", ext.Name, err)
			break
		}
		res.Append(xres)
	}
	if err != nil {
		// Skript xatosi — bu HAR DOIM DARHOL to'xtatiladi, retry qilinmaydi
		// (qarang: doc.go, "Nega storage.ErrInsufficientStock bu paketda
		// Go kodida TEKSHIRILMAYDI").
		return nil, false, fmt.Errorf("posting: %s: skript ijrosida xato: %w", in.Document.Name, err)
	}

	// Himoyaviy tekshiruv: businesslogic.Run() registr/ledger NOMINI global
	// metadata.SchemaRegistry bo'yicha tekshiradi (adapter.go), lekin "shu
	// KONKRET hujjat turi shu registrga/ledgerga harakat yozishga HAQLIMI"
	// (Document.PostRegisters/PostLedgers) — buni Run() bilmaydi (u Document
	// haqida umuman bexabar). Shu sababli bu tekshiruv shu yerda, MAJBURIY.
	if err := validatePostRegisters(in.Document, res.Movements); err != nil {
		return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
	}
	if err := validatePostLedgers(in.Document, res.Entries); err != nil {
		return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
	}

	if err := validatePostCalcRegisters(in.Document, res.Calcs); err != nil {
		return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
	}
	if err := validatePostInfoRegisters(in.Document, res.Records); err != nil {
		return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
	}

	registered := registrationPeriods(res.Calcs)
	if err := storage.CheckRegistrationLock(ctx, store, registered...); err != nil {
		return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
	}

	// Outbox (2026-12-07): jadval tranzaksiyadan OLDIN yaratiladi (SQLite DDL qulfi; kerak bo'lgandagina).
	if len(res.Outbox) > 0 {
		ob, ok := store.(storage.OutboxStore)
		if !ok {
			return nil, false, fmt.Errorf("posting: %s: outbox.send - bu saqlash backend'i xabar navbatini qo'llamaydi", in.Document.Name)
		}
		if err := ob.EnsureOutbox(ctx); err != nil {
			return nil, false, fmt.Errorf("posting: %s: outbox jadvali: %w", in.Document.Name, err)
		}
	}

	// Tranzaksiyadan OLDIN (2026-12-27 sinovi): harakat yozuvlari tuziladi, tarkibiy hujjat havolalari va amaldagi
	// `non_negative` qoidalari öqiladi. Bu öqişlar `store` orqali, yaʼni puldagi BOŞQA ulaniş bilan bajariladi:
	// tranzaksiya içida (öz ulanişini va qulflarni uşlab) ular ikkinçi ulanişni kutardi va bir vaqtda puldagi
	// ulanişlar soniga teng ötkaziş boşlansa (PostgreSQL, standart 25) hammasi bir-birini kutib osilib qolardi.
	// Tekşiruvlar avval ham tranzaksiyadan taşqaridagi ulanişda edi - natija özgarmaydi.
	form := storage.KeysOf(store)
	byRegister, err := buildRecords(reg, form, in, res.Movements)
	if err != nil {
		return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
	}
	registers := make([]string, 0, len(byRegister))
	for r := range byRegister {
		registers = append(registers, r)
	}
	sort.Strings(registers) // deterministik tartib (log/debug, testlar uchun)
	replaced := replacedOf(ctx)
	nnActive := make(map[string][]string, len(registers))
	activeRules := func(r string) error {
		rd := reg.Registers[r]
		if _, done := nnActive[r]; done || rd == nil {
			return nil
		}
		nn, err := storage.ActiveNonNegative(ctx, store, rd.NonNegativeRules())
		if err != nil {
			return fmt.Errorf("posting: %s: %w", in.Document.Name, err)
		}
		nnActive[r] = nn
		return nil
	}
	for _, r := range registers {
		if err := verifyAnyDocRefs(ctx, store, reg, in.Document, r, byRegister[r]); err != nil {
			return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
		}
		if err := activeRules(r); err != nil {
			return nil, false, err
		}
	}
	for r := range replaced {
		if err := activeRules(r); err != nil {
			return nil, false, err
		}
	}

	// ---- 3-qadam: BeginTx ----
	tx, err := store.BeginTx(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("posting: %s: tranzaksiya ochilmadi: %w", in.Document.Name, err)
	}
	finished := false
	rollback := func() {
		if !finished {
			_ = tx.Rollback(ctx)
			finished = true
		}
	}
	defer rollback()

	// ---- 4-qadam: Lock (Deterministic Lock Ordering) ----
	//
	// Register va ledger kalitlari BITTA ro'yxatda, BITTA Lock() chaqiruvida
	// beriladi (storage/types.go, Tx.Lock doc-izohi: "Chaqiruvchi BARCHA
	// kerakli kalitlarni BITTA chaqiruvda berishi SHART" — aks holda boshqa
	// tranzaksiya bilan teskari tartibda mos kelib, deadlock xavfi bor).
	// Ledger kalitlari "ledger:" prefiksi bilan alohida nom maydonida
	// (qarang: lockKeysForLedgers) — chunki bir xil nom bitta Register VA
	// bitta AccountingRegister uchun ISHLATILISHI mumkin (nomlar faqat OʻZ
	// kind'i ICHIDA global unikal, qarang: metadata/loader.go, claim()).
	lockKeys, err := lockKeysFor(reg, form, res.Movements)
	if err != nil {
		return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
	}
	lockKeys = append(lockKeys, lockKeysForLedgers(reg, res.Entries)...)
	// Skript o'qigan qoldiq kalitlari ham qulflanadi: aks holda micro-check va
	// Commit orasida boshqa hujjat shu qoldiqni o'zgartira olardi (masalan
	// skript o'qigan, lekin harakat yozmagan kalit).
	lockKeys = append(lockKeys, reads.lockKeys()...)
	lockKeys = append(lockKeys, lreads.lockKeys()...)
	// Input.Prefetch kalitlari ham (2026-12-20, tekşiruv №11): ular quyida micro-check qilinadi, lekin qulflanmasa
	// micro-check va Commit orasida boşqa hujjat şu qoldiqni özgartira olardi (PostgreSQL; SQLite'da yozuvçi bitta).
	lockKeys = appendPrefetchLocks(reg, form, lockKeys, in.Prefetch)
	// Tahrirlab qayta ötkazişda eski harakatlar kalitlari ham: ularning qoldig'i quyida tekşiriladi (WithReplaced).
	for r, recs := range replaced {
		rd, ok := reg.Register(r)
		if !ok {
			continue
		}
		for _, rec := range recs {
			lockKeys = append(lockKeys, form.Lock(rd, form.Key(rd, rec.Fields).Dims))
		}
	}
	if err := tx.Lock(ctx, lockKeys); err != nil {
		return nil, false, fmt.Errorf("posting: %s: qulflashda xato: %w", in.Document.Name, err)
	}

	// ---- 5-qadam: micro-check ----
	for i, q := range in.Prefetch {
		fresh, err := tx.BatchGetBalances(ctx, q)
		if err != nil {
			return nil, false, fmt.Errorf("posting: %s: micro-check (registr %q): %w", in.Document.Name, q.Register, err)
		}
		if !balancesEqual(prefetchSnapshot[i], fresh) {
			rollback()
			return nil, false, nil
		}
	}

	balances := tx
	if in.BalancesUpTo != nil {
		balances = upToTx{Tx: tx, to: *in.BalancesUpTo}
	}
	stale, err := reads.changed(ctx, balances)
	if err != nil {
		return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
	}
	if !stale {
		if stale, err = lreads.changed(ctx, balances); err != nil {
			return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
		}
	}
	if stale {
		rollback()
		return nil, false, nil
	}

	// ---- 6-qadam: registr bo'yicha guruhlangan yozuvlar (yuqorida tuzilgan) BulkInsert ----
	var short []*storage.ShortageError // hamma registrdan yig'iladi: foydalanuvçi hammasini birdan körsin (0.61)
	checkPast := func(r string) error {
		if !in.CheckPast {
			return nil
		}
		change := storage.PastChange{Added: byRegister[r], Removed: replaced[r]}
		if !in.Operative {
			change.Date = &in.Period
		}
		late, err := storage.PastShortages(ctx, tx, form, reg.Registers[r], nnActive[r], change)
		if err != nil {
			return fmt.Errorf("posting: %s: %w", in.Document.Name, err)
		}
		*past = append(*past, late...)
		return nil
	}
	for _, r := range registers {
		if err := tx.BulkInsert(ctx, postgres.RegisterTable(r), byRegister[r]); err != nil {
			if len(short) > 0 { // oldingi registrdagi yetişmovçilik - asosiy sabab, avvalgidek şu aytiladi
				return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, storage.Shortages(short))
			}
			return nil, false, fmt.Errorf("posting: %s: BulkInsert (registr %q): %w", in.Document.Name, r, err)
		}
		// 6.0.1: `non_negative` (2026-12-19) - shu hujjat kamaytirgan kalitlar qoldig'i manfiy bo'lmasin.
		if rd := reg.Registers[r]; rd != nil {
			nn := nnActive[r]
			found, err := storage.CheckNonNegative(ctx, balances, form, rd, nn, byRegister[r], 1, replaced[r])
			if err != nil {
				return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
			}
			short = append(short, found...)
			if len(short) == 0 {
				if err := checkPast(r); err != nil {
					return nil, false, err
				}
			}
		}
	}

	// 6.0.2: tahrirlab qayta ötkazişda yangi mazmun bu registrga UMUMAN yozmasa (qatorlar öçirilgan) ham eski
	// harakatlar olib taşlangan - kalitlari tekşiriladi.
	oldRegisters := make([]string, 0, len(replaced))
	for r := range replaced {
		if _, written := byRegister[r]; !written && reg.Registers[r] != nil {
			oldRegisters = append(oldRegisters, r)
		}
	}
	sort.Strings(oldRegisters)
	for _, r := range oldRegisters {
		found, err := storage.CheckNonNegative(ctx, balances, form, reg.Registers[r], nnActive[r], nil, 1, replaced[r])
		if err != nil {
			return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
		}
		short = append(short, found...)
		if len(short) == 0 {
			if err := checkPast(r); err != nil {
				return nil, false, err
			}
		}
	}
	if err := storage.Shortages(short); err != nil {
		return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
	}

	// ---- 6.1-qadam: Entry -> Record, ledger bo'yicha guruhlab BulkInsert
	// (Bosqich B, 2026-09-05) ----
	byLedger, err := buildLedgerRecords(reg, in, res.Entries)
	if err != nil {
		return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
	}
	ledgers := make([]string, 0, len(byLedger))
	for l := range byLedger {
		ledgers = append(ledgers, l)
	}
	// Jadval nomi tartibida: sxema yangilaniş ham jurnallarni şu tartibda qulflaydi (storage/postgres, postingOrder).
	sort.Slice(ledgers, func(i, j int) bool { return postgres.LedgerTable(ledgers[i]) < postgres.LedgerTable(ledgers[j]) })

	for _, l := range ledgers {
		if err := tx.BulkInsert(ctx, postgres.LedgerTable(l), byLedger[l]); err != nil {
			return nil, false, fmt.Errorf("posting: %s: BulkInsert (ledger %q): %w", in.Document.Name, l, err)
		}
		if err := VerifyEntrySides(ctx, tx, reg, l, byLedger[l]); err != nil {
			return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
		}
	}

	// ---- 6.2-qadam: hujjatga bo'ysunuvchi ma'lumot registrlari (2026-09-14) ----
	//
	// Qulf/micro-check YO'Q: ma'lumot registrida qoldiq tushunchasi yo'q. Bir
	// xil o'lchov(+period) boshqa hujjat tomonidan allaqachon yozilgan bo'lsa —
	// PK buzilishi (storage.ErrDuplicate) va butun Post Rollback
	// (foydalanuvchi bilan kelishilgan unikallik qoidasi, 1C kabi).
	byInfo, err := buildInfoRecords(reg, in, res.Records)
	if err != nil {
		return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
	}
	infoNames := make([]string, 0, len(byInfo))
	for n := range byInfo {
		infoNames = append(infoNames, n)
	}
	sort.Strings(infoNames)
	for _, n := range infoNames {
		if err := tx.BulkInsert(ctx, postgres.InfoRegisterTable(n), byInfo[n]); err != nil {
			return nil, false, fmt.Errorf("posting: %s: BulkInsert (ma'lumot registri %q): %w", in.Document.Name, n, err)
		}
	}

	// ---- 6.3-qadam: hisob-kitob registri yozuvlari (2026-10-02) — qulf/micro-check kerak emas ----
	byCalc, err := buildCalcRecords(in, res.Calcs)
	if err != nil {
		return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
	}
	calcNames := make([]string, 0, len(byCalc))
	for n := range byCalc {
		calcNames = append(calcNames, n)
	}
	sort.Strings(calcNames)
	for _, n := range calcNames {
		if err := tx.BulkInsert(ctx, postgres.CalcRegisterTable(n), byCalc[n]); err != nil {
			return nil, false, fmt.Errorf("posting: %s: BulkInsert (hisob-kitob registri %q): %w", in.Document.Name, n, err)
		}
	}

	// ---- 6.5-qadam: hujjatning o'zini "posted=true" deb belgilash ----
	//
	// 2026-09-05 qarori (ROADMAP.md §2.1, band 3 — "ЕТИШМАЙДИГАН боғлаш"):
	// Movement'lar yozilgani hujjatning ЎЗИ "ўтказилган" deb belgilanishini
	// AVTOMATIK anglatmaydi — bu ikkinchi, alohida yozuv. Ular BIR XIL
	// tranzaksiyada (shu Commit'gacha) bo'lishi SHART: aks holda muvaffaqiyatli
	// Movement yozuvi + "hali ham posted=false" hujjat degan yarim-holat
	// nazariy yuzaga kelishi mumkin edi (masalan ikkinchi yozuv muvaffaqiyatsiz
	// bo'lsa). expectVersion — 0-qadamda o'qilgan version (2026-09-14'gacha
	// -1, ya'ni tekshirilmas edi): parallel ikkinchi Post yoki tahrir shu
	// yerda storage.ErrStaleState oladi va uning harakatlari Rollback bo'ladi —
	// qayta Post ikkilanishining poyga holatdagi varianti ham yopiladi.
	postedFields := map[string]any{"posted": true}
	// Hujjat sanasi (2026-12-06, 1C kabi): o'tkazilgan hujjatning sanasi = harakatlar sanasi (period), shunda
	// ro'yxat, jurnal va registr qoldig'i bitta sanaga tayanadi.
	if !in.Period.IsZero() {
		postedFields[metadata.DocumentDateColumn] = in.Period
	}
	// Uzluksiz raqamlash (2026-10-01, `numbering.assign: post`): raqam SHU tranzaksiyada, eng oxirgi
	// qadamda (hisoblagich qatori Commit'gacha qulflanadi) ajratiladi. Raqam allaqachon bor bo'lsa
	// (Unpost'dan keyingi qayta o'tkazish) — o'zgarmaydi: berilgan raqam qayta ishlatilmaydi.
	if n := in.Document.Numbering; n != nil && n.AssignOnPost && docNumber == "" {
		seq, err := tx.NextNumber(ctx, in.Document.Name, n.PeriodKey(in.Period))
		if err != nil {
			return nil, false, fmt.Errorf("posting: %s: raqam ajratilmadi: %w", in.Document.Name, err)
		}
		number, err := n.FormatCtx(ctx, seq, in.Period)
		if err != nil {
			return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
		}
		postedFields["number"] = number
		*assigned = number
	}
	if err := tx.Update(ctx, docTable, in.DocumentID, postedFields, docVersion); err != nil {
		return nil, false, fmt.Errorf("posting: %s: hujjatni 'posted=true' deb belgilashda xato: %w", in.Document.Name, err)
	}
	if in.Check != nil {
		if err := in.Check(ctx, tx); err != nil {
			return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
		}
	}

	// Outbox (2026-12-07): xabarlar SHU tranzaksiyada - Rollback bo'lsa tashqi tizimga hech narsa ketmaydi.
	if len(res.Outbox) > 0 {
		otx, ok := tx.(storage.OutboxTx)
		if !ok {
			return nil, false, fmt.Errorf("posting: %s: outbox.send - tranzaksiya xabar navbatini qo'llamaydi", in.Document.Name)
		}
		now := time.Now().UTC()
		msgs := make([]storage.OutboxMessage, 0, len(res.Outbox))
		for _, m := range res.Outbox {
			id, err := uuid.NewV7()
			if err != nil {
				return nil, false, err
			}
			msgs = append(msgs, storage.OutboxMessage{ID: id.String(), Endpoint: m.Endpoint, Method: m.Method, Path: m.Path, Body: m.Body,
				Headers: m.Headers, Key: m.Key, RecorderType: in.Document.Name, RecorderID: in.DocumentID, NextAt: now, CreatedAt: now})
		}
		if _, err := otx.PutOutbox(ctx, msgs); err != nil {
			return nil, false, fmt.Errorf("posting: %s: outbox: %w", in.Document.Name, err)
		}
	}

	// ---- 6.8-qadam: tarix hodisasi va ketma-ketlik (2027-01-02) ----
	// Ikkalasi şu tranzaksiyada: avval ular Commit'dan keyin yozilar va xatosi yutilardi. Keyingi hujjatlar qulf ostida
	// qidiriladi (şu kalitlarga boşqa hujjat yoza olmaydi), sozlamalar qulfi esa hali olinmagan.
	if err := storage.LogAction(ctx, tx, storage.ObjectAction{Kind: "document", Object: in.Document.Name, ID: in.DocumentID, Action: "post",
		Detail: in.Period.UTC().Format(time.RFC3339), Row: in.Header}); err != nil {
		return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
	}
	var outdated []storage.SequenceKey
	if !in.OwnSequence && sequence.Needed(in.Document) {
		rd, err := storage.ReaderOf(tx)
		if err == nil {
			outdated, err = sequence.Posted(ctx, rd, in.Document, in.DocumentID, nil)
		}
		if err != nil {
			return nil, false, fmt.Errorf("posting: %s: ketma-ketlik: %w", in.Document.Name, err)
		}
	}

	// ---- 6.9-qadam: taqiqlaş sanasi va ketma-ketlik tranzaksiya içida qayta (2026-12-20, tekşiruv №9) ----
	// Tranzaksiyadan oldingi tekşiruv bilan Commit orasida taqiqlaş sanasi özgarsa, hujjat yopilgan davrga ötib
	// ketardi. Umumiy qulf bilan qayta öqiladi (yozuvçi kutadi), davr yopuvçi hujjat taqiqlaş sanasini şu yerda yozadi.
	if _, ok := tx.(storage.SettingsStore); ok {
		mark, err := storage.LockSettings(ctx, tx, outdated, exclusive)
		if err != nil {
			return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
		}
		if cc, ok := tx.(storage.CommitChecker); ok {
			cc.BeforeCommit(closing.underLock)
		} else if err := closing.underLock(ctx, tx); errors.Is(err, storage.ErrTxRestart) {
			rollback()
			return nil, false, nil
		} else if err != nil {
			return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
		}
		if err := storage.CheckPeriodLock(ctx, tx, in.Period); err != nil {
			return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
		}
		if err := storage.CheckRegistrationLock(ctx, tx, registered...); err != nil {
			return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
		}
		if in.Document.ClosesPeriod {
			if err := storage.CheckSequence(ctx, tx, in.Period); err != nil {
				return nil, false, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
			}
			if err := storage.ClosePeriod(ctx, tx, in.DocumentID, in.Period); err != nil {
				return nil, false, fmt.Errorf("posting: %s: taqiqlaş sanasi qöyilmadi: %w", in.Document.Name, err)
			}
			*closedInTx = true
		}
		if err := mark(); errors.Is(err, storage.ErrTxRestart) {
			rollback()
			return nil, false, nil
		} else if err != nil {
			return nil, false, fmt.Errorf("posting: %s: ketma-ketlik belgisi: %w", in.Document.Name, err)
		}
	}

	// ---- 7-qadam: Commit ----
	if err := tx.Commit(ctx); err != nil {
		return nil, false, fmt.Errorf("posting: %s: commit xatosi: %w", in.Document.Name, err)
	}
	finished = true // Commit muvaffaqiyatli — endi defer'dagi Rollback chaqirilmasin

	return res, true, nil
}

// readUnpostedVersion — hujjat qatorini o'qiydi: topilmasa storage.ErrNotFound,
// o'tkazilgan bo'lsa ErrAlreadyPosted, aks holda joriy version (optimistic
// concurrency uchun).
func readUnpostedVersion(ctx context.Context, store storage.Engine, docTable string, in Input) (int64, string, error) {
	recs, err := store.Find(ctx, storage.Query{
		Table: docTable,
		Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: in.DocumentID}},
	})
	if err != nil {
		return 0, "", fmt.Errorf("posting: %s (%s): hujjatni o'qishda xato: %w", in.Document.Name, in.DocumentID, err)
	}
	if len(recs) == 0 {
		return 0, "", fmt.Errorf("posting: %s (%s): %w", in.Document.Name, in.DocumentID, storage.ErrNotFound)
	}
	if deleted, _ := recs[0].Fields["deleted"].(bool); deleted {
		return 0, "", fmt.Errorf("posting: %s (%s): %w — o'tkazish uchun avval belgini olib tashlang", in.Document.Name, in.DocumentID, ErrMarkedForDeletion)
	}
	if posted, _ := recs[0].Fields["posted"].(bool); posted {
		return 0, "", fmt.Errorf("posting: %s (%s): %w — qayta o'tkazish uchun avval Unpost qiling", in.Document.Name, in.DocumentID, ErrAlreadyPosted)
	}
	version, ok := recs[0].Fields["version"].(int64)
	if !ok {
		return 0, "", fmt.Errorf("posting: %s (%s): hujjatning version ustuni o'qilmadi (tur: %T)", in.Document.Name, in.DocumentID, recs[0].Fields["version"])
	}
	// Chaqiruvchi Header/Sections'ni qaysi versiyadan o'qigan bo'lsa, o'tkazish faqat o'sha versiyaga qo'llanadi
	// (2026-12-19): aks holda o'qish va o'tkazish orasidagi tahrir qabul qilinib, ESKI mazmun o'tkazilardi.
	if in.ExpectVersion > 0 && version != in.ExpectVersion {
		return 0, "", fmt.Errorf("posting: %s (%s): hujjat o'qilgandan keyin o'zgartirilgan (version %d, o'qilgani %d) — qaytadan o'tkazing: %w",
			in.Document.Name, in.DocumentID, version, in.ExpectVersion, storage.ErrStaleState)
	}
	number, _ := recs[0].Fields["number"].(string)
	return version, number, nil
}

// balancesToScriptValue — store.BatchGetBalances() natijasini
// (map[string]storage.Balance, BalanceKey.Hash()'ga qarab) Tengo skriptiga
// `prefetch.<Register>` sifatida uzatiladigan oddiy Go qiymatiga aylantiradi.
// Shakl: {balanceKeyHash: {resourceName: "matn qiymat", ...}, ...}. Qarang:
// doc.go, "Ataylab qurilmagan" — skript ICHIDAN shu hash'ni qayta hisoblash
// hozircha mumkin emas, shuning uchun skript buni faqat "hammasini aylanib
// chiqish" uslubida ishlata oladi.
func balancesToScriptValue(bal map[string]storage.Balance) map[string]interface{} {
	out := make(map[string]interface{}, len(bal))
	for hash, b := range bal {
		res := make(map[string]interface{}, len(b.Resources))
		for name, v := range b.Resources {
			res[name] = v
		}
		out[hash] = res
	}
	return out
}

// balancesEqual — ikkita BatchGetBalances natijasini (prefetch va
// micro-check paytida o'qilgan) solishtiradi. Farq — kalitning o'zi
// paydo/yo'q bo'lgani (topilgan/topilmagan holat o'zgargan) YOKI biror
// resurs qiymati matn sifatida boshqacha bo'lsa (decimal.String() canonical
// bo'lgani uchun matn taqqoslash yetarli — qarang: businesslogic/decimal.go).
func balancesEqual(a, b map[string]storage.Balance) bool {
	if len(a) != len(b) {
		return false
	}
	for hash, ba := range a {
		bb, ok := b[hash]
		if !ok {
			return false
		}
		if len(ba.Resources) != len(bb.Resources) {
			return false
		}
		for name, va := range ba.Resources {
			vb, ok := bb.Resources[name]
			if !ok || va != vb {
				return false
			}
		}
	}
	return true
}

// validatePostRegisters — Run() natijasidagi HAR BIR Movement'ning registri
// Document.PostRegisters (Link'dan keyin: PostRegisterDefs()) ro'yxatida
// e'lon qilinganini tekshiradi. businesslogic.Run() faqat registr NOMINING
// metadata.SchemaRegistry'da UMUMAN mavjudligini biladi — "aynan SHU hujjat
// turi shu registrga harakat yozishga haqlimi" degan tor tekshiruv Document
// darajasida, demak shu yerda bo'lishi kerak.
func validatePostRegisters(doc *metadata.DocumentDef, movements []businesslogic.Movement) error {
	allowed := make(map[string]bool, len(doc.PostRegisterDefs()))
	for _, r := range doc.PostRegisterDefs() {
		allowed[r.Name] = true
	}
	for _, m := range movements {
		if !allowed[m.Register] {
			return fmt.Errorf("skript Register.%s'ga harakat yozdi, lekin Document.%s.post_registers ro'yxatida bunday registr e'lon qilinmagan", m.Register, doc.Name)
		}
	}
	return nil
}

// lockKeysFor — Run() natijasidagi HAR BIR Movement'dan uning registr
// ta'rifidagi Dimensions qiymatlarini ajratib, storage.LockKey ro'yxatini
// quradi. Registr NOMI Run() ichida (adapter.go, movementsNamespace.IndexGet)
// allaqachon tekshirilgan bo'lsa-da, bu yerda YANA tekshiriladi — himoyaviy
// dasturlash (defensive programming), chunki bu funksiya Run()ning ICHKI
// implementatsiyasiga ishonmasdan, faqat OMMAVIY Movement/RegisterDef
// shartnomasiga tayanishi kerak.
func lockKeysFor(reg *metadata.SchemaRegistry, form storage.RegisterKeys, movements []businesslogic.Movement) ([]storage.LockKey, error) {
	keys := make([]storage.LockKey, 0, len(movements))
	for _, m := range movements {
		rd, ok := reg.Register(m.Register)
		if !ok {
			return nil, fmt.Errorf("noma'lum registr %q (Run() natijasida bo'lishi kutilmagan holat)", m.Register)
		}
		for _, d := range rd.Dimensions {
			if _, ok := m.Fields[d.Name]; !ok {
				return nil, fmt.Errorf("registr %q harakatida o'lchov %q yo'q (Run() bu holatni allaqachon rad etishi kerak edi)", m.Register, d.Name)
			}
		}
		// lock_by bo'lsa — yirikroq kalit (qarang RegisterDef.LockBy).
		keys = append(keys, form.Lock(rd, m.Fields))
	}
	return keys, nil
}

// buildRecords — Run() natijasidagi Movement'larni registr bo'yicha guruhlab,
// storage.Record'ga aylantiradi: engine-implicit maydonlar (id, recorder_id,
// recorder_type, line_no, period — qarang: businesslogic/movement.go,
// engineImplicitFields) shu yerda to'ldiriladi, chunki ular skriptga UMUMAN
// KO'RINMAYDI (businesslogic.validateMovementFields ularni ATAYLAB rad
// etadi).
//
// line_no — HAR BIR REGISTR ICHIDA alohida, 1'dan boshlab ketma-ket (1C'dagi
// "har registrning o'z qator raqamlash tartibi" konventsiyasiga mos — bitta
// tabel qatori bir nechta registrga harakat yozishi mumkin, va ularning
// navbati mustaqil).
//
// Ölçovlar qulf va tekşiruvdagi bilan bir xil körinişda yoziladi (storage.RegisterKeys): SQLite'da UUID ham matn, turli
// harfda yozilgan bitta tovar ikki qoldiqqa bölinardi.
func buildRecords(reg *metadata.SchemaRegistry, form storage.RegisterKeys, in Input, movements []businesslogic.Movement) (map[string][]storage.Record, error) {
	out := make(map[string][]storage.Record, 4)
	lineNo := make(map[string]int, 4)

	for _, m := range movements {
		id, err := uuid.NewV7()
		if err != nil {
			return nil, fmt.Errorf("UUIDv7 generatsiyasida xato: %w", err)
		}

		lineNo[m.Register]++
		fields := make(map[string]any, len(m.Fields)+3)
		for k, v := range m.Fields {
			fields[k] = v
		}
		if rd, ok := reg.Register(m.Register); ok {
			if err := form.Check(rd, fields); err != nil {
				return nil, err
			}
			fields = form.Dims(rd, fields)
		}
		fields["recorder_id"] = in.DocumentID
		fields["recorder_type"] = in.Document.Name
		fields["line_no"] = int64(lineNo[m.Register])
		fields["period"] = in.Period

		out[m.Register] = append(out[m.Register], storage.Record{
			Table:  postgres.RegisterTable(m.Register),
			ID:     id.String(),
			Fields: fields,
		})
	}
	for r, recs := range out {
		var resources []metadata.FieldDef
		for _, rd := range in.Document.PostRegisterDefs() {
			if rd.Name == r {
				resources = rd.Resources
			}
		}
		sameColumns(recs, resources)
	}
	return out, nil
}

// sameColumns - bitta jadvalga yoziladigan yozuvlarni bir xil maydonlar töplamiga keltiradi: skript ixtiyoriy
// atributni (yoki resursni) faqat bazi qatorlarda bergan bölsa, qolganlarida u böş (resurs - nol) bölib qöşiladi.
// Avval bunday hujjat SQLite'da rad etilar ("bir xil ustunlar töplami"), PostgreSQL'da esa ustunlar birinçi
// yozuvdan olingani uçun keyingi qatorlardagi qiymat JIM yöqolar edi (2026-12-27 sinovi). Hamma qatorda berilmagan
// maydon avvalgidek yuborilmaydi (ustunning öz standart qiymati).
func sameColumns(recs []storage.Record, resources []metadata.FieldDef) {
	if len(recs) < 2 {
		return
	}
	all := map[string]bool{}
	for _, r := range recs {
		for k := range r.Fields {
			all[k] = true
		}
	}
	for _, r := range recs {
		if len(r.Fields) == len(all) {
			continue
		}
		for k := range all {
			if _, ok := r.Fields[k]; ok {
				continue
			}
			var zero any
			for _, f := range resources {
				if f.Name != k {
					continue
				}
				switch f.Type {
				case metadata.TypeDecimal:
					zero = "0"
				case metadata.TypeInt64:
					zero = int64(0)
				}
			}
			r.Fields[k] = zero
		}
	}
}

// ---------------------------------------------------------------------------
// AccountingRegister (ledger) — Bosqich B, 2026-09-05
// ---------------------------------------------------------------------------

// validatePostLedgers — validatePostRegisters'ning ledger tengdoshi: Run()
// natijasidagi HAR BIR Entry'ning Ledger'i Document.PostLedgers (Link'dan
// keyin: PostLedgerDefs()) ro'yxatida e'lon qilinganini tekshiradi.
func validatePostLedgers(doc *metadata.DocumentDef, entries []businesslogic.Entry) error {
	allowed := make(map[string]bool, len(doc.PostLedgerDefs()))
	for _, ar := range doc.PostLedgerDefs() {
		allowed[ar.Name] = true
	}
	for _, e := range entries {
		if !allowed[e.Ledger] {
			return fmt.Errorf("skript entries.%s.add(...) chaqirdi, lekin Document.%s.post_ledgers ro'yxatida bunday AccountingRegister e'lon qilinmagan", e.Ledger, doc.Name)
		}
	}
	return nil
}

// ledgerLockPrefix — lockKeysForLedgers'da ishlatiladigan LockKey.Register
// maydonining prefiksi. Ledger nomlari Register nomlari bilan bir xil
// bo'lishi mumkin (nomlar faqat OʻZ kind'i ICHIDA global unikal — qarang:
// metadata/loader.go, claim()), shuning uchun advisory lock kalit maydoni
// register va ledger o'rtasida ATAYLAB ajratiladi (aks holda "Stock" nomli
// Register va "Stock" nomli AccountingRegister bir xil qulf raqamiga tushib
// qolishi mumkin edi — zararsiz, lekin keraksiz ortiqcha serialize qilish).
const ledgerLockPrefix = "ledger:"

// lockKeysForLedgers — Run() natijasidagi HAR BIR Entry'dan ikkita LockKey
// hosil qiladi (debit hisob va credit hisob uchun alohida — bitta provodka
// IKKI hisobga tegishli). Subconto ATAYLAB kalitga kiritilmaydi (hisobning
// o'zi bo'yicha qulflash yetarli va soddaroq — ortiqcha qulflash hech qachon
// noto'g'ri natijaga olib kelmaydi, faqat zararsiz qo'shimcha kutish,
// qarang: storage/postgres/postgres.go, advisoryLockKey doc-izohi).
//
// Bu yerda register'lardan farqli, HALI HECH QANDAY ledger-balans
// prefetch/micro-check mexanizmi YO'Q (ROADMAP.md'da ham ATAYLAB
// belgilangan — hozircha faqat Deterministic Lock Ordering ta'minlanadi,
// "printsip bir xil" talabiga mos, lekin haqiqiy balans tekshiruvi
// kelajakdagi ish).
//
// 2026-09-18: kalit — hisob ID'si (UUID), nomi emas: dasturda qo'shilgan
// hisobning nomi yo'q. document.Unpost ham AYNAN shu kalitni (bazadagi
// debit_account/credit_account qiymati) ishlatadi — ikkalasi bir-birini
// haqiqatan bloklashi uchun bir xil bo'lishi SHART.
func lockKeysForLedgers(reg *metadata.SchemaRegistry, entries []businesslogic.Entry) []storage.LockKey {
	keys := make([]storage.LockKey, 0, len(entries)*2)
	for _, e := range entries {
		for _, id := range []any{entrySide(reg, e.Ledger, e.DebitAccountID, e.DebitAccount), entrySide(reg, e.Ledger, e.CreditAccountID, e.CreditAccount)} {
			if id != nil {
				keys = append(keys, storage.LockKey{Register: ledgerLockPrefix + e.Ledger, Key: storage.BalanceKey{Dims: map[string]any{"account": id}}})
			}
		}
	}
	return keys
}

// entryAccountID — Entry'dagi hisob ID'si. businesslogic resolver orqali
// to'ldiradi; bo'sh bo'lsa (masalan boshqa Engine implementatsiyasi yoki
// testdagi soxta natija) — oldindan belgilangan hisob nomidan deterministik
// ID (seed bilan bir xil formula).
func entryAccountID(reg *metadata.SchemaRegistry, ledger, id, ref string) string {
	if id != "" {
		return strings.ToLower(id)
	}
	if ar, ok := reg.AccountingRegister(ledger); ok && ar.Chart() != nil {
		return ar.Chart().AccountID(ref).String()
	}
	return ref
}

// entrySide - bazaga yoziladigan hisob ID si; balansdan taşqari provodkaning böş tomoni - nil (NULL).
func entrySide(reg *metadata.SchemaRegistry, ledger, id, ref string) any {
	if id == "" && ref == "" {
		return nil
	}
	return entryAccountID(reg, ledger, id, ref)
}

// buildLedgerRecords — buildRecords'ning ledger tengdoshi: Run() natijasidagi
// Entry'larni ledger bo'yicha guruhlab, storage.Record'ga aylantiradi.
//
// debit_account/credit_account — Entry'dagi hisob ID'si (2026-09-18'dan
// businesslogic resolver bazadagi hisoblar rejasidan to'ldiradi — dasturda
// qo'shilgan hisoblar ham; qarang entryAccountID). SubcontoDt/SubcontoCt kanonik JSON matn
// sifatida seriализация qilinadi (Go encoding/json — map bo'yicha
// avtomatik alifbo tartibida kalitlar; PostgreSQL JSONB baribir strukturaviy
// solishtiradi, lekin barqaror matn ko'rinishi debug/audit uchun foydali).
func buildLedgerRecords(reg *metadata.SchemaRegistry, in Input, entries []businesslogic.Entry) (map[string][]storage.Record, error) {
	out := make(map[string][]storage.Record, 2)
	lineNo := make(map[string]int, 2)

	for _, e := range entries {
		if _, ok := reg.AccountingRegister(e.Ledger); !ok {
			return nil, fmt.Errorf("noma'lum AccountingRegister %q (Run() natijasida bo'lishi kutilmagan holat)", e.Ledger)
		}

		id, err := uuid.NewV7()
		if err != nil {
			return nil, fmt.Errorf("UUIDv7 generatsiyasida xato: %w", err)
		}
		subDt, err := marshalSubconto(e.SubcontoDt)
		if err != nil {
			return nil, fmt.Errorf("entries.%s: subconto_dt seriализация xatosi: %w", e.Ledger, err)
		}
		subCt, err := marshalSubconto(e.SubcontoCt)
		if err != nil {
			return nil, fmt.Errorf("entries.%s: subconto_ct seriализация xatosi: %w", e.Ledger, err)
		}

		lineNo[e.Ledger]++
		fields := make(map[string]any, len(e.Fields)+7)
		for k, v := range e.Fields {
			fields[k] = v
		}
		fields["recorder_id"] = in.DocumentID
		fields["recorder_type"] = in.Document.Name
		fields["line_no"] = int64(lineNo[e.Ledger])
		fields["period"] = in.Period
		fields["debit_account"] = entrySide(reg, e.Ledger, e.DebitAccountID, e.DebitAccount)
		fields["credit_account"] = entrySide(reg, e.Ledger, e.CreditAccountID, e.CreditAccount)
		fields["subconto_dt"] = subDt
		fields["subconto_ct"] = subCt

		out[e.Ledger] = append(out[e.Ledger], storage.Record{
			Table:  postgres.LedgerTable(e.Ledger),
			ID:     id.String(),
			Fields: fields,
		})
	}
	for _, recs := range out {
		sameColumns(recs, nil) // ixtiyoriy atribut faqat bazi provodkalarda berilgan bölsa
	}
	return out, nil
}

// validatePostInfoRegisters — validatePostLedgers'ning ma'lumot registri
// tengdoshi (2026-09-14): skript yozgan har bir registr Document.
// PostInfoRegisters ro'yxatida bo'lishi shart.
func validatePostInfoRegisters(doc *metadata.DocumentDef, records []businesslogic.InfoRecord) error {
	allowed := make(map[string]bool, len(doc.PostInfoRegisterDefs()))
	for _, ir := range doc.PostInfoRegisterDefs() {
		allowed[ir.Name] = true
	}
	for _, r := range records {
		if !allowed[r.Register] {
			return fmt.Errorf("skript records.%s.add(...) chaqirdi, lekin Document.%s.post_info_registers ro'yxatida bunday InformationRegister e'lon qilinmagan", r.Register, doc.Name)
		}
	}
	return nil
}

// buildInfoRecords — InfoRecord'larni registr bo'yicha storage.Record'ga
// aylantiradi: recorder_id/recorder_type, line_no (har registr ichida 1'dan)
// va periodik registrda period = Input.Period (hujjat sanasi).
func buildInfoRecords(reg *metadata.SchemaRegistry, in Input, records []businesslogic.InfoRecord) (map[string][]storage.Record, error) {
	out := make(map[string][]storage.Record, 2)
	lineNo := make(map[string]int, 2)
	for _, r := range records {
		ir, ok := reg.InformationRegister(r.Register)
		if !ok {
			return nil, fmt.Errorf("noma'lum InformationRegister %q (Run() natijasida bo'lishi kutilmagan holat)", r.Register)
		}
		lineNo[r.Register]++
		fields := make(map[string]any, len(r.Fields)+4)
		for k, v := range r.Fields {
			fields[k] = v
		}
		fields["recorder_id"] = in.DocumentID
		fields["recorder_type"] = in.Document.Name
		fields["line_no"] = int64(lineNo[r.Register])
		if ir.Periodic {
			fields["period"] = in.Period
		}
		out[r.Register] = append(out[r.Register], storage.Record{Table: postgres.InfoRegisterTable(r.Register), Fields: fields})
	}
	return out, nil
}

// marshalSubconto — subconto xaritasini (nil bo'lsa ham) kanonik JSON
// matniga aylantiradi ({} — hech narsa talab qilinmasa).
func marshalSubconto(m map[string]string) (string, error) {
	if m == nil {
		m = map[string]string{}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// validatePostCalcRegisters — skript faqat Document.PostCalcRegisters ro'yxatidagi registrlarga yozishi mumkin.
func validatePostCalcRegisters(doc *metadata.DocumentDef, calcs []businesslogic.CalcEntry) error {
	allowed := make(map[string]bool, len(doc.PostCalcRegisterDefs()))
	for _, cr := range doc.PostCalcRegisterDefs() {
		allowed[cr.Name] = true
	}
	for _, c := range calcs {
		if !allowed[c.Register] {
			return fmt.Errorf("skript calculations.%s.add(...) chaqirdi, lekin Document.%s.post_calc_registers ro'yxatida bunday CalculationRegister e'lon qilinmagan", c.Register, doc.Name)
		}
	}
	return nil
}

// registrationPeriods - skript bergan registration_period kunlari; berilmaganida u hujjat sanasi, uni Post tekşiradi.
func registrationPeriods(calcs []businesslogic.CalcEntry) []time.Time {
	var out []time.Time
	for _, c := range calcs {
		if p, ok := c.Fields["registration_period"].(time.Time); ok {
			out = append(out, p)
		}
	}
	return out
}

// buildCalcRecords — CalcEntry'larni registr bo'yicha storage.Record'ga aylantiradi: recorder_id/recorder_type,
// line_no (har registr ichida 1'dan), registration_period berilmasa — Input.Period.
func buildCalcRecords(in Input, calcs []businesslogic.CalcEntry) (map[string][]storage.Record, error) {
	out := make(map[string][]storage.Record, 2)
	lineNo := make(map[string]int, 2)
	for _, c := range calcs {
		lineNo[c.Register]++
		fields := make(map[string]any, len(c.Fields)+4)
		for k, v := range c.Fields {
			fields[k] = v
		}
		fields["recorder_id"] = in.DocumentID
		fields["recorder_type"] = in.Document.Name
		fields["line_no"] = int64(lineNo[c.Register])
		if _, ok := fields["registration_period"]; !ok {
			fields["registration_period"] = in.Period
		}
		id, err := uuid.NewV7()
		if err != nil {
			return nil, fmt.Errorf("UUIDv7: %w", err)
		}
		out[c.Register] = append(out[c.Register], storage.Record{Table: postgres.CalcRegisterTable(c.Register), ID: id.String(), Fields: fields})
	}
	return out, nil
}

// scriptContext - o'tkazish skripti konteksti (B53: otladchik ham shundan foydalanadi).
func scriptContext(ctx context.Context, reg *metadata.SchemaRegistry, store storage.Engine, in Input, scriptPrefetch map[string]interface{}, closing *closingReads) (businesslogic.ScriptContext, *balanceReads, *ledgerReads, error) {
	consts, err := LoadConstants(ctx, reg, store)
	if err != nil {
		return businesslogic.ScriptContext{}, nil, nil, fmt.Errorf("posting: %s: %w", in.Document.Name, err)
	}
	balances := store
	if in.BalancesUpTo != nil {
		balances = upToEngine{Engine: store, to: *in.BalancesUpTo}
	}
	period, header := in.Period, in.Header
	if in.Document.ClosesPeriod { // skript yopiladigan butun kunni körsin; hujjatning öz sanasi surilmaydi (AGENTS 70)
		period = storage.ClosedThrough(in.Period)
		if header[metadata.DocumentDateColumn] != nil {
			header = maps.Clone(header)
			header[metadata.DocumentDateColumn] = period
		}
	}
	reads := newBalanceReads(ctx, reg, balances)
	// Hisoblar (2026-09-18) — bazadagi hisoblar rejasidan: oldindan belgilangan
	// va buxgalter dasturda qo'shgan hisoblar birdek (qarang accounts.go).
	accounts := newDBAccounts(ctx, reg, store)
	lreads := newLedgerReads(ctx, reg, balances, accounts)
	sctx := businesslogic.ScriptContext{
		Ctx:                ctx,
		Header:             header,
		Sections:           in.Sections,
		Prefetch:           scriptPrefetch,
		Balances:           reads.read,
		BalanceLists:       reads.list,
		BalancesAt:         reads.readAt,
		LedgerBalances:     lreads.read,
		LedgerBalanceLists: lreads.list,
		Operative:          in.Operative,
		DocumentID:         in.DocumentID,
		Constants:          consts,
		Period:             period,
		Accounts:           accounts.resolve,
		// So'rov tili (2026-09-23): tranzaksiyadan OLDIN o'qiydi, qulflanmaydi —
		// qarang query.go (qoldiq nazorati uchun `balances` ishlatiladi).
		Query: newScriptQuery(ctx, reg, store, closing),
	}
	return sctx, reads, lreads, nil
}

// verifyAnyDocRefs — P10 (2026-12-02): tarkibiy hujjat havolasi (`Document.*` / `refs:`)
// uchun FK bo'lmagani sababli yozishdan oldin nishon hujjat bazada mavjudligini tekshiradi.
func verifyAnyDocRefs(ctx context.Context, store storage.Engine, reg *metadata.SchemaRegistry, doc *metadata.DocumentDef, regName string, recs []storage.Record) error {
	var rdef *metadata.RegisterDef
	if reg != nil {
		rdef = reg.Registers[regName]
	}
	if rdef == nil && doc != nil {
		for _, rd := range doc.PostRegisterDefs() {
			if rd.Name == regName {
				rdef = rd
				break
			}
		}
	}
	if rdef == nil {
		return nil
	}
	var polyFields []metadata.FieldDef
	for _, d := range rdef.Dimensions {
		if d.IsAnyDocRef() {
			polyFields = append(polyFields, d)
		}
	}
	for _, a := range rdef.Attributes {
		if a.IsAnyDocRef() {
			polyFields = append(polyFields, a)
		}
	}
	if len(polyFields) == 0 {
		return nil
	}
	for _, rec := range recs {
		for _, f := range polyFields {
			id, _ := rec.Fields[f.Name].(string)
			docType, _ := rec.Fields[f.Name+"_type"].(string)
			if id == "" || docType == "" {
				if f.Optional {
					continue
				}
				return fmt.Errorf("%w: registr %q.%s uchun hujjat havolasi bo'sh", storage.ErrBadReference, regName, f.Name)
			}
			if reg != nil && !f.AllowedDocType(reg, docType) {
				return fmt.Errorf("%w: registr %q.%s uchun ruxsat etilmagan hujjat turi %q", storage.ErrBadReference, regName, f.Name, docType)
			}
			_, dname, _ := strings.Cut(docType, ".")
			found, err := store.Find(ctx, storage.Query{
				Table: postgres.DocumentTable(dname),
				Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}},
				Limit: 1,
			})
			if err != nil {
				return fmt.Errorf("%w: %s (%s) tekshirilmadi: %v", storage.ErrBadReference, docType, id, err)
			}
			if len(found) == 0 {
				return fmt.Errorf("%w: %s (%s) topilmadi", storage.ErrBadReference, docType, id)
			}
		}
	}
	return nil
}

// appendPrefetchLocks - Input.Prefetch kalitlarini qulf röyxatiga qöşadi (lock_by bölsa yirikroq kalit), allaqaçon
// röyxatda bor kalitlarni takrorlamasdan.
func appendPrefetchLocks(reg *metadata.SchemaRegistry, form storage.RegisterKeys, keys []storage.LockKey, prefetch []storage.BalanceQuery) []storage.LockKey {
	seen := make(map[string]bool, len(keys))
	for _, k := range keys {
		seen[k.Register+"|"+k.Key.Hash()] = true
	}
	for _, q := range prefetch {
		rd, ok := reg.Register(q.Register)
		if !ok {
			continue
		}
		for _, k := range q.Keys {
			lk := form.Lock(rd, k.Dims)
			if id := lk.Register + "|" + lk.Key.Hash(); !seen[id] {
				seen[id] = true
				keys = append(keys, lk)
			}
		}
	}
	return keys
}
