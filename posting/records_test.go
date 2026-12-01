package posting

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Hujjatga bo'ysunuvchi ma'lumot registriga yozish (2026-09-14).

func recorderPostingSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n")},
		"information_registers/set.yaml": &fstest.MapFile{Data: []byte("kind: information_register\nname: SetPrices\nrecorder: true\n" +
			"dimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
			"fields:\n  - name: price\n    type: decimal\n    precision: 18\n    scale: 2\n")},
		"documents/price_setting.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: PriceSetting\n" +
			"header:\n  - name: number\n    type: string\n" +
			"tabular_sections:\n  rows:\n    - name: item\n      type: ref\n      ref: Catalog.Items\n    - name: price\n      type: decimal\n      precision: 18\n      scale: 2\n" +
			"post_info_registers: [SetPrices]\n" +
			"script_inline: |\n  for row in rows {\n      records.SetPrices.add({item: row.item, price: decimal(row.price)})\n  }\n")},
		"documents/rogue.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Rogue\n" +
			"header:\n  - name: number\n    type: string\n" +
			"script_inline: |\n  records.SetPrices.add({item: \"item-1\", price: decimal(\"1\")})\n")},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

func TestPost_InfoRecords_WrittenWithRecorderFields(t *testing.T) {
	reg := recorderPostingSchema(t)
	store := newFakeStore()
	period := time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC)
	in := Input{
		Document:   reg.Documents["PriceSetting"],
		DocumentID: "doc-1",
		Period:     period,
		Sections: map[string][]map[string]interface{}{
			"rows": {{"item": "item-1", "price": "10"}, {"item": "item-2", "price": "5.5"}},
		},
	}
	res, err := Post(context.Background(), reg, store, businesslogic.NewTengoEngine(), in)
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if len(res.Records) != 2 {
		t.Fatalf("Result.Records = %+v", res.Records)
	}
	recs := store.committed[postgres.InfoRegisterTable("SetPrices")]
	if len(recs) != 2 {
		t.Fatalf("yozilgan qatorlar soni = %d, kutilgan 2", len(recs))
	}
	for i, rec := range recs {
		f := rec.Fields
		if f["recorder_id"] != "doc-1" || f["recorder_type"] != "PriceSetting" || f["line_no"] != int64(i+1) {
			t.Errorf("qator %d recorder maydonlari: %#v", i, f)
		}
		if p, ok := f["period"].(time.Time); !ok || !p.Equal(period) {
			t.Errorf("qator %d period = %v, kutilgan hujjat sanasi", i, f["period"])
		}
		if rec.ID != "" {
			t.Errorf("ma'lumot registri qatorida sintetik id bo'lmasligi kerak: %q", rec.ID)
		}
	}
	if recs[0].Fields["price"] != "10" || recs[1].Fields["price"] != "5.5" {
		t.Errorf("narxlar: %v %v", recs[0].Fields["price"], recs[1].Fields["price"])
	}
}

func TestPost_InfoRecords_UndeclaredRegisterRejected(t *testing.T) {
	reg := recorderPostingSchema(t)
	store := newFakeStore()
	_, err := Post(context.Background(), reg, store, businesslogic.NewTengoEngine(), Input{
		Document:   reg.Documents["Rogue"],
		DocumentID: "doc-1",
		Period:     time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC),
	})
	if err == nil || !strings.Contains(err.Error(), "post_info_registers") {
		t.Fatalf("e'lon qilinmagan registrga yozish rad etilishi kerak edi: %v", err)
	}
	if len(store.committed) != 0 {
		t.Errorf("hech narsa yozilmasligi kerak edi: %v", store.committed)
	}
}
