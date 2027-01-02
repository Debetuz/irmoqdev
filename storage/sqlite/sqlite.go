package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shopspring/decimal"
	_ "modernc.org/sqlite" // "sqlite" database/sql drayveri (pure Go, CGo yo'q)

	"github.com/Debetuz/irmoqdev/storage"
)

// Kompilyatsiya vaqtidagi kontrakt tekshiruvi.
var (
	_ storage.Engine = (*Engine)(nil)
	_ storage.Tx     = (*sqliteTx)(nil)
)

// timeLayout — TIMESTAMP_TEXT ustunlarining YAGONA yozish formati: har doim
// UTC, har doim 9 xonali nanosekund (ddl.go, 2-band). time.RFC3339Nano EMAS:
// u oxirgi nollarni tashlaydi ("…:00Z" va "…:00.5Z" matn sifatida teskari
// tartiblanadi, chunki '.' < 'Z').
const timeLayout = "2006-01-02T15:04:05.000000000Z"

func formatTime(t time.Time) string { return t.UTC().Format(timeLayout) }

// Engine — storage.Engine kontraktining SQLite implementatsiyasi (Bosqich C,
// 2026-09-14). `storage/postgres.Engine` bilan BIR XIL semantika; farqlar —
// SQLite'ning tur tizimi tufayli (ddl.go boshidagi bandlar):
//
//   - Qiymat konversiyasi ustunning E'LON QILINGAN TURI bo'yicha
//     (PRAGMA table_info — jadval bo'yicha keshlanadi): decimal shkalaga
//     kanonik keltiriladi, vaqt qat'iy formatlanadi, bool 0/1; o'qishda
//     teskari (bool -> bool, vaqt -> time.Time) — yuqori qatlamlar Postgres
//     bilan BIR XIL Go turlarini oladi (masalan `document` paketi
//     `posted.(bool)` tekshiradi).
//   - Decimal ustunlar ustida faqat tenglik (=, <>, IN) shartlari va
//     ORDER BY'siz ishlash ruxsat etiladi: matn solishtirishi sonli tartib
//     bermaydi ("10.00" < "9.00") — jim noto'g'ri natija o'rniga xato.
//   - Yig'indilar SQL ichida ANIQ int64 arifmetikasi bilan (qarang sumExpr).
//
// Kesh haqida: ustun turlari birinchi murojaatda o'qiladi va Engine umri
// davomida saqlanadi — ApplyDDL Engine'dan foydalanishdan OLDIN bajarilishi
// kerak. Tuzilmani özgartirgan amal (migratsiya, format qadami) keşni forgetColumns / ForgetColumns bilan tozalaydi.
type Engine struct {
	db *sql.DB

	mu   sync.RWMutex
	cols map[string]map[string]column
	// colsGen - keş neça marta tozalangan. Ustunlar öqilayotganda tozalangan bölsa, natija keşga yozilmaydi (u tozalaşdan
	// oldingi tuzilma bölişi mumkin; 2026-12-28).
	colsGen uint64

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

// Open — SQLite faylini ochadi (yo'q bo'lsa yaratiladi). Har bir ulanishda
// (database/sql pool) quyidagilar yoqiladi — prototipda tasdiqlangan:
//
//   - foreign_keys(1) — SQLite'da FK har ulanishda alohida yoqilishi shart
//     (ddl.go, 5-band);
//   - journal_mode(WAL) — yozuvchi tranzaksiya o'quvchilarni bloklamaydi;
//   - busy_timeout(5000) — band fayl qulfida darhol xato o'rniga 5s kutish;
//   - _txlock=immediate — BeginTx "BEGIN IMMEDIATE" bajaradi: yozish qulfi
//     tranzaksiya BOSHIDA olinadi, shuning uchun Tx.Lock NO-OP (qarang).
func Open(path string) (*Engine, error) {
	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, fmt.Errorf("sqlite: ochib bo'lmadi: %w", err)
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite: ping muvaffaqiyatsiz: %w", err)
	}
	return &Engine{db: db, cols: make(map[string]map[string]column)}, nil
}

// OpenReadOnly - mavjud bazani faqat öqişga oçadi: fayl yaratilmaydi, jurnal rejimi va mazmuni özgarmaydi, yoziş rad etiladi.
func OpenReadOnly(path string) (*Engine, error) {
	db, err := sql.Open("sqlite", fileURI(path)+"?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("sqlite: ochib bo'lmadi: %w", err)
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite: ping muvaffaqiyatsiz: %w", err)
	}
	return &Engine{db: db, cols: make(map[string]map[string]column)}, nil
}

// dsn — `file:` URI. Yo'l ichidagi `%`, `?`, `#` SQLite URI qoidasiga ko'ra
// escape qilinadi: aks holda `#` fragment deb qirqiladi va Open MUVAFFAQIYATLI
// qaytib, ma'lumot jim ravishda BOSHQA faylga yoziladi (2026-09-14'da
// "Ҳисоб #1" papkasi bilan test orqali topilgan), `?` esa so'rov qismini
// noto'g'ri joydan boshlaydi. `%` birinchi almashtiriladi (ikki marta
// escape bo'lmasligi uchun).
func dsn(path string) string {
	return fileURI(path) +
		"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_txlock=immediate"
}

func fileURI(path string) string {
	return "file:" + strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23").Replace(filepath.ToSlash(path))
}

// Close — ulanish poolini yopadi.
func (e *Engine) Close() error { return e.db.Close() }

// DB — pastki *sql.DB (ApplyDDL/Seed uchun; oddiy CRUD yo'lida ishlatilmaydi).
func (e *Engine) DB() *sql.DB { return e.db }

// ApplyDDL — GenerateDDL bayonotlarini BITTA tranzaksiyada bajaradi.
func ApplyDDL(ctx context.Context, db *sql.DB, stmts []string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return translateError(err)
	}
	if err := ApplyDDLTx(ctx, tx, stmts); err != nil {
		_ = tx.Rollback()
		return err
	}
	return translateError(tx.Commit())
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

// execQuerier — *sql.DB va *sql.Tx ikkalasi ham qondiradi (Engine va Tx bir
// xil mantiqni qayta ishlatishi uchun, postgres paketidagi kabi).
type execQuerier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// ---------------------------------------------------------------------------
// Ustun turlari
// ---------------------------------------------------------------------------

type colKind uint8

const (
	kindText colKind = iota
	kindInteger
	kindBool
	kindTimestamp
	kindDecimal
)

type column struct {
	kind      colKind
	precision int32 // faqat kindDecimal
	scale     int32 // faqat kindDecimal
}

// parseDeclType — e'lon qilingan tur matnini (ddl.go konstantalari) ustun
// turiga aylantiradi. Noto'g'ri shakldagi DECIMAL_TEXT — xato (jim "text"ga
// tushib qolsa, decimal himoyasi chetlab o'tilgan bo'lardi).
func parseDeclType(decl string) (column, error) {
	d := strings.ToUpper(strings.TrimSpace(decl))
	switch {
	case strings.HasPrefix(d, declDecimal):
		args := strings.TrimSuffix(strings.TrimPrefix(d[len(declDecimal):], "("), ")")
		parts := strings.Split(args, ",")
		if len(parts) != 2 {
			return column{}, fmt.Errorf("noto'g'ri decimal tur %q (kutilgan %s(p,s))", decl, declDecimal)
		}
		p, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
		s, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err1 != nil || err2 != nil || p <= 0 || s < 0 || s > p {
			return column{}, fmt.Errorf("noto'g'ri decimal tur %q (kutilgan %s(p,s))", decl, declDecimal)
		}
		return column{kind: kindDecimal, precision: int32(p), scale: int32(s)}, nil
	case d == declTimestamp:
		return column{kind: kindTimestamp}, nil
	case d == declBoolean:
		return column{kind: kindBool}, nil
	case d == declInteger:
		return column{kind: kindInteger}, nil
	default:
		return column{kind: kindText}, nil
	}
}

