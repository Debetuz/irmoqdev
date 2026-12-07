package api

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/selfupdate"
	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// Dasturni o'zidan yangilash API (B74 / B50e): Host yo'q - available:false; kanal tekshiruvi; noto'g'ri imzo va
// boshqa mahsulot fayli rad etiladi va dastur fayli o'zgarmaydi; band holat; faqat admin.
func TestUpdateAPI(t *testing.T) {
	// 1. Host berilmagan (`irmoq run`).
	ts0 := testServerSQLiteDemoWith(t, nil, nil)
	if resp, b := doJSON(t, http.MethodGet, ts0.URL+"/api/v1/update", nil); resp.StatusCode != http.StatusOK || b["available"] != false {
		t.Fatalf("host yo'q: %d %v", resp.StatusCode, b)
	}
	if resp, _ := doJSON(t, http.MethodPost, ts0.URL+"/api/v1/update/check", nil); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("host yo'q check: %d", resp.StatusCode)
	}

	// 2. Host bilan.
	dir := testutil.TempDir(t)
	exe := filepath.Join(dir, "Savdo.exe")
	if err := os.WriteFile(exe, []byte("OLD"), 0o755); err != nil {
		t.Fatal(err)
	}
	pub, priv, _ := ed25519.GenerateKey(nil)
	_, otherPriv, _ := ed25519.GenerateKey(nil)
	newFile := filepath.Join(dir, "new.bin")
	if err := os.WriteFile(newFile, []byte("NEW-VERSION"), 0o755); err != nil {
		t.Fatal(err)
	}
	m, err := selfupdate.ManifestFor(newFile, "savdo", "2.0.0", "0.25.0")
	if err != nil {
		t.Fatal(err)
	}
	selfupdate.Sign(priv, &m)
	channel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(m)
	}))
	t.Cleanup(channel.Close)

	busy := ""
	host := &selfupdate.Host{
		Cur:  selfupdate.Current{Exe: exe, Product: "savdo", Version: "1.0.0", Platform: "0.24.0", Keys: []ed25519.PublicKey{pub}},
		URL:  channel.URL + "/latest.json",
		Exit: func() {},
		Busy: func() string { return busy },
	}
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteDemoWith(t, nil, func(s *Server) { s.Update = host; s.AuthPath = authPath })

	if resp, b := doJSON(t, http.MethodGet, ts.URL+"/api/v1/update", nil); resp.StatusCode != http.StatusOK || b["available"] != true {
		t.Fatalf("holat: %d %v", resp.StatusCode, b)
	} else if info := b["info"].(map[string]any); info["product"] != "savdo" || info["version"] != "1.0.0" || len(info["keys"].([]any)) != 1 {
		t.Fatalf("info: %v", info)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/update/check", nil); resp.StatusCode != http.StatusOK || b["newer"] != true {
		t.Fatalf("check: %d %v", resp.StatusCode, b)
	}

	upload := func(file string, man selfupdate.Manifest) (int, map[string]any) {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		mj, _ := json.Marshal(man)
		fw, _ := mw.CreateFormFile("manifest", "Savdo.exe.update.json")
		_, _ = fw.Write(mj)
		fw, _ = mw.CreateFormFile("file", "Savdo.exe")
		data, _ := os.ReadFile(file)
		_, _ = fw.Write(data)
		_ = mw.Close()
		resp, err := http.Post(ts.URL+"/api/v1/update/upload", mw.FormDataContentType(), &buf)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var b map[string]any
		_ = json.Unmarshal(raw, &b)
		return resp.StatusCode, b
	}
	unchanged := func(what string) {
		t.Helper()
		if b, _ := os.ReadFile(exe); string(b) != "OLD" {
			t.Fatalf("%s: dastur fayli o'zgardi: %q", what, b)
		}
	}

	// Boshqa kalit bilan imzolangan - rad.
	bad := m
	selfupdate.Sign(otherPriv, &bad)
	if code, b := upload(newFile, bad); code != http.StatusBadRequest {
		t.Fatalf("begona imzo: %d %v", code, b)
	}
	unchanged("begona imzo")

	// Boshqa mahsulot - rad.
	other, _ := selfupdate.ManifestFor(newFile, "korxona", "2.0.0", "0.25.0")
	selfupdate.Sign(priv, &other)
	if code, b := upload(newFile, other); code != http.StatusBadRequest {
		t.Fatalf("boshqa mahsulot: %d %v", code, b)
	}
	unchanged("boshqa mahsulot")

	// Fayl manifestga mos emas (hash) - rad.
	tampered := filepath.Join(dir, "tampered.bin")
	_ = os.WriteFile(tampered, []byte("NEW-VERSIOM"), 0o755)
	if code, b := upload(tampered, m); code != http.StatusBadRequest {
		t.Fatalf("o'zgartirilgan fayl: %d %v", code, b)
	}
	unchanged("o'zgartirilgan fayl")

	// Band holat - yuklashdan oldin rad.
	busy = "2 ta foydalanuvchi ishlayapti"
	if code, b := upload(newFile, m); code != http.StatusBadRequest {
		t.Fatalf("band: %d %v", code, b)
	}
	unchanged("band")
	busy = ""

	// Faqat admin.
	const pw = "correct-horse-1"
	if code, _ := rbacCall(t, "POST", ts.URL+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw}); code != http.StatusCreated {
		t.Fatalf("admin: %d", code)
	}
	admin := rbacLogin(t, ts.URL, "boss", pw)
	if code, _ := rbacCall(t, "POST", ts.URL+"/api/v1/users", admin, map[string]any{"name": "keeper", "password": pw, "roles": []string{"Storekeeper"}}); code != http.StatusCreated {
		t.Fatal("keeper")
	}
	keeper := rbacLogin(t, ts.URL, "keeper", pw)
	for _, c := range []struct{ method, path string }{{"GET", "/api/v1/update"}, {"POST", "/api/v1/update/check"}, {"POST", "/api/v1/update/install"}} {
		if code, _ := rbacCall(t, c.method, ts.URL+c.path, keeper, nil); code != http.StatusForbidden {
			t.Errorf("%s %s omborchiga: %d", c.method, c.path, code)
		}
	}
	if code, b := rbacCall(t, "GET", ts.URL+"/api/v1/update", admin, nil); code != http.StatusOK || b["available"] != true {
		t.Errorf("admin: %d %v", code, b)
	}
}
