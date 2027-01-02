package businesslogic

// Veb-otladchik uçun skriptni asboblaş (B53, 2026-12-01; modullar, çaqiruvlar steki va qadam turlari - O67).
//
// Tengo VM'da töxtaş nuqtasi mexanizmi yöq, şuning uçun otladka rejimida skript matni bajarişdan OLDIN özgartiriladi
// (instrumentDebug, debuginstr.go): matnga `hit`, `enter`, `leave` çaqiruvlari öşa qatorning özida qöşiladi - qator raqamlari
// asl matn bilan bir xil qoladi. Çaqiruvlar shu yerdagi debugStack'ga keladi: u qaysi funksiya içida ekanimizni va
// har darajaning oxirgi qatori hamda özgaruvçilarini saqlaydi.
//
// Funksiya global'lari (movements, balances, query ...) özgaruvçilar röyxatiga ATAYLAB kirmaydi: ifoda hisoblaş (Eval) ular
// orqali bazaga yoki buferga yon taʼsir qilmasin. Asboblaş FAQAT otladka rejimida (Debug != nil); oddiy ijroda skript özgarmaydi.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/d5/tengo/v2"
	"github.com/d5/tengo/v2/parser"

	"github.com/Debetuz/irmoqdev/metadata"
)

// DebugTimeout - otladka rejimidagi skriptning eng uzun ijro vaqti (foydalanuvchi to'xtash nuqtasida o'ylaydi).
var DebugTimeout = 30 * time.Minute

// Otladka fayllari: asosiy skript nomi böş, modul va kengaytma nomi old qöşimça bilan.
const (
	DebugModulePrefix    = "module:"
	DebugExtensionPrefix = "extension:"
)

// DebugFile - otladka qilinadigan bitta matn.
type DebugFile struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Lines  []int  `json:"lines"` // töxtaş mumkin bölgan qatorlar (bayonot boşlanadigan)
}

// DebugFiles - skript (name bilan) va u ulagan modullar, modul içidagi import'lar bilan.
func DebugFiles(reg *metadata.SchemaRegistry, name, src string) []DebugFile {
	file := func(d *debugSource, src string) DebugFile {
		return DebugFile{Name: d.file, Source: src, Lines: d.lines()}
	}
	out := []DebugFile{file(instrumentDebug(name, src, nil, false, false), src)}
	for _, m := range debugModules(reg, src) {
		code := reg.Modules[m]
		out = append(out, file(instrumentDebug(DebugModulePrefix+m, code, nil, true, false), code))
	}
	return out
}

// debugModules - src bevosita yoki boşqa modul orqali ulagan sxema modullari, uçraş tartibida.
func debugModules(reg *metadata.SchemaRegistry, src string) []string {
	if reg == nil {
		return nil
	}
	var out []string
	for queue := []string{src}; len(queue) > 0; queue = queue[1:] {
		for _, im := range ModuleImports(queue[0]) {
			if code, ok := reg.Modules[im.Name]; ok && !slices.Contains(out, im.Name) {
				out = append(out, im.Name)
				queue = append(queue, code)
			}
		}
	}
	return out
}

// DebugVar - to'xtash paytidagi bitta o'zgaruvchi (yoki ifoda natijasi).
type DebugVar struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

// DebugCall - çaqiruvlar stekining bitta darajasi.
type DebugCall struct {
	File string `json:"file"`
	Func string `json:"func"` // böş - matnning özi, "func" - nomsiz funksiya
	Line int    `json:"line"`
}

// Debugger - otladka sessiyasi. Hit har bayonotdan oldin, skript goroutine'ida chaqiriladi va
// to'xtatish kerak bo'lsa bloklaydi; xato qaytarsa skript shu xato bilan to'xtaydi.
type Debugger interface {
	Hit(f DebugFrame) error
}

// DebugFrame - bayonot oldidagi holat. Stack, Vars va Eval skriptning JORIY holatini beradi: Hit tugagaç skript yurib
// ketadi, şuning uçun ular faqat Hit içida yoki skript tugagaç çaqiriladi. level: 0 - joriy funksiya, 1 - uni çaqirgan ...
type DebugFrame struct {
	File  string
	Line  int
	Depth int  // 1 - skript matnining özi
	ID    int  // funksiyaning şu çaqiruvi; skript matnining özida 0
	Site  int  // bayonotning fayldagi tartib raqami
	First bool // şu qatorga endi kelindi: funksiyaning undagi birinçi bayonoti yoki boşqa qatordan ötildi
	stack *debugStack
}

