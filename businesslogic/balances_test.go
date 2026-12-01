package businesslogic

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// `balances.<Registr>.get(dims)` va `operative` (2026-09-16, qoldiq nazorati).

func balancesRegistry(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n")},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\n" +
			"dimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n  - name: batch\n    type: string\n" +
			"lock_order: [item, batch]\n" +
			"resources:\n  - name: quantity\n    type: decimal\n    precision: 18\n    scale: 3\n  - name: amount\n    type: decimal\n    precision: 18\n    scale: 2\n")},
		"registers/sales.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Sales\ntype: turnover\n" +
			"dimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
			"resources:\n  - name: amount\n    type: decimal\n    precision: 18\n    scale: 2\n")},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

func TestRun_BalancesGet_ReturnsDecimalsAndZeroForMissing(t *testing.T) {
	reg := balancesRegistry(t)
	var calls []map[string]interface{}
	reader := func(register string, dims map[string]interface{}) (map[string]string, error) {
		if register != "Stock" {
			t.Errorf("register = %q", register)
		}
		calls = append(calls, dims)
		return map[string]string{"quantity": "7.5"}, nil // amount — qatori yo'q
	}
	script := `
bal := balances.Stock.get({item: "item-1", batch: "B1"})
left := bal.quantity - decimal("2.5")
if left != decimal("5") { reject("quantity noto'g'ri: " + string(left)) }
if !bal.amount.is_zero() { reject("amount nol emas") }
if left < decimal("6") {
	movements.Stock.add({movement_kind: "receipt", item: "item-1", batch: "B1", quantity: decimal("2.5").neg()})
}`
	res, err := Run(reg, script, ScriptContext{Balances: reader})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Movements) != 1 {
		t.Fatalf("Movements = %+v", res.Movements)
	}
	if len(calls) != 1 || calls[0]["item"] != "item-1" || calls[0]["batch"] != "B1" || len(calls[0]) != 2 {
		t.Errorf("reader chaqiruvlari = %#v", calls)
	}
}

func TestRun_BalancesGet_Rejections(t *testing.T) {
	reg := balancesRegistry(t)
	reader := func(string, map[string]interface{}) (map[string]string, error) {
		return map[string]string{}, nil
	}
	cases := []struct{ script, want string }{
		{`balances.Yoq.get({})`, "noma'lum registr"},
		{`balances.Sales.get({item: "a"})`, "qoldiq faqat balance registrda"},
		{`balances.Stock.get({item: "a"})`, `o'lchov "batch" berilmagan`},
		{`balances.Stock.get({item: "a", batch: "b", quantity: "1"})`, "o'lchov emas"},
		{`balances.Stock.get({item: "", batch: "b"})`, "bo'sh matn"},
		{`balances.Stock.get("a")`, "map bo'lishi kerak"},
		{`balances.Stock.get({item: "a", batch: "b"}, 1, 2)`, "1 yoki 2 ta argument"},
		{`balances.Stock.sum({})`, "noma'lum metod"},
	}
	for _, c := range cases {
		_, err := Run(reg, c.script, ScriptContext{Balances: reader})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %q o'z ichiga olgan xato kutilgandi, olingani: %v", c.script, c.want, err)
		}
	}
}

func TestRun_BalancesGet_NoReaderAndReaderError(t *testing.T) {
	reg := balancesRegistry(t)
	_, err := Run(reg, `balances.Stock.get({item: "a", batch: "b"})`, ScriptContext{})
	if err == nil || !strings.Contains(err.Error(), "ScriptContext.Balances berilmagan") {
		t.Errorf("reader'siz: %v", err)
	}

	boom := errors.New("baza yiqildi")
	_, err = Run(reg, `balances.Stock.get({item: "a", batch: "b"})`, ScriptContext{
		Balances: func(string, map[string]interface{}) (map[string]string, error) { return nil, boom },
	})
	if !errors.Is(err, boom) {
		t.Errorf("reader xatosi %%w bilan o'ralishi kerak: %v", err)
	}
	if errors.Is(err, ErrRejected) {
		t.Errorf("reader xatosi ErrRejected bo'lmasligi kerak: %v", err)
	}

	_, err = Run(reg, `balances.Stock.get({item: "a", batch: "b"})`, ScriptContext{
		Balances: func(string, map[string]interface{}) (map[string]string, error) {
			return map[string]string{"quantity": "1e"}, nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "decimal emas") {
		t.Errorf("noto'g'ri qoldiq matni: %v", err)
	}
}

func TestRun_OperativeGlobal(t *testing.T) {
	reg := balancesRegistry(t)
	script := `if operative { reject("operativ") }`
	if _, err := Run(reg, script, ScriptContext{}); err != nil {
		t.Errorf("Operative=false: %v", err)
	}
	if _, err := Run(reg, script, ScriptContext{Operative: true}); !errors.Is(err, ErrRejected) {
		t.Errorf("Operative=true: reject kutilgandi, olingani: %v", err)
	}
}

// S3 (2026-12-01): balances.X.get(dims, sana) — BalancesAt chaqiriladi; sana RFC3339 bo'lishi shart.
func TestRun_BalancesGetAt(t *testing.T) {
	reg := balancesRegistry(t)
	var gotAt time.Time
	at := func(register string, dims map[string]interface{}, asOf time.Time) (map[string]string, error) {
		gotAt = asOf
		return map[string]string{"quantity": "3"}, nil
	}
	script := `if balances.Stock.get({item: "i", batch: "b"}, "2026-01-15T12:00:00Z").quantity != decimal("3") { reject("x") }`
	if _, err := Run(reg, script, ScriptContext{BalancesAt: at}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !gotAt.Equal(time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("asOf = %v", gotAt)
	}
	for _, bad := range []string{
		`balances.Stock.get({item: "i", batch: "b"}, "15.01.2026")`,
		`balances.Stock.get({item: "i", batch: "b"}, 5)`,
	} {
		if _, err := Run(reg, bad, ScriptContext{BalancesAt: at}); err == nil {
			t.Errorf("%s: xato kutilgandi", bad)
		}
	}
	if _, err := Run(reg, `balances.Stock.get({item: "i", batch: "b"}, "2026-01-15T12:00:00Z")`, ScriptContext{}); err == nil {
		t.Error("BalancesAt'siz xato kutilgandi")
	}
}
