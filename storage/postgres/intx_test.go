package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// IsUUID "ha" degan har bir yozuvni baza ham qabul qiladi: aks holda öqiş himoyasiz ketadi. Teskarisi şart emas.
func TestIntegration_IsUUID_AcceptedByDatabase(t *testing.T) {
	db := testDB(t)
	const id = "01a28f00-0000-7000-8000-00000000abcd"
	hex := strings.ReplaceAll(id, "-", "")
	for s, want := range map[string]bool{
		id: true, strings.ToUpper(id): true, "{" + id + "}": true, hex: true,
		"urn:uuid:" + id: false, "(" + id + ")": false, `"` + id + `"`: false, "{" + id + ")": false, "{" + id: false, id + "}": false, " " + id: false,
		"": false, "abc": false, id[:35] + "g": false, id[:35]: false, strings.Replace(id, "-", "0", 1): false, "{" + hex + "}": false, "{" + hex[:28] + "}": false,
	} {
		var got string
		err := db.QueryRow("SELECT ($1::text)::uuid::text", s).Scan(&got)
		if storage.IsUUID(s) != want || want && (err != nil || got != id) {
			t.Errorf("%q: IsUUID %v, kutilgan %v; baza: %q %v", s, storage.IsUUID(s), want, got, err)
		}
	}
}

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
	bads := []string{"UUID emas", "urn:uuid:" + item, "(" + item + ")", `"` + item + `"`, `a"b`, ""}
	byID := func(v string) storage.Query {
		return storage.Query{Table: CatalogTable("Items"), Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: v}}}
	}
	slice := func(items ...string) storage.SliceLastQuery {
		q := storage.SliceLastQuery{Register: "Prices", Dimensions: []string{"item"}}
		for _, v := range items {
			q.Keys = append(q.Keys, storage.BalanceKey{Dims: map[string]any{"item": v}})
		}
		return q
	}
	reads := []struct {
		name string
		read func(rd storage.TxReader, bad string) (any, error)
		want string
	}{
		{"Find", func(rd storage.TxReader, bad string) (any, error) {
			r, err := rd.Find(ctx, byID(bad))
			return len(r), err
		}, "0"},
		{"Count", func(rd storage.TxReader, bad string) (any, error) { return rd.Count(ctx, byID(bad)) }, "0"},
		{"SliceLast", func(rd storage.TxReader, bad string) (any, error) {
			r, err := rd.SliceLast(ctx, slice(bad, item))
			return len(r), err
		}, "1"},
		{"SliceLast (hammasi notöğri)", func(rd storage.TxReader, bad string) (any, error) {
			r, err := rd.SliceLast(ctx, slice(bad))
			return len(r), err
		}, "0"},
	}
	check := func(where string, rd storage.TxReader) {
		t.Helper()
		for _, bad := range bads {
			for _, r := range reads {
				if v, err := r.read(rd, bad); err != nil || fmt.Sprint(v) != r.want {
					t.Errorf("%s, %s %q: %v %v, kutilgan %s", where, r.name, bad, v, err, r.want)
				}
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
	var ie *storage.IDError
	if err := tx.Update(ctx, CatalogTable("Items"), "urn:uuid:"+item, map[string]any{"title": "B"}, -1); !errors.As(err, &ie) {
		t.Errorf("Update: IDError kutilgan, %v", err)
	}
	if _, _, err := tx.(storage.SettingsStore).Setting(ctx, storage.SettingLockDate); err != nil {
		t.Fatalf("notöğri qiymatdan keyin tranzaksiya buzildi: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}
