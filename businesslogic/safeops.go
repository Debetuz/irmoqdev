package businesslogic

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/d5/tengo/v2"
	"github.com/d5/tengo/v2/parser"
	"github.com/d5/tengo/v2/token"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Tengo'ning özida hal bölmaydigan narsalar (2026-12-27 sinovi, C-F31, C-F32 va C-F33). Skript işga tuşişidan oldin matnning
// şu joylari almaştiriladi; qatorlar surilmaydi, `irmoq check` esa asl matnni tekşiradi:
//
//   - `a / b`, `a % b`, `/=`, `%=`: butun sonni nolga böliş VM içida Go panic bölib, xabar qatorsiz çiqardi, kasr son
//     esa jim cheksizlik (+Inf) berardi. Endi böluvçi oldindan tekşiriladi - xatoda qator bor.
//   - `int(x)` va `format(...)`: Tengo'nikilar Decimal'ni tanimaydi (int - undefined, `%.2f` - "%!f(...)").
//   - `string(x)`, `copy(x)`, `format(...)` va `"matn" + x`: özini öz içiga olgan qiymatda dastur yopilardi (selfref.go).
//   - `a == b`, `a != b`: Tengo faqat çap tomonning Equals'ini çaqiradi, int va string esa Decimal'ni tanimaydi -
//     `5 == decimal("5")` jim false edi, teskari tartibda true. Endi ikkala tartib bir xil, röyxat va lug'at içida ham (O61).
//
// Modullar global'larni körmagani uçun bular `import(safeModule)` orqali çaqiriladi.
const safeModule = "__irmoq"

const (
	safeRefOpen = `import("` + safeModule + `").`
	safeCacheN  = 1024
)

// script - tayyorlangan skript, asl matni va sxemasi bilan (xato izohi va konstantalar uçun).
type script struct {
	*tengo.Script
	src string
	reg *metadata.SchemaRegistry
	// edits - otladkada bajariladigan matn asl matndan qanday yasalgan: fayl uçun qadamlar, oxirgisi birinçi. nil - oddiy ijro (safeEdits).
	edits func(file string) []sourceEdit
}

// RunContext - tengo.Script'niki, lekin kompilyator panic'i xato bölib qaytadi.
func (s *script) RunContext(ctx context.Context) (*tengo.Compiled, error) {
	c, err := compileScript(s.Script, s.src)
	if err != nil {
		return nil, err
	}
	return c, c.RunContext(ctx)
}

// compileScript - `for a, b, c in x` ni Tengo parseri ötkazib yuboradi, kompilyatori esa unda panic beradi.
func compileScript(s *tengo.Script, src string) (c *tengo.Compiled, err error) {
	defer func() {
		if p := recover(); p != nil {
			c, err = nil, fmt.Errorf("skript kompilyatsiya qilinmadi: %v", p)
			if l := badLoop(src); l != nil {
				err = fmt.Errorf("%d-qator: %s", l.Line, l.Message)
			}
		}
	}()
	return s.Compile()
}

// badLoop - uç va undan köp nomli `for ... in` (joyi bilan); yöq bölsa nil.
func badLoop(src string) (out *ScriptProblem) {
	f, file, err := parseTengo(src)
	if err != nil {
		return nil
	}
	walkTengo(f, func(n parser.Node) {
		if x, ok := n.(*parser.ForInStmt); ok && x.Value == nil && out == nil {
			p := file.Position(x.ForPos)
			out = &ScriptProblem{Line: p.Line, Column: p.Column, Message: "`for ... in` da köpi bilan ikki nom yoziladi: `for k, v in x`"}
		}
	})
	return out
}

func (s *script) explain(err error) error {
	var modules map[string]string
	if s.reg != nil {
		modules = s.reg.Modules
	}
	edits := s.edits
	if edits == nil {
		edits = safeEdits(s.src, modules)
	}
	err = originalColumns(err, edits)
	return ExplainScriptError(err, s.src, modules)
}

