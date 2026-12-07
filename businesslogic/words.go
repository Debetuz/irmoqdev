package businesslogic

// Summa so'z bilan (1C СуммаПрописью, 2026-12-07): bosma shakllar (`{words:total}`) va skriptdagi
// `amount_in_words(summa[, til[, valyuta]])` uchun yagona Go funksiyasi — AmountInWords.
//
// Natija: "Bir million ikki yuz ming söm 50 tiyin" — butun qism so'z bilan, kasr qismi ikki raqam bilan
// (bank va soliq hujjatlaridagi odatiy shakl). Tillar: ru, uz-Latn (yangi alifbo), uz-Cyrl, en.
// Valyutalar: UZS, USD, RUB. O'zbekchada 100 va 1000 "bir yuz", "bir ming" (bank uslubi).

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/d5/tengo/v2"
	"github.com/shopspring/decimal"
)

type wordsLang struct {
	ones      [20]string // 0..19 (ru: erkak jinsi)
	onesFem   [3]string  // ru: 1, 2 ayol jinsi (ming uchun)
	tens      [10]string
	hundreds  [10]string // ru: alohida so'zlar; boshqalarda "" — "<son> yuz"
	hundred   string
	scales    [5]string // "", ming, million, milliard, trillion (birlik)
	minus     string
	zero      string
	russian   bool
	english   bool
	uzbekHigh bool // 100 va 1000 oldida "bir"
}

