# AGENTS.md — Sizning IRMOQ sxemangiz

Bu papka — sizning bухгалтерия mantig'ingiz yashaydigan joy: qanday
ma'lumotnomalaringiz (`catalogs/`), qanday hisob-kitob registrlaringiz
(`registers/`), qanday hujjatlaringiz (`documents/`) bor — barchasi
`.yaml` fayllar bilan e'lon qilinadi, kerak bo'lsa `.tengo` skript bilan
(yoki `.yaml` ichida `script_inline:` orqali) mantiq qo'shiladi.

**Siz IRMOQ dvigatelining Go kodini HECH QACHON o'chirmaysiz yoki
o'zgartirmaysiz** — faqat shu papkadagi (va uning ichidagi papkalardagi)
`.yaml`/`.tengo` fayllarni yozasiz. Agar AI yordamchingiz sizga Go kodi
yozishni yoki mavjud Go faylini o'zgartirishni taklif qilsa — bu noto'g'ri
yo'nalish, to'xtating va qaytadan so'rang.

Bu papkaning o'zi ishlaydigan NAMUNA: `catalogs/units.yaml`,
`catalogs/items.yaml`, `catalogs/counterparties.yaml` (kontragentlar),
`registers/stock.yaml`, `charts/main.yaml` (hisoblar rejasi),
`subconto_types/*.yaml`, `accounting_registers/journal.yaml` (provodkalar),
`documents/receipt.yaml` (kirim: Dt 2910 / Kt 6010), `documents/sale.yaml`
(savdo: Dt 4010 / Kt 9020) —
ularning har biri quyidagi qoidalarga real misol. Yangi narsa
qo'shishdan oldin ENG YAQIN o'xshash faylni oching va bir xil uslubda
yozing (5-qoidaga qarang).

## Qat'iy qoidalar

1. **Pul/miqdor — HAR DOIM `type: decimal`** (`precision`/`scale` bilan),
   hech qachon `type: int`/`float` emas. Skript ichida ham son sifatida
   emas — `decimal("123.45")` orqali o'raladi (masalan
   `catalogs/items.yaml`dagi `price` maydoniga qarang).
2. **Tengo skriptida arifmetika** — chap tomon HAR DOIM `decimal` bo'lsin:
   `decimal("10.50") + decimal("5.25")`, `narx * decimal("2")` yoki `narx * 2`
   ishlaydi; `2 * narx` ISHLAMAYDI. Manfiylash `-narx` emas, `narx.neg()`.
3. **Registrga (ombor, qoldiq va h.k.) yozish** —
   `movements.<RegistrNomi>.add({...})`, FAQAT bitta argument: barcha
   dimension va resurs qiymatlari BITTA map ichida beriladi (namuna:
   `documents/sale.yaml`). `movement_kind` MAJBURIY: `"receipt"` (kirim,
   qoldiqni oshiradi) yoki `"expense"` (chiqim, kamaytiradi); resurs
   qiymati kiritilganicha yoziladi (odatda musbat) — chiqim uchun
   manfiy son yozilmaydi. Boshqa qiymat (`"in"`, `"Receipt"`, rus so'zi)
   rad etiladi. Hujjat bilan belgilanadigan ma'lumotga (masalan
   "narx belgilash" hujjati bilan tovar narxi) — `records.<RegistrNomi>.
   add({...})`: registr faylida `recorder: true`, hujjatda
   `post_info_registers: [RegistrNomi]`, barcha o'lchov va maydonlar
   majburiy, sana — hujjatning o'tkazish sanasi (skript bermaydi). Bir xil
   tovar va sana uchun ikkinchi hujjat o'tkazilmaydi.
