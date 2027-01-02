package sqlite

// Schema migratsiyasi (2026-09-26) — postgres/migrate.go bilan BIR XIL qoida
// va ko'lam (fayl boshidagi izohni qarang), faqat SQLite dialektida:
//
//   - Jadval/ustun mavjudligi PRAGMA orqali (information_schema o'rniga).
//   - FK — CREATE TABLE/ADD COLUMN ICHIDA inline (ALTER TABLE ADD CONSTRAINT
//     SQLite'da yo'q — band 4, ddl.go).
//   - MigrateSchema `*Engine` oladi (raw *sql.DB emas): ADD COLUMN/RENAME
//     COLUMN'dan keyin Engine'ning `cols` keshi (tableColumns) ESKIRGAN
//     bo'lib qoladi — shu yerda tozalanadi, aks holda keyingi so'rov eski
//     ustun ro'yxati bilan ishlar edi.

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// MigrateSchema — bazani reg'dagi Catalog/Document ta'rifiga moslashtiradi.
// dryRun=true — bitta tranzaksiyada bajarilib, COMMIT o'rniga ROLLBACK
// qilinadi (HECH NARSA saqlanmaydi, lekin reja HAQIQIY DB holatiga qarab).
func MigrateSchema(ctx context.Context, e *Engine, reg *metadata.SchemaRegistry, dryRun bool) ([]MigrateChange, error) {
	return MigrateSchemaOpts(ctx, e, reg, dryRun, false)
}

