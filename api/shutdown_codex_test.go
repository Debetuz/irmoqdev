package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// 0.68.0 dan keyingi Codex topilmalari (2027-01-01): dasturni yopiş, yangilaş va bekor qiliş çegaralari.

// serveShutdown - srv.Routes() siz, oddiy handler bilan server: yopilişni ulaniş darajasida tekşiriş uçun.
func serveShutdown(t *testing.T, srv *Server, hs *http.Server) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv.TrackConns(hs)
	go func() { _ = hs.Serve(ln) }()
	t.Cleanup(func() { _ = hs.Close() })
	return ln.Addr().String()
}

// entered - sörov handlerga yetdi; ulanib bölmasa test darhol yiqiladi, paket muddatigaça osilmaydi.
func entered(t *testing.T, in <-chan struct{}) {
	t.Helper()
	select {
	case <-in:
	case <-time.After(10 * time.Second):
		t.Fatal("sörov serverga yetmadi")
	}
}

// Muddat tugaganda javobi hali yozilayotgan sörov (Routes() hisobidan çiqqan yoki undan taşqarida) uzilmaydi, yopiliş esa
// "hammasi tugadi" demaydi; yonidagi işlatilmagan ulaniş bunga xalaqit bermaydi.
func TestShutdown_KeepsActiveAnswer(t *testing.T) {
	var srv *Server
	testServerSQLiteDemoWith(t, nil, func(s *Server) { srv = s })
	in, out, seen := make(chan struct{}), make(chan struct{}), make(chan struct{}, 10)
	hs := &http.Server{ReadHeaderTimeout: time.Minute, ConnState: func(_ net.Conn, st http.ConnState) {
		if st == http.StateNew {
			seen <- struct{}{}
		}
	}, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(in)
		<-out
		_, _ = io.WriteString(w, "javob")
	})}
	addr := serveShutdown(t, srv, hs)
	idle, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer idle.Close()
	<-seen
	got := make(chan string, 1)
	go func() {
		resp, err := http.Get("http://" + addr)
		if err != nil {
			got <- err.Error()
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		got <- string(b)
	}()
	entered(t, in)
	if err := srv.shutdown(hs, 50*time.Millisecond, time.Second, 300*time.Millisecond, t.Logf); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("sörov hali oçiq: %v", err)
	}
	close(out)
	if s := <-got; s != "javob" {
		t.Errorf("javob uzildi: %q", s)
	}
}

// Iş muddat oxirida tugasa ham javoblarni kutiş umumiy muddatdan oşmaydi.
func TestShutdown_TotalLimit(t *testing.T) {
	var srv *Server
	testServerSQLiteDemoWith(t, nil, func(s *Server) { srv = s })
	in, out := make(chan struct{}), make(chan struct{})
	hs := &http.Server{Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { close(in); <-out })}
	addr := serveShutdown(t, srv, hs)
	defer close(out)
	go func() {
		if resp, err := http.Get("http://" + addr); err == nil {
			_ = resp.Body.Close()
		}
	}()
	entered(t, in)
	_ = srv.gate.begin()
	time.AfterFunc(200*time.Millisecond, srv.gate.end)
	started := time.Now()
	err := srv.shutdown(hs, 100*time.Millisecond, time.Second, 400*time.Millisecond, t.Logf)
	if d := time.Since(started); !errors.Is(err, context.DeadlineExceeded) || d > 1500*time.Millisecond { // avval +2 soniya (answerGrace)
		t.Errorf("%v: %v", d, err)
	}
}

