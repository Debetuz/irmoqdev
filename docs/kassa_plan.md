# Kassa (çakana savdo) - reja

Sana: 2026-12-12. Holat: 1-3 bosqiçlar bajarildi (2026-12-12), reliz kutilmoqda.

## Qarorlar (Ibrohim, 2026-12-12)

1. Fiskalizatsiya IRMOQ'da yozilmaydi. Bozordagi sertifikatlangan online-kassa provayderlari (saraf.uz, Rahmat POS va
   boşqalar) API'si orqali ulanadi.
2. Kassa bepul Savdo'ga kiradi (oçiq repo), provayder adapterlari ham oçiq.
3. Bosqiç sinov adapteri bilan boşlanadi; haqiqiy provayder alohida modul bo'lib ulanadi.

## Birinçi haqiqiy provayder: Saraf Fiscal (docs.saraf.uz/fiscal, 2026-12-12 da öqildi)

Saraf Fiscal - kassir kompyuteridagi Windows 10/11 dasturi. U fiskal modul (ФМ, «Янги технологиялар» ОФД bergan USB
kalit) bilan işlaydi, smenani yuritadi, çeklarni ОФД ga özi yuboradi (internetsiz 72 soatgaça). Hujjatda "har qanday
kassa dasturi, şu jumladan 1С" undan foydalana olişi aytilgan. Litsenziya: ФМ başiga oyiga 99 000 sum (yoki yiliga
990 000) - butun Saraf POS emas.

Lokal API (faqat şu kompyuterdan): `POST http://127.0.0.1:8350/api/v1/receipt`, JSON, amal `"method"` maydonida:
`sale`, `refund`, `openZreport`, `closeZreport`, `checkStatus`, `getFiscalsList`, `getUnsentCount`, `resendUnsent`,
`getVersion` va b. Javob doim HTTP 200, `{"error": false|true, "message": ...}`. Brauzer sahifasidan çaqiriş ruxsat
etilgan (CORS).

- Sotuv qatori: `name`, `barcode`, `classCode` (ИКПУ), `packageCode`, `label` (markirovka kodi), `amount` - miqdor
  mingdan birlarda (1 dona = 1000), `price` - qator summasi CHEGIRMAGAÇA tiyinda (narx emas!), `discount`, `vatPercent`,
  `vat` (tiyin). Tölov: `receivedCash`, `receivedCard` (yiğindisi qatorlar summasiga teng).
- Javob: `terminalId`, `receiptSeq`, `dateTime`, `fiscalSign`, `qrCodeURL` (ofd.soliq.uz/check?...), `chequeNumber`.
- Qaytariş: `refund` + `refundInfo {terminalId, receiptSeq, dateTime, fiscalSign}` - asl çek javobidagi 4 qiymat.
- Token (ixtiyoriy) tanada `"token"` maydonida.
- **Takroriy so'rovdan himoya (idempotentlik) yöq.** Javob kelmay qolsa, çek çiqqanmi - API orqali bilib bölmaydi.

### Saraf bilan ikki yöl (docs.saraf.uz töliq öqilgaç)

- **A. IRMOQ - kassa dasturi, Saraf Fiscal - faqat fiskal qism** (şu reja). Mijoz faqat Saraf Fiscal litsenziyasini
  töläydi. Kassir ekrani, ombor, foyda - IRMOQ'da.
