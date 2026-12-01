# IRMOQ: "Проведение" (Posting) Ядроси Архитектуравий Лойиҳаси

Ушбу ҳужжат Tengo, Go ва PostgreSQL экотизимида 1С-услубдаги "Проведение" (Ҳужжатларни ўтказиш ва регистрларни қайта ҳисоблаш) ядросини юқори юкланишга (High-Concurrency) ва минимал блокланишларга (Deadlocks) мослаб қуриш лойиҳасидир.

---

## 1. Доменли Модель (Domain Model)

Ҳаракатлар (Movements) **append-only** кўринишида бўлиб, ҳужжат қайта ўтказилганда (re-posted) ёки бекор қилинганда (reversed), аввалги ҳаракатлар ўчирилмайди. Бунинг ўрнига улар тизимда қолдирилиб, янги компенcация қилувчи (Сторно) ёки янгиланган ҳаракатлар қўшилади ва уларга `parent_movement_id` ёки `is_canceled` белгиси қўйилади.

### 1.1. PostgreSQL DDL
```sql
-- Hujjatlar jadvali
CREATE TABLE documents (
    id                  uuid PRIMARY KEY,
    doc_type            varchar(64) NOT NULL,
    posting_date        timestamptz NOT NULL,
    status              varchar(20) NOT NULL DEFAULT 'draft', -- 'draft', 'posted', 'reversed'
    tengo_script_ref    varchar(255) NOT NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now()
);

-- Registrlar ro'yxati (Metadata Engine uchun)
CREATE TABLE metadata_registers (
    id                  int PRIMARY KEY,
    name                varchar(128) UNIQUE NOT NULL,
    register_type       varchar(32) NOT NULL -- 'accumulation', 'accounting'
);

-- Harakatlar (Movements) - Append-Only Audit Trail
CREATE TABLE register_movements (
    id                  bigserial PRIMARY KEY,
    register_id         int NOT NULL REFERENCES metadata_registers(id),
    document_id         uuid NOT NULL REFERENCES documents(id),
    period              date NOT NULL,
    dimensions          jsonb NOT NULL, -- Masalan: {"warehouse_id": 1, "sku_id": 102}
    dim_hash            bytea NOT NULL,  -- md5(dimensions::text) indekslash uchun
    qty_delta           numeric(18, 4) NOT NULL DEFAULT 0,
    sum_delta           numeric(18, 4) NOT NULL DEFAULT 0,
    is_canceled         boolean NOT NULL DEFAULT false,
    created_at          timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_movements_query ON register_movements (register_id, dim_hash, period);
CREATE INDEX idx_movements_doc ON register_movements (document_id);
```

### 1.2. Go Structs
```go
package domain

import (
	"time"
	"github.com/google/uuid"
)

type DocumentStatus string

const (
	StatusDraft    DocumentStatus = "draft"
	StatusPosted   DocumentStatus = "posted"
	StatusReversed DocumentStatus = "reversed"
)

type Document struct {
	ID             uuid.UUID      `json:"id"`
	DocType        string         `json:"doc_type"`
	PostingDate    time.Time      `json:"posting_date"`
	Status         DocumentStatus `json:"status"`
	TengoScriptRef string         `json:"tengo_script_ref"`
	CreatedAt      time.Time      `json:"created_at"`
}

type Movement struct {
	ID         int64     `json:"id"`
	RegisterID int       `json:"register_id"`
	DocumentID uuid.UUID `json:"document_id"`
	Period     time.Time `json:"period"`
	Dimensions []byte    `json:"-"` // JSONB field
	DimHash    []byte    `json:"dim_hash"`
	QtyDelta   float64   `json:"qty_delta"`
	SumDelta   float64   `json:"sum_delta"`
	IsCanceled bool      `json:"is_canceled"`
}
```

---

## 2. Точка Актуальности (ТА) / Watermark Механизми

Ўтган санадаги ҳужжат таҳрирланганда, регистрларнинг қолдиқларини синхрон ҳисоблаш фойдаланувчини куттириб қўяди. Шунга кўра, биз `Watermark` механизмидан фойдаланамиз: ўзгариш бўлган кундан бошлаб сув чегараси (watermark) орқага сурилади ва тизим фойдаланувчига "eventual consistency" ёки "strict wait" режимида ишлашни конфигурация қилиш имконини беради.