var safeModuleAttrs = map[string]tengo.Object{
	"eq":     &tengo.UserFunction{Name: "eq", Value: eitherSide},
	"nz":     &tengo.UserFunction{Name: "nz", Value: nonZeroDivisor},
	"int":    &tengo.UserFunction{Name: "int", Value: safeInt},
	"format": guarded(&tengo.UserFunction{Name: "format", Value: safeFormat}),
	"string": guarded(&tengo.UserFunction{Name: "string", Value: tengoBuiltins["string"]}),
	"copy":   guarded(&tengo.UserFunction{Name: "copy", Value: tengoBuiltins["copy"]}),
	"part":   &tengo.UserFunction{Name: "part", Value: textPart},
}

// safeNames - Tengo funksiyalari, ularning örniga şu moduldagisi çaqiriladi.
var safeNames = map[string]bool{"int": true, "format": true, "string": true, "copy": true}

// textPart - `"matn" + x` ning öng tomoni.
func textPart(args ...tengo.Object) (tengo.Object, error) {
	if len(args) != 1 {
		return nil, tengo.ErrWrongNumArguments
	}
	return args[0], noSelfRef("matn + qiymat", args[0])
}

// eitherSide - `==` çap operandi: öng tomonda (yoki uning içida) Decimal bölsa, soliştiriş uning qoidasi böyiça.
func eitherSide(args ...tengo.Object) (tengo.Object, error) {
	if len(args) != 1 {
		return nil, tengo.ErrWrongNumArguments
	}
	switch args[0].(type) {
	case *tengo.Int, *tengo.String, *tengo.Array, *tengo.ImmutableArray, *tengo.Map, *tengo.ImmutableMap:
		return &leftOperand{Object: args[0]}, nil
	}
	return args[0], nil
}

// leftOperand faqat `==` va `!=` içida yaşaydi, skript qiymatiga aylanmaydi.
type leftOperand struct{ tengo.Object }

func (l *leftOperand) Equals(r tengo.Object) bool { return sameValue(l.Object, r, nil) }

// sameValue - Tengo tengligi, faqat Decimal har qanday çuqurlikda va ikkala tomonda ham qiymat böyiça. met - solişturilgan
// juftliklar: özini öz içiga olgan qiymatda (`a.x = a`) Tengo'niki töxtamay, butun dasturni yopardi.
func sameValue(a, b tengo.Object, met map[[2]tengo.Object]bool) bool {
	if d, ok := b.(*Decimal); ok {
		return d.Equals(a)
	}
	la, lb := listItems(a), listItems(b)
	ma, mb := mapItems(a), mapItems(b)
	if (la == nil || lb == nil) && (ma == nil || mb == nil) {
		return a.Equals(b)
	}
	if len(la) != len(lb) || len(ma) != len(mb) {
		return false
	}
	pair := [2]tengo.Object{a, b}
	if met[pair] {
		return true
	}
	if met == nil {
		met = map[[2]tengo.Object]bool{}
	}
	met[pair] = true
	for i, x := range la {
		if !sameValue(x, lb[i], met) {
			return false
		}
	}
	for k, x := range ma {
		if y, ok := mb[k]; !ok || !sameValue(x, y, met) {
			return false
		}
	}
	return true
}

func listItems(o tengo.Object) []tengo.Object {
	switch x := o.(type) {
	case *tengo.Array:
		return x.Value
	case *tengo.ImmutableArray:
		return x.Value
	}
	return nil
}

func mapItems(o tengo.Object) map[string]tengo.Object {
	switch x := o.(type) {
	case *tengo.Map:
		return x.Value
	case *tengo.ImmutableMap:
		return x.Value
	}
	return nil
}

func nonZeroDivisor(args ...tengo.Object) (tengo.Object, error) {
	if len(args) != 1 {
		return nil, tengo.ErrWrongNumArguments
	}
	zero := false
	switch x := args[0].(type) {
	case *tengo.Int:
		zero = x.Value == 0
	case *tengo.Float:
		zero = x.Value == 0
	}
	if zero {
		return nil, errors.New("nolga bo'lish: böluvçi 0 ga teng")
	}
	return args[0], nil
}

var tengoBuiltins = func() map[string]tengo.CallableFunc {
	m := map[string]tengo.CallableFunc{}
	for _, b := range tengo.GetAllBuiltinFunctions() {
		m[b.Name] = b.Value
	}
	return m
}()

