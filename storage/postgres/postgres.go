package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Engine — storage.Engine kontraktining PostgreSQL implementatsiyasi.
//
// Engine o'zi metadata.SchemaRegistry'ni SAQLAMAYDI — sof CRUD, Record/Query
// orqali ishlaydi. Jadval nomlash konventsiyasi (CatalogTable, RegisterTable,
// ...) shu paket ichida bitta joyda (ddl.go) belgilangan, shuning uchun DDL
// bilan runtime yozish-o'qish har doim bir xil nomlash qoidasiga amal qiladi.
type Engine struct {
	db *sql.DB
	// conf — ConfigureTotals sozlamalari (jamlanma, audit, tarix): bitta atomik körsatkiç (tekşiruv M11, 2026-12-20) -
	// Konfigurator "▶" ularni işlayotgan server ustida almaştiradi; tranzaksiya oçilganda surat olinadi.
	conf atomic.Pointer[totalsConfig]
	// docLinksMu, docLinksOK — irmoq_doc_links jadvali bir marta yaratiladi (doclinks.go).
	docLinksMu sync.Mutex
	docLinksOK bool
	// outboxMu/outboxOK — irmoq_outbox jadvali (outbox.go, 2026-12-07).
	// callsMu/callsOK - telefon roboti jadvallari (calls.go, O148).
	callsMu  sync.Mutex
	callsOK  bool
	outboxMu sync.Mutex
	outboxOK bool
	// unpostLogMu/unpostLogOK — sys_unpost_log jadvali (unpostlog.go).
	unpostLogMu sync.Mutex
	unpostLogOK atomic.Bool
	// settingsMu/settingsOK — irmoq_settings jadvali bir marta yaratiladi (settings.go).
	settingsMu sync.Mutex
	settingsOK atomic.Bool
	// Birinçi murojaatda yaratiladigan xizmat jadvallari.
	attachTable, idemTable, eventsTable, versionsTable, changesTable storage.LazyTable
}

// Open — dsn bo'yicha ulanadi va tayyor Engine qaytaradi (Ping bilan
// tekshirilgan).
func Open(dsn string) (*Engine, error) {
	db, err := OpenDB(dsn)
	if err != nil {
		return nil, fmt.Errorf("postgres: ulanib bo'lmadi: %w", err)
	}
	configurePool(db)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("postgres: ping muvaffaqiyatsiz: %w", err)
	}
	return &Engine{db: db}, nil
}

// Pul standartlari (2026-10-01, OneBase "plan 111" tajribasi): database/sql'ning
// standart holati — cheksiz ochiq ulanish — yuklama ostida PostgreSQL'ning
// max_connections (standart 100) chegarasini yeb qo'yadi. IRMOQ_PG_MAX_CONNS
// bilan o'zgartiriladi.
const (
	defaultMaxOpenConns = 25
	defaultMaxIdleConns = 10
)

func configurePool(db *sql.DB) {
	open := defaultMaxOpenConns
	if v := os.Getenv("IRMOQ_PG_MAX_CONNS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			open = n
		}
	}
	idle := defaultMaxIdleConns
	if idle > open {
		idle = open
	}
	db.SetMaxOpenConns(open)
	db.SetMaxIdleConns(idle)
	db.SetConnMaxLifetime(30 * time.Minute)
	db.SetConnMaxIdleTime(5 * time.Minute)
}

// NewEngine — tayyor *sql.DB'ni o'raydi (testlar / umumiy pool uchun).
func NewEngine(db *sql.DB) *Engine { return &Engine{db: db} }

// Close — ulanish poolini yopadi.
func (e *Engine) Close() error { return e.db.Close() }

// DB — pastki *sql.DB'ga kirish (migratsiya/DDL ijrosi uchun; oddiy CRUD
// yo'lida ishlatilmaydi).
func (e *Engine) DB() *sql.DB { return e.db }

// ApplyDDL — GenerateDDL natijasidagi bayonotlarni KETMA-KET, BITTA
// tranzaksiyada bajaradi (hammasi yoki hech narsa).
func ApplyDDL(ctx context.Context, db *sql.DB, stmts []string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return translateError(err)
	}
	if err := ApplyDDLTx(ctx, tx, stmts); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// ApplyDDLTx - ApplyDDL çaqiruvçining tranzaksiyasida: yangi bazani örnatişda jadvallar boşlang'iç maʼlumot bilan birga
// saqlanadi (internal/appmigrate, Install).
func ApplyDDLTx(ctx context.Context, tx *sql.Tx, stmts []string) error {
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s); err != nil {
			return translateError(err)
		}
	}
	return nil
}

// isAppendOnly — jadval nomlash konventsiyasiga ko'ra Register /
// AccountingRegister jadvali ekanini aniqlaydi (qarang: ddl.go — bu
// jadvallarda ATAYLAB "active"/updated_at ustuni yo'q).
//
// 2026-09-14: `info_` (ma'lumot registri) ham — Update/DeleteWhere rad
// etiladi; periodik qator faqat Insert, noperiodik faqat Upsert orqali
// (qarang: info.go).
func isAppendOnly(table string) bool {
	return strings.HasPrefix(table, "register_") || strings.HasPrefix(table, "ledger_") || strings.HasPrefix(table, "info_") || strings.HasPrefix(table, "calc_") || strings.HasPrefix(table, "sys_")
}

// hasMovements - jamlanmasi böla oladigan jadval: registr harakatlari yoki provodkalar.
func hasMovements(table string) bool {
	return strings.HasPrefix(table, "register_") || strings.HasPrefix(table, "ledger_")
}

// ---------------------------------------------------------------------------
// Insert / BulkInsert
// ---------------------------------------------------------------------------

func (e *Engine) Insert(ctx context.Context, rec storage.Record) error {
	if hasMovements(rec.Table) || e.cfg().history.Touches(rec.Table) {
		// Harakat yoki tarixli obyekt: yozuv va jamlanma/versiya BIR tranzaksiyada (jamlanma bor-yöqligi yozuv qulfi bilan aniqlanadi).
		tx, err := e.BeginTx(ctx)
		if err != nil {
			return err
		}
		if err := tx.BulkInsert(ctx, rec.Table, []storage.Record{rec}); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		return tx.Commit(ctx)
	}
	cols, args := recordColumns(rec)
	placeholders := make([]string, len(args))
	for i := range args {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
	}
	q := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		rec.Table, strings.Join(cols, ", "), strings.Join(placeholders, ", "))
	_, err := e.db.ExecContext(ctx, q, args...)
	return writeError(err, rec.Table, rec)
}

// recordColumns — Record'ni "id" + saralangan Fields tartibida ustun/qiymat
// juftligiga yozadi. Saralash — SQL matnini deterministik qiladi (log/debug
// uchun qulay, prepared-statement keshlanishiga ham yordam beradi).
func recordColumns(rec storage.Record) ([]string, []any) {
	keys := make([]string, 0, len(rec.Fields))
	for k := range rec.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	cols := make([]string, 0, len(keys)+1)
	args := make([]any, 0, len(keys)+1)
	// rec.ID == "" — jadvalda umuman "id" ustuni yo'q degani (masalan hujjat
	// tabel qismi jadvallari — kompozit PRIMARY KEY (doc_id, line_no), sinтетик
	// id yo'q, qarang: ddl.go documentDDL va storage/types.go Record doc-izohi,
	// 2026-09-05 qarori). Bunday holda "id" ustuni umuman yozilmaydi.
	if rec.ID != "" {
		cols = append(cols, colID)
		args = append(args, rec.ID)
	}
	for _, k := range keys {
		cols = append(cols, pgColumnName(k))
		args = append(args, rec.Fields[k])
	}
	return cols, args
}

// ---------------------------------------------------------------------------
// Update
// ---------------------------------------------------------------------------

