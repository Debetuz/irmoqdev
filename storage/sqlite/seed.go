package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// SeedChartOfAccounts — `storage/postgres/seed.go`dagi bilan BIR XIL vazifa va
// semantika (batafsil "nega" o'sha fayl boshida): hisoblar rejasini
// deterministik UUID'lar (metadata.ChartOfAccountsDef.AccountID) bilan
// `chart_<Nom>` jadvaliga IDEMPOTENT yozadi. Farqlar — faqat dialekt:
// `?` placeholder, `excluded.` (SQLite upsert, 3.24+), bool 0/1 sifatida,
// created_at/updated_at Go tomonidan formatlanadi (DDL'da DEFAULT yo'q —
// ddl.go, 7-band).
//
// Balansdan taşqari belgisi almaşsa eski provodkalar bu yerda ham tekşiriladi (seedCharts).
func SeedChartOfAccounts(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef) error {
	return seedInTx(ctx, conn, []*metadata.ChartOfAccountsDef{chart}, nil)
}

// SeedMissingChartAccounts — faqat bazada YO'Q oldindan belgilangan hisoblarni qo'shadi (0.43): mavjudlari
// (foydalanuvchi tahrirlari bilan) o'zgarmaydi. Sxema versiyasi o'zgarmagan ishga tushishda chaqiriladi -
// 0.42 gacha Konfigurator qayta yuklashi seed qilmagan bazalarni tuzatadi.
func SeedMissingChartAccounts(ctx context.Context, conn execQuerier, reg *metadata.SchemaRegistry) ([]string, error) {
	var skipped []string
	for _, name := range sortedKeys2(reg.ChartsOfAccounts) {
		chart := reg.ChartsOfAccounts[name]
		for _, acc := range parentFirstOrder(chart) {
			ok, err := seedAccount(ctx, conn, chart, acc, true)
			if err != nil {
				return skipped, err
			}
			if !ok {
				skipped = append(skipped, chart.Name+"."+acc.Name)
			}
		}
	}
	return skipped, nil
}

// seedChart - rejaning hisoblari. Belgilari bazadagidek qoldirilgan rejada (KeepOffBalance) mavjud hisoblarga tegilmaydi: hisob
// boşqa guruhga köçirilgan bölsa, u yangi guruhda eski belgi bilan qolib ketardi.
func seedChart(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef) error {
	for _, acc := range parentFirstOrder(chart) {
		if _, err := seedAccount(ctx, conn, chart, acc, chart.Kept()); err != nil {
			return err
		}
	}
	if chart.Kept() {
		return nil
	}
	return inheritOffBalance(ctx, conn, chart)
}

