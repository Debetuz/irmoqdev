package posting

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/storage"
)

// Qoldiq nazorati (2026-09-16): `balances.<Registr>.get` o'qigan kalitlar
// qulflanadi va qulfdan keyin qayta tekshiriladi; `operative` skriptga
// uzatiladi.

const operativeCheckScript = `
for row in rows {
    qty := decimal(row.qty)
    if operative {
        bal := balances.Stock.get({item: row.item, warehouse: row.warehouse})
        if bal.quantity < qty { reject("qoldiq yetarli emas") }
    }
    movements.Stock.add({movement_kind: "receipt", item: row.item, warehouse: row.warehouse, quantity: qty.neg()})
}
`

func stockKey() storage.BalanceKey {
	return storage.BalanceKey{Dims: map[string]any{"item": "item-1", "warehouse": "wh-1"}}
}

func balanceInput(t *testing.T, operative bool, qty string) Input {
	t.Helper()
	reg := testSchema(t)
	return Input{
		Document:   testDocument(t, reg, operativeCheckScript),
		DocumentID: "doc-1",
		Period:     time.Date(2026, 9, 16, 10, 0, 0, 0, time.UTC),
		Operative:  operative,
		Sections: map[string][]map[string]interface{}{
			"rows": {{"item": "item-1", "warehouse": "wh-1", "qty": qty}},
		},
	}
}

func setStock(s *fakeStore, qty string) {
	s.balances["Stock"] = map[string]storage.Balance{
		stockKey().Hash(): {Resources: map[string]string{"quantity": qty}},
	}
}

func TestPost_Balances_SufficientStock_ReadKeyLocked(t *testing.T) {
	reg := testSchema(t)
	store := newFakeStore()
	setStock(store, "5")

	res, err := Post(context.Background(), reg, store, businesslogic.NewTengoEngine(), balanceInput(t, true, "5"))
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if res.Attempts != 1 || len(store.committed["register_stock"]) != 1 {
		t.Fatalf("attempts=%d committed=%v", res.Attempts, store.committed)
	}
	if len(store.lockCalls) != 1 {
		t.Fatalf("lockCalls = %v", store.lockCalls)
	}
	// Harakat kaliti + o'qilgan kalit (bir xil) — ikkalasi ham qulf ro'yxatida.
	n := 0
	for _, k := range store.lockCalls[0] {
		if k.Register == "Stock" && k.Key.Hash() == stockKey().Hash() {
			n++
		}
	}
	if n != 2 {
		t.Errorf("Stock kaliti qulf ro'yxatida 2 marta (harakat + o'qish) bo'lishi kerak edi: %v", store.lockCalls[0])
	}
}

func TestPost_Balances_InsufficientStock_Rejected(t *testing.T) {
	reg := testSchema(t)
	store := newFakeStore()
	setStock(store, "4.999")

	_, err := Post(context.Background(), reg, store, businesslogic.NewTengoEngine(), balanceInput(t, true, "5"))
	if !errors.Is(err, businesslogic.ErrRejected) {
		t.Fatalf("ErrRejected kutilgandi, olingani: %v", err)
	}
	if len(store.committed) != 0 || len(store.lockCalls) != 0 {
		t.Errorf("hech narsa qulflanmasligi/yozilmasligi kerak edi: committed=%v locks=%v", store.committed, store.lockCalls)
	}

	// Qatori umuman yo'q kalit — nol qoldiq.
	store = newFakeStore()
	if _, err := Post(context.Background(), reg, store, businesslogic.NewTengoEngine(), balanceInput(t, true, "1")); !errors.Is(err, businesslogic.ErrRejected) {
		t.Fatalf("bo'sh registr: ErrRejected kutilgandi, olingani: %v", err)
	}
}

func TestPost_Balances_NonOperative_NotChecked(t *testing.T) {
	reg := testSchema(t)
	store := newFakeStore()

	res, err := Post(context.Background(), reg, store, businesslogic.NewTengoEngine(), balanceInput(t, false, "5"))
	if err != nil {
		t.Fatalf("operativ bo'lmagan o'tkazish qoldiqni tekshirmasligi kerak edi: %v", err)
	}
	if len(res.Movements) != 1 {
		t.Fatalf("Movements = %+v", res.Movements)
	}
}

// Skript o'qigandan keyin, qulfgacha qoldiq o'zgaradi — micro-check buni
// ko'radi, butun oqim qaytadan boshlanadi va skript YANGI qoldiqni ko'radi.
func TestPost_Balances_ChangedBeforeLock_RetriedWithFreshValue(t *testing.T) {
	reg := testSchema(t)

	t.Run("hali yetarli", func(t *testing.T) {
		store := newFakeStore()
		setStock(store, "10")
		first := true
		store.onLock = func() {
			if first {
				first = false
				setStock(store, "6") // boshqa hujjat 4 dona sotdi
			}
		}
		res, err := Post(context.Background(), reg, store, businesslogic.NewTengoEngine(), balanceInput(t, true, "5"))
		if err != nil {
			t.Fatalf("Post: %v", err)
		}
		if res.Attempts != 2 || len(store.committed["register_stock"]) != 1 {
			t.Errorf("attempts=%d committed=%v", res.Attempts, store.committed)
		}
	})

	t.Run("endi yetmaydi", func(t *testing.T) {
		store := newFakeStore()
		setStock(store, "10")
		first := true
		store.onLock = func() {
			if first {
				first = false
				setStock(store, "3")
			}
		}
		_, err := Post(context.Background(), reg, store, businesslogic.NewTengoEngine(), balanceInput(t, true, "5"))
		if !errors.Is(err, businesslogic.ErrRejected) {
			t.Fatalf("qayta urinishda yangi qoldiq bilan ErrRejected kutilgandi, olingani: %v", err)
		}
		if len(store.committed) != 0 {
			t.Errorf("hech narsa yozilmasligi kerak edi: %v", store.committed)
		}
	})
}

// Bir xil kalit ikki marta o'qilsa — skript ikkala o'qishda bir xil qiymat
// ko'radi va bazaga bitta murojaat bo'ladi.
func TestPost_Balances_RepeatedReadCached(t *testing.T) {
	reg := testSchema(t)
	store := newFakeStore()
	store.setBalance("Stock", map[string]any{"item": keyItem, "warehouse": "wh-1"}, map[string]string{"quantity": "5"})
	counting := &countingBalances{fakeStore: store}

	in := balanceInput(t, true, "1")
	in.Document.TengoScript = `
a := balances.Stock.get({item: "` + keyItem + `", warehouse: "wh-1"})
b := balances.Stock.get({item: "` + keyItemUpper + `", warehouse: "wh-1"})
if a.quantity != "5" || b.quantity != "5" { reject("farq") }
movements.Stock.add({movement_kind: "receipt", item: "item-1", warehouse: "wh-1", quantity: decimal("1").neg()})
`
	if _, err := Post(context.Background(), reg, counting, businesslogic.NewTengoEngine(), in); err != nil {
		t.Fatalf("Post: %v", err)
	}
	if counting.calls != 1 {
		t.Errorf("Engine.BatchGetBalances chaqiruvlari = %d, 1 kutilgandi", counting.calls)
	}
}

type countingBalances struct {
	*fakeStore
	calls int
}

func (c *countingBalances) BatchGetBalances(ctx context.Context, q storage.BalanceQuery) (map[string]storage.Balance, error) {
	c.calls++
	return c.fakeStore.BatchGetBalances(ctx, q)
}
