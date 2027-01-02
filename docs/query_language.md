# IRMOQ so'rov tili (Query Language) — dizayn

**Sana:** 2026-09-19 · **Holat (2026-12-27):** 1-7-bosqichlar qurilgan, keyin CAST, sana va matn funksiyalari, oyna funksiyalari (`OVER`) va
INSERT/UPDATE/DELETE qo'shilgan. Quyida avval qarorlar va qoidalar, keyin bosqichlar qurilgan tartibida.

## Qarorlar (Ibrohim, AskUserQuestion, 2026-09-19 — MUZLATILGAN)

Avval "vizual hisobot konstruktorini kengaytirish" taklif qilingan edi; Ibrohim rad etdi: **aynan TIL quramiz** (keyinchalik
qulay bo'lishi uchun — 1C/OneBase'dagidek to'liq so'rov tili). Tanlovlar:

1. **Sintaksis** — inglizcha, SQL'ga o'xshash + 1C konstruksiyalari: `SELECT … FROM … WHERE … GROUP BY`, virtual jadvallar
   `Register.Stock.Balance(&AsOf)`, havola bo'ylab nuqta bilan o'tish `item.unit.title`, `&Param`, `TOTALS … BY … OVERALL`.
   (AI vositalar SQL'ni biladi; 1C'dan kelganlar ham tushunadi.)
2. **Qatlamlar** — parser → neytral AST → **backend SQL yasaydi**. Business Logic (Tengo, API) hech qachon SQL matni ko'rmaydi
   (2026-09-05 muzlatilgan tamoyil saqlanadi): so'rov matni SQL EMAS, u sxema bilan tekshirilib, `storage`ga neytral daraxt
   sifatida beriladi; PostgreSQL va SQLite o'z SQL'ini o'zi yasaydi. Virtual jadvallar MAVJUD yagona generatorlarga
   (qoldiq, aylanma, `SliceLast`, jamlanmalar) ulanadi — tezlik va "bitta generator" qoidasi buzilmaydi.
