package api

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Konfiguratsiya qatlami holati va yetkazuvchi yangilanishidagi ziddiyatlar (B64d, 2026-12-01).
//
// Qatlam fayli uch holatda bo'ladi:
//   - "new"      - qatlamning o'z fayli, asosda bunday yo'l yo'q;
//   - "changed"  - asos faylining o'zgartirilgan nusxasi, asos o'shandan beri o'zgarmagan;
//   - "conflict" - yetkazuvchi asosni o'zgartirgan (base_hash != hozirgi asos xeshi), asos faylni olib
//     tashlagan, yoki mijozning yangi fayli bilan bir xil yo'lda asosda fayl paydo bo'lgan.
//
// Ziddiyatda qatlam nusxasi baribir ishlaydi (mijozning o'zgarishi yo'qolmaydi), lekin yetkazuvchining shu
// fayldagi tuzatishlari ko'rinmaydi - administrator tanlaydi: "meniki" (nusxa qoladi, ziddiyat yopiladi)
// yoki "yetkazuvchiniki" (nusxa o'chiriladi, asos fayli ishlaydi).

// errNotLayerMode — qatlam endpoint'lari faqat bazadagi qatlam rejimida.
var errNotLayerMode = errors.New("bu amal faqat bazadagi konfiguratsiya qatlami rejimida (yig'ilgan dasturda) mavjud")

type layerFileJSON struct {
	Path      string    `json:"path"`
	Status    string    `json:"status"` // new | changed | conflict
	Reason    string    `json:"reason,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *Server) layerMode() (layerFiles, error) {
	sf, err := s.schemaFiles()
	if err != nil {
		return layerFiles{}, err
	}
	l, ok := sf.(layerFiles)
	if !ok {
		return layerFiles{}, errNotLayerMode
	}
	return l, nil
}

// layerStatus — bitta qatlam faylining holati asosga nisbatan.
func layerStatus(base fs.FS, f storage.ConfigLayerFile) (status, reason string) {
	data, err := fs.ReadFile(base, f.Path)
	switch {
	case err != nil && f.BaseHash == "":
		return "new", ""
	case err != nil:
		return "conflict", "vendor_removed"
	case f.BaseHash == "":
		return "conflict", "vendor_added"
	case contentHash(data) != f.BaseHash:
		return "conflict", "vendor_changed"
	default:
		return "changed", ""
	}
}

func (s *Server) layerSummary(ctx context.Context) ([]layerFileJSON, error) {
	l, err := s.layerMode()
	if err != nil {
		return nil, err
	}
	files, err := l.store.ConfigLayerFiles(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]layerFileJSON, 0, len(files))
	for _, f := range files {
		st, reason := layerStatus(l.base, f)
		out = append(out, layerFileJSON{Path: f.Path, Status: st, Reason: reason, UpdatedAt: f.UpdatedAt})
	}
	return out, nil
}

// layerConflicts — /metadata uchun ziddiyatlar soni (qatlam rejimi bo'lmasa 0).
func (s *Server) layerConflicts(ctx context.Context) int {
	list, err := s.layerSummary(ctx)
	if err != nil {
		return 0
	}
	n := 0
	for _, f := range list {
		if f.Status == "conflict" {
			n++
		}
	}
	return n
}

// GET /api/v1/configurator/layer — qatlamdagi fayllar va holati.
func (s *Server) handleLayerList(w http.ResponseWriter, r *http.Request) {
	list, err := s.layerSummary(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"locked": s.LayerLocked, "files": list})
}

// GET /api/v1/configurator/layer/diff?path= — joriy asos fayli va qatlam nusxasi orasidagi farq (asos -> qatlam).
// Qulflangan nashrda asos mazmuni ko'rsatilmaydi.
func (s *Server) handleLayerDiff(w http.ResponseWriter, r *http.Request) {
	l, err := s.layerMode()
	if err != nil {
		writeError(w, err)
		return
	}
	rel, err := resolveSchemaFile(r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, err)
		return
	}
	m, err := l.files()
	if err != nil {
		writeError(w, err)
		return
	}
	f, ok := m[rel]
	if !ok {
		writeError(w, fmt.Errorf("%w: qatlamda %s yo'q", storage.ErrNotFound, rel))
		return
	}
	status, reason := layerStatus(l.base, f)
	if l.locked {
		writeJSON(w, http.StatusOK, map[string]any{"path": rel, "status": status, "reason": reason})
		return
	}
	base, _ := fs.ReadFile(l.base, rel) // yo'q bo'lsa bo'sh: hammasi "qo'shilgan"
	writeJSON(w, http.StatusOK, map[string]any{"path": rel, "status": status, "reason": reason, "diff": lineDiff(base, f.Content)})
}

// POST /api/v1/configurator/layer/resolve {path, keep: "mine" | "vendor"} — ziddiyatni yopish.
//   - mine: nusxa qoladi, base_hash hozirgi asosga yangilanadi (asos yo'q bo'lsa - qatlamning o'z fayli);
//   - vendor: nusxa o'chiriladi (asos fayli ishlaydi; asos ham yo'q bo'lsa obyekt yo'qoladi).
//
// Natija sxemasi tekshiriladi; yuklanmasa o'zgarish qaytariladi. Kuchga kirishi - "▶".
func (s *Server) handleLayerResolve(w http.ResponseWriter, r *http.Request) {
	l, err := s.layerMode()
	if err != nil {
		writeError(w, err)
		return
	}
	var req struct {
		Path string `json:"path"`
		Keep string `json:"keep"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	rel, err := resolveSchemaFile(req.Path)
	if err != nil {
		writeError(w, err)
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	m, err := l.files()
	if err != nil {
		writeError(w, err)
		return
	}
	f, ok := m[rel]
	if !ok {
		writeError(w, fmt.Errorf("%w: qatlamda %s yo'q", storage.ErrNotFound, rel))
		return
	}
	ctx := r.Context()
	switch req.Keep {
	case "mine":
		upd := f
		upd.UpdatedAt = time.Time{}
		if data, err := fs.ReadFile(l.base, rel); err == nil {
			upd.BaseHash = contentHash(data)
		} else {
			upd.BaseHash = ""
		}
		if err := l.store.PutConfigLayerFile(ctx, upd); err != nil {
			writeError(w, err)
			return
		}
	case "vendor":
		delete(m, rel)
		if _, err := metadata.LoadFS(metadata.NewOverlayFS(l.base, layerMapFS(m)), "."); err != nil {
			writeError(w, fmt.Errorf("yetkazuvchi varianti bilan sxema yuklanmadi (heç narsa özgarmadi): %w", err))
			return
		}
		if err := l.store.DeleteConfigLayerFile(ctx, rel); err != nil {
			writeError(w, err)
			return
		}
	default:
		writeError(w, fmt.Errorf("keep: \"mine\" yoki \"vendor\" bo'lishi kerak"))
		return
	}
	status := "changed"
	if req.Keep == "vendor" {
		status = "removed"
	} else if upd, _ := l.files(); upd[rel].BaseHash == "" {
		status = "new"
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": rel, "status": status,
		"note": "Saqlandi. Kuchga kirishi uchun ▶ (qayta yuklash) bosing."})
}
