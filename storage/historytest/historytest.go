// Package historytest — o'zgarishlar tarixi (to'liq versiyalar, 2026-12-07) uchun backend'lardan mustaqil
// ssenariy: storage/sqlite va storage/postgres testlari bir xil tekshiruvdan o'tadi.
package historytest

import (
	"context"
	"encoding/json"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Schema — `history: true` ma'lumotnoma (Items), tarixsiz ma'lumotnoma (Units) va tabel qismli hujjat (Sale).
func Schema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"units.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Units\nattributes:\n  - name: title\n    type: string\n    length: 30\n")},
		"items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nhistory: true\nattributes:\n  - name: title\n    type: string\n    length: 30\n" +
			"  - name: price\n    type: decimal\n    precision: 18\n    scale: 2\n")},
		"sale.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Sale\nhistory: true\nheader:\n  - name: note\n    type: string\n    length: 30\n" +
			"tabular_sections:\n  rows:\n    - name: item\n      type: ref\n      ref: Catalog.Items\n    - name: qty\n      type: decimal\n      precision: 18\n      scale: 3\n")},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

// Engine — ssenariyga kerakli imkoniyatlar.
type Engine interface {
	storage.Engine
	storage.VersionReader
}

type snapshot struct {
	Fields   map[string]any              `json:"fields"`
	Sections map[string][]map[string]any `json:"sections"`
}

// Run — ssenariy. tables: ma'lumotnoma va hujjat jadvallari nomlari (backend funksiyalari bilan).
func Run(t *testing.T, e Engine, itemsTable, unitsTable, saleTable, rowsTable string) {
	ctx := storage.WithAuditUser(context.Background(), "ali")
	versions := func(kind, obj, id string) []storage.ObjectVersion {
		t.Helper()
		vs, err := e.ListVersions(ctx, kind, obj, id)
		if err != nil {
			t.Fatalf("ListVersions: %v", err)
		}
		return vs
	}
	snap := func(v storage.ObjectVersion) snapshot {
		t.Helper()
		var s snapshot
		if err := json.Unmarshal(v.Data, &s); err != nil {
			t.Fatalf("versiya JSON: %v (%s)", err, v.Data)
		}
		return s
	}

	// 1) Ma'lumotnoma: Insert -> 1-versiya; Update -> 2-versiya; o'zgarishsiz Update -> yangi versiya yo'q.
	const item = "01900000-0000-7000-8000-000000000001"
	if err := e.Insert(ctx, storage.Record{Table: itemsTable, ID: item, Fields: map[string]any{"title": "Daftar", "price": "10.00", "deleted": false}}); err != nil {
		t.Fatalf("Insert: %v", err)
	}
	if err := e.Update(ctx, itemsTable, item, map[string]any{"price": "12.50"}, -1); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if err := e.Update(ctx, itemsTable, item, map[string]any{"price": "12.50"}, -1); err != nil {
		t.Fatalf("Update (o'zgarishsiz): %v", err)
	}
	vs := versions("catalog", "Items", item)
	if len(vs) != 2 || vs[0].Version != 1 || vs[1].Version != 2 || vs[1].User != "ali" || vs[0].Kind != "catalog" {
		t.Fatalf("ma'lumotnoma versiyalari: %+v", vs)
	}
	if p := snap(vs[0]).Fields["price"]; p != "10.00" {
		t.Errorf("1-versiya narxi: %v", p)
	}
	if p := snap(vs[1]).Fields["price"]; p != "12.50" {
		t.Errorf("2-versiya narxi: %v", p)
	}
	if _, ok := snap(vs[1]).Fields["version"]; ok {
		t.Errorf("texnik ustun versiyaga kirmasligi kerak: %s", vs[1].Data)
	}

	// 2) Tarixsiz ma'lumotnoma - versiya yo'q.
	const unit = "01900000-0000-7000-8000-000000000002"
	if err := e.Insert(ctx, storage.Record{Table: unitsTable, ID: unit, Fields: map[string]any{"title": "dona", "deleted": false}}); err != nil {
		t.Fatalf("Insert Units: %v", err)
	}
	if vs := versions("catalog", "Units", unit); len(vs) != 0 {
		t.Errorf("tarixsiz obyektda versiya bo'lmasligi kerak: %+v", vs)
	}

	// 3) Hujjat: sarlavha va 2 qator bitta tranzaksiyada -> bitta versiya.
	const sale = "01900000-0000-7000-8000-000000000003"
	inTx := func(fn func(tx storage.Tx) error) error {
		t.Helper()
		tx, err := e.BeginTx(ctx)
		if err != nil {
			t.Fatalf("BeginTx: %v", err)
		}
		if err := fn(tx); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		return tx.Commit(ctx)
	}
	row := func(line int64, qty string) storage.Record {
		return storage.Record{Table: rowsTable, Fields: map[string]any{"doc_id": sale, "line_no": line, "item": item, "qty": qty}}
	}
	err := inTx(func(tx storage.Tx) error {
		if err := tx.BulkInsert(ctx, saleTable, []storage.Record{{Table: saleTable, ID: sale, Fields: map[string]any{"note": "n1", "posted": false, "deleted": false}}}); err != nil {
			return err
		}
		return tx.BulkInsert(ctx, rowsTable, []storage.Record{row(1, "1.000"), row(2, "2.000")})
	})
	if err != nil {
		t.Fatalf("hujjat yaratish: %v", err)
	}
	vs = versions("document", "Sale", sale)
	if len(vs) != 1 {
		t.Fatalf("hujjat yaratilganda bitta versiya: %+v", vs)
	}
	s := snap(vs[0])
	if rows := s.Sections["rows"]; len(rows) != 2 || rows[1]["qty"] != "2.000" || rows[1]["line_no"] == nil {
		t.Errorf("tabel qismi versiyada: %s", vs[0].Data)
	}
	if _, ok := s.Sections["rows"][0]["doc_id"]; ok {
		t.Errorf("doc_id versiyaga kirmasligi kerak")
	}

	// 4) Tabel qismini almashtirish (DeleteWhere + BulkInsert) -> 2-versiya.
	err = inTx(func(tx storage.Tx) error {
		if _, err := tx.DeleteWhere(ctx, rowsTable, []storage.Condition{{Column: "doc_id", Op: storage.OpEq, Value: sale}}); err != nil {
			return err
		}
		return tx.BulkInsert(ctx, rowsTable, []storage.Record{row(1, "5.000")})
	})
	if err != nil {
		t.Fatalf("qatorlarni almashtirish: %v", err)
	}
	vs = versions("document", "Sale", sale)
	if len(vs) != 2 || len(snap(vs[1]).Sections["rows"]) != 1 {
		t.Fatalf("qatorlar almashtirilgach: %+v", vs)
	}

	// 5) O'tkazish belgisi (tx.Update) -> 3-versiya.
	if err := inTx(func(tx storage.Tx) error { return tx.Update(ctx, saleTable, sale, map[string]any{"posted": true}, -1) }); err != nil {
		t.Fatalf("posted: %v", err)
	}
	vs = versions("document", "Sale", sale)
	if len(vs) != 3 || snap(vs[2]).Fields["posted"] != true {
		t.Fatalf("o'tkazilgach: %+v", vs)
	}

	// 6) Rollback - versiya ham yozilmaydi.
	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	if err := tx.Update(ctx, saleTable, sale, map[string]any{"note": "bekor"}, -1); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if vs := versions("document", "Sale", sale); len(vs) != 3 {
		t.Errorf("rollback'dan keyin versiyalar soni o'zgarmasligi kerak: %d", len(vs))
	}
}
