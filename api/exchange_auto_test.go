package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestExchangeAuto_Next(t *testing.T) {
	zone := time.FixedZone("Toşkent", 5*3600)
	at := func(s string) *time.Time {
		if s == "" {
			return nil
		}
		v, err := time.ParseInLocation("02 15:04", s, zone)
		if err != nil {
			t.Fatal(err)
		}
		v = v.UTC() // bazada UTC turadi
		return &v
	}
	every := func(n int) exAuto { return exAuto{Every: n} }
	daily := exAuto{Times: []string{"09:00", "18:00"}}
	for _, c := range []struct {
		name             string
		auto             exAuto
		synced, set, try string
		fails            int
		notStarted       bool
		now, want        string
	}{
		{name: "hali sinxronlanmagan", auto: every(600), now: "05 12:00", want: "05 12:00"},
		{name: "10 soat", auto: every(600), synced: "05 08:00", now: "05 12:00", want: "05 18:00"},
		{name: "1 daqiqa", auto: every(1), synced: "05 12:00", now: "05 12:00", want: "05 12:01"},
		{name: "dastur öçiq turgan: bir marta", auto: every(60), synced: "03 08:00", now: "05 12:00", want: "03 09:00"},
		{name: "soat orqaga surilgan", auto: every(600), synced: "09 08:00", now: "05 12:00", want: "05 12:00"},
		{name: "har kuni, şu kun", auto: daily, synced: "05 09:00", now: "05 12:00", want: "05 18:00"},
		{name: "har kuni, ertaga", auto: daily, synced: "05 18:00", now: "05 20:00", want: "06 09:00"},
		{name: "har kuni, vaqti ötgan", auto: daily, synced: "04 18:00", now: "05 12:00", want: "05 09:00"},
		{name: "har kuni, endi belgilangan", auto: daily, set: "05 12:00", now: "05 12:00", want: "05 18:00"},
		{name: "har kuni, sinxrondan keyin belgilangan", auto: daily, synced: "01 10:00", set: "05 12:00", now: "05 12:10", want: "05 18:00"},
		{name: "yarim tun, mahalliy vaqt", auto: exAuto{Times: []string{"00:30"}}, synced: "05 00:30", now: "05 23:00", want: "06 00:30"},
		{name: "birinçi xato", auto: every(600), synced: "05 08:00", try: "05 12:00", fails: 1, now: "05 12:00", want: "05 12:01"},
		{name: "köp xato", auto: every(600), synced: "01 08:00", try: "05 12:00", fails: 9, now: "05 12:05", want: "05 12:15"},
		{name: "xato, oraliq kiçik", auto: every(1), try: "05 12:00", fails: 9, now: "05 12:00", want: "05 12:01"},
		{name: "xato, har kuni", auto: daily, synced: "04 18:00", try: "05 09:00", fails: 2, now: "05 09:01", want: "05 09:02"},
		{name: "boşqa server ketkazyapti", auto: every(1), synced: "05 11:00", try: "05 12:00", now: "05 12:00", want: "05 12:00+"},
		{name: "yarmida öçgan", auto: every(1), synced: "05 11:00", try: "05 11:30", now: "05 12:00", want: "05 11:01"},
		{name: "faqat oçilganda: endi oçildi", auto: exAuto{OnStart: true}, synced: "05 11:59", notStarted: true, now: "05 12:00", want: "05 12:00"},
		{name: "faqat oçilganda: qaralgan", auto: exAuto{OnStart: true}, synced: "05 11:59", now: "05 12:00"},
		{name: "faqat oçilganda: yiqilgan", auto: exAuto{OnStart: true}, try: "05 12:00", fails: 1, now: "05 12:00", want: "05 12:01"},
		{name: "oçilganda ham", auto: exAuto{Every: 600, OnStart: true}, synced: "05 11:59", notStarted: true, now: "05 12:00", want: "05 12:00"},
		{name: "oçilganda emas", auto: every(600), synced: "05 11:00", notStarted: true, now: "05 12:00", want: "05 21:00"},
	} {
		n := &exNode{URL: "http://x", Auto: &c.auto, SyncedAt: at(c.synced), AutoSet: at(c.set), SyncTry: at(c.try), SyncFails: c.fails}
		got := n.nextSync(at(c.now).In(zone), !c.notStarted)
		want := at(strings.TrimSuffix(c.want, "+"))
		if strings.HasSuffix(c.want, "+") {
			*want = want.Add(exchangeHTTP.Timeout + exchangeSendingSpare)
		}
		if (got == nil) != (want == nil) || got != nil && !got.Equal(*want) {
			t.Errorf("%s: %v, kutilgan %v", c.name, got, want)
		}
		if n.URL = ""; n.nextSync(*at(c.now), false) != nil {
			t.Errorf("%s: manzilsiz tugun rejalaştirildi", c.name)
		}
	}
	if (&exNode{URL: "http://x"}).nextSync(time.Now(), false) != nil {
		t.Error("sozlanmagan tugun rejalaştirildi")
	}
}

