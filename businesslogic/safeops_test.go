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
		{"x := 1\ny := x / immutable(0)", "nolga bo'lish", "(main):2:"},
		{"x := 1\ny := x % immutable( 0 /* ) */ )", "nolga bo'lish", "(main):2:"},
		{"x := 1\nx /= immutable(0)", "nolga bo'lish", "(main):2:"},
		{"x := 1.0\ny := x / immutable(0.0)", "nolga bo'lish", "(main):2:"},
		{"x := 1\ny := 1 / immutable(x / immutable(0))", "nolga bo'lish", "(main):2:"},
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
		`format("%.f", decimal("1.5"))`:                                                               "2",
		`string(len(format("%.1000f", decimal("1.5"))))`:                                              "1002",
		`string(len(format("%-1000.1f|", decimal("1.5"))))`:                                           "1001",
		`string(len(format("%.*f", 1000, decimal("1.5"))))`:                                           "1002",
		// Decimal'ga tegişli bölmagan format Tengo'nikidek qoladi.
		`string(len(format("%.1001f %s", 1.5, decimal("2"))))`: "1005",
	} {
		_, err := safeRun(&metadata.SchemaRegistry{}, "reject("+expr+")")
		if err == nil || !strings.Contains(err.Error(), "rad etdi: "+want+"\n") {
			t.Errorf("%s: %v, kutilgan %q", expr, err, want)
		}
	}
	if _, err := safeRun(&metadata.SchemaRegistry{}, `format("%d", decimal("1.5"))`); err == nil || !strings.Contains(err.Error(), "butun son") {
		t.Errorf("%%d kasr son bilan: %v", err)
	}
	// O9: 1000 dan katta aniqlik 0 deb olinib `2` çiqardi, katta kenglik esa taşlab ketilardi.
	for expr, bad := range map[string]string{
		`format("%.1001f", decimal("1.5"))`:                  "1001",
		`format("%.*f", 1001, decimal("1.5"))`:               "1001",
		`format("%1001.1f", decimal("1.5"))`:                 "1001",
		`format("%*.1f", -1001, decimal("1.5"))`:             "-1001",
		`format("%1001d", decimal("5"))`:                     "1001",
		`format("%.99999999999999999999f", decimal("1.5"))`:  "99999999999999999999",
		`format("%.2f %.1001F", decimal("1"), decimal("2"))`: "1001",
	} {
		_, err := safeRun(&metadata.SchemaRegistry{}, "x := 1\nreject("+expr+")")
		if err == nil || !strings.Contains(err.Error(), "1000 dan oşmaydi: "+bad+"\n") || !strings.Contains(err.Error(), "(main):2:") {
			t.Errorf("%s: %v, kutilgan xato (%s)", expr, err, bad)
		}
	}
	// O62: manfiy aniqlik xato.
	for _, expr := range []string{
		`format("%.*f", -1, decimal("1.5"))`,
		`format("%.*f", -5, decimal("1.5"))`,
	} {
		_, err := safeRun(&metadata.SchemaRegistry{}, expr)
		if err == nil || !strings.Contains(err.Error(), "manfiy") {
			t.Errorf("%s: manfiy aniqlik xatosi kutilgan: %v", expr, err)
		}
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
	// O67: şart inkor bilan boşlansa, qavs `!` dan keyin oçilib qolardi.
	if _, err := safeRun(&metadata.SchemaRegistry{}, "a := false\nx := 4.0\nx /= !a ? 1 : 2\nreject(string(x))"); err == nil || !strings.Contains(err.Error(), "rad etdi: 4\n") {
		t.Errorf("x /= !a ? 1 : 2: %v", err)
	}
}

