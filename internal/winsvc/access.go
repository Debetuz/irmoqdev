package winsvc

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// SystemAccount - `-account system`: xizmat eski usulda, LocalSystem hisobida örnatiladi.
const SystemAccount = "system"

// accessDirs - xizmatning öz hisobiga oçiladigan papkalar: dastur turgan papka (jurnal, standart baza), SQLite baza papkasi,
// -schema va -overlay. Ulardan birortasi umumiy papka bölsa (disk ildizi, Windows, iş stoli) - xato: butun papkani oçib bölmaydi.
func accessDirs(exe string, args []string) ([]string, error) {
	var dirs []string
	add := func(d string) {
		d = filepath.Clean(d)
		for _, have := range dirs {
			if strings.EqualFold(have, d) {
				return
			}
		}
		dirs = append(dirs, d)
	}
	add(filepath.Dir(exe))
	eachPath(args, func(flag, path string) string {
		if flag == "db" {
			add(filepath.Dir(path))
		} else {
			add(path)
		}
		return path
	})
	for _, d := range dirs {
		if sharedDir(d) {
			return nil, fmt.Errorf("%s - umumiy papka, uni xizmatga oçib bölmaydi: dastur va bazani alohida papkaga köçiring (masalan C:\\IRMOQ\\Savdo) yoki -account %s bilan örnating", d, SystemAccount)
		}
	}
	return dirs, nil
}

// sharedDir - dasturniki bölmagan papka: disk ildizi, tizim papkalari, foydalanuvçi papkasi va uning iş stoli.
func sharedDir(dir string) bool {
	if strings.TrimRight(dir, `\/`) == strings.TrimRight(filepath.VolumeName(dir), `\/`) {
		return true
	}
	same := func(d, env string) bool {
		v := os.Getenv(env)
		return v != "" && strings.EqualFold(d, filepath.Clean(v))
	}
	for d := dir; d != filepath.Dir(d); d = filepath.Dir(d) {
		if same(d, "SystemRoot") {
			return true
		}
	}
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432", "ProgramData", "PUBLIC", "USERPROFILE"} {
		if same(dir, env) {
			return true
		}
	}
	pub := os.Getenv("PUBLIC") // C:\Users\Public
	if pub == "" {
		return false
	}
	users, up := filepath.Dir(filepath.Clean(pub)), filepath.Dir(dir)
	if strings.EqualFold(dir, users) || strings.EqualFold(up, users) {
		return true
	}
	switch strings.ToLower(filepath.Base(dir)) {
	case "desktop", "downloads", "documents":
		return strings.EqualFold(filepath.Dir(up), users)
	}
	return false
}

var secretName = regexp.MustCompile(`(?i)^(.+\.)?(auth|oidc)\.json(\.before-restore-[0-9-]+)?$`)

// secretFiles - papkalardagi maxfiy fayllar: parol xeşlari, 2FA va SSO kalitlari, ularning zaxira nusxalari.
func secretFiles(dirs []string) []string {
	var out []string
	for _, d := range dirs {
		for _, sub := range []string{d, filepath.Join(d, "backups")} {
			files, _ := os.ReadDir(sub)
			for _, f := range files {
				if f.Type().IsRegular() && secretName.MatchString(f.Name()) {
					out = append(out, filepath.Join(sub, f.Name()))
				}
			}
		}
	}
	return out
}
