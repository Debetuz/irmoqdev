# IRMOQ platformasini takomillashtirish — tahlil va reja (2026-12-01)

Ibrohim topshirig'i (2026-12-01 ~04:18): avval IRMOQ'ning o'zini takomillashtirish; bugungi
ishda chiqqan xatolar tahlili; OneBase roadmap'idagi "готово" bandlarini IRMOQ'da tatbiq
etish; reja asosida ~8 soat (04:18 — ~12:20) ishlash.

**Model qoidasi (2026-12-01, Ibrohim savoli):** har bajarilmagan bandda toifa belgisi bor:
`S`/`M` - Sonnet 5.5 ham bajara oladi; `L`/`XL` - faqat Opus 5.5 yoki Fable 5.2; `SEC` (xavfsizlik) - faqat Opus.
"Faqat Sonnet bandlarini bajar" buyrug'ida (yoki sessiya modeli Sonnet bo'lsa) agent FAQAT `S`/`M` bandlarni oladi,
`L`/`XL`/`SEC` bandlarga TEGMAYDI - ular `[ ]` holicha qoladi va hisobotda "Opus/Fable uchun qoldirildi" deb aytiladi.
Agent o'z modelini bilmasa, boshlashdan oldin buni aniqlaydi (sessiya modeli yoki buyruq matni bo'yicha).

**Davom ettirish (yangi sessiya yoki limitdan keyin):** shu fayldagi "Ish rejasi" ro'yxatidan
birinchi `[ ]` bandni oling; har band: kod -> test (SQLite + Postgres: klaster
`_git_backup/pgdata`, port 55432, `IRMOQ_TEST_DATABASE_URL=postgres://irmoq@127.0.0.1:55432/irmoq_test?sslmode=disable`;
`GOCACHE=/e/gocache GOTMPDIR=/e/gotmp`) -> brauzer (`_git_backup/qa/runqa.mjs`) -> commit ->
bandni `[x]` qiling va "Jurnal"ga qator yozing. Commit'larda AI belgisi YO'Q. GitHub'ga push —
faqat versiya bosqichi tugaganda (v0.5.0), avval AI qatorlari tekshiriladi.

## 1. Bugun nima qilindi (2026-12-01, ~02:00 — 04:18)

Savdo dasturi 1–6 bosqichlari va IRMOQ v0.2.0 -> v0.4.0 (qarang `CHANGELOG.md`,
`docs/savdo_plan.md`): FIFO (`balances.list`, `lock_by`), skript modullari, konstantalar,
`on_change`, bo'limlar (subsystem/app), KPI dashbord, bosma shakl tarjima/jami, sana
parametrlari, qidiruvli tanlov maydoni, hujjatlar jurnali, ixtiyoriy havola, versiyalash,
GitHub'ga yuklash.

## 2. Bugun topilgan va TUZATILGAN xatolar

