// Package postgres — StorageEngine'ning PostgreSQL backend'i (§1-qavat: Faza 1
// MVP faqat markaziy PostgreSQL, Client-Server rejim).
//
// Bu paket "qanday yozish kerak"ni biladi: SQL dialekt, jadval nomlash,
// tip xaritalash, FK/indeks strategiyasi. metadata paketini IMPORT qiladi
// (chegaraning bitta tomoni — StorageEngine metadata'ni biladi, lekin
// aksincha emas: metadata paketi hech qachon storage'ni import qilmaydi).
package postgres

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// maxPgIdent — PostgreSQL identifikator chegarasi (NAMEDATALEN=64, 63 foydali
// bayt).
const maxPgIdent = 63

// safeIdent — bir nechta qismni "_" bilan birlashtirib, kichik harfga
// aylantiradi (PostgreSQL keltirilmagan identifikatorlarni shunday qiladi —
// va metadata qatlami nomlarni AYNAN shu tekislikda, registrga sezgir emas
// holda solishtiradi, demak SQL nomi ham shunday bo'lishi shart).
//
// Natija 63 baytdan oshsa (masalan uzun hujjat nomi + uzun tabel qism nomi —
// ikkalasi ham metadata darajasida 48 belgigacha ruxsat etilgan, demak
// yig'indisi oshib ketishi MUMKIN), qisqartirilib FNV-32 xash bilan
// tugallanadi — uzunlik chegarasi tufayli yuzaga kelishi mumkin bo'lgan
// (ehtimoli juda past, lekin nazariy mavjud) to'qnashuvning oldi olinadi.
func safeIdent(parts ...string) string {
	full := strings.ToLower(strings.Join(parts, "_"))
	if len(full) <= maxPgIdent {
		return full
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(full))
	suffix := fmt.Sprintf("_%08x", h.Sum32())
	keep := maxPgIdent - len(suffix)
	return full[:keep] + suffix
}

// Jadval nomlash — har obyekt turi uchun alohida prefiks, kolliziyasiz.
func CatalogTable(name string) string  { return safeIdent("catalog", name) }
func RegisterTable(name string) string { return safeIdent("register", name) }
func DocumentTable(name string) string { return safeIdent("document", name) }
func TaskTable(name string) string     { return safeIdent("task", name) }

// CalcRegisterTable — hisob-kitob registri (CalculationRegister) jadvali.
func CalcRegisterTable(name string) string { return safeIdent("calc", name) }
func DocumentSectionTable(doc, sec string) string {
	return safeIdent("document", doc, sec)
}
func ChartTable(name string) string  { return safeIdent("chart", name) }
func LedgerTable(name string) string { return safeIdent("ledger", name) }

// InfoRegisterTable — ma'lumot registri (InformationRegister, 2026-09-14).
// Alohida `info_` prefiksi: `register_`/`ledger_` Append-Only qoidalari
// (isAppendOnly, recorder_id bilan DeleteWhere istisnosi) bu jadvallarga
// tegishli emas — ular o'z qoidalariga ega (storage.Engine.Upsert doc-izohi).
func InfoRegisterTable(name string) string { return safeIdent("info", name) }

// implicit ustun nomlari — reservedFieldNames (metadata/loader.go) bilan mos:
// foydalanuvchi maydonlari bular bilan hech qachon to'qnashmaydi (metadata
// qatlami buni fail-fast tekshiradi), shuning uchun bu yerda xavfsiz.
const (
	colID           = "id"
	colVersion      = "version"
	colDeleted      = "deleted"
	colCompleted    = "completed"
	colCreatedAt    = "created_at"
	colUpdatedAt    = "updated_at"
	colPosted       = "posted"
	colState        = "state" // §10.1, faqat Document.States bo'sh bo'lmasa qo'shiladi
	colRecorderID   = "recorder_id"
	colRecorderType = "recorder_type"
	colLineNo       = "line_no"
	colMovementKind = "movement_kind" // accumulation registr harakati yo'nalishi (2026-09-19)
	colPeriod       = "period"
	colDocID        = "doc_id"
	colNumber       = "number" // hujjat raqami, FAQAT Document.Numbering bo'lsa (2026-09-17)
)

// docNumberTable — hujjat raqamlari hisoblagichi (2026-09-17). Bitta qator =
// (hujjat turi, davr kaliti) juftligi; `NextNumber` shu qatorni UPSERT bilan
// bittaga oshirib, yangi qiymatni qaytaradi — tranzaksiya ichida, ya'ni
// bir vaqtda ikki foydalanuvchi bir xil raqam olmaydi.
//
// Jadval FAQAT kamida bitta hujjat `numbering:` e'lon qilgan bo'lsa
// yaratiladi (pay-as-you-go).
const docNumberTable = "irmoq_doc_numbers"

// docNumberCounterDDL — hisoblagich jadvali. period_key — "" (davrsiz),
// "2026" (yillik) yoki "2026-09" (oylik), qarang metadata.NumberingDef.
func docNumberCounterDDL() string {
	return createTable(docNumberTable, []string{
		"doc_type VARCHAR(63) NOT NULL",
		"period_key VARCHAR(16) NOT NULL",
		"last_no BIGINT NOT NULL",
		"PRIMARY KEY (doc_type, period_key)",
	})
}

