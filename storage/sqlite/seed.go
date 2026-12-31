package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// SeedChartOfAccounts — `storage/postgres/seed.go`dagi bilan BIR XIL vazifa va
// semantika (batafsil "nega" o'sha fayl boshida): hisoblar rejasini
// deterministik UUID'lar (metadata.ChartOfAccountsDef.AccountID) bilan
// `chart_<Nom>` jadvaliga IDEMPOTENT yozadi. Farqlar — faqat dialekt:
// `?` placeholder, `excluded.` (SQLite upsert, 3.24+), bool 0/1 sifatida,
// created_at/updated_at Go tomonidan formatlanadi (DDL'da DEFAULT yo'q —
// ddl.go, 7-band).
func SeedChartOfAccounts(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef) error {
	return seedChart(ctx, conn, chart, false)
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

func seedChart(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef, _ bool) error {
	for _, acc := range parentFirstOrder(chart) {
		if _, err := seedAccount(ctx, conn, chart, acc, false); err != nil {
			return err
		}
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
			if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE id = ?", parentID).Scan(&n); err != nil {
				return false, fmt.Errorf("sqlite: ChartOfAccounts.%s: hisob %q o'qilmadi: %w", chart.Name, acc.Name, translateError(err))
			}
			if n == 0 {
				return false, nil // ota hisob yozilmagan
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
	if db, ok := conn.(*sql.DB); ok && len(reg.ChartsOfAccounts) > 0 { // rad etilgan belgi yarim yozilgan rejani qoldirmasin
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("sqlite: hisoblar rejasi: %w", translateError(err))
		}
		defer func() { _ = tx.Rollback() }()
		if err := SeedAllChartsOfAccounts(ctx, tx, reg); err != nil {
			return err
		}
		return tx.Commit()
	}
	for _, name := range sortedKeys2(reg.ChartsOfAccounts) {
		chart := reg.ChartsOfAccounts[name]
		was, err := offBalanceMarks(ctx, conn, chart)
		if err != nil {
			return err
		}
		if err := SeedChartOfAccounts(ctx, conn, chart); err != nil {
			return err
		}
		if was == nil {
			continue
		}
		if !chart.HasOffBalance() { // oxirgi belgi sxemadan olib taşlandi: ustun qoladi, belgi - yöq
			if _, err := conn.ExecContext(ctx, "UPDATE "+ChartTable(name)+" SET off_balance = 0 WHERE off_balance"); err != nil {
				return fmt.Errorf("sqlite: ChartOfAccounts.%s: balansdan taşqari belgisi: %w", name, translateError(err))
			}
		}
		now, err := offBalanceMarks(ctx, conn, chart)
		if err != nil {
			return err
		}
		for id, off := range was {
			if now[id] != off {
				if err := checkMarkedEntries(ctx, conn, reg, chart); err != nil {
					return err
				}
				break
			}
		}
	}
	return nil
}

// offBalanceMarks - bazadagi hisoblarning belgisi (id -> balansdan taşqari); ustun yöq bölsa nil.
func offBalanceMarks(ctx context.Context, conn execQuerier, chart *metadata.ChartOfAccountsDef) (map[string]bool, error) {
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
	rows, err := conn.QueryContext(ctx, "SELECT id, off_balance FROM "+table)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		var off bool
		if err := rows.Scan(&id, &off); err != nil {
			return nil, wrap(err)
		}
		out[id] = off
	}
	if err := rows.Err(); err != nil {
		return nil, wrap(err)
	}
	return out, nil
}

// checkMarkedEntries - belgi almaşgaç eski provodka qoidaga mos qolişi şart: bir tomoni balansda, ikkinçisi balansdan
// taşqarida bölsa yoki yolğiz tomon balans hisobi bölib qolsa, ötgan davr balansi teng çiqmaydi. Bunday almaştiriş rad etiladi.
func checkMarkedEntries(ctx context.Context, conn execQuerier, reg *metadata.SchemaRegistry, chart *metadata.ChartOfAccountsDef) error {
	for _, name := range sortedKeys2(reg.AccountingRegisters) {
		if c := reg.AccountingRegisters[name].Chart(); c == nil || c.Name != chart.Name {
			continue
		}
		var dt, ct string
		err := conn.QueryRowContext(ctx, fmt.Sprintf(`SELECT COALESCE(d.code, '-'), COALESCE(c.code, '-') FROM %[1]s l
LEFT JOIN %[2]s d ON d.id = l.debit_account LEFT JOIN %[2]s c ON c.id = l.credit_account
WHERE d.off_balance <> c.off_balance OR (d.id IS NULL AND NOT c.off_balance) OR (c.id IS NULL AND NOT d.off_balance) LIMIT 1`,
			LedgerTable(name), ChartTable(chart.Name))).Scan(&dt, &ct)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return fmt.Errorf("sqlite: AccountingRegister.%s: %w", name, translateError(err))
		}
		return fmt.Errorf("ChartOfAccounts.%s: off_balance belgisini almaştirib bölmaydi: AccountingRegister.%s da Dt %s Kt %s provodkasi bor, "+
			"yangi belgi bilan u balansni buzadi. Belgini qaytaring yoki avval şu provodkalarning hujjatlarini bekor qiling", chart.Name, name, dt, ct)
	}
	return nil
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
