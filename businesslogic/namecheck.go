package businesslogic

import (
	"fmt"
	"strings"

	"github.com/d5/tengo/v2/parser"

	"github.com/Debetuz/irmoqdev/metadata"
)

// CheckNames - skriptdagi oçiq yozilgan nomlar sxemada bormi: `constants.nom` (`ctx.constants.nom` ham), `notify("role:Nom",
// ...)`, `dataset.put("Nom", ...)`. Bajarilganda bular xato (C-F34), bu yerda esa dastur yangilanmasdan oldin körinadi.
// Ogohlantiriş: modul öz parametrini ham `constants` deb atagan bölişi mumkin.
func CheckNames(reg *metadata.SchemaRegistry, src string) []ScriptProblem {
	f, file, err := parseTengo(src)
	if err != nil || reg == nil {
		return nil
	}
	var out []ScriptProblem
	add := func(n parser.Node, format string, args ...any) {
		p := file.Position(n.Pos())
		out = append(out, ScriptProblem{Line: p.Line, Column: p.Column, Warning: true, Message: fmt.Sprintf(format, args...)})
	}
	walkTengo(f, func(n parser.Node) {
		switch x := n.(type) {
		case *parser.SelectorExpr:
			name, ok := x.Sel.(*parser.StringLit)
			if !ok || lastName(x.Expr) != "constants" {
				return
			}
			if _, ok := reg.Constant(name.Value); !ok {
				add(x, "constants.%s: sxemada bunday konstanta yöq", name.Value)
			}
		case *parser.CallExpr:
			if len(x.Args) == 0 {
				return
			}
			arg, ok := x.Args[0].(*parser.StringLit)
			if !ok {
				return
			}
			switch fn := x.Func.(type) {
			case *parser.Ident:
				if role, ok := strings.CutPrefix(strings.TrimSpace(arg.Value), "role:"); ok && fn.Name == "notify" && !knownRole(reg, role) {
					add(arg, "notify: sxemada %q roli yöq", role)
				}
			case *parser.SelectorExpr:
				if put, ok := fn.Sel.(*parser.StringLit); ok && put.Value == "put" && lastName(fn.Expr) == "dataset" {
					if _, ok := reg.Datasets[arg.Value]; !ok {
						add(arg, "dataset.put: sxemada Dataset.%s yöq", arg.Value)
					}
				}
			}
		}
	})
	return out
}

// lastName - `constants` yoki `ctx.constants` ifodasining oxirgi nomi.
func lastName(e parser.Expr) string {
	switch x := e.(type) {
	case *parser.Ident:
		return x.Name
	case *parser.SelectorExpr:
		if s, ok := x.Sel.(*parser.StringLit); ok {
			return s.Value
		}
	}
	return ""
}