var wordsLangs = map[string]*wordsLang{
	"uz-Latn": {
		ones:    [20]string{"", "bir", "ikki", "uç", "tört", "beş", "olti", "yetti", "sakkiz", "töqqiz", "ön", "ön bir", "ön ikki", "ön uç", "ön tört", "ön beş", "ön olti", "ön yetti", "ön sakkiz", "ön töqqiz"},
		tens:    [10]string{"", "ön", "yigirma", "öttiz", "qirq", "ellik", "oltmiş", "yetmiş", "sakson", "töqson"},
		hundred: "yuz", scales: [5]string{"", "ming", "million", "milliard", "trillion"},
		minus: "minus", zero: "nol", uzbekHigh: true,
	},
	"uz-Cyrl": {
		ones:    [20]string{"", "бир", "икки", "уч", "тўрт", "беш", "олти", "етти", "саккиз", "тўққиз", "ўн", "ўн бир", "ўн икки", "ўн уч", "ўн тўрт", "ўн беш", "ўн олти", "ўн етти", "ўн саккиз", "ўн тўққиз"},
		tens:    [10]string{"", "ўн", "йигирма", "ўттиз", "қирқ", "эллик", "олтмиш", "етмиш", "саксон", "тўқсон"},
		hundred: "юз", scales: [5]string{"", "минг", "миллион", "миллиард", "триллион"},
		minus: "минус", zero: "нол", uzbekHigh: true,
	},
	"ru": {
		ones:     [20]string{"", "один", "два", "три", "четыре", "пять", "шесть", "семь", "восемь", "девять", "десять", "одиннадцать", "двенадцать", "тринадцать", "четырнадцать", "пятнадцать", "шестнадцать", "семнадцать", "восемнадцать", "девятнадцать"},
		onesFem:  [3]string{"", "одна", "две"},
		tens:     [10]string{"", "десять", "двадцать", "тридцать", "сорок", "пятьдесят", "шестьдесят", "семьдесят", "восемьдесят", "девяносто"},
		hundreds: [10]string{"", "сто", "двести", "триста", "четыреста", "пятьсот", "шестьсот", "семьсот", "восемьсот", "девятьсот"},
		minus:    "минус", zero: "ноль", russian: true,
	},
	"en": {
		ones:    [20]string{"", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen"},
		tens:    [10]string{"", "ten", "twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"},
		hundred: "hundred", scales: [5]string{"", "thousand", "million", "billion", "trillion"},
		minus: "minus", zero: "zero", english: true,
	},
}

// ru: daraja so'zlari shakllari (1, 2-4, 5+).
var ruScales = [5][3]string{{}, {"тысяча", "тысячи", "тысяч"}, {"миллион", "миллиона", "миллионов"}, {"миллиард", "миллиарда", "миллиардов"}, {"триллион", "триллиона", "триллионов"}}

// valyuta nomlari: til -> valyuta -> [butun, kasr]; ru va en — shakllar (1, 2-4, 5+) / (1, ko'p).
var currencyWords = map[string]map[string][2][3]string{
	"uz-Latn": {"UZS": {{"söm"}, {"tiyin"}}, "USD": {{"dollar"}, {"sent"}}, "RUB": {{"rubl"}, {"kopeyka"}}},
	"uz-Cyrl": {"UZS": {{"сўм"}, {"тийин"}}, "USD": {{"доллар"}, {"цент"}}, "RUB": {{"рубль"}, {"копейка"}}},
	"ru": {
		"UZS": {{"сум", "сума", "сумов"}, {"тийин", "тийина", "тийинов"}},
		"USD": {{"доллар", "доллара", "долларов"}, {"цент", "цента", "центов"}},
		"RUB": {{"рубль", "рубля", "рублей"}, {"копейка", "копейки", "копеек"}},
	},
	"en": {
		"UZS": {{"soum", "soums"}, {"tiyin", "tiyins"}},
		"USD": {{"dollar", "dollars"}, {"cent", "cents"}},
		"RUB": {{"ruble", "rubles"}, {"kopeck", "kopecks"}},
	},
}

// ruForm — 1 / 2-4 / 5+ shakli indeksi.
func ruForm(n int64) int {
	n %= 100
	if n >= 11 && n <= 14 {
		return 2
	}
	switch n % 10 {
	case 1:
		return 0
	case 2, 3, 4:
		return 1
	}
	return 2
}

func (l *wordsLang) triple(n int, scale int) []string {
	var out []string
	h, rest := n/100, n%100
	if h > 0 {
		switch {
		case l.russian:
			out = append(out, l.hundreds[h])
		case h == 1 && !l.uzbekHigh:
			out = append(out, "one", l.hundred)
		default:
			out = append(out, l.ones[h], l.hundred)
		}
	}
	if rest == 0 {
		return out
	}
	if rest < 20 {
		if l.russian && scale == 1 && rest <= 2 {
			out = append(out, l.onesFem[rest])
		} else {
			out = append(out, l.ones[rest])
		}
		return out
	}
	t, o := rest/10, rest%10
	if l.english && o > 0 {
		return append(out, l.tens[t]+"-"+l.ones[o])
	}
	out = append(out, l.tens[t])
	if o > 0 {
		if l.russian && scale == 1 && o <= 2 {
			out = append(out, l.onesFem[o])
		} else {
			out = append(out, l.ones[o])
		}
	}
	return out
}

func (l *wordsLang) integer(n int64) string {
	if n == 0 {
		return l.zero
	}
	var groups []int
	for v := n; v > 0; v /= 1000 {
		groups = append(groups, int(v%1000))
	}
	var parts []string
	for s := len(groups) - 1; s >= 0; s-- {
		g := groups[s]
		if g == 0 {
			continue
		}
		parts = append(parts, l.triple(g, s)...)
		if s > 0 {
			if l.russian {
				parts = append(parts, ruScales[s][ruForm(int64(g))])
			} else {
				parts = append(parts, l.scales[s])
			}
		}
	}
	return strings.Join(parts, " ")
}

// AmountInWords — summa so'z bilan. lang: ru, uz-Latn, uz-Cyrl, en (bo'sh — uz-Latn); currency: UZS, USD, RUB
// (bo'sh — UZS). Kasr qismi 2 xonagacha yaxlitlanadi.
func AmountInWords(amount decimal.Decimal, lang, currency string) (string, error) {
	if lang == "" {
		lang = "uz-Latn"
	}
	if currency == "" {
		currency = "UZS"
	}
	l, ok := wordsLangs[lang]
	if !ok {
		return "", fmt.Errorf("summa so'z bilan: %q tili qo'llab-quvvatlanmaydi (ru, uz-Latn, uz-Cyrl, en)", lang)
	}
	cw, ok := currencyWords[lang][strings.ToUpper(currency)]
	if !ok {
		return "", fmt.Errorf("summa so'z bilan: %q valyutasi qo'llab-quvvatlanmaydi (UZS, USD, RUB)", currency)
	}
	a := amount.Round(2)
	neg := a.IsNegative()
	a = a.Abs()
	if a.GreaterThanOrEqual(decimal.New(1, 15)) {
		return "", fmt.Errorf("summa so'z bilan: summa juda katta (%s)", amount)
	}
	whole := a.IntPart()
	minor := a.Sub(decimal.NewFromInt(whole)).Mul(decimal.NewFromInt(100)).IntPart()
	text := l.integer(whole)
	if neg {
		text = l.minus + " " + text
	}
	major, minorW := cw[0][0], cw[1][0]
	switch {
	case l.russian:
		major, minorW = cw[0][ruForm(whole)], cw[1][ruForm(minor)]
	case l.english:
		if whole != 1 {
			major = cw[0][1]
		}
		if minor != 1 {
			minorW = cw[1][1]
		}
	}
	out := fmt.Sprintf("%s %s %02d %s", text, major, minor, minorW)
	r := []rune(out)
	return strings.ToUpper(string(r[0])) + string(r[1:]), nil
}

// fnAmountInWords — amount_in_words(summa[, til[, valyuta]]).
func fnAmountInWords(args ...tengo.Object) (tengo.Object, error) {
	if len(args) < 1 || len(args) > 3 {
		return nil, fmt.Errorf("businesslogic: amount_in_words(summa[, til[, valyuta]]) 1-3 ta argument talab qiladi, %d ta berildi", len(args))
	}
	d, err := numOf(args[0], "amount_in_words", true)
	if err != nil {
		return nil, err
	}
	var lang, cur string
	if len(args) >= 2 {
		if lang, err = strArg(args[1], "amount_in_words", "til"); err != nil {
			return nil, err
		}
	}
	if len(args) == 3 {
		if cur, err = strArg(args[2], "amount_in_words", "valyuta"); err != nil {
			return nil, err
		}
	}
	s, err := AmountInWords(d, lang, cur)
	if err != nil {
		return nil, fmt.Errorf("businesslogic: amount_in_words: %w", err)
	}
	return &tengo.String{Value: s}, nil
}

// ---- json moduli: sonlar Decimal (float emas) ----

func jsonModule() map[string]tengo.Object {
	return map[string]tengo.Object{
		"decode": &tengo.UserFunction{Name: "decode", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("businesslogic: json.decode(matn) 1 ta argument talab qiladi, %d ta berildi", len(args))
			}
			src, err := strArg(args[0], "json.decode", "argument")
			if err != nil {
				return nil, err
			}
			dec := json.NewDecoder(strings.NewReader(src))
			dec.UseNumber()
			var v interface{}
			if err := dec.Decode(&v); err != nil {
				return nil, fmt.Errorf("businesslogic: json.decode: %w", err)
			}
			return jsonToObject(v)
		}},
		"encode": &tengo.UserFunction{Name: "encode", Value: func(args ...tengo.Object) (tengo.Object, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("businesslogic: json.encode(qiymat) 1 ta argument talab qiladi, %d ta berildi", len(args))
			}
			v, err := objectToJSON(args[0])
			if err != nil {
				return nil, fmt.Errorf("businesslogic: json.encode: %w", err)
			}
			b, err := json.Marshal(v)
			if err != nil {
				return nil, fmt.Errorf("businesslogic: json.encode: %w", err)
			}
			return &tengo.String{Value: string(b)}, nil
		}},
	}
}

