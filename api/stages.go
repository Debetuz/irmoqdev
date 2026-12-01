package api

import (
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// "Qayerda qotib qoldi" (B71, OneBase "Этапы — где застряло"): hujjat turi bo'yicha har bosqichda nechta hujjat
// turibdi, qanchasi muddatidan (state_route.deadline_days) ortiq va qanchasi marshrutdan tashqari o'tgan.
//
//	GET /api/v1/documents/{name}/stages   (hujjatni o'qish ruxsati va qator cheklovi bilan)
//
// Bosqichga kirgan vaqt - oxirgi bosqich o'zgarishi (irmoq_events); o'zgarish bo'lmagan hujjatda - yaratilgan vaqt.
// O'chirishga belgilanganlar hisobga kirmaydi. Ro'yxatda (items) faqat muddati o'tgan va marshrutdan tashqari
// hujjatlar, eng uzoq turgani birinchi.

const stagesMaxDocs = 100000

type stageSummary struct {
	State        string `json:"state"`
	Count        int    `json:"count"`
	Overdue      int    `json:"overdue"`
	DeadlineDays int    `json:"deadline_days,omitempty"`
}

type stageItem struct {
	ID       string    `json:"id"`
	Number   string    `json:"number,omitempty"`
	State    string    `json:"state"`
	Since    time.Time `json:"since"`
	Days     int       `json:"days"`
	Overdue  bool      `json:"overdue"`
	OffRoute bool      `json:"off_route"`
}

func (s *Server) handleDocumentStages(w http.ResponseWriter, r *http.Request) {
	doc, err := s.lookupDocument(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	if len(doc.States) == 0 {
		writeError(w, fmt.Errorf("%s hujjatida bosqichlar (states) e'lon qilinmagan", doc.Name))
		return
	}
	conds, deny, err := principalOf(r).scope(metadata.PermDocuments, s.canonicalName(metadata.PermDocuments, doc.Name), metadata.ActionRead).conditions()
	if err != nil {
		writeRowForbidden(w, err)
		return
	}
	now := time.Now().UTC()
	if s.Now != nil {
		now = s.Now().UTC()
	}
	summary := make([]stageSummary, len(doc.States))
	idx := map[string]int{}
	for i, st := range doc.States {
		summary[i] = stageSummary{State: st}
		if doc.StateRoute != nil {
			summary[i].DeadlineDays = doc.StateRoute.DeadlineDays[st]
		}
		idx[st] = i
	}
	out := map[string]any{"document": doc.Name, "now": now, "stages": summary, "off_route": 0, "items": []stageItem{}}
	if deny {
		writeJSON(w, http.StatusOK, out)
		return
	}
	q := storage.Query{Table: postgres.DocumentTable(doc.Name), Where: append([]storage.Condition{{Column: "deleted", Op: storage.OpEq, Value: false}}, conds...),
		Limit: stagesMaxDocs + 1}
	rows, err := s.Store.Find(r.Context(), q)
	if err != nil {
		writeError(w, err)
		return
	}
	if len(rows) > stagesMaxDocs {
		writeError(w, fmt.Errorf("%s: hujjatlar juda ko'p (%d dan ortiq) - hisobot qurilmadi", doc.Name, stagesMaxDocs))
		return
	}
	marks := map[string]storage.StateMark{}
	if mr, ok := s.Store.(storage.StateMarksReader); ok {
		if marks, err = mr.LatestStateMarks(r.Context(), doc.Name); err != nil {
			writeError(w, err)
			return
		}
	}
	var items []stageItem
	offRoute := 0
	for _, rec := range rows {
		st, _ := rec.Fields["state"].(string)
		if st == "" {
			st = doc.States[0]
		}
		i, ok := idx[st]
		if !ok {
			continue
		}
		since, _ := rec.Fields["created_at"].(time.Time)
		m, hasMark := marks[rec.ID]
		if hasMark {
			since = m.At
		}
		days := int(now.Sub(since).Hours() / 24)
		it := stageItem{ID: rec.ID, State: st, Since: since.UTC(), Days: days, OffRoute: hasMark && m.OffRoute}
		if n, ok := rec.Fields["number"].(string); ok {
			it.Number = n
		}
		if dl := summary[i].DeadlineDays; dl > 0 && now.Sub(since) > time.Duration(dl)*24*time.Hour {
			it.Overdue = true
			summary[i].Overdue++
		}
		summary[i].Count++
		if it.OffRoute {
			offRoute++
		}
		if it.Overdue || it.OffRoute {
			items = append(items, it)
		}
	}
	sort.SliceStable(items, func(a, b int) bool { return items[a].Since.Before(items[b].Since) })
	if len(items) > 200 {
		items = items[:200]
	}
	if items != nil {
		out["items"] = items
	}
	out["off_route"] = offRoute
	writeJSON(w, http.StatusOK, out)
}
