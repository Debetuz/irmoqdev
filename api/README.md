# `api` — IRMOQ: HTTP/JSON API (Bosqich E, 2026-09-09)

`AGENTS.md`da oldindan e'lon qilingan niyat — "bitta toza HTTP/JSON API,
sayt/Telegram bot esa shu API ustidagi yupqa klientlar" — amalga oshirildi.
Bu paket `metadata`, `storage/postgres`, `businesslogic`, `posting`,
`document` ustiga yupqa HTTP qobiq quradi: **yangi biznes qoida yo'q**,
faqat JSON⇄Go tarjimasi va routing.

To'liq dizayn qarorlari, cheklovlar va ularning sabablari —
[`doc.go`](doc.go) fayl boshidagi paket-darajali izohda (Go doc-izoh
konvensiyasi). Bu README — foydalanuvchi (endpoint'lardan foydalanuvchi
ishlab chiquvchi) uchun tezkor ma'lumotnoma.

## Ishga tushirish

```
go build -o irmoqapi ./cmd/irmoqapi
./irmoqapi -schema ./cmd/irmoqdemo/schema \
           -db "host=localhost user=irmoq password=irmoq dbname=irmoq sslmode=disable" \
           -addr :8080 \
           -apply-ddl   # FAQAT dastlabki o'rnatishda — DDL'ni bazaga qo'llaydi
```

Serversiz — bitta SQLite fayli bilan (2026-09-14, `storage/sqlite`):

```
go build -o irmoqapi ./cmd/irmoqapi
./irmoqapi -schema ./cmd/irmoqdemo/schema -backend sqlite -db irmoq.db -addr :8080 -apply-ddl
```

`-apply-ddl` idempotent EMAS (`CREATE TABLE`, `IF NOT EXISTS`siz) —
takroriy ishga tushirishlarda bermang (ikkala backend uchun ham).

## Idempotentlik kaliti (2026-12-01, B59)

Yozadigan so'rovni tarmoq uzilganda xavfsiz qayta yuborish uchun mijoz `Idempotency-Key: <matn>`
sarlavhasini beradi (1..255 ko'rinadigan ASCII belgi, masalan buyurtma raqami yoki UUID):

| Yo'l | Nima saqlanadi |
|---|---|
| `POST /api/v1/catalogs/{name}` | yaratilgan element javobi |
| `POST /api/v1/documents/{name}` | `{"id": ...}` |
| `/hs/<Servis>/...` | servis javobi (faqat yozuvi bo'lsa) |

- Kalit va javob asosiy yozuv bilan **bitta tranzaksiyada** `irmoq_idempotency` ga yoziladi.
- Shu kalit qayta kelsa - hech narsa yozilmaydi, avvalgi holat va tana qaytadi, sarlavha
  `Idempotent-Replayed: true`. Parallel ikki so'rov ham bitta yozuv beradi (ikkinchisining tranzaksiyasi
  bekor bo'ladi va u avvalgi javobni oladi).
- Shu kalit boshqa tana yoki boshqa yo'l bilan - 422 `idempotency_mismatch`.
- Takrorda ma'lumotnoma va hujjat javobi **hozirgi** huquqdan ötadi (O50): yaşirilgan maydonlar javobdan olinadi. Yozuv
  butunlay öçirilgan yoki hisob doirasidan çiqqan bölsa - 409 `idempotency_gone`: yozuv yaratilgan, sörov qayta
  bajarilmaydi, yangi kalit bilan qayta yubormang. Tahrirlangan, ötkazilgan yoki öçirişga belgilangan yozuvga birinçi
  javob qaytadi; hozirgi holatni `GET .../{id}` beradi.
- Muvaffaqiyatsiz so'rov (400, 409, 422) kalitni band qilmaydi - tuzatib qayta yuborish mumkin.
- Kalit foydalanuvchi bo'yicha alohida, 24 soat saqlanadi. Sarlavhasiz so'rov avvalgidek ishlaydi.

## Konfigurator — sxema muharriri (2026-09-18)

`GET /configurator` — `standalone`'dan ALOHIDA sahifa: YAML/Tengo fayllarni
brauzerda ko'rish/tahrirlash uchun DEV vositasi (buxgalterning yakuniy
runtime dasturi EMAS). Faqat `cmd/irmoqapi -schema <papka>` bilan ishlaydi
(haqiqiy disk papkasi kerak — `standalone`ning `go:embed` FS'i o'qish-uchun,
`Server.SchemaDir` bo'sh qoladi, API 501 qaytaradi).

- Chap panel — metadata daraxti (`GET /api/v1/configurator/tree`, allaqachon
  yuklangan `s.Reg`'dan), "Fayl yo'li…" kiritish maydoni (daraxtda
  ko'rinmaydigan `.tengo` fayllarni ochish uchun).
- O'ng tugma (Catalogs/Documents guruh sarlavhasida) — "+ Yangi
  Catalog/Document" (`POST /api/v1/configurator/catalogs|documents`,
  minimal ishlaydigan YAML yozadi, `metadata.LoadDir` bilan darhol
  tekshiradi — xato bo'lsa fayl bekor qilinadi).
  "Jamğariş registrlari" da - "+ Yangi registr" (`POST /api/v1/configurator/objects`, `kind: register`).
- Markaziy ish maydoni — tab'lar, har biri **Monaco Editor** (dastur içida: `ui/monaco/monaco.zip`,
  `GET /ui/monaco/{versiya}/...`, internet va Node/npm kerak emas; yangilaş tartibi - `ui/monaco/README.md`).
  YAML va içidagi Tengo skripti alohida böyaladi. `Ctrl+S`/"Saqlash" — `PUT /api/v1/configurator/file`.
- Kod muharriri qulayliklari (2026-12-26, `ui/configurator_code.js`): yozayotganda tekşiriş (xato qatorning özida va
  "Muammolar" panelida), maydon nomlarini taklif qiliş (`header.`, `movements.Stock.add({`, `ref:`), F12 - taʼrifga ötiş,
  "Testlar" oynasi. Server: `POST /configurator/check`, `GET /configurator/tests`, `POST /configurator/tests/{name}/run`
  (`configurator_check.go`), kompilyatsiya - `internal/schemacheck`. Skript turi böyiça bor nomlar
  bilan (`where`: {kind, name, parent, key, source} - faylsiz skriptning joyi).
- Köriniş (2026-12-26): `ui/configurator_view.js` - mavzu (`irmoq_theme`, `html[data-theme]`) va panel ölçamlari (`irmoq_cfg_layout`);
  `ui/configurator_relations.js` - obyektlar boğlanişi, server: `GET /configurator/relations` (`configurator_relations.go`);
  `ui/configurator_query.js` - sörov konstruktori, manba röyxati `GET /query/schema`, sinov `POST /query`.
- Forma dizayneri qulayliklari (2026-12-26, `ui/configurator_forms.js`; jonli köriniş tomoni - `ui/app.js`, `wireFormDesign`):
  suriş, kenglik, nusxa/qöyiş, şablonlar, ekran ölçami, `on_change` kodi. Xabarlar: `irmoq-form-move`, `-drop`, `-width`.
- "Skriptlar" vkladkasi (2027-01-01, `ui/configurator_scripts.js`, `configurator_scripts.go`): `GET /configurator/scripts/{kind}/{name}` - obyektdagi
  hamma skript joyi (`path`, `context`, `code`; böş hodisalar `schemacheck.Hooks` dan), `PUT` `{changes: [{path, old, code}]}` - faqat
  skript qatorlari almaşadi (`internal/yamlscript`), `old` fayldagidan farq qilsa 409. `module` - obyekt moduli (`modules/<obyekt>.tengo`) va import joylari (`schemacheck.ModuleUses`).
- Bosma şaklni köriş (2027-01-01, `print_preview.go`): `POST /configurator/print-preview/{kind}/{name}/{id}?lang=&format=view|pdf|xlsx` `{form, user?}` - saqlanmagan
  şakl haqiqiy yozuv bilan; `user` - öşa foydalanuvçining öqiş huquqi, `row_access` va yaşirin maydonlari bilan. Yozuvni hamma şakl turi `printSource` dan oladi.
- Bosma şakl fayli (2027-01-01, `configurator_assets.go`): `POST /configurator/assets?path=templates/logo.png` - tana fayl mazmuni (.png, .jpg, .xlsx, 5 MB gaça),
  javob `{path}`. Bor fayl almaştirilmaydi: nomi band, mazmuni boşqa bölsa `_2` qöşiladi. `GET` şu manzilda faylni qaytaradi.
- Excel blankdan maket (2027-01-01): `POST /configurator/print-layout/{kind}/{name}` `{template}` - javob `{layout, notes: [{code, cells}]}`, heç narsa yozilmaydi
  (`internal/xlsx/blank.go`, `internal/printdoc/fromblank.go`).
- Obyekt amallari va qidiruv (2026-12-26, `ui/configurator_tools.js`, `configurator_refs.go`, `internal/schemarefs`):
  `GET .../objects/{kind}/{name}/usages`, `POST .../copy`, `POST .../rename`, `DELETE .../objects/{kind}/{name}`,
  `GET /configurator/files` (Ctrl+P), `GET /configurator/search` (Ctrl+Shift+F). Yozuvi bor obyekt nomi - 409 `has_data`.
- O'ng panel — tanlangan obyektning maydonlari (`GET /api/v1/metadata`dan,
  faqat o'qish).
- Yozilgan o'zgarish DARHOL kuchga KIRMAYDI (`s.Reg` jarayon boshida bir
  marta yuklanadi) — dastur qayta yig'ilishi/ishga tushirilishi kerak
  (`standalone`dagi mavjud konvensiyaning davomi).
- Forma dizayneri (2026-09-18): tanlangan Catalog/Document uchun "Forma
  dizayneri" tugmasi — sarlavha maydonlarini guruhlarga (sarlavha, 1-4
  ustun) drag-and-drop yoki tugmalar bilan joylashtirish, tabel qismi
  ustunlari tartibi. Natija shu obyekt YAML'ining `form:` bo'limiga
  yoziladi (`GET/PUT/DELETE /api/v1/configurator/{catalogs|documents}/{name}/form`,
  YAML tahriri serverda — yaml.Node, faylning qolgan qismi saqlanadi).
  Runtime UI `form:` bo'lsa guruhlab chizadi, bo'lmasa avvalgi flat ko'rinish.

