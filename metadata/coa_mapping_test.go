package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// ---------------------------------------------------------------------------
// Happy path — testdata/coa_mapping
// ---------------------------------------------------------------------------

func TestLoadDir_ChartOfAccountsMapping(t *testing.T) {
	reg, err := LoadDir("testdata/coa_mapping")
	if err != nil {
		t.Fatalf("yuklashda kutilmagan xato:\n%v", err)
	}

	m, ok := reg.ChartOfAccountsMapping("NationalToIFRS")
	if !ok {
		t.Fatal("ChartOfAccountsMapping.NationalToIFRS topilmadi")
	}

	national := reg.ChartsOfAccounts["National"]
	ifrs := reg.ChartsOfAccounts["IFRS"]
	if m.SourceChart() != national {
		t.Error("SourceChart() ChartOfAccounts.National'ga bog'lanishi kerak")
	}
	if m.TargetChart() != ifrs {
		t.Error("TargetChart() ChartOfAccounts.IFRS'ga bog'lanishi kerak")
	}

	if len(m.Entries) != 2 {
		t.Fatalf("Entries soni = %d, kutilgani 2", len(m.Entries))
	}

	// entries[0]: acc_10_01 + acc_10_02 -> inventory (N:1, skriptsiz)
	inv := m.Entries[0]
	if len(inv.Sources()) != 2 {
		t.Fatalf("entries[0].Sources() uzunligi = %d, kutilgani 2", len(inv.Sources()))
	}
	invTarget, ok := inv.Target()
	if !ok || invTarget != ifrs.Accounts["inventory"] {
		t.Error("entries[0].Target() Account.inventory'ga bog'lanishi kerak")
	}
	if inv.TengoScript != "" {
		t.Error("entries[0].TengoScript bo'sh bo'lishi kerak (script ko'rsatilmagan)")
	}

	// entries[1]: acc_60 -> payables (script_inline bilan)
	pay := m.Entries[1]
	if len(pay.Sources()) != 1 || pay.Sources()[0] != national.Accounts["acc_60"] {
		t.Errorf("entries[1].Sources() = %v, kutilgani [acc_60]", pay.Sources())
	}
	if !strings.Contains(pay.TengoScript, "target_account") {
		t.Errorf("entries[1].TengoScript script_inline'dan yuklanishi kerak, olingani: %q", pay.TengoScript)
	}

	// TargetFor — O(1) qidiruv, to'liq qamrov tufayli har leaf hisob uchun topilishi kerak.
	for _, sname := range []string{"acc_10_01", "acc_10_02", "acc_60"} {
		if _, ok := m.TargetFor(sname); !ok {
			t.Errorf("TargetFor(%q) topilmadi", sname)
		}
	}
	entry, ok := m.TargetFor("acc_10_01")
	if !ok {
		t.Fatal("TargetFor(acc_10_01) topilmadi")
	}
	if tgt, _ := entry.Target(); tgt != ifrs.Accounts["inventory"] {
		t.Error("TargetFor(acc_10_01).Target() inventory'ga bog'lanishi kerak")
	}
	if _, ok := m.TargetFor("acc_10"); ok {
		t.Error("TargetFor(acc_10) — guruh hisob, topilmasligi kerak")
	}
}

// ---------------------------------------------------------------------------
// Fail-fast validatsiya
// ---------------------------------------------------------------------------

