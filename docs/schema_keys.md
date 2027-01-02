# YAML kalitlari: qöşimça maʼlumotnoma

Mavzu qöllanmalarida (`cmd/irmoqdemo/schema/AGENTS.md`, `metadata/README.md`, `docs/`) batafsil yozilmagan kalitlar.
Taqdimot kalitlari bazaga tegmaydi. Aniq qiymatlarni `irmoq check` tekşiradi: xato qiymat yuklaşda aytiladi.

## app.yaml

| Kalit | Nima qiladi |
|---|---|
| `home_dashboard` | Dastur ochilganda körsatiladigan dashbord nomi |
| `copyright`, `website`, `support` | «Dastur haqida» oynasidagi matnlar |
| `logo`, `icon` | Sxema papkasidagi rasm (`.svg` yoki `.png`): katta va kiçik belgi |
| `exe_icon` | `.ico` fayli; `irmoq pack` uni `.exe` belgisi qilib yozadi |
| `edition` | Naşr nomi tillar böyiça: `{ru: "...", uz-Latn: "..."}` |
| `backup:` | Avtomatik zaxira: `enabled`, `every` (Go davomiyligi: `24h`, `6h`; kamida `10m`), `keep_last` (nechta nusxa saqlanadi), `directory` (böş - standart papka) |
| `migrations:` | Konfiguratsiya maʼlumot migratsiyalari röyxati (`version`, `script`) |
| `ui.density` | Interfeys zichligi |
| `ui.form_gap` | Hujjat formasi bloklari orasi, px: `0`, `4`, `6`, `8`, `10`, `12`, `16`, `20`, `24`; böş - standart (6). Konfigurator: «Общие» |

## Maydon (rekvizit) kalitlari

| Kalit | Nima qiladi |
|---|---|
| `default_constant` | Yangi yozuvda formadagi boşlanğiç qiymat konstantadan olinadi |
| `deadline_warn` | Sana maydonida muddat ogohlantirişi: son (daqiqa) yoki `30m`, `2h`, `3d`; yaqinlaşsa sariq, ötsa qizil. Faqat interfeys |
| `readonly_when` | Shart bajarilganda maydon faqat öqiladi (interfeys) |

`visible_when`, `required_when`, `readonly_when` şartlari: `{field: <maydon>, <operator>: <qiymat>}`, operatorlar `equals`,
`not_equals`, `in`, `empty`, `gt`, `gte`, `lt`, `lte`. Bir neçta şart VA bilan qöşiladi.

## Forma (`form:`, `form.layout`)

Element turi: `group`, `pages`, `page`, `field`, `section`, `label`; bölalari `items:`.

| Kalit | Nima qiladi |
|---|---|
| `form.gap` | Şu hujjat formasining bloklari orasi, px (`ui.form_gap` dan ustun, qiymatlari bir xil). Konfigurator: forma dizayneri, «Отступ» |
| `cols` | Vertikal guruhdagi «yorliq + maydon» ustunlari soni (1..4) |
| `collapsible`, `collapsed` | Guruh yiğiladi; boşida yiğilgan |
| `hide_title` | Guruh sarlavhasi körsatilmaydi |
| `pages` | Sahifalar (vkladkalar) guruhi |
| `label` | Forma ustidagi yozuv; `style`: `text` (standart), `note`, `header` |
| `multiline` | Matn maydoni balandligi, qatorlarda |
| `readonly`, `hidden` | Maydon faqat öqiladi yoki körsatilmaydi |
| `hint` | Maydon ostidagi izoh |
| `title_position` | Yorliq joyi: `left` (standart), `top`, `none` |
| `stretch` | Gorizontal guruhda qatorning qolgan joyini egallaydi |

`command_panel:` - `order` (tugmalar tartibi), `hidden` (yaşirinlar), `more` («Yana» menyusidagilar), `titles` (tugma matni
tillar böyiça). Kalitlar: `save`, `post`, `post_close` (ötkaziş va yopiş), `unpost`, `mark`, `copy`, `attachments`, `history`,
`structure`, `moves` (hujjat harakatlari, «Дт/Кт»), `list`, `cmd:<nom>`, `print:<nom>`, `based_on:<hujjat>`, `related:<nom>`.
`post`, `post_close`, `unpost` va `moves` tugmalari faqat hujjat formasida bor. Jurnalda `create:<hujjat>`, `processor:<nom>`, `report:<nom>`.

`list_form:` - röyxat ustunlari: `columns` (tartib), `hidden` (standart yaşirin). `list_totals: ["qism.maydon"]` - röyxatda
summa ustuni. `search_fields: [title, contacts.value]` - qidiruv maydonlari (`[]` - qidiruv öçiq).

## Hujjat

| Kalit | Nima qiladi |
|---|---|
| `numbering.assign` | Raqam qaçon beriladi: `create` (standart) yoki `post` (ötkazilganda, uzluksiz) |
| `pick[].price_from` | Tanlaş oynasida narx qaysi maydondan olinadi |
| `interactive_create` | `false` - qölda yaratib bölmaydi, faqat asosida yoki kod orqali |
| `state_route:` | Bosqiçlar marşruti: `transitions` (`from`, `to`, `roles`), `deadline_days: {bosqich: kun}`, `enforce: warn` (standart) yoki `strict` |
| `based_on` ichida `expand` | 1C manbasidan töldirişda `$expand` röyxati |

## Hisobot, dataset, dashbord

