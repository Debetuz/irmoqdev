package posting

import (
	"context"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Tekşiruv №11 (2026-12-20): Input.Prefetch kalitlari micro-check qilinadi, demak qulflanişi ham kerak - harakat
// yozilmaydigan (faqat öqilgan) kalit ham. Avval faqat harakat kalitlari qulflanardi.
func TestPost_PrefetchKeysAreLocked(t *testing.T) {
	reg := testSchema(t)
	doc := testDocument(t, reg, saleScriptWithCheck)
	store := newFakeStore()
	moved := map[string]any{"item": "item-1", "warehouse": "wh-1"}
	onlyRead := map[string]any{"item": "item-2", "warehouse": "wh-1"}
	store.setBalance("Stock", moved, map[string]string{"quantity": "10"})
	store.setBalance("Stock", onlyRead, map[string]string{"quantity": "10"})

	_, err := Post(context.Background(), reg, store, newCountingEngine(), Input{
		Document:   doc,
		DocumentID: "doc-pf",
		Period:     time.Now(),
		Sections:   map[string][]map[string]interface{}{"rows": {{"item": "item-1", "warehouse": "wh-1", "qty": "4"}}},
		Prefetch: []storage.BalanceQuery{
			{Register: "Stock", Resources: []string{"quantity"}, Keys: []storage.BalanceKey{{Dims: moved}, {Dims: onlyRead}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.lockCalls) != 1 {
		t.Fatalf("Lock bir marta çaqirilişi kerak: %v", store.lockCalls)
	}
	want := storage.BalanceKey{Dims: onlyRead}.Hash()
	got := map[string]int{}
	for _, k := range store.lockCalls[0] {
		got[k.Key.Hash()]++
	}
	if got[want] != 1 {
		t.Fatalf("faqat öqilgan prefetch kaliti qulflanmadi: %v", store.lockCalls[0])
	}
	if got[storage.BalanceKey{Dims: moved}.Hash()] != 1 {
		t.Fatalf("harakat kaliti takrorlangan yoki yöq: %v", store.lockCalls[0])
	}
}
