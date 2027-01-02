package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Reglament ishlari (B28, 2026-12-01; 1C "Регламентные задания", OneBase `scheduled/` namunasi).
//
// Ishga tushiruvchi (StartJobs) har 20 soniyada joriy daqiqani tekshiradi: jadvalga mos va yoqilgan ish
// shu daqiqada bir marta bajariladi (oxirgi ishga tushgan daqiqa `irmoq_settings`da - qayta ishga
// tushganda shu daqiqada takrorlanmaydi). Dastur o'chiq bo'lgan vaqtdagi ishlar keyin bajarilmaydi.
// Bir ish bir vaqtda faqat bitta nusxada ishlaydi. Vaqt - server mahalliy vaqti. Dastur yopilsa ketayotgan ish kutiladi,
// ulgurmasa to'xtatiladi va sababi tarixda qoladi (shutdown.go).
//
// Ish ishlov (`kind: processor`) skriptini bajaradi; ruxsat va qator cheklovi (RLS) qo'llanmaydi - bu
// sxema muallifining ishonchli kodi; audit foydalanuvchisi "job:<Nom>".
//
// GET  /api/v1/jobs              - ishlar ro'yxati (jadval, holat, keyingi va oxirgi bajarilish)
// GET  /api/v1/jobs/{name}       - bitta ish + bajarilish tarixi (oxirgi 50 ta)
// POST /api/v1/jobs/{name}/run   - hozir bajarish (natija qaytadi)
// PUT  /api/v1/jobs/{name}       - {"enabled": bool}: ish vaqtida yoqish/o'chirish (bazada saqlanadi)
// Hammasi faqat admin uchun.

const (
	jobHistoryLimit = 50
	jobLogLimit     = 50
)

type jobRun struct {
	StartedAt  time.Time `json:"started_at"`
	DurationMs int64     `json:"duration_ms"`
	OK         bool      `json:"ok"`
	Trigger    string    `json:"trigger"` // schedule | manual
	User       string    `json:"user,omitempty"`
	Error      string    `json:"error,omitempty"`
	Created    int       `json:"created"`
	Log        []string  `json:"log,omitempty"`
}

type jobState struct {
	mu       sync.Mutex
	running  map[string]context.CancelCauseFunc // ketayotgan işlar; dataset yangilaş - "dataset:<Nom>", fon işi - "<tur>:<obyekt>#<id>"
	stopping bool                               // dastur yopilmoqda (shutdown.go)
	reserved bool                               // dastur yangilanmoqda (ReserveRestart)
	mem      map[string]string                  // SettingsStore bo'lmaganda (test soxtalari)
}

var errJobRunning = fmt.Errorf("%w: iş hozir bajarilmoqda", storage.ErrStaleState)

func (s *Server) jobs() *jobState {
	s.jobsOnce.Do(func() { s.jobsSt = &jobState{running: map[string]context.CancelCauseFunc{}, mem: map[string]string{}} })
	return s.jobsSt
}

func (s *Server) jobSetting(ctx context.Context, key string) (string, bool) {
	v, ok, _ := s.readJobSetting(ctx, key)
	return v, ok
}

func (s *Server) readJobSetting(ctx context.Context, key string) (string, bool, error) {
	if ss, ok := s.Store.(storage.SettingsStore); ok {
		v, ok, err := ss.Setting(ctx, key)
		return v, ok && err == nil, err
	}
	st := s.jobs()
	st.mu.Lock()
	defer st.mu.Unlock()
	v, ok := st.mem[key]
	return v, ok, nil
}

func (s *Server) setJobSetting(ctx context.Context, key, value string) error {
	if ss, ok := s.Store.(storage.SettingsStore); ok {
		return ss.SetSetting(ctx, key, value)
	}
	st := s.jobs()
	st.mu.Lock()
	defer st.mu.Unlock()
	st.mem[key] = value
	return nil
}

func (s *Server) jobEnabled(ctx context.Context, j *metadata.ScheduledJobDef) bool {
	if v, ok := s.jobSetting(ctx, "job_enabled:"+j.Name); ok {
		return v == "true"
	}
	return j.Enabled
}