4. **Hisoblar rejasiga (Bosh kitob, ikki tomonlama yozuv) provodka
   yozish** — agar sxemangizda `chart_of_accounts` va
   `accounting_register` bo'lsa: `entries.<RegistrNomi>.add({debit:
   "hisob_nomi", credit: "hisob_nomi", <resurslar>: ...})`. Hisob nomi —
   `chart_of_accounts` faylidagi hisobning `name`si (guruh hisobga emas,
   faqat oxirgi — barglar darajasidagi hisobga provodka yozish mumkin).
   Agar hisob `required_subconto` talab qilsa, `subconto_dt`/`subconto_ct`
   maydonlarini ham map ichida bering — kalit subkonto turi nomi, qiymat
   ma'lumotnoma elementi: `subconto_ct: {Counterparties: header.supplier}`.
   Summani `.round(2)` bilan yaxlitlang (masalan `(qty * price).round(2)`)
   — aks holda ko'p xonali kasr pul ustuniga sig'maydi. Namuna:
   `documents/receipt.yaml`.
   **Hisoblar rejasi 1C'dagidek ikki xil**: YAML'dagi hisoblar —
   "oldindan belgilangan" (skriptda nomi bilan: `"acc_6010"`); buxgalter
   dasturning o'zida (Hisoblar rejasi → "+ Yangi hisob") qo'shimcha
   hisob/subschyot qo'shadi — faqat GURUH hisob ostiga (`is_group: true`).
   Bunday hisobga skript KOD bilan (`debit: "9430"`) yoki hujjat maydoni
   orqali yozadi: maydon `type: ref`, `ref: ChartOfAccounts.Main`, skriptda
   `debit: header.account` (namuna: `documents/expense.yaml`). Buxgalter
   kelajakda subschyot qo'shishi mumkin bo'lgan hisobni sxemada guruh qilib
   e'lon qiling (masalan 9400 "Davr xarajatlari").
   **Balansdan taşqari hisob** (001 - ijaraga olingan mulk, 002 - saqlaşdagi tovar): hisobda `off_balance: true`.
   Provodkada bitta tomon yetadi: kirim `add({debit: "acc_001", amount: s})`, çiqim `add({credit: "acc_001", amount: s})`.
   Balans hisobi bilan bitta provodkada bölmaydi. Hisobotda ajratiş: `WHERE b.account.off_balance = FALSE`.
5. **Biznes qoidani rad etish** (masalan "qoldiq yetarli emas", "limit
   oshib ketdi") — `reject("xabar matni")` bilan, oddiy Tengo
   `error(...)`/`panic(...)` bilan EMAS. `reject(...)` butun hujjatni
   o'tkazishni (Post) bekor qiladi va foydalanuvchiga aynan shu xabarni
   ko'rsatadi; boshqa har qanday xato texnik nosozlik sifatida ko'riladi.
   Dastur bir neça tilda işlasa, matn örniga til -> matn jadvali (IRMOQ 0.71): har kim xabarni öz tilida köradi -
   `reject({ru: "Недостаточно товара", "uz-Cyrl": "Товар етарли эмас", "uz-Latn": "Tovar yetarli emas", en: "Not enough stock"})`.
   `user_message(...)` va `ask(...)` ham şunday. Köp işlatiladigan xabarlarni bitta modulga yig'ing:
   `reject(import("msg").no_stock(nom, kerak))`. Tarjima qilinmaganini `irmoq check` aytadi.
   **Qoldiqni tekshirish** (1C'dagidek): `balances.<RegistrNomi>.get({...})`
   — registrning barcha o'lchovlari bilan, har bir resurs uchun joriy
   qoldiqni `decimal` qilib qaytaradi. `operative` — hujjat sanasi bugun
   bo'lsa `true`; 1C namunaviy konfiguratsiyalaridagidek qoldiqni odatda
   faqat `if operative { ... }` ichida tekshiring (o'tgan sana bilan
   o'tkazilgan hujjat tekshirilmaydi). Bitta tovar bir necha qatorda
   kelishi mumkin — avval miqdorlarni yig'ing (namuna: `documents/sale.yaml`).
   **Hujjat sanasidagi qoldiq**: `balances.<Registr>.get({...}, period)` — shu
   sanagacha bo'lgan harakatlar (orqa sana bilan inventarizatsiya kabi hujjatlar
   uchun; namuna: `configs/savdo/documents/inventory.yaml`).
   **Qoldiq manfiy bo'lmasin — `non_negative: true` (IRMOQ keyingi versiya).**
   Tovar, kassa, bank qoldig'i registrida resursga bitta qator yozing:
   `- {name: quantity, type: decimal, precision: 18, scale: 3, non_negative: true}`.
   Platforma uni o'zi tekshiradi — o'tkazishda ham, BEKOR QILISHDA ham (kirimni
   bekor qilish qoldiqni manfiy qilmaydi; orqa sana bilan o'tkazilgan sotuv ham
   ushlanadi). Yetişmagan hamma tovarni platforma bitta xabarda özi aytadi,
   skriptda miqdorni `balances.get` + `reject` bilan qayta tekşirmang. Qoldiq manfiy bo'lishi normal bo'lgan registrda (qarzlar,
   hisob-kitoblar) `non_negative: false` deb aniq yozing. `irmoq check` e'lon
   qilinmagan resursni ko'rsatadi. Foydalanuvchi "manfiy qoldiqqa ruxsat"
   sozlamasini so'rasa: bool konstanta e'lon qiling va
   `non_negative: {unless: allow_negative_stock}` yozing — konstanta yoqiq
   bo'lsa platforma tekshirmaydi (skriptdagi tekshiruv ham konstantani
   o'zi ko'rishi kerak).
   **Partiyalar / FIFO**: bitta tovarning BARCHA partiyalarini o'qish uchun
   `balances.<Registr>.list({item: ..., warehouse: ...})` — eng eskisi birinchi
   (o'lchovlar tartibida). Registr YAML'ida `lock_by: [item, warehouse]` bo'lishi
   shart. Bunday registrga orqa sana bilan yozilsa, platforma "ketma-ketlik
   buzildi" deb ogohlantiradi. Tannarx yoki boshqa natija `lock_by` siz
   registr qoldig'idan hisoblansa, unga `sequence: true` yozing; oddiy
   qoldiqqa (kassa, qarz) kerak emas. Qayta o'tkazishga qaysi hujjatlar kirishini
   platforma skriptdan aniqlaydi; adashsa hujjatga `sequence: true|false` yozing. Skriptda `document_id` (shu hujjat) va `period` (o'tkazish sanasi) ham bor.
   Harakat ham, skript ham yozmaydigan hujjatda (xizmat xati) ötkaziş tugmalari
   özi çiqmaydi; kerak bölsa `posting: true`, aksinça skriptli hujjatda
   yaşiriş uçun `posting: false`.
   To'liq namuna: `configs/savdo/documents/sale.yaml`.
6. **So'rov tili** (kerak bo'lganda): skript ichida bazadan o'qish —
   `query.run("SELECT ...", {Parametr: qiymat})`. Natija — qatorlar
   ro'yxati, har qator ustun nomi bilan (`rows[0].price`); decimal ustun
   `decimal` bo'lib keladi, ya'ni darhol `*`/`+` qilish mumkin. Faqat
   O'QIYDI (SELECT), yozish yo'q. Misol:
   ```
   rows := query.run("SELECT i.price AS price FROM Catalog.Items AS i WHERE i.id = &Id", {Id: row.item})
   if len(rows) != 1 { reject("tovar topilmadi") }
   summa := (decimal(row.quantity) * rows[0].price).round(2)
   ```
   Köp qator uçun tsikl içida sörov yubormang: ID'larni massivga yiğib,
   bitta sörovda `IN (&Ids)` bilan oling (IRMOQ keyingi versiya):
   ```
   ids := []
   for r in rows { ids = append(ids, r.item) }
   narxlar := query.run("SELECT i.id AS id, i.price AS price FROM Catalog.Items AS i WHERE i.id IN (&Ids)", {Ids: ids})
   ```
   Böş massivda `IN` heç narsa, `NOT IN` hamma qatorni beradi. Virtual
   jadval şartida ham işlaydi: `Balance(&D, item IN (&Items))`.
   Hujjat qatorlarini jadval qilib ham bersa böladi (IRMOQ keyingi versiya):
   sörovda ustunlar va turlari yoziladi, keyin oddiy jadvaldek ulanadi:
   ```
   qatorlar := query.run("SELECT r.item, r.qty * i.price AS summa FROM &Rows(item Catalog.Items, qty decimal(15,3)) AS r JOIN Catalog.Items AS i ON i.id = r.item", {Rows: rows})
   ```
   Eʼlon qilingan ustun har qatorda bölsin (qiymati böş bölişi mumkin),
   ortiqça ustunlar xalaqit bermaydi. `value_table` ham bölaveradi.
   **Muhim:** so'rov natijasi qulflanmaydi — qoldiqni tekshirish uchun
   `query.run` emas, `balances.<Registr>.get(...)` ishlating (5-band).
   Xuddi shu til hisobotda ham ishlatiladi: hisobot faylida `source:`
   o'rniga `query:` yozilsa, ustunlar, guruhlash va jami so'rov matnining
   o'zida bo'ladi (namuna: `reports/sales_by_customer.yaml`).
7. **Asosida kiritish** (1C: «Ввести на основании») — hujjat faylida:
   ```yaml
   based_on:
     - source: Receipt          # qaysi hujjat asosida
       script_inline: |
         fill.header.set({customer: source.supplier})
         for r in rows {        // `rows` — MANBA hujjatning tabel qismi
             fill.rows.add({item: r.item, quantity: r.quantity, price: r.price})
         }
   ```
   Manba hujjat sahifasida "Asosida kiritish: <Hujjat>" tugmasi paydo bo'ladi;
   bosilganda YANGI, hali saqlanmagan hujjat formasi to'ldirilgan holda
   ochiladi — foydalanuvchi ko'rib, o'zi saqlaydi. Skriptda: `source` —
   manba sarlavhasi (`id`, `number`, `posted` ham bor), manba tabel qismlari
   o'z nomi bilan, `fill.header.set({...})` va `fill.<Qism>.add({...})` —
   yangi hujjatni to'ldirish. Registrga yozish (`movements`/`entries`) bu
   skriptda YO'Q — u faqat to'ldiradi.
8. **Hujjat raqami** — hujjat faylida `numbering:` bo'limi bo'lsa, raqam
   hujjat saqlanganda AVTOMATIK beriladi (1C'dagi kabi), qo'lda kiritilmaydi
   va `header:` ichida `number` nomli maydon bo'lishi mumkin emas:
   ```yaml
   numbering:
     prefix: "SAL-"   # ixtiyoriy
     length: 6        # xona soni (standart 6)
     period: year     # none | year | month — raqam qachon 1'dan boshlanishi
   ```
   Natija: `SAL-2026-000001`. Har hujjat turi o'z hisoblagichiga ega.
   Hujjat o'chirilsa raqam bo'sh qoladi (uzilish bo'lishi mumkin) — bu
   1C'dagi xulqning o'zi. Namuna: `documents/sale.yaml`,
   `documents/receipt.yaml`.
9. **Yangi maydon/registr/hujjat/ma'lumotnoma qo'shishdan oldin** — shu
   papkadagi o'xshash mavjud faylni namuna sifatida oching va bir xil
   struktura/nomlash uslubida yozing (masalan yangi ma'lumotnoma —
   `catalogs/items.yaml`ning nusxasi, faqat `name`/`attributes`
   o'zgargan).
10. **Fayl va maydon nomlari — inglizcha, lotin harflarida** (`name`,
   `title`, `quantity`), hatto izohlar/`title`larning matni o'zbek yoki
   boshqa tilda bo'lsa ham. Bu — IRMOQ dvigatelining o'zi qanday nomlash
   kutishiga bog'liq qoida, tarjima emas. Fayl nomida apostrof (`'`),
   qo'shtirnoq va `* ? < > | : ;` belgilari bo'lmasin — dasturni yig'ib
   bo'lmaydi (`irmoq-build -check` buni aniq fayl nomi bilan aytadi).
