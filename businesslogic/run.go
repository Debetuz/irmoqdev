package businesslogic

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/d5/tengo/v2"

	"github.com/Debetuz/irmoqdev/metadata"
)

// ScriptContext — bitta skript ijrosiga beriladigan kirish ma'lumotlari.
//
// Header — hujjat sarlavha maydonlari (masalan Document.HeaderFields'dan
// o'qilgan qiymatlar), skriptga `header` global nomi bilan beriladi va
// `header.customer` kabi murojaat qilinadi.
//
// Sections — hujjatning tabel qismlari (Document.TabularSections). Har bir
// kalit (masalan "rows") skriptga XUDDI SHU NOM bilan ALOHIDA global
// o'zgaruvchi sifatida beriladi (ya'ni "rows" kaliti bo'lsa, skriptda
// to'g'ridan-to'g'ri `rows` global'i paydo bo'ladi — `sections.rows` emas).
// Bu qaror metadata qatlamining "har bir tabel qism o'z nomi bilan alohida
// birlik" konventsiyasiga mos (qarang: DocumentDef.TabularSections,
// TabularOrder).
//
// Prefetch — skript ishga tushishidan OLDIN tashqi tomondan (masalan
// registrlardan joriy qoldiqlarni) oldindan o'qib qo'yilgan ma'lumotlar,
// skriptga `prefetch` global nomi bilan beriladi. HOZIRCHA bu struktur faqat
// "quti" — uni HAQIQIY registr o'qishlari bilan to'ldirish PostDocument
// orkestratsiyasi ishi (qarang: doc.go, "ATAYLAB QURILMAGAN"); Run() o'zi
// hech qanday bazaga murojaat qilmaydi.
//
// MUHIM: Header/Sections ichidagi decimal qiymatlar (masalan miqdor, narx)
// oddiy Go `string` sifatida beriladi (masalan "5.5") — skriptga tushganda
// bular oddiy Tengo String bo'lib qoladi, TABIIY operatorlarni (+, -, *, /)
// qo'llab bo'lmaydi. Skript ichida ulardan foydalanishdan oldin
// `decimal(row.quantity)` bilan Decimal turiga o'rash kerak (qarang:
// decimal.go). Bu ATAYLAB shunday: ScriptContext qaysi maydon decimal
// ekanini bilmaydi (u FAQAT xom Go qiymatlar xaritasi) — turni bilish
// FieldDef'ga tegishli, va buni bilish PostDocument (kelajakda) yoki
// skriptning o'zi zimmasida.
//
// Balances (2026-09-16) — `balances.<Registr>.get(dims)` uchun joriy qoldiqni
// o'qiydigan callback (qarang balances.go). nil bo'lsa, get() aniq xato beradi.
//
// Operative (2026-09-16) — skriptga `operative` global (bool) sifatida
// beriladi: 1C'dagi `РежимПроведения = Оперативный` — hujjat sanasi bugun.
// Qoldiqni nazorat qilish-qilmaslikni skript shu bo'yicha o'zi hal qiladi
// (AGENTS.md qoida 3); qaysi holat operativ ekanini chaqiruvchi belgilaydi.
type ScriptContext struct {
	// Ctx - tugasa skript ham töxtaydi (ötkaziş muddati, storage.TxEngine); nil - faqat ScriptTimeout.
	Ctx      context.Context
	Header   map[string]interface{}
	Sections map[string][]map[string]interface{}
	Prefetch map[string]interface{}
	Balances BalanceReader
	// BalanceLists (2026-12-01, FIFO) — `balances.<Registr>.list(filter)` uchun
	// qism-kalit bo'yicha barcha qoldiq qatorlarini o'qiydigan callback.
	BalanceLists BalanceLister
	// BalancesAt (2026-12-01, S3) — `balances.<Registr>.get(dims, sana)`: sanaga ko'ra qoldiq.
	BalancesAt BalanceAtReader
	// Constants (2026-12-01) — konstantalar qiymatlari (nom -> kanonik Go qiymat:
	// string, int64, bool, decimal.Decimal, time.Time, nil); skriptga `constants` global'i.
	Constants map[string]interface{}
	// LedgerBalances (2026-10-02) — `ledger_balances.<Ledger>.get({account})` uchun hisob qoldig'ini o'qiydigan callback
	// (qarang ledgerbalances.go). nil bo'lsa, get() aniq xato beradi.
	LedgerBalances LedgerBalanceReader
	// LedgerBalanceLists (B57) - `ledger_balances.<L>.list({account, as_of})`; nil bo'lsa list() aniq xato beradi.
	LedgerBalanceLists LedgerBalanceLister
	Operative          bool
	// DocumentID va Period (2026-12-01, FIFO: partiya kaliti) — skriptga
	// `document_id` (matn) va `period` (RFC3339, UTC "devor soati") global'lari;
	// 1C'dagi Ссылка va Дата. Bo'sh/nol bo'lsa — undefined.
	DocumentID string
	Period     time.Time
	// Query (2026-09-23) — `query.run(src, args)` uchun so'rov tilini bajaruvchi
	// callback (qarang query.go). nil bo'lsa, run() aniq xato beradi.
	Query QueryRunner
	// Accounts (2026-09-18) — provodkadagi hisobni (nom, kod yoki ID) topuvchi.
	// nil bo'lsa — faqat sxemadagi (oldindan belgilangan) hisoblar
	// (MetadataAccountResolver); dasturda qo'shilgan hisoblar uchun posting
	// bazadan qurilgan resolver beradi (qarang accounts.go).
	Accounts AccountResolver
	// Prior (B40, 2026-12-01) — hujjat kengaytmasi skripti uchun: asos skript (va oldingi kengaytmalar)
	// natijasi; berilsa skriptga `doc_movements` global'i qo'shiladi (qarang extension.go).
	Prior *RunResult
	// Debug (B53) - veb-otladchik sessiyasi: berilsa skript asboblanadi (qarang debug.go). DebugFile - matnning otladkadagi nomi.
	Debug     Debugger
	DebugFile string
}

