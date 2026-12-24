// Package autobackup — avtomatik zaxira nusxa (2026-12-01; OneBase auto-backup, Plans/28):
// `kind: app` -> `backup:` sozlamasi bo'yicha fon ishi, "hozir zaxiralash" va fayllar ro'yxati.
// Zaxiraning o'zi (SQLite VACUUM INTO, PostgreSQL pg_dump) — Do funksiyasida (chaqiruvchi beradi).
package autobackup

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Runner — bitta baza uchun zaxira jadvali.
type Runner struct {
	Dir      string        // zaxiralar papkasi
	Prefix   string        // fayl nomi: Prefix + sqlite.BackupStamp + Ext (ro'yxat va rotatsiya faqat shunday fayllarni oladi)
	Ext      string        // ".db" yoki ".dump"
	Every    time.Duration // oraliq
	KeepLast int           // eng yangi N ta qoladi (0 — o'chirilmaydi)
	// Do — bitta zaxira: dir papkaga yozadi, yaratilgan fayl yo'lini qaytaradi.
	Do func(ctx context.Context, dir string, now time.Time) (string, error)
	// Verify - ixtiyoriy (B77): yangi nusxani tiklab tekshiradi, qisqa natija qaytaradi. Xato bo'lsa nusxa
	// o'chirilmaydi, lekin S3 ga yuklanmaydi va holatda ko'rinadi.
	Verify func(ctx context.Context, path string) (string, error)
	// Upload - ixtiyoriy (B77): nusxani ofisdan tashqariga (S3) yuklaydi; "" va nil - sozlanmagan (o'tkaziladi).
	Upload func(ctx context.Context, path string) (string, error)

	mu      sync.Mutex
	verAt   time.Time
	verMsg  string
	verErr  string
	upAt    time.Time
	upMsg   string
	upErr   string
	running bool
	lastAt  time.Time
	lastErr string
	lastOut string
	nextAt  time.Time
}

// File — zaxira fayli.
type File struct {
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

// Status — holat (API uchun).
type Status struct {
	Dir       string    `json:"dir"`
	Every     string    `json:"every"`
	KeepLast  int       `json:"keep_last"`
	LastAt    time.Time `json:"last_at,omitempty"`
	LastError string    `json:"last_error,omitempty"`
	LastFile  string    `json:"last_file,omitempty"`
	NextAt    time.Time `json:"next_at,omitempty"`
	Files     []File    `json:"files"`
	// B77: oxirgi tiklash tekshiruvi va S3 ga yuklash.
	VerifyEnabled bool      `json:"verify_enabled"`
	VerifiedAt    time.Time `json:"verified_at,omitempty"`
	Verified      string    `json:"verified,omitempty"`
	VerifyError   string    `json:"verify_error,omitempty"`
	UploadedAt    time.Time `json:"uploaded_at,omitempty"`
	Uploaded      string    `json:"uploaded,omitempty"`
	UploadError   string    `json:"upload_error,omitempty"`
}

// Files — papkadagi zaxiralar, eng yangisi birinchi.
func (r *Runner) Files() ([]File, error) {
	ents, err := os.ReadDir(r.Dir)
	if os.IsNotExist(err) {
		return []File{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []File{}
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !sqlite.IsBackupName(n, r.Prefix, r.Ext) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, File{Name: n, Size: info.Size(), Modified: info.ModTime()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Modified.After(out[j].Modified) })
	return out, nil
}

// Now — darhol zaxira (bir vaqtda ikkitasi ishlamaydi), so'ng rotatsiya.
func (r *Runner) Now(ctx context.Context) (string, error) {
	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		return "", fmt.Errorf("zaxira allaqachon bajarilmoqda")
	}
	r.running = true
	r.mu.Unlock()

	if err := os.MkdirAll(r.Dir, 0o755); err != nil {
		r.finish("", err)
		return "", err
	}
	path, err := r.Do(ctx, r.Dir, time.Now())
	if err == nil {
		err = r.rotate()
	}
	r.finish(path, err)
	if err == nil {
		r.afterBackup(ctx, path)
	}
	return path, err
}

// afterBackup - tekshiruv, so'ng (muvaffaqiyatli bo'lsa) S3 ga yuklash. Xatolar holatda va jurnalda.
func (r *Runner) afterBackup(ctx context.Context, path string) {
	if r.Verify != nil {
		msg, err := r.Verify(ctx, path)
		r.mu.Lock()
		r.verAt, r.verMsg, r.verErr = time.Now(), filepath.Base(path)+": "+msg, ""
		if err != nil {
			r.verMsg, r.verErr = filepath.Base(path), err.Error()
		}
		r.mu.Unlock()
		if err != nil {
			log.Printf("autobackup: tiklash tekshiruvi XATO (%s): %v", filepath.Base(path), err)
			return
		}
	}
	if r.Upload != nil {
		target, err := r.Upload(ctx, path)
		if err == nil && target == "" {
			return // S3 sozlanmagan
		}
		r.mu.Lock()
		r.upAt, r.upMsg, r.upErr = time.Now(), target, ""
		if err != nil {
			r.upMsg, r.upErr = filepath.Base(path), err.Error()
		}
		r.mu.Unlock()
		if err != nil {
			log.Printf("autobackup: S3 ga yuklash XATO (%s): %v", filepath.Base(path), err)
		} else {
			log.Printf("autobackup: S3 ga yuklandi: %s", target)
		}
	}
}

// FilePath - papkadagi zaxira fayl yo'li (faqat shu Runner nusxalari; yo'l qochishi yo'q).
func (r *Runner) FilePath(name string) (string, error) {
	if name == "" || filepath.Base(name) != name || !sqlite.IsBackupName(name, r.Prefix, r.Ext) {
		return "", fmt.Errorf("zaxira fayli nomi noto'g'ri: %q", name)
	}
	p := filepath.Join(r.Dir, name)
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("zaxira fayli topilmadi: %s", name)
	}
	return p, nil
}

