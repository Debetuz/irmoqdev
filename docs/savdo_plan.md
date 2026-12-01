# "Savdo" — kichik korxona uchun yengil dastur (IRMOQ konfiguratsiyasi)

Holat: reja tasdiqlandi (2026-12-01, "ок бошла"); 1-bosqich QURILDI.

## Maqsad

1C UNF katta bo'lgan kichik savdo korxonasi uchun oddiy dastur: xarid, sotuv, ombor,
qoldiq, kontragent qarzlari, kassa/bank, FIFO tannarx, yalpi foyda. Dastur IRMOQ
konfiguratsiyasi (YAML + Tengo) sifatida quriladi; platformada yetishmagan narsa
dastur talabi bilan, OneBase (`_git_backup/ext/onebase/examples/trade`) namunasida
qo'shiladi.

## Qabul qilingan qarorlar (2026-12-01, AskUserQuestion)

1. Birinchi navbatda — **savdo** (ishlab chiqarish va xizmat ko'rsatish keyin).
2. Tannarx — **FIFO, partiyalar bo'yicha** (OneBase `ПартииТоваров` + `СписатьТоварыФИФО`).

## OneBase'da FIFO qanday qurilgan (o'qildi, `src/утлиты.module.os`)

- Registr `ПартииТоваров`: o'lchovlar Номенклатура, Склад, Организация, ДатаПоставки;
  resurslar Количество, Сумма.
- O'tkazishda: (1) BARCHA tovarlar bo'yicha (tovar, ombor, tashkilot) qulflanadi —
  partiya sanasiz, ya'ni qism-kalit bo'yicha; (2) shu qism-kalit bo'yicha barcha
  partiyalar qoldig'i o'qiladi, partiya sanasi bo'yicha tartiblanadi; (3) yetarlilik
  tekshiriladi; (4) qatorma-qator eng eski partiyadan hisobdan chiqariladi,
  oxirgi qisman partiya summasi proporsional.
- Orqa sana bilan kiritilganda tannarx noto'g'ri bo'lib qoladi — buning uchun alohida
  "Пересчитать себестоимость" ishlovi bor.

## Platformada yetishmaydigan narsalar (kod tekshirildi)

| # | Nima | Nega kerak | OneBase'da |
|---|---|---|---|
| P1 | Skriptda registr qoldig'ini **qism-kalit** bo'yicha ro'yxat qilib o'qish, qulf va Smart Retry bilan | FIFO: (tovar, ombor) bo'yicha barcha partiyalar. Hozir `balances.X.get` barcha o'lchovlarni talab qiladi, `query.run` esa qulfsiz | `Остатки()` + `БлокировкаДанных` |
| P2 | Registrda qulf granulyarligi (`lock_by: [o'lchovlar]`) | Harakat yozuvchi va partiyalarni o'qiydigan hujjatlar BIR XIL qulf kalitini olishi shart, aks holda ikki parallel sotuv bitta partiyani ikki marta hisobdan chiqaradi | blokirovka maydonlari |
| P3 | Konstantalar (tashkilot, QQS stavkasi, sozlamalar) | Har hujjatda takrorlanmasligi uchun | `constants/` |
| P4 | Excel'dan import (tovar, kontragent, boshlang'ich qoldiq) | Kichik korxona ma'lumotni Excel'dan olib keladi | `импорт_номенклатуры`, `выгрузка_в_excel` |
| P5 | Hujjatlar jurnali (bir nechta hujjat turi bitta ro'yxatda) | "Ombor hujjatlari", "Pul hujjatlari" | `journals/` |
| P6 | Tannarxni qayta hisoblash (orqa sana bilan kiritilganda) | FIFO to'g'riligi | `ПересчитатьСебестоимость` |

P1 va P2 — birinchi navbat (ularsiz FIFO xavfsiz emas). P6 — eng murakkab (hujjatlarni
qayta o'tkazish zanjiri), oxiriga qoldiriladi; unga qadar dastur faqat joriy sana bilan
ishlashni tavsiya qiladi.

## Bosqichlar

Har bosqich: platforma qismi (test bilan) -> konfiguratsiya -> brauzerda sinov -> commit.
Konfiguratsiya papkasi: `configs/savdo/` (demo sxemadan alohida).

- [x] **1. FIFO poydevori** (2026-12-01): P1 + P2; ma'lumotnomalar (Tashkilotlar, Kontragentlar,
  Tovarlar, O'lchov birliklari, Omborlar); registrlar Qoldiq, Partiyalar, Yalpi foyda;
  hujjatlar Kirim (xarid), Sotuv. Qabul mezoni: ikki kirim (turli narx) -> sotuv eng
  eski partiyadan, oxirgi qism proporsional; qoldiq yetmasa rad; Unpost partiyani
  qaytaradi; parallel ikki sotuv bitta partiyani ikki marta yemaydi (Postgres testi).
- [x] **2. Hisob-kitob va pul** (2026-12-01): registrlar Kontragent qarzlari, Pul (kassa/bank);
  hujjatlar Kassaga kirim/chiqim, Bank kirim/chiqim; Kirim va Sotuv qarz yozadi.
- [x] **3. Ombor amallari** (2026-12-01): Ko'chirish (partiya tannarxi bilan), Hisobdan chiqarish,
  Inventarizatsiya, Xaridordan qaytarish.
- [x] **4. Konstantalar (P3)** (2026-12-01) va narxlar (ma'lumot registri Narxlar, sotuvda narx
  avtomatik).
- [x] **4a. Menyu bo'limlari (podsistemalar)** (2026-12-01) — Ibrohim so'rovi (2026-12-01, skrinshot):
  yuqorida bo'limlar paneli (Bosh sahifa, Sotuv, Xarid, Kassa va bank, Ombor, Sozlamalar),
  chapda tanlangan bo'limning guruhlari, bosh sahifada ko'rsatkichlar. OneBase `subsystems/`.
- [x] **5. Hisobotlar, dashbord, bosma shakllar** (2026-12-01): qoldiq, yalpi foyda, qarzlar,
  pul aylanmasi; schyot-faktura/nakladnoy; rollar (sotuvchi, omborchi, rahbar).
- [x] **6. Buyurtmalar** (2026-12-01): xaridor buyurtmasi, rezerv, yetkazib beruvchiga buyurtma.
- [x] **7. Excel import (P4)** (2026-12-01; jurnallar — 6-bosqichda): ma'lumotnomaga va hujjat tabel qismiga xlsx/CSV'dan (qarang docs/irmoq_improvement_plan.md).
- [x] **8. Tannarxni qayta hisoblash (P6)** (2026-12-01): ketma-ketlikni tiklash — `POST /api/v1/repost`, UI "Восстановление последовательности" (qarang docs/irmoq_improvement_plan.md, S4).

## Ochiq savollar (tegishli bosqichda so'raladi)

- QQS: hisoblanadimi, qaysi rejim (umumiy / soddalashtirilgan)?
- Bir nechta tashkilot bitta bazada kerakmi (OneBase'da partiyalar tashkilot bo'yicha)?
- Valyuta: faqat so'mmi?

## Vaqt hisobi (Ibrohim so'rovi, 2026-12-01: oxirida so'raganda aytiladi)

Manba — git commit vaqtlari (taxmin emas). Har ish sessiyasi boshlanish/tugash vaqti
va har bosqich tugagan commit shu yerga yoziladi; jami — sessiyalar yig'indisi
(tanaffuslar hisobga olinmaydi) va kalendar muddati alohida beriladi.

| Sessiya | Boshlandi | Tugadi | Nima qilindi |
|---|---|---|---|
| 1 | 2026-12-01 ~02:00 (+05) | davom etmoqda | reja (commit 8bdaf9c 02:17), 1-bosqich: P1/P2 + FIFO kirim/sotuv (commit shu sessiyada) |

## 1-bosqich natijasi (2026-12-01)

Platforma: `balances.<Registr>.list(filter)` (qism-kalit bo'yicha barcha nolmas
qoldiq qatorlari, o'lchovlar tartibida; filtr qulflanadi va qulfdan keyin
`Tx.ListBalances` bilan qayta o'qiladi — farq bo'lsa Smart Retry);
registrda `lock_by` (harakat yozish, get/list va Unpost — hammasi bir xil
qulf granulyarligida); skriptda `document_id`, `period`; UI'da hujjatga havola
hujjat raqami bilan. Konfiguratsiya `configs/savdo/`: Units, Items, Warehouses,
Counterparties; Stock, Batches (`batch: ref Document.Purchase`), GrossProfit;
Purchase, Sale (FIFO, based_on Purchase). Testlar: `businesslogic/balances_list_test.go`,
`api/savdo_fifo_test.go` (SQLite + Postgres, parallel 5 sotuv -> aniq 2 tasi o'tadi).
Brauzerda tasdiqlandi (tannarx 2x100 + 1x110 = 310).

Ma'lum kamchiliklar: hujjat harakatlari jadvali tor ekranda oxirgi ustunni qisadi;
`period`/`document_id` nomli tabel qism global'ni bekitadi (tekshiruv yo'q);
orqa sana bilan kiritilgan kirim tannarxni qayta hisoblamaydi (8-bosqich).

## 2-bosqich natijasi (2026-12-01)

Konfiguratsiya: CashAccounts (kassa/bank), CashFlowItems (`kind`: settlements | expense |
income); registrlar Settlements (+ bizga qarz, − biz qarzmiz), Cash, CashFlow; hujjatlar
CashIn (PK-), CashOut (PC-, operativ rejimda qoldiq nazorati), CashTransfer (PO-).
Purchase va Sale endi Settlements yozadi; CashIn Sale asosida, CashOut Purchase asosida
to'ldiriladi. Platforma: `optional: true` (hozircha faqat string; bo'sh qiymat ""
saqlanadi, UI talab qilmaydi), `GET /favicon.ico` -> 204. Testlar: `api/savdo_money_test.go`
(SQLite + Postgres), `metadata/optional_test.go`; brauzerda pul kirimi izohsiz o'tkazildi.

Kamchiliklar: qarz kontragent bo'yicha umumiy (hujjat/shartnoma bo'yicha emas);
ixtiyoriy maydon faqat matn uchun; Catalog atributlarida optional API'da sinalmagan.

