package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// Yangi parol faylga yozilmasa hammasi avvalgidek qoladi (Codex topilmasi, 2026-12-27): sessiya yangi parolga yozişdan oldin
// bog'lanardi, ikkinçi muvaffaqiyatsiz urinişdan keyin diskdagi amaldagi parolni unutar va foydalanuvçi tizimdan çiqib
// qolardi.
func TestPasswordSaveFails_SessionStays(t *testing.T) {
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	ts := testServerSQLiteReg(t, rowRaceReg(t), nil, func(s *Server) { s.AuthPath = path })
	base := ts.URL + "/api/v1/"
	const pw, pw2 = "correct-horse-1", "correct-horse-2"
	if code, b := rbacCall(t, "POST", base+"users", "", map[string]any{"name": "psboss", "password": pw}); code != http.StatusCreated {
		t.Fatalf("birinçi foydalanuvçi: %d %v", code, b)
	}
	for _, c := range []struct {
		what, method, path string
		body               func(old, new string) map[string]any
	}{
		{"öz parolini almaştiriş", "POST", "auth/password", func(old, new string) map[string]any {
			return map[string]any{"old_password": old, "new_password": new}
		}},
		{"foydalanuvçilar röyxatidan", "PUT", "users/psboss", func(_, new string) map[string]any { return map[string]any{"password": new} }},
	} {
		old, next := pw, pw2
		if c.method == "PUT" {
			old, next = pw2, pw
		}
		token, other := rbacLogin(t, ts.URL, "psboss", old), rbacLogin(t, ts.URL, "psboss", old)
		alive := func(when, token string, want int) {
			t.Helper()
			if code, b := rbacCall(t, "GET", base+"users", token, nil); code != want {
				t.Errorf("%s, %s: %d %v, kutilgan %d", c.what, when, code, b, want)
			}
		}
		if err := os.Mkdir(path+".tmp", 0o755); err != nil { // vaqtinça fayl yozilmaydi
			t.Fatal(err)
		}
		for i := 1; i <= 3; i++ {
			if code, b := rbacCall(t, c.method, base+c.path, token, c.body(old, next)); code != http.StatusInternalServerError {
				t.Errorf("%s, %d-uriniş: %d %v", c.what, i, code, b)
			}
			alive("yozilmagandan keyin", token, http.StatusOK)
		}
		alive("boşqa qurilma", other, http.StatusOK)
		if err := os.Remove(path + ".tmp"); err != nil {
			t.Fatal(err)
		}
		if code, b := rbacCall(t, c.method, base+c.path, token, c.body(old, next)); code != http.StatusOK {
			t.Fatalf("%s: %d %v", c.what, code, b)
		}
		alive("yozilgandan keyin", token, http.StatusOK)
		alive("yozilgandan keyin boşqa qurilma", other, http.StatusUnauthorized)
	}
}
