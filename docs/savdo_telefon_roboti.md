# Savdo: telefon roboti

Dökon egasi va sotuvçi uçun qöllanma. Telefon roboti mijozning qönğiroğiga javob beradi, tovar va narxni bazadan aytadi,
mijoz rozi bölsa xaridor buyurtmasining qoralamasini yozadi. Qoralamani sotuvçi tekşiradi.

## Robot nima qiladi

- Özbekça salomlaşadi, mijoz rusça gapirsa rusça davom etadi. Özini dökonning robot yordamçisi deb taniştiradi.
- Tovarni nomi böyiça topadi, narxni (asosiy narx turi) va bor-yöğini aytadi.
- Buyurtmaning summasini hisoblaydi. Boş qoldiq (qoldiqdan rezerv ayirilgani) yetmasa, qancha borligini aytadi.
- Mijoz rozi bölsa, **Xaridor buyurtmasi** qoralamasini yozadi va xodimlarga xabar yuboradi.

## Robot nima qilmaydi

- Özi heç kimga qönğiroq qilmaydi, tölov qabul qilmaydi, hujjatni ötkazmaydi.
- Çegirma va yetkaziş vaʼdasini bermaydi. Mijoz aytgan vaqtni buyurtma izohiga yozib qöyadi.
- Qarz, tannarx, taʼminotçi va boşqa mijozlar haqida heç narsa aytmaydi. Qarz, pul va kirim hujjatlarini öqiy olmaydi,
  kontragentlar röyxatini esa faqat qönğiroq raqamini taniş uçun öqiydi.
- Narxi qöyilmagan yoki xarakteristikasi (rangi, ölçami) bor tovarni buyurtmaga qöşmaydi: sotuvçi hal qiladi.
- Faqat tovarning asosiy birligida sotadi. Öram bilan hisoblamaydi.
- Nomi böyiça birinçi 10 000 tovar içidan qidiradi (alifbo tartibida). Undan köp bölsa, oxiridagilarini topmaydi.

Raqamni soxtalaştiriş mumkin. Şuning uçun robot xaridorning ismini aytmaydi. Xohlasangiz, **Sozlamalar -> Yana köproq
imkoniyatlar** sahifasida **Telefon roboti xaridor ismini aytadi** belgisini yoqing. U holda raqami tanilgan mijozni ismi
bilan kutib oladi.

## Oldindan nimalar töldirilişi kerak

1. **Tovarlar**: nomi mijoz aytadigandek yozilsin, har birida birligi bölsin.
2. Narxlar: **Narxlarni belgilaş** hujjati, ötkazilgan.
3. Qoldiq: **Tovar kirimi** hujjati, ötkazilgan.
4. Bir neçta omboringiz bölsa: **Sozlamalar -> Umumiy sozlamalar -> Asosiy ombor**.
5. Asosiy narx turi va asosiy taşkilot yangi bazada özi belgilangan. Foiz bilan hisoblanadigan narx turini asosiy qilmang.
6. **Taşkilot nomi** konstantasi: robot salomlaşganda dökoningizni şu nom bilan ataydi.

Tovar, ombor, asosiy narx turi yoki taşkilot yetişmasa, robot göşakni kötarmaydi. Sababi qönğiroqlar jurnalida turadi.

## Ulaş

**Sozlamalar -> Telefon roboti** oynasini oçing. U yerdagi tartib:

1. Gemini kalitini kiriting va **Saqlaş va SI ni tekşiriş** ni bosing.
2. Avval mikrofon bilan sinab köring (pastda).
3. Telefon operatoridan SIP orqali ulanadigan raqam oling. Server manzili, login va parolni kiriting.
4. **Qönğiroqlarga javob bersin** ni belgilab saqlang va öz telefoningizdan qönğiroq qiling.

Batafsil tartib [phone.md](phone.md) ning 7-bölimida. Robot faqat dastur işlab turganda javob beradi. Doim işlaşi uçun
dasturni xizmat qilib örnating: `<Dastur>.exe service install`.

## Mikrofon bilan sinaş

