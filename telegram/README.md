# Telegram kanal postlari

Kanal: https://t.me/irmoqdev. Bu papkadagi har fayl - bitta post. Yuboradi: `.github/workflows/telegram.yml` (`tools/tgpost`).

| Fayl | Qaçon yuboriladi |
|---|---|
| `NNN-nom.md`, `sana: YYYY-MM-DD` bilan | şu kuni ertalab (Toşkent 10:00 atrofida) |
| `v0.59.0.md`, sanasiz | şu versiya relizi tayyor bölgaç; fayl bölmasa qisqa xabar va havola ketadi |
| istalgan fayl | GitHub -> Actions -> telegram -> Run workflow, fayl nomi bilan |

```
sana: 2026-12-28
rasm: docs/images/readme/savdo_about.png
---
**Sarlavha**

Matn. `buyruq` ham mumkin.
```

- `rasm` ixtiyoriy. Rasm bilan matn 1024 belgigaça, rasmsiz 4096. `go test ./tools/tgpost` hamma faylni tekşiradi.
- Matn özbek kirillda, abzas bitta qatorda (Telegram har qator boşini yangi qator qilib körsatadi).
- Post oçiq repozitoriyda turadi: mijoz nomi va maʼlumoti yozilmaydi.
- Bir faylni ikki marta yuborsangiz, kanalda ikkita post çiqadi.

## Bir martalik sozlama

1. Telegramda @BotFather -> `/newbot`, bot kaliti olinadi.
2. Bot kanalga administrator qilib qöşiladi ("Xabar joylaş" huquqi).
3. GitHub -> Settings -> Secrets and variables -> Actions -> New repository secret: nomi `TELEGRAM_BOT_TOKEN`, qiymati - kalit.

Kalit faylga, commitga va çatga yozilmaydi. Kalit yöq bölsa workflow heç narsa yubormaydi va yaşil tugaydi.
