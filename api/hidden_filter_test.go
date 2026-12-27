package api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Yaşirin maydon (hidden_fields) röyxat parametrlari orqali ham bilinmaydi (0.60.2 töliq sinovi, 3.1 № 2): qiymat
// javobda yöq, lekin `?price=777.77` filtri "topildi / topilmadi" deb uni taxmin qilişga imkon berardi. Filtr, oraliq,
// saralaş - 403; qidiruv va sxemaning standart tartibi yaşirin maydonni hisobga olmaydi.
func hiddenFilterReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": f("kind: catalog\nname: Items\norder_by: [cost]\nattributes:\n  - {name: title, type: string, length: 50}\n" +
			"  - {name: price, type: decimal, precision: 18, scale: 2}\n  - {name: cost, type: int64}\n  - {name: vendor, type: string, length: 50}\n"),
		"catalogs/codes.yaml": f("kind: catalog\nname: Codes\nsearch_fields: [secret]\nattributes:\n  - {name: title, type: string, length: 50}\n" +
			"  - {name: secret, type: string, length: 50}\n"),
		"documents/sale.yaml": f("kind: document\nname: Sale\nsearch_fields: [note, agent]\nheader:\n  - {name: note, type: string, length: 50}\n" +
			"  - {name: agent, type: string, length: 50}\n  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: bonus, type: int64}\n" +
			"tabular_sections:\n  rows:\n    - {name: quantity, type: int64}\n"),
		"info/prices.yaml": f("kind: information_register\nname: Prices\nperiodic: false\ndimensions:\n  - {name: code, type: string, length: 20}\n" +
			"fields:\n  - {name: price, type: decimal, precision: 18, scale: 2}\n"),
		"roles/clerk.yaml": f("kind: role\nname: Clerk\npermissions:\n  catalogs:\n    Items: [read]\n    Codes: [read]\n  documents:\n    Sale: [read]\n" +
			"  info_registers:\n    Prices: [read]\nhidden_fields:\n  catalogs:\n    Items: [price, cost, vendor]\n    Codes: [secret]\n" +
			"  documents:\n    Sale: [agent, item, bonus]\n  info_registers:\n    Prices: [price]\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_HiddenFieldFilters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runHiddenFieldFilters(t, testServerSQLiteReg(t, hiddenFilterReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func TestIntegration_HiddenFieldFilters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runHiddenFieldFilters(t, testServerPostgresReg(t, hiddenFilterReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func runHiddenFieldFilters(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/"
	const pw = "correct-horse-1"
	post := func(token, path string, body map[string]any) string {
		t.Helper()
		code, m := rbacCall(t, "POST", base+path, token, body)
		if code != http.StatusCreated && code != http.StatusOK {
			t.Fatalf("POST %s: %d %v", path, code, m)
		}
		id, _ := m["id"].(string)
		return id
	}
	post("", "auth/setup", map[string]any{"username": "hidboss", "password": pw})
	admin := rbacLogin(t, ts.URL, "hidboss", pw)
	post(admin, "users", map[string]any{"name": "hidclerk", "password": pw, "roles": []string{"Clerk"}})
	clerk := rbacLogin(t, ts.URL, "hidclerk", pw)

	first := post(admin, "catalogs/Items", map[string]any{"title": "Olma", "price": "777.77", "cost": 9, "vendor": "Maxfiy"})
	post(admin, "catalogs/Items", map[string]any{"title": "Nok", "price": "5.00", "cost": 1, "vendor": "Boshqa"})
	post(admin, "catalogs/Codes", map[string]any{"title": "Kod", "secret": "Maxfiy"})
	post(admin, "documents/Sale", map[string]any{"header": map[string]any{"note": "Izoh", "agent": "Maxfiy", "item": first, "bonus": 7},
		"sections": map[string]any{"rows": []map[string]any{{"quantity": 1}}}})
	post(admin, "info-registers/Prices", map[string]any{"code": "A1", "price": "777.77"})

	// Yaşirin maydon böyiça filtr va saralaş: mos kelgan va kelmagan qiymatda bir xil javob - 403.
	for _, q := range []string{
		"catalogs/Items?price=777.77", "catalogs/Items?price=1.00", "catalogs/Items?cost=9", "catalogs/Items?cost__from=5",
		"catalogs/Items?cost__to=5", "catalogs/Items?sort=cost", "catalogs/Items?vendor=Maxfiy", "catalogs/Items?price=777.77&format=xlsx",
		"documents/Sale?agent=Maxfiy", "documents/Sale?item=" + first, "documents/Sale?item__in=" + first, "documents/Sale?bonus__from=5",
		"documents/Sale?sort=agent", "documents/Sale/counts?agent=Maxfiy", "documents/Sale/counts?item=" + first,
		"info-registers/Prices?price=777.77",
	} {
		if code, _ := rbacCall(t, "GET", base+q, clerk, nil); code != http.StatusForbidden {
			t.Errorf("GET %s: %d, kutilgan 403", q, code)
		}
		if code, _ := rbacCall(t, "GET", base+q, admin, nil); code != http.StatusOK {
			t.Errorf("GET %s (administrator): %d, kutilgan 200", q, code)
		}
	}

	titles := func(token, path string) []string {
		t.Helper()
		code, list := rbacCallArr(t, base+path, token)
		if code != http.StatusOK {
			t.Fatalf("GET %s: %d", path, code)
		}
		out := []string{}
		for _, it := range list {
			m := it.(map[string]any)
			v, ok := m["title"]
			if !ok {
				v = m["note"]
			}
			out = append(out, v.(string))
		}
		return out
	}
	same := func(what string, got []string, want ...string) {
		t.Helper()
		if len(got) != len(want) {
			t.Errorf("%s: %v, kutilgan %v", what, got, want)
			return
		}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%s: %v, kutilgan %v", what, got, want)
				return
			}
		}
	}
	needle := url.QueryEscape("Maxfiy")
	same("administrator qidiruvi", titles(admin, "catalogs/Items?q="+needle), "Olma")
	same("qidiruv (matn maydonlari)", titles(clerk, "catalogs/Items?q="+needle))
	same("köringan maydon qidiruvi", titles(clerk, "catalogs/Items?q=Olma"), "Olma")
	same("administrator qidiruvi (search_fields)", titles(admin, "documents/Sale?q="+needle), "Izoh")
	same("qidiruv (search_fields)", titles(clerk, "documents/Sale?q="+needle))
	same("köringan maydon qidiruvi (search_fields)", titles(clerk, "documents/Sale?q=Izoh"), "Izoh")
	if code, m := rbacCall(t, "GET", base+"documents/Sale/counts?q="+needle, clerk, nil); code != http.StatusOK || m["total"] != float64(0) {
		t.Errorf("counts?q=: %d %v", code, m)
	}
	if code, _ := rbacCall(t, "GET", base+"catalogs/Codes?q="+needle, clerk, nil); code != http.StatusBadRequest {
		t.Errorf("hamma qidiruv maydoni yaşirin: %d, kutilgan 400 (qidiruv öçiq)", code)
	}

	// Standart tartib (order_by: [cost]) ham yaşirin maydonni oçmaydi: unga yaratiliş tartibi.
	same("administrator tartibi", titles(admin, "catalogs/Items"), "Nok", "Olma")
	same("yaşirin maydonli tartib", titles(clerk, "catalogs/Items"), "Olma", "Nok")
	same("köringan maydon filtri", titles(clerk, "catalogs/Items?title=Nok&sort=title"), "Nok")

	// Ekran qidiruv maydonini körsatmasligi uçun /metadata da ham yaşirin qidiruv maydoni yöq.
	_, meta := rbacCall(t, "GET", base+"metadata", clerk, nil)
	for _, c := range meta["catalogs"].([]any) {
		if m := c.(map[string]any); m["name"] == "Codes" {
			if sf, ok := m["search_fields"].([]any); !ok || len(sf) != 0 {
				t.Errorf("metadata search_fields: %v, kutilgan []", m["search_fields"])
			}
		}
	}
}
