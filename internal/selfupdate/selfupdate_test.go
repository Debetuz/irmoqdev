package selfupdate

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Nazoratchi testi uchun yordamchi jarayon: shu test binari `SELFUPDATE_HELPER` bilan ishga tushsa - kichik
// HTTP server (ok) yoki darhol chiqish (fail).
func TestMain(m *testing.M) {
	switch os.Getenv("SELFUPDATE_HELPER") {
	case "ok":
		ln, err := net.Listen("tcp", os.Getenv("SELFUPDATE_ADDR"))
		if err != nil {
			os.Exit(3)
		}
		go func() { time.Sleep(8 * time.Second); os.Exit(0) }()
		_ = http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/quit" {
				os.Exit(0)
			}
			w.Write([]byte("ok"))
		}))
		os.Exit(0)
	case "fail":
		os.Exit(7)
	}
	os.Exit(m.Run())
}

func testKey(t *testing.T) (ed25519.PrivateKey, ed25519.PublicKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return priv, pub
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestSignVerify(t *testing.T) {
	priv, pub := testKey(t)
	_, other := testKey(t)
	m := Manifest{Product: "savdo", Version: "1.2.0", Platform: "0.25.0", File: "Savdo.exe", Size: 3, SHA256: "ab"}
	Sign(priv, &m)
	if err := m.VerifySignature([]ed25519.PublicKey{other, pub}); err != nil {
		t.Fatal(err)
	}
	m.URL = "https://x/y.exe" // URL imzoga kirmaydi
	if err := m.VerifySignature([]ed25519.PublicKey{pub}); err != nil {
		t.Fatal(err)
	}
	bad := m
	bad.Version = "9.0.0"
	if err := bad.VerifySignature([]ed25519.PublicKey{pub}); err == nil {
		t.Fatal("o'zgartirilgan manifest qabul qilindi")
	}
	if err := m.VerifySignature([]ed25519.PublicKey{other}); err == nil {
		t.Fatal("begona kalit qabul qilindi")
	}
	unsigned := m
	unsigned.Signature = ""
	if err := unsigned.VerifySignature([]ed25519.PublicKey{pub}); err == nil || !strings.Contains(err.Error(), "imzolanmagan") {
		t.Fatalf("imzosiz: %v", err)
	}
	for _, k := range PlatformKeys {
		if _, err := ParsePublicKey(k); err != nil {
			t.Fatalf("PlatformKeys: %v", err)
		}
	}
}

func TestCompareAndCheck(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{{"1.1.0", "1.1", 0}, {"1.10.0", "1.9.9", 1}, {"0.24.0", "0.25.0", -1}, {"v1.0.1", "1.0.0", 1}, {"1.0.0.1", "1.0.0", 1}} {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("Compare(%s,%s)=%d", c.a, c.b, got)
		}
	}
	priv, pub := testKey(t)
	cur := Current{Product: "savdo", Version: "1.1.0", Platform: "0.24.0", Keys: []ed25519.PublicKey{pub}}
	sign := func(m Manifest) Manifest { Sign(priv, &m); return m }
	if err := cur.Check(sign(Manifest{Product: "savdo", Version: "1.2.0", Platform: "0.24.0"})); err != nil {
		t.Fatal(err)
	}
	if err := cur.Check(sign(Manifest{Product: "Savdo", Version: "1.1.0", Platform: "0.25.0"})); err != nil {
		t.Fatalf("bir xil versiya, yangi platforma: %v", err)
	}
	for m, want := range map[*Manifest]string{
		{Product: "hosting", Version: "2.0.0"}:                   "boshqa dastur",
		{Product: "savdo", Version: "1.1.0", Platform: "0.24.0"}: "yangi emas",
		{Product: "savdo", Version: "1.0.9", Platform: "0.30.0"}: "yangi emas",
	} {
		if err := cur.Check(sign(*m)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: %v", *m, err)
		}
	}
}

func TestStageSwapRollback(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "app.exe")
	writeFile(t, exe, "OLD")
	newf := filepath.Join(dir, "download.tmp")
	writeFile(t, newf, "NEW-BINARY")
	priv, pub := testKey(t)
	cur := Current{Exe: exe, Product: "app", Version: "1.0.0", Keys: []ed25519.PublicKey{pub}}
	m, err := ManifestFor(newf, "app", "1.1.0", "0.25.0")
	if err != nil {
		t.Fatal(err)
	}
	Sign(priv, &m)
	// Fayl buzilgan - rad, joriy fayl tegilmagan.
	writeFile(t, newf, "NEW-BINARX")
	if err := InstallOffline(cur, m, newf); err == nil || !strings.Contains(err.Error(), "mos emas") {
		t.Fatalf("buzilgan fayl: %v", err)
	}
	writeFile(t, newf, "NEW-BINARY")
	if err := InstallOffline(cur, m, newf); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "NEW-BINARY" {
		t.Fatalf("exe = %q", b)
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "OLD" {
		t.Fatalf(".old = %q", b)
	}
	if err := Rollback(exe); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "OLD" {
		t.Fatalf("rollback: %q", b)
	}
	if b, _ := os.ReadFile(exe + ".failed"); string(b) != "NEW-BINARY" {
		t.Fatalf(".failed = %q", b)
	}
	if log, _ := os.ReadFile(exe + ".update.log"); !strings.Contains(string(log), "1.0.0 -> 1.1.0") {
		t.Fatalf("jurnal: %s", log)
	}
}

