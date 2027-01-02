package autobackup

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// sqlitePrefix - sqlite.Backup papkaga yozadigan nusxa nomining boşi.
func sqlitePrefix(dbPath string) string {
	return strings.TrimSuffix(filepath.Base(dbPath), filepath.Ext(dbPath)) + "-"
}

// ForSQLite - SQLite bazasi uchun Runner (VACUUM INTO, butunlik tekshiruvi bilan). auth - Runner.Auth.
func ForSQLite(dbPath string, def *metadata.BackupDef, auth func() string) *Runner {
	dir := def.Directory
	if dir == "" {
		dir = filepath.Join(filepath.Dir(dbPath), "backups")
	}
	return &Runner{Dir: dir, Prefix: sqlitePrefix(dbPath), Ext: ".db", Every: def.Every, KeepLast: def.KeepLast, Auth: auth,
		Need: func() int64 { return sqlite.FileSize(dbPath) },
		Do: func(ctx context.Context, d string, now time.Time) (string, error) {
			return sqlite.Backup(ctx, dbPath, d+string(os.PathSeparator), now)
		}}
}

// pgDBNameRe, pgUserRe — kalit=qiymat körinişidagi DSN dan (qiymat qöştirnoqda bölişi mumkin).
var (
	pgDBNameRe = regexp.MustCompile(`(?:^|\s)dbname\s*=\s*(?:'([^']*)'|([^\s']+))`)
	pgUserRe   = regexp.MustCompile(`(?:^|\s)user\s*=\s*(?:'([^']*)'|([^\s']+))`)
)

// pgPrefix — zaxira fayli nomining boşi: har baza öz nomi bilan, umumiy papkada rotatsiya boşqa bazaning
// nusxalariga tegmasin. Baza nomi berilmagan bölsa PostgreSQL odati - foydalanuvçi nomi. Fayl nomiga
// yaramaydigan belgilar kodlanadi (url.QueryEscape), şunda ikki xil nom bitta bölib qolmaydi.
func pgPrefix(dsn string) string {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		if kv, err := pq.ParseURL(dsn); err == nil {
			dsn = kv
		}
	}
	for _, re := range []*regexp.Regexp{pgDBNameRe, pgUserRe} {
		if m := re.FindStringSubmatch(dsn); m != nil && m[1]+m[2] != "" {
			return "irmoq-pg-" + url.QueryEscape(m[1]+m[2]) + "-"
		}
	}
	return "irmoq-pg-"
}

// ForPostgres — PostgreSQL uchun Runner: `pg_dump --format=custom` (PATH'da bo'lishi shart;
// bo'lmasa har urinish aniq xato beradi va holatda ko'rinadi). Fayl vaqtinchalik nomga yozilib,
// tugagach qayta nomlanadi (yarim fayl qolmaydi). auth - Runner.Auth. Kerakli joy - oxirgi nusxa hajmidan.
func ForPostgres(dsn string, def *metadata.BackupDef, auth func() string) *Runner {
	dir := def.Directory
	if dir == "" {
		dir = "backups"
	}
	prefix := pgPrefix(dsn)
	r := &Runner{Dir: dir, Prefix: prefix, Ext: ".dump", Every: def.Every, KeepLast: def.KeepLast, Auth: auth,
		Do: func(ctx context.Context, d string, now time.Time) (string, error) {
			bin, err := exec.LookPath("pg_dump")
			if err != nil {
				return "", fmt.Errorf("pg_dump topilmadi (PostgreSQL mijoz dasturlari PATH'da bo'lishi kerak): %w", err)
			}
			final := filepath.Join(d, prefix+now.Format(sqlite.BackupStamp)+".dump")
			tmp := final + ".part"
			cmd := pgDump(ctx, bin, tmp, dsn)
			out, err := cmd.CombinedOutput()
			if err != nil {
				_ = os.Remove(tmp)
				return "", fmt.Errorf("pg_dump: %v: %s", err, pwdRe.ReplaceAllString(strings.TrimSpace(string(out)), "password=***"))
			}
			return final, os.Rename(tmp, final)
		}}
	r.Need = func() int64 {
		if files, err := r.Files(); err == nil && len(files) > 0 {
			return files[0].Size
		}
		return 0
	}
	return r
}

// pgDump - pg_dump buyrug'i. Parol muhit özgaruvçisida ketadi: buyruq satrini kompyuterdagi har kim köradi (O162).
func pgDump(ctx context.Context, bin, file, dsn string) *exec.Cmd {
	rest, password := splitPassword(dsn)
	cmd := exec.CommandContext(ctx, bin, "--format=custom", "--file", file, rest)
	if password != "" {
		cmd.Env = append(os.Environ(), "PGPASSWORD="+password)
	}
	return cmd
}

// pgParamRe - DSN dagi bitta `kalit=qiymat` (qiymat qöştirnoqda ham bölişi mumkin).
var pgParamRe = regexp.MustCompile(`([A-Za-z_]+)\s*=\s*('(?:[^'\\]|\\.)*'|(?:[^\s'\\]|\\.)*)`)

var pgUnescape = regexp.MustCompile(`\\(.)`)

// splitPassword - DSN dan parolni ajratadi.
func splitPassword(dsn string) (rest, password string) {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		kv, err := pq.ParseURL(dsn)
		if err != nil {
			return dsn, "" // pg_dump öz xatosini aytadi
		}
		dsn = kv
	}
	rest = pgParamRe.ReplaceAllStringFunc(dsn, func(p string) string {
		m := pgParamRe.FindStringSubmatch(p)
		if !strings.EqualFold(m[1], "password") {
			return p
		}
		v := m[2]
		if strings.HasPrefix(v, "'") {
			v = v[1 : len(v)-1]
		}
		password = pgUnescape.ReplaceAllString(v, "$1")
		return ""
	})
	return strings.TrimSpace(rest), password
}

// pwdRe — xato matnida DSN paroli chiqib qolmasin (2026-12-01, B7).
var pwdRe = regexp.MustCompile(`(?i)password=[^\s]+`)

// VerifyPGDump - pg_dump arxivi o'qilishini tekshiradi (`pg_restore --list`): bazaga tiklanmaydi, lekin arxiv
// tuzilishi va jadvallar ro'yxati to'liq o'qiladi (B77).
func VerifyPGDump(ctx context.Context, path string) (string, error) {
	bin, err := exec.LookPath("pg_restore")
	if err != nil {
		return "", fmt.Errorf("pg_restore topilmadi (PostgreSQL mijoz dasturlari PATH'da bo'lishi kerak): %w", err)
	}
	out, err := exec.CommandContext(ctx, bin, "--list", path).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("pg_restore: arxiv o'qilmadi: %v: %s", err, strings.TrimSpace(string(out)))
	}
	n := 0
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, " TABLE DATA ") {
			n++
		}
	}
	return fmt.Sprintf("arxiv o'qildi: %d jadval ma'lumoti", n), nil
}
