# `businesslogic` — IRMOQ eng yuqori qavat: skript ijrosi

`businesslogic` — hujjat/hisob-kitob skriptlarini (`Document.TengoScript`,
`CalculationTypeDef.TengoScript`, `BasedOnDef.FillScript` va shu kabilar)
HAQIQATAN bajaradigan Tengo VM integratsiyasi. Bu qatlam `metadata` VA
`storage`'dan foydalanadi, lekin bazaga hech qachon o'zi to'g'ridan-to'g'ri
yozmaydi (pastga "Ko'lam"ga qarang).

```
Document.TengoScript (matn) ──▶ businesslogic.Run(reg, script, ctx) ──▶ RunResult{Movements, Entries}
                                        │                                      │
                          metadata.SchemaRegistry                       posting.Post()
                    (movements.X.add / entries.X.add validatsiyasi)  ──▶ storage.Engine.BulkInsert
```

## Til qarori — Tengo, INGLIZCHA sintaksis (2026-09-05, muzlatilgan)

Foydalanuvchi bilan alohida muhokama qilingan va yakunlangan savol: skript
tili sifatida boshqa muqobillar (o'z DSL 1C uslubidagi ko'p tilli
lexer-aliasing bilan; Rhai; Starlark/gval/Expr) ko'rib chiqildi va
**RAD ETILDI**. Batafsil rad etish sabablari va yakuniy qaror —
`CLAUDE.md`, "businesslogic paketi" bo'limi. Qisqacha:

- Tengo qoladi (CLAUDE.md'dagi "Go + Tengo" identifikatsiyasiga mos,
  metadata qatlamidagi mavjud maydonlarga mos).
- Sintaksis — 100% INGLIZCHA. O'z DSL yo'q, ko'p tilli (o'zbek/rus/ingliz)
  lexer-aliasing qatlami ham HOZIR yo'q (§22 i18n kabi keyinga qoldirilgan).
  Sabab — bu 1C'ning rus-sintaksis an'anasini "tarjima qilish" emas: deyarli
  barcha zamonaviy dasturlash tillari (Python, JS, Go, C++) inglizcha kalit
  so'zlarga tayanadi, bu global norma, IRMOQ'ning maqsadli bozori ham faqat
  MDH emas (Turkiya, Saudiya, AQSH, Germaniya, Yaponiya).
- Loyiha 100% Pure Go (`CGO_ENABLED=0` bilan tekshiriladi) — bu
  cmd/irmoqdemo'dagi oddiy `GOOS=windows go build` cross-compile yo'lini
  BUZMASLIGI kerak (BUZILMAYDIGAN qaror).

## Decoupled Engine — Ядро/Скрипт ажратилган (2026-09-05, ikkinchi qaror)

Foydalanuvchi bilan alohida tasdiqlangan talab: Business Logic ядроси
Tengo'ning o'ziga qattiq bog'lanib qolmasligi kerak (kelajakda boshqa
skript motoriga — masalan sof Go'da yozilgan ixcham DSL/AST'ga — o'tish
imkoni saqlanishi uchun). Paket shunga ko'ra IKKI qatlamga bo'lingan:

| Fayl | Rol | Tengo'ga bog'liqmi? |
|---|---|---|
| `movement.go` | **Core**: `Movement`, `validateMovementFields`, `convertFieldValue` | YO'Q — faqat oddiy Go qiymatlar (`string`/`int64`/`bool`/`*Decimal`) |
| `adapter.go` | **Adapter**: `movements` global'i, Tengo Object/UserFunction mexanikasi | HA — bu qatlam ATAYLAB shunday |
| `decimal.go` | **Ko'prik (bridge)**: `Decimal` turi | HA (majburiy — `tengo.Object`ni implement qilishi shart, bu operatorlar ishlashi uchun kerak) |
| `run.go` | `Engine` interfeysi + `TengoEngine` implementatsiyasi | `TengoEngine` — HA, `Engine` interfeysining o'zi — YO'Q |

