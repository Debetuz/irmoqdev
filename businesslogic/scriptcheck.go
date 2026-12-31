package businesslogic

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/d5/tengo/v2"
	"github.com/d5/tengo/v2/parser"
	"github.com/d5/tengo/v2/token"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Skript matnini işga tuşirmasdan tekşiriş (Konfigurator "xato qatorda" va `irmoq check`, 2026-12-26). Sxema
// yuklanişi skriptlarni kompilyatsiya qilmaydi - sintaksis xatosi avval faqat ötkazişda körinardi.

// ScriptProblem - skriptdagi bitta muammo. Qator va ustun 1 dan, skript matniga nisbatan.
type ScriptProblem struct {
	Line, Column int
	Warning      bool   // nomaʼlum nom: bajarilganda xato, lekin global rejimga bog'liq bölişi mumkin
	Name         string // nomaʼlum nomning özi (Warning yoki modulda)
	Message      string
	Contexts     []string // nom platformaniki, lekin bu skriptda yöq: u bor joylar ("processor", "posting (document_extension)")
}

var unresolvedRe = regexp.MustCompile(`unresolved reference '([^']+)'`)

var redeclaredRe = regexp.MustCompile(`'([^']+)' redeclared in this block`)

func without(list []string, name string) []string {
	out := make([]string, 0, len(list))
	for _, x := range list {
		if x != name {
			out = append(out, x)
		}
	}
	return out
}

const mainScriptFile = "(main)"

// LangGlobals - til maʼlumotnomasidagi barça global nomlar (turi nomaʼlum skript uçun; turi maʼlumida - ScriptPlace).
func LangGlobals() []string {
	var out []string
	for _, it := range LangRef {
		if it.Kind == "global" {
			out = append(out, it.Name)
		}
	}
	return out
}

// CheckScript - bitta skript (YAML içidagi matn yoki test): sintaksis xatolari va nomaʼlum nomlar. modules -
// sxemaning umumiy modullari, globals - skriptda körinadigan nomlar.
func CheckScript(modules map[string]string, src string, globals []string) []ScriptProblem {
	return checkSource(schemaScript(modules), src, globals, mainScriptFile, false, func(p *ScriptProblem) { p.Warning = p.Name != "" })
}

// CheckModule - `modules/<name>.tengo`: modul global'larni körmaydi, şuning uçun nomaʼlum nom ham aniq xato.
func CheckModule(modules map[string]string, name, src string) []ScriptProblem {
	mm := make(map[string]string, len(modules)+1)
	for k, v := range modules {
		mm[k] = v
	}
	mm[name] = src
	if out := checkSource(schemaScript(mm), `m := import("`+name+`")`, nil, name, false, func(*ScriptProblem) {}); len(out) > 0 {
		return out
	}
	// Aylana import: kompilyator uni siklning boşqa modulida körsatadi va yuqorida taşlab yuboriladi (u modulda esa
	// aksinça), şuning uçun sikl alohida izlanadi - har qatnaşçida öz `import` qatorida aytiladi.
	for _, im := range ModuleImports(src) {
		if path := importPath(mm, im.Name, name, map[string]bool{}); path != nil {
			return []ScriptProblem{{Line: im.Line, Column: im.Column, Message: "modullar bir-birini aylana çaqiradi: " +
				strings.Join(append([]string{name}, path...), " -> ") + ". Umumiy funksiyalarni uçinçi modulga çiqaring"}}
		}
	}
	return nil
}

// ModuleImport - bitta `import("nom")`: kengaytmasiz nom va `import` sözining joyi.
type ModuleImport struct {
	Name         string
	Line, Column int
}

// ModuleImports - matndagi `import("nom")` lar (izoh va satr içidagisi emas).
func ModuleImports(src string) []ModuleImport {
	file := parser.NewFileSet().AddFile("module", -1, len(src))
	sc := parser.NewScanner(file, []byte(src), func(parser.SourceFilePos, string) {}, 0)
	var out []ModuleImport
	var at parser.Pos
	step := 0 // 1 - import, 2 - import(
	for {
		tok, lit, pos := sc.Scan()
		switch {
		case tok == token.EOF:
			return out
		case tok == token.Import:
			at, step = pos, 1
		case step == 1 && tok == token.LParen:
			step = 2
		case step == 2 && tok == token.String:
			if n, err := strconv.Unquote(lit); err == nil {
				p := file.Position(at)
				out = append(out, ModuleImport{Name: strings.TrimSuffix(n, ".tengo"), Line: p.Line, Column: p.Column})
			}
			step = 0
		default:
			step = 0
		}
	}
}

// importPath - from modulidan to moduligaça import zanjiri (ikkalasi bilan); yöl bölmasa nil.
func importPath(modules map[string]string, from, to string, seen map[string]bool) []string {
	src, ok := modules[from]
	if !ok || seen[from] {
		return nil
	}
	if from == to {
		return []string{to}
	}
	seen[from] = true
	for _, im := range ModuleImports(src) {
		if p := importPath(modules, im.Name, to, seen); p != nil {
			return append([]string{from}, p...)
		}
	}
	return nil
}

// schemaScript - oddiy skript muhiti: umumiy yordamçilar va sxema modullari.
func schemaScript(modules map[string]string) func(string) *tengo.Script {
	reg := &metadata.SchemaRegistry{Modules: modules}
	return func(src string) *tengo.Script { return prepareScript(reg, src, func(s string) string { return s }) }
}