func (r *Runner) finish(path string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.running = false
	r.lastAt = time.Now()
	r.nextAt = r.lastAt.Add(r.Every)
	r.lastOut = filepath.Base(path)
	r.lastErr = ""
	if err != nil {
		r.lastErr = err.Error()
	}
}

func (r *Runner) rotate() error {
	if r.KeepLast <= 0 {
		return nil
	}
	files, err := r.Files()
	if err != nil {
		return err
	}
	for _, f := range files[min(len(files), r.KeepLast):] {
		if err := os.Remove(filepath.Join(r.Dir, f.Name)); err != nil {
			return fmt.Errorf("eski zaxirani o'chirib bo'lmadi: %w", err)
		}
	}
	return nil
}

// Status — joriy holat va fayllar.
func (r *Runner) Status() (Status, error) {
	files, err := r.Files()
	r.mu.Lock()
	defer r.mu.Unlock()
	return Status{Dir: r.Dir, Every: shortDuration(r.Every), KeepLast: r.KeepLast, LastAt: r.lastAt, LastError: r.lastErr,
		LastFile: r.lastOut, NextAt: r.nextAt, Files: files, VerifyEnabled: r.Verify != nil,
		VerifiedAt: r.verAt, Verified: r.verMsg, VerifyError: r.verErr, UploadedAt: r.upAt, Uploaded: r.upMsg, UploadError: r.upErr}, err
}

// Start — fon ishi: eng yangi zaxira Every'dan eski bo'lsa (yoki yo'q bo'lsa) firstDelay'dan keyin,
// aks holda muddati kelganda; keyin har Every'da. ctx bekor qilinganda to'xtaydi.
func (r *Runner) Start(ctx context.Context, firstDelay time.Duration) {
	go func() {
		wait := firstDelay
		if files, err := r.Files(); err == nil && len(files) > 0 {
			if due := time.Until(files[0].Modified.Add(r.Every)); due > wait {
				wait = due
			}
		}
		for {
			r.mu.Lock()
			r.nextAt = time.Now().Add(wait)
			r.mu.Unlock()
			t := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
			}
			// Oraliqda qo'lda zaxira olingan bo'lsa — eng yangi fayldan Every o'tguncha kutamiz.
			if files, err := r.Files(); err == nil && len(files) > 0 {
				if due := time.Until(files[0].Modified.Add(r.Every)); due > time.Minute {
					wait = due
					continue
				}
			}
			if path, err := r.Now(ctx); err != nil {
				log.Printf("autobackup: XATO: %v", err)
			} else {
				log.Printf("autobackup: zaxira nusxa yaratildi: %s", path)
			}
			wait = r.Every
		}
	}()
}

// shortDuration — "24h0m0s" -> "24h", "1h30m0s" -> "1h30m".
func shortDuration(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}
