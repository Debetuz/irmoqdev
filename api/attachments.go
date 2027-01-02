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

var (
	errAttachmentTooLarge = errors.New("fayl juda katta (20 MB gacha)")
	errNoAttachments      = errors.New("ilova fayllar bu saqlash rejimida qo'llab-quvvatlanmaydi")
)

// fileOwner - fayl egasi: marşrutdagi maʼlumotnoma elementi, hujjat yoki topşiriq.
type fileOwner struct {
	table, id     string
	group, object string                // ruxsat guruhi va sxemadagi aniq nom
	doc           *metadata.DocumentDef // nil - hujjat emas
}

func (s *Server) attachmentOwner(r *http.Request) (fileOwner, error) {
	reg := s.reg()
	name := r.PathValue("name")
	o := fileOwner{id: r.PathValue("id")}
	o.group = strings.SplitN(strings.TrimPrefix(r.URL.Path, "/api/v1/"), "/", 2)[0]
	switch o.group {
	case metadata.PermCatalogs:
		if c, ok := reg.Catalog(name); ok {
			o.object, o.table = c.Name, postgres.CatalogTable(c.Name)
		}
	case metadata.PermDocuments:
		if d, ok := reg.Document(name); ok {
			o.object, o.table, o.doc = d.Name, postgres.DocumentTable(d.Name), d
		}
	case metadata.PermTasks:
		if tk, ok := reg.Tasks[name]; ok {
			o.object, o.table = tk.Name, postgres.TaskTable(tk.Name)
		}
	}
	if o.table == "" {
		return o, fmt.Errorf("%w: %s %q", storage.ErrNotFound, o.group, name)
	}
	return o, nil
}

// ownerRow - egasining qatori; yöq yoki foydalanuvçi doirasidan taşqarida bölsa ErrNotFound. withAuth uni oldinroq öqigan,
// orada yozuv boşqa hududga ötgan bölişi mumkin. Şuning uçun öqişda bu tekşiruv fayllar öqilgandan KEYIN turadi, yozişda esa
// yozadigan tranzaksiya içida.
func (s *Server) ownerRow(r *http.Request, rd interface {
	Find(ctx context.Context, q storage.Query) ([]storage.Record, error)
}, o fileOwner) (map[string]any, error) {
	recs, err := rd.Find(r.Context(), storage.Query{Table: o.table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: o.id}}, Limit: 1})
	if err != nil {
		return nil, err
	}
	if len(recs) == 0 {
		return nil, fmt.Errorf("%w: %s %s", storage.ErrNotFound, o.object, o.id)
	}
	return recs[0].Fields, s.rowCheck(r, o.group, o.object)(recs[0].Fields)
}

func (s *Server) attachmentStore() (storage.AttachmentStore, error) {
	as, ok := s.Store.(storage.AttachmentStore)
	if !ok {
		return nil, errNoAttachments
	}
	return as, nil
}

