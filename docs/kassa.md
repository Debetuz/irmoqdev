# Kassa va fiskalizatsiya (IRMOQ 0.39)

Bu hujjat IRMOQ'da çakana savdo, kassa va fiskal çek bilan işlaydigan dastur quradigan dasturçi
(yoki SI agent) uçun. Qisqası: **kassani va fiskal integratsiyani noldan yozmang** - yadroda ikki
mexanizm, `packages/` da tayyor kutubxonalar bor.

## Uç qatlam

```
┌─────────────────────────────────────────────┐
│  Dastur: Savdo, yoki sizning dasturingiz    │  app.yaml -> packages: [kassa]
└──────────────────────┬──────────────────────┘
┌──────────────────────▼──────────────────────┐
│ 3. packages/kassa   (YAML + Tengo)          │  tayyor kassa: çek, qaytariş, smena, 80 mm çek
└──────────────────────┬──────────────────────┘
┌──────────────────────▼──────────────────────┐
│ 2. packages/fiscal  (Tengo modullari)       │  neytral çek formati, adapterlar: test, saraf
└──────────────────────┬──────────────────────┘
┌──────────────────────▼──────────────────────┐
│ 1. Yadro (Go)                               │  post_external: va pos: (umumiy mexanizmlar)
└─────────────────────────────────────────────┘
```

- **Yadro** kassa, provayder, ОФД yoki ИКПУ haqida hech narsa bilmaydi. Unda faqat ikki umumiy mexanizm bor.
- **packages/fiscal** faqat yadroga tayanadi. Kassasiz ham işlatiladi: öz kassangizni yozsangiz, faqat
  adapterni olasiz.
- **packages/kassa** fiscal'ga va yadroga tayanadi; dasturdan faqat şartnomadagini kutadi.
- Bu qatlamlar **ixtiyoriy**: kassasi yöq dastur (UyMulk, Bulut) ularni bilmaydi va ular uçun hech narsa
  sarflamaydi.

Nega şunday: 1С'da БПО (Библиотека подключаемого оборудования) va kassa qismi har konfiguratsiyaga nusxa
bo'lib köçadi va yangilanişi qöl bilan birlaştirişni talab qiladi. IRMOQ'da paket qatlam bo'lib ulanadi:
yangilansa, uni işlatadigan har dastur birlaştirişsiz yangisini oladi.

## Qaysi yöl sizga

| Vaziyat | Nima qiling |
|---|---|
| Tayyor kassa kerak | `app.yaml`: `packages: [kassa]`, şartnomani bajaring (pastda) |
| Öz kassa hujjatingiz bor, faqat fiskal çek kerak | hujjatga `post_external:`, ichida `import("fiscal")` |
| Kassir ekrani kerak (fiskalsiz ham) | hujjatga `pos:` |
| Yangi provayder (Rahmat va b.) | `packages/fiscal/modules/fiscal_<nom>.tengo` |
| Ombor/foyda hisobi kerak | `document_extension` bilan kassa hujjatini kengaytiring |

`irmoq check` dastur çakana savdoga öxşasa (soha `savdo`, `umumiy_ovqatlanish`, `tibbiyot` yoki hujjat
nomida çek/kassa), lekin bu qismlar işlatilmasa, `MASLAHAT:` qatorini çiqaradi.

---

## 1. Yadro: `post_external:` - ötkazişdan oldin taşqi tasdiq

Hujjat ötkazilişidan OLDIN taşqi tizimdan tasdiq olinadi va javob sarlavha maydonlariga yoziladi. Fiskal
çek uçun qurilgan, lekin umumiy: ЭСФ (Didox, Faktura.uz), markirovka (Asl belgisi), bank tölovi.

```yaml
post_external:
  transport: server        # server | client
  timeout: 30s             # 1s..120s
  result_fields: [fiscal_sign, fiscal_qr]   # sarlavhadagi string maydonlar, optional: true
  lock: true               # natija yozilgan hujjat tahrirlanmaydi va bekor qilinmaydi (standart)
  prepare: |
    request({url: "http://127.0.0.1:8350/api/v1/receipt", body: {...}})
    // yoki so'rovsiz: result({fiscal_sign: "TEST-1"})
  finish: |
    j := response.json
    if is_undefined(j) { unknown("javob JSON emas") }
    if j["error"] { reject(j.message) }
    result({fiscal_sign: j.message.fiscalSign, fiscal_qr: j.message.qrCodeURL})
```