// tableColumns — jadval ustunlari (nom -> tur), PRAGMA table_info orqali,
// Engine bo'yicha keshlangan. Jadval topilmasa — xato (keshlanmaydi).
func (e *Engine) tableColumns(ctx context.Context, q execQuerier, table string) (map[string]column, error) {
	e.mu.RLock()
	cached, ok := e.cols[table]
	gen := e.colsGen
	e.mu.RUnlock()
	if ok {
		return cached, nil
	}

	rows, err := q.QueryContext(ctx, "SELECT name, type FROM pragma_table_info(?)", table)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	out := make(map[string]column)
	for rows.Next() {
		var name, decl string
		if err := rows.Scan(&name, &decl); err != nil {
			return nil, translateError(err)
		}
		col, err := parseDeclType(decl)
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", table, name, err)
		}
		out[strings.ToLower(name)] = col
	}
	if err := rows.Err(); err != nil {
		return nil, translateError(err)
	}
	if len(out) == 0 {
		return nil, &Error{Op: "sql", Err: fmt.Errorf("jadval %q topilmadi", table)}
	}

	e.mu.Lock()
	if e.colsGen == gen {
		e.cols[table] = out
	}
	e.mu.Unlock()
	return out, nil
}

func lookupColumn(cols map[string]column, table, name string) (column, error) {
	col, ok := cols[sqliteColumnName(name)]
	if !ok {
		return column{}, fmt.Errorf("sqlite: %s: noma'lum ustun %q", table, name)
	}
	return col, nil
}

// dimEq - ölçov ustuni bilan (toDBValue'dan ötgan) qiymat tengligi. nil (ixtiyoriy ölçov böş, bazada NULL) -
// "IS NULL": `col = NULL` hech qaçon rost bölmaydi (2026-12-19: qoldiq nol öqilardi, Unpost şarti keyingi harakatni
// körmasdi).
func dimEq(col string, v any, args *[]any) string {
	if v == nil {
		return col + " IS NULL"
	}
	*args = append(*args, v)
	return col + " = ?"
}

// TimePrecision - qarang storage.Engine: vaqt matn sifatida nanosekundgaça saqlanadi (timeLayout).
func (e *Engine) TimePrecision() time.Duration { return 0 }

// dimValue - ölçov qiymati sörov uçun: avval registr kaliti körinişiga (UUID harf kattaligi), keyin ustun turiga
// keltiriladi. Tur sxemadan (ConfigureTotals) - ustun taʼrifida UUID va matn bir xil.
func (e *Engine) dimValue(table, name string, c column, v any) (any, error) {
	return toDBValue(c, storage.KeysOf(e).Value(e.cfg().dimTypes[table][name], v))
}

// toDBValue — Go qiymatini ustun turiga mos SQLite qiymatiga aylantiradi.
func toDBValue(c column, v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	switch c.kind {
	case kindDecimal:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("decimal ustun uchun aniq o'nlik MATN kutiladi (float64 qabul qilinmaydi — AGENTS.md rule 1), olingan tur: %T", v)
		}
		d, err := decimal.NewFromString(s)
		if err != nil {
			return nil, fmt.Errorf("decimal matn tahlil qilinmadi (%q): %w", s, err)
		}
		// PostgreSQL NUMERIC(p,s) bilan bir xil: shkalagacha yumaloqlanadi,
		// butun qism sig'imdan oshsa — rad etiladi.
		d = d.Round(c.scale)
		if d.Abs().GreaterThanOrEqual(decimal.New(1, c.precision-c.scale)) {
			return nil, &storage.ValueError{Msg: fmt.Sprintf("decimal qiymat %q ustun sig'imidan oshadi (%d xona, %d tasi kasr)", s, c.precision, c.scale)}
		}
		return d.StringFixed(c.scale), nil
	case kindTimestamp:
		switch t := v.(type) {
		case time.Time:
			return formatTime(t), nil
		case string:
			parsed, err := time.Parse(time.RFC3339Nano, t)
			if err != nil {
				return nil, fmt.Errorf("vaqt matni RFC3339 sifatida tahlil qilinmadi (%q): %w", t, err)
			}
			return formatTime(parsed), nil
		default:
			return nil, fmt.Errorf("vaqt ustuni uchun time.Time kutiladi, olingan tur: %T", v)
		}
	case kindBool:
		b, ok := v.(bool)
		if !ok {
			return nil, fmt.Errorf("bool ustun uchun bool kutiladi, olingan tur: %T", v)
		}
		return boolToInt(b), nil
	default:
		return v, nil
	}
}

// fromDBValue — scan qilingan SQLite qiymatini Postgres backend beradigan
// Go turiga qaytaradi (bool, time.Time, int64, string).
func fromDBValue(c column, v any) (any, error) {
	if b, ok := v.([]byte); ok {
		v = string(b)
	}
	if v == nil {
		return nil, nil
	}
	switch c.kind {
	case kindBool:
		switch x := v.(type) {
		case int64:
			return x != 0, nil
		case bool:
			return x, nil
		}
		return nil, fmt.Errorf("bool ustunda kutilmagan qiymat turi %T", v)
	case kindTimestamp:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("vaqt ustunida kutilmagan qiymat turi %T", v)
		}
		t, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			return nil, fmt.Errorf("vaqt ustunidagi matn tahlil qilinmadi (%q): %w", s, err)
		}
		return t.UTC(), nil
	case kindDecimal:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("decimal ustunda matn bo'lmagan qiymat (%T) — float bilan yozilganmi?", v)
		}
		return s, nil
	default:
		return v, nil
	}
}

// ---------------------------------------------------------------------------
// Insert / BulkInsert
// ---------------------------------------------------------------------------

