package businesslogic

import (
	"fmt"
	"maps"
	"strings"

	"github.com/d5/tengo/v2/parser"
	"github.com/d5/tengo/v2/token"
)

// Maydon nomlarini tekşiriş (2026-12-31). Tengo'da map'da yöq kalit xato emas, `undefined`: `header.notee` yozilgan skript
// kompilyatsiyadan ötadi va jim notöğri natija beradi. Sörov matnidagi notöğri ustun esa faqat bajarilganda körinadi.
//
// Hammasi ogohlantiriş va faqat şakli aniq qiymat uçun: özgaruvçi qayta tayinlangan, funksiya parametri yoki kalitlari
// dinamik yozilgan bölsa tekşirilmaydi. Bitta yolğon ogohlantiriş ham tekşiruvga işonçni yöqotadi.

// FieldSet - map şaklidagi qiymatning kalitlari.
type FieldSet struct {
	Object string            // "Document.Sale", "Document.Sale.goods" - xabarda
	Names  []string          // bor kalitlar
	Absent map[string]string // sxemada bor, lekin bu skriptga berilmaydigan ustun -> örniga nima işlatiliş (böş bölişi mumkin)
}

func (s *FieldSet) has(name string) bool {
	for _, n := range s.Names {
		if n == name {
			return true
		}
	}
	return false
}

// nearest - eng yaqin kalit ("notee" -> "note"); uzoq bölsa "".
func (s *FieldSet) nearest(name string) string {
	best, dist := "", len([]rune(name))/3+1
	for _, n := range s.Names {
		if d, err := TextDistance(strings.ToLower(name), strings.ToLower(n)); err == nil && d <= dist && (best == "" || d < dist) {
			best, dist = n, d
		}
	}
	return best
}

// FieldPlace - skript bajariladigan joyda maʼlumot qanday şaklda beriladi.
type FieldPlace struct {
	Vars     map[string]*FieldSet // header, object, row, source, params
	Rows     map[string]*FieldSet // tabel qismi global'i -> qatori
	Sections map[string]*FieldSet // section_rows("nom") -> qatori
	Known    map[string]bool      // modullar qatorga yozişi mumkin bölgan kalitlar (AssignedKeys)
	// Query - sörov matnini sxema böyiça tekşiradi; xato matndagi joyi bilan (qator va ustun 1 dan). nil - tekşirilmaydi.
	Query func(text string) *QueryTextError
}

// QueryTextError - sörov matnidagi xato.
type QueryTextError struct {
	Line, Column int
	Message      string
}

// AssignedKeys - matnda `x.kalit = ...` yoki `x["kalit"] = ...` bilan yozilgan kalitlar.
func AssignedKeys(src string, into map[string]bool) {
	if f, _, err := parseTengo(src); err == nil {
		walkTengo(f, func(n parser.Node) {
			if as, ok := n.(*parser.AssignStmt); ok {
				for _, l := range as.LHS {
					if _, key, ok := memberOf(l); ok && key != nil {
						into[key.Value] = true
					}
				}
			}
		})
	}
}

// CheckFields - skriptdagi maydon nomlari va sörov matnlari. Sintaksis xatosi bor matnda böş (uni CheckScript aytadi).
func CheckFields(src string, place FieldPlace) []ScriptProblem {
	f, file, err := parseTengo(src)
	if err != nil {
		return nil
	}
	c := &fieldChecker{file: file, place: place, known: map[string]bool{}, reassigned: map[string]bool{}, env: map[string]*shape{}}
	maps.Copy(c.known, place.Known)
	AssignedKeys(src, c.known)
	walkTengo(f, func(n parser.Node) {
		switch x := n.(type) {
		case *parser.AssignStmt:
			if x.Token != token.Define {
				for _, l := range x.LHS {
					if id, ok := l.(*parser.Ident); ok {
						c.reassigned[id.Name] = true
					}
				}
			}
		case *parser.IncDecStmt:
			if id, ok := x.Expr.(*parser.Ident); ok {
				c.reassigned[id.Name] = true
			}
		}
	})
	for n, s := range place.Rows {
		c.define(n, &shape{fields: s, list: true})
	}
	for n, s := range place.Vars {
		c.define(n, &shape{fields: s})
	}
	c.walk(f)
	if c.dynamic {
		return c.queries
	}
	return append(c.fields, c.queries...)
}

// shape - özgaruvçi haqida aniq maʼlum narsa: fields - map kalitlari (list - şunday map'lar massivi) yoki text - satr.
type shape struct {
	fields *FieldSet
	list   bool
	text   parser.Expr
}

type fieldChecker struct {
	file            *parser.SourceFile
	place           FieldPlace
	known           map[string]bool   // yozilgan kalitlar
	reassigned      map[string]bool   // `=` bilan özgartirilgan nomlar: şakli nomaʼlum
	env             map[string]*shape // körinadigan nomlar; nil qiymat - eʼlon qilingan, şakli nomaʼlum
	dynamic         bool              // şakli maʼlum map'ga `x[k] = ...` yozilgan: kalitlari endi nomaʼlum
	fields, queries []ScriptProblem
}