// execQuerier — e.db (*sql.DB) va t.tx (*sql.Tx) ikkalasi ham qondiradigan
// minimal interfeys (querier'ga o'xshab, lekin Exec/QueryRow bilan ham) —
// updateRecord/deleteWhere mantig'ini Engine (tranzaksiyasiz) va Tx (Document
// Lifecycle: posted=true belgilash, Unpost'da o'chirish — 2026-09-05 qarori)
// o'rtasida AYNAN bir xil SQL bilan qayta ishlatish uchun.
type execQuerier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (e *Engine) Update(ctx context.Context, table, id string, fields map[string]any, expectVersion int64) error {
	if e.cfg().history.Header(table) {
		// Tarixli obyekt: o'zgarish va versiya BIR tranzaksiyada.
		tx, err := e.BeginTx(ctx)
		if err != nil {
			return err
		}
		if err := tx.Update(ctx, table, id, fields, expectVersion); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		return tx.Commit(ctx)
	}
	return updateRecord(ctx, e.db, table, id, fields, expectVersion)
}

func updateRecord(ctx context.Context, conn execQuerier, table, id string, fields map[string]any, expectVersion int64) error {
	if isAppendOnly(table) {
		return storage.ErrAppendOnly
	}
	if len(fields) == 0 {
		return fmt.Errorf("postgres: Update: fields bo'sh")
	}
	if !storage.IsUUID(id) {
		return &storage.IDError{Value: id}
	}

	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	setParts := make([]string, 0, len(keys)+2)
	args := make([]any, 0, len(keys)+3)
	i := 1
	for _, k := range keys {
		setParts = append(setParts, fmt.Sprintf("%s = $%d", pgColumnName(k), i))
		args = append(args, fields[k])
		i++
	}
	setParts = append(setParts, colVersion+" = "+colVersion+" + 1", colUpdatedAt+" = now()")

	where := fmt.Sprintf("%s = $%d", colID, i)
	args = append(args, id)
	i++
	if expectVersion >= 0 {
		where += fmt.Sprintf(" AND %s = $%d", colVersion, i)
		args = append(args, expectVersion)
		i++
	}

	q := fmt.Sprintf("UPDATE %s SET %s WHERE %s", table, strings.Join(setParts, ", "), where)
	res, err := conn.ExecContext(ctx, q, args...)
	if err != nil {
		return writeError(err, table, storage.Record{Fields: fields})
	}
	n, err := res.RowsAffected()
	if err != nil {
		return translateError(err)
	}
	if n > 0 {
		return nil
	}

	// 0 qator o'zgardi: sabab id yo'qligi yoki (expectVersion berilgan bo'lsa)
	// version mos kelmasligi bo'lishi mumkin. Ikkalasini farqlash uchun
	// FAQAT xato yo'lida bitta qo'shimcha tekshiruv (muvaffaqiyatli yo'lda
	// qo'shimcha round-trip yo'q).
	var exists bool
	qerr := conn.QueryRowContext(ctx, fmt.Sprintf("SELECT true FROM %s WHERE %s = $1", table, colID), id).Scan(&exists)
	switch {
	case errors.Is(qerr, sql.ErrNoRows):
		return storage.ErrNotFound
	case qerr != nil:
		return translateError(qerr)
	case expectVersion >= 0:
		return storage.ErrStaleState
	default:
		return storage.ErrNotFound
	}
}

// ---------------------------------------------------------------------------
// Find
// ---------------------------------------------------------------------------

// buildWhere — storage.Condition ro'yxatini "col op $N AND ..." SQL bo'lagiga
// va mos argumentlar ro'yxatiga o'giradi (Find va DeleteWhere ikkalasi ham
// AYNAN shu mantiqni ishlatadi — 2026-09-05'da DeleteWhere qo'shilganda shu
// yerga chiqarildi, ikki nusxada saqlanmasin uchun).
func buildWhere(conds []storage.Condition) (string, []any, error) {
	return buildWhereAt(conds, 0)
}

// buildWhereAt — $N raqamlari base'dan boshlanadi (OpAnyOf ichki shartlari uchun).
func buildWhereAt(conds []storage.Condition, base int) (string, []any, error) {
	var where []string
	var args []any
	for _, c := range conds {
		i := base + len(args) + 1
		switch c.Op {
		case storage.OpContains:
			sv, ok := c.Value.(string)
			if !ok {
				return "", nil, fmt.Errorf("postgres: OpContains qiymati matn bo'lishi kerak")
			}
			where = append(where, fmt.Sprintf("strpos(lower(%s::text), lower($%d)) > 0", pgColumnName(c.Column), i))
			args = append(args, sv)
			continue
		case storage.OpChildContains:
			cc, ok := c.Value.(storage.ChildContains)
			if !ok || !plainIdent.MatchString(cc.Table) || !plainIdent.MatchString(cc.Key) || !plainIdent.MatchString(cc.Column) {
				return "", nil, fmt.Errorf("postgres: OpChildContains qiymati noto'g'ri")
			}
			match, arg := "strpos(lower(%s::text), lower($%d)) > 0", cc.Needle
			if cc.Member != "" {
				js, err := json.Marshal(map[string]string{cc.Member: cc.Needle})
				if err != nil {
					return "", nil, err
				}
				match, arg = "%s @> $%d::jsonb", string(js)
			}
			where = append(where, fmt.Sprintf("%s IN (SELECT %s FROM %s WHERE "+match+")", colID, cc.Key, cc.Table, pgColumnName(cc.Column), i))
			args = append(args, arg)
			continue
		case storage.OpJSONHas:
			kv, ok := c.Value.([2]any)
			key, isStr := kv[0].(string)
			if !ok || !isStr {
				return "", nil, fmt.Errorf("postgres: OpJSONHas qiymati [2]any{kalit, qiymat} bo'lishi kerak")
			}
			js, err := json.Marshal(map[string]any{key: kv[1]})
			if err != nil {
				return "", nil, err
			}
			where = append(where, fmt.Sprintf("%s @> $%d::jsonb", pgColumnName(c.Column), i))
			args = append(args, string(js))
			continue
		case storage.OpAnyOf:
			subs, ok := c.Value.([]storage.Condition)
			if !ok || len(subs) == 0 {
				return "", nil, fmt.Errorf("postgres: OpAnyOf qiymati bo'sh bo'lmagan []Condition bo'lishi kerak")
			}
			var parts []string
			for _, sc := range subs {
				sql, sargs, err := buildWhereAt([]storage.Condition{sc}, base+len(args))
				if err != nil {
					return "", nil, err
				}
				parts = append(parts, sql)
				args = append(args, sargs...)
			}
			where = append(where, "("+strings.Join(parts, " OR ")+")")
			continue
		case storage.OpNot:
			subs, ok := c.Value.([]storage.Condition)
			if !ok || len(subs) == 0 {
				return "", nil, fmt.Errorf("postgres: OpNot qiymati böş bölmagan []Condition bölişi kerak")
			}
			sql, sargs, err := buildWhereAt(subs, base+len(args))
			if err != nil {
				return "", nil, err
			}
			where = append(where, "(("+sql+") IS NOT TRUE)")
			args = append(args, sargs...)
			continue
		case storage.OpIsNull:
			where = append(where, pgColumnName(c.Column)+" IS NULL")
			continue
		case storage.OpInTree:
			tr, ok := c.Value.(storage.Tree)
			if !ok || !plainIdent.MatchString(tr.Table) || !plainIdent.MatchString(tr.Parent) {
				return "", nil, fmt.Errorf("postgres: OpInTree qiymati notögri")
			}
			args = append(args, pq.Array(tr.IDs))
			from := tr.Table
			if len(tr.Where) > 0 {
				sql, sargs, err := buildWhereAt(tr.Where, base+len(args))
				if err != nil {
					return "", nil, err
				}
				from, args = fmt.Sprintf("(SELECT id, %s FROM %s WHERE %s) v", tr.Parent, tr.Table, sql), append(args, sargs...)
			}
			// UNION takror qatorni tashlaydi: ota-bola halqasi bölsa ham sörov tugaydi.
			where = append(where, fmt.Sprintf("(%[1]s::text = ANY($%[2]d) OR %[1]s::text IN (WITH RECURSIVE t(id) AS (SELECT id FROM %[3]s WHERE id::text = ANY($%[2]d) "+
				"UNION SELECT c.id FROM (SELECT * FROM %[3]s) c JOIN t ON c.%[4]s = t.id) SELECT id::text FROM t))", pgColumnName(c.Column), i, from, tr.Parent))
			continue
		case storage.OpEq:
			where = append(where, fmt.Sprintf("%s = $%d", pgColumnName(c.Column), i))
		case storage.OpNeq:
			where = append(where, fmt.Sprintf("%s <> $%d", pgColumnName(c.Column), i))
		case storage.OpGt:
			where = append(where, fmt.Sprintf("%s > $%d", pgColumnName(c.Column), i))
		case storage.OpGte:
			where = append(where, fmt.Sprintf("%s >= $%d", pgColumnName(c.Column), i))
		case storage.OpLt:
			where = append(where, fmt.Sprintf("%s < $%d", pgColumnName(c.Column), i))
		case storage.OpLte:
			where = append(where, fmt.Sprintf("%s <= $%d", pgColumnName(c.Column), i))
		case storage.OpIn:
			// ::text — ustun uuid bo'lishi mumkin; qiymatlar matn massivi (lib/pq slice'ni o'zi o'tkazmaydi).
			where = append(where, fmt.Sprintf("%s::text = ANY($%d)", pgColumnName(c.Column), i))
			if ss, ok := c.Value.([]string); ok {
				args = append(args, pq.Array(ss))
				continue
			}
			if ns, ok := c.Value.([]int64); ok {
				ss := make([]string, len(ns))
				for j, n := range ns {
					ss[j] = strconv.FormatInt(n, 10)
				}
				args = append(args, pq.Array(ss))
				continue
			}
		default:
			return "", nil, fmt.Errorf("postgres: noma'lum Op: %v", c.Op)
		}
		args = append(args, c.Value)
	}
	return strings.Join(where, " AND "), args, nil
}

