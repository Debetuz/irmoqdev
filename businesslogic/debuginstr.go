package businesslogic

import (
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/d5/tengo/v2/parser"
	"github.com/d5/tengo/v2/token"
)

// Otladka uçun matnni asboblaş (debug.go). D - `import("__irmoq_dbg:<fayl>")`, modullar global'larni körmagani uçun:
//
//		func(x) { return x * 2 }   ->   func(x) { D.enter(1);D.hit(4, x); return D.leave( x * 2) }
//
//	  - hit(joy, qiymatlar...): har bayonotdan oldin; joy raqami böyiça qator va özgaruvçi nomlari debugSource.sites da;
//	  - enter(funksiya) / leave([natija]): funksiya boşi va oxiri (modul matni ham funksiya: import paytida bajariladi);
//	  - tail(): `return f(...)` da f - şu funksiyaning özi. VM bunday çaqiruvda yangi daraja oçmaydi, natijani
//	    `leave(...)` ga öraş esa oçtirardi: uzun rekursiya faqat otladkada yiqilardi.
const debugModule = "__irmoq_dbg:"

// debugVarsMax - bitta hit'ga beriladigan özgaruvçilar: Tengo çaqiruvida 255 ta argument, funksiyada 255 ta taşqi nom mumkin.
const debugVarsMax = 200

func debugRef(file string) string { return "import(" + strconv.Quote(debugModule+file) + ")." }

type debugSite struct {
	line, fn int
	first    bool // qatorda şu funksiyaning birinçi bayonoti
	names    []string
	text     string // ölçov hisoboti uçun bayonot matni
}

type debugFunc struct {
	name string
	line int
}

// debugSource - asboblangan matn. funcs[0] - matnning özi.
type debugSource struct {
	file   string
	text   string
	module bool
	meter  bool // ölçov: özgaruvçilar uzatilmaydi
	sites  []debugSite
	funcs  []debugFunc
	edits  []sourceEdit // text asl matndan qanday yasalgan
}

