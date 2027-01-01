package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Ilova fayllar (B29, 2026-12-01; 1C "Присоединенные файлы"): ma'lumotnoma elementi, hujjat va topshiriqqa
// fayl biriktirish. Marshrutlar obyektning o'z yo'lida - ruxsat (o'qish / yozish) va qator cheklovi (RLS)
// obyektnikidek, alohida qoidasiz:
//
//	GET    /api/v1/{catalogs|documents|tasks}/{name}/{id}/attachments          - ro'yxat
//	POST   /api/v1/{catalogs|documents|tasks}/{name}/{id}/attachments          - yuklash (multipart, "file")
//	GET    /api/v1/{catalogs|documents|tasks}/{name}/{id}/attachments/{aid}    - yuklab olish
//	DELETE /api/v1/{catalogs|documents|tasks}/{name}/{id}/attachments/{aid}    - o'chirish
//
// Fayl hajmi <= maxAttachmentSize. Yuklab olishda brauzer faylni sahifa sifatida bajarmaydi: rasm va PDF
// (xavfsiz turlar ro'yxati) ichida ko'rsatilishi mumkin (?inline=1), qolgani faqat yuklab olinadi;
// har doim nosniff va qat'iy CSP.

const maxAttachmentSize = 20 << 20 // 20 MB

var errAttachmentTooLarge = errors.New("fayl juda katta (20 MB gacha)")

// attachmentOwner - marshrutdan egasi jadvali va obyekt id'si; obyekt mavjudligi tekshiriladi.
func (s *Server) attachmentOwner(r *http.Request) (table, id string, err error) {
	reg := s.reg()
	name, id := r.PathValue("name"), r.PathValue("id")
	kind := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/api/v1/"), "/", 2)[0]
	switch kind {
	case "catalogs":
		c, ok := reg.Catalog(name)
		if !ok {
			return "", "", fmt.Errorf("%w: catalog %q", storage.ErrNotFound, name)
		}
		table = postgres.CatalogTable(c.Name)
	case "documents":
		d, ok := reg.Document(name)
		if !ok {
			return "", "", fmt.Errorf("%w: document %q", storage.ErrNotFound, name)
		}
		table = postgres.DocumentTable(d.Name)
	case "tasks":
		tk, ok := reg.Tasks[name]
		if !ok {
			return "", "", fmt.Errorf("%w: task %q", storage.ErrNotFound, name)
		}
		table = postgres.TaskTable(tk.Name)
	default:
		return "", "", fmt.Errorf("%w: %s", storage.ErrNotFound, kind)
	}
	recs, err := s.Store.Find(r.Context(), storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}, Limit: 1})
	if err != nil {
		return "", "", err
	}
	if len(recs) == 0 {
		return "", "", fmt.Errorf("%w: %s %s", storage.ErrNotFound, name, id)
	}
	return table, id, nil
}

func (s *Server) attachmentStore() (storage.AttachmentStore, error) {
	as, ok := s.Store.(storage.AttachmentStore)
	if !ok {
		return nil, fmt.Errorf("ilova fayllar bu saqlash rejimida qo'llab-quvvatlanmaydi")
	}
	return as, nil
}

func (s *Server) handleAttachmentList(w http.ResponseWriter, r *http.Request) {
	as, err := s.attachmentStore()
	if err != nil {
		writeError(w, err)
		return
	}
	table, id, err := s.attachmentOwner(r)
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := as.ListAttachments(r.Context(), table, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// attachmentGuard - hujjat faylini özgartiriş qoidasi (loyiha qarori, 2027-01-02): fayl buxgalteriya hujjatining asosi, şuning
// uçun ötkazilgan hujjatdan fayl öçirilmaydi (administrator ham - avval ötkaziş bekor qilinadi), qöşiş esa oçiq: skaner
// nusxasi odatda keyin keladi. Yopilgan davrda ikkalasi ham yopiq. done yoziş tugagunça hujjatni ushlab turadi: öçirişda
// yolg'iz, aks holda tekşiruv bilan öçiriş orasida hujjat ötkazilib qolişi mumkin. Boşqa obyektlarda çeklov yöq.
func (s *Server) attachmentGuard(r *http.Request, del bool) (done func(), err error) {
	if !strings.HasPrefix(r.URL.Path, "/api/v1/documents/") {
		return func() {}, nil
	}
	doc, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		return nil, err
	}
	ctx, id := r.Context(), r.PathValue("id")
	if del {
		if err := s.externalLocked(ctx, doc, id); err != nil {
			return nil, err
		}
		done, err = s.docs.edit(id)
	} else {
		done, err = s.docs.use(id)
	}
	if err != nil {
		return nil, err
	}
	if err = s.attachmentAllowed(ctx, doc, id, del); err != nil {
		done()
		return nil, err
	}
	return done, nil
}

func (s *Server) attachmentAllowed(ctx context.Context, doc *metadata.DocumentDef, id string, del bool) error {
	if err := s.gate.blocked(id); err != nil { // qayta ötkaziş uni vaqtinça bekor qilgan, bu qoralama emas
		return err
	}
	header, err := s.fetchHeader(ctx, doc, id)
	if err != nil {
		return err
	}
	if posted, _ := header.Fields["posted"].(bool); posted && del {
		return fmt.Errorf("%w: ötkazilgan hujjatning fayli öçirilmaydi, avval ötkazişni bekor qiling", document.ErrAlreadyPosted)
	}
	if d := docDateOf(header.Fields); !d.IsZero() {
		return storage.CheckPeriodLock(ctx, s.Store, d)
	}
	return nil
}

// attachmentEvent - fayl qöşilgani va öçirilgani obyekt tarixiga yoziladi: kim, qaçon, qaysi fayl (mazmun belgisi bilan -
// bir xil nomli boşqa fayl bilan almaştirilgani ham körinadi).
func (s *Server) attachmentEvent(r *http.Request, a storage.Attachment, action string) {
	kind := map[string]string{"catalogs": "catalog", "documents": "document"}[strings.SplitN(strings.TrimPrefix(r.URL.Path, "/api/v1/"), "/", 2)[0]]
	el, ok := s.Store.(storage.EventLog)
	if !ok || kind == "" { // vazifalarda tarix yöq
		return
	}
	s.appendEventQuiet(r.Context(), el, storage.ObjectEvent{Kind: kind, Object: r.PathValue("name"), ObjectID: a.ObjectID, Action: action,
		User: storage.AuditUser(r.Context()), Detail: fmt.Sprintf("%s (sha256 %.12s)", a.FileName, a.SHA256)})
}

// cleanFileName - yo'lsiz, boshqaruv belgilarisiz, 200 belgigacha nom.
func cleanFileName(n string) string {
	n = strings.ReplaceAll(n, "\\", "/")
	n = path.Base(n)
	n = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, n)
	n = strings.TrimSpace(n)
	if rs := []rune(n); len(rs) > 200 {
		n = string(rs[:200])
	}
	if n == "" || n == "." || n == ".." {
		n = "fayl"
	}
	return n
}

