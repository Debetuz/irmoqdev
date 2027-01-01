package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/storage"
)

// "Синхронизировать всё" (2026-12-07): bitta ulanish bo'yicha hamma narsa bir bosishda (faqat administrator).
//
//	GET  /api/v1/onec/sources/{name}/sync-plan  -> {catalogs: [...], documents: [{document, object}]}
//	POST /api/v1/onec/sources/{name}/sync-all   {from, to, defaults: {"Doc/Object" | "Doc": {maydon: qiymat}}, post?, dry_run?}
//	                                            -> 202 {job}
//	GET  /api/v1/onec/sync-all/{job}            -> holat va hisobot (jarayon davomida ham)
//
// Tartib: 1) shu ulanishga `onec:` e'lon qilingan barcha ma'lumotnomalar bog'liqlik tartibida (3-bosqich, bitta
// tranzaksiyada); 2) `based_on: onec` (`key` bilan) e'lon qilingan har hujjat manbasi - 5-bosqichdagi
// onecDocSync bilan (har hujjat o'z tranzaksiyasida, 500 talik bo'laklar bilan oxirigacha). Ish fon rejimida:
// brauzer yopilsa ham davom etadi, holat xotirada (oxirgi onecJobsKeep ta ish). Haqiqiy ishga tushirish
// 5-bosqichdagi qulf (onecBulk) bilan - bir vaqtda bitta.

const onecJobsKeep = 10

type onecAllDocReport struct {
	Document    string           `json:"document"`
	Object      string           `json:"object"`
	Read        int              `json:"read"`
	New         int              `json:"new"`
	Existing    int              `json:"existing"`
	Ready       int              `json:"ready"`
	Created     int              `json:"created"`
	Posted      int              `json:"posted"`
	ErrorsCount int              `json:"errors_count"`
	Errors      []onecDocSyncErr `json:"errors"`
	NotPosted   int              `json:"not_posted"`  // yaratildi, lekin o'tkazilmadi
	PostErrors  []onecDocSyncDoc `json:"post_errors"` // ulardan birinchilari, sababi bilan
	Missing     map[string]int   `json:"missing_fields"`
	ConstDefs   map[string]any   `json:"constant_defaults"`
	Elements    map[string]int   `json:"create_elements,omitempty"`
	ElementsErr string           `json:"elements_error,omitempty"`
	Error       string           `json:"error,omitempty"` // butun manba bajarilmadi (ulanish, huquq ...)
}

type onecAllJob struct {
	mu        sync.Mutex
	ID        string              `json:"job"`
	Source    string              `json:"source"`
	DryRun    bool                `json:"dry_run"`
	Post      bool                `json:"post"`
	From      string              `json:"from"`
	To        string              `json:"to"`
	State     string              `json:"state"` // running | done | failed
	Stage     string              `json:"stage"` // catalogs | documents | done
	Step      int                 `json:"step"`  // tugagan qadamlar (ma'lumotnomalar - 1 qadam, har hujjat manbasi - 1 qadam)
	Steps     int                 `json:"steps"`
	Current   string              `json:"current"`
	CurDone   int                 `json:"current_done"`
	CurTotal  int                 `json:"current_total"`
	Catalogs  []onecSyncReport    `json:"catalogs"`
	Documents []*onecAllDocReport `json:"documents"`
	Error     string              `json:"error,omitempty"`
	Started   time.Time           `json:"started"`
	Finished  *time.Time          `json:"finished,omitempty"`
}

func (j *onecAllJob) update(fn func()) {
	j.mu.Lock()
	defer j.mu.Unlock()
	fn()
}

type onecJobStore struct {
	mu    sync.Mutex
	jobs  map[string]*onecAllJob
	order []string
}

func (st *onecJobStore) add(j *onecAllJob) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.jobs == nil {
		st.jobs = map[string]*onecAllJob{}
	}
	st.jobs[j.ID] = j
	st.order = append(st.order, j.ID)
	for len(st.order) > onecJobsKeep {
		delete(st.jobs, st.order[0])
		st.order = st.order[1:]
	}
}

