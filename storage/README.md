# `storage` / `storage/postgres` — IRMOQ 2-qavat: StorageEngine

`storage` — neytral kontrakt (Record/Query/Engine). SQL ham, PostgreSQL ham
BILMAYDI. `storage/postgres` — birinchi backend (§0: Faza 1, faqat markaziy
PostgreSQL). Ikkinchi backend — `storage/sqlite` (Bosqich C, ROADMAP.md
§2.3: DDL 2026-09-06, Engine/Tx runtime 2026-09-14, `modernc.org/sqlite`,
serversiz bitta fayl) — `storage.Engine`/`Tx` kontraktini to'liq
qondiradi; SQLite tur tizimi tufayli ataylab qabul qilingan farqlar
(decimal faqat tenglik bilan, `Tx.Lock` NO-OP va h.k.):
`storage/sqlite/README.md`.

```
metadata.SchemaRegistry ──▶ postgres.GenerateDDL ──▶ CREATE TABLE / INDEX / FK
                                                          │
Business Logic ──▶ storage.Record/Query ──▶ postgres.Engine ──▶ *sql.DB (lib/pq)
```

## Nega lib/pq, pgx emas

Bu muhitda `proxy.golang.org` allowlist'da yo'q, faqat GitHub'dan bevosita
klonlash mumkin. `pgx/v5` ~10 ta tranzitiv bog'liqlikka ega (puddle,
golang.org/x/crypto, x/sync, x/text, ...) — hammasini qo'lda vendorlash
amaliy emas edi. `lib/pq`ning `go.mod`ida **hech qanday** tashqi bog'liqlik
yo'q va COPY protokolini (`pq.CopyIn`) qo'llab-quvvatlaydi — bizga aynan shu
kerak edi.

`storage.Engine` interfeysi buni chaqiruvchidan **butunlay yashiradi**:
kelajakda pgx'ga o'tish `storage/postgres` ichidagi implementatsiya
detali — Business Logic yoki Metadata Engine'ga hech qanday ta'sir
qilmaydi.

## DDL generatsiyasi

