package api

import (
	"context"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Davr yopuvçi hujjat tahriri: taqiqlaş sanasi avval qaytariladi, keyin yana qöyiladi - bitta tranzaksiyada.

func closeReg(t *testing.T) *metadata.SchemaRegistry {
	doc := func(name, extra string) *fstest.MapFile {
		return rvFile("kind: document\nname: " + name + "\n" + extra + "header:\n  - {name: key, type: string, length: 10}\npost_info_registers: [Uniq]\n" +
			"script_inline: |\n  if header.key == \"yomon\" { reject(\"kalit yaramaydi\") }\n  records.Uniq.add({k: header.key, v: 1})\n")
	}
	return rvLoad(t, fstest.MapFS{
		"documents/close.yaml":            doc("Close", "closes_period: true\n"),
		"documents/memo.yaml":             doc("Memo", ""),
		"information_registers/uniq.yaml": rvFile("kind: information_register\nname: Uniq\nperiodic: false\nrecorder: true\ndimensions:\n  - {name: k, type: string, length: 10}\nfields:\n  - {name: v, type: int}\n"),
	})
}

func closeBody(date, key string) map[string]any {
	return map[string]any{"header": map[string]any{"date": date, "key": key}}
}

func (e *repostEnv) lockDate() string {
	e.t.Helper()
	d, _ := e.ok("GET", "settings/lock-date", nil)["date"].(string)
	return d
}

// Sozlamalar qulfi Commit oldidan olinadi (AGENTS 86). Avval tahrir uni boşida olardi: şu paytda ötkazilayotgan har bir hujjat
// tahrir tugaşini kutardi, maʼlumot registriga öşa kalitni yozgani esa tahrir bilan bir-birini kutib qolardi.
func TestEdit_ClosingDoesNotBlockPosting(t *testing.T) {
	pgOnly(t) // SQLite'da yozuvçi bitta: ikkinçi ötkaziş tahrir tugagaç boşlanadi
	for _, tc := range []struct {
		name, memo string
		code       int // tahrir javobi
	}{{"boşqa kalit", "b", 200}, {"öşa kalit", "c", 409}} {
		t.Run(tc.name, func(t *testing.T) {
			var srv *Server
			ts := testServerPostgresReg(t, closeReg(t), nil, func(s *Server) { srv = s })
			e := &repostEnv{t: t, ts: ts, srv: srv}
			db, _ := storeDB(srv)
			id := e.newPosted("Close", closeBody("2026-02-28T10:00:00Z", "a"))
			memo := e.create("documents/Memo", closeBody("2026-03-05T10:00:00Z", tc.memo))
			restarts, inTime, done := 0, false, make(chan int, 1)
			srv.editTest.restarted = func() { restarts++ }
			srv.editPause = func() { // eski holat bekor qilingan, yangi harakatlar hali yozilmagan
				if restarts > 0 {
					return
				}
				go func() {
					c, r := callCtx(context.Background(), "POST", ts.URL+"/api/v1/documents/Memo/"+memo+"/post", map[string]any{})
					if c != 200 {
						t.Errorf("ikkinçi hujjat: %d %v", c, r)
					}
					done <- c
				}()
				for until := time.Now().Add(5 * time.Second); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
					var n int
					if len(done) > 0 {
						inTime = true
						return
					}
					if err := db.QueryRow("SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&n); err != nil || n > 0 {
						return
					}
				}
			}
			c, r := e.call("POST", "documents/Close/"+id+"/repost", closeBody("2026-02-28T10:00:00Z", "c"))
			<-done
			if !inTime {
				t.Error("ikkinçi hujjat tahrir tugaşini kutdi")
			}
			if c != tc.code || restarts != 0 {
				t.Errorf("tahrir: %d %v, qaytadan boşlaş %d", c, r, restarts)
			}
			if d := e.lockDate(); d != "2026-02-28" {
				t.Errorf("taqiqlaş sanasi: %q", d)
			}
			want := map[int]string{200: "c", 409: "a"}[tc.code]
			if h := e.get("Close", id); h["posted"] != true || h["key"] != want {
				t.Errorf("hujjat: %v", h)
			}
		})
	}
}

