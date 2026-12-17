package businesslogic

import (
	"strings"
	"testing"
)

// text_distance / text_similarity (2026-12-17).
func TestTextDistance(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"кот", "кит", 1}, {"kitten", "sitting", 3}, {"", "abc", 3}, {"abc", "", 3}, {"", "", 0},
		{"Alfa MChJ", "Alfa MCHJ", 1}, {"ab", "ba", 2}, {"КОТ", "кот", 3}, {"😀a", "a", 1}, {"Ўзбекистон", "Узбекистон", 1},
	}
	for _, c := range cases {
		got, err := TextDistance(c.a, c.b)
		if err != nil || got != c.want {
			t.Errorf("%q / %q: %d (%v), kutilgan %d", c.a, c.b, got, err, c.want)
		}
	}
	if _, err := TextDistance(strings.Repeat("a", 1001), strings.Repeat("b", 1000)); err == nil {
		t.Error("uzunliklar köpaytmasi çegarasi işlamadi")
	}
	if d, err := TextDistance(strings.Repeat("a", 1000), strings.Repeat("a", 1000)); err != nil || d != 0 {
		t.Errorf("1000 x 1000: %d %v", d, err)
	}
	if d, err := TextDistance(strings.Repeat("a", 5_000_000), ""); err == nil {
		t.Errorf("4 MiB çegarasi: %d", d)
	}
}

func TestStdlib_TextDistance(t *testing.T) {
	cases := map[string]string{
		`out := text_distance("кот", "кит")`:                                  "1",
		`out := text_similarity("Alfa MChJ", "Alfa MCHJ")`:                    "88.89",
		`out := text_similarity("", "")`:                                      "100",
		`out := text_similarity("abc", "xyz")`:                                "0",
		`out := text_similarity("abcd", "abcf") >= decimal("75")`:             "true",
		`t := import("text"); out := text_distance(t.to_lower("КОТ"), "кот")`: "0",
		`m := import("irmoq"); out := m.text_distance("a", "b")`:              "1",
	}
	for src, want := range cases {
		if got := runStd(t, nil, src); got != want {
			t.Errorf("%s: %q, kutilgan %q", src, got, want)
		}
	}
	for _, src := range []string{`out := text_distance("a")`, `out := text_distance("a", 1)`, `out := text_similarity(undefined, "a")`} {
		if err := runStdErr(t, src); err == nil {
			t.Errorf("%s: xato kutilgan", src)
		}
	}
}