func (e *Engine) Find(ctx context.Context, q storage.Query) ([]storage.Record, error) {
	return e.findOn(ctx, e.db, q)
}

func (e *Engine) findOn(ctx context.Context, conn execQuerier, q storage.Query) ([]storage.Record, error) {
	if q.Limit < 0 || q.Offset < 0 {
		return nil, fmt.Errorf("postgres: Find: Limit/Offset manfiy bo'lishi mumkin emas (Limit=%d, Offset=%d)", q.Limit, q.Offset)
	}
	if q.Offset > 0 && len(q.OrderBy) == 0 {
		return nil, fmt.Errorf("postgres: Find: Offset OrderBy'siz berildi — tartibsiz so'rovda sahifa aniqlanmagan (qarang storage.Query doc-izohi)")
	}
	whereClause, args, err := buildWhere(q.Where)
	if err != nil {
		return nil, fmt.Errorf("postgres: Find: %w", err)
	}

	query := "SELECT * FROM " + q.Table
	if whereClause != "" {
		query += " WHERE " + whereClause
	}
	if len(q.OrderBy)+len(q.OrderKeys) > 0 {
		// Standart tartib (storage.OrderKey, B65): bo'sh qiymatlar oxirida.
		var cols []string
		for _, k := range q.OrderKeys {
			name := pgColumnName(k.Column)
			dir := ""
			if k.Desc != q.OrderDesc {
				dir = " DESC"
			}
			cols = append(cols, "("+name+" IS NULL OR "+name+"::text = '')", name+dir)
		}
		for _, c := range q.OrderBy {
			col := pgColumnName(c)
			if q.OrderDesc {
				col += " DESC"
			}
			cols = append(cols, col)
		}
		query += " ORDER BY " + strings.Join(cols, ", ")
	}
	if q.Limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", q.Limit)
	}
	if q.Offset > 0 {
		query += fmt.Sprintf(" OFFSET %d", q.Offset)
	}

	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		if err = translateError(err); nothingMatches(q.Where, err) {
			return nil, nil
		}
		return nil, err
	}
	defer rows.Close()

	recs, err := scanRecords(rows, q.Table)
	if err != nil {
		return nil, err
	}
	return recs, nil
}

// Count - q.Where shartiga mos qatorlar soni (B38). Limit/Offset/OrderBy e'tiborga olinmaydi.
func (e *Engine) Count(ctx context.Context, q storage.Query) (int64, error) {
	return e.countOn(ctx, e.db, q)
}

func (e *Engine) countOn(ctx context.Context, conn execQuerier, q storage.Query) (int64, error) {
	whereClause, args, err := buildWhere(q.Where)
	if err != nil {
		return 0, fmt.Errorf("postgres: Count: %w", err)
	}
	query := "SELECT COUNT(*) FROM " + q.Table
	if whereClause != "" {
		query += " WHERE " + whereClause
	}
	var n int64
	if err := conn.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		if err = translateError(err); nothingMatches(q.Where, err) {
			return 0, nil
		}
		return 0, err
	}
	return n, nil
}

// CountFlags - storage.FlagCounter.
func (e *Engine) CountFlags(ctx context.Context, q storage.Query, sets ...map[string]bool) ([]int64, error) {
	whereClause, args, err := buildWhere(q.Where)
	if err != nil {
		return nil, fmt.Errorf("postgres: CountFlags: %w", err)
	}
	list, err := storage.CountFlagsSQL("TRUE", "FALSE", sets)
	if err != nil {
		return nil, err
	}
	query := "SELECT " + list + " FROM " + q.Table
	if whereClause != "" {
		query += " WHERE " + whereClause
	}
	out := make([]int64, len(sets))
	dest := make([]any, len(sets))
	for i := range out {
		dest[i] = &out[i]
	}
	if err := e.db.QueryRowContext(ctx, query, args...).Scan(dest...); err != nil {
		if err = translateError(err); nothingMatches(q.Where, err) {
			return make([]int64, len(sets)), nil
		}
		return nil, err
	}
	return out, nil
}

// noSuchDim - o'lchov filtri (tenglik) qiymati UUID emas: bunday kalit bo'lishi mumkin emas, natija bo'sh (SQLite kabi).
func noSuchDim(filter map[string]any, err error) bool {
	var ie *storage.IDError
	if !errors.As(err, &ie) {
		return false
	}
	for _, v := range filter {
		if s, ok := v.(string); ok && s == ie.Value {
			return true
		}
	}
	return false
}

