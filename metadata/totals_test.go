package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Registr jamlanmalari (`totals: {enabled: true}`, 2026-09-19).

func totalsRegFS(regYAML string) fstest.MapFS {
	return fstest.MapFS{
		"catalogs/items.yaml":  &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n")},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte(regYAML)},
	}
}

const totalsRegBody = "dimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
	"resources:\n  - name: quantity\n    type: decimal\n    precision: 18\n    scale: 3\n" +
	"lock_order: [item]\n"

func TestLoad_RegisterTotals(t *testing.T) {
	cases := []struct {
		name   string
		yaml   string
		totals bool
	}{
		{"yoqilgan", "kind: register\nname: Stock\ntype: balance\n" + totalsRegBody + "totals:\n  enabled: true\n", true},
		{"o'chirilgan", "kind: register\nname: Stock\ntype: balance\n" + totalsRegBody + "totals:\n  enabled: false\n", false},
		{"e'lon qilinmagan (pay-as-you-go)", "kind: register\nname: Stock\ntype: balance\n" + totalsRegBody, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reg, err := LoadFS(totalsRegFS(c.yaml), ".")
			if err != nil {
				t.Fatalf("yuklashda xato: %v", err)
			}
			if got := reg.Registers["Stock"].Totals; got != c.totals {
				t.Fatalf("Totals = %v, kutilgani %v", got, c.totals)
			}
		})
	}
}

// totals faqat balance turidagi registr uchun: turnover'da qoldiq tushunchasi yo'q.
func TestLoad_RegisterTotals_TurnoverRejected(t *testing.T) {
	_, err := LoadFS(totalsRegFS("kind: register\nname: Stock\ntype: turnover\n"+totalsRegBody+"totals:\n  enabled: true\n"), ".")
	if err == nil || !strings.Contains(err.Error(), "totals faqat balance") {
		t.Fatalf("turnover registrda totals rad etilishi kerak edi, xato: %v", err)
	}
}

// Jamlanma sxema versiyasiga ta'sir qiladi: yoqilgach eski baza "boshqa sxema" deb rad etiladi.
func TestLoad_RegisterTotals_ChangesSchemaVersion(t *testing.T) {
	on, err := LoadFS(totalsRegFS("kind: register\nname: Stock\ntype: balance\n"+totalsRegBody+"totals:\n  enabled: true\n"), ".")
	if err != nil {
		t.Fatal(err)
	}
	off, err := LoadFS(totalsRegFS("kind: register\nname: Stock\ntype: balance\n"+totalsRegBody), ".")
	if err != nil {
		t.Fatal(err)
	}
	if on.Version == off.Version {
		t.Fatalf("totals yoqilganda sxema versiyasi o'zgarishi kerak edi: %s", on.Version)
	}
}

// Buxgalteriya registri jamlanmasi: `totals: {enabled: true}` (turidan qat'i nazar).
func ledgerTotalsFS(extra string) fstest.MapFS {
	return fstest.MapFS{
		"charts/c.yaml": &fstest.MapFile{Data: []byte("kind: chart_of_accounts\nname: C\naccounts:\n  - name: a\n    code: \"1\"\n    title: A\n")},
		"accounting_registers/j.yaml": &fstest.MapFile{Data: []byte("kind: accounting_register\nname: J\nchart: C\n" +
			"resources:\n  - name: amount\n    type: decimal\n    precision: 18\n    scale: 2\n" + extra)},
	}
}

func TestLoad_AccountingRegisterTotals(t *testing.T) {
	cases := []struct {
		name, extra string
		want        bool
	}{
		{"yoqilgan", "totals:\n  enabled: true\n", true},
		{"o'chirilgan", "totals:\n  enabled: false\n", false},
		{"e'lon qilinmagan (pay-as-you-go)", "", false},
	}
	var versions []string
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reg, err := LoadFS(ledgerTotalsFS(c.extra), ".")
			if err != nil {
				t.Fatalf("yuklashda xato: %v", err)
			}
			if got := reg.AccountingRegisters["J"].Totals; got != c.want {
				t.Fatalf("Totals = %v, kutilgani %v", got, c.want)
			}
			versions = append(versions, reg.Version)
		})
	}
	if len(versions) == 3 && versions[0] == versions[2] {
		t.Fatalf("totals yoqilganda sxema versiyasi o'zgarishi kerak edi: %s", versions[0])
	}
}
