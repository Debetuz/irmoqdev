# BI: dataset, ko'rsatkiçlar va dashbord yadrosi (0.30, BI-0)

Tahlil va reja: `docs/irmoq_dashboard_konstruktor.html` (11-bölim). Qarorlar (Ibrohim, 2026-12-08): dashbordni `bi_author`
roli bor foydalanuvçi yasaydi (BI-3), objektlar bazada saqlanadi va konfiguratsiyaga naşr qilinadi (BI-3), 1C maʼlumoti
odatda nusxa (BI-1), birinçi - BI-0 yadrosi.

## Asosiy qoida

Diagramma SQL yozmaydi. U spetsifikatsiya beradi: **ölçovlar x ko'rsatkiçlar x filtrlar (+ davr)**, so'rovni server
tuzadi (`bi` paketi). Shuning uchun davr, filtr, drill, eksport va SI hamma diagrammaga bir xil qo'llanadi, yangi
diagramma turi esa faqat çizuvçi (UI) bo'ladi. Ko'rsatkiç bir marta yoziladi va har diagrammada joriy filtrga qarab
hisoblanadi. Hisob serverda, aniq decimal (float yo'q), faqat öqiş.

## `kind: dataset`

```yaml
kind: dataset
name: Sales
title: Sotuvlar
folder: "Savdo"
date_field: date                  # vaqt funksiyalari va dashbord davri uçun
query: |                          # so'rov tili (BI-0: faqat query, jonli)
  SELECT r.doc_id.date AS date, r.doc_id.customer AS customer, r.quantity * r.price AS amount
  FROM Document.Sale.rows AS r WHERE r.doc_id.deleted = FALSE
column_synonyms:
  customer: {ru: "Покупатель", uz-Latn: "Xaridor"}
measures:
  revenue: {expr: "SUM(amount)", synonyms: {ru: "Выручка"}}
  orders: COUNT(*)                 # qisqa yozuv
  revenue_py: PREV_YEAR(revenue)
  growth: {expr: "(revenue - revenue_py) / revenue_py * 100", scale: 1}
  share: SHARE(SUM(amount))
  running: RUNNING(SUM(amount))
```

Ko'rsatkiç turlari:

| Tur | Yozuv | Qanday hisoblanadi |
|---|---|---|
| Agregat | `SUM(amount)`, `COUNT(*)`, `SUM(amount - cost)` | so'rov tilida; ölçovlar böyiça GROUP BY |
| Ulush | `SHARE(SUM(amount))` | `x / SUM(x) OVER ()`, jami 0 bo'lsa NULL |
| Yiğma | `RUNNING(SUM(amount))` | birinçi ölçov tartibida, qolgan ölçovlar böyiça bölak (oyna funksiyasi) |
| Vaqt | `PREV_YEAR(m)`, `PREV_PERIOD(m)`, `YTD(m)` | surilgan davr bilan alohida so'rov, natija ölçov kaliti böyiça qo'şiladi; `PREV_YEAR` sana ölçovini (month, quarter, year bo'lagi) +1 yilga suradi |
| Hosila | `revenue - revenue_py`, `round(a / b * 100, 1)` | boşqa ko'rsatkiçlar ustida Go'da (formula paketi); biror qiymat NULL yoki nolga bo'liş - bo'ş katak; `scale` (standart 2) |

Tekşiruv sxema yuklanişida: agregatsiz ifoda, `OVER` qo'lda yozilgan, noma'lum ustun, son bo'lmagan natija, halqa,
`date_field`siz vaqt funksiyasi, ustun nomi bilan bir xil ko'rsatkiç, `bi_` bilan boşlanadigan parametr - xato.
Sxemani yuklaydigan dastur `bi` paketini import qilmasa ko'rsatkiçlar tekşirilmaydi (`cmd/irmoq-build`,
`cmd/irmoqdemo`, `internal/pack`, `cmd/irmoq` - import qiladi; `api` - bevosita).

## So'rov

```
POST /api/v1/bi/datasets/{name}/query
{
  "dimensions": ["customer", "date:month"],      // ustun yoki sana:bo'lak (day, week, month, quarter, year)
  "measures": ["revenue", "revenue_py"],
  "filters": [{"field": "customer", "op": "in", "values": ["..."]}, {"field": "amount", "op": "gte", "value": "100"}],
  "period": {"start": "2026-01-01T00:00:00Z", "end": "2026-04-01T00:00:00Z", "unit": "quarter"},
  "params": {"Warehouse": "..."},                // dataset so'rovining &Parametrlari
  "sort": [{"key": "revenue", "desc": true}],
  "limit": 100
}
```

- Davr: `date_field` böyiça `[start, end)`; dataset so'rovida `&PeriodStart/&PeriodEnd` (From/To, DateFrom/DateTo,
  Begin/End, MonthStart/NextMonthStart) bo'lsa - ularga ham (virtual jadvalda ham davr oxiri kirmaydi). Ikkalasi ham bo'lmasa va davr berilsa - 400.
