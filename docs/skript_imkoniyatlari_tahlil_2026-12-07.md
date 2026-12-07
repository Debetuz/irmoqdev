# Skript tili va platforma: 1C / OneBase bilan soliştiriş (2026-12-07)

Savol: UNF darajasidagi dasturni IRMOQʼda qulay yoziş uçun skriptlarda, formalarda, bosma
şakllarda va hisobotlarda yana nima yetişmaydi. Soliştirilgan manbalar: OneBase
`_git_backup/ext/onebase/docs/dsl-reference.md` (402 element), konfiguratsiyalar
`configs/savdo`, `configs/korxona`, `configs/finuchet`, IRMOQ kodi (`businesslogic/`, `query/`).
OneBaseʼdagi hamma narsani köçiriş maqsad emas: faqat biznes mantiq, hisob-kitob, forma,
bosma şakl, jadval, sana va matn bilan işlaşga real foyda beradiganlari tanlandi.

Asosiy xulosa: skriptlarda matn funksiyalari umuman yöq. Tengoʼning standart `text`, `json`,
`enum` modullari ulanmagan (`businesslogic/run.go`, `newScript` faqat sxema modullarini ulaydi),
şuning uçun qidiriş, almaştiriş, böliş, registr va kesiş skriptda yozib bölmaydi.

P3 bandlari (qöşmaslik tavsiya etilganlar) alohida, ölçangan misollar va sxemalar bilan:
[p3_skript_çeklovlari_2026-12-07.html](p3_skript_cheklovlari_2026-12-07.html).

## Boşqa nom bilan allaqaçon bor

| 1C | IRMOQ |
|---|---|
| Распределить | `allocate` |
| Итог | `sum_rows` (boşqa agent, `businesslogic/helpers.go`, commit qilinmagan) |
| НачалоМесяца / КонецМесяца | `month_start` / `month_end` (öşa joyda) |
| ВызватьИсключение | `reject` |
| СрезПоследних | sörov tilida `SliceLast` |
| Документы.Создать | işlovda `documents.X.add` |
| Фоновые задания | `background: true` + `progress` |
| Условное оформление (hisobot) | `format:` |

## P1 - birinçi navbatda

| # | Nima qöşiladi | Qayerda | Qaysi vazifani yeçadi | AGENTS.md |
|---|---|---|---|---|
| 1 | `import("irmoq")` içki moduli: `decimal`, `query`, `constants`, `reject` va P1 funksiyalari umumiy modulga ham körinadi | hamma joyda | hozir umumiy modul globalʼlarni körmaydi, ular har funksiyaga argument bölib uzatiladi (`configs/savdo/modules/pricing.tengo`) | mos: faqat mavjud globalʼlar qayta eksport |
| 2 | `filled(x)` (ЗначениеЗаполнено), `num(x)` (böş -> 0), decimalʼda `.abs()`, `.sign()`, `.floor()`, `.ceil()`, `.pow(n)` (butun daraja), `min`, `max`, `percent(asos, stavka)` | hamma joyda | nolni tekşiriş hozir `x > x - x` kabi aylanma yöl bilan yoziladi (`fifo.tengo`); böş qiymat tekşiruvi 36 joyda takrorlanadi | mos: faqat decimal |
| 3 | `text`, `json`, `enum` standart modullari; `fmt_num(x, xona)`, `fmt_date(sana, namuna)` | hamma joyda | qidiriş/almaştiriş/böliş; `reject` xabarida son `1234567.5` bölib çiqadi | mos: `math` (float), `os` (taşqi taʼsir), `rand` (takrorlanmas natija) oçilmaydi |
| 4 | `group_sum(rows, keys, sums)` (Свернуть), `sort_by(rows, key[, desc])`, `find_rows(rows, filter)`, `index_by(rows, key)` | hamma joyda | `sale.yaml`da tovar böyiça yiğiş qölda yozilgan; Tengöda saralaş umuman yöq | mos: decimal yiğindi aniq |
| 5 | `documents.X.get(id)`, `catalogs.X.find({...})`, `title(ref)` | hamma joyda (faqat öqiş) | bitta yozuvni id böyiça öqiş uçun konfiguratsiyalarda 25 ga yaqin alohida sörov yozilgan | mos: öqiş, transaksiyadan oldin |
| 6 | `year_start`, `quarter_start`, `week_start`, `day_end`, `year(d)`, `month(d)`, `day(d)`, `weekday(d)` | hamma joyda | davr çegaralari va guruhlaş; `today()` faqat forma va işlovda (ötkazişda `period` bor) | mos |

## P2 - murakkab konfiguratsiyalar uçun

| # | Nima qöşiladi | Qayerda | Qaysi vazifani yeçadi | AGENTS.md |
|---|---|---|---|---|
| 7 | `info.X.slice_last(dims[, sana])` | hamma joyda (faqat öqiş) | `payroll_accrual`da stavkalar kodga yozilgan; narx va kursni skriptda oliş | mos: öqiş |
| 8 | `on_change`da tabel qismini töliq töldiriş: `set_rows(qism, rows)`, `add_row(qism, row)`, `clear_rows(qism)` | `on_change` | "Qoldiq böyiça töldiriş", "Narxlarni qayta hisoblaş" | mos: natija forma qoralamasiga, bazaga yozilmaydi |
| 9 | "Подбор" - tovarlarni köplab tanlaş (miqdor, qoldiq, narx bilan) | UI | UNFʼdagi asosiy kiritiş usuli | faqat UI |
| 10 | Bosma şaklda havola böylab maydon `{customer.tin}`, konstanta `{const.company_name}`, summa söz bilan `{words:total}` va skriptda `amount_in_words(summa[, til])` (söm/tiyin; ru, uz-Latn, uz-Cyrl) | bosma şakl, skript | schyot-faktura, akt, tölov topşiriği | mos: decimal |
| 11 | Röyxat va tabel qismida şartli rang (`list_format:`) | UI | muddati ötgan, manfiy qoldiq | faqat UI |
| 12 | `message(matn)` (Сообщить) - bloklamaydigan xabar | `on_change`, `before_write`, işlov | ogohlantiriş, lekin rad etmaslik | mos: ötkazişda xabar faqat Commitʼdan keyin |

## P3 - skriptga qöşmaslik (sabablari - alohida HTMLʼda)

- qölda tranzaksiya va blokirovka - bufer va Smart Retry bilan ziddiyat;
- ötkaziş içida `http`, `onec`, fayl, email - qayta urinişda taşqi taʼsir takrorlanadi;
- float matematika - AGENTS.md 1-qoida;
- `eval` va xom HTML - xavfsizlik;
- alohida ТаблицаЗначений turi - massiv, map va P1.4 yetarli;
- ötkazişdan obyekt yoziş;
- imperativ ТабличныйДокумент.

Har yangi global `businesslogic/langref.go`da tavsiflanadi (muharrir avtotöldirişi va SI
yordamçi şundan oladi) va sonlarda faqat decimal bilan işlaydi.

## Holat

P1 va P2 bajarilişi boşlandi (2026-12-07). Boşqa agentning commit qilinmagan
`businesslogic/helpers.go` (`month_start`, `month_end`, `add_months`, `add_days`,
`days_between`, `sum_rows`, `round2`, `catalogs.X.get`) bilan töqnaşmaslik uçun yangi
funksiyalar alohida fayllarda va boşqa nomlar bilan yoziladi.
