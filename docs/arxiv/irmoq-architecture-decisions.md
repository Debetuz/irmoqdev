> **TARIXIY HUJJAT, KÖRSATMA EMAS.** Kod yozilişidan oldingi muhokama; WebAssembly, Vue va float64 haqidagi takliflar amaldagi qarorlarga
> zid. Hozirgi qarorlar: `CLAUDE.md` (muzlatilgan qarorlar), `AGENTS.md` (qoidalar), `docs/qarorlar_tarixi.md` (sabablari).

# IRMOQ — Архитектуравий Қарорлар (Master Decision Log)

> Бу ҳужжат — лойиҳа давомида қатъий келишилган, "музлатилган" қарорларни сақлайди. Янги муҳокама шу ерга қўшилиб борилади. Мақсад: битта ягона ҳақиқат манбаи, зиддиятсиз.

---

## 0. Умумий контекст

IRMOQ — 1С:Предприятиенинг 30 йиллик бизнес-мантиғини (Metadata, Итоги, Кетма-кетлик, Проведение, Боғланишлар дарахти) Go + Tengo + PostgreSQL/SQLite + AI Agent стекида амалга оширувчи платформа.

**MVP стратегияси (келишилган):**
- Фаза 1: фақат марказий PostgreSQL, Client-Server режим
- Фаза 2: SQLite (pure-Go, `modernc.org/sqlite`, Cgo-siz) — StorageEngine контракти ўзгармайди, фақат implementation қўшилади
- Distributed sync, WASM, Vector Search, Visual Scripting, Native Go Plugin — MVP’дан ТАШҚАРИДА, кейинги фазалар

---

## 1-ҚАВАТ: Фундамент (StorageEngine / Metadata Engine чегараси)

### 1.1. Асосий бўлиниш
- **Business Logic** ҳеч қачон SQL ёзмайди, ва PostgreSQL/SQLite фарқини билмайди.
- **Metadata Engine** — "нима ёзиш керак"ни билади (схема, валидация). SQL синтаксисини билмайди.
- **StorageEngine** — "қандай ёзиш керак"ни билади (SQL диалект, транзакция). Бизнес маънони билмайди.
- Иккиси орасидаги контракт — нейтрал `Record` / `Query` struct’лар орқали.

```go
type StorageEngine interface {
    Insert(ctx context.Context, rec Record) error
    Update(ctx context.Context, table, id string, fields map[string]any) error
    Find(ctx context.Context, q Query) ([]Record, error)
    BeginTx(ctx context.Context) (Transaction, error)
}
```

### 1.2. Хатолар — нейтрал турлар
DB’нинг хом хатоси ҳеч қачон юқорига узатилмайди, StorageEngine уни ўгиради:
```go
var (
    ErrDuplicate         = errors.New("record already exists")
    ErrNotFound          = errors.New("record not found")
    ErrStaleState        = errors.New("stale read — retry kerak")
    ErrInsufficientStock = errors.New("qoldiq yetarli emas — business xato, retry emas")
)
```

### 1.3. ID генерацияси
- **UUIDv7**, Metadata Engine томонидан, ёзишдан ОЛДИН, RAM’да яратилади (DB’нинг `RETURNING id`и кутилмайди).
- Сабаб: (1) Tengo’га ва tabular part’larga ID darhol beriladi; (2) time-sorted UUID — B-Tree index bloat’ни oldini oladi, bulk COPY bilan mos.

