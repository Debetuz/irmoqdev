package postgres

import (
	"context"
	"fmt"
	"sort"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

// TestFind_PagingValidation — DB'siz: Limit/Offset validatsiyasi SQL
// yuborilishidan OLDIN ishlaydi (2026-09-14, storage.Query.Offset).
func TestFind_PagingValidation(t *testing.T) {
	e := NewEngine(nil) // tekshiruvlar DB'ga murojaatdan oldin — nil xavfsiz
	ctx := context.Background()
	cases := []storage.Query{
		{Table: "catalog_x", Limit: -1},
		{Table: "catalog_x", Offset: -1, OrderBy: []string{"id"}},
		{Table: "catalog_x", Offset: 5}, // OrderBy'siz Offset
	}
	for i, q := range cases {
		if _, err := e.Find(ctx, q); err == nil {
			t.Errorf("case %d (%+v): xato kutilgandi", i, q)
		}
	}
}

// TestIntegration_Find_LimitOffset — Limit+Offset sahifalari OrderBy "id"
// bo'yicha kesishmaydi, birgalikda to'liq tartiblangan ro'yxatni beradi,
// oxiridan keyingi Offset esa bo'sh natija (xato emas).
func TestIntegration_Find_LimitOffset(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()
	table := CatalogTable("Warehouses")

	ids := make([]string, 5)
	for i := range ids {
		ids[i] = newUUID()
		err := e.Insert(ctx, storage.Record{
			Table: table, ID: ids[i],
			Fields: map[string]any{"code": fmt.Sprintf("WH%d", i), "title": fmt.Sprintf("Ombor %d", i)},
		})
		if err != nil {
			t.Fatalf("Insert[%d]: %v", i, err)
		}
	}
	// PostgreSQL UUID taqqoslashi baytma-bayt — kichik harfli hex matnning
	// leksikografik tartibi bilan bir xil.
	sort.Strings(ids)

	var got []string
	for offset := 0; offset < len(ids); offset += 2 {
		recs, err := e.Find(ctx, storage.Query{Table: table, OrderBy: []string{"id"}, Limit: 2, Offset: offset})
		if err != nil {
			t.Fatalf("Find(offset=%d): %v", offset, err)
		}
		for _, r := range recs {
			got = append(got, r.ID)
		}
	}
	if fmt.Sprint(got) != fmt.Sprint(ids) {
		t.Fatalf("sahifalar birlashmasi noto'g'ri:\n got=%v\nwant=%v", got, ids)
	}

	recs, err := e.Find(ctx, storage.Query{Table: table, OrderBy: []string{"id"}, Limit: 2, Offset: 10})
	if err != nil || len(recs) != 0 {
		t.Fatalf("oxiridan keyingi Offset: recs=%v err=%v (bo'sh natija kutilgandi)", recs, err)
	}

	// Offset Limit'siz ham ishlaydi (PostgreSQL OFFSET'ni LIMIT'siz qabul qiladi).
	recs, err = e.Find(ctx, storage.Query{Table: table, OrderBy: []string{"id"}, Offset: 3})
	if err != nil || len(recs) != 2 || recs[0].ID != ids[3] {
		t.Fatalf("Limit'siz Offset: recs=%v err=%v", recs, err)
	}
}

// OrderDesc (2026-09-19): kamayish tartibi + Limit/Offset sahifalari.
func TestIntegration_Find_OrderDesc(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()
	table := CatalogTable("Warehouses")

	ids := make([]string, 5)
	for i := range ids {
		ids[i] = newUUID()
		if err := e.Insert(ctx, storage.Record{Table: table, ID: ids[i],
			Fields: map[string]any{"code": fmt.Sprintf("WH%d", i), "title": fmt.Sprintf("Ombor %d", i)}}); err != nil {
			t.Fatalf("Insert[%d]: %v", i, err)
		}
	}
	sort.Strings(ids)
	var got []string
	for offset := 0; offset < len(ids); offset += 2 {
		recs, err := e.Find(ctx, storage.Query{Table: table, OrderBy: []string{"id"}, OrderDesc: true, Limit: 2, Offset: offset})
		if err != nil {
			t.Fatalf("Find(offset=%d): %v", offset, err)
		}
		for _, r := range recs {
			got = append(got, r.ID)
		}
	}
	want := []string{ids[4], ids[3], ids[2], ids[1], ids[0]}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("kamayish tartibi noto'g'ri:\n got=%v\nwant=%v", got, want)
	}
}

// OpIn ([]string, jumladan uuid ustun) — RLS'ning bir necha rolli birlashmasi (2026-10-02) shunga tayanadi.
func TestIntegration_Find_OpIn(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()
	table := CatalogTable("Warehouses")
	ids := make([]string, 3)
	for i := range ids {
		ids[i] = newUUID()
		if err := e.Insert(ctx, storage.Record{Table: table, ID: ids[i], Fields: map[string]any{"code": fmt.Sprintf("WH%d", i), "title": "x"}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		col  string
		vals []string
		want int
	}{{"code", []string{"WH0", "WH2", "yo'q"}, 2}, {"id", []string{ids[1]}, 1}, {"code", []string{}, 0}} {
		recs, err := e.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: c.col, Op: storage.OpIn, Value: c.vals}}})
		if err != nil || len(recs) != c.want {
			t.Errorf("OpIn %s %v: %d qator, xato %v (kutilgan %d)", c.col, c.vals, len(recs), err, c.want)
		}
	}
}
