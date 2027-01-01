package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Ketma-ketlikni tiklash (2026-12-01, Savdo S4/P6): orqa sanali kirim -> FIFO tannarx qayta hisoblanadi;
// o'z sanasida qoldiq yetmagan hujjat qolganlarini to'xtatmaydi va oxirida o'tadi (0.56.2).

func TestSQLite_Savdo_Repost(t *testing.T)      { runSavdoRepost(t, testServerSQLiteSavdo(t)) }
func TestIntegration_Savdo_Repost(t *testing.T) { runSavdoRepost(t, testServerPostgresSavdo(t)) }

func runSavdoRepost(t *testing.T, ts *httptest.Server) {
	e := newSavdoEnv(t, ts)
	status := func() map[string]any {
		t.Helper()
		resp, b := doJSON(t, http.MethodGet, ts.URL+"/api/v1/repost", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("repost status: %d %v", resp.StatusCode, b)
		}
		return b
	}
	cost := func(docID string) string {
		t.Helper()
		p := e.profit(docID)
		if len(p) != 1 {
			t.Fatalf("GrossProfit(%s) = %v", docID, p)
		}
		return p[0]
	}

	p1 := e.doc("Purchase", "5", "100.00")
	e.mustPost("Purchase", p1, "2026-01-05T09:00:00Z")
	s1 := e.doc("Sale", "3", "150.00")
	e.mustPost("Sale", s1, "2026-01-10T09:00:00Z")
	if got := cost(s1); got != "3/450/300" {
		t.Fatalf("S1 dastlab = %s", got)
	}
	if st := status(); st["sequence_from"] != nil {
		t.Fatalf("ketma-ketlik buzilmagan bo'lishi kerak: %v", st)
	}

	// Orqa sanali kirim (2-yanvar, arzonroq) — S1 tannarxi eskirdi.
	p0 := e.doc("Purchase", "5", "80.00")
	e.mustPost("Purchase", p0, "2026-01-02T09:00:00Z")
	if st := status(); st["sequence_from"] != "2026-01-02T09:00:00Z" {
		t.Fatalf("sequence_from = %v", st["sequence_from"])
	}
	resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/repost", map[string]any{})
	if resp.StatusCode != http.StatusOK || b["done"] != true || b["reposted"] != float64(3) {
		t.Fatalf("repost: %d %v", resp.StatusCode, b)
	}
	if got := cost(s1); got != "3/450/240" { // eng eski partiya endi 80 lik
		t.Errorf("S1 qayta hisoblangach = %s (kutilgan 3/450/240)", got)
	}
	if st := status(); st["sequence_from"] != nil || st["pending"] != float64(0) {
		t.Errorf("tugagach holat = %v", st)
	}
	if b := e.batches(); b["2026-01-02"] != "2/160" || b["2026-01-05"] != "5/500" {
		t.Errorf("partiyalar = %v", b)
	}

	// Orqa sanali sotuv (3-yanvar) 6 dona — o'tkazishda joriy qoldiq yetadi, lekin o'sha sanada faqat 5 bor. 0.56.2 gaça
	// navbat shu yerda to'xtab, S1 va P1 ham o'tkazilmagan holda qolardi. Endi S0 oxirida o'tadi.
	s0 := e.doc("Sale", "6", "150.00")
	e.mustPost("Sale", s0, "2026-01-03T09:00:00Z")
	resp, b = doJSON(t, http.MethodPost, ts.URL+"/api/v1/repost", map[string]any{})
	if resp.StatusCode != http.StatusOK || b["done"] != true || b["reposted"] != float64(3) { // S0, P1, S1; P0 (2-yanvar) buzilgan sanadan oldin
		t.Fatalf("repost: %d %v", resp.StatusCode, b)
	}
	if late, _ := b["late"].([]any); len(late) != 1 || late[0].(map[string]any)["id"] != s0 || late[0].(map[string]any)["number"] == nil {
		t.Errorf("late = %v (kutilgan: faqat s0)", b["late"])
	}
	if st := status(); st["pending"] != float64(0) || st["sequence_from"] != nil {
		t.Errorf("tugagach holat = %v", st)
	}
	if got := cost(s1); got != "3/450/240" {
		t.Errorf("S1 = %s", got)
	}
	if got := cost(s0); got != "6/900/560" { // qolgan 2x80 + 4x100
		t.Errorf("S0 = %s", got)
	}
}

