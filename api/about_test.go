package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/version"
)

// "Dastur haqida" (B44): /metadata -> about.

func TestAbout_SavdoBase(t *testing.T) {
	ts := testServerSQLiteSavdoWith(t, func(s *Server) {
		s.Backend = "sqlite"
		s.DBPath = "/tmp/savdo.db"
	})
	resp, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET metadata: %d", resp.StatusCode)
	}
	about, _ := meta["about"].(map[string]any)
	if about == nil {
		t.Fatalf("about yo'q: %v", meta["about"])
	}
	if about["platform"] != "IRMOQ" || about["platform_version"] != version.Version || about["backend"] != "sqlite" || about["db_path"] != "/tmp/savdo.db" {
		t.Errorf("about = %v", about)
	}
	app, _ := about["app"].(map[string]any)
	if app["vendor"] != "FINSOFT XK" || app["version"] != "1.4.0" || app["copyright"] == "" {
		t.Errorf("about.app = %v", app)
	}
	if ed, _ := app["edition"].(map[string]any); ed["uz-Latn"] != "Standart" || ed["ru"] != "Стандарт" {
		t.Errorf("edition = %v", app["edition"])
	}
}

// Pullik nashr qatlami nashr nomini almashtiradi; PostgreSQL rejimida yo'l berilmaydi;
// admin bo'lmagan foydalanuvchiga SQLite fayl yo'li ko'rsatilmaydi.
func TestAbout_EditionOverlayAndPaths(t *testing.T) {
	reg, err := metadata.LoadDirs(filepath.Join("..", "configs", "savdo"), savdoProDir(t))
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	srv := NewServer(reg, nil)
	srv.Backend = "postgres"
	srv.DBPath = "postgres://parol@host/db"
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	about := meta["about"].(map[string]any)
	if _, ok := about["db_path"]; ok {
		t.Errorf("PostgreSQL rejimida db_path bo'lmasligi kerak: %v", about)
	}
	app := about["app"].(map[string]any)
	// Nashr relizi - pullik qatlamning app_edition.yaml'idan (qatlam o'z relizlarini mustaqil oshiradi).
	if ed := app["edition"].(map[string]any); ed["uz-Latn"] != "Boşqaruv hisobi" || reg.AppEdition == nil || app["version"] != reg.AppEdition.Version || app["version"] == "" || app["vendor"] != "FINSOFT XK" {
		t.Errorf("nashr almashmadi: %v", app)
	}

	srv.Backend = "sqlite"
	srv.DBPath = "/data/x.db"
	if a := srv.aboutJSON(nil, &principal{Name: "ali"}); a["db_path"] != nil || a["user"] != "ali" {
		t.Errorf("admin bo'lmagan: %v", a)
	}
	if a := srv.aboutJSON(nil, &principal{Name: "root", Admin: true}); a["db_path"] != "/data/x.db" {
		t.Errorf("admin: %v", a)
	}
}

// B44: ishlab chiqaruvchi logotipi va dastur belgisi - faqat app.yaml'da e'lon qilingan fayl, ochiq marshrut.
func TestSQLite_AppLogo(t *testing.T) {
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { s.PackFS = os.DirFS(filepath.Join("..", "configs", "savdo")) })
	for _, k := range []string{"logo", "icon"} {
		resp, err := http.Get(ts.URL + "/api/v1/app/" + k)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/svg+xml" || resp.Header.Get("Content-Security-Policy") == "" {
			t.Errorf("%s: %d %q", k, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
	}
	if resp, _ := http.Get(ts.URL + "/api/v1/app/app.yaml"); resp.StatusCode != http.StatusNotFound {
		t.Errorf("ixtiyoriy fayl berilmasligi kerak: %d", resp.StatusCode)
	}
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if app := meta["about"].(map[string]any)["app"].(map[string]any); app["logo"] != true || app["icon"] != true {
		t.Errorf("about.app = %v", app)
	}
}