// checkSource - exact: globals aynan bajarilişdagi röyxat, ya'ni şu nomli özgaruvçi (`period := 1`) ham xato.
func checkSource(prepare func(string) *tengo.Script, src string, globals []string, file string, exact bool, mark func(*ScriptProblem)) []ScriptProblem {
	known := append([]string(nil), globals...)
	if p := badLoop(src); p != nil {
		return []ScriptProblem{*p}
	}
	var out []ScriptProblem
	unknown := map[string]int{} // nomaʼlum nom -> out dagi örni
	taken := map[string]bool{}  // band nom haqida aytilgan
	// Kompilyator birinçi nomaʼlum nomda töxtaydi: nom ma'lum deb qoşilib, keyingisi izlanadi.
	for i := 0; i < 60; i++ {
		s := prepare(src)
		for _, g := range known {
			_ = s.Add(g, tengo.UndefinedValue)
		}
		_, err := compileScript(s, src)
		if err == nil {
			return out
		}
		var list parser.ErrorList
		if errors.As(err, &list) {
			for _, e := range list {
				if sameScript(e.Pos.Filename, file) {
					out = append(out, ScriptProblem{Line: e.Pos.Line, Column: e.Pos.Column, Message: e.Msg})
				}
			}
			return out
		}
		var ce *tengo.CompilerError
		if !errors.As(err, &ce) {
			return append(out, ScriptProblem{Line: 1, Column: 1, Message: err.Error()})
		}
		pos := ce.FileSet.Position(ce.Node.Pos())
		if !sameScript(pos.Filename, file) {
			return out // xato ulangan modulda - u öz faylida körsatiladi
		}
		p := ScriptProblem{Line: pos.Line, Column: pos.Column, Message: ce.Err.Error()}
		// Skript öz özgaruvçisini boşqa kontekst global'i nomi bilan atagan (row, id): şu global olib taşlanadi.
		if m := redeclaredRe.FindStringSubmatch(p.Message); m != nil {
			if i, ok := unknown[m[1]]; ok { // `total = 0`, pastda `total := 1`
				q := &out[i]
				q.Warning, q.Name, q.Contexts = false, "", nil
				q.Message = m[1] + " eʼlon qilinişidan oldin işlatilgan: avval `" + m[1] + " := ...` yozing"
				return out
			}
			if taken[m[1]] { // umumiy yordamçi (to_num): uni muhitning özi beradi, olib taşlab bölmaydi
				return out
			}
			if kept := without(known, m[1]); len(kept) < len(known) {
				known = kept
				if exact {
					p.Message = m[1] + ": bu nom band (platforma nomi yoki tabel qismi), özgaruvçiga boşqa nom bering"
					out, taken[m[1]] = append(out, p), true
				}
				continue
			}
		}
		if m := unresolvedRe.FindStringSubmatch(p.Message); m != nil {
			p.Name = m[1]
		}
		name := p.Name
		mark(&p)
		out = append(out, p)
		if name == "" || file != mainScriptFile {
			return out
		}
		known = append(known, name)
		unknown[name] = len(out) - 1
	}
	return out
}

func sameScript(got, want string) bool {
	return got == want || strings.TrimSuffix(got, ".tengo") == want
}

// ModuleFunc - modul eksport qilgan nom.
type ModuleFunc struct {
	Name   string   `json:"name"`
	Params []string `json:"params"`
	Func   bool     `json:"func"`
	Doc    string   `json:"doc,omitempty"` // tarif ustidagi izoh
	Line   int      `json:"line"`
}

// ModuleExports - modulning `export {...}` nomlari: parametrlar, izoh va tarif qatori (avtotöldiriş, F12 uçun).
// Matn tahlil qilinmasa - böş.
func ModuleExports(src string) []ModuleFunc {
	fs := parser.NewFileSet()
	file := fs.AddFile("module", -1, len(src))
	f, err := parser.NewParser(file, []byte(src), nil).ParseFile()
	if err != nil {
		return nil
	}
	lines := strings.Split(src, "\n")
	type def struct {
		pos parser.Pos
		fn  *parser.FuncLit
	}
	defs := map[string]def{}
	var exp parser.Expr
	for _, st := range f.Stmts {
		switch x := st.(type) {
		case *parser.AssignStmt:
			for i, l := range x.LHS {
				id, ok := l.(*parser.Ident)
				if !ok || i >= len(x.RHS) {
					continue
				}
				if _, dup := defs[id.Name]; dup {
					continue // birinçi tarif
				}
				fn, _ := x.RHS[i].(*parser.FuncLit)
				defs[id.Name] = def{id.Pos(), fn}
			}
		case *parser.ExportStmt:
			exp = x.Result
		}
	}
	ml, ok := exp.(*parser.MapLit)
	if !ok {
		return nil
	}
	out := make([]ModuleFunc, 0, len(ml.Elements))
	for _, e := range ml.Elements {
		d := def{pos: e.KeyPos}
		switch v := e.Value.(type) {
		case *parser.FuncLit:
			d.fn = v
		case *parser.Ident:
			if x, ok := defs[v.Name]; ok {
				d = x
			}
		}
		mf := ModuleFunc{Name: e.Key, Params: []string{}, Line: file.Position(d.pos).Line}
		if d.fn != nil {
			mf.Func = true
			for i, p := range d.fn.Type.Params.List {
				n := p.Name
				if d.fn.Type.Params.VarArgs && i == len(d.fn.Type.Params.List)-1 {
					n = "..." + n
				}
				mf.Params = append(mf.Params, n)
			}
		}
		mf.Doc = commentAbove(lines, mf.Line)
		out = append(out, mf)
	}
	return out
}

// commentAbove - line qatori ustidagi uzluksiz `//` izoh.
func commentAbove(lines []string, line int) string {
	var rev []string
	for i := line - 2; i >= 0 && i < len(lines); i-- {
		s := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(s, "//") {
			break
		}
		rev = append(rev, strings.TrimSpace(strings.TrimPrefix(s, "//")))
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return strings.Join(rev, " ")
}
