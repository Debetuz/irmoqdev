# IRMOQ — AI-ёрдамида яратиладиган очиқ платформа: батафсил Roadmap

> **Eslatma (2026-12-16):** bu hujjat 2026-10-02 holatida qolgan. Joriy reja va holat - `docs/irmoq_improvement_plan.md`, versiyalar - `CHANGELOG.md`.


Сана: 2026-09-05. Мақсад: бухгалтер/финансист даражасидаги фойдаланувчи
дастурчи бўлмасдан туриб, AI чат ёрдамчиси (Cursor, Claude, Gemini) билан
ўзининг ҳисоб-китоб мантиғини YAML+Tengo кўринишида ёзиб, натижада
мустақил, битта файллик `.exe` дастур сифатида қуриб ола олиши.

Бу ҳужжат — **таклиф ва таҳлил**, `CLAUDE.md`даги муздатилган қарорларни
ЎЗГАРТИРМАЙДИ. Ҳар бир янги қадам аниқ "муздатилган" (аллақачон қурилган,
ўзгармайдиган) ёки "очиқ савол" (сиздан тасдиқ керак) деб белгиланган.

---

## ЖОРИЙ ҲОЛАТ (2026-10-02) — қуйидаги §0–§5 2026-09-05 ҳолатини сақлайди (тарих)

**Бажарилган:** §2.1–§2.6 (A–F) ҳаммаси ✅. Улардан ташқари режада бўлмаган, лекин
қурилганлар: маълумот регистри (+ҳужжатга бўйсунувчи тури), регистр ва леджер
жамланмалари (`totals`), сўров тили (`query/`, 7 босқич), ҳисобот/дашборд/босма шакл,
ўрнатилган веб-UI, Конфигуратор (Monaco, форма дизайнери, ҳисобот конструктори),
Launcher + native ойна (`irmoq-build -gui`), i18n (4 тил + пакетлар), ҳужжат рақами,
ўчириш белгиси, "асосида киритиш", ҳолатлар, Catalog/Document схема миграцияси,
SQLite→PostgreSQL кўчириш, захира/тиклаш, login ҳимояси, `choice_filter`.
Тафсилот — `CLAUDE.md` (ҳар бир бўлим санаси билан).

**Қолган иш (устувор тартибда):**

| # | Банд | Нима кам | Изоҳ |
|---|---|---|---|
| 1 | Роллар ва ҳуқуқлар (RBAC/RLS, §6.6/§26) | ✅ Объект даражаси, ✅ қатор даражаси (RLS: ҳужжат, маълумотнома, регистрлар, леджер, ҳисоботлар), ✅ майдон маскалаш, ✅ TOTP, ✅ OIDC/SSO (2026-10-02). **Қолган:** WebAuthn, группа-claim → рол | `CLAUDE.md` "RBAC", "RLS", "TOTP/OIDC" |
| 2 | ✅ Узлуксиз (gapless) рақамлаш (`numbering.assign: post`, 2026-10-02) | Бекор қилиш ҳужжатлари қоидаси алоҳида қарор | `CLAUDE.md` |
| 3 | ✅ Аудит изи (`audit_trail`, 2026-10-02) | `sys_audit_log`: INSERT/UPDATE диффи, фойдаланувчи; партиция/BRIN ва совуқ архив йўқ | GoBD/SOX |
| 4 | ✅ 6 та `kind:`нинг storage/API қатлами (2026-10-02): task, processor, ПВХ, ПВР + ҳисоб-китоб регистри, mapping runtime | ✅ Перерасчет (`recalculate`) ва mapping натижасини леджерга ёзиш (`materialize`) ҳам қурилди (2026-10-02) | `CLAUDE.md` "6 та kind" |
| 5 | ✅ Проводка учун қолдиққа асосланган Smart Retry (`ledger_balances.<Ledger>.get`, 2026-10-02) | Ҳисоб ўқилади → қулфланади → транзакцияда қайта текширилади | `CLAUDE.md` |
| 6 | ✅/қисман Миграция доираси (2026-10-02): янги обьектлар (регистр, топшириқ, леджер, ҳисоб-китоб, аудит, жамлама ...) жадваллари мавжуд базага автоматик қўшилади | **Қолган:** мавжуд регистр/ҳисоблар режаси жадвали ўзгариши, RETYPE, DROP — ҳамон янги база талаб қилади | `CLAUDE.md` |
| 7 | OneBase'дан олинмаганлар | Excel'дан босма шакл, TOTP/OIDC, `refresh_on`, ёпишда тасдиқ, `CheckRefs` | Рўйхат: `CLAUDE.md` "OneBase ... solishtirish" |
| 8 | Очиқ қарорлар | Ҳостингдаги йиғиш ("IRMOQ Cloud"), FDW (§11), HTTP интеграциялар (§10.3), тақсимланган синхронизация | Дизайн/ёзув даражасида |

**Маълум чекловлар:** Linux/macOS учун native ойна йўқ; SQLite'да жамлама ёзуви
Post'ни ~3.5 баравар секинлаштиради (9 мс); захира учун UI тугмаси ва автожадвал йўқ.

---

## 0. Ҳалол аудит — ҳозир АНИҚ нима бор (кодга қараб, тахминсиз) — 2026-09-05 ҳолати