// Kun içidagi tartib (0.56.2). Hodisa: GishtZavod mijozi, 2026-12-26 - 31.07 10:04 dagi tölovlar şu kuni 15:45 dagi
// pul ötkazmasidan oldin turgan. Ötkazişda joriy qoldiq yetgan, qayta ötkazişda esa birinçi tölov töxtab, undan
// keyingi 122 hujjatning hammasi ötkazilmagan holda qolgan.
func TestSQLite_Repost_LateMoneyKeepsAllPosted(t *testing.T) {
	runRepostLate(t, testServerSQLiteSavdo(t))
}
func TestIntegration_Repost_LateMoneyKeepsAllPosted(t *testing.T) {
	runRepostLate(t, testServerPostgresSavdo(t))
}

func runRepostLate(t *testing.T, ts *httptest.Server) {
	e := newSavdoEnv(t, ts)
	type d struct{ name, id, at string }
	docs := []d{
		{"Purchase", e.doc("Purchase", "2", "100.00"), "2026-01-01T09:00:00Z"},
		{"Purchase", e.doc("Purchase", "20", "100.00"), "2026-01-10T15:45:00Z"},
		{"Sale", e.doc("Sale", "5", "150.00"), "2026-01-10T10:04:00Z"},
		{"Sale", e.doc("Sale", "4", "150.00"), "2026-01-10T10:06:00Z"},
		{"Sale", e.doc("Sale", "1", "150.00"), "2026-01-20T10:00:00Z"},
	}
	for _, x := range docs {
		e.mustPost(x.name, x.id, x.at)
	}
	for i := 0; i < 2; i++ { // takror işga tuşiriş ham xuddi şu natijani beradi
		b := repostCall(t, ts, map[string]any{"from": "2026-01-01T00:00:00Z"})
		late, _ := b["late"].([]any)
		if b["done"] != true || b["reposted"] != float64(len(docs)) || len(late) != 2 {
			t.Fatalf("%d: %v", i, b)
		}
		if a, z := late[0].(map[string]any), late[1].(map[string]any); a["id"] != docs[2].id || z["id"] != docs[3].id || a["code"] != "rejected" { // Savdo skripti qoldiqni özi tekşiradi
			t.Errorf("%d: late = %v", i, late)
		}
		for _, x := range docs {
			_, cur := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/"+x.name+"/"+x.id, nil)
			if h := cur["header"].(map[string]any); h["posted"] != true || h["date"] != x.at {
				t.Errorf("%d: %s %s: posted=%v date=%v", i, x.name, x.at, h["posted"], h["date"])
			}
		}
	}
	if st := repostCall(t, ts, nil); st["pending"] != float64(0) || st["sequence_from"] != nil {
		t.Errorf("holat = %v", st)
	}
	left := 0.0
	for _, v := range e.batches() {
		var q float64
		_ = json.Unmarshal([]byte(v[:strings.Index(v, "/")]), &q)
		left += q
	}
	if left != 12 {
		t.Errorf("qoldiq = %v (kutilgan 12)", left)
	}
}

// queueItem - stopQueue uçun navbat elementi.
type queueItem struct{ name, id, at string }

// stopQueue - 0.56.1 va undan oldingi platforma qoldirgan töxtagan navbat: hujjatlar oxiridan bekor qilingan, navbat
// sozlamada yozilgan (mijoz bazasi yangi versiyaga şu holatda keladi).
func stopQueue(t *testing.T, e *savdoEnv, srv *Server, items []queueItem) {
	t.Helper()
	q := repostQueue{}
	for _, it := range items {
		at, err := time.Parse(time.RFC3339, it.at)
		if err != nil {
			t.Fatal(err)
		}
		q.Items = append(q.Items, repostItem{Doc: it.name, ID: it.id, Period: at, Date: at})
	}
	q.From = q.Items[0].Period
	for i := len(items) - 1; i >= 0; i-- {
		ctx := document.WithSchema(document.WithLaterAsSequence(document.WithoutBalanceCheck(context.Background())), srv.reg())
		if err := document.Unpost(ctx, srv.Store, srv.reg().Documents[items[i].name], items[i].id); err != nil {
			t.Fatalf("unpost %s: %v", items[i].at, err)
		}
	}
	raw, _ := json.Marshal(q)
	ss := srv.Store.(storage.SettingsStore)
	for k, v := range map[string]string{settingRepostQueue: string(raw), settingSequenceFrom: items[0].at} {
		if err := ss.SetSetting(context.Background(), k, v); err != nil {
			t.Fatal(err)
		}
	}
}

