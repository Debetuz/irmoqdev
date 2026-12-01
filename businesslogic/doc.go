// Package businesslogic — IRMOQ'ning "Business Logic" qatlami (arxitektura
// diagrammasidagi eng yuqori qavat): hujjat skriptlarini (Document.TengoScript
// va shunga o'xshashlar) haqiqatan BAJARISH uchun kerak bo'ladigan Tengo VM
// integratsiyasi.
//
// # Til qarori (2026-09-05, muzlatilgan)
//
// Skript tili — Tengo (github.com/d5/tengo/v2), CLAUDE.md'dagi "Go + Tengo +
// PostgreSQL/SQLite" identifikatsiyasiga mos, va metadata qatlamida buni
// kutuvchi maydonlar allaqachon bor (Document.TengoScript, CalculationTypeDef.
// TengoScript, BasedOnDef.FillScript, .tengo fayl konventsiyasi).
//
// Muhokama qilingan, lekin ATAYLAB RAD ETILGAN muqobillar:
//   - O'z DSL (1C uslubidagi ko'p tilli — o'zbek/rus/ingliz — lexer aliasing
//     bilan): foydalanuvchi bilan kelishilgan yakuniy qaror — hozircha UMUMAN
//     QURILMAYDI. Skript sintaksisi 100% INGLIZCHA (Tengo o'zining tabiiy
//     sintaksisi, barcha kalit so'zlar: if/for/func/...). Ko'p tilli alias
//     qatlami — agar kelajakda kerak bo'lsa — §22 i18n bilan bir xil
//     toifadagi, ATAYLAB KEYINGA QOLDIRILGAN ish.
//   - Rhai: Rust-native, Go'dan CGo ko'prigi kerak bo'lardi — bu
//     cmd/irmoqdemo'da isbotlangan oddiy `GOOS=windows go build` cross-compile
//     yo'lini buzadi. Loyiha 100% Pure Go (CGO_ENABLED=0) qoladi — bu
//     BUZILMAYDIGAN qaror (qarang: CLAUDE.md, "businesslogic paketi").
//   - Starlark / gval / Expr: bularning barchasi konfiguratsiya/ifoda
//     (expression) darajasida — to'liq control-flow (sikl, shart, funksiya)
//     talab qiladigan business-logic skriptlari (masalan PostDocument
//     ichidagi provodka siklllari) uchun yetarlicha ifodali emas.
//
// # Decoupled Engine — Ядро/Скрипт ажратилган (2026-09-05, ikkinchi qaror)
//
// Foydalanuvchi bilan alohida tasdiqlangan talab: Business Logic ядроси
// (Movement validatsiyasi, decimal hisob-kitob) skript movojining o'ziga
// (Tengo) QATTIQ BOG'LANIB QOLMASLIGI kerak — kelajakda Tengo o'rniga
// sof Go'da yozilgan ixcham inglizcha DSL/AST'ga o'tish imkoni SAQLANISHI
// shart. Shu sababli paket ICHKI ravishda ikki qatlamga bo'lingan:
//
//   - "Core" (movement.go): Movement, validateMovementFields,
//     convertFieldValue, lookupRegisterField. github.com/d5/tengo/v2'ni
//     BEVOSITA IMPORT QILMAYDI — faqat oddiy Go qiymatlar (string, int64,
//     bool, *Decimal) va metadata.SchemaRegistry bilan ishlaydi.
//   - "Adapter" (adapter.go, decimal.go): Tengo'ga xos barcha narsa
//     (tengo.Object, tengo.UserFunction, tengo.Script) shu yerda. Decimal
//     turi (decimal.go) — atay "ko'prik" (bridge): u tengo.Object'ni
//     implement qiladi (Tengo operatorlari ishlashi uchun shart), lekin
//     ichida faqat oddiy shopspring/decimal.Decimal saqlaydi — core uni
//     Tengo'ning o'zini bilmasdan ham ishlata oladi.
//   - Engine interfeysi (run.go): chaqiruvchi (masalan kelajakdagi
//     PostDocument) TengoEngine'ga emas, Engine interfeysiga qarab yozilishi
//     TAVSIYA ETILADI — shunda motor almashtirilganda chaqiruvchi kod
//     o'zgarmaydi. Plagin/registratsiya mexanizmi ATAYLAB QURILMAGAN
//     (YAGNI) — hozircha YAGONA implementatsiya (TengoEngine) bor.
//
// Amaliy natija: agar ertaga Tengo boshqa motorga almashtirilsa — FAQAT
// adapter.go, decimal.go va run.go'dagi TengoEngine qayta yoziladi.
// movement.go'dagi validatsiya qoidalari va ularning testlari (qaysi maydon
// majburiy, enum tekshiruvi, engine-implicit ustunlarni rad etish, ...)
// O'ZGARISHSIZ qoladi.
//
// # Decimal xavfsizligi va TABIIY operatorlar (2026-09-05, ikkinchi qaror)
//
// Loyihaning "hech qachon float64 emas" qoidasi (qarang: storage/README.md,
// Balance.Resources bo'limi) bu qatlamda ham davom etadi: barcha decimal
// qiymatlar Tengo skriptiga/dan MATN yoki BUTUN SON sifatida o'tadi, hisoblash
// Go tarafida github.com/shopspring/decimal bilan bajariladi. Tengo'ning
// native Float turi decimal amallarga UMUMAN qabul qilinmaydi
// (decimalOperand() buni ATAYLAB xato bilan rad etadi, qarang: decimal.go).
//
// BIRINCHI versiyada (2026-09-05, birinchi qaror) bu `decimal.add(a, b)`
// uslubidagi funksiya chaqiruvlari edi. Foydalanuvchi bilan qayta
// muhokamadan keyin — skript TABIIY o'qilishi uchun — bular Tengo'ning
// "runtime-defined types" mexanizmi orqali TABIIY operatorlarga (+, -, *, /,
// <, >, <=, >=, ==, !=) almashtirildi: `decimal("10.50") + decimal("5.25")`.
// Ikkita muhim VM cheklovi bor (Tengo'ning o'zi, forklanmagan) — batafsil
// decimal.go'da: (1) operator DOIM chap operand orqali hal qilinadi — decimal
// qiymat DOIM chapda turishi kerak; (2) unar minus (`-x`) qo'llab-
// quvvatlanmaydi, o'rniga `.neg()` metodi ishlatiladi.
//
// # Ko'lam (2026-09-05, birinchi qism + ikkinchi qism — qayta ishlash)
//
// Qurilgan:
//   - Decimal tengo.Object turi + `decimal(x)` konstruktori — tabiiy
//     operatorlar (add/sub/mul/div/cmp/</>／<=/>=/==/!=) va metodlar
//     (.neg/.round/.is_zero/.cmp).
//   - `movements.<RegisterName>.add(fieldsMap)` — FAQAT oddiy RegisterDef
//     uchun, metadata.SchemaRegistry bo'yicha to'liq tekshiruv bilan (aniq
//     registr nomi xatosi — Tengo'ning standart ImmutableMap'idan farqli
//     o'laroq, jim UndefinedValue emas).
//   - Run()/Engine/TengoEngine — skriptni kompilyatsiya qiladi, header/
//     tabular section'larni Tengo global'lariga aylantiradi, adapterlarni
//     ro'yxatdan o'tkazadi va to'plangan Movement'larni (1C'dagi "Движения"
//     BUFER tamoyiliga mos — bazaga to'g'ridan-to'g'ri yozilmaydi) qaytaradi.
//     Xato holatida QISMAN natija HECH QACHON qaytmaydi (RunResult nil).
//
// # `reject(msg)` — skriptning o'zi business xatoni bildirishi (2026-09-05,
// posting paketi bilan bir vaqtda)
//
// SINAB ANIQLANGAN FAKT: Tengo'ning o'z `error(msg)` BUILTIN'i ijroni
// TO'XTATMAYDI (shunchaki Error QIYMATI yaratadi, qarang: adapter.go,
// newRejectFunction'ning to'liq izohi). Shu sababli `reject(msg)` global
// funksiyasi qo'shildi — u HAQIQIY Go xatosi qaytaradi, Tengo VM buni
// darhol qabul qilib ijroni to'xtatadi. Bu — business qoidalarni
// (masalan "qoldiq yetarli emasmi") Go kodida emas, skriptning o'zida
// qoldirish uchun (AGENTS.md qoida 3, qarang: posting/doc.go).
//
// 2026-09-14: reject xatosi `ErrRejected` sentinelini o'raydi (Tengo VM,
// Run va posting — hammasi %w bilan o'raydi), shuning uchun `errors.Is(err,
// businesslogic.ErrRejected)` ATAYLAB business rad etishni skript bug'idan
// farqlaydi (api: 422 va 400). reject()ning noto'g'ri chaqiruvi (argument
// soni/turi) — dasturiy xato, ErrRejected emas.
//
// # PostDocument orkestratsiyasi ENDI qurilgan — `posting` paketi (2026-09-05)
//
// Quyidagilar avval shu yerda "ATAYLAB QURILMAGAN" deb yozilgan edi,
// ENDI `posting` paketida bor: Movement'larni haqiqiy bazaga yozish
// (BulkInsert), tranzaksiya boshqaruvi, Deterministic Lock Ordering'ni
// amalda qo'llash (PostgreSQL advisory lock orqali — qarang: storage/
// README.md), Smart Retry, Prefetch'ni haqiqiy oldindan o'qish bilan
// to'ldirish. Bu qatlam (businesslogic) o'zi bularning HECH BIRINI
// bilmaydi — Run() hamon bazaga umuman murojaat qilmaydi, `posting`
// paketi buni tashqaridan ishlatadi (Decoupled Engine printsipi, yuqorida).
//
// ATAYLAB QURILMAGAN (hali qolgan):
//   - AccountingRegisterDef (ikki tomonlama provodka) uchun proводка adapteri
//     (masalan kelajakdagi `entries.<Ledger>.add(...)`) — Document.
//     PostRegisters HOZIR faqat oddiy RegisterDef'larga bog'lanadi
//     (metadata/loader.go, ~1611-qator), shuning uchun bu qatlam (va
//     undan foydalanuvchi posting paketi) ham hozircha shu bilan
//     chegaralanadi.
//   - CalculationRegisterDef bo'yicha harakatlar.
//   - Skriptdan boshqa skriptlarni (masalan BasedOnDef.FillScript) chaqirish.
package businesslogic