### 2.1. PostgreSQL DDL
```sql
CREATE TABLE register_watermark (
    register_id      int NOT NULL REFERENCES metadata_registers(id),
    partition_key    text NOT NULL,   -- Masalan, ombor_id yoki 'global'
    actual_until     date NOT NULL,
    dirty_from       date,            -- NULL = toza (hamma ma'lumot dolzarb)
    updated_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (register_id, partition_key)
);
```

### 2.2. Go Имплементацияси (Watermark суриш)
```go
package watermark

import (
	"context"
	"time"
	"github.com/jackc/pgx/v5"
)

// InvalidateWatermark ўтган санадаги ҳужжат ўзгарганда watermark'ни орқага суради
func InvalidateWatermark(ctx context.Context, tx pgx.Tx, registerID int, partitionKey string, docDate time.Time) error {
	query := `
		INSERT INTO register_watermark (register_id, partition_key, actual_until, dirty_from, updated_at)
		VALUES ($1, $2, $3, $3, now())
		ON CONFLICT (register_id, partition_key) DO UPDATE
		SET dirty_from = LEAST(register_watermark.dirty_from, EXCLUDED.dirty_from),
		    updated_at = now();
	`
	_, err := tx.Exec(ctx, query, registerID, partitionKey, docDate.Format("2006-01-02"))
	return err
}
```

---

## 3. Динамик Splitting билан Жамланмалар (Totals)

Такрорланувчи қизғин қаторлар (hot-spot row lock) устидаги блокировкаларни камайтириш учун биз динамик split қатламини яратамиз. 

### 3.1. PostgreSQL DDL
```sql
CREATE TABLE register_totals (
    register_id   int NOT NULL,
    dim_hash      bytea NOT NULL,
    dimensions    jsonb NOT NULL,
    period        date NOT NULL,
    splitter      smallint NOT NULL, -- 0..N-1
    qty_delta     numeric(18, 4) NOT NULL DEFAULT 0,
    sum_delta     numeric(18, 4) NOT NULL DEFAULT 0,
    PRIMARY KEY (register_id, dim_hash, period, splitter)
);

CREATE TABLE register_splitter_config (
    register_id    int PRIMARY KEY REFERENCES metadata_registers(id),
    splitter_count smallint NOT NULL DEFAULT 4,
    last_scaled_at timestamptz NOT NULL DEFAULT now()
);
```

### 3.2. Автомасштаблаш алгоритми ва Ёзиш/Ўқиш формуласи
Агар сўнгги 1 дақиқа ичида регистрга ёзишда кутиш вақти (lock contention) ошса, Go ядроси `splitter_count`ни икки баравар оширади (максимал 64 гача).

```go
package totals

import (
	"context"
	"crypto/md5"
	"encoding/binary"
	"math/rand"
	"github.com/jackc/pgx/v5"
)

// GetSplitterNum ҳужжат UUID hashes асосида splitter сонини аниқлайди
func GetSplitterNum(docID []byte, splitterCount int16) int16 {
	hasher := md5.New()
	hasher.Write(docID)
	hash := hasher.Sum(nil)
	val := binary.BigEndian.Uint64(hash[:8])
	return int16(val % uint64(splitterCount))
}

// ScaleSplitters сўров кутиш кўрсаткичларига қараб splitter сонини оширади
func ScaleSplitters(ctx context.Context, db *pgx.Conn, registerID int, currentLockWaitMs int64) error {
	if currentLockWaitMs < 1000 { // 1 soniyadan kam bo'lsa scale qilish shart emas
		return nil
	}
	
	query := `
		UPDATE register_splitter_config
		SET splitter_count = LEAST(splitter_count * 2, 64),
		    last_scaled_at = now()
		WHERE register_id = $1 AND last_scaled_at < now() - interval '30 seconds';
	`
	_, err := db.Exec(ctx, query, registerID)
	return err
}
```

---

## 4. Явный Lock Set (Go Analog of 1C Managed Lock)

