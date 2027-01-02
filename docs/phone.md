# Telefon roboti (`phone_lines:`)

Dastur mijozning telefon qönğirogiga özi javob beradi: ovozli SI gaplaşadi, tovar va narxni bazadan oladi, mijoz rozi bölsa
buyurtma **qoralamasini** yozadi. Xodim uni tekşirib ötkazadi. Dastur özi heç kimga qönğiroq qilmaydi.

```
mijoz -> telefon operatori (SIP) -> IRMOQ -> ovozli SI (Gemini Live)
                                      |
                                      +-> işlovlar (Tengo) -> baza
```

Uç xil odam uç joyda işlaydi:

| Kim | Qayerda | Nimani belgilaydi |
|---|---|---|
| Konfiguratsiya muallifi | `app.yaml`, `processors/`, `roles/` | robot nima sotadi, nimani körsatadi, buyurtmani qayerga yozadi |
| Administrator | «Настройки -> Телефонный робот» | operator va SI login-kalitlari, çeklovlar, narx, kimga xabar boradi |
| Xodim | buyurtmalar röyxati, qönğiroqlar jurnali | qoralamani tekşiradi, mijozga qayta qönğiroq qiladi |

`phone_lines:` yozilmagan bölsa port ham, jadval ham, fon işi ham yöq. Yozilgan, lekin öçiq liniya portni oçmaydi: dastur daqiqada bir
marta sozlama yoqilganini tekşiradi va muddati ötgan suhbat matnini öçiradi, xolos.

## 1. Eʼlon

```yaml
# app.yaml
phone_lines:
  - name: sales
    synonyms: {ru: "Продажи", uz-Cyrl: "Сотув", uz-Latn: "Sotuv", en: "Sales"}
    handler: Processor.PhoneCall      # qönğiroq boşi va oxiri
    role: PhoneRobot                  # robotning huquqi
    languages: [uz-Cyrl, ru]          # birinçisi - asosiy til
    speech_language: uz-UZ            # ixtiyoriy: SI ovozining nutq kodi
    prices: {audio_in: "3", text_in: "0.75", audio_out: "12", text_out: "4.5"}   # 1 mln token, $
    tools:
      - processor: PhoneFind
        description: "Finds products by name."
      - processor: PhoneQuote
        description: "Counts price and total for the whole order."
        rows:
          - {name: item, type: ref, ref: Catalog.Items}
          - {name: quantity, type: decimal, precision: 15, scale: 3}
        offer: true
      - processor: PhoneOrder
        description: "Saves the order."
        needs_offer: true
```

| Kalit | Maʼnosi |
|---|---|
| `handler` | Parametrsiz işlov: `call.event` `"start"` da körsatma beradi, `"end"` da yakunni oladi |
| `role` | Majburiy. Asboblar faqat şu rol **öqiy** oladigan maʼlumotni köradi (`row_access` bilan birga) va faqat u **yoza** oladigan obyektga qoralama qöşadi. `hidden_fields` bor rol qabul qilinmaydi |
| `languages` | Skriptga `call.languages` bölib boradi |
| `prices` | Sarf hisobi uçun: `audio_in`, `text_in`, `audio_out`, `text_out`. Sozlama oynasida almaştirsa böladi; böş bölsa summa hisoblanmaydi |
| `tools` | SI çaqira oladigan işlovlar, 20 tagaça. SI ularni `description` böyiça tanlaydi - uni aniq va inglizça yozgan maʼqul |
| `tools[].rows` | Qatorli argument: skriptda `call.rows`. Turlari: string, int, decimal, bool, enum va `Catalog` havolasi |
| `offer` | Natijasi mijozga aytiladigan taklif (`call.offer`) |
| `needs_offer` | Yozadigan asbob: faqat taklif töliq aytilib, mijoz javob bergandan keyin bajariladi |

Bu işlovlar menyuda körinmaydi, qöl bilan işga tuşmaydi.

## 2. Skript: `call`

| `call.event` | Qaysi işlov | Nima qilinadi |
|---|---|---|
| `"start"` | handler | `call.start({instructions: "...", begin: "..."})` yoki `call.refuse("sabab")`. Ikkalasi ham bölmasa göşak kötarilmaydi |
| `"tool"` | asbob | `params` va `call.rows` dan `call.reply({...})`; taklif bölsa `call.offer({...})` |
| `"end"` | handler | `call.reason`, `call.duration` (soniya), `call.transcript`, `call.orders` - xabar yoki eslatma uçun |

