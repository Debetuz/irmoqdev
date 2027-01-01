# Yangiliklar: Telegram kanal va GitHub

Bu papkadagi har fayl - bitta yangilik, **tört tilda**: özbek kirill, yangi lotin, rus, ingliz (loyiha qarori, 2027-01-01).

| Qayerda | Qaysi tilda | Kim qöyadi |
|---|---|---|
| Kanal https://t.me/irmoqdev | özbek kirill va rus | `.github/workflows/telegram.yml`, relizda `release.yml` |
| GitHub relizi sahifasi | törttalasi, ostida CHANGELOG bölimi | `release.yml` (`tgpost -notes`) |
| `docs/news/` sahifalari (README'dan havola) | törttalasi, har til öz sahifasida | `go run ./tools/tgpost -news`, natijasi commit qilinadi |

Yangilik yozilgaç yoki tuzatilgaç `go run ./tools/tgpost -news` ni yuriting: `go test ./tools/tgpost` eskirgan sahifani aytadi.
CHANGELOG özi faqat yangi lotinda qoladi.

| Fayl | Qaçon yuboriladi |
|---|---|
| `NNN-nom.md`, `sana: YYYY-MM-DD` bilan | şu kuni ertalab (Toşkent 10:00 atrofida) |
| `v0.59.0.md`, sanasiz | şu versiya relizi tayyor bölgaç; fayl bölmasa qisqa xabar va havola ketadi |
| `sana: hozir` | şu qator main'ga push qilingan zahoti, bir marta |
| `xabar: 2, 3` bor fayl | özgarişi main'ga push qilinsa yangi post çiqmaydi, kanaldagi şu xabarlar tuzatiladi |
| `xabar: 45, yangi` | birinçisi tuzatiladi, ikkinçisi yangi xabar böladi; çiqqaç `yangi` örniga raqami yoziladi, aks holda keyingi özgariş uni yana yuboradi |
| `kanal: rus` bor fayl | kanalga faqat rusça bitta xabar: ostida bitta matn, rasmi `rasm_rus`; GitHub sahifalariga tuşmaydi |
| `sana: qölda` | faqat qölda, jadvalda çiqmaydi |
| istalgan fayl | GitHub -> Actions -> telegram -> Run workflow, fayl nomi bilan |

```
sana: 2026-12-28
rasm: docs/images/telegram/sotuv_kirill.png
rasm_rus: docs/images/telegram/sotuv_rus.png
---
**Сарлавҳа**

Матн. `buyruq` ҳам мумкин.
===
**Sarlavha**

Matn. `buyruq` ham mumkin.
===
**Заголовок**

Текст. `команда` тоже можно.
===
**Title**

Text. A `command` works too.
```

- Matnlar tartibi özgarmaydi, orasida `===` qatori: özbek kirill, yangi lotin, rus, ingliz. Bittasi yöq yoki joyi almaşgan bölsa xato.
  Ikki tilli fayllar (`001`-`003`) - qoidadan oldin çiqqan postlar. `v0.59.0`-`v0.66.0` kanalda kirill va lotinda çiqqan,
  rusça va inglizçasi GitHub sahifalari uçun keyin qöşilgan; ularning kanaldagi rusçasi - `008-rus-jamlanma`.
- Kanalga kirill va rusçasi ketadi. Rasmsiz post bitta xabar (ikkala matn birga 4096 belgigaça). Rasmli post ikki xabar: kirill
  va rusça matn, har biri öz rasmi bilan (matn 1024 belgigaça); rusçasi bildirişnomasiz. Lotin va inglizçada çegara yöq.
- Rusça matnda «ё» örniga «е», hamma tilda uzun tire örniga oddiy «-».
- GitHub'da `🔹` va `✅` bilan boşlangan qatorlar röyxatga aylanadi, `.../releases` havolasi bilan tugagan qator tuşib qoladi
  (u sahifaning özida bor), kanaldagi xabarga havola (`[здесь](https://t.me/irmoqdev/46)`) bilan tugagani ham.
- `docs/news/` ga reliz va sanali postlar tuşadi; sanasi oxirgi relizdan keyingi post keyingi reliz bilan qöşiladi. `sana: hozir`
  va `qölda` postda sana yöq, u sahifaga tuşmaydi.
- **Reliz posti 0.68.0 dan boşlab rasmli:** `rasm` yozilmaydi, `reliz_kirill.jpg` va `reliz_rus.jpg` andozasiga reliz raqamini
  `tools/tgpost` tegdan özi yozadi. Şuning uçun kirill va rusça matn 1024 belgidan oşmasin (`go test ./tools/tgpost` aytadi).
  Körib çiqiş: `IRMOQ_COVER_DIR=<papka> go test -run TestCover ./tools/tgpost`. Andoza almaşsa, çiziq ostidagi joy böş qolsin.
- `rasm` - kirill matn uçun, interfeys özbek kirillda; `rasm_rus` - rusça matn uçun, interfeys rusça. Rasm yangi platformada yiğilgan dasturdan, öylab topilgan maʼlumot bilan olinadi.
- Post çiqqaç uni tuzatiş uçun `xabar:` qatoriga kanaldagi xabar raqamlari yoziladi (havola oxiridagi son:
  `t.me/irmoqdev/2`): rasmsiz postda bitta, rasmlida ikkita.
- `go test ./tools/tgpost` hamma faylni tekşiradi.
- Platforma nomi postda doim **IrmoqDev** deb yoziladi.
- "Yaratiş" sözi işlatilmaydi: "yasaş", "tuziş", "yiğiş", "tayyorlaş".
- Abzas bitta qatorda (Telegram har qator boşini yangi qator qilib körsatadi).
- Post oçiq repozitoriyda turadi: mijoz nomi va maʼlumoti yozilmaydi.
- Bir faylni ikki marta yuborsangiz, kanalda ikkita post çiqadi.

## Bir martalik sozlama

1. Telegramda @BotFather -> `/newbot`, bot kaliti olinadi.
2. Bot kanalga administrator qilib qöşiladi ("Xabar joylaş" huquqi).
3. GitHub -> Settings -> Secrets and variables -> Actions -> New repository secret: nomi `TELEGRAM_BOT_TOKEN`, qiymati - kalit.

Kalit faylga, commitga va çatga yozilmaydi. Kalit yöq bölsa workflow heç narsa yubormaydi va yaşil tugaydi.
