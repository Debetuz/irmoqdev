# `metadata` — IRMOQ 1-qavat

In-Memory Metadata Schema. Bu paket **faqat** "nima yozish kerak"ni biladi.
SQL, dialekt, tranzaksiya — bu yerda yo'q (ular StorageEngine'ning ishi).

```
LoadDir("schema") ──▶ Parse ──▶ Link ──▶ Finalize ──▶ *SchemaRegistry (immutable)
                        │         │          │
                   YAML→struct   ref→pointer  lookup map'lar
                   (xatolar yig'iladi)  fail-fast
```

## Ishlatish

```go
reg, err := metadata.LoadDir("schema")
if err != nil {
    log.Fatal(err) // fail-fast: server ishga tushmaydi
}
holder := metadata.NewSchemaHolder(reg)

// So'rov ichida — lock'siz, allokatsiyasiz:
schema := holder.Get()
doc, ok := schema.Document("Sale")

// AI Configurator sxemani o'zgartirgandan keyin:
if _, err := holder.ReloadDir("schema"); err != nil {
    // eski sxema tegilmagan holda ishlab turaveradi
    log.Printf("reload muvaffaqiyatsiz: %v", err)
}
```

## Papka tuzilishi

```
schema/
  catalogs/*.yaml               kind: catalog   (yoki papka nomidan aniqlanadi)
  registers/*.yaml              kind: register
  information_registers/*.yaml  kind: information_register — Ma'lumot registrlari (quyida)
  documents/*.yaml              kind: document
  scripts/*.tengo                hujjatlarning Проведение skriptlari (post) va
                                  based_on fill skriptlari
  charts_of_characteristics/*.yaml  kind: chart_of_characteristics — ПВХ (quyida)
  processors/*.yaml             kind: processor           — Обработка (quyida)
  tasks/*.yaml                  kind: task                — Ички Топшириқ (quyida)
  charts_of_calculations/*.yaml kind: chart_of_calculations — ПВР (quyida)
  calculation_registers/*.yaml  kind: calculation_register
  subconto_types/*.yaml         kind: subconto_type       — Buxgalteriya yadrosi
  charts_of_accounts/*.yaml     kind: chart_of_accounts   — (quyida batafsil)
  accounting_registers/*.yaml   kind: accounting_register
  chart_of_accounts_mappings/*.yaml  kind: chart_of_accounts_mapping — Multi-COA (quyida)
```

`kind:` ko'rsatilmasa, papka nomidan aniqlanadi (`catalogs` → `catalog`).

## Tiplar

| YAML | DataType | Qo'shimcha |
|---|---|---|
| `string` | TypeString | `length` (0 = cheklovsiz) |
| `int` / `int64` | TypeInt64 | |
| `decimal` | TypeDecimal | `precision` (1..38) **majburiy**, `scale` |
| `bool` | TypeBool | |
| `timestamp` | TypeTimestamp | |
| `uuid` | TypeUUID | |
| `ref` | TypeRef | `ref: Catalog.X` yoki `ref: Document.X` **majburiy** |
| `enum` | TypeEnum | `values: [...]` **majburiy** (§12.2, quyida) |

Har qanday maydonga `indexed: true` berilishi mumkin.

### `type: enum` — Перечисления (§12.2)

