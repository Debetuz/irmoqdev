package postgres

// Schema migratsiyasi (2026-09-26) — mavjud bazani metadata'ga MOSLASHTIRISH,
// yangi baza talab qilmasdan. OneBase'dagi field-id restructuring'dan
// ilhomlangan (docs: E:\...\_git_backup\ext\onebase, internal/storage/
// schemaplan.go), lekin TORROQ ko'lamda — bu yerda faqat quyidagilar
// bajariladi:
//
//   - YANGI Catalog/Document — jadval(lar) yaratiladi (CREATE TABLE).
//   - Mavjud Catalog/Document'ga YANGI maydon — ustun qo'shiladi (ALTER TABLE
//     ADD COLUMN, HAR DOIM NULLABLE — eski qatorlarda qiymat yo'q, buni
//     to'ldirish administrator ishi; yangi yozuvlar validatsiyasi
//     o'zgarmaydi, document.Create/Catalog POST hamon majburiy talab qiladi).
//   - Maydon `id:` bilan e'lon qilingan va nomi O'ZGARGAN bo'lsa — ustun
//     QAYTA NOMLANADI (ALTER TABLE RENAME COLUMN), MA'LUMOT SAQLANADI. `id:`
//     yo'q maydon nomi o'zgarsa — eski xatti-harakat (eski ustun "yetim"
//     qoladi, yangi bo'sh ustun ochiladi).
//   - Maydon TURI o'zgargani KUZATILMAYDI (OneBase'dagi kabi "narrowing"
//     tekshiruvi — hali qurilmagan): agar `id:` bilan bir vaqtda tur ham
//     o'zgargan bo'lsa, ustun QAYTA NOMLANADI-YU, eski TURIDA qoladi — keyingi
//     yozuv DB xatosi bilan ANIQ to'xtaydi (jim buzilish emas).
//
// ATAYLAB TASHQARIDA: Register/InformationRegister/ChartOfAccounts/
// AccountingRegister DDL'i (append-only, o'zgarish ancha xavfli — alohida,
// hali qaror qilinmagan ish) va ustunni O'CHIRISH (o'zi metadata'dan olib
// tashlansa, ustun "yetim" qoladi — OneBase'dagi --allow-destructive
// tengdoshi hali qurilmagan).
//
// `irmoq_schema_fields` — `id:` xaritasi: (table_name, field_id) -> column_name.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

const schemaFieldsTable = "irmoq_schema_fields"

// MigrateChangeKind — bitta bajarilgan (yoki rejalashtirilgan) o'zgarish turi.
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

// MigrateChange — bitta o'zgarish (hisobot uchun — Konfigurator "Play"da
// ko'rsatiladi).
type MigrateChange struct {
	Table  string
	Kind   MigrateChangeKind
	Column string // add/rename uchun YANGI ustun nomi
	From   string // rename uchun ESKI ustun nomi; retype uchun eski tur
	To     string // retype uchun yangi tur
}

