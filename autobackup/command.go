package autobackup

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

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
	return os.WriteFile(AuthFile(backupPath), data, 0o600)
}

// restoreAuth - zaxira yonidagi foydalanuvçilar faylini baza yoniga qaytaradi (joriysi .before-restore nomiga suriladi).
func restoreAuth(backupPath, dbPath string) error {
	data, err := os.ReadFile(AuthFile(backupPath))
	dst := AuthFile(dbPath)
	if errors.Is(err, os.ErrNotExist) {
		if _, err := os.Stat(dst); err != nil {
			log.Printf("DIQQAT: nusxa yonida foydalanuvchilar fayli yo'q (%s). Bazaga parolsiz kirilmasligi uchun foydalanuvchilarni tekshiring", AuthFile(backupPath))
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("zaxiradagi foydalanuvchilar fayli o'qilmadi: %w", err)
	}
	if _, err := os.Stat(dst); err == nil {
		if err := os.Rename(dst, dst+".before-restore-"+time.Now().Format(sqlite.BackupStamp)); err != nil {
			return err
		}
	}
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		return err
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
		moved, err := sqlite.RestoreMarked(ctx, restoreFrom, dbPath, time.Now())
		if err != nil {
			return err
		}
		if moved != "" {
			log.Printf("eski baza saqlandi: %s", moved)
		}
		if err := restoreAuth(restoreFrom, dbPath); err != nil {
			return err
		}
		log.Printf("baza tiklandi: %s <- %s", dbPath, restoreFrom)
		return nil
	}
	path, removed, err := sqlite.BackupAndRotate(ctx, dbPath, backupTo, keep, time.Now())
	if err != nil {
		return err
	}
	log.Printf("zaxira nusxa tayyor: %s", path)
	if err := backupAuth(auth, path); err != nil {
		return err
	}
	for _, r := range removed {
		log.Printf("eski nusxa o'chirildi: %s", r)
		_ = os.Remove(AuthFile(r)) // nusxa bilan birga uning foydalanuvçilar fayli ham
	}
	return nil
}