// Text - bayonot matni (faqat ölçovda; boşqasida böş).
func (f DebugFrame) Text() string {
	return f.stack.calls[len(f.stack.calls)-1].script.sites[f.Site].text
}

// Stack - joriy funksiyadan boşlab taşqariga.
func (f DebugFrame) Stack() []DebugCall {
	out := make([]DebugCall, 0, len(f.stack.calls))
	for i := len(f.stack.calls) - 1; i >= 0; i-- {
		c := f.stack.calls[i]
		out = append(out, DebugCall{File: c.script.file, Func: c.script.funcs[c.fn].name, Line: c.line})
	}
	return out
}

// Importing - modul matni `import(...)` paytida bajarilmoqda (funksiyalar eʼloni), uning funksiyasi çaqirilgani emas.
func (f DebugFrame) Importing() bool {
	return slices.ContainsFunc(f.stack.calls, func(c debugCall) bool { return c.fn == 0 && c.script.module })
}

// Vars - darajadagi özgaruvçilar, nom tartibida. Çaqirgan funksiyaniki - çaqiruv boşlanişidan oldingi holati.
func (f DebugFrame) Vars(level int) []DebugVar {
	out := []DebugVar{}
	for name, o := range f.values(level) {
		if !isScriptFunc(o) {
			out = append(out, debugVarOf(name, o))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Eval - ifodani darajadagi özgaruvçilar bilan hisoblaydi (funksiya global'lari yöq).
func (f DebugFrame) Eval(level int, expr string) (v DebugVar, truthy bool, err error) {
	return debugEval(expr, f.values(level))
}

func (f DebugFrame) values(level int) map[string]tengo.Object {
	i := len(f.stack.calls) - 1 - level
	if level < 0 || i < 0 {
		return nil
	}
	c := f.stack.calls[i]
	out := make(map[string]tengo.Object, len(c.vals))
	for i, o := range c.vals {
		out[c.names[i]] = o
	}
	return out
}

type debugCall struct {
	script *debugSource
	fn, id int
	line   int
	names  []string
	vals   []tengo.Object
	tail   bool // `return f(...)` özini özi: keyingi çaqiruv shu darajaning örnini oladi
}

// debugStack - bitta skript ijrosidagi çaqiruvlar.
type debugStack struct {
	d     Debugger
	calls []debugCall
	last  int
}

// attrs - asboblangan matn çaqiradigan funksiyalar.
func (st *debugStack) attrs(s *debugSource) map[string]tengo.Object {
	index := func(args []tengo.Object) int {
		if len(args) > 0 {
			if i, ok := args[0].(*tengo.Int); ok {
				return int(i.Value)
			}
		}
		return 0
	}
	fn := func(f func(args []tengo.Object) (tengo.Object, error)) tengo.Object {
		return &tengo.UserFunction{Value: func(args ...tengo.Object) (tengo.Object, error) { return f(args) }}
	}
	return map[string]tengo.Object{
		"hit": fn(func(args []tengo.Object) (tengo.Object, error) {
			return tengo.UndefinedValue, st.hit(s, index(args), args[1:])
		}),
		"enter": fn(func(args []tengo.Object) (tengo.Object, error) {
			st.enter(s, index(args))
			return tengo.UndefinedValue, nil
		}),
		"tail": fn(func(args []tengo.Object) (tengo.Object, error) {
			st.calls[len(st.calls)-1].tail = true
			if len(args) == 0 {
				return tengo.UndefinedValue, nil
			}
			return args[0], nil
		}),
		"end": fn(func([]tengo.Object) (tengo.Object, error) {
			if m, ok := st.d.(Meter); ok {
				m.End()
			}
			return tengo.UndefinedValue, nil
		}),
		"leave": fn(func(args []tengo.Object) (tengo.Object, error) {
			if len(st.calls) > 1 {
				st.calls = st.calls[:len(st.calls)-1]
				if m, ok := st.d.(Meter); ok {
					top := st.calls[len(st.calls)-1]
					m.Resume(top.script.file, top.line)
				}
			}
			if len(args) == 0 {
				return tengo.UndefinedValue, nil
			}
			return args[0], nil
		}),
	}
}

func (st *debugStack) enter(s *debugSource, fn int) {
	st.last++
	c := debugCall{script: s, fn: fn, id: st.last, line: s.funcs[fn].line}
	if top := len(st.calls) - 1; st.calls[top].tail && st.calls[top].script == s && st.calls[top].fn == fn {
		st.calls[top] = c
		return
	}
	st.calls = append(st.calls, c)
}

func (st *debugStack) hit(s *debugSource, at int, vals []tengo.Object) error {
	site, top := s.sites[at], len(st.calls)-1
	for ; top > 0 && (st.calls[top].script != s || st.calls[top].fn != site.fn); top-- { // `tail` dan keyin boşqa funksiya çaqirilgan
	}
	st.calls = st.calls[:top+1]
	c := &st.calls[top]
	first := site.first || c.line != site.line // `a } else { b`: b qatorda birinçi emas, lekin a bajarilmagan
	c.line, c.names, c.vals, c.tail = site.line, site.names, vals, false
	return st.d.Hit(DebugFrame{File: s.file, Line: site.line, Depth: top + 1, ID: c.id, Site: at, First: first, stack: st})
}

func isScriptFunc(o tengo.Object) bool {
	_, ok := o.(*tengo.CompiledFunction)
	return ok
}

const (
	debugValueMax = 2000 // ko'rsatiladigan qiymatning eng uzun matni
	debugDepthMax = 8
)

func debugVarOf(name string, o tengo.Object) DebugVar {
	var b strings.Builder
	debugText(&b, o, 0)
	v := b.String()
	if len(v) > debugValueMax {
		v = strings.ToValidUTF8(v[:debugValueMax], "") + "…"
	}
	return DebugVar{Name: name, Type: o.TypeName(), Value: v}
}

// debugText - qiymat matni: kalitlar tartibli, katta va özini özi saqlaydigan qiymat çegarada kesiladi.
func debugText(b *strings.Builder, o tengo.Object, depth int) {
	if b.Len() > debugValueMax {
		return
	}
	list := func(vals []tengo.Object) {
		b.WriteByte('[')
		for i, v := range vals {
			if i > 0 {
				b.WriteString(", ")
			}
			if b.Len() > debugValueMax {
				break
			}
			debugText(b, v, depth+1)
		}
		b.WriteByte(']')
	}
	table := func(m map[string]tengo.Object) {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteString(", ")
			}
			if b.Len() > debugValueMax {
				break
			}
			b.WriteString(k + ": ")
			debugText(b, m[k], depth+1)
		}
		b.WriteByte('}')
	}
	switch x := o.(type) {
	case *tengo.Array, *tengo.ImmutableArray, *tengo.Map, *tengo.ImmutableMap, *constantsMap, *tengo.Error:
		if depth >= debugDepthMax {
			b.WriteString("…")
			return
		}
		switch x := x.(type) {
		case *tengo.Array:
			list(x.Value)
		case *tengo.ImmutableArray:
			list(x.Value)
		case *tengo.Map:
			table(x.Value)
		case *tengo.ImmutableMap:
			if name, ok := x.Value["__module_name__"].(*tengo.String); ok { // import("text") kabi tayyor modul
				b.WriteString("<" + name.Value + ">")
				return
			}
			table(x.Value)
		case *constantsMap:
			table(x.Value)
		case *tengo.Error: // String() özini özi saqlaydigan qiymatda çeksiz aylanadi va serverni yiqitadi
			b.WriteString("error")
			if x.Value != nil {
				b.WriteString(": ")
				debugText(b, x.Value, depth+1)
			}
		}
	default:
		b.WriteString(o.String())
	}
}

// debugChanges - argumentini özgartiradigan tayyor funksiyalar.
var debugChanges = map[string]bool{"delete": true, "splice": true}

var errDebugChange = errors.New("ifoda skript qiymatini özgartirmaydi: delete va splice işlamaydi")

var errDebugCall = errors.New("ifodada skript funksiyasi çaqirilmaydi: özgaruvçilar, amallar va qiymatlarning metodlari mumkin")

// debugEval - ifodani to'xtash holatidagi o'zgaruvchilar bilan alohida, qisqa skriptda hisoblaydi. Skript funksiyasi öz
// skriptining konstantalariga bog'langan, boşqa skriptda u notöğri işlaydi - şuning uçun çaqirilmaydi.
func debugEval(expr string, vars map[string]tengo.Object) (DebugVar, bool, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return DebugVar{}, false, fmt.Errorf("ifoda bo'sh")
	}
	const open = "__irmoq_r := ("
	src := open + expr + ")"
	f, file, err := parseTengo(src)
	if err != nil {
		return DebugVar{}, false, fmt.Errorf("ifoda tuşunarsiz: %w", err)
	}
	one := false
	if as, ok := f.Stmts[0].(*parser.AssignStmt); ok && len(f.Stmts) == 1 && len(as.RHS) == 1 {
		p, ok := as.RHS[0].(*parser.ParenExpr)
		one = ok && file.Offset(p.RParen) == len(src)-1
	}
	if !one {
		return DebugVar{}, false, fmt.Errorf("faqat bitta ifoda yoziladi")
	}
	var ins insertions
	walkTengo(f, func(n parser.Node) {
		c, ok := n.(*parser.CallExpr)
		if !ok {
			return
		}
		if id, ok := c.Func.(*parser.Ident); ok {
			if vars[id.Name] != nil { // skript funksiyasi yoki `send := http.call`: ifoda taşqariga sörov yubormasin
				err = errDebugCall
			} else if debugChanges[id.Name] {
				err = errDebugChange
			}
			return
		}
		ins.add(file.Offset(c.Func.Pos()), debugRef("")+"callable(")
		ins.add(file.Offset(c.Func.End()), ")")
	})
	if err != nil {
		return DebugVar{}, false, err
	}
	s, mm := prepareModules(nil, ins.apply(src), safeSource)
	mm.AddBuiltinModule(debugModule, map[string]tengo.Object{
		"callable": &tengo.UserFunction{Name: "callable", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 || isScriptFunc(args[0]) {
				return nil, errDebugCall
			}
			if b, ok := args[0].(*tengo.BuiltinFunction); ok && debugChanges[b.Name] {
				return nil, errDebugChange
			}
			return args[0], nil
		}},
	})
	for n, o := range vars {
		if isScriptFunc(o) {
			continue
		}
		if err := s.Add(n, o); err != nil {
			return DebugVar{}, false, err
		}
	}
	if _, ok := vars["decimal"]; !ok {
		if err := s.Add("decimal", guarded(NewDecimalConstructor())); err != nil {
			return DebugVar{}, false, err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c, err := (&script{Script: s}).RunContext(ctx)
	if err != nil {
		return DebugVar{}, false, err
	}
	o := c.Get("__irmoq_r").Object()
	return debugVarOf(expr, o), !o.IsFalsy(), nil
}

// prepareDebug - otladka rejimida skript va u ulagan modullarni asboblaydi; ijro vaqti chegarasini qaytaradi. file -
// otladkadagi nomi (DebugFile.Name), globals - skriptga taşqaridan beriladigan, körsatiladigan maʼlumot nomlari.
func prepareDebug(reg *metadata.SchemaRegistry, file, src string, globals []string, d Debugger) (*script, time.Duration) {
	if d == nil {
		return newScript(reg, src), ScriptTimeout
	}
	_, meter := d.(Meter)
	main := instrumentDebug(file, src, globals, false, meter)
	edits := map[string][]sourceEdit{}
	ready := func(text string) string { return rewriteSafe(text).text } // keşsiz: asboblangan matn har safar boşqa
	s, mm := prepareModules(reg, main.text, ready)
	edits[mainScriptFile] = append([]sourceEdit{{main.text, rewriteSafe(main.text).ins}}, main.edits...)
	st := &debugStack{d: d, calls: []debugCall{{script: main}}}
	mm.AddBuiltinModule(debugModule+file, st.attrs(main))
	for _, name := range debugModules(reg, src) {
		m := instrumentDebug(DebugModulePrefix+name, reg.Modules[name], nil, true, meter)
		safe := rewriteSafe(m.text)
		edits[name] = append([]sourceEdit{{m.text, safe.ins}}, m.edits...)
		mm.AddSourceModule(name, []byte(safe.text))
		mm.AddBuiltinModule(debugModule+m.file, st.attrs(m))
	}
	return &script{Script: s, src: src, reg: reg, edits: func(file string) []sourceEdit { return edits[file] }}, DebugTimeout
}