// RetypesMoves - harakat jadvali (movesClass) ustunining turi özgaradi.
func (c MigrateChange) RetypesMoves() bool {
	return c.Kind == MigrateRetypeColumn && movesClass(c.Table) >= 0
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

// MigrateSchema — bazani reg'dagi Catalog/Document ta'rifiga moslashtiradi.
// dryRun=true — HECH NARSA saqlanmaydi (bitta tranzaksiyada bajarilib,
// COMMIT o'rniga ROLLBACK qilinadi — shu bilan reja HAQIQIY DB holatiga
// qarab, ammo yon ta'sirsiz hisoblanadi).
func MigrateSchema(ctx context.Context, db *sql.DB, reg *metadata.SchemaRegistry, dryRun bool) ([]MigrateChange, error) {
	return MigrateSchemaOpts(ctx, db, reg, dryRun, false)
}

// MigrateSchemaOpts - destructive=true bo'lsa sxemada yo'q ustunlar O'CHIRILADI (ma'lumoti bilan), turi o'zgarganlari
// o'zgartiriladi (SQLite: faqat hisobot). Qarang migrate_destructive.go.
func MigrateSchemaOpts(ctx context.Context, db *sql.DB, reg *metadata.SchemaRegistry, dryRun, destructive bool) ([]MigrateChange, error) {
	return migrateSchema(ctx, db, reg, dryRun, destructive, nil)
}

// MigrateSchema - MigrateSchemaOpts işlab turgan server uçun ("▶"): ustun turi özgargan harakatlarning jamlanmasi Commit'dan
// oldin töxtatiladi. Undan keyin ConfigureTotals va SyncTotals çaqirilişi kerak; migratsiya saqlanmasa jamlanma şu yerda qaytadi.
func (e *Engine) MigrateSchema(ctx context.Context, reg *metadata.SchemaRegistry, dryRun, destructive bool) ([]MigrateChange, error) {
	suspended := false
	cs, err := migrateSchema(ctx, e.db, reg, dryRun, destructive, func(retyped map[string]bool) {
		suspended = len(retyped) > 0
		if suspended {
			e.suspendTotals(retyped)
		}
	})
	if suspended && err != nil && !errors.Is(err, storage.ErrCommitUnknown) {
		if serr := e.SyncTotals(context.WithoutCancel(ctx)); serr != nil { // qoldiq baribir töğri: harakatlardan hisoblanadi
			slog.Warn("jamlanma qayta qurilmadi, qoldiq harakatlardan hisoblanadi", "err", serr)
		}
	}
	return cs, err
}

// migrateSchema - beforeCommit ga tur özgargan harakat jadvallari beriladi, qulflari hali şu tranzaksiyada.
func migrateSchema(ctx context.Context, db *sql.DB, reg *metadata.SchemaRegistry, dryRun, destructive bool, beforeCommit func(retyped map[string]bool)) ([]MigrateChange, error) {
	tx, err := db.BeginTx(ctx, readCommitted)
	if err != nil {
		return nil, translateError(err)
	}
	defer func() { _ = tx.Rollback() }() // Commit'dan keyin xatosiz jim o'tadi (sql.ErrTxDone)
	// Uzoq tranzaksiya ortida cheksiz kutmaslik (tekşiruv M12, 2026-12-20): ALTER TABLE jadvalni yolg'iz qulflaydi va
	// u kutayotganda shu jadvalga keladigan har so'rov ham navbatda turadi (server "qotadi").
	if _, err := tx.ExecContext(ctx, "SET LOCAL lock_timeout = '15s'"); err != nil {
		return nil, translateError(err)
	}
	if err := lockSchema(ctx, tx); err != nil {
		return nil, err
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
	// Havola (FK) cheklovlari maʼlumotnoma va hujjat jadvallari yaratilgandan KEYIN qöşiladi (tekşiruv M12): bitta
	// qadamda qöşilgan ikki maʼlumotnomadan nom tartibida oldingisi keyingisiga havola qilsa, cheklov hali yöq
	// jadvalga qöşilib migratsiya yiqilardi.
	fkd := &fkDefer{}
	cctx := context.WithValue(ctx, fkDeferKey{}, fkd)
	for _, name := range sortedKeys2(reg.Catalogs) {
		cs, err := migrateCatalog(cctx, tx, reg.Catalogs[name])
		if err != nil {
			return nil, err
		}
		changes = append(changes, cs...)
	}
	for _, name := range sortedKeys2(reg.Documents) {
		cs, err := migrateDocument(cctx, tx, reg.Documents[name])
		if err != nil {
			return nil, err
		}
		changes = append(changes, cs...)
	}
	if err := applyFKs(ctx, tx, fkd.list); err != nil {
		return nil, err
	}

	// Harakat jadvallari qulfi hisoblar jadvaliga tegişdan OLDIN: provodka yozayotgan tranzaksiya avval jurnalni, keyin (FK)
	// hisoblar jadvalini oladi.
	charts := sortedCharts(reg)
	stale, err := staleNotNull(ctx, tx, reg)
	if err != nil {
		return nil, err
	}
	altered, err := alteredMoves(ctx, tx, reg, destructive)
	if err != nil {
		return nil, err
	}
	for _, c := range relaxable(stale, destructive) {
		altered = append(altered, c.Table)
	}
	if _, err := lockMoves(ctx, tx, reg, charts, altered); err != nil {
		return nil, err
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

	// Ortiqça NOT NULL: sxemada ixtiyoriy bölgan maydonlar va (buzuvçi rejimdan taşqari) sxemadan olib taşlangan ustunlar -
	// maʼlumoti saqlanadi, faqat çeklov olinadi (migrate_orphans.go).
	if stale, err = staleNotNull(ctx, tx, reg); err != nil {
		return nil, err
	}
	rel, err := relaxStale(ctx, tx, relaxable(stale, destructive))
	if err != nil {
		return nil, err
	}
	changes = append(changes, rel...)

	// Hisoblar rejasi şu tranzaksiyada va ustunlar öçirilişidan OLDIN: eski provodkaga zid belgi rad etilsa, tuzilma ham
	// özgarmay qoladi; keyin yozilsa, buzuvçi rejim off_balance ustunini eski belgi soliştirilmasdan öçirib yuborardi.
	marks, err := seedCharts(ctx, tx, charts, reg)
	if err != nil {
		return nil, err
	}
	changes = append(changes, marks...)
	var retyped map[string]bool
	if destructive {
		ds, err := migrateDestructive(ctx, tx, reg)
		if err != nil {
			return nil, err
		}
		if retyped, err = markRetyped(ctx, tx, reg, ds); err != nil {
			return nil, err
		}
		changes = append(changes, ds...)
	} else {
		// VARCHAR uzunligi oşirilgan (string `length`, enum'ga uzunroq qiymat): kengaytiriş maʼlumotni yöqotmaydi.
		wide, err := migrateWidenVarchar(ctx, tx, reg)
		if err != nil {
			return nil, err
		}
		changes = append(changes, wide...)
	}
	// Decimal aniqligi (maʼlumotnoma/hujjat): ustun yangi turga keltiriladi (tekşiruv H8). Buzuvçi rejimda
	// migrateDestructive turlarni özi özgartiradi.
	if !destructive {
		decs, err := migrateDecimalScale(ctx, tx, reg)
		if err != nil {
			return nil, err
		}
		changes = append(changes, decs...)
	}
	// Enum qiymatlari va hujjat holatlari: bazadagi çeklov sxemadagi röyxatga keltiriladi (tekşiruv H6).
	ens, err := migrateEnumChecks(ctx, tx, reg)
	if err != nil {
		return nil, err
	}
	changes = append(changes, ens...)

	// Sxemada yöq, yozuvli maʼlumotnoma/hujjat jadvallari - yangi jadval yaratilgan qadamda ogohlantiriş (tekşiruv M9).
	orph, err := orphanTables(ctx, tx, reg, changes)
	if err != nil {
		return nil, err
	}
	changes = append(changes, orph...)

	if dryRun {
		return changes, nil
	}
	if beforeCommit != nil {
		beforeCommit(retyped)
	}
	if err := commitMigration(ctx, db, tx); err != nil {
		return nil, err
	}
	return changes, nil
}

func migrateCatalog(ctx context.Context, tx *sql.Tx, c *metadata.CatalogDef) ([]MigrateChange, error) {
	table := CatalogTable(c.Name)
	exists, err := tableExists(ctx, tx, table)
	if err != nil {
		return nil, fmt.Errorf("migrate %s: %w", table, err)
	}
	if !exists {
		stmt, fks, err := catalogDDL(c)
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return nil, fmt.Errorf("migrate %s: create: %w", table, translateError(err))
		}
		if err := applyFKs(ctx, tx, fks); err != nil {
			return nil, err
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

func migrateDocument(ctx context.Context, tx *sql.Tx, d *metadata.DocumentDef) ([]MigrateChange, error) {
	d = d.DraftView() // ustunlar documentDDL bilan bir xil qoidada
	table := DocumentTable(d.Name)
	exists, err := tableExists(ctx, tx, table)
	if err != nil {
		return nil, fmt.Errorf("migrate %s: %w", table, err)
	}
	if !exists {
		stmts, _, fks, err := documentDDL(d) // idx — migratsiyada hali qo'shilmaydi (IsIndexed keyingi qadam)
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
		if err := applyFKs(ctx, tx, fks); err != nil {
			return nil, err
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
			stmt, fks, err := sectionCreateStmt(d, sec)
			if err != nil {
				return nil, err
			}
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return nil, fmt.Errorf("migrate %s: create: %w", secTable, translateError(err))
			}
			if err := applyFKs(ctx, tx, fks); err != nil {
				return nil, err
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
// (documentDDL'dagi bilan bir xil qoida, FAQAT bitta qism uchun — mavjud
// hujjatga YANGI tabel qism qo'shilganda ishlatiladi).
func sectionCreateStmt(d *metadata.DocumentDef, secName string) (string, []fkRef, error) {
	table := DocumentTable(d.Name)
	secTable := DocumentSectionTable(d.Name, secName)
	var fks []fkRef
	cols := []string{colDocID + " UUID NOT NULL", colLineNo + " INT NOT NULL"}
	for _, f := range d.TabularSections[secName] {
		col, fk, err := fieldColumn(secTable, f, true)
		if err != nil {
			return "", nil, fmt.Errorf("Document.%s.%s: %w", d.Name, secName, err)
		}
		cols = append(cols, col)
		if fk != nil {
			fks = append(fks, *fk)
		}
	}
	cols = append(cols, fmt.Sprintf("PRIMARY KEY (%s, %s)", colDocID, colLineNo))
	fks = append(fks, fkRef{fromTable: secTable, fromColumn: colDocID, toTable: table, onDelete: "CASCADE"})
	return createTable(secTable, cols), fks, nil
}

// migrateTableFields — bitta jadval uchun har bir maydonni tekshiradi: yo'q
// bo'lsa qo'shadi, `id:` bilan nomi o'zgargan bo'lsa — qayta nomlaydi.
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
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+schemaFieldsTable+` WHERE table_name = $1 AND field_id = $2`, table, id); err != nil {
			return nil, fmt.Errorf("migrate %s: schema map: %w", table, translateError(err))
		}
		delete(fieldMap, id)
	}
	for _, f := range fields {
		desired := pgColumnName(f.Name)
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
				// Xarita bor, lekin ustun yo'q (masalan qo'lda o'chirilgan) — qayta qo'shamiz.
				if err := addColumn(ctx, tx, table, f); err != nil {
					return nil, err
				}
				changes = append(changes, MigrateChange{Table: table, Kind: MigrateAddColumn, Column: desired})
			}
			continue
		}

		// stored != desired — nomi o'zgargan.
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
			// Havola cheklovi nomi ham ustun bilan birga (tekşiruv M12): aks holda u eski nomda qolib, keyingi
			// qayta nomlaş yoki tur özgarişi cheklovni yangi nom bilan topa olmasdi.
			if err := renameFK(ctx, tx, table, stored, desired); err != nil {
				return nil, err
			}
			changes = append(changes, MigrateChange{Table: table, Kind: MigrateRenameColumn, From: stored, Column: desired})
		case !oldExists && newExists:
			// Allaqachon o'zgargan (masalan qo'lda) — xaritani sinxronlaymiz, DDL kerak emas.
		default: // ikkalasi ham yo'q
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

// addColumn — yangi ustun (HAR DOIM NULLABLE — qarang fayl boshidagi izoh).
func addColumn(ctx context.Context, tx *sql.Tx, table string, f metadata.FieldDef) error {
	col, fk, err := fieldColumn(table, f, false)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "ALTER TABLE "+table+" ADD COLUMN "+col+";"); err != nil {
		return fmt.Errorf("migrate %s: add column: %w", table, translateError(err))
	}
	if f.Type == metadata.TypeBool {
		if err := fillFalse(ctx, tx, table, pgColumnName(f.Name)); err != nil {
			return err
		}
	}
	if fk != nil {
		if err := applyFKs(ctx, tx, []fkRef{*fk}); err != nil {
			return err
		}
	}
	return nil
}

// fillFalse - keyin qöşilgan bool ustunda eski qatorlar false oladi (tekşiruv M3, 2026-12-20): NULL qolsa ular
// `?ustun=false` filtridan tuşib qolardi (masalan `hierarchical: true` dan keyin `is_group=false` - böş röyxat).
func fillFalse(ctx context.Context, tx *sql.Tx, table, col string) error {
	if _, err := tx.ExecContext(ctx, "UPDATE "+table+" SET "+col+" = false WHERE "+col+" IS NULL"); err != nil {
		return fmt.Errorf("migrate %s.%s: eski qatorlarga false: %w", table, col, translateError(err))
	}
	return nil
}

// fkDefer - MigrateSchemaOpts maʼlumotnoma/hujjat bosqiçida FK cheklovlarini yiğadi (keyin bir yöla qöşiladi).
type fkDefer struct{ list []fkRef }

type fkDeferKey struct{}

// renameFK - ustun qayta nomlanganda uning `fk_<jadval>_<ustun>` cheklovini ham qayta nomlaydi (bölsa).
func renameFK(ctx context.Context, tx *sql.Tx, table, from, to string) error {
	oldName, newName := safeIdent("fk", table, from), safeIdent("fk", table, to)
	var n int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM pg_constraint WHERE conrelid = to_regclass($1) AND conname = $2", table, oldName).Scan(&n); err != nil {
		return fmt.Errorf("migrate %s: FK %s: %w", table, oldName, translateError(err))
	}
	if n == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s RENAME CONSTRAINT %s TO %s;", table, oldName, newName)); err != nil {
		return fmt.Errorf("migrate %s: FK %s -> %s: %w", table, oldName, newName, translateError(err))
	}
	return nil
}

func applyFKs(ctx context.Context, tx *sql.Tx, fks []fkRef) error {
	if d, ok := ctx.Value(fkDeferKey{}).(*fkDefer); ok {
		d.list = append(d.list, fks...)
		return nil
	}
	for _, fk := range fks {
		stmt := fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s(%s) ON DELETE %s;",
			fk.fromTable, safeIdent("fk", fk.fromTable, fk.fromColumn), fk.fromColumn, fk.toTable, colID, fk.onDelete)
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate %s: FK %s: %w", fk.fromTable, fk.fromColumn, translateError(err))
		}
	}
	return nil
}