// MigrateSchemaOpts - destructive=true bo'lsa sxemada yo'q ustunlar O'CHIRILADI (ma'lumoti bilan), turi o'zgarganlari
// o'zgartiriladi (SQLite: faqat hisobot). Qarang migrate_destructive.go. marker - tuzilma özgargan bölsa Commit'dan oldin, öşa
// tranzaksiyada çaqiriladi: çaqiruvçi bazaga "yarim qöllangan" belgisini tuzilma bilan birga yozadi (xatosi hammasini bekor qiladi).
func MigrateSchemaOpts(ctx context.Context, e *Engine, reg *metadata.SchemaRegistry, dryRun, destructive bool, marker ...func(context.Context, *sql.Tx) error) ([]MigrateChange, error) {
	var tx *sql.Tx
	var err error
	// Sxemadan olib taşlangan NOT NULL ustunlar (migrate_orphans.go): ularni bösatiş jadvalni qayta qurişni, demak
	// taşqi kalitlarni öçirişni talab qiladi. Buzuvçi rejimda ular baribir öçiriladi. Ixtiyoriy bölgan maydonlar ham şunday.
	orph0, opt0, oerr := staleNotNull(ctx, e.db, reg)
	if oerr != nil {
		return nil, oerr
	}
	relax := len(orph0)+len(opt0) > 0
	// Enum qiymatlari özgargan jadvallar ham qayta quriladi (migrate_enums.go, tekşiruv H6).
	enums, eerr := enumDiffs(ctx, e.db, reg)
	if eerr != nil {
		return nil, eerr
	}
	if len(enums) > 0 {
		relax = true
	}
	// Maʼlumotnoma/hujjat decimal aniqligi özgargan jadvallar ham (migrate_decimals.go, tekşiruv H8).
	decs, derr := decimalDiffs(ctx, e.db, reg)
	if derr != nil {
		return nil, derr
	}
	if len(decs) > 0 {
		relax = true
	}
	if destructive || relax {
		// Jadvalni qayta qurish (tur o'zgarishi) FK'ni o'chirishni talab qiladi, `PRAGMA foreign_keys` esa tranzaksiya
		// ichida ishlamaydi - shuning uchun bitta ulanishda: FK OFF -> tranzaksiya -> foreign_key_check -> Commit -> FK ON.
		var done func()
		if tx, done, err = e.beginNoFK(ctx); err != nil {
			return nil, err
		}
		defer done()
	} else {
		if tx, err = e.db.BeginTx(ctx, nil); err != nil {
			return nil, translateError(err)
		}
		defer func() { _ = tx.Rollback() }()
	}

	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS `+schemaFieldsTable+` (
		table_name TEXT NOT NULL,
		field_id TEXT NOT NULL,
		column_name TEXT NOT NULL,
		PRIMARY KEY (table_name, field_id)
	);`); err != nil {
		return nil, fmt.Errorf("migrate: %s: %w", schemaFieldsTable, translateError(err))
	}

	var changes []MigrateChange
	touched := map[string]bool{}
	for _, name := range sortedKeys2(reg.Catalogs) {
		cs, err := migrateCatalog(ctx, tx, reg.Catalogs[name], touched)
		if err != nil {
			return nil, err
		}
		changes = append(changes, cs...)
	}
	for _, name := range sortedKeys2(reg.Documents) {
		cs, err := migrateDocument(ctx, tx, reg.Documents[name], touched)
		if err != nil {
			return nil, err
		}
		changes = append(changes, cs...)
	}

	// Sxemaga yangi qo'shilgan boshqa obyektlar (registr, topshiriq, leder, ...) jadvallari.
	newTables, err := migrateNewTables(ctx, tx, reg)
	if err != nil {
		return nil, err
	}
	changes = append(changes, newTables...)
	if err := markStaleTotals(ctx, tx, offTotals(reg)); err != nil {
		return nil, err
	}

	orph, optional, err := staleNotNull(ctx, tx, reg)
	if err != nil {
		return nil, err
	}
	if len(orph)+len(optional) > 0 && !relax && !destructive {
		return nil, fmt.Errorf("migrate: NOT NULL ustunlar kutilmaganda topildi, migratsiyani qayta ishga tushiring")
	}
	opts, err := relaxOptional(ctx, tx, optional)
	if err != nil {
		return nil, err
	}
	for table := range optional {
		touched[table] = true
	}
	changes = append(changes, opts...)
	if !destructive {
		for _, table := range sortedKeys2(orph) {
			if err := relaxColumns(ctx, tx, table, orph[table]); err != nil {
				return nil, fmt.Errorf("migrate %s: ustunlarni NULL qabul qiladigan qiliş: %w", table, translateError(err))
			}
			touched[table] = true
			for _, c := range orph[table] {
				changes = append(changes, MigrateChange{Table: table, Kind: MigrateRelaxColumn, Column: c})
			}
		}
	}

	// Decimal aniqligi: ustun yangi turga keltiriladi, qiymatlar aniq köçiriladi (tekşiruv H8). Buzuvçi rejimda
	// migrateDestructive barça tur özgarişlarini özi qayta quradi.
	if !destructive {
		decs, err = decimalDiffs(ctx, tx, reg)
		if err != nil {
			return nil, err
		}
		if len(decs) > 0 && !relax {
			return nil, fmt.Errorf("migrate: decimal aniqligi özgarişi kutilmaganda topildi (ustun bir vaqtda qayta nomlangan bölişi mumkin), migratsiyani qayta işga tuşiring")
		}
		for _, table := range sortedKeys2(decs) {
			if err := applyDecimalDiffs(ctx, tx, table, decs[table]); err != nil {
				return nil, fmt.Errorf("migrate %s: decimal aniqligi: %w", table, translateError(err))
			}
			touched[table] = true
			for _, d := range decs[table] {
				changes = append(changes, MigrateChange{Table: table, Kind: MigrateRetypeColumn, Column: d.column, From: d.oldType, To: d.newType})
			}
		}
	}

	// Enum qiymatlari va hujjat holatlari: bazadagi çeklov sxemadagi röyxatga keltiriladi (tekşiruv H6).
	enums, err = enumDiffs(ctx, tx, reg)
	if err != nil {
		return nil, err
	}
	if len(enums) > 0 && !relax && !destructive {
		return nil, fmt.Errorf("migrate: enum çeklovi özgarişi kutilmaganda topildi (ustun bir vaqtda qayta nomlangan bölişi mumkin), migratsiyani qayta işga tuşiring")
	}
	for _, table := range sortedKeys2(enums) {
		if err := applyEnumDiffs(ctx, tx, table, enums[table]); err != nil {
			return nil, fmt.Errorf("migrate %s: ruxsat etilgan qiymatlar: %w", table, translateError(err))
		}
		touched[table] = true
		for _, d := range enums[table] {
			changes = append(changes, MigrateChange{Table: table, Kind: MigrateEnumValues, Column: d.column})
		}
	}

	// Hisoblar rejasi şu tranzaksiyada va ustunlar öçirilişidan OLDIN: eski provodkaga zid belgi rad etilsa, tuzilma ham
	// özgarmay qoladi; keyin yozilsa, buzuvçi rejim off_balance ustunini eski belgi soliştirilmasdan öçirib yuborardi.
	marks, err := seedCharts(ctx, tx, sortedCharts(reg), reg)
	if err != nil {
		return nil, err
	}
	changes = append(changes, marks...)

	if destructive {
		ds, err := migrateDestructive(ctx, tx, reg, touched)
		if err != nil {
			return nil, err
		}
		if err := e.refillRetyped(ctx, tx, reg, ds); err != nil {
			return nil, err
		}
		changes = append(changes, ds...)
		// Qayta qurilgan jadvallar FK yaxlitligini buzmaganini tekshiramiz (FK o'chirilgan edi).
		rows, ferr := tx.QueryContext(ctx, "PRAGMA foreign_key_check")
		if ferr != nil {
			return nil, translateError(ferr)
		}
		var bad []string
		for rows.Next() {
			var tbl, parent string
			var rowid sql.NullInt64
			var fkid int
			if err := rows.Scan(&tbl, &rowid, &parent, &fkid); err != nil {
				rows.Close()
				return nil, err
			}
			bad = append(bad, tbl+" -> "+parent)
		}
		rows.Close()
		if len(bad) > 0 {
			return nil, fmt.Errorf("migrate: tashqi kalit yaxlitligi buzildi (%s)", strings.Join(bad, ", "))
		}
	}

	// Sxemada yöq, yozuvli maʼlumotnoma/hujjat jadvallari - yangi jadval yaratilgan qadamda ogohlantiriş (tekşiruv M9).
	left, err := orphanTables(ctx, tx, reg, changes)
	if err != nil {
		return nil, err
	}
	changes = append(changes, left...)

	if dryRun {
		return changes, nil
	}
	for _, fn := range marker {
		if fn == nil || len(changes) == 0 {
			continue
		}
		if err := fn(ctx, tx); err != nil {
			return nil, fmt.Errorf("migrate: holat belgisi yozilmadi: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, translateError(err)
	}
	// Keshni tozalash — Commit'dan KEYIN (rollback bo'lganida eski holat
	// hamon to'g'ri, keshni tegishning hojati yo'q).
	tables := make([]string, 0, len(touched)+len(changes))
	for table := range touched {
		tables = append(tables, table)
	}
	// Ustun qo'shilgan BOSHQA jadvallar ham (registr, jamlanma, ma'lumot registri, leder — migrateNewTables,
	// 2026-12-19): aks holda Konfigurator "▶" bilan registrga qo'shilgan resurs dastur qayta ishga tushguncha
	// "noma'lum ustun" bo'lib qolardi (qoldiq ro'yxati va o'tkazish xato berardi).
	for _, c := range changes {
		tables = append(tables, c.Table)
	}
	e.forgetColumns(tables...)
	return changes, nil
}

const schemaFieldsTable = "irmoq_schema_fields"

// MigrateChangeKind/MigrateChange — postgres/migrate.go bilan BIR XIL shakl
// (ataylab nusxa — ikkala backend PEER, qarang AGENTS.md).
type MigrateChangeKind string

const (
	MigrateCreateTable  MigrateChangeKind = "create_table"
	MigrateAddColumn    MigrateChangeKind = "add_column"
	MigrateRenameColumn MigrateChangeKind = "rename_column"
	MigrateDropColumn   MigrateChangeKind = "drop_column"
	MigrateRetypeColumn MigrateChangeKind = "retype_column"
	// MigrateRetypeSkipped - tur o'zgargan, lekin backend uni o'zgartira olmaydi (faqat hisobot).
	MigrateRetypeSkipped MigrateChangeKind = "retype_skipped"
	// MigrateRelaxColumn - sxemada yöq ustun saqlandi, NOT NULL olib taşlandi (2026-12-19, migrate_orphans.go).
	MigrateRelaxColumn MigrateChangeKind = "relax_column"
	// MigrateOptionalColumn - sxemada ixtiyoriy bölgan ustunning eski NOT NULL çeklovi olindi (2026-12-26, migrate_orphans.go).
	MigrateOptionalColumn MigrateChangeKind = "optional_column"
	// MigrateEnumValues - `CHECK (ustun IN (...))` ruxsat etilgan qiymatlari yangilandi (2026-12-20, migrate_enums.go).
	MigrateEnumValues MigrateChangeKind = "enum_values"
	// MigrateOrphanTable - sxemada yöq maʼlumotnoma/hujjat jadvali yozuvlari bilan bazada qoldi (2026-12-20, tekşiruv M9).
	MigrateOrphanTable MigrateChangeKind = "orphan_table"
	// MigrateAccountMark - mavjud hisobning balansdan taşqari belgisi almaşdi (Column - hisob kodi, To - yangi belgi).
	MigrateAccountMark MigrateChangeKind = "account_mark"
)

type MigrateChange struct {
	Table  string
	Kind   MigrateChangeKind
	Column string
	From   string
	To     string
}

// RetypesMoves - harakat jadvali (ötkaziş yozadigan) ustunining turi özgaradi.
func (c MigrateChange) RetypesMoves() bool {
	return c.Kind == MigrateRetypeColumn && isAppendOnly(c.Table)
}

// Note - String'ning tarjima uçun şakli (storage.MigrateNote).
func (c MigrateChange) Note() (string, map[string]any) {
	return storage.MigrateNote(string(c.Kind), c.Table, c.Column, c.From, c.To)
}

func (c MigrateChange) String() string {
	switch c.Kind {
	case MigrateCreateTable:
		return fmt.Sprintf("%s: yangi jadval yaratildi", c.Table)
	case MigrateAddColumn:
		return fmt.Sprintf("%s.%s: yangi ustun qo'shildi", c.Table, c.Column)
	case MigrateRenameColumn:
		return fmt.Sprintf("%s: %s -> %s (ma'lumot saqlandi)", c.Table, c.From, c.Column)
	case MigrateDropColumn:
		return fmt.Sprintf("%s.%s: ustun O'CHIRILDI (ma'lumoti bilan)", c.Table, c.Column)
	case MigrateRetypeColumn:
		return fmt.Sprintf("%s.%s: tur o'zgartirildi (%s -> %s)", c.Table, c.Column, c.From, c.To)
	case MigrateRelaxColumn:
		return fmt.Sprintf("%s.%s: sxemada yo'q - ustun ma'lumoti bilan saqlandi va NULL qabul qiladigan qilindi (o'chirish: -allow-destructive)", c.Table, c.Column)
	case MigrateOptionalColumn:
		return fmt.Sprintf("%s.%s: maydon ixtiyoriy - ustun endi NULL qabul qiladi (maʼlumot özgarmadi)", c.Table, c.Column)
	case MigrateRetypeSkipped:
		return fmt.Sprintf("%s.%s: tur o'zgargan (%s -> %s), lekin bu backend turni o'zgartira olmaydi - jadvalni qayta qurish kerak", c.Table, c.Column, c.From, c.To)
	case MigrateAccountMark:
		if c.To == "true" {
			return fmt.Sprintf("%s: %s endi balansdan taşqari hisob", c.Table, c.Column)
		}
		return fmt.Sprintf("%s: %s endi balans hisobi", c.Table, c.Column)
	case MigrateOrphanTable:
		return fmt.Sprintf("DIQQAT: %s sxemada yöq, lekin bazada %s ta yozuv bilan qoldi - maʼlumotnoma, hujjat yoki tabel qismi qayta nomlangan bölsa, maʼlumot yangi jadvalga köçirilmadi (yangi jadval böş)", c.Table, c.To)
	case MigrateEnumValues:
		return fmt.Sprintf("%s.%s: ruxsat etilgan qiymatlar (enum, holatlar) sxemaga keltirildi", c.Table, c.Column)
	}
	return ""
}

func migrateCatalog(ctx context.Context, tx *sql.Tx, c *metadata.CatalogDef, touched map[string]bool) ([]MigrateChange, error) {
	table := CatalogTable(c.Name)
	exists, err := tableExists(ctx, tx, table)
	if err != nil {
		return nil, fmt.Errorf("migrate %s: %w", table, err)
	}
	touched[table] = true
	if !exists {
		stmt, err := catalogDDL(c)
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return nil, fmt.Errorf("migrate %s: create: %w", table, translateError(err))
		}
		if err := registerIDFields(ctx, tx, table, c.Attributes); err != nil {
			return nil, err
		}
		return []MigrateChange{{Table: table, Kind: MigrateCreateTable}}, nil
	}
	fieldMap, err := loadSchemaFieldMap(ctx, tx, table)
	if err != nil {
		return nil, err
	}
	return migrateTableFields(ctx, tx, table, c.Attributes, fieldMap)
}

func migrateDocument(ctx context.Context, tx *sql.Tx, d *metadata.DocumentDef, touched map[string]bool) ([]MigrateChange, error) {
	d = d.DraftView() // ustunlar documentDDL bilan bir xil qoidada
	table := DocumentTable(d.Name)
	exists, err := tableExists(ctx, tx, table)
	if err != nil {
		return nil, fmt.Errorf("migrate %s: %w", table, err)
	}
	touched[table] = true
	for _, sec := range d.TabularOrder {
		touched[DocumentSectionTable(d.Name, sec)] = true
	}
	if !exists {
		stmts, _, err := documentDDL(d) // idx — migratsiyada hali qo'shilmaydi (IsIndexed keyingi qadam)
		if err != nil {
			return nil, err
		}
		var changes []MigrateChange
		for i, stmt := range stmts {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return nil, fmt.Errorf("migrate %s: create: %w", table, translateError(err))
			}
			tbl := table
			if i > 0 {
				tbl = DocumentSectionTable(d.Name, d.TabularOrder[i-1])
			}
			changes = append(changes, MigrateChange{Table: tbl, Kind: MigrateCreateTable})
		}
		if err := registerIDFields(ctx, tx, table, d.HeaderFields); err != nil {
			return nil, err
		}
		for _, sec := range d.TabularOrder {
			if err := registerIDFields(ctx, tx, DocumentSectionTable(d.Name, sec), d.TabularSections[sec]); err != nil {
				return nil, err
			}
		}
		return changes, nil
	}

	fieldMap, err := loadSchemaFieldMap(ctx, tx, table)
	if err != nil {
		return nil, err
	}
	changes, err := migrateTableFields(ctx, tx, table, d.HeaderFields, fieldMap)
	if err != nil {
		return nil, err
	}

	for _, sec := range d.TabularOrder {
		secTable := DocumentSectionTable(d.Name, sec)
		secExists, err := tableExists(ctx, tx, secTable)
		if err != nil {
			return nil, err
		}
		if !secExists {
			stmt, err := sectionCreateStmt(d, sec)
			if err != nil {
				return nil, err
			}
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return nil, fmt.Errorf("migrate %s: create: %w", secTable, translateError(err))
			}
			if err := registerIDFields(ctx, tx, secTable, d.TabularSections[sec]); err != nil {
				return nil, err
			}
			changes = append(changes, MigrateChange{Table: secTable, Kind: MigrateCreateTable})
			continue
		}
		secMap, err := loadSchemaFieldMap(ctx, tx, secTable)
		if err != nil {
			return nil, err
		}
		cs, err := migrateTableFields(ctx, tx, secTable, d.TabularSections[sec], secMap)
		if err != nil {
			return nil, err
		}
		changes = append(changes, cs...)
	}
	return changes, nil
}

// sectionCreateStmt — bitta tabel qism jadvalining CREATE TABLE matni
// (documentDDL'dagi bilan bir xil qoida, FAQAT bitta qism uchun).
func sectionCreateStmt(d *metadata.DocumentDef, secName string) (string, error) {
	table := DocumentTable(d.Name)
	secTable := DocumentSectionTable(d.Name, secName)
	var fks []inlineFK
	cols := []string{colDocID + " TEXT NOT NULL", colLineNo + " INTEGER NOT NULL"}
	for _, f := range d.TabularSections[secName] {
		col, fk, err := fieldColumn(secTable, f, true)
		if err != nil {
			return "", fmt.Errorf("Document.%s.%s: %w", d.Name, secName, err)
		}
		cols = append(cols, col)
		if fk != nil {
			fks = append(fks, *fk)
		}
	}
	fks = append(fks, inlineFK{column: colDocID, toTable: table, onDelete: "CASCADE"})
	for _, fk := range fks {
		cols = append(cols, fk.clause())
	}
	cols = append(cols, fmt.Sprintf("PRIMARY KEY (%s, %s)", colDocID, colLineNo))
	return createTable(secTable, cols), nil
}

// migrateTableFields — postgres/migrate.go'dagi bilan BIR XIL algoritm.
func migrateTableFields(ctx context.Context, tx *sql.Tx, table string, fields []metadata.FieldDef, fieldMap map[string]string) ([]MigrateChange, error) {
	var changes []MigrateChange
	// Sxemadan olib taşlangan maydonlarning `id:` yozuvlari xaritadan öçiriladi (tekşiruv M8, 2026-12-20): aks holda
	// şu id keyin boşqa maydonga berilsa, eski ustun (maʼlumoti bilan) unga qayta nomlanib yopişardi. Bir qadamda
	// olib taşlab şu id ni boşqa nomga berish esa avvalgidek qayta nomlaş.
	present := map[string]bool{}
	for _, f := range fields {
		if f.ID != "" {
			present[f.ID] = true
		}
	}
	for id := range fieldMap {
		if present[id] {
			continue
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+schemaFieldsTable+` WHERE table_name = ? AND field_id = ?`, table, id); err != nil {
			return nil, fmt.Errorf("migrate %s: schema map: %w", table, translateError(err))
		}
		delete(fieldMap, id)
	}
	for _, f := range fields {
		desired := sqliteColumnName(f.Name)
		if f.ID == "" {
			exists, err := columnExists(ctx, tx, table, desired)
			if err != nil {
				return nil, err
			}
			if !exists {
				if err := addColumn(ctx, tx, table, f); err != nil {
					return nil, err
				}
				changes = append(changes, MigrateChange{Table: table, Kind: MigrateAddColumn, Column: desired})
			}
			continue
		}

		stored, known := fieldMap[f.ID]
		if !known {
			exists, err := columnExists(ctx, tx, table, desired)
			if err != nil {
				return nil, err
			}
			if !exists {
				if err := addColumn(ctx, tx, table, f); err != nil {
					return nil, err
				}
				changes = append(changes, MigrateChange{Table: table, Kind: MigrateAddColumn, Column: desired})
			}
			if err := setSchemaField(ctx, tx, table, f.ID, desired); err != nil {
				return nil, err
			}
			continue
		}

		if stored == desired {
			exists, err := columnExists(ctx, tx, table, desired)
			if err != nil {
				return nil, err
			}
			if !exists {
				if err := addColumn(ctx, tx, table, f); err != nil {
					return nil, err
				}
				changes = append(changes, MigrateChange{Table: table, Kind: MigrateAddColumn, Column: desired})
			}
			continue
		}

		oldExists, err := columnExists(ctx, tx, table, stored)
		if err != nil {
			return nil, err
		}
		newExists, err := columnExists(ctx, tx, table, desired)
		if err != nil {
			return nil, err
		}
		switch {
		case oldExists && newExists:
			return nil, fmt.Errorf("migrate %s: id=%q uchun HAM %q, HAM %q ustuni bor — qo'lda hal qilinsin", table, f.ID, stored, desired)
		case oldExists && !newExists:
			if _, err := tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s RENAME COLUMN %s TO %s;", table, stored, desired)); err != nil {
				return nil, fmt.Errorf("migrate %s: rename %s->%s: %w", table, stored, desired, translateError(err))
			}
			changes = append(changes, MigrateChange{Table: table, Kind: MigrateRenameColumn, From: stored, Column: desired})
		case !oldExists && newExists:
			// allaqachon o'zgargan — xaritani sinxronlaymiz.
		default:
			if err := addColumn(ctx, tx, table, f); err != nil {
				return nil, err
			}
			changes = append(changes, MigrateChange{Table: table, Kind: MigrateAddColumn, Column: desired})
		}
		if err := setSchemaField(ctx, tx, table, f.ID, desired); err != nil {
			return nil, err
		}
	}
	return changes, nil
}

// addColumn — yangi ustun (HAR DOIM NULLABLE — postgres/migrate.go bilan
// bir xil sabab). FK bo'lsa — SQLite'da COLUMN-DARAJASIDA inline
// (`REFERENCES tbl(id) ON DELETE ...`), CREATE TABLE'dagi jadval-darajasidagi
// FOREIGN KEY(...) shaklidan farqli.
func addColumn(ctx context.Context, tx *sql.Tx, table string, f metadata.FieldDef) error {
	col, fk, err := fieldColumn(table, f, false)
	if err != nil {
		return err
	}
	if fk != nil {
		col += fmt.Sprintf(" REFERENCES %s(%s) ON DELETE %s", fk.toTable, colID, fk.onDelete)
	}
	if _, err := tx.ExecContext(ctx, "ALTER TABLE "+table+" ADD COLUMN "+col+";"); err != nil {
		return fmt.Errorf("migrate %s: add column: %w", table, translateError(err))
	}
	if f.Type == metadata.TypeBool {
		return fillFalse(ctx, tx, table, sqliteColumnName(f.Name))
	}
	return nil
}

// fillFalse - keyin qöşilgan bool ustunda eski qatorlar false oladi (tekşiruv M3, 2026-12-20): NULL qolsa ular
// `?ustun=false` filtridan tuşib qolardi (masalan `hierarchical: true` dan keyin `is_group=false` - böş röyxat).
func fillFalse(ctx context.Context, tx *sql.Tx, table, col string) error {
	if _, err := tx.ExecContext(ctx, "UPDATE "+table+" SET "+col+" = 0 WHERE "+col+" IS NULL"); err != nil {
		return fmt.Errorf("migrate %s.%s: eski qatorlarga false: %w", table, col, translateError(err))
	}
	return nil
}

func registerIDFields(ctx context.Context, tx *sql.Tx, table string, fields []metadata.FieldDef) error {
	for _, f := range fields {
		if f.ID == "" {
			continue
		}
		if err := setSchemaField(ctx, tx, table, f.ID, sqliteColumnName(f.Name)); err != nil {
			return err
		}
	}
	return nil
}

func tableExists(ctx context.Context, tx *sql.Tx, table string) (bool, error) {
	var name string
	err := tx.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&name)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, translateError(err)
	}
	return true, nil
}

func columnExists(ctx context.Context, tx *sql.Tx, table, column string) (bool, error) {
	rows, err := tx.QueryContext(ctx, "SELECT name FROM pragma_table_info(?) WHERE name = ?", table, column)
	if err != nil {
		return false, translateError(err)
	}
	defer rows.Close()
	found := rows.Next()
	return found, translateError(rows.Err())
}

func loadSchemaFieldMap(ctx context.Context, tx *sql.Tx, table string) (map[string]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT field_id, column_name FROM `+schemaFieldsTable+` WHERE table_name = ?`, table)
	if err != nil {
		return nil, fmt.Errorf("migrate %s: schema map: %w", table, translateError(err))
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, col string
		if err := rows.Scan(&id, &col); err != nil {
			return nil, err
		}
		out[id] = col
	}
	return out, rows.Err()
}

