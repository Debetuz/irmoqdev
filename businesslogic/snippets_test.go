package businesslogic

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/d5/tengo/v2/parser"
	"github.com/d5/tengo/v2/token"
)

var snippetStop = regexp.MustCompile(`\$\{\d+(?::([^}]*))?\}|\$\d+`)

// Har namuna - töğri Tengo va faqat körsatilgan kontekstlarda bor nomlarni işlatadi.
func TestSnippets(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range Snippets {
		if seen[s.ID] {
			t.Errorf("%s: takroriy id", s.ID)
		}
		seen[s.ID] = true
		placeholders := map[string]bool{}
		src := snippetStop.ReplaceAllStringFunc(s.Body, func(m string) string {
			def := ""
			if g := snippetStop.FindStringSubmatch(m); g[1] != "" {
				def = g[1]
				placeholders[def] = true
			}
			return def
		})
		f, _, err := parseTengo(src)
		if err != nil {
			t.Errorf("%s: %v\n%s", s.ID, err, src)
			continue
		}
		if out, err := FormatScript(src); err != nil || out != strings.ReplaceAll(src, "\t\n", "\n") {
			t.Errorf("%s: tekislanmagan: %q %v", s.ID, out, err)
		}
		local := map[string]bool{}
		walkTengo(f, func(n parser.Node) {
			switch x := n.(type) {
			case *parser.AssignStmt:
				if x.Token == token.Define {
					for _, l := range x.LHS {
						if id, ok := l.(*parser.Ident); ok {
							local[id.Name] = true
						}
					}
				}
			case *parser.ForInStmt:
				for _, id := range []*parser.Ident{x.Key, x.Value} {
					if id != nil {
						local[id.Name] = true
					}
				}
			}
		})
		walkTengo(f, func(n parser.Node) {
			id, ok := n.(*parser.Ident)
			if !ok || local[id.Name] || id.Name == "_" {
				return
			}
			// Kiritiladigan joydagi söz ham çinakam nom bölsa (id, user), şu kontekstda işlaşi kerak.
			if placeholders[id.Name] && !slices.ContainsFunc(LangRef, func(it LangItem) bool { return it.Name == id.Name && it.Kind != "method" }) {
				return
			}
			for _, ctx := range s.Contexts {
				if !slices.ContainsFunc(LangRef, func(it LangItem) bool {
					return it.Name == id.Name && it.Kind != "method" && (len(it.Contexts) == 0 || slices.Contains(it.Contexts, ctx))
				}) {
					t.Errorf("%s: %q nomi %q kontekstida yöq", s.ID, id.Name, ctx)
				}
			}
		})
	}
}