Har hodisada: `call.line`, `call.id`, `call.phone`, `call.phone_trust`, `call.languages`, `call.test`.

```
// processors/phone_find.yaml
out := []
for r in query.run("SELECT i.id AS id, i.title AS title FROM Catalog.Items AS i WHERE i.title LIKE &t", {t: "%" + params.text + "%"}) {
  out = append(out, {item: call.ref("Catalog.Items", r.id), name: r.title})
}
call.reply({items: out})
```

- **`call.ref("Catalog.Items", id)`** - element örniga qisqa raqam (101, 102, ...). SI bazadagi id ni körmaydi; asbobga qaytgan raqam
  skriptda yana id böladi. Şu suhbatda berilmagan raqam rad etiladi.
- **`call.reply`** - mijozga aytiş mumkin bölgan narsagina. Robot bilan kim gaplaşayotgani nomaʼlum: qarz, tannarx, boşqa mijoz
  maʼlumoti bu yerga tuşmasin. Skriptdan `log` yoki qaytgan boşqa qiymat SI ga bormaydi.
- **`call.offer`** - taklifning özi (qatorlar, narx, summa). Uni platforma saqlaydi, SI özgartira olmaydi: yozadigan asbob
  `call.offered` da aynan şuni oladi. Yozişdan oldin narxni qayta hisoblang; özgargan bölsa yana `call.offer` çaqiring - hujjat
  yozilmaydi, robot yangi summani aytib qaytadan söraydi.
- **`call.callback()`** - robot mijozga "sotuvçi qayta qönğiroq qiladi" deydigan joyda (narxi yöq tovar, sozlama töliq emas). Suhbatda
  buyurtma yozilmay qolsa, masʼul xodimga xabar boradi. `reject` dan oldin çaqiriladi.
- **`call.answer`** - mijozning taklifdan keyingi gapi. Uni hujjat izohiga yozib qöying.
- **`call.phone`** - operator bergan raqam, `call.phone_trust` `"network"`. Yaşirin raqamda `""` va `"none"`. Mijoz **oğzaki aytgan**
  raqam faqat `params` da keladi: unga qarab mijozni tanib olmang, hujjatga faqat "qayta qönğiroq uçun" deb yozing. Raqamni davlat
  kodi bilan birga soliştiring: oxirgi 9 xonasi bir xil raqam boşqa davlatda ham bor.
- Qoralamani `documents.X.add({header: ..., sections: ...})` bilan qöşing. `post: true`, mavjud yozuvni özgartiriş, Telegram va
  taşqi HTTP sörovi telefon işlovida rad etiladi.
- `call.test` - administrator sozlama oynasidan mikrofon bilan sinayapti. Qoralama baribir haqiqiy: izohiga belgi qöying.

Töliq namuna - `configs/savdo`: `processors/phone_*.yaml`, `modules/phone.tengo`, `roles/phone_robot.yaml`.

## 3. Platforma nimani kafolatlaydi

SI ham, mijoz ham özgartira olmaydigan qoidalar:

1. Taklif tayyorlanmagan, mijozga töliq eşittirilmagan yoki u javob bermagan bölsa, yozadigan asbob bajarilmaydi. Mijoz gapni
   bölsa, robot summani qaytadan aytadi. 7 soniyadan keçikkan hisob taklif bölmaydi: robot qayta hisoblaydi.
2. Bitta qönğiroqda köpi bilan 2 ta buyurtma; bir buyurtma ikki marta yozilmaydi. Buyurtma yozilayotganda yangi hisob ham,
   ikkinçi yoziş ham kutadi. Baza yoziş paytida javob bermasa (hujjat bor-yöqligi nomaʼlum), robot "saqlandi" ham, "saqlanmadi"
   ham demaydi, şu suhbatda boşqa yozmaydi, xodimga esa "buyurtmani tekşiring" degan xabar boradi. Yoziş 15 soniyadan uzoq
   kutilmaydi; 7 soniyada tugamasa robot "hali yozilyapti" deydi va natijani keyin biladi.
3. Sörov ham, yoziş ham liniya roli bilan. Skript rol öqiy olmaydigan obyektni sörasa - xato (`query.privileged` ham).
4. Raqam, narx va qoldiq faqat asbob natijasidan. SI hisoblagan son bazaga tuşmaydi.
5. Robotdagi xato dasturni yiqitmaydi; uç marta ketma-ket xato bölsa liniya töxtaydi va masʼul xodimga xabar boradi.

