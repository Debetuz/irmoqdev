package schemacheck

import (
	"io/fs"
	"path"
	"strings"

	"github.com/Debetuz/irmoqdev/businesslogic"
)

// ModuleUse - `import("nom")` turgan joy.
type ModuleUse struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
	Script string `json:"script,omitempty"` // YAML içidagi skript: before_write, on_change.item, ...
}

// ModuleUses - modul import qilingan hamma joy: YAML içidagi skriptlar, .tengo fayllar va boşqa modullar. Izoh va satr
// içidagi "import" hisobga olinmaydi (skaner tokenlari böyiça).
func ModuleUses(fsys fs.FS, module string) []ModuleUse {
	out := []ModuleUse{}
	tree := treeReader(fsys)
	for _, rel := range scriptFiles(fsys) {
		data, err := fs.ReadFile(fsys, rel)
		if err != nil || !strings.Contains(string(data), "import") {
			continue
		}
		if strings.EqualFold(path.Ext(rel), ".tengo") {
			for _, im := range businesslogic.ModuleImports(string(data)) {
				if im.Name == module {
					out = append(out, ModuleUse{Path: rel, Line: im.Line, Column: im.Column})
				}
			}
			continue
		}
		lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
		for _, sc := range Scripts(tree(rel), rel) {
			if sc.File != "" {
				continue // öz faylida
			}
			for _, im := range businesslogic.ModuleImports(sc.Node.Value) {
				if im.Name == module {
					line, col := ScriptPos(sc.Node, lines, im.Line, im.Column)
					out = append(out, ModuleUse{Path: rel, Line: line, Column: col, Script: strings.Join(sc.Path, ".")})
				}
			}
		}
	}
	return out
}
