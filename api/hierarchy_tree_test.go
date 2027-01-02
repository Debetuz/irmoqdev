package api

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// "skript" nomli element saqlanganda parent ni skript qöyadi (target dagi guruh).
const placesYAML = "kind: catalog\nname: Places\nhierarchical: true\nattributes:\n  - {name: title, type: string, length: 30}\n" +
	"  - {name: target, type: ref, ref: Catalog.Places, optional: true}\n" +
	"before_write: |\n  if object.title == \"skript\" { set({parent: object.target}) }\n"

func placesReg(t *testing.T) *metadata.SchemaRegistry {
	return rvLoad(t, fstest.MapFS{"places.yaml": rvFile(placesYAML)})
}

func (e *repostEnv) place(title, parent string, group bool) string {
	e.t.Helper()
	body := map[string]any{"title": title, "is_group": group}
	if parent != "" {
		body["parent"] = parent
	}
	return e.create("catalogs/Places", body)
}

func (e *repostEnv) putPlace(id string, fields map[string]any) (int, map[string]any) {
	e.t.Helper()
	body := maps.Clone(fields)
	body["version"] = e.ok("GET", "catalogs/Places/"+id, nil)["version"]
	return e.call("PUT", "catalogs/Places/"+id, body)
}

func (e *repostEnv) wantParent(what, id, parent string) {
	e.t.Helper()
	if got, _ := e.ok("GET", "catalogs/Places/"+id, nil)["parent"].(string); got != parent {
		e.t.Errorf("%s: parent %q, kutilgan %q", what, got, parent)
	}
}

func (e *repostEnv) wantCycle(what string, code int, b map[string]any) {
	e.t.Helper()
	if code != http.StatusBadRequest || !strings.Contains(asString(b["error"]), "aylana") {
		e.t.Errorf("%s: %d %v, aylana rad etilişi kutilgan", what, code, b)
	}
}

// Ikki köçirişning har biri alohida töğri, birga - aylana. Ikkinçisi tekşiruvdan ötgan, lekin hali yozilmagan paytda birinçisi
// yoziladi: ikkala guruh daraxtdan yöqolib qolardi (O225).
func TestHierarchy_OppositeMoves(t *testing.T) {
	eachStore(t, placesReg, func(t *testing.T, e *repostEnv, pg bool) {
		a, b := e.place("A", "", true), e.place("B", "", true)
		other := func() {
			if code, r := e.putPlace(a, map[string]any{"parent": b}); code != http.StatusNoContent {
				t.Errorf("birinçi köçiriş: %d %v", code, r)
			}
		}
		e.beforeTx(other)
		code, r := e.putPlace(b, map[string]any{"parent": a})
		e.wantCycle("PUT", code, r)
		e.wantParent("PUT", a, b)
		e.wantParent("PUT", b, "")

		e.exec("UPDATE catalog_places SET parent = NULL")
		e.beforeTx(other)
		code, r = e.call("POST", "query/exec", map[string]any{"query": "UPDATE Catalog.Places AS p SET parent = &A WHERE p.id = &B", "params": map[string]any{"A": a, "B": b}})
		e.wantCycle("UPDATE", code, r)
		e.wantParent("UPDATE", a, b)
		e.wantParent("UPDATE", b, "")
	})
}

// Bitta UPDATE ning qatorlari bir-biriga qarab tekşiriladi: eski daraxtga emas, sörovdan keyingisiga.
func TestHierarchy_UpdateWholeTree(t *testing.T) {
	eachStore(t, placesReg, func(t *testing.T, e *repostEnv, pg bool) {
		a, b := e.place("A", "", true), e.place("B", "", true)
		move := map[string]any{"query": "UPDATE Catalog.Places AS p SET parent = p.target"}
		for id, to := range map[string]any{a: b, b: a} {
			if code, r := e.putPlace(id, map[string]any{"target": to}); code != http.StatusNoContent {
				t.Fatalf("%d %v", code, r)
			}
		}
		code, r := e.call("POST", "query/exec", map[string]any{"query": move["query"], "dry_run": true})
		e.wantCycle("sinov", code, r)
		code, r = e.call("POST", "query/exec", move)
		e.wantCycle("UPDATE", code, r)
		e.wantParent("rad etilgan", a, "")
		e.wantParent("rad etilgan", b, "")

		// Ichma-iç guruhlar orin almaştiradi: avval B -> A içida edi, endi A -> B içida.
		for _, x := range []struct {
			id string
			to map[string]any
		}{{b, map[string]any{"parent": a, "target": nil}}, {a, map[string]any{"target": b}}} {
			if code, r := e.putPlace(x.id, x.to); code != http.StatusNoContent {
				t.Fatalf("%d %v", code, r)
			}
		}
		if r := e.ok("POST", "query/exec", move); r["affected"] != float64(2) {
			t.Errorf("almaştiriş: %v", r)
		}
		e.wantParent("almaştirilgan", a, b)
		e.wantParent("almaştirilgan", b, "")
	})
}

