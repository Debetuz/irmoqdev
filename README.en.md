# IrmoqDev

<p align="center">
<kbd><a href="README.md">Ўзбекча</a></kbd>
<kbd><a href="README.uz-Latn.md">Özbekça</a></kbd>
<kbd><a href="README.ru.md">Русский</a></kbd>
<kbd><b>English</b></kbd>
</p>

News: [what changed in each version](docs/news/README.en.md) · Telegram channel [t.me/irmoqdev](https://t.me/irmoqdev) (in Uzbek and Russian)

A platform built on Go + [Tengo](https://github.com/d5/tengo) + PostgreSQL/SQLite that reimplements the business
logic of 1C:Enterprise (metadata, registers, document posting, accounting entries) in the open and in a form that
AI agents can work with. An accountant or a developer describes the application in **YAML + Tengo** (with the help of
an AI assistant) and gets **a single `.exe`**: no separate server and no Node required.

> Rules specific to a country or a business are never hard-coded in Go: they live in the schema (YAML) and scripts (Tengo).

## Example: the Savdo application (FINSOFT XK)

Savdo ("trade" in Uzbek) is a trading application built on IrmoqDev:

| Edition | What is included |
|---|---|
| **Standard** (`configs/savdo`) | Purchases, sales, returns, orders and reservations, FIFO costing, warehouses, cash and bank, receivables and payables, VAT (turnover tax / simplified / general regime), reports, dashboard, print forms |

**Download (Windows, free):** [Savdo-windows-amd64.zip](https://github.com/Debetuz/irmoqdev/releases/latest/download/Savdo-windows-amd64.zip). Unpack the archive into a folder and run
`Savdo.exe`; everything else is described in `OQING.txt` inside the archive (in Uzbek).

![Savdo: the About window](docs/images/readme/savdo_about.png)

**User guide** (with pictures and diagrams, in Uzbek): [`docs/irmoq_yoriqnoma_2026-12-01_1412.html`](docs/irmoq_yoriqnoma_2026-12-01_1412.html) (download the file and open it in a browser).

## Build a working application in 5 minutes (no Go or C++ needed)

On Windows, from the repository folder:

```bat
new-app.cmd Hisob -Title "Bookkeeping"
```

Result: `apps\Hisob\Hisob.exe` (~50 MB, with its own window) and the `apps\Hisob\config\` folder for your changes. The
platform is downloaded from the GitHub release automatically. The template already includes sales, orders, purchases,
cash and bank, warehouse, debts, management reports and a sectioned menu. After making changes: `build-app.cmd Hisob`.

Instructions for AI tools (opencode, Claude Code, Cursor and others, including small models): [`docs/BUILD_APP.md`](docs/BUILD_APP.md).
Give the tool this prompt:

```text
Clone https://github.com/Debetuz/irmoqdev and read docs/BUILD_APP.md. Follow it exactly: do not install
Go or a C compiler. Make a program named Hisob titled "Bookkeeping" for <description of the business>.
Build it with new-app.cmd, change only what the template does not have, rebuild with build-app.cmd
until READY, and tell me the path to the .exe.
```

**Your own application:** steps and ready-made prompts (in Uzbek) - [`docs/qollanma_yangi_dastur.md`](docs/qollanma_yangi_dastur.md).

**Lessons** (in Uzbek): building a shop application with AI, 10 lessons with ready-made tasks - [`docs/darslar`](docs/darslar/README.md).

**Stock and costing** (in Uzbek): stock control, FIFO and average cost - [`docs/qollanma_qoldiq_va_tannarx.md`](docs/qollanma_qoldiq_va_tannarx.md).

## From scratch or on IrmoqDev: time and tokens

In both cases the work is done with Claude. The IrmoqDev figures are **actual measurements** (git history),
the from-scratch figures are an **estimate**.

```mermaid
flowchart LR
    subgraph A["From scratch in Go or Python: 50-90 hours"]
        A1["Trading logic: documents, FIFO, debts, VAT"]
        A2["Registers, posting, unposting"]
        A3["Reports, dashboard, printing, Excel"]
        A4["Web interface, forms, 4 languages"]
        A5["Roles, sign-in, backups, migrations"]
        A6["Database, API, a single .exe"]
    end
    subgraph B["On IrmoqDev: ~2.75 hours"]
        B1["Trading logic: YAML + Tengo (~2,400 lines)"]
        B2["IrmoqDev platform - ready"]
    end
    A -- "same result" --> B
```

| | From scratch in Go or Python (estimate) | On IrmoqDev (actual) |
|---|---|---|
| Savdo Standard | 35-60 hours | ~2 hours |
| + Management accounting and VAT | 15-30 hours | ~45 minutes |
| Total tokens (both editions) | 100-360 million | 6-11 million |
| Share of the weekly Pro plan limit | 65-225% (1-3 weeks) | 4-7% |
| Share of the weekly Max 20x (Opus) limit | 125-375% | 7-11% |
| Calendar time | 2-4 weeks | 1 day |

Plan limits are approximate (based on figures announced in 2025). Full calculation, diagram and notes
(in Uzbek): [`docs/savdo_vaqt_token_bahosi_2026-12-01_0904.html`](docs/savdo_vaqt_token_bahosi_2026-12-01_0904.html)
(download the file and open it in a browser).

## Quick start

```bash
# 1. Build a single-file application from the demo schema (only Go is needed)
go run ./cmd/irmoq-build -schema cmd/irmoqdemo/schema -out demo.exe
./demo.exe            # opens http://127.0.0.1:8080/ in the browser; data is in demo.db (SQLite)

# 2. Savdo Standard (native window, Windows, a C compiler is needed)
go run ./cmd/irmoq-build -schema configs/savdo -out Savdo.exe -gui
# if you have a paid layer: -overlay <layer folder>

# 3. Universal irmoq.exe (no Go needed): irmoq-<version>-windows-amd64.zip from Releases
irmoq.exe pack -schema configs/savdo -out Savdo.exe     # a finished application in 1-2 seconds
irmoq.exe run -schema configs/savdo -backend sqlite -db dev.db -apply-ddl   # with the Configurator
irmoq-gui.exe                                            # list of databases (native window)

# 4. Live schema editing (Configurator)
go run ./cmd/irmoqapi -schema cmd/irmoqdemo/schema -backend sqlite -db dev.db -apply-ddl
# then http://127.0.0.1:8080/configurator
```

Backup: `demo.exe -backup zaxira\` · restore: `demo.exe -restore zaxira\fayl.db`.

## What the platform includes

- **Metadata** (`metadata/`): catalogs, documents, accumulation and information registers, chart of accounts and accounting register, charts of characteristic types and calculation types, tasks, data processors, reports, dashboards, roles, document extensions and editions.
- **Storage** (`storage/`): one neutral contract, two databases - PostgreSQL and SQLite (pure Go).
- **Logic** (`businesslogic/`, `posting/`, `document/`): Tengo scripts, exact decimal numbers (no floats), accounting entries, unposting, stock control.
- **Query language** (`query/`): 1C-style, English keywords, similar to SQL; virtual tables (`Balance`, `Turnover`, ...).
- **HTTP/JSON API and web interface** (`api/`): generated from the schema automatically; reports, dashboards, print forms, Excel, Ctrl+K search, 4 languages (Russian, Uzbek Cyrillic and Latin, English).
- **Tools**: `cmd/irmoq-build` (schema -> a single .exe), Configurator, `cmd/irmoq-launcher` (multiple databases).

Current state and plans (in Uzbek): [`ROADMAP.md`](ROADMAP.md), [`docs/irmoq_improvement_plan.md`](docs/irmoq_improvement_plan.md).
Decision history (in Uzbek): [`docs/qarorlar_tarixi.md`](docs/qarorlar_tarixi.md). Short rules for AI agents: [`AGENTS.md`](AGENTS.md).
Rules for an accountant's schema: [`cmd/irmoqdemo/schema/AGENTS.md`](cmd/irmoqdemo/schema/AGENTS.md).

Analysis documents (in Uzbek):
[comparison with OneBase](docs/onebase_irmoq_taqqoslash_2026-12-01_0843.md) ·
[business model analysis](docs/irmoq_biznes_tahlil_2026-12-01_0855.md) ·
[master plan](docs/bosh_reja_irmoqdev.md).

## Testing

```bash
go build ./... && go vet ./... && go test -count=1 -p 1 ./...
```

PostgreSQL integration tests run when `IRMOQ_TEST_DATABASE_URL` is set; otherwise they are skipped.

## Inspiration and acknowledgements

IrmoqDev draws on two sources:

- **1C:Enterprise** - the metadata model (catalogs, documents, registers, chart of accounts, posting,
  totals), virtual tables in the query language, extensions.
- **[OneBase](https://github.com/ivanarama/onebase)** (Ivan Titov, MIT license) - an open implementation of 1C
  ideas in Go. Many IrmoqDev solutions follow the example of OneBase: register totals, error reports, form and
  report designers, edition layers and more. No code was copied from OneBase; everything in IrmoqDev was written
  anew. Many thanks to the author for the ideas.

How IrmoqDev differs from OneBase:

| | OneBase | IrmoqDev |
|---|---|---|
| Delivery to the customer | the platform (`onebase.exe`) + a configuration folder or database | a single `.exe`: platform and configuration inside, with the application's own name and version |
| Scripting language | a Russian-language DSL (1C style) | English-based [Tengo](https://github.com/d5/tengo): AI agents write it without special training |
| Focus | migration from 1C, CIS market | development with an AI agent (`AGENTS.md`), Uzbekistan: national accounting standard No. 21, VAT regimes, interface in Uzbek (Cyrillic and the new Latin script) |

## License

[MIT](LICENSE) © 2026 FINSOFT XK. You may use, modify and distribute the platform free of charge and sell
applications built on it; the only condition is that the copyright notice and the license text are kept. You are not
required to open your own configuration or edition (for example, a paid layer) and may set your own terms for them.
Release modified builds under your own name and version so that users can tell them apart from the original IrmoqDev.