Deadlock'нинг олдини олишнинг ягона йўли — ресурсларни доим **детерминистик (муайян бир хил) тартибда** блоклашдир. Скрипт қайси калитларни ўзгартиришини Tengo ичидаги `touches()` декларацияси орқали олдиндан эълон қилади.

### 4.1. Lock олиш механизми
```go
package locks

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"github.com/jackc/pgx/v5"
)

type ResourceKey struct {
	RegisterID int
	DimHash    [16]byte
}

func AcquireLockSet(ctx context.Context, tx pgx.Tx, keys []ResourceKey) error {
	if len(keys) == 0 {
		return nil
	}

	// 1. DETERMINISTIK TARTIBLASH: Deadlock'larning oldini oladi
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].RegisterID != keys[j].RegisterID {
			return keys[i].RegisterID < keys[j].RegisterID
		}
		return bytes.Compare(keys[i].DimHash[:], keys[j].DimHash[:]) < 0
	})

	// 2. Advisory locks олиш
	for _, k := range keys {
		lockID := generateAdvisoryLockID(k.RegisterID, k.DimHash)
		// pg_advisory_xact_lock tranzaksiya tugagach avtomat ozod bo'ladi
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockID); err != nil {
			return fmt.Errorf("failed to acquire advisory lock for key: %v, err: %w", k, err)
		}
	}
	return nil
}

func generateAdvisoryLockID(registerID int, dimHash [16]byte) int64 {
	// md5 hash'ning birinchi 8 baytini olib, int64 ga o'tkazamiz
	var val int64
	buf := bytes.NewReader(dimHash[:8])
	binary.Read(buf, binary.BigEndian, &val)
	return val ^ int64(registerID)
}
```

---

## 5. Отложенное проведение (Chunking + Worker Pool)

Орқа фондаги жараёнлар `SKIP LOCKED` механизми орқали параллел ва бир-бирига халақит бермасдан ишлайди. Жараён кунлик бўлакларга (chunks) бўлиб бажарилади.

### 5.1. PostgreSQL DDL
```sql
CREATE TABLE posting_jobs (
    id            bigserial PRIMARY KEY,
    register_id   int NOT NULL REFERENCES metadata_registers(id),
    partition_key text NOT NULL,
    dirty_from    date NOT NULL,
    priority      smallint NOT NULL DEFAULT 100, -- 0 = энг юқори
    status        varchar(20) NOT NULL DEFAULT 'pending', -- 'pending', 'processing', 'completed', 'failed'
    last_error    text,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (register_id, partition_key)
);
```

### 5.2. Worker Ишлаш логикаси (SKIP LOCKED)
```go
package workers

import (
	"context"
	"database/sql"
	"log"
	"time"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostingWorkerPool struct {
	pool       *pgxpool.Pool
	numWorkers int
}

func (w *PostingWorkerPool) Start(ctx context.Context) {
	for i := 0; i < w.numWorkers; i++ {
		go w.worker(ctx)
	}
}

func (w *PostingWorkerPool) worker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
			err := w.processNextJob(ctx)
			if err != nil {
				time.Sleep(1 * time.Second) // xato bo'lganda biroz kutish
			}
		}
	}
}

func (w *PostingWorkerPool) processNextJob(ctx context.Context) error {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// SKIP LOCKED orqali bir vaqtda faqat bitta worker bitta job bilan band bo'ladi
	query := `
		SELECT id, register_id, partition_key, dirty_from 
		FROM posting_jobs
		WHERE status = 'pending'
		ORDER BY priority ASC, dirty_from ASC
		FOR UPDATE SKIP LOCKED
		LIMIT 1;
	`
	var jobID int64
	var regID int
	var partitionKey string
	var dirtyFrom time.Time

	err = tx.QueryRow(ctx, query).Scan(&jobID, &regID, &partitionKey, &dirtyFrom)
	if err != nil {
		return err // navbatda job yo'q
	}

	// Job holatini yangilash
	_, err = tx.Exec(ctx, "UPDATE posting_jobs SET status = 'processing', updated_at = now() WHERE id = $1", jobID)
	if err != nil {
		return err
	}
	
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// 1 kunlik chunklar bo'yicha qayta o'тказиш (Posting Engine execution)
	err = w.executeJobInChunks(ctx, regID, partitionKey, dirtyFrom)
	
	// Natijani saqlash
	finalStatus := "completed"
	var errMsg sql.NullString
	if err != nil {
		finalStatus = "failed"
		errMsg = sql.NullString{String: err.Error(), Valid: true}
		log.Printf("Job %d failed: %v", jobID, err)
	}

	_, _ = w.pool.Exec(ctx, `
		UPDATE posting_jobs 
		SET status = $2, last_error = $3, updated_at = now() 
		WHERE id = $1`, jobID, finalStatus, errMsg,
	)
	return nil
}

func (w *PostingWorkerPool) executeJobInChunks(ctx context.Context, regID int, partitionKey string, dirtyFrom time.Time) error {
	currentDate := dirtyFrom
	today := time.Now()

	for currentDate.Before(today) {
		// Har bir kunlik o'тказиш алоҳида tranzaksiyada бўлади
		err := w.processSingleDayChunk(ctx, regID, partitionKey, currentDate)
		if err != nil {
			return err
		}
		currentDate = currentDate.AddDate(0, 0, 1)
	}
	return nil
}

func (w *PostingWorkerPool) processSingleDayChunk(ctx context.Context, regID int, partitionKey string, day time.Time) error {
	// Chunk logic (Tengo execution + Bulk write)
	return nil
}
```

