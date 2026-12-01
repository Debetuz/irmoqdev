# `storage/sqlite` — IRMOQ: SQLite backend (Bosqich C, ROADMAP.md §2.3)

**Hozirgi holat (2026-09-14): QURILDI.** `storage.Engine`/`storage.Tx`
kontraktini to'liq qondiradi — `storage/postgres` bilan bir xil semantika,
serversiz, bitta fayl. DDL generatsiyasi 2026-09-06'da, Engine/Tx runtime
2026-09-14'da yozildi (oraliqdagi to'siq — pastda "Tarix").

```go
eng, err := sqlite.Open("irmoq.db")            // yo'q bo'lsa yaratiladi
ddl, err := sqlite.GenerateDDL(reg)
err = sqlite.ApplyDDL(ctx, eng.DB(), ddl.Statements()) // faqat dastlabki o'rnatishda
err = sqlite.SeedAllChartsOfAccounts(ctx, eng.DB(), reg)
srv := api.NewServer(reg, eng)                  // posting/document ham xuddi shunday
```

Tayyor server: `irmoqapi -schema ./cmd/irmoqdemo/schema -backend sqlite -db
irmoq.db -apply-ddl` (keyingi ishga tushirishlarda `-apply-ddl`siz).

## Nega bu backend kerak