// RunResult — bitta skript ijrosining natijasi.
//
// Movements — skript ichida `movements.<Register>.add(...)` chaqiruvlari
// orqali to'plangan, hali BAZAGA YOZILMAGAN registr harakatlari — 1C'dagi
// "Движения" bufer tamoyiliga mos: yozuvlar to'g'ridan-to'g'ri bazaga
// yozilmaydi, avval XOTIRADA (shu qatorda) yig'iladi. Ularni haqiqiy bazaga
// yozish, tranzaksiya ichiga olish va Deterministic Lock Ordering'ga rioya
// qilish — Run()'ning vazifasi EMAS, chaqiruvchi (PostDocument) vazifasi.
//
// Entries — xuddi shunday, lekin `entries.<Ledger>.add(...)` chaqiruvlari
// orqali to'plangan provodkalar (Bosqich B, 2026-09-05 — qarang ledger.go).
//
// MUHIM — "hammasi yoki hech narsa": agar skript ijrosi xato bilan tugasa,
// Run() shu paytgacha to'plangan Movement/Entry'larni QAYTARMAYDI — nil,
// xato qaytadi (pastga qarang). Ya'ni yarim bajarilgan skriptning qisman
// natijasi hech qachon chaqiruvchiga OQIB O'TMAYDI.
type RunResult struct {
	Movements []Movement
	Entries   []Entry
	// Records — `records.<Nom>.add(...)` orqali to'plangan, hujjatga
	// bo'ysunuvchi ma'lumot registri qatorlari (2026-09-14, records.go).
	Records []InfoRecord
	// Calcs — `calculations.<Nom>.add(...)` orqali to'plangan hisob-kitob registri yozuvlari (2026-10-02, calc.go).
	Calcs []CalcEntry
	// Notifications — `notify(...)` (B72): o'tkazish muvaffaqiyatli tugagach yuboriladi.
	Notifications []Notification
	// Messages — `user_message(...)` (2026-12-07): Commit'dan keyin foydalanuvchiga ko'rsatiladi.
	Messages []string
	// Outbox — `outbox.send(...)` (2026-12-07): o'tkazish tranzaksiyasida irmoq_outbox'ga yoziladi, Commit'dan keyin yuboriladi.
	Outbox []OutboxMessage
}