Amaliy natija: Tengo ertaga boshqa motorga almashtirilsa, FAQAT `adapter.go`,
`decimal.go` va `run.go`dagi `TengoEngine` qayta yoziladi — `movement.go`dagi
validatsiya qoidalari va ularning testlari o'zgarishsiz qoladi. Plagin/
registratsiya mexanizmi (bir nechta motorni bir vaqtda tanlash) ATAYLAB
QURILMAGAN (YAGNI) — hozircha YAGONA implementatsiya bor, ikkinchisi
bo'lmaguncha abstraksiya chegarasini "aniq" chizib bo'lmaydi.

## Decimal xavfsizligi va TABIIY operatorlar (`decimal.go`)

Loyihaning "hech qachon float64 emas" qoidasi (`storage/README.md`,
`Balance.Resources`) shu qatlamda ham davom etadi: `decimal(x)` konstruktori
FAQAT matn (`"10.50"`) yoki butun son (`5`) qabul qiladi, `*tengo.Float`
ATAYLAB rad etiladi (`decimalOperand()`), panic emas.

Hisoblash Go tarafda `github.com/shopspring/decimal` bilan bajariladi
(`GOPROXY=direct GOSUMDB=off` yo'li bilan olingan — qarang pastda).
Skriptga esa **TABIIY operatorlar** bilan ochiladi (Tengo'ning
"runtime-defined types" mexanizmi, `tengo.Object.BinaryOp`):

```tengo
total := decimal("10.50") + decimal("5.25")   // "15.75"
scaled := total * 2                            // "31.5" — decimal CHAPDA!
half := scaled / decimal("2")                  // "15.75" (nolga bo'lish — Go xatosi, panic emas)
neg := half.neg()                              // "-15.75" (unar minus o'rniga metod)
r := decimal("1.2399").round(2)                // "1.24"
if half > decimal("10") { ... }
eq := decimal("1.10") == decimal("1.1")        // true
```

**Ikkita MUHIM, Tengo VM'ning o'ZI qo'ygan cheklov (forklanmagan Tengo,
kodning o'zidan tekshirilgan):**

1. **Operator DOIM chap operand orqali hal qilinadi** (`vm.go`,
   `OpBinaryOp`: `left.BinaryOp(tok, right)`). `qty * 2` ishlaydi, lekin
   `2 * qty` **ISHLAMAYDI** (`Int.BinaryOp` Decimal turini tanimaydi).
   Qoida: decimal ifodada decimal qiymat DOIM chapda. `==` va `!=` bundan mustasno: ular ikkala tartibda bir xil (0.61),
   röyxat va lug'at içidagi qiymatlarda ham: `[5] == [decimal("5")]` - true (0.70).
2. **Unar minus (`-x`) qo'llab-quvvatlanmaydi** — `vm.go`dagi `OpMinus`
   FAQAT `*Int`/`*Float` uchun qotirilgan, custom turlar uchun umuman
   chaqirilmaydi. Shuning uchun manfiylash — `.neg()` METODI.

Bundan tashqari metodlar: `.round(n)`, `.is_zero()`, `.cmp(b)` (uch holatli:
-1/0/1).

## Movement (registr harakati) API (`adapter.go`, `movement.go`)

1C uslubi: `movements.<RegisterName>.add(fieldsMap)`.

```tengo
movements.Stock.add({movement_kind: "receipt", item: header.item_id, quantity: "5.5", direction: "in"})
```

`movement_kind` MAJBURIY (2026-09-19): `"receipt"` (kirim, qoldiq +) yoki
`"expense"` (chiqim, qoldiq −); boshqa qiymat — xato. Resurs qiymati
kiritilganicha saqlanadi, yo'nalish esa qoldiqda ishorani beradi.

`movements.Stock` — `movements` global'i (maxsus `tengo.Object`,
oddiy `ImmutableMap` EMAS) ustida `IndexGet()` chaqiradi va `Stock` haqiqatan
mavjud (oddiy `RegisterDef`) registr ekanini DARHOL tekshiradi — noma'lum
registr uchun ANIQ xato beradi (oddiy Tengo `ImmutableMap` esa noma'lum
kalit uchun jim `undefined` qaytargan bo'lardi).

**Ko'lam — ATAYLAB faqat oddiy `RegisterDef`** (Ostatka/Balance registr).
Sabab: `Document.PostRegisters` FAQAT oddiy `reg.Registers`'ga bog'lanadi
(`metadata/loader.go`) — kodda tekshirilgan haqiqat, taxmin emas.
`AccountingRegisterDef` (ikki tomonlama provodka) uchun — pastga "Entries
(proводка) API" bo'limiga qarang (2026-09-06, Bosqich B'da qurildi,
alohida `entries.<Ledger>.add(...)` adapteri); `CalculationRegisterDef`
uchun ham hozircha yo'q.

