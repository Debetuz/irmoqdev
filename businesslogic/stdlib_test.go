package businesslogic

import (
	"strings"
	"testing"

	"github.com/d5/tengo/v2"
	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
)

// runStd — skriptni newScript bilan bajaradi va `out` o'zgaruvchisini matn ko'rinishida qaytaradi.
func runStd(t *testing.T, reg *metadata.SchemaRegistry, src string) string {
	t.Helper()
	sc := newScript(reg, src)
	_ = sc.Add("decimal", NewDecimalConstructor())
	c, err := sc.Run()
	if err != nil {
		t.Fatalf("skript xatosi: %v\n%s", err, src)
	}
	v := c.Get("out").Object()
	if s, ok := v.(*tengo.String); ok {
		return s.Value
	}
	return v.String()
}

func runStdErr(t *testing.T, src string) error {
	t.Helper()
	sc := newScript(nil, src)
	_ = sc.Add("decimal", NewDecimalConstructor())
	_, err := sc.Run()
	return err
}

func TestStdlib_Values(t *testing.T) {
	cases := map[string]string{
		`out := [is_filled(undefined), is_filled(""), is_filled("  "), is_filled("00000000-0000-0000-0000-000000000000"), is_filled(0), is_filled(decimal("0.00")), is_filled(false), is_filled([]), is_filled({}), is_filled("x"), is_filled(decimal("0.01")), is_filled(true)]`: `[false, false, false, false, false, false, false, false, false, true, true, true]`,
		`out := to_num("") + to_num(undefined) + to_num("2.50") + to_num(3)`: "5.5",
		`out := min_of(decimal("3"), "2.5", 4)`:                              "2.5",
		`out := max_of([1, decimal("7.25"), "7.2"])`:                         "7.25",
		`out := min_of("2026-03-01T00:00:00Z", "2026-01-15T00:00:00Z")`:      "2026-01-15T00:00:00Z",
		`out := percent_of("1234567.85", 12)`:                                "148148.142",
		`out := percent_of("100.005", 15, 2)`:                                "15",
	}
	for src, want := range cases {
		if got := runStd(t, nil, src); got != want {
			t.Errorf("%s\n  = %s, kutilgan %s", src, got, want)
		}
	}
	for _, bad := range []string{`out := to_num("abc")`, `out := to_num(1.5)`, `out := min_of()`, `out := min_of(1, "abc")`} {
		if err := runStdErr(t, bad); err == nil {
			t.Errorf("%s: xato kutilgan edi", bad)
		}
	}
}

func TestStdlib_Tables(t *testing.T) {
	rows := `rows := [{item: "a", wh: "1", qty: "2.500"}, {item: "b", wh: "1", qty: "10"}, {item: "a", wh: "1", qty: decimal("1.5")}, {item: "a", wh: "2", qty: 3}]
`
	g := runStd(t, nil, rows+`g := group_sum(rows, ["item", "wh"], "qty")
out := ""
for r in g { out += r.item + r.wh + "=" + string(r.qty) + ";" }`)
	if g != "a1=4;b1=10;a2=3;" {
		t.Errorf("group_sum = %s", g)
	}
	s := runStd(t, nil, rows+`s := sort_by(rows, "qty", true)
out := ""
for r in s { out += string(r.qty) + ";" }`)
	if s != "10;3;2.500;1.5;" {
		t.Errorf("sort_by desc = %s (son sifatida bo'lishi kerak)", s)
	}
	f := runStd(t, nil, rows+`out := len(find_rows(rows, {item: "a", qty: decimal("2.5")}))`)
	if f != "1" {
		t.Errorf("find_rows = %s", f)
	}
	ix := runStd(t, nil, rows+`ix := index_by(rows, "item")
out := ix.a.wh + ix.b.qty`)
	if ix != "110" {
		t.Errorf("index_by = %s (birinchisi qolishi kerak)", ix)
	}
}

