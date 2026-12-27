package standalone

import (
	"github.com/Debetuz/irmoqdev/internal/testutil"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Bir nusxa: ikkinçi qulf olinmaydi (Windows), böşatilgaç yana olinadi; manzil fayli /healthz ga javob bersa topiladi.
func TestSingleInstance(t *testing.T) {
	db := filepath.Join(testutil.TempDir(t), "baza.db")
	rel, ok := acquireInstance(db)
	if !ok {
		t.Fatal("birinçi qulf olinmadi")
	}
	if runtime.GOOS == "windows" {
		if _, ok2 := acquireInstance(db); ok2 {
			t.Fatal("ikkinçi nusxa qulfni oldi")
		}
		if _, ok3 := acquireInstance(filepath.Join(testutil.TempDir(t), "boshqa.db")); !ok3 {
			t.Fatal("boşqa baza uçun qulf olinmadi")
		}
	}
	rel()
	rel2, ok := acquireInstance(db)
	if !ok {
		t.Fatal("böşatilgan qulf qayta olinmadi")
	}
	rel2()

	if got := waitOtherInstance(db, 300*time.Millisecond); got != "" {
		t.Fatalf("manzil fayli yöq, lekin %q", got)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")
	remove := writeInstanceAddr(db, addr)
	if got := waitOtherInstance(db, 2*time.Second); got != addr {
		t.Fatalf("manzil: %q", got)
	}
	remove()
	if got := waitOtherInstance(db, 300*time.Millisecond); got != "" {
		t.Fatalf("öçirilgan fayl: %q", got)
	}
}
