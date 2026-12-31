// Package sqlite — StorageEngine'ning ikkinchi backend'i (ROADMAP.md §2.3,
// Bosqich C, 2026-09-06): .exe sifatida tarqatiladigan, serversiz, yakka
// foydalanuvchi o'rnatishi uchun (PostgreSQL alohida server talab qiladi —
// "ikki klik bilan ishlaydigan dastur" tushunchasiga zid).
//
// # Hozirgi holat (2026-09-14)
//
// ddl.go — metadata.SchemaRegistry'dan SQLite DDL matnini quruvchi SOF mantiq
// (drayverga bog'liq emas). sqlite.go — storage.Engine/Tx kontraktining
// runtime implementatsiyasi, `modernc.org/sqlite` (pure Go, CGo yo'q,
// AGENTS.md rule 2) ustida. 2026-09-06'da Engine/Tx cloud sandbox'ning
// tarmoq cheklovi tufayli (modul yuklab olinmadi) qoldirilgan edi —
// 2026-09-14'da foydalanuvchining o'z mashinasida (tarmoq ochiq) yozildi.
// Drayver xatti-harakati TAXMIN qilinmadi, alohida prototip bilan SINAB
// aniqlandi (qarang: CLAUDE.md, "Bosqich C — Engine/Tx").
//
// # SQLite dialekti — PostgreSQL'dan MUHIM farqlar (barchasi ataylab, quyida izohlangan)
//
//  1. **Decimal ustunlar — ATAYLAB "TEXT", "NUMERIC(p,s)" EMAS.** SQLite'da
//     ustun turi "tur affinligi"ni belgilaydi, qattiq tur emas: e'lon
//     qilingan tur nomida "INT"/"CHAR"/"CLOB"/"TEXT"/"BLOB"/"REAL"/"FLOA"/
//     "DOUB" satrlaridan BIRI ham bo'lmasa — u NUMERIC affinligiga tushadi,
//     bu esa "10.50" kabi matnni JIM RAVISHDA IEEE-754 float'ga aylantirib
//     qo'yadi! Bu — loyihaning "hech qachon pul uchun float64 emas"
//     BUZILMAYDIGAN qoidasini (AGENTS.md rule 1) STORAGE DARAJASIDA butunlay
//     buzgan bo'lardi. Shuning uchun decimal ustun turi — "DECIMAL_TEXT(p,s)":
//     nomida "TEXT" bor va "INT"/"REAL"/"FLOA"/"DOUB" yo'q, demak SQLite
//     qoidasiga ko'ra TEXT affinligi (hech qachon songa aylantirilmaydi —
//     prototipda typeof() bilan tasdiqlangan), shu bilan birga e'lon qilingan
//     tur matni (p,s bilan) PRAGMA table_info/ColumnTypes orqali o'qiladi —
//     sqlite.go shu shkala bo'yicha qiymatni yozishda kanonik ko'rinishga
//     keltiradi (StringFixed(s)) va yig'indini ANIQ int64 arifmetikasi bilan
//     hisoblaydi (SQLite'ning SUM(TEXT)i float qaytaradi — prototipda
//     float64 sifatida tasdiqlangan).
//  2. **Timestamp ustunlar — "TIMESTAMP_TEXT" (TEXT affinligi, UTC, qat'iy
//     bir xil uzunlikdagi format — sqlite.go, timeLayout).** Drayverning
//     "avtomatik" time.Time konversiyasiga TAYANILMAYDI: prototipda
//     tasdiqlandi — modernc time.Time'ni Go'ning String() ko'rinishida
//     ("2026-09-14 10:30:00.0000005 +0000 UTC") yozadi. Go tomonida ANIQ
//     formatlanadi va time.Parse bilan o'qiladi. time.RFC3339Nano EMAS —
//     u oxirgi nollarni tashlaydi va leksikografik tartibni buzadi; qat'iy
//     9 xonali format bilan leksikografik tartib = xronologik tartib, oddiy
//     TEXT solishtirish (`>`, `<`, `ORDER BY`) to'g'ri ishlaydi. Alohida tur
//     nomi scan paytida matn ustunini vaqt ustunidan ajratish uchun kerak.
//  3. **Subconto (`subconto_dt`/`subconto_ct`) — "TEXT" (JSONB emas, SQLite'da
//     bunday tur yo'q).** PostgreSQL'da subconto tengligi JSONB'ning
//     STRUKTURAVIY tengligiga tayanadi — SQLite'da esa buning o'rniga Go
//     tomonidagi KANONIK (kalitlari alifbo tartibida) JSON seriализация
//     (`encoding/json.Marshal` map ustida) YOZISH VAQTIDA ham, SO'ROV
//     VAQTIDA ham QAT'IY BIR XIL qo'llanilishi sharti bilan oddiy TEXT `=`
//     solishtirish YETARLI (`posting/post.go`ning `marshalSubconto`si va
//     `document/document.go`ning `unmarshalSubconto`si ALLAQACHON shu
//     kanonikallashtirish qoidasiga amal qiladi). GIN indeksining SQLite
//     tengdoshi ATAYLAB QO'SHILMAGAN — hozircha subconto ustida FAQAT aniq
//     tenglik (`HasLaterLedgerEntry`) so'raladi, funksional/JSON-ichki-yo'l
//     qidiruvi yo'q.
//  4. **Foreign Key cheklovlari — CREATE TABLE ICHIDA, PostgreSQL'dagidek
//     ALOHIDA "ALTER TABLE ADD CONSTRAINT" bosqichisiz.** SQLite'ning o'zi
//     `ALTER TABLE`orqali FK QO'SHISHNI qo'llab-quvvatlamaydi (faqat RENAME/
//     ADD COLUMN/DROP COLUMN) — lekin buning ORNIga SQLite forward-referens
//     FK'larga (nishon jadval CREATE TABLE vaqtida hali mavjud bo'lmasa ham)
//     to'liq ruxsat beradi (cheklov faqat DML ijrosida, `PRAGMA foreign_keys
//     = ON` yoqilgan bo'lsa, tekshiriladi) — demak PostgreSQL'dagi "avval
//     BARCHA jadval, keyin BARCHA FK" ikki bosqichli naqshga umuman ehtiyoj
//     yo'q, oddiy BITTA bosqich yetarli.
//  5. **`PRAGMA foreign_keys = ON;`** — SQLite'da FK cheklovlari HAR BIR
//     ULANISHDA ALOHIDA yoqilishi SHART (fayl darajasida saqlanmaydi,
//     standart — o'chirilgan). Bu — runtime (kelajakdagi sqlite.go)
//     mas'uliyati, shu yerda faqat eslatma sifatida qayd etilgan.
//  6. **VARCHAR(n) uzunlik cheklovi SQLite'da UMUMAN TEKSHIRILMAYDI**
//     (TEXT — chegarasiz, "tur affinligi" tizimining o'zi uzunlikni
//     bilmaydi). Bu — PostgreSQL bilan ATAYLAB QABUL QILINGAN, kelajakda
//     hujjatlashtiriladigan xatti-harakat farqi: agar uzunlik chinakam
//     BAZA DARAJASIDA majburiy bo'lishi kerak bo'lsa, bu — metadata yoki
//     Engine darajasidagi (Go kodida) qo'shimcha validatsiya bo'lishi kerak
//     (hozircha qurilmagan, PostgreSQL ham bunga tayanmaydi — chaqiruvchi
//     qatlam allaqachon `FieldDef.Length`ni tekshirmaydi).
//  7. **`created_at`/`updated_at` ustunlarida ATAYLAB `DEFAULT` YO'Q**
//     (PostgreSQL'dagi `DEFAULT now()`dan farqli). Sabab — band 2 bilan
//     bir xil: SQLite'ning o'ziga xos `datetime('now')` ifodasi bizning
//     RFC3339Nano+UTC formatimizga (soat mintaqa belgisi, nanosekund) mos
//     kelmaydi. Bu ustunlarga qiymat berish — sqlite.go'ning ishi (har
//     Insert/Update'da, jadvalda shu ustun bo'lsa, Go tomonidan aniq
//     formatlanadi), DDL darajasida emas.
package sqlite

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// maxSQLiteIdent — SQLite'ning o'zi identifikator uzunligiga qattiq chegara
// qo'ymaydi (amalda minglab belgigacha), lekin BACKEND'LAR ORASIDA BIR XIL
// jadval/ustun nomlarini kafolatlash uchun (bir xil sxema qaysi backend'da
// ishlatilishidan qat'iy nazar BIR XIL SQL identifikatorlarga ega bo'lishi
// kerak) `storage/postgres/ddl.go`dagi bilan AYNAN BIR XIL chegara va
// algoritm qo'llaniladi.
const maxSQLiteIdent = 63