// Yangilaş boşlangandan keyin yangi iş ham, qayta ötkaziş ham boşlanmaydi; yiqilsa hammasi yana işlaydi.
func TestReserveRestart(t *testing.T) {
	var srv *Server
	testServerSQLiteDemoWith(t, nil, func(s *Server) { srv = s })
	_, end, err := srv.jobs().begin(t.Context(), "Iş")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := srv.ReserveRestart(); !errors.Is(err, errWorkRunning) {
		t.Errorf("iş ketmoqda: %v", err)
	}
	end()
	_ = srv.gate.begin()
	if _, err := srv.ReserveRestart(); !errors.Is(err, errRepostRunning) {
		t.Errorf("qayta ötkaziş ketmoqda: %v", err)
	}
	srv.gate.end()
	release, err := srv.ReserveRestart()
	if err != nil {
		t.Fatalf("böş dastur: %v", err)
	}
	if _, _, err := srv.jobs().begin(t.Context(), "Iş"); !errors.Is(err, errJobsStopping) {
		t.Errorf("yangilaş paytida iş: %v", err)
	}
	if _, err := srv.execRepost(t.Context(), repostRequest{}); !errors.Is(err, errJobsStopping) {
		t.Errorf("yangilaş paytida qayta ötkaziş: %v", err)
	}
	if _, err := srv.ReserveRestart(); err == nil {
		t.Error("ikkinçi yangilaş")
	}
	release()
	if _, end, err := srv.jobs().begin(t.Context(), "Iş"); err != nil {
		t.Errorf("yangilaş yiqilgaç iş: %v", err)
	} else {
		end()
	}
	if srv.gate.begin() != nil {
		t.Error("yangilaş yiqilgaç qayta ötkaziş boşlanmadi")
	} else {
		srv.gate.end()
	}
}