`storage/postgres` — client-server, alohida server talab qiladi. `.exe`
sifatida tarqatiladigan, serversiz o'rnatish (ROADMAP.md §2.4,
`irmoq-build`) uchun yakka foydalanuvchi (buxgalterning o'z kompyuteri)
SQLite'i kerak.

## Drayver — `modernc.org/sqlite` v1.46.1

Pure Go, CGo yo'q (AGENTS.md rule 2 — `CGO_ENABLED=0 GOOS=windows go build
./...` toza). Aynan **v1.46.1** — `go.mod`dagi `go 1.24.7` bilan mos eng
yangi versiya (v1.46.2+ Go 1.25 talab qiladi; minimal Go versiyasini jim
ko'tarmaslik uchun tanlandi). Ichidagi SQLite — 3.51.2.

## Prototip bilan TASDIQLANGAN faktlar (taxmin emas)

Kod yozishdan oldin alohida, bir martalik dastur bilan tekshirildi:

| Fakt | Natija | Dizaynga ta'siri |
|---|---|---|
| `SUM(TEXT ustun)` | **float64** qaytaradi (`10.6`) | Yig'indi aniq int64 bilan (pastda) |
| `decimal_sum`/`decimal_add` kengaytmasi | **yo'q** ("no such function") | SQL darajasida aniq decimal yo'q |
| `BOOLEAN` ustun scan | `int64` 0/1 | O'qishda `bool`ga qaytariladi |
| `time.Time` parametr | `"2026-09-14 10:30:00.0000005 +0000 UTC"` (Go `String()`) | Vaqt Go tomonida qat'iy formatlanadi |
| E'lon qilingan tur `DECIMAL_TEXT(18,3)` | `ColumnTypes`/`PRAGMA table_info`da qavslari bilan saqlanadi, `typeof()` = text | Ustun o'zini tasvirlaydi |
| DSN `_pragma=...&_txlock=immediate` | ishlaydi | `Open` konfiguratsiyasi |
| WAL'da ochiq yozuv tranzaksiyasi | o'qishni bloklamaydi | Prefetch tranzaksiyadan tashqarida xavfsiz |
| Xato kodlari | PK 1555, UNIQUE 2067, FK 787, NOT NULL 1299 | `errors.go` |

## SQLite dialekti — PostgreSQL'dan farqlar (DDL)

To'liq izoh — `ddl.go` fayl boshida (7 band):

| Band | Nima | Nega |
|---|---|---|
| 1 | Decimal — **`DECIMAL_TEXT(p,s)`**, hech qachon `NUMERIC`/`REAL` | Nomida "TEXT" bor, "INT"/"REAL"/"FLOA"/"DOUB" yo'q → TEXT affinligi (hech qachon floatga aylanmaydi); `(p,s)` esa runtime uchun shkalani saqlaydi. |
| 2 | Vaqt — **`TIMESTAMP_TEXT`**, qat'iy `2006-01-02T15:04:05.000000000Z` (UTC, 9 xona) | Leksikografik tartib = xronologik tartib. `time.RFC3339Nano` EMAS — u oxirgi nollarni tashlab tartibni buzadi ("…:00Z" > "…:00.5Z"). |
| 3 | Subconto — TEXT (kanonik JSON) | JSONB yo'q; `encoding/json.Marshal` (kalitlar alifbo tartibida) yozishda ham, `HasLaterLedgerEntry`da ham. |
| 4 | FK — `CREATE TABLE` ichida, **barcha ustunlardan keyin** | `ALTER TABLE ADD CONSTRAINT` yo'q; forward-referensga ruxsat bor. |
| 5 | `foreign_keys` | Har ulanishda `Open` DSN'i orqali yoqiladi. |
| 6 | `VARCHAR(n)` uzunligi tekshirilmaydi | SQLite TEXT chegarasiz — ataylab qabul qilingan farq. |
| 7 | `created_at`/`updated_at`da DEFAULT yo'q | Engine har Insert/Update'da o'zi yozadi. |

## Runtime — ataylab qabul qilingan xatti-harakat farqlari

- **Qiymat konversiyasi ustun turi bo'yicha** (`PRAGMA table_info`, jadval
  bo'yicha Engine'da keshlanadi — `ApplyDDL` Engine ishlatilishidan OLDIN).
  O'qishda yuqori qatlamlar Postgres bilan **bir xil Go turlarini** oladi:
  `bool`, `time.Time` (UTC), `int64`, `string`. Bu muhim: `document` paketi
  `posted.(bool)` tekshiradi — `int64(1)` jim noto'g'ri natija berardi.
- **Decimal yozishda kanonik**: `StringFixed(scale)`, shkalagacha
  yumaloqlanadi, butun qism sig'imdan oshsa rad etiladi (Postgres
  `NUMERIC(p,s)` bilan bir xil); matn bo'lmagan qiymat (masalan float64) —
  xato. `Find` natijasi shuning uchun Postgres'dagidek (`"-2.000"`).
- **Decimal ustunda faqat tenglik** (`=`, `<>`, `IN`) va **ORDER BY yo'q** —
  matn solishtirishi sonli tartib bermaydi (`"10.00" < "9.00"`); jim
  noto'g'ri natija o'rniga aniq xato. (API hozir decimal ustunda faqat
  tenglik filtri ishlatadi.)
- **Yig'indilar aniq**: kanonik shkala tufayli nuqtani olib tashlash qiymatni
  10^scale marta katta butun songa aylantiradi —
  `SUM(CAST(REPLACE(col, '.', '') AS INTEGER))`. SQLite int64 SUM'i aniq,
  to'lib ketsa **"integer overflow" XATOSI** beradi (jim float emas —
  `TestSQLite_SumOverflow_IsErrorNotFloat`). `storage.Balance`dagi "aniq
  arifmetika bu paketning ishi emas" qoidasi buzilmadi: arifmetika hamon
  DB ichida (Postgres `SUM(NUMERIC)` pretsedenti). `shopspring/decimal`
  bu paketda faqat tahlil/yumaloqlash/formatlash uchun import qilingan.
- **Ledger balansi formati** Postgres bilan bir xil: bir tomonda provodka
  bo'lmasa o'sha tomon `"0"`, `Net` esa doim shkala bilan.
- **`Tx.Lock` — NO-OP**: `_txlock=immediate` bilan har tranzaksiya
  `BEGIN IMMEDIATE` — fayl darajasidagi yagona yozish qulfi tranzaksiya
  BOSHIDA olinadi, ikkinchi yozuvchi `BeginTx`da kutadi (`busy_timeout`
  5s). Ikki yozuvchi bir vaqtda faol bo'la olmaydi, demak Deterministic
  Lock Ordering mavzusiz (`TestSQLite_BeginTx_SerializesWriters`).
- **`uuid`/`ref` ustunlar — TEXT, katta-kichik harfga sezgir.** Postgres
  `UUID` turi qiymatni normallashtiradi (`ABC…` = `abc…`) va UUID bo'lmagan
  matnni rad etadi; SQLite'da esa bu oddiy matn tengligi. Server
  generatsiya qiladigan ID'lar doim kichik harfda (`uuid.NewV7().String()`),
  `ref` maydonda katta harfli nusxa FK tomonidan baribir rad etiladi
  (ErrNotFound) — jim nomuvofiqlik faqat FK'siz `type: uuid` maydonda
  mumkin. Mijoz ID'ni server qaytargan ko'rinishda qaytarishi kerak.
- **Jadval nomlari Postgres bilan AYNAN bir xil** (`safeIdent` va h.k. —
  ataylab nusxa, import emas; `TestGenerateDDL_TableNamesMatchPostgres`).
  Shu sababli `posting`/`document` (jadval nomi uchun `storage/postgres`ni
  import qiladi) o'zgarishsiz ishlaydi.

## Testlar

```
go test ./storage/sqlite/...
```

Hech qanday server/muhit o'zgaruvchisi kerak emas — har test o'z
vaqtinchalik faylida, **testlar HAR DOIM ishlaydi**.

- `sqlite_test.go` — `storage/postgres/postgres_test.go`dagi kontrakt
  ssenariylarining SQLite nusxasi (bir xil testdata sxemasi, bir xil kutilgan
  qiymatlar: CRUD + optimistic concurrency, FK, Append-Only, BulkInsert +
  BatchGetBalances + AsOf, tranzaksiya o'z yozuvini ko'rishi, ledger +
  seed + BatchGetLedgerBalances, id-siz tabel qismi, Tx.Update, DeleteWhere
  cheklovlari, HasLaterMovement/HasLaterLedgerEntry, Limit/Offset) va
  SQLite'ga xos himoyalar (decimal kanonikligi va aniqligi, float64 va
  sig'imdan oshishni rad etish, decimal ustunda diapazon/ORDER BY rad etilishi,
  SUM overflow → xato, vaqt aylanma yo'li va tartibi, `parseDeclType`).
- `ddl_test.go` — DDL tuzilishi (`../postgres/testdata/schema`ning o'zi).
- `api/sqlite_integration_test.go` — API ssenariylari (Catalog CRUD,
  pagination, `PUT /documents`, hujjatning to'liq hayot sikli: Create →
  Post [registr + ledger] → balanslar → Unpost) SQLite ustida.

## Topilgan va tuzatilgan xato (2026-09-14)

`accountingRegisterDDL` `FOREIGN KEY` cheklovlarini resurs ustunlaridan
OLDIN yozardi — SQLite buni `near "amount": syntax error` bilan rad etadi.
2026-09-06'da DDL faqat MATN sifatida tekshirilgan, haqiqiy SQLite'ga hech
qachon qo'llanmagan edi. Endi har test DDL'ni haqiqiy faylga qo'llaydi.

**Maxsus belgili fayl yo'li** (`path_test.go`): yo'lda `#` bo'lsa (masalan
`Ҳисоб #1`) `Open` MUVAFFAQIYATLI qaytardi, lekin fayl BOSHQA joyda
yaratilardi — SQLite `file:` URI'da `#`ni fragment deb qirqadi (ma'lumot
jim ravishda noto'g'ri faylga yozilardi). Tuzatildi: `dsn()` yo'ldagi `%`,
`?`, `#`ni URI qoidasiga ko'ra escape qiladi. Test kirillcha, bo'sh joyli,
apostrofli, `#`, `%` va literal `%23` ko'rinishli papkalarda: fayl aynan
ko'rsatilgan joyda paydo bo'lishi va qayta ochishda o'qilishini tekshiradi
(buxgalter dasturni istalgan papkaga qo'yishi mumkin — `standalone` `.db`
faylini dastur yonida yaratadi).

## Tarix — nega Engine/Tx 2026-09-06'da yozilmagan edi

O'sha paytdagi cloud sandbox `modernc.org/sqlite`ni hech qanday yo'l bilan
yuklab ololmadi ("Host not in allowlist" — to'g'ridan-to'g'ri, proxy.golang.org
va device bridge orqali sinab ko'rilgan). Kompilyatsiya qilinmaydigan kodni
"tayyor" deb qoldirmaslik uchun faqat drayverga bog'liq bo'lmagan DDL qismi
yozilgan edi. 2026-09-14'da ish foydalanuvchining o'z mashinasida (tarmoq
ochiq) davom ettirildi.

## Hali qilinmagan

- Migratsiya (mavjud faylga sxema o'zgarishini qo'llash) — `ApplyDDL`
  idempotent emas, Postgres'dagi bilan bir xil holat.
- Katta registrlar uchun jamlanmalar (`_totals`, CLAUDE.md §6.1) — ikkala
  backend'da ham yo'q; SQLite'da `BatchGetBalances` barcha harakatlar
  ustida `SUM` qiladi.
- `go test -race` Windows'da tekshirilmadi (race detector cgo + C
  kompilyator talab qiladi, mashinada yo'q).
