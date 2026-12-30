package api

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Tarix oynasi «Amal» ustunida `t("history." + action)` ni körsatadi (api/ui/app.js): server yozadigan har bir amal nomining
// tört tilda matni bölişi kerak, aks holda foydalanuvçi kalitning özini köradi (O20).
func TestHistoryActions_Translated(t *testing.T) {
	actions := writtenActions(t)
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

// writtenActions - ObjectEvent.Action ga yoziladigan hamma qiymatlar, koddan. Qiymat funksiya parametri bölsa (logged,
// externalEvent, ...), şu funksiya çaqiruvlaridagi argument olinadi. Qiymatini aniqlab bölmaydigan joy - test xatosi.
func writtenActions(t *testing.T) []string {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	type fn struct {
		name string
		typ  *ast.FuncType
		body *ast.BlockStmt
	}
	var fns []fn
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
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
							if id, ok := l.(*ast.Ident); ok && id.Name == x.Name {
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
			if sel, ok := x.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "ObjectEvent" {
				for _, el := range x.Elts {
					if kv := el.(*ast.KeyValueExpr); kv.Key.(*ast.Ident).Name == "Action" {
						resolve(x, kv.Value, scope)
					}
				}
			}
		case *ast.AssignStmt: // ev.Action = "..."
			if sel, ok := x.Lhs[0].(*ast.SelectorExpr); ok && sel.Sel.Name == "Action" {
				if v, ok := sel.X.(*ast.Ident); ok && v.Name == "ev" {
					resolve(x, x.Rhs[0], scope)
				}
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