Skriptlarda: `object` (sarlavha), tabel qismlari öz nomi bilan, `id`, `user`, `query`, `constants`,
`decimal`, `reject`, `import(...)`. `prepare` da `request(...)` yoki `result(...)`; `finish` da `response`
(`status`, `body`, `json`), `result(...)`, `reject(...)`, `unknown(...)`.

**Diqqat:** `error` - Tengo kalit sözi. JSON'dagi `error` maydoni `j["error"]` bilan öqiladi (`j.error` -
sintaksis xatosi). Öz xaritalaringizda bu kalitni işlatmang (packages/fiscal `fail` işlatadi).

### Ötkaziş tartibi

1. Natija maydonlari böş bo'lsa: `prepare` -> HTTP -> `finish` (tranzaksiyadan taşqarida).
2. Natija sarlavhaga alohida tranzaksiyada yoziladi, söng odatdagi ötkaziş.
3. Ötkaziş yiqilsa (masalan ombor), fiskal belgi saqlanib qoladi; qayta urinişda provayder **qayta
   çaqirilmaydi** - ikki çek çiqmaydi.

### Natija noma'lum bo'lganda

Javob kelmadi (tarmoq, vaqt tugadi) yoki tuşunarsiz javob keldi (`unknown(...)`) - çek çiqqan-çiqmagani
aniq emas. Hujjat "natija noma'lum" (`pending`) holatida qoladi va **avtomatik qayta yuborilmaydi**
(Saraf Fiscal'da takroriy so'rovdan himoya yöq). Ikkala çiqiş yöli:

- provayder jurnalida çek **yöq** - `POST .../external/reset`, keyin qayta ötkaziş (kassir ekranida
  "Там чека нет - отправить снова" tugmasi, tasdiq bilan);
- çek **bor**, javob yetmagan - administrator natijani qöl bilan kiritadi: `POST .../external/result
  {fiscal_sign: ...}`.

Natija maydonlarini faqat şu jarayon yozadi: oddiy saqlaşda ularni özgartiriş 403 `external_result` bilan rad etiladi, özgarmagan qiymat esa
eʼtiborsiz qoladi (forma hamma maydonni yuboradi). Administrator istisno, uning yozgani tarixga `external_manual` bölib tuşadi. Sxema skriptlari
(`before_write`, işlov, HTTP servis) bu maydonni yoza oladi: unga foydalanuvçi bergan qiymatni qöymang.

`reject(...)` - tizim aniq rad etdi (litsenziya yöq, ФМ xatosi): holat tozalanadi, qayta yuboriş xavfsiz.

### server va client

- `server` - so'rovni IRMOQ serverining özi yuboradi. Manzil `app.yaml http_allowed_domains` da yoki şu
  kompyuterning özi (`127.0.0.1`, `localhost`).
- `client` - so'rovni kassir brauzeri yuboradi, faqat `127.0.0.1`/`localhost` ga. IRMOQ boşqa kompyuterda
  yoki bulutda turganda kerak: fiskal dastur kassir kompyuterida, server unga yeta olmaydi. Brauzer faqat
  yetkazadi; so'rovni yasaş va javobni tahlil qiliş baribir serverda (skriptda).

`client` hujjatni REST orqali ötkazib bölmaydi (409 `external_client`): avval `.../external/prepare`,
brauzer so'rovni yuboradi, `.../external/finish {status, body}` (yoki `{error}`), keyin `.../post`. `server` hujjatida `finish` işlamaydi.

**Çegara:** `client` da javobni kassir brauzeri yetkazadi, server uning haqiqatan provayderdan kelganini bilmaydi. API'ni biladigan kassir
javobni özi yasab yuborişi mumkin. Provayder javobni imzolasa, imzoni `finish` da tekşiring; bölmasa fiskal belgilarni provayder
jurnali bilan solişturib turing yoki `server` ni tanlang.

API: `GET .../external` (holat), `POST .../external/prepare`, `.../finish`, `.../reset`,
`.../result` (faqat admin). Xato kodlari: `external_unknown`, `external_client`, `external_locked`,
`external_done` (409), `external_failed` (422), `external_result` (403).

## 2. Yadro: `pos:` - kassir ekrani

Tabel qismli istalgan hujjat uçun tez kiritiş ekrani `#/pos/<Hujjat>` (hujjatlar röyxatida "Экран кассира"
tugmasi).

