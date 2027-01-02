# Konfigurasiya testlari va qöllanma (B78, B80)

Hamkor yoki muallif özgariş kiritgandan keyin uni ikki narsa bilan tekşiradi: **testlar** (`tests/`) va
foydalanuvçi uçun **qöllanma** (`help/`). Ikkalasi ham sxema versiyasiga kirmaydi: ularni özgartiriş
bazani yangilaşni talab qilmaydi.

## Testlar: `irmoq test`

```
irmoq test -schema configs/savdo                 # hamma testlar
irmoq test -schema configs/savdo -overlay <qatlam papkasi>   # naşr qatlami bilan, uning testlari ham
irmoq test -schema configs/savdo -run fifo       # nomi böyiça filtr (regexp)
irmoq test -schema configs/savdo -format junit -out report.xml   # CI uçun (pretty | tap | junit)
```

Test - `<sxema>/tests/<nom>.tengo`, ost papkalarda ham (`tests/sales/discount.tengo` nomi - `sales/discount`). Har test **yangi vaqtinçalik bazada** işlaydi (SQLite, sxemadan
yaratiladi, oxirida öçiriladi) - testlar bir-biriga taʼsir qilmaydi. Yordamçilar dasturning haqiqiy HTTP
APIʼsini çaqiradi: tekşiruvlar, rollar va qator çeklovlari foydalanuvçi işlagandagidek işlaydi.
Biror tekşiruv ötmasa, skript xato bersa yoki testda birorta `assert.*` bajarilmasa, buyruq 1 kodi bilan
tugaydi. Yiqilgan tekşiruv yonida fayl va qator çiqadi: `(.../tests/fifo_sale.tengo:12)`. `irmoq pack` testlarni
dasturga qöşmaydi.

| Yordamçi | Nima qiladi |
|---|---|
| `catalogs.X.create({...})`, `.get(id)`, `.list(filtr)`, `.update(id, {...})` | maʼlumotnoma |
| `documents.X.create(sarlavha, {qism: [qatorlar]})`, `.update`, `.get`, `.list`, `.post(id[, sana])`, `.unpost(id)`, `.mark_deleted(id)`, `.set_state(id, bosqiç)` | hujjat |
| `registers.X.balances(filtr)`, `.balance(filtr)` | qoldiq (`.balance` resurslarni yiğadi) |
| `info_registers.X.write({...})`, `.slice_last(filtr)`, `.list(filtr)` | maʼlumot registri |
| `reports.X.run(parametrlar)` | hisobot qatorlari |
| `processors.X.run(parametrlar)` | işlov |
| `query(matn, parametrlar)` | sörov tili |
| `api.get/post/put/delete(yöl, tana)` | istalgan API |
| `users.add(nom, [rollar], {atributlar})`, `login(nom)`, `logout()` | rol va qator çeklovi tekşiruvi (`logout` - administratorga qaytadi) |
| `lang("uz-Latn")` | köp tilli xabarlar (`reject({til: matn})`) qaysi tilda kelişi; `lang("")` - dastur tili |
| `clock.set("2026-01-15T10:00:00Z")`, `clock.reset()` | "bugun" (operativ ötkaziş, qoldiq nazorati) |

Tekşiruvlar: `assert.equal(a, b, izoh)`, `not_equal`, `is_true`, `is_false`, `ok(natija, izoh)` (xato qiymati yoki `false` - yiqiladi),
`fails(natija, matn_qismi, izoh)`, `fail(izoh)`, `assert.role_can(rol, guruh, obyekt, amal)`,
`role_cannot(...)` (nomi sxemada yöq rol, obyekt yoki nomaʼlum amal - yiqiladi). Yordamçi xatoda (masalan ötkaziş rad etildi) test töxtamaydi - Tengo `error`
qaytadi va uni `assert.fails` tekşiradi. Summalar matn ("12.50"); `assert.equal` sonlarni decimal
sifatida soliştiradi ("5" == "5.000" == 5).

```
// tests/fifo_sale.tengo
item := catalogs.Items.create({title: "Çoy", unit: unit})
p := documents.Purchase.create({supplier: s, warehouse: wh}, {rows: [{item: item, quantity: "10", price: "100", amount: "1000"}]})
assert.ok(documents.Purchase.post(p), "kirim ötkazildi")
assert.equal(registers.Stock.balance({item: item}).quantity, 10, "qoldiq")

users.add("reg", ["RegionalSeller"], {customer: a})   // qator çeklovi: faqat öz xaridori
login("reg")
assert.equal(len(documents.Sale.list()), 1, "begona sotuvlar körinmaydi")
logout()
```

Namunalar: `configs/savdo/tests/`.

## Qöllanma: `help/`

```
help/index.ru.md                  umumiy qöllanma ("Система -> Справка" / "Yordam")
help/documents/Sale.uz-Latn.md    obyekt formasidagi "?" tugmasi
```

Guruhlar: `catalogs`, `documents`, `registers`, `info_registers`, `accounting_registers`, `reports`,
`dashboards`, `processors`, `tasks`, `journals`. Til: `ru`, `uz-Cyrl`, `uz-Latn`, `en` (va boşqa
BCP-47 belgilari). Foydalanuvçi tilida matn bölmasa: `en` -> `ru` -> birinçi mavjud til.

Matn - Markdown: `#` sarlavha, `-` va `1.` röyxat, `**qalin**`, `*kursiv*`, `` `kod` ``, `> iqtibos`,
`[havola](#/document/Sale)`. HTML körsatilmaydi (matn sifatida qoladi). Bitta fayl 256 KB gaça.

Obyekt yordamini faqat şu obyektni köra oladigan foydalanuvçi oladi (rol ruxsati bilan bir xil); umumiy
qöllanma hammaga oçiq. Nomaʼlum guruh, sxemada yöq obyekt yoki notöğri fayl nomi dasturni töxtatmaydi -
administrator "Справка" sahifasida ogohlantiriş köradi.

Konfiguratorda: obyekt oynasidagi **Справка** vkladkasi (4 til, böş matn şu til faylini öçiradi) va
**Общие** oynasidagi umumiy qöllanma. Kuçga kiriş - "▶" (faqat matn özgargan bölsa ham, baza tegilmaydi).
Namunalar: `configs/savdo/help/`.