// nothingMatches - "ustun = <UUID bo'lmagan matn>" sharti: bunday qator bo'lishi mumkin emas, natija bo'sh (SQLite ham
// shunday javob beradi). Boshqa shartlarda (<>, OR) xato qoladi - u yerda bo'sh natija noto'g'ri bo'lardi.
func nothingMatches(where []storage.Condition, err error) bool {
	var ie *storage.IDError
	if !errors.As(err, &ie) {
		return false
	}
	for _, c := range where {
		if s, ok := c.Value.(string); ok && c.Op == storage.OpEq && s == ie.Value {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// DeleteWhere (2026-09-05 qarori — Document Lifecycle: Unpost va hujjat
// tabel qismini tahrirlashda eski qatorlarni almashtirish uchun)
// ---------------------------------------------------------------------------

// assertDeleteAllowed — Append-Only jadval (register_/ledger_) uchun
// DeleteWhere faqat "recorder_id" (va ixtiyoriy "recorder_type") tengligiga
// TORAYTIRILGAN bo'lishini majburlaydi (qarang: storage/types.go, Tx.
// DeleteWhere doc-izohi va CLAUDE.md "Unpost va Append-Only qoidasi",
// 2026-09-05). Bo'sh where — HAR QANDAY jadval uchun taqiqlanadi: butun
// jadvalni bitta chaqiruvda o'chirib yuborish ehtimoli xato bilan yuz
// bermasligi kerak.
func assertDeleteAllowed(table string, where []storage.Condition) error {
	if len(where) == 0 {
		return fmt.Errorf("postgres: DeleteWhere: where bo'sh — butun jadvalni o'chirish taqiqlangan")
	}
	if !isAppendOnly(table) {
		return nil
	}
	hasRecorderEq := false
	for _, c := range where {
		col := pgColumnName(c.Column)
		if col != colRecorderID && col != colRecorderType {
			return storage.ErrAppendOnly
		}
		if col == colRecorderID && c.Op == storage.OpEq {
			hasRecorderEq = true
		}
	}
	if !hasRecorderEq {
		return storage.ErrAppendOnly
	}
	return nil
}

func deleteWhere(ctx context.Context, conn execQuerier, table string, where []storage.Condition) (int64, error) {
	if err := assertDeleteAllowed(table, where); err != nil {
		return 0, err
	}
	clause, args, err := buildWhere(where)
	if err != nil {
		return 0, fmt.Errorf("postgres: DeleteWhere: %w", err)
	}
	q := "DELETE FROM " + table + " WHERE " + clause
	res, err := conn.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, translateError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, translateError(err)
	}
	return n, nil
}

func scanRecords(rows *sql.Rows, table string) ([]storage.Record, error) {
	cols, err := rows.Columns()
	if err != nil {
		return nil, translateError(err)
	}

	var out []storage.Record
	for rows.Next() {
		raw := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, translateError(err)
		}

		rec := storage.Record{Table: table, Fields: make(map[string]any, len(cols))}
		for i, c := range cols {
			v := normalizeScanned(raw[i])
			if c == colID {
				rec.ID, _ = v.(string)
				continue
			}
			rec.Fields[c] = v
		}
		out = append(out, rec)
	}
	return out, translateError(rows.Err())
}

// normalizeScanned — lib/pq matnga o'xshash tiplarni (NUMERIC, UUID, TEXT,
// JSONB) ko'pincha []byte sifatida qaytaradi (zero-copy skanerlashda);
// bu yerda barchasi string'ga aylantiriladi — decimal ustunlar uchun bu
// AYNAN kerakli xulq (aniq matn, float64 emas — qarang: storage.Balance).
//
// Vaqt (TIMESTAMPTZ) har doim UTC'ga keltiriladi (2026-09-19): lib/pq uni server/sessiya vaqt zonasida
// qaytaradi ("...+05:00"), SQLite backend esa UTC ("...Z") — ikkala backend API'da bir xil ko'rinishi va
// UI'ning "devor soati" (Z) mantiqi buzilmasligi uchun.
func normalizeScanned(v any) any {
	switch x := v.(type) {
	case []byte:
		return string(x)
	case time.Time:
		return x.UTC()
	}
	return v
}

// ---------------------------------------------------------------------------
// BatchGetBalances
// ---------------------------------------------------------------------------

func (e *Engine) BatchGetBalances(ctx context.Context, q storage.BalanceQuery) (map[string]storage.Balance, error) {
	out, err := e.batchGetBalancesOn(ctx, e.db, q)
	if keys, ok := possibleKeys(ctx, e.db, RegisterTable(q.Register), q.Keys, err); ok {
		q.Keys = keys
		return e.BatchGetBalances(ctx, q)
	}
	return out, err
}

func (e *Engine) batchGetBalancesOn(ctx context.Context, conn querier, q storage.BalanceQuery) (map[string]storage.Balance, error) {
	return steady(e, func(c *totalsConfig) (map[string]storage.Balance, error) {
		return batchGetBalances(ctx, conn, c.readTotals(RegisterTable(q.Register)), q)
	})
}

// possibleKeys - xato qiymati UUID emasligidan bo'lsa, shu qiymatli kalitlarsiz ro'yxat: bunday kalit bo'lishi mumkin
// emas, qolganlari o'qiladi (SQLite kabi). Har chaqiruvda kamida bitta kalit chiqadi, aks holda ok=false.
//
// Qiymat faqat UUID ustunlarida qidiriladi (turi jadvalning özidan, faqat xato bölganda söraladi): boşqa kalitning matn
// ölçovida ham şu yozuv bölişi mumkin, u esa töğri kalit.
func possibleKeys(ctx context.Context, q querier, table string, keys []storage.BalanceKey, err error) ([]storage.BalanceKey, bool) {
	var ie *storage.IDError
	if err == nil || !errors.As(err, &ie) || len(keys) == 0 {
		return nil, false
	}
	names := sortedMapKeys(keys[0].Dims)
	uuids, terr := uuidColumns(ctx, q, table, names)
	if terr != nil {
		return nil, false // turi nomaʼlum - asl xato qaytadi
	}
	out := make([]storage.BalanceKey, 0, len(keys))
	for _, k := range keys {
		bad := false
		for _, n := range uuids {
			s, ok := k.Dims[n].(string)
			bad = bad || ok && s == ie.Value
		}
		if !bad {
			out = append(out, k)
		}
	}
	return out, len(out) < len(keys)
}

// uuidColumns - names dan bazada UUID turidagilari.
func uuidColumns(ctx context.Context, q querier, table string, names []string) ([]string, error) {
	cols := make([]string, len(names))
	for i, n := range names {
		cols[i] = pgColumnName(n)
	}
	rows, err := q.QueryContext(ctx, fmt.Sprintf("SELECT %s FROM %s LIMIT 0", strings.Join(cols, ", "), table))
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, translateError(err)
	}
	var out []string
	for i, n := range names {
		if types[i].DatabaseTypeName() == "UUID" {
			out = append(out, n)
		}
	}
	return out, translateError(rows.Err())
}

// querier — e.db (*sql.DB) va t.tx (*sql.Tx) ikkalasi ham qondiradigan
// minimal interfeys. BatchGetBalances mantig'ini Engine (tranzaksiyasiz
// prefetch) va Tx (micro-check, qulflangandan keyin) o'rtasida AYNAN bir xil
// SQL bilan qayta ishlatish uchun (qarang: Tx.BatchGetBalances, doc.go'dagi
// "Deterministic Lock Ordering" bo'limi).
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// dimEq - ölçov ustuni bilan qiymat tengligi. nil (ixtiyoriy ölçov böş, bazada NULL) - "IS NULL": `col = NULL`
// hech qaçon rost bölmaydi (2026-12-19: qoldiq nol öqilardi, Unpost şarti keyingi harakatni körmasdi).
func dimEq(col string, v any, args *[]any) string {
	if v == nil {
		return col + " IS NULL"
	}
	*args = append(*args, v)
	return fmt.Sprintf("%s = $%d", col, len(*args))
}

func batchGetBalances(ctx context.Context, q querier, tt *pgTotals, bq storage.BalanceQuery) (map[string]storage.Balance, error) {
	if len(bq.Keys) == 0 {
		return map[string]storage.Balance{}, nil
	}
	if len(bq.Resources) == 0 {
		return nil, fmt.Errorf("postgres: BatchGetBalances: Resources bo'sh")
	}
	dimNames, dimCols, cond, args, err := keysCond(bq.Keys)
	if err != nil {
		return nil, err
	}
	resCols := make([]string, len(bq.Resources))
	for i, r := range bq.Resources {
		resCols[i] = pgColumnName(r)
	}
	plan := planBalance(tt, RegisterTable(bq.Register), dimCols, resCols, cond, args, bq.AsOf)

	rows, types, err := scanBalanceRows(ctx, q, balanceSQL(plan, dimCols, resCols, false, ""), plan.args, dimNames, bq.Resources, false)
	if err != nil {
		return nil, err
	}
	return storage.RegisterKeys{TimePrecision: timePrecision}.BalancesByKey(bq.Keys, rows, types), nil
}

// firstNegative - storage.Tx.FirstNegative: From paytidagi qoldiq va undan keyingi har lahzaning harakati ustida yig'iladigan
// summa; har kalitning birinçi manfiy qatori qaytadi. ORDER BY li oyna bir paytdagi qatorlarni özi birga qöşadi (RANGE).
func firstNegative(ctx context.Context, q querier, tt *pgTotals, nq storage.NegativeQuery) (map[string]storage.Balance, error) {
	if len(nq.Keys) == 0 {
		return map[string]storage.Balance{}, nil
	}
	dimNames, dimCols, cond, args, err := keysCond(nq.Keys)
	if err != nil {
		return nil, err
	}
	table, res, dims := RegisterTable(nq.Register), pgColumnName(nq.Resource), strings.Join(dimCols, ", ")
	plan := planBalance(tt, table, dimCols, []string{res}, cond, args, &nq.From)
	arg := func(t time.Time) string {
		plan.args = append(plan.args, t.Round(time.Microsecond))
		return fmt.Sprintf("$%d::timestamptz", len(plan.args))
	}
	from := arg(nq.From)
	later := fmt.Sprintf("%s AND %s > %s", cond, colPeriod, from)
	if nq.To != nil {
		later += fmt.Sprintf(" AND %s < %s", colPeriod, arg(*nq.To))
	}
	query := fmt.Sprintf(`SELECT %[1]s, %[2]s, %[3]s FROM (
	SELECT %[1]s, %[2]s, %[3]s, ROW_NUMBER() OVER (PARTITION BY %[1]s ORDER BY %[3]s) AS irmoq_n FROM (
		SELECT %[1]s, SUM(%[2]s) OVER (PARTITION BY %[1]s ORDER BY %[3]s) AS %[2]s, %[3]s FROM (
			SELECT %[1]s, %[2]s, %[4]s AS %[3]s FROM (%[5]s) o
			UNION ALL SELECT %[1]s, CASE WHEN %[6]s = 'receipt' THEN %[2]s ELSE -%[2]s END, %[3]s FROM %[7]s WHERE %[8]s) m) r
	WHERE %[2]s < 0) f WHERE irmoq_n = 1`,
		dims, res, colPeriod, from, balanceSQL(plan, dimCols, []string{res}, false, ""), colMovementKind, table, later)
	rows, types, err := scanBalanceRows(ctx, q, query, plan.args, dimNames, []string{nq.Resource}, true)
	if err != nil {
		return nil, err
	}
	return storage.RegisterKeys{TimePrecision: timePrecision}.BalancesByKey(nq.Keys, rows, types), nil
}

