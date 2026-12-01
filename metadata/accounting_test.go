package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// ---------------------------------------------------------------------------
// Happy path — testdata/accounting
// ---------------------------------------------------------------------------

func TestLoadDir_AccountingEngine(t *testing.T) {
	reg, err := LoadDir("testdata/accounting")
	if err != nil {
		t.Fatalf("yuklashda kutilmagan xato:\n%v", err)
	}

	chart, ok := reg.ChartOfAccounts("Main")
	if !ok {
		t.Fatal("ChartOfAccounts.Main topilmadi")
	}

	grp, ok := chart.Account("acc_10")
	if !ok {
		t.Fatal("hisob acc_10 topilmadi")
	}
	if !grp.IsGroup || grp.IsLeaf() {
		t.Error("acc_10 — guruh hisob bo'lishi kerak")
	}

	leaf, ok := chart.Account("acc_10_01")
	if !ok {
		t.Fatal("hisob acc_10_01 topilmadi")
	}
	if leaf.IsGroup || !leaf.IsLeaf() {
		t.Error("acc_10_01 — leaf hisob bo'lishi kerak")
	}
	parent, ok := leaf.Parent()
	if !ok || parent != grp {
		t.Error("acc_10_01.Parent() aynan acc_10'ga bog'lanishi kerak")
	}
	found := false
	for _, c := range grp.Children() {
		if c == leaf {
			found = true
		}
	}
	if !found {
		t.Error("acc_10.Children() ichida acc_10_01 yo'q")
	}
	if !leaf.IsActive {
		t.Error("is_active ko'rsatilmagan bo'lsa default true bo'lishi kerak")
	}

	acc60, ok := chart.Account("acc_60")
	if !ok {
		t.Fatal("hisob acc_60 topilmadi")
	}
	reqs := acc60.RequiredSubcontoDefs()
	if len(reqs) != 1 || reqs[0].Name != "Counterparties" {
		t.Fatalf("60.RequiredSubcontoDefs() = %v, kutilgani [Counterparties]", reqs)
	}

	if a, ok := chart.AccountByCode("10.01"); !ok || a != leaf {
		t.Error("AccountByCode(\"10.01\") ishlamadi")
	}

	ordered := chart.OrderedAccounts()
	if len(ordered) != 3 {
		t.Fatalf("OrderedAccounts() uzunligi = %d, kutilgani 3", len(ordered))
	}
	for i := 1; i < len(ordered); i++ {
		if ordered[i-1].Code > ordered[i].Code {
			t.Errorf("OrderedAccounts() kod bo'yicha saralanmagan: %q > %q", ordered[i-1].Code, ordered[i].Code)
		}
	}

	st, ok := reg.SubcontoType("Counterparties")
	if !ok {
		t.Fatal("SubcontoType.Counterparties topilmadi")
	}
	cpCat := reg.Catalogs["Counterparties"]
	contractsCat := reg.Catalogs["Contracts"]
	itemsCat := reg.Catalogs["Items"]
	if !st.Accepts(cpCat) {
		t.Error("Counterparties turi Catalog.Counterparties'ni qabul qilishi kerak")
	}
	if !st.Accepts(contractsCat) {
		t.Error("Counterparties turi (polimorf) Catalog.Contracts'ni ham qabul qilishi kerak")
	}
	if st.Accepts(itemsCat) {
		t.Error("Counterparties turi Catalog.Items'ni qabul qilmasligi kerak")
	}
	if len(st.AllowedTargets()) != 2 {
		t.Errorf("AllowedTargets() uzunligi = %d, kutilgani 2", len(st.AllowedTargets()))
	}

	jr, ok := reg.AccountingRegister("JournalEntry")
	if !ok {
		t.Fatal("AccountingRegister.JournalEntry topilmadi")
	}
	if jr.Chart() != chart {
		t.Error("JournalEntry.Chart() Main'ga bog'lanishi kerak")
	}
	if _, ok := jr.Res("amount"); !ok {
		t.Error("JournalEntry.Res(amount) topilmadi")
	}
	if _, ok := jr.Attr("quantity"); !ok {
		t.Error("JournalEntry.Attr(quantity) topilmadi")
	}
}

