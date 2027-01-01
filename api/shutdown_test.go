package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/selfupdate"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// O80: dastur yopilganda reglament işlari. Baza yopilişi bilan birga - standalone/job_shutdown_test.go.

func TestSQLite_JobsAtShutdown(t *testing.T) {
	var srv *Server
	clock := &atomic.Value{}
	runJobsAtShutdown(t, testServerSQLiteDemoWith(t, func() time.Time { return clock.Load().(time.Time) }, func(s *Server) { srv = s }), srv, clock)
}

func TestIntegration_JobsAtShutdown(t *testing.T) {
	var srv *Server
	clock := &atomic.Value{}
	runJobsAtShutdown(t, testServerPostgresDemoWith(t, func() time.Time { return clock.Load().(time.Time) }, func(s *Server) { srv = s }), srv, clock)
}

func runJobsAtShutdown(t *testing.T, ts *httptest.Server, srv *Server, clock *atomic.Value) {
	const job = "/api/v1/jobs/NightlyUnitCheck"
	clock.Store(time.Date(2026, 12, 2, 2, 30, 5, 0, time.Local))
	runs := func() (out []map[string]any) {
		t.Helper()
		_, one := doJSON(t, http.MethodGet, ts.URL+job, nil)
		for _, r := range one["runs"].([]any) {
			out = append(out, r.(map[string]any))
		}
		return out
	}
	running := func(what string, want bool) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); srv.jobs().isRunning("NightlyUnitCheck") != want; time.Sleep(5 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s: running = %v bölmadi", what, want)
			}
		}
	}
	if _, r := doJSON(t, http.MethodPost, ts.URL+job+"/run", nil); r["ok"] != true {
		t.Fatalf("birinçi bajariliş: %v", r)
	}
	p, _ := srv.reg().Processor("EnsureUnit")
	p.Background, p.TengoScript = true, "for true {}"

	// Sahifa yopildi: qölda boşlangan iş uziladi, izi tarixda qoladi, oldingi yozuvlar joyida.
	ctx, leave := context.WithCancel(t.Context())
	left := make(chan struct{})
	go func() {
		defer close(left)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+job+"/run", nil)
		if resp, err := http.DefaultClient.Do(req); err == nil {
			_ = resp.Body.Close()
		}
	}()
	running("qölda", true)
	if d := srv.IdleFor(); d != 0 {
		t.Errorf("iş ketayotganda dastur böş emas: %v", d)
	}
	leave()
	<-left
	running("sahifa yopilgaç", false)
	if r := runs(); len(r) != 2 || r[0]["ok"] != false || r[0]["trigger"] != "manual" || strings.Contains(r[0]["error"].(string), "dastur yopil") || r[1]["ok"] != true {
		t.Fatalf("sahifa yopilgaç tarix: %v", r)
	}

	// Yopiliş: qölda boşlangan iş sörovni uşlab turibdi. Iş töxtatiladi, foydalanuvçi javobni oladi, xato qaytmaydi.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	hs := &http.Server{Handler: srv.Routes(), ReadHeaderTimeout: time.Second}
	go func() { _ = hs.Serve(ln) }()
	p.Background = false // oddiy işlov ham töxtatiladi: avval u vaqt çegarasigaça (60 s) aylanardi
	answer := make(chan map[string]any, 1)
	go func() {
		_, r := doJSON(t, http.MethodPost, "http://"+ln.Addr().String()+job+"/run", nil)
		answer <- r
	}()
	running("yopiliş oldidan", true)
	srv.Update = &selfupdate.Host{}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/update/install", nil); resp.StatusCode != http.StatusConflict || b["code"] != "work_running" {
		t.Errorf("iş ketayotganda yangilaş: %d %v", resp.StatusCode, b)
	}
	started := time.Now()
	if err := srv.Shutdown(hs, 200*time.Millisecond, 50*time.Millisecond, t.Logf); err != nil {
		t.Errorf("yopiliş: %v", err)
	}
	if d := time.Since(started); d > 20*time.Second {
		t.Errorf("yopiliş %v davom etdi", d)
	}
	select {
	case r := <-answer:
		if r["ok"] != false || !strings.Contains(r["error"].(string), errJobShutdown.Error()) {
			t.Errorf("javob: %v", r)
		}
	case <-time.After(5 * time.Second):
		t.Error("javob kelmadi")
	}
	if r := runs(); len(r) != 3 || !strings.Contains(r[0]["error"].(string), errJobShutdown.Error()) || r[2]["ok"] != true {
		t.Errorf("yopilişdan keyingi tarix: %v", r)
	}

	// Yopilayotganda yangi iş boşlanmaydi va «şu daqiqada bajarilgan» deb belgilanmaydi.
	srv.tickJobs(t.Context()).Wait()
	if v, ok := srv.jobSetting(t.Context(), "job_last:NightlyUnitCheck"); ok {
		t.Errorf("job_last = %q", v)
	}
	if len(runs()) != 3 {
		t.Error("yopilayotganda iş boşlandi")
	}
}