**Nimani kafolatlamaydi** - buni skript va xodim hal qiladi:

- Taklifning **mazmuni**: platforma robot taklifdan keyin kamida 1 soniya gapirganini va ovozi mijozga yetganini biladi, lekin aynan
  töğri summa aytilganini tekşirmaydi. Oxirgi 0,8 soniyasi bölinsa ham gap aytilgan hisoblanadi.
- Mijozning **"ha"si**: uni SI tuşunadi. Platforma gapni `call.answer` da skriptga beradi, qoralama izohiga yozing.
- Narx va qoldiqning **eskirgani**: yozadigan asbobda `call.offered` ni qayta hisoblang, farq bölsa yangi `call.offer` bering.
- `reject` matni SI ga boradi, mijoz eşitişi mumkin: unga maxfiy narsa yozmang.

**Xodimga xabar** liniya sozlamasidagi oluvçiga boradi: qönğiroq olinmadi yoki uzildi, buyurtma natijasi nomaʼlum, vaʼda berildi-yu
buyurtma yozilmadi. Xabarni dasturi oçiq turgan xodim va `notify: true` Telegram botiga boğlangan xodim oladi; keyin kirgan odamga u
körsatilmaydi, şuning uçun qönğiroqlar jurnalini har kuni köring.

## 4. Çeklovlar

Oxirgi 24 soat böyiça hisoblanadi, dastur qayta oçilsa nolga tuşmaydi. Odatdagi qiymatlar:

| Çeklov | Qiymat |
|---|---|
| Bitta suhbat | 10 daqiqa |
| Hamma suhbatlar, sutkada | 60 daqiqa |
| Bitta raqam, sutkada | 15 daqiqa va 5 ta qönğiroq |
| Yaşirin raqamlar, jami | 20 daqiqa |
| Summa, sutkada | qöyilmagan ($ da beriladi, `prices` kerak) |
| Suhbat matni saqlanadi | 90 kun (qönğiroq vaqti va sarfi qoladi) |

Çeklov tugasa göşak kötarilmaydi: operator kabinetida "javob bermasa boşqa raqamga yönaltiriş" yoqilgan bölsa, mijoz sotuvçiga
tuşadi. Şuni albatta yoqing - dastur yopiq turganida ham yagona yöl şu.

Bir vaqtda bitta suhbat; ikkinçi mijoz "band" eşitadi, bu haqda jurnalda yozuv ham, xabar ham bölmaydi.

Çeklov qönğiroq boşida hisoblanadi: suhbat qolgan vaqtdan oşmaydi. Summa suhbat örtasida tugasa, robot xayrlaşişga ulguradi
(30 soniyagaça), şuning uçun sarf çeklovdan biroz oşişi mumkin. Mikrofon bilan sinov ham kunlik daqiqa va summaga kiradi, lekin telefon
suhbati bilan bir vaqtda ketsa ikkalasi ham oxirigaça boradi.

## 5. Sirlar

SIP paroli va SI kaliti bazada **şifrlangan** holda turadi. Kalit bazadan taşqarida: Windows'da `%AppData%\IRMOQ\secret.key`,
Linux'da `~/.config/IRMOQ/secret.key`, yoki `IRMOQ_SECRET_KEY` muhit özgaruvçisi (kamida 32 belgi). Oqibatlari:

- bazani boşqa kompyuterga köçirsangiz yoki Windows'ni qayta örnatsangiz, parol va kalitni qayta kiritasiz;
- dasturni Windows xizmati qilib örnatsangiz, qayta kiritiş **kerak emas**: `service install` sizning kalitingizni dastur yonidagi
  `<nom>-service.key` fayliga ham yozadi, `service uninstall` uni qaytaradi. Fayl faqat xizmat va administratorlarga oçiq, boşqa
  kompyuterda foydasiz. Buyruqni dasturda parolni kiritgan Windows foydalanuvçisi berişi kerak: boşqa administrator nomidan örnatilsa yoki
  xizmat 0.71.0 da örnatilgan bölsa, parol va kalit bir marta qayta kiritiladi. `IRMOQ_SECRET_KEY` işlatsangiz, uni tizim
  özgaruvçisi qiling - foydalanuvçinikini xizmat körmaydi;