## 3-bosqich natijasi (2026-12-01)

Platforma: umumiy skript modullari — sxemadagi `modules/<nom>.tengo`, skriptda
`m := import("nom")` (OneBase `.module.os` tengdoshi; Run, RunFill, RunProcessor;
modul matni sxema versiyasiga kiradi; modul global'larni ko'rmaydi — sof funksiyalar).
Konfiguratsiya: `modules/fifo.tengo` (lots/available/take); Batches endi OneBase'dagidek
faqat partiya SANASI bilan (`batch` o'lchovi olib tashlandi — inventarizatsiya ortig'i va
qaytarish ham partiya ochishi uchun); yangi hujjatlar Transfer (KO-), WriteOff (HC-,
sabab bilan), Inventory (INV-, kamomad FIFO bo'yicha, ortiqcha — yangi partiya),
CustomerReturn (QT-, sotuvdagi tannarx bilan, sotilgandan ortiq qaytarish rad etiladi,
Sale asosida); yangi registr Losses (yo'qotishlar). Testlar: `api/savdo_stockops_test.go`,
`businesslogic/modules_test.go`; brauzerda inventarizatsiya kamomadi tasdiqlandi.

Kamchiliklar: qaytarishdagi "avval qaytarilgan" tekshiruvi `query.run` orqali — qulfsiz
(bir vaqtda ikki qaytarish chegarani oshirishi mumkin); inventarizatsiya hisobdagi
qoldiqni o'tkazish paytidagi holat bo'yicha oladi (orqa sana bilan — noto'g'ri);
modul ПВР formulalari va mapping skriptlarida hali ulanmagan.

## 4-bosqich natijasi (2026-12-01)

Platforma: `kind: constants` (bitta qatorli `constants` jadvali, ustunlar NULL qabul
qiladi, `default:`; `GET/PUT /api/v1/constants`, o'qish hammaga ochiq, yozish — admin;
skriptlarda `constants` global'i — o'tkazish, asosida kiritish, ishlov, on_change;
UI "Konstantalar" sahifasi); maydonda `default_constant:` (yangi hujjatda standart
qiymat, Link'da tur mosligi tekshiriladi); hujjatda `on_change:` (1C ПриИзменении:
`POST /documents/{name}/on-change`, skriptda `header`, `row`, `set_header`, `set_row`,
`query`, `constants`; bazaga yozmaydi); `optional` endi ma'lumotnoma yaratishda ham.
2026-08-21'dagi "konstantalar metadata'dan tashqarida" qarori shu bilan bekor qilindi.
Konfiguratsiya: konstantalar (tashkilot nomi, asosiy ombor, asosiy kassa, ustama %),
Prices ma'lumot registri; sotuvda tovar tanlanganda narx (Prices, bo'lmasa oxirgi kirim
narxi + ustama). Testlar: `api/savdo_constants_test.go` (SQLite + Postgres); brauzerda
tasdiqlandi.

Kamchiliklar: `default_constant` ma'lumotnoma formasida ishlatilmaydi (faqat hujjat);
on_change faqat foydalanuvchi o'zgartirganda (asosida kiritishda emas); narx turlari yo'q.

## 4a-bosqich natijasi (2026-12-01): menyu bo'limlari

Platforma: `kind: subsystem` (nom, sinonim, `icon` — o'rnatilgan SVG to'plami, `order`,
`dashboard`, `groups[].items: ["Document.Sale", ...]`, Link'da mavjudligi tekshiriladi)
va `kind: app` (dastur sarlavhasi, `home_dashboard`). UI: podsistemalar bo'lsa — to'q
yuqori panel (sarlavha, til, "Tizim" menyusi: so'rov konsoli, konstantalar,
foydalanuvchilar, hisob), bo'limlar tablari, chapda joriy bo'limning yig'iladigan
guruhlari (holati localStorage'da), ☰ chap panelni yashiradi; hech bir bo'limga kirmagan
obyektlar avtomatik "Boshqalar" tabida; ruxsat etilmagan obyektlar ko'rinmaydi;
podsistemasiz sxemalarda eski menyu. Dashbordda `view: total` endi so'rov hisobotida
ham (qiymat — birinchi qator ustuni), KPI kartochkalari bir qatorda bir nechta.
Savdo: app.yaml, 6 bo'lim (Sotuv, Xarid, Kassa va bank, Ombor, Hisobotlar, Sozlamalar),
bosh sahifa: tushum, yalpi foyda, pul, ombor qiymati, debitorlik, kreditorlik, qoldiq
diagrammasi. Brauzerda tasdiqlandi.

Kamchiliklar: KPI davrsiz (butun davr, "shu oy" emas — dashbord parametrlari yo'q);
vidjetni yangilash tugmasi (↻) yo'q; global qidiruv va "Vkladki" (ochiq oynalar) yo'q.

## 5-bosqich natijasi (2026-12-01, IRMOQ 0.3.0)

Platforma: hisobot so'rovida o'rnatilgan sana parametrlari (`&MonthStart` va h.k.),
so'rov natijasida havola ustunlari (`PlanColumn.Ref`), bosma shaklda `translations` va
`totals`, UI ruxsat bo'yicha harakat/vidjetlarni yashiradi. Konfiguratsiya: oy KPI'lari
(tushum, yalpi foyda, rentabellik %), SalesByMonth, ProfitByItem, TopCustomers, Debts,
CashFlowByItem; Purchase/Sale qatorlarida `amount` (formada o'zi hisoblanadi, o'tkazishda
miqdor x narx bilan tekshiriladi); nakladnoylar (4 tilda, jami bilan); rollar Seller,
Storekeeper, Manager. Testlar: `api/savdo_reports_test.go`, `api/savdo_roles_test.go`.
Brauzerda tasdiqlandi.

Kamchiliklar: KPI'lar faqat joriy oy (oldingi oy bilan solishtirish yo'q); bosma shaklda
summa so'z bilan ("summa propis") va logotip yo'q; rollar uchun foydalanuvchi atributi
bo'yicha cheklov (masalan sotuvchi faqat o'z ombori) sozlanmagan.

## 6-bosqich natijasi (2026-12-01, IRMOQ 0.4.0)

Konfiguratsiya: CustomerOrder (ZK-, holatlar, rezerv bo'sh qoldiqdan oshmaydi), SupplierOrder
(BZ-), registrlar Reserves (lock_by tovar+ombor), OrdersToShip, OrdersToReceive; Sale va
Purchase ixtiyoriy `customer_order`/`supplier_order` bilan (buyurtma asosida to'ldiriladi,
jo'natilgan/kelgan qism va rezerv yechiladi; buyurtmasiz sotuv boshqalarning rezervini
olmaydi); jurnallar SalesDocs, WarehouseDocs, MoneyDocs; hisobotlar OrdersToShipReport,
ReservesReport; `modules/pricing.tengo`. Platforma: qidiruvli tanlov maydoni, hujjatga
havola tanlovi, `kind: journal`, ixtiyoriy havola, SQL zaxira so'zlari tekshiruvi.
Testlar: `api/savdo_orders_test.go`, `metadata/journal_test.go`. Brauzerda tasdiqlandi.

Kamchiliklar: buyurtmani "yopish" holati rezervni avtomatik bo'shatmaydi (o'tkazishni bekor
qilish kerak); jurnal har turdan oxirgi 200 tasini ko'rsatadi (sahifalash yo'q);
`created_at` ro'yxatlarda UTC sifatida ko'rsatiladi (oldindan bor kamchilik).
