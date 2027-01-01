package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// O'chirish belgisi (1C: "пометка удаления", 2026-09-18).
//
// Belgi — JISMONIY o'chirish emas: yozuv `deleted=true` bilan qoladi, unga
// havola qilgan hujjatlar buzilmaydi, belgi istalgan vaqt olib tashlanadi.
// Ro'yxatlar standart holda belgilanganlarni qaytarmaydi
// (`?include_deleted=true` — hammasi). Belgilangan yozuvlarni bazadan
// butunlay olib tashlash (1C'dagi "Удаление помеченных объектов", havolalar
// tekshiruvi bilan) — hali qurilmagan.

// deletionMarkRequest — POST .../deletion-mark tanasi. `deleted` MAJBURIY
// (tana bo'sh yoki maydon yo'q bo'lsa — jimgina "true" deb taxmin qilinmaydi).
// Posted (hujjatda, ixtiyoriy) - ekrandagi holat: false berilgan, hujjat esa bu orada ötkazilgan bölsa, belgilaş uni
// bildirmay bekor qilmaydi (409 stale_state).
type deletionMarkRequest struct {
	Deleted *bool `json:"deleted"`
	Posted  *bool `json:"posted"`
}

func decodeDeletionMark(r *http.Request) (bool, error) {
	req, err := decodeMark(r)
	if err != nil {
		return false, err
	}
	return *req.Deleted, nil
}

func decodeMark(r *http.Request) (deletionMarkRequest, error) {
	var req deletionMarkRequest
	if err := decodeJSON(r, &req); err != nil {
		return req, err
	}
	if req.Deleted == nil {
		return req, fmt.Errorf("tana maydoni \"deleted\" (true yoki false) berilmagan")
	}
	return req, nil
}

// POST /api/v1/catalogs/{name}/{id}/deletion-mark {"deleted": true|false} —
// spravochnik elementini o'chirishga belgilash yoki belgini olib tashlash.
// Takroriy chaqiruv (belgi allaqachon shu holatda) — xato emas. Javob —
// yangilangan element (belgi va yangi version bilan).
func (s *Server) handleCatalogDeletionMark(w http.ResponseWriter, r *http.Request) {
	cat, err := s.lookupCatalog(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	id := r.PathValue("id")
	mark, err := decodeDeletionMark(r)
	if err != nil {
		writeError(w, err)
		return
	}

	table := postgres.CatalogTable(cat.Name)
	find := func() (storage.Record, error) {
		recs, err := s.Store.Find(r.Context(), storage.Query{
			Table: table,
			Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}},
		})
		if err != nil {
			return storage.Record{}, fmt.Errorf("catalog %q: o'qishda xato: %w", cat.Name, err)
		}
		if len(recs) == 0 {
			return storage.Record{}, fmt.Errorf("%w: catalog %q, id=%s", storage.ErrNotFound, cat.Name, id)
		}
		return recs[0], nil
	}

	cur, err := find()
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.rowCheck(r, metadata.PermCatalogs, cat.Name)(cur.Fields); err != nil { // belgi şu versiyaga qöyiladi
		writeError(w, err)
		return
	}
	if deleted, _ := cur.Fields["deleted"].(bool); deleted != mark {
		var msgs []string
		if mark {
			if msgs, err = s.catalogBeforeDelete(r, cat, id, cur.Fields); err != nil {
				writeError(w, err)
				return
			}
		}
		version, _ := cur.Fields["version"].(int64)
		action := map[bool]string{true: "mark", false: "unmark"}[mark]
		if err := s.updateCatalogRow(r.Context(), cat, id, action, map[string]any{"deleted": mark}, version, cur.Fields); err != nil {
			writeError(w, fmt.Errorf("catalog %q (%s): o'chirish belgisi: %w", cat.Name, id, err))
			return
		}
		addUserMessages(r.Context(), msgs)
		if cur, err = find(); err != nil {
			writeError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, maskMap(recordJSON(cur), s.hiddenFor(r, metadata.PermCatalogs, cat.Name)))
}

