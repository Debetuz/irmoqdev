package businesslogic

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// O89: har qator neça marta işlagani va vaqti - funksiya içidagi qatorlar alohida, natija oddiy ijro bilan bir xil.
func TestProfile(t *testing.T) {
	reg := testRegistry(t)
	const src = `double := func(x) {
    y := x * 2
    return y
}
total := decimal("0")
for i, row in rows {
    total = total + double(decimal(row.qty))
    movements.Stock.add({movement_kind: "receipt", item: row.item_id, quantity: decimal(row.qty), direction: "in"})
}
if total.is_zero() { reject("bo'sh") }
`
	plain, err := Run(reg, src, debugCtx(nil))
	if err != nil {
		t.Fatal(err)
	}
	p := NewProfile()
	clock := time.Duration(0)
	p.now = func() time.Duration { clock += time.Millisecond; return clock }
	res, err := Run(reg, src, debugCtx(p))
	if err != nil {
		t.Fatal(err)
	}
	p.End()
	if len(res.Movements) != len(plain.Movements) {
		t.Fatalf("natija farq qildi: %v", res.Movements)
	}
	rep := p.Report()
	var got []string
	total := int64(0)
	for _, l := range rep.Lines {
		got = append(got, fmt.Sprintf("%d:%d", l.Line, l.Count))
		total += l.Micro
		if l.Micro <= 0 || l.File != "" {
			t.Errorf("qator %d: %+v", l.Line, l)
		}
	}
	if total != rep.Total {
		t.Errorf("jami: %d, qatorlar yiğindisi %d", rep.Total, total)
	}
	want := map[string]int{"1": 1, "2": 2, "3": 2, "5": 1, "6": 1, "7": 2, "8": 2, "10": 1}
	if len(got) != len(want) {
		t.Fatalf("qatorlar: %s", got)
	}
	for _, g := range got {
		line, count, _ := strings.Cut(g, ":")
		if fmt.Sprint(want[line]) != count {
			t.Errorf("qator %s: %s marta, kutilgan %d", line, count, want[line])
		}
	}
	for _, l := range rep.Lines {
		switch l.Line {
		case 8:
			if !strings.HasPrefix(l.Text, "movements.Stock.add({") || !strings.HasSuffix(l.Text, "})") {
				t.Errorf("8-qator matni: %q", l.Text)
			}
		case 1, 6:
			if strings.Contains(l.Text, "total") {
				t.Errorf("blokli qator faqat birinçi qator matnini beradi: %q", l.Text)
			}
		}
	}
}

// profileRun - skriptni ölçov bilan bajaradi: "fayl:qator" -> marta.
func profileRun(t *testing.T, reg *metadata.SchemaRegistry, src string) map[string]int {
	t.Helper()
	p := NewProfile()
	if _, err := Run(reg, src, debugCtx(p)); err != nil {
		t.Fatal(err)
	}
	p.End()
	out := map[string]int{}
	for _, l := range p.Report().Lines {
		out[fmt.Sprintf("%s:%d", l.File, l.Line)] = l.Count
	}
	return out
}

// Qator işlagan har safar sanaladi: undagi birinçi bayonot bajarilmagan bölsa ham.
func TestProfile_SharedLine(t *testing.T) {
	got := profileRun(t, testRegistry(t), `for i in [1, 2, 3] {
    if i == 1 {
        a := 1 } else { a := 2; a += 1
    }
}
for i in [1, 2] { a := i; a += 1 }
`)
	for line, want := range map[string]int{":1": 1, ":2": 3, ":3": 3, ":6": 1} {
		if got[line] != want {
			t.Errorf("qator %s: %d marta, kutilgan %d", line, got[line], want)
		}
	}
}

// Asboblaş matnni notögri kesib, jim taşlab ketmasin: BOM bilan boşlangan modul va xom satrdagi yakka CR.
func TestProfile_BOMAndCR(t *testing.T) {
	reg := testRegistry(t)
	reg.Modules = map[string]string{"m": "\ufeffexport func(x) {\n    return x + 2\n}\n"}
	src := "m := import(\"m\")\nf := func() { return `a\rb` }\nif m(1) != 3 || f() != \"ab\" { reject(\"buzildi\") }\n"
	got := profileRun(t, reg, src)
	if got[":2"] != 2 || got[":3"] != 1 || got[DebugModulePrefix+"m:2"] != 1 {
		t.Errorf("qatorlar: %v", got)
	}
}

// Haqiqiy soat qisqa oraliqni ham sezadi (Windows'da time.Now bunday aniq emas).
func TestProfileClock(t *testing.T) {
	step := time.Hour
	for range 100 {
		a := profileClock()
		b := profileClock()
		for b == a {
			b = profileClock()
		}
		step = min(step, b-a)
	}
	if step > 100*time.Microsecond {
		t.Errorf("soat qadami: %s", step)
	}
}
