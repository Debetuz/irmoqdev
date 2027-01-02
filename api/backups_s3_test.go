package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/autobackup"
	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Zaxirani tiklab tekşirish va S3 (B77): avtomatik nusxa tekşiriladi va S3 ga yuklanadi; buzilgan nusxa
// tekşiruvdan o'tmaydi; S3 sozlamasida maxfiy kalit qaytarilmaydi va bo'sh yuborilsa eskisi qoladi.
func TestSQLite_BackupVerifyAndS3(t *testing.T) {
	reg := savdoSchema(t)
	dir := testutil.TempDir(t)
	dbPath := filepath.Join(dir, "savdo.db")
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	ddl, _ := sqlite.GenerateDDL(reg)
	if err := sqlite.ApplyDDL(context.Background(), eng.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	objects := map[string]string{}
	var auths []string
	var denyUsers atomic.Bool
	s3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if denyUsers.Load() && strings.HasSuffix(r.URL.Path, autobackup.AuthFile("")) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		objects[r.URL.Path] = string(b)
		auths = append(auths, r.Header.Get("Authorization"))
		mu.Unlock()
	}))
	t.Cleanup(s3.Close)

	users := filepath.Join(dir, "auth.json")
	if err := os.WriteFile(users, []byte(`{"users":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := NewServer(reg, eng)
	srv.Backups = autobackup.ForSQLite(dbPath, &metadata.BackupDef{Every: 24 * time.Hour, KeepLast: 3}, func() string { return users })
	srv.WireBackupChecks()
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)

	// S3 sozlanmagan.
	if _, b := doJSON(t, http.MethodGet, ts.URL+"/api/v1/backups/s3", nil); b["configured"] != false {
		t.Fatalf("sozlanmagan: %v", b)
	}
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/backups/s3/test", nil); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("sozlanmagan test: %d", resp.StatusCode)
	}
	// Noto'g'ri sozlama.
	if resp, _ := doJSON(t, http.MethodPut, ts.URL+"/api/v1/backups/s3", map[string]any{"endpoint": "ftp://x", "bucket": "b", "access_key": "a", "secret_key": "s"}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("ftp: %d", resp.StatusCode)
	}
	cfg := map[string]any{"endpoint": s3.URL, "bucket": "zaxira", "prefix": "savdo", "access_key": "AKTEST", "secret_key": "SECRET-123", "path_style": true}
	if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/backups/s3", cfg); resp.StatusCode != http.StatusOK || b["secret_set"] != true || b["secret_key"] != nil {
		t.Fatalf("saqlash: %d %v", resp.StatusCode, b)
	}
	// Maxfiy kalitsiz qayta saqlash - eskisi qoladi.
	delete(cfg, "secret_key")
	cfg["prefix"] = "savdo2"
	if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/backups/s3", cfg); resp.StatusCode != http.StatusOK || b["secret_set"] != true {
		t.Fatalf("qayta saqlash: %d %v", resp.StatusCode, b)
	}
	if _, b := doJSON(t, http.MethodGet, ts.URL+"/api/v1/backups/s3", nil); b["prefix"] != "savdo2" || b["secret_set"] != true {
		t.Fatalf("o'qish: %v", b)
	} else {
		for k, v := range b {
			if s, ok := v.(string); ok && strings.Contains(s, "SECRET") {
				t.Fatalf("maxfiy kalit javobda: %s", k)
			}
		}
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/backups/s3/test", nil); resp.StatusCode != http.StatusOK || b["ok"] != true {
		t.Fatalf("s3 test: %d %v", resp.StatusCode, b)
	}

	// Avtomatik (qo'lda chaqirilgan) nusxa: tekşiruv va S3.
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/backups", nil); resp.StatusCode != http.StatusOK || b["last_error"] != "" {
		t.Fatalf("nusxa: %d %v", resp.StatusCode, b)
	}
	_, st := doJSON(t, http.MethodGet, ts.URL+"/api/v1/backups", nil)
	if st["verify_enabled"] != true || !strings.Contains(st["verified"].(string), `"totals_checked":true`) || st["verify_error"] != nil && st["verify_error"] != "" {
		t.Fatalf("tekşiruv holati: %v", st)
	}
	if up, _ := st["uploaded"].(string); !strings.HasPrefix(up, "s3://zaxira/savdo2/") {
		t.Fatalf("yuklash holati: %v", st)
	}
	files := st["files"].([]any)
	name := files[0].(map[string]any)["name"].(string)
	mu.Lock()
	if _, ok := objects["/zaxira/savdo2/"+name]; !ok {
		t.Errorf("S3 da obyekt yo'q: %v", objects)
	}
	if got := objects["/zaxira/savdo2/"+autobackup.AuthFile(name)]; got != `{"users":{}}` {
		t.Errorf("S3 da foydalanuvçilar fayli yöq: %q", got) // usiz S3 dan tiklangan baza parolsiz oçilardi (O144)
	}
	for _, a := range auths {
		if strings.Contains(a, "SECRET") {
			t.Fatal("maxfiy kalit sarlavhada")
		}
	}
	mu.Unlock()

	// Qo'lda tekşirish va yuklash.
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/backups/verify", map[string]any{"file": name}); resp.StatusCode != http.StatusOK || b["ok"] != true {
		t.Fatalf("verify: %d %v", resp.StatusCode, b)
	} else if rep := b["report"].(map[string]any); rep["tables"].(float64) == 0 || rep["totals_checked"] != true {
		t.Fatalf("hisobot: %v", rep)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/backups/upload", map[string]any{"file": name}); resp.StatusCode != http.StatusOK || !strings.HasSuffix(b["uploaded"].(string), name) {
		t.Fatalf("upload: %d %v", resp.StatusCode, b)
	}
	// Foydalanuvçilar fayli yuklanmasa baza ham S3 ga bormaydi: u yerda parolsiz oçiladigan nusxa qolmasin (O144).
	mu.Lock()
	clear(objects)
	mu.Unlock()
	denyUsers.Store(true)
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/backups/upload", map[string]any{"file": name}); resp.StatusCode == http.StatusOK {
		t.Error("foydalanuvçilar fayli yuklanmadi, javob esa muvaffaqiyat")
	}
	denyUsers.Store(false)
	mu.Lock()
	if len(objects) != 0 {
		t.Errorf("S3 da parolsiz nusxa qoldi: %d obyekt", len(objects))
	}
	mu.Unlock()
	// Papkadan tashqari nom - rad.
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/backups/verify", map[string]any{"file": "../savdo.db"}); resp.StatusCode == http.StatusOK {
		t.Fatal("papkadan tashqari fayl tekshirildi")
	}

	// Buzilgan nusxa: tekşiruvdan o'tmaydi.
	bad := filepath.Join(dir, "backups", "savdo-19990101-000000.db")
	data, _ := os.ReadFile(filepath.Join(dir, "backups", name))
	for i := 4096; i < len(data) && i < 4096*3; i++ {
		data[i] ^= 0x5a
	}
	if err := os.WriteFile(bad, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/backups/verify", map[string]any{"file": filepath.Base(bad)}); resp.StatusCode != http.StatusOK || b["ok"] != false || b["summary"] == "" {
		t.Fatalf("buzilgan nusxa: %d %v", resp.StatusCode, b)
	}
	// Begona fayl.
	alien := filepath.Join(dir, "backups", "savdo-19990102-000000.db")
	_ = os.WriteFile(alien, []byte("not a database"), 0o644)
	if _, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/backups/verify", map[string]any{"file": filepath.Base(alien)}); b["ok"] != false {
		t.Fatalf("begona fayl: %v", b)
	}

	// Sozlamani o'chirish.
	if _, b := doJSON(t, http.MethodDelete, ts.URL+"/api/v1/backups/s3", nil); b["configured"] != false {
		t.Fatalf("o'chirish: %v", b)
	}
}
