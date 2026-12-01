# `posting` — IRMOQ: PostDocument orkestratsiyasi

`storage/README.md`da oldindan yozilgan reja endi shu paketda amalga
oshirilgan: `businesslogic.Run()` natijasini (buferdagi `[]Movement` VA,
2026-09-06'dan — `[]Entry`) HAQIQIY bazaga, tranzaksiya ichida,
Deterministic Lock Ordering va Smart Retry (registr uchun) bilan yozish.

```
Input (Document, DocumentID, Period, Header, Sections, Prefetch)
        │
        ▼
   prefetch (Engine.BatchGetBalances, HAR bosqichda qaytadan)
        │
        ▼
   Tengo (businesslogic.Engine.Run) ──► script reject() chaqirsa: DARHOL
        │                                to'xtaydi, RETRY YO'Q
        │   balances.<R>.get(dims) → Engine.BatchGetBalances (kalit eslab
        │   qolinadi, bir xil kalit keshdan)
        │                              natija: {Movements, Entries}
        ▼
   validatePostRegisters + validatePostLedgers
        │
        ▼
   BeginTx
        │
        ▼
   Lock (Tx.Lock — registr, ledger VA skript o'qigan qoldiq kalitlari BITTA chaqiruvda,
        │          Deterministic Lock Ordering, PostgreSQL advisory lock)
        ▼
   micro-check (Tx.BatchGetBalances, prefetch VA balances.get o'qishlari bilan solishtiriladi —
        │        FAQAT registr uchun, ledger uchun hali yo'q, pastga qarang)
        │             │
        │        farq bor → Rollback → BOSHIGA (Smart Retry)
        ▼
   BulkInsert (Movement → Record, registr bo'yicha guruhlab)
   BulkInsert (Entry → Record, ledger bo'yicha guruhlab, AccountID tarjimasi)
        │
        ▼
   Update (Document.posted = true)
        │
        ▼
   Commit
```

## Nega alohida paket

`businesslogic` va `storage` — ikkalasi ham "lider qavat": biri
ikkinchisini import qilmaydi (uch qavatli arxitektura — Business Logic /
Metadata / Storage — buzilmasligi kerak). Ularni bog'laydigan kod
(PostDocument) shu ikkalasiga ham bog'liq bo'lgani uchun UCHINCHI, alohida
paketda yashaydi. Bu — foydalanuvchi bilan `AskUserQuestion` orqali
tasdiqlangan qaror (2026-09-05); muqobillar (businesslogic'ni storage'ga
yoki aksincha bog'liq qilish) ATAYLAB rad etildi.

## Asosiy chaqiruv

```go
res, err := posting.PostDocument(ctx, reg, storageEngine, posting.Input{
    Document:   doc,           // *metadata.DocumentDef
    DocumentID: "existing-doc-uuid",
    Period:     time.Now(),    // ostiga qarang: "Nega Period/DocumentID oddiy maydon"
    Header:     map[string]interface{}{"customer": "ACME"},
    Sections: map[string][]map[string]interface{}{
        "rows": {{"item": "widget-id", "warehouse": "wh-1", "qty": "3"}},
    },
    Prefetch: []storage.BalanceQuery{
        {Register: "Stock", Resources: []string{"quantity"}, Keys: []storage.BalanceKey{
            {Dims: map[string]any{"item": "widget-id", "warehouse": "wh-1"}},
        }},
    },
})
// res.Movements — bazaga ALLAQACHON yozilgan; res.Attempts — Smart Retry
// necha marta ishga tushgani.
```

`PostDocument` — qulaylik uchun `businesslogic.NewTengoEngine()` bilan
ishlaydi. `Post(ctx, reg, store, engine, in)` — `businesslogic.Engine`
interfeysi orqali (testlar, muqobil motorlar uchun).

## Nega `Period`/`DocumentID` Document.HeaderFields'dan avtomatik topilmaydi

`period` metadata darajasida `reservedFieldNames`da (hech qanday
HeaderField shu nomda bo'la olmaydi) — va "qaysi header maydon hujjat
sanasini bildiradi" degan alohida metadata konstruktsiyasi hali yo'q (bu —
kelajakdagi hujjat life-cycle qatlamining ishi). Shu sababli `Post()` buni
HAR QANDAY hujjat turi uchun bir xilda, taxmin qilmasdan, chaqiruvchidan
oddiy parametr sifatida oladi — chaqiruvchi (masalan kelajakdagi "PostSale"
business-oqimi) o'zining aniq qaysi maydon sana ekanini biladi.

## Nega `reject(msg)`, `error(msg)` emas

SINAB ANIQLANGAN: Tengo'ning o'z `error(msg)` builtin'i shunchaki Error
QIYMATI yaratadi, ijroni TO'XTATMAYDI. `reject(msg)`
(`businesslogic/adapter.go`) — bu paket bilan bir vaqtda qo'shilgan,
HAQIQIY Go xatosi qaytaruvchi funksiya. Batafsil:
`businesslogic/README.md`, "`reject(msg)`" bo'limi.

## Deterministic Lock Ordering

Register jadvallari Append-Only — "joriy qoldiq" uchun yagona
mutatsiyalanadigan qator yo'q, shuning uchun klassik `SELECT ... FOR
UPDATE` jismonan qo'llanilmaydi. `storage/postgres` PostgreSQL advisory
lock (`pg_advisory_xact_lock`) ishlatadi — batafsil: `storage/README.md`,
"`Tx.Lock` — Deterministic Lock Ordering".

## Nega `storage.ErrInsufficientStock` bu paketda Go kodida tekshirilmaydi

"Qoldiq yetarli emasmi" — bu HAR bir Balance registr uchun universal
haqiqat emas (ba'zi sxemalarda ataylab manfiy qoldiqqa ruxsat berilishi
mumkin). AGENTS.md qoida 3 ("business-specific qoidalar Go'da qattiq
yozilmaydi") bo'yicha bu tekshiruv skriptning o'zida (`reject(msg)` orqali)
bo'lishi kerak. Batafsil: `doc.go`.

## AccountingRegister (ledger) integratsiyasi — Bosqich B (2026-09-06)

`businesslogic.RunResult.Entries` — `Movements` bilan bir xil "buferda
yig'ish, faqat Commit'dan keyin haqiqiy" tamoyiliga bo'ysunadi, lekin
alohida yo'l bilan yoziladi (registr va ledger — ikki butunlay boshqa
jadval shakli):

- **`validatePostLedgers(doc, entries)`** — `validatePostRegisters`ning
  tengdoshi: skript e'lon qilinmagan ledgerga (`Document.PostLedgerDefs()`
  ro'yxatida yo'q) yozsa, DARHOL rad etadi, HECH NARSA Commit qilinmaydi.
- **Qulflash — BITTA `tx.Lock()` chaqiruvida, registr bilan birga**
  (`storage.Tx.Lock`ning "barcha kerakli kalitlar bitta chaqiruvda"
  shartiga mos — aks holda ikki alohida chaqiruv teskari tartibda mos
  kelib deadlock xavfi bor). `lockKeysForLedgers` har `Entry`'dan IKKITA
  `LockKey` hosil qiladi (debit va credit hisob uchun alohida — bitta
  provodka IKKI hisobga tegishli), `ledger:` prefiksi bilan
  (`ledgerLockPrefix`) — chunki Register va AccountingRegister nomlari
  FAQAT o'z `kind`i ICHIDA global unikal (`metadata/loader.go`, `claim()`)
  — "Stock" nomli ikkalasi ham mavjud bo'lishi mumkin. Subconto ATAYLAB
  kalitga kiritilmaydi (hisobning o'zi bo'yicha qulflash yetarli va
  soddaroq).
- **`buildLedgerRecords`** — `Entry.DebitAccount`/`CreditAccount` (YAML'dagi
  barqaror `AccountDef.Name`) shu yerda, FAQAT shu yerda — bazaga
  yozishdan bevosita oldin — `metadata.ChartOfAccountsDef.AccountID(name)`
  orqali storage darajasidagi UUID'ga aylantiriladi. `SubcontoDt`/
  `SubcontoCt` — `marshalSubconto` orqali kanonik JSON matn (Go
  `encoding/json` — map kalitlari avtomatik alifbo tartibida).
- Ledger nomi bo'yicha alifbo tartibida `tx.BulkInsert(postgres.
  LedgerTable(l), ...)` — registr `BulkInsert`laridan KEYIN, lekin
  "posted=true" Update'dan OLDIN, bir xil tranzaksiyada.

**Chart of Accounts seed** — `posting`ning o'zi seed qilmaydi (bu
`storage/postgres.SeedAllChartsOfAccounts`ning ishi, `cmd/irmoqdemo`ga
ulangan); `posting` faqat `chart.AccountID(name)`ni HISOBLAYDI (DB
so'rovisiz) va bu qiymat oldindan seed qilingan `chart_<Nom>` qatoriga mos
kelishini FK cheklovi orqali PostgreSQL'ning o'zi tekshiradi.

## Testlar

```
go test ./posting/...
```

Barcha sof orkestratsiya testlari xotiradagi (`fakeStore`/`fakeTx`)
`storage.Engine`/`Tx` implementatsiyasi bilan ishlaydi — haqiqiy PostgreSQL
kerak emas (bu SQL/DDL'ni emas, ORKESTRATSIYA mantig'ini — retry, lock,
micro-check, record shakllantirish — sinaydi). Ledger integratsiyasi esa
(`post_ledger_integration_test.go`) HAQIQIY PostgreSQL'ga qarshi (FK
cheklovlari — AccountName -> AccountID tarjimasining to'g'riligini FAQAT
haqiqiy bazaga qarshi to'liq tasdiqlash mumkin, `IRMOQ_TEST_DATABASE_URL`
bo'lmasa avtomatik skip).

## Ko'lam — ATAYLAB QURILMAGAN

- **Ledger-balansga asoslangan prefetch/micro-check (Smart Retry)** —
  registrlardan farqli, ledger uchun hozircha FAQAT Deterministic Lock
  Ordering ta'minlanadi ("printsip bir xil" talabiga mos), haqiqiy balans
  (masalan "bu hisobning qoldig'i yetarlimi") tekshiruvi hali yo'q —
  `lockKeysForLedgers` doc-izohida ham aniq belgilangan.
- `CalculationRegisterDef` posting'i — `businesslogic` bilan bir xil
  chegara.
- ~~`reject()` xatosini farqlash~~ — QURILDI (2026-09-14, `ErrRejected`;
  2026-09-16'dan `*RejectError{Message}`).
- ~~Prefetch'ni "ANIQ shu qatorning balansi" uslubida o'qish~~ — QURILDI
  (2026-09-16): `balances.<Registr>.get(dims)` — `balances.go`. O'qilgan
  kalitlar qulflanadi va qulfdan keyin qayta tekshiriladi. `Input.Operative`
  skriptga `operative` sifatida beriladi (qaysi holat operativ — chaqiruvchi
  belgilaydi; api: sana bugun). Hali yo'q: `get` sanaga (AsOf) ko'ra o'qish,
  bir nechta kalitni bitta so'rovda o'qish (har kalit — alohida so'rov).
- Boshqa backend (masalan SQLite) uchun jadval nomlash va Lock strategiyasi
  — hozircha `posting` faqat `storage/postgres`ga bog'liq.
