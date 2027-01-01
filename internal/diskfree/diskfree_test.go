package diskfree

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

func TestAt(t *testing.T) {
	dir := testutil.TempDir(t)
	n, err := At(dir)
	if err != nil || n <= 0 {
		t.Fatalf("At: %d %v", n, err)
	}
	missing := filepath.Join(dir, "hali", "yoq")
	if _, err := At(missing); err != nil {
		t.Errorf("yaratilmagan papka: %v", err)
	}
	if err := Require(missing, 1); err != nil {
		t.Errorf("joy bor: %v", err)
	}
	if err := Require(dir, math.MaxInt64); err == nil || !strings.Contains(err.Error(), "joy yetmaydi") {
		t.Errorf("joy yöq: %v", err)
	}
	for n, want := range map[int64]string{0: "0 MB", 1: "1 MB", 320 << 20: "320 MB", 3 << 29: "1.5 GB"} {
		if got := Size(n); got != want {
			t.Errorf("Size(%d) = %s", n, got)
		}
	}
}