// Append - hujjat kengaytmasi natijasini asos skript natijasiga qöşadi. Hamma maydon şu yerda: RunResult'ga yangi
// maydon qöşilsa, ötkaziş (posting.Post) ham, otladka (posting.DebugRun) ham uni yöqotmaydi.
func (r *RunResult) Append(x *RunResult) {
	r.Movements = append(r.Movements, x.Movements...)
	r.Entries = append(r.Entries, x.Entries...)
	r.Records = append(r.Records, x.Records...)
	r.Calcs = append(r.Calcs, x.Calcs...)
	r.Notifications = append(r.Notifications, x.Notifications...)
	r.Messages = append(r.Messages, x.Messages...)
	r.Outbox = append(r.Outbox, x.Outbox...)
}

// Engine — skript motorini (hozircha faqat Tengo) chaqiruvchidan (masalan
// kelajakdagi PostDocument orkestratsiyasi) BUTUNLAY YASHIRADIGAN interfeys
// (Bridge/Adapter pattern, 2026-09-05 qarori). Agar kelajakda Tengo boshqa
// motorga (masalan ichki, sof Go'da yozilgan ixcham inglizcha DSL/AST'ga)
// almashtirilsa — FAQAT shu interfeysni qondiruvchi yangi implementatsiya
// yoziladi. movement.go'dagi Movement validatsiyasi, decimal.go'dagi
// Decimal turi va ularning barcha testlari — O'ZGARISHSIZ qoladi, chunki
// ular Engine interfeysiga emas, faqat oddiy Go qiymatlarga tayanadi.
//
// Hozircha YAGONA chaqiruvchi (businesslogic paketining o'z testlari va
// kelajakdagi PostDocument) uchun ham TengoEngine yetarli — shuning uchun
// registratsiya/plagin mexanizmi ATAYLAB QURILMAGAN (YAGNI): bitta
// implementatsiya bor ekan, dinamik tanlov qilish uchun murakkab infra
// kerak emas.
type Engine interface {
	Run(reg *metadata.SchemaRegistry, script string, ctx ScriptContext) (*RunResult, error)
	// RunFill — "asosida kiritish" skripti (2026-09-26, fill.go): manba hujjatdan
	// YANGI hujjat maydonlarini to'ldiradi, bazaga hech narsa yozmaydi.
	RunFill(reg *metadata.SchemaRegistry, script string, ctx FillContext) (*FillResult, error)
}

// TengoEngine — Engine interfeysining Tengo VM'ga asoslangan
// implementatsiyasi (hozirgi yagona implementatsiya, 2026-09-05).
type TengoEngine struct{}

// NewTengoEngine — tayyor TengoEngine qaytaradi (holatsiz — bir nechta
// Run() chaqiruvi orasida xavfsiz qayta ishlatiladi).
func NewTengoEngine() *TengoEngine { return &TengoEngine{} }

