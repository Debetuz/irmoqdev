package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Debetuz/irmoqdev/autobackup"
	"github.com/Debetuz/irmoqdev/internal/s3put"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Zaxirani tekshirish va S3 (2026-12-07, B77). Faqat admin.
//
//	POST /api/v1/backups/verify   {"file": "<nom>"} - nusxani vaqtinchalik joyga tiklab to'liq tekshirish
//	POST /api/v1/backups/upload   {"file": "<nom>"} - nusxani S3 ga qo'lda yuklash
//	GET  /api/v1/backups/s3       S3 sozlamasi (maxfiy kalit qaytarilmaydi)
//	PUT  /api/v1/backups/s3       sozlamani saqlash (secret_key bo'sh - eskisi qoladi; "${env:NOM}" ham mumkin)
//	DELETE /api/v1/backups/s3     sozlamani o'chirish
//	POST /api/v1/backups/s3/test  ulanishni tekshirish (kichik sinov obyekti yoziladi)
//
// Har avtomatik zaxiradan keyin: tekshiruv, muvaffaqiyatli bo'lsa - S3 ga yuklash (sozlangan bo'lsa).

const settingBackupS3 = "backup_s3"

var errS3NotConfigured = errors.New("S3 sozlanmagan (Сервис -> Резервные копии -> S3)")

func (s *Server) s3Config(ctx context.Context) (s3put.Config, bool, error) {
	var c s3put.Config
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		return c, false, nil
	}
	raw, found, err := ss.Setting(ctx, settingBackupS3)
	if err != nil || !found || raw == "" {
		return c, false, err
	}
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return c, false, fmt.Errorf("S3 sozlamasi buzilgan: %w", err)
	}
	return c, true, nil
}

// resolved - ${env:NOM} qiymatlari bilan.
func s3Resolved(c s3put.Config) s3put.Config {
	c.AccessKey, c.SecretKey = envValue(c.AccessKey), envValue(c.SecretKey)
	return c
}

// WireBackupChecks - avtomatik zaxiraga tiklash tekshiruvi, S3 yuklash va jonli ogohlantirişni ulaydi (Backups o'rnatilgandan keyin).
func (s *Server) WireBackupChecks() {
	if s.Backups == nil {
		return
	}
	s.Backups.Done = s.publishBackup
	s.Backups.Verify = s.verifyBackup
	s.Backups.Upload = func(ctx context.Context, path string) (string, error) {
		c, ok, err := s.s3Config(ctx)
		if err != nil || !ok {
			return "", err
		}
		return s.s3Upload(ctx, c, path)
	}
}

func (s *Server) s3Upload(ctx context.Context, c s3put.Config, path string) (string, error) {
	c = s3Resolved(c)
	// Avval foydalanuvçilar fayli, keyin baza: yuklaş örtada uzilsa S3 da parolsiz oçiladigan baza qolmasin (O144).
	auth := autobackup.AuthFile(path)
	users, err := os.ReadFile(auth)
	if err == nil {
		err = s3put.PutBytes(ctx, s.S3HTTP, c, c.Key(filepath.Base(auth)), users)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("foydalanuvçilar fayli: %w", err)
	}
	key := c.Key(filepath.Base(path))
	if err := s3put.PutFile(ctx, s.S3HTTP, c, key, path); err != nil {
		return "", err
	}
	return "s3://" + c.Bucket + "/" + key, nil
}

func (s *Server) verifyBackup(ctx context.Context, path string) (string, error) {
	if s.Backend == "postgres" || filepath.Ext(path) == ".dump" {
		return autobackup.VerifyPGDump(ctx, path)
	}
	rep, err := sqlite.VerifyRestore(ctx, path, s.reg())
	if err != nil {
		return "", err
	}
	// Hisobot JSON ko'rinishida: interfeys uni foydalanuvchi tilida chizadi (app.js verifyText).
	data, _ := json.Marshal(rep)
	return string(data), nil
}

type backupFileReq struct {
	File string `json:"file"`
}

func (s *Server) backupFile(r *http.Request) (string, error) {
	if s.Backups == nil {
		return "", errBackupsOff
	}
	var req backupFileReq
	if err := decodeJSON(r, &req); err != nil {
		return "", err
	}
	return s.Backups.FilePath(req.File)
}

func (s *Server) handleBackupVerify(w http.ResponseWriter, r *http.Request) {
	path, err := s.backupFile(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if s.Backend == "postgres" || filepath.Ext(path) == ".dump" {
		msg, err := autobackup.VerifyPGDump(r.Context(), path)
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "file": filepath.Base(path), "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "file": filepath.Base(path), "summary": msg})
		return
	}
	rep, _ := sqlite.VerifyRestore(r.Context(), path, s.reg())
	writeJSON(w, http.StatusOK, map[string]any{"ok": rep.OK, "file": rep.File, "summary": rep.Summary(), "report": rep})
}

func (s *Server) handleBackupUpload(w http.ResponseWriter, r *http.Request) {
	path, err := s.backupFile(r)
	if err != nil {
		writeError(w, err)
		return
	}
	c, ok, err := s.s3Config(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	if !ok {
		writeError(w, errS3NotConfigured)
		return
	}
	target, err := s.s3Upload(r.Context(), c, path)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"uploaded": target})
}

func s3Public(c s3put.Config, ok bool) map[string]any {
	if !ok {
		return map[string]any{"configured": false}
	}
	return map[string]any{"configured": true, "endpoint": c.Endpoint, "region": c.Region, "bucket": c.Bucket, "prefix": c.Prefix,
		"access_key": c.AccessKey, "path_style": c.PathStyle, "secret_set": c.SecretKey != ""}
}

func (s *Server) handleBackupS3Get(w http.ResponseWriter, r *http.Request) {
	c, ok, err := s.s3Config(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s3Public(c, ok))
}

func (s *Server) handleBackupS3Put(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		writeError(w, errors.New("bu saqlash tizimida sozlamalar yo'q"))
		return
	}
	var c s3put.Config
	if err := decodeJSON(r, &c); err != nil {
		writeError(w, err)
		return
	}
	if c.SecretKey == "" {
		if old, found, _ := s.s3Config(r.Context()); found {
			c.SecretKey = old.SecretKey
		}
	}
	if err := c.Validate(); err != nil {
		writeError(w, err)
		return
	}
	raw, _ := json.Marshal(c)
	if err := ss.SetSetting(r.Context(), settingBackupS3, string(raw)); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s3Public(c, true))
}

func (s *Server) handleBackupS3Delete(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		writeError(w, errors.New("bu saqlash tizimida sozlamalar yo'q"))
		return
	}
	if err := ss.SetSetting(r.Context(), settingBackupS3, ""); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s3Public(s3put.Config{}, false))
}

func (s *Server) handleBackupS3Test(w http.ResponseWriter, r *http.Request) {
	c, ok, err := s.s3Config(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	if !ok {
		writeError(w, errS3NotConfigured)
		return
	}
	c = s3Resolved(c)
	key := c.Key("irmoq-test.txt")
	if err := s3put.PutBytes(r.Context(), s.S3HTTP, c, key, []byte("IRMOQ S3 test "+time.Now().UTC().Format(time.RFC3339)+"\n")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "object": "s3://" + c.Bucket + "/" + key})
}