func TestExchangeAuto_Parse(t *testing.T) {
	for raw, want := range map[string]*exAuto{
		`null`: nil, `{}`: nil, `{"every":0,"times":[]}`: nil,
		`{"every":600,"on_start":true}`:       {Every: 600, OnStart: true},
		`{"times":["18:00","09:00","18:00"]}`: {Times: []string{"09:00", "18:00"}},
		`{"on_start":true}`:                   {OnStart: true},
	} {
		if got, err := parseAuto(json.RawMessage(raw)); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v %v", raw, got, err)
		}
	}
	for _, raw := range []string{`{"every":-1}`, `{"every":10081}`, `{"times":["9:00"]}`, `{"times":["24:00"]}`, `{"every":5,"times":["09:00"]}`, `{"every":"5"}`, `[1]`,
		`{"times":["00:00"` + strings.Repeat(`,"00:01"`, 24) + `]}`} {
		if got, err := parseAuto(json.RawMessage(raw)); err == nil {
			t.Errorf("%s qabul qilindi: %+v", raw, got)
		}
	}
}

func TestExchangeAuto_Sync(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		clock := time.Now()
		br.srv.Now = func() time.Time { return clock }
		requests, down := 0, false
		via := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests++
			if down {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			hq.ts.Config.Handler.ServeHTTP(w, r)
		}))
		defer via.Close()
		tick := func(after time.Duration) int {
			t.Helper()
			clock = clock.Add(after)
			before := requests
			br.srv.tickExchange(t.Context()).Wait()
			return requests - before
		}
		node := func() exNode { return br.nodeState("HQ") }
		put := func(body map[string]any) (int, map[string]any) {
			return br.try("PUT", "exchange/Branches/nodes/HQ", body)
		}

		if code, _ := put(map[string]any{"auto": map[string]any{"every": 5}}); code != http.StatusBadRequest {
			t.Errorf("manzilsiz avtomatik: %d, kutilgan 400", code)
		}
		br.ok("PUT", "exchange/Branches/nodes/HQ", map[string]any{"url": via.URL})
		if tick(time.Hour) != 0 {
			t.Error("sozlanmagan tugun özi sinxronlandi")
		}
		br.ok("PUT", "exchange/Branches/nodes/HQ", map[string]any{"url": via.URL, "auto": map[string]any{"every": 600}})
		mine, theirs := br.doc("CashIn", "3", "2026-01-10T10:00:00Z", true), hq.doc("CashIn", "5", "2026-01-11T10:00:00Z", true)
		if tick(0) == 0 {
			t.Fatal("vaqti keldi, sinxronlanmadi")
		}
		hq.want("CashIn", mine, "posted=true amount=3.00")
		br.want("CashIn", theirs, "posted=true amount=5.00")
		if tick(time.Minute) != 0 || tick(9*time.Hour+58*time.Minute) != 0 {
			t.Error("10 soat ötmasdan sinxronlandi")
		}
		if tick(2*time.Minute) == 0 {
			t.Error("10 soatdan keyin sinxronlanmadi")
		}

		// Nomi özgartirilsa jadval qoladi (auto berilmagan); oldin yiqilgani qayta urinişni kutdirmaydi.
		br.ok("PUT", "exchange/Branches/nodes/HQ", map[string]any{"url": via.URL, "title": "Markaz 2"})
		if n := node(); n.Auto == nil || n.Auto.Every != 600 {
			t.Errorf("jadval yöqoldi: %+v", n.Auto)
		}

		// Aloqa uzildi: 10 soat emas, bir daqiqadan keyin yana urinadi; özgariş navbatda qoladi va keyin yetib boradi.
		down = true
		late := br.doc("CashIn", "7", "2026-01-12T10:00:00Z", true)
		if tick(10*time.Hour) == 0 || node().SyncFails != 1 || node().LastError == "" {
			t.Errorf("yiqilgan uriniş yozilmadi: %+v", node())
		}
		if tick(30*time.Second) != 0 {
			t.Error("daqiqa ötmasdan qayta urindi")
		}
		if tick(31*time.Second) == 0 || node().SyncFails != 2 {
			t.Errorf("qayta urinmadi: %d", node().SyncFails)
		}
		down = false
		if tick(2*time.Minute) == 0 || node().SyncFails != 0 || node().LastError != "" {
			t.Errorf("tiklangandan keyin: %+v", node())
		}
		hq.want("CashIn", late, "posted=true amount=7.00")
		if tick(time.Hour) != 0 {
			t.Error("tiklangandan keyin oraliq hisobga olinmadi")
		}

		// Tugma bilan sinxronlansa keyingi vaqt şundan sanaladi.
		br.ok("POST", "exchange/Branches/nodes/HQ/sync", map[string]any{})
		if tick(9*time.Hour+30*time.Minute) != 0 {
			t.Error("tugmadan keyin 10 soat ötmagan edi")
		}

		// Yopilayotgan dastur yangi sinxronlaş boşlamaydi; öçirilgan jadval işlamaydi.
		if _, end, err := br.srv.jobs().begin(t.Context(), "exchange:Branches/HQ"); err != nil {
			t.Fatal(err)
		} else {
			if tick(time.Hour) != 0 {
				t.Error("oldingisi ketayotganda ikkinçisi boşlandi")
			}
			end()
		}
		br.ok("PUT", "exchange/Branches/nodes/HQ", map[string]any{"url": via.URL, "auto": nil})
		if tick(48*time.Hour) != 0 || node().Auto != nil {
			t.Error("öçirilgandan keyin sinxronlandi")
		}

		// "Dastur oçilganda": har oçilişda bir marta.
		br.ok("PUT", "exchange/Branches/nodes/HQ", map[string]any{"url": via.URL, "auto": map[string]any{"on_start": true}})
		if tick(time.Minute) != 0 {
			t.Error("dastur oçiq turganda belgilandi: oçiliş emas")
		}
		br.srv.exchangeAuto = exAutoState{}
		if tick(time.Minute) == 0 || tick(time.Minute) != 0 {
			t.Error("oçilganda roppa-rosa bir marta sinxronlanmadi")
		}
	})
}

// Bitta bazada ikki server: vaqti kelganda faqat bittasi sinxronlaydi.
func TestExchangeAuto_TwoServers(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		syncs := 0
		via := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/export") {
				syncs++
			}
			hq.ts.Config.Handler.ServeHTTP(w, r)
		}))
		defer via.Close()
		br.ok("PUT", "exchange/Branches/nodes/HQ", map[string]any{"url": via.URL, "auto": map[string]any{"every": 60}})
		two := br.peer()
		first, second := br.srv.tickExchange(t.Context()), two.srv.tickExchange(t.Context())
		first.Wait()
		second.Wait()
		if syncs != 1 {
			t.Errorf("%d marta sinxronlandi, kutilgan 1", syncs)
		}
	})
}
