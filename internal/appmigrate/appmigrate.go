// Package appmigrate - konfiguratsiya maʼlumot migratsiyasi (P9, `app.yaml` `migrations:`): versiya tartibida, bir marta,
// bitta tranzaksiyada. Dastur işga tuşganda (standalone), konfiguratsiya testlarining yangi bazasida (irmoq test) va
// serverning yangi bazasida (`irmoqapi -apply-ddl`, SQLite va PostgreSQL).
package appmigrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
	"github.com/Debetuz/irmoqdev/version"
)

// migrationSettingPrefix+versiya - migratsiya bajarilgan belgisi (irmoq_settings).
const migrationSettingPrefix = "app_migration_"

// Engine - migratsiya işlaydigan baza: *sqlite.Engine yoki *postgres.Engine.
type Engine interface {
	DB() *sql.DB
	Setting(ctx context.Context, key string) (string, bool, error)
}

// migTx - migratsiya tranzaksiyasi. SQL bitta yoziladi (parametr - `?`, ustunlar kiçik harfda), saqlaş turlari farqi
// (parametr belgisi, vaqt, jadval nomlari, DDL) şu yerda.
type migTx struct {
	*sql.Tx
	pg bool
}

// bind - `?` -> `$1, $2, ...` (PostgreSQL). Migratsiya SQL'ida matn literali içida `?` yöq.
func (t migTx) bind(q string) string {
	if !t.pg {
		return q
	}
	var b strings.Builder
	n := 0
	for _, r := range q {
		if r == '?' {
			n++
			fmt.Fprintf(&b, "$%d", n)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (t migTx) exec(ctx context.Context, q string, args ...any) (sql.Result, error) {
	return t.ExecContext(ctx, t.bind(q), args...)
}

func (t migTx) queryRow(ctx context.Context, q string, args ...any) *sql.Row {
	return t.QueryRowContext(ctx, t.bind(q), args...)
}

// now - created_at / updated_at qiymati: SQLite'da matn, PostgreSQL'da TIMESTAMPTZ.
func (t migTx) now() any {
	return t.time(time.Now())
}

// ddl - sxemaning jadval va indeks buyruqlari.
func (t migTx) ddl(reg *metadata.SchemaRegistry) (tables, indexes []string, err error) {
	if t.pg {
		d, err := postgres.GenerateDDL(reg)
		return d.CreateTables, d.CreateIndexes, err
	}
	d, err := sqlite.GenerateDDL(reg)
	return d.CreateTables, d.CreateIndexes, err
}

// table - obyekt jadvali nomi (uzun nom PostgreSQL'da boşqaça qisqaradi).
func (t migTx) table(kind, name string) string {
	switch {
	case kind == "Register" && t.pg:
		return postgres.RegisterTable(name)
	case kind == "Register":
		return sqlite.RegisterTable(name)
	case kind == "Totals" && t.pg:
		return postgres.RegisterTotalsTable(name)
	case kind == "Totals":
		return sqlite.RegisterTotalsTable(name)
	case kind == "InformationRegister" && t.pg:
		return postgres.InfoRegisterTable(name)
	case kind == "InformationRegister":
		return sqlite.InfoRegisterTable(name)
	case kind == "Document" && t.pg:
		return postgres.DocumentTable(name)
	case kind == "Document":
		return sqlite.DocumentTable(name)
	case t.pg:
		return postgres.CatalogTable(name)
	default:
		return sqlite.CatalogTable(name)
	}
}

// Pending - ilovada hali bajarilmagan maʼlumot migratsiyasi bormi (P9). Bor bölsa registrga yangi
// ölçov qöşilişi ruxsat: migratsiya skripti uni töldiradi, jamlanma qayta quriladi (tableShapeDiff). Haqiqatan
// töldirilganini Run skriptdan keyin tekşiradi (checkDimensions).
func Pending(ctx context.Context, eng Engine, reg *metadata.SchemaRegistry) (bool, error) {
	if reg.App == nil {
		return false, nil
	}
	for _, m := range reg.App.Migrations {
		val, ok, err := eng.Setting(ctx, migrationSettingPrefix+m.Version)
		if err != nil {
			return false, fmt.Errorf("migratsiya holatini o'qishda xato (%s): %w", m.Version, err)
		}
		if !ok || val != "1" {
			return true, nil
		}
	}
	return false, nil
}

// Run — P9 (2026-12-02): `app.yaml` dagi `migrations:` skriptlarini
// versiya tartibida, bir marta va BITTA tranzaksiya ichida bajaradi.
// Har qanday xatoda tranzaksiya bekor qilinadi — baza o'zgarmaydi.
func Run(ctx context.Context, eng Engine, reg *metadata.SchemaRegistry, logf func(string, ...any), lang ...string) error {
	if reg.App == nil || len(reg.App.Migrations) == 0 {
		return nil
	}
	pending, err := pendingMigrations(reg, func(key string) (string, bool, error) { return eng.Setting(ctx, key) })
	if err != nil || len(pending) == 0 {
		return err
	}

	_, pg := eng.(*postgres.Engine)
	raw, err := eng.DB().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("migratsiya tranzaksiyasini boshlashda xato: %w", err)
	}
	tx := migTx{Tx: raw, pg: pg}
	defer func() { _ = tx.Rollback() }()

	if err := runPending(ctx, tx, reg, pending, logf, lang...); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("migratsiya tranzaksiyasini saqlashda xato: %w", err)
	}
	return nil
}

// Install - yangi baza: jadvallar, Hisoblar rejasi va `migrations:` boşlang'iç maʼlumoti BITTA tranzaksiyada. Avval
// jadvallar alohida saqlanardi (2026-12-28, Codex topilmasi): migratsiya yiqilsa, asosiy taşkilotsiz çala baza qolib,
// keyingi oddiy işga tuşiriş uni tayyor deb oçardi. Endi xato yoki uzilişdan keyin baza böş - örnatiş qaytadan boşlanadi.
// DDL buyruqlari sonini qaytaradi.
func Install(ctx context.Context, eng Engine, reg *metadata.SchemaRegistry, logf func(string, ...any), lang ...string) (int, error) {
	_, pg := eng.(*postgres.Engine)
	var stmts []string
	if pg {
		d, err := postgres.GenerateDDL(reg)
		if err != nil {
			return 0, fmt.Errorf("DDL generatsiyasida xato: %w", err)
		}
		stmts = d.Statements()
	} else {
		d, err := sqlite.GenerateDDL(reg)
		if err != nil {
			return 0, fmt.Errorf("DDL generatsiyasida xato: %w", err)
		}
		stmts = d.Statements()
	}
	raw, err := eng.DB().BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("örnatiş tranzaksiyasini boşlaşda xato: %w", err)
	}
	tx := migTx{Tx: raw, pg: pg}
	defer func() { _ = tx.Rollback() }()

	apply, seed, settings := sqlite.ApplyDDLTx, func() error { return sqlite.SeedAllChartsOfAccounts(ctx, raw, reg) }, sqlite.SettingsDDL
	if pg {
		apply, seed, settings = postgres.ApplyDDLTx, func() error { return postgres.SeedAllChartsOfAccounts(ctx, raw, reg) }, postgres.SettingsDDL
	}
	if err := apply(ctx, raw, append(stmts[:len(stmts):len(stmts)], settings)); err != nil {
		return 0, fmt.Errorf("DDL bazaga qo'llashda xato: %w", err)
	}
	if err := seed(); err != nil {
		return 0, fmt.Errorf("ChartOfAccounts seed qilishda xato: %w", err)
	}
	pending, err := pendingMigrations(reg, func(key string) (val string, ok bool, err error) {
		err = tx.queryRow(ctx, "SELECT value FROM irmoq_settings WHERE key = ?", key).Scan(&val)
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, nil
		}
		return val, err == nil, err
	})
	if err == nil && len(pending) > 0 {
		err = runPending(ctx, tx, reg, pending, logf, lang...)
	}
	if err != nil {
		return 0, fmt.Errorf("maʼlumot migratsiyasida xato, baza yaratilmadi: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("yangi bazani saqlaşda xato: %w", err)
	}
	return len(stmts), nil
}

