package api

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Tarix oynasi «Amal» ustunida `t("history." + action)` ni körsatadi (api/ui/app.js): server yozadigan har bir amal nomining
// tört tilda matni bölişi kerak, aks holda foydalanuvçi kalitning özini köradi (O20).
func TestHistoryActions_Translated(t *testing.T) {
	actions := writtenActions(t, apiSources(t), parseDir(t, filepath.Join("..", "document")), parseDir(t, filepath.Join("..", "posting")))
	for _, must := range []string{"create", "post", "unmark", "state_off", "approval_submit", "approval_reject", "approval_reset", "external_manual"} {
		if !slices.Contains(actions, must) {
			t.Errorf("koddan %q topilmadi: qidiruv buzilgan (%v)", must, actions)
		}
	}
	for _, lang := range []string{"en", "ru", "uz-Cyrl", "uz-Latn"} {
		data, err := os.ReadFile("ui/i18n/" + lang + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var texts map[string]string
		if err := json.Unmarshal(data, &texts); err != nil {
			t.Fatalf("%s: %v", lang, err)
		}
		for _, a := range actions {
			if texts["history."+a] == "" {
				t.Errorf("%s: history.%s yöq", lang, a)
			}
		}
	}
}

// Amal nomi qanday yozilmasin topiladi: kalit nomisiz literal, körsatkiç, boşqa nomdagi özgaruvçi. Aniqlab bölmagani - xato.
func TestHistoryActions_Found(t *testing.T) {
	const head = "package api\nimport \"github.com/Debetuz/irmoqdev/storage\"\nfunc f(ev storage.ObjectEvent, other struct{ Action string }, x string) {\n"
	for body, want := range map[string]string{
		`updated := &ev; updated.Action = "a"`:                       "a",
		`e2 := storage.ObjectEvent{}; e2.Kind, e2.Action = x, "a"`:   "a",
		`_ = []*storage.ObjectEvent{{Action: "a"}, {Action: "b"}}`:   "a b",
		`_ = storage.ObjectEvent{"1", "document", "Deal", "2", "a"}`: "a",
		`(ev.Action) = "a"`:                           "a",
		`name := "a"; (name) = "b"; ev.Action = name`: "a b",
		`for _, ev.Action = range []string{"a"} {}`:   "?",
		`other.Action = "a"; _ = ev.Action`:           "",
		`p := &ev.Action; *p = "a"`:                   "?",
		`ev.Action = x + "a"`:                         "?",
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "f.go", head+body+"\n}", 0)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		probe := &unresolved{}
		if got = strings.Join(writtenActions(probe, []*ast.File{file}), " "); probe.n > 0 {
			got = "?"
		}
		if got != want {
			t.Errorf("%s: %q, kutilgan %q", body, got, want)
		}
	}
}

type actionsT interface {
	Helper()
	Errorf(format string, args ...any)
	Fatal(args ...any)
}

type unresolved struct{ n int }

func (u *unresolved) Helper()               {}
func (u *unresolved) Errorf(string, ...any) { u.n++ }
func (u *unresolved) Fatal(args ...any)     { panic(args) }

var historyFset = token.NewFileSet()

func parseDir(t actionsT, dir string) (out []*ast.File) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(historyFset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, file)
	}
	return out
}

func apiSources(t *testing.T) []*ast.File { return parseDir(t, ".") }

// storageOnly - faqat storage paketi haqiqiy, qolganlari böş: ObjectEvent turini bilişga şu yetadi.
type storageOnly struct{ storage *types.Package }

func (i storageOnly) Import(p string) (*types.Package, error) {
	if i.storage != nil && p == i.storage.Path() {
		return i.storage, nil
	}
	pkg := types.NewPackage(p, path.Base(p))
	pkg.MarkComplete()
	return pkg, nil
}