func (st *onecJobStore) get(id string) *onecAllJob {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.jobs[id]
}

type onecPlanDoc struct {
	Document string `json:"document"`
	Object   string `json:"object"`
}

// onecPlan - ulanish bo'yicha ma'lumotnomalar (bog'liqlik tartibida) va hujjat manbalari (nom bo'yicha).
func (s *Server) onecPlan(source string) ([]string, []onecPlanDoc) {
	reg := s.reg()
	var cats []string
	for _, c := range reg.Catalogs {
		if c.OneC != nil && c.OneC.Source == source {
			cats = append(cats, c.Name)
		}
	}
	sort.Strings(cats)
	order := s.onecOrder(cats)
	var docs []onecPlanDoc
	names := make([]string, 0, len(reg.Documents))
	for n := range reg.Documents {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		d := reg.Documents[n]
		for _, b := range d.BasedOn {
			if b.OneC != nil && b.OneC.Source == source && b.OneC.Key != "" {
				docs = append(docs, onecPlanDoc{Document: d.Name, Object: b.OneC.Object})
			}
		}
	}
	return order, docs
}

func (s *Server) handleOneCSyncPlan(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if s.reg().OneCSource(name) == nil {
		writeError(w, fmt.Errorf("%w: %q ulanishi app.yaml onec_sources da e'lon qilinmagan", storage.ErrNotFound, name))
		return
	}
	cats, docs := s.onecPlan(name)
	writeJSON(w, http.StatusOK, map[string]any{"catalogs": nonNil(cats), "documents": nonNilSlice(docs)})
}

func (s *Server) handleOneCSyncAll(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	raw, err := decodeJSONRawObject(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var from, to string
	var dry, post bool
	defs := map[string]map[string]any{}
	for k, v := range raw {
		switch k {
		case "from":
			from = strings.TrimSpace(asString(v))
		case "to":
			to = strings.TrimSpace(asString(v))
		case "dry_run", "post":
			b, ok := v.(bool)
			if !ok {
				writeError(w, fmt.Errorf("%q - true/false", k))
				return
			}
			if k == "post" {
				post = b
			} else {
				dry = b
			}
		case "defaults":
			if v == nil {
				continue
			}
			m, ok := v.(map[string]any)
			if !ok {
				writeError(w, fmt.Errorf("\"defaults\" - {\"Hujjat/Obyekt\": {maydon: qiymat}}"))
				return
			}
			for dk, dv := range m {
				fm, ok := dv.(map[string]any)
				if !ok {
					writeError(w, fmt.Errorf("defaults.%s - JSON obyekt bo'lishi kerak", dk))
					return
				}
				defs[dk] = fm
			}
		default:
			writeError(w, fmt.Errorf("noma'lum maydon %q", k))
			return
		}
	}
	f, e1 := time.Parse("2006-01-02", from)
	t2, e2 := time.Parse("2006-01-02", to)
	if e1 != nil || e2 != nil || t2.Before(f) {
		writeError(w, fmt.Errorf("\"from\" va \"to\" - davr, sana YYYY-MM-DD ko'rinishida, from <= to"))
		return
	}
	if _, err := s.oneCClient(r.Context(), name); err != nil {
		writeError(w, err)
		return
	}
	cats, docs := s.onecPlan(name)
	if len(cats) == 0 && len(docs) == 0 {
		writeError(w, fmt.Errorf("%q ulanishi uchun sxemada sinxronlanadigan narsa yo'q (ma'lumotnomada onec: yoki hujjatda based_on: onec + key)", name))
		return
	}
	// Standart qiymatlar: kalitlar rejada bo'lishi va turi to'g'ri bo'lishi - ish boshlanmasdan tekshiriladi.
	docDefs := make([]map[string]any, len(docs))
	for i, pd := range docs {
		doc := s.reg().Documents[pd.Document]
		def, _ := doc.OneCBasedOnFor(name, pd.Object)
		m := map[string]any{}
		for _, key := range []string{pd.Document, pd.Document + "/" + pd.Object} { // aniqrog'i ustun
			for k, v := range defs[key] {
				m[k] = v
			}
		}
		if _, err := onecDocSyncDefaults(doc, def, m); err != nil {
			writeError(w, fmt.Errorf("%s/%s: %w", pd.Document, pd.Object, err))
			return
		}
		docDefs[i] = m
	}
	for k := range defs {
		found := false
		for _, pd := range docs {
			found = found || k == pd.Document || k == pd.Document+"/"+pd.Object
		}
		if !found {
			writeError(w, fmt.Errorf("defaults: %q rejada yo'q (Hujjat yoki Hujjat/1C obyekti)", k))
			return
		}
	}
	if err := onecSyncAllowed(principalOf(r), cats, "hammasini sinxronlash"); err != nil {
		s.writeOneCErr(w, err)
		return
	}
	if !dry && post && s.RepostRunning() {
		writeError(w, errRepostRunning)
		return
	}
	if !dry && !s.onecBulk.TryLock() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": errOneCBusy.Error(), "code": "duplicate"})
		return
	}
	id := uuid.NewString()
	ctx, end, err := s.beginBackground(r, "onec", name, id) // sörov tugasa ham davom etadi, dastur yopilişda kutadi
	if err != nil {
		if !dry {
			s.onecBulk.Unlock()
		}
		writeError(w, err)
		return
	}
	job := &onecAllJob{ID: id, Source: name, DryRun: dry, Post: post, From: from, To: to, State: "running",
		Stage: "catalogs", Steps: 1 + len(docs), Started: time.Now(), Catalogs: []onecSyncReport{}, Documents: []*onecAllDocReport{}}
	s.onecJobs.add(job)
	r2 := r.Clone(ctx)
	go func() {
		defer end()
		if !dry {
			defer s.onecBulk.Unlock()
		}
		s.runOneCSyncAll(r2, job, cats, docs, docDefs)
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job.ID})
}

