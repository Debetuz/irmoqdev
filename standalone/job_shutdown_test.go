package standalone

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// everyMinute - har daqiqadagi iş: dastur oçilişi bilan boşlanadi.
func everyMinute(script string) fstest.MapFS {
	fs := itemsSchema(false)
	fs["processors/slow.yaml"] = &fstest.MapFile{Data: []byte("kind: processor\nname: Slow\nbackground: true\nscript_inline: |\n  " + strings.ReplaceAll(script, "\n", "\n  ") + "\n")}
	fs["scheduled/tick.yaml"] = &fstest.MapFile{Data: []byte("kind: scheduled_job\nname: Tick\nschedule: \"* * * * *\"\nprocessor: Slow\n")}
	return fs
}

func jobRunning(t *testing.T, url, name string) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		resp, err := http.Get(url + "/api/v1/jobs/" + name)
		if err != nil {
			t.Fatal(err)
		}
		var j map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&j)
		_ = resp.Body.Close()
		if j["running"] == true {
			return
		}
	}
	t.Fatal("iş boşlanmadi")
}

type savedRun struct {
	StartedAt  time.Time `json:"started_at"`
	DurationMs int64     `json:"duration_ms"`
	OK         bool      `json:"ok"`
	Trigger    string    `json:"trigger"`
	Error      string    `json:"error"`
	Created    int       `json:"created"`
}

func savedRuns(t *testing.T, eng *sqlite.Engine, name string) (runs []savedRun) {
	t.Helper()
	v, _, err := eng.Setting(context.Background(), "job_runs:"+name)
	if err != nil {
		t.Fatal(err)
	}
	if v != "" {
		if err := json.Unmarshal([]byte(v), &runs); err != nil {
			t.Fatal(err)
		}
	}
	return runs
}

// endedAfter - iş yopiliş boşlangandan keyin tugagan: aks holda test heç narsani isbotlamaydi.
func (r savedRun) endedAfter(t *testing.T, stopped time.Time) {
	t.Helper()
	if end := r.StartedAt.Add(time.Duration(r.DurationMs) * time.Millisecond); end.Before(stopped) {
		t.Errorf("iş yopilişdan oldin tugadi (%v < %v) - uni uzunroq qiling", end, stopped)
	}
}

func openDB(t *testing.T, path string) *sqlite.Engine {
	t.Helper()
	eng, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	return eng
}

// O80: dastur yopilganda ketayotgan işning tugaşi kutiladi. Avval u uzilar, tarixda izi qolmasdi, `job_last` esa yozilgani
// uçun keyingi jadval vaqtigaça qayta urinilmasdi.
func TestRun_ShutdownWaitsForJob(t *testing.T) {
	old := jobGrace
	jobGrace = time.Minute
	defer func() { jobGrace = old }()
	db := filepath.Join(testutil.TempDir(t), "app.db")
	gate, release := heldAnswer(t)
	fs := everyMinute("http.get(\"" + gate + "\")\ncatalogs.Items.add({title: \"tungi\"})")
	fs["app.yaml"] = &fstest.MapFile{Data: []byte("kind: app\nhttp_allowed_domains: [127.0.0.1]\n")}
	url, stop := startApp(t, fs, db)
	jobRunning(t, url, "Tick")
	go releaseAtStop(url, release)
	stopped := time.Now()
	if err := stop(); err != nil {
		t.Fatalf("yopiliş: %v", err)
	}
	eng := openDB(t, db)
	if runs := savedRuns(t, eng, "Tick"); len(runs) != 1 || !runs[0].OK || runs[0].Created != 1 || runs[0].Trigger != "schedule" {
		t.Errorf("tarix: %+v", runs)
	} else {
		runs[0].endedAfter(t, stopped)
	}
	var n int
	if err := eng.DB().QueryRow("SELECT count(*) FROM catalog_items").Scan(&n); err != nil || n != 1 {
		t.Errorf("iş natijasi yozilişi kerak: %d %v", n, err)
	}
}

