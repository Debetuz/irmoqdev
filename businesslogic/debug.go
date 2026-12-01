package businesslogic

// Veb-otladchik uchun skriptni asboblash (B53, 2026-12-01).
//
// Tengo VM'da to'xtash nuqtasi mexanizmi yo'q, shuning uchun otladka rejimida skript
// matni bajarishdan OLDIN o'zgartiriladi: har bayonot oldiga (o'sha qatorning o'zida,
// yangi qator qo'shmasdan - xato va to'xtash qatorlari asl matn bilan bir xil qoladi)
// `__irmoq_dbg(QATOR, {"x": x, ...})` chaqiruvi qo'yiladi. Lug'atga shu nuqtada
// ko'rinadigan o'zgaruvchilar kiradi: skriptning o'zi e'lon qilganlari (`:=`, funksiya
// parametrlari, `for k, v in ...`) va ma'lumot global'lari (header, tabel qismlari,
// params ...). Funksiya global'lari (movements, balances, query ...) ATAYLAB kirmaydi:
// ifoda hisoblash (Eval) ular orqali bazaga yoki buferga yon ta'sir qila olmasin.
//
// Asboblash FAQAT otladka rejimida (ScriptContext.Debug != nil) qo'llanadi; oddiy
// o'tkazishda skript o'zgarmaydi. Modullar (`import(...)`) asboblanmaydi.

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/d5/tengo/v2"
	"github.com/d5/tengo/v2/parser"
	"github.com/d5/tengo/v2/token"

	"github.com/Debetuz/irmoqdev/metadata"
)

// DebugTimeout - otladka rejimidagi skriptning eng uzun ijro vaqti (foydalanuvchi to'xtash nuqtasida o'ylaydi).
var DebugTimeout = 30 * time.Minute

// DebugVar - to'xtash paytidagi bitta o'zgaruvchi (yoki ifoda natijasi).
type DebugVar struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

// DebugFrame - bayonot oldidagi holat.
type DebugFrame struct {
	Line int
	Vars []DebugVar
	// Eval - shu holatda ifodani hisoblaydi (o'zgaruvchilar ko'rinadi, funksiya global'lari yo'q).
	Eval func(expr string) (v DebugVar, truthy bool, err error)
}

// Debugger - otladka sessiyasi. Hit har bayonotdan oldin, skript goroutine'ida chaqiriladi va
// to'xtatish kerak bo'lsa bloklaydi; xato qaytarsa skript shu xato bilan to'xtaydi.
type Debugger interface {
	Hit(f DebugFrame) error
}

const debugFn = "__irmoq_dbg"

// debugDataGlobals - o'zgaruvchilar ro'yxatida ko'rsatiladigan ma'lumot global'lari.
var debugDataGlobals = []string{"header", "params", "source", "input", "constants", "prefetch", "document_id", "period", "operative"}

// InstrumentDebug - skript matniga otladka chaqiruvlarini qo'shadi (qarang fayl boshi).
// globals - skriptga tashqaridan beriladigan, ko'rsatiladigan ma'lumot nomlari.
// Matn tahlil qilinmasa, o'zgarishsiz qaytariladi (kompilyator aniq xato beradi).
func InstrumentDebug(src string, globals []string) string {
	fs := parser.NewFileSet()
	file := fs.AddFile("main", -1, len(src))
	p := parser.NewParser(file, []byte(src), nil)
	f, err := p.ParseFile()
	if err != nil {
		return src
	}
	in := &instrumenter{file: file}
	in.push()
	for _, g := range globals {
		in.declare(g)
	}
	in.stmts(f.Stmts)
	sort.SliceStable(in.ins, func(i, j int) bool { return in.ins[i].off > in.ins[j].off })
	out := src
	for _, x := range in.ins {
		out = out[:x.off] + x.text + out[x.off:]
	}
	return out
}

type insertion struct {
	off  int
	text string
}

type instrumenter struct {
	file   *parser.SourceFile
	scopes [][]string
	ins    []insertion
}

func (in *instrumenter) push() { in.scopes = append(in.scopes, nil) }
func (in *instrumenter) pop()  { in.scopes = in.scopes[:len(in.scopes)-1] }

