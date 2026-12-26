package api

import (
	"fmt"
	"net/http"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Rol taqiq sanasi (0.59, storage/rolelock.go): umumiy sana hammaga, rol sanasi - faqat şu roldagilarga, undan keyinroq
// bölsa. Bugun - 2026-03-20 (pastNow).

func roleLockFS() fstest.MapFS {
	fs := errInfoFS()
	for name := range fs {
		if len(name) > 6 && name[:6] == "roles/" {
			delete(fs, name)
		}
	}
	for _, name := range []string{"Oper", "Chief", "Helper"} {
		fs["roles/"+name+".yaml"] = &fstest.MapFile{Data: []byte("kind: role\nname: " + name + "\nsynonyms: {ru: \"" + name + " RU\"}\npermissions:\n  catalogs:\n    \"*\": [read]\n" +
			"  documents:\n    \"*\": [read, write, post]\n  info_registers:\n    \"*\": [read, write]\n")}
	}
	fs["documents/close.yaml"] = &fstest.MapFile{Data: []byte("kind: document\nname: Close\ncloses_period: true\nheader:\n  - {name: note, type: string, length: 20, optional: true}\n")}
	fs["info_registers/rates.yaml"] = &fstest.MapFile{Data: []byte("kind: information_register\nname: Rates\nperiodic: true\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\nfields:\n  - {name: rate, type: decimal, precision: 18, scale: 2}\n")}
	return fs
}

func roleLockServer(t *testing.T, pg bool) *rightsEnv {
	t.Helper()
	e := &rightsEnv{pastEnv: pastServer(t, pg, roleLockFS()), tokens: map[string]string{}}
	e.item = e.pastEnv.item("Un")
	e.pastEnv.post("Receipt", "2026-01-01T09:00:00Z", e.item, "1000")
	const pw = "correct-horse-1"
	for _, u := range [][]string{{"boss", "admin"}, {"oper", "Oper"}, {"chief", "Chief"}, {"both", "Oper", "Chief"}, {"mixed", "Oper", "Helper"}, {"helper", "Helper"}, {"bossoper", "admin", "Oper"}} {
		code, b := rbacCall(t, "POST", e.base+"/api/v1/users", e.token, map[string]any{"name": u[0], "password": pw, "roles": u[1:]})
		if code >= 300 {
			t.Fatalf("user %s: %d %v", u[0], code, b)
		}
		e.tokens[u[0]], _ = e.call("POST", "auth/login", map[string]any{"username": u[0], "password": pw}, 200)["token"].(string)
		if e.token == "" {
			e.token = e.tokens[u[0]]
		}
	}
	return e
}

// try - amal foydalanuvçi nomidan. lock - kutilgan taqiq sanasi ("" - bajariladi), byRole - taqiq roldan kelgan.
func (e *rightsEnv) try(user, what, method, path string, body map[string]any, lock string, byRole bool) map[string]any {
	e.t.Helper()
	if body == nil {
		body = map[string]any{}
	}
	code, b := rbacCall(e.t, method, e.base+"/api/v1/"+path, e.tokens[user], body)
	if lock == "" {
		if code >= 300 {
			e.t.Errorf("%s, %s: %d %v", user, what, code, b)
		}
		return b
	}
	info, _ := b["info"].(map[string]any)
	got, _ := info["lock_by_role"].(bool)
	if code != http.StatusConflict || b["code"] != "period_locked" || info["lock_date"] != lock || got != byRole {
		e.t.Errorf("%s, %s: %d %v; kutilgan 409, sana %s, roldan %v", user, what, code, b, lock, byRole)
	}
	return b
}

func day(d string) string { return d + "T09:00:00Z" }

func TestRoleLock(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		e := roleLockServer(t, pg)
		put := func(want int, body map[string]any) map[string]any {
			t.Helper()
			return e.call("PUT", "settings/lock-date", body, want)
		}
		put(200, map[string]any{"date": "2026-01-31", "roles": map[string]any{"Oper": map[string]any{"kind": "days", "n": 1}, "Chief": map[string]any{"kind": "month"}}})

		until := map[string]any{}
		st := e.call("GET", "settings/lock-date", nil, 200)
		for _, r := range st["roles"].([]any) {
			m := r.(map[string]any)
			until[m["name"].(string)] = fmt.Sprint(m["kind"], " ", m["until"])
		}
		if st["date"] != "2026-01-31" || fmt.Sprint(until) != "map[Chief:month 2026-02-28 Helper: <nil> Oper:days 2026-03-19]" {
			t.Errorf("GET: %v, %v", st["date"], until)
		}

		// ötkaziş: foydalanuvçi -> sana -> kutilgan taqiq
		for _, c := range []struct {
			user, date, lock string
			byRole           bool
		}{
			{"oper", "2026-03-20", "", false},
			{"oper", "2026-03-19", "2026-03-19", true},
			{"oper", "2026-01-31", "2026-03-19", true}, // ikkalasi yopadi: kattasi aytiladi
			{"chief", "2026-03-19", "", false},
			{"chief", "2026-03-01", "", false},
			{"chief", "2026-02-28", "2026-02-28", true},
			{"both", "2026-03-19", "", false}, // sanasi bor rollardan eng yumşog'i
			{"both", "2026-02-28", "2026-02-28", true},
			{"mixed", "2026-03-19", "2026-03-19", true}, // sanasi yöq rol taqiqni olib taşlamaydi
			{"helper", "2026-02-01", "", false},
			{"helper", "2026-01-31", "2026-01-31", false},
			{"boss", "2026-02-01", "", false},
			{"bossoper", "2026-02-01", "", false}, // administratorga faqat umumiy sana
			{"bossoper", "2026-01-31", "2026-01-31", false},
		} {
			e.try(c.user, "ötkaziş "+c.date, "POST", "documents/Sale/"+e.draft(day(c.date))+"/post", nil, c.lock, c.byRole)
		}

		// ötkazilgan hujjat: bekor qiliş, belgilaş, özgartiriş; qoralama - tegişli emas
		old := e.posted(day("2026-03-18"))
		e.try("oper", "bekor qiliş", "POST", "documents/Sale/"+old+"/unpost", nil, "2026-03-19", true)
		e.try("oper", "belgilaş", "POST", "documents/Sale/"+old+"/deletion-mark", map[string]any{"deleted": true}, "2026-03-19", true)
		e.try("oper", "özgartiriş", "POST", "documents/Sale/"+old+"/repost", e.body(day("2026-03-20"), e.item, "2"), "2026-03-19", true)
		e.state("taqiqdan keyin", old, true, false, day("2026-03-18"))
		now := e.posted(day("2026-03-20"))
		e.try("oper", "keçagi kunga köçiriş", "POST", "documents/Sale/"+now+"/repost", e.body(day("2026-03-19"), e.item, "2"), "2026-03-19", true)
		e.state("köçirilmadi", now, true, false, day("2026-03-20"))
		e.try("chief", "özgartiriş", "POST", "documents/Sale/"+old+"/repost", e.body(day("2026-03-18"), e.item, "2"), "", false)
		e.try("chief", "bekor qiliş", "POST", "documents/Sale/"+old+"/unpost", nil, "", false)

		// davriy maʼlumot registri
		rate := func(d string) map[string]any {
			return map[string]any{"item": e.item, "rate": "1.00", "period": d + "T00:00:00Z"}
		}
		e.try("oper", "kurs", "POST", "info-registers/Rates", rate("2026-03-19"), "2026-03-19", true)
		e.try("oper", "kurs bugun", "POST", "info-registers/Rates", rate("2026-03-20"), "", false)
		e.try("chief", "kurs", "POST", "info-registers/Rates", rate("2026-03-19"), "", false)

		// Umumiy sana rol sanasidan ötdi: u işlaydi, rol qoidasi (yangi sana yuborilsa ham) saqlanadi.
		put(200, map[string]any{"date": "2026-03-10"})
		e.try("chief", "umumiy sana", "POST", "documents/Sale/"+e.draft(day("2026-03-10"))+"/post", nil, "2026-03-10", false)
		e.try("oper", "rol sanasi", "POST", "documents/Sale/"+e.draft(day("2026-03-10"))+"/post", nil, "2026-03-19", true)
	})
}