// safeInt - int(x[, default]): Decimal kasr qismisiz olinadi (int(10.9) kabi 10); sigmasa - default yoki undefined.
func safeInt(args ...tengo.Object) (tengo.Object, error) {
	if len(args) == 1 || len(args) == 2 {
		if d, ok := args[0].(*Decimal); ok {
			if b := d.Value.BigInt(); b.IsInt64() {
				return &tengo.Int{Value: b.Int64()}, nil
			}
			if len(args) == 2 {
				return args[1], nil
			}
			return tengo.UndefinedValue, nil
		}
	}
	return tengoBuiltins["int"](args...)
}

// safeFormat - format("%.2f", decimal(...)): Decimal aniq (float'siz) formatlanadi - %f, %d (faqat butun qiymat), %v, %s.
// Boşqa qiymatlar Tengo'nikidek.
func safeFormat(args ...tengo.Object) (tengo.Object, error) {
	has := false
	for _, a := range args {
		if _, ok := a.(*Decimal); ok {
			has = true
		}
	}
	f, ok := tengo.Object(nil), false
	if len(args) > 0 {
		f, ok = args[0].(*tengo.String)
	}
	if !has || !ok {
		return tengoBuiltins["format"](args...)
	}
	text, rest, err := decimalFormat(f.(*tengo.String).Value, args[1:])
	if err != nil {
		return nil, err
	}
	return tengoBuiltins["format"](append([]tengo.Object{&tengo.String{Value: text}}, rest...)...)
}

// formatMax - Decimal uçun kenglik va aniqlik çegarasi: skript bitta format bilan juda uzun matn yasab qöymasin.
const formatMax = 1000

// decimalFormat - Decimal tuşgan har `%...f` ni tayyor matn uçun `%s` ga almaştiradi (kenglik va `-` saqlanadi).
func decimalFormat(f string, args []tengo.Object) (string, []tengo.Object, error) {
	out := append([]tengo.Object(nil), args...)
	var b strings.Builder
	n := 0
	for i := 0; i < len(f); {
		if f[i] != '%' {
			b.WriteByte(f[i])
			i++
			continue
		}
		start := i
		i++
		flags := i
		for i < len(f) && strings.IndexByte("+-# 0", f[i]) >= 0 {
			i++
		}
		fl := f[flags:i]
		over := ""   // çegaradan oşgan kenglik yoki aniqlik
		negPrec := 0 // manfiy aniqlik (argument orqali)
		num := func() (int, bool) {
			if i < len(f) && f[i] == '*' { // kenglik/aniqlik argumentdan
				i++
				if n < len(args) {
					if v, ok := args[n].(*tengo.Int); ok {
						n++
						if v.Value < -formatMax || v.Value > formatMax {
							over = v.String()
							return 0, false
						}
						return int(v.Value), true
					}
				}
				n++
				return 0, false
			}
			s := i
			for i < len(f) && f[i] >= '0' && f[i] <= '9' {
				i++
			}
			v, err := strconv.Atoi(f[s:i])
			if i > s && (err != nil || v > formatMax) {
				over = f[s:i]
				return 0, false
			}
			return v, err == nil
		}
		first := n
		width, hasWidth := num()
		prec := 6
		if i < len(f) && f[i] == '.' {
			i++
			if p, ok := num(); ok && p >= 0 {
				prec = p
			} else if ok && p < 0 {
				negPrec = p
			} else {
				prec = 0
			}
		}
		if i >= len(f) || f[i] == '[' { // tugamagan yoki raqamli argument - Tengo öz xabarini beradi
			b.WriteString(f[start:])
			break
		}
		verb := f[i]
		i++
		if verb == '%' {
			b.WriteString(f[start:i])
			continue
		}
		at := n
		n++
		var d *Decimal
		if at < len(args) {
			d, _ = args[at].(*Decimal)
		}
		if d == nil {
			b.WriteString(f[start:i])
			continue
		}
		if over != "" && strings.IndexByte("fFd", verb) >= 0 {
			return "", nil, fmt.Errorf("format: decimal uçun kenglik va aniqlik %d dan oşmaydi: %s", formatMax, over)
		}
		if negPrec != 0 && strings.IndexByte("fFd", verb) >= 0 {
			return "", nil, fmt.Errorf("format: aniqlik manfiy bölmaydi: %d", negPrec)
		}
		var s string
		switch verb {
		case 'f', 'F':
			s = d.Value.StringFixed(int32(prec))
		case 'd':
			if !d.Value.Equal(d.Value.Truncate(0)) {
				return "", nil, fmt.Errorf("format: %%d butun son uçun, qiymat esa %s - `%%.2f` yozing yoki avval .round(0)", d.Value.String())
			}
			s = d.Value.Truncate(0).String()
		case 'v', 's', 'q', 'T':
			b.WriteString(f[start:i]) // Tengo matnga özi ögiradi
			continue
		default:
			return "", nil, fmt.Errorf("format: decimal uçun `%%%c` yöq - `%%.2f`, `%%d`, `%%s` yoki `%%v` yozing", verb)
		}
		if d.Value.Sign() >= 0 && !strings.HasPrefix(s, "-") {
			if strings.Contains(fl, "+") {
				s = "+" + s
			} else if strings.Contains(fl, " ") {
				s = " " + s
			}
		}
		left := strings.Contains(fl, "-")
		if width < 0 {
			left, width = true, -width
		}
		if pad := width - len(s); hasWidth && pad > 0 {
			switch {
			case left:
				s += strings.Repeat(" ", pad)
			case strings.Contains(fl, "0"):
				sign := ""
				if strings.IndexByte("+- ", s[0]) >= 0 {
					sign, s = s[:1], s[1:]
				}
				s = sign + strings.Repeat("0", pad) + s
			default:
				s = strings.Repeat(" ", pad) + s
			}
		}
		b.WriteString("%s")
		out[at] = &tengo.String{Value: s}
		// `*` bilan olingan kenglik/aniqlik argumentlari sarflandi: örnini böş matn oladi.
		for k := first; k < at; k++ {
			out[k] = nil
		}
	}
	kept := out[:0]
	for _, o := range out {
		if o != nil {
			kept = append(kept, o)
		}
	}
	return b.String(), kept, nil
}

