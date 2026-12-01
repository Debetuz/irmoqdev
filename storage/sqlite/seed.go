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
	table := ChartTable(chart.Name)
	q := fmt.Sprintf(`INSERT INTO %s (id, name, code, title, is_group, is_active, parent_id, predefined, required_subconto, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
	name = excluded.name,
	code = excluded.code,
	title = excluded.title,
	is_group = excluded.is_group,
	is_active = excluded.is_active,
	parent_id = excluded.parent_id,
	predefined = 1,
	required_subconto = excluded.required_subconto,
	updated_at = excluded.updated_at`, table)

	now := formatTime(time.Now())
	for _, acc := range parentFirstOrder(chart) {
		var parentID any
		if p, ok := acc.Parent(); ok {
			parentID = chart.AccountID(p.Name).String()
		}
		names := acc.RequiredSubconto
		if names == nil {
			names = []string{}
		}
		subJSON, err := json.Marshal(names)
		if err != nil {
			return fmt.Errorf("sqlite: SeedChartOfAccounts: ChartOfAccounts.%s: hisob %q: %w", chart.Name, acc.Name, err)
		}
		if _, err := conn.ExecContext(ctx, q, chart.AccountID(acc.Name).String(), acc.Name, acc.Code, acc.Title,
			boolToInt(acc.IsGroup), boolToInt(acc.IsActive), parentID, string(subJSON), now, now); err != nil {
			return fmt.Errorf("sqlite: SeedChartOfAccounts: ChartOfAccounts.%s: hisob %q yozilmadi: %w", chart.Name, acc.Name, translateError(err))
		}
	}
	return nil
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