// Skript qöygan parent ham tekşiriladi: u daraxt tekşiruvidan keyin işlaydi.
func TestHierarchy_ParentFromScript(t *testing.T) {
	eachStore(t, placesReg, func(t *testing.T, e *repostEnv, pg bool) {
		top := e.place("Yuqori", "", true)
		in, item := e.place("İçki", top, true), e.place("Element", top, false)
		code, r := e.putPlace(top, map[string]any{"title": "skript", "target": in})
		e.wantCycle("PUT", code, r)
		e.wantParent("PUT", top, "")

		if code, r := e.putPlace(top, map[string]any{"target": in}); code != http.StatusNoContent {
			t.Fatalf("%d %v", code, r)
		}
		code, r = e.call("POST", "query/exec", map[string]any{"query": "UPDATE Catalog.Places AS p SET title = 'skript' WHERE p.id = &T", "params": map[string]any{"T": top}})
		e.wantCycle("UPDATE", code, r)
		e.wantParent("UPDATE", top, "")

		for what, call := range map[string]func() (int, map[string]any){
			"yangi": func() (int, map[string]any) {
				return e.call("POST", "catalogs/Places", map[string]any{"title": "skript", "target": item})
			},
			"PUT": func() (int, map[string]any) {
				return e.putPlace(in, map[string]any{"title": "skript", "target": item})
			},
			"INSERT": func() (int, map[string]any) {
				return e.call("POST", "query/exec", map[string]any{"query": "INSERT INTO Catalog.Places (title, target) VALUES ('skript', &I)", "params": map[string]any{"I": item}})
			},
		} {
			if code, r := call(); code != http.StatusBadRequest || !strings.Contains(asString(r["error"]), "guruh emas") {
				t.Errorf("%s, guruh bölmagan parent: %d %v", what, code, r)
			}
		}
		if code, r := e.call("POST", "catalogs/Places", map[string]any{"title": "skript", "target": in}); code != http.StatusCreated || r["parent"] != in {
			t.Errorf("töğri guruh: %d %v", code, r)
		}
	})
}

