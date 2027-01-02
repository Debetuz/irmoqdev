package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/internal/diskfree"
	"github.com/Debetuz/irmoqdev/storage"
)

// Zaxira nusxa va tiklash (2026-10-01, OneBase "backup" tajribasi). Nusxa `VACUUM INTO` bilan
// olinadi: ishlab turgan bazadan ham bir butun (tranzaksiya jihatdan izchil) fayl beradi, WAL
// ichidagi yozuvlar ham kiradi — oddiy fayl nusxasi (.db) buni kafolatlamaydi.

// Backup — src bazadan dst'ga izchil nusxa oladi. dst papka (yoki / \ bilan tugasa) bo'lsa fayl
// nomi `<baza>-YYYYMMDD-HHMMSS.db` bo'ladi. Mavjud faylni ustidan yozmaydi. Natija fayl
// `PRAGMA integrity_check` bilan tekshiriladi; yakuniy yo'l qaytariladi.
func Backup(ctx context.Context, src, dst string, now time.Time) (string, error) {
	if _, err := os.Stat(src); err != nil {
		return "", fmt.Errorf("backup: manba baza topilmadi: %w", err)
	}
	if st, err := os.Stat(dst); (err == nil && st.IsDir()) || strings.HasSuffix(dst, "/") || strings.HasSuffix(dst, `\`) {
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return "", err
		}
		base := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
		dst = filepath.Join(dst, base+"-"+now.Format(BackupStamp)+".db")
	} else if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	if _, err := os.Stat(dst); err == nil {
		return "", fmt.Errorf("backup: %s allaqachon mavjud (ustidan yozilmaydi)", dst)
	}
	if err := diskfree.Require(filepath.Dir(dst), FileSize(src)); err != nil {
		return "", fmt.Errorf("backup: %w", err)
	}

	eng, err := Open(src)
	if err != nil {
		return "", err
	}
	defer eng.Close()
	if _, err := eng.db.ExecContext(ctx, "VACUUM INTO ?", dst); err != nil {
		_ = os.Remove(dst)
		return "", fmt.Errorf("backup: VACUUM INTO: %w", err)
	}
	if err := verifyDB(ctx, dst); err != nil {
		_ = os.Remove(dst)
		return "", err
	}
	return dst, nil
}

// FileSize - baza faylining hajmi, hali bazaga köçirilmagan -wal yozuvlari bilan: nusxa bundan katta bölmaydi.
func FileSize(path string) int64 {
	var n int64
	for _, f := range []string{path, path + "-wal"} {
		if st, err := os.Stat(f); err == nil {
			n += st.Size()
		}
	}
	return n
}

// BackupStamp — zaxira fayli nomidagi vaqt şakli (`<prefix><vaqt><ext>`).
const BackupStamp = "20060102-150405"

// IsBackupName — name aynan şu prefix'ning zaxirasimi: prefix, vaqt va kengaytmadan boşqa hech narsa yöq.
// Prefix'ning özini soliştiriş yetmaydi: `savdo-` uçun `savdo-filial-20261220-100000.db` ham mos kelardi va
// umumiy papkada boşqa bazaning nusxalari sanalib, öçib ketardi (2026-12-25).
func IsBackupName(name, prefix, ext string) bool {
	rest, ok := strings.CutPrefix(name, prefix)
	if !ok {
		return false
	}
	stamp, ok := strings.CutSuffix(rest, ext)
	if !ok || len(stamp) != len(BackupStamp) {
		return false
	}
	_, err := time.Parse(BackupStamp, stamp)
	return err == nil
}

// Restore — zaxira faylni dbPath o'rniga qo'yadi. Avval zaxira tekshiriladi (butunlik + IRMOQ
// bazasi ekani); mavjud baza o'chirilmaydi, `<db>.before-restore-<vaqt>` nomiga o'tkaziladi (yöldoş -wal, -shm,
// -journal fayllari ham, bazaning özi bölmasa ham) va shu yo'l qaytariladi ("" - baza yöq edi). Ilova to'xtatilgan bo'lishi kerak (Windows'da ochiq fayl ko'chirilmaydi).
func Restore(ctx context.Context, backupPath, dbPath string, now time.Time) (string, error) {
	return restore(ctx, backupPath, dbPath, now, false)
}

// RestoreMarked - foydalanuvçi buyruğidagi tiklaş (`-restore`): nusxaga SettingRestored belgisi qöyiladi, baza almaşuvi nusxadan
// keyingi xabarlarni qayta söraydi (api/exchange_restored.go). Dasturning özi şu zahoti qaytargan nusxaga (standalone/formatup.go)
// belgi kerak emas: orada almaşuv bölmagan.
func RestoreMarked(ctx context.Context, backupPath, dbPath string, now time.Time) (string, error) {
	return restore(ctx, backupPath, dbPath, now, true)
}

func restore(ctx context.Context, backupPath, dbPath string, now time.Time, mark bool) (string, error) {
	// Nusxa va belgi avval yonidagi faylda tayyorlanadi: disk tölsa yoki belgi yozilmasa joriy bazaga tegilmaydi.
	tmp, err := os.MkdirTemp(filepath.Dir(dbPath), filepath.Base(dbPath)+".restoring-*")
	if err != nil {
		return "", fmt.Errorf("restore: vaqtinça papka: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	staged := filepath.Join(tmp, "baza.db")
	if err := stage(ctx, backupPath, staged); err != nil {
		return "", err
	}
	if mark {
		if err := settle(ctx, staged, now, true); err != nil {
			return "", err
		}
	}
	old := FreeName(dbPath+".before-restore-"+now.Format(BackupStamp), "", "-wal", "-shm", "-journal")
	back, err := moveAside(dbPath, old)
	if err != nil {
		return "", fmt.Errorf("restore: joriy bazani chetga surib bo'lmadi (ilova ishlayotgan bo'lishi mumkin): %w", err)
	}
	if err := os.Rename(staged, dbPath); err != nil {
		back()
		return "", fmt.Errorf("restore: nusxani joyiga qöyiş: %w", err)
	}
	if _, err := os.Stat(old); err != nil {
		return "", nil // bazaning özi yöq edi
	}
	return old, nil
}

// stage - nusxani target ga köçiradi va tekşiradi (butunlik, IRMOQ bazasi ekani): tiklaş ham, tiklaş sinovi ham (VerifyRestore) aynan
// şu holatni oçadi. Nusxaning öz yonida tugallanmagan jurnal bölsa (".before-restore-..." yoki qölda köçirilgan baza) oxirgi yozuvlar
// öşanda: avval u qöllanadi, keyin tekşiriladi - yarim tranzaksiyali faylni faqat öqişga oçib bölmaydi.
func stage(ctx context.Context, backupPath, target string) error {
	check := func(path string) error {
		if err := verifyDB(ctx, path); err != nil {
			return err
		}
		return requireIRMOQ(ctx, path)
	}
	var journals []string
	for _, suffix := range []string{"-wal", "-journal"} {
		if st, err := os.Stat(backupPath + suffix); err == nil && st.Size() > 0 {
			journals = append(journals, suffix)
		}
	}
	if len(journals) == 0 {
		if err := check(backupPath); err != nil {
			return err
		}
	}
	for _, suffix := range append(journals, "") {
		if err := copyFile(backupPath+suffix, target+suffix); err != nil {
			return fmt.Errorf("restore: nusxalash: %w", err)
		}
	}
	if len(journals) == 0 {
		return nil
	}
	if err := settle(ctx, target, time.Time{}, false); err != nil {
		return err
	}
	return check(target)
}

// FreeName - band bölmagan nom: base, base-2, base-3, ... Hamma suffixes bilan ham böş bölsin: bir soniyada ikki marta tiklansa
// oldingi çetga surilgan fayllar ustiga yozilmaydi va ularga aralaşmaydi.
func FreeName(base string, suffixes ...string) string {
	name := base
next:
	for i := 2; ; i++ {
		for _, s := range append([]string{""}, suffixes...) {
			if _, err := os.Lstat(name + s); err == nil {
				name = fmt.Sprintf("%s-%d", base, i)
				continue next
			}
		}
		return name
	}
}

var rename = os.Rename // testda almaştiriladi

// moveAside - baza va uning yöldoş fayllarini to nomiga suradi; back - joyiga qaytaradi. Yöldoşlar bazaning özi bölmasa ham suriladi:
// qolgan -wal (yoki -journal) ni SQLite yangi faylniki deb biladi va ustiga yozadi, butunlik tekşiruvi esa buni sezmaydi (O129).
func moveAside(from, to string) (back func(), err error) {
	var done []string
	back = func() {
		for _, suffix := range done {
			_ = rename(to+suffix, from+suffix)
		}
	}
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := rename(from+suffix, to+suffix); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			back()
			return nil, err
		}
		done = append(done, suffix)
	}
	return back, nil
}

// settle - tayyorlangan nusxa bitta faylga yiğiladi (jurnalidagi yozuvlar bilan); mark - almaşuv belgisi qöyiladi.
func settle(ctx context.Context, path string, now time.Time, mark bool) error {
	e, err := Open(path)
	if err != nil {
		return fmt.Errorf("restore: nusxani tayyorlaş: %w", err)
	}
	if mark {
		err = e.SetSetting(ctx, storage.SettingRestored, now.UTC().Format(time.RFC3339))
	}
	if err == nil {
		var busy, log, done int
		if err = e.DB().QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &log, &done); err == nil && busy != 0 {
			err = fmt.Errorf("nusxa band")
		}
	}
	if cerr := e.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("restore: nusxani tayyorlaş: %w", err)
	}
	return nil
}

func verifyDB(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", "file:"+strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23").Replace(filepath.ToSlash(path))+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	var res string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&res); err != nil {
		return fmt.Errorf("backup: %s SQLite bazasi emas yoki buzuq: %w", path, err)
	}
	if res != "ok" {
		return fmt.Errorf("backup: %s butunlik tekshiruvidan o'tmadi: %s", path, res)
	}
	return nil
}

func requireIRMOQ(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", "file:"+strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23").Replace(filepath.ToSlash(path))+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	var n int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND (name = 'irmoq_meta' OR name LIKE 'catalog!_%' ESCAPE '!' OR name LIKE 'document!_%' ESCAPE '!' OR name LIKE 'register!_%' ESCAPE '!')").Scan(&n); err != nil || n == 0 {
		return fmt.Errorf("restore: %s IRMOQ bazasi emas (irmoq_meta yoki catalog_/document_/register_ jadvallari yo'q)", path)
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