// keysCond - kalitlar röyxati böyiça şart: ölçov nomlari, ustunlari, şart matni va argumentlari.
func keysCond(keys []storage.BalanceKey) (dimNames, dimCols []string, cond string, args []any, err error) {
	dimNames = sortedMapKeys(keys[0].Dims)
	for _, k := range keys {
		if !sameKeySet(dimNames, k.Dims) {
			return nil, nil, "", nil, fmt.Errorf("postgres: qoldiq: barcha kalitlar bir xil o'lchov to'plamiga ega bo'lishi kerak")
		}
	}

	dimCols = make([]string, len(dimNames))
	for i, n := range dimNames {
		dimCols[i] = pgColumnName(n)
	}

	// Ixtiyoriy ölçov böş bölsa bazada NULL (2026-12-19): `(a, b) IN (...)` va `=` NULL bilan hech qaçon mos kelmaydi -
	// qoldiq nol öqilardi. Bunday kalit bor bölsa şart "(a = $1 AND b IS NULL) OR ..." körinişida quriladi; yöq bölsa
	// avvalgi (indeksga qulay) kortej körinişi qoladi.
	hasNil := false
	for _, k := range keys {
		for _, dn := range dimNames {
			if k.Dims[dn] == nil {
				hasNil = true
			}
		}
	}
	tuples := make([]string, len(keys))
	for ki, k := range keys {
		ph := make([]string, len(dimNames))
		for di, dn := range dimNames {
			if hasNil {
				ph[di] = dimEq(dimCols[di], k.Dims[dn], &args)
				continue
			}
			args = append(args, k.Dims[dn])
			ph[di] = fmt.Sprintf("$%d", len(args))
		}
		if hasNil {
			tuples[ki] = "(" + strings.Join(ph, " AND ") + ")"
		} else {
			tuples[ki] = "(" + strings.Join(ph, ", ") + ")"
		}
	}

	cond = fmt.Sprintf("(%s) IN (%s)", strings.Join(dimCols, ", "), strings.Join(tuples, ", "))
	if hasNil {
		cond = "(" + strings.Join(tuples, " OR ") + ")"
	}
	return dimNames, dimCols, cond, args, nil
}

// signedSumSQL — harakatlar jadvalidagi resursning yo'nalish bo'yicha ishoralangan
// yig'indisi: receipt = +, expense = − (2026-09-19). Qoldiqning YAGONA ta'rifi shu.
func signedSumSQL(col string) string {
	return fmt.Sprintf("SUM(CASE WHEN %s = 'receipt' THEN %s ELSE -%s END)", colMovementKind, col, col)
}

// balancePlan — qoldiq o'qish rejasi: qayerdan (harakatlar yoki jamlanma +
// dum), qanday shart bilan. Generator YAGONA (balanceSQL); reja faqat manbani
// tanlaydi: jamlanma bo'lmasa — harakatlar jadvali ("lyotda"), bo'lsa —
// jamlanma (allaqachon ishorali) yoki "oldingi oylar jamlanmasi UNION ALL oy
// dumi harakatlardan" (AsOf berilganda).
type balancePlan struct {
	from   string
	where  string
	signed bool // true: from — harakatlar jadvali (yo'nalish bo'yicha ishora kerak)
	args   []any
}

// planBalance — cond: tayyor shart (o'lchovlar bo'yicha, "$n" placeholder'lar
// bilan, args'ga mos), asOf — nil bo'lsa cheklovsiz.
func planBalance(tt *pgTotals, table string, dimCols, resCols []string, cond string, args []any, asOf *time.Time) balancePlan {
	if tt == nil {
		where := cond
		if asOf != nil {
			args = append(args, *asOf)
			w := fmt.Sprintf("%s <= $%d", colPeriod, len(args))
			if where != "" {
				where += " AND " + w
			} else {
				where = w
			}
		}
		return balancePlan{from: table, where: where, signed: true, args: args}
	}
	if asOf == nil {
		return balancePlan{from: tt.totalsTable, where: cond, signed: false, args: args}
	}
	// Oldingi oylar (jamlanmadan) + moment oyining "dumi" (harakatlardan).
	// Moment timestamptz aniqligiga (mikrosekund) yumaloqlanadi — bazadagi
	// solishtirish bilan bir xil bo'lishi uchun (oy kaliti shundan hisoblanadi).
	t := asOf.Round(time.Microsecond)
	asOf = &t
	args = append(args, storage.TotalsMonthKey(*asOf))
	mk := fmt.Sprintf("$%d", len(args))
	args = append(args, storage.TotalsMonthStart(*asOf))
	ms := fmt.Sprintf("$%d", len(args))
	args = append(args, *asOf)
	at := fmt.Sprintf("$%d", len(args))
	andCond := ""
	if cond != "" {
		andCond = " AND " + cond
	}
	priorSel := strings.Join(append(append([]string{}, dimCols...), resCols...), ", ")
	tailRes := make([]string, len(resCols))
	for i, c := range resCols {
		tailRes[i] = fmt.Sprintf("CASE WHEN %s = 'receipt' THEN %s ELSE -%s END AS %s", colMovementKind, c, c, c)
	}
	tailSel := strings.Join(append(append([]string{}, dimCols...), tailRes...), ", ")
	from := fmt.Sprintf("(SELECT %s FROM %s WHERE %s < %s%s UNION ALL SELECT %s FROM %s WHERE %s >= %s AND %s <= %s%s) u",
		priorSel, tt.totalsTable, totalsMonthCol, mk, andCond,
		tailSel, table, colPeriod, ms, colPeriod, at, andCond)
	return balancePlan{from: from, signed: false, args: args}
}

// balanceSQL — qoldiq generatori: BatchGetBalances ham, ListBalances ham shu
// funksiya orqali SQL quradi (loyiha qarori 2026-09-19: bitta generator -
// ikki yo'l ajralib ketmasligi uchun). tail — ORDER BY/LIMIT/OFFSET (bo'sh
// bo'lishi mumkin).
func balanceSQL(p balancePlan, dimCols, resCols []string, hideZero bool, tail string) string {
	agg := func(c string) string {
		if p.signed {
			return signedSumSQL(c)
		}
		return "SUM(" + c + ")"
	}
	sums := make([]string, len(resCols))
	var nonZero []string
	for i, c := range resCols {
		sums[i] = fmt.Sprintf("COALESCE(%s, 0) AS %s", agg(c), c)
		nonZero = append(nonZero, agg(c)+" <> 0")
	}
	sel := append(append([]string{}, dimCols...), sums...)
	q := fmt.Sprintf("SELECT %s FROM %s", strings.Join(sel, ", "), p.from)
	if p.where != "" {
		q += " WHERE " + p.where
	}
	if len(dimCols) > 0 {
		q += " GROUP BY " + strings.Join(dimCols, ", ")
	}
	if hideZero {
		q += " HAVING " + strings.Join(nonZero, " OR ")
	}
	return q + tail
}

// pgDimTypes - ölçov ustunining bazadagi turi -> metadata turi (kalit körinişi uçun kerak bölganlari).
var pgDimTypes = map[string]metadata.DataType{"UUID": metadata.TypeUUID, "TIMESTAMPTZ": metadata.TypeTimestamp}