Qat'iy ruxsat etilgan qiymatlar ro'yxati. **MAHALLIY** — har maydon o'z
ro'yxatini e'lon qiladi (2026-08-21 qaror: nomlangan/qayta ishlatiladigan
mustaqil `kind: enum` ATAYLAB qurilmadi, hozircha ehtiyoj yo'q). PostgreSQL
darajasida `VARCHAR` + `CHECK (col IN (...))` sifatida generatsiya qilinadi
(qarang: `storage/postgres/ddl.go`, `pgEnumCheck`) — native Postgres ENUM
TURI emas (evolyutsiya/migratsiya soddaligi uchun ataylab).

```yaml
- name: priority
  type: enum
  values: [Low, Medium, High]
```

Qoidalar: `values` majburiy (kamida bitta), har qiymat identifikator
bo'lishi kerak (harf/raqam/pastki chiziq), takrorlanmasligi kerak; `values`
faqat `type: enum` bilan beriladi. `Dimensionable` — HA (registr o'lchovi
bo'la oladi, decimal'dan farqli — diskret qiymatlar).

`Document.States` (§10.1) — konseptual jihatdan shu bilan bir xil oila
(mahalliy, tartiblangan qiymatlar ro'yxati), lekin alohida mexanizm: `states`
Document darajasida, implicit `state` ustunga ega, birinchi qiymat DEFAULT
sifatida ishlatiladi.

### Register o'lchovlari (Dimensions) — faqat diskret tiplar

`Register.Dimensions` uchun **`decimal` taqiqlangan** (2026-08-20, muzlatilgan qaror).
Ruxsat etilgan tiplar: `uuid`, `int` / `int64`, `string`, `timestamp` / `datetime`,
`bool`, `ref`.

Sabab — ikki qatlamli xavf:

1. **Tenglik.** `DECIMAL(p,s)` qiymatlarini `=` bo'yicha solishtirish trailing-zero
   va scale normalizatsiyasiga qarab beqaror bo'lishi mumkin — GROUP BY / composite
   index bo'yicha noaniq guruhlash xavfi.
2. **Deterministic Lock Ordering.** Lock kaliti = dim qiymatlaridan hash. Decimal
   qiymat hash'ga kirsa, xuddi shu miqdorning ikki xil ko'rinishi (`"10.50"` va
   `"10.5000"`) boshqa hash berib, deadlock nazariy nolga tushishi kafolatlanmay
   qoladi (qarang: Master Decision Log §1.4).

`Register.Resources` uchun aksincha — faqat son (`int` | `decimal`), chunki
resurs hisoblanadigan miqdor (masalan qoldiq, summa), o'lchov esa guruhlash/lock
kaliti.

## Misollar

**Spravochnik**

```yaml
kind: catalog
name: Items
attributes:
  - name: code
    type: string
    length: 20
    indexed: true
  - name: unit
    type: ref
    ref: Catalog.Units
```

**Registr**

```yaml
kind: register
name: Stock
type: balance          # balance | turnover
dimensions:
  - name: warehouse
    type: ref
    ref: Catalog.Warehouses
  - name: product
    type: ref
    ref: Catalog.Items
resources:
  - name: quantity
    type: decimal
    precision: 18
    scale: 3
lock_order: [warehouse, product]   # balance uchun MAJBURIY
# sequence: true                   # natija hujjatlar tartibiga bog'liq (standarti: lock_by borligi, 0.58)
# sequence_by: [warehouse]          # ketma-ketlik har ombor uçun alohida (0.59)
```

**Hujjat**

```yaml
kind: document
name: Sale
# incomplete_drafts: true           # qoralama majburiy maydonlari böş holda saqlanadi, ötkazişda hammasi talab qilinadi (0.60)
header:
  - name: number
    type: string
    length: 20
    indexed: true
  - name: doc_date
    type: timestamp
tabular_sections:
  items:
    - name: product
      type: ref
      ref: Catalog.Items
    - name: quantity
      type: decimal
      precision: 18
      scale: 3
post_registers: [Stock, Sales]
script: scripts/sale.tengo      # yoki script_inline: |
```

## Ma'lumot registrlari (InformationRegisterDef, §6.3)

1С'dagi Регистр сведений muodili — 2026-08-21 qaror bilan `PeriodicRegisterDef`
o'rniga keldi (eski nom faqat periodik holatni qamrardi, 1С'dagi haqiqiy
konsepsiya esa IKKI rejimli). `RegisterDef` (Balance/Turnover)dan tubdan
farq qiladi: bu **YIG'INDI** emas, **HOLAT** registri, va ikki rejimda
ishlaydi — `periodic: true/false`.

**Periodic: true (standart, YAML'da ko'rsatilmasa ham shunday)** — ORQAGA
QARAB HOLAT: "shu o'lchov(lar) uchun berilgan sanadagi eng so'nggi ma'lum
qiymat qanday edi?" (masalan valyuta kursi, narx). Append-only (faqat
INSERT), tarix jadvalning o'zida tabiiy saqlanadi. "Sana holatiga eng so'nggi
qiymat" — `storage.Engine.SliceLast` (2026-09-14 qurildi; API: `POST
/api/v1/info-registers/{name}/slice-last`).

**Periodic: false** — 1С va OneBase'dagi HAQIQIY nоperiodik xulqqa ataylab
moslashtirilgan (bizning avvalgi "har doim append-only" g'oyamiz rad etildi):
jadvalda har doim faqat 1 ta joriy qator (UPSERT, `period` ustuni yo'q).
Masalan "tovarning birlamchi ombori". `audit_trail: true` (ixtiyoriy,
faqat `periodic: false` bilan birga — aks holda validatsiya xatosi) —
yoqilsa, o'zgarish bo'lganda diff (JSONB) `sys_audit_log`ga yoziladi.
Bu — audit talabini asosiy jadvalni append-only qilmasdan qoplaydi. Jurnalni
administrator `GET /api/v1/info-registers/{name}/audit?limit=N&offset=M` orqali öqiydi.

**`recorder: true` — hujjatga bo'ysunuvchi registr (2026-09-14)** — 1С'dagi
"подчинён регистратору". Qatorlarni faqat hujjat yozadi: hujjat YAML'ida
`post_info_registers: [Nom]`, skriptda `records.<Nom>.add({o'lchovlar...,
maydonlar...})` (hammasi majburiy); `recorder_id`/`recorder_type`/`line_no`
va periodik registrda `period` (hujjatning o'tkazish sanasi) avtomatik.
Unpost shu hujjat qatorlarini o'chiradi; API orqali to'g'ridan-to'g'ri
yozish — 409. Kalit (o'lchovlar, periodikda +period) yagona: ikkinchi hujjat
xuddi shu kalitni yozsa, o'tkazish rad etiladi. Link bosqichi
`post_info_registers`dagi registr mavjud va `recorder: true` ekanini
tekshiradi.

```yaml
kind: information_register
name: SetPrices
recorder: true
dimensions:
  - name: item
    type: ref
    ref: Catalog.Items
fields:
  - name: price
    type: decimal
    precision: 18
    scale: 2
```

Ikki muhim farq `RegisterDef`dan (o'zgarmagan):

1. `Kind` (Balance/Turnover) yo'q — bu konsepsiya ma'lumot registriga tegishli
   emas, `Dimensions`/`LockDimensionOrder` ham shu sabab yo'q.
2. `Fields` (`Resources` emas!) **istalgan tipda** bo'lishi mumkin — faqat son
   emas (narx/kurs son, lekin masalan valyuta kodi — string bo'lishi mumkin).

```yaml
# Periodik (standart) — tarix, get_slice_last()
kind: information_register
name: Prices
dimensions:
  - name: item
    type: ref
    ref: Catalog.Items
