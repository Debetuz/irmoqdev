# Паттернлар дафтари

IRMOQ'да қайси паттерн қаерда қўлланган ва уни қайси тест ушлаб турибди. Янги ишдан **олдин** ўқилади
(бу паттерн ёки ўхшаш код аллақачон борми?), иш тугагач янги қатор қўшилади ёки бор қатор тузатилади.

Манба: `docs/book-patterns-guide.md` (қўлланма) ва `docs/irmoq_kitob_patternlari_tahlil_2026-12-01_1710.html`
(лойиҳа таҳлили). Нима учун шундай қарор қилингани - `CLAUDE.md`, қоидалар (ҳодиса билан) - `AGENTS.md`.
Бу файл уларни такрорламайди: фақат «паттерн → код → тест» кўрсаткичи.

Китоблар: PoEAA - Фаулер «Архитектура корпоративных программных приложений»; AP - Фаулер «Analysis Patterns»;
DDD - Эванс; EIP - Хоп ва Вульф «Шаблоны интеграции»; DDIA - Клеппман; Фридл - «Регулярные выражения».

| Паттерн | Китоб | Қаерда (код) | Текширув (тест) | Сана |
|---|---|---|---|---|
| Unit of Work, ACID транзакция | PoEAA, DDIA | `posting/post.go` (ҳаракат, проводка, ҳужжат белгиси битта транзакцияда); ишлов ва HTTP сервис буфер орқали (`api/processors.go`, `api/httpservices.go`) | `document/document_test.go` `TestIntegration_FullLifecycle`; `api/state_integration_test.go` `TestIntegration_ScriptReject_422`; `api/processor_documents_test.go` (ишлов: элемент ва ҳужжат битта транзакцияда, ҳужжат йиқилса элемент ҳам ёзилмайди) | 2026-09 |
| Optimistic Offline Lock | PoEAA | `version` устуни, `storage.ErrStaleState` → 409 | `api/validation_integration_test.go` (эскирган версия) | 2026-09 |
| Pessimistic Lock (тартибли), Smart Retry | PoEAA, DDIA | `posting/post.go`, `posting/balances.go`, `posting/ledgerbalances.go`; `storage.Tx.Lock` | `posting/balances_test.go`, `api/ledger_retry_test.go` | 2026-09, 2026-10 |
| Money (аниқ ўнли сон) | PoEAA | decimal фақат матн: `api/coerce.go` (JSON сон рад), `storage/sqlite` (`DECIMAL_TEXT` + CHECK), PG `NUMERIC`; валюта жуфти йўқ - B58 | `storage/sqlite/decimal_check_test.go`, `api/coerce_test.go` | 2026-09 |
| Identity Field | PoEAA | UUIDv7 (`google/uuid`) | сахифалаш тестлари (`api/pagination_integration_test.go`) | 2026-09 |
| Metadata Mapping | PoEAA | `metadata/` (YAML → DDL ва API) | `metadata/*_test.go`, DDL тестлари | 2026-08 |
| Query Object | PoEAA | `storage.Query`; сўров тили `query/` (нейтрал режа `storage/plan.go`); INSERT/UPDATE/DELETE - `query/dml.go` -> `api/query_dml.go` (объект модели орқали) | `query/exec_test.go` (2 база қаторма-қатор), `api/query_dml_test.go` | 2026-12 |
| Service Layer, Remote Facade | PoEAA | `api/` (юпқа қобиқ) | API интеграцион тестлари | 2026-09 |
| Transaction Script | PoEAA | ҳужжат ўтказиш скрипти (Tengo, `businesslogic/run.go`) | демо ва Savdo сценарийлари | 2026-09 |
| Accounting Entry (append-only) | AP | `register_*`, `ledger_*`, `info_*`, `calc_*`, `sys_*`: UPDATE таъқиқланган (`ErrAppendOnly`, `isAppendOnly`) | append-only ҳимоя тестлари (`storage/*`) | 2026-09 |
| Posting Rule | AP | ўтказиш скрипти; ҳисоблар режаси маппинги (`api/mappings*.go`) | `api/mappings_materialize_test.go` | 2026-10 |
| Reversal - из | AP | Unpost ҳақиқий DELETE (2026-09-05 қарори), ўчирилган қаторлар нусхаси шу транзакцияда `sys_unpost_log` га (`document/document.go`, `storage/*/unpostlog.go`) | `api/unpostlog_test.go` (из суммаси ўчирилганга тийинигача тенг, рад этилган Unpost из қолдирмайди) | 2026-12-01 |
| Reversal - ёпилган давр | AP | давр ёпувчи ҳужжат `closes_period` (`storage/periodclose.go`); тузатувчи ҳужжат (сторно) - ҳали йўқ (таҳлил, 3-таклиф) | `api/period_close_test.go` | 2026-12-01 |
| Derived data + сверка | DDIA | жамланмалар `totals_*`, `ltotals_*`; `CheckTotals`, `RebuildTotals`, `irmoqapi -totals check` | `storage/sqlite/totals_test.go` `TestSQLite_Totals_EqualsOnTheFly`, `storage/sqlite/ledger_totals_test.go` | 2026-09 |
| Ubiquitous Language | DDD | инглизча идентификатор + синонимлар 4 тилда (`metadata/synonyms.go`) | `api/synonyms_test.go`, `api/i18n_test.go` | 2026-09 |
| Bounded Context | DDD | пакетлар чегараси (import цикли йўқ); асос конфигурация + нашр қатламлари (`-overlay`) | компилятор; `api/about_test.go` | 2026-12 |
| Aggregate | DDD | ҳужжат + табел қисмлари бир бутун (`document/document.go`) | `document/document_test.go` | 2026-09 |
| Value Object | DDD | `businesslogic.Decimal`, `metadata.LocalizedString` | `businesslogic/*_test.go` | 2026-09 |
| Anti-Corruption Layer | DDD | ИИ провайдерлари `internal/llm`; база хатолари нейтрал хатога (`storage/*/errors.go`, `api/response.go` `classify`) | `internal/llm/llm_test.go`, `api/response_test.go` | 2026-12-01 |
| Normalizer | EIP | Excel/CSV импорт (`api/import.go`: "1 234,50", сана форматлари, синоним, калит бўйича) | `api/import_test.go` | 2026-12 |
| Idempotent Receiver, idempotency key | EIP, DDIA | `Idempotency-Key`: `api/idempotency.go`, `storage/*/idempotency.go` (калит ёзув билан битта транзакцияда); такрор ўтказиш 409 (`posting.ErrAlreadyPosted`); импорт калит бўйича | `api/idempotency_test.go` (6 та параллел сўров → 1 ҳужжат), `api/state_integration_test.go` `TestIntegration_DocumentPostTwice_409` | 2026-12-01 |
| Invalid Message Channel | EIP | импорт хатолари жавобда (сақланмайди); банк кўчирмаси буфери - ҳали йўқ (5-таклиф) | `api/import_test.go` | - |
| Guaranteed Delivery (Outbox), Dead Letter | EIP | `outbox.send` (businesslogic/outbox.go) -> ўтказиш транзакциясида `irmoq_outbox` (storage/outboxsql) -> юборувчи `api/outbox.go` (қайта уриниш, Idempotency-Key, `failed` - Dead Letter, администратор қайта юборади) | `api/outbox_test.go` (2 база), `storage/sqlite/outbox_test.go`, `businesslogic/outbox_test.go` | 2026-12-07 |
| Resumable batch | DDIA | кетма-кетликни тиклаш навбати (`api/repost.go`, давом эттириш); SQLite → PostgreSQL битта транзакцияда (`transfer/`) | `api/repost_test.go`, `transfer/transfer_test.go` | 2026-09, 2026-12 |
| Expand/contract, схема эволюцияси | DDIA | миграция фақат қўшади (бузувчи - алоҳида рухсат), формат қадамлари заҳира билан (`standalone/formatup.go`), схема тили фақат ўсади | `standalone/compat_test.go` `TestCompat_OldReleaseDatabases` (ҳар релиз намунаси), `storage/sqlite/docdate_test.go` (формат 4: ҳужжат санаси) | 2026-12-06 |
| Якорли regex, чизиқли вақт | Фридл | Go `regexp` (RE2); идентификаторлар `^...$` (`metadata/loader.go`) | loader валидация тестлари | 2026-08 |
| Маълумот формати (`pattern:`) | Фридл | `metadata/pattern.go` (якор мажбурий, RE2), API, импорт ва скриптда текширилади; Savdo: ИНН (9) ва ПИНФЛ (14) алоҳида | `metadata/pattern_test.go`, `api/pattern_test.go` (эски қиймат ўқилади) | 2026-12-01 |
| Layered configuration, copy-on-write | DDD (Bounded Context), DDIA | асос конфигурация exe ичида (фақат ўқиш) + мижоз қатлами базада: `api/schemafiles.go` (`layerFiles`, `base_hash`), `metadata.NewOverlayFS`, `standalone/configlayer.go` | `api/config_layer_test.go` (2 база, қулфланган нашр), `standalone/configlayer_test.go` (қайта ишга тушиш, бузуқ қатлам) | 2026-12-01 |
| Declarative constraint, graceful degradation | DDIA, PoEAA | `indexes:` ноёблиги базада (`storage/indexes.go`, `storage/*/indexes.go` `SyncIndexes`): такрорда дастур очилади, индекс кутади | `internal/testutil/indexes.go` (2 база), `standalone/indexes_test.go`, `api/listorder_test.go` | 2026-12-01 |
| Domain validation hook (1С ПередЗаписью) | PoEAA (Domain Model / Service Layer) | `before_write`, `post_question`: `businesslogic/hooks.go`, `api/hooks.go` - ёзишдан олдин бир жойда (форма, REST, импорт) | `api/hooks_test.go` (2 база) | 2026-12-01 |
| Secure by default (fail-closed) | DDIA, Release It | тармоқдан анонимга рухсат йўқ: `api/lan.go` `lanGuard`; `/healthz` | `api/lan_test.go`, реал LAN IP орқали текширилди | 2026-12-01 |
| Input sanitization, allow-list (defense in depth) | OWASP, Фридл | `format: richtext`: серверда `sanitizeRichText` (api/images.go), UI'да `richNodes` (innerHTML йўқ); расм - мазмун бўйича тур, SVG йўқ | `api/images_test.go` `TestSanitizeRichText`, `ImageAndRichText` (2 база) | 2026-12-01 |
| State Machine (рухсат этилган ўтишлар), Guard | PoEAA, DDD | ҳужжат босқичлари маршрути: `metadata/stateroute.go`, ягона йўл `document.SetStateWith` (strict - 409, рол - 403); тарих `irmoq_events` | `api/stateroute_test.go` (SQLite + PostgreSQL, роллар, валидация) | 2026-12-02 |
| Audit Log / Temporal Object (тўлиқ версиялар) | PoEAA (Temporal Object), DDIA | `history: true`: `storage/history.go` (`HistoryDirty`, `VersionData`), backend'лар Commit'дан олдин шу транзакцияда `sys_object_versions`'га ёзади; фарқ ўқишда - `api/versions.go` | `storage/historytest` (SQLite + PostgreSQL), `api/versions_test.go`, `api/transfer_integration_test.go` | 2026-12-07 |
| Calculated Field, Specification (декларатив шартлар) | PoEAA, DDD | `formula:` - `formula/` пакети (аниқ decimal ифода), ҳисоблаш `document/fieldlogic.go` (`ApplyFormulas`, ҳар ёзувда); `visible_when/required_when/readonly_when` - `metadata/fieldlogic.go` (`ConditionsMet`), UI `wireFieldLogic` | `formula/formula_test.go`, `document/fieldlogic_test.go`, `api/fieldlogic_test.go` (SQLite + PostgreSQL) | 2026-12-07 |
| Asynchronous Request-Reply, Cancellation (фон иши) | EIP, DDIA | `background: true` ишлов: `api/bgjobs.go` (202 `{job}`, `/api/v1/background`, бекор қилиш), скрипт `progress(...)` - `businesslogic/processor.go`, натижа битта транзакцияда | `api/bgjobs_test.go` (SQLite + PostgreSQL, бекор қилинганда ҳеч нарса ёзилмайди), `businesslogic/progress_test.go` | 2026-12-07 |
| Approval Workflow (Process Manager), Guard | EIP (Process Manager), DDD | `approval:` - `metadata/approval.go`, ҳолат ва амаллар `api/approval.go` (`approvalMu`, `irmoq_settings`, `irmoq_events`), ўтказиш олдидан `approvalGate`, мазмун ўзгарса бекор (`approvalSnapshot`) | `api/approval_test.go` (SQLite + PostgreSQL, роллар, `when`, require_for_post, тарих) | 2026-12-07 |
| Transactional Outbox, Change Data Capture, Idempotent Receiver, Guaranteed Delivery (ack) | EIP, DDIA | `exchange_plan`: `irmoq_changes` - `storage/changes.go` + backend `logChange` (HistoryDirty, Commit oldidan, PG maslahat qulfi); xabar, tasdiq, `origin`, bir xil mazmunni o'tkazib yuborish - `api/exchange.go` | `storage/sqlite/changes_test.go`, `api/exchange_test.go` (SQLite<->SQLite, SQLite<->PostgreSQL, HTTP sinxronlash, fayl, eski xabar) | 2026-12-07 |
| Publish-Subscribe Channel, Event Message (post-commit) | EIP | жонли рўйхат: `api/live.go` (`liveHub`, SSE `/api/v1/events`), фақат муваффақиятли ёзувдан кейин; скрипт `notify` - буфер | `api/live_test.go` (SQLite + PostgreSQL, RBAC фильтр, рад этилган амал - ҳодисасиз) | 2026-12-02 |
| Facade, Query Object (скрипт ёрдамчилари) | PoEAA | умумий ёрдамчилар `businesslogic/stdlib.go` (`newScript`: глобал ва `irmoq` модули), `query.get/rows/find/title/slice_last` - сўров тили устида параметрлар билан (`query_helpers.go`), decimal математика `decimal_math.go` | `businesslogic/stdlib_test.go`, `api/script_query_helpers_test.go` (SQLite + PostgreSQL) | 2026-12-07 |
| Signed artifact, Rollback (алмаштириш ва қайтариш) | DDIA | `internal/selfupdate` (ed25519 тавсиф, `<exe>.old`, эски нусха назоратчи); `api/update.go`, `launcher/update.go` | `internal/selfupdate/selfupdate_test.go` `TestWatchdog`, `TestSignVerify`; `api/update_test.go` `TestUpdateAPI` | 2026-12 |
| Backup verification (тиклаб текшириш), Off-site copy | DDIA | `storage/sqlite/verify_restore.go`, `autobackup` (Verify, Upload), `internal/s3put` | `storage/sqlite/verify_restore_test.go`, `api/backups_s3_test.go`, `internal/s3put/s3put_test.go` | 2026-12 |
| Test Fixture (Fresh Fixture), Service Stub (жараён ичидаги сервер) | xUnit Test Patterns, PoEAA | `irmoq test`: `internal/conftest` (ҳар тест - янги вақтинчалик SQLite база, `httptest` орқали ҳақиқий API) | `internal/conftest/conftest_test.go` `TestRun`, `TestSavdoConfigTests` | 2026-12 |
| Separated Presentation (ёрдам - маълумот, HTMLсиз чизиш) | PoEAA | `help/` - `metadata/help.go` (`reg.Help`, огоҳлантиришлар), `api/help.go` (рол бўйича), UI `mdNodes` | `metadata/help_test.go`, `api/help_test.go` `TestHelp_Savdo`, `TestConfigurator_Help` | 2026-12 |
| Gateway (номли ташқи манзил, калит созламада) | PoEAA | `app.yaml http_endpoints` -> `http.call` (`businesslogic/http_client.go`), манзил ва калит `api/httpendpoints.go` (`http_endpoint.<ном>` созламаси) | `api/httpendpoints_test.go` (2 база: калит скриптга ва жавобга тушмайди, йўналтириш йўқ) | 2026-12-08 |
| Gateway (кирувчи почта, парол созламада) | PoEAA | `app.yaml mailboxes` -> `mail.receive` (`businesslogic/mail.go`), POP3/IMAP `internal/mailrecv` (хат ўчирилмайди, IMAP BODY.PEEK), созлама `api/mailboxes.go` (`mailbox.<ном>`) | `internal/mailrecv/mailrecv_test.go` (сохта POP3/IMAP, TLS сертификати), `api/mailboxes_test.go` (2 база: парол жавобда йўқ) | 2026-12-18 |
| Command (тасдиқланадиган СИ амали), Service Layer орқали бажариш | PoEAA | `ai_tool` / `create_draft` -> `irmoq_settings ai_action/<id>` -> тасдиқ `internalCall` (`api/ai_actions.go`, `api/internal_call.go`) | `api/ai_actions_test.go` (2 база, роллар: бошқанинг амали тасдиқланмайди) | 2026-12-08 |
| Channel Adapter, Guaranteed Delivery (Telegram) | EIP | `api/telegram.go`: long polling -> ишлов / СИ; юбориш outbox орқали (`telegram:<бот>`, 429, 403 - блокланган) | `api/telegram_test.go` (сохта Bot API) | 2026-12-08 |
| Anonim telemetriya (opt-out, kunlik çeklov, xeşlangan ID) | - | `internal/telemetry`, `cmd/irmoq/telemetry.go`, server `tools/telemetry` | `internal/telemetry/telemetry_test.go`, `standalone/telemetry_guard_test.go` | 2026-12-12 |
| Anti-Corruption Layer (provayder adapteri), Plugin (qatlam paket) | DDD, PoEAA | `packages/fiscal` (neytral çek -> provayder formati), `post_external` (`api/external.go`), paketlar (`metadata/packages.go`) | `api/external_test.go`, `api/kassa_package_test.go`, `metadata/packages_test.go` | 2026-12-12 |

## Янги қатор қўшишда

- Паттерн номи китобдагидек (атамалар қўлланма билан бир хил).
- «Қаерда» - файл ёки функция, «Текширув» - тестнинг аниқ номи. Тести йўқ паттерн «бор» ҳисобланмайди.
- Йўқ ёки қисман бўлса - сабаби ва режадаги банд рақами.
