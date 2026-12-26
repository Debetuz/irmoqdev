package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/storage"
)

// Hisobotni fonda eksport qiliş (B75, 2026-12-12; OneBase "Фоновые выгрузки отчётов", "Мои выгрузки"):
// POST /api/v1/reports/{name}/export?<filtrlar, _group, _totals, _pivot, columns, lang> -> 202 {"job": id}.
// Hisobot fon işi sifatida Excel (.xlsx) ga yiğiladi (oddiy Excel eksporti bilan bir xil yo'l - serveReportXLSX),
// tayyor fayl XOTIRADA saqlanadi: GET /api/v1/background/{id}/file (egasi yoki admin). Ro'yxat - umumiy fon işlari
// (kind "export"). Fayl exportKeep vaqt saqlanadi, jarayon qayta işga tuşsa yo'qoladi (eksportni qayta boşlaş oson).

const (
	exportKeep    = 24 * time.Hour
	exportMaxSize = 100 << 20
)

var errExportNotReady = errors.New("fayl tayyor emas yoki muddati ötgan")

func (s *Server) handleReportExport(w http.ResponseWriter, r *http.Request) {
	rep, err := s.lookupReport(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(r.Context()))
	now := time.Now()
	j := &bgJob{ID: uuid.NewString(), Kind: "export", Object: rep.Name, User: storage.AuditUser(r.Context()), State: "running", Stage: "run",
		Started: now, Updated: now, cancel: cancel}
	if pr := principalOf(r); pr != nil {
		j.User = pr.Name
	}
	s.bgJobs.pruneFiles(now)
	if err := s.bgJobs.add(j); err != nil {
		cancel()
		writeError(w, err)
		return
	}
	q := r.URL.Query()
	q.Set("format", "xlsx")
	lang := q.Get("lang")
	if lang == "" {
		lang = s.DefaultLang
	}
	r2 := r.Clone(ctx)
	r2.Method = http.MethodGet
	r2.URL.RawQuery = q.Encode()
	r2.Body = http.NoBody
	go func() {
		defer cancel()
		rec := httptest.NewRecorder()
		var perr error
		func() {
			defer func() {
				if v := recover(); v != nil {
					perr = fmt.Errorf("ichki xato: %v", v)
				}
			}()
			s.serveReportXLSX(rec, r2)
		}()
		j.mu.Lock()
		fin := time.Now()
		j.Finished, j.Updated = &fin, fin
		switch {
		case perr != nil:
			j.State, j.Error, j.cause = "failed", perr.Error(), &errorCause{Code: "internal"}
		case ctx.Err() != nil:
			j.State, j.Error = "canceled", "bekor qilindi"
		case rec.Code != http.StatusOK:
			var eb errorBody
			if json.Unmarshal(rec.Body.Bytes(), &eb) == nil && eb.Error != "" {
				j.State, j.Error, j.cause = "failed", eb.Error, &errorCause{Code: eb.Code, Detail: eb.Detail, Info: eb.Info}
			} else {
				j.State, j.Error = "failed", fmt.Sprintf("HTTP %d", rec.Code)
			}
		case rec.Body.Len() > exportMaxSize:
			j.State, j.Error, j.cause = "failed", fmt.Sprintf("fayl juda katta (%d MB dan ortiq) - filtr bering", exportMaxSize>>20), &errorCause{Code: "result_too_large"}
		default:
			j.State = "done"
			j.file = rec.Body.Bytes()
			j.fileName = pickSyn(rep.Synonyms, lang, rep.Name) + ".xlsx"
			j.fileType = rec.Header().Get("Content-Type")
			j.Result = map[string]any{"file": j.fileName, "size": len(j.file)}
		}
		snap := map[string]any{"id": j.ID, "kind": j.Kind, "object": j.Object, "state": j.State}
		owner := j.User
		j.mu.Unlock()
		s.live.publish(liveEvent{Type: "job", Data: snap, filter: func(pp *principal) bool {
			return pp == nil || owner == "" || strings.EqualFold(pp.Name, owner)
		}})
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"job": j.ID})
}

// GET /api/v1/background/{id}/file - tayyor eksport fayli (egasi yoki admin).
func (s *Server) handleBgJobFile(w http.ResponseWriter, r *http.Request) {
	j := s.bgJobs.get(r.PathValue("id"))
	if j == nil || !bgJobVisible(principalOf(r), j) {
		writeError(w, fmt.Errorf("%w: fon işi", storage.ErrNotFound))
		return
	}
	j.mu.Lock()
	data, name, ctype := j.file, j.fileName, j.fileType
	j.mu.Unlock()
	if data == nil {
		writeError(w, fmt.Errorf("%w: %v", storage.ErrNotFound, errExportNotReady))
		return
	}
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

// pruneFiles - muddati ötgan eksport fayllarini xotiradan olib taşlaydi (iş yozuvi qoladi).
func (st *bgJobStore) pruneFiles(now time.Time) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, j := range st.jobs {
		j.mu.Lock()
		if j.file != nil && j.Finished != nil && now.Sub(*j.Finished) > exportKeep {
			j.file = nil
			j.Result = map[string]any{"file": j.fileName, "expired": true}
		}
		j.mu.Unlock()
	}
}