// POST /api/v1/documents/{name}/{id}/deletion-mark {"deleted": true|false} —
// document.SetDeletionMark ustidan yupqa qobiq. O'tkazilgan hujjat
// belgilanganda 1C'dagidek AVVAL o'tkazishdan chiqariladi (bitta
// tranzaksiyada); keyingi hujjat bloklasa — 409, hech narsa o'zgarmaydi.
func (s *Server) handleDocumentDeletionMark(w http.ResponseWriter, r *http.Request) {
	doc, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	id := r.PathValue("id")
	req, err := decodeMark(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.externalLocked(r.Context(), doc, id); err != nil { // K1: taşqi tizim tasdiqlagan hujjat
		writeError(w, err)
		return
	}
	ctx, release, err := s.gate.enter(noGateWait(r.Context())) // qayta ötkaziş paytida rad etiladi (postgate.go)
	if err != nil {
		writeError(w, err)
		return
	}
	defer release()
	r = r.WithContext(ctx)
	free, err := s.docs.use(id) // tahriri ketayotgan hujjatga tegilmaydi (docgate.go)
	if err != nil {
		writeError(w, err)
		return
	}
	defer free()
	// Ötkazilgan hujjatni belgilaş uni bekor qiladi: bekor qiliş huquqi kerak (postrights.go).
	ctx = document.WithUnpostCheck(document.WithSchema(r.Context(), s.reg()), func(fields map[string]any) error {
		if req.Posted != nil && !*req.Posted {
			return fmt.Errorf("hujjat bu orada ötkazilgan: %w", storage.ErrStaleState)
		}
		return principalOf(r).requireAction(doc, metadata.ActionUnpost, fields)
	})
	ctx = document.WithRowCheck(ctx, s.rowCheck(r, metadata.PermDocuments, doc.Name))
	// Navbatdagi qoralama ham: belgi keyin olinsa navbat uni qayta ötkazmaydi.
	ctx = document.WithUnpostTx(ctx, func(ctx context.Context, tx storage.Tx) error {
		return settleQueued(ctx, tx, docRef{Doc: doc.Name, ID: id})
	})
	ctx, past := withUnpostPast(ctx)
	ctx, done := s.withBefore(ctx, r, doc, id)
	if err := document.SetDeletionMark(ctx, s.Store, doc, id, *req.Deleted); err != nil {
		writeError(w, err)
		return
	}
	done()
	s.writeUnposted(w, r, *past)
}

// stateRequest — POST .../state tanasi. `state` MAJBURIY.
type stateRequest struct {
	State string `json:"state"`
}

// POST /api/v1/documents/{name}/{id}/state {"state": "approved"} — hujjat bosqichini (Document.States) o'zgartiradi.
// Marshrut (state_route, B71) bo'lsa o'tish va rol tekshiriladi. Javob: 200 {"from", "state", "changed", "off_route"}
// (off_route - warn rejimida marshrutdan tashqari o'tish yozildi).
func (s *Server) handleDocumentState(w http.ResponseWriter, r *http.Request) {
	doc, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	var req stateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	free, err := s.docs.use(r.PathValue("id")) // tahriri ketayotgan hujjatga tegilmaydi (docgate.go)
	if err != nil {
		writeError(w, err)
		return
	}
	defer free()
	if req.State == "" {
		writeError(w, fmt.Errorf("tana maydoni \"state\" berilmagan"))
		return
	}
	p := principalOf(r)
	ctx := document.WithRowCheck(r.Context(), s.rowCheck(r, metadata.PermDocuments, doc.Name))
	ch, err := document.SetStateWith(ctx, s.Store, doc, r.PathValue("id"), req.State, document.StateOpts{CanRoles: p.hasAnyRole})
	if err != nil {
		writeError(w, err)
		return
	}
	if ch.OffRoute {
		slog.Warn("bosqich marshrutdan tashqari o'zgartirildi", "document", doc.Name, "id", r.PathValue("id"), "from", ch.From, "to", ch.To, "user", principalName(r))
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": ch.From, "state": ch.To, "changed": ch.Changed, "off_route": ch.OffRoute, "version": ch.Version})
}

// hasAnyRole — foydalanuvchida ko'rsatilgan rollardan biri bormi; ochiq rejim (nil) va admin - har doim ha.
func (p *principal) hasAnyRole(roles []string) bool {
	if p == nil || p.Admin {
		return true
	}
	for _, want := range roles {
		for _, have := range p.Roles {
			if strings.EqualFold(want, have) {
				return true
			}
		}
	}
	return false
}