func (c *fieldChecker) define(name string, s *shape) {
	if c.reassigned[name] {
		s = nil
	}
	c.env[name] = s
}

// scope - fn dagi eʼlonlar taşqariga çiqmaydi.
func (c *fieldChecker) scope(fn func()) {
	saved := c.env
	c.env = maps.Clone(saved)
	fn()
	c.env = saved
}

func (c *fieldChecker) stmts(list []parser.Stmt) {
	for _, s := range list {
		c.walk(s)
	}
}

func (c *fieldChecker) walk(n parser.Node) {
	inspectTengo(n, func(n parser.Node) bool {
		switch x := n.(type) {
		case *parser.BlockStmt:
			c.scope(func() { c.stmts(x.Stmts) })
			return false
		case *parser.FuncLit:
			c.scope(func() {
				for _, p := range x.Type.Params.List {
					c.define(p.Name, nil)
				}
				c.stmts(x.Body.Stmts)
			})
			return false
		case *parser.ForInStmt:
			c.walk(x.Iterable)
			c.scope(func() {
				var row *shape
				if s := c.shapeOf(x.Iterable); s != nil && s.list {
					row = &shape{fields: s.fields}
				}
				if x.Key != nil {
					c.define(x.Key.Name, nil)
				}
				if x.Value != nil {
					c.define(x.Value.Name, row)
				}
				c.stmts(x.Body.Stmts)
			})
			return false
		case *parser.ForStmt:
			c.scope(func() {
				c.stmtOf(x.Init)
				if x.Cond != nil {
					c.walk(x.Cond)
				}
				c.stmtOf(x.Post)
				c.stmts(x.Body.Stmts)
			})
			return false
		case *parser.IfStmt:
			c.scope(func() {
				c.stmtOf(x.Init)
				c.walk(x.Cond)
				c.walk(x.Body)
				c.stmtOf(x.Else)
			})
			return false
		case *parser.AssignStmt:
			c.assign(x)
			return false
		case *parser.SelectorExpr, *parser.IndexExpr:
			c.member(x.(parser.Expr))
		case *parser.CallExpr:
			c.query(x)
		}
		return true
	})
}

func (c *fieldChecker) stmtOf(s parser.Stmt) {
	if s != nil {
		c.walk(s)
	}
}

func (c *fieldChecker) assign(x *parser.AssignStmt) {
	for _, r := range x.RHS {
		c.walk(r)
	}
	for i, l := range x.LHS {
		id, ok := l.(*parser.Ident)
		if !ok {
			if base, key, ok := memberOf(l); ok && key == nil {
				if s := c.shapeOf(base); s != nil && s.fields != nil && !s.list {
					c.dynamic = true
				}
			}
			c.walk(l)
			continue
		}
		if x.Token != token.Define {
			continue
		}
		var s *shape
		if len(x.LHS) == len(x.RHS) {
			s = c.shapeOf(x.RHS[i])
		}
		c.define(id.Name, s)
	}
}

// memberOf - `x.nom`, `x["nom"]` (key bor) yoki `x[ifoda]` (key nil).
func memberOf(e parser.Expr) (base parser.Expr, key *parser.StringLit, ok bool) {
	switch x := e.(type) {
	case *parser.SelectorExpr:
		key, _ = x.Sel.(*parser.StringLit)
		return x.Expr, key, true
	case *parser.IndexExpr:
		key, _ = x.Index.(*parser.StringLit)
		return x.Expr, key, true
	}
	return nil, nil, false
}

func (c *fieldChecker) shapeOf(e parser.Expr) *shape {
	switch x := e.(type) {
	case *parser.Ident:
		return c.env[x.Name]
	case *parser.ParenExpr:
		return c.shapeOf(x.Expr)
	case *parser.ImmutableExpr:
		return c.shapeOf(x.Expr)
	case *parser.StringLit, *parser.BinaryExpr:
		if len(c.textParts(e)) > 0 {
			return &shape{text: e}
		}
	case *parser.IndexExpr:
		if s := c.shapeOf(x.Expr); s != nil && s.list {
			if _, str := x.Index.(*parser.StringLit); !str {
				return &shape{fields: s.fields}
			}
		}
	case *parser.SliceExpr:
		if s := c.shapeOf(x.Expr); s != nil && s.list {
			return s
		}
	case *parser.CallExpr:
		fn, ok := x.Func.(*parser.Ident)
		if !ok || len(x.Args) != 1 {
			return nil
		}
		if _, own := c.env[fn.Name]; own {
			return nil // skriptning öz funksiyasi
		}
		switch fn.Name {
		case "copy":
			return c.shapeOf(x.Args[0])
		case "section_rows":
			if lit, ok := x.Args[0].(*parser.StringLit); ok {
				if s := c.place.Sections[lit.Value]; s != nil {
					return &shape{fields: s, list: true}
				}
			}
		}
	}
	return nil
}

