package autobackup

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// ForSQLite — SQLite bazasi uchun Runner (VACUUM INTO, butunlik tekshiruvi bilan). after — ixtiyoriy:
// zaxiradan keyin qo'shimcha fayl (masalan foydalanuvchilar fayli) nusxasi.
func ForSQLite(dbPath string, def *metadata.BackupDef, after func(dbPath, backupPath string) error) *Runner {
	dir := def.Directory
	if dir == "" {
		dir = filepath.Join(filepath.Dir(dbPath), "backups")
	}
	base := strings.TrimSuffix(filepath.Base(dbPath), filepath.Ext(dbPath))
	return &Runner{Dir: dir, Prefix: base + "-", Ext: ".db", Every: def.Every, KeepLast: def.KeepLast,
		Do: func(ctx context.Context, d string, now time.Time) (string, error) {
			path, err := sqlite.Backup(ctx, dbPath, d+string(os.PathSeparator), now)
			if err == nil && after != nil {
				err = after(dbPath, path)
			}
			return path, err
		}}
}

// ForPostgres — PostgreSQL uchun Runner: `pg_dump --format=custom` (PATH'da bo'lishi shart;
// bo'lmasa har urinish aniq xato beradi va holatda ko'rinadi). Fayl vaqtinchalik nomga yozilib,
// tugagach qayta nomlanadi (yarim fayl qolmaydi).
func ForPostgres(dsn string, def *metadata.BackupDef) *Runner {
	dir := def.Directory
	if dir == "" {
		dir = "backups"
	}
	return &Runner{Dir: dir, Prefix: "irmoq-pg-", Ext: ".dump", Every: def.Every, KeepLast: def.KeepLast,
		Do: func(ctx context.Context, d string, now time.Time) (string, error) {
			bin, err := exec.LookPath("pg_dump")
			if err != nil {
				return "", fmt.Errorf("pg_dump topilmadi (PostgreSQL mijoz dasturlari PATH'da bo'lishi kerak): %w", err)
			}
			final := filepath.Join(d, "irmoq-pg-"+now.Format("20060102-150405")+".dump")
			tmp := final + ".part"
			out, err := exec.CommandContext(ctx, bin, "--format=custom", "--file", tmp, dsn).CombinedOutput()
			if err != nil {
				_ = os.Remove(tmp)
				return "", fmt.Errorf("pg_dump: %v: %s", err, pwdRe.ReplaceAllString(strings.TrimSpace(string(out)), "password=***"))
			}
			return final, os.Rename(tmp, final)
		}}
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