// safeIns - rewriteSafe qöşgan bitta matn bölaği: asl matndagi joy (offset) va uzunligi.
type safeIns struct {
	offset int
	length int
}

type safeResult struct {
	text string
	ins  []safeIns
}

// sourceEdit - matnga qöşilgan bölaklar: src - qöşilişdan oldingi matn.
type sourceEdit struct {
	src string
	ins []safeIns
}

// safeEdits - oddiy ijroda skript va modullarga faqat himoya qöşiladi (rewriteSafe).
func safeEdits(src string, modules map[string]string) func(file string) []sourceEdit {
	return func(file string) []sourceEdit {
		code, ok := modules[file]
		if file == mainScriptFile {
			code, ok = src, true
		}
		if !ok {
			return nil
		}
		return []sourceEdit{{strings.ReplaceAll(code, "\r\n", "\n"), safeSourceResult(code).ins}}
	}
}

var safeCache = struct {
	sync.Mutex
	m map[string]safeResult
}{m: map[string]safeResult{}}

var safeNeededRe = regexp.MustCompile(`[/%+]|[=!]=|int|format|string|copy`)

// safeSource - bajariladigan matn. Tahlil bölmaydigan matn özgarmaydi: xatosini kompilyator aytadi.
func safeSource(src string) string {
	return safeSourceResult(src).text
}

func safeSourceResult(src string) safeResult {
	if !safeNeededRe.MatchString(src) {
		return safeResult{text: src}
	}
	safeCache.Lock()
	out, ok := safeCache.m[src]
	safeCache.Unlock()
	if ok {
		return out
	}
	out = rewriteSafe(src)
	safeCache.Lock()
	if len(safeCache.m) >= safeCacheN {
		clear(safeCache.m)
	}
	safeCache.m[src] = out
	safeCache.Unlock()
	return out
}

func parseTengo(src string) (*parser.File, *parser.SourceFile, error) {
	file := parser.NewFileSet().AddFile("script", -1, len(src))
	f, err := parser.NewParser(file, []byte(src), nil).ParseFile()
	return f, file, err
}

