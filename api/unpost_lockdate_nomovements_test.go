package api

import (
	"net/http"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Tekşiruv №8 (2026-12-20): taqiqlaş sanasi hujjatning özi böyiça ham tekşiriladi. Avval faqat registr va provodka
// harakatlari tekşirilardi - harakat yozmaydigan ötkazilgan hujjatni yopilgan davrda ötkazişdan çiqariş yoki
// öçirişga belgilaş mumkin edi.
func TestSQLite_UnpostLockDateWithoutMovements(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"documents/note.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Memo\nheader:\n  - {name: text, type: string, length: 50}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, nil, nil)
	api := ts.URL + "/api/v1/"
	resp, b := doJSON(t, http.MethodPost, api+"documents/Memo", map[string]any{"header": map[string]any{"text": "x"}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("yaratiş: %d %v", resp.StatusCode, b)
	}
	id := b["id"].(string)
	if resp, b := doJSON(t, http.MethodPost, api+"documents/Memo/"+id+"/post", map[string]any{"period": "2026-03-05T10:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("ötkaziş: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPut, api+"settings/lock-date", map[string]any{"date": "2026-03-31"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("taqiqlaş sanasi: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, api+"documents/Memo/"+id+"/unpost", nil); resp.StatusCode != http.StatusConflict || b["code"] != "period_locked" {
		t.Fatalf("yopilgan davrda ötkazişdan çiqariş rad etilişi kerak: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, api+"documents/Memo/"+id+"/deletion-mark", map[string]any{"deleted": true}); resp.StatusCode != http.StatusConflict || b["code"] != "period_locked" {
		t.Fatalf("yopilgan davrda öçirişga belgilaş rad etilişi kerak: %d %v", resp.StatusCode, b)
	}
	// Taqiqlaş olib taşlansa - ruxsat.
	doJSON(t, http.MethodPut, api+"settings/lock-date", map[string]any{"date": ""})
	if resp, b := doJSON(t, http.MethodPost, api+"documents/Memo/"+id+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("ötkazişdan çiqariş: %d %v", resp.StatusCode, b)
	}
}
