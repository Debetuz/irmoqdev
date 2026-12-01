package launcher

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// irmoqapiTestBinary — bitta marta build qilinadigan haqiqiy `irmoqapi`
// binarisi (SQLite backend'i bilan sinash uchun — server kerak emas, HAR
// DOIM ishlaydi). TestMain darajasida emas, birinchi kerak bo'lgan testda
// (lazy, sync.Once) tayyorlanadi — Manager.Start haqiqiy jarayon
// ishga tushirishini SINAYDI, taxmin qilmaydi.
var irmoqapiOnce struct {
	path string
	err  error
	done bool
}

func irmoqapiTestBinary(t *testing.T) string {
	t.Helper()
	if !irmoqapiOnce.done {
		dir := os.TempDir()
		out := filepath.Join(dir, "irmoq-launcher-test-irmoqapi.exe")
		cmd := exec.Command("go", "build", "-o", out, "./cmd/irmoqapi")
		cmd.Dir = repoRoot(t)
		if b, err := cmd.CombinedOutput(); err != nil {
			irmoqapiOnce.err = err
			t.Logf("go build ./cmd/irmoqapi: %s", b)
		} else {
			irmoqapiOnce.path = out
		}
		irmoqapiOnce.done = true
	}
	if irmoqapiOnce.err != nil {
		t.Fatalf("irmoqapi build qilinmadi: %v", irmoqapiOnce.err)
	}
	return irmoqapiOnce.path
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("..")
	if err != nil {
		t.Fatalf("repo ildizi topilmadi: %v", err)
	}
	return dir
}

// demoSchemaDir — mavjud, ishlaydigan demo sxema (repo ildizidagi
// cmd/irmoqdemo/schema) — Manager.Start uchun HAQIQIY sxema kerak.
func demoSchemaDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(repoRoot(t), "cmd", "irmoqdemo", "schema")
}

func TestIsRunning_FalseForClosedPort(t *testing.T) {
	if IsRunning("127.0.0.1:1") {
		t.Error("hech kim tinglamayotgan portda false kutilgandi")
	}
}

func TestManager_StartStopLifecycle(t *testing.T) {
	mgr := &Manager{procs: map[string]*exec.Cmd{}, logs: map[string]*LogBuffer{}, IrmoqAPIPath: irmoqapiTestBinary(t)}
	b := Base{
		ID: "b1", Name: "Test", SchemaDir: demoSchemaDir(t),
		Backend: "sqlite", DB: filepath.Join(testutil.TempDir(t), "irmoq.db"), Addr: "127.0.0.1:18099",
	}

	if IsRunning(b.Addr) {
		t.Fatalf("test boshida %s band edi", b.Addr)
	}
	if err := mgr.Start(b); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = mgr.Stop(b.ID) })

	if !IsRunning(b.Addr) {
		t.Fatal("Start'dan keyin IsRunning true bo'lishi kerak edi")
	}
	if !mgr.TrackedByMe(b.ID) {
		t.Error("TrackedByMe true bo'lishi kerak edi")
	}

	// Ikkinchi marta ishga tushirish — allaqachon band manzil, rad etiladi.
	if err := mgr.Start(b); err == nil {
		t.Error("ikkinchi Start xato berishi kerak edi")
	}

	if err := mgr.Stop(b.ID); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if IsRunning(b.Addr) {
		t.Error("Stop'dan keyin IsRunning false bo'lishi kerak edi")
	}
	if mgr.TrackedByMe(b.ID) {
		t.Error("Stop'dan keyin TrackedByMe false bo'lishi kerak edi")
	}

	// Endi shu ID uchun Stop — kuzatilmagan, xato.
	if err := mgr.Stop(b.ID); err == nil {
		t.Error("kuzatilmagan ID uchun Stop xato berishi kerak edi")
	}
}

// TestManager_StartFailsOnMissingSchema — `Manager.Start` `Store.Add`
// orqali EMAS, to'g'ridan-to'g'ri chaqirilishi mumkin (masalan Store'da
// bo'lmagan Base bilan sinov) — shuning uchun mavjud bo'lmagan papka bilan
// ham `irmoqapi`ning o'zi (metadata.LoadDir) aniq xato berishini alohida
// tekshiramiz (Manager Store validatsiyasiga tayanmaydi).
func TestManager_StartFailsOnMissingSchema(t *testing.T) {
	mgr := &Manager{procs: map[string]*exec.Cmd{}, logs: map[string]*LogBuffer{}, IrmoqAPIPath: irmoqapiTestBinary(t)}
	b := Base{
		ID: "b2", Name: "Bad", SchemaDir: filepath.Join(testutil.TempDir(t), "mavjud-emas"),
		Backend: "sqlite", DB: filepath.Join(testutil.TempDir(t), "irmoq.db"), Addr: "127.0.0.1:18098",
	}
	if err := mgr.Start(b); err == nil {
		t.Fatal("mavjud bo'lmagan sxema papkasi uchun xato kutilgandi")
	}
	if IsRunning(b.Addr) {
		t.Error("muvaffaqiyatsiz Start'dan keyin port band bo'lmasligi kerak")
	}
	if mgr.TrackedByMe(b.ID) {
		t.Error("muvaffaqiyatsiz Start kuzatuvda qolmasligi kerak")
	}
}

// Tanlangan til irmoqapi'ga -lang sifatida uzatiladi va standart til bo'ladi.
func TestManager_StartPassesLang(t *testing.T) {
	mgr := &Manager{procs: map[string]*exec.Cmd{}, logs: map[string]*LogBuffer{}, IrmoqAPIPath: irmoqapiTestBinary(t)}
	b := Base{
		ID: "b3", Name: "Lang", SchemaDir: demoSchemaDir(t),
		Backend: "sqlite", DB: filepath.Join(testutil.TempDir(t), "irmoq.db"), Addr: "127.0.0.1:18096", Lang: "uz-Latn",
	}
	if err := mgr.Start(b); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = mgr.Stop(b.ID) })
	resp, err := http.Get("http://" + b.Addr + "/api/v1/i18n")
	if err != nil {
		t.Fatalf("GET /api/v1/i18n: %v", err)
	}
	defer resp.Body.Close()
	var body struct {
		Default string `json:"default"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body.Default != "uz-Latn" {
		t.Fatalf("standart til uz-Latn bo'lishi kerak: %+v %v", body, err)
	}
}