// anyNumbering — sxemada raqamlash e'lon qilgan hujjat bormi.
func anyNumbering(reg *metadata.SchemaRegistry) bool {
	for _, d := range reg.Documents {
		if d.Numbering != nil {
			return true
		}
	}
	return false
}

// pgColumnType — metadata.DataType'ni PostgreSQL ustun tipiga o'giradi.
// Ushbu funksiya — metadata va SQL orasidagi YAGONA ko'prik: qolgan butun
// metadata paketi bu haqda hech narsa bilmaydi.
func pgColumnType(f metadata.FieldDef) (string, error) {
	switch f.Type {
	case metadata.TypeString:
		if f.Length > 0 {
			return fmt.Sprintf("VARCHAR(%d)", f.Length), nil
		}
		return "TEXT", nil
	case metadata.TypeInt64:
		return "BIGINT", nil
	case metadata.TypeDecimal:
		return fmt.Sprintf("NUMERIC(%d,%d)", f.Precision, f.Scale), nil
	case metadata.TypeBool:
		return "BOOLEAN", nil
	case metadata.TypeTimestamp:
		return "TIMESTAMPTZ", nil
	case metadata.TypeUUID:
		return "UUID", nil
	case metadata.TypeRef:
		return "UUID", nil
	case metadata.TypeEnum:
		// §12.2 "Перечисления": mahalliy qiymatlar ro'yxati — eng uzun qiymatga
		// mos VARCHAR (haqiqiy cheklov CHECK orqali, qarang: pgEnumCheck).
		n := 1 // himoya uchun: metadata qatlami values bo'sh bo'lishiga yo'l qo'ymaydi
		for _, v := range f.Values {
			if len(v) > n {
				n = len(v)
			}
		}
		return fmt.Sprintf("VARCHAR(%d)", n), nil
	default:
		return "", fmt.Errorf("postgres: FieldDef %q uchun noma'lum DataType: %v", f.Name, f.Type)
	}
}

// pgEnumCheck — enum ustuni uchun CHECK (col IN ('A','B',...)) qismini
// quradi. Qiymatlar metadata qatlamida identRe orqali allaqachon tekshirilgan
// (harf/raqam/pastki chiziq, maxsus belgi yo'q) — baribir himoya sifatida
// yagona tirnoqni ikkilantiramiz.
func pgEnumCheck(col string, values []string) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = "'" + strings.ReplaceAll(v, "'", "''") + "'"
	}
	return fmt.Sprintf("CHECK (%s IN (%s))", col, strings.Join(quoted, ", "))
}

// fkRef — bitta forward-declared FK cheklovi. Ikkinchi bosqichda (barcha
// jadvallar allaqachon yaratilgandan keyin) qo'shiladi — shu bilan
// forward/aylanma (circular) referensiyalar tabiiy hal bo'ladi.
type fkRef struct {
	fromTable, fromColumn string
	toTable               string
	onDelete              string // "RESTRICT" | "CASCADE" | "SET NULL"
}

// DDL — generatsiya qilingan barcha SQL bayonotlari, ikki bosqichga
// ajratilgan: avval jadvallar (FK'siz), keyin FK cheklovlari.
type DDL struct {
	CreateTables   []string
	CreateIndexes  []string
	AddForeignKeys []string
}

// Statements — CREATE TABLE, keyin CREATE INDEX, keyin ALTER TABLE ADD
// CONSTRAINT tartibida, ijro qilishga tayyor.
func (d DDL) Statements() []string {
	out := make([]string, 0, len(d.CreateTables)+len(d.CreateIndexes)+len(d.AddForeignKeys))
	out = append(out, d.CreateTables...)
	out = append(out, d.CreateIndexes...)
	out = append(out, d.AddForeignKeys...)
	return out
}