func (e *Engine) Insert(ctx context.Context, rec storage.Record) error {
	if strings.HasPrefix(rec.Table, "register_") || strings.HasPrefix(rec.Table, "ledger_") || e.cfg().history.Touches(rec.Table) {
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
	return e.insertRecords(ctx, e.db, rec.Table, []storage.Record{rec})
}

// insertRecords — Insert va Tx.BulkInsert uchun umumiy yo'l. SQLite'da COPY
// yo'q; jarayon ichidagi (in-process) drayver bo'lgani uchun tranzaksiya
// ichida qator-baqator INSERT tarmoq round-trip'isiz arzon. Barcha recs bir
// xil ustunlar to'plamiga ega bo'lishi shart (postgres BulkInsert kabi).
// created_at/updated_at jadvalda bo'lsa va berilmagan bo'lsa — joriy vaqt.
func (e *Engine) insertRecords(ctx context.Context, conn execQuerier, table string, recs []storage.Record) error {
	if len(recs) == 0 {
		return nil
	}
	cols, err := e.tableColumns(ctx, conn, table)
	if err != nil {
		return err
	}

	hasID := recs[0].ID != ""
	fieldNames := sortedKeys2(recs[0].Fields)
	colNames := make([]string, 0, len(fieldNames)+3)
	fieldCols := make([]column, 0, len(fieldNames))
	provided := make(map[string]bool, len(fieldNames))
	if hasID {
		colNames = append(colNames, colID)
	}
	for _, f := range fieldNames {
		col, err := lookupColumn(cols, table, f)
		if err != nil {
			return err
		}
		name := sqliteColumnName(f)
		colNames = append(colNames, name)
		fieldCols = append(fieldCols, col)
		provided[name] = true
	}
	autoTS := 0
	for _, c := range []string{colCreatedAt, colUpdatedAt} {
		if _, ok := cols[c]; ok && !provided[c] {
			colNames = append(colNames, c)
			autoTS++
		}
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(colNames)), ", ")
	q := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", table, strings.Join(colNames, ", "), placeholders)
	now := formatTime(time.Now())

	for _, r := range recs {
		if (r.ID != "") != hasID || len(r.Fields) != len(fieldNames) {
			return fmt.Errorf("sqlite: %q jadvaliga yozishda barcha yozuvlar bir xil ustunlar to'plamiga (id bor/yo'q) ega bo'lishi shart", table)
		}
		args := make([]any, 0, len(colNames))
		if hasID {
			args = append(args, r.ID)
		}
		for i, f := range fieldNames {
			raw, ok := r.Fields[f]
			if !ok {
				return fmt.Errorf("sqlite: %q jadvaliga yozishda barcha yozuvlar bir xil ustunlar to'plamiga ega bo'lishi shart (%q yo'q)", table, f)
			}
			v, err := toDBValue(fieldCols[i], raw)
			if err != nil {
				return fmt.Errorf("%s.%s: %w", table, sqliteColumnName(f), err)
			}
			args = append(args, v)
		}
		for i := 0; i < autoTS; i++ {
			args = append(args, now)
		}
		if _, err := conn.ExecContext(ctx, q, args...); err != nil {
			vals := make(map[string]any, len(colNames))
			for i, n := range colNames {
				vals[n] = args[i]
			}
			return explainFK(ctx, conn, table, vals, err)
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Update
// ---------------------------------------------------------------------------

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
	return e.updateRecord(ctx, e.db, table, id, fields, expectVersion)
}

// updateRecord — postgres.updateRecord bilan bir xil semantika (Append-Only
// -> ErrAppendOnly, 0 qator: ErrNotFound yoki ErrStaleState).
func (e *Engine) updateRecord(ctx context.Context, conn execQuerier, table, id string, fields map[string]any, expectVersion int64) error {
	if isAppendOnly(table) {
		return storage.ErrAppendOnly
	}
	if len(fields) == 0 {
		return fmt.Errorf("sqlite: Update: fields bo'sh")
	}
	cols, err := e.tableColumns(ctx, conn, table)
	if err != nil {
		return err
	}

	keys := sortedKeys2(fields)
	setParts := make([]string, 0, len(keys)+2)
	args := make([]any, 0, len(keys)+3)
	for _, k := range keys {
		col, err := lookupColumn(cols, table, k)
		if err != nil {
			return err
		}
		v, err := toDBValue(col, fields[k])
		if err != nil {
			return fmt.Errorf("%s.%s: %w", table, sqliteColumnName(k), err)
		}
		setParts = append(setParts, sqliteColumnName(k)+" = ?")
		args = append(args, v)
	}
	if _, ok := cols[colVersion]; ok {
		setParts = append(setParts, colVersion+" = "+colVersion+" + 1")
	} else if expectVersion >= 0 {
		return fmt.Errorf("sqlite: Update: %q jadvalida %q ustuni yo'q — expectVersion ishlatib bo'lmaydi", table, colVersion)
	}
	if _, ok := cols[colUpdatedAt]; ok {
		setParts = append(setParts, colUpdatedAt+" = ?")
		args = append(args, formatTime(time.Now()))
	}

	where := colID + " = ?"
	args = append(args, id)
	if expectVersion >= 0 {
		where += " AND " + colVersion + " = ?"
		args = append(args, expectVersion)
	}

	res, err := conn.ExecContext(ctx, fmt.Sprintf("UPDATE %s SET %s WHERE %s", table, strings.Join(setParts, ", "), where), args...)
	if err != nil {
		vals := make(map[string]any, len(keys))
		for i, k := range keys {
			vals[sqliteColumnName(k)] = args[i]
		}
		return explainFK(ctx, conn, table, vals, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return translateError(err)
	}
	if n > 0 {
		return nil
	}

	var one int
	qerr := conn.QueryRowContext(ctx, fmt.Sprintf("SELECT 1 FROM %s WHERE %s = ?", table, colID), id).Scan(&one)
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
// Find / DeleteWhere
// ---------------------------------------------------------------------------

// buildWhere — shartlarni "col op ? AND ..." bo'lagiga aylantiradi, qiymatlarni
// ustun turi bo'yicha konvertatsiya qilib. Decimal ustunda faqat tenglik
// operatorlari (Engine doc-izohi).
func buildWhere(table string, cols map[string]column, conds []storage.Condition) (string, []any, error) {
	var where []string
	var args []any
	for _, c := range conds {
		if c.Op == storage.OpContains {
			sv, ok := c.Value.(string)
			if !ok {
				return "", nil, fmt.Errorf("sqlite: OpContains qiymati matn bo'lishi kerak")
			}
			if _, err := lookupColumn(cols, table, c.Column); err != nil {
				return "", nil, err
			}
			where = append(where, fmt.Sprintf("instr(irm_lower(%s), irm_lower(?)) > 0", sqliteColumnName(c.Column)))
			args = append(args, sv)
			continue
		}
		if c.Op == storage.OpChildContains {
			cc, ok := c.Value.(storage.ChildContains)
			if !ok || !plainIdent.MatchString(cc.Table) || !plainIdent.MatchString(cc.Key) || !plainIdent.MatchString(cc.Column) {
				return "", nil, fmt.Errorf("sqlite: OpChildContains qiymati noto'g'ri")
			}
			match := "instr(irm_lower(%s), irm_lower(?)) > 0"
			if cc.Member != "" {
				jp, err := json.Marshal(cc.Member)
				if err != nil {
					return "", nil, err
				}
				match, args = "json_extract(%s, ?) = ?", append(args, "$."+string(jp))
			}
			where = append(where, fmt.Sprintf("%s IN (SELECT %s FROM %s WHERE "+match+")", colID, cc.Key, cc.Table, sqliteColumnName(cc.Column)))
			args = append(args, cc.Needle)
			continue
		}
		if c.Op == storage.OpJSONHas {
			kv, ok := c.Value.([2]any)
			key, isStr := kv[0].(string)
			if !ok || !isStr {
				return "", nil, fmt.Errorf("sqlite: OpJSONHas qiymati [2]any{kalit, qiymat} bo'lishi kerak")
			}
			if _, err := lookupColumn(cols, table, c.Column); err != nil {
				return "", nil, err
			}
			val := kv[1]
			if b, isBool := val.(bool); isBool { // json_extract true/false -> 1/0
				val = int64(0)
				if b {
					val = int64(1)
				}
			}
			jp, _ := json.Marshal(key)
			where = append(where, fmt.Sprintf("json_extract(%s, ?) = ?", sqliteColumnName(c.Column)))
			args = append(args, "$."+string(jp), val)
			continue
		}
		if c.Op == storage.OpAnyOf {
			subs, ok := c.Value.([]storage.Condition)
			if !ok || len(subs) == 0 {
				return "", nil, fmt.Errorf("sqlite: OpAnyOf qiymati bo'sh bo'lmagan []Condition bo'lishi kerak")
			}
			var parts []string
			for _, sc := range subs {
				sql, sargs, err := buildWhere(table, cols, []storage.Condition{sc})
				if err != nil {
					return "", nil, err
				}
				parts = append(parts, sql)
				args = append(args, sargs...)
			}
			where = append(where, "("+strings.Join(parts, " OR ")+")")
			continue
		}
		if c.Op == storage.OpNot {
			subs, ok := c.Value.([]storage.Condition)
			if !ok || len(subs) == 0 {
				return "", nil, fmt.Errorf("sqlite: OpNot qiymati böş bölmagan []Condition bölişi kerak")
			}
			sql, sargs, err := buildWhere(table, cols, subs)
			if err != nil {
				return "", nil, err
			}
			where = append(where, "(("+sql+") IS NOT TRUE)")
			args = append(args, sargs...)
			continue
		}
		col, err := lookupColumn(cols, table, c.Column)
		if err != nil {
			return "", nil, err
		}
		name := sqliteColumnName(c.Column)
		var op string
		switch c.Op {
		case storage.OpIsNull:
			where = append(where, name+" IS NULL")
			continue
		case storage.OpInTree:
			tr, ok := c.Value.(storage.Tree)
			if !ok || !plainIdent.MatchString(tr.Table) || !plainIdent.MatchString(tr.Parent) {
				return "", nil, fmt.Errorf("sqlite: OpInTree qiymati notögri")
			}
			if len(tr.IDs) == 0 {
				where = append(where, "1 = 0")
				continue
			}
			marks, ids := strings.TrimSuffix(strings.Repeat("?, ", len(tr.IDs)), ", "), make([]any, len(tr.IDs))
			for i, id := range tr.IDs {
				ids[i] = id
			}
			from, open := tr.Table, []any(nil)
			if len(tr.Where) > 0 {
				text := map[string]column{}
				for _, w := range tr.Where {
					text[sqliteColumnName(w.Column)] = column{kind: kindText}
				}
				sql, sargs, err := buildWhere(tr.Table, text, tr.Where)
				if err != nil {
					return "", nil, err
				}
				from, open = fmt.Sprintf("(SELECT id, %s FROM %s WHERE %s)", tr.Parent, tr.Table, sql), sargs
			}
			// UNION takror qatorni tashlaydi: ota-bola halqasi bölsa ham sörov tugaydi.
			where = append(where, fmt.Sprintf("(%[1]s IN (%[2]s) OR %[1]s IN (WITH RECURSIVE t(id) AS (SELECT id FROM %[3]s WHERE id IN (%[2]s) "+
				"UNION SELECT c.id FROM %[3]s c JOIN t ON c.%[4]s = t.id) SELECT id FROM t))", name, marks, from, tr.Parent))
			args = slices.Concat(args, ids, open, ids, open)
			continue
		case storage.OpEq:
			op = "="
		case storage.OpNeq:
			op = "<>"
		case storage.OpGt:
			op = ">"
		case storage.OpGte:
			op = ">="
		case storage.OpLt:
			op = "<"
		case storage.OpLte:
			op = "<="
		case storage.OpIn:
			vals, err := inValues(c.Value)
			if err != nil {
				return "", nil, fmt.Errorf("%s.%s: %w", table, name, err)
			}
			if len(vals) == 0 {
				where = append(where, "1 = 0")
				continue
			}
			for _, v := range vals {
				dv, err := toDBValue(col, v)
				if err != nil {
					return "", nil, fmt.Errorf("%s.%s: %w", table, name, err)
				}
				args = append(args, dv)
			}
			where = append(where, fmt.Sprintf("%s IN (%s)", name, strings.TrimSuffix(strings.Repeat("?, ", len(vals)), ", ")))
			continue
		default:
			return "", nil, fmt.Errorf("sqlite: noma'lum Op: %v", c.Op)
		}
		if col.kind == kindDecimal && c.Op != storage.OpEq && c.Op != storage.OpNeq {
			return "", nil, fmt.Errorf("sqlite: %s.%s: decimal ustunda faqat tenglik shartlari qo'llab-quvvatlanadi (matn solishtirishi sonli tartib bermaydi)", table, name)
		}
		dv, err := toDBValue(col, c.Value)
		if err != nil {
			return "", nil, fmt.Errorf("%s.%s: %w", table, name, err)
		}
		if col.kind == kindBool {
			// `?` bölsa SQLite qiymatni bilmaydi, oz qator qoladi deb öylaydi va röyxatni sana indeksidan emas, butun jadvalni
			// öqib saralab beradi. Köp qatorda bajariladigan şart (belgilanmagan, ötkazilgan) likely() bilan aytiladi (O172).
			cond := fmt.Sprintf("%s %s %d", name, op, dv)
			if cond == "deleted = 0" || cond == "posted = 1" {
				cond = "likely(" + cond + ")"
			}
			where = append(where, cond)
			continue
		}
		where = append(where, fmt.Sprintf("%s %s ?", name, op))
		args = append(args, dv)
	}
	return strings.Join(where, " AND "), args, nil
}

func inValues(v any) ([]any, error) {
	switch x := v.(type) {
	case []any:
		return x, nil
	case []string:
		out := make([]any, len(x))
		for i, s := range x {
			out[i] = s
		}
		return out, nil
	case []int64:
		out := make([]any, len(x))
		for i, n := range x {
			out[i] = n
		}
		return out, nil
	default:
		return nil, fmt.Errorf("OpIn qiymati slice bo'lishi kerak, olingan tur: %T", v)
	}
}

func (e *Engine) Find(ctx context.Context, q storage.Query) ([]storage.Record, error) {
	return e.findOn(ctx, e.db, q)
}

func (e *Engine) findOn(ctx context.Context, conn execQuerier, q storage.Query) ([]storage.Record, error) {
	if q.Limit < 0 || q.Offset < 0 {
		return nil, fmt.Errorf("sqlite: Find: Limit/Offset manfiy bo'lishi mumkin emas (Limit=%d, Offset=%d)", q.Limit, q.Offset)
	}
	if q.Offset > 0 && len(q.OrderBy) == 0 {
		return nil, fmt.Errorf("sqlite: Find: Offset OrderBy'siz berildi — tartibsiz so'rovda sahifa aniqlanmagan (qarang storage.Query doc-izohi)")
	}
	cols, err := e.tableColumns(ctx, conn, q.Table)
	if err != nil {
		return nil, err
	}
	whereClause, args, err := buildWhere(q.Table, cols, q.Where)
	if err != nil {
		return nil, err
	}

	query, err := findSQL(cols, q, whereClause)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	return scanRecords(rows, q.Table)
}

// findSQL - Find sörovining matni (whereClause - buildWhere natijasi).
func findSQL(cols map[string]column, q storage.Query, whereClause string) (string, error) {
	query := "SELECT * FROM " + q.Table
	if whereClause != "" {
		query += " WHERE " + whereClause
	}
	if len(q.OrderBy)+len(q.OrderKeys) > 0 {
		keys, err := orderKeySQL(cols, q)
		if err != nil {
			return "", err
		}
		order := make([]string, len(q.OrderBy))
		for i, c := range q.OrderBy {
			col, err := lookupColumn(cols, q.Table, c)
			if err != nil {
				return "", err
			}
			if col.kind == kindDecimal {
				return "", fmt.Errorf("sqlite: Find: %s.%s: decimal ustun bo'yicha ORDER BY qo'llab-quvvatlanmaydi (matn tartibi sonli emas)", q.Table, c)
			}
			dir := ""
			if q.OrderDesc {
				dir = " DESC"
			}
			order[i] = sqliteColumnName(c) + dir
			if col.kind == kindText && !sqliteTechnicalOrderCol[c] {
				// Matn ustuni (B37, 2026-12-01): registrga sezgir emas, Unicode (kirill ham) — PostgreSQL
				// tartibiga yaqin; teng bo'lsa asl qiymat bo'yicha (barqaror). Texnik ustunlar (id ...) indeks bilan.
				order[i] = "irm_lower(" + sqliteColumnName(c) + ")" + dir + ", " + order[i]
			}
		}
		query += " ORDER BY " + strings.Join(append(keys, order...), ", ")
	}
	switch {
	case q.Limit > 0:
		query += fmt.Sprintf(" LIMIT %d", q.Limit)
	case q.Offset > 0:
		// SQLite OFFSET'ni faqat LIMIT bilan qabul qiladi; -1 — cheksiz.
		query += " LIMIT -1"
	}
	if q.Offset > 0 {
		query += fmt.Sprintf(" OFFSET %d", q.Offset)
	}
	return query, nil
}

// Count - q.Where shartiga mos qatorlar soni (B38). Limit/Offset/OrderBy e'tiborga olinmaydi.
func (e *Engine) Count(ctx context.Context, q storage.Query) (int64, error) {
	return e.countOn(ctx, e.db, q)
}

func (e *Engine) countOn(ctx context.Context, conn execQuerier, q storage.Query) (int64, error) {
	cols, err := e.tableColumns(ctx, conn, q.Table)
	if err != nil {
		return 0, err
	}
	whereClause, args, err := buildWhere(q.Table, cols, q.Where)
	if err != nil {
		return 0, err
	}
	query := "SELECT COUNT(*) FROM " + q.Table
	if whereClause != "" {
		query += " WHERE " + whereClause
	}
	var n int64
	if err := conn.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		return 0, translateError(err)
	}
	return n, nil
}

// CountFlags - storage.FlagCounter.
func (e *Engine) CountFlags(ctx context.Context, q storage.Query, sets ...map[string]bool) ([]int64, error) {
	cols, err := e.tableColumns(ctx, e.db, q.Table)
	if err != nil {
		return nil, err
	}
	whereClause, args, err := buildWhere(q.Table, cols, q.Where)
	if err != nil {
		return nil, err
	}
	list, err := storage.CountFlagsSQL("1", "0", sets)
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
		return nil, translateError(err)
	}
	return out, nil
}

func scanRecords(rows *sql.Rows, table string) ([]storage.Record, error) {
	cts, err := rows.ColumnTypes()
	if err != nil {
		return nil, translateError(err)
	}
	names := make([]string, len(cts))
	kinds := make([]column, len(cts))
	for i, ct := range cts {
		names[i] = strings.ToLower(ct.Name())
		col, err := parseDeclType(ct.DatabaseTypeName())
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", table, names[i], err)
		}
		kinds[i] = col
	}

	var out []storage.Record
	for rows.Next() {
		raw := make([]any, len(cts))
		ptrs := make([]any, len(cts))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, translateError(err)
		}
		rec := storage.Record{Table: table, Fields: make(map[string]any, len(cts))}
		for i, name := range names {
			v, err := fromDBValue(kinds[i], raw[i])
			if err != nil {
				return nil, fmt.Errorf("%s.%s: %w", table, name, err)
			}
			if name == colID {
				rec.ID, _ = v.(string)
				continue
			}
			rec.Fields[name] = v
		}
		out = append(out, rec)
	}
	return out, translateError(rows.Err())
}