// safeIdent — `storage/postgres/ddl.go`dagi bilan AYNAN BIR XIL (ataylab
// nusxa ko'chirilgan, import qilinmagan — ikkala backend ham bir-birining
// peer'i, birortasi ikkinchisini import qilmaydi, xuddi `posting`/`document`
// naqshiga o'xshab).
func safeIdent(parts ...string) string {
	full := strings.ToLower(strings.Join(parts, "_"))
	if len(full) <= maxSQLiteIdent {
		return full
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(full))
	suffix := fmt.Sprintf("_%08x", h.Sum32())
	keep := maxSQLiteIdent - len(suffix)
	return full[:keep] + suffix
}

// Jadval nomlash — `storage/postgres/ddl.go` bilan AYNAN BIR XIL konvensiya
// (bir xil sxema -> bir xil jadval nomlari, backend'dan qat'iy nazar).
func CatalogTable(name string) string  { return safeIdent("catalog", name) }
func TaskTable(name string) string     { return safeIdent("task", name) }
func RegisterTable(name string) string { return safeIdent("register", name) }
func DocumentTable(name string) string { return safeIdent("document", name) }
func DocumentSectionTable(doc, sec string) string {
	return safeIdent("document", doc, sec)
}
func ChartTable(name string) string  { return safeIdent("chart", name) }
func LedgerTable(name string) string { return safeIdent("ledger", name) }

// InfoRegisterTable — ma'lumot registri (2026-09-14), postgres bilan bir xil.
func InfoRegisterTable(name string) string { return safeIdent("info", name) }

// CalcRegisterTable — hisob-kitob registri (CalculationRegister) jadvali.
func CalcRegisterTable(name string) string { return safeIdent("calc", name) }

// implicit ustun nomlari — `storage/postgres/ddl.go` bilan bir xil (qarang
// o'sha yerdagi izoh: reservedFieldNames bilan mos, foydalanuvchi maydonlari
// bular bilan hech qachon to'qnashmaydi).
const (
	colID           = "id"
	colVersion      = "version"
	colDeleted      = "deleted"
	colCompleted    = "completed"
	colCreatedAt    = "created_at"
	colUpdatedAt    = "updated_at"
	colPosted       = "posted"
	colState        = "state"
	colRecorderID   = "recorder_id"
	colRecorderType = "recorder_type"
	colLineNo       = "line_no"
	colMovementKind = "movement_kind" // accumulation registr harakati yo'nalishi (2026-09-19)
	colPeriod       = "period"
	colDocID        = "doc_id"
	colNumber       = "number" // hujjat raqami, FAQAT Document.Numbering bo'lsa (2026-09-17)
)