| # | Xato | Qanday topildi | Tuzatish |
|---|---|---|---|
| 1 | `order` (SQL zaxira so'zi) maydon nomi — DDL ikkala bazada yiqildi | Savdo 6-bosqich testi | metadata `sqlReservedWords` — yuklashda aniq xato |
| 2 | So'rov hisobotida havola ustuni `uuid` bo'lib qoldi (diagrammada UUID) | brauzer skrinshoti | `PlanColumn.Ref`, `SchemaRegistry.RefField` |
| 3 | Bosma shakl rus interfeysida inglizcha chiqdi (tarjima zanjiri `en`ga tushdi) | brauzer | joriy til -> asosiy matn |
| 4 | Dashbord KPI so'rov hisobotida bo'sh ("—"): qator `cells` ichida | brauzer | UI + metadata tekshiruvi |
| 5 | Tanlov ro'yxati jadval ichida kesildi (overflow) | brauzer o'lchovi | `position: fixed` |
| 6 | GUI dasturda eski baza — tushunarsiz texnik xato | Ibrohim skrinshoti | "zaxiraga olib yangi baza bilan boshlash" so'rovi |
| 7 | Platforma versiyasi umuman o'zgarmas edi | Ibrohim savoli | `version` paketi, CHANGELOG, teglar |
| 8 | 33 ta eski commit'da `Co-Authored-By: Claude` | push oldidan tekshiruv | push'dan oldin tozalandi |
| 9 | `favicon.ico` 404 konsolda | brauzer konsoli | 204 |
| 10 | uz-Latn katalogida kirill "е" harfi | i18n testi | tuzatildi |
| 11 | Hujjatga havola maydonida xom UUID matni | brauzer | hujjatlar ro'yxatidan tanlash |
| 12 | Muhit: bash heredoc'da `\\x00`/`\\n` siqilishi (NUL bayt, buzilgan Go satr) | build xatosi | Edit vositasi / `chr(92)` |

## 3. Hali TUZATILISHI kerak (ochiq)

Holat 2026-12-16 da kodga solişhtirib tekşirildi (IRMOQ 0.42.0, Savdo 1.5.0). 12 banddan 11 tasi yopilgan.

Platforma (IRMOQ):
- [x] O13. Kelişuv hujjat mazmuniga bog'landi (2026-12-28, 0.62.0): yuborilgandan keyin özgargan hujjat eski kelişuv bilan
  ötmaydi, soliştiriş ötkaziş tranzaksiyasi içida (`api/approval_print.go`; `docs/qarorlar_tarixi.md`, «Kelişuv hujjat
  mazmuniga bog'lanadi»).
- [ ] O14. SQLite: 0.60.3 va undan eski bazada registrning `type: uuid` ölçovi katta harfli UUID bilan yozilgan bölsa, 0.61.0
  uni kiçik harf bilan qidirib topmaydi: qoldiq nol körinadi, `non_negative` esa çiqim yoki bekor qilişni manfiyga
  ötkazib yuborişi mumkin. Yangilaşda eski qiymatlar kiçik harfga keltirilsin, jamlanma qayta qurilsin; 0.60.3 da
  töldirilgan baza bilan test (`storage/registerkey.go`, `storage/sqlite/sqlite.go`) (Codex 5-qism, 2026-12-28).
- [x] O15. Amallar tarixida hodisaning hududi amal tugagandan keyin bazadan qayta öqilardi: orada hujjat boşqa hududga ötsa,
  hodisa begona hududga yozilardi. Endi hudud amal yozgan qatordan (`actedRow`, `api/history.go`) (Codex 5-qism). Test:
  `TestHistory_ScopeOfActedRow`. Kelişuv hodisalari - qaror tekşirgan qatordan (`approvalEvent`, `api/approval.go`), test:
  `TestApproval_EventScope` (0.63.6 da çiqdi).
- [x] O16. Şaxsiy sozlamalar (`user:<login>:...`, `api/user_settings.go`), SI qoralamalari (`a.User`, `api/ai_actions.go`) va takroriy
  sörov himoyasi (`api/idempotency.go`) hisobga emas, login matniga bog'langan. Login öçirilib, şu nom bilan yangisi oçilsa,
  eskisining sozlamasi va saqlangan javobi yangi xodimga ötardi. Endi kalit - `principal.accountKey` (`api/auth_handler.go`).
  Test: `TestAccountKey_ReusedLogin` (0.63.6 da çiqdi).
- [x] O17. Maʼlumotnomada yaşirin maydoni bor rol yangi element yarata olmasdi (403), maydon ixtiyoriy bölsa va sörovda berilmasa
  ham: `catalogCreateDefaults` uni böş qiymat bilan töldirardi, `writeHiddenOK` esa buni yoziş deb hisoblardi (`api/catalogs.go`).
  Endi tekşiruv töldirişdan oldin, foydalanuvçi yuborgan maydonlar böyiça. Test: `TestCatalogCreate_HiddenField` (0.63.6 da çiqdi).
- [x] O18. `TestIntegration_SequenceMark` PostgreSQL yöq joyda SKIP örniga yiqiladi: iç test taşqi testning `t.Skip` ini çaqiradi
  (`api/sequence_test.go`). Endi baza har iç testda öz `t` si bilan oçiladi, PostgreSQL yöq bölsa taşqi test boşida SKIP böladi.
- [ ] O19. Qayta ötkazişni hujjatlarni oldindan bekor qilmasdan bajariş: yangi harakatlar alohida hisoblanadi va hammasi bir
  tranzaksiyada almaştiriladi. Hozir davr hujjatlari avval bekor qilinadi, keyin bittalab ötkaziladi (`api/repost.go`):
  orada töxtasa qoldiqlar töliq emas, sotuv ötmaydi, hujjatlar esa navbat yordamida ötkazilgan holatga qaytadi (0.62.0).
  Hal qilinadigan savollar: ötkaziş skripti qoldiqni tranzaksiyadan taşqarida öqiydi - u yangi harakatlarni körişi kerak;
  katta davrda tranzaksiya hajmi va boşqa foydalanuvçilar kutişi. Hozir kerak emas (Ibrohim, 2026-12-28).
- [x] O20. Hujjat tarixida kelişuv amallari tarjimasiz edi: «Amal» ustunida `history.approval_submit` kabi kalit turardi. Sinov yana
  beştasini topdi: taşqi tizim (fiskal çek) amallari va butunlay öçiriş. 9 amalning 4 tilda matni bor. Test server kodidan tarixga
  yoziladigan hamma amal nomini yiğib, kataloglar bilan solişturadi: `TestHistoryActions_Translated`.
- [x] O23. Bitta PostgreSQL bazada ikki server: birinçisi almaşuv xabarini qabul qilayotganda ikkinçisi uçinçi bazaga xabar bersa,
  u yerga vaqtinça qoralama ketardi. Endi xabarga kiradigan hujjatning `unposted/` yozuvi bölsa (`openUnposted`, `api/unposted.go`)
  xabar berilmaydi: 409 `exchange_busy`, yuborilgan raqam surilmaydi, keyingi sinxronlaş qayta uriniladi. Hujjat ötadimi, şunda
  maʼlum böladi, uçinçi baza ortiqça taşqi xabar yubormaydi. Qabul qilayotgan server öçib qolsa çiqariş 10-15 daqiqa kutadi
  (`sweepUnposted`). Navbatdagi hujjat ötkazilgan bölib ketadi; manba uni bekor qilsa, mazmuni bir xil bölsa ham özgariş
  jurnalga yoziladi (`settleQueued`). Tugun holati qulf ostida qayta öqilib yoziladi (`updateNode`, `api/exchange.go`): uzoq
  çiqariş boşqa server qabul qilgan tasdiqni (`AckedUpto`) orqaga qaytarmaydi. Qabul raqami (`ReceivedUpto`) hujjatlar bilan bitta
  tranzaksiyada tekşiriladi va yoziladi (`changeNode`): ikki server bir vaqtda qabul qilgan eski xabar yangisini almaştirmaydi.
  Band hujjat `/sync` ning qolgan qismini töxtatmaydi: javob 200, `busy` da sabab va hujjat, ötmagan hujjatlar (`post_errors`) ham
  körinadi. Navbat har hujjatda bazadan öqiladi (`queueReader`, `api/repost.go`): xabar tuzilayotganda navbatdan çiqqan hujjat
  ötkazilgan bölib ketmaydi. Testlar: `TestExchange_TwoServers*`, `TestUI_ExchangeSyncBusy`.
- [x] O24. (2027-01-02) SQLite: vaqt maydonidagi mikrosekunddan kiçik özgariş eski kelişuv bilan ötardi (8-topilma). Hujjat va maʼlumotnoma
  maydonidagi vaqt endi mikrosekundgaça yoziladi (`coerceFields`, `api/coerce.go`). Registr kaliti yaxlitlanmaydi: `docs/qarorlar_tarixi.md`,
  "Vaqt aniqligi: O24". Testlar: `TestSQLite_TimePrecision`, `TestScriptTimeSameKey`.
- [x] O25. Töxtagan navbatdagi, şu bazada kelişuvi yöq hujjat (almaşuvdan kelgan) qölda `/post` da 409 `approval_required` olardi,
  «Davom etiş» esa uni ötkazardi. Endi qölda ötkazişda ham navbat qoidasi işlaydi (`approvalGatePost`, `api/approval_print.go`):
  ötkazilgan mazmuni özgarmagan bölsa kelişuv soralmaydi; özgartirilgan, boşqa kunga ötkazilayotgan yoki navbatdan ataylab
  çiqarilgan hujjatga soraladi. 0.61 dan qolgan navbat ötkazilgan mazmunni bilmaydi: qölda ötkazişga şu bazadagi kelişuv şart. Testlar: `TestExchangeInterrupted_ApprovalPostedByHand`, `TestApproval_OldQueue`.
- [x] O26. Ötkazilgan hujjat tahrirlanayotganda sörov tilidagi `UPDATE` yoki ikkinçi server yozgan maydon jimgina tahrirga
  qöşilib ötmaydi: tahrir aniq versiyaga yoziladi va ötkaziladi (`repostEdited`), `UPDATE` esa `DELETE` kabi qulflarni oladi
  (`api/query_dml.go`). Test: `TestEdit_ChangedMeanwhile`. **0.62.0 da çiqdi** (11-topilma).
- [ ] O27. Jurnalning çuqur sahifalari hamma oldingi yozuvni qayta yuklaydi: k-sahifa uçun har hujjat turidan `(k+1)*hajm+1` ta
  qator olinib, brauzerda birlaştiriladi (`api/ui/app.js`, `journalView`). Ikki turda 25 000 tadan hujjat, `period: all`, sahifada
  50 ta: 1-sahifa 21 KB, 500- va 1000-sahifa 50 000 qator, 10,35 MB. Sahifa oxirgi körsatilgan hujjatning sanasi va ID'sidan
  davom etsin (cursor) (Codex 7-qism, 4-topilma, 2026-12-28).
- [x] O28. Ötkazilgan hujjat tahriri bitta tranzaksiyada (`api/doc_edit.go`, `storage.TxEngine`): eski harakatlarni oliş, yangi
  mazmunni yoziş va ötkaziş birga. Röyxat, qoldiq va hisobotlar oraliq holatni körmaydi, rad etilgan yoki uzilgan tahrir eski
  harakat va tannarxga tegmaydi. Test: `api/edit_*_test.go`. **0.63.0 da çiqdi.** Almaşuv hali uç tranzaksiya: keyingi
  bosqiç.
- [x] O29. Almaşuv xabari ötkazilgan hujjatni qoralama qilib yubormaydi (bitta serverda): hujjat navbati kelganda
  `s.docs.read` orqali qayta öqiladi (`exchangeCurrent`, `api/exchange.go`). Xato töliq xabarda ham, oddiyida ham bor edi.
  Test: `TestExchange_EditDuringExport`. **0.62.0 da çiqdi**. Ikki server holati - O23.
- [ ] O30. «Sanagaça» qayta ötkazişda (`to`, `api/repost.go`) skriptdagi `query.run` keyingi davr hujjatlarining harakatlarini
  ham köradi, agar öqilgan registr ketma-ketlikka kirmasa: bunday registr tekşirilmaydi va amal rad etilmaydi. Misol:
  5-yanvardagi hujjat 20-yanvardagi qoldiqni köradi, «sig'maydi» deb rad etiladi, `late` röyxatiga tuşadi va 6-yanvardagi
  hujjatdan keyin ötadi. Hozirça yöli: `to` siz qayta ötkaziş. O19 bilan bog'liq (kiçik modelda takrorlangan, 2026-12-28).
- [x] O31. Tahrir, bekor qiliş yoki öçirişga belgilaş kirimni olib qöyib, oldingi sanalarda minus paydo qilsa, amal ötadi va
  javobda `past_negative` ogohlantirişi qaytadi. Misol: 1-yanvar kirim 10, 5-yanvar sotuv 10; kirim 10-yanvarga surilsa,
  5-yanvardagi qoldiq -10. `storage.PastShortages` amal qoldiqni kamaytirgan oraliqlarni topadi (`balanceDrops`),
  `Tx.FirstNegative` şu oraliqdagi birinçi minusni öqiydi. Yangi orqa sanali çiqim avvalgidek faqat öz sanasida
  tekşiriladi. Testlar: `api/pastshortage_range_test.go`, `api/pastshortage_random_test.go`, `TestUI_PastNegative`.
  **0.63.2 da çiqdi**.
- [ ] O32. PostgreSQL: bitta skriptdagi ikki `query.run` orasida boşqa hujjat ötsa, ular turli holatni körişi mumkin (READ COMMITTED:
  har sörov öz lahzasini öqiydi). Qulf ostida qayta tekşiriladigani - `balances` va `ledgers` öqişlari, `query.run` natijasi
  esa tekşirilmaydi. SQLite'da yozuvçi bitta, tahrirda bunday bölmaydi. Yeçim variantlari: skript sörovlari bitta snapshot'da
  yoki natija qulfdan keyin qayta öqib solişturiladi (2026-12-28).
- [x] O33. Mapping natijasini yoziş (`mappingJob`, `api/mappings_materialize.go`) manba hisoblarini ham qulflaydi, manba va
  nişonni qulf ostida qayta öqiydi; yangi hisob çiqsa, hamma kalit bilan boşidan boşlanadi. Unpost hosil bölgan qatorlarni
  (`derivedRows`, `document/document.go`) qulf ostida qayta öqiydi: avval mapping öqiş va qulf orasida yozib ulgursa, qator
  egasiz qolardi - bu SQLite'da ham bor edi (Codex 10-qism, 4-topilma). Testlar: `api/mappings_materialize_race_test.go`.
  **0.63.2 da çiqdi**.
- [x] O34. PostgreSQL: tarmoq jim qolsa (ulaniş oçiq, javob kelmaydi) tahrir muddati qulfni ham, puldagi ulanişni ham boşatadi.
  Drayver kontekst bekor bölgandan keyin ham javobni öqişda qolardi (`lib/pq` 1.10.9, `watchCancel`): `postgres.OpenDB` uni
  örab, 2 soniyadan keyin soketni yopadi (`storage/postgres/silent.go`). Baza tomonida tahrir tranzaksiyasiga 20 soniya
  (`storage.TxBounder`), har ulanişga 1 daqiqa qöyiladi (Codex 10-qism, 2-topilma). Testlar: `TestEdit_NetworkSilent`,
  `TestSilentNetwork*`. **0.63.2 da çiqdi**.
- [x] O35. Davr yopuvçi (`closes_period`) hujjat tahrirda sozlamalar qulfini boşida, yolg'iz olardi va tranzaksiya oxirigaça
  uşlab turardi (AGENTS 86 ga zid): hamma ötkaziş kutardi, öşa maʼlumot registri kalitini yozgani esa 503 `busy` olardi.
  Endi `storage.TxEngine` qöriqlanadigan sozlamalar yozuvini xotirada uşlaydi, qulf, solişturiş va yozuv Commit oldidan
  (0.63.4 da çiqdi).
- [x] O36. `ledger_balances.<L>.list` natijasi qulf ostida aynan şu sörov bilan qayta öqilib, qatorma-qator solişturiladi
  (`ledgerReads.changed`, `posting/ledgerbalances.go`). Avval hisobning jami debeti va krediti solişturilardi: skript
  öqigandan keyin boşqa hujjat tahrirlanib, subkontosi yoki sanasi almaşsa, jami özgarmasdi va provodka eski qoldiq böyiça
  yozilardi. `as_of` dan keyingi provodka endi behuda urinişga sabab bölmaydi. `ListLedgerTurnover` `storage.Tx` ga ötdi.
  Testlar: `TestLedgerList_*`. **0.63.2 da çiqdi**.
- [x] O37. PostgreSQL: skript `balances.<R>.get/list` ga `urn:uuid:...`, `(...)` yoki `"..."` körinişidagi qiymat bersa, ötkaziş va
  tahrir rad etilmaydi: bunday kalit yöq, natija böş. Ikki sabab bor edi. (1) `uuid.Parse` bu yozuvlarni UUID deb oladi,
  baza esa rad etadi: öqiş SAVEPOINT'siz ketib, tranzaksiya buzilardi. Endi tekşiruv - `storage.IsUUID`. (2) Qöştirnoqli
  qiymat baza xabaridan notöğri ajratib olinardi (`pgUUIDRe`, `storage/postgres/errors.go`). Rejada faqat tahrir yozilgan edi,
  oddiy ötkaziş ham töxtardi. Testlar: `api/uuid_forms_test.go`, `TestIntegration_IsUUID_AcceptedByDatabase` (0.63.4 da çiqdi).
- [x] O38. Bir xil sana-vaqtda ortiqça ketma-ketlik belgisi qöyilmaydi: `hasLater` (`document/sequence.go`) boşqa hujjatning ham
  örnini (`ownSeq` - hamma registrlaridagi birinçi harakat raqami) solişturadi, qayta ötkaziş navbati (`collectRows`) kabi.
  Avval şu guruhdagi harakatning öz raqami solişturilardi: bir paytda ötgan ikki hujjatning raqamlari aralaşsa, navbatda
  oldin turgani "keyingi" bölib çiqardi. Hujjat turi harakatning `recorder_type` idan topiladi (`RegisterDef.Recorder`).
  Sxemada yöq tur avvalgidek "keyingi" deb olinadi. 0.63.0 da paydo bölgan. Testlar: `api/sequence_place_test.go` (0.63.4 da
  çiqdi).
- [x] O39. Hisob-kitob registrini qayta hisoblaş (`api/calcrecalc.go`) tuzatişlarni registrning qulfi ostida qayta öqib yozadi
  (`document.RecalcLock`). Avval yozuvlar tranzaksiyadan oldin öqilardi va qulf yöq edi: ikki qayta hisoblaş bir vaqtga
  tuşsa, tuzatiş ikki marta yozilardi, oraga asl hujjatning bekor qilinişi yoki tahriri kirsa, tuzatiş egasiz qolardi
  (SQLite'da ham). Bekor qiliş va tahrir şu qulfni oladi, ötkaziş olmaydi: yangi yozuvni keyingi qayta hisoblaş hisobga
  oladi. Testlar: `api/calcrecalc_race_test.go`. **0.63.2 da çiqdi**.
- [x] O40. Hisob-kitob registrini qayta hisoblaş taqiqlaş sanasini tekşiradi: tuzatişning `registration_period` kuni yopilgan bölsa
  `period_locked` (`storage.CheckRegistrationLock`; Commit oldidan, sozlamalar qulfi ostida). Bekor qiliş va tahrir ham yopilgan
  davrdagi tuzatişni öçirmaydi. Yopilgan davrda qatori bor yetim tuzatiş joyida qoladi (`orphans_locked`) va qayta
  hisoblaşni töxtatmaydi. «Qayta hisoblaş» tugmasining xatosi ekranga çiqmasdi - tuzatildi. Testlar:
  `api/calcrecalc_lock_test.go`, `TestUI_RecalcLockedPeriod` (0.63.4 da çiqdi).
- [x] O41. Minglar vergul yoki nuqta bilan ajratilganda (inglizça interfeys, `ui.number_group`) butun summa va miqdor saqlaşda 1000
  marta kamaymaydi: forma 50000 ni `50,000` qilib körsatib, `normNum` (`api/ui/app.js`) uni `50.000` deb öqirdi. Endi
  ajratgiçdan keyin aynan uç raqam bölsa, u minglar deb öqiladi. Xom qiymat (server, hisob) maydonga `setNumInput` orqali
  yoziladi va `normNum` dan ötmaydi: aks holda nuqta ajratgiçli formatda 1.234 kg 1234 bölardi. 0.19.0 dan beri bor edi
  (O31 ning UI testi paytida topildi, 2026-12-29). Test: `TestUI_NumberFormats`. **0.63.2 da çiqdi**.
- [x] O42. Jadvalga qöyilgan (Ctrl+V) va CSV'dagi `50,000` 50 deb öqilmaydi. Avval yolg'iz vergul doim kasr belgisi edi, inglizça
  Excel esa minglarni vergul bilan ajratadi. Endi ajratgiçning vazifasi jadvaldagi hamma sondan aniqlanadi (`numberStyleOf`,
  `api/import_numbers.go`), bilinmasa 400 `ambiguous_number` va interfeysda bitta savol (`postRows`, `askNumber`). `1.234,50` va
  `1,234,567` ham töğri öqiladi. Javob faqat tekşirilgan qatorlarniki: import oynasida ustun mosligi özgarsa qaytadan
  söraladi. Butun son maydonida `+50,000` rad etiladi (Codex topdi, ikkalasi ham relizga çiqmagan edi). Testlar:
  `TestImport_NumberFormats`, `TestUI_PasteAmbiguousNumber`, `TestUI_ImportAmbiguousNumber`,
  `TestUI_ImportRemappedColumnAsksAgain` (0.63.4 da çiqdi).
- [x] O43. Ötkaziş skripti `calculations.<R>.add({registration_period: ...})` bilan yopilgan davrni bersa, ötkaziş, bekor qiliş va tahrir
  `period_locked` bilan rad etiladi. Avval faqat hujjat sanasi tekşirilardi. Davr yopuvçi hujjatning yozuvi avvalgi
  taqiqlaş sanasi böyiça tekşiriladi: ötkazişda sana surilmasdan oldin, bekor qilişda qaytarilgandan keyin. Xatoda yozuv
  sanasi bor (`info.entry_date`), interfeys uni körsatadi. Boşqa registrlarda skript sanani bera olmaydi (`period` - doim
  hujjat sanasi). O40 paytida topildi (2026-12-29). Testlar: `api/calcregister_lock_test.go` (0.63.4 da çiqdi).
- [x] O44. Konfigurator daraxtida olti tur yöq edi: `dataset`, `chart` (BI diagrammasi), `exchange_plan`, `scheduled_job`,
  `update_handler`, `document_extension`; obyektni faqat Ctrl+P bilan fayl nomi böyiça topiş mumkin edi. Endi guruhlari bor,
  xossalari va fayli oçiladi, nusxa, nom va öçiriş işlaydi. Holati bazada nom böyiça saqlanadigan obyektning (reglament işi,
  yangilaş işlovi, almaşuv rejasi, nusxali dataset) holati bölsa nomi özgartirilmaydi. Yangi tur yana tuşib qolmasligini
  `TestConfiguratorTree_CoversLoaderKinds` tekşiradi. Testlar: `api/configurator_kinds_test.go`, `TestUI_ConfiguratorTreeKinds` (0.63.4 da çiqdi).
- [x] O45. Davr yopuvçi hujjat skripti oy jamini `query.run` bilan öqigandan keyin öşa oyga boşqa hujjat ötsa (bekor qilinsa,
  tahrirlansa), oy eski jam bilan yopilardi. SQLite'da ham bor edi: skript tranzaksiyadan oldin işlaydi. Endi birinçi sörovdan
  oldin davrdagi ötkazilgan hujjatlar izi (id va versiya juftlari) olinadi va Commit oldidan sozlamalar qulfi ostida
  solişturiladi, farq bölsa hammasi boşidan (`posting/closecheck.go`, `storage.PostedStamper`). Skript, ketma-ketlik va
  qayta tekşiruv yopiladigan kunning oxirigaça oladi (`storage.ClosedThrough`). Çegarasi: hujjatsiz yoziladigan maʼlumot
  (maʼlumotnoma, qölda yozilgan maʼlumot registri) tekşirilmaydi - O49. Testlar: `TestClosing_*` (0.63.5 da çiqdi).
- [x] O46. Davr yopuvçi hujjatni bekor qiliş administrator şu orada qöygan taqiqlaş sanasini bosib ketmaydi: davr qayta
  oçilişi sozlamalar qulfi ostida yangidan hal qilinadi (`lastClosing`, `document/document.go`). Testlar:
  `TestUnpostClosing_LockDateMovedMeanwhile`, `TestUnpost_ClosingLockDateMeanwhile` (0.63.5 da çiqdi).
- [x] O48. Bir kunni ikki hujjat yopgan bölsa, birinçisini bekor qiliş davrni oçib yuborardi: hujjat 28.02 ni yopdi, administrator
  sanani oldinga surdi, ikkinçi hujjat yana 28.02 ni yopdi. Endi kunni yopgan hujjatlar röyxati tartib bilan saqlanadi
  (`period_close:day:<kun>`, `storage/periodclose.go`), sanani faqat oxirgisi qaytaradi. Röyxatsiz eski yozuvda kunni
  ikki ötkazilgan hujjat yopgan bölsa, ikkalasi ham rad etiladi. Testlar: `TestUnpost_DayClosedTwice`,
  `TestUnpost_ClosingRandom`, `TestUnpost_ClosedByOldVersion`, `TestUnpost_ClosedTwiceByOldVersion` (0.63.5 da çiqdi).
- [x] O50. `Idempotency-Key` bilan saqlangan javob takrorda hozirgi huquqdan ötadi (`idemVisible`, `api/idempotency.go`): yaşirilgan
  maydonlar olinadi, hisobga yopilgan yoki butunlay öçirilgan yozuvga 409 `idempotency_gone`. Ilgari hisob 24 soat içida eski
  töliq javobini qayta olardi (Codex 12-qism, 2026-12-30). Test: `TestIdempotency_CurrentRights`.
- [ ] O51. Past. Yangilanişdan oldin login böyiça yozilgan kalit bilan takror kelgan sörov yangi hisoblanadi va ikkinçi marta
  bajarilişi mumkin (O16 çegarasi, 24 soat). Yeçim varianti: saqlangan javob örniga 409 (`api/idempotency.go`).
- [x] O59 (2027-01-02). Past. `Idempotency-Key` xeşiga manzilning `?` dan keyingi qismi ham kiradi (`idemBegin`, `api/idempotency.go`): bitta kalit bilan
  avval `?x=1`, keyin `?x=2` kelsa, 422 qaytadi. Parametrsiz sörovning xeşi özgarmadi. Test: `TestSQLite_IdempotencyHTTPService`.
- [ ] O52. Past. Tiklaş yozuvi buzilgan hujjat qoralama qoladi va şunday boşqa bazaga ketadi, qayta ötkaziş navbatiga tuşmaydi:
  faqat dastur jurnalida xato bor (`openUnposted`, `api/unposted.go`). Yeçim varianti: işga tuşişda (`interrupted`) kalitdagi
  hujjatni sababi bilan navbatga qöyiş.
- [ ] O53. Past. Almaşuv xabari har qoralama uçun navbatni bazadan qayta öqiydi (`queueReader`, `api/repost.go`). Navbatda 5000
  hujjat bölsa (1 MB) bu SQLite'da 3,5 s, PostgreSQL'da 17 s (ölçandi, 2026-12-30). Yeçim varianti: navbatning hamma yozuvçisi
  bitta tranzaksiyada navbat raqamini oşiradi, öqiydigan avval raqamni solişturadi.
  Vaqt navbat hajmining kvadratiga mos ösadi: 20 000 hujjatda PostgreSQL'da 4-5 daqiqa çiqadi (hisob, ölçanmagan), `/sync` çegarasi
  esa 5 daqiqa. `queueReader` yangilanişiga alohida test ham kerak: navbat bir marta öqiladigan qilib buzilganda testlar ötdi.
- [ ] O54. Past. Bitta bazada ikki server: biri yangi hujjatni yozib, hali ötkazmagan paytda ikkinçisi uning yangi mazmunini qabul
  qilsa va davr yopiq bölsa, hujjat navbatga tuşadi va uçinçi bazaga ötkazilgan bölib ketadi (`visible`, `api/exchange.go`; sinovda
  tasdiqlandi, ikkala bazada). Yeçim varianti: `Accepted` yozuvida hujjat şu bazada oldin ötkazilganini saqlaş.
- [ ] O55. Past. «Дт/Кт» oynasi va formadagi belgilar (`loadMovements`, `api/ui/app.js`; Codex, 2026-12-30): (a) har registr alohida
  söraladi, öqiş payti hujjat qayta ötkazilsa varaqlar turli holatni körsatişi mumkin; (b) boşqa rejaga köçirilgan provodka
  (`materialize`) manba hujjat harakatlarida yöq; (c) minglab qator birdan çiziladi. Yeçim varianti: hujjat harakatlarini bitta
  öqiş tranzaksiyasida beradigan manzil, qatorlar bölib yuklanadi.
- [x] O56. Maʼlumotnoma yoki hisoblar rejasini öqiş huquqi yöq odam. (a) tasdiqlandi: hisob va hujjat tanlovida ixtiyoriy qiymat
  saqlaşda NULL bölardi (jadval qatorida ham; tarmoq xatosida administratorda ham). Endi `selectValue` röyxatda yöq qiymatni
  saqlaydi, `refDenied` maydoni faqat öqiladi. (b) jurnal `where:` şartini server qöllaydi (`journalWhere`, `api/documents.go`),
  aylanma hisob örnida qisqa ID bilan oçiladi. (c) `/metadata` da `feature_hidden` (`hiddenRefsJSON`, `api/features.go`).
  Testlar: `internal/uitest/refdenied_test.go`, `api/ref_denied_test.go` (2026-12-31).
- [x] O57 (2027-01-02). Past. Buyruqlar paneli: `titles.attachments` fayllar bölimining sarlavhasini almaştiradi, bölim joyida qoladi
  (`attachmentsSection`, `applyCmdPanel`, `api/ui/app.js`). Test: `TestUI_AttachmentsTitle`. Dizayner saqlaganda körmagan kalitini öçirmaydi (`cpOrder`,
  avvalroq tuzatilgan). Maʼlumotnomada `post_close` va `moves` kalitlari taʼsirsiz qabul qilinadi: sxema tili toraymaydi, şunday qoladi.
- [x] O58. Tiklaş biror hujjatda töxtasa, u navbatda qoralama bölib turar, şu oyni esa yopiş mumkin edi: oy usiz hisoblanar, keyin
  hujjatni ötkazişga yopiq davr töskinlik qilardi. Endi `closes_period` hujjati navbatda yoki `unposted/` yozuvida şu davrning
  ötkazilmagan hujjati bölsa 409 `unposted_in_period` bilan rad etiladi (`checkUnposted`, `posting/closecheck.go`;
  `storage.AwaitingPost`): skriptdan oldin va Commit oldidan, sozlamalar qulfi ostida. Testlar: `api/close_unposted_test.go`,
  `TestUI_MonthEndUnposted` (2026-12-31).
- [x] O47. Import oynasi (`importDialog`, `api/ui/app.js`; Codex, 2026-12-29): yangi fayl öqilayotganda avvalgisining jadvali va
  «Yuklaş» tugmasi olinadi, faqat oxirgi tanlangan faylning javobi qabul qilinadi; tekşiruv va yuklaş paytida fayl, sarlavha va
  ustunlar yopiq turadi; ustun yoki sarlavha özgarsa eski natija va `50,000` haqidagi javob öçadi; yopilgan oyna savol bermaydi. Butun son maydonida `+5.0`
  qabul qilinadi, `+50,000` esa avvalgidek rad etiladi. Testlar: `TestUI_ImportFileWhileReading`, `TestUI_ImportCheckedSettings`,
  `TestUI_ImportSameColumnsAskAgain`, `TestImport_NumberFormats`. Bir xil sarlavhali ustunlar raqami bilan körsatiladi:
  `TestUI_ImportSameHeaders`.
- [x] O49. Oy yopilayotganda hujjatsiz yozilgan maʼlumot payqalmasdi (O45 çegarasi): yopuvçi skript `query.run` bilan öqib bölgandan
  keyin davriy maʼlumot registriga qölda yozilsa yoki mapping natijasi yozilsa, oy eski jam bilan yopilardi. Endi izga davriy
  registr qatorlari (sana va ölçovlar) va mapping yozgan provodkalar ham kiradi (`posting/closecheck.go`, `PostedStamp` da kalit
  ustunlari). Registrga qölda yoziş va import (`insertDated`, `api/inforegisters.go`) bitta tranzaksiyada, taqiqlaş sanasi sozlamalar
  qulfi ostida qayta tekşiriladi: avval yopilgan oyga ham ötib ketardi. Sanasiz maʼlumot (maʼlumotnoma, davrsiz registr,
  konstanta) ataylab kuzatilmaydi. Testlar: `api/close_undocumented_test.go` (2026-12-31).
- [x] O21. Jurnal hujjat röyxati kabi (Ibrohim, 2026-12-28): qatorda öng tugma va "⋯" menyusi, `period: all` - oçilganda hamma
      hujjat. Test: `TestUI_JournalRowMenu`. **0.62.0 da çiqdi**
- [x] O22. Hujjat formasi bloklari orasi (Ibrohim, 2026-12-28): standart 16 px örniga 6 px; `ui.form_gap` (butun dastur) va
      `form.gap` (bitta forma) bilan özgaradi, ikkalasi Konfiguratorda ham. Test: `TestUI_DocumentFormGaps`. **0.62.0 da çiqdi**
- [x] O1. `created_at` brauzer vaqt zonasida körsatiladi: `localTime()` (`api/ui/app.js`); hujjat sanasi - devor soati (`wall()`).
- [x] O2. Tanlov maydoni serverda qidiradi: `refSearch` -> `GET /catalogs/{nom}?q=&limit=`, "Выбрать из списка" oynasi ham.
- [x] O3. Taqiqlaş sanasi bor (0.5.0): `#/lockdate`, `irmoq_settings`.
- [x] O4. Registr tuzilişi özgarsa: yangi ustun va jadval avtomatik qöşiladi; DROP va RETYPE - `allow_destructive` bilan
  (SQLite'da jadval qayta quriladi); maʼlumotni özgartiriş - `app.yaml` `migrations:` (P9, 1C "обработчики обновления").
- [ ] O5. Qolgan bitta qism: "asosida kiritiş" bilan toʻldirilgan formada `on_change` avtomatik işlamaydi (1C'da ham
  ПриИзменении çaqirilmaydi - toʻldiriş skripti özi hisoblaydi). Qaror kerak: şunday qoldiriş yoki UI'da yuborişdan keyin
  bir marta işga tuşiriş. Qolgan qismlari yopilgan: `optional` barça turlarda (bo'ş - NULL), `default_constant`
  maʼlumotnoma formasida, tabel qismi nomi global'ni bekitsa yuklaşda xato, ПВР formulasi va mapping skriptida `import()`.
- [x] O6. Jurnal sahifalanadi (`PAGE_SIZE`, har turdan k+1 sahifa); diagramma yorlig'i ru/uz formatida.
- [x] O7. `transfer` (SQLite -> PostgreSQL) `irmoq_settings` va konfiguratsiya qatlamini ham köçiradi.
- [x] O8. Hisobotda ish vaqtida guruhlaş: `_group`, `_totals`, `_pivot` (hisobot "Настройки").
- [x] O9. `format("%.1001f", decimal("1.5"))` `2` berardi: 1000 dan katta aniqlik 0 deb olinardi (`businesslogic/safeops.go`).
  Endi aniq xato, kenglikda ham: çegara juda uzun matndan saqlaydi, şuning uçun kötarilmadi (Codex 4-qism, 2026-12-30).
- [x] O10. Sörov tili: `SUBSTRING('abc', &S, 0)` da S eng kiçik int64 bölsa PostgreSQL sig'im xatosi berardi, SQLite - böş matn.
  Endi ikkalasida böş matn: `uzunlik < 1` birinçi tekşiriladi (`storage/sqlgen/gen.go`, `substringArgs`) (Codex 4-qism, 2026-12-30).
- [x] O11. YAML `<<: {length: 5.5}` bilan qöşilgan kasr son jim 5 ga aylanardi: `checkIntValues` (`metadata/yamlmsg.go`) `<<` ni
  körmasdi. Endi oddiy yozuvdagidek xato (Codex 4-qism, 2026-12-30).
- [x] O12. Skriptda `immutable(5) == decimal("5")` - false, `1 / immutable(0)` esa nolga böliş tekşiruvidan ötib ketardi.
  `immutable(...)` ikkala tekşiruv röyxatiga qöşildi (`businesslogic/safeops.go`) (Codex 4-qism, 2026-12-30).
- [x] O60. (2027-01-02, `walk` kalitlarni `eachYAMLPair` bilan aylanadi; özini özi qöşgan langar u yerda dasturni yiqitardi, u ham tuzatildi) Örtaça. Kerakli platforma versiyasi `<<` bilan qöşilgan kalitni hisobga olmaydi (`walk`, `metadata/platformneed.go`; sinovda
  tasdiqlandi, 2026-12-30): `view: input` oçiq yozilsa 0.55.0, `<<: {view: input}` yozilsa 0.31.0 çiqadi, eski platforma ham
  yetarli deb hisoblanadi. Yeçim varianti: `walk` ham kalitlarni `eachYAMLPair` (`metadata/yamlmsg.go`) bilan aylanadi.
- [x] O61. (2027-01-02, qaror: içi ham qiymat böyiça, `sameValue`) Past. Skriptda `[5] == [decimal("5")]` - false, teskari tartibda - true; `{a: 5} == {a: decimal("5")}` ham false (sinovda
  tasdiqlandi, 2026-12-30). Röyxat va lug'at içidagi qiymatlarni Tengo özi solişturadi, `eitherSide` (`businesslogic/safeops.go`)
  faqat yuqori qiymatga taʼsir qiladi. Qaror kerak: içini ham qiymat böyiça solişturiş yoki şunday qoldirib, hujjatda yoziş.
- [x] O149. (2027-01-02, `businesslogic/selfref.go`) Örtaça. Skriptda özini öz içiga olgan qiymat (`a := {}; a.x = a`) bilan `string(a)`, `format("%v", a)`, `copy(a)`, json.encode yoki
  `index_by` çaqirilsa, stek töladi va butun dastur yopiladi: Go buni ushlay olmaydi, serverda hamma foydalanuvçi uziladi (sinovda
  tasdiqlandi, 2027-01-02). `==` da tuzatilgan (O61). Yeçim varianti: şu funksiyalardan oldin aylana bor-yöqligini tekşiriş va qatorli xato.
  Yopilmagan ikki joy: `s + a` (çap tomon matn ekani yozuvdan körinmasa) va `m[a]` - sababi qarorlar tarixida.
- [x] O158. Past. Skript xatosidagi ustun raqami asl matnga qaytariladi. `rewriteSafe` qöşgan `import(...)` himoya matnlari
  böyiça xatodagi ustun tuzatiladi (safeIns röyxati, unsafeCol, fixSafeColumns). Modul içida ham işlaydi.
- [x] O62. Past. `format("%.*f", -1, decimal("1.5"))` manfiy aniqlikda aniq xato beradi (O9 dagidek).
- [ ] O63. Past, faqat test. `TestEdit_CommitReplyLost` (`api/edit_commit_test.go`) kompyuter band paytda baʼzan yiqiladi: 200 örniga 500
  `commit: unknown`. Testdagi muhlat 1 soniya, holatni söraydigan yangi ulaniş 1,2 soniya keçiksa xato qaytariladi (2026-12-30).
  Işlab çiqarişda muhlat 5 soniya (`commitStatusWait`), kod özgarmaydi. Yeçim varianti: javobi aniq holatlarda (200, 503) testda
  ham 5 soniya, `took` çegarasi şunga qarab.
- [x] O64. Skriptda xato yozilgan maydon (`header.notee`, `r.qtyy`) jim `undefined` berardi, sörov matnidagi yöq ustun esa faqat
  bajarilganda körinardi. Endi `irmoq check` va Konfigurator ogohlantiradi (`businesslogic/fieldcheck.go`, `internal/schemacheck/fields.go`).
- [x] O65. Örtaça. O64 davomi: `query.run` natijasi ustunlari, `request` (HTTP servis), `response` (post_external.finish),
  `entry` (chart_of_accounts_mapping, manba registrning resurslari bilan) maydon nomlari tekşiriladi (2027-01-02, `fieldcheck.go`,
  `schemacheck/fields.go`). Haqiqiy bajarilişga mosligini `TestFieldsMatchRunners*` saqlaydi.
  Hali tekşirilmaydi: modul funksiyasi parametrlari, `message` (bot), `input` (formula), `tests/*.tengo`.
- [x] O66. Skript hodisalari kam edi: öçirişga belgilaş va ötkazişni bekor qilişni tekşirib rad etib bölmasdi, yangi forma faqat maydon
  özgarganda tölardi. Qöşildi: `before_delete`, `before_unpost`, `on_open` (`api/hooks.go`, `document.WithBefore`, `api/events_test.go`).
- [x] O67. Debugger (B53) faqat ötkaziş va işlovning asosiy matnida işlardi: modul funksiyasiga kirmasdi, formadagi va yozişdan oldingi
  skript qolib ketardi. Endi hujjat va maʼlumotnomaning barça hodisalari, modullar, kengaytmalar, çaqiruvlar steki, funksiyaga kirmay
  va undan çiqiş qadamlari (`businesslogic/debuginstr.go`, `api/debugtarget.go`, `api/debugtarget_test.go`).
- [ ] O68. Past. O67 da qolgani: `based_on` töldirişi, bosma şakl, HTTP servis (`/hs/*`) va reglament vazifa skripti; haqiqiy
  foydalanuvçi sörovini uşlab debugger'da oçiş (1C'dagi kabi) - hozir faqat Konfigurator işga tuşirgan quruq bajariş. Ötkazilgan
  hujjat debugger'da qayta bajarilsa, `balances` da öz harakatlari ham bor: haqiqiy qayta ötkazişda ular ayiriladi.

O64, O66 va O67 ning Codex tekşiruvidan (2026-12-31) qolganlari. "Öqişda" - kodda körilgan, hali sinab körilmagan:
- [x] O69. (2027-01-01, commit 692f490, 0.68.0: oyna eski nomni `was` kalitida yuboradi; sinovi `api/configurator_rev_test.go`) Yuqori. Konfiguratorda maydon nomi özgartirilsa, uning YAML tuguni yangidan yaratiladi (`handleConfiguratorFieldsPut`,
  `api/configurator_fields.go`: moslik yangi nom böyiça): `id`, sinonimlar, `optional` va boşqa xossalar tuşib qoladi. `id` yöqolsa baza
  ustun nomini özgartirmay yangi böş ustun qöşadi, eski maʼlumot eskisida qoladi. Yeçim varianti: oyna eski nomni ham yuboradi.
- [ ] O70. Örtaça. Konfigurator, öqişda: (tuzatildi, 2026-12-31: maydon turi almaştirilganda eski turning xossalari ham ketardi); bitta obyektning ikki xossalar oynasi bir-birining skriptini öçiradi (oyna vkladkadagi hamma kalitni yuboradi); YAML
  muharririda `on_open: |` kabi blok içida yordam skriptniki emas; til maʼlumotnomasida yangi hodisalar inglizça va lotinça yöq.
- [x] O71 (2027-01-01). Örtaça. Skript matni yaşirilgan maydonni körsatib qöyişi mumkin: `before_delete`, `before_unpost` dagi `reject` va
  `user_message`, `on_open` dagi `query.run` natijasi maydon taqiqidan ötmaydi (`before_write` da ham şunday). Variantlar: şunday
  qoldirib hujjatda yoziş yoki skriptga yaşirin maydonni bermaslik (unda tekşiruvlar buziladi).
  **Loyiha qarori (2027-01-01):** O119 bilan bir xil - skript özgarişsiz, `irmoq check` ogohlantiradi. Çegara: `query.run` natijasi (jumladan `on_open` da)
  aytilmaydi.
- [ ] O72. Örtaça. Hodisalar (O66), öqişda: ikkita oxirgi omborni bitta `DELETE` yoki ikki parallel belgi öçiradi, çunki skript tranzaksiyadan
  oldin sanaydi; hujjat boşqa hududga ötayotganda skript eski sarlavha va yangi qatorlarni körişi mumkin; skript konteksti sörov
  uzilganini bilmaydi (öz muhlatigaça işlaydi); rad etiş davr qulfi xatosidan oldin çiqadi; yarimta qoralamada skript xatosi
  töldirilmagan maydonni aytmaydi (`draftScriptError`); `on_open` tanasi huquqdan oldin öqiladi, almaşuv paytida oraliq holatni köradi.
- [ ] O73. Past. Hujjat formasi: `on_open` nusxa va asosida oçilgan formada ham işlaydi (`is_new`), töldirilganini skript özi tekşiradi;
  javobgaça foydalanuvçi omborni almaştirsa, eski ombor böyiça topilgan qiymat baribir qöyiladi; oxirgi 200 taga kirmagan hujjatga
  havola qöyilmaydi; faqat öqiş huquqi borga qoralama tahrirlanadigan körinadi, xato saqlaşda çiqadi.
- [ ] O74. Örtaça. Debugger, asosan öqişda. Çegaralar: ifodadagi katta `range` va xotira muhlat bilan töxtamaydi, sessiya egasi tekşirilmaydi,
  `http.get` va `http.post` "Töxtatiş" da uzilmaydi, 4 MB dan katta fayl ötmaydi. Aniqlik: böş `for {}` da pauza yöq, `import(/* */ "x")` li
  matn asboblanmaydi, 60 dan köp nom uşlagan funksiya, taxallusli quyruq çaqiruvi, köp qatorli ifodada xato qatori, 2^53 dan katta son
  JSON'da yaxlitlanadi, yangi formaga `default_constant` berilmaydi, `selected`, `preview`, `confirmed` tarmoqlariga kirib bölmaydi. Oyna:
  töxtaş sababi doim "foydalanuvçi", saqlanmagan matn örniga yuklangani bajariladi, skript almaşganda nuqtalar öçadi, orqadagi
  sahifaning Ctrl+S va Ctrl+P si işlaydi, `search_fields: []` da qidiruv 400.
- [ ] O75. Past. Maydon tekşiruvi (O64) körmaydigan aniq xatolar: `query.find` filtri özgaruvçida bölsa, `&Id` örniga `{Idd: ...}`, `doc_movements`
  kalitlari, `q := query` taxallusi, `query.rows`, `query.get` va `account` manba turi. Katta sxemada har filtr kaliti sörovni qayta tayyorlaydi.
- [ ] O76. Past. `m[next()] /= 2` da `next()` ikki marta çaqiriladi (Tengo'ning boşqa `+=` larida ham); funksiya içida `decimal` nomi qayta
  eʼlon qilinsa, `x /= decimal()` nolga böliş tekşiruvidan ötib ketadi (öqişda, `businesslogic/safeops.go`).
- [ ] O77. Örtaça. Öqişda, eski: `post_external.lock` bilan taşqarida tasdiqlangan qoralamani formada belgilab bölmaydi, sörov tilidagi `DELETE`
  esa belgilaydi (`api/query_dml.go`); maʼlumotnoma belgisi javobidagi qator qayta öqiladi va hudud tekşirilmaydi (`api/deletion.go`).
- [ ] O78. Past, faqat test: `TestUI_PosPayWaitsForItem` yuk ostida yiqiladi. «yöq tovar» qidiruvi sekinlaştirilmagan, «topilmadi» xabari
  F2 dan oldin çiqib ulgursa tölov oynasi töğri oçiladi. Öşa qadamdan oldin `p.slowPos("/catalogs/Items", 700)` qöyilsa, test ötadi.
- [x] O79. Muhim. Çala kiritilgan sana (brauzerda `badInput`, qiymati böş) böş maydon deb olinardi: ixtiyoriy sana yöqolar, taqiqlaş sanasi
  olib taşlanar, davr çegarasi tuşib qolardi. `halfDate`, `dateVal` (`api/ui/app.js`), `TestUI_HalfTypedDate` (2026-12-31).
- [x] O80. Örtaça. Dastur yopilganda ketayotgan reglament işi uzilar, tarixda izi qolmasdi, jadval böyiça qayta ötkaziş paytida esa baza
  yopilardi. `Server.Shutdown` (`api/shutdown.go`) işni kutadi, ulgurmasa töxtatadi, natija va sabab tarixda qoladi (2026-12-31).
- [ ] O81. Örtaça, CI. Testlar faqat Linux'da yuradi, Windows uçun faqat yiğiş tekşiriladi (`.github/workflows/ci.yml`), foydalanuvçilar esa
  Windows'da. Yeçim varianti: `windows-latest` da SQLite testlari (PostgreSQL'siz).
- [ ] O82. Past. O79 ning Codex tekşiruvidan qolganlari, çala sanaga bog'liq emas, avvaldan bor: mapping yozişda qöllanmagan (töliq) sana
  eʼtiborsiz qoladi; navbati çegarasiz qayta ötkazişni davom ettirişda töldirilgan «Sanagaça» işlatilmaydi va aytilmaydi; topşiriqni
  bajariş yoki qayta oçiş saqlanmagan tahrirni taşlaydi; `rawValueOf` xususiyatlar guruhi qiymatini skriptga bermaydi. Şu işda
  topilgani: röyxat yuklanayotganda filtr tozalansa, tozalaş eʼtiborsiz qoladi (eski panel öz boşlang'iç qiymati bilan solişturadi).
- [x] O83. Past. Havola maydonida element tanlangaç yoki maydondan çiqilgaç, yöldagi qidiruv javobi keç kelsa, röyxat qayta oçilib keyingi
  maydonni yopardi (`TestUI_CatalogItemCreate` yuk ostida şundan yiqilgan). `refCombo` dagi `close()` endi yöldagi javobni ham bekor
  qiladi (`seq++`, `api/ui/app.js`), `TestUI_RefListLateAnswer` (2026-12-31).
- [x] O92. Örtaça. Fon işi (`background: true` işlov, eksport, qoralamalarni ötkaziş, 1C bilan «hammasini sinxronlaş») dastur yopilganda
  kutilmasdi, natijasi yöqolardi. Endi u reglament işlari bilan bitta röyxatda (`beginBackground`, `api/shutdown.go`): yopilişda kutiladi,
  ulgurmasa töxtatiladi, yangisi boşlanmaydi (2027-01-01).
- [ ] O93. Past (2026-12-31, kompyuter yuklanganda 40 tadan 1-2). Sahifa töliq qayta oçilganda eski jonli oqim (`/api/v1/events`) har doim ham darhol
  uzilmaydi: `pagehide` da `abort()` bor (`app.js`), lekin yuklama ostida brauzer uni keçiktiradi. 6 ta oqim yig'ilsa sahifa sörovlari
  qotadi. Yeçim varianti: server şu brauzer oynasining oldingi oqimini özi yopsin (oyna belgisi `sessionStorage` da).

Iş tartibi (2026-12-31, SI bilan işlaş xarajatini kamaytiriş):
- [x] O94. Tekşiruv bitta buyruqda: `scripts/check.sh quick|full`, faqat xatolar çiqadi, PostgreSQL özi oçiladi.
- [x] O95. Git hook'lar: gofmt, vet, uzun tire, commit xabari (`.githooks`, yoqiş: `bash scripts/check.sh hooks`).
- [x] O96. Reja bandlarini sessiyalar orasida böliş: `scripts/band.sh list|new|take|free`.

Konfigurator va til (2026-12-31):
- [x] O89. Tezlik ölçovi: Debugger oynasida «Ölçaş», qator böyiça marta va vaqt (`businesslogic/profile.go`).
- [x] O90. Skript muharririda tekislaş (Shift+Alt+F) va tayyor namunalar (`businesslogic/format.go`, `snippets.go`).
- [x] O91. Mavjud sörov konstruktorda oçiladi, yöqotişsiz (`query/builder.go`, `api/ui/configurator_query.js`). Qolgani: UNION oçilmaydi.
- [ ] O98. Past (Codex, 2026-12-31). Sörov konstruktori: skriptda parametr öşa nomda qolib turi özgarsa (`title = &P` -> `price = &P`),
  çaqiruvdagi qiymat endi mos kelmasligi aytilmaydi, faqat nomlar solişturiladi (`openCodeQuery`).
- [ ] O99. Past (Codex, 2026-12-31). Tezlik ölçovi: `for` sarlavhasi bir marta sanaladi, şart va `i++` ning keyingi aylanişlardagi vaqti
  tananing oxirgi qatoriga yoziladi (`businesslogic/debuginstr.go`: sarlavhaga töxtaş nuqtasi qöyilmaydi).

Sörovlar tezligi: 1C vaqtinçalik jadvallari örniga (2026-12-31, infostart.ru/1c/articles/2893275 maqolasi böyiça tahlil). 1C'dagi `ПОМЕСТИТЬ`,
`УНИЧТОЖИТЬ` va menejer köçirilmaydi: IRMOQ sörovi faqat öqiydi, oraliq natija uçun `FROM (SELECT ...)` bor. Yetişmaydigani - skriptdagi röyxatni sörovga beriş:
- [x] O100. Röyxat parametri: `i.id IN (&Ids)`, virtual jadval şartida ham (`storage/sqlgen/values.go` `List`, dialektlarda `InParam`). Testlar:
  `query/param_list_test.go`. Savdo `modules/variants.tengo` dagi qölda yoyilgan `params` O102 da almaştiriladi.
- [x] O101. Jadval parametri: `FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS r` (`query/rows.go`, `storage.PlanRows`, `sqlgen.Rows`) va virtual jadval
  şartida içki sörov (`vtCond`, `query/virtual.go`). Testlar: `query/rows_param_test.go`, `api/query_rows_test.go`. Qaror: `docs/qarorlar_tarixi.md`.
- [x] O102. Savdo konfiguratsiyasida tsikl içidagi sörovlar bitta sörovga yiğildi: "Barça tovarlar bilan töldiriş" (`pricing.setup_rows`, `purchase_prices`,
  `register_prices`), kassa sotuvidagi qoldiq (`modules/kassa_app.tengo`), `/hs/Shop/orders`, `variants.tengo` dagi qölda yoyilgan parametrlar. 1000 tovarda:
  PostgreSQL'da 1220 ms edi, 20 ms böldi; SQLite'da 470 ms edi, 19 ms böldi. Test: `api/savdo_batch_test.go`. Qolgani: fiskal çek yiğişda
  (`packages/kassa/modules/kassa.tengo`) har qatorga 5 ta kiçik sörov, formada narx turi almaşganda (`pricing.reprice`, `vat_rows`) har qatorga 3-5 ta.
- [x] O103. 1C'dan ötgan dasturçi adaşadigan joylar: sörov konsoli va konstruktorda eslatma (`query.Hints`, xato emas) - `Balance` va `SliceLast` ning ölçov
  şarti WHERE'da; `SliceLast` da boşqa ustun şarti WHERE'da. `irmoq check` ga qöşilmadi: `WHERE p.price > 0` kabi töğri sörovlar köp, eslatma u yerda
  şovqin bölardi. `docs/query_language.md` ga `Balance(&AsOf)` ning `Остатки(&Период)` dan farqi yozildi.

Obyekt oynasida skriptlar (2026-12-31, OneBase'ning "Modules" vkladkasi bilan solişturildi, kodi `90ba2c0`):
- [x] O104. (2027-01-01) Örtaça. `[Opus 5.6, high]` Obyekt oynasida bitta «Skriptlar» vkladkasi: çapda hamma hodisa va skript joylari röyxati (kodi borlari belgilangan), öngda katta
  muharrir. Hozir ular «Harakatlar», «Asosida kiritiş», «Maketlar» va «Boşqa» vkladkalariga tarqalgan, `form_commands` va `post_external` esa faqat
  YAML matnida tahrirlanadi. YAML tuzilmasi özgarmaydi; saqlanmagan kod vkladka almaşganda yöqolmaydi, hodisalar röyxati serverdagi kontekstlardan olinadi.
- [x] O105. (2027-01-01) Past, O104 dan keyin. `[Opus 5.6, medium]` Obyektning öz moduli (OneBase va 1C'dagi "Модуль менеджера" örni): şu vkladkadan `modules/<obyekt>.tengo`
  oçiladi yoki yaratiladi, qayerdan `import` qilingani körinadi. Yangi mexanizm yöq, `Документы.X.Метод()` uslubidagi çaqiruv olinmaydi.
  Yozilayotganda boşqa obyektga ham yozadigan hodisa (OneBase `ПриЗаписи`) boşlanmaydi: huquq, almaşuv va qulflarga taʼsiri uçun alohida qaror kerak.

Bosma şakllar: OneBase bilan solişturiş (2026-12-31, manba `90ba2c0`). Vizual muharrir bizda bor («Макеты» vkladkasi, `layoutEditor`, `api/ui/configurator.js`),
yetişmaydigani quyida. PDF'dan maket yasaş ataylab olinmadi: işi köp, Excel yöli (O109) köpçilikka yetadi.
- [x] O106. (2027-01-01) Örtaça. Vkladka nomi «Макеты» örniga «Bosma şakllar» (4 tilda), konfiguratsiya daraxtida hamma hujjatlarning bosma şakllari bitta guruhda. Şakl
  bosilganda muharrirning öşa şakli oçiladi: hozir `objChildren` dagi `tab: "text"` sababli YAML matni oçiladi. Şakli yöq hujjatda ham «Qöşiş» körinadi.
- [x] O107. (2027-01-01) Örtaça. Muharrirda «Köriş» tugmasi: tanlangan hujjat bilan HTML va PDF, saqlamasdan. Maydon huquqlari va `row_access` haqiqiy çop etişdagidek.
- [x] O112. (2027-01-01) Past. `[Sonnet 5.6, medium]` Konfigurator kiriş oynasida ikki bosqiçli kod maydoni yöq: kodi yoqilgan administrator avval dasturning öziga
  kirib, Konfiguratorni şu brauzerda oçişi kerak. Dasturdagi kabi ikkinçi qadam qöşiladi (Codex, O107 tekşiruvi).
  Bajarildi: `cfgLogin` (`api/ui/configurator.js`), brauzer savoli (`prompt`) örniga oyna. Test: `TestUI_ConfigLogin`.
- [x] O108. (2027-01-01) Örtaça. `[Opus 5.6, high; Codex tekşiruvi]` Maketda (`metadata/printlayout.go`, `internal/printdoc`): rasm (logotip), kataklarni pastga birlaştiriş, har sahifada takrorlanadigan
  jadval şapkasi, `{sum:rows.amount}` (hozir faqat Excel blankda bor). Brauzer va PDF körinişi bir xil qolsin.
- [x] O109. (2027-01-01) Past, O108 dan keyin. `[Opus 5.6, high]` Excel blankni Konfiguratordan yuklaş (hozir faqat faylni qölda qöyib, YAML'da `template:` yozib ulanadi) va tayyor
  blankdan maket yasaş: matn, birlaştiriş, çegara, ustun kengligi köçadi, köçmagani röyxat bölib körsatiladi. Blank özi ham saqlanadi.
- [x] O113. (2027-01-01) Past. `[Opus 5.6, medium]` `GET /images/{id}` faqat kirgan foydalanuvçini tekşiradi: rasm idʼsini bilgan kişi yozuvga yoki yaşirin rasm maydoniga huquqi bölmasa ham rasmni oladi (Codex, O108 tekşiruvi). Id tasodifiy UUID, şuning uçun taxmin qilib bölmaydi. Yeçim: rasm qaysi yozuv va maydonda turganini topib, öşa huquqni tekşiriş yoki imzolangan qisqa muddatli manzil.
  Bajarildi: birinçi yöl, `api/image_access.go` (`imageAllowed`). Testlar: `TestSQLite_ImageAccess`, `TestIntegration_ImageAccess`.
- [x] O114. (2027-01-01) Past. `[Sonnet 5.6, high]` Maydonlar, rol, hisobot, forma va jurnal dizaynerlari saqlaşda tahrir boşlangan holatni yubormaydi: şu obyekt
  boşqa oynada özgargan bölsa, uning özgarişi öçadi. Fayl matni va obyekt xossalarida bu tuzatilgan (`old`, 409 `stale_state`) - şu qolip bilan.
  Bajarildi: `api/configurator_rev.go` (`rev`), UI'da `designerSend`. Testlar: `TestConfigurator_StaleDesigners`, `TestUI_ConfigDesignersStale`.
- [x] O110. (2027-01-01) Past. `[Opus 5.6, medium]` Maʼlumotnoma uçun bosma şakl (narxnoma, kartoçka): hozir `print_forms:` faqat hujjatda va `document_extension` da. Yangi `kind` yöq,
  maʼlumotnomaning ixtiyoriy bölimi böladi.
- [x] O115 (2027-01-01). Örtaça. `[Opus 5.6, high]` Faqat yozişga (`write`) ruxsat bergan rol öqişdagi yaşirin maydonni oçib yuboradi: `hiddenSet` (`api/mask.go`) uni ham
  «oçiq rol» deb sanaydi. Bir foydalanuvçida ikki rol bölsa (biri öqiydi va maydonni yaşiradi, ikkinçisi faqat yozadi), maydon körinadi. Öqiş va yoziş uçun yaşirin
  maydonlar alohida hisoblanişi kerak (Codex, O113 tekşiruvi).
- [x] O116 (2027-01-01). Past. `[Opus 5.6, medium]` `row_access` SQL va Go'da (`rowScope.matches`, `api/rls.go`) bir xil solişturmaydi: maydon nomi katta harf bilan yozilsa SQL topadi, Go topmaydi;
  maydon böş va foydalanuvçi belgisi aynan `<nil>` matni bölsa Go mos deydi. Bitta umumiy solişturiş va nom tekşiruvi sxema yuklaşda (Codex, O113 tekşiruvi).
  **Tuzatildi:** `rowCond.holds` va `equal` (`api/rls.go`): nom harfga bog'liq emas, böş qiymat mos kelmaydi. Qoida nomi sxema yuklaşda allaqaçon aniq tekşiriladi. Test: `api/rls_match_test.go`.
- [x] O117 (2027-01-01). Örtaça. `[Opus 5.6, high]` Bir neça faylli sxema yozuvi bazadagi qatlam rejimida (`layerFiles`) bitta amal emas: örtada uzilsa bir qismi yozilgan
  qoladi, orqaga qaytariş (`undo`, `api/schemawrite.go`) xato bersa bu aytilmaydi. Papka rejimida bu hol `pending.json` bilan yopilgan. Yordam matnining
  tillari ham bittalab yoziladi (`api/configurator_help.go`). Yeçim: qatlam fayllari bitta tranzaksiyada, qaytariş xatosi javobda (Codex, O114 tekşiruvi).
  **Tuzatildi:** `ChangeConfigLayerFiles` (ikkala baza) bir neça faylni bitta tranzaksiyada yozadi; `schemaFiles.prepare` avvalgi qatorlarni aynan
  tiklaydi, qaytariş xatosi javobga qöşiladi; yordam matni ham şu yöldan. Testlar: `api/schemawrite_layer_test.go` (ikkala bazada), `internal/testutil/configlayer.go`.
- [x] O118 (2027-01-01). Past. `[Opus 5.6, medium]` Baza almaşinuvi (`api/exchange.go`) hujjatlar orasidagi boğlanişni (`irmoq_doc_links`, «asosida kiritilgan») olib ötmaydi:
  qabul qilgan bazada hujjatlar bor, tuzilma daraxti esa böş (Codex, 0.68.0 tekşiruvi).
  **Tuzatildi:** xabarda `based_on` (`exchangeLinks`, `saveLinks`), faqat rejadagi hujjatlar orasida. Test: `api/exchange_links_test.go`.
- [x] O119 (2027-01-01). Örtaça. `[Opus 5.6, high]` Yaşirin maydon (`hidden_fields`) skript va dataset orqali körinişi mumkin: «asosida kiritiş» skripti manbadagi yaşirin
  qiymatni oçiq maydonga köçiradi; `post_question`, `reject` va `user_message` matni uni aytadi; `row_access.datasets` qoidasi bor datasetda yaşirin ustun
  ham öqiladi; `before_write` foydalanuvçi bergan qiymatni yopiq maydonga yozadi. Hozir bu konfiguratsiya muallifining tanlovi deb olinadi. Oldin loyiha
  egasidan: skriptga maskalangan maʼlumot berilsinmi (hisob-kitobli skriptlar buziladi) yoki `irmoq check` ogohlantirsinmi (Codex, O115 tekşiruvi).
  **Loyiha qarori (2027-01-01):** skript avvalgidek işlaydi, `irmoq check` ogohlantiradi. `businesslogic/hiddencheck.go`, `internal/schemacheck/hidden.go`,
  `storage.ColumnSources`. Aytilmaydi: sörov natijasi, modul funksiyasi yoki qayta yozilgan özgaruvçi orqali kelgan qiymat, yopiq maydonga yoziş.
  Test: `internal/schemacheck/hidden_test.go`.
- [x] O132 (2027-01-02). Muhim. `[Opus 5.6, medium]` Hisoblar rejasi tarjimasi (`GET /chart-mappings/{name}/translate`) registr huquqini va `row_access` ni tekşirmaydi: `api/mappings.go`,
  sinov `api/mapping_rights_test.go` (global tahlil, 2027-01-01).
- [x] O133 (2027-01-02). Past. `[Opus 5.6, low]` `irmoq pack` va konfiguratsiya versiyalari `*.auth.json`, `*.oidc.json` fayllarini oladi: `internal/pack` (`SecretFile`).
- [x] O134 (2027-01-02). Muhim. `[Opus 5.6, medium]` Uçta huquq teşigi: camelCase yaşirin maydon (`maskMap`), API tavsifi hamma nomlarni körsatadi (`api/openapi.go`, `api/schema.go`),
  katta harfli id qator çeklovini chetlab ötadi (`canonicalID`). Sinov `api/rights_gaps_test.go`.
- [x] O135 (2027-01-02). Muhim. `[Opus 5.6, medium]` Ötkazilgan hujjat faylini izsiz öçiriş mumkin: `attachmentGuard`, tarixda `file_add`, `file_delete`. Sinov `api/attachments_posted_test.go`.
- [x] O136 (2027-01-02). Muhim. `[Opus 5.6, medium]` Kiriş çeklovi parallel sörovda işlamaydi, parol almaştiriş va 2FA da umuman yöq: urinişni oldindan band qiliş (`loginLimiter.begin`).
  Sinov `api/login_parallel_test.go`.
- [x] O137 (2027-01-02). Muhim. `[Opus 5.6, medium]` Sörov tanasiga umumiy çegara yöq: `api/bodylimit.go`, sinov `api/bodylimit_test.go`.
- [x] O138 (2027-01-02). Örtaça. `[Opus 5.6, medium]` Almaşuvda guruhlar aylanasi: `api/exchange_cycle.go`, sinov `api/exchange_cycle_test.go` (ikkala baza, markazli va markazsiz).
- [x] O139 (2027-01-02). Örtaça. `[Opus 5.6, medium]` Savdo: `Batches` da jamlanma yöq, sotuv tarix bilan sekinlaşadi. Ölçov: `docs/qarorlar_tarixi.md`.
- [x] O140 (2027-01-02). Örtaça. `[Opus 5.6, medium]` `&To` li hisobotda davrning oxirgi kuni tuşib qoladi: `lastDayInput` (`api/ui/app.js`), sinov `TestUI_ReportLastDayIncluded`.
- [x] O147 (2027-01-02). Örtaça. `[Opus 5.6, medium]` Launcher kirişida ham parallel urinişlar çeklovdan ötadi (O136 ning nusxasi): `launcher/loginlimit.go`,
  sinov `launcher/login_parallel_test.go`.
- [x] O150 (2027-01-02). Muhim. `[Opus 5.6, high]` Ketma-ketlik belgisi va tarix hodisasi amaldan keyin, alohida tranzaksiyada yozilardi: yiqilsa belgi ham,
  hodisa ham yöqolardi. Endi hujjatning öz tranzaksiyasida: `storage.LockSettings`, `storage.LogAction`, `internal/sequence`. Sinov `api/event_tx_test.go` (M9,
  T7).
- [x] O151 (2027-01-02). Örtaça. `[Opus 5.6, medium]` Yozilgani savolsiz yöqoladi: bekor qiliş, belgilaş va asosida kiritiş (`discardOk`), konstantalar
  sahifasi, kassa savati (`posCart`, `sessionStorage`; yangi çek Idempotency-Key bilan). Sinov `internal/uitest/unsaved_test.go`, `pos_test.go` (Q1, Q4).
- [x] O152 (2027-01-02). Örtaça. `[Opus 5.6, medium]` Birinçi murojaatda yaratiladigan xizmat jadvallari (fayllar, takroriy sörov kaliti, versiyalar, almaşuv
  jurnali, tarix): birinçi sörov uzilsa xato dastur qayta oçilguniça eslanardi, ikki server bir vaqtda yaratsa töqnaşardi. `storage.LazyTable`, sinov
  `storage/postgres/lazytable_test.go` (O150 ning Codex tekşiruvi).
- [x] O153 (2027-01-02). Konfigurator maydonlar jadvali: «Majburiy» belgisi. Yangi maydon ixtiyoriy oçiladi, `optional` jadvalda özgartiriladi; `onec:` bloki
  bor maʼlumotnomaga (Savdo mahsulot, ombor, kontragent) maydon qöşiladi, moslanmagan bayroqça 1C'dan yangi elementda `false`. Testlar:
  `api/configurator_fields_test.go`, `api/onec_sync_test.go` (SQLite, PostgreSQL), `internal/uitest/configfields_test.go`.
- [x] O156 (2027-01-02). Konfigurator xabarlari interfeys tilida: muvaffaqiyat javobida `notes`, xatoda `info.notes` (kod va qiymatlar, `api/cfgnote.go`), matni
  `cfg.note_*` da 4 tilda. Sxema xatolarining köp uçraydiganlari kodli (`metadata.SchemaError.Code`), yangi javob kodi `schema_invalid`. Maydonlar jadvalida
  ustun sarlavhalari, `Nomi` (sinonim) ustuni, turlarning tarjimasi; yangi maydon identifikatori nomidan tuziladi. Testlar: `api/cfgnote_test.go`,
  `TestUI_ConfigFieldTitles`. Kodsiz sxema xatolari avvalgidek texnik matnda.
- [x] O157 (2027-01-02). Test bor, lekin yurmaydi: `internal/conftest` faqat uç konfiguratsiyaning testlarini nomma-nom yurgizar edi (bulut_v10, korxona va
  namunalar qolib ketgan, bulut_v10 yangi yilda yiqilgan edi); `api/bulut_test.go` dagi 7 test repozitoriyda yöq papkalarga qarab doim ötkazib yuborilardi;
  `-tags webview` va Linux arm64 faqat reliz kuni yig'ilardi; CI'dagi gofmt 6 papkani körmasdi. Endi `TestConfigTests` hamma `configs/*/tests` va
  `examples/*/tests` ni hozirgi va yangi yil soatida yurgizadi, 7 test örnida bitta işlaydigani bor, CI va `check.sh full` reliz yig'adigan hamma variantni
  tekşiradi.
- [x] O159 (2027-01-02). SQLite'da sörov tilining önlik yiğindisi har qatorda shopspring/decimal orqali ötar edi, qoldiq va aylanma virtual jadvali esa sörovga
  bitta jami kerak bölsa ham hamma resursni hamma ölçov kesimida hisoblar edi. Endi qisqa qiymatlar butun son bilan qöşiladi (uzun yoki boşqa şkaladagi qiymat
  avvalgi aniq yöldan), `sqlgen.prune` keraksiz resurs va ölçovni taşlaydi (ikkala backend). Ölçov: 300 000 harakatli partiya registrida ombor qiymati 843 ->
  181-409 ms, davr qoldiği 1744 -> 355 ms.
- [x] O160 (2027-01-02). SQLite'da obyekt versiyalari siqib yoziladi (loyiha qarori): 5 qatorli hujjatda 523 -> 265 bayt, maydoni köp hujjatda farq kattaroq.
  Eski yozuvlar öqiladi, heç narsa öçirilmaydi. Saqlaş formati 5: eski dastur yangi bazani oçmaydi.
- [x] O161 (2027-01-02). Windows xizmati öz hisobida (`NT SERVICE\<nom>`) örnatiladi: yoziş huquqi faqat dastur, baza va sxema papkalarida, foydalanuvçilar
  fayli boşqa hisoblardan yopiladi (`internal/winsvc`, `internal/secfile`).
- [x] O162 (2027-01-02). PostgreSQL paroli jarayon va xizmat buyruq satrida körinmaydi: `-db @fayl` / `env:NOM`, launcher va `pg_dump` uçun muhit özgaruvçisi,
  xizmat uçun yopiq `<nom>-service.dsn` (`internal/secfile`, `internal/winsvc`).
- [x] O163 (2027-01-02). Proksi yoki tunnel ortida 5 ta xato parol hammani bloklamaydi: `-trusted-proxy` (mijoz manzili X-Forwarded-For dan), bayroqsiz esa
  `127.0.0.1` uçun hisob böyiça çeklov (`api/clientaddr.go`).
- [x] O164 (2027-01-02). Xato kodi böyiça tafsilotni faqat xatoni olgan foydalanuvçi va administrator köradi; boşqalar uçun kod topilmagandek
  (`api/support.go`). Kod qisqaligiça qoldi: u telefonda aytiladi, taxmin qilişdan esa endi foyda yöq.
- [x] O165 (2027-01-02). SSO kirişi uni boşlagan brauzerga cookie bilan bog'langan, token manzilda uzatilmaydi: begona havola boşqa hisobga kiritib qöymaydi
  (`api/oidc.go`, `POST /auth/oidc/session`).
- [x] O166 (2027-01-02). Asosiy sahifa, Konfigurator va Launcher boşqa sayt içiga joylaştirilmaydi (`frame-ancestors 'self'`, `api/ui.go`,
  `launcher/server.go`).
- [x] O167 (2027-01-02). Rasm yuklaş uçun yoziş huquqi talab qilinadi; işlatilmagan rasmlarni administrator «Belgilanganlarni öçiriş» sahifasida körib öçiradi
  (`storage/attachments_unused.go`, `api/images_unused.go`). Testlar: `TestSQLite_ImageAccess`, `TestSQLite_UnusedImages`, `TestIntegration_UnusedImages`,
  `TestUI_UnusedImages`.
- [x] O168 (2027-01-02). Skript xabarlari foydalanuvçi tilida: `reject`, `user_message`, `ask` {til: matn} jadvalini oladi; Savdo (modules/msg.tengo) va kassa
  paketi (modules/kassa_msg.tengo) 4 tilda. Korxona va boşqa namunalar hozirça bitta tilda. Relizda (0.71) Savdo va kassa `min_platform` i köpariladi
  (configs/messages_test.go eslatadi).
- [x] O169 (2027-01-02). Interfeys fayllari va tarjima katalogi gzip va ETag bilan beriladi: Savdo birinçi oçilişda 1,17 MB örniga 333 KB, keyin 304
  (api/assets.go).
- [x] O170 (2027-01-02). Telegram: yangilaniş raqami saqlanmaguniça keyingi xabar işlanmaydi, öqilmasa 0 bilan söralmaydi; bir martalik kod öçmasa chat
  boğlanmaydi (api/telegram.go tgRetry).
- [x] O171 (2027-01-02). Hujjat indekslari: `indexes:` da sana (`[customer, date]`) va jadval qismi maydoni (`[rows.item]`); Savdo'da sotuv, buyurtma, qaytariş,
  kirim va tölovlarda kontragent + sana, kirim qatorida tovar. 57 000 sotuvda xaridor böyiça röyxat 18,5 -> 2,1 ms, sanagiçlari 45 -> 1,1 ms (T8).
- [x] O172 (2027-01-02). SQLite'da hujjatlar röyxati sana indeksidan öqiladi: `deleted = ?` şartida baza butun jadvalni öqib saralardi. 57 000 sotuvda
  röyxatning birinçi sahifasi 128 -> 2 ms.
- [x] O173 (2027-01-02). Hujjat sanagiçlari (ötkazilgan, qoralama, belgilangan) uç sörov örniga bittada sanaladi: 57 000 sotuvda 44 -> 18 ms, sonlar bir
  paytning özidan (T9).
- [x] O174 (2027-01-02). Skript xabarlari (`user_message`): bir xil matn takrorlanmaydi, boşqa formaga ötilganda yopiladi, sahifa pastida öz joyida turadi -
  amallar paneli va summa ustuni oçiq qoladi (Қ6).
- [x] O175 (2027-01-02). Birinçi qadamlar: dashbord vidjeti `view: setup` (hujjat, maʼlumotnoma, maʼlumotlar registri, `Users`), bajarilgani yozuv borligidan
  aniqlanadi, faqat administratorga körinadi va yaşiriladi; Savdo boş sahifasida 5 qadam
- [x] O176 (2027-01-02). Hujjat röyxati: hamma qatorda böş ixtiyoriy ustunlar (şartnoma, buyurtma) körsatilmaydi, hujjat summasi ixtiyoriy havolalardan oldin
  turadi; foydalanuvçi sozlagan röyxatga tegmaydi
- [x] O177 (2027-01-02). Bosma şakl va qog'ozga çiqariladigan sahifalar (hisobot ham) mavzudan qat'i nazar yorug' ranglarda
- [x] O178 (2027-01-02). Kassir ekrani bölim menyusida birinçi band: `pos:` li hujjat turgan har bölimda, yozuv yaratiş huquqi bölsa
- [x] O181 (2027-01-02). Savdo: tovar artikuli noyob (`indexes: [sku] unique`); eski bazada takror bölsa indeks yaratilmaydi, administratorga körsatiladi
- [x] O182 (2027-01-02). Excel importi: "1904 sana tizimi" belgilangan kitobda sanalar 4 yilga surilmaydi
- [x] O183 (2027-01-02). Import: eksponentali son (`1.2E-2`) xom qiymatda aniq yoyiladi (matnda, float'siz); ekran matnidagi yaxlitlangan "1,23E+05" avvalgidek
  rad etiladi
- [x] O184 (2027-01-02). `build-app.cmd -Overlay`: testlar naşr qatlami bilan yuradi, qatlamning öz testlari ham
- [x] O185 (2027-01-02). `new-app.cmd`: sarlavhadagi `\` va `$1` app.yaml'ga aynan tuşadi; xatoda yarimta papka qolmaydi, `-Force` eskisini yangisi tayyor
  bölgaç almaştiradi
- [x] O186 (2027-01-02). `-Refresh` BUILD_APP.md da; keşdagi platforma işlatilganda skript uni qanday yangilaşni aytadi
- [x] O179 (2027-01-02). Tor ekranda avval mazmun: hujjat paneli bitta qator (holat, ötkaziş, saqlaş; qolgani «Yana» ostida), röyxat otbori telefonda tugma
  ostida, harakatlar hujjatdan keyin. Test: internal/uitest/narrow_test.go.
- [x] O180 (2027-01-02). Sahifa 300 ms da tayyor bölmasa tepada yuklaniş çizig'i (aria-busy bilan); tez sahifada va jonli yangilaşda çiqmaydi. Test:
  internal/uitest/loadbar_test.go.
- [x] O187 (2027-01-02). AGENTS.md 15-qoida qayta yozildi: migratsiya nimani özi qöllaydi, nimani tasdiq bilan, nimani rad etadi. Eski matn DROP/RETYPE yöq,
  registr özgarsa yangi baza kerak derdi.
- [x] O188 (2027-01-02). README va doc.go fayllari kodga moslandi (api, standalone, launcher, storage, sqlite, posting, businesslogic, metadata, AGENTS.md):
  «hali qurilmagan» deb qolib ketgan, aslida bor mexanizmlar olib taşlandi. api/README.md dagi har kind: uçun endpoint jadvali TestReadme_KindTable bilan
  yuklagiç va server.go ga bog'langan.
- [x] O189 (2027-01-02). `.gitattributes`: Go fayllari Windows nusxasida ham LF, `gofmt -l .` ortiqça röyxat bermaydi. Test: TestGitAttributes_GoFilesStayLF.
- [x] O190 (2027-01-02). Ildizdagi architecture_analysis.md va irmoq-architecture-decisions.md docs/arxiv/ ga köçirildi va tarixiy deb belgilandi: ular amaldagi
  qarorlarga zid takliflarni (WebAssembly, Vue, float64) körsatma kabi berardi.
- [x] O191 (2027-01-02). Majburiy maydonlar: yorlig'ida "*" (maʼlumotnoma, hujjat, vazifa, maʼlumot registri, tez yaratiş oynasi), saqlaşda böş maydonlarning
  hammasi bitta xatoda aytiladi va belgilanadi. Ilgari xato bittalab çiqardi. Guruh yozuvida `group_optional` maydonlar belgilanmaydi. Test:
  `TestUI_RequiredFields`.
- [x] O192 (2027-01-02). Tez yaratiş oynasi (havola maydonidagi "+"): Tab fokusi oynadan çiqmaydi (hamma oyna uçun bitta joyda), Escape va "Bekor qiliş"
  yozilgan maʼlumot bölsa avval söraydi, oçiq röyxatda Escape faqat röyxatni yopadi, yopilgaç fokus maydonga qaytadi. Test: `TestUI_QuickCreateKeyboard`.
- [x] O193 (2027-01-02). Ekran öqigiç uçun har maydonning nomi bor: `input()` maydonga `aria-label` (sinonimi) va majburiysiga `aria-required` qöyadi, tabel
  qismi kataklari ham. Ilgari sotuv hujjatida 8 ta, kontragentda 7 ta maydon nomsiz edi. Test: `TestUI_FieldNames`.
- [x] O194 (2027-01-02). Kassa: "Tozalaş" tugmasidan "(Esc)" olindi - Esc faqat qidiruvga ötkazadi, çek tasodifan tozalanmasligi uçun amal emas, matn tuzatildi.
  Test: `TestUI_PosEscapeKeepsReceipt`.
- [x] O195 (2027-01-02). Yopiq davrdagi hujjat: `GET /documents/{nom}/{id}` javobida `period_lock` (`date`, `role` - foydalanuvçi rolining öz sanasi), formada
  "davr yopilgan" belgisi. Ötkazilgan hujjat faqat köriladi (saqlaş, bekor qiliş, belgilaş tugmalari yöq), qoralamada nima mumkinligi aytiladi; davrni yopgan
  hujjatning özida belgi yöq. Testlar: `TestDocumentView_PeriodLock`, `TestUI_PeriodLockMark`.
- [x] O196 (2027-01-02). 1C tugmalari ("Из 1С", sinxronlaş) ulaniş manzili kiritilmaguniça yaşirin: metadata `onec_sources[].configured`, sozlama saqlangaç
  tugmalar darhol çiqadi. Bitta manba bölsa tugmada 1C obyektining ruscha nomi yozilmaydi (maslahat matnida bor). Testlar:
  `TestUI_OneCButtonsHiddenUntilConnected`, `TestSQLite_OneCSettingsAndCheck`.
- [x] O197 (2027-01-02). Mayda matnlar: ruscha "у 1 элементов" kabi yozuvlar "элементов: {n}" körinişiga ötdi (`TestI18n_RussianCounts` yangisini qaytaradi);
  yangi element va topşiriq sarlavhasida maʼlumotnoma nomi bor; til almaşganda oçiq sahifalar yorliqlari yangi tilda, töliq matni maslahatda
  (`TestUI_TabLabels`).
- [x] O198 (2027-01-02). Sahifalaş: jami qatorlar va sahifalar soni, birinçi/oxirgi sahifa tugmalari. Yangi `GET /api/v1/catalogs/{nom}/count?<röyxat
  filtrlari>` (qator çegarasi va yaşirin maydon qoidasi röyxatdagidek), faqat sahifalaş kerak bölsa va röyxat çizilgandan keyin söraladi; hujjatda son tayyor
  sanagiçlardan. Testlar: `TestCatalogCount`, `TestUI_PagerTotal`.
- [x] O199 (2027-01-02). Barmoq bilan işlaydigan ekranda (`pointer: coarse`) tugma, belgi va belgilaş kataklarining bosiladigan joyi kamida 40x40 piksel;
  siçqonçali kompyuterda köriniş özgarmaydi. Test: `TestUI_TouchTargets` bosilgan nuqtani tekşiradi.
- [x] O146 (2027-01-02). `http.post` va `http.call` tanasi: lug'at va röyxat JSON böladi (decimal - matn, `outbox.send` dagidek), JSON bölmaydigan qiymat -
  xato. Ilgari `http.post` lug'atning Tengo yozuvini (`{to: "Karimov"}`) JSON deb yuborardi, `http.call` esa decimal örniga `{"Value":"500"}` yozardi. Test:
  `TestHTTPClient_BodyJSON`.
- [x] O200 (2027-01-02). Havola maydonining röyxati oçiq payt Tab bosilsa, fokus röyxat içidagi «Hammasini körsatiş» ga tuşar, röyxat yopilgaç yöqolardi:
  keyingi maydonga Tab ikki marta bosilardi. Endi bu tugmalar Tab tartibida yöq. Test: `TestUI_RefListTab`.
- [x] O201 (2027-01-02). Muhim. `[Opus 5.6, high]` 0.70.0 dasturga yangilaş fayli oynadan yuklanmaydi (413), O137 çegarasi: `bodyLimitFor` (`api/bodylimit.go`).
- [x] O202 (2027-01-02). Muhim. `[Opus 5.6, high]` Jamlanma keyin yoqilgan registr bilan server eski bazada oçilmaydi: `EnsureTotals` (`storage/*/totals.go`),
  sinov `internal/apicmd/totals_missing_test.go` (ikkala baza).
- [x] O203 (2027-01-02). Muhim. `[Opus 5.6, medium]` Eski versiya suratidagi foydalanuvçilar fayli (O133 dan keyin): filtr öqişda ham bor, `versionFiles`.
- [x] O204 (2027-01-02). Örtaça. `[Opus 5.6, medium]` Yopilgan davrdagi belgilangan hujjat savatdan butunlay öçadi: `trashDeleteGroup`, sinov `api/trash_period_test.go`.
- [x] O205 (2027-01-02). Örtaça. `[Opus 5.6, high]` Almaşuv: aylana böş bazaga tuşmaydi (O138 dan keyin): `lateRefs` (`api/exchange_cycle.go`), sinov `ExchangeCycleToEmpty`.
- [x] O206 (2027-01-02). Örtaça. `[Opus 5.6, medium]` Bot yopilgan tildagi matnni yuboradi (O124 dan keyin): `TelegramSend.In`, sinov `TestTelegramSend_ClosedLang`.
- [x] O207 (2027-01-02). Örtaça. `[Opus 5.6, medium]` `app.yaml` da ilova nomi (`synonyms`) joriy tilda ham, inglizça ham yozilmagan bölsa, oyna
  «Yuklanmoqda» da qotib qolardi: `lblIn` (`api/ui/app.js`) endi bor tildagi nomni oladi, sinov `TestUI_AppNameOtherLang`.
- [x] O209 (2027-01-02). Örtaça. `[Opus 5.6, high]` Hisobot va dataset davrining oxiri virtual jadvalda ham kirmaydi: keyingi kun 00:00 dagi harakat
  ikki davrda çiqardi. `query.ExclusiveEnd`, sinov `ReportPeriodEnd` (ikkala baza).
- [x] O210 (2027-01-02). Örtaça. `[Opus 5.6, medium]` Launcher: birinçi parolni bir vaqtda ikki sörov qöyardi, baza yozuvining tanasi çegarasiz edi:
  `handleSetupAuth`, `decodeBase`, sinovlar `TestLauncherSetup_Race`, `TestLauncher_BodyLimit`.
- [x] O211 (2027-01-02). Örtaça. `[Opus 5.6, medium]` Katta harfli ustun nomi (`taxAmount`) provodka tarjimasida, qayta hisoblaşda, importda va
  korzinkada yöqolardi: `storage.Record.Field`, sinov `MappingMixedCase` (ikkala baza).
- [x] O213 (2027-01-02). Yuqori. `[Opus 5.6, high]` Almaşuv: `-restore` siz tiklangan bazada qayta işlatilgan raqamni narigi bazaning eski tasdig'i
  yopib, özgariş yöqolardi (Codex 0.71.0, 1-3). Tasdiqda endi xabar vaqti ham bor: `exNode.foreign`, sinov `TestExchange_Reused*`.
- [x] O215 (2027-01-02). Örtaça. `[Opus 5.6, high]` Almaşuv yakuni: jurnal jim qolsa ham `Sending` olinadi, keyingi serverning ogohlantirişi turadi
  (`SendErrorSync`), sinovlar `SlowJournalFreesSending`, `LaterSendErrorStays` (Codex 0.71.0, 4-5).
- [x] O216 (2027-01-02). Past. `[Opus 5.6, medium]` Konfiguratsiya qatlami: yozuv aniq ötmagan bölsa qaytariladigan narsa yöq (`storage.ErrCommitUnknown`
  faqat COMMIT javobsiz qolsa), sinov `TestLayer_FailedWriteKeepsSameContent` (Codex 0.71.0, 6).
- [x] O217 (2027-01-02). Past. `[Opus 5.6, medium]` Xato ustuni otladka va himoya qadamlaridan ketma-ket qaytariladi (`script.edits`), `reject` matniga
  tegilmaydi, sinovlar `TestScript_DebugColumn`, `TestScript_SafeColumnRejectText` (Codex 0.71.0, 10-11).
- [x] O220 (2027-01-02). Örtaça. `[Opus 5.6, high]` Almaşuv: tugunni ikki server bir vaqtda oçsa, ikkinçisi mavjud holatni bosmaydi
  (`handleExchangeNodePut`), sinov `TestExchange_NodeCreatedTwice` (Codex 0.72.0, 2).
- [x] O221 (2027-01-02). Örtaça. `[Opus 5.6, medium]` `<nom>-service.key` qayta örnatilganda ham yopiladi (`vault.grow`), sinov
  `TestShare_GuardsExistingFile` (Codex 0.72.0).
- [x] O222 (2027-01-02). Örtaça. `[Opus 5.6, medium]` `PeriodStart`/`PeriodEnd` hisobot oynasida ham davr parametrlari: `DATE_TO_PARAMS` (`api/ui/app.js`),
  `builtinDateParam`, sinov `TestReport_PeriodEndNames` (Codex 0.72.0).
- [x] O223 (2027-01-02). Past. `[Opus 5.6, high]` Codex 0.72.0 dan qolgan sakkizta topilma, hammasi avval testda qaytarildi: almaşuv
  (`SentBetweenClocks`, `NodeReopenedThenRestored`, `LateSendErrorNothingLeft`), qatlam (`TestLayer_LostCommit`, `TestLayer_UndoRace`), `service uninstall`
  (`TestServiceKey`), Launcher (`TestLauncherSetup_Race`), `reject` (`TestReject_TranslateKeepsPlace`), reliz tegi (`release.yml`).
- [x] O218 (2027-01-02). Yuqori. `[Opus 5.6, high]` Tarmoqqa oçilgan, parol qöyilmagan Launcher'ni boşqa kompyuter boşqarar va birinçi parolni qöya olardi:
  `openHere` (`launcher/auth.go`), umumiy qoida `webguard.SameComputer`. Sinov: `TestLauncher_LANWithoutPassword`.
- [ ] O212. Örtaça. `[Opus 5.6, high]` Nomida katta harf bor maydon API'da ikki xil qaytadi: yozganda `fullName`, öqiganda `fullname` (2027-01-02 da amalda
  tasdiqlandi), oyna esa qiymatni sxemadagi nom böyiça qidiradi. Qaror kerak: (1) sxema yuklaganda bunday nom rad etilsin yoki ogohlantirilsin -
  eng arzoni; (2) öqişda nom sxemadagidek qaytsin - hamma öqiş yöliga tegadi. Tayyor konfiguratsiyalarda bunday nom yöq. Registr
  hisobotidagi böş ustun alohida tuzatildi (2027-01-02): `schemaNames` (`api/reports.go`), sinov `ReportMixedCase`.
- [ ] O122. Past. `[Opus 5.6, high]` Bitta PostgreSQL bazaga ulangan ikki serverda konfiguratsiya qatlami bir vaqtda tahrirlansa, sxema tekşiruvi bilan yoziş
  orasiga ikkinçi serverning yozuvi tuşişi mumkin: biri obyektni öçiradi, ikkinçisi unga havola qöşadi, keyingi yuklaş yiqiladi. Bitta serverda buni
  `schemaMu` tösadi. Yoziş tekşirilgan qatlam versiyasiga bog'lansin (Codex, O117 tekşiruvi).

Telegram boti IRMOQ'ning özida, özbekça va rusça (loyiha qarori, 2027-01-01):
- [ ] O124. Muhim. `[Opus 5.6, high]` Ovozli buyurtma boti dasturda tayyor bölsin: mijoz botga ovoz yuboradi yoki yozadi, bot tovar va miqdorni
  ajratadi, qoldiq va narxni bazadan aytadi, qoralama buyurtma tuzadi, sotuvçi ötkazgaç mijozga xabar ketadi. Foydalanuvçi faqat bot va SI
  kalitini kiritadi. Namuna yiğildi: soxta Telegram va SI bilan 34 tekşiruv ötdi, haqiqiy bot va Gemini bilan dastlabki ovoz töğri tuşunildi.
  - Namunani `configs/savdo` ga köçiriş: `VoiceRequests` jurnali, `client_bot.yaml`, `VoiceOrderNotice` va har daqiqalik iş, test `api/` da.
  - Til - BAJARILDI (2027-01-01): `languages: [uz-Cyrl, ru]`, `/start` da tanlaş, `/til`, har çat uçun saqlaniş, `message.lang`, administrator
    keraksiz tilni yopadi (tarix «Telegram boti tillari»). Savdo boti köçirilganda `message.from.language` örniga şu işlatilsin.
  - Özbekça lotin yozuvi: bot `languages` iga `uz-Latn` qöşilib, matnlari yozilsa yetadi.
  - Sozlaş ustasi: bot kaliti, SI kaliti, asosiy ombor va narx turi bitta sahifada tekşiriladi, yetişmagani aytiladi.
  - Işlov yozuvida kataloglar hujjatlardan oldin yoziladi, şuning uçun katalog şu işlovda tuzilgan hujjatga havola qila olmaydi
    ("bunday yozuv yo'q"). Namunada havola hujjat tomonga qöyildi. Yoziş tartibi havolalarga qarab bölsin yoki xato matni sababni aytsin.
  - Keyin, alohida qaror bilan: bot içida jonli suhbat (Mini App mikrofoni tekşirilmagan) va telefon raqamiga qönğiroq (ATS).
- [ ] O148. Katta. `[Opus 5.6, xhigh]` Telefon roboti platforma içida (loyiha qarori, 2027-01-02: 5 bosqiçning hammasi ketma-ket bajarilsin): mijoz
  qönğiroq qiladi, robot özbekça yoki rusça gaplaşadi, narx va qoldiqni bazadan aytadi, qoralama buyurtma tuzadi. Namuna alohida dastur bölib
  işlaydi (`RobotSotuvchi`, Go): mikrofon bilan haqiqiy Gemini da, SIP operator qismi faqat soxta operatorda sinalgan. OneBase'da ovozli robot
  yöq: faqat qönğiroq kartoçkasi, jurnal va bir bosişda qönğiroq (75-reja).
  - Boşlaş şartlari: (a) namuna haqiqiy SIP raqamda 1-2 hafta qönğiroq qabul qilgan; (b) O124 dagi ovozli buyurtma `configs/savdo` ga köçgan.
  - Çegara: Go'da faqat SIP, ovoz va SI bilan jonli aloqa. Robot nima sotişi, nimani söraşi va buyurtmani qanday yozişi YAML va Tengo'da,
    Telegram boti kabi. Eʼlon qilinmasa port oçilmaydi, jadval va xarajat yöq. Yangi `kind:` kerakmi yoki mavjudiga bölim yetadimi - 1-bosqiçda.
  - [x] 1-bosqiç `[Opus 5.6, xhigh]`: loyiha va tahdidlar röyxati (begona qönğiroq, soxta raqam, SI xatosi, robot yiqilsa dastur işlayveradi). Kod yöq.
  - [x] 2-bosqiç `[Opus 5.6, high]`: SIP, ovoz va SI aloqasini namunadan `internal/` ga testlari bilan köçiriş; CGO va yangi majburiy kutubxona yöq.
  - [x] 3-bosqiç `[Opus 5.6, xhigh]`: YAML eʼloni, Tengo vositalari, huquqlar; buyurtma faqat qoralama va mijoz summani eşitib rozi bölgaç.
  - [x] 4-bosqiç `[Opus 5.6, high]`: sozlama oynasi, bazadagi qönğiroqlar jurnali, şifrlangan kalit va parol, sarf hisobi, 4 til.
  - [x] 5-bosqiç `[Sonnet 5.6, high]`: `configs/savdo` da tayyor robot, yöriqnoma va dars.
  - Tayyor belgisi: foydalanuvçi faqat SIP login va SI kalitini kiritadi, haqiqiy qönğiroqda qoralama buyurtma yoziladi, alohida .exe kerak emas.
  - Holat (2027-01-02): 5 bosqiç ham `telefon-roboti` şoxçasida bajarildi, boşlaş şartlari (a) va (b) kutilmadi. Yöriqnoma `docs/phone.md` va
    `docs/savdo_telefon_roboti.md`, qaror va sabablar `docs/qarorlar_tarixi.md`, qoida AGENTS 89. Testlar: `TestPhone*`, `TestSavdoPhone_*`,
    `internal/sip`, `internal/vault`, `TestUI_Phone*`.
  - Qolgani (band şular uçun oçiq): (a) haqiqiy SIP operatorda bir neça kun sinov - hamma test soxta operatorda; (b) yangi kod bilan haqiqiy
    Gemini da özbekça va rusça suhbat (mikrofon oynasi); (c) bajarildi (2027-01-02): qönğiroqlar jurnali PostgreSQL'ga köçadi, liniya ijarasi
    köçmaydi (`transfer/runtime.go`, `TestTransfer_RuntimeTables`); (d) bajarildi (0.71.0): `configs/savdo/app.yaml` da
    `min_platform` kötarildi.
- [ ] O154. Örtaça. `[Opus 5.6, high]` Telegram tokeni, poçta paroli, almaşuv va SI kalitlari bazada oçiq matnda turadi: baza nusxasini olgan odam
  ularni öqiydi. Telefon roboti sirlari kabi `internal/vault` orqali şifrlansin. Eski oçiq qiymat birinçi saqlaşda yoki işga tuşişda şifrlanadi,
  kalit yöqolsa oyna "qayta kiriting" deydi. Zaxiradan boşqa kompyuterga tiklaş va xizmat hisobi ostida işlaş alohida sinalsin.
- [x] O155 (2027-01-02). Past. Gemini öylaş tokenlari (`thoughtsTokenCount`) ham çiqiş sarfiga qöşiladi (`internal/llm/gemini.go`).
  Test: `TestGemini_ToolLoopAndAttachments`.
- [x] O208 (2027-01-02). Örtaça. `[Opus 5.6, high]` Windows xizmatiga ötganda sirlar kaliti ham ötadi, oçilmay qolgan kalit fayli yangilanadi.
  Bajarildi: `vault.Share`, `vault.Renew`, `internal/winsvc` (`giveKey`, `takeKey`), `phoneLost`. Testlar: `TestVaultRenew`, `TestVaultService`,
  `TestServiceKey`, `TestPhoneAPI_KeyFile`, haqiqiy xizmatda - `TestRealService` (faqat CI).
- [x] O224 (2027-01-02). Muhim. `[Opus 5.6, high]` Ilova fayllar (0.70.0 ning Codex tekşiruvi, 3-7): qoida fayl yozilişidan oldin, hodisa esa undan keyin,
  alohida yozilardi. Yeçim: `changeAttachment` (`api/attachments.go`), `storage.AttachmentTx`, `storage.RowLocker`. Testlar: `TestAttachments_EventInTx`,
  `TestAttachments_RuleAtWrite`, `TestAttachments_RowMoved`, `TestAttachments_PurgeWithOwner`.
- [x] O225 (2027-01-02). Muhim. `[Opus 5.6, high]` Guruhlar aylanasi (0.70.0 ning Codex tekşiruvi, E1, E3, E4): PUT, `UPDATE`, `before_write`, işlov skripti va
  sahifali almaşuv daraxtni faqat yozişdan oldin yoki umuman tekşirmasdi. Yeçim: `api/hierarchy.go` (`treeMoves`, `treeLock`), `exNode.Partial`,
  `cutOneCCycles`. Testlar: `TestHierarchy_*`, `TestExchange_GroupCycleLastPageEmpty`, `TestExchange_GroupMoveWaits`. E5 (bir aylana uçun ikki bazada ikkita
  uçraşuv yozuvi) qoldi: maʼlumotga taʼsir qilmaydi.
- [x] O226 (2027-01-02). Örtaça. `[Opus 5.6, high]` Hisobot davri (0.70.0 ning Codex tekşiruvi, R3-R7): davr çegarasi oynada, dashbordda va serverda har xil
  hisoblanardi. Yeçim: `reportRangeFilters` va `runTurnoverReport` (butun soniya), `dayStart`, `lastSecond`, `drillCall`, `given` (`api/ui/app.js`). Testlar:
  `TestReport_RangeLastSecond`, `TestConfigs_ReportPeriodNames`, `TestUI_Report*Period*`, `TestUI_ReportPresetWithoutMidnight`. R2 (eski saqlangan variantda
  soat bilan yozilgan davr oxiri kun oxirigaça kengayadi) özgartirilmadi: davr oynada kun bilan tanlanadi, oxirgi kun töliq kiradi (loyiha qarori, 2027-01-02).
- [x] O227 (2027-01-02). Örtaça. `[Opus 5.6, high]` Telegram bot tillari (0.70.0 ning Codex tekşiruvi, T1, T3-T5, T7): til navbatga yozişda tanlanardi, sozlama eski
  nusxa bilan yozilardi, tanlov yozilmasa ham suhbat davom etardi. Yeçim: `tgPayloadOf`, `tgLocalize`, `tgUpdateConfig` (tranzaksiya va qulf), `tgChatChoice`.
  Testlar: `TestTelegram_LangAtDelivery`, `TestTelegram_ConfigNotOverwritten`, `TestTelegram_LangChoiceNotLost`, `TestTelegram_LangClosedThenChosen`,
  `TestTelegram_StaleLangCommand`.
- [x] O228 (2027-01-02). Past. `[Opus 5.6, medium]` «Рассылки» sahifasida xabar botning har oçiq tilida yoziladi (Codex T6): `POST /telegram/broadcasts` da `text` -
  matn yoki til -> matn jadvali (`tgBroadcastText`). Testlar: `TestSQLite_TelegramLanguages`, `TestUI_BroadcastLanguages`.
- [x] O229 (2027-01-02). Past. `[Opus 5.6, high]` Sxema va skript tahlili (0.70.0 ning Codex tekşiruvi, T8, Y1, Y2, D1). Yeçim: `scriptCode`, `scriptNames` da `with` va `unless`
  (`metadata/platformneed.go`), `eachMergedPair` (langar kalit), `parseDataset` (`eachYAMLPair`), `needsEitherSide(own)`. Testlar: `TestDatasetMeasures_Merge`,
  `TestLoad_NeededPlatform_BotLanguage`, `TestLoad_NeededPlatform_MergeKeys`, `TestScript_DecimalNameShadowed`.
- [x] O230 (2027-01-02). Örtaça. `[Opus 5.6, high]` Kiriş çeklovi (0.70.0 ning Codex tekşiruvi, 22-24): `loginMaxTracked` çegarasi amalda işlamasdi. Yeçim: `sweep` va `evict`
  (`api/loginlimit.go`, `launcher/loginlimit.go`), hisob kaliti `accountKey`. Testlar: `TestLoginLimiter_Bounded`, `TestLauncherLoginLimiter_Bounded`,
  `TestSQLite_NewAccountNotBlocked`.
- [x] O231. Sörov tanasi: çegaradan oşgani yoki ortiqça davomi jimgina taşlab ketilmaydi (`api/response.go` `decodeBody`, test `TestSQLite_BodyEnd`) (2027-01-02)
- [x] O232. Fayl özgarişi boşqa oynadagi fayllar röyxatini yangilaydi (jonli hodisa `change`, `action: files`; test `TestSQLite_FileEvents`, `TestUI_PostedAttachmentsKept`) (2027-01-02)
- [x] O233. Ruxsat tekşirilgandan keyin boşqa doiraga ötgan hujjat: kelişuv, taşqi natija, tahrir belgisi (`checkRowAccess` xatoni ham qaytaradi, `liveRowGuard`; testlar `TestRowMoved_*`) (2027-01-02)
- [x] O234. API tavsifi va `/metadata` serverda ruxsat etilganini beradi (`reportOpen`, `canQuery`, `dropFormFields`; test `TestSQLite_Discovery`) (2027-01-02)
- [x] O236. (2027-01-02) Örtaça. UUID'ning boşqa yozuvlari (katta harf, defissiz, qavsli) marşrut, sörov tanasi, filtr, skript va almaşuv xabarida yagona körinişga keltiriladi (`metadata.CanonicalUUID`): fayl egasi, hujjat qulfi va SQLite id ni matn sifatida soliştiradi.
- [x] O237. (2027-01-02) Past. Subkonto qoidasi, aylanma filtri va skript bergan subkonto yagona UUID yozuvida soliştiriladi; `chart-mappings/.../translate` da registrni öqiş huquqi nom mavjudligidan oldin tekşiriladi.
- [x] O238. (2027-01-02) Örtaça. `irmoq pack` va Konfigurator tarixi havolaning (symlink) nomiga emas, u olib boradigan faylga qaraydi: parol fayli va papkadan taşqari fayl arxivga kirmaydi (`pack.LinkInside`).
- [x] O239. (2027-01-02) Past. Guruhlar aylanasini ikkala baza alohida yeçganda uçraşuv yozuvining id si yozuv versiyasidan emas, aylanadagi tahrirlar raqamidan hosil böladi (`cycleMark`). Uç va undan köp guruhli aylanada, tahrirlanmagan guruh ham bölsa, yozuv baribir ikkita bölişi mumkin.
- [x] O240. (2027-01-02) `query:` hisoboti manbasiga öqiş huquqi yöq foydalanuvçiga oçilmaydi: ekran, Excel (fonda ham), panel, röyxat va OpenAPI
  (`query.ClosedSources`, `queryReportRight`). `irmoq check` rolga yetişmayotgan manbani aytadi.
- [x] O241. (2027-01-02) `http_endpoints` da `changes_data: true`: bu manzilga `GET` ham özgartiriş, SI asbobi uni `mode: read` da yubormaydi, `write` da
  tasdiqdan keyin yuboradi (`externalGate`, `CheckAITool`). Dataset bunday manzildan öqimaydi.
- [x] O235 (2027-01-02). Örtaça. `[Opus 5.6, medium]` WebView2 oynasi tayyor bölmasdan yopilsa yoki oçilmasa dastur yiqilmaydi: `webview2.Open`
  (`internal/webview2/window_webview.go`), standalone va launcher şundan foydalanadi. `TestUI_OnOpenOnce` va `TestUI_OnOpen` vaqtga boğliq emas: on_open
  javobini testning özi uşlaydi (`holdOpen`). Testlar: `TestOpen*` (`-tags webview`), `TestUsableEngine`.
- [x] O242. (2027-01-02) Hisobot otborida şartli maydon (`.filter-cond`) keng ekranda ustunni behuda kamaytirardi, telefonda qiymatga 18-49 px qoldirardi:
  `fitColumns` kenglikni har maydon uçun alohida hisoblaydi, tor joyda şart va qiymat qatorga bölinadi; `TestUI_NarrowColumns` endi siğadigan eng köp ustunni talab qiladi.
- [x] O243. (2027-01-02) Qulf skripti (`scripts/lock.sh`): kutiş xabari kutiş siklining içidan çiqadi, alohida `nowait` rejimi olib taşlandi. `TestLock_KilledOwner`
  endi 1,5 soniyalik taxmin örniga şu xabarni kutadi, har javobga muddat bor: qulf qotsa test 30 soniyada aytadi va qolgan jarayonlarni yopadi (Codex L1).
- [x] O214. (2027-01-02) Örtaça. `[Sonnet 5.6, high]` Gemini va OpenAI-mos xizmat bir lahza band bölsa, foydalanuvçi darhol xato körardi, agent
  tsiklining bajarilgan qadamlari ham yöqolardi; Claude'da SDK özi takrorlaydi. Bajarildi: `internal/llm/retry.go` (`postJSON`), ikkala protokol
  şundan foydalanadi. Testlar: `TestRetry_*`, `TestRetryDelay`.
- [x] O244. (2027-01-02) Katta. Bazalarni bitta kod bilan ulaş (`api/exchange_link.go`), jadval böyiça avtomatik sinxronlaş (`api/exchange_auto.go`) va ekransiz
  serverda birinçi administrator fayldan (`IRMOQ_ADMIN_PASSWORD_FILE`). «Yangi kompyuter» faqat migratsiya belgilagan yozuvlarni (`storage.StarterKey`) almaştiradi: Excel yoki
  işlov kiritgani öçmaydi. Testlar: `TestExchangeLink_*`, `TestExchangeAuto_*`, `TestSetupAdminFile`, `TestUI_Exchange*`.
- [x] O245. (2027-01-02) Past. «Yangi kompyuter» ulanişi konstanta boşlanğiç yozuvga havola qilsa (Savdo'da asosiy taşkilot va asosiy narx turi) rad etilardi.
  Endi konstanta serverdagi yozuvga ötadi (`planConstants`, `placeConstants`, `api/exchange_link.go`). Test: `TestExchangeLink_FreshConstants`.
- [x] O247. (2027-01-02) Past. Dasturni yangilaş va qaytariş antivirus uşlab turgan faylda yiqilmaydi: `patient` (`internal/selfupdate`) 5 soniyagaça qayta urinadi.
  Test: `TestSwap_FileBusy`.
- [x] O248 (2027-01-02). Muhim. Kod bilan ulangan kompyuterda raqamli hujjat yozib bölmasdi: hisoblagiçi 1 dan boşlanar, serverdan kelgan hujjatlar raqamiga töğri
  kelardi (409, Savdo'da tasdiqlandi, 0.74.0 dan). Endi server ulanişda prefiks beradi (`nextNodePrefix`: K1, K2, ...), rejadagi hujjatda u doim qöşiladi. Ikkala bazada ham
  bor raqam xabarni töxtatmaydi: `placeNumbers` (`api/exchange_restored.go`) markaznikini qoldiradi, kelganiga yangi raqam beradi. Testlar: `TestExchangeLink_Numbers*`,
  `TestExchange_NumbersNoCenter`.
- [x] O249 (2027-01-02). Muhim. `packages/period_close` oyni yopardi, lekin qulflamasdi: yopilgan oydagi hujjatni bekor qiliş va buzilgan ketma-ketlikda yopiş
  mumkin edi (haqiqiy oyni parallel yuritişda topildi). Endi hujjatda `closes_period: true`. Test: `examples/period-close-mini`.

Hisobot konstruktori (2027-01-01):
- [x] O120. (2027-01-01) Örtaça. `[Opus 5.6, high]` Saqlamasdan köriş va sörov ustunlarini röyxatdan tanlaş: hozir natijani köriş uçun saqlab, ▶ bosiş va dasturni oçiş kerak,
  ustun nomi esa qölda yoziladi. Tayyor belgisi: fayl va baza özgarmaydi, köriş natijasi saqlagandan keyingi bilan bir xil.
  Bajarildi: `api/configurator_report_preview.go`, `metadata.ParseReportSpec`, UI'da `rdDefine` va `rdPreview`. Testlar: `TestConfiguratorReport_Preview*`,
  `TestParseReportSpec`, `TestUI_ReportPreview`.
- [x] O121. (2027-01-01) Örtaça. `[Sonnet 5.6, high]` Hisobot dizaynerida nomlar va tartib: ustun va parametr nomlari faqat YAML'da yozilardi. Tayyor belgisi:
  YAML'ga qöl tekkizmasdan hisobot 4 tilda töğri nomlanadi, izohlar joyida qoladi.
  Bajarildi: `mergeNames` (izoh va yozilişni saqlaydi), `metadata.MergeSynonyms`, UI'da `rdColumnsBlock` va parametr jadvali. Testlar:
  `TestConfiguratorReport_NamesKeepComments`, `TestConfiguratorReport_ParamNames`, `TestLoadFS_Report_SynonymsOverOwn`, `TestUI_ReportNames`.
- [x] O123. (2027-01-01) Örtaça. `[Sonnet 5.6, high]` Hisobot dizaynerida drill va köp qatorli diagramma: `drill:` va `series` faqat YAML'da
  yozilardi. Tayyor belgisi: YAML'da yoziladigan hamma oçiliş va diagramma sozlamasi dizaynerda ham bor, natija köriş oynasida darrov körinadi.
  Bajarildi: `rdDrillBlock`, `rdChartBlock` (qatorlar), `drillTargets`, köriş oynasida `drillPreview`; `mergeNames` drill va chart izohini saqlaydi.
  Testlar: `TestConfiguratorReport_DrillTargets`, `TestConfiguratorReport_DrillChartKeepComments`, `TestUI_ReportDrillChart`.
- [x] O126. (2027-01-01) Katta. `[Opus 5.6, high]` Manbali hisobotda oraliq jamilar: jami faqat oxirida çiqardi. Tayyor belgisi: oraliq jamilar
  yiğindisi umumiy jamiga teng, ekran, Excel va CSV bir xil.
  Bajarildi: `reportTree` (javobda sörovdagi kabi `query_totals`), `reportTotals`, `overrideEdgeTotals` ölçov birikmasi böyiça, UI'da
  `treeFold` va guruhlaş tartibi. Testlar: `TestReportTree_*`, `TestSQLite_ReportTree`, `TestIntegration_ReportTree`, `TestUI_ReportTree`.
- [x] O127. (2027-01-01) Katta. `[Opus 5.6, high]` Manbali hisobot otborida şartlar: faqat tenglik va sana oraliği bor edi, pul böyiça tanlab
  bölmasdi. Tayyor belgisi: SQLite va PostgreSQL bir xil javob beradi, eski variantlar özgarmay işlaydi.
  Bajarildi: `api/report_filter.go` (`maydon__şart`), `storage.OpIsNull`, `OpNot`, `OpInTree`, `RegisterPeriodTurnoverQuery.Where`, UI'da
  `condEntry`, `condList`. Testlar: `TestReportFilter_Conditions` (ikkala baza), `TestUI_ReportFilterConditions`.

Global tahlil topilmalari (2027-01-01):
- [x] O125 (2027-01-01). Muhim. `[Opus 5.6, high]` Taşqi tizim tasdig'i (`post_external` `result_fields`) oddiy saqlaşda ham yozilardi: `write` va `post` huquqi
  bor kassir fiskal belgini özi yozib, çekni provayderga yubormasdan ötkazardi; `server` hujjatida nomaʼlum natijani `/external/finish` bilan yopardi.
  Endi `externalResultInput` (`api/external.go`): yaratiş, `PUT`, `/repost`, DML, 1C standart qiymatlari, SI qoralamasi. Testlar:
  `TestExternalResult_NotByHand`, `TestExternalResult_NotByOneCDefaults`, `TestUI_ExternalResultField`. Çegara: `client` transportida javobni brauzer
  yetkazadi, uni yasab yuboriş mumkin (`docs/kassa.md`).
- [x] O128 (2027-01-01). Muhim. `[Opus 5.6, high]` Zaxiradan tiklangan baza bilan almaşuv maʼlumotni jimgina yöqotardi (global tahlil, M2). Endi jurnal davri va töliq
  xabar (`api/exchange_restored.go`), hisoblagiç (`storage.NumberRaiser`), `sqlite.RestoreMarked`. Testlar: `TestExchange_Restored*`, `TestRestoreMarked`.
  Qolgani: 256 MB dan katta töliq xabar qabul qilinmaydi (O86 j) - şunday baza tiklansa almaşuv töxtab turadi; PostgreSQL `pg_restore` belgi
  qöymaydi, yangi raqamlar eskisiga aynan teng kelsa sezilmaydi; filialning özi sezgan uçraşuv yozuvi markazdan qaytmaydi.
- [x] O129 (2027-01-01). Muhim. `[Opus 5.6, medium]` `-restore`: `.db` bölmasa qolib ketgan `-wal` tiklangan nusxa ustiga yozilardi (global tahlil, M1). Endi yöldoş
  fayllar har doim çetga suriladi (`moveAside`, `storage/sqlite/backup.go`), nusxaning öz `-wal` i esa hisobga olinadi (`settle`). Testlar:
  `TestRestore_StaleWAL`, `TestRestore_BackupWithWAL`.
- [x] O130 (2027-01-01). Muhim. `[Opus 5.6, medium]` Importga berilgan kiçik fayl server xotirasini töldirardi (global tahlil, X2). Endi fayl element-element öqiladi,
  kataklar, satrlar va matn hajmi çegaralangan (`grid`, `TooLargeError`, `internal/xlsx/limits.go`), 413 `file_too_large`. Testlar: `TestRead_TooLarge`,
  `TestRead_LargeButFine`, `TestSQLite_ImportParse_TooLarge`.
- [x] O131 (2027-01-01). Muhim. `[Opus 5.6, high]` SQLite'dan PostgreSQL'ga köçiriş (global tahlil, M4, M7, M11): `irmoq_outbox`, `irmoq_changes`, `irmoq_idempotency`
  köçmasdi, uzilsa nişonda jadvallar qolardi, katta yiğindida tekşiruv yiqilardi. Yeçim: `transfer/runtime.go`. Testlar: `TestTransfer_RuntimeTables`,
  `TestTransfer_InterruptedLeavesNothing`, `TestTransfer_TargetHasRuntimeTables`, `TestTransfer_HugeSum`, `TestIntegration_TransferKeepsQueues`.
- [x] O141 (2027-01-02). Muhim. `[Opus 5.6, high]` Outbox (global tahlil, M3, M13): javob matni UTF-8 çegarasidan kesilar, NUL yoki buzuq bayt PostgreSQL'da
  saqlanmas, xabar "sending" da qolib 3 marta yuborilardi; `CancelFor` yuborilayotganini bekor qilmasdi. Yeçim: `storable`, `Finish`
  (`storage/outboxsql`). Testlar: `TestSQLite_OutboxAnyResponse`, `TestIntegration_OutboxAnyResponse`, `TestSQLite_OutboxCancelForSending`.
- [x] O142 (2027-01-02). Muhim. `[Opus 5.6, high]` Launcher boşqa saytdan kelgan sörovni qabul qilardi, DSN paroli javobda çiqardi (global tahlil, X3). Yeçim:
  `internal/webguard` (asosiy server bilan umumiy), `launcher/guard.go`. Testlar: `TestLauncher_RefusesOtherSites`, `TestLauncher_HidesDSNPassword`.
  Qolgan çegarasi (`-addr 0.0.0.0`, parol qöyilmagan) O218 da yopildi.
- [x] O143 (2027-01-02). Muhim. `[Opus 5.6, high]` `ai_tool` taşqi sörovni tasdiqdan oldin yuborardi (global tahlil, X4). Yeçim:
  `businesslogic/aitool_external.go` (`ExternalRequestError`), `heldTool` (`api/ai_actions.go`). Testlar: `TestSQLite_AIToolNoExternalBeforeConfirm`,
  `TestCheck_AIToolReadExternal`.
- [x] O144 (2027-01-02). Muhim. `[Opus 5.6, high]` Zaxira (global tahlil, M5, M6, T5): foydalanuvçilar fayli, tekşiruvdan keyin öçiriş, böş joy. Yeçim: `autobackup`
  (`Auth`, `Need`, `rotate`, `Command`), `internal/diskfree`. Testlar: `autobackup/keep_test.go`, `TestUI_BackupProblem`.
- [x] O145 (2027-01-02). Muhim. `[Opus 5.6, high]` Guruhlangan registr hisoboti 100 000 harakatdan oşsa oçilmasdi (global tahlil, T1). Yeçim:
  `groupedInDB` (`api/reports_group.go`), sabab `docs/qarorlar_tarixi.md` da. Testlar: `TestSQLite_ReportGroupedInDB`, `TestIntegration_ReportGroupedInDB`.

Almaşuv, balansdan taşqari hisoblar va forma taymeri (2026-12-31):
- [x] O84. Ikki baza bir vaqtda bir-biriga `/sync` qilsa, ikkalasi ham 5 daqiqagaça kutib qolardi: `exchangeMu` narigi baza javobini
  kutiş paytida ham uşlab turilardi. Endi tarmoq sörovi paytida qulf boş (2027-01-01, tarix «Bir vaqtda boşlangan sinxronlaş»).
- [x] O85. Almaşuvda xabarlar har safar uçraşsa qiymatlar örin almaşaverardi, markazsiz uç bazali halqada ham. Endi uç va undan köp
  baza faqat markaz orqali ulanadi, uçraşuvda markazniki qoladi (`api/exchange_center.go`, tarix «Almaşuvda markaz baza»).
  Belgisiz ikki bazada eski qoida ataylab qoldirildi.
- [ ] O86. Örta. Almaşuv böyiça Codex topilmalari (2026-12-31, kod öqib topilgan, sinovda tekşirilmagan, oldindan bor): (a) tuzatildi -
  töliq faylni ikkinçi marta import qiliş keyingi mahalliy tahrirni bosardi; (b) 20 000 dan uzun navbatda sahifa keyingi sahifadagi yangi otaga
  havola qilsa import ötmaydi; (c) HTTP orqali oliş birinçi sahifani qayta-qayta sörab, ikkinçisiga ötmaydi; (d) PostgreSQL'da
  tugun qöşilayotgan paytda commit bölmagan özgariş yangi tugunga yetmaydi; (e) vaqtinça bekor qilingan hujjatning qoldiğini
  boşqa hujjat sarflaşi mumkin; (f) ötkaziş rad etilsa hujjat qoralama bölib qoladi va qayta urinilmaydi; (g) kalitsiz
  `outbox.send` ikkala bazadan ketadi; (h) savatdan butunlay öçirilgan yozuvning öçirilgani narigi bazaga yetmaydi; (i) tuzatildi
  (O248); (j) 256 MB dan katta töliq fayl çiqadi, lekin qabul qilinmaydi.
- [ ] O97. Past. Markaz qoidasidan keyin qolgan çegaralar (Codex, 2026-12-31): (a) 20 000 dan uzun navbatda sahifalar orasida özgargan
  yozuv ikkinçi sahifada yangi tahrir bölib körinadi - ortiqça uçraşuv yozuvi çiqişi mumkin, qiymat yöqolmaydi; (b) markazsiz ikki
  bazada xabarlar har safar kesişsa qiymatlar almaşaveradi, birinçi töliq xabarlar kesişsa farq jimgina qolişi mumkin - yeçimi
  markaz belgilaş; (c) markaz qoidasi har reja uçun alohida: bitta maʼlumotnoma uç rejada uç bazani halqa qilib ulasa sezilmaydi;
  (d) 2^53 dan katta butun son uçraşuv röyxatida ham, boşqa sahifalardagidek, brauzerda yaxlitlanadi; (e) ikkala baza bir-birini
  tanimay markaz bölib olgan bölsa, HTTP almaşuvda xabar yuborilgaç rad etiladi.
- [ ] O87. Past. Balansdan taşqari hisoblar: (a) `Tx.BulkInsert` orqali ikkala tomoni böş provodka yozilişi mumkin, bazada tekşiruv yöq;
  (b) hisob qöşiş bilan guruh belgisini almaştiriş bir paytga töğri kelsa yangi hisob eski belgini oladi; (c) oxirgi belgi olib
  taşlangan bazani PostgreSQL ga köçirişda ortiqça `off_balance` ustuni xalaqit beradi; (d) hisobni yaşirin maydondan olgan
  provodka xatosi hisoblar rejasini köra oladigan foydalanuvçiga uning kodini aytadi.
- [ ] O88. Past. (a) `irmoq check` taymersiz buyruq va `on_change` dagi `stop_timer()` ni ötkazib yuboradi, xato faqat işlaganda çiqadi;
  (b) Excel'da kasr xonasi 6 dan köp son töliq saqlanadi, lekin 6 xona bilan körinadi.
- [x] O111 (2027-01-02). Past. Formadan çiqişda «saqlanmagan özgariş bor» savoli formatlangan matn va rasmni ham köradi (`formSnapshot`, `rawState`,
  `api/ui/app.js`). Skript qöygani va qaytarilgani özgariş emas. Test: `TestUI_UnsavedRichTextAndImage`.

Savdo konfiguratsiyasi:
- [x] S1. Buyurtma yopiliši rezervni böşatadi: `OrderClosing` hujjati (`Reserves` çiqimi).
- [x] S2. Qaytarişda qoldiq `Returnable` registridan, qulf va Smart Retry bilan (`balances.Returnable.get`).
- [x] S3. Inventarizatsiya qoldiqni hujjat sanasidagi holat böyiça oladi.
- [x] S4. Orqa sana bilan FIFO qayta hisobi: ketma-ketlikni tiklaş (`POST /api/v1/repost`, "Восстановление последовательности").

## 4. OneBase roadmap (docs/roadmap.json, sayt shundan quriladi) — IRMOQ'ga solishtirish

| OneBase band (готово) | IRMOQ holati | Qaror |
|---|---|---|
| auto-backup — `backup:` app.yaml, jadval bo'yicha, keep_last, UI ro'yxati | faqat qo'lda `-backup` | **qilinadi** (B1) |
| runtime-report-settings — foydalanuvchi guruh/ustun/filtrni formada o'zgartirib saqlaydi | yo'q | **qilinadi** (B4) |
| report-composition-v2 — Excel eksport, drill-down, pivot, variantlar | guruh/jami/CSV bor | **Excel + drill-down** (B3, B5) |
| rest-api-v2 — Bearer API tokenlar, OpenAPI | API bor, token faqat sessiya | **API tokenlar + OpenAPI** (B6) |
| techdebt-observability — `/metrics`, `slog`, maxfiy qiymatlarni yashirish | oddiy log | **qilinadi** (B7) |
| database-rollup — posting lock date, tarixni siqish | yo'q | **lock date** (B2); siqish — keyin |
| multi-user-scale (in_progress) — server-side reference picker | brauzerda to'liq yuklash | **qilinadi** (B2a) |
| http-services — `/hs/*` konfiguratsiyadan | bor (B8) | qilindi |
| pages — maxsus sahifalar | dashbord bor | keyin |
| visual-form-designer — kanvas, sahifalar, hodisalar | guruh/ustun dizayneri | keyin |
| richtext, 1C forms converter, DSL, AI tools 2.0 | — | hozir emas (Tengo, boshqa yo'nalish) |

## 5. Ish rejasi (tartib bilan; har band — alohida commit)

- [x] B0. O1: `created_at` vaqt zonasi (ro'yxatlar, jurnal) — haqiqiy vaqt mahalliy ko'rinishda.
- [x] B2a. O2: server-side qidiruv — `GET /catalogs/{n}?q=...&limit=` (barcha matn maydonlari), tanlov maydoni so'rov bilan.
- [x] B2. O3: taqiqlash sanasi (`irmoq_meta` / konstanta-tizim sozlamasi): o'tkazish, bekor qilish, tahrirlash — sana <= taqiq bo'lsa rad (admin istisno emas); UI "Tizim" menyusida.
- [x] B1. Avto-zaxira: `kind: app` -> `backup: {every: 24h, keep_last: 7, dir: ...}`; standalone/irmoqapi fon ishi (SQLite VACUUM INTO; Postgres — pg_dump bo'lsa); `GET /api/v1/backups` va UI ro'yxati.
- [x] B3. Hisobot Excel (.xlsx) eksporti — server tomonida (aniq decimal, son formati).
- [x] B4. Hisobot sozlamalari (runtime): ustunlarni yashirish/tartib, guruhlash tanlovi, filtrlar — foydalanuvchi uchun saqlanadi (`/api/v1/settings/...`, foydalanuvchi bo'yicha).
- [x] B5. Drill-down: hisobot katakchasi -> manba harakatlari/hujjatlar ro'yxati.
- [x] B6. API tokenlar (uzoq muddatli, faqat admin yaratadi, rol bilan) + `GET /api/v1/openapi.json` (sxemadan avtomatik).
- [x] B7. `/metrics` (Prometheus matn formati: so'rovlar, xatolar, davomiylik) + `slog` tuzilgan log, parol/token yashirish.
- [x] B8. (vaqt qolsa) http-services: `kind: http_service` — Tengo ishlovchi, `/hs/<nom>/...`.
- [x] B9. Versiya 0.5.0, CHANGELOG, Savdo.exe qayta yig'ish, GitHub push (AI qatorlari tekshiruvi bilan), yakuniy hisobot.

- [x] B10. Hujjatdan nusxa ("Скопировать", 1C): formada tugma — yangi hujjat shu sarlavha va qatorlar bilan (raqamsiz, o'tkazilmagan).
- [x] B11. Hujjatlar ro'yxatida filtr: o'tkazilgan/o'tkazilmagan, sana oralig'i (yaratilgan), havola maydoni (kontragent) bo'yicha.
- [x] B12. Guruhlab o'tkazish/bekor qilish: ro'yxatda belgilangan hujjatlarni birdan (natija har biri bo'yicha).
- [x] B13. 0.6.0 push'ini tekshirish (GitHub kirishi tasdiqlanganmi), kerak bo'lsa qayta urinish; yakuniy hisobot.

- [x] B14. Hujjat tabel qismida jami qatori (son ustunlari yig'indisi, aniq decimal) — 1C kabi formaning pastida.
- [x] B15. Formada saqlanmagan o'zgarishlar ogohlantirishi ("Данные изменены") va klavishlar: Ctrl+S — saqlash, Ctrl+Enter — saqlash va o'tkazish.
- [x] B16. Ierarxik ma'lumotnoma (1C "Иерархический справочник"): `hierarchical: true` — guruhlar (papkalar), `parent`, ro'yxatda guruh bo'yicha navigatsiya, tanlovda guruh tanlanmaydi; Savdo: tovar guruhlari.
- [x] B17. Dashbord vidjetlarini avtomatik yangilash (`refresh: 60` soniya, OneBase refresh_on).
- [x] B19. Ierarxik ma'lumotnoma guruhi: faqat nom majburiy (boshqa rekvizitlar guruhda bo'sh bo'lishi mumkin; element uchun hamon majburiy).
- [x] B20. Hisobot filtrida davr tugmalari: "Сегодня", "Этот месяц", "Этот год" (sana parametrlarini bir bosishda to'ldirish).
- [x] B21. Ro'yxatlarni Excel'ga yuklash: ma'lumotnoma va hujjatlar ro'yxati joriy filtr/qidiruv bilan (`?format=xlsx`).
- [x] B22. Tabel qismida klavishlar: Insert — yangi qator, Ctrl+Delete — joriy qatorni o'chirish.
- [x] B23. Hujjatlar ro'yxatida hujjat summasi ustuni (Zavod Control videosidan, 2026-12-01): YAML `list_totals: [rows.amount]` — har hujjat uchun tabel qismi yig'indisi API javobida, UI'da ustun va "Итого по выборке" qatori. Savdo hujjatlarida yoqiladi.
- [x] B24. Ro'yxatda sahifa hajmi tanlovi (20 / 50 / 100), tanlov eslab qolinadi.
- [x] B34. Ko'rinishni yangilash (Zavod Control uslubida, Ibrohim savoli): yorug' chap menyu va ikonkalar, KPI kartalarida rangli chiziq va "Перейти" havolasi, yumshoq ranglar, ixchamroq jadval, holat belgilari; IRMOQ'ning o'z uslubi saqlanadi.
- [x] B35. Masştab (Ibrohim so'rovi): butun interfeys CSS zoom bilan 70-200%, yuqori panelda "− 100% +", Ctrl+= / Ctrl+- / Ctrl+0, tanlov eslab qolinadi; platforma darajasida (har qanday konfiguratsiyada).
- [x] B36. `[M: Sonnet, Opus, Fable]` Global qidiruv (Document Control videosidan): Ctrl+K oynasi: menyu bo'limlari, ma'lumotnoma elementlari (nom) va hujjatlar (raqam) bo'yicha bitta joydan qidirish va o'tish.
- [x] B37. Ro'yxat ustunini bosib saralash (↕): ma'lumotnoma va hujjatlar ro'yxatida sarlavha bosilsa server tartibi (`?sort=maydon&order=`), tanlov eslab qolinadi.
- [x] B38. `[M: Sonnet, Opus, Fable]` Ro'yxat tepasida hisoblagich kartalari: hujjatlarda "Hammasi / O'tkazilgan / Qoralama / Belgilangan" soni, bosilsa shu filtr qo'llanadi (`GET /documents/{n}/counts`).
- [x] B39. `[L: Opus, Fable; Sonnet EMAS]` Savat (Корзина) va belgilanganlarni o'chirish (1C "Удаление помеченных объектов"): barcha turlardagi o'chirishga belgilangan obyektlar ro'yxati, havolalar tekshiruvi bilan jismoniy o'chirish (faqat admin, zaxiradan keyin).
- [x] B25. `[M: Sonnet, Opus, Fable]` Ro'yxat ustunlarini sozlash: yashirish va tartib (yuqoriga/pastga), foydalanuvchi sozlamasida saqlanadi (hisobot sozlamasi B4 kabi).
- [x] B26. `[M: Sonnet, Opus, Fable]` Ochiq sahifalar yorliqlari (Zavod Control videosidan): yuqori panelda oxirgi ochilgan 5 ta sahifa, × bilan yopish, eng eskisi avtomatik yopiladi.
- [x] B27. `[S: Sonnet, Opus, Fable]` Mavzu tanlovi: yorug' / qorong'i / tizimdagidek (hozir faqat tizimdagidek), tanlov eslab qolinadi.
- [x] B28. `[L: Opus, Fable; Sonnet EMAS]` Reglament ishlari (umumiy): `kind: scheduled_job` — jadval (har N daqiqa / kunlik vaqt), Tengo skript (ishlov kabi bufer bilan), natija va xatolar jurnali, UI'da ro'yxat va "hozir ishga tushirish" (OneBase taqqoslashidan, Ibrohim ustuvorligi 1).
- [x] B29. `[L: Opus, Fable; Sonnet EMAS]` Ilova fayllar: hujjat va ma'lumotnomaga fayl biriktirish (yuklash, ro'yxat, yuklab olish, o'chirish; hajm chegarasi, ruxsat — obyekt ruxsati bilan; SQLite va PostgreSQL'da saqlash) (ustuvorlik 2).
- [x] B30. `[L: Opus, Fable; Sonnet EMAS]` Bosma shakl uchun Excel blank: `.xlsx` shablon (kataklarda `{maydon}`, qatorlar bloki) -> to'ldirilgan Excel/chop etish (ustuvorlik 3).
- [x] B31. `[M: Sonnet, Opus, Fable]` Diagramma turlari: chiziqli (line) va doiraviy (pie/donut) — hisobot `chart: {type: line|pie}` va dashbord (ustuvorlik 4).
- [x] B32. `[XL: Fable, Opus; Sonnet EMAS]` Bazalar orasida almashuv (filiallar): almashuv rejasi, o'zgarishlarni qayd etish, paket eksport/import (ustuvorlik 5; katta — avval dizayn hujjati).
- [x] B33. `[XL: Fable, Opus; Sonnet EMAS]` AI yordamchi va MCP server (Ibrohim qarorlari 2026-12-01: qamrov - chat + MCP, hujjat qoralamasi keyingi qadam; protokollar - Anthropic + OpenAI-mos; ruxsat - admin + `system: [ai]`).
- [x] B40. `[L: Opus, Fable; Sonnet EMAS]` Savdo ikki nashri (Ibrohim, 2026-12-01): Standart (bepul, configs/savdo) va "Boshqaruv hisobi" (pullik, configs/savdo-boshqaruv qatlami, BHMS 21). Platforma: `kind: document_extension`, sxema qatlamlari (`-overlay`).
- [ ] B41. `[SEC: faqat Opus]` Pullik nashr uchun litsenziya kaliti: qanday himoyalash Ibrohim qarori bilan (faqat alohida dastur yoki kalit tekshiruvi).
- [x] B42. `[L: Opus, Fable; Sonnet EMAS]` Savdo QQS (Ibrohim): soliq rejimi konstantasi (aylanmadan soliq / soddalashtirilgan QQS / umumiy rejim) va stavkalar (QQS 12% - SK 258-modda; soddalashtirilgan 6% - PF-100; aylanma 4% - SK 467-modda), qatorlarda QQS, VatTurnover registri, Boshqaruv nashrida 4410/6410.
- [x] B43. `[XL: Fable, Opus; Sonnet EMAS]` NSFO (O'zbekistonning yangi, MHXS asosidagi buxgalteriya standartlari) - avval tadqiqot va dizayn hujjati (qaysi standartlar, hisoblar rejasi, hisobotlar), keyin Boshqaruv/buxgalteriya nashriga joriy etish.
- [ ] B49. **[PAST MUHIMLIK - Ibrohim 2026-12-01, keyinga qoldirildi]** `[XL: Fable, Opus; Sonnet EMAS]` NSFO joriy etish (B43 dizayni: `docs/nsfo_tadqiqot_va_dizayn_2026-12-01_1047.html`): NSFO satrlari rejasi, BHMS21 -> NSFO mapping, balans va moliyaviy natijalar hisobotlari, Excel shakllar, hisob siyosati konstantalari; alohida pullik qatlam. Ibrohim qarori kutiladi (qatlam joyi, mapping jadvalini buxgalter tekshiradi, muddat). 17-25 soat.
- [x] B44. `[M: Sonnet, Opus, Fable]` "Dastur haqida" oynasi (1C "О программе" kabi): IRMOQ platforma versiyasi, konfiguratsiya nomi, nashri va relizi, ishlab chiqaruvchi (Savdo: FINSOFT XK), mualliflik huquqi, ish rejimi (fayl/server), baza manzili, foydalanuvchi, til. `kind: app` ga vendor/version/copyright maydonlari.
- [ ] B45. **[PAST MUHIMLIK - Ibrohim 2026-12-01, keyinga qoldirildi]** `[XL: Fable, Opus; Sonnet EMAS]` Savdo onlayn (bulut) varianti: bir serverda ko'p mijoz bazasi (har mijoz - alohida baza/jarayon), HTTPS, avtomatik zaxira, mijoz qo'shish/bloklash paneli; tarif bo'yicha baza va foydalanuvchi soni chegarasi (Bazaviy 1/1, Standart 2/2, Prof 10/5), obuna tugasa - faqat o'qish rejimi.
- [ ] B46. `[SEC: faqat Opus]` Kompyuter varianti litsenziyasi (B41 bilan birga): doimiy litsenziya + yillik yangilanish obunasi, kalit kompyuterga bog'lanadi, oflayn tekshiriladi.
- [x] B47. `[M: Opus, Fable; Sonnet EMAS]` "Сообщить об ошибке" (OneBase `internal/bugreport` namunasi): Tizim menyusida forma (nima qildim / nima kutdim / nima chiqdi), xato kodi `E-XXXXXX` (har server xatosiga, sessiya davomida ro'yxat), hisobot matni (platforma va konfiguratsiya versiyasi, OS, baza turi, oxirgi xato stek bilan), "Fayl yuklab olish" va "Matnni nusxalash"; kontaktlar: `app.yaml` `support:` (FINSOFT) birinchi, GitHub issues havolasi (`issues/new?title=&body=` oldindan to'ldirilgan, foydalanuvchi o'z akkaunti bilan, matnni ko'rib yuboradi). Dastur O'ZI tarmoqqa hech narsa yubormaydi (token yo'q, maxfiy ma'lumot ommaviy issue'ga tushmaydi). (Ibrohim tasdiqladi, aloqa: +998 97 747 41 52.)
- [x] B48. `[L: Opus, Fable; Sonnet EMAS]` Universal `irmoq.exe` (tahlil: `docs/irmoq_platforma_va_bitta_exe_2026-12-01_1011.html`). Ibrohim 2026-12-01 tavsiyalarga rozi: 0.7.0 dan keyin (ertaga) boshlanadi; Savdo Standart konfiguratsiyasini "ochish" ruxsat; raqamli imzo (code signing) - sotuv boshlanganda; hozircha faqat Windows. Jami 11-16 soat:
  - [x] B48a. Bitta `irmoq.exe`: irmoqapi + Konfigurator + launcher bitta dasturda (`irmoq run`, `irmoq launcher`, `irmoq pack`), nativ oyna bilan.
  - [x] B48b. `pack`: konfiguratsiya zip qilib nusxa oxiriga qo'shiladi, ishga tushganda o'z faylidan o'qiladi (Go va C kompilyatorsiz, 1-2 soniya); testlar (yo'q, buzilgan, boshqa versiya).
  - [x] B48c. Windows resurslari: belgi, nom, versiya (Go'da, tashqi dastursiz).
  - [x] B48d. Konfiguratorda "Dastur yig'ish" tugmasi va "Konfiguratsiyani ochish" (papkaga chiqarish; yopiq nashrda rad, B41 bilan).
  - [x] B48e. Releases: har versiyada tayyor `irmoq-windows-amd64.zip` (avval qo'lda, keyin GitHub Actions). `irmoq-build` o'chirilmaydi (dasturchi uchun qoladi).
- [x] B50. `[L: Opus, Fable; Sonnet EMAS]` Konfiguratsiyani yangilash (1C "Обновление конфигурации", OneBase update namunasi), Ibrohim so'rovi 2026-12-01: yangi reliz (masalan Savdo 1.0.0 -> 1.1.0) ma'lumot saqlangan holda o'rnatiladi. Hozir bor: tuzilma migratsiyasi (ma'lumotnoma/hujjat maydonlari, yangi obyektlar, ustunlar), saqlash formati belgisi. Yo'q:
  - [x] B50a. Bazada o'rnatilgan konfiguratsiya versiyasi (`irmoq_meta.app_version`), yangisi bilan taqqoslash: faqat yuqoriga (eski relizni yangi baza ustiga ochish rad etiladi, aniq xabar bilan).
  - [x] B50b. Yangilash ishlovchilari (1C "ОбработчикиОбновления"): `kind: update_handler` (`version: "1.1.0"`, Tengo skript - mavjud ma'lumotni yangi tuzilmaga keltirish), bir marta, tranzaksiyada, natija jurnali; xato bo'lsa yangilash to'xtaydi.
  - [x] B50c. Yangilashdan oldin majburiy avtomatik zaxira va xatoda tiklash (SQLite VACUUM INTO, PostgreSQL pg_dump).
  - [x] B50d. "Что нового": `releases/<versiya>.md` - yangilangandan keyin birinchi kirishda ko'rsatiladi.
  - [x] B50e. Yetkazish: Tizim menyusida "Обновление" - faylni tanlash (flesh) yoki yangilanish manzilidan (JSON: versiya, sha256, imzo); .exe almashtiriladi (ishlayotgan fayl `.old` ga), qayta ishga tushadi, javob bermasa eski fayl qaytariladi (OneBase `update --from` kabi). Pullik nashr - litsenziya bilan (B41/B46).
- [x] B51. `[L: Opus, Fable; Sonnet EMAS]` Platforma yangilanganda konfiguratsiya ochilishi (1C "Режим совместимости"), Ibrohim so'rovi 2026-12-01: yangi IRMOQ versiyasi eski konfiguratsiya va eski bazani ochishi shart. Hozir: saqlash formati oshsa (masalan movement_kind) eski baza rad etilardi va yangi baza kerak edi - bu tuzatiladi:
  - [x] B51a. Saqlash formati migratsiyalari: har format oshishida avtomatik qadam (N -> N+1), zaxira bilan; "yangi baza kerak" holati qolmaydi.
  - [x] B51b. `app.yaml` `min_platform: "0.7"` - konfiguratsiya talab qiladigan eng past platforma; eski platforma yangi konfiguratsiyani aniq xabar bilan rad etadi.
  - [x] B51c. Sxema (YAML) barqarorligi qoidasi: kalit/turi olib tashlanmaydi, faqat eskiradi (ogohlantirish + avtomatik moslashtirish); buzuvchi o'zgarish faqat MAJOR versiyada (AGENTS.md qoidasi).
  - [x] B51d. Moslik testlari: oldingi relizlarning (v0.7.0 dan boshlab) Savdo konfiguratsiyasi va namunaviy bazasi har yangi platformada ochilishi va o'tkazishi CI testida (saqlangan namuna bazalar).
  - [x] B51e. B48 `pack` bilan: yangi `irmoq.exe` mavjud konfiguratsiyani Go'siz qayta qadoqlaydi (yangi platforma + eski konfiguratsiya = yangi Savdo.exe).
- [x] B52. `[M: Opus, Fable]` Tengo uchun sintaks-yordamchi va avtoto'ldirish (OneBase "Синтакс-помощник DSL", `internal/dsl/langref` namunasi): yagona til ma'lumotnomasi (global'lar har kontekstda - o'tkazish, ishlov, asosida kiritish, on_change, HTTP servis, mapping; Decimal metodlari; Tengo builtin'lari), to'liqlik testi (kodda qo'shilgan har global tavsiflangan bo'lishi shart), Konfiguratorda Monaco avtoto'ldirish, hover va sxema obyektlari (`movements.<Registr>`, `catalogs.<Nom>`). Ibrohim so'rovi 2026-12-01.
- [x] B53. `[L: Opus, Fable; Sonnet EMAS]` Veb-otladchik (OneBase "Веб-отладчик DSL"): Konfiguratorda to'xtash nuqtalari, qadamlab bajarish, o'zgaruvchilarni ko'rish, shartli to'xtash nuqtalari.
- [x] B54. `[M: Opus, Fable]` Konfiguratsiya versiyalari tarixi (OneBase "История версий конфигурации"): Konfiguratorda har saqlashda surat, ikki versiyani solishtirish, qaytarish (rollback yangi versiya yaratadi).
- [x] B55. `[L: Opus, Fable; Sonnet EMAS]` Tashqi kontur (OneBase `extform`): mijozga xos bosma shakl, hisobot va ishlovni asosiy konfiguratsiyaga tegmasdan bazaga yuklash (admin), o'chirish, boshqa bazaga ko'chirish - yangilashda birlashtirish muammosisiz doработка. **Bajarildi 0.43.0 (2026-12-16):** `#/ext-files`, `api/extfiles.go`, document_extension `print_forms`.
- [x] B56. `[L: Opus, Fable; Sonnet EMAS]` Konfigurator ichida SI yordamchi (OneBase "ИИ-помощник в конфигураторе"): so'z bilan tavsifdan YAML/Tengo o'zgarishi, diff ko'rinishi, fayllarni tanlab qabul qilish, yozishdan oldin avtomatik tekshiruv (model va kalit sozlamasi bilan). **Bajarildi 0.43.0 (2026-12-16):** `api/configurator_ai.go`, Konfiguratorda "ИИ-помощник" (farq, tanlab qabul qiliş).
- [x] B57. `[L: Opus, Fable; Sonnet EMAS]` "Закрытие месяца" (Savdo Бошқарув қатлами, Ibrohim qarori 2026-12-01: 9xxx HAR OY yopiladi). `MonthClose` hujjati (o'tkazilsa - provodkalar + taqiqlash sanasi, Unpost - oy qayta ochiladi): a) ketma-ketlikni tekshirish/tiklash (FIFO tannarxi orqa sanali kirimga bog'liq) - buzilgan bo'lsa yopish rad etiladi; b) QQS hisobga olish Dt 6410 Kt 4410 (qoldiqlarning kichigi); c) 9020/9040/9120/9390/9430 -> 9910 (hisoblar rejasiga 9910, 8710 qo'shiladi), dekabrda 9910 -> 8710; d) oy oxiriga taqiqlash sanasi; e) yopilgan oylar jurnali. Tannarx hisoblash va valyuta qayta baholash bu bandga KIRMAYDI (FIFO onlayn, valyuta yo'q).
- [x] B58. `[L: Opus, Fable; Sonnet EMAS]` Ko'p valyuta (Savdo) - KELAJAK, alohida qaror bilan: hujjatda valyuta va kurs (`Catalog.Currencies` + `ExchangeRates` - platformadagi core andoza), registrlarda summa valyutada + so'mda; BHMS 22: operatsiya MB kursi bo'yicha (7-band), HAR OY monetar moddalar (valyutadagi kassa/bank, valyutada belgilangan debitor/kreditor qarzlar, olingan/berilgan bo'naklar EMAS) oy oxiri kursi bo'yicha qayta baholanadi (8-9-band), tovar (TMZ) qayta baholanmaydi (10-band); farq 9540/9620 ga (11-band, NSBU 21 417-band). B57 hujjatiga "kurs farqi" qadami shu band qurilganda qo'shiladi (valyuta e'lon qilinmagan bazada qadam yo'q - pay-as-you-go). **Bajarildi Savdo 1.6.0 (2026-12-16):** `modules/currency.tengo`, CurrencyCash/CurrencySettlements (qarz va bönak alohida), CurrencyRevaluation, FxDifferences; `use_currency` opsiyasi. Yöq: valyuta hisobi bilan ötkazma, valyutadagi sotuvni qaytariş, valyutadagi buyurtma.
- [x] B59. `[M: Opus, Fable]` Idempotentlik kaliti (EIP Idempotent Receiver, DDIA; tahlil `docs/irmoq_kitob_patternlari_tahlil_2026-12-01_1710.html`, 1-taklif): `Idempotency-Key` sarlavhasi `POST /documents/{name}`, `POST /catalogs/{name}` va `/hs/*` uchun; kalit va javob asosiy yozuv bilan BITTA tranzaksiyada `irmoq_idempotency` ga; takror - yozilmasdan avvalgi javob, boshqa tana - 422; sarlavhasiz so'rov o'zgarmaydi.
- [x] B60. `[M: Opus, Fable]` Unpost izi (Analysis Patterns Reversal vazifasi, 2026-09-05 DELETE qarori o'zgarmaydi; 2-taklif): o'chirilayotgan harakat/provodka/yozuvlar nusxasi shu tranzaksiyada `sys_audit_log` ga (kim, qachon, hujjat); admin uchun ko'rinish.
- [x] B61. `[M: Opus, Fable]` Maydon formati `pattern:` (Fridl; 7-taklif): string maydonda ixtiyoriy `pattern` (anchorli, RE2) va `pattern_message` (4 tilda); yozishda tekshiriladi (API, import, ishlov), eski qiymatlar o'qiladi; Savdo: STIR.
- [x] B62. `[S: Sonnet, Opus]` Patternlar daftari `docs/PATTERNS.md` (8-taklif): pattern -> kod -> test.
- [x] B63. `[M: Opus]` Yuqori qism 1C uslubida (Ibrohim, 2026-12-01, platforma bo'yicha): 1-qator - dastur nomi, o'rtada qidiruv, o'ngda "Система" (til shu menyu ichida); 2-qator - "Главная", ochiq formalar, eng o'ngda masshtab; bo'limlar chap panelda.
- [x] B64. `[L: Opus, Fable; Sonnet EMAS]` Konfiguratsiya bazada - mijoz qatlami (Ibrohim, 2026-12-01; OneBase `config_source: database` bilan solishtirish): asos va nashr exe'da (faqat o'qish), mijoz/hamkor o'zgarishlari bazadagi `irmoq_config_layer` qatlamida (`OverlayFS`ning uchinchi darajasi); Konfigurator standalone'da faqat qatlamga yozadi (asos fayli copy-on-write + `base_hash`, qulflangan nashrda faqat yangi fayl); yangilanishda asos almashadi, qatlam qoladi, ziddiyatlar ro'yxati; qatlam yuklanmasa asos bilan ochiladi. Tahlil va bosqichlar (B64a-f): `docs/b64_konfiguratsiya_bazada_tahlil.md`. Ibrohim qarori 2026-12-01: V varianti, asos obyektini o'chirish TAQIQLANADI.
  - [x] B64a. `irmoq_config_layer` jadvali (ikkala baza), ko'chirish (`transfer`) qamraydi.
  - [x] B64b. Yuklash: standalone'da sxema = asos + qatlam; qatlam yuklanmasa asos bilan ochiladi (xato administratorga), "▶" dan keyin bazadagi sxema versiyasi yangilanadi.
  - [x] B64c. Konfigurator qatlamga yozadi (`api/schemafiles.go`): asos fayli copy-on-write + `base_hash`, asos bilan bir xil mazmun - nusxa o'chadi, asos faylini o'chirish 409, qulflangan nashrda asos fayli ochilmaydi; "Система" menyusida "Конфигуратор".
  - [x] B64d. Yetkazuvchi yangilanishida ziddiyatlar ro'yxati (`base_hash` != yangi asos), "meniki / yetkazuvchiniki", farq.
  - [x] B64e. Qatlamni papkaga chiqarish va qaytarish; versiyalar tarixi qatlam uchun bazada.
  - [x] B64f. Moslik namunasi, CLAUDE.md, yakuniy hujjat; reliz 0.12.0.

### OneBase docs.html tahlili - takliflar (2026-12-01, Ibrohim tanlovi kutilmoqda)

Manba: https://onebase.ivantitov.tech/docs.html - sahifa OneBase repozitoriysidagi `docs/features.md` ni chizadi (341 imkoniyat, 7 bo'lim). IRMOQ'da bori, Rossiyaga xos (54-FZ KKT, telefoniya), muzlatilgan qarorga zid (svyortka) va 1C BSL ko'chirish vositalari olinmadi. B32 (almashuv) va B55 (tashqi kontur) OneBase'da stable - ustuvorligini oshirish mumkin. Ustuvorlik: 1 - Savdo uchun darhol foydali, 2 - keyingi, 3 - keyinroq.

- [x] B65. `[S, ustuvorlik 1]` Ro'yxat va tanlovning standart tartibi `order_by` (ma'lumotnoma, hujjat): foydalanuvchi ustunni tanlamaguncha; son ustunlari son sifatida, bo'shlari oxirida. (OneBase: Порядок списка по умолчанию — order_by)
- [x] B66. `[S, ustuvorlik 1]` Istalgan rekvizit bo'yicha noyoblik va indeks `indexes:` (masalan STIR / JShShIR takrorlanmasin), migratsiya faqat qo'shadi; takror qiymat aniq xato bilan. (OneBase: Уникальность и индексы по любому реквизиту (indexes:))
- [x] B67. `[M, ustuvorlik 1]` Yozishdan oldingi tekshiruv skripti (`before_write`, ma'lumotnoma va hujjat, `reject()` bilan) va o'tkazishdan oldin foydalanuvchiga savol (tasdiqlash oynasi). (OneBase: Серверные события записи формы; Вопрос пользователю перед проведением документа)
- [x] B68. `[M, ustuvorlik 1]` Ofisda bir nechta kompyuter: Launcher'da bazani lokal tarmoqqa ochish (login majburiy), Windows xizmati sifatida o'rnatish, `/healthz`. (OneBase: Лаунчер: открыть базу в локальную сеть; Установка как службы Windows; /healthz)
- [x] B69. `[M, ustuvorlik 1]` Rasm maydoni (`type: image`, tovar rasmi, ro'yxatda kichik rasm) va formatlangan matn maydoni. (OneBase: Поле-картинка (image); RichText-поле)
- [x] B70. `[M, ustuvorlik 1]` Bo'ysunuvchi ma'lumotnomalar (`owner:`, masalan kontragent shartnomalari): tanlovda faqat egasiniki, egasi o'chirilsa tekshiruv. (OneBase: Подчинённые справочники)
- [x] B71. `[M, ustuvorlik 2]` Hujjat bosqichlari marshruti: ruxsat etilgan o'tishlar grafigi, rol bo'yicha ruxsat, "qayerda qotib qoldi" hisoboti (hozir `states` grafsiz). (OneBase: Этапы объекта: маршрут, гарантия переходов)
- [x] B72. `[M, ustuvorlik 2]` Jonli ro'yxat va bildirishnomalar (server -> brauzer, SSE): boshqa foydalanuvchi o'zgartirsa ro'yxat F5 siz yangilanadi; skriptdan xabar. (OneBase: Живой список; Уведомления в реальном времени)
- [x] B73. `[M, ustuvorlik 2]` Email (SMTP) va webhook xabarnomalari outbox orqali (kafolatlangan yetkazish, qayta urinish; PATTERNS 4-taklif). (OneBase: Email-уведомления (SMTP); Webhook-уведомления) **Bajarildi 2026-12-12:** webhook - outbox HTTP manzillari (0.24); pochta - `outbox.email(manzil, {to, cc, subject, text, key})`, manzil URL `smtp://`/`smtps://`, sarlavhalar Password va From (`api/outbox_mail.go`).
- [x] B74. `[L, ustuvorlik 2]` Platformani yangilash: Launcher'da tugma, kanallar (stable/build), imzolangan reliz, oflayn yangilash bitta buyruq bilan. (OneBase: Обновление платформы: кнопка в лаунчере; Подпись обновлений; Offline-обновление)
- [x] B75. `[M, ustuvorlik 2]` Fon rejimida hisobot eksporti (katta hisobot - navbat, tayyor bo'lgach yuklab olish), "Mening eksportlarim". (OneBase: Фоновые выгрузки отчётов; Мои выгрузки отчётов) **Bajarildi 2026-12-12:** `POST /reports/{nom}/export` -> fon işi (kind export), fayl xotirada 24 soat, `GET /background/{id}/file`; hisobotda "Excel (в фоне)", "Система -> Мои выгрузки".
- [x] B76. `[L, ustuvorlik 2]` Bosma shakl maketining vizual muharriri, nostandart sahifa o'lchami va ko'p sahifali shakl, server tomonida PDF. (OneBase: Визуальный редактор макетов печатных форм; Нестандартный размер страницы; Выгрузка отчёта в PDF)
- [x] B77. `[M, ustuvorlik 2]` Zaxirani tekshirish (nusxadan tiklab ko'rish, butunlik) va S3 ga (ofisdan tashqari) zaxira. (OneBase: Проверка восстановления резервной копии SQLite; Бэкап в S3)
- [x] B78. `[M, ustuvorlik 2]` Konfiguratsiya testlari `irmoq test` (Tengo test skriptlari, vaqtinchalik baza) va rol/RLS testlari - hamkor o'zgarishlarini tekshirishi uchun. (OneBase: Тесты уровня конфигурации (onebase test); Тесты прав ролей)
- [x] B79. `[M, ustuvorlik 3]` Ro'yxat ko'rinishlari: daraxt (ierarxik ma'lumotnoma), plitka (rasmli tovarlar); yon tafsilot paneli. (OneBase: Режимы отображения списков; Боковая панель деталей записи)
- [x] B80. `[S, ustuvorlik 3]` Konfiguratsiya bo'yicha foydalanuvchi qo'llanmasi: obyekt va formalarga yordam matni (4 tilda), "?" tugmasi. (OneBase: Пользовательская справка конфигурации)
- [x] B81. `[M, ustuvorlik 3]` Shaxsiy menyu sozlamasi (sevimlilar, tartib, yashirish) va administrator umumiy sozlamasi. (OneBase: Личная настройка навигации; Общая настройка навигации)
- [x] B82. `[M, ustuvorlik 3]` Tengo'da HTTP mijoz (sandbox: ruxsat etilgan manzillar ro'yxati, vaqt chegarasi) - INN bo'yicha rekvizit, Telegram, tashqi servislar. Alohida xavfsizlik qarori (§10.3). (OneBase: HTTP-клиент в DSL; Сетевой предохранитель)
- [x] B83. `[S, ustuvorlik 3]` Linux va ARM (Raspberry, mini-PK) yig'malari reliz skriptida. (OneBase: Сборки под ARM) **Bajarildi 2026-12-12:** `irmoq-linux-amd64/arm64` relizda, `scripts/install-linux.sh`, Termux uçun DNS/sertifikat (`internal/netfix`), tunnel/proksi orqali so'rov "shu kompyuterdan" emas (`viaProxy`); docs/LINUX.md.
- [x] B84. `[M, ustuvorlik 2]` SI chatdan hujjat qoralamasi yaratish va bo'limlarga o'tish (foydalanuvchi tasdig'i bilan; B33 keyingi qadami). (OneBase: Действия из ИИ-чата: создание документов и переходы) **Bajarilgan (0.29, 2026-12-08; belgi 2026-12-12 da tuzatildi):** `create_draft` asbobi - qoralama amal sifatida saqlanadi, foydalanuvçi "Tasdiqlaş" bilan yozadi (`api/ai_actions.go`, AGENTS.md 49); javobdagi `#/document/...` havolalari - bölimlarga ötiş (`api/ai.go`).
- [x] B85. `[S]` Dastur va oyna nomi (2026-12-16): "Настройки -> Название программы и окна" (`#/branding`, administrator, `settings/shared/ui/branding`) - oyna sarlavhasi (standarti `IrmoqDev`), yuqoridagi dastur nomi yoki uni yaşiriş; WebView2 oynasida sarlavha `irmoqSetWindowTitle` orqali.
- [x] B86. `[S]` WebView2 yöq kompyuter (mijoz insidenti, Edge 92, 2026-12-16): dastur oynasiz fonda qolmaydi - Edge ilova oynasi 15 soniyada sahifani so'ramasa (`api.Server.UIOpened`) WebView2 taklif qilinadi va öz oynasi oçiladi, bo'lmasa yöriqnoma xabari bilan dastur yopiladi (`standalone/appwindow_check.go`).
- [x] B87. `[S]` Hujjat faqat boşqa hujjat asosida (OneBase `interactive_create`, 2026-12-17): `interactive_create: false`, rolda `create` amali, saqlaşda asos belgisi tekşiriladi (403 `create_from_base`).
- [x] B88. `[S]` Muddat maydoni (OneBase "Поле-срок с подсветкой", 2026-12-17): `deadline_warn: 30 | 2h | 3d` - formada va ro'yxatda sariq / qizil.
- [x] B90. `[M]` Kiruvçi poçta POP3/IMAP (OneBase `ПолучитьПисьма`, 2026-12-18): `app.yaml mailboxes`, "Настройки -> Почтовые ящики", skriptda `mail.receive`; xatlar öçirilmaydi (AGENTS.md 55).
- [x] B91. `[M]` Röyxat va hisobotni отбор bilan oçiş (OneBase "Открыть список с отбором", 2026-12-18): manzilda отбор, formada `related:` ("Перейти"), skriptda `link.*`, işlovda `open_*`, `notify` havolasi (AGENTS.md 56).
- [x] B89. `[M]` Qidiruv maydonlari (OneBase `search_fields`, 2026-12-17): qidiruv tabel qismi böyiça ham (`qism.maydon`), global qidiruvda ham; `storage.OpChildContains`.

- [x] B18. `[S: Sonnet, Opus, Fable]` (12:00 dan keyin) versiya MINOR, CHANGELOG, teg, BITTA push (AI qatorlarisiz), Savdo.exe, yakuniy hisobot (HTML yangilanadi).

## 6. Holat 2026-12-20 (IRMOQ 0.54.0)

- Reja böyiça 93 banddan 89 tasi bajarilgan. Oçiq 4 tasi - hammasi Ibrohim qarorini kutadi:
  - B41 va B46 - litsenziya (pullik nashr kaliti, kompyuterga bog'lanadigan oflayn litsenziya va yillik obuna);
  - B45 - Savdo bulut varianti (köp mijoz bazasi, tariflar) - keyinga qoldirilgan;
  - B49 - NSFO joriy etiş (dizayn tayyor, 17-25 soat) - keyinga qoldirilgan.
- 3-bölimdan faqat O5 ning bitta qismi qoldi: "asosida kiritiş" bilan to'ldirilgan formada `on_change` avtomatik
  işlamaydi - qaror kerak (şunday qoldiriş yoki UI'da bir marta işga tuşiriş).
- 0.43.0 (2026-12-16): B55 taşqi kontur (`#/ext-files`), B56 Konfiguratorda SI yordamçi; Savdo 1.6.0 - B58 valyuta hisobi.
- 0.44.0 (2026-12-16, parallel sessiya): hisobni maʼlumotnomada tanlaş (`choice_filter in_hierarchy`, `query.account`),
  `packages/period_close`.
- 0.45.0 (2026-12-18): B85 dastur va oyna nomi, B86 WebView2 yöq kompyuter, B87 `interactive_create`, B88 `deadline_warn`,
  B89 `search_fields`. Insident: avval şu işlar 0.44.0 deb lokal reliz qilingan, lekin GitHub'da v0.44.0 allaqaçon
  boşqa mazmun bilan bor edi - push'dan oldin `git fetch` va teglarni tekşiriş şart.
- 0.46.0 (2026-12-18): tahminiy matn soliştiriş (`text_distance`, `text_similarity`), B90 kiruvçi poçta POP3/IMAP
  (`mail.receive`).
- 0.47.0 (2026-12-18): B91 röyxat va hisobotni отбор bilan oçiş (`related:`, `link.*`, `open_*`).
- 0.47.1 (2026-12-19): tekşiruv topilmalari (migratsiya, ötkaziş versiyasi, olib taşlangan maydon ustuni).
- 0.48.0 (2026-12-19): bekor qiliş şarti `(period, id)` tartibida, `non_negative`; Savdo 1.8.0.
- 0.49.0 (2026-12-19): `non_negative: {unless: <bool konstanta>}` - qoldiq nazoratini dastur sozlamasiga bog'laş
  (Savdo'da ataylab yöq - FIFO).
- 0.50.0 (2026-12-20): standalone registr tuzilmasini qatʼiy tekşiradi (tekşiruv H3), rad etilgan oçiş saqlaş
  formatini yangilamaydi (H7).
- 0.51.0 (2026-12-20): hujjatga keyin `numbering:` qöşiş SQLite'da (H4), enum qiymatlari va holatlar migratsiyasi (H6),
  moslaştiriş xato bersa saqlaş formati avtomatik tiklanadi.
- 0.52.0 (2026-12-20): maʼlumotnoma va hujjat maydonida decimal aniqligi özgarişi migratsiyasi (H8).
- 0.53.0 (2026-12-20): almaşuv xabarini qabul qiliş atomik (kompensatsiya, versiya bilan yoziş).
- 0.54.0 (2026-12-20): tekşiruv hisobotlarining örtaça bandlari - ötkaziş/bekor qilişda taqiqlaş sanasi tranzaksiya
  içida, mapping va qayta hisoblaş natijalari bekor qilişda öçiriladi, migratsiyada bool, field-id, NULL, VARCHAR,
  olib taşlangan ustun va qayta nomlangan jadval holatlari.
- Maʼlum: `irmoq-build` `packages:` ni qöşmaydi - bunday konfiguratsiya `irmoq pack` bilan yiğiladi.
- Ildizdagi `ROADMAP.md` 2026-10-02 holatida qolgan; joriy holat - şu fayl va `CHANGELOG.md`.

## Jurnal

| Vaqt | Band | Natija |
|---|---|---|
| 04:20 | reja | shu fayl |
| 04:21 | B0 | `localTime()` — created_at/audit mahalliy vaqtda; brauzerda tasdiqlandi (04:03 o'rniga avval 23:03 edi) |
| 04:27 | B2a | `storage.OpContains` (PG strpos/lower, SQLite instr/irm_lower), API `?q=` (barcha matn maydonlari), tanlov maydoni va "Показать все" server qidiruvi, nom keshi; hujjat formasi ma'lumotnomalarni to'liq yuklamaydi. Qoldi: ro'yxat jadvallari (preloadRefs) hamon to'liq yuklaydi — O2b |
| 04:33 | B2 | `storage.SettingsStore` (irmoq_settings, kerak bo'lganda yaratiladi), `CheckPeriodLock`; posting.Post, document.Unpost (bekor qilish/o'chirishga belgilash), davriy ma'lumot registri; API `GET/PUT /settings/lock-date` (yozish — admin), 409 `period_locked`, UI "Tizim" -> sana sahifasi; testlar ikkala bazada |
| 04:40 | B1 | `autobackup` paketi (Runner: jadval, rotatsiya, holat; ForSQLite — VACUUM INTO + auth fayli, ForPostgres — pg_dump), `kind: app` -> `backup: {enabled, every, keep_last, directory}`, API `GET/POST /backups` (admin), UI "Tizim -> Резервные копии"; Savdo'da yoqildi (24h, 14 ta). Yo'lakay: SQLite audit tartibi beqarorligi (UUIDv4 id) -> UUIDv7 |
| 04:43 | B3 | `internal/xlsx` (tashqi bog'liqliksiz, son formati shkala bo'yicha, qotirilgan sarlavha), `GET /reports/{n}?format=xlsx&lang=` (o'sha handler natijasidan: ruxsat/RLS bir xil; havola nom bilan, "Итого"), UI "Скачать Excel" (token bilan fetch); openpyxl ogohlantirishsiz ochdi |
| 04:52 | B4 | `GET/PUT /settings/user/{report|list|menu}/{nom}` (kalit loginga bog'liq, har kim o'zinikini; <=32 KB JSON), UI "⚙ Настройки": ustunlarni yashirish/tartib, filtr qiymatlarini saqlash, "Сбросить"; CSV va Excel ham shu ustunlar bilan (`columns=`). Guruhlashni o'zgartirish — O8 |
| 04:55 | B5 | Registr manbali guruhlangan hisobotda qator -> shu guruh o'lchovlari bo'yicha registr harakatlari oynasi (hujjat havolalari raqam bilan, 200 tagacha); havola bosilsa oyna yopiladi. So'rov hisobotlarida drill-down yo'q |
| 05:00 | B6 | API tokenlar (`irmq_<id>_<maxfiy>`, auth.json'da SHA-256, constant-time; foydalanuvchi rollari/RLS bilan; bloklansa ishlamaydi), `GET/POST/DELETE /tokens` (admin), UI foydalanuvchilar sahifasida; `GET /openapi.json` (sxemadan, openapi-spec-validator: VALID) |
| 05:04 | B7 | `slog` so'rov logi (metod, marshrut naqshi, status, ms; 4xx warn, 5xx error; so'rov parametrlari yozilmaydi), `GET /metrics` (admin; Prometheus: so'rovlar soni, davomiylik gistogrammasi, versiya, uptime, goroutine, heap), `redact()` (API token, password=), pg_dump xato matni maskalanadi |
| 05:15 | B8 | `kind: http_service` (`/hs/<Servis>/<yo'l>`, `{param}`, aniq bo'lak ustun, 404/405), Tengo: `request`, `respond`, `query`, `constants`, `catalogs/documents.X.add` (bufer -> bitta tranzaksiya, `document.CreateTx`), JSON kasr son matn sifatida (float yo'q); rol `http_services`, RLS'li foydalanuvchiga 403; OpenAPI'da yo'llar; Savdo: `Shop` (qoldiq SKU bo'yicha, buyurtma qabul qilish) + `ShopBot` roli. Hujjatni servisdan o'tkazish — yo'q (menejer o'tkazadi) |
| 05:17 | O7, O2b, O6 | transfer `irmoq_settings`ni ko'chiradi (`storage.SettingsLister`); API `?ids=` (<=1000 UUID), UI `preloadRefs(fields, rows)` — ro'yxat/jurnal/registr/hisobot/hujjat harakatlari faqat ko'rinayotgan id'lar nomini so'raydi (brauzerda: 2 ta kichik so'rov); jurnal sahifalanadi (200 cheklov olib tashlandi, 58 hujjat = 50 + 8); diagramma yorlig'ida kasr nollari kesiladi ("30,000" -> "30"). Shop servisi haqiqiy serverda 56 buyurtma yaratdi |
| 05:21 | O5 | `optional` endi decimal/int/timestamp/enum/havola uchun (bo'sh — NULL, ustun NULL qabul qiladi; string — ""; bool/ПВХ — rad); `default_constant` ma'lumotnoma formasida; ПВР formulalari va mapping skriptlarida `import("modul")` (`EvaluateCalculationWith`, `TranslateEntryWith`); tabel qismi nomi skript global'i (`period`, `header`, ...) bilan to'qnashsa yuklash xatosi. `on_change` asosida kiritishda ATAYLAB ishga tushmaydi (1C'da ham to'ldirish ПриИзменении chaqirmaydi) |
| 05:26 | O8 | Hisobotda ish vaqtidagi guruhlash: `ReportDef.Regroup` (YAML qoidalari bilan bir xil tekshiruv, asl hisobot o'zgarmaydi; tartib/format/diagramma yangi ustunlarda bo'lmasa tashlanadi), API `_group=a,period:month&_totals=q` (Excel ham), `/metadata` `group_by`/`totals`/`measures`; UI sozlash panelida guruhlash (sana uchun kun/oy/yil) va ko'rsatkichlar, foydalanuvchi sozlamasida saqlanadi; brauzerda tasdiqlandi. Registr manbasidagi `period`/`movement_kind` sinonimli |
| 05:29 | S1, S2 | Savdo: `OrderClosing` (Buyurtmani yopish, asosida kiritish) — jo'natilmagan qoldiq va rezerv chiqim, bekor qilinsa qaytadi; `Returnable` registri (sotuv x tovar: miqdor, tannarx) — qaytarish qulf + Smart Retry bilan tekshiriladi, bir tovar bir necha qatorda yig'iladi, oxirgi qaytarish qolgan tannarxni to'liq oladi; qaytarishi bor sotuvni bekor qilib bo'lmaydi. Platforma: `convertFieldValue` ixtiyoriy maydonga bo'sh qiymatni qabul qiladi (fill.header.set xatosi) |
| 05:35 | S3 | Platforma: `balances.<R>.get(dims, sana)` (1C `Остатки(МоментВремени)`) — `ScriptContext.BalancesAt`, posting `readAt`: kalit qulflanadi va tranzaksiya ichida o'sha sana bilan qayta o'qiladi (Smart Retry). Savdo: inventarizatsiya hisob qoldig'ini hujjat sanasidan oladi (test: keyingi kirim orqa sanadagi inventarizatsiyada kamomad bermaydi) |
| 05:42 | S4 (P6) | Ketma-ketlikni tiklash (1C "Восстановление последовательности"): orqa sana bilan o'tkazishda qoldiq registri/buxgalteriyada keyingi harakat bo'lsa `sequence_from` belgilanadi; `POST /api/v1/repost {from?, continue?}` (admin) — sanadan keyingi hujjatlar teskari bekor qilinadi va xronologik qayta o'tkaziladi (hujjat sanasi — harakatlaridagi eng erta `period`); navbat `irmoq_settings`da, xatoda to'xtaydi, tuzatilgach davom; UI "Восстановление последовательности" sahifasi va admin uchun ogohlantirish. Test: orqa sanali arzon kirim -> sotuv tannarxi 300 -> 240; orqa sanali ortiqcha sotuv -> to'xtaydi, tuzatib davom. Brauzerda tasdiqlandi |
| 05:49 | Savdo 7 (P4) | Excel/CSV import: `internal/xlsx.Read` (tashqi kutubxonasiz; sharedStrings, inline, bool, sana uslublari -> YYYY-MM-DD, son matni o'zgarmaydi) va `ReadCSV` (`;`/`,`, BOM); API `POST /import/parse`, `POST /catalogs/{n}/import {rows, key?, dry_run?}` (hammasi yoki hech narsa, qator xatolari ro'yxati, key bo'yicha takrorlarni o'tkazish), `POST /documents/{n}/import-rows` (saqlanmaydi); havolalar id/nom/matn maydoni (SKU, STIR) bo'yicha, noaniqlik — xato; son "1 234,50" -> "1234.50" (float yo'q). UI: ma'lumotnomada "Загрузить из Excel" (moslash, tekshirish, yuklash), hujjat tabel qismida "Загрузить из Excel". Brauzerda tasdiqlandi |
| 05:55 | СКД v2: hisoblanadigan ko'rsatkichlar | `calculated: [{name, expr, scale, synonyms}]` (`metadata/report_calc.go`: + - * / qavs, aniq decimal, nolga bo'lish — bo'sh katak; guruhlanganda faqat totals va oldingi ko'rsatkichlar), guruh va JAMI qatorida yig'indilardan (nisbat yig'ilmaydi); tartib/format/diagramma ularni ishlatadi; ish vaqtidagi variantda manbasi yo'q ko'rsatkich tushib qoladi; Konfigurator saqlaganda yo'qolmaydi. Savdo: `ProfitByCustomer` (marja, rentabellik %) |
| 05:59 | СКД v2: pivot | YAML `pivot: {field, value}` va ish vaqtida `_pivot=<guruh maydoni>&_pivot_value=` (`ReportDef.WithPivot`); natija oddiy ustunlar (`pv_0..`, `pv_total`) — CSV/Excel/chop etish o'zgarishsiz; ustun sarlavhasi: ma'lumotnoma — element nomi, enum — sinonimlar, davr — "2026-01"; 60 ustundan ortiq — xato; UI sozlash panelida "Развернуть в колонки". Brauzerda tasdiqlandi |
| 06:03 | СКД v2: variantlar | Hisobotning nomlangan variantlari (foydalanuvchiniki, `settings/user/report_variants/<hisobot>`): ustunlar, guruhlash, ko'rsatkichlar, pivot va filtr qiymatlari; hisobot sahifasida variant tanlagichi, sozlash panelida "Сохранить вариант…" / "Удалить вариант"; tanlangan variant qayta ochilganda saqlanadi. Brauzerda tasdiqlandi. Umumiy (admin) variantlar — yo'q |
| 06:06 | Sahifalar: tez amallar | Dashbord vidjeti `view: actions` (OneBase "страницы" — tugmalar): `open: Document.X` (yangi hujjat), `Report.X`, `Catalog.X`, `Journal.X`, `Register.X`, `InformationRegister.X`, `Processor.X`, `Task.X`; maqsad yuklashda tekshiriladi, ruxsat etilmagan tugma ko'rinmaydi. Savdo bosh sahifasida tez amallar. Brauzerda tasdiqlandi |
| 06:15 | Import: ma'lumot registri | `POST /info-registers/{n}/import` — narxlar ro'yxati kabi: davriy registr bitta tranzaksiyada (takroriy kalit — hammasi rad etiladi, taqiqlash sanasi tekshiriladi), noperiodik — tekshiruvdan keyin UPSERT; UI "Загрузить из Excel" registr sahifasida, sana ustuni "Дата/Sana" sarlavhasiga avtomatik moslanadi. Brauzerda tasdiqlandi |
| 06:19 | Konfigurator | Hisobot konstruktorida "Вычисляемые показатели" (nom, ifoda, kasr xonalari) va "Сводная" (maydon, katakdagi ko'rsatkich) bloklari; GET/PUT `pivot` round-trip. Brauzerda tasdiqlandi (sxema nusxasida) |
| 06:23 | Forma: vkladkalar, ko'p qatorli matn | `form.groups[].page` — bir xil nomli guruhlar bitta vkladkada (bo'sh — "Основное"), Konfigurator forma dizaynerida sahifa maydoni; `multiline: true` (faqat string) — textarea. Savdo: kontragentda telefon va manzil (ixtiyoriy, `id:` bilan — mavjud bazaga ustun qo'shiladi), "Контакты" vkladkasi, hujjat izohlari ko'p qatorli. Brauzerda tasdiqlandi. Hali yo'q: vkladka nomi sinonimlari, tabel qismlarini vkladkaga qo'yish |
| 06:24 | Ro'yxat qidiruvi | Ma'lumotnoma va hujjat ro'yxatlarida qidiruv maydoni (server `?q=`: matn maydonlari va hujjat raqami; Enter bilan, sahifalash boshidan, ro'yxat kaliti bo'yicha eslab qolinadi). Brauzerda tasdiqlandi |
| 06:26 | Xavfsizlik: skript vaqti | Barcha Tengo skriptlari (o'tkazish, on_change, asosida kiritish, ishlov, ПВР formulasi, mapping) `RunContext` bilan: 60 soniya (`ScriptTimeout`), HTTP servis — 30 soniya va so'rov konteksti (mijoz uzilsa to'xtaydi). Avval cheksiz tsikl so'rovni abadiy osib qo'yardi |
| 06:29 | Tekshiruv: hajm va telefon | Import 5000 tovar — 0.22 s, takroriy import (hammasi o'tkazib yuboriladi) — 0.02 s, qidiruv 5000 ichida — 5 ms. Telefon (400px): hujjat formasi gorizontal toshib ketardi (`.layout` `1fr` min-content bo'yicha kengayardi) — `minmax(0, 1fr)`, jadval karta ichida aylantiriladi; versiya matni tor ekranda yashirildi |
| 06:31 | Umumiy hisobot variantlari | `GET/PUT /api/v1/settings/shared/report_variants/<hisobot>` (o'qish — hamma, yozish — admin); variant tanlagichida "★" bilan, admin uchun "Сохранить для всех…" va o'chirish. Brauzerda tasdiqlandi |
| 06:34 | Konfigurator daraxti | Daraxtga jurnallar, bo'limlar (subsystem) va HTTP servislar qo'shildi; "+ Новый" HTTP servis shabloni (`GET ping`) |
| 06:40 | Obyekt tarixi | 1C "История изменений": hujjat/ma'lumotnoma ustidagi muvaffaqiyatli amallar (yaratish, tahrirlash, o'tkazish, bekor qilish, belgilash, bosqich) `irmoq_events`ga (kerak bo'lganda yaratiladi), foydalanuvchi va vaqt bilan; `GET /api/v1/history/{catalog|document}/{name}/{id}` (o'qish ruxsati bilan); formada "История" oynasi; transfer ham ko'chiradi. Ikkala bazada test, brauzerda tasdiqlandi |
| 06:50 | Yangi alifbo (alfavit.uz) + 0.6.0 | Ibrohim so'rovi: alifbo harflari allaqachon yangi edi; tuzatildi — tutuq `ʼ` (U+02BC) oddiy `'` o'rniga (UI, launcher, sinonimlar), `ц` -> `s` (`-tsiya` -> `-siya`), Savdo/demo sinonimlarida eski imlo (`Iş haqi`, `Kök`, `Taʼtil`), `töldiriş`; test katalog va sxema sinonimlarini tekshiradi. Versiya 0.6.0, CHANGELOG, teg, push |
| 06:53 | B10 | Hujjat formasida "Скопировать": yangi hujjat formasi shu sarlavha va qatorlar bilan (tizim maydonlari, raqam ko'chirilmaydi; o'tkazilmagan) — `state.prefill` orqali. Brauzerda: nusxa KIR-2026-000002 bo'lib saqlandi |
| 06:53 | B11 | API ro'yxatlarida umumiy oraliq filtri `maydon__from`/`maydon__to` (sana, butun son; boshqa turda 400), hujjatlarda `created_at`; UI hujjatlar ro'yxatida filtr paneli: holat, yaratilgan sana oralig'i, birinchi havola maydoni (kontragent), "Сбросить отбор". Ikkala bazada test, brauzerda tasdiqlandi |
| 06:58 | B12 | Hujjatlar ro'yxatida belgilash ustuni (hammasi/bittadan) va panel: "Провести выбранные" (tanlangan o'tkazish sanasi bilan), "Отменить проведение"; ketma-ket, natija har biri bo'yicha (xatolar ro'yxati). Jadval qatoridagi belgi/tugma bosilganda forma ochilmaydi. Brauzerda: 2 ta tanlangan — 1 o'tdi, 1 "Документ уже проведён" |
| 06:58 | B13 | GitHub kirishi tasdiqlandi: main (9c11ac3) va `v0.6.0` tegi yuklandi; commit'larda AI qatorlari yo'q |
| 07:11 | B14 | Tabel qismi pastida "Итого": son ustunlari yig'indisi aniq (BigInt `decSum`), kiritilgan matndan ("1 234,5" ham), narx/kurs/foiz ustunlari yig'ilmaydi; `on_change` o'rnatgan qiymat ham hisobga olinadi (`setInputValue` `input` hodisasini yuboradi, `change` emas). Brauzerda: 3x2.50 + 2x1 -> miqdor 5,000, summa 9,50 |
| 07:15 | B15 | Hujjat, ma'lumotnoma va topshiriq formasida maydonlar surati (havola nomlari yuklangach); havola/menyu/orqaga o'tishda farq bo'lsa "Данные были изменены…" tasdig'i, bekor qilinsa sahifada qoladi; brauzer yopilganda ham; dastur o'tishlari (saqlagandan keyin) tekshirilmaydi. Ctrl+S — saqlash, Ctrl+Enter — saqlash va o'tkazish (`data-hotkey`). Brauzerda tasdiqlandi |
| 07:20 | B16 | `hierarchical: true` (ma'lumotnoma): implicit `parent` (shu ma'lumotnomadagi guruh, choice_filter is_group=true) va `is_group` (berilmasa false — API, import, ishlov skripti); server `parent` faqat guruh va aylanasiz ekanini tekshiradi; `/metadata` `hierarchical`. UI: ro'yxatda yo'l-ko'rsatkich va ichki guruhlar, 📁 qatori bosilsa ichiga kiradi (✎ — tahrirlash), guruh ichida yangi element shu guruhga; tanlov maydonlari serverda toraytiriladi (`choice_filter` qiymatlari, guruhlar chiqmaydi). Savdo: Items ierarxik. Ikkala bazada test, brauzerda tasdiqlandi. Cheklov: guruh yaratishda ham majburiy rekvizitlar (masalan birlik) talab qilinadi |
| 07:26 | B17 | Dashbordda `refresh: N` (10..3600 s): sahifa ochiq va oyna ko'rinib turganda vidjetlar qayta yuklanadi (faqat oxirgi ochilgan dashbord taymeri). Savdo bosh sahifasi — 300 s. Brauzerda (10 s bilan): 23 s ichida 3 ta so'rov |
| 07:27 | B19 | Ierarxik ma'lumotnomada nom maydonidan (`CatalogLabelField`) boshqa majburiy rekvizitlar `GroupOptional`: bazada bo'sh qabul qilinadi, guruhda bo'sh qolishi mumkin (API, import, ishlov skripti, forma "Это группа" belgilansa), element uchun API hamon talab qiladi. Brauzerda: "Oziq-ovqat" guruhi faqat nom bilan saqlandi. Mavjud bazadagi NOT NULL ustunlar avtomatik bo'shatilmaydi |
| 07:28 | B20 | Hisobot filtrida "Сегодня / Этот месяц / Этот год": so'rov hisobotida From/MonthStart va To/NextMonthStart (keyingi davr boshi, kirmaydi), manbali hisobotda `__from`/`__to` (kun oxiri 23:59:59 kiradi); bosilganda hisobot darhol yuklanadi. Brauzerda so'rov parametrlari tekshirildi |
| 07:35 | B21 | Ro'yxatlarni Excel'ga yuklash: `GET /catalogs/{n}` va `/documents/{n}` `?format=xlsx&lang=` — joriy filtr/qidiruv/guruh bilan, sahifalashsiz; havola nomi, enum sinonimi, decimal son; yashirin maydonlar chiqmaydi. UI: ro'yxat sarlavhasida "Excel" tugmasi. Testlar SQLite + PostgreSQL, brauzerda yuklab olish tekshirildi |
| 07:36 | B22 | Tabel qismida klaviatura (1C kabi): Insert — yangi qator oxiriga va birinchi katakka fokus, Ctrl+Delete — joriy qatorni o'chirish (fokus keyingi/oldingi qatorning shu ustuniga); "Qator qo'shish" tugmasi ham fokusni yangi qatorga beradi. Brauzerda tekshirildi |
| 07:46 | B23 | `list_totals: [qism.maydon]` (faqat tabel qismining decimal maydoni, Link'da tekshiriladi): hujjatlar ro'yxati javobida `_totals` (aniq decimal, maydon shkalasida, qatorsiz — nol), `/metadata` va Excel'da ustun; UI'da "Сумма" ustuni va pastda "Итого" (bir necha sahifa bo'lsa "Итого на странице"). Savdo: Purchase, Sale, CustomerOrder, SupplierOrder. Testlar SQLite + PostgreSQL (0.10+0.20 = 0.30), brauzerda tekshirildi |
| 07:47 | B24 | Ro'yxat sahifasida "Строк на странице": 20 / 50 / 100 (brauzerda `irmoq_page_size`, barcha ro'yxatlar uchun; o'zgarganda sahifalar boshidan). Tanlov 20 dan ko'p qator bo'lsa bir sahifali ro'yxatda ham ko'rinadi. Brauzerda: 25 qator -> 20 tanlansa 20, qayta yuklagandan keyin ham 20 |
| 07:52 | B34, B35 | Zamonaviy mavzu (IRMOQ'ning o'zi, OneBase/Zavod nusxasi emas): yorug' yuqori panel va chap menyu, indigo urg'u, gradient belgi, 14px radiusli kartalar va yumshoq soya, KPI kartalarida rangli chiziq, jadval sarlavhasi, fokus halqasi; qorong'i rejim tokenlari. Masştab: `zoom` 70-200%, "− 100% +" va Ctrl+=/-/0, `irmoq_zoom`; tanlov ro'yxati joyi masştabga bo'linadi. Brauzerda 100% va 125% da tekshirildi |
| 07:58 | B37 | API `?sort=maydon&order=asc|desc` (matn, butun son, sana, enum, bool; decimal va havola — 400), ro'yxatning o'z tartibi oldidan qo'yiladi; SQLite'da matn ustuni `irm_lower` bilan (registrga sezgir emas, kirill ham — PostgreSQL bilan bir xil natija; texnik ustunlar indeks bilan). UI: ma'lumotnoma va hujjatlar ro'yxatida sarlavha bosilsa ↑/↓/↕, ro'yxat kaliti bo'yicha eslab qolinadi. Testlar SQLite + PostgreSQL; to'liq storage/api/metadata testlari o'tdi |
| 08:09 | B36 | Global qidiruv paneli (Ctrl+K / Cmd+K va yuqori paneldagi tugma): menyu obyektlari brauzerda (nom va identifikator bo'yicha qism-satr, <= 8), ma'lumotnoma elementlari va raqamli hujjatlar serverda (`?q=`, har tur uchun limit=3, 250 ms kechiktirish, eskirgan javoblar tashlanadi, Promise.allSettled). ArrowUp/Down, Enter, Esc, tashqariga bosish; ochish `location.hash` orqali (saqlanmagan o'zgarishlar himoyasi ishlaydi). 4 katalogga `search.*` kalitlari. Brauzerda 100% va 125% da tekshirildi, konsolda xato yo'q |
| 08:15 | B38 | `GET /documents/{n}/counts` -> {total, posted, draft, deleted}: ro'yxat bilan umumiy `documentListQuery` (q, sana, havola filtrlari) va qator ruxsati (RLS); posted/sahifalash/tartib/include_deleted e'tiborga olinmaydi. `storage.Engine.Count` (PostgreSQL + SQLite, Limit/Offset/OrderBy hisobga olinmaydi). Ro'yxat API'ga `only_deleted=true` (faqat belgilanganlar). UI: ro'yxat ustida Hammasi / O'tkazilgan / Qoralama / Belgilangan kartochkalari (ro'yxat bilan parallel, xatoda chizilmaydi), faol kartochka ajratiladi, bosilsa `state.listF` filtri o'rnatiladi; 4 katalogga `doc.count_*` kalitlari. Testlar SQLite + PostgreSQL (counts, only_deleted, Count). Brauzerda sonlar va filtr tekshirildi, konsolda xato yo'q |
| 08:22 | B25 | Ro'yxat ustunlari sozlamasi: ma'lumotnoma va hujjatlar ro'yxatida "⚙" tugmasi (Excel yonida) - dialogda ustun belgisi, ↑/↓ tartib, Asliga qaytarish / Bekor / Saqlash (hammasi yashirilsa Saqlash o'chiriladi). Sozlama `settings/user/list/<kind>.<nom>` ({order, hidden}), xotirada keshlanadi, xatoda jim standart. Ustun kaliti: maydon nomi yoki number/posted/state/created_at/jami kaliti; belgilash katagi, guruh belgisi, tahrir va o'chirish belgisi ustunlari sozlanmaydi. Yangi maydon oxirida ko'rinadi, yo'qolgan kalitlar e'tiborsiz. Excel: `columns=k1,k2` (`listExportRequest` uni JSON ro'yxatda ham olib tashlaydi - 400 yo'q; `pickListCols` tartib va filtr). Saralash, jami qatori, hisoblagichlar saqlandi. 4 katalogga `list.cols_*` kalitlari. Testlar SQLite + PostgreSQL. Brauzerda 100% va 125% da, qayta yuklashdan keyin saqlanishi, Excel sarlavhalari tekshirildi, konsolda xato yo'q |
| 08:35 | B26 | Ochiq sahifalar yorliqlari: `main` tepasida ingichka panel (sticky emas, 34px, tor oynada gorizontal aylantiriladi), har yorliqda sarlavha (h1, <= 32 belgi) va ×. Eng ko'pi 6 ta, 7-chisida eng kam ishlatilgani tushadi, takroriy ochish dublikat qo'shmaydi; bosh sahifa va bosma ko'rinish yorliqsiz, xato sahifa qo'shilmaydi. Yorliq oddiy havola (`location.hash`) - saqlanmagan o'zgarishlar himoyasi ishlaydi. Faol yorliqni yopish oldingi yorliqqa (yo'q bo'lsa bosh sahifaga) o'tkazadi, ro'yxatdan olish o'tish muvaffaqiyatli bo'lgach (`pendingTabClose`). Ro'yxat `localStorage` `irmoq_open_tabs` ichida location.host bo'yicha. 4 katalogga `tabs.close`. Brauzerda 100% va 125% (520px) da tekshirildi, konsolda xato yo'q |
| 08:38 | B27 | Mavzu tanlovi: yuqori panelda (masshtab yonida) tugma - tizimdagidek / yorugʼ / qorongʼi (monitor / quyosh / oy ikonkalari, ICONS), `localStorage` `irmoq_theme`; majburiy mavzu `html[data-theme]`, tizimdagidekda atribut olib tashlanadi, `applyTheme()` birinchi chizishdan oldin. CSS: qorongʼi tokenlar `@media (prefers-color-scheme: dark) { :root:not([data-theme="light"]) }` va `:root[data-theme="dark"]` ikki blokda (asosiy va zamonaviy B34), ogohlantirish ranglari `--warn-bg/--warn-text` tokeniga chiqarildi (3 ta alohida media blok oʼchirildi), `color-scheme` mavzuga ergashadi. Konfigurator sahifasida qorongʼi qoidalar yoʼq - tegilmadi. 4 katalogga `theme.system/light/dark`. Brauzerda: tizim yorugʼ/qorongʼi emulyatsiyasiga ergashadi, majburiy yorugʼ qorongʼi tizimda yorugʼ qoladi va aksincha, qayta yuklashdan keyin saqlanadi, konsolda xato yoʼq |
| 08:38 | B40 | `kind: document_extension` (metadata/extension.go: extends, post_registers/post_ledgers/post_info_registers, script_inline; Link oldidan hujjatga ulanadi, nom tartibida), posting'da asos skriptdan keyin bajariladi va `doc_movements` global'ini oladi (businesslogic/extension.go, decimal - Decimal). Sxema qatlamlari: `metadata.OverlayFS`, `LoadDirs`, irmoqapi va irmoq-build `-overlay` (qatlam rejimida Konfigurator o'chiriladi). Standalone migratsiyadan keyin hisoblar rejasi seed qilinadi. configs/savdo-boshqaruv: BHMS 21 rejasi (2910, 4010, 5010, 5110, 6010, 9020, 9040, 9120, 9390, 9430), Management registri, 9 hujjat kengaytmasi (Purchase, Sale, CustomerReturn, WriteOff, Inventory, Transfer, CashIn, CashOut, CashTransfer), bo'lim va 2 hisobot. Testlar: SQLite + PostgreSQL to'liq zanjir (qoldiqlar, ikki tomonlama yozuv yig'indisi nol, 2910 = Batches summasi, Unpost provodkalarni o'chiradi), Standart bazadan Boshqaruv nashriga o'tish (ma'lumot saqlanadi), metadata xatolari va qatlam almashtirish. AGENTS.md 17-qoida |
| 08:46 | B31 | Diagramma turlari: hisobot `chart.type` endi bar/line/pie (metadata/report.go validatsiyasi, testlar). UI: lineChart (polyline, nuqtalar, setka, X belgilari siyraklashadi va qiyshayadi), pieChart (halqa + legenda: belgi/qiymat/foiz, 30 dan ortiq bo`lak "Boşqalar"ga decSum bilan aniq yig`iladi, musbat bo`lmagan bo`lak chizilmaydi, legendada xira), kategorik palitra `--chart-0..7` (yorug` va qorong`i). Konfigurator hisobot konstruktorida tur tanlagichi. Savdo: SalesByMonth - line, TopCustomers - pie. i18n 4 katalogda. Brauzerda (yorug`/qorong`i, 125
| 08:46 | B31 | Diagramma turlari: hisobot `chart.type` endi bar/line/pie (metadata/report.go validatsiyasi, testlar). UI: lineChart (polyline, nuqtalar, setka, X belgilari siyraklashadi va qiyshayadi), pieChart (halqa + legenda: belgi/qiymat/foiz; 30 dan ortiq bo'lak "Boşqalar"ga decSum bilan aniq yig'iladi, musbat bo'lmagan bo'lak chizilmaydi, legendada xira), kategorik palitra `--chart-0..7` (yorug' va qorong'i). Konfigurator hisobot konstruktorida tur tanlagichi. Savdo: SalesByMonth - line, TopCustomers - pie. i18n 4 katalogda. Brauzerda (yorug'/qorong'i, 125%) tekshirildi. |
| 08:53 | B42 | Savdo QQS: konstantalar `tax_regime` (turnover / simplified_vat / general_vat, standart turnover), `vat_rate` 12, `simplified_vat_rate` 6, `turnover_tax_rate` 4 (SK 258, 467-moddalar, PF-100; qonun o'zgarsa - konstanta); Items `vat_rate` (bo'sh - konstanta, 0 - QQSsiz); Sale/Purchase/CustomerReturn/CustomerOrder/SupplierOrder qatorlarida `vat_rate`, `vat_amount` (summa QQS bilan; on_change hisoblaydi, pricing.tengo `vat_fields`); `VatTurnover` registri (output/input). Umumiy rejimda kirim tannarxi QQSsiz va input QQS; QQS to'lovchida tushum QQSsiz va output QQS; aylanma rejimida QQSli sotuv rad etiladi; qaytarish output'ni kamaytiradi. Asosida kiritishda QQS ko'chiriladi/hisoblanadi. Hisobot "НДС по месяцам", bosma shakllarda QQS jami. Boshqaruv nashri: 4410 (QQS hisobga), 6410 (QQS to'lashga) provodkalari. Testlar SQLite + PostgreSQL (umumiy rejim, 0% tovar, qaytarish, aylanma rejimida rad, Boshqaruvda ikki tomonlama yozuv), brauzerda konstantalar va sotuv formasi |
| 08:59 | B44 | "Dastur haqida" oynasi: `kind: app` ga vendor/version/copyright/website/edition, yangi `kind: app_edition` (nashr qatlami nashr nomi va relizni almashtiradi; metadata/appabout.go + testlar). /metadata -> `about` (platforma, sxema, backend, SQLite fayl yo'li faqat admin uchun; Server.Backend/DBPath). UI: Tizim menyusida "О программе" (hamma uchun), modal oyna, yuqori paneldagi sarlavhada konfiguratsiya versiyasi; 4 til katalogi. configs/savdo: FINSOFT XK 1.0.0 Standart; savdo-boshqaruv: app_edition. Brauzerda ru va uz-Cyrl tekshirildi. |
| 09:10 | B44+ | Ishlab chiqaruvchi logotipi: app.yaml `logo:` va `icon:` (sxema ichidagi nisbiy .svg/.png, yuklashda fayl mavjudligi tekshiriladi), `GET /api/v1/app/logo|icon` (faqat e'lon qilingan fayl, ochiq, SVG uchun qat'iy CSP, nosniff); "О программе"da oq plitkada logotip, yuqori panelda IRMOQ belgisi o'rniga dastur belgisi. Savdo: FINSOFT logotipi va belgisi (configs/savdo/assets). Testlar: metadata (to'g'ri/yo'q/noto'g'ri yo'l), API (200, CSP, ixtiyoriy fayl 404); brauzerda tekshirildi |
| 09:50 | B39 | Savat UI: Tizim menyusida "Удаление помеченных объектов" (faqat admin, Ctrl+K qidiruvida ham): o'chirishga belgilangan barcha ma'lumotnoma, hujjat va topshiriqlar ro'yxati, belgilash katakchalari (hammasi/bittadan), tasdiq bilan jismoniy o'chirish (`POST /api/v1/trash/delete`), havolasi borlari sabab bilan (qaysi obyekt nechta havola qiladi) alohida ro'yxatda qoladi. 4 til katalogi. Server testlari SQLite + PostgreSQL; brauzerda: 2 belgilangan birlikdan havolasizi o'chdi, tovar havola qilgani "ссылаются: Catalog.Items (1)" bilan qoldi |
| 10:10 | B47 | "Сообщить об ошибке" (OneBase bugreport namunasi): har server xatosi `E-XXXXXX` kodi oladi (javobda `incident`, xabarda ko'rinadi; jarayon xotirasida oxirgi 200 ta, panic stek bilan; kirish oqimi xatolari kodsiz); panic endi 500 `internal` (avval 400 edi). `GET /api/v1/support/info?incident=` - muhit, app.yaml `support:` (yangi maydon, "О программе"da ham), GitHub issues manzili, kod bo'yicha tafsilot. UI: Tizim menyusida "Сообщить об ошибке" (`#/bugreport`), 3 savol, seans kodlari ro'yxati, foydalanuvchi tilida markdown hisobot (tahrirlanadi), "Скачать файл", "Скопировать текст", GitHub'da oldindan to'ldirilgan issue (o'z akkaunti bilan). Dastur o'zi hech narsa yubormaydi. Savdo: support FINSOFT XK +998 97 747 41 52. Testlar SQLite + PostgreSQL, to'liq `go test ./...` toza; brauzerda tekshirildi |
| 10:30 | B28 | Reglament ishlari (OneBase `scheduled/` namunasi): `kind: scheduled_job` (`schedule` cron 5 maydon - ro'yxat, oraliq, qadam, yakshanba 0/7, kun YOKI hafta kuni; `processor`; `params` shablonlari {{today}}, {{now}}, {{today|minus_days:N}}, {{today|start_of_month}}; `enabled`), Link'da ishlov va barcha parametrlar tekshiriladi. Ishga tushiruvchi (irmoqapi va standalone) har 20 soniyada: mos daqiqada bir marta (oxirgi daqiqa `irmoq_settings`da), bitta ish bir vaqtda bitta nusxada, server mahalliy vaqti; o'chiq vaqtdagi ishlar keyin bajarilmaydi. Ishlovni bajarish umumiy `execProcessor`ga ajratildi. Tarix (oxirgi 50, log 50 qator) va yoqish/o'chirish `irmoq_settings`da. API `/api/v1/jobs` (admin). UI "Регламентные задания": ro'yxat, yoqish, "Запустить", tarix sahifasi. Demo: `EnsureUnit` ishlovi + `NightlyUnitCheck`. Testlar: cron (10 holat + 10 noto'g'ri), yuklash, shablonlar, SQLite + PostgreSQL (qo'lda, tarix, o'chirilganda bajarilmaydi, daqiqada bir marta); to'liq `go test ./...` toza; brauzerda tekshirildi |
| 10:40 | B29 | Ilova fayllar (1C "Присоединенные файлы"): `storage.AttachmentStore` (ikkala backend, `irmoq_attachments` kerak bo'lganda yaratiladi, mazmuni bazada BLOB/BYTEA, sha256), marshrutlar obyekt yo'lida `/{catalogs|documents|tasks}/{name}/{id}/attachments[/{aid}]` - ruxsat va RLS obyektnikidek; 20 MB chegara (413); yuklab olishda HTML/SVG hech qachon sahifa sifatida emas (octet-stream, attachment, nosniff, CSP sandbox), rasm/PDF ?inline=1; boshqa obyekt yo'li orqali o'qib bo'lmaydi; fayl nomi tozalanadi; savatda obyekt o'chirilsa fayllari ham; SQLite -> PostgreSQL ko'chirishda fayllar ham. UI: ma'lumotnoma, hujjat va topshiriq formasida "Файлы" oynasi (yuklash, ro'yxat, yuklab olish, ko'rish, o'chirish). Testlar SQLite + PostgreSQL + transfer, to'liq `go test ./...` toza; brauzerda tekshirildi |
| 10:50 | B30 | Excel blank bosma shakl: `print_forms[].template: templates/x.xlsx`; kataklarda {maydon}, {number}, {today}, {bo'lim.maydon} va {bo'lim.#} (qator har yozuv uchun takrorlanadi, keyingilari suriladi), {sum:bo'lim.maydon}. `internal/xlsx/template.go` (Placeholders, Fill): uslub saqlanadi, son qiymat son katak, mergeCells suriladi, dimension va calcChain olib tashlanadi, sharedStrings/inlineStr (sonli belgi bilan ham - openpyxl). Yuklashda fayl va har bir o'rinbosar tekshiriladi. `GET /api/v1/documents/{n}/{id}/print/{shakl}.xlsx` (ruxsat va RLS hujjatnikidek, yashirin maydonlar bo'sh, havolalar nomi, sana dd.mm.yyyy). UI: "Excel: ..." tugmasi. Savdo: Sale.InvoiceExcel ("Счет на оплату", templates/sale_invoice.xlsx). Topilgan va tuzatilgan: sonli belgilar (&#1057;) ochilmasdi. Testlar: xlsx (sharedStrings, inlineStr, merge, bo'sh bo'lim), metadata (fayl yo'q/buzilgan/yo'l, o'rinbosarlar), API SQLite + PostgreSQL; to'liq `go test ./...` toza; brauzerda yuklab olinib openpyxl bilan tekshirildi |
| 11:00 | B43 | NSFO tadqiqot va dizayn hujjati (`docs/nsfo_tadqiqot_va_dizayn_2026-12-01_1047.html`): rasmiy manbalar (PP-282 15.09.2025; NSFO №1 reg. 3923 - hisobot tarkibi, hisoblar rejasi va qat'iy shakllar yo'q; NSFO №2 reg. 3810 - hisob siyosati va baholar; Kontseptual asoslar; hammasi 01.01.2027 dan), tekshirilishi kerak bo'lgan savollar, IRMOQ'dagi mavjud mexanizmlar (chart_of_accounts_mapping, materialize, so'rov tili, Excel blank), alohida pullik qatlam dizayni, 5 bosqich (17-25 soat), 3 savol. Joriy etish - yangi B49 (qaror kutiladi) |
| 12:03 | B18 | Versiya 0.7.0 (version.go, CHANGELOG - B14..B47), to'liq testlar SQLite + PostgreSQL (17 paket ok), Windows CGO=0 build toza, AI qatorlari 0, pullik qatlam fayllari daraxtda yo'q; teg v0.7.0, bitta push (main + v0.7.0); Savdo.exe (Standart) va Savdo-Boshqaruv.exe qayta yig'ildi. Ibrohim ko'rsatmasi: keyingi push 15:00 da |
| 13:48 | B51a | Saqlash formatini yangilash (SQLite, bitta faylli dastur): `standalone/formatup.go` - `formatUpgrades[maqsad format]` qadamlari, boshlang'ich format 3 (v0.7.0); oldin avtomatik zaxira `<baza>.before-format-<eski>-<vaqt>.db`, keyin qadamlar bitta tranzaksiyada, xatoda o'zgarish yo'q, qadam yo'q bo'lsa aniq xato. `TestFormatUpgradesComplete` (har format uchun qadam majburiy), `TestUpgradeStorageFormat` (haqiqiy baza: qadamsiz, xatoli - rollback va zaxira, muvaffaqiyatli - ma'lumot saqlanadi). AGENTS.md 18-qoida. Hali yo'q: PostgreSQL server rejimida format belgisi |
| 13:49 | B51b | `min_platform` (app.yaml va app_edition - qatlam asosnikidan yuqori talab qo'yishi mumkin): joriy IRMOQ eskiroq bo'lsa yuklash aniq xabar bilan rad etiladi (irmoqapi, standalone, irmoq-build -check). `version.Compare` ("0.7" = "0.7.0"). Savdo: min_platform 0.7. Testlar: metadata (0.1 o'tadi, 99.0 rad, qatlam 98.1 rad, noto'g'ri format), version.Compare |
| 13:55 | B48a, B48b | Ibrohim "B48 bajar" dedi (ertaga o'rniga). `cmd/irmoq` - universal dastur: `irmoq` (Launcher), `irmoq run` (irmoqapi + Konfigurator), `irmoq pack -schema -overlay -out [-lock] [-base]`, `irmoq unpack`, `irmoq version`; fayl oxirida qadoq bo'lsa - tayyor mahsulot (standalone). irmoqapi va launcher mantig'i `internal/apicmd`, `internal/launchercmd` ga ko'chirildi (cmd/irmoqapi, cmd/irmoq-launcher - yupqa qobiq, xatti-harakat o'zgarmadi); Launcher bazani o'zini `irmoq run` bilan ishga tushiradi (`Manager.IrmoqAPIArgs`). `internal/pack`: [dastur][zip][uzunlik][bayroqlar]["IRMOQPK1"], sxema avval to'liq tekshiriladi, .git/.db/auth.json/log qadoqqa kirmaydi, qayta qadoqlashda eski qadoq olib tashlanadi, `-lock` - unpack rad etiladi (haqiqiy himoya emas, B41). Savdo qadoqlash 0,15 s (Go/C kerak emas); qadoqlangan Savdo va Savdo-Pro (qatlam bilan) ishga tushib API, logotip, ledger tekshirildi; Launcher o'zini ishga tushirdi. Testlar: internal/pack; to'liq `go test ./...` toza, Windows build toza |
| 13:57 | B48c | Windows resurslari: `app.yaml` `exe_icon: assets/x.ico` (nisbiy .ico, mavjudligi tekshiriladi); `irmoq pack` .rsrc bo'limini Go'da qayta yozadi (github.com/tc-hib/winres v0.3.1, 0BSD, sof Go): belgi, ProductName/FileDescription (nom + nashr), CompanyName, FileVersion/ProductVersion (app version), LegalCopyright, OriginalFilename; imzo bo'lsa olib tashlanadi (qadoqdan keyin qayta imzolash). Savdo: `assets/finsoft.ico`. Tekshirildi: Explorer belgisi FINSOFT "F", "Савдо - управление торговлей (Стандарт)", FINSOFT XK, 1.0.0; dastur ishlaydi. Test: haqiqiy PE (test dasturining o'zi) bilan |
| 14:03 | B48d | Konfiguratorda "Собрать программу": `POST /api/v1/configurator/pack {out, lock}` (admin; faqat universal `irmoq run` - `Server.PackBase`, aks holda 501; nom tekshiriladi - papka yo'lisiz .exe; natija irmoq.exe yonidagi `dist`), `/metadata` `can_pack`; UI: nom so'raladi, "yopiq nashr" tasdig'i, holat satrida yo'l. Asos: yonida `irmoq-gui.exe` bo'lsa - u (mahsulot nativ oynali). "Konfiguratsiyani ochish" - `irmoq unpack` (yopiq qadoq rad etiladi). Testlar: API (501, can_pack, lock, noto'g'ri nomlar); brauzerda tugma bosilib Savdo-ui.exe yig'ildi |
| 14:04 | B48e | `scripts/release.ps1`: dist\irmoq-<versiya>-windows-amd64.zip (irmoq.exe - CGO'siz, konsol; irmoq-gui.exe - webview, nativ oyna, gcc WinLibs avtomatik topiladi; LICENSE, README.txt) + .sha256. 0.7.0 arxivi yig'ildi; arxivdagi irmoq.exe bilan qadoqlangan Savdo GUI (asos irmoq-gui.exe). GitHub Releases'ga yuklash - qo'lda (gh CLI yo'q). B48 to'liq tugadi |
| 14:12 | B50a-d | Konfiguratsiyani yangilash: (a) `irmoq_settings.app_version` - birinchi ishga tushishda yoziladi; bazadagi reliz yangiroq bo'lsa standalone TUZILMAGA TEGISHDAN OLDIN rad etadi (`api.ErrAppDowngrade`); (b) `kind: update_handler` (version, processor, params) - (eski, yangi] oralig'idagilar versiya tartibida, har biri bir marta (`update_done:<v>:<nom>`), xatoda reliz eskisida qoladi va keyingi ishga tushishda qayta uriniladi; ishlovlarga `catalogs.<Nom>.set(id, fields)` qo'shildi (mavjud elementni o'zgartirish, yaratishlar bilan bitta tranzaksiyada); (c) tuzilma o'zgarishidan oldin avtomatik zaxira `<baza>.before-update-<vaqt>.db` (nomda millisekund - bir soniyadagi ikki zaxira to'qnashmaydi); (d) "Что нового": `releases/<versiya>.md`, `/metadata` `whats_new`, birinchi kirishda bir marta (matn, HTML emas). Testlar: standalone 1.0.0 -> 1.1.0 (zaxira, ishlovchi NULL kodlarni to'ldirdi, whats_new, takror ishga tushishda ishlovchi takrorlanmaydi, eski reliz rad), to'liq `go test ./...` toza. Topilgan: eski reliz tekshiruvi avval migratsiyadan keyin edi. Hali yo'q: B50e (yangilanish manzili, imzo), Konfigurator "Play" da ishlovchilar |
| 14:32 | B51c-e | (c) AGENTS.md 19-qoida: sxema tili faqat o'sadi - kind/kalit/tur olib tashlanmaydi, faqat eskiradi; buzuvchi o'zgarish faqat MAJOR. (d) `standalone/testdata/compat/savdo-1.0.0-irmoq-0.7.0.db` (format 3, kirim 10 / sotuv 4 o'tkazilgan) va `TestCompat_OldReleaseDatabases` - har namuna joriy platforma va Savdo bilan ochiladi, eski qoldiq 6, yangi sotuv o'tadi, qoldiq 5; yangi namuna - `IRMOQ_WRITE_COMPAT_FIXTURE=1 ... TestWriteCompatFixture`. Namuna Go testi ichida (jarayonda) tuziladi - foydalanuvchining ishlab turgan Savdo.exe jarayonlariga tegilmaydi. (e) B48 `irmoq pack` bilan bajarilgan (yangi irmoq.exe + mavjud konfiguratsiya = yangi Savdo.exe, Go'siz). B51 tugadi |
| 14:40 | B52 | Tengo til ma'lumotnomasi `businesslogic/langref.go` (global'lar 7 kontekst bo'yicha: o'tkazish, asosida kiritish, on_change, ishlov, HTTP, mapping, formula; Decimal/query/registr metodlari; builtin'lar; ru va uz-Cyrl tavsif); `TestLangRefComplete` kodda qo'shiladigan har global'ni (Add, ro'yxat, map) tekshiradi - birinchi ishga tushishda ПВР formulasining `input`/`result` tavsiflanmagani topildi. `GET /api/v1/configurator/langref` (+ sxema nomlari: movements -> registrlar, entries, records, calculations, catalogs, documents, constants). Konfigurator: Monaco avtoto'ldirish va hover .tengo va YAML `*script*: |` bloklarida, kontekst `kind:` dan. Brauzerda: `movements.` -> 12 registr, `movements.Stock.` -> add, `dec` -> decimal |
| 14:48 | B54 | Konfiguratsiya versiyalari tarixi: sxema papkasidagi `.irmoq-history/<id>.zip` + index.json (yashirin papka - git'ga va pack'ga kirmaydi, .gitignore'da), surat har muvaffaqiyatli "▶" dan keyin va "Сохранить версию" bilan (o'zgarmagan bo'lsa yangisi yozilmaydi); `GET/POST /configurator/versions`, `GET .../{id}/diff` (fayl bo'yicha: added/removed/changed + qatorlar farqi, LCS, atrofida 2 qator; ikkilik/katta fayl izoh), `POST .../{id}/rollback` (avval joriy holat surati, fayllar tiklanadi, ortiqchalari o'chadi, sxema yuklanmasa - hammasi qaytariladi). UI: "Версии" oynasi. Testlar: surat, takror surat, diff, rollback, buzuq versiyaga rollback rad, lineDiff; brauzerda tekshirildi. Bosh reja fayli `bosh_reja_irmoqdev.md` deb qayta nomlandi (Ibrohim) |
| 15:00 | B53 | Veb-otladchik: `businesslogic.InstrumentDebug` (Tengo AST bo'yicha har bayonot oldiga, o'sha qatorning o'zida `__irmoq_dbg(qator, {ko'rinadigan o'zgaruvchilar})` - qator raqamlari o'zgarmaydi; funksiya global'lari ataylab kirmaydi), `Debugger`/`DebugFrame.Eval` (ifoda alohida qisqa skriptda), `ScriptContext.Debug`/`ProcessorContext.Debug`, `posting.DebugRun` (Post bilan bir xil kontekst, tranzaksiyasiz, bazaga yozmaydi). API `/configurator/debug` (start, holat long-poll, continue/step/stop/breakpoints, eval; faqat admin, 8 ta faol sessiya, 30 daqiqa). Konfiguratorda hujjat/ishlov xossalarida "Отладка": qator raqami - to'xtash nuqtasi, o'ng tugma - shart, F5/F10, o'zgaruvchilar, ifoda. Testlar: asboblash (qatorlar, ko'rinish doiralari, natija bir xil), API (shartli to'xtash, eval, qadam, bazaga yozilmaydi, stop, ishlov). Brauzerda tekshirildi |
| 15:20 | B57 | Platforma: `closes_period: true` hujjati (o'tkazishdan oldin ketma-ketlik tekshiruvi - 409 `sequence_broken`; o'tkazilgach taqiqlash sanasi hujjat kuniga, avvalgisi eslab qolinadi; Unpost faqat eng so'nggi yopilish uchun, oy qayta ochiladi; ketma-ketlik belgisi bunday hujjat uchun qo'yilmaydi), `ledger_balances.<L>.list({account, as_of})` (subkonto kesimida qoldiqlar, Smart Retry qulfi bilan); topilgan bo'shliq yopildi - faqat provodka yozgan hujjatni bekor qilishda taqiqlash sanasi tekshirilmasdi. Testlar SQLite+Postgres (yopish, taqiq, qayta ochish, buzilgan ketma-ketlik, ikki oy). Boshqaruv (yopiq repo, e1d2904): `MonthClose` (ZM-), QQS hisobga olish Dt 6410 Kt 4410, 9020/9040/9120/9390/9430 -> 9910 har oy, dekabrda 9910 -> 8710; hisoblar 9910, 8710; nashr 1.1.0. Haqiqiy bazada tekshirildi: noyabr foyda 3520, dekabrda 4400 -> 8710 |
| 16:24 | B33 | SI yordamchi: `internal/llm` (asboblar bilan agent tsikli; `anthropic` - rasmiy Go SDK, standart `claude-opus-5-5`, rad etilganda server tomonda zaxira model; `openai` - stdlib HTTP), sozlama `irmoq_settings.ai_config` (kalit qaytarilmaydi, `${env:NOM}`), `POST /api/v1/ai/chat` (`describe_data`, `run_query` - faqat o'qish; `storage.PlanSources` bilan har manba o'qish ruxsati; RLS/yashirin maydonli foydalanuvchiga asbob berilmaydi), `system: [ai]`, UI: `#/ai` sozlama, suzuvchi chat (xavfsiz chizish, ichki havolalar), rol dizaynerida ruxsat. MCP: `irmoq mcp` (stdio; check, describe, query, langref, check_script). Testlar: llm (soxta serverlar, ikkala protokol), API (SQLite+Postgres: sozlama, ruxsatlar, rad etishlar, cheklangan foydalanuvchi), PlanSources, MCP protokoli; brauzerda soxta OpenAI-mos server bilan, MCP haqiqiy baza bilan tekshirildi. 0.8.0 moslik namunasi qo'shildi (v0.8.0 kodidan), 0.9.0. Hujjat `docs/ai_assistant.md`, AGENTS.md 20-qoida. Dastur hajmi +9 MB (Anthropic SDK) |
| 17:21 | B59 | Idempotentlik kaliti: `storage.IdempotencyStore/IdempotencyTx` (ikkala backend, `irmoq_idempotency` kerak bo'lganda yaratiladi, 24 soat), `api/idempotency.go` (`Idempotency-Key`: so'rov xeshi, takror - avvalgi javob va `Idempotent-Replayed: true`, boshqa tana/yo'l - 422 `idempotency_mismatch`, parallel so'rov poygasi - tranzaksiya bekor va avvalgi javob); POST catalogs/documents va /hs/ (kalit yozuv bilan BITTA tranzaksiyada). Testlar SQLite+Postgres: takror, boshqa tana, kalitsiz, xatodan keyin qayta urinish, noto'g'ri kalit, 6 ta parallel so'rov -> 1 hujjat, Shop HTTP servisi. UI o'zgarmadi (brauzer sinovi kerak emas). api/README.md |
| 17:25 | B60 | Unpost izi: `sys_unpost_log` (`sys_audit_log` o'rniga alohida jadval - u yerdagi CHECK (INSERT|UPDATE) eski bazalarni format yangilashga majbur qilardi, AGENTS 18; yangi jadval kerak bo'lganda yaratiladi, `sys_` prefiksi - Append-Only), `storage.UnpostLogTx/UnpostLogStore` (ikkala backend); `document.unpostDocument` o'chiriladigan registr, provodka, ma'lumot va hisob-kitob registri qatorlarini SHU tranzaksiyada yozadi (sabab unpost | deletion_mark, foydalanuvchi, raqam); DELETE qarori o'zgarmadi. API (admin): `GET /documents/{name}/{id}/unpost-log`, `GET /unpost-log`; UI: hujjat Tarix oynasida o'chirilgan harakatlar. SQLite -> PostgreSQL ko'chirishda iz ham ko'chadi. Testlar SQLite+Postgres: izdagi summa o'chirilganiga tiyinigacha teng, rad etilgan Unpost iz qoldirmaydi, o'chirish belgisi sababi, append-only, faqat admin, foydalanuvchi nomi, transfer; brauzerda tekshirildi |
| 17:32 | B61 | Maydon formati `pattern:` (Fridl): FieldDef.Pattern/PatternMessage, faqat string, anchor (^...$) majburiy, RE2 (chiziqli vaqt), sxema yuklanishida kompilyatsiya; yozishda tekshiriladi - API (coerceValue), import (coerceFields), skript (convertFieldValue); ixtiyoriy maydonning bo'sh qiymati o'tadi; bazadagi eski qiymatlar o'qiladi (expand/contract). /metadata -> pattern, pattern_message; UI saqlashdan oldin tekshiradi (JS RegExp, bo'lmasa faqat server). Savdo: Counterparties.tin `^([0-9]{9}|[0-9]{14})?$` (STIR 9, JShShIR 14, bo'sh), Savdo 1.0.1 + releases/1.0.1.md; testlardagi qisqa STIR qiymatlari 9 raqamga. Testlar: metadata (anchor, kompilyatsiya, tur, orqaga havola rad), API SQLite+Postgres (yaratish, import, /metadata, eski qiymat o'qiladi); brauzerda tekshirildi. Buxgalter AGENTS.md 14-band |
| 17:33 | B62 | Patternlar daftari `docs/PATTERNS.md`: 27 pattern -> kod fayli -> test nomi (B59-B61 holati bilan yangilangan); har fayl va test nomi mavjudligi skript bilan tekshirildi. AGENTS.md (Workflow discipline): yangi ishdan oldin daftarni o'qish, pattern o'zgarsa qatorini shu commit'da yangilash. Qo'llanma `docs/book-patterns-guide.md` ham repoga qo'shildi (daftar unga havola qiladi) |
| 18:53 | B63 | UI yuqori qismi (1C va Zavod Control skrinshotlari bo'yicha, barcha konfiguratsiyalar uchun): `index.html` - 1-qator: belgi, dastur nomi, versiya, o'rtada qidiruv (Ctrl+K), mavzu, foydalanuvchi, "Система" (tizim sahifalari + til tanlash); 2-qator `#tabs`: "Главная", ochiq formalar yorliqlari (avval sahifa ichida edi), eng o'ngda masshtab. Bo'limlar (Продажи, Закупки...) chap panelga: bo'lim sarlavhalari, joriysi ochiq (guruhlar va obyektlar). Podsistemasiz sxemada ham ikkala qator, "Система"da faqat til. Brauzerda Savdo, demo va tor ekranda tekshirildi |
| 19:06 | B63 | Tuzatish (Ibrohim: Zavod Control skrinshoti bilan solishtirib): ikki qator emas, BITTA qator - dastur nomi, "Главная" va ochiq formalar (ixcham yorliqlar), o'ngda qidiruv, mavzu, "Система", eng o'ngda masshtab; versiya nom ustidagi izohga ko'chdi; tor ekranda faol forma ko'rinish sohasiga suriladi |
| 20:20 | B64 | Tahlil: OneBase `config_source: database` (kod bo'yicha: `_onebase_config`, versiyalar; yetkazuvchi yangilanishi konfiguratsiyani BUTUNLAY almashtiradi - birlashtirish yo'q) va IRMOQ (`-overlay`, `document_extension`, `pack -lock`). Uch variant (A fayl, B butun konfiguratsiya bazada, V asos exe'da + mijoz qatlami bazada), tavsiya - V; B55 uning birinchi bosqichi. `docs/b64_konfiguratsiya_bazada_tahlil.md`. Kod yozilmadi |
| 20:47 | B64a-c | Konfiguratsiya qatlami bazada: `storage.ConfigLayerStore` (SQLite BLOB / PG BYTEA, kerak bo'lganda yaratiladi), Konfigurator fayl bilan faqat `schemaFiles` interfeysi orqali ishlaydi (`dirFiles` papka, `layerFiles` qatlam), standalone sxemani asos + qatlamdan yuklaydi, `irmoq pack -lock` qulfi Konfiguratorga uzatiladi, `config_protected` (409) 4 tilda, `/metadata` -> `config_layer`, UI: "Система" -> "Конфигуратор", Konfiguratorda "Доработки: в базе" belgisi, qatlam xatosi banneri. Testlar: storage (2 baza), API (2 baza + qulflangan), standalone (qayta ishga tushish, buzuq qatlam). Haqiqiy oqim: `irmoq pack` qilingan Savdo exe'da yangi ma'lumotnoma qo'shildi, qayta ishga tushganda saqlandi, yangi asos exe (yangi ma'lumotnoma bilan) mijoz o'zgarishini saqlab ochildi. Yo'l-yo'lakay: `TestSQLite_APITokens` 1/256 ehtimol bilan yiqilardi (token '00' bilan tugasa) - tuzatildi |
| 20:55 | B64d | Ziddiyatlar: `GET /configurator/layer` (new / changed / conflict: vendor_changed, vendor_added, vendor_removed), `GET .../layer/diff` (asos -> qatlam, qulflangan nashrda mazmunsiz), `POST .../layer/resolve` (mine - base_hash yangilanadi, asos yo'q bo'lsa o'z fayliga aylanadi; vendor - nusxa o'chadi, sxema yuklanmasa qaytariladi); `/metadata` `config_layer.conflicts`. UI: Konfiguratorda belgi bosilganda "Доработки в базе" oynasi, asosiy ilovada ziddiyatlar banneri. Testlar ikkala bazada (uch xil ziddiyat, ikki tanlov, noto'g'ri tanlov, yo'q fayl). Brauzerda haqiqiy oqim: mijoz Units'ni o'zgartirdi -> yetkazuvchining yangi exe'si ham Units'ni o'zgartirgan -> banner va qizil belgi, farq, "Оставить мое" -> ziddiyat yopildi |
| 21:15 | B64e | Qatlam versiyalari, eksport va import: `irmoq_config_layer_versions` (ikkala baza; surat - zip: fayllar + `.irmoq-layer.json` manifesti yo'l -> base_hash), `ReplaceConfigLayerFiles` (bitta tranzaksiya), `transfer` versiyalarni ham ko'chiradi. B54 versiyalar endpoint'lari qatlam rejimida bazadan ishlaydi (ro'yxat, surat, farq, qaytarish), "▶" dan keyin surat. `GET /configurator/layer/export` (zip), `POST /configurator/layer/import` (zip; avval yangi qatlam bilan sxema tekshiriladi, joriy holat tarixga yoziladi; yo'l tashqariga, zip emas, noto'g'ri sxema - 400, qulflangan nashrda asos fayli - 409; README kabi sxema bo'lmagan fayllar olinmaydi). Savdo.exe: `-layer-export <papka>` (eski eksport fayllari manifest bo'yicha o'chiriladi, .git ga tegilmaydi), `-layer-import <papka>`. UI: "Доработки в базе" oynasida "Выгрузить в файл" / "Загрузить из файла", "Версии" tugmasi qatlam rejimida ham. Testlar ikkala bazada + standalone; brauzerda yuklab olish va qayta yuklash, exe'da papka buyruqlari tekshirildi |
| 21:16 | B64f | Moslik namunasi `savdo-1.0.1-irmoq-0.12.0.db` mijoz qatlami bilan (Brands ma'lumotnomasi Konfigurator orqali, "▶", yozuv, qatlam versiyasi); `TestCompat_OldReleaseDatabases` qatlamli namunada qatlam ma'lumotnomasini ham tekshiradi - keyingi platformalar bunday bazani ochishi shart. 8 namuna o'tdi. Versiya 0.12.0, CHANGELOG, AGENTS.md 21-qoida, CLAUDE.md |
| 21:27 | tahlil | OneBase docs.html: sahifa `docs/features.md` ni JS bilan chizadi (341 imkoniyat, 7 bo'lim), OneBase repo nusxasi yangilandi (origin/main 5e9de15c). IRMOQ bilan solishtirildi: 20 taklif B65-B84 (ustuvorlik 1: order_by, indexes, before_write va o'tkazishdan oldin savol, lokal tarmoq + Windows xizmati, rasm maydoni, bo'ysunuvchi ma'lumotnomalar), olinmaydiganlar sababi bilan; bosh rejada 5-bo'lim. Kod yozilmadi |
| 21:41 | B65, B66 | `order_by` (`storage.OrderKey`: bo'sh oxirida, SQLite'da decimal IRM_DEC, ierarxiyada papkalar birinchi; `?sort=` ustun; UI order_by bo'lsa order=desc yubormaydi) va `indexes:` (`uq_`/`dix_` qisman indekslar, har ishga tushishda `SyncIndexes`; takrorlar bo'lsa dastur ochiladi va banner, Konfigurator "▶" rad etadi; `storage.UniqueError` -> 409 `unique_violation` maydon nomi bilan; transfer takrorda yiqilmaydi). Testlar: metadata (9 xato holati), API 2 baza, SyncIndexes kontrakti 2 baza, standalone (takrorli eski baza ochiladi, tuzatilgach yoqiladi), Konfigurator "▶" rad etishi. To'liq testlar PostgreSQL bilan toza; brauzerda Savdo nusxasida tekshirildi |
| 21:57 | Savdo 1.0.2 | Kontragent: `indexes:` tin va pinfl noyob (bo'sh takrorlanishi mumkin), `order_by: [title]`; `releases/1.0.2.md`. `min_platform` relizda (0.13) ko'tariladi - CHANGELOG'da eslatma. Ibrohimning dist/Savdo.db da takror yo'q (faqat o'qish bilan tekshirildi). API va standalone testlari (moslik namunalari bilan) o'tdi |
| 22:03 | B67 | `before_write` (ma'lumotnoma, hujjat; `businesslogic/hooks.go` + `api/hooks.go`): yaratish, tahrir va ma'lumotnoma Excel importida; `object` - yakuniy holat (tahrirda bazadagi + yangi, berilmagan tabel qismlari bazadan), ixtiyoriy matn "" bo'lib keladi; `set()` coerceFields orqali, RLS qayta tekshiriladi; reject -> 422. `post_question`: faqat `interactive: true` (UI) - 409 `confirm_required` + `question` (insidentsiz), UI window.confirm, rozi - `confirmed: true` bilan qayta; rad - hujjat saqlangan, o'tkazilmagan, "Проведение отменено". Langref: before_write / post_question kontekstlari va object, is_new, id, user, set, ask, confirmed global'lari. Testlar 2 bazada; brauzerda Savdo nusxasida ikkala javob tekshirildi |
| 22:37 | B68 | LAN: `api/lan.go` `lanGuard` (ochiq rejimda loopback bo'lmagan so'rov 403 `lan_auth_required`, foydalanuvchi bo'lsa - odatdagi login), `GET /healthz` (DB ping, 503). Launcher: `Base.LAN` -> bola jarayon `0.0.0.0:<port>`, tekshiruv 127.0.0.1 orqali, ro'yxatda fizik adapterlarning lokal manzillari (WSL/Hyper-V/Docker chiqarib tashlanadi). Windows xizmati `internal/winsvc` (x/sys svc/mgr): install (avtomatik, qayta ishga tushirish, nisbiy yo'llar mutlaq, LAN porti uchun netsh qoidasi), uninstall, start, stop, status (oddiy foydalanuvchida ham); `irmoq service` va yig'ilgan dasturda `service`; `service-run` - oynasiz, jurnal `<nom>-service.log`. `apicmd.MainContext`, standalone `mainArgs` (kontekst bilan to'xtaydi). Testlar: LAN himoyasi, healthz, Launcher manzillari, winsvc (yo'llar, port, Stop va xato kodi). Haqiqiy LAN IP bilan: lokal 200, tarmoqdan 403, healthz 200; brauzerda Launcher. Xizmatni haqiqiy o'rnatish administrator huquqi yo'qligi sababli sinalmadi (xabar to'g'ri chiqdi) |
| 22:56 | B69, B70 | Rasm va formatlangan matn - string maydon `format:` (yangi tur emas: DDL va so'rov tili o'zgarmaydi): `POST/GET /api/v1/images` (irmoq_attachments, egasi irmoq_images, mazmun bo'yicha PNG/JPEG/GIF/WebP, SVG yo'q, nosniff), coerce: rasm - UUID, richtext - `sanitizeRichText`; UI: yuklash/ko'rish/olib tashlash, ro'yxatda kichik rasm (token bilan blob), contenteditable muharrir, chizish `richNodes` (innerHTML yo'q). `owner:` - yashirin `owner` rekviziti (id owner), Link'da guruhda egasiga bitta havola bo'lsa avtomatik `choice_filter` (Required - ega bo'sh -> ro'yxat bo'sh); UI: ega kartochkasida bo'ysunuvchilar ro'yxati va egasi to'ldirilgan "Создать". Savdo 1.0.2: Items.photo, Contracts (owner Counterparties, richtext shartlar), Sale/Purchase.contract, rollar. Testlar 2 bazada + sanitizer + metadata; brauzerda: rasm yuklash va ro'yxatda, shartnoma qo'shish (egasi to'ldirilgan, qalin matn saqlandi), sotuvda shartnoma tanlovi (bo'sh -> faqat Beta'niki) |
| 22:59 | reliz 0.13.0 | Versiya 0.13.0, CHANGELOG, Savdo 1.0.2 `min_platform: "0.13"`, moslik namunasi `savdo-1.0.2-irmoq-0.13.0.db` (9 namuna o'tdi), to'liq testlar SQLite + PostgreSQL toza; teg v0.13.0, push, `release.ps1 -InstallDir E:\IRMOQ\Configurator`, dist\Savdo.exe qayta yig'ildi |
| 02:05 (12-02) | B71 | Bosqichlar marshruti: `metadata/stateroute.go` (`state_route:` transitions/roles/deadline_days/enforce, rollar Link'da), `document.SetStateWith` (strict 409 `state_transition`, rol 403; warn - off_route), state endpoint 200 + JSON, tarix "from → to" va `state_off`, `storage.StateMarksReader` (ikkala backend), `GET /documents/{name}/stages`, `/metadata` state_route va me.roles, UI: keyingi bosqichlar, marshrut sxemasi, `#/stages`; i18n 4 til. Testlar: SQLite + PostgreSQL (strict/warn, tarix, hisobot, metadata), rollar (Clerk 403, Manager 200), validatsiya 9 holat. Brauzerda: demo Expense + marshrut - tanlovda faqat keyingi bosqichlar, sxema, hisobot sahifasi, konsol toza. Boshqa agent ishi ishchi daraxtda bo'lgani uchun worktree'da |
| 02:20 (12-02) | B72 | Jonli ro'yxat va bildirishnomalar: `api/live.go` (liveHub, `GET /api/v1/events` SSE, o'qish huquqi bo'yicha filtr, RLS'da id'siz, `StopLive` shutdown'da), change hodisalari: forma amallari (`logged`), topshiriq va ma'lumot registri (`livePub`), ishlov, HTTP servis, import, o'tkazishda registrlar; `notify(kimga, matn)` - o'tkazish/ishlov/HTTP servis skriptlarida, Commit'dan keyin; langref. UI: fetch-oqim, qayta ulanish, ro'yxat avtomatik yangilanadi, formada ogohlantirish, xabar - toast; i18n 4 til. Testlar: SQLite + PostgreSQL (hodisalar, o'tkazish, ishlov, rad etilgan amal - hodisasiz), RBAC (ruxsatsiz obyekt hodisasi kelmaydi, role:/login manzili, tokensiz 401, StopLive). Brauzerda: ro'yxat F5'siz yangilandi, formada ogohlantirish, ishlov bildirishnomasi, konsol toza |
| (12-03) | Konfigurator 1C ko'rinishi, 1-bosqich | Daraxt 1C tartibida (belgilar, yig'ish, obyekt ichi: rekvizitlar/tabel qismlari/formalar/maketlar), asboblar paneli va qidiruv; xossalar oynasi: Основные (sinonimlar, `PUT /configurator/object`), Данные (hujjat sarlavhasi va tabel qismlari - `fields?section=`), Формы, Права (rollar matritsasi), Текст. `el()` mantiqiy atribut xatosi tuzatildi. Testlar + brauzerda tekshirildi. 2-bosqich: Нумерация, Движения, Макеты, Ввод на основании, Прочее |
| (12-03) | Konfigurator 1C ko'rinishi, 2-bosqich | Нумерация, Движения (registrlar + o'tkazish moduli Monaco'da), Макеты (bosma shakllar), Ввод на основании (manba + to'ldirish skripti), Прочее (tartib, indekslar, before_write, post_question, on_change, closes_period, hierarchical); `PUT /configurator/object` `set`. Testlar + brauzerda tekshirildi (xato holatda fayl qaytishi, takroriy bosma shakl nomi rad etilishi) |
| (12-06) | reliz 0.14.0 | Versiya 0.14.0, CHANGELOG, moslik namunasi `savdo-1.0.2-irmoq-0.14.0.db` (10 namuna o'tdi), Savdo o'zgarmagan (`min_platform` 0.13 qoldi); to'liq testlar SQLite + PostgreSQL toza, Windows CGO=0 build toza; reliz toza worktree'dan (ikkinchi agentning commit qilinmagan ishi kirmaydi); teg v0.14.0, push, `release.ps1 -InstallDir E:\IRMOQ\Configurator` |
| (12-06) | menyu А+Б | Bo'lim ichi 1C tartibida (Создать / guruhlar / Отчёты / Сервис / См. также), tur belgilari, `important:`, bir xil nomli elementlar ogohlantirishi (`nav_problems`), `can_write`. Testlar: metadata (important, clash), api (SQLite, admin va oddiy foydalanuvchi); brauzerda Bulut (ogohlantirish chiqdi) va Savdo menyusi, "См. также" holati qayta yuklashda saqlanadi, "Создать" yangi hujjat formasini ochadi |
| (12-06) | ikkinchi agent ishi | P1, P6, P9, P10, P11 va korxona/hosting/bulut ko'rib chiqildi: asl holatda 23 paket toza; tuzatildi - HTTP yo'naltirish, P9 jamlanma (test tuzatishsiz yiqiladi), tuzilma indekslari (xato yutilmaydi), P10 faqat registrda + `_type` to'qnashuvi, bank 1251. `.gitignore`: ildizdagi `*.db`, `backups/`. Kross-ревью: Codex yo'q |
| (12-06) | B79, B81 | Ro'yxat ko'rinishlari (Список / Дерево / Плитка, yon panel; ma'lumotnoma va hujjatlar ro'yxati; tanlov `settings/user/list/*.view`da) va menyuni sozlash ("Моё меню" / "Для всех", bo'limlar tartibi, yashirish, Избранное; `settings/shared/menu` faqat admin yozadi). i18n 4 til (+ eski yo'q kalit `common.delete`). Test: umumiy menyu ruxsati (sotuvchi 403, o'qiy oladi). Brauzerda (Savdo, guruhlar va rasmlar bilan): daraxt, plitka, panel (rasm bilan), ikki marta bosish ochadi (plitkada ham - tuzatildi), Избранное, ikkala qatlam, qayta yuklash, tiklash; konsol toza |
| (12-07) | B74, B50e, B77; reliz 0.25.0 | Imzolangan özidan yangilaş (ed25519 tavsif `<fayl>.update.json`, mahsulot/versiya/platforma/SHA-256; eski nusxa nazoratçi, javob bölmasa qaytariş), Launcher bölimi, ilovada "Обновление программы", oflayn `irmoq update` / `-update`, `irmoq keygen/sign`, release.ps1 imzolaydi. Zaxirani tiklab tekşiriş (`sqlite.VerifyRestore`: butunlik, jadvallar, taşqi kalitlar, jamlanmalar), har avtomatik nusxadan keyin; S3 ga yuklaş (SigV4, SDK'siz). Savdo 1.2.0 (`update.product`). Testlar: selfupdate (imzo, almaştiriş, nazoratçi qaytariş), API (begona imzo, boşqa mahsulot, özgartirilgan fayl, band holat, faqat admin), S3 soxta server, buzilgan nusxa, jamlanma va taşqi kalit buzilişi |
| (12-08) | UI "Daftar + kartoçka paneli" (А + Б variantlar); reliz 0.28.0 | `daftar` sxemasi va `form_actions: panel` standart (`metadata/appui.go`), CSS `html[data-scheme=daftar]`, `.doc-layout`/`.doc-aside`, `.doc-locked`, `.row-menu`; UI `docRowMenu`, `rowMenu`, `docAsideHistory`, `copyDocument`, `statusBadge` belgi bilan, `table()` `onContext`/`cls`. Maket: claude.ai artifact "IRMOQ интерфейс вариантлари". Testlar: metadata/api appui standartlari, brauzer (röyxat menyusi, öng tugma, ötkaziş, kartoçka paneli - ötkazilgan/qoralama/yangi, tor ekran, qorongʼi, klassik rejim) |
| (12-08) | Ixçam köriniş, jurnal formasi, fayl parametri va natija jadvali; reliz 0.27.0 | `ui.density` (normal/compact, uç qatlam, "Внешний вид"), CSS `html[data-density=compact]`; jurnal: `commands`, `date_only`, har hujjat turi uçun tugma, filtr darhol qöllanadi va ustunni yaşiradi, holat belgisi; işlov: `type: file` ({name, data: base64} -> {name, size, text, encoding, bytes}, `internal/textenc`), `result:` + `preview` / `result.add` / `selected`, API `mode: "preview"` va `selected`, UI natija jadvali (belgilaş, filtr, bajariş). Testlar: metadata (density, jurnal commands, işlov fayl/result), businesslogic (result.add, selected), API `TestSQLite_/TestIntegration_ProcessorResult` (Windows-1251 fayl), brauzer |
| (12-07) | B78, B80; reliz 0.26.0 | `irmoq test` (internal/conftest): har `tests/*.tengo` yangi vaqtinçalik SQLite bazada, yordamçilar haqiqiy HTTP APIʼni çaqiradi (catalogs/documents/registers/info_registers/reports/processors, query, api, users.add + login/logout, clock), `assert.*` va `role_can/role_cannot`; pretty/TAP/JUnit, xato bölsa kod 1; `irmoq pack` testlarni olmaydi; Savdo `tests/` (FIFO, rollar). Qöllanma: `help/index.<til>.md`, `help/<guruh>/<Obyekt>.<til>.md` (`reg.Help`, versiyaga kirmaydi, xato - ogohlantiriş), `/api/v1/help` (rol böyiça), "?" tugmasi va "Справка" sahifasi (Markdown DOM bilan), Konfiguratorda "Справка" vkladkasi va umumiy qöllanma, faqat matn özgarsa "▶" reyestrni almaştiradi; Savdo qöllanmasi 4 tilda. Testlar: conftest (RLS bilan), metadata help, API help (rol, til), Konfigurator help (yoziş, öçiriş, ▶) |