func setSchemaField(ctx context.Context, tx *sql.Tx, table, fieldID, column string) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO `+schemaFieldsTable+` (table_name, field_id, column_name) VALUES (?, ?, ?)
		 ON CONFLICT (table_name, field_id) DO UPDATE SET column_name = excluded.column_name`,
		table, fieldID, column)
	if err != nil {
		return fmt.Errorf("migrate %s: schema map: %w", table, translateError(err))
	}
	return nil
}

// orphanTables - şu migratsiyada maʼlumotnoma/hujjat jadvali yaratilgan bölsa (tekşiruv M9, 2026-12-20): bazadagi,
// sxemada yöq, yozuvi bor maʼlumotnoma/hujjat (tabel qismi) jadvallari. Obyekt qayta nomlanganda migratsiya yangi
// böş jadval yaratadi va eski maʼlumot köçirilmaydi - endi bu jim emas, hisobotda ogohlantiriş.
func orphanTables(ctx context.Context, tx *sql.Tx, reg *metadata.SchemaRegistry, changes []MigrateChange) ([]MigrateChange, error) {
	created := false
	for _, c := range changes {
		if c.Kind == MigrateCreateTable && (strings.HasPrefix(c.Table, "catalog_") || strings.HasPrefix(c.Table, "document_")) {
			created = true
		}
	}
	if !created {
		return nil, nil
	}
	ddl, err := GenerateDDL(reg)
	if err != nil {
		return nil, fmt.Errorf("migrate: DDL generatsiyasi: %w", err)
	}
	known := map[string]bool{}
	for _, stmt := range ddl.CreateTables {
		known[strings.ToLower(wordAfter(stmt, "CREATE TABLE "))] = true
	}
	rows, err := tx.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		return nil, fmt.Errorf("migrate: jadvallar röyxati: %w", translateError(err))
	}
	var candidates []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return nil, err
		}
		l := strings.ToLower(n)
		if (strings.HasPrefix(l, "catalog_") || strings.HasPrefix(l, "document_")) && !known[l] {
			candidates = append(candidates, n)
		}
	}
	rows.Close()
	sort.Strings(candidates)
	var out []MigrateChange
	for _, t := range candidates {
		var cnt int64
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM "+t).Scan(&cnt); err != nil {
			return nil, fmt.Errorf("migrate %s: %w", t, translateError(err))
		}
		if cnt > 0 {
			out = append(out, MigrateChange{Table: t, Kind: MigrateOrphanTable, To: strconv.FormatInt(cnt, 10)})
		}
	}
	return out, nil
}