// Yopiliş muddati bitta: qayta ötkaziş undan uzoq davom etsa Shutdown jim qaytmaydi, tugasa - boşqa oçiq sörovning xatosi
// yaşirilmaydi.
func TestShutdown_Unfinished(t *testing.T) {
	var srv *Server
	testServerSQLiteDemoWith(t, nil, func(s *Server) { srv = s })
	_ = srv.gate.begin()
	err := srv.shutdown(&http.Server{}, time.Second, time.Second, 50*time.Millisecond, t.Logf)
	if err == nil || !strings.Contains(err.Error(), "qayta ötkaziş") {
		t.Errorf("tugamagan iş: %v", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	in, out := make(chan struct{}), make(chan struct{})
	hs := &http.Server{ReadHeaderTimeout: time.Second, Handler: srv.touchMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { close(in); <-out }))}
	go func() { _ = hs.Serve(ln) }()
	defer close(out)
	go func() {
		if resp, err := http.Get("http://" + ln.Addr().String()); err == nil {
			_ = resp.Body.Close()
		}
	}()
	<-in
	time.AfterFunc(150*time.Millisecond, srv.gate.end)
	if err := srv.shutdown(hs, 50*time.Millisecond, time.Second, 10*time.Second, t.Logf); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("boşqa sörov hali oçiq: %v", err)
	}
}

// Oçilgan, lekin sörov yuborilmagan ulaniş (brauzer ehtiyot uçun oçadi) yopilişga xato emas: http.Server uni 5 soniyagaça
// band hisoblaydi.
func TestShutdown_UnusedConnection(t *testing.T) {
	var srv *Server
	testServerSQLiteDemoWith(t, nil, func(s *Server) { srv = s })
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	seen := make(chan struct{})
	hs := &http.Server{Handler: srv.Routes(), ReadHeaderTimeout: time.Minute, ConnState: func(_ net.Conn, st http.ConnState) {
		if st == http.StateNew {
			close(seen)
		}
	}}
	srv.TrackConns(hs)
	go func() { _ = hs.Serve(ln) }()
	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	<-seen
	if err := srv.shutdown(hs, 50*time.Millisecond, time.Second, time.Second, t.Logf); err != nil {
		t.Errorf("yopiliş: %v", err)
	}
}

// jobStore - tarixni (failRuns) va dataset nusxasi maʼlumotini (failMeta) öqiş xatosi, nusxa yozilişi paytidagi hodisa (onReplace).
type jobStore struct {
	*sqlite.Engine
	failRuns  atomic.Bool
	failMeta  atomic.Bool
	onReplace func()
}

func (f *jobStore) Setting(ctx context.Context, key string) (string, bool, error) {
	if f.failRuns.Load() && strings.HasPrefix(key, "job_runs:") || f.failMeta.Load() && strings.HasPrefix(key, settingBISnapshot) {
		return "", false, errors.New("disk xatosi")
	}
	return f.Engine.Setting(ctx, key)
}