## Hisobotlar (2026-09-18)

`kind: report` (`reports/*.yaml`) — bazada saqlanmaydigan, faqat o'qiydigan
ta'rif: `source: Register.Stock`, `columns`, `group_by`, `totals`, `sort`,
`format` (shartli formatlash: `field/op/value/style`). `GET
/api/v1/reports/{name}?<maydon>=<qiymat>` — teng-filtrli bajarish; javob:
`columns`, `rows[{cells, styles}]`, `totals`, `source_rows`. Guruhlash va
decimal yig'ish Go'da (aniq, shopspring), o'chirishga belgilanganlar
chiqmaydi, 100000 qatordan ortiq manba - aniq xato. Guruhlangan registr
hisobotida çegara yöq: yiğindi bazada hisoblanadi (`reports_group.go`). `/api/v1/metadata`
`reports` ro'yxatini beradi; UI'da "Hisobotlar" menyusi.

## Interfeys tillari (2026-09-19)

`GET /api/v1/i18n` — tillar va standart til; `GET /api/v1/i18n/<til>.json` —
katalog (yadro + sxema papkasidagi `i18n/<til>.json` paketi, paket kalitlari
ustun). Yadro: `en` (manba), `ru`, `uz-Cyrl`, `uz-Latn` (yangi alifbo). Standart
til `-lang` (irmoqapi, standalone .exe, Launcher'dagi "Til") yoki `IRMOQ_LANG`,
bo'lmasa `ru`. UI: yuqori o'ngdagi tanlagich (localStorage `irmoq_lang`).

### Sinonimlar (`synonyms:`, 2026-09-19)

Ko'rinadigan nomlar sxemada: `synonyms: {ru: "Продажа", uz-Latn: "Sotuv", en: "Sale"}` — ma'lumotnoma, hujjat, registr, hisoblar rejasi, hisobot, dashbord va maydonlarda; hujjatning tabel qismlari uchun `section_synonyms: {rows: {...}}`. `GET /api/v1/metadata` va hisobot natijasi `synonyms` beradi (yo'q bo'lsa `null`). UI (`lbl()`): tanlangan til -> `en` -> `title` -> identifikator. Identifikatorlar, API yo'llari va Tengo hech qachon tarjima qilinmaydi. Enum qiymatlari — maydonda `value_synonyms: {<qiymat>: {...}}`, hujjat holatlari — `state_synonyms: {<holat>: {...}}` (kalitlar `values`/`states`da bo'lishi shart); `/metadata`da `value_synonyms` / `state_synonyms`, UI (`valLbl()`) tanlov ro'yxatida va jadvalda ko'rsatadi. Test: `api/synonyms_test.go`, `metadata/synonyms_test.go`.