// docNumberTable / docNumberCounterDDL / anyNumbering — postgres tengdoshi
// bilan AYNAN bir xil nom va tuzilma (ikkala backend bir xil sxemani bir xil
// nomlar bilan quradi, qarang TestGenerateDDL_TableNamesMatchPostgres).
const docNumberTable = "irmoq_doc_numbers"

func docNumberCounterDDL() string {
	return createTable(docNumberTable, []string{
		"doc_type TEXT NOT NULL",
		"period_key TEXT NOT NULL",
		"last_no INTEGER NOT NULL",
		"PRIMARY KEY (doc_type, period_key)",
	})
}

func anyNumbering(reg *metadata.SchemaRegistry) bool {
	for _, d := range reg.Documents {
		if d.Numbering != nil {
			return true
		}
	}
	return false
}

// E'lon qilingan tur nomlari — sqlite.go ustun turini scan/yozish paytida
// SHULAR orqali taniydi (parseDeclType). Affinlik qoidalari bo'yicha
// tanlangan — fayl boshidagi 1, 2-bandlar.
const (
	declDecimal   = "DECIMAL_TEXT" // + "(p,s)"
	declTimestamp = "TIMESTAMP_TEXT"
	declBoolean   = "BOOLEAN"
	declInteger   = "INTEGER"
)

// sqliteColumnType — metadata.DataType'ni SQLite ustun turiga o'giradi.
// Yuqoridagi fayl-darajasidagi izohda (band 1-2, 6) tushuntirilgan sabablar
// bilan bu funksiya `postgres.pgColumnType`dan SEZILARLI farq qiladi —
// ayniqsa decimal uchun (TEXT, hech qachon NUMERIC/REAL emas).
func sqliteColumnType(f metadata.FieldDef) (string, error) {
	switch f.Type {
	case metadata.TypeString:
		// SQLite'da uzunlik cheklovi yo'q (band 6) — VARCHAR(n) o'rniga
		// har doim oddiy TEXT (ikkalasi ham bir xil TEXT affinligiga ega,
		// lekin "TEXT" yozish uzunlik yo'qligini chalkashtirmasdan aniq
		// bildiradi).
		return "TEXT", nil
	case metadata.TypeInt64:
		return "INTEGER", nil
	case metadata.TypeDecimal:
		// MUHIM: "NUMERIC(p,s)" ATAYLAB YOZILMAYDI — qarang fayl boshidagi
		// 1-band izohi. "DECIMAL_TEXT(p,s)" — TEXT affinligi, shkala esa
		// e'lon qilingan tur matnida saqlanadi (sqlite.go, parseDeclType).
		return fmt.Sprintf("%s(%d,%d)", declDecimal, f.Precision, f.Scale), nil
	case metadata.TypeBool:
		// SQLite'da native BOOLEAN yo'q — "BOOLEAN" deb yozilsa ham u NUMERIC
		// affinligiga tushadi (chunki "BOOLEAN" so'zi INT/CHAR/CLOB/TEXT/
		// BLOB/REAL/FLOA/DOUB'dan birortasini o'z ichiga olmaydi) va Go
		// bool qiymati drayver orqali 0/1 INTEGER sifatida saqlanadi — bu
		// SQLite'ning O'ZI tavsiya qiladigan konvensiya, decimal'dagidek
		// pretsizion yo'qotish xavfi yo'q (0/1 — har doim aniq butun son).
		return "BOOLEAN", nil
	case metadata.TypeTimestamp:
		// Band 2: qat'iy formatlangan UTC matn, drayverga tayanilmaydi.
		return declTimestamp, nil
	case metadata.TypeUUID:
		return "TEXT", nil
	case metadata.TypeRef:
		return "TEXT", nil
	case metadata.TypeEnum:
		// Uzunlik SQLite'da ahamiyatsiz (band 6) — cheklovning o'zi
		// (qaysi qiymatlar ruxsat etilgan) faqat CHECK orqali, qarang
		// sqliteEnumCheck.
		return "TEXT", nil
	default:
		return "", fmt.Errorf("sqlite: FieldDef %q uchun noma'lum DataType: %v", f.Name, f.Type)
	}
}

// sqliteEnumCheck — `postgres.pgEnumCheck` bilan bir xil mantiq (CHECK
// (col IN ('A','B',...))) — SQLite CHECK cheklovini PostgreSQL bilan AYNAN
// bir xil sintaksisda qo'llab-quvvatlaydi.
func sqliteEnumCheck(col string, values []string) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = "'" + strings.ReplaceAll(v, "'", "''") + "'"
	}
	return fmt.Sprintf("CHECK (%s IN (%s))", col, strings.Join(quoted, ", "))
}