func rewriteSafe(src string) safeResult {
	src = strings.ReplaceAll(src, "\r\n", "\n") // Tengo kökuv nişonli satrdan CR ni olib taşlab, uning oxirini oldinroqda körsatadi
	f, file, err := parseTengo(src)
	if err != nil {
		return safeResult{text: src}
	}
	// Skriptning özi `int` yoki `string` kabi nomni egallagan bölsa, u nomga tegilmaydi.
	own := map[string]bool{}
	name := func(e parser.Expr) {
		if id, ok := e.(*parser.Ident); ok && id != nil {
			own[id.Name] = true
		}
	}
	walkTengo(f, func(n parser.Node) {
		switch x := n.(type) {
		case *parser.AssignStmt:
			for _, l := range x.LHS {
				name(l)
			}
		case *parser.ForInStmt:
			name(x.Key)
			name(x.Value)
		case *parser.FuncLit:
			if x.Type != nil && x.Type.Params != nil {
				for _, p := range x.Type.Params.List {
					name(p)
				}
			}
		}
	})
	type insert struct {
		at   int
		rank int // bir joyda: avval yopuvçi, keyin oçuvçi
		text string
	}
	var ins []insert
	wrap := func(fn string, e parser.Expr) {
		ins = append(ins, insert{file.Offset(startPos(e)), 1, safeRefOpen + fn + "("}, insert{file.Offset(e.End()), 0, ")"})
	}
	divisor := func(e parser.Expr) {
		if needsZeroCheck(e, own) {
			wrap("nz", e)
		}
	}
	walkTengo(f, func(n parser.Node) {
		switch x := n.(type) {
		case *parser.BinaryExpr:
			if x.Token == token.Quo || x.Token == token.Rem {
				divisor(x.RHS)
			}
			if (x.Token == token.Equal || x.Token == token.NotEqual) && needsEitherSide(x.LHS, x.RHS, own) {
				wrap("eq", x.LHS)
			}
			if x.Token == token.Add && isText(x.LHS) && !plainLiteral(x.RHS) && !isText(x.RHS) {
				wrap("part", x.RHS)
			}
		case *parser.AssignStmt:
			if (x.Token == token.QuoAssign || x.Token == token.RemAssign) && len(x.RHS) == 1 {
				divisor(x.RHS[0])
			}
		case *parser.Ident:
			if safeNames[x.Name] && !own[x.Name] {
				ins = append(ins, insert{file.Offset(x.Pos()), 1, safeRefOpen})
			}
		}
	})
	if len(ins) == 0 {
		return safeResult{text: src}
	}
	sort.SliceStable(ins, func(i, j int) bool {
		if ins[i].at != ins[j].at {
			return ins[i].at < ins[j].at
		}
		return ins[i].rank < ins[j].rank
	})
	var shifts []safeIns
	for _, x := range ins {
		shifts = append(shifts, safeIns{offset: x.at, length: len(x.text)})
	}
	var b strings.Builder
	last := 0
	for _, x := range ins {
		b.WriteString(src[last:x.at])
		b.WriteString(x.text)
		last = x.at
	}
	b.WriteString(src[last:])
	if _, _, err := parseTengo(b.String()); err != nil {
		return safeResult{text: src}
	}
	return safeResult{text: b.String(), ins: shifts}
}

// needsZeroCheck - böluvçi nol bölişi mumkinmi. Son literali va decimal(...) tekşirilmaydi (Decimal nolni özi aytadi);
// error va import son bermaydi. immutable(...) oxirini parser yopuvçi `)` dan oldin körsatadi: qöşiladigan matn ham `)` bilan
// tugaydi, şuning uçun natija bir xil.
func needsZeroCheck(e parser.Expr, own map[string]bool) bool {
	switch x := e.(type) {
	case *parser.IntLit:
		return x.Value == 0
	case *parser.FloatLit:
		return x.Value == 0
	case *parser.CallExpr:
		id, ok := x.Func.(*parser.Ident)
		return !ok || id.Name != "decimal" || own["decimal"]
	case *parser.Ident, *parser.SelectorExpr, *parser.IndexExpr, *parser.ParenExpr, *parser.UnaryExpr, *parser.BinaryExpr, *parser.CondExpr,
		*parser.ImmutableExpr:
		return true
	}
	return false
}

