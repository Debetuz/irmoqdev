package businesslogic

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// `balances.<Registr>.list(filter)` (2026-12-01, FIFO partiyalari).

func fifoRegistry(t *testing.T, lockBy string) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n")},
		"registers/batches.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Batches\ntype: balance\n" +
			"dimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n  - name: warehouse\n    type: string\n" +
			"  - name: batch_date\n    type: timestamp\n  - name: batch\n    type: string\n" +
			"lock_order: [item, warehouse, batch_date, batch]\n" + lockBy +
			"resources:\n  - name: quantity\n    type: decimal\n    precision: 18\n    scale: 3\n  - name: amount\n    type: decimal\n    precision: 18\n    scale: 2\n")},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

func TestRun_BalancesList_FIFO(t *testing.T) {
	reg := fifoRegistry(t, "lock_by: [item, warehouse]\n")
	d1 := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 1, 9, 0, 0, 0, 0, time.UTC)
	var gotFilter map[string]interface{}
	lister := func(register string, filter map[string]interface{}) ([]BalanceListRow, error) {
		gotFilter = filter
		return []BalanceListRow{
			{Dims: map[string]interface{}{"item": "i1", "warehouse": "W", "batch_date": d1, "batch": "R1"}, Resources: map[string]string{"quantity": "2.000", "amount": "200.00"}},
			{Dims: map[string]interface{}{"item": "i1", "warehouse": "W", "batch_date": d2, "batch": "R2"}, Resources: map[string]string{"quantity": "3.000", "amount": "330.00"}},
		}, nil
	}
	// 3 dona sotiladi: R1'dan 2 (200.00), R2'dan 1 (330/3 = 110.00) -> 310.00.
	script := `
need := decimal("3")
cost := decimal("0")
for p in balances.Batches.list({item: "i1", warehouse: "W"}) {
	if need.is_zero() { break }
	take := p.quantity
	if take > need { take = need }
	part := p.amount
	if take != p.quantity { part = (p.amount * take / p.quantity).round(2) }
	movements.Batches.add({movement_kind: "expense", item: p.item, warehouse: p.warehouse, batch_date: p.batch_date, batch: p.batch, quantity: take, amount: part})
	cost = cost + part
	need = need - take
}
if cost != decimal("310") { reject("tannarx: " + string(cost)) }`
	res, err := Run(reg, script, ScriptContext{BalanceLists: lister})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(gotFilter) != 2 || gotFilter["item"] != "i1" || gotFilter["warehouse"] != "W" {
		t.Errorf("filtr = %#v", gotFilter)
	}
	if len(res.Movements) != 2 {
		t.Fatalf("harakatlar = %+v", res.Movements)
	}
	m := res.Movements[1].Fields
	if m["batch"] != "R2" || m["batch_date"] != "2026-01-09T00:00:00Z" || m["amount"] != "110" {
		t.Errorf("ikkinchi harakat = %#v", m)
	}
}

func TestRun_BalancesList_Rejections(t *testing.T) {
	lister := func(string, map[string]interface{}) ([]BalanceListRow, error) { return nil, nil }
	withLock := fifoRegistry(t, "lock_by: [item, warehouse]\n")
	noLock := fifoRegistry(t, "")
	cases := []struct {
		reg          *metadata.SchemaRegistry
		script, want string
	}{
		{withLock, `balances.Batches.list({item: "i1"})`, `"warehouse" o'lchovi berilmagan`},
		{withLock, `balances.Batches.list({item: "i1", warehouse: "W", quantity: "1"})`, "o'lchov emas"},
		{noLock, `balances.Batches.list({item: "i1", warehouse: "W"})`, "lock_by e'lon qiling"},
		{withLock, `balances.Batches.list({item: "i1", warehouse: "W"}, 1)`, "1 ta argument"},
	}
	for _, c := range cases {
		_, err := Run(c.reg, c.script, ScriptContext{BalanceLists: lister})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %q kutilgandi, olingani: %v", c.script, c.want, err)
		}
	}
	// lister berilmagan ijro — aniq xato.
	if _, err := Run(withLock, `balances.Batches.list({item: "i1", warehouse: "W"})`, ScriptContext{}); err == nil || !strings.Contains(err.Error(), "BalanceLists berilmagan") {
		t.Errorf("lister'siz: %v", err)
	}
}

func TestLoad_LockBy(t *testing.T) {
	reg := fifoRegistry(t, "lock_by: [item, warehouse]\n")
	r, _ := reg.Register("Batches")
	if got := strings.Join(r.LockDims(), ","); got != "item,warehouse" {
		t.Errorf("LockDims = %q", got)
	}
	k := r.LockKeyDims(map[string]any{"item": "a", "warehouse": "b", "batch": "c", "batch_date": "d"})
	if len(k) != 2 || k["item"] != "a" || k["warehouse"] != "b" {
		t.Errorf("LockKeyDims = %#v", k)
	}
	if got := strings.Join(fifoRegistryDims(t), ","); got != "item,warehouse,batch_date,batch" {
		t.Errorf("lock_by'siz LockDims = %q", got)
	}
	for _, bad := range []string{"lock_by: [yoq]\n", "lock_by: [item, item]\n"} {
		_, err := metadata.LoadFS(fstest.MapFS{
			"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n")},
			"registers/b.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: B\ntype: balance\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\nlock_order: [item]\n" + bad +
				"resources:\n  - name: q\n    type: decimal\n    precision: 18\n    scale: 3\n")},
		}, ".")
		if err == nil || !strings.Contains(err.Error(), "lock_by") {
			t.Errorf("%q: lock_by xatosi kutilgandi, olingani: %v", bad, err)
		}
	}
}

func fifoRegistryDims(t *testing.T) []string {
	r, _ := fifoRegistry(t, "").Register("Batches")
	return r.LockDims()
}
