package businesslogic

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/d5/tengo/v2"
	"github.com/d5/tengo/v2/parser"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	_ "github.com/Debetuz/irmoqdev/query" // query manbali hisobotlar yuklanişi uçun
)

type recDebugger struct {
	lines []int
	vars  map[int][]DebugVar
	evals map[int]string
	stop  int
}

func (r *recDebugger) Hit(f DebugFrame) error {
	r.lines = append(r.lines, f.Line)
	if r.vars == nil {
		r.vars = map[int][]DebugVar{}
		r.evals = map[int]string{}
	}
	r.vars[f.Line] = f.Vars(0)
	if f.Line == 8 {
		v, truthy, err := f.Eval(0, `qty * 2`)
		if err != nil || !truthy {
			r.evals[f.Line] = "XATO: " + func() string {
				if err != nil {
					return err.Error()
				}
				return "falsy"
			}()
		} else {
			r.evals[f.Line] = v.Value
		}
	}
	if r.stop != 0 && f.Line == r.stop {
		return errors.New("foydalanuvchi to'xtatdi")
	}
	return nil
}

const debugScript = `double := func(x) {
    y := x * 2
    return y
}
total := decimal("0")
for i, row in rows {
    qty := decimal(row.qty)
    total = total + double(qty)
    movements.Stock.add({movement_kind: "receipt", item: row.item_id, quantity: qty, direction: "in"})
}
if total.is_zero() { reject("bo'sh") } else { total = total.round(2) }
`

func debugCtx(d Debugger) ScriptContext {
	return ScriptContext{
		Header: map[string]interface{}{"item_id": "11111111-1111-1111-1111-111111111111"},
		Sections: map[string][]map[string]interface{}{"rows": {
			{"item_id": "22222222-2222-2222-2222-222222222222", "qty": "2.25"},
			{"item_id": "33333333-3333-3333-3333-333333333333", "qty": "1"},
		}},
		Debug: d,
	}
}

// B53: asboblangan skript natijasi oddiy ijro bilan bir xil, har bayonotda to'xtash nuqtasi chaqiriladi.
func TestDebug_InstrumentedRun(t *testing.T) {
	reg := testRegistry(t)
	plain, err := Run(reg, debugScript, debugCtx(nil))
	if err != nil {
		t.Fatal(err)
	}
	d := &recDebugger{}
	dbg, err := Run(reg, debugScript, debugCtx(d))
	if err != nil {
		t.Fatalf("otladka ijrosi: %v\n%s", err, instrumentDebug("", debugScript, []string{"header", "rows"}, false, false).text)
	}
	if len(dbg.Movements) != len(plain.Movements) || dbg.Movements[1].Fields["quantity"] != plain.Movements[1].Fields["quantity"] {
		t.Fatalf("natija farq qildi: %v / %v", dbg.Movements, plain.Movements)
	}
	want := "1 5 6 7 8 2 3 9 7 8 2 3 9 11 11"
	parts := make([]string, len(d.lines))
	for i, l := range d.lines {
		parts[i] = strconv.Itoa(l)
	}
	got := strings.Join(parts, " ")
	if got != want {
		t.Errorf("qatorlar: %s, kutilgan %s", got, want)
	}
	names := func(vs []DebugVar) string {
		s := make([]string, len(vs))
		for i, v := range vs {
			s[i] = v.Name
		}
		return strings.Join(s, ",")
	}
	// 8-qatorda: tashqi e'lonlar, sikl o'zgaruvchilari va ma'lumot global'lari; funksiyalar yo'q.
	if n := names(d.vars[8]); n != "constants,document_id,header,i,operative,period,prefetch,qty,row,rows,total" {
		t.Errorf("8-qator o'zgaruvchilari: %s", n)
	}
	// Funksiya ichida parametr ko'rinadi, keyin e'lon qilingan `total` esa yo'q.
	if n := names(d.vars[2]); !strings.Contains(n, "x") || strings.Contains(n, "total") {
		t.Errorf("funksiya ichi: %s", n)
	}
	if d.evals[8] != "2" {
		t.Errorf("Eval(qty * 2) = %q", d.evals[8])
	}
}

