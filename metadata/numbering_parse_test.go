package metadata

import (
	"context"
	"testing"
	"time"
)

// Parse - FormatCtx ga teskari; boşqa bazaning raqami va boşqa körinişdagi matn öz qatoriga qöşilmaydi.
func TestNumbering_Parse(t *testing.T) {
	at := time.Date(2027, 3, 9, 0, 0, 0, 0, time.UTC)
	ctx := WithBasePrefix(context.Background(), "B1")
	for _, n := range []*NumberingDef{{Prefix: "K-", Length: 6}, {Prefix: "K-", Length: 6, Period: NumberingYear, BasePrefix: true}, {Length: 4, Period: NumberingMonth}} {
		num, err := n.FormatCtx(ctx, 42, at)
		if err != nil {
			t.Fatal(err)
		}
		key, seq, ok := n.Parse(ctx, num)
		start, err := n.PeriodStart(key)
		if !ok || seq != 42 || key != n.PeriodKey(at) || err != nil || n.Period != NumberingNone && n.PeriodKey(start) != key {
			t.Errorf("%s: %q %d %v, davr boşi %v %v", num, key, seq, ok, start, err)
		}
	}
	n := &NumberingDef{Prefix: "K-", Length: 6, Period: NumberingYear, BasePrefix: true}
	for _, bad := range []string{"", "K-", "K-HQ-2027-000042", "K-2027-000042", "K-B1-2027-42", "K-B1-2027-0000x2", "K-B1-20x7-000042", "K-B1-2027-000000", "K-B1-2027000042", "K-B1-2027-+00042"} {
		if key, seq, ok := n.Parse(ctx, bad); ok {
			t.Errorf("%q: %q %d", bad, key, seq)
		}
	}
}
