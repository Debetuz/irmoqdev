# `document` — IRMOQ: Document Lifecycle (2026-09-05)

`ROADMAP.md`da audit qilinganidek, `posting.Post()` hujjatni yaratish yoki
"ўтказилган" holatini bekor qilish mexanizmisiz, "hujjat allaqachon mavjud"
deb faraz qilar edi. Bu paket aynan shu teshikni yopadi: **Create**,
**Update**, **Unpost** — uchtasi ham sof storage-darajali operatsiyalar,
Tengo skript bilan ish ko'rmaydi.

```
Create(header, sections)  ──► BeginTx ──► BulkInsert(header) ──► BulkInsert(har bo'lim) ──► Commit
                                            (bitta tranzaksiya — yoki hammasi, yoki hech narsa)

Update(id, header?, sections?) ──► posted tekshiriladi (Find) ──► BeginTx
                                     │                                │
                              posted=true bo'lsa                     ├─► Tx.Update(header) — QISMAN, faqat berilgan maydonlar
                              DARHOL rad etiladi                     └─► har bo'lim uchun: DeleteWhere(doc_id) + BulkInsert (TO'LIQ almashtirish)
                                                                            └─► Commit

Unpost(id) ──► posted tekshiriladi ──► shu recorder'ning harakatlari topiladi
                                          │            (Find, registr VA ledger bo'yicha)
                                    BeginTx ──► Lock (registr+ledger kalitlari BITTA chaqiruvda,
                                          │            Deterministic Lock Ordering)
                                    HasLaterMovement + HasLaterLedgerEntry — HAR bir kalit uchun
                                          │
                                    topilsa → Rollback, xato ("avval X'ni Unpost qiling")
                                          │
                                    topilmasa → DeleteWhere(recorder_id) har registr VA har ledger uchun
                                          │
                                    Tx.Update(posted=false) ──► Commit
```

## Nega `posting`ning tengdoshi, ustidagi qatlam emas

`document` — `metadata` va `storage`ga bog'liq, `businesslogic`ni HAM,
`posting`ni HAM import qilmaydi. `posting.Post()`ning o'zi (Tengo bilan
ishlaydigan, murakkab, Smart-Retry'li orkestratsiya) allaqachon ishlaydi —
uni bu yerga ko'chirish yoki bu yerdan chaqirish import siklining oldini
olish uchun ortiqcha murakkablik qo'shar edi, hech qanday foyda bermasdan.

Ikki paket orasidagi YAGONA integratsiya nuqtasi — `posting.Post()`ning
o'zi (2026-09-05'dan boshlab) muvaffaqiyatli Commit'dan OLDIN, Movement
BulkInsert bilan BIR XIL tranzaksiyada, hujjatni `posted=true` deb
belgilaydi (`tx.Update(docTable, ...)`). Bu — avval "ЕТИШМАЙДИГАН боғлаш"
deb ROADMAP.md §2.1'da topilgan joy — endi tuzatilgan.

Demak: hujjatni **Post** qilish uchun hamon `posting.PostDocument()`
to'g'ridan-to'g'ri chaqiriladi (bu paket buni o'rab olmaydi) — bu paket
FAQAT Create/Update/Unpost'ni beradi. To'liq tsikl misoli uchun
`document_test.go`dagi `TestIntegration_FullLifecycle`ga qarang.

## Create — validatsiya qat'iy, xato ERTA

`Document.HeaderFields`dagi HAR BIR maydon berilgan bo'lishi SHART (barchasi
DB darajasida NOT NULL — qarang: `storage/postgres/ddl.go`, `documentDDL`).
Har bir qiymat turi ham tekshiriladi: `decimal` maydon FAQAT `string`
sifatida qabul qilinadi (`AGENTS.md` rule 1 — "float64 QABUL QILINMAYDI"
shu yerda ham amal qiladi, DB xatosigacha YETMASDAN). Noma'lum maydon nomi
(masalan AI tomonidan generatsiya qilingan skriptdagi tipografik xato) —
`errUnknownField` bilan, DARHOL, aniq xabar bilan rad etiladi.