```yaml
pos:
  section: rows
  item: item                 # qatordagi ma'lumotnoma havolasi
  quantity: quantity
  price: price               # ixtiyoriy; on_change (rows.item) töldiradi
  amount: amount             # ixtiyoriy; qator summasi (formula)
  total: total               # ixtiyoriy; sarlavhadagi jami (formula)
  payments: [cash, card]     # sarlavhadagi decimal tölov maydonlari; birinçisi - naqd
  head: [terminal]           # ekrandagi sarlavha maydonlari
  barcode: {register: Barcodes, code: barcode, item: item}   # ixtiyoriy
  print: receipt             # ixtiyoriy: ötkazilgaç yangi oynada bosma şakl
```

- Skaner (USB, klaviatura rejimida) kodni yozib Enter bosadi: avval ştrix-kod registri, keyin
  ma'lumotnoma qidiruvi; bir nechta topilsa - röyxat. `3*kod` - miqdor bilan. Bir xil tovar - miqdor +1.
- Jami serverda hisoblanadi (`formula`, `/compute`), qaytim brauzerda aniq (BigInt), float yöq.
- Tölov oynasida (F2) qabul qilingan summa kiritiladi; ortiqçasi - qaytim, u **birinçi tölov maydonidan
  ayriladi** (saqlangan naqd = olingan - qaytim). Şuning uçun tölovlar yiğindisi doim çek summasiga teng.
- Tugmalar: F2 tölov, F4 miqdor, Del - tanlangan qator, Esc - qidiruvga.
- "Tölov": hujjat saqlanadi, `post_external` (client bo'lsa brauzer orqali), ötkaziladi, bosma şakl oçiladi,
  ekran yangi çekka tayyor. Xatoda hujjat saqlanib qoladi, qayta uriniş şu hujjat bilan (dublikat yöq).

## 3. packages/fiscal

Neytral çek formati va adapterlar - [packages/fiscal/README.md](../packages/fiscal/README.md).

## 4. packages/kassa

Tayyor kassa, şartnoma va dastur bilan ulaş - [packages/kassa/README.md](../packages/kassa/README.md).

## Saraf Fiscal bilan işga tuşiriş (amaliy)

1. Kassir kompyuterida (Windows 10/11 64-bit) FiscalDriveService va Saraf Fiscal örnatiladi
   (docs.saraf.uz/downloads). ФМ (fiskal modul) - «Янги технологиялар» ОФД'dan, birinçi marta ЦТО kaliti
   bilan boğlanadi. Saraf Fiscal litsenziyasi - ФМ başiga oyiga 99 000 so'm (2026-12-12, saraf.uz).
2. Saraf Fiscal sozlamasida "Токен доступа для касс" berilsa, uni IRMOQ'da kassa kartoçkasiga yozing.
3. IRMOQ'da: "Кассы ККМ" -> kassa: ombor, provayder `Saraf Fiscal`, manzil (böş - `http://127.0.0.1:8350/api/v1/receipt`),
   token, çekdagi taşkilot nomi va STIR.
4. Tovarlarda ИКПУ (17 raqam) va qadoq kodi bo'lişi şart - bölmasa çek rad etiladi (fiskal çekdan oldin).
5. Avval provayder `Тест` bilan sinang: çek, qaytariş, smena - fiskal belgi `TEST-...`.

Brauzer eslatmasi: kassir sahifasi (masalan `http://192.168.1.10:8080`) `127.0.0.1:8350` ga murojaat qiladi.
Chrome'ning Private Network Access siyosati bunday so'rovni çeklasa, IRMOQ'ni kassir kompyuterining özida
oçing (`http://127.0.0.1:8080`) yoki `transport: server` işlating (IRMOQ şu kompyuterda bo'lsa).

## Çeklovlar (0.39)

- Faqat brauzer va Windows drayveri: USB skaner, printer drayver orqali (80 mm şakl). Pul qutisi, tarozi,
  printerga tögridan-tögri buyruq (ESC/POS) - keyingi bosqiç (uskuna agenti).
- QR rasmi çekda yöq - faqat havola matni (fiskal çekni Saraf Fiscal özi ham çiqara oladi).
- Haqiqiy fiskal çek soxta Saraf serverida sinalgan; haqiqiy ФМ bilan sinov - ФМ va litsenziya kerak.
- Saraf hujjatida aniqlanmagan: bir xil `orderNumber` takror yuborilsa nima bo'ladi, qaytariş summalari
  işorasi, Z-hisobot javob şakli, ГНК reestri raqami.
- Rahmat POS adapteri - API hujjati olingaç.
