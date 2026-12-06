package onec

import (
	"context"
	"os"
	"testing"

	"github.com/shopspring/decimal"
)

// Jonli 1C bazasi bilan sinov (docs/onec_bux_reja_2026-12-06.md, invariant 8): faqat muhit o'zgaruvchisi
// berilganda ishlaydi, natija repozitoriyga yozilmaydi.
//
//	IRMOQ_ONEC_LIVE_URL=http://localhost:18314 IRMOQ_ONEC_LIVE_USER=... go test -run Live -v ./internal/onec
func TestLive_Accounting651(t *testing.T) {
	url := os.Getenv("IRMOQ_ONEC_LIVE_URL")
	if url == "" {
		t.Skip("IRMOQ_ONEC_LIVE_URL berilmagan")
	}
	c, err := New(Config{URL: url, User: os.Getenv("IRMOQ_ONEC_LIVE_USER"), Password: os.Getenv("IRMOQ_ONEC_LIVE_PASSWORD")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	info, err := c.Ping(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("OData: %d obyekt", len(info.Entities))

	items, err := c.List(ctx, "Catalog_Номенклатура", ListOptions{All: true, Select: "Ref_Key,Code,Description,Артикул,IsFolder,Parent_Key,DeletionMark"})
	if err != nil {
		t.Fatal(err)
	}
	folders := 0
	for _, r := range items {
		if r["IsFolder"] == true {
			folders++
		}
	}
	t.Logf("Номенклатура: %d (guruh %d)", len(items), folders)

	for _, e := range []string{"Catalog_Контрагенты", "Catalog_Склады", "Catalog_КлассификаторЕдиницИзмерения", "Catalog_Организации",
		"Document_ПоступлениеТоваровУслуг", "Document_ПриходныйКассовыйОрдер", "Document_ПоступлениеНаРасчетныйСчет"} {
		rows, err := c.List(ctx, e, ListOptions{All: true, Select: "Ref_Key"})
		if err != nil {
			t.Errorf("%s: %v", e, err)
			continue
		}
		t.Logf("%s: %d", e, len(rows))
	}

	docs, err := c.List(ctx, "Document_РеализацияТоваровУслуг", ListOptions{Top: 3, OrderBy: "Date desc", Select: "Ref_Key,Number,Date,Posted,СуммаДокумента"})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Реализация (oxirgi 3): %d", len(docs))
	for _, d := range docs {
		if _, ok := d["СуммаДокумента"].(decimal.Decimal); !ok {
			t.Errorf("СуммаДокумента decimal emas: %T", d["СуммаДокумента"])
		}
	}
	if len(docs) > 0 {
		full, err := c.Get(ctx, "Document_РеализацияТоваровУслуг", docs[0]["Ref_Key"].(string), "")
		if err != nil {
			t.Fatal(err)
		}
		rows, _ := full["Товары"].([]any)
		sum := decimal.Zero
		for _, r := range rows {
			if s, ok := r.(map[string]any)["Сумма"].(decimal.Decimal); ok {
				sum = sum.Add(s)
			}
		}
		t.Logf("hujjat: %d qator, qatorlar yig'indisi %s, СуммаДокумента %v", len(rows), sum, full["СуммаДокумента"])
	}
}