func TestValidation_ChartOfAccountsMapping(t *testing.T) {
	// Ko'p testda ishlatiladigan minimal chartlar: S (guruh grp + leaf1/leaf2),
	// T (leaf tgt1 + guruh grp2).
	charts := map[string]string{
		"charts/s.yaml": "kind: chart_of_accounts\nname: S\naccounts:\n" +
			"  - name: grp\n    code: \"1\"\n    title: Grp\n    is_group: true\n" +
			"  - name: leaf1\n    code: \"1.1\"\n    title: Leaf1\n    parent: grp\n" +
			"  - name: leaf2\n    code: \"1.2\"\n    title: Leaf2\n    parent: grp\n",
		"charts/t.yaml": "kind: chart_of_accounts\nname: T\naccounts:\n" +
			"  - name: tgt1\n    code: \"2\"\n    title: Tgt1\n" +
			"  - name: grp2\n    code: \"3\"\n    title: Grp2\n    is_group: true\n",
	}
	withCharts := func(mapping string) map[string]string {
		out := map[string]string{"chart_of_accounts_mappings/m.yaml": mapping}
		for k, v := range charts {
			out[k] = v
		}
		return out
	}

	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			name:  "source_chart bo'sh",
			files: map[string]string{"chart_of_accounts_mappings/m.yaml": "kind: chart_of_accounts_mapping\nname: M\ntarget_chart: T\nentries:\n  - source: [a]\n    target: b\n"},
			want:  "source_chart ko'rsatilmagan",
		},
		{
			name:  "target_chart bo'sh",
			files: map[string]string{"chart_of_accounts_mappings/m.yaml": "kind: chart_of_accounts_mapping\nname: M\nsource_chart: S\nentries:\n  - source: [a]\n    target: b\n"},
			want:  "target_chart ko'rsatilmagan",
		},
		{
			name:  "source_chart va target_chart bir xil",
			files: map[string]string{"chart_of_accounts_mappings/m.yaml": "kind: chart_of_accounts_mapping\nname: M\nsource_chart: X\ntarget_chart: X\nentries:\n  - source: [a]\n    target: b\n"},
			want:  "bir xil",
		},
		{
			name:  "entries bo'sh",
			files: map[string]string{"chart_of_accounts_mappings/m.yaml": "kind: chart_of_accounts_mapping\nname: M\nsource_chart: S\ntarget_chart: T\n"},
			want:  "kamida bitta mapping yozuvi",
		},
		{
			name:  "entries[].source bo'sh",
			files: map[string]string{"chart_of_accounts_mappings/m.yaml": "kind: chart_of_accounts_mapping\nname: M\nsource_chart: S\ntarget_chart: T\nentries:\n  - target: b\n"},
			want:  "entries[0].source bo'sh",
		},
		{
			name:  "entries[].target bo'sh",
			files: map[string]string{"chart_of_accounts_mappings/m.yaml": "kind: chart_of_accounts_mapping\nname: M\nsource_chart: S\ntarget_chart: T\nentries:\n  - source: [a]\n"},
			want:  "entries[0].target ko'rsatilmagan",
		},
		{
			name:  "entries[] uchun script va script_inline birga",
			files: map[string]string{"chart_of_accounts_mappings/m.yaml": "kind: chart_of_accounts_mapping\nname: M\nsource_chart: S\ntarget_chart: T\nentries:\n  - source: [a]\n    target: b\n    script: scripts/x.tengo\n    script_inline: \"x := 1\"\n"},
			want:  "script va script_inline birga berilmaydi",
		},
		{
			name:  "entries[] ichida source takrorlangan",
			files: map[string]string{"chart_of_accounts_mappings/m.yaml": "kind: chart_of_accounts_mapping\nname: M\nsource_chart: S\ntarget_chart: T\nentries:\n  - source: [a, a]\n    target: b\n"},
			want:  "ichida \"a\" takrorlangan",
		},
		{
			name: "manba hisob ikki entries'da",
			files: map[string]string{"chart_of_accounts_mappings/m.yaml": "kind: chart_of_accounts_mapping\nname: M\nsource_chart: S\ntarget_chart: T\nentries:\n" +
				"  - source: [a]\n    target: b\n" +
				"  - source: [a]\n    target: c\n"},
			want: "ikkalasida ham bor",
		},
		{
			name: "source_chart topilmadi",
			files: withCharts("kind: chart_of_accounts_mapping\nname: M\nsource_chart: Yoq\ntarget_chart: T\nentries:\n" +
				"  - source: [leaf1]\n    target: tgt1\n"),
			want: `ChartOfAccounts.Yoq topilmadi`,
		},
		{
			name: "target_chart topilmadi",
			files: withCharts("kind: chart_of_accounts_mapping\nname: M\nsource_chart: S\ntarget_chart: Yoq\nentries:\n" +
				"  - source: [leaf1]\n    target: tgt1\n"),
			want: `ChartOfAccounts.Yoq topilmadi`,
		},
		{
			name: "entries[].source hisob topilmadi",
			files: withCharts("kind: chart_of_accounts_mapping\nname: M\nsource_chart: S\ntarget_chart: T\nentries:\n" +
				"  - source: [yoq_hisob]\n    target: tgt1\n"),
			want: `ChartOfAccounts.S'da hisob "yoq_hisob" topilmadi`,
		},
		{
			name: "entries[].target hisob topilmadi",
			files: withCharts("kind: chart_of_accounts_mapping\nname: M\nsource_chart: S\ntarget_chart: T\nentries:\n" +
				"  - source: [leaf1]\n    target: yoq_hisob\n"),
			want: `ChartOfAccounts.T'da hisob "yoq_hisob" topilmadi`,
		},
		{
			name: "manba guruh hisob",
			files: withCharts("kind: chart_of_accounts_mapping\nname: M\nsource_chart: S\ntarget_chart: T\nentries:\n" +
				"  - source: [grp]\n    target: tgt1\n"),
			want: "guruh hisob, unga provodka yozilmaydi, tarjima qilib bo'lmaydi",
		},
		{
			name: "nishon guruh hisob",
			files: withCharts("kind: chart_of_accounts_mapping\nname: M\nsource_chart: S\ntarget_chart: T\nentries:\n" +
				"  - source: [leaf1, leaf2]\n    target: grp2\n"),
			want: "guruh hisob, unga provodka yozilmaydi, nishon bo'la olmaydi",
		},
		{
			name: "to'liq qamrov buzilgan",
			files: withCharts("kind: chart_of_accounts_mapping\nname: M\nsource_chart: S\ntarget_chart: T\nentries:\n" +
				"  - source: [leaf1]\n    target: tgt1\n"),
			want: `leaf hisob "leaf2" hech qanday mapping yozuvida yo'q`,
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
