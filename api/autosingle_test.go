package api

import (
	"net/http"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// auto_single (2026-12-06, 1C "Несколько организаций"): /api/v1/metadata maydon belgisini beradi; forma tayangan
// so'rov (`?limit=2`) faqat faol elementlarni sanaydi - o'chirishga belgilangani hisobga olinmaydi.
func TestSQLite_AutoSingle_MetadataAndCount(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/orgs.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Orgs\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"documents/d.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: D\nheader:\n" +
			"  - {name: org, type: ref, ref: Catalog.Orgs, auto_single: true}\n  - {name: note, type: string, length: 20}\n" +
			"tabular_sections:\n  rows:\n    - {name: org2, type: ref, ref: Catalog.Orgs, auto_single: true}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, nil, nil)

	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	docs, _ := meta["documents"].([]any)
	if len(docs) != 1 {
		t.Fatalf("documents: %v", docs)
	}
	d := docs[0].(map[string]any)
	header := d["header"].([]any)
	if header[0].(map[string]any)["auto_single"] != true {
		t.Errorf("org: auto_single yo'q: %v", header[0])
	}
	if _, has := header[1].(map[string]any)["auto_single"]; has {
		t.Errorf("note: auto_single chiqmasligi kerak: %v", header[1])
	}
	sec := d["sections"].([]any)[0].(map[string]any)["fields"].([]any)[0].(map[string]any)
	if sec["auto_single"] != true {
		t.Errorf("tabel qismi: auto_single yo'q: %v", sec)
	}

	count := func() int {
		_, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Orgs?limit=2", nil)
		return len(list)
	}
	_, a := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Orgs", map[string]any{"title": "A"})
	if n := count(); n != 1 {
		t.Fatalf("bitta tashkilot: %d", n)
	}
	_, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Orgs", map[string]any{"title": "B"})
	if n := count(); n != 2 {
		t.Fatalf("ikki tashkilot: %d", n)
	}
	if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Orgs/"+b["id"].(string)+"/deletion-mark", map[string]any{"deleted": true}); resp.StatusCode != http.StatusOK {
		t.Fatalf("belgilash: %d %v", resp.StatusCode, body)
	}
	if n := count(); n != 1 {
		t.Fatalf("o'chirishga belgilangani sanalmasligi kerak: %d", n)
	}
	// Yashirilgan maydon qiymati saqlashda yuboriladi - oddiy hujjat yaratish.
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/D", map[string]any{
		"header": map[string]any{"org": a["id"], "note": "x"}, "sections": map[string]any{"rows": []map[string]any{{"org2": a["id"]}}},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("hujjat: %d %v", resp.StatusCode, body)
	}
}
