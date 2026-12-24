package main

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

func coreRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir, ok := searchUp(wd)
	if !ok {
		t.Fatalf("yadro repozitoriysi %s dan yuqorida topilmadi", wd)
	}
	return dir
}

func TestGoModField(t *testing.T) {
	gomod := []byte("module github.com/Debetuz/irmoqdev\r\n\r\ngo 1.24.7\r\n\r\nrequire gopkg.in/yaml.v3 v3.0.1\r\n")
	if got := goModField(gomod, "module"); got != coreModule {
		t.Errorf("module = %q", got)
	}
	if got := goModField(gomod, "go"); got != "1.24.7" {
		t.Errorf("go = %q", got)
	}
	if got := goModField(gomod, "toolchain"); got != "" {
		t.Errorf("yo'q direktiva bo'sh bo'lishi kerak: %q", got)
	}
}

func TestSearchUp_FindsCoreFromSubdir(t *testing.T) {
	root := coreRoot(t)
	if !isCoreDir(root) {
		t.Fatalf("%s yadro deb tanilmadi", root)
	}
	if _, ok := searchUp(t.TempDir()); ok {
		t.Error("vaqtinchalik papkadan yuqorida yadro topilmasligi kerak edi")
	}
}

func TestDefaultOut(t *testing.T) {
	if got := defaultOut(filepath.Join("x", "MyAccounting"), "windows"); got != "MyAccounting.exe" {
		t.Errorf("windows: %q", got)
	}
	if got := defaultOut(filepath.Join("x", "MyAccounting"), "linux"); got != "MyAccounting-app" {
		t.Errorf("linux: %q", got)
	}
}