// Run — Engine interfeysini qondiradi. Qadamlar:
//  1. Skript kompilyatsiya qilinadi (tengo.NewScript).
//  2. ScriptContext.Header, .Sections (har biri o'z nomi bilan), .Prefetch —
//     global o'zgaruvchi sifatida qo'shiladi (agar nil bo'lsa, bo'sh
//     map/list sifatida — skriptda "header.customer" kabi murojaat xato
//     bermasligi uchun).
//  3. `decimal` konstruktori (NewDecimalConstructor), `movements` adapteri
//     (newMovementsGlobal), `entries` adapteri (newEntriesGlobal — Bosqich B,
//     AccountingRegister provodkalari) va `reject` funksiyasi
//     (newRejectFunction — skriptning o'zi business xatoni bildirishi uchun,
//     qarang: adapter.go) global sifatida qo'shiladi.
//  4. Skript ishga tushiriladi. Har qanday runtime xatosi (masalan
//     movements.X.add ichidagi validatsiya xatosi, yoki nolga bo'lish)
//     shu yerda Go xatosi sifatida qaytadi — skript YARIM BAJARILGAN holatda
//     to'xtaydi (Tengo VM'ning o'zi qisman ijro natijasini bermaydi).
func (e *TengoEngine) Run(reg *metadata.SchemaRegistry, script string, ctx ScriptContext) (*RunResult, error) {
	if reg == nil {
		return nil, fmt.Errorf("businesslogic: Run: reg (SchemaRegistry) nil bo'lishi mumkin emas")
	}

	globals := []string{"header", "prefetch", "constants", "document_id", "period", "operative"}
	for name := range ctx.Sections {
		globals = append(globals, name)
	}
	if ctx.Prior != nil {
		globals = append(globals, "doc_movements")
	}
	s, limit := prepareDebug(reg, ctx.DebugFile, script, globals, ctx.Debug)

	header := ctx.Header
	if header == nil {
		header = map[string]interface{}{}
	}
	if err := s.Add("header", header); err != nil {
		return nil, fmt.Errorf("businesslogic: Run: header global'ini qo'shib bo'lmadi: %w", err)
	}

	for name, rows := range ctx.Sections {
		rowsIface := make([]interface{}, len(rows))
		for i, row := range rows {
			rowsIface[i] = row
		}
		if err := s.Add(name, rowsIface); err != nil {
			return nil, fmt.Errorf("businesslogic: Run: tabel qism global'ini (%q) qo'shib bo'lmadi: %w", name, err)
		}
	}

	prefetch := ctx.Prefetch
	if prefetch == nil {
		prefetch = map[string]interface{}{}
	}
	if err := s.Add("prefetch", prefetch); err != nil {
		return nil, fmt.Errorf("businesslogic: Run: prefetch global'ini qo'shib bo'lmadi: %w", err)
	}

	if err := s.Add("balances", newBalancesGlobal(reg, ctx.Balances, ctx.BalanceLists, ctx.BalancesAt)); err != nil {
		return nil, fmt.Errorf("businesslogic: Run: balances global'ini qo'shib bo'lmadi: %w", err)
	}
	if err := addConstantsGlobal(s, ctx.Constants); err != nil {
		return nil, err
	}
	if err := s.Add("query", newQueryGlobal(ctx.Query, ctx.Query, reg)); err != nil {
		return nil, fmt.Errorf("businesslogic: query global qo'shilmadi: %w", err)
	}
	if err := s.Add("ledger_balances", newLedgerBalancesGlobal(reg, ctx.LedgerBalances, ctx.LedgerBalanceLists)); err != nil {
		return nil, fmt.Errorf("businesslogic: ledger_balances global qo'shilmadi: %w", err)
	}
	var docID, period tengo.Object = tengo.UndefinedValue, tengo.UndefinedValue
	if ctx.DocumentID != "" {
		docID = &tengo.String{Value: ctx.DocumentID}
	}
	if !ctx.Period.IsZero() {
		period = &tengo.String{Value: ctx.Period.UTC().Format(time.RFC3339Nano)}
	}
	if err := s.Add("document_id", docID); err != nil {
		return nil, fmt.Errorf("businesslogic: Run: document_id global'ini qo'shib bo'lmadi: %w", err)
	}
	if err := s.Add("period", period); err != nil {
		return nil, fmt.Errorf("businesslogic: Run: period global'ini qo'shib bo'lmadi: %w", err)
	}
	if err := s.Add("operative", ctx.Operative); err != nil {
		return nil, fmt.Errorf("businesslogic: Run: operative global'ini qo'shib bo'lmadi: %w", err)
	}

	if err := s.Add("decimal", NewDecimalConstructor()); err != nil {
		return nil, fmt.Errorf("businesslogic: Run: decimal konstruktorini qo'shib bo'lmadi: %w", err)
	}
	if err := s.Add("allocate", NewAllocateFunction()); err != nil {
		return nil, fmt.Errorf("businesslogic: Run: allocate funksiyasini qo'shib bo'lmadi: %w", err)
	}

	if err := s.Add("reject", newRejectFunction()); err != nil {
		return nil, fmt.Errorf("businesslogic: Run: reject funksiyasini qo'shib bo'lmadi: %w", err)
	}

	if ctx.Prior != nil {
		dm, err := docMovementsObject(reg, ctx.Prior)
		if err != nil {
			return nil, fmt.Errorf("businesslogic: Run: %w", err)
		}
		if err := s.Add("doc_movements", dm); err != nil {
			return nil, fmt.Errorf("businesslogic: Run: doc_movements global'ini qo'shib bo'lmadi: %w", err)
		}
	}

	var movements []Movement
	if err := s.Add("movements", newMovementsGlobal(reg, &movements)); err != nil {
		return nil, fmt.Errorf("businesslogic: Run: movements global'ini qo'shib bo'lmadi: %w", err)
	}

	var entries []Entry
	if err := s.Add("entries", newEntriesGlobal(reg, &entries, ctx.Accounts)); err != nil {
		return nil, fmt.Errorf("businesslogic: Run: entries global'ini qo'shib bo'lmadi: %w", err)
	}

	var records []InfoRecord
	if err := s.Add("records", newRecordsGlobal(reg, &records)); err != nil {
		return nil, fmt.Errorf("businesslogic: Run: records global'ini qo'shib bo'lmadi: %w", err)
	}

	var calcs []CalcEntry
	if err := s.Add("calculations", newCalculationsGlobal(ctx.Ctx, reg, &calcs)); err != nil {
		return nil, fmt.Errorf("businesslogic: Run: calculations global'ini qo'shib bo'lmadi: %w", err)
	}

	var notes []Notification
	if err := s.Add("notify", newNotifyFunction(&notes, reg)); err != nil {
		return nil, fmt.Errorf("businesslogic: Run: notify global'ini qo'shib bo'lmadi: %w", err)
	}
	if err := s.Add("link", newLinkGlobal(reg)); err != nil { // 2026-12-18: notify(..., link.list(...))
		return nil, fmt.Errorf("businesslogic: Run: link: %w", err)
	}

	var msgs []string
	if err := s.Add("user_message", newUserMessageFunction(ctx.Ctx, &msgs)); err != nil {
		return nil, fmt.Errorf("businesslogic: Run: user_message global'ini qo'shib bo'lmadi: %w", err)
	}

	var outbox []OutboxMessage
	if err := s.Add("outbox", newOutboxGlobal(reg, &outbox)); err != nil {
		return nil, fmt.Errorf("businesslogic: Run: outbox global'ini qo'shib bo'lmadi: %w", err)
	}

	if _, err := runScript(ctx.Ctx, s, limit); err != nil {
		return nil, fmt.Errorf("businesslogic: Run: skript ijrosida xato: %w", err)
	}

	return &RunResult{Movements: movements, Entries: entries, Records: records, Calcs: calcs, Notifications: notes, Messages: msgs, Outbox: outbox}, nil
}