// Muddatda ulgurmagan iş töxtatiladi: heç narsa yozilmaydi, tarixda sababi qoladi.
func TestRun_ShutdownStopsLongJob(t *testing.T) {
	old := jobGrace
	jobGrace = 50 * time.Millisecond
	defer func() { jobGrace = old }()
	db := filepath.Join(testutil.TempDir(t), "app.db")
	url, stop := startApp(t, everyMinute("catalogs.Items.add({title: \"tungi\"})\nfor true {}"), db)
	jobRunning(t, url, "Tick")
	if err := stop(); err != nil {
		t.Fatalf("yopiliş: %v", err)
	}
	eng := openDB(t, db)
	if runs := savedRuns(t, eng, "Tick"); len(runs) != 1 || runs[0].OK || !strings.Contains(runs[0].Error, "dastur yopil") {
		t.Errorf("tarix: %+v", runs)
	}
	var n int
	if err := eng.DB().QueryRow("SELECT count(*) FROM catalog_items").Scan(&n); err != nil || n != 0 {
		t.Errorf("töxtatilgan iş yozmasligi kerak: %d %v", n, err)
	}
}

// Jadval böyiça boşlangan qayta ötkaziş yarmida uzilmaydi: oçiq sörov bölmagani uçun avval u kutilmasdi (sörov bilan
// boşlangani - TestRun_ShutdownWaitsForRepost).
func TestRun_ShutdownWaitsForRepostJob(t *testing.T) {
	old := jobGrace
	jobGrace = 10 * time.Millisecond
	defer func() { jobGrace = old }()
	db := filepath.Join(testutil.TempDir(t), "savdo.db")
	url, stop := startApp(t, savdoFS(t), db)
	c := compatClient{t, url}
	compatScenario(c)
	cp, wh, item := c.list("/api/v1/catalogs/Counterparties")[0]["id"], c.list("/api/v1/catalogs/Warehouses")[0]["id"], c.list("/api/v1/catalogs/Items")[0]["id"]
	const n = 60
	for i := 0; i < n; i++ {
		p := c.do("POST", "/api/v1/documents/Purchase", map[string]any{"header": map[string]any{"supplier": cp, "warehouse": wh},
			"sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": "1", "price": "100.00", "amount": "100.00", "vat_rate": "0", "vat_amount": "0.00"}}}})["id"]
		c.do("POST", fmt.Sprintf("/api/v1/documents/Purchase/%v/post", p), map[string]any{"period": fmt.Sprintf("2026-12-01T10:%02d:00Z", i)})
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	eng, err := sqlite.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if err := eng.SetSetting(context.Background(), "sequence_from", "2026-11-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	_ = eng.Close()

	job := fstest.MapFS{"scheduled/zz_repost.yaml": &fstest.MapFile{Data: []byte("kind: scheduled_job\nname: ZzRepost\nschedule: \"* * * * *\"\naction: repost\n")}}
	url, stop = startApp(t, metadata.NewOverlayFS(savdoFS(t), job), db)
	c = compatClient{t, url}
	for i := 0; c.do("GET", "/api/v1/repost", nil)["running"] != true; i++ {
		if i > 2000 {
			t.Fatal("qayta ötkaziş boşlanmadi")
		}
	}
	stopped := time.Now()
	if err := stop(); err != nil {
		t.Fatalf("yopiliş: %v", err)
	}
	eng = openDB(t, db)
	var posted int
	if err := eng.DB().QueryRow("SELECT count(*) FROM document_purchase WHERE posted = 1").Scan(&posted); err != nil {
		t.Fatal(err)
	}
	if posted != n+1 {
		t.Errorf("ötkazilgan kirimlar = %d (kutilgan %d)", posted, n+1)
	}
	if q, _, _ := eng.Setting(context.Background(), "repost_queue"); q != "" {
		t.Errorf("navbat qoldi: %.80s", q)
	}
	if runs := savedRuns(t, eng, "ZzRepost"); len(runs) != 1 || !runs[0].OK {
		t.Errorf("tarix: %+v", runs)
	} else {
		runs[0].endedAfter(t, stopped)
	}
}

