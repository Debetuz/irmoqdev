# AGENTS.md — IRMOQ

> **Asked to BUILD A PROGRAM (accounting, trade, cash, warehouse...) on IRMOQ, not to change the platform?**
> Stop here and follow [`docs/BUILD_APP.md`](docs/BUILD_APP.md) only. No Go, no C/C++ compiler, no `go build`:
> `new-app.cmd <Name>` creates and builds the program (~50 MB .exe), `build-app.cmd <Name>` rebuilds it.

This is the canonical, tool-agnostic instruction file for any AI coding
agent working in this repository (Cursor, Google Antigravity/Gemini CLI,
Codex, GitHub Copilot's coding agent, Devin, Windsurf, Aider, Claude Code,
or any other). If your tool reads a different file (e.g. `CLAUDE.md`,
`.cursorrules`, `GEMINI.md`), that file should point back here — this is
where the rules live first. `docs/qarorlar_tarixi.md` (until 2026-12-22 part
of `CLAUDE.md`) carries the full, dated history of every architecture
decision and *why* it was made: it is long, so find the section you need
(`grep -n '^## ' docs/qarorlar_tarixi.md`) and read only that before a
non-trivial change. "CLAUDE.md, <section>" in code comments means that file.
This file is the short version: what you need to know before you touch code.

## What this project is

IRMOQ is a Go + Tengo + PostgreSQL/SQLite platform that reimplements
1C:Enterprise's business logic (Metadata, Totals, Sequence numbering,
Document Posting, dependency trees) as an open, AI-agent-friendly
framework. Main Go packages: `metadata`, `storage/postgres`,
`storage/sqlite` (serverless single-file backend), `businesslogic`,
`posting`, `document`, `api` (HTTP/JSON API; which `kind:` has which
endpoint is the table in `api/README.md`, checked by a test) and
`standalone` (the embedded-schema single-file app), plus a built-in
web UI (`api/ui/`, served at `/`, built at runtime from `GET /api/v1/metadata`
- no build step, no JS framework, no npm; keep it that way).
`cmd/irmoqdemo/` is a small CLI proving the metadata+storage libraries
work end to end and cross-compiles cleanly to Windows. `cmd/irmoqapi/` runs
the HTTP API against PostgreSQL or a single SQLite file.

A deliberate goal of this project is that a non-programmer domain expert
(an accountant, a financial controller) should be able to describe their
own business rules to an AI coding agent and have it generate a correct,
buildable extension of this repository — new YAML schema files and new
Tengo scripts, following the conventions below. That is the reason for
several of the rules in this file: they exist to make the repository
*mechanically predictable* for an agent, not just for a human.

## Build, test, verify

```
go build ./...
go vet ./...
gofmt -l .              # must print nothing; Go files are LF on Windows too (.gitattributes)
go test -race -timeout 25m ./...
```

Run all four after every change, before considering it done. To verify a
Windows build still works (this must never break — see "Pure Go" below):

```
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...
```

**One command does all of this (2026-12-31):** `bash scripts/check.sh quick`
while working (build, vet, gofmt, dash check, every package except `api`, plus
the `api` and browser tests in the test files you changed) and
`bash scripts/check.sh full` before a commit: `api` in three parts, browser tests
in two and the other packages run in parallel, against a temporary PostgreSQL
that the script starts and stops itself (`IRMOQ_PG_BIN` if it is not found).
It prints failures and one summary line per part. A failed `api` or browser test
is run again alone (tests of the other packages are not); exit code 3 means it
passed then - report it, do not call the run green.
Exit code 4 means PostgreSQL was not found and its tests were skipped: that run
is not enough for a commit or a release.
Two full runs never overlap in the worktrees of one clone: the second one waits.
It does not use `-race`; CI does. Git hooks (`.githooks`: gofmt of the staged Go
files, vet of their packages as staged, missing `go:embed` files, new long
dashes, AI attribution in the message) are enabled once per clone with
`bash scripts/check.sh hooks`.

Browser scenarios (2026-12-22, `internal/uitest`): six main flows of the
built-in UI in a real headless Chrome, driven over the DevTools protocol with
the standard library only (no Node, no chromedp). Skipped unless
`IRMOQ_UITEST=1`; CI runs them. After a UI change run
`IRMOQ_UITEST=1 go test ./internal/uitest` (`CHROME=<path>` if it is not found);
any unexpected browser console error fails the test. Find elements by
`data-cmd`, field name or translation key, not by visible text. CI runs on
Linux, where text is about 15% wider (no Segoe UI): after a layout change also
run with `IRMOQ_UITEST_FONT=wide`, which uses the same font on Windows.

PostgreSQL integration tests in `storage/postgres`, `document`, `posting`,
and `api` auto-skip unless `IRMOQ_TEST_DATABASE_URL` is set — you don't
need a live database to work on most of this repo. When it IS set, run
`go test` with `-p 1` (e.g. `go test -race -timeout 25m -p 1 ./...`): several packages'
integration tests share ONE test database and each resets it with `DROP
SCHEMA public CASCADE` at the start of every test — Go's default
cross-package test parallelism can let two packages' resets race and wipe
each other's tables mid-test, which is a test-harness artifact, not a
product bug (confirmed 2026-09-09).

`storage/sqlite` tests and the `TestSQLite_*` end-to-end tests in `api`
need no database server and always run. On Windows without a C compiler
`go test -race` is unavailable (the race detector needs cgo) — run the
suite without `-race` there and say so in your report.

`-timeout 25m` is not optional with `-race`: Go kills a package after 10
minutes by default and `api` alone needs more than that. CI
(`tools/citest.sh`) runs five parallel jobs, each with its own PostgreSQL: `api`
in three parts (every third line of the sorted test list, so a new test lands in
one of them by itself), the other packages, and the browser tests with the build
and vet steps. Failed tests are printed as annotations on the run page.

## Rules that must never be broken

1. **No float64 for money or quantities, anywhere.** All monetary/decimal
   values are `github.com/shopspring/decimal`, passed across the Tengo
   boundary as text or through the `businesslogic.Decimal` bridge type.
   Never introduce a `float64` field or parameter for an amount.