// startPos - ifodaning haqiqiy boşi: Tengo'da `-x` ning Pos() i işorani hisobga olmaydi.
func startPos(e parser.Expr) parser.Pos {
	switch x := e.(type) {
	case *parser.BinaryExpr:
		return startPos(x.LHS)
	case *parser.CondExpr:
		return startPos(x.Cond)
	case *parser.UnaryExpr:
		return x.TokenPos
	}
	return e.Pos()
}

// needsEitherSide - çapda int, string yoki ular turgan röyxat, öngda Decimal bölişi mumkinmi. Öngdagi literal Decimal emas:
// skriptlardagi tenglikning köpi (`x == "abc"`, `x == undefined`, `x == []`) özgarmaydi va sekinlaşmaydi. own - skript özi
// egallagan nomlar: `decimal` ulardan biri bölsa, çaqiruv natijasi Decimal emas, istalgan narsa bölişi mumkin.
func needsEitherSide(l, r parser.Expr, own map[string]bool) bool {
	if plainLiteral(r) {
		return false
	}
	switch x := l.(type) {
	case *parser.CallExpr:
		id, ok := x.Func.(*parser.Ident)
		return !ok || id.Name != "decimal" || own["decimal"]
	case *parser.IntLit, *parser.StringLit, *parser.Ident, *parser.SelectorExpr, *parser.IndexExpr, *parser.SliceExpr, *parser.ParenExpr,
		*parser.UnaryExpr, *parser.BinaryExpr, *parser.ImmutableExpr, *parser.ArrayLit, *parser.MapLit:
		return true
	}
	return false
}

// plainLiteral - özida ham, içida ham Decimal bölolmaydigan literal.
func plainLiteral(e parser.Expr) bool {
	switch x := e.(type) {
	case *parser.IntLit, *parser.FloatLit, *parser.StringLit, *parser.CharLit, *parser.BoolLit, *parser.UndefinedLit:
		return true
	case *parser.ArrayLit:
		return !slices.ContainsFunc(x.Elements, func(e parser.Expr) bool { return !plainLiteral(e) })
	case *parser.MapLit:
		return !slices.ContainsFunc(x.Elements, func(e *parser.MapElementLit) bool { return !plainLiteral(e.Value) })
	}
	return false
}

// isText - qiymati matn ekani yozuvdan körinib turgan ifoda: literal, undan boşlangan qöşiş yoki string(...).
func isText(e parser.Expr) bool {
	switch x := e.(type) {
	case *parser.StringLit:
		return true
	case *parser.BinaryExpr:
		return x.Token == token.Add && isText(x.LHS)
	case *parser.ParenExpr:
		return isText(x.Expr)
	case *parser.CallExpr:
		id, ok := x.Func.(*parser.Ident)
		return ok && (id.Name == "string" || id.Name == "format")
	}
	return false
}

// walkTengo - daraxtdagi har tugun uçun visit.
func walkTengo(n parser.Node, visit func(parser.Node)) {
	inspectTengo(n, func(n parser.Node) bool { visit(n); return true })
}