// Jadval tekşiruvi paytida dastur yopila boşladi: bekor bölgan ctx bilan sozlama öqilmaydi, şuning uçun öçirilgan iş yoqilgan
// körinib boşlanardi.
func TestTick_CanceledStartsNothing(t *testing.T) {
	reg, err := metadata.LoadFS(biSnapFS, ".")
	if err != nil {
		t.Fatal(err)
	}
	cron, err := metadata.ParseCron("* * * * *")
	if err != nil {
		t.Fatal(err)
	}
	reg.Datasets["Prices"].Cron = cron
	reg.ScheduledJobs["Off"] = &metadata.ScheduledJobDef{Name: "Off", Processor: "Yoq", Cron: cron, Enabled: true}
	var srv *Server
	testServerSQLiteReg(t, reg, nil, func(s *Server) { srv = s })
	if err := srv.setJobSetting(t.Context(), "job_enabled:Off", "false"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	srv.tickJobs(ctx).Wait()
	for _, key := range []string{"job_last:Off", "job_runs:Off", "bi_last:Prices", settingBISnapshot + "Prices"} {
		if v, ok := srv.jobSetting(t.Context(), key); ok {
			t.Errorf("%s = %q", key, v)
		}
	}
}

// Yangilaş bekor bölsa yoki nusxa maʼlumoti öqilmasa, "yuklangan" belgisi öçmaydi: qatorlar joyida turibdi.
func TestDatasetRefresh_KeepsLoadedMark(t *testing.T) {
	reg, err := metadata.LoadFS(biSnapFS, ".")
	if err != nil {
		t.Fatal(err)
	}
	var srv *Server
	testServerSQLiteReg(t, reg, nil, func(s *Server) { srv = s })
	st := &jobStore{Engine: srv.Store.(*sqlite.Engine), onReplace: func() {}}
	srv.Store = st
	ds := reg.Datasets["Prices"]
	good, bad := &biInput{FileName: "p.csv", File: []byte("Код;Цена;Дата\nA1;10,50;05.11.2026\n")}, &biInput{FileName: "p.csv", File: []byte("boşqa\n")}
	if _, err := srv.refreshDataset(t.Context(), ds, good, "test"); err != nil {
		t.Fatal(err)
	}
	check := func(what string, wantErr bool) {
		t.Helper()
		if m, err := srv.biMeta(t.Context(), ds); err != nil || m == nil || m.LoadedAt.IsZero() || m.Rows != 1 || (m.Error != "") != wantErr {
			t.Errorf("%s: %+v %v", what, m, err)
		}
	}
	st.failMeta.Store(true)
	if _, err := srv.refreshDataset(t.Context(), ds, bad, "test"); err == nil {
		t.Error("yaroqsiz fayl qabul qilindi")
	}
	st.failMeta.Store(false)
	check("öqib bölmaganda", false)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := srv.refreshDataset(ctx, ds, good, "test"); err == nil {
		t.Error("bekor bölgan yangilaş bajarildi")
	}
	check("bekor bölganda", true)
}

// Foydalanuvçiga "bekor qilindi" deyilgan işlov natijani yozişga ötmaydi: bekor qiliş va yozişga ötiş bitta qulf ostida.
func TestBgJobCancel_ExcludesWrite(t *testing.T) {
	srv := &Server{}
	ctx, cancel := context.WithCancel(t.Context())
	wrote := make(chan error, 1)
	j := &bgJob{ID: "1", State: "running", Stage: "run"}
	j.cancel = func() { // handler holatni tekşirib böldi, bekor qiliş hali yetib bormagan
		go func() { wrote <- j.enterWrite(ctx) }()
		time.Sleep(50 * time.Millisecond)
		cancel()
	}
	if err := srv.bgJobs.add(j); err != nil {
		t.Fatal(err)
	}
	r, w := httptest.NewRequest(http.MethodPost, "/", nil), httptest.NewRecorder()
	r.SetPathValue("id", "1")
	srv.handleBgJobCancel(w, r)
	if err := <-wrote; w.Code != http.StatusAccepted || !errors.Is(err, context.Canceled) {
		t.Errorf("javob %d, yozişga ötiş: %v", w.Code, err)
	}
	j.Stage, j.cancel = "write", func() { t.Error("yozilayotgan iş bekor qilindi") }
	w = httptest.NewRecorder()
	srv.handleBgJobCancel(w, r)
	if w.Code == http.StatusAccepted {
		t.Errorf("yozilayotganda: %d", w.Code)
	}
}

// Sinxronlaş bekor bölganda hujjat yozilişidagi haqiqiy xato hisobotda qoladi; tekşiruv rejimida esa bekor bölgani xato deb emas,
// "töxtagan" deb körsatiladi.
func TestOneCDocSync_Canceled(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { srv = s })
	const bank = "Document_ПоступлениеНаРасчетныйСчет"
	data := &fake1CData{rows: map[string][]map[string]any{}}
	data.set("Catalog_Контрагенты", el1C(20, "ООО Бухоро Савдо", map[string]any{"IsFolder": false, "ИНН": "200000001", "ПИНФЛ": ""}))
	row := func(n int) map[string]any {
		return map[string]any{"Ref_Key": g(n), "Number": fmt.Sprint(n), "Date": "2026-02-01T15:00:00", "Posted": true, "DeletionMark": false,
			"Контрагент": g(20), "Контрагент_Type": "StandardODATA.Catalog_Контрагенты", "СуммаДокумента": num("10"), "НазначениеПлатежа": "x"}
	}
	data.set(bank, row(300), row(301))
	var onCatalog atomic.Pointer[func()] // maʼlumotnoma söralganda
	fake := fake1CSync(t, data)
	one := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "Catalog_") {
			if f := onCatalog.Load(); f != nil {
				(*f)()
			}
		}
		fake.Config.Handler.ServeHTTP(w, r)
	}))
	defer one.Close()
	base := ts.URL + "/api/v1/"
	if resp, b := doJSON(t, http.MethodPut, base+"onec/sources/buh", map[string]any{"url": one.URL + "/Buh"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("ulaniş: %d %v", resp.StatusCode, b)
	}
	mk := func(cat string, body map[string]any) any {
		_, b := doJSON(t, http.MethodPost, base+"catalogs/"+cat, body)
		return b["id"]
	}
	req := onecDocSyncReq{OneC: "buh", Object: bank, From: "2026-02-01", To: "2026-02-28", Defaults: map[string]any{
		"cash_account": mk("CashAccounts", map[string]any{"title": "Hisob", "kind": "bank"}), "flow_item": mk("CashFlowItems", map[string]any{"title": "Tuşum", "kind": "settlements"})}}
	run := func(req onecDocSyncReq, set func(cancel func())) map[string]any {
		t.Helper()
		ctx, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)
		set(func() { cancel(errJobShutdown) })
		out, err := srv.onecDocSync(httptest.NewRequest(http.MethodPost, "/", nil).WithContext(ctx), srv.reg().Documents["CashIn"], req, nil)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	dry := req
	dry.DryRun = true
	out := run(dry, func(cancel func()) { onCatalog.Store(&cancel) })
	onCatalog.Store(nil)
	if out["stopped"] != true || out["elements_error"] != nil || out["ready"] != 2 {
		t.Errorf("tekşiruv: %v", out)
	}

	eng := srv.Store.(*sqlite.Engine)
	out = run(req, func(cancel func()) { srv.Store = &beginHook{eng, cancel, errors.New("disk töldi")} })
	if errs := out["errors"].([]onecDocSyncErr); out["stopped"] != true || out["errors_count"] != 1 || len(errs) != 1 || errs[0].Key != g(300) {
		t.Errorf("yoziş xatosi: %v", out)
	}
}