// C-F34: yöq konstanta, rol va dataset jim ötib ketmaydi; eʼlon qilingan, qiymatsiz konstanta - undefined.
func TestScript_UnknownNamesAreErrors(t *testing.T) {
	reg := &metadata.SchemaRegistry{
		Constants: []metadata.ConstantDef{{Field: metadata.FieldDef{Name: "rate", Type: metadata.TypeString}}},
		Roles:     map[string]*metadata.RoleDef{"Manager": {}},
		Datasets:  map[string]*metadata.DatasetDef{"Plan": {Name: "Plan", Source: "script"}, "Facts": {Name: "Facts", Source: "query"}},
	}
	for src, want := range map[string]string{
		`x := constants.zzz`:                "constants.zzz: sxemada bunday konstanta yöq",
		`notify("role:Zzz", "salom")`:       `"Zzz" roli yöq`,
		`dataset.put("Zzz", [])`:            "Dataset.Zzz yöq",
		`dataset.put("Facts", [])`:          "source: script",
		`x := is_undefined(constants.rate)`: "",
		`for k, v in constants {}`:          "",
		`notify("role:manager", "salom")`:   "",
		`notify("role:admin", "salom")`:     "",
		`notify("ali", "salom")`:            "",
		`dataset.put("Plan", [])`:           "",
	} {
		_, err := safeRun(reg, src)
		if (want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v, kutilgan %q", src, err, want)
		}
	}
	ps := CheckNames(reg, "f := func(ctx) {\n\treturn ctx.constants.zzz\n}\nx := constants.rate\nnotify(\"role:Zzz\", \"a\")\ndataset.put(\"Zzz\", [])")
	if len(ps) != 3 || ps[0].Line != 2 || ps[1].Line != 5 || ps[2].Line != 6 || !ps[0].Warning {
		t.Errorf("CheckNames: %+v", ps)
	}
}

// C-F31: tenglik operandlar tartibiga bog'liq emas: decimal qaysi tomonda tursa ham qiymat böyiça.
func TestScript_DecimalEqualityBothSides(t *testing.T) {
	reg := &metadata.SchemaRegistry{Modules: map[string]string{"m": "export {same: func(a, b) { return a == b }}"}}
	const vars = "d := decimal(\"5.00\")\nn := 5\ns := \"5\"\nrow := {n: 5, list: [4, 5]}\nf := func(x) { return x }\n"
	for expr, want := range map[string]string{
		`5 == decimal("5")`: "true", `decimal("5") == 5`: "true", `5 != decimal("5")`: "false", `6 == d`: "false", `6 != d`: "true",
		`n == d`: "true", `s == d`: "true", `"5.0" == d`: "true", `"abc" == d`: "false", `row.n == d`: "true", `row.list[1] == d`: "true",
		`(n) == d`: "true", `n + 1 - 1 == d`: "true", `-n == d`: "false", `-n + 10 == d`: "true", `!(n == d)`: "false", `!s == d`: "false", `f(5) == d`: "true", `int("5") == d`: "true",
		`10 / 2 == d`: "true", `n == d && 1 != 2`: "true", `n == d == true`: "true", `import("m").same(5, d)`: "true",
		`immutable(5) == d`: "true", `immutable("5") == d`: "true", `immutable( 5 ) != d`: "false", `immutable(6) == d`: "false",
		`-immutable(5) == d`: "false", `immutable(2) + immutable(3) == d`: "true", `immutable({k: 5}).k == d`: "true", `immutable(n == d)`: "true", `immutable(5 /* ) */) == d`: "true",
		`undefined == d`: "false", `true == d`: "false", `[5] == d`: "false",
		// Decimal'siz tenglik özgarmaydi.
		`n == s`: "false", `n == 5.0`: "false", `immutable([1]) == immutable([1])`: "true", `6 / immutable(2)`: "3", `s == "5"`: "true", `f("a") == f("a")`: "true", `[n, s] == [5, "5"]`: "true",
		"n ==\n\t// izoh\n\td": "true",
	} {
		_, err := safeRun(reg, vars+"reject(string("+expr+"))")
		if err == nil || !strings.Contains(err.Error(), "rad etdi: "+want+"\n") {
			t.Errorf("%s: %v, kutilgan %q", expr, err, want)
		}
	}
	// Qator raqamlari joyida qoladi.
	if _, err := safeRun(reg, "a := 1\nif a == decimal(\"1\") {\n\tb := a / 0\n}"); err == nil || !strings.Contains(err.Error(), "(main):3:") {
		t.Errorf("xato joyi: %v", err)
	}
}

