package standalone

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

func pricedItemsSchema(priceName string) fstest.MapFS {
	return fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n" +
		"  - name: title\n    type: string\n    length: 100\n" +
		"  - name: " + priceName + "\n    id: p1\n    type: decimal\n    precision: 18\n    scale: 2\n")}}
}

// `id:` böyiça qayta nomlaş YANGI yaratilgan bazada ham işlaşi kerak (2026-12-19): xarita ilgari faqat migratsiya
// işlaganda töldirilardi, şuning uçun birinçi qayta nomlaş "yangi ustun" deb öqilib, eski qiymat taşlandiq
// ustunda qolardi va har yangi yozuv NOT NULL xatosi berardi.
func TestRun_FieldIDRename_OnFreshDatabase_KeepsData(t *testing.T) {
	dbPath := filepath.Join(testutil.TempDir(t), "app.db")
	base, stop := startApp(t, pricedItemsSchema("price"), dbPath)
	resp, err := http.Post(base+"/api/v1/catalogs/Items", "application/json", bytes.NewBufferString(`{"title":"Noutbuk","price":"10.50"}`))
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST: %v %v", resp, err)
	}
	resp.Body.Close()
	if err := stop(); err != nil {
		t.Fatal(err)
	}

	base, stop = startApp(t, pricedItemsSchema("cost"), dbPath)
	defer func() { _ = stop() }()
	resp, err = http.Get(base + "/api/v1/catalogs/Items")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var items []map[string]any
	if err := json.Unmarshal(body, &items); err != nil || len(items) != 1 {
		t.Fatalf("ro'yxat: %s (%v)", body, err)
	}
	if items[0]["cost"] != "10.50" {
		t.Fatalf("qayta nomlangan maydon qiymati saqlanmagan: cost=%v (%s)", items[0]["cost"], body)
	}
	if _, has := items[0]["price"]; has {
		t.Fatalf("eski nom javobda qolmasligi kerak: %s", body)
	}
	// Yangi yozuv ham ishlashi kerak (tashlandiq NOT NULL ustun qolmagan).
	resp, err = http.Post(base+"/api/v1/catalogs/Items", "application/json", bytes.NewBufferString(`{"title":"Sichqoncha","cost":"3.25"}`))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("qayta nomlashdan keyin yangi element yozilmadi: %d %s", resp.StatusCode, b)
	}
}
