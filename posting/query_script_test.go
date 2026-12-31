package posting

import (
	"context"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// So'rov tili skript ichida (2026-09-23): `query.run(...)` haqiqiy bazadan
// o'qiydi va natijasi harakatga tushadi. SQLite'da — server kerak emas.

const queryScriptSchemaItems = `kind: catalog
name: Items
attributes:
  - name: title
    type: string
    length: 50
  - name: price
    type: decimal
    precision: 18
    scale: 2
`

const queryScriptSchemaStock = `kind: register
name: Sales
type: balance
dimensions:
  - name: item
    type: ref
    ref: Catalog.Items
resources:
  - name: amount
    type: decimal
    precision: 18
    scale: 2
lock_order: [item]
`

// Skript: narxni SO'ROV orqali oladi (hujjatda faqat miqdor bor).
const queryScriptSchemaDoc = `kind: document
name: Sale
header:
  - name: item
    type: ref
    ref: Catalog.Items
  - name: quantity
    type: decimal
    precision: 18
    scale: 3
post_registers: [Sales]
script_inline: |
  rows := query.run("SELECT i.price AS price, i.title AS title FROM Catalog.Items AS i WHERE i.id = &Id", {Id: header.item})
  if len(rows) != 1 {
      reject("tovar topilmadi")
  }
  price := rows[0].price
  // Röyxat parametri (O100); qatorning töldirilmagan havolasi (undefined) hisobga olinmaydi.
  same := query.run("SELECT i.price AS price FROM Catalog.Items AS i WHERE i.id IN (&Ids)", {Ids: [header.item, undefined]})
  if len(same) != 1 || same[0].price != price {
      reject("röyxat parametri")
  }
  // Qatorlar jadvali (O101): value_table va map'lar massivi, haqiqiy sörovda.
  vt := value_table(["item", "qty"])
  vt.add({item: header.item, qty: decimal(header.quantity)})
  sums := query.run("SELECT r.item.title AS title, r.qty * r.item.price AS amount FROM &Rows(item Catalog.Items, qty decimal(18,3)) AS r", {Rows: vt})
  if len(sums) != 1 || sums[0].title != "A tovar" || sums[0].amount != decimal(header.quantity) * price {
      reject("jadval parametri")
  }
  if len(query.run("SELECT r.n AS n FROM &Rows(n int) AS r WHERE r.n > 1", {Rows: [{n: 1}, {n: 2}, {n: 3}]})) != 2 {
      reject("jadval parametri: map'lar")
  }
  movements.Sales.add({
      movement_kind: "receipt",
      item: header.item,
      amount: (decimal(header.quantity) * price).round(2)
  })
`

func TestSQLite_ScriptQuery(t *testing.T) {
	ctx := context.Background()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml":  &fstest.MapFile{Data: []byte(queryScriptSchemaItems)},
		"registers/sales.yaml": &fstest.MapFile{Data: []byte(queryScriptSchemaStock)},
		"documents/sale.yaml":  &fstest.MapFile{Data: []byte(queryScriptSchemaDoc)},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "q.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	if err := sqlite.ApplyDDL(ctx, eng.DB(), ddl.Statements()); err != nil {
		t.Fatalf("ApplyDDL: %v", err)
	}

	const itemID = "01a0cf92-0000-7000-8000-00000000aa01"
	const docID = "01a0cf92-0000-7000-8000-00000000bb01"
	if err := eng.Insert(ctx, storage.Record{Table: "catalog_items", ID: itemID,
		Fields: map[string]interface{}{"title": "A tovar", "price": "12.50", "deleted": false}}); err != nil {
		t.Fatalf("catalog insert: %v", err)
	}
	if err := eng.Insert(ctx, storage.Record{Table: "document_sale", ID: docID,
		Fields: map[string]interface{}{"item": itemID, "quantity": "3.000", "posted": false, "deleted": false}}); err != nil {
		t.Fatalf("document insert: %v", err)
	}

	res, err := Post(ctx, reg, eng, businesslogic.NewTengoEngine(), Input{
		Document:   reg.Documents["Sale"],
		DocumentID: docID,
		Period:     time.Date(2026, 9, 23, 10, 0, 0, 0, time.UTC),
		Header:     map[string]interface{}{"item": itemID, "quantity": "3.000"},
	})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if len(res.Movements) != 1 || res.Movements[0].Fields["amount"] != "37.5" {
		t.Fatalf("so'rovdan olingan narx harakatga tushishi kerak (3 * 12.50 = 37.50): %+v", res.Movements)
	}

	// Topilmagan tovar — skript reject qiladi (so'rov bo'sh natija beradi).
	if err := eng.Insert(ctx, storage.Record{Table: "document_sale", ID: "01a0cf92-0000-7000-8000-00000000bb02",
		Fields: map[string]interface{}{"item": itemID, "quantity": "1.000", "posted": false, "deleted": false}}); err != nil {
		t.Fatal(err)
	}
	_, err = Post(ctx, reg, eng, businesslogic.NewTengoEngine(), Input{
		Document:   reg.Documents["Sale"],
		DocumentID: "01a0cf92-0000-7000-8000-00000000bb02",
		Period:     time.Date(2026, 9, 23, 10, 0, 0, 0, time.UTC),
		Header:     map[string]interface{}{"item": "01a0cf92-0000-7000-8000-0000000000ff", "quantity": "1.000"},
	})
	if err == nil {
		t.Fatal("noma'lum tovar uchun reject kutilgandi")
	}
}
