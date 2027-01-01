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
// (unda kalit bölişi mumkin). Target - yölsiz, SI xizmatiga şu aytiladi: yölda mijoz belgisi yoki kalit bölişi mumkin.
type ExternalRequestError struct{ Target, Request string }

func (e *ExternalRequestError) Error() string {
	return "tasdiqlaşdan oldin taşqi tizimga yuborilmaydi: " + e.Target
}

// externalGate - skriptning taşqi tizimni özgartiradigan sörovlari (GET dan boşqasi) nazorati, bitta ijro uçun.
type externalGate struct {
	preparing bool   // amal hali tasdiqlanmagan: töxtatiladi
	approved  string // tasdiqlangan amal: birinçi sörov foydalanuvçi körgan ExternalRequestError.Request bilan bir xil bölsin
}

func (g *externalGate) check(method, target, path string) error {
	if method == http.MethodGet {
		return nil
	}
	path, _, _ = strings.Cut(path, "?")
	req := &ExternalRequestError{Target: method + " " + target, Request: strings.TrimSpace(method + " " + target + " " + path)}
	if g.preparing {
		return req
	}
	if g.approved != "" && g.approved != req.Request {
		return fmt.Errorf("maʼlumot tasdiqdan oldin özgargan: siz «%s» ni tasdiqladingiz, işlov esa «%s» yubormoqçi. Heç narsa yuborilmadi - amalni qaytadan tayyorlating", g.approved, req.Request)
	}
	g.approved = "" // keyingilari körsatilmagan edi
	return nil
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