Header + har bir tabel qismi BIR XIL tranzaksiyada yoziladi — qisman
muvaffaqiyat (masalan header yozildi, lekin bitta bo'lim yozilmadi) FIZIK
JIHATDAN mumkin emas.

### Tabel qismi jadvallari — "id"siz Record

Hujjat tabel qismi jadvallari kompozit `PRIMARY KEY (doc_id, line_no)`
bilan aniqlanadi — sinтетик `id` ustuni UMUMAN yo'q (qarang: `ddl.go`,
`documentDDL`). Bu paket bunday qatorlarni `storage.Record{ID: "", ...}`
bilan yozadi — `storage.Record.ID`ning bo'sh bo'lish imkoniyati aynan shu
ehtiyoj uchun 2026-09-05'da `storage`ga qo'shildi (qarang:
`storage/README.md`).

## Raqam — Create ichida, bir xil tranzaksiyada (2026-09-17)

`doc.Numbering != nil` bo'lsa, `Create` yozuvdan OLDIN shu tranzaksiyada
`tx.NextNumber(doc.Name, periodKey)` chaqiradi va `number` ustunini o'zi
to'ldiradi (chaqiruvchi bera olmaydi — `validateHeader` uni noma'lum maydon
sifatida rad etadi). Xato bo'lsa (masalan tartib `length` xonaga sig'masa)
butun tranzaksiya Rollback bo'ladi: na hujjat, na sarflangan raqam qoladi.

Davr kaliti YARATISH vaqtidan olinadi (hujjatdagi "sana" maydonidan emas) —
sabab metadata/README.md'da, "Hujjat raqami" bo'limida.

## SetDeletionMark — o'chirish belgisi (2026-09-18)

`SetDeletionMark(ctx, store, doc, id, mark)` — 1C'dagi "пометка удаления":
`deleted` ustunini o'rnatadi yoki olib tashlaydi, qator bazadan
O'CHIRILMAYDI. Belgi allaqachon kerakli holatda bo'lsa — hech narsa
qilinmaydi (xato emas).