func (s *Server) jobHistory(ctx context.Context, name string) []jobRun {
	v, _ := s.jobSetting(ctx, "job_runs:"+name)
	return parseJobRuns(v)
}

func parseJobRuns(v string) []jobRun {
	var runs []jobRun
	if json.Unmarshal([]byte(v), &runs) != nil {
		return []jobRun{}
	}
	return runs
}

// jobTemplateRe - {{today}}, {{now}}, {{today|minus_days:N}}, {{today|start_of_month}}.
var jobTemplateRe = metadata.JobTemplateRe // yuklaşda ham şu bilan tekşiriladi (metadata/update.go)

// resolveJobParams - shablonli satrlarni "devor soati" vaqtiga (UTC belgisi bilan, AGENTS.md) aylantiradi.
// p - parametrlari berilayotgan işlov (nil bölişi mumkin): YAML soni parametr turiga qarab uzatiladi.
func resolveJobParams(p *metadata.ProcessorDef, params map[string]any, now time.Time) (map[string]any, error) {
	out := make(map[string]any, len(params))
	for k, v := range params {
		str, ok := v.(string)
		if !ok {
			// YAML soni: decimal maydon MATN kutadi - matnga aylantiriladi (float emas). `int` parametr esa JSON SON
			// kutadi: avval u ham matnga aylanib, `params: {n: 1}` heç qaçon işlamas edi - reja işi har safar xato
			// berar, yangilaş işlovçisi (update_handler) bilan esa dastur umuman işga tuşmas edi (2026-12-27 sinovi).
			isInt := false
			if p != nil {
				if f, ok := p.Param(k); ok && f.Type == metadata.TypeInt64 {
					isInt = true
				}
			}
			switch n := v.(type) {
			case int:
				if isInt {
					v = json.Number(strconv.Itoa(n))
				} else {
					v = strconv.Itoa(n)
				}
			case float64:
				v = strconv.FormatFloat(n, 'f', -1, 64)
			}
			out[k] = v
			continue
		}
		m := jobTemplateRe.FindStringSubmatch(str)
		if m == nil {
			if len(str) > 2 && str[:2] == "{{" {
				return nil, fmt.Errorf("parametr %q: noma'lum shablon %q", k, str)
			}
			out[k] = str
			continue
		}
		wall := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), now.Second(), 0, time.UTC)
		if m[1] == "today" {
			wall = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		}
		switch m[2] {
		case "minus_days":
			n, _ := strconv.Atoi(m[3])
			wall = wall.AddDate(0, 0, -n)
		case "start_of_month":
			wall = time.Date(wall.Year(), wall.Month(), 1, 0, 0, 0, 0, time.UTC)
		}
		out[k] = wall.Format(time.RFC3339)
	}
	return out, nil
}

// runJob - ishni bajaradi va tarixga yozadi. Ish allaqachon ishlayotgan bo'lsa - xato.
func (s *Server) runJob(ctx context.Context, j *metadata.ScheduledJobDef, trigger, user string) (jobRun, error) {
	ctx, end, err := s.jobs().begin(ctx, j.Name)
	if err != nil {
		return jobRun{}, fmt.Errorf("ScheduledJob.%s: %w", j.Name, err)
	}
	defer end()
	return s.execJob(ctx, j, trigger, user)
}

