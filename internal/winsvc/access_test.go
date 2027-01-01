package winsvc

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAccessDirs(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("yöllar Windows uslubida")
	}
	for env, v := range map[string]string{"SystemRoot": `C:\Windows`, "ProgramFiles": `C:\Program Files`, "PUBLIC": `C:\Users\Public`, "USERPROFILE": `C:\Users\Ali`} {
		t.Setenv(env, v)
	}
	for _, c := range []struct{ exe, args, want string }{
		{`D:\Savdo\Savdo.exe`, ``, `D:\Savdo`},
		{`D:\Savdo\Savdo.exe`, `-db d:\savdo\x.db -addr 0.0.0.0:80`, `D:\Savdo`},
		{`D:\irmoq\irmoq.exe`, `run -schema=D:\Savdo\config -overlay D:\a,D:\b -backend sqlite -db D:\baza\x.db`, `D:\irmoq|D:\Savdo\config|D:\a|D:\b|D:\baza`},
		{`D:\irmoq\irmoq.exe`, `run -schema D:\c -db postgres://u:p@h/x`, `D:\irmoq|D:\c`},
		{`C:\Program Files\Savdo\Savdo.exe`, ``, `C:\Program Files\Savdo`},
		{`C:\Users\Vali\Desktop\Savdo\Savdo.exe`, ``, `C:\Users\Vali\Desktop\Savdo`},
		{`D:\Savdo.exe`, ``, ``},
		{`D:\Savdo\Savdo.exe`, `-db E:\x.db`, ``},
		{`C:\Windows\System32\Savdo.exe`, ``, ``},
		{`C:\Program Files\Savdo.exe`, ``, ``},
		{`C:\Users\Vali\Savdo.exe`, ``, ``},
		{`C:\Users\Vali\Desktop\Savdo.exe`, ``, ``},
		{`C:\Users\Vali\downloads\Savdo.exe`, ``, ``},
		{`\\server\baza\Savdo.exe`, ``, ``},
	} {
		dirs, err := accessDirs(c.exe, strings.Fields(c.args))
		if got := strings.Join(dirs, "|"); got != c.want || (err != nil) != (c.want == "") {
			t.Errorf("%s %s: %q %v, kerak %q", c.exe, c.args, got, err, c.want)
		}
	}
}

// Faqat şu xizmatning maxfiy fayllari: yonidagi boşqa bazaniki boşqa xizmat yoki stol dasturida oçiladi.
func TestSecretFiles(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"a.db", "a.db.auth.json", "a.db.oidc.json", "a.db.auth.json.before-restore-20270102-030405", "a.db.auth.json.txt",
		"ab.db.auth.json", "b.db.auth.json", "backups/a-20270102-030405.db.auth.json", "backups/a-20270102-030405.db", "backups/a-b-20270102-030405.db.auth.json",
		"cfg/auth.json", "cfg/oidc.json", "cfg/author.json", "S-service.dsn", "S2-service.dsn", "Savdo.db.auth.json"} {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	exe := filepath.Join(dir, "Savdo.exe")
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, "Savdo.db.auth.json"},
		{[]string{"-db", filepath.Join(dir, "a.db")}, "a.db.auth.json a.db.auth.json.before-restore-20270102-030405 a.db.oidc.json backups/a-20270102-030405.db.auth.json"},
		{[]string{"run", "-schema=" + filepath.Join(dir, "cfg"), "-db", "@" + dsnFile(exe, "S")}, "S-service.dsn cfg/auth.json cfg/oidc.json"},
	} {
		var got []string
		for _, f := range secretFiles(exe, c.args) {
			r, _ := filepath.Rel(dir, f)
			got = append(got, filepath.ToSlash(r))
		}
		if g := strings.Join(got, " "); g != c.want {
			t.Errorf("%v: %s, kerak %s", c.args, g, c.want)
		}
	}
}

// Xizmat buyruq satrida PostgreSQL paroli qolmaydi (O162); SQLite yöliga tegilmaydi.
func TestTakeDSN(t *testing.T) {
	t.Setenv("X_DSN", "host=e password=sirli")
	const plain = "host=h password=sirli dbname=d"
	for _, c := range []struct{ db, backend, arg, dsn string }{
		{plain, "", "@F", plain},
		{"env:X_DSN", "postgres", "@F", "host=e password=sirli"},
		{`D:\a=b\x.db`, "sqlite", `D:\a=b\x.db`, ""},
	} {
		for _, args := range [][]string{{"run", "-db", c.db, "-addr", ":80"}, {"run", "-db=" + c.db, "-addr", ":80"}} {
			if c.backend != "" {
				args = append(args, "-backend", c.backend)
			}
			out, dsn, err := takeDSN(args, "F")
			if err != nil || dsn != c.dsn || flagValue(out, "db") != c.arg || flagValue(out, "addr") != ":80" || (c.dsn != "" && strings.Contains(strings.Join(out, " "), "sirli")) {
				t.Errorf("%v: %v %q %v", args, out, dsn, err)
			}
		}
	}
	if _, _, err := takeDSN([]string{"-db", "@yoq.dsn"}, "F"); err == nil {
		t.Error("yöq fayl xato berişi kerak")
	}
	if got := AbsPaths([]string{"-db", "@x.dsn"})[1]; !strings.HasPrefix(got, "@") || !filepath.IsAbs(got[1:]) {
		t.Errorf("@fayl mutlaq yöl emas: %s", got)
	}
}