11. **Har o'zgarishdan keyin tekshiring**: `irmoq-build -schema . -check`
   (IRMOQ yadro repozitoriysi ichidan: `go run ./cmd/irmoq-build -schema
   <sxema papkasi> -check`) — sxema xato bo'lsa, `.exe` yasalmasdan oldin
   ANIQ xato xabari chiqadi (qaysi fayl, qaysi qator, nima noto'g'ri).
   Xato xabarini AI yordamchingizga to'liq nusxa ko'chirib bering — u
   odatda muammoni bittasiga aniq ko'rsatadi.
12. **Dasturni yig'ish**: `irmoq-build -schema . -out MyAccounting.exe`.
   Dastur ishga tushganda o'z yonida `MyAccounting.db` faylini yaratadi.
   Brauzerda `http://127.0.0.1:8080/` oching — ma'lumotnomalar, hujjatlar va
   registrlar sxemangizdan avtomatik ko'rinadi (alohida interfeys yozish
   kerak emas): element qo'shing, hujjat yarating, o'tkazing va qoldiqni
   tekshiring.
   Sxemani o'zgartirib qayta yig'sangiz, dastur eski `.db` faylini
   ma'lumotnoma/hujjatdagi o'zgarish (yangi maydon, `id:` bilan nomni
   o'zgartirish) bo'lsa o'zi moslashtiradi (13-band); registr/hisoblar
   rejasi o'zgarsa ATAYLAB ishga tushmaydi — eski faylni zaxiralab
   qo'ying va yangi fayl bilan ishlang. Dastur o'zidan YANGIROQ
   versiya yaratgan faylni ham ochmaydi (dasturni yangilang).
   Batafsil: yadro repozitoriysidagi `standalone/README.md`.
13. **Konfiguratorning "▶ (qayta yuklash)" tugmasi ma'lumotnoma/hujjat
   o'zgarishini ko'chirib bazani YANGI qilmasdan moslashtiradi
   (2026-09-26).** Bu FAQAT `irmoqapi -schema <papka>` (Konfigurator
   rejimida) ishlaydi, `standalone` (12-band) qayta yig'ilganda EMAS.
   Yangi maydon qo'shish va (agar maydonda `id: barqaror-nom` berilgan
   bo'lsa) uni keyinchalik nomini o'zgartirish — ikkalasi ham ma'lumot
   yo'qotmasdan ishlaydi; `id:`siz nomi o'zgargan maydon eski qo'shish
   sifatida ko'riladi (eski ustun bo'sh, "yetim" qoladi). Registr/hisoblar
   rejasi/registrga o'xshash obyektlar o'zgarishi bunga kirmaydi — ular
   hamon yangi baza talab qiladi (Play xato beradi, hech narsa buzilmaydi).