// Navbat tuzoqqa tuşmasligi (0.56.1). Hodisa: GishtZavod mijozi, 2026-12-24 - navbat bitta hujjatda töxtagan, foydalanuvçi
// qolgan 64 hujjatni röyxatdan guruhlab (yangisidan eskisiga) ötkazgan. Sanasi bir xil juftlarda ötkaziş tartibi
// yaratiliş tartibiga teskari bölib qolgan va «Davom etiş» har safar `later_document` bilan töxtagan, banner esa
// ötkazilgan hujjatlarni «ötkazilmagan» deb sanagan.

func TestSQLite_Repost_SameMomentReversed(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { srv = s })
	runRepostSameMoment(t, ts, srv)
}
func TestIntegration_Repost_SameMomentReversed(t *testing.T) {
	var srv *Server
	ts := testServerPostgresSavdoWith(t, func(s *Server) { srv = s })
	runRepostSameMoment(t, ts, srv)
}

func repostCall(t *testing.T, ts *httptest.Server, body map[string]any) map[string]any {
	t.Helper()
	method := http.MethodGet
	var in any
	if body != nil {
		method, in = http.MethodPost, body
	}
	resp, b := doJSON(t, method, ts.URL+"/api/v1/repost", in)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("repost %v: %d %v", body, resp.StatusCode, b)
	}
	return b
}