// inheritOffBalance - dasturda qöşilgan hisob otasining belgisini oladi (metadata bilan bir xil qoida): guruh sxemada
// keyin balansdan taşqari qilinsa, uning ostidagilar eski belgi bilan qolmaydi. Har ötiş bir pogʼona pastga tuşadi.
func inheritOffBalance(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef) error {
	if !chart.HasOffBalance() {
		return nil
	}
	table := ChartTable(chart.Name)
	// Sxemadagi hisoblar belgisini YAML beradi; YAML'dan olib taşlangan, lekin bazada qolgani - otasidan.
	ids := []string{"''"}
	for _, a := range chart.OrderedAccounts() {
		ids = append(ids, "'"+chart.AccountID(a.Name).String()+"'")
	}
	q := fmt.Sprintf(`UPDATE %[1]s SET off_balance = NOT off_balance WHERE CAST(id AS TEXT) NOT IN (%[2]s) AND EXISTS
(SELECT 1 FROM %[1]s p WHERE p.id = %[1]s.parent_id AND p.off_balance <> %[1]s.off_balance)`, table, strings.Join(ids, ", "))
	for {
		res, err := conn.ExecContext(ctx, q)
		if err != nil {
			return fmt.Errorf("sqlite: ChartOfAccounts.%s: balansdan taşqari belgisi: %w", chart.Name, translateError(err))
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
	}
}

// seedAccount — bitta oldindan belgilangan hisob. onlyMissing: mavjud qator (id bo'yicha) o'zgarmaydi; kodi
// dasturda qo'shilgan boshqa hisobda band bo'lsa yozilmaydi va false qaytadi (ishga tushish to'xtamaydi).
func seedAccount(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef, acc *metadata.AccountDef, onlyMissing bool) (bool, error) {
	table := ChartTable(chart.Name)
	conflict := `ON CONFLICT (id) DO UPDATE SET
	name = excluded.name,
	code = excluded.code,
	title = excluded.title,
	is_group = excluded.is_group,
	is_active = excluded.is_active,
	parent_id = excluded.parent_id,
	predefined = 1,
	required_subconto = excluded.required_subconto,
	updated_at = excluded.updated_at`
	offCol, offVal := "", ""
	if chart.HasOffBalance() {
		offCol, offVal = ", off_balance", ", ?"
		conflict += ",\n\toff_balance = excluded.off_balance"
	}
	if onlyMissing {
		conflict = `ON CONFLICT DO NOTHING`
	}
	q := fmt.Sprintf(`INSERT INTO %s (id, name, code, title, is_group, is_active, parent_id, predefined, required_subconto, created_at, updated_at%s)
VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?%s)
%s`, table, offCol, offVal, conflict)
	id := chart.AccountID(acc.Name).String()
	var parentID any
	if p, ok := acc.Parent(); ok {
		parentID = chart.AccountID(p.Name).String()
	}
	if onlyMissing {
		var n int
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE id = ?", id).Scan(&n); err != nil {
			return false, fmt.Errorf("sqlite: ChartOfAccounts.%s: hisob %q o'qilmadi: %w", chart.Name, acc.Name, translateError(err))
		}
		if n > 0 {
			return true, nil
		}
		if parentID != nil {
			if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE id = ? AND is_group = 1", parentID).Scan(&n); err != nil {
				return false, fmt.Errorf("sqlite: ChartOfAccounts.%s: hisob %q o'qilmadi: %w", chart.Name, acc.Name, translateError(err))
			}
			if n == 0 {
				return false, nil // ota hisob yozilmagan yoki bazada hali guruh emas
			}
		}
	}
	names := acc.RequiredSubconto
	if names == nil {
		names = []string{}
	}
	subJSON, err := json.Marshal(names)
	if err != nil {
		return false, fmt.Errorf("sqlite: SeedChartOfAccounts: ChartOfAccounts.%s: hisob %q: %w", chart.Name, acc.Name, err)
	}
	now := formatTime(time.Now())
	args := []any{id, acc.Name, acc.Code, acc.Title, boolToInt(acc.IsGroup), boolToInt(acc.IsActive), parentID, string(subJSON), now, now}
	if offCol != "" {
		args = append(args, boolToInt(acc.OffBalance))
	}
	res, err := conn.ExecContext(ctx, q, args...)
	if err != nil {
		return false, fmt.Errorf("sqlite: SeedChartOfAccounts: ChartOfAccounts.%s: hisob %q yozilmadi: %w", chart.Name, acc.Name, translateError(err))
	}
	if onlyMissing {
		if n, err := res.RowsAffected(); err == nil && n == 0 {
			return false, nil // kod band
		}
	}
	return true, nil
}

// SeedAllChartsOfAccounts — postgres tengdoshi bilan bir xil: barcha
// ChartOfAccounts nom bo'yicha saralangan tartibda (bo'lmasa — hech narsa).
func SeedAllChartsOfAccounts(ctx context.Context, conn execQuerier, reg *metadata.SchemaRegistry) error {
	return seedInTx(ctx, conn, sortedCharts(reg), reg)
}

func sortedCharts(reg *metadata.SchemaRegistry) []*metadata.ChartOfAccountsDef {
	out := make([]*metadata.ChartOfAccountsDef, 0, len(reg.ChartsOfAccounts))
	for _, name := range sortedKeys2(reg.ChartsOfAccounts) {
		out = append(out, reg.ChartsOfAccounts[name])
	}
	return out
}

