package businesslogic

import (
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

func safeRun(reg *metadata.SchemaRegistry, src string) (*ProcessorResult, error) {
	return RunProcessor(reg, ProcessorContext{Processor: &metadata.ProcessorDef{Name: "P", TengoScript: src}})
}

// C-F33: nolga böliş va töxtovsiz rekursiya xabari özbekça, qatori bilan (modul içida ham) va qisqa.
func TestScript_DivideByZeroAndRecursionPlace(t *testing.T) {
	reg := &metadata.SchemaRegistry{Modules: map[string]string{"m": "div := func(a, b) {\n\treturn a / b\n}\nexport {div: div}"}}
	for _, c := range []struct{ src, msg, place string }{
		{"x := 0\ny := 1 / x", "nolga bo'lish", "(main):2:"},
		{"x := 0\n\ny := 7 % (x * 2)", "nolga bo'lish", "(main):3:"},
		{"x := 4\nx /= 0", "nolga bo'lish", "(main):2:"},
		{"x := 4\nx %= x - 4", "nolga bo'lish", "(main):2:"},
		{"x := 1.5 / 0", "nolga bo'lish", "(main):1:"},
		{"a := [0]\nb := {k: a}\nx := 1 / b.k[0]", "nolga bo'lish", "(main):3:"},
		{"m := import(\"m\")\nm.div(1, 0)", "nolga bo'lish", "m:2:"},
		{"f := func(n) {\n\treturn f(n) + 1\n}\nf(1)", "töxtovsiz", "(main):2:"},
		{"f := func(a, b, c) {\n\td := a\n\treturn f(a, b, d) + 1\n}\nf(1, 2, 3)", "töxtovsiz", "(main):3:"},
	} {
		_, err := safeRun(reg, c.src)
		if err == nil || !strings.Contains(err.Error(), c.msg) || !strings.Contains(err.Error(), c.place) {
			t.Errorf("%q: %v, kutilgan %q %q", c.src, err, c.msg, c.place)
		} else if strings.Count(err.Error(), "\n") > 4 {
			t.Errorf("%q: xabar juda uzun (%d qator)", c.src, strings.Count(err.Error(), "\n"))
		}
	}
}

// C-F32: int() va format() Decimal bilan.
func TestScript_IntAndFormatDecimal(t *testing.T) {
	for expr, want := range map[string]string{
		`string(int(decimal("10.9")))`:        "10",
		`string(int(decimal("-10.9")))`:       "-10",
		`string(int(decimal("1e30"), 7))`:     "7",
		`string(int("12"))`:                   "12",
		`string(7 / 2) + " " + string(7 % 4)`: "3 3",
		`format("%.2f", decimal("1.005"))`:    "1.01",
		`format("%.2f", decimal("-1.005"))`:   "-1.01",
		`format("%f", decimal("2.5"))`:        "2.500000",
		`format("[%10.2f] [%-8.1f] [%08.2f]", decimal("12.345"), decimal("3"), decimal("-4.5"))`:      "[     12.35] [3.0     ] [-0004.50]",
		`format("%+.1f %d %v %s %d%%", decimal("5"), decimal("6"), decimal("7.10"), decimal("8"), 9)`: "+5.0 6 7.1 8 9%",
		`format("%*.*f|%s", 8, 2, decimal("1.5"), "x")`:                                               "    1.50|x",
		`format("%.2f", decimal("12345678901234567890.125"))`:                                         "12345678901234567890.13",
		`format("%.1f %d", 2.5, 3)`:                                                                   "2.5 3",
	} {
		_, err := safeRun(&metadata.SchemaRegistry{}, "reject("+expr+")")
		if err == nil || !strings.Contains(err.Error(), "rad etdi: "+want+"\n") {
			t.Errorf("%s: %v, kutilgan %q", expr, err, want)
		}
	}
	if _, err := safeRun(&metadata.SchemaRegistry{}, `format("%d", decimal("1.5"))`); err == nil || !strings.Contains(err.Error(), "butun son") {
		t.Errorf("%%d kasr son bilan: %v", err)
	}
	// Skriptning öz `format` va `int` nomlari almaştirilmaydi.
	if _, err := safeRun(&metadata.SchemaRegistry{}, "f := func(int) {\n\tformat := func(x) { return \"meniki \" + x }\n\treturn format(int(\"a\"))\n}\nreject(f(func(x) { return x }))"); err == nil || !strings.Contains(err.Error(), "meniki a") {
		t.Errorf("öz funksiyasi: %v", err)
	}
}

// Almaştiriş qatorlarni surmaydi va matn/izoh içiga tegmaydi.
func TestSafeSource_KeepsLines(t *testing.T) {
	src := "// a / b\ns := \"x / int(y)\"\nz := (4 /\n  (s == \"\" ? 1 : 2)) / 2\n"
	out := safeSource(src)
	if strings.Count(out, "\n") != strings.Count(src, "\n") || !strings.HasPrefix(out, "// a / b\ns := \"x / int(y)\"\n") || strings.Count(out, safeModule) != 1 {
		t.Errorf("natija:\n%s", out)
	}
	if bad := "x := 1 / / int("; safeSource(bad) != bad {
		t.Error("xato matn özgardi")
	}
}