func (f *jobStore) ReplaceSnapshot(ctx context.Context, table string, fields []metadata.FieldDef, rows []map[string]any) error {
	err := f.Engine.ReplaceSnapshot(ctx, table, fields, rows)
	f.onReplace()
	return err
}

// Tarix öqilmasa oldingi yozuvlar bitta yangisi bilan almaştirilmaydi; işdagi panic dasturni yiqitmaydi, tarixda qoladi.
func TestJobRun_HistoryReadErrorAndPanic(t *testing.T) {
	var srv *Server
	testServerSQLiteDemoWith(t, nil, func(s *Server) { srv = s })
	st := &jobStore{Engine: srv.Store.(*sqlite.Engine)}
	srv.Store = st
	j := srv.reg().ScheduledJobs["NightlyUnitCheck"]
	for range 2 {
		if _, err := srv.runJob(t.Context(), j, "manual", ""); err != nil {
			t.Fatal(err)
		}
	}
	st.failRuns.Store(true)
	if run, err := srv.runJob(t.Context(), j, "manual", ""); err != nil || !run.OK {
		t.Errorf("tarix öqilmasa ham iş natijasi özgarmaydi: %+v %v", run, err)
	}
	st.failRuns.Store(false)
	if h := srv.jobHistory(t.Context(), j.Name); len(h) != 2 {
		t.Errorf("oldingi tarix: %+v", h)
	}

	srv.reg().Processors["Broken"] = nil
	run, err := srv.runJob(t.Context(), &metadata.ScheduledJobDef{Name: "Panics", Processor: "Broken"}, "schedule", "")
	if !errors.Is(err, errInternal) || run.OK {
		t.Errorf("panic: %+v %v", run, err)
	}
	if h := srv.jobHistory(t.Context(), "Panics"); len(h) != 1 || h[0].Error == "" || srv.jobs().isRunning("Panics") {
		t.Errorf("panic tarixi: %+v", h)
	}
}

// Qölda yangilanayotgan dataset ham yopilişda kutiladi; qatorlar yozilgandan keyin bekor bölsa ham nusxa maʼlumoti saqlanadi
// (avval eski holat bilan qolardi).
func TestDatasetRefresh_AtShutdown(t *testing.T) {
	reg, err := metadata.LoadFS(biSnapFS, ".")
	if err != nil {
		t.Fatal(err)
	}
	var srv *Server
	ts := testServerSQLiteReg(t, reg, nil, func(s *Server) {
		srv = s
		s.Store = &jobStore{Engine: s.Store.(*sqlite.Engine), onReplace: func() {
			if n := s.jobs().names(); len(n) != 1 || n[0] != "dataset:Prices" || s.IdleFor() != 0 {
				t.Errorf("yangilaş röyxatda emas: %v", n)
			}
			if err := s.shutdown(&http.Server{}, time.Second, 10*time.Millisecond, 100*time.Millisecond, t.Logf); err == nil {
				t.Error("yangilaş hali tugamagan edi")
			}
		}}
	})
	body := map[string]any{"file": map[string]any{"name": "p.csv", "data": "0JrQvtC0O9Cm0LXQvdCwO9CU0LDRgtCwCkExOzEwLDUwOzA1LjExLjIwMjYK"}}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/bi/datasets/Prices/refresh", body); resp.StatusCode != http.StatusOK || b["rows"] != float64(1) {
		t.Fatalf("yangilaş: %d %v", resp.StatusCode, b)
	}
	if m, err := srv.biMeta(t.Context(), reg.Datasets["Prices"]); err != nil || m == nil || m.Rows != 1 || m.Error != "" {
		t.Errorf("maʼlumoti: %+v %v", m, err)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/bi/datasets/Prices/refresh", body); resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("yopilayotganda: %d %v", resp.StatusCode, b)
	}
}

var _ storage.SettingsStore = (*jobStore)(nil)

