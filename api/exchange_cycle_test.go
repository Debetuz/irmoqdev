package api

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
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

func TestGroupCycles(t *testing.T) {
	got := groupCycles(map[string]string{"a": "", "b": "a", "d": "c", "c": "e", "e": "d", "f": "c", "h": "h", "x": "yöq"})
	if !slices.Equal(got, []string{"c", "h"}) {
		t.Errorf("aylanalar: %v", got)
	}
}
