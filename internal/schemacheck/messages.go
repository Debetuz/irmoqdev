package schemacheck

import (
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/Debetuz/irmoqdev/businesslogic"
)

// PlainMessages - faqat bitta tilda yozilgan foydalanuvçi xabarlari (reject, user_message, ask): "fayl:qator". HTTP servis va
// testlar kirmaydi - ularning javobini odam emas, dastur öqiydi.
func PlainMessages(fsys fs.FS) []string {
	var out []string
	tree := treeReader(fsys)
	for _, rel := range scriptFiles(fsys) {
		if dir, _, _ := strings.Cut(rel, "/"); dir == "http_services" || dir == "tests" {
			continue
		}
		data, err := fs.ReadFile(fsys, rel)
		if err != nil {
			continue
		}
		if strings.EqualFold(path.Ext(rel), ".tengo") {
			for _, l := range businesslogic.PlainMessages(string(data)) {
				out = append(out, fmt.Sprintf("%s:%d", rel, l))
			}
			continue
		}
		lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
		for _, sc := range Scripts(tree(rel), rel) {
			if sc.File != "" {
				continue // öz faylida
			}
			for _, l := range businesslogic.PlainMessages(sc.Node.Value) {
				fl, _ := ScriptPos(sc.Node, lines, l, 1)
				out = append(out, fmt.Sprintf("%s:%d", rel, fl))
			}
		}
	}
	return out
}
