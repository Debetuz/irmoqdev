package businesslogic

// Skript matnini tekislaş (O90, 1C «Форматировать» namunasi). Faqat qator boşidagi boşliqlar va oxiridagi ortiqçasi
// özgaradi: qatorlar birlaşmaydi va bölinmaydi (debugger nuqtalari va xato qatorlari joyida qoladi), belgilar va izohlar
// tegilmaydi. Köp qatorli matn (teskari qöştirnoq) va izoh içidagi qatorlar öz holida qoladi.

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/d5/tengo/v2/parser"
	"github.com/d5/tengo/v2/token"
)

type fmtToken struct {
	tok  token.Token
	lit  string
	line int // 0 dan
}

// scanScript - izohlar bilan token'lar; qator oxiriga avtomatik qöyiladigan `;` ham kiradi.
func scanScript(src string) []fmtToken {
	file := parser.NewFileSet().AddFile("script", -1, len(src))
	sc := parser.NewScanner(file, []byte(src), nil, parser.ScanComments)
	var out []fmtToken
	for {
		tok, lit, pos := sc.Scan()
		if tok == token.EOF {
			return out
		}
		out = append(out, fmtToken{tok: tok, lit: lit, line: file.Position(pos).Line - 1})
	}
}

// autoSemi - skaner qöygan `;`: qavs va davomni aniqlaşda hisobga olinmaydi.
func (t fmtToken) autoSemi() bool { return t.tok == token.Semicolon && t.lit == "\n" }

func (t fmtToken) opens() bool {
	return t.tok == token.LBrace || t.tok == token.LParen || t.tok == token.LBrack
}

func (t fmtToken) closes() bool {
	return t.tok == token.RBrace || t.tok == token.RParen || t.tok == token.RBrack
}

// continues - qator şu token bilan tugasa, ifoda keyingi qatorda davom etadi.
func (t fmtToken) continues() bool {
	switch t.tok {
	case token.Assign, token.Define, token.AddAssign, token.SubAssign, token.MulAssign, token.QuoAssign,
		token.RemAssign, token.AndAssign, token.OrAssign, token.XorAssign, token.ShlAssign, token.ShrAssign,
		token.AndNotAssign, token.Period, token.Question, token.Colon:
		return true
	}
	return t.tok.Precedence() > token.LowestPrec
}

var errFormatChanged = errors.New("tekislaş matnni özgartirib yuborardi, asl matn qoldirildi")

// FormatScript - skriptni qavs çuqurligi böyiça tekislaydi. Tahlil bölmaydigan matn xato qaytaradi.
func FormatScript(src string) (string, error) {
	bom := ""
	if strings.HasPrefix(src, "\ufeff") {
		bom, src = "\ufeff", src[len("\ufeff"):]
	}
	if _, _, err := parseTengo(src); err != nil {
		return "", fmt.Errorf("skript tahlil qilinmadi, avval xatoni tuzating: %w", err)
	}
	toks := scanScript(src)
	lines := strings.SplitAfter(src, "\n")
	inside := make([]bool, len(lines)) // qator matn yoki izoh içida boşlanadi
	runs := make([]bool, len(lines))   // qator matn yoki izoh içida tugaydi: oxiri tegilmaydi
	byLine := make([][]fmtToken, len(lines))
	for _, t := range toks {
		if t.autoSemi() || t.line >= len(lines) {
			continue
		}
		byLine[t.line] = append(byLine[t.line], t)
		for i := 1; i <= strings.Count(t.lit, "\n") && t.line+i < len(lines); i++ {
			inside[t.line+i], runs[t.line+i-1] = true, true
		}
	}

	unit := indentUnit(lines, inside)
	var stack []int // oçiq qavslar: oçilgan qatorining darajasi
	var out strings.Builder
	level, more := 0, false
	for i, line := range lines {
		body := strings.TrimRight(line, "\r\n")
		eol := line[len(body):]
		list, skip := byLine[i], 0
		if !inside[i] {
			popped := -1
			for skip < len(list) && list[skip].closes() && len(stack) > 0 {
				popped, stack = stack[len(stack)-1], stack[:len(stack)-1]
				skip++
			}
			switch {
			case popped >= 0:
				level = popped
			case len(stack) > 0:
				level = stack[len(stack)-1] + 1
			default:
				level = 0
			}
			if more && popped < 0 {
				level++
			}
			text := strings.TrimLeft(body, " \t")
			if !runs[i] {
				text = strings.TrimRight(text, " \t")
			}
			if text != "" {
				body = strings.Repeat(unit, level) + text
			} else {
				body = ""
			}
		}
		for _, t := range list[skip:] {
			switch {
			case t.opens():
				stack = append(stack, level)
			case t.closes() && len(stack) > 0:
				stack = stack[:len(stack)-1]
			}
		}
		for j := len(list) - 1; j >= 0; j-- {
			if list[j].tok != token.Comment {
				more = list[j].continues()
				break
			}
		}
		out.WriteString(body + eol)
	}
	res := out.String()
	same := func(a, b fmtToken) bool {
		return a.tok == b.tok && strings.TrimRight(a.lit, " \t\r") == strings.TrimRight(b.lit, " \t\r")
	}
	if !slices.EqualFunc(toks, scanScript(res), same) {
		return "", errFormatChanged
	}
	return bom + res, nil
}

// indentUnit - matndagi mavjud usul: tab yoki probel (2 yoki 4). Böş matnda - 2 probel.
func indentUnit(lines []string, inside []bool) string {
	tabs, spaces, width := 0, 0, 0
	for i, l := range lines {
		switch n := len(l) - len(strings.TrimLeft(l, " ")); {
		case inside[i] || strings.TrimSpace(l) == "":
		case strings.HasPrefix(l, "\t"):
			tabs++
		case n > 0:
			spaces++
			if width == 0 || n < width {
				width = n
			}
		}
	}
	switch {
	case tabs > spaces:
		return "\t"
	case width >= 4:
		return "    "
	}
	return "  "
}