Jadval nomlash: `catalog_<nom>`, `register_<nom>`, `document_<nom>`,
`document_<hujjat>_<tabel_qism>`, `chart_<nom>`, `ledger_<nom>` — barchasi
kichik harfda (metadata qatlami nomlarni registrga sezgir emas holda
solishtiradi, SQL nomi ham shu tekislikda bo'lishi shart). 63 baytdan
oshib ketsa (uzun hujjat + uzun tabel qism), FNV-32 xash bilan
qisqartiriladi (`safeIdent`).

**Ikki bosqichli DDL:**

1. Barcha `CREATE TABLE` — FK'siz (faqat UUID ustun).
2. Barcha `ALTER TABLE ADD CONSTRAINT ... FOREIGN KEY` — jadvallar
   allaqachon mavjud bo'lgandan keyin.

Bu forward va aylanma (circular) referensiyalarni (masalan
`Document.Sale.base_doc -> Document.GoodsReceipt`, ikkalasi ham bir-birini
bilmasdan yozilgan bo'lishi mumkin) tabiiy hal qiladi.

**Tip xaritasi:**

| metadata.DataType | PostgreSQL |
|---|---|
| TypeString (length>0) | VARCHAR(length) |
| TypeString (length=0) | TEXT |
| TypeInt64 | BIGINT |
| TypeDecimal | NUMERIC(precision,scale) |
| TypeBool | BOOLEAN |
| TypeTimestamp | TIMESTAMPTZ |
| TypeUUID / TypeRef | UUID (+ FK) |
| TypeEnum | VARCHAR(eng uzun qiymat) + `CHECK (col IN (...))` (§12.2) |

**Append-Only — sxema darajasida majburlangan.** `register_*` va `ledger_*`
jadvallarida ATAYLAB `active`/`updated_at` ustuni YO'Q — qatorni "yashirish"
yoki o'zgartirish uchun ustun yo'q, faqat yangi (sторно) qator qo'shish
mumkin (Sync Decision Log, Conflict Resolution: Append-Only). Runtime'da
ham ikkinchi himoya qatlami bor: `Engine.Update()` bu jadvallar uchun
`storage.ErrAppendOnly` qaytaradi.

**Buxgalteriya yadrosi:** `ledger_*` jadvalida `subconto_dt`/`subconto_ct`
— JSONB, GIN index (`jsonb_path_ops`) bilan. Bu FAQAT sериализация
formati — mazmuni runtime'da (POST vaqtida, hali qurilmagan Business Logic
qatlamida) Chart of Accounts'dagi majburiy subconto turlariga solishtiriladi
(qarang: `metadata/README.md`, "Cheklanmagan JSON emas").

## `storage.Engine` kontrakti

```go
type Engine interface {
    BeginTx(ctx) (Tx, error)
    Insert(ctx, rec Record) error
    Update(ctx, table, id string, fields map[string]any, expectVersion int64) error
    Find(ctx, q Query) ([]Record, error) // Query.Offset — 2026-09-14, pagination
    BatchGetBalances(ctx, q BalanceQuery) (map[string]Balance, error)
    BatchGetLedgerBalances(ctx, q LedgerBalanceQuery) (map[string]LedgerBalance, error) // 2026-09-09, BatchGetBalances'ning ledger tengdoshi
    Upsert(ctx, rec Record, keyColumns []string) error                       // 2026-09-14, faqat info_ (noperiodik ma'lumot registri)
    SliceLast(ctx, q SliceLastQuery) ([]Record, error)                        // 2026-09-14, periodik ma'lumot registri — "sana holatiga eng so'nggi"
}

type Tx interface {
    Lock(ctx, keys []LockKey) error                      // Deterministic Lock Ordering
    BatchGetBalances(ctx, q BalanceQuery) (map[string]Balance, error) // Lock()dan KEYIN, micro-check uchun
    BulkInsert(ctx, table string, recs []Record) error   // COPY orqali
    Update(ctx, table, id string, fields map[string]any, expectVersion int64) error // 2026-09-05, Document Lifecycle
    DeleteWhere(ctx, table string, where []Condition) (int64, error)                // 2026-09-05, Document Lifecycle
    HasLaterMovement(ctx, checks []LaterMovementCheck) ([]LaterMovement, error)       // 2026-09-05, Unpost xavfsizlik sharti
    HasLaterLedgerEntry(ctx, checks []LaterLedgerEntryCheck) ([]LaterMovement, error) // 2026-09-06, ledger uchun tengdosh
    Commit(ctx) error
    Rollback(ctx) error
}
```

Master Decision Log'dagi to'rttaga (`Insert/Update/Find/BeginTx`)
**`BatchGetBalances`** qo'shildi — §3.2'dagi Prefetch + Snapshot oqimi buni
ALOHIDA, bulk operatsiya sifatida talab qiladi: oddiy `Find` bilan N ta
kalit uchun N marta so'rov qilish — aynan oldini olmoqchi bo'lgan narsa.

### `TxEngine` - bir neça amal bitta tranzaksiyada (2026-12-28)

`BeginEngine(ctx, engine, plan)` oçiq tranzaksiya ustida `Engine` beradi: `document.Unpost`, `document.Update` va
`posting.PostDocument` öz `BeginTx`/`Commit` ini çaqiraveradi, haqiqiy COMMIT esa bitta - `TxEngine.Commit`.

- **Qulf.** Birinçi `Lock` kutadi, keyingilari kutmaydi: band kalit - `ErrTxRestart`. Çaqiruvçi şu `TxPlan` bilan qaytadan
  boşlaydi, unda hamma maʼlum kalit boşida olinadi. `ErrDeadlock` (40P01) ham şunday (`TxRestartable`).
- **Muddat** (`TxLimits`, `Engine.TxLimits`): `Wait` - birinçi qulfgaça, `Hold` - şundan COMMIT gaça (SQLite'da 4 s, çunki
  yozuvçi bitta), `Commit` - javobni kutiş, `Total` - qaytadan boşlaşlar bilan. Tugasa `TxTimeoutError`.
- **Jim tarmoq** (PostgreSQL). Muddat tugagaç javob 2 soniya kutiladi va soket yopiladi (`postgres.OpenDB`, `silent.go`); bazaning öz
  muddati (`TxBounder.Bound`, `Wait` va `Hold` ning kattasidan uçdan birga uzun) tranzaksiyani bizsiz bekor qiladi.
- **Taqiqlaş sanasi va ketma-ketlik belgisi** Commit oldidan, sozlamalar qulfi ostida tekşiriladi va yoziladi.
- **`CommitError`** - COMMIT yuborilgan, tasdiq yöq. `TxStatuser.TxStatus(TxID)` yakunini aytadi (PostgreSQL, `txid_status`).

Namuna: `api/doc_edit.go`. Tranzaksiya içida bajarib bölmaydigan amallar (`Upsert`, jurnal röyxati, ...) xato beradi.

### `Tx.Lock` — Deterministic Lock Ordering (2026-09-05)

Dastlab shu yerda "`SELECT ... FOR UPDATE` orqali qo'lga olish hali
yozilmagan" deb yozilgan edi — lekin `PostDocument` orkestratsiyasi
(`posting` paketi) ustida ishlashda ANIQLANDIKI, register jadvallari
**Append-Only** (faqat INSERT, qarang yuqorida) bo'lgani uchun "joriy
qoldiq"ni ifodalovchi YAGONA, mutatsiyalanadigan qator JISMONAN MAVJUD
EMAS (qoldiq har doim `BatchGetBalances`dagi `SUM(...) GROUP BY` orqali
tarixiy qatorlardan hisoblanadi) — klassik "bitta qatorni qulflash"
jismonan qo'llanilmaydi.

Shu sababli `storage/postgres`'da PostgreSQL **advisory lock**
(`pg_advisory_xact_lock`) ishlatildi: har bir kalit
`"Register|BalanceKey.Hash()"` matniga, so'ng FNV-1a 64-bitli songa
aylantiriladi; BARCHA kalitlar BITTA `Tx.Lock()` chaqiruvida, ALIFBO
tartibida (Deterministic Lock Ordering) qulflanadi — tranzaksiya
doirasida (xact-scoped), Commit()/Rollback()da avtomatik bo'shaydi.
`Tx.BatchGetBalances` (Engine.BatchGetBalances bilan bir xil SQL, lekin
USHBU tranzaksiya ichida) — micro-check qadami buni `Lock()`dan KEYIN
chaqirib, prefetch paytida o'qilgan qiymatlar hali ham to'g'riligini
tekshiradi (`storage/postgres/postgres.go`, `pgTx.Lock`/`pgTx.
BatchGetBalances`).

DIQQAT: bu FAQAT PostgreSQL backend'ga xos mexanizm — kelajakda boshqa
backend (masalan SQLite) qo'shilsa, o'zining mos strategiyasini
tanlashi kerak bo'ladi (SQLite'da haqiqiy parallel yozuvchilar
bo'lmagani uchun ehtimol butunlay boshqacha yechim kifoya qiladi).

### `Balance.Resources` — nega `string`, `float64` emas

PostgreSQL `NUMERIC`dan xom matn holida qaytariladi. Suzuvchi nuqta (`float64`)
yig'indi hisoblashda xatolik to'playdi — buxgalteriyada bu qabul qilinmaydi
(xuddi decimal-dimension taqig'idagi sabab, faqat bu safar resurslar
tomonida). Aniq arifmetika kerak bo'lganda (Tengo qatlamida, hali
qurilmagan) shu matn decimal kutubxonasiga o'tkaziladi.

