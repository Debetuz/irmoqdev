# IrmoqDev

<p align="center">
<kbd><b>Ўзбекча</b></kbd>
<kbd><a href="README.uz-Latn.md">Özbekça</a></kbd>
<kbd><a href="README.ru.md">Русский</a></kbd>
<kbd><a href="README.en.md">English</a></kbd>
</p>

> **English:** IrmoqDev is an open-source platform for building business applications (trade, warehouse, cash,
> accounting) from YAML and scripts with the help of AI; the result is a single `.exe`. [Read in English](README.en.md)
>
> **Русский:** IrmoqDev - открытая платформа для создания бизнес-программ (торговля, склад, касса, учет) на YAML
> и скриптах с помощью ИИ; результат - один `.exe`. [Читать на русском](README.ru.md)

Янгиликлар: [ҳар версияда нима ўзгарди](docs/news/README.md) · Телеграм канал [t.me/irmoqdev](https://t.me/irmoqdev) (ўзбекча ва русча)

Go + [Tengo](https://github.com/d5/tengo) + PostgreSQL/SQLite платформаси: 1С:Предприятиенинг
бизнес мантиғини (метамаълумот, регистрлар, ҳужжатни ўтказиш, проводкалар) очиқ ва ИИ-агентлар
билан ишлашга қулай тарзда қайта қуради. Бухгалтер ёки дастурчи ўз схемасини **YAML + Tengo**
билан ёзади (ИИ ёрдамчи билан) ва натижада **битта `.exe`** олади: сервер ҳам, Node ҳам керак эмас.

> Мамлакат ва бизнесга хос қоида Go кодида қотирилмайди: у схема (YAML) ва скрипт (Tengo)да.

## Мисол: Savdo дастури (FINSOFT XK)

IrmoqDev устида қурилган савдо дастури:

| Нашр | Нима бор |
|---|---|
| **Стандарт** (`configs/savdo`) | Харид, сотув, қайтариш, буюртмалар ва резерв, FIFO таннарх, омборлар, касса ва банк, қарзлар, ҚҚС (айланмадан солиқ / соддалаштирилган / умумий режим), ҳисоботлар, дашборд, босма шакллар |

**Юклаб олиш (Windows, бепул):** [Savdo-windows-amd64.zip](https://github.com/Debetuz/irmoqdev/releases/latest/download/Savdo-windows-amd64.zip). Архивни папкага очиб, `Savdo.exe` ни ишга
туширинг; қолгани архивдаги `OQING.txt` да.

![Savdo: «О программе» ойнаси](docs/images/readme/savdo_about.png)

**Ишлатиш бўйича йўриқнома** (расм ва схемалар билан): [`docs/irmoq_yoriqnoma_2026-12-01_1412.html`](docs/irmoq_yoriqnoma_2026-12-01_1412.html) (файлни юклаб, браузерда очинг).

## Тайёр дастурни 5 дақиқада йиғиш (Go ва C++ керак эмас)

Windows'да репозиторий ичида:

```bat
new-app.cmd Hisob -Title "Хисоб-китоб"
```

Натижа: `apps\Hisob\Hisob.exe` (~50 МБ, ўз ойнаси билан) ва таҳрирлаш учун `apps\Hisob\config\`. Платформа GitHub
релизидан ўзи юкланади. Савдо, буюртма, харид, касса ва банк, омбор, қарзлар, бошқарув ҳисоботлари ва бўлимли
меню шаблонда бор. Ўзгартиргандан кейин: `build-app.cmd Hisob`.

ИИ восита (opencode, Claude Code, Cursor ва ҳ.к., кичик модель билан ҳам) учун йўриқнома: [`docs/BUILD_APP.md`](docs/BUILD_APP.md).
Унга шундай промт беринг:

```text
Clone https://github.com/Debetuz/irmoqdev and read docs/BUILD_APP.md. Follow it exactly: do not install
Go or a C compiler. Make a program named Hisob titled "Хисоб-китоб" for <бизнес тавсифи>.
Build it with new-app.cmd, change only what the template does not have, rebuild with build-app.cmd
until READY, and tell me the path to the .exe.
```

**Ўз дастурингизни ясаш:** қадамлар ва тайёр промтлар - [`docs/qollanma_yangi_dastur.md`](docs/qollanma_yangi_dastur.md).

**Дарслар:** СИ ёрдамида дўкон дастурини тузиш, 10 та дарс, ҳар бирида тайёр топшириқлар - [`docs/darslar`](docs/darslar/README.md).

**Омбор ва таннарх:** қолдиқ назорати, ФИФО ва ўртача таннарх - [`docs/qollanma_qoldiq_va_tannarx.md`](docs/qollanma_qoldiq_va_tannarx.md).

## Нолдан ёзиш ва IrmoqDev билан: вақт ва токен

Иккала вариантда ҳам Claude ёрдамида ишланади. IrmoqDev бўйича рақамлар **ҳақиқий ўлчов** (git тарихи),
нолдан ёзиш бўйича **тахмин**.

```mermaid
flowchart LR
    subgraph A["Go ёки Python тилида нолдан: 50-90 соат"]
        A1["Савдо мантиғи: ҳужжатлар, FIFO, қарзлар, ҚҚС"]
        A2["Регистрлар, ўтказиш, бекор қилиш"]
        A3["Ҳисоботлар, дашборд, чоп этиш, Excel"]
        A4["Веб-интерфейс, формалар, 4 тил"]
        A5["Роллар, кириш, захира, миграция"]
        A6["База, API, битта .exe"]
    end
    subgraph B["IrmoqDev билан: ~2,75 соат"]
        B1["Савдо мантиғи: YAML + Tengo (~2 400 қатор)"]
        B2["IrmoqDev платформаси - тайёр"]
    end
    A -- "бир хил натижа" --> B
```

| | Go ёки Python тилида нолдан (тахмин) | IrmoqDev билан (ҳақиқий) |
|---|---|---|
| Savdo Стандарт | 35-60 соат | ~2 соат |
| + Бошқарув ҳисоби ва ҚҚС | 15-30 соат | ~45 дақиқа |
| Жами токен (иккала нашр) | 100-360 млн | 6-11 млн |
| Pro тарифининг ҳафталик улуши | 65-225% (1-3 ҳафта) | 4-7% |
| Max 20x (Opus) ҳафталик улуши | 125-375% | 7-11% |
| Календарь муддат | 2-4 ҳафта | 1 кун |

Тариф чегаралари тахминий (2025 йилда эълон қилинган рақамлар асосида). Тўлиқ ҳисоб, схема ва
изоҳлар: [`docs/savdo_vaqt_token_bahosi_2026-12-01_0904.html`](docs/savdo_vaqt_token_bahosi_2026-12-01_0904.html)
(файлни юклаб, браузерда очинг).

## Тез бошлаш

```bash
# 1. Демо схемадан битта файлли дастур йиғиш (фақат Go керак)
go run ./cmd/irmoq-build -schema cmd/irmoqdemo/schema -out demo.exe
./demo.exe            # браузерда http://127.0.0.1:8080/ очилади; маълумот - demo.db (SQLite)

# 2. Savdo Стандарт (натив ойна, Windows, C компилятори керак)
go run ./cmd/irmoq-build -schema configs/savdo -out Savdo.exe -gui
# пуллик қатлам бўлса: -overlay <қатлам папкаси>

# 3. Универсал irmoq.exe (Go керак эмас): Releases'дан irmoq-<версия>-windows-amd64.zip
irmoq.exe pack -schema configs/savdo -out Savdo.exe     # 1-2 сонияда тайёр дастур
irmoq.exe run -schema configs/savdo -backend sqlite -db dev.db -apply-ddl   # Конфигуратор билан
irmoq-gui.exe                                            # базалар рўйхати (натив ойна)

# 4. Схемани жонли таҳрирлаш (Конфигуратор)
go run ./cmd/irmoqapi -schema cmd/irmoqdemo/schema -backend sqlite -db dev.db -apply-ddl
# сўнг http://127.0.0.1:8080/configurator
```

Захира: `demo.exe -backup zaxira\` · тиклаш: `demo.exe -restore zaxira\fayl.db`.

## Нималар бор

- **Метамаълумот** (`metadata/`): маълумотнома, ҳужжат, жамғарувчи ва маълумот регистрлари, ҳисоблар режаси ва бухгалтерия регистри, ПВХ, ПВР, вазифалар, ишлов бериш, ҳисоботлар, дашбордлар, роллар, ҳужжат кенгайтмалари ва нашрлар.
- **Сақлаш** (`storage/`): битта нейтрал контракт, икки база - PostgreSQL ва SQLite (pure Go).
- **Мантиқ** (`businesslogic/`, `posting/`, `document/`): Tengo скриптлари, аниқ ўнли сон (float йўқ), проводка, ўтказишни бекор қилиш, қолдиқ назорати.
- **Сўров тили** (`query/`): 1С услубидаги, инглизча, SQL тилига ўхшаш; виртуал жадваллар (`Balance`, `Turnover`, ...).
- **HTTP/JSON API ва веб-интерфейс** (`api/`): схемадан автоматик; ҳисоботлар, дашбордлар, босма шакллар, Excel, Ctrl+K қидирув, 4 тил (рус, ўзбек кирилл ва лотин, инглиз).
- **Асбоблар**: `cmd/irmoq-build` (схема -> битта .exe), Конфигуратор, `cmd/irmoq-launcher` (бир нечта база).

Жорий ҳолат ва режа: [`ROADMAP.md`](ROADMAP.md), [`docs/irmoq_improvement_plan.md`](docs/irmoq_improvement_plan.md).
Қарорлар тарихи: [`docs/qarorlar_tarixi.md`](docs/qarorlar_tarixi.md). ИИ-агентлар учун қисқа қоидалар: [`AGENTS.md`](AGENTS.md).
Бухгалтер схемаси учун қоидалар: [`cmd/irmoqdemo/schema/AGENTS.md`](cmd/irmoqdemo/schema/AGENTS.md).

Таҳлил ҳужжатлари:
[OneBase билан таққослаш](docs/onebase_irmoq_taqqoslash_2026-12-01_0843.md) ·
[бизнес модели таҳлили](docs/irmoq_biznes_tahlil_2026-12-01_0855.md) ·
[бош режа](docs/bosh_reja_irmoqdev.md).

## Текшириш

```bash
go build ./... && go vet ./... && go test -count=1 -p 1 ./...
```

PostgreSQL интеграцион тестлари `IRMOQ_TEST_DATABASE_URL` берилса ишлайди, акс ҳолда ўтказиб юборилади.

## Илҳом манбалари ва миннатдорчилик

IrmoqDev икки манбадан илҳомланган:

- **1С:Предприятие** - метамаълумотлар модели (маълумотнома, ҳужжат, регистрлар, ҳисоблар режаси,
  ўтказиш, жамланмалар), сўров тилидаги виртуал жадваллар, кенгайтмалар.
- **[OneBase](https://github.com/ivanarama/onebase)** (Иван Титов, MIT лицензияси) - Go'да 1С
  ғояларини очиқ қайта қуриш. IrmoqDev'нинг кўп ечимлари OneBase намунасида қилинган: регистр
  жамланмалари, хато ҳисоботи, шакл ва ҳисобот конструкторлари, нашр қатламлари ва бошқалар.
  Код OneBase'дан кўчирилмаган, IrmoqDev'да ҳаммаси қайтадан ёзилган. Ғоялар учун муаллифга катта раҳмат.

IrmoqDev'нинг OneBase'дан фарқи:

| | OneBase | IrmoqDev |
|---|---|---|
| Мижозга етказиш | платформа (`onebase.exe`) + конфигурация папкаси ёки базаси | битта `.exe`: платформа ва конфигурация ичида, дастур номи ва версияси билан |
| Скрипт тили | рус тилидаги DSL (1С услубида) | инглизча [Tengo](https://github.com/d5/tengo): ИИ агентлар махсус ўргатилмасдан ёзади |
| Мўлжал | 1С'дан ўтиш, MDH бозори | ИИ агент билан ёзиш (`AGENTS.md`), Ўзбекистон: БҲМС 21, ҚҚС режимлари, ўзбек кирилл ва янги лотин интерфейси |

## Лицензия

[MIT](LICENSE) © 2026 FINSOFT XK. Платформани бепул ишлатиш, ўзгартириш, тарқатиш ва унинг устида дастур
сотиш мумкин; шарт битта: муаллифлик ёзуви ва лицензия матни сақланади. Ўз конфигурацияингиз ва
нашрингизни (масалан, пуллик қатламни) очиш мажбурияти йўқ, унга ўз шартларингизни қўясиз.
Ўзгартирилган йиғмани ўз номи ва версияси билан чиқаринг, токи фойдаланувчи уни асл IrmoqDev'дан ажрата олсин.