14. **Tanlovni cheklash — `choice_filter` (2026-10-01).** `type: ref`
   (Catalog) maydonga qo'shiladi: formada shu maydon ro'yxati boshqa
   maydonga qarab toraytiriladi. Masalan, hujjatda tanlangan birlikka
   tegishli tovarlargina ko'rinsin:
   ```yaml
   - name: item
     type: ref
     ref: Catalog.Items
     choice_filter:
       - {field: unit, equals_field: unit}   # Items.unit == shu hujjatning `unit` maydoni
       - {field: kind, value: goods}         # yoki o'zgarmas qiymat (Items'da `kind` maydoni bo'lsa)
   ```
   Har shartda `equals_field` yoki `value`dan AYNAN bittasi. Bog'lovchi
   maydon bo'sh bo'lsa shart qo'llanmaydi; u o'zgarsa mos kelmay qolgan
   tanlov tozalanadi. Bu FAQAT interfeys qulayligi — saqlashda tekshirilmaydi;
   majburiy qoida kerak bo'lsa hujjat skriptida `reject(...)` yozing.
   **Hisob tanlovi — `in_hierarchy` (0.44).** `ref: ChartOfAccounts.X`
   maydonida tanlovni guruh(lar) ichidagi hisoblarga cheklaydi (nom yoki
   kod; ro'yxatda — biri yetarli; dasturda qo'shilgan hisob ham kiradi):
   ```yaml
   - name: account
     type: ref
     ref: ChartOfAccounts.Management
     optional: true
     choice_filter:
       - in_hierarchy: [acc_9400, acc_9100]
         except: [acc_9433]                # 0.67: guruh ichidan chiqarib tashlanadi (hisob yoki guruh)
   ```
   Maydon bosilganda hisoblar rejasi oynasi ochiladi: guruhlar daraxtda, faqat shu
   shart ruxsat bergan hisoblar.
   Skriptda shunday maydonni `query.account("Catalog.ExpenseItems", id,
   "account", "acc_9431")` o'qiydi: elementda bo'lmasa — guruhlarida
   (yuqoriga), hech qaerda bo'lmasa — standart hisob; `in_hierarchy`dan
   tashqari hisob o'tkazishda rad etiladi. Natija — hisob ID'si
   (`entries.X.add({debit: ...})`ga to'g'ridan-to'g'ri beriladi).
   **Qiymat formati — `pattern:` (2026-12-01).** Matn maydoniga (`type: string`)
   format qo'yish mumkin; u saqlashda, importda va skriptda tekshiriladi:
   ```yaml
   - name: tin
     type: string
     length: 20
     pattern: "^([0-9]{9}|[0-9]{14})?$"       # STIR 9 raqam, JŞŞIR 14 raqam yoki bo'sh
     pattern_message: {ru: "ИНН - 9 цифр", uz-Cyrl: "СТИР - 9 рақам", uz-Latn: "STIR - 9 raqam", en: "TIN: 9 digits"}
   ```
   Ifoda `^` bilan boshlanib `$` bilan tugashi SHART (aks holda qiymatning
   bir qismi mos kelib qoladi). Avval yozilgan noto'g'ri qiymatlar o'qiladi;
   ularni o'zgartirganda format so'raladi.
   **Ro'yxat tartibi va noyoblik (2026-12-01).** Ma'lumotnoma yoki hujjatga:

   ```yaml
   order_by: [report_order, title desc]   # ro'yxat va tanlov shu tartibda (foydalanuvchi ustunni tanlamaguncha)
   indexes:
     - {fields: [tin], unique: true}       # STIR takrorlanmaydi; bo'sh STIR ko'p bo'lishi mumkin
     - {fields: [title]}                   # oddiy indeks: qidiruv tezlashadi (har indeks yozishni sekinlashtiradi)
   ```

   Hujjatda yana ikkitasi bor (0.71): tizim maydoni `date` va jadval qismi maydoni. Kattalaşadigan hujjatda röyxat köp ajratiladigan
   maydonni sana bilan birga yozing - ajratilgan röyxat ham yangisidan boşlab darhol çiqadi:

   ```yaml
   indexes:
     - {fields: [customer, date]}          # xaridor böyiça röyxat, yangisi tepada
     - {fields: [rows.item]}               # skript "şu tovar qaysi hujjatlarda" deb sörasa (bitta indeksda bitta jadval, unique yöq)
   ```

   Havola (`ref`) maydoni bo'yicha tartib yo'q. Noyoblikni skriptda tekshirish himoya
   emas (ikki foydalanuvchi bir vaqtda yozishi mumkin) - faqat `unique: true`. Bazada
   allaqachon takror bo'lsa dastur ochiladi, lekin noyoblik yoqilmaydi va
   administratorga ogohlantirish chiqadi - takrorlarni tuzatib qayta ishga tushiring.
   **Yozishdan oldin tekshiruv va o'tkazishdan oldin savol (2026-12-01).**

   ```yaml
   before_write: |      # ma'lumotnoma yoki hujjat: har saqlashdan oldin (forma, REST, Excel importi)
     if object.tin == "" && object.pinfl == "" { reject("ИНН ёки ПИНФЛ киритинг") }
     if object.code == "" { set({code: "K-" + object.title}) }
   post_question: |     # hujjat: foydalanuvchi "Провести" bosganda (REST integratsiyada so'ralmaydi)
     total := decimal("0")
     for r in rows { total = total + r.amount }
     if total > decimal("100000000") { ask("Summa juda katta. O'tkazilsinmi?") }
   ```

   `object` - saqlanadigan yakuniy qiymatlar (tahrirda eski + yangi), hujjatda tabel
   qismlari o'z nomi bilan (`rows`), `is_new`, `id`, `user`, `query`, `constants`.
   Decimal maydon skriptda tayyor `decimal` son. `set({...})` saqlanadigan qiymatni
   o'zgartiradi (foydalanuvchi kiritgani kabi tekshiriladi). `reject(...)` - saqlanmaydi,
   matn foydalanuvchiga ko'rinadi. Noyoblikni bu yerda tekshirmang - `indexes:` ishlating.
   **Öçiriş, bekor qiliş va forma oçilişi hodisalari (IRMOQ keyingi versiya).**

   ```yaml
   before_delete: |     # maʼlumotnoma yoki hujjat: öçirişga belgilaşdan oldin
     n := query.privileged.run("SELECT COUNT(*) AS n FROM Document.Sale AS s WHERE s.customer = &C AND s.posted", {C: id})
     if n[0].n > 0 { reject("Bu mijozning ötkazilgan sotuvi bor: " + object.title) }
   before_unpost: |     # hujjat: ötkazişni bekor qilişdan oldin
     if object.exported { reject("Hujjat bankka yuborilgan: " + object.number) }
   on_open: |           # hujjat: forma oçilganda bir marta
     if is_new && header.note == "" { set_header({note: "Kassir: " + user}) }
     if !is_new && header.debt { user_message("Mijozning qarzi bor") }
   ```

   | Hodisa | Qaçon işlaydi | Rad eta oladimi |
   |---|---|---|
   | `before_delete` | forma, röyxat, REST yoki sörov tilidagi DELETE yozuvni belgilaganda | ha, `reject(...)` |
   | `before_unpost` | «Ötkazişni bekor qiliş» bosilganda va ötkazilgan hujjat öçirişga belgilanganda (`before_delete` dan oldin) | ha, `reject(...)` |
   | `on_open` | hujjat formasi oçilganda; saqlaşdan keyin qayta işlamaydi | yöq |

   Birinçi ikkitasida `object` - bazadagi yozuv: sxemadagi maydonlar, hujjatda yana `date`, `posted`, `number`, `state`; tabel
   qismlari öz nomi bilan, `id`, `user`, `query`, `constants`. Qiymat özgartirilmaydi (`set` yöq). Hodisa quyidagilarda işlamaydi:
   belgini oliş, ötkazilgan hujjatni tahrirlab qayta ötkaziş, ketma-ketlikni tiklaş, bazalar almaşuvi, 1C sinxronlaşi, işlov va
   HTTP servis skriptlari. Ötkazilgan hujjat tahririni taqiqlaş uçun `before_write` yozing. `before_unpost` bor hujjatga
   `posting: false` qöyib bölmaydi. `on_open` muhiti `on_change` niki (`header`, `set_header`, `set_rows`, `add_row`,
   `clear_rows`, `section_rows`), qöşimça `is_new`, `id`, `user`. Saqlangan hujjatda `set_...` xato beradi: `if is_new { ... }`
   içiga yozing. «Nusxalaş» va «Asosida» bilan oçilgan formada ham `is_new` - `true`, qiymatlar esa allaqaçon bor: avval
   böşligini tekşiring. REST orqali kiritilgan hujjatda va POS ekranida `on_open` işlamaydi - majburiy qiymatni `before_write` da qöying.
   **Ranglar va hujjat tugmalari (2026-12-06).** `app.yaml` da standart beriladi
   (foydalanuvchi "Система" -> "Внешний вид"da o'zgartira oladi):
   ```yaml
   ui:
     theme: 1c-taxi        # default | 1c-taxi | emerald | graphite | ocean
     form_actions: both    # bottom (standart) | top | both
     number_group: space   # space | none | comma | dot | apostrophe (berilmasa - interfeys tili bo'yicha)
     number_decimal: comma # comma | dot (berilmasa - interfeys tili bo'yicha)
     number_zeros: hide    # hide (standart): 590 000 | show: 590 000,00
     nav_style: popover    # sidebar (standart): bo'lim tarkibi chapda, uning ostida |
                           # popover: bo'lim bosilganda o'ngda bir necha ustunli keng panel
   ```
   Sonlar ko'rinishi faqat ekranda: bazadagi qiymat o'zgarmaydi, kiritishda nuqta ham, vergul ham qabul qilinadi.
   Menyu bo'limida (`subsystems/*.yaml`) `important: [Document.X]` - obyekt o'z guruhi tepasida, qalin;
   `hide_create: [Document.X]` - hujjat "Создать" blokida chiqmaydi (ro'yxati bo'limda qoladi). Ikkalasini
   Konfiguratorda podsistemaning "Командный интерфейс" vkladkasida belgilash mumkin, menyu uslubini - "Общие"da.
   **1C bazasidan o'qish (2026-12-06).** `app.yaml` da ulanish nomi e'lon qilinadi
   (manzil va parol sxemada EMAS - administrator "Система -> Подключение к 1С"da kiritadi):
   ```yaml
   onec_sources:
     - name: buh
       synonyms: {ru: "1С:Бухгалтерия"}
   ```
   Ishlov yoki "asosida kiritish" skriptida (1C obyekt nomlari - OData nomlari):
   ```
   items := onec.buh.list("Catalog_Номенклатура", {filter: "DeletionMark eq false", all: true})
   doc := onec.buh.get("Document_РеализацияТоваровУслуг", guid)   // topilmasa undefined
   for r in doc.Товары { total = total + r.Сумма }                // sonlar - decimal
   ```
   Faqat o'qiydi. Obyekt 1C'da "Настройка стандартного интерфейса OData"da belgilangan bo'lishi kerak.
   **O'zgarishlar tarixi (2026-12-07).** Ma'lumotnoma yoki hujjatda `history: true` - har o'zgarishdan keyin
   obyektning to'liq holati versiya bo'lib saqlanadi; formadagi "История" oynasida har versiya oldingisidan
   farqi bilan ko'rinadi (kim, qachon, qaysi maydon edi -> bo'ldi, qaysi qator qo'shildi yoki o'chirildi).
   Moliyaviy hujjatlar va muhim ma'lumotnomalar uchun yoqing.
   **Ishlovda hujjat yaratish (2026-12-07).** `catalogs.X.add` va `documents.X.add` yangi id'ni qaytaradi,
   hujjat shu ishlovda yaratilgan elementga havola qila oladi. Hammasi ishlov tugagach bitta tranzaksiyada
   yoziladi (biror xato - hech narsa yozilmaydi). `post: true` - yozilgach odatdagi o'tkazish; skript `reject`
   qilsa hujjat qoralama bo'lib qoladi va natijada sababi bilan ko'rinadi. Registrga harakatni ishlovdan
   to'g'ridan-to'g'ri yozib bo'lmaydi - faqat hujjat o'tkazish orqali.
   ```
   sup := catalogs.Counterparties.add({title: "Ta'minotchi", tin: "123456789"})
   documents.Receipt.add({
       header: {supplier: sup, date: "2026-01-01T00:00:00Z"},
       sections: {rows: [{item: item, quantity: decimal("5"), price: decimal("10.00")}]},
       post: true
   })
   ```
   **Ma'lumotnomani 1C bilan sinxronlash (2026-12-07).** Ma'lumotnoma YAML'ida `onec:` bo'limi -
   ro'yxat sahifasida "Синхронизировать с 1С" tugmasi paydo bo'ladi (avval "Проверить" - hech narsa
   yozmaydi). 1C'ga hech narsa yozilmaydi.
   ```yaml
   attributes:
     - {name: onec_id, id: item-onec-id, type: string, length: 36, optional: true}  # 1C Ref_Key
   indexes:
     - {fields: [onec_id], unique: true}           # majburiy
   onec:
     source: buh                                   # app.yaml onec_sources
     object: Catalog_Номенклатура                  # 1C OData obyekti
     key: onec_id
     groups: true                                  # 1C guruhlari -> hierarchical: true ma'lumotnoma
     filter: "IsFolder eq false"                   # ixtiyoriy OData $filter (guruhlarsiz ma'lumotnomada)
     fields:
       title: Description                          # oddiy xossa
       sku: Артикул
       unit: {ref: ЕдиницаИзмерения_Key}           # havola: nishon ma'lumotnomada ham onec: bo'lsin
       vat_rate: {value: СтавкаНДС, map: {НДС12: "12", БезНДС: "0"}}
     match: [sku]                                  # onec_id bo'sh mavjud elementni biriktirish
   ```
   Majburiy rekvizitlarning hammasi `fields` da bo'lishi kerak. Havola qilingan ma'lumotnomalar avval va
   birga (bitta tranzaksiyada) sinxronlanadi. 1C'da o'chirishga belgilangan element IRMOQ'da ham belgilanadi;
   yaroqsiz qiymat (uzun matn, pattern, topilmagan havola, band noyob qiymat) - element o'tkazib yuboriladi
   yoki ixtiyoriy maydon bo'sh qoladi, sababi hisobotda. Tayyor namuna: Savdo `catalogs/` (Units, Items,
   Counterparties, Warehouses, Contracts).
   **Hujjatni 1C hujjatidan to'ldirish (2026-12-07).** Hujjat YAML'ida `based_on` ga 1C manbasi -
   ro'yxat sahifasida "Из 1С: ..." tugmasi: 1C hujjatlari ro'yxati (davr, raqam bo'yicha qidiruv) -> tanlangan
   hujjatdan qoralama forma. Qoralama saqlanmaydi, foydalanuvchi tekshirib saqlaydi.
   `key` e'lon qilingan manba uchun ro'yxatda "Синхронизировать с 1С" ham chiqadi: davrdagi barcha yangi 1C
   hujjatlari shu skript bilan birdaniga yaratiladi (va ixtiyoriy o'tkaziladi), avval olinganlari o'tkazib
   yuboriladi. Skript to'ldirmaydigan majburiy maydonlar (masalan kassa/hisob) oynada bir marta so'raladi.
   ```yaml
   header:
     - {name: onec_id, id: sale-onec-id, type: string, length: 36, optional: true}   # 1C hujjati GUID'i
   based_on:
     - onec: buh
       object: Document_РеализацияТоваровУслуг
       filter: Posted eq true                       # ixtiyoriy: tanlash oynasidagi shart
       list: {number: Number, date: Date, counterparty: Контрагент/Description, amount: СуммаДокумента}
       key: onec_id                                 # avval olingan hujjat haqida ogohlantirish
       missing: ask                                 # auto | ask | sync
       script_inline: |
         fill.header.set({customer: onec_ref("Counterparties", source.Контрагент_Key)})
         for r in source.Товары {
           fill.rows.add({item: onec_ref("Items", r.Номенклатура_Key), quantity: r.Количество, price: r.Цена})
         }
   ```
   `onec_ref(ma'lumotnoma, guid)` - IRMOQ elementi (ma'lumotnomada `onec:` bo'lishi kerak). Topilmasa:
   `auto` - hujjat saqlanganda 1C ma'lumoti bilan yaratiladi, `ask` - formada har biri uchun tanlov (yaratish /
   mavjudini tanlash / qatorlarni olib tashlash), `sync` - avval ma'lumotnoma sinxronlanadi. 1C sanasi hujjat
   sanasiga o'zi yoziladi. Tayyor namunalar: Savdo `documents/` (Sale, Purchase, CustomerReturn, CashIn,
   CashOut) va `modules/onec_buh.tengo` (QQS stavkasi, "Сумма включает НДС").
   **1C yoki Excel'dan qatorlarni qo'yish (2026-12-06).** Hech narsa yozish shart emas:
   foydalanuvchi 1C/Excel jadvalini nusxalab (Ctrl+C), hujjat jadvalida Ctrl+V bosadi.
   Ustunlar sarlavha bo'yicha topiladi - shuning uchun maydonlarga 1C'dagi kabi ruscha
   sinonim bering (`synonyms: {ru: "Количество"}`), shunda 1C nusxasi o'zi mos keladi.
   Ma'lumotnoma qiymati nomi, artikuli yoki boshqa matn maydoni bo'yicha qidiriladi.
   **Ofisda bir nechta kompyuter (2026-12-01).** Bitta kompyuter server bo'ladi:

   ```
   Savdo.exe service install -- -db D:\Savdo\Savdo.db -addr 0.0.0.0:8080   (administrator sifatida)
   Savdo.exe service start
   ```

   Dastur va bazani alohida papkaga qöying (masalan `C:\Savdo`): xizmat öz hisobida işlaydi va faqat şu papkaga yozadi.
   Zaxira boşqa papkaga yozilsa, u yerga ruxsatni qölda bering (`NT SERVICE\<nom>`; tarmoqdagi papkaga - kompyuter hisobi).
   Kompyuter yoqilganda baza o'zi ishga tushadi, boshqa kompyuterlar brauzerda
   `http://<server IP>:8080/` ochadi (Launcher'da "Локальная сеть" belgisi ham shu).
   Tarmoqdan kirish uchun foydalanuvchilar SHART: ular yaratilmaguncha baza faqat
   server kompyuterining o'zida (127.0.0.1) ochiladi. Holat: `service status`,
   o'chirish: `service uninstall`. Jurnal - dastur yonidagi `<nom>-service.log`.
   **Rasm, formatlangan matn va bo'ysunuvchi ma'lumotnoma (2026-12-01).**

   ```yaml
   - {name: photo, type: string, format: image, optional: true}      # tovar rasmi (PNG/JPEG/GIF/WebP, 5 MB gacha)
   - {name: terms, type: string, format: richtext, optional: true}   # qalin, kursiv, ro'yxat
   ```

   ```yaml
   kind: catalog
   name: Contracts
   owner: Counterparties     # har shartnoma bitta kontragentga tegishli (elementda "Владелец" rekviziti)
   ```

   Hujjatda kontragent va shartnoma maydoni bo'lsa, shartnoma tanlovi avtomatik shu
   kontragent bo'yicha toraytiriladi (kontragent tanlanmagan - ro'yxat bo'sh).
   Kontragentga ikki havola bo'lsa (masalan xaridor va to'lovchi) - `choice_filter`
   bilan qaysi biri ekanini ko'rsating.
