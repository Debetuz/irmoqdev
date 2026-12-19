package sqlite

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Tekşiruv M11 (2026-12-20): Konfigurator "▶" ConfigureTotals ni işlayotgan server ustida çaqiradi - parallel öqiş
// va yoziş bilan maʼlumot poygasi bölmasligi kerak (`go test -race` bilan tekşiriladi).
func TestSQLite_ConfigureTotalsConcurrentWithWrites(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n")},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\ntotals: {enabled: true}\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
			"lock_order: [item]\nresources:\n  - name: quantity\n    type: decimal\n    precision: 18\n    scale: 3\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateSchema(ctx, e, reg, false); err != nil {
		t.Fatal(err)
	}
	if err := e.ConfigureTotals(reg); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, deleted, version, created_at, updated_at) VALUES ('a','A',0,1,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			if err := e.ConfigureTotals(reg); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	for i := 0; i < 20; i++ {
		tx, err := e.BeginTx(ctx)
		if err != nil {
			t.Fatal(err)
		}
		rec := storage.Record{Table: "register_stock", ID: fmt.Sprintf("m%03d", i), Fields: map[string]any{
			"recorder_id": "d", "recorder_type": "X", "line_no": int64(i + 1), "period": time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
			"movement_kind": "receipt", "item": "a", "quantity": "1.000",
		}}
		if err := tx.BulkInsert(ctx, "register_stock", []storage.Record{rec}); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := e.ListBalances(ctx, storage.ListBalancesQuery{Register: "Stock", Dimensions: []string{"item"}, Resources: []string{"quantity"}}); err != nil {
			t.Fatal(err)
		}
	}
	close(stop)
	wg.Wait()
	rows, err := e.ListBalances(ctx, storage.ListBalancesQuery{Register: "Stock", Dimensions: []string{"item"}, Resources: []string{"quantity"}})
	if err != nil || len(rows) != 1 || rows[0].Resources["quantity"] != "20.000" {
		t.Fatalf("qoldiq: %+v %v", rows, err)
	}
}