// ---------------------------------------------------------------------------
// AccountID — deterministik UUID (2026-09-05, Bosqich B)
// ---------------------------------------------------------------------------

func TestAccountID_Deterministic(t *testing.T) {
	reg, err := LoadDir("testdata/accounting")
	if err != nil {
		t.Fatalf("yuklashda kutilmagan xato: %v", err)
	}
	chart, _ := reg.ChartOfAccounts("Main")

	id1 := chart.AccountID("acc_10_01")
	id2 := chart.AccountID("acc_10_01")
	if id1 != id2 {
		t.Fatalf("AccountID bir xil nom uchun har xil natija berdi: %s != %s", id1, id2)
	}
	if id1 == chart.AccountID("acc_60") {
		t.Error("turli hisob nomlari bir xil UUID bermasligi kerak")
	}

	// Xuddi shu hisob nomi, lekin BOSHQA ChartOfAccounts'da — boshqa UUID
	// bo'lishi kerak (namespace hisoblanishida ChartOfAccountsDef.Name
	// ham qatnashadi, faqat AccountDef.Name emas).
	other := &ChartOfAccountsDef{Name: "Other"}
	if chart.AccountID("acc_10_01") == other.AccountID("acc_10_01") {
		t.Error("bir xil hisob nomi boshqa chart'da boshqa UUID berishi kerak edi")
	}
}

// ---------------------------------------------------------------------------
// Fail-fast validatsiya
// ---------------------------------------------------------------------------

