package metadata

import (
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

func TestCalcExpr(t *testing.T) {
	v := map[string]decimal.Decimal{"a": decimal.RequireFromString("10"), "b": decimal.RequireFromString("4"), "z": decimal.Zero}
	for expr, want := range map[string]string{
		"a - b":             "6",
		"a - b * 2":         "2",
		"(a - b) * 2":       "12",
		"-a + 1":            "-9",
		"a / b":             "2.5",
		"(a - b) / a * 100": "60",
		"1.5 * b":           "6",
	} {
		n, _, err := parseCalcExpr(expr)
		if err != nil {
			t.Fatalf("%s: %v", expr, err)
		}
		got, ok := n.eval(v)
		if !ok || !got.Equal(decimal.RequireFromString(want)) {
			t.Errorf("%s = %v (%v), kutilgan %s", expr, got, ok, want)
		}
	}
	for _, expr := range []string{"a / z", "a + q"} {
		n, _, _ := parseCalcExpr(expr)
		if _, ok := n.eval(v); ok {
			t.Errorf("%s: bo'sh natija kutilgandi", expr)
		}
	}
	for _, bad := range []string{"", "a +", "(a", "a ^ b", "a b"} {
		if _, _, err := parseCalcExpr(bad); err == nil {
			t.Errorf("%q: xato kutilgandi", bad)
		}
	}
	_, deps, _ := parseCalcExpr("a + b * a")
	if strings.Join(deps, ",") != "a,b" {
		t.Errorf("deps = %v", deps)
	}
}

func TestLoad_ReportCalculated_Validation(t *testing.T) {
	reg := "kind: register\nname: R\ntype: turnover\ndimensions:\n  - {name: k, type: string, length: 10}\nresources:\n  - {name: a, type: decimal, precision: 10, scale: 2}\n  - {name: b, type: decimal, precision: 10, scale: 2}\n"
	load := func(rep string) error {
		_, err := loadHS(t, map[string]string{"registers/r.yaml": reg, "reports/x.yaml": rep})
		return err
	}
	ok := "kind: report\nname: X\nsource: Register.R\ngroup_by: [k]\ntotals: [a, b]\ncalculated:\n  - {name: d, expr: a - b}\n  - {name: p, expr: d / a * 100, scale: 1}\n"
	if err := load(ok); err != nil {
		t.Fatalf("to'g'ri: %v", err)
	}
	for name, tc := range map[string]struct{ yaml, want string }{
		"totals'da yo'q":  {"kind: report\nname: X\nsource: Register.R\ngroup_by: [k]\ntotals: [a]\ncalculated:\n  - {name: d, expr: a - b}\n", "totals'da"},
		"nom to'qnashuvi": {"kind: report\nname: X\nsource: Register.R\ngroup_by: [k]\ntotals: [a]\ncalculated:\n  - {name: a, expr: a * 2}\n", "bir xil"},
		"ifoda xatosi":    {"kind: report\nname: X\nsource: Register.R\ngroup_by: [k]\ntotals: [a]\ncalculated:\n  - {name: d, expr: a +}\n", "ifoda"},
		"son emas":        {"kind: report\nname: X\nsource: Register.R\ncalculated:\n  - {name: d, expr: k * 2}\n", "son maydoni emas"},
	} {
		if err := load(tc.yaml); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v (kutilgan %q)", name, err, tc.want)
		}
	}
}
