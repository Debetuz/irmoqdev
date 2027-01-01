package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Hujjatlarni davr va tur böyiça ötkaziş (0.59; 1C «Проведение документов»): qoralamalar bitta sana tartibida, hamma tur
// birga ötadi - kirim sotuvdan oldin. Fon işi: sahifa yopilsa ham davom etadi, hujjatlar orasida bekor qilinadi. Har
// hujjat odatdagi yöl bilan (postStoredCtx: qoldiq, davr, kelişuv, taşqi tizim), biri ötmasa qolganlari davom etadi.
// Faqat administrator. Ötkazilganlarni qayta ötkaziş bu yerda yöq: u ketma-ketlikni tiklaş sahifasida (api/repost.go,
// `all`, `to`), çunki bekor qiliş tartibi va qoldiq çegarasi kerak.

const bulkPostFailMax = 200 // natijada sababi bilan qaytadigan hujjatlar

type bulkPostRequest struct {
	From      string   `json:"from"` // YYYY-MM-DD yoki RFC3339; böş - boşidan
	To        string   `json:"to"`   // YYYY-MM-DD (kun oxirigaça) yoki RFC3339; böş - oxirigaça
	Documents []string `json:"documents"`
	DryRun    bool     `json:"dry_run"` // faqat sanaş: tur -> qoralamalar soni (documents böş - hammasi)
}

type bulkPostItem struct {
	doc    *metadata.DocumentDef
	id     string
	number any
	date   time.Time
}

func bulkPostRange(req bulkPostRequest) ([]storage.Condition, error) {
	conds := []storage.Condition{{Column: "posted", Op: storage.OpEq, Value: false}, {Column: "deleted", Op: storage.OpEq, Value: false}}
	var from time.Time
	if req.From != "" {
		var err error
		if from, err = time.Parse(time.RFC3339Nano, req.From); err != nil {
			if from, err = time.Parse("2006-01-02", req.From); err != nil {
				return nil, fmt.Errorf("\"from\" YYYY-MM-DD yoki RFC3339 bölişi kerak: %w", err)
			}
		}
		conds = append(conds, storage.Condition{Column: metadata.DocumentDateColumn, Op: storage.OpGte, Value: from})
	}
	to, err := parseRepostTo(req.To, from)
	if err != nil {
		return nil, err
	}
	if to != nil {
		conds = append(conds, storage.Condition{Column: metadata.DocumentDateColumn, Op: storage.OpLte, Value: *to})
	}
	return conds, nil
}

