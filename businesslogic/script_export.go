package businesslogic

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/d5/tengo/v2"
	"github.com/d5/tengo/v2/parser"
)

// NewScript - skriptni platforma yordamchilari (decimal, irmoq/text/json modullari) va sxemaning umumiy
// modullari (`modules/*.tengo`) bilan tayyorlaydi. Konfiguratsiya testlari (`irmoq test`, B78) shu orqali
// modul funksiyalarini to'g'ridan-to'g'ri sinaydi.
func NewScript(reg *metadata.SchemaRegistry, src string) *tengo.Script {
	return newScript(reg, src).Script
}

// MarkCallLines - `name.x` va `name["x"]` murojaatlarini `marker(<qator>).x` ga aylantiradi: Tengo'da Go funksiyasi
// qaysi qatordan çaqirilganini bilmaydi, `irmoq test` esa yiqilgan tekşiruv joyini körsatişi kerak. Qatorlar
// siljimaydi; tahlil bölmaydigan matn özgarmaydi (xatosini kompilyator aytadi).
func MarkCallLines(src, name, marker string) string {
	f, file, err := parseTengo(src)
	if err != nil {
		return src
	}
	marks := map[int]int{} // siljiş -> qator
	walkTengo(f, func(n parser.Node) {
		var target parser.Expr
		switch x := n.(type) {
		case *parser.SelectorExpr:
			target = x.Expr
		case *parser.IndexExpr:
			target = x.Expr
		}
		if id, ok := target.(*parser.Ident); ok && id != nil && id.Name == name {
			marks[file.Offset(id.Pos())] = file.Position(id.Pos()).Line
		}
	})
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
