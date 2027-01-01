package printdoc

import (
	_ "embed"
	"strings"
	"sync"
	"unicode"

	"github.com/go-pdf/fpdf"
)

//go:embed fonts/DejaVuSans.ttf
var fontRegular []byte

//go:embed fonts/DejaVuSans-Bold.ttf
var fontBold []byte

//go:embed fonts/DejaVuSans-Oblique.ttf
var fontItalic []byte

// Font - varaq şrifti (brauzer ham şunda çizadi): regular, bold, italic; nil - yöq.
func Font(name string) []byte {
	return map[string][]byte{"regular": fontRegular, "bold": fontBold, "italic": fontItalic}[name]
}

func addFonts(pdf *fpdf.Fpdf) {
	pdf.AddUTF8FontFromBytes("dv", "", fontRegular)
	pdf.AddUTF8FontFromBytes("dv", "B", fontBold)
	pdf.AddUTF8FontFromBytes("dv", "I", fontItalic)
	pdf.AddUTF8FontFromBytes("dv", "BI", fontBold) // qalin kursiv - qalin (alohida shrift ataylab o'rnatilmagan)
}

const maxRune = 0xFFFF // şrift va fpdf çegarasi: undan yuqorisi (emoji) PDF'da □

// runeWidths - belgilar kengligi (em/1000): oddiy, qalin, kursiv. Bir marta hisoblanadi.
var runeWidths = sync.OnceValue(func() [3][]uint16 {
	pdf := fpdf.New("P", "mm", "A4", "")
	addFonts(pdf)
	var out [3][]uint16
	for i, style := range []string{"", "B", "I"} {
		pdf.SetFont("dv", style, 10)
		out[i] = make([]uint16, maxRune+1)
		for r := range out[i] {
			if r >= 0xD800 && r < 0xE000 {
				continue
			}
			out[i][r] = uint16(pdf.GetStringSymbolWidth(string(rune(r))))
		}
	}
	return out
})

// thousands - "3 600 000,00" içidagi böşliq: son qatorlarga bölinmaydi.
func thousands(s []rune, i int) bool {
	is := func(k int, ok func(rune) bool) bool { return k >= 0 && k < len(s) && ok(s[k]) }
	digit := func(k int) bool { return is(k, func(r rune) bool { return r >= '0' && r <= '9' }) }
	word := func(k int) bool { return is(k, unicode.IsLetter) || digit(k) }
	from := i - 1
	for from >= i-3 && digit(from) {
		from--
	}
	return digit(i-1) && !word(from) && digit(i+1) && digit(i+2) && digit(i+3) && !word(i+4) // "R1 234X" - artikul, son emas
}

// splitText - matnni width (mm) enli ustunga qatorlarga böladi: böşliqdan, siğmasa - söz içidan.
func splitText(text string, bold, italic bool, size, width float64) []string {
	all := runeWidths()
	widths := all[0]
	if bold {
		widths = all[1]
	} else if italic {
		widths = all[2]
	}
	limit := int(width * 1000 / (size * ptToMM))
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", " ").Replace(strings.ToValidUTF8(text, "\uFFFD"))
	var lines []string
	for _, part := range strings.Split(text, "\n") {
		s := []rune(part)
		start, sep, w := 0, -1, 0
		for i := 0; i < len(s); {
			if s[i] > maxRune {
				w += 1000
			} else {
				w += int(widths[s[i]])
			}
			if unicode.IsSpace(s[i]) && s[i] != '\u00a0' && !thousands(s, i) {
				sep = i
			}
			if w <= limit {
				i++
				continue
			}
			switch {
			case sep >= 0:
				lines = append(lines, string(s[start:sep]))
				i = sep + 1
			case i == start: // bitta belgi ham siğmaydi
				i++
				lines = append(lines, string(s[start:i]))
			default:
				lines = append(lines, string(s[start:i]))
			}
			start, sep, w = i, -1, 0
		}
		if start < len(s) || len(s) == 0 {
			lines = append(lines, string(s[start:]))
		}
	}
	return lines
}

// printable - örnatilgan şriftda yöq belgi (emoji) örniga □: PDF uni çiza olmaydi, brauzerda ham xuddi şunday.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r > maxRune {
			return '□'
		}
		return r
	}, s)
}
