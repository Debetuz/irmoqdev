package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// «Köriş» (O120): saqlanmagan hisobot natijasi saqlab qöllangandagi bilan bir xil, fayl va sxema özgarmaydi.
func TestConfiguratorReport_Preview(t *testing.T) {
	var srv *Server
	ts, dir := testConfiguratorServerWith(t, func(s *Server) { srv = s })
	api := ts.URL + "/api/v1/"
	unit := func(title string) any {
		_, b := doJSON(t, http.MethodPost, api+"catalogs/Units", map[string]any{"title": title})
		return b["id"]
	}
	dona, kg := unit("dona"), unit("kg")
	for _, it := range []map[string]any{{"title": "A", "unit": dona, "price": "100.00"}, {"title": "B", "unit": dona, "price": "7.50"}, {"title": "C", "unit": kg, "price": "30.10"}} {
		if resp, b := doJSON(t, http.MethodPost, api+"catalogs/Items", it); resp.StatusCode != http.StatusCreated {
			t.Fatalf("tovar: %d %v", resp.StatusCode, b)
		}
	}
	tree := func() map[string]string {
		out := map[string]string{}
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, _ error) error {
			if !d.IsDir() {
				b, _ := os.ReadFile(p)
				out[p] = string(b)
			}
			return nil
		})
		return out
	}
	preview := func(name string, rep map[string]any, run bool, params map[string]any) (int, map[string]any) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, api+"configurator/reports/"+name+"/preview", map[string]any{"report": rep, "run": run, "params": params})
		return resp.StatusCode, b
	}

	byQuery := map[string]any{
		"title":  "Narxlar",
		"query":  "SELECT i.title AS title, i.unit AS unit, i.price AS price\nFROM Catalog.Items AS i\nWHERE i.price >= &Min\nORDER BY title\nTOTALS SUM(price) AS total BY OVERALL, unit",
		"format": []map[string]any{{"field": "price", "op": "ge", "value": "100", "style": "warn"}},
		"chart":  map[string]any{"type": "bar", "label": "title", "value": "price"},
	}
	bySource := map[string]any{"title": "Birlik", "source": "Catalog.Items", "group_by": []string{"unit"}, "totals": []string{"price"},
		"format": []map[string]any{{"field": "price", "op": "lt", "value": "50", "style": "danger"}}}
	for _, c := range []struct {
		name   string
		rep    map[string]any
		params map[string]any
		qs     string
		cols   int
		rows   int
	}{
		{"PvQuery", byQuery, map[string]any{"Min": "10"}, "?Min=10", 3, 2},
		{"PvSource", bySource, map[string]any{"unit": dona}, "?unit=" + dona.(string), 2, 1},
		{"ItemPrices", bySource, nil, "", 2, 2}, // bor hisobot: disk va sxemadagisi emas, tahrirdagisi
	} {
		before, reg := tree(), srv.reg()
		code, def := preview(c.name, c.rep, false, nil)
		if code != http.StatusOK || def["error"] != nil || def["not_applied"] != false || len(def["columns"].([]any)) != c.cols {
			t.Fatalf("%s: taʼrif: %d %v", c.name, code, def)
		}
		code, got := preview(c.name, c.rep, true, c.params)
		if code != http.StatusOK || len(got["rows"].([]any)) != c.rows {
			t.Fatalf("%s: köriş: %d %v", c.name, code, got)
		}
		if !reflect.DeepEqual(before, tree()) || srv.reg() != reg {
			t.Errorf("%s: köriş sxemani özgartirdi", c.name)
		}
		if resp, b := doJSON(t, http.MethodGet, api+"configurator/reports/"+c.name, nil); resp.StatusCode == http.StatusOK && b["rev"] != nil {
			c.rep["rev"] = b["rev"]
		}
		if resp, b := doJSON(t, http.MethodPut, api+"configurator/reports/"+c.name, c.rep); resp.StatusCode >= 300 {
			t.Fatalf("%s: saqlaş: %d %v", c.name, resp.StatusCode, b)
		}
		delete(c.rep, "rev")
		if resp, b := doJSON(t, http.MethodPost, api+"configurator/reload", map[string]any{}); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: qöllaş: %d %v", c.name, resp.StatusCode, b)
		}
		resp, saved := doJSON(t, http.MethodGet, api+"reports/"+c.name+c.qs, nil)
		if resp.StatusCode != http.StatusOK || !reflect.DeepEqual(got, saved) {
			t.Errorf("%s: köriş saqlangandan farq qiladi:\n%v\n%v", c.name, got, saved)
		}
		_, meta := doJSON(t, http.MethodGet, api+"metadata", nil)
		for _, m := range meta["reports"].([]any) {
			if m := m.(map[string]any); m["name"] == c.name && !reflect.DeepEqual(m, def["report"]) {
				t.Errorf("%s: taʼrif /metadata'dan farq qiladi:\n%v\n%v", c.name, def["report"], m)
			}
		}
	}

	// Parametrsiz - haqiqiy hisobotdagi xatoning özi.
	if code, b := preview("PvQuery", byQuery, true, nil); code != http.StatusBadRequest || !strings.Contains(b["error"].(string), "&Min") {
		t.Errorf("parametrsiz: %d %v", code, b)
	}
}

