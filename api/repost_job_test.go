package api

import (
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// Oy yopişdan qayta ötkazişga yöl va jadval böyiça tiklaş (0.59).
func repostJobFS(fs fstest.MapFS) {
	namedBatches(fs)
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	fs["documents/monthend.yaml"] = f("kind: document\nname: MonthEnd\ncloses_period: true\nheader:\n  - {name: note, type: string, length: 50, optional: true}\n")
	fs["scheduled/night.yaml"] = f("kind: scheduled_job\nname: NightRepost\nschedule: \"30 2 * * *\"\naction: repost\n")
}

func brokenJanuary(e *repostEnv) (jan, feb string) {
	e.t.Helper()
	e.receipt("b0", "10", "2026-01-02T09:00:00Z")
	e.receipt("b1", "10", "2026-01-05T09:00:00Z")
	feb = e.doc("Sale", "8", "2026-02-10T09:00:00Z", true)
	jan = e.doc("Sale", "5", "2026-01-31T18:00:00Z", true)
	return jan, feb
}

func TestSQLite_RepostMonthEndInfo(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteReg(t, repostReg(t, repostJobFS), nil, func(s *Server) { srv = s })
	e := newRepostEnv(t, ts, srv)
	brokenJanuary(e)
	end := e.create("documents/MonthEnd", map[string]any{"header": map[string]any{"date": "2026-01-31T23:59:59Z"}})
	code, b := e.call("POST", "documents/MonthEnd/"+end+"/post", map[string]any{})
	info, _ := b["info"].(map[string]any)
	if code != http.StatusConflict || b["code"] != "sequence_broken" || info["sequence_from"] != "2026-01-31T18:00:00Z" || info["sequence_to"] != "2026-01-31" {
		t.Fatalf("%d %v", code, b)
	}
	if code, b := e.call("POST", "repost", map[string]any{"to": info["sequence_to"]}); code != 200 || b["done"] != true {
		t.Fatalf("oy oxirigaça: %d %v", code, b)
	}
	if code, b := e.call("POST", "documents/MonthEnd/"+end+"/post", map[string]any{}); code != 200 {
		t.Errorf("oy yopilmadi: %d %v", code, b)
	}
}

func TestSQLite_RepostJob(t *testing.T) {
	var srv *Server
	now := time.Date(2026, 3, 1, 2, 30, 5, 0, time.UTC)
	ts := testServerSQLiteReg(t, repostReg(t, repostJobFS), func() time.Time { return now }, func(s *Server) { srv = s })
	e := newRepostEnv(t, ts, srv)
	last := func() map[string]any {
		t.Helper()
		_, j := e.call("GET", "jobs/NightRepost", nil)
		if j["action"] != "repost" {
			t.Fatalf("iş: %v", j)
		}
		r, _ := j["last_run"].(map[string]any)
		return r
	}
	logOf := func(r map[string]any) string {
		var out []string
		l, _ := r["log"].([]any)
		for _, x := range l {
			out = append(out, x.(string))
		}
		return strings.Join(out, "\n")
	}

	// Buzilmagan bölsa heç narsa qilinmaydi, bu xato ham emas.
	srv.tickJobs(t.Context()).Wait()
	if r := last(); r["ok"] != true || r["created"] != float64(0) || !strings.Contains(logOf(r), "buzilmagan") {
		t.Errorf("buzilmagan: %v", r)
	}

	jan, feb := brokenJanuary(e)
	now = now.AddDate(0, 0, 1)
	srv.tickJobs(t.Context()).Wait()
	if r := last(); r["ok"] != true || r["trigger"] != "schedule" || !strings.Contains(logOf(r), "2 ta hujjat") {
		t.Errorf("tiklaş: %v", r)
	}
	if e.batchOf(jan) != "b0" || e.batchOf(feb) != "b1" || e.broken() != "" {
		t.Errorf("jan %s, feb %s, belgi %q", e.batchOf(jan), e.batchOf(feb), e.broken())
	}

	// Qöl bilan ham; ötmay qolgan hujjat bölsa iş xatosi sababi bilan tarixda.
	bad := e.doc("Sale", "99", "2026-01-20T09:00:00Z", false)
	queue := `{"from":"2026-01-20T09:00:00Z","items":[{"doc":"Sale","id":"` + bad + `","period":"2026-01-20T09:00:00Z"}]}`
	if err := srv.setJobSetting(t.Context(), settingRepostQueue, queue); err != nil {
		t.Fatal(err)
	}
	code, r := e.call("POST", "jobs/NightRepost/run", nil)
	if msg, _ := r["error"].(string); code != 200 || r["ok"] != false || !strings.Contains(msg, "1 ta hujjat") || !strings.Contains(logOf(r), "partiya yetmadi") {
		t.Errorf("ötmagan hujjat: %d %v", code, r)
	}
}