// sqliteDecimalCheck — decimal ustun qiymati KANONIK shaklda bo'lishini
// (2026-09-19) DB darajasida majburlaydi: ixtiyoriy minus, raqamlar, aynan
// `scale` xonali kasr ("-2.500", "10.50"; scale 0 — kasrsiz butun). Sabab:
// aniq yig'indi (sumExpr) nuqtani olib tashlab butun songa o'giradi — bir
// ustunda turli shkaladagi qiymat ("10.5" va "10.500") aralashsa, yig'indi
// JIM ravishda 10 barobar noto'g'ri chiqardi. Yozish yo'li (toDBValue) doim
// StringFixed(scale) beradi; CHECK esa qo'lda tahrir, import yoki kelajakdagi
// migratsiyadan himoya. NULL o'tadi (ustun NULL bo'lishi mumkin bo'lsa).
// Narxi — yozishda qator boshiga ~1 mks, o'qishga ta'siri yo'q (qarang CLAUDE.md).
func sqliteDecimalCheck(col string, scale int) string {
	conds := []string{
		fmt.Sprintf("%s NOT GLOB '*[^0-9.-]*'", col),                                             // faqat raqam, nuqta, minus
		fmt.Sprintf("(%s GLOB '[0-9]*' OR %s GLOB '-[0-9]*')", col, col),                         // kamida bitta raqam oldida
		fmt.Sprintf("length(%s) - length(replace(%s, '-', '')) = (%s GLOB '-*')", col, col, col), // minus faqat boshida, bitta
	}
	if scale > 0 {
		conds = append(conds,
			fmt.Sprintf("length(%s) - length(replace(%s, '.', '')) = 1", col, col), // aynan bitta nuqta
			fmt.Sprintf("substr(%s, length(%s) - %d, 1) = '.'", col, col, scale),   // aynan scale xonali kasr
		)
	} else {
		conds = append(conds, fmt.Sprintf("%s NOT GLOB '*.*'", col))
	}
	return "CHECK (" + strings.Join(conds, " AND ") + ")"
}

// inlineFK — CREATE TABLE ICHIDA to'g'ridan-to'g'ri yoziladigan FK bo'lagi
// (band 4: SQLite forward-referensga ruxsat beradi, ikki bosqichli
// ALTER TABLE naqshiga ehtiyoj yo'q).
type inlineFK struct {
	column   string
	toTable  string
	onDelete string // "RESTRICT" | "CASCADE" | "SET NULL"
}

func (fk inlineFK) clause() string {
	return fmt.Sprintf("FOREIGN KEY (%s) REFERENCES %s(%s) ON DELETE %s", fk.column, fk.toTable, colID, fk.onDelete)
}

// DDL — generatsiya qilingan barcha SQL bayonotlari. PostgreSQL'dagi
// `DDL.AddForeignKeys`ning SQLite tengdoshi YO'Q (band 4: FK'lar CREATE
// TABLE ICHIDA, alohida bosqich shart emas).
type DDL struct {
	CreateTables  []string
	CreateIndexes []string
}

// Statements — CREATE TABLE, keyin CREATE INDEX tartibida, ijro qilishga
// tayyor. Chaqiruvchi (kelajakdagi sqlite.go, `ApplyDDL`) BULARDAN OLDIN
// albatta `PRAGMA foreign_keys = ON;` bajarishi kerak (band 5).
func (d DDL) Statements() []string {
	out := make([]string, 0, len(d.CreateTables)+len(d.CreateIndexes))
	out = append(out, d.CreateTables...)
	out = append(out, d.CreateIndexes...)
	return out
}

