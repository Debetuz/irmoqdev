package autobackup

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/Debetuz/irmoqdev/internal/secfile"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// AuthFile - baza (yoki uning nusxasi) yonidagi foydalanuvçilar va rollar fayli.
func AuthFile(dbPath string) string { return dbPath + ".auth.json" }

// backupAuth - nusxa bilan birga foydalanuvçilar fayli ham olinadi (bölsa): usiz boşqa kompyuterda tiklangan baza oçiq rejimda
// qolib, hamma parolsiz kirib ketardi.
func backupAuth(auth, backupPath string) error {
	if auth == "" {
		return nil
	}
	data, err := os.ReadFile(auth)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("foydalanuvchilar fayli o'qilmadi: %w", err)
	}
	return secfile.WriteLike(AuthFile(backupPath), auth, data) // xizmat uçun yopiq fayl nusxasi ham yopiq (O161)
}

// stageAuth - zaxira yonidagi foydalanuvçilar faylini baza yonida tayyorlaydi, hali qöymaydi: u öqilmasa yoki yozilmasa baza ham
// tiklanmaydi. staged "" - nusxada bunday fayl yöq.
func stageAuth(backupPath, dbPath string) (staged string, err error) {
	data, err := os.ReadFile(AuthFile(backupPath))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("zaxiradagi foydalanuvchilar fayli o'qilmadi: %w", err)
	}
	f, err := os.CreateTemp(filepath.Dir(dbPath), filepath.Base(AuthFile(dbPath))+".restoring-*") // faqat band bölmagan nom
	if err != nil {
		return "", fmt.Errorf("foydalanuvçilar faylini tayyorlab bölmadi: %w", err)
	}
	if err = f.Close(); err == nil {
		err = secfile.WriteLike(f.Name(), AuthFile(dbPath), data) // ruxsatlari joriysinikidek (O161)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", fmt.Errorf("foydalanuvçilar faylini tayyorlab bölmadi: %w", err)
	}
	return f.Name(), nil
}

// installAuth - tayyorlangan faylni joyiga qöyadi, joriysi .before-restore nomiga suriladi. Qöyib bölmasa joriysi joyiga qaytadi:
// faylsiz baza parolsiz oçilardi.
func installAuth(staged, backupPath, dbPath string) error {
	dst := AuthFile(dbPath)
	_, err := os.Stat(dst)
	exists := err == nil
	if staged == "" {
		if !exists {
			log.Printf("DIQQAT: nusxa yonida foydalanuvchilar fayli yo'q (%s). Bazaga parolsiz kirilmasligi uchun foydalanuvchilarni tekshiring", AuthFile(backupPath))
		}
		return nil
	}
	old := sqlite.FreeName(dst + ".before-restore-" + time.Now().Format(sqlite.BackupStamp))
	if exists {
		if err := os.Rename(dst, old); err != nil {
			return fmt.Errorf("baza tiklandi, lekin foydalanuvçilar fayli joriysi qoldi (%s): %w", dst, err)
		}
	}
	if err := os.Rename(staged, dst); err != nil {
		if exists {
			_ = os.Rename(old, dst)
		}
		return fmt.Errorf("baza tiklandi, lekin foydalanuvçilar fayli joyiga qöyilmadi (%s): %w", dst, err)
	}
	log.Printf("foydalanuvchilar fayli tiklandi: %s", dst)
	return nil
}

// Command - SQLite bazasining `-backup` / `-restore` buyruqlari, tayyor dastur va `irmoq run` uçun bitta. auth - işlayotgan
// foydalanuvçilar fayli ("" - yöq); tiklaşda u doim baza yoniga qaytadi.
func Command(ctx context.Context, dbPath, auth, backupTo string, keep int, restoreFrom string) error {
	if backupTo != "" && restoreFrom != "" {
		return fmt.Errorf("-backup va -restore birga berilmaydi")
	}
	if restoreFrom != "" {
		users, err := stageAuth(restoreFrom, dbPath)
		if err != nil {
			return err
		}
		if users != "" {
			defer func() { _ = os.Remove(users) }() // joyiga qöyilgan bölsa bu nom yöq
		}
		moved, err := sqlite.RestoreMarked(ctx, restoreFrom, dbPath, time.Now())
		if err != nil {
			return err
		}
		if moved != "" {
			log.Printf("eski baza saqlandi: %s", moved)
		}
		if err := installAuth(users, restoreFrom, dbPath); err != nil {
			return err
		}
		log.Printf("baza tiklandi: %s <- %s", dbPath, restoreFrom)
		return nil
	}
	path, err := sqlite.Backup(ctx, dbPath, backupTo, time.Now())
	if err != nil {
		return err
	}
	r := Runner{Dir: filepath.Dir(path), Prefix: sqlitePrefix(dbPath), Ext: ".db", KeepLast: keep}
	if err := backupAuth(auth, path); err != nil {
		r.mark(path, err)
		return fmt.Errorf("%w (nusxa yarim: %s, eskilari öçirilmadi)", err, path)
	}
	log.Printf("zaxira nusxa tayyor: %s", path)
	if r.Dir != filepath.Clean(backupTo) {
		return nil // aniq fayl nomi berilgan: u yerda eskilari sanalmaydi
	}
	removed, err := r.rotate(path)
	for _, p := range removed {
		log.Printf("eski nusxa o'chirildi: %s", p)
	}
	return err
}