### 1.4. Транзакция чегараси ва Concurrency модели
- **Tengo script — транзакциядан ТАШҚАРИДА, соф хотирада** ишлайди (in-memory).
- Оқим:
  1. Go керакли қолдиқларни **prefetch** қилади (bitta bulk so'rov).
  2. Tengo shu snapshot asosida barcha movements’ни хотирада ҳисоблайди. Хато бўлса — DB’га умуман тегилмайди.
  3. Муваффақиятли бўлса — `BeginTx()` очилади, **қисқа микро-текширув** (masalan qoldiq hali ham yetarlimi) bajariladi, keyin **Bulk Insert/COPY** bilan darhol `Commit()`.
- **Optimistic + short Pessimistic** гибрид модел — 1С Managed Locks’ga mos.
- **Smart Retry:** `ErrStaleState` → butun Tengo bosqichidan qayta boshlash (retry loop). `ErrInsufficientStock` → darhol to'xtash, retry YO'Q (bu business xato, transient emas).
- **Deterministic Lock Ordering:** hujjat tegadigan barcha resurslar (`RegisterID + haqiqiy dim qiymatlaridan hash`) Go tomonida `sort.Slice` bilan qat'iy tartiblanib, keyin lock olinadi — deadlock ehtimoli nazariy nolga tushadi.
- FIFO/cost-layering kabi og'ir hisoblar — real-time emas, Background Sequence Worker orqali keyinroq to'g'irlanadi (faqat Quantity real-time nazorat qilinadi).

---

## 2-ҚАВАТ: In-Memory Metadata Schema

### 2.1. Struct’лар (тузатилган якуний версия)

```go
type DataType uint8
const (
    TypeUnknown DataType = iota
    TypeString
    TypeInt64
    TypeDecimal
    TypeBool
    TypeTimestamp
    TypeUUID
    TypeRef
)

type FieldDef struct {
    Name       string
    Type       DataType
    RefTarget  string        // xom: "Catalog.Items" — Linking bosqichida hal qilinadi
    resolved   any           // Linking'dan keyin: *CatalogDef yoki *DocumentDef pointer
    Length     int
    Precision  int
    Scale      int
    IsIndexed  bool
}

type CatalogDef struct {
    Name       string
    Attributes []FieldDef
    attrMap    map[string]FieldDef // O(1) lookup
}

type RegisterDef struct {
    Name               string
    Kind               string      // "Balance" / "Turnover"
    Dimensions         []FieldDef
    Resources          []FieldDef
    Attributes         []FieldDef
    LockDimensionOrder []string    // faqat TARTIB: ["warehouse_id","product_id"]
    dimMap             map[string]FieldDef
}

type DocumentDef struct {
    Name            string
    HeaderFields    []FieldDef
    TabularSections map[string][]FieldDef
    PostRegisters   []string
    TengoScript     string
    headerMap       map[string]FieldDef
    tableMaps       map[string]map[string]FieldDef
}

type SchemaRegistry struct {
    Version   string
    Documents map[string]*DocumentDef
    Registers map[string]*RegisterDef
    Catalogs  map[string]*CatalogDef
}
```

### 2.2. Юклаш — икки босқичли (Parse → Link)
1. **Parse:** барча YAML файллар ўқилади, объектлар (struct’lar) яратилади, лекин `RefTarget` ҳали хом string.
2. **Linking:** ҳар `FieldDef.RefTarget` тегишли `*CatalogDef`/`*DocumentDef` pointer’ига ҳал қилинади. Топилмаса — сервер **fail-fast** тарзда бошида йиқилади, runtime’да эмас.
3. Натижада рунтаймда `Ref(...)` бўйича ҳеч қандай string lookup йўқ — тўғридан-тўғри pointer dereference.

### 2.3. Immutability + Reload (AI Configurator учун)
- `SchemaRegistry`нинг ўзи — ҳар лаҳзада **immutable**, mutex-free ўқилади.
- Лекин уни ушлаб турувчи pointer — **`atomic.Pointer[SchemaRegistry]`** орқали алмаштирилиши мумкин.
- AI/admin schema ўзгартирганда: YAML’лар қайта тўлиқ parse+link қилинади → янги, тўлиқ иммутабл registry қурилади → **бир зумда atomic swap**. Эски сўровлар эски (ҳали valid) версия билан ишни тугатади, downtime йўқ.

---

## 3-ҚАВАТ: Business Logic ↔ Tengo Integration

### 3.1. Context Injection (Doc / PointInTime)
- Tengo sandbox бўлгани учун Go хотирасига тўғридан-тўғри кирмайди.
- **Lazy Wrapper** ёндашуви: Go struct’ни ўраб турувчи `tengo.Object` interface имплементацияси (`IndexGet` бор, `IndexSet` йўқ → табиий Read-Only).
- Катта tabular part’лар учун upfront copy йўқ — маълумот фақат сўралганда ўқилади.

### 3.2. Balance Reading — Prefetch + Snapshot
- Tengo ичида "жонли DB сўрови" ЙЎҚ.
- Go, script ишга тушишидан олдин, ҳужжатнинг барча item’ларидан керакли dimension’ларни чиқариб, **битта bulk so'rov** (`BatchGetBalances`) билан snapshot тайёрлайди.
- Tengo ичидаги `get_balance(...)` builtin — ҳақиқий DB’га эмас, шу тайёр snapshot’га (oddiy map lookup) мурожаат қилади.
- Snapshot’да йўқ калит сўралса — бу ХАТО (prefetch to'liq emasligini bildiradi), sokin fallback emas.

### 3.3. Movements Output — Builtin orqali yig'ish
- Script erkin `return` qilmaydi — har `movements.X.add_Y({...})` chaqiruvi builtin function, u DARHOL:
  1. Tengo Object’ni qat'iy tekshiradi (reflection'siz, aniq field extraction)
  2. Xato bo'lsa — aynan shu chaqiruvda, aniq manzil bilan qaytaradi
  3. To'g'ridan-to'g'ri qat'iy tipli Go slice’ga (`MovementCollector.Movements`) qo'shadi
- Natija — script tugagach, allaqachon tayyor Go slice, Tengo→Go konversiya keyinroq kerak emas, to'g'ridan-to'g'ri bulk COPY’ga uzatiladi.

---

## Ҳали очиқ, келишилмаган масалалар (навбатдаги муҳокама учун)

- Double-Entry Validator’нинг MovementCollector билан аниқ интеграцияси (Ledger-даражасида `RequireBalance`, валюта/энтити кесимида баланс)
- Chart of Accounts валидацияси (group/leaf, is_active, required subconto) — қайси қатламда (Metadata Engine ичидами, алоҳида pre-commit hook’ми)
- Sync/Distributed қатлам (Фаза 2’дан кейин, ҳали лойиҳаланмаган: unique-field коллизияси, negative stock, clock skew)
- RLS — марказда PostgreSQL RLS, лекин SQLite’да application-level filter кераклиги (ҳали имплементация қилинмаган)
- AI Tools contract’нинг якуний, версияланган JSON Schema’си (ҳозирча эркин рўйхат)

---

## Таклиф этилган кодлаш тартиби (пастдан юқорига)

1. `metadata` package: struct’лар + Schema Loader (Parse → Link) — алоҳида тест
2. `StorageEngine` interface + биринчи backend (SQLite, тезроқ итерация учун) — алоҳида тест
3. Tengo wrapper’лар (`TengoDocWrapper`, `MovementCollector`, prefetch snapshot) — mock snapshot билан тест
4. Orchestration: `PostDocument` (prefetch → Tengo → BeginTx → microCheck → commit, retry loop билан)
