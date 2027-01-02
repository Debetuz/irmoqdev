# IRMOQ - qarorlar tarixi

> Bu fayl 2026-12-22 gaça `CLAUDE.md` edi va har sessiyada töliq yuklanardi; endi faqat kerak bölganda öqiladi.
> Matn özgartirilmagan: yozuvlar yozilgan kunidagi holatni körsatadi, eskilarini keyingilari bekor qilgan
> bölişi mumkin (bir mavzuda eng yangisi amal qiladi). Kod va hujjatlardagi "CLAUDE.md, «bölim nomi»" havolalari
> şu yerdagi bölimlarni bildiradi.
>
> Qidiriş: `grep -n '^## ' docs/qarorlar_tarixi.md`, keyin faqat kerakli bölimni öqing.
> Yangi qaror fayl OXIRIGA `## <mavzu> (YYYY-AA-KK)` bölimi bölib qöşiladi.

**2026-09-05'dan boshlab: `AGENTS.md` (repozitoriy ildizida) — ASOSIY,
ko'p-vositali (Cursor, Antigravity/Gemini CLI, Codex, Copilot, va h.k.)
ko'rsatma fayli.** U qisqa va inglizcha (chunki GitHub'dagi har qanday
til/vosita uchun universal bo'lishi kerak). Shu fayl (CLAUDE.md) — Claude
Code/Cowork uchun ko'zda tutilgan, TO'LIQ, sanalangan qaror tarixi va
"nega" izohlari — AGENTS.md'dagi qoidalarning HAMMASI shu yerda ham bor
(ko'proq tafsilot bilan), shuning uchun ikkalasi ham bir-biriga zid emas,
faqat batafsillik darajasi farq qiladi. Yangi qoida qo'shilsa — ikkalasiga
ham (mos darajada) yoziladi.

Bu fayl har safar shu papkada ishlash boshlanganda avtomatik o'qiladi
(Claude Code / Agent SDK konvensiyasi). Maqsad — Master Decision Log'dagi
muzlatilgan qarorlarni va arxitektura intizomini SUHBAT TARIXIGA emas,
REPOZITORIYGA bog'lab qo'yish, shunda keyingi har qanday sessiya (shu jumladan
xotirasiz yangi Claude sessiyasi) buni qayta kashf qilishga majbur bo'lmaydi.

## Loyiha nima

IRMOQ — Go + Tengo + PostgreSQL/SQLite platformasi, 1C:Enterprise'ning
30 yillik biznes mantig'ini (Metadata, Итоги/Totals, Кетма-кетлик/Sequence,
Проведение/Posting, dependency trees) AI agent qatlami bilan qayta quradi.

**Hozirgi holat (2026-10-01):** IRMOQ ishlaydigan mahsulot. Bu bo'lim 2026-09-05'da
"kutubxonalar xolos, server/UI yo'q" deb yozilgan edi — bu ENDI ESKIRGAN; quyidagi
bo'limlar (Bosqich A–F va undan keyingilar) tarixni beradi. Qisqa xulosa: metadata
(13 `kind:`), storage (PostgreSQL + SQLite; 7 ta `kind:`ga jadval bor), businesslogic/
posting/document (Tengo, proводка, Unpost), so'rov tili (`query/`), HTTP/JSON API +
o'rnatilgan veb-UI, Konfigurator, Launcher, `irmoq-build` (sxema -> bitta .exe, ixtiyoriy
native oyna), i18n (ru/uz-Latn/uz-Cyrl/en + til paketlari). **Hali yo'q:** 6 ta `kind:`ning
storage/API qatlami (ПВХ, processor, task, hisob-kitob, mapping runtime), uzluksiz
(gapless) raqamlash, rollar/ruxsatlar (RBAC/RLS), audit izi. To'liq, joriy reja: `ROADMAP.md`.

## Asosiy falsafa — BUZILMAYDIGAN qoida

**Mamlakat/biznesga xos qoida HECH QACHON Go tipida qotirilmaydi.** Har doim:
mamlakat/soha o'ziga xosligi = YAML (sxema) + Tengo (mantiq) = MA'LUMOT, kod
emas. `metadata` qatlami faqat "nima yozish kerak"ni biladi, `storage` faqat
"qanday yozish kerak"ni. Buxgalteriya hisob rejasi, subconto, hisob-kitob
turlari, valyuta — bularning hech biri Go structida qotirilmaydi, hammasi
foydalanuvchi YAML fayllarida e'lon qilinadi.

Bu qoida 2026-08-21'dagi xalqaro (nafaqat MDH — Turkiya, Saudiya, AQSH,
Yaponiya, Germaniya) SMB tahlilida qayta tasdiqlandi: yadroni QAYTA QURISH
shart emas, chunki u boshidanoq hech qanday mamlakat mantig'ini bilmaydi.

## Qatlamlar

```
Business Logic ──▶ Metadata Engine ("nima yozish kerak") ──▶ StorageEngine ("qanday yozish kerak")
                         (metadata/)                              (storage/, storage/postgres/)
```

Bog'lanish — neytral `storage.Record`/`Query` structlari va neytral xato
tiplari orqali (`storage.ErrDuplicate`, `ErrNotFound`, `ErrStaleState`,
`ErrInsufficientStock`, `ErrAppendOnly`). Yuqori qatlam pastki qatlamning
SQL/dialekt tafsilotlarini bilmaydi.

`metadata` yuklash oqimi qat'iy uch bosqichli: **Parse → Link → Finalize**.
Link'da topilmagan har qanday havola fail-fast (server ishga tushmaydi,
runtime'da emas). Lookup map'lar (`attrMap`, `dimMap`, ...) FAQAT Link
tugagandan KEYIN quriladi — buni `TestFinalize_MapCopiesCarryResolvedPointer`
qo'riqlaydi.

## MVP Faza 1 — skop

Faqat markaziy PostgreSQL, client-server (2026-08-20 muzlatilgan qaror).
Faza 2 = SQLite (modernc.org/sqlite).

**MVP'dan TASHQARIDA** (qayta so'ralmasin, allaqachon hal qilingan):
WebAssembly (WASM), vizual skripting/low-code, native Go plagin, Vue 3
frontend, to'liq taqsimlangan sinxronizatsiya ijrosi (dizayn qaror sifatida
yozilgan, kodlanmagan). 2026-09-14: build bosqichisiz, dasturga o'rnatilgan
oddiy veb-UI foydalanuvchi tasdig'i bilan qurildi (fayl oxiridagi "O'rnatilgan
veb-interfeys QURILDI" bo'limi) — Vue/Node tulcheyni hamon tashqarida.

## Opt-in kafolati — "pay-as-you-go" mexanizmi

`SchemaRegistry`da har bir `kind` uchun alohida `map[string]*XxxDef` bor.
Agar foydalanuvchi YAML'ida biror kind fayli BO'LMASA — o'sha map bo'sh
qoladi, `storage/postgres.GenerateDDL` o'sha kind ustidan aylanmaydi,
BIRORTA HAM jadval yaratilmaydi. Bu — nazariya emas, testlangan mexanizm.

**Natija:** oddiy buxgalteriya dasturi faqat o'zi ishlatgan kind'larning
jadvalini oladi, qolgan 10+ kind mavjud emasdek ishlaydi. Runtime/sxema
narxi har doim NOL bo'lishi kerak — yangi kind qo'shilganda shuni tekshirish
shart.

## Yangi top-daraja `kind:` qo'shishdan OLDIN — cheklov ro'yxati

1. Bu MUSTAQIL obyekt bo'lishi shartmi, yoki mavjud kind'ning YAML'iga
   bo'lim/maydon sifatida joylashtirish mumkinmi? (Har yangi g'oya avtomatik
   yangi top-daraja `kind` bo'lishi shart emas.)
2. Yangi Go tipi haqiqatan kerakmi, yoki mavjud `FieldDef`/`parseFields`
   qayta ishlatilsa bo'ladimi? (`CatalogDef.Attributes`,
   `ChartOfCharacteristicsDef.Characteristics`, `ProcessorDef.Params` —
   barchasi bitta mexanizmni qayta ishlatadi, bu namuna.)
3. Buni ishlatmagan foydalanuvchiga qo'shimcha runtime/sxema narxi
   qo'shiladimi? Javob har doim "yo'q" bo'lishi kerak (yuqoridagi bandga
   qarang).
4. README'da qaysi qatlamga tushadi — "Asosiy beshlik" mi, "Xalqaro/murakkab
   kengaytma" mi (pastga qarang)?

## Hujjatlashtirish qatlami — README ikki bosqichli bo'lishi kerak

**Asosiy beshlik** (oddiy buxgalteriya/savdo dasturi uchun yetarli):
`catalog`, `document`, `register`, `chart_of_accounts`, `accounting_register`.

**Xalqaro/murakkab kengaytmalar** (faqat kerak bo'lganda o'qiladi):
`information_register`, `chart_of_characteristics`, `processor`, `task`,
`chart_of_calculations`, `calculation_register`, `subconto_type`.

## Hozirgi kind inventari (metadata/loader.go, 2026-08-21 holatiga ko'ra)

| `kind:`                     | Nima                                                                                    | Fayl            |
| --------------------------- | --------------------------------------------------------------------------------------- | --------------- |
| `catalog`                   | Spravochnik (1С: Справочник)                                                            | types.go        |
| `register`                  | Jamg'aruvchi registr (Balance/Turnover, 1С: Регистр накопления)                         | types.go        |
| `information_register`      | Ma'lumot registri, `Periodic bool` (periodik/nоperiodik, §6.3)                          | types.go        |
| `document`                  | Hujjat (1С: Документ), `post_registers`+Tengo, `based_on`+fill skript, `states` (§10.1) | types.go        |
| `chart_of_characteristics`  | ПВХ — dinamik xususiyatlar (EAV-shaklidagi), qarang "Ochiq ziddiyatlar"                 | types.go        |
| `processor`                 | Обработка — bazada saqlanmaydigan algoritm                                              | processors.go   |
| `task`                      | Ички Топшириқ (§10.2), Document'ga o'xshash, `completed` implicit                       | tasks.go        |
| `chart_of_calculations`     | ПВР — hisob-kitob turlari + Вытесняющие grafigi                                         | calculations.go |
| `calculation_register`      | Регистр расчета (ChartOfCalculations bilan bog'liq)                                     | calculations.go |
| `subconto_type`             | Buxgalteriya: polimorf subconto turi                                                    | accounting.go   |
| `chart_of_accounts`         | Hisoblar rejasi (ierarxiya, cheksiz subconto)                                           | accounting.go   |
| `accounting_register`       | Provodka registri (Debet/Kredit, JSONB subconto)                                        | accounting.go   |
| `chart_of_accounts_mapping` | Multi-COA tarjima sxemasi (N:1, to'liq qamrov majburiy, §4-band)                        | coa_mapping.go  |

## Ochiq ziddiyatlar / hal qilinmagan savollar (2026-08-21 tahlilidan)

Bular KOD YOZISHDAN OLDIN hal qilinishi kerak — qayta muhokama qilinmasin
deb emas, balki QAROR HALI YO'Q deb belgilash uchun:

1. ~~EAV vs "EAV'dan voz kechish."~~ **KONSEPTUAL ZIDDIYAT HAL QILINDI
   (2026-09-05) — pastga "Qaror qilingan dizaynlar"ga qarang. Runtime
   (StorageEngine JSONB DDL + validatsiya) hali QURILMAGAN — bu faqat
   dizayn qarori, kod emas.**
2. ~~ExternalSource / ExternalDataSource — ikki tavsif bir-biriga zid.~~
   **ZIDDIYAT HAL QILINDI (2026-09-05) — pastga "Qaror qilingan
   dizaynlar"ga qarang. §11 hamon Deferred, lekin endi ANIQ yo'nalish
   bilan (FDW, jonli/erkin SQL EMAS).**
3. ~~PeriodicRegisterDef — faqat periodik, "непериодический" holat yo'q.~~
   **HAL QILINDI VA QURILDI (2026-08-21) — `InformationRegisterDef`,
   pastga qarang. metadata qatlami tayyor; StorageEngine (DDL/UPSERT/audit
   trigger) hali yo'q.**
4. ~~Multi-COA mapping~~ **HAL QILINDI VA QURILDI (2026-09-05) —
   `ChartOfAccountsMappingDef`, pastga "Qaror qilingan dizaynlar"ga qarang.
   metadata qatlami tayyor va test qilingan; runtime (haqiqiy provodka
   tarjimasi) hali yo'q.**
5. **CalculationRegisterDef — BasePeriod va Перерасчет yo'q; runtime qismi
   yo'q.** QISMAN QURILDI (2026-08-21): `CalculationTypeDef.TengoScript`
   (formula matni, ixtiyoriy, `script`/`script_inline`) endi bor — metadata
   qatlami tayyor, test qilingan. **Displaces grafida sikl tekshiruvi ham
   QO'SHILDI (2026-09-05)** — `link()` bosqichida 3-holatli DFS, to'g'ridan-
   to'g'ri va bilvosita siklni ham ushlaydi (`metadata/loader_test.go`da 2 ta
   test). Hali YO'Q (ataylab, §6.1/6.2 bilan bir xil sabab, PostDocument
   orkestratsiyasidan keyinga qoldirilgan): (a) BasePeriod/Перерасчет alohida
   element sifatida, (b) kesishishlarni avtomatik aniqlash (runtime),
   (c) Window Function orqali bazaviy davr yig'indisi (StorageEngine),
   (d) formula skriptini BAJARISH (runtime).
6. ~~Multi-valyuta~~ **HAL QILINDI VA YOZILDI (2026-09-05).** Birinchi
   darajali `Currency`/`ExchangeRate` Go tipi ATAYLAB yo'q — mavjud
   `Catalog`+`InformationRegisterDef` orqali "core" namunaviy sxema
   qo'shildi: `Catalog.Currencies` (ISO 4217 alpha-3 `code`, `title`,
   `decimal_places`) + `InformationRegister.ExchangeRates` (periodik,
   `currency` → `Catalog.Currencies`, `rate` decimal). Testdata +
   `TestLoadDir_MultiCurrency_CoreConvention` (`metadata/mechanisms_test.
go`), to'liq hujjat `metadata/README.md`'da. Har L10n paket buni qayta
   ixtiro qilmasligi kerak — mavjud registr/hujjatlarda valyuta maydoni
   ISO 4217'ga mos bo'lsa, string(3) yoki ref ikkisi ham to'g'ri (tanlov
   sxemaning ehtiyojiga bog'liq).

## Qaror qilingan dizaynlar

Bular MUZLATILGAN qarorlar. `metadata` qatlamidagi qismi QURILDI va TEST
QILINDI (pastda "QURILDI" deb belgilangan); StorageEngine qismi hali yo'q —
alohida "boshla" deyilgandagina boshlanadi.

### §12 — Bazaviy obyektlar va Modulli Skaliruemost — TAHLIL YAKUNLANDI, TypeEnum QURILDI (2026-08-21)

Har band alohida baholandi: **12.1** (Pay-as-you-go) — YANGI ISH YO'Q, bu
allaqachon `SchemaRegistry`ning per-kind map'lari orqali tasdiqlangan
fundamental xossa. **12.2** (Перечисления/Константалар) — QURILDI: `FieldDef.
Type = TypeEnum` + mahalliy `Values []string` (nomlangan/qayta ishlatiladigan
mustaqil `kind: enum` ATAYLAB YO'Q). `storage/postgres/ddl.go`:
`pgColumnType`ga `TypeEnum` case qo'shildi (VARCHAR, eng uzun qiymatga mos),
`pgEnumCheck()` funksiyasi CHECK cheklovini quradi, `fieldColumn()`ga
ulandi. Shu bir xil `pgEnumCheck` orqali `documentDDL()` ham to'ldirildi:
`Document.States` (§10.1) endi HAQIQATDA `state` ustunini generatsiya
qiladi (VARCHAR + CHECK + birinchi holat DEFAULT) — bu ilgari faqat
`reservedFieldNames`da qayd etilgan edi, endi storage darajasida ham
ishlaydi. "Константалар" (global sozlamalar) — metadata'dan TASHQARIDA
qoldirilishi qaror qilindi (kod yozilmadi, alohida config concern).
**12.3** (Bulk Insert/COPY) — YANGI ISH YO'Q: `storage.Engine.BulkInsert`
allaqachon mavjud va test qilingan (`storage/postgres/postgres.go`, COPY
protokoli orqali). **12.4** (Virtual Scroll/Lazy Loading) — Vue3 bilan bir
xil, MVP'dan tashqarida (qayta tasdiqlandi). **12.5** (Регистрларни сиқиш/
runtime aggregatsiya) — PostDocument orkestratsiyasidan keyinga
qoldirilgan (hali boshlanmagan, §6.1/6.2 bilan bir xil sabab).

### InformationRegisterDef (2026-08-21, `PeriodicRegisterDef`ning o'rnini bosadi) — metadata qatlami QURILDI

`metadata/types.go` (`InformationRegisterDef`, `SchemaRegistry.
InformationRegisters`/`InformationRegister()`), `metadata/loader.go`
(`kind: information_register`, `parseInformationRegister`, `periodic`/
`audit_trail` YAML maydonlari, validatsiya), testdata
(`information_registers/prices.yaml` — periodik, `item_default_warehouse.
yaml` — nоperiodik+audit*trail), testlar (`TestLoadDir*
InformationRegister_Periodic`, `\_NonPeriodic`) — hammasi tayyor va
`go test -race ./...`toza. StorageEngine (DDL, UPSERT runtime,`sys_audit_log` trigger) — HALI YO'Q, quyidagi dizayn shunga yo'l-yo'riq:

`PeriodicRegisterDef` → `InformationRegisterDef`ga nomi o'zgaradi, `Periodic
bool` maydoni qo'shiladi (Go konvensiyasi: `IsPeriodic` emas, `Periodic`).

- **Periodik (`Periodic: true`)** — o'zgarmaydi: `[period, dim...]` PK,
  append-only (faqat INSERT), tarix jadvalning o'zida tabiiy saqlanadi,
  `get_slice_last()` "muayyan sana holatiga" o'qish uchun. Misol: valyuta
  kursi, narx.
- **Nоperiodik (`Periodic: false`)** — 1С/OneBase'dagi HAQIQIY xulqqa mos:
  `[dim...]` PK, UPSERT (`INSERT ... ON CONFLICT DO UPDATE`), jadvalda har
  doim faqat 1 ta joriy qator. Bizning avvalgi "har doim append-only, texnik
  timestamp bilan" g'oyasi RAD ETILDI — 1С/OneBase'ga ataylab moslashtirildi
  (tezlik + soddalik uchun). Misol: "tovarning birlamchi ombori".
- **`AuditTrail: bool`** (faqat nоperiodik uchun ma'noli, opt-in,
  pay-as-you-go) — yoqilsa, `Update`/UPSERT paytida trigger orqali
  `sys_audit_log`ga FAQAT diff (JSONB, o'zgargan ustunlar) yoziladi —
  asosiy jadval o'qish tezligiga ta'sir qilmaydi (audit jadvaliga hech qanday
  JOIN yo'q). Bu — GoBD/SOX audit talabini asosiy jadvalni append-only
  qilmasdan qoplaydi.
- **`sys_audit_log` sxemasi**: `id BIGSERIAL`, `table_name`, `record_pk
JSONB` (HAR DOIM JSONB — composite dimension uchun, VARCHAR emas),
  `action ENUM('UPDATE','DELETE')`, `diff JSONB`, `user_id UUID NULL`
  (§26 RBAC qurilmaguncha NULL-ga ruxsat — bloklovchi bog'liqlik emas),
  `created_at TIMESTAMPTZ`. Oylik `PARTITION BY RANGE(created_at)` + BRIN
  indeks.
- **Backend skopi**: `AuditTrail` faqat PostgreSQL-tier (partition+BRIN+
  trigger SQLite'da yo'q/soddalashtirilgan — 2026-08-21 qaror).
- **Cold archive (S3/Parquet, 12 oydan keyin)** — KECHIKTIRILGAN, MVP'dan
  tashqarida (pastga, Deferred bo'limiga qarang).
- **Jadval nomlash (muhim, kod ziddiyatini oldini olish uchun)**: `info_`
  degan YANGI, mustaqil prefiks kerak — `storage/postgres/ddl.go:45-53`dagi
  "har obyekt turi — alohida prefiks" konvensiyasiga mos. `register_`/
  `ledger_` ISHLATILMASIN — `storage/postgres/postgres.go:69-71`dagi
  `isAppendOnly()` shu ikki prefiksni qattiq matn sifatida tekshiradi va
  UPSERT'ni avtomatik rad etadi (`ErrAppendOnly`). Periodik/nоperiodik
  ikkalasi ham `info_` prefiksini ishlatishi mumkin, lekin `isAppendOnly()`
  endi sof prefiks-tekshiruv emas, `SchemaRegistry`dan `Periodic` qiymatini
  so'raydigan holga kelishi kerak (implementatsiya vaqtida hal qilinadi).

### ChartOfAccountsMappingDef (2026-09-05, "Ochiq ziddiyatlar" #4'ni hal qiladi) — metadata qatlami QURILDI

`metadata/coa_mapping.go` (yangi fayl), `metadata/loader.go` (`kind:
chart_of_accounts_mapping`, `parseChartOfAccountsMapping`, Link bosqichida
hisob-tekshiruv), testdata (`testdata/coa_mapping/`), testlar
(`TestLoadDir_ChartOfAccountsMapping`, `TestValidation_ChartOfAccountsMapping`
— 16 ta holat) — hammasi tayyor, `go test -race ./...` toza. StorageEngine
(haqiqiy provodka tarjimasi, runtime) — HALI YO'Q, §6.1/6.2 bilan bir xil
sabab (PostDocument orkestratsiyasidan keyinga qoldirilgan).

Dizayn qarorlari:

- **N:1 kardinallik** — bitta mapping yozuvida (`AccountMappingDef`) bir
  nechta manba hisob (`SourceNames`) bitta nishon hisobga (`TargetName`)
  tushishi mumkin (masalan milliy COA'dagi 10 ta batafsil subhisob — IFRS'da
  bitta umumiy hisobga). 1:1 YETARLI EMAS edi — bu real ko'p-COA
  holatlarining aksariyati.
- **Majburiy to'liq qamrov** — `SourceChart`dagi HAR BIR leaf (provodka
  yoziladigan) hisob albatta biror mapping yozuvida ishtirok etishi SHART,
  aks holda schema xatosi (Link bosqichida tekshiriladi). Bu "jimgina
  tarjima qilinmay qolgan provodka" xavfini runtime'gacha kutmasdan, YUKLASH
  vaqtida ushlaydi.
- **Faqat leaf hisoblar** — ham manba, ham nishon tomonida guruh hisoblar
  (`IsGroup`) taqiqlanadi (guruhlarga provodka yozilmaydi, tarjima qilishning
  ma'nosi yo'q).
- **Ixtiyoriy TengoScript** (har mapping yozuvi uchun, `script`/
  `script_inline`, o'zaro eksklyuziv) — `CalculationTypeDef.TengoScript`
  naqshiga o'xshab, shartsiz majburiy EMAS: oddiy N:1 nusxalash yetarli
  bo'lmagan murakkab holatlar uchun (masalan subconto asosida shartli
  bo'linish). Matn sifatida saqlanadi, HALI BAJARILMAYDI.
- **Bir yo'nalishli** — `SourceChart` -> `TargetChart`, teskarisi emas;
  ikkala yo'nalish kerak bo'lsa, ikkita alohida
  `ChartOfAccountsMappingDef` e'lon qilinadi.
- `ChartOfAccountsMappingDef.TargetFor(sourceAccountName)` — Finalize'dan
  keyin O(1) qidiruv, kelajakdagi runtime tarjima uchun tayyor kontrakt.

### EAV vs ПВХ — konseptual ziddiyat HAL QILINDI (2026-09-05, kod YO'Q, faqat dizayn qarori)

Muammo: xalqaro tahlil hujjati "aniq tiplangan fizik jadvallar, EAV yo'q"
deydi (performance mandat), `ChartOfCharacteristicsDef` (ПВХ, §7.1) esa EAV
patternining klassik ifodasi — ikkalasi so'z darajasida bir-biriga zid
ko'rinardi.

**Yechim: "EAV yo'q" mandati KLASSIK, TOR EAV'ga tegishli — ПВХ'ga emas.**
Klassik EAV — alohida `(owner_id, attribute_name, value)` jadvali, har
xususiyat uchun bitta QATOR (N ta xususiyat = N ta JOIN/qator o'qish uchun) —
aynan shu narsa performance mandatida taqiqlangan. ПВХ esa xuddi
`SubcontoTypeDef`dagi `subconto_dt`/`subconto_ct` kabi **kanonik JSONB**
sifatida saqlanadi:

- Har `ref: ChartOfCharacteristics.X` FieldDef'i uchun StorageEngine
  (hali QURILMAGAN, kelajak ishi) owner jadvalida QO'SHIMCHA
  `<field_nomi>_values JSONB` ustuni generatsiya qiladi (masalan
  `characteristics_chart` maydoni uchun — `characteristics_chart_values`).
  Nom FieldDef nomidan olinadi (qattiq "characteristics" emas) — chunki
  bitta obyektda bir nechta turli ПВХ ref'i bo'lishi tuzilmaviy jihatdan
  taqiqlanmagan (pay-as-you-go, yangi cheklov qo'yilmaydi).
- Qiymat JSON Go tomonidan KANONIK (barqaror kalitli) seriализация
  qilinadi — subconto'dagi bir xil sabab bilan (Tengo'ga erkin JSON yozish
  huquqi berilmaydi).
- Runtime validatsiya (hali QURILMAGAN) — `ChartOfCharacteristicsDef`ning
  FieldDef ro'yxatiga solishtiriladi (`SubcontoTypeDef.Accepts()`ga o'xshash
  mexanizm): faqat e'lon qilingan xususiyat nomlari va ularning tiplariga
  mos qiymatlar qabul qilinadi.
- PostgreSQL'da GIN index (`jsonb_path_ops`) — subconto bilan bir xil.

Xulosa: "EAV yo'q" — ПВХ konsepsiyasining o'zi RAD ETILMAYDI (1С'dagi kabi
foydali qoladi), faqat uning FIZIK ifodasi klassik keng EAV jadvali emas,
balki subconto'da allaqachon isbotlangan "canonical JSONB" naqshi bo'ladi.

### ExternalSource / ExternalDataSource — ziddiyat HAL QILINDI (2026-09-05, kod YO'Q, faqat dizayn qarori)

Muammo: bitta tavsif "Tengo ichida jonli SQL so'rov" deydi (ya'ni Tengo
skriptidan to'g'ridan-to'g'ri, erkin SQL matni bilan tashqi bazaga so'rov —
HOZIRDAN faol bo'lishi kerak edi), boshqasi "dastlab yadroga
aralashtirilmaydi, kelajakda PostgreSQL FDW (Foreign Data Wrapper) orqali"
deydi (keyinga qoldirilgan).

**Yechim: FDW yo'nalishi TASDIQLANDI. "Tengo ichida jonli/erkin SQL" RAD
ETILDI — bu IRMOQ'ning ALLAQACHON MUZLATILGAN qatlamlash tamoyiliga to'g'ridan-
to'g'ri zid edi:**

- Business Logic hech qachon xom SQL bilan ishlamaydi — faqat neytral
  `storage.Record`/`Query` orqali (`storage/README.md`, `Engine`
  kontrakti). Tengo'ga erkin SQL matni yozish huquqi berish shu tamoyilni
  butunlay chetlab o'tar edi.
- DB'ning xom xatosi hech qachon yuqoriga chiqmaydi (§1.2) — erkin SQL
  Tengo darajasida bo'lsa, bu kafolat buziladi.
- Tengo VM qatlamining sandboxing/xavfsizlik savoli §10.3 (tashqi HTTP
  integratsiyalar)da ham xuddi shunday "hali hal qilinmagan xavf" sifatida
  qayd etilgan edi — erkin SQL bunga yana bir, ancha OG'IRROQ (ma'lumotlar
  bazasiga to'g'ridan-to'g'ri kirish) qatlam qo'shar edi.
- FDW yondashuvi StorageEngine chegarasida qoladi: tashqi jadval
  PostgreSQL'ning o'zi tomonidan oddiy jadval sifatida ko'rsatiladi, Tengo
  esa (kelajakda) shunga ODDIY, allaqachon mavjud `storage.Query` orqali
  murojaat qiladi — yangi xavfsizlik yuzasi ochilmaydi.

§11 hamon **Deferred** (quyida) — FDW integratsiyasining o'zi hali
QURILMAGAN — lekin endi "qaysi yo'nalish to'g'ri" degan ikkilanish yo'q.

### businesslogic paketi — til qarori MUZLATILDI, Decoupled Engine + tabiiy operatorlar (2026-09-05, UCH bosqichda)

**1-bosqich — til qarori.** Foydalanuvchi bilan alohida muhokama: skript
tili sifatida o'z DSL (1C uslubidagi ko'p tilli — o'zbek/rus/ingliz —
lexer-aliasing bilan), Rhai, Starlark/gval/Expr muqobillari ko'rib chiqildi
va **RAD ETILDI**. Yakuniy, foydalanuvchi tomonidan tasdiqlangan qaror:

- **Tengo (github.com/d5/tengo/v2) qoladi**, CLAUDE.md'dagi "Go + Tengo +
  PostgreSQL/SQLite" identifikatsiyasiga mos va metadata qatlamidagi
  mavjud maydonlarga (`Document.TengoScript`, `CalculationTypeDef.
TengoScript`, `BasedOnDef.FillScript`, `.tengo` fayl konvensiyasi) mos.
- **Sintaksis — 100% INGLIZCHA.** O'z DSL UMUMAN qurilmaydi, ko'p tilli
  (o'zbek/rus/ingliz) lexer-aliasing qatlami ham HOZIR qurilmaydi — bu §22
  i18n bilan bir xil toifadagi, ATAYLAB KEYINGA QOLDIRILGAN ish. Sabab —
  bu 1C'ning rus-sintaksis an'anasini tarjima qilish EMAS: deyarli barcha
  zamonaviy tillar (Python, JS, Go, C++) inglizcha kalit so'zlarga
  tayanadi — bu global norma, IRMOQ'ning maqsadli bozori ham faqat MDH
  emas (Turkiya, Saudiya, AQSH, Germaniya, Yaponiya).
- Rad etish sabablari: Rhai — Rust-native, CGo ko'prigi kerak bo'lardi va
  bu `cmd/irmoqdemo`'da isbotlangan oddiy `GOOS=windows go build`
  cross-compile yo'lini buzadi (loyiha 100% Pure Go, `CGO_ENABLED=0` bilan
  tekshirilgan — BUZILMAYDIGAN qaror). Starlark/gval/Expr — to'liq
  control-flow (sikl, shart) talab qiladigan business-logic skriptlari
  uchun yetarlicha ifodali emas (ular konfiguratsiya/ifoda darajasida
  qoladi).

**2-bosqich — Decoupled Engine + tabiiy operatorlar (qayta ko'rib
chiqish).** Foydalanuvchi bilan alohida tasdiqlangan qo'shimcha talab:
(a) Business Logic ядроси Tengo'ning o'ziga QATTIQ BOG'LANIB QOLMASLIGI
kerak (kelajakda boshqa motorga o'tish imkoni saqlanishi uchun), (b)
decimal amallar `decimal.add(a,b)` kabi "qo'pol" funksiya chaqiruvlari
EMAS, TABIIY operatorlar (`+ - * /`) bilan ifodalanishi kerak, (c)
proводka — 1C uslubidagi bufer tamoyili (skript ichida XOTIRADA yig'iladi,
bazaga faqat tranzaksiya muvaffaqiyatidan keyin). Shularga ko'ra paket
QAYTA QURILDI (`businesslogic/businesslogic_test.go`, 21 ta test, hammasi
o'tgan; `CGO_ENABLED=0 GOOS=windows go build ./...` ham tasdiqlangan):

- **Decoupled Engine**: paket ICHKI ravishda "core" (`movement.go` —
  `Movement`, `validateMovementFields`, `convertFieldValue`; Tengo'ni
  BEVOSITA IMPORT QILMAYDI) va "adapter" (`adapter.go` — barcha
  `tengo.Object`/`UserFunction` mexanikasi) qatlamlariga bo'lingan.
  `Engine` interfeysi (`run.go`) chaqiruvchini (masalan kelajakdagi
  PostDocument) `TengoEngine`ning o'ziga emas, shu interfeysga qaram
  qiladi. Plagin/registratsiya mexanizmi ATAYLAB QURILMAGAN (YAGNI) —
  hozircha YAGONA implementatsiya bor. `Decimal` turi (`decimal.go`) —
  ATAYLAB "ko'prik" (bridge): u `tengo.Object`ni implement qilishi SHART
  (operatorlar ishlashi uchun), bu yerda to'liq decouple qilib bo'lmaydi
  — Tengo'ning o'zini forklamasdan.
- **Tabiiy operatorlar**: `decimal("10.50") + decimal("5.25")` (Tengo'ning
  "runtime-defined types" mexanizmi — `tengo.Object.BinaryOp`/`Equals`
  orqali). Ikkita MUHIM, Tengo VM'ning o'ZI qo'ygan cheklov (kodning
  o'zidan tekshirilgan, forklanmagan): (1) operator DOIM CHAP operand
  orqali hal qilinadi (`vm.go`, `OpBinaryOp`) — `qty * 2` ishlaydi, `2 *
qty` ISHLAMAYDI; (2) unar minus (`-x`) `vm.go`da FAQAT `*Int`/`*Float`
  uchun qotirilgan — manfiylash `.neg()` METODI orqali. Qo'shimcha
  metodlar: `.round(n)`, `.is_zero()`, `.cmp(b)`. `*tengo.Float` argumenti
  HAR DOIM ATAYLAB rad etiladi ("hech qachon float64 emas" qoidasi,
  `decimalOperand()`).
- **Movement (registr harakati) API — 1C uslubi**:
  `movements.<RegisterName>.add(fieldsMap)` (masalan
  `movements.Stock.add({item: ..., quantity: qty})`) — FAQAT oddiy
  `RegisterDef` uchun. Sabab: `Document.PostRegisters` HOZIR faqat oddiy
  `reg.Registers`'ga bog'lanadi (`metadata/loader.go`, ~1611-qator) —
  `AccountingRegisterDef` uchun proводка ATAYLAB QURILMAGAN, kelajakda
  alohida adapter (masalan `entries.<Ledger>.add(...)`) bo'ladi.
  `movements.<Nom>` — maxsus `tengo.Object` (oddiy `ImmutableMap` EMAS),
  noma'lum registr uchun ANIQ xato beradi (jim `undefined` emas).
  Validatsiya to'liq `metadata.SchemaRegistry`ga qarab: har bir maydon
  nomi Dimensions/Resources/Attributes'dan birida bo'lishi shart, BARCHA
  Dimensions majburiy, KAMIDA BITTA Resource majburiy, enum maydonlar
  FieldDef.Values ro'yxatiga qarab tekshiriladi. Muhandislik
  (engine-implicit) ustunlar — `id`, `recorder_id`, `recorder_type`,
  `line_no`, `period`, `created_at` — skript tomonidan ATAYLAB berib
  bo'lmaydi.
- **Run()/Engine/TengoEngine**: bitta skriptni `ScriptContext{Header,
Sections, Prefetch}` bilan bajaradi (`header` global, har bir tabel
  qism o'z nomi bilan alohida global), `RunResult{Movements []Movement}`
  qaytaradi — bu 1C'dagi "Движения" BUFER tamoyiliga mos (bazaga
  to'g'ridan-to'g'ri yozilmaydi). Xato holatida QISMAN natija HECH QACHON
  qaytmaydi (`RunResult` `nil`).

**3-bosqich — PostDocument orkestratsiyasi, `reject()`, Deterministic Lock
Ordering (2026-09-05, "kейинги qadam nima?" AskUserQuestion'dan keyin).**
Foydalanuvchi "PostDocument оркестрацияси"ni tanladi (Sequence Tracker
§6.2 va HTTP/API skeleti o'rniga). Ishlash jarayonida ANIQLANGAN,
foydalanuvchi bilan AskUserQuestion orqali tasdiqlangan ikkita genuine
fork:

1. **Qaerga joylashtirish**: yangi, uchinchi `posting` paketi (tavsiya,
   tanlandi) — `businesslogic` va `storage` ikkalasi ham "lider qavat"
   (bir-birini import qilmaydi), ularni bog'laydigan kod uchinchi paketda
   bo'lishi kerak edi. Muqobillar (businesslogic'ni storage'ga yoki
   aksincha bog'liq qilish) RAD ETILDI.
2. **Deterministic Lock Ordering qanday amalga oshirilishi**: storage/
   README.md'da dastlab "`SELECT ... FOR UPDATE`" deb yozilgan edi, lekin
   register jadvallari Append-Only bo'lgani uchun (qoldiq har doim
   `SUM(...)` orqali hisoblanadi, YAGONA mutatsiyalanadigan qator yo'q)
   bu jismonan qo'llanilmasligi ANIQLANDI. Yechim: **PostgreSQL advisory
   lock** (`pg_advisory_xact_lock`, tavsiya, tanlandi) — `storage.Tx`
   interfeysiga `Lock(ctx, keys []LockKey)` va `BatchGetBalances` (tx
   ichida) qo'shildi. Muqobil (alohida "lock anchor" jadvali + haqiqiy
   `SELECT ... FOR UPDATE`) RAD ETILDI — yangi DDL/jadval kerak bo'lardi.

Ishlash jarayonida yana bitta MUHIM, SINAB ANIQLANGAN fakt (taxmin emas):
Tengo'ning o'z `error(msg)` builtin'i skript ijrosini TO'XTATMAYDI (faqat
Error qiymati yaratadi) — dastlabki reja ("business xato oddiy error()
bilan bildiriladi") shu sababli NOTO'G'RI edi. Tuzatish: `reject(msg)`
global funksiyasi qo'shildi (`businesslogic/adapter.go`) — u HAQIQIY Go
xatosi qaytarib, Tengo VM'ni to'xtatadi.

Natija: `posting` paketi (`posting/post.go`, 15+ test) kanonik oqimni
to'liq amalga oshiradi — prefetch (HAR bosqichda qaytadan) → Tengo →
BeginTx → Lock → micro-check (prefetch bilan solishtirish, farq bo'lsa
Rollback + BOSHIGA) → BulkInsert (Movement → Record, engine-implicit
maydonlar: `id` UUIDv7 — `google/uuid`, `recorder_id`/`recorder_type`/
`period` — chaqiruvchidan, `line_no` — registr ichida ketma-ket) → Commit.
`Document.PostRegisters`ga kirmagan registrga yozishga urinish ham
tekshiriladi (`validatePostRegisters`). `storage.ErrInsufficientStock`
ATAYLAB Go kodida tekshirilmaydi (business qoida — skriptning o'zi
`reject()` orqali bildiradi, AGENTS.md qoida 3). `Period`/`DocumentID`
Document.HeaderFields'dan avtomatik topilmaydi (metadata darajasida
"qaysi maydon sana" degan konstruktsiya yo'q) — chaqiruvchi aniq beradi.
Batafsil: `posting/doc.go`, `posting/README.md`, `storage/README.md`
("`Tx.Lock`" bo'limi).

ATAYLAB QURILMAGAN (hali qolgan): `AccountingRegisterDef`/
`CalculationRegisterDef` uchun proводка adapterlari; `reject()`dan kelgan
xatoni boshqa skript xatosidan dasturiy farqlash; boshqa backend
(masalan SQLite) uchun Lock strategiyasi; `cmd/irmoqdemo`'ga ulash.

## Deferred (aniq so'ralmaguncha boshlanmaydi)

- §6.1 — Жамланмалар/\_totals jadvallari (PostDocument orkestratsiyasidan keyin).
- §6.2 — Кетма-кетлик/Sequence Tracker (xalqaro huquqiy majburiy ketma-ket
  raqamlash — Fransiya/Italiya/Saudiya ZATCA — tufayli PRIORITETI oshgan,
  lekin hali qurilmagan).
- §6.6 / §26 — RLS + metadata rollariga bog'liq huquqlar — alohida sessiyaga
  qoldirilgan, §26 (RBAC) bilan BIRGA muhokama qilinishi tavsiya etiladi.
- §11 — ExternalSource — yo'nalish ANIQLANDI (2026-09-05: FDW, jonli/erkin
  SQL EMAS — yuqoriga "Qaror qilingan dizaynlar"ga qarang), lekin o'zi hali
  qurilmagan.
- §10.3 — Tashqi integratsiyalar (Tengo'dan HTTP orqali tashqi
  task-menejerlarga yo'naltirish) — faqat qayd etildi (metadata/README.md,
  "Ички Топшириқ" bo'limi), qurilmagan. §11 ExternalSource bilan bir xil
  toifa: Tengo VM qatlami + xavfsizlik/sandboxing savoli, hali qurilmagan.
- §13, §18 — WASM, vizual skripting — MVP'dan tashqarida (qayta tasdiqlandi).
- InformationRegister `audit_trail` (sys_audit_log — noperiodik registrda
  kim/qachon/nimani o'zgartirganining izi, GoBD/SOX) — foydalanuvchi
  2026-09-14'da "hozircha kerak emas, kelajakda balki qo'shiladi" dedi.
  Hozir `audit_trail: true` DDL'da aniq xato bilan rad etiladi (jim
  auditsiz ishlamaslik uchun) — qurilganda shu rad etish olib tashlanadi.
- §22 — i18n (ko'p tilli FieldDef label) — Vue3 kabi deferred. Skript
  sintaksisi uchun ko'p tilli lexer-aliasing ham shu toifaga qo'shildi
  (2026-09-05, `businesslogic` qarang) — Tengo INGLIZCHA qoladi.
- `businesslogic` — PostDocument orkestratsiyasi: Movement'larni haqiqiy
  bazaga yozish (tranzaksiya, Deterministic Lock Ordering, Smart Retry),
  `AccountingRegisterDef`/`CalculationRegisterDef` uchun proводка
  builtin'lari (masalan `post_entry`), Prefetch'ni haqiqiy oldindan o'qish
  bilan to'ldirish, `cmd/irmoqdemo`'ga ulash.

## Texnik konvensiyalar

- Chat javoblari — o'zbek KIRILL yozuvida. Kod, izohlar, xato xabarlari —
  o'zbek LOTIN yozuvida (bu farq izchil saqlanadi).
- `go build ./... && go vet ./... && gofmt -l . && go test -race ./...` —
  har o'zgarishdan keyin toza bo'lishi shart.
- PostgreSQL integratsion testlar `IRMOQ_TEST_DATABASE_URL` bo'lmasa avtomatik
  SKIP qilinadi (`storage/postgres/postgres_test.go`).
- Har `kind` uchun: raw struct → `parseXxx` (validatsiya, xatolar yig'iladi,
  bitta yiqilish yo'q) → `link()`da ref pointer'ga hal qilinadi → `finalize()`da
  O(1) lookup map quriladi. Naqshni buzmang — barcha mavjud kind'lar shu
  to'rt bosqichga amal qiladi.
- Nomlar global, registrga sezgir bo'lmagan holda unikal (`Items` va `items`
  to'qnashadi) — PostgreSQL'ning unquoted-identifier pastki harf siqishiga
  ataylab mos.
- Batafsil, paket darajasidagi qarorlar: `metadata/README.md`,
  `storage/README.md`.

## Loyihani boshqarish

Foydalanuvchi (Ibrohim) tashqi "Master Decision Log" hujjatini yuritadi va
bo'lim-bo'lim qo'yadi. Har bo'lim: (1) mavjud muzlatilgan qarorlar bilan
tanqidiy solishtiriladi, ziddiyat/noaniqlik bo'lsa AYTILADI (jim o'tkazib
yuborilmaydi), (2) haqiqiy qaror kerak bo'lsa `AskUserQuestion` orqali
so'raladi, (3) faqat skop tasdiqlangandan keyin kod yoziladi. Rivojlanish
bir vaqtda bitta muammo, poydevoridan yuqoriga (inkremental).

Loyiha `E:\001Claude\irmoqdev`ga (foydalanuvchi kompyuteri, device bridge
orqali) sinxronlanadi — har muhim o'zgarishdan keyin `SendUserFile` +
`device_commit_files`.

## AI-agentlar uchun ochiqlik va kelajakdagi UI/integratsiya yo'nalishi (2026-09-05)

Foydalanuvchi bilan muhokama: IRMOQ'ning GitHub'dagi ochiq repozitoriy
sifatidagi maqsadlaridan biri — oddiy buxgalter/moliyachi (dasturchi
emas) o'z biznes qoidalarini istalgan AI kodlash vositasiga (Cursor,
Google Antigravity, Claude, va h.k.) tasvirlab bersa, o'sha vosita shu
repozitoriyning konvensiyalariga mos YANGI YAML sxema + Tengo skript
yozib, ISHLAYDIGAN dastur (masalan `.exe`) chiqarib bera olishi.

**Qaror — vositaga emas, konvensiyaga tikish.** Bitta AI vositasini
(Cursor yoki Antigravity yoki Claude) "rasmiy" deb belgilash RAD ETILDI —
bu bozor juda tez o'zgaradi (oy sayin yangi vosita/versiya). Buning
o'rniga: `AGENTS.md` (repozitoriy ildizi, 2026-09-05'da qo'shildi) — bu
2026 yilga kelib 60,000+ ochiq loyihada qo'llanilayotgan, KO'P vosita
(Cursor, Antigravity/Gemini CLI, Codex, Copilot, Devin, Windsurf, Aider)
o'qiydigan OCHIQ standart. Shu fayl orqali IRMOQ har qanday hozirgi YOKI
kelajakdagi AI kodlash vositasi bilan ishlay oladi — bitta brendga
bog'lanib qolmaydi. Bu qaror to'g'ridan-to'g'ri "Sintaksis — 100%
INGLIZCHA, o'z DSL yo'q" qaroriga (yuqoriga, `businesslogic` bo'limiga
qarang) mos: ikkalasi ham bir xil maqsadga xizmat qiladi — istalgan AI
vosita/model, maxsus o'rgatilmasdan ham, repozitoriyni to'g'ri tushunishi
va to'g'ri kengaytirishi.

**Website/Telegram bot va shunga o'xshash integratsiyalar — HOZIR
QURILMAYDI, lekin yo'nalish endi ANIQ.** Bularning barchasi bitta, toza
HTTP/JSON API ustiga (businesslogic + storage'dan foydalangan holda)
"yupqa klient" sifatida qurilishi kerak — IRMOQ'ning o'ziga Telegram'ga
yoki veb-saytga xos maxsus kod QO'SHILMAYDI. Bu allaqachon frozen
qatlamlash tamoyiliga (Business Logic → Metadata → Storage, neytral
interfeyslar) to'g'ridan-to'g'ri mos kengaytma — HTTP/API server hali
"Hozirgi holat"da qayd etilgan qurilmagan qatlam, bu yerda faqat uning
USTIGA nima qurilishi (ko'p mijoz, bitta backend) aniqlashtirildi.

## Sessiyalararo uzluksizlik (2026-09-05)

**Muhim cheklov:** GitHub'ga `git push` bloklangan (sessiya darajasidagi
proxy-avtorizatsiya cheklovi, bu muhitdan tuzatib bo'lmaydi — qayta
urinilmasin, agar aniq signal bo'lmasa). Bu shuni anglatadiki, **`.git`
tarixi FAQAT shu cloud sandbox konteynerida yashaydi** — konteyner
tugatilsa/qayta band qilinsa, commit tarixi YO'QOLADI. `E:\001Claude\
irmoqdev`ga sinxronlangan fayllar — faqat OXIRGI holatning tekis (flat)
nusxasi, `.git` papkasi EMAS.

**Yechim — to'liq repo arxivi:** har muhim bosqichdan keyin butun repo
(`.git` bilan birga, ~2MB) `tar czf` bilan bitta arxiv faylga
qadoqlanadi va `E:\001Claude\irmoqdev\_git_backup\irmoqdev-repo.tar.gz`
sifatida foydalanuvchi mashinasiga sinxronlanadi (`_git_backup/` repo
ICHIDA `.gitignore`da — o'z-o'ziga rekursiv kirmasligi uchun). Yangi
(xotirasiz) sessiya — jumladan quyidagi kunlik scheduled task — ishni
davom ettirishdan OLDIN:

1. Kompyuterga ulanganini tekshiradi, keyin shu arxivni (`device_bash`
   orqali, `$HOME/mnt/irmoqdev/_git_backup/irmoqdev-repo.tar.gz` kabi
   yo'lda — aniq mount nomi session kontekstidan olinadi) cloud
   workspace'ga `device_stage_files` bilan STAGE qiladi.
2. `/home/claude/irmoqdev`ga ochadi (`tar xzf`), `git log` bilan tarixni
   tekshiradi.
3. `go build ./... && go vet ./... && gofmt -l . && go test -race ./...`
   bilan holatni tasdiqlaydi (toza bo'lishi kerak — aks holda avval shuni
   tuzatadi, keyingi qadamga o'tmaydi).
4. CLAUDE.md'ning "Hozirgi holat", "Qaror qilingan dizaynlar" va
   "Deferred" bo'limlaridan ANIQ belgilangan keyingi qadamni topadi.
   Agar aniq keyingi qadam yo'q bo'lsa — TAXMIN qilinmaydi, holat
   hisobot qilinadi va to'xtaladi (`<unattended_operation>` qoidasiga
   mos).
5. Kichik-qadam intizomini davom ettiradi: implement → test → hujjat
   (CLAUDE.md/README) → commit → **arxivni qayta yaratib, qayta
   sinxronlash** (4-qadam) → alohida fayllarni ham `E:\001Claude\
irmoqdev`ga to'g'ridan-to'g'ri sinxronlash (o'qish uchun qulay
   bo'lishi uchun, arxivdan tashqari).

Kunlik scheduled task (`mcp__claude-code-remote__create_trigger` orqali
yaratilgan, LOCAL cron TOOL'lar EMAS — ular sessiya bilan birga
yo'qoladi) — yuqoridagi protokolni har kuni bir marta ishga tushiradi,
agar foydalanuvchi joriy sessiyada ishni to'xtatib qo'ygan (masalan limit
tufayli) bo'lsa ham loyiha oldinga siljib turishi uchun.

## ROADMAP.md — AI-buxgalter platformasi rejasi va Unpost/Append-Only qarorining ONGLI RAVISHDA QAYTA KO'RIB CHIQILISHI (2026-09-05)

Foydalanuvchining "Product & Architectural Directive" so'rovi bo'yicha
(faqat tahlil, kod yozilmadi) repozitoriy ildiziga `ROADMAP.md` qo'shildi
— IRMOQ'ni ochiq platforma sifatida (buxgalter/moliyachi AI chat
yordamida o'z sxemasini yozib, mustaqil `.exe` chiqarib oladi) qurish
uchun: repozitoriy tuzilishi taklifi (`documentlifecycle/`,
`accountingposting/`, `storage/sqlite/`, `cmd/irmoq-build/`, alohida
foydalanuvchi-sxema repozitoriyi), bosqichma-bosqich reja (Document
Lifecycle → AccountingRegister → SQLite → `irmoq-build` CLI → HTTP/API
ENG OXIRIDA) va buxgalterlar uchun TOR AGENTS.md namunasi. `ROADMAP.md`
o'zi — taklif/tahlil hujjati, lekin ikkita band amaliy QAROR darajasiga
ko'tarildi va shu yerda rasmiylashtiriladi:

**1. `.exe` qurish usuli — ikkalasi ham, lekin lokal CLI BIRINCHI
(2026-09-05).** `AskUserQuestion`: lokal `irmoq-build` CLI (Go
tool chain talab qiladi, serversiz, sof ochiq-manba) vs hostinglangan
build xizmati ("IRMOQ Cloud", alohida infratuzilma). Foydalanuvchi
javobi: "Иккаласи ҳам, кейинроқ ҳал қилинади" — ya'ni Bosqich D (§2.4,
lokal CLI) HOZIR qurilishi rejalashtiriladi, hostinglangan variant esa
muzlatilmaydi VA rad ham etilmaydi — kelajakdagi alohida mahsulot
qarori sifatida ochiq qoldiriladi, hozirgi yadro arxitekturasiga ta'sir
qilmaydi.

**2. Unpost va Append-Only qoidasi — AVVALGI QAROR ONGLI RAVISHDA BEKOR
QILINDI (2026-09-05).** Bu loyihaning eng muhim jarayon hodisasi: avval
muzlatilgan qoida ("registrlar qat'iy Append-Only — hujjat bekor
qilinsa DELETE/UPDATE emas, faqat storno (qarama-qarshi) harakat
yoziladi" — Sync Decision Log, `AGENTS.md` rule 8, va haqiqiy kodda
`storage.ErrAppendOnly`/`isAppendOnly()`) `AskUserQuestion` orqali
Unpost mexanizmi haqida so'ralganda ochiq zid javob berildi:
foydalanuvchi "Append-Only'ga maxsus istisno" variantini tanladi —
storno EMAS, haqiqiy DELETE. Loyihaning o'z intizomiga ko'ra ("muzlatilgan
qarorlarga zid taklif — jim o'tkazib yuborilmaydi, ANIQ belgilanadi")
zidlik ikkinchi, ANIQ ko'rsatilgan `AskUserQuestion` bilan qayta
so'raldi (Sync Decision Log matni, `AGENTS.md` rule 8 va
`ErrAppendOnly` prisedenti so'zma-so'z keltirilib). Foydalanuvchi BILA
TURIB, ONGLI RAVISHDA eski qarorni bekor qilishni tanladi: **"Ҳа,
ҳозироқ истисно билан давом этамиз."**

**Yangi, ENDI MUZLATILGAN qaror (eskisini RASMAN almashtiradi):**
registr/ledger jadvallari umumiy holda hamon Append-Only qoladi (oddiy
UPDATE/UPSERT hamon `ErrAppendOnly` bilan rad etiladi — bu qoida
o'zgarmadi), LEKIN aniq bitta operatsiya — `UnpostDocument` — endi
maxsus, tor doiradagi haqiqiy DELETE'ga ruxsat etiladi, faqat quyidagi
xavfsizlik sharti bajarilganda:

> Unpost faqat shu hujjatning har bir Movement'i tegishli (registr,
> dims) kaliti bo'yicha — shu hujjatdan KEYINGI davrda (`period`) yoki
> keyingi tartibda YANA BIROR hujjat o'sha kalitga harakat yozmagan
> bo'lsagina ruxsat etiladi. Aks holda — rad etiladi, aniq xato bilan
> ("avval quyidagi keyingi hujjatlarni bekor qiling: ..."). To'liq
> Sequence Tracker (ROADMAP.md §6.2, hali qurilmagan) talab
> qilinmaydi — tor, "shu aniq kalit bo'yicha keyin yozilganmi" so'rovi
> yetarli; avtomatik cascade unpost ATAYLAB hozircha QURILMAYDI
> (foydalanuvchi qo'lda, tartib bilan bekor qiladi).

Amalga oshirish ta'siri (ROADMAP.md §2.1/§3.1'da batafsil, hali
kodlanmagan — Bosqich A doirasida amalga oshiriladi): `storage.Tx`/
`Engine`ga hozir Delete metodi umuman yo'q — Bosqich A doirasida
`DeleteWhere` (yoki shunga o'xshash, FAQAT registr/ledger jadvallari
uchun, `recorder_id` bo'yicha filtrlangan) qo'shilishi shart. Bu o'zi
`AGENTS.md` rule 8'ning matnini ("Storage tables that are append-only
stay append-only... Don't add an UPDATE path") aniq yangilashni talab
qiladi — rule endi "UPDATE yo'q, lekin tor, sharti bog'liq DELETE
`UnpostDocument` orqali ruxsat etiladi" deb aniqlashtirilishi kerak
(bu yangilash — Bosqich A kodi haqiqatan yozilganda, "kod bilan bir
vaqtda hujjatlashtirilishi" intizomiga mos qilib bajariladi, hozir
ROADMAP.md tahlil bosqichida emas).

To'liq tafsilot, muqobil variantlar va asoslash — `ROADMAP.md` (repo
ildizi), ayniqsa §0 (halol audit), §2.1, §3.1, §3.2, §5.

## Bosqich A — Document Lifecycle: `document` paketi va storage kengaytmasi QURILDI (2026-09-05)

Yuqoridagi tahlildan keyin, foydalanuvchi so'roviga ko'ra ("Босqич A ...
ни амалга оширишни бошла"), ROADMAP.md §2.1'da rejalashtirilgan Document
Lifecycle haqiqatan kodlandi.

**Yangi paket — `document/`** (peer `posting`ga, ustidagi qatlam EMAS —
faqat `metadata`+`storage`ga bog'liq, `businesslogic`ni ham, `posting`ni
ham import qilmaydi — import sikli xavfi shu bilan yo'q qilindi):

- `Create(ctx, store, doc, header, sections) (id string, err error)` —
  header + tabel qismlarni BIR XIL tranzaksiyada yozadi. Har bir maydon
  Document.HeaderFields/TabularSections'ga qat'iy solishtiriladi (nomi,
  turi — decimal FAQAT string, AGENTS.md rule 1 shu yerda ham amal
  qiladi); noma'lum yoki yetishmayotgan maydon DARHOL rad etiladi.
- `Update(ctx, store, doc, id, header, sections) error` — FAQAT
  `posted == false` bo'lganda ruxsat beradi. Header QISMAN yangilanadi
  (optimistic concurrency bilan); har bir ko'rsatilgan tabel qismi TO'LIQ
  almashtiriladi (`DeleteWhere` + qayta `BulkInsert` — diff hisoblashdan
  ko'ra soddaroq va xatoga kam moyil, ataylab tanlangan).
- `Unpost(ctx, store, doc, id) error` — §3.1'da rejalashtirilgan xavfsizlik
  sharti bilan HAQIQIY DELETE: ushbu hujjat yozgan har bir (registr, kalit)
  uchun undan KEYIN boshqa hujjat yozmaganini (`Tx.HasLaterMovement`)
  tekshiradi (Lock()dan KEYIN, poyga holatisiz); topilsa — xato matnida
  ANIQ qaysi hujjatni (`recorder_id`) oldin Unpost qilish kerakligi
  ko'rsatiladi. Shart bajarilsa: `DeleteWhere(recorder_id=...)` har bir
  `PostRegisterDefs()` registri uchun, so'ng `posted=false` — bittа
  tranzaksiyada.

**`posting.Post()`ga integratsiya** (ROADMAP.md §2.1 band 3'da "ЕТИШМАЙДИГАН
боғлаш" deb topilgan joy TUZATILDI): muvaffaqiyatli Commit'dan OLDIN,
Movement BulkInsert bilan BIR XIL tranzaksiyada, `tx.Update(docTable,
DocumentID, {posted: true}, -1)` chaqiriladi. Bu — ikki paket (`document`
va `posting`) orasidagi YAGONA integratsiya nuqtasi; hech biri ikkinchisini
import qilmaydi.

**`storage` qatlamiga qo'shilgan yangi imkoniyatlar** (`storage.Tx`):
`Update` (Engine.Update bilan bir xil, tranzaksiya ichida), `DeleteWhere`
(Append-Only jadvalda FAQAT `recorder_id`/`recorder_type` tengligiga
toraytirilgan — `assertDeleteAllowed` orqali MAJBURIY tekshiriladi, aks
holda `ErrAppendOnly`), `HasLaterMovement` (Unpost xavfsizlik sharti,
topilgan holatda bloklovchi `recorder_id`ni ham qaytaradi). Shuningdek
`storage.Record.ID` endi bo'sh ("") bo'lishi mumkin — hujjat tabel qismi
jadvallari (kompozit `PRIMARY KEY (doc_id, line_no)`, sinтетик id yo'q)
uchun; `Engine.Insert`/`Tx.BulkInsert` shunga mos moslashtirildi. Batafsil:
`storage/README.md`.

**`AGENTS.md` rule 8 yangilandi**: UPDATE hamon append-only jadvallarga
BUTUNLAY taqiqlangan (bu qism o'zgarmadi); DELETE endi FAQAT `recorder_id`
bo'yicha, FAQAT Unpost uchun ruxsat etiladi — kengaytirish uchun yana bir
alohida, muhokama qilingan qaror kerak.

**Tekshiruv**: `go build/vet/gofmt/test -race ./...` — toza (Windows
cross-compile ham). Haqiqiy PostgreSQL'ga qarshi integratsion testlar
(`storage/postgres`: id-siz jadval Insert/BulkInsert, Tx.Update,
DeleteWhere cheklovi, HasLaterMovement; `document`: Create validatsiyasi,
Update — header patch + section almashtirish + posted bo'lsa rad etilishi,
Unpost — muvaffaqiyatli/bloklangan/allaqachon-unpost/topilmagan holatlar,
va **`TestIntegration_FullLifecycle`** — ROADMAP.md §2.1'ning o'zida
yozilgan tayyorlik mezoni: Create → Post → Unpost → tahrirlash → qayta
Post, to'liq tsikl, real DB'ga qarshi) — barchasi o'tdi.

**Hali ochiq** (ROADMAP.md'dan o'zgarmagan): to'liq Sequence Tracker
(§6.2 — Unpost'ning `period`-asosli tekshiruvini avtomatik cascade
unpost'ga aylantirar edi, hozircha ATAYLAB qurilmagan, foydalanuvchi
qo'lda, tartib bilan bekor qiladi); `Document.States` (State Machine)
bilan Create/Update/Post/Unpost'ni bog'lash; AccountingRegister posting
(§2.2); SQLite backend (§2.3); `irmoq-build` CLI (§2.4).

## Bosqich B — AccountingRegister (proводка, ikki tomonlama yozuv) QURILDI (2026-09-06)

ROADMAP.md §2.2'da rejalashtirilgan, `businesslogic`/`posting`ning o'zi
avval "ATAYLAB QURILMAGAN" deb aniq belgilagan tuynuk — endi to'liq
kodlandi. Ishlash jarayonida ikkita genuine fork foydalanuvchi bilan
`AskUserQuestion` orqali tasdiqlandi (pastga qarang).

### 1 — `businesslogic.Entry` va `entries.<Ledger>.add(...)` adapteri

`businesslogic/ledger.go` (yangi fayl) — `Entry` struct (`Ledger,
DebitAccount, CreditAccount string; SubcontoDt, SubcontoCt map[string]
string; Fields map[string]interface{}`), `validateEntryFields(ar
*metadata.AccountingRegisterDef, raw map[string]interface{}) (Entry,
error)`. Validatsiya `movements.<Register>.add(...)`ga o'xshaydi, lekin
ikkita muhim farq bilan:

- **Ikkita hisob talab qilinadi** (`debit`, `credit`) — har biri
  `metadata.ChartOfAccountsDef.Account(name)` orqali topiladi, LEAF
  (`!IsGroup`) va `IsActive` bo'lishi SHART (guruh yoki nofaol hisobga
  proводка yozib bo'lmaydi — bu Go'da qotirilgan bizness qoida EMAS,
  balki hisoblar rejasining o'zi (YAML) e'lon qilgan strukturaviy
  invariant, AGENTS.md rule 3'ga zid emas).
- **Subconto — "hammasi majburiy"** (Movement'ning "kamida bittasi"
  qoidasidan farqli): har bir hisobning `RequiredSubcontoDefs()`
  ro'yxatidagi HAR BIR subconto turi uchun ANIQ bitta qiymat berilishi
  shart (`subconto_dt`/`subconto_ct` xaritalarida), ortiqcha/kam/noma'lum
  kalit — DARHOL rad etiladi.

**Ongli dizayn qarori (muhokama qilinmagan, lekin ataylab hujjatlashtirilgan):
`debit == credit` TAQIQLANMAYDI.** Bu — bitta GL hisob ichida subconto
darajasida o'tkazma kabi qonuniy buxgalteriya andozasi; taqiqlash Go'da
qotirilgan bizness qoida bo'lar edi (AGENTS.md rule 3'ga zid). Cheklov
kerak bo'lsa — bu foydalanuvchi darajasidagi Tengo skriptining o'zi
(`reject(...)`) orqali qo'shiladi, ядрода emas.

`businesslogic/adapter.go` — `entriesNamespace`/`ledgerHandle`/
`newEntriesGlobal` (mavjud `movementsNamespace`/`registerHandle`/
`newMovementsGlobal`ga aynan mos naqsh, faqat `reg.AccountingRegister(name)`ga
bog'lanadi). `run.go` — `RunResult.Entries []Entry` qo'shildi, `entries`
global sifatida `Run()`ga ulandi. `businesslogic/ledger_test.go` — ~20
test (valid provodka, guruh/nofaol hisob rad etilishi, subconto
yetishmasa/ortiqcha bo'lsa/kerak bo'lmasa xato, debit==credit ruxsat
etilishi, Movement va Entry bir skriptda birga ishlashi).

### 2 — Chart of Accounts identity: deterministic UUID + seed (AskUserQuestion #1)

**Aniqlangan tuynuk:** `ledger_<Nom>` jadvalining `debit_account`/
`credit_account` ustunlari `chart_<Nom>.id`ga UUID FK, lekin skript
hisoblarni YAML'dagi barqaror `AccountDef.Name` orqali ataydi — `chart_
<Nom>` qatorlarini YAML'dan to'ldiradigan HECH QANDAY mexanizm yo'q edi.

**AskUserQuestion orqali tanlangan yechim: "Deterministic UUID + seed
qadami"** (muqobillar — "Ledger FK'ni Name'ga o'tkazish" va "hozircha
to'xtatish" — RAD ETILDI):

- `metadata/accounting.go`: `ChartOfAccountsDef.AccountID(accountName
string) uuid.UUID` — `uuid.NewSHA1(namespace, chart.Name+"/"+
accountName)` — HECH QANDAY DB round-trip'siz, seeder VA posting yozuvchi
  TOMONIDAN BIR XIL formula bilan mustaqil hisoblanadi.
- `storage/postgres/seed.go` (yangi fayl): `SeedChartOfAccounts`/
  `SeedAllChartsOfAccounts` — idempotent `INSERT ... ON CONFLICT (id) DO
UPDATE`, parent-first topologik tartibda (`parentFirstOrder`, Kahn-style).
  `cmd/irmoqdemo/main.go`ga ulandi (`ApplyDDL`dan keyin avtomatik seed).
- **Qabul qilingan cheklov** (hujjatlashtirilgan, `seed.go`da): YAML'da
  `AccountDef.Name`ni o'zgartirish YANGI UUID beradi (hash input
  o'zgargani uchun) — eski qator "yetim" (orphaned) qoladi, avtomatik
  o'chirilmaydi (zararsiz, lekin eskirgan holda qoladi).

### 3 — `Document.PostLedgers`/`PostLedgerDefs()` — yangi, alohida metadata maydoni

**Ishlash jarayonida aniqlangan ikkinchi tuynuk:** `Document.
PostRegisters`/`PostRegisterDefs()` FAQAT oddiy `RegisterDef`larga
bog'langan edi — `AccountingRegisterDef` uchun ekvivalent ruxsat
mexanizmi yo'q edi, bu esa `posting.validatePostLedgers` (pastga
qarang) ishlashi uchun SHART edi.

Yechim — SEPARATE maydon (`PostRegisters`ga birlashtirilmaydi): `metadata/
types.go`ga `DocumentDef.PostLedgers []string` + unexported `postLedgers
[]*AccountingRegisterDef` + `PostLedgerDefs()` accessor; `metadata/
loader.go`ga `post_ledgers` YAML kaliti, `link()`da `reg.
AccountingRegisters`ga hal qilish. Nima uchun alohida: nomlar FAQAT o'z
`kind`i ICHIDA global unikal (`claim()`, `kind+"."+name`) — "Stock" nomli
Register VA "Stock" nomli AccountingRegister bir vaqtda mavjud bo'lishi
mumkin, ular ikki butunlay boshqa Tengo adapteriga (`movements.X` vs
`entries.X`) bog'lanadi.

### 4 — `posting.Post()` integratsiyasi

`posting/post.go`: `Result.Entries []businesslogic.Entry` qo'shildi.
`postAttempt` `res.Entries`ni `validatePostLedgers(in.Document, res.
Entries)` orqali tekshiradi (`validatePostRegisters`ning ledger tengdoshi).
Qulflash — register VA ledger kalitlari BITTA `tx.Lock()` chaqiruvida
(`storage.Tx.Lock`ning "barcha kerakli kalitlar bitta chaqiruvda" shartiga
mos, aks holda ikki alohida chaqiruv teskari tartibda mos kelib deadlock
xavfi tug'dirar edi): `lockKeysForLedgers` har Entry'dan IKKITA LockKey
hosil qiladi (debit va credit hisob uchun alohida, subconto ATAYLAB
kalitga kiritilmaydi — ortiqcha, lekin zararsiz qulflash), `ledger:`
prefiksi bilan (`ledgerLockPrefix`) — Register/AccountingRegister nom
to'qnashuvidan advisory-lock darajasida ajratish uchun. `buildLedgerRecords`
— Entry'larni ledger bo'yicha guruhlab, `chart.AccountID(name)` orqali
UUID FK'ga, `marshalSubconto` orqali kanonik JSON matnga aylantiradi,
so'ng ledger nomi bo'yicha alifbo tartibida `tx.BulkInsert(ledger_<Nom>,
...)`.

**Ataylab hali qurilmagan** (hujjatlashtirilgan, `lockKeysForLedgers`
doc-izohida): ledger-balansga asoslangan prefetch/micro-check — hozircha
FAQAT Deterministic Lock Ordering ta'minlanadi, registrlardagi Smart
Retry ledger uchun HALI yo'q ("printsip bir xil" talabiga mos, lekin
haqiqiy balans tekshiruvi — kelajakdagi ish).

Tekshiruv: `posting/post_ledger_integration_test.go` (yangi, haqiqiy
PostgreSQL'ga qarshi) — `TestIntegration_PostDocument_WritesLedgerEntries`
(AccountName -> AccountID tarjimasi to'g'ri, hujjat posted=true),
`TestIntegration_PostDocument_LedgerNotInPostLedgers_Rejected`
(`validatePostLedgers` hech narsa yozmasdan rad etadi).

### 5 — `document.Unpost` kengaytmasi: `HasLaterLedgerEntry` (AskUserQuestion #2)

**Aniqlangan uchinchi tuynuk:** `document.Unpost`ning mavjud xavfsizlik
mexanizmi (`storage.Tx.HasLaterMovement`) `RegisterTable`ga va registr
shaklidagi (bitta o'lchov to'plami) ustunlarga qattiq bog'langan edi —
`ledger_<Nom>`ning ASIMMETRIK tuzilishiga (bitta qator debit VA credit
hisobga, har birining o'z subconto ustuniga tegishli) butunlay mos
kelmaydi.

**AskUserQuestion orqali tanlangan yechim: "To'liq HasLaterMovement
kengaytmasi hozir qurilsin"** (muqobillar — "oddiy o'chirish,
tekshiruvsiz" va "hozircha Unpost'ga tegmaslik" — RAD ETILDI):

- `storage/types.go`: `Tx.HasLaterLedgerEntry(ctx, checks
[]LaterLedgerEntryCheck) ([]LaterMovement, error)` (natija turi
  `HasLaterMovement`dagi bilan BIR XIL — qayta ishlatiladi), `
LaterLedgerEntryCheck{Ledger, Account (AccountID UUID matni, AccountDef.
Name EMAS), Subconto map[string]string, AfterPeriod, ExcludeRecorderID}`.
- `storage/postgres/postgres.go`: `pgTx.HasLaterLedgerEntry` — SQL:
  `((debit_account = $1 AND subconto_dt = $2::jsonb) OR (credit_account =
$1 AND subconto_ct = $2::jsonb)) AND recorder_id <> $3 AND period > $4`
  — subconto tengligi PostgreSQL JSONB'ning STRUKTURAVIY tengligiga
  tayanadi (Go tomonidagi kalit tartibi ahamiyatsiz).
- `document/document.go`, `Unpost()`: yangi 1.5-qadam — har bir `doc.
PostLedgerDefs()` uchun shu hujjat yozgan `ledger_<Nom>` qatorlarini
  o'qib, HAR BIR qatordan IKKITA "tegilgan tomon" (debit va credit,
  o'z subconto'si bilan) chiqaradi, `AccountID -> AccountDef.Name`
  (`chart.Accounts` xaritasidan qurilgan teskari xarita) orqali qulflash
  kalitini `posting.lockKeysForLedgers`dagi BILAN BIR XIL granulyarlikda
  (faqat hisob nomi, subconto'siz) quradi — **bu MUHIM**: agar Post() va
  Unpost() bir xil real hisob uchun turli matn ko'rinishidan (nom vs UUID)
  advisory-lock raqamini hisoblasa, ikkalasi bir-birini HAQIQATDA
  bloklamay qolar edi (advisoryLockKey — Register+"|"+Key.Hash() matnini
  hash qiladi). Xavfsizlik tekshiruvi esa (`HasLaterLedgerEntry`) — nozik
  granulyarlikda, (ledger, AccountID, subconto) bo'yicha alohida. Qulflash
  VA tekshiruv registr bilan BITTA `tx.Lock()`/ketma-ket chaqiruvda.
  DELETE — 4.5-qadam, `tx.DeleteWhere(ledger_<Nom>, recorder_id=...)`,
  registr DELETE bilan bir xil tranzaksiyada.
- `ledgerLockPrefix = "ledger:"` konstantasi `document` paketida ALOHIDA
  e'lon qilingan (`posting`dagi bilan bir xil qiymat, lekin paketlar
  bir-birini import qilmaydi — import sikli xavfini yo'q qilish uchun,
  `document` na `businesslogic`ni, na `posting`ni import qilmaydi degan
  Bosqich A qaroriga mos). Ikkalasi HAM bir xil qiymatga ega bo'lishi
  SHART — bu invariant kod-sharh orqali aniq belgilangan.

Tekshiruv: `document/document_test.go`ga qo'shilgan
`TestIntegration_FullLifecycle_WithLedger` (Create → Post → Unpost →
qayta Post, ledger_JournalEntry to'liq tsikli) va
`TestIntegration_Unpost_BlockedByLaterLedgerDocument`
(`TestIntegration_Unpost_BlockedByLaterDocument`ning ledger tengdoshi —
ikkinchi hujjat bir xil hisobga KEYINROQ yozgan bo'lsa, birinchisini
Unpost qilish rad etiladi, aniq bloklovchi `recorder_id` bilan).

**Tekshiruv (butun Bosqich B)**: `go build/vet/gofmt/test -race ./...` —
toza (Windows cross-compile ham, `CGO_ENABLED=0 GOOS=windows go build
./...`). Barcha yangi va eski testlar (`businesslogic`, `metadata`,
`storage/postgres`, `posting`, `document`) o'tdi.

**Hali ochiq** (ROADMAP.md §2.2'dan o'zgarmagan): ledger-balansga
asoslangan prefetch/micro-check (Smart Retry); `Document.States` bilan
bog'lash; SQLite backend (§2.3); `irmoq-build` CLI (§2.4); HTTP/API
(§2.5).

## Bosqich C — SQLite backend: FAQAT DDL generatsiyasi qurildi, Engine/Tx tarmoq cheklovi tufayli kutmoqda (2026-09-06)

ROADMAP.md §2.3'da rejalashtirilgan SQLite backend (`storage/sqlite/`)
ustida ish boshlangandan keyin, foydalanuvchi bilan `AskUserQuestion`
orqali ikkita muhim bosqich bosib o'tildi.

**1-savol — Bosqich B'dan keyin nima qilish kerak?** Bosqich B (yuqorida)
to'liq tugagach, foydalanuvchiga ROADMAP.md'dagi navbatdagi qadam (Bosqich
C — SQLite) hali faqat tahlil darajasida ekani va juda katta hajmli yangi
ish ekani ochiq aytildi, davom etish so'raldi. Foydalanuvchi: **"Bosqich
C'ni boshlash (SQLite backend)"** tanladi.

**2-savol — tarmoq cheklovi aniqlangandan keyin.** ROADMAP.md §2.3'da
tanlangan kutubxona — `modernc.org/sqlite` (pure Go, CGo yo'q — AGENTS.md
rule 2, "Pure Go, no CGo"ga mos, `CGO_ENABLED=0 GOOS=windows go build
./...` buzilmasligi SHART) — ish boshida DARHOL SINALDI (taxmin qilinmadi)
va TASDIQLANDI: joriy ish muhitida (cloud sandbox) bu modulni HECH QANDAY
yo'l bilan yuklab bo'lmaydi:

- To'g'ridan-to'g'ri so'rov (`https://modernc.org/sqlite?go-get=1`) —
  `403 Forbidden`, "Host not in allowlist".
- `proxy.golang.org` orqali (`GOPROXY=https://proxy.golang.org`) — xuddi
  shunday "Host not in allowlist" (bu — `lib/pq`/`tengo`/`decimal`
  o'rnatilganda ISHLAGAN `GOPROXY=direct` yo'lidan FARQLI: o'sha uchtasi
  to'g'ridan-to'g'ri GitHub'ga borgan, `modernc.org` esa GitHub emas,
  boshqa domen).
- GitHub orqali (kutubxonaning istalgan oynasi — masalan `github.com/
cznic/sqlite`, yoki hatto ALLAQACHON `go.sum`da bor `google/uuid`ning
  o'zi `codeload.github.com` orqali) — bu SESSIYADA "GitHub access to
  this repository is not enabled... Use add_repo to request access" —
  repo darajasidagi ruxsat cheklovi, `add_repo` degan vosita esa bu
  sessiyada chaqiriladigan tool sifatida MAVJUD EMAS.
- Foydalanuvchi kompyuteridagi `device_bash` orqali ham (bu — alohida,
  desktop'dagi Linux VM, ODDIY internetga ega BO'LMAGAN) — "blocked-by-
  allowlist" xatosi bilan ANIQ tasdiqlandi (tool doc-izohida ogohlantirgan
  "bir xil yoki tarroq tarmoq cheklovi" bashorati to'g'ri chiqdi).
- `gitlab.com` (modernc.org paketlarining haqiqiy manba joyi) — butunlay
  ulanmaydi (DNS/TCP darajasida, ilova darajasidagi 403 ham emas).

Bu — ANIQ, tasdiqlangan (taxmin emas) muhit cheklovi, arxitektura qarori
emas. Loyihaning o'z intizomiga ko'ra ("`go build/vet/gofmt/test -race
./...` har o'zgarishdan keyin toza bo'lishi SHART") — tekshirib
bo'lmaydigan, kompilyatsiya qilinishi ISPOTLANMAGAN kod yozish (Engine/Tx
runtime — haqiqiy `*sql.DB` ulanishi, `modernc.org/sqlite`ni import
qiladigan qism) — soxta "tayyor" taassurot qoldirar edi, bu esa loyihaning
"SINAB ANIQLANGAN fakt, taxmin emas" tamoyiliga to'g'ridan-to'g'ri zid.

Foydalanuvchiga uchta variant taqdim etildi (AskUserQuestion): (a) faqat
kutubxonaga muhtoj BO'LMAGAN qismni (DDL generatsiyasi) hozir yozish, (b)
foydalanuvchining o'zi kutubxona manba kodini yuklab, suhbatga biriktirishi
(keyin `go.mod replace` orqali lokal ulash), (c) Bosqich C'ni butunlay
keyingi (tarmoq cheklovisiz) sessiyaga qoldirib, boshqa ishga o'tish.
Foydalanuvchi **"Faqat DDL generatsiyasini yozish"**ni tanladi (tavsiya
etilgan variant).

### Amalga oshirilgan qism — `storage/sqlite/ddl.go`

`storage/postgres/ddl.go`ning bevosita tengdoshi: `metadata` va Go
standart kutubxonasidan boshqa HECH NARSAGA bog'liq emas (haqiqiy SQLite
drayveriga HAM), shuning uchun BUGUNOQ to'liq build/vet/test qilindi.
Jadval/ustun nomlash (`safeIdent`, `CatalogTable`, ...) — postgres bilan
AYNAN BIR XIL (ataylab nusxa ko'chirilgan, import qilinmagan — ikkala
backend ham bir-birining PEER'i, `posting`/`document` naqshiga o'xshab),
`TestGenerateDDL_TableNamesMatchPostgres` bilan tasdiqlangan — bitta
`metadata.SchemaRegistry` qaysi backend ishlatilishidan qat'iy nazar BIR
XIL SQL identifikatorlariga ega bo'ladi.

SQLite dialekti — PostgreSQL'dan YETTITA muhim, hammasi ataylab va
hujjatlashtirilgan farq (to'liq izoh `ddl.go`ning fayl boshida):

1. **Decimal ustunlar — qat'iy `TEXT`, HECH QACHON `NUMERIC(p,s)`/`REAL`
   emas.** Bu — ENG MUHIM band: SQLite'da ustun turi qattiq tur emas,
   "tur AFFINLIGI"ni belgilaydi — e'lon qilingan tur nomida "INT"/"CHAR"/
   "CLOB"/"TEXT"/"BLOB"/"REAL"/"FLOA"/"DOUB" so'zlaridan BIRI ham
   bo'lmasa, NUMERIC affinligiga tushadi va "10.50" kabi matnni JIM
   RAVISHDA IEEE-754 float'ga aylantiradi. Bu — AGENTS.md rule 1'ni
   ("hech qachon pul uchun float64 emas") STORAGE DARAJASIDA butunlay
   buzgan bo'lardi — shuning uchun bu band ayniqsa qattiq test qilindi
   (`ddl_test.go`, `TestGenerateDDL_Structural` — DDL matnida "NUMERIC"/
   "REAL"/"DOUBLE"/"FLOAT" so'zlarining UMUMAN yo'qligini tekshiradi).
2. Timestamp ustunlar — `TEXT` (RFC3339Nano, UTC) — drayverga bog'liq
   "avtomatik" konversiyaga tayanilmaydi (hali TASDIQLANMAGAN xatti-
   harakat), Go tomonida aniq formatlanadi (runtime yozilganda).
3. Subconto (`subconto_dt`/`subconto_ct`) — `TEXT` (JSONB emas, SQLite'da
   yo'q) — kanonik JSON serialize (yozish VA so'rov ikkalasida ham bir
   xil, `posting`/`document`da ALLAQACHON qo'llanilayotgan konvensiya)
   TEXT `=` orqali to'g'ri strukturaviy tenglik beradi, GIN indeks
   tengdoshi kerak emas (hozircha funksional qidiruv yo'q).
4. FK — CREATE TABLE ICHIDA (`ALTER TABLE ADD CONSTRAINT` SQLite'da
   YO'Q), lekin SQLite forward-referensga to'liq ruxsat beradi — bitta
   bosqichli DDL generatsiyasi, postgres'ning ikki bosqichli (avval
   jadval, keyin FK) naqshidan SODDAROQ.
5. `PRAGMA foreign_keys = ON;` — har ulanishda alohida yoqilishi shart
   (runtime mas'uliyati, hali yozilmagan).
6. VARCHAR(n) uzunligi SQLite'da tekshirilmaydi — ATAYLAB qabul qilingan
   backend farqi.
7. `created_at`/`updated_at`da `DEFAULT` yo'q (band 2 bilan bir xil sabab
   — runtime aniq formatlaydi).

### Testlar

`storage/sqlite/ddl_test.go` — `storage/postgres/testdata/schema`ning
O'ZINI (`../postgres/testdata/schema` orqali, nusxa ko'chirilmagan)
ishlatadi: bitta sxema ikkala backend uchun ham bir xil natija berishini
ENG QAT'IY tarzda tekshirish yo'li — postgres testdata o'zgarsa, sqlite
testlari ham avtomatik shu o'zgargan sxema ustida ishlaydi. `go build/vet/
gofmt/test -race ./...` — butun repo bo'yicha toza (Windows cross-compile
ham).

### Hali ochiq — Engine/Tx runtime (tarmoq orqali kutubxonaga kirish imkoni bo'lganda)

`storage/sqlite/README.md`da to'liq ro'yxat: `Open`/`NewEngine`,
`Insert`/`Update`/`Find`/`BulkInsert`/`DeleteWhere`/`BatchGetBalances`/
`HasLaterMovement`/`HasLaterLedgerEntry`, xato tarjimasi (`errors.go`
tengdoshi), Chart of Accounts seed (`seed.go` tengdoshi), va
`storage/postgres`ning MAVJUD integratsion test ssenariylarini SQLite
uchun takrorlash (ROADMAP.md §2.3 tayyorlik mezoni). **`Tx.Lock` uchun
tahlil qilingan (lekin hali TASDIQLANMAGAN) yo'nalish**: SQLite'da
haqiqiy parallel yozuvchilar yo'q (bitta fayl darajasidagi yozish qulfi),
demak Deterministic Lock Ordering'ning o'zi (bir nechta kalit orasidagi
tartib muammosi) SQLite uchun MAVZUSIZ bo'lishi kerak — `Lock()` NO-OP
bo'lishi kutiladi, lekin bu haqiqiy implementatsiya yozilganda tasdiqlanishi
kerak (hozircha faqat tahlil, "SINAB ANIQLANGAN" emas).

## Bosqich F — Sxema-muallif AGENTS.md namunasi (buхгалтерлар uchun, ROADMAP.md §2.6/§4) QURILDI (2026-09-06)

Foydalanuvchi bilan kelishilgan ketma-ketlik: Bosqich C (SQLite DDL)
commit/sync/backup siklidan so'ng, keyingi tabiiy nomzod sifatida Bosqich
F tanlandi — chunki u YANGI tashqi bog'liqlik talab qilmaydi (birinchi
AskUserQuestion'da muqobil variant sifatida taklif qilingan edi) va
foydalanuvchining "тухтамасдан давом этавер кунлик лимит тугагунча"
ko'rsatmasiga ko'ra alohida tasdiq so'ralmadi.

### Nima qurildi

Yangi fayl: **`cmd/irmoqdemo/schema/AGENTS.md`** — repo ildizidagi
`AGENTS.md`dan TUBDAN farqli auditoriya uchun: Go kontribyutor emas,
faqat YAML/Tengo yozadigan buхгалтер/moliyachi uchun. Muhim me'moriy
qaror: bu fayl ROADMAP.md §4'dagi abstrakt andozani so'zma-so'z
ko'chirmadi — uni `cmd/irmoqdemo/schema/` papkasining O'ZIGA, mavjud,
ishlaydigan namuna fayllar (`catalogs/units.yaml`, `catalogs/items.yaml`,
`registers/stock.yaml`, `documents/sale.yaml`) yoniga joylashtirdi,
chunki bu papka aslida allaqachon "foydalanuvchi sxema repozitoriysi"
namunasi edi — endi u AI qoidalari bilan birga to'liq juftlik hosil
qiladi. `metadata/loader.go`ning `.yaml`/`.yml`dan boshqa kengaytmani
e'tiborsiz qoldirish xatti-harakati tekshirildi (`fs.WalkDir` +
kengaytma filtri) — `AGENTS.md`ning shu papkada turishi `go:embed
schema` orqali ichga o'ralsa ham sxema yuklashga (`metadata.LoadFS`)
HECH QANDAY ta'sir qilmasligi tasdiqlandi (`go build ./cmd/irmoqdemo &&
./irmoqdemo` ishga tushirilib tekshirildi).

Mazmuni (8 ta qat'iy qoida): decimal-only pul/miqdor; Tengo
arifmetikasida `decimal(...)` ikkala tomon; `movements.<Registr>.add`
(bitta `fieldsMap` argumenti — ROADMAP.md §4'dagi dastlabki andozadan
farqli, BU YERDA chin `businesslogic/adapter.go` imzosi asosida yozildi);
`entries.<Registr>.add({debit, credit, ...})` — Bosqich B'da qurilgan
ikki tomonlama yozuv uchun (§4'dagi andozada YO'Q edi, chunki §4
Bosqich B'dan OLDIN yozilgan); `reject(msg)` biznes qoidasi rad etish
uchun (oddiy Tengo xatosi emas); mavjud faylni namuna sifatida ochish;
ingliz-lotin nomlash talabi; `irmoq-build --schema . --check` bilan har
o'zgarishdan keyin tekshirish; yangi `kind:` qo'shishdan oldin "mavjudiga
qo'shib bo'ladimi?" savoli.

### Yon-tuzatish: `documents/sale.yaml`dagi eskirgan/noto'g'ri skript

`AGENTS.md`ni yozish jarayonida `documents/sale.yaml`ning mavjud
`script_inline`sida ANIQLANDI: `movements.Stock.add(-row.quantity,
{item: row.item})` — IKKI pozitsion argument bilan chaqirilgan, holbuki
`businesslogic/adapter.go` (Bosqich B'dan oldin, asl qurilishda
qat'iylashtirilgan) FAQAT bitta `fieldsMap` argumentini qabul qiladi
("movements.%s.add(fieldsMap) 1 ta argument talab qiladi"). Bu — yangi
qaror emas, balki demo sxemaning o'zi ALLAQACHON MUZLATILGAN
`adapter.go` xatti-harakatiga mos kelmagan, e'tiborga olinmagan eski xato
edi (`posting`/`businesslogic` hali qurilmagan paytda yozilgan, hech
qachon haqiqatan ishga tushirilmagan skript). Yangi yozilayotgan
`AGENTS.md` aynan shu faylni "to'g'ri namuna" sifatida ko'rsatishi kerak
edi — shuning uchun to'g'ri chaqiruvga (`movements.Stock.add({item:
row.item, quantity: -row.quantity})`) tuzatildi va izoh ham yangilandi
(eski izoh "PostDocument orkestratsiyasi hali qurilmagan" deb da'vo
qilardi — bu ENDI noto'g'ri, chunki `posting` paketi Bosqich B'dan oldin
allaqachon qurilgan; yangi izoh buni `irmoqdemo` CLI'ning o'zi
`posting.Post()`ni chaqirmasligi bilan aniqlashtiradi). AskUserQuestion
talab qilinmadi, chunki bu mavjud, muzlatilgan `adapter.go` shartnomasiga
moslashtirish, yangi arxitektura qarori emas.

### Tasdiqlash

`go build -o /tmp/irmoqdemo ./cmd/irmoqdemo && /tmp/irmoqdemo` —
o'zgarishsiz ishladi (10 ta SQL operator generatsiya qilindi, xatosiz).
`go build/vet/gofmt -l . /test -race ./...` va `CGO_ENABLED=0
GOOS=windows GOARCH=amd64 go build ./...` — butun repo bo'yicha toza.

### Hali ochiq

Bu fayl `cmd/irmoqdemo/schema/`da — YADRO repozitoriysi ichida, demo
uchun. Haqiqiy foydalanuvchi buni O'Z sxema repozitoriysiga nusxalab
ishlatishi kerak (ROADMAP.md §4: "Bu fayl foydalanuvchi sxema
repozitoriyasida yashaydi, yadro repozitoriyida emas") — bu hali alohida
tarqatish/joylashtirish mexanizmi (masalan `irmoq-build init` kabi
skelet generatori) sifatida QURILMAGAN, ROADMAP.md §2.4 (`irmoq-build`
CLI) doirasida kelajakda ko'rib chiqiladi.

## Bosqich E — HTTP/JSON API (ROADMAP.md §2.5) QURILDI (2026-09-09)

Sessiya davomiyligi: Bosqich C (SQLite DDL) va Bosqich F (sxema-muallif
AGENTS.md) commit/sync/backup siklidan so'ng, foydalanuvchining "тухтамасдан
давом этавер кунлик лимит тугагунча" ko'rsatmasiga ko'ra, ROADMAP.md
§5'dagi navbatdagi band sifatida AVVAL Bosqich D (`irmoq-build` CLI)
ko'rilgan edi — lekin u SQLite Engine/Tx runtime'ga (Bosqich C'da tarmoq
cheklovi tufayli KUTILAYOTGAN) tayangani ANIQLANDI, shuning uchun bu haqiqiy
tanlov nuqtasi sifatida foydalanuvchiga AskUserQuestion orqali ochiq
qo'yildi: "ROADMAP.md o'zi belgilagan 'A-D tayyor bo'lmaguncha
boshlanmaydi' tartibidan chetga chiqish kerakmi?" — javob: **"Bosqich E
(HTTP/API)ni Postgres bilan boshlash"**. Ikkinchi savol — API ko'lami —
ikki variant taklif qilindi: "Kichik, to'liq vertikal kesim (Recommended)"
vs "Darhol to'liq umumiy REST qatlami"; foydalanuvchi **"Darhol to'liq
umumiy REST qatlami"**ni tanladi. Uchinchi savol — autentifikatsiya —
**"Hozircha yo'q (Recommended)"** tanlandi (AGENTS.md'dagi "yakka
buхгалтер, o'z kompyuterida" pozitsiyasiga mos).

### "To'liq REST" — investigatsiya orqali ANIQLANGAN haqiqiy qamrov

Kod bazasi tekshirilgach (SQLite blokirovkasi kabi — taxmin emas,
tasdiqlangan fakt): `storage/postgres/ddl.go`ning `GenerateDDL`si FAQAT 5
ta `kind:` turi (Catalog, Register, Document, ChartOfAccounts,
AccountingRegister) uchun DB jadvali quradi — qolgan 8 tasi
(InformationRegister, ChartOfCharacteristics, Processor,
ChartOfCalculations, CalculationRegister, Task, SubcontoType,
ChartOfAccountsMapping) uchun BUTUN kodbazada HECH QANDAY saqlash/business-
logic qatlami yo'q. Demak foydalanuvchi tanlagan "to'liq REST" AMALDA shu
5 tага cheklanadi — bu yangi cheklov emas, mavjud, tekshirilgan holat;
AskUserQuestion orqali qayta so'ralmadi (Bosqich C'dagi tarmoq blokirovkasi
bilan bir xil toifadagi fakt topilishi — "buni qurib bo'lmaydi" emas,
"buni HALI qurib bo'lmaydi, chunki poydevor yo'q").

### Nega tashqi router yo'q — YANGI tekshiruv, eski blokirovka tasdiqlandi

`curl -s -o /dev/null -w "%{http_code}" "https://proxy.golang.org/github.com/go-chi/chi/v5/@v/list"`
— 403 ("Host not in allowlist"), Bosqich C'dagi (2026-09-06) topilma bilan
bir xil, endi YANGI sana (2026-09-09) bilan qayta tasdiqlandi. Demak router
tanlovi (`net/http` stdlib, Go 1.22+dagi `"METOD /yo'l/{param}"` pattern)
tanlov emas — qattiq texnik cheklov.

### `api/` paketi — qurilish

`api/doc.go` — to'liq dizayn qarorlari (paket-darajali Go doc-izoh).
Muhim texnik topilmalar (implementatsiya paytida investigatsiya orqali
aniqlangan, taxmin qilinmagan):

1. **`posting.Input.Period`/`.Prefetch` mijozdan ANIQ so'ralishi shart** —
   `posting/post.go`ning o'z hujjatida ATAYLAB yozilgan: metadata
   darajasida "qaysi header maydon sanani bildiradi" degan construct hali
   yo'q, demak buni HTTP qatlami ham o'zi chiqarib ololmaydi. `POST
.../post` so'rov tanasi shuning uchun `period`+`prefetch`ni ANIQ talab
   qiladi (mavjud, muzlatilgan shartnomani sodiq aks ettirish, yangi
   dizayn qarori emas).
2. **Ledger "balans" so'rovi o'sha kunning o'zida (bir necha soatdan keyin)
   YOPILDI** — dastlab yozilganda `storage/postgres/postgres.go`,
   `batchGetBalances` funksiyasi `table := RegisterTable(bq.Register)`
   qattiq yozilgan edi — ledger jadvalining assimetrik (debit_account/
   credit_account) tuzilishiga mos EMAS edi, va bunday funksiya hech
   qaerda qurilmagan edi. Foydalanuvchining keyingi (bir xil kundagi)
   multi-select tanlovi bilan bu gap darhol yopildi — qarang pastda,
   "Bosqich E kengaytmasi — Ledger balans funksiyasi QURILDI".
3. **Chart of accounts — DB'dan emas, METADATA'dan o'qiladi** — hisoblar
   YAML orqali e'lon qilinadi va deploy vaqtida bir marta seed qilinadi
   (runtime'da o'zgarmaydi), shuning uchun `api/charts.go` to'g'ridan-
   to'g'ri `metadata.ChartOfAccountsDef`dan o'qiydi — DB round-trip yo'q.
4. **JSON son vs JSON matn — decimal maydonlar uchun AGENTS.md rule 1'ning
   HTTP chegarasidagi davomi**: `api/coerce.go`ning `coerceValue`si
   `TypeDecimal` uchun JSON SON (float64)ni ATAYLAB rad etadi, FAQAT JSON
   MATN qabul qiladi — aks holda mijoz JSON marshal qilishdan OLDIN
   IEEE-754 aniqlik yo'qotgan bo'lishi mumkin edi va buni Go darajasida
   keyin ushlab bo'lmaydi.
5. **Optimistic concurrency — `PUT .../catalogs/{name}/{id}` so'rov
   tanasida `"version"` MAJBURIY** (yashirin qo'shimcha `Find` bilan
   avtomatik olinmaydi) — mijoz avval `GET` bilan joriy qiymatni bilishi
   SHART, bu poyga holatlarini HTTP darajasida ham shaffof qiladi.

### Test paytida topilgan, TUZATILGAN uchta mustaqil bug (Bosqich F'dagi tuzatish TO'LIQ emas edi)

`api`ning integratsion testi (`TestIntegration_DocumentFullLifecycle`)
haqiqiy Tengo skriptini ISHGA TUSHIRIB tekshirgach, Bosqich F'da
"to'g'rilangan" deb hisoblangan `cmd/irmoqdemo/schema/documents/sale.yaml`
skriptida YANA UCHTA, mustaqil, ILGARI HECH QACHON haqiqatan ishga
tushirilmagan (shuning uchun aniqlanmagan) bug topildi va tuzatildi:

1. `for row in Document.rows` — NOTO'G'RI: `businesslogic/run.go`ning
   `Run()`i tabel qismlarini `Document.<Nom>` emas, `<Nom>`ning O'ZI
   (masalan oddiy `rows`) sifatida global qiladi. To'g'risi: `for row in
rows`.
2. `-row.quantity` (unar minus decimal ustida) — NOTO'G'RI: Tengo VM
   `OpMinus`ni FAQAT `*Int`/`*Float` uchun qotirgan, custom `Decimal`
   turi uchun HECH QANDAY unar operator yo'q (`businesslogic/decimal.go`,
   BinaryOp doc-izohi, "Unar minus HAM qo'llab-quvvatlanmaydi"). To'g'risi:
   `.neg()` metodi.
3. `row.quantity` to'g'ridan-to'g'ri arifmetikada ishlatilgan — NOTO'G'RI:
   `ScriptContext.Sections` orqali kelgan qiymat XOM MATN ("2.500"), Tengo
   `Decimal` OBYEKTI emas — arifmetikadan OLDIN `decimal(...)`
   konstruktori bilan albatta o'ralishi kerak.
4. Skript izohlari `#` bilan yozilgan edi — NOTO'G'RI: Tengo (Go-ilhomlangan
   til) FAQAT `//`/`/* */` qo'llab-quvvatlaydi (`d5/tengo/v2`, `parser/
scanner.go`), `#` "illegal character" parse xatosi beradi.

Bu to'rtta xato `go run` bilan skriptni HAQIQATAN ishga tushirib (kichik,
bir martalik `/tmp` dagi tekshiruv dasturi orqali) BIR-BIR topildi va
tuzatildi, keyin YANA ishga tushirib tasdiqlandi (`Movements:
[{Register:Stock Fields:map[item:... quantity:-2.5]}]`). **Muhim saboq
(loyihaning o'z intizomiga qo'shimcha eslatma sifatida yozib qo'yiladi):**
Bosqich F'da bu skript FAQAT statik ko'rib chiqilgan (argument soni
tuzatilgan), lekin HAQIQATAN ishga tushirilmagan edi — shuning uchun
qolgan uchta bug o'sha paytda aniqlanmay qoldi. Bu — "тekshirilmagan"
tuzatish "to'g'ri" deb da'vo qilinishi mumkin emasligini yana bir bor
ko'rsatadi (xuddi shu sabab bilan `storage/sqlite` uchun ham DDL FAQAT
kompilyatsiya qilinadigan, test qilinadigan qism sifatida qurilgan edi).

### `cmd/irmoqapi/` — ishga tushiriladigan server

`cmd/irmoqdemo`dan farqli, sxema O'RNATILMAGAN (embed qilinmagan) — `
-schema`/`-db`/`-addr`/`-apply-ddl` flag'lari orqali ISTALGAN foydalanuvchi
sxemasi bilan ishlaydi. Qo'lda tasdiqlandi: `irmoq_demo` bazasiga
`-apply-ddl` bilan ishga tushirilib, `GET /api/v1/schema` va `POST
/api/v1/catalogs/Units` haqiqiy HTTP so'rovlari bilan sinaldi — ikkalasi
ham to'g'ri javob berdi.

### Test — nima tekshirildi

`api/api_integration_test.go` — haqiqiy PostgreSQL'ga qarshi (bu sessiyada
mahalliy Postgres 16 klasteri `pg_ctlcluster 16 main start` bilan ishga
tushirilib, oldingi sessiyalarda tayyorlangan `irmoq_test`/`irmoq` login
topildi), `httptest.NewServer` orqali HAQIQIY HTTP so'rovlari bilan: 7 ta
test — schema endpoint, Catalog to'liq CRUD (eskirgan `version` bilan 409
ham), noma'lum catalog/document → 404, ChartOfAccounts o'qish, va eng
muhimi — bitta hujjat orqali BUTUN qamrovni (Catalog → Document
Create/Get → Post [registr VA ledger'ga BIR VAQTDA] → Register
Find/Balances → Ledger Find → Unpost → tekshirish) uchidan-uchiga
ishlatuvchi `TestIntegration_DocumentFullLifecycle`. Butun repo:
`go build/vet/gofmt -l . /test -race -p 1 ./...` va Windows cross-build —
toza (`-p 1` NEGA kerakligi — qarang AGENTS.md, "Build, test, verify":
bir nechta paket BITTA test bazasini ulashadi, standart paket-darajasidagi
parallellik ularning `DROP SCHEMA public CASCADE` reset'larini
poygalashtirib qo'yishi mumkin — bu ham shu sessiyada, testlar birinchi
marta `go test ./...` bilan ishga tushirilganda TOPILDI va tuzatildi).

### Hali ochiq

`api/doc.go`, "Hali ochiq" bo'limiga qarang: autentifikatsiya, qolgan 8 ta
`kind:` turi (storage/business-logic qatlami hali qurilmagan), pagination
(cursor/offset). (Ledger balans so'rovi — pastdagi bo'limda YOPILDI.)

## Bosqich E kengaytmasi — Ledger balans funksiyasi QURILDI (2026-09-09)

Bosqich E'ning "Hali ochiq" ro'yxati (yuqorida: autentifikatsiya, ledger
balans, pagination, qo'shimcha testlar) foydalanuvchiga AskUserQuestion
orqali (multiSelect) taklif qilindi — "API'ni qanday kengaytiraylik?".
Foydalanuvchi UCHTASINI HAM tanladi: **"Ledger balans funksiyasi
(Recommended), Ro'yxat endpoint'lariga pagination, Qo'shimcha test
qamrovi"** — tavsiya qilingan tartibda bajarilmoqda, birinchi bo'lib
ledger balans.

### Dizayn — `BatchGetBalances`ning ledger tengdoshi

`storage/types.go`ga ikkita yangi tur va bitta yangi `Engine` metodi
qo'shildi:

```go
type LedgerBalanceQuery struct {
    Ledger    string
    Resources []string
    Accounts  []string // AccountID (UUID matni) ro'yxati
    AsOf      *time.Time
}
type LedgerBalance struct {
    Debit  map[string]string
    Credit map[string]string
    Net    map[string]string
}
// Engine interfeysiga qo'shildi:
BatchGetLedgerBalances(ctx, q LedgerBalanceQuery) (map[string]LedgerBalance, error)
```

**Tx'da SIBLING ATAYLAB YO'Q** — `BatchGetBalances`dan farqli. Sabab:
`posting/post.go`ning `lockKeysForLedgers` doc-izohi ledger uchun
prefetch/micro-check mexanizmini ATAYLAB qurmaslikni tasdiqlaydi (ROADMAP.md
ham shunday), demak bu yangi metod tranzaksiya ICHIDA hech qachon kerak
bo'lmaydi — faqat tashqi, hisobot/o'qish maqsadida (`api` paketi).

**Arxitektura chegarasi tekshirildi va SAQLANDI**: `storage/types.go`ning
`Balance` doc-izohi "aniq arifmetika bu paketning ishi emas — Tengo
qatlamiga o'tkaziladi" deydi. Bu qoida Go-DARAJASIDAGI matn-arifmetikaga
(masalan `shopspring/decimal` chaqiruvi shu paket ichida) tegishli ekani
tasdiqlandi (grep: `shopspring/decimal` `storage`/`storage/postgres`
ichida HECH QAERDA import qilinmagan — buzilmagan). Net (Debit − Kredit)
shuning uchun Go'da EMAS, to'g'ridan-to'g'ri SQL `NUMERIC` ayirish orqali
hisoblanadi — `BatchGetBalances`ning o'zi `SUM(...)`ni SQL'da (Go'da emas)
bajarishi bilan BIR XIL pretsedent, yangi buzilish emas.

**SQL — ikkita CTE + FULL OUTER JOIN**: ledger jadvali bitta qatorda IKKI
hisobga (debit_account VA credit_account) tegishli, oddiy
`SUM(...) GROUP BY` (BatchGetBalances'dagi kabi) yetarli emas —
`storage/postgres/postgres.go`, `batchGetLedgerBalances`: `d` CTE (debit
tomon, `GROUP BY debit_account`) va `cr` CTE (kredit tomon, `GROUP BY
credit_account`), so'ng `FULL OUTER JOIN` (bironta hisob FAQAT bitta
tomonda uchragan bo'lishi mumkin — masalan sof xarajat hisobi hech qachon
kredit tomonda emas). `Accounts` filtri — `pq.Array([]string) + = ANY(
$N::uuid[])`: bu loyihada ilgari e'lon qilingan (`storage.OpIn`,
`buildWhere`), lekin HECH QAERDA ishlatilmagan naqshning BIRINCHI haqiqiy
qo'llanilishi (grep bilan tasdiqlandi: avval faqat `pq.CopyIn` bor edi).
`::uuid[]` cast ANIQ SHART — bo'lmasa PostgreSQL `pq.Array`ni `text[]` deb
qabul qilib, UUID ustuni bilan solishtirishda xato beradi (bu HAM
tekshirib ANIQLANGAN, taxmin emas — `/tmp`dagi bir martalik tekshiruv
dasturi orqali: kassa/xarajat/daromad hisoblari, ikkita provodka,
debit/kredit/net natijalar QO'LDA tasdiqlangandan keyin doimiy testga
ko'chirildi).

### HTTP endpoint — `api/ledgers.go`

`POST /api/v1/ledgers/{name}/balances` — `handleRegisterBalances` bilan
BIR XIL naqsh (`api/query.go`da `ledgerBalanceQueryRequest`/
`buildLedgerBalanceQuery`/`ledgerBalanceResultItem`/`ledgerBalanceResults`,
`balanceQueryRequest`-oilasi bilan BIR JOYDA). **`accounts` — hisob NOMI**
(masalan `"acc_cash"`), UUID EMAS — `api/charts.go`dagi `GET
/charts/{name}/{account}` bilan BIR XIL konvensiya (mijoz UUID hisoblashi
shart emas); `buildLedgerBalanceQuery` har bir nomni
`AccountingRegisterDef.Chart().Account(name)` orqali tekshiradi va
`ChartOfAccountsDef.AccountID(...)` bilan storage darajasidagi UUID'ga
aylantiradi. Noma'lum hisob nomi — 400 (validatsiya xatosi), noma'lum
ledger — 404 (`storage.ErrNotFound`).

### Test — nima tekshirildi

- `storage/postgres/postgres_test.go`,
  `TestIntegration_BatchGetLedgerBalances` — ikkita hisob (kassa, xarajat),
  ikkita provodka (turli davrlarda), Debit/Kredit/Net to'g'riligi,
  Point-in-Time `AsOf` filtri, so'ralgan-lekin-ishtirok-etmagan hisobning
  natijada UMUMAN yo'qligi (nolga teng emas), va bo'sh `Accounts` uchun
  bo'sh natija.
- `api/api_integration_test.go`, `TestIntegration_DocumentFullLifecycle`
  kengaytirildi: Post'dan keyin `POST .../ledgers/JournalEntry/balances`
  bilan acc_cash (debit, net=+150000.00) va acc_expense (kredit,
  net=-150000.00) tekshiriladi, Unpost'dan KEYIN esa ikkalasi ham
  `found: false` bo'lishi qayta tasdiqlanadi.
- `TestIntegration_LedgerBalances_UnknownLedger_404` va
  `TestIntegration_LedgerBalances_UnknownAccount_400` — validatsiya
  yo'llari.
- `posting/post_test.go`dagi `fakeStore` — `storage.Engine` kontraktini
  qondirish uchun `BatchGetLedgerBalances` qo'shildi, lekin ATAYLAB
  `panic(...)` bilan (chaqirilsa — bu `posting`ning ledger uchun
  prefetch/micro-check ISHLATMASLIK qarorini buzgan, kutilmagan yangi
  bog'liqlik degani).

Butun repo: `go build/vet/gofmt -l . /test -race -p 1 ./...` va Windows
cross-build — toza.

Hujjatlashtirish: `storage/README.md` ("Qilingan (2026-09-09):
BatchGetLedgerBalances" bo'limi + Engine kontrakti jadvali + Testlar
bo'limi), `storage/sqlite/README.md` ("Hali qilinmagan" ro'yxatiga
qo'shildi — SQLite'da `pq.Array`/`ANY` o'rniga `IN (?, ?, ...)` kerak
bo'ladi, degan eslatma bilan), `api/doc.go` (5-kind jadvalidagi eski
"YO'Q" izohi olib tashlandi, "Hali ochiq"dan bu band chiqarildi),
`api/README.md` (qamrov jadvali, yangi "Ledger balansi" misol bo'limi).

Navbatdagi ikki band (foydalanuvchining bir xil multi-select tanlovidan):
ro'yxat endpoint'lariga pagination, qo'shimcha test qamrovi.

## Bosqich E kengaytmasi — Ro'yxat pagination (offset) QURILDI (2026-09-14)

### Sessiya konteksti — birinchi marta foydalanuvchining O'Z Windows mashinasida

Bu sessiya cloud sandbox'da EMAS, to'g'ridan-to'g'ri `E:\001Claude\irmoqdev`da
(Windows 10, Go 1.26.5, git 2.55) ishladi. Foydalanuvchi ko'rsatmasi: "5
soatlik sessiya tugaguncha o'zing davom etaver, oxirida hisobot berasan" —
shuning uchun haqiqiy dizayn tanlovlarida AskUserQuestion O'RNIGA eng kichik,
qaytariladigan variant tanlanib, sababi shu yerda yozildi.

"Sessiyalararo uzluksizlik" protokoli mahalliy sharoitga moslashtirildi:
`_git_backup/irmoqdev-repo.tar.gz` repo papkasiga EMAS, sessiyaning scratchpad
katalogiga ochildi (`git --git-dir=<scratchpad>/.git --work-tree=E:\001Claude\
irmoqdev`) — foydalanuvchi papkasiga `.git` qo'shilmadi; commit'lar shu tarzda
qilinib, arxiv qayta yaratildi.

### Topilgan va tuzatilgan muammo — `go.sum`dagi noto'g'ri `lib/pq` xeshi

Birinchi `go build` `SECURITY ERROR ... checksum mismatch` bilan yiqildi:
`go.sum`dagi `github.com/lib/pq v1.10.9` IKKALA qatori (`h1:` va `/go.mod
h1:`) yuklab olingan modulga mos EMAS edi. Ko'r-ko'rona almashtirilmadi —
rasmiy `sum.golang.org/lookup` bazasi bilan TEKSHIRILDI: yuklab olingan xesh
rasmiy qiymat bilan bir xil, `go.sum`dagisi esa noto'g'ri (ehtimol cloud
sandbox'ning tarmoq cheklovi davrida qo'lda/boshqa manbadan yozilgan). Qolgan
4 ta modul xeshlari rasmiy baza bilan mos. Faqat shu ikki qator rasmiy
qiymatga tuzatildi.

### Integratsion testlar — foydalanuvchi serveriga TEGMASDAN

Mashinada `postgresql-x64-16` servisi ishlaydi, lekin login ma'lumotlari
noma'lum (parol so'raladi). Foydalanuvchi serveriga tegmaslik uchun o'rnatilgan
PostgreSQL 16 binarlari bilan scratchpad'da VAQTINCHALIK, alohida klaster
yaratildi (`initdb -A trust`, faqat `127.0.0.1:55432`, `irmoq_test` bazasi).
Natija: butun repo `go test -count=1 -p 1 ./...` — **0 ta SKIP**, barcha
integratsion testlar (storage/postgres, document, posting, api) haqiqatan
ishladi va o'tdi.

**Cheklov:** `go test -race` bu Windows mashinasida ishlamaydi — race
detector cgo + C kompilyator talab qiladi, `gcc`/`clang` o'rnatilmagan. Testlar
`-race`siz o'tkazildi; `CGO_ENABLED=0 GOOS=windows go build ./...` — toza.

### Dizayn — offset, cursor EMAS

`api/doc.go`dagi "Hali ochiq" bandi "cursor/offset" deb ochiq qoldirilgan edi.
Tanlov: **offset** (`?limit=N&offset=M`). Sabablar (batafsil — `api/doc.go`,
"Pagination"):

1. Storage kontraktiga faqat BITTA maydon (`storage.Query.Offset int`) —
   Engine/Tx interfeysi o'zgarmaydi. Keyset (cursor) esa kompozit
   `(period, id) > ($1, $2)` taqqoslashini talab qilardi — `storage.
Condition`ning hozirgi FAQAT-AND modelida ifodalab bo'lmaydi, ya'ni yangi
   kontrakt konstruktsiyasi (katta, kamroq qaytariladigan qadam).
2. SQLite backend'iga to'g'ridan-to'g'ri ko'chadi (`LIMIT -1 OFFSET N`
   nozikligi `storage/sqlite/README.md`ga yozildi).
3. "Yakka buxgalter, o'z kompyuterida" ssenariysida katta OFFSET narxi amaliy
   muammo emas. Cursor keyin alohida `cursor` parametri sifatida, `offset`ni
   buzmasdan qo'shilishi mumkin.

Javob shakli O'ZGARMADI (oddiy JSON massiv) — mavjud mijozlar/testlar
buzilmaydi. Oxiridan keyingi offset — 200 + `[]`.

### Nima qurildi

- `storage/types.go` — `Query.Offset` + doc-izoh (Offset > 0 bo'lsa OrderBy
  majburiy, to'liq tartib — chaqiruvchining ishi).
- `storage/postgres/postgres.go`, `Find` — `OFFSET N`; fail-fast: manfiy
  `Limit`/`Offset` va `OrderBy`siz `Offset` — xato (jim noto'g'ri sahifa
  o'rniga).
- `api/query.go`, `applyListFilters` — `offset` (limit bilan bir xil
  validatsiya).
- **Barqaror tartib** (bu ILGARI yo'q edi): `api/catalogs.go` — catalog
  ro'yxati umuman tartiblanmagan edi, endi `ORDER BY id` (UUIDv7 = yaratilish
  tartibi); `api/registers.go`/`api/ledgers.go` — `period` → `period, id`
  (bitta hujjatning barcha harakatlari bir xil period'ga ega — tie-breaker'siz
  sahifa chegarasi beqaror edi).

### Test — nima tekshirildi

- `storage/postgres/pagination_test.go`: `TestFind_PagingValidation` (DB'SIZ,
  `NewEngine(nil)` — tekshiruvlar SQL'dan oldin), `TestIntegration_Find_
LimitOffset` (sahifalar birlashmasi = saralangan ID'lar, oxiridan keyingi
  Offset = bo'sh, Limit'siz Offset).
- `api/query_test.go` (DB'SIZ): limit/offset/filtr tahlili, `offset=0`,
  noto'g'ri qiymatlar (`-1`, `abc`, `1.5`, bo'sh), noma'lum parametr.
- `api/pagination_integration_test.go`: catalog sahifalari (id tartibi,
  kesishmaslik, bo'sh oxirgi sahifa, manfiy offset → 400) va
  `TestIntegration_RegisterAndLedgerFind_Pagination` — ikkita hujjat BIR XIL
  period'da (3 ta harakat, 2 ta provodka) — aynan tie-breaker holatini
  tekshiradi.

Hujjatlashtirish: `storage/README.md` ("Qilingan (2026-09-14)"), `storage/
sqlite/README.md`, `api/doc.go` ("Pagination" bo'limi, "Hali ochiq"),
`api/README.md` ("Pagination" bo'limi, Testlar, Hali ochiq), `ROADMAP.md`.

Navbatdagi band (xuddi shu multi-select tanlovidan): qo'shimcha test qamrovi.

## Bosqich E kengaytmasi — Qo'shimcha test qamrovi (API) QURILDI (2026-09-14)

Foydalanuvchining 2026-09-09 multi-select tanlovidagi uchinchi (oxirgi) band.
`go test -coverprofile` bilan ANIQLANGAN bo'shliqlar (taxmin emas):
`handleDocumentUpdate` — 0% (PUT /documents UMUMAN tekshirilmagan edi),
`coerceValue` — 20% (AGENTS.md rule 1'ning HTTP chegarasidagi himoyasi —
decimal JSON SON rad etilishi — hech qachon test qilinmagan edi),
`parseQueryValue` — 11%, `parseVersion` — 28.6%, `statusFor` — 57%,
`jsonKindOf` — 0%. `api` paket qamrovi: **66.1% → 80.8%**.

Qo'shilgan fayllar: `api/coerce_test.go`, `api/response_test.go` (ikkalasi
DB'SIZ — `IRMOQ_TEST_DATABASE_URL`siz ham ishlaydi),
`api/validation_integration_test.go`. Tafsilot: `api/README.md`, "Testlar".

**Kuzatuv (o'zgartirilmadi, faqat qayd):** o'tkazilgan hujjatni `PUT` bilan
tahrirlash 400 qaytaradi — `document.Update` bu holatda sentinel xato EMAS,
oddiy `fmt.Errorf` qaytaradi, `statusFor` esa uni default 400'ga
xaritalaydi. HTTP semantikasi bo'yicha 409 Conflict (resurs holati bilan
ziddiyat) aniqroq bo'lardi, lekin bu `document` paketiga yangi sentinel xato
qo'shishni talab qiladi (`posting`dagi reject/xato farqi kabi ochiq savol) —
test joriy xatti-harakatni (400) qayd etadi.

Bu bilan 2026-09-09'dagi "API'ni qanday kengaytiraylik?" tanlovining uchala
bandi ham yopildi.

## Bosqich C — Engine/Tx: SQLite runtime QURILDI (2026-09-14)

### Nega hozir — to'siq yo'qoldi, yangi qaror emas

2026-09-06'da Engine/Tx FAQAT tarmoq cheklovi (cloud sandbox `modernc.org/
sqlite`ni yuklay olmadi) tufayli qoldirilgan, yo'nalish esa allaqachon
muzlatilgan edi (Faza 2 = SQLite, `modernc.org/sqlite`). Bu sessiya
foydalanuvchining o'z mashinasida — `proxy.golang.org` ochiq. API
kengaytmasining uchala bandi yopilgach, ROADMAP.md §5'dagi navbatdagi
bloklangan band aynan shu edi.

### Versiya tanlovi — Go direktivasini jim ko'tarmaslik

Eng yangi `modernc.org/sqlite` v1.58.0 Go 1.25 talab qiladi, `go.mod` esa
`go 1.24.7`. Versiyalar `go list -m -json` bilan tekshirildi: Go 1.24 bilan
mos eng yangisi — **v1.46.1** (v1.46.2+ — Go 1.25). `go get`dan keyin
`go 1.24.7` o'zgarmagani tasdiqlandi.

### Prototip — drayver xatti-harakati TAXMIN qilinmadi

Scratchpad'da ikkita bir martalik dastur bilan tekshirilgan faktlar (to'liq
jadval: `storage/sqlite/README.md`): `SUM(TEXT)` → float64; `decimal_*`
kengaytmasi yo'q; `BOOLEAN` → int64; `time.Time` Go `String()` ko'rinishida
yoziladi; `DECIMAL_TEXT(18,3)` e'lon qilingan turi qavslari bilan
saqlanadi va TEXT affinligini beradi; `_pragma`/`_txlock=immediate` DSN
ishlaydi; WAL'da yozuv tranzaksiyasi o'qishni bloklamaydi; xato kodlari.

### Asosiy dizayn qarorlari (foydalanuvchi "to'xtamasdan davom et" rejimida — eng kichik, qaytariladigan variantlar)

1. **Ustun o'zini tasvirlaydi**: `ddl.go` decimal uchun `DECIMAL_TEXT(p,s)`,
   vaqt uchun `TIMESTAMP_TEXT` (ikkalasi ham TEXT affinligi). Engine sxemani
   (`SchemaRegistry`) SAQLAMAYDI — Postgres Engine kabi — ustun turlarini
   `PRAGMA table_info`dan o'qib keshlaydi. Muqobil ("Engine'ga registry
   berish") konstruktor imzosini backend'lar orasida farqlantirar edi.
2. **Decimal aniqligi (rule 1)**: yozishda `StringFixed(scale)` (Postgres
   `NUMERIC(p,s)` kabi yumaloqlash + sig'imdan oshishni rad etish); yig'indi
   SQL ichida `SUM(CAST(REPLACE(col,'.','') AS INTEGER))` — kanonik shkala
   tufayli aniq int64, to'lib ketsa SQLite XATO beradi. Muqobil ("barcha
   qatorlarni Go'ga olib, shopspring bilan qo'shish") rad etildi: katta
   registrda sekin va `storage.Balance`dagi "arifmetika DB ichida"
   pretsedentidan chetga chiqardi.
3. **Decimal ustunda faqat tenglik, ORDER BY yo'q** — matn tartibi sonli
   emas; jim noto'g'ri natija o'rniga fail-fast xato.
4. **`Tx.Lock` — NO-OP**, chunki `BEGIN IMMEDIATE` (ROADMAP.md §2.3'dagi
   tahlil endi amalda tasdiqlandi: ikkinchi yozuvchi `BeginTx`da kutadi —
   `TestSQLite_BeginTx_SerializesWriters`).
5. **Faqat `Open(path)`** (Postgres'dagi `NewEngine(*sql.DB)` tengdoshi
   ATAYLAB yo'q): tashqaridan berilgan ulanishda `foreign_keys`/`_txlock`
   kafolatlanmasdi va `Lock` NO-OP'ining asosi yo'qolardi.

### Test paytida topilgan xato — DDL hech qachon haqiqiy SQLite'ga qo'llanmagan edi

`accountingRegisterDDL` FK cheklovlarini resurs ustunlaridan OLDIN yozardi →
`near "amount": syntax error`. 2026-09-06'dagi `ddl_test.go` faqat SQL
MATNINI tekshirgan. Tuzatildi (FK'lar barcha ustunlardan keyin); endi har
SQLite testi DDL'ni haqiqiy faylga qo'llaydi. Saboq Bosqich E'dagi
`sale.yaml` bilan bir xil: "matn sifatida tekshirilgan" ≠ "ishlaydi".

### Nima qurildi

- `storage/sqlite/sqlite.go` — Engine (Insert/Update/Find/BatchGetBalances/
  BatchGetLedgerBalances/BeginTx) va Tx (Lock/BatchGetBalances/BulkInsert/
  Update/DeleteWhere/HasLaterMovement/HasLaterLedgerEntry/Commit/Rollback);
  `errors.go` (xato kodlari → `storage.Err*`); `seed.go` (Chart of Accounts
  upsert, `parentFirstOrder` — postgres'dan ataylab nusxa).
- `storage/sqlite/ddl.go` — yangi tur nomlari, ledger FK tartibi tuzatildi,
  fayl boshidagi izohlar yangilandi.
- `cmd/irmoqapi` — `-backend postgres|sqlite` (standart — postgres, mavjud
  foydalanish buzilmadi). Qo'lda tasdiqlandi: `CGO_ENABLED=0` bilan yig'ilgan
  `irmoqapi.exe -backend sqlite -apply-ddl` demo sxema bilan ishga tushib,
  HTTP so'rovlarga javob berdi.
- `go.mod`: `modernc.org/sqlite v1.46.1` (+ tranzitiv modernc/x/sys).

### Test — nima tekshirildi

- `storage/sqlite/sqlite_test.go` — Postgres kontrakt ssenariylarining SQLite
  nusxasi + SQLite'ga xos himoyalar (ro'yxat: `storage/sqlite/README.md`).
  Server kerak emas, testlar HAR DOIM ishlaydi.
- `api/sqlite_integration_test.go` — API ssenariylari SQLite ustida,
  jumladan **hujjatning to'liq hayot sikli (Create → Post [registr VA
  ledger] → balanslar → Unpost)** — `posting`/`document` paketlari ikkinchi
  backend'da o'zgarishsiz ishlashi uchidan-uchiga tasdiqlandi. Buning uchun
  mavjud API testlari backend'dan mustaqil `run…(t, ts)` funksiyalariga
  ajratildi (Postgres testlari xatti-harakati o'zgarmadi).
- Butun repo: `go build/vet`, `gofmt -l .` toza, `CGO_ENABLED=0 GOOS=windows
go build ./...` toza, `go test -count=1 -p 1 ./...` haqiqiy PostgreSQL 16
  bilan — 0 SKIP, 0 FAIL. `-race` — Windows mashinada cgo yo'qligi sababli
  ishga tushirilmadi.

Hujjatlashtirish: `storage/sqlite/README.md` (to'liq qayta yozildi),
`storage/README.md`, `posting/doc.go` ("faqat PostgreSQL bilan ishlaydi"
izohi endi noto'g'ri edi), `api/doc.go`, `api/README.md`, `AGENTS.md`,
`ROADMAP.md`.

### Hali ochiq

- `irmoq-build` (Bosqich D) — to'siq olib tashlandi, lekin o'zi qurilmagan;
  `cmd/irmoqapi -backend sqlite` — serversiz binarning birinchi shakli
  (sxema hali embed qilinmaydi).
- Migratsiya va `_totals` jamlanmalari — ikkala backend'da ham yo'q.

## Bosqich D — `irmoq-build` + `standalone`: sxema → bitta dastur QURILDI (2026-09-14)

ROADMAP.md §2.4 / §3.2 A varianti (lokal CLI, allaqachon qaror qilingan).
Yagona to'siq — SQLite runtime — shu kunning o'zida olib tashlangach
boshlandi.

### Dizayn qarorlari ("to'xtamasdan davom et" rejimida — kichik, qaytariladigan)

1. **Mantiq `standalone` paketida, generatsiya qilingan kod 5 qatorli**
   (`//go:embed all:schema` + `os.Exit(standalone.Main(schemaFS, "schema"))`).
   Sabab: generatsiya qilingan kod testlanmaydi; paket esa oddiy Go testlari
   bilan tekshiriladi. Yangi top-level paket — yangi `kind:` emas, yangi
   arxitektura yo'nalishi ham emas (§2.4'da tasvirlangan CLI'ning ichki
   tuzilishi).
2. **Vaqtinchalik modul `replace` bilan lokal yadroga** + yadroning
   `go.sum` nusxasi + `GOFLAGS=-mod=mod`, `GOWORK=off`, `-trimpath`
   (foydalanuvchi yo'llari binarga yozilmaydi), `CGO_ENABLED=0`.
   `--backend` flag'i YO'Q — Bosqich D'ning maqsadi serversiz dastur.
3. **Standart manzil `127.0.0.1:8080`** — API'da autentifikatsiya yo'q
   (2026-09-09 qarori "hozircha yo'q"), tarmoqqa jim ochilmasligi uchun.
4. **Birinchi ishga tushishda** DDL + seed + `irmoq_meta.schema_version`
   (`reg.Version`); xato bo'lsa chala fayl o'chiriladi. **Keyingi ishga
   tushishda** versiya solishtiriladi: boshqa sxema bilan yaratilgan yoki
   begona SQLite fayli — ANIQ xato bilan rad etiladi (migratsiya yo'q; eski
   jadvallar ustida yangi sxema tushunarsiz SQL xatolariga yoki jim
   nomuvofiqlikka olib kelardi). Bu — realistik holat: buxgalter sxemani
   o'zgartirib qayta yig'adi.
5. Buxgalter `cmd/irmoqdemo/schema/AGENTS.md`dagi 8-band mavjud bo'lmagan
   ".exe'ning -check rejimi"ni va'da qilardi — haqiqiy buyruqqa tuzatildi,
   9-band (yig'ish va sxema o'zgarganda nima bo'lishi) qo'shildi.

### Test — nima tekshirildi

- `standalone/standalone_test.go` — yangi fayl → API ishlaydi → to'xtatish →
  qayta ishga tushirish (DDL qayta qo'llanmaydi, ma'lumot saqlangan);
  o'zgargan sxema rad etiladi; noto'g'ri sxemada fayl yaratilmaydi; begona
  SQLite fayli rad etiladi.
- `cmd/irmoq-build/main_test.go` — `go.mod` tahlili (CRLF bilan ham), yadro
  qidirish, modul tayyorlash (`.git`/nuqtali fayllar nusxalanmaydi), `-check`
  (demo sxema o'tadi, noto'g'ri sxema — xato), va **uchidan-uchiga**: demo
  sxemadan HAQIQIY dastur yig'iladi (~18s), ishga tushiriladi, `GET
/api/v1/schema` javobi tekshiriladi (`-short`da o'tkazib yuboriladi).

### Sessiyalararo uzluksizlik — yangi saboq (2026-09-14)

Mahalliy sessiyada `_git_backup/irmoqdev-repo.tar.gz` scratchpad'ga (`%TEMP%`
ichida) oddiy `tar -xzf` bilan ochilgan edi — tar fayllarning ASL
(avgust/sentabr) sanalarini tiklaydi va taxminan bir soatdan keyin Temp
tozalovchisi aynan shu "eski" fayllarni (`HEAD`, `config`, eski obyektlar)
o'chirib yubordi; bugun yaratilgan obyektlar omon qoldi. Tiklandi: asl arxiv
`tar -xmzf` (`-m` — sanalarni tiklamaslik) bilan qayta ochildi, omon qolgan
bugungi obyektlar ko'chirildi, `git fsck` — toza, hech bir commit
yo'qolmadi. **Qoida:** arxivni `%TEMP%`ga ochganda HAR DOIM `tar -xmzf`
ishlating va har commitdan keyin arxivni DARHOL qayta yarating.
Arxivlar: `irmoqdev-repo.tar.gz` (joriy), `irmoqdev-repo.prev-516bdf5.tar.gz`
(bu sessiyadan oldingi holat).

## Hujjat holati va xato semantikasi: qayta Post ikkilanishi TUZATILDI, reject → 422, holat ziddiyatlari → 409 (2026-09-14)

### Qayta hosil qilingan ma'lumotlar yaxlitligi xatosi

`api/state_integration_test.go` avval (tuzatishdan OLDIN) yozildi va SQLite
ustida ishga tushirildi: o'tkazilgan hujjatga ikkinchi `POST .../post` —
**200**, registr harakatlari **2 ta**, provodkalar **2 ta**. Sabab:
`posting.postAttempt` hujjatning `posted` holatini umuman tekshirmas edi,
`posted=true` yozuvi esa `expectVersion = -1` (tekshiruvsiz) edi. Bu —
API'ning o'zidan ochiq (mijoz tugmani ikki marta bossa yetarli).

### Tuzatish — mavjud naqshlar ichida, yangi kontraktsiz

- **`posting`, 0-qadam**: skript va prefetch'dan OLDIN hujjat qatori
  `store.Find` bilan o'qiladi: yo'q → `storage.ErrNotFound`; `posted=true`
  → **`posting.ErrAlreadyPosted`** (skript ishga tushmaydi, hech narsa
  yozilmaydi). O'qilgan `version` 6.5-qadamda `tx.Update(posted=true)`ga
  beriladi — parallel ikkinchi Post/tahrir `storage.ErrStaleState` oladi va
  Rollback bo'ladi (poyga varianti ham yopildi). Bu holat Smart Retry
  QILINMAYDI: `Input.Header/Sections` chaqiruvchidan kelgan, hujjat
  o'zgargan bo'lsa eskirgan. Bu `document.Unpost`dagi (find → tx.Update(
  version)) naqshning o'zi.
- **1C'dagi "qayta o'tkazish"** (Unpost + Post bir amalda) — ATAYLAB
  qurilmadi (autonom rejimda eng kichik, ma'lumot o'zgartirmaydigan
  variant — rad etish); chaqiruvchi avval Unpost qiladi.
- **`businesslogic.ErrRejected`**: `reject(msg)` xatosi uni `%w` bilan
  o'raydi (matn o'zgarmadi). Tengo VM (`"Runtime Error: %w"` — modul
  keshidagi `vm.go`dan tekshirildi), `Run` va `posting` ham `%w` bilan
  o'raydi — `errors.Is` zanjir oxirida ishlaydi. `reject()`ning noto'g'ri
  chaqiruvi — dasturiy xato, ErrRejected emas. Bu `api/response.go` va
  `posting/doc.go`da "hozircha farq yo'q" deb ochiq qoldirilgan bandni yopdi.
- **`document`**: `ErrAlreadyPosted`, `ErrNotPosted`, `ErrLaterDocumentExists`
  (xato matnlari aynan avvalgidek — `%w` bilan joyiga qo'yildi).
- **`api/response.go`, `statusFor`**: `ErrRejected` → 422 (xuddi
  `ErrInsufficientStock` kabi business qoida), barcha holat ziddiyatlari →
  409; qolgan hammasi hamon 400.

### Testlar

- `api/state_integration_test.go` — qayta Post (409, harakat/provodka soni
  1), `reject` (422, harakat yo'q, `posted=false`), o'tkazilmaganini Unpost
  (409), keyingi hujjat bloklagan Unpost (409, xabarda bloklovchi id, tartib
  bilan esa 204) — Postgres va SQLite ikkalasida.
- `posting/posted_state_test.go` — o'tkazilgan hujjatda skript chaqirilmaydi
  va hech narsa yozilmaydi; `posted=true` yozuvi o'qilgan version bilan.
  `post_test.go`dagi `fakeStore.Find` endi hujjat qatorini modellashtiradi.
- `businesslogic/reject_sentinel_test.go` — `reject` ErrRejected, nolga
  bo'lish va `reject()`ning noto'g'ri chaqiruvi — yo'q.
- `api/response_test.go` — yangi status holatlari; `validation_integration_
test.go` — o'tkazilgan hujjatni PUT endi 409 kutadi.
- `post_ledger_integration_test.go`dagi ad-hoc `NoLedger` hujjat turi (sxemada
  va DDL'da yo'q) uchun minimal jadval/qator yaratiladi — Post endi
  skriptdan oldin hujjat qatorini o'qiydi; testning maqsadi
  (validatePostLedgers) o'zgarmadi.

Hujjatlashtirish: `api/README.md` (status jadvali), `document/README.md`,
`posting/doc.go`, `businesslogic/doc.go`.

## SQLite: `#`/`%` belgili fayl yo'li jim ravishda boshqa faylga yozardi — TUZATILDI (2026-09-14)

Bugungi yangi kodni real foydalanish sharoitiga qarshi o'z-o'zini tekshirish:
buxgalter `standalone` dasturini istalgan papkaga (kirillcha, bo'sh joyli,
maxsus belgili) qo'yishi mumkin, `.db` fayli esa dastur yonida yaratiladi.
`storage/sqlite/path_test.go` TUZATISHDAN OLDIN yozildi: kirillcha, bo'sh
joy va apostrof — muammosiz, lekin `Ҳисоб #1 (test)` papkasida `Open`
**muvaffaqiyatli qaytdi, fayl esa boshqa joyda yaratildi** — SQLite `file:`
URI'da `#`ni fragment deb qirqadi. Tuzatish: `dsn()` yo'ldagi `%` → `%25`,
`?` → `%3F`, `#` → `%23` (SQLite URI qoidasi; `%` birinchi). Test `#`, `%`
va literal `%23` ko'rinishli papkalar bilan kengaytirildi — hammasi o'tadi.

Shu tekshiruvda hujjatlashtirilgan (kod o'zgarmadi) yana bir Postgres farqi:
`uuid`/`ref` ustunlar SQLite'da TEXT — katta-kichik harfga sezgir
(`storage/sqlite/README.md`).

## `irmoq-build -check` go:embed'ga yaroqsiz fayl nomini o'tkazib yuborardi — TUZATILDI (2026-09-14)

Xuddi shu o'z-o'zini tekshirish davomida qayta hosil qilindi (repo'dan
tashqarida, demo sxema nusxasi bilan): o'zbek lotin yozuvida tabiiy
`o'lchov_birliklari.yaml` nomli fayl bilan `-check` "Sxema to'g'ri" dedi,
yig'ish esa `invalid name o'lchov_birliklari.yaml` bilan yiqildi — Go
go:embed fayl nomlarini `golang.org/x/mod/module.CheckFilePath` qoidasiga
tekshiradi (ASCII'da faqat harf/raqam va `!#$%&()+,-.=@[]^_{}~` hamda bo'sh
joy; ASCII bo'lmaganda faqat harflar; Windows qurilma nomlari va `~raqam`
qisqa nomlar taqiqlangan). Tuzatish: `checkSchema` avval `checkEmbedNames`
chaqiradi — barcha yaroqsiz nomlar yo'li bilan va yechim bilan ("apostrof
o'rniga ʻ yoki inglizcha nom") bitta xabarda. Kirillcha va `ʻ` (U+02BB)
harflari ruxsat etiladi. Buxgalter `schema/AGENTS.md` 7-bandiga eslatma.

Arxiv hajmi 1.9 MB → 0.47 MB ga tushgani tekshirildi: `git commit`dagi
avtomatik `gc` obyektlarni bitta pack'ga siqqan; `gitrepo` va arxivdan
qayta ochilgan nusxada `git fsck` toza, 32 commit — yo'qotish yo'q.

## `GET /` — bazaviy manzil 404 o'rniga endpoint'lar ro'yxati (2026-09-14)

Foydalanuvchi hisobotdan keyin `127.0.0.1:8080` "ishlamadi" dedi. Tekshiruv:
(1) sessiya oxirida barcha test serverlari to'xtatilgan, foydalanuvchi uchun
ishlayotgan dastur qoldirilmagan edi — hisobotda buni aniq aytish kerak edi;
(2) server ishlaganda ham `/`da handler yo'q edi — brauzerda bazaviy manzil
404 berardi, faqat `/api/v1/...` ishlardi. Tuzatish: `api/server.go`da
`GET /{$}` (faqat aynan `/`) — nom, izoh va endpoint'lar ro'yxati (JSON);
noma'lum yo'llar hamon 404 (`api/index_test.go`). `irmoq-build` bilan
`dist/irmoq-demo.exe` (gitignore'da) yig'ilib 8080'da ishga tushirildi va
`/`, `/api/v1/schema`, `/api/v1/catalogs/Units` so'rovlari bilan tekshirildi.

**Uzluksizlik — qoida yangilandi:** bir necha soatdan keyin Temp tozalovchisi
scratchpad'dagi deyarli HAMMA narsani (yangi sanali fayllarni ham — `tar -m`
yetarli emas) o'chirdi, git ish nusxasi yana buzildi (arxiv butun edi,
yo'qotish yo'q). Endi git ish nusxasi — `_git_backup/work/.git` (repo ichida,
lekin gitignore'dagi `_git_backup/` ostida, %TEMP%dan tashqarida):
`git --git-dir=_git_backup/work/.git --work-tree=. ...`; arxiv har commitdan
keyin shu yerdan (`tar -czf ... -C _git_backup/work .git`) qayta yaratiladi.
%TEMP%ga git nusxasini ochmang.

## InformationRegister storage + API QURILDI (2026-09-14) — 13 tadan 6-kind

Foydalanuvchi "давом этавер" dedi; ROADMAP'dagi "qolgan 8 ta kind" ichidan
eng zaruri tanlandi (multi-valyuta core andozasi `InformationRegister.
ExchangeRates`ga tayanadi, lekin uni saqlab bo'lmas edi). Asosiy dizayn
yuqorida, "InformationRegisterDef" bo'limida 2026-08-21'da qaror qilingan;
u yerda "implementatsiya vaqtida hal qilinadi" deb qoldirilganlari quyidagicha
hal qilindi (autonom — eng kichik, qaytariladigan variantlar):

1. **Jadval `info_<nom>`**; periodik — `PRIMARY KEY (o'lchovlar..., period)`
   (dizayndagi `[period, dim...]` bilan bir xil yagonalik, lekin SliceLast
   uchun indeks tartibi to'g'ri), noperiodik — `PRIMARY KEY (o'lchovlar...)`
   - `updated_at`. Barcha o'lchov/maydonlar NOT NULL (Catalog atributlari
     kabi), ref'lar FK bilan.
2. **"isAppendOnly SchemaRegistry'dan Periodic so'rashi kerak" o'rniga —
   registry'siz, storage darajasida majburlanadigan qoida**: `info_` prefiksi
   isAppendOnly'ga qo'shildi (Update/DeleteWhere → ErrAppendOnly), yangi
   `Engine.Upsert(rec, keyColumns)` FAQAT `info_` jadvallari uchun va kalitda
   `period` bo'lsa ErrAppendOnly. Natija: periodik qator faqat Insert
   (dublikat → ErrDuplicate), hech qaysi yo'l bilan qayta yozilmaydi;
   noperiodik faqat Upsert. Engine sxemani bilmasligi saqlandi.
3. **`Engine.SliceLast(SliceLastQuery{Register, Dimensions, Keys, AsOf})`** —
   korrelyatsiyali `period = (SELECT MAX(period) ... <= AsOf)` so'rovi, ikkala
   backend'da bir xil semantika (SQLite'da qat'iy formatlangan vaqt matni
   tufayli MAX/<= to'g'ri). Tx'da sibling yo'q — posting ishlatmaydi
   (`posting/fakestore_info_test.go` — panic stub).
4. **`audit_trail: true` — GenerateDDL XATOSI** (ikkala backend):
   sys_audit_log/trigger qurilmagan; audit talab qilingan registrning jim
   ravishda auditsiz ishlashi ishga tushishda rad etilishidan yomonroq.
5. **API** (`api/inforegisters.go`): `GET /api/v1/info-registers/{name}`
   (filtr/limit/offset, tartib — PK), `POST` (periodik — 201 INSERT,
   noperiodik — 200 UPSERT; javob bazadan qayta o'qilgan, decimal kanonik),
   `POST .../slice-last` (faqat periodik; noperiodikda 400). `/api/v1/schema`
   `info_registers` ro'yxatini beradi.

**Ataylab qurilmagan:** hujjat tomonidan yoziladigan (recorder'li) ma'lumot
registri (1C'da "подчинён регистратору"), noperiodik qatorni o'chirish,
periodik qatorni tuzatish (hozir faqat yangi period bilan), audit_trail.

**Testlar:** `storage/postgres/info_test.go` va `storage/sqlite/info_test.go`
(DDL, audit_trail rad etilishi, periodik Insert/dublikat/SliceLast —
joriy/AsOf/Keys/bo'sh, noperiodik Upsert/dublikat, Upsert/Update/DeleteWhere
himoyalari), `api/info_integration_test.go` (Postgres + SQLite). Testdata:
`storage/postgres/testdata/schema/information_registers/`.

Hujjatlar: `api/README.md`, `api/doc.go`, `storage/README.md`, `AGENTS.md`.

## Hujjatga bo'ysunuvchi ma'lumot registri (recorder: true) QURILDI (2026-09-14)

Foydalanuvchi so'rovi: "hujjat yozadigan registrni qurishni boshla". To'rt
haqiqiy tanlov AskUserQuestion bilan so'raldi — foydalanuvchi to'rttasida ham
tavsiya etilgan variantni tanladi:

1. **YAML**: registrda `recorder: true`, hujjatda alohida
   `post_info_registers: [Nom]` (post_ledgers naqshi; Link bosqichida registr
   mavjud VA recorder: true ekani tekshiriladi).
2. **Tengo**: alohida `records.<Nom>.add({...})` (entries kabi; Register va
   InformationRegister nomlari to'qnashmaydi). Barcha o'lchov/maydonlar
   majburiy; recorder_id/recorder_type/line_no/period — skript bermaydi.
3. **API**: recorder registrga to'g'ridan-to'g'ri `POST /info-registers/{name}`
   → 409 (`errRecorderOnly`); qatorlar faqat Post orqali yoziladi, Unpost
   o'chiradi (manbasi doim ma'lum).
4. **Unikallik**: PK o'zgarmaydi (periodik — o'lchovlar+period, noperiodik —
   o'lchovlar) — ikkinchi hujjat bir xil o'lchov(+sana) yozsa BulkInsert
   ErrDuplicate → butun Post Rollback → 409 (1C unikallik nazorati).

**Implementatsiya**: metadata (`InformationRegisterDef.Recorder`,
`DocumentDef.PostInfoRegisters/PostInfoRegisterDefs`), businesslogic
(`records.go` — `InfoRecord`, `validateInfoRecordFields`; `adapter.go` —
`recordsNamespace`; `RunResult.Records`), posting (`postAttempt` endi
`*businesslogic.RunResult` qaytaradi; 6.2-qadam — `buildInfoRecords`: period =
Input.Period periodik registrda, line*no har registr ichida; qulf/micro-check
yo'q — qoldiq yo'q; `Result.Records`), storage DDL (ikkala backend:
recorder_id/recorder_type/line_no + `idx_info*<nom>_recorder`), document.Unpost
(4.6-qadam — `DeleteWhere(recorder_id)`, `info_` prefiksi isAppendOnly'da
bo'lgani uchun mavjud recorder_id istisnosi aynan shu yerda ishlaydi;
HasLaterMovement tengdoshi ATAYLAB yo'q — ma'lumot registriga keyingi
hujjatlar "tayanmaydi", slice-last oldingi qiymatga qaytadi), API (`records`
Post javobida, GET'da recorder_id/recorder_type/line_no filtrlari).

**Testlar**: `metadata/recorder_test.go`, `businesslogic/records_test.go`,
`posting/records_test.go`, `storage/{postgres,sqlite}/recorder_ddl_test.go`,
`api/recorder_integration_test.go` (Postgres + SQLite: Post → qatorlar
recorder bilan → to'g'ridan-to'g'ri POST 409 → slice-last → takroriy
o'lchov+sana 409 va hujjat o'tkazilmagan qoladi → Unpost → narx oldingisiga
qaytadi → endi takroriy hujjat o'tadi).

Shu jarayonda foydalanuvchi so'radi: UI qachon — "ko'rmasdan poydevor
qurish muammo emasmi, interfeyssiz test qilish mantiqsiz". Javob va taklif
(schema'dan avtomatik yasaladigan, dasturning o'ziga o'rnatilgan oddiy veb-
interfeys) berildi; bu "Vue3 frontend MVP'dan tashqarida" eski qaroriga
tegadi — tasdiq bu bo'lim commit qilingandan keyin so'raldi va olindi (keyingi
bo'lim).

## O'rnatilgan veb-interfeys QURILDI (2026-09-14)

AskUserQuestion — tanlangan: "Dasturga o'rnatilgan oddiy veb-UI
(Recommended)". Rad etilgan alternativalar: alohida Vue/React frontend
(Node tulcheyni, alohida build, "bitta .exe" soddaligi yo'qoladi); hozircha
UI yo'q, faqat tayyor API test ssenariylari (dastur ko'rinmaydi). "Vue 3
frontend MVP'dan tashqarida" qarori BEKOR QILINMADI — bu yechim build
bosqichisiz va tashqi kutubxonasiz.

1. **`api/ui/`** — `index.html`, `app.js` (vanilla JS), `style.css`;
   `api/ui.go`da `go:embed`. `GET /` — sahifa, `GET /ui/{file}` — faqat oq
   ro'yxatdagi 2 fayl, Content-Type qo'lda (Windows'da `mime` reestrdan .js
   uchun text/plain olishi mumkin). Endpoint ro'yxati (avval `GET /`) —
   `GET /api/v1`.
2. **Sxemadan avtomatik**: yangi `GET /api/v1/metadata` — maydon
   turi/uzunlik/aniqlik, hal qilingan havola (`ref_kind`/`ref_name`), tabel
   qismlari (TabularOrder), `post_*`, registr turi, periodic/recorder; nom
   bo'yicha tartiblangan. `/api/v1/schema` o'zgarmadi.
3. **Yangi `GET /api/v1/documents/{name}`** — ro'yxat: faqat sarlavhalar,
   `deleted=false`, `ORDER BY id` (UUIDv7), filtr — sarlavha maydonlari +
   `posted` (+ `state`), `limit`/`offset`.
4. **CSRF** (dastur endi brauzerda ochiq turadi): `sameOriginMiddleware` —
   GET/HEAD/OPTIONS'dan tashqari so'rovda `Sec-Fetch-Site` same-origin/none
   bo'lmasa yoki `Origin` host'i `Host`ga teng bo'lmasa — 403. "same-site" ham
   rad etiladi (shu kompyuterdagi boshqa port). Brauzer bo'lmagan mijozlar
   (curl, testlar) bu sarlavhalarni yubormaydi — ta'sir yo'q.
5. **UI qoidalari**: decimal butun yo'l davomida MATN (JS Number emas); kasr
   xonalari `scale`dan ko'p bo'lsa — mijoz xatosi (bazada jim yumaloqlanmasin);
   timestamp — "devor soati" (`YYYY-MM-DDTHH:MM:SSZ`, brauzer vaqt zonasi
   siljitmaydi); `innerHTML` ishlatilmaydi; Post faqat `period` bilan
   (prefetch talab qiladigan skriptga UI hali mos emas); yangi hujjat saqlanib,
   o'tkazish xato bersa — id'li sahifaga o'tiladi (qayta bosish dublikat
   yaratmasin); registr "joriy qoldig'i" — harakatlardagi o'lchov
   kombinatsiyalari bo'yicha `balances`; spravochnik elementi nomi —
   title/name/description yoki birinchi matn maydoni; til — o'zbek lotin
   (API xato xabarlari bilan bir xil); label/i18n yo'q — maydon nomlari
   (§22 deferred).
6. **Demo sxema**: `documents/receipt.yaml` (kirim) qo'shildi — faqat Sale
   bilan qoldiq faqat manfiy bo'lardi. Sxema versiyasi o'zgardi, eski
   `dist/irmoq-demo.db` `irmoq-demo.eski-sxema-2026-09-14.db` nomiga
   ko'chirildi (o'chirilmadi).
7. `standalone` log: "brauzerda oching: http://<addr>/".

**Tekshiruv**: `api/index_test.go` (`TestUI_Routes`,
`TestSameOrigin_CrossOriginWritesRejected`), `api/metadata_test.go`,
`api/document_list_integration_test.go` (Postgres + SQLite); to'liq
379 PASS / 0 SKIP / 0 FAIL, Windows CGO=0 build OK; `node --check app.js`.
Qayta yig'ilgan demo exe ustida: headless Chrome skrinshotlari va Chrome
DevTools Protocol orqali brauzer ssenariysi — spravochnik forma orqali,
kirim hujjati (2 qator, vergulli son) → saqlash va o'tkazish → hujjat
sahifasida harakatlar → API qoldig'i → registr sahifasi → bekor qilish →
harakatlar yo'q; kasr xatosi; 409 (eskirgan versiya) formada ko'rinadi; yangi
hujjat bitta nusxada saqlanadi; konsolda JS xatosi yo'q. Bu skript repoga
KIRITILMADI (Chrome + Node talab qiladi, CI yo'q). Ma'lumot registri,
hisoblar rejasi va ledger sahifalari demo sxemada yo'q — brauzerda
sinalmagan, faqat API testlari bor.

**Hali yo'q**: prefetch va State Machine (holat o'zgartirish) UI'da,
BasedOn, UI'da pagination (hamma yozuv bitta so'rovda), hujjat/element
o'chirish (soft-delete qurilmagan), maydon label'lari, autentifikatsiya.

## Tashqi chala o'zgarishlar qaytarildi; qoldiq nazorati (1C mantiqi) QURILDI (2026-09-16)

### Boshqa vosita qoldirgan o'zgarishlar — qaytarildi

Sessiya boshida oxirgi commit'dan keyin (2026-09-14 17:11) boshqa AI vosita
qoldirgan commit qilinmagan ish topildi: i18n `synonyms` (`metadata/i18n.go`,
uz-Cyrl/uz-Latn-2026/ru/en) va `_totals` (`RegisterDef.Totals`,
`Tx/Engine.UpsertTotals`). Holati: build buzilgan (SQLite va test fake'larida
metod yo'q), `metadata/loader.go`/`types.go`da 104 ta izoh qatori mojibake'ga
aylangan, gofmt buzilgan, testlar yo'q, posting/Unpost'ga ulanmagan, Postgres
`UpsertTotals`da parametr soni xatosi, totals jadvalida `period` yo'q. Ikkala
mavzu Deferred (§22, §6.1). AskUserQuestion: **"Qaytarish, keyin davom"**.
Patch va `i18n.go` saqlandi: `_git_backup/foreign/`. Git ish nusxasida
`core.autocrlf=false` qilindi (checkout fayllarni CRLF bilan yozib, gofmt'ni
buzgan edi).

### Qoldiq nazorati

AskUserQuestion (keyingi qadam): **"Qoldiq nazorati"**. Topilgan muammo:
`prefetch` natijasi `BalanceKey.Hash()` kalitli — skript "shu tovar qoldig'i"
ni so'ray olmasdi, UI esa prefetch umuman bermasdi. Ikkinchi savol (qaysi
paytdagi qoldiq) — foydalanuvchi: **"1C'da qanday bo'lsa, shunday"**. 1C
mantiqi: operativ o'tkazish (sana bugun) — joriy qoldiq (`Остатки()`
davrsiz), nazorat skriptda (`РежимПроведения`); o'tgan sana bilan
o'tkazishda namunaviy konfiguratsiyalar tekshirmaydi (ketma-ketlik — §6.2).

- `businesslogic`: `balances.<Registr>.get(dims)` (`balances.go` —
  `BalanceReader` callback, `validateBalanceDims`: faqat balance registr,
  barcha va faqat o'lchovlar; adapter — har resurs `Decimal`, yo'q kalit —
  nol), `operative` global (`ScriptContext.Balances/Operative`).
  `businesslogic` storage'ni hamon import qilmaydi.
- `posting`: `balanceReads` (`posting/balances.go`) — o'qishlar keshlanadi,
  kalitlar Lock ro'yxatiga qo'shiladi, qulfdan keyin qayta o'qiladi (farq —
  Smart Retry). `Input.Operative`. Eski `Input.Prefetch` o'zgarmadi.
- `api`: `isOperative(period, now)` — period kun-oy-yili == serverning bugungi
  kuni ("devor soati"; kelajak sana ham operativ emas); `Server.Now` (test
  uchun); Post javobida `operative`. `reject` xatosi endi
  `*businesslogic.RejectError{Message}` (`Unwrap` → `ErrRejected`), API
  `error`ga faqat xabarni, `detail`ga to'liq zanjirni yozadi — brauzerda
  buxgalter avval `posting: Sale: ... Runtime Error ... at (main):23:13`
  ko'rardi.
- UI: sana yonida "Operativ o'tkazish" / "Operativ emas (sana bugun emas)".
- Demo `sale.yaml`: bir tovarning qatorlari yig'iladi, `if operative`da
  `balances.Stock.get` bilan tekshiriladi. Sxema versiyasi o'zgardi —
  eski `dist/irmoq-demo.db` → `irmoq-demo.eski-sxema-2026-09-16.db`.

**Testlar**: `businesslogic/balances_test.go`, `reject_sentinel_test.go`
(RejectError), `posting/balances_test.go` (yetarli/yetmaydi/operativ emas/
qulfgacha o'zgarish → retry yangi qiymat bilan/kesh),
`api/stock_control_test.go` — **demo sxemaning o'zi** ustida SQLite va
Postgres'da (ikki qatorli rad etish 422 + aniq xabar, aynan yetadi, o'tgan
sana manfiyga ketadi, kelajak sana operativ emas, manfiy qoldiqda operativ
rad etiladi), `TestIsOperative`. To'liq: `go test -count=1 -p 1 ./...` scratchpad'dagi
vaqtinchalik PostgreSQL 16 klasteri (`E:\Program Files\PostgreSQL\16\bin`,
port 55432) bilan — 0 SKIP, 0 FAIL; Windows CGO=0 build toza; `-race` —
cgo yo'q. Qayta yig'ilgan `dist/irmoq-demo.exe` brauzerda (patchright) sinaldi:
rad etish xabari toza ko'rinadi, hujjat o'tkazilmaydi; o'tgan sana bilan
o'tadi.

**Hali yo'q**: `get` sanaga (AsOf) ko'ra; bir nechta kalitni bitta so'rovda
o'qish; ledger qoldig'i uchun `get`; 1C'dagi "hujjat vaqtini joriy vaqtga
surish" (operativ rejimda) — qilinmadi, sana o'zgarmaydi.

## Hujjat raqami (`numbering:`) QURILDI (2026-09-17)

AskUserQuestion (keyingi qadam): **"Hujjat raqami"**; ikkinchi savol (raqam
qachon beriladi) — foydalanuvchi: **"Yaratilganda, 1C'dagidek"**. Ya'ni
qoralama ham raqamli, raqam UI'da darhol ko'rinadi; buning qabul qilingan
narxi — o'chirilgan/tashlab ketilgan hujjat raqami bo'sh qolishi (uzilish).
Uzilishsiz (gapless, o'tkazishga bog'langan) ketma-ketlik RAD ETILMADI —
alohida, keyingi qaror sifatida ochiq qoldirildi.

- `metadata/numbering.go` (yangi): `NumberingDef{Prefix, Length, Period}`,
  `NumberingPeriod` (none/year/month), `PeriodKey`, `Format`, `MaxLen`;
  `DocumentDef.Numbering` (nil — raqam yo'q). `loader.go`: `numbering:`
  bo'limi, standartlar (length 6, period year), validatsiya. **Davr kaliti
  raqamning O'ZIGA kiritiladi** (`SAL-2026-000012`) — aks holda yil
  almashganda raqam takrorlanib, UNIQUE cheklov buzilardi. `number` nomli
  sarlavha maydoni bilan to'qnashuv yuklashda rad etiladi; `number`
  `reservedFieldNames`ga QO'SHILMADI — raqamlash e'lon qilmagan mavjud
  sxemalarda (jumladan `api` testlarida) u oddiy, qonuniy maydon nomi.
- storage (ikkala backend): `number VARCHAR(n)/TEXT NOT NULL UNIQUE` —
  faqat `numbering:` bo'lsa; butun sxema uchun bitta `irmoq_doc_numbers
(doc_type, period_key, last_no)` hisoblagichi — faqat kamida bitta hujjat
  raqamlangan bo'lsa (pay-as-you-go). `Tx.NextNumber` — UPSERT + RETURNING;
  Engine darajasida sibling ATAYLAB yo'q (raqam doim hujjat bilan bir xil
  tranzaksiyada). `posting`ning `fakeTx`ida — panic stub.
- `document.Create`: raqam yozuvdan oldin, SHU tranzaksiyada ajratiladi;
  davr kaliti YARATISH vaqtidan (hujjatdagi "sana" maydonidan emas —
  metadata darajasida "qaysi maydon sana" konstruktsiyasi hali yo'q,
  `posting.Input.Period` bilan bir xil sabab).
- `api`: ro'yxatda `?number=` filtri, `/metadata`da `"numbered"` bayrog'i;
  `POST`da raqam berib bo'lmaydi (noma'lum maydon -> 400). Create javobi
  o'zgarmadi (`{"id":...}`) — mijoz raqamni GET bilan oladi.
- UI: hujjatlar ro'yxatida "Raqam" ustuni (eng chapda), hujjat sahifasi
  sarlavhasida `Receipt KIR-2026-000001`.
- Demo sxema: `Sale` -> `SAL-`, `Receipt` -> `KIR-`, yillik. Sxema versiyasi
  o'zgardi, eski `dist/irmoq-demo.db` -> `irmoq-demo.eski-sxema-2026-09-17.db`.

**Testlar**: `metadata/numbering_test.go` (standartlar, 6 ta validatsiya
holati, Format/PeriodKey/MaxLen, sig'maslik), `storage/sqlite/number_test.go`
va `storage/postgres/number_test.go` (opt-in DDL, ketma-ketlik, davr/hujjat
turi mustaqilligi, Rollback raqamni sarflamasligi, UNIQUE, va Postgres'da
**parallel ikki tranzaksiya serializatsiyasi** — ikkinchisi birinchisi
Commit qilguncha kutadi), `document/number_test.go` (Create raqam beradi,
raqamlashsiz hujjatda ustun yo'q, sig'masa xato va hujjat yozilmaydi),
`api/number_integration_test.go` (SQLite + Postgres, demo sxema ustida).
To'liq `go test -count=1 -p 1 ./...` — 0 SKIP, 0 FAIL; Windows CGO=0 build
toza. Qayta yig'ilgan demo exe brauzerda tekshirildi (patchright): "Raqam"
ustuni, `KIR-2026-000002` qatori, sarlavhada raqam, konsolda xato yo'q.

### Muhit saboqlari (2026-09-17)

1. **`CLAUDE.md`ni joyida (truncate qilib) qayta yozib bo'lmaydi** — yozuv
   jim ravishda bekor bo'ladi va fayl eski holatiga qaytadi (ehtimol uni
   ochiq ushlab turgan tahrirgich/sinxronizator). Qo'shib yozish (append)
   ishlaydi. Yechim: vaqtinchalik faylga yozib, keyin `os.replace`/`mv`.
2. **Bash tool'ining heredoc'ida ikkilangan teskari chiziq siqiladi**
   (matnda \\16 yozilsa, Python \16 ni ko'radi va uni chr(14) deb
   o'qiydi). Aynan shu sabab 2026-09-16 yozuvida PostgreSQL 16 bin yo'li
   ikkita boshqaruv belgisiga aylangan edi (2026-09-17'da tuzatildi).
   Kod/matnda teskari chiziq kerak bo'lsa — Write/Edit tool'idan yoki
   `chr(92)`dan foydalaning.

## O'chirish belgisi (1C: "пометка удаления") QURILDI (2026-09-18)

AskUserQuestion (keyingi qadam): **"O'chirish belgisi"**. Dizayn 1C
mantiqiga moslab, alohida savolsiz tanlandi (foydalanuvchi oldingi ikki
qarorda ham "1C'dagidek"ni tanlagan):

- **Belgi — jismoniy o'chirish EMAS**: mavjud `deleted` ustuni (DDL'da
  allaqachon bor edi) `true` bo'ladi, qator qoladi, havolalar buzilmaydi,
  belgi qaytariladi. Belgilanganlarni bazadan butunlay o'chirish (1C'dagi
  "Удаление помеченных объектов", havolalar tekshiruvi bilan) — QURILMADI.
- **O'tkazilgan hujjatni belgilash** 1C'dagidek avval o'tkazishdan
  chiqaradi — `document.Unpost` ichki `unpostDocument(..., extra)`ga
  ajratildi, `SetDeletionMark` uni `{"deleted": true}` bilan chaqiradi:
  BITTA tranzaksiya, Unpost'ning barcha xavfsizlik shartlari amal qiladi
  (keyingi hujjat bloklasa — 409, hech narsa o'zgarmaydi).
- **Belgilangan hujjatni o'tkazib bo'lmaydi**: `posting` 0-qadamda
  `posting.ErrMarkedForDeletion` (409).
- **API** (`api/deletion.go`): `POST .../catalogs/{name}/{id}/deletion-mark`
  (200, yangilangan element) va `POST .../documents/{name}/{id}/deletion-
mark` (204), tana `{"deleted": bool}` majburiy; takroriy chaqiruv xato
  emas. Ro'yxatlar standart holda belgilanganlarni yashiradi,
  `?include_deleted=true` — hammasi; belgisi yo'q ro'yxatda (registr,
  ledger) bu parametr 400 (jim e'tiborsiz qoldirilmaydi).
- **UI**: ro'yxatlarda "O'chirishga belgilanganlarni ham ko'rsatish"
  belgisi, belgilangan qator chizilgan + "O'chirishga belgilangan" belgisi;
  formalarda "O'chirishga belgilash"/"Belgini olib tashlash" (tasdiq
  so'rovi bilan; o'tkazilgan hujjatda "o'tkazishdan chiqariladi" deb
  ogohlantiradi); belgilangan hujjat tahrirlanmaydi va o'tkazilmaydi;
  spravochnik tanlovida belgilangan element yangi qiymat sifatida chiqmaydi,
  lekin eski yozuvda nomi "(o'chirilgan)" bilan ko'rinadi.
- `AGENTS.md` — 10-qoida.

**Testlar**: `api/deletion_integration_test.go` (SQLite + Postgres, demo
sxema: element belgilash/ro'yxat/include_deleted/qaytarish/takroriy/400/404;
o'tkazilgan kirimni belgilash -> posted=false + harakatlar o'chdi; belgilangan
hujjatni Post -> 409; belgini olib tashlab qayta Post; keyingi sotuv
bloklagan belgilash -> 409, bloklovchi id xabarda, hujjat va harakatlar
o'zgarmagan; qoralamani belgilash; include_deleted xatolari),
`posting/posted_state_test.go` (belgilangan hujjatda skript chaqirilmaydi).
To'liq `go test -count=1 -p 1 ./...` — 422 PASS, 0 SKIP, 0 FAIL; Windows
CGO=0 build toza. Qayta yig'ilgan demo exe brauzerda sinaldi (barcha
ssenariylar, konsolda xato yo'q).

**Muhit eslatmasi**: browser-automation skill'ining Chromium binari
(ms-playwright chromium-1243) CodeGPT kengaytmasi yangilangach yo'qoldi;
brauzer sinovi scratchpad'dagi kichik runner orqali tizimdagi Chrome
(`C:/Program Files/Google/Chrome/Application/chrome.exe`, patchright
`executablePath`) bilan o'tkazildi.

## Buxgalteriya demo + UI brauzerda sinaldi va tuzatildi (2026-09-18)

Foydalanuvchi "давом эт" dedi; qolgan ro'yxatdan buxgalteriya demo + UI
tanlandi (hisoblar rejasi va provodka UI'da bor edi, lekin brauzerda HECH
QACHON ko'rilmagan edi).

**Demo sxema** (`cmd/irmoqdemo/schema/`): `catalogs/counterparties.yaml`
(title, tin), `subconto_types/{counterparties,items}.yaml`,
`charts/main.yaml` (BHMS 21 kodlari: guruh 2900, 2910 [Items], 4010 va
6010 [Counterparties], 9020), `accounting_registers/journal.yaml`
(amount). Receipt: `supplier` endi `ref: Catalog.Counterparties`, qatorda
`price`; provodka Dt 2910 (tovar) / Kt 6010 (ta'minotchi), summa
`(qty * price).round(2)`. Sale: `customer` — ref; Dt 4010 (xaridor) /
Kt 9020. Sotilgan tovar tannarxi (9120/2910) ATAYLAB yo'q — o'rtacha
tannarx hisobi kerak. Sxema versiyasi o'zgardi, eski baza ->
`dist/irmoq-demo.eski-sxema-2026-09-18.db`.

**Brauzerda topilgan va tuzatilgan UI kamchiliklari** (skrinshot bilan
tasdiqlangan): (1) provodka jadvali ekranga sig'mas edi — Kredit, Subkonto
Kt va summa ustunlari umuman ko'rinmas edi (uzun hisob nomlari + UUID'lar);
endi Debet/Kredit'da faqat KOD, to'liq nomi `title` (sichqoncha ustida);
(2) subkonto UUID bilan chiqardi — endi spravochnik nomi (`/metadata`ga
`subconto_types` qo'shildi, UI `preloadSubcontoLabels`); (3) hujjat
havolasi `Sale …73fee738` edi — endi raqam bilan (`preloadRecorderNumbers`,
registr/ma'lumot registri/ledger sahifalarida); (4) hisoblar rejasida
"Ota hisob" `acc_29` edi — endi kod. Qo'shildi: hisoblar rejasi sahifasida
**aylanma-saldo** (1C: оборотно-сальдовая ведомость) — mavjud
`POST /ledgers/{name}/balances` orqali, faqat barg hisoblar, summalar
MATN bo'lib ko'rsatiladi (brauzerda arifmetika yo'q), saldo belgisi
bo'yicha Dt/Kt ustuniga, nol — bo'sh katak. Guruh yig'indisi — hali yo'q.

**Testlar**: `api/accounting_demo_test.go` (SQLite + Postgres, demo sxema:
kirim ikki qator, `.round(2)` — 4999.995 -> 5000.00, sotuv, to'rt hisob
bo'yicha net saldo, subkontoda xaridor, sotuvni Unpost -> 4010/9020
yo'qoladi, 2910 qoladi, hisoblar rejasi 5 hisob). Demo sxema ustidagi
eski testlar (qoldiq nazorati, raqam, o'chirish belgisi) kontragent
havolasi va narxga moslandi (`demoCounterparty`). Test yordamchisi
`testServerSQLiteDemo` hisoblar rejasini seed qilmasdi — provodka FK'ga
urilardi (faqat testdagi kamchilik, standalone seed qiladi) — tuzatildi.
To'liq `go test -count=1 -p 1 ./...` — 424 PASS, 0 SKIP, 0 FAIL; Windows
CGO=0 build toza.

**Muhit**: vaqtinchalik PostgreSQL klasteri %TEMP%da edi — Temp
tozalovchisi `postmaster.pid`ni o'chirgach server o'zini to'xtatdi
(git nusxasi bilan bo'lgan saboqning o'zi); qayta yaratildi (`pgdata2`).
Brauzer sinovi runner'i ham shu sabab bilan o'chib ketdi — qayta yozildi.

## Hisoblar rejasi — 1C modeli: oldindan belgilangan + dasturda qo'shilgan (2026-09-18) — AVVALGI QAROR ONGLI BEKOR QILINDI

**Foydalanuvchi talabi:** "план счетовни дастурда қўшиш имконияти
фундаментал ҳолатда бўлиш керак ... коробкада шу имконият бўлиш керак".
Bu 2026-09-09'dagi qarorga ("Chart of accounts — DB'dan emas, METADATA'dan
o'qiladi, runtime'da o'zgarmaydi", Bosqich E) zid edi — ziddiyat va ta'sir
(6 ta joy metadata'ga bog'liq: businesslogic tekshiruvi, posting ID
tarjimasi, document.Unpost, api charts/balances, chart jadvalida subkonto
yo'qligi, hujjat maydoni hisobga havola qila olmasligi) foydalanuvchiga
aytildi va AskUserQuestion bilan uch qaror olindi:

1. **Model** — foydalanuvchi: "ҳам предопределенный бўлиши керак ҳам
   қўшаолиши керак. Лекин пустой ҳолатда бўлмаслик керак. 1С кейс қилиб
   олавер" — 1C namunaviy konfiguratsiyasi kabi: oldindan belgilangan
   hisoblar sxemada (bo'sh hisoblar rejasi — hamon yuklash xatosi, mavjud
   qoida o'zgarmadi), buxgalter dasturda qo'shadi.
2. **Skript murojaati** — "Hujjat maydoni + kod": `ref: ChartOfAccounts.X`
   maydoni (buxgalter formada tanlaydi, `debit: header.account`) va kod
   (`debit: "9430"`); oldindan belgilanganlar nom bilan ham.
3. **Subschyot** — "Faqat guruh ostiga": barg hisob hech qachon to'satdan
   guruhga aylanmaydi, unga yozuvchi skriptlar buzilmaydi.

**Implementatsiya (qatlamma-qatlam, har biri test bilan):**

- storage: `chart_<Nom>` — `predefined`, `required_subconto` (JSON matn,
  tartib saqlanadi), `version`; `name` NULL bo'lishi mumkin (dasturda
  qo'shilgan hisob). Seed `predefined=true` va subkontoni yozadi.
- businesslogic (`accounts.go`): `AccountInfo`, `AccountResolver` (nom ->
  kod -> ID), `MetadataAccountResolver` (resolver berilmasa — faqat
  sxemadagilar, eski testlar o'zgarmadi); `Entry.DebitAccountID/
CreditAccountID`; subkonto talabi endi nomlar ro'yxatidan.
- posting (`accounts.go`): `dbAccounts` — hisoblar bazadagi jadvaldan (bir
  urinishda bir marta), `NewAccountResolver` (api uchun), provodka va
  **qulf kaliti hisob ID'si bilan** (`entryAccountID`); `document.Unpost`
  qulf kaliti ham ID'ga o'tdi (avval metadata orqali ID -> nom qilinar
  edi — dasturda qo'shilgan hisobda nom yo'q; ikkalasi bir xil bo'lishi
  SHART).
- metadata: `resolveRef` — `ChartOfAccounts.X`, `FieldDef.RefChartOfAccounts`;
  ikkala DDL'da FK `chart_<Nom>`ga; `/metadata`da `ref_kind: "chart"`.
- api (`charts.go` qayta yozildi): ro'yxat/olish bazadan (nom, kod yoki
  ID), `POST /charts/{name}`, `PUT /charts/{name}/{account}` (faqat
  dasturda qo'shilgan; `errPredefinedAccount`, `errAccountCodeExists` ->
  409), ledger balansi resolver orqali.
- UI: hisoblar rejasida "+ Yangi hisob" (ota hisob tanlovida faqat
  guruhlar, subkonto belgilari), "Turi" ustuni, qo'shilgan hisobni
  tahrirlash/nofaol qilish, oldindan belgilangan — faqat ko'rish;
  hujjatda hisob tanlash (faqat barg va faol), ko'rinishda "kod nom";
  aylanma-saldo hisob ID'si bilan so'raydi.
- Demo sxema: `9400` guruh + `9410`, `9420`; yangi `documents/expense.yaml`
  (Xarajat, `XAR-`): hisob formada tanlanadi, Dt tanlangan / Kt 6010.
- `AGENTS.md` — 11-qoida; buxgalter `schema/AGENTS.md`ga izoh.

**Testlar**: `api/chart_accounts_test.go` (SQLite + Postgres: qo'shish,
barg ostiga/takroriy kod/noma'lum subkonto/bo'sh kod/noma'lum ota rad
etilishi, ro'yxatda ikki tur, kod bilan olish, hujjat maydoni orqali
provodka qo'shilgan hisobga, skript kod bilan, balans kod bilan, guruh
hisobga provodka rad etilishi, oldindan belgilanganni tahrirlash 409,
tahrirlash va eskirgan version 409, nofaol hisobga provodka rad etilishi,
Unpost, mavjud bo'lmagan hisob ID'si bilan hujjat yaratilmasligi).
To'liq `go test -count=1 -p 1 ./...` — 426 PASS, 0 SKIP, 0 FAIL; Windows
CGO=0 build toza. Brauzerda (tizimdagi Chrome): hisob qo'shish, takroriy
kod xatosi, xarajat hujjatida tanlash va o'tkazish (`XAR-2026-000001`, Dt
9430 / Kt 6010), aylanma-saldo, oldindan belgilangan — faqat ko'rish,
tahrirlash va nofaol qilingach tanlovdan chiqishi — hammasi ishladi.

**Hali yo'q**: hisobni o'chirish (hozir `is_active=false`); dasturda
qo'shilgan hisobning subkontosi va guruh/barg turini tahrirlash;
oldindan belgilangan hisob sarlavhasini dasturda o'zgartirish (1C'da
mumkin); sxemadan hisob olib tashlansa bazadagi eski qator "yetim" qoladi
(2026-09-06 seed cheklovi o'zgarmadi).

## Konfigurator — sxema muharriri (Monaco, CDN) QURILDI (2026-09-18)

Foydalanuvchi so'rovi (boshqa "irmokdev" nomli, React/Svelte + Monaco +
o'z DSL + tashqi `onebase` repozitoriyasi asosidagi loyiha uchun yozilgan,
umumiy shablon ko'rinishidagi katta prompt) IRMOQ'ning bir nechta
MUZLATILGAN qarori bilan zid edi: (1) Vue3/Node frontend — MVP'dan
tashqarida, 2026-09-14'da ataylab build-bosqichisiz vanilla JS + go:embed
tanlangan; (2) vizual skripting/low-code — MVP'dan tashqarida (§13, §18);
(3) skript tili — Tengo, "o'z DSL UMUMAN qurilmaydi" (2026-09-05
muzlatilgan); (4) metadata manbai — YAML fayl, GUI-JSON emas; (5) tashqi
`ivanarama/onebase` repozitoriyasi — bu loyiha tarixida hech qachon
muhokama qilinmagan manba. Bular AskUserQuestion orqali aniq aytildi.

Foydalanuvchi javobi ikki bosqichda keldi: avval "1С конфигуратор каби
конфигуратор булишини бошидан билмас эдингми?" — bu KONSEPSIYANING o'zi
(sxema muharriri, "AI-agentlar uchun ochiqlik" bo'limida, 2026-09-05,
allaqachon eslatilgan) rad etilmaganini, faqat TEXNIK TANLOVLAR (Node,
yangi DSL, tashqi repo) zid ekanini tasdiqladi. Keyin, kod muharriri
haqida: **"Monaco кушавер!"** — aniq, ochiq ko'rsatma.

**Yakuniy yechim (ikkalasini ham saqlaydi):**

- **Konfigurator** — mavjud o'rnatilgan veb-UI'ning KENGAYTMASI (yangi
  `GET /configurator`, `ui/configurator.{html,js,css}`, bir xil `go:embed`
  naqshi), lekin `standalone`dan ALOHIDA sahifa/rejim: FAQAT `cmd/irmoqapi
-schema <papka>` bilan ishlaydi (haqiqiy disk papkasi kerak — yozish
  uchun). `Server.SchemaDir string` — bo'sh bo'lsa (masalan `standalone`,
  `go:embed` FS'i o'qish-uchun) `/api/v1/configurator/*` 501 qaytaradi,
  sahifaning o'zi (`GET /configurator`) baribir ochiladi (foydali xato
  bilan).
- **Kod muharriri — Monaco Editor, Node/npm/webpack'SIZ**: tayyor "min/vs"
  tarqatilmasi to'g'ridan-to'g'ri CDN'dan (`cdn.jsdelivr.net`, AMD
  `loader.js`) `<script>` bilan yuklanadi. Bu — FAQAT Konfigurator sahifasi
  uchun (internet talab qiladi); asosiy runtime UI (`ui/index.html`,
  `standalone`) hamon 100% offline, o'zgarmadi.
- **Til — Tengo, yangi DSL EMAS**: Monaco uchun Monarch tokenizeri (kalit
  so'zlar: func/if/else/for/return/true/false/undefined/error/var/const;
  "builtin"lar: movements/entries/records/balances/decimal/reject/...) —
  bu mavjud, 2026-09-05'da muzlatilgan Tengo sintaksisini bo'yash, YANGI
  til yaratish emas.
- **Metadata manbai — hamon YAML fayl**: Konfigurator ularni o'qiydi va
  yozadi (`os.ReadFile`/`os.WriteFile`, `metadata.LoadDir` bilan HAR bir
  yozuvdan keyin darhol validatsiya — xato bo'lsa fayl bekor
  qilinadi/eski holatga qaytariladi), bazaga (Postgres/SQLite) YOZILMAYDI.
  Git'da diff qilinadigan bo'lib qoladi.
- **Kuchga kirishi — restart-based, live DDL EMAS**: yangi/tahrirlangan
  YAML darhol amal qilmaydi (`s.Reg` jarayon boshida bir marta yuklanadi,
  o'zgarmas) — `standalone`dagi "sxema o'zgarsa qayta yig'ish/ishga
  tushirish kerak" konvensiyasining davomi. Bu — YANGI, sinalmagan
  "canlı DDL o'zgartirish" (ALTER TABLE runtime'da, server qayta
  tushirilmasdan) xavfini ATAYLAB oldini oladi; bu alohida, kelajakdagi
  qaror bo'lishi mumkin.
- **Forma dizayneri (drag-and-drop) — HALI QURILMAGAN**: metadata'da
  "forma joylashuvi" konsepsiyasi umuman yo'q (DocumentDef'da maydon
  pozitsiyasi/layout tushunchasi yo'q) — bu original so'rovning eng katta,
  hali hal qilinmagan qismi, yangi `kind:` qo'shishdan oldingi cheklov
  ro'yxati (CLAUDE.md) bo'yicha alohida muhokama talab qiladi.

### Nima qurildi

- `api/configurator.go`: `GET tree` (metadata'dan — daraxt, disk WalkDir
  emas), `POST catalogs/documents` (minimal YAML + `writeNewSchemaFile` —
  yozadi, `metadata.LoadDir` bilan validatsiya, xato bo'lsa faylni
  o'chiradi), `GET/PUT file?path=` (`resolveSchemaFile` — path traversal
  himoyasi: `..`, mutlaq yo'l, `SchemaDir`dan tashqari, `.yaml/.yml/.tengo`
  dan boshqa kengaytma — rad etiladi; PUT xato bo'lsa ESKI mazmun
  qaytariladi).
- `api/ui/configurator.{html,js,css}` — 3 panelli IDE ko'rinishi (daraxt |
  tab'lar + Monaco | xossalar), `ui.go`ga `go:embed` bilan qo'shildi.
  "Fayl yo'li…" kiritish maydoni — daraxtda ko'rinmaydigan `.tengo`
  fayllarni ochish uchun (metadata faqat `.yaml`/`.yml`ni biladi,
  2026-09-06 konvensiyasi).
- `cmd/irmoqapi/main.go`: `srv.SchemaDir = schemaDir` (bu buyruq HAR DOIM
  haqiqiy disk papkasi bilan ishlaydi, shartsiz o'rnatiladi).
- `api/response.go`: `errConfiguratorDisabled` -> 501.

### Brauzerda topilgan va tuzatilgan ikkita bug

1. `renderTabs()` — eski asboblar panelini ("Saqlash" tugmasi) o'chirish
   mantig'i NOTO'G'RI edi (`$editorHost.before(bar)`dan KEYIN
   `previousElementSibling`ni tekshirgan — bu endi bar'ning O'ZI edi,
   shart hech qachon rost bo'lmagan): har fayl almashtirilganda YANA bitta
   "Saqlash" tugmasi qo'shilib borardi. Tuzatildi: avval eski
   `.toolbar`larni o'chirish, keyin yangisini qo'shish.
2. `.tengo` fayllarni ochishning HECH QANDAY yo'li yo'q edi (daraxt faqat
   metadata orqali quriladi, `.tengo` esa undan tashqarida) — "Fayl
   yo'li…" input qo'shildi (amaliy, productionda ham kerak bo'ladigan
   imkoniyat, sinov paytida ANIQLANGAN kamchilik).

### Tekshiruv

`api/configurator_test.go` — server yoki storage kerak emas (bu
endpoint'lar `storage.Engine`ni umuman ishlatmaydi): SchemaDir bo'sh bo'lsa
501 (sahifaning o'zi baribir 200); daraxt demo sxemadan to'g'ri quriladi;
yangi Catalog/Document — fayl diskda, qayta `LoadDir` bilan tasdiqlangan,
takroriy nom 409, noto'g'ri nom (bo'sh/raqam bilan boshlangan/bo'sh
joy/kirillcha) 400; fayl GET/PUT — muvaffaqiyatli round-trip, NOTO'G'RI
YAML rad etiladi va ESKI mazmun saqlanadi; path traversal (`..`, mutlaq
yo'l, ruxsat etilmagan kengaytma, bo'sh) — barchasi 400.

Brauzerda (tizimdagi Chrome, `cmd/irmoqapi` haqiqiy PostgreSQL bilan,
vaqtinchalik yozib bo'ladigan sxema nusxasida) qo'lda sinaldi: Monaco
YAML faylni to'liq sintaksis bo'yash bilan ko'rsatdi (skrinshot bilan
tasdiqlangan), xossalar paneli to'g'ri maydonlarni ko'rsatdi, tahrirlash

- `Ctrl+S` -> `PUT` 200 -> "dirty" belgisi yo'qoldi, yangi Catalog o'ng
  tugma orqali yaratildi va daraxtda (server qayta ishga tushirilgandan
  keyin) paydo bo'ldi, Tengo fayl (`func`/`if`/`return` — ko'k kalit so'z,
  `movements`/`decimal` — boshqa rangdagi builtin, izoh — yashil) to'g'ri
  bo'yaldi. Konsolda JS xatosi yo'q.

To'liq `go test -count=1 -p 1 ./...` — 431 PASS, 0 SKIP, 0 FAIL; Windows
CGO=0 build toza.

### Hali ochiq

Forma dizayneri (drag-and-drop, metadata'da yangi "forma joylashuvi"
konsepsiyasi kerak); fayl o'chirish/ko'chirish Konfigurator orqali; live
(server qayta tushirilmasdan) sxema qo'llash; FieldDef/subconto/hisoblar
rejasi kabi murakkab obyektlarni GUI orqali (matn emas, forma bilan)
tahrirlash — hozircha faqat xom YAML matni.

## Launcher — bir nechta bazani boshqarish (1C "Список информационных баз" tengdoshi) QURILDI (2026-09-18)

Foydalanuvchi 1C'ning "Информационные базы" (ma'lumot bazalari ro'yxati)
oynasining skrinshotini yuborib: **"шунака нарса килиш керак. расмини
ташлавораман. (киесан киласан)."** — shunga o'xshash narsa kerakligini
bildirdi. Bitta bazani ishga tushiradigan `cmd/irmoqapi`/`standalone`dan
farqli, Launcher — BIR NECHTA IRMOQ bazasini (turli sxema papkasi + backend

- manzil kombinatsiyasi) bitta joydan ro'yxatlab, ishga tushirib/to'xtatib
  turadigan, alohida, mustaqil vosita.

### Dizayn qarorlari

1. **Yangi, alohida `launcher/` paketi + `cmd/irmoq-launcher`** — `api`,
   `standalone`, `document`, `posting`ning hech birini import qilmaydi;
   faqat `os/exec` orqali `irmoqapi(.exe)`ni BOLA JARAYON sifatida ishga
   tushiradi (xuddi 1C launcher `1cv8.exe`ni ishga tushirgani kabi).
   `irmoqapi` shu bilan bitta papkada bo'lishi kerak (`resolveIrmoqAPIPath`).
2. **Holat manbai — HTTP health-check, PID emas**: `IsRunning(addr)`
   `GET http://<addr>/api/v1`ga so'rov yuboradi (400ms timeout, `<500` —
   ishlayapti). Sabab: Launcher qayta ishga tushirilsa ham (PID xotirasi
   yo'qolsa ham) haqiqiy holatni to'g'ri ko'rsatadi, qo'lda (Launcher'siz)
   ishga tushirilgan bazani ham to'g'ri aniqlaydi. `TrackedByMe(id)` esa
   FAQAT shu Launcher jarayoni o'zi ishga tushirgan bazalar uchun `true` —
   "To'xtatish" tugmasi faqat shularda faol (boshqa jarayon boshqargan
   bazani Launcher o'chirib qo'ymasin).
3. **Konfiguratsiya — JSON fayl, `~/.irmoq/launcher.json`** (repo/loyiha
   papkasidan MUSTAQIL, `os.UserHomeDir()`) — 1C launcher ham o'zining
   ro'yxatini foydalanuvchi profilida saqlaydi, bitta kompyuterdagi bir
   nechta TURLI loyihaning bazalarini bitta ro'yxatda ko'rish uchun.
4. **`Store.Add` validatsiyasi** — nom bo'sh emas, sxema papkasi mavjud
   (`os.Stat`), backend `sqlite`/`postgres`dan biri, `db`/`addr` bo'sh
   emas, nom VA manzil takrorlanmaydi — fail-fast, noto'g'ri baza
   ro'yxatga umuman tushmaydi.
5. **UI — mavjud IRMOQ UI'lari bilan bir xil naqsh**: vanilla JS +
   `go:embed` (`launcher/ui/`), Node/npm yo'q, build bosqichi yo'q, forma
   HAR DOIM ko'rinadi (alohida "Qo'shish" tugmasi/modal yo'q — eng kichik
   variant), 5 soniyada avtomatik yangilanadi (`setInterval`). Har bazada:
   "Ochish" (`http://<addr>/`) va "Konfigurator" (`http://<addr>/configurator`)
   havolalari — FAQAT ishlab turganda ko'rinadi.

### Tekshiruv

`launcher/store_test.go`, `launcher/process_test.go` (haqiqiy `go build
./cmd/irmoqapi` bilan bitta marta qurilgan binariy — Manager.Start/Stop
HAQIQIY jarayon bilan sinaladi, mock emas — jumladan mavjud bo'lmagan
sxema papkasi bilan Start xato berishi), `launcher/server_test.go`
(to'liq HTTP hayot sikli — add/list/start/stop/remove, ishlab turgan
bazani o'chirishga urinish 409) — jami 10 ta yangi test.

Brauzerda (tizimdagi Chrome, `patchright`) haqiqiy `irmoq-launcher.exe` +
`irmoqapi.exe` juftligi ustida qo'lda sinaldi: forma orqali yangi baza
qo'shildi -> ro'yxatda paydo bo'ldi -> "Ishga tushirish" -> holat
"Ishlab turibdi"ga o'zgardi, "Ochish"/"Konfigurator" havolalari to'g'ri
manzilga (`http://127.0.0.1:18090/...`) ishora qildi, haqiqiy runtime
API (`GET /api/v1`) 200 va to'liq endpoint ro'yxati bilan javob berdi ->
"To'xtatish" -> holat "To'xtagan"ga qaytdi -> "O'chirish" (tasdiqlash
dialogi) -> ro'yxat bo'sh holatga qaytdi. Konsolda JS xatosi yo'q.

To'liq `go test -count=1 -p 1 ./...` — 441 PASS, 0 SKIP, 0 FAIL (10 ta
yangi Launcher testi bilan); Windows CGO=0 build toza.

### Hali ochiq

Bazani tahrirlash (hozir faqat qo'shish/o'chirish); jarayon log'ini
UI'da ko'rsatish (hozir faqat serverning o'z konsolida); Launcher'ning
o'zini avtostart/tray qilib o'rnatish; autentifikatsiya (boshqa IRMOQ
UI'lari bilan bir xil sabab — hozircha yo'q).

### Nima qo'shildi (2026-09-18, Antigravity tomonidan)

- Konfigurator: Forma dizayneri (UI, Backend).
- Launcher: Bazalarni tahrirlash (PUT /api/bases/{id}, UI).

- Launcher jarayon log'ini UI'da ko'rsatish (GET /api/bases/{id}/logs orqali qo'shildi)

- Launcher: O'zini avtostart va systray qilib o'rnatish (CGO'siz, gogpu/systray va Win32 API orqali).

Hali ochiq:
- Autentifikatsiya API va Launcherga qo'shildi (auth.json / launcher_auth.json, session-based Bearer token).




## Forma dizayneri — `form:` bo'limi va Konfigurator dizayneri QURILDI (2026-09-18)

Foydalanuvchi 1C "Управляемые формы" konstruktori skrinshotini yuborib, shunga
o'xshash to'liq tizimni (vizual forma konstruktori, so'rov konstruktori,
guruhlash/otbor/shartli formatlash bilan hisobotlar, diagramma, dashbord,
bosma shakllar + PDF) so'radi. Bu katta qamrov bir nechta muzlatilgan qarorga
tegishi (metadata'da "forma joylashuvi" yo'q; storage.Query faqat AND; PDF
kutubxonasi tekshirilmagan; Vue/Node MVP'dan tashqarida) ochiq aytildi va
AskUserQuestion bilan uch qaror olindi — hammasi tavsiya etilgan variant:
**(1) birinchi bo'lib Forma dizayneri** (qolganlari — so'rov konstruktori,
hisobotlar, dashbord, bosma shakl — HALI QURILMAGAN, alohida-alohida),
**(2) vanilla JS + go:embed davom etadi**, **(3) `form:` mavjud kind
YAML'ining bo'limi** (yangi top-daraja `kind` emas).

### Nima qurildi (autonom eng kichik skop)

- `metadata/form.go`: `FormDef{Groups, Sections}`; `form:` — Catalog va
  Document YAML'ida IXTIYORIY (yo'q bo'lsa `Form == nil`, UI eski flat
  ko'rinishni chizadi — pay-as-you-go, storage'ga ta'sir YO'Q: yangi ustun/
  jadval yo'q). Validatsiya (parse bosqichida, `parseNumbering` naqshi):
  guruhdagi maydon mavjud sarlavha maydoni bo'lishi, ikki guruhda
  takrorlanmasligi, `columns` 1..4, tabel qismi/ustuni mavjud bo'lishi.
  Formada TILGA OLINMAGAN maydon xato emas (yangi atribut formani buzmaydi).
- `GET /api/v1/metadata` javobida `form` (yoki null).
- Runtime UI (`api/ui/app.js`): guruhlar `form-grid cols-N` kartalarida,
  tilga olinmaganlar "Boshqa" guruhida; `sectionEditor` ustunlarni
  `form.sections`ga ko'ra TARTIBLAYDI, lekin HECH QACHON YASHIRMAYDI —
  tabel qismi maydonlari `document.Create/Update`da majburiy, birortasini
  UI'dan yashirish saqlashni buzardi (metadata modeli qism-ro'yxatga
  ruxsat beradi, UI esa hozircha faqat tartib beradi).
- Konfigurator (`configurator.js/css/html`): Catalog/Document tanlanganda
  "Forma dizayneri" — maydonlar "chip"lari, guruhlar (sarlavha, 1-4 ustun,
  tartib, o'chirish), drag-and-drop (pool <-> guruh <-> guruh) va ↑/↓
  tugmalari (ichki tartib), tabel ustunlari tartibi, "Formani tozalash".
- `api/configurator_form.go`: `PUT/DELETE/GET .../{catalogs|documents}/{name}/form`.
  Brauzerda YAML parser yo'q, shuning uchun front STRUKTURALANGAN JSON
  yuboradi; server `gopkg.in/yaml.v3` `yaml.Node` bilan FAQAT `form:`
  kalitini almashtiradi (izohlar/boshqa kalitlar saqlanadi, chekinish 2),
  so'ng `metadata.LoadDir` bilan validatsiya, xato bo'lsa ESKI matn
  qaytariladi (mavjud `PUT file` naqshi). Yangi bog'liqlik YO'Q.
  `findSchemaFile` — katta-kichik harfga sezgir bo'lmagan qidiruv (demo
  sxemada `items.yaml` faylida `name: Items`).

### Brauzerda (patchright + Chrome) topilgan va tuzatilgan nuqsonlar

1. Monaco asboblar paneli dizayner ustiga qayta chiqardi: daraxtda bosilganda
   `openFile()` va `showProps()` BIR VAQTDA ishlaydi, `openFile`ning kech
   tugagan `renderTabs()`i panelni qaytarardi — endi dizayner ochiq bo'lsa
   panel qo'yilmaydi.
2. "Forma dizayneri" tugmasi ochilgach abadiy "Yuklanmoqda…" qolardi (yopgach
   qayta ochib bo'lmasdi) — `restoreFormOpenButtons()`.
3. **Dizayner ishlayotgan serverning xotiradagi reyestridan o'qirdi** (u
   jarayon boshida yuklangan): saqlab qayta ochsangiz eski holat chiqib,
   keyingi saqlash uni ustidan yozardi. Endi GET `.../form` diskdan
   `metadata.LoadDir` bilan o'qiydi.
4. yaml.v3 butun faylni 4 bo'sh joy bilan qayta formatlardi — chekinish 2.

### Tekshiruv

`metadata/form_test.go` (9 holat), `api/configurator_form_test.go`
(set/get/delete, boshqa kalitlar saqlanishi, noto'g'ri forma -> 400 va ESKI
fayl, Sale sections, 501, GET diskni ko'rsatishi, katta-kichik harf).
Brauzer: ikki ketma-ket drag, ustunlar 2, saqlash, qayta ochish (diskdan),
tabel ustunini ↑ bilan ko'chirish, server qayta ishga tushirilgach runtime
UI guruhni (`cols-2`, "Asosiy" + "Boshqa") va tabel ustunlari tartibini
(price, item, quantity) to'g'ri chizdi; konsolda xato yo'q. To'liq
`go test -p 1 ./...` — 462 PASS, 0 FAIL; Windows CGO=0 build toza.

**Muhit**: Windows'da `go test` vaqtinchalik `*.test.exe`ni ba'zan "Access is
denied" bilan bloklaydi (antivirus) — `go test -c -o <yo'l>` bilan yig'ib
to'g'ridan-to'g'ri ishga tushirish ishlaydi (paket papkasidan turib).
Ikkinchi vosita (Antigravity) WIP holatimni commit qilib, autentifikatsiya
qo'shgan — `withAuth` yangi GET marshrutlarimga ham qo'yildi.

**Hali yo'q**: qism-ro'yxatli tabel ustunlarini yashirish, guruh va tabel
qismlarining o'zaro tartibi, so'rov konstruktori, hisobotlar, diagramma/
dashbord, bosma shakllar + PDF, forma label'lari (§22).

## Hisobotlar (`kind: report`) QURILDI — 1C "Управляемые formalar" katta so'rovining 2-qismi (2026-09-18)

Foydalanuvchi: "Antigravity commit qilgan bo'lishi kerak, bo'lmasa unut. Keyingi
qadamlarni bajar va commit qilib yur — Claude limiti tugasa Antigravity o'tib
davom etadi." Shuning uchun har qadam alohida commit va shu bo'limda
**handoff** yozilgan. Antigravity'ning qolgan 2 ta fayli gofmt qilinib commit
qilindi (`0b1eefb`).

**Qaror (autonom, eng kichik skop, foydalanuvchi "tezroq davom et" dedi):** yangi
top-daraja `kind: report` — MUSTAQIL obyekt (bitta jadvalga bog'lanmaydi),
storage'ga ta'siri NOL (jadval yo'q, `reports/` papkasi bo'lmasa hech narsa
o'zgarmaydi), yangi bog'liqlik YO'Q (shopspring/decimal allaqachon bor).

- `metadata/report.go`: `ReportDef{Source, Columns, GroupBy, Totals, Sort,
  Format}`; manba `Register|Catalog|Document|InformationRegister` (registr va
  periodik ma'lumot registrida implicit `period`). Link'da barcha maydon
  nomlari tekshiriladi: group_by decimal emas, totals son, guruhlangan
  hisobotda ustun faqat group_by/totals'dan, format qoidasi son bo'lmagan
  maydonda faqat eq/ne.
- `api/reports.go`: `GET /api/v1/reports/{name}?<maydon>=<qiymat>` — mavjud
  `storage.Engine.Find` (yangi storage kontrakti YO'Q), Go'da guruhlash/yig'ish
  (decimal aniq, `StringFixed(scale)`), tartiblash, shartli formatlash
  (`styles`, decimal taqqoslash serverda). Catalog/Document manbada
  `deleted=false`. 100000 qatordan ortiq — aniq xato (filtr bering). DB
  darajasidagi GROUP BY — kelajakdagi optimizatsiya.
- `/api/v1/metadata` -> `reports` (nom, sarlavha, manba, filtr maydonlari).
- UI (`app.js`): "Hisobotlar" menyusi, filtr formasi (mavjud `input()`),
  jadval + "Jami" qatori, `cell-ok|warn|danger|muted` uslublari; Konfigurator
  daraxtida "Reports".
- Demo sxema: `reports/stock_by_item.yaml` (qoldiq, manfiy -> danger),
  `reports/item_prices.yaml` (narx >= 10000 -> warn).

**Testlar:** `metadata/report_test.go` (5 test, 13 validatsiya holati),
`api/reports_test.go` (SQLite + Postgres: guruhlash -4.5/3, jami -1.500,
uslublar, filtr, spravochnik ro'yxati, o'chirilgan chiqmaydi, 404/400,
/metadata). Brauzer (patchright): menyu, jadval, danger/warn kataklari,
ref-filtr, konsolda xato yo'q.

### HANDOFF — keyingi qadamlar (Antigravity yoki keyingi Claude sessiyasi uchun)

Katta so'rovning qolgan qismlari, taxminiy ustuvorlik tartibida (har biri
alohida, kichik commit; avval metadata -> api -> UI -> test -> shu fayl):

1. **Hisobot kengaytmalari**: davr guruhlash, oraliq filtr, CSV QURILDI; qolgan:
    sonli
   maydonlar uchun oraliq (SQLite decimal cheklovi tufayli storage o'zgarishi kerak).
2. **Dashbord**: QURILDI (pastga qarang); qolgan: vidjet sozlamalari (o'lcham/joylashuv), avto-yangilash, filtr uzatish.
3. **Bosma shakllar**: QURILDI (pastga qarang); qolgan: server tomonida PDF
   (avval sof-Go, CGO'siz kutubxonani tarmoq orqali TEKSHIRIB ko'rish shart —
   SQLite'dagi kabi), sahifa o'lchami/logotip sozlamalari, Catalog/Register
   uchun bosma shakl.
4. **So'rov konstruktori**: QURILDI (pastga qarang); qolgan: ustunlar tartibi (drag), bir nechta manba, hisoblangan maydonlar.
5. **Forma dizayneri**: tabel ustunlarini yashirish (qism-ro'yxat),
   guruh va tabel qismlarining o'zaro tartibi.

Intizom (o'zgarmagan): `go build/vet/gofmt`, `go test -p 1 ./...` (Windows'da
`Access is denied` bo'lsa `go test -c -o <yo'l>` bilan yig'ib to'g'ridan-to'g'ri
ishga tushirish), brauzerda haqiqiy sinov, har qadamdan keyin commit.
Fayl yozishda: satr oxirlarini (LF) buzmang (`git diff --stat` kichik
bo'lishi kerak); bash heredoc'da `cat > f` stdin'ni kutib qotib qolishi mumkin.

### Hisobot diagrammasi QURILDI (2026-09-18)

`chart:` — hisobot YAML'ining ixtiyoriy bo'limi (yangi kind emas):
`chart: {type: bar, label: item, value: quantity}`. Faqat `bar` (gorizontal
ustunlar), label/value hisobot ustunlaridan, value — son (Link'da tekshiriladi).
Taqdimot — storage'ga ta'siri yo'q. API javobida `chart`, UI'da inline SVG
(`reportChart`, kutubxonasiz; manfiy qiymat — qizil, nol chizig'i; 30 qatorgacha;
ranglar CSS o'zgaruvchilaridan). Qiymat matni serverdan aniq decimal;
geometriya uchun FAQAT ko'rinish maqsadida `parseFloat` (pul hisobi emas).
Testlar: `metadata/report_test.go` (chart turi/label/value/ustunda emas),
`api/reports_test.go` (javobda chart). Brauzerda skrinshot bilan tasdiqlandi.
Hali yo'q: `line`/`pie`, bir nechta qator (seriya), o'qlar/shkala yozuvlari.

### Bosma shakllar (`print_forms:`) QURILDI (2026-09-18)

Hujjat YAML'ining ixtiyoriy bo'limi (yangi kind emas): `print_forms: [{name,
title, heading, fields, sections, footer}]`. **HTML shablon ATAYLAB yo'q** —
sxema muallifidan kelgan HTML'ni sahifaga qo'yish XSS yuzasi; o'rniga tuzilma
(sarlavha `{maydon}`/`{number}` o'rinbosarlari bilan, sarlavha maydonlari,
tabel qismlari, quyi matn). `metadata/printform.go` — validatsiya (maydon/
tabel qismi/o'rinbosar shu hujjatniki bo'lishi, takrorlanmasligi; `{number}`
faqat `numbering:` bilan). `/metadata` -> `documents[].print_forms`. UI:
saqlangan hujjat sahifasida "Chop etish: <sarlavha>" tugmasi ->
`#/print/<Hujjat>/<id>/<Shakl>` — A4 varaq, "Chop etish / PDF" tugmasi
`window.print()` (PDF — brauzerning "PDF sifatida saqlash"i; yangi Go
kutubxonasi KERAK EMAS), `@media print` menyu/asboblarni yashiradi. Barcha
matn `textContent` orqali (brauzerda `<b>` matn sifatida chiqishi tasdiqlandi).
Demo: `Sale.print_forms[Invoice]`. Testlar: `metadata/printform_test.go`
(3 test, 8 validatsiya holati), `api/printform_test.go`; brauzer: sahifa,
raqam, escape, print-media'da menyu yashirinishi.
Hali yo'q: sahifa o'lchami/yo'nalishi, logotip, ustun kengliklari, server PDF.

### Dashbord (`kind: dashboard`) QURILDI (2026-09-18)

`dashboards/*.yaml`: `widgets: [{report, title, view: table|chart|total, value}]`.
MUSTAQIL kind (hisobotlarga havola qiladi), bazada saqlanmaydi, hisoblash
mantig'i YO'Q — har vidjet mavjud hisobotni chaqiradi. Link'da: hisobot mavjud,
`view: chart` uchun hisobotda `chart:`, `view: total` uchun `value` hisobot
`totals`ida. `metadata/dashboard.go`; `/metadata` -> `dashboards`; UI: menyuda
"Dashbordlar", `dashboardView` (kartalar to'ri, har vidjet `/api/v1/reports/...`,
xato bir vidjetni buzsa boshqalari ishlaydi); Konfigurator daraxtida ham bor.
Demo: `dashboards/main.yaml` (jami qoldiq, diagramma, narxlar jadvali).
Testlar: `metadata/dashboard_test.go` (OK + 6 validatsiya), `api/dashboard_test.go`;
brauzerda skrinshot bilan tasdiqlandi. Hali yo'q: vidjet o'lchami/joylashuvi,
avto-yangilash, dashbord-darajasidagi umumiy filtr.

### Hisobot CSV eksporti QURILDI (2026-09-18)

Hisobot sahifasida "CSV yuklab olish" (brauzer tomonida, `downloadReportCsv`,
server o'zgarmadi): ref/hujjat qiymatlari ekrandagidek yorliq bilan, decimal —
serverdan kelgan aniq matn, "Jami" qatori bilan; ajratgich `;` va UTF-8 BOM
(MDH'dagi Excel to'g'ri ochishi uchun). Brauzerda yuklab olingan fayl mazmuni
tekshirildi. Hisobot kengaytmalari ro'yxatidan qolgan: davr bo'yicha
guruhlash, AccountingRegister manbasi, oraliq filtrlar.

### Hisobot konstruktori ("so'rov konstruktori") QURILDI (2026-09-18)

Konfiguratorda hisobot tanlanganda "Hisobot konstruktori", daraxtdagi "Reports"
guruhida o'ng tugma -> "+ Yangi Report". Vizual tanlash: manba (Register/
Catalog/Document/InformationRegister), ustunlar, group_by, totals, tartib,
shartli formatlash qoidalari, diagramma. Front STRUKTURALANGAN JSON yuboradi
(`PUT /api/v1/configurator/reports/{nom}`, `GET` — diskdagi joriy holat +
barcha manbalar/maydonlar, `DELETE`), YAML'ni server tuzadi
(`api/configurator_report.go`), butun sxemani `metadata.LoadDir` bilan tekshiradi,
xatoda ESKI holat qaytadi (yangi hisobot bo'lsa fayl o'chiriladi). Hisobot
MUSTAQIL fayl, shuning uchun to'liq qayta yoziladi (qo'lda yozilgan izohlar
yo'qoladi — qabul qilingan cheklov). Dashbord havola qilgan hisobotni o'chirish
yoki totals/chart'ini buzish sxema validatsiyasi bilan rad etiladi (brauzerda
tasdiqlangan). Yon tuzatish: `findSchemaFile` endi fayldagi `name:` kaliti
bo'yicha ham qidiradi (`stock_by_item.yaml` ichida `name: StockByItem`), va
Konfigurator daraxti HAQIQIY fayl yo'lini beradi (avval konvensiyadagi
`reports/StockByItem.yaml` berilib, fayl ochilmasdi).
Testlar: `api/configurator_report_test.go` (GET manbalar+joriy, yaratish/
qayta yozish/noto'g'ri -> eski fayl/noto'g'ri yangi -> fayl yo'q/o'chirish/
dashbord havolasi bilan o'chirish rad etilishi, daraxt yo'li). Brauzer: mavjud
hisobotni ochish, yangisini menyu orqali yaratish, tahrirlash, saqlash, YAML.
Hali yo'q: ustunlar tartibini drag bilan, bir nechta manba (JOIN), hisoblangan maydonlar.

### Hisobot: davr bo'yicha guruhlash va sana oralig'i QURILDI (2026-09-18)

- `group_by: [item, period:month]` — timestamp maydonini `day|month|year` bo'yicha
  guruhlash (`ReportDef.GroupBucket`, `GroupByRaw()`); chiqishda ustun `string`
  ("2026-01"), ISO tufayli leksik tartib to'g'ri. Link'da: davr faqat timestamp
  maydon uchun, noma'lum davr rad etiladi. Konstruktorda timestamp maydon uchun
  `nom:day/month/year` variantlari.
- Oraliq filtr: `?period__from=<RFC3339>&period__to=<RFC3339>` (`>=`/`<=`),
  faqat timestamp/int maydonlar (decimal'da SQLite matnli taqqoslash — rad
  etiladi, 400). UI filtr formasida sana maydoni uchun "dan"/"gacha".
- Demo: `reports/stock_by_month.yaml`. Testlar: `metadata/report_test.go`
  (PeriodBucket + 2 validatsiya), `api/reports_test.go` (SQLite + Postgres:
  oylar tartibi, yig'indilar, from/to, decimal oraliq 400, noma'lum maydon 400);
  brauzerda oylik jadval va "dan" filtri tasdiqlandi.

### Hisobot manbasi: AccountingRegister (provodkalar) QURILDI (2026-09-18)

`source: AccountingRegister.Journal` — maydonlar: `debit_account`/`credit_account`
(hisoblar rejasiga havola, UI "kod nom" bilan ko'rsatadi), resurslar, atributlar,
`period`. Subkonto (JSON) ustunlari hisobotga kirmaydi. Topilgan nuqson: hisobotlar
Link'i AccountingRegister'ning chart pointer'i hal qilinishidan OLDIN ishlaydi —
hisoblar rejasi `reg.ChartsOfAccounts[nom]` orqali olinadi. Demo:
`reports/journal_by_debit.yaml` (debet hisob bo'yicha jami + diagramma). Testlar:
`api/reports_test.go` (SQLite + Postgres: 2 hisob, jami 3850, ref_kind chart);
brauzerda "2910 Ombordagi tovarlar", "4010 ..." yorliqlari tasdiqlandi.
Konstruktor manbalari ro'yxatida ham bor.

### Hisobot chop etish / PDF QURILDI (2026-09-18)

Hisobot sahifasida "Chop etish / PDF" (`window.print()`, brauzer PDF'i); `@media
print` menyu, filtr va tugmalarni yashiradi, jadval/diagramma qoladi.
Brauzerda print-media emulyatsiyasi bilan tasdiqlandi. Hisobot kengaytmalari
ro'yxatidan qolgani: sonli (decimal) maydonlar uchun oraliq filtr.

## Terminologiya: "spravochnik" -> "ma'lumotnoma" (2026-09-18)

Foydalanuvchi "spravochnik" rus so'zi ekanini aytdi. UI'da (menyu, sarlavhalar,
bosh sahifa) va buxgalter uchun `cmd/irmoqdemo/schema/AGENTS.md`da "Ma'lumotnoma"
ishlatiladi (o'zbekcha; "jadval" bilan aralashmasligi uchun — jadval = tabel
qismi/hisobot jadvali). Kod, YAML `kind: catalog`, API yo'llari (`/catalogs/`) va
tarixiy yozuvlar O'ZGARMADI. Yangi UI matnlarida "spravochnik" yozilmasin.

## Til (i18n) yo'nalishi — TAHLIL QILINDI, KOD HALI YO'Q (2026-09-18)

Foydalanuvchi: 1С'ning kuchi — identifikator (`Имя`) va ko'rinadigan nom (`Синоним`)
ajratilgani; IRMOQ fundamental INGLIZCHA (kod, YAML, Tengo), interfeys esa
ruscha, o'zbek kirillcha va o'zbek lotincha; qo'shimcha tillar (qozoqcha,
turkcha) keyin, alohida til paketi sifatida. §22 (i18n, "kechiktirilgan") shu bilan
OCHILDI. Tanlangan tuzilma — uch qatlam:

1. **Identifikatorlar** (kind, YAML kalitlari, Tengo, API yo'llari, maydon `name`)
   — faqat inglizcha, HECH QACHON tarjima qilinmaydi.
2. **Interfeys matni** — ichiga o'ralgan (`go:embed`) JSON kataloglar: `en` (manba va
   zaxira), `ru`, `uz-Cyrl`, `uz-Latn`; UI'da `t("kalit")`, til almashtirgich;
   kalitlar to'plami barcha kataloglarda bir xil ekani testda tekshiriladi.
3. **Biznes nomlari** — sxemada `synonyms: {ru:.., uz-Cyrl:.., uz-Latn:.., en:..}`
   (hujjat, maydon, hisobot, dashbord, enum qiymati...). Tillar zanjiri:
   so'ralgan -> en -> identifikator.
Qo'shimcha til = sxema repozitoriysidagi `i18n/<til>.json` (yadro o'zgarmaydi).
Ruscha terminlar 1C lug'ati bilan bir xil bo'lsin (1C'dan o'tish osonlashadi).
Boshqa vosita yozgan eski chala `metadata/i18n.go` (LocalizedString) qaytarilgan
edi (`_git_backup/foreign/`) — g'oyasi to'g'ri, qayta, testlar bilan quriladi.

Bosqichlar: (1) UI matnlari + `t()` + til almashtirgich; (2) `synonyms:` metadata/API/
UI/Konfigurator; (3) xato kodlari (server hozir o'zbek lotinida qotirilgan
xabarlar beradi -> barqaror `code` + UI tarjimasi), sana/son formatlari, "summa
propis"; (4) til paketlari.

### Yangi o'zbek lotin alifbosi (foydalanuvchi bergan jadval: "Takomillashtirilgan
o'zbek alifbosi loyihasi") — `uz-Latn`

28 harf + tutuq belgisi: A B D E F G **Ğ** H I J K L M N O **Ö** P Q R S **Ş** **Ç** T U V X Y Z
(tartib aynan shu — Ç ikkinchi-oxirgi emas, S, Ş dan KEYIN, T dan oldin).
Eski lotindan: `g‘`->Ğ, `o‘`->Ö, `sh`->Ş, `ch`->Ç. Kirilldan: Ғ->Ğ, Ў->Ö, Ш->Ş,
Ч->Ç, Қ->Q, Ҳ->H, Х->X, Ж->J, Й->Y, Ъ->tutuq belgisi; Ё/Ю/Я -> yo/yu/ya, Ц -> ts
(jadvalda yo'q, o'zlashma so'zlar uchun). Kichik/katta harf oddiy (I/i — turkcha
nuqtasiz ı EMAS). **Muhim texnik xulosa:** saralash (collation) maxsus bo'lishi
kerak — standart Unicode tartibi Ç ni B va D orasiga qo'yadi; alifbo tartibi
ma'lumot (jadval) bo'lishi kerak. Hujjat nomi "loyiha" — rasmiy yakuniy jadval
o'zgarsa, faqat ma'lumot faylini almashtirish yetarli bo'lsin. Tutuq belgisi
kodpoynti (U+02BC yoki U+2019) hali tanlanmagan.

## Til (i18n) 1-BOSQICH QURILDI: interfeys matni, til paketlari, `-lang` (2026-09-19)

Foydalanuvchi qarorlari (tahlil bo'limidagi savollarga javob): tutuq belgisi
**U+02BC**; eski lotin KERAK EMAS (yangi alifbo — `uz-Latn`); standart til
**ruscha**, o'rnatishda tanlanadi (`-lang` / `IRMOQ_LANG`; Launcher'da "Til").

- **Kataloglar** `api/ui/i18n/{en,ru,uz-Cyrl,uz-Latn}.json` (164 kalit, `go:embed`);
  `en` — manba va zaxira. `ru` terminlari 1C lug'atiga mos (Справочник, Регистр
  накопления/сведений, План счетов, Регистр бухгалтерии, Оборотно-сальдовая
  ведомость, Пометка на удаление...). O'zbekchada rus so'zlari o'rniga o'zbekcha:
  "Ma'lumotnoma", "Buxgalteriya yozuvlari" (provodka emas), "subhisob".
- **uz-Latn / uz-Cyrl kataloglari bir martalik qoida asosida generatsiya
  qilingan** (eski lotin manbadan: o'/g'->ö/ğ, sh/ch->ş/ç; kirill — harf-ma-harf
  qoidalar + qo'lda tuzatishlar) va TABIIY TILDA SO'ZLOVCHI KO'ZDAN O'TISHI KERAK;
  endi JSON'lar to'g'ridan-to'g'ri tahrirlanadi (generator commit qilinmagan).
  `api/i18n_test.go` himoyalaydi: barcha kataloglarda kalitlar VA `{o'rinbosarlar}`
  bir xil; `uz-Latn`da eski digraflar (sh/ch/o'/g') yo'q; `uz-Cyrl`da lotin
  harflari yo'q. YANGI matn qo'shilganda — 4 katalogning hammasiga.
- **Server**: `GET /api/v1/i18n` (tillar+standart), `GET /api/v1/i18n/<til>.json`
  (yadro + sxema papkasidagi `i18n/<til>.json` paketi, paket ustun; yangi til —
  masalan `kk.json` — yadroni o'zgartirmasdan, `_name` kaliti tanlagichdagi nom).
  Autentifikatsiyasiz (parol so'rovi ham tarjima qilinadi). `Server.DefaultLang`,
  `Server.PackFS`; standalone .exe'da paket — o'ralgan sxema ichidan.
- **UI** (`app.js`): `t(key, {param})`, zanjir: til -> en -> kalit; yuqori o'ngda
  til tanlagich (localStorage), `documentElement.lang`. Identifikatorlar (maydon,
  kind nomlari) tarjima qilinmaydi — ular 2-bosqichda `synonyms:` bilan.
- Brauzerda tasdiqlandi: standart ru, 4 til + `kk` paketi (yetishmagan kalitlar
  inglizchaga tushadi), til almashtirish, hujjat sahifasi yangi lotinda.

**Hali yo'q (keyingi bosqichlar):** Konfigurator va Launcher interfeysi hamon
o'zbek lotin (eski alifbo)da; server xato xabarlari (Go kodida qotirilgan,
o'zbek lotin) — 3-bosqich: barqaror `code` + UI tarjimasi; `synonyms:` (2-bosqich);
sana/son formatlari, kirill alifbo tartibi (collation), "summa propis".

## Til (i18n) 2-BOSQICH QURILDI: `synonyms:` — biznes nomlari (2026-09-19)

Foydalanuvchi "ок бошла" dedi (1C "Синоним" tengdoshi). Uch qatlamning uchinchisi:
identifikator (`name`) o'zgarmaydi, ko'rinadigan nom tilma-til sxemada.

- `metadata/synonyms.go`: `LocalizedString map[string]string` (`Get(lang)`: til -> en -> ""),
  `parseSynonyms` (til belgisi `ru`/`uz-Latn`/`uz-Cyrl`..., bo'sh emas, <=200 belgi;
  xatolar yig'iladi), `parseSectionSynonyms`. YAML: `synonyms: {...}` — Catalog, Register,
  Document, InformationRegister, ChartOfAccounts, AccountingRegister, Report, Dashboard va
  har bir maydon (`FieldDef.Synonyms`); Document'da `section_synonyms: {<tabel qismi>: {...}}`.
  Sinonimsiz obyektda `nil` — pay-as-you-go, storage'ga ta'siri NOL. subconto_type'lar
  ATAYLAB belgilanmagan (qat'iy YAML ularni qo'llab-quvvatlamaydi).
- API: `/api/v1/metadata` har obyekt/maydon/tabel qismida `synonyms` (yo'q — `null`),
  hisobot natijasida ham.
- UI (`api/ui/app.js`): `lbl(o)` = til -> en -> `title` -> identifikator; `metaLbl(group, name)`.
  Menyu, sahifa sarlavhalari, maydon yorliqlari (kiritish, jadval ustunlari, filtr, CSV,
  bosma shakl), tabel qismi sarlavhalari, hisobot/dashbord nomlari. Havolalar (`#/document/Sale`),
  API yo'llari va Tengo identifikator bilan qoladi.
- Demo sxema (`cmd/irmoqdemo/schema/**`) ru/uz-Cyrl/uz-Latn/en sinonimlari bilan
  belgilangan (uz-Latn — yangi alifbo: "Boş panel", "Ölçov birliklari").
  Tarjimalar qoida asosida generatsiya qilingan — TABIIY TILDA SO'ZLOVCHI TEKSHIRISHI KERAK.
- Testlar: `metadata/synonyms_test.go`, `api/synonyms_test.go`; brauzerda 4 tilda menyu,
  hujjat/ma'lumotnoma/hisobot/dashbord/registr sahifalari tasdiqlandi, konsolda xato yo'q.

**Hali yo'q:** enum qiymatlari, holatlar (`states`), bosma shakl sarlavhasi uchun sinonimlar;
subconto_type sinonimlari; Konfiguratorda sinonimlarni forma bilan tahrirlash (hozircha YAML);
uz-Latn <-> uz-Cyrl avtomatik transliteratsiya zaxirasi (foydalanuvchi javob bermagan — hozir
zanjir til -> en -> identifikator); Konfigurator/Launcher interfeysi va server xato xabarlari
(3-bosqich: barqaror `code`); sana/son formatlari, kirill alifbo tartibi (collation), "summa propis".

## Til (i18n): Launcher interfeysi tarjima qilindi (2026-09-19)

`launcher/ui/i18n/{en,ru,uz-Cyrl,uz-Latn}.json` (43 kalit, `go:embed`), `GET /ui/i18n/<til>.json`
(autentifikatsiyasiz, fayl nomi faqat til belgisi shaklida). Launcher — alohida binar, `api`
paketini import qilmaydi, shuning uchun UNING kataloglari alohida (`api/ui/i18n`dan mustaqil),
lekin bir xil qoidalar va `t()`/zanjir (til -> en -> kalit). Til tanlagichi sarlavhada
(`localStorage` `launcher_lang`, standart ruscha). "Baza tili" (`form.lang`) — Launcher
interfeysi tili EMAS, u ishga tushiriladigan bazaning (`irmoqapi -lang`) tili.
`launcher/i18n_test.go`: kalit/o'rinbosar butunligi, uz-Latn'da eski digraflar yo'qligi,
uz-Cyrl'da lotin harflari yo'qligi, endpoint. Brauzerda 4 tilda tasdiqlandi.
uz-Latn/uz-Cyrl matnlari qoida asosida generatsiya qilingan — tabiiy tilda so'zlovchi
tekshirishi kerak. **Hali yo'q:** Konfigurator (`api/ui/configurator.*`, ~800 qator JS)
interfeysi hamon eski lotin o'zbekchada; server xato xabarlari (3-bosqich).

## Sinonimlar: enum qiymatlari va hujjat holatlari (2026-09-19)

`value_synonyms: {<qiymat>: {til: nom}}` (faqat `type: enum` maydonda; kalitlar `values`da),
`state_synonyms: {<holat>: {...}}` (hujjatda; kalitlar `states`da) — noma'lum kalit, enum
bo'lmagan maydonda `value_synonyms` va noto'g'ri til belgisi yuklashda rad etiladi
(`metadata/synonyms.go` `parseValueSynonyms`). `/metadata`: `fields[].value_synonyms`,
`documents[].state_synonyms`. UI `valLbl(syn, v)` (til -> en -> qiymatning o'zi): enum tanlovi,
enum ustuni, hujjatlar ro'yxatidagi "Bosqich" ustuni. Demo: `Expense.states: [draft, approved]`
(4 tilda). Testlar: `metadata/synonyms_test.go` (+6 holat), `api/synonyms_test.go`; brauzerda
4 tilda tasdiqlandi. **Hali yo'q:** holatni UI'dan o'zgartirish (State Machine UI), subconto_type
sinonimlari, bosma shakl sarlavhasi sinonimi.

## Til (i18n) 3-BOSQICH (qisman): xato kodlari (2026-09-19)

Server xato matnlari Go kodida o'zbek lotinida qotirilgan — ularni tarjima qilmasdan, har javobga
barqaror `code` qo'shildi (`errorBody.Code`, `api/response.go` `classify(err) (status, code)` —
`statusFor` shu jadvaldan; `cross_origin` — `ui.go`). UI `apiError()` (`app.js`) `err.<kod>` katalog
kalitidan sarlavhani chizadi (`err.*` — 16 kalit, 4 katalog); server matni faqat
`DETAIL_CODES`da (invalid_request, later_document, account_code_exists, insufficient_stock) qo'shiladi
(u yerda foydali aniqlik bor); `rejected` — skript muallifining matni o'zgarishsiz. `error` maydoni
o'zgarmadi — mavjud mijozlar/testlar buzilmaydi. Testlar: `TestClassify_CodesAndBody`,
`TestI18n_ErrorCodesMatchCatalog` (kodlar to'plami == katalog kalitlari). Brauzerda 4 tilda
"Topilmadi" tasdiqlandi.
**Hali yo'q:** `invalid_request` (validatsiya) matnlari hamon o'zbek lotinida (bu yerda aniq
xato parametrlari bilan kod-shablon kerak — katta ish); Konfigurator interfeysi; sana/son
formatlari; kirill alifbo tartibi; "summa propis".

## Til (i18n): raqam va sana namunalari (2026-09-19)

Ko'rsatish (jadval, hisobot jami, dashbord, aylanma-saldo, diagramma yorlig'i, bosma shakl) tilga
qarab: `fmt.decimal`, `fmt.group` (`space` = ajralmaydigan bo'sh joy), `fmt.date` (YYYY/MM/DD
tokenlari) katalog kalitlari — ru/uz-Latn/uz-Cyrl: `1 234 567,50`, `18.09.2026`; en: `1,234,567.50`,
`2026-09-18`. Qo'shimcha til paketi shu 3 kalitni o'zi beradi (bo'lmasa en'ga tushadi).
**Aniqlik (AGENTS.md qoida 1):** `fmtDec()` decimal MATNNI raqamlarini o'zgartirmasdan faqat
ajratgichlarini almashtiradi (float'ga aylantirish yo'q); kiritish maydonlari va CSV eksporti XOM
(nuqtali, ISO sana) qoladi — `fmt(f, v, refs, raw)`, `wall(v, raw)`. `int` maydonlar formatlanmaydi
(kod/yil bo'lishi mumkin). Shuningdek topilgan/tuzatilgan: aylanma-saldo/registr sarlavhalarida hisoblar
rejasi va provodka registri identifikator bilan chiqardi (endi `lbl`/`metaLbl`), registr qatoridagi
hujjat havolasi hujjat nomi sinonimi bilan. Test: `TestI18n_FormatKeys`; brauzerda ru/uz-Latn/en'da
`1 524 073 578,75` (= 1234.500 × 1234567.50, aniq) tasdiqlandi.
**Hali yo'q:** kirill/yangi-lotin alifbo tartibi (collation) — saralash hozir server tartibida (id/PK);
"summa propis"; Konfigurator interfeysi tarjimasi.

## Til (i18n): Konfigurator interfeysi tarjima qilindi (2026-09-19)

`api/ui/configurator.{js,html}` endi asosiy UI bilan BIR XIL kataloglar (`/api/v1/i18n`) va tanlovdan
(`localStorage` `irmoq_lang`) foydalanadi; Konfigurator matnlari `cfg.*` kalitlarida (~75 kalit, 4 katalog,
`api/ui/i18n/*.json`), xato sarlavhalari — `err.<kod>` (`apiError`), daraxt guruh nomlari — `nav.*`
(`NAV_KEYS`). Sarlavhada til tanlagichi. Texnik atamalar tarjima qilinmaydi: kind nomlari (Catalog,
Document, Report), YAML kalitlari (`group_by`, `totals`), `Ctrl+S`, `.tengo` — `api/i18n_test.go`
`cfgKeepRe` ularni uz-Cyrl "lotin harflari yo'q" tekshiruvidan ozod qiladi.
Sxema obyektlari daraxtda ATAYLAB identifikator bilan (Konfigurator — sxema muallifi uchun).
**Hali yo'q:** server `note` matnlari (PUT/POST javobidagi "qayta yig'ing" xabarlari, hozir o'zbek
lotin) va `subconto_type` guruh nomi — serverdan keladi; uz-Latn/uz-Cyrl `cfg.*` matnlari qoida
asosida generatsiya qilingan — tabiiy tilda so'zlovchi tekshirishi kerak.
Brauzerda ru/uz-Latn/en'da bosh sahifa, xossalar paneli va forma dizayneri tasdiqlandi.

## Hujjat bosqichi (State Machine UI, 2026-09-19)

`document.SetState(ctx, store, doc, id, state)` + `POST /api/v1/documents/{name}/{id}/state`. Qaror
(2026-08-21) o'zgarmadi: strukturaviy o'tish grafigi YO'Q — tekshiruv faqat "holat `states`da bormi";
o'tkazilgan hujjatda ham ruxsat; takroriy o'zgartirish xato emas; o'chirishga belgilangan hujjatda
`document.ErrMarkedForDeletion` (409, kod `marked_for_deletion` — `posting`dagi bilan bir xil). UI:
saqlangan, belgilanmagan hujjat sahifasida "Bosqich" tanlagichi (nomlari `state_synonyms` bilan), xato
bo'lsa avvalgi qiymat qaytadi. Test: `api/state_change_test.go` (SQLite + Postgres, demo `Expense`).
**Hali yo'q:** o'tish grafigi/ruxsat (rol) bilan cheklash, bosqich o'zgarishi tarixi, bosqichni
ro'yxatdan filtrlash (API'da `?state=` filtri bor, UI'da yo'q), Tengo'da bosqichga bog'liq mantiq.

**Muhit (2026-09-19):** Temp tozalovchisi scratchpad'ni (jumladan vaqtinchalik PostgreSQL klasteri va
brauzer QA skriptlarini) yana o'chirdi. Endi ular repo ichidagi gitignore'langan papkada:
`_git_backup/pgdata` (klaster: `pg_ctl -D _git_backup/pgdata -o "-p 55432 -c listen_addresses=127.0.0.1" start`,
`initdb -A trust -U irmoq`, baza `irmoq_test`), `_git_backup/qa/` (`runqa.mjs` — patchright + tizim Chrome,
demo server: `irmoqapi -schema schema -backend sqlite -db demo.db -addr 127.0.0.1:8083 -apply-ddl`).

## UI sahifalash va `order=desc` (2026-09-19)

`storage.Query.OrderDesc` (OrderBy'ning hamma ustunlari DESC; Postgres + SQLite, testlar
`TestIntegration_Find_OrderDesc`/`TestSQLite_Find_OrderDesc`), API `order=asc|desc`
(`applyListFilters`; noto'g'ri qiymat 400). UI (`app.js`): `PAGE_SIZE=50`, `pagedQuery`/`pageRows`/
`pagerEl`; sahifa `state.pages` da ro'yxat kaliti bo'yicha, boshqa ro'yxatga o'tganda va "belgilanganlarni
ko'rsatish" almashtirilganda tozalanadi; bo'shab qolgan sahifa (hujjat o'chirilgach) 1-sahifaga qaytadi.
Hujjatlar va provodka jurnali "eng yangisi tepada" endi serverda (`order=desc`), butun ro'yxatni
olib teskarilash yo'q. Brauzerda 55 hujjat bilan tasdiqlandi (50 + 5, "Далее" o'chadi, nav'dan
qaytganda 1-sahifa). **Hali yo'q:** registr harakatlari va ma'lumot registri sahifalash (registr qoldig'i
hozir harakatlar kalitlaridan quriladi — alohida "barcha qoldiqlar" endpoint'i kerak), `preloadRefs`
(havola nomlari uchun butun ma'lumotnoma) hamon to'liq yuklanadi, hisobotlar (`reportMaxRows` bilan cheklangan).

## SQLite: decimal ustunlarga kanonik-shakl CHECK (2026-09-19)

Aniq yig'indi (`sumExpr`: `SUM(CAST(REPLACE(col,'.','') AS INTEGER))`) nuqtani olib tashlaydi — bir
ustunda turli shkala ("10.5" va "10.500") aralashsa yig'indi JIM 10 barobar noto'g'ri chiqadi.
Yozish yo'li (`toDBValue`) doim `StringFixed(scale)` beradi, lekin qo'lda tahrir, import yoki
kelajakdagi migratsiya bundan o'tib ketishi mumkin. Shuning uchun `fieldColumn`da (yagona joy) har
decimal ustun `sqliteDecimalCheck(col, scale)` oladi: faqat raqam/nuqta/minus, minus faqat boshida
bitta, aynan bitta nuqta va aynan `scale` xonali kasr (scale 0 — nuqtasiz); NULL o'tadi. Ulchov
(modernc, xotirada, indekssiz — eng yengil holat): +~0,85 mks/qator, baza kattalashganda o'smaydi
(200k va 1M qatorda bir xil), o'qish/SUM ta'sirsiz. PostgreSQL'da kerak emas (`NUMERIC`).
Eslatma: SQLite'da mavjud jadvalga `ALTER` bilan CHECK qo'shib bo'lmaydi — bu o'zgarishdan oldin
yaratilgan bazalarda CHECK yo'q (sxema versiyasi YAML'dan hisoblanadi, DDL'dan emas). Test:
`storage/sqlite/decimal_check_test.go` (26 holat, jumladan NULL). Kuzatuv: `_git_backup/ext/onebase`
(tahlil uchun klon qilingan tashqi repo) `gofmt -l .` natijasini ifloslantiradi — `gofmt`ni papkalar
bo'yicha ishga tushiring (`api businesslogic cmd document launcher metadata posting standalone storage`).
Tahlil hujjati: `docs/register_balances_analysis.{md,html}` (OneBase/1С/SAP, `ListBalances` va `_totals` taklifi).

## Registr qoldiqlari: Ibrohim qarorlari (2026-09-19) — MUZLATILGAN, OneBase namunasi

Tahlil: `docs/register_balances_analysis.{md,html}` (OneBase/1C/SAP). Ibrohim quyidagilarni tanladi:

1. **Ishora modeli — OneBase'dagidek, lekin INGLIZCHA**: resurs "kiritilgan" ko'rinishda, yo'nalish alohida
   ustunda (`movement_kind`: `receipt` / `expense`; 1C English `RecordType.Receipt/Expense`), qoldiq =
   `SUM(CASE WHEN movement_kind='receipt' THEN x ELSE -x END)`. (Hozirgi "ishorali resurs" modeli
   O'ZGARADI — hali bajarilmagan; OneBase'dagi `ELSE -x` tuzog'i — noma'lum qiymatning jim chiqim
   bo'lishi — bizda CHECK (faqat ikki qiymat) bilan yopiladi.)
2. **Qatlamlar OneBase'dagidek** (avval "lyotda" hisob, ustiga ixtiyoriy `totals`), LEKIN **bitta qoldiq
   generatori** — risk (ikki yo'lning ajralib ketishi) kerak emas: totals generator ichidagi optimizatsiya,
   alohida yo'l emas; "totals == lyotda" invariant-testi va `check` buyrug'i majburiy.
3. **Totals mazmuni — OneBase'dagidek**: oylik sof aylanma (o'lchovlar × `YYYY-MM`), `Ostatki(AsOf)` =
   oldingi oylar + oy dumi. (Ibrohim "gibrid jorij-totals qatori"ni tanlamadi — qo'shilmaydi.) Yangilash —
   delta (`+=`), OneBase'dagi tuple-qayta-hisob emas (Unpost/Post qatorlari aniq ma'lum).
4. **Oy chegarasi — OneBase'dagidek**: UTC oy kaliti (`period` "devor soati" `Z` bilan, shuning uchun
   foydalanuvchi ko'rgan oy bilan bir xil).
5. **Buxgalteriya registri — bizniki (1C usuli) qoladi**: alohida `subconto_dt`/`subconto_ct`, hisobga
   bog'liq subconto.
6. **Bo'shliq YO'QOTILISHI SHART**: subconto kesimida qoldiq/aylanma — BAJARILDI (pastga qarang).

Bajarish tartibi: (a) subconto aylanma-saldo [BAJARILDI 2026-09-19]; (b) `movement_kind` ishora modeli
(barcha registrlar, ikkala backend, businesslogic `kind:`, demo sxema, API/UI); (c) yagona qoldiq
generatori + `ListBalances` (sahifalanadigan) + ro'yxat UI; (d) registr `totals` (oylik aylanma, delta);
(e) buxgalteriya totals (`account_id` + kanonik subconto kaliti + oy, dt/kt yarimlari). Tarixni siqish —
kechiktirilgan (MVP'dan tashqari, faqat haqiqiy hajm muammosida).

### (a) Aylanma-saldo subconto kesimida — QURILDI

`storage.Engine.ListLedgerTurnover(LedgerTurnoverQuery)` → `[]LedgerTurnoverRow` (postgres: `turnover.go`,
sqlite: `turnover.go`). Har provodka IKKI "yarim"ga (debit_account+subconto_dt / credit_account+
subconto_ct, `UNION ALL`), guruhlash hisob + tanlangan subconto turlari (`sub ->> 'Tur'` /
`json_extract`); opening = `From`dan oldin (net Dt−Kt), aylanma = [From, To], closing = To gacha;
`HideZero`, filtr `Subconto{tur: qiymat}`, `Limit/Offset`. SQLite'da yig'indi aniq butun son
(`scalarExpr`, `SUM` float emas), PostgreSQL'da NUMERIC. Subconto turi nomi SQL matniga yoziladi —
qat'iy identifikator regexp'i bilan tekshiriladi (test: SQL-injection urinishi rad etiladi).
API: `POST /api/v1/ledgers/{name}/turnover` (`resources`, `accounts` [nom/kod/ID], `by`, `subconto`,
`from`, `to`, `hide_zero`, `limit`, `offset`; noma'lum subconto/hisob/sana/manfiy limit — 400).
UI: `#/turnover/<Registr>` (davr, hisob, subconto turlari, nol qatorlarni yashirish, 50 tadan sahifa);
havola ledger sahifasi va hisoblar rejasidagi aylanma-saldo sarlavhasida. Testlar: `storage/{sqlite,
postgres}/turnover_test.go` (bir xil stsenariy), `api/turnover_integration_test.go` (demo sxema, ikkala
backend), brauzerda tasdiqlandi (kontragent kesimida 6010: 12 000 / 5 000).
**Hali yo'q:** aylanma-saldoda `subconto` bo'yicha QISMAN filtr indeksi (PostgreSQL GIN, SQLite normallashtirilgan
jadval) — hozir JSON ifoda bo'yicha to'liq skan; hisoblar guruhi bo'yicha yig'indi; CSV eksport.

### (b) `movement_kind` ishora modeli — QURILDI (2026-09-19)

Accumulation registr jadvalida `movement_kind` (`receipt` | `expense`; PG `VARCHAR(8) NOT NULL CHECK`,
SQLite `TEXT NOT NULL CHECK`); resurs qiymati kiritilganicha (manfiy = storno). Qoldiq =
`SUM(CASE WHEN movement_kind='receipt' THEN x ELSE -x END)` — PG `NUMERIC`, SQLite aniq butun son
(`signedSumExpr`). O'zgargan joylar: `metadata` (`MovementReceipt/Expense/MovementKinds/
MovementKindColumn`, `movement_kind` `reservedFieldNames`da, `StorageFormat="2"` sxema versiyasi hash'iga
kiradi — eski bazalar aniq "boshqa versiya" xatosi bilan rad etiladi), `storage/{postgres,sqlite}` (DDL,
`BatchGetBalances` Engine+Tx), `businesslogic.validateMovementFields` (`movement_kind` MAJBURIY, faqat ikki
qiymat, katta-kichik harf/bo'sh joy/rus so'zi rad etiladi), demo skriptlar (`Receipt`: `"receipt"`,
`Sale`: `"expense"`, miqdor musbat, `.neg()` kerak emas), API (`GET /registers/*` javobida
`movement_kind`, `?movement_kind=` filtri; enum filtri endi noto'g'ri qiymatda 400), hisobotlar (registr
manbasi: `movement_kind` implicit maydon, resurslar hisobotda yo'nalish bo'yicha ISHORALANGAN —
`signRegisterResources`), UI (harakatlar jadvalida "Вид движения/Harakat turi" ustuni, `movement.*` kalitlari),
hujjatlar (AGENTS.md 12-qoida, buxgalter `schema/AGENTS.md`, `businesslogic/README.md`). Testlar:
`TestRun_MovementsAdd_MovementKind`, `TestSQLite_/TestIntegration_MovementKind_SignedBalanceAndCheck`
(qoldiq 100−30+(−5)−(−2)=67, CHECK), `TestSQLite_/TestIntegration_MovementKind` (API, demo sxema, hisobot
jami 6 — xom 14 emas). **Eski bazalar** (`dist/irmoq-demo.db` va h.k.) yangi versiya bilan ochilmaydi —
migratsiya yo'q, yangi baza kerak.
Keyingi: (c) yagona qoldiq generatori + `ListBalances` + saralanadigan ro'yxat UI; (d) registr `totals`;
(e) buxgalteriya totals.

### (c) Yagona qoldiq generatori + `ListBalances` — QURILDI (2026-09-19)

`storage.Engine.ListBalances(ListBalancesQuery{Register, Dimensions, Resources, Filter, AsOf, HideZero,
Limit, Offset})` → `[]BalanceRow`. **Bitta generator (Ibrohim qarori)**: ikkala backend'da `balanceSQL`
(SQL quruvchi) va `scanBalanceRows` (o'quvchi) `BatchGetBalances` bilan UMUMIY — yo'nalish bo'yicha
ishoralangan yig'indi (`signedSumSQL` / `signedSumExpr`) YAGONA joyda. Invariant-test: har kalit uchun
`ListBalances` == `BatchGetBalances` (`storage/{sqlite,postgres}/list_balances_test.go`, shu jumladan
HideZero, filtr, AsOf, sahifalash, xato holatlari). API: `GET /api/v1/registers/{name}/balances`
(qarang `api/README.md`); UI: registr sahifasi — "Joriy qoldiq" shu endpoint'dan, sahifalangan va
harakatlar ro'yxatidan MUSTAQIL (avval qoldiq harakatlar kalitlaridan qurilar edi — sahifalash uni
buzardi). Tuzatish: `pagedQuery` `include_deleted`ni faqat o'chirish belgisi bor ro'yxatlarga yuboradi
(avval "belgilanganlarni ko'rsatish" yoqilgach ledger sahifasi 400 berishi mumkin edi). Testlar:
`api/list_balances_integration_test.go` (demo sxema, ikkala backend); brauzerda 55 tovar bilan
tasdiqlandi (50 + 5, harakatlar alohida sahifada).
Keyingi: (d) registr `totals` (oylik aylanma, delta, `totals: {enabled: true}`, generator ichida);
(e) buxgalteriya totals.

### (d) Registr jamlanmalari (`totals`) — QURILDI (2026-09-19)

Sxemada `totals: {enabled: true}` (faqat `type: balance` registr; turnover'da — yuklash xatosi; yoqish/o'chirish
sxema versiyasini o'zgartiradi). Ibrohim qarorlari: OneBase namunasi, **oylik SOF ishorali aylanma**, UTC oy
kaliti, generator BITTA (`planBalance` ichida optimizatsiya, alohida yo'l emas), xavf yo'q.

- **Jadval** `totals_<Nom>`: o'lchovlar + `month` ("YYYY-MM", UTC) + resurslar (ishorali: receipt +, expense −)
  + `mov_count` (harakatlar soni). Yangilash — DELTA, harakatlar bilan BIR tranzaksiyada (`Tx.BulkInsert`,
  `Tx.DeleteWhere`/Unpost, `Engine.Insert`): PG — `INSERT ... ON CONFLICT DO UPDATE` (qo'shish), SQLite —
  Go'da o'qib-yozish (bitta yozuvchi, `BEGIN IMMEDIATE`). `mov_count` 0 ga tushsa qator o'chiriladi — shunda
  "harakati qolmagan kalit" jamlanma yo'lida ham ko'rinmaydi (lyotda yo'li bilan bir xil).
- **O'qish**: `AsOf` yo'q — `SUM(totals)`; `AsOf` bor — oldingi oylar jamlanmasi (`month < AsOf oyi`) + oy
  "dumi" harakatlardan (`period >= oy boshi AND <= AsOf`) `UNION ALL`. PostgreSQL `timestamptz` mikrosekundga
  yumaloqlaydi — `TotalsSpec.PeriodPrecision` oy kalitini SAQLANGAN qiymatdan hisoblash uchun (aks holda
  `23:59:59.999999999` oy chegarasida noto'g'ri oyga tushardi).
- **Invariant-test** (`storage/{sqlite,postgres}/totals_test.go`): jamlanma yo'li == lyotda yo'li (ListBalances,
  BatchGetBalances, filtr, HideZero, 10 ta AsOf lahzasi — oy chegaralari nanosekund aniqligida), Unpost,
  orqa sana, storno, Engine.Insert, `CheckTotals` buzilishni topadi, `RebuildTotals` tuzatadi, `SyncTotals`.
- **Ulash**: `Engine.ConfigureTotals(reg)` — ishga tushishda bir marta (`cmd/irmoqapi`, `standalone`,
  `cmd/irmoqdemo`); `SyncTotals` — jamlanma bo'sh, harakatlar bor bo'lsa (totals keyin yoqilgan) qayta quradi.
  Xizmat buyrug'i: `irmoqapi -totals check|rebuild` (bajarib to'xtaydi). Demo sxema `Stock`da yoqilgan —
  barcha demo API testlari jamlanma yo'lidan o'tadi. Configure chaqirilmagan Engine jamlanmani YURITMAYDI va
  ishlatmaydi (lyotda — to'g'ri, faqat totals jadvali eskiradi; shuning uchun har ishga tushirishda Configure).
- `metadata/totals_test.go`: yoqilgan / o'chirilgan / yo'q, turnover rad etiladi, sxema versiyasi o'zgaradi.
- **Tuzatish (2026-12-19, Ibrohim qarori)**: delta HAR QATOR bo'yicha ustun shkalasigacha yumaloqlangan qiymatdan
  hisoblanadi (`storage/totals.go` `storedValue`; `MovementDeltas` va `LedgerDeltas`). Sabab: baza qatorni shkalagacha
  yumaloqlab saqlaydi, delta esa yumaloqlanmagan qiymatdan yig'ilib, faqat yig'indi yumaloqlanardi — skript `.round()`
  qo'ymagan qiymatlarda jamlanma harakatlardan farq qilardi (0.004 + 0.004: qatorlar 0.00, jamlanma 0.01; chiqim 0.005
  Unpost'dan keyin qoldiqni 0.01 ga oshirib qoldirardi; ledger'da debet aylanma != kredit aylanma). Rad etilgan variant:
  shkaladan ortiq qiymatni `convertFieldValue`da rad etish — ishlayotgan mijoz skriptlarini sindirishi mumkin. Tuzatish
  ILGARI buzilgan jamlanmani o'zi to'g'rilamaydi: `irmoqapi -totals check`, kerak bo'lsa `-totals rebuild`.
  Testlar: `storage/totals_test.go`, `storage/{sqlite,postgres}/totals_scale_test.go`, `.../ledger_totals_scale_test.go`.
Hali yo'q: (e) buxgalteriya registri totals; jamlanmani API orqali `as_of`ni UI'da tanlash; tarixni siqish.

### (e) Buxgalteriya registri jamlanmalari (`totals`) — QURILDI (2026-09-19)

Sxemada `kind: accounting_register` YAML'ida `totals: {enabled: true}` (registr jamlanmasi bilan bir xil falsafa:
OneBase namunasi, oylik aylanma, UTC oy kaliti, delta, generator BITTA, xavf yo'q). 1C usuli saqlanadi: debet va
kredit ALOHIDA yarimlar.

- **Jadval** `ltotals_<Nom>` (`totals_` emas — Register va AccountingRegister bir xil nomli bo'lishi mumkin):
  `account` + `subconto` (kanonik JSON: PG `JSONB`, SQLite `TEXT`, kalitlar tartiblangan) + `month` ("YYYY-MM", UTC) +
  har resurs uchun `<res>_dt` / `<res>_ct` + `mov_count` (yarimlar soni); PK (account, subconto, month). Har provodka IKKI
  yarim beradi (debit_account+subconto_dt, credit_account+subconto_ct) — har biri o'z qatoriga delta bo'lib qo'shiladi,
  `debit == credit` hisobda ham (ikki yarim bitta qatorga tushadi). `mov_count` 0 ga tushsa qator o'chadi.
- **Yagona generator** — provodka "yarimlari" manbasi (`halvesSQL`, ikkala backend): ustunlar `account, sub, period,
  d_<res>, c_<res>`. `BatchGetLedgerBalances` VA `ListLedgerTurnover` (subconto kesimidagi aylanma-saldo) bir xil manbadan
  foydalanadi. Jamlanma yoqilgan bo'lsa: chegara oyidan oldingi oylar jamlanmadan (period = oy boshi), qolgani provodkalardan.
  Chegara: `AsOf` (balans); `From` (aylanma), yo'q bo'lsa `To`; ikkalasi yo'q — hammasi jamlanmadan. Jamlanma qatorlari
  chegara oyidan oldingi bo'lgani uchun "From'dan oldin/To'gacha" shartlari o'zgarishsiz ishlaydi (opening = jamlanma).
  `To` chegara oyidan oldin (noto'g'ri diapazon) — jamlanma ishlatilmaydi.
- **Yozish**: `Tx.BulkInsert` / `Tx.DeleteWhere` (Unpost) / `Engine.Insert` — provodka bilan BIR tranzaksiyada
  (PG — `ON CONFLICT DO UPDATE` qo'shish, SQLite — Go'da o'qib-yozish). Qulf kaliti o'zgarmadi (hisob ID): jamlanma
  Lock tartibiga yangi kalit qo'shmaydi. PG `timestamptz` mikrosekundi — registr jamlanmasidagi kabi (`PeriodPrecision`).
- **Ulash/xizmat**: `Engine.ConfigureTotals(reg)` registr va ledger jamlanmalarini birga sozlaydi; `SyncTotals`,
  `CheckTotals` ikkalasini ham qamraydi (ledger uchun `Register` maydonida registr nomi, `Dims: account/subconto`, kalitlar
  `<res>_dt/_ct`); `RebuildLedgerTotals(ledger)` qo'shildi; `irmoqapi -totals check|rebuild` ledger'larni ham qayta quradi.
  Demo `Journal`da yoqilgan — barcha demo API testlari (Post, balans, aylanma-saldo, Unpost) jamlanma yo'lidan o'tadi.
- **Test**: `storage/{postgres,sqlite}/ledger_totals_test.go` — jamlanma yo'li == lyotda yo'li: hisob balansi (hozirgacha +
  10 ta AsOf), aylanma-saldo (hammasi, hisob/subconto kesimi, HideZero, filtr, hisoblar, barcha From/To chegara juftliklari),
  yozish/Unpost/qayta o'tkazish/`Engine.Insert`/orqa sana/storno/subconto o'tkazmasi (Dt==Kt hisob), `CheckTotals` buzilishni
  topadi, `RebuildLedgerTotals` tuzatadi, `SyncTotals`. `metadata/totals_test.go`: yoqilgan/o'chirilgan/yo'q + versiya.
- **Kuzatuv**: SQLite/PG'da provodka balansida yig'indisi NOL bo'lgan tomon "0" (SQLite) yoki ustun shkalasi (PG jamlanma
  yo'lida "0.00") ko'rinishi mumkin — qiymat teng, faqat matn shakli farq qiladi (testlar decimal tenglik bilan tekshiriladi).
Hali yo'q: ledger uchun `as_of` UI tanlovi, jamlanma bo'yicha hisoblar guruhi yig'indisi, subconto qismi filtri uchun indeks,
tarixni siqish (svyortka) — Ibrohim qarori: hozircha kerak emas.

## Ishlash o'lchovi (benchmark) va registr "qoldiq va aylanmalar" QURILDI (2026-09-19)

### Benchmark — OneBase usulida (Go-mikrobenchmark, faqat `-bench` bilan)

`internal/benchdata` (sun'iy ma'lumot generatori + ikkala backend uchun UMUMIY to'plam) va `storage/{postgres,sqlite}/bench_test.go`.
Ishga tushirish: `IRMOQ_TEST_DATABASE_URL=... IRMOQ_BENCH_ROWS=1000000 go test -run NONE -bench Balances -benchtime 5x -timeout 90m
./storage/postgres` (SQLite — URL kerak emas). Har senariy "plain" (jamlanmasiz) va "totals" variantida. Ma'lumot: 10 ombor x 1000 tovar,
2 yil, `rows` ta harakat va `rows` ta provodka (62-hisob har provodkada — "issiq"). To'liq natijalar: `docs/bench/*_2026-09-19.txt`.

1 000 000 harakat + 1 000 000 provodka (i5-9600K), ms/op, plain -> totals:

| Senariy | PostgreSQL | SQLite |
|---|---|---|
| Qoldiq, bitta kalit | 0.35 -> 0.32 | 0.29 -> 0.11 |
| Qoldiq, bitta kalit, AsOf | 0.35 -> 0.41 | 0.63 -> 0.51 |
| ListBalances, 50 ta sahifa | 3.5 -> 0.56 | 41 -> 6.9 |
| **ListBalances, 50 ta sahifa, AsOf** | **1.9 -> 117 (yomonlashdi)** | **18 -> 699 (yomonlashdi)** |
| ListBalances, ombor filtri | 3.5 -> 0.61 | 36 -> 25 |
| Ikkinchi o'lchov bo'yicha filtr | 67 -> 32 | 2.3 -> 2.6 |
| Ledger balansi, issiq hisob | 584 -> 3.4 | 1857 -> 10 |
| Ledger balansi, issiq hisob, AsOf | 196 -> 13 | 3654 -> 11 |
| Ledger aylanma-saldo, issiq hisob, subconto, oy | 944 -> 42 | 1759 -> 201 |
| Ledger aylanma-saldo, barcha hisoblar, oy | 557 -> 212 | 1969 -> 227 |
| Post, 10 harakat | 2.0 -> 5.5 | 5.2 -> 10.8 |
| Post, 10 provodka | 1.3 -> 3.9 | 2.1 -> 4.5 |

Hajm (PG): register_stock 268 MB / totals_stock 34 MB (240 000 qator, siqish 4x); ledger 327 MB / ltotals 2.5 MB (12 048 qator, siqish 83x).

**Xulosalar:** (1) bitta kalit qoldig'i jamlanmasiz ham tez (indeks) — jamlanma asosan "issiq" ledger hisoblari va ro'yxatlar uchun
(ledger'da 50-1000 marta); (2) **topilgan nuqson**: totals yoqilgan registrda `ListBalances` + `AsOf` + `Limit` sahifasi plain'dan
60-40 marta sekin (UNION ALL manba oqimli GROUP BY'ni buzadi, butun jadval yig'iladi) — tuzatish kerak; (3) Post 2-3 marta sekinroq (har delta
alohida so'rov) — bitta so'rovga yig'ish mumkin; (4) SQLite 1M ma'lumotni yozish 5 daqiqa, PG 1 daqiqa (bir martalik).
**Ehtiyot:** siqish (4x registr) `(kalit, oy)` boshiga harakat soniga bog'liq; ma'lumot shakli sun'iy.

### Registr "qoldiq va aylanmalar" (1C: `ОстаткиИОбороты`) — OneBase usuli

`storage.Engine.ListRegisterTurnover(RegisterTurnoverQuery{Register, Dimensions, Resources, Filter, From, To, HideZero, Limit, Offset})`
-> `RegisterTurnoverRow{Dims, Opening, Receipt, Expense, Closing}` (ikkala backend, `register_turnover.go`). OneBase'dagi
`genBalancesAndTurnoversFromTotals` bilan bir xil g'oya: bitta so'rov, uch manba UNION ALL — (1) From oyidan oldingi oylar jamlanmasi (jamlanma
yoqilgan bo'lsa), (2) oy boshidan From'gacha "dum" harakatlar (ishorali; jamlanmasiz — From'dan oldingi BARCHA harakatlar), (3) [From, To]
davr harakatlari (receipt va expense ALOHIDA) — so'ng o'lchovlar bo'yicha GROUP BY. Kirim/chiqim doim harakatlardan (jamlanma sof ishorali,
Ibrohim qarori: jamlanmaga kirim/chiqim qo'shilmaydi). Closing = Opening + Receipt − Expense. `From` yo'q — boshlang'ich qoldiq nol; `To` yo'q —
yuqori chegarasiz. `HideZero` — boshlang'ich, kirim va chiqimi nol kalitlar yashirinadi. Yig'indilar backend'da aniq. Tartib — o'lchovlar.
API: `GET /api/v1/registers/{name}/turnover?from=&to=&hide_zero=&limit=&offset=&resources=&<o'lchov>=` (faqat balance registr).
UI: `#/regturnover/<Registr>` (registr sahifasidagi "Qoldiq va aylanmalar: davr" tugmasi), davr, nol qatorlarni yashirish, 50 tadan sahifa.
i18n: `regturn.*` (4 katalog). Testlar: `storage/{postgres,sqlite}/register_turnover_test.go` — mustaqil hisob (oracle) bilan solishtirish, jamlanmali
va jamlanmasiz Engine, barcha From/To chegara juftliklari, storno, filtr, HideZero, sahifalash, xatolar; `api/register_turnover_integration_test.go`
(demo sxema, ikkala backend); brauzerda tasdiqlandi.
Hali yo'q: davriylik (kun/oy bo'yicha bo'lish), hisobot manbasi sifatida, CSV; yuqoridagi benchmark nuqsonlari (ListBalances+AsOf, Post delta).

### Benchmark topilmalari — TUZATILDI (2026-09-19)

1. **`ListBalances` + `AsOf` + `Limit`** (jamlanma yoqilgan registr): jamlanma yo'li ("oldingi oylar UNION ALL oy dumi") sahifadan
   OLDIN butun jadvalni yig'ardi (UNION ALL oqimli GROUP BY + LIMIT ni buzadi). `totalsForList` (postgres/sqlite `totals.go`): AsOf + Limit
   holatida sahifa harakatlardan oqimli hisoblanadi (nil jamlanma), jamlanma — sahifasiz yoki AsOf'siz so'rovlarda. PG 1M: 117 -> 2.3 ms.
   Testlar: totals invariant testlariga "asof+sahifa" solishtirish qo'shildi. (SQLite 1M qayta o'lchanmagan; qoida bir xil.)
2. **Post'dagi jamlanma xarajati**: PG — `storage/postgres/totals_batch.go`: delta'lar bo'laklab BITTA `INSERT ... VALUES (...),(...) ON CONFLICT
   DO UPDATE` bilan (manfiy deltada bitta `DELETE ... IN`); 200k: registr Post 5.5 -> 2.0 ms (jamlanmasiz 1.05), ledger 3.9 -> 1.8 (1.1).
   SQLite — `totals_stmt.go`: takroriy so'rovlar bir marta tayyorlanadi (3+ delta bo'lsa); 200k: registr 4.3 ms (jamlanmasiz 2.6),
   ledger 3.6 (3.5). Mavjud invariant testlar (Unpost manfiy delta, mov_count=0 o'chirish) o'tdi.

**Yangi topilma (hali tuzatilmagan):** `Register_Turnover_Month_Page50` (registr "qoldiq va aylanmalar", bir oy, barcha kalitlar, sahifa) 1M da PG'da
~320-480 ms, jamlanma bilan ham deyarli farq yo'q: oy oralig'i (`period`) bo'yicha manba `(o'lchovlar, period)` indeksida period boshlovchi emas —
butun jadval skanlanadi. Yo'l: registr jadvaliga `(period)` indeksi (yozishga ~1 ta indeks qo'shimcha xarajat) — o'lchab, alohida qaror.

### Registr jadvalida `(period)` indeksi — o'lchandi va QO'SHILDI (2026-09-19)

Sabab: `(o'lchovlar, period)` indeksida period boshlovchi emas — davr oralig'idagi so'rovlar (qoldiq va aylanmalar, jamlanma dumi)
butun jadvalni skanlardi. Ikkala backend DDL'iga `idx_register_<nom>_period ON (period)` qo'shildi. A/B (benchmarkda
`IRMOQ_BENCH_NO_PERIOD_INDEX=1` indeksni olib tashlaydi; natijalar `docs/bench/*period_index*`):

| | PostgreSQL 1M | SQLite 300k |
|---|---|---|
| Aylanma, bir oy, barcha kalitlar (jamlanmasiz) | 551 -> 375 ms | 408 -> 244 ms |
| Aylanma, bir oy, barcha kalitlar (jamlanma bilan) | 318 -> 166 ms | 689 -> 192 ms |
| Post, 10 harakat (jamlanmasiz) | 1.60 -> 1.84 ms | 2.7 -> 3.7 ms |
| Jadval hajmi | 267 -> 288 MB (+8%) | — |
| Boshqa o'lchangan senariylar | o'zgarmadi | o'zgarmadi |

Xulosa: davr bo'yicha hisobotlarda 1.5-3.6 marta tezroq; narxi — yozishda PG +10-15%, SQLite ~+30%, hajm +8%. Qolgan sekinlik
(PG 166 ms) — asosiy tarkibiy: barcha 10 000 kalit uchun boshlang'ich qoldiq = oldingi oylar jamlanmasini yig'ish (O(kalitlar x oylar), OneBase
va tanlangan "oylik sof aylanma" dizaynining tabiiy narxi). Indeks kerak bo'lmasa (faqat bitta kalit so'rovlari) uni opt-in qilish mumkin.

### Registr aylanmasi davr bo'yicha (1C: `Обороты(..., Периодичность)`) — QURILDI (2026-09-19)

`storage.Engine.ListRegisterPeriodTurnover(RegisterPeriodTurnoverQuery{Register, Period, Dimensions (guruhlash), Resources, Filter, From, To, HideZero,
Limit, Offset})` -> `RegisterPeriodTurnoverRow{Period, RecorderType, Dims, Receipt, Expense, Turnover}` (ikkala backend, `period_turnover.go`).
OneBase `Обороты()` darajasi: hisob FAQAT harakatlardan (jamlanma sof ishorali, kirim/chiqimni ajratmaydi), harakatsiz davr qatori CHIQMAYDI,
boshlang'ich/oxirgi qoldiq YO'Q (yig'ma qoldiq talab qiladi; `ListRegisterTurnover` — davrsiz variant). Darajalar (`storage.PeriodLevels`): day, week,
month, quarter, year, recorder (hujjat bo'yicha) — OneBase'da secund/daqiqa/soat/dekada/yarim yil yo'q, biz ham qo'shmadik (1C'da bor deb eslayman).
Davr kaliti (UTC, "devor soati"): day `2026-09-05`, week — HAFTA BOSHI (dushanba) sanasi `2026-08-31` (ISO hafta raqami emas: yil chegarasida
backend'lar farq qilmasligi uchun; PG `date_trunc('week')`, SQLite `date(p,'-6 days','weekday 1')`), month `2026-09`, quarter `2026-Q3`, year `2026`,
recorder — hujjat id (+ `recorder_type`). Tartib: davr, keyin o'lchovlar (recorder — hujjatning birinchi harakati vaqti). `Dimensions` bo'sh — davr bo'yicha
jami; filtr istalgan o'lchov bo'yicha (identifikator regexp bilan tekshiriladi).
API: `GET /api/v1/registers/{name}/period-turnover?period=&by=<o'lchov,..>&from=&to=&hide_zero=&limit=&offset=&<o'lchov>=` (umumiy parametr tahlili
`parseTurnoverParams` `/turnover` bilan bir xil). UI: "Qoldiq va aylanmalar" sahifasida "Davr bo'yicha bo'lish" tanlovi + "Guruhlash" (o'lchov katakchalari);
hujjat darajasida hujjatga havola. i18n `regturn.period*`. Testlar: `storage/{postgres,sqlite}/period_turnover_test.go` (mustaqil hisob, yil/chorak/oy/hafta
chegaralari, storno, bir kunda kirim=chiqim, filtr, HideZero, sahifalash, xatolar), `api/register_turnover_integration_test.go`; brauzerda tasdiqlandi.
Hali yo'q: davr bo'yicha boshlang'ich/oxirgi qoldiq (yig'ma qoldiq), harakatsiz davrlarni to'ldirish (1C `МетодДополнения`), CSV, hisobot manbasi/diagramma.

### Hisobot manbasi `RegisterTurnover.<Registr>` — QURILDI (2026-09-19)

`kind: report`, `source: RegisterTurnover.Stock`, `period: day|week|month|quarter|year` (majburiy; faqat shu manbada; hujjat darajasi hisobotda yo'q).
Maydonlar (`metadata.TurnoverReportFields`): `period` (matn, davr kaliti), registr o'lchovlari, har resurs uchun `<res>_receipt`, `<res>_expense`,
`<res>_turnover` (resurs turi/shkalasi; sinonim "<resurs nomi> — Kirim/Chiqim/Aylanma"). Faqat `balance` registr. Hisob SQL'da
(`ListRegisterPeriodTurnover` — 100 000 qatorli xotira chegarasi manba qatorlariga emas, natija qatorlariga tegishli), keyin mavjud hisobot mexanizmi
(group_by, totals, sort, format, chart) natija ustida ishlaydi. Filtr: registr o'lchovlari (tenglik) va davr oralig'i `moment__from` / `moment__to` (UI
"Davr" timestamp filtri). Demo: `reports/stock_turnover_by_month.yaml` (oy bo'yicha kirim/chiqim/aylanma + diagramma). Konfigurator hisobot konstruktori:
manbalar ro'yxatida `RegisterTurnover.*`, "Davr" tanlovi, `period` saqlanadi. Testlar: `metadata/report_test.go`, `api/reports_test.go`,
`api/configurator_report_test.go`; brauzerda tasdiqlandi.

### Davr bo'yicha boshlang'ich/oxirgi qoldiq (`WithBalances`) — QURILDI (2026-09-19)

`RegisterPeriodTurnoverQuery.WithBalances` (API `period-turnover?balances=true`): har (davr, o'lchovlar) qatori uchun `Opening`/`Closing` (1C:
`ОстаткиИОбороты(..., Периодичность)`). Usul: OneBase `ОстаткиИОбороты` manbalari (jamlanma oldingi oylar + oy dumi, jamlanmasiz — From'dan oldingi barcha
harakatlar; davr kaliti `''` sentinel) + [From, To] harakatlari davr kaliti bilan; GROUP BY (davr, o'lchovlar), so'ng OYNA FUNKSIYASI
`SUM(sof aylanma) OVER (PARTITION BY o'lchovlar ORDER BY davr ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING)` — boshlang'ich qoldiq = shu kalit
bo'yicha oldingi qatorlar (sentinel ham) yig'indisi; oxirgi = boshlang'ich + kirim − chiqim; sentinel qatorlar chiqarilmaydi. Yig'indilar aniq (PG NUMERIC,
SQLite butun). Faqat davrli darajalar (recorder — rad etiladi: hujjat bo'yicha qoldiq ma'nosiz). Harakatsiz davrlar chiqmaydi (1C `МетодДополнения` yo'q):
oldingi davrlarning aylanmasi keyingi davr boshlang'ich qoldig'iga kiradi. `Dimensions` — guruhlash to'plami (qolgan o'lchovlar bo'yicha qoldiq jamlanadi).
UI: "Davr bo'yicha bo'lish" tanlanganda "Har davr uchun boshlang'ich va oxirgi qoldiq" katakchasi (standart yoqilgan). Testlar: `storage/{postgres,sqlite}/
period_turnover_test.go` (`..._WithBalances`: mustaqil hisob, jamlanmali/jamlanmasiz Engine, day/week/month/quarter/year x barcha From/To juftliklari, guruhlash,
HideZero, filtr, recorder xatosi), `api/register_turnover_integration_test.go`; brauzerda tasdiqlandi.
Hali yo'q: `RegisterTurnover` hisobotida opening/closing maydonlari, harakatsiz davrlarni to'ldirish.

### UI bo'shliqlari yopildi (2026-09-19)

1. **Ma'lumot registri ro'yxati sahifalanadi** (avval 55 yozuv bitta so'rovda edi): `pagedQuery` + `pagerEl`, 50 tadan, tartib — PK (API bilan bir xil).
2. **Registr qoldig'i sanaga**: registr sahifasidagi "Joriy qoldiq" kartasida sana tanlash (`as_of`, bo'sh — hozirgacha); sarlavha "Остаток на <sana>".
   (Buxgalteriya registri/leder uchun sana tanlovi hali yo'q.)
Brauzerda tasdiqlandi (55 yozuv: 50 + 5; qoldiq 15 -> 31.08 sanasida 10). i18n: `reg.balance_at`.
Eslatma: `go:embed` — UI o'zgargach `irmoqapi`ni QAYTA yig'ish shart (eski binar eski UI'ni beradi).

### Hisobotda boshlang'ich/oxirgi qoldiq va harakatsiz davrlarni to'ldirish — QURILDI (2026-09-19)

**`fill_gaps` / `FillGaps` (1C `МетодДополнения`)**: `RegisterPeriodTurnoverQuery.FillGaps`, API `period-turnover?fill=true`, hisobotda `fill_gaps: true`, UI katakchasi.
Oraliqdagi (From/To yoki natijadagi eng erta/eng kech davr) HAR davr uchun har o'lchov guruhi qatori; harakatsiz davrda kirim/chiqim/aylanma nol, qoldiq
(so'ralgan bo'lsa) oldingi davr oxiridan KO'CHIRILADI. Neytral `storage.FillPeriodGaps` (`storage/period_fill.go`): faqat matnlar bilan ishlaydi — qiymatlar ko'chiriladi,
arifmetika YO'Q (decimal aniqligi buzilmaydi). Backend to'ldirishda sahifalash/HideZero'siz to'liq natija va (qoldiq so'ralsa) `Period == ""` "asos" qatorlarini
(From'dan oldingi qoldig'i nolmas guruhlar) beradi; SQL'da `cl = op + nn + rc − ex` (nn — o'z sof aylanmasi, asos qatori uchun). HideZero va Limit/Offset to'ldirishdan
KEYIN Go'da; davrlar soni `MaxFillPeriods` (20000) bilan cheklangan; natija tartibi — davr, keyin o'lchovlar (Go tartibi). Guruh = natijada harakati bor yoki
boshlang'ich qoldig'i nolmas o'lchov kombinatsiyasi (harakatsiz VA qoldig'i nol guruh chiqmaydi). recorder darajasida qo'llanmaydi.
**Nima uchun hisobot uchun shart**: to'ldirilmasa, davr bo'yicha yig'ilgan boshlang'ich qoldiq (hisobot totals'i) noto'g'ri bo'ladi — harakatsiz guruh o'sha davrda qatorsiz
qolib, umumiy qoldiqdan tushib ketadi (testda topildi: fevral boshlang'ichi 3.000 chiqdi, to'g'risi -1.500).

**Hisobot `balances: true`** (faqat `RegisterTurnover` manbasi): `<res>_opening`, `<res>_closing` maydonlari ("Количество — Начальный остаток"). Konfigurator: "Boshlang'ich/oxirgi
qoldiq" va "Harakatsiz davrlarni to'ldirish" katakchalari (opening/closing maydonlari faqat balances yoqilganda ro'yxatda). Demo: `reports/stock_balances_by_month.yaml`
(`balances` + `fill_gaps`). Cheklov: hisobotning "Итого" qatori davrlar bo'yicha oddiy yig'indi (opening/closing uchun ma'nosiz — yig'ma jamlanmaydi).
Testlar: `storage/{postgres,sqlite}/period_turnover_test.go` (`..._FillGaps`: to'liq to'r oracle'i, day/week/month/quarter/year x oraliq/faqat from/oraliqsiz x qoldiq bor-yo'q x
tovar kesimi bor-yo'q, filtr, sahifa, HideZero, recorder xatosi; jamlanmali/jamlanmasiz), `api/reports_test.go`, `api/register_turnover_integration_test.go`, `metadata/report_test.go`; brauzerda tasdiqlandi.

### Hisoblar rejasi aylanma-saldosi: guruh hisoblar yig'indisi va sana — QURILDI (2026-09-19)

`POST /api/v1/ledgers/{name}/balances` ga `"rollup": true`: so'ralgan GURUH hisoblar uchun barcha barg avlodlari (hisoblar rejasi bazadan, `parent_id`, dasturda qo'shilgan
hisoblar ham) balansining ANIQ yig'indisi (Debit/Kredit/Net; shopspring, resurs shkalasi bilan) — `api/ledgers.go` `expandGroupAccounts` + `rollupBalances`. Avlodlarning birortasida
provodka bo'lmasa guruh "topilmadi"; rollup'siz guruhning o'z balansi yo'q (guruhga provodka yozilmaydi). `as_of` avvaldan bor edi — rollup bilan birga ishlaydi.
UI: hisoblar rejasi sahifasidagi "Оборотно-сальдовая ведомость"da guruh qatorlari (qalin) va "Qoldiq sanasi" tanlovi. Testlar: `api/ledger_rollup_test.go` (demo sxema, ikkala backend:
9400 = 9410 + 9420 = 350.50, provodkasiz guruh, rollup'siz, as_of + rollup), brauzerda tasdiqlandi. Hali yo'q: ierarxik ko'rinish (daraxt/burma), guruh bo'yicha subconto kesimi.

### Hisobot "Итого": boshlang'ich/oxirgi qoldiq uchun chekka qiymat (2026-09-19)

`RegisterTurnover` hisobotida `<res>_opening` / `<res>_closing` "Итого" qiymati davrlar bo'yicha oddiy yig'indi EMAS: boshlang'ich = BIRINCHI davrning barcha qatorlari
boshlang'ich qoldig'i yig'indisi, oxirgi = SO'NGGI davrniki (`api/report_turnover.go` `overrideEdgeTotals`, manba qatorlaridan, aniq decimal). Guruhlangan hisobotda bunday
`totals` uchun `group_by`da `period` bo'lishi shart (metadata Link tekshiradi). Testlar: `api/reports_test.go` (opening jami 0.000, closing jami -0.500), `metadata/report_test.go`.

### SQLite 1M qayta o'lchandi (2026-09-19, `docs/bench/sqlite_1m_v2_2026-09-19.txt`)

Barcha tuzatishlar (totalsForList, period indeksi, tayyorlangan so'rovlar, ledger jamlanmasi) bilan, ms, plain -> totals:
- `ListBalances` + AsOf + Limit: totals varianti 699 -> 26 ms (tuzatish ishladi; plain 17 ms — farq ikkinchi ulanishning sovuq kesh ta'siri, yo'l bir xil).
- Ledger issiq hisob qoldig'i 1780 -> 9.8 ms, AsOf bilan 3357 -> 10.3 ms; aylanma-saldo (subconto, oy) 1537 -> 167 ms.
- Registr `ListBalances` sahifa 33.5 -> 5.7 ms; oylik "qoldiq va aylanma" (barcha kalitlar) 803 -> 257 ms.
- **Post (10 harakat): jamlanmasiz 2.5, jamlanma bilan 9.1 ms** (~3.6x) — SQLite'da jamlanma yozishi hamon ancha qimmat (delta = o'qish + UPSERT, decimal matn ustunlari
  tufayli Go'da qo'shish). Bir foydalanuvchi uchun yetarli; yaxshilash yo'li — bitta SQL bilan butun-son arifmetikasi (hali qilinmagan).
- 1M yozish 5 daqiqa 13 s (bir martalik), baza fayli 1.0 GB.

## SQLite -> PostgreSQL ko'chirish va "serverga o'tish vaqti" ogohlantirishi QURILDI (2026-09-19)

Ibrohim savoli: SQLite'da 3 yil ma'lumot to'plandi, baza sekinlashdi — client-server PostgreSQL'ga o'tilsa nima bo'ladi
(1C fayl varianti -> client-server o'tishi kabi)? Javob (o'lchangan, docs/bench): kichik/o'rta hajmda SQLite tezroq
(1M harakatda bitta kalit qoldig'i 0.11 vs 0.32 ms; 10 qatorli Post 9 vs 2.7 ms — bu Post'da PostgreSQL tezroq),
katta hajm va ko'p yozuvchida PostgreSQL. Shuning uchun ikkita narsa qurildi ("кўчириш ва огоҳлантириш"):

**1. Ko'chirish — `transfer` paketi** (`transfer.SQLiteToPostgres`, `transfer.FromFile`; buyruq: `irmoqapi -schema <papka>
-backend sqlite -db <fayl> -transfer-to "<PostgreSQL DSN>"`, standalone .exe'da ham `-transfer-to`; bajarilgach dastur
to'xtaydi). Eski test bazalari uchun EMAS — haqiqiy o'sish yo'li. Dizayn:
- Umumiy: manba `storage.Engine.Find` (keyset `id > oxirgisi`; id-siz jadvallar — ma'lumot registri offset bilan, hujjat
  tabel qismlari sarlavha sahifasi bilan `doc_id IN (...)`), nishon `Tx.BulkInsert` (COPY). id, version, deleted/posted,
  period, decimal MATN — bir xil, float yo'q. Backend'larga yangi metod qo'shilmadi.
- Tartib: nishon BO'SH bo'lishi shart (sxemadagi birorta jadval bor — xato, hech narsaga tegilmaydi) -> jadvallar (FK va
  indekssiz) -> ma'lumot BITTA tranzaksiyada -> indekslar va FK'lar (FK yaxlitlikni ham tekshiradi) -> jamlanmalar
  NUSXALANMAYDI, nishonda harakatlardan qayta quriladi (`RebuildTotals/RebuildLedgerTotals`) va `CheckTotals` bilan tekshiriladi
  -> tekshiruv: har jadvalda qatorlar soni va har decimal ustunning aniq yig'indisi (manba butun son, nishon NUMERIC).
- Har qanday xatoda nishonda yaratilgan jadvallar o'chiriladi (`TestTransfer_FailureLeavesTargetEmpty`). Manba o'zgarmaydi.
  Ilova to'xtatilgan bo'lishi kerak; aks holda qatorlar soni tekshiruvi farqni topib xato beradi.
- Dasturda qo'shilgan hisoblar, hujjat raqamlari hisoblagichi (`irmoq_doc_numbers`) ham ko'chadi — nishonda raqam
  ketma-ketligi davom etadi (`api/transfer_integration_test.go`, demo sxema ustida to'liq hayot sikli: manba va nishondagi ALOHIDA
  serverlar bir xil o'qish javoblarini beradi; keyin nishonda yangi hujjat, Unpost ishlaydi).
- Topilgan va tuzatilgan xato: PostgreSQL API'da vaqtni server vaqt zonasida ("...+05:00") qaytarardi, SQLite esa UTC ("Z") —
  UI "devor soati" `Z`ga tayanadi. `postgres.normalizeScanned` endi vaqtni UTC'ga keltiradi.

**2. Ogohlantirish** — `storage.StatsProvider` (`Stats(ctx)`: backend, fayl hajmi, `register_*`+`ledger_*` qatorlari;
SQLite va PostgreSQL), `storage.Assess` (faqat SQLite uchun `ok | notice | move`), `GET /api/v1/storage` (10 daqiqa keshlanadi,
sxemadan mustaqil), ishga tushishda konsol ogohlantirishi (`Server.LogStorageAdvice`, irmoqapi va standalone), UI'da sahifa
tepasida yopiladigan banner (4 tilda `storage.*` kalitlari; sessiya davomida yopilsa shu daraja qayta chiqmaydi).
Chegaralar `storage/stats.go`da BITTA joyda: eslatma — 2M harakat yoki 2 GB, "o'tish vaqti" — 5M yoki 5 GB. **Bu TAXMINIY
qiymatlar** (1M harakat ~ 1 GB o'lchangan; 5M o'lchovi `docs/bench/sqlite_5m_2026-09-19.txt` — natijaga qarab yangilanadi):
haqiqiy sekinlashuv sxemaga, totals yoqilganiga va bir vaqtdagi foydalanuvchilarga bog'liq, shuning uchun bu majburiy emas, eslatma.
**Hali yo'q:** teskari (PostgreSQL -> SQLite) ko'chirish; ilovani to'xtatmasdan (inkremental) ko'chirish; bir vaqtdagi
yozuvchilar soniga qarab ogohlantirish; standalone .exe'ning o'zi PostgreSQL bilan ishlashi (ko'chirilgach `irmoqapi -backend postgres`).

## So'rov tili (Query Language) — QAROR VA 1-BOSQICH QURILDI (2026-09-19)

Ibrohim so'radi: 1C'dagidek so'rov konstruktori kerakmi, OneBase'da qanday? Tahlil (OneBase `internal/query/query.go` 4864 qator: rus tili,
`.Остатки()/.Обороты()/.СрезПоследних()`, JOIN, ОБЪЕДИНИТЬ, ichki so'rov; `internal/ui/query_builder.go` — konstruktor til MATNINI yasaydi;
hisobot "lite-SKD" alohida qatlam) asosida men "vizual hisobot konstruktorini kengaytirish"ni tavsiya qildim — Ibrohim RAD ETDI:
**"айнан тил қурамиz"** (qulay bo'lmaydigan oson yo'l emas). AskUserQuestion bilan qaror (MUZLATILGAN): (1) inglizcha SQL-ga o'xshash
sintaksis + 1C konstruksiyalari; (2) parser -> neytral AST -> backend SQL yasaydi (Business Logic SQL ko'rmaydi); (3) v1 TO'LIQ: JOIN,
UNION, ichki so'rov, TOTALS, virtual jadvallar; (4) avval hisobot + konstruktor, keyin Tengo `query` obyekti. Bu 2026-09-05 "o'z DSL
qurilmaydi" qaroriga zid emas (u SKRIPT tili haqida edi; so'rov tili faqat o'qish). To'liq dizayn, grammatika va 7 bosqichli reja:
`docs/query_language.md`.

**1-bosqich QURILDI** — `query/` paketi (sxemaga tegmaydi): `lexer.go` (izohlar, `''` satr, `"qo'shtirnoqli"` identifikator, aniq decimal
MATN literal, `&Param`), `ast.go`, `parser.go` (rekursiv tushish; SELECT/DISTINCT/JOIN turlari/WHERE/GROUP/HAVING/UNION [ALL]/ORDER/LIMIT/
OFFSET/TOTALS…BY…OVERALL, virtual jadval argumentlari, CASE/IN/BETWEEN/LIKE/IS NULL/EXISTS/skalyar ichki so'rov, `t.*`), `print.go`
(kanonik `Format`, minimal qavs). Xatolar `*SyntaxError` (qator:ustun). Zaxiralangan so'z sxema nomi bo'lsa — `Catalog."Order"`.
Testlar: 19 ta so'rov ROUND-TRIP (`Parse(Format(Parse(s)))` barqaror), kanonik shakl, tuzilma, literal aniqligi, 24 xato holati joyi bilan,
har bir prefiks panic'siz. **Keyingi (2-bosqich): resolver** — sxema bilan tekshiruv (nom, tur, havola navigatsiyasi, agregat qoidalari) va
`storage`ga neytral daraxt.

### So'rov tili — 2-bosqich (resolver) QURILDI (2026-09-20)

Ibrohim "давом эт, тил қолсин, менга ёқди" dedi; til faqat O'QIYDI (ommaviy amallar — `docs/query_language.md` "Kechiktirilgan"da). 3 tafsilot
"taklif qilinganicha" qabul qilindi: `deleted` ko'rinadi, balans ustuni `<resurs>_balance`, tizim maydonlari nomi bilan ochiq.

- `storage/plan.go` — NEYTRAL reja (`PlanQuery/PlanSelect/PlanTable/PlanSubquery`, ifodalar `PColumn/PLiteral/PParam/PCall/PBinary/…`,
  `ColType{Kind, Precision, Scale}`, `Dump()`): to'liq hal qilingan (mantiqiy jadval/ustun nomlari, aniq turlar, yoyilgan havola JOIN'lari,
  turlangan parametrlar). Backend'lar (3-bosqich) SQL'ni shundan yasaydi; Business Logic SQL ko'rmaydi.
- `query/relations.go` — sxemadan jadval tavsiflari: Catalog, Document (+`.tabel_qismi`), Register, InfoRegister, Ledger, Chart; ustunlar
  DDL bilan mos (tizim ustunlari bilan; ledger `subconto_*` JSON ustunlari ATAYLAB yo'q — virtual jadvallar orqali). Nomlar katta-kichik
  harfga sezgir emas, xatoda mavjud nomlar ro'yxati beriladi.
- `query/types.go` — tur qoidalari: aniq decimal arifmetika (`+ -` shkala=max, `*` shkala yig'indisi, `/` shkala max(6, chap)), `+` satrlarda —
  birlashtirish, taqqoslash mosligi (havola faqat bir xil obyektga), YOPIQ funksiya ro'yxati (SUM, COUNT, MIN, MAX, AVG, COALESCE, ROUND,
  ABS, LOWER, UPPER, TRIM, LENGTH, SUBSTRING, YEAR, MONTH, DAY; noma'lum — xato, bazaga xom ketmaydi).
- `query/resolve.go` — `Prepare(src, reg)` / `Resolve(ast, reg)`: manba va ustunlar, taxallussiz ustun (noaniqlik xatosi), **havola bo'ylab
  o'tish** (`e.supplier.title`, kop pog'onali — yashirin LEFT JOIN, bir xil yo'l bitta JOIN), `*`/`t.*`, ichki so'rovlar (FROM, IN, EXISTS,
  skalyar; tashqi doiraga bog'langan), UNION (ustun soni/turi birlashtiriladi), ORDER BY (natija ustuni, tartib raqami, ifoda), agregat qoidalari
  (GROUP BY'da ham agregat ichida ham bo'lmagan ustun — xato; agregat WHERE/ON/GROUP BY'da — xato), parametr turlari kontekstdan (`price >= &X`
  -> decimal(18,2)); xatolar `*ResolveError` qator:ustun bilan.
- **Hali yo'q (keyingi bosqichlar):** virtual jadvallar (4), TOTALS (5), API/hisobot (6), Tengo (7); SQL generatorlar (3) — shundan keyin so'rov
  BAJARILADI. `JOIN … ON` ichida havola bo'ylab o'tish taqiqlangan (yashirin JOIN tartibi buzilmasligi uchun).
- Testlar: 36 xato holati (xabar matni bilan), aniq turlar, parametr turlari, UNION, guruhlash (to'g'ri va noto'g'ri), 3-misol dump'lari,
  `docs/query_examples.md` misollari sxema bilan tekshiruvdan o'tishi (virtual jadval/TOTALS bundan mustasno).

### So'rov tili — 3-bosqich (SQL generatorlar) QURILDI (2026-09-20)

`storage.Engine.RunQuery(plan, args, opts) (*QueryResult, error)` — ikkala backend'da (PostgreSQL READ ONLY tranzaksiya; SQLite `query_only`). `storage/sqlgen`
(umumiy generator + `Dialect`, `BindArgs`, `Decode`), dialektlar `storage/{postgres,sqlite}/query.go`. **Ibrohim savoli — SQLite'da aniq decimal
mumkinmi — drayver kodidan TEKSHIRILDI:** `modernc.org/sqlite` `FunctionImpl` (skalyar + agregat) va `RegisterCollationUtf8`ni qo'llab-quvvatlaydi;
`storage/sqlite/decfuncs.go`da `irm_dec_*` (shopspring), `irm_int_*` (to'lib ketish XATO), `irm_like/lower/upper`, `IRM_DEC` kollatsiyasi ro'yxatdan
o'tkaziladi (init'da, jarayon bo'yicha). To'liq semantika jadvali: `docs/query_language.md` "3-bosqich QURILDI".
Sinov: `query/exec_test.go` — bir xil ma'lumot PostgreSQL va SQLite'da, 33 so'rov QATORMA-QATOR bir xil (decimal tartibi/tenglik "10.5"="10.50",
bo'lish yaxlitlashi, agregatlar, DISTINCT, yashirin JOIN guruhlash, LIKE registri, Unicode LOWER/UPPER, UTC bo'laklari, UNION turlari, NULL tartibi,
ichki so'rov/EXISTS/IN, LIMIT/OFFSET, parametrlar) + mustaqil oltin qiymatlar (shopspring) + xatolar (nolga bo'lish, float, natija chegarasi).
Topilgan: PostgreSQL'da natija ustuni nomi bo'yicha ORDER BY'ga COLLATE qo'shib bo'lmaydi (satr tartibi tanlanadigan elementga o'rnatiladi —
`Dialect.Item`); PostgreSQL xatolari lokalizatsiya qilinadi ("деление на ноль") — `translateError` `division_by_zero`ni neytral xabarga aylantiradi.
Keyingi: 4-bosqich — virtual jadvallar (`Register.X.Balance(...)`, `Turnover`, `SliceLast`, Ledger) mavjud generatorlarga (jamlanmalar bilan) ulanadi.

### So'rov tili — 4-bosqich (virtual jadvallar) QURILDI (2026-09-20)

`Register.X.Balance(&AsOf[, shart])`, `Register.X.Turnover(&From,&To[,davr][,shart])`, `InfoRegister.X.SliceLast(&AsOf[,shart])` — resolver
(`query/virtual.go`, `storage.PlanVirtual`) va SQL (`storage/sqlgen/virtual.go`, ikkala dialekt: `Totals`, `Precision`, `PeriodKey`). Balance jamlanma
yoqilgan Engine'da `totals_*` + oy dumi (oy kaliti sana QIYMATIDAN — `Query.Extra`), yoqilmaganda harakatlardan; natija 4 variantda (SQLite/PostgreSQL x
jamlanma bor/yo'q) BIR XIL va mavjud generatorlar (`ListBalances`, `ListRegisterTurnover`, `SliceLast`) bilan mos (`query/exec_virtual_test.go`).
Tafsilotlar: `docs/query_language.md` "4-bosqich QURILDI". **Ibrohim: limit tugayapti, bir necha kundan keyin davom etamiz (2026-09-20).**
**Keyingi qadamlar (davom ettirish uchun):** (a) `Ledger.X.Balance/Turnover` (subconto ochilishi; `ListLedgerTurnover` va `halvesSQL` generatorlari
mavjud), (b) 5-bosqich `TOTALS` (tekis natija ustida Go'da ierarxik jamlanma, aniq decimal), (c) 6-bosqich: `POST /api/v1/query` (faqat o'qish,
`MaxRows`, parametrlar JSON: decimal MATN), hisobotda `query:`, Konfigurator konstruktori (til matnini yasaydi), (d) 7: Tengo `query` obyekti, AGENTS.md.

## So'rov tili 6–7-bosqich: API, konsol, hisobot manbasi, Konfigurator, skript (2026-09-20 / 2026-09-23)

To'liq tafsilot va qarorlar — `docs/query_language.md` (shu bosqichlarning
o'z bo'limlari). Qisqacha:

**6-bosqich — `POST /api/v1/query` va UI so'rov konsoli.** Faqat o'qish
(PostgreSQL READ ONLY, SQLite `query_only`), 30 soniya, `max_rows` <= 100 000.
Parametrlar: decimal — MATN (float rad), sana — RFC3339, uuid — matn. Xatolar:
sintaksis/sxema — 400 `query_error` (matnda `so'rov qator:ustun`), natija
chegarasi — 413 `result_too_large`. UI'da "Консоль запросов" (`#/query`,
Ctrl+Enter), natija jadvali (decimal tilga qarab formatlanadi) va TOTALS
daraxti. Testlar: `api/query_lang_test.go` (ikkala backend).

**Hisobot manbasi `query:`** (`kind: report`da `source:` o'rniga). Ustunlar,
guruhlash, jami va tartib matnning O'ZIDA — YAML'da `columns`/`group_by`/
`totals`/`sort`/`period`/`balances`/`fill_gaps` TAQIQLANADI; `format:`/`chart:`
qoladi va so'rov ustunlariga qarab tekshiriladi. Filtr formasi — so'rovning
`&Parametr`lari (hammasi majburiy). **Import sikli yechimi:** so'rov matni
FINALIZE'dan keyingi lookup map'larga tayanadi va `query` paketini talab
qiladi, `metadata` esa uni import qila olmaydi — shuning uchun
`metadata.ReportQueryFields` hook'i (query/report.go `init()`) + loader'ning
4-bosqichi (`resolveQueryReports`), fail-fast. Sxemani yuklaydigan dastur
`query`ni import qilishi shart (`api` qiladi; `cmd/irmoq-build`,
`cmd/irmoqdemo` — blank import), aks holda aniq xato. Demo:
`reports/sales_by_customer.yaml` (hujjat qatoridan sarlavhaga, undan
xaridorga havola bo'yicha o'tish + `SUM(quantity * price)` + OVERALL jami).
Javob manbali hisobot bilan bir xil, TOTALS bo'lsa qo'shimcha `query_totals`.

**Konfigurator:** hisobot konstruktorida manba tanlagichida `(query)` varianti
— so'rov matni maydoni, format/diagrammada ustun nomi qo'lda. Shu bilan birga
TUZATILDI: konstruktor faylni to'liq qayta yozgani uchun hisobotning
`synonyms:` bo'limini JIMGINA o'chirib yuborardi — endi saqlaydi.

**7-bosqich — skriptda `query.run(src, args)`** (`posting` ulaydi). Natija
qatorlari ustun nomi bilan; decimal — `Decimal` (tabiiy operatorlar), vaqt —
RFC3339 matn, NULL — `undefined`. Qatlam saqlandi: `businesslogic` na
`storage`ni, na `query`ni import qiladi — `ScriptContext.Query` callback'i
(`BalanceReader` naqshi). **ATAYLAB:** so'rov tranzaksiyadan OLDIN bajariladi
va qulflanmaydi — qoldiq nazorati uchun hamon `balances.<Registr>.get(...)`
(Smart Retry bilan), `query.run` emas; `scriptQueryMaxRows = 10000`.
Hujjatlar: `AGENTS.md` 14-qoida, buxgalter `schema/AGENTS.md` 6-band.

**Tekshiruv:** `go build/vet`, `gofmt` toza, Windows CGO=0 build toza,
`go test -count=1 -p 1 ./...` haqiqiy PostgreSQL 16 bilan (0 SKIP, 0 FAIL);
brauzerda (tizim Chrome, patchright) hisobot sahifasi — parametr so'ralishi,
jadval (250,00000 / 30,00000), OVERALL 280,00000, diagramma, konsolda xato
yo'q; Konfiguratorda `query` rejimi — matn ko'rinadi, tahrirlanadi, saqlanadi.

**Hali ochiq (so'rov tili):** ustun sinonimlari (hisobot sarlavhalari AS nomi
bilan), saqlangan so'rovlar kutubxonasi, Konfiguratorda so'rov uchun Monaco,
`based_on` skriptlarida `query`, `Ledger.X.Balance` uchun `BalanceAndTurnover`
kabi qo'shimcha virtual jadvallar, CAST (1C `ВЫРАЗИТЬ`).

## Konfiguratorda "Play" — issiq qayta yuklash (2026-09-24)

Foydalanuvchi savoli: "nima uchun Konfiguratorda saqlangandan keyin Play
tugmasi yo'q?" (1C'dagi F5 tengdoshi). AskUserQuestion — tanlangan variant:
**"Issiq qayta yuklash + ochish"** (rad etilganlar: avtomatik migratsiya bilan
Play — "migratsiya yo'q" qarorini bekor qilardi; faqat Launcher'da restart).

- `POST /api/v1/configurator/reload`: diskdagi sxema `metadata.LoadDir` bilan
  qayta yuklanadi va ishlayotgan serverning reyestri ALMASHTIRILADI (jarayon
  qayta ishga tushmaydi). Skript, hisobot, forma, sinonim, bosma shakl
  o'zgarishlari darhol kuchga kiradi.
- **Baza shakli o'zgarsa — rad etiladi**: `ddlChanged` eski va yangi reyestrdan
  `postgres.GenerateDDL` operatorlarini solishtiradi (backend tanlovidan qat'iy
  nazar to'g'ri javob — ikkala generator ham BIR XIL reyestrdan quriladi, bu
  yerda DDL bajarilmaydi). Farq bo'lsa `errSchemaNeedsDB` -> 409, kod
  `schema_db_change`, xabarda qaysi operator o'zgargani; reyestr almashmaydi.
  Migratsiya hamon YO'Q (yangi baza + `-apply-ddl`).
- **Data race yo'q**: `Server.Reg` maydonini handler'lar endi to'g'ridan-to'g'ri
  o'qimaydi — `Server.reg()` (`atomic.Pointer`) orqali; almashtirish boshqa
  goroutine'da bo'ladi. `api/*.go`dagi 82 ta `s.Reg` mexanik ravishda
  `s.reg()`ga ko'chirildi (ehtiyot: `postgres.RegisterTable` ichidagi "s.Reg"
  ham mos kelib qolgan edi — tuzatildi, build bilan tasdiqlandi).
- Jamlanmalar: qayta yuklashda `ConfigureTotals` yangi reyestr bilan qayta
  chaqiriladi (`totalsConfigurer` interfeysi orqali — `storage.Engine`da yo'q).
- UI: Konfigurator sarlavhasida "▶ Sxemani qayta yuklab, ochish" tugmasi —
  muvaffaqiyatda foydalanuvchi rejimi yangi oynada ochiladi; 409 bo'lsa server
  matni ham ko'rsatiladi (`DETAIL_CODES`). i18n: `cfg.play`,
  `err.schema_db_change` (4 katalog).
- Yon tuzatish: Konfigurator saqlagan faylda oxirgi qator ko'chirish yo'q edi
  ("No newline at end of file") — endi qo'shiladi.

Testlar: `api/configurator_reload_test.go` (o'zgarishsiz -> changed:false;
xavfsiz o'zgarish -> darhol `/metadata`da; yangi maydon -> 409 va reyestr
o'zgarmaydi; buzuq YAML -> 400 va eski reyestr ishlaydi; SchemaDir'siz 501).
Brauzerda (tizim Chrome) tasdiqlandi: tugma, yangi oyna `http://127.0.0.1:8080/`,
uch holatning uchala xabari, konsolda kutilgan 409'dan boshqa xato yo'q.

### So'rov hisobotining ustun sarlavhalari va Konfiguratorda Monaco (2026-09-24)

- `kind: report`da `column_synonyms: {<ustun>: {ru: ..., uz-Cyrl: ..., uz-Latn: ..., en: ...}}`
  (`metadata/report.go` + `checkReportPresentation`): `query:` hisobotida ustun
  `AS` nomi bilan keladi va maydon sinonimini meros olmaydi — sarlavha shu
  yerda beriladi; kalitlar hisobot ustunlari ekani tekshiriladi (query
  hisobotida finalize'dan keyin). Manbali hisobotda ham ishlaydi. Demo:
  `reports/sales_by_customer.yaml`. Konstruktor (`api/configurator_report.go`)
  uni ham round-trip qiladi — aks holda saqlash sarlavhalarni o'chirardi.
- Konfiguratorning hisobot konstruktorida so'rov matni endi **Monaco**da
  (`irmoq-query` Monarch tokenizeri: kalit so'zlar, agregatlar, virtual jadval
  metodlari, `&Parametr`, `'matn'`, `--` izoh). Monaco yuklanmasa matn maydoniga
  qaytadi; host element bir marta yaratiladi (har chizishda kursor yo'qolmasin).
- Saqlash xabarlari endi "dasturni qayta yig'ing" emas, "▶ (qayta yuklash)
  bosing" deydi; yangi Catalog/Document uchun esa aniq: bu baza tuzilishiga
  tegadi, yangi baza kerak.

Tekshiruv: `metadata/report_query_test.go` (+ColumnSynonyms), `api/report_query_test.go`
(javobdagi ustun sinonimlari), to'liq `go test -p 1 ./...` — 0 FAIL; brauzerda
Monaco muharriri (bo'yash: `SELECT`/`AS` kalit so'z, `SUM` alohida rang),
tahrirlab saqlash va `column_synonyms` saqlanib qolishi tasdiqlandi.

### Konsoldagi so'rovni hisobot qilib saqlash (2026-09-24)

"Saqlangan so'rovlar" uchun alohida ombor ATAYLAB qurilmadi — IRMOQ'da
saqlangan so'rov bu HISOBOT: konsoldagi "Hisobot sifatida saqlash" tugmasi
`PUT /api/v1/configurator/reports/{nom}` (`{title, query}`) va so'ng
`POST .../reload` chaqiradi, keyin yangi hisobot sahifasiga o'tadi — so'rov
darhol menyuda, filtri/CSV/diagramma/chop etishi bilan to'liq hisobot bo'ladi.
Tugma faqat sxema papkasi diskda bo'lganda ko'rinadi: `/api/v1/metadata` endi
`"configurator": <bool>` beradi (standalone .exe'da false).

**Konsolda Monaco YO'Q — ataylab:** runtime UI 100% offline bo'lishi kerak
(2026-09-14), Monaco esa CDN'dan keladi; shuning uchun Monaco faqat Konfigurator
sahifasida. Test: `api/query_lang_test.go` `TestConfigurator_SaveQueryAsReport`
(bayroq, yozish, qayta yuklash, /metadata'da ko'rinishi; standalone'da false).
Brauzerda tasdiqlandi: konsolda so'rov -> tugma -> nom so'raladi -> fayl yozildi
-> hisobot sahifasi ma'lumot bilan ochildi.

### So'rov tili: `Register.X.BalanceAndTurnover` (1C `ОстаткиИОбороты`) — QURILDI (2026-09-24)

`Register.X.BalanceAndTurnover(&From, &To[, shart])` — bitta so'rovda
`<res>_opening`, `<res>_receipt`, `<res>_expense`, `<res>_closing`. Ta'rif MAVJUD
generator (`ListRegisterTurnover`) bilan AYNAN bir xil (jamlanma yoqilgan bo'lsa
oldingi oylar `totals_*`dan + oy dumi harakatlardan; kirim/chiqim har doim
harakatlardan; oxirgi = boshlang'ich + kirim − chiqim). `query/virtual.go`
(resolver) + `storage/sqlgen/virtual.go` `vBalanceAndTurnover` (UNION ALL manbalar
-> o'lchovlar bo'yicha GROUP BY -> tashqi darajada `closing`). Davr bo'yicha
bo'lish (Периодичность) ATAYLAB yo'q — u oyna funksiyasini talab qiladi
(`ListRegisterPeriodTurnover`da bor), keyingi qadam.

Test: `query/exec_virtual_test.go` — 3 ta davr oralig'i x 4 backend varianti
(SQLite/PostgreSQL x jamlanma bor/yo'q) `ListRegisterTurnover` bilan solishtiriladi;
`NULL, NULL` holatida oxirgi qoldiq `ListBalances` bilan mos. Hujjat:
`docs/query_language.md` + `docs/query_examples.md` (misol test bilan tekshiriladi;
o'sha faylning eskirgan "3 ta qaror kerak" bo'limi qabul qilingan qarorlar bilan
almashtirildi). Monaco tokenizeriga ham qo'shildi.

### So'rov tili: `CAST(... AS decimal(p,s))` (1C `ВЫРАЗИТЬ`) — QURILDI (2026-09-24)

Son turini aniq o'zgartirish (shkalani oshirish/yaxlitlash). Nishon tur FAQAT
`decimal(p,s)` — matn/sana/butun songa o'tkazish ATAYLAB yo'q (backend formati
farqi va "yomon ma'lumot" xatosi sabab). Yaxlitlash ikkala backend'da bir xil
("yarmi noldan uzoqqa"): PG `::numeric(p,s)`, SQLite `irm_dec_fmt` — ikkalasi
ham dialektda ALLAQACHON bor edi (`Dialect.Cast`), shuning uchun yangi SQL
imkoniyati qo'shilmadi. `CAST(&P AS decimal(p,s))` parametr turini ham aniqlaydi.
Yangi AST/reja tugunlari: `query.Cast`, `storage.PCast` (Dump'da ham).
Test: `query/exec_test.go` `TestExec_Cast`. Monaco tokenizeriga `cast` qo'shildi.

### So'rov tili: muharrirda avtoto'ldirish va `GET /api/v1/query/schema` (2026-09-24)

`query.Schema(reg)` (`query/schema_info.go`) — so'rovda manba bo'la oladigan
BARCHA jadvallar, ularning ustunlari (tur + havola), virtual jadvallari,
funksiyalar va kalit so'zlar. Manba — resolver ishlatadigan HAQIQIY
`relations.go` tavsiflari (UI'da ro'yxatni qo'lda takrorlash xavfi yo'q;
test har e'lon qilingan manbani `Prepare` bilan sinaydi). Endpoint:
`GET /api/v1/query/schema`.

Konfiguratordagi Monaco muharriri (hisobot konstruktori) shundan avtoto'ldirish
quradi: `FROM`/`JOIN` dan keyin manbalar (virtual jadvallar argument shabloni
bilan), `taxallus.` dan keyin ustunlar, `taxallus.havola.` — ko'p pog'onali
havola bo'ylab. Brauzerda tasdiqlandi (uchala holat). Runtime konsolda Monaco
yo'q (offline qoidasi), shuning uchun u yerda avtoto'ldirish ham yo'q.

### So'rov tili: `BalanceAndTurnover` davr bo'yicha (oyna funksiyasi) — QURILDI (2026-09-26)

`Register.X.BalanceAndTurnover(&From, &To, month[, shart])` — davr ustuni bilan
(1C `ОстаткиИОбороты(..., Периодичность)`): har (davr, o'lchovlar) uchun qator,
boshlang'ich qoldiq — oldingi davrlarning sof aylanmasi (OYNA funksiyasi,
`ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING`), `From`dan oldingi qoldiq esa
bo'sh kalitli ("urug'") qator sifatida qo'shiladi va natijaga chiqmaydi. Ta'rif
`ListRegisterPeriodTurnover(WithBalances)` bilan AYNAN bir xil.

**Yangi dialekt qismi — `ToExact`/`FromExact`** (`storage/sqlgen/gen.go` + ikkala
backend): SQLite'da decimal yig'indisi maxsus agregat (`irm_dec_sum_sN`) orqali
hisoblanadi, u esa OYNA funksiyasi sifatida ishlamaydi (`xInverse` yo'q) —
shuning uchun bunday hisobda qiymat kanonik matndan shkalalangan BUTUN SONGA
o'tkaziladi, o'rnatilgan `SUM`/`SUM() OVER` ishlatiladi, natija yangi
`irm_dec_from_int(i, scale)` funksiyasi bilan qaytariladi (bu —
`storage/sqlite/period_turnover.go`dagi usulning dialekt orqali umumlashtirilgani).
PostgreSQL'da ikkalasi ham identity/`::numeric(p,s)`.

Test: `query/exec_virtual_test.go` `..._BalanceAndTurnover_Period` — day/month/
quarter/year x 3 davr oralig'i x 4 backend varianti mavjud generator bilan
solishtiriladi; oylik qatorlar yig'indisi davrsiz variant bilan mos (kirim/chiqim,
birinchi davr boshlang'ichi, oxirgi davr oxirgisi). Hali yo'q: harakatsiz
davrlarni to'ldirish (`fill_gaps` — hisobot yo'lida bor), `Ledger.X.BalanceAndTurnover`.

## "Asosida kiritish" (1C: Ввод на основании, `based_on:`) QURILDI (2026-09-26)

Metadata darajasida `DocumentDef.BasedOn[i].FillScript` 2026-08'dan beri bor
edi, lekin HECH QACHON bajarilmagan (ROADMAP'da ochiq band). Endi to'liq
ishlaydi — yangi `kind:` yoki yangi bog'liqliksiz.

- **`businesslogic`**: `fill.go` (core — `FillResult`, `FillContext`,
  `validateFillHeader`/`validateFillRow`; nishon hujjat metadata'siga qarab
  tekshiriladi, decimal — MATN), `adapter.go` (`fill` global: `fill.header.set({...})`
  va `fill.<Qism>.add({...})`), `run.go` (`Engine.RunFill` + `TengoEngine.RunFill`).
  **Run()'dan farqi:** `movements`/`entries`/`records` global'lari UMUMAN
  berilmaydi — to'ldirish skripti bazaga hech narsa yoza olmaydi; berilgan
  global'lar: `source` (manba sarlavhasi + `id`), manba tabel qismlari o'z nomi
  bilan, `decimal`, `reject`, `query`. Nishon hujjatda `header` nomli tabel qism
  bo'lsa — aniq xato (`fill.header` ikki ma'noli bo'lib qolardi).
- **API**: `POST /api/v1/documents/{name}/based-on` `{source, source_id}` ->
  `{header, sections, based_on}`. **HECH NARSA SAQLANMAYDI** (1C'dagidek: yangi,
  hali mavjud bo'lmagan hujjat) — mijoz uni odatdagi `POST /documents/{name}`
  bilan saqlaydi. Sxemada `based_on` e'lon qilinmagan juftlik — 400; manba
  topilmasa — 404. `/api/v1/metadata`da `documents[].based_on` (UI teskari
  yo'nalishni shundan quradi).
- **UI**: saqlangan, belgilanmagan hujjat sahifasida "Asosida kiritish: <Hujjat>"
  tugmasi (shu hujjatni manba deb e'lon qilgan HAR BIR hujjat turi uchun);
  bosilganda `state.prefill` orqali yangi hujjat formasi TO'LDIRILGAN holda
  ochiladi (bir martalik). i18n: `doc.based_on`.
- **Demo sxema**: `Sale.based_on: [Receipt]` — kontragent va qatorlar ko'chiriladi.
  Buxgalter uchun `schema/AGENTS.md`ga 7-band qo'shildi (raqamlash surildi).

Testlar: `businesslogic/fill_test.go` (ko'chirish + 12 xato holati, jumladan
`movements`/`entries`/`records` yo'qligi), `api/basedon_test.go` (SQLite +
Postgres, demo sxema: kirim -> based-on -> hech narsa saqlanmagani ->
to'ldirilgan ma'lumot bilan Sale yaratish va o'tkazish -> 5 xato holati).
Brauzerda tasdiqlandi: tugma, to'ldirilgan forma (2 qator, miqdor/narx),
saqlab o'tkazish -> `SAL-2026-000001`, `customer` manbadagi kontragent,
konsolda xato yo'q.

**Hali yo'q:** bir nechta manbadan (ko'p hujjatni birlashtirib) kiritish;
"kiritish tarixi" (qaysi hujjat qaysi hujjat asosida yaratilgani — 1C'da
bog'lanish saqlanmaydi, bizda ham yo'q); Konfiguratorda `based_on`ni forma
bilan tahrirlash (hozircha YAML).

## Sxema migratsiyasi: field-id restructuring, OneBase'dan ilhomlangan, TORROQ ko'lamda QURILDI (2026-09-26)

Foydalanuvchi "onebase кандай?" deb so'radi — bu OneBase'ning sxema
migratsiyasini qanday hal qilgani haqidagi savol edi, chunki IRMOQ'da
avval hujjatlashtirilgan og'riqli nuqta bor edi: har qanday sxema
o'zgarishi (masalan yangi maydon) YANGI baza talab qilardi (migratsiya
UMUMAN yo'q edi). OneBase'ning field-id'ga asoslangan qayta qurish
mexanizmi (`id:` maydon identifikatori, `_schema_fields` xaritasi,
Add/Rename/Retype/Drop diff generatori) tahlil qilindi va uchta variant
(oddiy qo'shish-only auto-ALTER; to'liq field-id qayta qurish; kechiktirish)
`AskUserQuestion` bilan taqdim etildi. Foydalanuvchi **"Тўлиқ field-id
реструктуризация"**ni tanladi.

**IRMOQ'ning ko'lami OneBase'dan ATAYLAB TORROQ** (effort byudjetiga mos,
lekin asosiy og'riq nuqtasini hal qiladi): FAQAT `Catalog` atributlari va
`Document` sarlavha/tabel qism maydonlari migratsiya qilinadi (Register/
InformationRegister/ChartOfAccounts/AccountingRegister — append-only,
o'zgarish xavfli, ATAYLAB TASHQARIDA qoladi, hamon yangi baza talab
qiladi). Qo'llab-quvvatlanadigan amallar: **CREATE TABLE** (yangi
ma'lumotnoma/hujjat/tabel qism), **ADD COLUMN** (mos ustun topilmagan
maydon, HAR DOIM NULLABLE — mavjud qatorlarda qiymat yo'q), **RENAME
COLUMN** (faqat `id:` bilan belgilangan, nomi o'zgargan maydon uchun —
ma'lumot saqlanadi). Bu safar ATAYLAB QURILMAGAN: RETYPE aniqlash (agar
maydon turi rename bilan BIRGA o'zgarsa, ustun ESKI turida qoladi —
keyingi mos kelmaydigan yozishda ANIQ DB xatosi chiqadi, jim buzilish
EMAS) va DROP (yetim ustunlar joyida qoladi).

- `metadata/types.go`: `FieldDef.ID string` (ixtiyoriy, barqaror
  identifikator, `Name`dan mustaqil). `metadata/loader.go`: `id:` YAML
  kaliti, `fieldIDRe = ^[A-Za-z0-9_-]+$` (DB identifikatoridan yumshoqroq —
  `irmoq_schema_fields`da matn sifatida saqlanadi, SQL identifikator
  sifatida ishlatilmaydi), `parseFields`dagi `seen` (nom) naqshiga o'xshab
  `seenID` xaritasi bilan takrorlanish tekshiruvi.
- `storage/postgres/migrate.go` va `storage/sqlite/migrate.go` (ataylab
  nusxa ko'chirilgan, ikkala backend peer): `MigrateSchema(ctx, db/Engine,
  reg, dryRun bool) ([]MigrateChange, error)` — `irmoq_schema_fields
(table_name, field_id) -> column_name` xaritasiga qarab har maydon uchun
  Add/Rename qarorini qabul qiladi; ikkalasi HAM ustun bir vaqtda ikkita
  nomda topilsa (masalan qo'lda ALTER qilingan) aniq xato beradi
  ("qo'lda hal qilinsin"). `dryRun` — BITTA tranzaksiya ichida bajariladi,
  `dryRun` bo'lsa COMMIT o'rniga ROLLBACK (haqiqiy DB holatiga qarab,
  lekin yon ta'sirsiz reja).
- **SQLite'ga xos**: `MigrateSchema` `*sql.DB` emas, `*Engine`ni oladi —
  muvaffaqiyatli (dryRun EMAS) COMMIT'dan keyin `Engine.cols` keshidagi
  tegishli jadval yozuvlarini o'chiradi (`delete(e.cols, table)`), aks
  holda keyingi so'rovlar yangi ustunni "ko'rmay" qolib ketardi. SQLite
  `ALTER TABLE ... RENAME COLUMN` va `ALTER TABLE ADD COLUMN ...
REFERENCES ...` (ustun darajasidagi inline FK) — HAQIQIY drayver bilan
  SINALDI (taxmin qilinmadi), ikkalasi ham ishladi.
- **Konfigurator "Play"ga ulash** (`api/configurator_reload.go`): oldingi
  (2026-09-24) "HAR QANDAY DDL farqi — 409" xatti-harakati ikkiga
  bo'lindi. `otherDDLChanged` (yangi funksiya, eski `ddlChanged`ning
  o'rnini bosdi) — ikkala reyestrni `Catalogs`/`Documents`ni NOL qilib
  (sayoz nusxa) solishtiradi, FAQAT shu ikkitasidan TASHQARIDAGI DDL farqi
  bo'lsa 409 qaytaradi (bu xavfsiz: `postgres.GenerateDDL`ning register/
  info-register/chart/ledger tsikllari `reg.Catalogs`/`reg.Documents`ga
  hech qachon murojaat qilmaydi — FK/ref'lar Link bosqichida allaqachon
  pointer'ga hal qilingan). Farq Catalog/Document'da bo'lsa —
  `s.migrateCatalogsAndDocuments` (backend turiga qarab `postgres.
MigrateSchema`/`sqlite.MigrateSchema`ni chaqiradi) haqiqiy migratsiyani
  bajaradi, muvaffaqiyatli bo'lsa reyestr ALMASHTIRILADI va javobda har bir
  o'zgarish (`MigrateChange.String()`) ko'rsatiladi. Migratsiya xato bersa —
  reyestr ESKI holatida qoladi, 409 aniq xato bilan.

**Testlar**: `metadata/field_id_test.go` (id yuklash + 3 validatsiya
holati), `storage/postgres/migrate_test.go` va `storage/sqlite/
migrate_test.go` (bir xil 6 ssenariy: yangi jadval, ustun qo'shish, id
bo'yicha rename ma'lumotni saqlaydi — jumladan zanjirli ikkinchi rename,
dry-run hech narsa yozmaydi, ziddiyat xatosi, hujjatga yangi tabel qism),
`api/configurator_reload_test.go` yangilandi (Catalog'ga yangi maydon endi
409 EMAS — migratsiya bilan qabul qilinadi va darhol ko'rinadi; yangi
tekshiruv — Register o'zgarishi HAMON 409). `api/configurator_test.go`ning
`testConfiguratorServer`i endi haqiqiy SQLite Engine bilan ishlaydi (avval
`nil` Store edi — endi Play chaqirilganda migratsiya kerak).

To'liq `go build/vet/gofmt` toza, `CGO_ENABLED=0 GOOS=windows go build
./...` toza, `go test -count=1 -p 1 ./...` haqiqiy PostgreSQL 16 bilan —
0 SKIP, 0 FAIL.

**Brauzerda tasdiqlandi** (commit'dan keyin, `_git_backup/qa/qa_migrate.mjs`
va `qa_migrate_reg.mjs`, tizim Chrome + patchright): haqiqiy `irmoqapi.exe`
ustida — Catalog'ga yangi maydon (`id:` bilan) qo'shildi -> Play -> darhol
ishlatildi (`POST /catalogs/Units` yangi maydon bilan) -> maydon nomi
o'zgartirildi (rename, xuddi shu `id:`) -> Play -> avvalgi yozuvning
qiymati SAQLANGAN holda yangi nom ostida qaytdi; Register'ga yangi resurs
qo'shilganda Play hamon 409 (`"jadval tuzilishi o'zgardi (CREATE TABLE
register_stock (...)"`) bilan rad etdi. Konsolda faqat kutilgan 409'dan
boshqa xato yo'q.

**Hali ochiq**: `standalone`ning qayta yig'ish oqimiga (`-apply-ddl`
boshlang'ich sozlash) migratsiya ULANMAGAN — hamon "boshqa sxema versiyasi"
aniq xato bilan rad etadi, yangi baza kerak; faqat Konfigurator "Play"
(`cmd/irmoqapi -schema`) migratsiya qiladi. RETYPE (tur o'zgarishi rename
bilan birga) aniqlash va DROP (yetim ustunlarni olib tashlash, `--allow-
destructive` tengdoshi) — ataylab qurilmagan, OneBase'dagi keyingi
qadamlar.

## Sxema migratsiyasi: `standalone` (irmoq-build .exe) qayta yig'ishga ham ulandi (2026-09-27)

Yuqoridagi "Hali ochiq" bandidan davom: `standalone`ning ilgari "boshqa
sxema versiyasi — rad etiladi, yangi baza kerak" degan qattiq xatti-
harakati endi Konfigurator "Play" bilan BIR XIL mantiqqa ega — farq faqat
QAYERDAN solishtirish manbai olinishida.

**Muhim farq Konfigurator'dan**: Play'da ESKI reyestr xotirada bor (server
jarayoni davomida saqlanadi), shuning uchun `otherDDLChanged` ikki reyestrni
solishtiradi. `standalone.Run()` esa BIR MARTA, dastur ishga tushganda
chaqiriladi — eski sxema fayllari endi disk(lar)da yo'q bo'lishi mumkin,
faqat sxema versiyasi HASH'i saqlangan. Shuning uchun yangi
`otherTablesMatch(ctx, db, reg)` funksiyasi ikki reyestrni EMAS, YANGI
reyestr talab qiladigan Catalog/Document'dan tashqari (Register/
InformationRegister/ChartOfAccounts/AccountingRegister) har bir jadval/
indeksni HAQIQIY bazadagi `sqlite_master.sql` bilan BAYTMA-BAYT
solishtiradi — bu Configurator'dagi yondashuvdan HAM ISHONCHLIROQ (ikki
reyestrni solishtirish "ular ikkalasi ham bir xil DDL generatoridan izchil
qo'llangan" degan taxminga tayanadi; DB HAQIQATI bilan solishtirish bunday
taxminga muhtoj emas).

Mos bo'lsa `sqlite.MigrateSchema` chaqiriladi (Konfigurator bilan BIR XIL
funksiya, kod nusxalanmagan), muvaffaqiyatli bo'lsa saqlangan sxema versiyasi
yangilanadi va o'zgarishlar ro'yxati konsolga chiqadi; mos bo'lmasa yoki
migratsiya xato bersa — aniq xato bilan (qaysi jadval/farq sababli) rad
etiladi, hech narsa o'zgarmaydi.

**Ishlab chiqarish paytida topilgan va TUZATILGAN bug** (haqiqiy `irmoq-build`
bilan yig'ilgan `.exe` ustida qo'lda sinash orqali — statik tekshiruv bunday
xatoni ko'rmas edi): `otherTablesMatch` DASTLAB Register haqiqatan
O'ZGARMAGAN bo'lsa ham "o'zgargan" deb soxta xato berardi. Sabab: SQLite
`sqlite_master.sql`ni saqlashda operator matnining YAKUNIY `;` belgisini
OLIB TASHLAYDI, bizning generatorimiz esa uni matnga qo'shadi — oddiy
`strings.TrimSpace` solishtiruvi bu farqni "tuzilish o'zgargan" deb
noto'g'ri o'qirdi. Tuzatish: `normalizeSQLStmt` — solishtirishdan oldin
ikkala tomondan ham yakuniy `;` kesib tashlanadi. Bu — 2026-09-05'dan beri
takrorlanayotgan saboqning yana bir dalili: "matn sifatida to'g'ri" ≠
"ishlaydi" — real `.exe` bilan (irmoq-build orqali, IKKI marta yig'ib,
ikkinchi safar mavjud `.db` faylga qarshi) qo'lda sinamasdan bu topilmas edi.

**Regressiya testi qo'shildi** (`TestRun_CatalogChanged_RegisterUnchanged_
DoesNotFalselyReject`, `standalone/standalone_test.go`): Catalog VA Register
ikkalasi ham bor sxemada, FAQAT Catalog o'zgarsa (Register bir xil qolsa)
ham migratsiya muvaffaqiyatli o'tishi kerak — bu test tuzatishdan OLDIN
haqiqatan FAIL bergani tasdiqlandi (fix vaqtincha bekor qilinib tekshirildi),
keyin qaytarildi.

Qo'lda sinov (real `irmoq-build` bilan ikki marta yig'ilgan `.exe`, real
`.db` fayl): yangi maydon (`id:` bilan) qo'shildi -> qayta yig'ish -> qayta
ishga tushirish -> konsolda "baza sxemasi moslashtirildi (... -> ..., 1
o'zgarish): catalog_units.note: yangi ustun qo'shildi" -> eski yozuv
`note: null` bilan saqlangan, yangi yozuv yangi maydonni ishlata oldi.

Testlar: `standalone/standalone_test.go` — `TestRun_CatalogFieldAdded_
MigratesInstead` (eski `TestRun_SchemaChanged_RefusesToStart`ning o'rnini
bosdi — Catalog o'zgarishi endi rad etilmaydi), `TestRun_RegisterChanged_
RefusesToStart` (Register o'zgarishi hamon rad etiladi), `TestRun_
CatalogChanged_RegisterUnchanged_DoesNotFalselyReject` (yuqoridagi regressiya).
To'liq `go build/vet/gofmt` toza, Windows CGO=0 build toza, `go test
-count=1 -p 1 ./...` haqiqiy PostgreSQL 16 bilan — 0 SKIP, 0 FAIL.

**Hali ochiq**: RETYPE aniqlash, DROP (yetim ustun/jadval olib tashlash) —
ikkalasi ham Konfigurator VA `standalone` uchun bir xilda ataylab
qurilmagan.

## Launcher — native WebView2 oyna, OneBase'dagi `onebase-gui.exe` naqshi (2026-09-27) — "Pure Go, CGO yo'q" qoidasiga TOR istisno

Foydalanuvchi OneBase'ning `onebase-gui.exe`sini so'radi: "улар CGO+webview2
билан native ойна қила олади, irmoqdev хам худди шунака килаолсин ва
коидага узгартириш кирит". Bu — 2026-09-05'dan beri MUZLATILGAN "Pure Go,
CGO yo'q" qoidasiga (AGENTS.md qoida 2) TO'G'RIDAN-TO'G'RI zid so'rov edi —
avval OneBase'ning o'zi qanday ishlashini (`_git_backup/ext/onebase`,
oldindan boshqa maqsadda klonlangan tahlil nusxasi) ANIQ tekshirib, keyin
qaror foydalanuvchiga aniq aytildi.

### Tekshirilgan fakt (taxmin emas): bu muhitda C kompilyator UMUMAN yo'q edi

`where gcc`/`where cc` — topilmadi; `/c/msys64`, `/c/TDM-GCC-64`,
`/c/MinGW`, `/c/Program Files/LLVM` — hech biri yo'q; Git'ning o'z
`mingw64/bin`sida faqat `libgcc_s_seh-1.dll` (runtime DLL) bor, `gcc.exe`
yo'q. Demak CGO build ATAYLAB emas, IMKONSIZ edi — avval hal qilish kerak.

Foydalanuvchiga uch variant taqdim etildi (AskUserQuestion): (a) MinGW-w64ni
winget orqali o'rnatib berish (tavsiya), (b) faqat kodni yozib,
kompilyatsiyasiz qoldirish, (c) foydalanuvchi o'zi GCC o'rnatib, keyin
davom ettirish. Foydalanuvchi **(a)**ni tanladi.

### O'rnatish — `winget install BrechtSanders.WinLibs.POSIX.UCRT`

Muvaffaqiyatli o'rnatildi, lekin **muhim texnik cheklov**: joriy Claude
Code jarayoni (va uning barcha Bash/PowerShell tool chaqiruvlari) o'z
muhitini (PATH) sessiya boshida qotirib olgan — winget'ning registridagi
PATH yangilanishi FAQAT yangi, tashqi jarayonlarda ko'rinadi. Shuning uchun
har bir CGO build chaqiruvida GCC'ning TO'LIQ yo'li (`CC=<mingw64
bin>/gcc.exe`) aniq beriladi — `export`/PATH'ga umuman tayanilmaydi (har
Bash chaqiruvi — yangi shell, `export` saqlanmaydi — bu ham shu jarayonda
tasdiqlandi).

### Dizayn — OneBase'nikidek IKKI BOSQICHLI build, izolatsiya bilan

`launcher/window_default.go` (`//go:build !webview`) — `NativeWindowSupported()
false`, `OpenNativeWindow` aniq xato qaytaradi. `launcher/window_webview.go`
(`//go:build webview`) — `github.com/webview/webview_go` orqali haqiqiy
native oyna (`webview.New(false)`, `SetTitle`, `SetSize`, `Navigate`,
`Run()` — OYNA YOPILGUNCHA BLOKLAYDI, Win32'ning "asosiy goroutine'da
bo'lishi shart" talabi bilan, OneBase'dagi bilan bir xil sabab).

**Muhim izolatsiya (AGENTS.md qoida 2'ning yangilangan matni shuni talab
qiladi):** `webview` build tag'i standart `go build`/`go vet`/Windows
cross-compile tekshiruvidan BUTUNLAY yashirin — bu fayllar hech qachon
kompilyatsiya qilinmaydi, GCC talab qilinmaydi, agar aniq
`-tags webview` berilmasa. `cmd/irmoq-launcher/main.go`ga faqat BITTA
shart qo'shildi: `if launcher.NativeWindowSupported() { ... oyna ... return
}` — standart build'da bu doim `false`, eski tray+brauzer oqimi (`launcher/
browser.go`, `gogpu/systray` — ikkalasi ham Pure Go) O'ZGARISHSIZ ishlaydi.
Yadro paketlari (`metadata`/`storage`/`businesslogic`/`posting`/`api`) bu
o'zgarishga UMUMAN tegilmadi — CGO faqat `launcher`/`cmd/irmoq-launcher`
qatlamiga, va faqat OPT-IN ravishda kiradi.

### Haqiqiy build va sinov — "matn sifatida to'g'ri" emas, ISHLAYDI

```
CGO_ENABLED=1 CC=<mingw64>/gcc.exe go build -tags webview \
  -ldflags="-H windowsgui" -o dist/irmoq-launcher-gui.exe ./cmd/irmoq-launcher
```

Muvaffaqiyatli yig'ildi (16.5 MB), ishga tushirildi, PowerShell orqali
haqiqiy jarayon/oyna mavjudligi tasdiqlandi (`MainWindowTitle: "IRMOQ
Launcher"`, haqiqiy `MainWindowHandle`), va **skrinshot olindi** —
brauzer tab'lari/manzil satri YO'Q, faqat sarlavha panelli toza oyna,
ichida to'liq Launcher UI ("Список информационных баз", "+ Добавить базу"
formasi) render qilingan. Standart (CGO'siz, `-tags webview`siz) build
ham qayta tasdiqlandi: `go build ./...`, `go vet ./...`, `CGO_ENABLED=0
GOOS=windows go build ./...` — o'zgarishsiz toza.

### Hali ochiq

`cmd/irmoq-launcher` bazani (irmoqapi child jarayoni) ochganda ham shu
native oynadan foydalanish (hozircha faqat Launcher'ning o'zi — ma'lumot
bazasi sahifasi hamon tashqi brauzerda ochiladi, `launcher/server.go`dagi
havolalar orqali); GUI build uchun alohida `build.bat`/`Makefile` maqsadi
(hozircha qo'lda, yuqoridagi buyruq bilan); OneBase'dagi kabi bir nechta
izolatsiyalangan oyna/profil (bir kompyuterda bir nechta foydalanuvchi) —
ATAYLAB qurilmagan, hozircha kerak emas deb topildi; `standalone`/`irmoqapi`
ning o'ziga ham xohlasa shu naqsh qo'shilishi mumkin (hozircha faqat
Launcher'da, chunki OneBase'da ham aynan shu — bazaning o'zi emas,
LAUNCHER native oyna oladi).

## `standalone`ga ham native WebView2 oyna qo'shildi — "битта exe" so'roviga javob (2026-09-27)

Foydalanuvchi "виндовс гуилик битта exe килиб берсанг" so'radi — Launcher
(faqat baza ro'yxati) emas, DEMO DASTURNING O'ZI (sxema o'rnatilgan,
bosib ochilganda darhol IRMOQ interfeysi ko'rinadigan) kerak edi.

`standalone/window_default.go`/`window_webview.go` — `launcher/window_*.go`
bilan AYNAN bir xil naqsh (ataylab nusxa, peer paket), `nativeWindowSupported()`/
`openNativeWindow()`. `standalone.Main()`ga (faqat CLI darajasida, `Run()`ning
o'zi O'ZGARMADI — mavjud testlar buzilmadi) bitta shart qo'shildi: agar
`-tags webview` bilan yig'ilgan bo'lsa, server fonda ishga tushadi, tayyor
bo'lgach native oyna ASOSIY goroutine'da ochiladi (`http://<addr>`ga
Navigate) va OYNA YOPILGUNCHA bloklaydi; yopilsa — `ctx` bekor qilinadi,
`Run()` o'zining odatdagi graceful shutdown yo'lidan o'tadi.

**Qurish** (`cmd/irmoq-build` HALI bu bosqichni bilmaydi — u doim
`CGO_ENABLED=0` bilan yig'adi, ataylab o'zgartirilmadi; GUI variant
HOZIRCHA qo'lda, `irmoq-build`ning o'zi qurgan generatsiya qilingan
main.go naqshini takrorlab):

```
mkdir cmd/irmoq-demo-gui && cp -r cmd/irmoqdemo/schema cmd/irmoq-demo-gui/
# main.go: //go:embed all:schema + standalone.Main(schemaFS, "schema")
CGO_ENABLED=1 CC=<mingw64>/gcc.exe go build -tags webview \
  -ldflags="-H windowsgui" -o dist/IRMOQ-Demo-GUI.exe ./cmd/irmoq-demo-gui
rm -rf cmd/irmoq-demo-gui  # vaqtinchalik, repoga KIRITILMAYDI
```

Muvaffaqiyatli yig'ildi (31 MB), ishga tushirildi, **PrintWindow Win32
API orqali** (oddiy `SetForegroundWindow`+ekran skrinshoti ISHONCHSIZ
chiqdi — fokus boshqa oynaga o'tib ketishi mumkin, birinchi urinishda
aynan shu sabab bilan noto'g'ri oyna suratga tushdi) haqiqiy skrinshot
olindi: to'liq IRMOQ demo interfeysi ("Главная", "Консоль запросов",
Справочники/Документы/Регистры menyulari) native oynada, brauzersiz.

Standart (CGO'siz) build va barcha `standalone` testlari qayta tasdiqlandi
— o'zgarishsiz o'tadi.

**Hali ochiq**: `irmoq-build` CLI'ning o'ziga `-tags webview` opsiyasini
qo'shish (hozircha qo'lda takrorlanadigan qadam); GUI build uchun
`build.bat`/skript (OneBase'dagi kabi ikki bosqichli, GCC topilmasa
fallback bilan).

## Native oyna: HAQIQIY sabab topildi — "port band" xatosi jim yo'qolib ketardi (2026-09-27)

Foydalanuvchi debug (konsol) build orqali aniq xato oldi: `XATO: 127.0.0.1:8080
manzilini tinglab bo'lmadi (port band emasmi?): ... bind: Only one usage of
each socket address...`. Demak avvalgi "WebView2 Runtime yo'q" gumoni
NOTO'G'RI edi (foydalanuvchi OneBase'ning `.exe`sini o'sha kompyuterda
sinab ko'rgan — u ishlagan, demak runtime bor edi). Haqiqiy sabab: `-H
windowsgui` bilan yig'ilgan `.exe`da KONSOL UMUMAN yo'q — `net.Listen`ning
"port band" xatosi `fmt.Fprintf(os.Stderr, ...)`ga yozilardi, lekin buni
HECH KIM ko'rmasdi (stderr hech qaerga bog'lanmagan) — foydalanuvchi "hech
narsa chiqmadi" deb o'ylagan.

### Tuzatish 1 — MessageBox (Win32, CGO'siz)

`standalone/window_webview.go`ga `showErrorBox(title, msg string)` —
`syscall.NewLazyDLL("user32.dll")` orqali (webview_go'dan MUSTAQIL, CGO
kerak emas) — GUI yo'lidagi ISTALGAN startup xatosi endi MessageBox orqali
ham ko'rinadi, konsol yo'qligidan qat'iy nazar. `window_default.go`da
bo'sh no-op (u yerda konsol allaqachon bor).

### Tuzatish 2 — port band bo'lsa avtomatik dinamik portga o'tish

Agar `-addr` ANIQ berilmagan bo'lsa (yangi `flags.Visit` orqali aniqlash)
va xato aynan "port band" bo'lsa — `standalone.Main()` avtomatik
`127.0.0.1:0` (OS o'zi bo'sh port tanlaydi) bilan QAYTA urinadi
(`runAndWaitReady` yangi helper funksiyasi). Foydalanuvchi `-addr` bergan
bo'lsa — bu HURMAT qilinadi, avtomatik almashtirilmaydi.

### Ishlab chiqarish paytida topilgan IKKINCHI, chuqurroq Go/Windows xatosi

Birinchi implementatsiya `errors.Is(err, syscall.EADDRINUSE)` bilan "port
band"ni aniqlamoqchi bo'ldi — lekin bu HECH QACHON `true` bermadi (real
port-band holatida qo'lda sinab TOPILDI: PowerShell orqali portni band
qilib, GUI'ning o'zi "IRMOQ - ishga tushmadi" MessageBox'ini ko'rsatgani,
dinamik portga hech qachon o'tmagani orqali). Sabab — bir martalik
tekshiruv dasturi bilan TASDIQLANDI: Go'ning `syscall.EADDRINUSE`
doimiysi Windows'da xom WinSock xato kodiga (`WSAEADDRINUSE = 10048`)
TENG EMAS — Go POSIX-emulyatsiya uchun butunlay boshqa, katta qiymat
(536870914) ishlatadi. `net.Listen`ning haqiqiy xato zanjiri (`*net.
OpError -> *os.SyscallError -> syscall.Errno(10048)`) shu sababli
`errors.Is`orqali HECH QACHON mos kelmaydi.

Tuzatish: `standalone/addrinuse_windows.go` (`//go:build windows`) — xom
errno qiymatini (10048) TO'G'RIDAN-TO'G'RI solishtiradi (`errors.As` bilan
zanjirni ochib); `standalone/addrinuse_other.go` (`//go:build !windows`)
— boshqa platformalarda oddiy `errors.Is` yetarli (POSIX'da bu ikkalasi
mos keladi).

### Qayta sinov — HAQIQIY port band holatida

PowerShell'da `TcpListener` bilan 127.0.0.1:8080 band qilinib (tasdiqlash
fayli bilan sinxronlashtirilib), `IRMOQ-Demo-GUI.exe` ishga tushirildi:
avtomatik `127.0.0.1:24689`ga o'tdi, native oyna to'liq ishlab ochildi
(`MainWindowTitle: "IRMOQ"`, haqiqiy API so'rovlari log'da ko'rindi).
Standart (CGO'siz) build va `standalone` testlari qayta tasdiqlandi.

**Saboq (loyihaning "SINAB ANIQLANGAN fakt, taxmin emas" intizomiga yana
bir dalil):** "matn sifatida to'g'ri ko'ringan" kod (`errors.Is(err,
syscall.EADDRINUSE)`) HAQIQIY port-band holatida sinalmaguncha noto'g'ri
ekani aniqlanmadi — bu ikkinchi marta shu sessiyada (birinchisi —
migratsiya'dagi `;` normalizatsiya bug'i) xuddi shu naqsh bilan topildi.

## `irmoq-build -gui` — sxemadan native oynali .exe (2026-10-01)

Oldingi "Hali ochiq" bandi yopildi: `irmoq-build -schema <papka> -gui` sxemani
`-tags webview`, `CGO_ENABLED=1`, `-ldflags=-H windowsgui` bilan yig'adi —
natija brauzersiz, WebView2 oynali bitta .exe. Standart (`-gui`siz) oqim
o'zgarmadi: `CGO_ENABLED=0`, kross-kompilyatsiya ishlaydi.

- `cmd/irmoq-build/gui.go` `guiToolchain`: CGO kross-kompilyatsiya qilinmaydi
  (maqsad = joriy OS/arxitektura, aks holda aniq xato); hozircha faqat Windows;
  C kompilyator tartibi: `CC` muhit o'zgaruvchisi -> PATH'dagi `gcc` -> winget
  WinLibs papkasi (o'rnatilgandan keyin terminal hali PATH'ni yangilamagan
  holat) -> aniq o'rnatish ko'rsatmasi bilan xato.
- Testlar: `TestGuiToolchain_RejectsCrossCompile`, `TestBuild_Gui` (haqiqiy
  yig'ish; gcc yo'q bo'lsa o'tkazib yuboriladi; ishga tushirilmaydi — oyna ochadi).
- Hali yo'q: Linux/macOS (WebKitGTK/WKWebView) uchun `-gui`; Launcher'ning o'zini
  ham `irmoq-build` orqali yig'ish (hozircha qo'lda `-tags webview` buyrug'i).

## OneBase (ivanarama/onebase, 2026-09-19..30) bilan solishtirish va qabul qilingan tuzatishlar (2026-10-01)

Ibrohim "onebase" deganda aynan `github.com/ivanarama/onebase` loyihasini nazarda tutadi (`_git_backup/ext/onebase` —
fetch qilingan nusxa, 4519 yangi commit). Solishtirishdan keyin, "2-7 gacha savolsiz bajar" ko'rsatmasi bilan quyidagilar
qilindi (har biri alohida commit, testlar bilan):

1. **`recorder_id` indeksi** — registr va ledger jadvallarida (PG+SQLite DDL): Unpost'dagi `DeleteWhere(recorder_id)` butun
   jadvalni skanlamasin. `metadata.StorageFormat` "3" (tartibli raqam, pastga qarang).
2. **PostgreSQL ulanish puli** — `storage/postgres.Open`: MaxOpen 25, MaxIdle 10, lifetime 30 daq; `IRMOQ_PG_MAX_CONNS` bilan.
3. **FK xatosi maydon va qiymatni nomlaydi** — `storage.RefError` (`errors.Is(ErrBadReference)`; moslik uchun `ErrNotFound` ham true);
   PG `Detail`dan (server tilidan mustaqil) ustun/qiymat/jadval, SQLite'da `PRAGMA foreign_key_list` + mavjudlik so'rovi
   (`explainFK`). API: 400 `bad_reference` (avval 404 edi), 4 tilda `err.bad_reference`.
4. **Login himoyasi** — API va Launcher: IP bo'yicha 5 noto'g'ri urinishdan keyin 1 daqiqa blok (429 `rate_limited`, `Retry-After`),
   tana <= 4 KB, parol <= 72 bayt (bcrypt), login <= 128, yangi parol >= 8 belgi, mavjud bo'lmagan login uchun ham bcrypt xarajati
   (vaqt orqali sezdirmaslik). `launcher/loginlimit.go` — `api/loginlimit.go`ning ataylab nusxasi (paketlar bir-birini import qilmaydi).
5. **SQLite zaxira va tiklash** — `storage/sqlite/backup.go` (`VACUUM INTO`, butunlik tekshiruvi, `Rotate`, `Restore` joriy bazani
   `.before-restore-<vaqt>` ga suradi, IRMOQ bazasi ekanini tekshiradi); `-backup <fayl|papka>`, `-backup-keep N`, `-restore <fayl>` —
   `standalone` .exe va `irmoqapi -backend sqlite`da. PostgreSQL uchun pg_dump. **Hali yo'q:** API/UI tugmasi, rejalashtirilgan avto-zaxira.
6. **Saqlash formati tartibli raqam** — baza `irmoq_meta.storage_format` ga yozadi; dastur o'zidan YANGIROQ formatdagi bazani ochmaydi
   va TEGMAYDI (aks holda eski dastur uni "migratsiya qilib" buzardi). Yozuvi yo'q (eski) baza ochiladi va belgilanadi.
7. **`choice_filter`** (faqat `type: ref` -> Catalog, interfeys yordamchisi, saqlashda tekshirilmaydi): `choice_filter: [{field, equals_field | value}]`
   — metadata Link'da tekshiriladi (nishon rekviziti bor, `equals_field` — shu guruhdagi boshqa maydon), `/metadata`da beriladi, UI ro'yxatni
   toraytiradi (sarlavha va tabel qatori), bog'lovchi o'zgarsa mos kelmagan tanlov tozalanadi. Brauzerda tasdiqlandi.

**OneBase'dan HALI olinmaganlar (keyingi nomzodlar):** `datetime` hisobot parametri (bizda timestamp kiritish allaqachon vaqtni oladi — tekshirib ko'rish
kerak), bosma shablonni Excel'dan import (excelize kerak), parol siyosati interfeysdan / TOTP / OIDC, RLS va rollar (§6.6/§26 bilan birga),
`refresh_on` dashbord vidjetlari, `ПередЗакрытием`/yopishda tasdiq, serverda qidiruvli tanlov oynasi, qo'shimcha til paketi (`be`), `CheckRefs`
(registr o'lchovlaridagi havolalar yaxlitligini tekshirish buyrug'i).

## RBAC birinchi versiyasi: rollar, foydalanuvchilar, obyekt darajasidagi ruxsatlar (2026-10-01)

AskUserQuestion — tanlangan ko'lam: **"Obyekt darajasi + foydalanuvchilar"** (rad etilgan: RLS bilan birga; faqat foydalanuvchilar).
OneBase `roles/<rol>.yaml` namunasi (OneBase — asosiy namuna), lekin ingliz kalitlari.

- **`kind: role`** (`metadata/role.go`): `permissions: {catalogs|documents|registers|info_registers|accounting_registers|charts|reports|dashboards:
  {Nom|"*": [amallar]}, system: [query]}`. Amallar: read/write (hujjatda + post = o'tkazish VA bekor qilish), reports/dashboards — run.
  Link'da obyekt nomlari tekshiriladi; `admin` nomi zaxiralangan (ichki, hamma narsaga ruxsat). Bazada saqlanmaydi; `roles/` bo'lmasa hech narsa o'zgarmaydi.
- **Foydalanuvchilar** (`api/auth_handler.go`, `api/users.go`): `UserEntry{hash, roles, disabled}`; eski format (login -> oddiy bcrypt) o'qilganda admin
  deb olinadi. Fayl: `Server.AuthPath` (standalone: `<baza>.auth.json`) yoki `SchemaDir/auth.json`; atomik yozuv, 0600. Fayl yo'q/bo'sh — OCHIQ rejim
  (avvalgidek, hamma narsaga ruxsat). Birinchi yaratilgan foydalanuvchi majburan admin va kirishni yoqadi. Oxirgi faol adminni o'zgartirib/o'chirib bo'lmaydi
  (409 `last_admin`). Bloklangan/o'chirilgan foydalanuvchining mavjud sessiyasi ham yaroqsiz (har so'rovda tekshiriladi).
- **Ruxsat tekshiruvi** (`api/authz.go`): `r.Pattern` + metod -> (guruh, obyekt, amal); ro'yxatda YO'Q marshrut faqat admin uchun (xavfsiz standart).
  `/metadata` javobi foydalanuvchiga ruxsat etilmagan obyektlarni chiqarib tashlaydi va `me{name,admin,query,auth_enabled}` beradi. So'rov konsoli
  (`/query`) — alohida `system: [query]` ruxsati (u obyekt ruxsatlarini aylanib o'tadi). `/users`, `/roles`, `/configurator/*` — admin.
- **Yangi endpoint'lar**: `GET/POST /users`, `PUT/DELETE /users/{nom}`, `GET /roles`, `GET /auth/me`, `POST /auth/password`; xato kodlari `auth_required` (401),
  `login_failed` (401), `forbidden` (403), `last_admin` (409) — 4 tilda.
- **UI**: kirish oynasi (avvalgi `prompt("admin")` o'rniga — login + parol), sarlavhada foydalanuvchi va "Chiqish", admin uchun "Foydalanuvchilar" sahifasi
  (yaratish/rollar/bloklash/o'chirish/parol tiklash), hamma uchun "Mening hisobim" (parol almashtirish), ruxsati yo'q bo'limlar menyudan chiqariladi.
  Brauzerda tasdiqlandi (birinchi foydalanuvchi -> kirish oynasi -> noto'g'ri parol -> omborchi roli faqat o'z bo'limlarini ko'radi).
- **standalone**: endi u ham kirishni qo'llab-quvvatlaydi; `-backup`/`-restore` foydalanuvchilar faylini ham saqlaydi/tiklaydi.
- Demo: `roles/storekeeper.yaml`, `roles/accountant.yaml`. Testlar: `metadata/role_test.go`, `api/rbac_test.go` (to'liq oqim: ruxsat matritsasi, metadata
  filtri, bloklash, oxirgi admin, parol; eski auth.json), `standalone` (zaxira auth bilan).
- **Hali yo'q**: qator darajasi (RLS, `row_access`), maydon maskalash, Launcher'dagi bazalar uchun foydalanuvchilar, TOTP/OIDC, parol siyosati interfeysdan,
  sessiyalar diskda (restartda hamma qayta kiradi), rol o'zgarishi YAML'da — Konfigurator formasi yo'q (faqat YAML), hisobot/dashbord ichidagi vidjetlar uchun
  alohida tekshiruv (vidjet hisobotiga `reports.run` kerak).

## Uzluksiz (gapless) hujjat raqami: `numbering.assign: post` QURILDI (2026-10-02)

Ibrohim "давом эт" dedi; Deferred'dagi §6.2 qismi (qonuniy uzluksiz raqam — Fransiya/Italiya/Saudiya) yopildi. `numbering: {assign: post}`
(standart `create` — avvalgidek): raqam yaratishda EMAS, o'tkazish tranzaksiyasining eng oxirgi qadamida (`posting.postAttempt`, `tx.NextNumber`,
davr kaliti — `Input.Period`) ajratiladi. Natija: muvaffaqiyatsiz o'tkazish (Rollback) raqam sarflamaydi — teshik yo'q; qoralama raqamsiz
(`number` NULL, DDL'da `UNIQUE` NOT NULL'siz — ikkala backend); Unpost raqamni qaytarmaydi, qayta o'tkazishda u o'zgarmaydi va yangisi berilmaydi.
`Result.Number` va Post javobida `number` (faqat shu o'tkazishda berilgan bo'lsa). Demo: `Expense` (`XAR-`).
**Cheklov:** o'tkazilgan va keyin o'chirishga belgilangan hujjat raqami hisoblagichda "band" qoladi (qonun ham shuni talab qiladi, lekin
uzilishsizlik faqat bekor qilinmagan hujjatlar uchun kafolatlanadi — bekor qilish hujjatlari qoidasi alohida qaror).
Testlar: `metadata/numbering_test.go` (`_Assign`), `api/gapless_number_test.go` (SQLite + Postgres).

## RBAC: qator darajasi (RLS) QURILDI (2026-10-02)

Ibrohim "RBAC'ning qolgan qismi (RLS)"ni tanladi. Rol YAML'ida `row_access: {catalogs|documents: {Obyekt: [{field, value | user_attr}]}}`;
foydalanuvchida `attrs` (auth.json, `POST/PUT /users`, Foydalanuvchilar sahifasida "Atributlar": har qatorda `nom=qiymat`). Maydon string/ref/enum
(tenglik) — Link'da tekshiriladi (`metadata.RowRule`, `linkRowRules`). Demo: `roles/regional_seller.yaml` (Sale faqat o'z `customer`i).
- **Qoidalar**: bir obyekt qoidalari — VA; foydalanuvchining bir necha roli — YOKI (bitta ruxsat beruvchi rol cheklovsiz bo'lsa — cheklov yo'q).
  YOKI faqat BITTA umumiy maydon bo'yicha birlashadi (`OpIn`); aks holda 403 (fail-closed, `errRowConflict`). Foydalanuvchida kerakli atribut yo'q —
  shu rol ruxsati bekor (ro'yxat bo'sh).
- **Qayerda** (`api/rls.go`): ro'yxatlar (SQL sharti), `withAuth`da id'li marshrutlarning hammasi (o'qish/o'zgartirish/o'tkazish/belgilash/holat) —
  doiradan tashqari yozuv 404 (mavjudligi oshkor bo'lmaydi), yaratish va yozuvni doiradan chiqaradigan o'zgartirish — 403, `based-on` manbasi.
- **Qamrovdan TASHQARI (ataylab, hujjatlashtirilgan)**: registrlar, ledger, hisobotlar, dashbordlar, so'rov konsoli, `based_on` skriptidagi `query.run` —
  ular agregat beradi; cheklangan foydalanuvchiga ularni (va `system: [query]`ni) bermang. Maydon maskalash (yashirish) — yo'q.
- `postgres.buildWhere`: `OpIn` endi `[]string`ni `pq.Array` + `col::text = ANY($n)` bilan beradi (avval PostgreSQL'da ishlamasdi, ishlatilmagan edi).
- Testlar: `metadata/role_test.go` (`_RowAccess`), `api/rls_test.go` (SQLite + Postgres), `storage/postgres` `_Find_OpIn`.
**Hali yo'q**: registr/hisobot darajasidagi RLS, maydon maskalash, Konfiguratorda rol formasi, TOTP/OIDC, sessiyalarni diskda saqlash.
**Muhit saboqi**: bash heredoc ichidagi python `open(...,'w')` Windows'da satr oxirini CRLF qiladi va `\n` ni haqiqiy yangi qatorga aylantiradi —
fayllarni Write/Edit bilan yozing yoki `newline=''` bering.

## RLS kengaytmasi: registrlar va hisobotlar (2026-10-02)

`row_access` endi `registers` va `info_registers` uchun ham (qoidalar faqat O'LCHOV maydonlari bo'yicha, string/ref/enum — Link'da tekshiriladi;
resurs bo'yicha rad etiladi). Qo'llanadi (`api/rls.go`): registr harakatlari (`Find`), qoldiq ro'yxati/aylanma/davr aylanmasi (doira o'lchov-filtriga
aylanadi, mijoz filtri bilan birlashadi; cheklangan maydonni boshqa qiymatga filtrlasa — bo'sh), kalitli qoldiq so'rovi (begona kalit — 403),
ma'lumot registri ro'yxati/yozish/slice-last, manbali hisobotlar (Register/Catalog/Document/InformationRegister/RegisterTurnover — manba obyektining
doirasi bilan hisoblanadi, shuning uchun dashbordlar ham avtomatik). Registr va hisobotlarda doira faqat BITTA VA-to'plam (bir nechta cheklovchi rol —
403 `errRowConflict`; ro'yxatli catalog/document'da OpIn bilan birlashadi).
**Fail-closed**: `so'rov tilidagi hisobot` (`query:`) va so'rov konsoli (`POST /query`) qator cheklovi bor (har qanday `row_access`li roli bor)
foydalanuvchiga 403 — ular RLS'ni aylanib o'tadi. Ledger/buxgalteriya registri (subconto JSON) va `query.run` skriptlari (ishonchli sxema kodi) qamrovdan tashqari.
Demo `RegionalSeller`: Sale — o'z `customer`i, Stock + hisobotlar — o'z `item`i. Testlar: `api/rls_test.go` (`_RegistersAndReports`, SQLite + Postgres),
`metadata/role_test.go`.
**Hali yo'q**: ledger RLS (hisob/subconto bo'yicha), registr atributlari bo'yicha cheklov, bir nechta cheklovchi rolni registrda birlashtirish, maydon maskalash.

## RLS: buxgalteriya registri, maydonni yashirish; TOTP; OIDC/SSO (2026-10-02)

Ibrohim "RBAC'ning qolgan qismi"ni to'liq so'radi (ledger RLS, maydon maskalash, TOTP/OIDC) — hammasi qurildi.

- **Ledger RLS** (`api/rls_ledger.go`): rolda `row_access: {accounting_registers: {Journal: [{accounts: ["9400", "acc_2910"]}, {accounts_attr: my_accounts}]}}`
  (hisob kodi/nomi/ID; guruh — avlodlari bilan; `accounts_attr` — foydalanuvchi atributi, vergul bilan). Provodka ko'rinadi, agar debet YOKI kredit hisobi
  ruxsat etilganlardan (`storage.OpAnyOf` — yangi YOKI sharti, ikkala backend). Balans/aylanma faqat ruxsat etilgan hisoblar uchun (aks holda 403;
  aylanmada hisob ko'rsatilmasa — avtomatik toraytiriladi), manba `AccountingRegister` bo'lgan hisobotlar ham. Ro'yxatda provodkaning ikkinchi tomoni
  ham ko'rinadi (qabul qilingan kelishuv). Demo: `roles/expense_accountant.yaml`.
- **Maydonni yashirish** (`api/mask.go`): rolda `hidden_fields: {catalogs|documents|info_registers: {Obyekt: [maydon]}}` — javoblardan (ro'yxat, bitta yozuv,
  `/metadata`, forma guruhlari) olib tashlanadi, yozishga urinish 403, uni ishlatadigan manbali hisobot 403. Maydon yashirin, agar o'qishga ruxsat beruvchi
  BARCHA rollar yashirsa. Demo: `roles/items_clerk.yaml`. `restricted()` endi `hidden_fields` ni ham hisobga oladi (so'rov tili/konsoli berilmaydi).
- **TOTP** (`api/totp.go`, RFC 6238, faqat stdlib): `POST /auth/totp/setup|enable|disable`, login `code` (yo'q bo'lsa 401 `totp_required`), replay himoyasi
  (oxirgi qadam), admin `PUT /users/{n} {"reset_totp": true}`. UI: login oynasida kod maydoni, "Mening hisobim"da yoqish/o'chirish. RFC vektori testda.
- **OIDC/SSO** (`api/oidc.go`, faqat stdlib): `oidc.json` (auth.json yonida; gitignore'da) — authorization code + PKCE (S256), discovery, JWKS (RS256, `none`
  rad etiladi), iss/aud/exp/nonce, `allowed_email_domains`, `auto_create` + `default_roles` (admin bo'lishi mumkin emas), parolsiz (Hash bo'sh) foydalanuvchi,
  bloklanganlar kirmaydi, auth yoqilmagan bo'lsa rad etiladi. Token UI'ga `#oidc_token=` bilan qaytadi. Soxta IdP bilan testlangan (`api/oidc_test.go`).
  Qamrovdan tashqari: ES256/PS256, refresh token, single logout, guruh claim -> rol.

## 6 ta `kind:` storage/API qatlami QURILDI (2026-10-02)

Ibrohim "3 ni to'liq bajar" dedi. Natija: API 12/13 kind'ni qamraydi (`subconto_type` — lug'at). Har biri alohida commit, testlar SQLite + Postgres'da.

1. **Task** (`task_<Nom>` jadvali: katalogga o'xshash + `completed`; `/tasks/...` CRUD, `complete`, `deletion-mark`; UI "Topshiriqlar"). Rol: `tasks: [read, write]`.
2. **Processor** (bazada saqlanmaydi; `POST /processors/{n}/run`; Tengo: `params`, `catalogs.<Nom>.add({...})` BUFER — ishlov tugagach bitta tranzaksiyada yoziladi,
   `log(...)`, `query`, `decimal`, `reject`; registr/hujjat yozish YO'Q). UI: forma + natija. Rol: `processors: [run]`. `businesslogic/processor.go`.
3. **ПВХ** (`ref: ChartOfCharacteristics.X`): FK emas — ona jadvalning shu maydon nomli ustuni kanonik JSON (PG JSONB, SQLite matn; `DEFAULT '{}'`, ixtiyoriy).
   API: yozishda obyekt (xususiyat turlari tekshiriladi, decimal MATN), o'qishda obyekt; `/metadata`da `chars`; UI: xususiyatlar sub-formasi. Qamrov: Catalog, Task,
   Document sarlavhasi, ma'lumot registri. Skriptda hujjat sarlavhasidagi ПВХ maydoni hozircha JSON matn. GIN indeks va xususiyat bo'yicha filtr — yo'q.
   (Eski dizayndagi alohida `<field>_values` ustuni o'rniga maydon nomining o'zi ishlatildi — FK yo'qligi uchun ikki ustun kerak emas.)
4. **ПВР + Регистр расчета**: `calc_<Nom>` jadvali (Append-Only, faqat recorder_id bo'yicha o'chirish; `calculation_type` CHECK; davr CHECK), hujjat `post_calc_registers`
   + `calculations.<Nom>.add({calculation_type, period_start, period_end, ...})`, Unpost o'chiradi. Siqib chiqarish (Displaces) hisobi `GET .../effective` (guruh —
   `displace_by` rekvizitlari; `registered_before` — Перерасчет ko'rinishi), bazaviy davr yig'indisi `/base` (aniq decimal), tur formulasi `POST /evaluate` va skriptda
   `calculations.<Nom>.evaluate(type, input)` (formula: `input` -> `result`). UI: "Hisob-kitob registrlari". Rol: `calc_registers: [read]`.
   Demo: `PayrollTypes`/`Payroll`/`Accrual` (+`Employees`). Qamrovdan tashqari: avtomatik qayta hisoblash, chegaralarning ko'chma siqib chiqarilishi.
5. **ChartOfAccountsMapping runtime**: `GET /chart-mappings/{n}/translate?ledger=&aggregate=` — manba reja provodkalari nishon rejaga (N:1, ixtiyoriy Tengo skripti:
   `entry`, `emit({...})` — bo'lish), BAZAGA YOZILMAYDI (hisobot). Dasturda qo'shilgan (nomsiz) hisobga tegadigan provodka `untranslated`. Demo: `IFRS` + `NationalToIFRS`.
   `businesslogic/mapping.go`. Rol: `mappings: [run]`.

Eslatmalar: `.gitignore`ga `auth.json`/`oidc.json` qo'shildi (qa serveri sxema papkasiga auth.json yozgan edi — o'chirildi, commit'ga tushmagan).
Brauzerda (tizim Chrome) tasdiqlandi: kalc/mapping/task/processor/ПВХ sahifalari, TOTP login oqimi. Hali yo'q: ПВХ/Task/Processor Konfigurator formalari (faqat YAML),
mapping natijasini tarjima qilingan leder'ga yozish, `audit_trail`.

## Etishmayotganlar: ПВХ filtri + GIN, audit_trail (2026-10-02)

- **ПВХ xususiyati bo'yicha filtr**: `?properties.color=red` (enum/string/decimal MATN/bool/int; xususiyat turiga ko'ra qiymat tahlili, noma'lum — 400).
  `storage.OpJSONHas` (PG: `col @> {"k": v}`, SQLite: `json_extract(col, '$."k"') = ?`); PostgreSQL'da ПВХ ustunlariga GIN (`jsonb_path_ops`) indeks avtomatik.
  Decimal xususiyat YOZILGAN matn bilan solishtiriladi ("2.500" != "2.5").
- **audit_trail** (noperiodik ma'lumot registri; avvalgi "DDL rad etadi" olib tashlandi): trigger o'rniga ILOVA darajasida (ikkala backend, foydalanuvchi nomini
  bilish uchun). `Engine.Upsert` audit yoqilgan jadvalda BITTA tranzaksiyada: eski qator (PG: FOR UPDATE) -> upsert -> yangi qator -> farq -> `sys_audit_log`
  (`id, table_name, record_pk, action INSERT|UPDATE, diff {ustun: {old,new}}, user_name, created_at`). O'zgarishsiz upsert yozilmaydi. Jadval Append-Only (`sys_`
  prefiksi `isAppendOnly`'da: Update/DeleteWhere -> ErrAppendOnly). Foydalanuvchi: `storage.WithAuditUser(ctx, nom)` (`withAuth` o'rnatadi). `ConfigureTotals` auditli
  jadvallarni belgilaydi. O'qish: `storage.AuditReader.ListAudit`; `GET /api/v1/info-registers/{n}/audit` (FAQAT admin: eski qiymatlar/yashirin maydonlarni ochadi);
  UI: registr sahifasida "Tarix" jadvali. Demo: `ItemDefaultUnit`. transfer `sys_audit_log`ni ham ko'chiradi. **Yo'q:** oylik partition/BRIN, sovuq arxiv (S3/Parquet),
  DELETE yozuvlari (noperiodik registr qatorini o'chirib bo'lmaydi), boshqa jadvallar uchun audit.
- **Muhit**: C: diski to'ldi (go build cache) — `GOCACHE`/`GOTMPDIR`/`TEMP`ni E:\ ga yo'naltiring (`E:\gocache`, `E:\gotmp`).

## Ledger RLS subkonto bo'yicha; Konfigurator yangi kind'lari (2026-10-02)

- **Ledger RLS, subkonto**: `row_access.accounting_registers.<Reg>: [{subconto: {Counterparties: "<id>"}} | {subconto_attr: {Counterparties: customer}}]` (aynan BITTA tur).
  Provodka ko'rinadi, agar debet YOKI kredit subkontosida shu tur qiymati teng (`storage.OpJSONHas` + `OpAnyOf`; ro'yxat va manbali hisobot). Aylanma-saldo shu
  subkonto filtri bilan (faqat bitta subkonto qoidasi va hisob qoidasiz bo'lsa; mijoz begona qiymat filtrlasa — bo'sh; murakkab birlashma 403). Hisob balansi (`/balances`)
  subkonto bo'yicha cheklangan foydalanuvchiga 403 (balans subkontoni bilmaydi). Demo: `roles/counterparty_accountant.yaml`. Qoidalar bir ro'yxatda YOKI bilan.
- **Konfigurator**: daraxtda task, processor, ПВХ, ПВР, hisob-kitob registri, mapping va rollar; `POST /configurator/objects {kind, name}` shablonlari
  (task, processor, chart_of_characteristics, role) — yoziladi, sxema tekshiriladi, xatoda fayl o'chadi.

## Mapping materialize va Перерасчет (2026-10-02)

- **Mapping materialize** (`api/mappings_materialize.go`): `POST /chart-mappings/{n}/materialize {ledger, into, from?, to?}` (faqat admin) — manba leder provodkalari
  translate qoidasi bilan tarjima qilinib, nishon leder'ga (mapping.target_chart'ga bog'langan; resurslari manba resurslarini qamraydi, rekvizitlari manbada bor) yoziladi:
  `recorder_id` = manba hujjat, `recorder_type` = `mapping:<Nom>`, subkonto o'zgarishsiz. Nishon hisob talab qilgan subkonto manbada yo'q bo'lsa — `untranslated`.
  IDEMPOTENT: shu mapping avval yozgan qatorlar davr ichida recorder bo'yicha o'chiriladi (Append-Only istisnosi), keyin yangilari yoziladi — bitta tranzaksiya, ltotals yuritiladi.
  Manba hujjat Unpost qilinsa nishon qatorlar o'zi o'chmaydi — qayta materialize kerak. Demo: `JournalIFRS` (IFRS rejasi). UI: "Jurnalga yozish" tugmasi.
- **Перерасчет** (`api/calcrecalc.go`): tur YAML'ida `prorate: true` — yozuv summasi haqiqiy (siqib chiqarilmagan) davrga mutanosib: maqsad = summa × (haqiqiy soniyalar / to'liq soniyalar)
  (decimal aniq, resurs shkalasiga yaxlitlanadi). `POST /calc-registers/{n}/recalculate {registration_period?, from?, to?}` (faqat admin): hisobdagi summa (yozuv + tuzatishlar)
  maqsaddan farq qilsa, TUZATISH yozuvi QO'SHILADI (`source_id` = asl yozuv, `recorder_type` = `recalc`, `registration_period` = so'ralgan vaqt, manfiy ham mumkin); takroriy chaqiruv
  hech narsa yozmaydi (idempotent); siqib chiqaruvchi bekor qilinsa keyingi chaqiruv teskari tuzatish yozadi; asl yozuvi Unpost qilingan (yetim) tuzatishlar o'chiriladi. `calc_` jadvaliga
  nullable `source_id` ustuni qo'shildi (implicit, YAML'da e'lon qilib bo'lmaydi) — eski bazalar yangi sxema versiyasi bilan rad etiladi/migratsiya talab qiladi. `/base` yig'indisi tuzatishlarni
  o'z ichiga oladi (= haqiqiy summa). Avtomatik ishga tushirish (post/unpost paytida) QILINMADI — qo'lda/rejalashtirilgan chaqiruv (UI "Qayta hisoblash"); sabab: Unpost/Post tranzaksiyasiga
  katta qayta hisobni qo'shish xavfli. Demo: `Salary` (`prorate: true`).

## Provodka uchun qoldiqqa asoslangan Smart Retry (2026-10-02) + OIDC guruh -> rol

- **`ledger_balances.<Ledger>.get({account})`** (Tengo): hisob nomi/kodi/ID bo'yicha qoldiq — har resurs uchun `<res>` (Net = debet − kredit), `<res>_debit`, `<res>_credit` (Decimal),
  provodkasiz hisob — nol. `balances.<Registr>.get` bilan BIR XIL intizom: o'qish tranzaksiyadan oldin, o'qilgan hisoblar qulflanadi (kalit `lockKeysForLedgers` bilan bir xil:
  `ledger:<Nom>` + account ID), tranzaksiya ichida qayta o'qiladi; farq bo'lsa Smart Retry (butun oqim qaytadan, skript YANGI qoldiqni ko'radi). Kod: `businesslogic/ledgerbalances.go`,
  `posting/ledgerbalances.go`; `storage.Tx.BatchGetLedgerBalances` (yangi, ikkala backend). Demo: `Settlement` hujjati (zachyot kreditorlik qarzidan oshmasin).
  Test: `api/ledger_retry_test.go` — o'qish bilan qulf orasida boshqa hujjat qoldiqni o'zgartiradi, qayta urinishda ortiqcha zachyot RAD etiladi (SQLite + Postgres).
  Eslatma: "Offset" so'rov tilida zaxiralangan so'z — hujjat nomi sifatida ishlatilmaydi.
- **OIDC guruh -> rol**: `oidc.json`da `groups_claim` + `role_map` {IdP guruhi: rol}; har kirishda SSO-foydalanuvchi (parolsiz) rollari yangilanadi (mos guruh yo'q — `default_roles`),
  parolli foydalanuvchilarga tegilmaydi, admin'ga xaritalash rad etiladi (`api/oidc.go`, `api/oidc_groups_test.go`).

## Migratsiya: YANGI obyektlar jadvallari (2026-10-02)

`MigrateSchema` (ikkala backend, `migrate_new.go`) endi Catalog/Document'dan tashqari sxemaga YANGI qo'shilgan har qanday obyekt uchun (registr, ma'lumot registri, topshiriq, hisob-kitob
registri, hisoblar rejasi, leder, jamlanma, audit jurnali, raqam hisoblagichi ...) bazada jadval yo'q bo'lsa `GenerateDDL`dagi CREATE TABLE (+ FK, indeks) ni bajaradi (dry-run ham to'liq reja
beradi). MAVJUD jadvallarga TEGILMAYDI. Natija: Konfigurator "Play" (`reload`) va `standalone` qayta yig'ish yangi registr/topshiriq/... qo'shilganda 409/rad emas — baza moslashadi.
`otherDDLChanged`: endi faqat QO'SHILISH ruxsat (mavjud operator o'zgarsa/yo'qolsa — 409); FK cheklov nomidagi tartib raqami (generator sanaydi) solishtirishda e'tiborga olinmaydi
(`normalizeFKName`), `standalone.otherTablesMatch`: "bazada yo'q" — farq emas. Testlar: `storage/postgres/migrate_new_test.go`, `standalone/migrate_new_test.go`, `api/configurator_newkind_test.go`.
**Hali yo'q**: mavjud registr/hisoblar rejasi/leder jadvaliga ustun qo'shish, RETYPE, DROP; yangi `totals`ni mavjud registrda yoqish (jadval yaratiladi, SyncTotals ishga tushishda to'ldiradi).

## Migratsiya: mavjud jadvalga ustun qo'shish; Konfigurator rol dizayneri (2026-10-08)

- `MigrateSchema` (ikkala backend, `migrate_new.go`) endi MAVJUD har qanday jadvalga (registr, ma'lumot registri, hisob-kitob registri, leder, topshiriq ...) sxemada yangi qo'shilgan
  ustunni `ALTER TABLE ADD COLUMN` bilan qo'shadi: har doim NULL qabul qiladi (DEFAULT'siz NOT NULL olib tashlanadi), FK cheklovi qo'shilmaydi. Mavjud ustunga tegilmaydi.
  Ustunni OLIB TASHLASH / turini o'zgartirish hamon rad etiladi (Play 409, standalone — xato). Solishtirish: `postgres.StmtOnlyAdds` (Play), `columnsSubset` (standalone, `pragma_table_info`).
- Konfigurator **rol dizayneri**: `GET/PUT /configurator/roles/{nom}` + UI (obyekt x amal matritsasi, tizim ruxsati `query`); server faqat `permissions:` kalitini almashtiradi
  (row_access/hidden_fields saqlanadi), sxema validatsiyasi bilan, xatoda fayl qaytariladi. Testlar: `storage/sqlite/migrate_columns_test.go`, `api/configurator_role_test.go`.
- Hali yo'q: Task/Processor/ПВХ vizual formalari (faqat YAML), PostgreSQL uchun ustun-migratsiya testi (kod umumiy, server kerak), qatordagi RLS/hidden_fields rol dizaynerida.
- **Maydonlar muharriri** (Konfigurator, 2026-10-08): `GET/PUT /configurator/fields/{kind}/{nom}` (kind: task, processor, chart_of_characteristics, catalog) — maydon nomi/turi/uzunligi/aniqligi/havolasi/enum qiymatlari;
  nom bo'yicha mavjud tugun yangilanadi (id, synonyms, choice_filter saqlanadi), sxema tekshiriladi, xatoda fayl qaytadi. Test: `api/configurator_fields_test.go`; brauzerda tasdiqlandi.
  Muhit: brauzer sinovi `_git_backup/qa/runqa.mjs` (patchright yo'li CodeGPT kengaytmasi versiyasiga bog'liq — hozir 3.24.77).
- **Rol dizayneri kengaytmasi** (2026-10-08): `row_access` (RLS: maydon + qiymat | foydalanuvchi atributi; murakkab qoidalar — buxgalteriya registri accounts/subconto — o'zgarishsiz saqlanadi va faqat o'chiriladi) va `hidden_fields` (maydon belgilari). PUT'da kalit yuborilmasa fayldagi qiymat saqlanadi, bo'sh obyekt — kalitni o'chiradi (`setTopKey`).
- **Maydonlar muharriri kengaytmasi**: obyekt sinonimlari (ru/uz-Cyrl/uz-Latn/en) va ishlov skripti (`script_inline`; `script:` fayl bo'lsa faqat ko'rsatma). ПВХ va ishlov uchun alohida forma shu muharrir orqali (xususiyatlar/parametrlar + sinonim + skript).
- **Buxgalteriya registri RLS qoidalari rol dizaynerida** (2026-10-08): `accounts` (kod ro'yxati, sxemadagi hisoblar datalist sifatida), `accounts_attr`, `subconto` (tur + qiymat), `subconto_attr` (tur + atribut). GET `ledgers` hisoblar va subkonto turlarini beradi (`roleLedgerInfo`). Dasturda qo'shilgan hisoblar ro'yxatda ko'rinmaydi (qo'lda yoziladi).

## Buzuvchi migratsiya: DROP va RETYPE — opt-in (2026-10-08)

`MigrateSchemaOpts(..., destructive bool)` (ikkala backend, `migrate_destructive.go`; `MigrateSchema` = `destructive=false`). Faqat aniq so'ralganda:
- **DROP**: GenerateDDL'dagi har jadvalda sxemada yo'q ustun `ALTER TABLE DROP COLUMN` bilan ma'lumoti bilan o'chiriladi (`irmoq_*` xizmat jadvallariga tegilmaydi). Indeks/cheklovda ishtirok etgan ustun SQLite xatosi bilan tugaydi (tranzaksiya bekor).
- **RETYPE**: PostgreSQL'da `ALTER COLUMN TYPE ... USING col::tur` (tur `format_type` bilan solishtiriladi; qiymat yangi turga o'tmasa xato, hamma narsa bekor). SQLite ustun turini o'zgartira olmaydi — `MigrateRetypeSkipped` sifatida faqat hisobotga yoziladi.
- Ulanish: Konfigurator `POST /configurator/reload {"allow_destructive": true}` (UI: 409 `schema_db_change` bo'lsa tasdiq oynasi), `standalone -allow-destructive`. Bayroqsiz eski xatti-harakat saqlanadi (409 / rad). Avval zaxira oling (`-backup`). CHECK/indeks o'zgarishlari (ustun bo'lmagan) buzuvchi rejimda ham qo'llanmaydi.
- Testlar: `storage/sqlite/migrate_destructive_test.go`, `storage/postgres/migrate_new_test.go` (`DropAndRetype`, haqiqiy PostgreSQL 16 bilan o'tdi), `api/configurator_reload_test.go`, `standalone` (`AllowDestructive`).

## SQLite: ustun turini o'zgartirish — jadvalni qayta qurish (2026-10-09)

Buzuvchi migratsiyada (`allow_destructive` / `-allow-destructive`) SQLite endi tur o'zgargan ustunni "faqat hisobot" qilmaydi (`MigrateRetypeSkipped` endi ishlatilmaydi, turi saqlandi): `rebuildTable` — kerakli `CREATE TABLE` bilan `<jadval>__rebuild`, umumiy ustunlarni ko'chirish (decimal ustun `irm_dec_fmt` bilan yangi shkalaga), eskisini o'chirish, qayta nomlash, jadval indekslarini qayta yaratish. FK qayta qurish uchun o'chiriladi: `MigrateSchemaOpts` destructive rejimda bitta ulanishda `PRAGMA foreign_keys=OFF` -> tranzaksiya -> `PRAGMA foreign_key_check` (buzilish bo'lsa xato, hammasi bekor) -> Commit -> `foreign_keys=ON`. Yangi turdagi CHECK (masalan decimal shakli) ko'chirishda tekshiriladi: sig'maydigan qiymat - xato va jadval o'zgarmaydi. Test: `TestSQLite_MigrateSchema_RetypeRebuildsTable`. Hali yo'q: boshqa jadvallarning indekslari/CHECK'lari o'zgarishi (ustun bo'lmagan), triggerlar (sxemada yo'q).

## "Savdo" — yengil savdo dasturi (UNF'dan kichik) REJASI (2026-12-01)

Ibrohim: IRMOQ'ning maqsadi — UNF katta bo'lgan kichik korxonalarga oddiy dastur; dastur qurish jarayonida
platformaning o'zi takomillashadi, OneBase'dan (2026-12-01'da yangilandi, v0.15.0; `examples/trade` — eng yaqin
namuna) o'rganiladi. AskUserQuestion: birinchi navbat — **savdo**; tannarx — **FIFO, partiyalar bo'yicha**.
To'liq reja, platforma bo'shliqlari (P1 qism-kalit qoldig'i + qulf, P2 `lock_by`, P3 konstantalar, P4 Excel import,
P5 jurnallar, P6 tannarxni qayta hisoblash) va 8 bosqich: `docs/savdo_plan.md`. Tasdiq kutilmoqda.

### Savdo 1-bosqich QURILDI: FIFO poydevori (2026-12-01)

Platforma: `balances.<Registr>.list(filter)` + `Tx.ListBalances` (micro-check), registrda `lock_by` (qulf granulyarligi —
posting `lockKeysFor`, `balanceReads`, `document.Unpost` uchalasi `RegisterDef.LockKeyDims` orqali), skript global'lari
`document_id`/`period`, UI'da hujjat-havola raqam bilan. Konfiguratsiya `configs/savdo/` (Purchase/Sale, Batches, GrossProfit).
Tafsilot va kamchiliklar: `docs/savdo_plan.md`, "1-bosqich natijasi". OneBase nusxasi 2026-12-01'da yangilandi (v0.15.0).

### Savdo 2-bosqich QURILDI: qarzlar, kassa/bank, pul oqimi (2026-12-01)

`configs/savdo`: Settlements/Cash/CashFlow registrlari, CashIn/CashOut/CashTransfer hujjatlari (based_on Sale/Purchase).
Platforma: `optional: true` maydon (faqat string, "" saqlanadi; `document.validateHeader`/qatorlar, `/metadata`, UI `input()`),
`GET /favicon.ico` 204. Tafsilot: `docs/savdo_plan.md`, "2-bosqich natijasi".

### Savdo 3-bosqich QURILDI: ombor amallari va umumiy skript modullari (2026-12-01)

Platforma: `modules/<nom>.tengo` -> `reg.Modules`, skriptda `import("nom")` (`businesslogic.newScript`; versiyaga kiradi).
`configs/savdo`: `modules/fifo.tengo`, Transfer/WriteOff/Inventory/CustomerReturn, Losses; Batches faqat `batch_date` bilan
(OneBase namunasi). Tafsilot: `docs/savdo_plan.md`, "3-bosqich natijasi".

### Savdo 4-bosqich QURILDI: konstantalar, default_constant, on_change, narxlar (2026-12-01)

**Qaror o'zgarishi:** 2026-08-21'dagi "Konstantalar metadata'dan TASHQARIDA" qarori Savdo rejasi (P3, Ibrohim tasdiqlagan)
bilan bekor qilindi — `kind: constants` (OneBase namunasi, `metadata/constants.go`, bitta qatorli `constants` jadvali).
Qo'shimcha: `default_constant:`, hujjatda `on_change:` (`businesslogic.RunOnChange`, `POST /documents/{name}/on-change`),
`posting.LoadConstants` (skriptlarda `constants`). Tafsilot: `docs/savdo_plan.md`, "4-bosqich natijasi".
Keyingi: 4a — menyu bo'limlari (podsistemalar), Ibrohim skrinshoti bo'yicha.

### Savdo 4a QURILDI: menyu bo'limlari — `kind: subsystem`, `kind: app` (2026-12-01)

Ibrohim skrinshoti (1C/OneBase uslubi: yuqorida bo'limlar, chapda guruhlar, bosh sahifa KPI) bo'yicha. `metadata/subsystem.go`,
`/metadata` -> `subsystems`, `app`; UI `buildNav` ikki rejimda (podsistemali / eski tekis). Dashbord `view: total` so'rov
hisobotida ham. Tafsilot: `docs/savdo_plan.md`, "4a-bosqich natijasi".

## Platforma versiyasi: v0.2.0 (2026-12-01)

Ibrohim savoli ("IRMOQ'ning o'z versiyasi o'zgardimi?") — o'zgarmagan edi: yagona belgi git `v0.1.0` (2026-09-27),
undan beri 49 commit. Endi: `version/version.go` (`Version = "0.2.0"`, semver), `CHANGELOG.md`, `-version` bayrog'i
(irmoqapi, irmoq-build, yig'ilgan dasturlar), `/api/v1/metadata` -> `platform_version`, UI sarlavhasida "IRMOQ 0.2.0 · sxema ...",
git teg `v0.2.0`. Qoida (AGENTS.md, Workflow discipline): yangi imkoniyatlar to'plami tugaganda MINOR, tuzatishda PATCH
oshiriladi, CHANGELOG yoziladi (`version/version_test.go` tekshiradi), teg qo'yiladi.

### Savdo 5-bosqich QURILDI: hisobotlar, bosma shakllar, rollar — IRMOQ 0.3.0 (2026-12-01)

Platforma: o'rnatilgan sana parametrlari (`api/report_query.go` `builtinDateParam`), `PlanColumn.Ref` (so'rov havola ustunlari,
`SchemaRegistry.RefField`), bosma shakl `translations`/`totals`, UI ruxsat bo'yicha filtr. Versiya 0.3.0, teg v0.3.0.
Tafsilot: `docs/savdo_plan.md`, "5-bosqich natijasi"; `CHANGELOG.md`.

### Savdo 6-bosqich QURILDI: buyurtmalar, rezerv, jurnallar — IRMOQ 0.4.0 (2026-12-01)

Platforma: qidiruvli tanlov maydoni (`refCombo`, `chooseFromList`, `quickCreate`; Ibrohim 1C skrinshoti bo'yicha),
hujjat-havola tanlovi, `kind: journal` (`metadata/journal.go`), `optional` havola (NULL), `sqlReservedWords` (metadata).
Konfiguratsiya: CustomerOrder/SupplierOrder, Reserves/OrdersToShip/OrdersToReceive. Tafsilot: `docs/savdo_plan.md`,
"6-bosqich natijasi"; `CHANGELOG.md`. Teg v0.4.0. OneBase UI sozlash imkoniyatlari (shaxsiy menyu, ustunlar, hisobot
variantlari) tahlil qilindi — taklif qilingan, qaror kutilmoqda.

## IRMOQ 0.5.0 — takomillashtirish ishi (2026-12-01, 04:18–12:18 rejasi)

Ibrohim: "avval IRMOQ'ning o'zini takomillashtir; bugungi xatolarni tahlil qil; OneBase roadmap'idagi
"готово" bandlarini tatbiq qil". Reja, xatolar jadvali va vaqtli jurnal: `docs/irmoq_improvement_plan.md`
(har band alohida commit, ikkala bazada testlar, brauzerda tekshiruv). Natija — 0.5.0, `CHANGELOG.md`.
Muhim qarorlar:
- Taqiqlash sanasi `irmoq_settings` (kerak bo'lganda yaratiladigan kalit-qiymat jadvali, sxema DDL'iga
  kirmaydi) da; ketma-ketlik belgisi `sequence_from` va qayta o'tkazish navbati ham shu yerda.
- Ketma-ketlikni tiklash hujjat sanasini harakatlaridagi eng erta `period`dan oladi (hujjatda sana
  maydoni yo'q); faqat qoldiq registrlari va buxgalteriyadagi keyingi harakat "buzilish" hisoblanadi.
- HTTP servis skripti bazaga to'g'ridan-to'g'ri yozmaydi — bufer, bitta tranzaksiya (AGENTS.md 16-qoida).
- Excel import tashqi kutubxonasiz (`internal/xlsx.Read`); son matni float'ga aylanmaydi.
- Hisobot pivot natijasi oddiy ustunlar (`pv_*`) — CSV/Excel/chop etish o'zgarishsiz.
- **Свёртка (tarixni qisqartirish) QILINMADI**: 2026-09-19 muzlatilgan qaror ("faqat haqiqiy hajm
  muammosida") — OneBase'da "готово" bo'lsa ham alohida tasdiqsiz boshlanmaydi.
Muhit: C: to'lgan — `GOCACHE=/e/gocache GOTMPDIR=/e/gotmp`; bash heredoc'da teskari chiziq siqiladi
(`\x00` -> NUL bayt) — Go/JS satrlarini Edit tool bilan yozing yoki natijani `grep -c $'\x00'` bilan tekshiring.

## IRMOQ 0.6.0 (2026-12-01) — yangi alifbo (alfavit.uz) va qo'shimchalar

Ibrohim: "alfavit.uz/alphabet — IRMOQ'ni yangi alifbo bilan yangilab chiq; 0.6.0". Tekshiruv: IRMOQ `uz-Latn`
harflari allaqachon yangi edi (Ğ Ö Ş Ç, 28 harf). Tuzatilgani: tutuq belgisi o'rnida oddiy `'` qolgan joylar -> `ʼ`
(U+02BC), o'zlashma so'zlarda `ц` -> `s` (`-tsiya` -> `-siya`, alfavit.uz qoidasi), Savdo/demo sinonimlaridagi
eski imlo. `api/i18n_test.go` (`TestI18n_UzLatnUsesNewAlphabet`, `TestSchemaSynonyms_UzLatnNewAlphabet`) qaytishiga
yo'l qo'ymaydi. Go kodidagi xato/izoh matnlari ataylab eski lotinda qoldi (dasturchi uchun; UI ularni kod
orqali tarjima qiladi). Boshqa qo'shimchalar — `CHANGELOG.md` 0.6.0.

## Saqlash formatini yangilash (B51a, 2026-12-01) — AGENTS.md 18-qoida

Ibrohim B51 ni so'radi (platforma yangilanganda mijoz bazasi ochilishi): 2026-09-19 dagi "eski baza haqida o'ylama"
ko'rsatmasi pilotdan oldingi davr uchun edi; **v0.7.0 (StorageFormat "3") dan boshlab** mijoz bazasi yangi
platformada ochilishi SHART. `standalone/formatup.go`: `formatUpgrades[N]` - har yangi format uchun qadam
(oldin avtomatik zaxira `<baza>.before-format-<eski>-<vaqt>.db`, keyin barcha qadamlar bitta tranzaksiyada,
xatoda hech narsa o'zgarmaydi); `TestFormatUpgradesComplete` qadamsiz formatni o'tkazmaydi. Format 1-2 bazalari
(pilotdan oldin) qo'llab-quvvatlanmaydi. Hali yo'q: PostgreSQL server rejimida (`irmoqapi -backend postgres`)
format belgisi va qadamlari.

## SI yordamchi va MCP server (B33, 2026-12-01) - IRMOQ 0.9.0

Ibrohim "B33 ni Fable 5.2 bilan bajar" dedi; reja bandi "alohida qaror bilan" edi, shuning uchun uch qaror
AskUserQuestion bilan olindi (uchalasida tavsiya etilgan variant): (1) qamrov - **chat + MCP** (chat hujjat
qoralamasini yaratishi keyingi qadamga qoldi), (2) protokollar - **Anthropic + OpenAI-mos**, (3) ruxsat -
**admin + `system: [ai]` rollari**, RLS/yashirin maydonli foydalanuvchiga ma'lumot asbobi berilmaydi.
To'liq hujjat: `docs/ai_assistant.md`; qoida: AGENTS.md 20.

- `internal/llm`: `Client.Run(Request{System, Messages, Tools, MaxSteps})` - asboblar bilan agent tsikli.
  `anthropic` protokoli **rasmiy Go SDK** bilan (claude-api ko'rsatmasi: SDK mavjud tilda xom HTTP emas;
  standart model `claude-opus-5-5`; Anthropic'ning o'z manzilida `fallbacks: "default"` + beta sarlavha
  `option.WithJSONSet`/`WithHeaderAdd` orqali, 400 bo'lsa parametrsiz qayta urinadi). `openai` protokoli
  stdlib HTTP (bu Claude emas - boshqa provayderlar va lokal modellar uchun, Ibrohim qarori).
  **Narxi:** SDK tranzitiv bog'liqliklari (otel, tidwall, jsonschema) dastur hajmini 27 -> 36 MB qildi.
  Hajm muhim bo'lsa Anthropic qismini ham stdlib HTTP'ga o'tkazish mumkin (alohida qaror).
- `api/ai.go`: sozlama `irmoq_settings.ai_config` (JSON; kalit API'da qaytarilmaydi, `${env:NOM}`),
  `POST /api/v1/ai/chat`. Asboblar `describe_data` va `run_query` (so'rov tili, `query.Prepare` + faqat
  o'qiydigan `RunPlan`, 200 qator). **So'rov konsolidan farqi:** har manbaning o'qish ruxsati tekshiriladi -
  `storage.PlanSources` (reflection bilan butun reja daraxti: yashirin JOIN, virtual jadval, ichki so'rovlar;
  yangi tugun turi qo'shilsa ham ko'zdan qochmaydi). `principal.restricted()` bo'lsa asboblar berilmaydi.
  Testda soxta mijoz `Server.AIClient` orqali qo'yiladi.
- UI: `#/ai` (admin), suzuvchi chat (`mountAIChat`; tarix faqat sahifa xotirasida; `aiRichText` - innerHTML'siz,
  faqat `**qalin**`, ro'yxat va `#/...` havolalar - brauzerda `<b>` va `javascript:` havola matn bo'lib qolishi
  tekshirildi). Konsolda Monaco yo'qligi kabi, chat ham offline UI qoidasini buzmaydi (tashqi skript yo'q).
- `internal/mcpserver` + `irmoq mcp`: qo'lda yozilgan JSON-RPC 2.0 (stdio, qatorma-qator), protokol
  versiyalari 2025-06-18 / 2025-03-26 / 2024-11-05. Asboblar faqat o'qiydi; mavjud bo'lmagan `-db` fayli
  rad etiladi (sqlite.Open yangi fayl yaratib qo'ymasin).
- Demo rollar: Storekeeper va RegionalSeller'ga `system: [ai]` (ikkinchisi - cheklangan foydalanuvchi namunasi).
- **O'tkazib yuborilgan qoida tuzatildi:** 0.8.0 relizida moslik namunasi (AGENTS.md 19) qo'shilmagan edi -
  `git worktree` bilan `v0.8.0` kodidan yasab qo'shildi; 0.9.0 namunasi ham. Reliz qilishda
  `compatFixtureName`ni yangilab, namunani yozish - majburiy qadam.
- SDK kuzatuvi: v2.16.0 kalitni `Authorization: Bearer` bilan yuboradi (API versiyasi 2026-10-21) -
  Anthropic-mos uchinchi tomon manzillari `x-api-key` kutsa ishlamasligi mumkin (sinalmagan).

**Hali yo'q:** chat qoralama yaratishi, streaming, kunlik token chegarasi, chat auditi jadvali, Tengo
`ai.ask`, rasmdan hujjat tanish, MCP yozish asboblari va PostgreSQL'da `query`, B56 (Konfiguratordagi SI).
Haqiqiy provayder (haqiqiy kalit) bilan sinov o'tkazilmagan - faqat soxta serverlar bilan.

## Patternlar tahlili va B59-B62 (2026-12-01)

Ibrohim `docs/book-patterns-guide.md` (5 kitob: PoEAA, DDD, EIP, DDIA, Fridl) bo'yicha loyiha tahlilini so'radi:
`docs/irmoq_kitob_patternlari_tahlil_2026-12-01_1710.html` (27 pattern: 20 bor, 5 qisman, 2 yo'q; 8 taklif).
Tanlangan 1, 2, 7, 8 bajarildi; indeks - `docs/PATTERNS.md` (AGENTS.md: yangi ishdan oldin o'qiladi).

- **B59 `Idempotency-Key`** (`api/idempotency.go`, `storage/*/idempotency.go`): POST catalogs/documents va `/hs/*`;
  kalit + javob asosiy yozuv bilan BITTA tranzaksiyada `irmoq_idempotency` ga (24 soat, foydalanuvchi bo'yicha);
  takror - `Idempotent-Replayed: true`, boshqa tana - 422 `idempotency_mismatch`; parallel poyga - PRIMARY KEY,
  ikkinchi tranzaksiya bekor va avvalgi javob. Ma'lumotnoma kalit bilan kelganda `tx.BulkInsert` orqali yoziladi.
- **B60 unpost izi** - `sys_unpost_log` (Append-Only, kerak bo'lganda yaratiladi). `sys_audit_log` ATAYLAB
  ishlatilmadi: undagi `CHECK (action IN ('INSERT','UPDATE'))` eski bazalarni format yangilashga majbur qilardi.
  DELETE qarori (2026-09-05) o'zgarmadi.
- **B61 `pattern:`** (`metadata/pattern.go`): faqat string, anchor majburiy, RE2; tekshiruv yozishda (API, import,
  skript), eski qiymatlar o'qiladi. Savdo: Ibrohim talabi bilan 1C'dagidek ikki maydon - `tin` (ИНН/СТИР, korxona,
  9 raqam) va yangi `pinfl` (ПИНФЛ/ЖШШИР, jismoniy shaxs, 14 raqam, `id: cp-pinfl`), ikkalasi ixtiyoriy; Shop HTTP
  servisi xaridorni ИНН yoki ПИНФЛ bo'yicha topadi. Savdo 1.0.1. "ИНН bo'yicha rekvizitlarni to'ldirish" (soliq
  xizmatidan) - QURILMAGAN, alohida qaror (tashqi integratsiya).

## UI yuqori qismi 1C uslubida (B63, 2026-12-01)

**Tuzatildi (o'sha kuni, Ibrohim Zavod Control bilan solishtirdi): BITTA qator** - dastur nomi, "Главная" va ochiq
formalar, o'ngda qidiruv, mavzu, "Система", eng o'ngda masshtab (`index.html` - `#tabs` topbar ichida). Quyidagi ikki
qatorli birinchi variant bekor qilindi.
Birinchi variant: 1-qator - dastur nomi, o'rtada qidiruv,
o'ngda mavzu, foydalanuvchi va "Система" (til tanlash shu menyu ichida, `langMenuBlock`); 2-qator (`#tabs`) -
"Главная" (`#home-tab`), ochiq formalar yorliqlari (`#ptabs`, avval sahifa ichida edi), eng o'ngda masshtab.
Bo'limlar (podsistemalar) yuqori qatordan chap panelga ko'chdi: bo'lim sarlavhalari, joriysi ochiq. Podsistemasiz
sxemada ham ikkala qator bor, "Система"da faqat til.

## B64 - Konfiguratsiya bazada: mijoz qatlami (2026-12-01) - a, b, c QURILDI

Ibrohim savoli: konfiguratsiya va baza alohida, OneBase'da konfiguratsiyani bazada saqlash mumkin - mijozga
qaysi biri qulay? Tahlil `docs/b64_konfiguratsiya_bazada_tahlil.md`: OneBase `config_source: database`
yetkazuvchi yangilanishida konfiguratsiyani BUTUNLAY almashtiradi (`DELETE FROM _onebase_config`), birlashtirish
yo'q. Ibrohim qarori: **V varianti** - asos va nashr exe ichida (faqat o'qish), mijoz/hamkor o'zgarishlari bazadagi
qatlamda; **asos obyektini o'chirish TAQIQLANADI** (faqat qo'shish va almashtirish, 1C kengaytmalari kabi).

- `storage.ConfigLayerStore` (`irmoq_config_layer (path, content, base_hash, updated_at)`, SQLite BLOB, PG BYTEA,
  kerak bo'lganda yaratiladi), `transfer` qatlamni ham ko'chiradi.
- `api/schemafiles.go`: Konfiguratorning BARCHA fayl murojaatlari `schemaFiles` interfeysi orqali (`dirFiles` -
  `irmoq run -schema`, `layerFiles` - qatlam). Asos faylini yozish = nusxa qatlamga + `base_hash` (asos faylining
  SHA-256); asos bilan bir xil mazmun - nusxa o'chadi; asos faylini o'chirish `errBaseFileDelete`, qulflangan nashrda
  asos fayli o'qilmaydi/yozilmaydi `errLockedBaseFile` (ikkalasi 409 `config_protected`). `Server.LayerBase`,
  `LayerLocked`, `SetLayerError`, `OnSchemaReloaded`.
- `standalone`: sxema = asos + qatlam (`configlayer.go`, jadval yo'q bo'lsa yaratilmaydi); qatlam yuklanmasa asos
  bilan ochiladi (qo'shuvchi migratsiya, sxema versiyasi yozilmaydi, xato `/metadata` `config_layer.error` va UI
  bannerida); "▶" dan keyin `irmoq_meta.schema_version` yangilanadi (keyingi ishga tushishda zaxira olinmaydi).
  `irmoq pack -lock` -> `standalone.MainPacked(..., locked)`.
- UI: "Система" -> "Конфигуратор" (admin, yangi oyna), Konfiguratorda "Доработки: в базе" belgisi (versiyalar
  tugmasi qatlam rejimida yashirin - B64e).
- Haqiqiy oqim tekshirildi: `irmoq pack` qilingan Savdo exe -> yangi ma'lumotnoma + "▶" -> qayta ishga tushish ->
  yangi asos exe (yangi ma'lumotnoma bilan) mijoz o'zgarishini saqlab ochildi.
- **B64d QURILDI:** `api/configurator_layer.go` - `GET /configurator/layer` (new | changed | conflict: vendor_changed /
  vendor_added / vendor_removed), `GET .../layer/diff` (asos -> qatlam; qulflangan nashrda mazmunsiz), `POST .../layer/resolve`
  `{keep: mine | vendor}`; `/metadata` `config_layer.conflicts`; Konfiguratorda belgi -> "Доработки в базе" oynasi, ilovada banner.
  Ziddiyatda mijoz nusxasi ishlashda davom etadi (o'zgarish yo'qolmaydi), yetkazuvchining shu fayldagi tuzatishi ko'rinmaydi.
- **B64e QURILDI:** `api/configurator_layer_versions.go` - qatlam surati zip (fayllar + `.irmoq-layer.json` manifesti
  yo'l -> base_hash), `irmoq_config_layer_versions` jadvali; B54 versiyalar endpoint'lari qatlam rejimida bazadan; "▶" dan
  keyin surat; `GET/POST /configurator/layer/export|import` (import avval sxemani tekshiradi, joriy holatni tarixga yozadi,
  README kabi sxema bo'lmagan fayllarni olmaydi); `Savdo.exe -layer-export/-layer-import <papka>` (`standalone/layercmd.go`).
- **B64f QURILDI:** moslik namunasi `savdo-1.0.1-irmoq-0.12.0.db` qatlam bilan; reliz 0.12.0.
- Hali yo'q: `irmoq run -overlay` rejimida Konfigurator (papka rejimi o'zgarmadi), qatlamdagi asos obyektini "yashirish"
  (qaror bilan taqiqlangan).

## B65 / B66 - `order_by` va `indexes:` (2026-12-01)

OneBase tahlilidan (Ibrohim tanlovi). `metadata/listorder.go` (parser, ref va ПВХ order_by'da taqiqlangan, bool va
ПВХ indekslanmaydi), `storage/indexes.go` (`DeclaredIndex`, `OrderKey`, `UniqueError`, `IndexSyncer`),
`storage/*/indexes.go`. Muhim qaror: indekslar HAR ishga tushishda sinxronlanadi va takrorlar bo'lsa dastur
OCHILADI (indeks o'tkazib yuboriladi, banner) - B51: yangi reliz mijoz bazasini ochmay qo'ymasin. Konfigurator
"▶" esa rad etadi (joriy indekslarga qaytaradi). Qatlam yuklanmagan holatda indeks o'chirilmaydi. UI'dagi "eng
yangisi tepada" (order=desc) faqat order_by'siz ro'yxatlarda; "oxirgilari" kerak joylar aniq `sort=created_at`.
Qoida: AGENTS.md 22. Savdo konfiguratsiyasiga (STIR noyobligi) HALI qo'shilmagan - Ibrohim bilan kelishiladi.

## B67 - `before_write` va `post_question` (2026-12-01)

`businesslogic/hooks.go` (RunBeforeWrite / RunPostQuestion), `api/hooks.go`. `before_write` - API'da (yaratish, tahrir,
ma'lumotnoma importi), sxema skriptlari (ishlov, HTTP servis) chaqirmaydi - ular ishonchli. `post_question` - faqat
`interactive: true` (UI), REST savolsiz (OneBase bilan bir xil: kod va HTTP API hodisani chaqirmaydi). Savdo'ga hali
qo'shilmagan. Qoida: AGENTS.md 23. Savdo 1.0.2 relizida `min_platform` 0.13 ga ko'tariladi (CHANGELOG eslatmasi).

## B68 - Ofisda bir nechta kompyuter: LAN, Windows xizmati, /healthz (2026-12-01)

`api/lan.go` (lanGuard - ochiq rejimda tarmoqdan 403; /healthz), `launcher/lan.go` (`Base.LAN`), `internal/winsvc`
(o'rnatish va xizmat rejimi; `irmoq service ...`, `Savdo.exe service ...`). Qoida: AGENTS.md 24. Xizmatni haqiqiy
o'rnatish administrator huquqi bilan Ibrohim tomonidan tekshirilishi kerak (sessiyada admin yo'q edi).

## B69 / B70 - rasm, formatlangan matn, bo'ysunuvchi ma'lumotnoma (2026-12-01)

`format: image | richtext` (string maydon belgisi, `metadata/listorder.go` checkFieldFormat), `api/images.go` (rasm
yuklash/berish, `sanitizeRichText`), UI `imageThumb`/`richNodes`. `owner:` (`OwnerField = "owner"`, loader
`autoOwnerFilter`, `ChoiceCondition.Required`), UI `subordinateLists`. Qoida: AGENTS.md 25. Savdo 1.0.2 da qo'llangan.
Hali yo'q: tashlab ketilgan (forma bekor qilingan) rasmlarni tozalash, rasm o'lchamini kichraytirish (thumbnail).

## B71 - hujjat bosqichlari marshruti (2026-12-02)

OneBase "Этапы объекта" namunasi. `state_route:` (faqat `states:` bilan): `transitions: [{from, to: [...], roles: [...]}]`,
`deadline_days`, `enforce: warn|strict` (standart warn - ishlab turgan bazada yoqish hech narsani buzmasin).
`metadata/stateroute.go` (parse + rollar Link'da), `document.SetStateWith` (yagona yo'l: strict - `ErrStateTransition`
409, rol - `ErrStateRole` 403; `SetState` - rolsiz qobiq), `api/stages.go` (`GET /documents/{name}/stages`: bosqichga
kirgan vaqt - `irmoq_events` oxirgi `state`/`state_off`, yo'q bo'lsa created_at; RLS sharti bilan), tarix detali
"from → to", marshrutdan tashqari - `state_off`. `/metadata`: `state_route`, `me.roles`. UI: formada faqat keyingi
bosqichlar (rolga mos; warn'da qolganlari alohida guruhda), marshrut sxemasi, `#/stages`. AGENTS.md 26.
Ish boshqa agentning tugallanmagan o'zgarishlari (configs/korxona va boshqalar) ishchi daraxtda turganda git worktree
(`../irmoqdev-b71`, branch `b71`) da bajarildi. Hali yo'q: bosqich o'zgarganda skript (hook), bosqich bo'yicha xabarnoma,
marshrut grafini Konfiguratorda chizish.

## B72 - jonli ro'yxat va bildirishnomalar (2026-12-02)

`api/live.go`: jarayon ichidagi shina (`liveHub`, mijoz navbati 64, to'lsa tashlanadi - server kutmaydi), `GET /api/v1/events`
(SSE; `ready`, `change`, `notify`, 25 s `ping`; `SetWriteDeadline` o'chiriladi; `StopLive` - `http.Server.RegisterOnShutdown`,
aks holda Shutdown ochiq oqimni kutib qolardi). `change` {kind, object, id?, action, client?}: `logged` (forma amallari, tarix bilan
bir joyda), `livePub` (topshiriqlar, ma'lumot registri), ishlov (id'siz), HTTP servis, import; hujjat o'tkazilsa/bekor qilinsa
uning registrlari, ledger va ma'lumot registrlari ham. Filtr - `p.can(guruh, obyekt, read)`, RLS/yashirin maydonli foydalanuvchiga
id'siz. `X-Irmoq-Client` (UI `CLIENT_ID`) - o'z o'zgarishi qayta yuklanmaydi. Skript `notify(kimga, matn)` (`businesslogic/notify.go`,
`RunResult/ProcessorResult/HTTPServiceResult.Notifications`, `posting.Result.Notifications`) - bufer, Commit'dan keyin
`publishNotifications`; ochiq rejimda (autentifikatsiyasiz) hammaga. UI: EventSource emas, `fetch` oqimi (token sarlavhada),
2..30 s qayta ulanish, qayta ulanganda ro'yxat yangilanadi; ro'yxat 600 ms dan keyin qayta chiziladi (filtrga yozilayotgan
bo'lsa yoki oyna ochiq bo'lsa kutadi), formada avtomatik emas - ogohlantirish. Hodisalar bazada saqlanmaydi; bir nechta
server jarayoni (klaster) uchun tashqi shina kerak bo'ladi - hozir bitta jarayon. AGENTS.md 27.

## Konfigurator 1C ko'rinishida - 1-bosqich (2026-12-03)

Ibrohim 1C Konfiguratori skrinshotlarini yuborib, shunga yaqin ko'rinish so'radi; tahlil javobidan keyin ikki bosqich kelishildi.
**1-bosqich QURILDI**: `api/ui/configurator.js` oxiridagi bo'lim - `TREE_LAYOUT` (1C tartibi, "Общие" papkasi: subsystem, role,
http_service, subconto_type, mapping), `ICONS` (inline SVG, rang - CSS `.ic-<tur>`), `objChildren` (rekvizitlar/tabel qismlari/
formalar/maketlar - runtime `/metadata`dan), ochiq tugunlar `localStorage irmoq_cfg_tree`, qidiruv (nom + sinonim; obyekt ichi
yopiq). Xossalar oynasi `#objwin` (`ow` holati): Основные (`api/configurator_object.go`, faqat `synonyms:` almashtiriladi, nom
o'zgartirilmaydi - havolalar kaskadi alohida ish; `chart_of_characteristics`/mapping'da sinonim yo'q), Данные (maydonlar muharriri;
hujjat uchun `configurator_fields.go` `?section=` - tabular_sections.<qism>, yo'q qism PUT'da yaratiladi; registrlar - faqat ko'rish),
Формы (forma dizayneri), Права (barcha rollar GET, o'zgarganlari PUT - faqat permissions/system, row_access/hidden_fields saqlanadi;
`*` ruxsati o'chirilgan katakcha), Текст (Monaco). Dizaynerlar `$formDesigner` vkladka ichiga ko'chiriladi; "Закрыть" -
`designerClosed()` (oyna ochiq bo'lsa "Основные"ga). Saqlanmagan o'zgarish bo'lsa boshqa obyekt/vkladkaga o'tishda so'raladi.
Yon tuzatish: `el()` endi `false/null` atributni qo'ymaydi (`selected/disabled/checked` - oldin har doim qo'yilardi).
Testlar: `api/configurator_object_test.go`; brauzerda: daraxt, sinonim saqlash, hujjat tabel qismi, forma, huquqlar saqlash,
qidiruv, registr (faqat ko'rish), matn, rol/hisobot konstruktori oyna ichida, "+" bilan yangi ma'lumotnoma.
**2-bosqich QURILDI (2026-12-03)**: Нумерация, Движения, Макеты, Ввод на основании, Прочее. Server: `configurator_object.go`
`objectPropKeys` (hujjat: numbering, post_*, script_inline, based_on, print_forms, order_by, indexes, before_write, post_question,
on_change, closes_period; ma'lumotnoma: order_by, indexes, before_write, hierarchical), `PUT {set}` - bo'sh qiymat (null, "", false,
bo'sh ro'yxat) kalitni olib tashlaydi, `script:` (tashqi fayl) bo'lsa `script_inline` yozilmaydi, xatoda eski matn. UI: `PROP_TABS`,
`owPropTab` (GET -> `ow.edit` nusxa -> vkladka -> PUT faqat shu kalitlar), skriptlar `scriptBox` (Monaco "tengo", `ow.editors`
vkladka almashganda dispose). Tartib ro'yxatida faqat saralanadigan turlar (havola/ПВХ yo'q). Bosma shaklning `translations`,
`totals`, `template` kalitlari o'zgarishsiz qaytariladi. Test: `TestConfiguratorObject_SetProps`; brauzerda beshala vkladka.

## Menyu 1C tartibida - "А" va "Б" variantlari (2026-12-06)

Ibrohim Bulut konfiguratsiyasi menyusini yoqtirmadi (bo'limlar obyekt turi bo'yicha, hujjat va registr bir xil nomda,
registrlar asosiy menyuda, "Создать" yo'q). Tahlil: IRMOQ menyusi erkin guruhli (`groups`), OneBase avval tur bo'yicha
(`contents`) edi, keyin 169-rejada erkin guruhlarga o'tdi. Ibrohim "А" va "Б" ni tanladi ("В" - uch qatlamli sozlash, B81 -
keyin). Qilingan: UI `buildNav` bo'lim ichini 1C tartibida quradi (`NAV_ROLE`: Создать / muallif guruhlari / Отчёты /
Сервис / См. также, yig'ilganlik `irmoq_nav_opened`), `KIND_ICON` tur belgilari, subsystem `important:` (metadata, link'da
element bo'limda bo'lishi tekshiriladi), `SchemaRegistry.SubsystemNameClashes` (til -> en -> title -> identifikator,
katta-kichik harf farqlanmaydi) -> `/metadata nav_problems` (faqat admin), `documents[].can_write`. Savdo menyusi ham
shu tartibda ko'rinadi (konfiguratsiya o'zgarmadi). Bulut menyusini ish sohasi bo'yicha qayta tuzish - ikkinchi agent
ishini ko'rib chiqishda.

## Ikkinchi agent ishi ko'rib chiqildi va qo'shildi (2026-12-06)

Ikkinchi agent (2026-12-02 va 12-06) UK rejasi platforma ishlarini (P1 HTTP, P6 bank, P9 migratsiya, P10 tarkibiy hujjat
havolasi, P11 allocate) va `configs/korxona`, `configs/hosting`, `configs/bulut` ni commit qilmasdan qoldirgan edi.
Ibrohim: "ko'rib chiq va commit qil". Asl holatda testlar toza edi. Ko'rib chiqishda topilib TUZATILGAN: (1) HTTP
yo'naltirish ruxsat ro'yxatini chetlab o'tardi (CheckRedirect), javob 2 MB dan katta bo'lsa jim kesilardi; (2) P9 o'lchov
to'ldirgandan keyin registr jamlanmasi eski kalit bilan qolardi (noto'g'ri qoldiq) - `resetTotalsTables` (jadval qayta
yaratiladi, SyncTotals to'ldiradi), test tuzatishsiz yiqilishi tekshirildi; (3) tuzilma indeksi faqat P9 bo'lsa va
xatolarni yutib (`_, _ =`) qayta qurilardi - endi `syncStructuralIndexes` har yangilashda, har indeks o'z tranzaksiyasida,
xato qaytariladi; indeks farqi otherTablesMatch'da to'siq emas; (4) P10 metadata'da istalgan obyektda ruxsat edi, lekin
API/UI faqat registr harakatlarini bilardi - endi faqat jamg'aruvchi registrda, `<nom>_type` to'qnashuvi tekshiriladi;
(5) bank fayli faqat UTF-8 edi - Windows-1251 ham. Qolgan cheklovlar CHANGELOG'da. Codex o'rnatilmagan - kross-ревью
o'tkazilmadi. `configs/korxona` C2(a) qaroriga ko'ra keyinchalik Savdo 2.0 ga birlashtirilishi kerak.


## B79 ro'yxat ko'rinishlari va B81 menyuni sozlash (2026-12-06) - IRMOQ 0.15.0

Faqat UI (`api/ui/app.js`) va `api/user_settings.go` (umumiy scope `menu`). B79: `listViewSettings`/`setListView`
(`settings/user/list/<kind>.<nom>.view` {mode, panel}), `groupTree`, `tilesView`, `listPanel`; guruhni bosish uni ochadi,
elementni bosish - panel yoqilgan bo'lsa panelda, aks holda forma; ildizda "hammasi" (avvalgi dizayn). B81: ikki qatlam -
`settings/shared/menu/nav` (admin) va `settings/user/menu/nav` (faqat farq: hidden/shown, hidden_sections/shown_sections,
section_order, favorites); `navLayer`, `visibleSubsystems` (ustma-ust), `allSubsystems` (filtrsiz). Ruxsat o'zgarmaydi.
Hali yo'q: tekis (podsistemasiz) menyuda sozlash, hujjat ro'yxatida plitka/daraxt, guruh ichidagi qidiruvni daraxtda saqlash.

## Hujjat sanasi (1C "Дата документа") QURILDI (2026-12-06) - saqlash formati 4

Ibrohim tasdiqladi (jurnal ishi paytida: ro'yxat `created_at` bo'yicha, qoldiq `period` bo'yicha edi - orqa sanada
mos kelmasdi). Qarorlar:
- **Tizim ustuni `date`** (`metadata.DocumentDateColumn`), sarlavha maydoni EMAS (`date` nomli maydon - sxema xatosi).
  "Devor soati" (`metadata.WallClock`), registr `period`i bilan bir xil yozuv. DDL: NOT NULL + indeks; DEFAULT -
  faqat zaxira (mahalliy vaqt), chunki testlar va eski yo'llar jadvalga to'g'ridan-to'g'ri yozadi; asosiy yo'l -
  `document.Create` (berilmasa joriy vaqt).
- **O'tkazish sanasi = hujjat sanasi**: UI'dagi alohida "Дата проведения" olib tashlandi; `POST .../post`da `period`
  ixtiyoriy (berilmasa - hujjat sanasi), berilsa hujjat sanasi unga tenglashadi (posting 6.5-qadam). Guruhlab
  o'tkazishda har hujjat o'z sanasi bilan (1C kabi).
- Ro'yxat standart tartibi `date, id`; `?date__from/__to`, `sort=date`; jurnal, hujjat tanlovi, qidiruv - `date`.
  Raqam davri (yil/oy) hujjat sanasidan. So'rov tilida `Document.X.date`, bosma shaklda `{date}`.
- **Eski bazalar** (B51/AGENTS 18): standalone format 3 -> 4 qadami (`formatUpgrades[4]`, oldin zaxira),
  `irmoq run` (SQLite va PostgreSQL) har ishga tushishda `EnsureDocumentDates` (idempotent; PG'da ustun NOT NULL
  bo'lsa jadval qayta ko'rilmaydi). To'ldirish: o'tkazilgan - harakatlarining eng erta `period`i (registr, ledger,
  periodik recorder ma'lumot registri; `recorder_type` = hujjat nomi), qolganlari - `created_at` devor soati.
  Moslik namunalari (0.7..0.15) ochiladi, eski sotuv sanasi = harakat sanasi (`TestCompat_OldReleaseDatabases`).
- Hali yo'q: manbali hisobotda (`source: Document.X`) `date` maydoni; ketma-ketlikni tiklash (repost) hamon harakatlar
  sanasidan (`date` bilan bir xil, chunki o'tkazishda tenglashadi).

## `auto_single` - yagona elementli maydonni yashirish (1C "Несколько организаций") QURILDI (2026-12-06)

Ibrohim so'rovi (matn bilan berilgan ТЗ). `FieldDef.AutoSingle` (YAML `auto_single`, faqat `ref: Catalog.X`, aks holda
sxema xatosi; `hide_if_single` sinonimi ATAYLAB qo'shilmadi - bitta kalit). Faqat interfeys (`api/ui/app.js`
`autoSingleOf`/`singleFields`/`applyAutoSingle`): forma ochilganda har ma'lumotnomaga `?limit=2` (ierarxikda
`is_group=false`; o'chirilganlar va RLS bo'yicha ko'rinmaydiganlar sanalmaydi). Aynan 1 ta bo'lsa: yangi yozuvda bo'sh
maydonga qo'yiladi; qiymat shu elementga teng bo'lsa maydon (tabel qismida ustun, `td hidden`) yashiriladi, qiymat
saqlashda yuboriladi, yashirin ustun "bo'sh qator" tekshiruvida hisobga olinmaydi. Saqlangan yozuvda bo'sh yoki boshqa
qiymat - maydon ko'rinadi (jim to'ldirilmaydi). Qamrov: hujjat sarlavhasi, tabel qismi, ma'lumotnoma formasi (topshiriq
formasi - yo'q). Testlar: `metadata/autosingle_test.go`, `api/autosingle_test.go`; brauzerda tasdiqlandi.

## 1C bilan ulanish 1-bosqich: tabel qismiga buferdan qo'yish QURILDI (2026-12-06)

Reja: `docs/onec_bux_reja_2026-12-06.md`. Yangi endpoint EMAS - mavjud `POST /documents/{name}/import-rows`
(Excel import) qayta ishlatildi, `partial: true` qo'shildi: xatoli qiymat qatorni rad etmaydi (maydonsiz qaytadi),
xatolar `code` bilan (`not_found`/`ambiguous`, `errImportNotFound/Ambiguous` sentinel). UI `sectionEditor`: `paste`
hodisasi (faqat tab yoki yangi qator bo'lsa - bitta katak odatdagidek), `parseTSV` (Excel qo'shtirnoqlari), ustun
mosligi sarlavha (nom/sinonim) yoki tartib (1C "N" ustuni tashlanadi), auto_single yashirin ustunlar hisobga
olinmaydi; topilmagan katak `.paste-err`, qo'yilgan matn placeholder'da. Keyingi: 2-bosqich (OData mijozi).

## Rang sxemalari va hujjat tugmalari joyi (2026-12-06)

Foydalanuvchi so'rovi (matn bilan berilgan ТЗ). `metadata/appui.go`: `app.yaml` `ui: {theme, form_actions}`
(`AppThemes` = default, 1c-taxi, emerald, graphite, ocean; `AppFormActions` = bottom, top, both; noma'lum qiymat -
sxema xatosi; `SchemaRegistry.UI()` doim to'liq qiymat beradi). `/metadata` -> `ui`. Sozlama scope `ui` (user va
shared; shared yozish - admin): `ui/theme {theme}`, `ui/form_actions {form_actions}`. UI: `uiPrefs`,
`effectiveUI` (foydalanuvchi -> admin -> sxema), `html[data-scheme]` (yorug'/qorong'i `data-theme` dan MUSTAQIL;
oxirgi sxema `localStorage irmoq_scheme` da - ochilishda yaltirash yo'q), "Внешний вид" oynasi (`showAppearance`,
jonli ko'rish, "Отмена" qaytaradi). CSS: so'ralgan nomlar (`--primary`, `--surface`, `--sidebar-bg` ...) mavjud
tokenlarga (`--accent`, `--panel`) bog'langan, butun CSS qayta nomlanmadi; chap menyu `.nav` ichida umumiy
tokenlarni (`--text`, `--muted`, ...) `--sidebar-*` ga qayta belgilaydi. Hujjat formasi: `form_actions: both` da
tepadagi panel `mirrorBar` - asl tugmalarni bosadi (data-hotkey faqat aslida). Hali yo'q: ma'lumotnoma/topshiriq
formalarida tugmalar joyi, foydalanuvchi o'z ranglarini (palitra) berishi.

## 1C bilan ulanish 2-bosqich: OData mijozi QURILDI (2026-12-06)

Reja va qolgan bosqichlar (3 - ma'lumotnomalarni sinxronlash `onec:` e'loni, 4 - `based_on: onec`, 5 - kengaytma,
6 - hujjatlar): `docs/onec_bux_reja_2026-12-06.md`. Qilingan: `internal/onec` (faqat GET, json.Number -> decimal,
sahifalash `$top/$skip` + `Ref_Key` tartibi, 50 000 chegarasi - xato, obyekt nomi/GUID regex, boshqa xostga
yo'naltirish yo'q, `Error{Kind}` + maslahat; element 404 maslahatsiz, to'plam 404 - "Настройка стандартного
интерфейса OData"). `metadata/onec.go`: `app.yaml onec_sources` (faqat nom/sinonim; `url` kaliti - sxema xatosi).
`api/onec.go`: sozlama `irmoq_settings` `onec_source.<nom>` (parol qaytarilmaydi, `${env:}`), admin endpoint'lar,
`scriptOneC` -> `businesslogic.OneCReader` (ProcessorContext/FillContext `OneC`; posting'da YO'Q). `Server.OneCHTTP`
testlar uchun. **Jonli baza sinaldi (2026-12-06):** Reliz_65.1, foydalanuvchi `BoshBuxgalter` (parolsiz), `ibsrv` orqali (IIS uchun
admin huquqi yo'q) - buyruq va OData tarkibini COM bilan belgilash usuli rejada (2-bosqich). OData 89 obyekt,
`internal/onec/live_test.go` (IRMOQ_ONEC_LIVE_URL/USER/PASSWORD bilan) va API "Проверить подключение" ishladi.
Bazada ma'lumot deyarli yo'q - 3-4-bosqichlar jonli sinovi uchun 1C'da sinov ma'lumoti kerak.
UX eslatma: bo'sh parol maydoni "o'zgartirmaslik" degani; parolsiz foydalanuvchiga o'tishda "удалить сохраненный пароль".

## 1C bilan ulanish 3-bosqich: ma'lumotnomani sinxronlash (`onec:`) QURILDI (2026-12-07)

Reja: `docs/onec_bux_reja_2026-12-06.md` (3-bosqich). Ma'lumotnoma YAML'ida `onec:` (`metadata/onec_sync.go`):
`source` (app.yaml onec_sources), `object` (OData nomi), `key` (string >= 36, optional, noyob indeks shart),
`filter`, `groups` (faqat hierarchical), `fields` (oddiy xossa | `{ref: X_Key}` - nishon ma'lumotnomada ham
`onec:` | `{value, map}` - enum/string/decimal), `match` (string, oddiy xossa bilan moslangan). Majburiy
rekvizitlar `fields` da bo'lishi shart; havolalar halqasi - xato. `api/onec_sync.go`: `POST /catalogs/{name}/
onec-sync {dry_run}` - `OneCSyncOrder` (bog'liqlar avval), har biri: 1C'dan `All` (+`$select`), mavjudlar `Find`,
moslash key -> match (bitta bo'sh nomzod), id oldindan (havola va ota guruh shu bo'yicha), qiymatlar turi bilan
(uzunlik, pattern, decimal aniqligi - yaxlitlanmaydi, sana "devor soati", 0001-01-01 - bo'sh), noyob indeks
oldindan tekshiriladi, yangi guruhlar avval (FK), hammasi `writeAllCtx` - BITTA tranzaksiya. O'zgarmagan qayta
yozilmaydi; `deleted` 1C DeletionMark bo'yicha; before_write chaqirilmaydi. UI: `onecSyncButton` (metadata
`onec` faqat yozish huquqi va qator cheklovi yo'q bo'lsa; `onec_key` ustuni ro'yxatda yashirin). Savdo: 5
ma'lumotnoma. **Topilgan nuqson (2-bosqich):** `url.Values.Encode` bo'sh joyni "+" qiladi, 1C uni o'qimaydi
va `$filter` jim noto'g'ri natija beradi - endi "%20" (AGENTS.md 29). Jonli `Reliz_65.1` (soxta korxona
ma'lumoti, `ibsrv` 18314-port) bilan tasdiqlandi. Keyingi: 4-bosqich (`based_on: onec`).

## 1C bilan ulanish 4-bosqich: hujjatni 1C'dan to'ldirish (`based_on: onec`) QURILDI - IRMOQ 0.18.0 (2026-12-07)

Reja: `docs/onec_bux_reja_2026-12-06.md` (4-bosqich). Hujjat YAML'ida `based_on: [{onec, object: Document_X, filter,
expand, list, key, missing, script}]` (`metadata/onec_basedon.go`; `object` faqat `Document_`, `key` - optional
string >= 36, `missing` standart `ask`). Sintaksis: 5-bo'lim 1-qarordagi `source: "1C:Document.X"` o'rniga
`onec: buh, object:` (stage 4 bo'limidagi ko'rinish). `api/onec_fill.go`: `GET /documents/{name}/onec-choices`
(OData $filter: DeletionMark, e'lon filtri, `Date ge/le datetime'...'`, `substringof('q', Number)`; $expand list
yo'llaridan avtomatik; 50 tadan, avval olinganlar `key` bo'yicha), `POST /based-on {onec, object, key}` (1C `Get` ->
`FillContext.OneCSource` (onecValue bilan Decimal) va `OneCRef`). `onecResolver`: topilmasa auto/ask - oldindan
UUIDv7 id va `pending`, sync - `onecSyncCatalogs` (to'liq sinxronlash, yozish huquqi) va skript qayta, qolganlari
`missing`. Saqlash: `documentBody.OneCCreate` -> `onecPrepareCreate` (`onecSyncRun` "only" rejimi: faqat shu
GUID'lar, teskari tartibda bog'liq yo'q elementlar - birlik, ota guruh - qo'shiladi; `preset` - qoralama id
saqlanadi, match bo'yicha biriktirilsa id almashtiriladi) -> `inTx`: `writeAllTx` + `document.CreateTx`.
`fill.header.set`: `date` qabul qilinadi, `undefined` maydon tashlanadi; timestamp zona belgisisiz bo'lsa `Z`
qo'shiladi, `0001-01-01` - bo'sh. UI: `onecFillButtons`, `onecChooseDialog`, `onecFillPanel` (ask tanlovi
qoralamani joriy qiymatlar bilan qayta chizadi), `onecCreateList`; `key` maydoni formada yashirin. Savdo 1.1.0:
5 hujjat, 7 manba, `modules/onec_buh.tengo`. Jonli `Reliz_65.1` (ibsrv 18314) bilan summalar tiyinigacha mos;
ПКО/РКО/qaytarishlar bazada yo'q - `$metadata` bo'yicha yozildi, jonli sinalmagan. AGENTS.md 30.
Keyingi: 5-bosqich (1C kengaytmasi - faqat OData yetmasa), 6-bosqich (yo'riqnoma). Hali yo'q: bir nechta 1C hujjatini
bitta hujjatga birlashtirish, hujjat tahrirlashda (PUT) `onec_create`.


## Sonlar ko'rinishi ("590 000") va uni sozlash QURILDI (2026-12-07)

Ibrohim: standart "590 000" (minglar bo'sh joy, nol kasr yo'q), formatni o'zgartirish mumkin bo'lsin. Savolsiz
standartlar tanlandi: nol kasr standart yashiriladi (faqat kasr butunlay nol bo'lsa; "12,50" o'zgarmaydi), minglar
va kasr belgisi berilmasa - til namunasi (`fmt.group`, `fmt.decimal`). Uch daraja - rang sxemasi kabi:
`app.yaml ui: {number_group, number_decimal, number_zeros}` (`metadata/appui.go`, bir xil belgi - xato) ->
administrator `settings/shared/ui/number` -> foydalanuvchi `settings/user/ui/number` ({group, decimal, zeros}).
UI: `numFmt()` (joriy belgi), `fmtDec` (yagona ko'rsatish formatlovchisi), `normNum` (kiritilgan matn -> xom:
bo'sh joy/apostrof olinadi, ajratgich nuqta/vergul kasr belgisi bor bo'lsa yoki takrorlansa olinadi, vergul ->
nuqta), `wireNumInput` (decimal maydon fokussiz formatlangan, fokusda ajratgichsiz to'liq kasr bilan;
o'qish doim `normNum` orqali - `get`, `rawValueOf`, jami qatori). "Внешний вид -> Числа" jonli namuna bilan.
0.63.2 da aniqlaştirildi: "Ekrandagi son va xom son ajratildi" bölimi.
int maydonlar formatlanmaydi (kod/yil). Faqat ko'rsatish: baza, API, CSV/Excel eksport o'zgarmaydi.
Brauzerda: standart va en-uslub, "1,234.5" kiritish -> 1234.50, dialog saqlangach jadval darhol yangilanadi.

## 1C bilan ulanish 5-bosqich: hujjatlarni ommaviy sinxronlash QURILDI (2026-12-07)

Ibrohim so'rovi (bank ko'chirmalari). Reja hujjatida yangi 5-bosqich qo'shildi, 1C kengaytmasi 6-, yo'riqnoma
7-bosqichga surildi (`docs/onec_bux_reja_2026-12-06.md`). `api/onec_docsync.go`: `POST /documents/{name}/onec-sync
{onec, object, from, to, defaults, dry_run, post}` - faqat `key` e'lon qilingan `based_on: onec` manbasi; 1C ro'yxati
(`Date ge/le datetime'...'`, `OrderBy "Date,Ref_Key"`, 5000 chegara), `onecImported` bo'yicha avval olinganlar
o'tkazib yuboriladi; har yangi hujjat: `cl.Get` -> `RunFill` (4-bosqich skripti) -> JSON round-trip
(`documentBodyFromRaw` - qo'lda saqlash bilan bir xil tekshiruv) -> `defaults` (bo'sh maydonga) -> `default_constant`
-> majburiy maydon tekshiruvi -> coerce -> `documentBeforeWrite` -> `onecPrepareCreate` + `inTx(writeAllTx +
CreateTx)` -> ixtiyoriy `postStored` (o'tkazish xatosi - `post_error`, hujjat qoralama). Topilmaganlar doim `auto`.
dry_run: umumiy resolver (element bir marta sanaladi), `onecPrepareCreate` birlashma bilan bir marta
(`elements_error`). Chegaralar: 500 hujjat/chaqiruv (`remaining`), `Server.onecBulk` mutex (ikkinchi haqiqiy
chaqiruv 409). Qator cheklovi bor foydalanuvchiga - 403; `post: true` uchun o'tkazish huquqi. Tarixga create/post
yoziladi, jonli hodisalar (catalog/document/posting). UI: `onecDocSyncButton`/`onecDocSyncDialog` (manba, davr,
1C'da yo'q maydonlar uchun `input()`, "Провести", natija havolalari), i18n `onec.dsync_*`. Testlar:
`api/onec_docsync_test.go` (ikkala backend; soxta 1C endi `Date ge/le` filtrini ham tushunadi). Jonli `Reliz_65.1`:
6 ta bank kirimi (5 kontragent yaratildi, 6 o'tkazildi), takrorda 0 yangi; brauzerda tasdiqlandi.
**Qilinmadi (qaror kerak):** ishlovda `documents.<Nom>.add(...)` - "ishlov faqat ma'lumotnomaga yozadi" (2026-10-02)
qarorini o'zgartiradi; jurnal sahifasida tugma (jurnal bir nechta hujjat turini birlashtiradi).

## Menyu uslubi va "Командный интерфейс" QURILDI (2026-12-07)

`ui.nav_style: sidebar | popover` (`metadata/appui.go` `AppNavStyles`, standart sidebar), `/metadata` `ui.nav_style`.
UI `buildNav`: popover rejimida chapda faqat bo'limlar, bosilganda `openNavPopover` - `section(s, true)` (bloklar
`flatBlock` - yig'ilmaydi, CSS `columns`); bitta panel, Esc/tashqariga/havola/hashchange yopadi; `render()` har safar
`buildNav` chaqiradi, shuning uchun sahifa manzili o'zgarmagan bo'lsa panel qayta ochiladi (jonli yangilanish
yopib qo'ymasin). Podsistema `hide_create: [Document.X]` (`SubsystemDef.HideCreate`, faqat bo'limdagi hujjat).
Konfigurator: podsistemada "Командный интерфейс" vkladkasi (`owCmdUI`) - umumiy obyekt endpoint'i orqali
(`objectPropKeys["subsystem"] = groups, important, hide_create`; guruh `cmdGroup` - name/synonyms/items tartibida,
sinonimlar bir qatorda `flowSynonyms`); "Общие" papkasi - `openCommonSettings` -> `GET/PUT /configurator/app-ui`
(`api/configurator_appui.go`; `kind: app` fayli qidiriladi, yo'q bo'lsa `app.yaml` yaratiladi, xatoda qaytariladi).
Foydalanuvchi darajasida menyu uslubini tanlash YO'Q (faqat konfiguratsiya). Testlar: `metadata/subsystem_nav_test.go`
(`TestSubsystem_HideCreate`), `metadata/appui_test.go`, `api/configurator_cmdui_test.go`; brauzerda tasdiqlandi.

## "Синхронизировать всё" - ulanish bo'yicha to'liq sinxronlash QURILDI (2026-12-07)

`api/onec_syncall.go`: `onecPlan(source)` (ma'lumotnomalar `onecOrder` bo'yicha, hujjat manbalari - `key`li
`based_on: onec`), `POST /onec/sources/{name}/sync-all` fon ishini boshlaydi (202, `job`; so'rov
`context.WithoutCancel` bilan klonlanadi - principal va audit foydalanuvchisi saqlanadi; `onecBulk` mutex),
holat xotirada (`onecJobStore`, oxirgi 10 ta), `GET /onec/sync-all/{job}`. Hujjatlar 5-bosqich yadrosi
`onecDocSync` orqali (500 lik chegara bo'lsa qayta aylanadi). `defaults` kaliti `Hujjat` yoki `Hujjat/Obyekt`.
Hisobotda o'tkazilmagan hujjatlar (`not_posted`, `post_errors`) alohida - jonli sinovda Savdo'da 6 sotuv
konfiguratsiya qoidasi bilan rad etildi (aylanmadan soliq rejimida QQS), avval bu "0 xato" bo'lib ko'rinardi.
Jonli `Reliz_65.1`: 5 ma'lumotnoma (39 element), 12 bank hujjati, 4 kirim, 9 sotuv bir bosishda.

## Ishlov hujjat yaratadi (`documents.X.add`) QURILDI (2026-12-07)

Ibrohim so'rovi: 2026-10-02 dagi "ishlov faqat ma'lumotnomaga yozadi" qarori shu qadar o'zgardi - ishlov
HUJJAT yaratadi va o'tkaza oladi, lekin registr harakati/provodka hamon faqat o'tkazish orqali (AGENTS.md 31).
`businesslogic.scriptDocuments` (HTTP servis bilan umumiy; `allowPost` faqat ishlovda), `add` id'ni oldindan
beradi (UUIDv7; `catalogs.add` ham), `document.CreateTxWithID`. `api/processors.go`: `coerceScriptDocuments`
(tranzaksiyadan oldin, HTTP servis bilan umumiy), bitta `inTx` (elementlar, yangilashlar, hujjatlar), so'ng
`post: true` lar `postStoredCtx` bilan bittadan; rad etilgani qoralama, `post_error` = `hookMessage` (reject
matni). `before_write` va obyekt huquqi chaqirilmaydi (sxema kodi ishonchli, AGENTS.md 23). Tarixga
create/post, jonli hodisalar. Testlar: `businesslogic/processor_documents_test.go`,
`api/processor_documents_test.go` (ikkala backend: o'tkazish, qoldiq yetmasa qoralama, hujjat yozuvi yiqilsa
element ham yozilmaydi); demo `OpeningStock`; brauzerda ishlov oynasi tekshirildi.

## O'zgarishlar tarixi - to'liq versiyalar (`history: true`) QURILDI (2026-12-07)

Platforma tahlilidan keyingi 1-band (Ibrohim tanlovi). AskUserQuestion: model - **to'liq versiyalar** (BSP
"Версионирование объектов"; farq o'qishda hisoblanadi), qamrov - **obyektda yoqiladi** (`history: true`,
pay-as-you-go). Asosiy qaror: tarix HTTP darajasida emas (avvalgi `irmoq_events` - `logged` o'ramchasi,
tranzaksiyadan tashqarida, faqat HTTP yo'llari), SAQLASH qatlamida: `Tx.BulkInsert/Update/DeleteWhere` o'zgargan
obyektni belgilaydi (`storage.HistoryDirty`, tabel qismi - `doc_id` bo'yicha), Commit'dan oldin shu tranzaksiyada
to'liq holat o'qiladi (`storage.VersionData`: kanonik JSON, `version`/`updated_at` va `doc_id` kirmaydi, ПВХ qayta
kanonik) va oxirgi versiyadan farq qilsa `sys_object_versions`ga yoziladi. `Engine.Insert/Update` tarixli
jadvalda tranzaksiya orqali. Jadval `BeginTx`da (tranzaksiyadan tashqarida, SQLite DDL qulfi sabab) bir marta
yaratiladi. `ConfigureTotals` history indeksini ham quradi. API `api/versions.go` (farqlar: sarlavha maydonlari,
qatorlar line_no bo'yicha), UI "История" oynasida "Версии объекта". transfer versiyalarni o'zgarishsiz ko'chiradi.
`irmoq_events` (kim nima qildi) o'zgarmadi. AGENTS.md 32. Demo `Items`, `Sale` - barcha demo testlari versiya
yozilishini ham sinaydi. **Hali yo'q:** versiyadan tiklash, ikki ixtiyoriy versiyani solishtirish UI'da,
saqlash muddati/tozalash, butunlay o'chirilgan obyektning so'nggi holati (savat), versiyalar bo'yicha hisobot.

## Korrespondensiya aylanmasi `Ledger.X.TurnoverDrCr` QURILDI (2026-12-07)

Platforma tahlilining 2-bandi (Ibrohim: "barcha bandlarni ketma-ket bajar"). `query/virtual.go` (`ledger_turnover_drcr`),
`storage/sqlgen/virtual.go` `vLedgerDrCr`: provodkalar [From, To] bo'yicha debet x kredit hisob (+ ixtiyoriy davr, subconto
turlari ikki tomonda `<Tur>_dt/_ct`) kesimida yig'iladi; jamlanma ishlatilmaydi (u korrespondensiyani saqlamaydi). Test:
`query/exec_ledger_drcr_test.go` (4 variant, `Turnover` bilan moslik). Avtoto'ldirish (`schema_info.go`, configurator
`qlVirtualColumns` ledger ustunlari tuzatildi), SI tavsifi, `docs/query_language.md`.

## Fon ishlovi (`background: true`) QURILDI (2026-12-07)

Platforma tahlilining 3-bandi. Qarorlar (savolsiz, eng kichik qaytariladigan variantlar): fon ishi = ishlovning
xossasi (yangi kind emas); ishlar XOTIRADA (`api/bgjobs.go`, `/api/v1/background`; `/api/v1/jobs` reglament ishlari
(B28) band bo'lgani uchun alohida yo'l) - jarayon qayta ishga tushsa holat yo'qoladi, natija esa bazada; skript
bekor qilinadigan kontekst bilan (`ProcessorContext.Ctx/Timeout/Progress`, `businesslogic.ErrCanceled`), natija
yozilishi boshlangach (`stage: write`) bekor qilish rad etiladi; bir vaqtda 4 ta ish; tugaganda egasiga jonli
"job" hodisasi. `timeout` faqat `background` bilan (oddiy ishlov 60 s). Konfigurator "Прочее" vkladkasi.
AGENTS.md 33. **Ehtiyot (shu ishda yuz berdi):** `api/jobs.go` allaqachon bor edi (reglament ishlari) - Write bilan
ustidan yozilib, git'dan tiklandi; yangi fayl yaratishdan oldin nomi bandligini tekshiring.
**Hali yo'q:** fon ishlarini diskda saqlash (qayta ishga tushganda davom ettirish), HTTP servis/hisobotni fonda bajarish,
"Фоновые задания" umumiy ro'yxat sahifasi UI'da (hozir ishlov sahifasida va xabarda).

## Forma mantig'i: `formula:` va `visible_when/required_when/readonly_when` QURILDI (2026-12-07)

Platforma tahlilining 4-bandi. Qarorlar (savolsiz): hisoblash ifodasi uchun Tengo EMAS, alohida kichik `formula/`
paketi (faqat arifmetika, aniq decimal) - `document` paketi Tengo'ni import qilmaydi va formula Link bosqichida
tekshiriladi (havola - shu guruhning OLDIN e'lon qilingan son maydoni, sarlavhada `sum(qism.ustun)`; sikl yo'q).
Qiymat SERVERDA har yozuvda (create/update/CreateTx, demak forma, REST, ishlov, HTTP servis, 1C sinxronlash) -
`document/fieldlogic.go`. Shartlar deklarativ (`choice_filter` kabi), faqat hujjat sarlavhasi va ma'lumotnoma
rekvizitlarida (tabel ustunlarida hozircha yo'q - yuklashda aniq xato); `required_when` serverda, qolgani UI.
Boshqa obyektlarda bu kalitlar - sxema xatosi. AGENTS.md 34.
**Ish jarayoni (2026-12-07):** shu vaqtda boshqa agent asosiy papkada `businesslogic/helpers.go` va 5 ta faylda
yakunlanmagan ish olib borgani (yig'ish buzilgan) sabab 4-band `../irmoqdev-f4` worktree'da (`f4` shoxcha) qilindi.
**Hali yo'q:** tabel ustunlarida shartlar, ma'lumotnoma maydonlarida formula, ifodada matn/sana funksiyalari,
shartli formatlash (rang) forma maydonlarida.

## Kelishuv (`approval:`) QURILDI (2026-12-07)

Platforma tahlilining 5-bandi. Qarorlar (savolsiz): kelishuv - hujjatning xossasi (yangi kind emas, `state_route`dan
alohida: bosqich `state`ni o'zgartirmaydi); holat `irmoq_settings` (`approval/<Hujjat>/<id>` -> JSON) - sxema DDL'i va
saqlash formati o'zgarmaydi; tarix `irmoq_events` (`approval_submit/approve/reject/reset`). Qadamlar ketma-ket,
`when` (shartlar, endi `gt/gte/lt/lte` ham) yuborishda baholanadi. `require_for_post` - `approvalGate` forma/REST
va tashqi sinxronlash o'tkazishida. Tahrir: `approvalSnapshot` (sarlavha + qatorlar, version/updated_at'siz) farq
qilsa bekor - brauzer sinovida "Сохранить и провести" o'zgarishsiz saqlab kelishuvni o'chirib qo'ygani topilib tuzatildi.
Jonli "approval" hodisasi (joriy qadam roliga / yuboruvchiga). UI: formada karta, `#/approvals`. AGENTS.md 35.
Yon tuzatish: bosqich panelida marshrut bo'lmaganda "null" yozuvi chiqardi.
**Hali yo'q:** parallel qadamlar (bir nechtasidan biri/hammasi), muddat va eslatma, qadamni boshqa foydalanuvchiga
topshirish, kelishuv tarixini davralar bo'yicha saqlash (hozir faqat oxirgi davra + irmoq_events), ishlov skriptidan
`documents.X.add(..., post: true)` kelishuvni chetlab o'tmaydi (o'tkazish rad etiladi - qoralama qoladi).

## Ma'lumot almashuvi: `kind: exchange_plan` QURILDI (2026-12-07)

Platforma tahlilining 6-bandi (filiallar va mobil qurilmalar). Qarorlar (savolsiz, eng kichik qaytariladigan):
- O'zgarishlarni qayd qilish SAQLASH qatlamida, `history: true` bilan bir mexanizm (HistorySpec `Versioned`/`Exchange`
  bayroqlari, Commit oldidan `logChange`): har qanday yozish yo'li qamraladi, tranzaksiya bekor bo'lsa yozuv yo'q.
  `irmoq_changes` (seq o'suvchi, origin) kerak bo'lganda yaratiladi - sxema DDL'i va saqlash formati o'zgarmaydi.
  PostgreSQL'da yozuvchilar `pg_advisory_xact_lock` bilan Commit'gacha ketma-ketlashtiriladi (aks holda kechroq
  Commit qilingan kichik seq eksport chegarasidan keyin paydo bo'lib, tugunga yetmasdi).
- Tugunlar, shu baza kodi, raqam prefiksi - `irmoq_settings`; parol qaytarilmaydi (`${env:NOM}` ham).
- Xabar: obyektning joriy to'liq holati (1C kabi), registrlar yo'q - qabul qiluvchida hujjat qayta o'tkaziladi
  (o'tkazilgan bo'lsa avval bekor; bekor qilib bo'lmasa shu hujjat o'tkazib yuboriladi va xato ro'yxatida).
  Tasdiq: `received` = qabul qiluvchi olgan seq; tasdiqlanmagani qayta yuboriladi; eski xabar (`upto` kichik)
  qo'llanmaydi; mazmuni bir xil obyekt qo'llanmaydi (to'liq xabar qaytib kelganda - brauzer sinovida topildi,
  PostgreSQL vaqtni mikrosekundgacha yaxlitlagani uchun eksportda vaqt mikrosekundgacha). Yangi tugunga birinchi
  yuborish to'liq. Konfiguratsiya versiyasi farq qilsa xabar rad etiladi. Ma'lumotnomalar FK tartibida (boshqasiga
  havola qilgani keyin, ota element oldin).
- Raqamlar: `numbering.base_prefix: true` - raqamga baza prefiksi (1C "префикс ИБ"); `number` ustuni kengligiga
  4 belgi qo'shiladi (sxema versiyasi o'zgaradi). Prefiks kontekst orqali (`metadata.WithBasePrefix`, API
  middleware va reglament ishlari).
- Kelishuvli hujjat almashuvdan kelganda qabul qiluvchida kelishuv talab qilinmaydi (manbada kelishilgan).
AGENTS.md 36. Testlar: `api/exchange_test.go` (SQLite<->SQLite va SQLite<->PostgreSQL), `storage/sqlite/changes_test.go`;
brauzerda ikki baza bilan sinxronlash tasdiqlandi.
**Hali yo'q:** registr/ma'lumot registri rejada; butunlay o'chirishni (savatdan) uzatish; ziddiyatni hal qilish
(hozir oxirgi yozgan yutadi); boshqa bazada foydalanuvchi admin bo'lishi kerak (alohida `exchange` ruxsati yo'q);
SQLite -> PostgreSQL ko'chirishda jurnal ko'chmaydi (jurnal qayta boshlanganini aniqlaydi va to'liq yuborishni so'raydi);
filtrlangan almashuv (masalan faqat bitta omborning hujjatlari); Konfigurator daraxtida exchange_plan; avtomatik
(reglament) sinxronlash; mobil ilovaning o'zi (API tayyor).

## Özidan yangilaş (B74 / B50e) va zaxirani tekşiriş, S3 (B77) - IRMOQ 0.25.0 (2026-12-07)

Qarorlar (savolsiz, eng kiçik qaytariladigan): yangi fayl faqat ed25519 imzoli tavsif bilan (`internal/selfupdate`,
`<fayl>.update.json`: mahsulot, versiya, platforma, hajm, SHA-256; `url` va imzo imzolanmaydi); işonçli kalitlar -
`selfupdate.PlatformKeys` (platforma kaliti, belgisi 21ac6c4d6850) + `app.yaml update.public_keys`. Maxfiy kalit
repozitoriydan taşqarida (`E:\IRMOQ\keys`, `IRMOQ_SIGN_KEY`); yöqolsa, örnatilgan dasturlar yangi kalit
bilan imzolangan relizni qabul qilmaydi (faylni qölda almaştiriş kerak) - kalit zaxirasi şart. Almaştiriş: ishlayotgan
exe `.old` ga, yangisi örniga; eski nusxa `IRMOQ_UPDATE_WATCH` bilan nazoratçi bölib işga tuşadi, yangisini kutadi
(`/healthz`, 90 s), javob bölmasa yangisini `.failed` ga surib eskisini qaytaradi. Windows xizmati rejimida va
`irmoq run` da özidan yangilaş öçiq (Launcher yoki oflayn). Qadoqlangan dastur uçun `app.yaml update.product` şart
(Savdo 1.2.0 da `savdo`). Zaxira: har avtomatik nusxadan keyin `sqlite.VerifyRestore` (vaqtinçalik papkaga tiklab
oçiş, integrity, har jadval, foreign_key_check, CheckTotals); faqat ötgan nusxa S3 ga (`internal/s3put`, SigV4,
bitta PUT <= 5 GB, SDK yöq). S3 sozlamasi `irmoq_settings.backup_s3`, maxfiy kalit API'da qaytmaydi.
Hali yöq: kanallar (stable/build) alohida, multipart S3 yuklaş (5 GB dan katta), S3 dan tiklaş, PostgreSQL
nusxasini haqiqiy tiklab tekşiriş (hozir `pg_restore --list`), yangilanişlar serveri (kanal JSON'i qölda joylanadi).

## Konfigurasiya testlari (B78) va qöllanma (B80) QURILDI (2026-12-07)

`irmoq test` (`internal/conftest`, `cmd/irmoq/test.go`): har `tests/*.tengo` yangi vaqtinçalik SQLite bazada
(GenerateDDL, seed, ConfigureTotals), jarayon içidagi `api.Server` + `httptest`; yordamçilar HAQIQIY HTTP APIʼni
çaqiradi (rol va RLS foydalanuvçidagidek). Yordamçi xatosi Tengo `error` (test töxtamaydi, `assert.fails`).
`assert.equal` decimal sifatida soliştiradi. `businesslogic.NewScript` - skript globallari (decimal va h.k.)
uçun eksport. Testlar sxema versiyasiga kirmaydi, `irmoq pack` ularni olmaydi. Qöllanma: `metadata/help.go`
(`reg.Help`, `HelpWarnings` - xato emas, ogohlantiriş), `api/help.go` (`/api/v1/help`, obyekt yordami ruxsat
böyiça, umumiy qöllanma oçiq), `api/configurator_help.go`; Konfigurator "▶" faqat yordam özgarganda ham
reyestrni almaştiradi (`help_only`). UI: "?" (`attachHelp`), `#/help`, Markdown `mdNodes` (innerHTML yöq).
Hujjat: `docs/config_tests.md`; AGENTS.md 45/46. Hali yöq: testlarni PostgreSQL bazada işlatiş, test qamrovi
hisoboti, Konfiguratordan testlarni işga tuşiriş, yordam matnida rasm.

## Ixçam köriniş, jurnal formasi, işlovda fayl va natija jadvali (2026-12-08)

Ibrohim `bank.html` prototipini (1C "Такси", "Банковские выписки") körsatib, IRMOQ'da şunday köriniş mumkinmi deb
söradi. Tahlilda ajratildi: platforma işi - ixçam köriniş, jurnal formasi va umumiy vositalar; bank köçirmasini
yuklaş ekranining özi - konfiguratsiya işi (Savdo/Bulut, işlov sifatida). Ibrohim platformaga oid uç bandni tanladi.

- **Ziçlik** `ui.density: normal | compact` (`metadata/appui.go`), uç qatlam (sxema -> administrator -> foydalanuvçi,
  `settings/*/ui/density`), "Внешний вид -> Плотность" jonli köriş bilan, Konfigurator "Общие". CSS faqat ölçam va
  oraliqlarni özgartiradi (`html[data-density=compact]`, `style.css` oxiri), ranglar - rang sxemasidan.
- **Jurnal** (`metadata/journal.go`): `commands: [Processor.X | Report.Y]` (Link'da tekşiriladi), `date_only`. UI:
  har hujjat turi uçun "+ <hujjat>" tugmasi (yoziş huquqi bilan; 5 tadan köp bölsa röyxat), filtr `change` hodisasi
  bilan darhol qöllanadi (havola maydonining qidiruv matni hisobga olinmaydi), filtrlangan umumiy ustun yaşiriladi,
  holat - `statusIcon`, matn ustunlari 260px da kesiladi.
- **Işlovda fayl** `type: file` - faqat işlov parametri: `parseProcessor` uni string + `Format: file` qiladi
  (`typeByName`da yöq, boşqa obyektlarda "noma'lum tur"). Mijoz `{name, data: base64}` yuboradi (8 MB), skript
  `{name, size, text, encoding, bytes}` oladi; `text` - `internal/textenc.Auto` (UTF-8 BOM, aks holda Windows-1251;
  bankimport ham şu paketni işlatadi).
- **Natija jadvali** `result:` (FieldDef röyxati, `background` bilan birga emas): global'lar `preview`, `result.add`,
  `selected` FAQAT `result:` e'lon qilingan işlovda qöşiladi (eski skriptlarning `result` özgaruvçisi buzilmaydi).
  API `mode: "preview"` - hech narsa yozilmaydi; `selected: [kalit]` - bajariş; natija jadvali bor işlovni
  belgilaşsiz (reglament işi) bajarib bölmaydi. AGENTS.md 47-qoida.
- Demo: `processors/import_counterparties.yaml`. Testlar: `metadata/appui_test.go`, `journal_test.go`
  `TestLoad_JournalCommands`, `processor_result_test.go`, `businesslogic/processor_result_test.go`,
  `internal/textenc`, `api/processor_result_test.go` (SQLite + Postgres, Windows-1251 fayl). Brauzerda tekşirildi.
- **Ataylab qilinmagan:** bank köçirmasi ekranining özi (konfiguratsiyada), `internal/bankimport` va
  `/api/v1/import/bank-statement` hamon yadroda (Ibrohim qarori kutilmoqda: konfiguratsiyaga köçiriş yoki qoldiriş),
  natija jadvalini fon işida bajariş, faylni ikkinçi marta yuborişsiz bajariş (hozir "Выполнить" faylni qayta yuboradi).

## UI: "Daftar" sxemasi va hujjat kartoçkasi paneli - А + Б variantlar (2026-12-08)

Ibrohim 6 ta manbani (Habr "16 qoida", Tilda dizayn-tizim kursi, vc.ru EDO UX va II uçun dizayn-tizimlar, Storybook 11,
extract-taste) tahlil qildirib, 3 ta variant (А Daftar, Б Reestr + kartoçka, В Klaviatura va SI) maketini kördi va
"А va Б aralaşmasini IRMOQ'ga qöş" dedi. Qarorlar (savolsiz, standart sifatida): `ui.theme` standarti `daftar`,
`ui.form_actions` standarti `panel` - administrator yoki foydalanuvçi "Внешний вид"da avvalgisini (Индиго, pastda)
tanlay oladi, aniq tanlov qilganlarga taʼsir qilmaydi.
- `daftar`: `style.css` oxiri - tokenlar (radius 4px, soya yöq, `--row-sel` sariq, yorugʼ yuqori panel), qorongʼi
  variant; tanlangan qator va menyu bandi sariq.
- Kartoçka paneli (`documentForm`, `panel` rejimi): `aside.doc-aside` - holat, bosqiç (`stageEl`), kelişuv
  (`approvalEl`), amallar (`actions` massivi, vertikal), `docAsideHistory` (söngi 3 voqea + "Вся история").
  Tor ekranda (<1100px) panel tepada. Boşqa rejimlar (bottom/top/both) avvalgidek.
- Röyxat: `docRowMenu` (`rowMenu` - bitta menyu, Esc, tashqariga bosiş, aylantiriş yopadi, ↑↓), `table()` `onContext`
  va ustun `cls`; "⋯" ustuni `row-act` (öngda sticky). Amallar `doc.can_write` böyiça, server baribir tekşiradi.
- `statusBadge` belgi bilan, `.doc-locked` - ötkazilgan/belgilangan hujjat maydonlari matn körinişida.
- Ataylab qilinmagan: Б'dagi qoralama uçun alohida "Просмотр/Редактирование" rejimi (1C odati - qoralama darhol
  tahrirlanadi; ötkazilgan hujjat allaqaçon faqat öqiş), filtrning ikkinçi darajasi (ustun filtrlari), uzun matnni
  qatorda oçiş, В varianti (buyruqlar oynasi, master-detail, SI paneli) - keyingi bosqiç.


## IRMOQ 0.29 "SI va Telegram" (2026-12-08, avtonom ish; reliz 0.29.0 Ibrohim tasdiqlagaç)

Manba: `docs/bulut_aqlli_dastur.html` 17.1 (Bulut uçun buyurtmalar 14, 3, 15, 1, 2). Ibrohim "avval fundament, keyin
dastur" dedi va uxlab qoldi; reja va holat: `~/.claude/plans/irmoqdev/029/plan.md`. Ibrohim uyğongaç "reliz qil"
dedi - 0.29.0 çiqarildi (moslik namunasi `savdo-1.3.0-irmoq-0.29.0.db`). Haqiqiy Gemini va Telegram bilan hali
sinalmagan (kalit/token yöq edi, soxta serverlar bilan). Push: git-credential-manager kiriş oynasini kutadi -
avtonom rejimda ötmaydi, `git push origin HEAD:main` ni Ibrohim qiladi.

- **14 http_endpoints** (`metadata/httpendpoint.go`, `api/httpendpoints.go`): nom app.yaml da, manzil/kalit sozlamada,
  `http.call(nom, method, path[, body[, headers]])`; outbox bilan umumiy `decodeEndpointConfig`, UI `endpointCard`.
- **3 ai_tool + amallar** (`api/ai_actions.go`, `api/internal_call.go`): read - SI bajaradi (yozsa rad), write va
  `create_draft` - amal `irmoq_settings ai_action/<id>` (24 soat); tasdiq `internalCall` (qisqa ichki sessiya,
  odatdagi marşrut). Amalni faqat tayyorlatgan foydalanuvçi tasdiqlaydi (admin ham emas). `aiRunChat` - veb va
  Telegram uçun umumiy.
- **15 skriptda SI** (`businesslogic/ai.go`, `api/ai_script.go`): `ai.ask`, `ai.extract` - asbobsiz sörov, javob sxema
  böyiça (`parseAIExtract`), notöğri bölsa bir marta qayta.
- **Gemini** (`internal/llm/gemini.go`): o'z protokoli, `parametersJsonSchema`, model qismlari (thoughtSignature)
  özgarişsiz qaytariladi; `llm.Attachment` (rasm/PDF/ovoz). HAQIQIY Gemini bilan SINALMAGAN (kalit yöq) - faqat soxta
  server; `parametersJsonSchema` va ovoz uçun inlineData haqiqiy API'da tekşirilişi kerak.
- **1 Telegram** (`metadata/telegram.go`, `businesslogic/telegram.go`, `api/telegram.go`, `api/telegram_api.go`):
  long polling, `/start <kod>`, assistant (foydalanuvçi nomidan SI, `ai:<id>:confirm` tugmalari, `/new`) yoki
  handler işlov (`message`, `reply`), `telegram.send`, `notify: true`, yuboriş outbox orqali (`telegram:<bot>`).
  Ovoz -> matn `tgTranscribe` (sozlangan SI, Gemini tavsiya). `IRMOQ_TELEGRAM_API` - öz Bot API serveri/sinov.
  Haqiqiy bot bilan SINALMAGAN (token yöq) - soxta Bot API serveri bilan test va brauzer.
- Qoidalar: AGENTS.md 48-50; PATTERNS.md 3 qator.
- **Hali yöq:** Telegram'da ommaviy yuboriş (buyurtma 4: segment, tezlik, statistika - hozir telegram.send sikl
  bilan va outbox), posting skriptida telegram.send (faqat işlovlarda), SI so'rovlari kunlik çegarasi, webhook rejimi.

## IRMOQ 0.30 "Mijoz va analiz" va BI-0..BI-3 (2026-12-08, reliz 0.30.0 - moslik namunasi `savdo-1.3.0-irmoq-0.30.0.db`)

Reja: `~/.claude/plans/irmoqdev/030/plan.md`, BI-0: `.../030/bi0.md`. Buyurtmalar 4-9 qurildi (ommaviy yuboriş,
`print.pdf`, KPI/trend, dashbord davri va drill, ko'p qatorli diagramma, oyna funksiyalari), Ibrohimning 1C
"Информационный центр" skrinşoti böyiça trend vidjeti, yönaliş rangi, `area`. 1C:Analitika va Power BI tahlili:
`docs/irmoq_dashboard_konstruktor.html` (11-bölim: asos "har qanday dashbord" uçun qaysi qarorlarga tayanadi).
Ibrohim qarorlari (takliflar qabul): `bi_author` roli, objektlar bazada + naşr, 1C - nusxa, birinçi BI-0.

- **BI-0** (`docs/bi.md`, AGENTS.md 51): `kind: dataset` (metadata/dataset.go; ustunlar ReportQueryFields hook,
  ko'rsatkiçlar DatasetCheck hook - bi.init), `bi` paketi: spetsifikatsiya -> so'rov tili matni
  (`SELECT dims, measures FROM (<dataset>) AS ds WHERE ... GROUP BY`), SHARE/RUNNING - AST'da oyna funksiyasiga,
  PREV_* / YTD - surilgan davr bilan alohida so'rov va kalit böyiça birlaştiriş, hosila - formula paketi.
  `query.ParseExpr/FormatExpr/ContainsAgg` - ifoda API. Vidjet `dataset:` (kpi, trend bitta so'rov, chart, table).
- **BI-1** (`docs/bi.md`): nusxa `bi_<nom>` (storage.SnapshotStore.ReplaceSnapshot), manbalar onec/http/excel/script
  (api/bi_refresh.go, `dataset.put`), `lookup: onec`, holat `bi_snapshot/<nom>` (ustunlar imzosi), refresh cron
  (tickJobs), `Dataset.X` so'rov tilida (query/relations.go; jonli - içki so'rov, çuqurlik 4), `row_access.datasets`
  (fail-closed), "Наборы данных" sahifasi. Dataset maydonlarida xizmat ustuni nomlari ruxsat (parseFieldsOpt).
- **BI-2** (`docs/bi.md`): `kind: chart` (metadata/chart.go, papka `bi_charts/` - `charts/` hisoblar rejasi band;
  `ParseChartSpec` - preview), dashbord vidjeti `{chart: Nom}` (view "bichart"), api/bi_charts.go (data, drill `path`
  - sana bo'lagi oraliqqa `bucketRange`, sana darajasida xronologik; progress/gauge `value/target/percent`; kpi -
  `datasetKPI` dashbord bilan umumiy). /metadata kaliti `bi_charts` ("charts" - hisoblar rejasi). UI çizuvçilar:
  biChartWidget, pie (to'liq) / donut, combo yozuvlari, jadval data bars, progress, gauge, funnel, treemap.
  Brauzer QA: SVG ichidagi elementni patchright `click` kutib qoladi - `dispatchEvent("click")` işlating.
- **BI-3** (`docs/bi.md`, AGENTS 51): bazadagi obyektlar `irmoq_settings` `bi_object/<kind>/<nom>` (api/bi_objects.go:
  egasi, shared, versiya; ParseChartSpec / metadata.ParseDashboardSpec - sxemadagi tekşiruv), katalog, naşr (YAML +
  `reloadSchema` - configurator_reload.go'dan ajratildi; xatoda fayllar qaytariladi), `system: [bi_author]`, dashbord
  `filters` (slayser) va `layout` (12 ustun), `folder` (metadata/dashboard_bi3.go), `filter=ölçov=qiymat` (paramFilters),
  `/bi/datasets/{n}/values`. UI: #/bi katalog, #/bi/chart/<n> (preview), #/bi/dash-edit/<n> (suriş, ölçam, gravitatsiya),
  #/bi/dash/<n>, slayserlar va cross-filter (state.dashSel). Bazadagi dashbordda faqat chart vidjetlari.
  QA: label böyiça qator tanlaşda `hasText` kiçik-katta harfni farqlamaydi (izohdagi so'zga ilinadi) - `getByText(exact)`.
- Hali yöq: relations (dataset'lar orasida), inkremental yangilaş, Konfigurator daraxtida dataset/chart, vidjet
  sarlavhasini muharrirda özgartiriş, BI-4 (PDF/PNG, obuna, SI create_chart).

## BulutFin v10 - IRMOQ 0.30 da (2026-12-08)

Ibrohim: "bulut yangi versiya yangi irmoqda yasab ber" va tavsif HTML. `configs/bulut_v10` = asosiy daraxtdagi
`configs/bulut_v9` (boşqa agent işi, commit qilinmagan) nusxasi + 0.30 BI: dataset'lar Finance (PnL, CASE bilan ruscha
modda nomlari), Mrr (Subscriptions.SliceLast), ClientDebts, CashNow; `bi_charts/` 14 diagramma; dashbordlar FinanceBI
(davr, "modda" slayseri, to'r) va SubscriptionsBI (davrsiz - dataset'larda date_field yo'q; server/mijoz slayseri,
cross-filter); ClientABC hisoboti (oyna funksiyalari; içki so'rovda havola turi yo'qoladi - mijoz nomi `.title`);
Director - `datasets: read`, `bi_author`. `irmoq test -schema configs/bulut_v10` - 34 tekşiruv. Tavsif:
`docs/bulut_v10.html` (rasmlar base64, SVG sxemalar; skrinşotlar namunaviy maʼlumot bilan, seed skripti scratchpad'da edi).
Ma'lum: eski Home dashbordidagi "Структура расходов" modda kodlarini körsatadi (v9 hisoboti).

## Forma muharriri 2 (0.31, 2026-12-08, reliz 0.31.0 - moslik namunasi `savdo-1.3.0-irmoq-0.31.0.db`)

Ibrohim: "1C dagi kabi forma oçib özgartirish" + "SI yasagan formani dasturçi özgartira olsin". Reja:
`~/.claude/plans/irmoqdev/031/form2.md`. `form.layout` daraxti (metadata/formlayout.go; YAML kaliti turini bildiradi:
group|pages|page|field|section|label), /metadata `form.layout` ({kind, name, ...}), runtime `formTreeEl`
(app.js; data-fpath), jonli köriniş `#/formpreview/<kind>/<nom>` (iframe, postMessage: irmoq-form, irmoq-form-select,
irmoq-form-pick, irmoq-form-ready; metaOf formOverride faqat body.form-preview'da), Konfigurator `openFormDesigner`
(configurator.js oxiri, `ft`; iframe DOM'da köçirilmaydi - aks holda qayta yuklanadi), PUT .../form {layout} -
formItemPayload.MarshalYAML (tur kaliti birinçi, oddiy element flow-uslubda). Eski dizayner `openFormDesignerOld`
(işlatilmaydi). Röyxat formasi `list_form` (metadata/listform.go; app.js listColSettings - foydalanuvçi sozlamasi
bo'lmasa, form-preview'da doim) va jurnal formasi (objectPropKeys["journal"], metadata.ParseJournalSpec, journalJSON,
configurator.js `lf`/`jd`; iframe röyxati ustunlarni `irmoq-list-cols` bilan yuboradi; metaOf override - `patch`).
Buyruqlar paneli `command_panel: {order, hidden, more}` (metadata/cmdpanel.go; kalitlar save, post, unpost, mark, copy,
attachments, history, list, cmd:X, print:X, based_on:X; app.js `cmdTag`/`applyCmdPanel` render oxirida, tugmalar `data-cmd`;
configurator.js `cp`, to'liq röyxat `cpKnown` - metadata'dan). Ehtiyot: applyCmdPanel çaqirilganda view hali sahifada
emas - `isConnected` emas, `parentNode` bilan tekşiriladi. Faqat taqdimot, ruxsatni özgartirmaydi.
Jurnal ham (0.32.0 reliz, moslik namunasi `savdo-1.3.0-irmoq-0.32.0.db`): `create:<hujjat>|create|processor:X|report:X` (metadata/cmdpanel.go linkJournalPanel,
configurator.js jdPanelKeys/jdPanelEl); jurnal standart tartibi - avval yaratiş.
Tugma matni `command_panel.titles` (0.33.0 reliz, moslik namunasi `savdo-1.3.0-irmoq-0.33.0.db`): kalit -> sinonim (til -> en -> birinçisi), applyCmdPanel
textContent ni almaştiradi; Konfiguratorda `panelTitleRow` (✎, 4 til).
Hali yo'q: jurnal `summary` muharriri (YAML), rasm/bo'ş joy dekoratsiyalari, forma
rekvizitlari, SI'ning formani qisman özgartirişi (bütun formani qayta yozmasligi kerak).

## SI uçun dastur yasaş: new-app.cmd / build-app.cmd (2026-12-09)

Ibrohim: opencode (deepseek flash, claude haiku) "irmoqdev asosida hisob-kitob dasturi yasa" deganda yiğa olmadi - Go yo'q,
C++ kerak deb qoldi yoki dastur ~90 MB çiqdi. Sabablar: (1) `docs/qollanma_yangi_dastur.md` Go va `irmoq-build -gui` ni
körsatardi (CGO + gcc); (2) `irmoq-build` `-s -w`siz yiğardi (~90 MB); (3) GitHub'da faqat v0.23.0 reliz bor edi (qölda).
Yeçim: `new-app.cmd` / `build-app.cmd` (scripts/new-app.ps1, build-app.ps1, irmoq-platform.ps1 - ASCII, PowerShell 5.1),
platforma `releases/latest/download/irmoq-windows-amd64.zip` dan (yo'q bo'lsa versiyali nom), reliz `min_platform`dan eski
bo'lsa va Go bor bo'lsa - manbadan `-trimpath -ldflags "-s -w"` (gcc bo'lsa irmoq-gui ham); keş `.irmoq\platform`,
`.irmoq\platform-src` (repo version.go bilan bir xil bo'lsa qayta işlatiladi). Şablon - `configs/savdo`; app.yaml da sarlavha,
`version: "1.0.0"`, `update.product` = nom kiçik harf, `ui: nav_style: popover`. Yöriqnoma `docs/BUILD_APP.md` (inglizça),
AGENTS.md/CLAUDE.md/README boşida körsatma. `irmoq check` (cmd/irmoq/check.go). `.github/workflows/release.yml` - teg
yuborilganda reliz (imzo - IRMOQ_SIGN_KEY_B64 siri). Menyu standarti `popover` (metadata/appui.go).
Hali yo'q: Linux/macOS'da yiğiş (irmoq.exe faqat Windows), shablonlar tanlovi (hozir savdo; bulut_v10 ham işlaydi).

## Telegram botida mijoz özi bog'lanadi (register: contact), Savdo mijoz boti, irmoq langref (2026-12-09, reliz 0.34.0 - moslik namunasi `savdo-1.4.0-irmoq-0.34.0.db`)

Sabab: opencode (Haiku) HisobSofLuqma dasturida botni qila olmadi - bot tavsifi faqat Go izohida va AGENTS.md 50-qoidada
edi, BUILD_APP.md da yo'q; skript API faqat MCP orqali; boşqaruvsiz mijoz özi bog'lana olmasdi. Ibrohim A+B+C+D ni tanladi
(faqat Telegram) va BotFather/token qadamlarini dasturda va SI javobida körsatişni söradi.
- metadata/telegram.go `Register` ("contact", faqat Catalog link + Processor handler); api/telegram.go: tgContact (message.contact),
  `own` = contact.user_id == from.id; register botida bog'lanmagan /start -> handler (event "start"); BotMessage.CanLink/LinkTo,
  `telegram.link_chat(id)` (businesslogic/telegram.go, faqat CanLink), işlovdan keyin tgLinkSelf; reply `contact_button`
  (request_contact klaviatura) / `remove_keyboard` (tgPayloadMarkup). Testlar: businesslogic/telegram_contact_test.go,
  api/telegram_contact_test.go, api/savdo_clientbot_test.go.
- UI "Система -> Telegram": tg.howto (BotFather qadamlari, placeholder'lar bilan - uz-Cyrl'da lotin harfi taqiqlangan).
- businesslogic.LangRefText (MCP va `irmoq langref` umumiy), `irmoq.cmd` (scripts/irmoq.ps1).
- Savdo 1.4.0 (min_platform 0.34): telegram_bots clients + processors/client_bot.yaml; narx string(decimal) - "12000" (nolsiz).
Dastur öçiq bo'lsa: Telegram yangilanişlarni 24 soat saqlaydi, offset bazada (telegram_offset/) - qayta yoqilganda işlanadi;
24 soatdan eskisi yo'qoladi. Doim javob beriş uçun - doim yoqiq kompyuter yoki server + `service install`.

## Hisobot "Отбор" formasi: filter_form (2026-12-09, reliz 0.35.0 - moslik namunasi `savdo-1.4.0-irmoq-0.35.0.db`)

Ibrohim: filtrlar ketma-ket turib joy egallaydi, natija pastda qoladi. metadata/report.go `FilterForm` (columns 0..4,
order, hidden - faqat format/takror tekşiriladi; nomlar UI'da, noma'lumi e'tiborsiz), api/metadata.go reports[].filter_form,
api/configurator_report.go payload (round-trip). app.js reportView: filterRows (oraliq - `.filter-range`, label col 1,
grid-column 2/-1, `contain: inline-size` - ustun kengligiga ta'sir qilmasin; 1 ustunda contain yo'q), avtomatik 2 ustun
(>= 4 qator). configurator.js rdFilterFormBlock (filtrlar işlayotgan /metadata dan). Test: TestConfiguratorReport_FilterFormRoundTrip.

## Anonim foydalaniş statistikasi (2026-12-12, reliz 0.36.0 - moslik namunasi `savdo-1.4.1-irmoq-0.36.0.db`)

Ibrohim maqsadi: IRMOQ bepul, istagan odam (qöl bilan, skript bilan yoki SI model orqali) yuklab işlatadi - nechta
örnatiş, nechta loyiha, nechta dastur yiğilgani va qaysi sohalar uçun ekanini biliş; promptlar EMAS. Qarorlar
(AskUserQuestion'siz, Ibrohim aniq aytdi): **standart yoqiq, birinçi marta ogohlantiriş bilan**; Ibrohimning öz
kompyuter va noutbuki (SI va qöl bilan) **alohida**, qolganlar alohida, **umumiy jamlanma** ham körinsin.

- `internal/telemetry`: `install` (bir marta), `check`/`run` (loyiha uçun kuniga bir marta), `pack` (har safar).
  Sozlama `%AppData%\IRMOQ\telemetry.json` (install_id, disabled, tag, notice_shown, last_sent). Loyiha ID =
  sha256(install_id + papka yöli)[:16] - yöl yuborilmaydi. SI agent: `IRMOQ_AGENT` -> `AI_AGENT` (umumiy belgi,
  "_" gaça) -> agentlar özgaruvçilari (`CLAUDECODE`, `CURSOR_AGENT` ...); taxminiy. Öçiq: `irmoq telemetry off`,
  `IRMOQ_TELEMETRY=off`, `DO_NOT_TRACK=1`, CI, `go test`.
- Qadoqlangan mijoz dasturi hech narsa yubormaydi: `standalone` paketni import qilmaydi
  (`standalone/telemetry_guard_test.go`), packed rejim buyruqlargaça qaytadi.
- `app.yaml category:` (metadata, `^[a-z][a-z0-9_]{1,31}$`). Çiqarilgan mahsulotlar (savdo, korxona, hosting,
  bulut) app.yaml'iga ATAYLAB qöşilmadi (ularning öz reliz tartibi bor, eski platforma nomaʼlum kalitni rad etadi);
  `new-app.cmd` şablon nomidan qöyadi va `min_platform` ni 0.36 ga kötaradi.
- Server: Cloudflare Worker `irmoq-telemetry` + D1 `irmoq-telemetry` (`tools/telemetry`), Ibrohimning Cloudflare
  hisobida, manzil `https://irmoq-telemetry.ibrohim-x78.workers.dev` (workers.dev subdomeni hisob nomidan).
  IP saqlanmaydi, faqat `request.cf.country`. Sahifa: jami / boşqalar / `tag=owner`, SI va qöl bilan, sohalar,
  versiyalar, OT, davlatlar, GitHub yuklab olişlari (server GitHub API'dan 403 oladi - umumiy IP; sahifa sonni
  brauzerdan oladi, ixtiyoriy `GITHUB_TOKEN` sekreti).
- Ibrohimning bu kompyuteri `irmoq telemetry tag owner` bilan belgilandi (2026-12-12). Noutbukda ham şu buyruq
  bajarilişi kerak (yoki `IRMOQ_TELEMETRY_TAG=owner`).
- `SHOWCASE.md` + `.github/ISSUE_TEMPLATE/showcase.yml` + `irmoq-app` topigi - qaysi aniq loyihalarda
  işlatilganini faqat odamning özi aytadi.
- Cheklovlar: raqamlar pastki çegara (öçirilgan, internetsiz, fork); bir odam bir neçta install ID beriši mumkin;
  soxta xabarlarga qarşi himoya faqat format tekşiruvi.

## Hujjat formasi OneBase darajasiga (2026-12-12, reliz 0.37.0 - moslik namunasi `savdo-1.4.1-irmoq-0.37.0.db`)

Ibrohim OneBase'dagi "Реализация товаров" formasini körsatib "tört bandni bajar" dedi. Qilingani (faqat UI,
`api/ui/app.js`): (1) `dropMenu` - bosma shakl va "asosida kiritish" bittadan köp bo'lsa `<details class="cmd-more">`
röyxati (elementlar `data-cmd` bilan qoladi - buyruqlar paneli ularni ham yaşiradi/tartiblaydi), "Провести и
закрыть" (`postFlow(true)`); (2) `documentEffects` - harakatlar tepada belgilar bilan, bo'ş registr körsatilmaydi;
(3) `autoPick(sec)` - `pick:` yo'q bo'lsa birinçi maʼlumotnoma + miqdor ustuni (quantity/qty/miqdor/soni ...), narx
- maʼlumotnomada şu nomli decimal rekvizit bo'lsa, qoldiq - şu maʼlumotnomaga o'lçovi va miqdor nomli resursi bor
qoldiq registri; "Очистить"; Enter/Shift+Enter/↑↓; `colResizer` + `localStorage irmoq_colw:<hujjat>.<qism>`;
(4) `attachmentsSection` (oyna va bölim `attachmentsPanel` ni bölişadi). SlickGrid ATAYLAB olinmadi (tashqi
kutubxona; jadval oddiy kiritiş maydonlari bilan qoladi). Discussions GitHub sozlamasidan Ibrohim özi yoqadi.

## Bosh reja: qarorsiz qolgan bandlar yopildi (2026-12-12)

Ibrohim "bosh reja böyiça qayerga kelgan bo'lsang tahlil qilib bajar" dedi. `docs/irmoq_improvement_plan.md` da 10 ta
oçiq banddan qarorsiz 4 tasi: B83 (Linux/ARM - `irmoq-linux-amd64/arm64`, `install-linux.sh`, `internal/netfix`
Termux DNS/sertifikat, tunnel/proksi so'rovi oçiq rejimda rad etiladi - `viaProxy`), B75 (hisobotni fonda Excel -
`api/report_export.go`, "Мои выгрузки"), B73 (pochta - `outbox.email`, `api/outbox_mail.go`; webhook avvaldan
outbox), B84 (0.29 da qurilgan ekan - belgi tuzatildi). Qolganlari (B41/B46 litsenziya, B45 bulut, B49 NSFO,
B55 taşqi kontur, B56 Konfiguratordagi SI, B58 köp valyuta) - Ibrohim qarorini kutadi.

## Kassa: uç qatlam - yadro, packages/fiscal, packages/kassa (2026-12-12)

Ibrohim qarorlari: fiskalizatsiya IRMOQ'da yozilmaydi - bozordagi provayderlar (saraf.uz, Rahmat POS ...) API'si
orqali; kassa bepul Savdo'ga kiradi; sinov adapteri bilan boşlanadi; yadroda faqat 1-qatlam, 2-3 alohida paket;
hujjatlarda batafsil, SI va dasturçiga ogohlantiriş. Reja: `docs/kassa_plan.md`, qöllanma: `docs/kassa.md`,
`docs/packages.md`; AGENTS.md 53.

- Yadro K1 `post_external:` (`metadata/postexternal.go`, `businesslogic/external.go`, `api/external.go`): prepare
  (`request` yoki so'rovsiz `result`) / finish (`result`, `reject`, `unknown`); holat `irmoq_settings`
  `external/<Hujjat>/<id>` ("pending"); pending'da qayta yuborilmaydi (Saraf'da idempotentlik yöq); `reset`,
  `result` (admin); natijali hujjat lock (PUT, unpost, deletion-mark 409). client transport - faqat loopback.
- Yadro K2 `pos:` (`metadata/pos.go`, app.js `posView`): `#/pos/<Hujjat>`; birinçi tölov maydonidan qaytim ayriladi.
- Paketlar (`metadata/packages.go`): `app.yaml packages:`, ExpandLayers (paket papkalari eng pastki qatlam),
  qidiruv: IRMOQ_PACKAGES, yuqoriga `<papka>/packages/<nom>`, irmoq.exe yonida; LoadDir/LoadDirs özi kengaytiradi,
  pack/run FS ham; `kind: package` loader'da o'tkazib yuboriladi; contract (catalogs, information_registers, modules).
- Tengo: `error` kalit söz - `j["error"]`; neytral formatda `fail`. Modul global'larni körmaydi (query, decimal argument).
- Saraf Fiscal (docs.saraf.uz/fiscal, öqildi 2026-12-12): `POST 127.0.0.1:8350/api/v1/receipt`, tiyin, mingdan bir,
  `price` = qator summasi, refundInfo, Z - closeZreport; CORS bor. Rahmat API hujjati yöq (@rahmat_support).
- Savdo: `packages: [kassa]`, Items ikpu/package_code, konstanta retail_customer, `extensions/` (FIFO, foyda, QQS,
  inkassatsiya), `modules/kassa_app.tengo`. Reliz qilinmagan: Savdo 1.5.0, min_platform 0.39, packages min_platform.
- `irmoq check` `MASLAHAT:` (cmd/irmoq/retailhint.go). Brauzerda kassir ekrani tekşirildi (test provayder).

## Tizim menyusi qisqa qoladi; administrativ sahifalar "Настройки" bölimida (2026-12-16)

Qoida (AGENTS.md 54-qoida): yangi tizim sahifasi platformaning örnatilgan "Настройки" bölimidagi ustunlardan biriga
(`api/ui/app.js` `settingsColumns`) qöşiladi, HECH QACHON yuqoridagi "Система" menyusiga emas. U menyuda faqat şaxsiy
bandlar, yöriqnoma, körinish va til qoladi. Dastur (konfiguratsiya) "Система" menyusiga band qöşa olmaydi - öz
obyektlari öz bölimlarida (subsystems). Integratsiya bandlari faqat e'lon qilinganda, administrativlari faqat
administratorga körinadi.

Insident: 2026-12-16 foydalanuvçi GishtZavod'da "Тизим" menyusida 17 ta administrativ band körib, ular sozlamalarda
bölişini talab qildi. Bir vaqtda ikki shoxda (lokal 0.40.x - örnatilgan "Настройки" bölimi; GitHub 0.41.0 - "Tizim
sozlamalari" sahifasi) bir xil vazifa ikki marta qurilgan; birlaştirişda (8631636) "Настройки" qoldirildi, ikkinçisi
olib taşlandi. Saboq: yadro UI'sini özgartirişdan oldin `git fetch` va AGENTS.md qoidalarini tekşiring - parallel
sessiya şu muammoni allaqachon hal qilgan bölişi mumkin.


## 0.44.0 — hisobni ma'lumotnomada tanlash va oyni yopish (2026-12-16)

Foydalanuvchi savoli (GishtZavod): dasturda qo'shilgan hisobga provodka o'z-o'zidan tushmaydi va 9xxx hisoblar
yopilmaydi. Yechim platforma darajasida (1C BP "Счета учета номенклатуры" + "Закрытие месяца" tamoyili):
(1) Konfiguratorda qo'shilgan oldindan belgilangan hisob qayta yuklashda va ishga tushishda bazaga yoziladi
(faqat yetishmayotganlari, mavjudiga tegilmaydi); (2) `choice_filter: [{in_hierarchy: [...]}]` hisob maydonida;
(3) `query.account(...)` - element -> guruhlar -> standart, `in_hierarchy` tekshiruvi bilan; (4) `packages/period_close`.
Versiya 0.43 rejalangan edi, lekin GitHub'da boshqa shoxdan v0.43.0 chiqqan ekan (0.40.x dagi to'qnashuvning
takrori) - ish origin/main ustiga ko'chirilib 0.44.0 bo'ldi. **Saboq:** versiya raqamini olishdan OLDIN
`git fetch --tags` va `git ls-remote --tags origin` bilan tekshiring; `.irmoq/platform` keshidagi exe GitHub
relizidan yuklangan bo'lishi mumkin (o'sha raqam, boshqa mazmun). Tafsilot: CHANGELOG 0.44.0,
`packages/period_close/README.md`, `examples/period-close-mini`.

## IRMOQ 0.45.0 (2026-12-18): OneBase'dan uç imkoniyat

Ibrohim "onebase'dan örganiladigan işlar" röyxatidan 1-3 bandni tanladi (B87-B89, `docs/irmoq_improvement_plan.md`).
- `interactive_create: false` (hujjat) + rolda `create` amali: qölda yaratiş faqat şu huquq bilan, qolganlar - asosida
  (`api/create_from_base.go`; saqlaş tanasida `based_on: {source, source_id}` yoki `{onec, object}` tekşiriladi, 403
  `create_from_base`). Kod orqali yaratiş (işlov, HTTP servis, almaşuv, sinxronlaş) tekşirilmaydi - ataylab.
- `deadline_warn: 30 | 2h | 3d` (sana maydoni, `metadata/deadline.go`) - faqat interfeys, brauzer soati böyiça.
- `search_fields:` (`metadata/searchfields.go`, `api/search_fields.go`): hujjatda `qism.maydon` - `storage.OpChildContains`
  (`id IN (SELECT doc_id ...)`, ikkala baza); raqam doim qöşiladi; `[]` - qidiruv öçiq; kalitsiz - avvalgi tarkib.
Maʼlum: yaşirin maydon (`hidden_fields`) qidiruv maydoni sifatida e'lon qilinsa, qidiruv orqali uning mavjudligi
bilinadi (standart qidiruv ham şunday edi).
Insident: bu işlar avval lokal "0.44.0" deb reliz qilindi, GitHub'da esa v0.44.0 parallel sessiya tomonidan boşqa mazmun
bilan çiqarilgan edi. Reliz qilişdan oldin `git fetch` va `git ls-remote --tags origin` bilan versiya bandligini tekşiring.

## Kiruvçi poçta POP3/IMAP (2026-12-18, IRMOQ 0.46.0)

Ibrohim "OneBase'dan 4-band"ni tanladi. `internal/mailrecv` (protokol OneBase `mail_*.go` dan, MIT; ilovalar qöşildi;
kodirovka `golang.org/x/text/encoding/charmap` - htmlindex ataylab emas, Osiyo jadvallari dasturni kattalaştiradi),
`app.yaml mailboxes` (faqat nom), sozlama `mailbox.<nom>`, `#/mailboxes` ("Настройки -> Интеграции"), işlovda
`mail.receive`. Xatlar öçirilmaydi - "olingan" röyxatini skript yuritadi (AGENTS.md 55). Faqat işlovlarda (posting,
based_on, HTTP servisda yöq). `irmoq test` da quti sozlanmagan bo'lsa - aniq xato (sohta xatlar berilmaydi).
Haqiqiy poçta serveri (Gmail, Yandex, mail.uz) bilan SINALMAGAN - faqat sohta POP3/IMAP serverlar bilan.
Muhit: Windows 51110 portni band qiladi (Hyper-V çiqarib tashlangan portlar) - sinov serveriga 8095 kabi port oling.

## Röyxat va hisobotni отбор bilan oçiş (2026-12-18, IRMOQ 0.47.0)

Ibrohim "OneBase'dan 6-band"ni tanladi (uç qadam, har biri alohida commit). (1) Manzilda отбор: `#/<tur>/<obyekt>?maydon=qiymat`
(app.js `routeParts`/`routeQuery`/`routeFilter`, `ROUTE_RESERVED` - limit/order va h.k. отбор emas), tepada `fixedFilterBar`,
yorliq nomida ham; registr qoldig'iga faqat ölçovlar; hisobot parametrlari töldirilib darhol tuziladi. (2) `related:`
(`metadata/related.go`, maʼlumotnoma va hujjat): nişon `LinkKinds`, filtr kalitlari `LinkFilterKeys` bilan yuklaşda, `$id`/`$maydon`;
buyruqlar panelida `related:<nom>`; UI `relatedLinks` -> "Перейти" röyxati. (3) Skriptda `link.list/report/form`
(`businesslogic/links.go`, posting/HTTP servis/işlovda), işlovda `open_*` (köpi bilan 5, javobda `open`), `notify(kimga, matn,
havola)` (`ValidLink`: `#/` bilan, <= 2000 belgi). Havolali bildirişnoma toast emas, yopilguncha turadigan xabar qutisida
(`showUserMessages` {text, href}) - brauzer sinovida toast'ni işlovning "Готово" xabari darhol bosib ketgani topildi.
Havola faqat ötiş: oçilgan sahifa huquq va RLS'ni özi tekşiradi (AGENTS.md 56).

## Tekşiruv topilmalari böyiça tuzatişlar (2026-12-19)

Ötkaziş/bekor qiliş va migratsiya böyiça ikki mustaqil tekşiruv (hisobotlar: `_git_backup/reviews/posting_review_2026-12-19.md`,
`migration_review_2026-12-19.md` - jami 52 topilma) dan Ibrohim tanlagan 6 tasi tuzatildi; har biri avval yiqiladigan
test, keyin tuzatiş, alohida commit (c7611a8..7b9b9ca, ee1f5ca). IRMOQ 0.47.1 da çiqarildi.

1. `TableColumnDefs` (ikkala backend): jadval çeklovi qatori BIRINÇI SÖZ böyiça aniqlanadi (`isTableConstraintLine`) -
   `check_number`, `unique_code` kabi ustunlar endi migratsiyaga körinadi.
2. `Engine.SyncFieldIDs` (ikkala backend, `migrate_fieldids.go`): `id:` li maydonlarning joriy ustun nomi
   `irmoq_schema_fields` ga baza yaratilganda va har işga tuşişda yoziladi (standalone, apicmd, Konfigurator "▶", transfer).
   Çeklov: tuzatişdan oldin yaratilgan baza qayta nomlaşdan OLDIN kamida bir marta yangi platforma bilan oçilgan bölişi kerak.
3. `checkSchemaVersion`: qatlam yuklanmagan (`layerFallback`) holatda `-allow-destructive` e'tiborga olinmaydi.
4. Böş ixtiyoriy registr ölçovi (NULL): `dimEq` - kalit soliştiruvi `IS NULL` (BatchGetBalances, ListBalances filtri,
   HasLaterMovement). Aylanma hisobotlari filtrlari va `totals` yoqilgan registr özgarmadi (jamlanmada ölçov NOT NULL -
   böş ixtiyoriy ölçov aniq xato beradi).
5. `document.Update` sarlavhani HAR DOIM versiya bilan yozadi (faqat tabel qismi bölsa `posted=false` qayta yoziladi);
   `posting.Input.ExpectVersion` - çaqiruvçi mazmunni öqigan versiya, mos kelmasa `storage.ErrStaleState` (409).
   Çaqiruvçilar: `handleDocumentPost`, `postStoredCtx`, repost. Yangi çaqiruvçi ham `recordVersion(header)` beriși kerak.
6. Konfigurator "▶": yangi yoqilgan `totals` qayta quriladi (`totalsSyncer`), `SyncTotals` öçirilgan jamlanma jadvalini
   böşatadi (`clearDisabledTotals`, `Engine.totalsOff`); PostgreSQL `ConfigureTotals` xato qaytarmaydi - reload uni ham
   çaqiradi (avval PostgreSQL'da "▶" jamlanma/tarix/audit sozlamalarini yangilamas edi); PG qayta qurişda `LOCK TABLE ... IN SHARE MODE`.
7. Sxemadan olib taşlangan maydon ustuni (buzuvçi rejimsiz) saqlanadi va NOT NULL'i olinadi (`migrate_orphans.go`, ikkala
   backend; OneBase'dagi kabi): PG - `DROP NOT NULL`, SQLite - jadval sqlite_master'dagi joriy taʼrifidan qayta quriladi
   (taşqi kalitlar öçirilgan holda, indekslar qayta yaratiladi). Kalit (PK) va DEFAULT'li ustunlarga tegilmaydi. Yangi
   özgariş turi `relax_column`. 1C bilan farq: 1C ustunni restrukturizatsiyada darhol öçiradi; biz saqlaymiz.

**Hali tuzatilmagan (qaror kutilmoqda), eng muhimlari:** standalone registr resursi
aniqligi/ölçovi özgarişini "0 özgariş" deb qabul qiladi; mavjud hujjatga `numbering:` qöşilsa SQLite işga tuşmaydi; yangi enum
qiymati eski CHECK tufayli rad etiladi; saqlaş formati sxema mosligidan oldin yangilanadi; almaşuv qabuli atomik emas.

**Muhit:** `pg_ctl ... start | tail` buyrug'i osilib qoladi (server quvurni uşlab turadi) - çiqişni faylga yönaltirib fonda
işga tuşiring. Launcher testlari (18096-18099 portlar) Windows "excluded port range" ga tuşsa yiqiladi
(`netsh interface ipv4 show excludedportrange protocol=tcp`) - kodga bog'liq emas.

## Bekor qiliş şarti va `non_negative` (2026-12-19, IRMOQ 0.48.0, Savdo 1.8.0)

Ibrohim 1C va OneBase bilan soliştirgaç tanladi (A + B, keyin "1-variant"). 1C UT'da qoldiq nazorati konfiguratsiya
kodida, OneBase'da platforma bekor qilişda hech narsa tekşirmaydi (faqat OnUnpost skripti). Ibrohimning savoli:
yangi vaybkoder skript yozişni unutadi - şuning uçun qoida skript emas, YAML eʼloni (AGENTS.md 57).

- **A:** `HasLaterMovement`/`HasLaterLedgerEntry` `(period, id)` tartibida (`AfterID`; harakat id'si UUIDv7 -
  ötkaziş tartibi). Oddiy `>=` emas: unda bir vaqtdagi ikki hujjat bir-birini töşardi (test topdi).
- **`non_negative: true|false`** qoldiq registri resursida (`metadata/nonnegative.go`), bajariş
  `storage.CheckNonNegative` (ötkaziş va bekor qiliş tranzaksiyasida; faqat KAMAYTIRILGAN kalit; har kalit alohida
  söraladi - natija xaritasi kaliti tur farqidan mos kelmasligi mumkin). Xato - `ErrInsufficientStock` (422).
- **1-variant:** qoldiq registrida qoldiqni faqat OŞIRADIGAN bekor qiliş (sotuvni bekor qiliş) keyingi hujjat bilan
  töşilmaydi, `sequence_from` belgilanadi (`document.markSequenceFrom`). Sabab: orqa sanali sotuv + keyingi kirim
  bir-birini abadiy töşardi (test topdi).
- Qayta ötkaziş (repost) bekor qiliş bosqiçida tekşirmaydi (`document.WithoutBalanceCheck`); almaşuvda - tekşiradi.
- `irmoq check` maslahati (`cmd/irmoq/nonneghint.go`); Savdo 1.8.0 va kassa 1.1.0 da yoqildi (qarzlar, buyurtmalar -
  false). Qolgan çeklov: faqat jorij qoldiq tekşiriladi (1C UT kabi); oraliqdagi manfiy - ketma-ketlikni tiklaş.

## Qoldiq nazorati dastur sozlamasiga bog'lanadi (2026-12-19, IRMOQ 0.49.0)

Ibrohim savoli: 1C Buxgalteriyada qoldiqsiz ham ötkaziş mumkin - IRMOQ'da ham bölsinmi? Qaror: dastur sozlamasiga
bog'laş. `non_negative: {unless: <bool konstanta>}` (`metadata/nonnegative.go` `rawNonNegative`, `NonNegativeRules`,
link'da konstanta mavjud va bool; `NonNegativeUnlessDefault` - YAML default), `storage.ActiveNonNegative` (konstantalar
qatorini bir marta öqiydi; qiymat yöq - default) - posting va document.Unpost. Savdo'da bu sozlama ATAYLAB yöq
(Ibrohim qarori): FIFO partiya tannarxi qoldiqsiz sotuvda nomaʼlum bölib qoladi. Kerak bölsa - "qarz partiya" (keyingi
kirim yopadi) alohida iş. Testlar: `metadata/nonnegative_test.go` `_Unless`, `api/nonnegative_unless_test.go`.

## Standalone: registr tuzilmasini qatʼiy tekşiriş (H3) va formatdan oldin moslik (H7) (2026-12-20, IRMOQ 0.50.0)

`standalone/strict_tables.go` `tableShapeDiff`: maʼlumotnoma/hujjatdan taşqari jadvallar ustunma-ustun - tur (pragma
`type` vs taʼrifning 2-sözi), kalit (pragma `pk` vs `PRIMARY KEY`), yangi ölçov (`dimensionColumns`), `CHECK (x IN (...))`.
Boşqa CHECK matni ATAYLAB soliştirilmaydi (platforma versiyasi bilan özgarişi mumkin - mijoz bazasi oçilmay qolmasin).
Bajarilmagan P9 maʼlumot migratsiyasi bölsa (`pendingAppMigrations`) yangi ölçov va `totals_` kaliti özgarişi ruxsat.
Moslik tekşiruvi endi `upgradeStorageFormat` dan OLDIN (`stored != reg.Version` bölsa): yangi format qadami registr
jadvallarini özgartirsa, tekşiruv eski formatni ham tanişi kerak. Testlar: `standalone/strict_tables_test.go`.
Tekşiruv hisobotining asosiy (Critical/High) bandlari 0.53.0 da yopildi; Medium/Low bandlar - `_git_backup/reviews/`.

## H4, H6 va formatni avtomatik tiklaş (2026-12-20, IRMOQ 0.51.0)

- H4: SQLite `migrateExistingColumns` UNIQUE ustunni UNIQUE'siz qöşib, `uq_<jadval>_<ustun>` noyob indeksini yaratadi
  (eski hujjatlar raqamsiz - Ibrohim qarori). Test: `standalone/numbering_added_test.go`.
- H6: `storage/enumcheck.go` (`EnumChecks`, `NormalizeEnumChecks`), `sqlite/migrate_enums.go` (jadval joriy taʼrifidan
  qayta quriladi - `rebuildFromCurrent`, `relaxColumns` ham şuni işlatadi; qayta qurilgan jadval nomi sqlite_master'da
  qöştirnoqli), `postgres/migrate_enums.go` (bir ustunli CHECK almaştiriladi). Ishlatilgan qiymatni olib taşlaş - aniq
  xato. `StmtOnlyAdds` enum röyxatini soliştirmaydi, standalone `tableShapeDiff` ham.
- Formatni tiklaş: `checkSchemaVersion` named `err` + `formatRollbackError`; şu oçişda format yangilanib moslaştiriş xato
  bersa, `Run` ulanişni yopib `sqlite.Restore` bilan `.before-format-*` zaxirasini tiklaydi.
- H8 (0.52.0): `sqlite/migrate_decimals.go` (faqat `catalog_`/`document_` jadvallar; pragma turi vs DDL; jadval
  `rebuildFromCurrent` bilan qayta quriladi, köçiriş `irm_dec_fmt(ustun, yangi_şkala)` - `exprs` parametri), `postgres/
  migrate_decimals.go` (`ALTER COLUMN TYPE NUMERIC(p,s)`). Kamaytirişda qiymatlar oldindan tekşiriladi (yaxlitlaş va butun
  qism taşişi) - aniq xato. Registr aniqligi özgarişi hamon standalone/"▶" da rad etiladi (H3).
- Almaşuv atomik (0.53.0): `exchangeApplyObjects` - ötkazişdan çiqariş muvaffaqiyatsiz yoki maʼlumot tranzaksiyasi
  yiqilsa `compensate` şu xabar uçun ötkazişdan çiqarilganlarni `postStoredCtx` bilan qayta ötkazadi, xato qaytadi
  (`ReceivedUpto` oşmaydi - xabar qayta yuboriladi). Hujjat `versions` (ötkazişdan çiqarişdan keyin öqilgan) bilan
  yoziladi. Maʼlumotdan keyingi ötkaziş xatosi - hamon `post_errors` (xabarni töxtatmaydi). Test: `api/exchange_atomic_test.go`.

## Tekşiruv hisobotlarining örtaça bandlari (2026-12-20, IRMOQ 0.54.0)

Ötkaziş/bekor qiliş hisobotidan #8-#12, migratsiya hisobotidan M1, M3-M6, M8-M12 tuzatildi (har biri alohida commit,
avval yiqiladigan test; tafsilot - CHANGELOG 0.54.0). Muhimlari: taqiqlaş sanasi va ketma-ketlik tranzaksiya içida
qayta tekşiriladi (`storage.GuardSettings`, PostgreSQL'da advisory qulf), bekor qilişda mapping va qayta hisoblaş
qatorlari öçiriladi (`document.WithSchema`, `metadata/derived.go`), Engine jamlanma sozlamasi `atomic.Pointer`,
registr rekviziti/resursi olib taşlansa ustun saqlanadi (kalit ustuni hamon rad), format belgisisiz baza rad etiladi.
Hali oçiq (qaror kutilmoqda): M2 (boşqa sessiya ishida), M7 (`irmoq run`/PostgreSQL işga tuşişda migratsiya), #13
(qoldiq nazorati va bekor qiliş şarti granulyarligi).

## Forma maydonining körinişi `view:` (1C "Вид"), 2026-12-20

So'rov: Konfiguratorda forma elementi tanlansa 1C'dagi kabi "Вид" röyxati - Поле ввода / Поле надписи / Поле переключателя.
Qurildi (faqat taqdimot - storage, API tekşiruvlari va saqlaş formatiga tegmaydi):
- `metadata/formlayout.go`: `FormItem.View`, YAML `view:` faqat `field` elementida: `input` (standart, yozilmasa şu),
  `label` (matn), `radio` (faqat enum va bool). `FieldViews`, `FieldViewAllowed`. Parse bosqiçida tekşiriladi:
  noma'lum view, turga mos kelmagan radio, `label` + `readonly` (ortiqça), label/radio + `multiline` - yuklaş xatosi.
  `label` - `readonly`/`hidden` bilan bir xil şart (ixtiyoriy, formula, default_constant yoki bool maydon), aks holda
  yangi yozuvni saqlab bo'lmaydi.
- Qaror (AskUserQuestion, Ibrohim): `readonly` va `label` IKKALASI qoladi - readonly öçirilgan kiritiş maydoni, label
  oddiy matn (havola - nomi, sana va son - formatlangan, enum - sinonimi). Xossa FieldDef'da emas, forma elementida
  (1C kabi): bitta maydon turli formalarda turliça körinişi mumkin.
- API: `/metadata` va Konfigurator `GET .../form` `layout` elementlarida `view` (doim, standart "input");
  `PUT .../form {layout}` YAML'ga yozadi (`{field: x, view: radio}`; input yozilmaydi), yangi bog'liqlik yöq.
- UI (`api/ui/app.js`, `formTreeEl`): `fieldViewLabel` / `fieldViewRadio` - asl kiritiş elementi yaşirin qoladi
  (saqlaş, on_change, formula odatdagidek), matn/radio undan yangilanadi; `setInputValue` endi `inp.onSet` ni çaqiradi
  (bool hodisasiz özgaradi). Ötkazilgan (locked) hujjatda radio öçirilgan. CSS `.field-view-label`, `.field-radio`.
- Konfigurator (`configurator.js` ftProps): "Вид" röyxati faqat turga mos variantlar bilan (label - readonly şarti
  bajarilsa, radio - enum/bool); label tanlansa readonly va multiline qatorlari yöqoladi. i18n `cfg.ft.view*` (4 til).
- AGENTS.md 58-qoida. Testlar: `metadata/formview_test.go`, `api/configurator_formview_test.go`.
Hali yöq: tabel qismi ustunlarida view (ustunlar faqat tartib), eski `form: groups` modelida view, boşqa 1C körinişlari
(Поле флажка - bool hozir checkbox, Поле картинки, Поле HTML, Поле календаря ...), radio'da gorizontal/vertikal tanlov.

## Forma dizayni 1-bosqiç: Дата va Номер formada (2026-12-20)

Reja: `~/.claude/plans/irmoqdev/form3/plan.md` (1C Konfiguratoridagi kabi forma dizayni, 5 bosqiç). 1-bosqiç - 1C misoli:
guruh qöşilib "Дата" va "Номер" yonma-yon qöyiladi.
- `metadata.FormSystemFields(numbered)`: hujjat formasi daraxtida `{field: date}` (doim) va `{field: number}` (faqat
  `numbering:` bölsa) oddiy maydon kabi joylanadi (`parseForm`/`parseFormLayout` yangi `sys` parametri; maʼlumotnoma -
  nil). Ular sarlavha maydoni emas, jadvalning tizim ustuni; sarlavhada şu nomli maydon bölsa (raqamlaşsiz hujjatda
  `number`) - sarlavha maydoni ustun. Tizim maydonini yaşiriş, readonly va `view: label` ruxsat (qiymati doim bor: sana -
  joriy vaqt, raqamni dastur beradi); radio va multiline - yuklaş xatosi.
- UI (`documentForm`): layout'da joylangan tizim maydoni şu joyda çiziladi (sana yonida operativ ötkaziş belgisi), tepadagi
  `doc-date-bar` dan olib taşlanadi; ikkalasi joylansa qator umuman çizilmaydi. Joylanmaganlari - avvalgidek tepada (eski
  formalar özgarmaydi). Yangi hujjatda raqam bo'ş, "Присваивается автоматически" (`doc.number_auto`, 4 til).
  `formTreeEl` yangi `sysFields` parametri - joylanmagan tizim maydoni "Boşqa" guruhiga tuşmaydi.
- Konfigurator: `GET .../documents/{n}/form` -> `system_fields`; dizaynerda ular "Не размещены"da (nomi `doc.col_date`,
  `doc.col_number`), "Вид"da label ruxsat.
- Testlar: `metadata/formsys_test.go`, `api/configurator_formsys_test.go`. Brauzer: Accrual'da guruh + Дата + Номер
  yonma-yon, saqlaş, qayta oçiş, ötkaziş.
Hali yöq: maʼlumotnoma tizim maydonlari (parent, owner, code), eski `form: groups` modelida tizim maydonlari.

## Forma dizayni 2-bosqiç: ixçam gorizontal guruh va `stretch` (2026-12-20)

Muammo (brauzerda topilgan): gorizontal guruhdagi har maydon `.form-hcol { flex: 1 1 0; min-width: 240px }` teng ustun
edi - ~500px dan tor joyda ustma-ust tuşardi, keng joyda esa maydonlar keraksiz çözilardi; 1C'da "Дата: [...] Номер:
[...]" ixçam.
- Qaror (Ibrohim): yorliq çapda FAQAT gorizontal guruhda; vertikal guruhlarning körinişi özgarmaydi.
- UI (`formTreeEl`, `hField`): gorizontal guruhning bevosita maydoni - `.form-hfield` (flex: yorliq + maydon öz
  kengligida, kamida 16ch; `width` bölsa - şu); joy yetmasa keyingi qatorga ötadi. Ichki guruhlar avvalgidek
  `.form-hcol` teng ustunlarda. `title_position: top|none` gorizontal guruhda ham işlaydi.
- `stretch: true` (`FormItem.Stretch`, 1C "Растягивать по горизонтали"): faqat gorizontal guruhning bevosita maydonida
  (Parse'da: içki ota-element "hgroup"), aks holda yuklaş xatosi. Konfigurator xossasi "Растягивать по горизонтали"
  faqat şunday maydonda körinadi; maydon guruhdan köçirilsa xossa avtomatik olib taşlanadi (`ftDropStretch`).
  `/metadata` va Konfigurator GET `stretch` beradi, YAML'ga `stretch: true` yoziladi.
- Repodagi konfiguratsiyalarda (configs, demo) va GishtZavod'da gorizontal guruh işlatilmagan - körinişi özgarmaydi.
- Testlar: `metadata/formstretch_test.go`, `api/configurator_formstretch_test.go`. Brauzer: 1400 va 900 px, Konfigurator
  tor jonli körinişi (yorliqlar çapda), stretch belgisi va köçirilganda olib taşlaniş.
Kuzatuv (özgartirilmadi): ildiz darajasidagi (guruhsiz) maydon karta tashqarisida çiziladi - avvaldan şunday.

## Forma dizayni 3-bosqiç: jonli köriniş pastda va keng (2026-12-20)

Muammo: Konfigurator forma dizaynerida jonli köriniş o'rtadagi ustunda edi (1280px ekranda ~190px, 1600px da ~500px) -
formaning haqiqiy körinişi emas edi (gorizontal guruh tor joyda keyingi qatorga ötib ketardi).
- Rejim tanlovi (`configurator.js`: `ftPreviewMode`, `ftPreviewSwitch`, `ftApplyPreviewMode`): "Просмотр снизу" -
  1C'dagidek daraxt va xossalar tepada yonma-yon, forma pastda töliq kenglikda (STANDART); "Просмотр сбоку" -
  avvalgidek. Tanlov `localStorage irmoq_ft_preview`; CSS `.ft-main.ft-below` (grid-areas; 1100px dan tor ekranda bir
  ustun). Faqat forma dizayneri - röyxat/jurnal/buyruqlar paneli muharrirlari özgarmadi.
- Iframe balandligi formaga moslaşadi: preview sahifasi (`formPreviewView`) `main` elementini ResizeObserver bilan
  kuzatib `irmoq-form-height` yuboradi, Konfigurator iframe'ni şu balandlikda qiladi (320..6000 px) - iframe içida
  aylantiriş yöq, butun forma Konfigurator panelini aylantirib körinadi. Yon rejimda avvalgidek 80vh.
- Polish: gorizontal guruhda sana va raqam ixçam (`.doc-date-field > input` 24ch, `.doc-number` 31ch) - "Дата [...]
  Оперативное проведение  Номер [...]" bitta qatorda.
- i18n `cfg.ft.preview_below`, `cfg.ft.preview_side` (4 til). Brauzer: ikkala rejim, tanlov qayta yuklaşdan keyin
  saqlanadi, daraxtda tanlaş formada belgilanadi, iframe içida aylantiriş yöq.

## Forma dizayneri 4-bosqiç: "+ Добавить" oynasi va klaviatura (2026-12-20)

- "+ Добавить" (`configurator.js` `ftAddDialog`, 1C "Тип элемента"): element turi röyxati - oddiy guruh, sarlavhasiz
  guruh, gorizontal guruh, sahifalar, sahifa (faqat "Страницы"/sahifa tanlanganda), maydon va tabel qismi (faqat
  joylanmaganlardan, pastdagi röyxatda tanlanadi), yozuv. ↑↓ tanlaş, Enter / ikki marta bosiş - qöşiş, Esc - yopiş.
  Element tanlangan konteyner içiga yoki tanlangan elementdan keyin qöşiladi (`ftAddToSelected`). Avvalgi alohida
  tugmalar ("+ Группа" va h.k.) qoldi.
- Klaviatura (`ftKey`): Ctrl+↑/↓ - tartib, Delete - öçiriş, Insert - "Добавить", Ctrl+Z - bekor qiliş, Ctrl+Y yoki
  Ctrl+Shift+Z - qaytariş (ruscha joylaşuvda ham). Matn kiritiş maydonida brauzerning öz Ctrl+Z'i qoladi. Fokus
  jonli körinişda (iframe) bo'lsa ham işlaydi: preview sahifasi tugmalarni `irmoq-form-key` bilan yuboradi.
- Bekor qiliş stegi (`ftRecord`, `ftUndo`, `ftRedo`): layout JSON suratlari, 50 qadam, faqat sessiya xotirasida
  (sahifa yopilsa yöqoladi). Xossa maydoniga yozilgan matn 800 ms içida bitta qadam. Saqlangan holatga qaytilsa
  "не сохранено" belgisi yöqoladi (`ft.saved`). Asboblar panelida ↶ ↷.
- i18n `cfg.ft.add`, `add_title`, `add_which`, `t_*`, `undo`, `redo` (4 til). Brauzer: har tur qöşildi, Insert /
  Esc / Enter / ikki marta bosiş, Ctrl+↑/↓, Delete + Ctrl+Z, iframe fokusida Ctrl+Z, yozuvni bitta qadamda bekor
  qiliş, saqlaş - konsolda xato yöq.

## Forma dizayneri 5-bosqiç: köp tanlaş, "Сгруппировать", "Сохранить и применить" (2026-12-20)

- Köp tanlaş (`configurator.js` `ftPick`, `ftSelection`; `ft.multi`, `ft.anchor`): daraxtda va jonli körinişda
  Ctrl+bosiş - qöşiş/olib taşlaş, Shift+bosiş - oraliq. Faqat bitta konteynerdagi qöşni elementlar; boşqa
  konteynerdagi element Ctrl bilan bosilsa tanlov yangidan boşlanadi. Xossalar asosiy elementniki, tepasida
  "Выбрано элементов: N" va "Сгруппировать". Jonli körinişda hammasi belgilanadi (`irmoq-form-select` `paths`).
  Tuzilma özgarsa (köçiriş, qöşiş, bekor qiliş) köp tanlaş tozalanadi.
- Delete - tanlanganlarning hammasini öçiradi; Ctrl+↑/↓ - blok bilan suradi (tanlov saqlanadi).
- "Сгруппировать" (`ftGroup`): tanlanganlar yangi oddiy guruhga olinadi, guruh birinçisining örnida; sahifalarni
  guruhlab bo'lmaydi. Gorizontal guruhdan olingan maydonlarning `stretch`i avtomatik olib taşlanadi.
- "Сохранить и применить" (`ftSaveApply`): saqlaş + sxemani qayta yuklaş; "▶" bilan umumiy `applySchema` (baza
  tuzilişi özgarsa buzuvçi migratsiya tasdig'i ham şu yerda). Yangi oyna oçilmaydi. Ctrl+S - saqlaş (xossa
  maydoniga yozib turganda ham, jonli körinişdan ham).
- i18n `cfg.ft.multi`, `group_sel`, `group_hint`, `save_apply`, `save_apply_hint`, `applied` (4 til). Brauzer:
  oraliq, Ctrl bilan olib taşlaş, boşqa konteyner, blok suriş, guruhlaş va Ctrl+Z, köp öçiriş, Ctrl+S, saqlab
  qöllaş - dastur /metadata'sida yangi guruh darhol paydo bo'ldi; konsolda xato yöq.

## Jurnalning qatʼiy şarti `where:` (2026-12-20)

GishtZavod'ning "Документы по банку" / "Документы по кассе" jurnallari uçun: bitta hujjat turi (masalan kassa
kirimi) hisob maydoni orqali ham bank, ham kassa jurnalida yuradi, jurnal esa faqat öz hisob turini körsatişi kerak.
- `metadata/journal.go`: `where: {<sarlavha maydoni>: {<maʼlumotnoma rekviziti>: <qiymat>}}`. Link'da: maydon jurnalning
  HAR BIR hujjatida bitta maʼlumotnomaga havola, rekvizit şu maʼlumotnomada bor, turi enum (qiymat röyxatda), string
  yoki bool; bo'ş şart - xato.
- API: `/metadata` jurnalida `where` (doim, bo'ş - `{}`); röyxat filtrida yangi `maydon__in=id1,id2` (faqat ref maydon,
  har qiymat UUID, köpi bilan 1000 ta; bo'ş röyxat - hech narsa topilmaydi).
- UI (`journalView`): şartga mos maʼlumotnoma elementlari (köpi bilan 1000 ta) olinib, hujjatlar `__in` bilan
  so'raladi; jurnal filtri va jurnaldan yaratilgan hujjatning şu maydoni tanlovi şart bilan toraytiriladi (standart
  qiymat mos kelmasa olib taşlanadi, yagona mos element bölsa qöyiladi); qoldiq paneli şartga mos har element böyiça
  alohida so'ralib yig'iladi. Bölimga faqat jurnali orqali kirgan hujjat "Прочее"ga tuşmaydi.
- Bu kiriş huquqi EMAS - taqdimot: hujjatning özi va API boşqa qiymatni qabul qiladi. Çeklov kerak bölsa - `row_access`.
- Testlar: `metadata/journal_test.go` (`TestLoad_JournalWhere`), `api/query_in_test.go`.
Hali yöq: 1000 tadan köp mos element (jim kesiladi), enum/string/bool'dan boşqa rekvizit turlari, Konfiguratorda `where` muharriri.

## IRMOQ 0.55.0 (2026-12-20)

Forma dizayneri (`view:`, Дата/Номер formada, `stretch`, jonli köriniş pastda, «+ Добавить», klaviatura, köp tanlaş,
«Сгруппировать», «Сохранить и применить») va jurnal `where:` bitta relizda. Moslik namunasi `savdo-1.8.0-irmoq-0.55.0.db`.
GishtZavod 1.2.0 jurnallari `where:`ni işlatadi - u faqat 0.55 va undan yangi platformada yuklanadi; uning `app.yaml`ida
`min_platform: "0.48"` turibdi, "0.55" qilinişi kerak (GishtZavod papkasiga bu relizda tegilmadi).

## O'tkazilgan hujjatni tahrirlash (1C "Записать" kabi) QURILDI - 0.56.0 (2026-12-20)

Foydalanuvchi so'rovi: GishtZavod'da o'tkazilgan hujjatni 1C kabi tahrirlash. 0.55'da bu yo'q edi (UI o'tkazilgan
hujjatni qulflardi, `document.Update` posted bo'lsa rad etardi), shuning uchun avval platformaga qo'shildi.

- **Yangi amal** `POST /api/v1/documents/{name}/{id}/repost` (`api/doc_repost.go`): tana `header`, `sections`,
  ixtiyoriy `version` (forma ochilgandagi; boshqa o'zgartirgan bo'lsa 409), `interactive`/`confirmed`
  (`post_question`). Ruxsat - o'tkazish (authz) VA yozish (handler'da). PUT shartnomasi o'zgarmadi (posted -> 409).
- **Tartib - kompensatsiya, bitta tranzaksiya EMAS**: Unpost (`WithoutBalanceCheck` - yakuniy holat Post'da
  tekshiriladi; `WithLaterAsSequence` - pastga qarang; taqiqlash sanasi va yopilgan davr amal qiladi) -> `document.Update`
  -> `postStoredCtx`. 2-3-qadam xato bersa eski sarlavha (sxema maydonlari + sana) va barcha tabel qismlari qayta
  yozilib, qayta o'tkaziladi; mijoz asl xatoni oladi. Kompensatsiya ham o'tmasa (`repostRestoreError`) xabarda
  hujjat o'tkazilmagan holda qolgani aytiladi. Naqsh - `api/exchange.go`dagi almashuv. Bitta tranzaksiya rad etildi:
  skript qoldiq o'qishlari hujjatning o'z harakatlarini chiqarib tashlashi kerak bo'lardi
  (`storage.BalanceQuery`da ExcludeRecorderID yo'q) - katta qayta yozish. Qabul qilingan cheklov: qadamlar orasida
  qisqa oraliq bor, unda boshqa foydalanuvchi hujjatni o'tkazilmagan holda ko'rishi mumkin.
- **UI**: o'tkazilgan hujjat formasi tahrirlanadi (`locked = deleted`); tugmalar "Saqlash" va asosiy "O'tkazish"
  (ikkalasi ham repost), "O'tkazish va yopish", "O'tkazishni bekor qilish", o'chirish belgisi. Forma buyruqlari
  hozircha faqat o'tkazilmagan hujjatda.
- **Keyingi hujjat qayta o'tkazishni bloklamaydi - 2026-09-05 qarorining tor istisnosi (AskUserQuestion, 2026-12-20)**:
  GishtZavod demo bazasida ochiq davrdagi 30 ta o'tkazilgan hujjatdan 25 tasini Journal'dagi keyingi provodka
  bloklardi - tahrir amalda faqat oxirgi hujjatda ishlardi. Foydalanuvchi tanlovi: "1C kabi: o'tkazaversin".
  `document.WithLaterAsSequence` (faqat `api/doc_repost.go`): registr va ledger bo'yicha keyingi hujjat topilsa
  bekor qilish davom etadi, ketma-ketlik shu sanadan buzilgan deb belgilanadi (`sequence_from`, banner va
  "Ketma-ketlikni tiklash"). Oddiy "O'tkazishni bekor qilish" avvalgidek bloklanadi (rad etilgan variant -
  uni ham ochish).
- Testlar: `api/doc_repost_test.go` (SQLite + PostgreSQL). AGENTS.md - 59-qoida, `docs/PATTERNS.md` - qator.

## Iş jarayoni va versiya xabari: CLAUDE.md, worktree, brauzer testlari, min_platform (2026-12-22)

Ibrohim tanlagan tört takomillaştiriş, har biri alohida:

1. **CLAUDE.md qisqartirildi** (5361 -> 80 qator, 391 -> 5 KB). Töliq matn özgarişsiz şu faylga köçdi; yangi qarorlar ham
   şu yerga yoziladi. Çegara - 200 qator (`version/docs_test.go`). Kod izohlaridagi "CLAUDE.md, «bölim»" havolalari ataylab
   özgartirilmadi: ular şu fayldagi bölim nomlarini bildiradi.
2. **Har sessiya öz worktree'sida**: `scripts/new-worktree.ps1 <nom>` -> `../irmoqdev-<nom>`, şoxça origin/main dan.
   Sabab: asosiy papkada bir neça sessiyaning commit qilinmagan işi aralaşib, köçiriş va birlaştirişni qiyinlaştirgan.
   Skript `git fetch --tags` işlatmaydi: lokal v0.40.0 tegi serverdagidan farq qiladi va buyruq xato qaytaradi.
3. **Brauzer testlari** (`internal/uitest`): 6 ssenariy - menyu va til, maʼlumotnoma yaratiş, hujjat ötkaziş + hisobot +
   bekor qiliş, qoldiqdan köp sotuvning rad etilişi, kiriş va rol menyusi, Konfiguratorda nom özgartirib "▶". Haqiqiy
   Chrome DevTools protokoli bilan, faqat Go standart kutubxonasi (öz WebSocket mijozi). Rad etilgan variantlar: chromedp
   (yangi bog'liqlik), Playwright (Node). Siçqonça bosişi haqiqiy: element boşqa narsa ostida bölsa test yiqiladi. Brauzerda
   internet yopiq (Monaco CDN'siz). Standart `go test` da ötkazib yuboriladi (`IRMOQ_UITEST=1` kerak), CI'da alohida qadam.
4. **min_platform** (`metadata/platformneed.go`): (a) fayllar töliq öqilişidan oldin tekşiriladi - yangiroq IRMOQ kerak bölsa
   faqat şu bitta xabar; (b) min_platform past bölsa ham nomaʼlum kalit/kind xatosi yonida "platformani yangilang" sababi
   aytiladi, kalit va qator raqami özbekça; (c) `schema_keys.txt` (635 kalit, har biri qaysi versiyada paydo bölgani -
   git teglaridan) böyiça `irmoq check` min_platform pastligini aytadi. Hodisa: GishtZavod 1.2.0 (`where:`, 0.55) 0.54 da
   "field where not found in type metadata.rawJournal" bilan oçilmagan. Çeklov: allaqaçon çiqarilgan eski platformalar
   xabari özgarmaydi; (c) faqat YAML kalitlarini biladi - yangi qiymat (masalan yangi `view:` turi) va skript funksiyasini emas.

## Hujjatlar bog'lanişi oynasi (2026-12-25)

Ibrohim sörovi: buyurtma -> sotuv -> tölov bitta oynada (1C «Структура подчиненности»; OneBase'da hali faqat boşlang'iç
qismi bor). Savdo'da tölov (`CashIn`) sotuv asosida kiritiladi, lekin sotuvga havola maydoni yöq - faqat `ref`
maydonlariga tayanilsa zanjir uzilardi. Şuning uçun "asosida kiritiş" izini platforma saqlaydi (`irmoq_doc_links`,
kerak bölganda yaratiladi, sxema DDL'i va saqlaş formati özgarmaydi). Rad etilgan variant: har konfiguratsiyaga
`sale`/`purchase` havola maydoni qöşiş - har muallif eslab yurişi kerak bölardi. Yaroqsiz asos belgisi avvalgidek jim
ötkaziladi (hujjat yaratiladi, iz yozilmaydi). Kod orqali yaratilgan hujjatlarda (işlov, HTTP servis, almaşuv) iz yöq -
bog'laniş kerak bölsa `ref` maydoni qöyiladi. Eski hujjatlarga iz tiklanmaydi. Havola maydonlariga indeks qöşilmadi:
daraja böyiça bitta `IN` sörov; katta bazada sekinlaşsa muallif `indexes:` bilan qöşadi.

## Savdo 2.0: maqsad va taşkilotlar (2026-12-25)

Ibrohim qarori: buxgalteriya naşri kerak emas (1C:Buxgalteriya bilan tenglaşib bölmaydi), maqsad - Özbekiston uçun
1C UNF / «Управление компанией» ga yaqin bitta mahsulot. Pullik Savdo naşri muzlatildi. Asos - sinalgan `configs/savdo`;
`configs/korxona` bölimlari unga testlar bilan bittadan köçiriladi: taşkilotlar -> narx turlari, qadoq, variantlar ->
foyda va tölov taqvimi (provodkasiz) -> işlab çiqariş -> xodim va iş haqi -> CRM.

**Nega taşkilot birinçi:** ölçov registr kalitiga kiradi, keyin qöşilsa har bölim skripti qayta yoziladi. Ölçov barça
pul, tovar va natija registrlarida; "bitta firma - bitta baza" varianti rad etildi (umumiy ombor va umumiy xaridorni
körsatmaydi). Hujjatda maydon ixtiyoriy: bitta firmali mijoz uni körmaydi, API va Excel bilan kelgan hujjat ham
ötkaziladi - skript böş qiymat örniga `main_organization` ni oladi. Harakatda esa `org` doim töldiriladi, çunki jamlanma
kalitida NULL bölmaydi.

**Platformada nima özgardi:** `migrate.ensure_constant`; `hides:` registr ölçovi va hisobot ustunini ham yaşiradi (aks
holda bitta firmali mijozda ortiqça ustun çiqardi); migratsiya kodi `internal/appmigrate` ga ajratildi, `irmoq test` va
`irmoq run -apply-ddl` ham bajaradi. PostgreSQL'da maʼlumot migratsiyasi hali yöq.

## Savdo 2.0: narx turlari; eski baza qöllanmaydi (2026-12-25)

**Eski baza.** Ibrohim: "eski baza qöllab-quvvatlaş şart emas, çunki hali bitta ham mijoz işlatmayapti; mijoz işlatsa öylab
çora körasan". Şuning uçun Savdo 1.x bazasi 2.0 da oçilmaydi, `migrations/2_0_0.tengo` faqat yangi baza boşlang'iç
yozuvlarini yaratadi. Savdo 1.x namuna bazalari (`standalone/testdata/compat`) va ularni oçadigan test ham olib
taşlandi (Ibrohim: "Savdo 1.x bazasini töliq öçirib taşla"); pullik naşrga ötiş testi 1.8.0 ga tayangani uçun u bilan
birga ketdi. Hammasi git tarixida bor. Baza formati qadamlari (`standalone/formatup.go`) va sxema tili qoidasi (AGENTS
18, 19) qoladi. Birinçi mijoz çiqqanda: namuna bazalar va ularning testi qaytariladi.

**Narx registri faqat hujjatdan** (`Prices`, `recorder: true`). Avval registrga qölda yozilardi: kim va qaçon
özgartirgani körinmasdi, xato narxni öçirib bölmasdi. Endi "Narxlarni belgilaş" hujjati; bekor qilinsa oldingi narx
qaytadi. Excel'dan kiritiş hujjat jadvalida.

**Hisoblanadigan tur saqlanmaydi** - har safar asos narxidan çiqadi (bitta daraja, zanjir taqiqlangan). Rad etilgan variant:
asos narx belgilanganda hisoblangan narxlarni ham registrga yoziş - foiz özgarsa hamma narx eskirib qolardi.

**Narx topilmasa jim almaştiriş yöq.** Faqat asosiy turda narx bölmasa "oxirgi kirim + standart ustama" işlaydi; boşqa turda
narx böş qoladi va foydalanuvçiga aytiladi - VIP xaridorga bilmasdan çakana narxda sotilmasin.

**Narx sanasi** - hujjat sanasi (kelgusi sanaga qöyilgan narx oldindan işlamaydi). Buning uçun platformada ikkita özgariş:
forma `header.date` ni yuboradi (avval yubormasdi - valyuta kursi ham notöğri sanadan olinardi) va skript sörovida `&Now`.

## Savdo 2.0: öramlar (2026-12-25)

**Qatorda faqat öram, koeffitsiyent saqlanmaydi.** Rejada "birlik + koeffitsiyent" edi. Koeffitsiyent maʼlumotnomadan
olinadi, lekin hujjatda işlatilgan öramning miqdori qulflanadi (`ItemUnits.before_write`): eski hujjat qayta
ötkazilganda natija özgarmaydi, foydalanuvçi esa ikkita bir-biriga zid qiymatni körmaydi. Quti hajmi özgarsa - yangi öram.

**Miqdor va narx öramda, registr asosiy birlikda.** Rad etilgan variant: qatorda miqdor doim donada, öram faqat hisoblaş
uçun. Unda 12 donalik 10 000 sömlik qutining dona narxi 833.33 bölib, summa 9 999.96 çiqardi.

**Buyurtma asosidagi hujjat qatorma-qator töladi** (`units.rest_lines`), avval registr qoldiğidan örtaça narx bilan
tölardi. Endi bitta tovarning ikki xil narxli qatorlari ham saqlanadi.

## Savdo 2.0: tovar xarakteristikalari (2026-12-25)

**Tovarda bayroq yöq, xarakteristika borligining özi yetarli.** Rejadagi `Items.use_variants` olib taşlandi: tovarda kamida
bitta belgilanmagan `ItemVariants` bölsa, hujjatda tanlaniş şart. Bayroq bilan röyxat bir-biriga zid bölib qolişi mumkin edi.

**Böş xarakteristika registrda NULL.** Rad etilgan variant: har tovarga "asosiy" xarakteristika yaratiş - xarakteristika
işlatmaydigan dökonda minglab ortiqça yozuv bölardi. Buning uçun platformada jamlanma ixtiyoriy ölçovni qabul qiladigan
bölindi (`totals_<Nom>` kaliti NULL bilan ham noyob).

**Eski qoldiq bloklanmaydi, bölib beriladi.** Qoldiği bor tovarga xarakteristika qöşişni taqiqlaş mumkin edi, lekin unda
işlab turgan dökon bu imkoniyatni yoqa olmasdi. Inventarizatsiya xarakteristikasiz qatorni faqat 0 miqdor bilan qabul qiladi.

**Kassa rad etadi.** Çek qatorida xarakteristika yöq, noaniq qoldiqdan yeçişdan köra fiskal çekdan oldin aniq xabar beriladi.

## Konfigurator: kod muharriri dastur içida (2026-12-26)

**Monaco CDN'dan emas, dastur içidan.** Avval Konfigurator internetsiz oçilmasdi. Arxiv (`api/ui/monaco/monaco.zip`, ~1,2 MB)
tarqatmaning keraksiz qismlarisiz: faqat loader, muharrir, umumiy worker, belgi şrifti. Node/npm qöşilmadi: arxivni
`pack.py` tuzadi. Manzilda versiya bor, şuning uçun brauzer fayllarni doimiy keşlaydi.

**Tekşiriş - haqiqiy kompilyatsiya, alohida tahlilçi emas.** `internal/schemacheck` skriptni bajariladigan muhitdagi global
nomlar bilan kompilyatsiya qiladi; natija işga tuşgandagi xato bilan bir xil. Bitta yolg'on ogohlantiriş ham işonçni
yöqotadi, şuning uçun test repodagi barça konfigurasiyada nol muammo bölişini talab qiladi. Birinçi foydasi:
`bulut_v10` dagi oy yopiş işlovi hech qaçon işlamagani topildi (skriptning yuqori darajasida `return`).

**Nomaʼlum nom `irmoq check` da - ogohlantiriş, xato emas**: boşqa platforma versiyasining global nomi bölişi mumkin.

**Öçiq opsiya yaşirgan maydonlar dasturçiga körinadi.** `/metadata` ularni foydalanuvçidan yaşiradi, Konfigurator esa
`?all=1` söraydi - aks holda obyekt daraxtda bor, xossalarida "topilmadi" bölardi.

## Konfigurator: obyekt amallari va qidiruv (2026-12-26)

**Nom özgartiriş matn darajasida, YAML qayta yozilmaydi.** Qayta yozilsa izohlar va formatlaş yöqolardi. `internal/schemarefs`
havolani joylaşuvidan taniydi (YAML kaliti, tur nomi, skript globali, funksiya argumenti).

**Ikki daraja: aniq va ehtimol.** Skriptdagi `"Sale"` hujjat nomi ham, oddiy matn ham bölişi mumkin. Jimgina almaştiriş ham,
jimgina qoldiriş ham xavfli, şuning uçun ehtimol joylarni odam tasdiqlaydi. Qoplam sinovi: repodagi 8 ta konfigurasiyaning
hamma obyekti (386) birma-bir qayta nomlanadi, har safar sxema va skriptlar xatosiz kompilyatsiya bölişi şart.

**Yozuvi bor obyektning nomi özgarmaydi.** Jadval nomi obyekt nomidan yasaladi; jadvalni ham köçiriş boşqa havolalarni
(tarix, huquqlar, almaşuv) ham köçirişni talab qilardi. Körinadigan nom sinonimda, uni istalgan payt özgartiriş mumkin.

**Daraxt diskdagi sxemadan quriladi.** Avval işlayotgan registrdan edi: nomi özgargan obyekt qayta yuklangunça eski nomi bilan turardi.

## Konfigurator: formada siçqonça bilan joylaş (2026-12-26)

**Suriş koordinata emas, daraxtdagi örinni özgartiradi.** Element boşqasining oldiga, keyiniga yoki guruh içiga tuşadi. Piksel
bilan joylaş rad etilgan: forma til, ekran ölçami va yaşirin maydonlarga qarab öz-özidan moslaşişi kerak.

**Jonli köriniş hech narsa saqlamaydi.** U dasturning özi (iframe), faqat "nima qayerga" xabarini yuboradi; qoralama, bekor
qiliş va tekşiriş bitta joyda - dizaynerda.

**Qöyişda mos kelmagani taşlab ketiladi va soni aytiladi.** Maydon formada bir marta turadi, boşqa hujjatda esa şu nomli maydon
bölmasligi yoki boşqa turda bölişi mumkin. Saqlaşdagi xato örniga qöyiş paytida moslanadi.

## Konfigurator: mavzu, obyektlar sxemasi, sörov konstruktori (2026-12-26)

**Mavzu tanlovi asosiy dastur bilan bitta kalitda (`irmoq_theme`).** Ikki alohida sozlama bölsa, jonli köriniş (dasturning özi)
Konfigurator bilan boşqa rangda oçilardi. "Tizimdagidek" CSS'da emas, `configurator_view.js` da hisoblanadi: Monaco mavzusini
baribir skript almaştiradi, ranglar röyxati ham bitta joyda qoladi.

**Sxema erkin joylaşadigan graf emas.** 60 dan ortiq obyektli konfigurasiyada hamma boğlaniş birdan çizilsa öqib bölmaydi. Şuning
uçun ikki köriniş: bitta obyekt atrofi (çapda kim işlatadi, öngda u nimani işlatadi) va hujjat -> registr xaritasi.

**Konstruktor bir tomonlama: tanlov -> matn.** Matnni qayta oçiş uçun sörov tilining ikkinçi, JS'dagi tahlilçisi kerak bölardi va
u serverdagisidan ajralib ketardi. Tekşiriş ham serverda: "Sinaş" oddiy `POST /query`. Brauzer testi demo sxemadagi har bir manba
va virtual jadvalni konstruktor orqali haqiqiy dvijokda bajaradi - `line_no` xatosi şu bilan topildi.

## Ketma-ketlikni tiklaş navbati: tuzoq holati (2026-12-24, 0.56.1)

Hodisa (GishtZavod mijozi, birinçi iş kunlari): navbat qoldiq yetmagan hujjatda töğri töxtagan (64 hujjat qolgan).
Foydalanuvçi sababni tuzatib, qolganlarini röyxatdan guruhlab ötkazgan - guruhlab ötkaziş esa yangisidan eskisiga
borardi. Sana daqiqagaça kiritilgani uçun 4 juft hujjatning sanasi bir xil edi: ularda harakat id'lari yaratilişga
teskari bölib qoldi. Navbat (sana, hujjat id) tartibida bekor qiladi, `document.Unpost` esa bir xil sanada harakat id'si
böyiça «keyingi hujjat»ni topib bloklardi. «Davom etiş» oxiridagi bir neça hujjatni bekor qilib yana öşa yerda töxtardi.

- **Qaror**: navbat bekor qilişida `WithLaterAsSequence`. Rad etilgan variant - bir xil sanada harakat id'si böyiça
  saralaş: hujjatning turli registrlardagi harakatlari turliça tartib bera oladi, navbatda yöq yangi hujjat esa baribir
  bloklardi.
- Bloklaş olib taşlangaç navbatdan taşqaridagi keyingi hujjat eskirgan tannarx bilan qolişi mumkin edi - şuning uçun
  davom ettirişda navbat qaytadan tuziladi (`refreshQueue`), töxtaganda `sequence_from` birinçi qolgan hujjatga suriladi.
- Guruhlab amal tartibi (`groupOrder`, `api/ui/app.js`) alohida tuzatildi: xronologik ötkaziş kirimni çiqimdan oldin
  yozadi, demak keraksiz «qoldiq yetmaydi» rad etişlari ham kamayadi.
- Testlar: `api/repost_test.go` (SQLite + PostgreSQL), `internal/uitest` `TestUI_GroupPostOrder`. AGENTS.md - 60-qoida.

## Qayta ötkaziş bitta hujjatda töxtamaydi (2026-12-26, 0.56.2)

Hodisa (GishtZavod mijozi): ertalabki tölov qayta ötkazişda rad etildi, çunki uni qoplagan pul ötkazmasi öşa kuni
tuşdan keyingi vaqt bilan yozilgan. Navbat töxtadi va 122 hujjat ötkazilmagan holda qoldi. Sabab:
hujjat kiritilganda `non_negative` JORIY qoldiqni tekşiradi, qayta ötkazişda esa keyingi hujjatlar bekor qilingan böladi -
demak öşa SANADAGI qoldiq tekşiriladi. Kun içidagi vaqt aniq kiritilmasa bunday hujjat odatiy hol.

- **Qaror**: ötmagan hujjat çetga olinadi, qolganlari ötadi, u oxirida qayta sinaladi (`runRepost`, siljiş bölmaguniça).
  Tekşiruv har safar işlaydi. Rad etilgan variantlar: (a) `non_negative` ni qayta ötkazişda öçiriş - haqiqiy xatoni
  yaşiradi; (b) hujjat vaqtini avtomatik suriş - foydalanuvçi hujjatini jimgina özgartiradi. Örniga `late` ogohlantirişi.
- **Oqibati**: `late` hujjat oxirida ötkazilgani uçun FIFO tannarxini öşa paytda qolgan partiyadan oladi. Vaqti
  tuzatilib qayta ötkazilsa, tannarx tartib böyiça hisoblanadi.
- **Bajariliş sahifaga bog'liq emas**: sörov konteksti tana öqilgaç işlatilmaydi. Birinçi qoralamada faqat ötkaziş
  himoyalangan, navbatni tozalaş esa sörov kontekstida qolgan edi: sahifa yopilsa hujjatlar ötardi, buzilgan sana belgisi
  esa öçmasdi va xato yutilardi. `WaitRepost` yopilayotgan dasturda 10 daqiqagaça kutadi; jarayon majburan öçirilsa
  navbat bazada qoladi va «Davom etiş» bilan tugatiladi.
- Bir vaqtda bitta işga tuşiriş (`repostBusy`) - server jarayoni içida; bitta PostgreSQL bazaga bir neça server ulansa
  himoya yöq.
- Bekor bölmagan hujjat (masalan sanasi yopilgan davrda) `failed_list` da `posted: true` bilan: u ötkazilgan holda qoladi.
- Testlar: `api/repost_test.go`, `standalone/repost_shutdown_test.go`, `internal/uitest` `TestUI_Repost`. AGENTS.md - 60-qoida.

## Guruhlab ötkaziş xulosasi (2026-12-26, 0.58)

Hodisa: röyxatda 10 ta hujjat belgilandi, 7 tasi avvaldan ötkazilgan edi. Ekranda "Bajarilmadi: 7" va texnik matn çiqdi,
foydalanuvçi hujjatlarim buzilgan deb öyladi.

- **Qaror**: tuzatiş faqat interfeysda (`runAll`, `groupReason`, `groupResult`), server API şartnomasi özgarmadi. Kerakli
  holatdagi hujjat serverga yuborilmaydi; röyxat oçilgandan keyin boşqa odam ötkazgan bölsa (`already_posted`,
  `not_posted`) - bu ham xato emas.
- **Sabab matni**: `insufficient_stock` da ölçov nomlari server matnidan ajratiladi (`shortageReason`) va foydalanuvçining
  öz huquqi bilan nomga aylantiriladi; registr unga körinmasa - umumiy "Qoldiq yetarli emas". Rad etilgan variant -
  javobga yangi maydon qöşiş: API şartnomasi özgarardi.
- Xulosa `state.groupResult` da: röyxat qayta çizilganda ham, xato hujjatni oçib qaytganda ham turadi.
- Test: `internal/uitest` `TestUI_GroupPostMixed`. AGENTS.md - 61-qoida.

## Ketma-ketlik belgisi faqat tartibga bog'liq registrda (2026-12-26, 0.58)

Hodisa: mijozda faqat kassa hujjatlari va kirim bor, sotuv yöq, lekin banner qayta ötkazişni söradi. Mijoz bazasi nusxasida
eski qoida 283 hujjatning 282 tasiga belgi qöyişi mumkin edi, yangi qoida - birortasiga ham emas.

- **Qaror (Ibrohim)**: avtomatik qoida + YAML kaliti. `lock_by` allaqaçon "skript guruhdagi hamma qatorni öqib tanlaydi"
  degan maʼnoni beradi (AGENTS 3), şuning uçun u FIFO belgisi böldi va eski konfiguratsiyalar ham özgarişsiz işlaydi.
  Qölda: `sequence: true|false` (`metadata.RegisterDef.SequenceRule`).
- **Rad etilgan**: (a) faqat YAML kaliti - yangilanmagan konfiguratsiyada FIFO ogohlantirişi jimgina yöqolardi;
  (b) skript öqigan qoldiqlar böyiça - "kassada pul yetadimi" tekşiruvi ham öqiş, kassa yana belgi qöyardi, undan
  taşqari öqişlarni saqlaş uçun yangi jadval kerak bölardi.
- **Çiqim uçun ikkinçi şart**: orqa sanali sotuv keyin kelgan partiyadan olgan bölsa ham belgi qöyiladi. Usiz oy yopiş
  partiya qoldig'i öşa oyda manfiy ekanini sezmasdi.
- **Bekor qiliş**: kirim bekor qilinsa faqat şu partiyaning özidagi keyingi harakat, çiqim bekor qilinsa guruhdagi keyingi
  çiqim hisobga olinadi. Öçirişga belgilaş ham şu yöldan ötadi.
- **Provodka belgi qöymaydi**, kalit ham berilmadi. Oqibati: `ledger_balances` ni `as_of` bilan öqib yozadigan hujjat
  (hisobdan hisobga köçiriş) orqa sanali provodkadan keyin eskirsa, ogohlantiriş yöq. Kerak bölsa alohida qaror.
- Savdo: `CurrencySettlements` ga `lock_by: [counterparty, currency, org]` qöşildi - sotuv bo'nakni, tölov qarzni öqiydi,
  avval ular turli qulfda edi. `CurrencyCash` `true`, çunki qayta baholaş uning qoldig'ini öqiydi.
- Belgi endi sörov kontekstiga bog'liq emas (`context.WithoutCancel`): ötkaziş yozilgan, belgi esa qolib ketmasin.
- Test: `api/sequence_test.go` (SQLite + PostgreSQL). AGENTS.md - 62-qoida.

## Xato xabarlari tuzilgan maʼlumotdan (2026-12-26, 0.58)

Hodisa: guruhlab ötkazişdan taşqari hamma joyda foydalanuvçi "posting: CashOut", UUID, "header maydoni" ni körardi, çunki
interfeys sarlavhaga serverning texnik matnini qöşardi (`DETAIL_CODES`).

- **Qaror (Ibrohim)**: `error` va `code` özgarmaydi, yonida `info` (`api/errinfo.go`). Matnni bitta `explainError`
  (`api/ui/app.js`) tuzadi. Şu bilan "Röyxatda guruhlab ötkaziş xulosasi" bölimidagi "javobga yangi maydon qöşiş rad
  etilgan" degan band bekor: server matnini regexp bilan öqiş har yangi joyda takrorlanardi.
- **Qatlamlar**: sabab tipli xato bilan yuqoriga çiqadi (`storage.ShortageError`, `PeriodLockedError`, `SequenceError`,
  `document.FieldError`, `LaterDocumentError`), matni `Err` da - eski matnlar bayt darajasida bir xil. Tipni JSON'ga
  faqat `api` aylantiradi.
- **Huquq**: `info` foydalanuvçi huquqi bilan filtrlanadi (registr öqiş, qator çeklovi, `hidden_fields`, ölçov maʼlumotnomasi).
  Matnda körinmaydigan obyekt nomi bölsa `restricted` - interfeys texnik matnni taşlab, faqat kodni körsatadi, "Xato haqida
  xabar beriş" ham. **Çegara**: JSON'dagi `error` ning özi özgarmagani uçun API orqali bevosita çaqirgan yoki brauzer
  asboblarini oçgan foydalanuvçi uni köra oladi. Yopiş uçun `error` ni ham özgartiriş kerak - alohida qaror.
- **Maydonni belgilaş**: brauzer tekşiruvi elementni özi beradi (`err.el`), server xatosi `slot.locate` orqali topiladi.
  Böş qatorlar serverga yuborilmaydi, şuning uçun qator raqami ekrandagisiga qayta hisoblanadi.
- **Qamrab olinmagan**: Konfigurator (dasturçi ekrani), rejali vazifalar jurnali, 1C va bazalar almaşuvi, zaxira va BI
  sozlamalari sahifalari - u yerda administratorga texnik matn körinadi.
- Test: `internal/uitest/errors_test.go` (17 ta xato holati va hamma kod, 4 tilda), `api/errinfo_test.go` (SQLite + PostgreSQL).
  AGENTS.md - 63-qoida.

## Ixtiyoriy bölgan maydon va eski NOT NULL (2026-12-26, 0.58.1)

Hodisa: GishtZavod'da `CashOut.counterparty` va `flow_item` ixtiyoriy qilingan, eski bazada ustun NOT NULL qolgan: böş
kontragent bilan saqlaş "NOT NULL constraint failed" berardi. `relax_column` faqat sxemadan olib taşlangan ustunlarga qarardi.

- **Qaror**: `staleNotNull` (ikkala backend, `migrate_orphans.go`) bitta aylanişda ikki xil ustunni topadi: sxemada yöq
  (avvalgidek) va sxemada ixtiyoriy (`optional_column`). Mezon - DDL generatori bergan taʼrifda NOT NULL yöqligi, alohida
  qoida yozilmagan. Faqat maʼlumotnoma, hujjat va tabel qismi; registr tuzilmasi migratsiya qamrovidan taşqarida.
- **Versiyasi teng baza**: 0.58.0 gaça moslaştirilgan bazada versiya allaqaçon yangi, moslaştiriş qayta işlamaydi. Şuning
  uçun `RelaxOptionalColumns` har oçilişda tekşiradi; topilsagina `.exe` avval zaxira oladi. Server (`irmoq run`) zaxira
  olmaydi: amal bitta tranzaksiyada va maʼlumotga tegmaydi.
- **Teskari yönaliş**: ixtiyoriydan majburiyga qaytarilsa baza özgarmaydi - böş qiymatli eski qatorlar bölişi mumkin,
  majburiylikni dastur tekşiradi.
- **Xabar**: `storage.NotNullError` jadval va ustunni beradi, `columnField` uni maydonga aylantiradi. Bu himoya qatlami:
  baza qölda özgartirilgan bölsa ham foydalanuvçi maydon nomini köradi. Registr ustuni hozirça umumiy matnda qoladi.
- **`[hidden]`**: `display` berilgan har sinf atributni bosardi va har safar alohida qoida yozilardi (15 ta), `.ref-field`
  va `.img-input` da unutilgan edi. Endi bitta umumiy `[hidden] { display: none !important; }`.
- **Çegara**: ötkazilgan (yopiq) hujjatda `visible_when` avvaldan qöllanmaydi, hamma maydon körinadi.
- Test: `storage/*/migrate_optional_test.go`, `standalone/optional_field_test.go`, `api/errinfo_notnull_test.go`,
  `internal/uitest/visible_test.go`.

## Qayta ötkaziş: töxtatib turiş va tor navbat (2026-12-26, 0.59)

Asos: 1C bilan 65 vaziyat böyiça soliştirma (F4, F7). Qayta ötkaziş avval bekor qiladi, keyin ötkazadi; orada `repostBusy`
faqat ikkinçi qayta ötkazişni tösardi. Test eski kodda körsatdi: navbatdagi sotuvni oddiy PUT özgartirardi, belgilaş esa uni
navbatdan jimgina çiqarardi, taqiqlaş sanasi özgarsa hammasi ötmay qolardi.

- **Töxtatiş** (`api/postgate.go`): oddiy amallar birga, qayta ötkaziş yolg'iz. Foydalanuvçi sörovi darhol rad etiladi, fon işi
  kutadi (`noGateWait` bor-yöqligi). Kutiş tranzaksiyadan oldin, aks holda SQLite'da qayta ötkazişning özi töxtab qolardi.
  Hujjat ötkazadigan işlov yozişdan oldin tekşiriladi: yaratilib, ötkazilmay qolgan hujjat bölmasin. Almaşuvda xabar tuziş
  ham: aks holda boşqa bazaga vaqtinça bekor qilingan holat ketardi.
- **Rad etilgan**: hujjatni öz joyida qayta ötkaziş (1C kabi) - skript qoldiq öqişlari hujjatning öz harakatlarini çiqarib
  taşlaşi kerak, katta qayta yoziş (0.56.0 da ham şu sabab). Bir neça server uçun bazadagi qulf - hozir ehtiyoj yöq.
- **Tor navbat** (`metadata/docsequence.go`): registrga yozişi eʼlondan maʼlum, öqişi esa faqat skriptda. Matn tekşiriladi
  (skript, kengaytma, modullar; izohlarsiz). Birinçi qoida `query` sözining özini ham şubha deb olgan edi: G'işt zavodida 31
  hujjatdan 30 tasi navbatda qolardi, foydasi bölmasdi. Endi faqat sörov matnida tartibli registr yoki `Ledger.` bölsa.
- **Yönaliş**: ortiqça qayta ötkaziş faqat vaqt oladi, tuşib qolgan hujjat esa eskirgan tannarx bilan qoladi - şuning uçun
  noaniq holat (özgaruvçi nomli registr, provodka qoldig'i, davr yopuvçi hujjat) navbatda.
- **Çegara**: qiymati tartibli hujjatdan keladigan oddiy registrni (masalan tannarx summasi) öqiydigan hujjat navbatga
  kirmaydi - registrga `sequence: true` yoziladi, bu 62-qoidadagi talabning özi.
- Test: `api/repost_gate_test.go` (SQLite + PostgreSQL), `metadata/docsequence_test.go`, `internal/uitest/repost_pause_test.go`.
  AGENTS.md - 60 va 62-qoidalar töldirildi.

## Sanagaça tiklaş va belgini qölda olib taşlaş (2026-12-26, 0.59)

Soliştirmadagi F5 va F11. Taklif avval "faqat şu sanada töxtasin" edi; kod öqilganda bu notögri tannarx berişi maʼlum böldi:
keyingi hujjatlar ötkazilgan holda qoladi, FIFO skripti esa JORIY qoldiqni öqiydi.

- **Qaror**: `posting.Input.BalancesUpTo` (`posting/upto.go`). Qoldiq öqişlari va `non_negative` çegaragaça köradi - Engine va
  Tx örami bilan, `storage/` özgarmadi. Çegaraning özi yetadi (har hujjat sanasi emas): navbatdagi keyingi hujjatlar bekor
  qilingan, demak köriniş töliq qayta ötkazişdagi bilan bir xil. Test buni öramsiz yiqiladi.
- **Sörov**: `query.run` ga çegara qöyib bölmaydi (matn muallifniki). Tartibli registrning joriy qoldig'ini sanasiz öqiydigan
  hujjat navbatda bölsa - heç narsa bekor qilinmasdan rad etiladi. Provodka sörovlari tekşirilmaydi: ular davr bilan yoziladi.
- **Belgi**: boşida yöq bölsa qöyilmaydi (keyingilarining natijasi ham özgarmagan), bor bölsa çegaradan keyingi birinçi
  hujjatga suriladi. Töxtagan navbat davom ettirilsa doim suriladi: orada nima özgargani nomaʼlum.
- **Oraliq holat**: sanagaça tiklangandan keyin bitta partiyaning joriy qoldig'i vaqtinça manfiy bölişi mumkin (fevral sotuvi
  hali eski partiyada). Belgi şuni bildiradi, qolgani qayta ötkazilgaç yöqoladi.
- **Belgini olib taşlaş**: oy yopişni töxtatib turgan, lekin farqi qabul qilingan holat uçun. Izi `repost_cleared` da, oxirgisi.
- Test: `api/repost_to_test.go` (SQLite + PostgreSQL), `internal/uitest/repost_to_test.go`. AGENTS.md - 60-qoida.

## Oy yopişdan qayta ötkazişga yöl va jadval böyiça tiklaş (2026-12-26, 0.59)

Soliştirmadagi F10. Oy yopiş hujjati ketma-ketlik buzilganda rad etilardi, lekin nima qiliş kerakligi aytilmasdi.

- **Havola** (`err.action`, `api/ui/app.js`): xato maʼlumotidan (`info.sequence_to`) tuziladi, faqat administratorga - qayta
  ötkaziş huquqi faqat unda. Rad etilgan variant: oy yopişning özi qayta ötkazsin - uzoq amal foydalanuvçi sörovisiz boşlanardi.
- **Jadval**: yangi `kind` emas, `scheduled_job` ga `action: repost`. Özi yoqilmaydi: qayta ötkaziş paytida boşqalar hujjat
  ötkaza olmaydi, vaqtni konfiguratsiya muallifi tanlaydi. Tugma va iş bitta `execRepost` dan ötadi.
- Test: `api/repost_job_test.go`, `metadata/scheduled_action_test.go`, `internal/uitest/repost_link_test.go`.

## Tahrir ketayotgan hujjat himoyasi (2026-12-26, 0.59)

Soliştirmadagi C5. `api/docgate.go`: tahrir hujjatni yolg'iz oladi, oddiy amallar (saqlaş, ötkaziş, bekor qiliş, belgilaş,
bosqiç, almaşuv) rad etiladi, `GET` kutadi. Test eski kodda körsatdi: orada qöyilgan öçiriş belgisi tahrirni ham, eski
holatni tiklaşni ham yiqitardi va hujjat ötkazilmay qolardi.

- **Rad etilgan**: hamma ötkazişni şu paytga töxtatiş (qayta ötkaziş kabi) - har tahrir hammani kutdirardi.
- **Çegara**: tahrir paytida QOLDIQ ham bir necha millisekund oraliq holatda: şu tovarni sotayotgan boşqa hujjat notögri rad
  etilişi yoki öşa qoldiqni olib qöyişi mumkin (unda tahrir eski holatga qaytadi). Töliq yeçim - bitta tranzaksiya, alohida iş.
- Test: `api/doc_busy_test.go` (SQLite + PostgreSQL).

## Qoralamalarni davr va tur böyiça ötkaziş (2026-12-26, 0.59)

Soliştirmadagi G3 va G4. `api/bulkpost.go`: fon işi (`startBgJob`, işlov va eksport bilan umumiy ombor), har hujjat odatdagi
`postStoredCtx` orqali, ruxsat - faqat administrator.

- **Faqat qoralamalar**. Ötkazilganlarni qayta ötkaziş ketma-ketlikni tiklaş sahifasida («Hamma hujjatlar», «Sanagaça»): u
  yerda teskari tartibda bekor qiliş, qoldiq çegarasi va töxtagan navbat bor, bu yerda takrorlansa ikki xil qoida bölardi.
- **Tur tanlaş majburiy**, sukut böyiça heç narsa belgilanmagan: oy yopiş kabi hujjat bilmasdan ötib ketmasin.
- **Bekor qiliş hujjatlar orasida**: boşlangani oxirigaça boradi, ötganlari ötkazilgan holda qoladi va natijada sanaladi.
- Röyxatdagi guruhlab ötkaziş brauzerda qoldi: u yerda har hujjatning savoliga javob beriladi (`post_question`).
- Test: `api/bulkpost_test.go` (SQLite + PostgreSQL), `internal/uitest/bulkpost_test.go`.

## Bekor qiliş tösig'i 62-qoida böyiça (2026-12-26, 0.59) - 2026-09-05 va 2026-12-20 qarorlari qayta körildi

Soliştirmadagi E3 vaziyati. **Qaror (Ibrohim, 2026-12-26)**: oddiy bekor qiliş va öçirişga belgilaş ham oçilsin. 0.56.0 da
faqat tahrir uçun oçilgan edi, unda 62-qoida (tartibga bog'liq registr) yöq edi.

- **Qoida** (`document.laterBlocks`): keyingi harakat faqat tartibga bog'liq qoldiq registrida tösiq, u yerda ham avvalgidek
  qoldiqni kamaytiradigan bekor qilişda. Provodka va aylanma registr - hech qaçon.
- **Istisno**: qoldiq registri resursida `non_negative` yozilmagan bölsa eski tösiq qoladi. Aks holda mavjud konfiguratsiya
  yangilanişi bilan minusdan himoyasini jimgina yöqotardi (`configs/korxona` şunday).
- **Çegara** (62-qoidadagi bilan bir xil): provodka qoldig'ini sanaga köra öqib yozadigan hujjat eskirsa, ogohlantiriş yöq.
- `storage.Tx.HasLaterLedgerEntry` endi çaqirilmaydi; interfeysdan olib taşlaş alohida iş.
- Test: `api/unpost_rule_test.go` (SQLite + PostgreSQL), `document/document_test.go`.

## Operativ vaqt va bir xil vaqtdagi tartib (2026-12-26, 0.59)

Soliştirmadagi B2 va B3. **Qaror (Ibrohim, 2026-12-26)**: bugungi hujjat vaqti ötkaziş paytiga qöyiladi; orqa sanaliga
tegilmaydi. 0.56.2 da rad etilgani boşqa narsa edi: qayta ötkazişda vaqtni avtomatik suriş.

- `Server.operativeMoment`: faqat `interactive` sörov, sana bugun, hujjat birinçi marta (yoki bekor qilingandan keyin)
  ötkazilmoqda. Boşqa dastur yuborgan hujjatning vaqti haqiqiy hodisa vaqti - özgarmaydi. Davr yopuvçi hujjat - davr oxirida.
- **Bir soniyada bir neça hujjat**: keyingisi +1 soniya (1C kabi), aks holda guruhlab ötkazilganlar yana bir xil vaqtda
  qolardi. Köp hujjat birdan ötsa vaqt biroz oldinga ketadi, kun almaşsa - joriy vaqt. Server jarayoni içida.
- **Tartib**: navbat (sana, birinçi harakat id'si). 0.56.1 da harakat id'si rad etilgani bekor qiliş TÖSIG'INI yeçiş uçun edi
  (hujjatning turli registrlardagi tartibi); bu yerda har hujjatga bitta qiymat - eng kiçigi - olinadi, tösiq esa navbatda yöq.
  Hujjat id'siga ötiş (1C «moment») rad etildi: kirimdan oldin yaratilgan, keyin ötkazilgan sotuv kirimdan oldinga tuşardi.
- **Oçiq qoldi (B4)**: orqa sana bilan kiritilgan hujjatga soat qoidasi (kun oxiri) - alohida taklif, qaror yöq.
- Test: `api/operative_time_test.go`.

## Orqa sanali çiqimda ogohlantiriş (2026-12-26, 0.59)

Hodisa: GishtZavod'da uçta tölov soat 10 da, hisobga pul kelgan köçiriş esa öşa kuni 15:45 da yozilgan. Joriy qoldiq
yetgani uçun ular jim ötgan, xato faqat qayta ötkazişdagi `late` röyxatida bilingan.

- **Qaror (Ibrohim)**: hujjat ötadi, foydalanuvçi ogohlantiriş oladi. Rad etiş yoki YAML kaliti kerak bölsa - alohida qaror.
- **Qayerda hisoblanadi**: ötkaziş tranzaksiyasida, joriy qoldiq tekşiruvidan keyin, xuddi şu kalitlar va `unless` bilan
  (`storage.PastShortages`, `BalanceQuery.AsOf`). Yangi YAML kaliti ham, yangi jadval ham yöq. Bugungi hujjatda qöşimça
  sörov ketmaydi. Aynan şu vaqtdagi kirim hisobga olinadi (`period <= sana`).
- **Kim söraydi**: `CheckPast` ni foydalanuvçi yöllari yoqadi - ötkaziş, ötkazilgan hujjatni tahrirlab saqlaş, işlov. Bazalar
  almaşuvi va 1C'dan yuklaş yoqmaydi (öqiydigan odam yöq), `api/repost.go` ga tegilmagan.
- **Javob**: `error` emas, `warnings: [{code, info}]`; `info` - xatolardagi bilan bir xil (63-qoida), şuning uçun matnni öşa
  `shortageText` tuzadi. Yaşirin registrlar bitta `restricted` yozuviga yig'iladi, aks holda nomsiz ham neçtaligi bilinardi.
- **Rad etilgan**: `user_message` kanali (`X-Irmoq-Messages`) - u tayyor matn taşiydi, til va huquq filtri yöq.
- **Çegaralar**: (a) bugungi hujjat tekşirilmaydi, ertalabki çiqim kunduzgi kirimdan oldin tursa ham; (b) faqat hujjatning öz
  sanasi köriladi: orqa sanali çiqim öz kunida yetsa-yu, undan KEYINGI hujjatni yetmaydigan qilsa, bu aytilmaydi; (c) kirim
  bekor qilinsa yoki sanasi keyinga surilsa, undan oldingi çiqimlar qayta tekşirilmaydi (0.63.2 da tekşiriladi: "Kirim
  olib qöyilganda oldingi sanalardagi minus").
- Test: `api/pastshortage_test.go` (SQLite + PostgreSQL), `TestUI_PastShortage` (4 tilda). AGENTS.md - 64-qoida.

## Ötkaziş huquqining bölaklari (2026-12-26, 0.59)

Asos: 1C bilan soliştirma (I1). `post` ötkaziş, bekor qiliş, ötkazilganni özgartiriş va orqa sanani birga berardi. Rejada
uçta yangi amal bor edi: `unpost`, `edit_posted`, `backdate`, rolda yozilmasa `post` uçalasini ham beradi.

- **Törtinçi amal - `post_only`**: rejadagi qoida bilan eng kerakli holatni ("ötkazsin, boşqa hech narsa qila olmasin")
  yozib bölmasdi: bölaklar yozilmasa hammasi beriladi. "Bittasi yozilsa qolgani yopiladi" degan yöl rad etildi: şunda
  huquq qöşiş boşqasini olib qöyardi, bir neça rol va `"*"` birlaşganda natija oldindan bilinmasdi. Endi huquqlar
  avvalgidek faqat qöşiladi: `post` = `post_only` + `unpost` + `edit_posted` + `backdate`.
- **Jim qolmaydi**: `post` yonida bölagini yoziş va `"*"` da `post` turganda obyektda `post_only` yoziş - sxema xatosi.
  Ikki alohida rol bunday tekşirilmaydi: foydalanuvçiga ular ataylab birga berilişi mumkin.
- **`backdate` va hujjat sanasi**: ötkazişda hujjat sanasi ham, sörovdagi `period` ham tekşiriladi; tahrirda eski sana ham,
  yangisi ham (keçagini bugunga suriş keçagi harakatlarni yöq qiladi). Bekor qilişga `backdate` kerak emas: unga `unpost`
  alohida beriladi, eski davrni esa taqiqlaş sanasi yopadi.
- **Topilgan teşik**: `write` bor, `post` yöq foydalanuvçi ötkazilgan hujjatni belgilab, amalda bekor qilardi. Tekşiruv
  `document.WithUnpostCheck` orqali bazadagi joriy yozuv bilan qilinadi, holat özgarsa versiya töxtatadi.
- **1C'dan yuklab ötkaziş**: davr orqa sanadan boşlansa boşida rad etiladi, hujjatlar yarmi ötmay qolmasin.
- **Çegaralar**: (a) işlov (`run`), almaşuv va reglament işi tekşirilmaydi - ularning öz ruxsati bor, lekin kassirga hujjat
  ötkazadigan işlov berilsa u orqa sanani çetlab ötadi; (b) "bugun" - server kompyuteri kuni; (c) ötkaziş huquqi bor odam
  qoralama sanasini bemalol özgartiradi, çeklov faqat ötkazişda.
- Test: `metadata/role_post_test.go`, `api/postrights_test.go` (SQLite + PostgreSQL), `internal/uitest/rights_test.go`
  (4 tilda). AGENTS.md - 65-qoida.

## Rol taqiq sanasi (2026-12-26, 0.59)

Soliştirmadagi H1. Umumiy sana qoladi, uning ustiga rol sanasi (`storage/rolelock.go`), ikkisidan keyingisi işlaydi.

- **Qoida, sana emas**: "operatorga keçagi kun" belgilangan sana bölsa, uni har kuni qölda suriş kerak bölardi. Şuning
  uçun turlar: `date`, `days` (N kun oldin), `month` (ötgan oy oxiri). `month` ga muhlat (`n`) qöşildi: usiz boş hisobçi
  28-fevral sanali oy yopiş hujjatini martda ötkaza olmasdi - öz roli yopib qöyardi.
- **Joyi - bazadagi sozlama** (`lock_date_roles`), rol YAML'i emas: bu işlaş tartibi, uni administrator har oy
  özgartiradi, konfiguratsiya esa mijozlar uçun bir xil. Umumiy sana ham şunday saqlanadi.
- **Tekşiruv joyi**: foydalanuvçi rollari ctx'da (`withPrincipal`), `CheckPeriodLock` özi hisobga oladi. Şunda 10 dan ortiq
  çaqiruv joyi özgarmadi va tranzaksiya içidagi qayta tekşiruv ham işlaydi. Sozlama kaliti `GuardedSetting` da.
- **Bir neça rol**: sanasi borlaridan eng erta sana. Huquqlar qöşilgani kabi, boş hisobçi va operator roli birga bölsa
  boş hisobçiniki qöllanadi. Sanasi yöq rol esa hisobga olinmaydi: aks holda operatorga yordamçi rol berilsa taqiq
  sezilmasdan yöqolardi.
- **Erta sana**: yangi belgilangan kun umumiydan erta bölsa rad etiladi (u heç narsani oçmaydi). Umumiy sana keyin ötib
  ketsa (oy yopildi) rol qoidasi qoladi, sahifa "umumiy sana işlaydi" deb körsatadi.
- **Davrni qayta oçiş**: yopuvçi hujjatni bekor qilişda umumiy sana tekşirilmaydi (u şu hujjatniki), rol sanasi - ha.
- **Çegaralar**: (a) administrator, reglament işi, almaşuv va umumiy qayta ötkaziş faqat umumiy sanani köradi;
  (b) 65-qoidadan farqli, foydalanuvçi işga tuşirgan işlov ham rol sanasiga böysunadi: bu huquq emas, davr himoyasi;
  (c) "bugun" - server kompyuteri kuni; (d) bölim yoki hujjat turi böyiça alohida sana yöq (1C'da bor).
- Test: `storage/rolelock_test.go`, `api/rolelock_test.go` (SQLite + PostgreSQL), `internal/uitest/rolelock_test.go`
  (4 tilda). AGENTS.md - 66-qoida.

## Ötkazilmaydigan hujjat turi (2026-12-26, 0.59)

Soliştirmadagi A4 (1C «Проведение: Запретить»). Rejada: "skript va registr röyxati bölmagan hujjatda tugmalarni
körsatmaslik".

- **Rejaga qöşilgan şart**: konfiguratsiyaning biror fayli hujjatning `posted` maydoniga qarasa, tugma qoladi. Harakatsiz
  "Buyurtma" ötkazilgan bölsagina hisobotga kirsa, platforma yangilangaç uni ötkazib bölmay, hisobot böşab qolardi
  (AGENTS 18, 19). Matnlar sxema xeşi yig'ilayotganda birga olinadi (`schemaTexts`), alohida öqilmaydi. Tekşiruv qöpol:
  izohdagi `posted` ham hisobga olinadi - xato faqat ortiqça tugma tomonga.
- **`posting: true|false`** - xulosa adaşsa. `false` bilan harakat, davr yopiş, taşqi çaqiruv, kelişuv yoki kassir ekrani
  birga bölsa - sxema xatosi.
- **Belgi ham olindi**: tugma yöq, lekin "Qoralama" yozuvi qolsa, foydalanuvçi nima qilişini bilmasdi.
- **Server tekşirmaydi**: bunday hujjatni ötkaziş zararsiz, API mijozlari esa buzilmasin.
- Test: `metadata/docposting_test.go`, `TestUI_NotPostable`. AGENTS.md - 67-qoida.

## Kim tahrirlayapti (2026-12-26, 0.59)

Soliştirmadagi D6 (1C "Объект заблокирован"). Rejada: "forma oçilganda «hozir falonçi tahrirlamoqda» ogohlantirişi, jonli
hodisalar kanali orqali".

- **Blokirovka emas**: 1C'da birinçi özgariş obyektni qulflaydi, brauzerda esa yopilib qolgan noutbuk hujjatni hamma uçun
  soatlab qulflab qöyardi va uni oçadigan alohida huquq, sahifa kerak bölardi. Himoya avvalgidek versiya tekşiruvida.
- **Yöl-yölakay topildi**: soliştirmada "ikkinçi odam xato oladi" deyilgan, qoralamada esa forma versiyani yubormasdi va
  keyin saqlagani birinçisining işini bildirmay öçirardi. `document.UpdateAt` va PUT dagi ixtiyoriy `version` şuni yopadi.
  Ixtiyoriy: taşqi dasturlar versiyasiz yozadi. Yangi versiya javobda qaytadi (`PUT`, `.../state`), aks holda ötkaziş rad
  etilib forma oçiq qolganda odam öz saqlaganidan keyin "boşqa kişi özgartirdi" degan yolg'on xato olardi.
- **Qaçon**: forma oçilişida emas, birinçi özgarişda (1C ham şunday). Köriş uçun oçgan odam heç kimni çalg'itmaydi.
- **Joyi - jarayon xotirasi** (`liveHub`), jadval emas: yozuv bir neça daqiqalik, server töxtasa oqimlar ham uziladi va
  brauzer qayta ulanganda holatini özi yana yuboradi.
- **Kalit - foydalanuvçi + brauzer yorlig'i**: bitta yorliqda bitta forma, şuning uçun boşqa hujjatga ötiş avvalgisini
  özi boşatadi va röyxat öspaydi. Nom kalitda, begona yorliq belgisini yuborib boşqaning yozuvini öçirib bölmaydi.
- **Uziliş**: oqim uzilsa 15 soniya kutiladi (F5, wifi). F5 da sahifa `leave` ni özi yuboradi, aks holda odam özining
  "eski oynasi" haqida ogohlantiriş körardi.
- **Huquq**: marşrut hujjatni yoziş huquqi va yozuvga kirişni talab qiladi, hodisa faqat şu hujjat formasi oçiq
  yorliqlarga boradi - begona qatorni kim tahrirlayotgani oşkor bölmaydi.
- **Çegaralar**: (a) bitta server (jonli hodisalar kabi); (b) kompyuter birdan öçsa, uziliş keyingi pingda (25 s va
  undan köproq) bilinadi; (c) maʼlumotnoma va topşiriqda yöq, ularda "yozuv özgardi" xabari qoladi; (d) işlov va boşqa
  dasturlar hujjatni özgartirsa bu yerda körinmaydi.
- Test: `api/editing_test.go` (SQLite + PostgreSQL), `TestUI_Editing` (ikki brauzer, 4 tilda). AGENTS.md - 68-qoida.

## Röyxat tepasi va hujjat tugmalari (2026-12-26)

**Qaror (Ibrohim)**: röyxatlar tepasi 1C tartibida, hamma dasturda bir xil - platforma darajasida.

- `listHead(title, kicker, {left, right, more})` (`api/ui/app.js`): tört röyxat (hujjat, maʼlumotnoma, topşiriq, jurnal)
  uçun bitta joy. Yangi buyruq qöşilsa: har kuni kerak - `left`, boşqasi - `more` («Yana»).
- Sanagiçlar (`docCounters`) 1C da yöq, lekin qoldirildi: holatning yagona filtri endi şu. Sonlar olinmasa (ruxsat) sonsiz çiziladi.
- `wireAutoFilter`: filtr darhol qöllanadi. Klaviaturada yozilayotgan sana kutadi: brauzer har raqamda `change` yuboradi.
- `form_actions: both`: pastki qator `showWhenLong` bilan faqat hujjat ekranga siğmaganda. Sababi: qisqa hujjatda takror edi.
- Test: `internal/uitest/listhead_test.go`, `formactions_test.go`.

## Guruhlab ötkaziş xabari ekran pastida (2026-12-26, 0.59)

Ibrohim: "bu xatolik xabari notögri joyda bölib qolmadimi?" Variantlar maket bilan körsatildi
(`Xabar_joyi_tahlili.html`: tepada ingiçka satr, pastda panel, qatorning özida, alohida oyna), "Б" tanlandi.

- **Nega pastda**: 1C'da xabarlar paneli formaning pastida oçiladi. Tepadagi xulosa ekranning tahminan çoragini olib, jadvalni
  surardi, sababi esa qatordan uzoqda edi. 1C standarti (std585): panelda - xatolar, xabar xato joyga bog'lanadi.
- **`position: sticky`, `fixed` emas**: panelning sahifa oxirida öz joyi bor, şuning uçun oxirgi qatorlar uning tagida
  qolib ketmaydi va eni jadvalga özi moslaşadi. Balandligi ekranning 30 foizidan oşmaydi, içida aylanadi.
- **Tugmalar buyruqlar qatorida doim turadi** (yuqoridagi "Röyxat tepasi" qarori): belgilaşning özi ham jadvalni surmaydi.
- **Belgilangan holda qoladi** faqat qayta uriniş maʼnoli bölganlari: ötmaganlari va qayta ötkaziş tufayli navbati
  kelmaganlari. Savolga "Yöq" deyilgan va öçirişga belgilangani - yöq.
- **Panel holat bilan yangilanadi** (`groupSettle`): boşqa joyda tuzatilgan hujjat özi çiqadi. Şu sahifada körinmagan
  hujjatning xabari qoladi: u haqda heç narsa maʼlum emas.
- Test: `TestUI_GroupPostMixed` (jadval joyi, belgilar, 4 til), `TestUI_RepostPause`. AGENTS.md - 61-qoida.

## Belgilanganlarni öçiriş: havolalar töliq (2026-12-26, 0.59)

Soliştirmadagi A7 ("Удаление помеченных объектов"). Jadvalda "yöq, yozuv bazada qoladi" deyilgan, aslida sahifa 0.39 dan
beri bor edi (B39), lekin topiş qiyin va tekşiruvi töliq emas edi. Yangidan yozilmadi, kamçiliklari yopildi.

- **Topilgan xatolar** (avval yiqiladigan test bilan körsatildi): xususiyat qiymatidagi (JSON) va `Document.*` ölçovidagi
  havola tekşirilmasdi, u yerda FK ham yöq, natijada yozuv jimgina öçib, uzilgan havola qolardi. Konstanta, buxgalteriya va
  hisob-kitob registri rekvizitlari ham tuşib qolgandi, lekin ularni FK uşlardi (foydalanuvçi bazaning texnik xatosini körardi).
- **Bitta röyxat** (`trashSites`) va uni DDL'dagi FK'lar bilan soliştiradigan test: keyingi yangi obyekt turi unutilsa test
  yiqiladi. FK'siz joylar uçun alohida tekşiruv.
- **Doira**: kontragent <-> asosiy şartnoma ikkalasi belgilangan bölsa ham öçmasdi. Endi birga öçadi: ixtiyoriy havola
  böşatiladi, keyin majburiy havolasi bori birinçi öçadi, hammasi bitta tranzaksiyada. Taşqaridan havola bölsa butun doira
  qoladi va rekvizitlari özgarmaydi.
- **Sabab aniq yozuv bilan**: 1C ham havola qiluvçi obyektlarni körsatadi. Har joydan beştagaça namuna, köpi "va boşqalar".
- **Nima qilinmadi**: (a) öz-özidan yoki jadval böyiça öçiriş (qaytarib bölmaydigan amalni odam özi bosadi); (b) tekşiruv va
  öçiriş orasida (millisoniyalar) FK'siz joyga yangi havola yozilişi mumkin, uni töliq yopiş tranzaksiya içida öqişni talab
  qiladi; (c) skript matnida yoki sozlamada satr sifatida yozilgan identifikator.
- Test: `api/trash_refs_test.go` (SQLite + PostgreSQL), `TestUI_TrashReasons`. AGENTS.md - 69-qoida.

## Orqa sanali hujjatning soati (2026-12-26, 0.59)

Soliştirmadagi B4 ("Operativ vaqt" bölimida oçiq qolgan edi). Ibrohim: "buni ham bajar"; namuna - 1C БП 3.0: sana qölda
almaştirilsa 12:00:00.

- **Standart 12:00:00**, rejadagi "şu kunning oxirgi hujjatidan keyin" emas: u serverdan sörov talab qiladi, ikki kişi bir
  paytda kiritsa baribir bir xil çiqadi va foydalanuvçi natijani oldindan bila olmaydi. Bir xil 12:00 da tartibni
  ötkaziliş ketma-ketligi hal qiladi (yuqoridagi "Tartib" bandi), yaʼni avval ötkazilgan avval turadi.
- **`time_of_day` hujjat turida**: kirim kun boşiga kabi qoida korxonaga bog'liq, Go'da qotirilmaydi (AGENTS 3). Umumiy
  (butun dastur uçun) sozlama qöşilmadi: ehtiyoj körinmadi.
- **Faqat formada**: boşqa dastur yuborgan vaqt - haqiqiy hodisa vaqti. Foydalanuvçi qöygan soat ham haqiqiy, unga tegilmaydi.
- **Maydondan çiqqanda** (yoki saqlaşda), har bosişda emas: yozib turgan paytda qiymat almaşsa brauzer yarim terilgan sonni
  yöqotadi.
- Davr yopuvçi hujjatda 23:59:59: 12:00 bölsa şu kunning ikkinçi yarmi yopilişdan taşqarida qolardi.
- Test: `metadata/daytime_test.go`, `TestUI_DocTimeOfDay`; bir vaqtdagi kirim va çiqim - `TestPastShortage_Post`. AGENTS.md - 70-qoida.

## Ketma-ketlik ölçov böyiça (2026-12-26, 0.59)

Soliştirmadagi F3: 1C da ketma-ketlikning ölçovlari bor va çegara har biri uçun alohida, bizda butun baza uçun bitta sana
edi. Ibrohim: "buni ham bajar".

- **Eʼlon qilinadi, taxmin qilinmaydi**: `sequence_by` registrda yoziladi. `lock_by` dan avtomatik olinsa, boşqa guruhni
  sörov bilan öqiydigan skript bor konfiguratsiyada hujjatlar jimgina tuşib qolardi. Tayyor konfiguratsiyalarga qöyilmadi.
- **Maʼnosi**: hujjat natijasi faqat özi harakat yozgan guruhlarga boğliq. Şartdan taşqaridagi öqişlar skript matnidan
  topiladi (`SequenceScopes`): sörov, özi yozmaydigan registr, provodka qoldig'i, navbatdagi boşqa hujjat yozgan maʼlumot
  registri. Bundaylari hamma guruhni boğlaydi - ortiqça ötkaziş faqat vaqt oladi.
- **Belgi**: `sequence_from` (eng erta sana) avvalgidek, unga oy yopiş tekşiruvi qaraydi. Yoniga
  `sequence_keys` - guruhlar, har biri öz sanasi bilan. Ikkalasi bitta tranzaksiyada, yolğiz qulf ostida yoziladi: parallel
  ötkazişda biri ikkinçisining guruhini öçirib yubormasin (test bilan tekşirildi). Mos kelmasa - butun baza.
- **Oy yopiş guruhga ajratilmadi**: taqiqlaş sanasi butun baza uçun bitta, bitta buzilgan ombor bölsa ham oy yopilmaydi.
- **Navbat sana tartibida kengayadi**: tegilgan hujjatning hamma guruhi öşa paytdan buzilgan hisoblanadi. Şuning uçun
  navbatdagi guruhlarning keyingi hujjatlari ham bekor qilingan böladi va skript kelajakdagi harakatni körmaydi.
- **Qayta ötkazilgan hujjat yangi guruhga yozib yuborsa** (qoldiq yetmay, boşqa ombordan oldi), belgi öşa guruhda qoladi
  va sahifa yana bir marta qayta ötkazişni taklif qiladi. Öz-özidan ikkinçi aylaniş qilinmadi: bu kam uçraydi.
- **Işonç**: `TestSQLite_SequenceBySame` tasodifiy hujjatlarda guruh böyiça va töliq qayta ötkaziş natijasini soliştiradi.
- Test: `metadata/sequenceby_test.go`, `api/sequence_by_test.go` (SQLite + PostgreSQL), `TestUI_RepostGroups`. AGENTS.md - 71-qoida.

## Yarim töldirilgan qoralama (2026-12-27, 0.60)

Soliştirmadagi A3: 1C da «Записать» majburiy maydonlarni tekşirmaydi, tekşiruv faqat ötkazişda; bizda esa bitta böş maydon
butun hujjatni saqlatmasdi. Ibrohim variant B ni tanladi: har hujjat turida alohida yoqiladi. Bu 1-bosqiç (server, baza,
forma); röyxat, çop şakli, hisobot va "asosida kiritiş" - 2-bosqiç (quyida).

- **Nega kalit, hammaga emas**: tayyor konfiguratsiyalarning hisobot va skriptlari majburiy maydon doim tölaligiga tayanadi.
  Kalitsiz hujjatda ustunlar ham, tekşiruv ham avvalgidek.
- **Nega sörovda alohida belgi** (`incomplete: true`): boşqa dastur maydonni unutib yuborsa, hujjat jimgina çala saqlanib
  qolmasin. Forma belgini faqat böş maydon bor bölganda yuboradi.
- **Bitta köriniş** (`DraftView`): saqlaş tekşiruvi, DDL va migratsiya şundan foydalanadi, şuning uçun "saqlaşda mumkin, bazada
  NOT NULL" farqi çiqmaydi. Sana, mantiqiy maydon, formula va hujjat turi (ПВХ) maydonlari böşatilmaydi.
- **Kalit öçirilsa ustunlar NOT NULL ga qaytmaydi**: bazada çala qoralamalar bölişi mumkin, qaytariş yo yiqilardi, yo
  maʼlumotni yöqotardi. Yangi yozuvlarni tekşiruv uşlaydi.
- **Ötkaziş tekşiruvi eng boşida**: savol, kelişuv, fiskal çek va skriptdan oldin. Çek çiqib, keyin hujjat ötmay qolmasin.
  Yöllari: forma, REST, guruhlab, davr böyiça, taşqi tizim, 1C navbati, işlov skripti, tahrir.
- **Ilgari ötkazilgan hujjat tekşirilmaydi** (`withPostedBefore`): qayta ötkaziş navbati, tahrir muvaffaqiyatsiz bölganda
  joyiga qaytariş, almaşuv. Birinçi variantda faqat NULL rad etilardi ("NULL faqat çala qoralamadan keladi" deb), lekin bu
  notögri ekan: majburiy maydon keyingi relizda qöşilsa, eski hujjatlarda u NULL (migratsiya qiymat öylab topmaydi) va
  navbat hammasini ötkazilmagan holda qoldirardi. Buning örniga töxtagan navbatdagi hujjatni çala saqlab bölmaydi
  (`queuedComplete`): navbat uni keyin savolsiz ötkazadi.
- **Hamma böş maydon bittada aytiladi** (matnda 10 tagaça, javobda 100 tagaça): bittadan aytilsa foydalanuvçi har safar
  qaytadan bosadi.
- Test: `metadata/draft_test.go`, `migrate_draft_test.go` (SQLite va PostgreSQL), `api/draft_test.go` (2 baza),
  `TestUI_IncompleteDraft`. AGENTS.md - 72-qoida.

### 2-bosqiç: yarimta qoralamani öqiş (2026-12-27, 0.60)

- **Belgi bazada saqlanmaydi, öqilayotganda hisoblanadi** (`draftBlanks`): sxemada maydon majburiy yoki ixtiyoriy bölsa,
  belgi ham özi özgaradi, migratsiya kerak emas. Narxi: röyxat sahifasidagi qoralamalarning tabel qismlari bitta sörovda
  öqiladi, faqat kalit yoqilgan hujjatda.
- **Belgi röyxat böyiça filtr emas**: hisoblanadigan qiymatni bazada filtrlab bölmaydi, qoralamalar «Qoralama» tugmasi bilan
  ajratiladi. Ehtiyoj çiqsa alohida ustun köriladi.
- **Bosma şakl taqiqlanmadi**: yarimta hisobni köriş uçun çop etiş kerak bölişi mumkin. Ogohlantiriş faqat ekranda.
- **"Nol söm" örniga böş joy** faqat `incomplete_drafts` hujjatda: ixtiyoriy summasi böş eski bosma şakllar özgarmasin.
- **Skript yiqilsa** (`draftScriptError`) taqiq emas, tuşuntiriş: avval skript işlab köradi, böş maydonni tekşiradigan skript
  odatdagidek natija beradi. Skript matni «Batafsil»da qoladi, `reject()` javobi almaşmaydi.
- **Hisobotga tegilmadi**: maydon böyiça ötiş allaqaçon `LEFT JOIN`, yig'indi böşni hisobga olmaydi. Qoralamani
  hisobotga kiritmaslik (`WHERE posted`) avvalgidek muallif işi, BUILD_APP.md da yozildi.
- **Javobdagi nom `blanks`**, `incomplete` emas: sörovda `incomplete: true` - "çala saqla" degani, bir xil nom ikki maʼnoda
  bölmasin.
- Test: `api/draft_view_test.go` (SQLite va PostgreSQL), `TestUI_IncompleteDraftViews`.

## Öçirişga belgilaş savolsiz, hujjat röyxatda qoladi (2026-12-27, 0.60.1)

Ibrohim skrinşot bilan: "«Пометить на удаление» bosilganda ötkaziş avtomatik bekor bölsin va hujjat belgilangan bölib
qolsin". Oyna "avval ötkazişdan çiqariladi" derdi, lekin 0.58.1 da qoldiq registridagi har qanday keyingi hujjat amalni
rad etardi: mijoz bazasi nusxasida 14 ta kirimdan 13 tasi (0.59.0 da 2 tasi) belgilanmagan.

- **Savol olib taşlandi**: amal qaytariladi (belgi olinadi, hujjat qayta ötkaziladi), yonidagi "Ötkazişni bekor qiliş" ham
  savolsiz. Maʼlumotnomada qoldi - u yerda element yangi tanlovdan ham yaşirinadi.
- **Röyxatda körinadi** (1C kabi): yöqolib qolgan hujjat "öçib ketdi" deb tuşunilardi. Faqat interfeys standarti
  özgardi, API emas: boşqa dasturlar belgilanganlarni kutmaydi.
- **Partiyada tösiq faqat keyingi çiqim**: qolgan 2 ta hujjat bir daqiqadagi ikki kirim edi, partiya kaliti bir xil, undan
  heç kim olmagan. Sotilgan partiyada tösiq qoldi (409 `later_document`): 2026-12-26 dagi qaror özgarmadi.
- **Tugmalar**: «Saqlaş va ötkaziş» «Saqlaş»dan oldin (Ibrohim söradi). «Ötkaziş va yopiş» hali qoldirildi.
- Test: `runUnpostRule`, `TestUI_DocumentMark`, `TestUI_DocumentButtonOrder`. AGENTS.md - 57-qoida.

## 0.60.0 töliq sinovi va tuzatişlar (2026-12-27)

Ibrohim sörovi: loyihani boşidan hozirgi holatigaça mukammal sinab, topilganini tuzatib ketiş. Usul: (1) hamma testlar
poyga tekşiruvi (`-race`) bilan ikkala bazada va brauzerda; (2) relizni GitHub'dan yuklab, `new-app.cmd` bilan dastur
yasab, yiğilgan `.exe` da asosiy yölni yuriş; (3) tört yönalişda mustaqil qidiruv sinovi (xavfsizlik va API; ötkaziş,
registr va sonlar; sxema, skript va sörov tili; interfeys brauzerda) - har topilma takrorlanadigan isbot bilan;
(4) har topilmani qayta tekşiriş, avval yiqiladigan test, keyin tuzatiş. Natija - `CHANGELOG.md` 0.60.2, qoidalar -
`AGENTS.md` 73-79.

Qarorlar va sabablari:

- **Tahrirlaşda `non_negative` - «yangi minus eski».** Eski qaror (2026-12-19/20): tahrirda bekor qiliş bosqiçi
  tekşirilmaydi, "yakuniy holat ötkazişda tekşiriladi". Amalda yakuniy ötkaziş faqat yangi harakat kamaytirgan kalitni
  körardi, kirimni kamaytiriş esa heç narsani kamaytirmaydi. Bekor qilişda tekşiriş qaytarilmadi (narxni tuzatiş kabi
  zararsiz tahrir oraliq manfiy qoldiq tufayli rad etilardi) - örniga eski harakatlar yakuniy ötkazişga beriladi.
  Tasdiq: tasodifiy amallar mustaqil hisob bilan soliştiriladi (`TestReview_LifecycleFuzz`, 2 baza).
- **Tranzaksiya içida `store` orqali öqilmaydi.** Tekşiruvlar (hujjat havolasi, `unless` konstantasi) avval ham
  tranzaksiyadan taşqaridagi ulanişda edi, şuning uçun ularni `BeginTx` dan oldinga köçiriş natijani özgartirmaydi,
  faqat ikkinçi ulanişni kutişni yöqotadi. `Tx` interfeysiga `Find` qöşiş (kattaroq özgariş) tanlanmadi.
- **Skript bergan son maydon aniqligiga yaxlitlanadi, rad etilmaydi.** Baza baribir şunday yaxlitlaydi - saqlanadigan
  qiymat özgarmaydi, faqat jamlanma unga moslaşadi. Rad etiş mavjud konfiguratsiyalarni (yaxlitlamasdan böladigan
  skript) sindirar edi.
- **Vaqt UTC ga keltiriladi.** Platforma kelişuvi - "devor soati" `Z` bilan; mintaqa surilişi bilan kelgan qiymat
  tekşiruvda bir kun, bazada boşqa kun bölib qolardi. Saqlanadigan qiymat özgarmaydi.
- **Ötkaziş javobi huquq böyiça.** Çeklangan foydalanuvçiga (yaşirin maydon yoki qator qoidasi) hosila maʼlumot
  umuman berilmaydi (sörov konsoli qoidasi bilan bir xil, fail-closed); qolganlarga - öqiy oladigan registrlari.
- **`length:` SQLite'da ham.** 2026-09 da "qabul qilingan farq" deb yozilgan edi; amalda SQLite bazasini PostgreSQL'ga
  köçiriş toxtab qolardi. Eski bazadagi uzun qiymat öqiladi, lekin şu yozuvni saqlaşda qisqartiriş söraladi.
- **`GROUP BY`/`ORDER BY` da özgarmas qiymat - xato.** Bazalar uni turliça tuşunadi; SQLite'da işlagan hisobot endi
  yuklanmaydi (reliz eslatmasida).
- **`on_change` navbat bilan.** Keçikkan javob foydalanuvçi terayotganini bosib ketardi. Eski javoblarni butunlay
  taşlaş tanlanmadi (tovar javobi kelmasdan miqdor terilsa narx yöqolardi): sörovlar birma-bir, faqat şu maydon va
  qator uçun yangisi kutayotgan bölsa eskisi taşlanadi.
- **Antivirus va `new-app.cmd`.** Kaspersky yangi yuklangan `irmoq.exe` ni birinçi işga tuşirişda butun skript bilan
  muzlatadi; skript içidan vaqt çeklovi yordam bermaydi (ikkinçi oqimdagisi ham sinab körildi). Şuning uçun nima
  qiliş kerakligi işga tuşirişdan OLDIN yoziladi. Imzolangan `.exe` - alohida qaror (sertifikat).

Tuzatilmagan, Ibrohim qarori kerak (töliq röyxat sinov hisobotida):

- Qator çeklovi (RLS) skriptdagi `query.run` ga taʼsir qilmaydi (2026-10-02 qarori): çeklangan foydalanuvçi forma
  buyruği orqali begona qatorlarni köradi. Variantlar: skript sörovini çeklangan foydalanuvçiga rad etiş; qamrovni
  sörovga qöllaş; `privileged: true` bilan aniq ruxsat. (Hal qilindi: "Qator çeklovi skript sörovida" bölimi.)
- `reject()` matnlari til bilmaydi (savdo 81, korxona 133 ta): rus interfeysida özbek lotin xabari.
- Qatorsiz hujjat ötadi; skript uçun xotira çegarasi yöq; `irmoq check` boşqa kontekst globalini payqamaydi;
  `min_platform` maslahati rol amallarini körmaydi; korxona «qölda operatsiya»da subkonto maydoni yöq.

## Hamma yetişmovçilik bitta javobda, qoldiqlar töplab öqiladi (2026-12-27)

Sabab: miqdor nazoratining ikki usuli taqqoslanganda (öqib keyin yoziş; yozib keyin manfiyni qidiriş) platformada
ikkinçi usul borligi, lekin ikki kamçiligi körindi: faqat birinçi yetişmovçilik aytilardi va har kalit alohida sörov edi.

- **Röyxat hamma registr böyiça yiğiladi.** `CheckNonNegative` birinçi topilganda töxtamaydi; `posting` va
  `document.Unpost` röyxatni hujjatning hamma registridan yiğib, oxirida bitta xato qaytaradi (`storage.Shortages`).
  Bitta yetişmovçilikda xato turi va matni avvalgidek (`ShortageError`), köpida - `ShortagesError`; ikkalasi ham
  `ErrInsufficientStock`.
- **Yozişda boşqa xato çiqsa** (masalan keyingi registrda takroriy kalit) va yetişmovçilik allaqaçon topilgan bölsa,
  yetişmovçilik qaytariladi: PostgreSQL'da xatodan keyin tranzaksiyada boşqa sörov bajarilmaydi.
- **200 kalitdan bölak.** SQLite şart daraxti çuqurligi 1000 bilan çeklangan, ixtiyoriy (`NULL`) ölçovli kalitlar `OR`
  bilan yoziladi. Javob qatori söralgan kalitga topilmasa (ölçov qiymati bazada boşqaça yozilgan bölsa) şu bölak
  bittalab öqiladi: nazorat jim ötkazib yubormaydi.
- **API qöşimça, almaştiriş emas**: `info.shortage` birinçisi bölib qoldi, yangi `info.shortages` va `shortages_total`.
  Foydalanuvçi köra olmaydigan registr yozuvlari röyxatda ham, sonda ham yöq (`restricted`).
- **Skriptda miqdor tekşiruvi kerak emas** degan tavsiya qöllanmaga yozildi (`docs/qollanma_qoldiq_va_tannarx.md`).
  Savdodagi skript tekşiruvlari olib taşlanmadi: sotuvda ular rezervni ham hisobga oladi.
- Test: `api/shortages_test.go` (SQLite + PostgreSQL), `storage/nonnegative_test.go` (sörovlar soni),
  `TestUI_AllShortages`. AGENTS.md - 57-qoida.

## Skript turi böyiça tekşiriladi (2026-12-27)

Sabab: `irmoq check` hamma skriptga bitta global nomlar röyxatini berardi. Tengo nomaʼlum nomni kompilyatsiyada rad etadi,
şuning uçun ötkaziş skriptidagi `catalogs` hujjatni har safar yiqitadi (şu qatorga yetib bormasa ham), tekşiruv esa OK derdi.

- **Bitta manba - `LangRef`.** `Contexts` va yangi `When` (`bot`, `result`, `extension`, `prepare`, `finish`) endi faqat
  yordam matni emas, tekşiruv röyxati ham. `TestScriptPlaceMatchesRunners` har kontekstda har nomni haqiqiy bajaruvçida
  sinab, röyxat bilan soliştiradi: yangi global qöşilib, `Contexts` notöğri yozilsa test yiqiladi.
- **Boşqa turdagi nom - xato, heç qayerda yöq nom - avvalgidek ogohlantiriş** (yangiroq platformaning nomi bölişi mumkin).
- **Joyi nomaʼlum skript** (heç kim ulamagan `.tengo`, `where` siz sörov) avvalgidek hamma nomlar bilan tekşiriladi:
  yolğon xato işonçni yöqotadi.
- **Joy YAML daraxtidan aniqlanadi** (`internal/schemacheck/place.go`), sxema obyektlaridan emas: sxema xatoli bölsa ham
  skriptlar tekşiriladi.
- Migratsiyada umumiy yordamçilar (`to_num`, `is_filled` ...) yöq - bu avvaldan şunday, endi tekşiruvda körinadi.
- **YAML yuklovçi kabi öqiladi**: langar va `<<` oçiladi, `kind:` yozilmasa papka nomidan (`metadata.InferKind`). Aks holda
  işlaydigan konfiguratsiya xato deb rad etilardi (taşqi körikda topildi).
- **Bot nomi aniqlanmasa ogohlantiriş**: asos yoki paket alohida tekşirilganda bot boşqa qatlamda ulanişi mumkin.

## Qator çeklovi skript sörovida (2026-12-27)

2026-10-02 dagi "skript - işonçli sxema kodi, qator çeklovi unga taʼsir qilmaydi" qarori BEKOR qilindi (Ibrohim, A1).
Sabab: demodagi çeklangan sotuvçi "Qoldiq böyiça töldiriş" tugmasi bilan boşqa tovarlar qoldig'ini körardi. Skript muallifi
şartni özi yozişi kerak edi, unutsa heç kim payqamasdi.

- **Skript muallifi emas, platforma çeklaydi.** `query.*` ötkazişdan boşqa hamma skriptda foydalanuvçining `row_access`
  doirasida öqiydi. Natija öşa foydalanuvçining röyxatlari bilan bir xil böladi (test har namuna rolda soliştiradi).
  Bitta farq: ikki rol bir obyektni turli maydon böyiça çeklasa, röyxat 403 beradi (`errRowConflict`), skript esa ikkala
  rol qatorlarini birga köradi.
- **Şart rejaga qöyiladi, matnga emas** (`query/scope.go`): FROM, JOIN, havola böyiça yaşirin JOIN, içki sörov, tabel
  qismi, virtual jadvallar, dataset. Skript sörovni qanday yozmasin, manba çeklovsiz qolmaydi; reja nomaʼlum tugunni
  uçratsa xato beradi.
- **Çeklovsiz öqiş - `query.privileged`, skriptda körinib turadi.** "Işonçli skript" belgisi butun faylga emas, bitta
  çaqiruvga: bitta skriptda takror kodni tekşiriş (hamma qator kerak) va röyxat töldiriş (faqat öziniki) birga uçraydi.
- **Ötkaziş skripti va `post_external` çeklovsiz.** Aks holda bitta hujjat ikki foydalanuvçida turliça harakat yozardi
  (FIFO, ortaça narx), fiskal çekka ham turliça maʼlumot ketardi.
- **`query.account` doim töliq qidiradi.** Tovar guruhi yaşirin bölsa standart hisob jim qaytib, forma va ötkaziş har xil
  hisob körsatardi. Taşqariga faqat hisob ID'si çiqadi.
- **Çeklangan öqişdan keyin `dataset.put` rad etiladi** (yozişdan oldin): nusxa hamma uçun bitta, çeklangan foydalanuvçi uni
  öz qatorlari bilan almaştirib qöyardi. Işlovning boşqa yozuvlari (maʼlumotnoma, hujjat) çeklanmaydi - muallif işi.
- **Tabel qismi şarti EXISTS** (`doc_id IN (...)` emas): 100 000 hujjatda bitta hujjat qatorlarini öqiş SQLite'da ~100 ms edi.
- PostgreSQL çeklov va skript şartini bitta `WHERE` ga birlaştiradi: skript şartidagi xato (nolga böliş) nazariy jihatdan
  yaşirin qatorda ham çiqişi mumkin. Qabul qilindi: bunday skript çeklovsiz foydalanuvçida ham yiqiladi, drayver matni
  esa foydalanuvçiga körsatilmaydi (C-F27).
- **Rad etiş varianti tanlanmadi**: çeklangan foydalanuvçida narx qöyiladigan `on_change` ham toxtab qolardi.
- **Obyektga umuman huquqi yöqligi** skriptga avvalgidek taʼsir qilmaydi, faqat qator qoidalari. `hidden_fields` va
  `print.pdf(obyekt, id)` ham qamrovda emas. Nusxa dataset'da öz qoidasi bölmasa - xato (`datasetScope` bilan bir xil).
- Test: `api/rls_script_test.go` (topilma), `api/rls_script_kinds_test.go` (9 tur skript, 7 foydalanuvçi, har rol),
  `api/rls_script_more_test.go` (fon işi, 1C hujjati, SI asbobi, `post_external`, `dataset.put`), `query/scope_test.go`. AGENTS.md - 82-qoida.

## Formulada nolga böliş (2026-12-27, 0.61)

Ibrohim qarori (C-F54): böluvçi böş yoki nol bölsa ixtiyoriy hisoblanadigan maydon böş qoladi va hujjat saqlanadi, majburiysida
saqlaş rad etiladi va maydon nomi aytiladi.

- **Nega nol emas, böş**: "oyiga 0 söm" - notöğri javob, böş katak esa "hisoblab bölmadi" degani (BI va hisobotlarda ham şunday).
- **Nega `formula` bilan `optional: true` ga ruxsat berildi**: avval sxema buni xato derdi, çunki formula doim qiymat beradi deb
  hisoblangan. Bölişda bunday emas: maydon böş qolişi mumkinligini muallif eʼlon qiladi, ustun NULL qabul qiladi.
- **`/compute` heç qaçon nolga böliş xatosi bermaydi**: forma töldirilayotganda böluvçi odatda hali böş, qolgan jamilar
  körinib turişi kerak. Majburiylik saqlaşda tekşiriladi.
- `info.field.reason` - yangi `div_by_zero`; interfeysda alohida matni hali yöq, umumiy "qiymat notöğri" çiqadi.

## Codex tekşiruvi topilmalari (2026-12-27, 0.61)

Codex main'ni (`49c97f0`) öqib, 9 ta topilma berdi. Ibrohim: tasdiqlanganlari yiqiladigan test bilan tuzatilsin.

- **`error` matni ham filtrlanadi, lekin faqat yetişmovçilikda** ("Xato xabarlari tuzilgan maʼlumotdan" bölimidagi çegaraning
  bir qismi bekor). U yerda registr nomidan taşqari begona qator ölçovlari va qoldiq soni bor edi. Matn `info` ning
  foydalanuvçi köradigan qismidan tuziladi (`errorInfo.visibleText`). Hammasi köringanda matn bayt darajasida avvalgidek.
  Boşqa `restricted` xatolarda (obyekt yoki maydon nomi) `error` hali ham özgarmaydi.
- **Skriptdagi sörov bitta sxema bilan işlaydi** (reja ham, qator çeklovi ham). Avval çeklov sxemani qayta olardi: sxema şu
  orada almaşib, manba yöqolgan bölsa panika (500) bölardi. Endi reja tuzilgan sxema ötkaziladi, topilmagan manba - oddiy xato.
- **Havola nomi çop va Excel'da ham huquq böyiça** (`refLabelMap` ctx'dagi foydalanuvçini oladi; foydalanuvçisiz işda hammasi
  oçiq). Çop şaklida yopiq nom örni böş - taşqariga beriladigan qog'ozda id'ning keragi yöq; Excel jadvalida ekrandagi kabi
  "…" va id oxiri - qatorlar bir-biridan ajralib tursin. Hujjatdagi havolani çop etiş uçun rolga şu obyektni öqiş huquqi kerak.
- **Oçiq jonli oqim: huquq özgarsa filtr yangilanmaydi, oqim yopiladi** (`api/liveaccess.go`). UI qayta ulanganda röyxatini
  yangilaydi va oçiq formasini qayta bildiradi, demak eski huquq bilan olingan holat ekranda ham, serverda ham qolmaydi.
  Tekşiruv uç joyda: kiriş maʼlumoti özgargan zahoti, har hodisadan oldin (`auth.json` taşqaridan özgarsa) va har signalda
  (sessiya muddati). Oqim sessiya muddatini uzaytirmaydi.
- **Hisob belgisi (`UserEntry.ID`) nom örniga emas, nom yonida.** Eski `auth.json` da belgi yöq va qoldirilgan: şu nomdagi
  birinçi hisob boş belgi bilan, keyin yaratilgani albatta belgili - ular baribir farq qiladi, koçiriş kerak emas.
- **Eksport fayli huquq har qanday özgarganda bekor böladi, faqat torayganda emas**: "torayganmi" degan savolga rol, qator
  qoidasi, atribut va yaşirin maydon böyiça işonçli javob yöq, qayta eksport esa arzon. Administratorga taʼsir qilmaydi.
  Işlab turgan fon işi hisob öçirilganda töxtatilmaydi (yarmida qolgan ötkaziş yomonroq), natijasini administrator köradi.
- **Qator doirasi `before_write` dan keyin yana tekşiriladi, tekşiruv skript natijasi qöşiladigan joyda** (`applySet`, `api/hooks.go`):
  yaratiş, tahrir, `/repost`, import va sörov konsoli bitta yöldan ötadi, yangi yoziş yöli uni unuta olmaydi. Skript doirani
  toraytirsa yoki doira içida özgartirsa - ruxsat; çiqarib yuborsa - 403, heç narsa yozilmaydi.
- **Tarixda yopiq nusxadan keyingi nusxa oldingi KÖRINADIGANI bilan soliştirilmaydi**, boş holat bilan soliştiriladi: aks holda
  yopiq davrdagi özgariş keyingi nusxa muallifiga yozilib qolardi. Versiya raqamidagi boşliq qoldirildi - u qiymatni aytmaydi.
  Qoida maydoni sxemaga keyin qöşilgan bölsa, undan oldingi nusxalar çeklangan foydalanuvçiga yopiq.
- **Sessiya nomga emas, kiriş maʼlumotining belgisiga bog'langan** (`UserEntry.stamp`: hisob belgisi va parol xeşi). Sessiyalarni
  öçiriş (`DeleteUserSessions`) qoldi, lekin himoya unga tayanmaydi: belgisi mos kelmagan sessiya har sörovda rad etiladi.
  TOTP kaliti belgiga kirmaydi - ikki bosqiçli kirişni yoqiş boşqa qurilmalarni çiqarib yubormasin; uning almaşişi faqat
  sessiya berişdan oldin tekşiriladi. Öz parolini almaştirgan odamning joriy sessiyasi yangi belgiga ötkaziladi (`Restamp`).
- **Buzuq kodlangan parametr - 400, taşlab yuboriş emas** (`checkURLQuery`). Go'ning `URL.Query()` si xatoni yutadi: filtrda bir
  belgi xato yozilsa, mijoz çeklangan örniga töliq röyxatni olardi. Har kalit va qiymat alohida tekşiriladi.

## Egalik hisobga bog'lanadi (2026-12-27, 0.61)

Fon işidan keyin (yuqoridagi bölim) Ibrohim: şaxsiy BI obyektlari, kelişuv natijasi va bildirişnoma ham login matniga emas,
hisobga bog'lansin. Usul bitta: nom yonida `UserEntry.ID` saqlanadi, soliştiriş - `principal.isAccount`.

- **Eski yozuvlar köçirilmaydi.** Belgisi yöq yozuv belgisi yöq (0.61 dan oldingi) hisobniki. Eski hisob öçirilib qayta
  yaratilsa, yangisida belgi bor - mos kelmaydi. `auth.json` yöqolib, foydalanuvçilar qaytadan kiritilsa, şaxsiy BI obyektlari
  faqat administratorga körinadi: kim ekanini isbotlaydigan maʼlumot qolmagan, nomga işoniş esa aynan şu kamçilik edi.
- **Öçirilgan hisobning BI obyektlari öçirilmaydi**: iş natijasi yöqolmasin, administrator ularni köradi, umumiy qila oladi.
- **Kelişuv kiriş yoqilmagan paytda yuborilgan bölsa, natijasi heç kimga bormaydi** (avval hammaga borardi, hujjatni öqiy
  olmaydiganlarga ham). Natija hujjatning özida körinadi, jonli xabar - qulaylik xolos.
- **`notify` va `telegram.send` da login aynan mos kelişi şart**, "harf farqi bilan yagona mosi" olinmaydi: `ali` öçirilgan
  bölsa, unga yozilgan xabar `Ali` ga ketardi. Skript loginni qölda yozadi, hisob belgisini bilmaydi - xabar yuborilayotgan
  paytda şu login kimniki bölsa, öşa hisobga boradi.
- **Telegram çati hisobga bog'landi** (`tgLink.Account`), öçirişdagi tozalaş (`tgDropUser`) esa qoldi: çat röyxatda osilib
  turmasin. Xabar oladiganlar bitta joyda aniqlanadi (`tgAudience`, `api/recipient.go`) - töxtatilgan hisob şu yerda tuşib qoladi.
  Töxtatilgan yoki begona hisob çati skript bot uçun ham `message.linked = false`.

## Codex tekşiruvi, ikkinçi röyxat (2026-12-27, 0.61)

- **Havola nomi bitta joydan olinadi - `refLabelMap`** (`api/report_xlsx.go`). Pivot sarlavhasida öz öqişi bor edi, şuning uçun
  oldingi tuzatişdan (çop, Excel) çetda qoldi. Endi u ham şu funksiyani çaqiradi (`ids` bilan - faqat ustundagi qatorlar).
  Boşqa öqişlar körib çiqildi: hujjat boğlanişlari, bosqiçlar, kelişuv röyxati, xatodagi «keyingi hujjat» huquq va doirani özi
  tekşiradi; qayta ötkaziş, çiqindi, almaşuv, Telegram bog'lanişlari, 1C sinxronlaş - faqat administratorga.
- **`restricted` xatoda `error` endi umumiy matn** (yuqoridagi "`error` hali ham özgarmaydi" bekor). Belgini faqat interfeys
  hisobga olardi: `info` siz joylarda (SI amalining saqlangan xatosi, Telegram, `post_error`) xom matn çiqib ketardi. Tozalaş
  bitta joyda - `errorInfo.visibleText`; `info` siz joylar uçun `Server.causeText`. Skriptning `reject()` matni özgarmaydi:
  uni muallif foydalanuvçi uçun yozgan.
- **Xom matn qoladigan joylar** (yopiq maʼlumot yöq, ataylab tegilmadi): faqat administratorga beriladigan natijalar (almaşuv,
  reglament vazifalar, qayta ötkaziş, qoralamalarni ommaviy ötkaziş, 1C'ni töliq sinxronlaş), foydalanuvçi özi yuborgan qiymat
  xatosi (import katagi), taşqi tizim va SI xizmati javobi, `auth.json` öqilmagandagi 500.
- **Eskirgan fon işi öçirilmaydi, körsatişda yaşiriladi** (`bgJob.view`): administratorga natija kerak bölişi mumkin. Huquq
  toraydimi yoki kengaydimi - ajratilmaydi: ikki holatda ham natija boşqa huquq bilan yiğilgan. Huquq aynan avvalgisiga
  qaytsa natija yana körinadi (öşa huquq bilan yiğilgan edi), eksport fayli esa qaytmaydi.
- **Launcher: "parol yöq" - faqat fayl yöqligi.** Fayl bor, lekin ichida yaroqli hash yöq (`{}`, böş matn) - bu ham buzilgan:
  dastur bunday fayl yozmaydi. Parolni unutgan odam uçun yöl - şu kompyuterda faylni öçiriş; tarmoqdan buni qilib bölmaydi.
- **Doira yozadigan amalning özi öqigan versiyada tekşiriladi** (`Server.rowCheck`, `document.WithRowCheck`), hujjatni butun
  amal davomida qulflaş emas: yoziş baribir versiyaga bog'langan, şuning uçun tekşirilgan va yozilgan holat bitta bölişi
  uçun şuning özi yetarli va boşqa server jarayoni özgartirgan holatni ham qamraydi. Taşqi tizim javobi kelgandan keyin
  (`externalFinish`) tekşirilmaydi: çek çiqib bölgan, natijasi yozilmay qolsa ikkinçi marta çiqişi mumkin.
- **Yozuvni qaytaradigan har bir javob `maskMap` dan ötadi**, yoziş javobi ham. Maʼlumot registriga yoziş javobi
  özgarmadi: u yerda hamma maydon beriladi, yaşirin maydonni esa çeklangan rol yoza olmaydi - javobda begona qiymat bölmaydi.
- **Yopiq hujjat 1C tanlovida "olingan" bölib qoladi** (`imported: []`), butunlay yaşirilmaydi: aks holda foydalanuvçi şu 1C
  hujjatini ikkinçi marta kiritardi. 1C hujjatining özi unga baribir körinadi, qöşimça maʼlumot - faqat olingani.
- **Hodisa bilan qator qoidalari işlatadigan maydonlar saqlanadi** (`ObjectEvent.Scope`), butun yozuv emas: tarix kiçik
  qoladi va qoidasi yöq obyektda qöşimça sörov ham, qiymat ham yöq. Qoida keyin boşqa maydonga özgarsa eski hodisalar
  "nomaʼlum" bölib qoladi va tafsiloti yopiladi - oçiq qoldirişdan köra şunisi tanlandi. Doira amaldan keyingi holatdan
  olinadi: hujjatni hududga ötkazgan saqlaşning özi yangi hududga körinadi.
- **Tarixdagi taşqi natija bölaklab emas, butunlay yaşiriladi**: tafsilot bitta matn (`maydon=qiymat, ...`), qiymatning özida
  ham vergul va tenglik belgisi bölişi mumkin, ajratib olişga işonib bölmaydi. Hodisaning özi (kim, qaçon) qoladi.
- **Sessiya yangi parolga yozişdan OLDIN bog'lanadi, xatoda qaytariladi** (`Restamp` ning `undo` si), yozgandan keyin
  bog'lanmaydi: fayl yozilgan, sessiya hali bog'lanmagan qisqa payt parallel kelgan sörov 401 olardi.
- **Oqim yozuvining muddati har yozuvga alohida (`liveConn`), butun ulanişga emas.** Kanaldagi "yopil" belgisini turib qolgan
  yozuv körmaydi, şuning uçun uni faqat muddat uza oladi. Muddat ilgari ham qöyilardi, lekin işlamasdi: jurnal örami
  (`statusWriter`) da `Unwrap` yöq edi, `SetWriteDeadline` jim xato qaytarardi, `Flush` esa yozuv xatosini yaşirardi. Yangi
  `http.ResponseWriter` öramida `Flush` emas, `Unwrap` yoziladi.
- **Tahrir belgisi oqimga emas, yorliqqa tegişli:** oqimni yopadigan har yöl (`remove`, `check`) avval şu yorliqda boşqa
  oqim qolgan-qolmaganini (`connected`) sörab, keyin belgini öçiradi.

## Kelişuv hujjat mazmuniga bog'lanadi (2026-12-28, 0.62)

Kamçilik: kelişuv faqat holat edi ("kelişilgan"), nimaga berilgani yozilmasdi. Uni bekor qiliş har bir yoziş yöliga
qöşilgan alohida qadam edi, bittasi unutilsa yoki yozilmay qolsa eski kelişuv yangi mazmunni ötkazib yuborardi. Sakkiz joy
yiqiladigan test bilan körsatildi (`api/approval_bound_test.go`, ikkala baza).

- **Versiya raqami emas, mazmun izi** (`approvalPrint`, SHA-256). `version` har yozişda oşadi: bosqiç, öçiriş belgisi, taşqi
  tizim javobi, özgarişsiz saqlaş ham kelişuvni buzardi. Ibrohim bilan kelişilgan tarkib: sarlavhaning hamma maydoni
  (hisoblanadigani ham), jadval qatorlari tartibi bilan, hujjat sanasining kuni. Kirmaydi: tizim ustunlari, kun içidagi
  vaqt (uni ötkaziş qöyadi), `post_external.result_fields` (ötkaziş paytida yoziladi).
- **Tekşiruv - ötkazişda, bekor qilişda emas.** `approvalAfterWrite` holatni bekor qiladi va tarixga yozadi, lekin himoya
  unga tayanmaydi: `approvalGate` va `posting.Input.Check` mazmunni özi soliştiradi. Şuning uçun yangi yoziş yöli bu
  qadamni unutsa ham teşik oçilmaydi.
- **Tranzaksiya içidagi tekşiruv** hujjat qatori kutilgan versiyada "ötkazilgan" deb belgilangandan keyin: şu paytdan
  Commit'gaça mazmun ham, kelişuv ham özgarmaydi. Oldindagi tekşiruv ham qoldi - savol va taşqi tizimdan oldin rad etiş uçun.
- **Iz ikkala bazada bir xil:** qiymat maydon turi böyiça kanonik yoziladi (5 = 5.00, vaqt - UTC va mikrosekund, UUID kiçik
  harfda, xususiyatlar JSON'i kalit tartibisiz). Hisoblaş natijasi testda yozib qöyilgan.
- **Izda qoida raqami bor** (`1:...`, `approvalPrintRule`). Usul özgarsa raqam oşiriladi: boşqa raqamli iz soliştirilmaydi,
  hujjat qayta yuboriladi, lekin "özgargan" deyilmaydi. Izsiz eski kelişuv ham şunday.
- **Böş qiymat izga kirmaydi** (NULL, "", `false`, `{}`): sxemaga keyin qöşilgan maydon böş turganda kelişuv buzilmaydi,
  töldirilsa bekor böladi. 0 va böş son farq qiladi. Mantiqiy maydonda `false` böş hisoblanadi: yangi ustun eski
  hujjatlarda `false` bölib töladi.
- **Ötkazilgan hujjat (`require_for_post`) yangi mazmun bilan bir amalda qayta ötmaydi.** Tekşiruv bekor qilişdan OLDIN,
  yakuniy mazmunda (formulalar bilan). Uning özgarişsiz qayta ötişi va guruhli qayta ötkaziş kelişuv soramaydi: hujjat şu
  mazmun bilan ötkazilgan edi. Navbat töxtasa hujjatlar qoralama kabi tahrirlanadi, şuning uçun navbat elementida
  ötkazilgan mazmunning izi saqlanadi (`repostItem.Print`).
- **Almaşuvdan kelgan hujjat** manbada kelişilgan, şu bazada soralmaydi (avvalgidek). Lekin ötkazilmagan holda kelgan
  özgariş şu bazadagi kelişuvni bekor qiladi.
- **Tasdiqlovçi körgan mazmun** - `decide` dagi `version`. Ixtiyoriy: uni yubormaydigan taşqi dasturda himoya yöq.

## Uzilgan amal hujjatni qoralamada qoldirmaydi (2026-12-28, 0.62)

Codex 6-qism topilmalari. Ötkazilgan hujjatni tahrirlaş, bazalar almaşuvi va qayta ötkaziş hujjatni vaqtinça bekor qiladi.
Navbatdan boşqa ikkalasida bu holat faqat xotirada edi: sörov uzilsa yangi yoziş ham, eskisini tiklaş ham bekor bölgan
kontekst bilan yiqilar, dastur öçirilsa esa heç kim bilmasdi.

- **Yozuv bekor qiliş tranzaksiyasining özida** (`unposted/<Hujjat>/<id>`, `api/unposted.go`), ötkaziş tranzaksiyasida
  öçiriladi. Alohida yozilsa oradagi uzilişda yozuv yöq yoki ortiqça bölib qolardi: ortiqçasi xavfliroq, keyin ataylab bekor
  qilingan hujjatni qayta ötkazib yuborardi.
- **Bitta tranzaksiyaga birlaştirilmadi.** Ötkaziş skripti qoldiqni tranzaksiyadan oldin öqiydi, bekor qilingan harakatlar esa
  hali Commit bölmagan bölardi; buning uçun skript öqişlarini ham almaştiriş kerak.
- **Eski mazmun tiklanadi, yangisi emas.** Foydalanuvçi javob olmagan, yangi mazmun esa qoldiq yoki skript bilan hali
  tekşirilmagan. Aloqa uzilib, dastur işlab turgan bölsa amal oxirigaça boradi va yangi mazmun qoladi.
- **Yozuv boriça yoziladi** (almaşuvdagi kabi), `document.Update` orqali emas: sxema qoidasi keyin qattiqlaşgan bölsa ham
  ötkazilgan mazmun qaytadi, formulalar qayta hisoblanmaydi.
- **Tiklab bölmaydigan hujjat - qayta ötkaziş navbatiga.** U yerda ogohlantiriş, sabab va «Davom etiş» allaqaçon bor;
  yangi sahifa kerak bölmadi. Kelişuvli hujjatning izi ham birga tuşadi (`repostItem.Print`).
- **Baza javob bermay qolsa** hujjat band turadi (`document_busy`) va fonda qayta uriniladi: boşatilsa kimdir uni qoralama
  deb tahrirlar, keyin tiklaş uning işini öçirib yuborardi.
- Çegara: ikki server jarayoni bitta PostgreSQL bazada işlasa, ikkinçisining işga tuşişi birinçisida ketayotgan tahrirni
  uzilgan deb oladi. Hujjat ötkazilgan qoladi, tahrir esa xato bilan tugaydi. Qulflar ham (`postgate.go`) bitta jarayon içida.

**Sanagaça navbatni davom ettiriş** (`api/repost_beyond.go`). Çegaradan keyingi hujjatlarni körmaslik navbat özgarmaganda
töğri: hammasi eski joyiga qaytadi. Navbat turganda esa hujjatlar özgaradi.

- **Köçgan hujjat ötkazilmaydi va davr özi uzaymaydi:** administrator keyingi davrga tegmaslikni tanlagan. Hujjat navbatda
  qoladi, davrni u özi uzaytiradi.
- **Jami qoldiq oxirida tekşiriladi, har hujjatda emas.** Orada u vaqtinça manfiy: keyingi oy çiqimlari turibdi, şu oy
  kirimlari hali ötmagan. Har hujjatda tekşirilsa töğri hujjatlar ham oxiriga surilib, FIFO tannarxi buzilardi.
- **Oxirgi çiqimdan boşlab qaytariladi,** qoldiq yetguniça. Çiqimlarsiz ham manfiy bölsa, demak kirim kamaytirilgan - öşa
  kirim qaytadi. Keyingi davr hujjatlariga tegilmaydi.
- Tekşiruv faqat davom ettirişda. Yangi sanagaça qayta ötkazişda (0.59) avvalgidek: avvaldan manfiy qoldiqli bazada
  yanvarni qayta ötkaziş aybsiz hujjatlarni navbatga çiqarib yubormasin.

**Navbatdagi hujjatni foydalanuvçi hal qilgani** (`settleQueued`, `api/repost.go`). Navbat "ötkazilmagan" belgisiga qarardi:
uzilişdan qolgan qoralama bilan ataylab bekor qilingani bir xil körinardi.

- **Belgi navbat elementida (`Done`) va bekor qilişning öz tranzaksiyasida:** alohida yozilsa oradagi uzilişda tungi iş
  hujjatni baribir ötkazardi. Element öçirilmaydi: navbat boşlanğiçi (`Items[0]`) davom ettirişning boşlanğiç sanasi.
- **Öçirişga belgilaş ham hal qiliş:** belgi keyin olinsa hujjat 1C'dagidek qoralama. Qoralamani şunçaki tahrirlab saqlaş
  esa hal qiliş emas - hujjat navbatda qoladi, aks holda u jimgina ötkazilmay qolardi.
- **Almaşuvda qaror manbada:** u yerda ötkazilmagan hujjatni qabul qiluvçining navbati ham ötkazmaydi, mazmuni ikkala
  bazada bir xil bölib xabar qöllanmasa ham.

**Töxtagan navbat va xodim** (`repost_stopped`). Navbat turganda qoldiqlar töliq emas, buni esa faqat administrator bilardi.

- **Guruhlab ötkaziş rad etiladi, bittalab - yöq.** Guruh navbatdagi hujjatlarni röyxat tartibida ötkazib yuborardi: boşqa
  turdagi kirimlar hali turibdi, çiqim ötmaydi yoki notögri tannarx oladi. Bitta hujjatni esa odam bilib ötkazadi, navbatni
  qölda tugatişning yagona yöli ham şu. `group` ni interfeys yuboradi: taşqi dasturlarning sörovi özgarmaydi.
- **Qoldiq yetmasa sabab ham aytiladi,** lekin "sababi navbat" deyilmaydi: server buni bilmaydi, hujjat navbatsiz ham ötmasligi
  mumkin. Matn - "navbat töxtagan, qoldiqlar töliq emas".
- **Soni va holati hammaga oçiq, hujjatlar röyxati - yöq** (avvalgidek): unda raqam va qoldiq bor.

**Almaşuv yarmida uzilsa** (`exchangeApplyObjects`). Xabar uç qadam: ötkazilganlarni bekor qiliş, hammasini bitta
tranzaksiyada yoziş, manbada ötkazilganlarini ötkaziş. Oradagi uziliş faqat xotiradagi röyxatni yöqotardi.

- **Ikki xil yozuv.** Birinçi qadamdan keyin yozuvda eski mazmun turadi. Maʼlumot tranzaksiyasi uni `Accepted` yozuviga
  almaştiradi: yangi mazmun qabul qilingan, faqat ötkaziş qolgan. Şu tranzaksiyaning özida almaşmasa, uzilişdan keyin eski
  mazmun qabul qilingan xabar ustiga yozilib qolardi.
- **Bu yerda yangi mazmun qaytarilmaydi,** formadagi tahrirdan farqi şu: qaror manbada qabul qilingan, ikki bazada mazmun bir
  xil bölişi kerak. Ötmasa hujjat yangi mazmuni bilan navbatga tuşadi.
- **Navbatga hamma ötmagan hujjat tuşmaydi.** Tuşadi: şu bazada avval ötkazilgan yoki navbatda turgan bölsa, javobni oladigan
  odam uzilib ketgan bölsa, sabab bazaning özida bölsa. Birinçi marta kelib, ötmagan hujjat avvalgidek faqat almaşuv
  javobida (`post_errors`) körinadi: aks holda bitta filialning qoldig'i yetmasa ham butun bazada ogohlantiriş turardi.
- **Tiklaş manba belgisi bilan yoziladi** (`Origin`), aks holda qabul qilingan özgariş şu bazaning öz özgarişi bölib
  manbaga qaytardi.
- **Vaqtinça qoralama yuborilmaydi** (`exchangeOutgoing`). Navbatdagi hujjat ötkazilgan bölib ketadi: mazmuni yakuniy, faqat
  harakatlari hali yozilmagan, ular esa almaşuvda umuman yuborilmaydi. Kelişuvi buzilgani - qoralama: uni navbat ham ötkazmaydi.
- Çegara: almaşuvda ziddiyatni hal qiliş yöq (avvalgidek), oxirgi qöllangan xabar yutadi.

## Uzilgan amallar: tekşiruvdan keyingi tuzatişlar (2026-12-28)

Yuqoridagi bölimdagi iş mustaqil tekşirildi; topilganlari şu yerda. Umumiy qoida: **tiklaş xodimning keyin yozganini heç
qaçon almaştirmaydi.**

**Almaşuv qabul qilinayotgan hujjat band** (`exchangeApplyObjects`, `docs.edit`). Avval almaşuv hujjatni oddiy amaldek olardi:
şu orada xodimning saqlaşi ham ötardi, keyin almaşuv uni "manbada ötkazilgan" deb kelişuvsiz ötkazardi.

- **Har hujjat özi ötkazilgaç darhol boşatiladi,** xabar tugaşini kutmaydi.
- **Oçiş kutadi, oraliq holat körinmaydi.** Ölçov (2026-12-28, eng sodda hujjat, 20 kişi tinmay oçadi): 400 ta hujjatli
  xabarda eng köpi 1,1 soniya (SQLite) va 1,7 soniya (PostgreSQL), 1000 tada 1,8 va 3,9 soniya. Kutiş hujjatlar soniga
  proporsional; oddiy sinxronlaşda sezilmaydi, uzoq uzilişdan keyingi birinçi xabarda (20 000 tagaça) bir daqiqadan oşişi mumkin.

**Tiklaş nimaga tegadi** (`api/unposted.go`: `Token`, `Version`, `Written`). Yozuvda faqat eski mazmun turardi, tiklaş esa hujjat
versiyasi mos kelmasa uni qaytarib yozardi: "şu amalning öz yozgani" bilan "boşqa odam yozgani" farqlanmasdi.

- **Mazmun izi emas, versiya soliştiriladi.** Versiya har yozuvda bittaga oşadi, tekşiruv esa öşa yozuvning özida bajariladi:
  soliştiriş bilan yoziş orasiga heç kim sig'maydi. Iz faqat kelişuv uçun qoladi. Amalning öz yozuvi (`Written`) maʼlumot bilan
  bitta tranzaksiyada belgilanadi.
- **Özgargan hujjat ötkazilmaydi ham, almaştirilmaydi ham:** qaysi mazmun töğriligini dastur bilmaydi. U navbatda, sababi
  körinadi; «Davom etiş» xodim yozganini ötkazadi. Almaşuvdan kelgan, kelişuvi şart hujjatda manbadagi kelişuv endi bu mazmunga
  tegişli emas - şu bazada soraladi.
- **Ataylab qilingan amal tiklaş yozuvini ham öçiradi** (`settleQueued`): aks holda ötkazib, keyin bekor qilingan hujjat
  keyingi işga tuşişda "özgargan" deb navbatga tuşar, tungi iş esa uni ötkazardi.
- **Öçgan serverning hujjati** (`sweepUnposted`): işlab turgan server har 5 daqiqada 10 daqiqadan eski yozuvlarni tiklaydi. Server
  tirikligini biliş yöli yöq, şuning uçun muddat zaxira bilan: şunçadan uzoq davom etgan amal boşqa serverda uzilgan
  hisoblanadi, uning özi esa eskirgan versiya bilan rad etiladi - maʼlumot buzilmaydi.
- Çegara: şu 10-15 daqiqa içida hujjat ikkinçi serverda qoralama bölib körinadi.

**COMMIT javobi yöqolsa** (`noReply`, `awaitRecord`). Aloqa aynan Commit paytida uzilsa, dastur xato oladi, baza esa
tranzaksiyani bajargan bölişi mumkin. Avval bekor qilişdan kelgan har qanday xato "hujjatga tegilmagan" deb tuşunilardi.

- **Javob bazaning özidan olinadi:** tiklaş yozuvi bekor qiliş bilan bitta tranzaksiyada, demak yozuv bor - hujjat bekor bölgan.
- **Oldin öşa tranzaksiya tugaşi kutiladi.** Aloqa uzilgan, lekin baza Commit'ni endi bajarayotgan bölişi mumkin: darhol
  qaralsa yozuv yöq körinib, bir zumdan keyin paydo bölardi. Öşa kalitga yozib körib, bekor qilinadi - baza bunda oldingi
  tranzaksiya tugaşini kutadi.
- **Foydalanuvçi baribir xato oladi,** muvaffaqiyat emas: tahriri yozilmagan, hujjat eski mazmuni bilan ötkazilgan. Oxirgi
  qadamning (ötkazişning) javobi yöqolsa tahrir yozilgan böladi, xabarda bu aytilmaydi - formani qayta oçganda körinadi.

**0.61 dan qolgan navbat** (`approvalGateQueued`). 0.62 navbatida hujjatning ötkazilgan mazmuni izi bor, eskisida yöq. Avval
izsiz navbatda "kelişilmagan" degan rad umuman hisobga olinmasdi: "bu hujjat ötkazilgan edi" deb. Navbat turganda qilingan
tahrir ham şu yerdan ötardi.

- **Dalil - kelişuvning öz holati.** Har qanday özgariş kelişuvni bekor qiladi (0.61 da ham şunday edi), demak "kelişilgan"
  turgan bölsa hujjatga tegilmagan. Bekor, kutilayotgan va rad etilgani ötmaydi.
- **Şu bazada kelişuvga heç yuborilmagan hujjat ötadi** (`Round == 0`): almaşuvdan kelgan yoki kelişuv talabi keyin yoqilgan. Aks
  holda yangilanişdan keyin navbat bunday hujjatlarda töxtab qolardi. Çegara: uni navbat turganda tahrirlab, kelişuvga
  yubormasa, buni bilib bölmaydi va u ötadi. Faqat 0.61 dan töxtab qolgan navbatga tegişli.

**0.61 dagi kelişuvga iz keyin yoziladi** (`approvalBeforeWrite`). 0.61 mazmunni yozişdan oldin va keyin soliştirardi, iz
kiritilgaç soliştiriladigan narsa qolmadi va har qanday yozuv izsiz kelişuvni bekor qilardi. Endi birinçi yozuvdan oldin
hozirgi mazmunning izi yoziladi: 0.61 da özgariş kelişuvni bekor qilgani uçun "kelişilgan" turgan hujjatda bu aynan
kelişilgan mazmun.

- **Kelişuvi şart qoralamaga yozilmaydi:** 0.61 da şu qoidani aylanib ötadigan sakkizta yöl bor edi, demak qoralamadagi
  "kelişilgan" ga işonib ötkazib bölmaydi. Ötkazilgan va navbatdagi hujjat esa şu mazmun bilan allaqaçon ötkazilgan edi.
- **Iz yozilmasa hujjat ham yozilmaydi.** Aks holda izsiz qolgan kelişuv keyingi yozuvda özgargan mazmunga bog'lanardi.
- Boşqa qoidadagi iz (`approvalPrintRule` oşirilsa) ham xuddi şunday: kelgusi yangilanişda bu hodisa takrorlanmaydi.

**Sörov tilidagi `DELETE`** (`handleQueryExec`) hujjatni öçirişga belgilaydi, demak u ham ataylab qilingan amal: formadagi
belgilaşdagi uç şart qöyiladi - qayta ötkaziş ketmayotgan bölsin, hujjat tahrirlanmayotgan bölsin, navbatdan va tiklaş
yozuvidan şu tranzaksiyaning özida çiqsin. Avval belgi keyin olinsa, navbat hujjatni qayta ötkazib qöyardi.

**Yaratib, darhol ötkazadigan amallar** (`runProcessor`, `onecCreateDoc`). Hujjat yaratiş va ötkaziş - ikki tranzaksiya, orada
sörov uzilsa ötkaziş bekor bölardi. 1C sinxronlaşida bu qaytarib bölmaydigan xato edi: keyingi sinxronlaş hujjatni 1C kaliti
böyiça topadi va "bor" deb ötkazib yuboradi.

- **Uziliş faqat yozişgaça hisobga olinadi,** yozuv boşlangaç amal oxirigaça boradi. 1C'da çegara har hujjatga alohida:
  uzilgandan keyin yangi hujjat boşlanmaydi, qolganini keyingi sinxronlaş oladi.
- **Qayta ötkaziş tugaşi yaratişdan oldin kutiladi,** 1C'da ham (işlovda avvaldan şunday edi).
- Çegara: aynan şu ikki qadam orasida dastur öçirilsa, hujjat qoralamada qoladi. Tiklaş yozuvi (`unposted/`) bu yerda
  yozilmaydi: u avval ötkazilgan hujjat uçun, bu esa hali heç qaçon ötkazilmagan.

**Fonda tiklaş qulfni kutadi** (`restoreInBackground`). Baza javob bermaganda tiklaş fonga ötadi va avval qulflarni oladi. Qulf
band bölsa u indamay voz keçardi. Ikki holat: almaşuv tugaşini qayta ötkaziş kutib turgan; davriy tiklaşning özi hujjatni
hali boşatmagan.

- **Birinçi uriniş darhol, kutiş faqat rad etilsa.** Qulf boş bölsa hujjat bir lahza ham "qoralama" bölib körinmaydi.
- **Kutilayotganda hujjat band emas,** uni özgartiriş mumkin. Bu xavfsiz: tiklaş versiyani soliştiradi.
- **Çaqiruvçining ruxsati meros olinmaydi** (`outsideGate`): davriy tiklaş tugagaç u kuçini yöqotadi, fondagi iş esa özini hali
  qayta ötkazişdan himoyalangan deb bilardi.

## Relizdan oldingi oxirgi tekşiruv: qulf tartibi (2026-12-28, 0.62)

**Avval `s.gate`, keyin `s.docs`.** Ikki qulf bor: qayta ötkazişdan himoya (`api/postgate.go`) va hujjatning özi
(`api/docgate.go`). Guruhlab ötkaziş hujjatni band qilib, keyin birinçisini kutardi, almaşuv esa birinçisini uşlab turib
hujjatni kutadi. Orada qayta ötkaziş boşlansa, u almaşuv tugaşini kutadi, yangi kirişlarni esa töxtatadi: uçalasi qotadi.
Hamma amalda tartib bitta bölsa bunday halqa hosil bölmaydi. `s.gate` ni olmaydigan amal (oddiy saqlaş, bosqiç) hujjatni
band qilib, heç narsani kutmaydi - u xavfsiz.

**Hujjatni oçiş tahrirning oraliq holatini körsatmaydi** (`docGate.read`). Avval öqişdan keyin faqat "hozir tahrir ketyaptimi"
deb qaralardi: tahrir öqiş davomida boşlanib tugab ulgursa, qoralama qaytardi. Endi tahrirlar sanaladi.

- **Sanoq har hujjatga alohida.** Umumiy sanoq bölsa, katta almaşuvda har hujjat tugaganda hamma oçilayotgan hujjat qayta
  öqilardi. Yozuv öqiyotgan bor ekan turadi, oxirgisi ketgaç öçadi - xotirada yig'ilmaydi.
- **Tahrir öqişni kutadigan qulf tanlanmadi:** unda sekin öqiş tahrirni uşlab turardi. Qayta öqiş esa bir necha millisekund.
- **Sarlavha va jadval qismlari bitta holatdan** (`fetchOneState`): ular alohida sörovlarda öqiladi, oddiy saqlaş esa sanalmaydi.
  Jadval qismi bor hujjatda sarlavha oxirida yana öqilib, versiyasi soliştiriladi (har yoziş uni oşiradi). Narxi - bitta
  qöşimça sörov, jadval qismi yöq hujjatda u ham yöq.

**Tahrir ortasida boşqa birov yozgani tahrirga qöşilmaydi** (O26, `repostEdited`). Bekor qiliş va ötkaziş orasida hujjat bazada
qoralama, yangi mazmun esa versiyani tekşirmay yozilardi: orada yozilgan sana yoki summa tahrir bilan birga, uni heç kim
körmasdan ötib ketardi.

- **Yoziş ham, ötkaziş ham aniq versiyaga bog'langan.** Mos kelmasa tahrir rad etiladi. Eski mazmun ham qaytarilmaydi: hujjat
  boşqa odam yozganiça qoladi va `restore_changed` bilan navbatga tuşadi. Tahrirlagan odam 409 va "ötkazilmagan holda qoldi"
  degan matnni köradi.
- **Sörov tilidagi `UPDATE` formadagi qulflarni oladi:** avval `s.gate`, keyin `s.docs`, `DELETE` bilan bir xil. Narxi: qayta
  ötkaziş ketayotganda `UPDATE` navbatda yöq qoralamalarga ham yozmaydi (formadan saqlaş mumkin). Bu administrator amali, u
  birdaniga minglab hujjatga tegadi - tugaşini kutgani xavfsizroq.

**Almaşuv xabari ham hujjatni şu yöl bilan öqiydi** (O29, `exchangeCurrent`). Avval faqat ketayotgan tahrir kutilardi: öqiş
paytida boşlanib tugagan tahrir (oddiy xabarda) yoki röyxat olingandan keyin tugagani (töliq xabarda) qoralama bölib ketardi.

- **Töliq xabarda har hujjat navbati kelganda qayta öqiladi.** Röyxat olingan payt bilan navbat orasida tahrir bölganini
  bilib bölmaydi: sanoq faqat öqiyotgan bor ekan turadi. Narxi - har hujjatga bitta qöşimça sörov, töliq xabar esa kam
  yuboriladi.

## Ötkazilgan hujjat tahriri bitta tranzaksiyada (2026-12-28, 0.63)

0.62 da tahrir uç tranzaksiya edi (bekor qiliş, yoziş, ötkaziş) va xatoda eski holat alohida amal bilan qaytarilardi. Uç kamçiligi
bor edi: röyxat va hisobotlar oraliq holatni körardi; uzilgan tahrirni tiklaş uçun yozuv, navbat va fon işi kerak edi; rad
etilgan tahrir ham tannarxni özgartirişi mumkin edi (hujjat qayta ötkazilardi, skript esa partiyani bugungi qoldiqdan tanlardi).

**Yeçim - oçiq tranzaksiya ustidagi Engine** (`storage.TxEngine`), `document` va `posting` kodi özgarmaydi. Körilgan boşqa yöllar:
yangi harakatlarni oldindan hisoblab, faqat farqini yoziş (skript eski harakatlarsiz holatni körişi kerak, buni sörov tili
darajasida ayiriş qimmat) va ikkala usulni sozlama bilan qoldiriş (ikkita kafolat - ikki barobar sinov). Eski usul olib taşlandi.

- **Band kalitni kutmaymiz, boşidan boşlaymiz.** Tahrir eski kalitlarni oladi, yangilari esa skriptdan keyin maʼlum böladi. Ularni
  uşlab turib kutiş ikki tahrirni bir-biriga tiraydi. Şuning uçun keyingi qulflar kutmaydi: band bölsa tranzaksiya bekor
  bölib, hamma maʼlum kalit boşida, bir tartibda olinadi. Narxi: 8 işçi beşta tovarni töxtovsiz almaştirib tahrirlasa,
  PostgreSQL'da tahrirlar soni eski usuldagidan kam (8 soniyada 187-220, eskisida 309-347). Tovar almaşmasa yöqotiş yöq.
- **Muddat ikkiga bölingan.** Qulf kutgan heç kimni töxtatmaydi, qulf olgani esa boşqalarni kuttiradi: birinçisi 10 s, ikkinçisi
  PostgreSQL'da 15 s, SQLite'da 4 s (yozuvçi bitta, boşqalar 5 s kutadi). Skript va uning sörovlari ham şunga kiradi.
- **COMMIT javobi yöqolsa bazadan söraladi** (`txid_status`, 5 s gaça, har 100 ms da). Uç javob: yozilgan, yozilmagan, nomaʼlum.
  SQLite'da tranzaksiya raqami yöq, hujjat versiyasi qaraladi - faqat COMMIT xato bilan qaytgan bölsa: hali ketayotgan
  COMMIT keyin yozilişi mumkin, unda javob darhol "nomaʼlum" (`CommitError.Pending`). Nomaʼlumdan keyin versiyasiz takror
  sörov bir marta rad etiladi (`unsureEdits`): bu xotirada, server qayta işga tuşsa yoki ikkinçi server bölsa işlamaydi.
  Interfeys versiyani har doim yuboradi, u yerda buni versiyaning özi tutadi.
- **Taşqi tasdiq (`post_external`) tahrirda söralmaydi.** Sörov oçiq tranzaksiya içida bölardi; xato bölsa çek çiqib, tahrir bekor
  bölardi. Tasdig'i yöq hujjat (maydon sxemaga keyin qöşilgan) rad etiladi: bekor qiliş, özgartiriş, qayta ötkaziş aytiladi.
- **Rad etilgan tahrirdan qoladigani** - faqat kelişuv izi (`approvalBeforeWrite`): u tranzaksiyadan oldin, hujjatning HOZIRGI
  mazmuni uçun yoziladi, kelişuv kuçida qoladi. Zarari yöq.
- **`unposted/` mexanizmi qoldi:** almaşuv hali uç tranzaksiya, 0.62 dan qolgan yozuvlar ham tiklanişi kerak.

**Yöl-yölakay topilgan va alohida tuzatilgan xatolar:**

- Unpost harakatlarni qulfdan oldin öqib, qulf kutilganda qayta ötkazilgan hujjatning yangi harakatlarini kaliti olinmagan holda
  öçirardi. Versiya oxirida rad etardi, lekin ungaça özaro kutiş bölardi. Endi hujjat qatori harakatlardan oldin olinadi.
- `sys_unpost_log` oçiq tranzaksiya içida yaratilardi: yangi PostgreSQL bazasida bir vaqtdagi birinçi ikki bekor qilişdan biri
  "takror" xatosini olardi.
- Bir xil sana-vaqt: yangi kirimdan keyin turadigan sotuv bölsa ham ketma-ketlik belgisi qöyilmasdi (faqat keyingi sana qaralardi).
- Mapping yozişi va Unpost qulflarni teskari tartibda olardi; mapping oçiq tranzaksiya içida puldan ikkinçi ulaniş sörardi.

**Tekşirildi:** tasodifiy 1440 amal (Savdo, 12 ketma-ketlik) eski va yangi usulda bir xil natija berdi: javob kodlari, harakatlar,
provodkalar, hujjatlar va belgi; 556 rad etilgan tahrirning birortasi bazada iz qoldirmadi, eski usulda esa 15 tasida harakatlar
özgarib qolgan. Tezlik (p50, 1 / 10 / 100 qator): SQLite 7,0 -> 4,1, 10 -> 7,0, 41 -> 35 ms; PostgreSQL 8,0 -> 6,3, 18 -> 9,8, 115 -> 45 ms.

## Hisoblar rejasidan aylanma-saldo ajratildi (2026-12-29)

- Avval (2026-09-19) aylanma-saldo jadvali hisoblar röyxatining ustida turardi. Foydalanuvçi rejani oçganda birinçi bölib
  hisobotni körardi, röyxat pastda qolardi; 1C'da ham reja va aylanma-saldo vedomosti alohida.
- Jadval öçirilmadi, öz sahifasiga köçirildi: `#/turnover/<Registr>` da guruh hisoblar jami yöq, bu jadvalda bor
  (`rollup: true`). Ikkinçi sahifadan birinçisiga va rejaga tugma qöyildi.

## Savdo: soliq rejimi sana bilan (2026-12-29)

- **Sabab:** rejim konstantada va taşkilot kartoçkasida, sanasiz turardi. Rejim almaşgandan keyin eski hujjatni qayta ötkaziş uni
  yangi rejimda hisoblardi: QQS tölovçining 10 000 sömlik partiyasi 11 200 bölib qolardi, QQSli eski sotuv esa rad etilardi.
- **Davriy registr + kiçik hujjat** (narxlar kabi: `Prices` va `PriceSetup`). Oddiy davriy registr yetmadi: uning yozuvi API va
  formadan faqat qöşiladi, xato kiritilgan rejimni tuzatib bölmasdi. Hujjat bekor qilinadi, tuzatiladi va tarixi bor.
- **Rejim hujjatning sanasi va vaqtidan amal qiladi, butun kunga yoyilmaydi.** Kunga yoyilsa, kun örtasida kiritilgan rejim ertalabki
  hujjatga ham tegişli bölardi, tölik qayta ötkaziş esa (hujjatlar vaqt böyiça) ertalabki hujjatni rejimdan oldin ötkazib,
  rad etardi. Boşqa kun tanlansa soat 00:00 (`time_of_day: start`).
- **Standart rejim yöq.** Belgilanmagan sanada hujjat ötmaydi: jimgina "aylanmadan soliq" deyilsa, xato soliq hisobotida
  çiqardi. Eski konstanta va maydon öçirildi - ikkinçi manba qolmasin.
- **Stavkalar (12, 6, 4%) hali konstantada, sanasiz.** Kirim va sotuvda stavka qatorda saqlanadi, kassa çeki esa uni ötkazişda qayta
  oladi: stavka özgarsa, eski çekni qayta ötkaziş uning QQSini özgartiradi. Kerak bölsa alohida qaror.
- Kassa qaytarişida rejim asl çek sanasidan olinadi: aks holda QQSsiz sotilgan tovar qaytganda QQS kamayib ketardi.

## `ledger_balances.list` qulf ostida qatorma-qator tekşiriladi (2026-12-29)

- **Nima buzilgan edi.** `list()` hisobni `get()` orqali ham öqirdi va qulfdan keyin faqat uning jamisi (debet, kredit, qoldiq)
  solişturilardi. Yangi hujjat jamini doim özgartiradi, şuning uçun u ushlanardi. Tahrir esa subkonto yoki sanani jamini
  özgartirmasdan almaştiradi: oyni yopiş eski tovarga provodka yozardi.
- **Yeçim.** Sörov parametrlari bilan saqlanadi va tranzaksiya içida aynan takrorlanadi; subkonto va qoldiq solişturiladi.
  Jami endi faqat skript `get()` ni çaqirganda tekşiriladi: u `as_of` ni bilmaydi va keyingi oy hujjatlari behuda uriniş berardi.
- **`ListLedgerTurnover` `storage.TxReader` dan `storage.Tx` ga ötdi.** Tranzaksiya qobiqlari (`partTx`, `upToTx`) bu usulni
  unutsa, dastur yig'ilmaydi. `upToTx` `Tx` ni içiga oladi, u yerda usul çegarasiz ötib ketardi: buni
  `TestLedgerList_RepostToDate` ushlaydi.

## Mapping manba hisoblarini ham qulflaydi, Unpost hosil bölgan qatorni qulf ostida öqiydi (2026-12-29)

- **Nima buzilgan edi.** Mapping faqat nişon hisoblarini qulflardi. Manba hujjatining tahriri nişonda hali yöq qatorni körmasdi,
  mapping esa eski summani yozardi. Teskari tartibda ham: Unpost hosil bölgan qatorlarni qulfdan oldin öqirdi, oraga mapping
  kirsa, uning qatori egasiz qolardi. SQLite'da ham şunday edi: Unpost bu öqişni `BeginTx` dan oldin qiladi.
- **Hujjat qatori emas, hisob qulflanadi.** Hujjat böyiça qulf manbada hali körinmagan yangi hujjatni uşlamaydi va minglab
  qator talab qiladi. Hisob kaliti ötkaziş oladigan kalitning özi, yangi qulf turi kerak bölmadi.
- **Narxi va uni kamaytiriş.** Mapping yozayotganda şu hisoblarga ötkaziş kutadi. Şuning uçun tarjima qulfdan oldin qilinadi,
  qulf ostida faqat yangi provodkalar tarjima qilinadi, özgarmagan hujjat qatorlari qayta yozilmaydi va yopilgan davr eng erta
  sana böyiça bir marta tekşiriladi. 22 000 provodka, PostgreSQL: birinçi yoziş 3,9 -> 0,8 s, qayta yoziş 8,1 -> 0,4 s.
- **Yangi kalit kutilmaydi.** Mapping hamma maʼlum kalit bilan boşidan boşlanadi; kalitlar faqat köpayadi, demak takror çekli.
  Unpost `storage.LockMore` bilan sinab köradi, band bölsa boşidan boşlaydi (5 marta, keyin `ErrStaleState`).
- **Qolgani:** qayta hisoblaş tuzatişlarida (`api/calcrecalc.go`) umumiy qulf yöq edi - O39, pastda alohida bölim.

## PostgreSQL bilan aloqa jim qolganda (2026-12-29)

- **Nima buzilgan edi.** Muddat tugaşi kontekstni bekor qilardi, `lib/pq` esa bazaga "töxta" xabarini yuborib, öşa ulanişda javobni
  öqişda qolardi. Tarmoq jim bölsa (kabel, VPN, NAT) javob ham, xabar ham yetib bormaydi: sörov qaytmasdi, puldagi ulaniş band
  edi. Bazada tranzaksiya TCP keepalive gaça (standart 2 soat) oçiq qolib, qulflari boşqalarni kuttirardi.
- **Ikki tomon alohida tuzatildi**, çunki jim tarmoqda biri ikkinçisiga heç narsa ayta olmaydi. Dastur soketni yopsa, baza buni
  bilmaydi; baza tranzaksiyani bekor qilsa, dastur buni körmaydi.
- **Dastur tomoni - drayver qobig'i** (`storage/postgres/silent.go`). Doimiy öqiş muddati (`SetReadDeadline`) tanlanmadi: uzoq
  hisobot yoki indeks quriş ham bir neça daqiqa javobsiz turadi. Kuzatuv faqat kontekst bekor bölgandan keyin boşlanadi:
  2 soniya, COMMIT uçun 10 soniya (javobsiz COMMIT ning yakuni nomaʼlum). `lib/pq` ni yangilaş bazadagi qulfni boşatmaydi,
  şuning uçun alohida iş.
- **Baza tomoni.** Tahrir tranzaksiyasida `idle_in_transaction_session_timeout` va `statement_timeout` 20 soniya (öz muddatimiz 15,
  sog'lom tarmoqda birinçi biz töxtaymiz). Eng yomon holatda qulf 40 soniya turadi: sörov bajarilayotganda aloqa yöqolsa, u
  20 soniyagaça işlaydi, keyin yana 20 soniya buyruq kutiladi. Boşqa hamma tranzaksiyaga 1 daqiqa.
- **Narxi.** Oddiy sörovda farq ölçanmadi (0,11 ms), tahrirga bitta qöşimça buyruq (0,1 ms).
- **Qolgani.** Oddiy ötkazişda dastur tomonida muddat yöq: jim tarmoqda sahifa yopilgunça yoki TCP keepalive (Go'da taxminan 2,5
  daqiqa) gaça kutadi, bazadagi qulf esa 1 daqiqada boşaydi. Baza katta javobni yuborayotganda tarmoq jim qolsa, uni faqat TCP
  muddati uzadi (`tcp_user_timeout`, Windows'da yöq). PgBouncer `transaction` rejimida ulaniş sozlamasi boşqa mijozlarga ham
  ötadi: u yerda muddatni bazaning özida beriş kerak.

## Hisob-kitob registrini qayta hisoblaş qulf ostida (2026-12-29)

- **Nima buzilgan edi.** Yozuvlar tranzaksiyadan oldin öqilib, tuzatişlar qulfsiz yozilardi. Tuzatiş - farq, uning summasi
  registrdagi oldingi tuzatişlarga bog'liq: ikkinçi qayta hisoblaş birinçisining natijasini körmasa, farq ikki marta yoziladi.
  Unpost tuzatişlarni `recorder_id` böyiça öçiradi, lekin undan keyin yozilgani egasiz qolardi. SQLite'da ham şunday edi.
- **Butun registrga bitta kalit** (`document.RecalcLock`, `calc:<registr>`). Xodim yoki siqib çiqariş guruhi böyiça kalitlar
  tanlanmadi: qayta hisoblaş baribir registrni töliq öqiydi va uni faqat admin yurgizadi, minglab kalitning foydasi yöq.
- **Ötkaziş kalitni olmaydi.** Qayta hisoblaşdan keyin ötkazilgan hujjat ham keyingi qayta hisoblaşni talab qiladi, demak
  kutişning maʼnosi yöq. Unpost esa kalitni faqat hujjatning şu registrda yozuvi va rejada `prorate` turi bölsa oladi.
- **Avval qulfsiz qaraladi.** Tuzatadigan narsa bölmasa, tranzaksiya oçilmaydi: takroriy çaqiruv heç kimni kuttirmaydi. Bor bölsa,
  hisob qulf ostida boşidan qilinadi, birinçi natija yozilmaydi.
- **Narxi.** Qulf turgan vaqt (öqiş, hisob va yoziş): 10 000 yozuvda PostgreSQL 0,2 s, SQLite 0,4 s; 90 000 yozuvda 2 s va 5 s.
  SQLite'da yozuvçi bitta, şuning uçun u yerda şu vaqt hamma yozişni kuttiradi.
- **Qolgani:** taqiqlaş sanasi tekşirilmaydi, tuzatiş yopilgan davrga ham yoziladi - O40.

## Kirim olib qöyilganda oldingi sanalardagi minus (2026-12-29)

- **Hodisa.** 1-yanvar kirim 10, 5-yanvar sotuv 10. Kirim 10-yanvarga suriladi: hozirgi qoldiq 0, tahrir ötadi, 5-yanvarda esa
  -10. Kirim bekor qilinib, keyin kelgan boşqa kirim hozirgi qoldiqni yopib tursa ham şunday. Bu 0.59 dagi ogohlantirişning
  (c) çegarasi edi.
- **Rad etilmaydi**: 0.59 dagi qaror (Ibrohim) - ogohlantiriş. Rad etiş kerak bölsa, alohida qaror.
- **Bir payt emas, oraliq tekşiriladi.** Amal qöşgan va olgan harakatlar sana böyiça yig'iladi; yig'indi manfiy turgan
  oraliqda qoldiq avvalgidan kam (`balanceDrops`). Faqat şu oraliqda minus qidiriladi (`Tx.FirstNegative`). Şunda oldindan bor
  va amal tegmagan minus aytilmaydi, keyinroq yopilib ketgan minus esa topiladi. Oraliq bölmasa sörov ham yöq.
- **Alohida kod** (`past_negative`): `past_shortage` "hujjatning özi kirimdan oldin turibdi" degani va kirim vaqtini tekşirişni
  aytadi, bu yerda esa yetmay qolgani boşqa hujjat. Matn ham, `at` ham boşqa. Eski kod va uning şarti özgarmadi: kirimdan oldin
  turgan sotuv qayta saqlansa, u avvalgidek yana aytiladi.
- **Bekor qiliş javobi** ogohlantiriş bölgandagina 200, aks holda avvalgidek 204: eski mijoz dasturi uçun oddiy holat özgarmaydi.
- **Kim söramaydi**: qayta ötkaziş navbati, bazalar almaşuvi, 1C'dan yuklaş - 0.59 dagi sabab bilan.
- **Tekşiruv**: tasodifiy amallar (60 xil ketma-ketlik, yig'indi jadvali bilan va usiz, ikkala baza) oddiy hisob bilan
  solişturiladi (`TestPastShortage_Random`).
- **Narxi**: 200 000 yozuvli registrda oxirgi oydagi tahrir SQLite'da 0,04-0,28 s, PostgreSQL'da 0,01-0,10 s; 100 000 keyingi
  yozuv oralig'ida eng köpi 0,87 s va 0,16 s. Qoldiqni kamaytirmagan tahrirda qöşimça sörov yöq.
- **Qolgani**: yangi orqa sanali çiqim avvalgidek faqat öz sanasida tekşiriladi, undan keyingi hujjatga yetmay qolişi aytilmaydi
  (0.59 dagi (b) çegara).

## Ekrandagi son va xom son ajratildi (2026-12-29)

- **Hodisa.** Inglizça interfeysda forma 50000 ni `50,000` qilib körsatardi, `normNum` esa yolg'iz vergulni kasr belgisi deb
  olib, 50.000 öqirdi. Faqat sana özgartirilganda ham bazaga 50 yozilardi. Qoida "foydalanuvçi qaysi belgi bilan yozmasin,
  töğri öqiladi" degan niyatda kiritilgan, lekin özimiz yozgan matnni qayta öqişda sinalmagan edi.
- **Qoida.** Ajratgiç vergul yoki nuqta bölgan formatda undan keyin aynan uç raqam bölsa - minglar, aks holda kasr: `12,5` va
  `0,500` avvalgidek kasr. Format özi körsatgan matn qayta öqilganda doim öşa son çiqadi, test buni 7 xil belgi juftida
  tekşiradi.
- **Xom qiymat `normNum` dan ötmaydi.** Ilgari serverdan kelgan `1.234` ham şu funksiyadan ötkazilardi; yangi qoida bilan nuqta
  ajratgiçli formatda u 1234 bölib qolardi. Endi maydonga xom qiymat faqat `setNumInput` bilan yoziladi, `normNum` faqat
  ekrandagi matn uçun. Şart (`condMatch`) va solişturuv (`sameRaw`) ham xom qiymatning özini oladi.
- **Rad etilgan**: maydonda xom qiymatni alohida saqlab, matn özgarmagan bölsa öşani qaytariş. Qölda yozilgan `75,000` baribir
  75 bölib qolardi.
- **Qolgani:** jadvalga qöyiş va CSV - O42.

## Tahrirda taqiqlaş sanasi Commit oldidan yoziladi (2026-12-29)

- **Hodisa.** Davr yopuvçi hujjat tahriri avval eski yopilişni bekor qiladi, yaʼni taqiqlaş sanasini qaytaradi. Alohida bekor
  qilişda bu oxirgi qadam, tahrirda esa undan keyin yangi mazmun yoziladi va hujjat qayta ötkaziladi. Yolg'iz qulf şu vaqt
  davomida turardi: hamma ötkaziş kutardi, bir xil kalit yozilsa deadlock.
- **Qaror.** `TxEngine` qöriqlanadigan sozlamani (`GuardedSetting`) bazaga darhol yozmaydi: tranzaksiyaning özi yangi qiymatni
  xotiradan köradi, baza esa Commit oldidan, bitta yolg'iz qulf ostida yangilanadi.
- **Evaziga solişturiş.** Qulf oldin olinmagani uçun öqilgan qöriqlanadigan sozlamalarning hammasi (sana, rol sanalari,
  ketma-ketlik belgisi, `period_close:<id>`) qulf ostida qayta öqiladi. Farq bölsa tahrir boşidan boşlanadi va hamma tekşiruv
  yangi qiymat bilan ötadi. Ilgari faqat sana va rol sanalari solişturilardi, qolganini erta olingan qulf himoya qilardi.
- **Rad etilgan**: qulfni boşida olib, band bölsa tranzaksiyani qaytadan boşlaş. Deadlock yöqolardi, lekin tahrir davomida
  hamma ötkaziş baribir kutib turardi.

## Matn jadvalidagi ikki xil öqiladigan son söraladi (2026-12-29)

- **Hodisa.** Inglizça Excel'dan nusxa olingan `50,000` jadvalga 50 bölib tuşardi: server yolg'iz vergulni kasr belgisi deb olardi.
  Bu qoida 1C nusxasi (`1 234,50`, `2,500` kg) uçun töğri, inglizça Excel uçun esa 1000 marta kam. Matnning özidan ikkalasini
  ajratib bölmaydi.
- **Qaror.** Vazifa bitta katakdan emas, sörovdagi hamma sondan aniqlanadi. Dalil: ikkala belgi bor son, takrorlangan ajratgiç,
  uç raqamdan boşqa uzunlikdagi kasr, böş joy bilan ajratilgan minglar. Dalil bölmasa yoki dalillar zid bölsa taxmin
  qilinmaydi: `ambiguous_number` va foydalanuvçiga bitta savol. Tekşiruv yozişdan oldin, `partial` da ham.
- **Nuqta.** Xom qiymatda (xlsx katagi, API) u doim kasr va vergul haqida heç narsa aytmaydi: bir faylda sonli katak `12.5` va
  matn katak `50,000` birga uçraydi. Ekran matnida (`group` berilgan) nuqta ham dalil, lekin foydalanuvçining öz formatida
  minglar nuqta bilan ajratilmasa, yolg'iz `1.234` söralmaydi - kasr.
- **Rad etilgan**: (a) foydalanuvçining son formatini serverga yuborib, matnni şunga qarab öqiş: nusxa boşqa dasturdan keladi,
  inglizça interfeysda 1C nusxasi 1000 marta köp bölib qolardi; (b) şubhali katakni belgilab qöyiş: yuzlab qatorda bir xil
  belgi, katalog importida esa belgilaydigan joy yöq; (c) maydon aniqligi (`scale`) dalil bölişi: narx 2 xonali maydonga 3
  xonali kasr bilan ham keladi.
- **Tekşiruv qaytadan söraydi.** Import oynasida «Tekşiriş» eski javobni unutadi, «Yuklaş» uni işlatadi: xato bosilgan javobni
  tuzatiş uçun faylni qayta tanlaş şart emas. Javob yuborilgan qatorlarga boğlangan (`postRows`): ustun mosligi yoki sarlavha
  belgisi özgarsa boşqa sonlar ketadi, eski javob ularga tegişli emas.

## Qayta hisoblaş tuzatişining sanasi (2026-12-29)

- **Hodisa.** Taqiqlaş sanasi ötkaziş, bekor qiliş va mapping'da tekşirilardi, qayta hisoblaşda esa yöq: tuzatiş yopilgan davrda
  röyxatga olinib, topşirilgan oy yig'indisini özgartirardi. Uni oçiq davrdagi hujjatning bekor qilinişi ham öçirib yuborardi.
- **Qaror.** Tuzatişning kuni - `registration_period`, amal qiliş davri (`period_start`) emas: 1C'dagi kabi ötgan oyning yozuviga
  tuzatiş joriy oyda röyxatga olinadi, yopilgan oy özgarmaydi. Yozadigan narsa bölmasa sana tekşirilmaydi: takroriy çaqiriv
  avvalgidek xatosiz.
- **Yetim tuzatiş.** Asl yozuvi yöq va yopilgan davrda qatori bor tuzatiş joyida qoladi, soni javobda aytiladi. Butun amalni rad
  etiş eski bazada bitta şunday qator tufayli qayta hisoblaşni butunlay töxtatib qöyardi. Bir recorder'ning qatorlari
  bölinmaydi: öçiriş faqat `recorder_id` böyiça (AGENTS 8).
- **Xato matnida hujjat sanasi yöq**: tuzatişning kuni hujjatniki emas. Interfeys davr qaysi kungaça yopilganini va yozuv
  qaysi kunda röyxatga olinişini aytadi (`info.entry_date`).
- **Skript bergan sana (O43).** Xuddi şu qoida hujjat yozuvlari uçun ham: `registration_period` hujjat sanasidan boşqa bölsa,
  ötkaziş, bekor qiliş va tahrir şu kunni ham tekşiradi. Eng erta kun tekşiriladi: minglab qatorli hujjat sanani bir marta
  öqiydi.
- **Davr yopuvçi hujjat** özi yopgan davrga yoza oladi, undan oldin yopilganiga esa yöq. Şuning uçun bekor qilişda sana avval
  qaytariladi, keyin yozuvlar tekşiriladi: hammasi bitta tranzaksiyada, rad etilsa sana ham joyida qoladi.
- **Rad etilgan**: yozuvi özgarmaydigan tahrirga ruxsat beriş. Bekor qiliş va qayta ötkaziş yozuvni öçirib, yangisini yozadi;
  yangi skript natijasi eskisidan farq qilişi mumkin, 1C ham bunday yozuvni rad etadi.

## UUID yozuvini kim tekşiradi (2026-12-29)

- **Hodisa (O37).** `uuid.Parse` PostgreSQL'dan köp yozuvni qabul qiladi: `urn:uuid:...` va çetida istalgan belgi turgan 38
  belgili matn. Şunday qiymat "UUID" deb himoyasiz (SAVEPOINT'siz) öqilardi, baza rad etardi va hujjatning butun tranzaksiyasi
  buzilardi.
- **Qaror.** `storage.IsUUID` "ha" degan har bir yozuvni PostgreSQL ham qabul qiladi, teskarisi şart emas: `{defissiz}` kabi kam
  uçraydigan yozuv SAVEPOINT bilan öqiladi va baribir topiladi. Test röyxatni haqiqiy bazadan tekşiradi.
- **UUID bölmagan kalit - xato emas, "yöq"**: skript hujjat maydonidagi matn bilan qidirişi mumkin, SQLite ham böş natija beradi.
- **Rad etilgan**: (a) `urn:uuid:...` ni oddiy UUID'ga aylantirib qidiriş: PostgreSQL'ning özi bunday qilmaydi, ikki bazada
  javob farq qilib qolardi; (b) har öqişga SAVEPOINT: ortiqça ikki sörov, qiymatlar esa deyarli doim töğri.

## Davr yopilişi va parallel ötkaziş (2026-12-29)

- **Hodisa (O45).** Yopuvçi hujjat skripti `query.run` bilan jamni öqiydi, keyin tranzaksiya oçiladi. Şu orada davrga ötgan hujjat
  jamga kirmay qolardi, davr esa yopilardi.
- **Qaror.** Davrdagi ötkazilgan hujjatlar izi - har hujjat turi böyiça (id, versiya) juftlari - birinçi sörovdan oldin va
  sozlamalarning yolğiz qulfi ostida solişturiladi. Avval soni va versiyalari yiğindisi solişturilardi: bitta hujjat bekor
  qilinib, örniga boşqasi ötsa ikkalasi ham özgarmasdi (tekşiruvda topildi). Juftlar xeşlari qöşiladi, 500 000 hujjat -
  0,3-0,4 soniya. Sörov bermagan skript heç narsa tölamaydi.
- **Bitta çegara - kun oxiri.** Taqiqlaş sanasi butun kunni yopadi, hujjat esa soat 10:00 da bölişi mumkin. Skriptdagi `period` va
  `header.date`, ketma-ketlik va iz `storage.ClosedThrough` dan foydalanadi. Rad etilgan: hujjatning özini 23:59:59 ga suriş -
  API bergan sana özgartirilmaydi (AGENTS 70).
- **Rad etilgan**: (a) sörovlarni qulf ostida qayta bajariş - tranzaksiya öz harakatlarini ham köradi, natija doim farq qilardi;
  (b) sozlamalar qulfini boşida oliş - hamma ötkazişni kuttirardi va qulflar tartibini buzardi (O35, AGENTS 86).
- **Keyingi davr hujjatlari hisobga olinmaydi**, aks holda band bazada yopiliş tugamasdi. Hisob-kitob registriga yozadigan hujjat
  turi bundan mustasno: uning yozuvi hujjat sanasidan boşqa kunga tuşişi mumkin.
- **O46.** Bekor qilişda sana faqat u hozir ham şu hujjat qöygan kun bölsa qaytariladi, bu sozlamalar qulfi ostida hal qilinadi.
  Keyinga surilgan bölsa - rad etiş, oldinga surilgan yoki olib taşlangan bölsa - hujjat bekor qilinadi, sana joyida qoladi.
  Rad etilgan: sananing faqat qiymatini solişturiş - şu orada kunni boşqa hujjat qayta yopsa, qiymat bir xil qoladi.
- **Bir kunni bir neçta hujjat yopgan bölsa (O48)** sanani faqat oxirgisi qaytaradi. Kunni yopganlar tartib bilan
  `irmoq_settings` da saqlanadi, jadval va baza formati özgarmaydi. Ötkazişdan çiqqan hujjat röyxatdan olinadi.
- **Eski yozuvlar.** Tartib saqlanmagan, uni hujjat raqami yoki vaqti isbotlamaydi. Kunni yopgan boşqa ötkazilgan hujjat bölsa,
  bekor qiliş rad etiladi; yöl - taqiqlaş sanasini oldinga suriş. Yolğiz hujjat avvalgidek davrni oçadi.
- **Rad etilgan (O48)**: (a) yopilgan kunni ikkinçi hujjat bilan yopişni taqiqlaş: administrator sanani aynan qayta yopiş uçun
  suradi; (b) faqat oxirgi yopganni saqlaş: u bekor qilingaç, qolgan ikkitasidan qaysi biri keyin yopgani bilinmasdi.

## Hisobga tegişli yozuv kaliti (2026-12-30)

- **Hodisa (O16).** Şaxsiy sozlama, SI qoralamasi va takroriy sörov javobi login matni bilan saqlanardi. Login öçirilib, şu nom bilan
  boşqa odamga hisob oçilsa, yozuvlar unga ötardi.
- **Qaror.** Kalit - `principal.accountKey`: `#` va hisobning `ID` si. `#` login nomida bölmaydi, şuning uçun boşqa odamning logini
  bilan ustma-ust tuşmaydi. `ID` si yöq eski hisobda kalit avvalgidek login.
- **Eski yozuvlar köçirilmaydi**: yangi kalitda sozlama yöq bölsa, login böyiça yozilgani öqiladi; hisob öçirilganda yoki oçilganda
  login böyiça yozilganlari öçiriladi. Takroriy sörovning login böyiça saqlangan javobi berilmaydi: unda egasi yöq, 24 soatda
  özi öçadi. Yangilaşdan oldin yuborilib, keyin takrorlangan sörov yangi yozuv yaratişi mumkin.
- **Rad etilgan**: (a) işga tuşişda hamma kalitni yangisiga köçiriş - foydalanuvçilar fayli va baza alohida saqlanadi, yarmida
  uzilsa sozlama yöqoladi; (b) SI qoralamasida eskisini login böyiça qabul qiliş - 24 soat yaşaydi, qayta söraş arzonroq;
  (c) takroriy sörovning eski javobini xeş bir xil bölsa beriş - şu nomli yangi hisob ham uni olardi (Codex 12-qism).

## Hodisa hududi qayerdan olinadi (2026-12-30)

- **Hodisa (O15).** Tarix yozuvining hududi (`row_access` maydonlari) amal tugagaç bazadan qayta öqilardi. Yozuv şu orada boşqa
  hududga ötsa, hodisa begona hududga yozilardi.
- **Qaror.** Amal özi yozgan qator maydonlarini `noteActedRow` ga beradi, tarix şundan oladi. Köpçilik amal buni `rowCheck` orqali
  özi bajaradi: u yozuv versiyasiga bog'langan maydonlarni baribir tekşiradi. Tahrirda - özgartirişdan KEYINGI holat.
- Amal qatorni bermagan bölsa, avvalgidek joriy yozuv öqiladi: masalan `external_reset` hujjatni öqimaydi.
- **Rad etilgan**: hodisani amal tranzaksiyasi içida yoziş. Tarix yozilmasa ham asosiy amal ötişi kerak, PostgreSQL esa
  xatodan keyin butun tranzaksiyani bekor qiladi.

## Bitta bazada ikki server va almaşuv (2026-12-30)

- **Hodisa (O23).** Bir server almaşuv xabarini qabul qilayotganda hujjat vaqtinça bekor qilingan böladi. Ikkinçi server şu payt
  uçinçi bazaga xabar bersa, hujjat u yerga qoralama yoki natijasi nomaʼlum «ötkazilgan» bölib ketardi.
- **Qaror.** Tiklaş yozuvi (`unposted/`) bor hujjat kiradigan xabar berilmaydi: 409, yuborilgan raqam surilmaydi. Bitta serverda ham
  çiqariş qabul tugaşini kutadi. Narxi: qabul qilayotgan server öçib qolsa çiqariş 10-15 daqiqa rad etiladi.
- **Navbatdan çiqqan hujjatning özi ham yoziladi**: jurnal uçinçi bazani xabardor qiladi, parallel qölda ötkaziş esa versiyada
  töxtaydi. Rad etilgan: navbat qulfini ötkaziş `COMMIT` igaça uşlaş - uçinçi bazani baribir tuzatmasdi.
- **Qabul raqami maʼlumot bilan bitta tranzaksiyada.** Alohida yozilganda ikki server qabul qilgan eski xabar yangisining ustiga
  yozilardi, raqam esa kattasida qolardi: yangi mazmun qayta söralmasdi. Boşida öqilgan raqam özgargan bölsa xabar rad etiladi.
- **Qulflar tartibi bitta**: hujjat qatori, qayta ötkaziş navbati, tiklaş yozuvi, almaşuv tuguni. Boşqa tartib - deadlock.
- **Sinxronlaşda band hujjat faqat öz yönalişini töxtatadi**: javob 200, `busy` da `exchange_busy` va hujjat. 409 qaytarilsa, qabul
  qilinib ötmagan hujjatlar röyxati yöqolardi.
- **Oxirgi qöllangan xabar yutadi.** Bir hujjat ikki bazada tahrirlangan bölsa, odatda `/sync` ni boşlagan bazaning tahriri qoladi:
  u avval yuboradi. Uning yuborişi band hujjat sababli töxtagan bölsa, avval qabul qiladi va nariği bazaning tahriri qoladi.
- **Navbat nusxasi saqlanmaydi**: har hujjatda, hujjat va tiklaş yozuvidan keyin bazadan öqiladi. Narxi - O53.
- **Buzilgan tiklaş yozuvi kutilmaydi**: uni heç narsa yakunlamaydi. Hujjat qoralama bölib ketadi, jurnalga xato yoziladi (O52).
- **Rad etilgan**: (a) natijani kutmay ötkazilgan deb yuboriş va keyin tuzatiş: uçinçi baza taşqi xabarni (`outbox`) yuborib ulguradi,
  uni qaytarib bölmaydi; (b) hujjatni xabardan tuşirib qoldiriş: unga havola qilgan hujjat oldin yetib borişi mumkin.
- **O25.** Izsiz navbat (0.61) ötkazilgan mazmunni bilmaydi: qölda ötkazişga şu bazadagi kelişuv şart. «Davom etiş» qoidasi özgarmadi.

## Hujjat harakatlari oynasi, «Дт/Кт» (2026-12-30)

- **Kerak bölgani.** Hujjat provodkasini köriş uçun formani oçiş, keyin tepadagi belgini bosiş kerak edi; röyxatdan yöl yöq edi.
- **Qaror.** Bitta oyna (`showMovements`), uçta kiriş: röyxatdagi tugma, qator menyusi, ötkazilgan hujjat formasi. Formadagi belgilar
  (`effect-chip`) qoldi; maʼlumotni ikkalasi ham `loadMovements` dan oladi.
- **Tugma yozuvi konfiguratsiyaga qarab**: foydalanuvçi köra oladigan `post_ledgers` bölsa «Дт/Кт», aks holda «Harakatlar». Buxgalteriyasi yöq
  dasturda «Дт/Кт» notöğri vaʼda bölardi.
- **Huquq**: `/metadata` faqat öqiş mumkin bölgan obyektlarni beradi, registrlar şundan tanlanadi. Provodkaga huquq bor, hisoblar
  rejasi yoki maʼlumotnomaga yöq bölsa, nom söralmaydi (`preloadRefs`, `accountLabels`): bitta 403 butun sahifani yiqitardi.
- **Oyna darhol oçiladi**, maʼlumot keyin keladi: ikki marta bosiş va keç kelgan javob ortiqça oyna oçmaydi (Codex tekşiruvi).
- **Klavişlar**: `.overlay` oçiq bölsa Ctrl+S va Ctrl+Enter formaga yetmaydi - «faqat köriş» oynasi orqadagi hujjatni qayta ötkazardi.
- **Röyxatda joriy qator yöq**, şuning uçun hujjat belgilaş katakçasi (yoki yon panel) bilan tanlanadi; ikkita belgilansa tugma faol emas.
- **Rad etilgan**: röyxatda faqat ötkazilgan hujjatda faollaştiriş. Bosilganda «Harakat yöq» çiqişi sababni tuşuntiradi, öçiq tugma - yöq.

## Takroriy sörov javobi va özgargan huquq (2026-12-30)

- **Hodisa (O50).** `Idempotency-Key` bilan saqlangan javob takrorda özgarişsiz qaytardi: orada yaşirilgan maydon va hudud
  hisobga olinmasdi. Bekor qilingan rol, bloklangan hisob va `/hs/*` bundan himoyalangan edi (tekşiruv kalitdan oldin).
- **Qaror.** Saqlaş tartibi özgarmadi. Javob berilişidan oldin yozuv `id` böyiça öqiladi: yoziş doirasi hozirgi yozuvdan, qiymatlar
  birinçi javobdan, hozir yaşirin maydonlar olinadi. Eski kalitlar ham himoyalanadi. Narxi - faqat takrorda bitta öqiş.
- **409, 404 emas**: 404 da mijoz "yozilmagan" deb tuşunib, yangi kalit bilan ikkinçi yozuv oçişi mumkin. Öçirilgan va yopilgan
  yozuvga bitta matn.
- `/hs/*` javobi özgarmaydi: skriptni qayta işga tuşiriş ikkinçi yozuv beradi. Bu çeklangan hisobga servis yopiqligiga tayanadi
  (`restricted()`): u yumşatilsa, bu yer ham qayta köriladi.
- **Rad etilgan**: javob örniga tur, nom va `id` ni saqlab, oddiy öqiş javobini qaytariş. Jadvalga ustun kerak, faqat `write` bor
  hisob öqişda 403 oladi, javob şakli ham özgaradi.

## Maydon nomlari oldindan tekşiriladi (2026-12-31)

- **Hodisa.** Tengo map'da yöq kalitga `undefined` beradi: `header.notee` xatosiz ötib, hujjat notöğri harakat yozardi. Tekşiruv
  (`irmoq check`) faqat global nomlarni bilardi.
- **Ogohlantiriş, xato emas** (Ibrohim, 2026-12-31): işlab turgan konfiguratsiya yangi platformada ham oçilişi şart.
- **Faqat şakli aniq qiymat** (`CheckFields`). Özgaruvçi `=` bilan almaştirilgan, funksiya parametri yoki kalitlari dinamik yozilgan bölsa
  tekşirilmaydi; skript yoki modul özi yozgan kalit maʼlum hisoblanadi. Umumiy `.tengo` faylda maydon hamma ulagan joyda yöq bölsagina aytiladi.
- **Kalitlar har joyda har xil.** `before_write` da `object` faqat sxemadagi maydonlar (`date`, `number` yöq), ötkazişda `id` örniga `document_id`.
  Şuning uçun röyxat joy böyiça (`schemacheck.FieldsAt`), `TestFieldsMatchRunners` uni haqiqiy bajarilişdagi kalitlar bilan soliştiradi.
- **Sörov matni `query.Prepare` bilan** - bajarilişdagi tahlilçining özi, alohida qoida yöq. Matn literal yoki literallar qöşmasi bölsagina.
- **Sinov.** Repo va GishtZavod konfiguratsiyalarida yolğon ogohlantiriş yöq. Nusxada maydon nomlari ataylab buzilganda topilmagani -
  modul parametrlari, sörov natijasi va `request` qatorlari (O65).
- **Rad etilgan**: bajarilişda yöq kalitga xato beriş. `is_undefined(header.x)` bilan yozilgan işlaydigan skriptlar buzilardi.

## Öçiriş, bekor qiliş va forma oçilişi hodisalari (2026-12-31)

- **Kerak bölgani.** 1C'dagi ПередУдалением, ОбработкаУдаленияПроведения va ПриОткрытии örnida heç narsa yöq edi (O66).
- **Uçta yangi kalit, yangi `kind:` emas**: `before_delete`, `before_unpost`, `on_open`. Yozilmasa jadval ham, sörov ham qöşilmaydi.
- **Birinçi ikkitasi rad eta oladi, savol bermaydi va qiymat özgartirmaydi.** `ask` faqat formada işlardi, REST'da esa jim ötib ketardi.
  `set` bölsa, bekor qiliş hujjat mazmunini özgartirgan bölardi.
- **Faqat foydalanuvçi amali.** Tahrir, ketma-ketlikni tiklaş va almaşuv hujjatni vaqtinça bekor qiladi yoki boşqa bazada qabul qilingan
  qarorni bajaradi: u yerdagi rad hujjatni harakatsiz qoldirardi. Şuning uçun skript kontekst orqali beriladi (`document.WithBefore`),
  bermagan yöl uni işlatmaydi. 1C'da bu hodisalar almaşuvda ham işlaydi va muallif `ОбменДанными.Загрузка` ni özi tekşiradi; bizda şart emas.
- **Poyga.** Skript amalning özi öqigan qatorni köradi, yoziş şu versiyaga bog'langan. Tekşiruv bilan yoziş orasida hujjat özgarsa 409.
- **Ötkazilgan hujjatni belgilaş**: avval `before_unpost`, keyin `before_delete`, ikkalasi tranzaksiyadan oldin. Ikkalasida ham `posted` - `true`.
- **`before_unpost` hujjatni ötkaziladigan qiladi** (`postingEffect`), `posting: false` bilan birga - sxema xatosi: aks holda skript heç qaçon işlamasdi.
- **`on_open` maʼlumotni himoya qilmaydi.** REST, import va POS uni çaqirmaydi, u oçilişni töxtata olmaydi. Saqlangan hujjatda `set_...`
  xato beradi: aks holda har köriş hujjatni "özgartirilgan" qilib qöyardi. Skript qöygan qiymat saqlanmagan özgariş hisoblanmaydi.
- **Huquq**: yangi formaga yoziş, saqlanganiga öqiş huquqi va qator doirasi (`POST /documents/{name}/on-open`).
- **Rad etilgan**: hodisani tranzaksiya içida bajariş. Skript sörovi hujjat qulfi oçiq turganda bazani öqirdi, SQLite'da bitta yozuvçi ulaniş
  band bölardi. **Rad etilgan**: `on_open` ni maʼlumotnomaga ham qöşiş: element formasida `on_change` ham yöq, kerak bölsa ikkalasi birga qöşiladi.

## Otladçik barça skriptlarda (2026-12-31)

- **Kerak bölgani.** B53 otladçigi ötkaziş va işlovning asosiy matnidan taşqariga çiqmasdi: modul funksiyasi bitta qadam bölib ötardi,
  `on_change` va `before_write` ni esa faqat `log` bilan tekşirardik (O67).
- **Töxtab turgan skript heç narsani uşlab turmaydi.** Haqiqiy sörovni uşlaş rad etildi: ötkazişda hujjat, qoldiq qulflari va
  tranzaksiya oçiq turardi, SQLite'da esa bitta yozuvçi ulaniş band bölib, butun dastur kutardi. Şuning uçun Konfigurator skriptni alohida,
  quruq bajaradi: maʼlumot oldindan öqiladi, natija faqat körsatiladi. `TestDebugger_PostingStack` skript töxtab turganda şu
  hujjatni özgartiradi va ötkazadi, ikki bazada.
- **Haqiqiy çaqiruv bilan bitta kod.** `hookCall` va `formScript` ajratildi: otladka kontekstni alohida yiğmaydi, aks holda ikkalasi vaqt
  ötişi bilan farq qilib ketardi. Yozişdan oldingi skriptga kiritilgan maʼlumot ham REST'dagi `coerce...` dan ötadi.
- **Matn asboblanadi, VM özgarmaydi.** Tengo'da töxtaş mexanizmi yöq, uning nusxasini saqlaş (fork) har yangilanişda birlaştiriş
  talab qilardi. Qöşimçalar öşa qatorning özida, `import("__irmoq_dbg:<fayl>")` orqali: modul global nomni körmaydi.
- **Özini özi çaqiriş.** `return f(...)` ni `leave(...)` ga öraş VM'dagi quyruq çaqiruvini buzardi: 1024 dan çuqur rekursiya
  faqat otladkada yiqilardi. Bunday joyda `tail()` qöyiladi.
- **Qadam qator böyiça.** Bir qatordagi ikki bayonotda ikki marta töxtaş ortiqça bosiş edi. Töxtaş nuqtasi ham qatorda bir marta işlaydi;
  şartlisi har bayonotda tekşiriladi.
- **Ifodada skript funksiyasi çaqirilmaydi.** Funksiya öz skriptining konstantalariga bog'langan, boşqa VM'da notöğri natija berardi.
- **Çegaralar.** Sessiya 30 daqiqa, bir vaqtda 8 ta, oyna taxminan 5 daqiqa söramasa töxtaydi. `http`, `mail` va `ai` haqiqatan bajariladi:
  ularni almaştiriş işlov natijasini soxta qilardi, oynada ogohlantiriş bor.

## Öqiş huquqi yöq havola (2026-12-31)

- **Hodisa (O56).** Hisob va hujjat tanlovi qiymatni röyxat kelgandan keyin qöyardi. Röyxat kelmasa (403 yoki tarmoq xatosi) `<select>`
  böş qolar, saqlaş esa ixtiyoriy maydonga NULL yozardi. Administratorda ham tarmoq xatosida şunday bölgan.
- **Qaror.** Qiymat formaga darhol qöyiladi (`selectValue`), röyxat faqat matnini almaştiradi. Huquqi yöq maydon faqat öqiladi.
- **Jurnal `where:`**: maʼlumotnomaga huquqi yöq odam uçun şartni server qöllaydi (`?journal=`). Mos elementlar `id` lari
  berilmaydi. Hudud bilan çeklangan odamda (`row_access`) faqat öz elementlari hisobga olinadi, şart yaşirin maydonga tegsa - 403.
- **Rad etilgan**: şartni taşlab, jurnalni oçiş - bank jurnalida kassa hujjatlari körinardi. Jurnal jami ham şu sabab körsatilmaydi.
- **`feature_hidden`**: opsiya yaşirgan obyekt huquqi yöq obyektdan farq qiladi, unda nom va kod körinişi kerak. Alohida bölim -
  menyu va sahifalar uni körmasligi uçun; huquqi yöq obyekt u yerga ham tuşmaydi.

## Ötkazilmay qolgan hujjat va davr yopilişi (2026-12-31)

- **Hodisa (O58).** Tiklaş hujjatni navbatga ketma-ketlik belgisisiz qoldiradi, davr yopilişi esa faqat belgini tekşirardi. Oy şu
  hujjatsiz yopilar, keyin uni ötkazişga yopiq davr yöl qöymasdi.
- **Qaror.** Davr yopuvçi hujjat navbatni va `unposted/` yozuvlarini özi tekşiradi (`checkUnposted`). Yozuvlar navbatdan oldin
  öqiladi: yozuv navbatga bitta tranzaksiyada almaşadi, teskari tartibda hujjat ikkalasidan ham tuşib qolardi. Hisobga hujjatning
  hozirgi holati olinadi: ötkazilgani, öçirişga belgilangani va sanasi surilgani töskinlik qilmaydi.
- **Qulf ostida ham tekşiriladi**, tahrirda esa Commit oldidan (`underLock`): boşqa server hujjatni orada bekor qilişi mumkin.
- **Oddiy qoralama hisobga olinmaydi**: uni heç kim ötkazmagan, tugallanmagan qoralama har bazada bor.
- **Rad etilgan**: navbatga ketma-ketlik belgisini qöyiş. Belgi partiya tartibi buzilganini bildiradi va keyingi hamma hujjatni qayta
  ötkazdirardi, kassa hujjatida esa tartib buzilmagan.

## Davr yopilişi va hujjatsiz yozilgan maʼlumot (2026-12-31)

- **Hodisa (O49).** O45 izi faqat hujjatlarni solişturadi. Davriy maʼlumot registriga qölda yozilgan qator va mapping yozgan provodka
  hujjat versiyasini özgartirmaydi: skript öqigandan keyin yozilsa, oy eski jam bilan yopilardi. Registrga qölda yoziş va import
  taqiqlaş sanasini faqat boşida, qulfsiz tekşirardi va yopilgan oyga ham ötib ketardi.
- **Qaror.** Iz ikki tur qatorga kengaydi: davriy (hujjatga böysunmagan) registrda kalit - sana va ölçovlar, çunki qator faqat
  qöşiladi; mapping provodkasida - `id`, çunki qayta yozilgan qator yangi `id` oladi. Ikkalasida ham faqat yopilayotgan kungaça.
- **Qölda yoziş** endi `insertDated` orqali: yoziş, sozlamalarning umumiy qulfi, sana tekşiruvi, Commit. Qulfsiz iz yetmasdi:
  iz solişturilgandan keyin yozilgan qator baribir ötib ketardi.
- **Sanasiz maʼlumot kuzatilmaydi** (maʼlumotnoma, davrsiz registr, konstanta): taqiqlaş sanasi uni himoya qilmaydi, u oy yopilgandan
  bir soniya keyin ham özgarişi mumkin. Hisob-kitob registri tuzatişi ham kirmaydi: sörov tili uni öqimaydi.
- **Rad etilgan**: (a) sörovlarni qulf ostida qayta bajariş - tranzaksiya öz harakatlarini ham köradi, qulf esa hamma ötkazişni kuttirib
  turardi; (b) umumiy "yozildi" hisoblagiçi - har yoziş bitta qatorga navbatda turardi, keyingi oyga yozilgani ham yopilişni
  qayta boşlatardi.

## Codex tekşiruvidan keyingi tuzatişlar: tekşiruv, hodisa, debugger (2026-12-31)

- **Hodisa.** O64, O66 va O67 relizdan oldin Codex'ga öqitildi (4 qism). Tasdiqlangani avval yiqiladigan test bilan körsatildi, qolgani O69-O77.
- **Sörov matni eʼlon qilingan joyda hisoblanadi** (`shape.text`), oxirida emas: `s := s + "..."` tekşiruvni çeksiz rekursiyaga olib
  kirib serverni öçirardi. Tengo'dagi stack toşişini `recover` uşlamaydi, şuning uçun himoya - rekursiyaning özi yöqligi va çegara (200 bölak).
- **Noaniqlik özgaruvçining öz maydonlariga tegişli**, butun skriptga emas: bitta dinamik kalit qolgan hamma ogohlantirişni öçirardi.
- **`on_open` bir marta işlaydi.** Avval foydalanuvçi qator qöşib ulgursa u qayta yuborilardi, ikkinçi natija esa yozilgan qatorni bosardi.
  Endi ziddiyatli qism taşlanadi. `on_change` da qayta yuboriş qoldi: u joriy qiymatlar böyiça hisoblaydi.
- **Saqlanmagan özgariş har maydon böyiça.** Skript qöygan qiymat suratga kiradi, foydalanuvçiniki yöq. Avval surat 900 ms dan keyin
  butunlay yangilanardi va şu orada yozilgani "özgarmagan" bölib qolardi.
- **Sörov tilidagi `DELETE` ning xabarlari yozuvdan keyin çiqadi.** Bitta qator rad etilsa hammasi bekor böladi, avvalgi qatorlarning
  "belgilandi" xabari esa çiqib ketgan bölardi. Quruq bajarişda ham yöq. Javobdagi xabarlar 100 ta va 64 KB bilan çeklangan.
- **Debugger buyruği töxtaşga bog'langan.** Holat buyruq topşirilmasdan özgaradi, özgaruvçi sörovi esa qaysi töxtaşdaligini biladi: ikki
  tez bosiş skriptni ikki qator oldinga olib ketmaydi, eski sörov yangi joyning qiymatini qaytarmaydi.
- **Oyna aloqa uzilganda sessiyani taşlamaydi**, qayta söraydi. Avval bitta xato "Töxtatiş" ni öçirardi, skript esa serverda qolardi.
- **Ifoda skriptni özgartirmaydi**: `delete`, `splice` va özgaruvçidagi funksiya (`send := http.call`) rad etiladi. Qiymatlardan nusxa oliş rad
  etildi: katta röyxatda har töxtaşda qimmat, funksiya esa baribir çaqirilardi.
- **Xato emas deb topilgani**: `on_open: false` metadata'da (yangi kalit har relizda qöşiladi); versiya 0.64.1 ekani (0.65.0 ni reliz qöyadi);
  API orqali `header.number` yuboriş (standart forma yubormaydi); Go'dagi otladçik funksiyalari nomi (içki API).

## Çala kiritilgan sana (2026-12-31)

OneBase v0.10.1 relizi (#1079, #1081) bilan solişturişda topildi. `<input type="date">` va `datetime-local` ning bir qismi töldirilsa,
`value` böş, `validity.badInput` esa `true`. UI faqat `value` ga qarardi.

- **Böş va çala - ikki xil holat.** `blank()` çala sanada `false` qaytaradi, `get()` esa xato beradi: şu bilan hujjat, jadval qatori,
  konstanta, hisobot parametri va işlov formasi bitta joyda tuzaldi. Oddiy sana maydonlari `dateVal(el, yorliq)` orqali öqiladi.
- **Yetişmagan soat 00:00 bilan töldirilmaydi.** Brauzer çala qiymatning qismlarini bermaydi (kun yozilganmi, soatmi - bilib bölmaydi),
  taxminiy vaqt esa hujjat tartibini jim özgartirardi.
- **Filtr çala sanada avvalgiça qoladi**, tozalanmaydi: foydalanuvçi sanani tahrir qilayotgan paytda röyxat qayta çizilib, yozilgani öçib
  ketardi. Maydon butunlay tozalansa filtr odatdagidek olinadi.
- **Jonli hisob (`on_change`, formula) çala sanani böş deb oladi**: bu oraliq holat, saqlaşda baribir tekşiriladi. Skript javobi yozilayotgan
  sana ustiga yozilmaydi. Forma buyrug'i (tugma) esa oraliq holat emas: çala sana bilan yuborilmaydi.
- **Çala sana saqlanmagan özgariş hisoblanadi**: formadan çiqişda ogohlantiriladi, jonli yangilaş uni öçirib yubormaydi.
- **Xatodan keyingi «Qayta uriniş» va «Davom etiş» ham tekşiradi**: avval faqat birinçi tugma tekşirilardi (Codex tekşiruvi).
- **Rad etilgani:** sana özgarganda sanalgan qoralamalar röyxatini bekor qiliş - röyxat sanalgan davri bilan ötkaziladi, bu ataylab şunday;
  `on_change` javobini çala sana tugaguniça darhol qayta-qayta söraş - sörovlar uzluksiz ketardi.
- **Javob kutilayotganda yozila boşlagan sana (ikkinçi Codex tekşiruvi).** Qatorlarni almaştiradigan `on_change` natijasi qöyilmaydi va
  şu iş sana tugallangunça (maydondan çiqqunça yoki saqlaşgaça) `held` da kutadi. Forma buyrug'ining natijasi butunlay qöyilmaydi,
  foydalanuvçi sanani tuzatib tugmani qayta bosadi. Jonli yangilaş bandlikni maʼlumot kelgaç yana tekşiradi.
- Maʼlumotnoma formasi `<form>` bölgani uçun uni brauzerning özi ham töxtatardi.

## Dastur yopilganda reglament işi (2026-12-31)

O80. Avval jadval böyiça iş `Run` ning ctx'i bilan yurardi: yopilişda darhol bekor bölar, tarix ham şu ctx bilan yozilgani uçun saqlanmasdi.
Qayta ötkaziş faqat oçiq HTTP sörov bölsa kutilardi, jadval böyiça boşlanganida esa sörov yöq va baza iş ustida yopilardi.

- **Bitta yöl**: `Server.Shutdown` (`api/shutdown.go`), uni `standalone.Run` ham, server buyrug'i ham çaqiradi. Baza undan keyin yopiladi.
- **Avval muddat, keyin bekor qiliş**: 10 soniya (`JobShutdownGrace`). Darhol bekor qiliş rad etildi: köp iş bir necha soniyada tugaydi.
  Hisoblayotgan skript bekor bölsa heç narsa yozmaydi; yozayotgani va qayta ötkaziş bekor bölmaydi, `RepostShutdownWait` gaça kutiladi.
- **Uzilgan iş keyingi işga tuşişda özi qaytarilmaydi**: skript taşqi tizimga sörov yuborib ulgurgan bölişi mumkin, ikkinçi marta
  yuboriş xavfli. Sababi tarixda, administrator «hozir bajariş» bilan qaytaradi. «Öçiq vaqtdagi iş keyin bajarilmaydi» qoidasi özgarmadi.
- **Çegara**: jarayon majburan öldirilsa yoki tok öçsa, tarix baribir yozilmaydi.
- **Umumiy muddat bitta** (`RepostShutdownWait`): HTTP, iş va qayta ötkaziş uçun alohida qöşilmaydi. Tugamagan iş yoki boşqa oçiq sörov
  qolsa `Shutdown` xato qaytaradi, jim emas.
- **Ulaniş emas, sörov sanaladi** (`inFlight`): `http.Server.Shutdown` sörov yuborilmagan yangi ulanişni 5 soniyagaça band deb kutadi va
  xato qaytaradi. Bajarilayotgan sörov qolmagan bölsa ulanişlar yopiladi, xato yöq.
- **Xizmat va yangilaş ham kutadi**: Windows xizmati `StopPending` holatini `CheckPoint` bilan yangilab turadi (`internal/winsvc`), yangilaş
  esa iş ketayotganda rad etiladi (`WorkRunning`). Windows özi öçayotganda xizmatga beriladigan vaqtni tizim belgilaydi.
- **Bekor qiliş skriptga ham yetadi**: `background: true` bölmagan işlov ham reglament işida töxtatiladi. Oddiy (foydalanuvçi oçgan) işlovda
  özgariş yöq: sahifa yopilsa skript uzilmaydi.
- **Ataylab qoldirilgani**: iş qölda bajarilayotgan daqiqada jadval vaqti kelsa, u ötkazib yuboriladi (`job_last` yoziladi) - şu işning özi
  hozir bajarilmoqda, ketma-ket ikkinçi marta kerak emas. Iş ketayotganda brauzer rejimidagi dastur böş hisoblanmaydi: osilib qolgan
  işni vaqt çegarasi töxtatadi (fon işlovida `timeout`, odatda 1 soat).
- Dataset nusxasini yangilaş (jadval böyiça ham, qölda ham) şu röyxatda (`dataset:<Nom>`). Brauzer rejimida iş ketayotganda dastur özi yopilmaydi (`IdleFor`).
- Test: `api/shutdown_test.go` (SQLite + PostgreSQL), `standalone/job_shutdown_test.go`, `internal/winsvc/service_windows_test.go`.

## Kodni tekislaş va namunalar (2026-12-31)

- **Tekislaş faqat qator boşi va oxiridagi boşliqni özgartiradi.** Tengo'ning öz formatlovçisi yöq; matnni AST'dan qayta yoziş
  izohlarni va foydalanuvçining qator böliniş usulini yöqotardi. Natijadagi tokenlar asl bilan solişturiladi, farq bölsa rad
  etiladi. Skript tahlil qilinmasa heç narsa özgarmaydi.
- **Namunalar - Go'dagi bitta röyxat**, nomlari 4 tildagi katalogda. Testi har namunaning tahlil qilinişini va undagi nomlar
  öz kontekstida borligini tekşiradi.

## Tezlik ölçovi (2026-12-31)

- **Ölçov debugger ustida, alohida asbobsiz.** Matn allaqaçon har qatordan oldin chaqiruv oladi; ölçov rejimida özgaruvçilar
  uzatilmaydi, şuning uçun yuk kiçik va qatorlarga teng. Vaqt - qatorning öziniki: funksiya içidagi qatorlar alohida, tayyor
  funksiya (`query.run`) vaqti çaqirilgan qatorda qoladi.
- **Soat.** Windows'da `time.Now` qadami 0,5 ms va undan yirik ekani ölçab körildi: mikrosekundlik qatorlar 0 çiqardi. Windows'da
  `QueryPerformanceCounter` (CGO'siz, `syscall`), boşqa tizimlarda Go soati.

## Mavjud sörovni konstruktorda oçiş (2026-12-31)

- **Matnni server öqiydi**, JS'da ikkinçi parser yöq: til özgarsa konstruktor orqada qolmaydi.
- **Yöqotiş tekşiriladi, vaʼda qilinmaydi.** Konstruktor holatidan yasalgan matn qayta öqiladi va AST asli bilan solişturiladi
  (`query.Same`, refleksiya bilan: AST'ga yangi maydon qöşilsa u ham özi solişturiladi). Farq bölsa sörov oçilmaydi.
- **Ifodalab bölmagan qism taşlanmaydi**, matn maydoni bölib turadi: murakkab ifoda, HAVING, TOTALS, OFFSET, virtual jadval şarti, içki sörov.
- **Özgartirilmagan sörov harfma-harf qaytadi**; özgartirilgani konstruktor uslubida yoziladi, izohlar boşiga köçadi.
- **`ORDER BY 2`** ustunlar olinganda yoki siljiganda nomga almaştiriladi, aks holda tartib jimgina boşqa ustunga ötardi.
- **Rad etilgan**: UNION'ning birinçi qismini oçiş va `+` bilan qöşilgan matnning bitta bölagini oçiş - ikkalasida qolgan qism körinmay qolardi.

## Codex tekşiruvidan keyingi tuzatişlar: ölçov, tekislaş, konstruktor (2026-12-31)

- **Hodisa.** O89-O91 relizdan oldin Codex'ga öqitildi. `query.Same` faqat oçişni qoplardi: oçilgandan KEYINGI tahrir qolgan qismni
  jim buzişi mumkin edi (JOIN dagi qöşimça şart, `ORDER BY 1`, qiymatdagi `OR`).
- **Jadval olinganda şart AND bölagi böyiça ketadi** (`qcTop`), butun ON emas. Yöqoladigani oldin aytiladi; oddiy `a.x = b.y` ulaniş
  örniga yangisi topilsa, söralmaydi: u baribir almaştiriladi.
- **Qöyişdan oldin server sörovni töliq tekşiradi** (`Resolve`), xato bölsa sababi bilan söraladi. Konstruktor har bir nomuvofiqlikni
  özi topişga urinmaydi: til qoidasi serverda, JS'da ikkinçi tekşiruv yöq. Taqiqlanmaydi: sxemada hali yöq nom bilan ham yoziş mumkin.
- **Nomsiz ustunga tartib raqami ustunning özi bilan saqlanadi** (`o.at`), matnga almaştirilmaydi: `SELECT 1, ... ORDER BY 1` da
  matn `1` boşqa ustunning raqami bölib qolardi. `*` bilan raqam kimniki ekani nomaʼlum: örin özgartiriş rad etiladi.
- **Oyna qiladigan joyini eslaydi**: fayl yoki hisobot almaşgan bölsa yozmaydi va yopilmaydi, foydalanuvçining işi qoladi.
- **YAML blokining çekinişi kalitdan sanaladi** (`|2`), faqat birinçi qatordan emas: aks holda köp qatorli satrning içi özgarardi.
- **Qatorga kelingani bajariş paytida aniqlanadi** (`DebugFrame.First`), matndagi örni böyiça emas: `a } else { b` da b ham sanaladi.

## Tekşiruv buyrug'i, git hook va bandlarni böliş (2026-12-31)

- **Sabab - SI sessiyasining xarajati.** Tekşiruvni har sessiya özi yig'ardi: baza oçiş, testlarni bölaklaş, jurnaldan xatoni qidiriş.
  Endi bitta skript, çiqişi faqat xatolar: uzun jurnal modelga öqilmaydi.
- **Yiqilgan test yolg'iz qayta yuritiladi, lekin natija yaşil bölmaydi** (çiqiş kodi 3). Jimgina ötkazib yuborilsa, haqiqiy poyga
  xatosi yaşirinardi.
- **Ikki töliq tekşiruv birga yurmaydi** (qulf `.git/irmoq-check.flock`): vaqtga bog'liq testlar yuk ostida yolg'ondan yiqilardi.
- **Hook testlarni yuritmaydi**, faqat bir neça soniyalik işlar: sekin hook `--no-verify` ga undaydi. Uzun tire faqat faylda
  köpaygan bölsa xato: eski matnda ular köp.
- **`.gitattributes` faqat qobiq skriptlari uçun** (LF): `core.autocrlf=true` bölgan Windows'da CRLF hook işga tuşmaydi.
- **Band kimniki ekani git'ning umumiy papkasida**, repozitoriyda emas: commit va push'siz darhol hamma papkaga körinadi. Kamçiligi:
  faqat bitta kompyuterda işlaydi. Egasi - şoxça, çunki papkalar (`seans-N`) qayta işlatiladi.
- Test: `internal/devtools/devtools_test.go` (haqiqiy git, vaqtinçalik repozitoriy).

## Uç baza almaşuvi: uçraşgan xabarlar (2026-12-31)

- **Hodisa.** Uç bazali test (markaz va ikki filial) körsatdi: ikki baza bir obyektni özgartirib, xabarlari yölda uçraşsa, har biri
  narigisinikini qöllaydi va qiymatlar almaşib qoladi. Kelgan yozuv `WithChangeOrigin` bilan yozilgani uçun yuborgan bazaga
  qaytmasdi, şuning uçun farq keyingi almaşuvlarda ham tuzalmasdi va xato çiqmasdi. Qoldiq ham har xil edi.
- **Qaror.** Kelgan obyekt şu bazada ham özgargan va özgarişi hali tasdiqlanmagan bölsa, u avvalgidek ustidan yoziladi, lekin
  mahalliy özgariş sifatida qayd etiladi (`storage.WithChangeEcho`) va yuborgan bazaga qaytadi. «Oxirgi qöllangan xabar yutadi»
  saqlanadi, farq keyingi uçraşmagan almaşuvda yöqoladi.
- **Çegarasi (Codex tekşiruvi, sinovda tasdiqlandi).** Har almaşuvda xabarlar yana uçraşsa, qiymatlar har safar almaşaveradi:
  oldin ular jim turib har xil qolardi. Uç baza bir-biriga töliq ulangan halqada ham (markazsiz) tebraniş mumkin, bu oldin ham
  bor edi. Yeçimi - pastdagi «Almaşuvda markaz baza» bölimi (O85).
- **Tekşiruv.** `api/exchange_three_test.go`: uçraşişlarning hamma tartibi (1-3 marta) va tasodifiy yurişlar.
- **Rad etilgan**: vaqt tamğasi böyiça tanlaş - bazalar soati har xil, va mavjud qoida özgarardi.
- **Bir vaqtda boşlangan `/sync` (O84)**: pastdagi «Bir vaqtda boşlangan sinxronlaş» bölimi.

## Balansdan taşqari hisoblar (2026-12-31)

- **Kerak bölgani.** OneBase va 1C da bor: ijaraga olingan mulk, saqlaşdagi tovar. Bizda provodka doim ikki tomonli edi, şuning uçun
  soxta «yordamçi» hisob oçişga töğri kelardi va u balans jamini buzardi.
- **Qaror.** Hisobda `off_balance: true`. Bitta tomon yetadi; ikkala tomon berilsa ikkalasi ham balansdan taşqari bölişi şart.
  OneBase ikki tomonli yozuvni umuman taqiqlaydi, biz ruxsat berdik: saqlaşdagi tovarni ombordan omborga köçiriş bitta provodka.
- **Belgi butun guruhda bir xil** (sxemada ham, dasturda qöşilgan hisobda ham): aks holda guruh jamida ikki xil summa qöşiladi.
- **Belgi yöq rejada DDL özgarmaydi**: `off_balance` ustuni ham, NULL tomon ham yöq (pay-as-you-go). Yarimlar sörovidagi
  `IS NOT NULL` şarti doim yoziladi: NOT NULL ustunda SQLite uni olib taşlaydi, belgi keyin YAML'dan olinsa esa eski bir tomonli
  yozuvlar sörovni buzmaydi.
- **Xato alohida kod bilan (`entry_sides`)**: hisobni köpinça skript emas, foydalanuvçi hujjatda tanlaydi. Hisoblar rejasiga huquqi
  yöq foydalanuvçiga hisob kodlari aytilmaydi.
- **Belgini almaştiriş** mavjud provodkaga qarab hal qilinadi (`checkMarkedEntries`): almaşgaç bir tomoni balansda, ikkinçisi
  taşqarida qoladigan yoki yolğiz balans hisobi bölib qoladigan provodka bölsa rad etiladi. «Provodkasi bor hisobga tegilmaydi»
  degan qattiqroq qoida olinmadi: 001 va yordamçi hisobni birga belgilaş - odatiy ötiş yöli.
- **Mapping (boşqa rejaga tarjima)** bir tomonli provodkani tarjima qilmaydi va uni sababi bilan röyxatda körsatadi. Tarjima
  balans hisobini balansdan taşqari hisob bilan juftlasa, körik ham, yoziş ham rad etadi.
- **Play (Konfigurator)** bu özgarişni ham migratsiyasiz qöllamaydi (AGENTS 15).

## Forma taymeri (2026-12-31)

- **Kerak bölgani.** Forma oçiq turganda kurs, qoldiq yoki taşqi tizim holati eskirib qoladi. OneBase va 1C da «обработчик ожидания» bor.
- **Qaror.** Alohida bölim emas, mavjud `form_commands` ga `every` va `button` kalitlari: muhit, huquq va natija şakli bir xil,
  server tomonda yangi yöl yöq. Taymerni brauzer yuritadi, server holat saqlamaydi. Skript avvalgidek bazaga yozmaydi (AGENTS 38).
- **Foydalanuvçi birinçi.** Yozilayotgan payt, oçiq dialog yoki işlayotgan tugma payti sörov kutadi. Sörov davomida özgargan
  maydonga tegilmaydi (`put`). Qiymat özgarmasa forma «özgartirilgan» bölmaydi.
- **Server yuki.** Keyingi sörov oldingisining javobidan keyin sanaladi; yaşirin yorliq sörov yubormaydi; xatoda oraliq ikki
  baravardan osib, 1 daqiqagaça boradi (`every` undan uzun bölsa - özi). Bir xil xato bir marta körsatiladi.
- **Eskirgan natija taşlanadi (Codex tekşiruvi).** Faqat natija tuşadigan maydonni solişturiş yetmadi: javob yölda turganda
  tovar almaşsa, eski tovarning narxi yangisiga tuşardi. Endi formada nimadir özgargan bölsa butun natija taşlanib, qayta söraladi.
  Bir formada bir vaqtda bitta taymer işlaydi: bitta maydonni oşiradigan ikkita taymer bir-birining natijasini yöqotardi.
- **Sessiya.** Sahifa özi yuborgan sörov (`X-Irmoq-Background: 1`: taymer, uning ortidan ketgan formula hisobi va havola nomi)
  sessiya muddatini uzaytirmaydi, jonli oqim kabi: aks holda oçiq qoldirilgan forma egasini çeksiz kirgan holda uşlab turardi.
  Sessiya tugagan bölsa kiriş oynasi özi oçilmaydi. Parametr (`?timer=1`) emas, sarlavha: hisobotning `timer` nomli filtri bilan
  adaşardi.
- **Faqat ötkazilmagan hujjat**: ötkazilganida buyruq tugmalari ham yöq. Maʼlumotnoma va işlov formasida taymer hozirça yöq.
- **Rad etilgan**: skriptdan oçiladigan taymer (`start_timer(...)`, 1C kabi) - forma oçilganda işlaydigan skript hodisasi bizda yöq,
  YAML'da esa oraliq yuklaşda tekşiriladi.

## Almaşuvda markaz baza (2026-12-31)

- **Muammo (O85).** Bir obyektni ikki baza özgartirsa va xabarlar har safar uçraşsa, qiymatlar har almaşuvda örin almaşardi;
  markazsiz uç baza halqasida farq umuman yöqolmasdi. «Oxirgi qöllangan yutadi» qoidasida ğolib xabar kelgan tartibga bogʼliq.
- **Qaror (Ibrohim, 2026-12-31).** Bitta baza markaz deb belgilanadi (`exSelf.Center`). Uçraşuvda markazdagi mazmun qoladi,
  filial uni qabul qiladi. Tugunlari bittadan köp baza markaz bölişi şart, ikki markaz bir-biriga ulanmaydi. Tekşiruv: belgini
  özgartirişda, tugun qöşişda, xabar tuziş va qabul qilişda. Belgisiz ikki baza eski qoidada qoladi.
- **Yengilgan mazmun saqlanadi.** Farq (`exMet`) ikkala bazaga yoziladi: uçraşuvni sezgan baza uni tasdiqlanmaguniça xabarda ham
  yuboradi. `id` ikki mazmundan hisoblanadi, şuning uçun ikkala baza alohida sezsa ham yozuv bitta. Rejada köpi bilan 1000 ta
  (avval körib çiqilganlari öçiriladi), 64 KB dan katta yozuvning farqi qisqartiriladi (`cut`). Yozuv `irmoq_settings` da turadi.
- **Uçraşuv emas.** Xabardagi obyektda yuboruvçining öz özgarişi raqami (`seq`) bor. U avval qabul qilingan çegaradan oşmasa,
  yuboruvçi obyektni qayta özgartirmagan: bizdagi keyingi tahrir qoladi, röyxatga yozilmaydi. Bu eski xatoni ham yöqotdi:
  tasdiq keçiksa yoki töliq fayl qayta yuklansa, keyingi mahalliy tahrir bosilib ketardi.
- **Qayta ötkaziş - tahrir emas.** Birinçi variantda markazdagi oddiy qayta ötkaziş ham tahrir sanalib, filialning haqiqiy
  tuzatişini yengib qöyardi (töliq test tekşiruvi topdi). Guruhli qayta ötkaziş yozuvlari jurnalda `storage.ChangeOriginRepost` bilan
  belgilanadi: hujjat avvalgidek hamma bazaga ketadi, lekin `seq` ga va uçraşuvga hisoblanmaydi. Navbat vaqtinça bekor qilgan
  hujjat ötkazilgan deb soliştiriladi.
- **OneBase soliştirilgani.** U yerda ğolib vaqt yoki tugun ustunligi böyiça tanlanadi. Sinovda ikki baza tenglaşadi, lekin markaz
  va ikki filial bitta obyektni özgartirsa, filiallar ajralib qoladi. Bizda markaz qarori hamma filialga uning özgarişi bölib boradi.
- **Rad etilgan**: har obyektga versiya (hisoblagiç va baza kodi) - ğolib baribir tasodifiy, foydalanuvçi sababini tuşunmaydi, har
  jadvalga ustun kerak; vaqt böyiça tanlaş - bazalar soati har xil; har safar foydalanuvçidan söraş - almaşuv odamsiz ham işlaydi.
- **Codex tekşiruvi (15 ta holat testda yiqilib tasdiqlandi, tuzatildi).** Asosiylari:
  - Yuboruvçi keyinroq bizdan köprog'ini olganini tasdiqlagan bölsa, undan oldin tuzilgan xabar taşlanadi (`late`, `exchangeApply`).
    Aks holda faylda qolib ketgan eski xabar markaznikini almaştirib, bazalarni butunlay ajratib qöyardi. Bu tekşiruv jurnal
    tozalangandan keyin ham işlaydi: qabul qilinadigan xabar bilmagan özgarişlar hali jurnalda.
  - Qaror solişturilgan versiyaga berilgan: yozilgunça yozuv özgarsa `errExchangeMoved`, xabar qaytadan soliştiriladi (3 marta).
  - Uçraşuv yozuvi obyektdan alohida raqam bilan tasdiqlanadi (`MetSeq`, `MetAcked`, `MetReceived`): obyekt narigi bazaga yozuvdan
    oldin yetgan bölişi mumkin. Raqam vaqtdan olinadi, tugun qayta qöşilsa ham ösib boradi.
  - Yuboruvçining öz mazmuni ustidan yangisi kelsa, oldingi yengilgan tahrir ikkinçi marta uçraşuv sanalmaydi.
  - Xabar tuzilayotganda özgargan obyekt şu xabarga yangi raqami bilan kiradi.
  - Markaz belgisi eng yangi tuzilgan xabardan olinadi. Markaz bilan xabar formati `irmoq-exchange/2`: eski platforma uni rad etadi.
- **Çegarasi.** Markaz ostida yana markaz (köp boğʼin) yöq. Qolganlari - rejadagi O97.
- **Tekşiruv.** `api/exchange_center_test.go`, `api/exchange_review_test.go` (tasodifiy yuriş ham: 100 ta uruğ), `api/exchange_three_test.go` (markazli va markazsiz), `internal/uitest/exchangecenter_test.go`.

## Sörovga röyxat parametri: `IN (&Ids)` (2026-12-31, O100)

- **Sintaksis özgarmadi.** `IN (&Ids)` avval ham yozilardi; endi parametr QIYMATI massiv bölişi mumkin. Parser va reja (`storage.PIn`) tegilmadi:
  parametr turi ustundan olinadi, röyxatmi yoki yöqmi - `sqlgen.BindArgs` da qiymatdan bilinadi. Bitta qiymatli eski sörovlar öşandayligiça.
- **Bitta bind.** Har elementga alohida `$n` bazaning parametr çegarasiga (PostgreSQL 65535, SQLite 32766) urilardi. PostgreSQL'da
  `x = ANY(($1::text[])::uuid[])` (indeks işlaydi, `EXPLAIN` bilan tekşirildi), SQLite'da `x IN (SELECT value FROM json_each(?1))`.
- **Böş element taşlanadi.** SQL'da `NOT IN (..., NULL)` heç qaysi qatorni bermaydi. Skriptda esa töldirilmagan havola (`undefined`) odatiy hol, natija jim
  böşab qolardi.
- **Böş röyxat xato emas:** `IN` - yolğon, `NOT IN` - rost, ikkala bazada bir xil.
- **`IN` dan boşqa joyda massiv - aniq xato** (`=`, `BETWEEN`, virtual jadval sanasi). `query.find` filtri ham massivni qabul qilmaydi.
- **Tekşiruv.** `query/param_list_test.go`: SQLite va PostgreSQL, jamlanmali va jamlanmasiz, `row_access` bilan, 70 001 element.

## Jadval parametri: `FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS r` (2026-12-31, O101)

- **Muammo.** Skriptdagi qatorlarni (hujjat jadvali, hisob natijasi) baza jadvali bilan ulaş uçun har qatorga alohida sörov ketardi. 1C'da buning yöli -
  jadval parametrini `ПОМЕСТИТЬ` qilib, vaqtinçalik jadval bilan ulaş.
- **Ustun turlari sörov matnida.** Rad etilgan yöllar: turni birinçi qator qiymatidan oliş (böş jadvalda va `irmoq check` da tur yöq, `"5"` matnmi yoki sonmi
  nomaʼlum), işlatilişidan topiş (xato joyi tuşunarsiz böladi), `LIKE Document.Sale.rows` (hisoblangan qatorlarga yaramaydi). Matnda yozilgan tur
  bilan sörov qiymatlarsiz töliq tekşiriladi, `r.item.title` va float taqiqi ham özidan işlaydi.
- **Vaqtinçalik jadval yöq.** Qatorlar bitta bind (JSON) bölib ketadi: PostgreSQL'da `json_to_recordset`, SQLite'da `json_each`. Sörov faqat öqiydigan
  tranzaksiyada qoladi, sessiyada holat qolmaydi. PostgreSQL'ga ustunlar `c0, c1` nomi bilan boradi: u uzun nomni 63 baytda kesadi.
- **SQLite'da `CAST` va `LIMIT -1`.** Ularsiz SQLite taşqi jadvalning har qatorida JSON'ni qaytadan öqirdi: 20 000 x 1 000 ulaş 3 soniyadan oşdi. Şu ikkisi
  bilan natija bir marta quriladi va avtomatik indeks olinadi: 20 000 x 20 000 - 69 ms.
- **Yöq kalit - xato, böş qiymat - `NULL`.** Aks holda `{itm: ...}` kabi imlo xatosi jim `NULL` berardi. Ortiqça kalit eʼtiborsiz, şuning uçun `{Rows: rows}` işlaydi.
  Formadagi töldirilmagan katak skriptga `""` bölib keladi; matndan boşqa turda u ham böş qiymat (`IN (&Ids)` elementida ham).
- **Son yaxlitlanmaydi.** Turga siğmagan son - xato. Siğgani töliq şkalada yuboriladi (`"2"` -> `"2.000"`), aks holda SQLite'da `DISTINCT` va `UNION` ularni har
  xil deb bilardi.
- **Ruxsat.** Qatorlarni çaqiruvçining özi bergan, jadvalning özida ruxsat tekşirilmaydi. `r.item.title` esa oddiy havola: `row_access` ga tuşmagan qatorda `NULL`.
- **Hisobot va dataset'da yöq:** ularning parametrini foydalanuvçi forma orqali kiritadi.
- **Virtual jadval şartidagi içki sörov** registr ölçovini köra olmaydi (`scope.sealed`): şart registr SQL'iga taxallussiz tuşadi, içki sörovdagi bir xil nomli
  ustun uni jim yopib qöyardi. Bunday bog'laniş kerak bölsa, şart `WHERE` da yoziladi.
- **Tekşiruv.** `query/rows_param_test.go` (SQLite va PostgreSQL, jamlanmali va jamlanmasiz, `row_access`), `api/query_rows_test.go` (hujjat va forma qatorlari).

## Codex tekşiruvi: O100, O101 va O102 (2027-01-01)

- **Skalyar içki sörov.** SQLite'da `irm_single` agregati: ikkinçi qatorda xato. Guruhsiz agregat va `LIMIT 1` da qoşilmaydi, bitta qator aniq.
- **`&Rows` SQLite'da umumiy CTE** (`WITH ... AS MATERIALIZED`): avvalgi `LIMIT -1` boğlangan içki sörovda yetmasdi, JSON har qatorda öqilardi.
- **Ustun nomi va kalit** katta-kiçik harfni ajratmaydi, tilning özi kabi; bitta ustunga ikki kalit mos kelsa - xato. Nom 63 baytdan uzun bölmaydi.
- **Vaqt aniqligi tuzatilmadi.** PostgreSQL mikrosekund, SQLite nanosekund saqlaydi. Parametrni yaxlitlaş SQLite'da `r.t = d.created_at` ni buzardi.
- **Savdo.** Kassada partiya va rezerv bitta sörovda (`UNION ALL`): orada boşqa sotuv ötsa ham bir lahzadan olinadi. Bir kirimda bir tovar ikki narxda
  bölsa, oxirgi qator olinadi. Takror SKU'da dökon qoldiği ham, buyurtmasi ham avval kiritilgan tovarni oladi.
- **Qabul qilingan farq.** Notöğri qiymatli sörovda (masalan son bölib kelgan SKU) xatolar tartibi özgardi; bir sörovda 10 000 dan ortiq tovar - aniq xato.

## Konfiguratorda «Skriptlar» vkladkasi: O104 (2027-01-01)

Muammo: skriptlar törtta vkladkaga tarqalgan edi, `form_commands` va `post_external` esa faqat YAML matnida. Ustiga ular `PUT /configurator/object`
orqali kalitni JSON'dan qayta yozardi: `on_change` va `based_on` içidagi izohlar yöqolardi.

- **YAML matn sifatida kesib almaştiriladi, daraxt sifatida emas** (`internal/yamlscript`): yaml.v3 qayta yozganda izohlarni saqlaydi, lekin böş
  qatorlarni va çekinişni yöqotadi. Kesilgan natija qayta öqilib, kutilgan daraxt bilan solişturiladi; mos kelmasa (`{a: b}` içida, `- script:`
  bilan boşlangan element) butun daraxt yoziladi. Tekşiruv: repozitoriydagi hamma konfiguratsiyaning har skripti öz matni bilan almaştirilganda fayl
  bayt-bayt özgarmaydi.
- **Ustidan yozişga qarşi `old`**: fayl versiyasi emas, şu skriptning özi solişturiladi - boşqa vkladkada numeratsiya özgargani skriptni
  saqlaşga xalaqit bermaydi, lekin röyxat raqami siljigan bölsa (`based_on` elementi öçirilgan) notöğri joyga yozilmaydi.
- **Bitta joy**: «Harakatlar», «Asosida kiritiş» va «Boşqa» dagi muharrirlar olib taşlandi, örnida skriptni oçadigan tugma. Bosma şakl
  maketining skripti maket muharririda ham qoldi: u hududlar bilan birga yoziladi.
- **Tengo xatosi saqlaşni töxtatmaydi** (fayl muharriridagidek, xato panelda), sxema xatosi esa hammasini bekor qiladi.
- Langar (`&`, `*`, `<<`) orqali kelgan skript faqat öqiladi: bitta matn bir neça joyniki.
- **Yozuvçilar navbatda** (`Server.schemaWrite`): `old` solişturuvi öqiş va yoziş orasida boşqa saqlaş bölmagandagina işonçli. Sxema faylini yozadigan
  hamma yöl şu örov orqali ulanadi; yangi yozuvçi yöl ham `withAuth` emas, `schemaWrite` bilan yoziladi.
- Röyxat elementi raqamidan taşqari nomi (`title`) ham solişturiladi: ikki buyruqning matni bir xil bölsa raqam siljiganini `old` sezmaydi.
- **Fayl va xossalarda ham `old` (yakuniy Codex tekşiruvi).** `PUT /configurator/file` da tahrir boşlangan matn (BOM, qator oxiri va oxirgi böş qator
  farqi hisobga olinmaydi), `PUT /configurator/object` da har kalitning boşlanğiç qiymati solişturiladi; farq bölsa 409 `stale_state`. Maydon
  ixtiyoriy: uni yubormagan mijoz (MCP, skript) avvalgidek işlaydi. Xeş emas, qiymatning özi - boşqa kalit özgargani xalaqit bermasin.
  Maydonlar, rol, hisobot, forma va jurnal dizaynerlari hali tekşirmaydi (O114).
- **Siljigan qoralama**: matni özgarmagan element nomi böyiça yangi raqamidan topiladi; matni ham özgargan bölsa qoralama alohida qator bölib qoladi.
  `onec` asosida nomga hujjat ham kiradi - bitta ulanişdan bir neça hujjat kelişi mumkin.
- **Aynan takrorlangan JSON kaliti (rad etildi).** `{"qty":1,"qty":2}` da JSON öqigiç oxirgisini oladi: bu JSON'ning umumiy qoidasi, hamma API yöli şunday
  işlaydi. Xato faqat katta-kiçik harfi bilan farq qiladigan kalitlarda beriladi, çünki ularni til bir ustun deb biladi.
- **Jurnalda bir xil idʼli ikki turdagi hujjat (rad etildi).** Amal paytida ikkalasining tugmasi ham kutadi: `rowBusy` kaliti - id. Bunday jurnal faqat
  1C'dan köçirilgan bazada böladi, taʼsiri bir neça soniya kutiş; kalitni almaştiriş beşta röyxat kodiga tegadi.
- **Symlink tekşirilmaydi (rad etildi).** Sxema papkasiga havola qöyiş uçun diskka yoziş huquqi kerak, u bor odamga Konfigurator himoyasi kerak emas;
  paketlarni havola bilan ulaş esa odatdagi iş usuli. Matn yöli (`..`, mutlaq yöl) avvalgidek rad etiladi.
- **Obyekt moduli (O105) - nomlaş odati, mexanizm emas**: `modules/<obyekt>.tengo` oddiy modul, `Документы.X.Метод()` uslubidagi avtomatik ulaş
  yöq - skriptda nima işlatilgani `import` qatorida körinib turadi. Import joylari Tengo skaneri bilan topiladi (izoh va satr içidagisi kirmaydi).

## Bosma şakllar muharriri (2027-01-01)

- **Köriş (O107) - alohida çizuvçi emas.** `POST /configurator/print-preview/{tur}/{nom}/{id}` tanadagi saqlanmagan şaklni sxema yuklagandagi
  tekşiruvlardan ötkazadi (`metadata.ParsePrintForm`), qiymatlarni haqiqiy çop etiş kodi tayyorlaydi (`printSource`, `buildSheet`,
  `buildPrintHTML`, `writePrintXLSX`), brauzerda dasturning öz çizuvçisi körsatadi (iframe `#/formpreview/print-document/...`). Registr ham,
  fayl ham özgarmaydi.
- **Huquqlar bitta joyda**: yaşirin maydonlar `printSource` da olib taşlanadi, şundan keyin hamma şakl turi tozalangan yozuv bilan işlaydi.
  Yol faqat administratorga oçiq; «Kim nomidan» tanlansa, `withAuth` haqiqiy marşrutda qiladigan tekşiruv (`printAllowed`: öqiş huquqi va
  `row_access`) va yaşirin maydonlar öşa foydalanuvçiniki.
- **Codex tekşiruvi (O107).** `row_access` çiqariladigan yozuvning özida yana tekşiriladi (`rowReadable`, haqiqiy çop etişda ham): huquq tekşiruvi
  bilan öqiş orasida yozuv boşqa doiraga ötişi mumkin edi. Havola nomlari «Kim nomidan» tanlangan foydalanuvçi huquqida serverda olinadi. Ataylab
  qoldirildi: maket skriptidagi sörov `hidden_fields` ga böysunmaydi (saqlangan şaklda ham şunday, skriptni konfiguratsiya muallifi yozadi).
- **Maket sahifalarga serverda bölinadi (O108).** Ilgari PDF qatorlarni fpdf bilan, brauzer esa HTML jadval bilan özi bölardi: matn boşqa joydan
  köçar, sahifalar soni farq qilardi. Endi matn qatorlari, balandlik, sahifa çegarasi va takrorlangan şapka `internal/printdoc/paginate.go` da
  hisoblanadi (`Build`), PDF va brauzer (`sheetView`) tayyor qutilarni mm'da çizadi. Şuning uçun brauzer `@page margin: 0` bilan çop etadi va
  örnatilgan şriftni yuklab oladi (`/ui/print-font/`).
- **`repeat: true` sohaning belgisi, alohida `header:` bölimi emas**: şapkadan keyingi `each` sohasi (skriptda - bir neça marta çiqarilgan soha)
  uning jadvali hisoblanadi. Şapka sahifa oxirida yolğiz qolmaydi. Belgisiz maketlar tuzilmasi özgarmagan.
- **`rowspan` HTML qoidasi böyiça** (`metadata.PlaceCells`): band ustunlar taşlab ketiladi, böş katak yozilmaydi. Birlaşgan qatorlar bir sahifada
  turadi, sahifadan baland bölsagina bölinadi.
- **Rasm qayta kodlanadi** (300 dpi, PNG yoki JPEG): surat EXIF'dagi joy maʼlumoti varaqqa tuşmaydi, ikkala körinişda bir xil baytlar. Sxemadagi
  fayl sxema bilan birga öqiladi va tekşiriladi (5 MB). Konfigurator yuklagan fayl (`POST /configurator/assets`) bor faylni almaştirmaydi:
  mazmuni bir xil bölsa öşa yöl qaytadi, boşqa bölsa nomiga `_2` qöşiladi.
- **Excel blankdan maket (O109) - boşlangiç nusxa, bir tomonlama.** `xlsx.ReadBlank` varaqni neytral körinişga keltiradi, `printdoc.FromBlank` undan
  `layout` yasaydi. Yangi şakl blankning yoniga qöşiladi, blank va uning şakli qoladi: ikkalasi keyin alohida yaşaydi, qayta sinxronlaş yöq.
- **Köçmagani jim yöqolmaydi**: har yöqotiş turi `Note.Code` bilan röyxatga tuşadi (kataklar manzili bilan) va muharrirda körsatiladi. Yangi tur qöşilsa
  matni (`cfg.lx_<kod>`) bölişi şart (`TestFromBlank_NoteTexts`). Formula ataylab köçirilmaydi: `xlsx.Fill` ham qator qöşilganda formulani surmaydi.
- **Tor ustunli blanklar** (TORG-12 kabi, 60 ta tor ustun): faqat katak boşlanadigan yoki tugaydigan çegaralar qoladi, aks holda 40 ustun çegarasiga
  siğmasdi. Harf 0,85 barobar kiçrayadi: örnatilgan şrift (DejaVu) Calibri va Arial'dan keng.
- **Yotiq varaq.** fpdf `L` da ölçamni özi almaştiradi, biz esa tayyor ölçam berardik: yotiq maketning PDF'i tik betda kesilib çiqardi (O108 Codex tekşiruvi).
- **O108 Codex tekşiruvidan keyin.** Şapka endi balandligidan qatʼi nazar qator bilan birga siğsa takrorlanadi (ilgari yarim sahifadan balandi
  takrorlanmasdi). Çop etişda hujjat sarlavhasi va qatorlari bitta holatdan öqiladi (`fetchOneState`). Tayyor rasmlar jami 64 MB, blankning
  oçilgan hajmi 50 MB bilan çegaralangan. Yarimta qoralamaning Excel blankida jami nol emas, böş.
- **Ataylab özgartirilmagani (öşa tekşiruvdan):** `GET /images/{id}` avvalgidek idʼni bilgan kirgan foydalanuvçiga rasm beradi (O113 da
  köriladi); sxema papkasidagi symlink tekşirilmaydi - uni qöyiş uçun server diskiga kiriş kerak; `print_forms` ni konstruktordan saqlaşda
  şu bölim içidagi YAML izohlari qolmaydi (barça tuzilmali muharrirlarda şunday).
- **Maʼlumotnoma (O110) - şu mexanizmning ikkinçi egasi**, yangi `kind` ham, alohida çizuvçi ham yöq: `CatalogDef.PrintOwner` raqam, sana va jadval
  qismisiz egasini beradi, marşrutlar `/catalogs/{name}/{id}/print...` öşa handler'larga boradi (`printKind`). Bir neçta elementni birdan çop etiş
  (narxnomalar varağı) kirmadi: buni hozir işlov va `print.pdf` yoki hujjat bosma şakli qiladi. Maʼlumotnoma kengaytmasi (`catalog_extension`) yöq.
- **Skriptdagi `print.pdf` qator doirasini tekşirmaydi** (0.30 qarori): O107 da umumiy `printSource` ga qöşilgan tekşiruv uni ham çeklab qöygan edi,
  O110 da qaytarildi (`readPrintSource`). Yaşirin maydonlar avvalgidek çiqmaydi.
- **Mustaqil tekşiruvdan keyin (O108-O110).** `number` va `date` tizim nomi faqat raqamlanadigan va sanali egada (`Numbered`, `Dated`), aks holda
  egasining öz maydoni. Blank maketi har doim saqlanadigan bölişi kerak (`TestFromBlank_AlwaysValid`, tasodifiy blanklar): tor ustunlar uçun joy
  eng kengidan olinadi, kiçik qoğozda hoşiyalar kiçrayadi. Yopiq naşrda blank fayli va undan yasalgan maket berilmaydi (`openSchemaFile`),
  çop etiş va köriş esa blankni avvalgidek öqiydi.
- **Yakuniy Codex tekşiruvidan keyin (O108-O110).** Blankni öqiş xotirasi oldindan çeklangan (`maxNodes`, `maxBlankText`, `blankMaxWork`): yuz
  kilobaytlik fayl bitta uzun matnga minglab murojaat bilan 13 GB aylantirardi. Yaşirin ustun va qator işlatilgan çegarani kengaytirmaydi.
  Saqlab bölmaydigan örinbosar qavs içidagi matnga aylanadi (`unknown_field`). Blank va rasm mazmuni sxema versiyasiga KIRMAYDI, lekin
  qayta yuklaşda solişturiladi (`SamePrintFiles`): versiyaga qöşilsa logotip almaşişi mijozda sxema yangilaniş bölib körinardi.
- **Şu tekşiruvdan rad etilgani:** yopiq naşrda «Köriş» uçun asos blankini taqiqlaş - mijoz öz obyektiga şu blankli şaklni saqlab, töldirilgan
  nusxasini baribir oladi; URL'dagi katta harfli ID - server uni doim kiçik harfda beradi, boşqasi 404.
- **Egasi - `metadata.PrintOwner`**: örinbosar, maket va HTML tekşiruvlari hujjatni emas, maydonlar va jadval qismlari röyxatini biladi.

## Qator tanlaş va hisoblar rejasi oynasi (2026-12-31)

- **Hodisa.** Mijoz dasturida loyiha egasi "Bank va kassa" jurnalini oçdi: qatorga bitta bosiş hujjatni oçib yubordi, öçirişga belgilaş yoki
  bekor qiliş uçun "⋯" ni bilişi kerak edi. Hisob siyosatida esa hisob brauzerning oddiy röyxatidan tanlanardi, 1C da - "План счетов" dan.
- **Qaror: hujjatlar röyxati va jurnalda bitta bosiş tanlaydi, ikki marta bosiş oçadi** (1C kabi). Tanlov `state.panelSel` da (yon panel
  bilan bitta joy), amaldan va hujjatdan qaytgandan keyin ham qoladi. Klaviatura: ↑↓ Home End, Enter/F2, Delete.
- **Tugmalar qator menyusidagi amallardan olinadi** (`docRowItems`, `key`): huquq va holat şartlari ikki joyda yozilmaydi.
- **Belgi qöyilgan qatorlar tanlovdan ustun**: belgi bor bölsa guruh tugmalari faqat ularga işlaydi, avvalgidek.
- **Delete söraydi, tugma va menyu söramaydi**: klaviş tasodifan bosiladi, ötkazilgan hujjatni belgilaş esa uni bekor qiladi. Tugmadagi
  savolsizlik 0.60.1 qarori, özgarmadi.
- **Barmoq bilan bosiş avvalgidek darhol oçadi** (`pointerType: touch`): sensorli ekranda ikki marta bosiş noqulay, "⋯" bor.
- **Hisob maydoni `<select>` bölib qoldi**, faqat bosiş, F4, Probel va Alt+↓ brauzer röyxati örniga `chooseAccount` oynasini oçadi.
  Şunda formadagi qiymat öqiş, `on_change`, qator klaviaturasi va kod yozib tanlaş özgarmadi.
- **Oynada faqat ruxsat etilgan hisoblar, ota guruhlari bilan**; çeklov bölsa pastida aytiladi. Hammasini körsatib, tanlaganda rad etiş
  rad etildi: 9433 röyxatda turardi, ötkazişda esa xato çiqardi.
- **`except`** (`in_hierarchy` yonida): guruh örniga hisoblarni bittalab sanaş rad etildi, buxgalter guruhga qöşgan yangi hisob röyxatga
  tuşmay qolardi. `query.account` ham tekşiradi.
- **Maʼlumotnomalar röyxatiga tegilmadi**: u yerda bitta bosiş hali ham oçadi.

**Codex tekşiruvidan keyin (şu kun).** Asosiy xato sinfi: ekranda yonib turgan qator bilan tugma işlaydigan hujjat boşqa-boşqa bölişi mumkin edi.

- **Tanlov kutişlardan keyin öqiladi**: jurnal yangilanayotganda eski jadvalda bosilgan qator yöqolib, eskisi yonardi, tugma esa yangisiga
  işlardi. Jurnalda tanlov kaliti - (hujjat turi, ID): ID turlar orasida takrorlanişi mumkin.
- **Belgi qöyilgan qator tanlanadi ham**: Delete, "Öçirişga belgilaş", oçiş va Дт/Кт bitta qatorga işlaydi. Ikki va undan köp belgida bitta
  hujjatlik amallar yöq.
- **`rowBusy`**: amali ketayotgan hujjatga ikkinçi amal (tugma, menyu, Delete) boşlanmaydi. Tugmani öçirib qöyiş yetmasdi: qator qayta
  tanlansa u yana yonardi.
- **Belgilaş sörovida `posted`**: mijoz qoralama deb körib turgan hujjatni boşqa odam ötkazib qöygan bölsa, 409 `stale_state`. Avval ötkaziş
  bildirmay bekor bölardi. Maydon ixtiyoriy, eski mijozlar uçun özgariş yöq.
- **Bitta tanlangan qatorni ötkaziş `group` siz ketadi**: aks holda töxtagan navbatdagi hujjat rad etilardi (60-qoida).
- **Otbor maydonida hisob çeklovi yöq** (`anyAccount`): jurnal va hisobotda oldin yozilgan hisoblar ham tanlanadi.
- **Rad etilgani**: tugmani qator darajasidagi huquq va `_blanks` böyiça oldindan öçiriş (server sababini aytadi, öçiq tugma aytmaydi); Дт/Кт
  yozuvini qatorga qarab almaştiriş (tugma sakrardi); qatordagi yagona maydon tozalansa qator yozilmasligi (hamma turdagi maydonda avvaldan şunday).

## Tabel qismida tor ustunlar (2026-12-31)

Sabab: iş vaqti tabelida 31 kun ustuni bor, har matn katagi 140 px edi - jadval 4000 px dan keng çiqardi.

- Yangi YAML kaliti yöq: `type: string`, `length` 1..4 bölgan ustun özi tor (38 px) va örtaga tekislangan. Valyuta kodi kabi
  ustunlar ham şunday çiqadi.
- Şunday ustun 8 ta va undan köp bölsa qator raqami va birinçi ustun (xodim) gorizontal suriganda joyida qoladi.
- `list_format` ning `ok` va `muted` uslubi endi kiritiş katagidagi matnga ham taʼsir qiladi (avval faqat `danger`).

## Codex tekşiruvidan keyingi tuzatişlar: 0.67.0 (2026-12-31)

0.67.0 uçun tayyorlangan, hali tekşirilmagan 13 commitni Codex öqidi va 40 ga yaqin joyni körsatdi, tuzatişlarning özini ikkinçi marta
öqib yana 50 dan ortiqni. Har biri tekşirildi, haqiqiysi tuzatildi. Qayta uçramasligi uçun asosiy sabablar:

- **Balansdan taşqari belgi: baza va sxema ajralib qolmasin.** Hisoblar rejasi migratsiya tranzaksiyasining içida yoziladi: rad etilsa
  şu tranzaksiyadagi ustunlar ham eskiligiça qoladi (▶ da şu bilan tugaydi). Dastur işga tuşayotganda rad etiş uni oçilmaydigan qilib
  qöyardi: endi migratsiya bazadagi belgilar bilan qayta yuradi (`KeepChartMarks`), yaʼni qolgan tuzilma özgarişlari qöllanadi,
  administratorga `chart_problems` çiqadi. Provodka yozilgaç belgilar qayta öqiladi (`VerifyEntrySides`): hisoblar tranzaksiyadan
  oldin öqiladi, orada ▶ bosilişi mumkin.
- **Röyxat: bosilgan qator va belgi qöyilgan qator bitta hujjat.** Bitta belgi boşqa qator bosilganda olinadi. Ikki va undan köp belgi
  qoladi: u guruh amali uçun ataylab qöyilgan.
- **Sahifa almaşgandan keyin kelgan javob uni qayta çizmaydi** (`formDone`, `refreshRows`): har amal öz sahifasini eslab qoladi.
- **Forma taymeri va tugmasi bitta tekşiruvdan ötadi** (`formShot`): sörov ketgandan keyin forma özgargan bölsa natija taşlanadi. Taymer
  özi qayta söraydi, tugma esa odamga aytadi: u ataylab bosilgan, jimgina qayta yuritiş skriptni ikki marta işlatardi.
- **Maydon turi almaşsa qaysi kalit qolişini sxema yuklovçisining özi aytadi** (`dropStaleKeys`): yuklanmasa, şu maydonning yaşirin
  kalitlari bittalab sinaladi. Avval qoidalar muharrirda jadval qilib takrorlangan edi - tekşiruvda undan ikki marta kamçilik topildi.
  Olib taşlangani foydalanuvçiga aytiladi: formula yoki şart jim yöqolsa, buni hujjat notöğri hisoblanganda bilib qolardi. Boşqa
  maydonning formulasi yoki şartiga tegilmaydi, saqlaş rad etiladi: u yerda nima kerakligini odam biladi. Tekşiruv xotirada, fayl
  faqat sxema yuklansa yoziladi.
- **YAML langari (`&`, `*`, `<<`)**: özgargan maydon mustaqil nusxa böladi, qolgan maydonlarning langarlari va ulanişlari özgarmaydi;
  langarsiz qolgan havola örniga eski qiymati yoziladi (`yamlSettle`, `api/yamlanchor.go`).
- **`TOTALS` jamlanmasining örnini server belgilaydi** (`placeTotals`, javobda `totals_fields`), ekran, CSV va Excel şuni çizadi. Avval
  har biri özi topardi va `COUNT(*)` yoki bir ustunning ikkinçi jamlanmasi yöqolardi. Qoida: öz nomidagi ustun, keyin u
  hisoblangan ustun, u band yoki guruh ustuni bölsa - jadval oxiridagi öz ustuni. Guruh ustuni yaşirilgan bölsa guruh nomi
  jamlanmasi yöq birinçi ustunga, hammasi band bölsa alohida ustunga yoziladi. Ekranda `decimal` nol böş katak, faylda 0.
- **Yozuv ketayotganda forma qulflanadi** (`writing`, `inert`): taymer, `on_change` va foydalanuvçi bir vaqtda bitta formani özgartirardi,
  javobdan keyin forma serverdagi holat bilan çiziladi - orada yozilgani yöqolardi.
- **Fon sörovi va foydalanuvçi sörovi ajratiladi** (`api(..., bg)`, `quietly`): taymer yurgizgan sörov sessiyani uzaytirmaydi. Hamma forma
  sörovlarida vaqt çegarasi bor: javobsiz qolgan bitta sörov taymerlarni ham, tugmalarni ham abadiy kutdirardi.
- **Işlab çiquvçi skriptlari.** `check.sh full` PostgreSQL'siz "ötdi" demaydi (kod 4). Qulf endi papka emas, operatsion tizim qulfi
  (`scripts/lock.sh`): "eskirgan" qulfni taniş va öçiriş kerak emas, ikki sessiya bir-birining qulfini olib qöya olmaydi. Git for Windows'da
  `flock` yöq, uning perl'dagi özi işlatiladi. Qulf bitta klondagi hamma worktree uçun umumiy. Hook papkadagi emas, commitga
  tayyorlangan holatni tekşiradi (go.mod va `go:embed` fayllari ham); farq bölmasa papkaning özida yuradi, çunki nusxada yiğiş keşi sovuq.
  Skript faqat özi oçgan papkani öçiradi: `mktemp` yiqilganda böş nom joriy papkani öçirişga olib kelardi.
- **Jamlanmani işlab turgan bazada yoqiş** (`storage.TotalsState`). Uç holat: tayyor, qurilmoqda, yopilmoqda. Sozlama almaşgandan
  jamlanma qurilib commit bölguniça öqiş harakatlardan boradi, yoziş esa yangi jamlanmaga ham tuşadi; "tayyor" faqat qurgan
  tranzaksiya commit bölgaç qöyiladi. Oçiq tranzaksiya eski sozlamani eslab qolmaydi: yozişdan oldin jadval qulfini olib qayta öqiydi.
  Registr va provodka jadvaliga har yoziş tranzaksiyada.
- **▶ bittalab yuradi** (`schemaWrite`), baza yangi sxemaga ötgaç orqaga yöl yöq. Undan keyingi qadam yiqilsa ham yangi reyestr qabul
  qilinadi va `reload_unfinished` qaytadi: eski reyestr bilan har yozuv "nomaʼlum ustun" bölardi. Fayllar qaytarilmaydi, versiya
  yozilmaydi yoki `+tugallanmagan` bilan yoziladi - keyingi ▶ yoki oçiliş davom ettiradi. Sxema faylini yozadigan hamma marşrut şu
  navbatda: har biri oldingisi yozgan sxema bilan tekşiriladi, aks holda alohida töğri ikki özgariş birga yuklanmasdi.
- **Javobsiz qolgan COMMIT** (`migrate_commit.go`): migratsiya öz tranzaksiyasida raqamini yozadi (`migrations_done`), aloqa uzilsa şu
  raqam qidiriladi. Topilmasa va baza ham javob bermasa `ErrCommitUnknown`: taxmin qilinmaydi, fayllar qoladi, keyingi ▶ davom etadi.
- **Jamlanma belgisi bazada ham turadi** (`storage.TotalsStaleKey`): öçirilganda tozalanmay qolgan yoki ustun turi almaşgan jamlanma
  qayta işga tuşgandan keyin "tayyor" hisoblanmaydi, qaytadan quriladi. Öqiş davomida jamlanma yopilsa natija harakatlardan
  qayta olinadi.
- **Bir martalik işlov** (`oneTimeRun`): yangilaniş işlovçisining yozuvlari va "bajarildi" belgisi bitta tranzaksiyada. Ötkaziş undan keyin,
  har hujjat uçun almaşuvdagidek `unposted/` yozuvi qoladi: uzilsa hujjat şundan tiklanadi, işlov esa qaytarilmaydi. `dataset.put` ham şu
  tranzaksiyada: undan oldin ham, keyin ham alohida yozib bölmaydi (oldin - işlov takrorlansa ikki marta qöşiladi, keyin - belgi
  qöyilib, nusxa yozilmay qoladi). Baza xatosi işlovni yiqitadi, yaroqsiz qator esa avvalgidek jurnalga yoziladi.
- **Qayta söralgan `on_change` birinçi sörovdagi qiymatlarni eslaydi** (`first`, jadval qatorlari ham): undan keyin foydalanuvçi yozgani
  uniki bölib qoladi. Jadvalni butunlay almaştiradigan natija yozilganini öçirsa qöyilmaydi, saqlaş bir marta töxtaydi (`loses`).
  Boşqa skript özgartirgani tahrir hisoblanmaydi (`moveFirst`): ikkita javob yöqolsa, ikkinçisining natijasi ham qöyilişi kerak.
  Örnini yangi sörov bosgani qaytarilmaydi, sana tugaşini kutib turgani (`held`) ham - `add_row` qatorni ikki marta qöşardi.
  Jadval almaştirilganda yangi qator asl qiymatni (`first`) foydalanuvçi yozgani bilan bir xil katakdan oladi: ikkinçi almaştirişda
  ham tahriri yöqolmaydi. 10 soniyada javob bermagan hisob buyruqni kuttirmaydi (`computeSlow`), sörov esa davom etadi.
- **Hisoblanmagan formula buyruqni töxtatmaydi**: skriptga eski yiğindi emas, böş qiymat boradi. Aloqa xatosi birinçi muvaffaqiyatli
  hisobgaça qoladi: fondagi qayta uriniş osilsa ham buyruq 3 soniyadan, taymer umuman kutmaydi. Saqlaş esa kutadi. Javobsiz
  qolgan `on_change` ni ham faqat saqlaş va ötkaziş qayta söraydi: buyruqning özi şu qiymatni tozalaydigan bölişi mumkin.
- **Programma imkoniyati ustunni yaşirsa, undan hisoblangan jamlanma ham yaşirinadi** (boşqa nom bilan berilgani ham): u şu ustunniki.
  Körinadigan ustundan hisoblangani esa nomi yaşirilganiga töğri kelsa ham qoladi.
- **Konfigurator maydonning faqat özgargan kalitini yozadi**: `<<` orqali olingan qolgani meros bölib turaveradi. Meros qiymat olib
  taşlansa yoki yangi turga töğri kelmasa maydon langardan ajraladi. Faqat öz kaliti töğri kelmagan bölsa meros qoladi.
- **Sxema fayli joyida qayta yozilmaydi** (`replaceFile`): yonidagi vaqtinçalik faylga yozilib, diskka tuşgaç nomi almaşadi. Navbatda
  turib yozilgan javob navbatdan keyin yuboriladi - sekin mijoz qulfni uşlab turmasin.
- **Özgariş avval xotirada tekşiriladi, keyin diskka yoziladi** (`api/schemawrite.go`): oldin fayl yozilib, yuklanmasa qaytarilardi, orada
  dastur uzilsa buzuq sxema qolardi. Bir neçta fayl (qayta nomlaş, versiyaga qaytiş) uçun reja `.irmoq-history/pending.json` ga oldindan
  yoziladi; uzilsa `FinishSchemaWrite` uni işga tuşişda, sxema yuklanişidan oldin tugatadi. Rejadan keyin qölda özgartirilgan faylga
  tegilmaydi. Tartib: avval yozuvlar, keyin öçirişlar - uzilişda nusxa ortiq böladi, yöqolmaydi.
- **Hal bölmagan DDL eslab qolinadi** (`reloadFrom`): COMMIT javobi yöqolib, keyin foydalanuvçi eski sxemani qaytarib ▶ bossa,
  solişturiş bazada bölişi mumkin bölgan holatdan boşlanadi. Harakat jadvali ustunining turini oddiy rejim özgartirmaydi: bazadagi
  tur sxemadagidan boşqa bölsa (`reloadUnknown`, `checkUnknownMoves`) ▶ buzuvçi rejim tasdiğini söraydi, aks holda provodka va jamlanma
  har xil aniqlikda yozilardi. `migrations:` faqat işga tuşişda yuradi (jamlanma jadvallarini
  böşatadi), şuning uçun ▶ u kutib turganini aytadi (`ErrRestartNeeded`).
- **Jamlanmani qurgan COMMIT ning javobi yöqolsa** u "eskirgan" bölib qoladi va qayta quriladi: belgi tranzaksiyadan oldin qöyiladi,
  muvaffaqiyatli bölgaç olinadi.
- **Yaşirilgan jami ustuni**: foydalanuvçi yaşirgani hisoblangan ustuniga ötadi (`totals_source`), programma imkoniyati yaşirgani esa
  çiqmaydi.
- **Tabel qismidagi xususiyatlar API'da JSON matn** (sarlavhadagisi - obyekt): 0.66.0 dan şunday, taşqi dasturlar şunga tayangan.
- **Belgisi sxemadan olingan, bazada esa turgan reja:** ildizga yangi balansdan taşqari hisob qöşilmaydi (`DeclaresOffBalance`), keyingi ▶
  uni balans hisobiga aylantirib qöyardi. Bori ostiga qöşsa böladi.
- **Harakat jadvallari bir xil tartibda qulflanadi** (turi, keyin nomi böyiça: ötkaziş, bekor qiliş, belgi almaştiriş, migratsiya): aks
  holda ikki tranzaksiya bir-birini kutib qolardi. Jurnalni öqib, keyin registrga yozadigan ötkazişga tartib yordam bermaydi: migratsiya
  jadvallarni qisqa kutiş bilan oladi, ulgurmasa hammasini qöyib yuborib qayta uriladi (`lockTables`). Bitta uriniş bazaning
  `deadlock_timeout` (1 s) idan qisqa. Skripti migratsiya özgartirayotgan maʼlumotnomani öqiydigan ötkaziş hali ham uçraşişi
  mumkin: PostgreSQL bittasini uzadi va u qayta bosiladi.
- **`on_change` ham formula kabi:** javobi yöqolsa saqlaş kutadi va qayta söraydi. Fon işi emas - u maydonni özgartiradi.
- **Konfigurator tekşiruvi paket şartnomasini saqlanmagan matn bilan solişturadi** (`ExpandLayersDraft`): diskdagisi bilan
  solişturilsa, birga özgarayotgan ikki fayl bir-birini rad etardi.
- **Rad etilgan taklif:** `version.go` da hali 0.66.0 turgani xato emas - versiya reliz commitida almaşadi.
- **Ataylab qoldirilgan:** xususiyatdagi vaqt sekundgaça (millisekund tuşib qoladi, kiritiş oynasida u yöq). Öz öqiş usuli yöq
  tranzaksiya qobig'i bilan provodka yozilmaydi, xato beradi: aks holda hisob belgilari tekşirilmasdi. `query:` hisobotda `columns:`
  yöq, sxema yuklovçisi rad etadi - shu sabab u yerdagi ustun nomi tarjimasi haqidagi topilma xato emas.
- **`check.sh`**: oldingi uzilgan tekşiruvdan qolgan PostgreSQL yopilmasa testlar yuradi, lekin natija "yiqildi" böladi. Hook öçirişga
  tayyorlangan, nusxasi esa papkada qolgan faylni ham körinadi: tekşiruv nusxada (snapshot) boradi. Yangi qulf bilan birga eski
  versiyaning papkasi (`irmoq-check.lock`) ham olinadi: hali yangilanmagan worktree'dagi tekşiruv ham kutadi.

## Dastur yopilganda fon işi (2027-01-01)

O92, O80 ning davomi. Foydalanuvçi boşlagan fon işi (`api/bgjobs.go`) öz röyxatida edi, `Server.Shutdown` esa uni bilmasdi: baza iş ustida
yopilar, işlov natijasi yöqolardi.

- **Alohida kutiş emas, mavjud röyxat.** Fon işi ham `jobState.begin` dan ötadi: kutiş, muddat (`JobShutdownGrace`), bekor qiliş va
  yopilayotganda rad etiş (503 `busy`) reglament işiniki bilan bir xil. «Dastur böşmi» (`IdleFor`) va «yangilaş mumkinmi»
  (`WorkRunning`) ham faqat şu röyxatga qaraydi.
- **1C bilan «hammasini sinxronlaş» ham kirdi**: reja bandida u yöq edi. U ketayotganda dastur özini böş deb hisoblab yopilişi yoki
  yangilanişi mumkin edi. Yopilişda hujjatlar orasida töxtaydi: olingani joyida, qolgani keyingi safar olinadi.
- **Eksport kutilmaydi, darhol bekor böladi**: fayli faqat xotirada, dastur bilan birga yöqoladi. Uni kutiş foydasiz. Bekor qiliş
  `jobState` böyiça (`cancelKind`): `refuse` bilan bitta qulf, oraliqda qabul qilingan eksport qolib ketmaydi. Faylni yasaş bosqiçi
  uzilmaydi: eng katta hisobotda (100 ming qator, 10 ustun) yoziş 1,1 soniya, buning uçun `xlsx` ga ctx qöşilmadi.
- **Boşlangan yozuv oxirigaça boradi** (Codex tekşiruvi, 2027-01-01): 1C maʼlumotnomalari tranzaksiyasi va ommaviy ötkazişda hujjatning
  tarix yozuvi bekor bölgan ctx bilan ketardi. Birinçisi butunlay qaytarilardi, ikkinçisida hujjat ötib, tarixi yozilmasdi.
- **Boşlanmagani boşlanmaydi**: hujjat ötkazadigan fon işlovi yozişdan oldin qayta ötkaziş tugaşini kutganda bekor bölmasdi va muddatdan
  keyin ham yozardi. Endi «yozilmoqda» bosqiçi (`runProcessor`) kutişdan keyin, tranzaksiyadan oldin boşlanadi.
- **1C bilan sinxronlaş holati**: iş qolgan bölsagina «töxtatildi». Hammasi olinib bölgan bölsa «tugadi», yozuvning öz xatosi esa
  yopiliş sababi bilan almaştirilmaydi.
- **Qoralamalarni ötkaziş hujjatlar orasida töxtaydi**: boşlangan hujjat oxirigaça boradi, qolgani qoralama bölib turadi.
- **Çegara**: fon işining holati xotirada, qayta işga tuşgandan keyin u röyxatda körinmaydi.
- Test: `api/shutdown_test.go` (`TestShutdown_Background`, `_ExportStopsAtOnce`, `_OneCSyncAll`, `_OneCCatalogWriteFinishes`, `_ProcessorWaitingForRepost`,
  `TestBulkPost_CanceledKeepsEvent`), `standalone/job_shutdown_test.go`
  (`TestRun_ShutdownWaitsForBackground`).

## Bir vaqtda boşlangan sinxronlaş (2027-01-01)

O84. Ikki baza bir vaqtda bir-biriga `/sync` qilsa, har biri narigisining javobini öz `exchangeMu` si ostida kutardi, narigi baza esa xabarni
qabul qiliş uçun öşa qulfni kutardi. Ikkalasi ham sörov muddati (5 daqiqa) tugagunça turib, xato bilan oçilardi.

- **Tarmoq sörovi paytida qulf uşlanmaydi** (`exchangeSync`). Şu payt narigi bazaning xabari qabul qilinişi mumkin, şuning uçun tugun
  holati har qadamda bazadan qayta öqiladi. Bitta bazadagi ikki server avvaldan ham umumiy qulfsiz işlaydi: himoya tranzaksiyada.
- **`/sync` lar va almaşuv sozlamalari özaro navbatda** (`lockExchangeConfig`: avval `exchangeSyncMu`, keyin `exchangeMu`), xabar qabul qiliş
  va beriş bu navbatni kutmaydi. Sozlama ham kutmasa, sinxronlaş yarmida manzil almaşib, eski bazaning xabari yangi tugunniki bölib
  yozilardi (Codex tekşiruvi). Narxi avvalgidek: narigi baza javob bermasa, sozlamani saqlaş sörov muddatigaça kutadi.
- **Xabarlar endi HTTP orqali ham yölda uçraşişi mumkin.** Ikkala bazada tahrirlangan yozuv uçun mavjud qoida: markaz bölsa markazniki
  qoladi, bölmasa farq keyingi uçraşmagan almaşuvda yöqoladi («Uç baza almaşuvi», «Almaşuvda markaz baza»).
- **Eskirgan xabar öşa sinxronlaşning özida qayta tuziladi** (`exchangeLateRetries`, 3 marta): aks holda narigi baza uni ötkazib yuborar,
  sinxronlaş esa muvaffaqiyatli körinardi. Özgarişlar yöqolmasdi, lekin faqat keyingi safar yetib borardi.
- **Rad etilgan**: bandda darhol rad etiş (409) - jadval böyiça bir vaqtda boşlanadigan ikki baza har safar bir-birini rad etardi.
- Test: `api/exchange_sync_both_test.go`.

## Dizaynerlar eskirgan nusxani saqlamaydi (O114, 2027-01-01)

- **Hodisa.** Rol dizayneri oçiq turganda boşqa oynada rolga huquq qöşilsa, «Saqlaş» uni jimgina öçirardi. Fayl matni va obyekt xossalarida
  bu tuzatilgan edi, dizaynerlarda yöq.
- **Qaror: `rev` - tahrirlanadigan qismlarning xeşi** (`api/configurator_rev.go`). GET har qism uçun belgi beradi (`permissions`, `row_access`,
  `hidden_fields`; `fields`, `synonyms`, `script_inline`; `form`, `gap`; `report`), PUT va DELETE uni qaytaradi, farq bölsa 409 `stale_state`.
  Faqat yoziladigan qismlar solişturiladi: boşqa vkladkada saqlangan skript yoki izoh xalaqit bermaydi.
- **Nega `old` emas.** Xossalarda eski qiymatning özi yuboriladi, chunki u mijozda bor. Dizaynerlar esa sxemadan hisoblangan şaklni oladi
  (`formJSON`, `reportPayload`): uni fayldagi YAML bilan solişturiş soxta ziddiyat berardi.
- **Belgi sxemadan oldin öqiladi**: ikkalasi orasida saqlansa belgi eskisi bölib qoladi, yaʼni ortiqça rad etiş bölişi mumkin, jim yöqoliş yöq.
- **`rev` yuborilmasa tekşirilmaydi** (skriptlar va eski mijozlar uçun).
- UI'da hammasi `designerSend` orqali: ikki marta bosiş ikkinçi sörovni yubormaydi, javob kutilayotgandagi özgariş saqlanmagan bölib qoladi.
- **Codex tekşiruvidan keyin:**
  - javob faqat yozilgan qismning belgisini beradi (`partRevs.only`). Avval hammasini berardi: ekranda eski turgan qismning belgisi
    yangilanib, keyingi saqlaş boşqa oynaning özgarişini ziddiyatsiz öçirardi;
  - UI faqat özgargan qismni yuboradi (`partsSend`), server yuborilmagan qismga tegmaydi (`permissions` va `fields` ham ixtiyoriy);
  - hisobot butunlay qayta yozilmaydi, faqat farqi (`mergeReport`): izoh va dizayner bilmaydigan kalitlar qoladi;
  - maydon nomi almaşsa eski nomi `was` da keladi, şunda `id` va sinonimlar saqlanadi;
  - tozalaş va öçiriş javobi kelguniça dizayner qulflanadi (`designerWipe`), obyektni öçiriş ham belgi bilan.
- **Ikkinçi Codex tekşiruvidan keyin:**
  - `<<` orqali kelgan kalit öçirilsa xarita langardan ajraladi (`setYAMLKey`), içidagisi özgarsa oldin mahalliy nusxa olinadi (`yamlPin`):
    aks holda öçirilgan rol huquqi meros bölib qaytardi. Langarga ulangan boşqa joylar eski holida qoladi;
  - `was: ""` - yangi maydon: nomi bir xil eski maydonning `id` va sozlamalarini olmaydi. `was` yöq (eski mijoz) - avvalgidek nomi böyiça;
  - dizayner `dzGet` bilan oçiladi: keçikkan javob yangi oçilganini almaştirmaydi; navbatdagi saqlaş dizayner taşlab ketilgan bölsa ketmaydi;
  - sörovda qolmagan parametrning `param_synonyms` yozuvi olib taşlanadi: sxema uni rad etadi, konstruktorda esa tuzatadigan joyi yöq.
- **Rad etilgani:** belgini majburiy qiliş (skript va eski mijozlar sinadi); belgini sxemadan keyin öqiş (jim yöqoliş qaytadi); ruxsatlar
  röyxatining tartibi özgarganini ziddiyat demaslik (ortiqça rad etiş zararsiz); bitta papkani ikki server jarayoni yozişi (navbat bitta
  jarayon uçun, bunday işlatiş qöllanmaydi).

## Rasm turgan yozuvning huquqi bilan beriladi (O113, 2027-01-01)

- **Hodisa.** `GET /images/{id}` faqat kirgan foydalanuvçini tekşirardi. Id hisobot, tarix yoki eksportda matn bölib körinadi, şuning uçun uni
  bilgan kişi yopiq yozuvning yoki yaşirin maydonning rasmini ham olardi.
- **Qaror: joyni topib, öşa joyning huquqi** (`api/image_access.go`). Rasm bir neçta joyda tursa, bittasi yetadi. Ruxsat yöq bölsa javob yöq
  rasmniki bilan bir xil (404). Hamma rasm maydonini çeklovsiz köradigan foydalanuvçi uçun baza qidirilmaydi.
- **Nega imzolangan manzil emas.** U muddatli bölgani uçun brauzer keşini buzardi, imzoni esa rasm idʼsi qaytadigan har bir javobga qöşiş kerak edi.
- **Nega indeks yöq.** 100 000 tovarda çeklangan foydalanuvçiga bitta rasm SQLite'da 31 ms, PostgreSQL'da 15 ms (çeklovsizga 1 ms) va özgarmagan
  rasmning tanasi qayta yuborilmaydi. Indeks esa har yozuvni sekinlaştirardi.
- **Yuklagan kişi rasmini doim köradi**: forma hali saqlanmagan bölişi mumkin. Egasi endi login emas, hisob belgisi bilan yoziladi (`accountKey`):
  öçirilgan login boşqa odamga berilsa, rasmlar unga ötmaydi.
- **Konstantadagi rasm hammaga oçiq**, çunki `GET /constants` ham şunday.
- **Yozuvda turmagan rasm** (tarixdagi versiya, işlov natijasi, skript töldirgan forma, BI jadvali): idʼni server özi beradi, şuning uçun öşa javobni
  olgan hisobga rasm 10 daqiqaga oçiladi (`api/image_grant.go`, xotirada). Foydalanuvçi sörovda özi yuborgan id bundan mustasno.
- **Brauzer keşi `no-cache` + `ETag`** (avval 24 soat serversiz): huquq olib qöyilsa darhol işlaydi, özgarmagan rasm 304 bilan tanasiz qaytadi.
- **Tabel qismi va hujjat doirasi bitta SQL sörovda** (`OpChildContains`): alohida öqilsa orada hujjat boşqa doiraga ötişi mumkin, 100 000 hujjatdagi
  logotip esa hamma qatorni xotiraga olardi. Xususiyat kaliti aniq solişturiladi (`ChildContains.Member`): JSON içidan matn qidirilsa, rasm
  bölmagan xususiyatda turgan id ham rasmni oçardi.
- **Vaqtinça ruxsat huquq bilan birga tugaydi** (`imageGrant.who`, `sameRights`), id esa faqat rasm turadigan joydan olinadi (`imageNames`: sarlavha va har
  tabel qismi alohida). Brauzer keşi bitta tokenniki: hisob almaşsa taşlanadi.
- **Codex topilmalaridan rad etilgani:** heç qayerda turmagan rasm hamma rasm maydonini köra oladigan foydalanuvçiga berilişi (u şundoq ham hammasini
  köradi); maketda yoki işlovda skript bergan rasm (bu matn kabi skript muallifining tanlovi); xususiyat içidagi xususiyatlar rejasi (qiymatning özi ham öqilmaydi);
  0.68.0 dan oldin API orqali katta harfda yozilgan rasm belgisi (endi yozişda kiçik harfga aylanadi, rasm yuklaş ham kiçik harfda beradi).
- **Ataylab qolgani:** idʼni bilgan va biror rasm maydoniga yoza oladigan kişi uni öz yozuviga qöyib, rasmni oçişi mumkin. Saqlaşda rad etiş skript yoki
  «asosida kiritiş» töldirgan rasmni ham tösardi; qöyilgani tarixi yoqilgan (`history`) obyektda körinadi.

## Konfiguratorga kiriş oynasi (O112, 2027-01-01)

- **Hodisa.** Konfigurator login va parolni brauzer savoli (`prompt`) bilan sörardi: parol oçiq körinardi, ikki bosqiçli kod esa umuman söralmasdi.
- **Qaror: öz oynasi (`cfgLogin`), sahifa ostida joyida qoladi.** Saqlanmagan tahrir yöqolmaydi, kutayotgan sörov kirilgandan keyin aynan
  avvalgi tanasi bilan qayta ketadi (`authFetch`; fayl yuklaş va eksport ham şu orqali).
- **Administratorlik kirişda tekşiriladi** (`/auth/me`): aks holda oddiy foydalanuvçining tokeni saqlanib, har bir sörov 403 berardi va
  boşqa hisob bilan kiriş yöli qolmasdi. Bunday sessiya darhol yopiladi.
- **Bekor qilingan uriniş hisobga olinmaydi**: keçikkan javob oynani yopmaydi va token yozmaydi. Javob 20 soniyada kelmasa uriniş töxtaydi.
- **Oyna oçiqligida orqadagi sahifa `inert`**, Esc sahifa darajasida eşitiladi: öçirilgan tugmada fokus yöqolib, Esc işlamay qolardi.
- **Oyna bitta sörovga bir marta çiqadi**: kirilgandan keyin ham 401 kelsa xato qaytadi, aks holda oyna tugamasdi. Oddiy foydalanuvçi tokeni
  (403) uçun ham administrator kirişi taklif qilinadi; bekor qilinsa şu token uçun qayta söralmaydi.
- **Server bergan, lekin qabul qilinmagan sessiya yopiladi** (bekor qiliş, muddat, administrator emas). Şuning uçun uriniş bekor qilinganda kiriş
  sörovi uzilmaydi: uzilsa server oçgan sessiyaning tokeni bilinmay qolardi.

## Yaşirin maydon: öqiş va yoziş alohida (O115, 2027-01-01)

- **Hodisa.** `hiddenSet` öqiş yoki yoziş huquqi bor har bir rolni sanardi va yaşirmagan bitta rol yetardi. Biri öqiydi va maydonni yaşiradi,
  ikkinçisi faqat yozadi: maydon hamma joyda oçilib ketardi, garçi ikkinçi rol öqişga umuman ruxsat bermagan.
- **Qaror: har amal öz rollari böyiça** (`hiddenBy`, `api/mask.go`). Öqişda yaşirin maydonlar - `read` bergan rollar kesişmasi (`hiddenSet`), yoziş
  taqiqi - `write` bergan rollarniki (`lockedSet`). `read` umuman bölmasa, biror rol yaşirgan hamma maydon maskalanadi.
- **Körinadi, lekin yozilmaydi** holati paydo böldi: `/metadata` maydonga `locked: true` qöyadi, forma uni öçirib körsatadi va yubormaydi. Belgisiz
  forma hamma maydonni yuborar va har saqlaş 403 bölardi.
- **Yoziladi, lekin körinmaydi** holati ham bor: faqat yozadigan rol API orqali yoza oladi, javobda qiymat qaytmaydi. Formada maydon yöq.
- **Maʼlumot registri** hamma maydonni birga yozadi, şuning uçun yoza olmaydigan maydoni bor foydalanuvçi unga umuman yozolmaydi (avval ham şunday edi).
- **Formaga skript qöygan qiymat** (`on_open`, `on_change`, nusxa, asosida kiritiş): yaşirin maydonniki javobda qaytmaydi; körinadigan, lekin
  yozilmaydigan maydon esa formada faqat saqlangan qiymatni körsatadi. Aks holda forma saqlanmaydigan sonni va undan hisoblangan yig'indini körsatardi.
- **Majburiy, lekin foydalanuvçi yoza olmaydigan** maʼlumotnoma maydonini `before_write` töldira oladi: u skriptdan keyin tekşiriladi.
- **Skript va dataset muallifi oçgan qiymat** (O119) hozirça uning tanlovi: skript töliq yozuvni köradi, çunki hisob-kitob unga tayanadi.

## Yangiliklar tört tilda: bitta manba, ikki joy (2027-01-01)

- **Loyiha qarori.** GitHub'dagi har yangilik tört tilda (özbek kirill, yangi lotin, rus, ingliz), kanalda esa özbek kirill va rus. Avval kanalda
  kirill va lotin edi, GitHub relizida faqat lotinça CHANGELOG bölimi turardi.
- **Manba bitta - `telegram/` dagi post.** Kanal, reliz sahifasi va `docs/news/` şundan yiğiladi: alohida fayllarda tillar bir-biridan orqada qolardi.
- **CHANGELOG tarjima qilinmaydi.** U dasturçi uçun batafsil (bitta versiya 100 qatorgaça), törtta nusxasi har relizda eng köp vaqt olardi. Reliz sahifasida
  u yig'ilgan holda turadi; kengligi böyiça bölingan qatorlar biriktiriladi, çunki GitHub reliz matnida har qator oxirini yangi qator qiladi.
- **`docs/news/` bugungi kunga bog'liq emas**: sanasi oxirgi relizdan keyingi post unga keyingi relizda tuşadi. Aks holda sahifa testi kun almaşişi bilan yiqilardi.
- Sahifada va relizda loyiha nomi - IrmoqDev. Buyruq va fayl nomlari (`irmoq.exe`, `IRMOQ_...`) özgarmaydi.

## Bazadagi qatlam: bir neça fayl bitta tranzaksiyada (O117, 2027-01-01)

- **Ikki rejim - ikki yöl.** Papkada tranzaksiya yöq, şuning uçun u yerda reja fayli (`pending.json`) qoladi. Bazadagi qatlamda esa baza tranzaksiyasi
  yetarli: `ConfigLayerStore.ChangeConfigLayerFiles`. Umumiy oqim (`swapSchemaFiles`) farqni bilmaydi, uni `schemaFiles.prepare` yaşiradi.
- **Bekor qiliş mazmunni emas, qatorni tiklaydi.** Mazmundan qayta yozilsa `base_hash` hozirgi asosdan hisoblanar va yetkazuvçi yangilanişi bilan
  ziddiyat körinmay qolardi.
- **Qaytariş xatosi asosiy xatoga qöşiladi**, örnini bosmaydi: foydalanuvçi avval nima uçun rad etilganini, keyin holat tiklanmaganini köradi.
- **Yordam matni sxema tekşiruvidan ötmaydi**: u sxemaga kirmaydi, tekşiruv esa boşqa fayldagi xato tufayli uni saqlaşga yöl qöymasdi.
- «Yetkazuvçi variantini oliş» avval sxemani tekşiradi, keyin nusxani öçiradi: öçirib, xatoda qaytarişning hojati yöq.

## Almaşinuvda hujjatlar bog'lanişi (O118, 2027-01-01)

- **Bog'laniş mazmun emas.** U solişturişga kirmaydi (`canon`): eski bazalar yangilangaç hamma hujjat «özgargan» bölib körinmaydi va qayta ötkazilmaydi.
- **Faqat qöşiladi.** «Şu hujjat undan yaratilgan» degan fakt özgarmaydi, şuning uçun xabarda yöqligi öçiriş degani emas, uçraşgan tahrirda esa
  qaysi tomon tanlanişidan qatʼi nazar yoziladi.
- **Rejaga kirmagan ota yuborilmaydi**: u hujjat narigi bazada heç qaçon bölmaydi.
- **Format raqami oşirilmadi.** Eski platforma notaniş maydonni tuşirib qoldiradi, hujjatlar avvalgidek almaşinadi; keyin töliq almaşuv yetişmaganini qöşadi.

## Yaşirin maydon skript va dataset orqali körinişi: ogohlantiriş (O119, 2027-01-01)

**Loyiha qarori (2027-01-01): skript töliq yozuvni köraveradi, `irmoq check` esa qiymat rolga körinadigan joyga çiqsa ogohlantiradi.**

- **Rad etilgan yöl:** skriptga maskalangan maʼlumot beriş. Tannarxga tayangan hisob-kitob rolga qarab boşqaça çiqardi yoki yiqilardi.
- **Xato emas, ogohlantiriş:** baʼzan muallif buni ataylab qiladi (kassirga faqat yakuniy narx). Çiqiş kodi 0 qoladi.
- **Faqat şu natijani köra oladigan rol aytiladi:** ötkazmaydigan rolga `post_question` matni, yangi hujjat yarata olmaydiganga «asosida» natijasi bormaydi.
  Huquq serverdagidek hamma roldan yiğiladi, şuning uçun yaşirgan rol yana ikkita rol bilan birga qaraladi (`leaksTo`): biri yaşirib, boşqasi yozişga
  yoki datasetga ruxsat bersa ham aytiladi. Maydonning özini oçadigan rol bilan birga esa yaşiradigan narsa qolmaydi.
- **Nişon maydonini öşa rol ham yaşirsa - ogohlantiriş yöq.** Solişturiş (`cost > 5`) va `COUNT` ham qiymatni aytmaydi.
- **Forma skriptlari va çop maketi tekşirilmaydi:** birinçisiga qiymatni forma beradi, ikkinçisiga yaşirin maydon olib taşlangan holda beriladi.
- **O71 ham şu qaror bilan yopildi:** `before_delete`, `before_unpost`, `before_write` dagi xabar aytiladi, `on_open` dagi sörov natijasi esa yöq.
- **Çegara:** sörov natijasi, modul funksiyasi va qayta yozilgan özgaruvçi orqali kelgan qiymat aytilmaydi. Yolg'on ogohlantiriş ötkazib yuborilganidan
  yomonroq: odam hammasini öqimay qöyadi.

## Yopiliş, yangilaş va kutayotgan on_change çegaralari (2027-01-01)

0.68.0 dan keyingi Codex tekşiruvi topilmalari.

- **Yopilişda hamma ulaniş birdan yopilmaydi** (`http.Server.Close`): `inFlight` nolga tuşgan bölsa ham javob hali yozilayotgan bölişi mumkin. Faqat
  sörov yuborilmagan (`StateNew`) ulanişlar yopiladi; ularni `TrackConns` sanaydi, u `Serve` dan oldin çaqiriladi.
- **Yangilaş oldidan tekşiriş va taqiqlaş bitta qadam** (`ReserveRestart`, `selfupdate.Host.Reserve`). `Busy` ning özi yetmasdi: tekşiruv bilan
  fayl almaşişi orasida boşlangan iş uzilardi. Yangilaş yiqilsa taqiq olinadi. `Busy` qoldi: yuklab olişdan oldin va jarayon tugaşini kutişda kerak.
- **Bekor bölgan ctx bilan öqilgan sozlama - maʼlumot emas.** `jobSetting` xatoda standart qiymatni beradi, şuning uçun jadval işni boşlaşdan oldin
  `ctx.Err()` ni, dataset esa öqiş xatosini alohida tekşiradi.
- **Bekor qiliş va yozişga ötiş bitta qulf ostida** (`enterWrite`): foydalanuvçiga «bekor qilindi» deyilgan iş yozmaydi.
- **Sinxronlaş bekor bölgandan keyingi xato turiga qarab ajratiladi**, ctx holatiga qarab emas: boşlangan hujjat oxirigaça yoziladi va haqiqiy xato beradi.
- **Kutayotgan on_change navbat boşida turadi** (`deferred`), alohida röyxatda emas: undan keyingilari ham kutadi. Aks holda keyingi maydonning hisobi
  oldinga ötar, kutgani esa uning natijasini eski tartibda bosib ketardi.
  Boşqa jadvaldagi çala sana ham kutiladi (skript uni öqişi mumkin, sörovda esa böş ketardi), qatori öçirilgan iş navbatdan tuşadi. Sanada fokus turganda ham kutiladi: yilning birinçi
  raqamidan keyin sana "töliq" körinadi. Saqlaş fokusga qaramaydi. Fokus köçgaç tekşiriladi (hodisadan keyin): Ctrl+Delete uni qöşni qatorga qator öçgandan keyin ötkazadi.
- **Jonli yangilaş rejalangan manziliga bog'langan**; tayyor körinişga körinib turgan panelni köçiriş esa faqat qöyiş paytida (`view.onCommit`):
  köriniş taşlansa panel eski sahifada qoladi.

## Hisobot konstruktorida köriş (O120, 2027-01-01)

- **Alohida çizuvçi ham, alohida hisoblagiç ham yöq.** `POST /configurator/reports/{nom}/preview` saqlaşdagi matnni yiğadi (`mergeReport`), sxema
  yuklagandagi kabi tekşiradi (`metadata.ParseReportSpec`) va `runReport` ga beradi: GET `/reports/{nom}` ham şundan ötadi. Ekranni dasturning
  `reportView` funksiyasi çizadi (`#/formpreview/report/...`). Test javobni saqlab qöllangandan keyingisi bilan maydonma-maydon solişturadi.
- **Hisobot işlayotgan sxemada tekşiriladi, diskdagisida emas**: maʼlumot bazadan öqiladi, baza esa qöllangan sxemaniki. Diskda töğri, işlayotganida xato
  bölsa, sabab bitta - ▶ bosilmagan (`schema_not_applied`). Ikkalasida xato bölsa diskdagi xato aytiladi, çunki saqlaş ham şuni beradi.
- **100 qatorni brauzer kesadi, server emas.** Yakun va diagramma hamma qatordan hisoblanişi kerak; server kesganda diagramma boşqaça çiqardi.
- **Sörov matni özgarsa natija özi kelmaydi.** Har harfda bazaga oğir sörov ketmasin; rang va diagramma özgarişi esa darrov körinadi.
- **Yöqolgan ustun qoidani öçirmaydi.** Sörovni tahrirlayotganda ustun vaqtinça yöqoladi; qoida jim öçsa, qaytgan ustun rangsiz qolardi. Sörovning özi
  xato bölganda oxirgi maʼlum röyxat turadi, aks holda har tugatilmagan matnda hamma qoida qizarardi.
- **Foydalanuvçi sozlamasi öqilmaydi va yozilmaydi**: köriş hisobotning özini körsatadi, administratorning şaxsiy ustun tartibini emas.

## Hisobot dizaynerida nomlar va tartib (O121, 2027-01-01)

- **Berilgan til maydonning öz nomi ustiga qöyiladi, uni almaştirmaydi.** Dizaynerda bitta katak töldirilib, qolgani böş qoldiriladi; avvalgi almaştirişda
  qolgan tillarda texnik nom chiqardi. Öz nomini olib taşlaş imkoni kerak emas: boşqa nom - şu tilni yoziş bilan beriladi.
- **Nomlar va ustunlar içma-iç birlaştiriladi** (`mergeNames`): ilgari özgargan kalit butunlay qayta yozilib, içidagi izohlar va `{...}` köriniş
  yöqolardi. Boşqa kalitlar (format, sort, chart) avvalgidek butunlay almaşadi: röyxat elementini tanib oladigan nomi yöq.
- **`param_synonyms` yuborilmasa fayldagisi qoladi, böş bölsa olib taşlanadi**: eski mijoz (va AI yordamçi) uni bilmaydi, saqlaganda öçib ketmasin.
- **Sörovli hisobotda ustun tartibi va körinişi jadvalda yöq**: ular sörov matnida, ikki joydan boşqarilsa qaysi biri ustunligi tuşunarsiz bölardi.
- **Tartib tanlanmagandagidek bölsa `columns:` yozilmaydi**: manbaga yangi maydon qöşilsa hisobotda özi paydo bölaveradi.

## Hisobot dizaynerida drill va diagramma (O123, 2027-01-01)

- **Nişonlar röyxatini server beradi** (`targets`): jurnal filtrlari va ustunlari, sörovli hisobot parametrlari, manbali hisobot filtrlari
  (davr va `moment` siz). UI öz qoidasini tuzsa, sxema tekşiruvi bilan ajralib qolardi.
- **Nomi bir xil juftliklar nişon tanlanganda bir marta taklif qilinadi.** Har çizişda qayta taklif qilinsa, öçirilgan boğlanişni qaytarib
  bölmasdi. Nom boşqa bölsa - «+ Boğlaniş».
- **Köriş oynasida qator bosilsa ötilmaydi**: nişon saqlanmagan hisobotdan taşqarida, ötilsa köriş yöqolardi. Nima oçilişi va qaysi
  qiymatlar bilan ekani yozib körsatiladi.
- **Dizayner YAML'ni öz körinişiga keltirib yubormaydi**: bitta `drill` xaritasi röyxatga aylanmaydi, yozilmagan `type` va `axis` qöşilmaydi.
  Özgarmagan `drill` va `chart` baytma-bayt qoladi.
- **Bitta qiymat va qatorlar - bitta formaning ikki holati.** «+ Qator» mavjud qiymatni birinçi qator qiladi, hamma qator olib taşlansa
  `value` ga qaytadi. Öq yozuvi faqat u çiziladigan holatda (qatorlar yoki bitta yuza) taklif qilinadi.

## Manbali hisobotda oraliq jamilar (O126, 2027-01-01)

- **Yangi körinish yozilmadi.** Server manbali hisobotga ham sörovdagi TOTALS daraxtini (`query_totals`) beradi, ekran, CSV va Excel uni
  avvaldan bir xil çizadi. Oxirgi guruhlaş maydoni daraja emas: har guruhida bitta qator bölib, jami uni takrorlardi.
- **Har tugun öz qatorlaridan hisoblanadi, bolalaridan emas** (`reportTotals`, umumiy jami ham şu funksiyada): foiz yiğindilardan qayta
  çiqadi, qoldiq çetki davrlardan olinadi.
- **Qoldiqning çeti har ölçov birikmasiniki, umumiy davrniki emas.** Umumiy birinçi davr olinsa, harakati keyin boşlangan tovarning boşlanğiç
  qoldiği yöqolardi va guruhlar yiğindisi umumiyga teng çiqmasdi. Davr taşqi daraja bölsa, oylar qoldiği yiğindisi umumiyga teng emas:
  bu qoldiqning maʼnosi.
- **Öçiq opsiya yaşirgan maydon daraja bölmaydi**: Savdo'dagi `StockByItem` `[item, variant]` böyiça guruhlangan, xarakteristikasiz bazada
  har tovar ikki marta turardi.
- **Guruhlar hisobot tartibida turadi**, son böyiça tartibda öz jamisi bilan solişturiladi, birinçi qatori bilan emas.
- **Yiğiş faqat körinişga tegadi** (çopga ham), fayllarda hamma qator bor. Svod jadvalda va dashbordda daraxt yöq.

## Hisobot otborida şartlar (O127, 2027-01-01)

- **Şart parametr nomida**: `maydon__ne=qiymat` (`eq`, `ne`, `in`, `has`, `gt`, `lt`, `empty`, `filled`). Variant, havola, fon eksporti va Excel
  parametrlarni avvaldan bir xil uzatadi, yangi saqlaş formati kerak bölmadi. Röyxat vergul bilan, matnda har qatorda bitta qiymat: matnning
  özida vergul bölişi mumkin.
- **`maydon=qiymat` maʼnosi özgarmadi.** Guruh içini olişni va işorali sonni faqat `__eq` qiladi, UI eski saqlangan qiymatni u
  özgartirilmaguniça eski nom bilan yuboradi. Aks holda masalan `parent=guruh` li eski variant boşqa qatorlarni bera boşlardi.
- **"Teng emas" - tenglikning töliq inkori**: `(şart) IS NOT TRUE` (`storage.OpNot`). SQL'dagi `<>` NULL qatorni jimgina taşlaydi. Böş degani
  NULL yoki böş matn: ixtiyoriy matn bazada `''` bölib turadi.
- **Guruh bazada yoyiladi** (`storage.OpInTree`, rekursiv sörov): ID'lar röyxati parametr bölib ketsa, katta guruhda SQLite çegarasiga
  urilardi. `parent` maydoni roldan yaşirilgan bölsa guruh yoyilmaydi, aks holda element qaysi guruhda ekani bilinib qolardi.
- **Pul va registr resursi şarti öqilgan qatorda tekşiriladi**: SQLite'da decimal - matn, resurs esa çiqimda manfiy körinadi va işora öqilgandan
  keyin qöyiladi. Çegarasi: manbada 100 000 dan ortiq qator bölsa, pul şarti uni kamaytirmaydi, davr yoki boşqa şart ham kerak.
- **Yaşirin maydon**: roldan yaşirilgani bölsa hisobot avvalgidek butunlay rad etiladi (403), opsiya yaşirgan maydonga yangi şart - 400.
- **Çegaralari**: aylanma hisobotida şart faqat ölçovga (kirim va qoldiq - hisob natijasi), xususiyatlar maydoniga şart yöq, `bool` ga faqat havolada (formada taklif qilinmaydi). Bosganda
  sörovli hisobot oçilsa, unga faqat tenglik ötadi: parametrda boşqa şart ifodalab bölmaydi.

## Hisobot bandlarining Codex tekşiruvi (O120-O127, 2027-01-01)

24 ta topilma tuzatildi. Kelajakda kerak böladigan qarorlar:

- **Guruh tarkibi ham maʼlumot.** "Guruh içidagilar" şarti maʼlumotnomani öqiş huquqi, `row_access` va `parent` körinişini tekşiradi
  (`storage.Tree.Where`): daraxt faqat foydalanuvçi köradigan elementlar böylab yuriladi. Aks holda şart natijasidan begona element
  qaysi guruhda ekani bilinardi.
- **Şart yozuvi ikki xil**: `maydon__ne` va `maydon:ne`. Aynan şu nomli maydon bölsa, u ustun turadi, şart esa ikki nuqta bilan
  (`metadata.SplitReportCond`, UI'da `condKey`). Havola va drill kalitlari şu bitta funksiya bilan tekşiriladi.
- **Havoladagi şart jimgina taşlanmaydi.** Formada yöq maydon (yaşirilgan, "ha/yöq", sananing oraliqqa siğmaydigan şarti) havolada kelsa
  körinadi. Hisoblanadigan maydonga (aylanmaning kirimi va çiqimi, `calculated`) şart - 400, formada taklif qilinmaydi.
- **Nol manbali hisobot daraxtida yoziladi**: CSV va Excel bilan bir xil. Böş katak faqat sörovli hisobotda (1C OSV odati).
- **Köriş haqiqiy ötişning özini aytadi**: ikkalasi `drillCall` dan oladi, joriy tanlov va davr ham körinadi.
- **Ustma-ust diagrammada har öqning öz ustuni bor**: ikki masştabdagi qiymat bir-birining ustiga qöyilmaydi.
- **Manba almaşganda oçiliş qoidalari öçmaydi**: yangi manbada yöq ustun qizil bölib turadi, qarorni odam qabul qiladi.

## Taşqi tizim tasdig'i faqat taşqi çaqiruvdan (O125, 2027-01-01)

Hujjat tasdiqlangani natija maydonining töldirilgani bilan bilinadi (`PostExternalDef.Done`), maydonni esa oddiy saqlaş ham yozardi.

- **Kiriş yopildi, belgi almaştirilmadi.** Alohida "tasdiqlangan" belgisi saqlaş ham mumkin edi, lekin eski hujjatlarda, almaşuv va köçirişda u yöq:
  hammasi tasdiqsiz bölib qolardi. Şuning uçun foydalanuvçi yuborgan sarlavha tekşiriladi (`externalResultInput`).
- **Özgarmagan qiymat xato emas va yozilmaydi.** Forma hamma maydonni yuboradi; yozilsa, şu orada kelgan natijani eski böş qiymat bosib ketardi.
- **Öçiriş ham taqiqlanadi** (`lock: false` da): böşagan maydon ikkinçi çekni çiqarardi.
- **Administratorga ruxsat qoldi, lekin tarixga yoziladi** (`external_manual`): javob yetib kelmaganda natijani formada kiritadi. Sörov tilida unga ham yöq.
- **Sxema skriptlari çeklanmadi:** ular işonçli kod (AGENTS 23, 31).
- **Çegara:** `client` transportida javobni brauzer yetkazadi, server uning haqiqiyligini bilmaydi. Buni faqat provayder imzosi yopadi.

## Telegram boti tillari (2027-01-01)

Loyiha qarori: bot ikki tilda işlasin, til tanlaş platformaning özida bölsin, foydalanuvçi keraksiz tilni sozlamada yopa olsin.

- **Sabab:** skript tilni `message.from.language` dan olardi. Bu Telegram ilovasining tili, özbek mijozlarning köpida u rusça: bot ular bilan rusça
  gaplaşardi. Platformaning öz xabarlari esa hammaga server tilida ketardi.
- **Eʼlon ixtiyoriy** (`languages:`): skript qaysi tillarda yoza olişini faqat muallif biladi. Yozilmagan botda heç narsa özgarmaydi, `lang:` tugmasi va
  `/til` ham skriptga boradi.
- **Tanlov `tgLink` da emas, alohida kalitda** (`telegram_lang/<bot>/<chat>`): til telefon yuborilişidan OLDIN söraladi, u paytda bog'laniş yöq.
  Çat bog'lanişi öçirilsa ham til qoladi.
- **Bazada yopilgan tillar saqlanadi, oçiqlari emas:** konfiguratsiya yangilanib til qöşilsa, u özi oçiq keladi. Mijozning eski tanlovi öçirilmaydi,
  til qayta oçilsa tiklanadi.
- **Til yuboriş paytida tanlanadi** (`TelegramSend.In`, `tgOutbox`, `tgBroadcastPlan`): `telegram.send` ni çaqirgan skript mijoz tilini bilmaydi.
- **Birinçi tanlovdan keyin `event: "start"`, keyingilarida `"language"`:** skript salomlaşişni takrorlamasligi mumkin. Kod bilan (`/start <kod>`) bog'langan
  çatda ham avval til söraladi, skript `"linked"` emas, `"start"` oladi.
- **Bog'langan, lekin til tanlamagan mijozning xabari töxtatilmaydi:** asosiy tilda javob oladi. Bog'lanmagani uçun avval til söraladi.
- **`/til` Telegram menyusiga qöşiladi** (`setMyCommands`), administrator BotFather'da yozgan boşqa buyruqlar saqlanadi.

## Huquq, çeklov va butunlik: global tahlildan 12 topilma (2027-01-02)

O132-O140.

- **Hujjat fayli (loyiha qarori).** Ötkazilgan hujjatga fayl qöşiladi, lekin öçirilmaydi, administrator ham: fayl hujjatning asosi, skaner nusxasi esa
  odatda keyin keladi. Yopilgan davrda ikkalasi ham yopiq, qoralamada ham. Öçiriş hujjatni yolg'iz oladi (`docs.edit`): aks holda tekşiruv bilan
  öçiriş orasida hujjat ötkazilib qolişi mumkin. Vazifada tarix ham, çeklov ham yöq.
- **Uriniş tekşiruvdan oldin band qilinadi.** Xatolar va hozir tekşirilayotganlar birga 5 tadan oşmaydi. Ortiqçasi 429 emas, navbat oladi (5 soniyagaça):
  bitta IP ortidagi ofis ertalab birga kiradi. Parol almaştiriş va 2FA hisob böyiça ham sanaladi, lekin alohida kalitda (`user:`): oçiq qolgan
  sessiyadagi taxmin egasining kirişini boşqa IP'dan yopib qöymasin. Navbat `authFileMu` dan oldin kutiladi.
  Launcher'da ham şunday (`launcher/loginlimit.go`, ataylab nusxa), faqat login va hisob kaliti yöq: u yerda parol bitta.
- **Tana çegarasi bitta joyda** (`bodyLimitFor`), yangi yöl özi himoyalangan. Kattaroq kerak bölgan yöl şu röyxatga yoziladi, öz kiçik çegarasi
  esa yölning özida qoladi.
- **Guruhlar aylanasi: eng kiçik id yuqoriga çiqadi.** «Oxirgi kelgan yutadi» ikki bazada ikki xil natija berardi. Tanlov faqat aylananing öziga
  bog'liq. Xabarni rad etiş ham töğri kelmasdi: har bir köçiriş öz bazasida töğri, rad etilgan xabar almaşuvni butunlay töxtatardi.
  Tekşiruv hamma guruhlar böyiça (faqat kelganlari emas) va xabarning oxirgi qismida: oldin hosil bölgan aylana ham oçiladi.
- **`Batches` jamlanmasi ölçov bilan yoqildi** (çegara 20% edi). 5 qatorli sotuvni ötkaziş, mediana, jamlanmasiz -> jamlanma bilan:

  | Tovarda harakat | SQLite | PostgreSQL |
  |---|---|---|
  | 0 | 19 -> 18 ms | 25 -> 26 ms |
  | 100 | 35 -> 24 ms | 28 -> 27 ms |
  | 1 000 | 97 -> 29 ms | 44 -> 27 ms |
  | 10 000 | 639 -> 27 ms | 170 -> 28 ms |

- **Davr oxiri (loyiha qarori): oxirgi kun töliq kiradi.** Özgariş faqat formada: kun tanlanadi, sörovga keyingi kun boşi ketadi. `&To` ning maʼnosi
  (kirmaydi) va hisobot matnlari özgarmadi, aks holda mijozlarning öz hisobotlari va saqlangan variantlari buzilardi. Bahosi: sörov hisobotida davr
  oxiriga soat berib bölmaydi.

## Tekşiruv qulfi: navbat blokirovkasiz kutiladi (2027-01-02)

- **Nima böldi.** Qulf egasi bölgan `check.sh full` majburan töxtatildi (Windows `TerminateProcess`), navbatda turgan törtta papka esa
  yarim soat qotib qoldi: jarayonlar orasida qulf egasi yöq, lekin uni heç kim ololmaydi.
- **Sabab.** Git Bash'dagi `flock` egasiz qolgan qulfni faqat kutuvçi yolg'iz bölsa taniydi. Blokirovkada turgan ikki kutuvçi qulfni
  bir-biri uçun "band" qilib turadi. `kill -9` da bu körinmaydi: u jarayonga qulfni özi yopişga imkon beradi.
- **Yeçim.** `os_lock` navbatni 0,2 soniyalik urinişlar bilan kutadi (`LOCK_NB`). Navbat tartibi kafolatlanmaydi, avval ham yöq edi.
- Eski şoxçadagi skript hali eskiça kutadi: yangisi bilan birga yurişi mumkin, lekin ikkita eski kutuvçi yana qotişi mumkin.
- Test: `TestLock_KilledOwner` (`internal/devtools`).

## Skriptda tenglik: röyxat va lug'at içi ham qiymat böyiça (2027-01-02)

- **Savol (O61).** `5 == decimal("5")` true, `[5] == [decimal("5")]` esa false edi, teskari tartibda true. Yo içini ham qiymat böyiça
  solişturiş, yo şunday qoldirib hujjatda yoziş kerak edi.
- **Qaror.** Içi ham qiymat böyiça. Natija tartibga bog'liq bölsa, xato körinmaydi: skript jim boşqa yöldan ketadi. Faqat false berib,
  teskarisi true bergan joylar özgaradi; Decimal qatnaşmagan tenglik (`5 == "5"`, `5 == 5.0`) avvalgidek false.
- **Qanday.** `sameValue` (`businesslogic/safeops.go`) Tengo tengligini özi aylanadi va körilgan juftliklarni eslab qoladi: özini öz içiga olgan
  qiymatda Tengo'niki töxtamay, Go stekini töldirib dasturni yopardi. Literal bilan tenglik (`x == []`) avvalgidek Tengo'da.
- Test: `TestScript_DecimalEqualityInside`.

## Ketma-ketlik belgisi va tarix hodisasi hujjatning öz tranzaksiyasida (2027-01-02)

- **Nima bor edi.** Ötkazişda avval harakatlar Commit bölardi, keyin alohida tranzaksiyalarda ketma-ketlik belgisi (`sequence_from`) va tarix
  hodisasi yozilardi. Ikkinçi qadam yiqilsa (aloqa uzilişi, disk, jarayonning töxtaşi), jurnalda bitta ogohlantiriş qolardi: orqa sanali hujjat
  FIFO tartibini buzgan, lekin oyni yopişda tekşiruv buni körmaydi; kim ötkazgani ham nomaʼlum.
- **Yeçim.** Belgi sozlama qulfi bilan Commit orasida yoziladi (`storage.LockSettings`), hodisa esa hujjat qatoridan keyin (`storage.LogAction`),
  ikkalasi şu tranzaksiyaning özida. Yozilmasa amal ham bekor bölib, xato foydalanuvçiga çiqadi.
- **Qulf.** Hamma ötkaziş sozlama qulfini umumiy oladi, belgi özgaradigani esa töliq (exclusive) - aks holda parallel ikki hujjat bir-birining
  belgisini öçirib yuborardi. Qiymat orada surilib qolsa, tranzaksiya töliq qulf bilan qayta boşlanadi; kutib öqiş örniga qayta boşlaş -
  qulfni kuçaytiriş ikki tomonda qotişga olib keladi (AGENTS 86). Belgi özgarmasa qöşimça qulf yöq, parallel sotuvlar avvalgidek.
- **Hodisa kimga tegişli.** Yozuvçi kod (hujjat, ötkaziş) amalni biladi, foydalanuvçini va sababini çaqiruvçi beradi (`storage.WithEvent`).
  Şuning uçun hodisa bosqiçning amaldagi ötişidan, hududi esa yozilgan qatordan olinadi; HTTP javobini qayta öqiş kerak emas.
- **Obyekt qatoriga tegmaydigan hodisalar** (kelişuv, fayl, taşqi tizim javobi) avvalgidek amaldan keyin yoziladi.
- Farqi: ötkaziş hodisasining izohida endi doim hujjat davri turadi; özgariş bölmagan belgilaş hodisa yozmaydi.

## Versiya maʼlumoti siqib saqlanadi (2027-01-02)

Savol (loyiha qarori söraldi): `history: true` obyektining har saqlanişi töliq nusxa yozadi, 1,09 GB Savdo bazasida
`sys_object_versions` faylning 22 foizi edi. Variantlar: siqiş, faqat özgargan qismini yoziş, saqlaş muddati qöyib eskisini öçiriş.

Qaror: SIQIŞ. Maʼlumot yöqolmaydi, tarix töliq qoladi, heç narsa öçirilmaydi, saqlaş muddati yöq.

- Faqat SQLite: PostgreSQL uzun matnni özi siqadi (TOAST). Har yozuv alohida deflate oqimi, oldida `1` bayti; JSON `{` bilan
  boşlangani uçun ikki şakl adaşmaydi. Siqilgani kiçik bölmasa matn qoladi (`storage/sqlite/versiondata.go`).
- Oldingi versiyaga nisbatan farq (delta) yozilmadi: bitta yozuv buzilsa, undan keyingi hammasi öqilmay qolardi.
- Eski yozuvlar qayta yozilmaydi va avvalgidek öqiladi. Saqlaş formati baribir 5 ga oşdi: eski dastur siqilgan yozuvni buzuq deb
  körsatardi, endi u yangi bazani oçmaydi (format qoidasi, AGENTS 18).
- Oxirgi versiya oçilmasa, hujjatni saqlaş töxtamaydi - yangi versiya yoziladi.

## Windows xizmati öz hisobida işlaydi (2027-01-02)

Xizmat LocalSystem hisobida örnatilardi, `.exe` esa odatda oddiy papkada turadi: uni almaştira olgan har bir foydalanuvçi SYSTEM huquqini
olardi. Parol xeşlari fayli (`<baza>.auth.json`) ham papka ruxsatlari bilan turardi: Windows'da 0o600 heç narsani yopmaydi.

Qaror: yangi örnatişda xizmat virtual hisobda (`NT SERVICE\<nom>`) işlaydi. Parol yöq, Windows uni xizmat bilan birga yaratadi va yöqotadi.

- Yoziş huquqi faqat dastur, SQLite baza, `-schema` va `-overlay` papkalarida (içidagi fayllarga ötadi). Umumiy papka (disk ildizi, Windows,
  Program Files ildizi, iş stoli, yuklanmalar) rad etiladi: uni oçiş begona fayllarni ham oçardi.
- Foydalanuvçilar va SSO fayllari, ularning zaxira nusxalari faqat tizim, administratorlar va xizmatga oçiq; fayl almaştirilganda
  ruxsati saqlanadi (`internal/secfile`). Zaxirani boşqa joyga nusxalaş uçun administrator huquqi kerak.
- Xizmat öçirilsa ruxsatlar avvalgi holiga qaytadi va dastur oddiy foydalanuvçida yana işlaydi.
- Tarmoqdagi zaxira papkasiga ruxsat qölda beriladi: u yerga xizmat kompyuter hisobi bilan kiradi.
- Avval örnatilgan xizmatlar özgarmaydi; eski tartib kerak bölsa `service install -account system`.
- **Stol dasturida (xizmatsiz) fayl papka ruxsatlari bilan qoladi.** Uni faqat yaratgan hisobga yopsak, şu kompyuterga boşqa hisob bilan
  kirgan kassir bazani oça olmasdi. Kompyuterda begona hisoblar bölsa - papkaga ruxsatni çeklaş yoki xizmat qilib örnatiş kerak.

## PostgreSQL paroli buyruq satrida körinmaydi (2027-01-02)

Jarayon va xizmatning buyruq satrini şu kompyuterdagi har bir foydalanuvçi köradi. Launcher, `service install` va zaxira (`pg_dump`) esa
ulaniş satrini paroli bilan şu yerga yozardi.

- `-db` va `-transfer-to`: `@fayl` - satr fayldan, `env:NOM` - muhit özgaruvçisidan. Töğridan-töğri yozilgan satr ham işlaydi.
- Launcher parolni muhit özgaruvçisida beradi (`IRMOQ_DB_DSN`), `pg_dump` ga esa `PGPASSWORD` da.
- `service install` ulaniş satrini dastur yonidagi `<nom>-service.dsn` ga köçiradi: fayl faqat tizim, administratorlar va xizmatga
  oçiq. Parol özgarsa, şu faylni tahrirlaş yetarli, xizmatni qayta örnatiş kerak emas. Xizmat öçirilsa fayl ham öçadi.
- Avval örnatilgan xizmatlar özgarmaydi: parolni yaşiriş uçun xizmatni öçirib, qayta örnating.

## Proksi ortida kiriş çeklovi (2027-01-02)

5 ta xato paroldan keyin manzil bir daqiqa bloklanadi. Tunnel yoki proksi ortida esa hamma `127.0.0.1` dan keladi: begona odam 5 ta
xato bilan butun ofisni taşqarida qoldirardi. Loyiha qarori - ikkala yöl ham:

- **Işonçli proksi** (`-trusted-proxy`, `IRMOQ_TRUSTED_PROXY`). Mijoz manzili X-Forwarded-For ning oxiridan, işonçli bölmagan birinçi
  yozuvdan olinadi: boşidagilarni mijozning özi yozib yubora oladi. Hammaga işoniş (`0.0.0.0/0`) rad etiladi. Standart qiymat yöq:
  sarlavhaga sözsiz işonilsa, lokal tarmoqdagi odam har safar yangi manzil yozib çeklovdan qutulardi.
- **Bayroq bölmasa** `127.0.0.1` dan kelgan urinişlar hisob böyiça sanaladi. Hisob nomi 1024 guruhdan biriga aylantiriladi: soxta nomlar
  xotirani töldirmaydi, bloklaniş esa bunday hisob borligini bildirmaydi. Bir vaqtda 5 tadan ortiq parol tekşirilmaydi.
- Bayroqsiz holatda hujumçi bitta hisobni nomi böyiça töxtatib turişi va köp hisobga bittadan parol sinaşi mumkin. Internetga oçilgan
  baza uçun bayroqni yozing va ikki bosqiçli kirişni yoqing.
- Foydalanuvçi yaratilmagan bazaga proksi orqali kiriş avvalgidek rad etiladi (`lanGuard`): bayroq bunga taʼsir qilmaydi.

## SSO kirişi uni boşlagan brauzerga bog'langan (2027-01-02)

Sessiya tokeni manzilda (`#oidc_token=...`) qaytardi va sahifa uni sözsiz qabul qilardi: begona odam öz tokeni bilan havola yuborsa, oçgan
kişi sezdirmay uning hisobiga ötib qolardi va yozganlari öşa hisobga tuşardi. Boşlangan, lekin tugallanmagan kiriş havolasi bilan ham şunday.

- Kiriş boşlanganda brauzerga faqat SSO yöllariga yuboriladigan, skriptga körinmaydigan cookie beriladi; IdP'dan qaytiş şu cookie bilan
  kelişi şart. Token manzilga yozilmaydi: sahifa uni `POST /api/v1/auth/oidc/session` bilan bir marta oladi.
- Sahifa boşqa nom bilan oçilgan bölsa (`localhost`, IdP esa domenga qaytaradi), kiriş avval `redirect_url` dagi manzilga ötadi: cookie
  öşa yerda kerak. Proksi `Host` ni almaştirsa aylanib qolmasligi uçun bu bir marta qilinadi.
- Sahifa xotirasidagi belgi (sessionStorage) tanlanmadi: IdP portalidagi tugma kirişni töğridan-töğri boşlaydi, sahifa bundan bexabar.

## Rasm yuklaş huquqi va işlatilmagan rasmlar (2027-01-02)

Faqat öqiydigan foydalanuvçi ham rasm yuklay olardi, yuklangani esa heç qaçon öçmasdi: sinovda 6 ta fayl bazaga 31,8 MB qöşdi.

- Yuklaş uçun rasmni qöyadigan joy kerak: rasm maydoni bor obyektni yoziş huquqi (maydon yaşirin bölmasin) yoki rasm parametrli işlov.
- **Dastur rasmni özi öçirmaydi.** Tahlil "24 soatdan keyin avtomatik öçiriş" ni taklif qilgan edi. Rasm idʼsi maydon qiymatida turadi,
  havola (FK) yöq: qidiruvdagi bitta xato mijoz rasmlarini sezdirmay yöq qilardi. Şuning uçun administrator sonini va hajmini körib,
  tugmani özi bosadi («Belgilanganlarni öçiriş» sahifasi).
- Qidiruv sxemadagi rasm maydonlariga emas, bazaning hamma jadvaliga qaraydi: sxemadan olib taşlangan maydon, tarix versiyasi, almaşuv
  navbati ham hisobga olinadi. Bitta jadval öqilmasa, heç narsa öçirilmaydi. 500 000 qatorli jadval SQLite'da 1 soniyada öqiladi.
- Qolgan xavf: bir kundan ortiq oçiq turgan forma aynan qidiruv paytida saqlansa, rasmi öçişi mumkin.

## Skript xabarlari foydalanuvçi tilida (2027-01-02)

Savdo va boşqa konfiguratsiyalarda `reject` matni faqat özbek lotinida edi: rus interfeysida eng köp uçraydigan xatolar tuşunarsiz çiqardi.
Loyiha qarori: `reject`, `user_message` va `ask` matn örniga `{til: matn}` jadvalini ham oladi, Savdo matnlari 4 tilga tarjima qilinadi.
Oddiy matnli eski konfiguratsiyalar özgarmaydi.

- **Til sörov bilan keladi** (`Accept-Language`, interfeys uni öz tiliga qöyadi), server bitta matnni tanlaydi (`api/reqlang.go`,
  `businesslogic/msglang.go`). Hamma tildagi matnni brauzerga yuboriş tanlanmadi: xabarlar sarlavhada ketadi va u 64 KB bilan çeklangan,
  REST mijoz ham bitta tayyor matn kutadi.
- Kerakli til jadvalda bölmasa: şu tilning boşqa yozuvi, dastur tili (`-lang`), alifbo böyiça birinçisi. Fon işida dastur tili, botda
  çat tili işlatiladi.
- `RejectError` jadvalni saqlab qoladi: xatoni boşqa kişi (masalan administrator) körsa, uning tilida çiqadi.
- `irmoq check` nomlari bir neça tilda, xabari esa bitta tilda bölgan konfiguratsiyaga maslahat beradi (xato emas). `packages/kassa`,
  `configs/korxona` va boşqa namunalar hali tarjima qilinmagan.

## Interfeys fayllari siqilgan va ETag bilan (2027-01-02)

Savdo sahifasi birinçi oçilişda 1,17 MB fayl yuklardi (`app.js` 879 KB) va har yangilaşda hammasini qaytadan: `no-cache` bor, ETag yöq
edi, brauzer "özgardimi" deb söray olmasdi. Endi har fayl bir marta siqiladi (gzip) va mazmunidan ETag oladi: birinçi oçiliş 333 KB,
keyingilari 304 - fayl matnisiz (`api/assets.go`). Tarjima katalogi ham şunday; sxema paketi Konfiguratorda özgarsa ETag ham özgaradi.

- **`no-cache` qoldi**: brauzer har safar söraydi. Muddatli keş (`max-age`) dastur yangilangandan keyin eski skript bilan yangi serverni
  uçraştirardi.
- **API javoblari siqilmaydi.** Ular kiçik, sahifalangan, huquqqa qarab har kimda boşqa. Jonli xabarlar oqimi (`/api/v1/events`) heç qaçon
  siqilmaydi: xabar siqiş buferida kutib qolardi.

## Hujjat indekslari: sana va jadval qismi maydoni (2027-01-02)

Xaridor yoki tovar böyiça ajratilgan röyxat bazadagi hamma hujjatni öqirdi. 57 000 sotuvda ölçandi (SQLite): xaridor böyiça röyxat 18,5 ms,
uning sanagiçlari 45 ms; `indexes: [{fields: [customer, date]}]` bilan 2,1 va 1,1 ms. Tovar böyiça qatorlar: 18 ms örniga 0,1 ms.

- **Havola ustunlariga indeks özi qöyilmaydi.** Har indeks yozişni sekinlaştiradi va bazani kattalaştiradi (57 000 sotuvda 4,4 MB, 171 000
  qatorda 7,7 MB), hujjatda esa 5-10 ta havola bor. Muallif qaysi maydon böyiça ajratilişini biladi, şuning uçun indeks sxemada yoziladi.
- `indexes:` hujjatda tizim maydoni `date` ni ham qabul qiladi: `[customer, date]` bilan ajratilgan röyxat saralaşsiz çiqadi.
- Jadval qismi maydoni `rows.item` körinişida yoziladi. Bitta indeksda bitta jadval; unique yöq (bitta hujjatda tovar ikki qatorda turişi mumkin).
- Savdo: sotuv, buyurtma, qaytariş, kirim va tölovlarda kontragent + sana, kirimda `rows.item` (oxirgi kirim narxi). Sotuv qatorlarida tovar
  indeksi yöq: Savdo skriptlari u yerdan tovar böyiça qidirmaydi.

## SQLite: hujjatlar röyxati va `likely()` (2027-01-02)

Röyxat (`deleted = ?`, sana böyiça kamayiş, 50 qator) sana indeksi bölsa ham butun jadvalni öqib saralardi: SQLite `?` qiymatini bilmaydi
va tenglik şarti oz qator qoldiradi deb hisoblaydi. 57 000 sotuvda 128 ms, har oçilişda. Endi bool şart matnga 0/1 bölib yoziladi, köp
qatorda bajariladigan ikkitasi (`deleted = 0`, `posted = 1`) esa `likely()` içiga olinadi - 2 ms (`storage/sqlite/sqlite.go` buildWhere).

- `ANALYZE` / `PRAGMA optimize` tanlanmadi: statistika boşqa sörovlarning rejasini ham özgartiradi, natija bazadagi maʼlumotga va
  buyruq qaçon yurganiga bog'liq bölib qoladi.
- Kam uçraydigan qiymat (`deleted = 1`, `posted = 0`) `likely()` siz qoldi: u yerda indeks böylab yuriş butun jadvalni öqişdan sekinroq.
- PostgreSQL statistikani özi yig'adi, u yerda özgariş yöq.

## Go fayllari hamma nusxada LF (2027-01-02)

- **Nega.** `core.autocrlf=true` bölgan Windows nusxasida hamma Go fayli CRLF edi: `gofmt -l .` 1396 faylni körsatar, `gofmt -w .` esa butun
  daraxtni qayta yozardi. AGENTS.md shu buyruqni "heç narsa çiqmasligi kerak" deb beradi, agent esa çiqişga işonadi.
- **Yeçim.** `.gitattributes` da `*.go text eol=lf` (avval faqat qobiq skriptlari edi). Bazadagi matn özgarmaydi, commit'da farq yöq.
- **Eski nusxalar.** Papkadagi fayllar keyingi marta almaştirilganda LF böladi. Darhol kerak bölsa: `git ls-files '*.go' | xargs sed -i 's/\r$//'`,
  keyin `git add -u -- '*.go'` (farq çiqmaydi). YAML, Markdown va UI fayllari avvalgidek har kimning öz sozlamasi bilan.
- Test: `internal/devtools` `TestGitAttributes_GoFilesStayLF`.

## Özini öz içiga olgan qiymat: xato işlatilganda çiqadi (2027-01-02)

- **Savol (O149).** `a.x = a` dan keyin `string(a)`, `copy(a)`, `json.encode(a)` Go stekini töldiradi. Buni `recover` ushlamaydi: dastur
  yopiladi, serverda hamma foydalanuvçi uziladi. Xato qaçon çiqsin: aylana yasalganda yoki u işlatilganda?
- **Qaror: işlatilganda.** Daraxtda ota havolasi (`bola.parent = ota`) - odatiy uslub: uni yasaş, öqiş va `find_rows`, `sort_by`,
  `index_by`, `calc_formula`, `value_table` ga beriş bugun işlaydi va işlayveradi. Faqat ilgari dastur yopiladigan joyda qatorli xato çiqadi.
- **Qanday.** `guarded` (`businesslogic/selfref.go`) skriptga beriladigan har Go funksiyasini örab, argumentlarini oldindan tekşiradi.
  Skript nomlari `(*script).Add` orqali qöşiladi, şuning uçun yangi funksiya özi himoyalanadi. `string`, `copy`, `format` va
  `"matn" + x` matnda almaştiriladi (`rewriteSafe`).
- **Yopilmagan ikki joy.** `s + a` (çap tomon matn ekani yozuvdan körinmasa) va xarita kaliti `m[a]`. Buning uçun har qöşiş va har indeksni
  örab çiqiş kerak: 100 ming amalda indeks 11 -> 30 ms, kasr qöşiş 48 -> 89 ms, butun son qöşiş 15 -> 25 ms. Bahosi: şu ikki yozuvda
  aylana qiymat hali ham dasturni yopadi.
- Test: `TestScript_SelfReference*`, `TestRun_SelfReference`, `TestDebug_CyclicError`.

## Telefon roboti platforma içida (O148, 2027-01-02)

Loyiha qarori: bosqiçlar kutilmasdan ketma-ket bajariladi. Rejadagi ikki şart (namuna haqiqiy raqamda 1-2 hafta işlaşi va O124) bajarilmagan
edi: haqiqiy operator bilan sinov hali oldinda.

- **Yangi `kind:` emas, `app.yaml` bölimi** (`phone_lines:`), `telegram_bots` kabi: liniya - obyekt emas, sozlama. Robotning gapi, qoidasi va
  yozadigan hujjati Tengo'da, Go tovar va buyurtma nimaligini bilmaydi.
- **Rozilik körsatmada emas, kodda.** Namunada "avval narxni ayt, keyin söra" degan gap faqat SI körsatmasida edi, model esa uni ötkazib yuborişi
  mumkin. Endi yozadigan asbob uç holat ketma-ketligisiz bajarilmaydi: taklif hisoblandi, ovozi mijozga töliq yetib bordi, mijoz keyin gapirdi.
  Ovoz yetgani jönatilgan paketlar böyiça hisoblanadi, mijoz gapni bölsa taklif eşitilmagan deb qoladi.
- **Rozilikning özini platforma "ha" sözi böyiça tekşirmaydi.** Til köp, javob erkin. Örniga mijozning gapi `call.answer` da skriptga beriladi,
  qoralama izohiga tuşadi va xodim köradi. Şuning uçun hujjat faqat qoralama, `post: true` rad etiladi.
- **Skript yopiq rejimda.** Odatda Tengo işonçli kod va rol çeklovini `query.privileged` bilan çetlab öta oladi (AGENTS 31). Bu yerda asbobni
  notaniş odamning gapi boşqaradi, şuning uçun imtiyozli sörov ham rol bilan işlaydi, rol öqiy olmaydigan jadval esa jim böş emas, xato beradi.
- **SI bazadagi id ni körmaydi** (`call.ref`, 101 dan): uzun id ovozli modelda buziladi, boşqa suhbatdagi id ni esa taxmin qilib bölmasin.
  Nega 101 dan: "2 ta" va "2-tovar" adaşmasin.
- **Raqam kimligini isbotlamaydi.** Uni qönğiroq qilgan tomon soxtalaştira oladi. Skript `call.phone_trust` ni oladi, lekin "ishonçli" degan qiymat yöq:
  faqat `network` (operator berdi) va `none`.
- **Çeklovlar bazadagi jurnaldan hisoblanadi**, xotiradan emas: dastur qayta oçilsa nolga tuşmaydi.
- **Sirlar şifrlandi, kalit bazadan taşqarida** (`internal/vault`). Baza nusxasi köp joyga boradi: zaxira, flesh, yordam uçun yuborilgan fayl.
  SIP paroli oğirlansa, birov mijoz hisobidan qönğiroq qiladi. Kalit yöqolsa sir tiklanmaydi, qayta kiritiladi. Telegram, pochta va SI kalitlari hali
  oçiq matnda turadi: ularni köçiriş alohida band.
- **Baza nusxasi mijozga javob bermaydi** (`BasePlace`): oçilgan nusxa operatorga ulansa, mijoz eski narxni eşitadi va buyurtma keraksiz bazaga
  tuşadi. Joyi özgargan bazada liniya administrator qayta yoqmagunça jim turadi.
- **Liniya ijarasi bazada** (`irmoq_phone_lease`): bitta PostgreSQL bazaga ikki server ulansa, telefonni bittasi yuritadi, u yiqilsa ikkinçisi oladi.
  Muddat baza soati bilan ölçanadi: serverlarning soati farq qilsa, ikkalasi ham özini ega deb hisoblardi. Ijarasini yangilay olmagan server
  muddat (bir daqiqa) tugaşi bilan liniyani yopadi, ketayotgan suhbat ham tugaydi: baza javob bermasa robot baribir hisob qila olmaydi.
- **COMMIT javobi yöqolsa, robot taxmin qilmaydi.** Hujjat yozilgan ham, yozilmagan ham bölişi mumkin. «Saqlandi» desa buyurtma yöqoladi, «saqlanmadi»
  desa mijoz ikkinçi marta buyuradi. Şuning uçun robot «sotuvçi tekşirib, qayta qönğiroq qiladi» deydi, şu suhbatda boşqa yozmaydi, xodimga xabar
  ketadi. COMMIT dan oldingi xato esa aniq: hujjat yöq, qayta urinsa böladi.
- **Robot «qayta qönğiroq qilamiz» degan bölsa, xodim biladi.** Asbob javob bermay, buyurtma yozilmay tugagan suhbatda ham xabar ketadi: vaʼda
  faqat mijozning qulog'ida qolmasin.
- **Gaplaşa olmasa göşak kötarilmaydi.** Avval SI ulanadi va skript ruxsat beradi, keyin javob beriladi. SI ulanmasa yoki çeklov tugasa
  operatorga "hozir imkoni yöq" (480) ketadi: yönaltiriş yoqilgan bölsa mijoz sotuvçiga tuşadi. Jim suhbatdan köra şu yaxşi.
- **Taşqi kutubxona olinmadi.** SIP, RTP va WebSocket ning kerakli qismi ~1800 qator; tayyor kutubxonalar server, TLS va kodeklar bilan birga keladi.
  TLS va SRTP yöq: operator talab qilsa yangi qaror kerak.
- **Mikrofon bilan sinov öşa yoldan ötadi** (`phoneTalk`), faqat ovoz SIP'dan emas, brauzerdan keladi: sinovda işlagan robot telefonda boşqaça
  gapirmaydi. Şuning uçun sinov buyurtmasi ham haqiqiy qoralama, belgisi bilan.
- **Mijoz raqami: avval operator tasdiqlagani** (`P-Asserted-Identity`, `Remote-Party-ID`), keyin `From`: uni qönğiroq qilgan odam özi yozadi.
  Savdo raqamni davlat kodi bilan soliştiradi, oxirgi 9 xona bilan emas.
- **Yozişning muddati bor (15 s).** Odatda yoziş boşlangaç sörov uzilsa ham oxirigaça boradi, telefonda esa baza qulfini çeksiz kutiş liniyani
  yopib qöyardi. SI 7 soniyadan keyin kutmaydi, natija unga alohida matn bilan boradi: bilmasa, saqlangan buyurtmaga yana rozilik olardi.
- **PostgreSQL klasterining tirik nusxasi aniqlanmaydi.** Server manzilini `BasePlace` ga qöşiş mumkin edi, lekin bitta bazaga ikki server
  har xil manzildan ulanadi va zaxira server asosiysining örniga ötganda robot jim qolardi. Istisno `docs/phone.md` da yozilgan.
- **Ikki serverda bir vaqtda saqlangan sozlama: oxirgisi qoladi.** Bir necha millisekundlik tuynuk uçun sozlamaga versiya ustuni qöşilmadi.
- **Sinalmagan:** haqiqiy operator. SIP qismi soxta operatorda (`internal/sip/trunk_test.go`), ovozli SI soxta serverda tekşirilgan.

## Zaxiradan tiklangan baza va almaşuv (O128, 2027-01-01)

Tiklangan baza ikki narsani unutadi: nusxadan keyin olganini (narigi baza tasdiqlangan deb biladi) va öz jurnalining keyingi raqamlarini.

- **Sezişi xabarning özidan** (`exPeer.After`): narigi baza «sen şunça olgansan» deydi, biz esa kamroq olganmiz. Fayl qölda almaştirilsa yoki PostgreSQL
  tiklansa ham işlaydi. `-restore` qöşimça belgi qöyadi: raqamlar aynan teng kelgan hol xabardan bilinmaydi.
- **Raqam davr bilan birga maʼno beradi** (`Log`). Davrsiz narigi baza qabul raqamini pasaytirsa, tiklaşdan oldin faylda qolgan xabarlar yana ötib ketardi.
- **Avval oladi, keyin yuboradi.** Teskarisi markazning yangi mazmunini nusxadagi eskisi bilan bosardi: narigi baza öz tahririni tasdiqlangan deb
  biladi va uçraşuv sezmasdi. Ikkala baza tiklangan bölsa markaz, markazsiz - kodi kiçigi birinçi yuboradi.
- **Birinçi yuborgan haq degani emas** (2027-01-02, `exNode.compare`). Nusxalar har xil vaqtniki: eskiroq baza birinçi yuborsa, yagona qolgan yangi
  mazmunni jim almaştirardi. Kim eskiroqligini jurnal raqamlari aytadi (`Drift`): soat bazalarda har xil, jurnal yozuvlari esa tasdiqlangaç öçirilgan.
  Bitta baza tiklanganda bu solişturuv işlatilmaydi: qoldirilgan mazmun narigi bazaga qayta ketmaydi, `-restore` siz nusxada bazalar ajralib qolardi.
- **Töliq xabar, oraliq emas:** narigi bazaning jurnali tasdiqlangan qismni allaqaçon öçirgan.
- **Tiklangandan keyingi mahalliy tahrir** narigi bazaniki bilan uçraşsa odatdagi qoida işlaydi va yozuvi qoladi. Narigi baza yozuvni nusxadan keyin
  özgartirganini bilib bölmaydi, şuning uçun uçraşuv ortiqça yozilişi mumkin - jim yöqotişdan yaxşi.
- **Band raqam:** qaytgan hujjat öz raqamini saqlaydi (narigi bazada, çop etilgan qoğozda şu), yangisiga keyingi böş raqam beriladi. Rad etiş almaşuvni butunlay
  töxtatardi, foydalanuvçi esa raqamni qölda özgartira olmaydi.
- **Eski platforma bilan** tiklangan baza almaşmaydi: u davrni bilmaydi, yangi yozuvlarni olmay turib tasdiqlardi.

## SQLite'dan PostgreSQL'ga köçirişda xizmat jadvallari (O131, 2027-01-01)

- **Almaşuv jurnali raqamlari bilan köçadi**, hisoblagiç ham manbadagi oxirgi raqamdan davom etadi. Muqobili - hamma tugunga töliq xabar: sodda, lekin katta
  bazada 256 MB çegarasiga uriladi va kutilmagan uçraşuvlar beradi.
- **Xizmat jadvallari röyxati bitta joyda** (`transfer/runtime.go`), notanişi haqida ogohlantiriladi. Xato emas: eski versiyadan qolgan jadval mijozni
  köçirişdan töxtatib qöymasin.
- **Bitta umumiy tranzaksiya qilinmadi:** jadvallar va indekslar undan taşqarida yaratiladi. Örniga yiqilganda köçirişdan oldin yöq bölgan öz jadvallari
  öçiriladi, begona jadvalga tegilmaydi.
- **Matndagi notöğri bayt faqat tarixda almaştiriladi** (taşqi tizim javobi, yuborib bölingan xabar): PostgreSQL uni qabul qilmaydi. Hali yuborilmagan
  xabarning tanasida yoki kalitida bölsa köçiriş töxtaydi va id ni aytadi: özgartirilgan tölov jim ketib qolmasin (2027-01-02).

## Zaxira: avval tekşiruv, keyin öçiriş (O144, 2027-01-02)

- **Eski nusxa faqat yangisi tekşiruvdan ötgaç öçadi**, öçirişda birinçi bölib tekşiruvdan ötmaganlari ketadi, hozirgina olingani esa heç qaçon (kompyuter
  soati orqaga surilgan bölişi mumkin). Buzuq nusxa darhol öçirilmaydi: boşqasi bölmasa undan ham nimadir tiklanadi.
- **Uç narsaga joy kerak** (`diskfree.WithRoom`): nusxa, uning yonidagi tiklaş sinovi va bazaning özi yozişda davom etişi (köpi bilan 1 GB). Böş joyni
  bilib bölmasa nusxa olinaveradi.
- **Yaroqsizlik belgisi faylda** (`<nusxa>.bad`), xotirada emas: dastur har kuni qayta yoqiladigan kompyuterda buzuq nusxalar butunini siqib çiqarardi.
- **Foydalanuvçilar fayli nusxa yonida turadi** (`<nusxa>.auth.json`), içida emas: nusxa oddiy SQLite yoki pg_dump fayli bölib qoladi.

## Registr hisoboti yiğindisi bazada (O145, 2027-01-02)

- **Savdo hisobotlari `query:` ga ötkazilmadi**, platforma tuzatildi. `query:` hisoboti qator çeklovi bor foydalanuvçiga oçilmaydi, unda foydalanuvçi
  guruhlaşi, pivot va hisoblanadigan körsatkiçlar (marja) yöq: ötkaziş mavjud imkoniyatlarni olib qöyardi. Mijoz özi yozgan hisobotlar ham tuzalmay qolardi.
- **Sörov tili orqali** (`Register.X` böyiça `SUM ... GROUP BY`), alohida SQL emas: ikkala baza, aniq decimal va davr boşi u yerda bor. Yönaliş
  (`movement_kind`) ham guruhga kiradi, işora avvalgi `signRegisterResources` da qöyiladi.
- **Sig'magan hol eski yölda** (harakatlarni öqib yiğiş, 100 000 çegarasi bilan): aniq vaqt böyiça guruh, qidiruv filtri, boşqa manbalar.
  Otbordagi murakkab şartlar (O127) ham: resursga son şarti guruh yiğindisiga emas, har bir harakatga tegişli; «teng emas», «böş», guruh içi va
  matn qidiruvi esa sörov tiliga köçirilmagan.

## Codex tekşiruvidan keyin tuzatilmagan ikki taklif (2027-01-02)

O128-O131 va O141-O145 böyiça 40 topilmaning 38 tasi tuzatildi. Qolgani ataylab:

- **`http.get` tasdiq kutmaydi (O143).** Baʼzi tizimlarda GET ham maʼlumotni özgartiradi, lekin HTTP uni xavfsiz öqiş deb belgilaydi va narx yoki qoldiqni
  söragan har bir asbob tasdiq kutib qolardi. Kerak bölsa `http_endpoints` ga «bu manzil özgartiradi» belgisi qöşiladi: bu sxema tilini kengaytiriş,
  alohida loyiha qarori.
- **Katta-kiçik harfi har xil yozilgan UUID hisobotda bitta guruh (O145).** Bu xato emas: PostgreSQL'da ham bitta qiymat, jami esa töğri.

## 0.70.0 tekşiruvi: server jamlanma jadvalini özi yaratadi, almaşuvda havola ikkinçi qadamda (2027-01-02)

- **Server tuzilmani özi moslaştirmaydi** degan qoidadan jamlanma istisno (O202): u hosila maʼlumot, harakatlardan istalgan payt qayta quriladi va heç
  narsani yöqotmaydi. Harakatlar jadvalining özi yöq bölsa tegilmaydi - bu boşqa konfiguratsiya belgisi.
- **Almaşuvda aylana xabar içida oçilmaydi** (O205): qaysi havola uzilişini faqat bazadagi yakuniy daraxt biladi (`breakGroupCycles`). Şuning uçun
  ixtiyoriy havola avval böş, hamma element yozilgaç töliq yoziladi. Guruh bölmagan özaro havola (ikki tovar bir-biriga analog) - xato emas, u qoladi.
- **Yaşirin maydonning «asosida kiritiş» skriptiga oçiq berilişi** tekşiruvda yana kamçilik deb körsatildi. Bu O119 qarori, özgartirilmadi.

## Almaşuvda yuboriş va oliş xatolari alohida (2027-01-02)

- **Yuboriş ogohlantirişi oliş xatosi bilan bosilmaydi.** Ogohlantiriş bölsa, oliş qanday yiqilsa ham javob 200: `busy` - faqat yuboriş,
  `receive_error` - faqat oliş (narigi bazadagi band hujjat ham). Ogohlantiriş bölmasa, xato avvalgidek HTTP xatosi bölib qaytadi.
- **«Yetib bormadi» faqat yuboriladigan narsa bölsa aytiladi.** Töla jurnal sahifasi (`More`) buni bildirmaydi: unda faqat narigi bazadan
  kelgan yoki butunlay öçirilgan obyektlar bölişi mumkin, şuning uçun davomi tekşiriladi (`exchangeQueuedAfter`).
- **Tugunda har yönaliş xatosi sababi bilan saqlanadi** (`send_error`, `receive_error`, `errorCause` şaklida): jadval ularni `explainError`
  bilan tarjima qiladi, texnik matn «Batafsil» ostida (AGENTS 63). Aloqa yöqligi va versiya farqi umumiy kod ostida sababini yöqotardi,
  şuning uçun ularga öz kodi berildi: `exchange_unreachable`, `exchange_version`.
- **Qayta işlatilgan raqam tasdiqlanmaydi.** Nusxadan tiklangan baza raqamlarni qaytadan beradi. Uning xabari narigi baza allaqaçon olgan
  raqamda aynan tugasa, javob oddiy «takroriy xabar» ga öxşaydi, aslida esa özgarişlar heç kimga yetmagan. Xabardagi raqamlar
  (O128, `meet`) buni körsatmaydi. Belgisi: xabar ötkazib yuborilgan, biz esa bu raqamlarni ilgari yubormagan edik. Unda `SentUpto` orqaga
  qaytariladi, `meet` bazani tiklangan deb biladi va yangi jurnal davrini oçadi: şu sinxronlaşning özida töliq xabar olinadi, keyin
  özgarişlar ketadi (`exchangeAnswer`). Xabar yölda ekan narigi baza öz xabarini yuborsa, undagi tasdiq ham şu raqamdan oşmaydi
  (`exSending.Before`): javob hal qiladi. Uçraşuv esa xabardagi raqam böyiça aniqlanadi, aks holda oddiy tahrir ham uçraşuv bölib körinardi.
- **Javob bitta tranzaksiyada qayta işlanadi** (belgini oliş, `SentUpto`, davr, tasdiq): orada boşqa server xabar tuzsa `SentUpto` kötarilib,
  narigi bazaning raqami kattaligi bilinmay qolardi.
- **Ogohlantiriş faqat yetkazib bölmaganda.** Tiklangan baza şu sinxronlaşda tuzalsa aytilmaydi. U qoladigan hollar: har urinişda xabarimiz
  eskirsa, tiklangan baza narigi bazadan töliq xabarni ololmasa, yoki narigi baza davrni bilmaydigan eski platformada bölsa.
- **Tugunga yöldagi sinxronlaş xabari bitta (2027-01-02).** Bitta bazadagi ikki server birga yuborsa, narigi baza ikkinçi xabarni
  takroriy deb ötkazib yuborar, biz buni qayta işlatilgan raqamdan ajratolmasdik: filialning öşa paytdagi tahriri uçraşuv bölib
  yöqolardi. Endi xabar belgisi tugunda turadi (`exNode.Sending`), ikkinçi server javobni kutadi, javob va yakunni faqat belgi
  egasi yozadi. Narxi: server xabar yölda ekan öçib qolsa, keyingi sinxronlaş sörov muddati (5,5 daqiqa) ötgunça kutadi.
  Rad etilgan: PostgreSQL seans qulfi - ulanişni butun sinxronlaşga band qiladi, ölik ulanişda esa soatlab uşlanib qoladi.
- **Yuboriş ogohlantirişi özgarişlar yetib borganda öçadi** (`dropDelivered`): yuboriş yiqilgan paytda navbatda turganlarning hammasi
  tasdiqlanişi kerak. Narigi bazaning boşqa xabari ham, undan oldin tuzilgan faylning tasdig'i ham uni öçirmaydi. Raqam emas, jurnal
  qaraladi: PostgreSQL'da bekor bölgan tranzaksiya raqamni olib ketadi va uni heç kim tasdiqlamasdi.
- **Har yönaliş xatosini faqat uni bajarib körgan sinxronlaş almaştiradi.** Yuboriş yiqilsa olişning oldingi xatosi turadi, navbatni
  kutmagan sinxronlaş esa tugunga heç narsa yozmaydi.
- **Çegarasi (0.72.0 da yöqoldi: «Tasdiq qaysi xabardan»):** aynan tenglaşgan raqamni fayl orqali almaşuv va narigi baza özi boşlagan
  sinxronlaş bildirmaydi: u yerda javob kutilmaydi.
  Bunday bazada tiklaş `-restore` bilan qilinsin, u belgini özi qöyadi.
- Test: `api/exchange_sync_warn_test.go`.

## Bitta navbatçi, CI main'dan oldin (2027-01-02)

- **Nima bölgan edi.** 8 sessiya bir vaqtda main'ga yuborardi. CI esa faqat main'ga tuşgandan keyin yurardi: bir kunda ketma-ket 5 ta CI
  yiqildi, oxirgi yaşil CI dan keyin 115 commit yiğildi va 0.71.0 raqami qöyilib, relizi çiqmay qoldi.
- **Loyiha qarori.** main'ga va relizga bitta sessiya (navbatçi) tegadi. Boşqalar öz şoxçasiga commit qilib, xeşini beradi. Taxminan har 5
  commitga bitta reliz, katta imkoniyat alohida relizda.
- **CI main'dan oldin.** `yigma-**` şoxçasi yuborilsa ham CI yuradi. Yaşil bölgan commitning özi main'ga `--ff-only` bilan ötadi, yaʼni main'da
  tekşirilmagan kod turmaydi.
- **Reliz CI siz çiqmaydi.** `release.yml` dagi `ci-yashil` işi teg commitida yaşil CI topmasa, yiğiş ham, kanalga post ham boşlanmaydi.
  Qölda qayta yiğişda (`workflow_dispatch`) ham: relizi borligi yetarli emas, teg boşqa commitga köçirilgan bölişi mumkin. CI dan oldingi
  eski teg uçun odam `ci_siz` ni özi belgilaydi. Navbat kutguncha teg köçsa, eski iş töxtaydi (O223).
- **Tekşirilgan commitning özi yiğiladi.** Keyingi işlar tegni emas, `ci-yashil` bergan commit xeşini oladi, naşrdan oldin teg hali öşa
  commitdami - qayta qaraladi. Teg `refs/tags/` dan olinadi: şu nomli şoxça tekşiruvni aylanib ötolmaydi (Codex 0.71.0, 7-8).
- Rad etilgan: har sessiya PR oçsin. GitHub'ga bu kompyuterdan faqat git orqali kiriladi, PR uçun har gal loyiha egasi kerak bölardi.

## Sirlar kaliti Windows xizmatiga ham ötadi (2027-01-02)

Telefon roboti paroli va SI kalitini oçadigan kalit foydalanuvçining papkasida, DPAPI bilan uning hisobiga boğlangan edi. Xizmat öz hisobida
(`NT SERVICE\<nom>`) işlaydi, şuning uçun xizmatga ötganda robot jimgina töxtardi (O208).

- **Kalit beriladi, sirlar qayta şifrlanmaydi.** `service install` bazani oçmaydi (u PostgreSQL yoki band bölişi mumkin), faqat kalitni
  dastur yonidagi `<nom>-service.key` ga yozadi. `service uninstall` uni foydalanuvçiga qaytaradi: xizmatda kiritilgan sir ham işlaydi.
- **Xizmatning fayli kompyuterga boğlangan** (DPAPI, hisobga emas): uni bitta hisob yozib, boşqasi öqiydi. Şu kompyuterdagi boşqa hisoblardan
  fayl ruxsatlari yopadi, ular kalit yozilişidan oldin qöyiladi. Papka nusxasi boşqa kompyuterda foydasiz. Ruxsat tuşunçasi yöq diskda kalit
  u yerga yozilmaydi, xizmat hisobining öz papkasida turadi.
- **Faylda bir neçta kalit bölişi mumkin.** Ikkala tomonda har xil kalit bölsa, birortasi taşlanmaydi: yangi sir birinçisi bilan şifrlanadi,
  eskisi öz kaliti bilan oçiladi.
- **Oçilmay qolgan kalit özi almaştirilmaydi.** Domen paroli yangi almaşgan yoki tarmoq yöq payt DPAPI vaqtinça rad etişi mumkin. Yangi kalit
  faqat odam sirni qayta kiritganda qöşiladi, eski qator qoladi: Windows paroli qaytsa, eski sirlar yana oçiladi.
- 0.71.0 da faylda bitta kalit kutiladi: fayliga ikkinçi kalit qöşilgandan keyin şu foydalanuvçidagi eski dastur sirlarni oça olmaydi, uni
  yangilaş kerak. Bu faqat yuqoridagi ikki holatda böladi.

## Tasdiq qaysi xabardan (2027-01-02)

Codex 0.71.0 ni tekşirib, tiklangan bazada özgariş yöqoladigan uç holatni topdi (O213). Uçalasi testda qaytarildi, törtinçisi - fayl orqali
almaşuv. 0.70.0 da ular aloqa uzilmasa ham yöqolardi.

- **Ildizi bitta.** «Şu raqamgaça oldim» degan tasdiq raqam bilan solişturilardi. Baza `-restore` siz tiklansa (fayl qölda almaştirilgan),
  raqamlar qayta işlatiladi va eski tasdiq yangi özgarişnikidek körinadi. Yöldagi xabar çegarasi (`exSending.Before`) buni faqat javob
  kelganda va orada boşqa xabar tuzilmaganda ajratardi.
- **Endi tasdiqda raqamni olib kelgan xabarning vaqti ham bor** (`exPeer.ReceivedAt`). U bizning soatimiz, bizning xabarimizdan olingan. Bizda
  har tasdiqlanmagan raqam uçun xabarlarning aniq vaqtlari turadi (`exNode.Sent`): oraliq emas, çunki ikki serverning soati farq qilsa, eski
  vaqt oraliqqa tuşib qolardi. Vaqt mos kelmasa, raqam boşqa jurnalniki: baza yangi
  davr oçadi va odatdagi tiklaş tartibi işlaydi (`foreign`, `meet`).
- **Aloqa uzilişi tiklaş deb olinmaydi.** Javobi yöqolgan xabar qayta yuborilsa, narigi baza birinçisining vaqtini aytadi, u röyxatda bor.
- **Çegarasi.** Röyxatda köpi bilan 200 raqam, har birida 10 ta aniq vaqt (undan eskilari oraliqqa qöşiladi). Undan eskisi va eski platformadagi baza uçun oldingi qoida (faqat raqam) işlaydi.
- **Oçilgan tugunning raqami tasdiq emas (`AckedStart`, O223).** Yangi tugunda `AckedUpto` jurnalning oxiriga qöyiladi, uni heç kim tasdiqlamagan.
  Xabarda bu aytiladi: narigi baza undan "men orqada qolibman" degan xulosa qilmaydi va oldingi töliq xabarni hisobga olmaydi. Ikkinçisi
  bölmasa, markaz töliq xabarni yubormay qöyar va tasdiqlanmagan özgariş yöqolardi (buni sinov körsatdi).
- Rad etilgan: uzilgan xabarning `Before` çegarasini saqlab qoliş. Javobi yöqolgan oddiy xabar ham tiklaş deb olinar, har uzilişda baza
  töliq qayta almaşardi.
- Test: `api/exchange_reused_test.go`.

## SI sörovini qayta uriniş (O214, 2027-01-02)

- **Nima bölgan edi.** Gemini va OpenAI-mos mijoz birinçi 503 yoki uzilgan aloqada töxtar, foydalanuvçi «keyinroq urinib köring» ni körardi. Agent
  tsikli bir necha sörovdan iborat: oxirgisi yiqilsa, oldingi qadamlar (pullik tokenlar bilan) ham yöqolardi. Claude'da SDK özi takrorlaydi.
- **Qaror.** Bitta HTTP sörov darajasida takrorlanadi (`postJSON`), `Client.Run` darajasida emas: aks holda bajarilgan asbob ikkinçi marta çaqirilardi.
- **Server sözi ustun, lekin kör-köröna emas.** Gemini kunlik limit tugaganda ham `retryDelay: 31s` qaytaradi, şuning uçun `quotaId` dagi `PerDay` ham
  qaraladi. OpenAI'da pul tugaşi ham 429, uni `insufficient_quota` va `*_limit_exceeded` kodlari ajratadi. 10 soniyadan uzoq kutiş söralsa kutilmaydi: odam
  oyna oldida sababsiz ötirmasin.
- **30 soniyalik oyna.** Bitta sörovning muddati 3 daqiqa. U tugagandan keyin takrorlansa, kutiş 9 daqiqaga çözilardi.
- **Umumiy muddat yetmasa kutilmaydi:** foydalanuvçi «muddat tugadi» ni emas, asl sababni köradi.
- Rad etilgan: taşqi qayta uriniş kutubxonasi - bitta fayl yetadi, yangi bog'liqlik kerak emas.

## Anthropic SDK qoladi (loyiha qarori, 2027-01-02)

- Ölçandi: `irmoq-gui.exe` 62,2 MB, SDK'siz 39,1 MB (zip 20,4 va 15,8 MB). Telefon roboti (O148) esa atigi 0,62 MB qöşgan.
- **Qaror: SDK almaştirilmaydi.** Ilgari «hajm muhim bölsa stdlib HTTP'ga ötkaziş mumkin» deb yozilgan edi (B33), endi bu hajm sababli qayta taklif
  qilinmaydi. Foydasi: işlab turgan kodga tegilmaydi, qayta uriniş va API özgarişlari SDK yangilanişi bilan keladi.
- Solişturiş uçun: OneBase'da SDK yöq, Claude oddiy HTTP bilan (`internal/llm/anthropic.go`).

## `query:` hisobotida manba huquqi (O240, loyiha qarori 2027-01-02)

- **Nima bölgan edi.** Bir xil maʼlumotni `source:` bilan yozilgan hisobot böş qaytarar, `query:` bilan yozilgani esa töliq körsatardi: ikkinçisida faqat
  `reports: run` va qator çeklovi qaralardi.
- **Qaror.** Har manbaga `read` şart, administrator alohida ruxsat beradigan istisno yöq. Hisobot muallifi manbani bilib yozgan, lekin rolni boşqa odam
  sozlaydi: huquqlar röyxatida «ombor yopiq» deb turgan narsa hisobot orqali oçilib qolmasin.
- **Yaşirin JOIN ham manba.** `s.item.title` uçun Items ga huquq kerak: nom öşa maʼlumotnomadan öqiladi. Havolaning özi (`s.item`) uçun kerak emas.
- **Dataset - bitta manba.** Uning öz huquqi bor (`datasets: read`) va BI'da içidagi jadvallar söralmaydi, hisobotda ham şunday.
- **Jim yöqolmasin.** Hisobot menyudan sababsiz yöqolsa, sozlovçi xatoni topolmaydi: `irmoq check` va Konfigurator ogohlantiradi
  (`Role.R: A hisoboti körinmaydi, manbasiga ... Register.Stock`), rad etilgan sörovning sababi xatolar jurnalida. Foydalanuvçining öziga manba nomi aytilmaydi.
- Rad etilgan: hisobotda «işonçli» belgisi (`query.privileged` ga öxşaş): loyiha egasi istisno kerak emas dedi.

## Özgartiradigan `GET`: `changes_data` (O241, loyiha qarori 2027-01-02)

- **Nega belgi, umumiy qoida emas.** Hamma `GET` tasdiq kutsa, narx yoki kurs söragan asbob ham töxtab qolardi. Qaysi manzil xavfli ekanini faqat
  konfiguratsiya muallifi biladi.
- **Belgi manzilning nomida, yölda emas.** Bir xizmatda öqiş ham, özgartiriş ham bölsa, ikki nom eʼlon qilinadi (`bank` va `bank_pay`), manzil bir xil
  bölişi mumkin. Yöl böyiça naqş (`/pay*`) xizmat yölini özgartirsa jim işlamay qolardi.
- **Faqat SI asbobi çeklanadi.** Odam işga tuşirgan işlov, reglament işi va Telegram işlovçisi avvalgidek yuboradi: ular amalni özi tanlagan.
- **Dataset rad etiladi** (sxema xatosi): u jadval böyiça özi qayta öqiydi, har yangilaniş taşqi tizimni özgartirardi.
- **Tasdiqda sörov qatori ham körinadi va solişturiladi.** Boşqa manzillarda u yaşirin (O143: kalit bölişi mumkin), bu yerda esa maʼlumotning özi şunda:
  usiz foydalanuvçi summani körmay tasdiqlardi, tasdiqdan keyin özgargani ham bilinmasdi. Kalit manzil sozlamasida turadi, yölga yozilmaydi. Yölda har safar
  özgaradigan qiymat (vaqt, tasodifiy raqam) bölsa, tasdiqlangan sörov ham rad etiladi: bunday qiymat sarlavhada yuboriladi.
- Çegarasi: `http.get` / `http.post` töğridan-töğri manzil bilan çaqiriladi, unga belgi qöyib bölmaydi. Bunday xizmat uçun nomli manzil işlatiladi.

## Parolsiz Launcher faqat öz kompyuteridan (O218, 2027-01-02)

- `-addr 0.0.0.0` bilan oçilgan, parol qöyilmagan Launcher tarmoqdagi hammaga töliq boşqaruv berardi. Asosiy serverda bu B68 da yopilgan edi (`lanGuard`).
- **Qaror.** Qoida bitta joyda: `webguard.SameComputer` (loopback manzil, proksi sarlavhasi yöq, Host şu kompyuterniki). `api` dagi nusxa şu yerga köçirildi.
- **Tekşiruv parol faylini öqigan joyning özida** (`withAuth`, `handleLogin`, `setupOpen`), umumiy `guard` da emas: aks holda fayl ikki marta öqilib, orasida
  özgarişi mumkin edi.
- **Sahifaning özi tarmoqdan ham oçiladi**: unda sir yöq, nima qiliş kerakligini aynan u aytadi.
- Öz kompyuteridan LAN manzili yoki kompyuter nomi bilan kirilsa ham rad etiladi: sörov tunneldan kelganidan farq qilmaydi. Parol qöyilgunça `127.0.0.1` kerak.

## Bazalarni kod bilan ulaş va avtomatik sinxronlaş (O244, 2027-01-02)

- **Nima bölgan edi.** Ikkinçi kompyuterni serverga ulaş uçun ikkala bazada tugun kodi, manzil, login va parol qölda yozilardi, sinxronlaş esa faqat tugma bilan edi.
  Dasturçi bölmagan odam buni qila olmasdi, parol ham bazada oçiq yotardi.
- **Qaror.** Server bir martalik kod beradi (`exCode`: manzil, reja, kod raqami, siri), ikkinçi kompyuter uni almaştirib öz kalitini oladi. Kalitni kompyuterning
  özi yasaydi, serverga faqat xeşi boradi: javob yölda yöqolsa, şu xeş bilan qayta sörov yana «ha» oladi, boşqa xeş bilan yöq.
- **Kalit foydalanuvçi emas.** U faqat öz tugunining `export` va `import` marşrutiga kiradi (`withNodeKey`), boşqa hamma joyda 401. Eski tugunlar (login va parol bilan) avvalgidek işlaydi.
- **Kod bergan baza markaz böladi,** unga bir neçta kompyuter ulanadi. Markazga ulangan bazaning özi kod bermaydi: zanjir bölib ketardi.
- **Versiya oldin tekşiriladi,** kod sarflanmaydi: dastur yangilangaç şu kodning özi işlaydi.
- **«Yangi kompyuter» nimani öçiradi.** Faqat dastur özi bilan olib kelgan, keyin özgarmagan va rejadan taşqaridan havola qilinmagan maʼlumotnoma yozuvlarini
  (`starterRecords`), savatdagi öçiriş tartibi bilan. Bitta hujjat yoki odam yozgan bitta yozuv bölsa, heç narsa öçmaydi (`exchange_not_new`). Kod şundan keyin yuboriladi.
- **Belgi migratsiyaning özida qöyiladi** (`starter/<Maʼlumotnoma>/<id>`, `migrate.ensure_catalog`), tarixdan taxmin qilinmaydi. Avval «hodisasi yöq» yozuv boşlanğiç deb
  olinardi, lekin Excel, işlov, HTTP xizmat va taşqi tizim kiritgan maʼlumotnomada ham hodisa yöq: yuklangan tovarlar röyxati söramasdan öçib ketardi. Id turi (UUIDv7) ham
  farqlamaydi: migratsiya ham, Excel ham bir xilini beradi. Belgisi yöq yozuvda xavfsiz tomon tanlanadi: heç narsa öçmaydi.
- **Boşlanğiç yozuvga havola qilgan konstanta** ulanişga xalaqit bermaydi (O245): server uni kod javobida beradi (`constants`, faqat rejadagi maʼlumotnomalarga havolalar),
  yangi kompyuter öz qiymatini yozuv bilan birga böşatadi va serverdagisini yozuv kelgandan keyin qöyadi. Oldin qöyib bölmaydi: konstanta ustunida taşqi kalit bor. Kutilayotgani
  tugunda turadi (`exNode.Constants`). Boşqa konstantalar kompyuterniki bölib qoladi: ikkinçi dökonning ombori va kassasi boşqa. Nomi böyiça moslaş rad etildi: nom ikki xil
  bölişi mumkin.
- **Jadval tugunda turadi** (`exNode.Auto`), rejalaştirilgan işda emas: uni foydalanuvçi özi özgartiradi, sxema tegilmaydi. Bitta bazada ikki server işlasa, sinxronlaşni
  `SyncTry` belgisi bittasiga beradi. Boşqa markaziy rele server kerak emas: server ofis yoki uy tarmoğida bölsa yetadi.
- Rad etilgan: login va parolni kodga soliş (parol almaşsa aloqa uzilardi, kod esa butun bazaga ruxsat bölardi); tugunni topiş uçun tarmoqni skanerlaş (boşqa tarmoqdagi
  serverga yaramaydi).

## Vaqt aniqligi: O24 (2027-01-02)

- **Hujjat va maʼlumotnoma maydoni mikrosekundgaça yoziladi** (`coerceFields`, xususiyat qiymati - `coerceCharValues`). Kelişuv izi mikrosekundgaça
  hisoblanadi: undan mayda özgariş SQLite'da eski kelişuv bilan ötardi. Yaxlitlaş decimal xonasi bilan bitta joyda, şuning uçun API, import, `UPDATE`
  va `before_write` bir xil natija beradi.
- **Registr yozuvi va kalit qidirişi yaxlitlanmaydi** (`coerceKeyFields`, `convertFieldValue`, `parseCalcTime`). Skriptga bitta vaqt ikki körinişda keladi:
  sarlavhadan vaqt, `query.run` dan matn. SQLite'da `created_at` va avvalgi partiyalar nanosekundli. Bittasi yaxlitlansa, çiqim kirim partiyasini topmaydi,
  ikkalasi yaxlitlansa - avval yozilgan partiya topilmaydi. PostgreSQL'da bunday farq yöq. Testlar: `TestScriptTimeSameKey`,
  `TestRegisterKey_NanosecondKeysApart`, `TestSQLite_TimePrecision`.

## Almaşuvda hujjat raqami (O248, 2027-01-02)

- **Nima bölgan edi.** Kod bilan ulangan kompyuter serverdagi hamma hujjatni oladi, raqam hisoblagiçi esa 1 dan boşlanadi: birinçi hujjatning raqami band, yozuv rad etiladi,
  hisoblagiç ham oldinga siljimaydi. Ikki töla baza birlaştirilganda esa bir xil raqam butun xabarni töxtatardi.
- **Qaror: har bazaning öz prefiksi.** Server uni ulanişda beradi (`K1`, `K2`, ...), tugun öçirilsa ham qayta işlatmaydi: u yozgan hujjatlar qoladi. Server özi prefikssiz qoladi,
  raqamlari özgarmaydi. Odam qölda qöygan prefiks almaşmaydi.
- **Rejadagi hujjatda prefiks doim yoqilgan** (`linkExchangePlans`), `base_prefix: true` yoziş şart emas: uni unutgan dastur faqat ikkinçi baza ulangandan keyin buzilardi. Prefiks
  berilmagan bazada raqam avvalgidek. PostgreSQL ustunini oddiy migratsiya kengaytiradi.
- **Band raqam xabarni töxtatmaydi** (`placeNumbers`). Markaz öz raqamini saqlaydi, kelgan hujjat yangisini oladi va u yuborgan bazaga qaytadi. Markazsiz juftlikda va tiklangan
  bazada şu bazadagi hujjat yangi raqam oladi. Hisoblagiç kelgan raqamlardan orqada qolmaydi.
- Rad etilgan: raqamni faqat serverdan oliş (aloqasiz kompyuterda hujjat yozib bölmasdi); töqnaşuvni faqat keyin tuzatiş (mijozga berilgan nakladnoy raqami har kuni almaşardi).