- Filtr op: eq, ne, gt, gte, lt, lte, in (1..1000). JSON son `json.Number` matni bo'lib o'tadi (float emas).
- Javob hisobot javobi shaklida (`columns`, `rows: [{cells}]`) - UI jadval va diagramma çizuvçilari o'zgarmaydi.
  Sana bo'lagi kaliti matn: `2026-03`, `2026-Q1`, `2026`, kun/hafta - `2026-03-02` (hafta boşi - duşanba).
- Çegaralar: bitta so'rov 100 000 guruhlangan qatorgaça, javob `limit` (standart 1000, ko'pi 10 000); 30 soniya.
- `GET /api/v1/bi/datasets` (huquq böyiça), `GET /api/v1/bi/datasets/{name}` (ustunlar, ko'rsatkiçlar, parametrlar).

## Ruxsat

Rolda `datasets: {Sales: [read]}`. Qator çeklovi (row_access) yoki yaşirin maydonli foydalanuvçiga dataset so'rovi 403:
dataset so'rov tilida, RLS u yerda qo'llanmaydi (so'rov konsoli va so'rov hisobotlari bilan bir xil). `/metadata`da
`datasets` - faqat ruxsat etilganlar. Skriptdagi `query` da `Dataset.X` foydalanuvçi doirasida öqiladi: jonli dataset
içidagi obyektlar çeklovi böyiça, nusxa esa faqat `row_access: {datasets: ...}` qoidasi bölsa (aks holda xato). Işlov çeklangan qatorlarni öqigan bölsa,
`dataset.put` rad etiladi: nusxa hamma uçun bitta. Uni reglament işi yoki çeklovsiz foydalanuvçi yangilaydi.

## Dashbord vidjeti

```yaml
widgets:
  - {dataset: Sales, view: kpi, value: revenue, compare: [previous_period, previous_year], trend: 6}
  - {dataset: Sales, view: trend, value: revenue, trend: {periods: 12, by: month, type: bar}}
  - {dataset: Sales, view: chart, dimensions: ["date:month"], measures: [revenue, revenue_py], chart_type: bar}
  - {dataset: Sales, view: chart, dimensions: [customer], measures: [revenue], chart_type: pie}
  - {dataset: Sales, view: table, dimensions: [customer], measures: [revenue, orders, share]}
```

`report` va `dataset` birga yozilmaydi. Dataset KPI'sida trend bitta so'rov bilan (`date_field:by`). Dashbord davri
(`params: period`) hamma vidjetga beriladi.

## Nusxa manbalari (BI-1)

```yaml
kind: dataset
name: UnfSales
source: onec                        # onec | http | excel | script (nusxa) yoki query (jonli)
onec: {source: buh, object: AccumulationRegister_Продажи, filter: "...", order_by: "Recorder_Key"}
refresh: "0 6 * * *"                # reglament böyiça (onec, http); excel - fayl yuklaş, script - işlov
date_field: period
fields:                             # nusxa manbasida ustunlar e'lon qilinadi (turlar - odatdagi maydonlar kabi)
  - {name: period, type: timestamp, from: Period}
  - {name: client, type: ref, ref: Catalog.Counterparties, from: Контрагент_Key, lookup: onec}
  - {name: amount, type: decimal, precision: 18, scale: 2, from: Сумма}
measures:
  revenue: SUM(amount)
```

| Manba | Qayerdan | `from` |
|---|---|---|
| `onec` | mavjud OData ulanişi (`onec_sources`), barça sahifalar | 1C xossasi (`Сумма`, `Контрагент_Key`) |
| `http` | nomli manzil (`http_endpoints`, kalit sozlamada; `changes_data` belgilisi mumkin emas), `GET path`, `rows: data.items` | JSON yöli (`sum.value`) |
| `excel` | "Наборы данных" sahifasida yoki `POST .../refresh {file: {name, data}}` - .xlsx yoki .csv | sarlavha (yoki maydon nomi/sinonimi) |
| `script` | işlovda `dataset.put("Nom", [{ustun: qiymat}, ...])` | maydon nomi |

- Nusxa `bi_<nom>` jadvalida: har yangilaşda BITTA tranzaksiyada almaşadi (DROP + CREATE + yoziş). Biror qiymat mos
  kelmasa nusxa almaşmaydi - eski qoladi, xato holatda saqlanadi.
- Qiymatlar: decimal aniq (vergul ham, ming ajratgiç bo'şligi ham), float rad; sana RFC3339, `2006-01-02`,
  `02.01.2006`, 1C `0001-01-01` - NULL; GUID tekşiriladi, 1C bo'ş havolasi - NULL; matn uzunligi, enum.
- `lookup: onec` - 1C GUID IRMOQ maʼlumotnomasi elementiga (maʼlumotnomaning `onec: key` maydoni böyiça);
  topilmagani NULL va holatda `unmatched`.
- Holat: `GET /api/v1/bi/datasets[/{name}]` - `snapshot: {loaded_at, rows, ms, unmatched, error, error_at, stale}`.
  Ustunlar özgarsa (`stale`) yoki hali yuklanmagan bo'lsa so'rov 409 `no_snapshot`. Bir vaqtda bitta yangilaş
  (`bi_busy`). `POST .../refresh` - faqat admin; 500 000 qatorgaça, 10 daqiqa.
- So'rov tilida `Dataset.X`: nusxa - jadval (havolalar bo'ylab o'tiş ishlaydi: `u.client.title`), jonli -
  dataset so'rovi içki so'rov sifatida. Hisobot, konsol va boşqa dataset'lar shu bilan foydalanadi.
- Qator çeklovi: rolda `row_access: {datasets: {UnfSales: [{field: client, user_attr: client}]}}`. Qator
  çeklovi bor foydalanuvçi dataset'ni faqat shu dataset uçun qoidasi bo'lsa ko'radi (fail-closed).
- UI: "Система -> Наборы данных" (admin) - manba, holat, "Обновить", Excel/CSV yuklaş.

## Diagramma - alohida obyekt (BI-2)

```yaml
kind: chart                         # papka bi_charts/ (charts/ - hisoblar rejasi)
name: RevenueByClient
synonyms: {ru: "Выручка по покупателям"}
dataset: Sales
type: bar                           # bar line area combo pie donut table kpi progress gauge funnel treemap
dimensions: [customer]
measures:
  - revenue
  - {measure: orders, type: line, axis: right, labels: true}   # combo: har biri o'z turi, öng o'q, nuqta yozuvlari
filters: [{field: region, op: in, values: [North, South]}]      # doimiy filtr
sort: [{key: revenue, desc: true}]
limit: 20
hierarchy: [customer, "date:month"]  # drill-down: birinçisi = dimensions[0]
```

| Tur | Ölçov / ko'rsatkiç | Qo'şimça |
|---|---|---|
| bar, line, area, combo | kamida 1 ölçov | `stacked`, `y_label`, ko'rsatkiç `type`/`axis`/`labels` |
| pie, donut, funnel, treemap | aynan 1 va 1 | voronkada birinçi bosqiçga nisbatan foiz |
| table | ixtiyoriy | `bars: [ko'rsatkiç]` - ustun içida gistogramma |
| kpi | ölçovsiz, 1 ko'rsatkiç | `compare`, `trend`, `good`, `warn_at` (dashbord KPI'si bilan bir xil) |
| progress, gauge | ölçovsiz, 1 ko'rsatkiç | `target: {measure}` yoki `target: {value: "500000"}`; javobda `value`, `target`, `percent` |

- Dashbordda: `widgets: [{chart: RevenueByClient, title: ..., drill: Journal.X}]` - qolgani diagrammaning o'zida.
- `GET /api/v1/bi/charts/{name}/data?start&end&unit&path=North&path=2026-11`: `path` - drill yöli (ierarxiya
  darajalari qiymatlari). Oddiy ustun - tenglik filtri, sana bo'lagi (`2026-11`, `2026-Q4`, `2026`, kun/hafta) -
  `[boşi, oxiri)` oralig'i. Sana darajasida tartib xronologik. Javob hisobot shaklida + `chart`, `level`, `path`.
- `POST /api/v1/bi/charts/preview` - saqlanmagan spetsifikatsiya (JSON yoki YAML), faqat admin (BI-3 muharriri uçun).
- Huquq - dataset o'qiş (qator çeklovi ham); röyxat va `/metadata` `bi_charts` - faqat ruxsat etilganlar.

## Dasturda yasaş, slayserlar, to'r (BI-3)

- **Kim:** rolda `system: [bi_author]` - diagramma va dashbord yasaydi, o'zinikini tahrirlaydi va o'çiradi; administrator -
  hammasini. Yasovçi diagrammaga faqat o'qiş huquqi bor dataset'ni tanlaydi.
- **Qayerda:** bazada (`irmoq_settings`, kalit `bi_object/<chart|dashboard>/<Nom>`), yangi jadval yo'q. Spetsifikatsiya
  YAML kalitlari bilan bir xil JSON va sxemadagi kabi tekşiriladi. Nom sxemadagi shu turdagi obyekt bilan to'qnaşmaydi.
  `shared: false` - egasi (hisob, login matni emas) va administrator ko'radi, `true` - hamma (ma'lumot baribir dataset huquqi bilan).
