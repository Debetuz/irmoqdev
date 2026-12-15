package query

import (
	"context"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

// TOTALS ... BY account HIERARCHY (2026-12-16; 1C "ИТОГИ ПО Счет ИЕРАРХИЯ"): hisob guruhlari (2900 -> 2910)
// guruh tugunlari bo'lib chiqadi, guruhga kirmagan hisoblar ildizda; jamlanma - guruh ichidagi qatorlar yig'indisi.
func TestExec_TotalsHierarchy(t *testing.T) {
	reg := demoReg(t)
	chart := reg.ChartsOfAccounts["Main"]
	backends := setupVirtual(t, reg, append(demoSeedWithStock(reg), ledgerRows(reg)...))
	src := `SELECT l.account AS a, l.amount_debit AS d FROM Ledger.Journal.BalanceAndTurnover(&From, &To) AS l ORDER BY l.account.code
		TOTALS SUM(d) BY OVERALL, a HIERARCHY`
	plan, err := Prepare(src, reg)
	if err != nil {
		t.Fatal(err)
	}
	if got := Format(mustParse(t, src)); !strings.Contains(got, "BY OVERALL, a HIERARCHY") {
		t.Fatalf("Format HIERARCHY'ni yo'qotdi: %s", got)
	}
	for _, b := range backends {
		res, err := RunPlan(context.Background(), b.eng, plan, map[string]any{"From": nil, "To": nil}, storage.QueryOptions{})
		if err != nil {
			t.Fatalf("[%s] %v", b.name, err)
		}
		root := res.Totals.Root
		if root.Level != "OVERALL" || root.Totals[0] != "1590.75" {
			t.Fatalf("[%s] OVERALL: %+v", b.name, root.Totals)
		}
		var grp *TotalsNode
		for _, c := range root.Children {
			if c.Key == chart.AccountID("acc_29").String() {
				grp = c
			}
		}
		if grp == nil || !grp.Group || len(grp.Rows) != 1 || grp.Totals[0] != "1290.75" {
			t.Fatalf("[%s] 2900 guruhi: %+v", b.name, grp)
		}
		if grp.Rows[0][0] != chart.AccountID("acc_2910").String() {
			t.Fatalf("[%s] guruh qatori 2910 emas: %v", b.name, grp.Rows[0])
		}
		if len(root.Rows) != 3 { // 4010, 6010, 9020 - guruhsiz
			t.Fatalf("[%s] ildiz qatorlari: %d", b.name, len(root.Rows))
		}
		if len(res.Totals.Source) != 1 || res.Totals.Source[0] != 1 {
			t.Fatalf("[%s] totals_source: %v", b.name, res.Totals.Source)
		}
	}
}

func TestResolve_TotalsHierarchyNeedsHierarchicalRef(t *testing.T) {
	reg := demoReg(t)
	_, err := Prepare(`SELECT l.account.code AS c, l.amount_debit AS d FROM Ledger.Journal.BalanceAndTurnover(&From, &To) AS l TOTALS SUM(d) BY c HIERARCHY`, reg)
	if err == nil || !strings.Contains(err.Error(), "HIERARCHY") {
		t.Fatalf("matn ustunida HIERARCHY rad etilishi kerak edi: %v", err)
	}
}

func mustParse(t *testing.T, src string) *Query {
	t.Helper()
	q, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	return q
}
