package api

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Bir bazada A guruhi B içiga, boşqasida B guruhi A içiga köçirilsa, almaşuvdan keyin aylana qolmaydi: ikkala baza bir xil
// daraxtga keladi, guruhlar körinadi va uçraşuv röyxatga tuşadi (O138).
func TestSQLite_ExchangeGroupCycle(t *testing.T) {
	reg := exchangeSchema(t)
	runExchangeGroupCycle(t, func() (*httptest.Server, *httptest.Server) {
		return testServerSQLiteReg(t, reg, nil, nil), testServerSQLiteReg(t, reg, nil, nil)
	})
}

func TestIntegration_ExchangeGroupCycle(t *testing.T) {
	if os.Getenv("IRMOQ_TEST_DATABASE_URL") == "" { // iç testdan tuşgan Skip ota testni yiqitadi
		t.Skip("IRMOQ_TEST_DATABASE_URL örnatilmagan")
	}
	reg := exchangeSchema(t)
	runExchangeGroupCycle(t, func() (*httptest.Server, *httptest.Server) {
		return testServerSQLiteReg(t, reg, nil, nil), testServerPostgresReg(t, reg, nil, nil)
	})
}

func runExchangeGroupCycle(t *testing.T, pair func() (*httptest.Server, *httptest.Server)) {
	for _, c := range []struct {
		name   string
		center bool
		swap   bool // filialda kiçik id li guruh köçiriladi
	}{{"teng", false, false}, {"teng, aksinça", false, true}, {"markazli", true, false}, {"markazli, aksinça", true, true}} {
		t.Run(c.name, func(t *testing.T) {
			hq, br := pair()
			H, B := hq.URL+"/api/v1", br.URL+"/api/v1"
			exDo(t, "HQ", "PUT", H+"/exchange/Branches/self", map[string]any{"code": "HQ", "center": c.center})
			exDo(t, "B1", "PUT", B+"/exchange/Branches/self", map[string]any{"code": "B1"})
			exDo(t, "tugun", "PUT", H+"/exchange/Branches/nodes/B1", map[string]any{"url": br.URL}, 201)
			exDo(t, "tugun", "PUT", B+"/exchange/Branches/nodes/HQ", map[string]any{}, 201)
			group := func(title string) string {
				return exDo(t, title, "POST", H+"/catalogs/Items", map[string]any{"title": title, "is_group": true}, 201)["id"].(string)
			}
			g1, g2 := group("G1"), group("G2")
			sync := func() { exDo(t, "almaşuv", "POST", H+"/exchange/Branches/nodes/B1/sync", map[string]any{}) }
			sync()
			move := func(base, id, title, parent string) {
				cur := exDo(t, "öqiş", "GET", base+"/catalogs/Items/"+id, nil)
				exDo(t, "köçiriş", "PUT", base+"/catalogs/Items/"+id, map[string]any{"version": cur["version"], "title": title, "is_group": true, "parent": parent})
			}
			if c.swap {
				move(H, g2, "G2", g1)
				move(B, g1, "G1", g2)
			} else {
				move(H, g1, "G1", g2)
				move(B, g2, "G2", g1)
			}
			sync()
			sync()
			for name, base := range map[string]string{"HQ": H, "B1": B} {
				a, b := exDo(t, name, "GET", base+"/catalogs/Items/"+g1, nil), exDo(t, name, "GET", base+"/catalogs/Items/"+g2, nil)
				if a["parent"] != nil || b["parent"] != g1 {
					t.Errorf("%s: G1 yuqorida, G2 uning içida kutilgan: %v, %v", name, a["parent"], b["parent"])
				}
				if code, m := exCall(t, "POST", base+"/catalogs/Items", map[string]any{"title": "yangi", "parent": g2}); code != http.StatusCreated {
					t.Errorf("%s: guruhga element qöşilmadi: %d %v", name, code, m)
				}
				plans, _ := exDo(t, name, "GET", base+"/exchange", nil)["plans"].([]any)
				if mets, _ := plans[0].(map[string]any)["met"].([]any); len(mets) != 1 {
					t.Errorf("%s: bitta uçraşuv yozuvi kutilgan: %v", name, mets)
				}
			}
		})
	}
}

