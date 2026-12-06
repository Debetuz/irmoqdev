package formula

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

type mapEnv struct {
	vals map[string]string
	sums map[string]string
}

func (m mapEnv) Value(n string) (decimal.Decimal, error) {
	v, ok := m.vals[n]
	if !ok {
		return decimal.Zero, fmt.Errorf("yo'q: %s", n)
	}
	return decimal.RequireFromString(v), nil
}

func (m mapEnv) Sum(s, c string) (decimal.Decimal, error) {
	return decimal.RequireFromString(m.sums[s+"."+c]), nil
}

func TestEval(t *testing.T) {
	env := mapEnv{vals: map[string]string{"quantity": "2.500", "price": "1234567.89", "rate": "12", "a": "-3"}, sums: map[string]string{"rows.amount": "100.10"}}
	for src, want := range map[string]string{
		"quantity * price":              "3086419.725",
		"quantity*price*rate/100":       "370370.367",
		"round(quantity * price, 2)":    "3086419.73",
		"sum(rows.amount) * 12 / 112":   "10.725",
		"-a + 1":                        "4",
		"abs(a) - - 2":                  "5",
		"min(a, rate) + max(a, rate)":   "9",
		"(1 + 2) * 3":                   "9",
		"1 + 2 * 3":                     "7",
		"10 / 3":                        "3.3333333333333333",
		"0.1 + 0.2":                     "0.3",
		"round(2.5, 0) + round(-2.5,0)": "0",
	} {
		e, err := Parse(src)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		v, err := e.Eval(env)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if !v.Equal(decimal.RequireFromString(want)) {
			t.Errorf("%s = %s, kutilgan %s", src, v, want)
		}
	}
	e, _ := Parse("price / (rate - 12)")
	if _, err := e.Eval(env); !errors.Is(err, ErrDivByZero) {
		t.Errorf("nolga bo'lish: %v", err)
	}
	e, _ = Parse("quantity * price + sum(rows.amount) + quantity")
	if got := fmt.Sprint(e.Refs()); got != "[{ quantity} { price} {rows amount}]" {
		t.Errorf("refs: %s", got)
	}
}

func TestParseErrors(t *testing.T) {
	for src, msg := range map[string]string{
		"":              "bo'sh",
		"a +":           "tugadi",
		"a b":           "ortiqcha",
		"foo(a)":        "noma'lum funksiya",
		"sum(a)":        "sum(qism.ustun)",
		"rows.amount":   "faqat sum",
		"round(a, b)":   "butun son",
		"round(a, 1.5)": "butun son",
		"(a":            "\")\"",
		"a $ b":         "kutilmagan",
		"1..2":          "noto'g'ri son",
		"min(a)":        "\",\"",
		strings.Repeat("(", 70) + "1" + strings.Repeat(")", 70): "chuqur",
	} {
		if _, err := Parse(src); err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%q: %v, %q kutilgan", src, err, msg)
		}
	}
}