// isAppendOnly — postgres paketidagi bilan bir xil nomlash konvensiyasi.
// 2026-09-14: `info_` (ma'lumot registri) ham — qarang info.go.
func isAppendOnly(table string) bool {
	return strings.HasPrefix(table, "register_") || strings.HasPrefix(table, "ledger_") || strings.HasPrefix(table, "info_") || strings.HasPrefix(table, "calc_") || strings.HasPrefix(table, "sys_")
}

// assertDeleteAllowed — postgres paketidagi bilan AYNAN bir xil qoida
// (AGENTS.md rule 8): Append-Only jadvalda faqat recorder_id tengligiga
// toraytirilgan o'chirish; bo'sh where — hech qaysi jadvalda.
func assertDeleteAllowed(table string, where []storage.Condition) error {
	if len(where) == 0 {
		return fmt.Errorf("sqlite: DeleteWhere: where bo'sh — butun jadvalni o'chirish taqiqlangan")
	}
	if !isAppendOnly(table) {
		return nil
	}
	hasRecorderEq := false
	for _, c := range where {
		col := sqliteColumnName(c.Column)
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

func (e *Engine) deleteWhere(ctx context.Context, conn execQuerier, table string, where []storage.Condition) (int64, error) {
	if err := assertDeleteAllowed(table, where); err != nil {
		return 0, err
	}
	cols, err := e.tableColumns(ctx, conn, table)
	if err != nil {
		return 0, err
	}
	clause, args, err := buildWhere(table, cols, where)
	if err != nil {
		return 0, err
	}
	res, err := conn.ExecContext(ctx, "DELETE FROM "+table+" WHERE "+clause, args...)
	if err != nil {
		return 0, translateError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, translateError(err)
	}
	return n, nil
}

// ---------------------------------------------------------------------------
// Balanslar
// ---------------------------------------------------------------------------

// sumExpr — resurs ustuni uchun ANIQ yig'indi ifodasi. Decimal: yozishda
// qiymat HAR DOIM StringFixed(scale) ko'rinishiga keltirilgani (toDBValue)
// sababli nuqtani olib tashlash qiymatni 10^scale marta kattalashtirilgan
// butun songa aylantiradi ("-2.500" -> -2500) — SQLite'ning int64 SUM'i
// aniq, to'lib ketsa esa "integer overflow" XATOSI beradi (jim float emas; bitta uzun qiymat - scaledInt).
// SUM(TEXT) to'g'ridan-to'g'ri ISHLATILMAYDI — u float qaytaradi.
func sumExpr(table, name string, col column) (string, error) {
	switch col.kind {
	case kindDecimal:
		return "SUM(" + scaledInt(name) + ")", nil
	case kindInteger:
		return fmt.Sprintf("SUM(%s)", name), nil
	default:
		return "", fmt.Errorf("sqlite: %s.%s: yig'indi faqat decimal/int ustun uchun", table, name)
	}
}

// signedSumExpr — registr resursi uchun yo'nalish bo'yicha ishoralangan ANIQ
// yig'indi: receipt = +, expense = − (2026-09-19). Butun-son arifmetikasi
// (scalarExpr) — float yo'q.
func signedSumExpr(table, name string, col column) (string, error) {
	inner, err := scalarExpr(table, name, col)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("SUM(CASE WHEN %s = 'receipt' THEN %s ELSE -(%s) END)", colMovementKind, inner, inner), nil
}

// scaledDecimal — sumExpr natijasini (int64 yoki NULL) decimal'ga qaytaradi.
func scaledDecimal(v any, col column) (decimal.Decimal, bool, error) {
	if v == nil {
		return decimal.Zero, false, nil
	}
	if _, isFloat := v.(float64); isFloat { // SQLite int64'dan oşgan a + b ni jim REAL qiladi
		return decimal.Zero, false, &storage.ValueError{Msg: errTextOverflow}
	}
	n, ok := v.(int64)
	if !ok {
		return decimal.Zero, false, fmt.Errorf("yig'indi natijasi kutilmagan turda: %T", v)
	}
	if col.kind == kindDecimal {
		return decimal.New(n, -col.scale), true, nil
	}
	return decimal.New(n, 0), true, nil
}

func formatDecimal(d decimal.Decimal, col column) string {
	if col.kind == kindDecimal {
		return d.StringFixed(col.scale)
	}
	return d.String()
}

func (e *Engine) BatchGetBalances(ctx context.Context, q storage.BalanceQuery) (map[string]storage.Balance, error) {
	return e.batchGetBalances(ctx, e.db, q)
}

func (e *Engine) batchGetBalances(ctx context.Context, conn execQuerier, bq storage.BalanceQuery) (map[string]storage.Balance, error) {
	return steady(e, func(c *totalsConfig) (map[string]storage.Balance, error) {
		return e.batchGetBalancesWith(ctx, conn, c, bq)
	})
}

func (e *Engine) batchGetBalancesWith(ctx context.Context, conn execQuerier, conf *totalsConfig, bq storage.BalanceQuery) (map[string]storage.Balance, error) {
	if len(bq.Keys) == 0 {
		return map[string]storage.Balance{}, nil
	}
	if len(bq.Resources) == 0 {
		return nil, fmt.Errorf("sqlite: BatchGetBalances: Resources bo'sh")
	}
	table := RegisterTable(bq.Register)
	cols, err := e.tableColumns(ctx, conn, table)
	if err != nil {
		return nil, err
	}
	kc, err := e.keysCond(table, cols, bq.Keys)
	if err != nil {
		return nil, err
	}
	resCols := make([]string, len(bq.Resources))
	resKinds := make([]column, len(bq.Resources))
	for i, r := range bq.Resources {
		col, err := lookupColumn(cols, table, r)
		if err != nil {
			return nil, err
		}
		resCols[i], resKinds[i] = sqliteColumnName(r), col
	}
	plan, err := planBalance(conf.readTotals(table), table, kc.cols, resCols, resKinds, kc.cond, kc.args, bq.AsOf)
	if err != nil {
		return nil, err
	}
	rows, err := scanBalanceRows(ctx, conn, balanceSQL(plan, kc.cols, false, ""), plan.args, kc.names, kc.kinds, bq.Resources, resKinds, table, false)
	if err != nil {
		return nil, err
	}
	return storage.KeysOf(e).BalancesByKey(bq.Keys, rows, e.cfg().dimTypes[table]), nil
}

// firstNegative - storage.Tx.FirstNegative; sörov postgres'dagi bilan bir xil tuzilgan.
func (e *Engine) firstNegative(ctx context.Context, conn execQuerier, nq storage.NegativeQuery) (map[string]storage.Balance, error) {
	return steady(e, func(c *totalsConfig) (map[string]storage.Balance, error) {
		return e.firstNegativeWith(ctx, conn, c, nq)
	})
}

func (e *Engine) firstNegativeWith(ctx context.Context, conn execQuerier, conf *totalsConfig, nq storage.NegativeQuery) (map[string]storage.Balance, error) {
	if len(nq.Keys) == 0 {
		return map[string]storage.Balance{}, nil
	}
	table := RegisterTable(nq.Register)
	cols, err := e.tableColumns(ctx, conn, table)
	if err != nil {
		return nil, err
	}
	kc, err := e.keysCond(table, cols, nq.Keys)
	if err != nil {
		return nil, err
	}
	kind, err := lookupColumn(cols, table, nq.Resource)
	if err != nil {
		return nil, err
	}
	res, dims := sqliteColumnName(nq.Resource), strings.Join(kc.cols, ", ")
	plan, err := planBalance(conf.readTotals(table), table, kc.cols, []string{res}, []column{kind}, kc.cond, kc.args, &nq.From)
	if err != nil {
		return nil, err
	}
	plan.sums[0] += " AS " + res
	value, err := scalarExpr(table, res, kind)
	if err != nil {
		return nil, err
	}
	later := fmt.Sprintf("%s AND %s > ?", kc.cond, colPeriod)
	args := append([]any{formatTime(nq.From)}, plan.args...)
	args = append(append(args, kc.args...), formatTime(nq.From))
	if nq.To != nil {
		later += fmt.Sprintf(" AND %s < ?", colPeriod)
		args = append(args, formatTime(*nq.To))
	}
	query := fmt.Sprintf(`SELECT %[1]s, %[2]s, %[3]s FROM (
	SELECT %[1]s, %[2]s, %[3]s, ROW_NUMBER() OVER (PARTITION BY %[1]s ORDER BY %[3]s) AS irmoq_n FROM (
		SELECT %[1]s, SUM(%[2]s) OVER (PARTITION BY %[1]s ORDER BY %[3]s) AS %[2]s, %[3]s FROM (
			SELECT %[1]s, %[2]s, ? AS %[3]s FROM (%[4]s) o
			UNION ALL SELECT %[1]s, CASE WHEN %[5]s = 'receipt' THEN %[8]s ELSE -(%[8]s) END, %[3]s FROM %[6]s WHERE %[7]s) m) r
	WHERE %[2]s < 0) f WHERE irmoq_n = 1`,
		dims, res, colPeriod, balanceSQL(plan, kc.cols, false, ""), colMovementKind, table, later, value)
	rows, err := scanBalanceRows(ctx, conn, query, args, kc.names, kc.kinds, []string{nq.Resource}, []column{kind}, table, true)
	if err != nil {
		return nil, err
	}
	return storage.KeysOf(e).BalancesByKey(nq.Keys, rows, e.cfg().dimTypes[table]), nil
}

// keyCond - kalitlar röyxati böyiça şart: ölçov nomlari, ustunlari va turlari, şart matni va argumentlari.
type keyCond struct {
	names, cols []string
	kinds       []column
	cond        string
	args        []any
}

func (e *Engine) keysCond(table string, cols map[string]column, keys []storage.BalanceKey) (*keyCond, error) {
	dimNames := sortedKeys2(keys[0].Dims)
	if len(dimNames) == 0 {
		return nil, fmt.Errorf("sqlite: qoldiq: kalitda o'lchov yo'q")
	}
	for _, k := range keys {
		if !sameKeySet(dimNames, k.Dims) {
			return nil, fmt.Errorf("sqlite: qoldiq: barcha kalitlar bir xil o'lchov to'plamiga ega bo'lishi kerak")
		}
	}
	dimCols := make([]string, len(dimNames))
	dimKinds := make([]column, len(dimNames))
	for i, n := range dimNames {
		col, err := lookupColumn(cols, table, n)
		if err != nil {
			return nil, err
		}
		dimCols[i] = sqliteColumnName(n)
		dimKinds[i] = col
	}

	// Ixtiyoriy ölçov böş bölsa bazada NULL (2026-12-19): `IN` va `=` NULL bilan hech qaçon mos kelmaydi - qoldiq nol
	// öqilardi. Bunday kalit bor bölsa şart "(a = ? AND b IS NULL) OR ..." körinişida quriladi.
	hasNil := false
	for _, k := range keys {
		for _, dn := range dimNames {
			if k.Dims[dn] == nil {
				hasNil = true
			}
		}
	}
	var condArgs []any
	tuples := make([]string, len(keys))
	for ki, k := range keys {
		var parts []string
		for di, dn := range dimNames {
			v, err := e.dimValue(table, dn, dimKinds[di], k.Dims[dn])
			if err != nil {
				return nil, fmt.Errorf("sqlite: qoldiq: %s.%s: %w", table, dimCols[di], err)
			}
			if hasNil {
				parts = append(parts, dimEq(dimCols[di], v, &condArgs))
				continue
			}
			condArgs = append(condArgs, v)
		}
		if hasNil {
			tuples[ki] = "(" + strings.Join(parts, " AND ") + ")"
		} else {
			tuples[ki] = "(" + strings.TrimSuffix(strings.Repeat("?, ", len(dimNames)), ", ") + ")"
		}
	}
	var cond string
	if hasNil {
		cond = "(" + strings.Join(tuples, " OR ") + ")"
	} else if len(dimCols) == 1 {
		cond = fmt.Sprintf("%s IN (%s)", dimCols[0], strings.TrimSuffix(strings.Repeat("?, ", len(keys)), ", "))
	} else {
		cond = fmt.Sprintf("(%s) IN (VALUES %s)", strings.Join(dimCols, ", "), strings.Join(tuples, ", "))
	}
	return &keyCond{names: dimNames, cols: dimCols, kinds: dimKinds, cond: cond, args: condArgs}, nil
}

// balancePlan — qoldiq o'qish rejasi (postgres bilan bir xil g'oya): manba —
// harakatlar jadvali ("lyotda") yoki jamlanma (AsOf bilan: oldingi oylar
// jamlanmasi UNION ALL oy dumi harakatlardan). sums — TAYYOR aggregat
// ifodalar (aniq butun son yig'indisi); generator (balanceSQL) YAGONA.
type balancePlan struct {
	from  string
	where string
	sums  []string
	args  []any
}

// planBalance — cond/condArgs: o'lchovlar bo'yicha tayyor shart ("?" belgilari
// bilan) va uning argumentlari; asOf nil bo'lsa cheklovsiz.
func planBalance(tt *sqlTotals, table string, dimCols, resCols []string, resKinds []column, cond string, condArgs []any, asOf *time.Time) (balancePlan, error) {
	scalars := make([]string, len(resCols))
	for i, c := range resCols {
		sc, err := scalarExpr(table, c, resKinds[i])
		if err != nil {
			return balancePlan{}, err
		}
		scalars[i] = sc
	}
	if tt == nil {
		sums := make([]string, len(resCols))
		for i, c := range resCols {
			expr, err := signedSumExpr(table, c, resKinds[i])
			if err != nil {
				return balancePlan{}, err
			}
			sums[i] = expr
		}
		where, args := cond, append([]any{}, condArgs...)
		if asOf != nil {
			w := colPeriod + " <= ?"
			if where != "" {
				where += " AND " + w
			} else {
				where = w
			}
			args = append(args, formatTime(*asOf))
		}
		return balancePlan{from: table, where: where, sums: sums, args: args}, nil
	}
	if asOf == nil {
		sums := make([]string, len(resCols))
		for i := range resCols {
			sums[i] = "SUM(" + scalars[i] + ")"
		}
		return balancePlan{from: tt.totalsTable, where: cond, sums: sums, args: append([]any{}, condArgs...)}, nil
	}
	andCond := ""
	if cond != "" {
		andCond = " AND " + cond
	}
	priorCols := append([]string{}, dimCols...)
	tailCols := append([]string{}, dimCols...)
	sums := make([]string, len(resCols))
	for i, c := range resCols {
		priorCols = append(priorCols, scalars[i]+" AS "+c)
		tailCols = append(tailCols, fmt.Sprintf("CASE WHEN %s = 'receipt' THEN %s ELSE -(%s) END AS %s", colMovementKind, scalars[i], scalars[i], c))
		sums[i] = "SUM(" + c + ")"
	}
	from := fmt.Sprintf("(SELECT %s FROM %s WHERE %s < ?%s UNION ALL SELECT %s FROM %s WHERE %s >= ? AND %s <= ?%s) u",
		strings.Join(priorCols, ", "), tt.totalsTable, totalsMonthCol, andCond,
		strings.Join(tailCols, ", "), table, colPeriod, colPeriod, andCond)
	// "?" tartibi: prior (oy kaliti, cond), tail (oy boshi, moment, cond).
	args := []any{storage.TotalsMonthKey(*asOf)}
	args = append(args, condArgs...)
	args = append(args, formatTime(storage.TotalsMonthStart(*asOf)), formatTime(*asOf))
	args = append(args, condArgs...)
	return balancePlan{from: from, sums: sums, args: args}, nil
}

// balanceSQL — qoldiq generatori: BatchGetBalances ham, ListBalances ham shu
// funksiya orqali SQL quradi (loyiha qarori 2026-09-19: bitta generator).
// where va tail (ORDER BY/LIMIT/OFFSET) bo'sh bo'lishi mumkin.
func balanceSQL(p balancePlan, dimCols []string, hideZero bool, tail string) string {
	sel := append([]string{}, dimCols...)
	var nonZero []string
	for _, e := range p.sums {
		sel = append(sel, e)
		nonZero = append(nonZero, e+" <> 0")
	}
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

// scanBalanceRows — balanceSQL natijasini o'qiydi.
func scanBalanceRows(ctx context.Context, conn execQuerier, query string, args []any, dimNames []string, dimKinds []column, resNames []string, resKinds []column, table string, at bool) ([]storage.BalanceRow, error) {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()

	var out []storage.BalanceRow
	for rows.Next() {
		raw := make([]any, len(dimNames)+len(resNames))
		ptrs := make([]any, len(raw))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		var moment any
		if at {
			ptrs = append(ptrs, &moment)
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, translateError(err)
		}
		row := storage.BalanceRow{}
		if at {
			v, err := fromDBValue(column{kind: kindTimestamp}, moment)
			if err != nil {
				return nil, fmt.Errorf("sqlite: balans: %s.%s: %w", table, colPeriod, err)
			}
			row.At, _ = v.(time.Time)
		}
		dims := make(map[string]any, len(dimNames))
		for i, n := range dimNames {
			v, err := fromDBValue(dimKinds[i], raw[i])
			if err != nil {
				return nil, fmt.Errorf("sqlite: balans: %s.%s: %w", table, n, err)
			}
			dims[n] = v
		}
		res := make(map[string]string, len(resNames))
		for i, r := range resNames {
			d, _, err := scaledDecimal(raw[len(dimNames)+i], resKinds[i])
			if err != nil {
				return nil, fmt.Errorf("sqlite: balans: %s.%s: %w", table, r, err)
			}
			res[r] = formatDecimal(d, resKinds[i])
		}
		row.Dims, row.Resources = dims, res
		out = append(out, row)
	}
	return out, translateError(rows.Err())
}

// ListBalances — registr qoldiqlari o'lchov kalitlari bo'yicha sahifalab (qarang
// storage.ListBalancesQuery). Tartib — o'lchovlar (to'liq, barqaror sahifalash).
func (e *Engine) ListBalances(ctx context.Context, lq storage.ListBalancesQuery) ([]storage.BalanceRow, error) {
	return e.listBalances(ctx, e.db, lq)
}

func (e *Engine) listBalances(ctx context.Context, conn execQuerier, lq storage.ListBalancesQuery) ([]storage.BalanceRow, error) {
	return steady(e, func(c *totalsConfig) ([]storage.BalanceRow, error) { return e.listBalancesWith(ctx, conn, c, lq) })
}

func (e *Engine) listBalancesWith(ctx context.Context, conn execQuerier, conf *totalsConfig, lq storage.ListBalancesQuery) ([]storage.BalanceRow, error) {
	if len(lq.Resources) == 0 {
		return nil, fmt.Errorf("sqlite: ListBalances: Resources bo'sh")
	}
	if lq.Limit < 0 || lq.Offset < 0 {
		return nil, fmt.Errorf("sqlite: ListBalances: Limit/Offset manfiy bo'lishi mumkin emas")
	}
	table := RegisterTable(lq.Register)
	cols, err := e.tableColumns(ctx, conn, table)
	if err != nil {
		return nil, err
	}
	dimCols := make([]string, len(lq.Dimensions))
	dimKinds := make([]column, len(lq.Dimensions))
	kindOf := map[string]column{}
	for i, n := range lq.Dimensions {
		col, err := lookupColumn(cols, table, n)
		if err != nil {
			return nil, err
		}
		dimCols[i], dimKinds[i] = sqliteColumnName(n), col
		kindOf[n] = col
	}
	resCols := make([]string, len(lq.Resources))
	resKinds := make([]column, len(lq.Resources))
	for i, r := range lq.Resources {
		col, err := lookupColumn(cols, table, r)
		if err != nil {
			return nil, err
		}
		resCols[i], resKinds[i] = sqliteColumnName(r), col
	}

	var condArgs []any
	var conds []string
	filterNames := make([]string, 0, len(lq.Filter))
	for n := range lq.Filter {
		filterNames = append(filterNames, n)
	}
	sort.Strings(filterNames)
	for _, n := range filterNames {
		col, ok := kindOf[n]
		if !ok {
			return nil, fmt.Errorf("sqlite: ListBalances: filtr %q registr o'lchovi emas", n)
		}
		v, err := e.dimValue(table, n, col, lq.Filter[n])
		if err != nil {
			return nil, fmt.Errorf("sqlite: ListBalances: %s.%s: %w", table, n, err)
		}
		conds = append(conds, dimEq(sqliteColumnName(n), v, &condArgs))
	}
	plan, err := planBalance(totalsForList(conf.readTotals(table), lq.AsOf, lq.Limit), table, dimCols, resCols, resKinds, strings.Join(conds, " AND "), condArgs, lq.AsOf)
	if err != nil {
		return nil, err
	}
	tail := ""
	if len(dimCols) > 0 {
		tail = " ORDER BY " + strings.Join(dimCols, ", ")
	}
	switch {
	case lq.Limit > 0:
		tail += fmt.Sprintf(" LIMIT %d", lq.Limit)
		if lq.Offset > 0 {
			tail += fmt.Sprintf(" OFFSET %d", lq.Offset)
		}
	case lq.Offset > 0:
		tail += fmt.Sprintf(" LIMIT -1 OFFSET %d", lq.Offset)
	}
	return scanBalanceRows(ctx, conn, balanceSQL(plan, dimCols, lq.HideZero, tail), plan.args, lq.Dimensions, dimKinds, lq.Resources, resKinds, table, false)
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
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, translateError(err)
	}
	conf := e.cfg()
	return &sqliteTx{e: e, tx: tx, conf: conf, hist: storage.NewHistoryDirty(conf.history)}, nil
}

type sqliteTx struct {
	e  *Engine
	tx *sql.Tx
	// conf - tranzaksiya oçilgandagi jamlanma sozlamalari (tekşiruv M11): "▶" ularni almaştirsa ham şu tranzaksiya
	// boşidan oxirigaça bir xil sozlama bilan yozadi.
	conf *totalsConfig
	// hist — shu tranzaksiyada o'zgargan tarixli obyektlar (Commit'dan oldin versiya yoziladi).
	hist *storage.HistoryDirty
	// altered - şu tranzaksiya qayta tuzgan jadvallar: u tugagaç (bekor bölsa ham) ustunlari keşdan çiqadi.
	altered []string
}

// Lock — SQLite'da NO-OP (ROADMAP.md §2.3 tahlili, endi amalda): Open'dagi
// _txlock=immediate tufayli har bir tranzaksiya "BEGIN IMMEDIATE" bilan
// boshlanadi va fayl darajasidagi YAGONA yozish qulfini darhol oladi —
// ikkinchi yozuvchi tranzaksiya BeginTx'da (busy_timeout doirasida) kutadi.
// Demak ikki tranzaksiya bir vaqtda kalitlar ustida ishlashi jismonan
// mumkin emas, Deterministic Lock Ordering (kalitlar orasidagi tartib) bu
// backend uchun mavzusiz; micro-check (Tx.BatchGetBalances) esa baribir
// shu tranzaksiya ichida ishlaydi.
func (t *sqliteTx) Lock(ctx context.Context, keys []storage.LockKey) error { return nil }

func (t *sqliteTx) BatchGetBalances(ctx context.Context, q storage.BalanceQuery) (map[string]storage.Balance, error) {
	return t.e.batchGetBalances(ctx, t.tx, q)
}

func (t *sqliteTx) FirstNegative(ctx context.Context, q storage.NegativeQuery) (map[string]storage.Balance, error) {
	return t.e.firstNegative(ctx, t.tx, q)
}

// ListBalances — storage.Tx: Engine.ListBalances bilan bir xil SQL, USHBU tranzaksiya ichida.
func (t *sqliteTx) ListBalances(ctx context.Context, lq storage.ListBalancesQuery) ([]storage.BalanceRow, error) {
	return t.e.listBalances(ctx, t.tx, lq)
}

func (t *sqliteTx) BulkInsert(ctx context.Context, table string, recs []storage.Record) error {
	if err := t.e.insertRecords(ctx, t.tx, table, recs); err != nil {
		return err
	}
	t.hist.OnInsert(table, recs)
	if tt := t.conf.totals[table]; tt != nil && tt.state.Writable() {
		// Jamlanma harakatlar bilan BIR tranzaksiyada (delta).
		return tt.applyRecords(ctx, t.tx, recs, +1)
	}
	if lt := t.conf.ledgerTotals[table]; lt != nil && lt.state.Writable() {
		return lt.applyRecords(ctx, t.tx, recs, +1)
	}
	return nil
}

func (t *sqliteTx) Update(ctx context.Context, table, id string, fields map[string]any, expectVersion int64) error {
	if err := t.e.updateRecord(ctx, t.tx, table, id, fields, expectVersion); err != nil {
		return err
	}
	t.hist.OnUpdate(table, id)
	return nil
}

func (t *sqliteTx) DeleteWhere(ctx context.Context, table string, where []storage.Condition) (int64, error) {
	t.hist.OnDelete(table, where)
	if tt := t.conf.totals[table]; tt != nil && tt.state.Writable() {
		return t.e.deleteWithTotals(ctx, t.tx, tt, table, where)
	}
	if lt := t.conf.ledgerTotals[table]; lt != nil && lt.state.Writable() {
		return t.e.deleteWithLedgerTotals(ctx, t.tx, lt, table, where)
	}
	return t.e.deleteWhere(ctx, t.tx, table, where)
}

// HasLaterMovement — postgres tengdoshi bilan bir xil so'rov mantig'i;
// period solishtirishi qat'iy formatlangan matn ustida (timeLayout).
func (t *sqliteTx) HasLaterMovement(ctx context.Context, checks []storage.LaterMovementCheck) ([]storage.LaterMovement, error) {
	out := make([]storage.LaterMovement, len(checks))
	for i, c := range checks {
		table := RegisterTable(c.Register)
		cols, err := t.e.tableColumns(ctx, t.tx, table)
		if err != nil {
			return nil, err
		}
		var conds []string
		var args []any
		for _, n := range sortedKeys2(c.Key.Dims) {
			col, err := lookupColumn(cols, table, n)
			if err != nil {
				return nil, err
			}
			v, err := t.e.dimValue(table, n, col, c.Key.Dims[n])
			if err != nil {
				return nil, fmt.Errorf("sqlite: HasLaterMovement: %s.%s: %w", table, n, err)
			}
			conds = append(conds, dimEq(sqliteColumnName(n), v, &args))
		}
		if c.AfterID != "" {
			conds = append(conds, colRecorderID+" <> ?", "("+colPeriod+" > ? OR ("+colPeriod+" = ? AND id > ?))")
			args = append(args, c.ExcludeRecorderID, formatTime(c.AfterPeriod), formatTime(c.AfterPeriod), strings.ToLower(c.AfterID))
		} else {
			conds = append(conds, colRecorderID+" <> ?", colPeriod+" > ?")
			args = append(args, c.ExcludeRecorderID, formatTime(c.AfterPeriod))
		}
		if c.ExpenseOnly {
			conds = append(conds, "movement_kind = 'expense'")
		}

		q := fmt.Sprintf("SELECT %s FROM %s WHERE %s LIMIT 1", colRecorderID, table, strings.Join(conds, " AND "))
		var blockingID string
		err = t.tx.QueryRowContext(ctx, q, args...).Scan(&blockingID)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			out[i] = storage.LaterMovement{Found: false}
		case err != nil:
			return nil, fmt.Errorf("sqlite: HasLaterMovement (registr %q): %w", c.Register, translateError(err))
		default:
			out[i] = storage.LaterMovement{Found: true, BlockingRecorderID: blockingID}
		}
	}
	return out, nil
}

// HasLaterLedgerEntry — postgres tengdoshidan yagona farq: subconto tengligi
// JSONB strukturaviy tengligi emas, KANONIK JSON matni tengligi (ddl.go,
// 3-band) — posting.marshalSubconto ham, bu yer ham encoding/json.Marshal
// (map kalitlari alifbo tartibida, ixcham) ishlatadi.
func (t *sqliteTx) HasLaterLedgerEntry(ctx context.Context, checks []storage.LaterLedgerEntryCheck) ([]storage.LaterMovement, error) {
	out := make([]storage.LaterMovement, len(checks))
	for i, c := range checks {
		table := LedgerTable(c.Ledger)
		subconto := c.Subconto
		if subconto == nil {
			subconto = map[string]string{}
		}
		subJSON, err := json.Marshal(subconto)
		if err != nil {
			return nil, fmt.Errorf("sqlite: HasLaterLedgerEntry (ledger %q): subconto seriализация xatosi: %w", c.Ledger, err)
		}
		later := colPeriod + " > ?"
		qargs := []any{c.Account, string(subJSON), c.Account, string(subJSON), c.ExcludeRecorderID, formatTime(c.AfterPeriod)}
		if c.AfterID != "" {
			later = "(" + colPeriod + " > ? OR (" + colPeriod + " = ? AND id > ?))"
			qargs = append(qargs, formatTime(c.AfterPeriod), strings.ToLower(c.AfterID))
		}
		q := fmt.Sprintf(
			`SELECT %s FROM %s WHERE ((debit_account = ? AND subconto_dt = ?) OR (credit_account = ? AND subconto_ct = ?)) AND %s <> ? AND %s LIMIT 1`,
			colRecorderID, table, colRecorderID, later,
		)
		var blockingID string
		err = t.tx.QueryRowContext(ctx, q, qargs...).Scan(&blockingID)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			out[i] = storage.LaterMovement{Found: false}
		case err != nil:
			return nil, fmt.Errorf("sqlite: HasLaterLedgerEntry (ledger %q): %w", c.Ledger, translateError(err))
		default:
			out[i] = storage.LaterMovement{Found: true, BlockingRecorderID: blockingID}
		}
	}
	return out, nil
}

