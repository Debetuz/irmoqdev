package selfupdate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// HTTP qismi - dastur API'si (api/update.go) va Launcher (launcher/update.go) uchun umumiy. ErrWriter - chaqiruvchining
// xato formati.
type ErrWriter func(w http.ResponseWriter, err error)

// MaxUpload - yuklanadigan dastur fayli chegarasi.
const MaxUpload = 512 << 20

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// HandleGet - holat.
func (h *Host) HandleGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"available": true, "info": h.Info()})
}

// HandleCheck - kanaldagi manifest.
func (h *Host) HandleCheck(w http.ResponseWriter, r *http.Request, fail ErrWriter) {
	m, newer, err := h.Fetch(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"manifest": m, "newer": newer})
}

// HandleInstall - kanaldan yuklab o'rnatish.
func (h *Host) HandleInstall(w http.ResponseWriter, r *http.Request, fail ErrWriter) {
	m, newer, err := h.Fetch(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	if !newer {
		fail(w, fmt.Errorf("yangi versiya yo'q (kanalda %s, joriy %s)", m.Version, h.Cur.Version))
		return
	}
	if err := h.preflight(); err != nil {
		fail(w, err)
		return
	}
	file, err := h.Download(r.Context(), m)
	if err != nil {
		fail(w, err)
		return
	}
	defer os.Remove(file)
	if err := h.Install(m, file); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"installed": m.Version, "restarting": true})
}

// HandleUpload - multipart: file (.exe) va manifest (.update.json) - oflayn (flesh) o'rnatish.
func (h *Host) HandleUpload(w http.ResponseWriter, r *http.Request, fail ErrWriter) {
	if err := h.preflight(); err != nil {
		fail(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxUpload)
	mr, err := r.MultipartReader()
	if err != nil {
		fail(w, fmt.Errorf("multipart kutilgan (file va manifest): %w", err))
		return
	}
	var manifest []byte
	var tmp string
	defer func() {
		if tmp != "" {
			_ = os.Remove(tmp)
		}
	}()
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			fail(w, fmt.Errorf("fayl yuklanmadi: %w", err))
			return
		}
		switch part.FormName() {
		case "manifest":
			manifest, err = io.ReadAll(io.LimitReader(part, 1<<20))
		case "file":
			if tmp != "" {
				err = errors.New("bitta dastur fayli kutiladi")
				break
			}
			var f *os.File
			f, err = os.CreateTemp(filepath.Dir(h.Cur.Exe), ".irmoq-update-*.tmp")
			if err == nil {
				tmp = f.Name()
				_, err = io.Copy(f, part)
				if cerr := f.Close(); err == nil {
					err = cerr
				}
			}
		}
		part.Close()
		if err != nil {
			fail(w, fmt.Errorf("fayl yuklanmadi: %w", err))
			return
		}
	}
	if tmp == "" || manifest == nil {
		fail(w, errors.New("ikkala fayl kerak: dastur (.exe) va uning yangilanish tavsifi (.update.json)"))
		return
	}
	m, err := ParseManifest(manifest)
	if err != nil {
		fail(w, err)
		return
	}
	if err := h.Install(m, tmp); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"installed": m.Version, "restarting": true})
}

// preflight - yuklab olishdan oldin (katta fayl bekorga tushmasin): o'chirilgan rejim va band holat.
func (h *Host) preflight() error {
	if h.Disabled != "" {
		return errors.New(h.Disabled)
	}
	if h.Busy != nil {
		if msg := h.Busy(); msg != "" {
			return errors.New(msg)
		}
	}
	return nil
}
