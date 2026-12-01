package pack

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/tc-hib/winres"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// B48c: qadoqlangan .exe ga belgi va versiya ma'lumoti yoziladi (haqiqiy PE: test dasturining o'zi).
func TestPackWindowsResources(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("PE resurslari faqat Windows dasturida tekshiriladi")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(testutil.TempDir(t), "Savdo.exe")
	if _, err := Pack(self, []string{filepath.Join("..", "..", "configs", "savdo")}, out, Options{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	rs, err := winres.LoadFromEXE(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rs.GetIcon(winres.Name("APP")); err != nil {
		t.Errorf("belgi yo'q: %v", err)
	}
	ver := rs.Get(winres.RT_VERSION, winres.ID(1), 0)
	if ver == nil || !bytes.Contains(ver, utf16le("FINSOFT XK")) || !bytes.Contains(ver, utf16le("Savdo.exe")) {
		t.Errorf("versiya ma'lumoti to'liq emas (%d bayt)", len(ver))
	}
	// Qadoq resurslardan keyin ham o'qiladi.
	if _, _, ok, c, err := Open(out); err != nil || !ok {
		t.Fatalf("qadoq: %v %v", ok, err)
	} else {
		c.Close()
	}
}

func utf16le(s string) []byte {
	var b []byte
	for _, r := range s {
		b = append(b, byte(r), byte(r>>8))
	}
	return b
}