// GenerateDDL — *metadata.SchemaRegistry'dan to'liq PostgreSQL DDL quradi.
//
// Ikki bosqich:
//  1. Har bir obyekt uchun CREATE TABLE (FK cheklovlarisiz — faqat UUID
//     ustun). Shu bosqichda forward/aylanma referensiyalar muammo emas.
//  2. Barcha jadvallar mavjud bo'lgandan keyin ALTER TABLE ADD CONSTRAINT —
//     FK'lar shu yerda qo'shiladi.
func GenerateDDL(reg *metadata.SchemaRegistry) (DDL, error) {
	var d DDL
	var fks []fkRef

	for _, name := range sortedKeys2(reg.Catalogs) {
		stmt, tfks, err := catalogDDL(reg.Catalogs[name])
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmt)
		fks = append(fks, tfks...)
	}

	// Konstantalar (2026-12-01): bitta qatorli jadval, ustunlar NULL qabul qiladi.
	if len(reg.Constants) > 0 {
		stmt, tfks, err := constantsDDL(reg.Constants)
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmt)
		fks = append(fks, tfks...)
	}

	for _, name := range sortedKeys2(reg.Tasks) {
		stmt, tfks, err := taskDDL(reg.Tasks[name])
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmt)
		fks = append(fks, tfks...)
	}

	for _, name := range sortedKeys2(reg.CalculationRegisters) {
		stmt, idx, tfks, err := calcRegisterDDL(reg.CalculationRegisters[name])
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmt)
		d.CreateIndexes = append(d.CreateIndexes, idx...)
		fks = append(fks, tfks...)
	}

	for _, name := range sortedKeys2(reg.Registers) {
		stmt, idx, tfks, err := registerDDL(reg.Registers[name])
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmt)
		d.CreateIndexes = append(d.CreateIndexes, idx...)
		fks = append(fks, tfks...)
		if reg.Registers[name].Totals {
			tstmt, err := registerTotalsDDL(reg.Registers[name])
			if err != nil {
				return DDL{}, err
			}
			d.CreateTables = append(d.CreateTables, tstmt)
		}
	}

	for _, name := range sortedKeys2(reg.InformationRegisters) {
		stmt, idx, tfks, err := informationRegisterDDL(reg.InformationRegisters[name])
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmt)
		d.CreateIndexes = append(d.CreateIndexes, idx...)
		fks = append(fks, tfks...)
	}

	if anyNumbering(reg) {
		d.CreateTables = append(d.CreateTables, docNumberCounterDDL())
	}

	for _, name := range sortedKeys2(reg.Documents) {
		stmts, idx, tfks, err := documentDDL(reg.Documents[name])
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmts...)
		d.CreateIndexes = append(d.CreateIndexes, idx...)
		fks = append(fks, tfks...)
	}

	for _, name := range sortedKeys2(reg.ChartsOfAccounts) {
		stmt, tfks, err := chartDDL(reg.ChartsOfAccounts[name])
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmt)
		fks = append(fks, tfks...)
	}

	for _, name := range sortedKeys2(reg.AccountingRegisters) {
		stmt, idx, tfks, err := accountingRegisterDDL(reg.AccountingRegisters[name])
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmt)
		d.CreateIndexes = append(d.CreateIndexes, idx...)
		fks = append(fks, tfks...)
		if reg.AccountingRegisters[name].Totals {
			tstmt, err := ledgerTotalsDDL(reg.AccountingRegisters[name])
			if err != nil {
				return DDL{}, err
			}
			d.CreateTables = append(d.CreateTables, tstmt)
		}
	}

	sort.Slice(fks, func(i, j int) bool {
		if fks[i].fromTable != fks[j].fromTable {
			return fks[i].fromTable < fks[j].fromTable
		}
		return fks[i].fromColumn < fks[j].fromColumn
	})
	for i, fk := range fks {
		d.AddForeignKeys = append(d.AddForeignKeys, fmt.Sprintf(
			"ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s(%s) ON DELETE %s;",
			fk.fromTable,
			safeIdent("fk", fk.fromTable, fk.fromColumn, fmt.Sprint(i)),
			fk.fromColumn, fk.toTable, colID, fk.onDelete,
		))
	}

	for _, n := range sortedKeys2(reg.InformationRegisters) {
		if reg.InformationRegisters[n].AuditTrail {
			stmts := auditTableDDL()
			d.CreateTables = append(d.CreateTables, stmts[0])
			d.CreateIndexes = append(d.CreateIndexes, stmts[1])
			break
		}
	}
	// ПВХ ustunlari (JSONB) uchun GIN indeks: xususiyat bo'yicha filtr (`col @> {...}`) shundan foydalanadi (2026-10-02).
	for _, n := range sortedKeys2(reg.Catalogs) {
		d.CreateIndexes = append(d.CreateIndexes, charIndexes(CatalogTable(n), reg.Catalogs[n].Attributes)...)
	}
	for _, n := range sortedKeys2(reg.Tasks) {
		d.CreateIndexes = append(d.CreateIndexes, charIndexes(TaskTable(n), reg.Tasks[n].HeaderFields)...)
	}
	for _, n := range sortedKeys2(reg.Documents) {
		d.CreateIndexes = append(d.CreateIndexes, charIndexes(DocumentTable(n), reg.Documents[n].HeaderFields)...)
	}
	// E'lon qilingan indekslar va noyoblik (B66, `indexes:`).
	for _, ix := range storage.DeclaredIndexes(reg, indexNaming()) {
		d.CreateIndexes = append(d.CreateIndexes, ix.SQL())
	}
	return d, nil
}

// ---------------------------------------------------------------------------
// Catalog
// ---------------------------------------------------------------------------

func constantsDDL(consts []metadata.ConstantDef) (string, []fkRef, error) {
	table := metadata.ConstantsTable
	cols := []string{colID + " UUID PRIMARY KEY"}
	var fks []fkRef
	for _, c := range consts {
		col, fk, err := fieldColumn(table, c.Field, false)
		if err != nil {
			return "", nil, fmt.Errorf("Constant.%s: %w", c.Field.Name, err)
		}
		cols = append(cols, col)
		if fk != nil {
			fks = append(fks, *fk)
		}
	}
	cols = append(cols,
		colVersion+" BIGINT NOT NULL DEFAULT 1",
		colCreatedAt+" TIMESTAMPTZ NOT NULL DEFAULT now()",
		colUpdatedAt+" TIMESTAMPTZ NOT NULL DEFAULT now()",
	)
	return createTable(table, cols), fks, nil
}

