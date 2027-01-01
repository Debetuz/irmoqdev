package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Fon ishlari (2026-12-07): uzoq hisoblash HTTP so'rovini kutib turmaydi. Ishlov YAML'ida `background: true`
// bo'lsa `POST /processors/{name}/run` darhol 202 {"job": id} qaytaradi; skript alohida goroutine'da bajariladi,
// `progress(done, total[, matn])` bilan holatini bildiradi. Holat: GET /api/v1/background (o'zimniki; admin - hammasi),
// GET /api/v1/background/{id}, bekor qilish: POST /api/v1/background/{id}/cancel (egasi yoki admin). Tugaganda egasiga jonli
// "job" hodisasi yuboriladi. Ishlar XOTIRADA (jarayon qayta ishga tushsa yo'qoladi - natija baza o'zida,
// ish holati esa vaqtinchalik); bir vaqtda maxRunningBgJobs tadan ko'p ishga ruxsat yo'q (409 jobs_busy).

const (
	maxRunningBgJobs = 4
	bgJobsKeep       = 100
)

var (
	errJobsBusy = errors.New("fon ishlari soni chegarasida, birortasi tugashini kuting")
	errJobState = errors.New("ishni bekor qilib bo'lmaydi")
)

// bgKindExport - hisobot eksporti: natijasi (fayl) faqat xotirada, bazaga heç narsa yozmaydi.
const bgKindExport = "export"

type bgJob struct {
	mu       sync.Mutex
	ID       string         `json:"id"`
	Kind     string         `json:"kind"` // processor | export | bulk_post
	Object   string         `json:"object"`
	User     string         `json:"user"`
	owner    *principal     // işni boşlagan hisob, uning şu paytdagi huquqi bilan; nil - oçiq rejim
	State    string         `json:"state"` // running | done | failed | canceled
	Stage    string         `json:"stage"` // run | write
	Done     int64          `json:"done"`
	Total    int64          `json:"total"`
	Message  string         `json:"message"`
	Result   map[string]any `json:"result,omitempty"`
	Error    string         `json:"error,omitempty"`
	cause    *errorCause    // Error sababi: kod va tuzilgan maʼlumot (interfeys matni uçun)
	Started  time.Time      `json:"started"`
	Updated  time.Time      `json:"updated"`
	Finished *time.Time     `json:"finished,omitempty"`
	cancel   context.CancelFunc
	// Eksport fayli (B75, kind "export"): xotirada, exportKeep vaqt.
	file     []byte
	fileName string
	fileType string
}

func (j *bgJob) progress(done, total int64, msg string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if total > 0 && done > total {
		done = total
	}
	j.Done, j.Total, j.Updated = done, total, time.Now()
	if msg != "" {
		j.Message = msg
	}
}

// enterWrite - natijani yozişga ötiş. Bekor qilinganini tekşiriş ham şu qulf ostida: aks holda handleBgJobCancel "bekor
// qilindi" deb javob berib, iş esa yozib yuborişi mumkin edi.
func (j *bgJob) enterWrite(ctx context.Context) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	j.Stage, j.Updated = "write", time.Now()
	return nil
}

// snapshot — JSON uchun nusxa (qulf ostida).
func (j *bgJob) snapshot() map[string]any {
	j.mu.Lock()
	defer j.mu.Unlock()
	m := map[string]any{"id": j.ID, "kind": j.Kind, "object": j.Object, "user": j.User, "state": j.State, "stage": j.Stage,
		"done": j.Done, "total": j.Total, "message": j.Message, "started": j.Started, "updated": j.Updated}
	if j.Result != nil {
		m["result"] = j.Result
	}
	if j.Error != "" {
		m["error"] = j.Error
		if j.cause != nil {
			m["code"], m["detail"], m["info"] = j.cause.Code, j.cause.Detail, j.cause.Info
		}
	}
	if j.Finished != nil {
		m["finished"] = *j.Finished
	}
	return m
}

type bgJobStore struct {
	mu    sync.Mutex
	jobs  map[string]*bgJob
	order []string
}