// Davr yopuvçi hujjat umumiy sanani suradi; rol sanasi uni ötkazişga ham, bekor qilişga ham tegişli.
func TestRoleLock_PeriodClose(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		e := roleLockServer(t, pg)
		set := func(chief map[string]any) {
			t.Helper()
			e.call("PUT", "settings/lock-date", map[string]any{"date": "", "roles": map[string]any{"Oper": map[string]any{"kind": "days", "n": 1}, "Chief": chief}}, 200)
		}
		mk := func() string {
			return e.mk("documents/Close", map[string]any{"header": map[string]any{"date": day("2026-02-28")}})
		}
		id := mk()
		set(map[string]any{"kind": "month"})
		e.try("chief", "muhlatsiz yopiş", "POST", "documents/Close/"+id+"/post", nil, "2026-02-28", true)
		set(map[string]any{"kind": "month", "n": 20}) // 20-martgaça fevral oçiq
		e.try("chief", "yopiş", "POST", "documents/Close/"+id+"/post", nil, "", false)
		if d := e.call("GET", "settings/lock-date", nil, 200)["date"]; d != "2026-02-28" {
			t.Errorf("yopişdan keyin umumiy sana: %v", d)
		}
		e.try("chief", "yopilgan davr", "POST", "documents/Sale/"+e.draft(day("2026-02-28"))+"/post", nil, "2026-02-28", false)
		e.try("oper", "yopişni bekor qiliş", "POST", "documents/Close/"+id+"/unpost", nil, "2026-03-19", true)
		e.try("oper", "yopişni belgilaş", "POST", "documents/Close/"+id+"/deletion-mark", map[string]any{"deleted": true}, "2026-03-19", true)
		e.try("chief", "yopişni bekor qiliş", "POST", "documents/Close/"+id+"/unpost", nil, "", false)
		if d := e.call("GET", "settings/lock-date", nil, 200)["date"]; d != "" {
			t.Errorf("qayta oçilgandan keyin umumiy sana: %v", d)
		}
	})
}