| Kalit | Nima qiladi |
|---|---|
| `calculated:` | Hisoblanadigan körsatkiçlar: `name`, `expr`, `scale`, `synonyms` (`query:` hisobotida işlamaydi) |
| `pivot:` | Svodnaya: `field` (ustunlarga yoyiladigan guruhlaş maydoni), `value` (körsatkiç) |
| `chart.series` | Diagrammada bir neçta qator |
| `filter_form:` | «Отбор» formasi: `columns`, `order`, `hidden` |
| `dataset.http.endpoint` | Nomli taşqi HTTP manzili (`path`, `rows` bilan) |
| `actions` | `view: actions` vidjetidagi tezkor tugmalar (`open`, `synonyms`). `view: setup` da (0.71 dan) - birinçi qadamlar: hujjat, maʼlumotnoma, maʼlumotlar registri yoki `Users` (foydalanuvçi va parol). Yozuv paydo bölsa (hujjat ötkazilsa) qadam bajarilgan bölib belgilanadi, hammasi bajarilgaç vidjet yöqoladi. Faqat administratorga körinadi |
| `layout` | Vidjetning 12 ustunli tördagi joyi (`x`, `y`) va ölçami (`w`, `h`) |

## Jurnal

`date_only: true` - sana ustunida vaqt körsatilmaydi.

`period` - davr filtri. Yozilmasa sana maydonlari yöq va hamma hujjat körinadi. Yozilsa «dan» va «gaça» maydonlari çiqadi:
`day` bugundan, `month` joriy oydan oçiladi, `all` da ular böş - hamma hujjat körinadi, davrni foydalanuvçi tanlaydi
(`all` - IRMOQ 0.62 dan).

## Bosma şakl va HTML

`print_forms` hujjat, `document_extension` va (0.68 dan) maʼlumotnomada yoziladi; maʼlumotnomada `{number}`, `{date}` va `sections` yöq.
`print_forms[].translations` - til böyiça `title`, `heading`, `footer`. `layout` ichida `page.margins` (mm),
`font_size`, `areas[].rows[]`, har qatorda `cells` (`text`, `span`, `bold`, `italic`, `size`, `align`, `border`, `fill`, `rowspan`, `image`).
Sohada `repeat: true` - jadval şapkasi keyingi sahifada ham çiqadi (`each` bilan birga bölmaydi). `image` - sxema papkasidagi `.png`/`.jpg`
yöli yoki `format: image` maydoni örinbosari (`"{const.logo}"`); `text` bilan birga yozilmaydi. `{sum:rows.amount}` - ustun yiğindisi, `{today}` - çop etilgan kun.
`html` yoki formadagi `template` - Go `html/template` matni (`.Header.<maydon>`, `range .Sections.<qism>`).

## HTTP xizmat, reglament işi, AI

`handlers`: `method` (`GET`, `POST`, `PUT`, `DELETE`), `path`, `script` yoki `script_inline`.
`scheduled_job`: `schedule` (cron, 5 maydon), `processor` yoki `action: repost`, `params`, `enabled`.
`processor.ai_tool`: `description`, `mode: read` (standart) yoki `write`. Taşqi tizimga yozadigan sörov (`http.post`, `http.call` POST) faqat `write` da
mumkin va foydalanuvçi tasdiqlagandan keyin yuboriladi. Baʼzi tizimlarda `GET` ham özgartiradi (`/pay?sum=100`): bunday
manzilga `app.yaml` da `http_endpoints: [{name: bank_pay, changes_data: true}]` (0.73) yoziladi, unda har qanday sörov şu qoidaga tuşadi.
Öqiş uçun öşa manzilning özini boşqa nom bilan, belgisiz eʼlon qiling. Tasdiq kartoçkasida yöl `?` dan keyingi qismi bilan körinadi: kalitni yölga emas,
manzil sozlamasiga yozing.

## Hisoblar rejasi

`accounts[].off_balance: true` - balansdan taşqari hisob (0.67). Guruhda yozilsa ostidagi hammasiga ötadi. Provodkada
faqat debet yoki faqat kredit bölişi mumkin; balans hisobi bilan yozişmaydi. Sörovda `account.off_balance` böyiça ajratiladi.
Provodkasi bor hisobning belgisi eski provodkalarga zid bölsa ▶ rad etiladi, dastur esa bazadagi belgilar bilan işlayveradi.
Işlab turgan bazaga birinçi marta qöşilsa provodkalar jadvali özgaradi: buni dastur yangilanişi ham, Konfiguratordagi ▶ ham özi
bajaradi. Belgini keyin almaştiriş mumkin, agar mavjud provodkalar qoidaga mos qolsa; aks holda xatoda xalaqit bergan provodka
(Dt/Kt kodi) aytiladi.

## Hisob-kitob registri va taqsimlaş

`displace_by` - siqib çiqariş qaysi rekvizitlar (masalan xodim) böyiça guruhlanadi (standart - hammasi).
`prorate: true` - yozuv summasi amal qiliş davrining haqiqiy (siqib çiqarilmagan) qismiga mutanosib.

## Rollar

`permissions.http_services` - HTTP xizmatiga huquq. Qator qoidalarida `accounts_attr` (ruxsat etilgan hisoblar
foydalanuvçi atributidan) va `subconto_attr` (subkonto qiymati atributdan). `row_access` skriptdagi `query` ga ham
taʼsir qiladi (ötkaziş skripti va `post_external` dan taşqari); çeklovsiz öqiş - `query.privileged`.

`query:` hisoboti uçun `reports: run` ning özi yetmaydi: u öqiydigan har maʼlumotnoma, hujjat va registrga `read` ham kerak
(dataset bölsa - `datasets: read`). Yetişmasa hisobot körinmaydi, `irmoq check` esa qaysi manba yetişmayotganini aytadi.

## Kengaytma

`document_extension`: `extends` (asos hujjat), qöşimça `post_registers`, `post_ledgers`, `script_inline`, `print_forms`.