fields:
  - name: price
    type: decimal
    precision: 18
    scale: 2
  - name: currency
    type: string
    length: 3
```

```yaml
# Nоperiodik — joriy holat, 1С/OneBase kabi UPSERT
kind: information_register
name: ItemDefaultWarehouse
periodic: false
audit_trail: true
dimensions:
  - name: item
    type: ref
    ref: Catalog.Items
fields:
  - name: warehouse
    type: ref
    ref: Catalog.Warehouses
```

`Dimensions` — xuddi `RegisterDef.Dimensions` kabi faqat diskret tiplar
(decimal taqiqlangan, xuddi shu sabab bilan). Kamida bitta o'lchov va bitta
maydon majburiy; o'lchov/maydon nomlari bir-biri bilan to'qnashmasligi kerak.

**Hozircha qurilmagan** (metadata qatlami tayyor, StorageEngine yo'q): DDL
generatsiyasi (`info_` jadval prefiksi), UPSERT runtime, `sys_audit_log`
trigger+partition+BRIN mexanizmi, SQLite ekvivalenti.

### Multi-valyuta — "core" andoza (CLAUDE.md, "Ochiq ziddiyatlar" #6, 2026-09-05)

Birinchi darajali `Currency`/`ExchangeRate` Go tipi ATAYLAB yo'q — mavjud
`Catalog` + `InformationRegisterDef` orqali quriladi, ISO 4217 alpha-3 kod
konvensiyasi bilan. Har L10n paket buni qayta ixtiro qilmasligi uchun bitta
markaziy andoza:

```yaml
kind: catalog
name: Currencies
attributes:
  - name: code
    type: string
    length: 3          # ISO 4217, masalan UZS, USD, EUR
    indexed: true
  - name: title
    type: string
    length: 50
  - name: decimal_places
    type: int          # "minor unit" — aksariyati 2, ba'zilari 0/3
```

```yaml
kind: information_register
name: ExchangeRates
# periodic ko'rsatilmagan -> standart true: kurs tarixi append-only
dimensions:
  - name: currency
    type: ref
    ref: Catalog.Currencies
fields:
  - name: rate
    type: decimal
    precision: 18
    scale: 6
```

Boshqa registr/hujjatlardagi valyuta maydoni ikki xil bo'lishi mumkin — har
ikkisi ham to'g'ri, tanlov shu sxemaning ehtiyojiga bog'liq: tezkor/denormallashgan
`type: string, length: 3` (masalan `Prices.currency`, yuqorida) yoki
normallashgan `type: ref, ref: Catalog.Currencies` (masalan `ExchangeRates.
currency`, yuqorida) — ikkisi ham ISO 4217 kod konvensiyasiga amal qiladi.

## Plan vidov harakteristik / ПВХ (ChartOfCharacteristicsDef) — §7.1

1С'dagi План видов характеристик muodili: DB sxemasini o'zgartirmasdan,
katalog/hujjat elementlariga turli guruhlarda turlicha bo'ladigan qo'shimcha
(EAV) xususiyat biriktirish imkonini beradi (masalan kiyimda "Rang" bor,
televizorda "Ekran o'lchami" bor — bittasi ikkalasini ham ushlab turmaydi).

Har bir xususiyat oddiy `FieldDef` — `CatalogDef.Attributes` bilan **bir xil
mexanizm** (`parseFields`, `validateFieldShape`, Link'dagi Ref hal qilish)
qayta ishlatiladi. Xususiyat qiymati istalgan tipda (shu jumladan `ref`)
bo'lishi mumkin — `Register.Dimensions`dan farqli, bu yerda decimal'ga
cheklov yo'q (xususiyat lock/guruhlash kaliti sifatida ishlatilmaydi).

```yaml
kind: chart_of_characteristics
name: ItemProperties
characteristics:
  - name: color
    type: string
    length: 30
  - name: weight
    type: decimal
    precision: 10
    scale: 2
  - name: package_unit
    type: ref
    ref: Catalog.Units
```

**Iste'molchi tomon** — boshqa istalgan obyekt `ref: ChartOfCharacteristics.X`
orqali "men shu ПВХ orqali dinamik xususiyatlarga egaman" deb e'lon qiladi
(§7.1'da `resolveRef` uchinchi ref turi sifatida qo'shildi, `Catalog`/`Document`
qatorida):

```yaml
kind: catalog
name: Items
attributes:
  # ...
  - name: characteristics_chart
    type: ref
    ref: ChartOfCharacteristics.ItemProperties
