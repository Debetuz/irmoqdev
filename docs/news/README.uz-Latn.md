<!-- Qölda tahrirlanmaydi: telegram/vX.Y.Z.md, keyin go run ./tools/tgpost -news -->

# IrmoqDev yangiliklari

<p align="center">
<kbd><a href="README.md">Ўзбекча</a></kbd>
<kbd><b>Özbekça</b></kbd>
<kbd><a href="README.ru.md">Русский</a></kbd>
<kbd><a href="README.en.md">English</a></kbd>
</p>

Har versiyada nima özgargani oddiy tilda. Yuklab oliş: [Releases](https://github.com/Debetuz/irmoqdev/releases). Töliq texnik röyxat: [CHANGELOG.md](../../CHANGELOG.md).

## 0.74.2 (2027-01-02)

Bu versiyada yangi imkoniyat yöq, xatolar tuzatildi

- Kod bilan ulangan kompyuterda hujjat yozsa böladi. Oldin serverdagi raqam bilan töqnaşib, birinçi sotuv ham saqlanmasdi. Endi raqam SOT-K1-2027-000001 körinişida. 0.74.0 yoki 0.74.1 da ulangan kompyuterni qayta ulang
- Ançadan beri işlab turgan bazaga yangi kompyuter ulanganda almaşuv rad etilmaydi
- Hujjatda faqat formatlangan matn yoki rasm özgartirilib, saqlamay çiqilsa, dastur endi ogohlantiradi. Oldin ular savolsiz yöqolardi
- Hujjatdagi «Fayllar» bölimiga öz nomi berilsa, fayllar röyxati yöqolmaydi
- Sayt yoki bot HTTP servisga boşqa parametr bilan sörov yuborsa, eski sörovning javobi qaytmaydi
- Gemini sarfi töliq körsatiladi: modelning öylaş tokenlari ham hisobga kiradi

Eslatma: tayyor Savdo'da almaşuv rejasi hali yöq, uni Konfiguratorda qöşasiz.

Yangilaşdan oldin bazadan nusxa oling.

## 0.74.1 (2027-01-02)

Bu versiyada yangi imkoniyat yöq, xatolar tuzatildi

- Savdo'da yangi kompyuterni bitta kod bilan ulaş işlaydi. Oldin dastur özi qöygan asosiy taşkilot va narx turi tufayli «bu bazada siz yozgan maʼlumot bor» deb rad etilardi. Endi ular serverdagisiga almaşadi
- Skriptda sörov natijasining ustuni xato yozilsa, tekşiruv buni aytadi. Oldin qiymat böş qolib, natija notöğri çiqardi
- Kelişilgan hujjatning vaqti sezilmas darajada özgartirilsa ham, eski kelişuv bilan ötib ketmaydi

Kod bilan ulaş uçun ikkala kompyuterda ham 0.74.1 bölsin.

Yangilaşdan oldin bazadan nusxa oling.

## 0.74.0 (2027-01-02)

- Ikki kompyuterdagi baza bitta kod bilan ulanadi. Boş bazada «Kompyuter ulaş» ni bosib kod olasiz, ikkinçi kompyuterda «Boş bazaga ulaş» ga qöyasiz. Login, parol va sozlama yoziş şart emas. Kod bir marta va 24 soat işlaydi
- Bazalar özi sinxronlanadi: har neça daqiqa yoki soatda, har kuni belgilangan vaqtda yoki dastur oçilganda. Aloqa uzilsa, dastur özi qayta urinadi
- Yangi kompyuterni ulaganda dastur bilan kelgan tayyor röyxatlar ikkilanmaydi. Öşa bazada siz yozgan yoki Excel'dan yuklagan maʼlumot bölsa, heç narsa öçmaydi
- Ekransiz serverda (Docker, VPS) birinçi administrator paroli fayldan olinadi
- Dasturni yangilaş antivirus faylni tekşirayotgan paytda töxtab qolmaydi

Bazalarni ulaş uçun dasturda almaşuv rejasi bölişi kerak, ikkala kompyuterda dastur versiyasi bir xil bölsin.

Yangilaşdan oldin bazadan nusxa oling.

## 0.73.1 (2027-01-02)

Bu versiyada yangi imkoniyat yöq, xatolar tuzatildi

- Telefon roboti mijozga aytilmagan summa böyiça buyurtma yozmaydi: hisob keçiksa, qayta hisoblab, yangi summani aytadi
- Telefon roboti rangi yoki ölçami bor tovar omborda turganda «qolmagan» demaydi
- SI yordamçisi «maʼlumotni özgartiradi» belgisi bor manzilga sörov yuborişdan oldin tasdiq oynasida tölov summasi ham körinadi. Tasdiqdan keyin summa özgarsa, heç narsa yuborilmaydi
- Dastur yonidagi WebView2 papkasi buzuq bölsa ham dastur oçiladi: Edge, Chrome yoki oddiy brauzerda

**Yangilaşdan oldin qarang.** Tarmoqqa oçilgan Launcher'ga parol qöyilmagan bölsa, u endi faqat öz kompyuteridan boşqariladi. Boşqa kompyuterdan kiriş uçun avval öşa yerda 127.0.0.1 manzilini oçib, parol qöying.

Yangilaşdan oldin bazadan nusxa oling.

## 0.73.0 (2027-01-02)

- Telegram botdan ommaviy xabarni har tilda alohida yoziş mumkin: har mijozga öz tilidagi matn boradi
- Taşqi manzilga «maʼlumotni özgartiradi» degan belgi qöyiladi: SI yordamçisi bunday manzilga faqat siz tasdiqlagandan keyin sörov yuboradi
- Oyna yuklangunça yopilsa yoki WebView2 işga tuşmasa, dastur yiqilmaydi, kerak bölsa Edge, Chrome yoki oddiy brauzerda oçiladi
- Hisobot otborida maydonlar telefonda siqilib qolmaydi, keng ekranda esa bir qatorga köproq siğadi

**Yangilaşdan oldin qarang.** Sörov tilida yozilgan hisobot endi u maʼlumot oladigan har registr, hujjat va maʼlumotnomaga öqiş huquqi bor xodimgagina oçiladi. Qaysi rolga qaysi huquq yetişmasligini Konfiguratordagi tekşiruv aytadi.

Yangilaşdan oldin bazadan nusxa oling.

## 0.72.2 (2027-01-02)

Bu versiyada yangi imkoniyat yöq, xatolar tuzatildi

- Hujjat boşqa bölimga ötsa, eski bölim xodimi uning kelişuv izohlarini va «hozir kim tahrirlayapti» belgisini körmaydi
- Xodim menyuda va API tavsifida faqat unga ruxsat etilgan hisobot, maʼlumotnoma va amallarni köradi
- Taşqi dastur yozuv identifikatorini katta harf bilan yoki defissiz yuborsa ham, yozuv topiladi va fayl töğri hujjatga qöşiladi
- Provodkani faqat öz kontragenti böyiça köradigan xodimga röyxat böş çiqib qolmaydi
- Konfiguratsiya papkasidagi havola orqali parolli fayl tayyor dastur içiga tuşib qolmaydi
- Ikki baza bir xil guruhlar aylanasini bir paytda tuzatsa, uçraşgan tahrirlar röyxatida bitta yozuv qoladi

Yangilaşdan oldin bazadan nusxa oling.

## 0.72.1 (2027-01-02)

Bu versiyada yangi imkoniyat yöq, xatolar tuzatildi

- Hisobot davri oxirgi kunni töliq oladi va ortiqça kun qöşmaydi: ilgari kunning oxirgi soniyasidagi harakat tuşib qolişi mumkin edi
- Ikki xodim bir vaqtda guruhlarni bir-birining içiga köçirsa, ular röyxatdan yöqolib qolmaydi
- Hujjat faylini özgartiriş qoidasi yoziş paytida ham tekşiriladi: öşa lahzada davr yopilsa, fayl özgarmaydi
- Fayl qöşilsa yoki öçirilsa, boşqa oynadagi röyxat ham darrov yangilanadi
- Telegram bot xabarni yuborilayotgan paytdagi tilda yozadi: mijoz tilni almaştirgan bölsa, eski tilda ketmaydi
- Kirişdagi soxta urinişlar xotirani töldirib yubormaydi
- Yarim kelgan sörov jimgina bajarilmaydi, xatosi aytiladi

Yangilaşdan oldin bazadan nusxa oling.

## 0.72.0 (2027-01-02)

Bu versiya bazalar almaşuvi, hisobot va Windows xizmatidagi xatolarni tuzatadi

- Nusxadan qölda tiklangan baza almaşuvda özgariş yöqotmaydi, aloqa uzilganda ham
- Gemini yoki şunga öxşaş SI xizmati bir lahza band bölsa, dastur sörovni özi qayta yuboradi
- Hisobotga keyingi davrning birinçi lahzasidagi harakat qöşilib ketmaydi: ilgari u ikki davrda ham çiqardi
- Dasturni Windows xizmatiga ötkazganda telefon robotining parolini qayta kiritiş kerak emas
- Windows paroli almaşib, sirlar oçilmay qolsa, ularni qayta kiritişning özi yetarli
- Launcher'da birinçi parolni bitta odam qöyadi: bir vaqtda uringan boşqa odamga rad javobi beriladi
- Dastur nomi faqat bitta tilda yozilgan bölsa ham oyna oçiladi
- Nomida katta harf bor summa boşqa hisoblar rejasiga ögirilganda yöqolmaydi

Yangilaşdan oldin bazadan nusxa oling. Almaşuvdagi hamma bazani yangilang.

## 0.71.0 (2027-01-02)

Telefon roboti mijoz bilan gaplaşadi va buyurtma qoralamasini yozadi

- Robot özbekça va rusça gaplaşadi, narx va qoldiqni bazadan aytadi
- Buyurtmani mijoz summani eşitib, rozi bölgandan keyin yozadi
- Telefon raqamisiz, mikrofon bilan sinab köriş mumkin
- Savdoda robot tayyor: internet-raqam (SIP) va SI kaliti kiritiladi
- Nusxadan tiklangan baza almaşuvda maʼlumot yöqotmaydi
- Buzuq zaxira butun nusxalarni siqib çiqarmaydi
- Katta bazada röyxat va hisobotlar tez oçiladi
- Kiriş himoyasi kuçaydi, Savdo xabarlari 4 tilda

Robot haqiqiy telefon operatorida hali sinalmagan: avval sotuvçiga yönaltirişni yoqib qöying.

Muhim: 0.70.0 da fayldan örnatiş işlamaydi. Dastur faylini qölda almaştiring yoki `Dastur.exe -update yangi.exe` ni işga tuşiring.

Yangilaşdan oldin bazadan nusxa oling. Almaşuvdagi hamma bazani yangilang.

## 0.70.0 (2027-01-02)

Telegram bot mijoz bilan u tanlagan tilda gaplaşadi, huquqlar va kiriş himoyasi kuçaydi

- Bot /start da tilni söraydi va eslab qoladi. Keyin /til bilan almaşadi
- Botning kerakmas tili tizim sozlamasidagi Telegram sahifasida yopiladi
- Yaşirin maydon va yopiq provodkalar endi heç qayerda körinmaydi
- Parolni ketma-ket topişga uriniş 5 ta xatodan keyin töxtatiladi
- Ötkazilgan hujjatga biriktirilgan fayl öçmaydi
- Davr oxiri «31.12» bölsa, 31-dekabr hujjatlari ham hisobotga kiradi
- Savdo: tarix katta bölsa ham sotuv tez ötkaziladi
- Tor oynada forma ustunlari özi kamayadi

Muhim: ilgari yiğilgan .exe içiga parol fayli tuşgan bölişi mumkin. `irmoq unpack` bilan tekşiring, topilsa parollarni almaştiring.

Yangilaşdan oldin bazadan nusxa oling.

## 0.69.0 (2027-01-02)

Hisobot Konfiguratorda töliq tayyorlanadi: köriş, nomlar, diagramma, oraliq jamilar va tanlov

- Hisobot saqlanmasdan haqiqiy maʼlumot bilan körinadi
- Ustunlar röyxatdan tanlanadi, nomlari 4 tilda yoziladi, tartibi ↑↓ bilan almaşadi
- Qator bosilganda qaysi jurnal yoki hisobot oçilişi röyxatdan tanlanadi
- Bitta diagrammada 6 tagaça körsatkiç: ustun, çiziq, yuza
- Har guruhda oraliq jami bor, guruh yiğiladi va yoyiladi. Ekran, CSV va Excel bir xil
- Tanlovda şart: teng emas, röyxatda, içida bor, katta, kiçik, böş
- Fiskal çek tasdiğini kassir qölda yoza olmaydi
- Butun sonli miqdorda çiqim endi manfiy: bunday hisobot jamisi özgaradi

Yangilaşdan oldin bazadan nusxa oling.

## 0.68.1 (2027-01-01)

Bu versiya maʼlumot yöqolişi va huquqlarga oid xatolarni tuzatadi

- Kassa oçiq turganda röyxatning yangilanişi yiğilgan çekni öçirib yubormaydi
- Hujjatda sana yozib turganingizda avtomatik hisob uni öçirmaydi
- Dastur yangilanayotganda yangi iş boşlanmaydi: ilgari u örtada uzilib qolardi
- «Bekor qilindi» deyilgan iş keyin bazaga yozmaydi
- Bazalar almaşganda hujjatlar orasidagi «asosida kiritilgan» bog'laniş ham ötadi
- Xodimga faqat ruxsat etilgan qatorlar körinişi aniqroq tekşiriladi
- Konfiguratorda bir neça fayl birga saqlanadi: örtada uzilsa, yarmisi yangi bölib qolmaydi
- `irmoq check` yaşirin maydon skript orqali körinib qolişidan ogohlantiradi

Bazalar almaşayotgan bölsa, ikkalasini ham yangilang. Yangilaşdan oldin bazadan nusxa oling.

## 0.68.0 (2027-01-01)

Bosma şakllar Konfiguratorda töliq tayyorlanadi, sörovlar tezlaşdi, huquqlar qattiqroq

- Bosma şakl saqlanmasdan haqiqiy hujjat bilan körinadi
- Şaklga logotip va tovar surati qöyiladi, kataklar birlaşadi, jadval şapkasi har sahifada takrorlanadi
- Tayyor Excel blankni yuklang: undan maket yasaladi
- Narxnoma va yorliq: maʼlumotnomada ham bosma şakl bor
- «Skriptlar» vkladkasi: obyektning hamma kodi bir joyda
- Sörovga röyxat yoki jadval beriladi. Savdoda 1000 ta tovarga narx belgilaş endi bir lahza
- Rasm faqat yozuvni köra oladigan xodimga oçiladi, bir xodimda ikki rol bölsa ham yaşirin maydon yopiq qoladi
- Dastur yopilganda fondagi iş 10 soniyagaça kutiladi

Yangilaşdan oldin bazadan nusxa oling.

## 0.67.0 (2027-01-01)

Bir neça baza orasida almaşuv tartibli böldi, hisoblar rejasi töliqroq, saqlaş işonçliroq

- Almaşuvda bitta baza markaz qilib belgilanadi: bir yozuvni ikki baza özgartirsa, markazdagisi qoladi, almaştirilgan qiymat röyxatda körinib turadi
- Balansdan taşqari hisoblar: ijaraga olingan uskuna yoki saqlaşdagi tovar uçun bir tomonli provodka
- Hisob maydoni bosilganda hisoblar rejasi daraxt körinişida oçiladi, kod yoki nom böyiça qidiriladi
- Hujjatlar röyxatida bitta bosiş qatorni tanlaydi, ikki marta bosiş oçadi, tugmalar tanlangan qatorga işlaydi
- Formadagi tugma özi takrorlanişi mumkin: masalan, kurs yoki qoldiq har daqiqada yangilanadi
- Hisobotning jami qatorlari endi Excel va CSV faylida ham bor
- Saqlaş paytida yozilgan maʼlumot yöqolmaydi, Konfiguratorda esa tok öçsa ham fayl buzilmaydi

Almaşadigan bazalarni birga yangilang. Uç va undan köp baza bölsa, avval markazni belgilang: usiz almaşuv töxtaydi.

## 0.66.0 (2026-12-31)

Skript qayerda sekinlaşayotgani körinadi, tayyor sörov esa konstruktorda oçiladi

- «Ölçaş» tugmasi skriptning qaysi qatori neça marta işlagani va qança vaqt olganini körsatadi. Bazaga heç narsa yozilmaydi
- Hisobot yoki skriptdagi mavjud sörov konstruktorda oçiladi, özgartiriladi va öz joyiga qaytadi
- Shift+Alt+F kodni tekislaydi, şart, tsikl, harakat va sörov uçun tayyor namunalar bor
- Sanani çala kiritsangiz, dastur buni aytadi: avval bunday sana jimgina yöqolib qolardi
- Dastur yopilganda bajarilayotgan reglament işi kutiladi, ulgurmasa sababi iş tarixida qoladi
- Internet sekin bölganda tanlov röyxati özi qayta oçilib, keyingi maydonni tösib qöymaydi

## 0.65.0 (2026-12-31)

Dastur xatoni oldindan aytadi, qoidani esa özingiz qöyasiz

- Hujjatni öçiriş yoki bekor qilişdan oldin dastur şartni tekşiradi: masalan, sotuvi bor mijoz öçirişga belgilanmaydi
- Yangi hujjat oçilganda maydonlarni skript özi töldirib beradi
- Skriptda maydon nomi xato yozilsa, Konfigurator qatorini va töğri nomini aytadi
- Debugger endi hamma skriptda işlaydi: qatorma-qator yurasiz, modul içiga kirasiz, özgaruvçilarni körasiz
- Yangi registr Konfiguratorning özida, bitta tugma bilan tuziladi
- Ötkazilmay qolgan hujjat bor oy yopilmaydi: dastur aynan qaysi hujjat ekanini aytadi
- Huquqi çeklangan xodim hujjatni saqlaganda hisob va asos hujjat yöqolib qolmaydi

**Yangilaşdan oldin öqing**
Oyni yopiş rad etilsa, xabarda aytilgan hujjatni ötkazing yoki öçirişga belgilang. Avval bunday oy öşa hujjatsiz yopilib ketardi

## 0.64.1 (2026-12-30)

Bu versiya huquqlar va skriptlardagi xatolarni tuzatadi

- Sayt yoki bot bitta sörovni qayta yuborsa, javobda hozir yaşirilgan maydonlar körinmaydi
- Yozuv butunlay öçirilgan yoki endi yopiq bölsa, sayt yoki bot buni aniq xabardan biladi, ikkinçi yozuv oçilmaydi
- Skriptda nolga böliş yana bir holatda xatosiz ötib ketmaydi, xabarda qatori körsatiladi
- Skriptda haddan taşqari uzun son formati notöğri natija emas, aniq xato beradi
- Matndan bölak oliş SQLite va PostgreSQL'da bir xil işlaydi

**Yangilaşdan oldin öqing**
Konfiguratsiyada butun son örniga kasr yozilib, `<<` orqali qöşilgan bölsa, dastur endi uni oçmaydi va xato qatorini körsatadi. Avval son xatosiz yaxlitlanardi

## 0.64.0 (2026-12-30)

Endi hujjat qanday yozuvlar qilganini bitta tugma bilan körasiz

- «Dt/Kt» tugmasi hujjat provodkalarini va registr harakatlarini bitta oynada oçadi: röyxatdan ham, hujjatning özidan ham
- Buxgalteriyasi yöq dasturda şu tugma «Harakatlar» deb yoziladi
- Kassada tölov oynasi ustida qidiruv oçiq turganda bosilgan Enter çekni ötkazib yubormaydi
- Biror oyna oçiq turganda Ctrl+S va Ctrl+Enter orqadagi hujjatga tegmaydi
- Excel faylda bir xil nomli ustunlar bölsa, ular raqami bilan farqlanadi
- Bitta bazada ikki server işlasa, almaşuvda hujjat çala holatda ketmaydi

Kassada işlaydiganlarga yangilaşni tavsiya qilamiz

## 0.63.6 (2026-12-30)

Bu versiya huquqlar va Excel'dan yuklaşdagi xatolarni tuzatadi

- Baʼzi maydonlar yaşirilgan xodim endi yangi mijoz yoki tovar qöşa oladi
- Yaşirilgan maydondagi qiymat xato xabarida ham körinmaydi
- Xodimning logini öçirilib, şu nom bilan boşqa xodim oçilsa, eskisining sozlamalari unga ötmaydi
- Excel'dan yuklaşda yangi fayl öqilayotganda eskisi yozilib qolmaydi
- Hujjat tarixida hamma amal nomi tuşunarli tilda

**Yangilaşdan oldin öqing**
Savdo dasturida omborçi endi hujjatni faqat bugungi yoki keyingi sana bilan ötkazadi. Ötkazilganini bekor qila olmaydi va özgartira olmaydi. Buni işonçli xodimga alohida rol bilan bering

## 0.63.5 (2026-12-30)

Bu versiya oyni yopişdagi xatolarni tuzatadi

- Oy yopilayotgan paytda boşqa xodim şu oyga hujjat ötkazsa, bekor qilsa yoki tahrirlasa, dastur buni sezadi va hisobni yangi maʼlumot bilan qayta bajaradi
- Oy soat 10:00 da yopilsa ham, şu kunning keçqurungi hujjatlari hisobga kiradi
- Oy yopilişini bekor qiliş boşqa foydalanuvçi hozirgina qöygan taqiqlaş sanasini özgartirmaydi
- Bir kunni ikki hujjat yopgan bölsa, davrni faqat oxirgisi oçadi

**Tekşirib köring**
Oyni yopuvçi hujjatning soati 23:59 dan erta bölsa, şu kunda undan keyin ötgan hujjatlar hisobga kirganini tekşiring. Yangilaş avval yopilgan oylarni qayta hisoblamaydi

## 0.63.4 (2026-12-29)

- Inglizça Excel'dan qöyilgan yoki CSV'dan yuklangan 50,000 endi 50 bölib qolmaydi. Dastur son formatini jadvaldagi boşqa sonlardan aniqlaydi, aniqlay olmasa, sizdan söraydi: 50000 yoki 50
- Taqiqlaş sanasidan oldingi yopilgan davrga hisob-kitob yozuvi tuşmaydi va u yerdan öçmaydi: qayta hisoblaş, bekor qiliş va tahrir rad etiladi
- PostgreSQL: oyni yopuvçi hujjat tahrirlanayotganda boşqa xodimlar hujjat ötkazişda kutib qolmaydi
- Konfiguratorda BI diagrammasi, maʼlumotlar töplami, almaşuv rejasi, reglament işi, yangilaş işlovi va hujjat kengaytmasi ham daraxtda körinadi

**Tekşirib köring**
Avval inglizça Excel'dan nusxa köçirib qöygan bölsangiz, öşa qatorlarning summasini tekşiring: 1000 marta kam yozilgan bölişi mumkin. Yangilaş eski yozuvlarni tuzatmaydi

## 0.63.3 (2026-12-29)

- Savdo dasturi endi tayyor holda yuklab olinadi: Savdo-windows-amd64.zip. Arxivni papkaga oçib, Savdo.exe ni işga tuşirasiz, server va internet kerak emas. Bepul
- Arxivda qisqa yöriqnoma bor (OQING.txt): birinçi qadamlar va yangilaş tartibi
- SI yordamçi bilan yangi dastur yasasangiz, dastur tayyor bölgaç u guruhda körsatiş uçun qisqa matn taklif qiladi. Heç narsa özi yuborilmaydi: matnni öqiysiz va xohlasangiz özingiz joylaysiz

**Savdoni birinçi marta oçganda**
Avval Sozlamalar bölimida «Soliq rejimini belgilaş» hujjatini kiriting: usiz kirim, sotuv va kassa çeki ötmaydi

## 0.63.2 (2026-12-29)

- Kirim sanasi keyinga surilsa, miqdori kamaysa yoki kirim bekor qilinsa, dastur qaysi kundan boşlab nima va qança yetmasligini aytadi
- Inglizça interfeysda summa va miqdor saqlaşda 1000 marta kamayib qolardi (50,000 örniga 50). Tuzatildi
- Oyni yopiş, hisoblar rejalari orasidagi köçiriş va iş haqini qayta hisoblaş boşqa hujjat bilan bir vaqtga töğri kelsa ham töğri summa yoziladi
- PostgreSQL bazada tarmoq jim qolsa, boşqalarning işi uzoq töxtab turmaydi
- Savdo 2.1: soliq rejimi sanasi bilan saqlanadi, eski hujjat qayta ötkazilganda yangi rejimda hisoblanmaydi
- Savdo: sotuvda bir neçta tovar yetmasa, hammasi bitta xabarda çiqadi
- Savdo: ikkinçi taşkilotning kassa çekiga uning öz QQS stavkasi tuşadi

**Yangilaşdan oldin**
1. Savdo 2.1 ga ötgaç, avval «Soliq rejimini belgilaş» hujjatini kiriting: usiz kirim, sotuv va kassa çeki ötmaydi
2. Inglizça interfeysda işlagan bölsangiz, 1 000 dan 999 999 gaça summali hujjatlarni tekşiring: ilgari notöğri saqlanganini yangilaş tuzatmaydi

## 0.63.1 (2026-12-29)

- Hisoblar rejasida endi faqat hisoblar röyxati turadi, kerakli hisobni topiş osonlaşdi
- Aylanma-saldo öz sahifasiga köçdi: reja tepasidagi «Aylanma-saldo» tugmasi bilan oçiladi. Guruh hisoblar jami va qoldiq sanasini tanlaş öşa yerda

Sozlamani özgartiriş kerak emas. 0.62.0 va undan eski versiyadan yangilayotgan bölsangiz, avval 0.63.0 xabaridagi «Yangilaşdan oldin» bölimini öqing.

## 0.63.0 (2026-12-28)

- Ötkazilgan hujjatni tahrirlaş endi bölinmas amal: yo hammasi yoziladi, yo heç narsa özgarmaydi
- Tahrir rad etilsa, aloqa uzilsa yoki dastur öçib qolsa, hujjat, qoldiq va tannarx avvalgidek qoladi
- Bir kişi hujjatni saqlayotganda boşqalar röyxat va hisobotda yarim holatni körmaydi
- Ötkazilgan hujjat tezroq saqlanadi: 100 qatorli hujjat PostgreSQL bazada 115 örniga 45 millisekundda
- Saqlab bölmasa, xabar hujjat qanday holatda qolganini va endi nima qilişni aytadi
- Kirim bilan bir xil vaqtda yozilgan sotuvning tannarxi eskirsa, dastur buni endi biladi va qayta ötkazişni söraydi

**Yangilaşdan oldin**
1. Juda sekin hujjatlar: saqlaş SQLite bazada 4 soniyadan, PostgreSQL bazada 15 soniyadan oşsa, tahrir yozilmaydi. Bunday hujjatni ötkazişdan çiqarib, özgartirib, qayta ötkazing
2. PostgreSQL bazada köp kişi bir vaqtda aynan bir xil tovarli ötkazilgan hujjatlarni tahrirlasa, saqlaş oldingidan sekinroq bölişi mumkin
3. SQLite bazasida registrning `type: uuid` ölçovi bölsa, 0.60.3 va undan eski versiyadan hozirça yangilamang. Savdo va Korxonada bunday ölçov yöq

## 0.62.0 (2026-12-28)

- Kelişuv hujjatning aynan körilgan mazmuniga beriladi: keyin özgartirilgan hujjat eski kelişuv bilan ötmaydi
- Ötkazilgan hujjatni tahrirlayotganda aloqa uzilsa yoki dastur öçsa, u qoralamada qolib ketmaydi: dastur uni özi tiklaydi yoki sababi bilan röyxatga qöyadi
- Qayta ötkaziş töxtab qolsa, buni hamma köradi va kimga murojaat qilişni biladi
- Bazalar orasida almaşuv ketayotganda hujjatni boşqa odam tahrirlasa ham, ikkinçi bazaga töğri holati boradi
- Jurnalda ham hujjat röyxatidagi menyu: ötkaziş, nusxa, bosma şakl, tarix, öçirişga belgilaş
- Jurnal noutbuk ekraniga siğadi, öçirişga belgilangan hujjat çizilgan holda joyida turadi
- Hujjat formasi ixçamroq, bloklar orasini özingiz sozlaysiz

**Yangilaşdan oldin**
1. Kelişuvi şart hujjat kelişilgan yoki kelişuvga yuborilgan, lekin hali ötkazilmagan bölsa, yangilangandan keyin uni qayta yuboriş kerak. Imkoni bölsa, bunday hujjatlarni oldin ötkazib oling
2. SQLite bazasida registrning `type: uuid` ölçovi bölsa, 0.60.3 va undan eski versiyadan hozirça yangilamang: katta harfda yozilgan eski qoldiq topilmasligi mumkin. Savdo va Korxonada bunday ölçov yöq

## 0.61.0 (2026-12-28)

- Xodim faqat öziga ruxsat berilganini köradi: yopiq nomlar endi bosma şakl, Excel, hisobot, tarix va xato xabarlarida ham çiqmaydi
- Xodim öçirilsa yoki töxtatilsa, oçiq oynasi darhol uziladi va Telegram xabarlari bormaydi
- Tovar yetmasa, hamma yetmagan qatorlar bitta xabarda körinadi
- Qoldiq hisobi aniqroq: bir vaqtda ötkazilgan hujjatlar uni minusga tuşirmaydi
- Savdo: kirim va çiqim kassa orderini bosib çiqariş, «Tölov uçun hisob» blanki tört tilda
- Kassir ekranida narxi hali çiqmagan tovar nol sömga sotilib ketmaydi
- Yangi bazani örnatiş yarim yölda uzilsa, çala baza qolmaydi

**Yangilaşdan oldin**
1. Dastur yasovçilar `irmoq check` va `irmoq test` ni yurgizsin: tekşiruv qattiqlaşdi, avval bilinmagan xatolar endi çiqadi
2. Ayrim xodimlar Telegram çatini qayta ulaşi kerak: foydalanuvçilar va parollar qöyilmasdan oldin ulangan çatlar endi işlamaydi
3. IrmoqDev'ga ulangan taşqi dasturlar manzildagi qiymatlarni töğri kodlab yuborsin (URL encoding), aks holda sörov rad etiladi
4. SQLite bazasida registrning `type: uuid` ölçovi bölsa, hozirça yangilamang: katta harfda yozilgan eski qoldiq topilmasligi mumkin. Savdo va Korxonada bunday ölçov yöq

## 0.60.3 (2026-12-27)

- Planşet va tor oynada yuqori panel töğri işlaydi: dastur nomi uzun bölsa ham «Tizim» va «Boş sahifa» tugmalari körinib turadi
- Yangi böş baza bilan birinçi marta işga tuşirganda nima qiliş kerakligi aniq aytiladi
- Dastur yasovçilarga: `irmoq check` endi hisobot bezagi va tanlov filtridagi notöğri qiymatni, bir-birini aylana çaqiradigan modullarni topadi. Şunday qiymati bor sozlama endi yuklanmaydi, yangilaşdan oldin `irmoq check` ni yurgizing
- Dastur yasovçilarga: `irmoq mcp` sozlamaning hamma obyekt turini körsatadi

## 0.60.2 (2026-12-27)

- Ötkazilgan kirim hujjatini kamaytirganda qoldiq minusga tuşib qolmaydi: tovar allaqaçon sotilgan bölsa, dastur ruxsat bermaydi
- Köp kişi bir vaqtda hujjat ötkazganda dastur osilib qolmaydi (PostgreSQL bazasi)
- Son katagiga kirsangiz, eski qiymat belgilanadi va yangi son uning örniga yoziladi
- Qarzlar va rezervlar hisoboti har oçilganda eng oxirgi holatni körsatadi
- Yopilgan davrga hujjat yozib bölmaydi, parol almaşganda eski seanslar yopiladi
- Dastur yasovçilarga: `GROUP BY 'Jami'` kabi özgarmas qiymatli hisobot endi tekşiruvda xato beradi. Yangilaşdan oldin `irmoq check` ni yurgizing

## 0.60.1 (2026-12-27)

- «Öçirişga belgilaş» endi bitta bosişda: hujjat ötkazilgan bölsa, ötkaziş özi bekor qilinadi, qöşimça savol çiqmaydi
- Belgilangan hujjat röyxatdan yöqolmaydi: ustiga çizilgan holda turadi va belgini qaytarib oliş mumkin. Kerak bölmasa, «Yana» menyusidan yaşirib qöyasiz
- Bir partiyaga keyin yana kirim tuşgan bölsa ham, oldingi kirim hujjatini bekor qiliş mumkin. Faqat şu partiyadan tovar çiqib ketgan bölsa, dastur ruxsat bermaydi
- Hujjatda «Saqlaş va ötkaziş» birinçi tugma böldi, yonida «Saqlaş» va «Ötkaziş va yopiş» turadi

## 0.60.0 (2026-12-27)

- Hujjatni oxirigaça töldirmasdan ham saqlaş mumkin: kiritgan qatorlaringiz yöqolmaydi, qolganini keyin töldirasiz
- «Saqlaş» qaysi maydonlar böş qolganini aytadi, «Ötkaziş» esa hammasini talab qiladi va böş kataklarni qizil qilib körsatadi
- Röyxat va jurnalda çala hujjat «Töliq emas» belgisi bilan körinadi
- Çop şaklida kiritilmagan summa «nol söm» deb çiqmaydi
- Har hujjat turida alohida yoqiladi: `incomplete_drafts: true`. Yoqilmasa, heç narsa özgarmaydi

## 0.59.0 (2026-12-27)

- Röyxatlar qulayroq: «Yangi» tugmasi çapda, birinçi, «Ötkaziş» doim körinadi, filtr tanlanişi bilan işlaydi
- Hujjatlarni davr va tur böyiça birdaniga ötkaziş sahifasi
- Orqa sana bilan kiritilgan çiqimda qoldiq yetmasa, dastur darhol ogohlantiradi
- Huquqlar aniqroq: ötkaziş, bekor qiliş, ötkazilganni özgartiriş va orqa sana alohida beriladi
- Hujjatni kim tahrirlayotgani körinadi
- Öçirişga belgilangan yozuvni qaysi hujjat uşlab turgani aniq aytiladi
- Orqa sana bilan kiritilgan hujjatning soati qoida bilan qöyiladi
- Qayta ötkaziş faqat natijasi tartibga boğliq hujjatlarga tegadi, xohlasangiz har ombor böyiça alohida