| Қатлам | Пакет | Ҳолат | Асосий far |
|---|---|---|---|
| 1 — Metadata Engine | `metadata/` | ✅ тайёр | YAML → Parse → Link → Finalize, 13 та `kind:` (catalog, register, information_register, document, chart_of_characteristics, processor, task, chart_of_calculations, calculation_register, subconto_type, chart_of_accounts, accounting_register, chart_of_accounts_mapping) |
| 2 — StorageEngine | `storage/`, `storage/postgres/` | ✅ тайёр (фақат PostgreSQL) | Neytral Record/Query/Engine/Tx контракти, DDL генерацияси, Append-Only, Deterministic Lock Ordering (advisory lock), optimistic concurrency |
| 3 — Business Logic (skript) | `businesslogic/` | ✅ тайёр | Tengo VM, `decimal(...)` табиий операторлар, `movements.<Register>.add(...)`, `reject(msg)` |
| 4 — PostDocument оркестрацияси | `posting/` | ✅ тайёр | prefetch → Tengo → BeginTx → Lock → micro-check → BulkInsert → Commit, Smart Retry |
| Демо/исбот | `cmd/irmoqdemo/` | ✅ тайёр | metadata+storage'ни `.exe`гача (`GOOS=windows go build`) исботлайдиган CLI, `go:embed schema/` намунаси |
| AI кўрсатмалари | `AGENTS.md` (асосий, инглизча) + `CLAUDE.md` (тўлиқ тарих, ўзбекча) | ✅ тайёр | — |
| **5 — Ҳужжат ҳаёт цикли** (яратиш/таҳрирлаш/ўтказиш ҳолати) | `document/` | ✅ тайёр (2026-09-05, 2026-09-06'да ledger'гача кенгайтирилди) | `Create`/`Update`/`Unpost` (энди ledger_* учун ҳам) — қаранг: §2.1, CLAUDE.md "Bosqich A"/"Bosqich B" |
| **6 — AccountingRegister (проводка)** | `businesslogic/`, `posting/`, `document/` | ✅ ҚУРИЛДИ (2026-09-06) | Икки томонлама ёзув (`entries.<Ledger>.add`), Chart of Accounts seed (deterministic UUID), `posting.Post()`/`document.Unpost` интеграцияси — қаранг: §2.2, CLAUDE.md "Bosqich B" |
| **7 — SQLite backend** | `storage/sqlite/` | ✅ ҚУРИЛДИ (DDL 2026-09-06, Engine/Tx 2026-09-14) | `modernc.org/sqlite` v1.46.1 (pure Go); Postgres контракт сценарийлари SQLite учун ҳам ўтади, API орқали ҳужжат ҳаёт цикли SQLite'да уч-дан-учга тасдиқланган; `cmd/irmoqapi -backend sqlite` — қаранг: `storage/sqlite/README.md`, CLAUDE.md "Bosqich C — Engine/Tx" |
| **8 — Build system (.exe)** | `cmd/irmoq-build/`, `standalone/` | ✅ ҚУРИЛДИ (2026-09-14, локал CLI — A вариант) | `irmoq-build -schema <папка> [-check] -out X.exe` — схема embed қилинган, серверсиз (SQLite) дастур; демо схемадан ҳақиқий exe йиғиб ишга тушириш тест билан тасдиқланган — қаранг: `standalone/README.md`, CLAUDE.md "Bosqich D" |
| **9 — HTTP/JSON API** | `api/`, `cmd/irmoqapi/` | ✅ ҚУРИЛДИ (2026-09-09, ФАҚАТ PostgreSQL) | 13 та `kind:` туридан ФАҚАТ 5 таси (Catalog/Register/Document/ChartOfAccounts/AccountingRegister — сабаби: қолганларида storage қатлами УМУМАН йўқ) — қаранг: §2.5, CLAUDE.md "Bosqich E" |
| **10 — Схема-муаллифлик қўлланмаси (accountants uchun)** | `cmd/irmoqdemo/schema/AGENTS.md` | ✅ ҚУРИЛДИ (2026-09-06) | Асосий (репо илдизидаги) `AGENTS.md` ҳамон Go-контрибьютор учун; бухгалтер учун АЛОҲИДА, торроқ намуна демо схема папкасининг ичида, реал файллар (`catalogs/`, `registers/`, `documents/sale.yaml`) билан ёнма-ён — қаранг: §2.6, CLAUDE.md "Bosqich F" |

Хулоса: **ядро (Core Engine) ва Adapter/Bridge меъморияси, decimal
биринчи-тоифалилиги, AI-friendly инглизча синтаксис — ҲАММАСИ аллақачон
сизнинг талабингиз бўйича амалга оширилган ва музлатилган.** Қолган иш —
юқоридаги 5–10-бандлар: ҳужжат ҳаёт цикли, проводка, SQLite, build
tizimi, API ва бухгалтерлар учун қўлланма.

---

## 1. Репозиторий структураси

### 1.1. Ҳозирги (муздатилган, ўзгармайди)

```
irmoqdev/
├── AGENTS.md              # ASOSIY, kо'p-vositali AI ko'rsatma (inglizcha)
├── CLAUDE.md               # To'liq, sanalangan qaror tarixi (o'zbekcha)
├── go.mod / go.sum
├── metadata/                # 1-qavat: sxema (YAML -> Parse -> Link -> Finalize)
│   └── README.md
├── storage/                 # 2-qavat: neytral kontrakt
│   ├── postgres/             # birinchi (va yagona) backend
│   └── README.md
├── businesslogic/            # 3-qavat: Tengo skript ijrosi
│   └── README.md
├── posting/                  # 4-qavat: PostDocument orkestratsiyasi
│   └── README.md
└── cmd/
    └── irmoqdemo/             # demo CLI + go:embed schema/ namunasi
        └── schema/
            ├── catalogs/*.yaml
            ├── registers/*.yaml
            └── documents/*.yaml
```

### 1.2. Таклиф этилаётган қўшимчалар (сизнинг тасдиғингиз керак)

Асосий ғоя: **"ядро" (Go код) ва "фойдаланувчи схемаси" (YAML+Tengo)
ҳеч қачон бир хил репозиторийда, бир хил даражада аралашмаслиги керак.**
Бухгалтер AI ёрдамида фақат иккинчисини ёзади, биринчисига ҳеч қачон
тегмайди.