func TestValidation_Accounting(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			name:  "subconto_type: allowed_refs bo'sh",
			files: map[string]string{"subconto_types/s.yaml": "kind: subconto_type\nname: S\n"},
			want:  "kamida bitta ref",
		},
		{
			name:  "subconto_type: takrorlangan ref",
			files: map[string]string{"subconto_types/s.yaml": "kind: subconto_type\nname: S\nallowed_refs: [Catalog.X, Catalog.X]\n"},
			want:  "takrorlangan",
		},
		{
			name:  "subconto_type: ref topilmadi",
			files: map[string]string{"subconto_types/s.yaml": "kind: subconto_type\nname: S\nallowed_refs: [Catalog.Yoq]\n"},
			want:  "Catalog.Yoq topilmadi",
		},
		{
			name:  "chart: accounts bo'sh",
			files: map[string]string{"charts/c.yaml": "kind: chart_of_accounts\nname: C\n"},
			want:  "kamida bitta hisob",
		},
		{
			name: "chart: kod bo'sh",
			files: map[string]string{"charts/c.yaml": "kind: chart_of_accounts\nname: C\naccounts:\n" +
				"  - name: a\n    title: A\n"},
			want: "kodi bo'sh",
		},
		{
			name: "chart: kod takrorlangan",
			files: map[string]string{"charts/c.yaml": "kind: chart_of_accounts\nname: C\naccounts:\n" +
				"  - name: a\n    code: \"1\"\n    title: A\n" +
				"  - name: b\n    code: \"1\"\n    title: B\n"},
			want: "kod \"1\" takrorlangan",
		},
		{
			name: "chart: title bo'sh",
			files: map[string]string{"charts/c.yaml": "kind: chart_of_accounts\nname: C\naccounts:\n" +
				"  - name: a\n    code: \"1\"\n"},
			want: "title'i bo'sh",
		},
		{
			name: "chart: guruh + required_subconto",
			files: map[string]string{
				"subconto_types/s.yaml": "kind: subconto_type\nname: S\nallowed_refs: [Catalog.X]\n",
				"catalogs/x.yaml":       "kind: catalog\nname: X\nattributes:\n  - name: t\n    type: string\n    length: 10\n",
				"charts/c.yaml": "kind: chart_of_accounts\nname: C\naccounts:\n" +
					"  - name: a\n    code: \"1\"\n    title: A\n    is_group: true\n    required_subconto: [S]\n",
			},
			want: "guruh hisob",
		},
		{
			name: "chart: required_subconto takrorlangan",
			files: map[string]string{"charts/c.yaml": "kind: chart_of_accounts\nname: C\naccounts:\n" +
				"  - name: a\n    code: \"1\"\n    title: A\n    required_subconto: [S, S]\n"},
			want: "takrorlangan",
		},
		{
			name: "chart: required_subconto noma'lum tur",
			files: map[string]string{"charts/c.yaml": "kind: chart_of_accounts\nname: C\naccounts:\n" +
				"  - name: a\n    code: \"1\"\n    title: A\n    required_subconto: [Yoq]\n"},
			want: "SubcontoType.Yoq topilmadi",
		},
		{
			name: "chart: ota hisob topilmadi",
			files: map[string]string{"charts/c.yaml": "kind: chart_of_accounts\nname: C\naccounts:\n" +
				"  - name: a\n    code: \"1\"\n    title: A\n    parent: Yoq\n"},
			want: "ota hisob \"Yoq\" topilmadi",
		},
		{
			name: "chart: o'z-o'ziga ota",
			files: map[string]string{"charts/c.yaml": "kind: chart_of_accounts\nname: C\naccounts:\n" +
				"  - name: a\n    code: \"1\"\n    title: A\n    is_group: true\n    parent: a\n"},
			want: "o'zini o'ziga ota",
		},
		{
			name: "chart: ota guruh emas",
			files: map[string]string{"charts/c.yaml": "kind: chart_of_accounts\nname: C\naccounts:\n" +
				"  - name: a\n    code: \"1\"\n    title: A\n" +
				"  - name: b\n    code: \"2\"\n    title: B\n    parent: a\n"},
			want: "guruh emas",
		},
		{
			name: "chart: ierarxiyada sikl",
			files: map[string]string{"charts/c.yaml": "kind: chart_of_accounts\nname: C\naccounts:\n" +
				"  - name: a\n    code: \"1\"\n    title: A\n    is_group: true\n    parent: b\n" +
				"  - name: b\n    code: \"2\"\n    title: B\n    is_group: true\n    parent: a\n"},
			want: "sikl bor",
		},
		{
			name:  "accounting_register: chart ko'rsatilmagan",
			files: map[string]string{"accounting_registers/r.yaml": "kind: accounting_register\nname: R\nresources:\n  - name: amount\n    type: decimal\n    precision: 18\n    scale: 2\n"},
			want:  "chart ko'rsatilmagan",
		},
		{
			name:  "accounting_register: chart topilmadi",
			files: map[string]string{"accounting_registers/r.yaml": "kind: accounting_register\nname: R\nchart: Yoq\nresources:\n  - name: amount\n    type: decimal\n    precision: 18\n    scale: 2\n"},
			want:  "ChartOfAccounts.Yoq topilmadi",
		},
		{
			name:  "accounting_register: resurssiz",
			files: map[string]string{"accounting_registers/r.yaml": "kind: accounting_register\nname: R\nchart: Main\n"},
			want:  "kamida bitta resurs",
		},
		{
			name:  "accounting_register: resurs son emas",
			files: map[string]string{"accounting_registers/r.yaml": "kind: accounting_register\nname: R\nchart: Main\nresources:\n  - name: amount\n    type: string\n    length: 5\n"},
			want:  "resurs faqat son",
		},
		{
			name:  "accounting_register: implicit ustun bilan to'qnashuv",
			files: map[string]string{"accounting_registers/r.yaml": "kind: accounting_register\nname: R\nchart: Main\nresources:\n  - name: debit_account\n    type: decimal\n    precision: 18\n    scale: 2\n"},
			want:  "implicit ustuni",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fsys := fstest.MapFS{}
			for p, c := range tc.files {
				fsys[p] = &fstest.MapFile{Data: []byte(c)}
			}
			reg, err := LoadFS(fsys, ".")
			if err == nil {
				t.Fatalf("xato kutilgandi (%q), lekin sxema muvaffaqiyatli yuklandi", tc.want)
			}
			if reg != nil {
				t.Error("xato holatida registry nil bo'lishi kerak")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("xato xabarida %q yo'q.\nOlingan:\n%v", tc.want, err)
			}
		})
	}
}
