package businesslogic

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/d5/tengo/v2"
	"github.com/d5/tengo/v2/parser"
	"github.com/d5/tengo/v2/token"
)

// NewScript - skriptni platforma yordamchilari (decimal, irmoq/text/json modullari) va sxemaning umumiy
// modullari (`modules/*.tengo`) bilan tayyorlaydi. Konfiguratsiya testlari (`irmoq test`, B78) shu orqali
// modul funksiyalarini to'g'ridan-to'g'ri sinaydi. globals - skript nomlari; ulardagi funksiyalar himoyalangan holda beriladi (selfref.go).
func NewScript(reg *metadata.SchemaRegistry, src string, globals map[string]tengo.Object) (*tengo.Script, error) {
	s := newScript(reg, src)
	for k, v := range globals {
		if err := s.Add(k, v); err != nil {
			return nil, err
		}
	}
	return s.Script, nil
}

// MarkCallLines - `name.x` va `name["x"]` murojaatlarini `marker(<qator>).x` ga aylantiradi: Tengo'da Go funksiyasi
// qaysi qatordan çaqirilganini bilmaydi, `irmoq test` esa yiqilgan tekşiruv joyini körsatişi kerak. Qatorlar
// siljimaydi; tahlil bölmaydigan matn özgarmaydi (xatosini kompilyator aytadi). Faqat umumiy nomga tegadi: şu nomli
// funksiya parametri va mahalliy özgaruvçi - skriptning öziniki (2026-12-28, Codex topilmasi).
func MarkCallLines(src, name, marker string) string {
	f, file, err := parseTengo(src)
	if err != nil {
		return src
	}
	refs, ok := globalRefs(f, name)
	if !ok {
		return src
	}
	marks := map[int]int{} // siljiş -> qator
	for _, id := range refs {
		marks[file.Offset(id.Pos())] = file.Position(id.Pos()).Line
	}
	offs := make([]int, 0, len(marks))
	for o := range marks {
		offs = append(offs, o)
	}
	sort.Ints(offs)
	var b strings.Builder
	last := 0
	for _, o := range offs {
		if !strings.HasPrefix(src[o:], name) {
			return src
		}
		b.WriteString(src[last:o])
		fmt.Fprintf(&b, "%s(%d)", marker, marks[o])
		last = o + len(name)
	}
	b.WriteString(src[last:])
	return b.String()
}

// globalRefs - `name.x` va `name[x]` dagi umumiy (global) `name` lar. Köriniş doirasi Tengo kompilyatoridagidek: blok, `if`,
// `for` va funksiya yangi doira oçadi, `:=` uning özidan keyingi satrlarga taʼsir qiladi. Skript umumiy nomning öziga
// qiymat bersa - false: undan keyin nom platformaniki emas.
func globalRefs(f *parser.File, name string) (refs []*parser.Ident, ok bool) {
	ok = true
	own := []bool{false} // doiralar: şu nom ularda qayta eʼlon qilinganmi
	shadowed := func() bool { return slices.Contains(own, true) }
	define := func(id *parser.Ident) {
		if id != nil && id.Name == name {
			own[len(own)-1] = true
		}
	}
	var visit func(parser.Node) bool
	walk := func(n parser.Node) { inspectTengo(n, visit) }
	scope := func(body func()) {
		own = append(own, false)
		body()
		own = own[:len(own)-1]
	}
	// target - qiymat beriladigan joy: `a.b[c] = ...` da `a` ning özi almaştirilmaydi (çaqiruvga qiymat berib bölmaydi).
	var target func(parser.Expr)
	target = func(e parser.Expr) {
		switch x := e.(type) {
		case *parser.Ident:
			ok = ok && (x.Name != name || shadowed())
		case *parser.SelectorExpr:
			if _, root := x.Expr.(*parser.Ident); !root {
				target(x.Expr)
			}
		case *parser.IndexExpr:
			if _, root := x.Expr.(*parser.Ident); !root {
				target(x.Expr)
			}
			walk(x.Index)
		default:
			walk(e)
		}
	}
	visit = func(n parser.Node) bool {
		var of parser.Expr
		switch x := n.(type) {
		case *parser.SelectorExpr:
			of = x.Expr
		case *parser.IndexExpr:
			of = x.Expr
		case *parser.BlockStmt:
			scope(func() {
				for _, s := range x.Stmts {
					walk(s)
				}
			})
			return false
		case *parser.IfStmt:
			scope(func() {
				if x.Init != nil {
					walk(x.Init)
				}
				walk(x.Cond)
				walk(x.Body)
				if x.Else != nil {
					walk(x.Else)
				}
			})
			return false
		case *parser.ForStmt:
			scope(func() {
				if x.Init != nil {
					walk(x.Init)
				}
				if x.Cond != nil {
					walk(x.Cond)
				}
				walk(x.Body)
				if x.Post != nil {
					walk(x.Post)
				}
			})
			return false
		case *parser.ForInStmt:
			scope(func() {
				walk(x.Iterable)
				define(x.Key)
				define(x.Value)
				walk(x.Body)
			})
			return false
		case *parser.FuncLit:
			scope(func() {
				for _, p := range x.Type.Params.List {
					define(p)
				}
				walk(x.Body)
			})
			return false
		case *parser.AssignStmt:
			if x.Token != token.Define {
				for _, e := range x.LHS {
					target(e)
				}
				for _, e := range x.RHS {
					walk(e)
				}
				return false
			}
			id, _ := x.LHS[0].(*parser.Ident)
			_, isFunc := x.RHS[0].(*parser.FuncLit)
			if isFunc { // funksiya özini nomi bilan çaqira oladi, boşqa qiymatda nom hali eski
				define(id)
			}
			for _, e := range x.RHS {
				walk(e)
			}
			define(id)
			return false
		case *parser.IncDecStmt:
			target(x.Expr)
			return false
		}
		if id, isID := of.(*parser.Ident); isID && id != nil && id.Name == name && !shadowed() {
			refs = append(refs, id)
		}
		return true
	}
	walk(f)
	return refs, ok
}