func (d *debugSource) lines() []int {
	out := make([]int, 0, len(d.sites))
	for _, s := range d.sites {
		out = append(out, s.line)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// insertions - matnga qöşiladigan bölaklar; bir joydagilar qöşilgan tartibida turadi.
type insertions []struct {
	at   int
	text string
}

func (in *insertions) add(at int, text string) {
	*in = append(*in, struct {
		at   int
		text string
	}{at, text})
}

func (in insertions) apply(src string) string {
	sort.SliceStable(in, func(i, j int) bool { return in[i].at < in[j].at })
	var b strings.Builder
	last := 0
	for _, x := range in {
		b.WriteString(src[last:x.at])
		b.WriteString(x.text)
		last = x.at
	}
	b.WriteString(src[last:])
	return b.String()
}

// instrumentDebug - globals: skriptga taşqaridan beriladigan, körsatiladigan maʼlumot nomlari. Tahlil bölmaydigan matn
// özgarmaydi (kompilyator aniq xato beradi). CRLF - LF ga: kökuv nişonli qator içida CR bölsa, parser joylarni suradi.
func instrumentDebug(file, src string, globals []string, module, meter bool) *debugSource {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	d := &debugSource{file: file, text: src, module: module, meter: meter, funcs: []debugFunc{{line: 1}}}
	f, sf, err := parseTengo(src)
	if err != nil {
		return d
	}
	in := &instrumenter{debugSource: d, src: src, sf: sf, ref: debugRef(file)}
	in.push()
	for _, g := range globals {
		in.declare(g)
	}
	if module {
		at := 0
		if strings.HasPrefix(src, "\ufeff") { // BOM faqat matn boşida ruxsat etilgan
			at = len("\ufeff")
		}
		in.ins.add(at, in.ref+"enter(0);")
	}
	in.stmts(f.Stmts)
	if module {
		in.ins.add(len(src), "\n"+in.ref+"leave()")
	} else if meter {
		in.ins.add(len(src), "\n"+in.ref+"end()")
	}
	if out := in.ins.apply(src); parsesTengo(out) {
		d.text = out
		ins := make([]safeIns, len(in.ins))
		for i, x := range in.ins {
			ins[i] = safeIns{x.at, len(x.text)}
		}
		d.edits = []sourceEdit{{src, ins}}
	} else {
		d.sites, d.funcs = nil, d.funcs[:1]
	}
	return d
}

func parsesTengo(src string) bool {
	_, _, err := parseTengo(src)
	return err == nil
}

type instrumenter struct {
	*debugSource
	src    string
	sf     *parser.SourceFile
	ref    string
	ins    insertions
	scopes [][]string
	fn     int
	name   string // keyingi funksiya literali qaysi nomga beriladi
	self   string // joriy funksiya berilgan özgaruvçi (rekursiya uçun)
	base   int    // joriy funksiyaning birinçi doirasi
}

func (in *instrumenter) push() { in.scopes = append(in.scopes, nil) }
func (in *instrumenter) pop()  { in.scopes = in.scopes[:len(in.scopes)-1] }

func (in *instrumenter) declare(name string) {
	if name == "" || name == "_" {
		return
	}
	top := len(in.scopes) - 1
	if !slices.Contains(in.scopes[top], name) {
		in.scopes[top] = append(in.scopes[top], name)
	}
}

// visible - shu nuqtada ko'rinadigan nomlar (ichki doira tashqisini yopadi; nom bir marta).
func (in *instrumenter) visible() []string {
	seen := map[string]bool{}
	var out []string
	for i := len(in.scopes) - 1; i >= 0; i-- {
		for _, n := range in.scopes[i] {
			if !seen[n] && len(out) < debugVarsMax {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

func (in *instrumenter) line(p parser.Pos) int { return in.sf.Position(p).Line }

func (in *instrumenter) hit(s parser.Stmt) {
	pos := s.Pos()
	if e, ok := s.(*parser.ExprStmt); ok {
		pos = startPos(e.Expr)
	}
	var names []string
	if !in.meter {
		names = in.visible()
	}
	text := in.ref + "hit(" + strconv.Itoa(len(in.sites))
	for _, n := range names {
		text += ", " + n
	}
	line := in.line(pos)
	same := slices.ContainsFunc(in.sites, func(s debugSite) bool { return s.line == line && s.fn == in.fn })
	site := debugSite{line: line, fn: in.fn, first: !same, names: names}
	if in.meter {
		site.text = in.statementText(s, pos)
	}
	in.sites = append(in.sites, site)
	in.ins.add(in.sf.Offset(pos), text+"); ")
}

// statementText - hisobotdagi bayonot matni: oddiy bayonot bir qatorga yiğiladi (köp qatorli sörov ham), blokli
// (if, for) va funksiya eʼloni uçun birinçi qatori.
func (in *instrumenter) statementText(s parser.Stmt, pos parser.Pos) string {
	from := in.sf.Offset(pos)
	to := len(in.src)
	switch x := s.(type) {
	case *parser.AssignStmt:
		to = in.end(x.RHS[len(x.RHS)-1])
	case *parser.ExprStmt:
		to = in.end(x.Expr)
	case *parser.ReturnStmt, *parser.IncDecStmt, *parser.ExportStmt, *parser.BranchStmt:
		to = in.sf.Offset(x.End())
	}
	text := in.src[from:max(from, min(to, len(in.src)))]
	if to == len(in.src) || strings.Contains(text, "func(") {
		text, _, _ = strings.Cut(in.src[from:], "\n")
	}
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > profileText {
		text = string(r[:profileText]) + "…"
	}
	return text
}

// profileText - hisobotdagi bayonot matnining eng uzuni.
const profileText = 200

func (in *instrumenter) stmts(list []parser.Stmt) {
	for _, s := range list {
		if _, empty := s.(*parser.EmptyStmt); empty {
			continue
		}
		in.hit(s)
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
		for i, e := range s.RHS {
			if i >= len(s.LHS) {
				in.expr(e)
				continue
			}
			in.name = s.LHS[i].String()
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
		at := in.sf.Offset(s.ReturnPos)
		switch {
		case in.fn == 0: // funksiyadan taşqarida: kompilyator xatosi
		case s.Result == nil:
			in.ins.add(at, in.ref+"leave();")
		case in.selfCall(s.Result) != nil:
			// Belgi argumentlardan KEYIN qöyiladi: `return f(f(n))` da içki çaqiruv oddiy, u şu darajaning örnini olmaydi.
			if args := in.selfCall(s.Result).Args; len(args) > 0 {
				last := args[len(args)-1]
				in.ins.add(in.sf.Offset(startPos(last)), in.ref+"tail(")
				in.expr(s.Result)
				in.ins.add(in.end(last), ")")
			} else {
				in.ins.add(at, in.ref+"tail();")
				in.expr(s.Result)
			}
		default:
			in.result(at+len("return"), s.Result)
		}
	case *parser.ExportStmt:
		if in.module && in.fn == 0 {
			in.result(in.sf.Offset(s.ExportPos)+len("export"), s.Result)
		} else {
			in.expr(s.Result)
		}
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
			in.stmt(s.Else)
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

// result - `return e` yoki `export e` natijasini leave(...) ga öraydi; at - kalit söz tugagan joy.
func (in *instrumenter) result(at int, e parser.Expr) {
	in.ins.add(at, " "+in.ref+"leave(")
	in.expr(e)
	in.ins.add(in.end(e), ")")
}

var importTextRe = regexp.MustCompile("^import\\s*\\(\\s*(\"(\\\\.|[^\"\\\\])*\"|`[^`]*`)\\s*\\)")

// end - ifodaning oxiri. import(...) ning End() i boşliqlarni, xom satrniki esa undagi CR ni hisobga olmaydi.
func (in *instrumenter) end(e parser.Expr) int {
	last := e
	for {
		switch x := last.(type) {
		case *parser.BinaryExpr:
			last = x.RHS
			continue
		case *parser.UnaryExpr:
			last = x.Expr
			continue
		case *parser.CondExpr:
			last = x.False
			continue
		case *parser.ImportExpr:
			at := in.sf.Offset(x.TokenPos)
			return at + len(importTextRe.FindString(in.src[at:]))
		case *parser.StringLit:
			if at := in.sf.Offset(x.ValuePos); in.src[at] == '`' {
				return at + strings.IndexByte(in.src[at+1:], '`') + 2
			}
		}
		return in.sf.Offset(e.End())
	}
}

// selfCall - `f(...)` yoki `(f(...))`, f - şu funksiya berilgan nom va u içkarida qayta eʼlon qilinmagan; boşqasida nil.
func (in *instrumenter) selfCall(e parser.Expr) *parser.CallExpr {
	for {
		p, ok := e.(*parser.ParenExpr)
		if !ok {
			break
		}
		e = p.Expr
	}
	c, ok := e.(*parser.CallExpr)
	if !ok {
		return nil
	}
	id, ok := c.Func.(*parser.Ident)
	if !ok || id.Name != in.self || slices.ContainsFunc(in.scopes[in.base:], func(names []string) bool { return slices.Contains(names, id.Name) }) {
		return nil
	}
	return c
}

func (in *instrumenter) expr(e parser.Expr) {
	name := in.name
	in.name = ""
	switch e := e.(type) {
	case nil:
	case *parser.FuncLit:
		in.funcLit(name, e)
	case *parser.ArrayLit:
		for _, x := range e.Elements {
			in.expr(x)
		}
	case *parser.MapLit:
		for _, x := range e.Elements {
			in.name = "." + x.Key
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

func (in *instrumenter) funcLit(name string, e *parser.FuncLit) {
	if e.Body == nil {
		return
	}
	fn, self, base := in.fn, in.self, in.base
	in.fn, in.self, in.base = len(in.funcs), name, len(in.scopes)
	if name = strings.TrimPrefix(name, "."); name == "" {
		name = "func"
	}
	in.funcs = append(in.funcs, debugFunc{name: name, line: in.line(e.Body.LBrace)})
	in.push()
	if e.Type != nil && e.Type.Params != nil {
		for _, p := range e.Type.Params.List {
			in.declare(p.Name)
		}
	}
	in.ins.add(in.sf.Offset(e.Body.LBrace)+1, " "+in.ref+"enter("+strconv.Itoa(in.fn)+");")
	in.stmts(e.Body.Stmts)
	in.ins.add(in.sf.Offset(e.Body.RBrace), ";"+in.ref+"leave()")
	in.pop()
	in.fn, in.self, in.base = fn, self, base
}
