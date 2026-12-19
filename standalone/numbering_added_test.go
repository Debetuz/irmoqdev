package standalone

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// Tekşiruv H4 (2026-12-20): mavjud hujjatga keyin `numbering:` qöşilsa SQLite bazali dastur oçilmasdi - SQLite
// mavjud jadvalga UNIQUE ustun qöşişga ruxsat bermaydi ("Cannot add a UNIQUE column"), har ishga tuşişda yana bitta
// zaxira olinardi. Endi ustun UNIQUE'siz qöşiladi, noyoblik alohida indeks bilan; eski hujjatlar raqamsiz qoladi,
// yangilari 000001 dan raqam oladi. Ikkala raqam berish rejimi.
func TestRun_NumberingAddedLater(t *testing.T) {
	for _, assign := range []string{"create", "post"} {
		t.Run(assign, func(t *testing.T) {
			dbPath := filepath.Join(testutil.TempDir(t), "num.db")
			file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
			schema := func(numbering string) fstest.MapFS {
				return fstest.MapFS{"documents/sale.yaml": file("kind: document\nname: Sale\nheader:\n" +
					"  - {name: note, type: string, length: 50}\n" + numbering)}
			}
			url, stop := startApp(t, schema(""), dbPath)
			c := compatClient{t, url}
			oldID := c.do(http.MethodPost, "/api/v1/documents/Sale", map[string]any{"header": map[string]any{"note": "eski"}})["id"].(string)
			if err := stop(); err != nil {
				t.Fatal(err)
			}

			url, stop = startApp(t, schema("numbering: {prefix: \"SAL-\", assign: "+assign+"}\n"), dbPath)
			defer func() {
				if err := stop(); err != nil {
					t.Fatal(err)
				}
			}()
			c = compatClient{t, url}
			number := func(id string) string {
				t.Helper()
				h, _ := c.do(http.MethodGet, "/api/v1/documents/Sale/"+id, nil)["header"].(map[string]any)
				if h == nil {
					return ""
				}
				s, _ := h["number"].(string)
				return s
			}
			if n := number(oldID); n != "" {
				t.Fatalf("eski hujjat raqamsiz qolişi kerak edi: %q", n)
			}
			var got []string
			for i := 0; i < 2; i++ {
				id := c.do(http.MethodPost, "/api/v1/documents/Sale", map[string]any{"header": map[string]any{"note": "yangi"}})["id"].(string)
				if assign == "post" {
					c.do(http.MethodPost, "/api/v1/documents/Sale/"+id+"/post", map[string]any{})
				}
				got = append(got, number(id))
			}
			if !strings.HasSuffix(got[0], "-000001") || !strings.HasSuffix(got[1], "-000002") || !strings.HasPrefix(got[0], "SAL-") {
				t.Fatalf("yangi hujjatlar raqamlari: %v", got)
			}
		})
	}
}