func runRepostSameMoment(t *testing.T, ts *httptest.Server, srv *Server) {
	e := newSavdoEnv(t, ts)
	const moment = "2026-01-10T09:00:00Z"
	p1 := e.doc("Purchase", "6", "100.00")
	s1 := e.doc("Sale", "2", "150.00")
	s2 := e.doc("Sale", "3", "150.00")
	p2 := e.doc("Purchase", "10", "120.00")
	s3 := e.doc("Sale", "1", "150.00")
	e.mustPost("Purchase", p1, "2026-01-05T09:00:00Z")
	// Sana bir xil, ötkaziş tartibi yaratilişga teskari.
	e.mustPost("Sale", s2, moment)
	e.mustPost("Sale", s1, moment)
	e.mustPost("Purchase", p2, "2026-01-12T09:00:00Z")
	e.mustPost("Sale", s3, "2026-01-15T09:00:00Z")

	b := repostCall(t, ts, map[string]any{"from": "2026-01-01T00:00:00Z"})
	if b["done"] != true || b["reposted"] != float64(5) {
		t.Fatalf("bir xil sanali juft navbatni töxtatdi: %v", b)
	}

	// Töxtagan navbat: foydalanuvçi hammasini ÖZI teskari tartibda ötkazadi.
	s0 := e.doc("Sale", "1", "150.00")
	e.mustPost("Sale", s0, "2026-01-06T09:00:00Z")
	setQty := func(id, qty string) {
		t.Helper()
		resp, cur := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Sale/"+id, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("s0: %d %v", resp.StatusCode, cur)
		}
		if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/documents/Sale/"+id, map[string]any{
			"header":   map[string]any{},
			"sections": map[string]any{"rows": []map[string]any{{"item": e.item, "quantity": qty, "price": "150.00", "amount": savdoAmount(qty, "150.00")}}},
			"version":  cur["header"].(map[string]any)["version"],
		}); resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
			t.Fatalf("tuzatiş: %d %v", resp.StatusCode, b)
		}
	}
	queue := []queueItem{{"Sale", s0, "2026-01-06T09:00:00Z"}, {"Sale", s1, moment}, {"Sale", s2, moment},
		{"Purchase", p2, "2026-01-12T09:00:00Z"}, {"Sale", s3, "2026-01-15T09:00:00Z"}}
	stopQueue(t, e, srv, queue)
	if st := repostCall(t, ts, nil); st["pending"] != float64(5) || st["sequence_from"] != "2026-01-06T09:00:00Z" {
		t.Fatalf("töxtaganda holat = %v", st)
	}
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/repost", map[string]any{"from": "2026-01-01T00:00:00Z"}); resp.StatusCode != http.StatusConflict {
		t.Errorf("navbat ustidan yangi: %d", resp.StatusCode)
	}
	// Hamma qoldiqdan köp sotuv haqiqatan ötmaydi: qoldiq tekşiruvi işlaydi, lekin yolğiz şu hujjat ötkazilmay qoladi.
	setQty(s0, "100")
	if b = repostCall(t, ts, map[string]any{"continue": true}); b["done"] != false || b["pending"] != float64(1) || b["failed"].(map[string]any)["id"] != s0 {
		t.Fatalf("faqat s0 qolişi kerak: %v", b)
	}
	if st := repostCall(t, ts, nil); st["pending"] != float64(1) || st["sequence_from"] != "2026-01-06T09:00:00Z" {
		t.Errorf("bitta hujjat qolganda holat = %v", st)
	}
	setQty(s0, "1")
	if b = repostCall(t, ts, map[string]any{"continue": true}); b["done"] != true {
		t.Fatalf("tuzatilgaç davom: %v", b)
	}
	stopQueue(t, e, srv, queue)
	e.mustPost("Purchase", p2, "2026-01-12T09:00:00Z")
	e.mustPost("Sale", s3, "2026-01-15T09:00:00Z")
	if st := repostCall(t, ts, nil); st["pending"] != float64(3) {
		t.Errorf("banner haqiqiy sonni aytişi kerak (3): %v", st)
	}
	e.mustPost("Sale", s2, moment)
	e.mustPost("Sale", s1, moment)
	e.mustPost("Sale", s0, "2026-01-06T09:00:00Z")
	if st := repostCall(t, ts, nil); st["pending"] != float64(0) || st["sequence_from"] == nil {
		t.Errorf("hammasi ötkazilgan, faqat ketma-ketlik buzilgan bölişi kerak: %v", st)
	}
	// Navbatda ötkazilmagan hujjat yöq - oddiy «Qayta ötkaziş» ham, «Davom etiş» ham işlaydi.
	if b = repostCall(t, ts, map[string]any{}); b["done"] != true || b["reposted"] != float64(5) {
		t.Fatalf("yakuniy: %v", b)
	}
	if st := repostCall(t, ts, nil); st["pending"] != float64(0) || st["sequence_from"] != nil {
		t.Errorf("tugagaç holat = %v", st)
	}
	if p := e.profit(s2); len(p) != 1 || p[0] != "3/450/300" { // p1 = s0 (1) + s1 (2) + s2 (3)
		t.Errorf("s2 tannarxi = %v", p)
	}
}

// Navbat töxtab turganda yozilgan YANGI hujjat ham tartibga kiradi, sanasi özgartirilgan navbat hujjati esa yangi
// sanasi bilan ötadi.
func TestSQLite_Repost_QueueRefreshedOnContinue(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { srv = s })
	runRepostRefresh(t, ts, srv)
}
func TestIntegration_Repost_QueueRefreshedOnContinue(t *testing.T) {
	var srv *Server
	ts := testServerPostgresSavdoWith(t, func(s *Server) { srv = s })
	runRepostRefresh(t, ts, srv)
}