---

## 6. Bulk Write — COPY орқали Юклаш

Қаторма-қатор `INSERT` ва `UPDATE` қилиш 1С нинг энг катта техник муаммоларидан биридир. Биз транзакциядаги ўзгаришларни аввал хотирада тўплаймиз, сўнг **PostgreSQL COPY** орқали вақтинчалик (Staging) жадвалга тўкиб, асосий регистр жадвалига битта **UPSERT** сўрови орқали ёзамиз.

```go
package writer

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
)

type AccumMovement struct {
	RegisterID int
	DimHash    []byte
	Dimensions []byte
	Period     string
	Splitter   int16
	QtyDelta   float64
	SumDelta   float64
}

func BulkWriteTotals(ctx context.Context, tx pgx.Tx, movements []AccumMovement) error {
	if len(movements) == 0 {
		return nil
	}

	// 1. Staging jadvalini yaratish (har bir tranzaksiya uchun alohida)
	_, err := tx.Exec(ctx, `
		CREATE TEMP TABLE temp_register_totals_staging (
			register_id   int,
			dim_hash      bytea,
			dimensions    jsonb,
			period        date,
			splitter      smallint,
			qty_delta     numeric(18, 4),
			sum_delta     numeric(18, 4)
		) ON COMMIT DROP;
	`)
	if err != nil {
		return err
	}

	// 2. COPY orqali staging'ga tezkor yuklash
	var rows [][]any
	for _, m := range movements {
		rows = append(rows, []any{m.RegisterID, m.DimHash, m.Dimensions, m.Period, m.Splitter, m.QtyDelta, m.SumDelta})
	}

	_, err = tx.CopyFrom(ctx,
		pgx.Identifier{"temp_register_totals_staging"},
		[]string{"register_id", "dim_hash", "dimensions", "period", "splitter", "qty_delta", "sum_delta"},
		pgx.CopyFromRows(rows),
	)
	if err != nil {
		return fmt.Errorf("copy to staging failed: %w", err)
	}

	// 3. Staging'dan asosiy jadvalga UPSERT
	upsertQuery := `
		INSERT INTO register_totals (register_id, dim_hash, dimensions, period, splitter, qty_delta, sum_delta)
		SELECT register_id, dim_hash, dimensions, period, splitter, qty_delta, sum_delta
		FROM temp_register_totals_staging
		ON CONFLICT (register_id, dim_hash, period, splitter) DO UPDATE
		SET qty_delta = register_totals.qty_delta + EXCLUDED.qty_delta,
		    sum_delta = register_totals.sum_delta + EXCLUDED.sum_delta;
	`
	_, err = tx.Exec(ctx, upsertQuery)
	if err != nil {
		return fmt.Errorf("upsert from staging to main totals failed: %w", err)
	}

	return nil
}
```

---

## 7. Хатоларни Бошқариш ва Идемпотентлик (Error Handling & Retry)