// add — yangi ishni qo'shadi; ishlayotganlar chegarada bo'lsa errJobsBusy. Tugaganlarning eskilari o'chiriladi.
func (st *bgJobStore) add(j *bgJob) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.jobs == nil {
		st.jobs = map[string]*bgJob{}
	}
	running := 0
	for _, x := range st.jobs {
		x.mu.Lock()
		if x.State == "running" {
			running++
		}
		x.mu.Unlock()
	}
	if running >= maxRunningBgJobs {
		return errJobsBusy
	}
	st.jobs[j.ID] = j
	st.order = append(st.order, j.ID)
	for i := 0; len(st.order) > bgJobsKeep && i < len(st.order); {
		x := st.jobs[st.order[i]]
		x.mu.Lock()
		run := x.State == "running"
		x.mu.Unlock()
		if run {
			i++
			continue
		}
		delete(st.jobs, st.order[i])
		st.order = append(st.order[:i], st.order[i+1:]...)
	}
	return nil
}

func (st *bgJobStore) get(id string) *bgJob {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.jobs[id]
}

func (st *bgJobStore) list() []*bgJob {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make([]*bgJob, 0, len(st.order))
	for _, id := range st.order {
		out = append(out, st.jobs[id])
	}
	return out
}

// mine - iş şu hisobniki (yoki oçiq rejim). Nom emas, hisob soliştiriladi: şu nom bilan qayta yaratilgan yoki nomi faqat
// harf kattaligi bilan farq qiladigan foydalanuvçi boşqa odam (2026-12-27).
func (j *bgJob) mine(p *principal) bool { return p == nil || p.sameAccount(j.owner) }

// bgJobVisible — foydalanuvchi shu ishni ko'ra oladimi (egasi, admin yoki ochiq rejim).
func bgJobVisible(p *principal, j *bgJob) bool { return p == nil || p.Admin || j.mine(p) }

// stale - iş boşlangandan keyin egasining huquqi özgargan: natija eski huquq bilan yiğilgan, unda hozir yopiq maʼlumot
// bölişi mumkin. Administratorga taalluqli emas.
func (j *bgJob) stale(p *principal) bool {
	return p != nil && !p.Admin && j.mine(p) && !sameRights(j.owner, p)
}

// dropStale - eskirgan işning tayyor fayli bekor qilinadi. Işga har murojaatda çaqiriladi.
func (j *bgJob) dropStale(p *principal) {
	if !j.stale(p) {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.dropFile()
}

// view - işning p ga beriladigan körinişi. Eskirgan işda faqat holati qoladi: natija, xato tafsiloti va skriptning holat
// matni berilmaydi (Codex topilmasi, 2026-12-27) - iş yangi huquq bilan qayta boşlanadi.
func (j *bgJob) view(p *principal) map[string]any {
	j.dropStale(p)
	m := j.snapshot()
	if !j.stale(p) {
		return m
	}
	m["message"] = ""
	for _, k := range []string{"detail", "info"} {
		delete(m, k)
	}
	if _, ok := m["result"]; ok {
		m["result"] = map[string]any{"expired": true}
	}
	if _, ok := m["error"]; ok {
		m["error"], m["code"] = "huquqingiz özgargan, eski natija yopiq - işni qayta boşlang", "forbidden"
	}
	return m
}

// dropFile - fayl xotiradan ketadi, iş yozuvi "muddati ötgan" belgisi bilan qoladi. j.mu uşlangan.
func (j *bgJob) dropFile() {
	if j.file != nil {
		j.file = nil
		j.Result = map[string]any{"file": j.fileName, "expired": true}
	}
}

// publishJob - iş tugadi: faqat egasiga jonli hodisa.
func (s *Server) publishJob(j *bgJob) {
	j.mu.Lock()
	snap := map[string]any{"id": j.ID, "kind": j.Kind, "object": j.Object, "state": j.State}
	j.mu.Unlock()
	s.live.publish(liveEvent{Type: "job", Data: snap, filter: j.mine})
}

// startProcessorJob — fon ishlovini boshlaydi. Kontekst so'rovdan ajratiladi (so'rov tugasa ham ish davom etadi),
// foydalanuvchi (audit) va ruxsatlar saqlanadi; bekor qilish - o'z cancel funksiyasi.
func (s *Server) startProcessorJob(r *http.Request, p *metadata.ProcessorDef, params map[string]any) (*bgJob, error) {
	return s.startBgJob(r, "processor", p.Name, func(ctx context.Context, j *bgJob) (map[string]any, error) {
		return s.runProcessor(ctx, p, params, j)
	})
}

// beginBgJob - fon işi boşlandi: ctx sörovdan ajratilgan, end - goroutine tugaganda. Iş end gaça ketayotganlar röyxatida
// turadi: dastur yopilişda uni kutadi (shutdown.go), yopilayotganda yangisi boşlanmaydi (O92).
func (s *Server) beginBgJob(r *http.Request, kind, object string) (context.Context, *bgJob, func(), error) {
	id := uuid.NewString()
	ctx, done, err := s.beginBackground(r, kind, object, id)
	if err != nil {
		return nil, nil, nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	end := func() { cancel(); done() }
	now := time.Now()
	j := &bgJob{ID: id, Kind: kind, Object: object, User: storage.AuditUser(r.Context()), State: "running", Stage: "run",
		Started: now, Updated: now, cancel: cancel}
	if pr := principalOf(r); pr != nil {
		j.User, j.owner = pr.Name, pr
	}
	if err := s.bgJobs.add(j); err != nil {
		end()
		return nil, nil, nil, err
	}
	return ctx, j, end, nil
}

// startBgJob - fon işi: run alohida goroutine'da, holat va natija j da. Bekor qilinganda ham run natija qaytarsa saqlanadi
// (masalan şu paytgaça ötkazilgan hujjatlar).
func (s *Server) startBgJob(r *http.Request, kind, object string, run func(ctx context.Context, j *bgJob) (map[string]any, error)) (*bgJob, error) {
	ctx, j, end, err := s.beginBgJob(r, kind, object)
	if err != nil {
		return nil, err
	}
	go func() {
		defer end()
		var res map[string]any
		var err error
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					err = fmt.Errorf("%w: %v", errInternal, rec)
				}
			}()
			res, err = run(ctx, j)
		}()
		j.mu.Lock()
		fin := time.Now()
		j.Finished, j.Updated = &fin, fin
		switch {
		case err == nil:
			j.State, j.Result = "done", res
			if j.Total > 0 {
				j.Done = j.Total
			}
		case errors.Is(err, businesslogic.ErrCanceled) || errors.Is(err, context.Canceled):
			j.State, j.Error, j.Result = "canceled", s.errorCause(ctx, principalOf(r), err).Error, res
		default:
			c := s.errorCause(ctx, principalOf(r), err)
			j.State, j.Error, j.cause = "failed", c.Error, &c
		}
		j.mu.Unlock()
		s.publishJob(j)
	}()
	return j, nil
}