// GenerateDDL — *metadata.SchemaRegistry'dan to'liq SQLite DDL quradi.
// PostgreSQL'dan farqli, BITTA bosqichda (band 4): har jadval o'z FK'lari
// bilan BIRGA, boshqa jadvallar hali yaratilmagan bo'lsa ham, xavfsiz
// generatsiya qilinadi.
func GenerateDDL(reg *metadata.SchemaRegistry) (DDL, error) {
	var d DDL

	for _, name := range sortedKeys2(reg.CalculationRegisters) {
		stmt, idx, err := calcRegisterDDL(reg.CalculationRegisters[name])
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmt)
		d.CreateIndexes = append(d.CreateIndexes, idx...)
	}
	for _, name := range sortedKeys2(reg.Tasks) {
		stmt, err := taskDDL(reg.Tasks[name])
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmt)
	}
	for _, name := range sortedKeys2(reg.Catalogs) {
		stmt, err := catalogDDL(reg.Catalogs[name])
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmt)
	}
	// Konstantalar (2026-12-01): bitta qatorli jadval, ustunlar NULL qabul qiladi.
	if len(reg.Constants) > 0 {
		stmt, err := constantsDDL(reg.Constants)
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmt)
	}

	for _, name := range sortedKeys2(reg.Registers) {
		stmt, idx, err := registerDDL(reg.Registers[name])
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmt)
		d.CreateIndexes = append(d.CreateIndexes, idx...)
		if reg.Registers[name].Totals {
			tstmt, err := registerTotalsDDL(reg.Registers[name])
			if err != nil {
				return DDL{}, err
			}
			d.CreateTables = append(d.CreateTables, tstmt)
		}
	}

	for _, name := range sortedKeys2(reg.InformationRegisters) {
		stmt, idx, err := informationRegisterDDL(reg.InformationRegisters[name])
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmt)
		d.CreateIndexes = append(d.CreateIndexes, idx...)
	}

	if anyNumbering(reg) {
		d.CreateTables = append(d.CreateTables, docNumberCounterDDL())
	}

	for _, name := range sortedKeys2(reg.Documents) {
		stmts, idx, err := documentDDL(reg.Documents[name])
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmts...)
		d.CreateIndexes = append(d.CreateIndexes, idx...)
	}

	for _, name := range sortedKeys2(reg.ChartsOfAccounts) {
		stmt, err := chartDDL(reg.ChartsOfAccounts[name])
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmt)
	}

	for _, name := range sortedKeys2(reg.AccountingRegisters) {
		stmt, idx, err := accountingRegisterDDL(reg.AccountingRegisters[name])
		if err != nil {
			return DDL{}, err
		}
		d.CreateTables = append(d.CreateTables, stmt)
		d.CreateIndexes = append(d.CreateIndexes, idx...)
		if reg.AccountingRegisters[name].Totals {
			tstmt, err := ledgerTotalsDDL(reg.AccountingRegisters[name])
			if err != nil {
				return DDL{}, err
			}
			d.CreateTables = append(d.CreateTables, tstmt)
		}
	}

	for _, n := range sortedKeys2(reg.InformationRegisters) {
		if reg.InformationRegisters[n].AuditTrail {
			stmts := auditTableDDL()
			d.CreateTables = append(d.CreateTables, stmts[0])
			d.CreateIndexes = append(d.CreateIndexes, stmts[1])
			break
		}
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

func constantsDDL(consts []metadata.ConstantDef) (string, error) {
	table := metadata.ConstantsTable
	cols := []string{colID + " TEXT PRIMARY KEY"}
	var fks []inlineFK
	for _, c := range consts {
		col, fk, err := fieldColumn(table, c.Field, false)
		if err != nil {
			return "", fmt.Errorf("Constant.%s: %w", c.Field.Name, err)
		}
		cols = append(cols, col)
		if fk != nil {
			fks = append(fks, *fk)
		}
	}
	cols = append(cols,
		colVersion+" INTEGER NOT NULL DEFAULT 1",
		colCreatedAt+" "+declTimestamp+" NOT NULL",
		colUpdatedAt+" "+declTimestamp+" NOT NULL",
	)
	for _, fk := range fks {
		cols = append(cols, fk.clause())
	}
	return createTable(table, cols), nil
}

func catalogDDL(c *metadata.CatalogDef) (string, error) {
	table := CatalogTable(c.Name)
	var cols []string
	var fks []inlineFK

	cols = append(cols, colID+" TEXT PRIMARY KEY")
	for _, f := range c.Attributes {
		col, fk, err := fieldColumn(table, f, true)
		if err != nil {
			return "", fmt.Errorf("Catalog.%s: %w", c.Name, err)
		}
		cols = append(cols, col)
		if fk != nil {
			fks = append(fks, *fk)
		}
	}
	cols = append(cols,
		colVersion+" INTEGER NOT NULL DEFAULT 1",
		colDeleted+" BOOLEAN NOT NULL DEFAULT 0",
		colCreatedAt+" "+declTimestamp+" NOT NULL",
		colUpdatedAt+" "+declTimestamp+" NOT NULL",
	)
	for _, fk := range fks {
		cols = append(cols, fk.clause())
	}

	return createTable(table, cols), nil
}

// calcRegisterDDL — postgres bilan bir xil shartlar (CHECK, indekslar); SQLite'da vaqt — matn.
func calcRegisterDDL(r *metadata.CalculationRegisterDef) (string, []string, error) {
	if r.Chart() == nil {
		return "", nil, fmt.Errorf("CalculationRegister.%s: hisob-kitob turlari rejasi (chart) bog'lanmagan", r.Name)
	}
	table := CalcRegisterTable(r.Name)
	types := make([]string, 0, len(r.Chart().Types))
	for _, t := range r.Chart().OrderedTypes() {
		types = append(types, t.Name)
	}
	cols := []string{
		colID + " TEXT PRIMARY KEY",
		colRecorderID + " TEXT NOT NULL",
		colRecorderType + " TEXT NOT NULL",
		colLineNo + " INTEGER NOT NULL",
		"calculation_type TEXT NOT NULL " + sqliteEnumCheck("calculation_type", types),
		"period_start " + declTimestamp + " NOT NULL",
		"period_end " + declTimestamp + " NOT NULL",
		"registration_period " + declTimestamp + " NOT NULL",
		"source_id TEXT", // tuzatish (recalc) yozuvi uchun: qaysi yozuv uchun
	}
	var fks []inlineFK
	for _, group := range [][]metadata.FieldDef{r.Attributes, r.Resources} {
		for _, f := range group {
			col, fk, err := fieldColumn(table, f, true)
			if err != nil {
				return "", nil, fmt.Errorf("CalculationRegister.%s: %w", r.Name, err)
			}
			cols = append(cols, col)
			if fk != nil {
				fks = append(fks, *fk)
			}
		}
	}
	cols = append(cols, colCreatedAt+" "+declTimestamp+" NOT NULL")
	for _, fk := range fks {
		cols = append(cols, fk.clause())
	}
	cols = append(cols, "CHECK (period_end >= period_start)")
	idx := []string{
		fmt.Sprintf("CREATE INDEX %s ON %s (%s);", safeIdent("idx", table, "recorder"), table, colRecorderID),
		fmt.Sprintf("CREATE INDEX %s ON %s (calculation_type, period_start);", safeIdent("idx", table, "type_period"), table),
	}
	return createTable(table, cols), idx, nil
}

// taskDDL — Ichki topshiriq (2026-10-02): katalogga o'xshash jadval + `completed`.
func taskDDL(t *metadata.TaskDef) (string, error) {
	table := TaskTable(t.Name)
	cols := []string{colID + " TEXT PRIMARY KEY"}
	var fks []inlineFK
	for _, f := range t.HeaderFields {
		col, fk, err := fieldColumn(table, f, true)
		if err != nil {
			return "", fmt.Errorf("Task.%s: %w", t.Name, err)
		}
		cols = append(cols, col)
		if fk != nil {
			fks = append(fks, *fk)
		}
	}
	cols = append(cols,
		colCompleted+" BOOLEAN NOT NULL DEFAULT 0",
		colVersion+" INTEGER NOT NULL DEFAULT 1",
		colDeleted+" BOOLEAN NOT NULL DEFAULT 0",
		colCreatedAt+" "+declTimestamp+" NOT NULL",
		colUpdatedAt+" "+declTimestamp+" NOT NULL",
	)
	for _, fk := range fks {
		cols = append(cols, fk.clause())
	}
	return createTable(table, cols), nil
}

// ---------------------------------------------------------------------------
// Register (jamg'aruvchi registr — Balance/Turnover)
// ---------------------------------------------------------------------------

func registerDDL(r *metadata.RegisterDef) (string, []string, error) {
	table := RegisterTable(r.Name)
	var cols []string
	var fks []inlineFK
	var dimCols []string

	cols = append(cols,
		colID+" TEXT PRIMARY KEY",
		colRecorderID+" TEXT NOT NULL",
		colRecorderType+" TEXT NOT NULL",
		colLineNo+" INTEGER NOT NULL",
		colPeriod+" "+declTimestamp+" NOT NULL",
		colMovementKind+" TEXT NOT NULL "+movementKindCheck(),
	)
	for _, f := range r.Dimensions {
		col, fk, err := fieldColumn(table, f, true)
		if err != nil {
			return "", nil, fmt.Errorf("Register.%s: %w", r.Name, err)
		}
		cols = append(cols, col)
		dimCols = append(dimCols, sqliteColumnName(f.Name))
		if fk != nil {
			fks = append(fks, *fk)
		}
	}
	for _, f := range r.Resources {
		col, _, err := fieldColumn(table, f, true)
		if err != nil {
			return "", nil, fmt.Errorf("Register.%s: %w", r.Name, err)
		}
		cols = append(cols, col)
	}
	for _, f := range r.Attributes {
		col, fk, err := fieldColumn(table, f, false)
		if err != nil {
			return "", nil, fmt.Errorf("Register.%s: %w", r.Name, err)
		}
		cols = append(cols, col)
		if fk != nil {
			fks = append(fks, *fk)
		}
	}
	cols = append(cols, colCreatedAt+" "+declTimestamp+" NOT NULL")
	// DIQQAT (postgres/ddl.go bilan bir xil sabab): ATAYLAB "active"/toggle
	// ustuni YO'Q va updated_at YO'Q — Append-Only qarori shu yerda SXEMA
	// DARAJASIDA mustahkamlanadi.
	for _, fk := range fks {
		cols = append(cols, fk.clause())
	}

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

	return createTable(table, cols), idx, nil
}

// ---------------------------------------------------------------------------
// InformationRegister (ma'lumot registri, 2026-09-14)
// ---------------------------------------------------------------------------

// informationRegisterDDL — `storage/postgres/ddl.go`dagi bilan bir xil
// tuzilma (PK, audit_trail rad etilishi — izohlari o'sha yerda), SQLite
// turlari va inline FK bilan.
func informationRegisterDDL(r *metadata.InformationRegisterDef) (string, []string, error) {
	table := InfoRegisterTable(r.Name)
	var cols, pk, idx []string
	var fks []inlineFK

	if r.Recorder {
		cols = append(cols,
			colRecorderID+" TEXT NOT NULL",
			colRecorderType+" TEXT NOT NULL",
			colLineNo+" INTEGER NOT NULL",
		)
		idx = append(idx, fmt.Sprintf("CREATE INDEX %s ON %s (%s);", safeIdent("idx", table, "recorder"), table, colRecorderID))
	}
	if r.Periodic {
		cols = append(cols, colPeriod+" "+declTimestamp+" NOT NULL")
	}
	for _, group := range [][]metadata.FieldDef{r.Dimensions, r.Fields} {
		for _, f := range group {
			col, fk, err := fieldColumn(table, f, true)
			if err != nil {
				return "", nil, fmt.Errorf("InformationRegister.%s: %w", r.Name, err)
			}
			cols = append(cols, col)
			if fk != nil {
				fks = append(fks, *fk)
			}
		}
	}
	for _, f := range r.Dimensions {
		pk = append(pk, sqliteColumnName(f.Name))
	}
	cols = append(cols, colCreatedAt+" "+declTimestamp+" NOT NULL")
	if r.Periodic {
		pk = append(pk, colPeriod)
	} else {
		cols = append(cols, colUpdatedAt+" "+declTimestamp+" NOT NULL")
	}
	for _, fk := range fks {
		cols = append(cols, fk.clause())
	}
	cols = append(cols, fmt.Sprintf("PRIMARY KEY (%s)", strings.Join(pk, ", ")))
	return createTable(table, cols), idx, nil
}

// ---------------------------------------------------------------------------
// Document (sarlavha + tabel qismlar)
// ---------------------------------------------------------------------------

func documentDDL(d *metadata.DocumentDef) ([]string, []string, error) {
	d = d.DraftView() // töliq bölmagan qoralama saqlanadigan hujjatda ustunlar NULL qabul qiladi (0.60)
	table := DocumentTable(d.Name)
	var cols []string
	var fks []inlineFK
	var idx []string

	cols = append(cols, colID+" TEXT PRIMARY KEY")
	for _, f := range d.HeaderFields {
		col, fk, err := fieldColumn(table, f, true)
		if err != nil {
			return nil, nil, fmt.Errorf("Document.%s: %w", d.Name, err)
		}
		cols = append(cols, col)
		if fk != nil {
			fks = append(fks, *fk)
		}
		if f.IsIndexed {
			idx = append(idx, fmt.Sprintf(
				"CREATE INDEX %s ON %s (%s);",
				safeIdent("idx", table, f.Name), table, sqliteColumnName(f.Name),
			))
		}
	}
	// Hujjat raqami (2026-09-17) — postgres bilan bir xil shart va kafolat
	// (UNIQUE), faqat tur nomi TEXT (SQLite uzunlikni tekshirmaydi, band 6).
	if d.Numbering != nil {
		if d.Numbering.AssignOnPost {
			cols = append(cols, colNumber+" TEXT UNIQUE") // o'tkazilguncha NULL
		} else {
			cols = append(cols, colNumber+" TEXT NOT NULL UNIQUE")
		}
	}

	// Hujjat sanasi (2026-12-06, 1C "Дата документа", saqlash formati 4) - postgres bilan bir xil.
	// document.Create doim beradi; DEFAULT - faqat zaxira (to'g'ridan-to'g'ri yozuv): mahalliy vaqt, engine
	// formatida (timeLayout), devor soati. ALTER TABLE bilan qo'shilgan ustunda (eski baza) zaxira yo'q.
	cols = append(cols, metadata.DocumentDateColumn+" "+declTimestamp+" NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%S.000000000Z', 'now', 'localtime'))")
	idx = append(idx, fmt.Sprintf("CREATE INDEX %s ON %s (%s);",
		safeIdent("idx", table, metadata.DocumentDateColumn), table, metadata.DocumentDateColumn))

	cols = append(cols,
		colPosted+" BOOLEAN NOT NULL DEFAULT 0",
		colDeleted+" BOOLEAN NOT NULL DEFAULT 0",
		colVersion+" INTEGER NOT NULL DEFAULT 1",
		colCreatedAt+" "+declTimestamp+" NOT NULL",
		colUpdatedAt+" "+declTimestamp+" NOT NULL",
	)

	// §10.1 State Machine — postgres/ddl.go bilan bir xil pay-as-you-go
	// mantiq: FAQAT States e'lon qilingan bo'lsa qo'shiladi.
	if len(d.States) > 0 {
		cols = append(cols, fmt.Sprintf("%s TEXT NOT NULL DEFAULT '%s' %s",
			colState, d.States[0], sqliteEnumCheck(colState, d.States)))
	}

	for _, fk := range fks {
		cols = append(cols, fk.clause())
	}
	stmts := []string{createTable(table, cols)}

	for _, sec := range d.TabularOrder {
		secTable := DocumentSectionTable(d.Name, sec)
		var secFKs []inlineFK
		secCols := []string{
			colDocID + " TEXT NOT NULL",
			colLineNo + " INTEGER NOT NULL",
		}
		for _, f := range d.TabularSections[sec] {
			col, fk, err := fieldColumn(secTable, f, true)
			if err != nil {
				return nil, nil, fmt.Errorf("Document.%s.%s: %w", d.Name, sec, err)
			}
			secCols = append(secCols, col)
			if fk != nil {
				secFKs = append(secFKs, *fk)
			}
		}
		secFKs = append(secFKs, inlineFK{column: colDocID, toTable: table, onDelete: "CASCADE"})
		for _, fk := range secFKs {
			secCols = append(secCols, fk.clause())
		}
		secCols = append(secCols, fmt.Sprintf("PRIMARY KEY (%s, %s)", colDocID, colLineNo))
		stmts = append(stmts, createTable(secTable, secCols))
	}

	return stmts, idx, nil
}

// ---------------------------------------------------------------------------
// ChartOfAccounts (schyotlar rejasi)
// ---------------------------------------------------------------------------

func chartDDL(c *metadata.ChartOfAccountsDef) (string, error) {
	table := ChartTable(c.Name)
	cols := []string{
		colID + " TEXT PRIMARY KEY",
		"name TEXT NULL UNIQUE", // 2026-09-18: dasturda qo'shilgan hisobda NULL (postgres izohiga qarang)
		"code TEXT NOT NULL UNIQUE",
		"title TEXT NOT NULL",
		"is_group BOOLEAN NOT NULL DEFAULT 0",
		"is_active BOOLEAN NOT NULL DEFAULT 1",
		"parent_id TEXT NULL",
		"predefined BOOLEAN NOT NULL DEFAULT 0",
		"required_subconto TEXT NOT NULL DEFAULT '[]'",
		colVersion + " INTEGER NOT NULL DEFAULT 1",
		colCreatedAt + " " + declTimestamp + " NOT NULL",
		colUpdatedAt + " " + declTimestamp + " NOT NULL",
	}
	if c.HasOffBalance() {
		cols = append(cols, "off_balance BOOLEAN NOT NULL DEFAULT 0")
	}
	cols = append(cols, inlineFK{column: "parent_id", toTable: table, onDelete: "RESTRICT"}.clause())
	return createTable(table, cols), nil
}

// ---------------------------------------------------------------------------
// AccountingRegister (provodka / Buxgalteriya registri)
// ---------------------------------------------------------------------------

func accountingRegisterDDL(r *metadata.AccountingRegisterDef) (string, []string, error) {
	if r.Chart() == nil {
		return "", nil, fmt.Errorf("AccountingRegister.%s: chart bog'lanmagan (Link bosqichi bajarilmaganmi?)", r.Name)
	}
	table := LedgerTable(r.Name)
	chartTable := ChartTable(r.Chart().Name)
	// Balansdan taşqari hisob provodkasida bitta tomon böş; bunday hisobi yöq rejada ustunlar avvalgidek NOT NULL.
	sideNull := " NOT NULL"
	if r.Chart().HasOffBalance() {
		sideNull = " NULL"
	}

	cols := []string{
		colID + " TEXT PRIMARY KEY",
		colRecorderID + " TEXT NOT NULL",
		colRecorderType + " TEXT NOT NULL",
		colLineNo + " INTEGER NOT NULL",
		colPeriod + " " + declTimestamp + " NOT NULL",
		"debit_account TEXT" + sideNull,
		"credit_account TEXT" + sideNull,
		// Band 3: JSONB emas — kanonik JSON matni sifatida TEXT (bo'sh
		// bo'lsa "{}"; bo'sh string EMAS, mavjud postgres konvensiyasiga
		// mos — qarang: posting/post.go, marshalSubconto).
		"subconto_dt TEXT NOT NULL DEFAULT '{}'",
		"subconto_ct TEXT NOT NULL DEFAULT '{}'",
	}
	// FK cheklovlari BARCHA ustunlardan KEYIN yoziladi — SQLite jadval
	// cheklovini ustun ta'rifidan oldin qabul qilmaydi (2026-09-14'da DDL
	// birinchi marta haqiqiy SQLite'ga qo'llanganda aniqlandi: avval
	// debit/credit FK'lari resurs ustunlaridan oldin turardi — "near amount:
	// syntax error").
	fks := []inlineFK{
		{column: "debit_account", toTable: chartTable, onDelete: "RESTRICT"},
		{column: "credit_account", toTable: chartTable, onDelete: "RESTRICT"},
	}

	for _, f := range r.Resources {
		col, _, err := fieldColumn(table, f, true)
		if err != nil {
			return "", nil, fmt.Errorf("AccountingRegister.%s: %w", r.Name, err)
		}
		cols = append(cols, col)
	}
	for _, f := range r.Attributes {
		col, fk, err := fieldColumn(table, f, false)
		if err != nil {
			return "", nil, fmt.Errorf("AccountingRegister.%s: %w", r.Name, err)
		}
		cols = append(cols, col)
		if fk != nil {
			fks = append(fks, *fk)
		}
	}
	cols = append(cols, colCreatedAt+" "+declTimestamp+" NOT NULL")
	// Register'dagi kabi: ATAYLAB active/updated_at yo'q — Append-Only.
	for _, fk := range fks {
		cols = append(cols, fk.clause())
	}

	// Band 3: GIN indeksining SQLite tengdoshi YO'Q (subconto ustida
	// funksional/JSON-ichki-yo'l qidiruvi hozircha bo'lmagani uchun) —
	// faqat postgres'dagi oddiy (debit/credit + period) indekslar saqlanadi.
	idx := []string{
		fmt.Sprintf("CREATE INDEX %s ON %s (debit_account, %s);", safeIdent("idx", table, "debit_period"), table, colPeriod),
		fmt.Sprintf("CREATE INDEX %s ON %s (credit_account, %s);", safeIdent("idx", table, "credit_period"), table, colPeriod),
		fmt.Sprintf("CREATE INDEX %s ON %s (%s);", safeIdent("idx", table, "recorder"), table, colRecorderID),
	}

	return createTable(table, cols), idx, nil
}

// ---------------------------------------------------------------------------
// Umumiy yordamchilar
// ---------------------------------------------------------------------------

// sqliteColumnName — FieldDef.Name'ni ustun nomiga o'giradi. `postgres.
// pgColumnName` bilan bir xil (kichik harf — metadata darajasidagi
// registrga-sezgir-emas unikallik bilan mos, backend'lar orasida bir xil).
func sqliteColumnName(name string) string { return strings.ToLower(name) }

// fieldColumn — bitta FieldDef'dan "ustun_nomi TIP [NOT NULL] [CHECK]"
// qatorini va (agar ref bo'lsa) inline FK yozuvini quradi.
func fieldColumn(table string, f metadata.FieldDef, notNull bool) (string, *inlineFK, error) {
	if (f.Optional || f.GroupOptional) && f.Type != metadata.TypeString {
		notNull = false // ixtiyoriy maydon (2026-12-01): NULL — qiymat yo'q (havolada FK saqlanadi); matn — ""
	}
	// ПВХ (chart_of_characteristics) havolasi — FK emas: dinamik xususiyatlar kanonik JSON matn (2026-10-02).
	if _, ok := f.RefChartOfCharacteristics(); ok && f.Type == metadata.TypeRef {
		return sqliteColumnName(f.Name) + " TEXT NOT NULL DEFAULT '{}'", nil, nil
	}
	// P10 (2026-12-02): "Har qanday hujjat" tarkibiy havolasi (`Document.*` / `refs: [...]`) —
	// ikki ustun: `<nom>` (UUID matn) + `<nom>_type` ("Document.Sale"), FK yo'q.
	if f.IsAnyDocRef() {
		c := sqliteColumnName(f.Name)
		nn := ""
		if notNull {
			nn = " NOT NULL"
		}
		return c + " TEXT" + nn + ",\n  " + c + "_type TEXT" + nn, nil, nil
	}
	typ, err := sqliteColumnType(f)
	if err != nil {
		return "", nil, err
	}
	col := sqliteColumnName(f.Name) + " " + typ
	if notNull {
		col += " NOT NULL"
	}
	if f.Type == metadata.TypeEnum {
		col += " " + sqliteEnumCheck(sqliteColumnName(f.Name), f.Values)
	}
	if f.Type == metadata.TypeDecimal {
		col += " " + sqliteDecimalCheck(sqliteColumnName(f.Name), f.Scale)
	}

	var fk *inlineFK
	if f.Type == metadata.TypeRef {
		target := refTargetTable(f)
		if target == "" {
			return "", nil, fmt.Errorf("maydon %q: ref nishoni Link bosqichida hal qilinmagan", f.Name)
		}
		fk = &inlineFK{column: sqliteColumnName(f.Name), toTable: target, onDelete: "RESTRICT"}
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
