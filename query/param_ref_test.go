package query

import (
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Parametr havola ustuni bilan solishtirilsa nishon obyekti rejada saqlanadi (2026-12-15) va `query:` hisobotida
// parametr havola maydoniga aylanadi — UI uni ro'yxatdan tanlatadi (akt sverkada kontragent tanlash).
func TestParamRef(t *testing.T) {
	reg := demoReg(t)
	cases := []struct {
		name, src string
		want      map[string]string // parametr -> Ref ("" — havola emas)
	}{
		{"havola ustuni bilan", `SELECT s.number AS n FROM Document.Sale AS s WHERE s.customer = &C`, map[string]string{"C": "Catalog.Counterparties"}},
		{"parametr chapda", `SELECT s.number AS n FROM Document.Sale AS s WHERE &C = s.customer`, map[string]string{"C": "Catalog.Counterparties"}},
		{"IN ro'yxatida", `SELECT s.number AS n FROM Document.Sale AS s WHERE s.customer IN (&A, &B)`, map[string]string{"A": "Catalog.Counterparties", "B": "Catalog.Counterparties"}},
		{"virtual jadval sharti (subconto)", `SELECT l.amount_closing AS z FROM Ledger.Journal.BalanceAndTurnover(&From, &To, Counterparties, Counterparties = &C) AS l`,
			map[string]string{"C": "Catalog.Counterparties", "From": "", "To": ""}},
		{"hisob havolasi", `SELECT l.amount_balance AS b FROM Ledger.Journal.Balance(&D, account = &A) AS l`, map[string]string{"A": "ChartOfAccounts.Main", "D": ""}},
		{"turli obyektlarga havola — bo'sh", `SELECT s.number AS n FROM Document.Sale AS s INNER JOIN Catalog.Items AS i ON i.id = &X WHERE s.customer = &X`, map[string]string{"X": ""}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			plan, err := Prepare(c.src, reg)
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]string{}
			for _, p := range plan.Params {
				got[p.Name] = p.Ref
			}
			if len(got) != len(c.want) {
				t.Fatalf("parametrlar %v, kutilgan %v", got, c.want)
			}
			for n, w := range c.want {
				if got[n] != w {
					t.Errorf("&%s: Ref %q, kutilgan %q", n, got[n], w)
				}
			}
		})
	}

	sch, err := reportQuerySchema(`SELECT s.number AS n FROM Document.Sale AS s WHERE s.customer = &C AND s.posted = &P`, reg)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]metadata.FieldDef{}
	for _, f := range sch.Params {
		byName[f.Name] = f
	}
	if f := byName["C"]; f.Type != metadata.TypeRef || f.RefTarget != "Catalog.Counterparties" {
		t.Errorf("hisobot parametri C: %s %q, kutilgan ref Catalog.Counterparties", f.Type, f.RefTarget)
	}
	if f := byName["P"]; f.Type != metadata.TypeBool {
		t.Errorf("hisobot parametri P: %s, kutilgan bool", f.Type)
	}
}