func TestHostFetchDownloadInstall(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "app.exe")
	writeFile(t, exe, "OLD")
	payload := "NEW-FROM-CHANNEL"
	priv, pub := testKey(t)
	src := filepath.Join(dir, "src.bin")
	writeFile(t, src, payload)
	m, _ := ManifestFor(src, "app", "2.0.0", "0.25.0")
	Sign(priv, &m)
	m.URL = "files/app-2.0.0.exe" // nisbiy - kanal manziliga nisbatan
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ch/latest.json":
			_ = json.NewEncoder(w).Encode(m)
		case "/ch/files/app-2.0.0.exe":
			_, _ = io.WriteString(w, payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	exited := make(chan struct{}, 1)
	h := &Host{Cur: Current{Exe: exe, Product: "app", Version: "1.0.0", Keys: []ed25519.PublicKey{pub}}, URL: ts.URL + "/ch/latest.json",
		Exit: func() { exited <- struct{}{} }}
	got, newer, err := h.Fetch(context.Background())
	if err != nil || !newer || got.Version != "2.0.0" {
		t.Fatalf("fetch: %v %v %+v", err, newer, got)
	}
	file, err := h.Download(context.Background(), got)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); string(b) != payload {
		t.Fatalf("download: %q", b)
	}
	// Band holat - rad, hech narsa o'zgarmaydi.
	h.Busy = func() string { return "2 ta baza ishlab turibdi" }
	if err := h.Install(got, file); err == nil || !strings.Contains(err.Error(), "baza") {
		t.Fatalf("busy: %v", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "OLD" {
		t.Fatal("band holatda fayl o'zgardi")
	}
	// Band qiliş (Reserve) fayl almaşişidan oldin; yangilaş yiqilsa boşatiladi va keyingisi yana urinadi.
	h.Busy = nil
	held, released := 0, 0
	h.Reserve = func() (func(), string) { held++; return func() { released++ }, "" }
	broken := got
	broken.SHA256 = strings.Repeat("0", 64)
	for i := 1; i <= 2; i++ {
		if err := h.Install(broken, file); err == nil || held != i || released != i {
			t.Fatalf("yiqilgan yangilaş: %v, band qilindi %d, boşatildi %d", err, held, released)
		}
	}
	h.Reserve = func() (func(), string) { return nil, "iş boşlandi" }
	if err := h.Install(got, file); err == nil || !strings.Contains(err.Error(), "iş boşlandi") {
		t.Fatalf("oxirgi lahzada boşlangan iş: %v", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "OLD" {
		t.Fatal("rad etilganda fayl özgardi")
	}
	// Kanalda eski versiya - newer=false.
	h.Cur.Version = "3.0.0"
	if _, newer, err := h.Fetch(context.Background()); err != nil || newer {
		t.Fatalf("eski kanal: %v %v", err, newer)
	}
	// Boshqa mahsulot kanali - xato.
	h.Cur.Product = "boshqa"
	if _, _, err := h.Fetch(context.Background()); err == nil {
		t.Fatal("boshqa mahsulot qabul qilindi")
	}
}

// Nazoratchi: yangi versiya javob bersa - u qoladi; javob bermasa - eski fayl qaytariladi va ishga tushiriladi.
func TestWatchdog(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin, _ := os.ReadFile(self)
	freeAddr := func() string {
		ln, _ := net.Listen("tcp", "127.0.0.1:0")
		defer ln.Close()
		return ln.Addr().String()
	}
	for _, mode := range []string{"ok", "fail"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			exe := filepath.Join(dir, "app.exe")
			if err := os.WriteFile(exe, bin, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(exe+".old", append(append([]byte{}, bin...), 0), 0o755); err != nil { // .old - boshqa bayt
				t.Fatal(err)
			}
			addr := freeAddr()
			t.Setenv("SELFUPDATE_HELPER", mode)
			t.Setenv("SELFUPDATE_ADDR", addr)
			p := WatchPlan{Exe: exe, Args: []string{"-test.run=^$"}, Health: "http://" + addr + "/", From: "1.0.0", To: "1.1.0", Timeout: 6}
			err := runWatch(p)
			log, _ := os.ReadFile(exe + ".update.log")
			if mode == "ok" {
				if err != nil || !strings.Contains(string(log), "yangi versiya ishga tushdi") {
					t.Fatalf("ok: %v\n%s", err, log)
				}
				if _, err := os.Stat(exe + ".old"); err != nil {
					t.Fatal(".old saqlanishi kerak edi")
				}
				_, _ = http.Get("http://" + addr + "/quit") // yordamchi jarayon faylni bo'shatsin
				// Rename emas: Windows işlab turgan .exe nomini özgartirişga ruxsat beradi, öçirişga yöq
				for i := 0; i < 50; i++ {
					if os.Remove(exe) == nil {
						break
					}
					time.Sleep(100 * time.Millisecond)
				}
				return
			}
			if err != nil || !strings.Contains(string(log), "eski versiya (1.0.0) qaytarildi") {
				t.Fatalf("fail: %v\n%s", err, log)
			}
			if b, _ := os.ReadFile(exe); len(b) != len(bin)+1 {
				t.Fatal("eski fayl joyiga qaytmadi")
			}
			if _, err := os.Stat(exe + ".failed"); err != nil {
				t.Fatal("yangi fayl .failed nomida qolishi kerak edi")
			}
		})
	}
}