// Skript `decimal` nomini özi egallasa (parametr yoki özgaruvçi), uning natijasi Decimal emas: tenglik va nolga bölinişni tekşiriş
// baribir işlaydi (Codex D1).
func TestScript_DecimalNameShadowed(t *testing.T) {
	const vars = "d := decimal(\"5\")\nf := func(decimal, x) { return decimal() == x }\n"
	for expr, want := range map[string]string{
		`f(func() { return [5] }, [d])`:    "true",
		`f(func() { return 5 }, d)`:        "true",
		`f(func() { return [6] }, [d])`:    "false",
		`f(func() { return [d] }, [5, 1])`: "false",
	} {
		_, err := safeRun(&metadata.SchemaRegistry{}, vars+"reject(string("+expr+"))")
		if err == nil || !strings.Contains(err.Error(), "rad etdi: "+want+"\n") {
			t.Errorf("%s: %v, kutilgan %q", expr, err, want)
		}
	}
	if _, err := safeRun(&metadata.SchemaRegistry{}, "f := func(decimal) { return 1 / decimal() }\nx := f(func() { return 0 })"); err == nil || strings.Contains(err.Error(), "panic") {
		t.Errorf("nolga böliniş: %v", err)
	}
}

// O61: röyxat va lug'at içidagi decimal ham qiymat böyiça solişturiladi, operandlar tartibi va çuqurlikdan qatʼi nazar.
func TestScript_DecimalEqualityInside(t *testing.T) {
	reg := &metadata.SchemaRegistry{Modules: map[string]string{"m": "export {same: func(a, b) { return a == b }}"}}
	const vars = "d := decimal(\"5.00\")\nn := 5\nl := [4, 5]\nm := {a: 5, b: \"x\"}\nrow := {list: [5, {q: 5}]}\nf := func(x) { return x }\n"
	for pair, want := range map[[2]string]string{
		{`[5]`, `[d]`}: "true", {`["5.0"]`, `[d]`}: "true", {`[6]`, `[d]`}: "false", {`["abc"]`, `[d]`}: "false", {`[5.0]`, `[d]`}: "false", {`[undefined]`, `[d]`}: "false",
		{`{a: 5}`, `{a: d}`}: "true", {`{a: 6}`, `{a: d}`}: "false", {`{b: 5}`, `{a: d}`}: "false", {`{a: 5, b: 1}`, `{a: d}`}: "false",
		{`l`, `[decimal("4"), d]`}: "true", {`l`, `[d, decimal("4")]`}: "false", {`l`, `[d]`}: "false", {`m`, `{b: "x", a: d}`}: "true",
		{`[[5], {k: [1, n]}]`, `[[d], {k: [1, d]}]`}: "true", {`[[5], {k: [1, 6]}]`, `[[d], {k: [1, d]}]`}: "false", {`row`, `{list: [d, {q: d}]}`}: "true",
		{`[5, d]`, `[d, 5]`}: "true", {`immutable([5])`, `[d]`}: "true", {`immutable({a: 5})`, `{a: d}`}: "true", {`[immutable([5])]`, `[[d]]`}: "true",
		{`f([5])`, `[d]`}: "true", {`l[1:]`, `[d]`}: "true", {`(l)`, `f([4, d])`}: "true", {`row.list[0:1]`, `[d]`}: "true", {`"5abc"[:1]`, `d`}: "true",
		{`[5]`, `d`}: "false", {`[5]`, `{a: d}`}: "false", {`{}`, `[]`}: "false", {`[n == d]`, `[true]`}: "true",
		// Decimal'siz tenglik özgarmaydi.
		{`[5]`, `["5"]`}: "false", {`[5]`, `[5.0]`}: "false", {`{a: undefined}`, `{b: undefined}`}: "false", {`{a: undefined}`, `{a: undefined}`}: "true", {`[1, "a"]`, `[1, "a"]`}: "true",
	} {
		not := map[string]string{"true": "false", "false": "true"}[want]
		for expr, want := range map[string]string{
			pair[0] + " == " + pair[1]: want, pair[1] + " == " + pair[0]: want, pair[0] + " != " + pair[1]: not, pair[1] + " != " + pair[0]: not,
			`import("m").same(` + pair[0] + ", " + pair[1] + ")": want,
		} {
			_, err := safeRun(reg, vars+"reject(string("+expr+"))")
			if err == nil || !strings.Contains(err.Error(), "rad etdi: "+want+"\n") {
				t.Errorf("%s: %v, kutilgan %q", expr, err, want)
			}
		}
	}
	for _, src := range []string{`x := 1 == [1, "a", {k: true}]`, `x := [1] == []`, `x := [1] == {}`} { // literalda Decimal yöq: matn özgarmaydi
		if got := safeSource(src); got != src {
			t.Errorf("%s -> %s", src, got)
		}
	}
	// find_rows ham şu qoida bilan qidiradi.
	if _, err := safeRun(reg, vars+`reject(string(len(find_rows([{k: [5]}, {k: [6]}, {k: 5}], {k: [d]}))))`); err == nil || !strings.Contains(err.Error(), "rad etdi: 1\n") {
		t.Errorf("find_rows: %v", err)
	}
	// Özini öz içiga olgan qiymat: soliştiriş tugaydi (ilgari butun dastur yopilardi).
	for expr, want := range map[string]string{"a == b": "true", "a == c": "false", "[a, 5] == [b, d]": "true", "l2 == l2": "true"} {
		_, err := safeRun(reg, vars+"a := {n: 5}\na.x = a\nb := {n: d}\nb.x = {n: 5, x: b}\nc := {n: 6}\nc.x = c\nl2 := [1]\nl2[0] = l2\nreject(string("+expr+"))")
		if err == nil || !strings.Contains(err.Error(), "rad etdi: "+want+"\n") {
			t.Errorf("%s: %v, kutilgan %q", expr, err, want)
		}
	}
}