func (s *Server) handleAttachmentList(w http.ResponseWriter, r *http.Request) {
	as, err := s.attachmentStore()
	if err != nil {
		writeError(w, err)
		return
	}
	o, err := s.attachmentOwner(r)
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := as.ListAttachments(r.Context(), o.table, o.id)
	if err == nil {
		_, err = s.ownerRow(r, s.Store, o)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// changeAttachment - faylni qöşadi yoki öçiradi (del). Egasining qatori yopiladi va qoida şundan keyin, yozadigan
// tranzaksiyaning özida tekşiriladi; kim, qaçon, qaysi fayl ekani ham şu tranzaksiyada tarixga tuşadi (mazmun belgisi bilan:
// bir xil nomli boşqa fayl bilan almaştirilgani ham körinadi). Avval qoida oldin, hodisa esa keyin alohida edi: orada davr
// yopilsa ham fayl öçar, hodisasi yozilmasa heç kim bilmasdi (O224).
func (s *Server) changeAttachment(r *http.Request, as storage.AttachmentStore, o fileOwner, a storage.Attachment, del bool, write func(tx storage.AttachmentTx) error) error {
	ctx := r.Context()
	if o.doc != nil {
		// Qayta ötkaziş va almaşuv hujjatni vaqtinça bekor qilib turadi: u qoralama emas. Boşqa serverniki - attachmentAllowed.
		if err := s.gate.blocked(o.id); err != nil {
			return err
		}
		hold := s.docs.use
		if del {
			hold = s.docs.edit
		}
		done, err := hold(o.id)
		if err != nil {
			return err
		}
		defer done()
	}
	if err := as.EnsureAttachments(ctx); err != nil {
		return err
	}
	if err := s.prepareEvents(ctx); err != nil {
		return err
	}
	if _, _, err := storage.LockDate(ctx, s.Store); err != nil { // sozlamalar jadvali ham tranzaksiyadan oldin
		return err
	}
	tx, err := s.Store.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	at, ok := tx.(storage.AttachmentTx)
	if !ok {
		return errNoAttachments
	}
	rd, err := storage.ReaderOf(tx)
	if err != nil {
		return err
	}
	if l, ok := tx.(storage.RowLocker); ok {
		if err := l.LockRow(ctx, o.table, o.id); err != nil {
			return err
		}
	}
	if err := storage.GuardSettings(ctx, tx, false); err != nil {
		return err
	}
	row, err := s.ownerRow(r, rd, o)
	if err != nil {
		return err
	}
	if o.doc != nil {
		if err := attachmentAllowed(ctx, tx, o, row, del); err != nil {
			return err
		}
	}
	if err := write(at); err != nil {
		return err
	}
	action := "file_add"
	if del {
		action = "file_delete"
	}
	kind := map[string]string{metadata.PermCatalogs: "catalog", metadata.PermDocuments: "document", metadata.PermTasks: "task"}[o.group]
	if kind != "task" { // topşiriqda tarix yöq
		if err := eventInTx(ctx, tx, storage.ObjectEvent{Kind: kind, Object: o.object, ObjectID: o.id, Action: action, User: storage.AuditUser(ctx),
			Detail: fmt.Sprintf("%s (sha256 %.12s)", a.FileName, a.SHA256), Scope: s.scopeOf(o.group, o.object, row)}); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.publishChange(kind, o.object, o.id, "files", clientOf(r)) // boşqa oynadagi fayllar röyxati
	return nil
}

// attachmentAllowed - hujjat faylini özgartiriş qoidasi (loyiha qarori, 2027-01-02): fayl buxgalteriya hujjatining asosi, şuning
// uçun ötkazilgan hujjatdan fayl öçirilmaydi (administrator ham - avval ötkaziş bekor qilinadi), qöşiş esa oçiq: skaner
// nusxasi odatda keyin keladi. Yopilgan davrda ikkalasi ham yopiq. Boşqa obyektlarda çeklov yöq.
func attachmentAllowed(ctx context.Context, tx storage.Tx, o fileOwner, row map[string]any, del bool) error {
	if del {
		if pe := o.doc.PostExternal; pe != nil && pe.Lock && pe.Done(row) {
			return fmt.Errorf("%w: xatoni qaytariş hujjati bilan tuzating", errExternalLocked)
		}
		if row["posted"] == true {
			return fmt.Errorf("%w: ötkazilgan hujjatning fayli öçirilmaydi, avval ötkazişni bekor qiling", document.ErrAlreadyPosted)
		}
		if ss, ok := tx.(storage.SettingsStore); ok { // özi ötkazilmagan, lekin ötkazilişi kerak: töxtagan navbat yoki uzilgan almaşuv
			q, err := readRepostQueue(ctx, ss)
			if err != nil {
				return err
			}
			if q.waiting(o.id) != nil {
				return errRepostStopped
			}
			if v, _, err := ss.Setting(ctx, unpostedKey(o.doc.Name, o.id)); err != nil {
				return err
			} else if v != "" {
				return errDocBusy
			}
		}
	}
	if d := docDateOf(row); !d.IsZero() {
		return storage.CheckPeriodLock(ctx, tx, d)
	}
	return nil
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
	o, err := s.attachmentOwner(r)
	if err == nil {
		_, err = s.ownerRow(r, s.Store, o) // yöq obyektga 20 MB öqilmaydi
	}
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
		a := storage.Attachment{ID: aid.String(), Table: o.table, ObjectID: o.id, FileName: cleanFileName(part.FileName()), ContentType: ct,
			Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:]), CreatedAt: time.Now().UTC()}
		if p := principalOf(r); p != nil {
			a.CreatedBy = p.Name
		}
		// Tana öqilib bölgan: sekin yuklaş hujjatni va bazani band qilib turmaydi.
		if err := s.changeAttachment(r, as, o, a, false, func(tx storage.AttachmentTx) error { return tx.AddAttachment(r.Context(), a, data) }); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, a)
		return
	}
}

// ownAttachment - aid shu obyektga tegishli bo'lsa (boshqa obyekt yo'li orqali o'qishning oldi olinadi).
func (s *Server) ownAttachment(r *http.Request) (as storage.AttachmentStore, o fileOwner, a storage.Attachment, data []byte, err error) {
	if as, err = s.attachmentStore(); err != nil {
		return as, o, a, nil, err
	}
	if o, err = s.attachmentOwner(r); err != nil {
		return as, o, a, nil, err
	}
	if a, data, err = as.GetAttachment(r.Context(), r.PathValue("aid")); err != nil {
		return as, o, a, nil, err
	}
	if a.Table != o.table || a.ObjectID != o.id {
		return as, o, a, nil, fmt.Errorf("%w: fayl %s", storage.ErrNotFound, r.PathValue("aid"))
	}
	_, err = s.ownerRow(r, s.Store, o)
	return as, o, a, data, err
}

// inlineSafe - brauzerda ichida ko'rsatish xavfsiz turlar (skript bajarmaydi).
var inlineSafe = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true, "application/pdf": true}

func (s *Server) handleAttachmentGet(w http.ResponseWriter, r *http.Request) {
	_, _, a, data, err := s.ownAttachment(r)
	if err != nil {
		writeError(w, err)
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
	as, o, a, _, err := s.ownAttachment(r)
	if err == nil {
		err = s.changeAttachment(r, as, o, a, true, func(tx storage.AttachmentTx) error { return tx.DeleteAttachment(r.Context(), a.ID) })
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}