func TestRoleLock_Settings(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		e := roleLockServer(t, pg)
		put := func(want int, date string, roles map[string]any) map[string]any {
			t.Helper()
			body := map[string]any{"date": date}
			if roles != nil {
				body["roles"] = roles
			}
			return e.call("PUT", "settings/lock-date", body, want)
		}
		rule := func(name string) map[string]any {
			t.Helper()
			for _, r := range e.call("GET", "settings/lock-date", nil, 200)["roles"].([]any) {
				if m := r.(map[string]any); m["name"] == name {
					return m
				}
			}
			t.Fatalf("rol yöq: %s", name)
			return nil
		}
		fixed := map[string]any{"kind": "date", "date": "2026-02-10"}

		// Rol sanasi umumiydan erta bölmaydi: hammasi rad etiladi, umumiy sana ham yozilmaydi.
		b := put(400, "2026-02-15", map[string]any{"Chief": fixed})
		info, _ := b["info"].(map[string]any)
		if info["role_early"] != "Chief" || info["lock_date"] != "2026-02-15" {
			t.Errorf("erta rol sanasi: %v", b)
		}
		if d := e.call("GET", "settings/lock-date", nil, 200)["date"]; d != "" {
			t.Errorf("rad etilgan sozlama yozildi: %v", d)
		}
		put(200, "2026-02-10", map[string]any{"Chief": fixed}) // teng - mumkin
		// Umumiy sana keyin ötib ketsa, özgarmagan rol sanasi xalaqit bermaydi.
		put(200, "2026-03-01", map[string]any{"Chief": fixed})
		if m := rule("Chief"); m["kind"] != "date" || m["date"] != "2026-02-10" || m["until"] != "2026-02-10" {
			t.Errorf("Chief: %v", m)
		}
		put(200, "2026-03-02", nil)
		if m := rule("Chief"); m["kind"] != "date" {
			t.Errorf("roles yuborilmasa rol qoidasi saqlanadi: %v", m)
		}
		for what, r := range map[string]map[string]any{
			"yöq rol":        {"Ghost": fixed},
			"admin":          {"admin": fixed},
			"notögri tur":    {"Chief": map[string]any{"kind": "week"}},
			"notögri kun":    {"Chief": map[string]any{"kind": "days", "n": 0}},
			"notögri sana":   {"Chief": map[string]any{"kind": "date", "date": "10.02.2026"}},
			"notögri muhlat": {"Chief": map[string]any{"kind": "month", "n": 40}},
		} {
			if b := put(400, "2026-03-02", r); b["code"] != "invalid_request" {
				t.Errorf("%s: %v", what, b)
			}
		}
		put(200, "", map[string]any{"Chief": map[string]any{"kind": ""}})
		if m := rule("Chief"); m["kind"] != "" || m["until"] != nil {
			t.Errorf("qoida olib taşlanmadi: %v", m)
		}

		// Oddiy foydalanuvçi rollar röyxatini körmaydi va özgartira olmaydi.
		if _, b := rbacCall(t, "GET", e.base+"/api/v1/settings/lock-date", e.tokens["oper"], nil); b["supported"] != true || b["roles"] != nil {
			t.Errorf("oper GET: %v", b)
		}
		if code, _ := rbacCall(t, "PUT", e.base+"/api/v1/settings/lock-date", e.tokens["oper"], map[string]any{"date": ""}); code != http.StatusForbidden {
			t.Errorf("oper PUT: %d", code)
		}
	})
}