// Hit xato qaytarsa skript to'xtaydi va natija qaytmaydi.
func TestDebug_StopAborts(t *testing.T) {
	reg := testRegistry(t)
	_, err := Run(reg, debugScript, debugCtx(&recDebugger{stop: 9}))
	if err == nil || !strings.Contains(err.Error(), "foydalanuvchi to'xtatdi") {
		t.Fatalf("to'xtash xatosi kutilgan edi: %v", err)
	}
}

// Asboblash qator raqamlarini o'zgartirmaydi: xato asl qatorni ko'rsatadi.
func TestDebug_LinesPreserved(t *testing.T) {
	src := "a := 1\nb := a +\n  2\nc := undefined_name\n"
	d := instrumentDebug("", src, nil, false, false)
	if strings.Count(d.text, "\n") != strings.Count(src, "\n") {
		t.Fatalf("qatorlar soni o'zgardi:\n%s", d.text)
	}
	if got := fmt.Sprint(d.lines()); got != "[1 2 4]" {
		t.Errorf("töxtaş mumkin bölgan qatorlar: %s", got)
	}
	bad := instrumentDebug("", "a := (", nil, false, false)
	if bad.text != "a := (" || len(bad.lines()) != 0 {
		t.Fatal("tahlil qilinmagan matn o'zgarmasligi kerak")
	}
}

func TestDebug_Eval(t *testing.T) {
	calc := &tengo.ImmutableMap{Value: map[string]tengo.Object{"f": &tengo.CompiledFunction{}, "n": &tengo.Int{Value: 3}}}
	loop := &tengo.Map{Value: map[string]tengo.Object{"b": tengo.TrueValue, "a": &tengo.String{Value: "x"}}}
	loop.Value["self"] = loop
	vars := map[string]tengo.Object{
		"qty": &Decimal{Value: decimal.RequireFromString("10.55")}, "s": &tengo.String{Value: "a;b"},
		"f": &tengo.CompiledFunction{}, "calc": calc, "loop": loop,
	}
	for expr, want := range map[string]string{
		`qty.round(1)`:              "10.6",
		`int(qty) + 1`:              "11",
		`s == "a;b"`:                "true",
		`calc.n * 2`:                "6",
		`[qty, {z: 1, a: s}]`:       `[10.55, {a: "a;b", z: 1}]`,
		`loop`:                      strings.Repeat(`{a: "x", b: true, self: `, debugDepthMax) + "…" + strings.Repeat("}", debugDepthMax),
		`text_upper`:                "XATO",
		`a := 1; b`:                 "XATO",
		`1); x = (2`:                "XATO",
		`1 // izoh`:                 "XATO",
		`f(1)`:                      "XATO",
		`calc.f(1)`:                 "XATO",
		`len(s)`:                    "3",
		`func(x) { return x }(qty)`: "XATO",
	} {
		v, _, err := debugEval(expr, vars)
		if (err != nil) != (want == "XATO") || err == nil && v.Value != want {
			t.Errorf("%s = %q (%v), kutilgan %q", expr, v.Value, err, want)
		}
	}
	long := debugVarOf("x", &tengo.String{Value: strings.Repeat("я", debugValueMax)})
	if !utf8.ValidString(long.Value) || len(long.Value) > debugValueMax+3 {
		t.Errorf("uzun qiymat: %d bayt, utf8 %v", len(long.Value), utf8.ValidString(long.Value))
	}
}

// traceDebugger - har töxtaş joyini "fayl:qator funksiya<çaqirgan@qator" şaklida yozadi.
type traceDebugger struct {
	steps []string
	on    func(f DebugFrame)
}

