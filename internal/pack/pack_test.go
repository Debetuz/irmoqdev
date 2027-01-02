package pack

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

func TestPackOpenUnpack(t *testing.T) {
	dir := testutil.TempDir(t)
	base := filepath.Join(dir, "irmoq.exe")
	exeBody := bytes.Repeat([]byte("MZ-sinov-dastur"), 1000)
	if err := os.WriteFile(base, exeBody, 0o755); err != nil {
		t.Fatal(err)
	}
	schema := filepath.Join("..", "..", "cmd", "irmoqdemo", "schema")
	// Qadoqqa kirmasligi kerak bo'lgan fayllar (vaqtinchalik nusxa papkada).
	tmpSchema := filepath.Join(dir, "schema")
	if err := os.CopyFS(tmpSchema, os.DirFS(schema)); err != nil {
		t.Fatal(err)
	}
	for _, junk := range []string{"demo.db", ".git/HEAD", "auth.json", "app.db.auth.json", "app.db.oidc.json", "x.log"} {
		p := filepath.Join(tmpSchema, filepath.FromSlash(junk))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte("x"), 0o644)
	}

	out := filepath.Join(dir, "Demo.exe")
	res, err := Pack(base, []string{tmpSchema}, out, Options{})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(out)
	if !bytes.HasPrefix(data, exeBody) {
		t.Fatal("dastur qismi o'zgargan")
	}
	fsys, info, ok, closer, err := Open(out)
	if err != nil || !ok || info.Locked {
		t.Fatalf("Open: %v %v %+v", err, ok, info)
	}
	if _, err := fs.Stat(fsys, "catalogs/units.yaml"); err != nil {
		closer.Close()
		t.Fatalf("catalogs/units.yaml qadoqda yo'q: %v", err)
	}
	for _, junk := range []string{"demo.db", ".git/HEAD", "auth.json", "app.db.auth.json", "app.db.oidc.json", "x.log"} {
		if _, err := fs.Stat(fsys, junk); err == nil {
			t.Errorf("%s qadoqqa kirmasligi kerak edi", junk)
		}
	}
	// B74: Open faylni ochiq ushlab turmaydi - ishlab turgan dastur o'z faylini qayta nomlay oladi (o'zini yangilash).
	if err := os.Rename(out, out+".old"); err != nil {
		t.Fatalf("Open'dan keyin fayl band: %v", err)
	}
	if _, err := fs.ReadFile(fsys, "catalogs/units.yaml"); err != nil {
		t.Fatalf("qayta nomlangandan keyin o'qib bo'lmadi: %v", err)
	}
	if err := os.Rename(out+".old", out); err != nil {
		t.Fatal(err)
	}
	closer.Close()
	if res.Files == 0 || res.Schema == "" {
		t.Fatalf("natija: %+v", res)
	}

	// Qadoqsiz fayl - ok=false.
	if _, _, ok, _, err := Open(base); ok || err != nil {
		t.Fatalf("qadoqsiz: %v %v", ok, err)
	}
	// Qadoqlangan dasturdan qayta qadoqlash - eski qadoq olib tashlanadi (ikki marta qo'shilmaydi).
	out2 := filepath.Join(dir, "Demo2.exe")
	if _, err := Pack(out, []string{tmpSchema}, out2, Options{Locked: true}); err != nil {
		t.Fatal(err)
	}
	d2, _ := os.ReadFile(out2)
	if len(d2) != len(data) {
		t.Fatalf("qayta qadoq hajmi %d, kutilgan %d", len(d2), len(data))
	}

	// Ochish (unpack): ochiq - fayllar chiqadi, takroran - ustidan yozilmaydi; yopiq - ErrLocked.
	udir := filepath.Join(dir, "out")
	n, err := Unpack(out, udir)
	if err != nil || n != res.Files {
		t.Fatalf("Unpack: %d %v", n, err)
	}
	if _, err := Unpack(out, udir); err == nil || !strings.Contains(err.Error(), "allaqachon mavjud") {
		t.Fatalf("ustidan yozish: %v", err)
	}
	if _, err := Unpack(out2, filepath.Join(dir, "out2")); !errors.Is(err, ErrLocked) {
		t.Fatalf("yopiq: %v", err)
	}

	// Xatolar: noto'g'ri sxema - fayl yozilmaydi; natija = manba.
	bad := filepath.Join(dir, "bad")
	_ = os.MkdirAll(filepath.Join(bad, "catalogs"), 0o755)
	_ = os.WriteFile(filepath.Join(bad, "catalogs", "x.yaml"), []byte("kind: catalog\nname: 1bad\n"), 0o644)
	if _, err := Pack(base, []string{bad}, filepath.Join(dir, "Bad.exe"), Options{}); err == nil {
		t.Fatal("noto'g'ri sxema xato berishi kerak")
	}
	if _, err := os.Stat(filepath.Join(dir, "Bad.exe")); err == nil {
		t.Fatal("xatoda fayl yozilmasligi kerak")
	}
	if _, err := Pack(base, []string{tmpSchema}, base, Options{}); err == nil {
		t.Fatal("natija = manba rad etilishi kerak")
	}
}

// B78: konfiguratsiya testlari qadoqqa kirmaydi.
func TestSkipFile_Tests(t *testing.T) {
	for p, want := range map[string]bool{"tests": true, "tests/fifo.tengo": true, "catalogs/tests.yaml": false, "modules/fifo.tengo": false} {
		if got := SkipFile(p); got != want {
			t.Errorf("SkipFile(%q) = %v", p, got)
		}
	}
}