### 7.1. Deadlock Retry бошлиғи
Deadlock (`40P01`) ёки Serialization Failure (`40001`) хатоларини автоматик равишда Retry қилиш ва унга Jitter (тасодифий миллисониялар) қўшиш орқали тизим барқарорлигини оширамиз:

```go
package retry

import (
	"context"
	"math/rand"
	"time"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
)

func ExecuteWithRetry(ctx context.Context, operation func() error) error {
	maxRetries := 5
	baseDelay := 50 * time.Millisecond

	for i := 0; i < maxRetries; i++ {
		err := operation()
		if err == nil {
			return nil
		}

		if pgErr, ok := err.(*pgconn.PgError); ok {
			// Deadlock yoki Serialization error bo'lganda retry qilamiz
			if pgErr.Code == pgerrcode.DeadlockDetected || pgErr.Code == pgerrcode.SerializationFailure {
				// Exponential backoff + Jitter
				jitter := time.Duration(rand.Intn(100)) * time.Millisecond
				delay := baseDelay*(1<<i) + jitter
				time.Sleep(delay)
				continue
			}
		}
		return err
	}
	return fmt.Errorf("max retries reached")
}
```

### 7.2. Идемпотентлик (Idempotency Key)
Агар ўтказиш жараёни ўртасида тизим ўчиб қолса ва қайта ишга тушса, қолдиқлар икки марта қўшилиб кетмаслиги учун ҳар бир `Posting Job` ва `Chunk` учун ўзининг уник идемпотентлик калити `(job_id, chunk_date)` бўлади ва `register_movements`га ёзишда `ON CONFLICT (document_id, register_id, period) DO NOTHING` орқали қайта ёзилиш олди олинади.

---

## 8. Кузатув (Observability & Metrics)

Тизимнинг реал вақтдаги ҳолатини Prometheus орқали назорат қилиш учун қуйидаги кўрсаткичларни йиғиш лозим:

1. **Watermark Lag (кунлар кесимида):** `register_watermark`даги `dirty_from` ва `actual_until` ўртасидаги фарқ. 1 соатдан ошса — Alert чиқади.
2. **Deadlock / Retry сонлари:** Нечта транзакция қайта ишга тушганини ҳисобловчи Counter.
3. **Chunk Processing Throughput:** Секундига нечта ҳужжат ёки chunk қайта ишланаётгани.
4. **Splitter Contention Ratio:** Қайси регистрларда lock кутиш вақти энг кўплиги.

---

## 9. Энг Муҳим Edge Case-лар Ечими

### 9.1. Иккита транзакция бир вақтда Splitter сонини ўзгартирмоқчи бўлса
> [!IMPORTANT]
> **Сценарий:** Бир вақтда икки хил worker битта регистрда кутиш вақти ошганини сезиб `ScaleSplitters`ни чақиради.
> 
> **Ечим:** `UPDATE register_splitter_config SET splitter_count = splitter_count * 2 WHERE last_scaled_at < now() - interval '30 seconds'` сўрови туфайли орадаги 30 сониялик фарқ қатъий назорат қилинади. Сўров ичидаги `LEAST(splitter_count * 2, 64)` чегараси эса splitter'ларни 64 дан кўп ошириб юбормайди ва транзакциялар бир-бирига таъсир қилмайди.

### 9.2. Қайта ишлаш (Job) кетаётган вақтда янги dirty flag кириб қолса
> [!WARNING]
> **Сценарий:** Background worker маълум бир регистрни `2026-08-01`дан бошлаб қайта ҳисобламоқда. Шу пайтда фойдаланувчи `2026-08-10` санаси билан янги ҳужжат киритиб, `dirty_from`ни ўзгартирди.
> 
> **Ечим:** Жобий вақтда янгилик киритилганда, watermark'ни янгилаш жараёни `dirty_from = LEAST(dirty_from, EXCLUDED.dirty_from)` ёрдамида бажарилгани боис, тизим орқага сурилган чегарани йўқотиб қўймайди. Шунингдек, worker ишини тугатгач, агар оралиқда янги `dirty` ҳолат келган бўлса, watermark'ни `NULL` қилмайди, балки янги `dirty_from` кўрсаткичини сақлаб қолади.