// Ikkala baza xabarini bir-birinikini qabul qilmasdan oldin tuzgan: aylanani ikkalasi ham özi yeçadi, uçraşuv yozuvi esa bitta
// qoladi. Guruh bitta bazada ikki marta tahrirlangan, demak yozuvning versiyasi bazalarda har xil (O239).
func TestExchangeCycle_BothRepair(t *testing.T) {
	onExchangeBasesWith(t, func(fs fstest.MapFS) {
		fs["catalogs/items.yaml"] = rvFile("kind: catalog\nname: Items\nhierarchical: true\nattributes:\n  - {name: title, type: string, length: 50}\n")
		fs["exchange/branches.yaml"] = rvFile("kind: exchange_plan\nname: Branches\ncontent: [Catalog.Items]\n")
	}, func(t *testing.T, hq, br *repostEnv) {
		g1 := hq.create("catalogs/Items", map[string]any{"title": "G1", "is_group": true})
		g2 := hq.create("catalogs/Items", map[string]any{"title": "G2", "is_group": true})
		send(hq, br)
		send(br, hq)
		move := func(e *repostEnv, id, title string, parent any) {
			t.Helper()
			e.ok("PUT", "catalogs/Items/"+id, map[string]any{"version": e.ok("GET", "catalogs/Items/"+id, nil)["version"], "title": title, "is_group": true, "parent": parent})
		}
		for round := 1; round <= 3; round++ { // ikkinçi aylana - yangi uçraşuv, uçinçisida markaz xabari ikki sahifa, oxirgisi böş
			move(hq, g1, "G1 tahrir", nil)
			move(hq, g1, "G1", g2)
			move(br, g2, "G2", g1)
			fromHQ, fromBR := hq.ok("GET", "exchange/Branches/nodes/B1/export", nil), br.ok("GET", "exchange/Branches/nodes/HQ/export", nil)
			if round == 3 {
				fromHQ["more"] = true
				br.ok("POST", "exchange/Branches/nodes/HQ/import", fromHQ)
				fromHQ["more"], fromHQ["objects"] = false, []any{}
			}
			br.ok("POST", "exchange/Branches/nodes/HQ/import", fromHQ)
			hq.ok("POST", "exchange/Branches/nodes/B1/import", fromBR)
			for range 2 {
				send(hq, br)
				send(br, hq)
			}
			for _, e := range []*repostEnv{hq, br} {
				if a, b := e.ok("GET", "catalogs/Items/"+g1, nil), e.ok("GET", "catalogs/Items/"+g2, nil); a["parent"] != nil || b["parent"] != g1 {
					t.Errorf("%s: G1 yuqorida, G2 uning içida kutilgan: %v, %v", e.node(), a["parent"], b["parent"])
				}
				plans, _ := e.ok("GET", "exchange", nil)["plans"].([]any)
				mets, _ := plans[0].(map[string]any)["met"].([]any)
				if len(mets) != round {
					t.Errorf("%s, %d-aylana: %d ta uçraşuv yozuvi: %v", e.node(), round, len(mets), mets)
				}
				for _, m := range mets { // G1 ni markaz köçirgan, şu tahrir bekor böldi
					if m := m.(map[string]any); m["kept"] != "B1" || m["lost"] != "HQ" {
						t.Errorf("%s, %d-aylana: saqlangani %v, yöqolgani %v", e.node(), round, m["kept"], m["lost"])
					}
				}
			}
			move(br, g2, "G2", nil) // boşlang'iç holat
			send(br, hq)
			send(hq, br)
		}
	})
}

// Guruhni oldingi sahifa köçirgan, keyin şu bazadagi xodim ham köçirgan: aylana uning tahririni bekor qiladi, yuboruvçinikini emas (O239).
func TestExchangeCycle_MovedBetweenPages(t *testing.T) {
	onExchangeBasesWith(t, func(fs fstest.MapFS) {
		fs["catalogs/items.yaml"] = rvFile("kind: catalog\nname: Items\nhierarchical: true\nattributes:\n  - {name: title, type: string, length: 50}\n")
		fs["exchange/branches.yaml"] = rvFile("kind: exchange_plan\nname: Branches\ncontent: [Catalog.Items]\n")
	}, func(t *testing.T, hq, br *repostEnv) {
		var g [3]string // yaratiliş tartibida: g[0] eng kiçik
		for i := range g {
			g[i] = hq.create("catalogs/Items", map[string]any{"title": fmt.Sprint("G", i), "is_group": true})
		}
		send(hq, br)
		send(br, hq)
		move := func(e *repostEnv, i, parent int) {
			t.Helper()
			e.ok("PUT", "catalogs/Items/"+g[i], map[string]any{"version": e.ok("GET", "catalogs/Items/"+g[i], nil)["version"], "title": fmt.Sprint("G", i), "is_group": true, "parent": g[parent]})
		}
		page := func(only int, more bool) {
			t.Helper()
			msg := hq.ok("GET", "exchange/Branches/nodes/B1/export", nil)
			msg["more"], msg["objects"] = more, slices.DeleteFunc(msg["objects"].([]any), func(o any) bool { return o.(map[string]any)["id"] != g[only] })
			br.ok("POST", "exchange/Branches/nodes/HQ/import", msg)
		}
		move(hq, 0, 1)
		page(0, true)
		move(br, 0, 2)
		move(hq, 2, 0)
		page(2, false)
		plans, _ := br.ok("GET", "exchange", nil)["plans"].([]any)
		mets, _ := plans[0].(map[string]any)["met"].([]any)
		if len(mets) != 1 || mets[0].(map[string]any)["kept"] != "HQ" || mets[0].(map[string]any)["lost"] != "B1" {
			t.Errorf("filialdagi köçiriş bekor bölgan, yozuv: %v", mets)
		}
	})
}