// POST /api/v1/bulk-post {from?, to?, documents, dry_run?} — faqat admin. dry_run: 200 {documents: [{name, drafts}]};
// aks holda 202 {job} (holat - GET /api/v1/background/{id}, `result`: posted, skipped, failed, failed_list).
func (s *Server) handleBulkPost(w http.ResponseWriter, r *http.Request) {
	var req bulkPostRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	conds, err := bulkPostRange(req)
	if err != nil {
		writeError(w, err)
		return
	}
	reg := s.reg()
	names := slices.Compact(slices.Sorted(slices.Values(req.Documents)))
	if len(names) == 0 {
		if !req.DryRun {
			writeError(w, fmt.Errorf("\"documents\" - kamida bitta hujjat turi kerak"))
			return
		}
		for _, n := range sortedDocNames(reg) {
			if reg.Documents[n].Postable {
				names = append(names, n)
			}
		}
	}
	for _, n := range names {
		if d := reg.Documents[n]; d == nil || !d.Postable {
			writeError(w, fmt.Errorf("\"documents\": Document.%s yöq yoki harakat yozmaydi", n))
			return
		}
	}
	if req.DryRun {
		out := make([]map[string]any, 0, len(names))
		for _, n := range names {
			c, err := s.Store.Count(r.Context(), storage.Query{Table: postgres.DocumentTable(n), Where: conds})
			if err != nil {
				writeError(w, err)
				return
			}
			out = append(out, map[string]any{"name": n, "drafts": c})
		}
		writeJSON(w, http.StatusOK, map[string]any{"documents": out})
		return
	}
	if s.RepostRunning() {
		writeError(w, errRepostRunning)
		return
	}
	j, err := s.startBgJob(r, "bulk_post", "", func(ctx context.Context, j *bgJob) (map[string]any, error) {
		return s.bulkPost(r.Clone(ctx), j, reg, names, conds)
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": j.ID})
}

// bulkPost - fon işi: natija bekor qilinganda ham qaytadi (şu paytgaça ötganlari).
func (s *Server) bulkPost(r *http.Request, j *bgJob, reg *metadata.SchemaRegistry, names []string, conds []storage.Condition) (map[string]any, error) {
	ctx := r.Context()
	var items []bulkPostItem
	for _, n := range names {
		recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.DocumentTable(n), Where: conds})
		if err != nil {
			return nil, err
		}
		for _, rec := range recs {
			at, _ := rec.Fields[metadata.DocumentDateColumn].(time.Time)
			items = append(items, bulkPostItem{doc: reg.Documents[n], id: rec.ID, number: rec.Fields["number"], date: at})
		}
	}
	sort.Slice(items, func(a, b int) bool {
		if !items[a].date.Equal(items[b].date) {
			return items[a].date.Before(items[b].date)
		}
		return items[a].id < items[b].id
	})

	queued, err := s.queuedIDs(ctx) // bularni töxtagan navbat ötkazadi
	if err != nil {
		return nil, err
	}

	posted, skipped, failed := 0, 0, 0
	list := []map[string]any{}
	touched := map[string]*metadata.DocumentDef{}
	defer func() {
		for _, d := range touched {
			s.publishChange("document", d.Name, "", "post", "")
			s.publishPosting(d, "")
		}
	}()
	result := func() map[string]any {
		return map[string]any{"posted": posted, "skipped": skipped, "failed": failed, "failed_list": list, "total": len(items)}
	}
	user := principalName(r)
	el, hasLog := s.Store.(storage.EventLog)
	for i, it := range items {
		if ctx.Err() != nil {
			return result(), ctx.Err()
		}
		j.progress(int64(i), int64(len(items)), "")
		// Boşlangan hujjat oxirigaça boradi: bekor qiliş faqat hujjatlar orasida.
		err := errRepostStopped
		ictx, row := withActedRow(context.WithoutCancel(ctx))
		if queued[it.id] == nil {
			err = s.bulkPostOne(r.WithContext(ictx), user, it)
		}
		switch {
		case err == nil:
			posted++
			touched[it.doc.Name] = it.doc
			if hasLog {
				s.appendEventQuiet(ictx, el, storage.ObjectEvent{Kind: "document", Object: it.doc.Name, ObjectID: it.id, Action: "post", User: user, Detail: it.date.Format(time.RFC3339),
					Scope: s.scopeOf(metadata.PermDocuments, it.doc.Name, row.fields)})
			}
		case errors.Is(err, posting.ErrAlreadyPosted), errors.Is(err, posting.ErrMarkedForDeletion), errors.Is(err, storage.ErrNotFound):
			skipped++ // iş davomida boşqa odam ötkazgan, belgilagan
		default:
			if status, _ := classify(err); status >= http.StatusInternalServerError {
				return result(), err
			}
			failed++
			if len(list) < bulkPostFailMax {
				c := s.errorCause(ctx, nil, err) // natija faqat administratorga
				f := map[string]any{"doc": it.doc.Name, "id": it.id, "number": it.number, "period": it.date, "error": c.Error, "code": c.Code}
				if c.Detail != "" {
					f["detail"] = c.Detail
				}
				if c.Info != nil {
					f["info"] = c.Info
				}
				list = append(list, f)
			}
		}
	}
	return result(), nil
}

func (s *Server) bulkPostOne(r *http.Request, user string, it bulkPostItem) error {
	// Hujjatdan OLDIN: uni band qilib qayta ötkaziş tugaşini kutsa, öşa hujjatni kutayotgan almaşuv bilan qotib qoladi.
	ctx, release, err := s.gate.enter(r.Context())
	if err != nil {
		return err
	}
	defer release()
	r = r.WithContext(ctx)
	free, err := s.docs.use(it.id)
	if err != nil {
		return err
	}
	defer free()
	if it.doc.PostQuestion != "" { // savolga javob beradigan odam yöq: bunday hujjatni öz formasidan ötkazişadi
		header, sections, err := s.fetchDocument(r.Context(), it.doc, it.id)
		if err != nil {
			return err
		}
		if err := checkComplete(r.Context(), it.doc, header.Fields, sections); err != nil {
			return err
		}
		if err := s.postQuestion(r, it.doc, it.id, false, header.Fields, sections); err != nil {
			return err
		}
	}
	_, err = s.postStoredCtx(r.Context(), user, it.doc, it.id)
	return err
}