func registerIDFields(ctx context.Context, tx *sql.Tx, table string, fields []metadata.FieldDef) error {
	for _, f := range fields {
		if f.ID == "" {
			continue
		}
		if err := setSchemaField(ctx, tx, table, f.ID, pgColumnName(f.Name)); err != nil {
			return err
		}
	}
	return nil
}

func tableExists(ctx context.Context, tx *sql.Tx, table string) (bool, error) {
	var exists bool
	err := tx.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = $1)`,
		table).Scan(&exists)
	return exists, translateError(err)
}

func columnExists(ctx context.Context, tx *sql.Tx, table, column string) (bool, error) {
	var exists bool
	err := tx.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2)`,
		table, column).Scan(&exists)
	return exists, translateError(err)
}

func loadSchemaFieldMap(ctx context.Context, tx *sql.Tx, table string) (map[string]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT field_id, column_name FROM `+schemaFieldsTable+` WHERE table_name = $1`, table)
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
		`INSERT INTO `+schemaFieldsTable+` (table_name, field_id, column_name) VALUES ($1, $2, $3)
		 ON CONFLICT (table_name, field_id) DO UPDATE SET column_name = EXCLUDED.column_name`,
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
	rows, err := tx.QueryContext(ctx, `SELECT tablename FROM pg_tables WHERE schemaname = current_schema()`)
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