// NextNumber — postgres tengdoshi bilan bir xil semantika (UPSERT +
// RETURNING; SQLite 3.35+). Qulflash alohida kerak emas: yozuv tranzaksiyasi
// SQLite'da baribir yagona (BEGIN IMMEDIATE, qarang Tx.Lock izohi).
func (t *sqliteTx) NextNumber(ctx context.Context, docType, periodKey string) (int64, error) {
	const q = `INSERT INTO ` + docNumberTable + ` (doc_type, period_key, last_no)
VALUES (?, ?, 1)
ON CONFLICT (doc_type, period_key) DO UPDATE SET last_no = last_no + 1
RETURNING last_no`
	var n int64
	if err := t.tx.QueryRowContext(ctx, q, docType, periodKey).Scan(&n); err != nil {
		return 0, fmt.Errorf("sqlite: NextNumber (%s/%s): %w", docType, periodKey, translateError(err))
	}
	return n, nil
}

// RaiseNumber - storage.NumberRaiser.
func (t *sqliteTx) RaiseNumber(ctx context.Context, docType, periodKey string, last int64) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO `+docNumberTable+` (doc_type, period_key, last_no) VALUES (?, ?, ?)
ON CONFLICT (doc_type, period_key) DO UPDATE SET last_no = max(last_no, excluded.last_no)`, docType, periodKey, last)
	if err != nil {
		return fmt.Errorf("sqlite: RaiseNumber (%s/%s): %w", docType, periodKey, translateError(err))
	}
	return nil
}

func (t *sqliteTx) Commit(ctx context.Context) error {
	defer t.forgetAltered()
	if err := t.e.writeVersions(ctx, t.tx, t.hist); err != nil {
		_ = t.tx.Rollback()
		return err
	}
	return translateError(t.tx.Commit())
}
func (t *sqliteTx) Rollback(ctx context.Context) error {
	defer t.forgetAltered()
	return translateError(t.tx.Rollback())
}

func (t *sqliteTx) forgetAltered() {
	if len(t.altered) > 0 {
		t.e.forgetColumns(t.altered...)
	}
}

// sqliteTechnicalOrderCol — tartiblashda asl (binar) ko'rinishi qoladigan texnik ustunlar (indeks ishlatilsin).
var sqliteTechnicalOrderCol = map[string]bool{"id": true, "doc_id": true, "recorder_id": true, "recorder_type": true, "period": true, "created_at": true, "updated_at": true, "month": true}

// orderKeySQL — standart tartib (storage.OrderKey, B65): bo'sh qiymatlar oxirida, matn registrga sezgir emas,
// decimal sonli (IRM_DEC kollatsiyasi).
func orderKeySQL(cols map[string]column, q storage.Query) ([]string, error) {
	var out []string
	for _, k := range q.OrderKeys {
		col, err := lookupColumn(cols, q.Table, k.Column)
		if err != nil {
			return nil, err
		}
		name := sqliteColumnName(k.Column)
		dir := ""
		if k.Desc != q.OrderDesc {
			dir = " DESC"
		}
		out = append(out, "("+name+" IS NULL OR "+name+" = '')")
		switch col.kind {
		case kindDecimal:
			out = append(out, name+" COLLATE IRM_DEC"+dir)
		case kindText:
			out = append(out, "irm_lower("+name+")"+dir, name+dir)
		default:
			out = append(out, name+dir)
		}
	}
	return out, nil
}
