package launcher

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestDSNHelper - işga tuşirilgan dastur örnida: öz buyruq satri va ulaniş satrini çiqaradi.
func TestDSNHelper(t *testing.T) {
	if os.Getenv("LAUNCHER_DSN_HELPER") == "1" {
		fmt.Printf("ARGS %s\nENV %s\n", strings.Join(os.Args, " "), os.Getenv(dsnEnv))
	}
}

// PostgreSQL paroli jarayon buyruq satrida emas, muhit özgaruvçisida (O162); SQLite yöli avvalgidek argumentda.
func TestStart_PasswordNotInArgs(t *testing.T) {
	t.Setenv("LAUNCHER_DSN_HELPER", "1")
	for _, b := range []Base{
		{ID: "pg", Name: "pg", SchemaDir: "x", Backend: "postgres", DB: "host=h password=sirli", Addr: "127.0.0.1:1"},
		{ID: "lite", Name: "lite", SchemaDir: "x", Backend: "sqlite", DB: "baza.db", Addr: "127.0.0.1:1"},
	} {
		m := &Manager{procs: map[string]*exec.Cmd{}, logs: map[string]*LogBuffer{}, IrmoqAPIPath: os.Args[0], IrmoqAPIArgs: []string{"-test.run=^TestDSNHelper$", "--"}}
		_ = m.Start(b) // yordamçi darhol tugaydi: xato kutiladi
		out := strings.Join(m.Logs(b.ID), "\n")
		args, env, ok := strings.Cut(out, "ENV ")
		if !ok {
			t.Fatalf("yordamçi işlamadi: %s", out)
		}
		if b.Backend == "postgres" && (strings.Contains(args, "sirli") || !strings.Contains(args, "-db env:"+dsnEnv) || !strings.Contains(env, b.DB)) {
			t.Errorf("parol buyruq satrida: %s", out)
		}
		if b.Backend == "sqlite" && !strings.Contains(args, "-db "+b.DB) {
			t.Errorf("SQLite yöli: %s", out)
		}
	}
}

// Bazalar röyxatida PostgreSQL paroli bor: fayl boşqa hisoblarga yopiq.
func TestStore_PrivateFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows'da fayl foydalanuvçi profilida, ruxsati papkaniki")
	}
	path := filepath.Join(t.TempDir(), "launcher.json")
	if err := os.WriteFile(path, []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := NewStore(path).save(nil); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("%v %v", st.Mode(), err)
	}
}
