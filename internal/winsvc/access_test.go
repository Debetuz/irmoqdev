package winsvc

import (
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

func TestSecretName(t *testing.T) {
	for name, want := range map[string]bool{
		"auth.json": true, "oidc.json": true, "Savdo.db.auth.json": true, "Savdo.db.oidc.json": true,
		"Savdo.db.auth.json.before-restore-20270102-030405": true,
		"Savdo.db": false, "author.json": false, "xauth.json": false, "auth.json.txt": false, "app.yaml": false,
	} {
		if got := secretName.MatchString(filepath.Base(name)); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
