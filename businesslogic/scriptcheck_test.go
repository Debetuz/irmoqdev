package businesslogic

import (
	"strings"
	"testing"
)

// Modullar bir-birini aylana çaqirsa, xato siklning HAR modulida `import` qatorida aytiladi. Avval kompilyator uni
// "boşqa modulning xatosi" deb körsatar, tekşiruv esa ikkalasida ham jim turardi.
func TestCheckModule_ImportCycle(t *testing.T) {
	mods := map[string]string{
		"a":     "x := 1\nb := import(\"b\")\nexport {f: func() { return b.f() }}\n",
		"b":     "a := import(\"a\")\nexport {f: func() { return a.f() }}\n",
		"p":     "export {q: import(\"q\")}\n",
		"q":     "r := import(\"r\")\nexport {r: r}\n",
		"r":     "export func() {\n  p := import(\"p\")\n  return p\n}\n",
		"outer": "a := import(\"a\")\nexport {a: a}\n",
		"self":  "s := import(\"self\")\nexport {s: s}\n",
		"x":     "// import(\"y\") - izoh\ns := \"import(\\\"y\\\")\"\nexport {s: s}\n",
		"y":     "x := import(\"x\")\nexport {x: x}\n",
	}
	for name, want := range map[string]struct {
		line int
		path string
	}{"a": {2, "a -> b -> a"}, "b": {1, "b -> a -> b"}, "p": {1, "p -> q -> r -> p"}, "q": {1, "q -> r -> p -> q"}, "r": {2, "r -> p -> q -> r"}} {
		ps := CheckModule(mods, name, mods[name])
		if len(ps) != 1 || ps[0].Line != want.line || ps[0].Warning || !strings.Contains(ps[0].Message, want.path) {
			t.Errorf("%s: %+v, kutilgan %d-qator %q", name, ps, want.line, want.path)
		}
	}
	if ps := CheckModule(mods, "self", mods["self"]); len(ps) != 1 {
		t.Errorf("özini özi çaqirgan modulda bitta xato kutilgan: %+v", ps)
	}
	for _, ok := range []string{"outer", "x", "y"} { // outer sikl içida emas - xato a va b faylida
		if ps := CheckModule(mods, ok, mods[ok]); len(ps) != 0 {
			t.Errorf("%s: %+v", ok, ps)
		}
	}
}
