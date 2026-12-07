package launcher

import (
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/selfupdate"
)

// Platformani yangilash (B74): Host yo'q - available:false; kanal manzili saqlanadi; ishlab turgan bazalar
// bo'lsa o'rnatish rad etiladi va dastur fayli o'zgarmaydi.
func TestPlatformUpdate(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(filepath.Join(dir, "launcher.json"))
	srv := NewServer(store, NewManager())
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()
	if resp, b := doJSON(t, http.MethodGet, ts.URL+"/api/platform-update", nil); resp.StatusCode != http.StatusOK || b["available"] != false {
		t.Fatalf("host yo'q: %d %v", resp.StatusCode, b)
	}

	exe := filepath.Join(dir, "irmoq.exe")
	_ = os.WriteFile(exe, []byte("OLD"), 0o755)
	pub, priv, _ := ed25519.GenerateKey(nil)
	newFile := filepath.Join(dir, "new.bin")
	_ = os.WriteFile(newFile, []byte("NEW"), 0o755)
	m, _ := selfupdate.ManifestFor(newFile, selfupdate.PlatformProduct, "9.0.0", "9.0.0")
	selfupdate.Sign(priv, &m)
	m.URL = "new.bin"
	channel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/new.bin" {
			data, _ := os.ReadFile(newFile)
			_, _ = w.Write(data)
			return
		}
		_ = json.NewEncoder(w).Encode(m)
	}))
	defer channel.Close()

	srv.UpdateSettings = UpdateSettingsPath(store.Path)
	srv.Platform = &selfupdate.Host{
		Cur:  selfupdate.Current{Exe: exe, Product: selfupdate.PlatformProduct, Version: "0.25.0", Platform: "0.25.0", Keys: []ed25519.PublicKey{pub}},
		Busy: func() string { return "1 ta baza ishlab turibdi" },
		Exit: func() {},
	}
	if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/platform-update/settings", map[string]any{"url": "ftp://x"}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("ftp: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/platform-update/settings", map[string]any{"url": channel.URL + "/latest.json"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("sozlama: %d %v", resp.StatusCode, b)
	}
	if LoadUpdateURL(srv.UpdateSettings) != channel.URL+"/latest.json" {
		t.Fatal("kanal manzili saqlanmadi")
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/platform-update/check", nil); resp.StatusCode != http.StatusOK || b["newer"] != true {
		t.Fatalf("check: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/platform-update/install", nil); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("band holatda o'rnatildi: %d %v", resp.StatusCode, b)
	}
	if data, _ := os.ReadFile(exe); string(data) != "OLD" {
		t.Fatalf("dastur fayli o'zgardi: %q", data)
	}
}