// O133: 0.11.2 dan beri foydalanuvçilar fayli `<baza>.auth.json` - dasturga parol xeşlari va 2FA kalitlari bilan kirib qolardi.
func TestSkipFile_Secrets(t *testing.T) {
	for p, want := range map[string]bool{
		"auth.json": true, "app.db.auth.json": true, "data/App.DB.Auth.JSON": true, "app.db.oidc.json": true, "launcher_auth.json": true,
		"Savdo-service.key": true, "Savdo-service.key.new": true, "Savdo-service.dsn": true, "config/key.yaml": false,
		"app.db.auth.json.tmp": true, "app.db.auth.json.before-restore-20270101-101010": true, "app.db.before-restore-20270101-101010": true,
		"catalogs/auth.yaml": false, "assets/author.json": false, "data.json": false,
	} {
		if got := SkipFile(p); got != want {
			t.Errorf("SkipFile(%q) = %v", p, got)
		}
	}
}

// Oddiy nomli havola (symlink) ortida parol fayli yoki papkadan taşqaridagi fayl turişi mumkin: nom tekşiruvi uni körmasdi (O238).
func TestPack_Links(t *testing.T) {
	dir := testutil.TempDir(t)
	base := filepath.Join(dir, "irmoq.exe")
	if err := os.WriteFile(base, []byte("MZ"), 0o755); err != nil {
		t.Fatal(err)
	}
	schema := filepath.Join(dir, "schema")
	if err := os.CopyFS(schema, os.DirFS(filepath.Join("..", "..", "cmd", "irmoqdemo", "schema"))); err != nil {
		t.Fatal(err)
	}
	const marker = "maxfiy-belgi"
	for _, p := range []string{filepath.Join(schema, "app.db.auth.json"), filepath.Join(dir, "begona.txt")} {
		if err := os.WriteFile(p, []byte(marker), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(schema, "releases.md")
	out := filepath.Join(dir, "Demo.exe")
	for what, c := range map[string]struct {
		target string
		ok     bool
	}{
		"parol fayli":      {filepath.Join(schema, "app.db.auth.json"), false},
		"taşqaridagi fayl": {filepath.Join(dir, "begona.txt"), false},
		"papka":            {filepath.Join(schema, "catalogs"), false},
		"öz fayli":         {filepath.Join(schema, "catalogs", "units.yaml"), true},
	} {
		_ = os.Remove(link)
		_ = os.Remove(out)
		if err := os.Symlink(c.target, link); err != nil {
			t.Skipf("havola yasab bölmadi: %v", err)
		}
		_, err := Pack(base, []string{schema}, out, Options{})
		if c.ok != (err == nil) || err != nil && !strings.Contains(err.Error(), "releases.md") {
			t.Errorf("%s: %v", what, err)
		}
		if _, statErr := os.Stat(out); !c.ok && statErr == nil {
			t.Errorf("%s: fayl baribir yozildi", what)
		}
	}
}

// Asosiy qatlamdagi papka havola, ustki qatlamda esa şu nomli oddiy papka bor: birlaşmada papka oddiy körinadi, içidagi begona fayllar
// ham (O238).
func TestPack_LinkedFolderUnderOverlay(t *testing.T) {
	dir := testutil.TempDir(t)
	exe, schema, top, out := filepath.Join(dir, "irmoq.exe"), filepath.Join(dir, "schema"), filepath.Join(dir, "top"), filepath.Join(dir, "Demo.exe")
	if err := os.CopyFS(schema, os.DirFS(filepath.Join("..", "..", "cmd", "irmoqdemo", "schema"))); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(dir, "begona"), filepath.Join(top, "assets")} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for p, data := range map[string]string{exe: "MZ", filepath.Join(dir, "begona", "sir.txt"): "maxfiy", filepath.Join(top, "assets", "logo.txt"): "logo"} {
		if err := os.WriteFile(p, []byte(data), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Pack(exe, []string{schema, top}, out, Options{}); err != nil { // havolasiz ikki qatlam
		t.Fatal(err)
	}
	_ = os.Remove(out)
	linkDir(t, filepath.Join(dir, "begona"), filepath.Join(schema, "assets"))
	if _, err := Pack(exe, []string{schema, top}, out, Options{}); err == nil || !strings.Contains(err.Error(), "assets/sir.txt") {
		t.Errorf("havola papkadagi begona fayl: %v", err)
	}

	// Qatlamning özi havola orqali körsatilgan bölsa (umumiy `packages` papkasi) fayllari oddiy.
	shared := filepath.Join(dir, "shared")
	linkDir(t, top, shared)
	_ = os.Remove(filepath.Join(schema, "assets"))
	if _, err := Pack(exe, []string{schema, shared}, out, Options{}); err != nil {
		t.Errorf("havola orqali körsatilgan qatlam: %v", err)
	}
}

// linkDir - papkaga havola; Windows'da symlink huquqi bölmasa - junction (u huquq talab qilmaydi).
func linkDir(t *testing.T, target, link string) {
	t.Helper()
	err := os.Symlink(target, link)
	if err != nil && runtime.GOOS == "windows" {
		err = exec.Command("cmd", "/c", "mklink", "/J", link, target).Run()
	}
	if err != nil {
		t.Skipf("havola yasab bölmadi: %v", err)
	}
}