func TestGroupCycles(t *testing.T) {
	got := groupCycles(map[string]string{"a": "", "b": "a", "d": "c", "c": "e", "e": "d", "f": "c", "h": "h", "x": "yöq"})
	if !slices.Equal(got, []string{"c", "h"}) {
		t.Errorf("aylanalar: %v", got)
	}
}

// Manbada turgan aylana böş bazaga birinçi almaşuvda ham tuşadi: avval xabar havola xatosi bilan rad etilardi (O205). Guruh
// bölmagan özaro havola (analog) esa xato emas, u ösandayligiça qoladi.
func TestSQLite_ExchangeCycleToEmpty(t *testing.T) {
	runExchangeCycleToEmpty(t, func(reg *metadata.SchemaRegistry) *httptest.Server { return testServerSQLiteReg(t, reg, nil, nil) })
}

func TestIntegration_ExchangeCycleToEmpty(t *testing.T) {
	runExchangeCycleToEmpty(t, func(reg *metadata.SchemaRegistry) *httptest.Server { return testServerPostgresReg(t, reg, nil, nil) })
}

func runExchangeCycleToEmpty(t *testing.T, branch func(*metadata.SchemaRegistry) *httptest.Server) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nhierarchical: true\nattributes:\n  - {name: title, type: string, length: 50}\n" +
			"  - {name: analog, type: ref, ref: Catalog.Items, optional: true}\n")},
		"branches.yaml": &fstest.MapFile{Data: []byte("kind: exchange_plan\nname: Branches\ncontent: [Catalog.Items]\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	var src *Server
	hq, br := testServerSQLiteReg(t, reg, nil, func(s *Server) { src = s }), branch(reg)
	H, B := hq.URL+"/api/v1", br.URL+"/api/v1"
	exDo(t, "HQ", "PUT", H+"/exchange/Branches/self", map[string]any{"code": "HQ"})
	exDo(t, "B1", "PUT", B+"/exchange/Branches/self", map[string]any{"code": "B1"})
	exDo(t, "tugun", "PUT", H+"/exchange/Branches/nodes/B1", map[string]any{"url": br.URL}, 201)
	exDo(t, "tugun", "PUT", B+"/exchange/Branches/nodes/HQ", map[string]any{}, 201)
	add := func(body map[string]any) string {
		return exDo(t, "yangi", "POST", H+"/catalogs/Items", body, 201)["id"].(string)
	}
	g1, g2 := add(map[string]any{"title": "G1", "is_group": true}), add(map[string]any{"title": "G2", "is_group": true})
	db := src.Store.(interface{ DB() *sql.DB }).DB() // 0.70 gaça almaşuv qoldirgan aylana: API uni yaratmaydi
	for id, parent := range map[string]string{g1: g2, g2: g1} {
		if _, err := db.Exec("UPDATE catalog_items SET parent = ? WHERE id = ?", parent, id); err != nil {
			t.Fatal(err)
		}
	}
	a := add(map[string]any{"title": "A"})
	b := add(map[string]any{"title": "B", "analog": a})
	cur := exDo(t, "A", "GET", H+"/catalogs/Items/"+a, nil)
	exDo(t, "A", "PUT", H+"/catalogs/Items/"+a, map[string]any{"version": cur["version"], "title": "A", "analog": b})

	for range 2 { // ikkinçisida filialdagi yeçim markazga qaytadi
		exDo(t, "almaşuv", "POST", H+"/exchange/Branches/nodes/B1/sync", map[string]any{})
	}
	for name, base := range map[string]string{"HQ": H, "B1": B} {
		get := func(id, field string) any { return exDo(t, name, "GET", base+"/catalogs/Items/"+id, nil)[field] }
		if top, in := get(g1, "parent"), get(g2, "parent"); top != nil || in != g1 {
			t.Errorf("%s: G1 yuqorida, G2 uning içida kutilgan: %v, %v", name, top, in)
		}
		if x, y := get(a, "analog"), get(b, "analog"); x != b || y != a {
			t.Errorf("%s: analoglar: %v, %v", name, x, y)
		}
	}
	// Uçinçi almaşuvda yangi narsa yöq: havolani keyin yozgan qadam qaytma özgariş bölib aylanib yurmaydi.
	res := exDo(t, "almaşuv", "POST", H+"/exchange/Branches/nodes/B1/sync", map[string]any{})
	if s := fmt.Sprint(res); strings.Contains(s, "error:") {
		t.Errorf("uçinçi almaşuv: %s", s)
	}
}