// timePrecision - TIMESTAMPTZ aniqligi: mayda qismi yaxlitlanadi.
const timePrecision = time.Microsecond

// TimePrecision - qarang storage.Engine.
func (e *Engine) TimePrecision() time.Duration { return timePrecision }

// scanBalanceRows — balanceSQL natijasini o'qiydi (dims + resurslar matn). Ikkinçi natija - ölçov ustunlarining turi. at - oxirgi
// ustun payt (firstNegative).
func scanBalanceRows(ctx context.Context, q querier, query string, args []any, dimNames, resNames []string, at bool) ([]storage.BalanceRow, map[string]metadata.DataType, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, translateError(err)
	}
	defer rows.Close()
	cts, err := rows.ColumnTypes()
	if err != nil {
		return nil, nil, translateError(err)
	}
	types := make(map[string]metadata.DataType, len(dimNames))
	for i, n := range dimNames {
		types[n] = pgDimTypes[cts[i].DatabaseTypeName()]
	}

	var out []storage.BalanceRow
	for rows.Next() {
		raw := make([]any, len(dimNames)+len(resNames))
		ptrs := make([]any, len(raw))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		var moment time.Time
		if at {
			ptrs = append(ptrs, &moment)
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, nil, translateError(err)
		}
		dims := make(map[string]any, len(dimNames))
		for i, n := range dimNames {
			dims[n] = normalizeScanned(raw[i])
		}
		res := make(map[string]string, len(resNames))
		for i, r := range resNames {
			res[r] = fmt.Sprintf("%v", normalizeScanned(raw[len(dimNames)+i]))
		}
		out = append(out, storage.BalanceRow{Dims: dims, At: moment.UTC(), Resources: res})
	}
	return out, types, translateError(rows.Err())
}

// ListBalances — registr qoldiqlari o'lchov kalitlari bo'yicha sahifalab (qarang
// storage.ListBalancesQuery). Tartib — o'lchovlar (to'liq, barqaror sahifalash).
func (e *Engine) ListBalances(ctx context.Context, lq storage.ListBalancesQuery) ([]storage.BalanceRow, error) {
	return e.listBalancesOn(ctx, e.db, lq)
}

func (e *Engine) listBalancesOn(ctx context.Context, conn querier, lq storage.ListBalancesQuery) ([]storage.BalanceRow, error) {
	return steady(e, func(c *totalsConfig) ([]storage.BalanceRow, error) {
		return listBalances(ctx, conn, c.readTotals(RegisterTable(lq.Register)), lq)
	})
}

// ListBalances — storage.Tx: Engine.ListBalances bilan AYNAN bir xil SQL, USHBU
// tranzaksiya ichida (FIFO micro-check: qism-kalit bo'yicha partiyalar qulfdan
// keyin qayta o'qiladi).
func (t *pgTx) ListBalances(ctx context.Context, lq storage.ListBalancesQuery) ([]storage.BalanceRow, error) {
	return readIn(ctx, t.tx, riskyDims(lq.Filter), func() ([]storage.BalanceRow, error) {
		return t.e.listBalancesOn(ctx, t.tx, lq)
	})
}

func listBalances(ctx context.Context, q querier, tt *pgTotals, lq storage.ListBalancesQuery) ([]storage.BalanceRow, error) {
	if len(lq.Resources) == 0 {
		return nil, fmt.Errorf("postgres: ListBalances: Resources bo'sh")
	}
	if lq.Limit < 0 || lq.Offset < 0 {
		return nil, fmt.Errorf("postgres: ListBalances: Limit/Offset manfiy bo'lishi mumkin emas")
	}
	isDim := make(map[string]bool, len(lq.Dimensions))
	dimCols := make([]string, len(lq.Dimensions))
	for i, n := range lq.Dimensions {
		isDim[n] = true
		dimCols[i] = pgColumnName(n)
	}
	resCols := make([]string, len(lq.Resources))
	for i, r := range lq.Resources {
		resCols[i] = pgColumnName(r)
	}

	var args []any
	var conds []string
	for _, n := range sortedMapKeys(lq.Filter) {
		if !isDim[n] {
			return nil, fmt.Errorf("postgres: ListBalances: filtr %q registr o'lchovi emas", n)
		}
		conds = append(conds, dimEq(pgColumnName(n), lq.Filter[n], &args))
	}
	table := RegisterTable(lq.Register)
	plan := planBalance(totalsForList(tt, lq.AsOf, lq.Limit), table, dimCols, resCols, strings.Join(conds, " AND "), args, lq.AsOf)
	tail := ""
	if len(dimCols) > 0 {
		tail = " ORDER BY " + strings.Join(dimCols, ", ")
	}
	if lq.Limit > 0 {
		tail += fmt.Sprintf(" LIMIT %d", lq.Limit)
	}
	if lq.Offset > 0 {
		tail += fmt.Sprintf(" OFFSET %d", lq.Offset)
	}
	out, _, err := scanBalanceRows(ctx, q, balanceSQL(plan, dimCols, resCols, lq.HideZero, tail), plan.args, lq.Dimensions, lq.Resources, false)
	if err != nil && noSuchDim(lq.Filter, err) {
		return nil, nil
	}
	return out, err
}

// ---------------------------------------------------------------------------
// BatchGetLedgerBalances
// ---------------------------------------------------------------------------

func sortedMapKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sameKeySet(names []string, m map[string]any) bool {
	if len(names) != len(m) {
		return false
	}
	for _, n := range names {
		if _, ok := m[n]; !ok {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Transaction
// ---------------------------------------------------------------------------

// readCommitted - bazaning default_transaction_isolation sozlamasi boşqa bölsa ham: qulfdan keyingi öqiş boşqalar Commit
// qilganini körişi şart (qoldiq tekşiruvi, posting.VerifyEntrySides, checkMarkedEntries). Yangi sörov ketmaydi - BEGIN matnida.
var readCommitted = &sql.TxOptions{Isolation: sql.LevelReadCommitted}

func (e *Engine) BeginTx(ctx context.Context) (storage.Tx, error) {
	if e.cfg().history.Versioned() {
		if err := e.ensureVersions(ctx); err != nil {
			return nil, err
		}
	}
	if e.cfg().history.Exchange() {
		if err := e.ensureChanges(ctx); err != nil {
			return nil, err
		}
	}
	tx, err := e.db.BeginTx(ctx, readCommitted)
	if err != nil {
		return nil, translateError(err)
	}
	return &pgTx{tx: tx, e: e, hist: storage.NewHistoryDirty(e.cfg().history)}, nil
}

// pgTx - jamlanma sozlamasi tranzaksiya boşida ESLAB QOLINMAYDI (2027-01-01): Konfigurator "▶" uni oçiq tranzaksiya
// ustida almaştiradi. Har öqiş joriy sozlama bilan, har yoziş esa harakat jadvalining qulfidan keyingi sozlama bilan.
type pgTx struct {
	tx *sql.Tx
	e  *Engine
	// hist — shu tranzaksiyada o'zgargan tarixli obyektlar (Commit'dan oldin versiya yoziladi).
	hist *storage.HistoryDirty
}

// BatchGetBalances — storage.Tx kontraktini qondiradi: Engine.BatchGetBalances
// bilan AYNAN bir xil SQL (batchGetBalances), lekin USHBU tranzaksiya (t.tx)
// ichida — natija boshqa, hali Commit qilinmagan tranzaksiyalarni HISOBGA
// OLMAYDI (PostgreSQL standart READ COMMITTED), shu bilan birga Lock() orqali
// olingan qulflar tufayli BOSHQA tranzaksiyalar xuddi shu kalitlar ustida
// parallel yozishdan to'xtatiladi — micro-check shu ikkovining birgalikdagi
// natijasi.
// BatchGetLedgerBalances — storage.Tx: Engine'dagi bilan bir xil SQL, USHBU tranzaksiya ichida.
func (t *pgTx) BatchGetLedgerBalances(ctx context.Context, q storage.LedgerBalanceQuery) (map[string]storage.LedgerBalance, error) {
	return t.e.batchGetLedgerBalancesOn(ctx, t.tx, q)
}

func (t *pgTx) BatchGetBalances(ctx context.Context, q storage.BalanceQuery) (map[string]storage.Balance, error) {
	return readKeys(ctx, t.tx, RegisterTable(q.Register), q.Keys, map[string]storage.Balance{}, func(keys []storage.BalanceKey) (map[string]storage.Balance, error) {
		q.Keys = keys
		return t.e.batchGetBalancesOn(ctx, t.tx, q)
	})
}

func (t *pgTx) FirstNegative(ctx context.Context, q storage.NegativeQuery) (map[string]storage.Balance, error) {
	return readKeys(ctx, t.tx, RegisterTable(q.Register), q.Keys, map[string]storage.Balance{}, func(keys []storage.BalanceKey) (map[string]storage.Balance, error) {
		q.Keys = keys
		return steady(t.e, func(c *totalsConfig) (map[string]storage.Balance, error) {
			return firstNegative(ctx, t.tx, c.readTotals(RegisterTable(q.Register)), q)
		})
	})
}

// Lock — storage.Tx kontraktini qondiradi (qarang: storage/types.go, Tx.Lock
// doc-izohi — nega klassik "SELECT ... FOR UPDATE" emas). Har bir kalit
// "Register|BalanceKey.Hash()" matniga aylantiriladi, keyin BARCHA kalitlar
// ALIFBO tartibida saralanadi (Deterministic Lock Ordering — ikkita
// tranzaksiya bir xil kalitlar to'plamini teskari tartibda so'rasa ham,
// ikkalasi ham BIR XIL tartibda qulflashga urinadi, demak deadlock jismonan
// bo'lmaydi), so'ng har biri uchun `pg_advisory_xact_lock` chaqiriladi —
// bu tranzaksiya doirasida ishlaydi (xact-scoped) va Commit()/Rollback()da
// AVTOMATIK bo'shaydi (qarang: PostgreSQL docs, 9.27.10-bo'lim).
//
// Bir xil kalit ro'yxatda bir necha marta uchrasa (masalan bir nechta
// tabel qatori bir xil ombor+tovarga tegishli bo'lsa), oldin dedup qilinadi —
// pg_advisory_xact_lock o'zi ham reentrant (bir xil sessiya ichida qayta
// so'ralsa hisoblagich orttiradi), lekin ortiqcha round-trip'dan qochish
// uchun bu yerda oldindan bitta so'rovga tushiriladi.
func (t *pgTx) Lock(ctx context.Context, keys []storage.LockKey) error {
	if len(keys) == 0 {
		return nil
	}

	seen := make(map[string]bool, len(keys))
	ids := make([]string, 0, len(keys))
	for _, k := range keys {
		id := k.Register + "|" + k.Key.Hash()
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)

	for _, id := range ids {
		if _, err := t.tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", advisoryLockKey(id)); err != nil {
			return translateError(err)
		}
	}
	return nil
}

// advisoryLockKey — "Register|BalanceKey.Hash()" matnini pg_advisory_xact_lock
// kutgan 64-bitli butun songa deterministik aylantiradi (FNV-1a 64). Nazariy
// (amalda ehtimoli yo'qqa yaqin) xash to'qnashuvi — ikki turli kalit bir xil
// qulfga tushib qolishi — bor, lekin bu FAQAT ortiqcha (zararsiz) kutishga
// olib keladi, hech qachon noto'g'ri natijaga emas (qulf faqat tranzaksiyalar
// orasidagi navbatni belgilaydi, ma'lumotning o'zini emas).
func advisoryLockKey(id string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(id))
	return int64(h.Sum64())
}

// BulkInsert — PostgreSQL COPY protokoli orqali (§1.4: "Bulk Insert/COPY
// bilan darhol Commit()"). Barcha recs bitta jadvalga tegishli deb
// qabul qilinadi (chaqiruvchi shuni kafolatlaydi).
func (t *pgTx) BulkInsert(ctx context.Context, table string, recs []storage.Record) error {
	if len(recs) == 0 {
		return nil
	}

	// Ustunlar to'plami BIRINCHI yozuvdan olinadi; qolganlari xuddi shu
	// to'plamga ega bo'lishi shart (COPY — qat'iy ustunli protokol).
	//
	// hasID == false — jadvalda "id" ustuni umuman yo'q (hujjat tabel qismi
	// jadvallari, kompozit PRIMARY KEY (doc_id, line_no) — qarang: ddl.go
	// documentDDL, 2026-09-05 qarori). Barcha recs BIR XIL holatda bo'lishi
	// shart (chaqiruvchi kafolatlaydi — himoyaviy tekshiruv pastda).
	hasID := recs[0].ID != ""
	cols := make([]string, 0, len(recs[0].Fields)+1)
	if hasID {
		cols = append(cols, colID)
	}
	fieldNames := sortedMapKeysAny(recs[0].Fields)
	cols = append(cols, mapStrings(fieldNames, pgColumnName)...)

	stmt, err := t.tx.PrepareContext(ctx, pq.CopyIn(table, cols...))
	if err != nil {
		return translateError(err)
	}
	defer stmt.Close()

	for _, r := range recs {
		if (r.ID != "") != hasID {
			return fmt.Errorf("postgres: BulkInsert: %q jadvalida barcha yozuvlar bir xil holatda (id bor/yo'q) bo'lishi shart", table)
		}
		// SQLite bilan bir xil himoya (2026-12-27 sinovi): ustunlar birinçi yozuvdan olinadi - boşqa yozuvda ortiqça
		// maydon bölsa uning qiymati jim tuşib qolardi, yetişmasa NULL yozilardi.
		if len(r.Fields) != len(fieldNames) {
			return fmt.Errorf("postgres: BulkInsert: %q jadvaliga yozishda barcha yozuvlar bir xil ustunlar to'plamiga ega bo'lishi shart", table)
		}
		row := make([]any, 0, len(cols))
		if hasID {
			row = append(row, r.ID)
		}
		for _, fn := range fieldNames {
			v, ok := r.Fields[fn]
			if !ok {
				return fmt.Errorf("postgres: BulkInsert: %q jadvaliga yozishda barcha yozuvlar bir xil ustunlar to'plamiga ega bo'lishi shart (%q yo'q)", table, fn)
			}
			row = append(row, v)
		}
		if _, err := stmt.ExecContext(ctx, row...); err != nil {
			return writeError(err, table, recs...)
		}
	}
	if _, err := stmt.ExecContext(ctx); err != nil {
		return writeError(err, table, recs...)
	}
	t.hist.OnInsert(table, recs)
	// COPY jadval qulfini (ROW EXCLUSIVE) oldi. Jamlanma harakatlar bilan BIR tranzaksiyada (delta).
	w, behind := t.e.cfg().writer(table)
	if behind != "" {
		return t.markBehind(ctx, behind)
	}
	if w != nil {
		return w.applyRecords(ctx, t.tx, recs, +1)
	}
	return nil
}

// Update — storage.Tx kontraktini qondiradi (qarang: storage/types.go, Tx.
// Update doc-izohi — 2026-09-05 qarori, `document` paketi UNPOST/Post
// integratsiyasi uchun). Engine.Update bilan AYNAN bir xil mantiq
// (updateRecord), lekin USHBU tranzaksiya (t.tx) ichida.
func (t *pgTx) Update(ctx context.Context, table, id string, fields map[string]any, expectVersion int64) error {
	if err := updateRecord(ctx, t.tx, table, id, fields, expectVersion); err != nil {
		return err
	}
	t.hist.OnUpdate(table, id)
	return nil
}

// DeleteWhere — storage.Tx kontraktini qondiradi (qarang: storage/types.go,
// Tx.DeleteWhere doc-izohi — Append-Only jadvallar uchun recorder_id
// cheklovi shu yerda, deleteWhere/assertDeleteAllowed orqali, MAJBURIY
// tekshiriladi).
func (t *pgTx) DeleteWhere(ctx context.Context, table string, where []storage.Condition) (int64, error) {
	t.hist.OnDelete(table, where)
	if hasMovements(table) {
		if err := assertDeleteAllowed(table, where); err != nil {
			return 0, err
		}
		if _, err := t.tx.ExecContext(ctx, "LOCK TABLE "+table+" IN ROW EXCLUSIVE MODE"); err != nil {
			return 0, translateError(err)
		}
		w, behind := t.e.cfg().writer(table)
		if behind != "" {
			if err := t.markBehind(ctx, behind); err != nil {
				return 0, err
			}
		}
		if w != nil {
			return deleteWithTotals(ctx, t.tx, w, table, where)
		}
	}
	return deleteWhere(ctx, t.tx, table, where)
}

// HasLaterMovement — storage.Tx kontraktini qondiradi (qarang:
// storage/types.go, Tx.HasLaterMovement doc-izohi — Unpost xavfsizlik
// sharti, 2026-09-05 qarori). Har bir tekshiruv UCHUN ALOHIDA
// "SELECT EXISTS(...)" so'rovi — hujjat odatda ozgina aniq (registr, kalit)
// kombinatsiyasiga harakat yozadi, shuning uchun N ta kichik so'rov N marta
// katta bulk so'rovni to'g'ri yozishdan (masalan turli registrlar aralash
// bo'lganda) SODDAROQ va tekshirish OSONROQ — to'g'rilik tezlikdan ustun
// qo'yilgan (qarang: AGENTS.md, "мукаммалроқ ечим" tamoyili).
func (t *pgTx) HasLaterMovement(ctx context.Context, checks []storage.LaterMovementCheck) ([]storage.LaterMovement, error) {
	out := make([]storage.LaterMovement, len(checks))
	for i, c := range checks {
		table := RegisterTable(c.Register)
		dimNames := sortedMapKeys(c.Key.Dims)

		var conds []string
		var args []any
		for _, n := range dimNames {
			conds = append(conds, dimEq(pgColumnName(n), c.Key.Dims[n], &args))
		}
		args = append(args, c.ExcludeRecorderID)
		conds = append(conds, fmt.Sprintf("%s <> $%d", colRecorderID, len(args)))
		args = append(args, c.AfterPeriod)
		if c.AfterID != "" {
			args = append(args, c.AfterID)
			conds = append(conds, fmt.Sprintf("(%s > $%d OR (%s = $%d AND id > $%d))", colPeriod, len(args)-1, colPeriod, len(args)-1, len(args)))
		} else {
			conds = append(conds, fmt.Sprintf("%s > $%d", colPeriod, len(args)))
		}
		if c.ExpenseOnly {
			conds = append(conds, colMovementKind+" = 'expense'")
		}

		// LIMIT 1 + recorder_id'ning o'zi qaytariladi (EXISTS emas) — chaqiruvchi
		// (masalan document.Unpost) "avval ANIQ QAYSI hujjatni bekor qilish
		// kerak" deb aniq xato bera olishi uchun (2026-09-05 qarori).
		q := fmt.Sprintf("SELECT %s FROM %s WHERE %s LIMIT 1", colRecorderID, table, strings.Join(conds, " AND "))
		var blockingID string
		err := t.tx.QueryRowContext(ctx, q, args...).Scan(&blockingID)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			out[i] = storage.LaterMovement{Found: false}
		case err != nil:
			return nil, fmt.Errorf("postgres: HasLaterMovement (registr %q): %w", c.Register, translateError(err))
		default:
			out[i] = storage.LaterMovement{Found: true, BlockingRecorderID: blockingID}
		}
	}
	return out, nil
}

