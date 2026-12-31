package businesslogic

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// `query.run(src, args)` (2026-09-23, so'rov tili skriptda): qiymat turlari,
// parametrlar va xato holatlari. Haqiqiy so'rov bu yerda bajarilmaydi —
// runner soxta (businesslogic na bazani, na so'rov tilini biladi).

func TestRun_QueryRun_RowsAndTypes(t *testing.T) {
	reg := balancesRegistry(t)
	var gotSrc string
	var gotArgs map[string]interface{}
	runner := func(src string, args map[string]interface{}) ([]QueryRow, error) {
		gotSrc, gotArgs = src, args
		return []QueryRow{
			{"price": decimal.RequireFromString("12.50"), "title": "A", "n": int64(3), "ok": true,
				"at": time.Date(2026, 9, 23, 10, 30, 0, 0, time.UTC), "nothing": nil},
		}, nil
	}
	script := `
rows := query.run("SELECT i.price AS price FROM Catalog.Items AS i WHERE i.price >= &Min", {Min: decimal("10.00"), Name: "A"})
if len(rows) != 1 { reject("qatorlar soni") }
r := rows[0]
if r.price * decimal("2") != decimal("25.00") { reject("price decimal emas: " + string(r.price)) }
if r.title != "A" { reject("title") }
if r.n != 3 { reject("n") }
if !r.ok { reject("ok") }
if r.at != "2026-09-23T10:30:00Z" { reject("at: " + string(r.at)) }
if !is_undefined(r.nothing) { reject("NULL undefined bo'lishi kerak") }
movements.Stock.add({movement_kind: "receipt", item: "i1", batch: "b", quantity: r.price})`
	res, err := Run(reg, script, ScriptContext{Query: runner})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Movements) != 1 || res.Movements[0].Fields["quantity"] != "12.5" {
		t.Errorf("harakat: %+v", res.Movements)
	}
	if !strings.Contains(gotSrc, "FROM Catalog.Items") {
		t.Errorf("so'rov matni: %q", gotSrc)
	}
	// Decimal parametr — kanonik MATN (float64 hech qachon, AGENTS.md qoida 1);
	// shopspring String() ortiqcha nollarni olib tashlaydi: "10.00" -> "10".
	if gotArgs["Min"] != "10" {
		t.Errorf("Min parametri matn bo'lishi kerak: %#v", gotArgs["Min"])
	}
	if gotArgs["Name"] != "A" {
		t.Errorf("Name parametri: %#v", gotArgs["Name"])
	}
}

// Massiv - röyxat parametri (`IN (&P)`): Decimal elementlar ham matnga aylanadi (O100).
func TestRun_QueryRun_ListParam(t *testing.T) {
	var got map[string]interface{}
	runner := func(_ string, args map[string]interface{}) ([]QueryRow, error) { got = args; return nil, nil }
	script := `
ids := []
for x in ["a", "b"] { ids = append(ids, x) }
query.run("...", {Ids: ids, P: [decimal("10.50"), "7", 3, undefined], Empty: [], Fixed: immutable(["z"])})`
	if _, err := Run(balancesRegistry(t), script, ScriptContext{Query: runner}); err != nil {
		t.Fatal(err)
	}
	want := map[string]interface{}{"Ids": []interface{}{"a", "b"}, "P": []interface{}{"10.5", "7", int64(3), nil}, "Empty": []interface{}{}, "Fixed": []interface{}{"z"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parametrlar: %#v", got)
	}
}

// Qatorlar jadvali (`FROM &Rows(...)`): map'lar massivi yoki value_table; Decimal kataklar matnga aylanadi (O101).
func TestRun_QueryRun_RowsParam(t *testing.T) {
	var got map[string]interface{}
	runner := func(_ string, args map[string]interface{}) ([]QueryRow, error) { got = args; return nil, nil }
	script := `
vt := value_table(["item", "qty"])
vt.add({item: "a", qty: decimal("1.50")})
vt.add({item: "b"})
query.run("...", {Vt: vt, Empty: value_table(["item"]), Rows: [{item: "a", qty: decimal("2.0"), rate: 1.5}, immutable({item: undefined, qty: 3})]})`
	if _, err := Run(balancesRegistry(t), script, ScriptContext{Query: runner}); err != nil {
		t.Fatal(err)
	}
	type m = map[string]interface{}
	want := m{"Vt": []interface{}{m{"item": "a", "qty": "1.5"}, m{"item": "b", "qty": nil}}, "Empty": []interface{}{},
		"Rows": []interface{}{m{"item": "a", "qty": "2", "rate": 1.5}, m{"item": nil, "qty": int64(3)}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parametrlar: %#v", got)
	}
}

func TestRun_QueryRun_Errors(t *testing.T) {
	reg := balancesRegistry(t)
	runner := func(string, map[string]interface{}) ([]QueryRow, error) { return nil, nil }
	for _, c := range []struct{ script, want string }{
		{`query.run()`, "1 yoki 2 ta argument"},
		{`query.run("SELECT 1", {}, 3)`, "1 yoki 2 ta argument"},
		{`query.run(5)`, "so'rov MATNI"},
		{`query.run("SELECT 1", "a")`, "map bo'lishi kerak"},
		{`query.run("SELECT 1", {P: 1.5})`, "float qabul qilinmaydi"},
		{`query.run("SELECT 1", {P: ["a", 1.5]})`, "2-elementi: float qabul qilinmaydi"},
		{`query.find("Catalog.Items", {id: ["a"]})`, "id: massiv qabul qilinmaydi"},
		{`query.select("SELECT 1")`, "noma'lum metod"},
	} {
		_, err := Run(reg, c.script, ScriptContext{Query: runner})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: xato %v, %q kutilgandi", c.script, err, c.want)
		}
	}

	// Runner berilmagan — jim bo'sh natija EMAS, aniq xato.
	if _, err := Run(reg, `query.run("SELECT 1")`, ScriptContext{}); err == nil ||
		!strings.Contains(err.Error(), "so'rov bajarish imkoni yo'q") {
		t.Errorf("runner'siz: %v", err)
	}

	// Runner xatosi skriptni to'xtatadi va yuqoriga chiqadi.
	boom := errors.New("baza yiqildi")
	_, err := Run(reg, `query.run("SELECT 1")`, ScriptContext{
		Query: func(string, map[string]interface{}) ([]QueryRow, error) { return nil, boom },
	})
	if err == nil || !strings.Contains(err.Error(), "baza yiqildi") {
		t.Errorf("runner xatosi: %v", err)
	}
}