### `BalanceKey.Hash()` — nega string qiymatlar kichik harfga aylantiriladi

PostgreSQL UUID ustunini matnga aylantirsa HAR DOIM kichik harfda qaytaradi.
Agar chaqiruvchi RAM'da katta harfli UUID bilan kalit tuzsa-yu, `Hash()`
buni normallashtirmasa, keyinroq DB'dan qayta o'qilgan qatordan hisoblangan
hash bilan mos kelmasligi mumkin edi. Bu — metadata qatlamining
"registrga sezgir emas" konventsiyasi bilan ham izchil.

## Optimistic concurrency (`ErrStaleState`)

`Update(..., expectVersion)`: `expectVersion >= 0` bo'lsa, DB'dagi joriy
`version` bilan solishtiriladi. Mos kelmasa — `storage.ErrStaleState`
(§1.4, Smart Retry: butun Tengo bosqichidan qayta boshlash). `id` umuman
topilmasa — `storage.ErrNotFound`. Ikkalasi bitta "0 qator o'zgardi"
holatidan farqlanadi: xato yo'lida (muvaffaqiyatli yo'lda emas) bitta
qo'shimcha `SELECT` bilan.

## Xato tarjimasi

DB'ning xom xatosi hech qachon yuqoriga chiqmaydi (§1.2):

