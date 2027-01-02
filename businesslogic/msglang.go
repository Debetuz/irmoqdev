package businesslogic

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/d5/tengo/v2"
	"github.com/d5/tengo/v2/parser"
	"github.com/d5/tengo/v2/token"
)

// Köp tilli xabar (Q2, loyiha qarori 2027-01-02): reject, user_message va ask matn örniga til -> matn jadvalini ham oladi:
//
//	reject({ru: "Недостаточно товара", "uz-Cyrl": "Товар етарли эмас", en: "Not enough stock"})
//
// Til - amalni bajarayotgan foydalanuvçiniki (sörov bilan keladi). Jadvalda u bölmasa: şu tilning boşqa yozuvi, keyin dastur
// tili (`-lang`), oxirida alifbo böyiça birinçisi. Oddiy matn avvalgidek hammaga bir xil çiqadi.

type langKey struct{}

type langPair struct{ lang, main string }

// WithLang - skript xabarlari tili: foydalanuvçiniki va u topilmasa işlatiladigan dastur tili.
func WithLang(ctx context.Context, lang, main string) context.Context {
	return context.WithValue(ctx, langKey{}, langPair{lang, main})
}

func langOf(ctx context.Context) langPair {
	if ctx == nil {
		return langPair{}
	}
	l, _ := ctx.Value(langKey{}).(langPair)
	return l
}

// messageText - xabar argumenti: matn yoki til -> matn jadvali (unda matn böş qaytadi). fn - xato matni uçun funksiya nomi.
func messageText(fn string, v tengo.Object) (string, map[string]string, error) {
	switch v.(type) {
	case *tengo.String, *tengo.Map, *tengo.ImmutableMap:
	default:
		return "", nil, fmt.Errorf("%s: matn yoki {ru: \"...\", en: \"...\"} kutilgan, %s berildi", fn, v.TypeName())
	}
	text, langs, err := langText(v)
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", fn, err)
	}
	return text, langs, nil
}

// langText - matn yoki til -> matn jadvali; jadval bölsa birinçi qiymat - alifbo böyiça birinçi til.
func langText(v tengo.Object) (string, map[string]string, error) {
	var m map[string]tengo.Object
	switch x := v.(type) {
	case *tengo.Map:
		m = x.Value
	case *tengo.ImmutableMap:
		m = x.Value
	default:
		s, _ := tengo.ToString(v)
		return s, nil, nil
	}
	out := make(map[string]string, len(m))
	for k, o := range m {
		s, ok := tengo.ToString(o)
		if !ok || strings.TrimSpace(s) == "" {
			return "", nil, fmt.Errorf("%q tilidagi matn bo'sh", k)
		}
		out[k] = s
	}
	if len(out) == 0 {
		return "", nil, fmt.Errorf("matn jadvali bo'sh: {\"uz-Cyrl\": \"...\", ru: \"...\"}")
	}
	return pickLang(out, "", ""), out, nil
}

// relabel - rad etiş xatosini ctx dagi tilga ötkazadi: err.Error() jurnal va fon işi tarixiga ham tuşadi.
func (e *RejectError) relabel(ctx context.Context, err error) error {
	text := e.Translate(ctx, err.Error())
	if e.Message = e.In(ctx); text == err.Error() {
		return err
	}
	return &relabeled{text, err}
}

// Translate - xato zanjiri matnidagi xabarni ctx dagi tilga almaştiradi: Tengo zanjirni xato çiqqan payt, til hali
// maʼlum bölmaganda yozadi. Xabar boşidagi matni bilan birga qidiriladi: qisqa xabar zanjirning boşqa joyiga ham öxşaşi mumkin.
func (e *RejectError) Translate(ctx context.Context, chain string) string {
	return strings.ReplaceAll(chain, e.Error(), (&RejectError{Message: e.In(ctx)}).Error())
}

type relabeled struct {
	text string
	err  error
}

func (e *relabeled) Error() string { return e.text }
func (e *relabeled) Unwrap() error { return e.err }

// pickLang - aniq til (uz-Latn-UZ -> uz-Latn -> uz), keyin şu tilning boşqa yozuvi (uz-Latn -> uz-Cyrl), keyin asosiy til,
// oxirida alifbo böyiça birinçisi.
func pickLang(m map[string]string, lang, main string) string {
	tags := make([]string, 0, len(m))
	for k := range m {
		tags = append(tags, k)
	}
	slices.Sort(tags)
	for _, want := range []string{lang, main} {
		for t := want; t != ""; {
			if s, ok := m[t]; ok {
				return s
			}
			t = t[:max(strings.LastIndexByte(t, '-'), 0)]
		}
		base, _, _ := strings.Cut(want, "-")
		for _, k := range tags {
			if b, _, _ := strings.Cut(k, "-"); want != "" && b == base {
				return m[k]
			}
		}
	}
	return m[tags[0]]
}

// PlainMessages - bitta tildagi matn bilan yozilgan reject, user_message, ask çaqiruvlarining qatorlari. Jadval ({til: matn})
// va funksiyadan kelgan matn (`reject(import("msg").no_stock(...))`) hisobga olinmaydi.
func PlainMessages(src string) []int {
	file := parser.NewFileSet().AddFile("script", -1, len(src))
	sc := parser.NewScanner(file, []byte(src), func(parser.SourceFilePos, string) {}, 0)
	var out []int
	prev := token.Illegal
	line, depth := 0, 0 // line - çaqiruv qatori (0 - çaqiruv içida emas), depth - undagi qavslar
	for {
		tok, lit, pos := sc.Scan()
		switch {
		case tok == token.EOF:
			return out
		case line == 0:
			if tok == token.Ident && prev != token.Period && slices.Contains(messageFuncs, lit) {
				line, depth = file.Position(pos).Line, 0
			}
		case tok == token.LParen || tok == token.LBrace || tok == token.LBrack:
			depth++
		case depth == 0: // qavs kelmadi: reject funksiya sifatida uzatilgan
			line = 0
		case tok == token.RParen || tok == token.RBrace || tok == token.RBrack:
			if depth--; depth == 0 {
				line = 0
			}
		case tok == token.String && depth == 1 && strings.ContainsFunc(lit, unicode.IsLetter):
			out, line = append(out, line), 0
		}
		prev = tok
	}
}
