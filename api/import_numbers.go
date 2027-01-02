package api

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Matn jadvalidagi sonlar (O42). Bitta ajratgiç va undan keyin roppa-rosa uçta raqam - "50,000" - ikki xil öqiladi:
// ellik ming (inglizça Excel) yoki ellik (1C miqdori). Ajratgiçning vazifasi jadvaldagi hamma sonlardan aniqlanadi:
// yonida "12.50" yoki "1,234,567" bölsa vergul minglarni ajratadi, "12,5" yoki "50 000" bölsa kasrni. Bilinmasa yoki
// sonlar bir-biriga zid bölsa importning özi töxtaydi (ambiguous_number) va foydalanuvçidan söraladi: taxmin 1000 marta
// xato son yozadi.

// numberFormat - import sörovidagi ixtiyoriy maydonlar.
type numberFormat struct {
	// Group - qatorlar ekran matni (buferdan nusxa, CSV): foydalanuvçi interfeysidagi minglar belgisi. Berilmasa qiymatlar
	// xom (xlsx katagi, API): nuqta doim kasr belgisi.
	Group *string `json:"group"`
	// Decimal - foydalanuvçining javobi: kasr belgisi "," yoki ".".
	Decimal string `json:"decimal"`
}

// ambiguousNumberError - number ikki xil öqiladi, jadvalning özidan bilinmaydi.
type ambiguousNumberError struct{ number string }

func (e *ambiguousNumberError) Error() string {
	return fmt.Sprintf("%q ikki xil öqiladi: ajratgiç minglarniki yoki kasrniki - \"decimal\" bilan kasr belgisini bering (\",\" yoki \".\")", e.number)
}

type sepRole int

const (
	sepUnknown sepRole = iota
	sepDecimal
	sepGroup
)

// numberStyle - yolg'iz ajratgiç ("50,000", "1.234") nimani bildiradi. exp - eksponentali yozuv olinadi (faqat xom qiymat:
// ekran matnida "1,23E+05" yaxlitlangan son, undan asl qiymat tiklanmaydi).
type numberStyle struct {
	comma, dot sepRole
	exp        bool
}

var (
	numberSpaces   = strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "", "\u2009", "", "'", "", "\u2019", "")
	numberSpacedRe = regexp.MustCompile(`[0-9][ \x{00a0}\x{202f}\x{2009}'\x{2019}]+[0-9]`)
	numberGroupsRe = regexp.MustCompile(`^-?[0-9]{1,3}(,[0-9]{2,3})*,[0-9]{3}$`) // "1,234,567", hindça "12,34,567"
	numberTwoWayRe = regexp.MustCompile(`^-?[1-9][0-9]{0,2}[.,][0-9]{3}$`)
)

// scanNumber - matndagi son: d - nuqtali matn. twoWay - ikki xil öqiladi, d st böyiça (st nomaʼlum bölsa kasr). spaced -
// minglar böş joy yoki apostrof bilan ajratilgan; sep va role - ajratgiç va uning matnning özidan bilinadigan vazifasi.
func scanNumber(text string, st numberStyle) (d string, twoWay, spaced bool, sep byte, role sepRole) {
	t := strings.TrimSpace(text)
	d = numberSpaces.Replace(t)
	spaced = d != t && numberSpacedRe.MatchString(t) // "- 50,000" dagi böş joy minglarniki emas
	comma, dot := strings.LastIndexByte(d, ','), strings.LastIndexByte(d, '.')
	if comma < 0 && dot < 0 {
		return d, false, spaced, 0, sepUnknown
	}
	last, other := byte('.'), byte(',')
	if comma > dot {
		last, other = ',', '.'
	}
	asGroups := func(s string, c byte) string {
		if !numberGroupsRe.MatchString(strings.ReplaceAll(s, string(c), ",")) {
			return ""
		}
		return strings.ReplaceAll(s, string(c), "")
	}
	switch at := max(comma, dot); {
	case min(comma, dot) >= 0:
		if strings.Count(d, string(last)) == 1 {
			if whole := asGroups(d[:at], other); whole != "" {
				return whole + "." + d[at+1:], false, spaced, last, sepDecimal
			}
		}
		return "", false, spaced, 0, sepUnknown
	case strings.Count(d, string(last)) > 1:
		return asGroups(d, last), false, spaced, last, sepGroup
	case numberTwoWayRe.MatchString(d):
		if last == ',' && st.comma == sepGroup || last == '.' && st.dot == sepGroup {
			return asGroups(d, last), true, spaced, last, sepUnknown
		}
		return d[:at] + "." + d[at+1:], true, spaced, last, sepUnknown
	default:
		return d[:at] + "." + d[at+1:], false, spaced, last, sepDecimal
	}
}

