# IRMOQ

[Ўзбекча (кирилл)](README.md) · **Özbekça (lotin)**

Yangiliklar va qöllanmalar: Telegram kanal [t.me/irmoqdev](https://t.me/irmoqdev)

Go + [Tengo](https://github.com/d5/tengo) + PostgreSQL/SQLite platformasi: 1S:Predpriyatiyening
biznes mantiğini (metamaʼlumot, registrlar, hujjatni ötkaziş, provodkalar) oçiq va SI-agentlar
bilan işlaşga qulay tarzda qayta quradi. Buxgalter yoki dasturçi öz sxemasini **YAML + Tengo**
bilan yozadi (SI yordamçi bilan) va natijada **bitta `.exe`** oladi: server ham, Node ham kerak emas.

> Mamlakat va biznesga xos qoida Go kodida qotirilmaydi: u sxema (YAML) va skript (Tengo)da.

## Misol: Savdo dasturi (FINSOFT XK)

IRMOQ ustida qurilgan savdo dasturi, ikki naşrda:

| Naşr | Nima bor |
|---|---|
| **Standart** (`configs/savdo`) | Xarid, sotuv, qaytariş, buyurtmalar va rezerv, FIFO tannarx, omborlar, kassa va bank, qarzlar, QQS (aylanmadan soliq / soddalaştirilgan / umumiy rejim), hisobotlar, daşbord, bosma şakllar |
| **Boşqaruv hisobi** (pullik naşr) | Standart + BHMS 21 asosidagi hisoblar rejasi, har bir hujjatning provodkalari (QQS 4410/6410 bilan), aylanma-saldo vedomosti |

**Boşqaruv hisobini sotib oliş uçun:** FINSOFT XK, tel. [+998 97 747 41 52](tel:+998977474152)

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

**Öz dasturingizni yasaş:** qadamlar va tayyor promtlar - [`docs/qollanma_yangi_dastur.uz-Latn.md`](docs/qollanma_yangi_dastur.uz-Latn.md).

**Ombor va tannarx:** qoldiq nazorati, FIFO va örtaça tannarx - [`docs/qollanma_qoldiq_va_tannarx.md`](docs/qollanma_qoldiq_va_tannarx.md) (kirillda).

## Noldan yoziş va IRMOQ bilan: vaqt va token

Ikkala variantda ham Claude yordamida işlanadi. IRMOQ böyiça raqamlar **haqiqiy ölçov** (git tarixi),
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
    subgraph B["IRMOQ bilan: ~2,75 soat"]
        B1["Savdo mantiği: YAML + Tengo (~2 400 qator)"]
        B2["IRMOQ platformasi - tayyor"]
    end
    A -- "bir xil natija" --> B
```

| | Go/Pythonda noldan (taxmin) | IRMOQ bilan (haqiqiy) |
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
Qarorlar tarixi: [`CLAUDE.md`](CLAUDE.md). SI-agentlar uçun qisqa qoidalar: [`AGENTS.md`](AGENTS.md).
Buxgalter sxemasi uçun qoidalar: [`cmd/irmoqdemo/schema/AGENTS.md`](cmd/irmoqdemo/schema/AGENTS.md).

Tahlil hujjatlari (HTML, yuklab brauzerda oçing):
[OneBase bilan taqqoslaş](docs/onebase_irmoq_taqqoslash_2026-12-01_0843.html) ·
[biznes modeli tahlili](docs/irmoq_biznes_tahlil_2026-12-01_0855.html) ·
[boş reja](docs/bosh_reja_irmoqdev.html).

## Anonim statistika va dasturlar körgazmasi

`irmoq.exe` (0.36+) `install`, `check`, `run` va `pack` buyruqlarida kiçik anonim xabar yuboradi: tasodifiy örnatiş
raqami, loyiha xeşi, versiya, OT, SI agent nomi, `app.yaml` dagi `category:` va obyektlar soni. Maʼlumotlar, nomlar,
yöllar, promptlar va IP yuborilmaydi; mijoz kompyuteridagi tayyor dastur (Savdo.exe va b.) hech narsa yubormaydi.
Öçiriş: `irmoq telemetry off` yoki `IRMOQ_TELEMETRY=off`. Batafsil: [docs/TELEMETRY.md](docs/TELEMETRY.md),
oçiq natija: <https://irmoq-telemetry.ibrohim-x78.workers.dev/>.

IRMOQ'da dastur qurdingizmi? [SHOWCASE.md](SHOWCASE.md) ga qöşing yoki repozitoriyga `irmoq-app` mavzusini bering.

## Tekşiriş

```bash
go build ./... && go vet ./... && go test -count=1 -p 1 ./...
```

PostgreSQL integrasion testlari `IRMOQ_TEST_DATABASE_URL` berilsa işlaydi, aks holda ötkazib yuboriladi.

## Ilhom manbalari va minnatdorçilik

IRMOQ ikki manbadan ilhomlangan:

- **1S:Predpriyatiye** - metamaʼlumotlar modeli (maʼlumotnoma, hujjat, registrlar, hisoblar rejasi,
  ötkaziş, jamlanmalar), sörov tilidagi virtual jadvallar, kengaytmalar.
- **[OneBase](https://github.com/ivanarama/onebase)** (Ivan Titov, MIT lisenziyasi) - Goda 1S
  ğoyalarini oçiq qayta quriş. IRMOQning köp yeçimlari OneBase namunasida qilingan: registr
  jamlanmalari, xato hisoboti, şakl va hisobot konstruktorlari, naşr qatlamlari va boşqalar.
  Kod OneBasedan köçirilmagan, IRMOQda hammasi qaytadan yozilgan. Ğoyalar uçun muallifga katta rahmat.

IRMOQning OneBasedan farqi:

| | OneBase | IRMOQ |
|---|---|---|
| Mijozga yetkaziş | platforma (`onebase.exe`) + konfigurasiya papkasi yoki bazasi | bitta `.exe`: platforma va konfigurasiya içida, dastur nomi va versiyasi bilan |
| Skript tili | rus tilidagi DSL (1S uslubida) | inglizça [Tengo](https://github.com/d5/tengo): SI agentlar maxsus örgatilmasdan yozadi |
| Möljal | 1Sdan ötiş, MDH bozori | SI agent bilan yoziş (`AGENTS.md`), Özbekiston: BHMS 21, QQS rejimlari, özbek kirill va yangi lotin interfeysi |

## Lisenziya

[MIT](LICENSE) © 2026 FINSOFT XK. Platformani bepul işlatiş, özgartiriş, tarqatiş va uning ustida dastur
sotiş mumkin; şart bitta: mualliflik yozuvi va lisenziya matni saqlanadi. Öz konfigurasiyangiz va
naşringizni (masalan, pullik qatlamni) oçiş majburiyati yöq, unga öz şartlaringizni qöyasiz.
Özgartirilgan yiğmani öz nomi va versiyasi bilan çiqaring, toki foydalanuvçi uni asl IRMOQdan ajrata olsin.