func runRepostRefresh(t *testing.T, ts *httptest.Server, srv *Server) {
	e := newSavdoEnv(t, ts)
	p1 := e.doc("Purchase", "5", "100.00")
	e.mustPost("Purchase", p1, "2026-01-05T09:00:00Z")
	p2 := e.doc("Purchase", "5", "200.00")
	e.mustPost("Purchase", p2, "2026-01-20T09:00:00Z")
	s0 := e.doc("Sale", "6", "300.00")
	e.mustPost("Sale", s0, "2026-01-10T09:00:00Z") // joriy qoldiq yetadi, 10-yanvarda esa 5 ta
	stopQueue(t, e, srv, []queueItem{{"Sale", s0, "2026-01-10T09:00:00Z"}, {"Purchase", p2, "2026-01-20T09:00:00Z"}})
	// Tuzatiş: sotuv sanasi 25-yanvarga suriladi. Navbat turganda yangi arzon kirim (3-yanvar) ötkaziladi.
	resp, cur := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Sale/"+s0, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("s0: %d %v", resp.StatusCode, cur)
	}
	if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/documents/Sale/"+s0, map[string]any{
		"header": map[string]any{"date": "2026-01-25T09:00:00Z"}, "version": cur["header"].(map[string]any)["version"],
	}); resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		t.Fatalf("sana: %d %v", resp.StatusCode, b)
	}
	p0 := e.doc("Purchase", "1", "50.00")
	e.mustPost("Purchase", p0, "2026-01-03T09:00:00Z")

	b := repostCall(t, ts, map[string]any{"continue": true})
	if b["done"] != true {
		t.Fatalf("davom: %v", b)
	}
	if p := e.profit(s0); len(p) != 1 || p[0] != "6/1800/550" { // 1x50 + 5x100
		t.Errorf("tannarx = %v (kutilgan 6/1800/550)", p)
	}
	if got := e.batches(); len(got) != 1 || got["2026-01-20"] != "5/1000" {
		t.Errorf("partiyalar = %v", got)
	}
	if st := repostCall(t, ts, nil); st["pending"] != float64(0) || st["sequence_from"] != nil {
		t.Errorf("tugagaç holat = %v", st)
	}
}

// Sahifa yopilsa ham (sörov konteksti bekor bölgan) qayta ötkaziş oxirigaça boradi: hujjatlar ötkazilgan, navbat va
// buzilgan sana tozalangan. Natija keyin oçilgan sahifada körinadi (`last`). 0.56.2.
func TestSQLite_Repost_PageClosed(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { srv = s })
	runRepostPageClosed(t, ts, srv)
}
func TestIntegration_Repost_PageClosed(t *testing.T) {
	var srv *Server
	ts := testServerPostgresSavdoWith(t, func(s *Server) { srv = s })
	runRepostPageClosed(t, ts, srv)
}

// cancelAfterBody - sörov tanasi öqilgaç kontekstni bekor qiladi: mijoz sörovni yuborib, sahifani yopgan.
type cancelAfterBody struct {
	r      *strings.Reader
	cancel context.CancelFunc
}

func (b cancelAfterBody) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if b.r.Len() == 0 {
		b.cancel()
	}
	return n, err
}

func runRepostPageClosed(t *testing.T, ts *httptest.Server, srv *Server) {
	e := newSavdoEnv(t, ts)
	p1 := e.doc("Purchase", "5", "100.00")
	e.mustPost("Purchase", p1, "2026-01-05T09:00:00Z")
	p2 := e.doc("Purchase", "5", "200.00")
	e.mustPost("Purchase", p2, "2026-01-20T09:00:00Z")
	s0 := e.doc("Sale", "6", "300.00")
	e.mustPost("Sale", s0, "2026-01-10T09:00:00Z")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodPost, ts.URL+"/api/v1/repost", cancelAfterBody{strings.NewReader("{}"), cancel}).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:1"
	req.Host = "127.0.0.1:8080"
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)
	if ctx.Err() == nil {
		t.Fatalf("kontekst bekor bölişi kerak edi: %d %s", rec.Code, rec.Body)
	}
	st := repostCall(t, ts, nil)
	if st["pending"] != float64(0) || st["sequence_from"] != nil || st["running"] != false {
		t.Fatalf("sahifa yopilgaç holat = %v", st)
	}
	last, _ := st["last"].(map[string]any)
	late, _ := last["late"].([]any)
	if last["done"] != true || last["reposted"] != float64(2) || len(late) != 1 || late[0].(map[string]any)["id"] != s0 {
		t.Errorf("last = %v", st["last"])
	}
}