func catalogDDL(c *metadata.CatalogDef) (string, []fkRef, error) {
	table := CatalogTable(c.Name)
	var cols []string
	var fks []fkRef

	cols = append(cols, colID+" UUID PRIMARY KEY")
	for _, f := range c.Attributes {
		col, fk, err := fieldColumn(table, f, true)
		if err != nil {
			return "", nil, fmt.Errorf("Catalog.%s: %w", c.Name, err)
		}
		cols = append(cols, col)
		if fk != nil {
			fks = append(fks, *fk)
		}
	}
	cols = append(cols,
		colVersion+" BIGINT NOT NULL DEFAULT 1",
		colDeleted+" BOOLEAN NOT NULL DEFAULT false",
		colCreatedAt+" TIMESTAMPTZ NOT NULL DEFAULT now()",
		colUpdatedAt+" TIMESTAMPTZ NOT NULL DEFAULT now()",
	)

	return createTable(table, cols), fks, nil
}

// ---------------------------------------------------------------------------
// CalculationRegister (hisob-kitob registri, 2026-10-02): hujjatga bo'ysunuvchi, Append-Only
// (faqat recorder_id bo'yicha o'chirish — Unpost). calculation_type — ПВР turlaridan biri (CHECK).
// ---------------------------------------------------------------------------

func calcRegisterDDL(r *metadata.CalculationRegisterDef) (string, []string, []fkRef, error) {
	if r.Chart() == nil {
		return "", nil, nil, fmt.Errorf("CalculationRegister.%s: hisob-kitob turlari rejasi (chart) bog'lanmagan", r.Name)
	}
	table := CalcRegisterTable(r.Name)
	types := make([]string, 0, len(r.Chart().Types))
	for _, t := range r.Chart().OrderedTypes() {
		types = append(types, t.Name)
	}
	cols := []string{
		colID + " UUID PRIMARY KEY",
		colRecorderID + " UUID NOT NULL",
		colRecorderType + " VARCHAR(48) NOT NULL",
		colLineNo + " INT NOT NULL",
		"calculation_type VARCHAR(64) NOT NULL " + pgEnumCheck("calculation_type", types),
		"period_start TIMESTAMPTZ NOT NULL",
		"period_end TIMESTAMPTZ NOT NULL",
		"registration_period TIMESTAMPTZ NOT NULL",
		"source_id UUID", // tuzatish (recalc) yozuvi uchun: qaysi yozuv uchun
	}
	var fks []fkRef
	for _, group := range [][]metadata.FieldDef{r.Attributes, r.Resources} {
		for _, f := range group {
			col, fk, err := fieldColumn(table, f, true)
			if err != nil {
				return "", nil, nil, fmt.Errorf("CalculationRegister.%s: %w", r.Name, err)
			}
			cols = append(cols, col)
			if fk != nil {
				fks = append(fks, *fk)
			}
		}
	}
	cols = append(cols, colCreatedAt+" TIMESTAMPTZ NOT NULL DEFAULT now()", "CHECK (period_end >= period_start)")
	idx := []string{
		fmt.Sprintf("CREATE INDEX %s ON %s (%s);", safeIdent("idx", table, "recorder"), table, colRecorderID),
		fmt.Sprintf("CREATE INDEX %s ON %s (calculation_type, period_start);", safeIdent("idx", table, "type_period"), table),
	}
	return createTable(table, cols), idx, fks, nil
}

// ---------------------------------------------------------------------------
// Task (Ichki topshiriq, 2026-10-02) — katalogga o'xshash jadval + `completed`
// ---------------------------------------------------------------------------

func taskDDL(t *metadata.TaskDef) (string, []fkRef, error) {
	table := TaskTable(t.Name)
	cols := []string{colID + " UUID PRIMARY KEY"}
	var fks []fkRef
	for _, f := range t.HeaderFields {
		col, fk, err := fieldColumn(table, f, true)
		if err != nil {
			return "", nil, fmt.Errorf("Task.%s: %w", t.Name, err)
		}
		cols = append(cols, col)
		if fk != nil {
			fks = append(fks, *fk)
		}
	}
	cols = append(cols,
		colCompleted+" BOOLEAN NOT NULL DEFAULT false",
		colVersion+" BIGINT NOT NULL DEFAULT 1",
		colDeleted+" BOOLEAN NOT NULL DEFAULT false",
		colCreatedAt+" TIMESTAMPTZ NOT NULL DEFAULT now()",
		colUpdatedAt+" TIMESTAMPTZ NOT NULL DEFAULT now()",
	)
	return createTable(table, cols), fks, nil
}

// ---------------------------------------------------------------------------
// Register (jamg'aruvchi registr — Balance/Turnover)
// ---------------------------------------------------------------------------