func (d *traceDebugger) Hit(f DebugFrame) error {
	if d.on != nil {
		d.on(f)
	}
	if f.Importing() {
		return nil
	}
	var b strings.Builder
	for i, c := range f.Stack() {
		if i > 0 {
			b.WriteByte('<')
		}
		fmt.Fprintf(&b, "%s%s:%d", strings.TrimPrefix(c.File, DebugModulePrefix), map[bool]string{true: "." + c.Func}[c.Func != ""], c.Line)
	}
	d.steps = append(d.steps, b.String())
	return nil
}

func moduleRegistry(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg := testRegistry(t)
	reg.Modules = map[string]string{
		"calc": "base := import(  \"base\"  )\r\nzero := func() { return 0 }\r\ntotal := func(rows) {\r\n  s := zero()\r\n" +
			"  for r in rows { s = s + base.one(r) }\r\n  return s\r\n}\r\nexport {total: total, twice: func(x) {\r\n  return x * 2\r\n}} // oxiri",
		"base": "one := func(r) {\n  if r.skip { return 0 }\n  return r.n\n}\nexport immutable({one: one})",
	}
	return reg
}

// Çaqiruvlar steki modullar orqali ham töğri: funksiyadan qaytilgaç daraja yopiladi, bir ifodadagi ikkinçi çaqiruv yangi darajada.
func TestDebug_StackAndModules(t *testing.T) {
	reg := moduleRegistry(t)
	src := `calc := import("calc")
rows := [{n: 1, skip: false}, {n: 5, skip: true}]
a := calc.total(rows) + calc.twice(
  4)
b := a`
	d := &traceDebugger{}
	var outer []DebugVar
	ids := map[string]int{}
	d.on = func(f DebugFrame) {
		if f.File == "module:base" && f.Line == 3 {
			outer = f.Vars(1)
			if v, _, err := f.Eval(1, "len(rows)"); err != nil || v.Value != "2" {
				t.Errorf("çaqirgan funksiya darajasida ifoda: %v %v", v, err)
			}
			if f.Vars(7) != nil && len(f.Vars(7)) > 0 {
				t.Error("yöq darajada özgaruvçi bölmaydi")
			}
		}
		if f.Depth == 2 && !f.Importing() {
			ids[f.Stack()[0].Func] = f.ID
		}
	}
	if _, err := Run(reg, src, ScriptContext{Debug: d}); err != nil {
		t.Fatalf("%v", err)
	}
	want := strings.Join([]string{
		":1", ":2", ":3",
		"calc.total:4<:3", "calc.zero:2<calc.total:4<:3", "calc.total:5<:3",
		"calc.total:5<:3", "base.one:2<calc.total:5<:3", "base.one:3<calc.total:5<:3",
		"calc.total:5<:3", "base.one:2<calc.total:5<:3", "base.one:2<calc.total:5<:3",
		"calc.total:6<:3", "calc.twice:9<:3", ":5",
	}, "\n")
	if got := strings.Join(d.steps, "\n"); got != want {
		t.Errorf("qadamlar:\n%s\nkutilgan:\n%s", got, want)
	}
	names := ""
	for _, v := range outer {
		names += v.Name + "=" + v.Value + " "
	}
	if names != `base={one: <compiled-function>} r={n: 1, skip: false} rows=[{n: 1, skip: false}, {n: 5, skip: true}] s=0 ` {
		t.Errorf("çaqirgan funksiya özgaruvçilari: %s", names)
	}
	if ids["total"] == 0 || ids["total"] == ids["twice"] {
		t.Errorf("çaqiruv belgilari farqli bölişi kerak: %v", ids)
	}

	files := DebugFiles(reg, "", src)
	var got []string
	for _, f := range files {
		got = append(got, fmt.Sprintf("%s%v", f.Name, f.Lines))
	}
	if s := strings.Join(got, " "); s != "[1 2 3 5] module:calc[1 2 3 4 5 6 8 9] module:base[1 2 3 5]" {
		t.Errorf("fayllar: %s", s)
	}
}

