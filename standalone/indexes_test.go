package standalone

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

func skuSchema(unique bool) fstest.MapFS {
	yml := "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n  - {name: sku, type: string, length: 20, optional: true}\n"
	if unique {
		yml += "indexes:\n  - {fields: [sku], unique: true}\n"
	}
	return fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte(yml)}}
}

// B66 + B51: yangi reliz noyoblik qo'shadi, mijoz bazasida takrorlar bor - dastur OCHILADI (noyoblik
// yoqilmaydi, administratorga ogohlantirish); takrorlar tuzatilgach keyingi ishga tushishda yoqiladi.
func TestRun_UniqueIndexWithExistingDuplicates(t *testing.T) {
	db := filepath.Join(testutil.TempDir(t), "ix.db")
	base, stop := startApp(t, skuSchema(false), db)
	var ids []string
	for _, title := range []string{"a", "b"} {
		code, m := doReq(t, http.MethodPost, base+"/api/v1/catalogs/Items", `{"title":"`+title+`","sku":"X1"}`)
		if code != http.StatusCreated {
			t.Fatalf("%d %v", code, m)
		}
		ids = append(ids, m["id"].(string))
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}

	base, stop = startApp(t, skuSchema(true), db)
	_, meta := doReq(t, http.MethodGet, base+"/api/v1/metadata", "")
	list, _ := meta["index_problems"].([]any)
	if len(list) != 1 || !strings.Contains(list[0].(string), "X1 (2 ta)") {
		t.Fatalf("index_problems: %v", meta["index_problems"])
	}
	if code, m := doReq(t, http.MethodPut, base+"/api/v1/catalogs/Items/"+ids[1], `{"title":"b","sku":"X2","version":1}`); code != http.StatusNoContent {
		t.Fatalf("tuzatish: %d %v", code, m)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}

	base, stop = startApp(t, skuSchema(true), db)
	defer func() { _ = stop() }()
	_, meta = doReq(t, http.MethodGet, base+"/api/v1/metadata", "")
	if meta["index_problems"] != nil {
		t.Fatalf("tuzatilgach ogohlantirish qolmasligi kerak: %v", meta["index_problems"])
	}
	if code, m := doReq(t, http.MethodPost, base+"/api/v1/catalogs/Items", `{"title":"c","sku":"X1"}`); code != http.StatusConflict || m["code"] != "unique_violation" {
		t.Fatalf("noyoblik: %d %v", code, m)
	}
}