// Reglament işi yöq, faqat jadvalli dataset bor: ilgari jadval umuman boşlanmasdi.
func TestRun_DatasetScheduleWithoutJobs(t *testing.T) {
	fs := itemsSchema(false)
	fs["app.yaml"] = &fstest.MapFile{Data: []byte("kind: app\nhttp_endpoints:\n  - {name: shop}\n")}
	fs["datasets/shop.yaml"] = &fstest.MapFile{Data: []byte("kind: dataset\nname: Shop\nsource: http\nhttp: {endpoint: shop, path: /sales}\nrefresh: \"* * * * *\"\nfields:\n  - {name: name, type: string, length: 50}\nmeasures:\n  n: COUNT(*)\n")}
	db := filepath.Join(testutil.TempDir(t), "app.db")
	url, stop := startApp(t, fs, db)
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		resp, err := http.Get(url + "/api/v1/bi/datasets/Shop")
		if err != nil {
			t.Fatal(err)
		}
		var st struct {
			Snapshot struct {
				Error string `json:"error"`
			} `json:"snapshot"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&st)
		_ = resp.Body.Close()
		if st.Snapshot.Error != "" { // manzil sozlanmagan: urinişning özi yetarli
			break
		}
		if time.Now().After(end) {
			t.Fatal("jadval böyiça yangilaş boşlanmadi")
		}
	}
	if err := stop(); err != nil {
		t.Fatalf("yopiliş: %v", err)
	}
}

// Yangilaşda eski jarayon iş tugaşini kutadi, lekin nazoratçi muddatidan oşmaydi.
func TestWaitUpdateExit(t *testing.T) {
	left := 3
	waitUpdateExit(func() string {
		if left--; left > 0 {
			return "band"
		}
		return ""
	}, 0, time.Minute)
	if left != 0 {
		t.Errorf("iş tugamasdan çiqdi: %d", left)
	}
	start := time.Now()
	waitUpdateExit(func() string { return "band" }, 0, 50*time.Millisecond)
	if d := time.Since(start); d < 50*time.Millisecond || d > 5*time.Second {
		t.Errorf("çegara: %v", d)
	}
}

// runBackground - Slow işlovi foydalanuvçi sörovi bilan fonda boşlanadi.
func runBackground(t *testing.T, url string) {
	t.Helper()
	resp, err := http.Post(url+"/api/v1/processors/Slow/run", "application/json", strings.NewReader(`{"params":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var j map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&j); err != nil || resp.StatusCode != http.StatusAccepted {
		t.Fatalf("fon işi: %d %v %v", resp.StatusCode, j, err)
	}
	st, err := http.Get(fmt.Sprintf("%s/api/v1/background/%v", url, j["job"]))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Body.Close()
	if err := json.NewDecoder(st.Body).Decode(&j); err != nil || j["state"] != "running" {
		t.Fatalf("fon işi ketmayapti: %v %v", j, err)
	}
}

// heldAnswer - javobi release gaça uşlab turiladigan manzil: işlov uni kutadi, şuning uçun iş protsessor tezligidan qatʼi nazar
// yopiliş boşlangandan keyin tugaydi.
func heldAnswer(t *testing.T) (url string, release func()) {
	hold := make(chan struct{})
	release = sync.OnceFunc(func() { close(hold) })
	gate := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-hold }))
	t.Cleanup(gate.Close)
	t.Cleanup(release) // Close javobni kutadi: test yarmida yiqilsa ham oçilsin
	return gate.URL, release
}

// releaseAtStop - yangi ulaniş olinmay qolgaç (yopiliş boşlandi) release ni çaqiradi.
func releaseAtStop(url string, release func()) {
	defer release()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		resp, err := http.Get(url + "/api/v1/schema")
		if err != nil {
			return
		}
		_ = resp.Body.Close()
	}
}

// O92: foydalanuvçi boşlagan fon işi ham baza yopilişidan oldin tugaydi. Avval u kutilmasdi, natijasi yöqolardi.
func TestRun_ShutdownWaitsForBackground(t *testing.T) {
	gate, release := heldAnswer(t)
	for _, c := range []struct {
		name, script string
		grace        time.Duration
		items        int
	}{
		{"kutiladi", "http.get(\"" + gate + "\")\ncatalogs.Items.add({title: \"fon\"})", time.Minute, 1},
		{"ulgurmasa töxtatiladi", "catalogs.Items.add({title: \"fon\"})\nfor true {}", 50 * time.Millisecond, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			old := jobGrace
			jobGrace = c.grace
			defer func() { jobGrace = old }()
			fs := everyMinute(c.script)
			delete(fs, "scheduled/tick.yaml")
			fs["app.yaml"] = &fstest.MapFile{Data: []byte("kind: app\nhttp_allowed_domains: [127.0.0.1]\n")}
			db := filepath.Join(testutil.TempDir(t), "app.db")
			url, stop := startApp(t, fs, db)
			runBackground(t, url)
			if c.items > 0 {
				go releaseAtStop(url, release)
			}
			if err := stop(); err != nil {
				t.Fatalf("yopiliş: %v", err)
			}
			var n int
			if err := openDB(t, db).DB().QueryRow("SELECT count(*) FROM catalog_items").Scan(&n); err != nil || n != c.items {
				t.Errorf("yozilgan elementlar: %d %v, kutilgan %d", n, err, c.items)
			}
		})
	}
}