// execJob - boşlangan (jobState.begin) işni bajaradi. Tarix iş uzilgan bölsa ham yoziladi; oldingi yozuvlarni öqib bölmasa -
// yozilmaydi (bitta yozuv butun tarixni almaştirib yuborardi), natija log'da qoladi.
func (s *Server) execJob(ctx context.Context, j *metadata.ScheduledJobDef, trigger, user string) (jobRun, error) {
	ctx = s.withBasePrefix(ctx) // hujjat raqamlari prefiksi (almashuv, 2026-12-07)
	ctx = businesslogic.WithLang(ctx, "", s.mainLang())
	start := s.now()
	run := jobRun{StartedAt: start.UTC(), Trigger: trigger, User: user}
	out, err := func() (out map[string]any, err error) {
		defer recoverJob("reglament ishi "+j.Name, &err)
		if j.Action == metadata.JobActionRepost {
			return s.repostJob(storage.WithAuditUser(ctx, "job:"+j.Name))
		}
		p, ok := s.reg().Processors[j.Processor]
		if !ok {
			return nil, fmt.Errorf("Processor.%s topilmadi", j.Processor)
		}
		params, err := resolveJobParams(p, j.Params, start)
		if err != nil {
			return nil, err
		}
		return s.execProcessor(storage.WithAuditUser(ctx, "job:"+j.Name), p, params)
	}()
	run.DurationMs = time.Since(start).Milliseconds()
	if err != nil && errors.Is(context.Cause(ctx), errJobShutdown) {
		err = fmt.Errorf("%w: %w", errJobShutdown, err)
	}
	ctx = context.WithoutCancel(ctx)
	if err != nil {
		run.Error = err.Error()
	} else {
		run.OK = true
		run.Created, _ = out["created"].(int)
	}
	if lg, ok := out["log"].([]string); ok { // qayta ötkaziş işida xato bilan ham keladi: qaysi hujjat, nima uçun
		if len(lg) > jobLogLimit {
			lg = append(lg[:jobLogLimit:jobLogLimit], fmt.Sprintf("... yana %d qator", len(lg)-jobLogLimit))
		}
		run.Log = lg
	}
	saved, _, rerr := s.readJobSetting(ctx, "job_runs:"+j.Name)
	if rerr != nil {
		log.Printf("reglament ishi %s: tarixni öqib bölmadi, bu bajariliş yozilmadi (ok=%v): %v", j.Name, run.OK, rerr)
		return run, err
	}
	runs := append([]jobRun{run}, parseJobRuns(saved)...)
	if len(runs) > jobHistoryLimit {
		runs = runs[:jobHistoryLimit]
	}
	b, _ := json.Marshal(runs)
	if serr := s.setJobSetting(ctx, "job_runs:"+j.Name, string(b)); serr != nil {
		log.Printf("reglament ishi %s: tarixni saqlab bo'lmadi: %v", j.Name, serr)
	}
	return run, err
}

// StartJobs - reglament ishlarini ishga tushiruvchini fonda boshlaydi (ctx bekor qilinguncha). Iş yöq bölsa ham işlaydi
// (tick - bazaga murojaatsiz böş sikl): birinçi iş Konfiguratorda, dastur işlab turganda qöşilişi mumkin.
func (s *Server) StartJobs(ctx context.Context) {
	go func() {
		t := time.NewTicker(20 * time.Second)
		defer t.Stop()
		s.tickJobs(ctx)
		s.tickExchange(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				s.tickJobs(ctx)
				s.tickExchange(ctx)
			}
		}
	}()
}

// tickJobs - joriy daqiqaga mos ishlarni (har biri o'z goroutine'ida) ishga tushiradi; qaytgan
// WaitGroup - shu tick boshlagan ishlar (testlar kutadi, ishga tushiruvchi kutmaydi).
func (s *Server) tickJobs(ctx context.Context) *sync.WaitGroup {
	wg := &sync.WaitGroup{}
	now := s.now().Truncate(time.Minute)
	minute := now.Format("2006-01-02T15:04")
	s.tickDatasets(ctx, now, wg)
	for _, j := range s.reg().ScheduledJobs {
		if j.Cron == nil || !j.Cron.Match(now) || !s.jobEnabled(ctx, j) {
			continue
		}
		if last, _ := s.jobSetting(ctx, "job_last:"+j.Name); last == minute {
			continue
		}
		if ctx.Err() != nil { // yopiliş boşlandi: yuqoridagi sozlamalar öqilmagan bölişi ham mumkin (öçirilgan iş yoqilgan körinardi)
			return wg
		}
		// Yopilişda ctx darhol bekor böladi, işning özini esa Server.Shutdown muddat berib töxtatadi.
		jctx, end, berr := s.jobs().begin(context.WithoutCancel(ctx), j.Name)
		if errors.Is(berr, errJobsStopping) {
			return wg
		}
		if err := s.setJobSetting(context.WithoutCancel(ctx), "job_last:"+j.Name, minute); err != nil {
			log.Printf("reglament ishi %s: %v", j.Name, err)
			if berr == nil {
				end()
			}
			continue
		}
		if berr != nil {
			log.Printf("reglament ishi %s: %v", j.Name, berr)
			continue
		}
		wg.Add(1)
		go func(j *metadata.ScheduledJobDef) {
			defer wg.Done()
			defer end()
			if run, err := s.execJob(jctx, j, "schedule", ""); err != nil {
				log.Printf("reglament ishi %s: xato: %v", j.Name, err)
			} else {
				log.Printf("reglament ishi %s: bajarildi (%d ms, %d element)", j.Name, run.DurationMs, run.Created)
			}
		}(j)
	}
	return wg
}