// HasLaterLedgerEntry — HasLaterMovement'ning ledger_* (AccountingRegister)
// jadvallari uchun tengdoshi (Bosqich B, 2026-09-05). Ledger jadvalining
// ASIMMETRIK tuzilishi sabab: bitta qator IKKI hisobga (debit_account VA
// credit_account, har biri o'z subconto'si — subconto_dt/subconto_ct —
// bilan) tegishli, shuning uchun "shu hisobga tegdimi" sharti
// `(debit_account = ? AND subconto_dt = ?) OR (credit_account = ? AND
// subconto_ct = ?)` shaklida — HasLaterMovement'dagi kabi oddiy
// dimension-ustun tengligi YETARLI EMAS.
//
// Subconto tengligi PostgreSQL JSONB `=` operatori orqali — bu STRUKTURAVIY
// solishtirish (kalit tartibi/probellar ahamiyatsiz), shuning uchun Go
// tomonidagi JSON seriализация tartibi bazadagi saqlangan qiymat bilan
// so'z-so'zga bir xil bo'lishi shart EMAS.
func (t *pgTx) HasLaterLedgerEntry(ctx context.Context, checks []storage.LaterLedgerEntryCheck) ([]storage.LaterMovement, error) {
	out := make([]storage.LaterMovement, len(checks))
	for i, c := range checks {
		table := LedgerTable(c.Ledger)

		subconto := c.Subconto
		if subconto == nil {
			subconto = map[string]string{}
		}
		subJSON, err := json.Marshal(subconto)
		if err != nil {
			return nil, fmt.Errorf("postgres: HasLaterLedgerEntry (ledger %q): subconto seriализация xatosi: %w", c.Ledger, err)
		}

		later := fmt.Sprintf("%s > $4", colPeriod)
		qargs := []any{c.Account, string(subJSON), c.ExcludeRecorderID, c.AfterPeriod}
		if c.AfterID != "" {
			later = fmt.Sprintf("(%s > $4 OR (%s = $4 AND id > $5))", colPeriod, colPeriod)
			qargs = append(qargs, c.AfterID)
		}
		q := fmt.Sprintf(
			`SELECT %s FROM %s WHERE ((debit_account = $1 AND subconto_dt = $2::jsonb) OR (credit_account = $1 AND subconto_ct = $2::jsonb)) AND %s <> $3 AND %s LIMIT 1`,
			colRecorderID, table, colRecorderID, later,
		)
		var blockingID string
		err = t.tx.QueryRowContext(ctx, q, qargs...).Scan(&blockingID)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			out[i] = storage.LaterMovement{Found: false}
		case err != nil:
			return nil, fmt.Errorf("postgres: HasLaterLedgerEntry (ledger %q): %w", c.Ledger, translateError(err))
		default:
			out[i] = storage.LaterMovement{Found: true, BlockingRecorderID: blockingID}
		}
	}
	return out, nil
}

// NextNumber — hujjat raqami hisoblagichi (2026-09-17). UPSERT + RETURNING
// bitta operatorda: qator yo'q bo'lsa 1 bilan yaratiladi, bor bo'lsa bittaga
// oshiriladi va YANGI qiymat qaytadi. Qator shu tranzaksiya oxirigacha
// qulflanadi (ON CONFLICT DO UPDATE qatorni yozadi) — parallel ikkinchi
// chaqiruv kutadi va keyingi raqamni oladi.
func (t *pgTx) NextNumber(ctx context.Context, docType, periodKey string) (int64, error) {
	const q = `INSERT INTO ` + docNumberTable + ` (doc_type, period_key, last_no)
VALUES ($1, $2, 1)
ON CONFLICT (doc_type, period_key) DO UPDATE SET last_no = ` + docNumberTable + `.last_no + 1
RETURNING last_no`
	var n int64
	if err := t.tx.QueryRowContext(ctx, q, docType, periodKey).Scan(&n); err != nil {
		return 0, fmt.Errorf("postgres: NextNumber (%s/%s): %w", docType, periodKey, translateError(err))
	}
	return n, nil
}

// RaiseNumber - storage.NumberRaiser.
func (t *pgTx) RaiseNumber(ctx context.Context, docType, periodKey string, last int64) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO `+docNumberTable+` (doc_type, period_key, last_no) VALUES ($1, $2, $3)
ON CONFLICT (doc_type, period_key) DO UPDATE SET last_no = GREATEST(`+docNumberTable+`.last_no, excluded.last_no)`, docType, periodKey, last)
	if err != nil {
		return fmt.Errorf("postgres: RaiseNumber (%s/%s): %w", docType, periodKey, translateError(err))
	}
	return nil
}

func (t *pgTx) Commit(ctx context.Context) error {
	if t.e != nil {
		if err := t.e.writeVersions(ctx, t.tx, t.hist); err != nil {
			_ = t.tx.Rollback()
			return err
		}
	}
	return translateError(t.tx.Commit())
}
func (t *pgTx) Rollback(ctx context.Context) error { return translateError(t.tx.Rollback()) }

func sortedMapKeysAny(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func mapStrings(in []string, f func(string) string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = f(s)
	}
	return out
}