// Run — qulaylik uchun: bevosita TengoEngine bilan ishga tushiradi (holatsiz
// bo'lgani uchun har chaqiriqda yangi TengoEngine yaratish arzon). Yangi kod
// (masalan kelajakdagi PostDocument) Engine interfeysi orqali ishlashi
// TAVSIYA ETILADI — shunda skript motori almashtirilganda chaqiruvchi kodni
// o'zgartirish shart emas — lekin oddiy chaqiruvlar va testlar uchun bu
// funksiya qulayroq va qoladi.
func Run(reg *metadata.SchemaRegistry, script string, ctx ScriptContext) (*RunResult, error) {
	return NewTengoEngine().Run(reg, script, ctx)
}

// RunFill — "asosida kiritish" (1C: Ввод на основании) skriptini bajaradi
// (2026-09-26, qarang fill.go). Run()'dan FARQLI: registr harakati, provodka va
// ma'lumot registri yozuvlari MUMKIN EMAS (bu yerda `movements`/`entries`/`records`
// global'lari UMUMAN berilmaydi) — natija faqat TO'LDIRILGAN, hali saqlanmagan
// hujjat ma'lumotlari. Bazaga yozish — foydalanuvchi formada tasdiqlagandan keyin,
// odatdagi `document.Create` orqali.
func (e *TengoEngine) RunFill(reg *metadata.SchemaRegistry, script string, ctx FillContext) (*FillResult, error) {
	if reg == nil {
		return nil, fmt.Errorf("businesslogic: RunFill: reg (SchemaRegistry) nil bo'lishi mumkin emas")
	}
	if ctx.Target == nil {
		return nil, fmt.Errorf("businesslogic: RunFill: nishon hujjat (Target) berilmagan")
	}
	if _, ok := ctx.Target.TabularSections[fillHeaderSectionName]; ok {
		return nil, fmt.Errorf("businesslogic: RunFill: Document.%s'da %q nomli tabel qism bor — `fill.header` ikki ma'noli bo'lib qoladi (qismni boshqacha nomlang)",
			ctx.Target.Name, fillHeaderSectionName)
	}

	s := newScript(reg, script)

	if ctx.OneCSource != nil {
		obj, err := onecValue(ctx.OneCSource)
		if err != nil {
			return nil, fmt.Errorf("businesslogic: RunFill: 1C hujjati: %w", err)
		}
		if err := s.Add("source", obj); err != nil {
			return nil, fmt.Errorf("businesslogic: RunFill: source global'ini qo'shib bo'lmadi: %w", err)
		}
	} else {
		source := ctx.Source
		if source == nil {
			source = map[string]interface{}{}
		}
		if err := s.Add("source", source); err != nil {
			return nil, fmt.Errorf("businesslogic: RunFill: source global'ini qo'shib bo'lmadi: %w", err)
		}
	}
	if err := s.Add("onec_ref", newOneCRefFunction(ctx.OneCRef)); err != nil {
		return nil, fmt.Errorf("businesslogic: RunFill: onec_ref funksiyasini qo'shib bo'lmadi: %w", err)
	}
	for name, rows := range ctx.Sections {
		rowsIface := make([]interface{}, len(rows))
		for i, row := range rows {
			rowsIface[i] = row
		}
		if err := s.Add(name, rowsIface); err != nil {
			return nil, fmt.Errorf("businesslogic: RunFill: manba tabel qismi (%q) qo'shilmadi: %w", name, err)
		}
	}
	if err := s.Add("decimal", NewDecimalConstructor()); err != nil {
		return nil, fmt.Errorf("businesslogic: RunFill: decimal konstruktorini qo'shib bo'lmadi: %w", err)
	}
	if err := s.Add("reject", newRejectFunction()); err != nil {
		return nil, fmt.Errorf("businesslogic: RunFill: reject funksiyasini qo'shib bo'lmadi: %w", err)
	}
	if err := addConstantsGlobal(s, ctx.Constants); err != nil {
		return nil, err
	}
	if err := s.Add("query", newQueryGlobal(ctx.Query, ctx.QueryPrivileged, reg)); err != nil {
		return nil, fmt.Errorf("businesslogic: RunFill: query global'ini qo'shib bo'lmadi: %w", err)
	}
	if err := s.Add("onec", newOneCGlobal(ctx.OneC)); err != nil {
		return nil, fmt.Errorf("businesslogic: RunFill: onec global'ini qo'shib bo'lmadi: %w", err)
	}

	result := &FillResult{Header: map[string]interface{}{}, Sections: map[string][]map[string]interface{}{}}
	if err := s.Add("fill", newFillGlobal(ctx.Target, result)); err != nil {
		return nil, fmt.Errorf("businesslogic: RunFill: fill global'ini qo'shib bo'lmadi: %w", err)
	}

	if _, err := runScript(nil, s, ScriptTimeout); err != nil {
		return nil, fmt.Errorf("businesslogic: RunFill: skript ijrosida xato: %w", err)
	}
	return result, nil
}