func (s *Server) handleBgJobsList(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	out := []map[string]any{}
	for _, j := range s.bgJobs.list() {
		if bgJobVisible(p, j) {
			out = append(out, j.view(p))
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a]["started"].(time.Time).After(out[b]["started"].(time.Time)) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) bgJobFor(w http.ResponseWriter, r *http.Request) *bgJob {
	j := s.bgJobs.get(r.PathValue("id"))
	if j == nil || !bgJobVisible(principalOf(r), j) {
		writeError(w, fmt.Errorf("%w: ish topilmadi", storage.ErrNotFound))
		return nil
	}
	j.dropStale(principalOf(r))
	return j
}

func (s *Server) handleBgJobGet(w http.ResponseWriter, r *http.Request) {
	if j := s.bgJobFor(w, r); j != nil {
		writeJSON(w, http.StatusOK, j.view(principalOf(r)))
	}
}

// handleBgJobCancel — ishlayotgan ishni bekor qiladi (skript keyingi qadamda to'xtaydi). Natija yozilayotgan
// bo'lsa (stage write) bekor qilish rad etiladi - yozuv bitta tranzaksiyada oxirigacha boradi.
func (s *Server) handleBgJobCancel(w http.ResponseWriter, r *http.Request) {
	j := s.bgJobFor(w, r)
	if j == nil {
		return
	}
	j.mu.Lock()
	state, stage := j.State, j.Stage
	if state == "running" && stage != "write" {
		j.cancel() // qulf ostida: enterWrite oraga kirmasin
	}
	j.mu.Unlock()
	if state != "running" {
		writeError(w, fmt.Errorf("%w: ish allaqachon tugagan (%s)", errJobState, state))
		return
	}
	if stage == "write" {
		writeError(w, fmt.Errorf("%w: natija yozilmoqda, bekor qilib bo'lmaydi", errJobState))
		return
	}
	writeJSON(w, http.StatusAccepted, j.view(principalOf(r)))
}
