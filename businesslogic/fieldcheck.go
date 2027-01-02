package businesslogic

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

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
	Hidden map[string]bool   // biror rol yaşirgan maydonlar (hiddencheck.go)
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
	Writers  bool                 // modul funksiyasi parametriga dinamik kalit yozadi (AssignedKeys)
	// Query - sörov matnini sxema böyiça tekşiradi; xato matndagi joyi bilan (qator va ustun 1 dan). nil - tekşirilmaydi.
	Query func(text string) *QueryTextError
	// QueryColumns - sörov matnidan natija ustun nomlarini qaytaradi; nil yoki böş - aniqlab bölmadi.
	QueryColumns func(text string) []string
	// Set - before_write dagi `set`, Fill - asosida kiritişdagi `fill` yozadigan obyekt ("Document.Sale"); böş - bu joyda yöq.
	Set, Fill string
	// LeaksTo - yaşirin field qiymati skript natijasida kimga oçiladi: uni yaşirgan rollar. target - qiymat yozilgan maydon, böş - xabar yoki
	// jadval qismi.
	LeaksTo func(field, target string) []string
}

// QueryTextError - sörov matnidagi xato.
type QueryTextError struct {
	Line, Column int
	Message      string
}

// AssignedKeys - matnda `x.kalit = ...` yoki `x["kalit"] = ...` bilan yozilgan kalitlar. writers - matndagi funksiya öz
// parametriga dinamik kalit yozadi (`m[k] = ...`): unga berilgan map'ning kalitlari endi nomaʼlum.
func AssignedKeys(src string, into map[string]bool) (writers bool) {
	f, file, err := parseTengo(src)
	if err != nil {
		return false
	}
	assignedKeys(f, into)
	c := newFieldChecker(f, file, FieldPlace{})
	c.walk(f)
	return c.writers
}

func assignedKeys(f *parser.File, into map[string]bool) {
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

// CheckFields - skriptdagi maydon nomlari va sörov matnlari. Sintaksis xatosi bor matnda böş (uni CheckScript aytadi).
func CheckFields(src string, place FieldPlace) []ScriptProblem {
	f, file, err := parseTengo(src)
	if err != nil {
		return nil
	}
	c := newFieldChecker(f, file, place)
	maps.Copy(c.known, place.Known)
	assignedKeys(f, c.known)
	c.setPlace()
	c.walk(f)
	var out []ScriptProblem
	for _, p := range c.fields {
		if !c.open[p.of] && !(c.writers && c.passed[p.of]) {
			out = append(out, p.ScriptProblem)
		}
	}
	return append(out, c.queries...)
}

// CheckHidden - yaşirin maydon qiymati rolga körinadigan joyga çiqadigan çaqiruvlar (hiddencheck.go).
func CheckHidden(src string, place FieldPlace) []ScriptProblem {
	f, file, err := parseTengo(src)
	if err != nil {
		return nil
	}
	c := newFieldChecker(f, file, place)
	c.leaky = true
	c.setPlace()
	c.walk(f)
	return c.leaks
}

// setPlace - skriptga tayyor beriladigan nomlar.
func (c *fieldChecker) setPlace() {
	for n, s := range c.place.Rows {
		c.define(n, &shape{fields: s, list: true})
	}
	for n, s := range c.place.Vars {
		c.define(n, &shape{fields: s})
	}
}

func newFieldChecker(f *parser.File, file *parser.SourceFile, place FieldPlace) *fieldChecker {
	c := &fieldChecker{file: file, place: place, writers: place.Writers, known: map[string]bool{}, reassigned: map[string]bool{},
		env: map[string]*shape{}, open: map[*FieldSet]bool{}, passed: map[*FieldSet]bool{}}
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
	return c
}

// shape - özgaruvçi haqida aniq maʼlum narsa: fields - map kalitlari (list - şunday map'lar massivi) yoki text - satr.
type shape struct {
	fields *FieldSet
	list   bool
	text   []*parser.StringLit    // eʼlon paytida yiğiladi: içki `q := q + "..."` taşqi q ni öqiydi
	param  bool                   // funksiya parametri yoki uning qismi
	own    bool                   // skriptning öz map'i yoki ulagan moduli
	hidden []hiddenUse            // qiymatiga kirgan yaşirin maydonlar
	values map[string][]hiddenUse // skript map'ining kaliti -> qiymatidagi yaşirin maydonlar
	module string                 // ulangan modul nomi
}

type fieldProblem struct {
	ScriptProblem
	of *FieldSet
}

type fieldChecker struct {
	file       *parser.SourceFile
	place      FieldPlace
	known      map[string]bool    // yozilgan kalitlar
	reassigned map[string]bool    // `=` bilan özgartirilgan nomlar: şakli nomaʼlum
	env        map[string]*shape  // körinadigan nomlar; nil qiymat - eʼlon qilingan, şakli nomaʼlum
	open       map[*FieldSet]bool // `x[k] = ...` yoki `rows[i] = ...` yozilgan: kalitlari endi nomaʼlum
	passed     map[*FieldSet]bool // skript yoki modul funksiyasiga berilgan
	writers    bool               // şunday funksiya parametriga dinamik kalit yozadi
	fields     []fieldProblem
	queries    []ScriptProblem
	leaky      bool // yaşirin maydonlar kuzatiladi (CheckHidden)
	leaks      []ScriptProblem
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
					c.define(p.Name, &shape{param: true})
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
				} else if s != nil && s.param {
					row = s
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
				c.walk(x.Body)
				c.stmtOf(x.Post) // tanadan keyin va undagi eʼlonlarni körmay bajariladi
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
			c.call(x)
			c.leak(x)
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
				if s := c.shapeOf(base); s != nil {
					c.writers = c.writers || s.param
					if s.fields != nil {
						c.open[s.fields] = true
					}
				}
			}
			if x.Token == token.Assign && len(x.LHS) == len(x.RHS) {
				c.carryKey(l, x.RHS[i])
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
			s = c.carry(x.RHS[i], s)
		}
		c.define(id.Name, s)
	}
}