// Özini özi `return f(...)` bilan çaqirgan funksiya otladkada ham VM çegarasiga (1024 daraja) urilmaydi, stek ösmaydi.
func TestDebug_TailRecursion(t *testing.T) {
	src := `sum := func(n, acc) {
  if n == 0 { return acc }
  return sum(n - 1, acc + id(n))
}
r := sum(5000, 0)
other := sum
loop := func(n) { return n > 0 ? other(n, 0) : -1 }
q := loop(3)
`
	src = "id := func(x) { return x }\n" + src
	max, last := 0, ""
	d := &traceDebugger{on: func(f DebugFrame) {
		if f.Depth > max {
			max = f.Depth
		}
		if f.Depth == 1 {
			last = fmt.Sprint(f.Vars(0))
		}
	}}
	if _, err := Run(testRegistry(t), src+"z := 0\n", ScriptContext{Debug: d}); err != nil {
		t.Fatal(err)
	}
	if max != 4 { // matn, loop, sum (örni almaşadi), id
		t.Errorf("eng çuqur daraja %d, kutilgan 4", max)
	}
	if !strings.Contains(last, "{r int 12502500}") || !strings.Contains(last, "{q int 6}") {
		t.Errorf("natija: %s", last)
	}
}

// Otladkadagi matndan qöşilgan çaqiruvlar olib taşlansa, asl dastur qoladi: asboblaş maʼnoni özgartirmaydi.
func TestDebug_InstrumentKeepsProgram(t *testing.T) {
	srcs := []string{
		"f := func(a, b) { return !a ? b : -b }\nx := f(true, 1)",
		"f := func() { return import(  \"calc)\"  ) }",
		"f := func() { return 1 + import( `calc` ) }\ng := func() {}",
		"f := func(x) { if x { return } else if !x { return x } else { return error(\"y\") }; for { break } }",
		"s := `bir\r\nikki\r\nuç`; f := func() { return s + `a\r\nb` + \"c\" }",
		"m := {a: func(n) { return a(n) }, b: [func() { return immutable([1]) }]}\n-m.a(1)\n!m.b ? m.a : m.b",
		"f := func(n) { f := func(x) { return x }; return f(n) }\ng := undefined\ng = func(n) { return g(n - 1) }",
		"f := func(n) { for i, v in n { return v }; for i := 0; i < 3; i++ { n[i] += 1 }; return n[1:2] } /* oxiri */ // izoh",
	}
	for _, dir := range []string{"../cmd/irmoqdemo/schema", "../configs/savdo", "../configs/korxona", "../configs/hosting", "../configs/bulut"} {
		reg, err := metadata.LoadDir(dir)
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		compiled := 0
		for _, src := range scriptsIn(reflect.ValueOf(reg), map[uintptr]bool{}) {
			srcs = append(srcs, src)
			if names, ok := compiles(reg, src, nil, nil); ok {
				compiled++
				if _, ok := compiles(reg, src, names, &traceDebugger{}); !ok {
					t.Errorf("%s: otladkada kompilyatsiya bölmadi:\n%s", dir, src)
				}
			}
		}
		if compiled < 3 {
			t.Fatalf("%s: skriptlar topilmadi (%d)", dir, compiled)
		}
	}
	for _, src := range srcs {
		for _, module := range []bool{false, true} {
			d := instrumentDebug("x", src, []string{"header"}, module, false)
			if len(d.sites) == 0 {
				t.Errorf("asboblanmadi:\n%s", src)
				continue
			}
			lf := strings.ReplaceAll(src, "\r\n", "\n")
			if a, b := strings.Count(lf, "\n"), strings.Count(d.text, "\n"); b != a && !(module && b == a+1) {
				t.Errorf("qatorlar soni %d -> %d:\n%s", a, b, src)
			}
			if a, b := programText(t, lf), programText(t, d.text); a != b {
				t.Errorf("dastur özgardi:\n%s\n---\n%s", a, b)
			}
		}
	}
}