func (s *Server) jobJSON(ctx context.Context, j *metadata.ScheduledJobDef, withHistory bool) map[string]any {
	running := s.jobs().isRunning(j.Name)
	enabled := s.jobEnabled(ctx, j)
	out := map[string]any{
		"name": j.Name, "synonyms": synJSON(j.Synonyms), "schedule": j.Schedule, "processor": j.Processor, "action": j.Action,
		"enabled": enabled, "enabled_default": j.Enabled, "running": running, "next_run": nil, "last_run": nil,
	}
	if j.Cron != nil && enabled {
		if n := j.Cron.Next(s.now()); !n.IsZero() {
			out["next_run"] = n
		}
	}
	hist := s.jobHistory(ctx, j.Name)
	if len(hist) > 0 {
		out["last_run"] = hist[0]
	}
	if withHistory {
		out["runs"] = hist
	}
	return out
}

func (s *Server) handleJobsList(w http.ResponseWriter, r *http.Request) {
	reg := s.reg()
	names := make([]string, 0, len(reg.ScheduledJobs))
	for n := range reg.ScheduledJobs {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]map[string]any, 0, len(names))
	for _, n := range names {
		out = append(out, s.jobJSON(r.Context(), reg.ScheduledJobs[n], false))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) jobByName(w http.ResponseWriter, r *http.Request) (*metadata.ScheduledJobDef, bool) {
	j, ok := s.reg().ScheduledJobs[r.PathValue("name")]
	if !ok {
		writeError(w, fmt.Errorf("%w: ScheduledJob %q sxemada yo'q", storage.ErrNotFound, r.PathValue("name")))
	}
	return j, ok
}

func (s *Server) handleJobGet(w http.ResponseWriter, r *http.Request) {
	if j, ok := s.jobByName(w, r); ok {
		writeJSON(w, http.StatusOK, s.jobJSON(r.Context(), j, true))
	}
}

func (s *Server) handleJobRun(w http.ResponseWriter, r *http.Request) {
	j, ok := s.jobByName(w, r)
	if !ok {
		return
	}
	user := ""
	if p := principalOf(r); p != nil {
		user = p.Name
	}
	run, err := s.runJob(r.Context(), j, "manual", user)
	if err != nil && run.StartedAt.IsZero() {
		writeError(w, err) // bajarilmoqda - 409
		return
	}
	writeJSON(w, http.StatusOK, run) // ish xatosi tarixda va javobda (ok=false), HTTP xato emas
}

func (s *Server) handleJobUpdate(w http.ResponseWriter, r *http.Request) {
	j, ok := s.jobByName(w, r)
	if !ok {
		return
	}
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || body.Enabled == nil {
		writeError(w, fmt.Errorf("so'rov tanasi: {\"enabled\": true|false} kerak"))
		return
	}
	if err := s.setJobSetting(r.Context(), "job_enabled:"+j.Name, strconv.FormatBool(*body.Enabled)); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.jobJSON(r.Context(), j, false))
}
