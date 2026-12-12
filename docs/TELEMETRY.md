# Anonim statistika (telemetriya)

IRMOQ bepul va oçiq. Uni qançalik köp odam işlatayotgani, qaysi sohalar uçun dastur yiğilayotgani va SI model
yordamida qançasi yaratilganini bilib turiş platformani töğri yönalişda rivojlantiriş uçun kerak. Şuning uçun
`irmoq.exe` (IRMOQ 0.36 dan) bir nechta qisqa anonim xabar yuboradi.

Ommaviy natija: <https://irmoq-telemetry.ibrohim-x78.workers.dev/>

## Qaçon yuboriladi

| Buyruq | Xabar | Qançalik tez-tez |
|---|---|---|
| birinçi işga tuşiş | `install` | bir marta |
| `irmoq check -schema ...` | `check` | har loyiha uçun kuniga bir marta |
| `irmoq run -schema ...` | `run` | har loyiha uçun kuniga bir marta |
| `irmoq pack ...` (dastur yiğiş) | `pack` | har yiğişda |

`new-app.cmd` va `build-app.cmd` işga tuşirganda ham şu buyruqlar orqali hisoblanadi.

**Tayyor dastur (Savdo.exe, UyMulk.exe va boşqalar) mijoz kompyuterida HEÇ NARSA yubormaydi.** Bu mijozning
biznesi: u yerdan statistika olinmaydi.

## Nima yuboriladi (töliq röyxat)

```json
{
  "v": 1,
  "event": "pack",
  "install": "8acf22e4f3ceb5b98530b7074e0ef905",
  "project": "a1b2c3d4e5f60718",
  "ver": "0.36.0",
  "os": "windows",
  "arch": "amd64",
  "agent": "claude-code",
  "tag": "",
  "category": "savdo",
  "objects": {"catalogs": 6, "documents": 10, "reports": 20}
}
```

| Maydon | Nima |
|---|---|
| `install` | tasodifiy örnatiş raqami (birinçi işga tuşişda yaratiladi; şaxs bilan boğliq emas) |
| `project` | loyiha raqami: örnatiş raqami va dastur nomidan (`app.yaml` `update.product`, bölmasa sinonim) olingan xeş - bitta dastur boşqa papkada yoki nusxada yiğilsa ham bitta loyiha. Dastur nomi yöq bölsa - konfiguratsiya papkasi yölidan. Demo varianti (konfiguratsiya papkasi, `pack -out` yoki `run -db` fayli nomida "demo" bölsa) alohida loyiha. **Nom va yölning özi yuborilmaydi** va undan qayta tiklab bölmaydi |
| `ver`, `os`, `arch` | platforma versiyasi va operatsion tizim |
| `agent` | buyruqni SI agent işga tuşirgan bölsa uning nomi (`claude-code`, `cursor`, `codex`, ...), qöl bilan bölsa böş. Muhit özgaruvçilaridan aniqlanadi, şuning uçun **taxminiy** |
| `tag` | özingiz qöyadigan belgi (masalan `owner`); odatda böş |
| `category` | `app.yaml` dagi `category:` (dastur sohasi) |
| `objects` | obyektlar soni turlari böyiça (maʼlumotnoma, hujjat, hisobot ...) |

Server qöşimça faqat Cloudflare aniqlagan **davlat kodini** (masalan `UZ`) va qabul qilingan vaqtni saqlaydi.

## Nima yuborilMAYDI

- bazadagi maʼlumotlar, mijozlar, tovarlar, summalar;
- dastur, kompaniya, foydalanuvçi va kompyuter nomlari, fayl yöllari;
- SI modelga yozilgan promptlar;
- IP manzil (server uni saqlamaydi).

## Qanday öçiriladi

Istalgan biri yetarli:

```bat
irmoq telemetry off
```

- muhit özgaruvçisi `IRMOQ_TELEMETRY=off` (yoki `DO_NOT_TRACK=1`);
- CI muhitida (`CI`, `GITHUB_ACTIONS` ...) özi yuborilmaydi.

Boşqa buyruqlar:

```bat
irmoq telemetry status      holati, örnatiş raqami, teg va aniqlangan SI agent
irmoq telemetry show        yuboriladigan xabar namunasi
irmoq telemetry on          qayta yoqiş
irmoq telemetry tag owner   özingizning kompyuterlaringizni alohida hisoblaş uçun belgi
irmoq telemetry tag none    belgini olib taşlaş
```

Sozlama faylı: `%AppData%\IRMOQ\telemetry.json` (Linux: `~/.config/IRMOQ/telemetry.json`).

## Dastur sohasi: `category:`

`app.yaml` da ixtiyoriy maydon (IRMOQ 0.36+):

```yaml
kind: app
category: kochmas_mulk
```

Kiçik lotin harflari, raqam va `_`. Tavsiya etilgan qiymatlar:

| Qiymat | Soha |
|---|---|
| `savdo` | savdo, dökon, ulgurji |
| `boshqaruv` | korxonani töliq boşqariş (savdo + işlab çiqariş + moliya) |
| `kochmas_mulk` | köçmas mulk agentligi, ijara |
| `buxgalteriya` | buxgalteriya hisobi |
| `moliya` | moliya, kassa, byudjet |
| `ishlab_chiqarish` | işlab çiqariş |
| `ombor` | ombor hisobi |
| `kadrlar` | kadrlar, ish haqi |
| `xizmat` | xizmat körsatiş (servis, hosting, taʼmirlaş) |
| `tibbiyot` | klinika, dorixona |
| `talim` | öquv markazi, maktab |
| `qurilish` | qurilish |
| `transport` | transport, logistika |
| `qishloq_xojaligi` | qişloq xöjaligi |
| `umumiy_ovqatlanish` | kafe, restoran |
| `boshqa` | boşqa |

`new-app.cmd` uni şablondan özi qöyadi; boşqasini `-Category` bilan berasiz:
`new-app.cmd Klinika -Template savdo -Category tibbiyot`.

## SI agent qanday aniqlanadi

Tartib: `IRMOQ_AGENT` (aniq berilgan nom; `manual` yoki `none` - qöl bilan) -> `AI_AGENT` (agentlar umumiy belgisi,
masalan `claude-code_2-1-332_agent` -> `claude-code`) -> agentlarning öz özgaruvçilari (`CLAUDECODE`, `CURSOR_AGENT`,
`GEMINI_CLI`, `OPENCODE`, `CODEX_SANDBOX`, ...). Hech biri bölmasa - qöl bilan.

## Server

Cloudflare Worker + D1 (`tools/telemetry`). Kod oçiq: nima saqlanayotganini `tools/telemetry/schema.sql` va
`tools/telemetry/src/worker.js` da körish mumkin. `IRMOQ_TELEMETRY_URL` boşqa manzilga yuboradi (öz serveringiz).

---

## English summary

`irmoq.exe` (0.36+) sends a few small anonymous events: `install` (once), `check` and `run` (once a day per project),
`pack` (every build). Payload: random install ID, hashed project ID (derived from the app name, `update.product`, or the folder path when there is none; a "demo" build counts separately; names and paths are never sent), platform version,
OS, detected AI agent name, optional tag, `app.yaml` `category`, and object counts. No data, names, paths, prompts or
IP addresses. Packaged customer programs send nothing. Opt out: `irmoq telemetry off`, `IRMOQ_TELEMETRY=off` or
`DO_NOT_TRACK=1`. Public statistics: <https://irmoq-telemetry.ibrohim-x78.workers.dev/>.