func TestPrepareModule(t *testing.T) {
	core := coreRoot(t)
	schema := t.TempDir()
	mustWrite(t, filepath.Join(schema, "catalogs", "items.yaml"), "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n")
	mustWrite(t, filepath.Join(schema, "scripts", "a.tengo"), "// skript\n")
	mustWrite(t, filepath.Join(schema, ".git", "config"), "[core]\n")
	mustWrite(t, filepath.Join(schema, ".hidden.yaml"), "x: 1\n")

	work := t.TempDir()
	if err := prepareModule(work, []string{schema}, core); err != nil {
		t.Fatalf("prepareModule: %v", err)
	}
	gomod, err := os.ReadFile(filepath.Join(work, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	wantReplace := fmt.Sprintf("replace %s => %q", coreModule, filepath.ToSlash(core))
	if !strings.Contains(string(gomod), wantReplace) || !strings.Contains(string(gomod), "require "+coreModule+" v0.0.0") {
		t.Errorf("go.mod noto'g'ri:\n%s", gomod)
	}
	for _, p := range []string{"go.sum", "main.go", filepath.Join("schema", "catalogs", "items.yaml"), filepath.Join("schema", "scripts", "a.tengo")} {
		if _, err := os.Stat(filepath.Join(work, p)); err != nil {
			t.Errorf("%s yaratilmagan: %v", p, err)
		}
	}
	for _, p := range []string{filepath.Join("schema", ".git"), filepath.Join("schema", ".hidden.yaml")} {
		if _, err := os.Stat(filepath.Join(work, p)); err == nil {
			t.Errorf("%s nusxalanmasligi kerak edi", p)
		}
	}
}

func TestRun_CheckOnly(t *testing.T) {
	core := coreRoot(t)
	var buf bytes.Buffer
	if err := run(filepath.Join(core, "cmd", "irmoqdemo", "schema"), "", "", runtime.GOOS, runtime.GOARCH, true, false, &buf); err != nil {
		t.Fatalf("-check demo sxema uchun o'tishi kerak edi: %v", err)
	}
	if !strings.Contains(buf.String(), "Sxema to'g'ri") {
		t.Errorf("chiqish: %s", buf.String())
	}

	bad := t.TempDir()
	mustWrite(t, filepath.Join(bad, "catalogs", "x.yaml"), "kind: catalog\nattributes: []\n")
	if err := run(bad, "", "", runtime.GOOS, runtime.GOARCH, true, false, io.Discard); err == nil {
		t.Error("noto'g'ri sxema uchun -check xato berishi kerak edi")
	}
}

// Dastur içidagi sxema öziça yetarli: app.yaml `packages:` paketlari va naşr qatlami (-overlay) ham nusxalanadi,
// kalit fayllari va testlar esa yöq. Ilgari paketlar tuşib qolardi: "Tayyor" deyilgan exe işga tuşmasdi.
func TestPrepareModule_PackagesAndOverlay(t *testing.T) {
	core := coreRoot(t)
	savdo := filepath.Join(core, "configs", "savdo")
	layer := t.TempDir()
	mustWrite(t, filepath.Join(layer, "catalogs", "grades.yaml"), "kind: catalog\nname: Grades\nattributes:\n  - {name: title, type: string, length: 50}\n")
	mustWrite(t, filepath.Join(layer, "tests", "x.tengo"), "// test\n")
	mustWrite(t, filepath.Join(layer, "oidc.json"), "{}")

	if err := run(savdo, "", core, runtime.GOOS, runtime.GOARCH, true, false, io.Discard, layer); err != nil {
		t.Fatalf("-check qatlam bilan: %v", err)
	}
	work := t.TempDir()
	if err := prepareModule(work, []string{savdo, layer}, core); err != nil {
		t.Fatal(err)
	}
	reg, err := metadata.LoadFS(os.DirFS(filepath.Join(work, "schema")), ".") // dasturning özi ham şunday öqiydi
	if err != nil {
		t.Fatalf("dastur içidagi sxema oçilmadi: %v", err)
	}
	if reg.Documents["PosReceipt"] == nil || reg.Catalogs["Grades"] == nil {
		t.Error("paket hujjati (PosReceipt) yoki qatlam maʼlumotnomasi (Grades) dasturga tuşmagan")
	}
	for _, p := range []string{"tests", "oidc.json"} {
		if _, err := os.Stat(filepath.Join(work, "schema", p)); err == nil {
			t.Errorf("%s dasturga tuşmasligi kerak edi", p)
		}
	}
	if err := run(savdo, "", core, runtime.GOOS, runtime.GOARCH, true, false, io.Discard, filepath.Join(layer, "yoq")); err == nil {
		t.Error("mavjud bölmagan qatlam uçun xato kutilgan")
	}
}

// TestBuildAndRun_DemoSchema — uchidan-uchiga: demo sxemadan haqiqiy dastur
// yig'iladi, ishga tushiriladi va HTTP API javob berishi tekshiriladi.
// `go build` (modernc.org/sqlite birinchi marta kompilyatsiyada sekin) talab
// qiladi — `go test -short`da o'tkazib yuboriladi.
func TestBuildAndRun_DemoSchema(t *testing.T) {
	if testing.Short() {
		t.Skip("-short: haqiqiy go build o'tkazib yuborildi")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("PATH'da go yo'q")
	}
	core := coreRoot(t)
	dir := testutil.TempDir(t) // exe/db fayllari — Windows fayl qulfiga chidamli tozalash
	exe := filepath.Join(dir, "demo")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	var logBuf bytes.Buffer
	if err := run(filepath.Join(core, "cmd", "irmoqdemo", "schema"), exe, core, runtime.GOOS, runtime.GOARCH, false, false, &logBuf); err != nil {
		t.Fatalf("yig'ish: %v\n%s", err, logBuf.String())
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	cmd := exec.Command(exe, "-addr", addr, "-db", filepath.Join(dir, "demo.db"))
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatalf("dastur ishga tushmadi: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	var body []byte
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get("http://" + addr + "/api/v1/schema")
		if err == nil {
			body, _ = io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !strings.Contains(string(body), `"Units"`) {
		t.Fatalf("dastur API'si kutilgan javob bermadi: %q\nlog:\n%s", body, out.String())
	}
}

func TestEmbedNameOK(t *testing.T) {
	for _, name := range []string{"items.yaml", "birliklar_ўлчов.yaml", "Бухгалтерия", "oʻlchov.yaml", "a b (1).yaml", "_draft.yaml", "v1.2~beta.yaml"} {
		if !embedNameOK(name) {
			t.Errorf("%q ruxsat etilishi kerak edi", name)
		}
	}
	for _, name := range []string{"o'lchov.yaml", `a"b.yaml`, "a*b", "a?b", "a|b", "a:b", "a;b", "con.yaml", "NUL", "com1.txt", "note.", "№1.yaml", "PROGRA~1"} {
		if embedNameOK(name) {
			t.Errorf("%q rad etilishi kerak edi", name)
		}
	}
}

// TestRun_CheckRejectsNonEmbeddableName — `-check` go:embed'ga yaroqsiz nomni
// yig'ishdan OLDIN, fayl nomi bilan aytadi (avval "to'g'ri" deb, keyin
// go build'da tushunarsiz yiqilardi).
func TestRun_CheckRejectsNonEmbeddableName(t *testing.T) {
	schema := t.TempDir()
	mustWrite(t, filepath.Join(schema, "catalogs", "o'lchov.yaml"), "kind: catalog\nname: Units\nattributes:\n  - name: title\n    type: string\n")
	err := run(schema, "", "", runtime.GOOS, runtime.GOARCH, true, false, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "catalogs/o'lchov.yaml") {
		t.Fatalf("yaroqsiz nom fayl nomi bilan rad etilishi kerak edi: %v", err)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGuiToolchain_RejectsCrossCompile(t *testing.T) {
	other := "linux"
	if runtime.GOOS == "linux" {
		other = "windows"
	}
	if _, err := guiToolchain(other, runtime.GOARCH); err == nil {
		t.Fatal("kross-kompilyatsiyada -gui rad etilishi kerak edi")
	}
}

// TestBuild_Gui — native oynali dastur haqiqatan yig'iladi (gcc va Windows
// kerak, aks holda o'tkazib yuboriladi). Ishga tushirilmaydi: oyna ochadi.
func TestBuild_Gui(t *testing.T) {
	if testing.Short() {
		t.Skip("-short: haqiqiy go build o'tkazib yuborildi")
	}
	if _, err := guiToolchain(runtime.GOOS, runtime.GOARCH); err != nil {
		t.Skipf("GUI yig'ish mumkin emas: %v", err)
	}
	core := coreRoot(t)
	exe := filepath.Join(testutil.TempDir(t), "demo-gui.exe")
	var logBuf bytes.Buffer
	if err := run(filepath.Join(core, "cmd", "irmoqdemo", "schema"), exe, core, runtime.GOOS, runtime.GOARCH, false, true, &logBuf); err != nil {
		t.Fatalf("GUI yig'ish: %v\n%s", err, logBuf.String())
	}
	if fi, err := os.Stat(exe); err != nil || fi.Size() < 1<<20 {
		t.Fatalf("natija fayl yaroqsiz: %v", err)
	}
}
