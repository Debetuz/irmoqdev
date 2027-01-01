package businesslogic

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/d5/tengo/v2/parser"

	"github.com/Debetuz/irmoqdev/metadata"
)

// ExternalRequestError - amal hali tasdiqlanmagan (ProcessorContext.Preparing), skript esa taşqi tizimga özgartiradigan sörov yubormoqçi
// edi. Sörov ketmagan, skript şu joyda töxtagan. Request - "POST <manzil nomi> <yöl>": foydalanuvçiga körsatiladi, sörov qatori yöq
// (unda kalit bölişi mumkin).
type ExternalRequestError struct{ Request string }

func (e *ExternalRequestError) Error() string {
	return "tasdiqlaşdan oldin taşqi tizimga yuborilmaydi: " + e.Request
}

// holdExternal - tayyorlaş bosqiçida GET dan boşqasi töxtatiladi.
func holdExternal(preparing bool, method, target, path string) error {
	if !preparing || method == http.MethodGet {
		return nil
	}
	path, _, _ = strings.Cut(path, "?")
	return &ExternalRequestError{Request: strings.TrimSpace(method + " " + target + " " + path)}
}

// CheckAITool - `ai_tool` ning `mode: read` skripti taşqi tizimga yozadimi: bunday çaqiruv bajarilganda rad etiladi (O143). Modul
// içidagi çaqiruv va özgaruvçidagi metod körinmaydi.
func CheckAITool(p *metadata.ProcessorDef, src string) []ScriptProblem {
	if p == nil || p.AITool == nil || p.AITool.Mode == metadata.AIToolWrite {
		return nil
	}
	f, file, err := parseTengo(src)
	if err != nil {
		return nil
	}
	var out []ScriptProblem
	walkTengo(f, func(n parser.Node) {
		x, ok := n.(*parser.CallExpr)
		if !ok {
			return
		}
		fn, ok := x.Func.(*parser.SelectorExpr)
		if !ok {
			return
		}
		if id, ok := fn.Expr.(*parser.Ident); !ok || id.Name != "http" {
			return
		}
		switch lastName(fn) {
		case "post":
		case "call":
			if len(x.Args) < 2 {
				return
			}
			m, ok := x.Args[1].(*parser.StringLit)
			if !ok || strings.EqualFold(strings.TrimSpace(m.Value), http.MethodGet) {
				return
			}
		default:
			return
		}
		pos := file.Position(x.Pos())
		out = append(out, ScriptProblem{Line: pos.Line, Column: pos.Column, Warning: true, Message: fmt.Sprintf(
			"Processor.%s: ai_tool mode: read - SI asbobi taşqi tizimga faqat GET yuboradi, bu çaqiruv rad etiladi (boşqa tizimni özgartiradigan asbob - mode: write, u tasdiqdan keyin yuboradi)", p.Name)})
	})
	return out
}