func registerDDL(r *metadata.RegisterDef) (string, []string, []fkRef, error) {
	table := RegisterTable(r.Name)
	var cols []string
	var fks []fkRef
	var dimCols []string

	cols = append(cols,
		colID+" UUID PRIMARY KEY",
		colRecorderID+" UUID NOT NULL",
		colRecorderType+" VARCHAR(48) NOT NULL",
		colLineNo+" INT NOT NULL",
		colPeriod+" TIMESTAMPTZ NOT NULL",
		// Yo'nalish (2026-09-19): faqat ikki qiymat. CHECK — OneBase'dagi
		// "Prixoddan boshqa hamma qiymat jim chiqim" tuzog'ining oldini oladi.
		colMovementKind+" VARCHAR(8) NOT NULL "+movementKindCheck(),
	)
	for _, f := range r.Dimensions {
		col, fk, err := fieldColumn(table, f, true)
		if err != nil {
			return "", nil, nil, fmt.Errorf("Register.%s: %w", r.Name, err)
		}
		cols = append(cols, col)
		dimCols = append(dimCols, pgColumnName(f.Name))
		if fk != nil {
			fks = append(fks, *fk)
		}
	}
	for _, f := range r.Resources {
		col, _, err := fieldColumn(table, f, true)
		if err != nil {
			return "", nil, nil, fmt.Errorf("Register.%s: %w", r.Name, err)
		}
		cols = append(cols, col)
	}
	for _, f := range r.Attributes {
		col, fk, err := fieldColumn(table, f, false)
		if err != nil {
			return "", nil, nil, fmt.Errorf("Register.%s: %w", r.Name, err)
		}
		cols = append(cols, col)
		if fk != nil {
			fks = append(fks, *fk)
		}
	}
	cols = append(cols, colCreatedAt+" TIMESTAMPTZ NOT NULL DEFAULT now()")
	// DIQQAT: bu jadvalda ATAYLAB "active"/toggle ustuni YO'Q va updated_at
	// YO'Q — Append-Only qarori (Sync Decision Log, Conflict Resolution)
	// shu yerda SXEMA DARAJASIDA mustahkamlanadi: qatorni "yashirish" yoki
	// o'zgartirish uchun ustun yo'q, faqat yangi (sторно) qator qo'shish
	// mumkin. Runtime'da ham Engine.Update bu jadvalga ErrAppendOnly
	// qaytaradi (qarang: postgres.go).

	var idx []string
	if len(dimCols) > 0 {
		idxName := safeIdent("idx", table, "balance")
		idx = append(idx, fmt.Sprintf(
			"CREATE INDEX %s ON %s (%s, %s);",
			idxName, table, strings.Join(dimCols, ", "), colPeriod,
		))
	}
	// Davr bo'yicha indeks (2026-09-19, benchmark): oy/davr oralig'idagi so'rovlar (qoldiq va aylanmalar,
	// jamlanma dumi) `(o'lchovlar, period)` indeksida period boshlovchi emas — butun jadval skanlanardi.
	idx = append(idx, fmt.Sprintf("CREATE INDEX %s ON %s (%s);", safeIdent("idx", table, "period"), table, colPeriod))
	// recorder_id indeksi (2026-10-01, OneBase tajribasi): Unpost `DeleteWhere(recorder_id=...)` va "kim yozgan"
	// so'rovlari butun jadvalni skanlamasin.
	idx = append(idx, fmt.Sprintf("CREATE INDEX %s ON %s (%s);", safeIdent("idx", table, "recorder"), table, colRecorderID))

	return createTable(table, cols), idx, fks, nil
}

// ---------------------------------------------------------------------------
// InformationRegister (ma'lumot registri, 2026-09-14)
// ---------------------------------------------------------------------------

// informationRegisterDDL — CLAUDE.md "InformationRegisterDef" dizayni:
// periodik — PRIMARY KEY (o'lchovlar..., period), faqat INSERT; noperiodik —
// PRIMARY KEY (o'lchovlar...), UPSERT, updated_at bilan. PK'da period
// O'LCHOVLARDAN KEYIN (dizayndagi "[period, dim...]" bilan bir xil
// yagonalik, lekin SliceLast'ning "o'lchov bo'yicha eng katta period"
// so'rovi uchun indeks tartibi to'g'ri).
//
// audit_trail: true — ATAYLAB xato: sys_audit_log trigger'i hali qurilmagan,
// audit talab qilingan registrning jim ravishda auditsiz ishlashi (GoBD/SOX
// maqsadiga zid) ishga tushishda rad etilishidan yomonroq.
//
// Recorder (hujjatga bo'ysunuvchi, 2026-09-14): recorder_id/recorder_type/
// line_no ustunlari va recorder_id indeksi (Unpost DELETE uchun). PK
// ATAYLAB o'zgarmaydi — bir xil o'lchov(+period) ikkinchi hujjat tomonidan
// yozilsa ErrDuplicate (1C'dagi unikallik nazorati; foydalanuvchi bilan
// kelishilgan).
func informationRegisterDDL(r *metadata.InformationRegisterDef) (string, []string, []fkRef, error) {
	table := InfoRegisterTable(r.Name)
	var cols, pk, idx []string
	var fks []fkRef

	if r.Recorder {
		cols = append(cols,
			colRecorderID+" UUID NOT NULL",
			colRecorderType+" VARCHAR(48) NOT NULL",
			colLineNo+" INT NOT NULL",
		)
		idx = append(idx, fmt.Sprintf("CREATE INDEX %s ON %s (%s);", safeIdent("idx", table, "recorder"), table, colRecorderID))
	}
	if r.Periodic {
		cols = append(cols, colPeriod+" TIMESTAMPTZ NOT NULL")
	}
	for _, group := range [][]metadata.FieldDef{r.Dimensions, r.Fields} {
		for _, f := range group {
			col, fk, err := fieldColumn(table, f, true)
			if err != nil {
				return "", nil, nil, fmt.Errorf("InformationRegister.%s: %w", r.Name, err)
			}
			cols = append(cols, col)
			if fk != nil {
				fks = append(fks, *fk)
			}
		}
	}
	for _, f := range r.Dimensions {
		pk = append(pk, pgColumnName(f.Name))
	}
	cols = append(cols, colCreatedAt+" TIMESTAMPTZ NOT NULL DEFAULT now()")
	if r.Periodic {
		pk = append(pk, colPeriod)
	} else {
		cols = append(cols, colUpdatedAt+" TIMESTAMPTZ NOT NULL DEFAULT now()")
	}
	cols = append(cols, fmt.Sprintf("PRIMARY KEY (%s)", strings.Join(pk, ", ")))
	return createTable(table, cols), idx, fks, nil
}