func TestStdlib_FormatAndDates(t *testing.T) {
	cases := map[string]string{
		`out := fmt_num(decimal("1234567.5"), 2)`:                        "1 234 567,50",
		`out := fmt_num("-1234567.5", 1, {group: ",", decimal: "."})`:    "-1,234,567.5",
		`out := fmt_num(999)`:                                            "999",
		`out := fmt_date("2026-03-05T14:07:09Z")`:                        "05.03.2026",
		`out := fmt_date("2026-03-05T14:07:09Z", "YYYY-MM-DD hh:mm:ss")`: "2026-03-05 14:07:09",
		`out := year_start("2026-08-15T10:00:00Z")`:                      "2026-01-01T00:00:00Z",
		`out := year_end("2026-08-15")`:                                  "2026-12-31T23:59:59Z",
		`out := quarter_start("2026-08-15")`:                             "2026-07-01T00:00:00Z",
		`out := quarter_end("2026-08-15")`:                               "2026-09-30T23:59:59Z",
		`out := week_start("2026-12-06T12:00:00Z")`:                      "2026-11-30T00:00:00Z",
		`out := week_end("2026-12-06T12:00:00Z")`:                        "2026-12-06T23:59:59Z",
		`out := day_end("2026-12-06T12:00:00Z")`:                         "2026-12-06T23:59:59Z",
		`out := [year_of("2026-12-06"), month_of("2026-12-06"), day_of("2026-12-06"), weekday_of("2026-12-06"), weekday_of("2026-12-07")]`: "[2026, 12, 6, 7, 1]",
	}
	for src, want := range cases {
		if got := runStd(t, nil, src); got != want {
			t.Errorf("%s\n  = %s, kutilgan %s", src, got, want)
		}
	}
}

func TestStdlib_CalcFormula(t *testing.T) {
	got := runStd(t, nil, `out := calc_formula("round(sum(rows.amount) * rate / 100, 2)", {rows: [{amount: "100.10"}, {amount: decimal("50")}], rate: 12})`)
	if got != "18.01" {
		t.Errorf("calc_formula = %s", got)
	}
	for _, bad := range []string{
		`out := calc_formula("a + b", {a: 1})`,  // b yo'q
		`out := calc_formula("os.exit(1)", {})`, // funksiya yo'q
		`out := calc_formula("1 / 0", {})`,      // nolga bo'lish
	} {
		if err := runStdErr(t, bad); err == nil {
			t.Errorf("%s: xato kutilgan edi", bad)
		}
	}
}