## Tartib yo'nalishi va UI sahifalash (2026-09-19)

Ro'yxat so'rovlarida `order=asc|desc` (standart asc; ro'yxatning o'z to'liq tartibini teskarilaydi —
`storage.Query.OrderDesc`, ikkala backend). Shu nomdagi (`order`, `limit`, `offset`, `include_deleted`)
maydonni query-filtr sifatida ishlatib bo'lmaydi. UI ma'lumotnoma, hujjat va provodka jurnali
ro'yxatlarini 50 tadan sahifalaydi (`limit=51&offset=..&order=desc` — ortiqcha qator "keyingi bor"
belgisi); registr harakatlari va ma'lumot registri hali bir so'rovda (registr "joriy qoldig'i" harakatlar
kalitlaridan qurilgani uchun sahifalash uni buzardi).

## Registr qoldiqlari ro'yxati (2026-09-19)

`GET /api/v1/registers/{name}/balances?limit=N&offset=M&as_of=<RFC3339>&hide_zero=true&resources=a,b&<o'lchov>=<qiymat>` —
registrning "barcha qoldiqlari", o'lchov kalitlari bo'yicha SAHIFALANGAN (1C: Остатки). Tartib — o'lchovlar.
Javob: `[{"key": {o'lchov: qiymat}, "resources": {resurs: decimal matn}}]`. `POST .../balances` (kalitlarni
chaqiruvchi beradi) bilan BIR generator (storage `balanceSQL`) — natijalar har doim bir xil. UI registr sahifasida
"Joriy qoldiq" shu endpoint'dan (50 tadan, nol qoldiq yashirin), harakatlar ro'yxatidan mustaqil sahifalanadi.

## Hujjat bosqichi (2026-09-19)

`POST /api/v1/documents/{name}/{id}/state {"state": "approved"}` — `Document.states` dagi holatni
o'zgartiradi (204). O'tish grafigi YO'Q (2026-08-21 qarori) — har qanday e'lon qilingan holatga
o'tish mumkin, o'tkazilgan hujjatda ham; noma'lum holat/`states`siz hujjat — 400, o'chirishga
belgilangan hujjat — 409 `marked_for_deletion`. UI hujjat sahifasida "Bosqich" tanlagichi.

## Xato kodlari (2026-09-19)

Xato javobi: `{"error": "<matn>", "code": "<kod>", "detail": ...}`. `error` matni Go kodida
o'zbek lotinida qotirilgan (o'zgarmadi — mavjud mijozlar buzilmaydi), `code` esa barqaror:
`not_found`, `duplicate`, `stale_state`, `append_only`, `recorder_only`, `predefined_account`,
`account_code_exists`, `already_posted`, `marked_for_deletion`, `not_posted`, `later_document`,
`insufficient_stock`, `rejected` (skriptning `reject()`i — matn muallifniki), `configurator_disabled`,
`cross_origin`, `chart_marks` (0.67: balansdan taşqari belgi mavjud provodkalarga zid, sxema qöllanmadi), `reload_unfinished` (0.67: yangi
sxema qabul qilindi, oxirgi qadamlar qoldi - ▶ yana bosiladi), `invalid_request` (boshqa hammasi). Töliq röyxat - `errorCodes`. Yangi kod: `classify` (api/response.go) + `errorCodes` + 4 katalog
(`api/i18n_test.go` mosligini tekshiradi).

`info` (0.58, `api/errinfo.go`) - sababning tuzilgan maʼlumoti, `error` va `code` özgarmagan: `shortage {register,
dims [{name, value}], resource, missing}` (birinçisi), bittadan köp bölsa yana `shortages [...]` (100 tagaça) va
`shortages_total`, `field {group, object, section, row, field, reason, max}` (`reason`: `required`,
`invalid`, `too_long`, `bad_ref`; `row` 1 dan), `document {name, id, number, date}` (tösiq bölgan keyingi hujjat),
`lock_date`, `lock_by_role`, `role_early`, `doc_date`, `entry_date` (hisob-kitob yozuvi röyxatga olingan kun, 0.63.4), `sequence_from`, `account_code`, `line`, `column`, `credential`, `commit` (ötkazilgan hujjat tahriri, COMMIT javobi kelmagan: `rolled_back` - 503, yozilmagan, takrorlaş xavfsiz; `unknown` - 500, nomaʼlum, hujjatni qayta oçib tekşiriş kerak; 0.63), `edit` (tahrir yozilmadi, nima qiliş kerak: `retry_or_unpost` - keyinroq
takrorlaş, bölmasa bekor qiliş, özgartiriş va qayta ötkaziş; `unpost_first` - taşqi tizim tasdig'i yöq, faqat şu yöl; 0.63), `denied` (403: hujjat
amali `post` | `unpost` | `edit_posted` | `backdate` - şu huquq yöq, 0.59). Foydalanuvçi köra
olmaydigan registr, maydon va hujjat haqida `info` da heç narsa yöq; `restricted: true` - bir qismi yopiq: `error`
faqat köradigan qismidan tuzilgan yoki umumiy matn (töliği xatolar jurnalida). Qayta ötkaziş (`late`, `failed_list`), import qatorlari (`cause`) va fon vazifalarida ham şu maydonlar.
Interfeys xabarni `explainError` (`api/ui/app.js`) da tuzadi, texnik matn va kod «Batafsil» ostida.

## Hisobot konstruktori (2026-09-18)

