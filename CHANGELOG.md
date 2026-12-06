# IRMOQ — o'zgarishlar jurnali

Platforma versiyasi: `version/version.go` (`Version`), git teg `vX.Y.Z`.
Semver: yangi imkoniyat — MINOR, tuzatish — PATCH. Har versiya shu faylga yoziladi
(`version/version_test.go` joriy versiya bo'limi borligini tekshiradi).
Konfiguratsiya (sxema) versiyasi alohida: YAML fayllar xeshi (`SchemaRegistry.Version`).

## Keyingi versiya (chiqarilmagan)

Yangi:
- So'rov tilida korrespondensiya aylanmasi: `Ledger.X.TurnoverDrCr(&From, &To [, davr] [, subconto...] [, shart])`
  - debet hisob x kredit hisob kesimida `<res>_turnover` (har provodka bir marta), ixtiyoriy davr ustuni
  (`day..year`), subconto turlari ikki tomonda (`<Tur>_dt`, `<Tur>_ct`), shart hisob va subconto ustunlari
  bo'yicha. Muharrir avtoto'ldirishi va SI yordamchi tavsifida ham.
- Hisoblanadigan maydonlar: hujjat sarlavhasi yoki tabel qismi ustunida `formula: "quantity * price"`
  (decimal/int maydon; `+ - * /`, qavs, oldin e'lon qilingan maydonlar, sarlavhada `sum(rows.amount)`,
  `round(x, 2)`, `abs`, `min`, `max`; aniq decimal, natija maydon shkalasiga yaxlitlanadi). Qiymatni server har
  yozuvda hisoblaydi (mijoz yuborgani e'tiborsiz; faqat tabel qismi o'zgarsa ham sarlavha jamisi yangilanadi),
  formada maydon faqat o'qish uchun va kiritish o'zgarganda jonli yangilanadi (`POST /documents/{name}/compute`).
- Shartli forma: `visible_when`, `required_when`, `readonly_when` (hujjat sarlavhasi va ma'lumotnoma rekviziti):
  `[{field: kind, equals: goods}]`, `not_equals`, `in: [...]`, `empty: true|false` (VA bilan). `required_when`
  serverda ham tekshiriladi (faqat `optional: true` maydonda), ko'rinish va faqat o'qish - formada.
- Fon ishlovi: ishlov YAML'ida `background: true` (+ `timeout: 30m`, standart 1 soat, ko'pi bilan 24 soat).
  `POST /processors/{name}/run` darhol 202 `{"job": id}` qaytaradi, skript alohida bajariladi va
  `progress(bajarildi, jami[, matn])` bilan holatini bildiradi; natija skript tugagach bitta tranzaksiyada
  yoziladi. `GET /api/v1/background` (o'zimniki, admin - hammasi), `GET /api/v1/background/{id}`,
  `POST /api/v1/background/{id}/cancel` (bekor qilinganda hech narsa yozilmaydi; yozuv boshlangach bekor qilib
  bo'lmaydi). Bir vaqtda 4 tagacha ish (`409 jobs_busy`). Ishlov sahifasida progress chizig'i va "Bekor qilish",
  sahifadan chiqib ketilsa tugaganda xabar keladi. Konfigurator: ishlovning "Прочее" vkladkasi. Reglament ishi
  fon ishlovini ham o'z vaqt chegarasi bilan bajaradi.
- Kelishuv (согласование): hujjat YAML'ida `approval: {require_for_post: true, steps: [{name, role, when}]}`.
  Qadamlar ketma-ket, har birini ko'rsatilgan rol kelishadi; `when` sharti (`equals`, `in`, `empty`, sonlar
  uchun `gt/gte/lt/lte`) bajarilmagan qadam yuborishda o'tkazib yuboriladi (masalan "1000 dan katta bo'lsa -
  moliya bo'limi"). `GET /documents/{name}/{id}/approval`, `POST .../approval/submit`, `POST .../approval/decide`
  `{decision: approve|reject, comment}`, `GET /api/v1/approvals` - menga kelganlar. `require_for_post: true`
  bo'lsa kelishilmagan hujjat hech qaysi yo'l bilan o'tkazilmaydi (409 `approval_required`); mazmun o'zgargan
  saqlash kelishuvni bekor qiladi (o'zgarishsiz saqlash - yo'q). Har amal hujjat tarixida; kelishuvchiga va
  natijada yuboruvchiga jonli xabar. Formada "Согласование" kartasi, "Система" menyusida "Согласования".
  Shartlarda (`visible_when` va boshqalar) ham endi `gt/gte/lt/lte`.
- Ma'lumot almashuvi (filiallar, qurilmalar): `kind: exchange_plan` (`content: [Catalog.X, Document.Y]`). Rejadagi
  obyektlarga har qanday yozuv shu tranzaksiyada o'zgarishlar jurnaliga (`irmoq_changes`) tushadi. "Система ->
  Обмен данными": shu bazaning kodi va raqam prefiksi, tugunlar (boshqa IRMOQ bazasi manzili va foydalanuvchisi
  yoki faqat fayl), "Синхронизировать" (HTTP orqali yuborish va olish), o'zgarishlarni faylga yuklab olish va
  faylni yuklash, to'liq yuborish. Xabarda obyektning joriy to'liq holati; registr harakatlari uzatilmaydi -
  hujjat qabul qiluvchida qayta o'tkaziladi. Tasdiq raqamlar bo'yicha (yetmagani qayta yuboriladi), boshqa
  tugundan kelgan o'zgarish unga qaytarilmaydi, mazmuni bir xil obyekt qayta yozilmaydi, eski xabar qo'llanmaydi.
  API: `/api/v1/exchange...` (admin). Hujjat raqamida baza prefiksi: `numbering: {prefix: "R-", base_prefix: true}`
  -> "R-B1-2026-000001" (filiallar raqamlari to'qnashmaydi).

## 0.22.0 (2026-12-07)

Yangi:
- O'zgarishlar tarixi - to'liq versiyalar (1C BSP "Версионирование объектов"): ma'lumotnoma yoki hujjat
  YAML'ida `history: true`. Har yozuvdan keyin obyektning to'liq holati (sarlavha va tabel qismlari) O'SHA
  tranzaksiyada `sys_object_versions`ga yoziladi - faqat oxirgi versiyadan farq qilsa. Yozish saqlash qatlamida
  kuzatiladi, shuning uchun har qanday yo'l qamraladi: forma, REST, o'tkazish va bekor qilish, ishlov, HTTP
  servis, Excel import, 1C sinxronlash; tranzaksiya bekor bo'lsa versiya ham yozilmaydi. Texnik ustunlar
  (`version`, `updated_at`) versiyaga kirmaydi. `GET /api/v1/history/{kind}/{name}/{id}/versions` - versiyalar
  oldingisidan farqi bilan (sarlavha maydonlari "edi -> bo'ldi", tabel qismi qatorlari qo'shildi / o'chirildi /
  o'zgardi), `.../versions/{n}` - bitta versiyaning to'liq holati; o'qish huquqi, qator cheklovi va yashirin
  maydonlar hisobga olinadi. Forma "История" oynasida "Версии объекта" bloki. SQLite -> PostgreSQL ko'chirishda
  versiyalar o'zgarishsiz o'tadi. Yoqilmagan obyektga xarajat yo'q. Demo: `Items`, `Sale`.

## 0.21.0 (2026-12-07)

Yangi:
- Ishlov (`kind: processor`) hujjat yaratadi: `documents.<Nom>.add({header, sections, post})`. Elementlar,
  ularning o'zgarishlari va hujjatlar ishlov tugagach bitta tranzaksiyada yoziladi (biror xato - hech narsa
  yozilmaydi; avval elementlar, keyin hujjatlar). `post: true` hujjatlar yozilgach odatdagi o'tkazish bilan
  bittadan o'tkaziladi (qulf, Smart Retry, qoldiq nazorati); rad etilgani qoralama bo'lib qoladi. Javobda
  `posted`, `not_posted`, `items[].post_error` (skript `reject` matni); ishlov oynasida hujjatlar havola va
  o'tkazish holati bilan. Registr harakati va provodka ishlovdan to'g'ridan-to'g'ri yozilmaydi (o'zgarmadi).
- `catalogs.<Nom>.add` va `documents.<Nom>.add` (ishlov va HTTP servisda) yangi yozuv id'sini qaytaradi -
  hujjat shu skriptda yaratilgan elementga havola qila oladi. HTTP servisda `post` yo'q.
- Demo sxema: `OpeningStock` ishlovi (ta'minotchi, tovar, kirim va ixtiyoriy sotuv).

## 0.20.0 (2026-12-07)

Yangi:
- Menyu uslubi: `app.yaml` `ui.nav_style: sidebar | popover` (standart `sidebar`). `popover` - bo'lim bosilganda
  o'ngda bo'lim tarkibi ("Создать", guruhlar, "Отчёты", "Сервис", "См. также") bir necha ustunli keng panelda
  ochiladi; havola tanlansa, Esc, tashqariga bosish yoki sahifa o'zgarsa yopiladi.
- Podsistemada `hide_create: [Document.X]` - hujjat "Создать" blokida chiqmaydi (faqat bo'limdagi hujjat,
  takrorsiz; aks holda sxema xatosi).
- Konfigurator: podsistemaning "Командный интерфейс" vkladkasi - bo'lim tarkibi jadvali (guruhni almashtirish,
  "Создать", "Важное", tartib, olib tashlash, obyekt va guruh qo'shish), `subsystems/*.yaml` ga yoziladi
  (`groups`, `important`, `hide_create`; qolgan kalitlar va izohlar saqlanadi). Daraxtdagi "Общие" papkasi -
  interfeys standartlari (menyu uslubi, rang sxemasi, hujjat tugmalari), `app.yaml` `ui:` ga
  (`GET/PUT /api/v1/configurator/app-ui`; app fayli bo'lmasa yaratiladi).
- "Подключение к 1С" sahifasida har ulanish uchun "Синхронизировать всё": avval shu ulanishdagi barcha `onec:`
  ma'lumotnomalari bog'liqlik tartibida, so'ng `key` e'lon qilingan barcha `based_on: onec` hujjat manbalari tanlangan
  davr bo'yicha (topilmagan elementlar yaratiladi, ixtiyoriy o'tkazish). Oyna: reja, "Проверить" (hech narsa
  yozmaydi, 1C'da yo'q maydonlarni ko'rsatadi), har manba uchun standart qiymatlar, bitta umumiy progress va yakuniy
  hisobot (ma'lumotnomalar: o'qildi/yaratildi/o'zgardi/o'tkazib yuborildi; hujjatlar: 1C'da/avval yuklangan/yangi/
  yaratildi/o'tkazildi/xato, o'tkazilmaganlar sababi va havolasi bilan). Ish serverda fon rejimida bajariladi va
  oyna yopilsa ham davom etadi: `GET /api/v1/onec/sources/{name}/sync-plan`, `POST .../sync-all` (202, `job`),
  `GET /api/v1/onec/sync-all/{job}`; faqat administrator, bir vaqtda bitta ommaviy sinxronlash.

Tuzatildi:
- So'rov konsolidagi namuna so'rov endi joriy sxemadan tuziladi (foydalanuvchi ko'radigan birinchi ma'lumotnoma, bo'lmasa
  hujjat, va uning oddiy maydonlari, `LIMIT 100`): avvalgi qattiq yozilgan `Catalog.Items` boshqa konfiguratsiyalarda
  "jadval topilmadi" xatosi berardi. Zaxiralangan so'z nomli maydon qo'shtirnoqqa olinadi.

## 0.19.0 (2026-12-07)

Yangi:
- Sonlar ko'rinishi: standart - minglar bo'sh joy bilan, butunlay nol kasr ko'rsatilmaydi ("590 000"; "12,50"
  o'zgarmaydi). Sozlash uch darajada (rang sxemasi kabi): `app.yaml` `ui: {number_group, number_decimal,
  number_zeros}`, administrator ("Для всех") va foydalanuvchi ("Система -> Внешний вид -> Числа", jonli namuna
  bilan). Minglar ajratgichi: bo'sh joy, yo'q, vergul, nuqta, apostrof; kasr belgisi: vergul yoki nuqta; berilmasa
  - interfeys tili bo'yicha. Jadvallar, jami qatorlari, hisobotlar, dashbordlar, bosma shakllar va kiritish
  maydonlari: maydon fokussiz - formatlangan ("5 300 000"), tahrirlashda - ajratgichsiz, to'liq kasr bilan
  ("5300000,00"). Kiritishda nuqta ham, vergul ham, ajratgichli matn ham ("1,234.5") to'g'ri o'qiladi.
  Faqat ko'rsatish: bazadagi qiymat, API va CSV/Excel eksport o'zgarmaydi.
- 1C bilan ulanish, 5-bosqich: hujjatlarni 1C dan ommaviy sinxronlash (masalan bank ko'chirmalari).
  `POST /api/v1/documents/{name}/onec-sync {onec, object, from, to, defaults?, dry_run?, post?}` va ro'yxat
  sahifasida "Синхронизировать с 1С" oynasi. Davrdagi 1C hujjatlari (`based_on: onec` manbasi, `key` e'lon
  qilingan bo'lishi shart) 4-bosqichdagi to'ldirish skripti bilan yaratiladi; `key` bo'yicha avval olinganlari
  qayta yaratilmaydi; topilmagan ma'lumotnoma elementlari doim `missing: auto` kabi hujjat bilan bitta
  tranzaksiyada yaratiladi. "Проверить" (`dry_run`) hech narsa yozmaydi va 1C hujjatlarida yo'q majburiy
  maydonlarni ko'rsatadi - ular uchun standart qiymat (`defaults`) kiritiladi (`default_constant:` qiymati
  oldindan qo'yiladi). Har hujjat o'z tranzaksiyasida: bittasining xatosi qolganlarini to'xtatmaydi; `post: true` -
  o'tkazish, o'tkazilmagan hujjat qoralama qoladi (`post_error`). Bir chaqiruvda 500 tagacha hujjat
  (`remaining`), bir vaqtda bitta ommaviy sinxronlash (ikkinchisi 409).

## 0.18.0 (2026-12-07)

Yangi:
- 1C bilan ulanish, 2-bosqich: 1C standart OData interfeysi orqali FAQAT O'QISH. Sxemada `app.yaml`
  `onec_sources: [{name: buh}]` (faqat nom); manzil, login va parol - "Система -> Подключение к 1С" sahifasida
  (bazada saqlanadi, parol API javobida qaytarilmaydi, `${env:NOM}` mumkin), "Проверить подключение" OData
  tarkibidagi obyektlarni ko'rsatadi yoki xato turi bo'yicha maslahat beradi (manzil, huquq, OData tarkibi).
- Skriptda `onec.<ulanish>.list(obyekt, {filter, select, orderby, expand, top, skip, all})` va
  `.get(obyekt, guid)` - ishlov va "asosida kiritish" skriptlarida (o'tkazish skriptida yo'q). Sonlar Decimal
  (float yo'q), `all: true` sahifalab o'qiydi.
- API: `GET/PUT /api/v1/onec/sources[/{name}]`, `POST /api/v1/onec/sources/{name}/check` (admin); xato kodlari
  `onec_not_configured`, `onec_error`. Paket `internal/onec`.

- 1C bilan ulanish, 3-bosqich: ma'lumotnomani 1C bilan sinxronlash - sxemada e'lon qilinadi (`onec:` bo'limi:
  `source`, `object`, `key`, `filter`, `groups`, `fields` - oddiy xossa, `{ref: X_Key}` havola, `{value, map}`
  qiymatlar jadvali; `match`). Ro'yxat sahifasida "Синхронизировать с 1С": avval "Проверить" (hech narsa
  yozilmaydi), keyin sinxronlash. Moslash avval 1C `Ref_Key` (kalit maydon, noyob indeks), keyin `match`
  maydonlari bo'yicha; havola qilingan ma'lumotnomalar avval va hammasi bitta tranzaksiyada; 1C guruhlari ->
  ierarxiya; 1C'dagi o'chirish belgisi IRMOQ'ga o'tadi; o'zgarmagan element qayta yozilmaydi. Yaroqsiz qiymat
  (uzunlik, pattern, topilmagan havola, band noyob qiymat) butun ishni to'xtatmaydi - element o'tkazib
  yuboriladi, sababi hisobotda. API: `POST /api/v1/catalogs/{name}/onec-sync {dry_run?}` (yozish huquqi bilan,
  qator cheklovi bor foydalanuvchiga yo'q). 1C'ga hech narsa yozilmaydi.
- Savdo: Units, Items, Counterparties, Warehouses, Contracts - `onec_id` maydoni va 1C:Бухгалтерия (Узбекистан)
  bilan sinxronlash e'loni; `app.yaml` da `onec_sources: [buh]`.

- 1C bilan ulanish, 4-bosqich: hujjatni 1C hujjatidan to'ldirish - `based_on` da 1C manbasi (`onec`, `object`,
  ixtiyoriy `filter`, `expand`, `list`, `key`, `missing: auto|ask|sync`). Ro'yxat sahifasida "Из 1С: ..." tugmasi
  -> 1C hujjatlari ro'yxati (davr, raqam, avval olinganlar belgisi) -> qoralama forma (saqlanmaydi). Skriptda
  `source` - 1C hujjati (sonlar Decimal, tabel qismlari massiv), `onec_ref(ma'lumotnoma, guid)`. Topilmagan
  elementlar: `auto` - hujjat saqlanganda 1C ma'lumoti bilan (bog'liq elementlari bilan) BITTA tranzaksiyada
  yaratiladi, `ask` - formada tanlov (yaratish / mavjudini tanlash / qatorlarni olib tashlash), `sync` - avval
  ma'lumotnoma sinxronlanadi, baribir topilmasa sababi ko'rsatiladi. 1C sanasi hujjat sanasiga, GUID `key`
  maydoniga yoziladi (takror olishda ogohlantirish). API: `GET /api/v1/documents/{name}/onec-choices`,
  `POST /documents/{name}/based-on {onec, object, key}`, `POST /documents/{name}` da `onec_create`.
  `fill.header.set` da `date` va zona belgisisiz 1C sanasi qabul qilinadi; `undefined` qiymat maydonni bo'sh qoldiradi.
- Savdo 1.1.0: Sale <- Реализация, Purchase <- Поступление (`missing: sync`), CustomerReturn <- Возврат от
  покупателя, CashIn <- ПКО va Поступление на расчётный счёт, CashOut <- РКО va Списание с расчётного счёта
  (`onec_id` maydoni, `modules/onec_buh.tengo`); `min_platform` 0.18. Jonli 1C:Бухгалтерия bazasida summalar
  tiyinigacha mos.

Tuzatildi:
- 1C OData so'rovida bo'sh joy "+" bilan kodlanardi: 1C uni bo'sh joy deb o'qimaydi va `$filter` jimgina
  noto'g'ri natija beradi (masalan "IsFolder eq false" bilan elementlar o'rniga guruhlar). Endi "%20".
- `.alert.ok` uslubi yo'q edi ("Muvaffaqiyatli" xabarlari rangsiz chiqardi, masalan SI sozlamasi sinovida).

## 0.17.0 (2026-12-06)

Yangi:
- Tabel qismiga buferdan qo'yish (1C bilan ulanishning 1-bosqichi): 1C yoki Excel jadvalidan nusxa (Ctrl+C) -
  jadval ichida Ctrl+V yoki "Вставить из буфера" tugmasi. Ustunlar birinchi qatordagi sarlavha (maydon nomi yoki
  sinonimi) bo'yicha, bo'lmasa tartib bo'yicha (1C nusxasidagi "N" ustuni tashlanadi). Havolalar nom, artikul,
  STIR va boshqa matn maydonlari bo'yicha serverda topiladi; sonlar "1 234,50" (bo'linmas bo'sh joy bilan ham) aniq
  matnga aylanadi, float yo'q. Topilmagan yoki noaniq qiymat qatorni rad etmaydi: katak belgilanadi, qo'yilgan matn
  ko'rinadi, foydalanuvchi tanlaydi yoki yaratadi. Bitta katakni qo'yish odatdagidek. API: `import-rows` da
  `partial: true` va xatoda `code` (`not_found`, `ambiguous`).
- Rang sxemalari: "Индиго" (standart), "1С Такси", "Изумруд", "Графит", "Океан"; har biri yorug' va qorong'i
  rejimda. "Система" -> "Внешний вид": sxema darhol (F5'siz) almashadi, "Отмена" qaytaradi. Foydalanuvchi o'zi
  uchun, administrator "Для всех" qatlamida hamma uchun tanlaydi; konfiguratsiya standarti - `app.yaml`
  `ui: {theme: emerald}`. Ustunlik: foydalanuvchi -> administrator -> konfiguratsiya. Yorug'/qorong'i rejim
  avvalgidek alohida tugma.
- Hujjat tugmalari joyi ("Сохранить", "Сохранить и провести", "Отменить проведение"): `ui: {form_actions: top |
  bottom | both}` (standart `bottom` - avvalgidek), shu oynada foydalanuvchi yoki administrator o'zgartiradi.
  `both` da tepadagi tugmalar pastdagilarni bosadi (mantiq bitta joyda, Ctrl+S/Ctrl+Enter o'zgarmaydi).
- CSS tokenlari: `--primary`, `--primary-hover`, `--primary-text`, `--surface`, `--sidebar-bg`, `--sidebar-text`
  va boshqalar (`api/ui/style.css`, "Rang sxemalari"); chap menyu o'z tokenlari bilan chiziladi.
- API: `/api/v1/metadata` da `ui` (`theme`, `form_actions`, `themes`, `form_actions_values`); sozlamalar
  `settings/user/ui/{theme,form_actions}` va `settings/shared/ui/{theme,form_actions}` (yozish - admin).

## 0.16.0 (2026-12-06)

Yangi:
- Hujjatlar jurnali 1C "Банковские выписки" kabi (`kind: journal`): `period: day | month` (davr filtri, standart
  bugun yoki joriy oy), `filters: [maydon]` (sarlavha maydoni bo'yicha tanlov; maydoni yo'q hujjat turi
  chiqmaydi), ustun hujjat turiga qarab (`{name: income, from: {CashIn: amount}}` - kirim va chiqim alohida
  ustunda), `summary: {register, resource, dimensions}` - pastida davr boshidagi qoldiq, kirim, chiqim va davr
  oxiridagi qoldiq (balance registrning "qoldiq va aylanmalar"idan, jurnal filtri bilan; bir nechta kalit aniq
  yig'iladi). Eski jurnallar o'zgarishsiz ishlaydi; `/api/v1/metadata` `journals[]`ga `cols`, `filters`,
  `period`, `summary` qo'shildi. Savdo "Платёжные документы" jurnali shunday bo'ldi. Ro'yxat va qoldiq bitta
  sana - hujjat sanasi bo'yicha (pastga qarang).
  Savdo keyingi relizida `min_platform` 0.16 ga ko'tariladi (eski platforma yangi jurnal kalitlarini o'qimaydi).
- Hujjat sanasi (1C "Дата документа", saqlash formati 4): har hujjat jadvalida tizim ustuni `date` ("devor
  soati", indeks bilan). Formada "Номер ... Дата ..." qatori (yangi hujjatda joriy vaqt); o'tkazishda harakatlar
  shu sana bilan yoziladi - alohida "Дата проведения" maydoni olib tashlandi, guruhlab o'tkazishda har hujjat o'z
  sanasi bilan. Ro'yxat, jurnal, hujjat tanlovi va qidiruv `date` bo'yicha tartiblanadi va filtrlanadi
  (`?date__from=&date__to=`, `sort=date`); "Создан" ustuni standart yashirin. API: `header.date` (yaratish va
  tahrir), `POST .../post` da `period` endi ixtiyoriy (berilmasa - hujjat sanasi), boshqa period bilan
  o'tkazilsa hujjat sanasi shunga tenglashadi. Raqam davri (`numbering` yil/oy) hujjat sanasidan. So'rov tilida
  `Document.X.date`, bosma shaklda `{date}`. `date` nomli sarlavha maydoni endi sxema xatosi.
  Eski bazalar o'zi yangilanadi: yig'ilgan dasturda format 3 -> 4 qadami (oldin zaxira), `irmoq run` da har
  ishga tushishda tekshiruv (PostgreSQL ham); o'tkazilgan hujjat sanasi - harakatlarining eng erta sanasi,
  qolganlari - yaratilgan vaqt.
- Yagona elementli maydonni yashirish (1C "Несколько организаций"): `ref: Catalog.X` maydonida (sarlavha, tabel
  qismi, ma'lumotnoma rekviziti) `auto_single: true`. Ma'lumotnomada aynan bitta faol element (o'chirishga
  belgilanmagan, guruh emas, foydalanuvchiga ko'rinadigan) bo'lsa, yangi yozuvda u o'zi tanlanadi va maydon
  (tabel qismida - ustun) formadan yashiriladi, qiymat saqlashda yuboriladi. 0 yoki 2+ element, yoki saqlangan
  yozuvda boshqa qiymat (yoki bo'sh) bo'lsa - maydon odatdagidek. Faqat interfeys: bazaga va API tekshiruviga
  ta'siri yo'q, standart - false. `/api/v1/metadata` maydonida `auto_single`. Boshqa turdagi maydonda - sxema xatosi.
- Nomsiz elementlarni tekshirish: `GET /api/v1/missing-names?lang=` (faqat admin) - joriy tilda sinonimi
  (va en zaxirasi) yo'q ma'lumotnoma, hujjat, tabel qismi, maydon, registr, hisobot, jurnal, topshiriq va ishlov
  ro'yxati (`SchemaRegistry.MissingNames`). Ilovada admin uchun yopiladigan ogohlantirish, Konfiguratorda "Aa"
  tugmasi - ro'yxat, har band obyektning kerakli vkladkasini ochadi.

Tuzatish:
- Hujjat formasida sarlavha guruhi ("Шапка") nomsiz chiziladi; sinonimsiz tabel qismi identifikator ("rows")
  o'rniga "Табличная часть" deb ko'rsatiladi (bir nechta bo'lsa nomi qavsda).
- O'zbek kirill interfeysida bir xil atamalar bir xil yoziladi: "Excel" (avval "Ексел" va "Эксел" aralash; endi
  ru, en va uz-Latn'dagi kabi "Excel", "Excelдан юклаш"), shuningdek "этилди", "заҳира", "объект", "сальдо",
  "фильтр" (avval ikki xil yozilgan). Test kirill katalogida "Excel"ni ruxsat etilgan atama sifatida qabul qiladi.

## 0.15.0 (2026-12-06)

Yangi (UK rejasi platforma ishlari, ikkinchi agent yozgan, 2026-12-06 da ko'rib chiqilib qo'shildi):
- P9 konfiguratsiya ma'lumot migratsiyasi (1C "обработчики обновления"): `app.yaml` `migrations: [{version, script}]`,
  skriptda `migrate.ensure_catalog(...)` va `migrate.fill_null(Register.X, ustun, qiymat)` (faqat NULL ustunni
  to'ldiradi). Versiya bo'yicha bir marta, bitta tranzaksiyada, oldin zaxira; xatoda ma'lumot o'zgarmaydi. O'lchov
  to'ldirilgan registrning jamlanmasi yangi tuzilma bilan qayta quriladi. Hozircha faqat yig'ilgan dasturda (Savdo.exe
  kabi, SQLite); `irmoq run` va PostgreSQL'da bajarilmaydi.
- P10 "har qanday hujjat" havolasi: registr maydonida `ref: Document.*` yoki `refs: [Document.A, Document.B]` -
  ikki ustun (`<nom>`, `<nom>_type`), FK o'rniga o'tkazishda hujjat mavjudligi tekshiriladi. Hozircha faqat
  jamg'aruvchi registr maydonlarida (boshqa joyda - sxema xatosi).
- P11 `allocate(summa, bazalar[, scale])`: summani mutanosib taqsimlash, yaxlitlash qoldig'i oxirgi qatorga.
- P1 ishlovlarda tashqi HTTP: `http.get` / `http.post`, faqat `app.yaml` `http_allowed_domains` dagi domenlarga
  (yo'naltirish ham tekshiriladi), 15 soniya, javob 2 MB gacha.
- P6 bank ko'chirmasi: `POST /api/v1/import/bank-statement` - 1C `1CClientBankExchange` faylini (UTF-8 yoki
  Windows-1251) o'qib to'lovlar ro'yxatini qaytaradi (hujjat yaratmaydi).
- Konfiguratsiyalar: `configs/korxona` (UK analogi, Ф1-Ф5 bosqichlari), `configs/hosting`, `configs/bulut`.

Yangi (interfeys):
- Ro'yxat ko'rinishlari (B79): ma'lumotnoma ro'yxatida "Список / Дерево / Плитка". "Дерево" - ierarxik
  ma'lumotnomada chapda guruhlar daraxti, o'ngda tanlangan guruh ichi; "Плитка" - rasm maydoni (`format: image`)
  bor ma'lumotnomada rasm, nom va ikki maydon. Ma'lumotnoma va hujjatlar ro'yxatida "Панель" - yon tafsilot paneli:
  qatorni bosish yozuvni panelda ko'rsatadi, ikki marta bosish ochadi. Tanlov foydalanuvchi sozlamasida
  (`settings/user/list/<ob'ekt>.view`) saqlanadi.
- Menyuni sozlash (B81): chap panel pastida "Настройка меню". "Моё меню" - bo'limlar tartibi, bo'lim va bandlarni
  yashirish, "Избранное" (bandning yulduzchasi; menyu tepasida alohida blok). "Для всех" (faqat administrator,
  `settings/shared/menu/nav`) - hamma uchun yashirish va tartib; shaxsiy sozlama uning ustiga faqat farqni saqlaydi.
  "Сбросить" - shaxsiyda administrator sozlamasiga (sevimlilar qoladi), umumiyda konfiguratsiyaga. Ruxsatlar
  o'zgarmaydi - yashirilgan obyekt manzil bilan ochilaveradi. Hozircha faqat bo'limli (podsistemali) menyuda.

O'zgarish:
- Menyu 1C tartibida (bo'lim ichi): tepada "Создать" (bo'limdagi hujjatlar, faqat yaratish huquqi bilan), keyin
  muallif guruhlari (ro'yxatlar), "Отчёты" (hisobotlar), "Сервис" (ishlovlar) va yig'ilgan "См. также" (registrlar;
  ochilsa ochiq qoladi). Har bandda tur belgisi (hujjat, ma'lumotnoma, registr, hisobot...). Bo'limda `important:
  [Register.Stock]` - element o'z guruhida, tepada va qalin qoladi. `/api/v1/metadata`: `subsystems[].important`,
  `documents[].can_write`.
- Bir bo'limda ikki xil element bir xil nom bilan ko'rinsa (masalan hujjat va registr "Оформление подписки")
  administratorga ogohlantirish (`nav_problems`, sahifa tepasida). Xato emas - konfiguratsiya ochilaveradi.

## 0.14.0 (2026-12-06)

Yangi:
- Hujjat bosqichlari marshruti (`state_route:`, B71; OneBase "Этапы объекта"): ruxsat etilgan o'tishlar, o'tish uchun
  rollar (administrator har doim o'tkaza oladi), bosqichdagi muddat (`deadline_days`), rejim `warn` (standart:
  marshrutdan tashqari o'tish yoziladi va tarixda belgilanadi) yoki `strict` (rad etiladi, 409 `state_transition`).
  Formada faqat mumkin bo'lgan bosqichlar va marshrut sxemasi; "Система" menyusida "Bosqichlar: qayerda qotib qoldi"
  (`GET /api/v1/documents/{name}/stages`: bosqichlar bo'yicha soni, muddati o'tganlar, marshrutdan tashqarilar).
  Bazada yangi jadval yo'q (o'tishlar tarixi - `irmoq_events`).
- Jonli ro'yxat va bildirishnomalar (B72; OneBase "Живой список", "Уведомления в реальном времени"): server ->
  brauzer SSE kanali `GET /api/v1/events`. Boshqa foydalanuvchi (yoki ishlov, HTTP servis, import) ma'lumotni
  o'zgartirsa ochiq ro'yxat F5 siz yangilanadi, ochiq formada "boshqa foydalanuvchi o'zgartirdi" ogohlantirishi
  chiqadi (kiritilgan ma'lumot yo'qolmaydi). Skriptda `notify(kimga, "matn")` (o'tkazish, ishlov, HTTP servis):
  login, `"role:Nom"` yoki `"*"`; amal muvaffaqiyatli tugagachgina yuboriladi. Hodisalar o'qish huquqi bo'yicha
  filtrlanadi.

- Konfigurator 1C ko'rinishida (1-bosqich): chapda yig'iladigan metadata daraxti 1C tartibida (Общие, Справочники,
  Документы, Журналы, Отчеты, Обработки, ПВХ, Планы счетов, ПВР, регистрлар, Задачи), belgilar bilan, obyekt ichida
  rekvizitlar, tabel qismlari, formalar va maketlar; asboblar paneli (qo'shish, xossalar, matn, yangilash, yig'ish) va
  nom/sinonim bo'yicha qidiruv. Obyekt tanlanganda xossalar oynasi, chapda vkladkalar: Основные (nom, tur, 4 tilda
  sinonim - `PUT /api/v1/configurator/object/{kind}/{name}`), Данные (rekvizitlar; hujjatda sarlavha va har bir tabel
  qismi alohida, yangi tabel qismi - `?section=`), Формы (forma dizayneri), Права (rollar x amallar matritsasi, shu obyekt
  bo'yicha), Текст (YAML). Tuzatildi: Konfiguratorda `false` qiymatli mantiqiy atributlar (selected, disabled, checked)
  qo'yilib qolardi - maydonlar muharririda turlar noto'g'ri ko'rinardi, ↑/↓ tugmalari o'chiq edi.

- Konfigurator, 2-bosqich: xossalar oynasida yangi vkladkalar - Нумерация (prefiks, uzunlik, davriylik, qachon beriladi),
  Движения (qaysi registrlar, buxgalteriya, ma'lumot va hisob-kitob registrlariga yozadi + o'tkazish moduli Monaco'da),
  Макеты (bosma shakllar: nom, sarlavha, maydonlar, tabel qismlari, pastki matn; tarjima va Excel blank saqlanadi),
  Ввод на основании (manba hujjat va to'ldirish skripti), Прочее (standart tartib, indekslar, `before_write`,
  `post_question`, `on_change`, davr yopuvchi hujjat, ierarxik ma'lumotnoma). `PUT /api/v1/configurator/object/{kind}/{name}`
  `set` bilan faqat shu kalitlarni almashtiradi, xatoda fayl qaytadi.

O'zgarish:
- `POST /api/v1/documents/{name}/{id}/state` endi 204 o'rniga 200 va `{from, state, changed, off_route}` qaytaradi;
  tarixda bosqich o'zgarishi "qaysidan → qaysiga" ko'rinishida, o'zgarishsiz chaqiruv yozilmaydi.

## 0.13.0 (2026-12-01)

Yangi:
- `order_by:` (ma'lumotnoma va hujjat): ro'yxat va tanlovning standart tartibi; foydalanuvchi ustunni tanlasa uniki.
  Bo'sh qiymatlar oxirida, `decimal` sonli saralanadi (SQLite'da ham), ierarxik ma'lumotnomada papkalar birinchi.
- `indexes:`: istalgan rekvizit bo'yicha indeks va noyoblik (bo'sh matn takrorlanishi mumkin). Takrorda aniq xato maydon
  nomi bilan (409 `unique_violation`). Mavjud bazada takrorlar bo'lsa dastur ochiladi, noyoblik yoqilmaydi va
  administratorga ogohlantirish; Konfigurator "▶" esa bunday sxemani qabul qilmaydi. SQLite -> PostgreSQL ko'chirish
  ham shu qoida bilan.
- `before_write:` (ma'lumotnoma va hujjat): saqlashdan oldingi tekshiruv skripti - `reject()` saqlamaydi, `set({...})`
  qiymatni to'ldiradi; forma, REST va Excel importida ishlaydi, tahrirda skript yakuniy holatni ko'radi.
- `post_question:` (hujjat): "Провести" bosilganda foydalanuvchiga savol (`ask("...")`), rozi bo'lmasa hujjat
  saqlangan, lekin o'tkazilmagan qoladi. REST integratsiyalari savolsiz o'tkazadi.
- Ofisda bir nechta kompyuter (B68): Launcher'da "Локальная сеть" belgisi (baza 0.0.0.0 da tinglaydi, ro'yxatda
  boshqa kompyuterlar uchun manzil); foydalanuvchilar yaratilmaguncha tarmoqdan kirish rad etiladi (faqat server
  kompyuterining o'zida). Windows xizmati: `irmoq service install|uninstall|start|stop|status` va
  `Savdo.exe service ...` - avtomatik ishga tushish, yiqilsa qayta ishga tushirish, LAN porti uchun brandmauer qoidasi,
  jurnal `<nom>-service.log`. `GET /healthz` - tayyorlik tekshiruvi. `irmoq run` Ctrl+C da serverni to'g'ri to'xtatadi.
- Rasm maydoni (`format: image`, B69): kartochkada yuklash va ko'rish, ro'yxatda kichik rasm; faqat PNG, JPEG, GIF,
  WebP (5 MB gacha), mazmuni bazada. Formatlangan matn (`format: richtext`): qalin, kursiv, tagiga chizilgan, ro'yxatlar;
  server xavfsiz teglargacha tozalaydi.
- Bo'ysunuvchi ma'lumotnoma (`owner:`, B70; 1C "Владельцы"): elementda "Владелец" rekviziti, ega kartochkasida
  bo'ysunuvchilar ro'yxati va egasi to'ldirilgan yangi element; hujjatda tanlov avtomatik ega bo'yicha toraytiriladi
  (ega tanlanmagan - ro'yxat bo'sh).
- Savdo 1.0.2: kontragent ИНН va ПИНФЛ noyob, ro'yxat nomi bo'yicha; tovar rasmi; kontragent shartnomalari (sotuv va
  xaridda shartnoma tanlanadi). Savdo `min_platform: "0.13"` (eski platforma `indexes:`, `owner:`, `format:` kalitlarini
  bilmaydi - aniq xabar bilan ochilmaydi).

## 0.12.0 (2026-12-01)

Yangi (B64 - konfiguratsiya bazada, mijoz qatlami; tahlil `docs/b64_konfiguratsiya_bazada_tahlil.md`):
- Yig'ilgan dasturda (`irmoq pack`, masalan `Savdo.exe`) Konfigurator ishlaydi: o'zgarishlar dastur ichidagi asos
  konfiguratsiyaga emas, mijoz bazasining `irmoq_config_layer` jadvaliga yoziladi; sxema = asos + qatlam. Asos faylini
  o'zgartirish uning nusxasini qatlamga yozadi (asos variantining xeshi bilan), asos bilan bir xil mazmun - nusxa o'chadi.
  Asos obyektini o'chirib bo'lmaydi (409 `config_protected`); qulflangan nashrda (`pack -lock`) asos fayllari ochilmaydi,
  faqat yangi obyektlar qo'shiladi. "Система" menyusida administrator uchun "Конфигуратор".
- Yetkazuvchi yangilanishi: yangi exe asosni almashtiradi, mijoz o'zgarishlari qoladi. Ikkala tomon bir faylni
  o'zgartirgan bo'lsa (yoki yetkazuvchi faylni qo'shgan / olib tashlagan) - ziddiyat: ilovada banner, Konfiguratorda
  "Доработки в базе" oynasi, farq, "Оставить мое" / "Взять поставщика". Mijoz o'zgarishi o'z-o'zidan yo'qolmaydi.
- Qatlam bilan sxema yuklanmasa dastur asos bilan ochiladi (baza o'zgarmaydi, xato administratorga ko'rsatiladi).
- Qatlam versiyalari tarixi bazada ("Версии": surat, farq, qaytarish), faylga chiqarish va fayldan yuklash (zip),
  `Savdo.exe -layer-export <papka>` / `-layer-import <papka>` (hamkor o'zgarishlarni git'da saqlashi va boshqa bazaga
  ko'chirishi uchun). SQLite -> PostgreSQL ko'chirish qatlam va versiyalarni ham ko'chiradi.

Tuzatish:
- `TestSQLite_APITokens` taxminan 256 ishga tushirishdan birida yiqilardi (token "00" bilan tugasa).

## 0.11.2 (2026-12-01)

Tuzatish:
- `irmoq run -backend sqlite` foydalanuvchilarni baza yonidagi `<baza>.auth.json` dan o'qiydi (qadoqlangan dastur bilan
  bir xil): bitta baza `Savdo.exe` bilan ham, Launcher / `irmoq run` bilan ham bir xil login va parollar bilan ochiladi.
  Sxema papkasida eski `auth.json` bo'lsa va baza yonida fayl bo'lmasa - avvalgidek o'sha.
- `scripts/release.ps1 -InstallDir <papka>`: tayyor fayllarni doimiy papkaga ham ko'chiradi.

## 0.11.1 (2026-12-01)

Tuzatish:
- Yuqori qism bitta qatorda (B63, Zavod Control uslubi): dastur nomi, "Главная" va ochiq formalar (ixcham yorliqlar),
  o'ngda qidiruv, mavzu, "Система", eng o'ngda masshtab. 0.11.0 dagi ikki qatorli variant o'rniga. Versiya dastur nomi
  ustidagi izohda; tor ekranda faol forma ko'rinish sohasiga suriladi.

## 0.11.0 (2026-12-01)

Platforma:
- Yuqori qism 1C uslubida (B63, barcha konfiguratsiyalar): 1-qator - dastur nomi, o'rtada qidiruv (Ctrl+K), o'ngda
  mavzu, foydalanuvchi va "Система" (til tanlash shu menyu ichida); 2-qator - "Главная", ochiq formalar yorliqlari,
  eng o'ngda masshtab. Bo'limlar (podsistemalar) chap panelda: joriy bo'lim ochiq, qolganlari sarlavha.

## 0.10.0 (2026-12-01)

Platforma (patternlar tahlili, `docs/irmoq_kitob_patternlari_tahlil_2026-12-01_1710.html`):
- Idempotentlik kaliti (B59): `Idempotency-Key` sarlavhasi `POST /catalogs/{name}`, `POST /documents/{name}` va
  `/hs/*` uchun; kalit va javob yozuv bilan bitta tranzaksiyada; takror so'rov yozmaydi va avvalgi javobni
  qaytaradi (`Idempotent-Replayed: true`), kalit boshqa so'rov bilan - 422 `idempotency_mismatch`.
- O'tkazishdan chiqarish izi (B60): o'chirilgan harakat, provodka va yozuvlar nusxasi shu tranzaksiyada
  `sys_unpost_log` ga (kim, qachon, sabab); admin uchun hujjatning "История" oynasi va `GET /api/v1/unpost-log`;
  SQLite -> PostgreSQL ko'chirishda ham ko'chadi. DELETE xatti-harakati o'zgarmadi.
- Maydon formati (B61): `pattern:` (anchorli RE2) va `pattern_message:` (tillar bo'yicha) - API, import va
  skriptda tekshiriladi, UI saqlashdan oldin ham tekshiradi; bazadagi eski qiymatlar o'qiladi.
- Patternlar daftari `docs/PATTERNS.md` (B62).

Savdo 1.0.1: kontragentda alohida `ИНН` (9 raqam) va yangi `ПИНФЛ` (14 raqam), ikkalasi ixtiyoriy va
formati tekshiriladi; sayt buyurtmasida xaridor ИНН yoki ПИНФЛ bo'yicha topiladi.

## 0.9.0 (2026-12-01)

Platforma:
- SI yordamchi (B33, OneBase "ИИ-помощник" namunasi): baza ichidagi chat jonli ma'lumot bo'yicha javob beradi.
  Standart holda O'CHIQ; admin sozlaydi (`#/ai`: protokol, manzil, model, kalit - kalit qayta ko'rsatilmaydi,
  `${env:NOM}` mumkin). Ikki protokol: `anthropic` (rasmiy Go SDK, standart model `claude-opus-5-5`) va `openai`
  (OpenAI-mos: DeepSeek, OpenAI, lokal Ollama / LM Studio). Model bazani faqat o'qiydi - so'rov tili orqali
  (`describe_data`, `run_query`: 200 qator, 30 soniya); har manbaning o'qish ruxsati tekshiriladi
  (`storage.PlanSources`: havola bo'ylab o'tish va ichki so'rovlar ham); qator cheklovi yoki yashirin maydoni bor
  foydalanuvchiga ma'lumot asboblari berilmaydi. Yangi tizim ruxsati `system: [ai]`. Javob matni xavfsiz
  chiziladi (faqat ichki `#/...` havolalar). Hujjat: `docs/ai_assistant.md`; AGENTS.md 20-qoida.
- MCP server (`irmoq mcp -schema <papka> [-overlay] [-db <baza.db>]`, stdio): tashqi SI agentlar uchun `check`,
  `describe`, `query`, `langref`, `check_script` - faqat o'qiydi.
- Davr yopuvchi hujjat (`closes_period: true`, B57): o'tkazishdan oldin ketma-ketlik tekshiruvi (409
  `sequence_broken`), o'tkazilgach taqiqlash sanasi, o'tkazishdan chiqarish - davr qayta ochiladi (faqat eng
  so'nggi yopilish). Skriptda `ledger_balances.<Registr>.list({account, as_of})` - hisob qoldiqlari subkonto
  kesimida. Tuzatish: faqat provodka yozgan hujjatni bekor qilishda taqiqlash sanasi tekshirilmasdi.
- Moslik namunalari: 0.8.0 va 0.9.0 bazalari (`standalone/testdata/compat/`).

Eslatma: Anthropic SDK bog'liqligi dastur hajmini taxminan 9 MB ga oshiradi (27 -> 36 MB).

## 0.8.0 (2026-12-01)

Platforma:
- Universal `irmoq.exe` (B48): bitta dastur - `run`, `pack`, `unpack`, `version`, `launcher`. Konfiguratsiya
  `pack` bilan tayyor dasturga Go'siz qadoqlanadi (sxema exe oxiriga zip sifatida qo'shiladi, `-lock` - ochib
  bo'lmaydigan), Windows belgisi va versiya ma'lumoti bilan; Konfiguratorda "Собрать программу"; reliz arxivi
  skripti (`scripts/release.ps1`: konsol va oynali dastur, sha256).
- Konfiguratsiyani yangilash (B50, 1C "Обновление конфигурации" namunasi): bazada konfiguratsiya relizi
  (`app_version`) saqlanadi, eski relizga qaytish rad etiladi (migratsiyadan oldin); yangilashdan oldin avtomatik
  zaxira; `kind: update_handler` (reliz bo'yicha bir martalik ishlov), ishlovda `catalogs.<X>.set(id, fields)`;
  `releases/<versiya>.md` - "Что нового" oynasi.
- Platforma yangilanganda moslik (B51): saqlash formatini bosqichma-bosqich yangilash (zaxira, bitta tranzaksiya),
  `min_platform` (konfiguratsiya talab qiladigan platforma versiyasi), 0.7.0 bazasi namunasi va moslik testi;
  AGENTS.md 18-19-qoidalar.
- Konfigurator: Tengo sintaks-yordamchi (B52) - til ma'lumotnomasi (har kontekst global'lari), avtoto'ldirish va
  izoh (hover); konfiguratsiya versiyalari tarixi (B54) - surat ("▶" dan keyin avtomatik va qo'lda), solishtirish,
  qaytarish; veb-otladchik (B53) - hujjat o'tkazish skripti va ishlovda to'xtash nuqtalari (shartli ham), qadam,
  o'zgaruvchilar, ifoda hisoblash; bajarish quruq, bazaga yozilmaydi.
- Subkonto turi nomi: `subconto_type`da `synonyms:`; yo'q bo'lsa yagona ma'lumotnomaning sinonimi (interfeysda
  identifikator o'rniga).
- Hujjatlar: platforma va konfiguratsiyani ishlatish yo'riqnomasi (`docs/irmoq_yoriqnoma_*.html`).

## 0.7.0 (2026-12-01)

Platforma:
- Reglament ishlari (`kind: scheduled_job`, OneBase `scheduled/` namunasi): cron jadvali, ishlov (`processor`) va
  parametr shablonlari ({{today}}, {{now}}, {{today|minus_days:N}}, {{today|start_of_month}}); ishga tushiruvchi
  `irmoqapi` va bitta faylli dasturda; tarix (oxirgi 50), yoqish/o'chirish, "Запустить" (`/api/v1/jobs`, admin).
- Ilova fayllar (1C "Присоединенные файлы"): ma'lumotnoma, hujjat va topshiriqqa fayl biriktirish (20 MB gacha,
  bazada saqlanadi; ruxsat va RLS obyektnikidek; HTML/SVG hech qachon sahifa sifatida ochilmaydi); SQLite ->
  PostgreSQL ko'chirishda fayllar ham ko'chadi; obyekt savatda o'chirilsa fayllari ham.
- Excel blank bosma shakl: `print_forms[].template: templates/x.xlsx` - kataklarda {maydon}, {bo'lim.maydon}
  (har qator uchun takrorlanadi), {sum:bo'lim.maydon}, {number}, {today}; uslub va birlashtirilgan kataklar
  saqlanadi; o'rinbosarlar sxema yuklanganda tekshiriladi.
- "Сообщить об ошибке" (OneBase namunasi): har xatoga kod (`E-XXXXXX`, xabarda ko'rinadi), hisobot matni (versiya,
  muhit, xato tafsiloti), fayl / nusxa / GitHub; `app.yaml` `support:` (qo'llab-quvvatlash aloqasi). Dastur o'zi
  hech narsa yubormaydi. Panic endi 500 `internal` (avval 400 edi).
- Savat (1C "Удаление помеченных объектов"): o'chirishga belgilanganlar ro'yxati va havolalar tekshiruvi bilan
  jismoniy o'chirish (admin).
- Hujjat kengaytmasi (`kind: document_extension`) va sxema qatlamlari (`-overlay`): pullik nashr asos
  konfiguratsiyani nusxalamasdan ustiga qo'yiladi; `kind: app_edition`.
- "О программе": ishlab chiqaruvchi, reliz, nashr, logotip va belgi (`app.yaml` vendor/version/copyright/website/
  edition/logo/icon).
- Ro'yxatlar: Excel'ga yuklash, ustun bo'yicha saralash, ustunlarni sozlash, hisoblagich kartalari (Hammasi /
  O'tkazilgan / Qoralama / Belgilangan), "Строк на странице", ro'yxat jami (`list_totals`).
- Interfeys: yangi zamonaviy mavzu (yorug' / qorong'i / tizimdagidek), masshtab, global qidiruv (Ctrl+K), ochiq
  sahifalar yorliqlari, tabel qismida "Итого" va klaviatura (Insert, Ctrl+Delete), saqlanmagan o'zgarish
  ogohlantirishi va Ctrl+S / Ctrl+Enter, hisobot
  diagrammalari (bar / line / pie), filtrda "Сегодня / Этот месяц / Этот год".
- Ierarxik ma'lumotnoma (`hierarchical: true`), dashbordni avtomatik yangilash (`refresh:`).

Savdo (konfiguratsiya, Standart):
- QQS: soliq rejimi sozlamada (aylanmadan soliq / soddalashtirilgan / umumiy), stavkalar konstantalarda,
  hujjat qatorlarida "Ставка НДС" va "Сумма НДС", `VatTurnover` registri, "НДС по месяцам".
- FINSOFT XK "О программе" ma'lumotlari va logotipi; "Счет на оплату" Excel blanki.

## 0.6.2 (2026-12-01)

- Hisobot: bo'sh natijada va sozlash panelida ortiqcha "null" yozuvi chiqmaydi.
- So'rov hisobotlarining `&From`/`&To` (shuningdek `DateFrom`/`DateTo`, `Begin`/`End`) sana parametrlari o'rnatilgan:
  berilmasa joriy oy (boshi / keyingi oy boshi), filtr formasida "Период с / Период по" nomi bilan; avval
  ular to'ldirilmaguncha hisobot hech narsa ko'rsatmasdi.

## 0.6.1 (2026-12-01)

- Hujjatdan nusxa olish ("Скопировать", 1C): yangi hujjat shu sarlavha va qatorlar bilan (raqamsiz, o'tkazilmagan).
- Hujjatlar ro'yxatida filtr: holat (o'tkazilgan/o'tkazilmagan), yaratilgan sana oralig'i, kontragent;
  API ro'yxatlarida umumiy oraliq filtri `maydon__from` / `maydon__to` (sana va butun son maydonlari).
- Guruhlab o'tkazish va o'tkazishni bekor qilish: ro'yxatda belgilangan hujjatlar, natija har biri bo'yicha.

## 0.6.0 (2026-12-01)

- Yangi o'zbek lotin alifbosi (alfavit.uz, 2026): interfeys (`uz-Latn`) va Savdo/demo sinonimlarida
  tutuq belgisi `ʼ` (U+02BC; oddiy `'` emas), o'zlashma so'zlarda `ц` -> `s` (`-tsiya` -> `-siya`), qolgan
  eski imlo izlari tuzatildi; test buni katalog va sxema sinonimlari uchun tekshiradi.
- Obyekt tarixi (1C "История изменений"): hujjat va ma'lumotnoma elementi ustidagi amallar (yaratish,
  tahrirlash, o'tkazish, bekor qilish, belgilash, bosqich) foydalanuvchi va vaqt bilan; formada "История".
- Forma vkladkalari (`form.groups[].page`) va ko'p qatorli matn (`multiline: true`).
- Ro'yxatlarda qidiruv maydoni (ma'lumotnoma, hujjatlar; server `?q=`).
- Ma'lumot registriga Excel/CSV'dan import (masalan narxlar ro'yxati).
- Hisobot: umumiy (admin) variantlar; Konfigurator konstruktorida hisoblanadigan ko'rsatkichlar va pivot.
- Konfigurator daraxtida jurnallar, bo'limlar, HTTP servislar; yangi HTTP servis shabloni.
- Barcha Tengo skriptlariga vaqt chegarasi (60 s; HTTP servis 30 s) — cheksiz tsikl so'rovni osib qo'ymaydi.
- Telefon ekranida hujjat formasi gorizontal toshib ketmaydi.
- Savdo: kontragentda telefon va manzil ("Контакты" vkladkasi), izohlar ko'p qatorli.

## 0.5.0 (2026-12-01)

Takomillashtirish ishi (reja va jurnal: `docs/irmoq_improvement_plan.md`).

Platforma:
- Taqiqlash sanasi (1C "Дата запрета изменения"): shu sanagacha hujjatni o'tkazish, bekor
  qilish va o'chirishga belgilash rad etiladi (409 `period_locked`); "Tizim" menyusida.
- Ketma-ketlikni tiklash (1C "Восстановление последовательности"): orqa sana bilan
  o'tkazilganda buzilgan sana belgilanadi; `POST /api/v1/repost` sanadan keyingi hujjatlarni
  xronologik qayta o'tkazadi (FIFO tannarx to'g'rilanadi), xatoda to'xtab davom ettiriladi.
- Skriptda sanaga ko'ra qoldiq: `balances.<R>.get(dims, sana)` (qulf va Smart Retry bilan).
- Avtomatik zaxira (`kind: app` -> `backup:`; SQLite VACUUM INTO, PostgreSQL pg_dump),
  "Резервные копии" sahifasi.
- Excel/CSV import: ma'lumotnomaga (hammasi yoki hech narsa, takrorlarni o'tkazish) va hujjat
  tabel qismiga; havolalar nom/artikul/STIR bo'yicha topiladi; tashqi kutubxonasiz xlsx o'quvchi.
- HTTP servislar: `kind: http_service`, `/hs/<servis>/<yo'l>`, Tengo ishlovchi (`request`,
  `respond`, `query`, bufer orqali ma'lumotnoma/hujjat yaratish), rol `http_services`.
- API tokenlar (integratsiya, Bearer) va sxemadan `GET /api/v1/openapi.json`.
- Kuzatuvchanlik: `slog` so'rov logi, `GET /metrics` (Prometheus), maxfiy qiymatlarni yashirish.
- Hisobotlar: Excel (.xlsx) eksport, foydalanuvchi sozlamalari (ustunlar, tartib, filtrlar),
  ish vaqtida guruhlash va ko'rsatkichlar, pivot (ustunlarga yoyish), hisoblanadigan
  ko'rsatkichlar (`calculated:`, aniq decimal), nomlangan variantlar, drill-down (guruhdan
  registr harakatlariga).
- Dashbordda tez amallar vidjeti (`view: actions`).
- `optional: true` barcha turlar uchun (bo'sh — NULL; bool bundan mustasno);
  `default_constant` ma'lumotnoma formasida; ПВР formulalari va mapping skriptlarida modullar.
- Tanlov maydoni va ro'yxatlar serverda qidiradi va faqat ko'rinayotgan havolalar nomini
  so'raydi (`?q=`, `?ids=`) — katta ma'lumotnomalar brauzerga to'liq yuklanmaydi; jurnal sahifalanadi.
- Ro'yxatlarda yaratilgan vaqti mahalliy vaqtda; audit yozuvlari UUIDv7 (barqaror tartib).
- `transfer` (SQLite -> PostgreSQL) tizim sozlamalarini ham ko'chiradi.
- Tabel qismi nomi skript global'i (`period`, `header` ...) bilan to'qnashsa — yuklash xatosi.

Savdo:
- Buyurtmani yopish hujjati (qolgan rezerv va jo'natilmagan qoldiq bo'shaydi).
- Qaytarish "qaytarish mumkin bo'lgan sotuvlar" registri bilan (qulf ostida tekshiruv).
- Inventarizatsiya hisob qoldig'ini hujjat sanasidan oladi.
- Internet-do'kon HTTP servisi (`Shop`: SKU bo'yicha qoldiq, buyurtma qabul qilish) va `ShopBot` roli.
- Xaridorlar bo'yicha rentabellik hisoboti, bosh sahifada tez amallar, avtomatik zaxira yoqilgan.

## 0.4.0 (2026-12-01)

- Ma'lumotnoma havolasi — qidiruvli tanlov maydoni (1C uslubi): nom va boshqa matn
  maydonlari (STIR) bo'yicha qidiruv, 8 ta moslik, "Показать все" (qidiruvli to'liq ro'yxat
  oynasi), "+" (oynada yaratish, yozilgan matn nomga o'tadi, ichma-ich ham), ⧉ (ochish),
  klaviatura (↑/↓, Enter, Esc). Barcha dasturlarda avtomatik.
- Hujjatga havola maydoni — hujjatlar ro'yxatidan (raqam va sana) tanlash.
- `kind: journal` — hujjatlar jurnali (bir nechta hujjat turi bitta ro'yxatda, umumiy
  ustunlar, ruxsat bo'yicha), bo'limlarda `Journal.X` elementi.
- `optional: true` endi havola maydonida ham (bazada NULL, FK saqlanadi).
- SQL zaxira so'zlari (`order`, `group`, `user` ...) maydon nomi sifatida sxema yuklashda
  aniq xato bilan rad etiladi (avval DDL bazada yiqilardi).
- Savdo: xaridor buyurtmasi (rezerv, bo'sh qoldiq nazorati), ta'minotchiga buyurtma,
  buyurtma asosida sotuv/kirim, jo'natiladigan buyurtmalar va rezervlar hisobotlari,
  hujjatlar jurnallari, umumiy `pricing` moduli.

## 0.3.0 (2026-12-01)

- Hisobot so'rovida o'rnatilgan sana parametrlari: `&Now`, `&Today`, `&MonthStart`,
  `&NextMonthStart`, `&QuarterStart`, `&YearStart` — berilmasa server joriy sanadan
  to'ldiradi; filtr formasida standart qiymat bo'lib chiqadi ("shu oy" KPI'lari).
- So'rov natijasidagi havola ustunlari turini saqlaydi (`PlanColumn.Ref`): hisobot va
  diagrammada UUID o'rniga nom.
- Bosma shakl: `translations` (sarlavha, heading, footer tillar bo'yicha) va
  `totals: [ustunlar]` — "Jami" qatori, decimal aniq yig'iladi.
- UI: hujjat harakatlari va dashbord vidjetlari foydalanuvchiga ruxsat etilganlari bilan
  cheklanadi (masalan sotuvchiga tannarx ko'rinmaydi).
- Savdo konfiguratsiyasi: oy KPI'lari, rentabellik, sotuv va foyda hisobotlari, qarzlar
  qaydnomasi, pul oqimi, nakladnoylar, rollar (sotuvchi, omborchi, rahbar), qatorda summa.

## 0.2.0 (2026-12-01)

`v0.1.0`dan (2026-09-27) beri 49 ta commit.

### Skript va o'tkazish
- `balances.<Registr>.list(filter)` — qism-kalit bo'yicha barcha qoldiq qatorlari (FIFO
  partiyalari), qulf va Smart Retry bilan; `Tx.ListBalances`.
- Registrda `lock_by` — qulf granulyarligi (o'tkazish, qoldiq o'qish, Unpost bir xil).
- Skriptda `document_id`, `period`, `constants` global'lari.
- Umumiy skript modullari: sxemadagi `modules/<nom>.tengo`, `import("nom")`.
- `ledger_balances.<Ledger>.get` — provodka qoldig'i, Smart Retry bilan.
- Hujjatda `on_change:` — maydon o'zgarganda formani to'ldiradigan skript (1C ПриИзменении).
- Uzluksiz hujjat raqami: `numbering.assign: post`.

### Metadata
- `kind: constants` — konstantalar (bitta qatorli jadval, `default:`), maydonda `default_constant:`.
- `kind: subsystem`, `kind: app` — interfeys bo'limlari, dastur sarlavhasi, bosh sahifa dashbordi.
- `optional: true` — ixtiyoriy matn maydoni.
- `choice_filter` — havola tanlovini cheklash.
- Yangi turlar storage/API/UI bilan: `task`, `processor`, ПВХ (`chart_of_characteristics`,
  filtr va GIN indeks), ПВР + `calculation_register` (siqib chiqarish, Перерасчет),
  `chart_of_accounts_mapping` (tarjima va jurnalga yozish).
- `audit_trail` (noperiodik ma'lumot registri, `sys_audit_log`).

### Xavfsizlik
- RBAC: rollar (`roles/*.yaml`), foydalanuvchilar, ruxsat tekshiruvi; qator darajasi (RLS:
  hujjat, ma'lumotnoma, registr, ma'lumot registri, buxgalteriya registri — hisob va
  subkonto bo'yicha); maydonni yashirish (`hidden_fields`).
- TOTP (ikki bosqichli kirish), OIDC/SSO (PKCE, guruh -> rol), login urinishlari cheklovi.

### Saqlash va migratsiya
- Migratsiya: yangi obyekt jadvallari, mavjud jadvalga ustun qo'shish; buzuvchi rejim
  (DROP, RETYPE; SQLite'da jadvalni qayta qurish) — faqat `allow_destructive`.
- Saqlash formati tartibli raqam (yangiroq bazani eski dastur ochmaydi).
- SQLite zaxira va tiklash (`-backup`, `-restore`, `-backup-keep`).
- FK xatosi maydon va qiymatni nomlaydi (`bad_reference`); PostgreSQL ulanish puli;
  registr/ledger jadvallarida `recorder_id` indeksi.

### Interfeys
- Menyu bo'limlari: yuqorida tablar, chapda yig'iladigan guruhlar, "Tizim" menyusi.
- Dashbordda KPI kartochkalari (`view: total` so'rov hisobotida ham).
- Konstantalar sahifasi, hujjat havolasi raqami bilan, platforma versiyasi sarlavhada.
- Konfigurator: rol dizayneri (RLS bilan), maydonlar muharriri, yangi turlar shablonlari.
- `irmoq-build -gui` — native WebView2 oynali `.exe`; mos kelmaydigan eski bazani
  zaxiraga olib, yangi baza bilan boshlash taklifi.
- `-version` bayrog'i: `irmoqapi`, `irmoq-build`, yig'ilgan dasturlar.

### Konfiguratsiyalar
- `configs/savdo` — kichik savdo korxonasi uchun dastur (FIFO tannarx, qarzlar,
  kassa/bank, ombor amallari, narxlar, bo'limlar), qarang `docs/savdo_plan.md`.

## 0.1.0 (2026-09-27)

Birinchi belgilangan holat: metadata (13 tur), PostgreSQL va SQLite, o'tkazish va bekor
qilish, so'rov tili, HTTP/JSON API, veb-UI, Konfigurator, Launcher, `irmoq-build`, i18n.