// call - skript yoki modul funksiyasiga berilgan map'lar va jadval qismining nomi.
func (c *fieldChecker) call(x *parser.CallExpr) {
	if fn, ok := x.Func.(*parser.Ident); ok {
		if _, own := c.env[fn.Name]; !own {
			if lit := c.sectionName(x); lit != nil && len(c.place.Sections) > 0 && c.place.Sections[lit.Value] == nil {
				msg := fmt.Sprintf("section_rows: %q jadval qismi yöq", lit.Value)
				names := &FieldSet{Names: slices.Sorted(maps.Keys(c.place.Sections))}
				if n := names.nearest(lit.Value); n != "" {
					msg += " (balki " + n + ")"
				}
				c.queries = append(c.queries, c.at(lit.Pos(), "%s", msg))
			}
			return // tayyor funksiya argumentiga kalit qöşmaydi
		}
	}
	for _, a := range x.Args {
		inspectTengo(a, func(n parser.Node) bool {
			if e, ok := n.(parser.Expr); ok {
				if _, key, ok := memberOf(e); ok && key != nil {
					return false // bitta qiymat
				}
				if s := c.shapeOf(e); s != nil && s.fields != nil {
					c.passed[s.fields] = true
				}
			}
			_, fn := n.(*parser.FuncLit)
			return !fn
		})
	}
}

// sectionName - `section_rows("nom")` dagi nom; boşqa çaqiruvda nil.
func (c *fieldChecker) sectionName(x *parser.CallExpr) *parser.StringLit {
	fn, ok := x.Func.(*parser.Ident)
	if !ok || fn.Name != "section_rows" || c.reassigned[fn.Name] || len(x.Args) != 1 {
		return nil
	}
	lit, _ := x.Args[0].(*parser.StringLit)
	return lit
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

// queryShape - `query.run("SELECT ...")` natijasi: ustun nomlari maʼlum bölsa {fields, list: true}.
func (c *fieldChecker) queryShape(x *parser.CallExpr) *shape {
	if c.place.QueryColumns == nil || len(x.Args) == 0 {
		return nil
	}
	sel, ok := x.Func.(*parser.SelectorExpr)
	if !ok {
		return nil
	}
	fn, ok := sel.Sel.(*parser.StringLit)
	if !ok || fn.Value != "run" {
		return nil
	}
	owner := sel.Expr
	if p, ok := owner.(*parser.SelectorExpr); ok && lastName(owner) == "privileged" {
		owner = p.Expr
	}
	if lastName(owner) != "query" || c.reassigned["query"] {
		return nil
	}
	root := owner
	for {
		p, ok := root.(*parser.SelectorExpr)
		if !ok {
			break
		}
		root = p.Expr
	}
	if id, ok := root.(*parser.Ident); ok {
		if s := c.env[id.Name]; s != nil && s.own {
			return nil
		}
	}
	parts := c.textParts(x.Args[0])
	if parts == nil {
		return nil
	}
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Value)
	}
	cols := c.place.QueryColumns(b.String())
	if len(cols) == 0 {
		return nil
	}
	return &shape{fields: &FieldSet{Object: "query.run", Names: cols}, list: true}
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
		if parts := c.textParts(e); len(parts) > 0 {
			return &shape{text: parts}
		}
	case *parser.MapLit:
		return &shape{own: true}
	case *parser.ImportExpr:
		return &shape{own: true, module: x.ModuleName}
	case *parser.SelectorExpr:
		if s := c.shapeOf(x.Expr); s != nil && s.param {
			return s
		}
	case *parser.IndexExpr:
		if s := c.shapeOf(x.Expr); s != nil && s.list {
			if _, str := x.Index.(*parser.StringLit); !str {
				return &shape{fields: s.fields}
			}
		} else if s != nil && s.param {
			return s
		}
	case *parser.SliceExpr:
		if s := c.shapeOf(x.Expr); s != nil && s.list {
			return s
		}
	case *parser.CallExpr:
		if s := c.queryShape(x); s != nil {
			return s
		}
		fn, ok := x.Func.(*parser.Ident)
		if !ok || len(x.Args) != 1 {
			return nil
		}
		if _, own := c.env[fn.Name]; own || c.reassigned[fn.Name] {
			return nil // skriptning öz funksiyasi
		}
		if fn.Name == "copy" {
			if s := c.shapeOf(x.Args[0]); s != nil && !s.param {
				return s
			}
		}
		if lit := c.sectionName(x); lit != nil {
			if s := c.place.Sections[lit.Value]; s != nil {
				return &shape{fields: s, list: true}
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
		c.fields = append(c.fields, fieldProblem{c.at(key.Pos(), "%s", msg), s.fields})
		return
	}
	msg := name + ": " + s.fields.Object + " da bunday maydon yöq, qiymati undefined"
	if n := s.fields.nearest(key.Value); n != "" {
		msg += " (balki " + n + ")"
	}
	c.fields = append(c.fields, fieldProblem{c.at(key.Pos(), "%s", msg), s.fields})
}

