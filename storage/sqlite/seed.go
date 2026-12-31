package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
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
	q := fmt.Sprintf(`UPDATE %[1]s SET off_balance = NOT off_balance WHERE predefined = 0 AND EXISTS
(SELECT 1 FROM %[1]s p WHERE p.id = %[1]s.parent_id AND p.off_balance <> %[1]s.off_balance)`, table)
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
	for _, name := range sortedKeys2(reg.ChartsOfAccounts) {
		if err := SeedChartOfAccounts(ctx, conn, reg.ChartsOfAccounts[name]); err != nil {
			return err
		}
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