// ---------------------------------------------------------------------------
// Document (sarlavha + tabel qismlar)
// ---------------------------------------------------------------------------

// pgDocDateDefault - hujjat sanasi ustunining zaxira qiymati (devor soati).
const pgDocDateDefault = "(date_trunc('second', localtimestamp) AT TIME ZONE 'UTC')"

func documentDDL(d *metadata.DocumentDef) ([]string, []string, []fkRef, error) {
	d = d.DraftView() // töliq bölmagan qoralama saqlanadigan hujjatda ustunlar NULL qabul qiladi (0.60)
	table := DocumentTable(d.Name)
	var cols []string
	var fks []fkRef
	var idx []string

	cols = append(cols, colID+" UUID PRIMARY KEY")
	for _, f := range d.HeaderFields {
		col, fk, err := fieldColumn(table, f, true)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("Document.%s: %w", d.Name, err)
		}
		cols = append(cols, col)
		if fk != nil {
			fks = append(fks, *fk)
		}
		if f.IsIndexed {
			idx = append(idx, fmt.Sprintf(
				"CREATE INDEX %s ON %s (%s);",
				safeIdent("idx", table, f.Name), table, pgColumnName(f.Name),
			))
		}
	}
	// Hujjat raqami (2026-09-17) — FAQAT `numbering:` e'lon qilingan bo'lsa.
	// UNIQUE: raqam davr kalitini O'Z ICHIGA oladi (metadata.NumberingDef.
	// Format), shuning uchun oddiy ustun-darajasidagi unikal cheklov yetarli
	// va u hisoblagichdan mustaqil, BAZA darajasidagi kafolat beradi.
	if d.Numbering != nil {
		null := " NOT NULL" // assign: post — raqam o'tkazilguncha NULL (UNIQUE bir nechta NULL'ga yo'l qo'yadi)
		if d.Numbering.AssignOnPost {
			null = ""
		}
		cols = append(cols, fmt.Sprintf("%s VARCHAR(%d)%s UNIQUE", colNumber, d.Numbering.MaxLen(), null))
	}

	// Hujjat sanasi (2026-12-06, 1C "Дата документа", saqlash formati 4): "devor soati", har hujjatda.
	// document.Create doim beradi; DEFAULT - faqat zaxira (to'g'ridan-to'g'ri yozuv): sessiya mahalliy vaqti
	// soniyagacha, UTC deb belgilangan (devor soati).
	cols = append(cols, metadata.DocumentDateColumn+" TIMESTAMPTZ NOT NULL DEFAULT "+pgDocDateDefault)
	idx = append(idx, fmt.Sprintf("CREATE INDEX %s ON %s (%s);",
		safeIdent("idx", table, metadata.DocumentDateColumn), table, metadata.DocumentDateColumn))

	cols = append(cols,
		colPosted+" BOOLEAN NOT NULL DEFAULT false",
		colDeleted+" BOOLEAN NOT NULL DEFAULT false",
		colVersion+" BIGINT NOT NULL DEFAULT 1",
		colCreatedAt+" TIMESTAMPTZ NOT NULL DEFAULT now()",
		colUpdatedAt+" TIMESTAMPTZ NOT NULL DEFAULT now()",
	)

	// §10.1 State Machine — FAQAT States e'lon qilingan bo'lsa qo'shiladi
	// (pay-as-you-go: oddiy hujjatlar bu ustunni umuman ko'rmaydi). Birinchi
	// holat — boshlang'ich holat (DEFAULT), CHECK — pgEnumCheck bilan bir xil
	// mexanizm (enum'dagi kabi, chunki States ham mohiyatan mahalliy qiymatlar
	// ro'yxati).
	if len(d.States) > 0 {
		n := 1
		for _, s := range d.States {
			if len(s) > n {
				n = len(s)
			}
		}
		cols = append(cols, fmt.Sprintf("%s VARCHAR(%d) NOT NULL DEFAULT '%s' %s",
			colState, n, d.States[0], pgEnumCheck(colState, d.States)))
	}

	stmts := []string{createTable(table, cols)}

	for _, sec := range d.TabularOrder {
		secTable := DocumentSectionTable(d.Name, sec)
		secCols := []string{
			colDocID + " UUID NOT NULL",
			colLineNo + " INT NOT NULL",
		}
		for _, f := range d.TabularSections[sec] {
			col, fk, err := fieldColumn(secTable, f, true)
			if err != nil {
				return nil, nil, nil, fmt.Errorf("Document.%s.%s: %w", d.Name, sec, err)
			}
			secCols = append(secCols, col)
			if fk != nil {
				fks = append(fks, *fk)
			}
		}
		secCols = append(secCols, fmt.Sprintf("PRIMARY KEY (%s, %s)", colDocID, colLineNo))
		stmts = append(stmts, createTable(secTable, secCols))
		fks = append(fks, fkRef{fromTable: secTable, fromColumn: colDocID, toTable: table, onDelete: "CASCADE"})
	}

	return stmts, idx, fks, nil
}