Validatsiya to'liq `metadata.SchemaRegistry`'dagi registr ta'rifiga qarab
(`validateMovementFields()`):

| Qoida | Tafsilot |
|---|---|
| Maydon nomi tanish bo'lishi shart | `RegisterDef.Dim/Res/Attr` orqali — aks holda "noma'lum maydon" xatosi |
| Barcha Dimensions majburiy | to'liq manzilsiz yozuv ma'nosiz, Deterministic Lock Ordering ham to'liq o'lchov to'plamiga tayanadi |
| Kamida bitta Resource majburiy | resurssiz harakat mantiqsiz |
| Attributes ixtiyoriy | — |
| decimal maydon | matn, butun son yoki `decimal(...)` qiymati — canonical matn sifatida saqlanadi (`decimal.Decimal.String()`) |
| enum maydon | `FieldDef.Values` ro'yxatiga qarab tekshiriladi |
| Muhandislik ustunlar (`id`, `recorder_id`, `recorder_type`, `line_no`, `period`, `created_at`) | skript ATAYLAB bera olmaydi — aniq xato xabari bilan rad etiladi |

## Entries (проводка, ikki tomonlama yozuv) API — Bosqich B (2026-09-06, `ledger.go`, `adapter.go`)

`movements.<RegisterName>.add(...)`ning `AccountingRegisterDef` (Chart of
Accounts'ga bog'langan) tengdoshi:

```tengo
entries.JournalEntry.add({
    debit:       "acc_expense",
    credit:      "acc_cash",
    amount:      decimal("100.00"),
    subconto_dt: {Items: header.item_id},   // debit hisob talab qilsa
    subconto_ct: {},                        // credit hisob talab qilmasa — bo'sh
})
```