- oynada «şifrlaş kaliti oçilmadi» deb yozilsa (masalan, administrator Windows parolingizni almaştirgan), parol va kalitni qaytadan kiriting:
  kalit fayli özi yangilanadi, uni qölda öçirmang. Liniya ungaça qönğiroqlarga javob bermaydi, dasturning qolgan qismi işlayveradi;
- baza nusxasini oçsangiz (şu kompyuterda ham), liniya özi yoqilmaydi: mijozlarga eski nusxa javob bermaydi. PostgreSQL porti
  özgarganda ham liniyani qayta tasdiqlab yoqasiz. Istisno: PostgreSQL papkasi boşqa kompyuterga butunlay köçirilib, öşa portda va
  öşa `IRMOQ_SECRET_KEY` bilan işga tuşirilsa, dastur uni nusxa deb bilmaydi - sinov uçun boşqa kalit bering;
- bitta bazaga ikki server ulansa, ikkalasiga bir xil `IRMOQ_SECRET_KEY` bering; telefonni ulardan bittasi yuritadi.

## 6. Operator

Kerak: SIP login va parol, server manzili, UDP. Kodek - G.711 (A-law yoki u-law). Şifrlangan aloqa (TLS, SRTP) va faksni dastur qöllamaydi:
SIP serveri internet orqali bölsa, suhbat operatorgaça oçiq ketadi - iloji bölsa operatorning VPN'idan foydalaning.

Kompyuterda port oçiş kerak emas: dastur özi operatorga ulanadi.

## 7. Administrator: yoqiş va sinaş

«Настройки -> Телефонный робот» (`#/phone`) - `phone_lines:` eʼlon qilingan dasturda körinadi.

1. Kalitni kiriting, «Saqlaş va SI ni tekşiriş» ni bosing: kalit, model va ovoz qabul qilinişi suhbatsiz tekşiriladi.
2. «Mikrofon bilan sinaş» - operator raqami **kerak emas**, liniya öçiq bölsa ham işlaydi. Robot, asboblar va ovoz sifati
   telefondagidek. SI sarfi haqiqiy, buyurtma ham haqiqiy qoralama; qönğiroq jurnalda "sinov" belgisi bilan turadi, "qayta
   qönğiroq qiling" xabari yuborilmaydi. Brauzer mikrofonni faqat dastur işlayotgan kompyuterda (`127.0.0.1`) yoki HTTPS da beradi.
3. Operator maʼlumotini kiriting, «Qönğiroqlarga javob bersin» ni belgilab saqlang. Holat belgisi özi yangilanadi; ulanmasa
   sababi yoziladi (login notöğri, server topilmadi va hokazo).

Çeklov, narx, model va ovoz keyingi qönğiroqdan kuçga kiradi. Bitta bazada boşqa server yurituvçi liniyaga özgariş odatda 20-30 soniyada yetib
boradi; ikki serverda bir vaqtda saqlansa, oxirgisi qoladi. Server, login va parolni suhbat ketayotganda özgartirib bölmaydi;
liniyani öçirsa böladi - suhbat ham uziladi.

**Robot faqat dastur işlab turganda javob beradi.** Brauzer oynasi yopilgandan keyin oddiy rejimda dastur ham özi yopiladi.
Doim işlaşi uçun uni Windows xizmati qilib örnating: `<Dastur>.exe service install` (`docs/BUILD_APP.md`).

API: `GET /api/v1/phone/lines`, `PUT /api/v1/phone/lines/{name}`, `POST .../test`, `GET .../talk` (WebSocket),
`GET /api/v1/phone/calls`, `GET /api/v1/phone/calls/{id}`. Parol va kalit heç qaysi javobda qaytmaydi, faqat `password_set`, `key_set`.

## 8. Huquqlar

- Sozlama - faqat administrator.
- Qönğiroqlar jurnali - administrator yoki `permissions: {system: [phone_calls]}` bor rol: unda mijozlar raqami va suhbat matni bor.
- Eski suhbat matnini liniyaning özi tozalaydi. Liniyani `app.yaml` dan olib taşlasangiz tozalaş ham töxtaydi: qolgan matn kerak bölmasa,
  oldin "Suhbat matni saqlanadi" ni 1 kun qilib, matnlar öçişini kuting.
- Suhbat ovozi yozib olinmaydi; matn taşqi SI xizmati orqali ötadi. Mijozga bu haqda aytiş kerakmi - mamlakat qonuniga bog'liq,
  matnini `call.start` körsatmasiga yozasiz.