// daraxtni özgartiradigan har bir yoziş bir xil qulfni kutadi: aks holda ikki tranzaksiya bir-birining köçirişini körmay yozardi.
// Qulf elementlar qatoridan oldin olinadi.
func TestHierarchy_WritersQueue(t *testing.T) {
	pgOnly(t)
	writers := map[string]func(t *testing.T, e *repostEnv, a, b string) (int, map[string]any){
		"PUT": func(t *testing.T, e *repostEnv, a, b string) (int, map[string]any) {
			return callCtx(context.Background(), "PUT", e.ts.URL+"/api/v1/catalogs/Places/"+b, map[string]any{"version": 1, "parent": a})
		},
		"UPDATE": func(t *testing.T, e *repostEnv, a, b string) (int, map[string]any) {
			return callCtx(context.Background(), "POST", e.ts.URL+"/api/v1/query/exec",
				map[string]any{"query": "UPDATE Catalog.Places AS p SET parent = &A WHERE p.id = &B", "params": map[string]any{"A": a, "B": b}})
		},
		"1C": func(t *testing.T, e *repostEnv, a, b string) (int, map[string]any) {
			err := e.srv.writeAllCtx(context.Background(), nil, []storage.Record{{Table: postgres.CatalogTable("Places"), ID: b, Fields: map[string]any{"parent": a}}})
			if err != nil {
				return http.StatusBadRequest, map[string]any{"error": err.Error()}
			}
			return http.StatusOK, nil
		},
	}
	for name, write := range writers {
		t.Run(name, func(t *testing.T) {
			var srv *Server
			ts := testServerPostgresReg(t, placesReg(t), nil, func(s *Server) { srv = s })
			e := &repostEnv{t: t, ts: ts, srv: srv}
			a, b := e.place("A", "", true), e.place("B", "", true)
			ctx := t.Context()
			tx, err := srv.Store.BeginTx(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if err := tx.Lock(ctx, []storage.LockKey{treeLock("Places")}); err != nil {
				t.Fatal(err)
			}
			type answer struct {
				code int
				b    map[string]any
			}
			done := make(chan answer, 1)
			go func() {
				code, r := write(t, e, a, b)
				done <- answer{code, r}
			}()
			db, _ := storeDB(srv)
			waitBlocked(t, db, 1)
			if err := tx.Update(ctx, postgres.CatalogTable("Places"), a, map[string]any{"parent": b}, 1); err != nil { // kutayotgan yoziş qatorni ushlab turmaydi
				t.Fatal(err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			got := <-done
			e.wantCycle(name, got.code, got.b)
			e.wantParent(name, a, b)
			e.wantParent(name, b, "")
		})
	}
}

// Almaşuv sahifalarga bölingan (More), oxirgi sahifada esa obyekt yöq - raqami oldingisiniki yoki kattaroq. Aylana bölib qolgan
// guruhlar şunda ham oçiladi; xabar tuğamay uzilgan bölsa - keyingi xabarda.
func TestExchange_GroupCycleLastPageEmpty(t *testing.T) {
	for name, step := range map[string]float64{"raqam öşa": 0, "raqam kattaroq": 5} {
		t.Run(name, func(t *testing.T) {
			onPlacesBases(t, func(t *testing.T, hq, br *repostEnv) {
				a, b := hq.place("A", "", true), hq.place("B", "", true)
				send(hq, br)
				send(br, hq)
				if code, r := hq.putPlace(a, map[string]any{"parent": b}); code != http.StatusNoContent {
					t.Fatalf("%d %v", code, r)
				}
				if code, r := br.putPlace(b, map[string]any{"parent": a}); code != http.StatusNoContent {
					t.Fatalf("%d %v", code, r)
				}
				msg := hq.ok("GET", "exchange/Branches/nodes/B1/export", nil)
				page := func(change map[string]any) map[string]any {
					m := maps.Clone(msg)
					maps.Copy(m, change)
					return br.ok("POST", "exchange/Branches/nodes/HQ/import", m)
				}
				page(map[string]any{"more": true})
				br.wantParent("oraliq sahifa", a, b)
				br.wantParent("oraliq sahifa", b, a)
				// Eski xabar (faylda qolib ketgan) sahifalarni yakunlamaydi.
				if r := page(map[string]any{"objects": []any{}, "upto": msg["upto"].(float64) - 1}); r["skipped"] != true {
					t.Errorf("eski xabar: %v", r)
				}
				br.wantParent("eski xabardan keyin", b, a)

				r := page(map[string]any{"objects": []any{}, "upto": msg["upto"].(float64) + step})
				if r["met"] != float64(1) {
					t.Errorf("uçraşuv yozuvi: %v", r)
				}
				br.wantParent("oxirgi sahifa", a, "")
				br.wantParent("oxirgi sahifa", b, a)
				if n := br.nodeState("HQ"); n.Partial {
					t.Error("sahifalar yakunlanmagan deb qoldi")
				}
				if step == 0 { // kattaroq raqamli xabar qölda yasalgan: markaz uni yubormagan
					send(br, hq)
					hq.wantParent("markazda", a, "")
					hq.wantParent("markazda", b, a)
				}
			})
		})
	}
}

// Almaşuv ham daraxt qulfini kutadi: PUT tekşiruvi va uning yozuvi orasiga tuşmaydi.
func TestExchange_GroupMoveWaits(t *testing.T) {
	onPlacesBases(t, func(t *testing.T, hq, br *repostEnv) {
		a, b := hq.place("A", "", true), hq.place("B", "", true)
		send(hq, br)
		send(br, hq)
		if code, r := hq.putPlace(a, map[string]any{"parent": b}); code != http.StatusNoContent {
			t.Fatalf("%d %v", code, r)
		}
		br.beforeTx(func() { send(hq, br) })
		code, r := br.putPlace(b, map[string]any{"parent": a})
		br.wantCycle("PUT", code, r)
		br.wantParent("filial", a, b)
		br.wantParent("filial", b, "")

		if _, ok := br.srv.Store.(*postgres.Engine); !ok {
			return
		}
		if code, r := hq.putPlace(a, map[string]any{"parent": nil}); code != http.StatusNoContent {
			t.Fatalf("%d %v", code, r)
		}
		ctx := t.Context()
		tx, err := br.srv.Store.BeginTx(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if err := tx.Lock(ctx, []storage.LockKey{treeLock("Places")}); err != nil {
			t.Fatal(err)
		}
		msg := hq.ok("GET", "exchange/Branches/nodes/B1/export", nil)
		done := make(chan int, 1)
		go func() {
			code, _ := callCtx(context.Background(), "POST", br.ts.URL+"/api/v1/exchange/Branches/nodes/HQ/import", msg)
			done <- code
		}()
		db, _ := storeDB(br.srv)
		waitBlocked(t, db, 1)
		if err := tx.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		if code := <-done; code != http.StatusOK {
			t.Errorf("qabul: %d", code)
		}
		br.wantParent("qabuldan keyin", a, "")
	})
}

func onPlacesBases(t *testing.T, run func(t *testing.T, hq, br *repostEnv)) {
	onExchangeBasesWith(t, func(fs fstest.MapFS) {
		fs["catalogs/places.yaml"] = rvFile(placesYAML)
		fs["exchange/branches.yaml"] = rvFile("kind: exchange_plan\nname: Branches\ncontent: [Catalog.Places]\n")
	}, run)
}

func (e *repostEnv) nodeState(code string) (n exNode) {
	e.t.Helper()
	raw, _, err := e.srv.Store.(storage.SettingsStore).Setting(context.Background(), nodeKey("Branches", code))
	if err == nil {
		err = json.Unmarshal([]byte(raw), &n)
	}
	if err != nil {
		e.t.Fatal(err)
	}
	return n
}

const placesOneC = "kind: catalog\nname: Places\nhierarchical: true\nattributes:\n  - {name: title, type: string, length: 10}\n" +
	"  - {name: onec_id, type: string, length: 36, optional: true}\n" +
	"indexes:\n  - {fields: [onec_id], unique: true}\nonec:\n  source: buh\n  object: Catalog_Places\n  key: onec_id\n  groups: true\n  fields: {title: Description}\n"

// Maʼlumot manbasida guruhlar orin almaştirdi, biri esa xatosi tufayli ötkazib yuborildi va eski joyida qoldi: qolgani bilan aylana
// böladi. Sinxronlaş töxtamaydi, guruh yuqori darajaga qöyiladi va bu hisobotda körinadi.
func TestHierarchy_OneCSkippedGroup(t *testing.T) {
	reg := func(t *testing.T) *metadata.SchemaRegistry {
		return rvLoad(t, fstest.MapFS{"places.yaml": rvFile(placesOneC), "app.yaml": rvFile("kind: app\nversion: 1.0.0\nonec_sources:\n  - {name: buh}\n")})
	}
	eachStore(t, reg, func(t *testing.T, e *repostEnv, pg bool) {
		data := &fake1CData{rows: map[string][]map[string]any{}}
		e.ok("PUT", "onec/sources/buh", map[string]any{"url": fake1CSync(t, data).URL + "/Buh"})
		group := func(n int, title string, parent int) map[string]any {
			return el1C(n, title, map[string]any{"IsFolder": true, "Parent_Key": g(parent)})
		}
		sync := func() map[string]any {
			list, _ := e.ok("POST", "catalogs/Places/onec-sync", map[string]any{})["catalogs"].([]any)
			return list[0].(map[string]any)
		}
		data.set("Catalog_Places", group(1, "X", 2), group(2, "Y", 0))
		sync()
		id := map[string]string{}
		_, rows := rbacCallArr(t, e.ts.URL+"/api/v1/catalogs/Places", "")
		for _, r := range rows {
			m := r.(map[string]any)
			id[asString(m["title"])] = asString(m["id"])
		}
		e.wantParent("boşida", id["X"], id["Y"])

		data.set("Catalog_Places", group(2, "Y", 1), group(1, "nomi juda uzun guruh", 0))
		r := sync()
		if r["skipped_count"] != float64(1) || !strings.Contains(asString(r["warnings"]), "aylana") {
			t.Errorf("hisobot: %v", r)
		}
		e.wantParent("ötkazib yuborilgan", id["X"], id["Y"])
		e.wantParent("aylana beradigan", id["Y"], "")

		data.set("Catalog_Places", group(2, "Y", 1), group(1, "X", 0))
		sync()
		e.wantParent("tuzatilgaç", id["X"], "")
		e.wantParent("tuzatilgaç", id["Y"], id["X"])
	})
}