// RunFill — qulaylik uchun (Run bilan bir xil naqsh).
func RunFill(reg *metadata.SchemaRegistry, script string, ctx FillContext) (*FillResult, error) {
	return NewTengoEngine().RunFill(reg, script, ctx)
}

// newScript — skriptni sxemaning umumiy modullari (reg.Modules, `modules/*.tengo`,
// 2026-12-01) bilan tayyorlaydi: skript `m := import("nom")` bilan ulaydi. Modul
// o'zi global'larni (movements, balances ...) ko'rmaydi — kerakli qiymatlar
// funksiya argumenti sifatida beriladi (sof funksiyalar, OneBase umumiy modullari kabi).
func newScript(reg *metadata.SchemaRegistry, src string) *script {
	return &script{Script: prepareScript(reg, src, safeSource), src: src, reg: reg}
}

// prepareScript - ready matnni bajariladigan şaklga keltiradi (safeops.go); `irmoq check` asl matnni tekşiradi.
func prepareScript(reg *metadata.SchemaRegistry, src string, ready func(string) string) *tengo.Script {
	s, _ := prepareModules(reg, src, ready)
	return s
}

func prepareModules(reg *metadata.SchemaRegistry, src string, ready func(string) string) (*tengo.Script, *tengo.ModuleMap) {
	s := tengo.NewScript([]byte(ready(src)))
	mm := tengo.NewModuleMap()
	addStdlib(s, mm) // umumiy yordamchilar va irmoq/text/enum/json modullari (stdlib.go)
	if reg != nil {
		// Sxema modullari oxirida: muallif o'zi `json` yoki `text` nomli modul yozgan bo'lsa, u ustun.
		for name, code := range reg.Modules {
			mm.AddSourceModule(name, []byte(ready(code)))
		}
	}
	s.SetImports(mm)
	return s, mm
}

