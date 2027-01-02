package api

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// Ekransiz serverda birinçi administrator fayldagi parol bilan yaratiladi; foydalanuvçi bor bölsa fayl heç narsani özgartirmaydi.
func TestSetupAdminFile(t *testing.T) {
	dir := t.TempDir()
	file := func(text string) string {
		p := filepath.Join(dir, "parol")
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	var srv *Server
	testServerSQLiteDemoWith(t, nil, func(s *Server) { srv = s; s.AuthPath = filepath.Join(dir, "auth.json") })
	if ok, err := srv.SetupAdminFile(t.Context(), ""); ok || err != nil {
		t.Errorf("sozlanmagan: %v %v", ok, err)
	}
	for name, p := range map[string]string{"yöq fayl": filepath.Join(dir, "yoq"), "qisqa": file("1234567\n")} {
		if ok, err := srv.SetupAdminFile(t.Context(), p); ok || err == nil {
			t.Errorf("%s: qabul qilindi", name)
		}
	}
	holds := func(password string) bool {
		cfg, err := loadAuthConfig(srv.AuthPath)
		if err != nil || len(cfg.Users) != 1 {
			t.Fatalf("foydalanuvçilar: %+v %v", cfg, err)
		}
		return bcrypt.CompareHashAndPassword([]byte(cfg.Users["admin"].Hash), []byte(password)) == nil
	}
	if ok, err := srv.SetupAdminFile(t.Context(), file("uzun parol 1\r\n")); !ok || err != nil || !holds("uzun parol 1") {
		t.Errorf("yaratilmadi: %v %v", ok, err)
	}
	if ok, err := srv.SetupAdminFile(t.Context(), file("boshqa parol 2")); ok || err != nil || !holds("uzun parol 1") {
		t.Errorf("parol almaşib qoldi: %v %v", ok, err)
	}
}
