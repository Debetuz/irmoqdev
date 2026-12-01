package query

import (
	"fmt"
	"strings"
	"unicode"
)

// Pos — manba matnidagi joy (1 dan boshlanadi; ustun — belgilar (rune) bo'yicha).
type Pos struct{ Line, Col int }

func (p Pos) String() string { return fmt.Sprintf("%d:%d", p.Line, p.Col) }

// SyntaxError — leksika/parser xatosi, aniq joy bilan.
type SyntaxError struct {
	Pos Pos
	Msg string
}

func (e *SyntaxError) Error() string { return fmt.Sprintf("so'rov %s: %s", e.Pos, e.Msg) }

type tokKind int

const (
	tEOF     tokKind = iota
	tIdent           // identifikator (oddiy yoki "qo'shtirnoqli")
	tKeyword         // zaxiralangan so'z; text — KATTA HARFDA
	tInt
	tDecimal
	tString // text — dekodlangan matn
	tParam  // text — nom (& belgisisiz)
	tPunct
)

type token struct {
	kind tokKind
	text string
	pos  Pos
}

// reserved — oddiy (qo'shtirnoqsiz) identifikator sifatida ishlatib bo'lmaydigan so'zlar.
// Sxemada shunday nomli obyekt bo'lsa: Catalog."Order".
var reserved = map[string]bool{
	"SELECT": true, "DISTINCT": true, "FROM": true, "WHERE": true, "GROUP": true, "BY": true, "HAVING": true,
	"ORDER": true, "UNION": true, "ALL": true, "AS": true, "JOIN": true, "INNER": true, "LEFT": true,
	"RIGHT": true, "FULL": true, "OUTER": true, "ON": true, "AND": true, "OR": true, "NOT": true, "IN": true,
	"BETWEEN": true, "LIKE": true, "IS": true, "NULL": true, "TRUE": true, "FALSE": true, "CASE": true,
	"WHEN": true, "THEN": true, "ELSE": true, "END": true, "EXISTS": true, "ASC": true, "DESC": true,
	"LIMIT": true, "OFFSET": true, "TOTALS": true, "OVERALL": true,
}

func isIdentStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }
func isIdentPart(r rune) bool  { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// lex — manba matnini tokenlarga ajratadi; oxirgi token doim tEOF.
func lex(src string) ([]token, error) {
	rs := []rune(src)
	var toks []token
	line, col := 1, 1
	i := 0
	adv := func() rune {
		r := rs[i]
		i++
		if r == '\n' {
			line++
			col = 1
		} else {
			col++
		}
		return r
	}
	at := func(k int) rune {
		if i+k < len(rs) {
			return rs[i+k]
		}
		return 0
	}

	for i < len(rs) {
		r := rs[i]
		pos := Pos{line, col}
		switch {
		case r == ' ' || r == '\t' || r == '\r' || r == '\n':
			adv()

		case r == '-' && at(1) == '-':
			for i < len(rs) && rs[i] != '\n' {
				adv()
			}

		case r == '/' && at(1) == '*':
			adv()
			adv()
			closed := false
			for i < len(rs) {
				if rs[i] == '*' && at(1) == '/' {
					adv()
					adv()
					closed = true
					break
				}
				adv()
			}
			if !closed {
				return nil, &SyntaxError{pos, "izoh yopilmagan (*/ kutilgan edi)"}
			}

		case isIdentStart(r):
			var b strings.Builder
			for i < len(rs) && isIdentPart(rs[i]) {
				b.WriteRune(adv())
			}
			word := b.String()
			if up := strings.ToUpper(word); reserved[up] {
				toks = append(toks, token{tKeyword, up, pos})
			} else {
				toks = append(toks, token{tIdent, word, pos})
			}

		case r >= '0' && r <= '9':
			var b strings.Builder
			for i < len(rs) && rs[i] >= '0' && rs[i] <= '9' {
				b.WriteRune(adv())
			}
			kind := tInt
			if at(0) == '.' && at(1) >= '0' && at(1) <= '9' {
				b.WriteRune(adv())
				for i < len(rs) && rs[i] >= '0' && rs[i] <= '9' {
					b.WriteRune(adv())
				}
				kind = tDecimal
			}
			if i < len(rs) && isIdentPart(rs[i]) {
				return nil, &SyntaxError{Pos{line, col}, fmt.Sprintf("raqam %q dan keyin harf yoki raqam belgisi kelmasligi kerak", b.String())}
			}
			toks = append(toks, token{kind, b.String(), pos})

		case r == '\'':
			adv()
			var b strings.Builder
			closed := false
			for i < len(rs) {
				c := adv()
				if c == '\'' {
					if i < len(rs) && rs[i] == '\'' { // '' — qo'shtirnoq belgisining o'zi
						adv()
						b.WriteRune('\'')
						continue
					}
					closed = true
					break
				}
				b.WriteRune(c)
			}
			if !closed {
				return nil, &SyntaxError{pos, "satr yopilmagan (' kutilgan edi)"}
			}
			toks = append(toks, token{tString, b.String(), pos})

		case r == '"':
			adv()
			var b strings.Builder
			closed := false
			for i < len(rs) {
				c := adv()
				if c == '"' {
					if i < len(rs) && rs[i] == '"' {
						adv()
						b.WriteRune('"')
						continue
					}
					closed = true
					break
				}
				b.WriteRune(c)
			}
			if !closed {
				return nil, &SyntaxError{pos, "qo'shtirnoqli identifikator yopilmagan (\" kutilgan edi)"}
			}
			if b.Len() == 0 {
				return nil, &SyntaxError{pos, "bo'sh identifikator"}
			}
			toks = append(toks, token{tIdent, b.String(), pos})

		case r == '&':
			adv()
			if i >= len(rs) || !isIdentStart(rs[i]) {
				return nil, &SyntaxError{pos, "& dan keyin parametr nomi kutilgan edi"}
			}
			var b strings.Builder
			for i < len(rs) && isIdentPart(rs[i]) {
				b.WriteRune(adv())
			}
			toks = append(toks, token{tParam, b.String(), pos})

		case r == '<' && (at(1) == '>' || at(1) == '='), r == '>' && at(1) == '=', r == '!' && at(1) == '=':
			a := adv()
			b := adv()
			op := string(a) + string(b)
			if op == "!=" {
				op = "<>"
			}
			toks = append(toks, token{tPunct, op, pos})

		case strings.ContainsRune("(),.*+-/%=<>;", r):
			adv()
			toks = append(toks, token{tPunct, string(r), pos})

		default:
			return nil, &SyntaxError{pos, fmt.Sprintf("tushunarsiz belgi %q", r)}
		}
	}
	toks = append(toks, token{tEOF, "", Pos{line, col}})
	return toks, nil
}
