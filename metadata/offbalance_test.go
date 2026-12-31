package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Balansdan taşqari hisob (2026-12-31): belgi guruhdan ostidagi hammasiga ötadi va butun şoxda bir xil.
func TestChart_OffBalance(t *testing.T) {
	load := func(accounts string) (*ChartOfAccountsDef, error) {
		reg, err := LoadFS(fstest.MapFS{"charts/main.yaml": {Data: []byte("kind: chart_of_accounts\nname: Main\naccounts:\n" + accounts)}}, ".")
		if err != nil {
			return nil, err
		}
		return reg.ChartsOfAccounts["Main"], nil
	}
	const plain = "  - {name: acc_50, code: \"5010\", title: Kassa}\n"
	c, err := load(plain)
	if err != nil || c.HasOffBalance() {
		t.Fatalf("oddiy reja: %v", err)
	}
	c, err = load(plain +
		// Bola otasidan OLDIN yozilgan va ikki pogʼona pastda.
		"  - {name: leaf, code: \"001.1.1\", title: Uskuna, parent: mid}\n" +
		"  - {name: mid, code: \"001.1\", title: Ijara, parent: off, is_group: true, off_balance: true}\n" +
		"  - {name: off, code: \"001\", title: Ijaradagi, is_group: true, off_balance: true}\n")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"acc_50": false, "off": true, "mid": true, "leaf": true} {
		if a, _ := c.Account(name); a.OffBalance != want {
			t.Errorf("%s: OffBalance = %v", name, a.OffBalance)
		}
	}
	if !c.HasOffBalance() {
		t.Error("HasOffBalance")
	}
	for name, accounts := range map[string]string{
		"balans hisobi balansdan taşqari guruhda": "  - {name: off, code: \"001\", title: A, is_group: true, off_balance: true}\n  - {name: leaf, code: \"001.1\", title: B, parent: off, off_balance: false}\n",
		"balansdan taşqari hisob balans guruhida": "  - {name: g, code: \"10\", title: A, is_group: true}\n  - {name: leaf, code: \"10.1\", title: B, parent: g, off_balance: true}\n",
	} {
		if _, err := load(accounts); err == nil || !strings.Contains(err.Error(), "off_balance") {
			t.Errorf("%s: xato kutilgan edi, %v", name, err)
		}
	}
}