3. **v1 qamrovi — TO'LIQ**: JOIN, UNION [ALL], ichki so'rovlar (FROM'da, IN, EXISTS, skalyar), `TOTALS` (1C `ИТОГИ`), virtual jadvallar,
   havola navigatsiyasi, parametrlar, agregatlar (decimal ANIQ).
4. **Qo'llanish** — avval hisobot (`query:`) va konstruktor (til matnini yasaydi), keyin Tengo'da `query` obyekti.

Bu "Tengo o'rniga o'z DSL qurilmaydi" (2026-09-05) qaroriga zid EMAS: u skript tili haqida edi; so'rov tili skriptni almashtirmaydi,
so'rov (SELECT) faqat ma'lumot O'QIYDI. INSERT/UPDATE/DELETE 2026-12-07'da qo'shildi, lekin SQL sifatida emas - obyekt modeli orqali
(oxirgi bo'lim).

## Grammatika (1-bosqichda parser shu bo'yicha)

```
query        := select { UNION [ALL] select } [ORDER BY order {, order}] [LIMIT int [OFFSET int]] [totals]
select       := SELECT [DISTINCT] item {, item} FROM source {join} [WHERE expr] [GROUP BY expr {, expr}] [HAVING expr]
              | '(' select ')'
item         := '*' | ident{.ident}'.*' | expr [[AS] alias]
source       := path ['(' [expr {, expr}] ')'] [[AS] alias]      -- jadval yoki virtual jadval
              | '(' query ')' [AS] alias                          -- ichki so'rov (taxallus majburiy)
              | &Param '(' ident tur {, ident tur} ')' [[AS] alias]   -- jadval parametri; tur: int, decimal(p,s), Catalog.X ...
join         := [INNER | LEFT [OUTER] | RIGHT [OUTER] | FULL [OUTER]] JOIN source ON expr
totals       := TOTALS [item {, item}] BY (OVERALL | expr [HIERARCHY]) {, (OVERALL | expr [HIERARCHY])}   -- faqat eng tashqi so'rovda
expr         := OR < AND < NOT < taqqoslash < + - < * / % < unar - + < birlamchi
taqqoslash   := = <> != < <= > >= | IS [NOT] NULL | [NOT] IN (list | query) | [NOT] BETWEEN a AND b | [NOT] LIKE p
birlamchi    := literal | &Param | path | call(args) [OVER ([PARTITION BY expr {, expr}] [ORDER BY order {, order}])]
              | CAST(expr AS decimal(p,s)) | CASE … END | EXISTS (query) | (query) | (expr)
literal      := 123 | 12.50 (aniq decimal MATN — float emas) | 'satr' ('' — qo'shtirnoq) | TRUE | FALSE | NULL
path         := ident{.ident}         -- ustun yoki havola bo'ylab o'tish; "..." — qo'shtirnoqli identifikator (Catalog."Order")
```

Izohlar: `-- satr` va `/* blok */`. Kalit so'zlar katta-kichik harfga sezgir emas; identifikatorlar (sxema nomlari) ham
(loyiha qoidasi: nomlar registrga sezgir bo'lmagan holda unikal).

## Manbalar

| Manba | Ma'nosi |
|---|---|
| `Catalog.X` | ma'lumotnoma |
| `Document.X`, `Document.X.<tabel qismi>` | hujjat sarlavhasi / tabel qismi qatorlari |
| `Register.X` | jamg'aruvchi registr harakatlari |
| `Register.X.Balance(&AsOf [, shart])`, `.Turnover(&From, &To [, davr] [, shart])`, `.BalanceAndTurnover(&From, &To [, davr] [, shart])` | virtual jadvallar (mavjud generatorlar) |
| `InfoRegister.X`, `.SliceLast(&AsOf [, shart])` | ma'lumot registri |
| `Ledger.X`, `.Balance(…)`, `.Turnover(…)`, `.TurnoverDrCr(…)`, `.BalanceAndTurnover(…)` | buxgalteriya registri (subconto bo'yicha ochilish) |
| `Chart.X` | hisoblar rejasi |
| `Dataset.X` | BI dataset (`docs/bi.md`): nusxa - jadval, jonli - uning so'rovi |
| `(so'rov) AS t` | ichki so'rov |
| `&Rows(item Catalog.Items, qty decimal(15,3)) AS r` | jadval parametri: qatorlarini skript yoki API beradi |

## Muhim texnik qarorlar

- **Decimal aniqligi (AGENTS.md qoida 1)**: literal — MATN; agregat va ifodalar hisoblash turi (`decimal(p,s)`) bilan belgilanadi.
  PostgreSQL — `NUMERIC`. SQLite — matnli decimal ustunlarda oddiy `SUM`/`*` float'ga aylanib qoladi, shuning uchun SQLite
  backend'i uchun aniq decimal funksiyalar ro'yxatdan o'tkazilgan (`storage/sqlite/decfuncs.go`); tez yo'llar
  (qoldiq/aylanma) mavjud butun-son usuli bilan qoladi.
- **Xatolar oldindan**: nom, tur, agregat qoidalari (GROUP BY'da bo'lmagan ustun) sxema bilan TEKSHIRILADI — bazaga borishdan oldin,
  aniq joy (`qator:ustun`) bilan.
- **SELECT faqat o'qiydi** (o'zgartirish - alohida `query/exec` yo'li, oxirgi bo'lim); natija qatorlari soni chegaralanadi; parametrlar SQL'ga matn bo'lib emas, bind bo'lib boradi.
- **Havola navigatsiyasi** `item.unit.title` — yashirin LEFT JOIN (1C nuqta bilan o'tish kabi).
- **TOTALS** — tekis natija ustida Go'da ierarxik jamlanma (SQL emas; OneBase/1C usuli), aniq decimal.

## Bosqichlar (hammasi qurilgan)

1. **Leksika + parser + AST + printer** (`query` paketi; sxemaga tegmaydi) — ROUND-TRIP testi, xato joylari.
2. **Resolver** (sxema bilan tekshiruv, turlar, havola navigatsiyasi, agregat qoidalari) + neytral `storage` daraxti.
3. **PostgreSQL va SQLite SQL generatorlari** (oddiy manbalar, JOIN, GROUP, UNION, ichki so'rovlar; aniq decimal).
4. **Virtual jadvallar** — mavjud generatorlarga ulash (jamlanmalar bilan).
5. **TOTALS**.
6. **API** (`POST /api/v1/query`, faqat o'qish, chegaralar) + hisobotda `query:` + Konfigurator konstruktori.
7. **Tengo `query` obyekti**, hujjatlar, AI uchun qo'llanma (`AGENTS.md`).

Ma'lumot: OneBase `internal/query/query.go` (4864 qator, rus tilida) — namuna; bizning tafovutlar: inglizcha sintaksis, neytral AST
(SQL'ni backend yasaydi), aniq decimal.

## Qamrovdan tashqari va keyinga qoldirilgan (2026-09-20, 1C va OneBase bilan solishtirilgan)

Ibrohim: SQL'da bor, lekin 1C'da yo'q narsalarni tilga kiritmaymiz. Tekshiruv (1C — xotiradan, OneBase — kodidan); INSERT/UPDATE/DELETE va
`OVER` keyinroq alohida qaror bilan qo'shildi, IRMOQ ustuni 2026-12-27 holati:

| Imkoniyat | 1C | OneBase | IRMOQ |
|---|---|---|---|
| INSERT/UPDATE/DELETE/DDL | yo'q (faqat vaqtinchalik jadvalga `ПОМЕСТИТЬ`) | yo'q | INSERT/UPDATE/DELETE - **bor** (2026-12-07, obyekt modeli orqali, faqat `Catalog`/`Document`); DDL - **yo'q** |
| `WITH` (CTE) | yo'q (`ПОМЕСТИТЬ` bilan) | yo'q | **yo'q** (ichki so'rov FROM'da yetarli) |
| `OVER` (oynali funksiyalar) | yo'q | foydalanuvchiga yo'q (faqat ichki SQL'da) | **bor** (0.30, "Oyna funksiyalari" bo'limi) |
| `INTERSECT`/`EXCEPT` | yo'q | yo'q | **yo'q** |
| Vergul bilan manbalar (`FROM a, b`), `CROSS JOIN` | vergul bor | `CROSS` kalit so'zi bor, testi yo'q | **yo'q** — aniq `JOIN … ON` |
| `FROM`siz SELECT | bor (`ВЫБРАТЬ 1`) | topilmadi | **yo'q** |
| `CAST` | bor: `ВЫРАЗИТЬ(x КАК Число(15,2))` | foydalanuvchiga yo'q (faqat ichki SQL'da) | **bor** (2026-09-24): `CAST(x AS decimal(15,2))` - faqat son ustida va faqat decimal'ga; siğmagan son - xato |
| Satr birlashtirish | `+` (`\|\|` yo'q) | `+`/ichki | `+` satrlarda (tur resolver'da aniqlanadi); `\|\|` **yo'q** |
| Funksiyalar | yopiq ro'yxat | yopiq ro'yxat (`ОКР`, `АБС`, `ЦЕЛ`, `Год`, `Месяц`, `ЕстьNULL`…); NOMA'LUM nom bazaga XOM ketadi (issue #39) | **yopiq ro'yxat**; noma'lum funksiya — resolver xatosi (bazaga xom hech narsa ketmaydi) |

## Ommaviy amallar: nega SQL emas (2026-09-20; 2026-12-07'da qurildi)

1C'da so'rov tilida INSERT/UPDATE/DELETE/DDL yo'qligi ko'p dasturchilarga kamchilik bo'lib ko'rinadi (ommaviy tuzatish sekin: har obyekt
o'qiladi-yoziladi; `INSERT … SELECT` yo'q; DDL yo'q; bazaga to'g'ridan-to'g'ri kirish yopiq). Sabab — barcha yozuv obyekt modeli orqali
o'tadi (hodisalar, huquqlar, jamlanmalar, versiya). IRMOQ'da ham xuddi shunday (append-only registr, jamlanma delta, versiya, raqam, qulf
tartibi), shuning uchun SELECT hech narsa yozmaydi. Ommaviy tuzatish ehtiyoji real — u SQL emas, alohida NAZORAT QILINADIGAN ommaviy amallar
(masalan katalog elementlari uchun `UPDATE … WHERE` neytral daraxti orqali: versiya+1, o'zgarish vaqti, o'chirish belgisi qoidalari;
registrga yozish faqat hujjat o'tkazish orqali) sifatida 2026-12-07'da qurildi - "INSERT / UPDATE / DELETE" bo'limi. DDL kerak emas: sxema YAML,
jadvallar undan yasaladi.

## Qabul qilingan tafsilotlar (Ibrohim "taklif qilinganicha" dedi, 2026-09-20)

- Til so'rov tilida qoladi (Ibrohimga yoqdi). "Tilga yozuvchi amallar kiritilmaydi" qarori 2026-12-07'da o'zgardi (oxirgi bo'lim).
- `deleted` ustuni SO'ROVDA KO'RINADI: standart bo'yicha o'chirishga belgilanganlar ham chiqadi (1C kabi), `WHERE NOT x.deleted` bilan yashiriladi.
- Balans virtual jadvalida resurs ustuni `<resurs>_balance`.
- Tizim maydonlari nomi bilan ochiq: hujjatda `id, number, posted, deleted, version, state, created_at, updated_at`; ma'lumotnomada
  `id, deleted, version, created_at, updated_at`; registrlarda `id, recorder_id, recorder_type, line_no, period, movement_kind, created_at`.
- Bo'lish `/`: natija HAR DOIM decimal, shkala = max(6, chap operand shkalasi) — aniq qoida (yaxlitlash: yarimdan yuqoriga).
- Sana literali yo'q (satr'ni vaqt bilan solishtirish TAQIQ): sana faqat `&Param` orqali (parametr turi ustundan aniqlanadi).
- Havola bo'ylab o'tish `JOIN … ON` shartining ichida qo'llanmaydi (aniq JOIN yoziladi) — yashirin JOIN tartibi buzilmasligi uchun.

## 3-bosqich QURILDI (2026-09-20): SQL generatorlar va bajarish

`storage.Engine.RunQuery(ctx, plan, args, opts)` — neytral reja -> backend SQL -> natija. Umumiy generator `storage/sqlgen`, dialektlar
`storage/postgres/query.go` va `storage/sqlite/query.go`. Aniq semantika (ikkala backend BIR XIL, `query/exec_test.go` qatorma-qator solishtiradi):

- **Decimal aniq.** PostgreSQL — NUMERIC. SQLite (matnli DECIMAL_TEXT): `irm_dec_add/sub/mul/div/neg/abs/round/fmt` (shopspring), agregatlar
  `irm_dec_sum_sN/avg_sN/min/max`, kollatsiya `IRM_DEC` (sonli tartib va tenglik: "10.5" = "10.50"; ORDER BY, `<`, `=`, IN, BETWEEN). Drayver
  (modernc.org/sqlite v1.46.1) Go funksiyalari/agregatlari/kollatsiyalarini ro'yxatdan o'tkazishga ruxsat beradi — TEKSHIRILDI. SQLite'da decimal
  literal MATN (`'12.50'`; ochiq `12.50` REAL bo'lib qolardi). float argument — XATO.
- **Butun son:** PostgreSQL bigint (to'lib ketsa xato); SQLite `irm_int_add/sub/mul/mod` (to'lib ketish va nolga bo'lish XATO, jim float emas).
- **Bo'lish:** natija decimal, shkala max(6, chap); yarimdan yuqoriga yaxlitlash (PostgreSQL `ROUND(a/b, s)` — bo'linma ≥16 raqamgacha hisoblanib keyin
  yaxlitlanadi, SQLite — bir bosqichda aniq; takrorlanuvchi kasrlarda farq chiqmasligi testlarda tasdiqlangan). Nolga bo'lish — ikkala backend'da xato.
- **Satrlar:** saralash/taqqoslash tartibi BINAR (Unicode kod nuqtalari): PostgreSQL `COLLATE "C"`, SQLite standart; alifbo tartibi (i18n collation)
  keyingi ish. Oyna `MIN/MAX`'i ham shu tartibda. LIKE registrga sezgir (SQLite `irm_like`), `\` — qochirish; namuna oxiridagi yakka `\` —
  oddiy belgi. `SUBSTRING(s, boş[, uzunlik])` — [boş, boş + uzunlik) o'rinlarining matn bilan kesishmasi (`SUBSTRING(s, -1, 3)` — birinchi
  belgi), manfiy uzunlik — bo'sh matn. LOWER/UPPER — Unicode (SQLite `irm_lower/irm_upper`). `+` satrlarda — `||`.
- **NULL tartibi:** ASC — NULL avval, DESC — NULL oxirida (aniq `NULLS FIRST/LAST`, ikkala backend).
- **Vaqt:** YEAR/MONTH/DAY — UTC bo'yicha; parametr `time.Time`/RFC3339 (SQLite'da qat'iy 9 xonali format).
- **Parametrlar:** SQL'ga bind (`$n::tur` / `?n`), turlari tekshiriladi (`sqlgen.BindArgs`): decimal faqat matn, float — rad; noma'lum/yetishmagan nom — xato.
  Decimal parametr turi qo'shni ustundan olinadi, lekin shkalasi QIYMATDAN kengayadi (`query.RunPlan`): `i.price * &R`, R = `"1.12345"` -> natija
  shkalasi 2 + 5 = 7, yaxlitlanmaydi. 38 raqamga sig'masa — parametr nomi va `CAST(&R AS decimal(p,s))` maslahati bilan XATO. Matn 80 belgidan,
  daraja (`1e..`) 40 dan oshsa — xato.
- **Röyxat parametri (O100, 2026-12-31):** `IN (&Ids)` va `NOT IN (&Ids)` da qiymat massiv bölişi mumkin (skriptda `{Ids: [a, b]}`, API'da JSON massiv),
  virtual jadval şartida ham: `Balance(&D, item IN (&Items))`. Boşqa qiymatlar bilan aralaşadi: `IN ('a', &Bitta, &Köp)`. Har element skalyar parametr
  kabi tekşiriladi, xatoda tartib raqami aytiladi. Böş massiv: `IN` - heç qaysi qator, `NOT IN` - hamma qator. Massivdagi `undefined`/`null` hisobga
  olinmaydi. Çegara 100 000 element; bazaga bitta bind ketadi (PostgreSQL `text[]`, SQLite `json_each`). `IN` dan boşqa joyda massiv - xato.
- **Jadval parametri (O101, 2026-12-31):** `FROM` va `JOIN` da `&Rows(ustun tur, ...)`. Skriptdagi yoki hujjatdagi qatorlar bazadagi jadval bilan bitta
  sörovda ulanadi (şu misol `docs/query_examples.md` da ham bor, test uni bajaradi):
  ```
  SELECT r.item, r.qty, b.quantity_balance AS bor
  FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS r
    LEFT JOIN Register.Stock.Balance(&D, item IN (SELECT x.item FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS x)) AS b ON b.item = r.item
  WHERE COALESCE(b.quantity_balance, 0) < r.qty
  ```
  - Turlar matnda yoziladi: `string`, `int`, `decimal(p,s)`, `bool`, `timestamp`, `uuid` yoki obyekt (`Catalog.X`, `Document.X`, `Chart.X`). Şuning uçun
    `irmoq check` sörovni qiymatlarsiz ham tekşiradi va `r.item.title` işlaydi. Bir sörovda takrorlansa, ustunlari bir xil yoziladi.
  - Qiymat - map'lar massivi (`[{item: ..., qty: "2"}]`, API'da JSON obyektlar), skriptda `value_table` ham. Eʼlon qilingan ustun HAR qatorda bölsin, qiymati
    böş bölsa ham (`undefined`, `null`): yöq kalit - xato, imlo xatosi jim `NULL` bölib ketmaydi. Ortiqça kalitlar eʼtiborsiz, yaʼni `{Rows: rows}` deb hujjat
    qatorlarini butunligiça beriş mumkin. Matndan boşqa turda `""` ham böş qiymat (formadagi töldirilmagan katak).
  - Kalit va ustun nomi katta-kiçik harfni ajratmaydi. API'da butun son JSON soni ham, matn ham bölişi mumkin, `decimal` - faqat matn (`"12.50"`).
  - Son ustun turiga aniq siğişi kerak, yaxlitlanmaydi: `"1.2345"` `decimal(15,3)` ga siğmaydi - xato. float rad etiladi.
  - Çegara 100 000 qator, bazaga bitta bind ketadi. Tartib kafolatlanmaydi: kerak bölsa tartib raqami ustunini bering va `ORDER BY` yozing.
  - Hisobot va dataset parametri jadval bölolmaydi: ularga qiymatni foydalanuvçi kiritadi.
- **GROUP BY / ORDER BY:** o'zgarmas qiymat (`GROUP BY 'Jami'`, `GROUP BY 3`, `ORDER BY 'x'`) sxema tekshiruvida rad etiladi; tartib raqami faqat
  ORDER BY'da. ORDER BY'dagi agregat faqat guruhlangan so'rovda. `SELECT DISTINCT` bilan ORDER BY'da faqat natijadagi ustun yoki ifoda.
- **Natija:** rejadagi turlarga (`sqlgen.Decode`): decimal — reja shkalasidagi matn (sig'masa XATO, jim yumaloqlash yo'q), vaqt — UTC.
- **Faqat o'qish:** PostgreSQL — READ ONLY tranzaksiya; SQLite — `PRAGMA query_only`. Natija chegarasi `QueryOptions.MaxRows` (standart 100 000, `ErrResultTooLarge`).
- Decimal DISTINCT SUM/AVG SQLite'da ham bor (shkala funksiya nomida).

## 4-bosqich QURILDI (2026-09-20): virtual jadvallar

```
Register.X.Balance(&AsOf [, shart])                  -> o'lchovlar + <resurs>_balance
Register.X.Turnover(&From, &To [, davr] [, shart])   -> [period,] o'lchovlar + <resurs>_receipt / _expense / _turnover
InfoRegister.X.SliceLast(&AsOf [, shart])            -> har o'lchov kaliti bo'yicha period <= AsOf bo'lgan eng so'nggi qator
```
- Sana argumenti: `&Param` (turi timestamp) yoki `NULL` (cheklovsiz); sana literali yo'q. Davr: day | week | month | quarter | year.
- Shart: faqat O'LCHOVLAR (SliceLast'da - hamma ustun) bo'yicha mantiqiy ifoda, parametr/literal bilan; agregat, havola bo'ylab o'tish YO'Q.
  Içki sörov bor (O101): `item IN (SELECT i.id FROM Catalog.Items AS i WHERE i.kind = &K)`; u registr ölçovlariga murojaat qila olmaydi.
- Şart qayerda yoziladi (O103): ölçov şartini qavs içida yozing, `Balance(&D, item = &I)`; `WHERE b.item = &I` ham şu natijani beradi, lekin sekinroq bölişi
  mumkin. `SliceLast` da ölçov bölmagan ustun (`price`, `period`) şarti WHERE'da boşqa maʼno beradi: avval har kalitning oxirgi yozuvi olinadi, keyin
  filtrlanadi. "Narxi 100 dan katta oxirgi yozuv" kerak bölsa, şartni qavs içida yozing. Sörov konsoli va konstruktor buni eslatadi (`query.Hints`).
- **Hisobot va dataset'da davr oxiri kirmaydi (O209).** Parametr nomi `&To`, `&DateTo`, `&End`, `&NextMonthStart` yoki `&PeriodEnd` bölsa, qiymati
  keyingi davrning boşi: `Turnover(&From, &To)`, `Balance(&To)` şu lahzaning özidagi harakatni olmaydi (`< &To`, `query.ExclusiveEnd`). Boşqa nomda
  (`&Now`, `&AsOf`), sörov konsolida va skriptdagi `query.run` da çegara kiradi.
- `Balance(&AsOf)` şu lahzadagi harakatlarni HAM oladi (`period <= AsOf`). 1C'dagi `Остатки(&Период)` ularni olmaydi: 1C'dan köçirilgan sörovda kun
  boşidagi qoldiq kerak bölsa, `&AsOf` ga şu lahzadan oldingi vaqtni bering yoki `BalanceAndTurnover(&From, &To)` dagi `_opening` ni oling.
- Balance jamlanma bilan (Engine'da `ConfigureTotals` yoqilgan bo'lsa): oldingi oylar `totals_*`dan + oy "dumi" harakatlardan; yoqilmagan Engine
  jamlanmani ishlatmaydi (eskirgan bo'lishi mumkin). Turnover harakatlardan (jamlanma sof ishorali — kirim/chiqimni ajratmaydi).
- SQL sqlgen'da (`storage/sqlgen/virtual.go`); sana QIYMATI SQL'ga tushadi (oy kaliti/oy boshi — qo'shimcha bind, `Query.Extra`); ishlatilmagan asosiy
  parametrlar joy belgilarini qayta raqamlash bilan tushiriladi (`Query.Used`).
- **Testlar** (`query/exec_virtual_test.go`): har backend IKKI Engine bilan (jamlanma yoqilgan/yoqilmagan) — 4 variant BIR XIL natija; natijalar mavjud
  `ListBalances` (7 xil lahza, jumladan nanosekund chegarasi va aynan harakat lahzasi), `ListRegisterTurnover` va `Engine.SliceLast` bilan mos.
- **Hali yo'q:** Turnover'da `recorder` darajasi, `SliceFirst`.

### 4b: buxgalteriya virtual jadvallari QURILDI (2026-09-20)

```
Ledger.X.Balance(&AsOf [, subconto...] [, shart])         -> account, [subconto...], <res>_debit, <res>_credit, <res>_balance
Ledger.X.Turnover(&From, &To [, subconto...] [, shart])   -> account, [subconto...], <res>_debit, <res>_credit, <res>_turnover
```
`subconto` — sanadan keyin oddiy identifikatorlar (masalan `Counterparties, Items`): har biri ustun bo'ladi (bitta ruxsat etilgan obyekt bo'lsa havola — `l.Counterparties.title`
ishlaydi); hisobda bu subconto yo'q bo'lsa qiymat NULL. `<res>_balance/_turnover` = debit − kredit. Shart: `account` va tanlangan subconto ustunlari bo'yicha, guruhlashdan
OLDIN. Jamlanma (`ltotals_*`) yoqilgan Engine'da Balance — oldingi oylar jamlanmadan + oy dumi provodkalardan. Mavjud `BatchGetLedgerBalances` va `ListLedgerTurnover`
bilan 4 variantda bir xil (`query/exec_ledger_test.go`).

### Korrespondensiya aylanmasi `Ledger.X.TurnoverDrCr` QURILDI (2026-12-07, 1C "ОборотыДтКт")

```
Ledger.X.TurnoverDrCr(&From, &To [, davr] [, subconto...] [, shart])
  -> [period,] debit_account, credit_account, [<Tur>_dt, <Tur>_ct ...], <res>_turnover
```
Har provodka BIR marta sanaladi (yarimlarga yoyilmaydi) — debet hisob x kredit hisob kesimida yig'indi. Davr — `day|week|month|quarter|year`
(registr aylanmasi bilan bir xil kalit). Subconto turi ikki tomonda alohida ustun beradi (`Counterparties_dt`, `Counterparties_ct`; tomonda bu tur
bo'lmasa NULL). Shart: `debit_account`, `credit_account` va subconto ustunlari bo'yicha, guruhlashdan OLDIN. Jamlanma (`ltotals_*`) ishlatilmaydi —
u hisob bo'yicha yarimlarni saqlaydi, korrespondensiyani emas, shuning uchun bu jadval doim provodkalardan o'qiydi (indeks `period` bo'yicha).
Moslik testi (`query/exec_ledger_drcr_test.go`, 4 variant): debet hisob bo'yicha yig'indi = `Turnover`ning `<res>_debit`i, kredit bo'yicha — `_credit`.

### Buxgalteriya qoldiq va aylanmalari `Ledger.X.BalanceAndTurnover` QURILDI (2026-12-15, 1C "ОстаткиИОбороты")

```
Ledger.X.BalanceAndTurnover(&From, &To [, subconto...] [, shart])
  -> account, [<Tur> ...], <res>_opening, <res>_opening_dt, <res>_opening_ct, <res>_debit, <res>_credit,
     <res>_closing, <res>_closing_dt, <res>_closing_ct
```
Aylanma-saldo vedomosti uchun bitta jadval. `opening` — `From`dan OLDINGI provodkalar sof qoldig'i (debet − kredit), `debit`/`credit` — [From, To]
aylanmasi, `closing = opening + debit − credit`. `_dt`/`_ct` — sof qoldiq natija qatori kesimida yoyilgan: musbat bo'lsa debetda, manfiy bo'lsa kreditda
(musbat qiymat bilan); subconto berilsa — har subconto qiymati bo'yicha (1C "развернутый остаток"). `From` NULL — boshlang'ich qoldiq nol, `To` NULL —
oxirigacha. Davr bo'yicha bo'lish (`month`) bu jadvalda YO'Q. Jamlanma (`ltotals_*`) yoqilgan bo'lsa boshlang'ich qoldiq oy jamlanmasi + oy dumidan.
Moslik testi (`query/exec_ledger_bt_test.go`, 4 variant): `closing` = `Balance(&To)`, `debit`/`credit` = `Turnover(&From, &To)`.

### Havola parametri (2026-12-15)

Parametr havola ustuni bilan solishtirilsa (`s.customer = &C`, `Counterparties = &C` virtual jadval shartida, `IN (&A, &B)`) rejada nishon obyekti
saqlanadi (`storage.PlanParam.Ref`). `query:` hisobotida bunday parametr havola maydoni bo'ladi — hisobot formasida ro'yxatdan tanlanadi. Parametr turli
obyektlarga havola bilan solishtirilsa `Ref` bo'sh (oddiy uuid). Test: `query/param_ref_test.go`.

## 5-bosqich QURILDI (2026-09-20): TOTALS

`… TOTALS SUM(qty) AS total, COUNT(*) AS n BY OVERALL, item, warehouse` — 1C `ИТОГИ`. SQL'ga TA'SIR QILMAYDI: natija olingandan keyin Go'da (`query.BuildTotals`, aniq decimal —
shopspring) ierarxik daraxt: OVERALL (ildiz) -> item -> warehouse -> batafsil qatorlar. Agregat argumenti va BY elementlari — SELECT ro'yxatidagi NATIJA USTUNLARI nomlari;
agregatlar SUM/AVG/MIN/MAX/COUNT([DISTINCT])/COUNT(*), NULL e'tiborga olinmaydi (AVG maxraji — NULL'siz qiymatlar soni), bo'sh to'plam — NULL (COUNT — 0); turlar SQL
agregat qoidasi bilan bir xil (SUM decimal(p+10,s), AVG shkala max(6,s)). Guruhlar birinchi uchrash tartibida (ORDER BY saqlanadi). OVERALL so'ralmasa ildiz konteyner.
`query.Run(ctx, eng, reg, src, args, opts)` — Prepare + RunQuery + TOTALS (API va Tengo shu funksiyadan). Testlar: `query/totals_test.go` (0.1+0.2=0.30 aniq, NULL guruhi, xatolar,
ikkala backend'da bir xil daraxt).

### TOTALS ... BY ustun HIERARCHY (0.42, 2026-12-16)

1C `ИТОГИ ... ПО Счет ИЕРАРХИЯ`. Ustun hisoblar rejasiga yoki `hierarchical: true` ma'lumotnomaga havola bo'lişi şart (aks holda
yuklaşda xato). Har qator uçun elementning ota zanjiri (eng yuqorisidan) alohida guruh tugunlari bo'ladi (`group: true`), jamlanma -
şu guruhdagi qatorlar yig'indisi. Daraja oxirgisi bo'lsa elementning özi tugun emas: qatori eng yaqin ota guruh ostida turadi.
Ota zanjiri yordamçi so'rov bilan bir marta o'qiladi (`id, parent_id` / `id, parent`). `HIERARCHY` - kontekstli so'z (zaxiralanmagan).
Hisobotda (`query:`) TOTALS daraxti asosiy jadval içida çiziladi: guruh qatorlari qalin, OVERALL - pastda "Итого"; nol jamlanma -
bo'ş katak. Ustun nomlari "Guruh, qism" ko'rinişida va yonma-yon guruhi bir xil bo'lsa sarlavha ikki qavatli bo'ladi.

```
SELECT b.account AS account, b.amount_debit AS debit, b.amount_credit AS credit
FROM Ledger.Journal.BalanceAndTurnover(&From, &To) AS b ORDER BY b.account.code
TOTALS SUM(debit), SUM(credit) BY OVERALL, account HIERARCHY
```

## 6-bosqich QURILDI (2026-09-20): API va so'rov konsoli

`POST /api/v1/query` `{"query": "...", "params": {...}, "max_rows": N}` -> `{columns: [{name, type}], rows: [[...]], totals?}`. Faqat o'qish (PostgreSQL READ ONLY, SQLite
`query_only`), 30 soniya, `max_rows` <= 100000. Parametrlar: decimal — MATN (float rad), sana — RFC3339 matn, uuid — matn, butun — son. Xatolar: sintaksis/sxema — 400 `query_error`
(matnda `so'rov qator:ustun`), natija chegarasi — 413 `result_too_large`. UI: menyuda "Консоль запросов" (`#/query`, Ctrl+Enter), natija jadvali (decimal tilga qarab formatlanadi),
TOTALS daraxti, xato matni joyi bilan. Testlar: `api/query_lang_test.go` (ikkala backend).

## 6-bosqich (davomi) QURILDI (2026-09-23): hisobot manbasi `query:`

`kind: report` YAML'ida `source:` o'rniga `query:` — so'rov tili matni. Ustunlar, guruhlash, jami va tartib matnning O'ZIDA (SELECT / GROUP BY / TOTALS /
ORDER BY), shuning uchun YAML'dagi `columns`/`group_by`/`totals`/`sort`/`period`/`balances`/`fill_gaps` bunday hisobotda TAQIQLANADI (ikki joyda ikki xil
guruhlash — chalkashlik); `format:` (shartli formatlash) va `chart:` qoladi va so'rov ustunlariga qarab tekshiriladi. Filtr formasi — so'rovning
`&Parametr`lari (`GET /api/v1/reports/{name}?From=...`): har biri MAJBURIY (berilmasa aniq xato), decimal — matn.

**Yuklash tartibi.** So'rov matni sxemaning FINALIZE'dan keyingi lookup map'lariga tayanadi va `query` paketini talab qiladi, `metadata` esa uni import
qila olmaydi (aylanma bog'liqlik). Shuning uchun: `metadata.ReportQueryFields` hook'i (query/report.go, `init()`) + loader'ning 4-bosqichi
(`resolveQueryReports`) — natija ustunlari hisobot maydonlariga aylanadi, xato bo'lsa sxema YUKLANMAYDI (fail-fast, joyi bilan). Sxemani yuklaydigan
dastur `query` paketini import qilishi shart (`api` qiladi; `cmd/irmoq-build`, `cmd/irmoqdemo` — blank import), aks holda aniq xato.

Javob manbali hisobot bilan bir xil (`columns`, `rows`, `chart`), TOTALS bo'lsa qo'shimcha `query_totals` daraxti. Undagi `totals_fields` (0.67) - har
jamlanma turadigan ustun va uning turi: avval öz nomidagi ustun (`SUM(qty) AS qty`), bölmasa u hisoblangan ustun, u band yoki guruh ustuni bölsa, yoxud
`COUNT(*)` bölsa - jadval oxiridagi öz ustuni; `totals_levels` - BY darajalari; `totals_groups` - şu darajalarning maydonlari (ustuni yaşirilgan bölsa ham guruh
nomini çiqariş uçun). Ekran, CSV va Excel bir xil çizadi. UI: parametrlar to'ldirilmaguncha
so'rov ishga tushmaydi; TOTALS daraxti jadval ostida (detal qatorlarsiz). Demo: `cmd/irmoqdemo/schema/reports/sales_by_customer.yaml` — hujjat qatoridan
sarlavhaga, undan xaridorga havola bo'yicha o'tish, hisoblangan `SUM(quantity * price)` va OVERALL jami.

**Konfigurator.** Hisobot konstruktorida manba tanlagichida `(query)` varianti: manba ustunlari o'rniga so'rov matni maydoni, format/diagramma qoidalarida
ustun saqlanmagan so'rovdan olingan röyxatdan tanlanadi (O120, `POST /configurator/reports/{nom}/preview`). Shu bilan birga tuzatildi: konstruktor faylni to'liq qayta
yozgani uchun hisobotning `synonyms:` bo'limini JIMGINA o'chirib yuborardi — endi saqlab qoladi. O121'dan (2027-01-01) hisobot nomi, ustun va parametr
nomlari shu yerda tillar bo'yicha yoziladi; so'rovli hisobotda ustunlar tarkibi va tartibi so'rovning o'zida qoladi. O123'dan (2027-01-01) `drill:`
va diagramma qatorlari (`series`, `stacked`, `y_label`) ham shu yerda tanlanadi.

**Ustun sarlavhalari (2026-09-24).** So'rov ustuni `AS` nomi bilan keladi va hech qanday maydon sinonimini meros olmaydi, shuning uchun hisobot YAML'ida
`column_synonyms: {<ustun>: {ru: ..., uz-Latn: ...}}` — kalitlar hisobot ustunlari ekani tekshiriladi (`query:` hisobotida finalize'dan keyin), UI esa
odatdagi `lbl()` orqali ko'rsatadi. Manbali hisobotda ham ishlaydi: berilgan tillar maydon sinonimi ustiga qöyiladi, qolgan tillarda maydonning o'z nomi
turadi (`param_synonyms` ham shunday).

**Parametr nomlari (2026-12-16, 0.41.0).** `param_synonyms: {<Parametr>: {ru: ..., uz-Cyrl: ...}}` — `&Parametr`ning filtr formasidagi nomi
(aks holda identifikator, masalan `Counterparty`, ko'rinadi). Faqat `query:` hisobotida; kalit so'rovda ishlatilgan parametr bo'lishi shart,
noma'lum kalit yuklashda rad etiladi. O'rnatilgan sana parametrlari (`From`, `To`, `Now`...) nomni o'zi oladi.

**Konfiguratorda so'rov muharriri (2026-09-24):** oddiy matn maydoni o'rniga Monaco — `irmoq-query` Monarch tokenizeri (kalit so'zlar, agregatlar va virtual
jadval metodlari, `&Parametr`, `'matn'`, `--` izoh). Monaco yuklanmasa (internet yo'q) — matn maydoniga qaytadi. Muharrir host elementi bir marta
yaratilib, har chizishda qayta biriktiriladi (kursor yo'qolmasligi uchun).

**Saqlangan so'rov = hisobot (2026-09-24).** Alohida "saqlangan so'rovlar" ombori ATAYLAB qurilmadi: konsolda "Hisobot sifatida saqlash" tugmasi so'rovni
`reports/<Nom>.yaml` (`kind: report`, `query:`) qilib yozadi, so'ng sxemani issiq qayta yuklab, yangi hisobot sahifasini ochadi — ya'ni saqlangan so'rov
darhol menyuda, filtri, CSV'si, diagrammasi va chop etishi bilan to'liq hisobot bo'ladi. Tugma faqat sxema papkasi diskda bo'lsa ko'rinadi
(`/api/v1/metadata` -> `"configurator": true`); standalone .exe'da yo'q.

**Konsolda Monaco YO'Q — ataylab:** runtime UI (`api/ui/index.html`) 100% offline bo'lishi kerak (2026-09-14 qarori), Monaco esa faqat Konfiguratorda (dasturning ~1,2 MB qismi) —
shuning uchun u FAQAT Konfigurator sahifasida ishlatiladi, konsolda oddiy matn maydoni qoladi.

Konsolda natijani **CSV** qilib yuklash bor (2026-09-24, brauzer tomonida): decimal — serverdan kelgan ANIQ matn (formatlanmaydi), NULL — bo'sh katak,
ajratgich `;` va UTF-8 BOM (Excel uchun).

Konsolda **so'rov tarixi** ham bor (2026-09-26): muvaffaqiyatli bajarilgan oxirgi 20 ta so'rov (matn + parametrlar) FAQAT shu brauzerda
(`localStorage`) saqlanadi, serverga hech narsa yozilmaydi; tanlansa maydonlarga qo'yiladi (darhol bajarilmaydi — avval ko'rib chiqiladi).

**Hali yo'q:** konsolda avtoto'ldirish (Monaco faqat Konfiguratorda — offline qoidasi).

## 7-bosqich QURILDI (2026-09-23): skriptda `query` obyekti

Tengo skriptida (hujjat o'tkazish, `posting`):

```
rows := query.run("SELECT i.price AS price FROM Catalog.Items AS i WHERE i.id = &Id", {Id: row.item})
if len(rows) != 1 { reject("tovar topilmadi") }
summa := (decimal(row.quantity) * rows[0].price).round(2)
```

`query.run(src[, args])` — YAGONA metod. Natija: qatorlar massivi (o'zgarmas), har qator ustun nomi bilan indekslanadi; decimal ustun `Decimal` bo'lib
keladi (tabiiy operatorlar), butun — int, mantiqiy — bool, vaqt — RFC3339 MATN (UTC, UI konvensiyasi), NULL — `undefined`. Parametrlar: decimal — matn
yoki `decimal(...)` (float rad etiladi, AGENTS.md qoida 1), massiv - `IN (&Ids)` uçun, map'lar massivi yoki `value_table` -
`FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS r` uçun. Tsikl içida har qatorga sörov yubormang: ID'larni yoki qatorlarni bitta sörovga bering.

**Qatlam saqlandi:** `businesslogic` na `storage`ni, na `query`ni import qiladi — `ScriptContext.Query` callback'i (`businesslogic.QueryRunner`),
`BalanceReader` bilan bir xil naqsh; haqiqiy so'rovni `posting` ulaydi (`posting/query.go`, `scriptQueryMaxRows = 10000` — oshsa aniq xato).

**ATAYLAB cheklov:** so'rov TRANZAKSIYADAN OLDIN bajariladi va kalitlari QULFLANMAYDI — natija "suratga olingan holat". Qoldiq nazorati uchun
`balances.<Registr>.get(...)` (u qulfdan keyin qayta o'qiladi — Smart Retry), `query.run` emas. `query.run` faqat SELECT bajaradi, shuning uchun skript so'rov orqali
hech narsa o'zgartira olmaydi. Istisno - davr yopuvçi hujjat (`closes_period`): u öqigandan keyin davrdagi hujjatlar,
davriy maʼlumot registriga qölda yozilgan qatorlar yoki mapping natijasi özgarsa,
skript yangi maʼlumot bilan qaytadan işlaydi (`posting/closecheck.go`). Bunday hujjatda `period` va `header.date` - yopiladigan
kunning oxiri: `WHERE m.period <= &To`, `{To: period}` keçqurungi hujjatlarni ham oladi.

Testlar: `businesslogic/query_test.go` (turlar, parametrlar, xatolar — soxta runner bilan), `posting/query_script_test.go` (haqiqiy SQLite: skript
narxni so'rov bilan oladi, harakat summasi 3 × 12.50 = 37.50; topilmagan tovarda `reject`). Hujjatlar: `AGENTS.md` 14-qoida,
`cmd/irmoqdemo/schema/AGENTS.md` 6-band.

`based_on` (kirish asosida to'ldirish) skriptlarida ham `query.run` ishlaydi (`api/basedon.go`).

**Qator çeklovi (2026-12-27).** Ötkazişdan boşqa hamma skriptda `query.*` foydalanuvçining `row_access` doirasida
öqiydi (`query.RunScoped`, `query/scope.go`): şart rejaning HAR manbasiga qöyiladi - `FROM`, `JOIN`, havola böyiça
yaşirin JOIN, içki sörov, tabel qismi, virtual jadvallar, `Dataset.X`. Ruxsat etilmagan qatorga havola `NULL` böladi.
`query.privileged.run/get/rows/find/title/slice_last/account` - şu metodlarning çeklovsiz varianti; `query.account`
ikkalasida bir xil (faqat hisob ID'si qaytadi). Ötkaziş skripti, `post_external`, reglament işlari va kiriş yoqilmagan
baza çeklovsiz öqiydi. Rolda faqat `write` bölsa, skript öşa yoziladigan qatorlarni köradi. Qoldiq va aylanma jadvalida subkonto böyiça çeklov bölsa,
şu subkonto turi sörovda qatnaşişi kerak, aks holda sörov xato bilan töxtaydi.

**Hali yo'q:** so'rov natijasini qulflash.

## `Register.X.BalanceAndTurnover(&From, &To[, shart])` QURILDI (2026-09-24)

1C'dagi `ОстаткиИОбороты` tengdoshi: bitta so'rovda har o'lchov kaliti uchun `<res>_opening`, `<res>_receipt`, `<res>_expense`, `<res>_closing`.
Ta'rif MAVJUD generator (`ListRegisterTurnover`) bilan AYNAN bir xil: boshlang'ich = `From`gacha bo'lgan ishorali yig'indi (jamlanma yoqilgan bo'lsa
oldingi oylar `totals_*`dan + oy boshidan `From`gacha "dum" harakatlardan), kirim/chiqim — har doim harakatlardan, oxirgi = boshlang'ich + kirim − chiqim.
`From` berilmasa boshlang'ich nol, `To` berilmasa yuqori chegara yo'q; shart (o'lchovlar bo'yicha) `Balance`/`Turnover` bilan bir xil ishlaydi.

Test: `query/exec_virtual_test.go` `TestExec_VirtualTables_BalanceAndTurnover` — uch xil davr oralig'i x 4 backend varianti (SQLite/PostgreSQL x jamlanma
bor/yo'q) natijasi `ListRegisterTurnover` bilan solishtiriladi; `NULL, NULL` holatida oxirgi qoldiq `ListBalances` bilan mos.

### Davr bo'yicha bo'lish (2026-09-26)

`Register.X.BalanceAndTurnover(&From, &To, month[, shart])` — uchinchi argument sifatida davr (`day | week | month | quarter | year`): natijaga `period`
ustuni qo'shiladi va har (davr, o'lchovlar) uchun alohida qator chiqadi. Boshlang'ich qoldiq — OYNA funksiyasi: shu kalit bo'yicha oldingi davrlarning
(va `From`dan oldingi "urug'" qatorning) sof aylanmasi yig'indisi; ta'rif `ListRegisterPeriodTurnover(WithBalances: true)` bilan AYNAN bir xil
(test 4 daraja x 3 davr oralig'i x 4 backend variantida solishtiradi).

**SQLite'da aniqlik qanday saqlanadi:** maxsus decimal agregati (`irm_dec_sum_sN`) OYNA funksiyasi sifatida ishlamaydi (SQLite `xInverse` talab qiladi),
shuning uchun dialektga `ToExact`/`FromExact` qo'shildi: qiymat kanonik matndan SHKALALANGAN BUTUN SONGA o'tkaziladi (`irm_dec_to_int`, int64'ga siğmasa xato),
yig'indi va oyna o'rnatilgan `SUM` bilan hisoblanadi, natija `irm_dec_from_int(x, scale)` bilan qaytariladi — bu `storage/sqlite/period_turnover.go`dagi
usulning o'zi. PostgreSQL'da ikkala metod ham deyarli identity (`numeric`). To'lib ketish SQLite'da XATO beradi (jim noto'g'ri natija emas).

**Hali yo'q:** harakatsiz davrlarni to'ldirish (1C `МетодДополнения` — hisobot yo'lida bor: `fill_gaps`).

## Muharrirda avtoto'ldirish (2026-09-24)

`GET /api/v1/query/schema` — so'rov tili manbalari (`Catalog.Items`, `Document.Sale.rows`, `Register.Stock` …), har birining ustunlari (tur va havola
bilan), virtual jadvallari (`Balance`, `Turnover`, `TurnoverDrCr`, `BalanceAndTurnover`, `SliceLast`), funksiyalar va kalit so'zlar. Manba — `query.Schema()`
(`query/schema_info.go`), ya'ni resolver KO'RADIGAN haqiqiy jadval tavsiflari: takliflar til bilan hech qachon ajralib ketmaydi (test har e'lon
qilingan manbani `Prepare` bilan sinab ko'radi).

Konfiguratordagi Monaco muharriri shu ro'yxatdan foydalanadi: `FROM`/`JOIN` dan keyin — manbalar (virtual jadvallar tayyor argumentlari bilan),
`taxallus.` dan keyin — o'sha manbaning ustunlari, `taxallus.havola.` — havola qilingan obyektning ustunlari (ko'p pog'onali), qolgan joyda — kalit
so'zlar va funksiyalar. Taxalluslar matndan oddiy regexp bilan olinadi (parser emas — noto'g'ri holatda faqat taklif kamayadi).

## Sana arifmetikasi va matn funksiyalari (2026-12-07)

| Funksiya | Maʼnosi |
|---|---|
| `BEGINOFPERIOD(t, 'month')` | davr boşi; birliklar `minute, hour, day, week` (duşanba), `month, quarter, halfyear, year` |
| `ENDOFPERIOD(t, 'month')` | davr oxiri - keyingi davr boşi minus 1 soniya (`23:59:59`) |
| `DATEADD(t, 'month', n)` | `second ... year`; oy qöşişda oy oxiriga qisiladi (31-yanvar + 1 oy = 28/29-fevral), `n` manfiy bölişi mumkin |
| `DATEDIFF(a, b, 'day')` | `b - a`; `second/minute/hour` - töliq birliklar, `day/week/month/quarter/year` - kalendar çegaralari böyiça |
| `REPLACE(s, a, b)` | matnda almaştiriş (registrga sezgir) |
| `STRPOS(s, sub)` | qism-matn örni (1 dan; topilmasa 0) |

Birlik - faqat matn literali (`'month'`), parametr emas: SQL sxema bosqiçida tekşiriladi. Hisob UTC "devor soati"da. Semantika bitta joyda -
`storage/datefn.go`: SQLite uni Go funksiyalari (`irm_ts_*`) orqali çaqiradi, PostgreSQL esa SQL bilan aynan şu natijani beradi.
Test: `query/exec_datefn_test.go` - 8 ta çegaraviy sana (oy oxiri, kabisa yili, yil almaşuvi) x barça birliklar x musbat va manfiy son,
har backend natijasi Go natijasi bilan soliştiriladi.

## Oyna funksiyalari (0.30, 2026-12-08)

```sql
SELECT e.supplier, SUM(e.amount) AS total,
       SUM(SUM(e.amount)) OVER (ORDER BY SUM(e.amount) DESC) / SUM(SUM(e.amount)) OVER () AS share_cum,  -- ABC
       ROW_NUMBER() OVER (ORDER BY SUM(e.amount) DESC) AS place
FROM Document.Expense AS e GROUP BY e.supplier
```

| Funksiya | Maʼnosi |
|---|---|
| `SUM`, `COUNT`, `MIN`, `MAX`, `AVG` `(x) OVER (...)` | yiğma jami, bölak böyiça jami, ulush; `COUNT(*) OVER ()` |
| `ROW_NUMBER()`, `RANK()`, `DENSE_RANK()` `OVER (... ORDER BY ...)` | tartib raqami, örin (teng qiymatlar bir xil örin) |
| `LAG(x[, n[, standart]])`, `LEAD(...)` `OVER (... ORDER BY ...)` | oldingi / keyingi qator qiymati (MRR harakati, ötgan oy bilan farq) |

Qoidalar: oyna faqat SELECT röyxatida (WHERE, HAVING, GROUP BY, ON va ORDER BY ifodasida - yöq: oynani AS bilan nomlab, ORDER BY'da
şu nomni yozing; filtr uçun - içki sörov). Ichma-ich oyna va agregat içida oyna rad etiladi; oddiy funksiya (`LOWER ... OVER`) va
`DISTINCT` - rad. Tartiblovçi funksiyalarga (`ROW_NUMBER`, `RANK`, `DENSE_RANK`, `LAG`, `LEAD`) `ORDER BY` majburiy - usiz natija
bazaga boğliq bölardi. Freym standart: `ORDER BY` bölsa - boşidan joriy qator va unga teng qatorlargaça, bölmasa - butun bölak
(PostgreSQL va SQLite'da bir xil). Guruhlangan sörovda oyna guruhlaşdan keyin hisoblanadi: `SUM(SUM(x)) OVER ()` - guruh ulushi.
`OVER` va `PARTITION` zaxiralangan söz emas.

Decimal aniq: SQLite'da yiğindi, MIN/MAX shkalalangan butun songa ötkazib hisoblanadi (`ToExact/FromExact`), `AVG` =
`SUM / NULLIF(COUNT, 0)` odatdagi bölişi bilan; bölak va tartib - kanonik shaklda (`10.5` va `10.50` bitta bölak). SQLite'da
butun son 64 bitli: nuqtasiz yozuvi 18 raqamdan uzun qiymat yoki yiğindi siğmasa - XATO (PostgreSQL'da bunday çeklov yöq). Test:
`query/exec_window_test.go` - ikkala backend natijasi qatorma-qator bir xil va qölda hisoblangan qiymatga teng.

## INSERT / UPDATE / DELETE (2026-12-07)

Ommaviy özgartiriş - SQL emas, obyekt modeli orqali: `POST /api/v1/query/exec {query, params, dry_run}`
(`query/dml.go` - `PrepareDML`, `api/query_dml.go`). `POST /api/v1/query` DML'ni bajarmaydi (400, maslahat bilan).

```sql
UPDATE Catalog.Items AS i SET price = ROUND(i.price * 1.1, 2) WHERE i.unit = &U
INSERT INTO Catalog.Units (title) VALUES ('kg'), (&T)
INSERT INTO Catalog.Units (title) SELECT i.title FROM Catalog.Items AS i WHERE i.price > 300
DELETE FROM Document.Sale AS s WHERE s.posted = FALSE AND s.date < &D
```

| Qoida | Nima uçun |
|---|---|
| Nişon - faqat `Catalog.X` va `Document.X` (INSERT - faqat maʼlumotnoma) | registr, buxgalteriya va hisob-kitob yozuvlari faqat hujjat ötkazişidan |
| Har yozuv oddiy yöldan: turlar, `required_when`, ierarxiya, `before_write`, hujjatda formula | qölda saqlaş bilan bir xil natija |
| Hammasi BITTA tranzaksiyada, versiya tekşiruvi bilan | bitta xato - hiç narsa özgarmaydi; boşqa foydalanuvçi özgartirgan yozuv - xato |
| DELETE - öçiriş belgisi (`deleted = true`); `before_delete` skripti har yozuvda işlaydi | havolalar buzilmaydi, belgi qaytariladi; bitta yozuv rad etilsa hiç narsa özgarmaydi |
| Ötkazilgan hujjat - rad (409) | avval ötkazişdan çiqariş, yoki `WHERE ... posted = FALSE` |
| Hujjatga: qayta ötkaziş ketayotganda 409 `repost_running`, ötkazilgani tahrirlanayotganda 409 `document_busy` (0.62) | hujjat şu lahzada faqat vaqtinça qoralama |
| Tizim ustunlari (`id`, `version`, `posted`, `number`, `date`, ...) - SET qilinmaydi | ular platforma tomonidan yuritiladi |
| Decimal maydonga butun ifoda ham mumkin (`SET price = 0`) | aniq matn sifatida yoziladi |
| Hisoblangan son maydon aniqligidan oşsa - xato | jim yaxlitlanmaydi; soʼrovda `ROUND(..., n)` |
| `SET maydon = &P` - &P turi maydon turidan olinadi | |
| Bitta bajarişda 10 000 yozuvgaça | katta özgartiriş WHERE bilan bölaklanadi |
| Ruxsat: konsol (`system: [query]`) VA nişonga yoziş; qator çeklovi yoki yaşirin maydoni bor foydalanuvçiga berilmaydi | |

Har yozuv tarixga (`irmoq_events`, izoh `query`), `history: true` bölsa versiyalarga, almaşuv jurnaliga yoziladi; jonli roʼyxatlar
yangilanadi. Konsol avval `dry_run` bilan nima özgarişini (soni va 20 ta namuna) körsatadi, tasdiqdan keyin bajaradi.
Testlar: `query/dml_test.go`, `api/query_dml_test.go` (ikkala backend, ruxsatlar).