func (s *Server) runOneCSyncAll(r *http.Request, job *onecAllJob, cats []string, docs []onecPlanDoc, docDefs []map[string]any) {
	ctx := r.Context()
	finish := func(state, msg string) {
		if state == "failed" && errors.Is(context.Cause(ctx), errJobShutdown) {
			msg = errJobShutdown.Error()
		}
		job.update(func() {
			now := time.Now()
			job.State, job.Stage, job.Current, job.Error, job.Finished = state, "done", "", msg, &now
		})
	}
	defer func() {
		if p := recover(); p != nil {
			finish("failed", fmt.Sprint("ichki xato: ", p))
		}
	}()
	// 1) Ma'lumotnomalar.
	run := &onecSyncRun{ids: map[string]map[string]string{}}
	for _, n := range cats {
		job.update(func() { job.Current = "Catalog." + n })
		c, _ := s.reg().Catalog(n)
		if err := s.onecSyncCatalog(ctx, c, run); err != nil {
			finish("failed", fmt.Sprintf("Catalog.%s: %v", n, err))
			return
		}
		// Nusxa (qiymat): holat so'rovi hisobotni o'qiyotganda keyingi ma'lumotnoma uni o'zgartirmasin.
		snap := make([]onecSyncReport, len(run.reports))
		for k, rp := range run.reports {
			snap[k] = *rp
			snap[k].Skipped = append([]onecSyncNote(nil), rp.Skipped...)
			snap[k].Warnings = append([]onecSyncNote(nil), rp.Warnings...)
		}
		job.update(func() { job.Catalogs = snap })
	}
	if !job.DryRun && (len(run.creates) > 0 || len(run.updates) > 0) {
		if err := ctx.Err(); err != nil {
			finish("failed", err.Error())
			return
		}
		if err := s.writeAllCtx(context.WithoutCancel(ctx), run.creates, run.updates); err != nil { // boşlangan yozuv oxirigaça boradi
			finish("failed", fmt.Sprintf("ma'lumotnomalarni yozishda xato (hech narsa yozilmadi): %v", err))
			return
		}
		for _, rp := range run.reports {
			if rp.Created+rp.Updated > 0 {
				s.publishChange("catalog", rp.Catalog, "", "onec-sync", clientOf(r))
			}
		}
	}
	job.update(func() { job.Step, job.Stage = 1, "documents" })
	// 2) Hujjatlar.
	for i, pd := range docs {
		rep := &onecAllDocReport{Document: pd.Document, Object: pd.Object, Errors: []onecDocSyncErr{}, PostErrors: []onecDocSyncDoc{}, Missing: map[string]int{}, ConstDefs: map[string]any{}}
		job.update(func() {
			job.Current, job.CurDone, job.CurTotal = pd.Document+" / "+pd.Object, 0, 0
			job.Documents = append(job.Documents, rep)
		})
		doc := s.reg().Documents[pd.Document]
		req := onecDocSyncReq{OneC: job.Source, Object: pd.Object, From: job.From, To: job.To, Defaults: docDefs[i], DryRun: job.DryRun, Post: job.Post}
		base := 0
		for round := 0; ; round++ {
			if err := ctx.Err(); err != nil { // dastur yopilmoqda: olingan hujjatlar joyida, qolgani keyingi safar
				finish("failed", err.Error())
				return
			}
			out, err := s.onecDocSync(r, doc, req, func(done, total int) {
				job.update(func() { job.CurDone, job.CurTotal = base+done, base+total })
			})
			if err != nil {
				job.update(func() { rep.Error = err.Error() })
				break
			}
			created := intOf(out["created"])
			remaining := intOf(out["remaining"])
			job.update(func() { mergeDocReport(rep, out, round == 0) })
			// Qolgan 1C hujjatlari (bir chaqiruvda 500 tagacha) - keyingi bo'lak; yangi hujjat yaratilmasa to'xtaydi.
			if job.DryRun || remaining == 0 || created == 0 {
				break
			}
			base += intOf(out["new"]) - remaining
		}
		job.update(func() { job.Step = 2 + i })
	}
	if err := ctx.Err(); err != nil {
		finish("failed", err.Error())
		return
	}
	finish("done", "")
}