- **Naşr:** administrator `POST /api/v1/bi/objects/{kind}/{name}/publish` - YAML fayl (`bi_charts/`, `dashboards/`;
  dashbord o'z diagrammalari bilan), sxema tekşiriladi va qayta yuklanadi (▶ bilan bir yöl), bazadagi yozuv o'çadi.
  Xatoda yozilgan fayllar qaytariladi. Konfigurator yoqilgan bo'lişi şart.
- **Bazadagi dashbordda** faqat `{chart: Nom}` vidjetlari (KPI - `type: kpi` diagramma).
- **Slayserlar:** `filters: [{field: customer, synonyms: {...}}]` - dataset ustuni (matn, havola, enum, butun son,
  bool). Qiymatlar `GET /api/v1/bi/datasets/{name}/values?field=` (huquq va qator çeklovi bilan), ko'p tanlov.
  Tanlov şu ustuni bor har vidjetga `in` bilan, ustuni yo'q vidjetga ta'sir qilmaydi.
- **Cross-filter:** ierarxiyasiz diagrammada ustun yoki bo'lakni bosiş boşqa vidjetlarni şu qiymat bilan filtrlaydi
  (o'zi o'zgarmaydi), yuqorida "Отбор: ... ✕". Ierarxiyali diagrammada bosiş - drill (BI-2).
- **Parametr:** ma'lumot so'rovlarida `filter=<ölçov>=<qiymat>` (takrorlanadi; sana bo'lagi `date:month=2026-11` -
  oraliq). Dataset KPI vidjeti ham qabul qiladi.
- **To'r:** vidjet `layout: {x, y, w, h}` (12 ustun, qator ~72px); biror vidjetda bo'lsa - hammasida. Telefonda bitta
  ustun. Muharrirda blokni suriş - joyi, burçak - ölçami; to'qnaşganlar pastga suriladi, bo'ş qatorlar yopiladi.
- **API:** `GET /api/v1/bi/catalog`, `GET|PUT|DELETE /api/v1/bi/objects/{kind}/{name}` (`{spec, shared, version}`,
  versiya mos kelmasa 409), `POST .../publish`, `GET /api/v1/bi/dashboards/{name}`. Işlatilayotgan diagrammani o'çiriş - 409.
- **UI:** "Система -> Каталог аналитики" (`#/bi`), `#/bi/chart/<nom|new>`, `#/bi/dash-edit/<nom|new>`, `#/bi/dash/<nom>`.

## Keyingi bosqiçlar

BI-4: PDF/PNG, obuna, ogohlantiriş, SI `create_chart`. Keyin: dataset'lar orasida boğlaniş (relations),
inkremental yangilaş, Konfigurator daraxtida dataset va diagramma.