func seedInTx(ctx context.Context, conn execQuerier, charts []*metadata.ChartOfAccountsDef, reg *metadata.SchemaRegistry) error {
	if len(charts) == 0 {
		return nil
	}
	db, ok := conn.(*sql.DB)
	if !ok {
		return seedInCallerTx(ctx, conn, charts, reg)
	}
	tx, err := db.BeginTx(ctx, nil) // rad etilgan belgi yarim yozilgan rejani qoldirmasin
	if err != nil {
		return fmt.Errorf("sqlite: hisoblar rejasi: %w", translateError(err))
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := seedCharts(ctx, tx, charts, reg); err != nil {
		return err
	}
	return tx.Commit()
}

// seedInCallerTx - tranzaksiya çaqiruvçiniki: rad etilgan reja savepoint'gaça qaytariladi, çaqiruvçi xatodan keyin qolgan işini
// saqlasa belgi u bilan birga saqlanib qolmasin.
func seedInCallerTx(ctx context.Context, conn execQuerier, charts []*metadata.ChartOfAccountsDef, reg *metadata.SchemaRegistry) error {
	if _, err := conn.ExecContext(ctx, "SAVEPOINT irmoq_seed"); err != nil {
		return fmt.Errorf("sqlite: hisoblar rejasi: %w", translateError(err))
	}
	_, err := seedCharts(ctx, conn, charts, reg)
	if err != nil {
		for _, q := range []string{"ROLLBACK TO irmoq_seed", "RELEASE irmoq_seed"} {
			if _, rerr := conn.ExecContext(context.WithoutCancel(ctx), q); rerr != nil {
				return errors.Join(err, translateError(rerr))
			}
		}
		return err
	}
	_, err = conn.ExecContext(ctx, "RELEASE irmoq_seed")
	return translateError(err)
}

// seedCharts - rejalar tartib bilan yoziladi; belgisi almaşgan mavjud hisoblar röyxati qaytadi. reg faqat xabardagi jurnal nomi
// uçun (nil bölişi mumkin).
func seedCharts(ctx context.Context, conn execQuerier, charts []*metadata.ChartOfAccountsDef, reg *metadata.SchemaRegistry) ([]MigrateChange, error) {
	was := make([]map[string]accountMark, len(charts))
	for i, chart := range charts {
		var err error
		if was[i], err = offBalanceMarks(ctx, conn, chart); err != nil {
			return nil, err
		}
	}
	var changes []MigrateChange
	for i, chart := range charts {
		if err := seedChart(ctx, conn, chart); err != nil {
			return nil, err
		}
		if was[i] == nil || chart.Kept() {
			continue
		}
		if !chart.HasOffBalance() { // oxirgi belgi sxemadan olib taşlandi: ustun qoladi, belgi - yöq
			if _, err := conn.ExecContext(ctx, "UPDATE "+ChartTable(chart.Name)+" SET off_balance = 0 WHERE off_balance"); err != nil {
				return nil, fmt.Errorf("sqlite: ChartOfAccounts.%s: balansdan taşqari belgisi: %w", chart.Name, translateError(err))
			}
		}
		now, err := offBalanceMarks(ctx, conn, chart)
		if err != nil {
			return nil, err
		}
		var changed []string
		for _, id := range sortedKeys2(was[i]) {
			if now[id].off != was[i][id].off {
				changed = append(changed, id)
				changes = append(changes, MigrateChange{Table: ChartTable(chart.Name), Kind: MigrateAccountMark, Column: now[id].code, To: fmt.Sprint(now[id].off)})
			}
		}
		if err := checkMarkedEntries(ctx, conn, chart, reg, changed, was[i]); err != nil {
			return nil, err
		}
	}
	return changes, nil
}

// KeepChartMarks - sxemaning balansdan taşqari belgilari örniga bazadagilari olinadi (baza özgarmaydi). Qaytadi: belgisi farq
// qilgan hisoblar ("Main: 5010, 001"). Provodka qoidasi bazadagi belgiga tayanadi, şuning uçun sxema undan ajralib turmasin.
// Bunday rejaning mavjud hisoblariga keyingi yozişda ham tegilmaydi (seedChart).
func (e *Engine) KeepChartMarks(ctx context.Context, reg *metadata.SchemaRegistry) ([]string, error) {
	var out []string
	for _, name := range sortedKeys2(reg.ChartsOfAccounts) {
		chart := reg.ChartsOfAccounts[name]
		var cols int
		if err := e.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM pragma_table_info(?)", ChartTable(name)).Scan(&cols); err != nil {
			return nil, translateError(err)
		}
		if cols == 0 {
			continue // yangi reja: jadvali hali yöq, belgilari sxemadagidek yoziladi
		}
		have, err := offBalanceMarks(ctx, e.db, chart)
		if err != nil {
			return nil, err
		}
		var marks map[string]bool
		if have != nil {
			marks = map[string]bool{}
			for id, m := range have {
				marks[id] = m.off
			}
		}
		if differ := chart.KeepOffBalance(marks); len(differ) > 0 {
			out = append(out, name+": "+strings.Join(differ, ", "))
		}
	}
	return out, nil
}

type accountMark struct {
	code string
	off  bool
}

// offBalanceMarks - bazadagi hisoblarning belgisi (hisob ID si böyiça); ustun yöq bölsa nil.
func offBalanceMarks(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef) (map[string]accountMark, error) {
	table, n := ChartTable(chart.Name), 0
	wrap := func(err error) error {
		return fmt.Errorf("sqlite: ChartOfAccounts.%s: balansdan taşqari belgisi: %w", chart.Name, translateError(err))
	}
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = 'off_balance'", table).Scan(&n); err != nil {
		return nil, wrap(err)
	}
	if n == 0 {
		return nil, nil
	}
	rows, err := conn.QueryContext(ctx, "SELECT id, code, off_balance FROM "+table)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	out := map[string]accountMark{}
	for rows.Next() {
		var id string
		var m accountMark
		if err := rows.Scan(&id, &m.code, &m.off); err != nil {
			return nil, wrap(err)
		}
		out[id] = m
	}
	if err := rows.Err(); err != nil {
		return nil, wrap(err)
	}
	return out, nil
}