// pendingMigrations - hali bajarilmagan migratsiyalar, versiya tartibida.
func pendingMigrations(reg *metadata.SchemaRegistry, setting func(key string) (string, bool, error)) ([]metadata.AppMigrationDef, error) {
	if reg.App == nil {
		return nil, nil
	}
	migs := make([]metadata.AppMigrationDef, len(reg.App.Migrations))
	copy(migs, reg.App.Migrations)
	sort.Slice(migs, func(i, j int) bool {
		return version.Compare(migs[i].Version, migs[j].Version) < 0
	})
	var pending []metadata.AppMigrationDef
	for _, m := range migs {
		val, ok, err := setting(migrationSettingPrefix + m.Version)
		if err != nil {
			return nil, fmt.Errorf("migratsiya holatini o'qishda xato (%s): %w", m.Version, err)
		}
		if ok && val == "1" {
			continue
		}
		pending = append(pending, m)
	}
	return pending, nil
}

// runPending - skriptlar, belgilar va jamlanmalar çaqiruvçining tranzaksiyasida (saqlaş - çaqiruvçida).
func runPending(ctx context.Context, tx migTx, reg *metadata.SchemaRegistry, pending []metadata.AppMigrationDef, logf func(string, ...any), lang ...string) error {
	touched := map[string]bool{} // fill_null tegingan registrlar (jamlanmasi qayta quriladi)
	cb := businesslogic.MigrationCallbacks{
		Lang: strings.Join(lang, ""),
		FillNull: func(target, column string, value interface{}) (int64, error) {
			table, field, ok := resolveMigrationTarget(tx, reg, target, column)
			if !ok {
				return 0, fmt.Errorf("migratsiya: %q jadvalida %q ustuni topilmadi", target, column)
			}
			if kind, name, _ := strings.Cut(target, "."); kind == "Register" {
				touched[name] = true
			}
			arg, err := tx.value(field, value)
			if err != nil {
				return 0, fmt.Errorf("migratsiya fill_null(%s, %s): %w", target, column, err)
			}
			if arg == nil || arg == "" {
				return 0, fmt.Errorf("migratsiya: %q.%s uchun bo'sh qiymat berildi", target, column)
			}
			col := strings.ToLower(column)
			res, err := tx.exec(ctx, fmt.Sprintf(`UPDATE "%s" SET "%s" = ? WHERE "%s" IS NULL`, table, col, col), arg)
			if err != nil {
				return 0, fmt.Errorf("migratsiya fill_null(%s, %s): %w", target, column, err)
			}
			return res.RowsAffected()
		},
		EnsureCatalog: func(catalog, matchField string, matchVal interface{}, attrs map[string]interface{}) (string, error) {
			cat, ok := reg.Catalogs[catalog]
			if !ok {
				return "", fmt.Errorf("migratsiya: Catalog.%s topilmadi", catalog)
			}
			match, ok := fieldNamed(cat.Attributes, matchField)
			if !ok {
				return "", fmt.Errorf("migratsiya: Catalog.%s da %q maydoni yo'q", catalog, matchField)
			}
			matchArg, err := tx.value(match, matchVal)
			if err != nil {
				return "", fmt.Errorf("migratsiya ensure_catalog(%s): %w", catalog, err)
			}
			if matchArg == nil {
				return "", fmt.Errorf("migratsiya: Catalog.%s, %q böyiça qidiriş uçun qiymat berilmagan", catalog, matchField)
			}
			tbl := tx.table("Catalog", catalog)
			mf := strings.ToLower(matchField)
			var existingID string
			err = tx.queryRow(ctx, fmt.Sprintf(`SELECT id FROM "%s" WHERE "%s" = ? AND NOT deleted LIMIT 1`, tbl, mf), matchArg).Scan(&existingID)
			if err == nil {
				return existingID, nil
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return "", fmt.Errorf("migratsiya ensure_catalog(%s): %w", catalog, err)
			}
			id := uuid.Must(uuid.NewV7()).String()
			now := tx.now()
			cols := []string{"id", "deleted", "created_at", "updated_at"}
			placeholders := []string{"?", "?", "?", "?"}
			args := []any{id, false, now, now}
			seen := map[string]bool{"id": true, "deleted": true, "created_at": true, "updated_at": true}
			cols = append(cols, `"`+mf+`"`)
			placeholders = append(placeholders, "?")
			args = append(args, matchArg)
			seen[mf] = true
			for k, v := range attrs {
				kl := strings.ToLower(k)
				attr, ok := fieldNamed(cat.Attributes, k)
				if seen[kl] || !ok {
					continue
				}
				arg, err := tx.value(attr, v)
				if err != nil {
					return "", fmt.Errorf("migratsiya ensure_catalog(%s): %w", catalog, err)
				}
				seen[kl] = true
				cols = append(cols, `"`+kl+`"`)
				placeholders = append(placeholders, "?")
				args = append(args, arg)
			}
			// Qolgan string/bool ustunlar SQLite'da NOT NULL bo'ladi (bo'sh matn "" / false).
			for _, a := range cat.Attributes {
				al := strings.ToLower(a.Name)
				if seen[al] {
					continue
				}
				if a.Type == metadata.TypeString {
					cols = append(cols, `"`+al+`"`)
					placeholders = append(placeholders, "?")
					args = append(args, "")
				} else if a.Type == metadata.TypeBool {
					cols = append(cols, `"`+al+`"`)
					placeholders = append(placeholders, "?")
					args = append(args, false)
				}
			}
			q := fmt.Sprintf(`INSERT INTO "%s" (%s) VALUES (%s)`, tbl, strings.Join(cols, ", "), strings.Join(placeholders, ", "))
			if _, err := tx.exec(ctx, q, args...); err != nil {
				return "", fmt.Errorf("migratsiya ensure_catalog insert(%s): %w", catalog, err)
			}
			if _, err := tx.exec(ctx, `INSERT INTO irmoq_settings (key, value) VALUES (?, '1')`, storage.StarterKey(cat.Name, id)); err != nil {
				return "", fmt.Errorf("migratsiya ensure_catalog(%s): %w", catalog, err)
			}
			return id, nil
		},
		EnsureConstant: func(name string, value interface{}) (interface{}, error) {
			return ensureConstant(ctx, tx, reg, name, value)
		},
	}

	for _, m := range pending {
		if err := businesslogic.RunMigration(ctx, reg, m.Source, cb); err != nil {
			return fmt.Errorf("migratsiya %s (%s) xatosi: %w", m.Version, m.Script, err)
		}
		if _, err := tx.exec(ctx,
			`INSERT INTO irmoq_settings (key, value) VALUES (?, '1') ON CONFLICT(key) DO UPDATE SET value = '1'`,
			migrationSettingPrefix+m.Version); err != nil {
			return fmt.Errorf("migratsiya belgisini yozishda xato (%s): %w", m.Version, err)
		}
		logf("konfiguratsiya ma'lumot migratsiyasi bajarildi: %s (%s)", m.Version, m.Script)
	}

	if err := checkDimensions(ctx, tx, reg, touched); err != nil {
		return err
	}
	// Jamlanma (totals) harakatlardan hosila: o'lchov to'ldirilgan registrning jamlanma jadvali yangi tuzilma
	// bilan qayta yaratiladi (ADD COLUMN eski kalitni o'zgartirmaydi), bo'sh jadvalni ishga tushishdagi
	// SyncTotals harakatlardan to'ldiradi. Shu tranzaksiyada - migratsiya bekor bo'lsa jamlanma ham joyida.
	return resetTotalsTables(ctx, tx, reg, touched)
}