`entries.JournalEntry` — `entriesNamespace`/`ledgerHandle` (maxsus
`tengo.Object`, `movementsNamespace`/`registerHandle`ga aynan mos naqsh),
`reg.AccountingRegister(name)`ga qarab noma'lum ledger uchun DARHOL xato
beradi. `businesslogic.Entry` (`ledger.go`) — `Movement`ga o'xshash
"Core" struct (Tengo'ni bilmaydi): `Ledger, DebitAccount, CreditAccount
string; SubcontoDt, SubcontoCt map[string]string; Fields map[string]
interface{}`.

`validateEntryFields()` qoidalari (Movement'dan FARQLI joylar bilan):

| Qoida | Tafsilot |
|---|---|
| `debit`/`credit` — ikkalasi ham majburiy | `ChartOfAccountsDef.Account(name)` orqali topiladi |
| Hisob LEAF bo'lishi shart (`!IsGroup`) | guruh hisobga proводка yozilmaydi (1С'dagi kabi) |
| Hisob AKTIV bo'lishi shart (`IsActive`) | nofaol hisobga yangi proводка yozilmaydi |
| **`debit == credit` RUXSAT ETILADI** | ataylab TAQIQLANMAGAN — bitta GL hisob ichida subconto darajasida o'tkazma qonuniy andoza, Go'da qotirilgan bizness qoida BO'LMASLIGI kerak (AGENTS.md rule 3) |
| Subconto — HAMMASI majburiy (Movement'ning "kamida bittasi"dan farqli) | `subconto_dt`/`subconto_ct` ustidagi hisobning `RequiredSubcontoDefs()`iga ANIQ mos (ortiqcha/kam/noma'lum kalit — rad etiladi) |
| Resources — HAMMASI majburiy | Movement'da "kamida bitta" yetarli edi, Entry'da HAR BIR Resource kerak |
| Attributes ixtiyoriy, muhandislik ustunlari taqiqlangan | Movement bilan bir xil |

`run.go`: `RunResult.Entries []Entry` — `RunResult.Movements` bilan bir
xil "1С Движения buferi" tamoyili (bazaga to'g'ridan-to'g'ri yozilmaydi,
`posting.Post()` ikkalasini ham BIR XIL tranzaksiyada yozadi).

**Chart of Accounts identity (AskUserQuestion orqali tanlangan, 2026-09-06):**
skriptdagi `"acc_expense"` — YAML'dagi barqaror `AccountDef.Name`, storage
darajasidagi UUID FK EMAS. Tarjima — `metadata.ChartOfAccountsDef.
AccountID(name) uuid.UUID` (deterministic UUIDv5, `uuid.NewSHA1`, HECH
QANDAY DB round-trip'siz) — bazaga yozishdan bevosita oldin `posting`ning
o'zi chaqiradi (qarang: `posting/README.md`), `businesslogic` qatlami
buni umuman bilmaydi (u faqat `AccountDef.Name`ni tekshiradi/uzatadi).

## `reject(msg)` — skriptning o'zi business xatoni bildirishi (`adapter.go`)

```tengo
if operative {
    bal := balances.Stock.get({item: row.item})   // {quantity: decimal}
    if bal.quantity < needed {
        reject("qoldiq yetarli emas")
    }
}
```

**`balances.<Registr>.get(dims)` va `operative` (2026-09-16, qoldiq
nazorati).** `get` — balance registrning JORIY qoldig'i (1C'dagi `Остатки()`
davrsiz), BARCHA o'lchovlar majburiy, faqat o'lchovlar; natija — har bir
resurs uchun `Decimal` (qatori yo'q kalitda nol). O'qishni `businesslogic`
o'zi bajarmaydi: `ScriptContext.Balances` callback'i (`BalanceReader`,
`balances.go`) orqali chaqiruvchi (`posting`) beradi. `operative` —
`ScriptContext.Operative` (1C'dagi `РежимПроведения = Оперативный`); nazorat
qilish-qilmaslikni skript o'zi hal qiladi (AGENTS.md qoida 3). `reject(msg)`
xatosi `*RejectError{Message}` — API foydalanuvchiga faqat `Message`ni
ko'rsatadi.

**MUHIM, SINAB ANIQLANGAN FAKT:** Tengo'ning o'z `error(msg)` BUILTIN'i
ijroni TO'XTATMAYDI — u shunchaki `Error` QIYMATI yaratadi (`type_name(error("x"))
== "error"`), xuddi Go'da `errors.New(...)`ni chaqirib natijasini
tashlab yuborgandek. `if cond { error("...") }`dan keyingi qatorlar BARIBIR
bajariladi. Shu sababli business qoidani "rad etish" uchun maxsus
`reject(msg)` global funksiyasi qo'shildi (2026-09-05, `posting` paketi —
PostDocument orkestratsiyasi — bilan bir vaqtda): u chaqirilganda HAQIQIY
Go xatosi qaytaradi, Tengo VM buni darhol qabul qilib ijroni to'xtatadi
(`vm.go`, `OpCall`) — xuddi `decimal.go`dagi nolga bo'lish xatosi bilan bir
xil mexanizm. Bu — "qoldiq yetarli emasmi" kabi HAR BIR business qoidani
Go kodida emas, ATAYLAB skriptning o'zida qoldirish uchun (AGENTS.md
qoida 3) — qarang: `posting/doc.go`, "Nega storage.ErrInsufficientStock
bu paketda Go kodida TEKSHIRILMAYDI".

## `Run()` (`run.go`)

```go
res, err := businesslogic.Run(reg, script, businesslogic.ScriptContext{
    Header:   map[string]interface{}{"customer": "ACME"},
    Sections: map[string][]map[string]interface{}{
        "rows": {{"item": "widget", "qty": "3"}},
    },
})
// res.Movements — []Movement, res.Entries — []Entry, ikkalasi ham hali
// BAZAGA YOZILMAGAN
```

- `Header` — skriptga `header` global nomi bilan beriladi (`header.customer`).
- `Sections` — har bir kalit (masalan `"rows"`) skriptga XUDDI SHU NOM bilan
  ALOHIDA global sifatida beriladi (`rows[0].item`, `for row in rows {...}`)
  — `sections.rows` EMAS. Bu metadata qatlamining "har bir tabel qism o'z
  nomi bilan alohida birlik" konvensiyasiga mos.
- `Prefetch` — bu paketning o'zi buni bazadan TO'LDIRMAYDI (`Run()` hech
  qachon bazaga murojaat qilmaydi); haqiqiy oldindan o'qish va bu maydonni
  to'ldirish `posting` paketining ishi (qarang pastda).
- Har qanday runtime xatosi (validatsiya, nolga bo'lish, ...) butun
  skript ijrosini to'xtatadi va Go xatosi sifatida qaytadi — Tengo VM
  qisman natija bermaydi, `RunResult` HAM `nil` qaytadi (qisman natija hech
  qachon chaqiruvchiga oqib o'tmaydi).

`Run()` — qulaylik uchun bevosita `TengoEngine` bilan ishlaydigan erkin
funksiya. Yangi kod (masalan kelajakdagi PostDocument) `Engine`
interfeysiga qarab yozilishi tavsiya etiladi:

```go
var engine businesslogic.Engine = businesslogic.NewTengoEngine()
res, err := engine.Run(reg, script, ctx)
```

## Ko'lam — ATAYLAB QURILMAGAN

Quyidagilarning barchasi ENDI `posting` paketida qurilgan (2026-09-05,
ledger uchun 2026-09-06): `RunResult.Movements`/`Entries`'ni haqiqiy
bazaga yozish, tranzaksiya boshqaruvi, Deterministic Lock Ordering, Smart
Retry (FAQAT registr uchun — ledger uchun hali yo'q, pastga qarang),
`Prefetch`'ni haqiqiy oldindan o'qish bilan to'ldirish. Batafsil:
`posting/README.md`. Shu qatlamda (`businesslogic`) hali ATAYLAB
QURILMAGAN bo'lib qolganlar:

- `CalculationRegisterDef` uchun proводка adapteri (`AccountingRegisterDef`
  uchun 2026-09-06'da qurildi — yuqoriga "Entries API" bo'limiga qarang).
- `cmd/irmoqdemo`'ga ulash (hozircha mustaqil, o'z testlari bilan
  tekshirilgan kutubxona).

## Nega GOPROXY=direct kerak bo'ldi

`github.com/d5/tengo/v2` va `github.com/shopspring/decimal` — ikkalasi ham
`proxy.golang.org` orqali OLIB BO'LMADI (`403 Forbidden... Host not in
allowlist`), xuddi `lib/pq`da bo'lgani kabi (`storage/README.md`). Yechim
bir xil: `GOPROXY=direct GOSUMDB=off go get <modul>@latest` — to'g'ridan-
to'g'ri GitHub'dan klonlaydi.

## Xato konvensiyasi

`storage/postgres`dagi `"postgres: ..."` prefiksiga mos: barcha xatolar
`"businesslogic: ..."` bilan boshlanadi, o'zbek LOTIN yozuvida.
