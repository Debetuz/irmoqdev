package api

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// billYAML - raqamlanadigan hujjat.
const billYAML = "kind: document\nname: CashBill\nnumbering: {prefix: \"SOT-\", length: 6, period: year}\nheader:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n"

// onLinkBases - almaşuvi hali sozlanmagan ikki baza: HQ kod beradi, br ulanadi.
func onLinkBases(t *testing.T, run func(t *testing.T, hq, br *repostEnv)) {
	onExchangeBasesWith(t, func(fs fstest.MapFS) {
		fs["catalogs/places.yaml"] = rvFile(placesYAML + "history: true\n")
		fs["processors/add_place.yaml"] = rvFile("kind: processor\nname: AddPlace\nscript_inline: |\n  catalogs.Places.add({title: \"Işlovdan\", is_group: true})\n")
		fs["processors/edit_place.yaml"] = rvFile("kind: processor\nname: EditPlace\nparams:\n  - {name: place, type: ref, ref: Catalog.Places}\nscript_inline: |\n" +
			"  catalogs.Places.set(params.place, {title: \"Menikilar\"})\n")
		fs["constants/main.yaml"] = rvFile("kind: constants\nconstants:\n  - {name: main_place, type: ref, ref: Catalog.Places}\n  - {name: spare_place, type: ref, ref: Catalog.Places}\n")
		fs["catalogs/shelves.yaml"] = rvFile("kind: catalog\nname: Shelves\nattributes:\n  - {name: place, type: ref, ref: Catalog.Places}\n") // rejada yöq
		fs["documents/bill.yaml"] = rvFile(billYAML)
		fs["exchange/branches.yaml"] = rvFile("kind: exchange_plan\nname: Branches\ncontent: [Catalog.Places, Document.CashIn, Document.CashBill]\n")
	}, func(t *testing.T, hq, br *repostEnv) {
		for _, e := range []*repostEnv{hq, br} {
			e.srv.SecretFile = filepath.Join(t.TempDir(), "secret.key")
			st := e.srv.Store.(storage.SettingsStore)
			all, err := e.srv.Store.(storage.SettingsLister).AllSettings(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			for k := range all { // pair() belgilagan tugunlar kerak emas
				if strings.HasPrefix(k, exchangeKeyPrefix) {
					if err := st.SetSetting(t.Context(), k, ""); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		run(t, hq, br)
	})
}

func (e *repostEnv) invite(url string) string {
	e.t.Helper()
	return e.ok("POST", "exchange/Branches/invites", map[string]any{"title": "Noutbuk", "url": url})["code"].(string)
}

func (e *repostEnv) refuse(what string, want string, method, path string, body any) {
	e.t.Helper()
	if code, b := e.call(method, path, body); code < 400 || b["code"] != want {
		e.t.Errorf("%s: %d %v, kutilgan %s", what, code, b, want)
	}
}

// raw - bazadagi almaşuv sozlamalari: sir oçiq yotmasligini tekşiriş uçun.
func (e *repostEnv) raw() string {
	e.t.Helper()
	all, err := e.srv.Store.(storage.SettingsLister).AllSettings(e.t.Context())
	if err != nil {
		e.t.Fatal(err)
	}
	var b strings.Builder
	for _, k := range sortedKeys(all) {
		if strings.HasPrefix(k, exchangeKeyPrefix) && all[k] != "" {
			b.WriteString(k + "=" + all[k] + "\n")
		}
	}
	return b.String()
}

// placesIn - guruhlarning nomlari va id'lari.
func (e *repostEnv) placesIn() map[string]string {
	e.t.Helper()
	recs, err := e.srv.Store.Find(e.t.Context(), storage.Query{Table: postgres.CatalogTable("Places")})
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[string]string{}
	for _, r := range recs {
		title := r.Fields["title"].(string)
		if out[title] != "" {
			e.t.Errorf("%q ikki marta", title)
		}
		out[title] = r.ID
	}
	return out
}

// starter - migratsiya qöşgan kabi yozuv: belgisi bor, hodisasi yöq.
func (e *repostEnv) starter(title string, parent any) string {
	e.t.Helper()
	id := uuid.NewString()
	err := e.srv.Store.Insert(e.t.Context(), storage.Record{Table: postgres.CatalogTable("Places"), ID: id, Fields: map[string]any{"title": title, "parent": parent, "is_group": parent == nil}})
	if err == nil {
		err = e.srv.Store.(storage.SettingsStore).SetSetting(e.t.Context(), storage.StarterKey("Places", id), "1")
	}
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

func TestExchangeLink_Merge(t *testing.T) {
	onLinkBases(t, func(t *testing.T, hq, br *repostEnv) {
		mine, theirs := br.doc("CashIn", "3", "2026-01-10T10:00:00Z", true), hq.doc("CashIn", "5", "2026-01-11T10:00:00Z", true)
		code := hq.invite(hq.ts.URL + "/")
		c, err := parseExCode(" " + code[:20] + "\n" + code[20:])
		if err != nil || c.URL != hq.ts.URL {
			t.Fatalf("kod: %+v %v", c, err)
		}
		if strings.Contains(hq.raw(), c.Secret) {
			t.Error("kodning siri bazada oçiq")
		}
		list, _ := json.Marshal(hq.ok("GET", "exchange", nil))
		if !strings.Contains(string(list), c.ID) || strings.Contains(string(list), c.Secret) || strings.Contains(string(list), tokenHash(c.Secret)) {
			t.Errorf("röyxat: %s", list)
		}

		bad := c
		bad.Secret = strings.Repeat("0", 40)
		br.refuse("matn", "exchange_code", "POST", "exchange/join", map[string]any{"code": "salom"})
		br.refuse("boşqa sir", "exchange_code", "POST", "exchange/join", map[string]any{"code": bad.String()})
		if br.raw() != "" {
			t.Errorf("rad etilgan ulaniş iz qoldirdi: %s", br.raw())
		}

		got := br.ok("POST", "exchange/join", map[string]any{"code": code})
		if got["synced"] != true || got["node"] != "SERVER" {
			t.Fatalf("ulaniş: %v", got)
		}
		hq.want("CashIn", mine, "posted=true amount=3.00")
		br.want("CashIn", theirs, "posted=true amount=5.00")
		n := br.nodeState("SERVER")
		if n.URL != hq.ts.URL || !n.Center || n.Auto == nil || n.Auto.Every != 15 || n.User != "" || n.Password != "" {
			t.Errorf("tugun: %+v", n)
		}
		key, err := br.srv.nodeToken("Branches", &n)
		if err != nil || !strings.HasPrefix(key, exNodeKeyPrefix) {
			t.Fatalf("kalit: %q %v", key, err)
		}
		if strings.Contains(br.raw(), key) || strings.Contains(hq.raw(), key) {
			t.Error("kalit bazada oçiq yotibdi")
		}

		// Kod bir martalik: boşqa kalit - yöq, javobi yöqolgan şu kompyuterga - yana "ha".
		try := map[string]any{"id": c.ID, "secret": c.Secret, "schema": hq.srv.reg().Version, "key_hash": tokenHash("boşqa")}
		hq.refuse("işlatilgan kod", "exchange_code", "POST", "exchange/Branches/join", try)
		try["key_hash"] = tokenHash(key)
		if again := hq.ok("POST", "exchange/Branches/join", try); again["code"] != br.node() {
			t.Errorf("qayta sörov: %v", again)
		}
		br.refuse("ikkinçi ulaniş", "exchange_linked", "POST", "exchange/join", map[string]any{"code": hq.invite(hq.ts.URL)})

		// Keyingi özgariş ham ötadi; serverda tugun öçirilsa kalit öladi.
		later := br.doc("CashIn", "7", "2026-01-12T10:00:00Z", true)
		br.ok("POST", "exchange/Branches/nodes/SERVER/sync", map[string]any{})
		hq.want("CashIn", later, "posted=true amount=7.00")
		hq.ok("DELETE", "exchange/Branches/nodes/"+br.node(), nil)
		br.refuse("öçirilgan tugun", "exchange_relink", "POST", "exchange/Branches/nodes/SERVER/sync", map[string]any{})
	})
}

// Tugun kaliti faqat öz tugunining xabariga yaraydi: bazaning qolgani unga yopiq.
func TestExchangeLink_KeyScope(t *testing.T) {
	onLinkBases(t, func(t *testing.T, hq, br *repostEnv) {
		br.ok("POST", "exchange/join", map[string]any{"code": hq.invite(hq.ts.URL)})
		hq.ok("PUT", "exchange/Branches/nodes/B2", map[string]any{})
		hq.srv.AuthPath = filepath.Join(t.TempDir(), "auth.json")
		if err := saveAuthConfig(hq.srv.AuthPath, &AuthConfig{Users: map[string]UserEntry{"boss": {Hash: "x", Roles: []string{"admin"}}}}); err != nil {
			t.Fatal(err)
		}
		n := br.nodeState("SERVER")
		key, err := br.srv.nodeToken("Branches", &n)
		if err != nil {
			t.Fatal(err)
		}
		get := func(path, key string) int {
			req, _ := http.NewRequest("GET", hq.ts.URL+"/api/v1/"+path, nil)
			req.Header.Set("Authorization", "Bearer "+key)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			return resp.StatusCode
		}
		own := "exchange/Branches/nodes/" + br.node()
		for path, want := range map[string]int{own + "/export": 200, "exchange/Branches/nodes/B2/export": 401, "exchange/Branches/nodes/YOQ/export": 401,
			"exchange": 401, "documents/CashIn": 401, "catalogs/Places": 401} {
			if got := get(path, key); got != want {
				t.Errorf("%s: %d, kutilgan %d", path, got, want)
			}
		}
		if got := get(own+"/export", key+"0"); got != 401 {
			t.Errorf("buzilgan kalit: %d", got)
		}
		id := br.doc("CashIn", "4", "2026-01-12T10:00:00Z", true)
		br.ok("POST", "exchange/Branches/nodes/SERVER/sync", map[string]any{})
		hq.srv.AuthPath = ""
		hq.want("CashIn", id, "posted=true amount=4.00")
	})
}

func TestExchangeLink_CodeLife(t *testing.T) {
	onLinkBases(t, func(t *testing.T, hq, br *repostEnv) {
		clock := time.Now()
		hq.srv.Now = func() time.Time { return clock }
		for _, body := range []map[string]any{{"title": "", "url": hq.ts.URL}, {"title": "N", "url": "192.168.1.5"}} {
			if code, _ := hq.call("POST", "exchange/Branches/invites", body); code != 400 {
				t.Errorf("%v: %d", body, code)
			}
		}
		join := func(code string) map[string]any { return map[string]any{"code": code} }

		old := hq.invite(hq.ts.URL)
		clock = clock.Add(exInviteTTL)
		br.refuse("muddati ötgan", "exchange_code", "POST", "exchange/join", join(old))
		code := hq.invite(hq.ts.URL)
		if c, _ := parseExCode(old); strings.Contains(hq.raw(), c.ID) {
			t.Error("muddati ötgan kod bazada qoldi")
		}
		c, _ := parseExCode(code)
		hq.ok("DELETE", "exchange/Branches/invites/"+c.ID, nil)
		br.refuse("bekor qilingan", "exchange_code", "POST", "exchange/join", join(code))

		// Versiya boşqa: kod sarflanmaydi, yangilangaç şuning özi işlaydi.
		code = hq.invite(hq.ts.URL)
		c, _ = parseExCode(code)
		hq.refuse("boşqa versiya", "exchange_version", "POST", "exchange/Branches/join",
			map[string]any{"id": c.ID, "secret": c.Secret, "schema": "0.0.0-x", "key_hash": tokenHash("k")})
		br.ok("POST", "exchange/join", join(code))

		// Baza öz kodini öziga qöysa: darhol rad etiladi (ilgari öz qulfini kutib qolardi).
		began := time.Now()
		hq.ok("DELETE", "exchange/Branches/nodes/"+br.node(), nil)
		hq.refuse("öz kodi", "exchange_code", "POST", "exchange/join", join(hq.invite(hq.ts.URL)))
		if d := time.Since(began); d > 5*time.Second {
			t.Errorf("öz kodi %s kutdi", d)
		}

		// Taxmin qiliş töxtatiladi.
		stopped := false
		for range 30 {
			if code, _ := hq.call("POST", "exchange/Branches/join", map[string]any{"id": "yoq", "secret": "x", "key_hash": tokenHash("k")}); code == http.StatusTooManyRequests {
				stopped = true
				break
			}
		}
		if !stopped {
			t.Error("notöğri kodlar çeklanmadi")
		}
	})
}

// Yangi kompyuter: dastur bilan kelgan guruhlar serverniki bilan almaşadi, ikkilanmaydi. Odam yozgan narsa bölsa heç narsa öçmaydi.
func TestExchangeLink_Fresh(t *testing.T) {
	onLinkBases(t, func(t *testing.T, hq, br *repostEnv) {
		for _, e := range []*repostEnv{hq, br} {
			root := e.starter("Uy", nil)
			e.starter("Oşxona", root)
			e.starter("Yötaq", root)
		}
		theirs := hq.doc("CashIn", "5", "2026-01-11T10:00:00Z", true)
		join := map[string]any{"code": hq.invite(hq.ts.URL), "fresh": true}

		own := br.place("Menikilar", "", true)
		br.refuse("odam yozgan guruh", "exchange_not_new", "POST", "exchange/join", join)
		if len(br.placesIn()) != 4 || br.raw() != "" {
			t.Errorf("rad etilgan ulaniş bazani özgartirdi: %v %s", br.placesIn(), br.raw())
		}
		err := br.srv.inTx(t.Context(), func(tx storage.Tx) error {
			_, err := tx.DeleteWhere(t.Context(), postgres.CatalogTable("Places"), []storage.Condition{{Column: "id", Op: storage.OpEq, Value: own}})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := br.ok("POST", "exchange/join", join); got["synced"] != true || got["cleared"] != json.Number("3") && got["cleared"] != float64(3) {
			t.Errorf("ulaniş: %v", got)
		}
		a, b := hq.placesIn(), br.placesIn()
		if len(a) != 3 || len(b) != 3 {
			t.Errorf("serverda %v, yangi kompyuterda %v", a, b)
		}
		for title, id := range a {
			if b[title] != id {
				t.Errorf("%s: %s, serverda %s", title, b[title], id)
			}
		}
		br.want("CashIn", theirs, "posted=true amount=5.00")
	})
	onLinkBases(t, func(t *testing.T, hq, br *repostEnv) {
		br.starter("Uy", nil)
		br.doc("CashIn", "3", "2026-01-10T10:00:00Z", false)
		br.refuse("hujjati bor", "exchange_not_new", "POST", "exchange/join", map[string]any{"code": hq.invite(hq.ts.URL), "fresh": true})
		if len(br.placesIn()) != 1 {
			t.Error("guruh öçib ketdi")
		}
	})
}

// constant - konstantaning bazadagi qiymati; set - avval şuni yozadi.
func (e *repostEnv) constant(name string, set ...any) any {
	e.t.Helper()
	got := e.ok("GET", "constants", nil)
	if len(set) > 0 {
		got = e.ok("PUT", "constants", map[string]any{"values": map[string]any{name: set[0]}, "version": got["version"]})
	}
	return got["values"].(map[string]any)[name]
}

// Dastur boşlanğiç yozuvni konstantaga ham qöyadi (Savdo'da asosiy taşkilot): yangi kompyuterda u serverdagi yozuvga ötadi.
func TestExchangeLink_FreshConstants(t *testing.T) {
	both := func(run func(t *testing.T, hq, br *repostEnv, theirs, mine string)) {
		onLinkBases(t, func(t *testing.T, hq, br *repostEnv) {
			theirs, mine := hq.starter("Uy", nil), br.starter("Uy", nil)
			hq.constant("main_place", theirs)
			br.constant("main_place", mine)
			br.constant("spare_place", mine) // serverda böş
			run(t, hq, br, theirs, mine)
		})
	}
	both(func(t *testing.T, hq, br *repostEnv, theirs, mine string) {
		own := br.place("Menikilar", "", true)
		br.refuse("odam yozgan guruh", "exchange_not_new", "POST", "exchange/join", map[string]any{"code": hq.invite(hq.ts.URL), "fresh": true})
		if got := br.constant("main_place"); got != mine || br.placesIn()["Menikilar"] != own {
			t.Errorf("rad etilgan ulaniş konstantani özgartirdi: %v", got)
		}
	})
	both(func(t *testing.T, hq, br *repostEnv, theirs, mine string) {
		br.ok("POST", "catalogs/Shelves", map[string]any{"place": mine})
		br.refuse("rejadan taşqari havola", "exchange_not_new", "POST", "exchange/join", map[string]any{"code": hq.invite(hq.ts.URL), "fresh": true})
		if got := br.constant("main_place"); got != mine || br.placesIn()["Uy"] != mine {
			t.Errorf("rad etilgan ulaniş bazani özgartirdi: %v %v", got, br.placesIn())
		}
	})
	both(func(t *testing.T, hq, br *repostEnv, theirs, mine string) {
		if got := br.ok("POST", "exchange/join", map[string]any{"code": hq.invite(hq.ts.URL), "fresh": true}); got["synced"] != true {
			t.Errorf("ulaniş: %v", got)
		}
		if got := br.placesIn(); len(got) != 1 || got["Uy"] != theirs {
			t.Errorf("guruhlar: %v", got)
		}
		if got := br.constant("main_place"); got != theirs {
			t.Errorf("konstanta %v, serverda %s", got, theirs)
		}
		if got := br.constant("spare_place"); got != nil {
			t.Errorf("serverda böş konstanta: %v", got)
		}
	})
	// Ulangandan keyin aloqa uzildi: konstanta keyingi sinxronlaşda qöyiladi, orada odam tanlagani esa qoladi.
	for name, chosen := range map[string]bool{"kutadi": false, "odam tanladi": true} {
		t.Run(name, func(t *testing.T) {
			both(func(t *testing.T, hq, br *repostEnv, theirs, mine string) {
				target, _ := url.Parse(hq.ts.URL)
				var down atomic.Bool
				down.Store(true)
				pass := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(target) }}
				line := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if down.Load() && !strings.HasSuffix(r.URL.Path, "/join") {
						w.WriteHeader(http.StatusBadGateway)
						return
					}
					pass.ServeHTTP(w, r)
				}))
				defer line.Close()
				got := br.ok("POST", "exchange/join", map[string]any{"code": hq.invite(line.URL), "fresh": true})
				if got["synced"] != false || br.constant("main_place") != nil || len(br.placesIn()) != 0 {
					t.Fatalf("aloqasiz ulaniş: %v, konstanta %v, %v", got, br.constant("main_place"), br.placesIn())
				}
				want := theirs
				if chosen {
					want = br.place("Yangi", "", true)
					br.constant("main_place", want)
				}
				down.Store(false)
				for range 2 {
					br.ok("POST", "exchange/Branches/nodes/"+got["node"].(string)+"/sync", map[string]any{})
				}
				if got := br.constant("main_place"); got != want {
					t.Errorf("konstanta %v, kutilgan %s", got, want)
				}
				if strings.Contains(br.raw(), "constants") {
					t.Errorf("kutilayotgan konstanta tugunda qolib ketdi: %s", br.raw())
				}
			})
		})
	}
}

// Odam yozgan, lekin obyekt tarixida hodisasi yöq yozuvlar (Excel, işlov) ham "dastur bilan kelgan" emas: öçib ketmasin.
func TestExchangeLink_FreshKeepsImported(t *testing.T) {
	for name, write := range map[string]func(t *testing.T, br *repostEnv, starter string){
		"Excel": func(t *testing.T, br *repostEnv, _ string) {
			br.ok("POST", "catalogs/Places/import", map[string]any{"rows": []map[string]string{{"title": "Exceldan"}}})
		},
		"işlov qöşgan": func(t *testing.T, br *repostEnv, _ string) {
			br.ok("POST", "processors/AddPlace/run", map[string]any{})
		},
		"işlov özgartirgan": func(t *testing.T, br *repostEnv, starter string) {
			br.ok("POST", "processors/EditPlace/run", map[string]any{"params": map[string]any{"place": starter}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			onLinkBases(t, func(t *testing.T, hq, br *repostEnv) {
				write(t, br, br.starter("Uy", nil))
				was := br.placesIn()
				br.refuse(name, "exchange_not_new", "POST", "exchange/join", map[string]any{"code": hq.invite(hq.ts.URL), "fresh": true})
				if now := br.placesIn(); !maps.Equal(was, now) {
					t.Errorf("bazada %v edi, endi %v", was, now)
				}
			})
		})
	}
}

// Kod bilan ulangan bazadan kelgan yozuv kimniki ekani tarixda körinadi: serverda tugun, ikkinçi kompyuterda avtomatik sinxronlaş.
func TestExchangeLink_Writer(t *testing.T) {
	onLinkBases(t, func(t *testing.T, hq, br *repostEnv) {
		br.ok("POST", "exchange/join", map[string]any{"code": hq.invite(hq.ts.URL)})
		mine, theirs := br.place("Noutbukdan", "", true), hq.place("Serverdan", "", true)
		br.srv.Now = func() time.Time { return time.Now().Add(time.Hour) }
		br.srv.tickExchange(t.Context()).Wait()
		writer := func(e *repostEnv, id string) string {
			list, err := e.srv.Store.(storage.VersionReader).ListVersions(t.Context(), "catalog", "Places", id)
			if err != nil || len(list) != 1 {
				t.Fatalf("versiyalar: %v %v", list, err)
			}
			return list[0].User
		}
		if got, want := writer(hq, mine), "exchange:"+br.node(); got != want {
			t.Errorf("serverda yozgan: %q, kutilgan %q", got, want)
		}
		if got := writer(br, theirs); got != "job:exchange" {
			t.Errorf("ikkinçi kompyuterda yozgan: %q", got)
		}
	})
}

// Keyingi versiyada qöşilgan ixtiyoriy matn eski bazada NULL, yangi bazada esa "" bölib turadi: eski bazaga yangi kompyuter baribir ulanadi.
func TestExchangeLink_AddedText(t *testing.T) {
	onExchangeBasesWith(t, func(fs fstest.MapFS) {
		fs["catalogs/places.yaml"] = rvFile("kind: catalog\nname: Places\nattributes:\n  - {name: title, type: string, length: 30}\n  - {name: note, type: string, length: 30, optional: true}\n")
		fs["exchange/branches.yaml"] = rvFile("kind: exchange_plan\nname: Branches\ncontent: [Catalog.Places]\n")
	}, func(t *testing.T, hq, br *repostEnv) {
		id := hq.create("catalogs/Places", map[string]any{"title": "Uy"})
		table := postgres.CatalogTable("Places")
		hq.exec("ALTER TABLE "+table+" DROP COLUMN note", "ALTER TABLE "+table+" ADD COLUMN note TEXT")
		sync := func(what string) {
			t.Helper()
			if got := send(hq, br); got["errors"] != nil && len(got["errors"].([]any)) > 0 {
				t.Fatalf("%s: %v", what, got)
			}
			send(br, hq)
		}
		sync("birinçi almaşuv")
		if got := br.ok("GET", "catalogs/Places/"+id, nil); got["title"] != "Uy" {
			t.Fatalf("yozuv kelmadi: %v", got)
		}
		// Eski bazaning özida NULL qolgani özgariş deb sanalmaydi, qaytgan tahrir esa ötadi.
		before := hq.ok("GET", "catalogs/Places/"+id, nil)["version"]
		sync("takror")
		if after := hq.ok("GET", "catalogs/Places/"+id, nil)["version"]; after != before {
			t.Errorf("özgarmagan yozuv qayta yozildi: %v -> %v", before, after)
		}
		v := br.ok("GET", "catalogs/Places/"+id, nil)["version"]
		br.ok("PUT", "catalogs/Places/"+id, map[string]any{"title": "Uy", "note": "yangi", "version": v})
		send(br, hq)
		if got := hq.ok("GET", "catalogs/Places/"+id, nil); got["note"] != "yangi" {
			t.Errorf("tahrir qaytmadi: %v", got)
		}
	})
}