// checkDimensions - skriptlardan keyin: registrga qöşilgan ölçov haqiqatan töldirilganmi. Pending "kutilayotgan migratsiya
// bor" deb yangi ölçovga ruxsat beradi, lekin skript boşqa iş qilgan bölişi mumkin (2026-12-28, Codex topilmasi): eski
// harakatlar ölçovsiz qolib, jamlanma eski kalitda turardi va keyingi kirim kalit toqnaşuvi bilan yiqilardi.
//
// Majburiy ölçovda böş (NULL) harakat qolsa - xato, tranzaksiya bekor böladi. Ixtiyoriy ölçovda böş qiymat - töğri kalit
// (matnda "" körinişida). Jamlanma kaliti sxemadagidan farq qilgan registr touched'ga qöşiladi - qayta quriladi.
func checkDimensions(ctx context.Context, tx migTx, reg *metadata.SchemaRegistry, touched map[string]bool) error {
	names := make(map[string]bool, len(reg.Registers))
	for name := range reg.Registers {
		names[name] = true
	}
	for _, name := range sortedNames(names) {
		r := reg.Registers[name]
		table := tx.table("Register", name)
		want := map[string]bool{"month": true}
		for _, d := range r.Dimensions {
			col := strings.ToLower(d.Name)
			want[col] = true
			switch {
			case d.Optional && d.Type == metadata.TypeString:
				res, err := tx.exec(ctx, fmt.Sprintf(`UPDATE "%s" SET "%s" = '' WHERE "%s" IS NULL`, table, col, col))
				if err != nil {
					return fmt.Errorf("migratsiya: Register.%s, ölçov %q: %w", name, d.Name, err)
				}
				if n, err := res.RowsAffected(); err != nil || n > 0 {
					touched[name] = true
				}
			case !d.Optional:
				var n int64
				if err := tx.queryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM "%s" WHERE "%s" IS NULL`, table, col)).Scan(&n); err != nil {
					return fmt.Errorf("migratsiya: Register.%s, ölçov %q tekşirilmadi: %w", name, d.Name, err)
				}
				if n > 0 {
					return fmt.Errorf("migratsiya: Register.%s registrida %q ölçovi %d ta eski harakatda töldirilmagan. Migratsiya skriptiga migrate.fill_null(\"Register.%s\", \"%s\", qiymat) qöşing yoki ölçovni ixtiyoriy (optional: true) qiling",
						name, d.Name, n, name, d.Name)
				}
			}
		}
		if !r.Totals {
			continue
		}
		have, err := tx.keyColumns(ctx, tx.table("Totals", name))
		if err != nil {
			return fmt.Errorf("migratsiya: Register.%s jamlanma kaliti öqilmadi: %w", name, err)
		}
		if strings.Join(sortedNames(have), ",") != strings.Join(sortedNames(want), ",") {
			touched[name] = true
		}
	}
	return nil
}

// keyColumns - jadvalning noyob kaliti (PRIMARY KEY yoki UNIQUE) ustunlari; jadval yöq bölsa böş.
func (t migTx) keyColumns(ctx context.Context, table string) (map[string]bool, error) {
	q := "SELECT name FROM pragma_table_info(?) WHERE pk > 0"
	if t.pg {
		q = "SELECT a.attname FROM pg_index i JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY(i.indkey) WHERE i.indrelid = to_regclass(?) AND i.indisunique"
	}
	rows, err := t.QueryContext(ctx, t.bind(q), table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out[n] = true
	}
	return out, rows.Err()
}

// resetTotalsTables - registrlar jamlanma jadvallarini (va ularning indekslarini) sxema bo'yicha qayta yaratadi.
func resetTotalsTables(ctx context.Context, tx migTx, reg *metadata.SchemaRegistry, registers map[string]bool) error {
	if len(registers) == 0 {
		return nil
	}
	tables, indexes, err := tx.ddl(reg)
	if err != nil {
		return fmt.Errorf("migratsiya: DDL generatsiyasida xato: %w", err)
	}
	for _, name := range sortedNames(registers) {
		r := reg.Registers[name]
		if r == nil || !r.Totals {
			continue
		}
		tt := tx.table("Totals", name)
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DROP TABLE IF EXISTS "%s"`, tt)); err != nil {
			return fmt.Errorf("migratsiya: %s jamlanmasi o'chirilmadi: %w", name, err)
		}
		var stmts []string
		for _, stmt := range tables {
			if createsTable(stmt, tt) {
				stmts = append(stmts, stmt)
			}
		}
		for _, stmt := range indexes {
			if strings.Contains(stmt, " ON "+tt+" ") || strings.Contains(stmt, " ON "+tt+"(") {
				stmts = append(stmts, stmt)
			}
		}
		if len(stmts) == 0 {
			return fmt.Errorf("migratsiya: %s jamlanma jadvali DDL'da topilmadi", name)
		}
		for _, stmt := range stmts {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("migratsiya: %s jamlanmasi yaratilmadi: %w", name, err)
			}
		}
	}
	return nil
}