// Ikkinçi işga tuşiriş (sahifa yopilib qayta oçilgan) birinçisi tugaguniça rad etiladi va dastur harakatsiz
// hisoblanmaydi. 0.56.2.
func TestSQLite_Repost_SecondRunRejected(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { srv = s })
	srv.lastSeen.Store(time.Now().Add(-time.Hour).UnixNano())
	if srv.IdleFor() < 30*time.Minute {
		t.Fatal("harakatsiz server kutilgan")
	}
	_ = srv.gate.begin()
	if d := srv.IdleFor(); d != 0 {
		t.Errorf("qayta ötkaziş paytida IdleFor = %v", d)
	}
	if srv.WaitRepost(60 * time.Millisecond) {
		t.Error("WaitRepost tugamagan işni tugadi dedi")
	}
	resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/repost", map[string]any{"continue": true})
	if resp.StatusCode != http.StatusConflict || !strings.Contains(fmt.Sprint(b), "repost_running") {
		t.Errorf("ikkinçi işga tuşiriş: %d %v", resp.StatusCode, b)
	}
	if st := repostCall(t, ts, nil); st["running"] != true {
		t.Errorf("holat = %v", st)
	}
	srv.gate.end()
	if !srv.WaitRepost(time.Second) {
		t.Error("WaitRepost tugagan işni kutib qoldi")
	}
	repostCall(t, ts, map[string]any{"from": "2026-01-01T00:00:00Z"})
	if srv.RepostRunning() {
		t.Error("tugagaç belgi olinmagan")
	}
}

// Bekor bölmaydigan hujjat (öz sanasi yopilgan davrda): keyingi hujjatlar joyiga qaytadi, hujjatning özi ötkazilgan
// holda qoladi va javobda `posted` bilan körsatiladi.
func TestSQLite_Repost_UnpostFails(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { srv = s })
	e := newSavdoEnv(t, ts)
	p1 := e.doc("Purchase", "5", "100.00")
	e.mustPost("Purchase", p1, "2026-02-05T09:00:00Z")
	s1 := e.doc("Sale", "1", "150.00")
	e.mustPost("Sale", s1, "2026-02-10T09:00:00Z")
	s2 := e.doc("Sale", "1", "150.00")
	e.mustPost("Sale", s2, "2026-02-15T09:00:00Z")
	ctx := context.Background()
	_, cur := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Sale/"+s1, nil)
	ver, _ := cur["header"].(map[string]any)["version"].(float64)
	if err := srv.Store.Update(ctx, postgres.DocumentTable("Sale"), s1, map[string]any{"date": time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)}, int64(ver)); err != nil {
		t.Fatal(err)
	}
	if err := srv.Store.(storage.SettingsStore).SetSetting(ctx, storage.SettingLockDate, "2026-01-31"); err != nil {
		t.Fatal(err)
	}
	b := repostCall(t, ts, map[string]any{"from": "2026-02-01T00:00:00Z"})
	fl, _ := b["failed_list"].([]any)
	if b["done"] != false || b["pending"] != float64(0) || b["reposted"] != float64(1) || len(fl) != 1 {
		t.Fatalf("natija = %v", b)
	}
	if f := fl[0].(map[string]any); f["id"] != s1 || f["posted"] != true || f["code"] != "period_locked" || f["number"] == nil {
		t.Errorf("failed = %v", f)
	}
	for _, id := range []string{s1, s2} {
		_, cur := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Sale/"+id, nil)
		if cur["header"].(map[string]any)["posted"] != true {
			t.Errorf("%s ötkazilmagan qoldi", id)
		}
	}
	last, _ := repostCall(t, ts, nil)["last"].(map[string]any)
	if l, _ := last["failed_list"].([]any); len(l) != 1 {
		t.Errorf("last = %v", last)
	}
}

// Natija röyxatida hujjat raqami va qoldiq bor: oddiy foydalanuvçi faqat holatni köradi.
func TestSQLite_Repost_LastOnlyForAdmin(t *testing.T) {
	var srv *Server
	testServerSQLiteSavdoWith(t, func(s *Server) { srv = s })
	if err := srv.Store.(storage.SettingsStore).SetSetting(context.Background(), settingRepostLast, `{"done":true,"late":[{"id":"x"}]}`); err != nil {
		t.Fatal(err)
	}
	for _, admin := range []bool{true, false} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/repost", nil)
		srv.handleRepostStatus(rec, req.WithContext(context.WithValue(req.Context(), principalKey{}, &principal{Name: "u", Admin: admin})))
		if got := strings.Contains(rec.Body.String(), `"late"`); got != admin {
			t.Errorf("admin=%v: %s", admin, rec.Body)
		}
	}
}