func jsonToObject(v interface{}) (tengo.Object, error) {
	switch t := v.(type) {
	case nil:
		return tengo.UndefinedValue, nil
	case bool:
		return nativeBool(t), nil
	case string:
		return &tengo.String{Value: t}, nil
	case json.Number:
		d, err := decimal.NewFromString(t.String())
		if err != nil {
			return nil, fmt.Errorf("businesslogic: json.decode: son %q: %w", t, err)
		}
		return &Decimal{Value: d}, nil
	case []interface{}:
		out := make([]tengo.Object, len(t))
		for i, e := range t {
			o, err := jsonToObject(e)
			if err != nil {
				return nil, err
			}
			out[i] = o
		}
		return &tengo.Array{Value: out}, nil
	case map[string]interface{}:
		out := make(map[string]tengo.Object, len(t))
		for k, e := range t {
			o, err := jsonToObject(e)
			if err != nil {
				return nil, err
			}
			out[k] = o
		}
		return &tengo.Map{Value: out}, nil
	}
	return nil, fmt.Errorf("businesslogic: json.decode: kutilmagan tur %T", v)
}

func objectToJSON(o tengo.Object) (interface{}, error) {
	switch t := o.(type) {
	case *tengo.Undefined:
		return nil, nil
	case *tengo.String:
		return t.Value, nil
	case *tengo.Int:
		return t.Value, nil
	case *tengo.Bool:
		return !t.IsFalsy(), nil
	case *Decimal:
		return json.Number(t.Value.String()), nil
	case *tengo.Float:
		return nil, fmt.Errorf("float qiymat (%v) yozilmaydi — decimal(...) ishlating", t.Value)
	case *tengo.Array, *tengo.ImmutableArray:
		el, _ := iterElems(o, "json.encode")
		out := make([]interface{}, len(el))
		for i, e := range el {
			v, err := objectToJSON(e)
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return out, nil
	case *tengo.Map, *tengo.ImmutableMap:
		m := mapElems(o)
		out := make(map[string]interface{}, len(m))
		for k, e := range m {
			v, err := objectToJSON(e)
			if err != nil {
				return nil, err
			}
			out[k] = v
		}
		return out, nil
	}
	return nil, fmt.Errorf("%s turini JSON'ga yozib bo'lmaydi", o.TypeName())
}
