# Telegram kanal postlari

Kanal: https://t.me/irmoqdev. Bu papkadagi har fayl - bitta post. Yuboradi: `.github/workflows/telegram.yml` (`tools/tgpost`).

| Fayl | Qaçon yuboriladi |
|---|---|
| `NNN-nom.md`, `sana: YYYY-MM-DD` bilan | şu kuni ertalab (Toşkent 10:00 atrofida) |
| `v0.59.0.md`, sanasiz | şu versiya relizi tayyor bölgaç; fayl bölmasa qisqa xabar va havola ketadi |
| `sana: hozir` | şu qator main'ga push qilingan zahoti, bir marta |
| `xabar: 2, 3` bor fayl | özgarişi main'ga push qilinsa yangi post çiqmaydi, kanaldagi şu xabarlar tuzatiladi |
| `sana: qölda` | faqat qölda, jadvalda çiqmaydi |
| istalgan fayl | GitHub -> Actions -> telegram -> Run workflow, fayl nomi bilan |

```
sana: 2026-12-28
rasm: docs/images/telegram/sotuv_kirill.png
rasm_lotin: docs/images/telegram/sotuv_lotin.png
---
**Сарлавҳа**

Матн. `buyruq` ҳам мумкин.
===
**Sarlavha**

Matn. `buyruq` ham mumkin.
```

- Har post doim ikki yozuvda: avval özbek kirill, `===` qatoridan keyin yangi lotin. Bittasi yöq bölsa xato.
- Rasmsiz post bitta xabar bölib ketadi (ikkala matn birga 4096 belgigaça). Rasmli post ikki xabar: kirill matni
  va lotin matni, har biri öz rasmi bilan (matn 1024 belgigaça); lotini bildirişnomasiz.
- **Reliz posti 0.68.0 dan boşlab rasmli:** `rasm` yozilmaydi, `reliz_kirill.jpg` va `reliz_lotin.jpg` andozasiga reliz raqamini
  `tools/tgpost` tegdan özi yozadi. Şuning uçun har yozuvdagi matn 1024 belgidan oşmasin (`go test ./tools/tgpost` aytadi).
  Körib çiqiş: `IRMOQ_COVER_DIR=<papka> go test -run TestCover ./tools/tgpost`. Andoza almaşsa, çiziq ostidagi joy böş qolsin.
- `rasm` - kirill matn uçun, interfeys özbek kirillda; `rasm_lotin` - lotin matn uçun, interfeys yangi lotinda. Rusça
  interfeys rasmi qöyilmaydi. Rasm yangi platformada yiğilgan dasturdan, öylab topilgan maʼlumot bilan olinadi.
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