O'tkazilgan hujjatni belgilash 1C'dagidek uni AVVAL o'tkazishdan chiqaradi:
`Unpost`ning ichki qismi (`unpostDocument`) oxirgi yozuvga `"deleted": true`
qo'shib, BITTA tranzaksiyada bajariladi. Demak Unpost'ning barcha
xavfsizlik shartlari amal qiladi — keyingi hujjat bloklasa (0.59 dan faqat tartibga bog'liq registrda),
`ErrLaterDocumentExists` qaytadi va hujjat o'zgarmaydi.

Belgilangan hujjatni o'tkazishni `posting` rad etadi
(`posting.ErrMarkedForDeletion`) — bu paketlar bir-birini import qilmaydi,
tekshiruv hujjat qatorining `deleted` ustuni orqali.

## Update — header QISMAN, tabel qismi TO'LIQ almashtiriladi

Bu ikki xil semantika ATAYLAB tanlangan: header maydonlari ko'pincha
BITTA-IKKITA (masalan izoh, raqam) o'zgaradi — optimistic concurrency
bilan qisman `Tx.Update` yetarli va samarali. Tabel qismi esa (qatorlar
ro'yxati) odatda BUTUNLAY qayta yoziladi (qator qo'shilishi/o'chirilishi/
tartibi o'zgarishi mumkin) — "qaysi qator o'zgardi, qaysi qo'shildi" degan
diff'ni hisoblashdan ko'ra, `DeleteWhere(doc_id=...)` + qayta `BulkInsert`
SODDAROQ va XATOGA KAM MOYIL (ROADMAP.md, "мукаммалроқ ечим" tamoyili —
soddalik va to'g'rilik tezlikdan ustun).

`posted == true` bo'lsa — DARHOL, Unpost'ga yo'naltiruvchi xato bilan rad
etiladi (1С'dagi "ўтказилган ҳужжат таҳрирланмайди" qoidasi — bu yerda
Go xatosi sifatida, TengoScript'ga yetib bormasdan).

**Sentinel xatolar (2026-09-14)** — `errors.Is` bilan tanib olinadi, `api`
ularni 409 Conflict'ga xaritalaydi (xato matnlari o'zgarmagan):
`ErrAlreadyPosted` (o'tkazilgan hujjatni Update), `ErrNotPosted`
(o'tkazilmagan hujjatni Unpost), `ErrLaterDocumentExists` (Unpost
xavfsizlik sharti — pastda). Qayta Post esa `posting.ErrAlreadyPosted`
bilan rad etiladi (`posting` paketi — avval harakatlarni ikkilantirardi).

## Unpost — Append-Only'dan 2026-09-05'da ONGLI ravishda ochilgan istisno

Batafsil tarixi va zidlik: `CLAUDE.md`, "Unpost va Append-Only qoidasi"
(2026-09-05). Qisqacha: avvalgi qaror (registrlarga tuzatish FAQAT storno
orqali) foydalanuvchi bilan ikki marta `AskUserQuestion` orqali aniq
zidlik ko'rsatilgach, ONGLI ravishda bekor qilindi — Unpost endi HAQIQIY
`DELETE` (`storage.Tx.DeleteWhere`, `AGENTS.md` rule 8'ning tor istisnosi).

Xavfsizlik sharti (to'liq Sequence Tracker, ROADMAP.md §6.2, hali
qurilmagan, TALAB QILINMAYDI):

> Ushbu hujjatning har bir Movement'i tegishli (registr, o'lchov) kaliti
> bo'yicha — shu hujjatning davridan (`period`) KEYIN, BOSHQA hech qanday
> hujjat o'sha kalitga harakat yozmagan bo'lsagina Unpost ruxsat etiladi.

Tekshiruv tartibi (poyga holatlaridan himoyalangan):

1. Ushbu hujjat yozgan (registr, kalit) juftliklari `Find` orqali
   topiladi (recorder_id bo'yicha), har bir kalit uchun ENG KECHKI
   `period` saqlanadi.
2. `Tx.Lock` — xuddi `posting.Post()`dagi kabi, Deterministic Lock
   Ordering (boshqa parallel Post/Unpost bilan poyga holati bo'lmasligi
   uchun qulf OLINGANDAN keyin tekshiruv qilinadi).
3. `Tx.Update(posted=false, version)` (2026-12-28) - harakatlarga tegişdan oldin: 1-qadamda öqilgan holat eskirgan
   bölsa (qulf kutilganda hujjat qayta ötkazilgan) şu yerda `ErrStaleState`.
4. `Tx.HasLaterMovement` — HAR bir kalit uchun. Birortasi `Found` bo'lsa —
   DARHOL rad etiladi, xato matnida `LaterMovement.BlockingRecorderID`
   (aynan QAYSI hujjatni oldin Unpost qilish kerakligi) ko'rsatiladi.
5. Hammasi xavfsiz bo'lsa — `Tx.DeleteWhere(recorder_id=...)` har bir
   `Document.PostRegisterDefs()` registri uchun, bitta tranzaksiyada.

### Ledger (AccountingRegister) tengdoshi — Bosqich B (2026-09-06)

Yuqoridagi TO'LIQ mexanizm `Document.PostLedgerDefs()`ga ham qo'llanildi
(AskUserQuestion orqali tanlangan variant: "To'liq HasLaterMovement
kengaytmasi hozir qurilsin" — muqobil "tekshiruvsiz oddiy o'chirish" RAD
ETILDI). Ledger jadvali ASIMMETRIK bo'lgani uchun (bitta qator debit VA
credit hisobga, har birining o'z subconto to'plami bilan tegishli) bu
oddiy nusxa ko'chirish emas:

1. Har bir `ledger_<Nom>` qatoridan IKKITA "tegilgan tomon" chiqariladi
   (debit va credit, o'z subconto'si bilan) — har biri alohida
   deduplikatsiya qilinadi (eng kechki `period` saqlab).
2. **Qulflash kaliti — FAQAT hisob nomi bo'yicha** (`posting.
   lockKeysForLedgers` bilan BIR XIL granulyarlikda — bu MUHIM: agar
   Post() nom bo'yicha, Unpost() esa UUID bo'yicha qulflasa, ikkalasi
   HAQIQATDA bir-birini bloklamay qolar edi, chunki advisory-lock raqami
   matnning o'zidan hisoblanadi). Ledger qatorida faqat `AccountID` (UUID)
   saqlanadi — nomga qaytarish uchun `chart.Accounts`dan bir martalik
   teskari xarita (`AccountID -> Name`) quriladi.
3. **Xavfsizlik tekshiruvi (`Tx.HasLaterLedgerEntry`) — nozik
   granulyarlikda**, (ledger, AccountID, subconto) bo'yicha — bu ATAYLAB
   qulflash kalitidan KENGROQ aniqlikda, chunki ikkala maqsad boshqa-boshqa
   ("qulflash — konservativ keng bo'lishi zararsiz, xavfsizlik tekshiruvi
   — aniq bo'lishi kerak, aks holda bog'liq bo'lmagan subconto'lar
   bir-birini keraksiz bloklardi").
4. Qulflash — registr kalitlari bilan BITTA `tx.Lock()` chaqiruvida
   (`storage.Tx.Lock`ning "barcha kerakli kalitlar bitta chaqiruvda"
   shartiga mos). DELETE — registr `DeleteWhere` bilan bir xil
   tranzaksiyada, har bir `PostLedgerDefs()` ledgeri uchun.

**Bilib turilgan cheklov** (ROADMAP.md'da ham qayd etilgan): bu tekshiruv
FAQAT `period` ustuni bo'yicha ishlaydi — bir xil aniq `period` qiymatiga
ikki hujjat yozgan nazariy chekka holat aniqlanmaydi. To'liq Sequence
Tracker qurilgunga qadar ataylab qabul qilingan cheklov; amalda
`period` odatda aniq timestamp (kunning o'zi emas) bo'lgani uchun bunday
to'qnashuv ehtimoli juda past.

**Avtomatik cascade unpost — ATAYLAB QURILMAGAN.** Agar A ustidan B, B
ustidan C qurilgan bo'lsa-yu, C'ni Unpost qilish kerak bo'lsa, foydalanuvchi
(yoki AI-agent) C'ni, keyin B'ni, keyin A'ni QO'LDA, xato xabari
ko'rsatgan tartibda bekor qilishi kerak. Sequence Tracker qurilgandan
keyin bu avtomatlashtirilishi mumkin (ROADMAP.md §6.2).

## Testlar

`document_test.go`:

- Sof validatsiya testlari (storage'siz, tez): `TestValidateHeader_*`,
  `TestValidateSections_*`.
- Haqiqiy PostgreSQL'ga qarshi integratsion testlar
  (`IRMOQ_TEST_DATABASE_URL`): Create (header+sections, noma'lum maydon
  rad etilishi), Update (qisman header + to'liq section almashtirish,
  posted bo'lsa rad etilishi), Unpost (muvaffaqiyatli, keyingi hujjat
  bilan bloklanishi — aniq xato matni bilan, allaqachon unpost/topilmagan
  holatlar), va **`TestIntegration_FullLifecycle`** — ROADMAP.md §2.1
  tayyorlik mezonining o'zi: Create → Post → Unpost → tahrirlash → qayta
  Post, to'liq tsikl.
- Bosqich B (2026-09-06) — ledger tengdoshi: **`TestIntegration_
  FullLifecycle_WithLedger`** (Create → Post → Unpost → qayta Post,
  `ledger_JournalEntry` to'liq tsikli) va **`TestIntegration_Unpost_
  BlockedByLaterLedgerDocument`** (ikkinchi hujjat bir xil hisobga
  KEYINROQ yozgan bo'lsa, birinchisini Unpost qilish rad etiladi).
