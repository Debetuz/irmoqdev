package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

func tagBlank(t *testing.T, text string) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := xlsx.Write(&b, "Blank", []string{text}, [][]xlsx.Cell{{{Text: "{title}"}}}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Element körinişi: withAuth tekşirgandan keyin qator boşqa doiraga ötgan bölsa u qaytarilmaydi.
func TestCatalogView_RowScope(t *testing.T) {
	onServers(t, catalogPrintFS(t), true, func(t *testing.T, ts *httptest.Server, srv *Server) {
		base := ts.URL + "/api/v1/"
		const pw = "correct-horse-1"
		if code, m := rbacCall(t, "POST", base+"auth/setup", "", map[string]any{"username": "cvboss", "password": pw}); code >= 300 {
			t.Fatal(code, m)
		}
		admin := rbacLogin(t, ts.URL, "cvboss", pw)
		rbacCall(t, "POST", base+"users", admin, map[string]any{"name": "cvnorth", "password": pw, "roles": []string{"North"}, "attrs": map[string]string{"region": "N"}})
		_, unit := rbacCall(t, "POST", base+"catalogs/Units", admin, map[string]any{"title": "dona", "code": "PCS"})
		cat := srv.reg().Catalogs["Items"]
		for region, want := range map[string]error{"N": nil, "S": storage.ErrNotFound} {
			_, m := rbacCall(t, "POST", base+"catalogs/Items", admin, map[string]any{"title": "Non", "region": region, "unit": unit["id"], "price": "1.00", "cost": "1.00"})
			req, err := srv.previewAs(httptest.NewRequest("GET", "/", nil), "cvnorth")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := srv.catalogView(req, cat, fmt.Sprint(m["id"])); !errors.Is(err, want) {
				t.Errorf("%s: %v %v", region, err, m)
			}
		}
	})
}

// Hujjatning öz `number` maydoni roldan yaşirilgan bölsa u havola nomida ham körinmaydi.
func TestRefLabel_HiddenNumber(t *testing.T) {
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	onServers(t, fstest.MapFS{
		"documents/act.yaml": f("kind: document\nname: Act\nheader:\n  - {name: number, type: string, length: 20}\n"),
		"roles/r.yaml":       f("kind: role\nname: R\npermissions:\n  documents: {Act: [read]}\nhidden_fields:\n  documents: {Act: [number]}\n"),
	}, false, func(t *testing.T, ts *httptest.Server, srv *Server) {
		_, m := doJSON(t, "POST", ts.URL+"/api/v1/documents/Act", map[string]any{"header": map[string]any{"number": "MAXFIY-7"}})
		id := fmt.Sprint(m["id"])
		if got := srv.refLabelMap(context.Background(), "document", "Act", id)[id]; got != "MAXFIY-7" {
			t.Errorf("oçiq: %q %v", got, m)
		}
		ctx := srv.withPrincipal(context.Background(), &principal{Name: "r", defs: []*metadata.RoleDef{srv.reg().Roles["R"]}}, "r")
		if got := srv.refLabelMap(ctx, "document", "Act", id)[id]; got != "" {
			t.Errorf("yaşirin raqam: %q", got)
		}
	})
}

// YAML özgarmay faqat blank almaştirilsa ham qayta yuklaş yangi faylni oladi.
func TestConfiguratorReload_PrintFiles(t *testing.T) {
	dir := t.TempDir()
	put := func(rel string, data []byte) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("catalogs/items.yaml", []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\nprint_forms:\n  - {name: Blank, template: templates/tag.xlsx}\n"))
	put("templates/tag.xlsx", tagBlank(t, "ESKI"))
	ts := testServerSQLiteReg(t, mustLoad(t, dir), nil, func(s *Server) { s.SchemaDir = dir })
	_, m := doJSON(t, "POST", ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Non"})
	printed := func() string {
		t.Helper()
		resp, err := http.Get(ts.URL + "/api/v1/catalogs/Items/" + fmt.Sprint(m["id"]) + "/print/Blank.xlsx")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var b bytes.Buffer
		_, _ = b.ReadFrom(resp.Body)
		rows, err := xlsx.Read(b.Bytes(), 10)
		if err != nil {
			t.Fatal(err)
		}
		return rows[0][0]
	}
	if got := printed(); got != "ESKI" {
		t.Fatal(got)
	}
	put("templates/tag.xlsx", tagBlank(t, "YANGI"))
	if _, b := doJSON(t, "POST", ts.URL+"/api/v1/configurator/reload", nil); b["changed"] != true {
		t.Errorf("reload: %v", b)
	}
	if got := printed(); got != "YANGI" {
		t.Errorf("blank: %q", got)
	}
	if _, b := doJSON(t, "POST", ts.URL+"/api/v1/configurator/reload", nil); b["changed"] != false {
		t.Errorf("ikkinçi reload: %v", b)
	}
	// Nomaʼlum örinbosarli blankdan ham saqlab böladigan maket çiqadi.
	put("templates/bad.xlsx", tagBlank(t, "{missing}"))
	_, d := doJSON(t, "POST", ts.URL+"/api/v1/configurator/print-layout/catalog/Items", map[string]any{"template": "templates/bad.xlsx"})
	if raw := fmt.Sprint(d["layout"]); !strings.Contains(raw, "(missing)") || !strings.Contains(fmt.Sprint(d["notes"]), "unknown_field") {
		t.Errorf("maket: %v", d)
	}
}

func TestExpandChars_Int64(t *testing.T) {
	m := expandChars(map[string]any{"c": `{"n": 9007199254740993}`}, []string{"c"})
	if got := fmt.Sprint(m["c"]); got != "map[n:9007199254740993]" {
		t.Error(got)
	}
}