// ---------------------------------------------------------------------------
// ChartOfAccounts (schyotlar rejasi)
// ---------------------------------------------------------------------------

func chartDDL(c *metadata.ChartOfAccountsDef) (string, []fkRef, error) {
	table := ChartTable(c.Name)
	// 2026-09-18 (1C modeli): jadvalda IKKI tur hisob — oldindan belgilangan
	// (predefined=true, sxemadan seed qilinadi, `name` — skript uchun
	// identifikator, deterministik UUID) va buxgalter dasturda qo'shgan
	// hisoblar (predefined=false, `name` NULL, UUIDv7). required_subconto —
	// subkonto turlari nomlarining JSON massivi (tartib muhim) — dasturda
	// qo'shilgan hisob uchun ham shu yerda saqlanadi. version — hisobni
	// tahrirlashda optimistic concurrency (Engine.Update).
	cols := []string{
		colID + " UUID PRIMARY KEY",
		"name VARCHAR(48) NULL UNIQUE",
		"code TEXT NOT NULL UNIQUE",
		"title TEXT NOT NULL",
		"is_group BOOLEAN NOT NULL DEFAULT false",
		"is_active BOOLEAN NOT NULL DEFAULT true",
		"parent_id UUID NULL",
		"predefined BOOLEAN NOT NULL DEFAULT false",
		"required_subconto TEXT NOT NULL DEFAULT '[]'",
		colVersion + " BIGINT NOT NULL DEFAULT 1",
		colCreatedAt + " TIMESTAMPTZ NOT NULL DEFAULT now()",
		colUpdatedAt + " TIMESTAMPTZ NOT NULL DEFAULT now()",
	}
	if c.HasOffBalance() {
		cols = append(cols, "off_balance BOOLEAN NOT NULL DEFAULT false")
	}
	fks := []fkRef{{fromTable: table, fromColumn: "parent_id", toTable: table, onDelete: "RESTRICT"}}
	return createTable(table, cols), fks, nil
}

// ---------------------------------------------------------------------------
// AccountingRegister (provodka / Buxgalteriya registri)
// ---------------------------------------------------------------------------

func accountingRegisterDDL(r *metadata.AccountingRegisterDef) (string, []string, []fkRef, error) {
	if r.Chart() == nil {
		return "", nil, nil, fmt.Errorf("AccountingRegister.%s: chart bog'lanmagan (Link bosqichi bajarilmaganmi?)", r.Name)
	}
	table := LedgerTable(r.Name)
	chartTable := ChartTable(r.Chart().Name)
	// Balansdan taşqari hisob provodkasida bitta tomon böş; bunday hisobi yöq rejada ustunlar avvalgidek NOT NULL.
	sideNull := " NOT NULL"
	if r.Chart().HasOffBalance() {
		sideNull = " NULL"
	}

	cols := []string{
		colID + " UUID PRIMARY KEY",
		colRecorderID + " UUID NOT NULL",
		colRecorderType + " VARCHAR(48) NOT NULL",
		colLineNo + " INT NOT NULL",
		colPeriod + " TIMESTAMPTZ NOT NULL",
		"debit_account UUID" + sideNull,
		"credit_account UUID" + sideNull,
		"subconto_dt JSONB NOT NULL DEFAULT '{}'::jsonb",
		"subconto_ct JSONB NOT NULL DEFAULT '{}'::jsonb",
	}
	fks := []fkRef{
		{fromTable: table, fromColumn: "debit_account", toTable: chartTable, onDelete: "RESTRICT"},
		{fromTable: table, fromColumn: "credit_account", toTable: chartTable, onDelete: "RESTRICT"},
	}

	for _, f := range r.Resources {
		col, _, err := fieldColumn(table, f, true)
		if err != nil {
			return "", nil, nil, fmt.Errorf("AccountingRegister.%s: %w", r.Name, err)
		}
		cols = append(cols, col)
	}
	for _, f := range r.Attributes {
		col, fk, err := fieldColumn(table, f, false)
		if err != nil {
			return "", nil, nil, fmt.Errorf("AccountingRegister.%s: %w", r.Name, err)
		}
		cols = append(cols, col)
		if fk != nil {
			fks = append(fks, *fk)
		}
	}
	cols = append(cols, colCreatedAt+" TIMESTAMPTZ NOT NULL DEFAULT now()")
	// Register'dagi kabi: ATAYLAB active/updated_at yo'q — Append-Only.

	idx := []string{
		fmt.Sprintf("CREATE INDEX %s ON %s USING GIN (subconto_dt jsonb_path_ops);", safeIdent("idx", table, "subconto_dt"), table),
		fmt.Sprintf("CREATE INDEX %s ON %s USING GIN (subconto_ct jsonb_path_ops);", safeIdent("idx", table, "subconto_ct"), table),
		fmt.Sprintf("CREATE INDEX %s ON %s (debit_account, %s);", safeIdent("idx", table, "debit_period"), table, colPeriod),
		fmt.Sprintf("CREATE INDEX %s ON %s (credit_account, %s);", safeIdent("idx", table, "credit_period"), table, colPeriod),
		fmt.Sprintf("CREATE INDEX %s ON %s (%s);", safeIdent("idx", table, "recorder"), table, colRecorderID),
	}

	return createTable(table, cols), idx, fks, nil
}