// compiles - skript kompilyatsiya böladimi; names - global'lar. Otladkasiz çaqiruvda ular xato xabaridan yiğiladi.
func compiles(reg *metadata.SchemaRegistry, src string, names []string, d Debugger) ([]string, bool) {
	for {
		s, _ := prepareDebug(reg, "", src, names, d)
		for _, n := range names {
			if err := s.Add(n, tengo.UndefinedValue); err != nil {
				return names, false
			}
		}
		_, err := s.Compile()
		if err == nil {
			return names, true
		}
		_, rest, ok := strings.Cut(err.Error(), "unresolved reference '")
		if !ok || d != nil {
			return names, false
		}
		name, _, _ := strings.Cut(rest, "'")
		names = append(names, name)
	}
}

// scriptsIn - sxemadagi Tengo sifatida tahlil bölgan köp qatorli matnlar.
func scriptsIn(v reflect.Value, seen map[uintptr]bool) []string {
	var out []string
	switch v.Kind() {
	case reflect.String:
		if s := v.String(); strings.Contains(s, "\n") && parsesTengo(strings.ReplaceAll(s, "\r\n", "\n")) {
			out = append(out, s)
		}
	case reflect.Pointer:
		if v.IsNil() || seen[v.Pointer()] {
			return nil
		}
		seen[v.Pointer()] = true
		out = scriptsIn(v.Elem(), seen)
	case reflect.Interface:
		if !v.IsNil() {
			out = scriptsIn(v.Elem(), seen)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			out = append(out, scriptsIn(v.Field(i), seen)...)
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			out = append(out, scriptsIn(v.Index(i), seen)...)
		}
	case reflect.Map:
		for it := v.MapRange(); it.Next(); {
			out = append(out, scriptsIn(it.Value(), seen)...)
		}
	}
	return out
}

// programText - dasturning otladka çaqiruvlarisiz matni.
func programText(t *testing.T, src string) string {
	t.Helper()
	f, _, err := parseTengo(src)
	if err != nil {
		t.Fatalf("%v\n%s", err, src)
	}
	debugCall := func(e parser.Expr) *parser.CallExpr {
		if c, ok := e.(*parser.CallExpr); ok {
			if s, ok := c.Func.(*parser.SelectorExpr); ok {
				if im, ok := s.Expr.(*parser.ImportExpr); ok && strings.HasPrefix(im.ModuleName, debugModule) {
					return c
				}
			}
		}
		return nil
	}
	clean := func(list []parser.Stmt) []parser.Stmt {
		out := []parser.Stmt{}
		for _, s := range list {
			if _, ok := s.(*parser.EmptyStmt); ok {
				continue
			}
			if e, ok := s.(*parser.ExprStmt); ok && debugCall(e.Expr) != nil {
				continue
			}
			out = append(out, s)
		}
		return out
	}
	unwrap := func(e parser.Expr) parser.Expr {
		if c := debugCall(e); c != nil {
			return c.Args[0]
		}
		in := e
		for {
			p, ok := in.(*parser.ParenExpr)
			if !ok {
				break
			}
			in = p.Expr
		}
		if c, ok := in.(*parser.CallExpr); ok && len(c.Args) > 0 { // tail(...) oxirgi argumentda
			if d := debugCall(c.Args[len(c.Args)-1]); d != nil {
				c.Args[len(c.Args)-1] = d.Args[0]
			}
		}
		return e
	}
	walkTengo(f, func(n parser.Node) {
		switch x := n.(type) {
		case *parser.File:
			x.Stmts = clean(x.Stmts)
		case *parser.BlockStmt:
			x.Stmts = clean(x.Stmts)
		case *parser.ReturnStmt:
			x.Result = unwrap(x.Result)
		case *parser.ExportStmt:
			x.Result = unwrap(x.Result)
		}
	})
	return f.String()
}