```

`FieldDef.RefChartOfCharacteristics()` — Link'dan keyin shu bog'lanishni
qaytaradi (`RefCatalog()`/`RefDocument()`ga o'xshab).

**MUHIM:** bu yerda faqat SXEMA bor. Haqiqiy element-xususiyat-qiymat (EAV)
saqlash va runtime validatsiyasi — StorageEngine/Business Logic qatlamining
vazifasi (hali qurilmagan, xuddi subconto runtime validatsiyasi kabi).

### "EAV yo'q" bilan ziddiyat — HAL QILINDI (2026-09-05): kanonik JSONB, klassik EAV emas

IRMOQ'ning "aniq tiplangan fizik jadvallar, EAV yo'q" performance mandati
ПВХ'ning o'ziga emas — klassik, TOR EAV'ga (alohida
`(owner_id, attribute_name, value)` jadvali, har xususiyat = alohida qator)
tegishli. ПВХ o'zi qoladi (1С'dagi kabi foydali), lekin runtime saqlash
strategiyasi (StorageEngine, hali QURILMAGAN) `SubcontoTypeDef`dagi
`subconto_dt`/`subconto_ct` bilan BIR XIL naqsh bo'ladi — **kanonik JSONB**:

- Har `ref: ChartOfCharacteristics.X` FieldDef'i uchun owner jadvalida
  qo'shimcha `<field_nomi>_values JSONB` ustuni (masalan yuqoridagi
  `characteristics_chart` uchun — `characteristics_chart_values`; nom
  FieldDef nomidan olinadi, qattiq "characteristics" emas).
- Qiymat Go tomonidan KANONIK (barqaror kalitli) seriализация qilinadi —
  Tengo'ga erkin JSON yozish huquqi berilmaydi (subconto'dagi bir xil sabab).
- Runtime validatsiya `ChartOfCharacteristicsDef`ning FieldDef ro'yxatiga
  solishtiriladi (`SubcontoTypeDef.Accepts()`ga o'xshash mexanizm).
- PostgreSQL'da GIN index (`jsonb_path_ops`) — subconto bilan bir xil.

To'liq muhokama: `CLAUDE.md`, "Qaror qilingan dizaynlar" → "EAV vs ПВХ".

## Боғланиш дарахти (Document Dependency Graph)

Deyarli bepul (§6.4): `DocumentDef`dagi Header/TabularSections ichidagi
`Ref(Document.X)` maydonlari Link bosqichida allaqachon `*DocumentDef`
pointer'iga hal qilingan (`RefDocument()`). Finalize bosqichida shu
pointer'lar bir marta yig'ilib, ikki yo'nalishda saqlanadi:

```go
sale.DependsOn()   // []*DocumentDef — Sale qaysi hujjatlarga Ref() qiladi
gr.Dependents()    // []*DocumentDef — GoodsReceipt'ga kim Ref() qiladi
```

Har ikkalasi ham nom bo'yicha alifbo tartibida, deterministik. O'z-o'ziga
ishora (self-loop) ATAYLAB chiqarib tashlanadi — daraxt aylanma bo'lib
qolmasin. Bu graf **yangi sxema talab qilmaydi** — mavjud data-darajasidagi
Ref maydonlarining (masalan `Sale.base_doc -> Document.GoodsReceipt`) tabiiy
natijasi.

## Асосида яратиш (BasedOnDef) — §6.5

`DocumentDef.BasedOn` — ushbu hujjat qaysi boshqa hujjat turlari **ASOSIDA**
yaratilishi mumkinligi va har bir manba uchun alohida "to'ldirish" (fill)
Tengo skripti. **DIQQAT:** bu metadata darajasidagi deklarativ construct —
data-darajasidagi oddiy `Ref(Document.X)` maydonidan (masalan yuqoridagi
`Sale.base_doc`) FARQ QILADI: o'sha maydon faqat "qaysi hujjatdan yaratilgan
edi" izini saqlaydi, `based_on` esa "qaysi hujjatlardan yaratish MUMKIN va
qanday to'ldiriladi"ni e'lon qiladi. Fill skripti — `PostRegisters`/
`TengoScript` (Проведение skripti)dan MUSTAQIL: hujjat hali yaratilmagan,
DB tranzaksiyasi ochilmagan bosqichda ishlaydi.

```yaml
kind: document
name: Sale
# ...
based_on:
  - source: GoodsReceipt
    script: scripts/sale_from_goods_receipt.tengo   # yoki script_inline: |
```

Qoidalar: `source` majburiy va mavjud hujjatga ishora qilishi kerak (Link
bosqichida tekshiriladi); bitta hujjat ichida manba nomlari takrorlanmasligi
kerak; har based_on yozuvi uchun `script` yoki `script_inline`dan aynan
biri majburiy.

## State Machine (Document.States) — §10.1

"Og'ir BPMN emas, yengil": hujjatning harakatlanish zanjiri `states`
ro'yxati sifatida e'lon qilinadi, e'lon qilingan TARTIBDA (birinchisi =
boshlang'ich holat, konvensiya).

```yaml
kind: document
name: Sale
# ...
states: [Draft, ManagerApproval, ReadyForPayment]
```

**IXTIYORIY** — bo'sh bo'lsa (yoki umuman yozilmasa), hujjatda State Machine
yo'q. Ruxsat etilgan o'tishlarni `state_route:` bilan e'lon qilish mumkin (`docs/schema_keys.md`); u yozilmasa,
o'tishlarni skriptning o'zi nazorat qiladi. `storage/postgres` bu ustunni
allaqachon generatsiya qiladi (VARCHAR + CHECK + birinchi holat DEFAULT,
`type: enum` bilan bir xil `pgEnumCheck` mexanizmi orqali) — pay-as-you-go:
`states` bo'sh bo'lsa, `state` ustuni umuman yaratilmaydi. Bu — Проведение
(implicit `posted` ustuni)dan MUSTAQIL, orthogonal konsepsiya: hujjat bir
vaqtning o'zida `posted: true` VA `state: "ManagerApproval"` bo'lishi mumkin.

## Ички Топшириқ (TaskDef) — §10.2

`DocumentDef`ga o'xshaydi (`Header` — bir xil `FieldDef` mexanizmi), lekin
TUBDAN sodda: `tabular_sections`, `post_registers`, `based_on`, `script` —
YO'Q. Bazada saqlanadi (Processor'dan farqli), implicit `completed bool`
ustuni bilan (1С'dagi Выполнена kabi).

```yaml
kind: task
name: ManagerApproval
header:
  - name: assignee_role
    type: string
    length: 50
  - name: sale
    type: ref
    ref: Document.Sale
  - name: due_date
    type: timestamp
