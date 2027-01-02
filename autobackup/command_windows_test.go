package autobackup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/Debetuz/irmoqdev/internal/secfile"
)

// Xizmat uçun yopilgan foydalanuvçilar fayli (O161) nusxada ham, tiklangandan keyin ham yopiq: aks holda parol xeşlari papkani öqiy
// oladigan hammaga oçilardi.
func TestCommand_AuthStaysClosed(t *testing.T) {
	dir, db, _ := liveDB(t)
	if err := os.WriteFile(AuthFile(db), []byte(`{"users":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	me, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	if err := secfile.Restrict(AuthFile(db), me.User.Sid); err != nil {
		t.Fatal(err)
	}
	closed := func(what, path string) {
		t.Helper()
		sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		if s := sd.String(); !strings.Contains(s, "D:P") {
			t.Errorf("%s papka ruxsatlari bilan: %s", what, s)
		}
	}
	copyTo := filepath.Join(dir, "nusxa.db")
	if err := Command(t.Context(), db, AuthFile(db), copyTo, 0, ""); err != nil {
		t.Fatal(err)
	}
	closed("nusxa", AuthFile(copyTo))
	if err := Command(t.Context(), db, AuthFile(db), "", 0, copyTo); err != nil {
		t.Fatal(err)
	}
	closed("tiklangani", AuthFile(db))
}