Konfigurator: hisobot tanlanganda "Hisobot konstruktori" (yoki "Reports" guruhida
o'ng tugma -> "+ Yangi Report"). `GET/PUT/DELETE /api/v1/configurator/reports/{nom}`
— strukturalangan JSON, YAML'ni server tuzadi va sxemani tekshiradi.

## Dashbord (2026-09-18)

`kind: dashboard` (`dashboards/*.yaml`): vidjetlar ro'yxati, har biri mavjud
hisobotga havola qiladi (`view: table | chart | total`). Hisoblash yo'q —
UI har vidjet uchun `GET /api/v1/reports/{name}` chaqiradi. `/metadata` ->
`dashboards`.

## Bosma shakllar (2026-09-18)

Hujjat yoki maʼlumotnoma YAML'ida `print_forms:` (`name`, `title`, `heading` — `{maydon}` /
`{number}` o'rinbosarlari bilan, `fields`, `sections`, `footer`). UI'da
saqlangan hujjatda "Chop etish: ..." tugmasi A4 varaqni ochadi; chop etish/PDF
— brauzerdan. HTML shablon yo'q (XSS yuzasi). `/metadata` ->
`documents[].print_forms`, `catalogs[].print_forms`. Marşrutlar ikkalasida bir xil:
`/{documents|catalogs}/{name}/{id}/print...` (`print_source.go`).

Maketli şakl (`layout`, 2027-01-01): server varaqni sahifalarga bölib beradi (`internal/printdoc`: matn qatorlari, qator balandligi, takrorlangan
şapka, kiçraytirilgan rasmlar), brauzer (`app.js` `sheetView`) va PDF öşa qutilarni çizadi. `GET /ui/print-font/{name}` - varaq şrifti.

## Veb-interfeys (2026-09-14)

Brauzerda bazaviy manzil (`http://127.0.0.1:8080/`) — dasturga o'rnatilgan
oddiy interfeys (`ui/`, `ui.go`): menyu, spravochnik va hujjat formalari
(tabel qismlari bilan), "Saqlash va o'tkazish" / "O'tkazishni bekor qilish",
hujjat harakatlari, registr qoldig'i va harakatlari, ma'lumot registri
(slice-last, yozish), hisoblar rejasi, provodkalar. Hammasi
`GET /api/v1/metadata`dan avtomatik quriladi — sxemaga yangi obyekt
qo'shilganda interfeysni o'zgartirish kerak emas. Build bosqichi va tashqi
JS kutubxonasi yo'q.

Endpoint'lar ro'yxati (JSON) — `GET /api/v1`. Sxemadagi obyekt nomlari —
`/api/v1/schema`, maydon ta'riflari bilan — `/api/v1/metadata`.

Brauzer boshqa manbadan (boshqa sayt yoki shu kompyuterdagi boshqa port)
yuborgan o'zgartiruvchi so'rov (POST/PUT) — **403** (CSRF himoyasi,
`sameOriginMiddleware`). curl va boshqa brauzer bo'lmagan mijozlarga ta'sir
qilmaydi.

## Qamrov: har `kind:` API'da qayerda (2027-01-02)

Yuklagiç taniydigan hamma tur şu yerda. Röyxat va endpoint'lar kod bilan `TestReadme_KindTable` da soliştiriladi: yangi tur
qöşilsa, şu jadvalga ham qator yoziladi. Yöllar `/api/v1` ga nisbatan; hammasi `GET /api/v1` da va `/api/v1/openapi.json` da.

| Tur | Endpoint'lar | Nima |
|---|---|---|
| `catalog` | `GET /catalogs/{name}`, `POST /catalogs/{name}`, `GET /catalogs/{name}/{id}`, `PUT /catalogs/{name}/{id}`, `POST /catalogs/{name}/{id}/deletion-mark` | Töliq CRUD; jismoniy öçiriş faqat savatdan |
| `document` | `GET /documents/{name}`, `POST /documents/{name}`, `GET /documents/{name}/{id}`, `PUT /documents/{name}/{id}`, `POST /documents/{name}/{id}/post`, `POST /documents/{name}/{id}/unpost`, `POST /documents/{name}/{id}/deletion-mark` | Töliq hayot sikli; röyxat faqat sarlavhalar, `?posted=true&<maydon>=...&limit&offset` |
| `register` | `GET /registers/{name}`, `GET /registers/{name}/balances`, `POST /registers/{name}/balances`, `GET /registers/{name}/turnover`, `GET /registers/{name}/period-turnover` | Faqat öqiş: harakatni hujjat ötkazişi yozadi |
| `information_register` | `GET /info-registers/{name}`, `POST /info-registers/{name}`, `POST /info-registers/{name}/slice-last`, `GET /info-registers/{name}/audit` | Davriy - yangi qator (bir xil davr va ölçov - 409), davriy emas - UPSERT; `recorder: true` li registrga faqat hujjat yozadi (POST - 409), `?recorder_id=` filtri bor; `audit` - `audit_trail: true` bölsa |
| `chart_of_accounts` | `GET /charts/{name}`, `POST /charts/{name}`, `GET /charts/{name}/{account}`, `PUT /charts/{name}/{account}` | Hisoblar bazadan; oldindan belgilangani sxemada özgaradi |
| `accounting_register` | `GET /ledgers/{name}`, `POST /ledgers/{name}/balances`, `POST /ledgers/{name}/turnover` | Faqat öqiş: provodkani hujjat ötkazişi yozadi |
| `task` | `GET /tasks/{name}`, `POST /tasks/{name}`, `GET /tasks/{name}/{id}`, `PUT /tasks/{name}/{id}`, `POST /tasks/{name}/{id}/complete` | Içki topşiriq |
| `processor` | `POST /processors/{name}/run` | Işlov skripti |
| `calculation_register` | `GET /calc-registers/{name}`, `GET /calc-registers/{name}/effective`, `GET /calc-registers/{name}/base`, `POST /calc-registers/{name}/evaluate`, `POST /calc-registers/{name}/recalculate` | Yozuvni hujjat ötkazişi yozadi |
| `chart_of_accounts_mapping` | `GET /chart-mappings/{name}`, `GET /chart-mappings/{name}/translate`, `POST /chart-mappings/{name}/materialize` | Hisoblar rejasini boşqasiga ögiriş |
| `report` | `GET /reports/{name}`, `POST /reports/{name}/export` | Hisobot, fayl fonda tayyorlanadi |
| `dashboard` | `GET /dashboards/{name}/widgets/{i}`, `GET /bi/dashboards/{name}` | Vidjet maʼlumoti |
| `chart` | `GET /bi/charts`, `GET /bi/charts/{name}`, `GET /bi/charts/{name}/data` | Diagramma (`docs/bi.md`) |
| `dataset` | `GET /bi/datasets`, `GET /bi/datasets/{name}`, `POST /bi/datasets/{name}/query` | Maʼlumot töplami (`docs/bi.md`) |
| `http_service` | `/hs/{service}`, `/hs/{service}/{rest...}` | Taşqi sayt uçun manzil, javobni skript beradi |
| `exchange_plan` | `GET /exchange`, `GET /exchange/{plan}/nodes/{code}/export`, `POST /exchange/{plan}/nodes/{code}/import`, `POST /exchange/{plan}/nodes/{code}/sync` | Bazalar orasida almaşinuv |
| `scheduled_job` | `GET /jobs`, `GET /jobs/{name}`, `PUT /jobs/{name}`, `POST /jobs/{name}/run` | Jadval böyiça iş |
| `constants` | `GET /constants`, `PUT /constants` | Hamma konstanta bitta röyxatda |
| `app` | `GET /app/{kind}` | Logotip va belgi; qolgan sozlamalar `GET /metadata` da |
| `role` | `GET /roles` | Huquqlar; foydalanuvçilar - `GET /users` |
| `journal`, `subsystem`, `chart_of_characteristics`, `chart_of_calculations`, `subconto_type` | `GET /metadata` | Öz endpoint'i yöq: jurnal hujjat röyxatlaridan yiğiladi, bölim menyuda, qolganlari maydon va registr qoidasi |
| `document_extension`, `update_handler`, `package`, `app_edition` | yöq | Yuklaşda yoki yangilaşda işlaydi: hujjatga qöşimça, yangilaş işlovçisi, paket va naşr tavsifi |

### Ma'lumot registri (2026-09-14)

```
POST /api/v1/info-registers/Prices
{"item": "01a...", "period": "2026-09-01T00:00:00Z", "price": "10.5"}
→ 201 {"item": "01a...", "period": "2026-09-01T00:00:00Z", "price": "10.50", ...}

POST /api/v1/info-registers/Prices/slice-last
{"keys": [{"item": "01a..."}], "as_of": "2026-09-06T00:00:00Z"}   # ikkalasi ham ixtiyoriy
→ 200 [{"item": "01a...", "period": "2026-09-01T00:00:00Z", "price": "10.50", ...}]

POST /api/v1/info-registers/ItemWarehouse        (periodic: false)
{"item": "01a...", "warehouse": "W2"}
→ 200 (UPSERT — mavjud qator yangilanadi)
```

Barcha javoblar — JSON. Xato — har doim `{"error": "..."}`, HTTP status
kod `response.go`dagi `statusFor()` orqali xaritalanadi:

| Status | Qachon |
|---|---|
| 404 | `storage.ErrNotFound` (noma'lum obyekt/id) |
| 409 | `storage.ErrDuplicate`/`ErrStaleState`/`ErrAppendOnly`; hujjat holati ziddiyatlari (2026-09-14): qayta Post (`posting.ErrAlreadyPosted`), o'chirishga belgilangan hujjatni Post (`posting.ErrMarkedForDeletion`, 2026-09-18), o'tkazilgan hujjatni PUT (`document.ErrAlreadyPosted`), o'tkazilmaganini Unpost (`document.ErrNotPosted`), keyingi hujjat bloklagan Unpost (`document.ErrLaterDocumentExists`) |
| 422 | Business qoida: `storage.ErrInsufficientStock`, skriptning `reject(msg)`i (`businesslogic.ErrRejected`, 2026-09-14). 2026-09-16'dan `reject`da `error` — faqat skript xabari (foydalanuvchiga), to'liq ichki zanjir — `detail` |
| 400 | Qolgan hammasi — validatsiya, skript xatosi/bug'i |

## Misollar

### Catalog yaratish va o'qish

```
POST /api/v1/catalogs/Items
{"title": "Noutbuk"}
→ 201 {"id": "01a...", "title": "Noutbuk", "version": 1, ...}

GET /api/v1/catalogs/Items/01a...
→ 200 {"id": "01a...", "title": "Noutbuk", ...}

GET /api/v1/catalogs/Items?title=Noutbuk&limit=10
→ 200 [{"id": "01a...", ...}]

PUT /api/v1/catalogs/Items/01a...
{"title": "Noutbuk (yangi)", "version": 1}
→ 204   (optimistic concurrency — "version" MAJBURIY, avval GET orqali olinadi)
```

### Hujjat: yaratish → o'tkazish → bekor qilish

```
POST /api/v1/documents/Sale
{"header": {"customer": "..."}, "sections": {"rows": [{"item": "...", "quantity": "2.500", "price": "10.00"}]}}
→ 201 {"id": "01a..."}

POST /api/v1/documents/Sale/01a.../post
{
  "period": "2026-09-09T00:00:00Z",
  "prefetch": [
    {"register": "Stock", "resources": ["quantity"], "keys": [{"item": "..."}]}
  ]
}
→ 200 {"movements": [...], "entries": [...], "records": [...], "attempts": 1, "operative": false}

Hujjat ötdi, lekin öz sanasida qoldiq yetmagan bölsa (0.59, sanasi bugun bölmagan hujjat, `non_negative` registr) - javobda
yana: "warnings": [{"code": "past_shortage", "info": {"shortage": {"register", "dims", "resource", "missing"}}}]
Registr foydalanuvçiga körinmasa "info": {"restricted": true}. `.../repost` javobida va işlov natijasining `items[]` da ham.
Tahrir yoki bekor qiliş kirimni olib qöyib, oldingi sanalarda minus paydo qilsa - kod "past_negative", "shortage" da yana
"at": minus boşlangan payt, RFC3339 (0.63.2).

POST /api/v1/documents/Sale/01a.../unpost
→ 204, ogohlantiriş bölsa 200 {"warnings": [...]}. `POST .../deletion-mark` ham şunday.
```

Qoralamani saqlaş: `PUT /api/v1/documents/Sale/01a... {"header", "sections", "version"?}`. `version` (GET dagi) berilsa javob
`200 {"version": <yangisi>}`, orada boşqa odam saqlagan bölsa 409 `stale_state`; berilmasa tekşirilmaydi, javob 204 (0.59).

"Hozir falonçi tahrirlamoqda" (0.59): `POST /api/v1/documents/Sale/01a.../editing {"state": "open" | "edit" | "leave"}`,
`X-Irmoq-Client` sarlavhasi şart → `200 {"editors": [{"user", "self", "since"}], "rev"}`. Keyingi özgarişlar SSE `editing`
hodisasida (`GET /api/v1/events`, şu sarlavha bilan). Bu ogohlantiriş, blokirovka emas (`api/editing.go`).

**`period` va `prefetch` NEGA so'rov tanasida talab qilinadi:**
`posting.Input`ning o'zida (posting/post.go) ATAYLAB shunday — metadata
darajasida "qaysi header maydon sanani bildiradi" degan construct hali
yo'q, shuning uchun HTTP qatlami buni O'ZI chiqarib ololmaydi. Bu — mavjud
shartnomani sodiq aks ettirish, yangi cheklov emas.

**Operativ o'tkazish va qoldiq nazorati (2026-09-16):** `period`ning
kun-oy-yili serverning bugungi kuni bilan bir xil bo'lsa — operativ (1C
mantiqi; sana "devor soati" sifatida solishtiriladi, UI shunday yuboradi).
Skript buni `operative` sifatida oladi va joriy qoldiqni
`balances.<Registr>.get(dims)` bilan o'qiydi (demo: `cmd/irmoqdemo/schema/
documents/sale.yaml`). `prefetch` endi ixtiyoriy — skript o'zi so'raydi.
Qoldiq yetmasa: `422 {"error": "qoldiq yetarli emas: omborda 3, kerak 5",
"detail": "posting: Sale: ..."}`.

### Registr balansi

```
POST /api/v1/registers/Stock/balances
{"resources": ["quantity"], "keys": [{"item": "..."}], "as_of": "2026-09-09T00:00:00Z"}
→ 200 [{"key": {"item": "..."}, "resources": {"quantity": "5.000"}, "found": true}]
```

### Ledger balansi (aylanma-saldo, 2026-09-09)

```
POST /api/v1/ledgers/JournalEntry/balances
{"resources": ["amount"], "accounts": ["acc_cash", "acc_expense"], "as_of": "2026-09-09T00:00:00Z"}
→ 200 [
  {"account": "acc_cash", "debit": {"amount": "150000.00"}, "credit": {"amount": "0"}, "net": {"amount": "150000.00"}, "found": true},
  {"account": "acc_expense", "debit": {"amount": "0"}, "credit": {"amount": "150000.00"}, "net": {"amount": "-150000.00"}, "found": true}
]
```

`accounts` — hisobning SXEMA-darajasidagi NOMI (masalan `"acc_cash"`,
`charts.go`dagi `GET /charts/{name}/{account}` bilan bir xil konvensiya),
UUID EMAS — mijoz hisob UUID'sini o'zi hisoblashi shart emas. `net` — SQL
NUMERIC ayirish orqali (Debit − Kredit) hisoblanadi, batafsil sabab:
`storage/README.md`, "BatchGetLedgerBalances". Topilmagan hisob uchun
`found: false`, `debit`/`credit`/`net` bo'sh xarita — "provodka bo'lmagan"
bilan "qoldiq nolga teng"ni farqlash (registr balansi bilan bir xil
semantika).

## Muhim: JSON son VS JSON matn (decimal maydonlar)

`AGENTS.md` rule 1 ("float64 QABUL QILINMAYDI") HTTP chegarasida ham amal
qiladi: `decimal` turidagi maydon HAR DOIM JSON MATN sifatida berilishi
SHART (`"123.45"`), JSON SON sifatida EMAS (`123.45`) — ikkinchisi
`coerce.go`dagi `coerceValue` tomonidan ATAYLAB rad etiladi, aks holda
mijoz allaqachon JSON marshal qilishdan OLDIN IEEE-754 aniqlik yo'qotgan
bo'lishi mumkin edi va buni Go darajasida keyin ushlab bo'lmaydi.

`int` maydonlar esa aksincha — JSON SON sifatida berilishi kerak.

## Hisoblar rejasi — 1C modeli: oldindan belgilangan + dasturda qo'shilgan (2026-09-18)

`GET /charts/{name}` endi BAZADAN o'qiydi va ikki tur hisobni birga beradi
(`"predefined": true|false`, `parent_code`, `version`).

```
POST /api/v1/charts/Main
{"code": "9430", "title": "Boshqa xarajatlar", "parent": "9400", "required_subconto": []}
-> 201 (yangi hisob, "predefined": false, "name": "")

PUT /api/v1/charts/Main/9430   {"title": "...", "is_active": false, "version": 1}
-> 200
```

- `parent` — faqat GURUH hisob (nom, kod yoki ID); barg ostiga — 400.
- Takroriy kod — 409; noma'lum subkonto turi — 400.
- Oldindan belgilangan hisobni tahrirlash — 409 (sxemada o'zgartiriladi).
- `off_balance` - balansdan taşqari hisob (0.67): guruh ostida har doim guruhniki, ildizda sörovdan olinadi. Rejada
  sxemadan birorta bunday hisob bölmasa - 400.
- `GET /charts/{name}/{account}` va ledger balansidagi `accounts` —
  nom, kod yoki ID qabul qiladi.
- Hujjat maydoni `ref: ChartOfAccounts.Main` — qiymati hisob ID'si; skript
  `debit: header.account` deb yozadi.

## Buxgalteriya UI va `/metadata`dagi `subconto_types` (2026-09-18)

`GET /api/v1/metadata` endi `subconto_types` ro'yxatini ham beradi: har tur
uchun `refs` — qaysi spravochnik/hujjatlarga havola bo'la olishi
(`[{"kind": "catalog", "name": "Counterparties"}]`). UI shu orqali
provodkadagi subkonto UUID'ini spravochnikdagi nomga aylantiradi.
Aylanma-saldo sahifasi (`#/ledgerbalance/<Registr>`) `POST /ledgers/{name}/balances`
orqali Debet/Kredit aylanma va Saldo Dt/Kt ni ko'rsatadi — yangi endpoint yo'q.
Hisoblar rejasida (`#/chart/<Reja>`) faqat hisoblar ro'yxati va shu sahifaga tugma (2026-12-29).

## O'chirish belgisi (2026-09-18)

1C'dagi "пометка удаления" — JISMONIY o'chirish emas, qaytariladigan belgi
(`deleted=true`); havola qilgan yozuvlar buzilmaydi.

```
POST /api/v1/catalogs/Units/01a.../deletion-mark     {"deleted": true}
-> 200 (yangilangan element, "deleted": true)
POST /api/v1/documents/Receipt/01a.../deletion-mark  {"deleted": true}
-> 204
```

- `deleted` maydoni MAJBURIY (bo'sh tana — 400); takroriy chaqiruv xato emas.
- `posted` (hujjatda, ixtiyoriy) - mijoz körib turgan holat. `false` berilgan, hujjat esa bu orada ötkazilgan bölsa - 409
  `stale_state`: belgilaş boşqa odam ötkazgan hujjatni bildirmay bekor qilmaydi.
- O'tkazilgan hujjat belgilanganda 1C'dagidek AVVAL o'tkazishdan chiqariladi
  (bitta tranzaksiyada). Keyingi hujjat bloklasa — 409, hech narsa
  o'zgarmaydi.
- Belgilangan hujjatni o'tkazib bo'lmaydi — `POST .../post` 409.
- Ro'yxatlar (`GET /catalogs/{name}`, `GET /documents/{name}`) standart holda
  belgilanganlarni qaytarmaydi; `?include_deleted=true` — hammasi. O'chirish
  belgisi yo'q ro'yxatlarda (registr, ledger) bu parametr — 400.
- Belgilanganlarni bazadan butunlay öçiriş (1C'dagi "Удаление помеченных
  объектов") - savat: `GET /trash`, `POST /trash/delete`, faqat administrator,
  havolalar tekşiruvi bilan.

## Hujjat raqami (2026-09-17)

Sxemada `numbering:` e'lon qilingan hujjatlarda `number` — javobning
sarlavha qismida (`GET /documents/{name}/{id}` va ro'yxatda) qaytadi va
`?number=...` bo'yicha filtrlash mumkin. Uni SO'ROVDA berib bo'lmaydi
(engine to'ldiradi) — `POST`da `"number"` yuborilsa 400.
`POST /documents/{name}` javobi o'zgarmadi (`{"id": ...}`) — raqamni
mijoz keyingi `GET` bilan oladi (UI ham shunday qiladi).
`GET /api/v1/metadata` har hujjat uchun `"numbered": true|false` beradi —
UI shunga qarab "Raqam" ustunini ko'rsatadi.

## Pagination (2026-09-14)

Barcha ro'yxat endpoint'lari (`GET /catalogs/{name}`, `/registers/{name}`,
`/ledgers/{name}`) `limit` va `offset` query-parametrlarini qabul qiladi:

```
GET /api/v1/catalogs/Items?limit=50&offset=0     → 1-sahifa
GET /api/v1/catalogs/Items?limit=50&offset=50    → 2-sahifa
GET /api/v1/catalogs/Items?limit=50&offset=5000  → 200 []   (oxiridan keyin — bo'sh massiv)
GET /api/v1/catalogs/Items?offset=-1             → 400
```

- Javob — hamon oddiy JSON massiv. Oxirgi sahifa: qaytgan elementlar soni
  `limit`dan kam.
- Tartib doim barqaror va unikal: catalog — `id` (UUIDv7, ya'ni yaratilish
  tartibi), registr/ledger — `period`, so'ng `id`.
- `limit`siz `offset` ham ruxsat etilgan (qolgan hamma qatorlar).
- Offset asosida — sahifalar orasida yangi yozuv qo'shilsa elementlar
  siljishi mumkin. Nega cursor emas: `doc.go`, "Pagination".

## Nega tashqi router yo'q

Go standart kutubxonasi (`net/http`, Go 1.22+dagi `"METOD /yo'l/{param}"`
pattern) yetarli — va bu tanlov emas, balki QATTIQ texnik cheklov: bu
sessiyada yangi Go modulini (masalan biror router kutubxonasi) tarmoq
orqali yuklab bo'lmaydi (`storage/sqlite/README.md`da SINAB TASDIQLANGAN
bilan bir xil cheklov). Batafsil: `doc.go`.

## Testlar

`api_integration_test.go` — haqiqiy PostgreSQL'ga qarshi (
`IRMOQ_TEST_DATABASE_URL`), `httptest.NewServer` orqali HAQIQIY HTTP
so'rovlar bilan: Catalog CRUD (yaratish, o'qish, ro'yxat, tahrirlash,
eskirgan `version` bilan 409), noma'lum catalog/document → 404,
ChartOfAccounts o'qish, va eng muhimi —
**`TestIntegration_DocumentFullLifecycle`**: bitta hujjat orqali
API'ning BUTUN qamrovini (Catalog → Document Create/Get → Post
[registr VA ledger'ga BIR VAQTDA] → Register Find/Balances → Ledger
Find/Balances → Unpost → BARCHA balanslar Unpost'dan keyin ham
qayta tekshiriladi) uchidan-uchiga ishlatadi.

`pagination_integration_test.go` — catalog ro'yxati sahifalari (kesishmaslik,
birlashmasi = to'liq ro'yxat, oxiridan keyingi offset = bo'sh massiv, manfiy
offset = 400). `query_test.go` — DB'SIZ unit testlar: `applyListFilters`
(limit/offset/filtr tahlili, noto'g'ri va noma'lum parametrlar rad etilishi).

Qo'shimcha qamrov (2026-09-14, paket qamrovi 66.1% → 80.8%):
`coerce_test.go` va `response_test.go` — DB'SIZ: `coerceValue` barcha
turlar bo'yicha (eng muhimi — decimal JSON SON sifatida rad etilishi),
`jsonKindOf`, `statusFor` sentinel → HTTP status xaritasi (ikki qavat `%w`
bilan), `writeError` JSON shakli, `parseVersion`, `parseQueryValue`.
`validation_integration_test.go` — `PUT /documents` (header qisman, bo'lim
to'liq almashtiriladi; o'tkazilgan hujjatni tahrirlash → 400; Unpost'dan
keyin yana ruxsat), noma'lum hujjat/catalog id → 404, decimal JSON SON →
400 (uchidan-uchiga), noma'lum tabel qismi → 400, registr balans so'rovi
validatsiyasi, noma'lum filtr → 400.

`sqlite_integration_test.go` (2026-09-14) — asosiy ssenariylar
(`runCatalogCRUD`, `runDocumentFullLifecycle`, `runDocumentUpdate`,
pagination) SQLite backend ustida ham; server kerak emas, HAR DOIM ishlaydi.

Veb-interfeys (2026-09-14): `index_test.go` — DB'SIZ: `GET /` HTML, `/ui/`
fayllari aniq Content-Type bilan, oq ro'yxatdan tashqari fayl va noma'lum
yo'l 404, `GET /api/v1`; `sameOriginMiddleware` (cross-site/same-site/begona
Origin → 403, same-origin va brauzer bo'lmagan mijoz o'tadi, GET har doim
o'tadi). `metadata_test.go` — DB'SIZ: `GET /api/v1/metadata` shakli va
tartibi. `document_list_integration_test.go` — hujjatlar ro'yxati (Postgres +
SQLite): yaratilish tartibi, `posted`/sarlavha filtri, offset, tabel qismi
maydoni bo'yicha filtr → 400. Brauzerdagi ssenariy (CDP) repoga kiritilmagan
— CLAUDE.md'da tavsiflangan.

```
IRMOQ_TEST_DATABASE_URL="..." go test ./api/...
```

## Hali ochiq

Qarang `doc.go`, "Hali ochiq" bo'limi: cursor (keyset) pagination.

## 2026-10-02: Task, Processor, ПВХ, hisob-kitob registri, mapping

| Endpoint | Nima |
|---|---|
| `GET/POST /tasks/{n}`, `GET/PUT /tasks/{n}/{id}`, `POST .../complete`, `.../deletion-mark` | Ichki topshiriq: CRUD + `completed` holati |
| `POST /processors/{n}/run {"params": {...}}` | Ishlov: Tengo skripti, `catalogs.<Nom>.add` buferi bitta tranzaksiyada yoziladi, `log(...)` natijada |
| `ref: ChartOfCharacteristics.X` maydoni | FK emas: JSON obyekt ({xususiyat: qiymat}) — JSONB/matn ustun; yozishda tur tekshiriladi |
| `GET /calc-registers/{n}`, `/effective`, `/base`, `POST /evaluate` | Hisob-kitob registri: yozuvlar hujjat orqali (`calculations.<Nom>.add`, `post_calc_registers`); siqib chiqarish (Displaces) hisobi, bazaviy yig'indi, tur formulasi |
| `GET /chart-mappings/{n}`, `/translate?ledger=&aggregate=true` | Multi-COA tarjimasi (bazaga yozilmaydi): mapping + ixtiyoriy Tengo skripti (`emit`) |

Rol ruxsatlari: `tasks` (read, write), `processors` (run), `calc_registers` (read), `mappings` (run).

## Registr jamlanmalari (2026-09-19)

Sxemada `totals: {enabled: true}` bo'lgan balance registrning qoldiqlari (`GET/POST .../balances`) oldingi
oylar uchun `totals_<Nom>` jamlanmasidan o'qiladi — API shakli va natijalari O'ZGARMAYDI (jamlanma faqat
tezlik optimizatsiyasi). Demo sxemada `Stock` uchun yoqilgan. Xizmat: `irmoqapi -totals check|rebuild`.

Buxgalteriya registrlari uchun ham shunday (`totals: {enabled: true}` — `kind: accounting_register`): `POST /ledgers/{name}/balances`
va `POST /ledgers/{name}/turnover` natijalari o'zgarmaydi, oldingi oylar `ltotals_<Nom>` jamlanmasidan o'qiladi. Demo `Journal`da yoqilgan.

## Registr "qoldiq va aylanmalar" (2026-09-19)

`GET /api/v1/registers/{name}/turnover?from=<RFC3339>&to=<RFC3339>&hide_zero=true&limit=N&offset=M&resources=a,b&<o'lchov>=<qiymat>` —
balance registr uchun har o'lchov kaliti bo'yicha davr boshidagi qoldiq, kirim, chiqim va oxirgi qoldiq (1C: ОстаткиИОбороты).
Javob: `[{"key": {o'lchov: qiymat}, "opening": {resurs: decimal}, "receipt": {...}, "expense": {...}, "closing": {...}}]`.
`from`/`to` ikkalasi ham kiradi; `from` yo'q — boshlang'ich qoldiq nol; `to` yo'q — yuqori chegarasiz. Turnover-turdagi registr uchun 400.
UI: registr sahifasidagi "Qoldiq va aylanmalar: davr" tugmasi (`#/regturnover/<Registr>`).

## Registr aylanmasi davr bo'yicha (2026-09-19)

`GET /api/v1/registers/{name}/period-turnover?period=day|week|month|quarter|year|recorder&by=<o'lchov,..>&from=&to=&hide_zero=&limit=&offset=&<o'lchov>=<qiymat>` —
har (davr, `by` o'lchovlari) uchun kirim, chiqim va aylanma (1C: Обороты(..., Периодичность)). `period` majburiy; `by` bo'sh — davr bo'yicha jami.
Davr kaliti (UTC): `2026-09-05` (day), dushanba sanasi `2026-08-31` (week), `2026-09`, `2026-Q3`, `2026`; `recorder` — hujjat bo'yicha (`period` = recorder_id,
`recorder_type` qo'shiladi). Javob: `[{"period": "...", "key": {o'lchov: qiymat}, "receipt": {...}, "expense": {...}, "turnover": {...}}]`. Harakatsiz davrlar chiqmaydi.

`period-turnover` ga `balances=true` qo'shilsa, har qatorda `opening` va `closing` (davr boshidagi va oxiridagi qoldiq, resurs -> decimal) ham qaytadi
(recorder darajasida emas). Boshlang'ich qoldiq `from`dan oldingi barcha harakatlar + oldingi davrlar aylanmasi.

`period-turnover?fill=true` — harakatsiz davrlar ham chiqadi (`from`/`to` oralig'ida, yo'q bo'lsa natijadagi eng erta/eng kech davr orasida): kirim/chiqim nol, `balances=true` bilan
qoldiq oldingi davrdan ko'chiriladi. recorder darajasida qo'llanmaydi. Hisobotda `balances: true` va `fill_gaps: true` (faqat `RegisterTurnover` manbasi).

## `GET /api/v1/storage` — baza hajmi va serverga o'tish ogohlantirishi (2026-09-19)

Javob: `{"backend":"sqlite","size_bytes":..,"movement_rows":..,"advice":"ok|notice|move","notice_rows":..,"move_rows":..}`.
`advice` faqat SQLite uchun `notice`/`move` bo'lishi mumkin (chegaralar `storage/stats.go`); PostgreSQL uchun har doim `ok`.
Natija 10 daqiqa keshlanadi. UI ogohlantirish bannerini shundan chizadi (`storage.notice`/`storage.move` kalitlari).
