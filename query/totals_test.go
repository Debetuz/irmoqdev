package query

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

// dumpNode — daraxtni tekshirish uchun matnga aylantiradi.
func dumpNode(n *TotalsNode, indent string) string {
	var b strings.Builder
	label := n.Level
	if n.Level != "" && n.Level != "OVERALL" {
		label += "=" + fmt.Sprint(n.Key)
		if n.Key == nil {
			label = n.Level + "=NULL"
		}
	}
	if n.Level != "" {
		fmt.Fprintf(&b, "%s%s %v\n", indent, label, n.Totals)
	}
	for _, c := range n.Children {
		b.WriteString(dumpNode(c, indent+"  "))
	}
	for _, r := range n.Rows {
		fmt.Fprintf(&b, "%s  - %v\n", indent, r)
	}
	return b.String()
}

func TestBuildTotals_Synthetic(t *testing.T) {
	dec := storage.ColType{Kind: storage.ValDecimal, Precision: 28, Scale: 2}
	plan := &storage.PlanQuery{
		Columns: []storage.PlanColumn{{Name: "g", Type: storage.ColType{Kind: storage.ValString}}, {Name: "h", Type: storage.ColType{Kind: storage.ValString}}, {Name: "v", Type: dec}, {Name: "n", Type: storage.ColType{Kind: storage.ValInt}}},
		Totals: &storage.PlanTotals{
			Aggs: []storage.PlanTotalsAgg{
				{Name: "sum", Func: "SUM", Column: 2, Type: dec},
				{Name: "avg", Func: "AVG", Column: 2, Type: storage.ColType{Kind: storage.ValDecimal, Precision: 38, Scale: 6}},
				{Name: "min", Func: "MIN", Column: 2, Type: dec},
				{Name: "max", Func: "MAX", Column: 2, Type: dec},
				{Name: "cnt", Func: "COUNT", Star: true, Type: storage.ColType{Kind: storage.ValInt}},
				{Name: "cntn", Func: "COUNT", Column: 2, Type: storage.ColType{Kind: storage.ValInt}},
				{Name: "sumn", Func: "SUM", Column: 3, Type: storage.ColType{Kind: storage.ValInt}},
			},
			By: []storage.PlanTotalsBy{{Overall: true}, {Column: 0, Name: "g"}, {Column: 1, Name: "h"}},
		},
	}
	res := &storage.QueryResult{Columns: plan.Columns, Rows: [][]any{
		{"a", "x", "0.10", int64(1)},
		{"a", "x", "0.20", int64(2)},
		{"a", "y", nil, int64(3)},
		{"b", "x", "10.50", int64(4)},
		{nil, "z", "-1.00", int64(5)},
	}}
	tr, err := BuildTotals(plan, res)
	if err != nil {
		t.Fatal(err)
	}
	got := dumpNode(tr.Root, "")
	want := strings.Join([]string{
		"OVERALL [9.80 2.450000 -1.00 10.50 5 4 15]",
		"  g=a [0.30 0.150000 0.10 0.20 3 2 6]",
		"    h=x [0.30 0.150000 0.10 0.20 2 2 3]",
		"      - [a x 0.10 1]",
		"      - [a x 0.20 2]",
		"    h=y [<nil> <nil> <nil> <nil> 1 0 3]",
		"      - [a y <nil> 3]",
		"  g=b [10.50 10.500000 10.50 10.50 1 1 4]",
		"    h=x [10.50 10.500000 10.50 10.50 1 1 4]",
		"      - [b x 10.50 4]",
		"  g=NULL [-1.00 -1.000000 -1.00 -1.00 1 1 5]",
		"    h=z [-1.00 -1.000000 -1.00 -1.00 1 1 5]",
		"      - [<nil> z -1.00 5]",
		"",
	}, "\n")
	if got != want {
		t.Errorf("daraxt:\n got:\n%s\n want:\n%s", got, want)
	}

	// 0.1 + 0.2 float'da 0.30000000000000004 bo'lardi — aniq decimal 0.30 beradi (yuqorida g=a jami).
	// OVERALL'siz: ildiz konteyner.
	plan.Totals.By = plan.Totals.By[1:]
	tr, err = BuildTotals(plan, res)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Root.Level != "" || len(tr.Root.Totals) != 0 || len(tr.Root.Children) != 3 {
		t.Errorf("OVERALL'siz ildiz: %+v", tr.Root)
	}
}

func TestTotals_ResolveErrors(t *testing.T) {
	reg := demoReg(t)
	base := `SELECT i.unit.title AS u, i.title AS t, SUM(i.price) AS s FROM Catalog.Items AS i GROUP BY i.unit.title, i.title `
	for tail, msg := range map[string]string{
		`TOTALS SUM(nomalum) BY OVERALL`:      "natija ustuni \"nomalum\" topilmadi",
		`TOTALS SUM(t) BY OVERALL`:            "SUM son ustuni uchun",
		`TOTALS SUM(s) BY nomalum`:            "topilmadi",
		`TOTALS COUNT(*) BY OVERALL`:          "AS bilan nom bering",
		`TOTALS SUM(s), SUM(s) BY OVERALL`:    "takrorlandi",
		`TOTALS SUM(s) BY u, u`:               "takrorlandi",
		`TOTALS SUM(s) BY OVERALL, OVERALL`:   "OVERALL takrorlandi",
		`TOTALS SUM(s + 1) BY OVERALL`:        "natija ustuni nomi bo'lishi kerak",
		`TOTALS SUM(DISTINCT s) BY OVERALL`:   "DISTINCT faqat COUNT",
		`TOTALS MAX(s), MIN(t) BY u, OVERALL`: "",
	} {
		_, err := Prepare(base+tail, reg)
		if msg == "" {
			if err != nil {
				t.Errorf("%s: %v", tail, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%s: xato %v, %q kutilgan", tail, err, msg)
		}
	}
}

// Haqiqiy bazada: TOTALS natijasi ikkala backend'da bir xil va aniq.
func TestExec_Totals(t *testing.T) {
	reg := demoReg(t)
	backends := setupBackends(t, reg)
	src := `SELECT e.supplier.title AS s, e.created_at AS at, e.amount AS a FROM Document.Expense AS e ORDER BY s, at
	        TOTALS SUM(a) AS total, MAX(a) AS mx, COUNT(*) AS n BY OVERALL, s`
	var first string
	for i, b := range backends {
		res, err := Run(context.Background(), b.eng, reg, src, nil, storage.QueryOptions{})
		if err != nil {
			t.Fatalf("[%s] %v", b.name, err)
		}
		got := dumpNode(res.Totals.Root, "")
		if len(res.Rows) != 5 || !strings.Contains(got, "OVERALL [1310.75 1000.50 5]") ||
			!strings.Contains(got, "s=Alfa MChJ [1210.75 1000.50 3]") || !strings.Contains(got, "s=Бета ООО [100.00 99.99 2]") {
			t.Errorf("[%s] daraxt:\n%s", b.name, got)
		}
		if i == 0 {
			first = got
		} else if got != first {
			t.Errorf("backend'lar daraxti farq qiladi:\n%s\n---\n%s", first, got)
		}
	}
}
