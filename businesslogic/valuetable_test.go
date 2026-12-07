package businesslogic

import (
	"strings"
	"testing"
)

func TestValueTable(t *testing.T) {
	base := `t := value_table(["item", "wh", "qty"])
t.add({item: "a", wh: "1", qty: "2.500"})
t.add({item: "b", wh: "1", qty: decimal("10")})
t.add({item: "a", wh: "1", qty: 1})
r := t.add({item: "a", wh: "2"})
r.qty = decimal("3.5")
`
	cases := map[string]string{
		`out := t.count()`:                                     "4",
		`out := t.total("qty")`:                                "17",
		`out := t.columns()`:                                   `["item", "wh", "qty"]`,
		`out := t.get(3).qty`:                                  "3.5",
		`out := t.find({item: "b"}).qty`:                       "10",
		`out := t.find({item: "z"})`:                           "<undefined>",
		`out := len(t.find_all({item: "a"}))`:                  "3",
		`out := t.unload("wh")`:                                `["1", "1", "1", "2"]`,
		`t.set(0, "qty", decimal("1")); out := t.total("qty")`: "15.5",
		`t.remove(1); out := t.count() * 100 + len(t.find_all({item: "b"}))`: "300",
		`c := t.copy(); c.clear(); out := t.count() * 10 + c.count()`:        "40",
		`g := t.group_by(["item"], ["qty"])
g.sort(["qty"], true)
out := ""
for x in g { out += x.item + "=" + string(x.qty) + ";" }
out += string(g.columns())`: `b=10;a=7;["item", "qty"]`,
		`t.sort("qty"); out := ""; for x in t.rows() { out += string(x.qty) + ";" }`: "1;2.500;3.5;10;",
		`out := is_filled(value_table(["a"]))`:                                       "false",
	}
	for src, want := range cases {
		got := runStd(t, nil, base+src)
		if !strings.HasPrefix(got, want) && got != want {
			t.Errorf("%s\n  = %s, kutilgan %s", src, got, want)
		}
	}
	for src, want := range map[string]string{
		`t.add({nope: 1})`:                  "noma'lum ustun",
		`t.add({qty: 1.5})`:                 "float",
		`t.set(9, "qty", 1)`:                "9-qator yo'q",
		`t.total("nope")`:                   "noma'lum ustun",
		`t.group_by(["item"], ["nope"])`:    "noma'lum ustun",
		`t.sort("nope")`:                    "noma'lum ustun",
		`t.find({nope: 1})`:                 "noma'lum ustun",
		`t.add({qty: "x"}); t.total("qty")`: "qty",
		`value_table(["a", "a"])`:           "ikki marta",
		`value_table([])`:                   "kamida bitta",
		`t.bogus()`:                         "usuli yo'q",
	} {
		err := runStdErr(t, base+src)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v (%q kutilgandi)", src, err, want)
		}
	}
}
