package api

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Manbali hisobotda davr oxiri - soniya: 23:59:59 dan keyingi kasr ham davrga kiradi, keyingi kunning 00:00:00 i kirmaydi. Dashbord
// ham, «Bugun» tugmasi ham şunday çegara yuboradi (O226).
func TestReport_RangeLastSecond(t *testing.T) {
	reg := func(t *testing.T) *metadata.SchemaRegistry {
		return repostReg(t, func(fs fstest.MapFS) {
			fs["reports/moves.yaml"] = rvFile("kind: report\nname: Moves\nsource: Register.Cash\ngroup_by: [box]\ntotals: [amount]\n")
			fs["reports/turns.yaml"] = rvFile("kind: report\nname: Turns\nsource: RegisterTurnover.Cash\nperiod: year\ngroup_by: [box]\ntotals: [amount_receipt]\n")
			fs["dashboards/home.yaml"] = rvFile("kind: dashboard\nname: Home\nparams:\n  - {name: period, type: period}\nwidgets:\n  - {report: Moves, view: kpi, value: amount}\n")
		})
	}
	eachStore(t, reg, func(t *testing.T, e *repostEnv, pg bool) {
		e.doc("CashIn", "1", "2026-01-31T10:00:00Z", true)
		e.doc("CashIn", "20", "2026-01-31T23:59:59.5Z", true)
		e.doc("CashIn", "300", "2026-02-01T00:00:00Z", true)
		for to, want := range map[string]string{
			"2026-01-31T23:59:59Z":    "21.00",
			"2026-01-31T23:59:58Z":    "1.00",
			"2026-01-31T23:59:59.25Z": "1.00", // kasr yozilgan bölsa - aynan şu payt
			"2026-02-01T00:00:00Z":    "321.00",
		} {
			r := e.ok("GET", "reports/Moves?"+url.Values{"period__from": {"2026-01-01T00:00:00Z"}, "period__to": {to}}.Encode(), nil)
			if got := fmt.Sprint(r["totals"].(map[string]any)["amount"]); got != want {
				t.Errorf("%s gaça: %s, kutilgan %s", to, got, want)
			}
			r = e.ok("GET", "reports/Turns?"+url.Values{"moment__from": {"2026-01-01T00:00:00Z"}, "moment__to": {to}}.Encode(), nil)
			if got := fmt.Sprint(r["totals"].(map[string]any)["amount_receipt"]); got != want {
				t.Errorf("aylanma, %s gaça: %s, kutilgan %s", to, got, want)
			}
		}
		if r := e.ok("GET", "dashboards/Home/widgets/0?start=2026-01-01T00:00:00Z&end=2026-02-01T00:00:00Z", nil); r["value"] != "21" {
			t.Errorf("dashbord: %v", r)
		}
	})
}

// Tayyor konfiguratsiyalarda davr oynadagi davr maydonlari bilan söraladi: boşqa nomli oxirgi kun soat 00:00 da uzilib qolardi.
func TestConfigs_ReportPeriodNames(t *testing.T) {
	files, err := filepath.Glob("../configs/*/reports/*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("hisobotlar topilmadi: %v", err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "&EndOfPeriod") || strings.Contains(string(b), "&BeginOfPeriod") {
			t.Errorf("%s: PeriodStart va PeriodEnd (`<`) işlatilsin", filepath.ToSlash(f))
		}
	}
}