func TestAmountInWords(t *testing.T) {
	cases := []struct {
		amount, lang, cur, want string
	}{
		{"1200000.5", "uz-Latn", "", "Bir million ikki yuz ming söm 50 tiyin"},
		{"1234.05", "uz-Latn", "", "Bir ming ikki yuz öttiz tört söm 05 tiyin"},
		{"21", "uz-Cyrl", "", "Йигирма бир сўм 00 тийин"},
		{"1001", "ru", "UZS", "Одна тысяча один сум 00 тийинов"},
		{"2", "ru", "UZS", "Два сума 00 тийинов"},
		{"1211.21", "ru", "UZS", "Одна тысяча двести одиннадцать сумов 21 тийин"},
		{"22000", "ru", "RUB", "Двадцать две тысячи рублей 00 копеек"},
		{"5000000", "ru", "USD", "Пять миллионов долларов 00 центов"},
		{"0", "ru", "", "Ноль сумов 00 тийинов"},
		{"-15.5", "ru", "", "Минус пятнадцать сумов 50 тийинов"},
		{"121.01", "en", "USD", "One hundred twenty-one dollars 01 cent"},
		{"1", "en", "", "One soum 00 tiyins"},
		{"999999999999999.99", "uz-Latn", "", "Töqqiz yuz töqson töqqiz trillion töqqiz yuz töqson töqqiz milliard töqqiz yuz töqson töqqiz million töqqiz yuz töqson töqqiz ming töqqiz yuz töqson töqqiz söm 99 tiyin"},
	}
	for _, c := range cases {
		got, err := AmountInWords(decimal.RequireFromString(c.amount), c.lang, c.cur)
		if err != nil {
			t.Errorf("%s %s: %v", c.amount, c.lang, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s %s %s\n  = %q\n  kutilgan %q", c.amount, c.lang, c.cur, got, c.want)
		}
	}
	if _, err := AmountInWords(decimal.RequireFromString("1000000000000000"), "ru", ""); err == nil {
		t.Error("juda katta summa uchun xato kutilgan edi")
	}
	if _, err := AmountInWords(decimal.Zero, "de", ""); err == nil {
		t.Error("noma'lum til uchun xato kutilgan edi")
	}
	if got := runStd(t, nil, `out := amount_in_words("10", "uz-Cyrl", "USD")`); got != "Ўн доллар 00 цент" {
		t.Errorf("skriptda = %s", got)
	}
}

func TestDecimalMath(t *testing.T) {
	cases := map[string]string{
		`out := decimal("-2.5").abs()`:                                              "2.5",
		`out := [decimal("-2.5").sign(), decimal("0").sign(), decimal("3").sign()]`: "[-1, 0, 1]",
		`out := decimal("-2.5").floor()`:                                            "-3",
		`out := decimal("2.1").ceil()`:                                              "3",
		`out := decimal("1.1").pow(2)`:                                              "1.21",
		`out := decimal("1.02").pow(12)`:                                            "1.268241794562545318301696",
		`out := decimal("2").pow("0.5", 10)`:                                        "1.4142135624",
		`out := decimal("2").pow(-2, 4)`:                                            "0.25",
		`out := decimal("2").sqrt(20)`:                                              "1.4142135623730950488",
		`out := decimal("1.5").ln(10)`:                                              "0.4054651081",
		`out := decimal("1").exp(15)`:                                               "2.718281828459045",
		`out := decimal("0").sqrt(5)`:                                               "0",
	}
	for src, want := range cases {
		if got := runStd(t, nil, src); got != want {
			t.Errorf("%s\n  = %s, kutilgan %s", src, got, want)
		}
	}
	for _, bad := range []string{
		`out := decimal("-1").sqrt(5)`, `out := decimal("0").ln(5)`, `out := decimal("2").pow("0.5")`,
		`out := decimal("2").pow(-1)`, `out := decimal("1").exp(500)`, `out := decimal("2").sqrt(99)`,
		`out := decimal("0").pow(-1, 5)`,
	} {
		if err := runStdErr(t, bad); err == nil {
			t.Errorf("%s: xato kutilgan edi", bad)
		}
	}
}

func TestStdlib_Modules(t *testing.T) {
	got := runStd(t, nil, `json := import("json")
v := json.decode("{\"price\": 10.10, \"n\": [1, 2.5], \"ok\": true, \"x\": null}")
out := string(v.price * 3) + "|" + json.encode({a: decimal("1.50"), b: [1, "s"], c: undefined})`)
	if got != "30.3|{\"a\":1.5,\"b\":[1,\"s\"],\"c\":null}" {
		t.Errorf("json = %s", got)
	}
	if err := runStdErr(t, `json := import("json"); out := json.encode(1.5)`); err == nil {
		t.Error("json.encode(float) xato berishi kerak")
	}
	got = runStd(t, nil, `text := import("text"); enum := import("enum")
out := text.replace("a-b-c", "-", "/", -1) + "|" + text.to_upper("x") + "|" + string(enum.any([1, 2], func(k, v) { return v > 1 }))`)
	if got != "a/b/c|X|true" {
		t.Errorf("text/enum = %s", got)
	}
	// Umumiy modul global'larni ko'rmaydi - irmoq orqali decimal va yordamchilarni oladi.
	reg := &metadata.SchemaRegistry{Modules: map[string]string{
		"pricing": `irmoq := import("irmoq")
export { total: func(rows) { s := irmoq.decimal(0); for r in rows { s += irmoq.to_num(r.amount) }; return irmoq.fmt_num(s, 2) } }`,
	}}
	got = runStd(t, reg, `p := import("pricing"); out := p.total([{amount: "1000.5"}, {amount: ""}, {amount: "2"}])`)
	if got != "1 002,50" {
		t.Errorf("irmoq moduli = %s", got)
	}
	// Muallifning o'z `json` moduli standartdan ustun.
	reg = &metadata.SchemaRegistry{Modules: map[string]string{"json": `export { decode: func(s) { return "own" } }`}}
	if got := runStd(t, reg, `out := import("json").decode("1")`); got != "own" {
		t.Errorf("muallif moduli ustun bo'lishi kerak, %s", got)
	}
}

// Mavjud skriptlardagi oddiy o'zgaruvchi nomlari yangi global'lar bilan to'qnashmasligi kerak
// (Tengo `year := ...` ni global bilan bir xil nomda rad etadi; AGENTS.md 19).
func TestStdlib_CommonVariableNamesStillFree(t *testing.T) {
	src := `min := 1; max := 2; num := 3; year := 4; month := 5; day := 6; message := 7; filled := 8
sum := 9; total := 10; date := 11; rows := 12; text := 13; json := 14; calc := 15; percent := 16; words := 17
out := min + max + num + year + month + day + message + filled + sum + total + date + rows + text + json + calc + percent + words`
	if got := runStd(t, nil, src); got != "153" {
		t.Errorf("= %s", got)
	}
}

func TestStdlib_LangRef(t *testing.T) {
	known := map[string]bool{}
	for _, it := range LangRef {
		if it.Kind == "global" {
			known[it.Name] = true
		}
	}
	for _, n := range stdlibNames {
		if !known[n] {
			t.Errorf("%s LangRef'da yo'q", n)
		}
	}
	fns := stdlibFuncs()
	if len(fns) != len(stdlibNames) {
		t.Errorf("stdlibNames (%d) va stdlibFuncs (%d) mos emas", len(stdlibNames), len(fns))
	}
	for _, n := range stdlibNames {
		if _, ok := fns[n]; !ok {
			t.Errorf("%s stdlibFuncs'da yo'q", n)
		}
	}
}

func TestQueryHelpers(t *testing.T) {
	var gotSrc []string
	var gotParams []map[string]interface{}
	runner := func(src string, args map[string]interface{}) ([]QueryRow, error) {
		gotSrc = append(gotSrc, src)
		gotParams = append(gotParams, args)
		if strings.Contains(src, "NOTHING") {
			return nil, nil
		}
		return []QueryRow{{"id": "u1", "title": "Olma", "price": decimal.RequireFromString("12.50")}}, nil
	}
	s := newScript(nil, `a := query.get("Catalog.Items", "u1")
b := query.rows("Document.Sale.rows", "d1")
c := query.find("Catalog.Items", {code: "A-1", group: undefined, price: decimal("12.5")}, 5)
d := query.title("Catalog.Items", "u1")
e := query.slice_last("InfoRegister.Prices", {item: "i1"}, "2026-12-01")
f := query.get("Catalog.Items", "")
out := a.title + "|" + string(a.price * 2) + "|" + d + "|" + string(len(e)) + "|" + string(f)`)
	_ = s.Add("query", newQueryGlobal(runner, nil, nil))
	_ = s.Add("decimal", NewDecimalConstructor())
	c, err := s.Run()
	if err != nil {
		t.Fatal(err)
	}
	if out := c.Get("out").String(); out != "Olma|25|Olma|1|<undefined>" {
		t.Errorf("out = %s", out)
	}
	want := []string{
		"SELECT * FROM Catalog.Items AS t WHERE t.id = &id",
		"SELECT * FROM Document.Sale.rows AS t WHERE t.doc_id = &id ORDER BY t.line_no",
		"SELECT * FROM Catalog.Items AS t WHERE t.code = &p0 AND t.group IS NULL AND t.price = &p2 LIMIT 5",
		"SELECT * FROM Catalog.Items AS t WHERE t.id = &id",
		"SELECT * FROM InfoRegister.Prices.SliceLast(&asof, item = &p0) AS t",
	}
	if len(gotSrc) != len(want) {
		t.Fatalf("so'rovlar: %q", gotSrc)
	}
	for i := range want {
		if gotSrc[i] != want[i] {
			t.Errorf("%d: %q\n   kutilgan %q", i, gotSrc[i], want[i])
		}
	}
	if gotParams[2]["p2"] != "12.5" || gotParams[4]["asof"] != "2026-12-01T00:00:00Z" {
		t.Errorf("parametrlar: %v / %v", gotParams[2], gotParams[4])
	}
	for _, bad := range []string{
		`out := query.get("Catalog.Items; DROP", "x")`,
		`out := query.find("Catalog.Items", {"a = 1 OR 1": 1})`,
		`out := query.rows("Catalog.Items", "x")`,
		`out := query.slice_last("Catalog.Items")`,
		`out := query.nope()`,
	} {
		s := newScript(nil, bad)
		_ = s.Add("query", newQueryGlobal(runner, nil, nil))
		if _, err := s.Run(); err == nil {
			t.Errorf("%s: xato kutilgan edi", bad)
		}
	}
}