```
irmoqdev/                          # ЯДРО репозиторийи (GitHub'да очиq, siz saqlaysiz)
├── (yuqoridagi mavjud tuzilma o'zgarishsiz)
├── documentlifecycle/             # YANGI, 5-band (§2.1 pastda)
├── accountingposting/             # YANGI, 6-band (§2.2) — yoki posting/ ичида kengaytma
├── storage/sqlite/                # YANGI, 7-band (§2.3)
├── api/                           # ✅ QURILDI (2026-09-09, 9-band, §2.5)
└── cmd/
    ├── irmoqdemo/
    └── irmoq-build/               # YANGI: "schema papkasi -> .exe" CLI (§2.4)

<user-schema-repo>/                # FOYDALANUVCHI repozitoriyi (ALOHIDA, GitHub'da yoki lokal)
├── AGENTS.md                      # YANGI, TOR qo'llanma — faqat YAML/Tengo yozish qoidalari
├── catalogs/*.yaml
├── registers/*.yaml
├── documents/*.yaml
│   └── *.tengo                    # (yoki documents/*.yaml ichida script_inline)
└── irmoq.config.yaml              # YANGI: qaysi backend (sqlite/postgres), .exe nomi, ikon va h.k.
```

**Муҳим принцип:** фойдаланувчи схемаси репозиторийи ЯДРОга Go `import`
орқали эмас, балки `irmoq-build` CLI орқали "истеъмол қилинади" — худди
ҳозирги `cmd/irmoqdemo -schema <папка>` флаги каби, фақат тайёр,
бухгалтерга мўлжалланган восита сифатида (пастга §2.4'га қаранг).

---

## 2. Босқичма-босқич amalga oshirish rejasi

Ҳар бир босқич учун: мақсад, аниқ муҳандислик қадамлари, тайёрлик мезони
(acceptance criteria) — лойиҳанинг ўзи қабул қилган "verify-before-commit"
интизомига мос (`go build/vet/gofmt/test -race`, ҳар босқичда).

### 2.1. Босқич A — Ҳужжат ҳаёт цикли (Document Lifecycle) ✅ ҚУРИЛДИ (2026-09-05, `document/`)

**Нега биринчи:** `posting.Post()` ҳозир "ҳужжат аллақачон базада мавжуд"
деб фараз қилади (`Input.DocumentID` — тайёр ID). Лекин ҳужжатни ЯРАТИШ,
таҳрирлаш, "ўтказилган/ўтказилмаган" (`posted`/`is_deleted`) ҳолатини
бошқариш — ҳали умуман йўқ. Бу — ядронинг ЭНГ КАТТА қолган тешиги ва
ундан кейинги ҳамма нарса (API, .exe, UI) шунга таянади.

Қадамлар:
1. `document` пакети (ёки `posting` ичида): `CreateDocument(ctx, reg, store, doc *metadata.DocumentDef, header, sections) (id string, err error)` — Header/TabularSections'ни валидация қилиб, `storage.Engine.Insert`/`BulkInsert` орқали ёзади (ID — UUIDv7, `google/uuid` — аллақачон `posting`да бор).
2. `UpdateDocument` — фақат `posted == false` бўлганда таҳрирлашга рухсат (1С'даги "ўтказилган ҳужжат таҳрирланмайди" қоидаси — бу business rule, лекин STRUCTURAL invariant сифатида ядрода яшайди, чунки `colPosted` ustuni allaqachon DDL'da bor).
3. `posting.Post()`га интеграция: муваффақиятли Commit'дан кейин `Document.posted = true` деб `Engine.Update` чақирилиши керак (ҳозир `posting` фақат Movement'ларни ёзади, ҳужжатнинг ўзини "ўтказилган" деб белгиламайди — бу ЕТИШМАЙДИГАН боғлаш!).
4. `UnpostDocument` (Провести отменить) — `posted = false` + ушбу `recorder_id`га тегишли барча Movement қаторларини ҲАҚИҚИЙ ЎЧИРИШ (§3.1'да батафсил: бу — аввалги "фақат сторно" қарорини АТАЙЛАБ, сиз билан тасдиқлаб қайта очилган қарор).
5. `Document.States` (State Machine, §10.1 allaqachon metadata darajasida bor) билан боғлаш — ҳолат ўтишлари Tengo скриптида текширилади.

Тайёрлик мезони: `CreateDocument → PostDocument → UnpostDocument → таҳрирлаш → қайта PostDocument` тўлиқ цикли реал PostgreSQL'га қарши интеграция тести билан тасдиқланган. **✅ БАЖАРИЛДИ** — `document/document_test.go`, `TestIntegration_FullLifecycle` (қаранг: `document/README.md`, `CLAUDE.md` "Bosqich A").

### 2.2. Босқич B — AccountingRegister (проводка, икки томонлама ёзув) ✅ ҚУРИЛДИ (2026-09-06)

`businesslogic`/`posting`нинг ўзи буни аввал "ATAYLAB QURILMAGAN" деб аниқ
белгилаган эди (`Document.PostRegisters` фақат оддий `RegisterDef`га
боғланарди). Энди тўлиқ амалга оширилди:

1. **`businesslogic/adapter.go`** — `entries.<Ledger>.add({debit, credit,
   amount, subconto_dt, subconto_ct, ...})`, `movementsNamespace`га ўхшаш,
   лекин `AccountingRegisterDef`га боғланадиган алоҳида namespace
   (`entriesNamespace`/`ledgerHandle`). Янги `businesslogic.Entry` struct
   (`ledger.go`) — debit/credit ҳисобни (лист, актив, мавжуд) ва subconto
   хариталарини ҳисобнинг `RequiredSubcontoDefs()`ига қатъий солиштиради.
   **Онгли дизайн қарори:** `debit == credit` ТАҚИҚЛАНМАЙДИ (масалан бир
   хисоб ичида subconto даражасида ўтказма — қонуний андоза, AGENTS.md
   rule 3'га мос — Go'да қотирилган бизнес қоида эмас).
2. **Chart of Accounts identity** — `metadata.ChartOfAccountsDef.AccountID(name)`
   (deterministic UUIDv5, базага мурожаатсиз ҳисобланади) +
   `storage/postgres/seed.go` (`SeedAllChartsOfAccounts`, идемпотент
   upsert, `cmd/irmoqdemo`га уланган) — YAML'даги барқарор `AccountDef.Name`
   ва `ledger_<Nom>` жадвалининг UUID FK устунлари орасидаги ягона
   таржима механизми (AskUserQuestion орқали тасдиқланган қарор).
3. **`Document.PostLedgers`/`PostLedgerDefs()`** (`metadata/`) —
   `PostRegisters`нинг ledger тенгдоши, алоҳида майдон (Register ва
   AccountingRegister номлари ФАҚАТ ўз турида глобал ноyob, шунинг учун
   бирлаштирилмайди).
4. **`posting.Post()`** — `res.Entries`ни `validatePostLedgers` орқали
   текширади, регистр ВА ledger қулф калитларини БИТТА `tx.Lock()`
   чақируvida бирлаштиради (`lockKeysForLedgers`, `ledger:` префикси —
   Register/AccountingRegister номи тўқнашуви хавфидан ҳимоя), сўнг
   `buildLedgerRecords` орқали `ledger_<Nom>`га BulkInsert қилади.
5. **`document.Unpost`** — `storage.Tx.HasLaterLedgerEntry`/
   `LaterLedgerEntryCheck` (AskUserQuestion орқали тасдиқланган: "тўлиқ
   HasLaterMovement кенгаймаси ҳозир қурилсин") орқали ledger томонида ҳам
   ХУДДИ ШУ хавфсизлик шартини (§3.1) қўллайди — ledger жадвали
   АСИММЕТРИК (битта қатор debit ВА credit ҳисобга, ҳар бирининг ўз
   subconto'си билан тегишли) бўлгани учун алоҳида, тор `HasLaterMovement`
   тенгдоши сифатида қурилди.

Тайёрлик мезони: `posting/post_ledger_integration_test.go`
(`TestIntegration_PostDocument_WritesLedgerEntries`,
`_LedgerNotInPostLedgers_Rejected`) ва `document/document_test.go`
(`TestIntegration_FullLifecycle_WithLedger`,
`TestIntegration_Unpost_BlockedByLaterLedgerDocument`) — тўлиқ Create →
Post (ledger ёзуви) → Unpost (ledger ўчирилиши, хавфсизлик шарти билан) →
қайта Post цикли, ҳақиқий PostgreSQL'га қарши. Батафсил: `CLAUDE.md`
"Bosqich B", `businesslogic/README.md`, `posting/README.md`,
`storage/README.md`, `document/README.md`.

**Ҳали очиқ (кейинги иш):** ledger-балансга асосланган prefetch/micro-check
(ҳозирча фақат Deterministic Lock Ordering бор, регистрлардаги каби
Smart Retry йўқ — ROADMAP.md'да ҳам, кодда ҳам аниқ белгиланган гап).

### 2.3. Босқич C — SQLite backend (`storage/sqlite/`) — .exe учун ШАРТ — ✅ ҚУРИЛДИ (DDL 2026-09-06, Engine/Tx 2026-09-14)

**2026-09-14 янгиланиш:** Engine/Tx runtime фойдаланувчининг ўз машинасида
(тармоқ очиқ) ёзилди. Қуйидаги 2026-09-06 матни тарих сифатида сақланган.
Тайёрлик мезони ("Postgres'нинг мавжуд интеграция сценарийлари SQLite учун
ҳам ўтади") бажарилди — `storage/sqlite/sqlite_test.go`,
`api/sqlite_integration_test.go`. Батафсил: `storage/sqlite/README.md`,
CLAUDE.md "Bosqich C — Engine/Tx".

**Амалда нима бўлди:** `storage/sqlite/ddl.go` (DDL генерацияси — SQL
дialект таржимаси, тип хариталаш, жадвал/индекс генерацияси) тўлиқ
ёзилди ва тест қилинди (`ddl_test.go`, `storage/postgres/testdata/
schema`нинг ЎЗИни ишлатиб — икки backend BИР ХИЛ жадвал номларини
беришини текширади). Бу файл `metadata` ва Go стандарт кутубхонасидан
бошқа ҳеч нарсага боғлиқ эмас — ҳеч қандай SQLite драйверига эҳтиёж йўқ.

**Нима учун Engine/Tx (ҳақиқий DB уланиши) ҳали йўқ:** ишлаш жараёнида
АНИҚЛАНДИ (тахмин эмас, синаб тасдиқланди) — жорий иш муҳити (cloud
sandbox) `modernc.org/sqlite` (pure Go, CGo йўқ — танланган кутубхона)
модулини ҳеч қандай йўл билан юклай олмайди: тўғридан-тўғри сўров
("Host not in allowlist"), `proxy.golang.org` орқали (худди шундай),
GitHub орқали (`add_repo` рухсати талаб қилинади, бу сессияда йўқ), ва
ҳатто фойдаланувчи компьютеридаги `device_bash` орқали ("blocked-by-
allowlist") — барчаси синалди. `AskUserQuestion` орқали келишилган
қарор: компиляция/тест қилиб бўлмайдиган (соxta "тайёр" таассурот
қолдирадиган) катта ҳажмли кодни ёзмаслик — ФАҚАТ кутубхонасиз
текшириладиган қисм (DDL) ҳозир, Engine/Tx эса тармоқ орқали кутубхонага
кириш имкони бўлган сессиягача қолдирилди. Батафсил: `storage/sqlite/
README.md`, CLAUDE.md "Bosqich C".

**Қолган қадамлар** (тармоққа кириш имкони борида):

**Нега муҳим:** `.exe` — якка фойдаланувчи (бухгалтернинг ўз компьютери)
учун. PostgreSQL алоҳида сервер талаб қилади — "иккита клик билан ишга
тушадиган дастур" тушунчасига зид. `modernc.org/sqlite` (Cgo-сиз, соф Go
— аллақачон сизнинг эски қарорингизда "Фаза 2" сифатида қайд этилган)
буни ҳал қилади: битта файл, сервер керак эмас.

Қадамлар:
1. `storage.Engine`/`storage.Tx` контрактини **ўзгартирмасдан**, `storage/sqlite` пакетида худди `storage/postgres`га ўхшаш реализация: DDL генерацияси (SQLite синтаксисига мос — масалан `NUMERIC` ўрнига SQLite'да decimal матн сифатида `TEXT` устунида сақланади, худди PostgreSQL'даги каби мантиқ), `BulkInsert` (SQLite'да COPY йўқ — кўп қаторли `INSERT` ёки transaction-batched insert).
2. **Deterministic Lock Ordering SQLite'да қандай:** SQLite'да ҳақиқий параллел ёзувчилар йўқ (WAL режимида ҳам, ёзиш — серияли). Демак `Tx.Lock()`нинг SQLite реализацияси кўпроқ NO-OP (yoki оддий in-process mutex) бўлиши мумкин — PostgreSQL'даги advisory lock'дан буткул фарқли, лекин бу **ХАТО ЭМАС** — SQLite'нинг ўзи writer'ларни серияли қилади.
3. `Balance.Resources` барибир `string` (decimal матн) — бу қоида backend'дан мустақил, ўзгармайди.

Тайёрлик мезони: `storage/postgres`нинг МАВЖУД интеграция тест сценарийлари (Append-Only, optimistic concurrency, BatchGetBalances, AsOf) SQLite учун ҲАМ такрорланиб, иккаласи ҳам ўтади (бир хил `storage.Engine` контракти — "тест сценарийси бир хил, backend'и бошқа" андозаси).

### 2.4. Босқич D — `irmoq-build`: схема → `.exe` — ✅ ҚУРИЛДИ (2026-09-14)

**2026-09-14 янгиланиш:** `cmd/irmoq-build` + `standalone` пакети.
Режадан фарқлар: `--backend` флаги йўқ (фақат SQLite — босқичнинг мақсади
серверсиз дастур); генерация қилинадиган `main.go` атайлаб 5 қаторли —
бутун мантиқ тестланадиган `standalone` пакетида; қўшимча ҳимоя — эски
`.db` файли бошқа схема версияси билан яратилган бўлса, дастур аниқ хато
билан ишга тушмайди (миграция ҳали йўқ). Батафсил: `standalone/README.md`,
CLAUDE.md "Bosqich D". Қуйидаги матн — дастлабки режа (тарих).

`cmd/irmoqdemo` аллақачон исботлаган андозани (go:embed schema/ +
`GOOS=windows go build`) бухгалтерга мўлжалланган, оддий воситага
айлантириш:

1. `cmd/irmoq-build/` — кичик CLI: `irmoq-build --schema ./my-schema --out MyAccounting.exe --backend sqlite`.
2. Ички механизм: вақтинчалик Go модул папкаси яратади, `main.go`ни шаблондан generatsiya qiladi (schema папкасини `go:embed` қилиб, танланган backend'ни (SQLite) улаб), `go build -o MyAccounting.exe` ишга туширади.
3. **МУҲИМ ОЧИҚ САВОЛ** (§3.2'га қаранг): бухгалтернинг ўз компьютерида Go толчейн бўлиши шарт (ҳатто бу CLI ишлатилса ҳам) — бу "оддий бухгалтер" учун ҳали ҳам тўсиқ. Шунинг учун бу — ЯГОНА эмас, БИРИНЧИ (энг оддий, серверсиз) вариант.

### 2.5. Босқич E — HTTP/JSON API — ✅ ҚУРИЛДИ (2026-09-09)

`AGENTS.md`да аввал ёзилган: "битта тоза HTTP/JSON API, сайт ва Telegram
bot — шунинг устидаги юпqa клиентлар". Дастлаб "A–D тайёр бўлмагунча
БОШЛАНМАЙДИ" деб режалаштирилган эди — лекин Bosqich C (SQLite backend)
тармоқ чекловидан кейин ФАҚАТ DDL билан тўхтаб қолгач ва Bosqich D
(`irmoq-build`) айнан шу SQLite runtime'га боғлиқ бўлгани сабабли иккаласи
ҳам АНИҚ бекор бўлди (навбат ўзгартирилмади — қарор AskUserQuestion
орқали сиз билан очиқ кўриб чиқилди), Bosqich E эса ФАҚАТ Document
Lifecycle+Posting'га (иккаласи ҳам аллақачон тайёр) таянгани учун
БОШЛАНИШИ МУМКИН эди — шундай қилиб бошланди.

**Қамров — 13 та `kind:` туридан ФАҚАТ 5 таси**: `storage/postgres/
ddl.go`нинг `GenerateDDL`си ФАҚАТ Catalog/Register/Document/
ChartOfAccounts/AccountingRegister учун DB жадвали қуради — қолган 8
тасида (InformationRegister, ChartOfCharacteristics, Processor,
ChartOfCalculations, CalculationRegister, Task, SubcontoType,
ChartOfAccountsMapping) УМУМАН сақлаш механизми йўқ, шунинг учун API ҳам
уларни қамраб ололмайди — бу ЯНГИ архитектура қарори эмас, текширилган
факт (батафсил: `api/doc.go`).

Батафсил (routing танлови — тармоқ чекловидан келиб чиққан ҳолда faqat
Go стандарт кутубхонаси, endpoint рўйхати, `period`/`prefetch`нинг нега
сўров танасида талаб қилиниши): `api/README.md`, `api/doc.go`, CLAUDE.md
"Bosqich E".

**Кенгайтма (2026-09-09, шу куннинг ўзида)**: фойдаланувчи "API'ни қандай
кенгайтираylik?" (AskUserQuestion, multiSelect) саволига УЧАЛАСИНИ ҲАМ
танлади — ledger баланс функцияси, рўйхат endpoint'ларига pagination,
қўшимча тест қамрови. Биринчиси (ledger баланс — юқорида "ҳали
қурилмагани" деб ёзилган ГАП) ШУ КУНДА ёпилди:
`storage.Engine.BatchGetLedgerBalances` (икки CTE + FULL OUTER JOIN,
Net — SQL NUMERIC айириш орқали) + `POST /api/v1/ledgers/{name}/balances`.
Батафсил: `storage/README.md` ("Qilingan (2026-09-09):
BatchGetLedgerBalances"), CLAUDE.md "Bosqich E kengaytmasi".
Иккинчиси (pagination) 2026-09-14'да ёпилди: `storage.Query.Offset` +
`?limit=N&offset=M` барча рўйхат endpoint'ларида, барқарор тўлиқ тартиб
(catalog — `id`, registr/ledger — `period, id`). Батафсил: `api/README.md`
("Pagination"), CLAUDE.md "Ro'yxat pagination".

### 2.6. Босқич F — Схема-муаллифлик қўлланмаси (бухгалтерлар учун AI қоидалари) — ✅ ҚУРИЛДИ (2026-09-06)

Батафсил намуна матни — қуйида §4 (ўша ерда ёзилган андоза БЕВОСИТА
амалга оширилди, ўзгаришсиз эмас — қуйида фарқлар).

Файл жойи: `cmd/irmoqdemo/schema/AGENTS.md` — ЯДРО репозиторийсининг
ичида, лекин демо схема папкасининг (`cmd/irmoqdemo/schema/`) ЎЗИДА,
чунки бу папканинг ўзи аллақачон "фойдаланувчи сxема репозиторийси"нинг
ишлайдиган намунаси (`catalogs/units.yaml`, `catalogs/items.yaml`,
`registers/stock.yaml`, `documents/sale.yaml`). Демак бухгалтерга
мўлжалланган `AGENTS.md` энди АБСТРАКT андоза эмас — реал, текширилган
файллар ёнида ётган, уларга ҳавола қилувчи, ишлайдиган ҳужжат.
`metadata.LoadFS`/`LoadDir` `.yaml`/`.yml` кенгайтмасидан бошқа файлларни
(демак `AGENTS.md`ни ҳам) ўтказиб юборади (`metadata/loader.go`,
"sxema fayllari topilmadi" текшируви) — шунинг учун бу файл `go:embed
schema` орқали ичига ўралса ҳам, сxема юклашга ҳеч қандай таъсир
қилмайди (тасдиқланди: `go build ./cmd/irmoqdemo && ./irmoqdemo` ҳамон
илгаригидек ишлайди).

§4'даги андозага нисбатан қўшилган/аниқлаштирилган жиҳатлар:
- `entries.<Registr>.add({debit, credit, ...})` (Bosqich B'да қурилган
  ikki tomonlama yozuv) учун алоҳида банд қўшилди — §4'даги дастлабки
  андоза фақат `movements.<Registr>.add` (оддий регистр)ни ёзган эди.
- `movements.<Registr>.add(...)`нинг ЧИН имзоси (битта `fieldsMap`
  аргументи, resурс ва dimension'лар БИР xil map ичида) аниқ кўрсатилди
  — бу ёзиш пайтида `documents/sale.yaml`нинг ЎЗИДА эски, НОТЎҒРИ
  чақирув топилди (`movements.Stock.add(-row.quantity, {item:
  row.item})` — икки позицион аргумент билан, `businesslogic/adapter.go`
  талаб қиладиган якка-`fieldsMap` имзосига зид), ШУНДАЙ ХАТО ЯНГИ
  ЁЗИЛГАН `AGENTS.md`нинг ёнида ёлғон намуна бўлиб қолмаслиги учун ТЎҒРИ
  чақирувга (`movements.Stock.add({item: row.item, quantity:
  -row.quantity})`) тузатилди — бу янги қарор эмас, аллақачон музлатилган
  `adapter.go` хатти-ҳаракатига мослаштириш (шунга кўра AskUserQuestion
  талаб қилинмади).
- Файл/майдон номлари инглизча бўлиши шарти (7-банд) ва `kind:` турини
  танлашда "мавжудига қўшиш мумкинми?" саволи (АGENTS.md rule 7'га
  мос) алоҳида банд сифатида кўшилди.

---

## 3. Очиқ архитектура танловлари — СИЗНИНГ тасдиғингиз керак

### 3.1. Ҳужжатни "ўтказишни бекор қилиш" (Unpost) — ҚАРОР ҚАЙТА КЎРИБ ЧИҚИЛДИ (2026-09-05)

**МУҲИМ, АНИҚ БЕЛГИЛАБ ЎТИШ КЕРАК БЎЛГАН ЗИДДИЯТ:** бу — аввалги
музлатилган қарор (Sync Decision Log: "registrlar qat'iy Append-Only —
hujjat bekor qilinsa DELETE/UPDATE emas, storno yoziladi"; шунингдек
`AGENTS.md` rule 8 ва ҳақиқий кодда `storage.ErrAppendOnly`) билан
тўғридан-тўғри зид эди. Мен буни AskUserQuestion орқали очиқ белгилаб,
зиддиятни аниқ айтдим — сиз буни била туриб, **ОНГЛИ РАВИШДА ЭСКИ
ҚАРОРНИ БЕКОР ҚИЛИШни** танладингиз ("Ҳа, ҳозироқ истисно билан давом
этамиз"). Демак бу ЭНДИ янги, МУЗЛАТИЛГАН қарор — эскиси RASMAN бекор
қилинган (`CLAUDE.md`да ҳам расмийлаштирилади).

**Янги қарор:** Unpost — ҳақиқий DELETE (сторно ЭМАС), лекин ХАВФСИЗЛИК
шарти билан:

> Unpost фақат шу ҳужжатнинг ҳар бир Movement'и тегишли (registr, dims)
> калити бўйича — ШУ ҲУЖЖАТДАН КЕЙИНГИ даврда (`period`) ёки кейинги
> тартибда ЯНА БИРОР ҲУЖЖАТ ўша калитга ҳаракат ёзмаган бўлсагина рухсат
> этилади. Акс ҳолда — рад этилади, аниқ хато билан ("аввал қуйидаги
> кейинги ҳужжатларни бекор қилинг: ..."). Шунда бу ҳужжат ортидан ҳеч
> ким унинг қолдиғига таянмаганлиги КАФОЛАТЛАНАДИ (тўлиқ Sequence
> Tracker/боғланиш назорати ҳали қурилмаган бўлса ҳам).

Бу — тўлиқ, умумий боғланиш назоратини (Sequence Tracker, §6.2 — ҳали
қурилмаган) ТАЛАБ ҚИЛМАЙДИГАН, лекин барибир хавфсиз оралиқ ечим: у
ФАҚАТ "шу аниқ калит бўйича кейин ёзилганми" деган тор саволга жавоб
беради (мавжуд `BatchGetBalances`/`Find`га ўхшаш содда сўров билан
текширилади) — тўлиқ граф эмас. Sequence Tracker қурилгандан кейин бу
текширув автоматлаштирилиши ва "кейинги ҳужжатларни ҳам занжир бўйлаб
автоматик бекор қилиш" (cascade unpost) имконияти қўшилиши мумкин —
ҲОЗИРЧА бу ATAYLAB QURILMAYDI (фойдаланувчи қўлда, тартиб билан бекор
қилади).

**Амалга ошириш таъсири:** `storage.Tx`/`Engine`га **Delete** методи
umuman йўқ (фақат Insert/Update/Find/BulkInsert/BatchGetBalances/Lock).
Демак Босқич A (§2.1) доирасида `storage`қатламига ҲАМ янги имконият
(`DeleteWhere` ёки шунга ўхшаш, ФАҚАТ registr/ledger жадваллари учун,
`recorder_id` бўйича) қўшилиши шарт — бу ўзи алоҳида, кичик,
`AGENTS.md` rule 8'ни ЯНГИЛАШни талаб қиладиган қадам.

### 3.2. `.exe` компиляция усули — локал Go толчейн vs хостинг қилинган билд — ҲАЛ ҚИЛИНДИ (2026-09-05)

**Қарор:** "Иккаласи ҳам, кейинроқ ҳал қилинади" — яъни А (локал CLI)
вариант БИРИНЧИ навбатда қурилади (Босқич D, §2.4, оддийроқ, серверсиз,
қўшимча инфратузилма талаб қилмайди), B (хостинг қилинган билд хизмати)
эса очиқ, келажакка қолдирилган имконият сифатида МУЗЛАТИЛМАЙДИ ва
МУЗЛАТИЛГАН ХОЛДА РАД ҲАМ ЭТИЛМАЙДИ — у алоҳида, кейинги "IRMOQ Cloud"
каби маҳсулот қарори бўлиши мумкин, лекин ҳозир ядро репозиторийсининг
режасига таъсир қилмайди (А вариант B'ни архитектуравий жиҳатдан
тўсмайди — иккаласи ҳам бир хил `irmoq-build` ички механизмидан
фойдаланиши мумкин, фарқи фақат "ким компиляция қиладиган компьютерни
ишга туширади" деган жойда).

Босқич D (§2.4) битта муҳим чекловга эга: бухгалтернинг ЎЗ компьютерида
Go толчейн ўрнатилган бўлиши керак (`go build` ишлаши учун). Иккита йўл
(референс учун қуйида сақланган — А ҳозир танланди, B кейинга қолдирилди):

- **A) Локал CLI (`irmoq-build`)** — бухгалтер (ёки унинг IT-ёрдамчиси)
  бир марта Go'ни ўрнатади (ёки биз тайёр, Go'ни ичига ўраб олган
  bootstrap-installer берамиз), кейин ҳар доим ўзи локал компиляция
  қилади. **Афзаллиги:** тўлиқ очиқ-манба, серверсиз, сиз ҳеч қандай
  инфратузилма сақлашингиз керак эмас. **Камчилиги:** биринчи ўрнатиш
  қадами техник жиҳатдан бироз мураккаброқ.
- **B) Хостинг қилинган билд хизмати** — бухгалтер схема файлларини веб
  (ёки CLI орқали) юклайди, сиз бошқарадиган сервер (масалан GitHub
  Actions ёки ўзингизнинг серверингиз) компиляция қилиб, тайёр `.exe`ни
  қайтаради. **Афзаллиги:** бухгалтер учун чинакам "бир тугма" тажриба,
  ҳеч қандай локал ўрнатиш керак эмас. **Камчилиги:** алоҳида
  инфратузилма/хостинг харажати ва созлаш ишини талаб қилади — бу
  соф-очиқ-манба лойиҳа доирасидан ЧИҚИБ, "IRMOQ Cloud" каби алоҳида
  маҳсулот/хизмат йўналишига айланиши мумкин.

Бу — соф муҳандислик эмас, МАҲСУЛОТ стратегияси қарори эди (очиқ-манба
дастур сифатидами, ёки унга қўшимча хизмат ҳам режалаштириласизми) —
AskUserQuestion орқали сўралди, юқоридаги қарор шу сўровнинг натижаси.

---

## 4. AI қоидалари — бухгалтерлар учун АЛОҲИДА қўлланма (§2.6 тафсилоти)

`AGENTS.md` ҳозир **Go ядросини ўзгартирадиган контрибьютор** учун
ёзилган (rule 3: "agar siz Go `switch` qo'shayotgan bo'lsangiz, to'xtang
— bu YAML/Tengo'ga tegishli"). Бухгалтер AI ёрдамида ФАҚАТ YAML+Tengo
ёзади, у ҳеч қачон Go кодини очмайди — демак унга керакли қоидалар
буткул бошқача, ТОРРОҚ бўлиши керак. Таклиф этилаётган
`<user-schema-repo>/AGENTS.md` мазмуни (намуна):

```markdown
# AGENTS.md — Sizning IRMOQ sxemangiz

Bu papka — sizning bухгалтерия mantig'ingiz: qanday spravochniklar
(catalogs/), qanday hisob-kitob registrlarniz (registers/), qanday
hujjatlaringiz (documents/) bor. Siz IRMOQ dvigatelining Go kodini HECH
QACHON o'zgartirmaysiz — faqat shu papkadagi .yaml va .tengo fayllarni.

## Qat'iy qoidalar
1. Pul/miqdor — HAR DOIM matn ("123.45"), hech qachon oddiy son emas
   (0.1+0.2 kabi xatolarning oldini olish uchun).
2. Tengo skriptida arifmetika — decimal("...") bilan o'rab, keyin
   +,-,*,/ operatorlari (decimal HAR DOIM chapda: `narx * 2`, "2 * narx"
   ISHLAMAYDI).
3. Registrga yozish — `movements.<RegistrNomi>.add({...})`.
4. Biznes qoidani rad etish (masalan "qoldiq yetarli emas") —
   `reject("xabar matni")` bilan, oddiy `error(...)` bilan EMAS (u
   ijroni to'xtatmaydi).
5. Yangi maydon/registr/hujjat qo'shishdan oldin — mavjud
   catalogs/registers/documents papkalaridagi o'xshash faylni namuna
   sifatida o'qing va bir xil uslubda yozing.
6. Har o'zgarishdan keyin `irmoq-build --schema . --check` bilan
   tekshiring (sxema xato bo'lsa, .exe yasalmasdan oldin aniq xato
   xabari chiqadi).
```

Бу файл **фойдаланувчи схема репозиторийсида** яшайди, ядро репозиторийи
(`irmoqdev`)да эмас — чунки у бутунлай бошқа аудитория (бухгалтер, Go
дастурчи эмас) учун.

---

## 5. Хулоса — таклиф этилаётган навбат

1. **Ҳужжат ҳаёт цикли** (§2.1) — ЭНГ БИРИНЧИ, чунки ҳамма нарса шунга таянади.
2. **Unpost — ҳақиқий DELETE, хавфсизлик шарти билан** (§3.1, ҚАРОР
   ҚАБУЛ ҚИЛИНДИ) — 1-банд билан бирга, шу доирада амалга оширилади.
3. **AccountingRegister проводкаси** (§2.2) — ✅ ҚУРИЛДИ (2026-09-06).
4. **SQLite backend** (§2.3) — ✅ ҚУРИЛДИ (2026-09-14) — .exe'га тайёргарлик.
5. **`irmoq-build` CLI, локал вариант биринчи** (§2.4) — ✅ ҚУРИЛДИ
   (2026-09-14): SQLite Engine/Tx тўсиғи олиб ташлангач, шу куннинг ўзида
   (`cmd/irmoq-build`, `standalone`).
6. **Схема-муаллифлик AGENTS.md намунаси** (§4) — ✅ ҚУРИЛДИ (2026-09-06,
   §2.6'га қаранг): `cmd/irmoqdemo/schema/AGENTS.md`.
7. **HTTP/API** (§2.5) — ✅ ҚУРИЛДИ (2026-09-09, ФАҚАТ PostgreSQL — 5 бўлим
   тайёр бўлгач бошланди: Document Lifecycle, Unpost, AccountingRegister,
   Схема-муаллифлик; SQLite/`irmoq-build` эса бекор бўлмади, шунчаки
   ФОЙДАЛАНИЛМАДИ, чунки API'нинг ўзи уларга боғлиқ эмас).
8. **API кенгайтмаси** (§2.5'га қаранг, 2026-09-09) — фойдаланувчи
   учаласини ҳам танлади: ledger баланс функцияси (✅ ҚУРИЛДИ, шу куннинг
   ўзида), рўйхат endpoint'ларига pagination (✅ ҚУРИЛДИ, 2026-09-14 —
   offset асосида, `?limit=N&offset=M`, барқарор тартиб билан; cursor эмас —
   сабаби `api/doc.go`, CLAUDE.md "Ro'yxat pagination"), қўшимча тест
   қамрови (✅ ҚУРИЛДИ, 2026-09-14 — `api` қамрови 66.1% → 80.8%, CLAUDE.md
   "Qo'shimcha test qamrovi (API)").