| PostgreSQL | Neytral |
|---|---|
| `unique_violation` (23505) | `storage.ErrDuplicate` |
| `foreign_key_violation` (23503) | `storage.ErrNotFound` |
| boshqa | `*postgres.Error` (o'ralgan, lekin `Unwrap()` bilan) |

## Testlar

```
go test ./storage/...                    # metadata-level unit + DDL struktura testlari
```

Integratsion testlar (`storage/postgres/postgres_test.go`) haqiqiy
PostgreSQL'ga muhtoj va `IRMOQ_TEST_DATABASE_URL` o'rnatilmasa avtomatik
SKIP qilinadi:

```bash
# Lokal PostgreSQL (masalan Docker):
#   docker run -d -p 5432:5432 -e POSTGRES_PASSWORD=irmoq -e POSTGRES_USER=irmoq -e POSTGRES_DB=irmoq_test postgres:16

export IRMOQ_TEST_DATABASE_URL="host=127.0.0.1 port=5432 user=irmoq password=irmoq dbname=irmoq_test sslmode=disable"
go test -race ./storage/...
```

Integratsion testlar tekshiradigan narsalar: DDL haqiqiy bazada
qo'llanishi, Catalog CRUD + optimistic concurrency, FK buzilishi →
`ErrNotFound`, Append-Only → `ErrAppendOnly`, `BulkInsert` (COPY) +
`BatchGetBalances` (jumladan Point-in-Time `AsOf` va "topilmagan kalit
natijada yo'q" semantikasi), Chart of Accounts ierarxiyasi + Ledger
JSONB subconto, `BatchGetLedgerBalances` (`TestIntegration_
BatchGetLedgerBalances` — bir necha hisob, debit/kredit/net, Point-in-Time
`AsOf`, so'ralgan-lekin-ishtirok-etmagan hisobning natijada UMUMAN
yo'qligi), `Tx.BatchGetBalances`ning USHBU tranzaksiya ichidagi hali
Commit qilinmagan yozuvlarni ko'rishi (lekin BOSHQA ulanish ko'rmasligi),
va **`Tx.Lock` HAQIQIY ikkita parallel tranzaksiya orasida bloklashini**
(bitta goroutine'da ochilgan tranzaksiya, ikkinchisi alohida ulanishda —
birinchisi Rollback qilguncha kutishi tasdiqlangan).

## Qilingan (2026-09-05): `PostDocument` orkestratsiyasi

`PostDocument` orkestratsiyasi (prefetch → Tengo → BeginTx → Lock →
micro-check → BulkInsert → Commit, Smart Retry bilan) va Deterministic
Lock Ordering'ning haqiqiy qo'llanilishi (`Tx.Lock`, yuqorida) — ENDI
qurilgan. Oqimning o'zi bu paketda EMAS, alohida `posting` paketida
yashaydi (`businesslogic` va `storage` ikkalasiga ham bog'liq bo'lgani
uchun — ikkalasi ham bir-birini import qilmaydi, qarang: `posting/doc.go`).
Batafsil: `posting/README.md`.

## Qilingan (2026-09-05): Document Lifecycle uchun yangi imkoniyatlar

`ROADMAP.md`ning §2.1-§3.1'ida rejalashtirilgan Document Lifecycle
(`document` paketi) uchun bu qatlamga uchta yangi imkoniyat qo'shildi:

- **`Tx.Update`** — `Engine.Update` bilan bir xil semantika (optimistic
  concurrency, Append-Only jadvalda `ErrAppendOnly`), lekin USHBU
  tranzaksiya ichida. Kerak bo'lish sababi: `posting.Post()` endi
  muvaffaqiyatli Commit'dan OLDIN, Movement'lar bilan BIR XIL
  tranzaksiyada, hujjatni "posted=true" deb belgilaydi (avval bu
  bog'lanish YO'Q edi — qarang: `posting/README.md`).
- **`Tx.DeleteWhere(table, where []Condition) (int64, error)`** — shartga
  mos qatorlarni o'chiradi. Append-Only jadvalda (register_/ledger_)
  FAQAT `recorder_id` (yoki `recorder_type`) tengligiga TORAYTIRILGAN
  bo'lishi MAJBURIY tekshiriladi (`assertDeleteAllowed`,
  `storage/postgres/postgres.go`) — bu Append-Only qoidasidan 2026-09-05
  qarori bilan ONGLI ravishda ochilgan, tor, nazorat qilinadigan istisno
  (qarang: `CLAUDE.md`, "Unpost va Append-Only qoidasi"; `AGENTS.md`
  rule 8). Bo'sh `where` — HAR QANDAY jadval uchun taqiqlangan (butun
  jadvalni tasodifan o'chirib yuborish xavfidan himoya).
- **`Tx.HasLaterMovement`** — Unpost xavfsizlik sharti: berilgan
  (registr, kalit) bo'yicha, berilgan davrdan KEYIN va BOSHQA
  recorder_id'dan yozilgan harakat bor-yo'qligini tekshiradi, topilsa —
  o'sha harakatni yozgan hujjatning `recorder_id`sini ham qaytaradi
  (`LaterMovement.BlockingRecorderID`) — chaqiruvchi "avval ANIQ QAYSI
  hujjatni bekor qiling" deb aniq xato bera olishi uchun. To'liq
  Sequence Tracker (hali qurilmagan) EMAS — faqat `period` ustuni
  bo'yicha tor tekshiruv (bir xil davrda ikki hujjat degan chekka holat
  hisobga OLINMAYDI — ataylab qabul qilingan cheklov).