// O92: fon işlari yopilişda. Muddati ötgan işlov töxtatiladi va heç narsa yozmaydi, yangi fon işi boşlanmaydi.
func TestShutdown_Background(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteDemoWith(t, nil, func(s *Server) { srv = s; endlessProcessor(s) })
	run := ts.URL + "/api/v1/processors/OpeningStock/run"
	params := bgParams(t, ts)
	resp, out := doJSON(t, http.MethodPost, run, params)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("run: %d %v", resp.StatusCode, out)
	}
	id := out["job"].(string)
	waitJob(t, ts, id, func(j map[string]any) bool { return j["message"] == "aylanmoqda" })
	if err := srv.shutdown(&http.Server{}, time.Second, time.Minute, 50*time.Millisecond, t.Logf); err == nil || !strings.Contains(err.Error(), "processor:OpeningStock") {
		t.Errorf("tugamagan fon işi: %v", err)
	}
	if err := srv.Shutdown(&http.Server{}, time.Second, 10*time.Millisecond, t.Logf); err != nil {
		t.Errorf("yopiliş: %v", err)
	}
	if _, j := doJSON(t, http.MethodGet, ts.URL+"/api/v1/background/"+id, nil); j["state"] != "canceled" {
		t.Errorf("Shutdown iş tugamasdan qaytdi: %v", j)
	}
	if _, items := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items", nil); len(items) != 0 {
		t.Errorf("töxtatilgan iş yozmasligi kerak: %v", items)
	}
	for _, c := range []struct {
		url  string
		body any
	}{{run, params}, {ts.URL + "/api/v1/reports/StockByItem/export", nil}} {
		if resp, b := doJSON(t, http.MethodPost, c.url, c.body); resp.StatusCode != http.StatusServiceUnavailable || b["code"] != "busy" {
			t.Errorf("yopilayotganda %s: %d %v", c.url, resp.StatusCode, b)
		}
	}
	if srv.WorkRunning() {
		t.Error("rad etilgan iş röyxatda qoldi")
	}
}

// Eksport fayli faqat xotirada: dastur yopilsa u baribir yöqoladi, şuning uçun muddat kutilmaydi.
func TestShutdown_ExportStopsAtOnce(t *testing.T) {
	var srv *Server
	testServerSQLiteDemoWith(t, nil, func(s *Server) { srv = s })
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	if _, err := srv.startBgJob(r, bgKindExport, "StockByItem", func(ctx context.Context, _ *bgJob) (map[string]any, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}); err != nil {
		t.Fatal(err)
	}
	// Qabul qilingan, lekin hali fon işlari röyxatiga tuşmagan eksport ham (Codex topilmasi, 2027-01-01).
	ctx, end, err := srv.beginBackground(r, bgKindExport, "StockByItem", "2")
	if err != nil {
		t.Fatal(err)
	}
	go func() { <-ctx.Done(); end() }()
	started := time.Now()
	if err := srv.shutdown(&http.Server{}, time.Second, time.Minute, 30*time.Second, t.Logf); err != nil || time.Since(started) > 10*time.Second {
		t.Errorf("yopiliş: %v, %v", err, time.Since(started))
	}
}