// mergeDocReport - bo'lak natijasini hujjat manbasi hisobotiga qo'shadi (birinchi bo'lakdan - 1C dagi soni).
func mergeDocReport(rep *onecAllDocReport, out map[string]any, first bool) {
	if first {
		rep.Read, rep.New, rep.Existing = intOf(out["read"]), intOf(out["new"]), intOf(out["existing"])
		if m, ok := out["missing_fields"].(map[string]int); ok {
			rep.Missing = m
		}
		if m, ok := out["constant_defaults"].(map[string]any); ok {
			rep.ConstDefs = m
		}
		if m, ok := out["create_elements"].(map[string]int); ok {
			rep.Elements = m
		}
		if v, ok := out["elements_error"].(string); ok {
			rep.ElementsErr = v
		}
		rep.Ready = intOf(out["ready"])
	}
	rep.Created += intOf(out["created"])
	rep.Posted += intOf(out["posted"])
	rep.ErrorsCount += intOf(out["errors_count"])
	if ds, ok := out["documents"].([]onecDocSyncDoc); ok {
		for _, d := range ds {
			if d.PostError == "" {
				continue
			}
			rep.NotPosted++
			if len(rep.PostErrors) < onecDocSyncErrMax {
				rep.PostErrors = append(rep.PostErrors, d)
			}
		}
	}
	if es, ok := out["errors"].([]onecDocSyncErr); ok {
		for _, e := range es {
			if len(rep.Errors) < onecDocSyncErrMax {
				rep.Errors = append(rep.Errors, e)
			}
		}
	}
}

func intOf(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case string:
		n, _ := strconv.Atoi(x)
		return n
	}
	return 0
}

func (s *Server) handleOneCSyncAllStatus(w http.ResponseWriter, r *http.Request) {
	job := s.onecJobs.get(r.PathValue("job"))
	if job == nil {
		writeError(w, fmt.Errorf("%w: ish topilmadi (server qayta ishga tushgan yoki eskirgan)", storage.ErrNotFound))
		return
	}
	job.mu.Lock()
	defer job.mu.Unlock()
	writeJSON(w, http.StatusOK, job)
}