// Sana qaytarilib, yangi hujjat sanasiga qöyiladi; rad etilgan tahrir unga tegmaydi, bekor qiliş esa avvalgisini tiklaydi.
func TestEdit_ClosingMovesLockDate(t *testing.T) {
	eachStore(t, closeReg, func(t *testing.T, e *repostEnv, pg bool) {
		first := e.newPosted("Close", closeBody("2026-01-31T10:00:00Z", "a"))
		id := e.newPosted("Close", closeBody("2026-02-28T10:00:00Z", "b"))
		edit := func(date, key string, code int, lock string) {
			t.Helper()
			if c, r := e.call("POST", "documents/Close/"+id+"/repost", closeBody(date, key)); c != code {
				t.Errorf("%s %s: %d %v, kutilgan %d", date, key, c, r, code)
			}
			if d := e.lockDate(); d != lock {
				t.Errorf("%s %s: taqiqlaş sanasi %q, kutilgan %q", date, key, d, lock)
			}
		}
		edit("2026-03-31T10:00:00Z", "b", 200, "2026-03-31") // keyinga
		edit("2026-02-15T10:00:00Z", "c", 200, "2026-02-15") // oldinga: öz sanasi töqiq emas
		edit("2026-01-31T10:00:00Z", "c", 409, "2026-02-15") // avvalgi yopiliş içida
		if c, _ := e.call("POST", "documents/Close/"+id+"/repost", closeBody("2026-02-20T10:00:00Z", "yomon")); c == 200 {
			t.Error("rad etilişi kerak edi")
		}
		if d := e.lockDate(); d != "2026-02-15" {
			t.Errorf("rad etilgan tahrirdan keyin: %q", d)
		}
		if c, r := e.call("POST", "documents/Close/"+first+"/repost", closeBody("2026-01-31T10:00:00Z", "z")); c != 409 || r["code"] != "period_locked" {
			t.Errorf("keyingi davr yopilgan: %d %v", c, r)
		}
		e.call("POST", "documents/Close/"+id+"/unpost", map[string]any{})
		if d := e.lockDate(); d != "2026-01-31" {
			t.Errorf("bekor qilingaç: %q", d)
		}
		e.call("POST", "documents/Close/"+first+"/unpost", map[string]any{})
		if d := e.lockDate(); d != "" {
			t.Errorf("ikkalasi bekor qilingaç: %q", d)
		}
	})
}

// Tahrir ketayotganda sana keyinga surildi yoki ketma-ketlik buzildi: tahrir qaytadan boşlanib, buni köradi va rad etiladi.
func TestEdit_ClosingSettingsMeanwhile(t *testing.T) {
	pgOnly(t)
	for _, tc := range []struct {
		name, key, value, code string
	}{
		{"sana", storage.SettingLockDate, "2026-03-31", "period_locked"},
		{"ketma-ketlik", storage.SettingSequenceFrom, "2026-02-10T00:00:00Z", "sequence_broken"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var srv *Server
			ts := testServerPostgresReg(t, closeReg(t), nil, func(s *Server) { srv = s })
			e := &repostEnv{t: t, ts: ts, srv: srv}
			id := e.newPosted("Close", closeBody("2026-02-28T10:00:00Z", "a"))
			edit := func(key string) (int, map[string]any) {
				return e.call("POST", "documents/Close/"+id+"/repost", closeBody("2026-02-28T10:00:00Z", key))
			}
			restarts, steps, at, set := 0, 0, 0, false
			srv.editTest.restarted = func() { restarts++ }
			srv.editTest.fault = func() error {
				if steps++; steps != at {
					return nil
				}
				set = true
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				if err := srv.Store.(storage.SettingsStore).SetSetting(ctx, tc.key, tc.value); err != nil {
					t.Errorf("sozlama yozilmadi: %v", err)
				}
				return nil
			}
			if c, r := edit("a"); c != 200 {
				t.Fatalf("%d %v", c, r)
			}
			at, steps = steps, 0 // oxirgi amaldan keyin: hamma tekşiruv ötgan, Commit hali yöq
			c, r := edit("b")
			if !set || c != 409 || r["code"] != tc.code || restarts != 1 {
				t.Errorf("%d %v, qaytadan boşlaş %d, yozildi %v", c, r, restarts, set)
			}
			if h := e.get("Close", id); h["posted"] != true || h["key"] != "a" {
				t.Errorf("hujjat: %v", h)
			}
		})
	}
}