func (c *fieldChecker) member(e parser.Expr) {
	base, key, _ := memberOf(e)
	if key == nil {
		return
	}
	s := c.shapeOf(base)
	if s == nil || s.fields == nil || s.list || s.fields.has(key.Value) || c.known[key.Value] {
		return
	}
	name := key.Value
	if id, ok := base.(*parser.Ident); ok {
		name = id.Name + "." + name
	}
	if instead, ok := s.fields.Absent[key.Value]; ok {
		msg := name + ": bu ustun bu skriptga berilmaydi, qiymati undefined"
		if instead != "" {
			msg += "; örniga " + instead
		}
		c.fields = append(c.fields, c.at(key.Pos(), "%s", msg))
		return
	}
	msg := name + ": " + s.fields.Object + " da bunday maydon yöq, qiymati undefined"
	if n := s.fields.nearest(key.Value); n != "" {
		msg += " (balki " + n + ")"
	}
	c.fields = append(c.fields, c.at(key.Pos(), "%s", msg))
}

func (c *fieldChecker) at(pos parser.Pos, format string, args ...any) ScriptProblem {
	p := c.file.Position(pos)
	return ScriptProblem{Line: p.Line, Column: p.Column, Warning: true, Message: fmt.Sprintf(format, args...)}
}

// textParts - satr literallari (`"a" + "b"` ham); boşqa narsa aralaşsa nil.
func (c *fieldChecker) textParts(e parser.Expr) []*parser.StringLit {
	switch x := e.(type) {
	case *parser.StringLit:
		return []*parser.StringLit{x}
	case *parser.ParenExpr:
		return c.textParts(x.Expr)
	case *parser.Ident:
		if s := c.env[x.Name]; s != nil && s.text != nil {
			return c.textParts(s.text)
		}
	case *parser.BinaryExpr:
		if x.Token == token.Add {
			if l, r := c.textParts(x.LHS), c.textParts(x.RHS); l != nil && r != nil {
				return append(append([]*parser.StringLit{}, l...), r...)
			}
		}
	}
	return nil
}

// query - `query.run("SELECT ...")` va `query.get/rows/find/title/slice_last/account("Manba", ...)`: manba, ustun va sintaksis.
func (c *fieldChecker) query(x *parser.CallExpr) {
	sel, ok := x.Func.(*parser.SelectorExpr)
	if !ok || c.place.Query == nil || len(x.Args) == 0 {
		return
	}
	fn, ok := sel.Sel.(*parser.StringLit)
	if !ok {
		return
	}
	owner := sel.Expr
	if p, ok := owner.(*parser.SelectorExpr); ok && lastName(owner) == "privileged" {
		owner = p.Expr
	}
	if lastName(owner) != "query" {
		return
	}
	parts := c.textParts(x.Args[0])
	if parts == nil {
		return
	}
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Value)
	}
	text := b.String()
	if fn.Value == "run" {
		if e := c.place.Query(text); e != nil {
			line, col := c.textPos(parts, e.Line, e.Column)
			c.queries = append(c.queries, ScriptProblem{Line: line, Column: col, Warning: true, Message: "query.run: " + e.Message})
		}
		return
	}
	from := "SELECT * FROM " + text + " AS t"
	switch fn.Value {
	case "get", "rows", "find", "title", "account":
	case "slice_last":
		from = "SELECT * FROM " + text + ".SliceLast(&asof) AS t"
	default:
		return
	}
	if !sourceRe.MatchString(text) {
		c.queries = append(c.queries, c.at(parts[0].Pos(), "query.%s: manba %q notöğri (masalan \"Catalog.Items\", \"Document.Sale.rows\")", fn.Value, text))
		return
	}
	if e := c.place.Query(from); e != nil {
		c.queries = append(c.queries, c.at(parts[0].Pos(), "query.%s: %s", fn.Value, e.Message))
		return
	}
	column := func(pos parser.Pos, name string) {
		if e := c.place.Query(from + " WHERE t." + name + " IS NULL"); e != nil {
			c.queries = append(c.queries, c.at(pos, "query.%s: %s", fn.Value, e.Message))
		}
	}
	switch fn.Value {
	case "find", "slice_last":
		if len(x.Args) > 1 {
			if m, ok := x.Args[1].(*parser.MapLit); ok {
				for _, el := range m.Elements {
					column(el.KeyPos, el.Key)
				}
			}
		}
	case "account":
		if len(x.Args) > 2 {
			if lit, ok := x.Args[2].(*parser.StringLit); ok {
				column(lit.Pos(), lit.Value)
			}
		}
	}
}

// textPos - sörov matnidagi joyni skriptdagi joyga aylantiradi. Qöşma literalda yoki qoçirma belgili satrda ustun aniq
// bölmaydi - literal boşi körsatiladi.
func (c *fieldChecker) textPos(parts []*parser.StringLit, line, col int) (int, int) {
	p := parts[0]
	at := c.file.Position(p.Pos())
	if len(parts) > 1 || line < 1 || strings.HasPrefix(p.Literal, `"`) && strings.Contains(p.Literal, `\`) {
		return at.Line, at.Column
	}
	if line == 1 {
		return at.Line, at.Column + col
	}
	return at.Line + line - 1, col
}