// numberStyleOf - rows'dagi son maydonlari (known) böyiça ajratgiçlarning vazifasi.
func numberStyleOf(nf numberFormat, known map[string]metadata.FieldDef, rows []map[string]string) (numberStyle, error) {
	st, err := separatorsOf(nf, known, rows)
	st.exp = nf.Group == nil
	return st, err
}

func separatorsOf(nf numberFormat, known map[string]metadata.FieldDef, rows []map[string]string) (numberStyle, error) {
	raw := nf.Group == nil
	switch nf.Decimal {
	case ".":
		return numberStyle{comma: sepGroup, dot: sepDecimal}, nil
	case ",":
		if raw {
			return numberStyle{comma: sepDecimal, dot: sepDecimal}, nil
		}
		return numberStyle{comma: sepDecimal, dot: sepGroup}, nil
	case "":
	default:
		return numberStyle{}, fmt.Errorf("\"decimal\" - \",\" yoki \".\": %q", nf.Decimal)
	}
	var names []string
	for n, f := range known {
		if f.Type == metadata.TypeDecimal || f.Type == metadata.TypeInt64 {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	var commaDec, commaGroup, dotDec, dotGroup, spaces bool
	var commaText, dotText string // birinçi ikki xil öqiladigan son
	for _, row := range rows {
		for _, n := range names {
			text := row[n]
			if text == "" {
				continue
			}
			d, twoWay, spaced, sep, role := scanNumber(text, numberStyle{})
			if !importDecimalRe.MatchString(d) {
				continue
			}
			spaces = spaces || spaced
			switch {
			case twoWay && sep == ',' && commaText == "":
				commaText = strings.TrimSpace(text)
			case twoWay && sep == '.' && dotText == "":
				dotText = strings.TrimSpace(text)
			case role == sepDecimal && sep == ',':
				commaDec = true
			case role == sepGroup && sep == ',':
				commaGroup = true
			case role == sepDecimal && (!raw || strings.Contains(text, ",")): // xom qiymatda nuqta doim kasr - vergul haqida heç narsa aytmaydi
				dotDec = true
			case role == sepGroup:
				dotGroup = true
			}
		}
	}
	pick := func(dec, group bool, other sepRole) sepRole {
		switch {
		case dec && !group:
			return sepDecimal
		case group && !dec:
			return sepGroup
		case dec:
			return sepUnknown
		}
		return other
	}
	st := numberStyle{comma: pick(commaDec || dotGroup || spaces, commaGroup || dotDec, sepUnknown), dot: sepDecimal}
	if !raw {
		alone := sepDecimal
		if *nf.Group == "." {
			alone = sepUnknown
		}
		st.dot = pick(dotDec || commaGroup || spaces, dotGroup || commaDec, alone)
	}
	if commaText != "" && st.comma == sepUnknown {
		return st, &ambiguousNumberError{commaText}
	}
	if dotText != "" && st.dot == sepUnknown {
		return st, &ambiguousNumberError{dotText}
	}
	return st, nil
}

func (st numberStyle) plain(text string) string {
	if st.exp {
		return xlsx.PlainNumber(strings.TrimSpace(text))
	}
	return text
}

// decimal - matndagi son nuqtali matnda; son bölmasa ok=false.
func (st numberStyle) decimal(text string) (string, bool) {
	d, _, _, _, _ := scanNumber(st.plain(text), st)
	return d, importDecimalRe.MatchString(d)
}

// integer - butun son; nolli kasr ("5.000") ham butun. Kasr faqat ajratgiçi tekşirilgan yozuvda kesiladi: scanNumber
// "+50,000" ni tanimaydi, undan "+50" qolardi. Şuning uçun plyusli sonda uç xonali kasr olinmaydi.
func (st numberStyle) integer(text string) (string, bool) {
	d, _, _, _, _ := scanNumber(st.plain(text), st)
	num, plus := strings.CutPrefix(d, "+")
	if _, frac, ok := strings.Cut(num, "."); ok && importDecimalRe.MatchString(num) && strings.Trim(frac, "0") == "" && !(plus && len(frac) == 3) {
		d = strings.TrimSuffix(d, "."+frac)
	}
	_, err := strconv.ParseInt(d, 10, 64)
	return strings.TrimPrefix(d, "+"), err == nil
}
