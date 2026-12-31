package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Tarjima balans hisobini balansdan taşqari hisob bilan juftlasa, körik ham yoziş ham uni bir xil rad etadi.
func TestSQLite_OffBalanceMappingPreview(t *testing.T) {
	ledger := func(name, chart string) *fstest.MapFile {
		return rvFile("kind: accounting_register\nname: " + name + "\nchart: " + chart + "\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n")
	}
	reg, err := metadata.LoadFS(fstest.MapFS{
		"charts/main.yaml":                 rvFile("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: a, code: \"5010\", title: A}\n  - {name: b, code: \"8500\", title: B}\n"),
		"charts/target.yaml":               rvFile("kind: chart_of_accounts\nname: Target\naccounts:\n  - {name: x, code: \"100\", title: X}\n  - {name: y, code: \"001\", title: Y, off_balance: true}\n"),
		"accounting_registers/main.yaml":   ledger("Journal", "Main"),
		"accounting_registers/target.yaml": ledger("Other", "Target"),
		"mappings/m.yaml":                  rvFile("kind: chart_of_accounts_mapping\nname: M\nsource_chart: Main\ntarget_chart: Target\nentries:\n  - {source: [a], target: x}\n  - {source: [b], target: y}\n"),
		"documents/entry.yaml":             rvFile("kind: document\nname: Entry\nheader:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\npost_ledgers: [Journal]\nscript_inline: |\n  entries.Journal.add({debit: \"a\", credit: \"b\", amount: decimal(header.amount)})\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, fixedNow, nil)
	api := ts.URL + "/api/v1/"
	_, d := doJSON(t, http.MethodPost, api+"documents/Entry", map[string]any{"header": map[string]any{"amount": "5.00"}})
	if resp, b := doJSON(t, http.MethodPost, api+fmt.Sprintf("documents/Entry/%v/post", d["id"]), map[string]any{"period": "2026-07-05T09:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("ötkaziş: %d %v", resp.StatusCode, b)
	}
	rejected := func(what string, b map[string]any) {
		t.Helper()
		if list, _ := b["untranslated"].([]any); len(list) != 1 || !strings.Contains(fmt.Sprint(list), "100 va 001") {
			t.Errorf("%s: %v", what, b)
		}
	}
	for _, q := range []string{"", "&aggregate=true"} {
		_, b := doJSON(t, http.MethodGet, api+"chart-mappings/M/translate?ledger=Journal"+q, nil)
		rejected("körik"+q, b)
		for _, k := range []string{"entries", "aggregate"} {
			if l, _ := b[k].([]any); len(l) != 0 {
				t.Errorf("körik%s: rad etilgan juft %s da: %v", q, k, l)
			}
		}
	}
	_, b := doJSON(t, http.MethodPost, api+"chart-mappings/M/materialize", map[string]any{"ledger": "Journal", "into": "Other"})
	rejected("yoziş", b)
}