// checkMarkedEntries - belgi almaşgaç eski provodka qoidaga mos qolişi şart: bir tomoni balansda, ikkinçisi balansdan
// taşqarida bölsa yoki yolğiz tomon balans hisobi bölib qolsa, ötgan davr balansi teng çiqmaydi. Bunday almaştiriş rad etiladi.
// Faqat belgisi almaşgan hisoblarning provodkalari söraladi (hisob ustunlarida indeks bor; hisob köp uçrasa rejalaştiruvçi
// baribir jadvalni töliq öqişi mumkin).
// Xatoda hisobning ESKI kodi yoziladi: almaştiriş bekor bölgaç administrator şuni köradi.
func checkMarkedEntries(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef, reg *metadata.SchemaRegistry, changed []string, was map[string]accountMark) error {
	if len(changed) == 0 {
		return nil
	}
	ledgers, err := chartLedgers(ctx, conn, chart)
	if err != nil {
		return err
	}
	code := func(id sql.NullString, now string) string {
		if m, ok := was[id.String]; ok {
			return m.code
		}
		return now
	}
	for _, table := range ledgers {
		for part := range slices.Chunk(changed, 500) {
			args := make([]any, len(part))
			for i, id := range part {
				args[i] = id
			}
			for _, side := range []string{"debit_account", "credit_account"} {
				var dt, ct sql.NullString
				var dtCode, ctCode string
				err := conn.QueryRowContext(ctx, markedEntriesSQL(table, ChartTable(chart.Name), side, len(part)), args...).Scan(&dt, &ct, &dtCode, &ctCode)
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				if err != nil {
					return fmt.Errorf("sqlite: %s: %w", table, translateError(err))
				}
				return &storage.ChartMarksError{Chart: chart.Name, Ledger: ledgerName(reg, table), Debit: code(dt, dtCode), Credit: code(ct, ctCode)}
			}
		}
	}
	return nil
}

// chartLedgers - rejaga havola qiladigan provodka jadvallari, nom tartibida. Sxemadan emas, bazadan: sxemadan olib taşlangan
// jurnal provodkalari bilan qoladi va keyin qaytarilsa, tekşirilmagan belgiga zid bölib çiqardi.
func chartLedgers(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef) ([]string, error) {
	rows, err := conn.QueryContext(ctx, `SELECT DISTINCT m.name FROM sqlite_master m JOIN pragma_foreign_key_list(m.name) f
WHERE m.type = 'table' AND f."table" = ? COLLATE NOCASE AND f."from" = 'debit_account' ORDER BY 1`, ChartTable(chart.Name))
	if err != nil {
		return nil, fmt.Errorf("sqlite: ChartOfAccounts.%s: jurnallari: %w", chart.Name, translateError(err))
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, translateError(err)
		}
		out = append(out, t)
	}
	return out, translateError(rows.Err())
}

// ledgerName - jadvalning sxemadagi nomi; sxemada yöq bölsa jadval nomi.
func ledgerName(reg *metadata.SchemaRegistry, table string) string {
	if reg != nil {
		for name := range reg.AccountingRegisters {
			if LedgerTable(name) == table {
				return name
			}
		}
	}
	return table
}

func markedEntriesSQL(ledger, chart, side string, n int) string {
	return fmt.Sprintf(`SELECT CAST(d.id AS TEXT), CAST(c.id AS TEXT), COALESCE(d.code, '-'), COALESCE(c.code, '-') FROM %[1]s l
LEFT JOIN %[2]s d ON d.id = l.debit_account LEFT JOIN %[2]s c ON c.id = l.credit_account
WHERE l.%[3]s IN (%[4]s) AND (d.off_balance <> c.off_balance OR (d.id IS NULL AND NOT c.off_balance) OR (c.id IS NULL AND NOT d.off_balance)) LIMIT 1`,
		ledger, chart, side, strings.TrimSuffix(strings.Repeat("?, ", n), ", "))
}

// parentFirstOrder — `storage/postgres/seed.go`dagi bilan AYNAN bir xil
// (peer backend'lar bir-birini import qilmaydi — ddl.go'dagi safeIdent kabi
// ataylab nusxa): har hisob o'z otasidan KEYIN chiqadi (parent_id FK uchun).
func parentFirstOrder(chart *metadata.ChartOfAccountsDef) []*metadata.AccountDef {
	remaining := chart.OrderedAccounts()
	placed := make(map[string]bool, len(remaining))
	out := make([]*metadata.AccountDef, 0, len(remaining))

	for len(remaining) > 0 {
		var next []*metadata.AccountDef
		progressed := false
		for _, a := range remaining {
			if p, ok := a.Parent(); ok && !placed[p.Name] {
				next = append(next, a)
				continue
			}
			out = append(out, a)
			placed[a.Name] = true
			progressed = true
		}
		if !progressed {
			out = append(out, next...)
			break
		}
		remaining = next
	}
	return out
}

func boolToInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
