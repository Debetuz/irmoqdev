package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Rasm maydoni va formatlangan matn (B69, 2026-12-01; OneBase "Поле-картинка (image)", "RichText-поле").
//
//	- {name: photo, type: string, format: image}       # tovar rasmi
//	- {name: note, type: string, format: richtext}     # qalin, kursiv, ro'yxat
//
// Rasm mazmuni `irmoq_attachments` jadvalida (egasi - imagesTable), maydonda faqat identifikator: zaxira nusxa,
// PostgreSQL'ga ko'chirish va bitta faylli dastur alohida papkasiz ishlaydi. Faqat PNG, JPEG, GIF, WebP (mazmun
// bo'yicha aniqlanadi; SVG yo'q - ichida skript bo'lishi mumkin), 5 MB gacha.

const (
	imagesTable  = "irmoq_images"
	maxImageSize = 5 << 20
)

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

var allowedImageTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

// POST /api/v1/images (tana - rasm fayli, X-File-Name sarlavhasi ixtiyoriy) -> {"id": "..."}. Huquq - imageUploadAllowed.
func (s *Server) handleImageUpload(w http.ResponseWriter, r *http.Request) {
	as, ok := s.Store.(storage.AttachmentStore)
	if !ok {
		writeError(w, fmt.Errorf("bu saqlash turi rasmlarni qo'llab-quvvatlamaydi"))
		return
	}
	if !s.imageUploadAllowed(principalOf(r)) {
		writeError(w, fmt.Errorf("%w: rasm yuklaş uçun rasm maydoni bor obyektni yoziş huquqi kerak", errForbidden))
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxImageSize))
	if err != nil {
		writeError(w, fmt.Errorf("rasm juda katta (ko'pi bilan %d MB) yoki o'qilmadi", maxImageSize>>20))
		return
	}
	ctype := http.DetectContentType(data)
	if !allowedImageTypes[ctype] {
		writeError(w, fmt.Errorf("faqat PNG, JPEG, GIF yoki WebP rasm (fayl turi: %s)", ctype))
		return
	}
	name := filepath.Base(strings.TrimSpace(r.Header.Get("X-File-Name")))
	if name == "." || name == "/" || name == "" {
		name = "image"
	}
	sum := sha256.Sum256(data)
	a := storage.Attachment{ID: uuid.Must(uuid.NewV7()).String(), Table: imagesTable, FileName: name, ContentType: ctype,
		Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:]), CreatedAt: time.Now(), CreatedBy: principalOf(r).accountKey()}
	if err := as.AddAttachment(r.Context(), a, data); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": a.ID})
}

// GET /api/v1/images/{id} — rasm (faqat rasm maydonlari uchun yuklanganlari; boshqa ilova fayllar bu yo'l bilan berilmaydi).
// Huquq - rasm turgan yozuv va maydonniki (image_access.go).
func (s *Server) handleImageGet(w http.ResponseWriter, r *http.Request) {
	as, ok := s.Store.(storage.AttachmentStore)
	id := metadata.CanonicalUUID(r.PathValue("id"))
	// Huquq istalgan payt özgaradi: brauzer rasmni saqlaydi, lekin har safar serverdan söraydi (özgarmagan bölsa 304, tanasiz).
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("Vary", "Authorization, Cookie")
	if !ok || !uuidRe.MatchString(id) {
		writeError(w, fmt.Errorf("%w: rasm %s", storage.ErrNotFound, id))
		return
	}
	a, data, err := as.GetAttachment(r.Context(), id)
	if err == nil && (a.Table != imagesTable || !allowedImageTypes[a.ContentType]) {
		err = fmt.Errorf("%w: rasm %s", storage.ErrNotFound, id)
	}
	if err == nil {
		var allowed bool
		if allowed, err = s.imageAllowed(r, a); err == nil && !allowed { // yöq rasm bilan bir xil javob
			err = fmt.Errorf("%w: rasm %s", storage.ErrNotFound, id)
		}
	}
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", a.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("ETag", `"`+a.SHA256+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}

// Formatlangan matn: faqat ruxsat etilgan teglar (atributlarsiz; havola - faqat http/https/mailto href bilan).
// Boshqa teglar olib tashlanadi (ichidagi matn qoladi), script/style - mazmuni bilan. UI ham chizishda xuddi shu
// ro'yxat bo'yicha DOM quradi (innerHTML ishlatmaydi) - ikki qatlam himoya.
var (
	richAllowed  = map[string]bool{"b": true, "strong": true, "i": true, "em": true, "u": true, "p": true, "br": true, "ul": true, "ol": true, "li": true, "h3": true, "h4": true, "a": true, "div": true}
	richTagRe    = regexp.MustCompile(`(?s)<!--.*?-->|<(/?)([a-zA-Z][a-zA-Z0-9]*)([^<>]*)>`)
	richDropRe   = regexp.MustCompile(`(?is)<(script|style|iframe|object|embed|template)\b.*?</(script|style|iframe|object|embed|template)\s*>`)
	richHrefRe   = regexp.MustCompile(`(?i)\bhref\s*=\s*("([^"]*)"|'([^']*)'|([^\s>]+))`)
	richSafeHref = regexp.MustCompile(`(?i)^(https?://|mailto:)`)
)

func sanitizeRichText(in string) string {
	in = richDropRe.ReplaceAllString(in, "")
	var b strings.Builder
	last := 0
	for _, m := range richTagRe.FindAllStringSubmatchIndex(in, -1) {
		b.WriteString(escapeRichText(in[last:m[0]]))
		last = m[1]
		if m[4] < 0 { // izoh
			continue
		}
		closing := m[3] > m[2]
		tag := strings.ToLower(in[m[4]:m[5]])
		if !richAllowed[tag] {
			continue
		}
		if closing {
			if tag != "br" {
				b.WriteString("</" + tag + ">")
			}
			continue
		}
		if tag == "a" {
			href := ""
			if hm := richHrefRe.FindStringSubmatch(in[m[6]:m[7]]); hm != nil {
				href = html.UnescapeString(hm[2] + hm[3] + hm[4])
			}
			if !richSafeHref.MatchString(strings.TrimSpace(href)) {
				b.WriteString("<a>")
				continue
			}
			b.WriteString(`<a href="` + html.EscapeString(strings.TrimSpace(href)) + `">`)
			continue
		}
		b.WriteString("<" + tag + ">")
	}
	b.WriteString(escapeRichText(in[last:]))
	return strings.TrimSpace(b.String())
}

// escapeRichText — teg bo'lmagan matnda yolg'iz < va > belgilarini xavfsiz ko'rinishga (mavjud &..; qoldiriladi).
func escapeRichText(s string) string {
	return strings.NewReplacer("<", "&lt;", ">", "&gt;").Replace(s)
}