// 1C bilan "hammasini sinxronlaş" ham fon işi: u ketayotganda dastur böş emas, yopilişda 1C javobi kutilmaydi.
func TestShutdown_OneCSyncAll(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { srv = s })
	asked := make(chan struct{}, 100)
	one := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { asked <- struct{}{}; <-r.Context().Done() }))
	defer one.Close()
	base := ts.URL + "/api/v1/onec/"
	if resp, b := doJSON(t, http.MethodPut, base+"sources/buh", map[string]any{"url": one.URL + "/Buh"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("ulaniş: %d %v", resp.StatusCode, b)
	}
	body := map[string]any{"from": "2026-02-01", "to": "2026-02-28"}
	resp, b := doJSON(t, http.MethodPost, base+"sources/buh/sync-all", body)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("sync-all: %d %v", resp.StatusCode, b)
	}
	select {
	case <-asked:
	case <-time.After(10 * time.Second):
		_, st := doJSON(t, http.MethodGet, fmt.Sprintf("%ssync-all/%v", base, b["job"]), nil)
		t.Fatalf("1C'ga sörov ketmadi: %v", st)
	}
	if !srv.WorkRunning() || srv.IdleFor() != 0 {
		t.Error("sinxronlaş ketayotganda dastur böş deb körindi")
	}
	if err := srv.Shutdown(&http.Server{}, time.Second, 10*time.Millisecond, t.Logf); err != nil {
		t.Errorf("yopiliş: %v", err)
	}
	if _, st := doJSON(t, http.MethodGet, fmt.Sprintf("%ssync-all/%v", base, b["job"]), nil); st["state"] != "failed" || !strings.Contains(fmt.Sprint(st["error"]), errJobShutdown.Error()) {
		t.Errorf("sinxronlaş: %v %v", st["state"], st["error"])
	}
	for range 2 { // rad etilgan sörov sinxronlaş qulfini uşlab qolmaydi
		if resp, b := doJSON(t, http.MethodPost, base+"sources/buh/sync-all", body); resp.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("yopilayotganda: %d %v", resp.StatusCode, b)
		}
	}
}

// beginHook - baza: tranzaksiya oçilişi bilan fn çaqiriladi, err bölsa oçilmaydi.
type beginHook struct {
	*sqlite.Engine
	fn  func()
	err error
}

func (h *beginHook) BeginTx(ctx context.Context) (storage.Tx, error) {
	h.fn()
	if h.err != nil {
		return nil, h.err
	}
	return h.Engine.BeginTx(ctx)
}

// Muddat maʼlumotnomalar yozilayotganda tugadi: boşlangan yozuv oxirigaça boradi, 1C'dan olingan elementlar yöqolmaydi.
func TestShutdown_OneCCatalogWriteFinishes(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteSavdoWith(t, func(s *Server) {
		srv = s
		s.Store = &beginHook{s.Store.(*sqlite.Engine), func() { s.jobs().cancelAll(errJobShutdown) }, nil}
	})
	data := &fake1CData{rows: map[string][]map[string]any{}}
	for _, e := range []string{"Catalog_КлассификаторЕдиницИзмерения", "Catalog_Номенклатура", "Catalog_Склады", "Catalog_ДоговорыКонтрагентов"} {
		data.set(e)
	}
	data.set("Catalog_Контрагенты", el1C(20, "ООО Бухоро Савдо", map[string]any{"IsFolder": false, "ИНН": "200000001", "ПИНФЛ": ""}))
	base := ts.URL + "/api/v1/"
	if resp, b := doJSON(t, http.MethodPut, base+"onec/sources/buh", map[string]any{"url": fake1CSync(t, data).URL + "/Buh"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("ulaniş: %d %v", resp.StatusCode, b)
	}
	resp, b := doJSON(t, http.MethodPost, base+"onec/sources/buh/sync-all", map[string]any{"from": "2026-02-01", "to": "2026-02-28"})
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("sync-all: %d %v", resp.StatusCode, b)
	}
	if err := srv.Shutdown(&http.Server{}, time.Second, time.Minute, t.Logf); err != nil {
		t.Fatal(err)
	}
	if _, st := doJSON(t, http.MethodGet, fmt.Sprintf("%sonec/sync-all/%v", base, b["job"]), nil); st["state"] != "failed" || st["error"] != errJobShutdown.Error() {
		t.Errorf("sinxronlaş: %v %v", st["state"], st["error"])
	}
	if _, cps := doJSONArray(t, http.MethodGet, base+"catalogs/Counterparties", nil); len(cps) != 1 {
		t.Errorf("boşlangan yozuv saqlanmadi: %v", cps)
	}
	// Yozuvdan keyin iş qolmagan bölsa sinxronlaş tugagan; yozuvning öz xatosi yopiliş sababi bilan almaştirilmaydi.
	hook := srv.Store.(*beginHook)
	for i, c := range []struct {
		err         error
		state, want string
	}{{nil, "done", ""}, {errors.New("disk töldi"), "failed", "disk töldi"}} {
		data.set("Catalog_Контрагенты", el1C(30+i, fmt.Sprint("ООО ", i), map[string]any{"IsFolder": false, "ИНН": fmt.Sprint(300000000 + i), "ПИНФЛ": ""}))
		ctx, cancel := context.WithCancelCause(t.Context())
		hook.fn, hook.err = func() { cancel(errJobShutdown) }, c.err
		job := &onecAllJob{Source: "buh"}
		srv.runOneCSyncAll(httptest.NewRequest(http.MethodPost, "/", nil).WithContext(ctx), job, []string{"Counterparties"}, nil, nil)
		if job.State != c.state || !strings.Contains(job.Error, c.want) || (c.want == "") != (job.Error == "") {
			t.Errorf("%d: %s %q", i, job.State, job.Error)
		}
	}
}