2. **Pure Go, no CGo — for the core and every default build.**
   `CGO_ENABLED=0 GOOS=windows go build ./...` (no build tags) must ALWAYS
   keep working and must NEVER require CGo. This is why the scripting engine
   is Tengo (a pure-Go VM) and not something requiring a CGo bridge, and it
   is why `metadata`/`storage`/`businesslogic`/`posting`/`api` — the core —
   never import a CGo-requiring package.
   **Scoped exception (2026-09-27, OneBase's `onebase-gui.exe` pattern):**
   `internal/webview2/window_webview.go`, gated by `//go:build webview`,
   wraps `github.com/webview/webview_go` (Windows WebView2) to give
   `cmd/irmoq-launcher` an optional native window instead of a browser tab.
   This file is invisible to the default build tag set — plain `go build`,
   `go vet`, and the Windows cross-compile check never see it, so rule 2's
   guarantee for the DEFAULT build is untouched. It only compiles under an
   explicit second build: `CGO_ENABLED=1 CC=<gcc path> go build -tags
   webview -ldflags="-H windowsgui" ./cmd/irmoq-launcher` — which needs a
   C compiler (MinGW-w64) present. `launcher/window_default.go` (no tag)
   is the fallback used by every other build; `NativeWindowSupported()`
   lets `cmd/irmoq-launcher` pick the right one at compile time without an
   `if webview-build` conditional anywhere else. Do not add a second CGo
   dependency without the same isolation (own build-tagged file, default
   build unaffected, verified with a real GCC build before claiming it
   works — "compiles as text" is not "runs").
3. **Country- or business-specific rules are never hardcoded in Go.**
   Chart of accounts, subconto types, calculation types, currencies —
   all of it is declared by the user in YAML (structure) and optionally
   Tengo (logic). `metadata` only knows *what* to store; `storage` only
   knows *how*. If you find yourself adding a Go `switch` on a country or
   industry name, stop — that belongs in a YAML/Tengo schema file instead.
   The same goes for business checks such as "not enough stock": the
   document script reads `balances.<Register>.get(dims)`, looks at
   `operative` (document date is today, as in 1C) and calls `reject(msg)`;
   Go only locks the keys it read and re-checks them before commit.
   For FIFO-style reads of *all* rows under a partial key (e.g. every
   batch of an item in a warehouse) use `balances.<Register>.list(filter)`;
   the register must declare `lock_by: [dims...]` and the filter must cover
   those dims, so every writer of that register takes the same lock
   (see `configs/savdo/documents/sale.yaml`). Scripts also get
   `document_id` and `period` (RFC3339) globals. Shared script code goes in
   `modules/<name>.tengo` of the schema folder and is loaded with
   `m := import("name")`; modules do not see script globals, pass values in.
4. **Script syntax is Tengo, English-only.** No custom DSL, no
   multi-language keyword aliasing. This was a deliberate, discussed
   decision (see `docs/qarorlar_tarixi.md`, "businesslogic paketi") — don't reopen it
   without the project owner's explicit sign-off.
5. **Code comments and error messages are written in Uzbek (Latin
   script)** throughout the existing codebase, even though script/Go
   keywords and identifiers are English. Match this convention in any
   file you touch — don't switch existing Uzbek comments to English, and
   don't write new comments in English in files that are otherwise Uzbek.
   (This file, `AGENTS.md`, is the one intentional exception, since it
   must be readable by tooling and contributors globally.)
   No personal names in code, comments, docs or commit messages: write
   "project owner" ("loyiha egasi"), and mark a decision with
   "loyiha qarori" and its date.
6. **Every `kind:` (metadata object type) follows the same four-stage
   pipeline**: raw struct → `parseXxx()` (validation, errors collected,
   never a single early panic) → `link()` (resolve references to
   pointers) → `finalize()` (build O(1) lookup maps). Don't invent a
   different pattern for a new kind.
7. **Before adding a new top-level `kind:`**, check `CLAUDE.md`'s
   "Yangi `kind:` qöşişdan oldin" checklist. Most new ideas
   belong as a field/section on an *existing* kind, not a new one — this
   keeps the "pay-as-you-go" cost model intact (a schema that doesn't use
   a kind must incur zero runtime/schema cost for it).
8. **Storage tables that are append-only stay append-only** (registers,
   accounting registers — `storage/postgres/postgres.go`'s
   `isAppendOnly()`). Never add an `UPDATE` path to these tables — that
   part of the rule has no exception. Deletion is different: as of
   2026-09-05 (a deliberate, discussed reversal of the original "storno
   only" decision — see `docs/qarorlar_tarixi.md`, "Unpost va Append-Only qoidasi"),
   `storage.Tx.DeleteWhere` is allowed on these tables, but ONLY when
   every condition targets `recorder_id`/`recorder_type` equality
   (enforced by `assertDeleteAllowed` in `postgres.go`, not by caller
   discipline). This exists solely to support `UnpostDocument` (the
   `document` package) removing the rows a single document itself wrote.
   Don't widen this — no broader `DeleteWhere` usage on these tables
   without another explicit, discussed decision.
9. **Document numbers are engine-assigned.** A document type that declares
   `numbering:` gets its `number` column filled by `document.Create` inside
   the same transaction (`Tx.NextNumber` — UPSERT on the shared
   `irmoq_doc_numbers` counter). Callers never pass a number, and schemas
   without `numbering:` get no column at all (pay-as-you-go). Numbers are
   assigned at creation, as in 1C, so gaps are expected; a gapless,
   posting-time sequence would be a separate, discussed decision.
10. **Deletion is a mark, never a physical delete.** Catalog items and
   documents are "deleted" by setting `deleted=true` (1C's deletion mark,
   `document.SetDeletionMark` / `POST .../deletion-mark`); the row stays so
   references keep working. Marking a posted document first unposts it in
   the same transaction (all Unpost safety checks apply), and a marked
   document cannot be posted (`posting.ErrMarkedForDeletion`). Lists hide
   marked rows unless `include_deleted=true`. Physically purging marked
   objects (with a reference check) is not built — don't add a `DELETE`
   path for catalogs/documents without a discussed decision.
11. **Chart of accounts follows the 1C model: predefined + user-added.**
   Predefined accounts are declared in YAML (`name` is the script
   identifier, deterministic UUID); an accountant adds more accounts at
   runtime (`POST /api/v1/charts/{name}`), stored only in the database
   (`predefined=false`, no `name`). Scripts reach an account by predefined
   name, by code (`debit: "9410"`), or by ID from a document field typed
   `ref: ChartOfAccounts.<Chart>`. Account knowledge at posting time comes
   from the DATABASE (`posting.NewAccountResolver`), never from metadata
   alone, and ledger lock keys use the account ID (Post and Unpost must
   match). Sub-accounts may only be added under GROUP accounts (so a leaf a
   script posts to never silently becomes a group); predefined accounts are
   read-only at runtime (change them in YAML).
12. **Accumulation register movements carry a direction (2026-09-19,
   OneBase model, English names).** Every row has `movement_kind`
   (`receipt` | `expense`, DB `CHECK`); scripts must pass it
   (`movements.Stock.add({movement_kind: "expense", ...})`). The resource
   value is stored as entered (normally positive, negative = storno), the
   balance signs it by direction: `SUM(CASE WHEN movement_kind='receipt'
   THEN x ELSE -x END)`. Never write a negative number to mean an expense;
   reports over a register source show resources already signed. Changing
   the stored format bumps `metadata.StorageFormat`, so old databases are
   rejected with a clear "different schema version" error.
13. **Register totals are an optimization, not a second source of truth
   (2026-09-19).** `totals: {enabled: true}` on a balance register keeps a
   monthly net-turnover table (`totals_<Name>`, UTC month key) updated by
   delta in the same transaction as the movements. Balances are read by ONE
   generator (`ListBalances`/`BatchGetBalances`); totals only replace the
   "sum all movements" part with "prior months from totals + current month
   tail". Never write to `totals_*` directly; call `Engine.ConfigureTotals`
   at startup; repair with `irmoqapi -totals check|rebuild`. The same holds
   for accounting registers (`totals:` in `kind: accounting_register`, table
   `ltotals_<Name>`: account x subconto x month x debit/credit turnover,
   read by the one "entry halves" generator behind `BatchGetLedgerBalances`
   and `ListLedgerTurnover`).
14. **The query language is layered and never becomes hand-written SQL
   (2026-09-20/23, `docs/query_language.md`).** `query/` parses the text and resolves it
   against the schema into a neutral `storage.PlanQuery`; backends generate
   SQL from the plan (`storage/sqlgen` + dialects). Business logic never
   sees SQL. SELECT only reads; INSERT/UPDATE/DELETE exist since 0.24 but go
   through the object model (rule 39), there is no DDL, and registers are
   written only by posting. Three entry points share one path: `POST
   /api/v1/query` (console), `kind: report` with `query:` instead of
   `source:`, and `query.run(src, args)` inside a Tengo script (wired by
   `posting`). Decimal parameters and results are exact text/`Decimal`,
   never float. A script query runs BEFORE the transaction and takes no
   locks — use `balances.<Register>.get(...)` for stock control, not
   `query.run`.
15. **Schema migration: what is applied, what asks, what is refused
   (rewritten 2027-01-02; `storage/{postgres,sqlite}/migrate*.go`,
   `MigrateSchemaOpts`).** An existing database follows the schema in one
   transaction: when a program opens a database written by another schema
   version (`standalone`, after an automatic backup) and on Konfigurator
   "Play" (`POST /api/v1/configurator/reload`). `irmoqapi` changes nothing
   at start: it logs what is missing. Do not tell the user that a new
   database is needed before checking this list.
   - **Applied without asking:** a table for a new object of any `kind:`; a
     new column in any existing table, registers included (always
     `NULLABLE`, since existing rows have no value); a changed list of enum
     values or document states (an error if a removed value is still
     stored). In catalogs and documents also: a renamed field that carries a
     stable `id:` (separate from `name`, pattern `[A-Za-z0-9_-]+`) becomes a
     real `RENAME COLUMN` with its data, required -> optional, a changed
     decimal precision (an error if a stored value does not fit). Without
     `id:` a renamed field is a new empty column and the old one stays.
   - **Removed from the schema:** the column stays with its data and accepts
     NULL; the table of a removed catalog or document stays too.
   - **Only with explicit consent** (`{"allow_destructive": true}`,
     `standalone -allow-destructive`): dropping columns that are not in the
     schema and changing the type of a column. SQLite takes a full backup
     before the Konfigurator run; for PostgreSQL that is the administrator's
     `pg_dump`. A column of a primary key is never dropped.
   - **Refused, database unchanged** (409 in the Konfigurator,
     `ErrSchemaIncompatible` at start): without that consent, a changed type,
     precision or key of an existing register, information register,
     accounting register or chart table. At start a new register dimension
     is refused too until `app.yaml` has a data migration that fills it in
     the old movements (`migrations:`, `migrate.fill_null`).

16. **HTTP services write through a buffer, never directly (2026-12-01,
   `kind: http_service`, `/hs/<Service>/<path>`).** A handler script gets
   `request` (method, path, params, query, body, user), `respond(status,
   body)`, `query`, `constants`, `decimal`, `reject`, `log`, and the
   buffers `catalogs.X.add({...})` / `documents.X.add({header, sections})`.
   The buffers are written in ONE transaction after the script succeeds
   (documents are created unposted). JSON numbers in the request body
   reach the script as int64 (whole) or as the literal text (fractional) —
   never float64. Access: role `http_services: {Service: [run]}` (admin
   always); users with row restrictions are refused (the script can
   `query` anything). Don't add direct storage access to the script.
17. **Editions extend a base config, they don't copy it (2026-12-01, B40).**
   A paid edition (e.g. a commercial layer over `configs/savdo`, kept in a
   separate private repository and git-ignored here) is
   a schema *layer*: `irmoqapi -overlay <dir>` / `irmoq-build -overlay <dir>`
   load the base and the layer as one schema (same relative path in the
   layer replaces the base file, everything else is added). Never fork the
   base folder. To add posting logic to a base document, use
   `kind: document_extension` (`extends: Sale`, `post_ledgers: [...]`,
   `script_inline`): it runs after the base posting script in the same
   context and gets `doc_movements` (the movements already written by the
   base script, decimals as Decimal), so derived entries reuse the base
   calculation (e.g. FIFO cost) instead of recomputing it. Its `post_*`
   lists are merged into the document (unpost removes them too). In
   overlay mode the Configurator is disabled; edit layer files directly.
   An edition layer changes the name/release shown in "About" with a
   tiny `kind: app_edition` file (`edition:` synonyms, `version:`) instead of
   copying `app.yaml`; `kind: app` itself carries `vendor`, `version`,
   `copyright`, `website`, `edition`.
18. **Customer databases survive platform upgrades (2026-12-01, B51).**
   As of 2026-12-25 no customer uses the product, so databases of old Savdo
   versions need no support; revisit this with the first customer. The
   platform mechanism stays: bumping `StorageFormat` without a migration step
   breaks existing databases.
   Every new format N needs an upgrade step `formatUpgrades[N]` in
   `standalone/formatup.go` (runs once, in one transaction, after an
   automatic backup; `TestFormatUpgradesComplete` fails without it).
   Databases older than format 3 (pre-pilot test data) need no support.
19. **The schema language only grows (2026-12-01, B51c/B51d).** Customer
   configurations written for an older IRMOQ must keep loading. Never remove
   or rename a `kind`, a YAML key or a field type; deprecate instead (keep
   accepting it, log a warning, map it to the new form). Breaking changes
   only in a MAJOR release, announced in CHANGELOG. Sample databases of old
   releases were removed on 2026-12-25 (Savdo 1.x, no customer uses the
   product yet). When the first customer starts, bring them back: one sample
   per platform release plus a test that opens it with the current platform
   (previous version of the test: `git log -- standalone/compat_test.go`).
    A new YAML key also gets a line in `metadata/schema_keys.txt`
    (`rawType.key version`; `TestSchemaKeys_Complete` names the missing one).
    From it `irmoq check` warns when `min_platform` in `app.yaml` is lower than
    the keys in use need, so an older platform can say "update the platform"
    (checked before anything else, `metadata/platformneed.go`) instead of
    listing unknown keys.
20. **The AI assistant is off by default, read-only and permission-bound
   (2026-12-01, B33).** Nothing is sent to an AI provider until an admin
   enables it and enters a key (or a local model address). The chat
   (`POST /api/v1/ai/chat`, `system: [ai]`) reaches data only through the
   query language - never raw SQL, never a write path. Every source a query
   touches (FROM/JOIN, reference navigation, subqueries -
   `storage.PlanSources`) must pass the user's read permission; users with
   row rules or hidden fields get no data tools at all (the query language
   would bypass them). The API key is never returned by the API and never
   written to the schema folder. New model tools must keep all four
   properties: opt-in, read-only (or explicit user confirmation in the UI),
   per-source permission check, fail-closed for restricted users. Provider
   code lives in `internal/llm` (Anthropic via the official Go SDK,
   OpenAI-compatible via stdlib HTTP); other packages never call a provider
   directly. `irmoq mcp` (`internal/mcpserver`) is a read-only developer
   tool over stdio - it must not gain file-writing or database-writing
   tools without a separate decision.
21. **Customer changes live in a database layer, the shipped config stays
   read-only (2026-12-01, B64).** In a built program (`irmoq pack`,
   `standalone`) the Configurator writes only to the `irmoq_config_layer`
   table of the customer's database; the schema is
   `metadata.NewOverlayFS(packed base, layer)`. Editing a base file stores a
   copy in the layer together with the SHA-256 of the base file it came from
   (`base_hash`, used to detect conflicts after a vendor update); writing
   content equal to the base removes the copy. Base files can never be
   deleted through the layer (decision 2026-12-01: only add or replace); in a
   locked edition (`pack -lock`) base files are neither shown nor copied -
   only new files and `document_extension`. If the schema does not load with
   the layer, the program starts with the base, keeps the database (additive
   migration only, schema version not stamped) and shows the error to the
   admin. Never write the customer's changes into the packed base or the
   schema folder of a built program. All Configurator file access goes
   through `api/schemafiles.go` (`dirFiles` for `irmoq run -schema`,
   `layerFiles` for the layer); do not call `os.ReadFile`/`os.WriteFile` on
   schema files in handlers.
   Layer versions, export and import use one zip format (layer files +
   `.irmoq-layer.json` path -> base_hash manifest); replacing the layer
   always validates the schema first and snapshots the current layer.
   A new platform must open customer databases with customizations.
22. **Declared indexes never block startup (2026-12-01, B65/B66).**
   `indexes:` are synced on every start (`storage.IndexSyncer.SyncIndexes`,
   names `uq_*` / `dix_*`), not only when the schema version changes. If
   existing data has duplicates, the unique index is skipped and reported
   (log + admin banner `index_problems`) - a new release must still open the
   customer database. The Configurator "▶" instead rejects such a schema.
   While the layer failed to load, nothing is dropped (`keepExtra`).
   Uniqueness is a database constraint (partial index: empty strings are
   not unique-checked), never a script check. `order_by:` applies only when
   the user has not chosen a column (`?sort=`); the UI sends `order=desc`
   ("newest first") only for lists without `order_by`. Reference columns get
   no automatic index: a document that grows declares `[customer, date]` or
   `[rows.item]` itself (2027-01-02), because each index slows down writing.
23. **`before_write` runs on every user write, `post_question` only in the
   UI (2026-12-01, B67).** `before_write` (catalog, document) runs in the
   API for create, update and catalog Excel import - forms and REST alike -
   on the FINAL state (stored values + patch; sections not sent are read from
   the database). `set({...})` values go through the same `coerceFields`
   validation as user input; row-level access is re-checked after them.
   Schema scripts (processors, HTTP services, `based_on`) are trusted and do
   not trigger it. `post_question` runs only when the post request has
   `"interactive": true` (the UI sends it); REST integrations post without a
   question. 409 `confirm_required` + `question`, the UI asks and repeats
   with `"confirmed": true`. Neither hook writes to the database. Uniqueness
   belongs in `indexes:`, not in `before_write` (race between two users).
   **`before_delete` and `before_unpost` run only for the user's own action**
   (form, list, REST, query-language DELETE; 2026-12-31): setting the deletion
   mark and unposting. `document.WithBefore` passes them; `Unpost` and
   `SetDeletionMark` call them after the rights and state checks, before the
   transaction, on the row they have just read, and the write is bound to the
   version of that row. Marking a posted document runs `before_unpost`, then
   `before_delete`; if either refuses, nothing changes. System operations must
   not pass `WithBefore`: a posted document edit, sequence repost, exchange, 1C
   sync, trash purge, schema scripts. There unposting is temporary or was
   decided in another base, so a refusal would leave the document half done.
   **`on_open` belongs to the form, not to the data:** it runs once per opened
   document form, may fill only a new document and never blocks opening. A value
   that must always be present belongs in `before_write`.
24. **No anonymous access from the network (2026-12-01, B68).** `api.lanGuard`
   refuses every non-loopback request (except `/healthz`) while no users
   exist (open mode) - a base opened to the office LAN must never give
   anonymous admin rights. Tests that call `Routes().ServeHTTP` directly use
   `localReq` (httptest's default 192.0.2.1 counts as network). The Launcher
   follows the same rule while it has no password (`openHere`, O218): both ask
   `webguard.SameComputer`, which also refuses a proxy or a tunnel. Windows
   service code lives in `internal/winsvc` (x/sys/windows/svc, pure Go);
   servers must stop on context cancel (`apicmd.MainContext`,
   `standalone` `mainArgs`), not `http.ListenAndServe` forever.
25. **Images and rich text are string formats, not new types (2026-12-01,
   B69/B70).** `format: image` stores an image id (bytes in
   `irmoq_attachments`, owner `irmoq_images`; only PNG/JPEG/GIF/WebP by
   content sniffing - never SVG; `GET /api/v1/images/{id}` serves only that
   owner, and only to a user who can read a place that holds the id: object
   read right, `hidden_fields`, `row_access` - `api/image_access.go`. A new
   kind of object that can hold an image field must be added to
   `imageSites`; an endpoint that returns an image id not stored in a record
   must call `grantImages`). `format: richtext` is sanitized on the server (`sanitizeRichText`,
   tag allow-list, no attributes except safe `a href`) AND rendered in the UI
   by rebuilding allowed DOM nodes (`richNodes`) - never assign innerHTML.
   `owner:` adds an implicit required `owner` ref (id `owner`) first in the
   attributes; a ref to the subordinate catalog gets an automatic required
   choice filter only when its field group has exactly one ref to the owner.

26. **Stage routes are checked in one place (2026-12-02, B71).** A document
   with `states:` may declare `state_route:` (transitions, optional `roles`
   per transition, `deadline_days`, `enforce: warn|strict`, default warn).
   The only way to change `state` is `document.SetStateWith`; it rejects an
   off-route move in strict mode (`ErrStateTransition`, 409
   `state_transition`) and a move whose roles the user lacks
   (`ErrStateRole`, 403; admin and open mode always pass). Do not add another
   path that writes the `state` column. Transition history is `irmoq_events`
   (`state` / `state_off`, detail "from → to"); no new tables or columns.

27. **Live events are advisory and post-commit (2026-12-02, B72).**
   `GET /api/v1/events` (SSE, in-process `liveHub`) sends `change` and
   `notify`. Publish only after the write succeeded (`logged`, `livePub`,
   processor/HTTP-service/import paths, `publishNotifications` after
   Commit). Every `change` is filtered by read permission and loses its id
   for row-restricted users. Script `notify(to, msg)` only buffers; a
   rejected or rolled-back action sends nothing. Nothing is stored; the UI
   refetches lists on reconnect. New write endpoints must publish too.
   An open stream never outlives its rights (2026-12-27): `liveHub.check`
   closes it when the account, session, token or role changed. Code that
   changes any of these calls `recheckLive` after saving.

28. **Document date is a system column (2026-12-06, storage format 4).**
   Every document table has `date` (`metadata.DocumentDateColumn`, wall
   clock like `period`); a header field named `date` is a schema error.
   `document.Create` fills it (now if absent), posting sets it to the
   posting period, lists/journals order and filter by it, Post without
   `period` uses it. A document dated today and posted from the UI
   (`interactive`) gets the moment of posting (`Server.operativeMoment`,
   2026-12-26); REST, exchange, back-dated and period-closing documents keep
   their time. Old databases get it from `EnsureDocumentDates`
   (both backends; standalone format step 4, `irmoq run` at startup):
   posted documents take their earliest movement period, others the
   wall clock of `created_at`. New insert paths into document tables must
   go through `document.Create` or pass `date`.
29. **1C is read-only and catalog sync is declared, not coded (2026-12-07).**
   A catalog's `onec:` block (`metadata/onec_sync.go`) maps 1C OData
   properties to attributes; `POST /catalogs/{name}/onec-sync` reads 1C,
   matches by the `key` field (1C `Ref_Key`, unique index required), then
   by `match`, syncs referenced catalogs first and writes everything in ONE
   transaction (`api/onec_sync.go`). Nothing is ever written to 1C. Invalid
   values skip the element (or blank an optional field) with a reason in
   the report; they never abort the run. OData query strings must encode
   spaces as `%20`: 1C does not read `+` as a space and silently returns
   wrong `$filter` results (`internal/onec`, caught on a live base).

30. **Filling a document from 1C never writes during the fill (2026-12-07).**
   A document's `based_on: [{onec: <source>, object: Document_X, ...}]`
   (`metadata/onec_basedon.go`) runs the fill script with `source` = the 1C
   document (numbers Decimal) and `onec_ref(catalog, guid)`. The draft is not
   saved. Catalog items `onec_ref` cannot find follow `missing`: `auto`/`ask`
   give them a pre-assigned id in the draft and they are created from 1C data
   only when the document is saved, in the SAME transaction
   (`POST /documents/{name}` with `onec_create`, `api/onec_fill.go`); `sync`
   runs the catalog sync first. The 1C GUID goes to the optional `key` field
   (duplicate warning), the 1C date to `date`.
   Bulk sync (`POST /documents/{name}/onec-sync`, `api/onec_docsync.go`, only
   sources with `key`) reuses the same script: documents whose GUID is already
   in `key` are skipped, missing items are always created as with `auto`, each
   document (with its new items) is its own transaction, `defaults` fill only
   empty header fields (user value before `default_constant:`), `dry_run`
   writes nothing. Do not add a second fill path for bulk import.
31. **A processor may create documents, but movements come only from posting
   (2026-12-07).** In a processor script `documents.<Name>.add({header,
   sections, post})` buffers a document and returns its id (UUIDv7, assigned at
   `add`); `catalogs.<Name>.add` also returns the new id, so a document can
   reference an item created in the same run. After the script, items, updates
   and documents are written in ONE transaction (`api/processors.go`, items
   first); any failure writes nothing. `post: true` documents are then posted
   one by one by the normal posting path (locks, Smart Retry, stock control) -
   a rejected one stays a draft and the response lists it with the `reject()`
   message (`not_posted`, `items[].post_error`). Never write register
   movements or ledger entries from a processor directly. HTTP services share
   the same `documents.<Name>.add` but have no `post` (their response and
   idempotency key are committed in one transaction).
32. **Object versions are captured in the storage transaction, not in
   handlers (2026-12-07).** A catalog or document with `history: true`
   (`metadata` `CatalogDef.History` / `DocumentDef.History`) gets a full
   snapshot (header + tabular sections, `storage.VersionData`) in
   `sys_object_versions` before every commit that touched it: `Tx.BulkInsert`
   / `Update` / `DeleteWhere` mark the object (`storage.HistoryDirty`), Commit
   reads its current state inside the same transaction and appends a version
   only if it differs from the last one. `Engine.Insert/Update` on such
   tables run through a transaction for this. Never add a second history
   path in an API handler or a script - every write path is covered by the
   storage layer. Diffs are computed on read (`api/versions.go`); hidden
   fields are removed from versions too. `irmoq_events` (who did what) stays.
33. **Long computations run as background jobs, results still commit once
   (2026-12-07).** A processor with `background: true` (optional `timeout:`,
   default 1h, max 24h) returns 202 `{job}` from `/processors/{name}/run`; the
   script runs in its own goroutine with a cancelable context, reports
   `progress(done, total[, text])`, and its buffer is written in ONE
   transaction after the script ends (cancel is refused once writing
   started). Jobs live in memory (`api/bgjobs.go`, `/api/v1/background`),
   visible to their owner and admins; at most 4 run at once (409
   `jobs_busy`). Do not make an HTTP handler wait for minutes - make the work
   a background processor. Start the goroutine only through `beginBgJob` /
   `beginBackground` (O92): shutdown waits for what is registered there, and
   nothing else. Scheduled jobs (`/api/v1/jobs`, B28) are a
   different thing: they call processors on a cron.
   A job and its file belong to the account (`bgJob.mine`, `UserEntry.ID`),
   never to the login text; a ready export is dropped when the owner's
   rights changed (`dropStale`, 2026-12-27).

34. **Computed fields are computed by the server; form conditions are
   declarative (2026-12-07).** `formula:` on a document header field or
   tabular column (decimal/int only) is an arithmetic expression (`formula/`
   package: `+ - * /`, parentheses, earlier fields, `sum(section.column)`
   in the header, `round/abs/min/max`; exact decimal, no float). The
   `document` package evaluates it on EVERY create/update (rows first, then
   header; on update merged with the stored state, so a rows-only edit
   refreshes totals); client values for formula fields are ignored
   (`coerceFields` drops them). `visible_when` / `required_when` /
   `readonly_when` (document header, catalog attributes) are lists of
   `{field, equals|not_equals|in|empty}` conditions (AND); the server
   enforces `required_when` (`document.ErrRequiredWhen`), visibility and
   read-only are UI-only. `POST /documents/{name}/compute` returns live
   values for the form and saves nothing. Do not add a second calculation
   path in Tengo for the same field.
35. **Approval is a declarative route on the document (2026-12-07).**
   `approval: {require_for_post, steps: [{name, role, when}]}` in a document
   YAML (`metadata/approval.go`; roles are checked at Link, `when` uses the
   same conditions as `visible_when` plus `gt/gte/lt/lte` for numbers).
   State lives in `irmoq_settings` (`approval/<Doc>/<id>`), every action in
   `irmoq_events`; all writes go through `api/approval.go` under
   `approvalMu`. Steps are sequential; a step whose `when` fails is skipped
   at submit. An approval belongs to the content that was submitted
   (`approvalPrint`, `api/approval_print.go`: header, rows in order,
   document day; system columns are not part of it), not to the document
   as such: changed content cancels it, an unchanged save keeps it. With
   `require_for_post: true` every post path calls `approvalGate` with the
   exact header, sections and period it is about to post and passes the
   returned check to `posting.Input.Check`, which repeats the comparison
   inside the posting transaction (409 `approval_required`,
   `approval_changed`; `approval_posted` when a posted document is edited).
   A new post path must do both; a new write path needs nothing for safety
   and calls `approvalBeforeWrite` before the write (it binds a 0.61
   approval, which has no print, to the content it was given for) and
   `approvalAfterWrite` after it, so that the cancellation is recorded.
   Changing how the print is computed requires a new `approvalPrintRule`.
   Approval is not a stage (`states`/`state_route`): it does
   not change `state`.
36. **Data exchange goes through the change log, never through a second
   write path (2026-12-07).** `kind: exchange_plan` lists catalogs and
   documents (`metadata/exchange.go`). Every write to them is appended to
   `irmoq_changes` in the SAME transaction by the storage layer (the
   `HistoryDirty` mechanism, `storage/changes.go`); a write applied from
   another node carries `storage.WithChangeOrigin` and is not sent back to
   that node - except an object that was also changed locally and not yet
   acknowledged: it is echoed to the sender (`storage.WithChangeEcho`),
   otherwise crossed messages leave the two bases swapped. With a center
   (`exSelf.Center`, 2026-12-31) the center's content wins on both sides
   instead and nothing is echoed. A base with more than one node must be the
   center, and two centers never connect (`exchangeTopology`). Every replaced
   content is recorded (`exMet`, sent to the other base too): never drop an
   edit silently. An object whose `seq` is not above `ReceivedUpto` was not
   changed again by the sender, so a later local edit stays. A group repost
   is not an edit: it is logged as `storage.ChangeOriginRepost`, still sent,
   but ignored by `seq` and by conflicts. All of this is
   decided in one place, `exchangeChoose`. Never apply a message whose
   `received` is below `AckedUpto` (built before the sender took our newer
   message), and never write over a version other than the compared one
   (`errExchangeMoved` compares again). `api/exchange.go` builds messages with the CURRENT full state
   of changed objects (registers are never sent: documents are re-posted on
   the receiver - unpost, write, post), acknowledgements move by sequence
   numbers, unchanged objects are skipped, PostgreSQL serializes change
   writers with an advisory lock so sequence order equals commit order.
   A base restored from a backup (2027-01-01, `api/exchange_restored.go`)
   starts a new journal generation (`exNode.Log`), takes a FULL message from
   the other base first and sends no objects until then: its old content would
   overwrite the newer one. If both were restored, one sends first, but its
   content wins only where it is not the older one (`exNode.compare`,
   2027-01-02). Sequence numbers mean something only together with
   their generation: a new check or acknowledgement goes through `meet`,
   `knows`, `ackSince`. A restore command a user runs calls
   `sqlite.RestoreMarked`.
   A temporary draft never leaves the base (2026-12-28): the export waits
   for a running edit and sends a document held by the stopped repost queue
   as posted (`exchangeOutgoing`), unless its approval no longer matches.
   Node settings, self code and the base number prefix live in
   `irmoq_settings`. Documents in an exchange plan always carry that prefix
   (`linkExchangePlans`), a base linked with a code gets `K1`, `K2`... A number
   already held by another document never stops a message: `placeNumbers`
   renumbers one of them, the center keeps its own. Do not add an
   exchange-specific write path in business code - use the normal storage
   writes.
   A base is linked with a one-time code (2027-01-02, `api/exchange_link.go`):
   the linked node signs in with its own key, accepted only by the export and
   import routes of that node (`withNodeKey`). Never let it reach another route;
   the server keeps only hashes, the other side seals the key with
   `internal/vault`. The button and the schedule (`exNode.Auto`,
   `api/exchange_auto.go`) both go through `syncNode`.
37. **Script helpers: one place, distinctive names, decimal only
   (2026-12-07).** Helpers available to every script context are added in
   `businesslogic/stdlib.go` (`newScript` adds them as globals and as the
   `irmoq` module, together with `text`, `enum` and a decimal `json`
   module). Names must be distinctive (`year_of`, `min_of`, `to_num`,
   `is_filled`), never short common words: Tengo rejects `year := ...` when
   a global of that name exists, so a short global breaks existing customer
   scripts (rule 19). Read-only data helpers go on the `query` namespace
   (`query.get/rows/find/title/slice_last`, `query_helpers.go`) and are
   built on the query language with parameters - never by pasting values
   into the query text. Numeric helpers take and return decimal; `math`,
   `os` and `rand` are not opened. Every new helper gets a `LangRef` entry
   (`langref_stdlib.go`) and a test in `stdlib_test.go`. `LangItem.Contexts` and
   `When` must match what the runner really adds: `irmoq check` rejects a
   name used in a script kind that does not have it (`scriptplace.go`), and
   `TestScriptPlaceMatchesRunners` compares the list with every runner.
   The same holds for the keys of `header`, `object`, `source`, `params` and
   table rows: when a runner starts or stops passing a key, update
   `schemacheck.FieldsAt`; `TestFieldsMatchRunners` compares the two.

38. **Form scripts change the form, never the database (2026-12-07).**
    `on_change` scripts and `form_commands:` run in the same environment
    (`businesslogic.RunOnChange`): they read the current header and table
    rows (`section_rows`) and return changes (`set_header`, `set_row`,
    `set_rows`, `add_row`, `clear_rows`) that the UI applies. They get no
    `movements`, `catalogs.add` or `documents.add`; the user reviews and
    saves. Row values pass `validateFillRow` (unknown column or float is an
    error). A command that must write data is a processor, not a form command.
    A form timer (`every: 10s`) is the same command repeated by the browser
    while the form is open; requests the page sends by itself carry
    `X-Irmoq-Background: 1` (`api()` `bg` argument) and must not extend
    the session. Background work belongs to `kind: scheduled_job`.

39. **Query-language DML goes through the object model (2026-12-07).**
    `INSERT/UPDATE/DELETE` (`query.PrepareDML`, `POST /api/v1/query/exec`)
    never becomes raw SQL: the plan is a SELECT that reads id, version and
    the new values; every record is then written through the same path as
    a form save (coerceFields, required_when, before_write, document
    formulas, version check) in one transaction. Targets are catalogs and
    documents only; registers/ledgers/calc registers are written only by
    posting. DELETE sets the deletion mark. A computed decimal that does not
    fit the field scale is an error, never a silent rounding.

40. **Side effects of posting go through the outbox (2026-12-07).** A posting
    script never calls an external system directly (no `http.*` there). It
    queues `outbox.send(endpoint, {...})`; `posting` writes the queue rows
    (`irmoq_outbox`) in the posting transaction (rollback = nothing sent),
    the sender (`api/outbox.go`) delivers after Commit with retries and an
    `Idempotency-Key`. Unpost cancels pending messages in its transaction;
    sent ones stay (compensation is the schema author's own message). The
    endpoint URL and secrets live in settings, never in the schema; the
    script cannot set `Authorization` or `Idempotency-Key` headers. Money in
    a body is `decimal` (floats are rejected).

41. **Print layouts are structured, one sheet for screen and PDF (2026-12-07).**
    `print_forms[].layout` (metadata/printlayout.go) is data: page, column
    widths in mm, named areas of cells. `internal/printdoc` builds one neutral
    `Sheet` from it, already split into pages: line breaks, row heights, page
    breaks, repeated headers and image sizes are computed only there
    (paginate.go). The browser (`sheetView`) and the PDF writer (go-pdf/fpdf +
    embedded DejaVu, which covers Uzbek Latin and Cyrillic) just draw the same
    boxes in mm. Never add a second, divergent print path. A layout script (`sheet.put(layout.area(...))`) only reads data;
    numbers are formatted by the script (`fmt_num`) or, without a script, by
    the server in the language pattern.
42. **Author HTML is a template, never raw markup (2026-12-07).** Print
    forms (`print_forms[].html`) and form blocks (`form.html`) use Go
    `html/template`: data is text only (`.Header`, `.Sections`, `.Title`),
    escaped by context. Names are checked against the template tree at load
    (metadata/htmltemplate.go); execution uses `missingkey=error`. The server
    sends a full document with a strict CSP (no scripts, no network, no form
    submit) and the UI shows it in a sandboxed iframe without
    `allow-scripts`. Do not add template functions that return
    `template.HTML` or otherwise bypass escaping.
43. **A program replaces itself only with a signed file (2026-12-07).**
    Self-update (internal/selfupdate) accepts a new exe only with its
    `<file>.update.json`: an ed25519 signature over product, version,
    platform, size and SHA-256, made by a trusted key (the platform keys in
    `selfupdate.PlatformKeys` plus `app.yaml update.public_keys`). The
    product name must match (`irmoq` for the platform, `update.product` for a
    packed app), the version must be newer, the GUI/console subsystem must
    match. The swap keeps `<exe>.old`; the old binary watches the new one and
    restores itself if it does not answer its health URL. Private keys never
    enter the repository, logs or responses; `scripts/release.ps1` reads the
    key from `IRMOQ_SIGN_KEY` or a path outside the repo.
44. **A backup is trusted only after a restore check (2026-12-07).**
    `sqlite.VerifyRestore` restores a copy into a temporary folder and opens
    it as a database: integrity check, IRMOQ meta, every table read,
    `foreign_key_check`, and the register totals against their movements.
    Automatic backups run this check after each copy; only a copy that
    passed goes to S3 (internal/s3put, SigV4 without an SDK). The S3 secret
    lives in `irmoq_settings` (or `${env:NAME}`) and is never returned by
    the API. Old copies are deleted only after the new one passed, and the
    users file travels with every copy (`autobackup.AuthFile`): a base
    restored without it opens without a password (2027-01-02).
45. **Configuration tests run against the real API on a fresh database
    (2026-12-07).** `irmoq test` (internal/conftest) runs every
    `<schema>/tests/*.tengo` in its own temporary SQLite database with an
    in-process server; helpers (`documents.X.post`, `users.add`, `login`,
    `assert.*`) call the public HTTP API, so permissions and row access are
    checked exactly as for a user. A helper failure returns a Tengo error
    (checked with `assert.fails`), never stops the script. Tests are not part
    of the schema version and `irmoq pack` does not include them.
46. **Help text is data, never HTML, and never stops the program
    (2026-12-07).** `help/index.<lang>.md` and `help/<group>/<Object>.<lang>.md`
    are read into `reg.Help` (not in the schema version); a bad name or an
    unknown object is a warning (`HelpWarnings`, shown to admins), not a load
    error. The UI renders Markdown into DOM nodes (no innerHTML). Object help
    is returned only to users who may read (or run) that object; the general
    guide is open to everyone signed in. A help-only change is applied by
    the Configurator reload without touching the database.

47. **A processor reads first, then runs only what the user marked
    (2026-12-08).** A processor with `result:` runs twice: `mode: "preview"`
    executes the script with `preview = true` and returns the rows added by
    `result.add(key, fields, {status, note, mark})`; everything the script
    buffered (catalogs, documents, notify) is discarded. The run with
    `selected: [keys]` executes the script again; `selected(key)` is true
    only for marked rows whose status is not `error`. The script must add the
    same rows with the same keys in both runs. `type: file` exists only as a
    processor parameter: the client sends `{name, data: base64}` (8 MB), the
    script gets `{name, size, text, encoding, bytes}` (`text` is UTF-8 or
    Windows-1251, `internal/textenc`). File formats (bank statements, price
    lists) are parsed in the configuration, not in Go.

48. **Secrets live in settings, never in YAML or scripts (2026-12-08).**
    External addresses for scripts are declared by name only
    (`app.yaml http_endpoints`, like `outbox_endpoints`, `onec_sources`,
    `telegram_bots`); the URL, keys and bot tokens are stored in the database
    settings, are never returned by the API and never reach a script. Scripts
    call `http.call(name, ...)`; the configured headers override the script's.
    Redirects are not followed. Do not add a way for a script or a YAML file to
    carry a key.

49. **The AI prepares, the user decides (2026-12-08).** An AI tool never
    writes on its own: `ai_tool: {mode: read}` processors run, but their
    result is rejected if they try to write; `mode: write` processors and
    `create_draft` only store an action (`irmoq_settings ai_action/<id>`,
    24 h). Requests to other systems wait for Confirm too
    (`ProcessorContext.Preparing`, `externalGate`): a new script function that
    sends something outside must call it (2027-01-02). The AI service is told
    only the method and endpoint name, never the path; after Confirm the
    first request must be the one the user saw, or nothing is sent. The action runs when the same user presses Confirm, through the
    normal HTTP route (`internalCall` with a short-lived session), so roles,
    row limits, `before_write` and history apply exactly as in the browser.
    Figures the AI quotes come from processors (exact decimal), not from the
    model. `ai.extract` output is validated against the declared field types
    and is normally shown with `result.add` before anything is written.

50. **Telegram is a channel, not a second application (2026-12-08).** Bots
    are declared in `app.yaml telegram_bots`; a chat is linked only by a
    one-time code (`/start <code>`). `link: users` bots act as the linked user
    (the assistant uses that user's permissions); `link: Catalog.X` bots run
    the handler processor as trusted schema code with `message` and `reply`.
    Every outgoing message goes through the outbox queue (`telegram:<bot>`):
    retries, 429 back-off, 403 marks the link as blocked. Never call the
    Telegram API directly from a request handler, and never let an unlinked
    chat see data. Broadcasts (0.30) use the same queue: one message per
    chat, paced per bot, `kind: ad` never reaches opted-out chats, a broadcast
    file is uploaded once and then reused by file_id.
    Self-registration (0.34, `register: contact`, catalog bots only): an
    unlinked chat's `/start` and messages reach the handler with
    `message.linked == false` - the script shows only public data. The
    "send phone" keyboard (`reply({contact_button})`) returns
    `message.contact`; `own` is true only when Telegram says the number is
    the sender's own, and only then may the script call
    `telegram.link_chat(id)` (refused otherwise, linked after the processor
    commits). Never link by a number the user typed.
    Bot languages (O124, `languages: [uz-Cyrl, ru]`): the platform asks, stores
    the choice per chat (`telegram_lang/<bot>/<chat>`, unlinked chats too) and
    handles `lang:` buttons and `/til` itself; the administrator may close a
    language, and a closed one is never used for sending. Platform texts go
    through `tgTL(lang, ...)` with the chat's language, never the server's; a
    script reads `message.lang`, not `message.from.language`. A bot without
    `languages` must behave exactly as before.

51. **A chart is a specification, not SQL (2026-12-08, BI-0, docs/bi.md).**
    Dashboards read data through datasets (`kind: dataset`): a read-only
    query plus named measures. A chart or widget asks for "dimensions x
    measures x filters (+ period)" and the `bi` package builds the query.
    Do not add a widget or chart type that carries its own SQL or computes
    numbers in the browser: new visuals are renderers over the same
    `/api/v1/bi/.../query` result. A measure is defined once in the dataset
    (aggregate, SHARE, RUNNING, PREV_YEAR, PREV_PERIOD, YTD, or arithmetic over
    other measures) and is exact decimal on the server. Snapshot datasets
    (BI-1: onec, http, excel, script) are replaced as a whole in one
    transaction; a bad value aborts the refresh and the old copy stays.
    BI-2: a reusable chart is `kind: chart` (directory `bi_charts/`;
    `charts/` is the chart of accounts). Its data comes from
    `/api/v1/bi/charts/{name}/data` (period, drill `path`); access is read
    on its dataset. A new chart type is a UI renderer plus an entry in
    `metadata.ChartTypes` with its dimension/measure rule, nothing else.
    BI-3: charts and dashboards built in the UI live in `irmoq_settings`
    (`bi_object/<kind>/<name>`), are validated by the same parsers
    (`metadata.ParseChartSpec`, `ParseDashboardSpec`) and become YAML only
    through `POST .../publish` (admin), which reuses `reloadSchema`. Slicers and
    cross-filter reach every data endpoint as `filter=<dim>=<value>`; a widget
    whose dataset lacks the column ignores it.

52. **Usage statistics are anonymous, developer-side only, and easy to turn
    off (2026-12-12, docs/TELEMETRY.md).** `irmoq.exe` sends `install`,
    `check`/`run` (once a day per project) and `pack` events through
    `internal/telemetry`: random install ID, hashed project ID, version,
    OS, detected AI agent, optional tag, `app.yaml` `category:` and object
    counts. Never send data, names, paths, prompts or anything from a
    packaged customer program (`standalone` must not import the package).
    A new field in the event needs a line in docs/TELEMETRY.md first.
    Off: `irmoq telemetry off`, `IRMOQ_TELEMETRY=off`, `DO_NOT_TRACK=1`,
    CI, and `go test`.
53. **Retail, POS and fiscal receipts: reuse, do not rebuild (2026-12-12,
    docs/kassa.md).** Before writing a cash register, a cashier screen or
    any fiscal/ЭСФ/marking integration, use what exists: the core has
    `post_external:` (an external confirmation before posting, with the
    "result unknown - never resend automatically" rule; its `result_fields` are
    written by that call only, so every handler that saves a document header a
    user has sent passes it through `externalResultInput`) and `pos:` (the
    cashier screen); `packages/fiscal` has provider adapters (Saraf Fiscal,
    test) and `packages/kassa` is a ready cash register (`app.yaml`:
    `packages: [kassa]`, contract in packages/kassa/README.md). A new
    provider is one `packages/fiscal/modules/fiscal_<name>.tengo`, never Go
    code. Fiscalization itself is done by certified market providers, not
    by IRMOQ. `irmoq check` prints `MASLAHAT:` when an app looks like retail
    but uses none of this - do not ignore it. Packages are layers under the
    app (docs/packages.md): an app overrides a package file by writing the
    same path; app registers are written through `document_extension`.

54. **System pages live in the built-in "Настройки" section; optional
    functionality is a feature option (2026-12-12).** The platform adds a
    "Настройки" section to every app (last in the section list, cannot be
    hidden): columns Настройки, Персональные, Администрирование,
    Интеграции, Аналитика, Сервис (`api/ui/app.js` `settingsColumns`). A
    new system page goes into one of these columns, never into the top
    "Система" menu - that menu keeps only personal items, help and the
    language switch. An app cannot add items to the "Система" menu at all:
    its own objects go into its subsystems. (Incident 2026-12-16: a user saw
    17 administrative items in "Система" and asked that they move to
    settings; two parallel branches had each built such a page and were
    merged into this one section.) An app's own subsystem named `Settings` is merged into
    the built-in section as extra columns. Put catalogs into their business
    sections (Склад -> Склады), not into Settings; "Все справочники" lists
    them all. Optional functionality ("Еще больше возможностей") is a bool
    constant with a `feature:` block (`section`, `group`, `help`, `hides`;
    metadata/features.go): when off, /metadata drops the hidden objects and
    fields - interface only, the API and data are untouched, scripts branch
    on `constants.<name>`. A hidden field must be optional, bool or a
    formula, otherwise saving would break; the loader enforces it.
    `Register.X.dimension`, `Report.X.column` and `InformationRegister.X.field`
    can be hidden too (0.58); in an information register written by hand the
    field must be optional, with `recorder: true` any field.

55. **Incoming mail is read by processors, never deleted (2026-12-18).**
    `app.yaml mailboxes` declares only names; protocol, server, login and
    password live in the setting `mailbox.<name>` (admin page "Почтовые
    ящики"; the password is never returned, `${env:NAME}` allowed). A
    processor calls `mail.receive(name, {skip, max, max_size, mark_seen})`
    (`internal/mailrecv`, `api/mailboxes.go`, `businesslogic/mail.go`). The
    client never sends DELE or EXPUNGE and reads IMAP with BODY.PEEK, so
    "already received" is the script's job: store `m.id` (POP3 UIDL, IMAP
    `UIDVALIDITY:UID`) in a document or catalog field and pass the stored
    ids in `skip`. Not available in posting, `based_on` or HTTP service
    scripts - network I/O does not belong inside a write transaction. Do not
    put the password or server into YAML or the script.
56. **Opening a list or report with a filter is a link, not a new screen
    (2026-12-18).** The filter travels in the hash (`#/document/Sale?customer=<id>`,
    reserved keys like `limit`/`order` excluded) and the page applies it as a
    fixed filter with a "Снять отбор" button. Form buttons are declared with
    `related: [{name, synonyms, open, filter}]` on catalogs and documents
    (`metadata/related.go`; target and filter keys are checked at load via
    `LinkFilterKeys`; `$id` / `$field` resolve from the open record). Scripts
    build the same links with `link.list/report/form` (`businesslogic/links.go`);
    processors may ask the UI to open up to 5 of them (`open_*`), and
    `notify(to, text, link)` attaches one. A link only navigates - the opened
    page still checks rights and RLS, so never treat it as a permission.
57. **Balance safety on unpost: declared, not hard-coded (2026-12-19).**
    A balance register resource may declare `non_negative: true` (stock,
    cash) or `non_negative: false` (debts - a conscious choice);
    `irmoq check` hints when neither is written. To let the user switch the
    check off (1C "allow negative balances"), write
    `non_negative: {unless: <bool constant>}` - the check is skipped while
    that constant is true (its YAML default counts when no value is
    stored). Do not put such a switch into the posting script. The rule's content lives
    in YAML, the engine only enforces it (`storage.CheckNonNegative`, called
    by `posting` after the register insert and by `document.Unpost` after
    the delete, inside the transaction): if the operation DECREASED a key and
    its current balance is negative, the whole operation fails with
    `storage.ErrInsufficientStock` (422). The refusal lists EVERY short key
    of every register of the document, not the first one (2026-12-27):
    `CheckNonNegative` returns a list, the caller collects it over all
    registers and ends with `storage.Shortages(list)`; the API adds
    `info.shortages` and `shortages_total`. Balances are read in batches of
    200 keys, never one query per key. Keys the operation did not
    decrease are never refused, so a negative balance can still be fixed.
    The "later document" unpost check (`HasLaterMovement`) applies only to
    order-dependent balance registers (rule 62; `document.laterBlocks`,
    2026-12-26): a later cash, debt or ledger row never blocks an unpost or a
    deletion mark. In a register whose rule is "later expense" (`lock_by`)
    only a later expense on the key blocks, not another receipt into the same
    batch (`document.laterExpenseOnly`, 0.60.1). A balance register whose
    resource has no `non_negative` declaration keeps the old block, because
    nothing else guards it. The check
    orders movements by `(period, id)` - movement ids are UUIDv7 created at posting, so
    `id` gives posting order within one period - and on balance registers
    it only blocks an unpost that decreases the balance; an unpost that only
    increases it (undoing a sale) proceeds and marks the sequence broken
    (`sequence_from`, restored by `POST /api/v1/repost`). Without that, a
    back-dated sale and a later receipt blocked each other forever. Never
    hard-code "no negative stock" in Go, and never drop the declaration in
    favour of a script-only check: scripts forget the unpost path.
58. **A field's look on a form is the form element's `view:`, not a new
    field type (2026-12-20).** In `form: layout:` a `field` item may write
    `view: input` (default, not written), `view: label` (plain text, always
    read-only: a reference shows its name, dates and numbers are formatted,
    an enum shows its synonym) or `view: radio` (radio buttons, only for
    `enum` and `bool`). It is presentation only: no column, no API check, and
    the same field may look different on two forms. `view: label` follows
    the `readonly`/`hidden` rule - only an optional, formula,
    `default_constant` or `bool` field (otherwise a new record cannot be
    saved) - and is not combined with `readonly: true` (label is already
    read-only) or `multiline`. A mismatched view fails schema loading.
    A document form may also place the system fields `{field: date}` and,
    with `numbering:`, `{field: number}` like any header field (e.g. side by
    side in a horizontal group); placed ones leave the top date bar, unplaced
    ones stay there. In a horizontal group each field is compact (label on
    the left, own width, wraps when the row is full); `stretch: true` (only on
    a field directly inside a horizontal group) makes it fill the row.
59. **A posted document is edited by reposting, not by PUT (2026-12-20), in
    one transaction (2026-12-28).**
    `PUT /documents/{name}/{id}` still rejects a posted document (409
    `already_posted`); `POST /documents/{name}/{id}/repost` (body: `header`,
    `sections`, optional `version`, `interactive`, `confirmed`; needs post
    AND write rights) unposts, writes and posts again, like 1C "Записать" on
    a posted document. All of it is one transaction (`api/doc_edit.go` over
    `storage.TxEngine`): others see either the old posted state or the new
    one, a refused or interrupted edit leaves no trace, so there is nothing
    to compensate. The unpost step skips the non_negative check
    (`WithoutBalanceCheck`) - the final post checks the end state - and, like
    1C, a later document does not block it (`WithLaterAsSequence`): the
    sequence is marked broken from the document date instead (restored by
    `POST /api/v1/repost`). A plain unpost follows rule 57; period lock and
    closed period apply to both. Rules for a step added to the edit:
    - every read and write goes through the `TxEngine` and its context;
    - no request to an external system and no waiting for the user inside:
      `post_question` and rights come before, notifications after. A document
      without its `post_external` approval is refused, not sent;
    - `editOnce` may run several times (busy key, 40P01, changed lock date):
      it must not change its arguments or anything outside the transaction;
    - time is limited by `storage.TxLimits`: waiting for the first lock, then
      from that lock to COMMIT, script queries included;
    - a lost COMMIT reply is resolved by `commitOutcome`: 200 written, 503
      with `info.commit=rolled_back` not written, 500 with
      `info.commit=unknown`. An error from COMMIT is never reported as "not
      written" without asking the database. A COMMIT that has not returned
      yet (`CommitError.Pending`) may still be written: without a transaction
      number (SQLite) the old version proves nothing, the answer is unknown.
    An operation that unposts a document in a separate transaction only to
    post it again (an exchange message) takes it alone with `s.docs.edit(id)`
    (`Server.docs`, `api/docgate.go`): others get `document_busy`. A handler
    that changes one document, the edit included, calls `s.docs.use(id)`. A
    handler that shows one document or sends it out (an exchange message,
    `exchangeCurrent`) reads it inside `s.docs.read(ctx, id, fn)` and with
    `fetchOneState`, otherwise the draft in the middle of an exchange, or a
    header and rows of two versions, may be shown or sent. The UI form of a
    posted document is editable, "Save"/"Post" call repost. Don't make PUT
    repost silently.
60. **The repost queue is a snapshot; users change documents while it is
    stopped (2026-12-24).** `api/repost.go` unposts with
    `WithLaterAsSequence`: every later document is in the queue, and among
    documents of the same moment the posting order may differ from the
    queue order (created order), so blocking there is a dead end. On
    `continue` the queue is rebuilt (`refreshQueue`): everything still
    unposted plus every posted document from the broken date on. `pending`
    counts documents that are really unposted, never the queue length.
    Inside one moment a document stands where its first movement stands, over
    all its registers: `collectRows` and `document.ownSeq` must agree, and a
    single row's id is not its document's place
    (`TestSequence_SameMomentRandom` compares the mark with the queue).
    **A document the user settled leaves the queue (2026-12-28).** A
    deliberate unpost, a deletion mark or an exchange message whose source is
    unposted calls `settleQueued` in the same transaction
    (`document.WithUnpostTx`): otherwise the nightly job, or the recovery
    record of an earlier interrupted operation, posts the draft again. A new path that unposts on purpose must do the same.
    **While it is stopped a group action leaves its documents alone
    (2026-12-28).** `POST .../post` with `group: true` and `bulk-post` answer
    `repost_stopped` for a document still in the queue (`queuedIDs`); posting
    a single document stays allowed. Everybody sees that the queue is stopped
    (`showRepostNotice`): the administrator gets the link to "Continue", an
    employee is told to contact the administrator, also under a shortage.
    **One failing document never stops the queue (2026-12-26).** On entry
    `non_negative` checks the current balance; during repost the later
    documents are unposted, so it checks the balance at that date and an
    expense entered before its receipt fails. Such a document is kept, the
    rest are posted, and it is retried at the end until there is no
    progress. Never disable or relax the balance check here. Documents that
    passed only at the end are returned as `late`, those that did not as
    `failed_list`. The run must not depend on the page: no request context
    after the body is read, one run at a time (`repost_running`), idle exit
    and shutdown wait for it (`RepostRunning`, `WaitRepost`), and the last
    result is stored (`repost_last`, admin only).
    **Nothing else posts while it runs (2026-12-26).** Every path that posts,
    unposts, marks, exchanges or changes the lock date enters
    `Server.gate` (`api/postgate.go`) BEFORE opening a transaction: a user's
    request is refused with `repost_running` (`noGateWait`), background work
    waits. A new posting path must do the same; saving a queued document is
    refused by `gate.blocked`. The gate is per process.
    Lock order: `s.gate` first, `s.docs` second (2026-12-28). Holding a
    document while waiting for the gate hangs the server for good: the
    repost waits for running actions, one of them waits for that document
    (`TestLockOrder_BulkPostExchangeRepost`).
    **Restoring up to a date** (`to`) leaves later documents posted, so
    scripts and `non_negative` must not see them:
    `posting.Input.BalancesUpTo` (`posting/upto.go`) caps every balance read.
    A new kind of balance read in posting needs the same cap; a script that
    reads the current balance with `query.run` is refused (`repost_partial`).
    The cap is safe only while nothing changed. **On `continue` of a bounded
    queue (2026-12-28, `api/repost_beyond.go`)** a document moved past `to`
    is not posted but stays queued (`repost_beyond`), the bound can only be
    extended (`{"continue": true, "to": ...}`, empty - no bound), and at the
    end `recheckRepost` checks the REAL balance with the later documents:
    what made it negative goes back to the queue. The list to check is saved
    before the first unpost (`repost_check`) and finished at startup if the
    program was killed. Document dates are saved in the queue before the
    first unpost (`dateQueue`); a changed date moves the document's period.

61. **A group action reports what happened, not HTTP errors (2026-12-26).**
    In the document list (`runAll`, `groupResult` in `api/ui/app.js`) a
    document already in the wanted state is skipped and counted, not sent
    and not called a failure; so are the `already_posted` / `not_posted`
    answers. A failure shows number, date and a plain reason; UUIDs,
    register names and the server text go under "Details" only.
    The result is shown once, in the `.msg-panel` under the list (1C message
    window): it must not move the table, failed rows get `post-failed` and stay
    selected for a retry, and the corner toast appears only when nothing needs
    attention or the user has left the list.
    The reason itself comes from `explainError` (rule 63).

62. **Only order-dependent registers break the sequence (2026-12-26).** A
    back-dated document sets `sequence_from` only through a register whose
    result depends on document order (`RegisterDef.SequenceRule`,
    `internal/sequence`): by default one with `lock_by` (FIFO batches)
    that has a later expense in the same `lock_by` group, or whose expense
    took a batch received later. Plain balances (cash, bank, settlements,
    ledgers) are sums and never set it. `sequence: true` in the register
    YAML means "any later movement on the key", `false` means never. Post
    and unpost use the same rule; do not add a second one. The month-close
    check (`storage.CheckSequence`) relies on this mark.
    The repost queue uses the same idea (`DocumentDef.OrderDependent`,
    `metadata/docsequence.go`): a document is reposted if it writes such a
    register, or its script, extensions or imported modules read one, read
    ledger balances, or pick the register dynamically. When unsure, keep the
    document in the queue: an extra repost costs time, a missing one leaves a
    stale cost. `sequence: true|false` on the document overrides the guess.
    With `sequence_by` on a register only the broken groups are reposted: rule 71.

63. **The user never reads the server's error text (2026-12-26).** An error
    response carries `error` (technical, stable), `code` (stable) and `info`
    (`api/errinfo.go`): the register, dimensions, field, row or dates behind
    it. `explainError` in `api/ui/app.js` is the only place that turns these
    into a message, from synonyms and catalog names in the user's language;
    the raw text and the `E-XXXXXX` code go under "Details". Never parse
    `error` in the UI, never show `err.tech` or a raw `error` inline, and pass
    the Error object (not `err.message`) to `toast`, `setError`, `setStatus`.
    A new reason needs a typed error, an `info` field, a text in all four
    catalogs and a case in `TestUI_ErrorTexts`. `info` is filtered by the
    viewer's rights; when the raw text names something the user may not see,
    `restricted: true` is set and `error` itself is replaced (`visibleText`):
    a stock shortage is rebuilt from the visible part, anything else becomes a
    general sentence with the code. A result that carries only a text (a
    processor item, a sync row) uses `Server.causeText`, never `err.Error()`
    or `hookMessage`. `reject("...")` is the configuration author's text and
    is shown unchanged; `reject({ru: "...", en: "..."})`, `user_message` and
    `ask` pick the language of the request (`api/reqlang.go`), so read the
    text with `RejectError.In(ctx)`, not `.Message`. The Configurator has its own pair (`api/cfgnote.go`):
    success messages go through `withNotes` (`notes: [{code, args, text}]`),
    errors through `cfgFail` or a coded `metadata.SchemaError` (`info.notes`),
    the text is `cfg.note_<code>` in all four catalogs; never add a bare
    `"note": "..."` to a response.

64. **A past-dated shortage warns, it does not refuse (2026-12-26).**
    `non_negative` refuses only on the CURRENT balance (rule 57). When a
    user posts a document not dated today, the same decreased keys are also
    read as of the document's date (`posting.Input.CheckPast`,
    `storage.PastShortages`); a negative one leaves the document posted and
    goes back as `warnings: [{code: "past_shortage", info}]`
    (`api/pastshortage.go`), filtered by the viewer's rights like `info`:
    hidden ones collapse into one `restricted` entry. Turning this into a
    refusal is the owner's decision. A new way for a user to post must ask
    for it (`withPastCheck`) and show the result (`warnPastShort`,
    `pastShortLines` in `api/ui/app.js`). The repost queue, exchange and 1C
    import do not: the first has its own `late` list, the others no reader.
    An edit, an unpost or a deletion mark can take a receipt away from the
    expenses after it (O31). `PastShortages` finds the intervals where the
    operation left less than there was before and asks `Tx.FirstNegative`
    for the first negative moment in them: `past_negative`, with
    `info.shortage.at`. A minus the operation did not deepen is not
    reported. A new way to unpost asks with `withUnpostPast`, answers with
    `writeUnposted` (200 with `warnings`, otherwise 204) and shows
    `warnPastShort`.

65. **The posting right has parts; every new way to post must check them
    (2026-12-26).** `post` in a role grants everything it always did.
    `post_only` grants posting alone, dated today or later; `unpost`,
    `edit_posted` and `backdate` are added to it one by one
    (`metadata/role.go`, `grants`). Writing one of them next to `post` is a
    schema error: rights only add up, so it would silently restrict nothing.
    The route decides `post`, `unpost`, `edit_posted` (`needFor`); what
    depends on the document itself is checked in the handler
    (`api/postrights.go`): marking a posted document for deletion needs
    `unpost`, a date before today needs `backdate`, and both the stored and
    the submitted date count. A refusal is a `deniedError`, shown through
    `info.denied` (rule 63). The UI hides what `/metadata` says is not
    allowed (`can_post`, `can_unpost`, `can_edit_posted`, `can_backdate`).
    System posting (repost queue, exchange, scheduled jobs, processors) has
    its own permission and is not checked.

66. **A role lock date only tightens the common one (2026-12-26).** The common
    lock date applies to everybody; a role may have its own rule
    (`storage/rolelock.go`: a fixed date, N days back, end of last month with
    a grace period), and the later of the two wins. The user's roles travel in
    the context (`withPrincipal`, `storage.WithLockRoles`), so
    `storage.CheckPeriodLock(ctx, ...)` is enough wherever dated data is
    written: pass the request context, never `context.Background()`. Of
    several roles only those WITH a rule count and the earliest date wins; a
    role without a rule must not lift the lock of another. Administrators and
    system work (jobs, exchange, repost queue) see the common date only.
    `LockDate` is the common date alone: use it only for closing and
    reopening a period, and check `CheckRoleLock` there as well.

67. **A document whose posting changes nothing shows no posting buttons
    (2026-12-26).** `DocumentDef.Postable` (`metadata/docposting.go`) is
    derived: false only when the document writes no register, has no script,
    no other posting effect AND no file of the configuration looks at its
    `posted` field. In doubt it stays true: a report filtering
    `posted = TRUE` must not go empty after a platform update.
    `posting: true|false` in YAML overrides it. A new posting effect of a
    document must be added to `postingEffect`. This is an interface rule:
    the API still accepts posting, and an already posted document keeps its
    status and the unpost button. In the UI use `docStatus`, not
    `statusBadge` directly, for a document's state.

68. **"Who is editing" is a notice, never a lock (2026-12-26).** A document
    form reports `open` / `edit` / `leave` to `POST
    /documents/{name}/{id}/editing`; `api/editing.go` keeps it in process
    memory, one entry per browser tab (user + `X-Irmoq-Client`), and sends
    `editing` events only to tabs that have the same document open. Saving
    must not depend on it: the protection is still the version check
    (`ErrStaleState`), so an open form must send the `version` it was opened
    with and keep the one returned by `PUT` and `.../state` (without `version`
    the API does not check). An entry goes away when the tab's event stream stays
    broken for `editGrace`. Nothing is written to the database or to the
    history. A new editable document form must set `editable` on its root.

69. **Permanent deletion knows every place a reference can live
    (2026-12-26).** `trashSites` (`api/trash.go`) is the only list of such
    places. The database does not back it up everywhere: characteristic
    values (JSON) and `Document.*` register fields have no foreign key, so a
    forgotten place leaves a dangling reference silently. A new object kind,
    field group or way to store a reference must be added there;
    `TestTrashSitesCoverDDL` compares the list with the generated foreign
    keys, a place without a foreign key needs its own check in that test.
    Marked objects that refer to each other are deleted together in one
    transaction or not at all. A refusal names the concrete records that hold
    the reference, never a table or a type name.

70. **Only the document form chooses a time for the user (2026-12-26).** When
    the user moves a document to another day, the form sets the time from
    `DocumentDef.TimeOfDay` (`time_of_day` in YAML, default 12:00:00, 23:59:59
    for a period-closing document; `keep` switches it off). A time the user
    typed is never replaced, and the value is changed only when the field is
    left or the document is saved, not while a date is being typed. The API,
    exchange, processors and the repost queue never move a document in time
    (today's document: rule 28).

71. **`sequence_by` is a promise, and doubt means the whole base
    (2026-12-26).** `sequence_by: [warehouse]` on a register says: a
    document's result depends only on movements in the groups it writes to
    itself. The mark is then a date plus the broken groups
    (`storage.SequenceMark`, settings `sequence_from` and `sequence_keys`);
    always write both through `storage.LockSettings` (inside the document's
    transaction) or `storage.SetSequence` (the queue), never
    `sequence_from` alone. The queue (`api/repostscope.go`) walks documents in
    date order: a document touching a broken group joins, and every group it
    touches is broken from then on, so a transfer pulls in the other warehouse.
    Whatever the promise does not cover is taken from the script text
    (`SchemaRegistry.SequenceScopes`): a query over the register, a register it
    does not write, ledger balances, an info register written by another
    queued document. Those tie all groups together. If the groups are unknown,
    do not match the date or the schema, or the user picks another start date,
    the whole base is reposted as before. The platform never turns this on by
    itself. When you change posting reads, extend `SequenceScopes` and keep
    `TestSQLite_SequenceBySame` (grouped result equals a full repost) green.

72. **A draft may be incomplete only where the document says so, and every way
    to post checks completeness first (2026-12-27).** `incomplete_drafts: true`
    on a postable document lets a draft be saved with empty mandatory fields.
    The key alone changes nothing for REST clients: the request must also carry
    `incomplete: true` (the form sends it). Saving uses
    `DocumentDef.DraftView()`, never a hand-made copy; the date, booleans,
    formulas, field formats, references and `before_write` are checked on
    drafts too, so a `before_write` script must tolerate `undefined`. DDL and
    migration use the same view: turning the key on makes the columns nullable,
    turning it off leaves them nullable. A new way to post must call
    `checkComplete` (`api/draft.go`) before the posting question, approval,
    external system and script. A document that was already posted (repost
    queue, restore after a failed edit, exchange) is not checked
    (`withPostedBefore`): a mandatory field added in a later release is empty in
    old documents, and the check would leave them unposted. In return a document
    waiting in a stopped repost queue cannot be saved incomplete
    (`queuedComplete`). Posted documents, catalogs, 1C exchange and file
    import stay strict; exchange between IRMOQ bases carries a draft as it is.
    Reading: the mark is computed (`draftBlanks`), never stored, and before
    hidden fields are masked, otherwise a complete document looks incomplete to
    a restricted user. A new script that runs on a saved draft (print layout,
    fill) wraps its error in `draftScriptError`, so the user reads which fields
    are empty; `reject()` text is left alone.
73. **Inside an open transaction read through the transaction, never through
    the store (2026-12-27).** `store.Find(...)`, `storage.ActiveNonNegative(ctx,
    store, ...)` and the like take ANOTHER connection from the pool. Posting did
    this while holding its own connection and its locks: with 40 simultaneous
    postings on PostgreSQL (pool of 25) every transaction waited for a second
    connection that no one could release, and almost all requests hung
    (`TestReview_DocStarPool`, `TestReview_PoolDeadlock`). Do such reads before
    `BeginTx` (`posting/post.go`, `document.Unpost`) or through `storage.Tx`.
74. **Replacing movements is checked by its net effect (2026-12-27).** When
    one operation removes a document's movements and writes new ones
    (editing a posted document, `api/doc_edit.go`; an exchange message),
    the final posting gets the removed movements through
    `posting.WithReplaced` and `non_negative` checks every key whose
    "new minus old" is negative. Checking only the keys the new movements
    decrease let a sold receipt be reduced from 10 to 5 and left the balance
    at -3 (`TestReview_EditReceiptBelowSold`, `TestReview_LifecycleFuzz`).
75. **What is written equals what totals add up (2026-12-27).** A decimal that
    a script gives to a movement, entry or record is rounded to the field scale
    in `convertFieldValue`, exactly as the database rounds it. Before that the
    row stored 3.333 while totals added 3.333333, so totals drifted from
    movements and a residue stayed after unposting. All records written to one
    table in one call have the same set of fields (`posting.sameColumns`):
    PostgreSQL took the columns from the first record and silently dropped a
    value given only on a later row, SQLite refused the document.
76. **A time from outside is normalised to UTC before any calendar-day check
    (2026-12-27).** Storage keeps UTC. The closing date, the `backdate` right
    and "is it today" compared the day in the value's own zone, so
    `2026-02-01T01:00:00+05:00` passed as 1 February and was stored as
    31 January, inside the closed period. `coerceValue` and the `period`
    parser return `t.UTC()`; `lockedBy`, `beforeToday`, `isOperative` call
    `.UTC()` themselves.
77. **Decimal text from outside passes `metadata.DecimalTextOK` before
    `decimal.NewFromString` (2026-12-27).** `"1e30000000"` is 10 characters and
    30 million digits at the first arithmetic step: one request kept the
    server busy for minutes and, on SQLite, blocked every writer. The check
    limits length (80) and exponent (40). It is in `coerceValue`, query
    parameters (`sqlgen.normalizeParam`), DML and the script `decimal()`.
78. **A response that echoes data derived from a document is filtered by the
    caller's rights (2026-12-27).** `/post` returned `movements`, `entries` and
    `records` to everyone: a user without the register right saw the stock
    movement, a user with a hidden field saw its value in a subconto.
    `postResultFor` (`api/postresult.go`) gives everything to the administrator,
    nothing to a user with hidden fields on the document or with row rules, and
    to others only registers they may read. A new handler that returns
    script-produced rows does the same.
79. **Credentials changed - sessions end; the first user is created under the
    lock (2026-12-27).** Changing a password, an administrator's password or
    TOTP reset calls `sessionManager.DeleteUserSessions` (the caller's own
    session stays when they change their own password). `auth/setup` reads and
    writes the users file under `authFileMu`: without it 5 of 24 parallel
    requests each got 200 and the last one won. A successful login forgives
    only the failures of its own user name (`loginLimiter.success(ip, user)`).
   A session is bound to the credentials it was issued for
   (`UserEntry.stamp`, `Session.Holds`); login creates it in `newSession`,
   which re-reads the account under the same lock.
80. **Text and numbers from outside go through `coerceFields` /
    `coerceParams` (2026-12-27).** They reject a NUL character (PostgreSQL
    cannot store it), reject a required text of spaces only and round a
    decimal to the field scale, so a response equals what the database holds.
81. **Scripts are created only through `newScript` / `prepareScript` /
    `prepareDebug` (2026-12-27).** They compile the text through `safeSource`
    (`businesslogic/safeops.go`): division by zero becomes an error with a
    line, `int()` and `format()` accept a Decimal. The rewrite never moves
    lines, so error places and breakpoints stay true. A debugged script is
    paused by a person: it never runs inside a transaction or under a lock,
    and a new script context passes `Ctx` and `Debug` like the others
    (`api/debugtarget.go`). Run errors go through
    `ExplainScriptError`. A name that is not in the schema (constant, role in
    `notify`, dataset in `dataset.put`) is an error at run time and a warning
    in `CheckNames`; never return a silent `undefined`.
82. **A script query reads only the rows its user may see (2026-12-27).** The
    result of a form command, `on_change`, `based_on`, `before_write`,
    processor or print script is shown to the user, so `query.*` there applies
    the role's `row_access` (`api/rls_script.go` -> `query.RunScoped`; the
    condition goes into the plan, on EVERY source). `query.privileged.*` is
    the explicit way around it, for checks whose answer the user may see
    (duplicate code, credit limit); `query.account` always resolves that way.
    A processor that read narrowed rows may not `dataset.put`: the snapshot is
    shared by every user. A new script context sets BOTH `Query`
    and `QueryPrivileged` (`TestScriptQueryRunnersPaired`) and gets a row in
    `api/rls_script_kinds_test.go` or `rls_script_more_test.go`. Posting and
    `post_external` always read without the restriction: movements and the
    fiscal request must not depend on who posts. A new kind of plan
    source must be handled in `query/scope.go`; an unknown one is an error,
    never an unfiltered read.
83. **What belongs to a user belongs to the account, never to the login text
    (2026-12-27).** A login may be given to another person after its owner is
    deleted, and `ali` and `Ali` are two accounts. Store the name together with
    `UserEntry.ID` and compare with `principal.isAccount` (`sameAccount` for two
    principals); never `EqualFold`, never the name alone. An old record without
    the id belongs to the old account that has none. The id stays out of API
    responses.
84. **An action checks the row it writes, not the row it was let in with
    (2026-12-27).** `withAuth` reads the row before the handler does, and it may
    move to another scope in between. A handler that changes a catalog item or a
    document passes the fields it read itself, the ones its write is
    version-bound to, through `Server.rowCheck` (`document.WithRowCheck` for the
    `document` functions). `TestSQLite_RowMovedBeforeAction` moves the row after
    every read; a new action gets a line there.

85. **A temporary unpost leaves a record in its own transaction
    (2026-12-28).** An operation that unposts a document only to post it again
    in ANOTHER transaction must survive a lost connection and a killed
    process: the document may never silently stay a draft. Today that is only
    the exchange; prefer one transaction (rule 59), which needs no record. The
    records a 0.62 server left after an interrupted edit are still restored.
    `newUnposted` (`api/unposted.go`) takes the
    posted content, `document.WithUnpostTx(ctx, u.save)` stores it in
    `irmoq_settings` (`unposted/<Doc>/<id>`) together with the unpost,
    `withPostTx(ctx, u.drop)` removes it together with the posting, and
    everything after the unpost runs on `context.WithoutCancel`.
    `Server.RestoreUnposted` finishes what is left at startup, before jobs and
    requests (`standalone`, `internal/apicmd`; a new program entry point must
    call it too). What cannot be posted again goes to the repost queue with
    its reason (`queueUnposted`), never just to a log. The queue is changed
    inside a transaction only through `lockRepostQueue`. A closing document is
    refused while a document of its period waits in a record or in the queue
    (`checkUnposted`, `posting/closecheck.go`): a new place that holds such
    documents must be added to `storage.AwaitingPost`. An exchange message
    uses the same record (`exchangeApplyObjects`): before the data
    transaction it holds the old content; the data transaction replaces it
    with an `Accepted` record, which posts what the message has written.
    `Origin` keeps the recovery from being sent back as a local change.
    **A recovery never overwrites a later change (2026-12-28).** The record
    names the document version it may post (`Version`; `Written` - the version
    a 0.62 edit wrote); at any other
    version somebody else changed the document: it stays as it is and goes to
    the queue with `errRestoreChanged`. `Token` tells whose record it is - no
    record or another token means the document is already settled. Bind a new
    write path of a temporary unpost the same way, and never write the stored
    content with version -1.
    **An error from COMMIT does not mean "nothing changed" (2026-12-28).** When
    the reply is lost (`noReply`) the transaction may have been applied, now or
    a moment later. `save` sets `unsure`; the caller clears it only after a
    confirmed commit, otherwise it runs the normal compensation, where
    `awaitRecord` waits for that transaction to end and the stored record
    tells what really happened.

86. **One lock order in every transaction (2026-12-28).** (1) balance and
    account keys (`Tx.Lock`, all of them in one sorted call; a transaction
    that learns a new key later, like an edit, does not wait for it: a busy
    key restarts the transaction with all keys taken first,
    `storage.ErrTxRestart`), (2) the document
    row, (3) other rows, (4) the settings lock (`storage.GuardSettings`,
    `SetSetting` of a guarded setting), (5) the change journal, which `Commit`
    takes by itself. The settings lock is held by every posting until its
    commit: a transaction that takes it early and then waits for a key or a
    row deadlocks with the one that holds them and writes the sequence mark.
    So the lock date is checked last, right before `Commit`. Several
    operations in one transaction (`storage.TxEngine`, an edit) keep guarded
    settings they write in memory and compare the ones they read: the lock,
    the comparison and the writes all happen in `finish`. Keys taken from
    rows read before the lock may be stale once the wait is over: take the
    document row (its version proves them) before touching its movements, or
    the transaction changes rows whose keys it does not hold. Rows derived
    from another document's entries (chart mapping) are written holding the
    source accounts too, and `Unpost` reads them again under its locks, also
    when the first read found none; a key found there goes through
    `storage.LockMore`, which restarts instead of waiting. Corrections of a
    calculation register are written under the register's key
    (`document.RecalcLock`), from rows read after it was taken; `Unpost`
    takes the same key. A row of a calculation register is dated by its
    `registration_period`, which may differ from the document date: whoever
    adds or deletes it checks that day (`storage.CheckRegistrationLock`). A
    closing document checks its rows against the previous lock date: before it
    moves the date when posting, after it puts the date back in `Unpost`.
    What a closing script read with `query.run` is not locked: the posted
    documents of the period are stamped (id and version of each) before its
    first query and compared under the exclusive settings lock
    (`posting/closecheck.go`; in a `TxEngine` through
    `storage.CommitChecker`). Do not take that lock early instead. Dated rows
    written without a document are stamped too: manual rows of a periodic
    information register and mapping entries. A new writer of such rows adds
    them to the stamp and checks the lock date under the shared settings lock
    right before `Commit`, as `insertDated` (`api/inforegisters.go`) does. The lock
    date closes a whole day, so everything a closing document reads goes
    through one bound, `storage.ClosedThrough`: the script's `period` and
    `header.date`, the stamp and the sequence check; the document itself is
    not moved (rule 70). Whether `Unpost` puts the date back is decided again
    under the settings lock (`lastClosing`). When several documents closed
    the same day, only the last of them puts it back (`storage.LastCloser`);
    when the order is unknown (closed before 0.63.5), none does.
    The sequence mark and the history event belong to the operation itself
    (2027-01-02): `storage.LockSettings` writes the mark between the settings
    lock and `Commit`, `storage.LogAction` writes the event to
    `irmoq_events` after the document row, both through the same `Tx`. If
    either fails, the operation is rolled back; never write them afterwards
    with a warning in the log. The events table is created before the
    transaction (`storage.EventPreparer`); every table created on first use
    goes through `storage.LazyTable`, not `sync.Once`, which remembers the
    error of a cancelled request until restart. When the mark moved while a
    transaction held the shared lock, `LockSettings` answers
    `ErrTxRestart` and the next attempt takes the exclusive one. Code that
    changes an object row calls `LogAction`; who and why comes from the
    caller (`storage.WithEvent`, in handlers `Server.logged`).
    Inside an open
    transaction nothing is read through `storage.Engine`: that asks the pool
    for a second connection and waits for itself when the pool has one. Read
    through `storage.ReaderOf(tx)`. A value PostgreSQL rejects aborts the
    whole transaction, so text is checked with `storage.IsUUID` before it
    reaches a UUID column, not with `uuid.Parse`: that one also takes
    `urn:uuid:...` and `(...)`, which the database does not
    (`TestPost_LookupByNotUUID`). A service table is created before the
    transaction (`EnsureUnpostLog`, `EnsureOutbox`): two transactions that
    create it at once collide. `TestMappingMaterialize_LockOrder`,
    `TestUnpost_LockOrder`, `TestUnpost_MovementsChanged`,
    `TestUnpost_LogTableFirstUse`, `TestMappingMaterialize_PoolOfOne`,
    `TestMappingMaterialize_HoldsSource`, `TestUnpost_MappingKeyBusy`,
    `TestCalcRecalculate_ChangedMeanwhile`,
    `TestCalcRecalculate_WaitsForUnpost`,
    `TestCalcRecalculate_LockedMeanwhile`, `TestPost_LockedRegistration`,
    `TestClosing_LockedRegistration`, `TestClosing_QueryRecheckedUnderLock`,
    `TestClosing_ScriptSeesWholeDay`,
    `TestUnpostClosing_LockDateMovedMeanwhile`,
    `TestUnpost_ClosingLockDateMeanwhile`, `TestUnpost_DayClosedTwice`,
    `TestUnpost_ClosedTwiceByOldVersion`,
    `TestTxEngine_SettingsLockLast`,
    `TestSequence_MarkInDocumentTx`, `TestHistory_EventInObjectTx`,
    `TestLockSettings_MarkMovedMeanwhile` and
    `TestEdit_ClosingDoesNotBlockPosting` show it.

87. **PostgreSQL is opened with `postgres.OpenDB`, never `sql.Open` (2026-12-29).**
    When the network goes silent (the socket is open, nothing arrives),
    `lib/pq` keeps reading after its context is cancelled, and the server
    keeps the transaction and its locks until TCP gives up. `OpenDB`
    (`storage/postgres/silent.go`) closes the socket shortly after the
    cancellation and sets `idle_in_transaction_session_timeout` on every
    connection. So a context with a deadline really ends a call. A
    transaction must not stay idle for a minute: no waiting for a person or
    another system inside it. A long-lived transaction of a new kind gets its
    own, shorter server limit through `storage.TxBounder`. When `lib/pq` is
    upgraded, `TestGuarded_KeepsDriverFeatures` tells whether the wrapper
    hides something new. `TestEdit_NetworkSilent` and `TestSilentNetwork`
    show it.

88. **A table created at run time is moved to PostgreSQL too (2027-01-01).**
    `irmoq_*` and `sys_*` tables are not in the schema DDL, so
    `transfer/runtime.go` lists them: `copiedByEngine`, `rawTables` or
    `notCopied` with the reason. A new one that is missing there is lost when a
    customer moves from SQLite; `TestTransfer_RuntimeTables` creates the known
    ones, add yours to `runtimeRows`.

89. **A phone robot trusts neither the caller nor the model (2027-01-02).**
    `phone_lines:` lets a stranger talk to the base through a voice model, so
    the promise lives in Go, not in the prompt (`docs/phone.md`):
    - A tool that writes runs only after an offer was made by a script, spoken
      to the end and answered by the caller (`phoneOffer` in
      `api/phone_tools.go`), one at a time; the result of an older calculation
      never replaces a newer offer. A write has a time limit, and its result
      reaches the model even when it comes late. A late result never becomes an
      offer: the robot is already saying something else. When the answer to COMMIT is lost,
      the robot says neither "saved" nor "not saved" and the staff are told.
      The script gets that offer back from `call.offered`; what the model
      remembers about prices is never used.
    - Scripts of a line read and write with its role (`phoneScopes`,
      `phoneWrites`): an object the role cannot read is an error,
      `query.privileged` included. Records are only added, documents only as
      drafts. Telegram and outgoing HTTP calls are refused.
    - The model gets what the script passed to `call.reply` and nothing else:
      no database id (short numbers from `call.ref`), no error text.
    - Every new tool, event or transport keeps the limits that end a call and
      a day (minutes, calls of one number, hidden numbers, money), and a
      failure of the robot never stops the program: a panic ends one call,
      three in a row stop the line.
    - One server answers a line (`irmoq_phone_lease`, the clock of the
      database). A server that cannot renew its lease in time hangs up and closes
      the line.
    - Passwords and keys are stored through `internal/vault`, never as plain
      text, and no API answer, log or error returns them. Storing a new one
      uses `vault.Renew`, reading uses `vault.Open`: only a person who enters
      the secret again may add a key to a file that no longer opens, and its
      old lines stay. `service install` and `uninstall` hand the key over
      (`vault.Share`), so a secret survives the change of the Windows account
      (`TestVaultRenew`, `TestVaultService`, `TestServiceKey`).
    - A program without `phone_lines:` has no port, no table and no goroutine.
      SIP, audio and WebSocket code stays pure Go in `internal/` and knows
      nothing about goods, orders or a country.
    `TestPhone_Order`, `TestPhone_PriceChanged`, `TestPhone_WhileSaving`,
    `TestPhone_TwoQuotes`, `TestPhone_LateOffer`, `TestPhone_SlowSave`, `TestPhone_WriteLocked`,
    `TestPhone_Unsure`, `TestPhone_NotSaved`, `TestPhone_Rights`,
    `TestPhone_RowAccess`, `TestPhone_Limits`, `TestPhone_Panic`,
    `TestPhone_ToolPanic`, `TestPhoneLine_Lease`, `TestPhoneLine_LeaseLost`
    and `TestPhoneAPI_Rights` show it.

## Workflow discipline

- **One session, one worktree (2026-12-22).** Several agents work on this
  repository at the same time. Never edit code in the main folder (branch
  `main`): start with `powershell -File scripts\new-worktree.ps1 <name>`, which
  creates `../irmoqdev-<name>` on its own branch from `origin/main`. Commit
  finished steps on that branch, so no work is left only in a folder.
  Uncommitted files you did not write belong to another session: do not
  commit, stash, revert or delete them. Before choosing a release number check
  that it is free on the server: `git ls-remote --tags origin`. After the branch is merged, remove
  the worktree (`git worktree remove`, never with `--force`).
- **Claim a plan item before starting it (2026-12-31).** `bash scripts/band.sh
  list` shows who works on what, `take O81` claims an item, `new "<text>"`
  reserves the next free number across all branches and worktree folders. Never
  pick a number by hand: two sessions once numbered different items O84.
- Before building something new, read `docs/PATTERNS.md` (pattern -> code
  -> test index): the mechanism may already exist. When a change applies
  or changes a pattern, update its row (file and test name) in the same
  commit.
- Change one thing at a time, verify (`go build/vet/gofmt/test -race`),
  then move to the next. Don't batch unrelated changes into one commit.
- Don't implement a new architecture direction or a new top-level `kind:`
  speculatively. If the right design isn't already settled in
  `docs/qarorlar_tarixi.md`,
  that's a sign to ask the project owner rather than guess — this project
  is deliberately built by confirming scope before writing code for any
  genuine fork in the design.
- Append the decision to the end of `docs/qarorlar_tarixi.md` (and update the
  relevant package `README.md`) in the same change that makes it real. An
  undocumented decision is not considered finished here. A rule everyone
  must follow also gets a numbered entry in this file. `CLAUDE.md` is loaded
  into every session: keep it under 200 lines (`version/docs_test.go`).
- Commit messages and PR descriptions may be in Uzbek or English; code
  itself follows rule 5 above regardless.
- Platform version lives in `version/version.go` (semver). When a set of
  user-visible platform features is finished, bump MINOR (fixes: PATCH),
  add the section to `CHANGELOG.md` (the test in `version/` checks it),
  write the news in four languages in `telegram/vX.Y.Z.md`, run
  `go run ./tools/tgpost -news` (`telegram/README.md`; the tests in
  `tools/tgpost` check both) and tag `vX.Y.Z`. The schema hash shown in the UI is the *configuration*
  version, not the platform version.

## Repository layout

| Path | What it is |
|---|---|
| `metadata/` | Schema loader/registry — YAML → validated, linked object model. Read `metadata/README.md`. |
| `storage/`, `storage/postgres/` | Neutral storage contract + PostgreSQL DDL/CRUD backend. Read `storage/README.md`. |
| `storage/sqlite/` | Second backend (serverless, single file - the standalone `.exe` path), `modernc.org/sqlite` (pure Go). Same `storage.Engine` contract, with deliberate differences forced by SQLite's type system (decimal columns in `Engine.Find`: equality filters only, no ORDER BY - the query language does both; `Tx.Lock` is a no-op under `BEGIN IMMEDIATE`) - read `storage/sqlite/README.md` before relying on it. |
| `businesslogic/` | Tengo script execution: decimal arithmetic, register movements. Read `businesslogic/README.md`. |
| `posting/` | PostDocument orchestration (prefetch → Tengo → lock → commit, Smart Retry) — ties `businesslogic` and `storage` together. Read `posting/README.md`. |
| `document/` | Document Lifecycle: Create/Update/Unpost — storage-only, no Tengo. Peer to `posting`, not a layer on top of it. Read `document/README.md`. |
| `api/` | HTTP/JSON API - thin layer on top of `metadata`+`storage/postgres`+`businesslogic`+`posting`+`document`. Which `kind:` has which endpoint: the table in `api/README.md` (`TestReadme_KindTable` checks it against the loader and the routes) - read it before assuming an endpoint exists. Also serves `/configurator` (2026-09-18): a schema-editing dev tool, separate from the runtime UI, that reads/writes the same YAML files (not a runtime metadata store) and works only with `Server.SchemaDir` set (`cmd/irmoqapi -schema`, not `standalone`). Catalog/Document YAML may carry an optional presentation-only `form:` section (header field groups, tabular column order - `metadata/form.go`), edited from the configurator's form designer; it never affects storage. Reports (`kind: report`, 2026-09-18, `metadata/report.go`, `api/reports.go`) are read-only definitions over one source (Register/Catalog/Document/InformationRegister) with `group_by`/`totals`/`sort`/`format`; grouping and decimal sums run server-side in Go with exact decimals - no tables, no storage contract change. Documents may also declare `print_forms:` (structured, no HTML templates - printing/PDF goes through the browser). UI text is translated via key catalogs (`api/ui/i18n/{en,ru,uz-Cyrl,uz-Latn}.json`, English is the source; `api/i18n_test.go` enforces identical keys/placeholders); extra languages are packs `<schema>/i18n/<tag>.json`; default language `-lang` (ru). Business names (documents, fields, reports, dashboards) carry `synonyms: {ru: .., uz-Cyrl: .., uz-Latn: .., en: ..}` (1C "Synonym"; documents also `section_synonyms:` and `state_synonyms:`, enum fields `value_synonyms:`) - display-only, chain language -> en -> title -> identifier; identifiers are never translated (`metadata/synonyms.go`, `lbl()` in `api/ui/app.js`). API errors carry a stable `code` (`classify` in `api/response.go`); the UI shows the translated `err.<code>` headline - add new codes to `errorCodes` and all 4 catalogs. `kind: dashboard` (2026-09-18) is a list of widgets that each call an existing report (table / chart / single total) - no logic of its own. |
| `internal/llm/` (2026-12-01) | LLM client with a tool-use loop: `anthropic` protocol (official Go SDK, default model `claude-opus-5-5`, server-side refusal fallbacks on Anthropic's own endpoint) and `openai` protocol (stdlib HTTP `/chat/completions` - DeepSeek, OpenAI, local Ollama / LM Studio). Plain HTTP protocols send through `postJSON` (`retry.go`), which repeats one request on a transient failure; the SDK does this itself. Knows nothing about IRMOQ; tools are supplied by the caller. Read `docs/ai_assistant.md`. |
| `internal/mcpserver/` (2026-12-01) | `irmoq mcp -schema <dir> [-overlay <dir>] [-db <file.db>]`: MCP server over stdio for external AI agents - `check`, `describe`, `query`, `langref`, `check_script`. Read-only; the schema is reloaded from disk on every call. |
| `internal/sip/`, `internal/voice/` (2027-01-02) | Phone line: registration at a SIP operator, incoming calls over UDP, RTP, SDP (`sip`); G.711 and resampling between 8, 16 and 24 kHz (`voice`). Pure Go, no TLS/SRTP. Used only by `api/phone*.go`. |
| `internal/ws/` (2027-01-02) | Small WebSocket client and server (RFC 6455) for the live voice model (`internal/llm/live.go`) and the microphone test (`api/phone_mic.go`). |
| `internal/vault/` (2027-01-02) | Encrypts secrets kept in the database (AES-256-GCM); the key lives outside it: a per-user file protected by Windows, `<name>-service.key` next to the program for a Windows service, or `IRMOQ_SECRET_KEY`. |
| `storage/callsql/` (2027-01-02) | `irmoq_calls`: journal of phone calls, minutes and cost, shared by both backends. |
| `cmd/irmoqdemo/` | Small demo binary proving `metadata`+`storage` work end to end. Its `schema/` subfolder doubles as a real, working example of a *user* schema repository — including `schema/AGENTS.md`, the accountant-facing rules template (narrower than this file, no Go). |
| `cmd/irmoqapi/` | Runs the `api` package's HTTP server against PostgreSQL or a SQLite file (`-schema`, `-backend postgres\|sqlite`, `-db`, `-addr`, `-apply-ddl` flags). |
| `standalone/` | Logic of the single-file app: embedded schema → SQLite file next to the binary (DDL + seed on first run; a file of another schema version is backed up and migrated, rule 15) → HTTP API on `127.0.0.1:8080`. Read `standalone/README.md`. |
| `cmd/irmoq-build/` | `irmoq-build -schema <dir> [-check] [-out X.exe]`: validates a user schema folder and compiles it into a standalone binary (temp module with `go:embed` + `replace` to this repo, `CGO_ENABLED=0 go build`). The generated `main.go` is five lines on purpose — keep logic in `standalone`. |
| `launcher/`, `cmd/irmoq-launcher/` (2026-09-18) | Multi-base manager, the 1C "list of infobases" equivalent — lists bases (schema dir + backend + address) in `~/.irmoq/launcher.json`, starts/stops each as a child `irmoqapi` process via `os/exec`, status via HTTP health-check (`GET /api/v1`) not PID tracking. Standalone tool — imports neither `api` nor `standalone`. Read the Launcher section in `docs/qarorlar_tarixi.md`. |
| `CLAUDE.md` | Short project memory, loaded into every session: frozen decisions, workflow, pointers. |
| `docs/qarorlar_tarixi.md` | Full, dated decision log — the authoritative "why" behind every rule above. |

## Producing a runnable binary

`go build ./cmd/irmoqdemo` (or `GOOS=windows GOARCH=amd64 go build
./cmd/irmoqdemo` for a `.exe`) is the reference pattern for "compile this
repo into something a non-programmer can double-click." Any new
schema-only extension (new `catalogs/*.yaml`, `documents/*.yaml`, etc.)
should still build with the exact same one-line command — if it doesn't,
that's a bug in the extension, not a reason to change the build process.

For an accountant-facing binary with the schema baked in, use
`go run ./cmd/irmoq-build -schema <schema dir> -out MyAccounting.exe`
(needs a Go toolchain and this repository on the machine; `-check` only
validates). The result needs no database server — see
`standalone/README.md`.

The HTTP/JSON API (`api/`, `cmd/irmoqapi/`) - see `api/README.md`. Channels
are generic too: a website talks to `kind: http_service` handlers
(`/hs/<Service>/...`), a Telegram bot is declared in `app.yaml` and answered
by the same handlers (rule 50). A new channel stays a thin client of these -
no per-channel business logic in Go.
