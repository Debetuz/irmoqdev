package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// O167: administrator işlatilmagan rasmlarni körib, öçiradi. Bazaning istalgan joyida (tarix versiyasi ham) turgan rasm qoladi.

func TestSQLite_UnusedImages(t *testing.T) {
	var srv *Server
	runUnusedImages(t, testServerSQLiteReg(t, imageAccessReg(t), nil, func(s *Server) { srv = s }), func() *Server { return srv })
}

func TestIntegration_UnusedImages(t *testing.T) {
	var srv *Server
	runUnusedImages(t, testServerPostgresReg(t, imageAccessReg(t), nil, func(s *Server) { srv = s }), func() *Server { return srv })
}

func runUnusedImages(t *testing.T, ts *httptest.Server, srv func() *Server) {
	ctx := context.Background()
	store := srv().Store.(storage.AttachmentStore)
	add := func(table string, age time.Duration) string {
		t.Helper()
		id := uuid.Must(uuid.NewV7()).String()
		if err := store.AddAttachment(ctx, storage.Attachment{ID: id, Table: table, FileName: "a.png", ContentType: "image/png", Size: 100,
			SHA256: "x", CreatedAt: time.Now().Add(-age)}, pngBytes(t)); err != nil {
			t.Fatal(err)
		}
		return id
	}
	const old = 25 * time.Hour
	call := func(method, p string, body any) map[string]any {
		t.Helper()
		resp, m := doJSON(t, method, ts.URL+"/api/v1/"+p, body)
		if resp.StatusCode >= 300 {
			t.Fatalf("%s %s: %d %v", method, p, resp.StatusCode, m)
		}
		return m
	}
	if m := call("GET", "trash/images", nil); m["count"] != float64(0) {
		t.Fatalf("böş baza: %v", m)
	}

	used := map[string]string{}
	img := func(where string) string {
		id := add(imagesTable, old)
		used[where] = id
		return id
	}
	good := func(more map[string]any) map[string]any {
		body := map[string]any{"title": "T", "region": "N"}
		for k, v := range more {
			body[k] = v
		}
		return call("POST", "catalogs/Goods", body)
	}
	good(map[string]any{"photo": img("maʼlumotnoma")})
	good(map[string]any{"photo": strings.ToUpper(img("katta harfli id"))})
	good(map[string]any{"props": map[string]any{"scan": img("xususiyat (JSON)")}})
	card := good(map[string]any{"photo": img("faqat tarix versiyasida")})
	call("PUT", "catalogs/Goods/"+card["id"].(string), map[string]any{"photo": "", "version": 1})
	call("POST", "documents/Act", map[string]any{"header": map[string]any{"region": "N", "photo": img("hujjat sarlavhasi")},
		"sections": map[string]any{"rows": []any{map[string]any{"note": "x", "photo": img("hujjat qatori"), "props": map[string]any{"scan": img("qatordagi xususiyat")}}}}})
	call("POST", "info-registers/Shelf", map[string]any{"region": "S", "period": "2026-12-01T00:00:00Z", "plan": img("maʼlumot registri")})
	call("POST", "tasks/Check", map[string]any{"title": "a", "photo": img("topşiriq")})
	call("PUT", "constants", map[string]any{"values": map[string]any{"logo": img("konstanta")}, "version": 0})
	used["hali bir kun bölmagan"] = add(imagesTable, 23*time.Hour)
	used["rasm emas, biriktirilgan fayl"] = add("catalog_goods", old)
	lost := []string{add(imagesTable, old), add(imagesTable, 400*24*time.Hour)}

	if m := call("GET", "trash/images", nil); m["count"] != float64(2) || m["size"] != float64(200) {
		t.Errorf("işlatilmagan: %v, kutilgan 2 ta, 200 bayt", m)
	}
	if m := call("POST", "trash/images/delete", nil); m["deleted"] != float64(2) || m["size"] != float64(200) {
		t.Errorf("öçirildi: %v, kutilgan 2 ta, 200 bayt", m)
	}
	for where, id := range used {
		if _, _, err := store.GetAttachment(ctx, id); err != nil {
			t.Errorf("%s: rasm yöqoldi: %v", where, err)
		}
	}
	for _, id := range lost {
		if _, _, err := store.GetAttachment(ctx, id); err == nil {
			t.Errorf("işlatilmagan rasm qoldi: %s", id)
		}
	}
	if m := call("POST", "trash/images/delete", nil); m["deleted"] != float64(0) {
		t.Errorf("ikkinçi marta: %v", m)
	}

	// Bazaning bir qismi öqilmasa heç narsa öçirilmaydi: rasm aynan öşa yerda turgan bölişi mumkin.
	e, ok := srv().Store.(*sqlite.Engine)
	if !ok {
		return
	}
	kept := add(imagesTable, old)
	if res, err := e.DB().ExecContext(ctx, "UPDATE "+storage.VersionsTable+" SET data = x'01ffff'"); err != nil {
		t.Fatal(err)
	} else if n, _ := res.RowsAffected(); n == 0 {
		t.Fatal("buziladigan versiya yöq")
	}
	if resp, m := doJSON(t, http.MethodPost, ts.URL+"/api/v1/trash/images/delete", nil); resp.StatusCode < 400 {
		t.Errorf("buzuq versiya bilan: %d %v, xato kutilgan", resp.StatusCode, m)
	}
	if _, _, err := store.GetAttachment(ctx, kept); err != nil {
		t.Errorf("buzuq versiya bilan rasm öçdi: %v", err)
	}
}