```

**MUHIM (2026-08-21 qaror):** "kerakli rolli xodimga" (§10.2 matni)
mos keladigan universal implicit ustun ATAYLAB YO'Q — bu §26 (RBAC/rol
tizimi) ga bog'liq va hali qurilmagan; har loyihaning o'z Xodim/
Foydalanuvchi katalogi boshqacha bo'lishi mumkin. Shuning uchun
`assignee_role`/`due_date` kabi maydonlar — yuqoridagi misoldagidek,
foydalanuvchi o'zi oddiy `header` maydoni sifatida e'lon qiladi, implicit
emas.

Task'ni AVTOMATIK yaratish (hujjat holati o'zgarganda) — maxsus engine
mexanizmi EMAS, Tengo skripti KONVENSIYASI (§8.1 "umumiy modullar" bilan
bir xil mantiqda): `DocumentDef.TengoScript` (yoki holat o'tishini nazorat
qiluvchi skript) kerakli joyda Task yozuvini yaratadi.

**Eslatma (§10.3, Tashqi integratsiyalar):** Tengo ichidan HTTP so'rov
orqali tashqi task-menejerlarga yo'naltirish — bu Tengo VM ijro qatlamining
(hali qurilmagan "3-bosqich") ishi, metadata sxemasiga aloqasi yo'q va
xavfsizlik/sandboxing savolini ko'taradi (qarang: CLAUDE.md, "Qaror
qilingan dizaynlar" → "ExternalSource" — 2026-09-05'da yo'nalish
tasdiqlangan: FDW, Tengo'dan erkin/jonli SQL EMAS — bir xil toifadagi
xavfsizlik tamoyili shu yerga ham tegishli). Hozircha faqat KONVENTsiya
sifatida qayd etilmoqda; metadata'ga hech narsa qo'shilmadi.

## Обработка (ProcessorDef) — §8.2

Bazada HECH QACHON saqlanmaydigan algoritm (Excel import, ommaviy tahrirlash).
`DocumentDef`ga o'xshaydi (`Params` — oddiy `FieldDef` ro'yxati, UI forma
shundan generatsiya qilinadi), lekin `HeaderFields`/`TabularSections`/
`PostRegisters` yo'q — faqat parametrlar va BITTA, SHARTSIZ MAJBURIY Tengo
skripti (Processor'ning butun mazmuni shu skriptda).

```yaml
kind: processor
name: BulkPriceUpdate
params:
  - name: percent
    type: decimal
    precision: 5
    scale: 2
  - name: warehouse
    type: ref
    ref: Catalog.Warehouses