15. **Zaxira nusxa (SQLite).** `MyAccounting.exe -backup zaxira\` — baza
   ishlab turganda ham izchil nusxa oladi (nom vaqtdan hosil bo'ladi,
   `-backup-keep 7` eng yangi 7 tasini qoldiradi). Tiklash: dasturni
   to'xtatib `MyAccounting.exe -restore zaxira\fayl.db` — joriy baza
   o'chirilmaydi, `.before-restore-...` nomiga suriladi.

## Bu papkada kind: turlari nima uchun ishlatiladi

- `catalog` — o'zgarmas (yoki kamdan-kam o'zgaradigan) ro'yxatlar:
  mahsulotlar, birliklar, kontragentlar, ombor va hokazo.
- `register` — vaqt bo'yicha to'planadigan qoldiq/aylanma (masalan ombor
  qoldig'i) — hujjat postланganda `movements.<Nom>.add(...)` orqali
  yoziladi, hech qachon to'g'ridan-to'g'ri UPDATE qilinmaydi.
- `document` — bitta xo'jalik operatsiyasi (savdo, kirim, chiqim): sarlavha
  maydonlari (`header`) + jadval qismlari (`tabular_sections`) +
  qaysi registr/hisoblar rejasiga ta'sir qilishi (`post_registers`/
  `post_ledgers`/`post_info_registers`) + shu ta'sirni yozuvchi skript.
- `chart_of_accounts` / `accounting_register` — agar sizga to'liq
  bухгалтерия (Bosh kitob, debit/kredit) kerak bo'lsa: birinchisi hisoblar
  ro'yxatini (masalan "10_01 — Xomashyo", "60_01 — Yetkazib beruvchilar")
  e'lon qiladi, ikkinchisi shu hisoblar orasida provodka yozadigan
  registrni.

Muhim: yangi `kind:` turi (yuqoridagi ro'yxatda yo'q) kerak bo'lib
qolganini his qilsangiz — odatda bu noto'g'ri belgi. Deyarli har doim
kerakli narsa MAVJUD `kind:`ga yangi maydon/bo'lim sifatida qo'shiladi.
AI yordamchingizga aynan shu savolni bering: "buni mavjud kind: turlaridan
biriga qo'shib bo'ladimi?" — deyarli har doim javob ha bo'ladi.
16. **Rollar va ruxsatlar — `roles/<nom>.yaml` (2026-10-01).** Kim nimani
   ko'ra olishi va o'zgartira olishini rol belgilaydi. Namunalar:
   `roles/storekeeper.yaml`, `roles/accountant.yaml`.
   ```yaml
   kind: role
   name: Storekeeper
   permissions:
     catalogs:  {Items: [read, write], Units: [read]}
     documents: {Receipt: [read, write, post]}     # post = o'tkazish, bekor qilish, o'zgartirish
     registers: {Stock: [read]}
     reports:   {StockByItem: [run]}
     system:    [query, ai]                        # query: so'rov konsoli (u hamma narsani o'qiydi!);
                                                   # ai: SI yordamchi chati (faqat shu rol o'qiy oladigan obyektlar)
   ```
   Ötkaziş huquqini böliş (IRMOQ 0.59). `post` hammasini beradi. Kassir ötkazsin-u bekor qila olmasin desangiz, `post`
   örniga `post_only` yozing va faqat keraklisini qöşing:
   ```yaml
   documents:
     CashIn:  [read, write, post_only]             # faqat ötkazadi, sanasi bugundan oldin bölmasa
     CashOut: [read, write, post_only, unpost]     # + bekor qiladi va ötkazilganni öçirişga belgilaydi
     Sale:    [read, write, post_only, edit_posted, backdate]  # + ötkazilganni özgartiradi, orqa sana bilan ötkazadi
   ```
   `edit_posted` uçun `write` ham kerak. `post` yonida bu amallarni yozib bölmaydi (sxema xatosi). Huquqlar qöşiladi:
   bir foydalanuvçining boşqa rolida yoki `"*"` qatorida `post` bölsa, `post_only` hech narsani çeklamaydi.
   Guruhlar: `catalogs`, `documents`, `registers`, `info_registers`,
   `accounting_registers`, `charts` (`read`/`write`; hujjatda yana `post`),
   `reports`, `dashboards` (`run`). `"*"` — guruhdagi hamma obyekt.
   `admin` nomli rol ichki (hamma narsaga ruxsat, foydalanuvchilar va
   Konfigurator) — uni YAML'da e'lon qilib bo'lmaydi. Foydalanuvchilarni
   dasturning "Foydalanuvchilar" sahifasidan yarating: **birinchi yaratilgan
   foydalanuvchi avtomatik admin bo'ladi va kirishni yoqadi** (shundan oldin
   dastur parolsiz ochiq). Hujjatda yozish/o'tkazish ruxsati bo'lsa, unda
   tanlanadigan ma'lumotnomalarni o'qish ruxsati ham kerak. Qator darajasi
   (RLS): rolda `row_access` (faqat o'z xaridori, o'z tovari, o'z hisoblari) va
   `hidden_fields` (maydonni yashirish) - namunalar `roles/regional_seller.yaml`,
   `roles/items_clerk.yaml`. Skript içidagi `query` (forma buyrug'i, `on_change`,
   töldiriş, `before_write`, işlov, çop şakli) ham faqat foydalanuvçiga ruxsat
   etilgan qatorlarni öqiydi (IRMOQ 0.61), alohida şart yoziş kerak emas. Ötkaziş
   skripti (`script`) hammasini öqiydi. Tekşiruvga hamma qator kerak bölsa
   (masalan umumiy çegara), `query.privileged` yozing - natijasini
   foydalanuvçiga körsatmang (`Sale`, `before_write`):
   ```
   open := query.privileged.run("SELECT COUNT(*) AS n FROM Document.Sale AS s WHERE s.customer = &C AND s.posted = FALSE", {C: object.customer})
   if is_new && open[0].n >= 10 { reject("Bu xaridorda tugallanmagan sotuvlar köp") }
   ```
   Takror kodni skriptda tekşirmang: `indexes:` da `unique: true` hammaga işlaydi.
   `hidden_fields` skript söroviga taʼsir qilmaydi: yaşirin maydonni skript formaga
   çiqarmasin (xabar va oçiq maydonga yozişni `irmoq check` aytadi). Foydalanuvchilar fayli baza yonida (`<baza>.auth.json`), `-backup`
   uni ham saqlaydi.

17. **Hujjatlar jurnali — `journals/<nom>.yaml` (1C «Журнал документов»).** Bir nechta hujjat
    turini bitta ro'yxatda ko'rsatadi; bazaga ta'siri yo'q, ruxsat har hujjat turi bo'yicha.
    1C «Банковские выписки» kabi oyna (IRMOQ 0.16) - davr, tanlov, kirim/chiqim ustunlari va
    pastida qoldiq:

    ```yaml
    kind: journal
    name: MoneyDocs
    documents: [CashIn, CashOut]
    period: day                     # day - bugun, month - joriy oy, all - hamma kun (yo'q bo'lsa davr filtri yo'q)
    filters: [cash_account]         # sarlavha maydoni (ref/enum/string/bool); maydoni yo'q hujjat turi filtrda chiqmaydi
    columns:
      - counterparty                # umumiy sarlavha maydoni
      - {name: income, synonyms: {ru: "Поступление"}, from: {CashIn: amount}}
      - {name: expense, synonyms: {ru: "Списание"}, from: {CashOut: amount}}
    summary:                        # pastda: boshlang'ich qoldiq, kirim, chiqim, oxirgi qoldiq
      register: Cash                # faqat type: balance registr
      resource: amount
      dimensions: {cash_account: cash_account}   # registr o'lchovi: jurnal filtri
    ```

    Ro'yxat va qoldiq bitta sana bo'yicha - hujjat sanasi (18-band).

18. **Hujjat sanasi (`date`, 1C «Дата документа», IRMOQ 0.16).** Har hujjatda tizim maydoni -
    sarlavhada e'lon QILINMAYDI (`date` nomli maydon - sxema xatosi). Formada «Номер ... Дата ...»
    qatorida; yangi hujjatda joriy vaqt. O'tkazishda harakatlar shu sana bilan yoziladi (alohida
    «o'tkazish sanasi» yo'q), ro'yxat va jurnal shu sana bo'yicha tartiblanadi va filtrlanadi.
    Bosma shaklda `{date}` (faqat kun): `heading: "Счёт-фактура № {number} от {date}"`. API'da
    `"header": {"date": "2026-11-15T10:00:00Z"}`; `POST .../post` da `period` berilmasa hujjat
    sanasi olinadi. Skriptda `header.date`.

19. **Yagona tashkilot/ombor - maydonni yashirish (`auto_single`, 1C «Несколько организаций», IRMOQ 0.16).**
    `ref: Catalog.X` maydoniga `auto_single: true`: ma'lumotnomada bitta faol element bo'lsa forma uni
    yangi hujjatga o'zi qo'yadi va maydonni ko'rsatmaydi (ikkinchisi qo'shilgach maydon yana ko'rinadi):

    ```yaml
    header:
      - {name: organization, type: ref, ref: Catalog.Organizations, auto_single: true}
    ```

20. **Uzoq ishlov - fonda (`background: true`, IRMOQ keyingi versiya).** Minglab element yoki hujjat
    yaratadigan ishlov oddiy holda 60 soniyada to'xtatiladi. Fonda bajarilsin desangiz:

    ```yaml
    kind: processor
    name: RecalcPrices
    background: true
    timeout: 30m          # ixtiyoriy, standart 1 soat
    script_inline: |
      list := query.run("SELECT i.id AS id FROM Catalog.Items AS i", {})
      for k, row in list {
        progress(k + 1, len(list), "narxlar")   // foydalanuvchi progress chizig'ini ko'radi
        // ...
      }
    ```

    Foydalanuvchi sahifadan chiqib keta oladi, ishni bekor qila oladi (bekor qilinsa hech narsa yozilmaydi);
    natija skript tugagach bitta tranzaksiyada yoziladi.

21. **Hisoblanadigan maydon va shartli forma (IRMOQ keyingi versiya).**

    ```yaml
    header:
      - {name: kind, type: enum, values: [goods, service]}
      - {name: warehouse, type: ref, ref: Catalog.Warehouses, optional: true,
         visible_when: [{field: kind, equals: goods}], required_when: [{field: kind, equals: goods}]}
      - {name: total, type: decimal, precision: 18, scale: 2, formula: "sum(rows.amount)"}
    tabular_sections:
      rows:
        - {name: amount, type: decimal, precision: 18, scale: 2, formula: "quantity * price"}
    ```

    Formula faqat arifmetika (`+ - * /`, `round(x, 2)`, `abs`, `min`, `max`, sarlavhada `sum(qism.ustun)`);
    murojaat faqat OLDIN yozilgan maydonga. Qiymatni dastur o'zi hisoblaydi - foydalanuvchi o'zgartira olmaydi.
    Bölişli formulada böluvçi böş yoki nol bölsa: `optional: true` maydon böş qoladi va hujjat saqlanadi (masalan
    `{name: monthly, ..., optional: true, formula: "amount / months"}`), majburiy maydonda saqlaş rad etiladi.

22. **Kelishuv (согласование, IRMOQ keyingi versiya).** Hujjatni o'tkazishdan oldin rahbar (va kerak bo'lsa
    boshqalar) kelishishi kerak bo'lsa:

    ```yaml
    approval:
      require_for_post: true
      steps:
        - {name: head, role: Manager, synonyms: {ru: "Руководитель"}}
        - {name: finance, role: Finance, when: [{field: amount, gte: "1000"}]}
    ```

    Rol `roles/` papkasida bo'lishi shart. Qadamlar tartib bilan; `when` bajarilmasa qadam o'tkazib yuboriladi.
    Hujjat mazmuni (sarlavha, qatorlar, sana kuni) o'zgartirilsa kelishuv qaytadan kerak bo'ladi. `require_for_post: true`
    hujjatni o'tkazilgandan keyin o'zgartirish uchun avval o'tkazish bekor qilinadi, keyin qayta kelishiladi.

23. **Filiallar bilan almashuv (IRMOQ keyingi versiya).** Bir nechta bazada (markaz, filial, ombor) bir xil
    ma'lumotnoma va hujjatlar bilan ishlansa:

    ```yaml
    kind: exchange_plan
    name: Branches
    content: [Catalog.Units, Catalog.Items, Document.Receipt]
    ```

    Hujjat raqamlari to'qnashmasligi uchun hujjatda `numbering: {prefix: "R-", base_prefix: true}`, har bazada
    "Обмен данными" sahifasida o'z prefiksi (masalan HQ, B1). Hujjat havola qiladigan ma'lumotnomalar ham rejaga
    kirishi kerak. Barcha bazalar bir xil konfiguratsiya versiyasida bo'lishi shart.

    Uç va undan köp baza faqat bitta markaz orqali ulanadi: markazda şu sahifada «Bu baza - markaz» belgisi qöyiladi, har
    filialda faqat markaz tuguni böladi (filial-filial ulanmaydi). Bir yozuvni ikki baza özgartirsa markazniki qoladi,
    almaştirilgani ikkala bazada «Uçraşgan tahrirlar» röyxatida körinadi. Bu YAML'da emas, bazaning sozlamasida.

24. **Tayyor yordamçilar (IRMOQ keyingi versiya).** Qayta yozmang - skriptda bor:

    ```
    if !is_filled(header.customer) { reject("Xaridor tanlanmagan") }
    jami := group_sum(rows, ["item"], ["quantity", "amount"])      // tovar böyiça yiğiş (Свернуть)
    for r in sort_by(jami, "amount", true) { ... }                 // kamayiş tartibida
    narx := query.slice_last("InfoRegister.Prices", {item: r.item}, period)
    nomi := query.title("Catalog.Items", r.item)
    reject("Qoldiq yetmaydi: " + nomi + ", kerak " + fmt_num(kerak, 3))
    matn := amount_in_words(header.total, "uz-Latn")              // "Bir ming ... söm 00 tiyin"
    t := value_table(["item", "qty"])                            // ТаблицаЗначений: add, find, total, sort, group_by
    for r in rows { t.add({item: r.item, qty: r.quantity}) }
    jami_miqdor := t.total("qty")                                // decimal, aniq
    farq := text_distance("Alfa MChJ", "Alfa MCHJ")              // 1 - nomdagi xato (IRMOQ 0.46)
    if text_similarity(a, b) >= decimal("85") { ... }            // öxşaşlik foizi; harfni özingiz keltiring (text.to_lower)
    // Poçtadan buyurtma (app.yaml mailboxes; server va parol "Настройки -> Почтовые ящики" da):
    olingan := []                                                // avval olingan xatlar id'lari
    for r in query.run("SELECT d.mail_id FROM Document.Order AS d", {}) { olingan = append(olingan, r.mail_id) }
    for m in mail.receive("orders", {skip: olingan}) { ... m.from, m.subject, m.text, m.attachments ... }
    // Röyxatni отбор bilan oçiş (IRMOQ 0.47):
    havola := link.list("Document.Sale", {customer: header.customer})   // "#/document/Sale?customer=..."
    notify("role:Manager", "Yangi buyurtma", havola)                     // bildirişnomada "Открыть"
    open_list("Document.Sale", {customer: params.customer})              // faqat işlovda: bajarilgaç oçiladi
    ```

    Umumiy modulda (`modules/*.tengo`) global'lar körinmaydi: `irmoq := import("irmoq")`, keyin
    `irmoq.decimal(...)`, `irmoq.to_num(...)`. Matn bilan işlaş - `text := import("text")`, JSON - `import("json")`
    (sonlar decimal). Öz özgaruvçingizni `year`, `min`, `total` deb atasangiz bölaveradi - yordamçilar
    `year_of`, `min_of` kabi boşqa nomda.

25. **Forma bilan işlaş (IRMOQ keyingi versiya).** `on_change` skriptida jadval qismi: `section_rows("rows")`
    (joriy qatorlar), `set_rows("rows", [...])`, `add_row("rows", {...})`, `clear_rows("rows")`. Formada tugma -
    `form_commands: [{name, synonyms, script}]` (masalan "Qoldiq böyiça töldiriş"; namuna - `documents/sale.yaml`).
    Forma oçiq turganda özi yangilanib turadigan qiymat (kurs, qoldiq, holat) - şu buyruqqa `every: 10s` (`1s` dan `24h` gaça,
    IRMOQ 0.67): `{name: rate, every: 1m, button: false, script: ...}`. `button: false` - tugmasiz; skriptdagi `stop_timer()`
    keyingi takrorlarni töxtatadi. Faqat ötkazilmagan hujjat formasida işlaydi; foydalanuvçi yozayotgan maydonga tegmaydi.
    Fon işi emas: forma yopilsa töxtaydi, jadval böyiça iş - `kind: scheduled_job`.
    Forma skripti bazaga yozmaydi, buxgalter natijani körib saqlaydi. Köplab tovar tanlaş - `pick:`,
    qisqa matn ustuni (`length: 4` gaça, masalan tabel kunlari) tor çiqadi (0.67), şundaylar 8 tadan köp bölsa birinçi ustun surilmaydi;
    şartli rang - `list_format:`, "Перейти" tugmasi (kontragentning sotuvlari) -
    `related: [{name: sales, open: Document.Sale, filter: {customer: $id}}]`, bosma şaklda `{customer.tin}`, `{const.company_name}`, `{words:total}` (valyuta bilan: `{words:total:USD}`; kod havoladan: `{words:amount:cash_account.currency.code}`).
    Ogohlantiriş (rad etmasdan): `user_message("...")` - ötkazişda faqat muvaffaqiyatli yozilgandan keyin çiqadi.
26. **Taşqi tizimga yuboriş (IRMOQ keyingi versiya).** E-hisob-faktura, kassa çeki, SMS - ötkaziş skriptida
    `outbox.send("soliq", {path: "/invoices", body: {...}, key: "inv-" + document_id})`. Manzil nomi `app.yaml` da
    (`outbox_endpoints: [{name: soliq}]`), URL va kalit - administrator "Исходящие сообщения" sahifasida (sxemaga
    yozilmaydi). Xabar ötkaziş bilan birga saqlanadi va keyin yuboriladi; ötkaziş rad etilsa - hiç narsa ketmaydi.
    `key` ni har doim bering: hujjat bekor qilinib qayta ötkazilganda xabar takror yuborilmaydi. Pul - `decimal(...)`.
    Ötkaziş skriptida `http.post` yöq - taşqariga faqat `outbox` orqali.
27. **Bosma şakl maketi (IRMOQ keyingi versiya).** `print_forms[]` hujjatda va maʼlumotnomada (narxnoma, kartoçka) yoziladi. `print_forms[].layout`: `page` (A4/A5/A3/A6/LETTER, `landscape`,
    yoki `width`/`height` mm - masalan 80 mm çek), `columns` (ustunlar kengligi, mm), `areas` (nomli sohalar: qatorlar,
    kataklar - `text`, `span`, `bold`, `italic`, `size`, `align`, `border: all|TB|...`, `fill: "#eeeeee"`). Skriptsiz
    sohalar tartibda çiqadi, `each: rows` - har qator uçun (`{n}`, qator ustunlari). Murakkab şakl - `script`:
    `sheet.put(layout.area("row", {item: query.title("Catalog.Items", r.item), sum: fmt_num(s, 2)}))`, `sheet.new_page()`.
    Şapka `repeat: true` bölsa, jadval keyingi sahifaga ötganda uning boşida takrorlanadi. Pastga birlaştiriş - `rowspan: 2`
    (keyingi qatorda band ustun uçun katak YOZILMAYDI), rasm - `image: templates/logo.png` yoki `image: "{const.logo}"` (`format: image`
    maydoni), jami - `{sum:rows.amount}`. Brauzerda va "Скачать PDF" da bir xil körinadi (namunalar - `documents/sale.yaml`: Waybill, Receipt80).
28. **HTML şablon (IRMOQ keyingi versiya).** Bosma şaklda `html: |` yoki formada `form: {html: [{name, title, template}]}`.
    Go şablon tili: `{{.Header.customer}}`, `{{index .Header "customer.tin"}}`, `{{range .Sections.rows}}{{.n}} {{.item}}{{end}}`,
    `{{if ...}}`, `{{with ...}}`. Qiymatlar tayyor matn (son, sana, havola nomi) va avtomatik ekranlanadi. `<script>` işlamaydi
    (sahifa skriptsiz körsatiladi), faqat `<style>` va oddiy HTML. Namunalar - `documents/sale.yaml` (InvoiceHTML, Summary),
    `catalogs/items.yaml` (Card).
29. **Dasturni özidan yangilaş (IRMOQ 0.25).** Qadoqlangan dastur (`irmoq pack`) özini yangilay olişi uçun
    `app.yaml` ga `update: {product: savdo}` (kiçik lotin harf, raqam, `-`, `_`) qöşiladi; ixtiyoriy `url:` -
    imzolangan tavsif manzili, `public_keys:` - öz imzo kalitingiz (base64). Yangi reliz `irmoq sign -key <kalit>
    <Dastur>.exe` bilan imzolanadi (yonida `<Dastur>.exe.update.json`); foydalanuvçi uni "Система -> Обновление
    программы" sahifasida tanlaydi. Maxfiy kalitni repozitoriyga qöymang.
30. **Testlar (IRMOQ 0.26).** `tests/<nom>.tengo` - har test yangi vaqtinçalik bazada; `irmoq test -schema .`
    bilan işlatiladi (xato bölsa 1 kodi bilan tugaydi). Yordamçilar: `catalogs.X.create`, `documents.X.create/post/unpost`,
    `registers.X.balance`, `reports.X.run`, `query(...)`, `users.add(nom, [rollar], {atributlar})`, `login`/`logout`,
    `clock.set`; tekşiruvlar `assert.equal/ok/fails/role_can`. Özgariş kiritgandan keyin testlarni işlating.
    Röyxat va misollar - `docs/config_tests.md`, namunalar - Savdo `tests/`.
31. **Qöllanma (IRMOQ 0.26).** `help/index.<til>.md` (umumiy) va `help/<guruh>/<Obyekt>.<til>.md` ("?"
    tugmasi, masalan `help/documents/Sale.ru.md`); 4 til: ru, uz-Cyrl, uz-Latn, en. Markdown, HTML işlamaydi.
    Konfiguratorda obyektning "Справка" vkladkasi; kuçga kiriş "▶" bilan.
32. **Fayldan yuklaş (IRMOQ 0.27).** Işlov parametri `type: file` - skriptda `params.<nom>.text` (UTF-8 yoki
    Windows-1251 özi aniqlanadi), `name`, `size`, `bytes`. `result:` (ustunlar) berilsa işlov ikki qadamli: "Прочитать" -
    `result.add(kalit, {ustun: qiymat}, {status: "new"|"exists"|"attention"|"error", note: "..."})`, heç narsa
    yozilmaydi (`preview` - true); "Выполнить" - skript qayta işlaydi, `if selected(kalit) { ... }` faqat belgilangan
    qatorlar uçun. Ikkala qadamda qatorlar bir xil kalit bilan qöşilsin; avval `result.add`, keyin `selected`.
    Namuna - `processors/import_counterparties.yaml`. Jurnal panelida tugma: `commands: [Processor.<nom>]`.
33. **Menyu va "Еще больше возможностей" (IRMOQ keyingi versiya).** "Настройки" bölimi platformada örnatilgan
    (foydalanuvçilar, zaxira, integrasiyalar va b.) - uni özingiz yasamang. Maʼlumotnomalarni öz ish bölimiga
    qöying (Склад -> Склады, Касса и банк -> Кассы), `Settings` bölimiga emas; "Все справочники" hammasini körsatadi.
    Ixtiyoriy imkoniyat (masalan "Характеристики номенклатуры") - bool konstanta + `feature:` bölimi:
    `section` (bölim nomi), `group` (kiçik sarlavha), `help` ("?" matni), `hides: [Catalog.X, Document.Y.rows.z]`.
    Öçirilsa şular menyu va formadan yaşiriladi; skriptda `constants.<nom>` bilan tekşiring. Yaşiriladigan maydon
    `optional: true`, bool yoki formula bo'lişi şart. Namuna - `constants/features.yaml`.