// `return f(f(n))` da içki çaqiruv oddiy: u çaqirgan darajaning örnini olmaydi. Qavsdagi `return (f(n))` ham örin almaştiradi.
func TestDebug_TailArguments(t *testing.T) {
	src := `f := func(n) {
  if n <= 0 { return n }
  return f(f(n - 2) - 1)
}
a := f(1)
g := func(n) {
  if n == 0 { return 0 }
  return (g(n - 1))
}
b := g(3000)
`
	d := &traceDebugger{}
	last := ""
	d.on = func(f DebugFrame) {
		if f.Depth == 1 {
			last = fmt.Sprint(f.Vars(0))
		}
	}
	if _, err := Run(testRegistry(t), src+"z := 0\n", ScriptContext{Debug: d}); err != nil {
		t.Fatal(err)
	}
	if want := []string{":1", ":5", ".f:2<:5", ".f:3<:5", ".f:2<.f:3<:5"}; !slices.Equal(d.steps[:len(want)], want) {
		t.Errorf("qadamlar %v, kutilgan %v", d.steps[:len(want)], want)
	}
	if !strings.Contains(last, "{a int -2}") || !strings.Contains(last, "{b int 0}") {
		t.Errorf("natija: %s", last)
	}
}

// Özini özi saqlaydigan qiymat error içida: Tengo'ning String() i unda çeksiz aylanib serverni yiqitardi.
func TestDebug_CyclicError(t *testing.T) {
	src := "m := {n: 1}\nm.self = m\ne := error(m)\nw := [error(\"yöq\"), error(undefined)]\nz := 1\n"
	last := ""
	d := &traceDebugger{on: func(f DebugFrame) { last = fmt.Sprint(f.Vars(0)) }}
	if _, err := Run(testRegistry(t), src, ScriptContext{Debug: d}); err != nil {
		t.Fatal(err)
	}
	// Ifodada va otladka rejimidagi skriptda `string(...)` ham xato beradi, dastur yopilmaydi (O149).
	d.on = func(f DebugFrame) {
		if f.Line == 3 {
			for _, expr := range []string{"string(m)", `"m: " + m`, `import("json").encode(m)`, "decimal(m)"} {
				if v, _, err := f.Eval(0, expr); err == nil || !strings.Contains(err.Error(), "özini öz içiga olgan") {
					t.Errorf("%s: %+v %v", expr, v, err)
				}
			}
		}
	}
	if _, err := Run(testRegistry(t), "m := {n: 1}\nm.self = m\nx := string(m)\n", ScriptContext{Debug: d}); err == nil || !strings.Contains(err.Error(), "özini öz içiga olgan") || !strings.Contains(err.Error(), ":3:") {
		t.Errorf("otladkadagi skript: %v", err)
	}
	if !strings.Contains(last, "{e error error: {n: 1, self: {") || !strings.Contains(last, `[error: "yöq", error: <undefined>]`) {
		t.Errorf("qiymatlar: %s", last)
	}
}

// Ifoda va şart töxtagan skriptni özgartirmaydi va u saqlagan tayyor funksiyani (masalan http.call) çaqirmaydi.
func TestDebug_EvalReadOnly(t *testing.T) {
	src := "m := {a: 1}\nl := [1, 2]\nsend := len\nz := 1\n"
	d := &traceDebugger{on: func(f DebugFrame) {
		if f.Line != 4 {
			return
		}
		for _, expr := range []string{`delete(m, "a")`, `(delete)(m, "a")`, `splice(l, 0, 1)`, `send(l)`} {
			if v, _, err := f.Eval(0, expr); err == nil {
				t.Errorf("%s rad etilmadi: %+v", expr, v)
			}
		}
		if v, _, err := f.Eval(0, "len(l) + m.a"); err != nil || v.Value != "3" {
			t.Errorf("qiymatlar özgargan: %+v %v", v, err)
		}
	}}
	if _, err := Run(testRegistry(t), src, ScriptContext{Debug: d}); err != nil {
		t.Fatal(err)
	}
}