// "Keçagi kun" har kuni özi suriladi.
func TestRoleLock_Rolls(t *testing.T) {
	reg, err := metadata.LoadFS(roleLockFS(), ".")
	if err != nil {
		t.Fatal(err)
	}
	path, now := filepath.Join(t.TempDir(), "auth.json"), pastNow
	ts := testServerSQLiteReg(t, reg, nil, func(s *Server) { s.AuthPath, s.Now = path, func() time.Time { return now } })
	e := &rightsEnv{pastEnv: &pastEnv{t: t, base: ts.URL}, tokens: map[string]string{}}
	e.place = e.mk("catalogs/Places", map[string]any{"title": "Asosiy"})
	e.item = e.pastEnv.item("Un")
	e.pastEnv.post("Receipt", day("2026-01-01"), e.item, "10")
	e.call("PUT", "settings/lock-date", map[string]any{"date": "", "roles": map[string]any{"Oper": map[string]any{"kind": "days", "n": 1}}}, 200)
	const pw = "correct-horse-1"
	for _, u := range [][2]string{{"boss", "admin"}, {"oper", "Oper"}} {
		e.call("POST", "users", map[string]any{"name": u[0], "password": pw, "roles": []string{u[1]}}, 201)
		e.tokens[u[0]], _ = e.call("POST", "auth/login", map[string]any{"username": u[0], "password": pw}, 200)["token"].(string)
		e.token = e.tokens["boss"]
	}
	id := e.draft(day("2026-03-20"))
	e.try("oper", "bugun", "POST", "documents/Sale/"+id+"/post", nil, "", false)
	now = now.AddDate(0, 0, 1)
	e.try("oper", "ertasiga", "POST", "documents/Sale/"+id+"/unpost", nil, "2026-03-20", true)
}