script: scripts/bulk_price_update.tengo
```

**Eslatma (§8.1, Umumiy modullar):** `scripts/common/*.tengo` + Tengo
ichidagi `import("common/...")` — bu Tengo VM ijro qatlamining (hali
qurilmagan "3-bosqich") ishi, metadata sxemasiga aloqasi yo'q. Hozircha
faqat KONVENTsiya sifatida qayd etilmoqda; metadata'ga hech narsa
qo'shilmadi.

## Ish haqi va hisob-kitoblar — ПВР / CalculationRegister — §9

1С'dagi План видов расчета (ПВР) va Регистр расчета muodili — vaqtga bog'liq
hisob-kitoblar (oklad, kasallik varag'i, ta'til) uchun.

**`ChartOfCalculationsDef`** — hisob-kitob turlari va ularning **siqib
chiqarish grafigi** (Вытесняющие виды расчета): bitta turning amal qilish
davri boshqasiniki bilan kesishsa, ro'yxatdagilar siqib chiqariladi. Bu graf —
daraxt emas, umumiy yo'naltirilgan graf, shuning uchun `link()` bosqichida
**sikl tekshiriladi** (to'g'ridan-to'g'ri: A↔B, va bilvosita: A→B→C→A) —
sikl bo'lsa yuklash xatosi qaytadi, chunki ustuvorlik aniqlanmay qoladi.

Har bir tur uchun **formula** (`.tengo`, §9 "Мантиқ ва Формулалар") ham
IXTIYORIY qo'shilishi mumkin — `script` (fayl) yoki `script_inline`
(Processor/Document'dagi kabi, ikkalasi birga bo'lmaydi). Ixtiyoriy — chunki
tur faqat siqib chiqarish grafigi uchun ham e'lon qilinishi mumkin, formula
keyinroq qo'shilishi mumkin.

```yaml
kind: chart_of_calculations
name: Payroll
types:
  - name: Salary
    script: scripts/payroll_salary.tengo
  - name: SickLeave
    displaces: [Salary]     # kasallik varag'i oklad bilan kesishsa — oklad siqiladi
    script_inline: |
      result := base.avg_daily_rate * days_count
  - name: Vacation
    displaces: [Salary]
    # formula hali yo'q — bu ham to'g'ri, ixtiyoriy
```

**`CalculationRegisterDef`** — `AccountingRegisterDef`ga o'xshab
`RegisterDef`dan MUSTAQIL. Implicit ustunlari (YAML'da e'lon qilinmaydi):
`calculation_type` (Ref → chart), `period_start`/`period_end` (amal qilish
davri), `registration_period` (ro'yxatga olish davri — amal qilish davridan
mustaqil, retroaktiv qayta hisoblashni boshqarish uchun). Skript uni bermasa -
hujjat sanasi. Taqiqlaş sanasi şu kunga qaraydi: yopilgan davrga yozuv
qöşilmaydi va undan öçirilmaydi (`period_locked`), hujjat sanasi oçiq bölsa ham.

```yaml
kind: calculation_register
name: PayrollEntries
chart: Payroll
resources:
  - name: amount
    type: decimal
    precision: 18
    scale: 2
```

**§9 skopi (2026-08-21 qarori, TengoScript 2026-08-21'da qo'shildi) — SXEMA +
formula MATNI.** Formula matn sifatida saqlanadi, lekin BAJARILMAYDI (xuddi
Document/Processor'dagi kabi — bajarish keyingi bosqich). Quyidagilar ATAYLAB
qurilmagan, PostDocument orkestratsiyasidan keyinga qoldirilgan (§6.1/6.2
bilan bir xil sabab):

- Kesishishlarni (davrlar ustma-ust tushishi) avtomatik aniqlash — runtime.
- Bazaviy davr qiymatlarini PostgreSQL Window Function orqali tezkor
  yig'ish — StorageEngine.
- Formula skriptining o'zini BAJARISH — runtime, Tengo interpretatori.
- **Sikl tekshiruvi yo'q.** `Displaces` — `ChartOfAccounts` ierarxiyasidan
  farqli, daraxt emas, umumiy graf; hozircha tekshirilmaydi (kerak bo'lsa
  keyin qo'shiladi).
- "Bazaviy hisob-kitob turlari" (базовые виды расчета — formula boshqa
  turning oldingi natijalariga tayanishi) ro'yxati ham hozircha e'lon
  qilinmaydi — §9 matnida faqat siqib chiqarish grafigi so'ralgan edi.

## Hisobga havola: `ref: ChartOfAccounts.<Nom>` (2026-09-18)

Hujjat (va boshqa obyekt) maydoni hisoblar rejasiga havola qila oladi —
1C'dagi "СчетУчета"/"СчетЗатрат" maydoni. Qiymat — hisob ID'si (bazadagi
`chart_<Nom>` qatoriga FK); buxgalter formada hisobni tanlaydi (oldindan
belgilangan yoki dasturda qo'shilgan), skript `debit: header.account` deb
yozadi. Namuna: `cmd/irmoqdemo/schema/documents/expense.yaml`.

## Hujjat raqami (`numbering:`) — 2026-09-17

1C'dagi "Номер" tengdoshi. IXTIYORIY: e'lon qilinmasa, hujjatda raqam ham,
`number` ustuni ham YO'Q (pay-as-you-go).

```yaml
kind: document
name: Sale
header:
  - name: customer
    type: string
    length: 200
numbering:
  prefix: "SAL-"   # ixtiyoriy, 20 belgigacha, bo'sh joy/qo'shtirnoqsiz
  length: 6        # tartib raqamining xona soni (standart 6, 1..18)
  period: year     # none | year (standart) | month — hisoblagich qachon 1'dan boshlanishi
```

Natija: `SAL-2026-000012` (oylik bo'lsa `SAL-2026-09-000012`).

Qat'iy qoidalar va sabablar:

- **Raqam hujjat YARATILGANDA beriladi** (`document.Create`, foydalanuvchi
  qarori 2026-09-17: 1C bilan bir xil) — qoralama ham raqamli. Tabiiy
  natijasi: o'chirilgan/tashlab ketilgan hujjat raqami bo'sh qoladi, ya'ni
  uzilish (gap) bo'lishi mumkin. Uzilishsiz (gapless) ketma-ketlik —
  alohida, o'tkazishga bog'langan mexanizm, hali qurilmagan.
- **Davr kaliti raqamning O'ZIGA kiritiladi** (faqat hisoblagich kaliti
  emas) — aks holda yil almashganda "SAL-000001" takrorlanib, `number`
  ustunidagi UNIQUE cheklov buzilardi.
- **Davr YARATISH vaqtiga qarab aniqlanadi**, hujjat sarlavhasidagi "sana"
  maydoniga emas: metadata darajasida "qaysi header maydon sanani bildiradi"
  degan konstruktsiya hali yo'q (xuddi shu sabab bilan `posting.Input.Period`
  ham chaqiruvchidan aniq so'raladi).
- **`number` nomli sarlavha maydoni bilan to'qnashuv** yuklash vaqtida rad
  etiladi. `numbering:` e'lon qilmagan sxemada esa `number` — oddiy,
  qonuniy maydon nomi (masalan qo'lda kiritiladigan tashqi hujjat raqami),
  shuning uchun u `reservedFieldNames`ga QO'SHILMAGAN.
- **Sig'mayotgan raqam jim qisqartirilmaydi**: tartib `length` xonaga
  sig'masa, `Create` aniq xato beradi va hujjat yozilmaydi.

## Validatsiya qoidalari (fail-fast)

Xatolar **yig'iladi** va bir marta, fayl + aniq manzil bilan chiqariladi:

```
metadata: sxemada 3 ta xato:
  - catalogs/a.yaml: attributes[0].type: noma'lum tip "money"
  - catalogs/a.yaml: attributes[1].precision: type: decimal uchun precision > 0 bo'lishi shart
  - catalogs/a.yaml: attributes[2].name: "id" — engine'ning xizmat ustuni, foydalanib bo'lmaydi
```

Tekshiriladigan narsalar:

- **Nomlar** — identifikator (`[A-Za-z_][A-Za-z0-9_]*`), ≤48 belgi.
- **Unikallik** — obyekt va maydon nomlari **registrga sezgir emas** holda solishtiriladi
  (`Items` va `items` DB'da bitta ustunga aylanadi).
- **Zaxiralangan nomlar** — `id`, `line_no`, `period`, `recorder`, `active`, `version`,
  `tenant_id` va h.k. engine'ning xizmat ustunlari.
- **Tip mosligi** — `length` faqat `string` uchun, `precision`/`scale` faqat `decimal` uchun,
  `ref` faqat `type: ref` uchun.
- **Registr** — kamida 1 o'lchov va 1 resurs; resurs faqat son; o'lchov/resurs/rekvizit
  nomlari bir-biri bilan to'qnashmasligi kerak (bitta jadval ustunlari).
- **Даврий registr** — kamida 1 o'lchov va 1 maydon; maydon (Resources'dan farqli)
  istalgan tipda bo'lishi mumkin; o'lchov/maydon nomlari to'qnashmasligi kerak.
- **`lock_order`** — o'lchovlar to'plamining **aynan permutatsiyasi** bo'lishi shart
  (yetishmagan yoki begona nom → xato). Deterministic lock ordering shunga tayanadi.
  Balance registr uchun majburiy, turnover uchun keraksiz.
- **Hujjat** — `post_registers` mavjud registrlarga ishora qilishi va Tengo skripti
  bo'lishi shart.
- **Noma'lum YAML kalitlari** — `attribute:` deb yozilgan xato jimgina yutilmaydi
  (`KnownFields(true)`).

## Buxgalteriya yadrosi (Accounting Engine)

1С ning "3 ta subconto" cheklovini olib tashlash uchun alohida modellashtirilgan
(qarang: `accounting.go`). Oddiy `Register`dan MUSTAQIL: provodkada ikkita hisob
(Debet/Kredit) va hisobga BOG'LIQ (polimorf) subconto to'plami bor — bu statik
`Dimensions` ro'yxati bilan ifodalanmaydi.

```
subconto_types/*.yaml           kind: subconto_type      — polimorf ref: qaysi
                                                             spravochnik/hujjatlarga
                                                             ishora qilish mumkin
charts_of_accounts/*.yaml       kind: chart_of_accounts   — hisoblar rejasi (ierarxiya)
accounting_registers/*.yaml     kind: accounting_register — provodka registri
```

**Subconto turi** (polimorf ref):

```yaml
kind: subconto_type
name: Counterparties
allowed_refs: [Catalog.Counterparties, Catalog.Contracts]   # bir nechta maqsad mumkin
```

**Hisoblar rejasi** — `Name` DB identifikatori (raqamdan boshlanmaydi), `Code`
esa ko'rinadigan hisob raqami (nuqta bilan yozilishi mumkin: `"10.01"`):

```yaml
kind: chart_of_accounts
name: Main
accounts:
  - name: acc_10
    code: "10"
    title: "Materiallar"
    is_group: true              # guruh — unga provodka yozilmaydi

  - name: acc_10_01
    code: "10.01"
    title: "Xom ashyo"
    parent: acc_10               # faqat guruh hisobga bog'lanadi
    required_subconto: [Items]   # tartib muhim
```

**Provodka registri** — `debit_account`, `credit_account`, `subconto_dt`,
`subconto_ct` — engine'ning **implicit** ustunlari, YAML'da e'lon qilinmaydi:

```yaml
kind: accounting_register
name: JournalEntry
chart: Main
resources:
  - name: amount
    type: decimal
    precision: 18
    scale: 2
```

### "Cheklanmagan JSON" emas — kanonik, runtime'da validatsiya qilinadigan JSON

`subconto_dt`/`subconto_ct` DB'da JSON(B) sifatida saqlanadi (PostgreSQL'da GIN
index, SQLite'da Expression-Based Index bilan tezlashtiriladi), lekin bu **faqat
sериализация formati** — mazmuni schemasiz emas:

1. **Sxema (shu paket).** Har hisobga qaysi subconto turlari majburiyligi
   `AccountDef.RequiredSubcontoDefs()` orqali e'lon qilinadi.
2. **Runtime (hali qurilmagan — Business Logic/Tengo qatlami, "Hali ochiq"ga
   qarang).** POST vaqtida, hisob qiymati aniq bo'lgach, berilgan subconto
   qiymatlari shu ro'yxatga (son, tartib, tur) solishtiriladi —
   `SubcontoTypeDef.Accepts(target)` orqali. Mos kelmasa, DB'ga yozilmaydi.
3. **Seriализация Go tomonidan, kanonik.** Tengo JSON'ni qo'lda yig'maydi —
   §3.3'dagi `movements.X.add_Y(...)` builtin'iga o'xshab Go ichkarida
   barqaror (sараланган kalitli) JSON quradi. Aks holda decimal-dimension
   taqig'idagi bilan bir xil muammo (lock-hash beqarorligi) JSON ichida
   qaytadan paydo bo'ladi.

### Ierarxiya va validatsiya qoidalari

- **`parent`** — faqat shu chart ichidagi boshqa hisobga, va faqat **guruh**
  hisobga bog'lanadi (`is_group: true`). O'z-o'ziga ota bo'lish taqiqlangan.
- **Sikl** — `parent` zanjiri o'ziga qaytsa, fail-fast xato (O(N) DFS bilan
  aniqlanadi, bitta sikl uchun bitta xato).
- **Guruh + `required_subconto`** — mantiqsiz (guruhga provodka yozilmaydi),
  xato hisoblanadi.
- **`code`** — chart ichida unikal, bo'sh bo'lmasligi kerak.
- **`is_active`** — ko'rsatilmasa, default `true`.
- **`off_balance: true`** - balansdan taşqari hisob (ijaraga olingan asosiy vosita, saqlaşga olingan tovar; 0.67). Belgi
  guruhda yoziladi va ostidagi hammasiga ötadi, bir guruhda ikki xil bölişi xato. Provodkada u yolğiz turişi mumkin
  (`entries.Journal.add({debit: "acc_001", amount: ...})`) yoki faqat özi kabi hisob bilan yozişadi. Balans hisobi har
  doim ikkala tomonni talab qiladi. Rejada bunday hisob bölmasa jadvallar ham, qoidalar ham avvalgidek.
- **Implicit ustunlar** — `AccountingRegister.resources`/`attributes`'da
  `debit_account` | `credit_account` | `subconto_dt` | `subconto_ct` nomlarini
  qayta e'lon qilib bo'lmaydi.

## Ko'p Hisoblar Rejasi (Multi-COA) tarjimasi — ChartOfAccountsMappingDef (2026-09-05)

Bir nechta parallel `ChartOfAccountsDef` (masalan milliy + IFRS) o'rtasida
provodka TARJIMA qilish sxemasi — `Document.BasedOn` naqshiga o'xshagan
kichik, qo'shimcha construct (qarang: `coa_mapping.go`).

```yaml
kind: chart_of_accounts_mapping
name: NationalToIFRS
source_chart: National
target_chart: IFRS
entries:
  # N:1 — ikkita batafsil milliy subhisob bitta IFRS hisobiga tushadi.
  - source: [acc_10_01, acc_10_02]
    target: inventory
  - source: [acc_60]
    target: payables
    script_inline: |
      // murakkab holatlar uchun ixtiyoriy, hozircha faqat matn — BAJARILMAYDI
      result := target_account
```

**Kardinallik — N:1.** Bitta yozuvda bir nechta manba hisob (`source`) bitta
nishon hisobga (`target`) tushishi mumkin — real ko'p-COA holatlarining
aksariyati shu (masalan 10 ta batafsil milliy subhisob — IFRS'da bitta umumiy
hisobga). Har manba hisob FAQAT bitta yozuvga tegishli bo'lishi mumkin (N:M
emas) — aks holda qaysi nishonga tushishi noaniq bo'lib qolardi.

**Majburiy to'liq qamrov.** `source_chart`dagi HAR BIR leaf (provodka
yoziladigan, `is_group: false`) hisob albatta biror yozuvda ishtirok etishi
SHART — aks holda schema xatosi (yuklash vaqtida, runtime'gacha kutmasdan).
Guruh hisoblar (ham manba, ham nishon tomonida) taqiqlanadi — ularga
provodka yozilmaydi, tarjima qilishning ma'nosi yo'q.

**Ixtiyoriy `script`/`script_inline`** (har yozuv uchun, o'zaro eksklyuziv) —
`CalculationTypeDef.TengoScript`ga o'xshab shartsiz majburiy EMAS: oddiy N:1
nusxalash yetarli bo'lmagan holatlar uchun (masalan subconto qiymatiga qarab
shartli bo'linish). Matn sifatida saqlanadi, HALI BAJARILMAYDI — bajarish
kelajakdagi PostDocument orkestratsiyasi ishi.

**Bir yo'nalishli.** `source_chart` -> `target_chart`, teskarisi emas;
ikkala yo'nalish kerak bo'lsa, ikkita alohida mapping e'lon qilinadi.

`ChartOfAccountsMappingDef.TargetFor(sourceAccountName)` — Finalize'dan keyin
O(1) qidiruv, kelajakdagi runtime tarjima uchun tayyor kontrakt.

## Muhim ichki qoidalar

1. **Finalize tartibi.** `attrMap`/`dimMap`/... — `map[string]FieldDef`, ya'ni **qiymat
   nusxasi**. Ular Link tugagandan **keyin** quriladi; teskari tartibda map'dagi
   nusxalarda `resolved` nil bo'lib qolar edi. Buni `TestFinalize_MapCopiesCarryResolvedPointer`
   qo'riqlaydi.
2. **`Version`** — barcha YAML va `.tengo` fayllar mazmunidan olingan deterministik
   sha256 (32 hex belgi). Bir xil sxema → bir xil versiya; bitta belgi o'zgarsa → boshqa.
3. **`SchemaHolder.Reload`** — faqat to'liq muvaffaqiyatli yuklashda almashtiradi.
   Buzuq YAML ishlab turgan tizimni yiqita olmaydi.
4. **`TabularOrder`** — map bo'yicha iteratsiya Go'da tasodifiy. DDL generatsiyasi va
   hash shu saralangan ro'yxatga tayanishi kerak.

## Testlar

```
go test -race ./metadata
```