// ScriptTimeout — bitta skript ijrosining eng uzun vaqti (2026-12-01): sxema muallifining cheksiz tsikli
// so'rovni abadiy osib qo'ymasin. HTTP servislarda qisqaroq (HTTPServiceTimeout).
var ScriptTimeout = 60 * time.Second

// runScript — skriptni vaqt chegarasi bilan bajaradi; muddat o'tsa aniq xato.
func runScript(ctx context.Context, s *script, limit time.Duration) (*tengo.Compiled, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	c, err := s.RunContext(cctx)
	if err != nil && errors.Is(cctx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("skript %s ichida tugamadi (cheksiz tsikl bo'lishi mumkin): %w", limit, err)
	}
	var re *RejectError
	if errors.As(err, &re) {
		re.Message = re.In(ctx) // err.Error() (jurnal, fon işi tarixi) ham şu tilda
	}
	return c, s.explain(err)
}

// addConstantsGlobal — `constants` global'i (2026-12-01): o'zgarmas map, decimal
// qiymatlar Decimal, vaqt RFC3339 matn, berilmagan konstanta — undefined.
func addConstantsGlobal(s *script, consts map[string]interface{}) error {
	m := make(map[string]tengo.Object, len(consts))
	for k, v := range consts {
		o, err := queryResultValue(v)
		if err != nil {
			return fmt.Errorf("businesslogic: constants.%s: %w", k, err)
		}
		m[k] = o
	}
	if err := s.Add("constants", &constantsMap{ImmutableMap: tengo.ImmutableMap{Value: m}, reg: s.reg}); err != nil {
		return fmt.Errorf("businesslogic: constants global'ini qo'shib bo'lmadi: %w", err)
	}
	return nil
}