func sortedNames(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// resolveMigrationTarget - `fill_null` nişoni ("Register.Stock", "org"): jadval nomi va maydon taʼrifi.
func resolveMigrationTarget(tx migTx, reg *metadata.SchemaRegistry, target, column string) (string, metadata.FieldDef, bool) {
	kind, name, _ := strings.Cut(target, ".")
	var fields []metadata.FieldDef
	switch kind {
	case "Register":
		if r := reg.Registers[name]; r != nil {
			fields = append(append(fields, r.Dimensions...), r.Resources...)
		}
	case "InformationRegister":
		if r := reg.InformationRegisters[name]; r != nil {
			fields = append(append(fields, r.Dimensions...), r.Fields...)
		}
	case "Catalog":
		if c := reg.Catalogs[name]; c != nil {
			fields = c.Attributes
		}
	case "Document":
		if d := reg.Documents[name]; d != nil {
			fields = d.HeaderFields
		}
	}
	f, ok := fieldNamed(fields, column)
	if !ok {
		return "", f, false
	}
	return tx.table(kind, name), f, true
}

// ensureConstant - konstantaning amaldagi qiymati (bazadagi yoki sxemadagi `default`); böş bölsa va value berilgan
// bölsa yozadi. Kiritilgan qiymat hech qaçon almaştirilmaydi. Faqat matn, enum va havola konstantalari.
func ensureConstant(ctx context.Context, tx migTx, reg *metadata.SchemaRegistry, name string, value interface{}) (interface{}, error) {
	var def *metadata.ConstantDef
	for i := range reg.Constants {
		if reg.Constants[i].Field.Name == name {
			def = &reg.Constants[i]
		}
	}
	if def == nil {
		return nil, fmt.Errorf("migratsiya: konstanta %q topilmadi", name)
	}
	switch def.Field.Type {
	case metadata.TypeString, metadata.TypeEnum, metadata.TypeRef:
	default:
		return nil, fmt.Errorf("migratsiya: konstanta %q - faqat matn, enum va havola turidagi konstanta (hozir %s)", name, def.Field.Type)
	}
	col := `"` + strings.ToLower(name) + `"`
	var cur sql.NullString
	err := tx.queryRow(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE id = ?", col, metadata.ConstantsTable), metadata.ConstantsRowID).Scan(&cur)
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("migratsiya: konstanta %s öqilmadi: %w", name, err)
	}
	if cur.Valid && cur.String != "" {
		return cur.String, nil
	}
	if value == nil || fmt.Sprint(value) == "" {
		if def.HasDefault {
			return def.Default, nil
		}
		return nil, nil
	}
	val, now := fmt.Sprint(value), tx.now()
	if exists {
		_, err = tx.exec(ctx, fmt.Sprintf("UPDATE %s SET %s = ?, version = version + 1, updated_at = ? WHERE id = ?", metadata.ConstantsTable, col), val, now, metadata.ConstantsRowID)
	} else {
		_, err = tx.exec(ctx, fmt.Sprintf("INSERT INTO %s (id, %s, created_at, updated_at) VALUES (?, ?, ?, ?)", metadata.ConstantsTable, col), metadata.ConstantsRowID, val, now, now)
	}
	if err != nil {
		return nil, fmt.Errorf("migratsiya: konstanta %s yozilmadi: %w", name, err)
	}
	return val, nil
}

// createsTable - "CREATE TABLE <nom> (" buyruği şu jadval uçunmi.
func createsTable(stmt, table string) bool {
	f := strings.Fields(stmt)
	return len(f) >= 3 && strings.EqualFold(f[0], "CREATE") && strings.EqualFold(f[1], "TABLE") && strings.Trim(f[2], `"(`) == table
}