func (in *instrumenter) declare(name string) {
	if name == "" || name == "_" {
		return
	}
	top := len(in.scopes) - 1
	for _, n := range in.scopes[top] {
		if n == name {
			return
		}
	}
	in.scopes[top] = append(in.scopes[top], name)
}

// visible - shu nuqtada ko'rinadigan nomlar (ichki doira tashqisini yopadi; nom bir marta).
func (in *instrumenter) visible() []string {
	seen := map[string]bool{}
	var out []string
	for i := len(in.scopes) - 1; i >= 0; i-- {
		for _, n := range in.scopes[i] {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	sort.Strings(out)
	return out
}

func (in *instrumenter) hook(pos parser.Pos) {
	if !pos.IsValid() {
		return
	}
	line := in.file.Position(pos).Line
	var b strings.Builder
	b.WriteString(debugFn + "(" + strconv.Itoa(line) + ", {")
	for i, n := range in.visible() {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(strconv.Quote(n) + ": " + n)
	}
	b.WriteString("}); ")
	in.ins = append(in.ins, insertion{off: in.file.Offset(pos), text: b.String()})
}

func (in *instrumenter) stmts(list []parser.Stmt) {
	for _, s := range list {
		if _, empty := s.(*parser.EmptyStmt); empty {
			continue
		}
		in.hook(s.Pos())
		in.stmt(s)
	}
}

func (in *instrumenter) block(b *parser.BlockStmt) {
	if b == nil {
		return
	}
	in.push()
	in.stmts(b.Stmts)
	in.pop()
}

// stmt - ichki bloklar va ifodalardagi funksiyalarni aylanadi, e'lonlarni qayd etadi.
func (in *instrumenter) stmt(s parser.Stmt) {
	switch s := s.(type) {
	case *parser.AssignStmt:
		for _, e := range s.RHS {
			in.expr(e)
		}
		for _, e := range s.LHS {
			if id, ok := e.(*parser.Ident); ok && s.Token == token.Define {
				in.declare(id.Name)
			} else {
				in.expr(e)
			}
		}
	case *parser.ExprStmt:
		in.expr(s.Expr)
	case *parser.ReturnStmt:
		in.expr(s.Result)
	case *parser.ExportStmt:
		in.expr(s.Result)
	case *parser.IncDecStmt:
		in.expr(s.Expr)
	case *parser.BlockStmt:
		in.block(s)
	case *parser.IfStmt:
		in.push()
		if s.Init != nil {
			in.stmt(s.Init)
		}
		in.expr(s.Cond)
		in.block(s.Body)
		if s.Else != nil {
			if b, ok := s.Else.(*parser.BlockStmt); ok {
				in.block(b)
			} else {
				in.stmt(s.Else) // else if
			}
		}
		in.pop()
	case *parser.ForStmt:
		in.push()
		if s.Init != nil {
			in.stmt(s.Init)
		}
		in.expr(s.Cond)
		if s.Post != nil {
			in.stmt(s.Post)
		}
		in.block(s.Body)
		in.pop()
	case *parser.ForInStmt:
		in.expr(s.Iterable)
		in.push()
		if s.Key != nil {
			in.declare(s.Key.Name)
		}
		if s.Value != nil {
			in.declare(s.Value.Name)
		}
		in.block(s.Body)
		in.pop()
	}
}

func (in *instrumenter) expr(e parser.Expr) {
	switch e := e.(type) {
	case nil:
	case *parser.FuncLit:
		in.push()
		if e.Type != nil && e.Type.Params != nil {
			for _, p := range e.Type.Params.List {
				in.declare(p.Name)
			}
		}
		if e.Body != nil {
			in.stmts(e.Body.Stmts)
		}
		in.pop()
	case *parser.ArrayLit:
		for _, x := range e.Elements {
			in.expr(x)
		}
	case *parser.MapLit:
		for _, x := range e.Elements {
			in.expr(x.Value)
		}
	case *parser.BinaryExpr:
		in.expr(e.LHS)
		in.expr(e.RHS)
	case *parser.CallExpr:
		in.expr(e.Func)
		for _, a := range e.Args {
			in.expr(a)
		}
	case *parser.CondExpr:
		in.expr(e.Cond)
		in.expr(e.True)
		in.expr(e.False)
	case *parser.ErrorExpr:
		in.expr(e.Expr)
	case *parser.ImmutableExpr:
		in.expr(e.Expr)
	case *parser.IndexExpr:
		in.expr(e.Expr)
		in.expr(e.Index)
	case *parser.ParenExpr:
		in.expr(e.Expr)
	case *parser.SelectorExpr:
		in.expr(e.Expr)
	case *parser.SliceExpr:
		in.expr(e.Expr)
		in.expr(e.Low)
		in.expr(e.High)
	case *parser.UnaryExpr:
		in.expr(e.Expr)
	}
}

// debugValueMax - ko'rsatiladigan qiymatning eng uzun matni.
const debugValueMax = 2000

func debugVarOf(name string, o tengo.Object) DebugVar {
	v := o.String()
	if len(v) > debugValueMax {
		v = v[:debugValueMax] + "…"
	}
	return DebugVar{Name: name, Type: o.TypeName(), Value: v}
}

// debugHookFunc - `__irmoq_dbg(line, vars)` ni Debugger.Hit ga ulaydi.
func debugHookFunc(d Debugger) *tengo.UserFunction {
	return &tengo.UserFunction{Name: debugFn, Value: func(args ...tengo.Object) (tengo.Object, error) {
		if len(args) != 2 {
			return tengo.UndefinedValue, nil
		}
		line, _ := args[0].(*tengo.Int)
		m, _ := args[1].(*tengo.Map)
		if line == nil || m == nil {
			return tengo.UndefinedValue, nil
		}
		names := make([]string, 0, len(m.Value))
		for n := range m.Value {
			names = append(names, n)
		}
		sort.Strings(names)
		vars := make([]DebugVar, len(names))
		for i, n := range names {
			vars[i] = debugVarOf(n, m.Value[n])
		}
		objs := m.Value
		f := DebugFrame{Line: int(line.Value), Vars: vars, Eval: func(expr string) (DebugVar, bool, error) {
			return debugEval(expr, objs)
		}}
		if err := d.Hit(f); err != nil {
			return nil, err
		}
		return tengo.UndefinedValue, nil
	}}
}

// debugEval - ifodani to'xtash holatidagi o'zgaruvchilar bilan alohida, qisqa skriptda hisoblaydi.
func debugEval(expr string, vars map[string]tengo.Object) (DebugVar, bool, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return DebugVar{}, false, fmt.Errorf("ifoda bo'sh")
	}
	if strings.ContainsAny(expr, "\n;") {
		return DebugVar{}, false, fmt.Errorf("faqat bitta ifoda (qator ko'chirish va ';' mumkin emas)")
	}
	s := tengo.NewScript([]byte("__irmoq_r := (" + expr + ")"))
	for n, o := range vars {
		if err := s.Add(n, o); err != nil {
			return DebugVar{}, false, err
		}
	}
	if _, ok := vars["decimal"]; !ok {
		if err := s.Add("decimal", NewDecimalConstructor()); err != nil {
			return DebugVar{}, false, err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c, err := s.RunContext(ctx)
	if err != nil {
		return DebugVar{}, false, err
	}
	o := c.Get("__irmoq_r").Object()
	return debugVarOf(expr, o), !o.IsFalsy(), nil
}

// prepareDebug - otladka rejimida skriptni asboblaydi va hook'ni qo'shadi; ijro vaqti chegarasini qaytaradi.
func prepareDebug(reg *metadata.SchemaRegistry, src string, globals []string, d Debugger) (*tengo.Script, time.Duration, error) {
	if d == nil {
		return newScript(reg, src), ScriptTimeout, nil
	}
	s := newScript(reg, InstrumentDebug(src, globals))
	if err := s.Add(debugFn, debugHookFunc(d)); err != nil {
		return nil, 0, err
	}
	return s, DebugTimeout, nil
}