func (c *fieldChecker) at(pos parser.Pos, format string, args ...any) ScriptProblem {
	p := c.file.Position(pos)
	return ScriptProblem{Line: p.Line, Column: p.Column, Warning: true, Message: fmt.Sprintf(format, args...)}
}

// queryPartsMax - bitta sörov matnidagi literallar çegarasi: `b := a + a; c := b + b; ...` har qadamda ikki karra ösadi.
const queryPartsMax = 200

// textParts - satr literallari (`"a" + "b"` ham); boşqa narsa aralaşsa yoki çegaradan ösa nil.
func (c *fieldChecker) textParts(e parser.Expr) []*parser.StringLit {
	switch x := e.(type) {
	case *parser.StringLit:
		return []*parser.StringLit{x}
	case *parser.ParenExpr:
		return c.textParts(x.Expr)
	case *parser.Ident:
		if s := c.env[x.Name]; s != nil {
			return s.text
		}
	case *parser.BinaryExpr:
		if x.Token == token.Add {
			if l, r := c.textParts(x.LHS), c.textParts(x.RHS); l != nil && r != nil && len(l)+len(r) <= queryPartsMax {
				return slices.Concat(l, r)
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
	if lastName(owner) != "query" || c.reassigned["query"] {
		return
	}
	root := owner // `ctx.query` - ctx parametr bölişi mumkin
	for {
		p, ok := root.(*parser.SelectorExpr)
		if !ok {
			break
		}
		root = p.Expr
	}
	if id, ok := root.(*parser.Ident); ok {
		if s := c.env[id.Name]; s != nil && s.own {
			return // skriptning öz map'i yoki moduldagi şu nomli funksiya
		}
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

// textPos - sörov matnidagi joyni (qator va belgi, 1 dan) skriptdagi joyga aylantiradi: xato qaysi literalda bölsa, öşaniki.
// Qoçirma belgili satrda ustun aniq bölmaydi - literal boşi körsatiladi. Skriptda ustun, Tengo xatolaridagidek, baytda.
func (c *fieldChecker) textPos(parts []*parser.StringLit, line, col int) (int, int) {
	for i, p := range parts {
		breaks := strings.Count(p.Value, "\n")
		last := p.Value[strings.LastIndexByte(p.Value, '\n')+1:]
		if i < len(parts)-1 && (line > breaks+1 || line == breaks+1 && col > utf8.RuneCountInString(last)) {
			line -= breaks
			if line == 1 {
				col -= utf8.RuneCountInString(last)
			}
			continue
		}
		at := c.file.Position(p.Pos())
		if line < 1 || strings.HasPrefix(p.Literal, `"`) && strings.Contains(p.Literal, `\`) {
			return at.Line, at.Column
		}
		row := []rune(strings.Split(p.Value, "\n")[min(line, breaks+1)-1])
		col = 1 + len(string(row[:max(0, min(col-1, len(row)))]))
		if line == 1 {
			return at.Line, at.Column + col
		}
		return at.Line + line - 1, col
	}
	return 1, 1
}
