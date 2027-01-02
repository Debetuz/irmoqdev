package api

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Işlatilmagan rasmlar (O167). Forma saqlanmay yopilsa yoki rasm almaştirilsa, yuklangan mazmun bazada qoladi. Ularni dastur özi
// öçirmaydi: administrator "Belgilanganlarni öçiriş" sahifasida sonini va hajmini körib, tugmani özi bosadi.
//
//	GET  /api/v1/trash/images        -> {"count": 12, "size": 33345678}
//	POST /api/v1/trash/images/delete -> {"deleted": 12, "size": 33345678}
//
// Işlatilmagan - bir kundan oldin yuklangan va bazaning heç bir joyida (tarix versiyalari ham) idʼsi uçramagan rasm. Faqat admin
// (authz: röyxatda yöq marşrut).

const unusedImageAge = 24 * time.Hour // forma oçiq turgan, hali saqlanmagan bölişi mumkin

func (s *Server) unusedImages(r *http.Request) ([]storage.Attachment, int64, error) {
	u, ok := s.Store.(storage.UnusedAttachments)
	if !ok {
		return nil, 0, fmt.Errorf("bu saqlash turi rasmlarni qo'llab-quvvatlamaydi")
	}
	list, err := u.UnusedAttachments(r.Context(), imagesTable, time.Now().Add(-unusedImageAge))
	if err != nil {
		return nil, 0, err
	}
	var size int64
	for _, a := range list {
		size += a.Size
	}
	return list, size, nil
}

func (s *Server) handleUnusedImages(w http.ResponseWriter, r *http.Request) {
	list, size, err := s.unusedImages(r)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(list), "size": size})
}

// handleUnusedImagesDelete - röyxat şu yerda qayta hisoblanadi: sahifa oçilganidan beri rasm yozuvga qöyilgan bölişi mumkin.
func (s *Server) handleUnusedImagesDelete(w http.ResponseWriter, r *http.Request) {
	list, _, err := s.unusedImages(r)
	if err != nil {
		writeError(w, err)
		return
	}
	as := s.Store.(storage.AttachmentStore)
	var n int
	var size int64
	for _, a := range list {
		if err := as.DeleteAttachment(r.Context(), a.ID); err != nil {
			if errors.Is(err, storage.ErrNotFound) { // boşqa administrator öçirib bölgan
				continue
			}
			writeError(w, err)
			return
		}
		n, size = n+1, size+a.Size
	}
	if n > 0 {
		slog.Info("işlatilmagan rasmlar öçirildi", "count", n, "size", size, "user", storage.AuditUser(r.Context()))
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": n, "size": size})
}