// writtenActions - ObjectEvent.Action va ObjectAction.Action ga yoziladigan hamma qiymatlar, koddan; yozuv joyi maydonning turi böyiça topiladi. Qiymat
// funksiya parametri bölsa (logged, externalEvent, ...), şu funksiya çaqiruvlaridagi argument olinadi. Qiymatini aniqlab
// bölmaydigan joy - test xatosi.
func writtenActions(t actionsT, pkgs ...[]*ast.File) []string {
	fset, ignore := historyFset, func(error) {}
	conf := types.Config{Importer: storageOnly{}, Error: ignore}
	store, _ := conf.Check("github.com/Debetuz/irmoqdev/storage", fset, parseDir(t, filepath.Join("..", "storage")), nil)
	conf.Importer = storageOnly{store}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
	for i, files := range pkgs {
		_, _ = conf.Check(fmt.Sprintf("p%d", i), fset, files, info)
	}
	fields := map[types.Object]int{} // Action maydoni -> tartibi
	fieldOf := func(typ types.Type) (*types.Var, int) {
		if named, ok := typ.(*types.Named); ok && named.Obj().Pkg() == store && (named.Obj().Name() == "ObjectEvent" || named.Obj().Name() == "ObjectAction") {
			st := named.Underlying().(*types.Struct)
			for i := range st.NumFields() {
				if st.Field(i).Name() == "Action" {
					return st.Field(i), i
				}
			}
		}
		return nil, -1
	}
	for _, name := range []string{"ObjectEvent", "ObjectAction"} {
		v, i := fieldOf(store.Scope().Lookup(name).Type())
		if v == nil {
			t.Fatal(name + ".Action yöq")
		}
		fields[v] = i
	}
	isAction := func(e ast.Expr) bool {
		sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Action" {
			return false
		}
		if s := info.Selections[sel]; s != nil {
			_, ok := fields[s.Obj()]
			return ok
		}
		t.Errorf("%s: .Action qaysi turniki - nomaʼlum", fset.Position(e.Pos()))
		return false
	}
	type fn struct {
		name string
		typ  *ast.FuncType
		body *ast.BlockStmt
	}
	var fns []fn
	for _, file := range slices.Concat(pkgs...) {
		for _, d := range file.Decls {
			if d, ok := d.(*ast.FuncDecl); ok && d.Body != nil {
				fns = append(fns, fn{d.Name.Name, d.Type, d.Body})
			}
		}
	}
	found, recorders := map[string]bool{}, map[string]int{} // funksiya -> amal nomi neçançi argument
	var resolve func(at ast.Node, e ast.Expr, scope []fn)
	resolve = func(at ast.Node, e ast.Expr, scope []fn) {
		switch x := e.(type) {
		case *ast.BasicLit:
			s, err := strconv.Unquote(x.Value)
			if err != nil {
				t.Fatal(err)
			}
			found[s] = true
			return
		case *ast.IndexExpr: // map[string]string{...}[tur]
			if m, ok := x.X.(*ast.CompositeLit); ok {
				for _, el := range m.Elts {
					resolve(at, el.(*ast.KeyValueExpr).Value, scope)
				}
				return
			}
		case *ast.Ident:
			for _, f := range slices.Backward(scope) {
				n := 0
				for _, p := range f.typ.Params.List {
					for _, name := range p.Names {
						if name.Name == x.Name {
							recorders[f.name] = n
							return
						}
						n++
					}
				}
				seen := false
				ast.Inspect(f.body, func(n ast.Node) bool {
					if a, ok := n.(*ast.AssignStmt); ok && len(a.Lhs) == len(a.Rhs) {
						for i, l := range a.Lhs {
							if id, ok := ast.Unparen(l).(*ast.Ident); ok && id.Name == x.Name {
								seen = true
								resolve(a, a.Rhs[i], scope)
							}
						}
					}
					return true
				})
				if seen {
					return
				}
			}
		}
		t.Errorf("%s: tarix amali nomini koddan aniqlab bölmadi", fset.Position(at.Pos()))
	}
	// visit - har tugun, uni öragan funksiyalar bilan (nomli va `x := func(...)`).
	var visit func(f fn, scope []fn, do func(n ast.Node, scope []fn))
	visit = func(f fn, scope []fn, do func(n ast.Node, scope []fn)) {
		scope = append(slices.Clip(scope), f)
		ast.Inspect(f.body, func(n ast.Node) bool {
			if a, ok := n.(*ast.AssignStmt); ok && len(a.Lhs) == 1 && len(a.Rhs) == 1 {
				id, named := a.Lhs[0].(*ast.Ident)
				if lit, ok := a.Rhs[0].(*ast.FuncLit); ok && named {
					visit(fn{id.Name, lit.Type, lit.Body}, scope, do)
					return false
				}
			}
			if n != nil {
				do(n, scope)
			}
			return true
		})
	}
	all := func(do func(n ast.Node, scope []fn)) {
		for _, f := range fns {
			visit(f, nil, do)
		}
	}
	all(func(n ast.Node, scope []fn) {
		switch x := n.(type) {
		case *ast.CompositeLit:
			typ := info.Types[x].Type
			if p, ok := typ.(*types.Pointer); ok { // []*ObjectEvent{{...}}
				typ = p.Elem()
			}
			_, field := fieldOf(typ)
			if field < 0 {
				return
			}
			for i, el := range x.Elts {
				if kv, ok := el.(*ast.KeyValueExpr); !ok && i == field {
					resolve(x, el, scope)
				} else if ok && kv.Key.(*ast.Ident).Name == "Action" {
					resolve(x, kv.Value, scope)
				}
			}
		case *ast.AssignStmt:
			for i, l := range x.Lhs {
				if !isAction(l) {
					continue
				}
				if len(x.Lhs) != len(x.Rhs) || x.Tok != token.ASSIGN {
					t.Errorf("%s: tarix amali nomini koddan aniqlab bölmadi", fset.Position(x.Pos()))
					continue
				}
				resolve(x, x.Rhs[i], scope)
			}
		case *ast.RangeStmt:
			if isAction(x.Key) || isAction(x.Value) {
				t.Errorf("%s: tarix amali nomini koddan aniqlab bölmadi", fset.Position(x.Pos()))
			}
		case *ast.UnaryExpr: // körsatkiç orqali yozilgani körinmaydi
			if x.Op == token.AND && isAction(x.X) {
				t.Errorf("%s: ObjectEvent.Action manzili olingan, yozilgan qiymatni aniqlab bölmaydi", fset.Position(x.Pos()))
			}
		}
	})
	for before := -1; before != len(recorders); { // yozuvçini çaqirgan funksiya ham parametrini uzatişi mumkin
		before = len(recorders)
		all(func(n ast.Node, scope []fn) {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return
			}
			name := ""
			switch f := call.Fun.(type) {
			case *ast.Ident:
				name = f.Name
			case *ast.SelectorExpr:
				name = f.Sel.Name
			}
			if i, ok := recorders[name]; ok && i < len(call.Args) {
				resolve(call, call.Args[i], scope)
			}
		})
	}
	return slices.Sorted(maps.Keys(found))
}