// inspectTengo - walkTengo kabi, lekin visit false qaytarsa tugunning içiga kirilmaydi (uni visit özi aylanadi).
func inspectTengo(n parser.Node, visit func(parser.Node) bool) {
	expr := func(e parser.Expr) {
		if e != nil {
			inspectTengo(e, visit)
		}
	}
	stmt := func(s parser.Stmt) {
		if s != nil {
			inspectTengo(s, visit)
		}
	}
	body := func(b *parser.BlockStmt) {
		if b != nil {
			inspectTengo(b, visit)
		}
	}
	if !visit(n) {
		return
	}
	switch x := n.(type) {
	case *parser.File:
		for _, s := range x.Stmts {
			stmt(s)
		}
	case *parser.BlockStmt:
		for _, s := range x.Stmts {
			stmt(s)
		}
	case *parser.AssignStmt:
		for _, e := range x.LHS {
			expr(e)
		}
		for _, e := range x.RHS {
			expr(e)
		}
	case *parser.ExportStmt:
		expr(x.Result)
	case *parser.ExprStmt:
		expr(x.Expr)
	case *parser.ForInStmt:
		expr(x.Iterable)
		body(x.Body)
	case *parser.ForStmt:
		stmt(x.Init)
		expr(x.Cond)
		stmt(x.Post)
		body(x.Body)
	case *parser.IfStmt:
		stmt(x.Init)
		expr(x.Cond)
		body(x.Body)
		stmt(x.Else)
	case *parser.IncDecStmt:
		expr(x.Expr)
	case *parser.ReturnStmt:
		expr(x.Result)
	case *parser.ArrayLit:
		for _, e := range x.Elements {
			expr(e)
		}
	case *parser.BinaryExpr:
		expr(x.LHS)
		expr(x.RHS)
	case *parser.CallExpr:
		expr(x.Func)
		for _, e := range x.Args {
			expr(e)
		}
	case *parser.CondExpr:
		expr(x.Cond)
		expr(x.True)
		expr(x.False)
	case *parser.ErrorExpr:
		expr(x.Expr)
	case *parser.ImmutableExpr:
		expr(x.Expr)
	case *parser.FuncLit:
		body(x.Body)
	case *parser.IndexExpr:
		expr(x.Expr)
		expr(x.Index)
	case *parser.MapLit:
		for _, e := range x.Elements {
			expr(e.Value)
		}
	case *parser.ParenExpr:
		expr(x.Expr)
	case *parser.SelectorExpr:
		expr(x.Expr)
	case *parser.SliceExpr:
		expr(x.Expr)
		expr(x.Low)
		expr(x.High)
	case *parser.UnaryExpr:
		expr(x.Expr)
	}
}

var (
	firstPlaceRe    = regexp.MustCompile(`\n\tat (\S+)`)
	stackOverflowRe = regexp.MustCompile(`index out of range \[\d+\] with length ` + strconv.Itoa(tengo.StackSize) + `$`)
)

// unsafeCol - rewriteSafe qöşgan matnni hisobga olib, yozilgan matndagi (line, col) ni asl matndagi ustun raqamiga qaytaradi.
// Qöşimçalar qator almaştirmaydi: faqat ustun suriladi.
func unsafeCol(src string, ins []safeIns, line, col int) int {
	if len(ins) == 0 || col <= 0 {
		return col
	}
	lineStart := 0
	for i := 1; i < line; i++ {
		j := strings.IndexByte(src[lineStart:], '\n')
		if j < 0 {
			break
		}
		lineStart += j + 1
	}
	lineEnd := len(src)
	if j := strings.IndexByte(src[lineStart:], '\n'); j >= 0 {
		lineEnd = lineStart + j
	}
	shift := 0
	for _, x := range ins {
		if x.offset < lineStart {
			continue
		}
		if x.offset >= lineEnd {
			break
		}
		posInLine := x.offset - lineStart + 1 + shift
		if posInLine >= col {
			break
		}
		if col < posInLine+x.length { // qöşilgan matnning içi
			return posInLine - shift
		}
		shift += x.length
	}
	return col - shift
}

// placedError - joylari asl matnga qaytarilgan xato. Zanjiri saqlanadi: rad etiş (RejectError) va muddat şundan taniladi.
type placedError struct {
	text string
	err  error
}

func (e *placedError) Error() string { return e.text }
func (e *placedError) Unwrap() error { return e.err }

// originalColumns - Tengo xatosidagi ustun raqamlarini asl matnga qaytaradi. ExplainScriptError dan OLDIN çaqiriladi: u qöşadigan joylar
// asl matndan olinadi.
func originalColumns(err error, edits func(file string) []sourceEdit) error {
	if err == nil {
		return nil
	}
	text, from := err.Error(), 0
	var re *RejectError
	if errors.As(err, &re) { // muallif matnida joy qatoriga öxşaş satr bölsa ham, u özgarmaydi
		if i := strings.Index(text, re.Error()); i >= 0 {
			from = i + len(re.Error())
		}
	}
	if fixed := text[:from] + fixSafeColumns(text[from:], edits); fixed != text {
		return &placedError{fixed, err}
	}
	return err
}

