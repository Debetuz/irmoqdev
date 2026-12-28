package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Tranzaksiya içidagi öqiş Engine'dagi bilan bir xil natija beradi: UUID ustuniga UUID bölmagan qiymat "topilmadi" degani,
// tranzaksiya esa buzilmaydi va boşqa ulaniş söramaydi.
func TestIntegration_TxReader_SameAsEngine(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	e.ConfigureTotals(reg)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	item := newUUID()
	seedCatalogRow(t, ctx, e, "Items", item, map[string]any{"code": "A", "title": "A"})
	period := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	price := storage.Record{Table: InfoRegisterTable("Prices"), Fields: map[string]any{"item": item, "period": period, "price": "10"}}
	if err := e.Insert(ctx, price); err != nil {
		t.Fatal(err)
	}
	const bad = "UUID emas"
	byID := storage.Query{Table: CatalogTable("Items"), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: bad}}}
	slice := func(items ...string) storage.SliceLastQuery {
		q := storage.SliceLastQuery{Register: "Prices", Dimensions: []string{"item"}}
		for _, v := range items {
			q.Keys = append(q.Keys, storage.BalanceKey{Dims: map[string]any{"item": v}})
		}
		return q
	}
	reads := []struct {
		name string
		read func(storage.TxReader) (any, error)
		want string
	}{
		{"Find", func(rd storage.TxReader) (any, error) { r, err := rd.Find(ctx, byID); return len(r), err }, "0"},
		{"Count", func(rd storage.TxReader) (any, error) { return rd.Count(ctx, byID) }, "0"},
		{"SliceLast", func(rd storage.TxReader) (any, error) {
			r, err := rd.SliceLast(ctx, slice(bad, item))
			return len(r), err
		}, "1"},
		{"SliceLast (hammasi notöğri)", func(rd storage.TxReader) (any, error) { r, err := rd.SliceLast(ctx, slice(bad)); return len(r), err }, "0"},
	}
	check := func(where string, rd storage.TxReader) {
		t.Helper()
		for _, r := range reads {
			if v, err := r.read(rd); err != nil || fmt.Sprint(v) != r.want {
				t.Errorf("%s, %s: %v %v, kutilgan %s", where, r.name, v, err, r.want)
			}
		}
	}
	check("Engine", e)

	db.SetMaxOpenConns(1)
	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rd, err := storage.ReaderOf(tx)
	if err != nil {
		t.Fatal(err)
	}
	check("tranzaksiya", rd)
	if _, _, err := tx.(storage.SettingsStore).Setting(ctx, storage.SettingLockDate); err != nil {
		t.Fatalf("notöğri qiymatdan keyin tranzaksiya buzildi: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}