- **B. Saraf POS - kassa, IRMOQ - hisob** (1С:УТ/УНФ bilan qanday bo'lsa, şunday). Saraf POS tovar va narxlarni hisob
  tizimidan oladi va sotuvlarni beradi: CommerceML orqali yoki bulut Saraf API (`api.saraf.uz`, hujjati faqat brauzerda
  oçiladi - kalit `my.saraf.uz` dan). Saraf POS allaqaçon işlatayotgan mijoz uçun. Qaytariş, smena, Z-hisobotning
  hisobga uzatilişi hujjatda yozilmagan.

Hujjatlarda ziddiyat: `/pos` sahifasi fiskal modul sifatida "e-POS" ni, `/fiscal` esa "Saraf Fiscal" ni nomlaydi; smena
oçiliş vaqti ham har xil yozilgan. Yordam: @saraf_help_bot, support@saraf.uz, +998 71 203 39 94; hamkorlik: sales@saraf.uz.

## Hozir platformada bor narsalar

- Işlov `http.get/post` bilan taşqi API'ni çaqiradi (`app.yaml http_allowed_domains`; `127.0.0.1` ham yoziş mumkin),
  hujjat yaratib ötkazadi (`documents.X.add({..., post: true})`).
- Ötkaziş skriptidan `outbox.send` - xabar navbatga, Commit'dan keyin, qayta uriniş bilan.
- Bosma şakl (HTML -> brauzer print), 80 mm printerga Windows drayveri orqali çiqadi.
- Kassa kompyuterida öz `.exe` va SQLite; markaziy baza bilan `exchange_plan`.

## Yetişmaydigan narsalar

| # | Nima | Nega kerak |
|---|---|---|
| K1 | Ötkazişdan oldin fiskal çaqiruv (hujjatda `fiscal:` bölimi) | Ötkaziş skripti tranzaksiya içida, u yerda HTTP yöq (ataylab). Fiskal belgi çek ötkazilişidan OLDIN olinişi kerak |
| K2 | Kassir ekrani (hujjatda `pos:` bölimi, sahifa `#/pos/<Hujjat>`) | Umumiy hujjat formasi kassa uçun sekin |
| K3 | Tovarda ИКПУ, qadoq kodi, ştrix-kod | Saraf so'rovida `classCode`, `packageCode`, `barcode` |

## Arxitektura

### K1. `fiscal:` - fiskal çaqiruv (platforma, umumiy)

Provayder mantiği (so'rovni yasaş va javobni tahlil qiliş) - konfiguratsiyadagi Tengo modulida, ikki funksiya:
`prepare(hujjat) -> {url, body}` va `finish(javob) -> {fiscal_sign: ..., ...}` yoki `reject(...)`. HTTP so'rovni kim
yuborişi - `transport`:

- `server` - IRMOQ serverining özi (`.exe` kassir kompyuterida işlaganda - odatiy holat);
- `client` - kassir brauzeri (IRMOQ boşqa kompyuterda yoki bulutda, Saraf esa kassir kompyuterida: server
  `127.0.0.1` ga yeta olmaydi, brauzer yetadi). Brauzer faqat so'rovni yetkazadi; tahlil yana serverda. `client`
  rejimida manzil faqat `127.0.0.1` / `localhost` bo'liği şart.

```yaml
kind: document
name: PosReceipt
fiscal:
  module: fiscal                  # modules/fiscal.tengo: prepare / finish
  transport: server               # server | client
  result_fields: [fiscal_terminal, fiscal_seq, fiscal_time, fiscal_sign, fiscal_qr]
```

Ötkaziş tartibi:
1. Fiskal maydonlar böş bo'lsa: `prepare` -> HTTP -> `finish` (tranzaksiyadan TAŞQARIDA).
2. Natija sarlavhaga ALOHIDA tranzaksiyada yoziladi, söng odatdagi ötkaziş. Ötkaziş yiqilsa fiskal belgi qoladi,
   qayta urinişda provayder qayta çaqirilmaydi.
3. **Javob kelmasa (vaqt tugadi, aloqa uzildi)** - natija noma'lum: hujjat "fiskal holati noma'lum" bo'lib qoladi,
   avtomatik qayta yuborilmaydi (Saraf'da takrordan himoya yöq - ikki çek çiqişi mumkin). Kassir Saraf Fiscal
   jurnalini körib: "qayta yuboriş" yoki "fiskal belgini qöl bilan kiritiş" (admin huquqi, tarixga yoziladi).
4. Fiskal belgisi bor hujjatni tahrirlaş va bekor qiliş taqiqlanadi (409): xato qaytariş çeki bilan tuzatiladi.

Pul va miqdor `decimal` bilan aniq: tiyinga va mingdan birga aylantiriş Tengo modulida, float yöq.

### K2. `pos:` - kassir ekrani (platforma, umumiy)

```yaml
pos:
  section: rows
  item: item
  quantity: quantity
  price: price            # bo'ş bo'lsa narxlar registridan (on_change)
  amount: amount          # formula
  barcode: InformationRegister.Barcodes
  payments: [cash_amount, card_amount]
  head: [terminal]
```

Ekran: katta qidiruv/skaner maydoni (Enter - qoşiş, bir xil tovar - miqdor +1), qatorlar, jami, tölov turlari,
qaytim, F-tugmalar (F2 tölov, F4 miqdor, Del - qatorni öçiriş, Esc - bekor qiliş). "Tölov" - hujjat yoziladi va
ötkaziladi (K1 bilan fiskal), çek bosiladi, ekran yangi çekka tayyor. Uskuna agenti kerak emas: USB skaner
klaviatura kabi işlaydi, fiskal çekni Saraf Fiscal özi çiqaradi.

### K3 va kassa konfiguratsiyasi (Savdo)

- `Items`: `ikpu`, `package_code`; `InformationRegister.Barcodes` (ştrix-kod -> tovar).
- `Catalog.PosTerminals`: ombor, kassa hisobi, provayder (`test`, `saraf`), lokal manzil, token, kompaniya nomi va STIR.
- `Document.PosReceipt` (çek): kassa, xaridor (ixtiyoriy), qatorlar, tölovlar, fiskal maydonlar. Ötkaziş: FIFO bilan
  ombordan çiqim (`modules/fifo.tengo`), kassaga pul, yalpi foyda, QQS aylanmasi.
- `Document.PosReturn` (qaytariş çeki, `based_on: PosReceipt`, Saraf `refundInfo` asl çekdan).
- `Document.ShiftClose` (smena yopiliş): provayderda `closeZreport`, kassadan inkassatsiya.
- `modules/fiscal.tengo` - provayderdan mustaqil: terminal sozlamasiga qarab `fiscal_test` yoki `fiscal_saraf`.
- `modules/fiscal_test.tengo` - sinov adapteri; `modules/fiscal_saraf.tengo` - Saraf Fiscal (sale, refund, Z-hisobot).
- 80 mm çek bosma şakli (QR - `qrCodeURL`), hisobotlar: kassa va smena böyiça sotuv.

## Bosqiçlar

- [x] **1. K1 `post_external:`** (2026-12-12) - metadata, oqim (server va client), noma'lum holat, tahrir va bekor qiliş taqiqi,
  testlar (SQLite + PostgreSQL; soxta Saraf serveri bilan: muvaffaqiyat, `error: true`, javob kelmasa).
- [x] **2. K2 `pos:`** (2026-12-12; brauzer tekşiruvi 3-bosqiçda) - metadata, `#/pos/<Hujjat>` sahifasi, ştrix-kod, klaviatura, brauzerda tekşiruv.
- [x] **3. Savdo kassa** (2026-12-12: packages/fiscal, packages/kassa, paketlar mexanizmi, examples/kassa-mini, Savdo extensions; brauzerda kassir ekrani tekşirildi) - K3, konfiguratsiya, `fiscal_test` va `fiscal_saraf`, `irmoq test` ssenariylari, 4 tilda yordam.
- [ ] **4. Reliz** - IRMOQ 0.39, Savdo 1.5.
- [ ] **5. Haqiqiy sinov** - Saraf Fiscal örnatilgan kompyuterda, ФМ va litsenziya bilan (Ibrohim yoki mijoz).
- [ ] (keyin) Rahmat POS adapteri - API hujjati olingaç; ESC/POS va pul qutisi uçun uskuna agenti (kerak bo'lsa).

## Ataylab qilinmaydi

- Öz fiskal modulimiz, ОФД bilan tögridan-tögri ulaniş.
- Platforma Go kodida provayder nomi yoki formati.

## Oçiq savollar (Saraf bilan aniqlaş kerak)

- Bir xil `orderNumber` ikki marta yuborilsa nima bo'ladi (takrordan himoya)?
- `discount` va qaytariş summalari belgisi; `extraInfo` (xaridor STIR/ЖШШИР) qayerda turadi.
- `openZreport`/`closeZreport` va `checkStatus` javob şakli.
- Saraf Fiscal ГНК reestrida bormi (saytda raqam körsatilmagan).