// Xato hisobot: sörovning qatori aytiladi; yöqolgan ustunga qöyilgan qoida ustunlar röyxatini yopmaydi; qöllanmagan maydon - ▶.
func TestConfiguratorReport_PreviewErrors(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	post := func(rep map[string]any, run bool) (int, map[string]any) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reports/Pv/preview", map[string]any{"report": rep, "run": run})
		return resp.StatusCode, b
	}
	q := func(text string, more ...string) map[string]any {
		m := map[string]any{"query": text}
		if len(more) > 0 {
			m["format"] = []map[string]any{{"field": more[0], "op": "eq", "value": "1", "style": "ok"}}
		}
		return m
	}
	code, b := post(q("SELECT i.title AS title\nFROM Catalog.Items AS i\nWHERE i.nomalum = 1"), false)
	if code != http.StatusOK || b["report"] != nil || !strings.Contains(b["error"].(string), "3:7") {
		t.Errorf("xato sörov: %d %v", code, b)
	}
	code, b = post(q("SELECT i.title AS title FROM Catalog.Items AS i", "eski"), false)
	if code != http.StatusOK || len(b["columns"].([]any)) != 1 || !strings.Contains(b["error"].(string), `"eski"`) {
		t.Errorf("yöqolgan ustun: %d %v", code, b)
	}
	if code, b = post(q("SELECT i.title AS title FROM Catalog.Items AS i", "eski"), true); code != http.StatusBadRequest {
		t.Errorf("saqlanmaydigan hisobot bajarildi: %d %v", code, b)
	}

	// Maydon saqlangan, lekin qöllanmagan.
	file := filepath.Join(dir, "catalogs", "units.yaml")
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	next := strings.Replace(string(text), "attributes:", "attributes:\n  - {name: yangi, type: string, length: 10}", 1)
	if err := os.WriteFile(file, []byte(next), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := metadata.LoadDir(dir); err != nil {
		t.Fatal(err)
	}
	fresh := q("SELECT u.yangi AS yangi FROM Catalog.Units AS u")
	if code, b = post(fresh, false); code != http.StatusOK || b["not_applied"] != true || b["error"] != nil || len(b["columns"].([]any)) != 1 {
		t.Errorf("qöllanmagan maydon: %d %v", code, b)
	}
	if code, b = post(fresh, true); code != http.StatusConflict || b["code"] != "schema_not_applied" {
		t.Errorf("qöllanmagan maydon bajarildi: %d %v", code, b)
	}
	// Ikkala sxemada ham xato: diskdagisi aytiladi (yangi maydon emas, haqiqiy xato).
	if _, b = post(q("SELECT u.yangi AS yangi, u.zzz AS zzz FROM Catalog.Units AS u"), false); !strings.Contains(b["error"].(string), "zzz") || strings.Contains(b["error"].(string), "yangi ") {
		t.Errorf("xato matni: %v", b["error"])
	}
	// Boşqa fayl buzuq bölsa ham köriş işlaydi.
	if err := os.WriteFile(file, []byte("kind: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, b = post(q("SELECT i.title AS title FROM Catalog.Items AS i"), true); code != http.StatusOK {
		t.Errorf("boşqa fayldagi xato körişni töxtatdi: %d %v", code, b)
	}
}

// Boşqa hisobotning diskda olib taşlangan, dasturda esa hali turgan havolasi körişni töxtatmaydi; diskda ham tursa - xato aytiladi.
func TestConfiguratorReport_PreviewStaleIncomingLink(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "reports", "from.yaml")
	from := "kind: report\nname: From\nsource: Catalog.Items\ncolumns: [title, price]\n"
	link := "drill: {column: price, open: Report.Pv, filter: {Min: price}}\n"
	target := "kind: report\nname: Pv\nquery: SELECT i.title AS title FROM Catalog.Items AS i WHERE i.price >= &Min\n"
	for f, s := range map[string]string{file: from + link, filepath.Join(dir, "reports", "pv.yaml"): target} {
		if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", map[string]any{}); resp.StatusCode != http.StatusOK {
		t.Fatalf("qayta yuklaş: %d %v", resp.StatusCode, b)
	}
	renamed := map[string]any{"query": "SELECT i.title AS title FROM Catalog.Items AS i WHERE i.price >= &MinNarx"}
	run := func() (int, map[string]any) {
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reports/Pv/preview", map[string]any{"report": renamed, "run": true, "params": map[string]any{"MinNarx": "1"}})
		return resp.StatusCode, b
	}
	if code, b := run(); code != http.StatusBadRequest || !strings.Contains(fmt.Sprint(b["error"]), "Min") {
		t.Errorf("havola joyida: saqlanmaydigan hisobot %d %v", code, b)
	}
	if err := os.WriteFile(file, []byte(from), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, b := run(); code != http.StatusOK {
		t.Errorf("eski havola körişni töxtatdi: %d %v", code, b)
	}
}

// Köriş faylda bor, konstruktor bilmaydigan kalitlarni ham hisobga oladi (param_synonyms).
func TestConfiguratorReport_PreviewKeepsFileKeys(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	text := "kind: report\nname: Pv\nquery: SELECT i.title AS title FROM Catalog.Items AS i WHERE i.price >= &Min\nparam_synonyms:\n  Min: {ru: Мин}\n"
	if err := os.WriteFile(filepath.Join(dir, "reports", "pv.yaml"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]bool{
		"SELECT i.title AS title FROM Catalog.Items AS i WHERE i.price <= &Min": true,
		"SELECT i.title AS title FROM Catalog.Items AS i":                       false, // parametr ketdi: sinonimi saqlaşda ham olinadi
	} {
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reports/Pv/preview", map[string]any{"report": map[string]any{"query": query}})
		j, _ := json.Marshal(b)
		if resp.StatusCode != http.StatusOK || b["error"] != nil || strings.Contains(string(j), "Мин") != want {
			t.Errorf("%s: %d %s", query, resp.StatusCode, j)
		}
	}
}