// Fon işlovi yozişdan oldin qayta ötkaziş tugaşini kutayotgan edi: bekor bölsa heç narsa yozmaydi (Codex topilmasi, 2027-01-01).
func TestShutdown_ProcessorWaitingForRepost(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteDemoWith(t, nil, func(s *Server) { srv = s; p, _ := s.reg().Processor("OpeningStock"); p.Background = true })
	params := bgParams(t, ts)
	if srv.gate.begin() != nil {
		t.Fatal("qayta ötkaziş boşlanmadi")
	}
	resp, out := doJSON(t, http.MethodPost, ts.URL+"/api/v1/processors/OpeningStock/run", params)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("run: %d %v", resp.StatusCode, out)
	}
	time.Sleep(200 * time.Millisecond) // skript tugab, kutişga yetsin; yetmasa ham natija şu
	srv.jobs().cancelAll(errJobShutdown)
	for end := time.Now().Add(5 * time.Second); len(srv.jobs().names()) > 0 && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	if left := srv.jobs().names(); len(left) > 0 {
		t.Errorf("bekor qilingan iş kutib turibdi: %v", left)
	}
	srv.gate.end()
	if j := waitJob(t, ts, out["job"].(string), func(j map[string]any) bool { return j["state"] != "running" }); j["state"] != "canceled" {
		t.Errorf("iş: %v", j)
	}
	if _, docs := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/documents/Receipt", nil); len(docs) != 0 {
		t.Errorf("bekor qilingan iş yozdi: %v", docs)
	}
}

// Qoralamalarni ötkaziş hujjat yarmida bekor bölsa, şu hujjat ötadi va ötkazilgani tarixga ham yoziladi.
func TestBulkPost_CanceledKeepsEvent(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteReg(t, repostReg(t, bulkFS), nil, func(s *Server) { srv = s })
	e := newRepostEnv(t, ts, srv)
	ids := []string{e.doc("CashIn", "5", "2026-01-03T09:00:00Z", false), e.doc("CashIn", "6", "2026-01-04T09:00:00Z", false)}
	conds, err := bulkPostRange(bulkPostRequest{From: "2026-01-01", To: "2026-01-31"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	eng := srv.Store.(*sqlite.Engine)
	srv.Store = &beginHook{eng, cancel, nil}
	res, err := srv.bulkPost(httptest.NewRequest(http.MethodPost, "/", nil).WithContext(ctx), &bgJob{}, srv.reg(), []string{"CashIn"}, conds)
	if !errors.Is(err, context.Canceled) || res["posted"] != 1 {
		t.Fatalf("natija: %v %v", res, err)
	}
	for i, want := range []int{1, 0} {
		evs, err := eng.ListEvents(t.Context(), "document", "CashIn", ids[i], 0)
		n := 0
		for _, ev := range evs {
			if ev.Action == "post" {
				n++
			}
		}
		if err != nil || n != want {
			t.Errorf("%d-hujjat tarixida ötkaziş: %d %v, kutilgan %d", i+1, n, err, want)
		}
	}
}