// safeColRe - Tengo yozadigan joy qatori; skriptning öz xabaridagi "fayl:1:2" bunga kirmaydi.
var safeColRe = regexp.MustCompile(`(\n\tat (\(main\)|[^\s:]+):(\d+)):(\d+)`)

func fixSafeColumns(msg string, edits func(file string) []sourceEdit) string {
	return safeColRe.ReplaceAllStringFunc(msg, func(m string) string {
		parts := safeColRe.FindStringSubmatch(m)
		line, _ := strconv.Atoi(parts[3])
		col, _ := strconv.Atoi(parts[4])
		for _, e := range edits(parts[2]) {
			col = unsafeCol(e.src, e.ins, line, col)
		}
		return parts[1] + ":" + strconv.Itoa(col)
	})
}

// ExplainScriptError - töxtovsiz rekursiya xabari: Tengo yo ming qatorli "stack overflow", yo qatorsiz Go panic
// ("index out of range [2048]") beradi. src - skript, modules - sxema modullari: ikkinçi holda VM joyni bermaydi, şuning
// uçun özini özi çaqiradigan funksiyalar matndan topiladi. Boşqa xatolar özgarmaydi.
func ExplainScriptError(err error, src string, modules map[string]string) error {
	if err == nil {
		return nil
	}
	const msg = "funksiya özini özi töxtovsiz çaqiryapti (rekursiya tugamadi)"
	if errors.Is(err, tengo.ErrStackOverflow) {
		if m := firstPlaceRe.FindStringSubmatch(err.Error()); m != nil {
			return fmt.Errorf("%s\n\tat %s", msg, m[1])
		}
		return errors.New(msg)
	}
	if !stackOverflowRe.MatchString(err.Error()) {
		return err
	}
	places := selfCalls(mainScriptFile, src)
	for _, im := range ModuleImports(src) {
		places = append(places, selfCalls(im.Name, modules[im.Name])...)
	}
	if len(places) == 0 {
		return errors.New(msg)
	}
	return fmt.Errorf("%s\n\tat %s", msg, strings.Join(places, "\n\tat "))
}

// selfCalls - `f := func(...) {... f(...) ...}` funksiyalarining joylari ("(main):3:6").
func selfCalls(file, src string) []string {
	f, sf, err := parseTengo(src)
	if err != nil {
		return nil
	}
	var out []string
	walkTengo(f, func(n parser.Node) {
		as, ok := n.(*parser.AssignStmt)
		if !ok || len(as.LHS) != 1 || len(as.RHS) != 1 {
			return
		}
		id, ok1 := as.LHS[0].(*parser.Ident)
		fn, ok2 := as.RHS[0].(*parser.FuncLit)
		if !ok1 || !ok2 {
			return
		}
		found := false
		walkTengo(fn, func(n parser.Node) {
			if c, ok := n.(*parser.CallExpr); ok && !found {
				if g, ok := c.Func.(*parser.Ident); ok && g.Name == id.Name {
					found = true
					p := sf.Position(c.Pos())
					out = append(out, fmt.Sprintf("%s:%d:%d", file, p.Line, p.Column))
				}
			}
		})
	})
	return out
}

// constantsMap - `constants` global'i: sxemada yöq nom (imlo xatosi) endi jim undefined emas, xato (C-F34). Eʼlon
// qilingan, lekin qiymati berilmagan konstanta avvalgidek undefined.
type constantsMap struct {
	tengo.ImmutableMap
	reg *metadata.SchemaRegistry
}

func (c *constantsMap) Copy() tengo.Object { return c }

func (c *constantsMap) IndexGet(index tengo.Object) (tengo.Object, error) {
	v, err := c.ImmutableMap.IndexGet(index)
	if err != nil || v != tengo.UndefinedValue || c.reg == nil {
		return v, err
	}
	name, _ := tengo.ToString(index)
	if _, ok := c.Value[name]; ok {
		return v, nil
	}
	if _, ok := c.reg.Constant(name); !ok {
		return nil, fmt.Errorf("constants.%s: sxemada bunday konstanta yöq", name)
	}
	return v, nil
}