// ---------------------------------------------------------------------------
// Umumiy yordamchilar
// ---------------------------------------------------------------------------

// pgColumnName — FieldDef.Name'ni ustun nomiga o'giradi (kichik harf —
// metadata darajasidagi registrga-sezgir-emas unikallik bilan mos).
func pgColumnName(name string) string { return strings.ToLower(name) }

// fieldColumn — bitta FieldDef'dan "ustun_nomi TIP [NOT NULL]" qatorini va
// (agar ref bo'lsa) FK yozuvini quradi.
func fieldColumn(table string, f metadata.FieldDef, notNull bool) (string, *fkRef, error) {
	if (f.Optional || f.GroupOptional) && f.Type != metadata.TypeString {
		notNull = false // ixtiyoriy maydon (2026-12-01): NULL — qiymat yo'q (havolada FK saqlanadi); matn — ""
	}
	// ПВХ (chart_of_characteristics) havolasi — FK emas: dinamik xususiyatlar kanonik JSONB sifatida (2026-10-02).
	if _, ok := f.RefChartOfCharacteristics(); ok && f.Type == metadata.TypeRef {
		return pgColumnName(f.Name) + " JSONB NOT NULL DEFAULT '{}'", nil, nil
	}
	// P10 (2026-12-02): "Har qanday hujjat" tarkibiy havolasi (`Document.*` / `refs: [...]`) —
	// ikki ustun: `<nom>` (UUID) + `<nom>_type` (TEXT), FK yo'q.
	if f.IsAnyDocRef() {
		c := pgColumnName(f.Name)
		nn := ""
		if notNull {
			nn = " NOT NULL"
		}
		return c + " UUID" + nn + ",\n  " + c + "_type TEXT" + nn, nil, nil
	}
	typ, err := pgColumnType(f)
	if err != nil {
		return "", nil, err
	}
	col := pgColumnName(f.Name) + " " + typ
	if notNull {
		col += " NOT NULL"
	}
	if f.Type == metadata.TypeEnum {
		col += " " + pgEnumCheck(pgColumnName(f.Name), f.Values)
	}

	var fk *fkRef
	if f.Type == metadata.TypeRef {
		target := refTargetTable(f)
		if target == "" {
			return "", nil, fmt.Errorf("maydon %q: ref nishoni Link bosqichida hal qilinmagan", f.Name)
		}
		fk = &fkRef{fromTable: table, fromColumn: pgColumnName(f.Name), toTable: target, onDelete: "RESTRICT"}
	}
	return col, fk, nil
}

func refTargetTable(f metadata.FieldDef) string {
	if c, ok := f.RefCatalog(); ok {
		return CatalogTable(c.Name)
	}
	if d, ok := f.RefDocument(); ok {
		return DocumentTable(d.Name)
	}
	if c, ok := f.RefChartOfAccounts(); ok {
		return ChartTable(c.Name)
	}
	return ""
}

func createTable(table string, cols []string) string {
	return fmt.Sprintf("CREATE TABLE %s (\n  %s\n);", table, strings.Join(cols, ",\n  "))
}

func sortedKeys2[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// movementKindCheck — movement_kind ustuni uchun CHECK (faqat receipt/expense).
func movementKindCheck() string {
	q := make([]string, len(metadata.MovementKinds))
	for i, k := range metadata.MovementKinds {
		q[i] = "'" + k + "'"
	}
	return "CHECK (" + colMovementKind + " IN (" + strings.Join(q, ", ") + "))"
}

// charIndexes — ПВХ maydonlari uchun `CREATE INDEX ... USING GIN (col jsonb_path_ops)`.
func charIndexes(table string, fields []metadata.FieldDef) []string {
	var out []string
	for _, f := range fields {
		if _, ok := f.RefChartOfCharacteristics(); ok && f.Type == metadata.TypeRef {
			out = append(out, fmt.Sprintf("CREATE INDEX %s ON %s USING GIN (%s jsonb_path_ops);", safeIdent("idx", table, f.Name, "gin"), table, pgColumnName(f.Name)))
		}
	}
	return out
}