Shu bilan bog'liq: `storage.Record.ID` endi BO'SH ("") bo'lishi mumkin —
bu jadvalda sinтетик "id" ustuni umuman yo'qligini bildiradi (hujjat
tabel qismi jadvallari — kompozit `PRIMARY KEY (doc_id, line_no)`).
`Engine.Insert` va `Tx.BulkInsert` bunday holatda "id" ustunini
yozishga umuman urinmaydi.

Batafsil, to'liq Unpost oqimi: `document/README.md`.

## Qilingan (2026-09-06): AccountingRegister (ledger) uchun yangi imkoniyat

Bosqich B (`CLAUDE.md`, "Bosqich B") doirasida, `document.Unpost`ning
ledger tomonini yopish uchun:

- **`Tx.HasLaterLedgerEntry(ctx, checks []LaterLedgerEntryCheck)
  ([]LaterMovement, error)`** — `Tx.HasLaterMovement`ning ASIMMETRIK
  ledger jadvali uchun tengdoshi. `ledger_<Nom>` jadvalida bitta qator
  IKKI hisobga (debit va credit, har birining o'z subconto ustuni bilan)
  tegishli — oddiy `LaterMovementCheck` (bitta o'lchov to'plami) buni
  ifodalay olmaydi, shuning uchun alohida `LaterLedgerEntryCheck{Ledger,
  Account (AccountID — UUID matni, `AccountDef.Name` EMAS), Subconto
  map[string]string, AfterPeriod, ExcludeRecorderID}` turi qo'shildi.
  Natija turi (`LaterMovement`) QAYTA ISHLATILADI — ikkalasi ham bir xil
  "Found + BlockingRecorderID" shaklida javob beradi.
- `storage/postgres/postgres.go`, `pgTx.HasLaterLedgerEntry` — SQL:
  `((debit_account = $1 AND subconto_dt = $2::jsonb) OR (credit_account =
  $1 AND subconto_ct = $2::jsonb)) AND recorder_id <> $3 AND period > $4`
  (bitta so'rov debit VA credit tomonni BIRDAN tekshiradi — "OR" orqali).
  Subconto tengligi PostgreSQL JSONB'ning `=` operatori orqali — bu
  STRUKTURAVIY tenglik (matn emas), shuning uchun Go tomonidagi kalit
  tartibi (`encoding/json.Marshal`, avtomatik alifbo tartibi bo'lsa ham)
  ahamiyatsiz.
- `assertDeleteAllowed`/`isAppendOnly` ALLAQACHON `ledger_` prefiksini
  qamrab olgan edi (Bosqich A'da, umumiy naqsh sifatida) — `document.
  Unpost`ning ledger `DeleteWhere` chaqiruvi uchun qo'shimcha o'zgarish
  kerak bo'lmadi.

Batafsil, to'liq ledger-aware Unpost oqimi: `document/README.md`.

## Qilingan (2026-09-09): `BatchGetLedgerBalances` — ledger aylanma-saldo

`BatchGetBalances`ning ledger (AccountingRegister) tengdoshi qo'shildi:
`Engine.BatchGetLedgerBalances(ctx, q LedgerBalanceQuery) (map[string]
LedgerBalance, error)`. Ledger jadvali ASIMMETRIK (bitta qator debit_account
VA credit_account'ga BIR VAQTDA tegishli, `BalanceKey` dimensiyasi EMAS)
bo'lgani uchun `BatchGetBalances`dagi bitta `SUM(...) GROUP BY` yetarli
emas — `storage/postgres/postgres.go`'dagi `batchGetLedgerBalances` ikkita
CTE (`d` — debit tomon, `cr` — kredit tomon, har biri o'z ustuniga qarab
`GROUP BY`) quradi, so'ng `FULL OUTER JOIN` bilan birlashtiradi (bironta
hisob FAQAT bitta tomonda uchragan bo'lishi mumkin, masalan sof xarajat
hisobi hech qachon kredit tomonda emas).

**Net (Debit − Kredit) qayerda hisoblanadi**: `LedgerBalance` doc-izohida
aytilganidek, `Balance`ning "aniq arifmetika bu paketning ishi emas"
qoidasi Go-darajasidagi MATN-arifmetikaga (masalan `shopspring/decimal`
chaqiruvi shu paket ichida) tegishli — bu qoida buzilmadi, chunki Net
to'g'ridan-to'g'ri SQL `NUMERIC` ayirish orqali (`COALESCE(d.x,0) -
COALESCE(cr.x,0)`) hisoblanadi, xuddi `BatchGetBalances`ning o'zi ham
`SUM(...)`ni Go'da EMAS, SQL'da bajarishi bilan bir xil pretsedent.

**`Accounts` filtri — `pq.Array` + `= ANY($N::uuid[])`**: bu loyihada
ilgari e'lon qilingan (lekin ishlatilmagan) `storage.OpIn`/`= ANY($N)`
naqshining BIRINCHI haqiqiy qo'llanilishi (`buildWhere`, yuqorida) — `uuid[]`
ga ANIQ cast SHART, aks holda PostgreSQL `pq.Array([]string)`ni `text[]`
deb qabul qilib, UUID ustuni bilan solishtirishda xato beradi.

Tx'da SIBLING YO'Q (`BatchGetBalances`dan farqli) — `posting` paketi ledger
uchun prefetch/micro-check mexanizmini ATAYLAB ishlatmaydi (pastdagi "Hali
qilinmagan" bandi ALIHIDA, qurilmagan qoladi — bu METOD faqat
tranzaksiyasiz o'qish, masalan `api` paketining hisobot/balans endpoint'i,
uchun). Batafsil: `api/README.md`, "Ledger balansi".

## Qilingan (2026-09-14): `Query.Offset` — offset asosidagi pagination

`storage.Query`ga `Offset int` maydoni qo'shildi (Engine/Tx interfeysi
O'ZGARMADI — faqat so'rov strukturasi kengaydi, `posting` testlaridagi
`fakeStore` kabi mavjud implementatsiyalarga ta'sir yo'q).
`postgres.Engine.Find` uni `OFFSET N` sifatida (`LIMIT`dan keyin) qo'shadi.

Ikkita fail-fast qoida (`Find` SQL yuborishdan OLDIN tekshiradi):

- `Limit < 0` yoki `Offset < 0` — xato.
- `Offset > 0`, lekin `OrderBy` bo'sh — xato: tartibsiz so'rovda "N-qatordan
  keyingi sahifa" aniqlanmagan, PostgreSQL har safar boshqa tartib qaytarishi
  mumkin; jim noto'g'ri sahifa qaytarishdan ko'ra aniq rad etish afzal.

`OrderBy` TO'LIQ (unikal) tartib berishi — chaqiruvchining ishi (masalan
`api` paketi catalog uchun `id`, registr/ledger uchun `period, id`
ishlatadi): faqat `period` bo'yicha tartiblashda bitta hujjatning barcha
harakatlari bir xil `period`ga ega bo'lgani uchun sahifa chegarasi beqaror
bo'lardi.

Nega cursor (keyset) emas — qarang `api/doc.go`, "Pagination" bo'limi.

## Qilingan (2026-09-17): hujjat raqami — `Tx.NextNumber` va hisoblagich jadvali

`metadata.DocumentDef.Numbering` e'lon qilingan bo'lsa (qarang metadata/
README.md, "Hujjat raqami"), DDL ikkita narsa qo'shadi:

- hujjat jadvalida `number VARCHAR(n) NOT NULL UNIQUE` (SQLite'da `TEXT NOT
  NULL UNIQUE`) — unikallik hisoblagichdan MUSTAQIL, baza darajasidagi
  kafolat;
- butun sxema uchun BITTA `irmoq_doc_numbers (doc_type, period_key, last_no)`
  hisoblagich jadvali — faqat kamida bitta hujjat raqamlashni e'lon qilgan
  bo'lsa (pay-as-you-go).

`Tx.NextNumber(ctx, docType, periodKey) (int64, error)` — UPSERT + RETURNING
bitta operatorda: qator yo'q bo'lsa 1 bilan yaratiladi, bor bo'lsa bittaga
oshiriladi. Qator tranzaksiya oxirigacha qulflanadi, shuning uchun parallel
ikki `document.Create` bir xil raqam OLMAYDI (tasdiqlangan:
`TestIntegration_NextNumber_ConcurrentTransactionsSerialize` — ikkinchi
tranzaksiya birinchisi Commit qilguncha kutadi). Rollback bo'lsa raqam
sarflanmaydi — o'sha raqam keyingi hujjatga beriladi.

Engine darajasida sibling ATAYLAB yo'q: raqam DOIM hujjat yozuvi bilan bir
xil tranzaksiyada ajratilishi kerak.

## Hali qilinmagan

- Runtime subconto validatsiyasi `entries.X.add()` skript darajasida
  ALLAQACHON bor (`businesslogic/ledger.go`, "hammasi majburiy" qoidasi);
  bu yerda (storage darajasida) qolgan yagona ochiq band — POSTING
  vaqtidagi ledger-balans asosidagi (Debit/Kredit yig'indisi)
  prefetch/micro-check — hozircha FAQAT Deterministic Lock Ordering bor,
  haqiqiy balans tekshiruvi yo'q (qarang: `posting/README.md`, "Ko'lam —
  ATAYLAB QURILMAGAN"). DIQQAT: bu 2026-09-09'da qo'shilgan
  `BatchGetLedgerBalances` (tranzaksiyasiz, HISOBOT uchun o'qish) bilan
  ARALASHTIRILMASIN — ular boshqa-boshqa muammoni yechadi.

## Qilingan (2026-09-19): registr jamlanmalari (`totals_<Nom>`)

`RegisterDef.Totals` (sxema: `totals: {enabled: true}`, faqat balance registr) yoqilgan bo'lsa DDL
`totals_<Nom>` jadvalini yaratadi: o'lchovlar + `month` (UTC "YYYY-MM") + resurslar (ishorali oylik aylanma) +
`mov_count`. Backend'dan mustaqil qism — `storage/totals.go` (`TotalsSpec`, `MovementDeltas`, oy kaliti);
backend'lar — `storage/{postgres,sqlite}/totals.go`.

- Yangilash: `Tx.BulkInsert` / `Tx.DeleteWhere` / `Engine.Insert` — harakatlar bilan BIR tranzaksiyada, delta
  (PG — `ON CONFLICT DO UPDATE`, SQLite — Go'da o'qib-yozish). `mov_count` 0 bo'lsa qator o'chadi.
- O'qish: `ListBalances`/`BatchGetBalances` (yagona generator `planBalance` + `balanceSQL`): `AsOf` yo'q —
  `SUM(totals)`; `AsOf` bor — `month < AsOf oyi` jamlanmadan + oy "dumi" harakatlardan.
- Xizmat: `ConfigureTotals(reg)` (ishga tushishda), `SyncTotals`, `RebuildTotals(register)`, `CheckTotals`.
- Ixtiyoriy (`optional: true`) ölçov jamlanmada ham NULL (0.58, `TotalsNullableDim`): PostgreSQL'da PRIMARY KEY örniga
  `UNIQUE NULLS NOT DISTINCT` (15+), SQLite'da `IS ?` bilan qidiriş va INSERT/UPDATE. Test: `totals_optional_test.go`.
- PostgreSQL `timestamptz` mikrosekundga yumaloqlaydi: `TotalsSpec.PeriodPrecision`.
- Delta HAR QATOR bo'yicha ustun shkalasigacha yumaloqlangan qiymatdan hisoblanadi (2026-12-19, `storedValue`):
  baza qatorni aynan shunday saqlaydi. Yig'indini yumaloqlash shkaladan ortiq kasrli qiymatlarda jamlanmani
  harakatlardan ajratardi. Buxgalteriya jamlanmasi (`LedgerDeltas`) ham shu qoidada. Testlar:
  `storage/totals_test.go`, `storage/{postgres,sqlite}/totals_scale_test.go`, `.../ledger_totals_scale_test.go`.
- Testlar: `storage/{postgres,sqlite}/totals_test.go` — jamlanma yo'li == lyotda yo'li (asosiy invariant).

## Qilingan (2026-09-19): buxgalteriya registri jamlanmalari (`ltotals_<Nom>`)

`AccountingRegisterDef.Totals` (sxema: `totals: {enabled: true}`) yoqilgan bo'lsa DDL `ltotals_<Nom>` jadvalini yaratadi:
`account` + `subconto` (kanonik JSON) + `month` (UTC "YYYY-MM") + har resurs uchun `<res>_dt`/`<res>_ct` + `mov_count`.
Backend'dan mustaqil qism — `storage/ledger_totals.go` (`LedgerTotalsSpec`, `LedgerDeltas`, `CanonicalSubconto`); backend'lar —
`storage/{postgres,sqlite}/ledger_totals.go`.

- Har provodka ikki "yarim" (debet: debit_account+subconto_dt; kredit: credit_account+subconto_ct), har biri o'z qatoriga delta.
- Yozish: `Tx.BulkInsert` / `Tx.DeleteWhere` / `Engine.Insert` — provodka bilan BIR tranzaksiyada.
- O'qish: `BatchGetLedgerBalances` va `ListLedgerTurnover` — bitta "yarimlar" manbasi (`halvesSQL`); jamlanma yoqilgan bo'lsa
  chegara oyidan oldingi oylar jamlanmadan, qolgani provodkalardan (chegara: AsOf / From, aks holda To).
- Xizmat: `ConfigureTotals(reg)`, `SyncTotals`, `CheckTotals`, `RebuildLedgerTotals(ledger)`.
- Testlar: `storage/{postgres,sqlite}/ledger_totals_test.go` — jamlanma yo'li == lyotda yo'li.

## SQLite -> PostgreSQL ko'chirish va hajm ogohlantirishi (2026-09-19)

- `transfer` paketi (`transfer.SQLiteToPostgres` / `transfer.FromFile`) butun ma'lumotni `Engine.Find` + `Tx.BulkInsert` orqali
  bo'sh PostgreSQL'ga ko'chiradi, jamlanmalarni qayta quradi va qatorlar soni + decimal yig'indilarini tekshiradi;
  xatoda nishon tozalanadi. Buyruq: `-transfer-to "<DSN>"` (`cmd/irmoqapi`, standalone). Backend interfeysi o'zgarmadi.
- `storage.StatsProvider.Stats` (SQLite: sahifalar x sahifa hajmi + `register_*`/`ledger_*` qatorlari; PostgreSQL: baza hajmi) va
  `storage.Assess` (chegaralar `storage/stats.go`, taxminiy) — `GET /api/v1/storage` va UI banneri uchun.
- PostgreSQL Find/Insert natijasidagi `time.Time` endi UTC (SQLite bilan bir xil).
