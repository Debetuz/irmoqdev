# IRMOQ — özgarişlar jurnali

Platforma versiyasi: `version/version.go` (`Version`), git teg `vX.Y.Z`.
Semver: yangi imkoniyat — MINOR, tuzatiş — PATCH. Har versiya şu faylga yoziladi
(`version/version_test.go` joriy versiya bölimi borligini tekşiradi).
Konfiguratsiya (sxema) versiyasi alohida: YAML fayllar xeşi (`SchemaRegistry.Version`).

## Keyingi reliz

**Tuzatildi**

- **Katta navbat bitta sinxronlaşda töliq keladi (O86 c).** Narigi bazada 20 000 dan köp özgariş yiğilgan bölsa, «Sinxronlaş» faqat birinçi qismini olardi va
  uni 50 marta qayta sörardi, qolgani keyingi sinxronlaşlarga qolardi. Endi har qism olingaç tasdiqlanadi va keyingisi söraladi. Test:
  `TestExchange_SyncReceivesAllPages`.
- **Katta navbatda almaşuv «notöğri havola» deb töxtab qolmaydi (O86 b).** Eski hujjatga keyinroq qöşilgan tovar qöyilsa va ikkalasi navbatning boşqa-boşqa
  qismiga tuşsa, narigi baza birinçi qismni rad etardi va qayta urinişlar ham ötmasdi. Endi havola qilingan yozuv öşa qism bilan birga ketadi. Yuboruvçi
  bazani yangilaş kifoya. Test: `TestExchange_SyncPageRefsAhead`.

## 0.74.2 (2027-01-02)

**Tuzatildi**

- **Kod bilan ulangan kompyuterda hujjat yozsa böladi (O248).** Serverda raqamlangan hujjatlar bölsa, yangi kompyuter birinçi sotuvnidayoq «bunday yozuv bor» xatosini berardi:
  uning raqami ham 1 dan boşlanardi. Endi har ulangan kompyuter öz belgisini oladi va raqam `SOT-K1-2027-000001` körinişida çiqadi, server raqamlari özgarmaydi. Ikki töla baza
  birlaştirilganda bir xil raqamli hujjatlardan servernikisi raqamini saqlaydi, ikkinçisi yangisini oladi (tarixida yoziladi), almaşuv töxtamaydi. 0.74.0 yoki 0.74.1 da ulangan
  kompyuterni qayta ulang yoki «Maʼlumot almaşuvi» sahifasida unga raqam prefiksi bering. Testlar: `TestExchangeLink_Numbers*`, `TestExchange_NumbersNoCenter`.
- **Eski bazaga yangi kompyuter ulanganda almaşuv töxtab qolmaydi.** Dasturning keyingi versiyasida qöşilgan ixtiyoriy matn maydoni eski bazada böş (NULL) turardi,
  yangi oçilgan baza esa uni «töldirilmagan» deb butun xabarni rad etardi. Endi almaşuvda u böş matn bölib boradi, eski platformadan kelgani ham qabul
  qilinadi. Test: `TestExchangeLink_AddedText`.
- `irmoq check` ning çakana savdo maslahati har safar bir xil hujjat nomini körsatadi. Bir nechta hujjat kassaga öxşasa,
  nom har işga tuşirişda boşqa çiqardi.
- **Formatlangan matn va rasm savolsiz yöqolmaydi (O111).** Hujjat yoki maʼlumotnomada faqat formatlangan matn yoki rasm özgartirilib, saqlamasdan çiqilsa,
  dastur «saqlanmagan özgariş bor» demasdi. Endi söraydi. Test: `TestUI_UnsavedRichTextAndImage`.
- **HTTP servisga boşqa parametr bilan kelgan sörov eski javobni olmaydi (O59).** `/hs/*` ga bitta `Idempotency-Key` bilan avval `?x=1`, keyin `?x=2` yuborilsa,
  ikkinçisi bajarilmasdan birinçisining javobi qaytardi. Endi 422. Test: `TestSQLite_IdempotencyHTTPService`.
- **Gemini sarfi töliq körsatiladi (O155).** Modelning öylaş tokenlari ham pullik, lekin hisobga kirmasdi. Test: `TestGemini_ToolLoopAndAttachments`.
- **«Fayllar» bölimiga öz nomi berilsa, fayllar yöqolmaydi (O57).** Buyruqlar panelida şu bölimga nom qöyilsa, butun bölim matnga aylanib, röyxat va
  «Fayl qöşiş» tugmasi yöqolardi. Endi faqat sarlavha almaşadi. Test: `TestUI_AttachmentsTitle`.

## 0.74.1 (2027-01-02)

**Tuzatildi**

- **Savdo'da «Yangi kompyuter» ulanişi işlaydi (O245).** Savdo yangi bazaga asosiy taşkilot va asosiy narx turini özi qöyadi. Şu ikkisi konstantada turgani uçun ikkinçi
  kompyuter «bu bazada siz yozgan maʼlumot bor» deb rad etilardi. Endi ulanganda ular serverdagi taşkilot va narx turiga almaşadi. Aloqa şu payt uzilib qolsa,
  keyingi sinxronlaşda qöyiladi, bu orada özingiz tanlaganingiz özgarmaydi. Ikkala kompyuterda ham 0.74.1 bölsin. Test: `TestExchangeLink_FreshConstants`.
- **Skriptda sörov natijasining ustuni xato yozilsa, tekşiruv aytadi (O65).** `for r in query.run("SELECT i.title AS t ...")` içida `r.tt` yozilsa, qiymat jim
  `undefined` bölib, natija notöğri çiqardi. Endi `irmoq check` va Konfigurator ogohlantiradi. HTTP servisdagi `request`, taşqi çaqiruv javobidagi
  `response` va hisoblar rejasi tarjimasidagi `entry` maydonlari ham şunday tekşiriladi. Testlar: `TestCheck_QueryRunColumns`, `TestCheck_MappingEntry`,
  `TestFieldsMatchRunners`.
- **Kelişilgan hujjatning vaqti sezilmasdan özgarmaydi (O24).** SQLite vaqtni mikrosekunddan ham mayda saqlardi, kelişuv esa mikrosekundgaça soliştiradi:
  juda mayda farq eski kelişuv bilan ötib ketardi. Endi hujjat va maʼlumotnomadagi vaqt ikkala bazada ham mikrosekundgaça yoziladi. Registrlar va ulardagi
  partiyalar özgarmaydi. Test: `TestSQLite_TimePrecision`.

## 0.74.0 (2027-01-02)

**Yangi**

- **Ikki kompyuterdagi baza bitta kod bilan ulanadi (O244).** «Maʼlumot almaşuvi» sahifasida asosiy bazada «Kompyuter ulaş», ikkinçi kompyuterda «Boş bazaga
  ulaş» tugmasi bor. Kod bir marta, 24 soat işlaydi. Tugun kodi, login va parolni yoziş kerak emas: ulangan kompyuter öz kalitini oladi, u faqat almaşuvga yaraydi va
  bazada şifrlangan turadi. Yangi kompyuterda dastur bilan kelgan tayyor röyxatlar serverniki bilan almaşadi va ikkilanmaydi. U yerda siz yozgan yoki Excel'dan yuklagan
  bitta yozuv bölsa ham heç narsa öçmaydi, örniga ikkala bazani birlaştiriş taklif qilinadi. Testlar: `TestExchangeLink_*`, `TestUI_ExchangeLink`.
- **Bazalar özi sinxronlanadi (O244).** Har tugunga jadval qöyiladi: har N daqiqa yoki soatda, har kuni belgilangan vaqtlarda, dastur oçilganda yoki faqat tugma bilan. Aloqa bölmasa
  1, 2, 5, 15 daqiqadan keyin qayta uriniladi. Kod bilan ulangan baza har 15 daqiqada va dastur oçilganda sinxronlanadi. Testlar: `TestExchangeAuto_*`, `TestUI_ExchangeAuto`.
- **Ekransiz serverda birinçi administrator fayldagi parol bilan qöşiladi (O244)** (`IRMOQ_ADMIN_PASSWORD_FILE`, Docker va VPS uçun, `docs/LINUX.md`). Foydalanuvçi bor
  bazada fayl heç narsani özgartirmaydi. Test: `TestSetupAdminFile`.

**Tuzatildi**

- **Yangilaş antivirus tufayli yiqilmaydi (O247).** Antivirus hozir yuklangan faylni bir lahza tekşirib turgan payt Windows uni almaştirişga bermaydi va yangilaş darhol xato
  bilan töxtar edi. Endi dastur 5 soniyagaça qayta urinadi. Eski versiyaga qaytişda ham şunday. Test: `TestSwap_FileBusy`.

## 0.73.1 (2027-01-02)

**Özgardi (yangilaşdan oldin qarang)**

- **Parol qöyilmagan Launcher tarmoqdan boşqarilmaydi (O218).** Uni boşqa kompyuterdan parolsiz işlatgan bölsangiz, öz kompyuterida `http://127.0.0.1:<port>` ni oçib
  parol qöying, keyin avvalgidek kiring.

**Tuzatildi**

- **Tarmoqqa oçilgan Launcher'ni parolsiz boşqa kompyuterdan boşqarib bölmaydi (O218).** `-addr 0.0.0.0:9000` bilan oçilib, parol hali qöyilmagan bölsa,
  tarmoqdagi istalgan kişi bazalarni körar, işga tuşirar, platformani almaştirar va birinçi parolni özi qöyib, egasini kirgizmay qöya olardi. Endi parol
  qöyilmagunça Launcher faqat öz kompyuteridan (`127.0.0.1`) boşqariladi, boşqalarga nima qiliş kerakligi aytiladi. Proksi yoki tunnel orqali kelgan sörov
  ham begona hisoblanadi. Parol qöyilgaç tarmoqdan kiriş avvalgidek işlaydi.
- **Telefon roboti omborda bor tovarni «yöq» demaydi (O148).** Savdo'da rangi yoki ölçami bor tovar omborda tursa ham, robotga «qolmagan» deb berilardi.
  Endi öçirilmagan hamma rang va ölçamning böş qoldiği jamlanadi. Bunday tovarni avvalgidek sotuvçi tanlab beradi. Test: `TestSavdoPhone_VariantStock`.
- **Telefon roboti mijoz eşitmagan summa böyiça buyurtma yozmaydi (O148).** Hisob keçikib, robot «sotuvçi qayta qönğiroq qiladi» degandan keyin tugasa, u kuçga
  kirib qolar, mijozning şu gapga aytgan «ha» si esa roziligi deb olinardi. Yoziş paytida özgargan narx ham şunday edi. Endi keçikkan natija taklif
  hisoblanmaydi: robot qayta hisoblab, yangi summani aytadi. Test: `TestPhone_LateOffer`.
- **Tasdiq kartoçkasida tölov summasi körinadi (O241).** `changes_data` belgili manzilda maʼlumot sörov qatorida boradi (`/pay?sum=100`), kartoçkada esa faqat
  `GET bank_pay /pay` turardi: foydalanuvçi summani körmay tasdiqlardi, tasdiqdan keyin summa özgarsa ham sörov ketardi. Endi sörov töliq körinadi, özgargan bölsa
  heç narsa yuborilmaydi. Kalitni yölga emas, manzil sozlamasiga yozing. Test: `TestSQLite_AIToolNoExternalBeforeConfirm`.
- **Dastur yonidagi WebView2 papkasi buzuq bölsa ham dastur oçiladi (O235).** Papka çala köçirilgan bölsa, dastur oynasiz abadiy kutib qolardi. Endi 33 soniyadan keyin
  Edge, Chrome yoki oddiy brauzerda oçiladi. Test: `TestOpen_BrokenFolder`.

## 0.73.0 (2027-01-02)

**Özgardi (yangilaşdan oldin qarang)**

- **Sörov tilidagi hisobot manbasiga ruxsati yöq xodimga oçilmaydi (O240).** Hisobotni oçiş huquqining özi yetarli edi: omborga yoki provodkaga ruxsati
  yöq xodim ular böyiça `query:` hisobotini ekranda ham, Excel'da ham, boşqaruv panelida ham körardi. Endi hisobot oladigan har maʼlumotnoma, hujjat va registrga
  `read` huquqi kerak, bölmasa hisobot menyuda ham, API tavsifida ham körinmaydi. Dataset'dan olinadigan hisobotga dataset'ning öz huquqi yetadi.
  **Nima qiliş kerak:** `irmoq check` yoki Konfiguratordagi tekşiruv qaysi rolga qaysi manba yetişmayotganini aytadi, ruxsatni rolga qöşing.
  Testlar: `TestQueryReport_SourceRight`, `TestCheck_ReportWithoutSourceRight`.

**Yangi**

- **Taşqi manzilga «maʼlumotni özgartiradi» belgisi (O241).** Baʼzi tizimlarda oddiy `GET` ham tölov yuboradi yoki holatni özgartiradi, SI yordamçisi esa `GET` ni
  xavfsiz öqiş deb bilib, tasdiq söramasdan yuborardi. Endi `app.yaml` dagi `http_endpoints` ga `changes_data: true` yoziladi: bunday manzilga har qanday sörov faqat
  siz tasdiqlagandan keyin ketadi, `mode: read` asbobida esa rad etiladi. Belgi «Taşqi xizmatlar» sahifasida körinadi, `irmoq check` xato çaqiruvni oldindan aytadi.
  Xodim işlovni özi işga tuşirsa, hammasi avvalgidek. Testlar: `TestSQLite_AIToolNoExternalBeforeConfirm`, `TestCheck_AIToolReadExternal`.
- **Telegram: ommaviy xabarni har tilda yoziş (O228).** «Рассылки» sahifasida botning har oçiq tili uçun alohida matn maydoni bor, har mijozga öz tilidagisi
  boradi. Til maydoni böş qolsa, şu tildagi mijozlar asosiy tildagi matnni oladi. Bitta tilli botda hammasi avvalgidek. API: `POST /api/v1/telegram/broadcasts` da
  `text` oddiy matn yoki `{"uz-Cyrl": "...", "ru": "..."}`; 4000 belgidan uzun matn endi serverda ham rad etiladi. Testlar: `TestSQLite_TelegramLanguages`,
  `TestUI_BroadcastLanguages`.

**Tuzatildi**

- **Oynali dastur oçilişda yiqilmaydi (O235).** Foydalanuvçi oynani u yuklanib bölguniça yopsa yoki WebView2 işga tuşmasa, dastur xabarsiz yiqilardi
  (0xc0000005). Endi erta yopilgan oyna oddiy yopilgan hisoblanadi. WebView2 işga tuşmasa, dastur yana ikki marta urinadi, keyin Edge yoki Chrome ilova
  oynasida, u ham bölmasa oddiy brauzerda oçiladi. WebView2 umuman javob bermasa (masalan maʼlumot papkasi band), böş oyna bilan abadiy kutilmaydi: 30
  soniyadan keyin ham brauzerga ötiladi. Maʼlumotlar bazasiga bu xato taʼsir qilmagan. Oyna kutubxonasi topa olmaydigan yoki juda eski
  WebView2 endi örnatilmagan hisoblanadi: ilgari dastur oynasiz osilib qolardi. Testlar: `TestOpen_ClosedEarly`, `TestOpen_NotStarted`, `TestOpen_Stuck`,
  `TestUsableEngine`.
- **Hisobot otborida maydonlar tör joyga siqilib qolmaydi (O242).** Yonida şart tanlovi (teng, oraliqda, röyxatda...) bor maydonlar keng ekranda ham keragidan
  tor ustunga tuşar, telefonda esa qiymat uçun 18-49 piksel joy qolar edi: yozilgan qiymat körinmasdi. Endi ustunlar soni har maydonning öz kengligidan
  hisoblanadi, tor ekranda şart va qiymat ikki qatorga tuşadi. Testlar: `TestUI_ConditionColumns`, `TestUI_NarrowColumns`.

## 0.72.2 (2027-01-02)

**Tuzatildi**

- **Boşqa bölimga ötgan hujjatning maʼlumoti eski bölim xodimiga çiqib qolmaydi (O233).** Ruxsat tekşirilib, javob tayyorlanayotgan lahzada hujjat boşqa
  doiraga ötsa, kelişuv izohlari va taşqi tizim natijasi baribir berilardi. «Hozir falonçi tahrirlamoqda» xabari esa formani oldinroq oçgan odamga
  hujjat ötgandan keyin ham kelaverardi. Endi brauzer olib kelgan taşqi natija ham bunday hujjatga yozilmaydi. Baza ruxsatni öqişda xato bersa, sörov endi bajarilmaydi. Testlar: `TestRowMoved_*`.
- **API tavsifi va bosh sahifa faqat haqiqatan oçiladigan narsani körsatadi (O234).** Ruxsati yöq xodimga OpenAPI'da sörov yuboriş amali, sörov tilidagi hisobot
  va HTTP servis körinardi, çaqirsa rad javobi kelardi. Endi ular tavsifda ham, menyuda ham yöq. Yaşirin maydon nomi forma tuzilişi, röyxat ustunlari va
  tartibida, öqib bölmaydigan maʼlumotnoma nomi esa havola izohida qolmaydi. Öqiş va yoziş huquqi boşqa-boşqa rollardan kelsa, yoziş sxemasi alohida
  (`Catalog_X.input`). `visible_when` va şunga öxşaş şartda yaşirin maydon nomi va çegarasi örniga tayyor natija beriladi.
  Test: `TestSQLite_Discovery`.
- **Identifikator qanday yozilmasin, bitta yozuvni bildiradi (O236).** Taşqi dastur id ni katta harf bilan, defissiz yoki qavsda yuborsa, SQLite bazasida obyekt
  topilmasdi yoki havola rad etilardi. Almaşuv xabarida kelgan şunday obyekt röyxatda körinib, oçilmasdi. PostgreSQL'da esa yozuv topilar, lekin unga qöşilgan
  fayl hujjatning röyxatida körinmasdi. Endi id va havola dasturga kirgan joyda yagona yozuvga keltiriladi: marşrut, sörov tanasi, filtr, rasm, skript,
  foydalanuvçi belgisi va almaşuv xabari. Notöğri yozilgan id esa boşqa yozuvga aylanmaydi, xato bölib qoladi. Testlar: `TestUUIDForms*`, `TestCanonicalUUID`.
- **Provodkaga faqat öz kontragenti böyiça ruxsati bor xodim uni har doim köradi (O237).** Foydalanuvçi belgisida identifikator katta harf bilan yozilgan bölsa, xodim
  birorta provodkani körmasdi. Hisoblar tarjimasida yöq registr va ruxsat etilmagan registr endi bir xil javob beradi: ilgari javobga qarab registr nomini
  bilib olsa bölardi. Testlar: `Test*_MappingLedgerRights`, `TestSubcontoUUIDForm`.
- **Dastur fayliga va konfiguratsiya versiyasiga havola (symlink) orqali begona fayl tuşib qolmaydi (O238).** Sxema papkasidagi oddiy nomli havola parollar fayliga
  yoki papkadan taşqariga olib borsa, mazmuni `.exe` içiga kirib ketardi. Endi `irmoq pack` bunday havolani aniq xato bilan rad etadi, Konfigurator tarixi esa uni
  olmaydi. Papkaning öz fayliga olib boradigan havola avvalgidek işlaydi. Testlar: `TestPack_Links`, `TestHistoryFiles_Links` (Linux'da),
  `TestPack_LinkedFolderUnderOverlay`.
- **Ikki baza bir xil guruhlar aylanasini bir paytda tuzatsa, uçraşgan tahrirlar röyxatida bitta yozuv qoladi (O239).** Ikkala baza xabarini oldindan tuzib
  qöygan va guruh bittasida ikki marta tahrirlangan yoki xabar sahifalarga bölingan bölsa, bitta voqea ikki marta körinardi. Test: `TestExchangeCycle_BothRepair`.

## 0.72.1 (2027-01-02)

**Tuzatildi**

- **Hujjat faylini özgartiriş qoidasi yozilayotgan paytda ham tekşiriladi (O224).** Fayl qöşilayotgan yoki öçirilayotgan lahzada davr yopilsa, hujjat boşqa
  serverda ötkazilsa yoki boşqa bölimga ötsa, amal endi rad etiladi: ilgari qoida faqat boşida tekşirilardi. Faylni kim va qaçon özgartirgani ham şu
  amal bilan birga yoziladi, yozilmasa fayl ham özgarmaydi. Töxtagan qayta ötkaziş navbatidagi hujjatning fayli öçirilmaydi. Belgilangan obyekt butunlay
  öçganda fayllari ham şu tranzaksiyada öçadi. Testlar: `TestAttachments_*`.
- **Guruhlar bir-birining içiga tuşib, daraxtdan yöqolib qolmaydi (O225).** Ikki xodim bir vaqtda A guruhini B içiga va B guruhini A içiga köçirsa,
  ikkalasi ham qabul qilinar, guruhlar esa içidagi hamma element bilan birga röyxatdan yöqolardi. Xuddi şu narsa bitta `UPDATE` sörovida, `before_write`
  skripti `parent` qöyganda, işlov skriptida va sahifalarga bölingan almaşuvning oxirgi sahifasi böş kelganda ham bölardi. Endi guruh köçirilgaç daraxt
  yozuvning özida tekşiriladi. `UPDATE` da qatorlar birga qaraladi: ikki guruhni bitta sörovda orin almaştirsa böladi. 1C bilan sinxronlaşda xatosi
  tufayli ötkazib yuborilgan guruh aylana bersa, köçirilayotgani yuqori darajaga qöyiladi va hisobotda aytiladi. Testlar: `TestHierarchy_*`,
  `TestExchange_GroupCycleLastPageEmpty`, `TestExchange_GroupMoveWaits`.
- **Hisobot davri oxirgi kunni töliq oladi va ortiqça kun qöşmaydi (O226).** Registr manbali hisobot va aylanma hisoboti oxirgi kunning 23:59:59 dan keyingi
  kasr soniyasidagi harakatni taşlab ketardi, dashbord esa PostgreSQL'da keyingi kunning yarim tundagi harakatini ham qöşardi. «Bugun», «Şu oy» tugmalari
  yozgi vaqtga yarim tunda ötadigan mamlakatlarda bir kun ortiq olardi. Davri `DateFrom`/`DateTo`, `Begin`/`End` deb nomlangan hisobotdan jurnalga
  ötilganda tanlangan davr endi birga ötadi. Teskari davr (boşi oxiridan keyin) fonda eksportda ham rad etiladi: avval böş Excel fayl tuzilardi.
  `korxona` va `hosting` dagi uçta hisobotda oxirgi kun soat 00:00 da uzilib qolardi: parametrlari endi `PeriodStart` va `PeriodEnd`.
  Testlar: `TestReport_RangeLastSecond`, `TestConfigs_ReportPeriodNames`, `TestUI_ReportDrillPeriodAlias`, `TestUI_ReportPresetWithoutMidnight`,
  `TestUI_ReportExportReversedPeriod`.
- **Telegram boti xabarni yuborilayotgan paytdagi tilda yozadi (O227).** Ertaga rejalaştirilgan ommaviy xabarning tili rejaga qöyilgan paytda tanlanardi: mijoz
  tilni almaştirsa yoki administrator uni yopsa, xabar baribir eski tilda ketardi. Endi til har bir yuborişda, qayta urinişda ham, yangidan tanlanadi.
  Şu bilan birga: «Tekşiriş» tugmasi Telegram javobini kutayotgan payt boşqa administrator tilni yopsa, u qayta oçilib qolmaydi; baza bir lahza band
  bölsa, mijozning til tanlovi yöqolmaydi; tili yopilgan mijoz yangisini tanlasa, suhbat boşidan boşlanmaydi; sozlamadan `languages` olib taşlansa,
  platforma qöygan `/til` buyruği menyudan ham olinadi. Testlar: `TestTelegram_*`.
- **Dasturçi uçun mayda tuzatişlar (O229).** `dataset` körsatkiçlarini `<<` bilan umumiy töplamdan qöşsa böladi: avval `measures` içidagi `<<` xato deb rad
  etilardi. Konfiguratsiya qaysi versiyadagi platformani talab qilişi aniqroq topiladi: `message["lang"]`, `{text: {ru: "..."}}` köp tilli xabar va kaliti
  langar bilan yozilgan YAML ham hisobga olinadi, skriptning öz `message` özgaruvçisi esa adaştirmaydi. Skriptda `decimal` nomli parametr bölsa ham
  tenglik töğri solişturiladi. Testlar: `TestDatasetMeasures_Merge`, `TestLoad_NeededPlatform_*`, `TestScript_DecimalNameShadowed`.
- **Kiriş urinişlarini sanaydigan jadval çeksiz ösmaydi (O230).** Minglab manzildan kelgan soxta urinişlar xotirani töldira olardi, eskirgan yozuvlar esa
  tozalanmay qolardi. Endi jadvalda köpi bilan 4096 yozuv turadi: joy kerak bölsa bloklanmagan eng eskisi çiqariladi, yangi odamning kirişi
  yopilmaydi. Hisob öçirilib, şu login bilan yangisi oçilsa, eskisining bloki unga ötmaydi. Brauzer uzib yuborgan sörov parol tekşirtirmaydi. Dastur
  va Launcher uçun bir xil. Testlar: `TestLoginLimiter_Bounded`, `TestLauncherLoginLimiter_Bounded`, `TestSQLite_NewAccountNotBlocked`.
- **Yarim kelgan sörov jimgina bajarilmaydi (O231).** JSON qiymatidan keyin ortiqça maʼlumot bölsa - 400, tana çegaradan oşsa - 413. Ilgari server
  boşidagi bölagini bajarib, davomini taşlab ketardi: diagramma prevyusi 256 KB dan keyingisini kesardi, konfiguratsiya versiyasi uzun yoki buzuq izoh bilan
  izohsiz saqlanardi. Test: `TestSQLite_BodyEnd`.
- **Biriktirilgan fayllar röyxati boşqa oynada ham yangilanadi (O232).** Fayl qöşilsa yoki öçirilsa, şu yozuv oçiq turgan boşqa oynalar röyxatni özi qayta
  öqiydi. Ilgari u yerda eski röyxat turardi. Testlar: `TestSQLite_FileEvents`, `TestUI_PostedAttachmentsKept`.

## 0.72.0 (2027-01-02)

**Yangi**

- **SI xizmati bir lahza band bölsa, dastur özi qayta urinadi (O214).** Gemini yoki OpenAI-mos xizmat «bandman» desa yoki aloqa uzilsa, chat, Telegram boti
  va skriptdagi SI darhol «keyinroq urinib köring» derdi. Endi sörov 1-2 soniyadan keyin özi takrorlanadi (köpi bilan ikki marta). Kalit xato, pul
  yoki kunlik limit tugagan bölsa kutilmaydi, sababi darhol aytiladi. Claude'da bu avval ham bor edi.

**Tuzatildi**

- **Nusxadan qölda tiklangan baza almaşuvda özgariş yöqotmaydi (O213).** Baza fayli `-restore` siz almaştirilsa, yangi özgarişlar eski raqamlarni qayta
  olardi. Aloqa uzilsa, fayl bilan almaşilsa yoki ikkinçi server şu payt fayl tuzsa, narigi baza «bu raqamni olganman» der va özgariş heç kimga
  yetmay navbatdan öçardi; markazning tahriri filialniki bilan uçraşuv yozuvisiz almaşib ham ketardi. Endi narigi baza raqamni qaysi xabardan
  olganini ham aytadi. Almaşuvdagi hamma bazani yangilang: eski versiyali baza bilan avvalgi himoya işlaydi.
- **Tugun qayta oçilib, baza darhol nusxadan tiklansa, narigi sog'lom baza tiklangan hisoblanmaydi (O223).** U hamma narsani qaytadan olardi.
- **Almaşuvda jurnal javob bermay qolsa, keyingi sinxronlaş besh daqiqa kutmaydi (O215).** Yuboriş yiqilgandan keyin jurnal jim qolsa, «xabar yölda»
  belgisi olinmay qolardi. Ikki serverda esa birinçisining muvaffaqiyatli yakuni ikkinçisining «yuborilmadi» ogohlantirişini öçirib yuborardi.
  Hamma özgariş yetib borgan bölsa, keçikkan ogohlantiriş keyingi almaşuvgaça turib qolmaydi (O223).
- **Almaşuv tugunini ikki server bir vaqtda qöşsa, yuborilganlar tarixi öçmaydi (O220).** Ikkinçi server birinçisining hozirgina oçgan tugunini
  ustidan yozar, narigi bazaning haqiqiy tasdig'i begona körinib, sog'lom baza «nusxadan tiklangan» deb belgilanardi. Endi ikkinçisi faqat sozlamani
  özgartiradi.
- **Konfigurator: ötmagan yozuvni qaytariş boşqa serverning yozuvini bekor qilmaydi (O216).** Bitta bazada ikki server bölib, ikkalasi bir faylga aynan
  bir xil mazmun yozsa va birinçisi yiqilsa, qaytariş ikkinçisining faylini eski holatga tuşirardi.
- **Otladkada skript xatosi asl ustunni körsatadi (O217).** Ilgari 18-ustundagi xato 128 deb çiqar edi: otladka belgilari hisobga olinmasdi. `reject` matnida
  «fayl:qator:ustun» ga öxşaş satr bölsa, u ham endi özgarmaydi.
- **Hisobotda keyingi davrning birinçi lahzasi qöşilib ketmaydi (O209).** Virtual jadvalli hisobot, KPI va diagrammada (`Turnover(&From, &To)`,
  `Balance(&To)`) keyingi kun 00:00 da yozilgan harakat ikki davrda ham körinardi. Endi davr oxiri u yerda ham kirmaydi, xuddi `< &To` şartidagidek.
  Sörov konsoli, skriptdagi `query.run` va `Balance(&Now)` avvalgidek işlaydi.
- **`&PeriodEnd` nomli parametr oynada ham davr oxiri (O222).** Server uni davrga kirmaydigan çegara deb olar, hisobot oynasi esa oddiy sana deb
  yuborardi: tanlangan oxirgi kun hisobotga tuşmay qolardi. `&PeriodStart` bilan birga endi standart qiymati (joriy oy) va töğri sarlavhasi ham bor.
- **Launcher'da birinçi parolni bitta odam qöyadi (O210).** Ikki sörov bir vaqtda kelsa, ikkalasiga ham "qöyildi" deyilar, kirişga esa oxirgi yozilgani
  yarar edi. Endi birinçisi yutadi, qolganiga "allaqachon örnatilgan" deyiladi. Baza qöşiş va tahrirlaş sörovi 1 MB dan katta bölsa rad etiladi:
  ilgari çegarasiz tana xotiraga töliq öqilardi.
- **Nomida katta harf bor resurs provodka tarjimasida yöqolmaydi (O211).** Masalan `taxAmount`: boşqa hisoblar rejasiga tarjimada summa `<nil>` çiqar,
  jamlaş va yoziş esa xato berib töxtardi. Hisob-kitob registrini qayta hisoblaş, importda nom böyiça qidiriş, çiqim işorasi va korzinkadagi
  doiraviy havola ham endi nomni harfidan qatʼi nazar topadi.
- **Nomida katta harf bor resurs hisobotda böş çiqmaydi (O212).** Manbasi registr bölgan guruhlanmagan hisobotda `grossWeight` kabi ustun böş, jamisi
  esa 0 çiqardi. Son böyiça filtr qöyilsa guruhlangan hisobot ham böş qolardi.
- **Dastur nomi faqat bitta tilda yozilgan bölsa ham oyna oçiladi (O207).** `app.yaml` da nom foydalanuvçi tilida ham, inglizça ham bölmasa, sahifa
  «Yuklanmoqda» da xatosiz qotib qolardi. Endi bor tildagi nom körinadi.
- **Windows xizmatiga ötganda telefon roboti paroli qayta kiritilmaydi (O208).** `service install` sirlar kalitini xizmatga ham beradi, `service uninstall`
  qaytaradi. Ilgari xizmat SIP paroli va SI kalitini oça olmas, robot qönğiroqlarga javob bermay qolardi.
- **Xizmat kaliti fayli qayta örnatilganda ham boşqa hisoblardan yopiladi (O221).** Papka nusxadan qaytganda fayl hammaga oçiq ruxsat bilan qolişi
  mumkin, `service install` esa kalit borligini körib, ruxsatga tegmasdi. Endi fayl baribir yopiladi, yopilmasa örnatiş xato beradi.
- **Köp tilli `reject` xato joyini buzmaydi (O223).** Xabar qisqa bölib, xato satrining boşqa joyiga ham tuşib qolsa (masalan `main`), tarjima skript
  nomini ham almaştirib yuborardi.
- **`service uninstall` oçilmaydigan kalitni öçirib yubormaydi (O223).** Papka boşqa kompyuterdan köçirilgan bölsa, xizmat kaliti faylida u yerda
  kerak bölgan qator qolgan bölişi mumkin. Endi bunday fayl joyida qoladi va bu ekranda aytiladi.
- **Launcher ikki nusxada oçiq bölsa ham birinçi parol bitta (O223).** Har nusxaning navbati öziniki edi, ikkala sörovga ham "qöyildi" deyilişi
  mumkin edi. Endi bor parol fayli ustidan yozilmaydi.
- **Konfigurator: qaytariş faqat öz yozuvini qaytaradi (O223).** Baza javob bermay qolgan payt boşqa server aynan şu mazmunni saqlagan bölsa yoki
  qaytariş boşlangandan keyin yozib ulgursa, uning fayli eski holatga tuşib qolardi.
- **Oçilmay qolgan şifrlaş kaliti özi yangilanadi (O208).** Administrator Windows parolini almaştirsa, kalit fayli oçilmasdi va parolni qayta kiritiş ham yordam
  bermasdi: `secret.key` faylini qölda öçiriş kerak edi. Endi qayta kiritişning özi yetarli.
- Oynada sabab töğri yoziladi: sirlar boşqa kompyuterda yoki boşqa Windows hisobida şifrlangan, yoki kalitning özi oçilmagan.
- Xizmatning `<nom>-service.key` va `<nom>-service.dsn` fayllari (PostgreSQL paroli) konfiguratsiya papkasida turib qolsa ham dastur içiga va konfiguratsiya
  versiyalariga kirmaydi.

## 0.71.0 (2027-01-02)

**Yangi**

- **Telefon roboti (O148).** Mijoz qönğiroq qiladi, ovozli SI özbekça yoki rusça gaplaşadi, narx va qoldiqni bazadan aytadi, mijoz summani eşitib rozi
  bölsa buyurtma **qoralamasini** yozadi. Konfiguratsiyada `phone_lines:` bilan eʼlon qilinadi, robotning gapi va qoidalari Tengo'da (`call`), yöriqnoma
  `docs/phone.md` da. Alohida dastur, port oçiş yoki kutubxona kerak emas; eʼlon qilinmasa heç narsa özgarmaydi.
- **«Настройки -> Телефонный робот»**: operator va SI maʼlumoti, kunlik çeklovlar (daqiqa, bitta raqam, yaşirin raqamlar, summa), operator raqamisiz
  **mikrofon bilan sinaş**. **«Журнал звонков»** da suhbat matni, yozilgan buyurtma, vaqti va sarfi; körişga alohida `phone_calls` huquqi.
- SIP paroli va SI kaliti bazada şifrlangan, şifr kaliti bazadan taşqarida: baza nusxasi ular bilan birga ketmaydi.
- **Savdo:** tayyor robot - tovar qidiradi, butun buyurtma narxini hisoblaydi, mijoz buyurtmasi qoralamasini yozadi (`docs/savdo_telefon_roboti.md`).
- Haqiqiy telefon operatorida hali sinalmagan: birinçi kunlari operatorda sotuvçiga yönaltirişni yoqib qöying.

**Tuzatildi**

- **Ötkaziş bilan birga yoziladigan belgi va tarix yöqolmaydi (O150).** Orqa sanali hujjat ketma-ketlikni buzgani va kim nima qilgani (obyekt tarixi)
  hujjatning öz tranzaksiyasida yoziladi. Ilgari bular ötkazişdan keyin alohida yozilardi: aloqa şu payt uzilsa, belgi qöyilmay qolib, oyni yopiş
  tekşiruvi buzilgan tartibni körmasdi.
- **Yozilgani savolsiz yöqolmaydi (O151).** Ötkazilgan hujjatda miqdor özgartirilib, saqlamasdan «Отменить проведение», «Пометить на удаление» yoki
  «Ввести на основании» bosilsa, dastur avval söraydi. Ilgari forma bazadagi holatiga jimgina qaytardi.
- **Kassa savati yöqolmaydi (O151).** Kassir boşqa sahifaga ötib qaytsa yoki sahifani yangilasa, savat va tanlangan kassa joyida turadi; oyna
  yopilayotganda dastur söraydi. Tölov paytida aloqa uzilsa, qayta uriniş ikkinçi çek yaratmaydi. Konstantalar sahifasi ham saqlanmagan qiymatni
  savolsiz öçirmaydi.
- **Uzilgan birinçi sörov fayl, tarix va takroriy sörovni buzmaydi (O152).** Yangi bazada birinçi fayl yoki Idempotency-Key li sörov öşa payt uzilsa,
  şu imkoniyat dastur qayta oçilguniça xato berardi. Bitta PostgreSQL bazaga ulangan ikki server jadvalni bir vaqtda yaratsa ham xato bölardi.
- **Konfigurator: maydon majburiyligi jadvalda belgilanadi (O153).** Yangi maydon doim majburiy bölib yozilardi, şuning uçun 1C bilan sinxronlanadigan
  maʼlumotnomaga (mahsulot, ombor, kontragent) Konfiguratordan maydon qöşib bölmasdi. Endi har qatorda «Majburiy» belgisi bor va u yangi maydonda
  öçiq. 1C'ga moslanmagan bayroqça (bool) maydon ham qöşiladi: 1C'dan kelgan yangi elementda u `false`.
- **Konfigurator foydalanuvçi tilida gapiradi (O156).** Saqlaş, ▶ va xato xabarlari interfeys tilidan qatʼi nazar özbekça texnik matnda edi. Endi ular
  4 tilda: server kod va qiymatlarni beradi (`notes`, xatoda `info.notes`), baza özgarişlari ham şunday. Sxema xatosining javob kodi -
  `schema_invalid` (avval `invalid_request`). Maydonlar jadvalida ustun sarlavhalari, «Nomi» ustuni va turlarning oddiy nomlari bor, yangi maydonning
  identifikatori nomidan özi tuziladi («Цвет товара» - `tsvet_tovara`).
- Hisobotlar va boş sahifa körsatkiçlari tezroq: SQLite bazasida pul va miqdor yiğindisi bir neça marta tez hisoblanadi, qoldiq va aylanma
  jadvallarida faqat sörovga kerakli ustunlar hisoblanadi. Natija özgarmaydi (O159).
- SQLite bazasi sekinroq kattalaşadi: özgarişlar tarixidagi nusxalar siqib yoziladi. Tarix töliq qoladi, eski yozuvlar avvalgidek öqiladi. Baza
  birinçi oçilişda 5-formatga ötadi (oldin özi nusxa oladi), şundan keyin uni oldingi versiyadagi dastur oçmaydi (O160).
- **Windows xizmati öz hisobida işlaydi (O161).** `service install` xizmatni LocalSystem örniga `NT SERVICE\<nom>` hisobida örnatadi: u faqat dastur,
  baza va sxema papkalariga yozadi. Ilgari `.exe` ni almaştira olgan har kim tizim huquqini olardi. Foydalanuvçilar fayli (`<baza>.auth.json`) endi
  faqat xizmat va administratorlarga oçiq. Dastur disk ildizida yoki iş stolida tursa, uni alohida papkaga köçiring. Boşqa papkaga yoziladigan zaxira
  uçun ruxsatni qölda bering. Örnatilgan xizmatlar özgarmaydi, eski tartib - `-account system`.
- **PostgreSQL paroli buyruq satrida körinmaydi (O162).** Uni şu kompyuterdagi har kim jarayonlar röyxatida körardi. Launcher va zaxira (`pg_dump`)
  endi parolni muhit özgaruvçisida beradi, `service install` esa ulaniş satrini faqat xizmat va administratorlarga oçiq `<nom>-service.dsn` fayliga
  yozadi. Qölda işga tuşirganda `-db @fayl` yoki `-db env:NOM` yozsa böladi. Örnatilgan xizmatda parolni yaşiriş uçun uni öçirib, qayta örnating.
- **Proksi yoki tunnel ortida bitta odam hammani taşqarida qoldira olmaydi (O163).** Cloudflare Tunnel, ngrok yoki nginx orqali oçilgan bazada hamma
  bitta manzildan kelardi va 5 ta xato parol butun ofisni bir daqiqaga bloklardi. Endi urinişlar har hisob uçun alohida sanaladi. `-trusted-proxy
  127.0.0.1` yozilsa, çeklov har mijozning öz manzili böyiça işlaydi - internetga oçilgan baza uçun şu tavsiya etiladi.
- **Boşqa odamning xato matni oçilmaydi (O164).** Xato kodini (`E-3F7A2C`) bilgan yoki taxmin qilgan har qanday foydalanuvçi «Xato haqida xabar beriş»
  orqali boşqa xodimning xato matnini öqiy olardi. Endi uni faqat xatoni olgan foydalanuvçi va administrator köradi.
- **Havola orqali begona hisobga kiritib qöyiş yopildi (O165).** `#oidc_token=...` li havolani oçgan odam sezdirmay boşqa hisobga ötib qolardi, SSO
  sozlanmagan bölsa ham. Endi SSO kirişi faqat uni boşlagan brauzerda tugaydi, token manzilda körinmaydi. `oidc.json` ni özgartiriş kerak emas.
- **Dastur sahifasi boşqa sayt içiga joylaştirilmaydi (O166).** Begona sayt dasturni körinmaydigan oynada oçib, kirgan foydalanuvçiga bilmagan
  tugmasini bostira olardi. Konfiguratordagi jonli köriniş avvalgidek işlaydi.
- **Faqat öqiydigan foydalanuvçi bazaga rasm yuklay olmaydi (O167).** Rasm maydoni bor obyektni yoziş huquqi kerak. Ilgari bunday hisob bazani
  çeklovsiz kattalaştira olardi.
- **Işlatilmagan rasmlarni öçiriş.** «Belgilanganlarni öçiriş» sahifasida administrator heç bir yozuvda va saqlangan versiyada turmagan, bir kundan
  oldin yuklangan rasmlar sonini va hajmini körib, öçira oladi. Dastur ularni özi öçirmaydi.
- **Skript xabari foydalanuvçi tilida (O168).** `reject`, `user_message` va `ask` matn örniga `{ru: "...", "uz-Cyrl": "...", en: "..."}` jadvalini ham
  oladi: har kim xabarni interfeys tilida köradi. Oddiy matnli eski konfiguratsiyalar avvalgidek işlaydi. `irmoq check` bitta tilda qolgan xabarlarni
  aytadi.
- **Savdo 2.1.4: hamma xabar 4 tilda.** Hujjat rad etilganda va formada çiqadigan 75 ta xabar, kassa paketi (1.3.0) xabarlari ham foydalanuvçi tilida:
  rusça, özbekça (kirill, lotin) va inglizça. Kassada qoldiq yetmasa tovar nomi ham aytiladi. Xabardagi bölim, hujjat va tugma nomlari ekrandagidek.
  `irmoq test` da `lang("uz-Latn")` xabar tilini tanlaydi. Bular IRMOQ 0.71 ni talab qiladi: relizda Savdo va kassa `min_platform` i 0.71 ga
  köpariladi, buni test eslatadi
- **Sahifa tarmoqda tezroq oçiladi (O169).** Interfeys fayllari siqilgan holda keladi: Savdo'ning birinçi oçilişida 1,17 MB örniga 333 KB. Keyingi
  oçilişlarda özgarmagan fayl qayta yuklanmaydi. Wi-Fi va uzoq serverda seziladi
- **Telegram bot bir xabarni ikki marta işlamaydi (O170).** Baza bir lahza javob bermasa yoki dastur öşa payt yopilsa, mijozning oxirgi xabari
  (masalan buyurtmasi) qayta işlaniş mumkin edi. Endi bot saqlanguniça kutadi va sababini jurnalga yozadi. Bir martalik boğlaş kodi öçmasa, chat
  boğlanmaydi va mijozga qayta uriniş aytiladi
- **Xaridor yoki tovar böyiça ajratilgan röyxat katta bazada tez (O171).** Hujjatning `indexes:` bölimi endi sanani (`[customer, date]`) va jadval
  qismi maydonini (`[rows.item]`) ham qabul qiladi. Savdo'da sotuv, buyurtma, qaytariş, kirim va tölovlar kontragent böyiça indekslangan: 57 000
  sotuvda xaridor böyiça röyxat 18,5 ms örniga 2,1 ms, sanagiçlari 45 ms örniga 1,1 ms.
- **Katta SQLite bazasida hujjatlar röyxati darhol oçiladi (O172).** Röyxatning birinçi sahifasi uçun baza hamma hujjatni öqib saralardi: 57 000
  sotuvda 128 ms. Endi sana indeksi işlaydi - 2 ms.
- Hujjatlar röyxati tepasidagi sanagiçlar bitta sörovda hisoblanadi: 57 000 sotuvda 44 ms örniga 18 ms (O173).
- **Skript xabarlari tugmalarni yopmaydi (O174).** Ogohlantiriş ekran burçagida qalqib, amallar paneli va summa ustunini tösardi, bir xil gap ikki
  marta çiqardi va boşqa hujjatga ötilganda ham turardi. Endi xabar sahifa pastida öz joyida turadi, takrorlanmaydi va hujjatdan çiqilganda
  yopiladi.
- **Yangi bazada boş sahifa birinçi qadamlarni körsatadi (O175).** Savdo'da: soliq rejimi, ombor, tovarlar, boşlanğiç qoldiq va parolli foydalanuvçi.
  Bajarilgan qadam belgilanadi, hammasi bajarilgaç röyxat yöqoladi; u faqat administratorga körinadi va yaşirsa böladi. Oldin soliq rejimisiz kirim va
  sotuv ötkazilmasligi faqat xato çiqqanda bilinardi. Öz konfiguratsiyangizda - dashbordda `view: setup`.
- **Hujjatlar röyxatida summa kiçik ekranda ham körinadi (O176).** Sahifadagi hamma qatorda böş ixtiyoriy ustunlar (Savdo'da şartnoma, buyurtma) endi
  joy olmaydi, hujjat summasi esa ular oldida turadi. Ilgari 1366 pikselli ekranda summani köriş uçun jadvalni yonga suriş kerak edi. Ustunlarni
  özingiz sozlagan bölsangiz, hammasi siz tanlagandek qoladi; "Röyxat sozlamasi" oynasida böş ustun yonida şunday deb yoziladi.
- **Qorong'i mavzuda bosma şakl öqiladi (O177).** Jadval sarlavhasi va jami qatori qora fonda qora edi, hisobot esa qog'ozga oq matn bilan çiqardi.
  Endi bosma varaq ham, çop etiladigan har sahifa ham yorug' ranglarda; Windows qorong'i rejimda bölsa ham.
- **Kassir ekrani menyuda (O178).** "Kassa (çakana)" bölimida birinçi band - "Kassir ekrani". Oldin unga faqat çeklar röyxatidagi tugmadan ötilardi,
  "+ Çek" esa oddiy hujjat formasini oçardi. `pos:` li hujjat turgan har bölimda şunday, çek yaratiş huquqi yöq foydalanuvçiga körinmaydi.
- **Savdo'da bir xil artikulli ikkinçi tovar qabul qilinmaydi (O181).** Dökon API tovarni artikul böyiça topadi: ikkita bölsa boşqasi sotilib ketişi
  mumkin edi. Bazada takror artikul bölsa dastur işlayveradi, administratorga qaysilari takrorlangani körsatiladi, tuzatib qayta işga tuşirilgaç
  noyoblik yoqiladi. 1C'dan sinxronlaşda takror artikulli tovar ötkazib yuboriladi va hisobotda sababi yoziladi.
- **"1904 sana tizimi" belgilangan Excel faylida sanalar töğri öqiladi (O182).** Bunday fayl odatda eski Mac Excel'da saqlanadi; import undagi
  sanalarni 4 yil va 1 kun oldinga yozardi.
- **Import `1.2E-2` körinişidagi sonni qabul qiladi (O183).** Excel juda kiçik va juda katta sonni faylda şunday saqlaydi, import esa "son emas" der
  edi. Son aniq yoyiladi, yaxlitlanmaydi. Buferdan nusxalangan "1,23E+05" avvalgidek olinmaydi: u ekrandagi yaxlitlangan körinişi, asl son undan
  bilinmaydi.
- **`build-app.cmd -Overlay` naşr qatlamining testlarini ham yuritadi (O184).** Ilgari testlar qatlamsiz yurar, qatlamning öz testlari esa umuman işga
  tuşmasdi: pullik naşr sinovsiz "READY" der edi. 0.58 dan eski platformada ogohlantiriş çiqadi.
- **`new-app.cmd` sarlavhada `\` va `$1` belgilarini töğri yozadi (O185).** Ilgari `-Title "A\new"` app.yaml faylini buzar va yarimta papka qolar
  edi. Endi xato bölsa papka öçiriladi, `-Force` bilan eski konfiguratsiya yangisi tayyor bölgunça turadi.
- **Yuklab olingan platformani yangilaş yöli aytiladi (O186).** `new-app.cmd` va `build-app.cmd` platformani bir marta yuklaydi va keyin özi
  yangilamaydi. Endi buni skript har gal aytadi: eng yangi reliz bilan yiğiş uçun `-Refresh`; `docs/BUILD_APP.md` ga ham yozildi.
- **Telefon va tor oynada hujjat va röyxat darhol körinadi (O179).** Hujjat paneli bitta qatorga yiğiladi (holat, ötkaziş, saqlaş), qolgan amallar va
  tarix «Yana» tugmasida; röyxat otbori telefonda «Otbor» tugmasi ostida. Ilgari birinçi ekranni tugma va otbor egallab, hujjatning özi pastda
  qolardi.
- **Sekin sahifada yuklaniş çizig'i çiqadi (O180).** Bölim bosilganda yangi sahifa 300 ms da tayyor bölmasa, ekran tepasida harakatlanuvçi çiziq
  körinadi. Ilgari eski sahifa qimirlamay turar, odam bosiş ötmadi deb qayta bosardi.
- Majburiy maydon yorlig'ida "*" turadi; saqlaşda böş qolgan majburiy maydonlarning hammasi birdan aytiladi va belgilanadi (ilgari xato bittalab
  çiqardi) (O191)
- Havola maydonidagi "+" oynasi: Tab orqadagi sahifaga çiqib ketmaydi, Escape yozilgan maʼlumotni sörovsiz yöqotmaydi, yopilgaç kursor maydonga
  qaytadi (O192)
- Forma va jadval maydonlarida ekran öqigiç uçun nom bor: ilgari yorliq yonidagi katakda turgani uçun öqilmas edi (O193)
- Kassada "Tozalaş" tugmasidan "(Esc)" olindi: Esc çekni tozalamaydi, faqat qidiruvga ötkazadi (O194)
- Yopiq davrdagi hujjat oçilganda "davr yopilgan" deb aytiladi, ötkazilgani faqat köriladi; ilgari u tahrirlanadigan körinib, rad etiş saqlaşda
  çiqardi. API: hujjat javobida `period_lock` (O195)
- "Из 1С" va "Синхронизировать с 1С" tugmalari 1C ulanişi sozlanmagan bazada körsatilmaydi; bitta manbali hujjatda tugma matni tanlangan tilda (O196)
- Til almaşganda oçiq sahifalar yorliqlari ham yangi tilga ötadi; yangi element yorlig'ida maʼlumotnoma nomi bor; ruscha "у 1 элементов" kabi matnlar
  tuzatildi (O197)
- Maʼlumotnoma va hujjat röyxatida sahifalaş yonida jami sahifa va qator soni, birinçi va oxirgi sahifa tugmalari. API: `GET /catalogs/{nom}/count`
  (O198)
- Telefon va planşetda tugmalar, yorliqni yopiş belgisi va belgilaş kataklarining bosiladigan joyi kamida 40x40 piksel (O199)
- **`http.post` lug'atni JSON qilib yuboradi (O146).** Ilgari `http.post(url, {...})` JSON emas, skript yozuvini yuborardi, `http.call` esa summani
  `{"Value":"500"}` qilib buzardi. Endi ikkalasida lug'at va röyxat - JSON, summa va miqdor - matn; JSON bölmaydigan qiymat xato beradi.
- **Havola maydonidan Tab bir bosişda ötadi (O200).** Mijoz yoki tovar maydonining röyxati oçiq turganda Tab bosilsa, kursor yöqolib, keyingi
  maydonga ötiş uçun yana bir marta bosiş kerak edi.
- **Savdo hisobotlari katta bazada ham oçiladi (O145).** «Tovar qoldiqlari», «Oylar böyiça sotuv», «Xaridorlar böyiça rentabellik» va registrga
  tayangan boşqa guruhlangan hisobotlar 100 000 dan ortiq harakatda «filtr bering» deb rad etilardi. Endi yiğindi bazaning özida hisoblanadi: 122 000
  harakat fayl bazada 0,3 soniya, PostgreSQL'da 0,05 soniya. Natija, filtrlar va qator çeklovi avvalgidek.
- **Avtomatik zaxira butun nusxalarni saqlab qoladi (O144).** Eski nusxa endi faqat yangisi tekşiruvdan ötgaç öçiriladi: ilgari bir neça kunlik buzuq nusxa
  hamma butunini siqib çiqarardi. Foydalanuvçilar fayli ham nusxa bilan birga olinadi va S3 ga yuklanadi (`irmoq run` va PostgreSQL'da ham):
  usiz tiklangan baza parolsiz oçilardi. Diskda nusxaga, uning tiklaş sinoviga va bazaning işlaşiga joy bölmasa nusxa boşlanmaydi; böş joy
  «Zaxira» sahifasida, xato esa administratorning har sahifasi tepasida körinadi. Tekşiruvdan ötmagan nusxa yonida `<nusxa>.bad` fayli turadi
  (içida sababi): dastur qayta yoqilgandan keyin ham birinçi bölib şular öçiriladi.
- **SI asbobi taşqi tizimga sörovni tasdiqdan oldin yubormaydi (O143).** Yozadigan asbobni tayyorlaş paytidayoq `http.post` ketib qolardi, masalan bankka
  tölov. Endi sörov faqat «Tasdiqlaş» bosilgaç yuboriladi; faqat öqiydigan asbobda `http.get` dan boşqasi rad etiladi, `irmoq check` buni oldindan aytadi.
  Tasdiq oynasida sörov qayerga ketişi körinadi; tasdiqdan keyin skript boşqa manzilga murojaat qilsa, heç narsa yuborilmaydi.
- **Launcher'ni boşqa sayt boşqara olmaydi (O142).** Brauzerda oçilgan begona sahifa Launcher'ga yaşirinça sörov yuborib, baza qöşişi yoki parol qöyişi
  mumkin edi. Endi bunday sörov rad etiladi, PostgreSQL manzilidagi parol esa sahifaga çiqmaydi (`***`, `password=...` körinişida ham).
- **Taşqi tizimga xabar ikki marta ketmaydi (O141).** Javobida notöğri belgi bölsa, PostgreSQL uni saqlay olmas va yetkazilgan xabar qayta yuborilardi.
  Ötkazişi bekor qilingan hujjatning yuborilayotgan xabari ham endi qayta uriniş navbatidan çiqadi.
- **SQLite'dan PostgreSQL'ga köçiriş hamma narsani olib ötadi (O131).** Yuborilmagan xabarlar (taşqi tizim, poçta, Telegram) va baza almaşinuvi jurnali
  köçmasdi: xabarlar yöqolar, filiallarga esa köçirişdan keyingi birinçi özgarişlar yetmasdi, dastur «köçiriş tugadi» derdi. Endi ular ham, takroriy sörov
  kalitlari va telefon qönğiroqlari jurnali ham köçadi, qatorlari soni tekşiriladi. Dastur bilmaydigan xizmat jadvali qolsa, «DIQQAT» deb aytiladi. Yuborilmagan xabar matnida
  PostgreSQL saqlay olmaydigan belgi bölsa köçiriş töxtaydi va qaysi xabar ekanini aytadi.
- Uzilgan köçiriş nişonda heç narsa qoldirmaydi va uni qayta boşlaş mumkin; ilgari sozlamalar va ilova fayllar qolib, qayta uriniş yiqilardi. Nişonda boşqa
  bazaning xizmat jadvallari bölsa, köçiriş boşlanmaydi.
- Ustun yiğindisi juda katta bölsa ham köçiriş tekşiruvi yiqilmaydi.
- **Kiçik fayl serverni töxtatmaydi (O130).** Excel yoki CSV fayl importga tayyorlanganda har qator eng kengi bilan tenglaştirilardi: bir neça KB li fayl
  gigabaytlab xotira olib, serverni hamma uçun öçirişi mumkin edi. Endi jadval 2 mln katakdan (qator x ustun) oşsa fayl rad etiladi va sababi aytiladi;
  qator oxiridagi böş (faqat formatlangan) kataklar hisobga olinmaydi. BI dataset uçun çegara 10 mln katak.
- **Zaxiradan tiklangan baza almaşuvda maʼlumot yöqotmaydi (O128).** Filial yoki markaz eski nusxadan tiklansa, orada almaşilgan hujjatlar unga heç qaçon
  qaytmasdi, yangi hujjatlari esa narigi bazada «eski xabar» deb taşlanardi: ikkala tomonda ham «yuborilmagan: 0», xato yöq, kassa va qoldiq har xil.
  Endi baza buni özi sezadi (`-restore` belgisi yoki narigi bazaning xabaridan), avval töliq xabar oladi, keyin öz yangi hujjatlarini yuboradi. Almaşuv
  sahifasida «baza nusxadan tiklangan» belgisi turadi. HTTP orqali bitta «Sinxronlaş» yetarli; faylda ikki tomonga bittadan ortiqça fayl kerak.
- Ikkala baza ham har xil vaqtdagi nusxadan tiklansa, eskiroq nusxa narigi bazada saqlanib qolgan yangi mazmunni almaştirmaydi; qaysi biri yangiligi
  nomaʼlum bölsa, almaştirilgani uçraşgan tahrirlar röyxatida qoladi.
- Hujjat raqami hisoblagiçi ham tiklanadi: ilgari keyingi hujjat band raqam olib, saqlanmay qolardi. Tiklangandan keyin band raqam bilan yozib
  ulgurilgan hujjatga yangi raqam beriladi (tarixda va almaşuv natijasida, sinxronlaşni qaysi baza boşlasa ham körinadi), şuning uçun tiklagaç avval sinxronlang.
- **Zaxiradan tiklaş eski maʼlumotni qaytarib qöymaydi (O129).** Buzilgan `.db` fayli qölda öçirilgan yoki nomi almaştirilgan, yonidagi `-wal` esa
  qolgan bölsa, SQLite uni tiklangan nusxa ustiga yozardi: dastur «baza tiklandi» derdi, baza esa yomon holatda oçilardi. Endi `-wal`, `-shm` va
  `-journal` har doim `.before-restore-...` nomiga suriladi; surib bölmasa tiklaş xato beradi va joriy baza joyida qoladi.
- Tiklanayotgan nusxaning öz yonida `-wal` bölsa (masalan `.before-restore-...` dan qaytiş), undagi oxirgi yozuvlar ham tiklanadi.
- `-restore` nusxani avval yonidagi vaqtinça papkada tayyorlaydi: disk tölsa joriy bazaga tegilmaydi.
- Ikkala bazada ham yangi platforma bölişi kerak: eskisi bilan tiklangan baza almaşmaydi va buni aytadi.
- **`format("%.*f", -1, decimal(...))` manfiy aniqlikda xato beradi (O62).** Ilgari natija jim nötöğri çiqardi (masalan `2` örniga xatosiz).
- **Skript xatosidagi ustun raqami asl matnga qaytariladi (O158).** `rewriteSafe` himoya qöşganda (`string`, `format`, `copy`,
  `int`, `/`, `%`, `==`, `"matn" + x`) xato xabaridagi ustun surilardi: `v := [string(1), decimal("x")]` da 18 örniga 36 çiqardi.
  Endi qöşilgan joylar röyxati böyiça ustun asl matnga qaytariladi. Modul içidagi xatolar ham tuzatiladi.
- **Özini öz içiga olgan qiymat dasturni yopmaydi (O149).** Skriptda `a.x = a` kabi qiymatni matnga ögirsangiz, nusxalasangiz, JSON'ga yozsangiz yoki
  platforma funksiyasiga bersangiz, qatori bilan xato çiqadi. Ilgari butun dastur yopilar, serverda hamma foydalanuvçi uzilardi. Ota qatoriga
  havolasi bor daraxtni yasaş, öqiş va `find_rows`, `sort_by`, `index_by` ga beriş avvalgidek mumkin. Hali himoyalanmagan
  ikki yozuv: `s + a` (`s` - matnli özgaruvçi) va xarita kaliti `m[a]`.
- **Yangilaş fayli dastur oynasidan yana yuklanadi (O201).** 0.70.0 da «Файлдан ўрнатиш» 413 xatosi bilan tugardi: 16 MB li umumiy çegara dastur
  fayliga ham tuşgan edi. Endi çegara ilgarigidek 512 MB. 0.70.0 ning özida bu tugma işlamaydi, undan çiqiş uçun dastur faylini qölda almaştiring yoki
  `Dastur.exe -update <yangi.exe>` dan foydalaning.
- **Server (`irmoqapi`) jamlanma keyin yoqilgan registr bilan ham oçiladi (O202).** 0.70.0 dagi Savdo konfiguratsiyasini eski bazada işga tuşirganda
  `totals_batches` jadvali yöqligi sababli server töxtardi. Endi jadval özi qöşiladi va harakatlardan töldiriladi; `-totals check` va `-totals rebuild`
  ham işlaydi. Yiğilgan dasturda (`.exe`) bu xato bölmagan.
- **Eski konfiguratsiya versiyasi foydalanuvçilar fayliga tegmaydi (O203).** 0.69 gaça saqlangan versiyada bunday fayl bölsa, u solişturişda körinmaydi va
  versiyaga qaytilganda joriy foydalanuvçilar almaşib qolmaydi.
- **Yopilgan davrdagi hujjat butunlay öçmaydi (O204).** Öçirişga belgilangan qoralama davr yopilgaç ham savatdan fayllari bilan öçib ketardi. Endi u
  sababi bilan qoladi, davr oçilgaç öçadi. Oçiq davrdagi hujjatlar avvalgidek öçadi.
- **Bir-biriga havola qilgan elementlar yangi bazaga ham ötadi (O205).** Manbada guruhlar aylanasi yoki özaro havola (A tovarning analogi B, B niki A)
  bölsa, böş bazaga almaşuv «notöğri havola» xatosi bilan töxtardi. Endi ular yoziladi, guruhlar aylanasi esa 0.70.0 dagidek oçiladi.
- **Telegram boti yopilgan tilda yozmaydi (O206).** Xabarda mijozning tili ham, asosiy til ham bölmasa, yopilgan tildagi matn ketişi mumkin edi. Endi u
  faqat boşqa tildagi matn umuman bölmaganda yuboriladi.
- **Narigi baza özgarişlarni qabul qilmasa, sinxronlaş buni aytadi.** Masalan, narigi baza şu payt özi ham sinxronlab, har safar bizning xabarimizdan
  oldin ulgursa: avval sinxronlaş muvaffaqiyatli körinardi, özgarişlar esa navbatda qolardi. Endi sababi va nima qiliş kerakligi çiqadi (API'da
  `busy.code` = `exchange_undelivered`), narigi bazaning özgarişlari baribir olinadi.
- Yuborilgan xabar qabul qilinmagan, keyin oliş ham yiqilgan bölsa, ikkalasi ham aytiladi (API'da `busy` va `receive_error`).
- Almaşuv jadvalida yuboriş va oliş xatosi alohida, tanlangan tilda körinadi, texnik matn esa «Batafsil» ostida (API'da `send_error` va
  `receive_error`). Aloqa yöqligi va konfiguratsiya versiyasi farqi öz matniga ega (`exchange_unreachable`, `exchange_version`).
  Yuboriş xatosi özgarişlar yetib borgunça turadi: narigi bazaning boşqa xabari uni öçirmaydi.
- **Baza fayli `-restore` siz, qölda eski nusxasi bilan almaştirilgan bölsa ham özgarişlar sinxronlaşda yöqolmaydi.** Uning yangi raqamlari narigi
  baza allaqaçon olgan raqamlar bilan aynan tenglaşib qolsa (masalan, yöqolgan hujjat qaytadan kiritilsa), qabul qilinmagan özgarişlar tasdiqlangan
  deb jurnaldan öçib ketardi. Endi sinxronlaş tiklanganini şundan ham biladi va ikkala bazaning özgarişlarini yetkazadi.
- Konfigurator: bazadagi qatlamga saqlaş ötmasa, xatoda asl sababi yoziladi. Ilgari heç narsa yozilmagan bölsa ham «avvalgi holat tiklanmadi, boşqa
  serverda özgartirilgan» deb qöşilardi.

## 0.70.0 (2027-01-02)

**Yangi**

- **Telegram boti bir neça tilda (O124).** `telegram_bots` da `languages: [uz-Cyrl, ru]` yozilsa, bot `/start` da tilni özi söraydi va mijoz
  tanlovini saqlaydi (telefonini hali yubormagan bölsa ham). Tilni istalgan paytda `/til` buyruği yoki menyudagi tugma almaştiradi. Telegram
  ilovasining tili hisobga olinmaydi.
- **Keraksiz tilni yopiş.** «Система -> Telegram» sahifasida har bot uçun tillar belgilanadi va asosiy til tanlanadi. Bitta til qolsa, bot til
  haqida söramaydi. Yopilgan tilni ilgari tanlagan mijozga asosiy tilda yozadi.
- Bot skriptida `message.lang`, `message.languages` va `message.lang_buttons` bor. `reply`, `telegram.send` va `telegram.broadcast` da matn örniga
  `{"uz-Cyrl": "...", ru: "..."}` berilsa, har mijozga öz tilida ketadi. `languages` yozilmagan botlar avvalgidek işlaydi.

**Tuzatildi**

- **Hisoblar rejasi tarjimasi begona provodkalarni körsatmaydi (O132).** `mappings: run` huquqi yetarli emas: registrni öqiş huquqi ham kerak,
  `row_access` çeklovi esa tarjimada ham işlaydi. Ilgari faqat tarjima huquqi bor foydalanuvçi butun buxgalteriya registrini körardi.
- **Dastur içiga foydalanuvçilar fayli qöşilmaydi (O133).** SQLite bazasi sxema papkasida tursa, `<baza>.auth.json` va `<baza>.oidc.json` (parol
  xeşlari, 2FA kalitlari) yiğilgan `.exe` va konfiguratsiya versiyalariga tuşib qolardi. Ilgari yiğilgan dasturni `irmoq unpack` bilan tekşiring:
  içida şunday fayl bölsa, parollarni va 2FA kalitlarini almaştiring.
- **Nomida katta harf bor yaşirin maydon ham yaşiriladi (O134).** `hidden_fields: [purchasePrice]` yozilsa, qiymat röyxatda, yozuvda va versiyalar
  tarixida kelaverardi.
- **API tavsifi huquq böyiça beriladi.** `openapi.json` va `/api/v1/schema` ruxsat berilmagan obyekt, amal va yaşirin maydon nomini körsatmaydi.
  Administrator uçun heç narsa özgarmadi.
- Katta harf bilan yozilgan id qator çeklovini chetlab ötmaydi: ilgari begona hujjatni kim tahrirlayotgani körinardi.
- Kiriş: bir vaqtda yuborilgan notöğri urinişlar ham 5 tadan oşmaydi (avval 150 ta parallel sörovdan 26 tasi tekşirilardi). Öz parolini almaştiriş va
  ikki bosqiçli kiriş sozlamasi ham 5 ta xatodan keyin bir daqiqaga yopiladi - IP va hisob böyiça.
- Launcher (bazalar röyxati) kirişida ham şunday: bir vaqtda yuborilgan notöğri parollardan faqat 5 tasi tekşiriladi (avval 60 tadan 11 tasi).
- Sörov tanasi 16 MB dan katta bölsa server uni xotiraga olmaydi va 413 (`request_too_large`) qaytaradi; avval çegara faqat ayrim yöllarda edi.
  Almaşuv (256 MB), konfiguratsiya arxivi (32 MB), ilova fayl (20 MB) va jadval importi (64 MB) öz çegarasi bilan qoldi.
- Ötkazilgan hujjatga biriktirilgan faylni öçirib bölmaydi (administrator ham - avval ötkaziş bekor qilinadi), qöşiş oçiq qoldi; davr yopilgan bölsa
  hujjatga fayl qöşilmaydi ham, öçirilmaydi ham. Maʼlumotnoma va hujjat faylini qöşiş va öçiriş endi obyekt tarixida körinadi.
- Bir bazada A guruhi B içiga, boşqasida B guruhi A içiga köçirilsa, almaşuvdan keyin ikkala guruh ham daraxtdan yöqolib qolmaydi: bittasi eng yuqori
  darajaga çiqadi, hamma baza bir xil holatga keladi va uçraşuv almaşuv sahifasida körinadi. Avval hosil bölgan aylana ham keyingi almaşuvda oçiladi.
- Savdo: partiyalar registriga jamlanma yoqildi - sotuv ötkaziş tarix uzaygan sari sekinlaşmaydi. 5 qatorli sotuv, tovarda 10 000 harakat: SQLite'da
  639 ms örniga 27 ms, PostgreSQL'da 170 ms örniga 28 ms; böş bazada farq yöq. Mavjud bazada jamlanma birinçi işga tuşişda özi töladi.
- Davr bilan işlaydigan hisobotlarda (yalpi foyda, pul oqimi, kurs farqlari va boşqalar) davr oxiri endi oddiy kun bölib tanlanadi va u kun töliq
  kiradi: «31.12» tanlansa, 31-dekabr hujjatlari ham körinadi. Ilgari oxirgi kun jimgina tuşib qolardi. Saqlangan sozlamalar özgarmaydi, faqat haqiqiy
  oxirgi kuni bilan körinadi; API'da `&To` avvalgidek keyingi kun boşi.
- Köp ustunli guruh (`form.groups[].columns: 2..4`, hisobot filtri): joy yetmasa ustunlar soni özi kamayadi, oyna kengaysa qaytadi.
  Ilgari uzun nomli maydonlar oddiy 1366 px ekranda ham 53 px ga, 800 px da 18 px ga siqilib, kartadan çiqib ketardi.
  Hisobot otborida şart tanlovi (teng, katta, röyxatda) yonidagi qiymat ham hisobga olinadi: 800 px da unga 47 px qolardi. Yaşirin maydon
  (`visible_when`) ustunlarni kamaytirmaydi, `required_when` yulduzçasi çiqqanda ustunlar qayta hisoblanadi.
- **Özini özi qöşgan langar dasturni yiqitmaydi (O60).** Nusxa (`kind: dataset`) faylida `measures: &a {<<: *a, ...}` kabi yozuv bölsa, platforma
  faylni öqiyotganda xotira tugab butunlay yopilardi. Endi fayl nomi va kaliti bilan oddiy sxema xatosi çiqadi.
- **Kerakli platforma versiyasi `<<` bilan qöşilgan kalitni ham hisobga oladi (O60).** `<<: {view: input}` yozilgan konfiguratsiya uçun eski
  platforma ham yetarli deb hisoblanardi. Ustunlik avvalgidek: oçiq yozilgan qiymat langardagisidan ustun.
- **Skriptda röyxat va lug'at içidagi decimal ham qiymat böyiça tenglaştiriladi (O61).** `[5] == [decimal("5")]` va `{a: 5} == {a: decimal("5")}`
  false berardi, teskari tartibda esa true. Endi ikkala tartib bir xil, içma-iç qiymatlarda ham; `find_rows` ham şu qoida bilan qidiradi.
  `matn[:1] == decimal("5")` kabi kesma ham töğri solişturiladi. Decimal qatnaşmagan tenglik özgarmaydi.
- Skriptda özini öz içiga olgan ikki qiymat (`a.x = a`) `==` bilan solişturilganda dastur butunlay yopilardi, endi soliştiriş tugaydi (O61).

## 0.69.0 (2027-01-02)

**Yangi**

- **Hisobotni saqlamasdan köriş (O120).** Hisobot konstruktorida «Köriş» tugmasi bor: yonida hisobotning özi oçiladi, parametrlarni söraydi
  va jadval, yakun, rang va diagrammani haqiqiy maʼlumot bilan çizadi. Jadvalda birinçi 100 qator turadi, yakunlar va diagramma hamma qatordan.
  Rang yoki diagramma özgarsa natija darrov yangilanadi, sörov matni özgarsa «Körsatiş» bosilganda. Fayl va baza özgarmaydi.
- **Ustunlar röyxatdan tanlanadi (O120).** Sörovli hisobotda rang qoidasi va diagramma ustuni endi qölda yozilmaydi: röyxat sörov matnidan
  olinadi va u özgargan zahoti yangilanadi, parametrlar ham. Sörovdan olib taşlangan ustunga qöyilgan qoida qizil bölib qoladi, özi öçib
  ketmaydi. Sörov xatosi qatori bilan aytiladi va muharrirda belgilanadi. Hali qöllanmagan yangi maydon işlatilsa, avval ▶ bosiş kerakligi aytiladi.
- **Nomlar 4 tilda, ustunlar körinişi va tartibi (O121).** Hisobot konstruktorida «Ustunlar» jadvali: körinsinmi, texnik nom, har tildagi nom va
  ↑↓. Parametrlar uçun ham şunday jadval, hisobot nomi ham tillarda yoziladi. Böş katakda maydonning öz nomi kulrang turadi. Hamma röyxatda
  «Miqdor (quantity)» köriniş. Sörovli hisobotda tarkib va tartib sörovning özida, jadvalda faqat nomlar. YAML'dagi izohlar joyida qoladi.
- **Bosganda oçiliş va köp qatorli diagramma dizaynerda (O123).** «Bosganda oçilsin» bölimida ustun, oçiladigan jurnal yoki hisobot va
  qaysi ustun qaysi tanlovga ötişi röyxatdan tanlanadi; nomi bir xillari özi boğlanadi. Diagrammada 6 tagaça qator, har biriga turi
  (ustun, çiziq, yuza) va öqi (çap, öng), ustma-ust holati va öq yozuvi. «Köriş» da natija darrov çiqadi, qator bosilsa ötilmaydi, nima
  oçilişi yozib körsatiladi. Saqlaganda bu bölimlardagi izoh va yoziliş joyida qoladi.
- **Oraliq jamilar (O126).** Manbali hisobot ikki va undan köp maydon böyiça guruhlansa, har darajada jami çiqadi, guruh bosilsa yiğiladi va
  yoyiladi. Foiz va nisbat har darajada qayta hisoblanadi, qoldiq yiğilmaydi: boşi birinçi davrdan, oxiri sönggisidan olinadi. Ekran, CSV
  va Excel qatorlari bir xil, yiğilgan guruh faylda töliq turadi. Darajalar tartibi «Sozlaş» da ↑↓ bilan almaşadi. Sörovli hisobotdagi
  TOTALS daraxti ham yiğiladi va endi şartli rangni körsatadi.
- **Hisobot otborida şart (O127).** Manbali hisobotda har maydon yonida şart tanlanadi: teng, teng emas, röyxatda, içida bor, katta, kiçik,
  böş, töldirilgan. Pul va miqdor böyiça ham tanlaş mumkin. Maʼlumotnomada guruh yoki hisoblar rejasida guruh hisob tanlansa, içidagilarning
  hammasi olinadi. «Teng emas» da qiymati böş qatorlar ham çiqadi. Şart saqlangan variantda, havolada (`?maydon__ne=qiymat`), CSV va Excel'da
  ham işlaydi. Yaşirin maydonga şart qöyib bölmaydi. Eski variantlar özgarmaydi, sörovli hisobotda şart sörovning özida qoladi.
  Maydon nomi `__ne` kabi tugasa, şart ikki nuqta bilan yoziladi: `?maydon:ne=qiymat`.

**Tuzatildi**

- **Fiskal tasdiqni qölda yozib bölmaydi (O125).** `post_external` natija maydonlari (fiskal belgi, QR) oddiy saqlaşda ham qabul qilinardi: kassir
  belgini özi yozsa, çek provayderga bormasdan ötardi. Endi ularni faqat taşqi çaqiruv yozadi, boşqasiga 403 `external_result`: yaratiş, tahrir,
  ötkazilgan hujjat tahriri, sörov tilidagi `UPDATE` va 1C sinxronlaşining standart qiymatlari. Kassir formasida maydon yopiq. Administrator
  oddiy saqlaşda ham kirita oladi, endi bu tarixda körinadi.
- `transport: server` hujjatida natija nomaʼlum qolganda uni `.../external/finish` ga öylab topilgan javob yuborib yopiş mumkin edi. Endi bu manzil
  faqat `transport: client` uçun.
- Hujjatdan nusxa olinganda fiskal tasdiq nusxaga ötmaydi: ilgari nusxa provayderga bormasdan tasdiqlangan hisoblanardi.
- **Butun sonli resurs çiqimda manfiy.** `Register.X` manbali hisobotda `int` resursning çiqimi musbat turardi va jamida kirimga qöşilardi
  (`decimal` töğri edi). Bunday hisobotlarning jamisi özgaradi.
- **Hisobot özini boşqa tanlov bilan oçadi.** Bosganda öşa hisobotning özi oçiladigan bölsa, sahifa yangilanmasdi.
- **Böş qiymatli qator bosilsa ham tanlov qoladi.** Masalan birligi yöq tovar bosilsa, manbali hisobot hamma tovarni körsatardi. Endi «böş» şarti
  bilan oçiladi.
- **Opsiya yaşirgan maʼlumotlar registri maydoni** (`InformationRegister.X.maydon`) hisobotda ham yaşiriladi.
- **`column_synonyms` va `param_synonyms` maydonning öz nomini öçirmaydi.** Faqat bitta tilda nom berilsa, qolgan tillarda maydon sinonimi
  va platformaning sana nomlari yöqolib, texnik nom chiqardi. Endi berilgan tillar öz nomi ustiga qöyiladi.
- **Hisobot konstruktorida tanlov haqiqiy qiymatni körsatadi.** Tartib, qoida yoki diagramma hisoblanadigan körsatkiçga yoxud harakat turiga
  qöyilgan bölsa, röyxat uning örniga birinçi maydonni körsatardi.
- **Qoldiqning umumiy jamisi töliq.** Aylanma hisobotida boşlanğiç qoldiq faqat eng birinçi davrdan, oxirgisi faqat eng sönggisidan
  olinardi: birinçi davrda yoki oxirgisida harakati bölmagan tovarning qoldiği jamiga kirmasdi («Harakatsiz davrlarni töldiriş» yoqilmaganda).
- Rasm maydoni: ✕ (rasmni olib taşlaş) endi doim "Rasm tanlaş" tugmasining yonida turadi, rasm esa ulardan keyin çiqadi. Ilgari ✕ aynan
  rasm kelgan lahzada paydo bölib, keyingi maydon örniga tuşardi: şu payt uni bosgan odam rasmni bilmay öçirib qöyardi
  (`TestUI_FormTimerRichInputs` şundan ahyon-ahyonda yiqilgan). Telefonda va tor ustunda rasm ham, tugmalar ham ekranga siğadi.

## 0.68.1 (2027-01-01)

**Yangi**

- **`irmoq check` yaşirin maydon skript yoki dataset orqali körinib qolişidan ogohlantiradi (O119).** Rol maydonni yaşirsa (`hidden_fields`), skript
  uni baribir köradi: hisob-kitobga kerak. Endi skript qiymatni xabarga (`reject`, `user_message`, `ask`) qöşsa yoki oçiq maydonga yozsa (`before_write`,
  asosida kiritiş), tekşiruv qatorini va rolni aytadi. Dataset ustuni yaşirin maydondan olingan, dataset esa öşa rolga oçiq bölsa ham. Bu ogohlantiriş:
  skript avvalgidek işlaydi.

**Tuzatildi**

- **Konfigurator: bazadagi qatlamda bir neça fayl birga saqlanadi (O117).** Konfiguratsiya `.exe` içida, mijoz özgarişlari bazada turganda qayta nomlaş,
  hisobot naşri yoki şakl importi örtada uzilsa, fayllarning bir qismi yozilib qolardi. Endi hammasi bitta tranzaksiyada yoziladi.
- Obyekt yordamining hamma tili birga saqlanadi: bittasi yozilmasa, qolgani ham yozilmaydi (papka rejimida ham).
- Özgariş bekor qilinganda avvalgi holat tiklanmasa, xato matni buni aytadi: ilgari bu yaşirin qolardi.
- Bekor qilingan özgariş mijoz nusxasi yetkazuvçining qaysi versiyasidan olinganini endi yöqotmaydi: ilgari keyingi yangilanişda ziddiyat körinmay qolişi mumkin edi.
- **Qator çeklovi: nomida katta harf bor maydon (O116).** `row_access` qoidasi `Region` kabi maydonga qöyilsa, yozuv röyxatda körinib, oçilganda
  «topilmadi» deyilardi. Endi röyxat va bitta yozuv bir xil tekşiriladi. Maydoni böş yozuv heç qanday foydalanuvçi belgisiga mos kelmaydi.
- **Baza almaşinuvi «asosida kiritilgan» bog'lanişni ham olib ötadi (O118).** Ilgari qabul qilgan bazada ikkala hujjat bor, hujjatlar daraxti esa böş
  edi. Avval almaşingan hujjatlarning bog'lanişi töliq almaşuvda ötadi. Ikkala bazada ham yangi platforma bölişi kerak: eskisi bog'lanişni tuşirib qoldiradi. Markaz orqali almaşilsa,
  töliq almaşuvni har bir filial bilan alohida bajaring.
- **Qator çeklovi: bitta maydonga ikki şart (O116 tekşiruvi).** Rolda bir registr ölçovi uçun ikki xil qiymat talab qilinsa, davr böyiça aylanma hisoboti
  oxirgi şartnigina qöllab, qolgan qatorlarni körsatardi. Endi zid şartlarda natija böş.
- **Konfigurator: qolib ketgan tiklaş rejasi yöqolmaydi (O117 tekşiruvi).** Fayl band bölib özgariş bekor qilinmay qolsa, keyingi saqlaş tiklaş rejasini
  öçirardi va fayllar yarim yangi qolardi. Endi keyingi saqlaş avval rejani tugatadi. Ikki serverda işlaganda esa bekor qiliş boşqa server şu orada
  saqlagan faylni bosib ketmaydi.
- **Jurnal dizayneri yopilganda xato çiqmaydi.** Konfiguratorda jurnal körinişi serverdan kelguniça oyna yopilsa, brauzerda
  xato çiqardi; boşqa jurnal oçilsa, avvalgisining xatosi yangi oynada körinardi. Keçikkan javob endi hisobga olinmaydi.
- **Dastur yopilişi va yangilanişi aniqroq.** Muddat tugaganda javobi hali yozilayotgan sörov uzilmaydi (faqat işlatilmagan ulanişlar yopiladi) va
  umumiy kutiş çegaradan oşmaydi. Yopila boşlagan dastur jadvaldagi işni boşlamaydi: öçirib qöyilgani ham işga tuşib ketişi mumkin edi.
  Yangilaş fayl almaştirişni boşlagaç yangi fon işi va qayta ötkaziş qabul qilinmaydi: ilgari u qayta işga tuşirişda uzilardi.
- **Fon işini bekor qiliş.** «Bekor qilindi» degan javobdan keyin iş natijasini yozib yubormaydi.
- **Dataset.** Yangilaş bekor bölsa yoki uning maʼlumotini öqib bölmasa, avval yuklangan nusxa «yuklanmagan» bölib qolmaydi.
- **1C bilan sinxronlaş.** Sinxronlaş töxtatilganda hujjat yozişdagi haqiqiy xato hisobotda qoladi, tekşiruv rejimi esa «töxtatildi» deb körsatadi.
- **Windows xizmatini öçiriş.** Töxtatiş buyruği qabul qilinmasa, sababi darhol aytiladi: ilgari 12 daqiqa kutilardi.
- **Hujjat formasi.** Jadvalda sana çala yozilib turganda kutayotgan hisob navbatdagi örnini saqlaydi va saqlaşdan oldin bajariladi: ilgari
  keyingi maydonning hisobi oldinga ötib, natijani eskisi bosib ketişi mumkin edi.
- **Röyxatning jonli yangilanişi** boşqa sahifaga ötilgaç uni qayta çizmaydi (kassada yiğilgan çek yöqolişi mumkin edi), foydalanuvçi sana yozayotgani
  uçun kutib turganda esa guruhlab ötkaziş xabarlarini olib ketmaydi.

## 0.68.0 (2027-01-01)

**Yangi**

- **Sörovga röyxat beriş (O100).** Skript va API'da parametr massiv bölişi mumkin: `WHERE i.id IN (&Ids)`, `{Ids: [a, b, c]}`.
  Virtual jadval şartida ham işlaydi: `Register.Stock.Balance(&D, item IN (&Items))`. Endi har qatorga alohida sörov yuboriş örniga
  hammasini bitta sörovda oliş mumkin. Böş massivda `IN` heç narsa, `NOT IN` hamma qatorni beradi. Çegara 100 000 element.
- **Sörovga jadval beriş (O101).** Hujjat qatorlarini yoki `value_table` ni sörovda jadval qilib işlatiş mumkin:
  `FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS r LEFT JOIN Register.Stock.Balance(&D) AS b ON b.item = r.item`, qiymati - `{Rows: rows}`.
  Ustun turlari sörov matnida yoziladi, şuning uçun `irmoq check` uni qiymatlarsiz ham tekşiradi va `r.item.title` işlaydi.
  1C'dagi jadval parametrini `ПОМЕСТИТЬ` qiliş örnini bosadi. Çegara 100 000 qator.
- **Sörovda adaştiradigan joylar aytiladi (O103).** Sörov konsoli va konstruktor `Balance` va `SliceLast` ga WHERE'da qöyilgan şart yonida
  eslatma beradi: ölçov şarti qavs içida tezroq bölişi mumkin, `SliceLast` dagi narx yoki sana şarti esa boşqa maʼno beradi.
- **Konfiguratorda «Skriptlar» vkladkasi (O104).** Obyektning hamma kodi bir joyda: çapda hodisalar röyxati (kodi borlari belgilangan),
  öngda katta muharrir. Maydon özgarganda, forma buyruği va asosida kiritiş skripti ham şu yerdan qöşiladi - ilgari forma buyruqlari
  faqat YAML matnida yozilardi. Joy yoki vkladka almaşganda yozilgan kod yöqolmaydi, sahifa yopilsa brauzer ogohlantiradi. Saqlaş
  YAML'dagi izoh, böş qator va tartibga tegmaydi (bir qatorga yiğilgan `{kalit: ...}` yozuvda böş qatorlar ketadi, izohlar qoladi); skript boşqa joyda özgargan bölsa ustidan yozmaydi va buni aytadi.
- **Obyektning öz moduli (O105).** «Skriptlar» vkladkasida `modules/<obyekt>.tengo` bitta tugma bilan yaratiladi va şu yerda tahrirlanadi;
  tagida uni qaysi skriptlar import qilgani körinadi, bosilsa öşa joy oçiladi. Skriptda avvalgidek `import("sale")` yoziladi.
- **«Bosma şakllar» vkladkasi (O106).** Konfiguratorda «Maketlar» endi şunday ataladi, daraxtda hamma hujjatlarning bosma şakllari bitta
  guruhda. Şakl bosilsa muharriri oçiladi (avval YAML matni oçilardi), «+ Bosma şakl» şakli yöq hujjatda ham bor. Vkladkada bitta şakl
  körinadi, qolganlari tepadagi qatorda; şakl almaşganda saqlanmagan özgariş yöqolmaydi.
- **Bosma şaklni saqlamasdan köriş (O107).** Muharrirdagi «Köriş» tugmasi şaklni tanlangan haqiqiy hujjat bilan darrov çizadi va har
  özgarişdan keyin yangilaydi; maketni PDF, blankni Excel qilib yuklab olsa ham böladi. «Kim nomidan» tanlansa, şakl öşa
  foydalanuvçining huquqlari bilan çiqadi: yaşirin maydon böş, unga yopiq hujjat oçilmaydi.
- **Bosma şakl maketida logotip, birlaştiriş va takrorlanadigan şapka (O108).** Katakka rasm qöyiladi: Konfiguratordan yuklangan fayl
  yoki bazadagi rasm maydoni (tovar surati, korxona logotipi). Katak pastga ham birlaşadi, jadval şapkasi har sahifada takrorlanadi,
  ustun jamisi skriptsiz `{sum:rows.amount}` bilan çiqadi. Ekrandagi varaq, brauzerdan çop etiş va PDF bir xil: matn bir joydan köçadi,
  sahifalar soni teng.
- **Excel blank Konfiguratordan yuklanadi va undan maket yasaladi (O109).** Bosma şakl turi «Excel blank» tanlansa fayl söraladi: uni sxema
  papkasiga qölda qöyiş va YAML yoziş kerak emas. «Blankdan maket yasaş» matn, birlaştiriş, çegara, fon, ustun kengligi va sahifani köçirib, yoniga yangi
  şakl qöşadi: u ekranda körinadi va PDF böladi. Köçmagani (formula, rasm, matn rangi va boşqalar) katak manzili bilan röyxatda aytiladi. Blank özi qoladi.
- **Maʼlumotnoma uçun bosma şakl (O110).** Narxnoma, kartoçka yoki yorliq: `print_forms:` endi maʼlumotnomada ham yoziladi, Konfiguratorda
  «Bosma şakllar» vkladkasi va «Köriş» ham bor. Oddiy şakl, maket, HTML va Excel blank hujjatdagidek işlaydi, element formasida «Çop etiş»
  menyusi çiqadi. Skriptda `print.pdf("Catalog.Items", id, "Tag")`. Element formasidagi HTML blokda ham `{{index .Header "unit.code"}}` kabi
  havola yöli yoziladi.
- **Savdo 2.1.3: tezlaşdi (O102).** «Narxlarni belgilaş» hujjatidagi «Barça tovarlar bilan töldiriş» 1000 ta tovarda 1,2 soniya örniga 0,02 soniya
  oladi. Kassa sotuvidagi qoldiq tekşiruvi va internet-dökon buyurtmasi ham har qatorga alohida sörov yubormaydi.
- **Virtual jadval şartida içki sörov (O101).** `Register.Stock.Balance(&D, item IN (SELECT i.id FROM Catalog.Items AS i WHERE i.kind = &K))`.

**Tuzatildi**

- **SQLite'da sörov tili PostgreSQL bilan bir xil javob beradi.** Qiymat örnidagi içki sörov (`x = (SELECT ...)`) bir neçta qator qaytarsa, SQLite jim
  birinçisini olardi - endi xato va maslahat çiqadi. Jadval qatorida `qty` va `Qty` kalitlari birga kelsa,
  biri jimgina tanlanmaydi, xato beradi. `IN` içida kasr va butun son aralaşsa, ular aniq solişturiladi. `&Rows` jadvali boğlangan
  içki sörovda ham bir marta öqiladi.
- **Ikkinçi rol yaşirin maydonni oçib yubormaydi (O115).** Foydalanuvçida ikki rol bölib, biri maydonni yaşirsa (`hidden_fields`), ikkinçisi esa
  faqat yozişga ruxsat bersa, maydon röyxat, hisobot va tarixda körinib qolardi. Endi öqiş va yoziş alohida hisoblanadi. Aksinçasi ham yopildi:
  faqat öqiydigan rol maydonni yozişga oçmaydi, formada bunday maydon öçirilgan holda körinadi. Maʼlumot registriga yoziş javobi ham yaşirin
  maydonni qaytarmaydi.
- **API sonni jim yaxlitlamaydi.** `/api/v1/query` ga berilgan `1.0000000000000001` butun son sifatida qabul qilinardi, `9007199254740993` esa rad
  etilardi. Kasr son avvalgidek matn bölib beriladi (`"12.50"`). Sörov konsoli ham parametrdagi sonni yozilganidek yuboradi va natijadagi katta
  butun sonni töliq körsatadi.
- **API tavsifida sörov tili.** `/api/v1/openapi.json` da `/api/v1/query` misollari bilan bor. Konfiguratorga juda katta tana yuborilsa 413 qaytadi.
- **Xususiyatlar bosma şaklda öqiladigan matn bölib çiqadi.** Xususiyatlar rejasiga (`ChartOfCharacteristics`) havola maydoni maket, HTML va
  Excel blankda `{"color":"qizil"}` bölib çop etilardi, endi «Rangi: qizil, Vazni: 1,5».
- **Konfiguratorda bir vaqtda saqlangan özgarişlar yöqolmaydi.** Ikki oyna yoki ikki kişi bitta obyektni bir paytda saqlasa, ikkalasi ham
  «saqlandi» derdi, lekin faylda bittasi qolardi. Endi sxemani yozadigan hamma amal, «▶» va BI naşri ham navbat bilan bajariladi.
- **Konfiguratorga ikki bosqiçli kod bilan kiriladi (O112).** Kodi yoqilgan administrator Konfiguratorni töğridan-töğri oça olmasdi: avval
  dasturning öziga kirişi kerak edi. Endi öz kiriş oynasi bor: parol yaşirin yoziladi, kerak bölsa kod söraladi, xato şu oynada aytiladi.
  Administrator bölmagan hisob bilan kirilsa, oyna buni aytadi va yopilmaydi. Fayl yuklaş, eksport va bosma şaklni köriş ham sessiya
  tugaganda şu oynani oçadi va kirilgandan keyin davom etadi. Brauzerda oddiy foydalanuvçi kirgan bölsa ham administrator kirişi taklif qilinadi.
- **Rasm yozuvning öz huquqi bilan oçiladi (O113).** Rasm manzilini (idʼsini) bilgan har kirgan foydalanuvçi uni yuklab ola olardi: yozuv unga
  yopiq yoki rasm maydoni yaşirin bölsa ham. Endi rasm turgan obyektni öqiş huquqi, yaşirin maydonlar va qator çeklovi tekşiriladi, mos kelmasa
  javob «topilmadi». Yuklagan kişi rasmini forma saqlanmasdan ham köradi, konstantadagi logotip hammaga oçiq. Tarixdagi eski rasm va işlov natijasidagi
  rasm uni körgan hisobga oçiladi. Brauzer saqlagan rasmni endi har safar serverdan sörab oladi: huquq olib qöyilsa, rasm ham yopiladi.
- **Forma rasmi va formatlangan matn skriptga (`on_change`) yangi qiymati bilan yetadi.** Rasm tanlanganda skript yuklaş tugamasdan işlab, eski
  qiymatni olardi, rasm öçirilganda yoki matn özgarganda esa işlamasdi. Sekin yuklangan rasm keyin tanlanganini almaştirmaydi.
- **Xususiyatlar röyxatida rasm.** Xususiyatlar rejasidagi rasm turidagi qiymat kartoçkada idʼsi bilan emas, rasmning özi bölib çiqadi.
- **Konfigurator eskirgan nusxani saqlamaydi.** Fayl matni yoki obyekt xossalari boşqa oynada özgargan bölsa, saqlaş uni jimgina öçirardi;
  endi bu aytiladi va heç narsa yozilmaydi (solişturiladigani - faqat siz özgartirgan xossalar). Saqlaş javobi kelguniça yozilgan özgariş ham yöqolmaydi. Sekin tarmoqda bir hujjatdan
  boşqasiga tez ötilganda birinçisining bosma şakllari ikkinçisiga yozilib ketişi mumkin edi - tuzatildi.
  Maydonlar, rol, hisobot, forma, röyxat, jurnal va buyruqlar paneli muharrirlari, sinonim, yordam matni, umumiy sozlama va obyektni
  öçiriş ham şunday. Faqat siz özgartirgan qism yoziladi: boşqa oynada saqlangan qoşni qism joyida qoladi (O114).
- **Konfiguratorda öçirilgan sozlama haqiqatan öçadi.** YAML'da `<<` bilan umumiy bölakdan olingan rol huquqi, forma yoki sarlavha «saqlandi» deyilgandan
  keyin ham qolardi. Sörovdan parametr olib taşlansa, uning `param_synonyms` dagi nomi ham ketadi: avval hisobot saqlanmasdi. Öçirilgan maydon
  örniga şu nomli yangisi qöşilsa, eskisining `id` va sozlamalarini olmaydi. Buzuq hisobot fayli ustidan yozilmaydi.
- **Excel blankda yaşirin ustundagi belgi qatorni takrorlatmaydi.** Yaşirin yoki çop sohasidan taşqaridagi `{rows.qty}` tufayli oddiy matnli qator
  maketda har tovarga takrorlanardi.
- **Sörov konstruktorida sanalar röyxati sinaladi.** `IN (&Dates)` parametriga sana maydoni örniga matn maydoni çiqadi, `IN (&N + 1)` esa röyxat deb hisoblanmaydi.
- **Dizaynerda saqlaş YAML'dagi boşqa narsani öçirmaydi.** Hisobot dizayneri özi bilmaydigan kalitlarni (`param_synonyms`) va izohlarni,
  nomi almaştirilgan maydon esa `id` va sinonimlarini yöqotardi. Nomi faqat harf kattaligi bilan farq qiladigan hisobot boşqasining
  ustidan yozilardi - endi xato çiqadi.
- **Bosma şakl PDF'i emoji bor nomda yiqilmaydi.** Tovar nomida 😀 kabi belgi bölsa, maketli şaklning PDF'i xato berardi. Endi örnida □ çiqadi.
- **Excel blankda yarimta qoralamaning jami nol bölib çiqmaydi.** Summalari hali kiritilmagan hujjatda jami katagi böş qoladi, ekrandagi
  şakldagidek.
- **Yotiq (albom) sahifali maketning PDF'i töğri çiqadi.** Ekranda yotiq körinardi, PDF esa tik betda öng tomoni kesilib yuklanardi.
- **Brauzerdan çop etişda ortiqça bet yöq.** Maketli şakl çop etilganda dasturning ogohlantiriş qatori alohida betga tuşib, oxirida böş bet çiqişi
  mumkin edi.
- **Yaşirilgan hujjat raqami havolada ham körinmaydi.** Hujjatning öz `number` maydoni roldan yaşirilgan (`hidden_fields`) bölsa ham, boşqa
  hujjatning bosma şakli yoki Excel jadvalida havola nomi bölib çiqardi.
- **Almaştirilgan blank yoki rasm qayta yuklaşda olinadi.** `templates/` dagi fayl öşa nom bilan almaştirilib, YAML özgarmasa, «Qayta yuklaş»
  «sxema özgarmagan» deb eski blankni qoldirardi.
- **Dastur yopilganda fon işi yöqolmaydi (O92).** Avval fondagi işlov, qoralamalarni ommaviy ötkaziş yoki 1C bilan «hammasini
  sinxronlaş» ketayotganda dastur yopilsa, iş uzilib, natijasi yöqolardi. Endi dastur uning tugaşini 10 soniyagaça kutadi, ulgurmasa
  töxtatadi: boşlangan yozuv oxirigaça boradi, hujjatlar faqat orasida töxtaydi. Hisobot eksporti kutilmaydi, uni qayta boşlaş
  kerak. 1C bilan sinxronlaş ketayotganda dastur özini böş deb hisoblab yopilmaydi va yangilanmaydi.
- **Qoralamalarni ommaviy ötkaziş bekor qilinganda oxirgi hujjatning tarixi yöqolmaydi.** Bekor qiliş (yoki dastur yopilişi) hujjat
  ötayotgan paytga töğri kelsa, hujjat ötardi, lekin tarixida «ötkazildi» yozuvi qolmasdi.
- **Fon işlovini qayta ötkaziş tugaşini kutayotganda ham bekor qiliş mumkin.** Avval u şu paytda «yozilmoqda» deb körinar, tugmasi
  yopiq bölardi.
- **Ikki baza bir vaqtda sinxronlaşni boşlasa, endi bir-birini kutib qolmaydi (O84).** Avval ikkalasi ham 5 daqiqagaça turib, xato
  bilan töxtardi. Maʼlumot buzilmasdi, lekin almaşuv bajarilmasdi.

## 0.67.0 (2027-01-01)

**Yangi**

- **Almaşuvda markaz baza (O85).** «Maʼlumot almaşuvi» sahifasida bitta bazaga «Bu baza - markaz» belgisi qöyiladi. Bir yozuvni
  ikki baza özgartirgan bölsa, markazdagisi qoladi va bazalar darrov tenglaşadi. Yengilgan qiymat ikkala bazada
  «Uçraşgan tahrirlar» röyxatida turadi: nima qolgani va nima almaştirilgani körinadi, «Körib çiqildi» tugmasi uni röyxatdan
  oladi. Röyxatda har reja uçun oxirgi 1000 ta yozuv saqlanadi, juda uzun matn qisqartiriladi.
  **Uç va undan köp baza endi faqat markaz orqali ulanadi:** ikkinçi tugun belgisiz bazaga qöşilmaydi, avval ulangan bölsa,
  belgi qöyilmaguniça almaşuv töxtaydi va sababini aytadi (API'da 409 `exchange_no_center`, `exchange_two_centers`). Belgisiz
  ikki baza avvalgidek «oxirgi qöllangan xabar yutadi» qoidasi bilan işlaydi. Almaşadigan bazalarni birga yangilang: markaz
  eski platformadagi baza bilan almaşmaydi.
- **Balansdan taşqari hisoblar (`off_balance: true`).** Ijaraga olingan uskuna yoki saqlaşdagi tovar uçun provodka endi bir
  tomonli bölişi mumkin: faqat debet yoki faqat kredit. Belgi guruhdan ostidagi hisoblarga ötadi, ular hisoblar rejasi va
  aylanma-saldoda «Balansdan taşqari» deb körinadi. Balans hisobi avvalgidek ikkala tomonni talab qiladi, balansdan
  taşqari hisob bilan yozişmaydi: xato qaysi hisob notöğri tanlanganini aytadi (API'da 422 `entry_sides`). Belgisi yöq rejada
  heç narsa özgarmadi. Işlab turgan bazada birinçi marta yoqilsa dastur yangilanişi jadvalni özi moslaydi. Provodkasi bor
  hisobning belgisini almaştiriş ötgan davr balansini buzsa, yangi sxema rad etiladi va qaysi provodka xalaqit berayotgani aytiladi.
  Konfiguratorda ▶ rad etilsa baza ham özgarmaydi. Yangi dastur bilan oçilganda rad etilsa, dastur oldingi belgilar bilan oçiladi
  (qolgan yangiliklar bazaga qöllanadi): administrator ekran tepasida ogohlantiriş köradi, provodkani tuzatib yana ▶ bosadi.
- **Forma taymeri (`form_commands: every`).** Hujjat formasi oçiq turganda buyruq özi takrorlanadi: masalan `every: 1m` bilan
  kurs yoki qoldiq yangilanib turadi. `button: false` - tugmasiz, skriptdagi `stop_timer()` töxtatadi. Foydalanuvçi yozayotgan
  yoki dialog oçiq payt kutadi, yaşirin yorliqda sörov yubormaydi. Faqat ötkazilmagan hujjatda, bazaga yozmaydi. Formula hisobi
  tugamagan bölsa uni kutadi, 1 daqiqada javob bermagan sörovni bekor qilib, keyinroq qayta uradi.
- **Hujjatlar röyxati va jurnalda qator tanlaş.** Bitta bosiş qatorni tanlaydi (fon özgaradi), ikki marta bosiş, Enter yoki F2 hujjatni
  oçadi. Tugmalar tanlangan qatorga işlaydi: oçiş, nusxa, ötkaziş, bekor qiliş, harakatlar, öçirişga belgilaş. ↑↓ Home End tanlovni
  suradi, Delete belgilaşdan oldin söraydi. Barmoq bilan bosiş avvalgidek darhol oçadi. Maʼlumotnomalar röyxati özgarmadi.
  Bitta qatorga belgi qöyilib boşqasi bosilsa, belgi olinadi: hamma tugma bitta hujjatga işlaydi. Bir neçta belgi joyida qoladi.
- **Hisob tanlaş oynasi.** Hisob maydoni bosilganda brauzer röyxati örniga hisoblar rejasi oçiladi: guruhlar daraxtda, kod yoki nom
  böyiça qidiruv, faqat şu maydonga ruxsat etilgan hisoblar.
- **`choice_filter` da `except`.** `{in_hierarchy: ["9400"], except: ["9433"]}` - guruh içidan ayrim hisoblar çiqarib taşlanadi,
  `query.account` ham tekşiradi.
- **Tor ustunlar.** Tabel qismida qisqa matn (`length: 4` gaça, masalan tabel kunlari) tor ustunda çiqadi. Şundaylar 8 ta va undan köp
  bölsa jadval eniga surilganda raqam va birinçi ustun joyida qoladi.

**Tuzatildi**

- **Maydon turi almaşsa saqlanadi.** Konfigurator maydonlar muharririda yangi maydon turi `string` dan `decimal` ga özgartirilsa,
  körinmay qolgan `length: 100` ham yuborilardi va saqlaş rad etilardi. Endi faqat joriy turga tegişli xossalar yuboriladi. Şu
  maydonning yangi tur bilan yuklanmaydigan yaşirin sozlamalari (`pattern`, `formula`, `default_constant`, `choice_filter` va boşqalar)
  olib taşlanadi va javobda nomi bilan aytiladi; töğri kelgani, masalan `decimal` dan `int` ga ötganda formula, qoladi. Boşqa
  maydonning formulasi yoki şarti şu maydonga tayansa, saqlaş rad etiladi va qaysi joyni tuzatiş kerakligi aytiladi.
- **Şartli köriniş (`visible_when`) endi `bool` maydonda ham işlaydi.** Avval sxema `optional: true` talab qilardi, bu tur uçun esa
  u taqiqlangan edi.
- **Sörov hisobotining jami qatorlari Excel va CSV faylida ham bor.** `TOTALS` guruhlari va umumiy jami faqat ekranda körinardi,
  faylga batafsil qatorlarning özi tuşardi. `COUNT(*)` va bitta ustunning ikkinçi jamlanmasi (masalan `SUM` yonida `MAX`) ekranda ham
  körinmasdi: endi ular jadval oxiridagi öz ustunida turadi. Guruh ustuni programma imkoniyati bilan yaşirilgan bölsa, jami
  qatorida nom örniga içki raqam çiqardi - endi nomi yoziladi. Foydalanuvçi jami turgan ustunni yaşirsa, jami u hisoblangan
  ustunga ötadi, u ham yaşirilgan bölsa - körinmaydi.
- **Saqlaş ketayotganda formadagi maydonlar qulflanadi.** Şu payt yozilgan narsa bazaga tuşmasdan yöqolardi. Saqlanmasa maydonlar
  oçiladi va kursor joyiga qaytadi.
- **Formula hisoblanmay qolsa bilinadi.** Server javob bermasa eski summa jim turardi va hujjat şu bilan saqlanişi mumkin edi. Endi
  hisob özi qayta söraladi, saqlaş esa natijani kutadi yoki xatoni aytadi. `on_change` skripti ham şunday, qayta söralgani
  foydalanuvçi orada yozgan qiymatni bosmaydi. Skript jadvalni butunlay almaştirib, yozilganini öçiradigan bölsa, saqlaş
  töxtaydi va qatorlarni tekşiriş söraladi. Forma buyrug'i hisobsiz ham işlaydi: eski summa örniga skriptga böş qiymat keladi.
- **Sana çala turganda skript qatorni ikki marta qöşmaydi.** Jadvalda sana yozib tugatilmagan payt bitta maydon ketma-ket ikki marta
  özgartirilsa, sana tugagaç eski özgarişning skripti yana bir marta işlab, ortiqça qator qöşardi.
- **Işlab turgan bazada jamlanma (`totals: true`) yoqilganda qoldiq buzilmaydi.** ▶ jamlanmani qurayotgan soniyada hujjat ötkazilsa,
  jamlanmaga faqat şu hujjat tuşib, qoldiq keyin ham notöğri qolişi mumkin edi. Endi jamlanma töliq qurilguniça qoldiq
  harakatlardan hisoblanadi. Jamlanma öçirilib qayta yoqilsa yoki provodka summasining aniqligi özgarsa, u qaytadan quriladi.
- **Konfiguratorda ▶ yarmida qolmaydi.** Ikki kişi birga bossa, navbat bilan bajariladi. Baza yangi sxemaga ötib, keyingi qadam
  yiqilsa (masalan disk tölgan), yangi sxema işlayveradi va xato qolgan işni yana ▶ bilan tugatiş kerakligini aytadi (API'da 500
  `reload_unfinished`); taşqi fayl yoki diagramma naşri bilan kelgan fayllar ham joyida qoladi. Avval dastur eski sxemada qolib,
  har saqlaş "nomaʼlum ustun" xatosini berişi mumkin edi. PostgreSQL bilan aloqa özgariş saqlanayotgan payt uzilsa, dastur u
  saqlangan-saqlanmaganini bazadan tekşiradi; aniqlab bölmasa va registr ustunining turi sxemadagidan boşqa bölib qolgan bölsa,
  keyingi ▶ tuzatişga ruxsat söraydi. `app.yaml` dagi maʼlumot köçirişi (`migrations:`) faqat dastur işga tuşganda
  bajariladi: u kutib turgan bölsa, ▶ dasturni qayta işga tuşiriş kerakligini aytadi.
- **Konfiguratorda saqlaş yarmida uzilsa fayl buzilmaydi.** Tok öçsa yoki disk tölsa, sxema fayli yarim yozilgan holda qolib, dastur
  qayta oçilmasdi. Endi yangi mazmun avval yoniga yoziladi, keyin fayl birdan almaşadi. Bir neçta faylni özgartiradigan amal (obyektni
  qayta nomlaş, oldingi versiyaga qaytiş) yarmida uzilsa, keyingi işga tuşişda oxirigaça yetkaziladi. Töğri kelmaydigan özgariş
  esa diskka umuman yozilmaydi. Javobni sekin olayotgan brauzer ham boşqalarning saqlaşini kuttirmaydi.
- **Konfiguratorda ikki kişi bir vaqtda saqlasa sxema buzilmaydi.** Alohida töğri, birga esa bir-biriga mos kelmaydigan ikki özgariş
  ikkalasi ham yozilib, dastur keyingi safar oçilmay qolişi mumkin edi. Endi saqlaşlar navbat bilan tekşiriladi.
- **Yangilaniş işlovçisi (`kind: update_handler`) bir marta bajariladi.** U yozgan hujjatlar va "bajarildi" belgisi alohida saqlanardi: orada
  aloqa uzilsa, keyingi işga tuşişda işlov ikkinçi marta bajarilib, hujjat takrorlanardi. Endi ular birga saqlanadi (skript
  yangilagan tahlil maʼlumoti ham), ötkazilmay qolgan hujjat esa keyin özi ötkaziladi.
- **Konfigurator tekşiruvi paket şartnomasini saqlanmagan matn bilan solişturadi.** Avval diskdagi eski fayl olinardi: maydon paket
  talab qilgan turdan almaştirilsa, xato faqat saqlangandan keyin çiqardi.
- **Xususiyatlardagi katta butun son buzilmaydi.** 16 va undan köp xonali sonning oxirgi raqamlari özgarib qolişi mumkin edi.
- **Bir vaqtda ötkaziş va bekor qiliş (PostgreSQL).** Ikki va undan köp registrga yozadigan bir turdagi hujjatlarning biri ötkazilib,
  ikkinçisi bekor qilinayotganda yoki ▶ bosilganda ular bir-birini kutib qolib, bittasi rad etilişi mumkin edi. Endi tartib bir xil,
  ▶ esa oldin boşlangan ötkazişga yöl beradi.
- **Forma tugmasining eskirgan natijasi yozilmaydi.** Buyruq işlab turganda forma özgartirilsa, javob eski maʼlumotdan hisoblangan
  böladi: endi u qöyilmaydi va buyruqni qayta bosiş söraladi. Rasm, formatlangan matn va xususiyatlar ham buyruqqa töğri yetib boradi.
- **Keçikkan javob boşqa formaga tegmaydi.** Saqlaş, ötkaziş yoki belgilaş tugaguniça boşqa hujjat oçilsa, uning sahifasi qayta
  çizilib, yozilayotgan maʼlumot yöqolişi mumkin edi.
- **Excel faylida katta son buzilmaydi.** 15 ta raqamdan uzun son Excel'da oçilganda oxirgi raqamlari jimgina 0 ga aylanardi.
  Endi röyxat, hisobot va Excel blankida bunday son matn bölib çiqadi: raqamlari töliq, lekin Excel formulasida qatnaşmaydi.
- **Excel katagiga siğmaydigan matn.** 32 767 belgidan uzun matnli fayl xatosiz yuklanardi, Excel esa uni buzilgan deb oçardi.
  Endi fayl örniga qaysi ustun va qatordagi matn uzun ekani aytiladi (API'da 422 `cell_too_long`).
- **Bazalararo almaşuvda uçraşgan tahrirlar.** Ikki baza bir hujjat yoki maʼlumotnomani özgartirib, xabarlarni bir vaqtda yuborsa,
  har biri boşqasinikini olib, qiymatlar almaşib qolardi: hujjat, provodka va qoldiq ikki bazada har xil bölib, xato çiqmasdi.
  Endi markaz belgisi qöyilmagan ikki bazada bunday obyekt yuborgan bazaga qayta ketadi va xabarlari uçraşmagan keyingi almaşuvda
  bir xil böladi. Xabarlar har safar uçraşsa qiymatlar almaşaveradi: buning yeçimi - markaz belgisi (yuqorida), u bilan
  bazalar darrov tenglaşadi.
- **Qayta kelgan eski xabar yangi tahrirni bosmaydi.** Filial tovar yoki hujjatni özgartirgandan keyin markazdan şu yozuvning
  eski holati ikkinçi marta kelsa (tasdiq yetib bormagan yoki töliq fayl qayta yuklangan), filial tahriri jimgina yöqolardi. Keyingi almaşuvdan oldin tuzilib,
  faylda qolib ketgan xabar ham endi hisobga olinmaydi: undagi özgarişlar navbatdagi xabarda hozirgi holati bilan keladi.
- **Almaşuv paytidagi tahrir.** Xabar qabul qilinayotganda xodim öşa tovarni saqlasa, uning tahriri bosilib ketişi mumkin edi.
  Endi yozuv yangi mazmuni bilan qayta soliştiriladi.
- **Bosma şakl nomi tugmada joriy tilda.** Tarjima (`translations`) bölsa ham tugma va menyuda asosiy nom çiqardi.
- **Belgilaş boşqa odam ötkazgan hujjatni bildirmay bekor qilmaydi.** Ekranda qoralama deb turgan hujjatni boşqa foydalanuvçi ötkazib
  qöygan bölsa, "Öçirişga belgilaş" rad etiladi va röyxat yangilanadi (API'da ixtiyoriy `posted`, 409 `stale_state`).
- **Jurnal va hisobot otborida hamma hisob tanlanadi.** Kiritiş formasidagi hisob çeklovi otborga ham ötib, oldin yozilgan hisoblarni
  yaşirardi. Nofaol hisoblar ham «Nofaol» belgisi bilan çiqadi.

## 0.66.0 (2026-12-31)

**Yangi**

- **Tezlik ölçovi (O89).** Debugger oynasidagi «⏱ Ölçaş» skriptni töxtamay bajaradi va jadval körsatadi: qaysi qator neça marta
  işladi, qança vaqt oldi va jami vaqtning qaysi ulushi. Modul va kengaytma qatorlari ham kiradi, qatorga bosilsa manbada
  körsatiladi. Bajariş sinov tariqasida: bazaga heç narsa yozilmaydi.
- **Kodni tekislaş va tayyor namunalar (O90).** Skript muharririda Shift+Alt+F qator boşidagi boşliqni töğrilaydi (YAML içidagi
  skript blokida ham), bitta bekor qiliş bilan qaytadi; matnning özi özgarmaydi. Qator boşida yozilsa yoki «Kod namunasi qöyiş»
  orqali şart, tsikl, harakat, provodka, sörov va boşqa tayyor bölaklar qöyiladi - faqat şu skriptda işlaydiganlari.
- **Mavjud sörov konstruktorda oçiladi (O91).** Avval konstruktor faqat yangi sörov yasardi. Endi hisobotdagi sörov, YAML'dagi
  `query:` bloki va skriptda kursor turgan sörov oçiladi, tahrirlanadi va öz joyiga qaytadi. Murakkab ifoda, HAVING, TOTALS va içki
  sörov öz matni bilan turadi. Oçilgan sörov asli bilan solişturiladi: biror qismi yöqoladigan bölsa, oçilmaydi va matnga
  tegilmaydi. UNION va bölaklardan (`+`) qöşilgan matn oçilmaydi. Özgartirilgan sörovda qatorlar böliniş boşqaça böladi, izohlar
  boşiga köçadi. Tahrir qolgan qismlarni jim buzmaydi: jadval olinsa u qatnaşgan şartlar oldin körsatiladi, ustun köçsa yoki nomi
  özgarsa tartib va TOTALS ham mos özgaradi, qöyişdan oldin sörov tekşirilib, xatosi aytiladi.

**Tuzatildi**

- Konfigurator YAML'dagi `script_inline: |2`, `|2-` va `| # izoh` bloklarini ham töğri taniydi. Röyxat bandidagi blokdan keyingi kalit
  (`method:`) endi skript deb olinmaydi.
- **Debugger.** `} else {` bilan bir qatorda turgan amalda töxtaş nuqtasi işlamasdi, BOM bilan boşlangan modulga esa umuman kirib
  bölmasdi. Tezlik ölçovi ham şu qatorlarni endi töğri sanaydi.
- YAML fayldagi `before_write`, `before_delete`, `before_unpost`, `post_question`, `on_open` va `on_change` bloklarida
  avtotöldiriş va izoh oynasi endi işlaydi: avval faqat nomida `script` bor kalitlar taniqli edi.
- Sörov konstruktori nomi til sözi bilan bir xil jadval yoki maydonni (`Order`) endi qöştirnoqda yozadi: avval buzuq matn çiqardi.
- Sekin tarmoqda kassa, tovar yoki boşqa qiymat tanlangandan (yoki Tab bilan keyingi maydonga ötilgandan) keyin tanlov röyxati
  özi qayta oçilib, pastdagi maydonni tösib qolardi. Endi yopilgan röyxat keçikkan qidiruv javobidan oçilmaydi, Esc bosilsa ham
  (O83).
- **Çala kiritilgan sana endi jimgina yöqolmaydi (O79).** Sananing bir qismi (masalan soati) töldirilmasa, brauzer böş qiymat beradi va
  dastur maydonni böş deb olardi: ixtiyoriy sana saqlanmay qolar, taqiqlaş sanasi olib taşlanar, qoralamalarni ötkaziş va qayta
  ötkazişda davr çegarasi tuşib qolar, Telegram xabarnomasi darhol ketardi. Endi amal bajarilmaydi, maydon belgilanadi va nima
  yetişmasligi aytiladi. Röyxat filtrida avvalgi filtr joyida qoladi. Kassadagi «Qayta uriniş» ham tepadagi maydonlarni qayta tekşiradi.
  Forma buyrug'i, `on_change` yoki röyxatning jonli yangilanişi javobi kelguniça yozila boşlagan sana ham öçib ketmaydi.
- Qayta ötkaziş, qoralamalarni ötkaziş va hisobot boşlangan paytdagi davr bilan işlaydi: javob kelguniça özgartirilgan sana aralaşmaydi.
- Konfigurator sörov konstruktorida parametr sanasi böş bölsa, «Sinaş» jim qolmaydi, sababi aytiladi.
- **Dastur yopilganda ketayotgan reglament işi yöqolmaydi (O80).** Avval iş uzilar, tarixda izi qolmas va keyingi jadval vaqtigaça
  qayta bajarilmasdi; jadval böyiça boşlangan qayta ötkaziş paytida baza yopilib qolişi mumkin edi. Endi iş tugaşi 10 soniyagaça
  kutiladi, ulgurmasa töxtatiladi: natijasi yozilmaydi, sababi iş tarixida körinadi. Yozayotgan iş va qayta ötkaziş
  10 daqiqagaça kutiladi; şundan keyin ham tugamasa, dastur xato bilan yopiladi va nima qolgani aytiladi. Qölda işga tuşirilgan iş
  sahifa yopilib uzilsa ham tarixga yoziladi.
- Brauzer ehtiyot uçun oçib qöygan böş ulaniş sabab dastur yopilganda "server to'xtatilmadi" xatosi endi çiqmaydi.
- Windows xizmati ham şu tugaşni kutadi (avval 20 soniyadan keyin jarayon uzilardi), `service stop` va `uninstall` esa xizmat haqiqatan
  töxtaguniça.
- Reglament, dataset yoki fon işi ketayotganda dasturni yangilaş rad etiladi (409 `work_running`): qayta işga tuşiriş uni uzardi.
- Faqat dataset'lari jadval böyiça yangilanadigan dasturda (reglament işisiz) jadval umuman işlamasdi, Konfiguratorda qöşilgan birinçi
  reglament işi esa dastur qayta işga tuşirilguniça kutardi. Endi ikkalasi darhol işlaydi.
- Reglament işi içki xato (panic) bilan yiqilsa, dastur yopilib qolmaydi, xato tarixga yoziladi. Tarixni öqib bölmasa, oldingi yozuvlar
  bitta yangisi bilan almaştirilmaydi.

## 0.65.0 (2026-12-31)

**Yangilaşdan oldin**

- **Oy yopilmay qolişi mumkin.** Şu oyda uzilgan amaldan keyin ötkazilmay qolgan hujjat bölsa, davr yopuvçi hujjat endi rad etiladi va
  sababda öşa hujjat aytiladi (O58).
- **Hujjat kengaytmasida `outbox.send` bor bölsa**, taşqi tizimga xabarlar endi haqiqatan keta boşlaydi: avval ular xatosiz yöqolardi.

**Yangi**

- **Yangi hodisalar: öçirişdan oldin, bekor qilişdan oldin, forma oçilganda (O66).** `before_delete` (maʼlumotnoma, hujjat) va
  `before_unpost` (hujjat) skriptida `reject("sabab")` amalni töxtatadi: masalan, sotuvi bor mijozni öçirişga belgilaş yoki bankka
  yuborilgan tölovni bekor qiliş. Ötkazilgan hujjat öçirişga belgilanganda ikkalasi ham işlaydi; biri rad etsa heç narsa özgarmaydi.
  Hodisalar faqat foydalanuvçi amalida işlaydi: ötkazilgan hujjat tahriri, ketma-ketlikni tiklaş, bazalar almaşuvi va 1C
  sinxronlaşida yöq. `on_open` hujjat formasi oçilganda bir marta işlaydi: yangi hujjatni töldiradi, saqlanganida xabar çiqaradi.
  Uçalasi Konfiguratorda «Boşqa» vkladkasida; kalitlar 0.65.0 platformani talab qiladi, ularni işlatmagan konfiguratsiyaga taʼsiri yöq.
- **Skript va sörovdagi maydon nomlari oldindan tekşiriladi (O64).** `header.notee` kabi xato yozilgan nom avval heç qayerda aytilmasdi:
  skript böş qiymat bilan işlab ketardi. Endi `irmoq check` va Konfigurator faylni, qatorni va eng yaqin nomni körsatadi: `header`,
  `object`, `row`, `source`, `params` va jadval qatorlari (`for r in goods`). Şu bilan birga `query.run("SELECT ...")` matni va `query.get`,
  `query.find` kabi çaqiruvlardagi manba va ustun nomlari ham tekşiriladi. Bular ogohlantiriş: konfiguratsiya avvalgidek oçiladi.
- **Debugger barça skriptlarda (O67).** Konfiguratordagi «Otladka» tugmasi endi hamma tilda «Debugger» deb ataladi. Avval u
  faqat hujjat ötkazişi va işlovda, faqat asosiy matnda işlardi. Endi `before_write`, `post_question`, `before_delete`,
  `before_unpost`, `on_open`, `on_change`, forma buyruqlari va maʼlumotnoma skriptlari ham qadamlanadi. Skript ulagan modullar
  va hujjat kengaytmalari alohida vkladkada: töxtaş nuqtasi u yerga ham qöyiladi, ötkaziş kodi faqat kengaytmada bölsa ham. Çaqiruvlar steki bor, har darajaning
  özgaruvçilari körinadi. Klavişlar: F5 davom, F10 funksiyaga kirmay, F11 içiga, Shift+F11 funksiyadan çiqiş; «Pauza» yurib
  ketgan skriptni töxtatadi. Xatoda skript yiqilgan qator va özgaruvçilar ekranda qoladi.
  Yozişdan oldingi va forma skripti uçun maʼlumot saqlangan yozuvdan olinadi yoki JSON kabi kiritiladi, yangi yozuv ham mumkin.
  Debugger bazaga yozmaydi va qulf olmaydi: skript töxtab turganda boşqalar şu hujjatni yozadi va ötkazadi. Diqqat:
  işlovdagi `http`, `mail` va `ai` çaqiruvlari debugger'da ham haqiqatan bajariladi (`mail.receive` xatni öqilgan deb
  belgilaşi ham). Aloqasi uzilgan debugger taxminan 5 daqiqada töxtaydi.
- **Konfiguratorda «+ Yangi registr».** Jamğariş registri uçun menyu yöq edi: faylni konfiguratordan taşqarida yoziş kerak bölardi.
  Endi «Jamğariş registrlari» ustida öng tugma nom söraydi, bitta ölçov va bitta resursli faylni yozadi va muharrirda oçadi.

**Tuzatildi**

- **Oy ötkazilmay qolgan hujjatsiz yopilmaydi (O58).** Uzilgan amaldan keyingi tiklaş hujjatni ötkaza olmasa, u qoralama bölib navbatda
  turardi, şu oyni esa yopiş mumkin edi: oy bu hujjatsiz hisoblanar, keyin uni ötkazişga yopiq davr töskinlik qilardi. Endi
  davr yopuvçi hujjat 409 `unposted_in_period` bilan rad etiladi, sababda hujjat turi, raqami va sanasi bor. Uni ötkazing, öçirişga
  belgilang yoki sanasini keyingi davrga suring. Oddiy qoralama avvalgidek xalaqit bermaydi.
- **Oy yopilayotganda hujjatsiz yozilgan maʼlumot ham hisobga olinadi (O49).** Yopuvçi hujjat skripti jamni öqib bölgandan keyin davriy
  maʼlumot registriga qölda yozilsa yoki provodkalar boşqa hisoblar rejasiga ögirilsa (mapping), oy eski jam bilan yopilardi. Endi
  hisob yangi maʼlumot bilan qaytadan bajariladi.
- **Yopilgan davrga registr qatori tuşmaydi (O49).** Registrga qölda yoziş va import boşlanib, tugaguniça davr yopilsa, qator yopilgan
  davrga tuşib qolardi. Endi 409 `period_locked` qaytadi, importda heç narsa yozilmaydi.
- **Saqlaşda havola yöqolmaydi (O56).** Hisoblar rejasi yoki hujjatni öqiş huquqi yöq odam boşqa hujjatdagi izohni özgartirib
  saqlasa, ixtiyoriy hisob va asos hujjat maydonlari bazadan jim öçib ketardi. Hujjatlar röyxati tarmoq xatosi sabab
  yuklanmaganda administratorda ham şunday edi. Endi qiymat formada boşidan turadi va saqlanadi. Huquqi yöq maydon faqat
  öqiladi, sababi ustiga borganda çiqadi.
- **Hujjat formasi, `on_change` va forma buyruqlari.** Skript `set_header({date: ...})` bilan bergan sana formaga tuşadi, belgi (`bool`) va havola
  qöyilganda `visible_when`, `required_when` şartlari qayta hisoblanadi. Forma oçilişi bilan darhol yozilgan matn ham saqlanmagan
  özgariş bölib sanaladi: avval birinçi soniyada yozilgani ogohlantirişsiz yöqolişi mumkin edi.
- **Hujjat kengaytmasidagi xabarlar yetib boradi.** `document_extension` skriptidagi `user_message(...)`, `notify(...)` va
  `outbox.send(...)` xatosiz yöqolardi: ötkazişda faqat asos skriptniki olinardi. Endi hammasi olinadi, tartibi - asos skript,
  keyin kengaytmalar nom böyiça. Kengaytmasida `outbox.send` bor konfiguratsiyada taşqi tizimga xabarlar endi keta boşlaydi.
- **`irmoq run` eski bazani yangi reliz deb belgilamaydi.** Bu rejim mavjud baza tuzilmasini moslaştirmaydi, lekin yangi
  jadval va ustunlarsiz ham `app.yaml` versiyasini bazaga yozib, yangilaş işlovçilarini bajarardi. Endi tuzilma mos bölmasa
  reliz özgarmaydi, logda nima yetişmasligi va nima qiliş kerakligi aytiladi. Dasturning .exe siga taʼsiri yöq.
- **Maʼlumotnoma böyiça `where:` bor jurnal va provodkalar aylanmasi** maʼlumotnoma yoki hisoblar rejasiga huquqi yöq odamda ham
  oçiladi. Jurnal şartini server özi qöllaydi (`GET /api/v1/documents/{nom}?journal=<jurnal>`), pastdagi jami esa bunday odamga
  körsatilmaydi: şartsiz hisoblansa notögri çiqardi.
- **Öçiq opsiya (`feature`) yaşirgan maʼlumotnoma, hujjat va hisoblar rejasi**: öqiş huquqi bor odamda qisqa ID örniga nom va hisob
  kodi çiqadi (`/metadata` da yangi `feature_hidden` bölimi).
- **Sörov tilidagi `INSERT`, `UPDATE`, `DELETE`.** Skript xabarlari (`user_message`) yozuv bazaga tuşgaç çiqadi: bitta qator rad etilib hammasi
  bekor bölsa, qolgan qatorlarning xabari ham çiqmaydi. Bitta javobda 100 tagaça xabar, qolgani soni bilan.
- **Skriptda `/=` va inkorli şart.** `x /= !a ? 1 : 2` «float / bool» xatosini berardi. Endi `x = x / (!a ? 1 : 2)` kabi hisoblanadi.
- **Debugger serverni yiqitmaydi va skriptni özgartirmaydi.** Özini içiga olgan lug'at `error(...)` içida bölsa, uni körsatiş serverni
  töxtatardi. Ifoda maydonidagi `delete(...)`, `splice(...)` va özgaruvçiga olingan `http.call` skript maʼlumotini özgartirardi yoki
  haqiqatan yuborardi: endi rad etiladi. Aloqa uzilsa oyna qayta ulanadi, avval «Töxtatiş» öçib qolar va skript serverda qolardi.
- **Skript tekşiruvi.** `for a, b, c in x` serverda içki xato berardi, endi qatori bilan aniq xato. Köp qatorli matn (teskari
  qöştirnoq içida) Windows qator oxiri bilan yozilsa, undan keyingi nolga böliş tekşiruvi işlamay qolardi.
- **Konfigurator, xossalar oynasi.** Skriptdagi yöq konstanta, rol va dataset haqidagi ogohlantiriş endi u yerda ham çiqadi (avval
  faqat fayl oçilganda çiqardi).
- **Radio tugma yozuvi yonida (`view: radio`).** Ikki sözli yozuv tugmadan uzoqlaşib, ikki qatorga bölinardi.

## 0.64.1 (2026-12-30)

- **Takroriy sörov javobi hozirgi huquqdan ötadi (O50).** `Idempotency-Key` bilan qayta yuborilgan sörovga 24 soat davomida
  birinçi javob qaytardi: orada yaşirilgan maydon qiymati ham, hisob hududidan çiqqan yozuv ham. Endi yaşirilgan maydonlar
  javobda bölmaydi. Yozuv hisobga yopilgan yoki butunlay öçirilgan bölsa, 409 `idempotency_gone` qaytadi: bu yozuv
  yaratilganini bildiradi, uni yangi kalit bilan qayta yubormang. Huquqi özgarmagan sayt va botlarga taʼsir qilmaydi.
- **Skriptda `immutable(...)` (O12).** `immutable(5) == decimal("5")` endi `true`. `1.0 / immutable(0.0)` xatosiz `+Inf` berardi, butun
  sonda esa xato inglizça va qatorsiz edi: endi ikkalasida «nolga bo'lish» xatosi qatori bilan çiqadi.
- **Sörov tilida `SUBSTRING` (O10).** Boş eng kiçik butun son, uzunlik esa 0 yoki manfiy bölsa, PostgreSQL «son juda katta» xatosini
  berardi. Endi SQLite'dagidek böş matn qaytadi.
- **Skriptda `format` (O9).** `format("%.1001f", decimal("1.5"))` `2` berardi: 1000 dan katta aniqlik 0 deb olinardi, 1000 dan katta
  kenglik esa taşlab ketilardi. Endi decimal qiymatda ikkalasi ham aniq xato beradi. 1000 va undan kiçigi özgarmadi.
- **YAML'da `<<` bilan qöşilgan kasr son (O11).** `<<: {length: 5.5}` xatosiz 5 ga aylanardi. Endi `length: 5.5` dagidek «butun son
  bölişi kerak» xatosi qatori bilan çiqadi; şunday yozuvi bor konfiguratsiya tuzatilmaguniça oçilmaydi.

## 0.64.0 (2026-12-30)

- **Navbatda qolgan hujjatni qölda ötkaziş (O25).** Boşqa bazada kelişilib kelgan hujjat qayta ötkaziş navbatida qolsa, «Davom etiş»
  uni ötkazardi, hujjatdagi «Ötkaziş» esa kelişuv talab qilardi. Endi mazmuni özgarmagan hujjat kelişuvsiz ötadi; özgartirilgan
  hujjatga va 0.61 dan qolgan navbatdagi kelişilmagan hujjatga kelişuv kerak.
- **Bitta bazada ikki server va bazalar almaşuvi (O23).** Bir server xabar qabul qilayotganda ikkinçisi boşqa bazaga xabar bersa,
  hujjat u yerga oraliq holatda ketardi. Endi xabar berilmaydi (409 `exchange_busy`, xatoda hujjat raqami
  bilan), keyingi sinxronlaş uni yuboradi. Sinxronlaşda boşqa bazadan qabul qiliş baribir
  bajariladi: javob 200, `busy` maydonida band hujjat, oynada u ötmagan hujjatlar bilan birga körinadi.
- **Navbatdan çiqqan hujjat boşqa bazaga ötkazilgan bölib ketmaydi (O23).** Xabar tuzilayotganda manba hujjatni bekor qilsa,
  uçinçi bazada u ötkazilganiça qolardi. Bir serverda ham şunday bölişi mumkin edi.
- **Band hujjatning yangi mazmuni ötmasa, u navbatga tuşadi (O23).** Ilgari hujjat ogohlantirişsiz qoralama bölib qolardi.
- **Ikki server bir vaqtda qabul qilgan xabarlar (O23).** Eski xabar yangisidan keyin yozilsa, hujjatning oxirgi mazmuni yöqolardi va
  qayta kelmasdi. Endi keçikkan xabar rad etiladi (409 `stale_state`) va keyingi sinxronlaşda qayta tekşiriladi.
- **Öçirişga belgilangan hujjat navbatdan şu tranzaksiyaning özida çiqadi (O23).** Ilgari ikkinçi server ikki yoziş orasida uni
  ötkazişga ulgurişi mumkin edi; PostgreSQL'da ikki server bir-birini kutib, biri xato (deadlock) olardi.
- **Buzilgan tiklaş yozuvi almaşuvni töxtatmaydi (O23).** Bunday yozuv bor hujjat bölsa, xabar umuman berilmasdi.
- **Navbatda qolgan hujjatni manba bekor qilsa, bu boşqa bazalarga ham yetib boradi (O23).** Ilgari hujjat uçinçi bazada
  ötkazilganiça qolardi; şu paytda uni qölda ötkazişga ulgurilsa, şu bazada ham.
- **Almaşuv tuguni holati ikki serverda bir-birini öçirmaydi (O23).** Xabar tuzilayotganda ikkinçi server qabul qilgan tasdiq
  yoki tugun sozlamasi eski qiymatga qaytardi va özgarişlar qayta yuborilardi.
- **Exceldan yuklaş (O47).** Faylda bir xil sarlavhali ustunlar bölsa, tanlovda va jadvalda ular raqami bilan farqlanadi:
  `Narx (3-ustun)`, `Narx (4-ustun)`. Ilgari qaysi biri tanlangani körinmasdi.
- **«Дт/Кт» tugmasi va hujjat harakatlari oynasi.** Hujjatlar röyxatida bitta hujjat belgilanganda (yon panel yoqilgan bölsa -
  qator tanlanganda ham), qator menyusida va ötkazilgan hujjat formasida oçiladi: provodkalar birinçi varaqda, registrlar
  (hisob-kitob registri ham) keyingilarida. Buxgalteriyasi yöq dasturda tugma
  «Harakatlar» deb yoziladi. Öqiş huquqi yöq registr oynada körinmaydi. Harakat yozmaydigan hujjatda tugma yöq.
- **«Yana» menyusi ekrandan çiqib ketmaydi**: tugma yangi qatorga, çap çetga tuşganda ham, har qanday masştabda. Tugmalar ikki
  joyda turganda (`form_actions: both`) buyruq menyuda bir marta çiqadi.
- **Kassa: tölov oynasi ustida qidiruv (Ctrl+K) oçiq paytda bosilgan Enter çekni ötkazib yuborardi.** Endi klaviş faqat eng
  ustki oynaga tegişli: Enter qidiruv natijasini oçadi, tölov oynasi joyida qoladi.
- **Oyna oçiq paytda Ctrl+S va Ctrl+Enter orqadagi hujjatni yozmaydi va ötkazmaydi.** Bu hamma oynaga va qidiruvga tegişli:
  ilgari «Tobelik tuzilmasi» yoki tanlaş oynasi oçiq turganda, qidiruv natijasi Ctrl+Enter bilan tanlanganda ham orqadagi hujjat
  yozilib ketişi mumkin edi.
- **Tarix va «Tobelik tuzilmasi» oynalari boşqa sahifada qolmaydi**, server javobi keçiksa u yerda oçilmaydi ham. Esc ularning
  ustidagi qidiruvni yopganda oynaning özi joyida qoladi.
- **Hujjat buyruqlar panelini Konfiguratorda saqlaş.** Oxirgi hujjatda «Ötkaziş va yopiş» tugmasi yoki harakatlar bölsa, saqlaş
  «buyruq kaliti nomaʼlum» deb rad etilardi. Panelga `post_close` va `moves` kalitlari qöşildi.
- **Maʼlumotnoma yoki hisoblar rejasini öqiş huquqi yöq odamda** hujjatlar röyxati va harakatlar «Huquq yöq» xatosisiz oçiladi:
  nom örnida qisqa ID çiqadi.

## 0.63.6 (2026-12-30)

**Yangilaşdan oldin**

- **Savdo 2.1.2: omborçi huquqi toraydi.** `Storekeeper` roli buyurtma, kirim, köçiriş, hisobdan çiqariş va inventarizasiyani
  faqat bugungi yoki keyingi sana bilan ötkazadi (`post` örniga `post_only`). Bekor qiliş, ötkazilganni tahrirlaş, öçirişga belgilaş va
  orqa sana 403 beradi. Bular kerak bölgan xodimga alohida rol bering (`unpost`, `edit_posted`, `backdate`).

**Tuzatildi**

- **Yaşirin maydoni bor rol maʼlumotnomaga yangi element qöşa oladi (O17).** Rolda `hidden_fields` bölsa, ixtiyoriy yaşirin
  maydon yuborilmaganda ham element yozilmasdi (403): platforma uni özi böş qiymat bilan töldirib, keyin foydalanuvçi yozdi
  deb hisoblardi. Endi böş qiymat yoziladi, javobda maydon körinmaydi. Yaşirin maydonni foydalanuvçining özi yuborsa,
  avvalgidek 403.
- **Yaşirin maydondagi band qiymat xato matnida çiqmaydi.** Skript (`before_write`, işlov) rol körmaydigan noyob maydonga band
  qiymat yozsa, 409 javobida maydon nomi ham, qiymati ham körinardi. SI va Telegram tasdig'i ham şu matnni berardi. Endi unda
  umumiy xabar va xato kodi böladi, töliq matnni administrator xatolar jurnalida köradi.
- **Öçirilgan login örniga oçilgan yangi hisobga eskisining maʼlumoti ötmaydi (O16).** Şaxsiy sozlamalar, SI qoralamalari va
  takroriy sörovga saqlangan javob login nomiga bog'langan edi: xodim öçirilib, şu nom bilan boşqasi oçilsa, eskisiniki unga
  körinardi. Endi ular hisobning özgarmas belgisiga bog'lanadi. Mavjud foydalanuvçilarning sozlamalari saqlanib qoladi;
  yangilaşdan oldin tayyorlangan va tasdiqlanmagan SI qoralamalarini qayta sörang. `Idempotency-Key` bilan yangilaşdan oldin
  yuborilgan sörov yangilaşdan keyin takrorlansa, yangi sörov hisoblanadi: integratsiya navbati böşagaç yangilang.
- **Takrorlangan sörov amallar tarixiga ikkinçi marta yozilmaydi.** `Idempotency-Key` bilan qayta yuborilgan sörovga saqlangan
  javob qaytadi, yangi yozuv paydo bölmaydi, lekin tarixda har takror uçun yana bitta "yaratildi" hodisasi qolardi.
- **Amallar tarixidagi hodisa amal bajarilgan hududda qoladi (O15).** `row_access` qoidasi bor obyektda hodisaning hududi amal
  tugagandan keyin bazadan qayta öqilardi. Şu orada yozuv boşqa hududga ötsa, eski hududdagi ötkaziş yoki tahrir yangi hudud
  xodimiga körinardi, eski hudud xodimiga esa körinmasdi. Endi hudud amal yozgan qatorning özidan olinadi.
- **Hujjat tarixida hamma amal foydalanuvçi tilida (O20).** Kelişuvga yuboriş, kelişiş, rad etiş va kelişuv bekor bölişi, taşqi
  tizim (fiskal çek) amallari va butunlay öçiriş `history.approval_submit` kabi kalit bölib turardi.
- **Exceldan yuklaş oynasi (O47).** Yangi fayl öqilayotganda «Yuklaş» avvalgi faylni yozib qöyişi mumkin edi. Ustun almaştirilgandan
  keyin eski «Xato yöq» xabari qolardi. Endi fayl öqilgunça tugma yöq, tekşiruv paytida sozlamalar yopiq, özgarişdan keyin eski
  natija öçadi. Butun son maydonida `+5.0` ham qabul qilinadi.
  Ikki ustunda sonlar bir xil bölsa, `50,000` haqidagi javob ikkinçi ustunga ötib ketmaydi (`50.00` yozilardi).
- **Kelişuv hodisasi öz hududida qoladi (O15).** Hudud böyiça çeklangan rollarda: kelişuv yozilayotganda hujjat boşqa hududga
  ötkazilsa, qaror va uning izohi tarixda yangi hudud xodimiga körinardi. Endi hodisa qaror qabul qilingan hududda qoladi.

## 0.63.5 (2026-12-30)

**Yangilaşdan oldin**

- **Oyni yopuvçi hujjat (`closes_period`) skripti**: `period` va `header.date` endi hujjat soati emas, yopiladigan kunning oxiri
  (`23:59:59.999999`). Hujjatning öz sanasi va harakatlari surilmaydi. Hujjat interfeysdan kiritilib, soati qölda özgartirilmagan
  bölsa (`23:59:59`), natija özgarmaydi.

**Tuzatildi**

- **Oy yopilayotganda öşa oyga ötgan hujjat endi hisobdan tuşib qolmaydi (O45).** Davr yopuvçi hujjat (`closes_period`) skripti
  jamni `query.run` bilan öqigandan keyin boşqa foydalanuvçi şu oyga hujjat ötkazsa, bekor qilsa yoki tahrirlasa, oy eski jam
  bilan yopilardi. Endi platforma buni yozişdan oldin payqaydi va yopişni yangi maʼlumot bilan özi qaytadan bajaradi. Keyingi
  oy hujjatlari xalaqit bermaydi. Oy hujjatlari uzluksiz özgarib tursa, besh urinişdan keyin yopiş rad etiladi.
- **Oy soat 10:00 da yopilsa, şu kunning keçqurungi hujjatlari ham hisobga kiradi (O45).** Taqiqlaş sanasi butun kunni yopardi,
  skript esa faqat hujjat soatigaça öqirdi: 19:00 dagi hujjat yopilgan oyda qolib, jamga kirmasdi. Şu kunning keçqurunida
  buzilgan ketma-ketlik ham endi yopişni töxtatadi.
- **Oy yopilişini bekor qiliş boşqa foydalanuvçi hozirgina qöygan taqiqlaş sanasini almaştirmaydi (O46).** Sana keyinga surilgan
  yoki keyingi oy yopilgan bölsa bekor qiliş rad etiladi, sana oldinga surilgan yoki olib taşlangan bölsa şundayligiça qoladi.
- **Bir kunni ikki hujjat yopgan bölsa, davrni faqat oxirgisi oçadi (O48).** Oy yopilgandan keyin administrator taqiqlaş sanasini
  oldinga surib, oyni ikkinçi hujjat bilan qayta yopişi mumkin. Birinçisi bekor qilinsa, öçirişga belgilansa yoki tahrirlansa,
  ikkinçisi yopgan oy oçilib qolardi. Endi bu `period_locked` bilan rad etiladi: avval ikkinçisi bekor qilinadi. Ikkala
  hujjat ham şu versiyadan oldin ötkazilgan bölsa, qaysi biri keyin yopgani bazada yöq: ikkalasi ham rad etiladi. Bunda
  taqiqlaş sanasini yopilgan kundan oldinga suring, hujjatni bekor qiling va sanani qaytadan qöying.

## 0.63.4 (2026-12-29)

**Yangilaşdan oldin**

- **API**: `catalogs/{name}/import`, `info-registers/{name}/import` va `documents/{name}/import-rows` ikki xil öqiladigan sonda
  (`50,000`) 400 `ambiguous_number` qaytaradi va heç narsa yozmaydi. Sörovni kasr belgisi bilan takrorlang: `"decimal": "."`
  yoki `","`. `12,5`, `1 234,50`, `1,234.50` avvalgidek qabul qilinadi.
- **Hisob-kitob registri işlatilsa**: skript `calculations.<R>.add` ga yopilgan davrdagi `registration_period` bersa, hujjat endi
  ötmaydi. Ilgari ötgan bunday hujjatni bekor qiliş, tahrirlaş yoki qayta ötkaziş uçun taqiqlaş sanasini vaqtinça
  yozuv sanasidan oldingi kunga suriş kerak.

**Tuzatildi**

- **Inglizça Excel'dan qöyilgan `50,000` endi 50 bölib qolmaydi.** Jadvalga qöyiş (Ctrl+V) va CSV'dan yuklaşda yolg'iz vergul doim
  kasr belgisi deb öqilardi: inglizça Excel'da minglar vergul bilan ajratiladi, summa 1000 marta kam yozilardi. Endi
  ajratgiçning vazifasi jadvaldagi hamma sondan aniqlanadi: yonida `12.50` yoki `1,234,567` bölsa vergul minglarni ajratadi,
  `12,5` yoki `50 000` bölsa kasrni. Bilinmasa dastur bir marta söraydi va ikkala natijani körsatadi: `50000` yoki `50`.
  `.xlsx` faylning sonli kataklarida xato bölmagan. **Ilgari notöğri yozilgan summalarni yangilaş tuzatmaydi**: inglizça
  Excel'dan qöyilgan qatorlarni tekşiriş kerak. O42. Test: `TestUI_PasteAmbiguousNumber`.
- **`1.234,50` va `1,234,567` körinişidagi sonlar töğri öqiladi**: birinçisi 1.23450 bölib qolardi, ikkinçisi rad etilardi. Butun son
  maydoni `5,000` (1C'dagi 5 dona) va `5.00` ni ham qabul qiladi. Test: `TestImport_NumberFormats`.
- **Qayta hisoblaş yopilgan davrga yozmaydi.** Hisob-kitob registrining (`calculation_register`) «Qayta hisoblaş» amali taqiqlaş
  sanasiga qaramasdi: tuzatiş yopilgan davrda ham röyxatga olinardi. Endi `registration_period` kuni yopilgan bölsa amal
  `period_locked` bilan rad etiladi va heç narsa yozilmaydi. Ötgan davr yozuviga tuzatiş avvalgidek joriy davrda röyxatga
  olinadi. O40. Test: `TestCalcRecalculate_LockedPeriod`.
- **Bekor qiliş va tahrir yopilgan davrdagi tuzatişni öçirmaydi.** Hujjat oçiq davrda, uning tuzatişi esa yopilganida bölsa,
  tuzatiş hujjat bilan birga jimgina öçardi. Endi amal rad etiladi. Asl yozuvi yöq eski tuzatişlar (2026-12-20 dan oldingi
  bazalarda bölişi mumkin) yopilgan davrda bölsa joyida qoladi, soni javobda: `orphans_locked`. Test:
  `TestUnpost_LockedCorrection`.
- **Skript yopilgan davrga hisob-kitob yozuvini qöşa olmaydi.** `registration_period` ni skript bersa, faqat hujjat sanasi
  tekşirilardi: noyabr hujjati yopilgan oktabrga yozar, bekor qilinsa u yerdagi yozuvni öçirardi. Davr yopuvçi hujjatni bekor
  qiliş ham undan oldin yopilgan davrdagi yozuv va tuzatişni öçirardi. Endi bunday amal rad etiladi, xabarda yozuvning
  sanasi körsatiladi (javobda `info.entry_date`). O43. Testlar: `TestPost_LockedRegistration`,
  `TestUnpost_LockedRegistration`, `TestClosing_LockedRegistration`.
- **«Qayta hisoblaş» tugmasining xatosi ekranda körinadi**: avval amal rad etilsa sahifada heç narsa özgarmasdi. Test:
  `TestUI_RecalcLockedPeriod`.
- **Oyni yopuvçi hujjat tahriri boşqalarning ötkazişini töxtatmaydi (PostgreSQL).** Davr yopuvçi (`closes_period`) hujjat
  tahrirlanayotganda boşqa har qanday hujjatni ötkaziş tahrir tugaşini kutardi. Ikkalasi maʼlumot registriga bir xil kalitni
  yozayotgan bölsa, bir-birini kutib qolardi va 1 soniyadan keyin bittasi 503 `busy` bilan rad etilardi. Endi taqiqlaş sanasi
  tahrir oxirida, hamma qator yozilgandan keyin almaştiriladi. Şu orada sanani boşqa foydalanuvçi özgartirsa yoki
  ketma-ketlik buzilsa, tahrir buni köradi va avvalgidek rad etiladi. 0.63.0 da paydo bölgan. O35. Test:
  `TestEdit_ClosingDoesNotBlockPosting`.
- **UUID ölçovli registrda notöğri kalit ötkazişni töxtatmaydi (PostgreSQL).** Skript `balances.<R>.get` yoki `.list` ga
  `urn:uuid:...`, qavs yoki qöştirnoq içidagi UUID bersa, ötkaziş va tahrir 500 yoki 404 bilan rad etilardi. Endi bunday
  qiymat "bunday kalit yöq" degani: qoldiq 0, röyxat böş, SQLite'dagidek. PostgreSQL qabul qiladigan yozuvlar (katta harf,
  `{...}`, defissiz) avvalgidek topiladi. SQLite'da migratsiya skripti havola maydoniga `urn:uuid:...` ni yoza olardi, endi
  ikkala bazada ham rad etiladi. O37. Testlar: `TestPost_LookupByNotUUID`, `TestIntegration_IsUUID_AcceptedByDatabase`.
- **Ketma-ketlik belgisi keraksiz qöyilmaydi.** Bir xil sana-vaqtli ikki hujjat ayni bir paytda ötkazilsa, harakat raqamlari
  aralaşib, qayta ötkaziş navbatida oldin turgan hujjat "keyingi" deb olinardi: qayta ötkaziş kerak deb körinardi. Endi
  belgi va navbat bir xil tartibga qaraydi. Maʼlumotda xato bölmagan. O38. Testlar: `TestSequence_SameMomentPlace`,
  `TestSequence_SameMomentRandom`.
- **Konfigurator daraxtida hamma obyekt körinadi.** Maʼlumotlar töplami (`dataset`), diagramma (`chart`), almaşuv rejasi,
  reglament işi, yangilaş işlovi va hujjat kengaytmasi daraxtda yöq edi. Endi ularning guruhlari bor: xossalari va fayli
  oçiladi, işlatilgan joylari qidiriladi, nusxa olinadi, nomi özgartiriladi va öçiriladi. Reglament işi, yangilaş işlovi yoki
  almaşuv rejasining bazada saqlangan holati bölsa, nomi özgartirilmaydi (409 `has_data`): holat eski nomda qolib ketardi.
  Testlar: `TestConfiguratorTree_CoversLoaderKinds`, `TestUI_ConfiguratorTreeKinds`.

## 0.63.3 (2026-12-29)

- **Savdo tayyor dastur bölib relizda çiqadi**: `Savdo-windows-amd64.zip` (`Savdo.exe`, imzosi va `OQING.txt`), platforma
  bilan birga avtomatik yiğiladi (`scripts/release.ps1`). Biror reliz fayli yiğilmay qolsa reliz töxtaydi.
- **SI dasturni guruhda körsatişni taklif qiladi** (`docs/BUILD_APP.md`, 4-qadam): dastur birinçi marta READY bölgaç
  foydalanuvçiga tayyor qisqa matn beradi. Heç narsa avtomatik yuborilmaydi: matnni odam öqiydi va xohlasa özi joylaydi.

## 0.63.2 (2026-12-29)

**Yangilaşdan oldin**

- **Savdo 2.1 ga ötgaç avval «Soliq rejimini belgilaş» hujjatini kiriting**: rejim belgilanmagan sanada kirim, sotuv va kassa
  çeki ötmaydi.
- **Inglizça interfeysda işlagan bölsangiz, summalarni tekşiring.** 0.19.0 dan 0.63.1 gaça 1 000 dan 999 999 gaça bölgan butun
  summa va miqdor formadan 1000 marta kam saqlangan bölişi mumkin. Yangilaş ilgari saqlanganini tuzatmaydi.
- **API**: `unpost` va `deletion-mark` ogohlantiriş bölsa 204 örniga 200 va `{"warnings": [...]}` qaytaradi.
- **PostgreSQL**: tranzaksiyasi oçiq turib 1 daqiqa buyruq yubormagan ulanişni baza uzadi (bazada yoki DSN'da boşqa qiymat
  berilmagan bölsa).

**Savdo va kassa**

- **Savdo 2.1.0: soliq rejimi sana bilan.** Rejim konstantada va taşkilot kartoçkasida turardi: u özgartirilsa, eski hujjat
  qayta ötkazilganda yangi rejimda hisoblanar edi (QQS tölovçining eski kirimi tannarxi QQS bilan böyib ketardi, QQSli eski
  sotuv esa ötmasdi). Endi rejimni «Soliq rejimini belgilaş» hujjati sanasi bilan belgilaydi, kirim, sotuv va kassa çeki öz
  sanasidagi rejimda hisoblanadi. Rejim belgilanmagan bölsa hujjat ötmaydi, xabarda nima qiliş kerakligi aytiladi.
  `tax_regime` konstantasi va taşkilotdagi maydon olib taşlandi: 2.0 bazasini yangilagandan keyin rejimni hujjat bilan
  kiritiş kerak. Testlar: `configs/savdo/tests/tax_regime.tengo`, `tax_regime_kassa.tengo`.
- **Savdo: sotuv va kirimda «QQSni qayta hisoblaş» tugmasi**; sotuvda taşkilot almaştirilsa QQS ham yangilanadi. QQS tölovçining
  sotuvida qator stavkasi böş bölsa hujjat ötmaydi (avval QQSsiz ötib ketardi; QQSsiz tovarga 0 yoziladi, 1C'dan «Без НДС»
  qatori ham 0 bilan keladi). Kirim asosida yaratilgan sotuvda QQS qatorlarga qöyiladi.
- **Kassa: ikkinçi taşkilot çekida uning öz QQS stavkasi.** Fiskal çekka doim asosiy taşkilotning stavkasi tuşardi, hisobga
  esa kassa taşkilotiniki. Kassa paketi 1.2.0: `kassa_app.vat_percent` ga `op`, `object` va `id` beriladi. Qaytarişda QQS asl
  çek sanasidagi rejimda.
- **Savdo 2.1.1: sotuvda yetmagan tovarlarning hammasi bitta xabarda.** Avval faqat birinçi yetmagan tovar aytilardi, qolganlari
  hujjat qayta-qayta ötkazilgandagina bilinardi. Endi har biri nomi, kerakli miqdori, böş qoldiği va boşqa buyurtmalar
  rezervi bilan çiqadi (20 tadan köp bölsa - birinçi 20 tasi va qolganlar soni). Test: `configs/savdo/tests/sale_shortage.tengo`.

**Tuzatildi**

- **`ledger_balances.<L>.list` bilan oyni yopiş eski subkontoga yozib qöymaydi.** Skript qoldiqni öqigandan keyin, qulf
  olingunça boşqa hujjat tahrirlanib, tovari yoki sanasi almaşsa, provodka eski qoldiq böyiça yozilardi: bir tovarda -100,
  ikkinçisida 100 qolardi. Tekşiruv faqat hisobning jamisiga qarardi, u esa özgarmasdi. Endi röyxat qulf ostida qayta öqilib,
  qatorma-qator solişturiladi. Test: `TestLedgerList_RecheckedUnderLock`.
- **`as_of` dan keyingi hujjatlar yopişni rad ettirmaydi.** Yopiş paytida keyingi oyga ketma-ket hujjat ötkazilsa, beş
  urinişdan keyin 409 `stale_state` qaytardi. Test: `TestLedgerList_LaterEntriesDoNotExhaustRetries`.
- **Mapping natijasida manbada yöq summa qolmaydi.** Hisoblar rejalari orasidagi mapping (`materialize`) yozilayotganda manba
  hujjati tahrirlansa yoki bekor qilinsa, nişon registrda eski summa qolardi (PostgreSQL). Hujjat bekor qilinayotganda yoki
  öçirişga belgilanayotganda mapping yozib ulgursa, uning qatorlari öçmay qolardi (SQLite'da ham). Endi mapping manba
  hisoblarini ham qulflaydi, bekor qiliş esa mapping qatorlarini qulf ostida qayta öqiydi. Mapping yozayotganda şu
  hisoblarga boşqa ötkaziş uning tugaşini kutadi: PostgreSQL'da 22 000 provodkada birinçi yozişda 0,8 s, qayta yozişda 0,4 s
  (özgarmagan hujjatlarning qatorlari endi qayta yozilmaydi). Ilgari notöğri yozilib qolgan qatorlarni mapping'ni qayta
  yurgiziş tuzatadi. Testlar: `TestMappingMaterialize_SourceChanged`, `TestUnpost_MappingWrittenMeanwhile`.
- **PostgreSQL bilan aloqa jim qolsa, tahrir qulflarni uşlab qolmaydi.** Ulaniş oçiq turib javob kelmasa (kabel uzildi, VPN yoki
  tarmoq qurilmasi ulanişni yöqotdi), tahrir muddati tugasa ham javob qaytmasdi, bazada esa tranzaksiya va qulflar qolardi.
  Endi tahrir muddatidan 2 soniya keyin ulaniş yopiladi va 503 `busy` qaytadi. Baza ham tranzaksiyani özi bekor qiladi:
  tahrirda 20 soniya, boşqa amallarda 1 daqiqa buyruq kelmasa (avval TCP muddati, odatda 2 soat). 1 daqiqa har ulanişga
  `idle_in_transaction_session_timeout` bilan qöyiladi; bazada yoki DSN'da boşqa qiymat berilgan bölsa, öşa qoladi.
  Testlar: `TestEdit_NetworkSilent`, `TestSilentNetwork`.
- **Hisob-kitob registrini qayta hisoblaş tuzatişni ikki marta yozmaydi.** Ikki qayta hisoblaş (`recalculate`) bir vaqtga
  tuşsa, bitta tuzatiş ikki marta yozilardi. Oraga asl hujjatning bekor qilinişi yoki tahriri kirsa, öçgan yozuvning
  tuzatişi registrda qolardi. Yig'indi keyingi qayta hisoblaşgaça notöğri turardi. Endi yozuvlar registrning qulfi ostida
  qayta öqiladi. Tuzatişlar yozilayotganda şu registrdagi hujjatni bekor qiliş va tahrirlaş kutadi: PostgreSQL'da 10 000
  yozuvda 0,2 s, 90 000 yozuvda 2 s. Ilgari qolgan ortiqça tuzatişlarni qayta hisoblaş özi tuzatadi. Testlar:
  `TestCalcRecalculate_ChangedMeanwhile`, `TestCalcRecalculate_WaitsForUnpost`.
- **Kirim olib taşlansa yoki keyinga surilsa, oldingi sanalardagi minus aytiladi.** Ötkazilgan kirimning sanasi keyinga
  surilsa, miqdori kamaysa, kirim bekor qilinsa yoki öçirişga belgilansa, undan keyingi çiqimga qoldiq yetmay qolişi mumkin.
  Hozirgi qoldiq musbat bölgani uçun amal jim ötardi. Endi amal avvalgidek ötadi, lekin ogohlantiriş çiqadi: qaysi sana va
  vaqtdan boşlab, nima, qança yetmaydi. Formada, qator menyusida va guruhlab bekor qilişda körinadi. Oldin ham bor bölgan va
  bu amal çuqurlaştirmagan minus aytilmaydi. API: javobda `warnings` ning yangi kodi `past_negative` (`info.shortage.at` -
  minus boşlangan payt). **Bekor qiliş (`unpost`) va öçirişga belgilaş (`deletion-mark`) ogohlantiriş bölsa 204 örniga
  200 qaytaradi.** Testlar: `TestPastShortage_ReceiptChanged`, `TestPastShortage_Random`, `TestUI_PastNegative`.
- **Inglizça interfeysda summa va miqdor saqlaşda 1000 marta kamaymaydi.** Minglar vergul (yoki sozlamada nuqta) bilan
  ajratilganda forma 50000 ni `50,000` qilib körsatib, saqlaşda 50 deb öqirdi: summaga tegilmasa ham, qölda `75,000`
  yozilsa ham. 1 000 dan 999 999 gaça bölgan butun qiymatlarda edi, 0.19.0 dan beri; özbek va rus tilidagi standart
  körinişda (ajratgiç - böş joy) bölmagan. Ajratgiçdan keyin aynan uç raqam bölsa, endi u minglar deb öqiladi; `12,5`
  avvalgidek 12.5. **Ilgari notöğri saqlangan summalarni yangilaş tuzatmaydi**: inglizça interfeysda tahrirlangan
  hujjatlarni tekşiriş kerak. Test: `TestUI_NumberFormats`.

**Maʼlum kamçiliklar** (`docs/irmoq_improvement_plan.md`)

- Yangi orqa sanali çiqim avvalgidek faqat öz sanasida tekşiriladi: undan keyingi hujjatga qoldiq yetmay qolişi aytilmaydi.
- Davr yopuvçi (`closes_period`) hujjat tahrirlanayotganda boşqa hujjatni ötkaziş 503 `busy` olişi mumkin: takrorlaş kifoya. O35.
- PostgreSQL'da `urn:uuid:...` körinişidagi qiymat bilan tahrir xato qaytaradi, hujjat özgarmaydi. O37.
- Bir xil sana-vaqtli hujjatlarda ketma-ketlik belgisi baʼzan keraksiz qöyiladi: ortiqça qayta ötkaziş, maʼlumot töğri. O38.
- Hisob-kitob registrini qayta hisoblaş taqiqlaş sanasini tekşirmaydi: tuzatiş yopilgan davrga ham yoziladi. O40.
- Jadvalga qöyilgan yoki CSV'dagi `50,000` (minglar vergul bilan) 50 deb öqiladi. Bunday nusxani qöyişdan oldin ajratgiçni olib
  taşlang. O42.

## 0.63.1 (2026-12-29)

- **Hisoblar rejasi va aylanma-saldo alohida sahifalarda.** Reja sahifasida faqat hisoblar röyxati turadi, tepasida
  «Aylanma-saldo» tugmasi bor (rejada bir neça buxgalteriya registri bölsa - har biriga bittadan). Jadvalning özi
  özgarmadi: guruh hisoblar jami va sana tanlaş yangi sahifada (`#/ledgerbalance/<Registr>`). Sxemada özgariş kerak emas.
  Test: `TestUI_ChartWithoutBalances`.

## 0.63.0 (2026-12-28)

**Yangilaşdan oldin**

- **Ötkazilgan hujjat tahririga muddat qöyildi.** Qoldiq qulfi olingandan yozilgunça: SQLite'da 4 soniya, PostgreSQL'da
  15 soniya; ötkaziş skripti va uning sörovlari ham şunga kiradi. Ulgurmagan tahrir yozilmaydi (503 `busy`). Skripti
  bundan sekin hujjatni ötkazişdan çiqarib, özgartirib, qayta ötkaziş kerak.
- **Taşqi tizim tasdig'i yöq hujjat tahriri rad etiladi** (`post_external` sxemaga hujjat ötkazilgandan keyin qöşilgan yoki
  tasdiq maydoni böşatilgan). Yöli şu: ötkazişni bekor qiliş, özgartiriş, qayta ötkaziş. Test: `TestEdit_ExternalApprovalMissing`.
- **Maʼlum kamçilik (SQLite, 0.61.0 dan qolgan):** 0.60.3 yoki undan eski bazada registrning `type: uuid` ölçoviga qiymat
  katta harf bilan yozilgan bölsa, eski qoldiq topilmaydi. Bunday bazani hozirça yangilamang. Savdo va Korxonaga taʼsiri yöq.

**Ötkazilgan hujjat tahriri**

- **Tahrir bitta tranzaksiyada yoziladi.** Avval uçta alohida tranzaksiya edi: bekor qiliş, yangi mazmun, ötkaziş. Orada röyxat va
  hisobotlar hujjatni harakatsiz körardi, rad etilgan tahrir esa tannarxni özgartirişi mumkin edi: hujjat qayta ötkazilib,
  partiya bugungi qoldiqdan tanlanardi. Endi boşqalar faqat eski yoki faqat yangi holatni köradi. Rad etilgan, uzilgan yoki
  dastur öçirilgan paytdagi tahrirdan keyin harakatlar, tannarx va mazmun avvalgidek qoladi. Testlar: `TestEdit_FaultAtEveryStep`,
  `TestEdit_ProcessKilled`, `TestEdit_ReadersSeeWholeState`, `TestEdit_FIFO`.
- **Tahrir tezroq.** 1 / 10 / 100 qatorli hujjat, mediana: SQLite 7,0 -> 4,1, 10 -> 7,0, 41 -> 35 ms; PostgreSQL 8,0 -> 6,3,
  18 -> 9,8, 115 -> 45 ms.
- **Baza javobi yozuv paytida yöqolsa tahrirning yakuni aniqlanadi.** PostgreSQL'da bazadan söraladi. Aniqlab bölmasa hujjatni
  qayta oçib tekşiriş aytiladi, "yozilmadi" deyilmaydi. Testlar: `TestEdit_CommitReplyLost`, `TestEdit_CommitLate_SQLite`.
- **Tahrir xatosi hujjat holatini va keyingi qadamni aytadi** (4 tilda): yozilmadi, yozilgan-yozilmagani nomaʼlum, muddat tugadi,
  taşqi tasdiq yöq. Texnik matn «Batafsil» ostida. Test: `TestUI_EditErrorTexts`.

**API**

- Tahrir xatosining `info` qismida `commit`: `rolled_back` (503, yozilmagan, takrorlaş mumkin) yoki `unknown` (500, hujjatni qayta
  öqib tekşiring) va `edit`: `retry_or_unpost` yoki `unpost_first`. `info.unposted` olib taşlandi: tahrirdan keyin hujjat
  ötkazilmagan holda qolmaydi.

**Tuzatildi**

- **Bir xil sana-vaqtdagi keyingi hujjat ham ketma-ketlik belgisini qöyadi.** Kirim bilan bir lahzaga sotuv tuşsa, uning tannarxi
  eskirgani bilinmasdi. Test: `TestSequence_SameMomentLater`.
- **Bekor qiliş boşqa odam şu payt qayta ötkazgan hujjatning yangi harakatlariga tegmaydi:** 409 `stale_state` darhol qaytadi,
  ikki amal bir-birini kutib qolmaydi. Testlar: `TestUnpost_MovementsChanged`, `TestUnpost_LockOrder`.
- **Yangi PostgreSQL bazasida bir vaqtdagi birinçi ikki bekor qiliş xato bermaydi.** Biri "takror" xatosini olardi. Test:
  `TestUnpost_LogTableFirstUse`.
- **Hisoblar rejalari orasidagi mapping natijasini yoziş** pulda bitta ulaniş bölganda töxtab qolmaydi va ötkaziş bilan özaro
  kutişga tuşmaydi. Testlar: `TestMappingMaterialize_PoolOfOne`, `TestMappingMaterialize_LockOrder`.
- **Almaşuv xabarida sarlavha va jadval qismlari doim bitta versiyadan.** Xabar tuzilayotganda qoralama saqlansa, boşqa bazaga
  eski sarlavha bilan yangi qatorlar ketardi. Test: `TestExchange_OneVersion`.
- **Almaşuv xabarini qabul qiliş** pulda böş ulaniş bölmaganda töxtab qolmaydi. Test: `TestExchange_ImportPoolOfOne`.
- **Sozlamalar jadvalini tuziş birinçi sörovda uzilsa**, xato dastur qayta işga tuşgunça takrorlanmaydi. Test:
  `TestSettings_FirstUseCancelled`.
- Relizdagi `.sha256` fayllari LF bilan yoziladi: Linux'da `sha256sum -c` CRLF sabab faylni topmasdi. Test:
  `TestReleaseScript_SHA256File`.

**Maʼlum kamçiliklar** (`docs/irmoq_improvement_plan.md`, O33-O38)

- **PostgreSQL'da bir xil tovarni bir vaqtda köp odam tahrirlasa, tahrir sekinroq.** Ölçovda 8 işçi beşta tovarni töxtovsiz
  almaştirib tahrirladi: 8 soniyada 187-220 ta tahrir, 0.62.0 da 309-347 ta (taxminan 40% kam). Tovar almaşmasa farq yöq,
  SQLite'da tahrir tezroq.
- Mapping natijasi yozilayotganda manba hujjati tahrirlansa, nişon registrda eski summa qolişi mumkin (PostgreSQL, 0.62.0 da
  ham bor). Mapping'ni qayta yurgiziş tuzatadi. O33.
- `ledger_balances.<L>.list` ni öqiydigan skript: şu lahzada boşqa hujjat summani bir subkontodan ikkinçisiga köçirsa, provodka
  eski qoldiq böyiça yoziladi (0.62.0 da ham bor). O36.
- PostgreSQL bilan aloqa uzilmasdan jim qolsa, tahrir muddati qulfni boşatmaydi: şu qoldiqlar bilan işlaydigan boşqa amallar
  ulaniş yopilgunça kutadi. 0.62.0 da muddat umuman yöq edi. O34.
- Davr yopuvçi (`closes_period`) hujjat tahrirlanayotganda boşqa hujjatni ötkaziş 503 `busy` olişi mumkin: takrorlaş kifoya
  (0.63.0 da paydo böldi). O35.
- PostgreSQL'da `urn:uuid:...` körinişidagi qiymat bilan tahrir xato qaytaradi, hujjat özgarmaydi (0.63.0 da
  paydo böldi). O37.
- Bir xil sana-vaqtli hujjatlarda ketma-ketlik belgisi baʼzan keraksiz qöyiladi: ortiqça qayta ötkaziş, maʼlumot töğri
  (0.63.0 da paydo böldi). O38.

## 0.62.0 (2026-12-28)

**Yangilaşdan oldin**

- Kelişuvi şart bölgan (`require_for_post: true`) hujjatlardan kelişilgani yoki kelişuvga yuborilgani, lekin hali
  ötkazilmagani yangilangandan keyin qayta yuboriladi: eski kelişuvda u qaysi mazmunga berilgani yozilmagan.
- **Maʼlum kamçilik (SQLite, 0.61.0 dan qolgan):** 0.60.3 yoki undan eski bazada registrning `type: uuid` ölçoviga qiymat
  katta harf bilan yozilgan bölsa, eski qoldiq topilmaydi. Bunday bazani hozirça yangilamang. Havola (`ref`) ölçovlariga,
  Savdo va Korxonaga taʼsiri yöq.

**Xavfsizlik**

- **Kelişuv hujjatning kelişilgan mazmuniga bog'landi.** Avval kelişilgan hujjatni özgartirib, eski kelişuv bilan
  ötkaziş mumkin edi: ötkazilganini tahrirlab qayta ötkaziş, `/post` ga boşqa sana beriş, yuboriş yoki ötkaziş bilan bir
  paytdagi tahrir, bazalar almaşuvidan kelgan özgariş va töxtagan qayta ötkaziş navbatidagi tahrir orqali; bekor qiliş
  yozilmay qolsa ham eskisi amalda qolardi. Tasdiqlovçi oynasi oçiq turganda hujjat özgarib qayta yuborilsa, u körmagan
  mazmunni kelişardi. Endi yuborişda mazmunning izi olinadi (sarlavha, jadval qatorlari, sananing kuni) va har qarorda, har
  ötkazişda - ötkaziş tranzaksiyasi içida ham - aynan ötkazilayotgan versiya bilan soliştiriladi. Mos kelmasa 409
  `approval_changed`: «Hujjat tasdiqlangandan keyin özgargan, qayta yuboring» (4 tilda, hujjat formasidagi kelişuv kartasida
  ham). Testlar: `TestSQLite_ApprovalBound`, `TestIntegration_ApprovalBound`, `TestSQLite_ApprovalBoundLife`,
  `TestIntegration_ApprovalBoundLife`, `TestApprovalPrint`, `TestUI_ApprovalBound`.
- **Kelişuvi şart, ötkazilgan hujjatning mazmunini bir amalda almaştirib bölmaydi:** 409 `approval_posted`, hujjat eski
  mazmuni bilan ötkazilgan holda qoladi. Tartib: ötkazişni bekor qiliş, özgartiriş, qayta yuboriş. Mazmuni özgarmagan
  hujjat avvalgidek qayta ötadi.
- **0.61 dan qolgan qayta ötkaziş navbati rad etilgan tahrirni ötkazmaydi.** Bunday navbatda ötkazilgan mazmun yozilmagan.
  Hujjat navbatda turganda özgartirilib, qayta yuborilmagan, qaror kutayotgan yoki rad etilgan bölsa ham «Davom etiş» uni
  ötkazib yuborardi. Endi bunday hujjat kelişilgunça navbatda qoladi, sababi (`approval_required`) körinadi. Kelişuviga
  tegilmagan hujjat avvalgidek ötadi. Test: `TestApproval_OldQueue`.

**Jurnal va hujjat formasi**

- **Jurnalda qator menyusi.** Hujjatlar jurnalida ham öng tugma va "⋯" hujjat röyxatidagi menyuni oçadi: oçiş, ötkaziş yoki
  bekor qiliş, nusxa, bosma şakl, tarix, öçirişga belgilaş. Test: `TestUI_JournalRowMenu`.
- **Jurnalda `period: all`.** Davr maydonlari bor, lekin oçilganda böş: hamma hujjat körinadi (`day` da kun böş bölsa röyxat
  ham böş edi). Bu qiymat işlatilgan konfiguratsiya eski platformada oçilmaydi. Test: `TestLoad_JournalStatement`.
- **Hujjat formasi bloklari orasi boşqariladi.** Standart 16 px örniga 6 px. Boşqa qiymat (0-24 px): butun dastur uçun
  `app.yaml` `ui.form_gap` (Konfigurator, «Общие»), bitta hujjat uçun `form.gap` (forma dizayneri, «Отступ», jonli köriniş
  bilan). Testlar: `TestUI_DocumentFormGaps`, `TestLoad_FormGap`.
- Konfiguratorning jurnal muharririda davr röyxatiga "hamma kun" (`period: all`) qöşildi.
- **Forma dizaynerida Ctrl+Z va Ctrl+Y bloklar oralig'ini ham qaytaradi** («Отступ»), tuzilma özgarişlari bilan bir navbatda.
  Test: `TestUI_FormGapUndo`.

**API**

- `POST .../approval/decide` da ixtiyoriy `version` - qaror qiluvçi körib turgan hujjat versiyasi; boşqasi bölsa 409
  `stale_state`. Interfeys uni har doim yuboradi. `GET .../approval` javobida `changed` - hujjat kelişilgandan keyin özgargan.
- `POST .../post` da ixtiyoriy `group: true` (guruhlab ötkaziş): töxtagan qayta ötkaziş navbatidagi hujjat 409
  `repost_stopped` bilan rad etiladi. `POST /bulk-post` ham bunday hujjatlarga tegmaydi, ular `failed_list` da şu kod bilan.

**Tuzatildi**

- **0.61 da berilgan kelişuv hujjatni özgarişsiz saqlaşda yöqolmaydi.** Eski kelişuvda mazmun yozilmagani uçun uni qayta
  saqlaş, sörov tilidagi `UPDATE`, özgarişsiz qayta ötkaziş va almaşuv - hammasi bekor qilardi. Endi yozişdan oldin hujjatning
  hozirgi mazmuni eslab qolinadi: özgarmasa kelişuv qoladi, özgarsa bekor böladi va «özgargan» deb aytiladi. Bu kelişuvi
  ixtiyoriy, ötkazilgan yoki töxtagan navbatdagi hujjatlarga tegişli; kelişuvi şart qoralama yuqorida aytilganidek qayta
  yuboriladi. Test: `TestApproval_OldKept`.
- **Tahrirlanayotgan ötkazilgan hujjat jimgina qoralamada qolmaydi.** Ötkazilgan hujjatni saqlaş uç qadam: eski
  harakatlarni oliş, yangi mazmunni yoziş, ötkaziş. Birinçisidan keyin sahifa yopilsa, aloqa uzilsa yoki dastur öçirilsa,
  hujjat ötkazilmagan holda qolar va bu heç qayerda körinmasdi. Endi amal sörov uzilsa ham oxirigaça boradi; dastur
  majburan öçirilgan bölsa, keyingi işga tuşişda hujjat ötkazilgan mazmuniga qaytadi; baza vaqtinça javob bermasa, u qaytgaç
  özi tiklanadi. Tiklab bölmasa (masalan qoldiqni boşqa hujjat işlatgan) hujjat sababi bilan «Ketma-ketlikni tiklaş»
  sahifasidagi navbatga tuşadi. Testlar: `TestEditInterrupted`, `TestRun_RestoresInterruptedEdit`.
- **Töxtagan «Sanagaça» qayta ötkazişni davom ettiriş qoldiqni jimgina manfiyga tuşirmaydi.** Navbat turganda hujjat
  keyingi oyga köçirilsa yoki summasi oşirilsa, «Davom etiş» uni eski sanasida yoki belgilangan davrdan taşqarida ötkazar,
  qoldiqni esa faqat davr oxirigaça tekşirardi. Endi davrdan keyinga köçgan hujjat navbatda qoladi va sababi aytiladi
  (`repost_beyond`, 4 tilda); davrni şu sahifaning özida uzaytirib davom etiş mumkin (API: `{"continue": true, "to":
  "2026-02-28"}`, böş `to` - oxirigaça; qisqartiriş - 400). Oxirida qoldiq keyingi hujjatlar bilan birga ham tekşiriladi:
  uni manfiyga tuşirgan hujjat sababi bilan navbatga qaytadi. `GET /repost` javobida administrator uçun `to` -
  töxtagan navbat çegarasi. Testlar: `TestRepostToDate_Stopped`, `TestUI_RepostExtend`.
- **Ataylab bekor qilingan hujjatni eski navbat qayta ötkazib yubormaydi.** Qayta ötkaziş töxtab, foydalanuvçi hujjatni
  özi ötkazgan, keyin esa bekor qilgan bölsa, u yana navbatda sanalar va tungi reglament işi uni jimgina ötkazib
  qöyardi. Endi bekor qiliş, öçirişga belgilaş va almaşuv orqali kelgan bekor qiliş hujjatni navbatdan çiqaradi: u oddiy
  qoralama, uni faqat foydalanuvçi ötkazadi. Sörov tilidagi `DELETE` ham formadagi belgilaş bilan bir xil: hujjatni navbatdan
  çiqaradi, tahrirlanayotgan hujjat bölsa 409 `document_busy` qaytaradi. Testlar: `TestRepostQueue_Settled`,
  `TestRepostQueue_SettledAtSource`.
- **Qayta ötkaziş navbati töxtaganda xodim sababini köradi.** Avval faqat administratorga aytilardi: xodim sotuvni ötkaza
  olmay, "qoldiq yetmaydi" degan xabarni körar, sababi esa vaqtinça bekor qilingan kirimlar edi. Endi hamma sahifada
  «Qayta ötkaziş navbati töxtagan ... Administratorga murojaat qiling» turadi, qoldiq yetmagani haqidagi xabarda ham şu
  aytiladi (4 tilda); administratorga «Ketma-ketlikni tiklaş» sahifasiga havola beriladi. Röyxatda tanlab ötkaziş va davr
  böyiça ötkaziş navbatdagi hujjatlarni ötkazmaydi: ular navbat tartibida ötişi kerak. Testlar:
  `TestRepostStopped_GroupPost`, `TestUI_RepostStopped`.
- **Almaşuv yarmida uzilsa ham hujjat jimgina qoralamada qolmaydi.** Xabarni qabul qilişda ötkazilgan hujjatlar vaqtinça
  bekor qilinadi. Şu paytda aloqa uzilsa, baza javob bermasa yoki dastur öçirilsa, ular ötkazilmagan qolardi, xabarni qayta
  yuboriş ham yordam bermasdi. Endi boşlangan xabar sörov uzilsa ham oxirigaça qöllanadi. Dastur öçirilgan bölsa,
  hujjatlar işga tuşişda ötkaziladi: xabar yozilmay qolgan bölsa eski mazmuni bilan, yozilgan bölsa yangisi bilan. Şu
  bazada ötkazilgan hujjat yangi mazmuni bilan ötmasa, sababi bilan «Ketma-ketlikni tiklaş» sahifasidagi navbatga tuşadi.
  Testlar: `TestExchangeInterrupted`, `TestExchangeInterrupted_Approval`, `TestExchangeInterrupted_DatabaseDown`.
- **Almaşuv qabul qilinayotgan hujjatni şu payt boşqa odam özgartira olmaydi.** Avval xodim xabar yozilgaç saqlagan mazmun
  manbada ötkazilgani uçun şu yerda ham ötib ketardi, kelişuvsiz ham. Endi hujjat ötkazilgunça tahrirdagidek band: saqlaş 409
  `document_busy` qaytaradi, oçiş esa tugaşini kutadi va "qoralama" holatini körsatmaydi. Testlar:
  `TestExchange_EditDuringImport`, `TestDocumentGet_EditStartsMeanwhile`.
- **Baza qaytgaç boşlanadigan tiklaş qulf band bölsa unutilmaydi.** Baza javob bermay turganda hujjatni fonda tiklaş kerak
  bölsa-yu, şu lahzada qayta ötkaziş boşlangan bölsa, tiklaş boşlanmas va hujjat keyingi davriy tekşiruvgaça (15 daqiqagaça)
  qoralamada qolardi. Endi qulf boşaşi kutiladi. Test: `TestRestoreInBackground_Busy`.
- **Tahrirlanayotgan ötkazilgan hujjatga boşqa odam yozgani jimgina qöşilib ketmaydi.** Hujjat vaqtinça bekor bölib turgan lahzada
  sörov tilidagi `UPDATE` yoki şu bazadagi ikkinçi server yozgan qiymat tahrir bilan birga ötib ketardi. Endi `UPDATE` ham
  `DELETE` kabi 409 `document_busy` (qayta ötkaziş ketayotganda `repost_running`) oladi. Ikkinçi server yozgan bölsa tahrir
  409 qaytaradi, u yozgani saqlanadi va hujjat sababi bilan «Ketma-ketlikni tiklaş» sahifasidagi navbatga tuşadi. Test:
  `TestEdit_ChangedMeanwhile`.
- **Ötkazilgan hujjat qoralama bölib oçilmaydi.** Hujjat oçilayotgan lahzada boşqa odamning tahriri boşlanib tugasa, oraliq
  holat körinardi. Endi u qayta öqiladi, sarlavha va jadval qismlari doim bitta holatdan. Testlar:
  `TestDocumentGet_EditDuringRead`, `TestDocumentGet_OneState`.
- **Almaşuv, guruhlab ötkaziş va qayta ötkaziş bir vaqtga töğri kelsa dastur qotib qolmaydi.** Uçalasi bir-birini kutib,
  dastur qayta işga tuşirilgunça ötkaziş işlamasdi. Test: `TestLockOrder_BulkPostExchangeRepost`.
- **Işlov va 1C sinxronlaşi yaratgan hujjat aloqa uzilsa ham ötkaziladi.** Hujjat yaratilib, ötkazişdan oldin sahifa yopilsa, u
  ogohlantirişsiz qoralamada qolar, keyingi 1C sinxronlaşi esa uni "avval olingan" deb ötkazmasdi. Endi yoziş boşlangan
  bölsa amal oxirigaça boradi. Testlar: `TestCreatePost_Processor`, `TestCreatePost_OneCSync`.
- **Uzilgan amalni tiklaş xodimning keyin yozganini almaştirmaydi.** Bitta PostgreSQL bazada ikki server işlab, biri tahrir
  ortasida öçsa, ikkinçisidagi xodim hujjatga yozganini keyingi işga tuşiş eski mazmun bilan almaştirar, almaşuvdan kelgan
  hujjatda esa uni kelişuvsiz ötkazib yuborardi. Endi özgartirilgan hujjat qanday bölsa şunday qoladi va sababi bilan
  «Ketma-ketlikni tiklaş» sahifasidagi navbatga tuşadi (`restore_changed`, 4 tilda), kelişuvi şart bölsa kelişuv soraladi.
  Ataylab bekor qilingani yoki öçirişga belgilangani qayta ötkazilmaydi. Öçgan server qoldirgan hujjatni işlab turgani
  10-15 daqiqada özi tiklaydi. Testlar: `TestUnposted_ChangedMeanwhile`, `TestUnposted_AcceptedChanged`.
- **Baza javobi aynan yozuv paytida yöqolsa ham hujjat jimgina qoralamada qolmaydi.** Bekor qiliş bazada bajarilib, javobi
  yetib kelmasa, dastur "heç narsa özgarmagan" deb hisoblar, hujjat esa ötkazilmagan holda qolardi. Endi dastur bazadan
  haqiqatan nima yozilganini aniqlaydi va hujjatni ötkazilgan holatiga qaytaradi; almaşuvda ham şunday. Baza hali javob
  bermayotgan bölsa hujjat band turadi, baza qaytgaç özi tiklanadi. Test: `TestUnposted_LostCommit`.
- **Vaqtinça bekor qilingan hujjat boşqa bazaga qoralama bölib ketmaydi.** Qayta ötkaziş navbati töxtab turganda yoki hujjat
  tahrirlanayotganda almaşuv yurgizilsa, u boşqa bazada ham ötkazişdan çiqib qolardi. Testlar: `TestExchange_QueueStopped`,
  `TestExchange_QueueStoppedApproval`, `TestExchange_EditInProgress`.
- **Almaşuv xabari tuzilayotganda tugagan tahrir ham hujjatni qoralama qilib yubormaydi.** Tahrir hujjat öqilayotgan lahzada
  boşlanib tugasa, boşqa bazaga oraliq holat ketar va hujjat u yerda keyingi xabargaça ötkazilmagan turardi. Töliq xabarda
  ham, oddiyida ham tuzatildi. Test: `TestExchange_EditDuringExport`.
- Almaşuvda jadval qismi yöq hujjat özgarmagan bölsa ham har töliq xabarda bekor qilinib, qayta ötkazilardi; endi unga
  tegilmaydi.
- Hujjat formasining öng panelida kelişuv jadvali panelni kengaytirib, tugmalar va matnni çetga surib yubormaydi.
- **Jurnalda öçirişga belgilangan hujjat yöqolmaydi.** Avval belgilangan hujjat jurnaldan tuşib qolardi. Endi hujjat
  röyxatidagidek: qator çizilgan va ✕ belgisi bilan joyida qoladi, menyuda belgini olib taşlaş bor. «Belgilanganlarni
  körsatiş» tanlovi jurnallarda ham bor va hujjat röyxati bilan bitta sozlama. Test: `TestUI_JournalMarkedRow`.
- **Qator menyusidagi «Nusxa» böş forma oçmaydi.** Forma ikki marta çizilardi va ikkinçisi töldirilgan qiymatlarsiz
  çiqardi - hujjat röyxatida ham, jurnalda ham. Test: `TestUI_RowMenuCopy`.
- **Jurnal sahifalarida hujjat yöqolmaydi va takrorlanmaydi.** Butun va kasr soniyali sanalar aralaş bölsa, brauzer ularni
  serverdan boşqa tartibda qöyardi. Test: `TestUI_JournalPagesFractionalSeconds`.
- **«Gaça» sanasi kunning oxirgi soniyasini töliq oladi.** 23:59:59.5 dagi hujjat jurnalda, uning jamida va hujjat röyxatida
  çiqmasdi. API'da yangi qatʼiy çegara: röyxatlarda `maydon__before`, registr aylanmalarida `before`; `__to` va `to`
  avvalgidek. Testlar: `TestUI_JournalLastSecondOfDay`, `TestSQLite_StrictUpperBound`, `TestIntegration_StrictUpperBound`.
- **Forma dizayneri saqlaş paytida qilingan özgarişni saqlangan deb körsatmaydi.** Test: `TestUI_FormSaveLateReply`.
- **Faqat bloklar oralig'ini saqlaş eski forma tuzilmasini özgartirmaydi.** `form.groups` va izohlar faylda qoladi. Tuzilma
  özgarganda ham vkladkalar soni va tartibi eskisidek: sahifasiz guruhlar bitta birinçi vkladkada (avval har biri alohida
  «Asosiy» bölardi). Testlar: `TestUI_FormGapKeepsOldTabs`, `TestConfiguratorForm_GapOnly`.
- **Bloklar oralig'i tor ekranda va ixçam körinişda ham bir xil**: öng panel tepaga ötganda va vkladka içidagi kartalarda ham
  tanlangan qiymat işlaydi (avval 8 px qolardi). Test: `TestUI_DocumentFormGapsNarrow`.
- Konfiguratorning jurnal muharririda böş davr tanlovi endi «davr filtrisiz» deb ataladi: u sana maydonlarini yaşiradi.
  `period` qiymatlari `docs/schema_keys.md` da. Test: `TestUI_JournalPeriodNames`.
- **Jurnal noutbuk ekraniga (1366 px) sig'adi.** Oxirgi summa ustunlari "⋯" ostida qolardi va yonga suriş kerak edi. Endi uzun
  matn keyingi qatorga ötadi, sana, raqam va summa bölinmaydi. Segoe UI şrifti yöq kompyuterda (masalan, Linux) harflar kengroq:
  şuning uçun 1440 px gaça ekranda jurnal matni 13 px va biroz ziçroq. Test: `TestUI_JournalFitsLaptop` (ikkala şrift).
- **«Qayta ötkaziş navbati töxtagan, N ta hujjat» eslatmasi qator menyusidan keyin ham yangilanadi.** Navbatdagi hujjat
  jurnal yoki röyxatdan öçirişga belgilansa yoki ötkazilsa, son boşqa sahifaga ötgunça eski turardi. Test:
  `TestUI_JournalApprovalAndQueue`.

## 0.61.0 (2026-12-28)

**Yangilaşdan oldin**

- `irmoq check` va `irmoq test` ni yurgizing: tekşiruv qattiqlaşdi, avval jim ötgan xato endi körinadi.
- Kiriş (foydalanuvçilar) yoqilmasdan oldin ulangan xodimlarning Telegram çati qaytadan ulanadi.
- Taşqi dasturlar manzildagi (URL) qiymatlarni kodlab yuborsin: notöğri kodlangan sörov endi 400.
- **Maʼlum kamçilik (SQLite):** registrda `type: uuid` ölçovi bor va unga qiymat katta harf bilan yozilgan bölsa, eski
  qoldiq topilmaydi. Bunday bazani hozirça yangilamang. Havola (`ref`) ölçovlariga, Savdo va Korxonaga taʼsiri yöq.

**Xavfsizlik**

- **Öçirilgan foydalanuvçining kirişi qaytmaydi.** Avval foydalanuvçi öçirilib, keyin şu nom bilan yangisi yaratilsa, eskisining
  API tokeni, oçiq sessiyasi va Telegram bog'lanişi yangi foydalanuvçi huquqi bilan yana işlardi. Endi ular foydalanuvçi
  bilan birga öçadi; eski versiyadan qolganlari yangi foydalanuvçi yaratilayotganda tozalanadi.
  Test: `TestSQLite_DeletedUserAccessNotRevived`.
- **Yaşirin maydonni filtr orqali bilib bölmaydi.** Rolda `hidden_fields` bilan yaşirilgan maydon javobda yöq edi, lekin
  `?price=777.77` kabi filtr yozuv topilişi yoki topilmasligi bilan qiymatni taxmin qilişga imkon berardi. Endi
  maʼlumotnoma, hujjat (sanagiçlari ham) va maʼlumot registri röyxatida yaşirin maydon böyiça filtr, oraliq va saralaş - 403;
  qidiruv va `order_by` uni hisobga olmaydi. **Diqqat:** sxemadagi `choice_filter` yoki jurnal `where:` şu rolga yaşirin
  maydonga tayansa, ular ham endi 403 beradi. Testlar: `TestSQLite_HiddenFieldFilters`, `TestIntegration_HiddenFieldFilters`.
- **Jadval qismini fayl yoki buferdan töldiriş foydalanuvçining öz huquqi bilan işlaydi.** `import-rows` havolani nomi yoki
  kodi böyiça butun maʼlumotnomadan qidirardi: uni öqişga ruxsati yöq yoki faqat öz qatorlarini köradigan (`row_access`) odam
  boşqa yozuvning borligini va `id` sini bilib olardi, yaşirin maydon qiymati böyiça ham. Endi bular «topilmadi»; hisoblar
  rejasi va import'ning boşqa turlarida ham şunday. Testlar: `TestSQLite_ImportRowsAccess`, `TestIntegration_ImportRowsAccess`.
- **Yetişmovçilik xatosining matnida yopiq maʼlumot yöq.** Javobdagi `info` huquq böyiça filtrlanardi, `error` matnida esa
  foydalanuvçi öqiy olmaydigan registr nomi, begona qatorlarning ölçovlari va qoldig'i qolardi. Endi bir qismi yopiq bölsa
  `error` ham faqat köradiganlaridan tuziladi; hammasini köradigan odamga matn özgarmagan, töliq matn administrator uçun
  xatolar jurnalida. Test: `TestShortages_ManyRegistersAndKeys`.
- Skript sörovi paytida konfiguratsiya qayta yuklansa, qatorlari çeklangan (`row_access`) foydalanuvçida 500 çiqişi mumkin
  edi. Test: `TestRowScopes_SchemaReload`.
- **Çop şakli va Excel fayllari yopiq nomni körsatmaydi.** Foydalanuvçi öqiy olmaydigan maʼlumotnoma, hujjat yoki hisob,
  uning doirasidan (`row_access`) taşqaridagi yozuv va yaşirin nom maydoni ekranda yopiq edi, lekin çop şaklida, röyxat va
  hisobotning Excel faylida nomi çiqardi. Endi çop şaklida joyi böş, Excel'da ekrandagi kabi «…» va id oxiri.
  Testlar: `TestSQLite_RefLabelAccess`, `TestIntegration_RefLabelAccess`.
- **Oçiq turgan jonli oqim huquq bilan birga yopiladi.** Röyxatlarni jonli yangilab turadigan ulaniş (`/api/v1/events`) huquqni
  faqat oçilganda tekşirardi: foydalanuvçi öçirilsa, töxtatilsa, çiqsa, paroli almaşsa yoki roli toraysa ham unga hodisa va
  bildirişnomalar kelaverardi. Endi bunday özgarişda ulaniş darhol uziladi; huquqi qolgan foydalanuvçi brauzeri özi qayta
  ulanadi. Test: `TestSQLite_LiveStreamRevoked`.
- **Fon işi va Excel eksporti hisobga tegişli, nomiga emas.** Fayl egasi login matni böyiça, katta-kiçik harfni farqlamay
  tanirdi: `ali` ning eksportini `Ali` ham, `ali` öçirilgandan keyin şu nom bilan yaratilgan yangi foydalanuvçi ham yuklab
  olardi. Endi har hisobning qayta işlatilmaydigan belgisi bor (`auth.json` da `id`). Eksportdan keyin egasining huquqi
  özgarsa eski fayl bekor böladi, hisobot qayta eksport qilinadi. Test: `TestSQLite_BackgroundJobOwner`.
- **Yoziş skripti yozuvni foydalanuvçi doirasidan çiqara olmaydi.** Qatorlari çeklangan (`row_access`) foydalanuvçi elementni
  yoki hujjatni özgartirganda doira `before_write` dan oldin tekşirilardi; skriptdagi `set(...)` masalan hududni almaştirsa,
  yozuv begona doiraga ötib saqlanardi. Endi saqlanadigan yakuniy holat ham tekşiriladi (403). Ötkazilgan hujjatni
  qayta ötkazişda (`/repost`) joriy hujjat ham yoziş doirasida bölişi şart: «ötkazilganni özgartiriş» va «yoziş» huquqi
  ikki roldan kelsa, begona hujjatni öziniki qilib olsa bölardi.
  Testlar: `TestSQLite_RowAccessFinalState`, `TestIntegration_RowAccessFinalState`.
- **Özgarişlar tarixi begona holatni körsatmaydi.** Qatorlari çeklangan foydalanuvçi hozir öz doirasidagi yozuvning tarixini
  oçsa, yozuv ilgari boşqa doirada bölgan paytdagi nusxalari ham çiqardi, keyingi nusxada esa «eski qiymat» sifatida. Endi
  doira har nusxaga öşa nusxaning maydonlari böyiça qöllanadi: yopig'i röyxatda yöq va raqami böyiça ham oçilmaydi, undan
  keyingisi töliq holat bilan, «eski qiymat» siz beriladi. Testlar: `TestSQLite_VersionsRowAccess`, `TestIntegration_VersionsRowAccess`.
- **Parol almaşayotgan paytda eski parol bilan boşlangan kiriş sessiya olmaydi.** Parol tekşiruvi bir lahza davom etadi; şu
  orada parol almaşsa, hisob töxtatilsa, qayta yaratilsa yoki ikki bosqiçli kiriş tiklansa, eski sessiyalar öçardi, tekşiruvi
  tugagan kiriş esa yangi sessiya olib, işlayverardi. Endi sessiya berişdan oldin hisob qayta tekşiriladi va sessiya öşa
  kiriş maʼlumotiga bog'lanadi: `auth.json` qölda özgartirilsa ham eski parol sessiyasi yaroqsiz.
  Test: `TestSQLite_LoginDuringCredentialChange`.
- **Parol qöyilmagan paytda oçilgan sessiya keyin administrator bölib qolmaydi.** Kiriş hali yoqilmagan dasturda `auth/login`
  sessiyani «admin» nomiga berardi: birinçi foydalanuvçi ham «admin» deb nomlansa, bu sessiya parolsiz uning huquqi
  bilan işlardi. Launçerda ham şunday edi. Testlar: `TestSQLite_OpenModeSessionEnds`, `TestLauncherOpenSessionEndsAfterSetup`.
- **Şaxsiy diagramma va dashbord hisobga tegişli.** Dasturda yasalgan (`shared` emas) BI obyekti egasini login matni böyiça
  tanirdi: foydalanuvçi öçirilib, şu nom bilan boşqasi yaratilsa, yangisi eskisining şaxsiy diagrammalarini körar, özgartirar
  va öçira olardi. Endi egasi - hisob; öçirilgan hisobnikini faqat administrator köradi.
  Testlar: `TestSQLite_BIObjectAccount`, `TestIntegration_BIObjectAccount`.
- **Kelişuv natijasi faqat uni yuborgan hisobga boradi.** Natija haqidagi jonli xabar login matni böyiça, katta-kiçik harfni
  farqlamay yuborilardi: `ali` ning hujjati haqida `Ali` ham, `ali` öçirilgandan keyin şu nom bilan yaratilgan yangi odam ham
  bilardi. Testlar: `TestSQLite_ApprovalAccount`, `TestIntegration_ApprovalAccount`.
- **Bildirişnoma login matniga emas, hisobga boradi.** `notify("ali", ...)` va `telegram.send` da login katta-kiçik harfni
  farqlamay soliştirilardi: xabarni `Ali` ham olardi. Endi login kirişdagi kabi aynan yozilişi kerak. Xodimlar botiga ulangan
  Telegram çati ham hisobga bog'lanadi: nomi boşqa odamga berilgan hisobning çati na xabar, na huquq oladi. **Töxtatilgan
  foydalanuvçiga Telegram xabarlari ketaverardi** (`notify`, `telegram.send`, ommaviy yuboriş) - endi ketmaydi, qayta yoqilsa
  yana keladi. **Diqqat:** kiriş (foydalanuvçilar) yoqilmasdan oldin ulangan xodim çati kiriş yoqilgaç qaytadan ulanadi.
  Testlar: `TestSQLite_NotifyAccount`, `TestSQLite_TelegramAccount`.
- **Yoyma (pivot) hisobot sarlavhasi ham yopiq nomni körsatmaydi.** Maʼlumotnoma qiymatlari ustunga yoyilganda nomi huquq
  tekşirilmasdan maʼlumotnomadan olinardi: uni öqiy olmaydigan, qatori doirasidan taşqarida (`row_access`) yoki nom maydoni
  yaşirin foydalanuvçi nomni ustun sarlavhasida körardi (ekran, CSV va Excel). Endi sarlavha ham katakdagi qoida bilan: yopiq
  nom örnida «…» va id oxiri. Hujjat va hisob böyiça yoyganda sarlavhada id örniga raqam va hisob nomi çiqadi.
  Testlar: `TestSQLite_RefLabelAccess`, `TestIntegration_RefLabelAccess`.
- **Xato matni yopiq maʼlumotni hamma joyda yaşiradi.** Oldingi tuzatiş faqat xato javobining özida edi. Işlov yaratgan hujjat
  ötmasa natijadagi `post_error` da (oddiy va fon işida), 1C'dan hujjatlarni sinxronlaş natijasida, import qatorida va SI amali
  xatosida (Telegram'da ham) foydalanuvçi öqiy olmaydigan registr nomi, begona qator ölçovlari va qoldiq soni qolardi. Endi
  ular ham foydalanuvçining huquqi bilan tuziladi. Matnda boşqa yopiq obyekt yoki maydon nomi bölsa (`restricted: true`)
  `error` örnida umumiy matn va kod beriladi, `reject` dagi `detail` ham şunday; töliq matn administrator uçun xatolar
  jurnalida. Test: `TestErrorText_NoClosedDetails`.
- **Huquq toraygandan keyin eski fon işining natijasi körinmaydi.** Oldin faqat eksport fayli bekor bölardi, işlovning
  natijasi, xato tafsiloti va skriptning holat matni esa eski huquq bilan yiğilgan holda `/background` da qolardi. Endi
  egasining roli, uning tarkibi yoki atributi özgarsa unga işning faqat holati beriladi; administratorga hammasi oçiq.
  Test: `TestSQLite_BackgroundResultAfterRightsChange`.
- **Launcher parol fayli buzilsa oçilib ketmaydi.** `launcher_auth.json` ni öqib bölmasa yoki u yarim yozilgan bölsa,
  launcher buni «parol qöyilmagan» deb qabul qilardi: himoyalangan amallar parolsiz işlardi, istagan odam yangi parol ham
  qöyib olardi. Endi bunday holatda kiriş, parol qöyiş va hamma amallar yopiq, sababi aytiladi; fayl yöq bölsagina parolsiz
  işlaydi. Parol fayli bir harakatda almaştiriladi. Testlar: `TestLauncherBrokenAuthFileStaysClosed`,
  `TestLauncherAuthFileWrittenAtomically`.
- **Amal ruxsat tekşirilgan versiyada bajariladi.** Marşrut hujjatni ruxsat uçun bir marta, amalning özi keyin yana öqirdi:
  orada hujjat boşqa hududga ötkazilsa, çeklangan foydalanuvçi begona hujjatni ötkazar, bekor qilar, saqlar, belgilar yoki
  bosqiçini özgartirar edi. Endi doira aynan yoziladigan versiyada qayta tekşiriladi (`topilmadi`, 404); maʼlumotnomani
  saqlaş va belgilaş, kelişuv va taşqi tizimga sörov ham şunday. Test: `TestSQLite_RowMovedBeforeAction`.
- **Yoziş javobida yaşirin maydon yöq.** Maʼlumotnoma elementini öçirişga belgilaş javobida yozuv butunlay qaytardi va
  `hidden_fields` dagi qiymat (masalan tannarx) körinardi; öqişda u yaşirilgan edi. Test: `TestSQLite_HiddenFieldsInWriteResponse`.
- **1C'dan tanlaş oynasi begona hujjatni oçmaydi.** 1C hujjati oldin olingan bölsa röyxat va qoralama uning id'si, raqami va
  holatini berardi - boşqa hududniki bölsa ham. Endi çeklangan foydalanuvçi faqat "olingan" belgisini köradi. Test:
  `TestOneCChoices_ClosedDocument`.
- **Amallar tarixi hodisa paytidagi hudud böyiça.** Boşqa hududdan berilgan hujjatning tarixida u begona bölgan paytdagi
  bosqiçlar, ötkaziş sanasi va kim nima qilgani körinardi; butunlay öçirilgan begona yozuvniki ham. Endi har hodisa bilan
  öşa paytdagi doira saqlanadi (`irmoq_events.scope`, eski bazaga ustun özi qöşiladi) va begonasi körinmaydi. Oldingi
  versiyada yozilgan hodisaning doirasi nomaʼlum: çeklangan rol uni tafsilotsiz köradi. Test: `TestHistory_RowAccess`.
- **Taşqi tizim natijasi ham yaşirin maydon böyiça.** `post_external` natijasi yoziladigan maydon foydalanuvçidan
  yaşirin bölsa ham `/external` holatida, `/external/finish` javobida va amallar tarixida körinardi. Test:
  `TestExternalResult_HiddenField`.
- **Parol saqlanmasa joriy sessiya uzilmaydi.** `auth.json` yozilmay (disk töla, ruxsat yöq) parolni almaştiriş ikki marta
  muvaffaqiyatsiz bölsa, foydalanuvçi eski parol amalda bölsa ham tizimdan çiqib qolardi. Endi sessiya diskda qolgan
  parolga qaytariladi. Test: `TestPasswordSaveFails_SessionStays`.
- **Bekor qilingan kiriş turib qolgan jonli yozuvni ham uzadi.** Hodisani öqimayotgan mijozga yozuv tarmoq buferi tölgaç
  çeksiz kutardi: foydalanuvçi çiqsa yoki öçirilsa ham oqim yopilmas, mijoz keyin öqiy boşlasa oldingi hodisalarni olardi.
  Endi bitta yozuvga 10 soniya beriladi, kiriş bekor bölsa esa ketayotgan yozuv darhol uziladi. Öqib turgan mijozning
  oqimi avvalgidek toza tugaydi. Test: `TestSQLite_LiveStreamSlowClient`.
- **"Hozir falonçi tahrirlamoqda" belgisi vaqtidan oldin öçmaydi.** Bitta yorliqning ikki oqimi ikki kiriş bilan oçiq
  turganda, biri bekor qilinsa ikkinçisi uçun ham belgi öçib ketardi va hamkasbi ogohlantiriş olmasdi. Endi belgi şu
  yorliqning oxirgi yaroqli oqimi yopilganda öçadi. Test: `TestSQLite_EditingSecondStream`.

**Hisoblanadigan maydon**

- **Formulada nolga böliş hujjatni saqlatmay qöymaydi.** `formula: "amount / months"` da `months` hali kiritilmagan bölsa,
  hujjat umuman saqlanmasdi. Endi maydon ixtiyoriy (`optional: true`) bölsa böş qoladi, keyingi formulada va jamida nol
  hisoblanadi; majburiy bölsa saqlaş rad etiladi va qaysi maydon ekani aytiladi (`info.field`, `reason: div_by_zero`).
  Buning uçun hisoblanadigan maydonga `optional: true` qöyiş mumkin böldi (avval sxema xatosi edi). Formada (`/compute`)
  bitta bölinmagan maydon qolgan hisobni töxtatmaydi.
  Testlar: `TestSQLite_FormulaDivByZero`, `TestIntegration_FormulaDivByZero`, `TestSQLite_FormulaDivByZeroAPI`.

**PostgreSQL**

- **Yangi PostgreSQL bazasida boşlang'iç yozuvlar yaratiladi.** `irmoqapi -backend postgres -apply-ddl` konfiguratsiyaning
  `migrations:` skriptlarini bajarmasdi (SQLite'da bajarardi): Savdo'da asosiy taşkilot va narx turi bölmagani uçun ular
  qölda kiritilguniça hujjat ötmasdi. Avvalroq yaratilgan PostgreSQL bazasi özgarmaydi: taşkilot va konstantalar qölda
  kiritiladi. Testlar: `TestRun_ApplyDDL_RunsMigrations`, `TestRun_ApplyDDL_SavdoInitialRecords`.
- **Buzuq belgi «bazada kutilmagan xato» bermaydi.** Manzildagi `id` da, filtr yoki qidiruvda 0 kodli (NUL) yoki buzuq
  UTF-8 belgi bölsa, PostgreSQL'da 500 çiqardi, SQLite'da esa 404 yoki böş röyxat. Endi ikkalasida 400 va sababi.
  Notöğri kodlangan parametr (`?title=%zz`, ajratilmagan `;`) ham 400: avval u jim taşlab yuborilib, filtr hisobga
  olinmagan töliq röyxat qaytardi. **Diqqat:** taşqi dastur sörovlarida qiymat URL kodlangan bölişi şart.
  Testlar: `TestSQLite_BrokenTextInURL`, `TestIntegration_BrokenTextInURL`.

**Qoldiq nazorati**

- **Hamma yetişmovçilik bitta xabarda.** Hujjat qoldiq yetmagani uçun ötmasa, avval faqat birinçi tovar körinardi:
  tuzatib qayta ötkazgandan keyin ikkinçisi çiqardi. Endi `non_negative` registrlardagi hamma yetmagan qator birdan
  körsatiladi (ekranda 10 tagaça, qolgani «yana N ta»), guruh bölib ötkazişda va ötkazişni bekor qilişda ham. API:
  `info.shortages` (100 tagaça) va `info.shortages_total`; `info.shortage`, `error` va `code` (`insufficient_stock`)
  avvalgidek.
- **Qoldiqlar bitta sörovda öqiladi.** Avval har kalit (tovar, ombor) alohida sörov edi. Endi 200 tagaça kalit bitta
  sörovda. Ölçov (SQLite, 100 000 harakat, 300 kalit): jamlanmali registrda 29,5 ms örniga 11,8 ms, jamlanmasiz
  registrda 40,7 ms örniga 21,1 ms. Baza alohida serverda bölsa tarmoq kutişi ham kamayadi.

- **`A` va `a` partiyalari manfiy qoldiq tekşiruvida aralaşmaydi.** Matn ölçovida katta-kiçik harf farqi yöqolib, bitta
  hujjatda `A` va `a` dan çiqim bölsa `a` ning minusi `A` qoldig'i bilan yopilardi va hujjat ötib ketardi. Endi matn qanday
  yozilgan bölsa şunday kalit; UUID va havola esa avvalgidek harfga boğliq emas. Kalit bitta joyda tuziladi
  (`storage.RegisterKeys`): qulf, tekşiruv, qoldiq sörovi va harakatning özi uçun. Yöl-yölakay: bitta UUID ikki xil yozilsa
  SQLite qoldiqni ikkiga bölardi, PostgreSQL jamlanmali registrda xato berardi. Testlar: `TestRegisterKey_*`,
  `TestRegisterKeys_CaseByType`.
- **Vaqt ölçovli qoldiqda parallel ikki çiqim (PostgreSQL).** Partiya vaqti ikki xil yozilsa (`...T00:00:00Z` va
  `...T05:00:00+05:00`, yoki farqi mikrosekunddan kiçik), baza uni bitta kalit deb bilardi, qulf esa ikkita bölardi:
  bir vaqtda ötkazilgan ikki hujjat qoldiqni manfiyga tuşirişi mumkin edi. Endi vaqt ham `storage.RegisterKeys` da bitta
  körinişga (UTC, bazaning aniqligi) keltiriladi. Mintaqasiz yozuv (`2026-05-01`) ikkala bazada UTC deb öqiladi (avval SQLite
  rad etardi, PostgreSQL server mintaqasini olardi); boşqa yozuv (`May 1 2026`) ikkalasida rad etiladi. Testlar:
  `TestRegisterKey_SameTimeOneLock`, `TestRegisterKey_TimePrecisionOfBase`, `TestRegisterKeys_TimeForms`.
- **Bir-biriga juda yaqin vaqtli ikki partiya aralaşmaydi (SQLite).** Partiya vaqtlari 100 nanosekundga farq qilsa,
  qoldiq tekşiruvi vaqtni mikrosekundgaça yaxlitlab ikkinçi partiyaga birinçisining qoldig'ini olar edi va hujjat uni -2
  ga tuşirib ötib ketardi. Yaxlitlab qayta qidiriş olib taşlandi: dvigatel natijani söralgan kalitning özi bilan
  qaytaradi. PostgreSQL vaqtni mikrosekundgaça saqlaydi, u yerda bu bitta partiya. Test: `TestRegisterKey_NanosecondKeysApart`.
- **Butun sonli jamlanma töliq ketsa jim buzilmaydi (SQLite).** `int` resursning oylik jamisi 9,2 kvintilliondan
  (int64) oşsa, bazaga boşqa (hatto manfiy) son yozilardi. Endi bunday ötkaziş «butun son to'lib ketdi» xatosi bilan rad
  etiladi va qoldiq özgarmaydi; buxgalteriya registrida ham. PostgreSQL jamlanmasi avvaldan aniq. Testlar:
  `TestTotals_IntegerOverflow`, `TestSQLite_LedgerTotals_IntegerOverflow`.
- **Formula bazaga yoziladigan qiymatdan hisoblanadi.** `decimal(10,2)` maydonga `0.004` kiritilsa bazada 0.00 turardi,
  `1 / divisor` esa 250 bölib saqlanardi. Endi kiritilgan son avval maydon xonasigaça yaxlitlanadi: nolga böliş deb
  hisoblanadi (ixtiyoriy maydon böş qoladi, majburiysi xato beradi). Tabel qatorlari, jamilar, tahrir, formadagi
  oldindan hisob va `required_when` ham şu qiymatni köradi. Test: `TestFormula_StoredScale`.
- **Butun sonli formula natijasi sig'masa saqlanmaydi.** `int` maydon formulasi 9,2 kvintilliondan (int64) oşsa, bazaga
  boşqa (masalan manfiy) son yozilardi. Endi saqlaş rad etiladi va qaysi maydon, qaysi qator ekani aytiladi; formadagi
  oldindan hisobda maydon böş turadi. Test: `TestFormula_IntegerOverflow`.
- **Bitta notöğri identifikator qöşni kalitning qoldig'ini yaşirmaydi (PostgreSQL).** Bir sörovda bir neça kalit
  söralib, birining UUID ölçovida `B1` kabi matn bölsa, matn ölçovi (partiya) `B1` bölgan töğri kalit ham natijadan tuşib
  qolardi - qoldiq bor bölsa ham yöq körinardi. Endi faqat UUID ustunidagi notöğri qiymat hisobga olinadi; maʼlumot
  registrining oxirgi kesimida ham. SQLite'da bu xato yöq edi. Test: `TestRegisterKey_BadUUIDDropsOnlyItself`.
- **Yangi ölçov haqiqatan töldirilgani tekşiriladi.** Registrga ölçov qöşilib, `app.yaml` migratsiyasi unga tegmasa
  (masalan faqat maʼlumotnomani töldirsa), yangilaniş ötib ketardi: eski qoldiq ombor/taşkilotsiz qolar, keyingi kirim esa
  jamlanma kaliti toqnaşuvi bilan yiqilardi. Endi majburiy ölçovda böş harakat qolsa migratsiya bekor böladi, sxema
  versiyasi yozilmaydi va xato qaysi registr, qaysi ölçov ekanini hamda `migrate.fill_null` satrini körsatadi. Ixtiyoriy
  ölçov böş qolişi mumkin, jamlanma kaliti esa har holda yangilanadi. SQLite va PostgreSQL. Testlar:
  `TestRun_NewDimensionMustBeFilled`, `TestRun_NewDimensionRebuildsTotalsKey`, `TestRun_AppDataMigration_UnfilledDimension`.
- **Konfiguratorda ▶ dan keyin yangi resurs «nomaʼlum ustun» bölib qolmaydi (SQLite).** Registrni birinçi marta öqiyotgan
  sörov migratsiya tugaşi bilan ustma-ust tuşsa, eski ustunlar röyxatini xotiraga qayta yozib qöyardi va xato dastur
  qayta oçilgunça qolardi. Yuklama bilan sinovda 3262 migratsiyadan 16 tasida röy berdi. Test: `TestTableColumns_MigrationDuringRead`.
- **Jamlanma harakatlardan 0,01 ga farq qilmaydi.** Skript ustun xonasidan ortiq kasrli qiymat bersa (`.round()` siz),
  tez hisob uçun saqlanadigan jami qoldiq harakatlar yig'indisidan ajralib qolardi (0.004 + 0.004: qatorlar 0.00,
  jamlanma 0.01); buxgalteriya registrida debet va kredit aylanmasi teng bölmasligi mumkin edi. Endi har qator bazada
  saqlanadigan qiymatda hisoblanadi. **Diqqat:** ilgari buzilgan jamlanma özi tuzalmaydi: `irmoqapi -totals check`,
  kerak bölsa `-totals rebuild`. Testlar: `TestMovementDeltas_RoundsEachRowToScale`, `TestSQLite_Totals_OverScaleValues`.
- Registrga keyin qöşilgan resurs: eski kalitga hujjat ötadi va bekor qilinadi (avval SQLite'da xato), Konfiguratorda
  qöşilganda qoldiq röyxati dasturni qayta oçmasdan işlaydi. Test: `TestRun_TotalsRegister_ResourceAddedLater`.
- **SQLite: juda katta qoldiqda jim xato son yöq.** Qoldiq 92 233 720 368 547 758.07 dan (2 xonali maydon) oşsa, qoldiq,
  aylanma va ötkazişdagi qoldiq tekşiruvi şu çegara sonining özini qaytarardi. Endi «butun son to'lib ketdi» xatosi
  çiqadi (400). PostgreSQL'da çegara yöq, u aniq sonni beradi. Test: `TestSQLite_BigBalance_ExactOrError`.
- Sörov tilidagi davr böyiça `BalanceAndTurnover(..., month)` ham SQLite'da şunday: jim xato son yoki tuşunarsiz ichki xato
  örniga aniq son yoki «butun son to'lib ketdi». Test: `TestExec_VirtualTables_BigNumbers`.
- **Sörov tili: `SELECT DISTINCT ... ORDER BY` da faqat natijadagi ustun yoki ifoda.** Boşqasida PostgreSQL xom xato berardi,
  SQLite esa tasodifiy tartib qaytarardi. Endi ikkala bazada bir xil tuşunarli xato (`irmoq check` ham aytadi): ifodani
  SELECT'ga qöşing yoki DISTINCT örniga GROUP BY işlating. Test: `TestExec_DistinctOrderBy`.
- Sörov tili: `CAST(... AS decimal(p,s))` ga siğmagan son SQLite'da ham rad etiladi («son juda katta»), PostgreSQL'dagidek.
  Avval SQLite `CAST(123456 AS decimal(5,2))` uçun 123456.00 qaytarardi. Test: `TestExec_CastTooBig`.
- Sörov tili: `SUBSTRING(s, 1, 9999999999)` PostgreSQL'da ham matn oxirigaça qaytaradi, avval xato berardi.
  Test: `TestExec_SubstringHuge`.
- **Skript: `5 == decimal("5")` endi `true`.** Tenglik (`==`, `!=`) decimal qaysi tomonda tursa ham qiymat böyiça; avval son yoki
  matn çapda bölsa javob jim `false` edi. **Diqqat:** şunday yozilgan şart endi boşqa tarmoqqa ötişi mumkin. Arifmetika va
  `<`, `>` da decimal avvalgidek çapda turadi (aks holda aniq xato çiqadi). Test: `TestScript_DecimalEqualityBothSides`.
- **`posting: false` ni server ham bajaradi.** Avval faqat tugma yaşirinardi, API, işlov yoki 1C dan yuklaş orqali hujjat
  baribir ötardi. Endi 400 va sababi qaytadi. Ilgari ötkazilgan hujjatni tahrirlaş va bekor qiliş oçiq; kalitsiz, tugmasi özi
  yaşiringan tur avvalgidek API orqali ötadi. Test: `TestSQLite_PostingFalse_ServerRefuses`.
- API: mijoz `Connection: close` yuborsa va yöl sörov tanasini öqimasa (nomaʼlum manzil, kirilmagan sörov), javob endi
  yetib boradi; avval ulaniş uzilib qolişi mumkin edi. Test: `TestSQLite_UnreadBody_ConnectionClose`.
- `irmoq mcp -db` bazani faqat öqişga oçadi: fayl yaratilmaydi, jurnal rejimi va mazmuni özgarmaydi.
  Test: `TestMCP_QueryLeavesDatabaseUntouched`.
- Jonli yangilaniş signali 25 s örniga har 10 s: jim ulanişni 15 s da uzadigan antivirus ortida oqim uzilmaydi.
- Bog'liqlik: `go.opentelemetry.io/otel` 1.33.0 dan 1.48.0 ga yangilandi (GO-2026-6975; kod uni çaqirmaydi).

**Huquqlar (xatti-harakat özgardi)**

- **Qator çeklovi (`row_access`) skript söroviga ham taʼsir qiladi.** Avval çeklangan sotuvçi «Qoldiq böyiça töldiriş»
  kabi tugma orqali boşqa tovarlar qoldig'ini körardi. Endi forma buyrug'i, `on_change`, asosida kiritiş, `before_write`,
  savol, işlov va çop şakli skriptidagi `query` faqat foydalanuvçiga ruxsat etilgan qatorlarni öqiydi.
- **Yangi `query.privileged`** - şu metodlarning çeklovsiz varianti (`run`, `get`, `rows`, `find`, `title`, `slice_last`,
  `account`): takror kod yoki umumiy qarz kabi tekşiruvlar uçun. Uni işlatgan sxemaga `min_platform: 0.61` kerak,
  `irmoq check` buni eslatadi.
- `query.account` hisobni doim töliq qidiradi: tovar guruhi foydalanuvçiga yaşirin bölsa ham ötkazişdagi hisob qaytadi.
- Işlov faqat bir qism qatorni öqigan bölsa, `dataset.put` rad etiladi va heç narsa yozilmaydi: nusxa hamma uçun bitta.
- Özgarmaydi: ötkaziş skripti va `post_external` hammasini öqiydi; `row_access` yöq rollar, administrator va reglament
  işlari. HTTP xizmat va 1C dan yuklaş çeklangan foydalanuvçiga avvalgidek yopiq.
- **Yangilaşdan oldin** `row_access` li rol bölsa, skriptlarni körib çiqing. Hamma qatorga tayanganini (takror
  tekşiruvi, umumiy çegara) `query.privileged` ga ötkazing. Avval işlagan ikki sörov endi xato beradi:
  - nusxa `Dataset.X`, agar rolda `row_access: {datasets: ...}` qoidasi bölmasa;
  - provodka qoldig'i yoki aylanmasi, agar qoida subkonto böyiça bölsa-yu, şu subkonto sörov argumentlarida bölmasa.

**Hujjatlar**

- Yangi qöllanma: «Qoldiq nazorati va tannarx» - `docs/qollanma_qoldiq_va_tannarx.md` va `.html`.
- Qöllanmalarda yöq bölgan YAML kalitlari yozildi: `docs/schema_keys.md`. Test (`metadata/docs_keys_test.go`)
  har bir kalit hujjatda borligini tekşiradi.
- Eskirgan jumlalar tuzatildi: `audit_trail` (qurilgan), `state_route` (bor), demo `AGENTS.md` dagi decimal qoidasi.
- `irmoq langref` töliqlandi: 21 ta örnatilgan Tengo funksiyasi qöşildi (`splice`, `bytes`, `time`, `range`,
  `is_*` va boşqalar), kalit sözlardan yöq bölgan `var`/`const` olib taşlandi, `immutable` qöşildi.

**Interfeys va standart maʼlumot**

- Administrator sahifalaridagi dasturçi atamalari (`mail.receive`, `http.call`, `state_route`, `Catalog.X`, «tranzaksiya»
  va boşqalar) oddiy sözlar bilan almaştirildi, 4 tilda.
- Çop şaklida heç bir qatorda qiymat bölmasa, jami «0» emas, böş qoladi.
- Qayta oçilgan çala qoralamada töldirilmagan maydonlar yana belgilanadi.
- «Yangi hujjat» yorliği saqlagandan keyin yopiladi.
- Hisobot sarlavhasi va diagramma izohlarida texnik nom örniga sinonim körsatiladi; `savdo` KPI larida
  «total» ustuni tarjima qilingan.
- `savdo`: asosiy taşkilot va narx turi nomi yangi bazada dastur tilida yoziladi. Migratsiya skriptida
  `migrate.lang` mavjud (standart `ru`). Mavjud bazalardagi nomlar özgarmaydi.
- `savdo`: kontragent yorliqlari tört tilda.
- Maʼlumotnoma elementi sarlavhasida «Tahrirlaş» örniga element nomi.
- Hujjatni saqlaşda töldirilmagan majburiy maydonlarning hammasi birdan belgilanadi.
- 1366 px ekranda tabel qismi jadvali ramkaga sig'adi.
- Hujjat röyxatida 1C GUID ustuni körsatilmaydi; diagrammadagi son jadvaldagi aniqlikda.
- Eksport xabaridagi yöl tuzatildi; yordam röyxatida öçirilgan imkoniyat obyektlari yöq.
- Hisobotda davr boşi tugaşidan keyin bölsa xato çiqadi.
- Kiriş oynasida dastur nomi va til tanlovi (yangi oçiq marşrut `GET /api/v1/app/info`).
- Guruhlab ötkazişda tanlanmagan holat uçun izoh; Konfiguratorda «Versiyalar» va SI oynalari Escape bilan yopiladi.
- Konfiguratorda `.md` fayl yoki HTML çop şakli oçilganda brauzer dasturda yöq fayllarni (`yaml.js`, `html.js`) söramaydi;
  Markdown içidagi YAML va Tengo bölagi böyaladi.
- CSV fayl (hisobot va sörov natijasi): «=», «+», «-», «@» bilan boşlangan matn Excel'da formula bölib işlamaydi, oldiga
  apostrof qöyiladi. Son özgarmaydi. Çiziqçali telefon (`+998-90-123-45-67`) ham apostrof oladi: Excel uni ayiriş deb
  hisoblab, örniga 673 yozardi.
- Kassir ekrani: tanlanmagan «Kassa» tölovdan keyin emas, tölov oynasi oçilişidan oldin aytiladi va belgilanadi. Miqdor va
  narx katagiga siçqonça bilan kirsa böladi; Enter qidiruvga qaytaradi. Tölov oynasi doim yangi jami bilan oçiladi.
- Kassir ekrani: tovar kiritib darhol F2 bosilsa, tölov oynasi tovar va narxini kutadi - avval çek nol narx bilan ketişi
  mumkin edi. Ötmay qolgan çekdan keyin savat özgartirilsa, bazadagi çek ham yangilanadi: avval eski tarkib ötkazilardi.
  Boşqa sahifaga ötilganda tölov oynasi u yerda qolmaydi.
- Faqat aylanma yuritadigan registrning «Qoldiq va aylanmalar» sahifasida server xatosi örniga izoh va harakatlarga havola.
- «Umumiy sozlamalar» administrator bölmagan foydalanuvçiga faqat köriş uçun oçiladi: avval tahrirlab, saqlaşda rad olardi.
  Köra olmaydigan obyekt havolasida «sxemada topilmadi» örniga huquq yöqligi aytiladi.
- Hisobotdagi «bugun», «oy boşi» va boşqa standart sanalar har işga tuşişda yangilanadi: dastur yarim tundan ötib oçiq
  qolsa ham eskirmaydi va sozlamaga yozilmaydi. Qölda yoki «Şu oy» kabi tugma bilan qöyilgan sana saqlanadi. Eski
  sozlamalarda qotib qolgan «Hozir» vaqti endi olinmaydi.
- Diagrammadagi jami, «Boşqalar» bölagi va nuqta yozuvi jadvaldagi bilan bir xil aniqlikda körinadi: jadvalda «30,50»
  bölsa, diagrammada «30,5» emas.
- Buferdan yoki Excel'dan köp qator qöyilganda tovar nomlari bitta-bitta emas, bölaklab olinadi: 300 qatorda
  300 ta sörov örniga 2 ta, qatorlar tezroq çiqadi. Narx va summani hisoblaydigan skript hali har qatorga alohida işlaydi.
- Qatorlar qöyilayotganda «Saqlaş» yoki «Ötkaziş» bosilsa, hujjat ularni kutadi; avval qöyilgan qatorlarsiz saqlanardi.

**Bosma şakl va namunalar**

- `{words:maydon:havola.yöl}`: summa söz bilan valyutasi havoladan olinadi, masalan `{words:amount:cash_account.currency.code}`.
- `savdo`: kirim va çiqim kassa orderi çop şakli. Yangi örinbosar işlatilgani uçun bu `savdo` shu relizdan eski
  platformada yuklanmaydi (`min_platform: 0.61`).
- `savdo`: maʼlumotnomalar nom böyiça tartiblanadi. `korxona`: menyudagi ikki bir xil nom ajratildi.
- Namunalarda qoldiq resurslarida `non_negative` aniq yozildi (`false` - avvalgi xatti-harakat), `min_platform` kötarildi.
- GitHub Actions qadamlari Node.js 24 versiyalariga ötkazildi.
- «Korxona» namunasida texnik nomlar qolmadi: soliq turi, obyekt turi, topşiriq muhimligi, hisobot filtrlari va
  körsatkiçlari hamma tilda öz nomi bilan çiqadi. Özbek lotinidagi yozuvlar bir xil, yangi imloda (`configs/names_test.go`).
- Sotuvdagi Excel blanki «Tölov uçun hisob» (Savdo va Korxona) endi rus, özbek kirill, özbek lotin va ingliz tilida: çop
  etiş menyusida hujjat tili tanlanadi. Avval blankdagi yozuvlar hamma tilda rusça edi, özbekça nomi esa «Hisob-faktura»
  (boşqa hujjat turi) edi.

**Yangi baza va maʼlumot migratsiyasi**

- **Yarim yölda uzilgan örnatiş tayyor baza bölib körinmaydi.** `irmoq run -apply-ddl` jadvallarni alohida saqlardi: boşlang'iç
  maʼlumot skripti (`migrations:`) yiqilsa yoki kompyuter öçib qolsa, keyingi oddiy işga tuşiriş asosiy taşkilotsiz çala bazani
  oçardi, takroriy `-apply-ddl` esa "jadval bor" deb töxtardi. Endi jadvallar, Hisoblar rejasi va boşlang'iç maʼlumot birga
  saqlanadi: xatodan keyin baza böş qoladi, sabab tuzatilgaç `-apply-ddl` qaytadan işlaydi. Tayyor bazalarga taʼsiri yöq.
  Avvalgi versiyada çala qolgan bazani öçirib, qaytadan yaratiş kerak. SQLite va PostgreSQL'da bir xil.
  Testlar: `TestRun_ApplyDDL_MigrationErrorRollsBack`, `TestRun_FinishedBaseUntouched`.

- **Maʼlumot migratsiyasi qiymatni maydon turi böyiça yozadi.** `migrate.fill_null` hamma qiymatni matnga aylantirardi: SQLite'da
  mantiqiy maydonga "true" matni tuşib, keyin yozuv notöğri öqilardi, "12.5" esa ikki xonali kasr maydonida xato berardi.
  `ensure_catalog` da ham şunday. Endi mantiqiy, son, kasr, vaqt va havola ikkala bazada oddiy saqlaşdagidek yoziladi, turga
  mos kelmagan qiymat (`"ha"`, butun son maydonida `7.5`) - maydon nomi bilan xato. Test: `TestMigration_ValuesByColumnType`.

**Konfiguratsiyani tekşiriş**

- **`irmoq check` skriptni turi böyiça tekşiradi.** Avval boşqa turdagi skript nomi ötib ketardi: ötkaziş skriptidagi
  `catalogs.X.add` ga tekşiruv OK derdi, hujjat esa har safar yiqilardi. Endi ötkaziş, asosida kiritiş, `on_change`,
  `before_write`, işlov, HTTP servis, çop şakli, migratsiya va boşqa turlarning har biri faqat özida bor nomlar bilan
  tekşiriladi. Bunday nom - xato (`irmoq check` 1 kodi bilan tugaydi), xabarda u qaysi skriptlarda borligi yoziladi.
- Yana topiladi: boşqa hujjatning tabel qismi, platforma nomi bilan atalgan özgaruvçi (`period := 1`), `result:` siz
  işlovda `preview`, bot işlovçisi bölmagan işlovda `reply`, `on_change` kabi kalitga skript örniga yozilgan fayl yöli.
  `script: x.tengo` fayllari uni ulagan joy, `tests/*.tengo` testlarda bor nomlar böyiça tekşiriladi. Bot umuman eʼlon
  qilinmagan bölsa (asos yoki paket alohida tekşirilganda) `reply` va `message` - ogohlantiriş.
- Eʼlon qilinişidan oldin işlatilgan özgaruvçi (`total = 0`, pastda `total := 1`) bitta aniq xato bilan aytiladi; avval
  30 ta takroriy ogohlantiriş çiqardi.
- Konfigurator xossalar oynasidagi skript muharrirlari ham şu qoida bilan belgilaydi.
- `irmoq test` skriptning öz `assert` nomiga tegmaydi: funksiya parametri yoki mahalliy özgaruvçi `assert` deb nomlansa,
  test platformaning tekşiruv moduliga murojaat qilib, xato natija berardi. Test: `TestMarkCallLines_Scope`.
- `pattern:` çegarasi yonidagi `\b` kabi belgi ifodani notöğri qilmaydi: `^a$|\b^b$` töğri bölsa ham "^ bilan boşlanib $
  bilan tugaşi şart" deb rad etilardi. Haqiqatan oçiq ifoda (`^a|b$`) avvalgidek xato. Test: `TestFieldPattern_ZeroWidthEdges`.
- `irmoq check` tarjima yoki izohdagi `query.privileged` sözi uçun `min_platform` ni 0.61.0 ga kötarişni maslahat bermaydi:
  bu nom endi faqat skriptlardan qidiriladi. Test: `TestLoad_NeededPlatform_ScriptKeysOnly`.
- `irmoq check` sxema `script:` bilan ulagan har faylni tekşiradi: nuqta bilan boşlangan papkadagi (`.migrations/seed.tengo`)
  yoki `.tengo` bölmagan skript dasturda bajarilardi, tekşiruv esa uni körmay OK derdi.
  Test: `TestCheck_ScriptFileInHiddenFolder`.
- `irmoq langref`: `migration` turi qöşildi, işlov uçun `documents`, `preview`, `selected`, `result`, HTTP servis uçun
  `constants` körsatiladi. `result.add` çaqiruvi töğri yozildi: `result.add(kalit, {maydon: qiymat}[, {status, note}])`.

**Sinovda topilgan kamçiliklar**

Sinovda topilgan mayda kamçiliklar (C-F27 - C-F30, C-F32 - C-F34, C-F36 - C-F49, D-F4, D-F13). Yangi YAML kaliti:
paket manifestida `synonyms:` (ixtiyoriy).
**Diqqat:** yangilaşdan oldin `irmoq check` va `irmoq test` ni yurgizing:
- skriptdagi nomi notöğri konstanta, rol va dataset endi ogohlantiriş beradi, skript işlaganda esa xato böladi (avval
  jim ötib ketardi);
- sxema qoidalari qattiqlaşdi (pastdagi "Sxema tekşiruvi" bandi): ilgari jim qabul qilingan notöğri qiymat endi xato;
- bironta ham `assert` bajarilmagan test endi yiqiladi, `assert.role_can` yöq obyektni qabul qilmaydi.

- Matndagi körinmas 0 kodli (NUL) belgi ikkala bazada ham rad etiladi. Avval SQLite saqlar, PostgreSQL xato berardi.
- Majburiy matn maydoniga faqat böş joy yozib bölmaydi - formada ham, API orqali ham. API orqali aniq böş matn (`""`)
  avvalgidek qabul qilinadi.
- API yozuvni saqlagandan keyin sonni maydon xonasigaça yaxlitlab qaytaradi, bazadagi bilan bir xil (10.555 -> 10.56).
  Test (uçalasiga): `TestValues_NULSpacesRounding`, ikkala baza.
- Skriptda `int(decimal)` butun qismini beradi (avval `undefined`), `format("%.2f", decimal)` aniq yaxlitlaydi (avval
  buzuq matn). Test: `TestScript_IntAndFormatDecimal`.
- Skriptda nolga böliş (`1 / 0`, `%`, `/=`, `%=`) va töxtovsiz özini çaqiradigan funksiya xabari özbekça, fayl va
  qatori bilan. Kasr sonni nolga böliş ham endi xato (avval çeksiz son çiqardi).
  Testlar: `TestScript_DivideByZeroAndRecursionPlace`, `TestSafeSource_KeepsLines`.
- Skriptda yöq konstanta (`constants.zzz`), rol (`notify("role:Zzz")`) va dataset (`dataset.put("Zzz")`) xato beradi;
  `irmoq check` va Konfigurator ularni qatori bilan oldindan körsatadi. Eʼlon qilingan, lekin qiymati kiritilmagan
  konstanta avvalgidek `undefined`. Testlar: `TestScript_UnknownNamesAreErrors`, `internal/schemacheck/names_test.go`.
- Baza xatolari (C-F27): drayverning xom matni ("pq: ...", "constraint failed ...") foydalanuvçiga çiqmaydi. Notöğri
  havola, juda katta son, UUID bölmagan identifikator, band baza ikkala bazada bir xil kod va bir xil özbekça matn
  beradi; nomaʼlum drayver xatosi 500 `internal`, tafsiloti faqat xatolar jurnalida (ID böyiça). UUID bölmagan qiymat
  böyiça filtr PostgreSQL'da ham böş röyxat qaytaradi. Test: `TestDBErrors_SameOnBothBackends`.
- Sxema tekşiruvi: matn uzunligi 10485760 dan oşmaydi (C-F38); PostgreSQL xizmat ustunlari nomi (`ctid`, `xmin` ...) band
  (C-F39); butun son maydonida kasr çegara (C-F40), `^...$` ni aylanib ötadigan `pattern` (C-F41), skript global nomi
  bilan bir xil böladigan bölim nomi (C-F42), konstantaning notöğri boşlanğiç qiymati (C-F43), egalik aylanasi (C-F44),
  bölimda takror obyekt (C-F46) va notaniş `kind` (C-F49) - aniq xato. Rolda `edit_posted` bor, `write` yöq bölsa va
  rol yöq obyektga ruxsat bersa - ogohlantiriş (C-F45). YAML xatolari özbekça, qator raqami bilan.
- `irmoq check` sxema xatosini `XATO (sxema): fayl:qator: matn` körinişida, bittadan qatorda beradi (C-F37).
- `irmoq test`: yiqilgan tekşiruvning fayl va qatori körinadi, `tests/` içidagi papkalar ham öqiladi (C-F36).
- Işlovning ixtiyoriy parametri berilmasa ham işlov işlaydi: matn - böş, qolganlari - qiymatsiz (C-F47).
  Test: `TestProcessor_OptionalParams`.
- Paket nomi tört tilda: manifestda `synonyms:` (C-F48).
- Hujjat tarixida ötkazişdan çiqarilgan harakatlar registr nomi va odatdagi ustunlari bilan (avval jadval nomi va JSON).
  `GET .../unpost-log` javobida yangi `sources`. Savdo 2.0.1 va Korxona 1.1.1 hujjatlarida `history: true`: kim, qaçon va
  nimani özgartirgani körinadi (D-F13). Test: `TestUI_DocumentHistory`.
- Korxona, qölda provodka: har qatorda debet va kredit uçun analitika ustunlari. Avval 26 hisobdan 17 tasi bilan
  ötkazib bölmasdi (D-F4). Test: `configs/korxona/tests/manual_operation.tengo`.
- Testlar: Windows'da vaqtinça papkani tozalaş baʼzan "directory is not empty" bilan yiqilardi (antivirus faylni uşlab
  turadi). Baza oçadigan hamma test endi `testutil.TempDir` işlatadi (öçirişni takrorlaydi), buni
  `TestTempDir_UsedForDatabases` tekşiradi.

## 0.60.3 (2026-12-27)

0.60.2 ni qayta sinaşda topilgan kamçiliklar. Yangi YAML kaliti yöq.

- Yuqori panel 760-1024 px kenglikda ekrandan çiqmaydi: uzun dastur nomi yoki kengroq şrift (Linux) bölsa nom qisqaradi,
  «Система» tugmasi va masştab joyida qoladi. GitHub'dagi tekşiruv (Linux Chrome) 0.60.2 da şu sababdan yiqilgan edi
  (768 px, 4 px); Windows'da sezilmagan. Nom keng bölganda «Главная» va oçiq formalar yorliqlariga ham joy qoladi (avval
  yopilib qolardi); planşet kengligida «Главная» faqat belgi bilan. Test: `TestUI_TopbarOnPhone` (uzun nom va keng şrift).
- `irmoq run` (va `irmoqapi`) yangi böş baza bilan `-apply-ddl` siz işga tuşirilsa, "no such table: totals_cash" örniga
  nima qiliş kerakligi aytiladi: `-db` manzilini tekşiriş yoki `-apply-ddl` ni bir marta qöşiş. SQLite'da bunday uriniş
  endi böş baza faylini qoldirmaydi; bazada boşqa dasturning jadvallari bölsa, ular körsatiladi. Ikkala baza.
  Testlar: `TestRun_EmptyBaseWithoutApplyDDL`, `TestIntegration_DataTables`.
- Hisobot `format` qoidasining `value` si ustun turiga mosligi yuklaşda tekşiriladi (son, `true`/`false`, enum qiymati).
  Avval `value: "abc"` ötib ketar, hisobot esa har oçilganda yiqilardi. **Diqqat:** şunday xatosi bor konfiguratsiya
  endi yuklanmaydi - xabarda fayl va qator aytiladi. Test: `TestReportFormat_ValueMatchesType`.
- `choice_filter` dagi özgarmas `value` ham rekvizit turiga qarab tekşiriladi (avval tanlov oynasi xato berardi).
  Test: `TestChoiceFilter_ValueMatchesType`.
- `min_platform` maslahati kalitdan taşqari qiymatni ham köradi: 0.59 dagi rol amallari (`post_only`, `unpost`,
  `edit_posted`, `backdate`), `create` (0.45), `system: [ai]` (0.9). Röyxatga içki guruhlarning yetişmagan 14 kaliti
  va jurnal ustuni, `onec.fields` kalitlari qöşildi. Testlar: `TestLoad_NeededPlatformValuesAndNested`,
  `TestSchemaKeys_Complete`, `TestSchemaKeys_RoleActions`.
- `irmoq check` va Konfigurator bir-birini aylana çaqiradigan modullarni topadi (a -> b -> a) va har birida `import`
  qatorini körsatadi. Test: `TestCheckModule_ImportCycle`.
- `irmoq mcp`: `describe` va `check` konfiguratsiyaning hamma obyekt turini körsatadi (jurnal, konstanta, vazifa,
  dataset, dashboard, bölim, HTTP servis, reja işi, almaşuv rejasi, modul va boşqalar); `irmoq check` sanoği ham töliq.
  Testlar: `TestObjectGroups_Complete`, `TestMCP_DescribeListsEveryKind`.

## 0.60.2 (2026-12-27)

0.60.0 ning töliq sinovida (2026-12-27: hamma testlar poyga tekşiruvi bilan, tört yönalişda qidiruv sinovi, relizni
yuklab olib yiğiş) topilgan kamçiliklar. Yangi YAML kaliti yöq.

**Hisob toğriligi**

- **Ötkazilgan kirimni tahrirlaş qoldiqni manfiyga tuşirmaydi.** Kirim 10, sotuv 8 bölgan holda kirimni 5 ga
  kamaytiriş, boşqa omborga köçiriş yoki qatorini öçiriş avval ötib ketar va qoldiq -3 (yoki -8) bölib qolar edi:
  `non_negative` faqat yangi harakat kamaytirgan kalitni tekşirardi. Endi tahrirlaşda «yangi minus eski» taʼsir
  tekşiriladi; yetmasa 422 `insufficient_stock` va hujjat avvalgi mazmuni bilan qoladi.
- **PostgreSQL: bir vaqtda köp ötkaziş osilib qolmaydi.** Hujjat havolali ölçovi bor registr (`ref: Document.*`) yoki
  `non_negative: {unless: ...}` bilan 40 ta bir vaqtdagi ötkazişning deyarli hammasi çeksiz kutib qolardi: ötkaziş
  tranzaksiya içida ikkinçi ulanişni sörardi. Endi bu öqişlar tranzaksiyadan oldin bajariladi.
- **Jamlanma harakatlardan farq qilmaydi.** Skript maydon aniqligidan köp kasr xonali son bersa (masalan
  yaxlitlanmagan böliş), qator yaxlitlanib saqlanar, jamlanma esa yaxlitlanmagan qiymatdan hisoblanar edi; bekor
  qilgandan keyin ham qoldiq qolardi. Endi qiymat yozişdan oldin maydon aniqligiga yaxlitlanadi (baza bilan bir xil).
  Eski bazada farq qolgan bölişi mumkin: `-totals check`, kerak bölsa `-totals rebuild`.
- **Ixtiyoriy maydon faqat bazi qatorlarda berilsa** PostgreSQL uning qiymatini jim yöqotar, SQLite hujjatni rad
  etar edi. Endi ikkalasida bir xil saqlanadi.
- **Taqiqlaş sanasi va orqa sana huquqi vaqt mintaqasi bilan aylanib ötilmaydi.** `2026-02-01T01:00:00+05:00`
  tekşiruvda 1-fevral, bazada esa 31-yanvar bölib yopilgan davrga yozilar edi. Kiruvçi vaqt UTC ga keltiriladi.
- `allocate`: mayda summani köp qatorga taqsimlaganda oxirgi ulus teskari işorali çiqmaydi (0.05 ni 10 qatorga:
  avval 0.01 x 9 va -0.04); böş röyxatga nol bölmagan summa - xato (avval summa jim yöqolardi).

**Xavfsizlik**

- Ötkaziş javobidagi `movements`, `entries`, `records` huquq böyiça beriladi: registrni öqiy olmaydigan, maydoni
  yaşirin (`hidden_fields`) yoki qatorlari çeklangan (`row_access`) foydalanuvçi ularni olmaydi.
- Parol almaşganda yoki administrator parolni (ikki bosqiçli kirişni) tiklaganda eski sessiyalar öçadi; öz parolini
  almaştirgan foydalanuvçining joriy oynasi qoladi.
- Birinçi foydalanuvçini yaratiş (`auth/setup`) bir vaqtda kelgan sörovlarda faqat bittasiga ruxsat beradi.
- Kiriş çeklovi: muvaffaqiyatli kiriş faqat öz loginining xato urinişlarini keçiradi.
- Oçiq rejimdagi tarmoq himoyasi kuçaytirildi: proksi belgilari röyxati kengaydi va manzil satridagi nom şu
  kompyuterniki bölişi şart (`127.0.0.1`, `localhost`).
- Juda katta darajali son (`"1e30000000"`) maydon, sörov parametri va skriptda darhol rad etiladi (avval serverni
  daqiqalab band qilardi).
- Kutubxonalar yangilandi: `x/crypto` 0.62.0, `x/image` 0.49.0.

**Interfeys**

- Son katagiga kirganda (Tab, siçqonça, Enter) qiymati belgilanadi va terilgan son eskisini almaştiradi. Avval
  raqamlar eskisiga qöşilib ketardi: 0 turgan narxga 2500 terilsa `0,002500`, 25 000 ga 30000 terilsa
  `2503000000,00`.
- «Момент» parametrli hisobotlar (qarzlar, rezervlar, jönatiladigan buyurtmalar, narxlar) har oçilganda va har
  «Körsatiş»da joriy vaqtni oladi; avval sahifa yuklangan vaqtda qotib, eski qoldiqni körsatardi.
- «Umumiy sozlamalar» sahifasi yangi Savdo bazasida oçiladi: yoqilmagan imkoniyatga tegişli konstantalar
  (masalan `main_price_type`) körsatilmaydi.
- `on_change` javobi keçiksa foydalanuvçi terayotgan qiymat bosib ketilmaydi; sörovlar navbat bilan bajariladi,
  «Saqlaş» va «Ötkaziş» navbat tugaşini kutadi.
- Tanlab qöşiş («Подбор»), buferdan qöyiş va Excel'dan töldiriş ham `on_change` ni işga tuşiradi (narx va summa
  böş qolmaydi).
- «Qayta ötkaziş»: sana kiritilmagan bölsa tuşunarli xabar va maydon belgilanadi.
- Telefon kengligida (760 px dan tor) yuqori panel ikki qatorga tuşadi, ekrandan çiqib ketmaydi.
- Natijasiz qidiruv «heç narsa topilmadi» deydi; rad etilgan amaldan keyin eski xabar yöqoladi; skript hisoblagan
  son fokusdagi katakda ham odatiy körinişda.
- Savdo: mijoz buyurtmasida «Rezerv» ustuni ixtiyoriy (böş - nol).

**Konfiguratsiya muallifi uçun**

- Reja işi va yangilaş işlovçisida `int` parametr işlaydi (`params: {n: 3}`); parametr qiymatlari va şablonlari
  (`{{today}}`) endi yuklaşda tekşiriladi.
- `length:` SQLite'da ham tekşiriladi (PostgreSQL bilan bir xil, belgilarda). Eski SQLite bazasida uzunroq qiymat
  bölsa, şu yozuvni saqlaşda qisqartiriş söraladi.
- Bitta fayldagi ikkinçi YAML hujjat (`---` dan keyin) va hujjat/tabel qismi jadval nomlari toqnaşuvi - yuklaş xatosi.
- Konfiguratsiya testlari: `assert.ok(false)` endi yiqiladi; `assert.is_true` / `assert.is_false` (Tengo'da `true`,
  `false` kalit söz).
- Sörov tili: decimal parametr aniqligi qiymatdan olinadi (jim yaxlitlaş yöq, ikkala bazada bir xil); oyna
  `SUM/AVG` PostgreSQL'da toşmaydi; oyna `MIN/MAX` matnda ikkilik tartib; `UPDATE ... SET <decimal> = <butun son>`;
  `SUBSTRING` va `LIKE` çegara holatlari ikkala bazada bir xil. **Diqqat:** `GROUP BY`/`ORDER BY` da özgarmas
  qiymat (`GROUP BY 'Jami'`) endi tekşiruv xatosi - avval SQLite'da işlab, PostgreSQL'da yiqilardi.
- Baza band bölsa (SQLite, boşqa yozuv tugaşini 5 soniyadan köp kutiş) javob 503 `busy` - sörovni qaytariş mumkin.
- Excel blankda `{const:<nom>}` - konstanta qiymati. Namunaviy hisob-faktura (`sale_invoice.xlsx`, savdo va korxona)
  sotuvçi nomini `company_name` konstantasidan oladi: avval şablonda «FINSOFT XK» qotirilgan edi va şu şablondan
  yasalgan har dasturda begona firma nomi çop etilardi.
- `new-app.cmd`: antivirus yangi yuklangan `irmoq.exe` ni uşlab qolsa nima qiliş kerakligi oldindan aytiladi
  (`docs/BUILD_APP.md`).

## 0.60.1 (2026-12-27)

- **Öçirişga belgilaş bitta bosişda.** Ötkazilgan hujjatda ötkaziş özi bekor böladi, savol oynasi çiqmaydi, natija xabarda
  aytiladi: "Ötkaziş bekor qilindi, hujjat öçirişga belgilandi". Belgi avvalgidek olib taşlanadi. Maʼlumotnoma va
  vazifalarda savol qoldi.
- **Belgilangan hujjat röyxatdan yöqolmaydi**: çizilgan holda turadi, "Hammasi" sanagiçiga kiradi, jamiga qöşilmaydi.
  «Yana» menyusidagi belgi bilan yaşiriladi, tanlov şu brauzerda eslab qolinadi. "Qoralama" filtrida körinmaydi. API
  standarti özgarmadi (`include_deleted`).
- **Bir partiyaga keyin tuşgan yana bir kirim oldingi kirimni bekor qiliş va belgilaşga tösiq emas**, faqat şu partiyadan
  olgan keyingi hujjat tösiq (`lock_by` li, `non_negative` yozilgan registr).
- **Hujjat tugmalari tartibi**: «Saqlaş va ötkaziş», «Saqlaş», «Ötkaziş va yopiş» yonma-yon çapda; bekor qiliş va
  öçirişga belgilaş öngda.

## 0.60.0 (2026-12-27)

- **Yarim töldirilgan hujjatni qoralama qilib saqlaş** (1C «Записать»). Avval bitta majburiy maydon böş bölsa ham hujjat
  saqlanmasdi va kiritilgan qatorlar yöqolişi mumkin edi. Endi «Saqlaş» qabul qiladi va töldirilmagan maydonlarni aytadi,
  «Ötkaziş» esa hammasini talab qiladi: böş maydonlar röyxati çiqadi, formada hammasi qizil bilan ajratiladi (tabel qismida
  qator raqami bilan). Yangi kalit: hujjatda `incomplete_drafts: true` (konfiguratorda ham bor). **Kalit yozilmagan
  hujjatda heç narsa özgarmaydi.** Sana doim majburiy, notögri qiymat qoralamada ham rad etiladi. Ötkazilgan hujjat,
  maʼlumotnoma, 1C bilan almaşuv va fayldan yuklaş avvalgidek qatʼiy. Bazalar orasidagi almaşuv çala qoralamani boricha
  olib ötadi, şuning uçun kalit hamma bazada birga yoqilsin. Kalit yoqilgan hujjatning `before_write` skripti böş
  (`undefined`) qiymatga tayyor bölişi kerak. API: yaratiş va yangilaşda `incomplete: true`; ötkazişda 422
  `incomplete_document`, `fields` röyxati bilan.
- **Yarim töldirilgan qoralama hamma joyda körinadi.** Röyxat, tafsilot paneli va formada holat yonida «Töliq emas» belgisi,
  jurnalda «!»; siçqonça ustiga borilganda nimalar yetişmasligi aytiladi. Bosma şaklda böş maydon böş joy bölib çiqadi, summa
  sözda «nol söm» deb yozilmaydi, ekranda (qog'ozda emas) ogohlantiriş turadi. «Asosida kiritiş» bor maydonlarni ötkazadi va
  asos hujjat töliq emasligini aytadi. Skriptli bosma şakl yoki töldiriş skripti böş maydonda töxtasa, texnik xato örniga
  töldirilmagan maydonlar aytiladi. Ötkazilgan hujjatga, jumladan keyin qöşilgan majburiy maydoni böş eskisiga, belgi
  qöyilmaydi. Hisobotlar qoralamani yöqotmaydi (havola böyiça ulaniş `LEFT JOIN`). API: hujjatda `blanks`, röyxatda
  `_blanks` ({`fields`, `total`}), `based-on` javobida `source_blanks`; faqat `incomplete_drafts` hujjatda.

## 0.59.0 (2026-12-27)

- **Qayta ötkaziş paytida boşqa ötkazişlar töxtab turadi.** Qayta ötkaziş hujjatlarni vaqtinça bekor qiladi, şu payt
  qoldiqlar töliq emas: boşqa foydalanuvçining sotuvi notögri rad etilişi yoki ortiqça ötişi, navbatdagi hujjat esa
  "qoralama" bölib özgarib yoki öçirişga belgilanib qolişi mumkin edi. Endi ötkaziş, bekor qiliş, ötkazilgan hujjatni
  özgartiriş, belgilaş, almaşuv va taqiqlaş sanasini özgartiriş aniq sabab bilan rad etiladi (409 `repost_running`),
  tepada hammaga eslatma çiqadi va tugagaç özi ketadi. Qoralama saqlaş va köriş işlayveradi. Reglament işi, bot va fon
  işlovi rad etilmaydi, tugaşini kutadi. Qayta ötkaziş ham avval boşlangan ötkazişlar tugaşini kutadi. Guruhlab ötkaziş
  birinçi raddayoq töxtaydi. Çegara: himoya bitta server içida, bitta PostgreSQL bazaga ulangan boşqa server buni bilmaydi.
- **Qayta ötkaziş faqat natijasi hujjatlar tartibiga bog'liq hujjatlarga tegadi.** Avval sanadan keyingi hamma hujjat
  bekor qilinib, qayta ötkazilardi: kassa hujjati kun içidagi vaqti tufayli rad etilib, "vaqtini tekşiring" röyxatiga
  tuşardi. Endi navbatga tartibga bog'liq registrga (`lock_by`, `sequence: true`) yozadigan yoki uni, provodka qoldig'ini
  skriptda öqiydigan hujjatlar kiradi; şubha bölsa hujjat navbatda qoladi. G'işt zavodi konfiguratsiyasida 31 ta hujjat
  turidan 17 tasiga (kassa, bank, iş haqi, soliq) tegilmaydi. Sahifada "Hamma hujjatlar" belgisi: ötkaziş qoidalari
  özgarganda kerak. API: `POST /api/v1/repost {all: true}`. Yangi kalit: hujjatda `sequence: true|false` - platforma
  xulosasini almaştiradi; tartibga bog'liq registrga yozadigan hujjatda `false` - sxema xatosi.
- **Qayta ötkazişda «Sanagaça».** Oyni yopiş uçun uning oxirgi kunigaça qayta ötkaziş kifoya: keyingi hujjatlar ötkazilgan
  holda turadi, "ketma-ketlik buzildi" belgisi esa çegaradan keyingi birinçi tartibga bog'liq hujjatga suriladi (qolgani
  keyin davom ettiriladi). Şu rejimda ötkaziş skripti (`balances`, `ledger_balances`) va `non_negative` keyingi davrni
  körmaydi, aks holda yanvar sotuvi fevral olib qöygan partiyani böş deb topardi. Skripti joriy qoldiqni `query.run` bilan
  öqiydigan hujjat bölsa, rad etiladi (422 `repost_partial`). API: `POST /api/v1/repost {to: "2026-01-31"}`.
- **Belgini qayta ötkazmasdan olib taşlaş** (faqat administrator): farq maʼlum va qabul qilingan bölsa. Sabab majburiy;
  kim, qaçon va nega olib taşlagani sahifada qoladi. Töxtagan navbat turganda mumkin emas. API: `POST /api/v1/repost/clear`.
- **Oy yopiş rad etilsa, tuzatişga havola.** "Ketma-ketlik buzilgan" xatosida administratorga qayta ötkaziş sahifasi havolasi
  çiqadi, "Sanagaça" yopilayotgan oyning oxiri bilan töldirilgan. Boşqa foydalanuvçiga buni administrator qilişi aytiladi.
- **Bugungi hujjatning vaqti ötkazilgan paytga qöyiladi** (1C «operativ vaqt belgisi»). Avval forma oçilgan daqiqa qolardi,
  bir daqiqadagi hujjatlar esa bir xil vaqtda turardi va qayta ötkazişda kirim sotuvdan keyin çiqib qolişi mumkin edi. Endi
  interfeysdan birinçi marta ötkazilganda joriy soniya olinadi, har keyingisi oldingisidan keyin turadi. **Bugungi hujjatga
  qölda qöyilgan soat ham almaşadi**; aniq soat kerak bölsa ötkazilgandan keyin tahrirda özgartiriladi. Orqa va kelajak sanali
  hujjat, davr yopuvçi hujjat, boşqa dasturdan (REST, almaşuv, işlov) kelgani va tahrir vaqtni özgartirmaydi.
- Qayta ötkazişda bir xil vaqtdagi hujjatlar asl ötkaziliş tartibida boradi (avval kiritiliş tartibi olinardi va töğri hujjat
  "vaqtini tekşiring" röyxatiga tuşardi).
- **Eski hujjatni bekor qiliş va öçirişga belgilaş endi keyingi kassa, qarz yoki provodka tufayli tösilmaydi** (1C kabi). Avval
  bitta keyingi yozuv ham yetardi: xato kiritilgan kirimni olib taşlaş uçun undan keyingi hamma hujjatni bekor qiliş kerak
  edi. Tösiq qoladi: tovar partiyasidan keyingi hujjat olgan bölsa, qoldiq minusga tuşsa (`non_negative: true`), davr yopilgan
  yoki taşqi tizim tasdiqlagan bölsa. Qoldiq registrida `non_negative` umuman yozilmagan bölsa eski tösiq saqlanadi:
  minusdan boşqa himoya yöq. `non_negative: true` yoki `false` yozing (`irmoq check` aytadi).
- **Yangi sahifa «Hujjatlarni ötkaziş»** (Sozlamalar, administrator; 1C «Проведение документов»): davr va hujjat turlari
  böyiça qoralamalar. Avval har turda neçtaligi sanaladi, keyin tanlanganlari serverda, umumiy sana tartibida ötadi (kirim
  sotuvdan oldin). Sahifa yopilsa ham davom etadi, hujjatlar orasida bekor qilsa böladi, natija sababi bilan körinadi.
  Ötkazişdan oldin savol beradigan (`post_question`) hujjat ötkazilmaydi, röyxatda qoladi. API: `POST /api/v1/bulk-post`.
- Fon işi (işlov, eksport, davr böyiça ötkaziş) ketayotganda dastur harakatsizlik tufayli özi yopilmaydi.
- **Tuzatildi: ötkazilgan hujjat tahriri paytida uni boşqa odam buzib qöyişi mumkin edi.** Tahrir uç qadam (bekor qiliş,
  yoziş, ötkaziş); orada hujjat "qoralama" körinardi va boşqa foydalanuvçining saqlaşi, ötkazişi yoki belgilaşi tahrirni
  yöqotardi yoki hujjat ötkazilmay qolardi. Endi şu hujjatga boşqa amal tahrir tugaguniça rad etiladi (409 `document_busy`),
  hujjatni oçiş esa tugaşini kutadi. Boşqa hujjatlarga taʼsir qilmaydi.
- **Jadval böyiça qayta ötkaziş**: `kind: scheduled_job` da `processor` örniga `action: repost`. Belgi yöq bölsa heç narsa
  qilmaydi; töxtagan navbat bölsa davom ettiradi; ötmagan hujjatlar sababi bilan iş tarixida. "Reglament işlari" sahifasida
  yoqib-öçiriladi. Kompyuter tunda öçiq bölsa iş bajarilmaydi (boşqa reglament işlari kabi).
- **Orqa sanali çiqimda darhol ogohlantiriş.** `non_negative` faqat joriy qoldiqni tekşiradi: soat 10:00 dagi çiqim 15:00
  dagi kirimdan oldin tursa ham ötardi va bu faqat keyin, qayta ötkazişda bilinardi. Endi sanasi bugun bölmagan hujjat
  ötganda u kamaytirgan har qoldiq hujjat sanasi va vaqtida ham hisoblanadi. Yetmasa hujjat ÖTADI, foydalanuvçi esa
  darhol köradi: "«Asosiy bank hisobi»da yetmaydi: Summa, yetişmayapti 700. Kirim vaqtini tekşiring". Hujjat formasi,
  ötkazilgan hujjatni özgartirib saqlaş, röyxat menyusi, guruhlab ötkaziş (umumiy xulosada) va hujjat ötkazadigan
  işlovlarda; 4 tilda, SQLite va PostgreSQL. Registrni körmaydigan foydalanuvçiga uning nomi va soni aytilmaydi. Qayta
  ötkazişda çiqmaydi: u yerda öz röyxati bor. API: ötkaziş javobiga `warnings` qöşildi (`api/README.md`), ogohlantiriş
  bölmasa kalit yöq.
- **Ötkaziş huquqi bölaklarga ajratildi.** Avval `post` bir yöla ötkaziş, bekor qiliş, ötkazilgan hujjatni özgartiriş va
  orqa sanani berardi: "kassir ötkazsin, lekin bekor qila olmasin" deb yozib bölmasdi. Endi rolda `post_only` - faqat
  ötkaziş (sanasi bugundan oldin bölmagan hujjatni), unga keraklisi qöşiladi: `unpost` (bekor qiliş va ötkazilganni
  öçirişga belgilaş), `edit_posted` (ötkazilganni özgartiriş), `backdate` (orqa sana). `post` avvalgidek hammasini
  beradi, mavjud rollarni özgartiriş şart emas. Huquqi yöq amalning tugmasi formada, qator menyusida va guruhlab
  ötkazişda körinmaydi, özgartirib bölmaydigan ötkazilgan hujjat faqat köriş uçun oçiladi; rad etilsa sababi 4 tilda
  aytiladi. Konfiguratorda rol huquqlari jadvalida yangi ustunlar, har birining izohi bor. `post` yonida bölagini yoziş
  - sxema xatosi (u hech narsani çeklamasdi). API: `/metadata` da `can_post`, `can_unpost`, `can_edit_posted`,
  `can_backdate`, rad etiş javobida `info.denied`.
- **Taqiqlaş sanasi rol böyiça.** Avval bitta umumiy sana bor edi: operatorga keçagi kunni yopib, boş hisobçiga oçiq
  qoldirib bölmasdi. Endi "Özgartirişni taqiqlaş sanasi" sahifasida har rolga öz qoidasi qöyiladi: bir neça kun oldin
  (1 - keçagi kun yopiq), ötgan oy oxiri (oyni yopişga dastlabki kunlar muhlati bilan) yoki belgilangan sana. Birinçi
  ikkitasi har kuni özi suriladi. Umumiy sana qoladi va undan keyingisi işlaydi: rol sanasi taqiqni yumşatmaydi,
  belgilangan kunni umumiydan erta qöyib bölmaydi. Ötkaziş, bekor qiliş, ötkazilganni özgartiriş, öçirişga belgilaş,
  davriy registr, import va foydalanuvçi işga tuşirgan işlovlarga tegişli; administratorga - yöq. Xabar 4 tilda:
  "Sizning rolingiz uçun davr ... gaça yopilgan". API: `PUT /api/v1/settings/lock-date` da `roles`, rad etiş javobida
  `info.lock_by_role`.
- **Ötkaziş kerak bölmagan hujjatda ötkaziş tugmalari yöq.** Harakat yozmaydigan, skriptsiz hujjat (xizmat xati, ariza)
  formasida ham "Saqlaş va ötkaziş" turardi, saqlangan hujjat esa abadiy "Qoralama" bölib körinardi. Endi bunday turda
  forma, qator menyusi va guruhlab ötkaziş tugmalari, "Qoralama" belgisi, holat ustuni va filtri çiqmaydi. Platforma buni
  özi aniqlaydi; konfiguratsiyaning biror joyida şu hujjatning `posted` maydoniga qaralsa, hamma narsa avvalgidek qoladi.
  Yangi kalit: hujjatda `posting: true|false` xulosani almaştiradi (harakat yozadigan hujjatda `false` - sxema xatosi).
  Avval ötkazilgan hujjatlar holati va bekor qiliş tugmasi körinadi. API özgarmadi, `/metadata` da `postable: false`.
- **Tuzatildi: `post` huquqi yöq foydalanuvçi ötkazilgan hujjatni bekor qila olardi.** Faqat `write` huquqi bor odam
  hujjatni öçirişga belgilasa, u ötkazişdan çiqarilardi. Endi buning uçun bekor qiliş huquqi kerak.
- **"Hozir falonçi tahrirlamoqda".** Ikki kişi bitta hujjatni oçib özgartirsa, ikkinçisi buni faqat saqlaşda, "yozuv
  boşqa tomonidan özgartirilgan" xatosidan bilardi va kiritgani bekor ketardi. Endi birinçisi özgartira boşlagan zahoti
  şu hujjatni oçgan (yoki keyin oçadigan) boşqalarga tepada nomi va boşlagan vaqti çiqadi, saqlaganda, çiqib ketganda
  yoki özgarişini qaytarganda özi ketadi; öz boşqa oynangiz ham aytiladi. Hujjat qulflanmaydi: saqlaş avvalgidek işlaydi.
  Brauzeri uzilib qolgan odam 15 soniyadan keyin röyxatdan tuşadi. Faqat hujjatlarda, bitta server içida; hujjatni
  özgartira olmaydigan foydalanuvçiga körsatilmaydi. API: `POST /api/v1/documents/{name}/{id}/editing`, SSE `editing`.
- **Qoralamani keyin saqlagan odam birinçisining işini öçirib yubormaydi.** Forma qoralamani versiyasiz saqlardi: ikki kişi
  bitta qoralamani oçgan bölsa, keyin saqlagani birinçisining özgarişlarini heç qanday xabarsiz almaştirardi (ötkazilgan
  hujjat va maʼlumotnomada tekşiruv bor edi). Endi u ham "yozuv boşqa tomonidan özgartirilgan" bilan rad etiladi. API:
  `PUT /api/v1/documents/{name}/{id}` ga ixtiyoriy `version`; berilsa javob `200 {"version": n}`, eskirgan bölsa 409.
  Versiyasiz sörov avvalgidek işlaydi. `.../state` javobida ham `version` bor.
- Bosqiçni almaştiriş (u darhol yoziladi) endi "saqlanmagan özgariş" hisoblanmaydi: formadan çiqişda ortiqça savol yöq.
- **Hujjat tugmalari «tepada va pastda» tanlanganda pastki qator faqat uzun hujjatda çiqadi** (`ui: {form_actions: both}`).
  Avval qisqa hujjatda bir xil tugmalar ikki marta turardi. Endi pastki qator hujjat ekranga siğmaganda paydo böladi, qator
  oçirilsa yoki oyna kattalaşsa yaşirinadi. Ctrl+S va Ctrl+Enter har doim işlaydi.
- **Röyxatlarning tepa qismi 1C ga yaqin.** Hujjat, maʼlumotnoma, topşiriq va jurnal röyxatida «Yangi» tugmasi çapda, birinçi
  turadi. Hujjatlar röyxatida «Ötkaziş» va «Ötkazişni bekor qiliş» doim körinadi, qator belgilanganda faol böladi. Excel,
  yuklaş, sinxronlaş, tafsilot paneli, ustunlar sozlamasi va "öçirişga belgilanganlarni körsatiş" «Yana» menyusida. Holat
  filtri ikki marta turardi: tanlov maydoni olib taşlandi, sonli tugmalar qoldi. Filtr «Qöllaş» tugmasisiz işlaydi;
  klaviaturada yozilgan sana Enter bosilganda yoki maydondan çiqilganda qöllanadi (jurnallarda ham: avval birinçi raqamdayoq
  röyxat yangilanib ketardi).
- **Guruhlab ötkaziş xabarlari endi ekran pastidagi panelda** (1C «Окно сообщений»). Avval xulosa jadval tepasida çiqib, uni
  pastga surardi va burçakda yana bir marta takrorlanardi. Endi xabar çiqqanda jadval joyidan
  qimirlamaydi. Ötmagan qatorlar qizil çiziq bilan ajraladi va belgilangan holda qoladi: xatoni
  tuzatib, tugmani yana bosiş kifoya. Paneldagi xabar bosilsa jadvalda şu hujjat ajratiladi; boşqa joyda tuzatib ötkazilgan
  hujjat paneldan özi çiqadi. Hammasi ötsa panel oçilmaydi, burçakda qisqa xabar çiqadi. API özgarmadi.
- **«Belgilanganlarni öçiriş» havolalarni töliq tekşiradi.** Tuzatildi: xususiyat qiymatida yoki registrning "har qanday
  hujjat" (`Document.*`) ölçovida turgan yozuv ogohlantirişsiz öçib ketardi va uzilgan havola qolardi; konstantada turgan
  yozuvda esa bazaning texnik xatosi çiqardi.
- Öçmagan yozuvda uni **qaysi yozuv uşlab turgani** aytiladi: hujjat raqami va sanasi, maʼlumotnoma nomi, konstanta yoki
  registr - foydalanuvçi tilida, bosib oçiladi (avval `Document.Sale (3)` çiqardi).
- Bir-biriga havola qilgan yozuvlar (kontragent va uning asosiy şartnomasi) ikkalasi ham belgilangan bölsa birga öçadi, avval
  heç qaçon öçmasdi. Öçirişga belgilanganlar körsatilgan röyxatda administratorga «Yana» menyusida şu sahifaga havola çiqadi. API:
  `POST /api/v1/trash/delete` javobida `reason`, `refs[].samples`, `refs[].more`; bitta sörovda 10 000 tagaça yozuv.
- **Orqa sana bilan kiritilgan hujjatning soati qoida bilan qöyiladi** (1C БП 3.0 kabi). Hujjat formasida sana boşqa kunga
  almaştirilsa, soat 12:00:00 böladi: avval forma oçilgan daqiqa qolardi va keçqurun kiritilgan kirim şu kunning sotuvidan
  keyin turib qolardi. Qölda qöyilgan soat saqlanadi, bugunga qaytarilsa joriy vaqt, saqlangan kunga qaytarilsa asl vaqti
  tiklanadi. Yangi kalit: hujjatda `time_of_day: "HH:MM" | start | end | keep`, masalan kirim kun boşiga (`start`); davr
  yopuvçi hujjatda standart qiymat kun oxiri. API, almaşuv va skript bergan vaqtga tegilmaydi.
- **Ketma-ketlik ölçov böyiça alohida yuritilişi mumkin** (1C «измерения последовательности»). Registrda yangi kalit:
  `sequence_by: [warehouse]`. Avval bitta ombordagi orqa sanali kirim butun bazadagi keyingi hujjatlarni qayta ötkazdirardi.
  Endi belgi qaysi ombor (taşkilot, tovar) buzilganini biladi, qayta ötkaziş esa faqat şunga boğliq hujjatlarga tegadi;
  köçiriş ikkinçi omborning keyingi hujjatlarini ham olib kiradi. «Ketma-ketlikni tiklaş» sahifasida buzilganlari nomi
  bilan körsatiladi. Guruhlari nomaʼlum bölsa yoki boşqa boşlaniş sanasi tanlansa, avvalgidek hammasi qayta ötkaziladi.
  Kalit yozilmagan konfiguratsiyada heç narsa özgarmaydi. **Şarti: hujjat natijasi faqat özi harakat yozgan guruhlarga
  boğliq bölsin.** Oy yopiş avvalgidek butun bazaga qaraydi. API: `GET /api/v1/repost` da `sequence_keys` (administratorga).

## 0.58.1 (2026-12-26)

- **Tuzatildi: maydon ixtiyoriy qilingandan keyin ham eski baza böş qiymatni rad etardi.** Majburiy maydon YAML'da
  `optional: true` qilinsa, moslaştiriş ustundagi NOT NULL'ni qoldirardi va hujjat böş maydon bilan saqlanmasdi (yangi
  bazada xato yöq edi). Endi çeklov olinadi: hujjat, tabel qismi va maʼlumotnoma uçun, SQLite va PostgreSQL. Maʼlumot,
  indekslar va taşqi kalitlar özgarmaydi. 0.58.0 gaça moslaştirilgan bazalar ham tuzaladi: dastur (.exe) birinçi
  oçilişda zaxira olib (`<baza>.before-update-<vaqt>.db`), server esa işga tuşişda. Maydonni majburiy qiliş avvalgidek
  bazani özgartirmaydi.
- **Baza böş qiymatni rad etsa, xabar maydonni aytadi**: "«Kontragent» maydoni töldirilmagan" - 4 tilda, SQLite va
  PostgreSQL uçun; forma şu maydonni belgilaydi. Avval faqat "Amalni bajarib bölmadi" çiqardi.
- **Tuzatildi: `visible_when` bilan yaşirilgan havola va rasm maydoni formada nomsiz qolib, qolgan maydonlarni surib
  yuborardi.** `form.layout` li formalarda esa aksinça, maydon yöqolib yozuvi qolardi, `view: label`, `view: radio` va
  `multiline` maydonlar ikki marta çiqardi. Endi maydon yozuvi va joyi bilan yaşiriladi, hamma maydoni yaşirilgan guruh
  ham körinmaydi. Konfigurator jonli körinişida şartli maydonlar tanlab olişga oçiq qoladi.

## 0.58.0 (2026-12-26)

- 0.57.0 alohida reliz qilinmagan: uning özgarişlari (zaxira rotatsiyasi tuzatilgani, Go 1.26.12 xavfsizlik tuzatişlari,
  yangiroq platforma kerakligi aniq aytilişi) ham şu versiyada, tafsiloti quyida öz bölimida.
- 0.56.1 va 0.56.2 dagi qayta ötkaziş tuzatişlari ham şu versiyada (quyida, öz bölimlarida).
- **Xato xabarlari hamma joyda oddiy tilda.** Avval saqlaş va ötkazişda "posting: CashOut...", UUID, "non_negative" kabi
  texnik matn çiqardi. Endi sabab foydalanuvçi tilida, sinonim va nomlar bilan: "«Asosiy bank hisobi»da yetmaydi: Summa,
  yetişmayapti 76 000 000", "«Tovarlar» jadvali, 3-qator: «Miqdor» töldirilmagan". Hujjat, maʼlumotnoma, guruhlab ötkaziş,
  qayta ötkaziş natijasi (endi keçikib ötganlarining sababi ham), kassa ekrani, Excel'dan yuklaş va fon vazifalarida bir xil.
  Texnik matn va `E-XXXXXX` kodi "Batafsil" ostida. Xato maydonga tegişli bölsa forma kerakli vkladkani oçib, maydonni
  qizil bilan belgilaydi va unga ötadi. Foydalanuvçi körmaydigan registr, maydon yoki maʼlumotnoma nomi xabarda çiqmaydi.
  `reject("...")` matnlari özgarmadi. API: xato javobiga `info` qöşildi (`api/README.md`), `error` va `code` avvalgidek.
- **Röyxatda guruhlab ötkaziş xulosasi tuşunarli böldi.** Avval allaqaçon ötkazilgan hujjatlar ham "Bajarilmadi" soniga
  qöşilardi va sabab texnik matnda çiqardi. Endi: "3 ta ötkazildi, 7 tasi avvaldan ötkazilgan edi". Haqiqatan ötmagani
  raqami (havola), sanasi va oddiy tildagi sababi bilan körinadi,
  texnik matn "Batafsil" ostida. Öçirişga belgilangan hujjatlar va savolga "Yöq" deyilganlari alohida sanaladi. Holatlar
  xato bölganda ham yangilanadi, xulosa esa yopilguniça yoki boşqa bölimga ötilguniça ekranda qoladi. "Ötkazişni bekor
  qiliş" da ham şunday. API özgarmadi.
- **"Hujjatlar ketma-ketligi buzildi" ogohlantirişi faqat kerak joyda.** Avval istalgan qoldiq registri yoki provodkaga orqa
  sana bilan yozilsa belgi qöyilardi: faqat kassa hujjatlari yuritilgan bazada ham qayta ötkaziş söralardi. Endi belgi
  faqat natijasi hujjatlar tartibiga bog'liq registrda qöyiladi. Standart qoida: registrda `lock_by` bölsa (FIFO partiyalar)
  va şu guruhda (tovar, ombor) keyin çiqim bölsa yoki orqa sanali çiqim keyin kelgan partiyadan olgan bölsa. Kassa, bank,
  qarz va provodka belgi qöymaydi. Registrda yangi kalit: `sequence: true` - keyingi istalgan harakat belgi qöyadi,
  `sequence: false` - hamişa yöq. **Tannarxni `lock_by` siz registrdan hisoblaydigan konfiguratsiyada `sequence: true`
  yozing**, aks holda ogohlantiriş çiqmaydi. Savdo'da: `Returnable`, `CurrencySettlements`, `CurrencyCash` - `true`,
  `Reserves` - `false`. Eski versiya qöygan belgi bir marta qayta ötkazilgaç özi öçadi.
- **Hujjatlar bog'lanişi oynasi (1C «Структура подчиненности»).** Hujjat formasida va röyxatdagi "⋯" menyuda yangi
  tugma: buyurtma -> sotuv -> tölov zanjiri bitta daraxtda, holati (ötkazilgan, qoralama, belgilangan) va ötiş havolasi
  bilan. Bog'laniş ikki manbadan: `ref: Document.X` maydonlari (sarlavha va tabel qismi) va "asosida kiritiş" izi.
  Bu izni platforma endi özi saqlaydi (`irmoq_doc_links`, hujjat bilan bitta tranzaksiyada) - sxemada havola maydoni
  bölmasa ham (masalan sotuv asosida tölov). **Bu versiyadan oldin asosida kiritilgan hujjatlarda iz yöq**, ular faqat
  havola maydoni orqali körinadi. API: `GET /api/v1/documents/{name}/{id}/structure`; buyruqlar panelida `structure`.
  Foydalanuvçi öqiy olmaydigan hujjatlar (rol, qator çeklovi, yaşirin maydon) körinmaydi. Çegara - 300 ta hujjat.
  Iz bazalar almaşuvida uzatilmaydi; SQLite -> PostgreSQL köçirişda köçadi.
- **Tuzatildi: dasturdan bir neça marta çiqib qayta kirilsa, sahifa 15 soniyagaça qotib qolardi.** Tark etilgan sahifa jonli
  yangilaniş oqimini band qilib turardi, brauzer esa bitta serverga 6 tadan ortiq ulaniş bermaydi. Endi oqim sahifa
  yopilganda uziladi, "Orqaga" bilan qaytilganda qayta ulanadi.
- `irmoq test -overlay <papka>`: konfiguratsiya testlari naşr qatlami bilan; qatlamning `tests/*.tengo` lari ham bajariladi.
- Tuzatildi: `irmoq-build` `packages:` işlatgan konfiguratsiyada (masalan Savdo) paketlarni dasturga qöşmasdi - exe
  "Tayyor" deyilardi, lekin işga tuşmasdi; `-overlay` bilan esa umuman yiğilmasdi. `auth.json`, `oidc.json`, baza va
  `tests/` endi `irmoq pack` dagidek dasturga tuşmaydi.
- Maʼlumot migratsiyasi skriptida `migrate.ensure_constant(nom[, qiymat])`: konstantaning amaldagi qiymatini qaytaradi,
  böş bölsa va qiymat berilgan bölsa yozadi (kiritilgan qiymat almaştirilmaydi). Matn, enum va havola konstantalari.
  `irmoq test` ham endi migratsiyalarni bajaradi - test bazasi dasturning yangi bazasi bilan bir xil. `irmoq run -apply-ddl`
  yangi SQLite bazada ham bajaradi.
- **Tuzatildi: forma skriptiga hujjat sanasi yuborilmasdi.** `on_change` va `form_commands` da `header.date` doim böş edi,
  şuning uçun (masalan) valyuta kursi hujjat sanasidagi emas, eng oxirgi kiritilgan qiymatdan olinardi.
- Skript sörovlarida (`query.run`) `&Now` va `&Today` berilmasa server vaqtidan töladi: forma, işlov, bot, HTTP servis va
  taşqi amal skriptlarida. Ötkaziş skriptida yöq - unda sana `period`.
- Funksional opsiya (`feature: hides:`) registr ölçovi, maʼlumot registri maydoni va hisobot ustunini ham yaşira oladi:
  `Register.Stock.org`, `InformationRegister.Prices.price_type`, `Report.Debts.org`. Yaşirilgan maydon şu manbali hisobotning filtrida va Excel eksportida ham körinmaydi. Hisobot ustunida bir neçta
  xil qiymat bölsa (opsiya işlatilib, keyin öçirilgan), ustun qoladi.
- Jamlanmali registrda (`totals: {enabled: true}`) ixtiyoriy ölçov (`optional: true`) işlaydi. Avval böş ölçovli hujjat
  `NOT NULL constraint failed: totals_...` xatosi bilan ötmasdi. PostgreSQL'da bunday registr uçun 15 yoki yangiroq versiya kerak
  (`UNIQUE NULLS NOT DISTINCT`), boşqa registrlarga talab özgarmadi.
- Excel blank: bir katakda bir neçta örinbosar bölsa (`{rows.item} {rows.variant} {rows.pack}`), böş qiymat örnida ortiqça probel qolmaydi.
- **Konfigurator: kod muharriri.** Muharrir (Monaco 0.52.2) endi dastur içida - internet kerak emas (dastur ~1,2 MB kattalaşdi).
  Yozayotganda skript kompilyatsiya qilinadi: xato qatorning özida va pastdagi "Muammolar" panelida körinadi. Maydon nomlari
  taklif qilinadi (`header.`, `row.`, `movements.Stock.add({`, `ref:`), F12 - taʼrifga (modul funksiyasi, obyekt) ötiş,
  YAML içidagi Tengo skripti kod sifatida böyaladi. "Tekşiriş" tugmasi butun konfigurasiyani, "Testlar" - `tests/*.tengo` ni
  tekşiradi. Funksional opsiya yaşirgan obyekt va maydonlar Konfiguratorda endi körinadi (`GET /metadata?all=1`, faqat administrator).
- **Konfigurator: obyekt amallari va qidiruv.** Daraxtdagi obyekt menyusida "Qayerda işlatilgan", "Nusxa", "Nomini
  özgartiriş" va "Öçiriş". Nom özgarsa YAML havolalari, Tengo skriptlari va sörovlar ham birga özgaradi; aniq bölmagan
  joylar (skriptdagi oddiy matn) belgilab beriladi. Bazada yozuvi bor obyekt va foydalanuvçiga berilgan rol nomi özgarmaydi.
  Nom özgartiriş va öçirişdan oldin konfigurasiya versiyasi avtomatik saqlanadi. `Ctrl+P` - obyekt yoki faylni tez oçiş,
  `Ctrl+Shift+F` - butun konfigurasiya matnidan qidiriş. Daraxtda "Umumiy modullar" va "Testlar". Daraxt endi diskdagi
  sxemani körsatadi: hali yuklanmagan özgariş bölsa, qayta yuklaş tugmasi ajratiladi.
- **Konfigurator: forma dizayneri.** Jonli körinişning özida element siçqonça bilan suriladi, maydonning öng çetini tortib
  kengligi özgartiriladi (ikki marta bosiş - avtomatik kenglik); daraxtdagi yoki joylanmagan element ham şu yerga taşlanadi.
  `Ctrl+C` / `Ctrl+X` / `Ctrl+V` - element va guruhlar, boşqa formaga ham. Tayyor şablonlar: "Şapka, jadval, jami", "Ikki ustun",
  "Vkladkalar" (maydon xossalari saqlanadi, `Ctrl+Z` qaytaradi). Körinişning ekran ölçami: kompyuter, planşet, telefon. Maydon va
  jadval ustunining `on_change` kodi şu yerdan oçiladi. Öçiq opsiya yaşirgan maydonlar ham körinişda bor.
- **Konfigurator: körinişi, sxema va sörov konstruktori.** Yorug' va qorong'i mavzu (yuqoridagi tugma; tanlov asosiy dastur
  bilan umumiy, standarti - tizimdagidek, yaʼni Windows yorug' bölsa Konfigurator ham endi yorug' oçiladi). Panellar çetidan
  tortib kattalaştiriladi, ölçam eslab qolinadi, ikki marta bosiş - standart ölçam. "Obyektlar boğlanişi" (daraxt ustidagi ⇄
  tugma va obyekt menyusi): obyektni kim işlatadi va u nimani işlatadi, "Hujjatlar va registrlar" - qaysi hujjat qayerga yozadi.
  "Sörov konstruktori" (hisobot konstruktorida va kod muharririning kontekst menyusida): jadval, maydon, şart, jami va tartib
  tanlanadi, jadvallar havola böyiça öz-özidan ulanadi, natija şu yerning özida sinab köriladi. Konstruktor yangi sörov yasaydi,
  mavjud matnni qayta oçmaydi.
- Tuzatildi: Konfiguratorda buxgalteriya registrining virtual jadvallari uçun mavjud bölmagan `line_no_*` ustunlari taklif qilinardi;
  sörov xatosining tafsiloti (qator, ustun, sabab) körsatilmasdi.
- Tuzatildi: formada kengligi berilgan havola maydonida "tanlaş" tugmasi körinmay qolardi.
- `irmoq check` Tengo skriptlarini ham kompilyatsiya qiladi: sintaksis xatosi - çiqiş kodi 1, nomaʼlum nom - ogohlantiriş.
- Tuzatildi: Konfigurator oçilayotganda daraxt qidiruviga yozilgan matn hisobga olinmasdi.

## 0.57.0 (2026-12-25)

- **Zaxira nusxalari: rotatsiya boşqa bazaning nusxalarini öçirmaydi.** Bitta papkada nomi umumiy boşlanadigan
  bazalar bölsa (`savdo` va `savdo-filial`), `keep_last` / `-backup-keep` ularning nusxalarini birga sanardi va
  kerakli nusxalarni öçirişi mumkin edi. Endi faqat `<baza>-<vaqt>` nomli öz nusxalari sanaladi. Umumiy papka
  işlatgan bölsangiz, nusxalar borligini tekşiring - öçgani tiklanmaydi. Turli papkadagi BIR XIL nomli bazalarga
  hamon alohida `directory` bering.
- PostgreSQL avtomatik nusxasi nomida baza nomi: `irmoq-pg-<baza>-<vaqt>.dump`. Avvalgi `irmoq-pg-<vaqt>.dump`
  fayllar papkada qoladi, lekin röyxatda körinmaydi va avtomatik öçirilmaydi (qaysi bazaniki ekani nomidan
  bilinmaydi) - keraksizini qölda öçiring.
- **Go 1.26.12**: Go standart kutubxonasidagi xavfsizlik tuzatişlari (`net/http`, `crypto/tls`, `html/template` va
  boşqalar; `govulncheck` 1.26.5 da IRMOQ kodiga tegişli 25 ta zaiflik körsatgan edi). `go.mod` dagi versiya CI va reliz
  yiğmasini ham belgilaydi. Tuzatiş mavjud dasturga faqat yangi yiğma bilan yetadi - dasturni qayta yiğing.
- **"Yangiroq IRMOQ kerak" aniq aytiladi.** Konfiguratsiyaning `min_platform` qiymati işlayotgan platformadan yuqori
  bölsa, nomaʼlum kalitlar röyxati örniga bitta xabar çiqadi: platformani yangilang. `min_platform` yozilmagan bölsa ham
  nomaʼlum kalit yoki `kind` xatosi boşida konfiguratsiya yangiroq platforma uçun yozilgan bölişi mumkinligi aytiladi.
  `irmoq check` past yoki yozilmagan `min_platform` uçun kerakli qiymatni maslahat beradi. Bu xabarlar 0.57.0 va
  undan yangi platformada çiqadi.
- Moslik namunasi `savdo-1.8.0-irmoq-0.57.0.db`.

## 0.56.2 (2026-12-26)

- **Qayta ötkazişda bitta hujjat qolganlarini töxtatmaydi**: öz sanasida qoldiq yetmagan hujjat (masalan tölov 10:04 da,
  pul esa şu kuni 15:45 da kelgan) navbatni töxtatib, undan keyingi hamma hujjat ötkazilmagan holda qolardi. Endi navbat
  oxirigaça boradi, ötmaganlari oxirida siljiş bölmaguniça qayta sinaladi. `non_negative` tekşiruvi özgarmadi: haqiqatan
  ötmaydigan hujjat yolğiz özi ötkazilmay qoladi.
- **Natija röyxatlari**: `POST /api/v1/repost` javobida `late` (öz vaqtida qoldiq yetmagan, oxirida ötkazilgan hujjatlar) va
  `failed_list` (ötmaganlari sababi bilan); `failed` avvalgidek birinçisi. Sahifada ikkalasi raqam, sana va havola bilan
  çiqadi. Oxirgi natija bazada saqlanadi (`GET /api/v1/repost` dagi `last`, faqat administratorga).
- **Sahifa yoki dastur oynasi yopilsa ham jarayon yarmida uzilmaydi**: server uni tugatadi, dastur esa tugaşini kutib
  yopiladi. Jarayon paytida ikkinçi işga tuşiriş va dasturni yangilaş rad etiladi (`repost_running`), qayta oçilgan sahifa
  uning tugaşini körsatadi (`running`).
- **Eski töxtagan navbat**: 0.56.1 va undan oldingi versiya qoldirgan navbat «Davom etiş» bilan tugaydi.
- Moslik namunasi `savdo-1.8.0-irmoq-0.56.2.db`.

## 0.56.1 (2026-12-24)

- **Ketma-ketlikni tiklaş navbati tuzoqqa tuşmaydi**: sanasi bir xil hujjatlar yaratilişga teskari tartibda ötkazilgan
  bölsa, «Davom etiş» har safar `later_document` xatosi bilan öşa hujjatda töxtardi va foydalanuvçi undan çiqolmasdi.
  Endi navbatdagi bekor qilişni keyingi hujjat bloklamaydi - keyingilarining hammasi navbatda. Töxtaş faqat haqiqiy
  sababda (masalan qoldiq yetmaydi).
- **Davom ettirişda navbat qayta tuziladi**: töxtab turgan paytda ötkazilgan yoki yangi yozilgan hujjatlar ham tartibga
  kiradi, sanasi surilgan hujjat yangi sanasi bilan ötadi. Töxtagan joydan oldingi davr özgartirilsa, hisob öşa sanadan
  boşlanadi.
- **Banner haqiqiy sonni körsatadi**: `GET /api/v1/repost` dagi `pending` - navbat uzunligi emas, haqiqatan ötkazilmagan
  hujjatlar soni. Foydalanuvçi hammasini özi ötkazgan bölsa, oddiy «Qayta ötkaziş» yana oçiq.
- **Röyxatdan guruhlab ötkaziş xronologik**: eskisidan yangisiga (bir xil sanada yaratiliş tartibida), guruhlab bekor
  qiliş teskari tartibda. Avval ikkalasi ham röyxat tartibida, yangisidan eskisiga borardi.
- Moslik namunasi `savdo-1.8.0-irmoq-0.56.1.db`.

## 0.56.0 (2026-12-20)

- **Ötkazilgan hujjatni tahrirlaş (1C «Записать» kabi)**: ötkazilgan hujjat formasi endi tahrirlanadi, «Saqlaş» va
  «Ötkaziş» uni yangi mazmun bilan qayta ötkazadi. Yangi amal `POST /api/v1/documents/{name}/{id}/repost`
  (`header`, `sections`, ixtiyoriy `version`, `interactive`/`confirmed`; ötkaziş va yoziş huquqi kerak). Tartib:
  ötkazişdan çiqariş -> yoziş -> ötkaziş; yoziş yoki ötkaziş xato bersa hujjat eski mazmuni bilan qayta ötkaziladi va
  foydalanuvçi asl xatoni köradi (masalan qoldiq yetmaydi). Oraliq bosqiçda qoldiq tekşirilmaydi - yakuniy holat
  ötkazişda tekşiriladi. Keyingi hujjat qayta ötkazişni bloklamaydi (1C kabi): ketma-ketlik şu sanadan buzilgan deb
  belgilanadi va «Ketma-ketlikni tiklaş» bilan tiklanadi; oddiy ötkazişdan çiqarişni esa avvalgidek bloklaydi.
  Taqiqlaş sanasi va yopilgan davr özgarmadi. Oddiy `PUT`
  ötkazilgan hujjatni hamon rad etadi (409 `already_posted`).
- Moslik namunasi `savdo-1.8.0-irmoq-0.56.0.db`.

## 0.55.0 (2026-12-20)

- **Forma maydonining körinişi `view:`** (Konfiguratorda «Вид»): `form: layout:` dagi `field` elementida `input`
  (standart), `label` (oddiy matn, doim faqat öqiş: havola - nomi, sana va son - formatlangan, enum - sinonimi) yoki
  `radio` (faqat enum va bool). Faqat taqdimot: ustun ham, API tekşiruvi ham özgarmaydi; bitta maydon ikki formada
  turliça körinişi mumkin. Turga mos kelmagan köriniş - sxema yuklaş xatosi (AGENTS.md 58-qoida).
- **Hujjat formasida Дата va Номер**: `{field: date}` va (`numbering:` bölsa) `{field: number}` formaning istalgan
  joyiga oddiy maydon kabi qöyiladi, masalan gorizontal guruhda yonma-yon. Joylanmaganlari avvalgidek tepada qoladi -
  eski formalar özgarmaydi.
- **Gorizontal guruhda ixçam maydon**: yorliq çapda, maydon öz kengligida, qator to'lsa keyingisiga ötadi;
  `stretch: true` (faqat gorizontal guruhning bevosita maydonida) maydonni qator bo'ylab çözadi. Vertikal guruhlar
  özgarmadi.
- **Forma dizayneri**: jonli köriniş standart holda pastda va töliq kenglikda (yon rejim ham bor, tanlov saqlanadi),
  balandligi formaga moslaşadi; «+ Добавить» oynasi (element turi röyxati), klaviatura (Ctrl+↑/↓, Delete, Insert,
  Ctrl+Z / Ctrl+Y, Ctrl+S), bekor qiliş va qaytariş (50 qadam), köp tanlaş (Ctrl va Shift bilan),
  «Сгруппировать» va «Сохранить и применить» (saqlab, sxemani darhol qayta yuklaydi).
- **Jurnalning qatʼiy şarti `where:`**: jurnal faqat havola qilingan maʼlumotnoma rekviziti berilgan qiymatga teng
  hujjatlarni körsatadi (masalan bank hujjatlari jurnali - faqat bank turidagi hisoblar); jurnal filtri, jurnaldan
  yaratilgan hujjatdagi şu maydon tanlovi va qoldiq paneli ham şu şart bilan toraytiriladi. Bu taqdimot, kiriş
  huquqi emas (çeklov uçun `row_access`). Röyxat API'sida yangi filtr `maydon__in=id1,id2` (faqat havola maydoni,
  köpi bilan 1000 ta).
- Moslik namunasi `savdo-1.8.0-irmoq-0.55.0.db`.

## 0.54.0 (2026-12-20)

- **Taqiqlaş sanasi harakatsiz hujjatda ham**: ötkazişdan çiqariş va öçirişga belgilaş taqiqlaş sanasini hujjat sanasi
  böyiça ham tekşiradi - registrga yozmaydigan ötkazilgan hujjat ham yopilgan davrda özgarmaydi (avval faqat
  harakatlar sanasi tekşirilardi).
- **Ötkaziş: oldindan öqilgan qoldiqlar ham qulflanadi** (`Input.Prefetch`): ular Commit oldidan qayta soliştiriladi,
  qulfsiz esa şu oraliqda boşqa hujjat qoldiqni özgartira olardi.
- **Taqiqlaş sanasi tranzaksiya içida qayta tekşiriladi**: ötkaziş va ötkazişdan çiqariş sanani Commit oldidan şu
  tranzaksiyada qayta öqiydi; PostgreSQL'da sanani yozuvçi (taqiqlaş sanasini qöyiş, davrni yopiş) tranzaksiya
  tugagunça kutadi (advisory lock). Davr yopuvçi hujjat taqiqlaş sanasini endi hujjat bilan bitta tranzaksiyada yozadi
  (avval Commit'dan keyin alohida yozilardi - yiqilsa hujjat ötkazilgan, davr esa yopilmagan qolardi); bekor qilinganda
  sana ham şu tranzaksiyada qaytariladi.
- **Mapping natijasini yoziş** (`chart-mappings/{nom}/materialize`): bir vaqtda bitta (takroriy so'rov - 409),
  manba va avval yozilgan qatorlar qulfdan keyin öqiladi - avval ikki parallel so'rov natijani ikki marta yozardi
  (PostgreSQL'da jamlanmadan ham ikki marta ayirilişi mumkin edi). Nishon hisoblari ötkaziş bilan bir xil kalit bilan
  qulflanadi; taqiqlaş sanasi yopgan davrga yozilmaydi (409 `period_locked`).
- **Hujjat bekor qilinganda undan hosil bölgan qatorlar ham öçiriladi** (şu tranzaksiyada, ötkazişdan çiqariş iziga
  ham yoziladi): mapping natijasi (nishon leder'dagi `mapping:<nom>` qatorlari) va hisob-kitob registridagi qayta
  hisoblaş tuzatişlari. Avval ular keyingi qayta yoziş/qayta hisoblaşgaça qolib, qoldiq va yig'indilarni buzardi.
- **Migratsiya: keyin qöşilgan bool rekvizit eski yozuvlarda `false`** (avval NULL): ular `?maydon=false` filtridan
  tuşib qolardi - masalan maʼlumotnomaga `hierarchical: true` qöşilgaç `is_group=false` röyxati böş çiqardi.
- **Migratsiya: olib taşlangan maydonning `id:` i qayta işlatilsa** yangi maydon böş boşlanadi - avval eski ustun
  maʼlumoti bilan unga qayta nomlanib yopişardi (xaritadagi eskirgan yozuv endi öçiriladi).
- **Yangilaşdan oldingi zaxira bir ötiş uçun bir marta**: sxema versiyasi yozilmay qolgan holatda (konfiguratsiya
  qatlami yuklanmagan yoki maʼlumot migratsiyasi yiqilgan) dastur har işga tuşişda bazaning yangi töliq nusxasini
  olardi; endi birinçi nusxa qayta işlatiladi.
- **Konfigurator "▶" va işlayotgan server**: jamlanma, audit va obyekt tarixi sozlamalari endi töliq quriladi va
  bitta atomik yozuv bilan almaştiriladi, tranzaksiya oçilgandagi sozlama oxirigaça işlatiladi. Avval xaritalar boşqa
  so'rovlar öqib turganda bittalab qayta yozilardi (maʼlumot poygasi; yozuv yarim sozlangan holatni körişi mumkin edi).
- **Eski saqlaş formatidagi baza rad etiladi**: format belgisi yöq yoki 1-2 formatdagi (v0.7.0 dan oldingi) fayl endi
  aniq xato bilan oçilmaydi va özgartirilmaydi. Avval u joriy format deb belgilanib, yangi format qadamlarisiz
  (masalan hujjat sanasi ustunisiz) buzuq holda oçilardi.
- **SQLite: jadvalni qayta quriş (buzuvçi rejimda tur özgarişi)**: keyin qöşilgan, eski yozuvlarda böş ustun endi
  qayta qurişni yiqitmaydi (NULL saqlanadi); tur özgargan ustundagi qiymat yangi turga (butun son, bool, sana) mos
  kelmasa migratsiya aniq xato bilan bekor qilinadi - avval "abc" butun son ustuniga jim yozilib, keyin röyxat xato berardi.
- **PostgreSQL migratsiyasi**: string uzunligi oşirilsa yoki enum'ga uzunroq qiymat qöşilsa ustun endi buzuvçi
  rejimsiz kengaytiriladi (avval yangi qiymat "value too long" bilan rad etilardi); kalit (PRIMARY KEY) ustuni
  buzuvçi rejimda ham jim öçirilmaydi (jadval kalitsiz qolardi) - aniq xato; `id:` böyiça qayta nomlangan havola
  ustunining FK cheklovi ham yangi nom oladi; bir qadamda qöşilgan ikki maʼlumotnomadan biri ikkinçisiga havola
  qilsa migratsiya endi yiqilmaydi (FK barça jadvallar yaratilgandan keyin qöşiladi); migratsiya tranzaksiyasi
  qulfni 15 soniyadan ortiq kutmaydi (uzoq tranzaksiya ortida server qotib qolmasin).
- **Konfigurator "▶"**: baza migratsiyasi saqlangandan keyin noyob indeks takrorlar tufayli yoqilmasa, endi yangi
  sxema qabul qilinadi va administratorga ogohlantiriş körsatiladi - avval "▶" rad etilar, baza esa yangi sxemada
  (masalan ustun qayta nomlangan) qolib, har yozuv "noma'lum ustun" bilan yiqilardi. Buzuvçi rejim tasdiqidan oldin
  nima bajarilişi (qaysi ustun öçiriladi, qaysi tur özgaradi) körsatiladi; SQLite'da buzuvçi migratsiyadan oldin
  bazaning töliq nusxasi olinadi (`<baza>.before-destructive-<vaqt>.db`).
- **Registr rekviziti/resursi, konstanta yoki topşiriq maydonini olib taşlaş endi bazani rad etmaydi** (dastur
  qayta yiğilganda ham, Konfigurator "▶" da ham): ustun maʼlumoti bilan saqlanadi va NULL qabul qiladigan bölib
  qoladi, öçiriş - faqat buzuvçi rejimda. Avval dastur bunday bazani oçmas va yangi böş baza taklif qilardi. Kalit
  (PRIMARY KEY) ustunini, masalan maʼlumot registri ölçovini olib taşlaş hamon rad etiladi.
- **Qayta nomlangan maʼlumotnoma, hujjat yoki tabel qismi endi jim emas**: migratsiya yangi (böş) jadval yaratadi,
  eski maʼlumot köçmaydi - endi hisobotda (dastur jurnali, Konfigurator "▶" javobi) eski jadval yozuvlari soni bilan
  ogohlantiriş çiqadi. Obyektni maʼlumoti bilan qayta nomlaş hali qöllab-quvvatlanmaydi.

## 0.53.0 (2026-12-20)

- **Almaşuv xabarini qabul qiliş atomik**: xabar yoki töliq qöllanadi, yoki hech narsa. Avval ötkazilgan hujjatlar
  oldin ötkazişdan çiqarilardi, keyin maʼlumot yozilardi - yozuv yiqilsa hujjatlar ötkazilmagan (qoldiqsiz) qolardi;
  bitta hujjatni ötkazişdan çiqarib bölmasa, u jim taşlab ketilardi va uning özgarişi endi hech qaçon kelmasdi.
  Endi yiqilişda şu xabar uçun ötkazişdan çiqarilgan hujjatlar eski mazmuni bilan qayta ötkaziladi, xabar "qabul
  qilingan" deb belgilanmaydi va keyingi sinxronlaşda qayta yuboriladi. Hujjat shu bazada versiya bilan yoziladi:
  oraliqda kimdir uni özgartirsa yoki ötkazsa - xabar bekor (avval harakatlar ikki marta yozilişi mumkin edi).
  Ötkazişdan çiqarib bölmaydigan hujjat endi butun xabarni töxtatadi (aniq sabab bilan). Maʼlumot qabul qilingandan
  keyingi ötkaziş xatosi (masalan bu bazada qoldiq yetmasa) avvalgidek `post_errors` da körsatiladi.

## 0.52.0 (2026-12-20)

- **Maʼlumotnoma va hujjat maydonida decimal aniqligi özgarsa, qiymat endi jim yaxlitlanmaydi** (tekşiruv H8): avval
  `price decimal(18,2)` -> `(18,4)` qilinsa ustun eski turda qolar va yangi "1.2345" jim "1.23" bölib saqlanardi.
  Endi standalone dastur va Konfigurator "▶" ustunni yangi turga keltiradi, eski qiymatlar aniq köçiriladi
  (1.23 -> 1.2300). Aniqlik kamaysa va biror qiymat yangi turga sig'masa - aniq xato (qaysi ustun, nechta qiymat,
  namuna), hech narsa özgarmaydi. Hujjat tabel qismlari ham; registrlar uçun dastur avvalgidek aniq sabab bilan töxtaydi.

## 0.51.0 (2026-12-20)

- **Hujjatga keyin `numbering:` qöşilsa SQLite bazali dastur endi oçiladi** (tekşiruv H4): SQLite mavjud jadvalga
  UNIQUE ustun qöşmaydi, şuning uçun dastur har ishga tuşişda xato berib, yana bitta zaxira olardi. Endi ustun
  UNIQUE'siz qöşiladi, noyoblik alohida indeks bilan. Raqamlaş qöşilgunça yaratilgan hujjatlar raqamsiz qoladi,
  yangilari 000001 dan raqam oladi (ikkala rejim: `assign: create` va `post`).
- **Enum maydoniga yangi qiymat va hujjatga yangi holat endi işlaydi** (tekşiruv H6): avval migratsiya bazadagi
  `CHECK (ustun IN (...))` çeklovini yangilamasdi - yangi qiymat "CHECK constraint failed" bilan rad etilardi
  (buzuvçi rejim ham yordam bermasdi). Endi standalone dastur va Konfigurator "▶" çeklovni sxemaga keltiradi:
  SQLite'da jadval joriy taʼrifidan qayta quriladi (maʼlumot va indekslar özgarmaydi), PostgreSQL'da çeklov
  almaştiriladi. Qiymat olib taşlansa va u bazada uçrasa - aniq xato (qaysi ustun, qaysi qiymat, nechta yozuv),
  hech narsa özgarmaydi. Maʼlumotnoma, hujjat (holatlar ham), registr va maʼlumot registri.
- **Moslaştiriş xato bersa, şu oçişda yangilangan saqlaş formati ham bekor böladi**: platforma ham, konfiguratsiya ham
  birdaniga yangilanganda tuzilma tekşiruvidan ötgan özgariş moslaştirişning özida xato bersa (masalan ishlatilgan enum
  qiymati olib taşlangan), baza format yangilanişidan oldingi zaxiradan avtomatik tiklanadi va eski dastur uni oçadi.
  Avval baza yangi formatda, eski sxema versiyasida qolardi - ikkala dastur ham uni oçmasdi.

## 0.50.0 (2026-12-20)

- **Standalone dastur registr tuzilmasi özgarişini endi ötkazib yubormaydi** (tekşiruv H3): qayta yiğilgan dastur
  registr, jamlanma va maʼlumot registri jadvallarini ustunma-ustun soliştiradi. Resurs aniqligi (masalan 3 -> 2 xona),
  jamlanmali registr yoki maʼlumot registriga yangi ölçov, eski yozuvlarda bös qoladigan yangi ölçov, enum qiymatlari
  özgarsa - dastur oçilmaydi va qaysi jadvalda nima özgarganini aytadi. Avval bunday özgariş "0 özgariş" bölib ötardi,
  keyin har ötkaziş xato berardi yoki hisobot jim notöğri çiqardi. Yangi resurs va rekvizit avvalgidek avtomatik
  qöşiladi; registrga yangi ölçov - maʼlumot migratsiyasi (`app.yaml migrations`, `fill_null`) bilan. Konfigurator "▶"
  bu özgarişlarni avvaldan rad etardi.
- **Rad etilgan oçiş bazani özgartirmaydi** (tekşiruv H7): tuzilma mosligi endi saqlaş formatini yangilaşdan OLDIN
  tekşiriladi. Avval eski formatdagi baza yangi dasturda rad etilsa ham format yangilanib qolardi va eski dastur ham
  uni "yangiroq format" deb oçmasdi.

## 0.49.0 (2026-12-19)

- **Qoldiq nazorati dastur sozlamasiga bog'lanadi**: `non_negative: {unless: <bool konstanta>}` - konstanta yoqiq
  bölsa resurs qoldig'i manfiy bölişi mumkin (ötkazişda ham, bekor qilişda ham tekşiruv öçadi), öçiq bölsa
  `non_negative: true` kabi. Konstanta yöq yoki bool bölmasa - yuklaş xatosi; bazada qiymat yozilmagan bölsa
  konstantaning `default` qiymati olinadi. Bu şaklni 0.48.0 öqiy olmaydi: uni işlatadigan konfiguratsiya
  `min_platform: "0.49"` yozişi kerak. Savdo'da bu sozlama ataylab yöq (FIFO tannarxi qoldiqsiz
  sotuvda nomaʼlum bölib qoladi) - Savdo özgarmadi, moslik namunasi `savdo-1.8.0-irmoq-0.49.0.db`.

## 0.48.0 (2026-12-19)

**Xatti-harakat özgarişi** (yangilaşdan oldin örqing): bir xil vaqtda ötkazilgan hujjatlar endi teskari tartibda
bekor qilinadi; `non_negative` eʼlon qilingan registrda qoldiqni manfiy qiladigan ötkaziş va bekor qiliş rad etiladi.
Savdo 1.8.0 (shu platformani talab qiladi) tovar, kassa va bank qoldiqlarida uni yoqadi.

Yangi:
- `non_negative: true` - qoldiq registri resursida (register, type: balance): qoldiq manfiy bölmasin (tovar, kassa).
  Platforma uni har yozuvda tekşiradi - ötkazişda ham, bekor qilişda ham (1C UT "Контроль остатков" bilan bir xil
  maʼno: jorij qoldiq, sanadan mustaqil). Şu amal kamaytirgan kalitning qoldig'i manfiy bölsa, butun amal rad
  etiladi (422 `insufficient_stock`). Qoldig'i allaqaçon manfiy kalitga kirim rad etilmaydi (xatoni tuzatiş mumkin).
  Bu orqa sanali sotuvni ham uşlaydi: kirim 10-sanada, sotuv 5-sanada - kirimni bekor qiliş endi qoldiqni manfiy
  qilmaydi. `non_negative: false` - manfiy qoldiq ongli ravişda ruxsat (qarzlar). Eʼlon qilinmagan resursda
  xatti-harakat özgarmaydi. Aylanma, hisob-kitob va buxgalteriya registrlarida va o'lçovda - sxema xatosi.
- Savdo 1.8.0: tovar (Stock, Batches), kassa va bank (Cash, CurrencyCash), qaytariş mumkin bölgan miqdor
  (Returnable) qoldiqlarida `non_negative: true`; qarzlar va buyurtma qoldiqlarida `false`; `min_platform` 0.48.
  `kassa` paketi 1.1.0 (PosCash, PosReturnable - `true`; `min_platform` 0.48).
- Hujjatlarni qayta ötkaziş (`POST /api/v1/repost`) bekor qiliş bosqiçida `non_negative` ni tekşirmaydi: navbatdagi
  hujjatlar oxiridan bekor qilinib darhol qayta ötkaziladi, oradagi vaqtinçalik manfiy qoldiq xato emas; haqiqatan
  yetmagan tovar qayta ötkazişda uşlanadi. Filiallar almaşuvida tekşiruv qoladi (u yerda bekor qiliş va qayta
  ötkaziş bitta tranzaksiyada emas - rad etilgan hujjat yangilanmaydi va xatolar röyxatida körinadi).
- `irmoq check` maslahati: qoldiq registri resursida `non_negative` eʼlon qilinmagan bölsa, röyxat va tavsiya
  çiqadi (xato emas). Yangi dasturçi va SI uçun qoida `docs/BUILD_APP.md`, `cmd/irmoqdemo/schema/AGENTS.md` va
  `irmoq langref` da.

Tuzatişlar:
- Bekor qiliş şarti endi faqat qoldiqni KAMAYTIRADIGAN bekor qilişni (kirimni bekor qiliş) keyingi hujjat bilan
  töşadi. Qoldiqni faqat oşiradigan bekor qiliş (sotuvni, çiqimni bekor qiliş; qoldiq registri) keyingi hujjat
  bölsa ham bajariladi va ketma-ketlik şu sanadan buzilgan deb belgilanadi (FIFO tannarxi uçun qayta ötkaziş -
  `POST /api/v1/repost`, 1C "Восстановление последовательности" kabi). Avval orqa sanali sotuv va undan keyingi
  kirimni bekor qilib bölmasdi - ikkalasi bir-birini töşib qolardi.
- Bekor qiliş şarti bir xil vaqtdagi hujjatni körmasdi: kirim va sotuv bir daqiqada yozilgan bölsa (forma sanani
  daqiqagaça beradi), `period >` sotuvni "keyingi" deb hisoblamas, kirim bekor qilinib qoldiq manfiy bölardi; xuddi
  şunday buxgalteriya registrida. Endi bir xil vaqtdagi hujjat ham "keyingi" hisoblanadi, agar u keyinroq ötkazilgan
  bölsa (harakat va provodka id'lari ötkaziş paytida UUIDv7 bilan yaratiladi - ötkaziş tartibini beradi). Bir xil
  vaqtdagi ikki hujjat bir-birini töşmaydi: avval keyinroq ötkazilgani bekor qilinadi.
  **Xatti-harakat özgarişi:** bir xil vaqtda ötkazilgan hujjatlarni endi teskari tartibda bekor qiliş kerak (avval
  ixtiyoriy tartibda bekor qilinardi va qoldiq buzilardi). Xato xabari qaysi hujjatni avval bekor qilişni körsatadi.

## 0.47.1 (2026-12-19)

Tuzatişlar (2026-12-19 tekşiruvi natijalari):
- Migratsiya: nomi `check`, `unique`, `constraint`, `primary`, `foreign` sözi bilan boşlanadigan maydon
  (`check_number`, `checked`, `unique_code` ...) jadval çeklovi deb öqilib, migratsiyaga körinmay qolardi: buzuvçi
  rejimda (`-allow-destructive`) ustun maʼlumoti bilan öçirilardi, oddiy rejimda esa şunday maydoni bor registrga
  yangi rekvizit qöşilganda baza rad etilardi. Endi qator turi birinçi söz böyiça aniqlanadi.
- Migratsiya: `id:` böyiça qayta nomlaş yangi yaratilgan (yoki sxemasi hali özgarmagan) bazada "yangi ustun" deb
  öqilardi - eski qiymat taşlandiq ustunda qolar, yangi ustun böş bölar, har yangi yozuv xato berardi. Sabab: maydon
  identifikatorlari xaritasi (`irmoq_schema_fields`) faqat migratsiya işlaganda töldirilardi. Endi xarita baza
  yaratilganda, har işga tuşişda (`standalone`, `irmoq run`), Konfigurator "▶" da va PostgreSQL'ga köçirişda
  yoziladi (`Engine.SyncFieldIDs`). Çeklov: şu tuzatişdan OLDIN yaratilgan baza qayta nomlaşdan oldin kamida bir marta
  yangi platforma bilan (eski maydon nomi bilan) oçilgan bölişi kerak - aks holda eski nom nomaʼlum.
- Migratsiya: mijoz qatlami yuklanmagan (dastur asos konfiguratsiya bilan oçilgan) holatda `-allow-destructive`
  qatlam qöşgan barça ustunlarni maʼlumoti bilan öçirardi. Endi bu holatda buzuvçi migratsiya bajarilmaydi
  (ogohlantiriş jurnalga yoziladi); avval qatlam tuzatiladi.
- Ötkaziş: ixtiyoriy (`optional: true`) registr ölçovi böş qolganda (bazada NULL) şu kalit qoldig'i NOL öqilardi -
  `balances.<Registr>.get/list` va qulfdan keyingi qayta tekşiruv NULL ni `=` bilan soliştirardi. Natija: qoldiq
  nazorati xato rad etardi ("qarz yetmaydi: 0"), bekor qiliş şarti esa keyingi harakatni körmay hujjatni bekor qilib
  yuborardi. Endi kalit soliştiruvi NULL uçun `IS NULL` (ikkala baza: qoldiq, röyxat filtri, keyingi harakat
  tekşiruvi). Jamlanma (`totals`) yoqilgan registrda böş ixtiyoriy ölçov hamon aniq xato beradi.
- Ötkaziş: hujjatning faqat tabel qismi tahrirlanganda versiya oşmas va tekşirilmas edi; ötkaziş esa hujjat mazmunini
  oldindan öqib, versiyani keyin özi qayta öqirdi. Natijada bir vaqtdagi tahrir va ötkazişda hujjat bilan registr
  farq qilişi mumkin edi (hujjatda 8, registrda 5), ötkazilgan hujjat tahrirlanib qolişi ham. Endi har tahrir
  versiyani tekşiradi va oşiradi, ötkaziş esa mazmun öqilgan versiyaga bog'lanadi (`posting.Input.ExpectVersion`):
  orada tahrir bölsa - 409, hech narsa yozilmaydi (forma, REST, işlov, taşqi sinxronlaş, ketma-ketlikni tiklaş).
- Jamlanma: Konfigurator "▶" bilan registr yoki buxgalteriya registrida `totals` yoqilganda jamlanma harakatlardan
  qayta qurilmasdi - jadval böş qolib, keyingi harakatlar faqat özini qöşar va qoldiq doimiy notöğri çiqar edi (qoldiq
  5, jamlanma yoqildi, kirim 2 - qoldiq 2; qayta işga tuşirgaç ham). Endi yangi yoqilgan jamlanma "▶" da qayta
  quriladi. Jamlanma öçirilgan registrning eski jamlanma jadvali böşatiladi (keyin qayta yoqilsa noldan quriladi,
  eskirgan qatorlar işlatilmaydi). PostgreSQL'da "▶" jamlanma, tarix va audit sozlamalarini umuman yangilamas edi
  (`ConfigureTotals` imzosi farqi) - tuzatildi; PostgreSQL'da jamlanmani qayta quriş paytida registr yozuvdan qulflanadi.
  Avval şu yöl bilan buzilgan baza özi tuzalmaydi: `irmoq run -totals check`, kerak bölsa `-totals rebuild`.
- Migratsiya: sxemadan olib taşlangan maydonning ustuni (buzuvçi rejimsiz) maʼlumoti bilan saqlanardi, lekin NOT NULL
  bölib qolardi - şu jadvalga yangi yozuv (yangi element, yangi hujjat) `NOT NULL constraint failed` bilan rad
  etilardi. Endi bunday ustun saqlanadi va NULL qabul qiladigan qilinadi (OneBase'dagi kabi; PostgreSQL - `DROP NOT
  NULL`, SQLite - jadval özining joriy taʼrifidan qayta quriladi, faqat şu ustunlar özgaradi). Maydon sxemaga
  qaytarilsa eski qiymatlar yana körinadi; ustunni maʼlumoti bilan öçiriş - hamon faqat `-allow-destructive`.
  Kalitga (PRIMARY KEY) kiruvçi ustunga tegilmaydi. Migratsiya hisobotida yangi özgariş turi `relax_column`.

## 0.47.0 (2026-12-18)

Yangi:
- Röyxat va hisobotni отбор bilan oçiş (OneBase "Открыть список/отчёт с отбором"):
  - manzilda qat'iy отбор: `#/document/Sale?customer=<id>` - maʼlumotnoma, hujjat, topşiriq, registr (qoldiq - faqat
    ölçovlar) va maʼlumot registri röyxatlari şu отбор bilan oçiladi, tepada "Отбор: ... [Снять отбор]", yorliq nomida
    ham; hisobot parametrlari havoladan töldirilib darhol tuziladi;
  - formada "Перейти" tugmalari: maʼlumotnoma va hujjat YAML'ida `related: [{name, synonyms, open: Document.X | Report.Y |
    Register.Z ..., filter: {maydon: $id | $maydon | matn}}]`; nişon va filtr kalitlari yuklaşda tekşiriladi; buyruqlar
    panelida `related:<nom>`; havola maydoni bo'ş bölsa tugma öçiq;
  - skriptda `link.list(obyekt, filter)`, `link.report(nom, parametrlar)`, `link.form(obyekt, id)` - manzil matni
    (kalitlar tekşiriladi); işlovda `open_list / open_report / open_form` - bajarilgaç sahifa oçiladi (bittadan köp
    bölsa tugmalar, köpi bilan 5); `notify(kimga, matn, havola)` - bildirişnoma yopilguncha turadi va "Открыть" bilan
    oçiladi.
- Demo: kontragentda "Продажи покупателю", "Поступления от поставщика"; tovarda "Движения", "Остаток товара";
  işlov `CustomerSales`.

## 0.46.0 (2026-12-18)

Yangi:
- Tahminiy matn soliştiriş (OneBase `РасстояниеЛевенштейна`): skriptda `text_distance(a, b)` - Levenşteyn masofasi
  (qöşiş, öçiriş, almaştiriş soni; "кот"/"кит" - 1) va `text_similarity(a, b)` - öxşaşlik foizi (decimal 0..100).
  Import qilingan kontragent yoki tovar nomidagi xatoni topiş uçun. Harflar Unicode belgisi böyiça (kirill to'g'ri),
  katta-kiçik harf hisobga olinadi - normallaştiriş va çegara çaqiruvçi kodda. Çegara: matn <= 4 MiB, uzunliklar
  köpaytmasi <= 1 000 000. `import("irmoq")` modulida ham; Konfigurator avtotöldiriş va til maʼlumotnomasida bor.
- Kiruvçi poçta (OneBase `ПолучитьПисьма`): `app.yaml mailboxes: [{name, synonyms}]` - faqat quti nomi; protokol (POP3
  yoki IMAP), server, port, şifrlaş (TLS, STARTTLS, yöq), login, parol va IMAP papkasi - "Настройки -> Интеграции ->
  Почтовые ящики" sahifasida (administrator; parol API javobida qaytarilmaydi, `${env:NOM}` ham), "Проверить
  подключение" kiriş va qutidagi xatlar sonini körsatadi. Işlov skriptida `mail.receive(quti[, {skip, max, max_size,
  mark_seen}])` - xatlar `{id, message_id, from, from_name, to, subject, date, text, html, attachments: [{name,
  content_type, size, text, encoding, bytes}]}`; ilovani `ai.extract` ga (`file`) beriş mumkin. Xatlar serverdan
  HEÇ QAÇON öçirilmaydi, IMAP xatni o'qilmagan qoldiradi (`mark_seen: true` - belgilaydi); "yangi"ligi `id` böyiça
  (POP3 - UIDL, IMAP - `UIDVALIDITY:UID`): olinganlarini hujjat yoki maʼlumotnoma maydonida saqlab, keyingi safar
  `skip` da beriladi. Sertifikat doim tekşiriladi; xato matnida parol bo'lmaydi. Kodirovkalar: UTF-8, Windows-125x,
  KOI8-R/U, CP866, ISO-8859; quoted-printable va base64. Çegaralar: bir çaqiruvda 500 xatgaça (standart 50), xat
  50 MB gaça (standart 10 MB, kattarog'i ötkazib yuboriladi), bir işga tuşirişda 10 çaqiruv. Reglament işi orqali
  avtomatik öqiş mumkin. Yangi bog'liqlik: `golang.org/x/text` (faqat `encoding/charmap`).

## 0.45.0 (2026-12-18)

Yangi:
- "Настройки -> Название программы и окна" (`#/branding`, administrator; sozlama `settings/shared/ui/branding`):
  oyna sarlavhasi (standarti endi `IrmoqDev`, avval `IRMOQ`), yuqori çap burçakdagi dastur nomi (böş bo'lsa -
  konfiguratsiyadagi nom) va uni yaşiriş (belgi qoladi). Brauzerda sarlavha - `document.title`, WebView2 oynasida -
  dastur bergan `irmoqSetWindowTitle` funksiyasi orqali (sahifa yuklanganda qöyiladi).
- Hujjat faqat boşqa hujjat asosida (OneBase `interactive_create`): hujjat YAML'ida `interactive_create: false` -
  qölda yaratiş ("Создать", nusxa olish, menyudagi "Создать" bloki, jurnal va dashbord tugmalari) faqat rolida `create`
  amali bor foydalanuvçiga (`documents: {Sale: [read, write, post, create]}`) va administratorga. Qolganlar hujjatni
  "asosida kiritish" (`based_on`, 1C manbasi ham) orqali yaratadi: saqlaş tanasida `based_on: {source, source_id}` yoki
  `{onec, object}` belgisi tekşiriladi (manba e'lon qilingan, mavjud va foydalanuvçi uni öqiy oladi), aks holda 403
  `create_from_base`. Kod orqali yaratiş (işlov, HTTP servis, almaşuv, sinxronlaş) özgarmaydi. `/metadata`:
  `documents[].can_create`, `interactive_create`. Konfigurator: "Прочее" vkladkasida belgi.
- Muddat maydoni (OneBase "Поле-срок с подсветкой"): sana maydonida `deadline_warn: 30` (daqiqa) yoki `2h`, `3d` -
  muddatgaça şundan kam qolsa maydon sariq, ötgan bo'lsa qizil; formada (har 30 soniyada yangilanadi) va ro'yxat
  kataklarida, brauzer soati böyiça. Bajarilgan topşiriq va öçirişga belgilangan yozuv belgilanmaydi. Faqat interfeys.
  `/metadata`: maydonda `deadline_warn` (daqiqa). Demo: `FollowUp.due` - 1 kun.
- Ro'yxat qidiruvi maydonlari (OneBase `search_fields`): ma'lumotnoma va hujjat YAML'ida `search_fields: [title, tin,
  contacts.value]` - ro'yxat qidiruvi, tanlov maydoni va global qidiruv (Ctrl+K) aynan şu maydonlar böyiça; hujjatda
  tabel qismi matn maydoni `qism.maydon` ham (masalan qatordagi izoh yoki kontakt) - bir neçta mos qator hujjatni bir
  marta beradi, sahifalaş, sanagiçlar va qator ruxsati özgarmaydi. Raqamlanadigan hujjatda raqam doim qidiriladi.
  Kalit yo'q - avvalgi tarkib (barça matn maydonlari), `search_fields: []` - qidiruv öçiq. Havola, son, takror va
  noma'lum yöl yuklaşda xato. Saqlaş: `storage.OpChildContains` (ikkala baza). `/metadata`: `search_fields`.

Tuzatildi:
- WebView2 yöq kompyuterda dastur oynasiz fonda qolardi (mijozda Edge 92): `msedge --app` darhol tugasa, platforma buni
  "oyna boşqa brauzer jarayoniga topşirildi" deb tuşunib kutib turardi, exe fayli band qolardi. Endi jarayon darhol
  tugasa interfeys sahifasi so'ralişi 15 soniya kutiladi (`api.Server.UIOpened`); so'ralmasa WebView2 örnatiş taklif
  qilinadi (yoki dastur yonidagi `WebView2` papkasi ulanadi) va dastur öz oynasida oçiladi, bo'lmasa nima qiliş kerakligi
  yozilgan xabar çiqadi va dastur yopiladi (`standalone/appwindow_check.go`).

Ma'lum:
- `irmoq-build` `packages:` ni (masalan Savdo'dagi `kassa`) qöşmaydi - bunday konfiguratsiya `irmoq pack` bilan yiğiladi.

## 0.44.0 (2026-12-16)

Yangi:
- Hisoblar rejasi: Konfiguratorda qoşilgan oldindan belgilangan hisob sxemani qayta yuklaşda bazaga yoziladi (avval faqat
  birinçi işga tuşişda). Dastur işga tuşganda yetişmayotgan oldindan belgilangan hisoblar qoşiladi, mavjudlari
  (buxgalter özgartirgan nomi bilan) tegilmaydi; kodi dasturda qoşilgan hisob bilan band bo'lsa - qoşilmaydi, logda "DIQQAT".
- `choice_filter: [{in_hierarchy: [...]}]` - `ref: ChartOfAccounts.X` maydonida tanlov guruh(lar) içidagi hisoblarga
  cheklanadi (nom yoki kod; dasturda qoşilgan hisoblar ham). Nomaʼlum guruh yuklaşda rad etiladi.
- `query.account("Catalog.X", id, "maydon", standart)` - elementning hisob maydoni, bo'lmasa guruhlari (yuqoriga), bo'lmasa
  standart hisob; `in_hierarchy` tekşiriladi. Natija - hisob ID'si. 1C "Счета учета номенклатуры" tamoyili: provodka
  hisobi skriptda qotirilmaydi, maʼlumotnomada tanlanadi.
- `packages/period_close` - oyni yopiş: `Document.PeriodClose` (`YOP-`) va `close(ctx)` moduli. Moliyaviy natija
  guruhlaridagi hisoblar (dasturda qoşilganlari ham) subkonto böyiça natija hisobiga yopiladi; yil oxirida natija hisobi
  taqsimlanmagan foydaga ötadi. Dastur registr va guruhlarni `document_extension` bilan beradi. Namuna:
  `examples/period-close-mini`.

## 0.43.0 (2026-12-16)

Yangi:
- Taşqi kontur (B55; 1C "внешние отчёты и обработки", OneBase `extform`): "Настройки -> Внешние отчёты и обработки"
  (`#/ext-files`, administrator) - mijozga xos hisobot (`kind: report`), işlov (`kind: processor`) va bosma şakl
  (`kind: document_extension` faqat `print_forms:` bilan) faylini asosiy konfiguratsiyaga tegmasdan yuklaş, öçirib qöyiş,
  yoqiş, yuklab oliş (boşqa bazaga köçiriş) va öçiriş. Fayllar sxemaning `external/` papkasida (standalone dasturda -
  bazadagi qatlamda), asos fayllarga tegmaydi - yetkazuvçi yangilanişida birlaştiriş ziddiyati yöq. Har özgarişdan keyin
  sxema tekşiriladi va darhol qöllanadi, xato bo'lsa fayl avvalgi holiga qaytadi. API: `GET/POST /api/v1/ext-files`,
  `GET/DELETE /api/v1/ext-files/{file}`, `POST .../{file}/enabled`.
- `kind: document_extension` endi `print_forms:` bilan skriptsiz ham bo'lişi mumkin: asos hujjatga bosma şakl qöşadi
  (nomi hujjatning öz şakllari bilan to'qnaşsa - yuklaşda xato).
- Konfiguratorda SI yordamçi (B56; OneBase "ИИ-помощник в конфигураторе"): "ИИ-помощник" tugmasi - so'z bilan tavsif,
  model sxema fayllarini öqiydi (`list_files`, `read_file`, `language_reference`) va özgarişni taklif qiladi
  (`propose_file`; har taklifdan keyin butun sxema tekşirilib natija modelga qaytadi). Takliflar YOZILMAYDI: farq
  (qatorma-qator) körsatiladi, administrator fayllarni belgilab "Принять выбранные" bosadi - hammasi bir yo'la yoziladi va
  tekşiriladi, xato bo'lsa hech narsa qolmaydi; kuçga kiritiş - odatdagi "▶". SI sozlamasi - "Система -> ИИ-помощник"
  (provayder va kalit). API: `POST /api/v1/configurator/ai`, `POST /api/v1/configurator/ai/apply`.

Savdo 1.6.0 (B58): valyuta hisobi (BHMS 22) - qarang `configs/savdo/releases/1.6.0.md`.

## 0.42.0 (2026-12-16)

Birlaştiriş:
- Ikki parallel shox birlaştirildi: GitHub'dagi 0.40.0 (buxgalteriya registrining `BalanceAndTurnover`, hisobotda havola
  parametri tanlovi) va 0.41.0 (`param_synonyms`) hamda lokal 0.40.0-0.40.4 (örnatilgan "Настройки" bölimi,
  "Еще больше возможностей", WebView2, anonim statistika). 0.41.0 dagi alohida "Tizim sozlamalari" sahifasi örniga
  örnatilgan "Настройки" bölimi qoldi (u administrativ sahifalarni ham ustunlarga ajratadi).

Yangi:
- Sörov tili: `TOTALS ... BY ustun HIERARCHY` (1C "ИТОГИ ... ИЕРАРХИЯ") - hisoblar rejasi yoki guruhli maʼlumotnoma böyiça guruh
  qatorlari ota zanjiri bilan (0100 -> 0110, 2900 -> 2910). Aylanma-saldo vedomosti 1C'dagidek: guruh jami va hisoblar.
- `query:` hisobotida TOTALS daraxti endi asosiy jadval içida çiziladi (guruh qatorlari qalin, "Итого" pastda), alohida
  "Итоги" jadvali yöq; nol jamlanma - böş katak; böş natijada NULL qatori çiqmaydi.
- Hisobot ustunlari "Guruh, qism" körinişida bo'lsa (masalan "Сальдо на начало периода, Дебет" va "..., Кредит") sarlavha ikki
  qavatli bo'ladi.
- Hisobot filtri: "Отбор" sarlavhasi olib taşlandi; davr (dan - gaça) va "Сегодня / Этот месяц / Этот год" tugmalari bitta qatorda.
- Menyu guruh sarlavhalari (СОЗДАТЬ, ОТЧЁТЫ, СМ. ТАКЖЕ ...) bandlardan ajralib turadi: qalin, asosiy matn rangida, ostida aksent
  çiziq (popover va çap menyu).

## 0.41.0 (2026-12-16)

Yangi:
- "Tizim sozlamalari" sahifasi (1C "Администрирование", `#/settings`): administrativ sahifalar (konstantalar, taqiqlaş sanasi,
  ketma-ketlikni tiklaş, belgilanganlarni öçiriş, sörov konsoli, foydalanuvçilar, SI, 1C, Telegram va boşqa integrasiyalar,
  zaxira, yangilaş, reglament vazifalar, Konfigurator) guruhlab körsatiladi. Tizim menyusida faqat kundalik bandlar qoldi.
- `query:` hisobotida `param_synonyms:` - &Parametrning filtr formasidagi nomi tillar böyiça (avval identifikator
  `Counterparty`, `Account` körinardi). Nomaʼlum parametr yuklaşda rad etiladi.

## 0.40.0 - GitHub shoxi (2026-12-15)

Eslatma: 0.40.0-0.40.4 raqamlari ikki parallel shoxda ham işlatilgan; ikkala shox 0.42.0 da birlaştirildi.

Yangi:
- So'rov tili: `Ledger.X.BalanceAndTurnover(&From, &To [, subconto...] [, shart])` - buxgalteriya registrining qoldiq
  va aylanmalari (1C "ОстаткиИОбороты"): boshlang'ich qoldiq, davr debet/kredit aylanmasi, oxirgi qoldiq; qoldiq sof
  va Dt/Kt tomoniga yoyilgan (`_opening_dt/_ct`, `_closing_dt/_ct`). Aylanma-saldo vedomosti bitta so'rov bilan.
- `query:` hisobotida havola ustuni bilan solishtirilgan parametr (`s.customer = &C`) hisobot formasida ro'yxatdan
  tanlanadi (avval uuid matni kiritilardi).

Tuzatish:
- Tahlil rejasining manbalar ro'yxatida `Ledger.X.TurnoverDrCr` registr deb belgilanardi, endi buxgalteriya registri.

## 0.40.4 (2026-12-12)

- WebView2 yöq kompyuterda dastur endi sörovsiz Edge yoki Chrome'ning ilova oynasida oçiladi (`--app`, manzil qatori va tablarsiz): WebView2 Runtime ham, dastur yonidagi papka ham kerak emas - Edge brauzeri Windows 10/11 ning özida bor. Har baza uçun alohida brauzer profili (`%LOCALAPPDATA%\IRMOQ\appwindow`); oyna yopilganda dastur darhol tugaydi. Tartib: WebView2 (örnatilgan yoki dastur yonidagi papka) -> Edge/Chrome ilova oynasi -> WebView2 ni örnatiş taklifi -> oddiy brauzer. `IRMOQ_WINDOW=app` - doim ilova oynasi; `IRMOQ_APP_BROWSER` - brauzer yölini aniq körsatiş.

## 0.40.3 (2026-12-12)

- Brauzer rejimi (WebView2 yöq va örnatilmagan): dastur brauzerda oçilgan bölsa, oxirgi tab yopilgaçdan 5 daqiqa keyin özi tugaydi. Avval server orqada abadiy işlab qolardi va uni faqat Dispetçer zadaç orqali yopiş mumkin edi. Oçiq tab dasturni yopmaydi: interfeys har daqiqada `/healthz` ga signal yuboradi (Konfigurator ham), jonli hodisalar ulanişi ham faollik hisoblanadi (`api.Server.IdleFor`).
- Xabar oynalari (WebView2 örnatiş taklifi, işga tuşiş xatolari) doim boşqa oynalar ustida çiqadi (MB_TOPMOST): oyna orqada qolib, konsolsiz dastur javob kutib jim osilib qolmasin.

## 0.40.2 (2026-12-12)

- WebView2 örnatib bölmaydigan kompyuter (internet yöq, antivirus, huquq yöq): Microsoft'ning "Fixed Version" papkasi dastur yoniga qöyilsa (`WebView2` yoki asl nomi `Microsoft.WebView2.FixedVersionRuntime.*`, arxiv ikki qavatli oçilgan bölsa ham), dastur komponentni örnatişsiz undan oladi. Windows 10 talab qiladigan papka ruxsatlari (ALL APPLICATION PACKAGES) birinçi işga tuşişda özi beriladi. Buning uçun dasturga Microsoft'ning rasmiy `WebView2Loader.dll` (SDK 1.0.4370.26, BSD litsenziyasi) qöşildi, faqat şu rejimda işlatiladi. Örnatilgan komponent bölsa u ustun; `IRMOQ_WEBVIEW2_DIR` - papkani aniq körsatiş.
- Bir nusxa: bir baza fayli uçun bitta server. Dastur qayta bosilganda yangi nusxa orqada qolmaydi - işlab turgan nusxaga oyna (yoki brauzer) oçiladi. Avval WebView2 yöq kompyuterda har bosiş yangi yaşirin nusxa qoldirardi (mijoz kompyuterida 9 ta).

## 0.40.1 (2026-12-12)

- Anonim statistika: loyiha endi dastur nomi böyiça sanaladi (`app.yaml` `update.product`, bölmasa sinonim) - bitta dastur boşqa papkada, nusxada yoki worktree'da yiğilsa ham bitta loyiha. Demo varianti (konfiguratsiya papkasi, `pack -out` yoki `run -db` fayli nomida "demo") alohida loyiha bölib sanaladi. Dastur nomi yöq konfiguratsiyada - avvalgidek papka yöli böyiça.

## 0.40.0 (2026-12-12)

Yangi:
- Platformaning örnatilgan "Настройки" bölimi: har konfiguratsiyada özi bor, bölimlar röyxatida eng oxirida
  (yaşirib bölmaydi). Tizim sahifalari ustunlarga ajratilgan: Настройки (Общие настройки, Все справочники),
  Персональные настройки (Мой аккаунт, Внешний вид, Настройка меню), Администрирование, Интеграции, Аналитика,
  Сервис. Sahifa `#/settings` - ustunlar va qidiruv; `#/allcatalogs` - foydalanuvçi köra oladigan barça
  maʼlumotnomalar. Konfiguratsiya muallifining `Settings` nomli bölimi alohida çiqmaydi - uning guruhlari
  şu bölimga ustun bölib qöşiladi. Tizim sahifasi oçilganda çap menyuda "Настройки" belgilanadi.
- "Еще больше возможностей" (funksional opsiyalar): bool konstantaga `feature:` bölimi - `section` (bölim),
  `group` (kiçik sarlavha), `help` ("?" matni), `hides` (Catalog.X, Document.X, Register.X, Report.X va b., maydon:
  Catalog.X.maydon, Document.X[.tabel_qismi].maydon). Opsiya öçiq bo'lsa /metadata yaşirilgan obyekt va maydonlarni
  bermaydi: menyu, qidiruv, "Создать", formalar va ustunlardan yöqoladi. Faqat interfeys - API va maʼlumot özgarmaydi.
  Yaşiriladigan maydon ixtiyoriy, bool yoki formula bo'lişi şart (yuklaşda tekşiriladi). Sahifa `#/features`
  (Настройки -> Еще больше возможностей, administrator): çapda bölimlar, öngda belgilaş katakçalari va "?" yordam,
  qidiruv; belgi bosilganda konstanta saqlanadi va menyu darhol qayta quriladi. Demo sxemada namuna `use_payroll`.
- Native oynali dastur (`irmoq pack -gui`, Launcher) kompyuterda Microsoft Edge WebView2 komponentini topmasa, endi
  özi söraydi: "Hozir örnatilsinmi?" - rozi bo'lsa Microsoft'ning rasmiy Evergreen Bootstrapper'ini (~2 MB) yuklaydi,
  işga tuşirişdan oldin Authenticode imzosini tekşiradi (yaroqli, imzolovçi Microsoft Corporation), Microsoft'ning öz
  oynasi bilan örnatadi va dasturni darhol öz oynasida oçadi (administrator huquqisiz - joriy foydalanuvçiga).
  "Yöq" - brauzerda oçiladi, qizil xato oynasi endi çiqmaydi. Kod: `internal/webview2` (avval ikki joyda takrorlangan
  reestr tekşiruvi ham şu yerga köçdi). Örnatuvçi dastur içida saqlanmaydi.
- Yuqoridagi "Система" menyusi qisqardi: Настройки, Внешний вид, Мой аккаунт, Справка, Сообщить об ошибке,
  О программе va til tanlaş. Avvalgi 24 band "Настройки" bölimiga köçdi.

## 0.39.0 (2026-12-12)

Yangi:
- Kassa va fiskalizatsiya - uç qatlam (docs/kassa.md). Fiskal çek IRMOQ'da yozilmaydi: bozordagi sertifikatlangan
  provayderlar (Saraf Fiscal va b.) API'si orqali.
- Yadro: hujjatda `post_external:` - ötkazişdan oldin taşqi tizim tasdiği (fiskal çek, ЭСФ, markirovka): `prepare`
  (so'rov yoki so'rovsiz natija) va `finish` (`result`, `reject`, `unknown`) skriptlari, `server` va `client`
  (brauzer, faqat 127.0.0.1) transport. Javob kelmasa natija noma'lum - avtomatik qayta yuborilmaydi (ikki çek
  çiqmasin); `.../external/reset` yoki administrator natijani qöl bilan kiritadi. Tasdiqlangan hujjat
  tahrirlanmaydi, bekor qilinmaydi va öçirişga belgilanmaydi (`external_locked`). `decimal.to_int()`.
- Yadro: hujjatda `pos:` - kassir ekrani `#/pos/<Hujjat>`: skaner va qidiruv (`3*kod` - miqdor), jami serverda
  (formula), tölov oynasi va qaytim (F2), F4/Del/Esc, ötkazilgaç bosma şakl.
- Konfiguratsiya paketlari: `app.yaml` `packages: [kassa]` - paket papkasi dastur ostiga qatlam bo'lib ulanadi
  (nusxa emas), `requires`, `min_platform`, şartnoma (`contract`) yuklaşdan oldin aniq xabar bilan
  tekşiriladi; `irmoq check`, `run`, `pack` paketlarni hisobga oladi; reliz zip'ida `packages\` (docs/packages.md).
- `packages/fiscal`: neytral çek formati, `test` va `saraf` (Saraf Fiscal lokal API) adapterlari.
- `packages/kassa`: kassa çeki, qaytariş çeki, smena yopiş (Z-hisobot), kassalar, ştrix-kodlar, kassadagi pul,
  kassir roli, 80 mm çek; fiskal çekdan oldin miqdor, tölov, IKPU, qaytariş qoldiği va dastur tekşiruvi.
  Eng kiçik namuna - `examples/kassa-mini`.
- `irmoq check` dastur çakana savdoga öxşasa (soha yoki hujjat nomi), lekin kassa mexanizmlari işlatilmasa
  `MASLAHAT:` çiqaradi (AGENTS.md 53-qoida).
- Savdo 1.5.0 (min_platform 0.39): `packages: [kassa]`, tovarda IKPU va qadoq kodi, "Çakana xaridor (kassa)" konstantasi, çek - FIFO çiqim,
  foyda va QQS; qaytariş - asl çek tannarxi bilan; smena - inkassatsiya asosiy kassaga (`extensions/`).

## 0.38.0 (2026-12-12)

Yangi:
- Linux (B83): har relizda `irmoq-linux-amd64` va `irmoq-linux-arm64` (VPS, mini-PK, Raspberry Pi, Android/Termux);
  örnatiş `scripts/install-linux.sh`; tayyor dastur Windows'da `irmoq pack -base irmoq-linux-arm64` bilan yiğiladi.
  Termux'da DNS va sertifikatlar özi topiladi (`internal/netfix`). Yöriqnoma: docs/LINUX.md.
- Hisobotni fonda Excel'ga yiğiş (B75): hisobotda "Excel (в фоне)" - kutmasdan işlaşda davom etiladi, tayyor bo'lgaç
  bildiriş çiqadi; fayllar "Система -> Мои выгрузки" sahifasida (24 soat, dastur qayta işga tuşgunça). API:
  `POST /api/v1/reports/{nom}/export` -> 202 {job}, `GET /api/v1/background/{id}/file`.
- Pochta orqali xabar (B73): ötkaziş skriptida `outbox.email("pochta", {to, cc, subject, text, key})` - xat outbox
  navbatidan SMTP bilan ketadi (qayta uriniş, 5xx - failed). Manzil sozlamasida ("Исходящие сообщения") URL
  `smtp://login@server:587` (STARTTLS) yoki `smtps://login@server:465`, sarlavhalar `Password` (`${env:...}` mumkin) va
  `From`. Parol URL'da qabul qilinmaydi. Webhook - avvalgidek `outbox.send`.

Xavfsizlik:
- Foydalanuvçilar yaratilmagan bazaga tunnel (Cloudflare Tunnel, ngrok) yoki proksi orqali kelgan so'rov endi rad
  etiladi: ular 127.0.0.1 dan kelgani bilan `X-Forwarded-For`, `Cf-Connecting-Ip` va b. sarlavhalari bor.

## 0.37.1 (2026-12-12)

- Savdo 1.4.2: "Реализация товаров" vkladkalarda (`form.layout`): xaridor va ombor tepada, "Товары" va "Дополнительно"
  (şartnoma, buyurtma) vkladkalari.
- Forma: vkladkada yolg'iz tabel qismi sarlavhasi vkladka nomini takrorlamaydi va ikkinçi karta çizilmaydi;
  faqat o'qiş rejimidagi (ötkazilgan hujjat) bo'ş maʼlumotnoma maydonida "Начните вводить для поиска" emas, "—".

## 0.37.0 (2026-12-12)

Yangi (hujjat formasi, OneBase kabi):
- Tugmalar: bosma shakllar va "Ввести на основании" bittadan köp bo'lsa - oçiladigan röyxat ("Печать ▾"); yangi
  "Провести и закрыть" (ötkazib, ro'yxatga qaytadi).
- Hujjat harakatlari tepada ixçam belgilar bilan ("Товары на складах (1) ▾"): bosilganda jadval oçiladi, harakati
  yo'q registrlar körsatilmaydi (avval pastda barça registrlar, bo'şlari ham).
- Tabel qismi: "Подбор" `pick:` e'lon qilinmagan bo'lsa ham (birinçi maʼlumotnoma va miqdor ustuni bo'yiça, narx va
  qoldiq topilsa - ular bilan); "Очистить"; Enter - keyingi katak (oxirida yangi qator), Shift+Enter - oldingi,
  ↑/↓ - qöşni qator; ustun kengligini sichqonça bilan özgartiriş (brauzerda saqlanadi, ikki marta bosiş - standart);
  sonli kataklar torroq.
- "Файлы" hujjat formasining pastida bölim: röyxat va "+ Прикрепить файл".
- GitHub: "Xato haqida xabar" şakli va savollar uçun Discussions havolasi.

## 0.36.0 (2026-12-12)

Yangi:
- Anonim foydalaniş statistikasi (docs/TELEMETRY.md): `irmoq.exe` birinçi işga tuşişda (`install`), `irmoq check` va
  `irmoq run -schema` da (har loyiha uçun kuniga bir marta) va `irmoq pack` da kiçik xabar yuboradi: tasodifiy örnatiş
  raqami, loyiha xeşi (yöl yuborilmaydi), versiya, OT, SI agent nomi, teg, `category` va obyektlar soni. Maʼlumotlar,
  nomlar, yöllar, promptlar va IP yuborilmaydi; qadoqlangan mijoz dasturi hech narsa yubormaydi. Standart yoqiq,
  birinçi marta ogohlantiriş çiqadi. Öçiriş: `irmoq telemetry off`, `IRMOQ_TELEMETRY=off`, `DO_NOT_TRACK=1`; CI'da
  yuborilmaydi.
- `irmoq telemetry status|on|off|show|tag <teg>|tag none`: `tag owner` - özingizning kompyuterlaringiz statistikada
  alohida hisoblanadi.
- `app.yaml` da `category:` (dastur sohasi: `savdo`, `kochmas_mulk`, `tibbiyot` ...). `new-app.cmd` uni şablondan özi
  qöyadi, `-Category` bilan boşqasini berish mumkin.
- Ommaviy statistika sahifasi (Cloudflare Worker + D1, `tools/telemetry`): jami, boşqa foydalanuvçilar va egasining
  kompyuterlari alohida; SI orqali / qöl bilan; sohalar, versiyalar, OT, davlatlar va GitHub yuklab olişlari.
- `SHOWCASE.md` va GitHub'da "Dasturimni qöşiş" şakli.

Tuzatildi:
- `new-app.cmd`: şablonning `app.yaml` idagi köp qatorli `synonyms:` buzilib qolardi; `min_platform` bitta tirnoq
  bilan yozilgan bo'lsa eski platforma olinardi.

## 0.35.1 (2026-12-09)

Tuzatildi:
- Telegram boti ishlovçisi (`telegram_bots handler: Processor.X`) menyuda, "Прочее" bölimida va qidiruvda körinardi;
  qöl bilan "Выполнить" bosilsa `unresolved reference 'message'` xatosi çiqardi. Endi `/metadata` processors röyxatida
  yo'q, `POST /processors/{nom}/run` aniq xabar bilan rad etadi (Konfiguratorda tahrirlaş uçun qoladi).
- Savdo 1.4.1: bot buyurtmasi "Основной склад" konstantasi körsatilmagan bo'lsa ham qabul qilinadi (ombor bitta bo'lsa -
  şu); aks holda xaridorga tuşunarli javob va xodimlarga "Система -> Константы -> Основной склад" bildiriş.

## 0.35.0 (2026-12-09)

Yangi:
- Hisobot "Отбор" formasi ixçam: sana oralig'i ("Период с ... по ...") bitta qatorda; filtrlar 4 ta va undan köp bo'lsa -
  2 ustunda (avval har biri alohida qatorda, asosiy natija pastga tuşib ketardi).
- Hisobot YAML'ida `filter_form: {columns: 0..4, order: [...], hidden: [...]}` - "Отбор" formasidagi filtrlar tartibi,
  yaşirinlari va ustunlar soni (0 - avtomatik); Konfiguratorda hisobot konstruktorining "Форма отбора" bölimi (belgi -
  körinadi, ↑↓ - tartib), konstruktor saqlaganda yo'qolmaydi. So'rov hisobotining standart qiymatsiz (majburiy) parametri
  yaşirilmaydi.

## 0.34.0 (2026-12-09)

Yangi:
- Telegram botida mijoz özi bog'lanadi (`telegram_bots: register: contact`, faqat `link: Catalog.X` va handler işlov
  bilan): bog'lanmagan chatning `/start`i ham skriptga keladi (`message.event: "start"`, `linked: false` - faqat oçiq
  ma'lumot), `reply({text, contact_button: "..."})` - "telefonni yuboriş" tugmasi, `reply({..., remove_keyboard: true})`
  - uni yopiş; `message.contact = {phone, first_name, last_name, own}`; `own` (Telegram tasdiqlagan öz raqami) bo'lsa
  skript `telegram.link_chat(id)` bilan chatni topilgan yoki yaratilgan elementga bog'laydi (boşqaning raqami bilan
  rad etiladi; bog'laş işlov yozilgandan keyin).
- "Система -> Telegram" sahifasida @BotFather orqali bot oçiş va tokenni qöyiş qadamlari (4 tilda; bot sozlanmagan
  bo'lsa oçiq turadi).
- `irmoq langref [kontekst]` - skript API ma'lumotnomasi oddiy matnda (MCP'siz SI agentlar uçun); repozitoriy
  ildizida `irmoq.cmd` - keşdagi platformani istalgan buyruq bilan işga tuşiradi (`irmoq.cmd langref processor`).
- `docs/BUILD_APP.md`: Telegram bot bölimi (şablondagi bot, skript API, foydalanuvçiga BotFather va token qadamlari,
  dastur öçiq bo'lganda nima bo'liši), `docs/*.md` va `configs/` ni öqişga ruxsat.
- Savdo 1.4.0: xaridorlar uçun Telegram bot (`processors/client_bot.yaml`): mahsulotlar va narxlar (bog'lanmaganga
  ham), telefon bilan özi bog'laniş (telefon böyiça topiladi yoki yangi xaridor yaratiladi), buyurtma beriş (mahsulot ->
  miqdor -> "Yangi" xaridor buyurtmasi, xodimlarga bildiriş), "Buyurtmalarim" (holati, summa, navbatdagi örni).

Tuzatildi:
- `new-app.cmd` şablonning brendini (FINSOFT logotipi, "Разработчик", telefon, "Стандарт" naşri) yangi dasturga
  ham ko'çirardi - boşqa odamning dasturida ham işlab çiqaruvçi FINSOFT bo'lib çiqardi. Endi şablon brendi olib
  taşlanadi; özining - `-Vendor`, `-Support`, `-Logo`, `-ExeIcon` parametrlari bilan.

## 0.33.0 (2026-12-09)

Yangi:
- Tugma matni (sinonim): buyruqlar panelida (hujjat, ma'lumotnoma, jurnal) har tugma uçun öz matni 4 tilda - ✎ bosilsa
  til maydonlari oçiladi, jonli formada darrov körinadi. YAML `command_panel.titles: {<kalit>: {ru: ..., uz-Cyrl: ...}}`;
  kalit (nom) özgarmaydi, bo'ş qoldirilsa - obyekt sinonimi. Obyektning öz sinonimi (masalan hisobot nomi menyuda) tegilmaydi.
- Dastur yasaş Go va C++siz (SI agentlar, kiçik modellar uçun ham): repozitoriy ildizida `new-app.cmd <Nom> [-Title ...]
  [-Template savdo]` - şablon konfiguratsiyani `apps\<Nom>\config` ga nusxalaydi, platformani GitHub relizidan yuklaydi
  (`.irmoq\` keşi; reliz eski bo'lsa va Go bor bo'lsa - manbadan özi yiğadi), tekşiradi, testlarni işlatadi va
  `apps\<Nom>\<Nom>.exe` (~50 MB) qadoqlaydi; `build-app.cmd <Nom> [-Overlay ...]` - özgarişdan keyin qayta yiğiş.
  SI uçun yöriqnoma `docs/BUILD_APP.md`; `AGENTS.md`, `CLAUDE.md` va README boşida unga körsatma.
- `irmoq check -schema <papka> [-overlay ...]` - konfiguratsiyani Go'siz tekşiriş (xatolar fayl nomi bilan, kod 1).
- GitHub Actions `release` workflow'i: `v*` teg yuborilganda Windows'da `irmoq.exe` va `irmoq-gui.exe` yiğilib Releases'ga
  qöyiladi (doimiy nomli `irmoq-windows-amd64.zip` ham); imzo - `IRMOQ_SIGN_KEY_B64` siri bo'lsa.
- Menyuning standart körinişi endi `popover` (bölim bosilsa öngda bölim tarkibi ustunlarda); avvalgisi - `ui: nav_style: sidebar`.

Tuzatildi:
- `irmoq-build` dasturni nosozlik jadvallari bilan (`-s -w`siz) yiğardi: ~90 MB örniga endi ~50 MB.
- Eski qöllanma (`docs/qollanma_yangi_dastur*.md`) Go va `irmoq-build` ni talab qilardi - endi `new-app.cmd` / `build-app.cmd`.

## 0.32.0 (2026-12-08)

Yangi:
- Jurnal buyruqlar paneli: jurnal formasi muharririda "Командная панель" bölimi - "+ <hujjat>" yaratiş tugmalari va
  `commands` (işlov, hisobot) tugmalarining tartibi, yaşiriş va "Ещё ▾" menyusi, jonli jurnalda darrov körinadi. YAML
  `command_panel: {order, hidden, more}`, kalitlar `create:<hujjat>` (turlar 5 tadan köp bo'lsa `create` - bitta röyxat),
  `processor:<nom>`, `report:<nom>`; jurnalda yo'q hujjat yoki commands'da yo'q buyruq - sxema xatosi.
- Jurnalda standart tartib özgardi: avval yaratiş tugmalari, keyin işlov va hisobotlar (avval aksinça edi).

## 0.31.0 (2026-12-08)

Yangi (forma muharriri):
- Forma muharriri 2: Konfiguratorda "Формы" vkladkasi 1C Konfiguratoridagi kabi - çapda elementlar daraxti, ortada
  jonli forma (dasturning öz çizuvçisi; formada elementni bosiş uni daraxtda tanlaydi), öngda xossalar. Saqlaş -
  `form.layout` (YAML), ▶ bilan qöllanadi, bazaga tegmaydi; eski `groups`/`sections` daraxtga aylantirib oçiladi.
- `form.layout` elementlari: `group` (vertikal/gorizontal, ustunlar, yiğiladigan, sarlavhasiz), `pages`/`page`
  (vkladkalar), `field` (sarlavha va sinonimlar, en, köp qatorli, faqat köriş, yaşirin, maslahat, sarlavha joyi),
  `section` (tabel qismi istalgan joyda, ustunlar tartibi), `label` (yozuv). Majburiy maydonni yaşiriş yoki faqat
  köriş qiliş taqiqlangan; formada joylanmagan maydon va tabel qismi yo'qolmaydi - oxirida çiziladi.
- Röyxat formasi muharriri ("Формы" -> "Форма списка"): ustunlar tartibi va yaşirinlari belgilanadi, jonli röyxatda
  darrov körinadi; `list_form: {columns, hidden}` - foydalanuvçi öz sozlamasini bermagan bo'lsa işlaydi ("Сбросить" -
  şunga qaytadi).
- Jurnal formasi muharriri (jurnalda "Формы" vkladkasi): hujjatlar, ustunlar (har hujjatda öz maydoni), röyxat
  ustidagi filtrlar, tugmalar (işlov va hisobotlar), davr, vaqtsiz sana; ortada jonli jurnal
  (`POST /api/v1/configurator/journals/{name}/preview` - saqlanmagan xossalar tekşiriladi).
- Buyruqlar paneli muharriri ("Формы" -> "Командная панель", hujjat va ma'lumotnoma): formadagi har tugma
  (Записать, Провести, Отменить проведение, Пометить на удаление, işlov buyruqlari, bosma şakllar, "Ввести на
  основании", Скопировать, Файлы, История, К списку) uçun tartib, yaşiriş va "Ещё ▾" menyusiga ötkaziş; jonli formada
  darrov körinadi. YAML `command_panel: {order, hidden, more}`; noma'lum buyruq yoki mavjud bo'lmagan işlov/bosma şakl -
  sxema xatosi. Faqat taqdimot: yaşirilgan tugma ruxsatni özgartirmaydi (API orqali amal hamon mavjud).

## 0.30.0 (2026-12-08)

Yangi (Mijoz va analiz):
- Sörov tilida oyna funksiyalari: `SUM/COUNT/MIN/MAX/AVG(x) OVER (PARTITION BY ... ORDER BY ...)`, `ROW_NUMBER()`,
  `RANK()`, `DENSE_RANK()`, `LAG(x[, n[, standart]])`, `LEAD(...)`. Yiğma jami va ulush (ABC), oldingi qator (MRR
  harakati), tartib raqami (içki sörov orqali TOP-N), guruhlangan sörovda `SUM(SUM(x)) OVER ()`. Decimal aniq (SQLite'da
  ham), PostgreSQL va SQLite natijasi bir xil. Oyna faqat SELECT röyxatida; tartiblovçi funksiyalarga ORDER BY majburiy;
  OVER va PARTITION zaxiralangan söz emas.
- Işlov skriptida `print.pdf("Document.X", id, "Şakl"[, til])` - hujjatning maketli bosma şakli serverda PDF:
  `{name, bytes, mime, size}`, şu holiça `telegram.send(..., {file: f})` yoki `ai.extract(f, ...)` ga beriladi. Yöl
  `GET .../print.pdf` bilan bir xil (maket skripti, til, foydalanuvçining yaşirin maydonlari çiqmaydi); PDF 20 MB gaça.
- Telegram'da ommaviy yuboriş: skriptda `telegram.broadcast(bot, {to: [id...] | "all", text, buttons, file, kind, at})`
  (id qaytaradi) yoki "Система -> Telegram -> Рассылки" (skriptsiz, barça boğlangan çatlarga). Har çat - bitta outbox
  xabari: qayta uriniş, 429 da kutiş, bot böyiça ~25 xabar/soniya va rejada yoyiş (boşqa xabarlar navbatda qolib ketmaydi).
  `kind: ad` - /stop qilganlarga bormaydi (yuboriş paytida ham tekşiriladi), `service` - boradi; bloklaganlar ötkazib
  yuboriladi, bir çatga bitta xabar, fayl bir marta yuklanadi (keyin file_id). Holat: yuborildi, navbatda, xato,
  bloklagan, obunadan çiqqan, bekor qilingan; bekor qiliş va xatolarni qayta yuboriş. API (admin):
  `GET/POST /api/v1/telegram/broadcasts`, `GET .../{id}`, `POST .../{id}/cancel|retry`.
- Dashbord davri: `params: [{name: period, type: period, default: this_month}]` - sahifada tanlov (bugun, hafta, oy,
  çorak, yil, ötgan oy/çorak/yil, ixtiyoriy), hamma vidjetlarga: so'rov hisobotida `&PeriodStart`/`&PeriodEnd` (va
  From/To, DateFrom/DateTo, Begin/End, MonthStart/NextMonthStart), manbali hisobotda period/date/moment oraliği.
- KPI plitkasi `view: kpi` (`value`, `compare: [previous_period, previous_year]`, `trend: N`, `good: up|down`,
  `warn_at: {gt: 80}`) va trend grafigi `view: trend` (`trend: {periods, by: day|week|month|quarter|year, type: line|bar|area}`):
  hisobot har davr uçun serverda bajariladi (rol va qator çeklovi bir xil), farq va foiz aniq decimal'da
  (`GET /api/v1/dashboards/{name}/widgets/{i}`). Çiziq segmenti yönalişga qarab rangli, manfiy ustun qizil.
- Ichkariga kiriş: vidjetda `drill: Report.X | Journal.X` (davr bilan), hisobotda
  `drill: {column, open: Journal.X | Report.X, filter: {maydon: ustun}}` - qatorni bosganda jurnal yoki hisobot shu
  qiymat va davr bilan oçiladi.
- Ko'p qatorli diagramma: `chart: {label, series: [{value, type: bar|line|area, axis: left|right}], stacked, y_label}`
  va `type: area`; legenda, öng o'q. Konfigurator hisobot konstruktori series va drill'ni saqlab qoladi.
- BI-0 - dashbord yadrosi (`docs/bi.md`): `kind: dataset` (so'rov, `date_field`, `column_synonyms`, nomli ko'rsatkiçlar).
  Diagramma spetsifikatsiya beradi (ölçovlar, ko'rsatkiçlar, filtrlar, davr), so'rovni server tuzadi:
  `POST /api/v1/bi/datasets/{name}/query`, `GET /api/v1/bi/datasets[/{name}]`. Ko'rsatkiçlar: agregat, `SHARE`, `RUNNING`,
  `PREV_YEAR`, `PREV_PERIOD`, `YTD`, boşqa ko'rsatkiçlar ustida arifmetika (aniq decimal). Ruxsat guruhi
  `datasets: [read]`; qator çeklovi bor foydalanuvçiga 403. Dashbord vidjeti `dataset:` bilan: kpi, trend (bitta so'rov),
  chart (`dimensions`, `measures`, `chart_type`: bar, line, area, pie), table. So'rov tilida `query.ParseExpr`,
  `FormatExpr`, `ContainsAgg` (ifoda API).
- BI-1 - dataset nusxasi (`docs/bi.md`): manbalar `onec` (1C OData, `lookup: onec` - GUID IRMOQ elementiga), `http`
  (nomli manzil, JSON yöli), `excel` (.xlsx/.csv, sarlavha böyiça), `script` (işlovda `dataset.put`); ustunlar
  `fields` + `from`; `refresh: cron` reglament ishlari bilan. Nusxa `bi_<nom>` jadvali bitta tranzaksiyada almaşadi,
  xatoda eski nusxa qoladi; holat va xato `GET /api/v1/bi/datasets`, `POST .../refresh` (admin), kodlar
  `no_snapshot`, `bi_busy`. So'rov tilida `Dataset.X` (nusxa - jadval, jonli - içki so'rov). Qator çeklovi
  `row_access.datasets` (çeklangan foydalanuvçiga faqat dataset qoidasi bilan). "Наборы данных" sahifasi.
- BI-2 - diagramma alohida obyekt (`docs/bi.md`): `kind: chart` (papka `bi_charts/`) - dataset, tur (bar, line, area,
  combo, pie, donut, table, kpi, progress, gauge, funnel, treemap), ölçovlar, ko'rsatkiçlar (combo'da har birining turi,
  öng o'q, nuqta yozuvlari), doimiy filtrlar, saralaş, `target` (progress, gauge), `bars` (jadvalda ustun içida
  gistogramma), `hierarchy` (drill-down: ustun yoki bo'lakni bosganda keyingi daraja, sana bo'lagi - davr oralig'i,
  yuqorida qaytiş yöli). Bir diagramma bir nechta dashbordda: vidjet `{chart: Nom}`. API `GET /api/v1/bi/charts[/{name}]`,
  `GET .../{name}/data?start&end&unit&path=`, `POST /api/v1/bi/charts/preview` (admin, saqlanmagan spetsifikatsiya).
  Huquq - diagramma dataset'ini o'qiş. `/metadata`da `bi_charts`.
- BI-3 - dasturda yasaş (`docs/bi.md`): "Каталог аналитики" (`#/bi`, papkalar böyiça), diagramma muharriri (jonli
  oldindan köriş), dashbord muharriri (12 ustunli to'r: blokni suriş - joyi, burçagi - ölçami, bo'ş qatorlar yopiladi;
  telefonda bitta ustun). Yasaş huquqi `system: [bi_author]`; obyektlar bazada (`irmoq_settings`, yangi jadval yo'q),
  egasi tahrirlaydi, versiya tekşiriladi, `shared` - hammaga ko'rinadi; administrator konfiguratsiyaga naşr qiladi
  (`bi_charts/`, `dashboards/` YAML + sxemani qayta yuklaş). Dashbordda `filters: [{field}]` (slayserlar - dataset
  ustuni, ko'p tanlov) va cross-filter (ierarxiyasiz diagrammada bosiş boşqa vidjetlarni filtrlaydi); vidjet
  `layout: {x, y, w, h}`, dashbord `folder`. API: `/api/v1/bi/catalog`, `/bi/objects/{chart|dashboard}/{name}`
  (+ `/publish`), `/bi/dashboards/{name}`, `/bi/datasets/{name}/values`, ma'lumot so'rovlarida `filter=ölçov=qiymat`.

## 0.29.0 (2026-12-08)

Yangi (SI va Telegram):
- Nomli taşqi HTTP manzillar: `app.yaml http_endpoints: [{name}]`, manzil, kalit sarlavhalari va vaqt çegarasi
  "Система -> Внешние сервисы" sozlamasida (`${env:NOM}` ham). Işlov skriptida
  `http.call(nom, method, path[, body[, headers]])` - kalit skriptga ham, konfiguratsiyaga ham tuşmaydi,
  yönaltirişga ergaşilmaydi, javob 2 MB gaça.
- SI asboblari: işlovda `ai_tool: {description, mode}`. `read` - SI özi bajaradi (natija jadvali bölsa öqiş
  bosqiçi), işlov bazaga yozmoqçi bölsa natija rad etiladi; `write` - SI faqat amal tayyorlaydi. `create_draft`
  asbobi - hujjat yoki maʼlumotnoma elementi qoralamasi. Amal çat javobi tagida "Подтвердить" / "Отмена";
  tasdiqlangaç odatdagi API marşruti orqali bajariladi (ichki sessiya: rol, qator çeklovi, before_write, tarix
  bir xil), amalni faqat uni tayyorlatgan foydalanuvçi tasdiqlaydi, bajarilgan amal qayta bajarilmaydi.
  `GET /api/v1/ai/actions/{id}`, `POST .../{confirm|cancel}`.
- Skriptda SI: `ai.ask(prompt[, {text, file, files, choices}])` (choices bilan - faqat variantlardan biri) va
  `ai.extract(matn | fayl, {fields, many, instruction})` - matn, rasm, PDF yoki ovozdan sxema böyiça maʼlumot:
  ortiqça kalitlar taşlanadi, decimal aniq (float orqali emas), nomaʼlum qiymat - undefined, notöğri javob bir
  marta qayta söraladi. Bir işga tuşirişda 20 tagaça sörov.
- Gemini protokoli (`ai_config.protocol: gemini`): generateContent, asboblar (`parametersJsonSchema`), fikrlaş
  imzolari özgarişsiz qaytariladi, kalit sarlavhada. Ilovalar: Gemini - rasm, PDF, ovoz; Anthropic - rasm, PDF;
  OpenAI-mos - rasm, PDF, mp3/wav.
- Telegram botlari: `app.yaml telegram_bots: [{name, link: users | Catalog.X, handler: assistant | Processor.X,
  notify}]`, token "Система -> Telegram" sozlamasida. Xabarlar long polling bilan olinadi (oq IP va HTTPS kerak
  emas). Çatni boğlaş - bir martalik kod (`/start <kod>`): foydalanuvçi "Мой аккаунт"da özi uçun, skriptda
  `telegram.link_code(bot, element)`. Xodimlar boti (`handler: assistant`) - xabar SI çatiga boğlangan
  foydalanuvçi nomidan, amallar tagida tasdiq tugmalari, `/new` - yangi suhbat. Mijozlar boti
  (`handler: Processor.X`) - işlov `message` (matn, ovoz matni, fayl, callback, kim, boğlanganmi) va
  `reply(...)` bilan. Skriptda `telegram.send(bot, kimga, matn | {text, buttons, file})`. Ovoz SI orqali
  matnga aylantiriladi (Gemini özbekça nutqni tuşunadi). Yuboriş - outbox navbati orqali (qayta uriniş, 429 da
  kutiş, 403 - "bot bloklangan" belgisi), `notify: true` bölsa `notify(...)` xabarlari boğlangan
  foydalanuvçilarga Telegram'ga ham. `/stop` - reklamadan çiqiş.
- Moslik namunasi `savdo-1.3.0-irmoq-0.29.0.db`.

## 0.28.0 (2026-12-08)

Yangi:
- "Daftar" rang sxemasi - endi standart: soyasiz, ingiçka çiziqlar, radius 4px, bitta urğu rangi, sariq tanlangan
  qator. Avvalgi körinish "Внешний вид"da "Индиго" sifatida qoldi.
- Hujjat kartoçkasida öng panel (`ui.form_actions: panel`, endi standart): holat, bosqiç, kelişuv, amallar va
  söngi 3 ta voqea doim körinadi; tor ekranda panel formaning tepasiga tuşadi. Avvalgi joylar (pastda, tepada,
  ikkalasida) "Внешний вид"da tanlanadi.
- Hujjatlar röyxatida qator amallari: öngda qotirilgan "⋯" ustuni va öng tugma - oçiş, ötkaziş yoki bekor qiliş,
  nusxa, bosma şakllar, tarix, öçirişga belgilaş (yoziş huquqi böyiça).
- Holat yozuvida belgi (✓ / ○ / ✕) - holat rangsiz ham öqiladi. Ötkazilgan yoki belgilangan hujjatning maydonlari
  oddiy matn bölib körinadi (tahrirlanadigan forma bilan adaştirilmaydi).
- Moslik namunasi `savdo-1.3.0-irmoq-0.28.0.db`.

## 0.27.0 (2026-12-08)

Yangi:
- Interfeys ziçligi: `app.yaml ui.density: normal | compact`, administrator va foydalanuvçi "Внешний вид -> Плотность"
  da tanlaydi (rang sxemasi kabi uç qatlam). Ixçam rejim - 13px şrift, past jadval qatorlari, kartoçka örniga
  oddiy çiziqli bloklar, jurnal jamilari bir qatorda.
- Jurnal formasi: asboblar panelida har hujjat turi uçun "+ <hujjat>" tugmasi (5 tadan köp bölsa röyxat),
  `commands: [Processor.X, Report.Y]` tugmalari, `date_only: true` (sana vaqtsiz), filtr tanlanişi bilan darhol
  qöllanadi va şu maydonning umumiy ustuni yaşiriladi, holat - belgi (✓ / ○ / ✕), matn ustunlari kesiladi.
- Işlovda fayl parametri (`type: file`, 8 MB gaça; skriptda `params.<nom>.text` - UTF-8 yoki Windows-1251 avtomatik,
  `name`, `size`, `encoding`, `bytes`) va natija jadvali (`result:`): "Прочитать" - qatorlar holati bilan
  (yangi / bor / eʼtibor kerak / xato), heç narsa yozilmaydi; belgilaş, "Только требующие внимания" filtri;
  "Выполнить" - skript qayta işlaydi, `selected(key)` faqat belgilangan qatorlar uçun true. Demo:
  `ImportCounterparties`.
- Moslik namunasi `savdo-1.3.0-irmoq-0.27.0.db`.

## 0.26.0 (2026-12-07)

Yangi:
- Konfigurasiya testlari (B78): `irmoq test -schema <papka> [-run regexp] [-format pretty|tap|junit] [-out fayl]`.
  Test - `tests/<nom>.tengo`, har biri yangi vaqtinçalik bazada; yordamçilar dasturning haqiqiy APIʼsini çaqiradi
  (`catalogs.X.create`, `documents.X.create/post/unpost`, `registers.X.balance`, `reports.X.run`, `query`,
  `users.add` + `login`/`logout` - rol va qator çeklovlari, `clock.set`), tekşiruvlar `assert.*`,
  `assert.role_can/role_cannot`. Xato bölsa buyruq 1 kodi bilan tugaydi; `irmoq pack` testlarni qöşmaydi.
  Röyxat: `docs/config_tests.md`.
- Foydalanuvçi qöllanmasi (B80): `help/index.<til>.md` va `help/<guruh>/<Obyekt>.<til>.md` (Markdown, 4 til).
  Formalar va röyxatlar sarlavhasida "?" tugmasi, "Справка" sahifasi (mundarija va obyektlar), obyekt yordami
  faqat şu obyektni köra oladiganlarga. Konfiguratorda obyekt oynasidagi "Справка" vkladkasi va "Общие" oynasida
  umumiy qöllanma; faqat matn özgarganda ham "▶" uni darhol qöllaydi (baza tegilmaydi). Yordam fayllari sxema
  versiyasiga kirmaydi, xatosi dasturni töxtatmaydi (administratorga ogohlantiriş).
- Moslik namunasi `savdo-1.3.0-irmoq-0.26.0.db`.
- Savdo 1.3.0: testlar (`tests/fifo_sale.tengo`, `tests/roles.tengo`) va qöllanma (umumiy, Tovar sotuvi, Tovar kirimi,
  Tovarlar - 4 tilda); talab IRMOQ 0.26.

## 0.25.0 (2026-12-07)

Yangi:
- Dasturni özidan yangilaş (B74 / B50e): yangi fayl faqat imzolangan tavsif (`<fayl>.update.json`, ed25519) bilan
  qabul qilinadi - mahsulot nomi, versiya, platforma, hajm va SHA-256 imzolanadi. Platforma (`irmoq.exe`,
  `irmoq-gui.exe`) va qadoqlangan dastur (`app.yaml update: {product, url, public_keys}`) uçun bir xil mexanizm.
  Eski fayl `<exe>.old` ga suriladi; eski nusxa nazoratçi bölib yangisini işga tuşiradi va `healthz` javobini
  kutadi, javob bölmasa eski versiyani qaytarib işga tuşiradi. Jurnal `<exe>.update.log`.
- Launcher: "Platformani yangilaş" bölimi - kanal manzili, tekşiriş, örnatiş, fayldan örnatiş; işlab turgan
  bazalar bölsa rad etiladi. Ilovada "Система -> Обновление программы" (admin).
- Oflayn yangilaş: `irmoq update <yangi irmoq.exe>`, qadoqlangan dasturda `-update <yangi.exe>` (yonida
  `.update.json`). Buyruqlar: `irmoq keygen -out <kalit>`, `irmoq sign -key <kalit> [-version] [-url] <fayl.exe>`.
  `scripts/release.ps1` relizni imzolaydi (kalit `IRMOQ_SIGN_KEY` yoki repozitoriydan taşqarida).
- Zaxirani tiklab tekşiriş (B77): nusxa vaqtinçalik papkaga tiklanib oçiladi - butunlik, IRMOQ belgisi, har jadval
  öqiladi, taşqi kalitlar, registr jamlanmalari harakatlar bilan soliştiriladi. Har avtomatik nusxadan keyin
  bajariladi; "Резервные копии" sahifasida har fayl uçun "Проверить восстановление"; buyruq qatorida
  `-backup-verify <fayl>`. PostgreSQL nusxasi (`.dump`) `pg_restore --list` bilan tekşiriladi.
- S3 ga zaxira (B77): tekşiruvdan ötgan nusxa S3 bilan mos omborga yuklanadi (Amazon S3, Yandex Object Storage,
  MinIO, Cloudflare R2; SDKʼsiz, AWS Signature V4). Sozlama "Резервные копии" sahifasida (sinov tugmasi bilan),
  maxfiy kalit APIʼda qaytarilmaydi, `${env:NOM}` ham mumkin.
- Savdo 1.2.0: `update: {product: savdo}` - Savdo.exe özini yangilay oladi; talab IRMOQ 0.25.

Tuzatildi:
- Qadoqlangan dastur (`irmoq pack`) öz faylini işlab turgan vaqt davomida oçiq uşlab turardi - Windows uni qayta
  nomlaşga yöl qöymasdi. Endi konfiguratsiya xotiraga öqiladi va fayl darhol yopiladi (özidan yangilaş şunga tayanadi).

Moslik namunasi: `standalone/testdata/compat/savdo-1.2.0-irmoq-0.25.0.db`.

## 0.24.0 (2026-12-07)

Yangi:
- Skriptlar uçun umumiy yordamçilar (barça kontekstlarda va `import("irmoq")` modulida): `is_filled(x)`
  (böş qiymat, nol UUID, 0, false, böş massiv - töldirilmagan), `to_num(x)` (böş - nol), `min_of`, `max_of`,
  `percent_of(asos, stavka[, xona])`, jadvallar: `group_sum(qatorlar, kalitlar, yiğindilar)`, `sort_by`,
  `find_rows`, `index_by`; körinişi: `fmt_num(son[, xona[, {group, decimal}]])` -> "1 234 567,50",
  `fmt_date(sana[, "DD.MM.YYYY"])`; sanalar: `year_start/end`, `quarter_start/end`, `week_start/end`,
  `day_start/end`, `year_of`, `month_of`, `day_of`, `weekday_of`; `calc_formula(ifoda, {özgaruvçilar})` -
  maʼlumotda saqlangan formula uçun xavfsiz arifmetika (`formula:` tili); `amount_in_words(summa[, til[, valyuta]])`
  - summa söz bilan (ru, uz-Latn, uz-Cyrl, en; UZS, USD, RUB). Nomlar ataylab öziga xos: Tengo `year := ...`
  kabi global nom bilan bir xil özgaruvçini rad etadi, qisqa nomlar mavjud skriptlarni buzardi.
- Modullar: `import("irmoq")` (umumiy modul global'larni körmaydi: `decimal`, `reject`, `allocate` va yuqoridagi
  funksiyalar), `import("json")` (sonlar decimal böladi, float yozilmaydi), Tengo'ning `text` (matn, regex) va `enum`.
  `math`, `os`, `rand` oçilmaydi. Sxema muallifining öz `json`/`text` moduli ustun.
- Decimal metodlari: `.abs()`, `.sign()`, `.floor()`, `.ceil()`, `.pow(n)` (butun daraja, aniq), `.pow(y, xona)`,
  `.sqrt(xona)`, `.ln(xona)`, `.exp(xona)` - hisob decimal'ning özida, float yöq; manfiy sondan ildiz va noldan
  logarifm - xato.
- `query` metodlari: `query.get(manba, id)`, `query.rows("Document.X.qism", id)`, `query.find(manba, {ustun: qiymat})`,
  `query.title(manba, id)`, `query.slice_last("InfoRegister.X", {ölçov: qiymat}[, sana])` - hammasi sörov tili
  orqali, parametrlar bilan, faqat öqiş.
- Formada jadval qismlari bilan işlaş (`on_change` skriptlarida): `section_rows("qism")` - formadagi joriy qatorlar,
  `set_rows("qism", [...])` - qatorlarni almaştiriş, `add_row("qism", {...})` - qator qöşiş, `clear_rows("qism")`.
  Forma buyruqlari: hujjat YAML'ida `form_commands: [{name, synonyms, script}]` - formada tugma, skript şu muhitda
  bajariladi (masalan "Qoldiq böyiça töldiriş"), natija formaga qöyiladi, bazaga heç narsa yozilmaydi.
  API: `POST /api/v1/documents/{name}/command`, `on-change` sörovida `sections`. Demo: `Sale.fill_by_stock`.
- Tanlaş (Подбор): hujjat YAML'ida `pick: [{section, item, quantity, price, price_from, balance}]` - jadval qismiga
  maʼlumotnomadan köplab element tanlaş oynasi: har biriga miqdor, yonida qoldiq (`balance: Registr.resurs`,
  tovar kesimida) va narx (`price_from` - maʼlumotnoma rekviziti); tanlov qidiruvlar orasida saqlanadi, qatorlar
  formaga qöşiladi. Qoldiqlar röyxati API'sida `dimensions=` (ölçovlar qism-töplami böyiça guruhlaş).
- Bosma şaklda yangi örinbosarlar: `{customer.tin}` (havola böylab maʼlumotnoma rekviziti, bir neça pogʻona:
  `{customer.bank.title}`), `{const.company_name}` (konstanta), `{words:total}` va `{words:sum:rows.amount:USD}`
  (summa söz bilan, valyuta UZS, USD, RUB). Qiymatni server hisoblaydi (`GET .../print-values`, Excel blankida ham);
  har pogʻonada maʼlumotnomani öqiş ruxsati, qator çeklovi va yaşirin rekvizitlar tekşiriladi. Sxema yuklanişida
  yöl, konstanta va valyuta tekşiriladi.
- Şartli rang: maʼlumotnoma va hujjat YAML'ida `list_format: [{when, style, field?, section?}]` - röyxat qatori yoki
  ustuni (hujjatda `posted` şarti ham), `section:` bilan formadagi jadval qismi qatorlari; uslublar `danger`,
  `warn`, `ok`, `muted`, `bold`; şart sintaksisi `visible_when` bilan bir xil.
- `user_message(matn)` (Сообщить): bloklamaydigan xabar - `on_change`, forma buyrugʻi, `before_write`, işlov va
  ötkazişda; ötkazişda faqat muvaffaqiyatli Commit'dan keyin. Javobning `X-Irmoq-Messages` sarlavhasida
  (URL-kodlangan JSON massiv), ötkaziş va işlov javobida `messages`; interfeysda yopilguncha turadigan xabarlar.
- Sörov tilida sana arifmetikasi: `BEGINOFPERIOD(t, 'month')`, `ENDOFPERIOD(t, 'month')` (davr oxiri 23:59:59),
  `DATEADD(t, 'month', n)` (oy oxiriga qisiş bilan), `DATEDIFF(a, b, 'day')`; matn: `REPLACE(s, a, b)`, `STRPOS(s, sub)`.
  Semantika `storage/datefn.go`da, SQLite va PostgreSQL natijasi Go hisobi bilan soliştirib tekşirilgan.
- Sörov tilida `INSERT` / `UPDATE` / `DELETE` (`POST /api/v1/query/exec`): obyekt modeli orqali - faqat maʼlumotnoma va hujjat,
  har yozuv oddiy tekşiruvlardan (turlar, `before_write`, ruxsat, tarix) bitta tranzaksiyada ötadi, DELETE - öçiriş belgisi,
  ötkazilgan hujjat va registrlar rad etiladi, aniqlikdan oşgan son jim yaxlitlanmaydi. Konsolda `dry_run` va tasdiq oynasi.
- Taşqi tizimlarga xabar navbati (outbox): ötkaziş skriptida `outbox.send(manzil, {path, body, method, headers, key})` - xabar
  ötkaziş tranzaksiyasida `irmoq_outbox` ga yoziladi (rad etilsa hiç narsa ketmaydi), Commit'dan keyin fonda yuboriladi: qayta uriniş
  (30 s dan 1 soatgaça), `Idempotency-Key`, `key` böyiça takror yuborilmaydi, 4xx - `failed`. Unpost kutayotganlarni bekor qiladi.
  Manzil nomi `app.yaml outbox_endpoints` da, URL va kalit sarlavhalari - "Исходящие сообщения" sahifasida (`${env:NOM}`), xabarlar
  röyxati, qayta yuboriş va bekor qiliş. API: `/api/v1/outbox` (faqat administrator).
- Skriptda `value_table(["ustun", ...])` (ТаблицаЗначений): `add`, `rows`, `get`, `set`, `remove`, `clear`, `copy`, `count`,
  `columns`, `unload`, `total` (decimal), `find`, `find_all`, `sort` (joyida), `group_by` (yangi jadval), `for r in t`.
  Ustunlar qatʼiy (nomaʼlum ustun va float - xato); `group_sum`/`sort_by`/`find_rows` bilan bir xil semantika.
- Bosma şakl maketi (`print_forms[].layout`): sahifa (A3-A6, LETTER, albom yoki nostandart `width`/`height` mm - çek),
  ustunlar mmʼda, nomli sohalar (kataklar: span, qalin/kursiv, ölçam, tekislaş, çegaralar, fon). Skriptsiz - sohalar tartibda,
  `each` - har qator uçun; skript bilan - `sheet.put(layout.area(...))`, `sheet.new_page()`. Bitta varaqdan brauzerda HTML va
  serverda PDF (`/print-sheet`, `/print.pdf`; örnatilgan DejaVu şrifti - özbek lotin va kirill harflari). Demo: Waybill, Receipt80.
- Muallif HTML shabloni: bosma şaklda `html:` va formada `form.html:` bloklari (hujjat va maʼlumotnoma). Go html/template -
  qiymatlar kontekstga qarab avtomatik ekranlanadi; maʼlumot faqat matn (`.Header.<maydon>`, `index .Header "customer.tin"`,
  `range .Sections.<qism>` va `.n`), nomlar yuklaşda şablon daraxti böyiça tekşiriladi, bajarilişda yöq kalit - xato.
  Server töliq HTML beradi qatʼiy CSP bilan (skript, tarmoq, forma yuboriş yöq); UI skriptsiz sandbox iframe ichida
  körsatadi. Yangi yöllar: `/documents/{name}/{id}/print.html`, `/documents|catalogs/{name}/{id}/form-html/{block}`.
- Konfigurator: bosma şakl maketining vizual muharriri ("Макеты" vkladkasi). Şakl turi - oddiy, maket, HTML şablon;
  maket uçun sahifa (ölçam, albom, nostandart mm, hoşiyalar, şrift), ustunlar (mm, sahifaga siğişi körsatiladi), sohalar
  (nom, tabel qismi böyiça takrorlaş, tartib) va kataklar töri: matn va maydon tugmalari (`{number}`, ustunlar), birlaştiriş
  va ajratiş, qalin/kursiv, ölçam, tekislaş, çegara, fon, qator balandligi; skript - Monaco. HTML şablon - Monaco (html).
  Saqlangan YAML qöldan yozilgandek: kalitlar tartibi, kataklar bir qatorda, köp qatorli matn - blok.
- Tuzatildi: sörov tilida ПВХ (xususiyatlar) ustunini tanlaş PostgreSQLʼda xato berardi (jsonb ustuniga COLLATE) - endi matnga keltiriladi.
- Hujjatlar: `docs/skript_imkoniyatlari_tahlil_2026-12-07.md` (P1/P2/P3), `docs/p3_skript_cheklovlari_2026-12-07.html`
  (qöşilmaydigan imkoniyatlar: halol taqqoslaş, ölçangan float misollari), `docs/sorov_tili_tahlil_2026-12-07.html`
  (sörov tili: dasturçilar istaklari va IRMOQ'ga nima qöşiş kerak).
- CHANGELOG yangi özbek lotin alifbosiga ötkazildi (ş, ç, ö, ğ, ʼ).

## 0.23.0 (2026-12-07)

Yangi:
- Sörov tilida korrespondensiya aylanmasi: `Ledger.X.TurnoverDrCr(&From, &To [, davr] [, subconto...] [, shart])`
  - debet hisob x kredit hisob kesimida `<res>_turnover` (har provodka bir marta), ixtiyoriy davr ustuni
  (`day..year`), subconto turlari ikki tomonda (`<Tur>_dt`, `<Tur>_ct`), şart hisob va subconto ustunlari
  böyiça. Muharrir avtotöldirişi va SI yordamçi tavsifida ham.
- Hisoblanadigan maydonlar: hujjat sarlavhasi yoki tabel qismi ustunida `formula: "quantity * price"`
  (decimal/int maydon; `+ - * /`, qavs, oldin eʼlon qilingan maydonlar, sarlavhada `sum(rows.amount)`,
  `round(x, 2)`, `abs`, `min`, `max`; aniq decimal, natija maydon şkalasiga yaxlitlanadi). Qiymatni server har
  yozuvda hisoblaydi (mijoz yuborgani eʼtiborsiz; faqat tabel qismi özgarsa ham sarlavha jamisi yangilanadi),
  formada maydon faqat öqiş uçun va kiritiş özgarganda jonli yangilanadi (`POST /documents/{name}/compute`).
- Şartli forma: `visible_when`, `required_when`, `readonly_when` (hujjat sarlavhasi va maʼlumotnoma rekviziti):
  `[{field: kind, equals: goods}]`, `not_equals`, `in: [...]`, `empty: true|false` (VA bilan). `required_when`
  serverda ham tekşiriladi (faqat `optional: true` maydonda), köriniş va faqat öqiş - formada.
- Fon işlovi: işlov YAMLʼida `background: true` (+ `timeout: 30m`, standart 1 soat, köpi bilan 24 soat).
  `POST /processors/{name}/run` darhol 202 `{"job": id}` qaytaradi, skript alohida bajariladi va
  `progress(bajarildi, jami[, matn])` bilan holatini bildiradi; natija skript tugagaç bitta tranzaksiyada
  yoziladi. `GET /api/v1/background` (özimniki, admin - hammasi), `GET /api/v1/background/{id}`,
  `POST /api/v1/background/{id}/cancel` (bekor qilinganda heç narsa yozilmaydi; yozuv boşlangaç bekor qilib
  bölmaydi). Bir vaqtda 4 tagaça iş (`409 jobs_busy`). Işlov sahifasida progress çiziği va "Bekor qiliş",
  sahifadan çiqib ketilsa tugaganda xabar keladi. Konfigurator: işlovning "Прочее" vkladkasi. Reglament işi
  fon işlovini ham öz vaqt çegarasi bilan bajaradi.
- Kelişuv (согласование): hujjat YAMLʼida `approval: {require_for_post: true, steps: [{name, role, when}]}`.
  Qadamlar ketma-ket, har birini körsatilgan rol kelişadi; `when` şarti (`equals`, `in`, `empty`, sonlar
  uçun `gt/gte/lt/lte`) bajarilmagan qadam yuborişda ötkazib yuboriladi (masalan "1000 dan katta bölsa -
  moliya bölimi"). `GET /documents/{name}/{id}/approval`, `POST .../approval/submit`, `POST .../approval/decide`
  `{decision: approve|reject, comment}`, `GET /api/v1/approvals` - menga kelganlar. `require_for_post: true`
  bölsa kelişilmagan hujjat heç qaysi yöl bilan ötkazilmaydi (409 `approval_required`); mazmun özgargan
  saqlaş kelişuvni bekor qiladi (özgarişsiz saqlaş - yöq). Har amal hujjat tarixida; kelişuvçiga va
  natijada yuboruvçiga jonli xabar. Formada "Согласование" kartasi, "Система" menyusida "Согласования".
  Şartlarda (`visible_when` va boşqalar) ham endi `gt/gte/lt/lte`.
- Maʼlumot almaşuvi (filiallar, qurilmalar): `kind: exchange_plan` (`content: [Catalog.X, Document.Y]`). Rejadagi
  obyektlarga har qanday yozuv şu tranzaksiyada özgarişlar jurnaliga (`irmoq_changes`) tuşadi. "Система ->
  Обмен данными": şu bazaning kodi va raqam prefiksi, tugunlar (boşqa IRMOQ bazasi manzili va foydalanuvçisi
  yoki faqat fayl), "Синхронизировать" (HTTP orqali yuboriş va oliş), özgarişlarni faylga yuklab oliş va
  faylni yuklaş, töliq yuboriş. Xabarda obyektning joriy töliq holati; registr harakatlari uzatilmaydi -
  hujjat qabul qiluvçida qayta ötkaziladi. Tasdiq raqamlar böyiça (yetmagani qayta yuboriladi), boşqa
  tugundan kelgan özgariş unga qaytarilmaydi, mazmuni bir xil obyekt qayta yozilmaydi, eski xabar qöllanmaydi.
  API: `/api/v1/exchange...` (admin). Hujjat raqamida baza prefiksi: `numbering: {prefix: "R-", base_prefix: true}`
  -> "R-B1-2026-000001" (filiallar raqamlari töqnaşmaydi).

## 0.22.0 (2026-12-07)

Yangi:
- Özgarişlar tarixi - töliq versiyalar (1C BSP "Версионирование объектов"): maʼlumotnoma yoki hujjat
  YAMLʼida `history: true`. Har yozuvdan keyin obyektning töliq holati (sarlavha va tabel qismlari) ÖŞA
  tranzaksiyada `sys_object_versions`ga yoziladi - faqat oxirgi versiyadan farq qilsa. Yoziş saqlaş qatlamida
  kuzatiladi, şuning uçun har qanday yöl qamraladi: forma, REST, ötkaziş va bekor qiliş, işlov, HTTP
  servis, Excel import, 1C sinxronlaş; tranzaksiya bekor bölsa versiya ham yozilmaydi. Texnik ustunlar
  (`version`, `updated_at`) versiyaga kirmaydi. `GET /api/v1/history/{kind}/{name}/{id}/versions` - versiyalar
  oldingisidan farqi bilan (sarlavha maydonlari "edi -> böldi", tabel qismi qatorlari qöşildi / öçirildi /
  özgardi), `.../versions/{n}` - bitta versiyaning töliq holati; öqiş huquqi, qator çeklovi va yaşirin
  maydonlar hisobga olinadi. Forma "История" oynasida "Версии объекта" bloki. SQLite -> PostgreSQL köçirişda
  versiyalar özgarişsiz ötadi. Yoqilmagan obyektga xarajat yöq. Demo: `Items`, `Sale`.

## 0.21.0 (2026-12-07)

Yangi:
- Işlov (`kind: processor`) hujjat yaratadi: `documents.<Nom>.add({header, sections, post})`. Elementlar,
  ularning özgarişlari va hujjatlar işlov tugagaç bitta tranzaksiyada yoziladi (biror xato - heç narsa
  yozilmaydi; avval elementlar, keyin hujjatlar). `post: true` hujjatlar yozilgaç odatdagi ötkaziş bilan
  bittadan ötkaziladi (qulf, Smart Retry, qoldiq nazorati); rad etilgani qoralama bölib qoladi. Javobda
  `posted`, `not_posted`, `items[].post_error` (skript `reject` matni); işlov oynasida hujjatlar havola va
  ötkaziş holati bilan. Registr harakati va provodka işlovdan töğridan-töğri yozilmaydi (özgarmadi).
- `catalogs.<Nom>.add` va `documents.<Nom>.add` (işlov va HTTP servisda) yangi yozuv idʼsini qaytaradi -
  hujjat şu skriptda yaratilgan elementga havola qila oladi. HTTP servisda `post` yöq.
- Demo sxema: `OpeningStock` işlovi (taʼminotçi, tovar, kirim va ixtiyoriy sotuv).

## 0.20.0 (2026-12-07)

Yangi:
- Menyu uslubi: `app.yaml` `ui.nav_style: sidebar | popover` (standart `sidebar`). `popover` - bölim bosilganda
  öngda bölim tarkibi ("Создать", guruhlar, "Отчёты", "Сервис", "См. также") bir neça ustunli keng panelda
  oçiladi; havola tanlansa, Esc, taşqariga bosiş yoki sahifa özgarsa yopiladi.
- Podsistemada `hide_create: [Document.X]` - hujjat "Создать" blokida çiqmaydi (faqat bölimdagi hujjat,
  takrorsiz; aks holda sxema xatosi).
- Konfigurator: podsistemaning "Командный интерфейс" vkladkasi - bölim tarkibi jadvali (guruhni almaştiriş,
  "Создать", "Важное", tartib, olib taşlaş, obyekt va guruh qöşiş), `subsystems/*.yaml` ga yoziladi
  (`groups`, `important`, `hide_create`; qolgan kalitlar va izohlar saqlanadi). Daraxtdagi "Общие" papkasi -
  interfeys standartlari (menyu uslubi, rang sxemasi, hujjat tugmalari), `app.yaml` `ui:` ga
  (`GET/PUT /api/v1/configurator/app-ui`; app fayli bölmasa yaratiladi).
- "Подключение к 1С" sahifasida har ulaniş uçun "Синхронизировать всё": avval şu ulanişdagi barça `onec:`
  maʼlumotnomalari boğliqlik tartibida, söng `key` eʼlon qilingan barça `based_on: onec` hujjat manbalari tanlangan
  davr böyiça (topilmagan elementlar yaratiladi, ixtiyoriy ötkaziş). Oyna: reja, "Проверить" (heç narsa
  yozmaydi, 1Cʼda yöq maydonlarni körsatadi), har manba uçun standart qiymatlar, bitta umumiy progress va yakuniy
  hisobot (maʼlumotnomalar: öqildi/yaratildi/özgardi/ötkazib yuborildi; hujjatlar: 1Cʼda/avval yuklangan/yangi/
  yaratildi/ötkazildi/xato, ötkazilmaganlar sababi va havolasi bilan). Iş serverda fon rejimida bajariladi va
  oyna yopilsa ham davom etadi: `GET /api/v1/onec/sources/{name}/sync-plan`, `POST .../sync-all` (202, `job`),
  `GET /api/v1/onec/sync-all/{job}`; faqat administrator, bir vaqtda bitta ommaviy sinxronlaş.

Tuzatildi:
- Sörov konsolidagi namuna sörov endi joriy sxemadan tuziladi (foydalanuvçi köradigan birinçi maʼlumotnoma, bölmasa
  hujjat, va uning oddiy maydonlari, `LIMIT 100`): avvalgi qattiq yozilgan `Catalog.Items` boşqa konfiguratsiyalarda
  "jadval topilmadi" xatosi berardi. Zaxiralangan söz nomli maydon qöştirnoqqa olinadi.

## 0.19.0 (2026-12-07)

Yangi:
- Sonlar körinişi: standart - minglar böş joy bilan, butunlay nol kasr körsatilmaydi ("590 000"; "12,50"
  özgarmaydi). Sozlaş uç darajada (rang sxemasi kabi): `app.yaml` `ui: {number_group, number_decimal,
  number_zeros}`, administrator ("Для всех") va foydalanuvçi ("Система -> Внешний вид -> Числа", jonli namuna
  bilan). Minglar ajratgiçi: böş joy, yöq, vergul, nuqta, apostrof; kasr belgisi: vergul yoki nuqta; berilmasa
  - interfeys tili böyiça. Jadvallar, jami qatorlari, hisobotlar, daşbordlar, bosma şakllar va kiritiş
  maydonlari: maydon fokussiz - formatlangan ("5 300 000"), tahrirlaşda - ajratgiçsiz, töliq kasr bilan
  ("5300000,00"). Kiritişda nuqta ham, vergul ham, ajratgiçli matn ham ("1,234.5") töğri öqiladi.
  Faqat körsatiş: bazadagi qiymat, API va CSV/Excel eksport özgarmaydi.
- 1C bilan ulaniş, 5-bosqiç: hujjatlarni 1C dan ommaviy sinxronlaş (masalan bank köçirmalari).
  `POST /api/v1/documents/{name}/onec-sync {onec, object, from, to, defaults?, dry_run?, post?}` va röyxat
  sahifasida "Синхронизировать с 1С" oynasi. Davrdagi 1C hujjatlari (`based_on: onec` manbasi, `key` eʼlon
  qilingan bölişi şart) 4-bosqiçdagi töldiriş skripti bilan yaratiladi; `key` böyiça avval olinganlari
  qayta yaratilmaydi; topilmagan maʼlumotnoma elementlari doim `missing: auto` kabi hujjat bilan bitta
  tranzaksiyada yaratiladi. "Проверить" (`dry_run`) heç narsa yozmaydi va 1C hujjatlarida yöq majburiy
  maydonlarni körsatadi - ular uçun standart qiymat (`defaults`) kiritiladi (`default_constant:` qiymati
  oldindan qöyiladi). Har hujjat öz tranzaksiyasida: bittasining xatosi qolganlarini töxtatmaydi; `post: true` -
  ötkaziş, ötkazilmagan hujjat qoralama qoladi (`post_error`). Bir çaqiruvda 500 tagaça hujjat
  (`remaining`), bir vaqtda bitta ommaviy sinxronlaş (ikkinçisi 409).

## 0.18.0 (2026-12-07)

Yangi:
- 1C bilan ulaniş, 2-bosqiç: 1C standart OData interfeysi orqali FAQAT ÖQIŞ. Sxemada `app.yaml`
  `onec_sources: [{name: buh}]` (faqat nom); manzil, login va parol - "Система -> Подключение к 1С" sahifasida
  (bazada saqlanadi, parol API javobida qaytarilmaydi, `${env:NOM}` mumkin), "Проверить подключение" OData
  tarkibidagi obyektlarni körsatadi yoki xato turi böyiça maslahat beradi (manzil, huquq, OData tarkibi).
- Skriptda `onec.<ulanish>.list(obyekt, {filter, select, orderby, expand, top, skip, all})` va
  `.get(obyekt, guid)` - işlov va "asosida kiritiş" skriptlarida (ötkaziş skriptida yöq). Sonlar Decimal
  (float yöq), `all: true` sahifalab öqiydi.
- API: `GET/PUT /api/v1/onec/sources[/{name}]`, `POST /api/v1/onec/sources/{name}/check` (admin); xato kodlari
  `onec_not_configured`, `onec_error`. Paket `internal/onec`.

- 1C bilan ulaniş, 3-bosqiç: maʼlumotnomani 1C bilan sinxronlaş - sxemada eʼlon qilinadi (`onec:` bölimi:
  `source`, `object`, `key`, `filter`, `groups`, `fields` - oddiy xossa, `{ref: X_Key}` havola, `{value, map}`
  qiymatlar jadvali; `match`). Röyxat sahifasida "Синхронизировать с 1С": avval "Проверить" (heç narsa
  yozilmaydi), keyin sinxronlaş. Moslaş avval 1C `Ref_Key` (kalit maydon, noyob indeks), keyin `match`
  maydonlari böyiça; havola qilingan maʼlumotnomalar avval va hammasi bitta tranzaksiyada; 1C guruhlari ->
  ierarxiya; 1Cʼdagi öçiriş belgisi IRMOQʼga ötadi; özgarmagan element qayta yozilmaydi. Yaroqsiz qiymat
  (uzunlik, pattern, topilmagan havola, band noyob qiymat) butun işni töxtatmaydi - element ötkazib
  yuboriladi, sababi hisobotda. API: `POST /api/v1/catalogs/{name}/onec-sync {dry_run?}` (yoziş huquqi bilan,
  qator çeklovi bor foydalanuvçiga yöq). 1Cʼga heç narsa yozilmaydi.
- Savdo: Units, Items, Counterparties, Warehouses, Contracts - `onec_id` maydoni va 1C:Бухгалтерия (Узбекистан)
  bilan sinxronlaş eʼloni; `app.yaml` da `onec_sources: [buh]`.

- 1C bilan ulaniş, 4-bosqiç: hujjatni 1C hujjatidan töldiriş - `based_on` da 1C manbasi (`onec`, `object`,
  ixtiyoriy `filter`, `expand`, `list`, `key`, `missing: auto|ask|sync`). Röyxat sahifasida "Из 1С: ..." tugmasi
  -> 1C hujjatlari röyxati (davr, raqam, avval olinganlar belgisi) -> qoralama forma (saqlanmaydi). Skriptda
  `source` - 1C hujjati (sonlar Decimal, tabel qismlari massiv), `onec_ref(ma'lumotnoma, guid)`. Topilmagan
  elementlar: `auto` - hujjat saqlanganda 1C maʼlumoti bilan (boğliq elementlari bilan) BITTA tranzaksiyada
  yaratiladi, `ask` - formada tanlov (yaratiş / mavjudini tanlaş / qatorlarni olib taşlaş), `sync` - avval
  maʼlumotnoma sinxronlanadi, baribir topilmasa sababi körsatiladi. 1C sanasi hujjat sanasiga, GUID `key`
  maydoniga yoziladi (takror olişda ogohlantiriş). API: `GET /api/v1/documents/{name}/onec-choices`,
  `POST /documents/{name}/based-on {onec, object, key}`, `POST /documents/{name}` da `onec_create`.
  `fill.header.set` da `date` va zona belgisisiz 1C sanasi qabul qilinadi; `undefined` qiymat maydonni böş qoldiradi.
- Savdo 1.1.0: Sale <- Реализация, Purchase <- Поступление (`missing: sync`), CustomerReturn <- Возврат от
  покупателя, CashIn <- ПКО va Поступление на расчётный счёт, CashOut <- РКО va Списание с расчётного счёта
  (`onec_id` maydoni, `modules/onec_buh.tengo`); `min_platform` 0.18. Jonli 1C:Бухгалтерия bazasida summalar
  tiyinigaça mos.

Tuzatildi:
- 1C OData sörovida böş joy "+" bilan kodlanardi: 1C uni böş joy deb öqimaydi va `$filter` jimgina
  notöğri natija beradi (masalan "IsFolder eq false" bilan elementlar örniga guruhlar). Endi "%20".
- `.alert.ok` uslubi yöq edi ("Muvaffaqiyatli" xabarlari rangsiz çiqardi, masalan SI sozlamasi sinovida).

## 0.17.0 (2026-12-06)

Yangi:
- Tabel qismiga buferdan qöyiş (1C bilan ulanişning 1-bosqiçi): 1C yoki Excel jadvalidan nusxa (Ctrl+C) -
  jadval içida Ctrl+V yoki "Вставить из буфера" tugmasi. Ustunlar birinçi qatordagi sarlavha (maydon nomi yoki
  sinonimi) böyiça, bölmasa tartib böyiça (1C nusxasidagi "N" ustuni taşlanadi). Havolalar nom, artikul,
  STIR va boşqa matn maydonlari böyiça serverda topiladi; sonlar "1 234,50" (bölinmas böş joy bilan ham) aniq
  matnga aylanadi, float yöq. Topilmagan yoki noaniq qiymat qatorni rad etmaydi: katak belgilanadi, qöyilgan matn
  körinadi, foydalanuvçi tanlaydi yoki yaratadi. Bitta katakni qöyiş odatdagidek. API: `import-rows` da
  `partial: true` va xatoda `code` (`not_found`, `ambiguous`).
- Rang sxemalari: "Индиго" (standart), "1С Такси", "Изумруд", "Графит", "Океан"; har biri yorug' va qoronği
  rejimda. "Система" -> "Внешний вид": sxema darhol (F5'siz) almaşadi, "Отмена" qaytaradi. Foydalanuvçi özi
  uçun, administrator "Для всех" qatlamida hamma uçun tanlaydi; konfiguratsiya standarti - `app.yaml`
  `ui: {theme: emerald}`. Ustunlik: foydalanuvçi -> administrator -> konfiguratsiya. Yorug'/qoronği rejim
  avvalgidek alohida tugma.
- Hujjat tugmalari joyi ("Сохранить", "Сохранить и провести", "Отменить проведение"): `ui: {form_actions: top |
  bottom | both}` (standart `bottom` - avvalgidek), şu oynada foydalanuvçi yoki administrator özgartiradi.
  `both` da tepadagi tugmalar pastdagilarni bosadi (mantiq bitta joyda, Ctrl+S/Ctrl+Enter özgarmaydi).
- CSS tokenlari: `--primary`, `--primary-hover`, `--primary-text`, `--surface`, `--sidebar-bg`, `--sidebar-text`
  va boşqalar (`api/ui/style.css`, "Rang sxemalari"); çap menyu öz tokenlari bilan çiziladi.
- API: `/api/v1/metadata` da `ui` (`theme`, `form_actions`, `themes`, `form_actions_values`); sozlamalar
  `settings/user/ui/{theme,form_actions}` va `settings/shared/ui/{theme,form_actions}` (yoziş - admin).

## 0.16.0 (2026-12-06)

Yangi:
- Hujjatlar jurnali 1C "Банковские выписки" kabi (`kind: journal`): `period: day | month` (davr filtri, standart
  bugun yoki joriy oy), `filters: [maydon]` (sarlavha maydoni böyiça tanlov; maydoni yöq hujjat turi
  çiqmaydi), ustun hujjat turiga qarab (`{name: income, from: {CashIn: amount}}` - kirim va çiqim alohida
  ustunda), `summary: {register, resource, dimensions}` - pastida davr boşidagi qoldiq, kirim, çiqim va davr
  oxiridagi qoldiq (balance registrning "qoldiq va aylanmalar"idan, jurnal filtri bilan; bir neçta kalit aniq
  yiğiladi). Eski jurnallar özgarişsiz işlaydi; `/api/v1/metadata` `journals[]`ga `cols`, `filters`,
  `period`, `summary` qöşildi. Savdo "Платёжные документы" jurnali şunday böldi. Röyxat va qoldiq bitta
  sana - hujjat sanasi böyiça (pastga qarang).
  Savdo keyingi relizida `min_platform` 0.16 ga kötariladi (eski platforma yangi jurnal kalitlarini öqimaydi).
- Hujjat sanasi (1C "Дата документа", saqlaş formati 4): har hujjat jadvalida tizim ustuni `date` ("devor
  soati", indeks bilan). Formada "Номер ... Дата ..." qatori (yangi hujjatda joriy vaqt); ötkazişda harakatlar
  şu sana bilan yoziladi - alohida "Дата проведения" maydoni olib taşlandi, guruhlab ötkazişda har hujjat öz
  sanasi bilan. Röyxat, jurnal, hujjat tanlovi va qidiruv `date` böyiça tartiblanadi va filtrlanadi
  (`?date__from=&date__to=`, `sort=date`); "Создан" ustuni standart yaşirin. API: `header.date` (yaratiş va
  tahrir), `POST .../post` da `period` endi ixtiyoriy (berilmasa - hujjat sanasi), boşqa period bilan
  ötkazilsa hujjat sanasi şunga tenglaşadi. Raqam davri (`numbering` yil/oy) hujjat sanasidan. Sörov tilida
  `Document.X.date`, bosma şaklda `{date}`. `date` nomli sarlavha maydoni endi sxema xatosi.
  Eski bazalar özi yangilanadi: yiğilgan dasturda format 3 -> 4 qadami (oldin zaxira), `irmoq run` da har
  işga tuşişda tekşiruv (PostgreSQL ham); ötkazilgan hujjat sanasi - harakatlarining eng erta sanasi,
  qolganlari - yaratilgan vaqt.
- Yagona elementli maydonni yaşiriş (1C "Несколько организаций"): `ref: Catalog.X` maydonida (sarlavha, tabel
  qismi, maʼlumotnoma rekviziti) `auto_single: true`. Maʼlumotnomada aynan bitta faol element (öçirişga
  belgilanmagan, guruh emas, foydalanuvçiga körinadigan) bölsa, yangi yozuvda u özi tanlanadi va maydon
  (tabel qismida - ustun) formadan yaşiriladi, qiymat saqlaşda yuboriladi. 0 yoki 2+ element, yoki saqlangan
  yozuvda boşqa qiymat (yoki böş) bölsa - maydon odatdagidek. Faqat interfeys: bazaga va API tekşiruviga
  taʼsiri yöq, standart - false. `/api/v1/metadata` maydonida `auto_single`. Boşqa turdagi maydonda - sxema xatosi.
- Nomsiz elementlarni tekşiriş: `GET /api/v1/missing-names?lang=` (faqat admin) - joriy tilda sinonimi
  (va en zaxirasi) yöq maʼlumotnoma, hujjat, tabel qismi, maydon, registr, hisobot, jurnal, topşiriq va işlov
  röyxati (`SchemaRegistry.MissingNames`). Ilovada admin uçun yopiladigan ogohlantiriş, Konfiguratorda "Aa"
  tugmasi - röyxat, har band obyektning kerakli vkladkasini oçadi.

Tuzatiş:
- Hujjat formasida sarlavha guruhi ("Шапка") nomsiz çiziladi; sinonimsiz tabel qismi identifikator ("rows")
  örniga "Табличная часть" deb körsatiladi (bir neçta bölsa nomi qavsda).
- Özbek kirill interfeysida bir xil atamalar bir xil yoziladi: "Excel" (avval "Ексел" va "Эксел" aralaş; endi
  ru, en va uz-Latnʼdagi kabi "Excel", "Excelдан юклаш"), şuningdek "этилди", "заҳира", "объект", "сальдо",
  "фильтр" (avval ikki xil yozilgan). Test kirill katalogida "Excel"ni ruxsat etilgan atama sifatida qabul qiladi.

## 0.15.0 (2026-12-06)

Yangi (UK rejasi platforma işlari, ikkinçi agent yozgan, 2026-12-06 da körib çiqilib qöşildi):
- P9 konfiguratsiya maʼlumot migratsiyasi (1C "обработчики обновления"): `app.yaml` `migrations: [{version, script}]`,
  skriptda `migrate.ensure_catalog(...)` va `migrate.fill_null(Register.X, ustun, qiymat)` (faqat NULL ustunni
  töldiradi). Versiya böyiça bir marta, bitta tranzaksiyada, oldin zaxira; xatoda maʼlumot özgarmaydi. Ölçov
  töldirilgan registrning jamlanmasi yangi tuzilma bilan qayta quriladi. Hozirça faqat yiğilgan dasturda (Savdo.exe
  kabi, SQLite); `irmoq run` va PostgreSQLʼda bajarilmaydi.
- P10 "har qanday hujjat" havolasi: registr maydonida `ref: Document.*` yoki `refs: [Document.A, Document.B]` -
  ikki ustun (`<nom>`, `<nom>_type`), FK örniga ötkazişda hujjat mavjudligi tekşiriladi. Hozirça faqat
  jamğaruvçi registr maydonlarida (boşqa joyda - sxema xatosi).
- P11 `allocate(summa, bazalar[, scale])`: summani mutanosib taqsimlaş, yaxlitlaş qoldiği oxirgi qatorga.
- P1 işlovlarda taşqi HTTP: `http.get` / `http.post`, faqat `app.yaml` `http_allowed_domains` dagi domenlarga
  (yönaltiriş ham tekşiriladi), 15 soniya, javob 2 MB gaça.
- P6 bank köçirmasi: `POST /api/v1/import/bank-statement` - 1C `1CClientBankExchange` faylini (UTF-8 yoki
  Windows-1251) öqib tölovlar röyxatini qaytaradi (hujjat yaratmaydi).
- Konfiguratsiyalar: `configs/korxona` (UK analogi, Ф1-Ф5 bosqiçlari), `configs/hosting`, `configs/bulut`.

Yangi (interfeys):
- Röyxat körinişlari (B79): maʼlumotnoma röyxatida "Список / Дерево / Плитка". "Дерево" - ierarxik
  maʼlumotnomada çapda guruhlar daraxti, öngda tanlangan guruh içi; "Плитка" - rasm maydoni (`format: image`)
  bor maʼlumotnomada rasm, nom va ikki maydon. Maʼlumotnoma va hujjatlar röyxatida "Панель" - yon tafsilot paneli:
  qatorni bosiş yozuvni panelda körsatadi, ikki marta bosiş oçadi. Tanlov foydalanuvçi sozlamasida
  (`settings/user/list/<ob'ekt>.view`) saqlanadi.
- Menyuni sozlaş (B81): çap panel pastida "Настройка меню". "Моё меню" - bölimlar tartibi, bölim va bandlarni
  yaşiriş, "Избранное" (bandning yulduzçasi; menyu tepasida alohida blok). "Для всех" (faqat administrator,
  `settings/shared/menu/nav`) - hamma uçun yaşiriş va tartib; şaxsiy sozlama uning ustiga faqat farqni saqlaydi.
  "Сбросить" - şaxsiyda administrator sozlamasiga (sevimlilar qoladi), umumiyda konfiguratsiyaga. Ruxsatlar
  özgarmaydi - yaşirilgan obyekt manzil bilan oçilaveradi. Hozirça faqat bölimli (podsistemali) menyuda.

Özgariş:
- Menyu 1C tartibida (bölim içi): tepada "Создать" (bölimdagi hujjatlar, faqat yaratiş huquqi bilan), keyin
  muallif guruhlari (röyxatlar), "Отчёты" (hisobotlar), "Сервис" (işlovlar) va yiğilgan "См. также" (registrlar;
  oçilsa oçiq qoladi). Har bandda tur belgisi (hujjat, maʼlumotnoma, registr, hisobot...). Bölimda `important:
  [Register.Stock]` - element o'z guruhida, tepada va qalin qoladi. `/api/v1/metadata`: `subsystems[].important`,
  `documents[].can_write`.
- Bir bölimda ikki xil element bir xil nom bilan körinsa (masalan hujjat va registr "Оформление подписки")
  administratorga ogohlantiriş (`nav_problems`, sahifa tepasida). Xato emas - konfiguratsiya oçilaveradi.

## 0.14.0 (2026-12-06)

Yangi:
- Hujjat bosqiçlari marşruti (`state_route:`, B71; OneBase "Этапы объекта"): ruxsat etilgan ötişlar, ötiş uçun
  rollar (administrator har doim ötkaza oladi), bosqiçdagi muddat (`deadline_days`), rejim `warn` (standart:
  marşrutdan taşqari ötiş yoziladi va tarixda belgilanadi) yoki `strict` (rad etiladi, 409 `state_transition`).
  Formada faqat mumkin bölgan bosqiçlar va marşrut sxemasi; "Система" menyusida "Bosqiçlar: qayerda qotib qoldi"
  (`GET /api/v1/documents/{name}/stages`: bosqiçlar böyiça soni, muddati ötganlar, marşrutdan taşqarilar).
  Bazada yangi jadval yöq (ötişlar tarixi - `irmoq_events`).
- Jonli röyxat va bildirişnomalar (B72; OneBase "Живой список", "Уведомления в реальном времени"): server ->
  brauzer SSE kanali `GET /api/v1/events`. Boşqa foydalanuvçi (yoki işlov, HTTP servis, import) maʼlumotni
  özgartirsa oçiq röyxat F5 siz yangilanadi, oçiq formada "boşqa foydalanuvçi özgartirdi" ogohlantirişi
  çiqadi (kiritilgan maʼlumot yöqolmaydi). Skriptda `notify(kimga, "matn")` (ötkaziş, işlov, HTTP servis):
  login, `"role:Nom"` yoki `"*"`; amal muvaffaqiyatli tugagaçgina yuboriladi. Hodisalar öqiş huquqi böyiça
  filtrlanadi.

- Konfigurator 1C körinişida (1-bosqiç): çapda yiğiladigan metadata daraxti 1C tartibida (Общие, Справочники,
  Документы, Журналы, Отчеты, Обработки, ПВХ, Планы счетов, ПВР, регистрлар, Задачи), belgilar bilan, obyekt içida
  rekvizitlar, tabel qismlari, formalar va maketlar; asboblar paneli (qöşiş, xossalar, matn, yangilaş, yiğiş) va
  nom/sinonim böyiça qidiruv. Obyekt tanlanganda xossalar oynasi, çapda vkladkalar: Основные (nom, tur, 4 tilda
  sinonim - `PUT /api/v1/configurator/object/{kind}/{name}`), Данные (rekvizitlar; hujjatda sarlavha va har bir tabel
  qismi alohida, yangi tabel qismi - `?section=`), Формы (forma dizayneri), Права (rollar x amallar matritsasi, şu obyekt
  böyiça), Текст (YAML). Tuzatildi: Konfiguratorda `false` qiymatli mantiqiy atributlar (selected, disabled, checked)
  qöyilib qolardi - maydonlar muharririda turlar notöğri körinardi, ↑/↓ tugmalari öçiq edi.

- Konfigurator, 2-bosqiç: xossalar oynasida yangi vkladkalar - Нумерация (prefiks, uzunlik, davriylik, qaçon beriladi),
  Движения (qaysi registrlar, buxgalteriya, maʼlumot va hisob-kitob registrlariga yozadi + ötkaziş moduli Monacoʼda),
  Макеты (bosma şakllar: nom, sarlavha, maydonlar, tabel qismlari, pastki matn; tarjima va Excel blank saqlanadi),
  Ввод на основании (manba hujjat va töldiriş skripti), Прочее (standart tartib, indekslar, `before_write`,
  `post_question`, `on_change`, davr yopuvçi hujjat, ierarxik maʼlumotnoma). `PUT /api/v1/configurator/object/{kind}/{name}`
  `set` bilan faqat şu kalitlarni almaştiradi, xatoda fayl qaytadi.

Özgariş:
- `POST /api/v1/documents/{name}/{id}/state` endi 204 örniga 200 va `{from, state, changed, off_route}` qaytaradi;
  tarixda bosqiç özgarişi "qaysidan → qaysiga" körinişida, özgarişsiz çaqiruv yozilmaydi.

## 0.13.0 (2026-12-01)

Yangi:
- `order_by:` (maʼlumotnoma va hujjat): röyxat va tanlovning standart tartibi; foydalanuvçi ustunni tanlasa uniki.
  Böş qiymatlar oxirida, `decimal` sonli saralanadi (SQLiteʼda ham), ierarxik maʼlumotnomada papkalar birinçi.
- `indexes:`: istalgan rekvizit böyiça indeks va noyoblik (böş matn takrorlanişi mumkin). Takrorda aniq xato maydon
  nomi bilan (409 `unique_violation`). Mavjud bazada takrorlar bölsa dastur oçiladi, noyoblik yoqilmaydi va
  administratorga ogohlantiriş; Konfigurator "▶" esa bunday sxemani qabul qilmaydi. SQLite -> PostgreSQL köçiriş
  ham şu qoida bilan.
- `before_write:` (maʼlumotnoma va hujjat): saqlaşdan oldingi tekşiruv skripti - `reject()` saqlamaydi, `set({...})`
  qiymatni töldiradi; forma, REST va Excel importida işlaydi, tahrirda skript yakuniy holatni köradi.
- `post_question:` (hujjat): "Провести" bosilganda foydalanuvçiga savol (`ask("...")`), rozi bölmasa hujjat
  saqlangan, lekin ötkazilmagan qoladi. REST integratsiyalari savolsiz ötkazadi.
- Ofisda bir neçta kompyuter (B68): Launcherʼda "Локальная сеть" belgisi (baza 0.0.0.0 da tinglaydi, röyxatda
  boşqa kompyuterlar uçun manzil); foydalanuvçilar yaratilmagunça tarmoqdan kiriş rad etiladi (faqat server
  kompyuterining özida). Windows xizmati: `irmoq service install|uninstall|start|stop|status` va
  `Savdo.exe service ...` - avtomatik işga tuşiş, yiqilsa qayta işga tuşiriş, LAN porti uçun brandmauer qoidasi,
  jurnal `<nom>-service.log`. `GET /healthz` - tayyorlik tekşiruvi. `irmoq run` Ctrl+C da serverni töğri töxtatadi.
- Rasm maydoni (`format: image`, B69): kartoçkada yuklaş va köriş, röyxatda kiçik rasm; faqat PNG, JPEG, GIF,
  WebP (5 MB gaça), mazmuni bazada. Formatlangan matn (`format: richtext`): qalin, kursiv, tagiga çizilgan, röyxatlar;
  server xavfsiz teglargaça tozalaydi.
- Böysunuvçi maʼlumotnoma (`owner:`, B70; 1C "Владельцы"): elementda "Владелец" rekviziti, ega kartoçkasida
  böysunuvçilar röyxati va egasi töldirilgan yangi element; hujjatda tanlov avtomatik ega böyiça toraytiriladi
  (ega tanlanmagan - röyxat böş).
- Savdo 1.0.2: kontragent ИНН va ПИНФЛ noyob, röyxat nomi böyiça; tovar rasmi; kontragent şartnomalari (sotuv va
  xaridda şartnoma tanlanadi). Savdo `min_platform: "0.13"` (eski platforma `indexes:`, `owner:`, `format:` kalitlarini
  bilmaydi - aniq xabar bilan oçilmaydi).

## 0.12.0 (2026-12-01)

Yangi (B64 - konfiguratsiya bazada, mijoz qatlami; tahlil `docs/b64_konfiguratsiya_bazada_tahlil.md`):
- Yiğilgan dasturda (`irmoq pack`, masalan `Savdo.exe`) Konfigurator işlaydi: özgarişlar dastur içidagi asos
  konfiguratsiyaga emas, mijoz bazasining `irmoq_config_layer` jadvaliga yoziladi; sxema = asos + qatlam. Asos faylini
  özgartiriş uning nusxasini qatlamga yozadi (asos variantining xeşi bilan), asos bilan bir xil mazmun - nusxa öçadi.
  Asos obyektini öçirib bölmaydi (409 `config_protected`); qulflangan naşrda (`pack -lock`) asos fayllari oçilmaydi,
  faqat yangi obyektlar qöşiladi. "Система" menyusida administrator uçun "Конфигуратор".
- Yetkazuvçi yangilanişi: yangi exe asosni almaştiradi, mijoz özgarişlari qoladi. Ikkala tomon bir faylni
  özgartirgan bölsa (yoki yetkazuvçi faylni qöşgan / olib taşlagan) - ziddiyat: ilovada banner, Konfiguratorda
  "Доработки в базе" oynasi, farq, "Оставить мое" / "Взять поставщика". Mijoz özgarişi öz-özidan yöqolmaydi.
- Qatlam bilan sxema yuklanmasa dastur asos bilan oçiladi (baza özgarmaydi, xato administratorga körsatiladi).
- Qatlam versiyalari tarixi bazada ("Версии": surat, farq, qaytariş), faylga çiqariş va fayldan yuklaş (zip),
  `Savdo.exe -layer-export <papka>` / `-layer-import <papka>` (hamkor özgarişlarni gitʼda saqlaşi va boşqa bazaga
  köçirişi uçun). SQLite -> PostgreSQL köçiriş qatlam va versiyalarni ham köçiradi.

Tuzatiş:
- `TestSQLite_APITokens` taxminan 256 işga tuşirişdan birida yiqilardi (token "00" bilan tugasa).

## 0.11.2 (2026-12-01)

Tuzatiş:
- `irmoq run -backend sqlite` foydalanuvçilarni baza yonidagi `<baza>.auth.json` dan öqiydi (qadoqlangan dastur bilan
  bir xil): bitta baza `Savdo.exe` bilan ham, Launcher / `irmoq run` bilan ham bir xil login va parollar bilan oçiladi.
  Sxema papkasida eski `auth.json` bölsa va baza yonida fayl bölmasa - avvalgidek öşa.
- `scripts/release.ps1 -InstallDir <papka>`: tayyor fayllarni doimiy papkaga ham köçiradi.

## 0.11.1 (2026-12-01)

Tuzatiş:
- Yuqori qism bitta qatorda (B63, Zavod Control uslubi): dastur nomi, "Главная" va oçiq formalar (ixçam yorliqlar),
  öngda qidiruv, mavzu, "Система", eng öngda masştab. 0.11.0 dagi ikki qatorli variant örniga. Versiya dastur nomi
  ustidagi izohda; tor ekranda faol forma köriniş sohasiga suriladi.

## 0.11.0 (2026-12-01)

Platforma:
- Yuqori qism 1C uslubida (B63, barça konfiguratsiyalar): 1-qator - dastur nomi, örtada qidiruv (Ctrl+K), öngda
  mavzu, foydalanuvçi va "Система" (til tanlaş şu menyu içida); 2-qator - "Главная", oçiq formalar yorliqlari,
  eng öngda masştab. Bölimlar (podsistemalar) çap panelda: joriy bölim oçiq, qolganlari sarlavha.

## 0.10.0 (2026-12-01)

Platforma (patternlar tahlili, `docs/irmoq_kitob_patternlari_tahlil_2026-12-01_1710.html`):
- Idempotentlik kaliti (B59): `Idempotency-Key` sarlavhasi `POST /catalogs/{name}`, `POST /documents/{name}` va
  `/hs/*` uçun; kalit va javob yozuv bilan bitta tranzaksiyada; takror sörov yozmaydi va avvalgi javobni
  qaytaradi (`Idempotent-Replayed: true`), kalit boşqa sörov bilan - 422 `idempotency_mismatch`.
- Ötkazişdan çiqariş izi (B60): öçirilgan harakat, provodka va yozuvlar nusxasi şu tranzaksiyada
  `sys_unpost_log` ga (kim, qaçon, sabab); admin uçun hujjatning "История" oynasi va `GET /api/v1/unpost-log`;
  SQLite -> PostgreSQL köçirişda ham köçadi. DELETE xatti-harakati özgarmadi.
- Maydon formati (B61): `pattern:` (anchorli RE2) va `pattern_message:` (tillar böyiça) - API, import va
  skriptda tekşiriladi, UI saqlaşdan oldin ham tekşiradi; bazadagi eski qiymatlar öqiladi.
- Patternlar daftari `docs/PATTERNS.md` (B62).

Savdo 1.0.1: kontragentda alohida `ИНН` (9 raqam) va yangi `ПИНФЛ` (14 raqam), ikkalasi ixtiyoriy va
formati tekşiriladi; sayt buyurtmasida xaridor ИНН yoki ПИНФЛ böyiça topiladi.

## 0.9.0 (2026-12-01)

Platforma:
- SI yordamçi (B33, OneBase "ИИ-помощник" namunasi): baza içidagi chat jonli maʼlumot böyiça javob beradi.
  Standart holda ÖÇIQ; admin sozlaydi (`#/ai`: protokol, manzil, model, kalit - kalit qayta körsatilmaydi,
  `${env:NOM}` mumkin). Ikki protokol: `anthropic` (rasmiy Go SDK, standart model `claude-opus-5-5`) va `openai`
  (OpenAI-mos: DeepSeek, OpenAI, lokal Ollama / LM Studio). Model bazani faqat öqiydi - sörov tili orqali
  (`describe_data`, `run_query`: 200 qator, 30 soniya); har manbaning öqiş ruxsati tekşiriladi
  (`storage.PlanSources`: havola böylab ötiş va içki sörovlar ham); qator çeklovi yoki yaşirin maydoni bor
  foydalanuvçiga maʼlumot asboblari berilmaydi. Yangi tizim ruxsati `system: [ai]`. Javob matni xavfsiz
  çiziladi (faqat içki `#/...` havolalar). Hujjat: `docs/ai_assistant.md`; AGENTS.md 20-qoida.
- MCP server (`irmoq mcp -schema <papka> [-overlay] [-db <baza.db>]`, stdio): taşqi SI agentlar uçun `check`,
  `describe`, `query`, `langref`, `check_script` - faqat öqiydi.
- Davr yopuvçi hujjat (`closes_period: true`, B57): ötkazişdan oldin ketma-ketlik tekşiruvi (409
  `sequence_broken`), ötkazilgaç taqiqlaş sanasi, ötkazişdan çiqariş - davr qayta oçiladi (faqat eng
  sönggi yopiliş). Skriptda `ledger_balances.<Registr>.list({account, as_of})` - hisob qoldiqlari subkonto
  kesimida. Tuzatiş: faqat provodka yozgan hujjatni bekor qilişda taqiqlaş sanasi tekşirilmasdi.
- Moslik namunalari: 0.8.0 va 0.9.0 bazalari (`standalone/testdata/compat/`).

Eslatma: Anthropic SDK boğliqligi dastur hajmini taxminan 9 MB ga oşiradi (27 -> 36 MB).

## 0.8.0 (2026-12-01)

Platforma:
- Universal `irmoq.exe` (B48): bitta dastur - `run`, `pack`, `unpack`, `version`, `launcher`. Konfiguratsiya
  `pack` bilan tayyor dasturga Goʼsiz qadoqlanadi (sxema exe oxiriga zip sifatida qöşiladi, `-lock` - oçib
  bölmaydigan), Windows belgisi va versiya maʼlumoti bilan; Konfiguratorda "Собрать программу"; reliz arxivi
  skripti (`scripts/release.ps1`: konsol va oynali dastur, sha256).
- Konfiguratsiyani yangilaş (B50, 1C "Обновление конфигурации" namunasi): bazada konfiguratsiya relizi
  (`app_version`) saqlanadi, eski relizga qaytiş rad etiladi (migratsiyadan oldin); yangilaşdan oldin avtomatik
  zaxira; `kind: update_handler` (reliz böyiça bir martalik işlov), işlovda `catalogs.<X>.set(id, fields)`;
  `releases/<versiya>.md` - "Что нового" oynasi.
- Platforma yangilanganda moslik (B51): saqlaş formatini bosqiçma-bosqiç yangilaş (zaxira, bitta tranzaksiya),
  `min_platform` (konfiguratsiya talab qiladigan platforma versiyasi), 0.7.0 bazasi namunasi va moslik testi;
  AGENTS.md 18-19-qoidalar.
- Konfigurator: Tengo sintaks-yordamçi (B52) - til maʼlumotnomasi (har kontekst globalʼlari), avtotöldiriş va
  izoh (hover); konfiguratsiya versiyalari tarixi (B54) - surat ("▶" dan keyin avtomatik va qölda), soliştiriş,
  qaytariş; veb-otladchik (B53) - hujjat ötkaziş skripti va işlovda töxtaş nuqtalari (şartli ham), qadam,
  özgaruvçilar, ifoda hisoblaş; bajariş quruq, bazaga yozilmaydi.
- Subkonto turi nomi: `subconto_type`da `synonyms:`; yöq bölsa yagona maʼlumotnomaning sinonimi (interfeysda
  identifikator örniga).
- Hujjatlar: platforma va konfiguratsiyani işlatiş yöriqnomasi (`docs/irmoq_yoriqnoma_*.html`).

## 0.7.0 (2026-12-01)

Platforma:
- Reglament işlari (`kind: scheduled_job`, OneBase `scheduled/` namunasi): cron jadvali, işlov (`processor`) va
  parametr şablonlari ({{today}}, {{now}}, {{today|minus_days:N}}, {{today|start_of_month}}); işga tuşiruvçi
  `irmoqapi` va bitta faylli dasturda; tarix (oxirgi 50), yoqiş/öçiriş, "Запустить" (`/api/v1/jobs`, admin).
- Ilova fayllar (1C "Присоединенные файлы"): maʼlumotnoma, hujjat va topşiriqqa fayl biriktiriş (20 MB gaça,
  bazada saqlanadi; ruxsat va RLS obyektnikidek; HTML/SVG heç qaçon sahifa sifatida oçilmaydi); SQLite ->
  PostgreSQL köçirişda fayllar ham köçadi; obyekt savatda öçirilsa fayllari ham.
- Excel blank bosma şakl: `print_forms[].template: templates/x.xlsx` - kataklarda {maydon}, {bölim.maydon}
  (har qator uçun takrorlanadi), {sum:bölim.maydon}, {number}, {today}; uslub va birlaştirilgan kataklar
  saqlanadi; örinbosarlar sxema yuklanganda tekşiriladi.
- "Сообщить об ошибке" (OneBase namunasi): har xatoga kod (`E-XXXXXX`, xabarda körinadi), hisobot matni (versiya,
  muhit, xato tafsiloti), fayl / nusxa / GitHub; `app.yaml` `support:` (qöllab-quvvatlaş aloqasi). Dastur özi
  heç narsa yubormaydi. Panic endi 500 `internal` (avval 400 edi).
- Savat (1C "Удаление помеченных объектов"): öçirişga belgilanganlar röyxati va havolalar tekşiruvi bilan
  jismoniy öçiriş (admin).
- Hujjat kengaytmasi (`kind: document_extension`) va sxema qatlamlari (`-overlay`): pullik naşr asos
  konfiguratsiyani nusxalamasdan ustiga qöyiladi; `kind: app_edition`.
- "О программе": işlab çiqaruvçi, reliz, naşr, logotip va belgi (`app.yaml` vendor/version/copyright/website/
  edition/logo/icon).
- Röyxatlar: Excelʼga yuklaş, ustun böyiça saralaş, ustunlarni sozlaş, hisoblagiç kartalari (Hammasi /
  Ötkazilgan / Qoralama / Belgilangan), "Строк на странице", röyxat jami (`list_totals`).
- Interfeys: yangi zamonaviy mavzu (yorug' / qoronği / tizimdagidek), masştab, global qidiruv (Ctrl+K), oçiq
  sahifalar yorliqlari, tabel qismida "Итого" va klaviatura (Insert, Ctrl+Delete), saqlanmagan özgariş
  ogohlantirişi va Ctrl+S / Ctrl+Enter, hisobot
  diagrammalari (bar / line / pie), filtrda "Сегодня / Этот месяц / Этот год".
- Ierarxik maʼlumotnoma (`hierarchical: true`), daşbordni avtomatik yangilaş (`refresh:`).

Savdo (konfiguratsiya, Standart):
- QQS: soliq rejimi sozlamada (aylanmadan soliq / soddalaştirilgan / umumiy), stavkalar konstantalarda,
  hujjat qatorlarida "Ставка НДС" va "Сумма НДС", `VatTurnover` registri, "НДС по месяцам".
- FINSOFT XK "О программе" maʼlumotlari va logotipi; "Счет на оплату" Excel blanki.

## 0.6.2 (2026-12-01)

- Hisobot: böş natijada va sozlaş panelida ortiqça "null" yozuvi çiqmaydi.
- Sörov hisobotlarining `&From`/`&To` (şuningdek `DateFrom`/`DateTo`, `Begin`/`End`) sana parametrlari örnatilgan:
  berilmasa joriy oy (boşi / keyingi oy boşi), filtr formasida "Период с / Период по" nomi bilan; avval
  ular töldirilmagunça hisobot heç narsa körsatmasdi.

## 0.6.1 (2026-12-01)

- Hujjatdan nusxa oliş ("Скопировать", 1C): yangi hujjat şu sarlavha va qatorlar bilan (raqamsiz, ötkazilmagan).
- Hujjatlar röyxatida filtr: holat (ötkazilgan/ötkazilmagan), yaratilgan sana oraliği, kontragent;
  API röyxatlarida umumiy oraliq filtri `maydon__from` / `maydon__to` (sana va butun son maydonlari).
- Guruhlab ötkaziş va ötkazişni bekor qiliş: röyxatda belgilangan hujjatlar, natija har biri böyiça.

## 0.6.0 (2026-12-01)

- Yangi özbek lotin alifbosi (alfavit.uz, 2026): interfeys (`uz-Latn`) va Savdo/demo sinonimlarida
  tutuq belgisi `ʼ` (U+02BC; oddiy `'` emas), özlaşma sözlarda `ц` -> `s` (`-tsiya` -> `-siya`), qolgan
  eski imlo izlari tuzatildi; test buni katalog va sxema sinonimlari uçun tekşiradi.
- Obyekt tarixi (1C "История изменений"): hujjat va maʼlumotnoma elementi ustidagi amallar (yaratiş,
  tahrirlaş, ötkaziş, bekor qiliş, belgilaş, bosqiç) foydalanuvçi va vaqt bilan; formada "История".
- Forma vkladkalari (`form.groups[].page`) va köp qatorli matn (`multiline: true`).
- Röyxatlarda qidiruv maydoni (maʼlumotnoma, hujjatlar; server `?q=`).
- Maʼlumot registriga Excel/CSVʼdan import (masalan narxlar röyxati).
- Hisobot: umumiy (admin) variantlar; Konfigurator konstruktorida hisoblanadigan körsatkiçlar va pivot.
- Konfigurator daraxtida jurnallar, bölimlar, HTTP servislar; yangi HTTP servis şabloni.
- Barça Tengo skriptlariga vaqt çegarasi (60 s; HTTP servis 30 s) — çeksiz tsikl sörovni osib qöymaydi.
- Telefon ekranida hujjat formasi gorizontal toşib ketmaydi.
- Savdo: kontragentda telefon va manzil ("Контакты" vkladkasi), izohlar köp qatorli.

## 0.5.0 (2026-12-01)

Takomillaştiriş işi (reja va jurnal: `docs/irmoq_improvement_plan.md`).

Platforma:
- Taqiqlaş sanasi (1C "Дата запрета изменения"): şu sanagaça hujjatni ötkaziş, bekor
  qiliş va öçirişga belgilaş rad etiladi (409 `period_locked`); "Tizim" menyusida.
- Ketma-ketlikni tiklaş (1C "Восстановление последовательности"): orqa sana bilan
  ötkazilganda buzilgan sana belgilanadi; `POST /api/v1/repost` sanadan keyingi hujjatlarni
  xronologik qayta ötkazadi (FIFO tannarx töğrilanadi), xatoda töxtab davom ettiriladi.
- Skriptda sanaga köra qoldiq: `balances.<R>.get(dims, sana)` (qulf va Smart Retry bilan).
- Avtomatik zaxira (`kind: app` -> `backup:`; SQLite VACUUM INTO, PostgreSQL pg_dump),
  "Резервные копии" sahifasi.
- Excel/CSV import: maʼlumotnomaga (hammasi yoki heç narsa, takrorlarni ötkaziş) va hujjat
  tabel qismiga; havolalar nom/artikul/STIR böyiça topiladi; taşqi kutubxonasiz xlsx öquvçi.
- HTTP servislar: `kind: http_service`, `/hs/<servis>/<yo'l>`, Tengo işlovçi (`request`,
  `respond`, `query`, bufer orqali maʼlumotnoma/hujjat yaratiş), rol `http_services`.
- API tokenlar (integratsiya, Bearer) va sxemadan `GET /api/v1/openapi.json`.
- Kuzatuvçanlik: `slog` sörov logi, `GET /metrics` (Prometheus), maxfiy qiymatlarni yaşiriş.
- Hisobotlar: Excel (.xlsx) eksport, foydalanuvçi sozlamalari (ustunlar, tartib, filtrlar),
  iş vaqtida guruhlaş va körsatkiçlar, pivot (ustunlarga yoyiş), hisoblanadigan
  körsatkiçlar (`calculated:`, aniq decimal), nomlangan variantlar, drill-down (guruhdan
  registr harakatlariga).
- Daşbordda tez amallar vidjeti (`view: actions`).
- `optional: true` barça turlar uçun (böş — NULL; bool bundan mustasno);
  `default_constant` maʼlumotnoma formasida; ПВР formulalari va mapping skriptlarida modullar.
- Tanlov maydoni va röyxatlar serverda qidiradi va faqat körinayotgan havolalar nomini
  söraydi (`?q=`, `?ids=`) — katta maʼlumotnomalar brauzerga töliq yuklanmaydi; jurnal sahifalanadi.
- Röyxatlarda yaratilgan vaqti mahalliy vaqtda; audit yozuvlari UUIDv7 (barqaror tartib).
- `transfer` (SQLite -> PostgreSQL) tizim sozlamalarini ham köçiradi.
- Tabel qismi nomi skript globalʼi (`period`, `header` ...) bilan töqnaşsa — yuklaş xatosi.

Savdo:
- Buyurtmani yopiş hujjati (qolgan rezerv va jönatilmagan qoldiq böşaydi).
- Qaytariş "qaytariş mumkin bölgan sotuvlar" registri bilan (qulf ostida tekşiruv).
- Inventarizatsiya hisob qoldiğini hujjat sanasidan oladi.
- Internet-dökon HTTP servisi (`Shop`: SKU böyiça qoldiq, buyurtma qabul qiliş) va `ShopBot` roli.
- Xaridorlar böyiça rentabellik hisoboti, boş sahifada tez amallar, avtomatik zaxira yoqilgan.

## 0.4.0 (2026-12-01)

- Maʼlumotnoma havolasi — qidiruvli tanlov maydoni (1C uslubi): nom va boşqa matn
  maydonlari (STIR) böyiça qidiruv, 8 ta moslik, "Показать все" (qidiruvli töliq röyxat
  oynasi), "+" (oynada yaratiş, yozilgan matn nomga ötadi, içma-iç ham), ⧉ (oçiş),
  klaviatura (↑/↓, Enter, Esc). Barça dasturlarda avtomatik.
- Hujjatga havola maydoni — hujjatlar röyxatidan (raqam va sana) tanlaş.
- `kind: journal` — hujjatlar jurnali (bir neçta hujjat turi bitta röyxatda, umumiy
  ustunlar, ruxsat böyiça), bölimlarda `Journal.X` elementi.
- `optional: true` endi havola maydonida ham (bazada NULL, FK saqlanadi).
- SQL zaxira sözlari (`order`, `group`, `user` ...) maydon nomi sifatida sxema yuklaşda
  aniq xato bilan rad etiladi (avval DDL bazada yiqilardi).
- Savdo: xaridor buyurtmasi (rezerv, böş qoldiq nazorati), taʼminotçiga buyurtma,
  buyurtma asosida sotuv/kirim, jönatiladigan buyurtmalar va rezervlar hisobotlari,
  hujjatlar jurnallari, umumiy `pricing` moduli.

## 0.3.0 (2026-12-01)

- Hisobot sörovida örnatilgan sana parametrlari: `&Now`, `&Today`, `&MonthStart`,
  `&NextMonthStart`, `&QuarterStart`, `&YearStart` — berilmasa server joriy sanadan
  töldiradi; filtr formasida standart qiymat bölib çiqadi ("şu oy" KPIʼlari).
- Sörov natijasidagi havola ustunlari turini saqlaydi (`PlanColumn.Ref`): hisobot va
  diagrammada UUID örniga nom.
- Bosma şakl: `translations` (sarlavha, heading, footer tillar böyiça) va
  `totals: [ustunlar]` — "Jami" qatori, decimal aniq yiğiladi.
- UI: hujjat harakatlari va daşbord vidjetlari foydalanuvçiga ruxsat etilganlari bilan
  çeklanadi (masalan sotuvçiga tannarx körinmaydi).
- Savdo konfiguratsiyasi: oy KPIʼlari, rentabellik, sotuv va foyda hisobotlari, qarzlar
  qaydnomasi, pul oqimi, nakladnoylar, rollar (sotuvçi, omborçi, rahbar), qatorda summa.

## 0.2.0 (2026-12-01)

`v0.1.0`dan (2026-09-27) beri 49 ta commit.

### Skript va ötkaziş
- `balances.<Registr>.list(filter)` — qism-kalit böyiça barça qoldiq qatorlari (FIFO
  partiyalari), qulf va Smart Retry bilan; `Tx.ListBalances`.
- Registrda `lock_by` — qulf granulyarligi (ötkaziş, qoldiq öqiş, Unpost bir xil).
- Skriptda `document_id`, `period`, `constants` globalʼlari.
- Umumiy skript modullari: sxemadagi `modules/<nom>.tengo`, `import("nom")`.
- `ledger_balances.<Ledger>.get` — provodka qoldiği, Smart Retry bilan.
- Hujjatda `on_change:` — maydon özgarganda formani töldiradigan skript (1C ПриИзменении).
- Uzluksiz hujjat raqami: `numbering.assign: post`.

### Metadata
- `kind: constants` — konstantalar (bitta qatorli jadval, `default:`), maydonda `default_constant:`.
- `kind: subsystem`, `kind: app` — interfeys bölimlari, dastur sarlavhasi, boş sahifa daşbordi.
- `optional: true` — ixtiyoriy matn maydoni.
- `choice_filter` — havola tanlovini çeklaş.
- Yangi turlar storage/API/UI bilan: `task`, `processor`, ПВХ (`chart_of_characteristics`,
  filtr va GIN indeks), ПВР + `calculation_register` (siqib çiqariş, Перерасчет),
  `chart_of_accounts_mapping` (tarjima va jurnalga yoziş).
- `audit_trail` (noperiodik maʼlumot registri, `sys_audit_log`).

### Xavfsizlik
- RBAC: rollar (`roles/*.yaml`), foydalanuvçilar, ruxsat tekşiruvi; qator darajasi (RLS:
  hujjat, maʼlumotnoma, registr, maʼlumot registri, buxgalteriya registri — hisob va
  subkonto böyiça); maydonni yaşiriş (`hidden_fields`).
- TOTP (ikki bosqiçli kiriş), OIDC/SSO (PKCE, guruh -> rol), login urinişlari çeklovi.

### Saqlaş va migratsiya
- Migratsiya: yangi obyekt jadvallari, mavjud jadvalga ustun qöşiş; buzuvçi rejim
  (DROP, RETYPE; SQLiteʼda jadvalni qayta quriş) — faqat `allow_destructive`.
- Saqlaş formati tartibli raqam (yangiroq bazani eski dastur oçmaydi).
- SQLite zaxira va tiklaş (`-backup`, `-restore`, `-backup-keep`).
- FK xatosi maydon va qiymatni nomlaydi (`bad_reference`); PostgreSQL ulaniş puli;
  registr/ledger jadvallarida `recorder_id` indeksi.

### Interfeys
- Menyu bölimlari: yuqorida tablar, çapda yiğiladigan guruhlar, "Tizim" menyusi.
- Daşbordda KPI kartoçkalari (`view: total` sörov hisobotida ham).
- Konstantalar sahifasi, hujjat havolasi raqami bilan, platforma versiyasi sarlavhada.
- Konfigurator: rol dizayneri (RLS bilan), maydonlar muharriri, yangi turlar şablonlari.
- `irmoq-build -gui` — native WebView2 oynali `.exe`; mos kelmaydigan eski bazani
  zaxiraga olib, yangi baza bilan boşlaş taklifi.
- `-version` bayroği: `irmoqapi`, `irmoq-build`, yiğilgan dasturlar.

### Konfiguratsiyalar
- `configs/savdo` — kiçik savdo korxonasi uçun dastur (FIFO tannarx, qarzlar,
  kassa/bank, ombor amallari, narxlar, bölimlar), qarang `docs/savdo_plan.md`.

## 0.1.0 (2026-09-27)

Birinçi belgilangan holat: metadata (13 tur), PostgreSQL va SQLite, ötkaziş va bekor
qiliş, sörov tili, HTTP/JSON API, veb-UI, Konfigurator, Launcher, `irmoq-build`, i18n.
