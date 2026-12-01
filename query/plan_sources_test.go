package query

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// storage.PlanSources (B33): reja tegadigan barcha manbalar - yashirin JOIN, virtual jadval, ichki so'rovlar bilan.
func TestPlanSources(t *testing.T) {
	reg, err := metadata.LoadDir(filepath.Join("..", "cmd", "irmoqdemo", "schema"))
	if err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]string{
		`SELECT i.title FROM Catalog.Items AS i`:                                                                                       "catalog:Items",
		`SELECT r.item.title FROM Document.Sale.rows AS r`:                                                                             "catalog:Items document:Sale",
		`SELECT r.doc_id.customer.title FROM Document.Sale.rows AS r`:                                                                  "catalog:Counterparties document:Sale",
		`SELECT b.quantity_balance FROM Register.Stock.Balance(NULL) AS b`:                                                             "register:Stock",
		`SELECT i.title FROM Catalog.Items AS i WHERE i.id IN (SELECT m.item FROM Register.Stock AS m)`:                                "catalog:Items register:Stock",
		`SELECT i.title FROM Catalog.Items AS i WHERE EXISTS (SELECT 1 FROM Ledger.Journal AS l)`:                                      "catalog:Items ledger:Journal",
		`SELECT x.t FROM (SELECT u.title AS t FROM Catalog.Units AS u) AS x UNION ALL SELECT c.title FROM Catalog.Counterparties AS c`: "catalog:Counterparties catalog:Units",
		`SELECT (SELECT COUNT(*) FROM Document.Receipt AS d) AS n FROM Catalog.Units AS u`:                                             "catalog:Units document:Receipt",
	} {
		plan, err := Prepare(q, reg)
		if err != nil {
			t.Errorf("%s: %v", q, err)
			continue
		}
		var got []string
		for _, s := range storage.PlanSources(plan) {
			got = append(got, s.Kind+":"+s.Name)
		}
		sort.Strings(got)
		if strings.Join(got, " ") != want {
			t.Errorf("%s\n  manbalar: %v, kutilgan: %s", q, got, want)
		}
	}
}