// Tengo parseri `for a, b, c in x` ni ötkazib yuboradi, kompilyatori unda panic beradi: fon vazifasida bu serverni yiqitardi.
func TestScript_ThreeNamesInLoop(t *testing.T) {
	src := "x := 1\nfor a, b, c in [1] { x = 2 }"
	if _, err := Run(testRegistry(t), src, ScriptContext{}); err == nil || !strings.Contains(err.Error(), "2-qator") {
		t.Errorf("qatorli xato kutilgan: %v", err)
	}
	if ps := CheckScript(nil, src, nil); len(ps) != 1 || ps[0].Line != 2 || ps[0].Warning {
		t.Errorf("tekşiruv: %+v", ps)
	}
	if ps := CheckModule(nil, "m", "export func() { for a, b, c in [1] {} }"); len(ps) != 1 {
		t.Errorf("modul: %+v", ps)
	}
	reg := testRegistry(t)
	reg.Modules = map[string]string{"m": "export func() { for a, b, c in [1] {} }"}
	if _, err := Run(reg, `m := import("m")`, ScriptContext{}); err == nil {
		t.Error("modul içida ham xato kutilgan")
	}
}

// O158: rewriteSafe import(...) qöşganda ustun suriladi - xatodagi ustun asl matnga qaytarilişi.
func TestScript_SafeColumnUnsafe(t *testing.T) {
	reg := &metadata.SchemaRegistry{}
	for _, c := range []struct {
		src  string
		want string // xato içida bölişi şart
	}{
		// string -> import("__irmoq").string: decimal 18-ustunda, ilgari 36 çiqardi.
		{`v := [string(1), decimal("x")]`, "(main):1:18"},
		// Ikkinçi qatordagi xato: qatorlar surilmaydi.
		{"x := 1\nv := [string(1), decimal(\"x\")]", "(main):2:18"},
		// Bölüvçidagi nol tekşiruvi.
		{"x := 1 / 0", "(main):1:"},
	} {
		_, err := RunProcessor(reg, ProcessorContext{Processor: &metadata.ProcessorDef{Name: "T", TengoScript: c.src}})
		if err == nil {
			t.Errorf("%s: xato kutilgan", c.src)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s:\n  kutilgan: %s\n  bor:      %s", c.src, c.want, err.Error())
		}
	}
	// Modul içidagi xato: string ëzilgandan keyin decimal ustuni qaytariladi.
	reg.Modules = map[string]string{"m": `export func(x) { return string(1) + decimal("x") }`}
	_, err := RunProcessor(reg, ProcessorContext{Processor: &metadata.ProcessorDef{Name: "T", TengoScript: `m := import("m"); m(1)`}})
	if err == nil || !strings.Contains(err.Error(), "m:1:37") {
		t.Errorf("modul ustuni 37 kutilgan: %v", err)
	}
}

// Kökuv nişonli satr içidagi CRLF: Tengo uning oxirini oldinroqda körsatadi, qavs satr içiga tuşib, himoya yöqolardi.
func TestSafeSource_RawStringCRLF(t *testing.T) {
	src := "x := 4.0\r\na := false\r\nx /= !a ? 0 : `p\r\nq`"
	if _, err := Run(testRegistry(t), src, ScriptContext{}); err == nil || !strings.Contains(err.Error(), "nol") {
		t.Errorf("nolga böliş xatosi kutilgan: %v", err)
	}
}
