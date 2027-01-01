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
		if flag == "db" { // baza yoki ulaniş satri fayli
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

// secretFiles - şu xizmatning maxfiy fayllari: parol xeşlari, 2FA va SSO kalitlari, ularning zaxira nusxalari, PostgreSQL ulaniş
// satri. Papkadagi boşqa bazalarnikiga tegilmaydi: ular boşqa xizmat yoki stol dasturida oçiladi.
func secretFiles(exe string, args []string) []string {
	var out []string
	find := func(dir, pattern string) {
		re := regexp.MustCompile(`(?i)^` + pattern + `$`)
		files, _ := os.ReadDir(dir)
		for _, f := range files {
			if f.Type().IsRegular() && re.MatchString(f.Name()) {
				out = append(out, filepath.Join(dir, f.Name()))
			}
		}
	}
	db := flagValue(args, "db")
	if db == "" { // yiğilgan dasturning standart bazasi
		db = strings.TrimSuffix(exe, filepath.Ext(exe)) + ".db"
	}
	dir, name := filepath.Split(strings.TrimPrefix(db, "@"))
	if strings.HasPrefix(db, "@") {
		find(dir, regexp.QuoteMeta(name))
	} else {
		find(dir, regexp.QuoteMeta(name)+`\.(auth|oidc)\.json(\.before-restore-[0-9-]+)?`)
		ext := filepath.Ext(name)
		find(filepath.Join(dir, "backups"), regexp.QuoteMeta(strings.TrimSuffix(name, ext))+`-[0-9-]+\.db\.auth\.json`)
	}
	if schema := flagValue(args, "schema"); schema != "" {
		find(schema, `(auth|oidc)\.json`)
	}
	return out
}
