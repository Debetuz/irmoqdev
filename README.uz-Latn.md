# IrmoqDev

<p align="center">
<kbd><a href="README.md">Ўзбекча</a></kbd>
<kbd><b>Özbekça</b></kbd>
<kbd><a href="README.ru.md">Русский</a></kbd>
<kbd><a href="README.en.md">English</a></kbd>
</p>

Yangiliklar: [har versiyada nima özgardi](docs/news/README.uz-Latn.md) · Telegram kanal [t.me/irmoqdev](https://t.me/irmoqdev) (özbekça va rusça)

Go + [Tengo](https://github.com/d5/tengo) + PostgreSQL/SQLite platformasi: 1S:Predpriyatiyening
biznes mantiğini (metamaʼlumot, registrlar, hujjatni ötkaziş, provodkalar) oçiq va SI-agentlar
bilan işlaşga qulay tarzda qayta quradi. Buxgalter yoki dasturçi öz sxemasini **YAML + Tengo**
bilan yozadi (SI yordamçi bilan) va natijada **bitta `.exe`** oladi: server ham, Node ham kerak emas.

> Mamlakat va biznesga xos qoida Go kodida qotirilmaydi: u sxema (YAML) va skript (Tengo)da.

## Misol: Savdo dasturi (FINSOFT XK)

IrmoqDev ustida qurilgan savdo dasturi:

| Naşr | Nima bor |
|---|---|
| **Standart** (`configs/savdo`) | Xarid, sotuv, qaytariş, buyurtmalar va rezerv, FIFO tannarx, omborlar, kassa va bank, qarzlar, QQS (aylanmadan soliq / soddalaştirilgan / umumiy rejim), hisobotlar, daşbord, bosma şakllar |

**Yuklab oliş (Windows, bepul):** [Savdo-windows-amd64.zip](https://github.com/Debetuz/irmoqdev/releases/latest/download/Savdo-windows-amd64.zip). Arxivni papkaga oçib, `Savdo.exe` ni işga
tuşiring; qolgani arxivdagi `OQING.txt` da.

![Savdo: "Dastur haqida" oynasi](docs/images/readme/savdo_about.png)

**Işlatiş böyiça yöriqnoma** (rasm va sxemalar bilan, kirill yozuvida): [`docs/irmoq_yoriqnoma_2026-12-01_1412.html`](docs/irmoq_yoriqnoma_2026-12-01_1412.html) (faylni yuklab, brauzerda oçing).

## Tayyor dasturni 5 daqiqada yiğiş (Go va C++ kerak emas)

Windows'da repozitoriy içida:

```bat
new-app.cmd Hisob -Title "Hisob-kitob"
```

Natija: `apps\Hisob\Hisob.exe` (~50 MB, öz oynasi bilan) va tahrirlaş uçun `apps\Hisob\config\`. Platforma GitHub
relizidan özi yuklanadi. Savdo, buyurtma, xarid, kassa va bank, ombor, qarzlar, boşqaruv hisobotlari va bölimli
menyu şablonda bor. Özgartirgandan keyin: `build-app.cmd Hisob`.

SI vosita (opencode, Claude Code, Cursor va h.k., kiçik model bilan ham) uçun yöriqnoma: [`docs/BUILD_APP.md`](docs/BUILD_APP.md).
Unga şunday promt bering:

```text
Clone https://github.com/Debetuz/irmoqdev and read docs/BUILD_APP.md. Follow it exactly: do not install
Go or a C compiler. Make a program named Hisob titled "Hisob-kitob" for <biznes tavsifi>.
Build it with new-app.cmd, change only what the template does not have, rebuild with build-app.cmd
until READY, and tell me the path to the .exe.
```

**Öz dasturingizni yasaş:** qadamlar va tayyor promtlar - [`docs/qollanma_yangi_dastur.uz-Latn.md`](docs/qollanma_yangi_dastur.uz-Latn.md).

**Darslar:** SI yordamida dökon dasturini tuziş, 10 ta dars, har birida tayyor topşiriqlar - [`docs/darslar`](docs/darslar/README.md) (kirillda).

**Ombor va tannarx:** qoldiq nazorati, FIFO va örtaça tannarx - [`docs/qollanma_qoldiq_va_tannarx.md`](docs/qollanma_qoldiq_va_tannarx.md) (kirillda).

## Noldan yoziş va IrmoqDev bilan: vaqt va token

Ikkala variantda ham Claude yordamida işlanadi. IrmoqDev böyiça raqamlar **haqiqiy ölçov** (git tarixi),
noldan yoziş böyiça **taxmin**.

```mermaid
flowchart LR
    subgraph A["Go/Pythonda noldan: 50-90 soat"]
        A1["Savdo mantiği: hujjatlar, FIFO, qarzlar, QQS"]
        A2["Registrlar, ötkaziş, bekor qiliş"]
        A3["Hisobotlar, daşbord, çop etiş, Excel"]
        A4["Veb-interfeys, formalar, 4 til"]
        A5["Rollar, kiriş, zaxira, migrasiya"]
        A6["Baza, API, bitta .exe"]
    end
    subgraph B["IrmoqDev bilan: ~2,75 soat"]
        B1["Savdo mantiği: YAML + Tengo (~2 400 qator)"]
        B2["IrmoqDev platformasi - tayyor"]
    end
    A -- "bir xil natija" --> B
```

| | Go/Pythonda noldan (taxmin) | IrmoqDev bilan (haqiqiy) |
|---|---|---|
| Savdo Standart | 35-60 soat | ~2 soat |
| + Boşqaruv hisobi va QQS | 15-30 soat | ~45 daqiqa |
| Jami token (ikkala naşr) | 100-360 mln | 6-11 mln |
| Pro tarifining haftalik uluşi | 65-225% (1-3 hafta) | 4-7% |
| Max 20x (Opus) haftalik uluşi | 125-375% | 7-11% |
| Kalendar muddat | 2-4 hafta | 1 kun |

Tarif çegaralari taxminiy (2025 yilda eʼlon qilingan raqamlar asosida). Töliq hisob, sxema va
izohlar: [`docs/savdo_vaqt_token_bahosi_2026-12-01_0904.html`](docs/savdo_vaqt_token_bahosi_2026-12-01_0904.html)
(faylni yuklab, brauzerda oçing).

## Tez boşlaş

```bash
# 1. Demo sxemadan bitta faylli dastur yiğiş (faqat Go kerak)
go run ./cmd/irmoq-build -schema cmd/irmoqdemo/schema -out demo.exe
./demo.exe            # brauzerda http://127.0.0.1:8080/ oçiladi; maʼlumot - demo.db (SQLite)

# 2. Savdo Standart (nativ oyna, Windows, C kompilyatori kerak)
go run ./cmd/irmoq-build -schema configs/savdo -out Savdo.exe -gui
# pullik qatlam bölsa: -overlay <qatlam papkasi>

# 3. Universal irmoq.exe (Go kerak emas): Releases'dan irmoq-<versiya>-windows-amd64.zip
irmoq.exe pack -schema configs/savdo -out Savdo.exe     # 1-2 soniyada tayyor dastur
irmoq.exe run -schema configs/savdo -backend sqlite -db dev.db -apply-ddl   # Konfigurator bilan
irmoq-gui.exe                                            # bazalar röyxati (nativ oyna)

# 4. Sxemani jonli tahrirlaş (Konfigurator)
go run ./cmd/irmoqapi -schema cmd/irmoqdemo/schema -backend sqlite -db dev.db -apply-ddl
# söng http://127.0.0.1:8080/configurator
```

Zaxira: `demo.exe -backup zaxira\` · tiklaş: `demo.exe -restore zaxira\fayl.db`.

## Nimalar bor

- **Metamaʼlumot** (`metadata/`): maʼlumotnoma, hujjat, jamğaruvçi va maʼlumot registrlari, hisoblar rejasi va buxgalteriya registri, PVX, PVR, vazifalar, işlov beriş, hisobotlar, daşbordlar, rollar, hujjat kengaytmalari va naşrlar.
- **Saqlaş** (`storage/`): bitta neytral kontrakt, ikki baza - PostgreSQL va SQLite (pure Go).
- **Mantiq** (`businesslogic/`, `posting/`, `document/`): Tengo skriptlari, aniq önli son (float yöq), provodka, ötkazişni bekor qiliş, qoldiq nazorati.
- **Sörov tili** (`query/`): 1S uslubidagi, inglizça SQLga öxşaş til; virtual jadvallar (`Balance`, `Turnover`, ...).
- **HTTP/JSON API va veb-interfeys** (`api/`): sxemadan avtomatik; hisobotlar, daşbordlar, bosma şakllar, Excel, Ctrl+K qidiruv, 4 til (rus, özbek kirill va lotin, ingliz).
- **Asboblar**: `cmd/irmoq-build` (sxema -> bitta .exe), Konfigurator, `cmd/irmoq-launcher` (bir neçta baza).

Joriy holat va reja: [`ROADMAP.md`](ROADMAP.md), [`docs/irmoq_improvement_plan.md`](docs/irmoq_improvement_plan.md).
Qarorlar tarixi: [`docs/qarorlar_tarixi.md`](docs/qarorlar_tarixi.md). SI-agentlar uçun qisqa qoidalar: [`AGENTS.md`](AGENTS.md).
Buxgalter sxemasi uçun qoidalar: [`cmd/irmoqdemo/schema/AGENTS.md`](cmd/irmoqdemo/schema/AGENTS.md).

Tahlil hujjatlari:
[OneBase bilan taqqoslaş](docs/onebase_irmoq_taqqoslash_2026-12-01_0843.md) ·
[biznes modeli tahlili](docs/irmoq_biznes_tahlil_2026-12-01_0855.md) ·
[boş reja](docs/bosh_reja_irmoqdev.md).

## Tekşiriş

```bash
go build ./... && go vet ./... && go test -count=1 -p 1 ./...
```

PostgreSQL integrasion testlari `IRMOQ_TEST_DATABASE_URL` berilsa işlaydi, aks holda ötkazib yuboriladi.

## Ilhom manbalari va minnatdorçilik

IrmoqDev ikki manbadan ilhomlangan:

- **1S:Predpriyatiye** - metamaʼlumotlar modeli (maʼlumotnoma, hujjat, registrlar, hisoblar rejasi,
  ötkaziş, jamlanmalar), sörov tilidagi virtual jadvallar, kengaytmalar.
- **[OneBase](https://github.com/ivanarama/onebase)** (Ivan Titov, MIT lisenziyasi) - Goda 1S
  ğoyalarini oçiq qayta quriş. IrmoqDevning köp yeçimlari OneBase namunasida qilingan: registr
  jamlanmalari, xato hisoboti, şakl va hisobot konstruktorlari, naşr qatlamlari va boşqalar.
  Kod OneBasedan köçirilmagan, IrmoqDevda hammasi qaytadan yozilgan. Ğoyalar uçun muallifga katta rahmat.

IrmoqDevning OneBasedan farqi:

| | OneBase | IrmoqDev |
|---|---|---|
| Mijozga yetkaziş | platforma (`onebase.exe`) + konfigurasiya papkasi yoki bazasi | bitta `.exe`: platforma va konfigurasiya içida, dastur nomi va versiyasi bilan |
| Skript tili | rus tilidagi DSL (1S uslubida) | inglizça [Tengo](https://github.com/d5/tengo): SI agentlar maxsus örgatilmasdan yozadi |
| Möljal | 1Sdan ötiş, MDH bozori | SI agent bilan yoziş (`AGENTS.md`), Özbekiston: BHMS 21, QQS rejimlari, özbek kirill va yangi lotin interfeysi |

## Lisenziya

[MIT](LICENSE) © 2026 FINSOFT XK. Platformani bepul işlatiş, özgartiriş, tarqatiş va uning ustida dastur
sotiş mumkin; şart bitta: mualliflik yozuvi va lisenziya matni saqlanadi. Öz konfigurasiyangiz va
naşringizni (masalan, pullik qatlamni) oçiş majburiyati yöq, unga öz şartlaringizni qöyasiz.
Özgartirilgan yiğmani öz nomi va versiyasi bilan çiqaring, toki foydalanuvçi uni asl IrmoqDevdan ajrata olsin.
