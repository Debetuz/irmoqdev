package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// 0.43: choice_filter in_hierarchy - hisoblar rejasiga havola uchun.
const hierChart = `kind: chart_of_accounts
name: Mgmt
accounts:
  - {name: acc_9400, code: "9400", title: "Xarajatlar", is_group: true}
  - {name: acc_9420, code: "9420", title: "Ma'muriy", parent: acc_9400}
  - {name: acc_5000, code: "5000", title: "Pul", is_group: true}
  - {name: acc_5010, code: "5010", title: "Kassa", parent: acc_5000}
`

func hierSchema(t *testing.T, field string) (*SchemaRegistry, error) {
	t.Helper()
	cat := "kind: catalog\nname: ExpenseItems\nattributes:\n  - name: title\n    type: string\n    length: 50\n" + field
	return LoadFS(fstest.MapFS{
		"charts/mgmt.yaml":            &fstest.MapFile{Data: []byte(hierChart)},
		"catalogs/expense_items.yaml": &fstest.MapFile{Data: []byte(cat)},
	}, ".")
}

func TestChoiceFilter_InHierarchy(t *testing.T) {
	reg, err := hierSchema(t, "  - name: account\n    type: ref\n    ref: ChartOfAccounts.Mgmt\n    optional: true\n    choice_filter:\n      - in_hierarchy: [acc_9400, \"5000\"]\n")
	if err != nil {
		t.Fatalf("yuklanmadi: %v", err)
	}
	f := reg.Catalogs["ExpenseItems"].Attributes[1]
	if len(f.ChoiceFilter) != 1 || strings.Join(f.ChoiceFilter[0].InHierarchy, ",") != "acc_9400,acc_5000" {
		t.Fatalf("in_hierarchy (kod nomga keltirilgan) kutilgandi: %+v", f.ChoiceFilter)
	}
	// Bitta qator ham.
	reg, err = hierSchema(t, "  - name: account\n    type: ref\n    ref: ChartOfAccounts.Mgmt\n    optional: true\n    choice_filter:\n      - in_hierarchy: acc_9400\n")
	if err != nil || reg.Catalogs["ExpenseItems"].Attributes[1].ChoiceFilter[0].InHierarchy[0] != "acc_9400" {
		t.Fatalf("bitta qator: %v", err)
	}
}

// 0.67: except - guruh içidan çiqarib taşlanadigan hisob, kod ham nomga keltiriladi.
func TestChoiceFilter_Except(t *testing.T) {
	reg, err := hierSchema(t, "  - name: account\n    type: ref\n    ref: ChartOfAccounts.Mgmt\n    optional: true\n    choice_filter:\n      - {in_hierarchy: [acc_9400, acc_5000], except: [\"9420\"]}\n")
	if err != nil {
		t.Fatalf("yuklanmadi: %v", err)
	}
	if c := reg.Catalogs["ExpenseItems"].Attributes[1].ChoiceFilter[0]; len(c.InHierarchy) != 2 || strings.Join(c.Except, ",") != "acc_9420" {
		t.Fatalf("except kutilgandi: %+v", c)
	}
}

func TestChoiceFilter_InHierarchyErrors(t *testing.T) {
	cases := map[string]struct{ field, want string }{
		"noma'lum hisob": {"  - name: account\n    type: ref\n    ref: ChartOfAccounts.Mgmt\n    choice_filter:\n      - in_hierarchy: acc_1\n", "hisobi yo'q"},
		"hisobda field":  {"  - name: account\n    type: ref\n    ref: ChartOfAccounts.Mgmt\n    choice_filter:\n      - {field: title, value: x}\n", "faqat in_hierarchy"},
		"aralash":        {"  - name: account\n    type: ref\n    ref: ChartOfAccounts.Mgmt\n    choice_filter:\n      - {in_hierarchy: acc_9400, field: title, value: x}\n", "birga berilmaydi"},
		"catalog'da":     {"  - name: parent_item\n    type: ref\n    ref: Catalog.ExpenseItems\n    choice_filter:\n      - in_hierarchy: acc_9400\n", "faqat hisoblar rejasiga"},
	}
	cases["except yolğiz"] = struct{ field, want string }{"  - name: account\n    type: ref\n    ref: ChartOfAccounts.Mgmt\n    choice_filter:\n      - {except: acc_9400}\n", "faqat in_hierarchy bilan"}
	cases["except nomaʼlum"] = struct{ field, want string }{"  - name: account\n    type: ref\n    ref: ChartOfAccounts.Mgmt\n    choice_filter:\n      - {in_hierarchy: acc_9400, except: acc_1}\n", "hisobi yo'q"}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := hierSchema(t, c.field)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%q kutilgandi: %v", c.want, err)
			}
		})
	}
}