func (s *Server) handleAttachmentUpload(w http.ResponseWriter, r *http.Request) {
	as, err := s.attachmentStore()
	if err != nil {
		writeError(w, err)
		return
	}
	table, id, err := s.attachmentOwner(r)
	if err != nil {
		writeError(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAttachmentSize+1<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, fmt.Errorf("multipart/form-data kutilgan (\"file\" maydoni): %w", err))
		return
	}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			writeError(w, fmt.Errorf("\"file\" maydoni berilmagan"))
			return
		}
		if err != nil {
			writeError(w, fmt.Errorf("so'rov tanasi: %w", err))
			return
		}
		if part.FormName() != "file" {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(part, maxAttachmentSize+1))
		if err != nil {
			writeError(w, fmt.Errorf("fayl o'qilmadi: %w", err))
			return
		}
		if len(data) > maxAttachmentSize {
			writeJSON(w, http.StatusRequestEntityTooLarge, errorBody{Error: errAttachmentTooLarge.Error(), Code: "result_too_large"})
			return
		}
		ct := part.Header.Get("Content-Type")
		if mt, _, err := mime.ParseMediaType(ct); err != nil || mt == "" {
			ct = "application/octet-stream"
		} else {
			ct = mt
		}
		aid, _ := uuid.NewV7()
		sum := sha256.Sum256(data)
		a := storage.Attachment{ID: aid.String(), Table: table, ObjectID: id, FileName: cleanFileName(part.FileName()), ContentType: ct,
			Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:]), CreatedAt: time.Now().UTC()}
		if p := principalOf(r); p != nil {
			a.CreatedBy = p.Name
		}
		done, err := s.attachmentGuard(r, false) // tana öqilgandan keyin: sekin yuklaş hujjatni band qilib turmaydi
		if err != nil {
			writeError(w, err)
			return
		}
		defer done()
		if err := as.AddAttachment(r.Context(), a, data); err != nil {
			writeError(w, err)
			return
		}
		s.attachmentEvent(r, a, "file_add")
		writeJSON(w, http.StatusCreated, a)
		return
	}
}

// ownAttachment - aid shu obyektga tegishli bo'lsa (boshqa obyekt yo'li orqali o'qishning oldi olinadi).
func (s *Server) ownAttachment(w http.ResponseWriter, r *http.Request) (storage.AttachmentStore, storage.Attachment, []byte, bool) {
	as, err := s.attachmentStore()
	if err != nil {
		writeError(w, err)
		return nil, storage.Attachment{}, nil, false
	}
	table, id, err := s.attachmentOwner(r)
	if err != nil {
		writeError(w, err)
		return nil, storage.Attachment{}, nil, false
	}
	a, data, err := as.GetAttachment(r.Context(), r.PathValue("aid"))
	if err == nil && (a.Table != table || a.ObjectID != id) {
		err = fmt.Errorf("%w: fayl %s", storage.ErrNotFound, r.PathValue("aid"))
	}
	if err != nil {
		writeError(w, err)
		return nil, storage.Attachment{}, nil, false
	}
	return as, a, data, true
}

// inlineSafe - brauzerda ichida ko'rsatish xavfsiz turlar (skript bajarmaydi).
var inlineSafe = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true, "application/pdf": true}

func (s *Server) handleAttachmentGet(w http.ResponseWriter, r *http.Request) {
	_, a, data, ok := s.ownAttachment(w, r)
	if !ok {
		return
	}
	disp := "attachment"
	ct := a.ContentType
	if r.URL.Query().Get("inline") == "1" && inlineSafe[ct] {
		disp = "inline"
	} else if !inlineSafe[ct] {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Length", fmt.Sprint(len(data)))
	w.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename*=UTF-8''%s", disp, url.PathEscape(a.FileName)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; sandbox")
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(data)
}

func (s *Server) handleAttachmentDelete(w http.ResponseWriter, r *http.Request) {
	as, a, _, ok := s.ownAttachment(w, r)
	if !ok {
		return
	}
	done, err := s.attachmentGuard(r, true)
	if err != nil {
		writeError(w, err)
		return
	}
	defer done()
	if err := as.DeleteAttachment(r.Context(), a.ID); err != nil {
		writeError(w, err)
		return
	}
	s.attachmentEvent(r, a, "file_delete")
	writeJSON(w, http.StatusNoContent, nil)
}