Operator raqami kerak emas. **Robot bilan gaplaşiş** ni bosing va mijozdek gapiring. **Göyo şu raqamdan qönğiroq** maydoniga
mijozning raqamini yozsangiz, tanişni ham sinaysiz.

- SI sarfi haqiqiy. Buyurtma ham haqiqiy qoralama böladi, izohi "СИНОВ" sözi bilan boşlanadi. Sinovdan keyin uni öçiring.
- Sinovda xodimlarga xabar bormaydi. Qoralamani **Xaridor buyurtmasi** röyxatidan oçing.

## Sotuvçi qoralama bilan nima qiladi

1. Xabardagi havola orqali buyurtmani oçing va izohini öqing: mijoz özi aytgan ism, operator bergan raqam, qayta qönğiroq
   raqami, muddat.
2. Xaridor **Телефон: янги мижоз** bölsa, haqiqiy kontragent kartoçkasini tuzing va buyurtmaga uni qöying. Umumiy kartoçka
   nomini özgartirmang: robot uni nomi böyiça topadi.
3. Mijozga qönğiroq qiling. Izohda "ДИҚҚАТ" bölsa, kartoçkadagi raqamga qönğiroq qiling.
4. Tovar va miqdorni tekşiring. Robot gapni notöğri eşitişi mumkin.
5. Buyurtma qoralamasi tovarni band qilmaydi. Band qiliş uçun qatorda **Rezerv** ni yozib, keyin ötkazing.
6. Keyin buyurtma asosida **Tovar sotuvi** ni tuzing. Keraksiz qoralamani öçiriş uçun belgilang.

Qönğiroq olinmasa, uzilib qolsa yoki robot "sotuvçi qayta qönğiroq qiladi" deb, buyurtma yozilmasa, dastur xabar yuboradi.
Kimga borişini liniya sozlamasida tanlaysiz. Xabarni faqat dasturi şu paytda oçiq turgan xodim oladi.
Keyin oçganlar uni körmaydi, şuning uçun **Qönğiroqlar jurnali** ni har kuni köring. Robot band paytida qönğiroq qilgan mijoz
haqida esa xabar ham, jurnalda yozuv ham bölmaydi: operatorda yönaltirişni yoqing (pastdagi röyxat).

## Çeklovlar va narx

- Bir vaqtda bitta suhbat. Ikkinçi mijoz "band" eşitadi.
- Odatdagi çeklovlar: bitta suhbat 10 daqiqa, 24 soatda hammasi 60 daqiqa, bitta raqam 15 daqiqa va 5 ta qönğiroq. Yaşirin
  raqamlarga jami 20 daqiqa. Summa çeklovini sozlamada özingiz qöyasiz.
- Namunaviy dasturda 2027-01-01 da ölçandi: bir daqiqa suhbat taxminan 5-6 AQŞ senti. Narx Gemini tarifiga boğliq.
- Suhbat ovozi yozib olinmaydi. Suhbat matni 90 kun saqlanadi: **Sozlamalar -> Qönğiroqlar jurnali**.

## Haqiqiy mijozlardan oldin

- [ ] Operatorda yönaltiriş yoqilgan: raqam javob bermasa yoki band bölsa, qönğiroq sotuvçining telefoniga ötadi.
- [ ] Gemini kaliti pullik. Bepul kalitda suhbatlar modelni örgatiş uçun işlatilişi mumkin.
- [ ] Mijoz robot bilan gaplaşayotganini eşitadi. Salomlaşuvni özingiz sinab köring.
- [ ] Mijozning ovozi va raqami bilan boğliq şaxsiy maʼlumot qoidalarini yuristdan söradingiz: ovoz Gemini xizmatiga ketadi.
- [ ] Bir neça sinov qönğiroğidan keyin buyurtmalarni va jurnalni tekşirdingiz.

**Hali sinalmagan:** haqiqiy SIP operatori bilan ulaniş. Birinçi qönğiroqlarni özingiz qiling va natijasini tekşiring.
Aloqa şifrlanmaydi (TLS, SRTP yöq), kodek - faqat G.711.
