package api

import (
	"encoding/base64"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// BI-3 (0.30): bazadagi diagramma va dashbord - yaratiş/tahrir (egasi, versiya), ko'riniş (shared), katalog,
// slayser va cross-filter parametri, slayser qiymatlari, işlatilgan diagrammani o'çiriş, naşr (YAML + qayta yuklaş).
func biObjectsSchema(t *testing.T) string {
	fs := maps.Clone(biChartFS)
	fs["roles/author.yaml"] = &fstest.MapFile{Data: []byte("kind: role\nname: Author\npermissions:\n  system: [bi_author]\n  datasets: {Sales: [read]}\n")}
	dir := t.TempDir()
	for p, f := range fs {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestSQLite_BIObjects(t *testing.T) {
	dir := biObjectsSchema(t)
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	runBIObjects(t, dir, func(mod func(*Server)) *httptest.Server { return testServerSQLiteReg(t, reg, nil, mod) })
}

func TestIntegration_BIObjects(t *testing.T) {
	dir := biObjectsSchema(t)
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	runBIObjects(t, dir, func(mod func(*Server)) *httptest.Server { return testServerPostgresReg(t, reg, nil, mod) })
}

func runBIObjects(t *testing.T, dir string, server func(func(*Server)) *httptest.Server) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	var srv *Server
	ts := server(func(s *Server) {
		srv = s
		s.AuthPath = authPath
		s.SchemaDir = dir
		s.Now = func() time.Time { return time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC) }
	})
	base := ts.URL + "/api/v1"
	csv := "date;region;client;amount;plan\n2026-11-10;North;A;200.00;150\n2026-11-12;North;B;50.00;60\n2026-11-20;South;C;30.00;40\n"
	if code, b := rbacCall(t, "POST", base+"/bi/datasets/Sales/refresh", "", map[string]any{"file": map[string]any{"name": "s.csv",
		"data": base64.StdEncoding.EncodeToString([]byte(csv))}}); code != http.StatusOK {
		t.Fatalf("yuklaş: %d %v", code, b)
	}
	const pw = "correct-horse-1"
	if code, b := rbacCall(t, "POST", base+"/users", "", map[string]any{"name": "boss", "password": pw}); code != http.StatusCreated {
		t.Fatalf("admin: %v", b)
	}
	boss := rbacLogin(t, ts.URL, "boss", pw)
	for _, u := range []map[string]any{{"name": "author", "password": pw, "roles": []string{"Author"}},
		{"name": "author2", "password": pw, "roles": []string{"Author"}}, {"name": "viewer", "password": pw, "roles": []string{"Viewer"}}} {
		if code, b := rbacCall(t, "POST", base+"/users", boss, u); code != http.StatusCreated {
			t.Fatalf("user: %v", b)
		}
	}
	author, author2, viewer := rbacLogin(t, ts.URL, "author", pw), rbacLogin(t, ts.URL, "author2", pw), rbacLogin(t, ts.URL, "viewer", pw)
	nov := "start=2026-11-01T00:00:00Z&end=2026-12-01T00:00:00Z&unit=month"
	put := func(tok, kind, name string, body map[string]any) (int, map[string]any) {
		t.Helper()
		return rbacCall(t, "PUT", base+"/bi/objects/"+kind+"/"+name, tok, body)
	}
	rows := func(b map[string]any, dim, m string) string {
		var out []string
		rs, _ := b["rows"].([]any)
		for _, r := range rs {
			c := r.(map[string]any)["cells"].(map[string]any)
			out = append(out, fmt.Sprint(c[dim], "=", strings.TrimRight(strings.TrimRight(fmt.Sprint(c[m]), "0"), ".")))
		}
		return strings.Join(out, " ")
	}
	pie := map[string]any{"dataset": "Sales", "type": "pie", "title": "Mijozlar", "folder": "Savdo", "dimensions": []string{"client"}, "measures": []string{"revenue"},
		"sort": []map[string]any{{"key": "revenue", "desc": true}}}

	// Yaratiş: bi_author - ha, viewer - 403; noto'g'ri spetsifikatsiya - 400; sxemadagi nom - 409.
	if code, b := put(author, "chart", "MyPie", map[string]any{"spec": pie}); code != http.StatusCreated || b["version"].(float64) != 1 || b["owner"] != "author" {
		t.Fatalf("yaratiş: %d %v", code, b)
	}
	if code, _ := put(viewer, "chart", "V", map[string]any{"spec": pie}); code != http.StatusForbidden {
		t.Errorf("viewer yaratiş: %d", code)
	}
	if code, b := put(author, "chart", "Bad", map[string]any{"spec": map[string]any{"dataset": "Sales", "type": "pie", "measures": []string{"nope"}}}); code != http.StatusBadRequest {
		t.Errorf("xato spec: %d %v", code, b)
	}
	if code, _ := put(author, "chart", "ByRegion", map[string]any{"spec": pie}); code != http.StatusConflict {
		t.Errorf("sxemadagi nom: %d", code)
	}
	// Ko'riniş: shared emas - faqat egasi (va admin).
	if code, b := rbacCall(t, "GET", base+"/bi/charts/MyPie/data?"+nov, author, nil); code != http.StatusOK || rows(b, "client", "revenue") != "A=200 B=50 C=30" {
		t.Fatalf("egasi: %d %v", code, b)
	}
	if code, _ := rbacCall(t, "GET", base+"/bi/charts/MyPie/data?"+nov, viewer, nil); code != http.StatusNotFound {
		t.Errorf("viewer (shared emas): %d", code)
	}
	// Tahrir: boşqa yasovçi - 403; eski versiya - 409; to'g'ri versiya - shared.
	if code, _ := put(author2, "chart", "MyPie", map[string]any{"spec": pie, "version": 1}); code != http.StatusForbidden {
		t.Errorf("boşqa yasovçi: %d", code)
	}
	if code, _ := put(author, "chart", "MyPie", map[string]any{"spec": pie, "version": 0}); code != http.StatusConflict {
		t.Errorf("eski versiya: %d", code)
	}
	if code, b := put(author, "chart", "MyPie", map[string]any{"spec": pie, "version": 1, "shared": true}); code != http.StatusOK || b["version"].(float64) != 2 {
		t.Fatalf("tahrir: %d %v", code, b)
	}
	if code, _ := rbacCall(t, "GET", base+"/bi/charts/MyPie/data?"+nov, viewer, nil); code != http.StatusOK {
		t.Errorf("viewer (shared): %d", code)
	}
	// Slayser / cross-filter: filter=ölçov=qiymat; ustuni yo'q - e'tiborsiz.
	if code, b := rbacCall(t, "GET", base+"/bi/charts/MyPie/data?"+nov+"&filter=region=North&filter=nope=1", viewer, nil); code != http.StatusOK || rows(b, "client", "revenue") != "A=200 B=50" {
		t.Errorf("filter: %d %v", code, b)
	}
	if code, b := rbacCall(t, "GET", base+"/bi/charts/MyPie/data?"+nov+"&filter=region=North&filter=region=South", viewer, nil); code != http.StatusOK || rows(b, "client", "revenue") != "A=200 B=50 C=30" {
		t.Errorf("filter in: %d %v", code, b)
	}
	if code, b := rbacCall(t, "GET", base+"/bi/charts/ByMonth/data?filter=date:month=2026-11&filter=client=A", viewer, nil); code != http.StatusOK || rows(b, "date:month", "revenue") != "2026-11=200" {
		t.Errorf("filter sana bo'lagi: %d %v", code, b)
	}
	if code, b := rbacCall(t, "GET", base+"/bi/datasets/Sales/values?field=region", viewer, nil); code != http.StatusOK || len(b["rows"].([]any)) != 2 {
		t.Errorf("slayser qiymatlari: %d %v", code, b)
	}
	// Dashbord: faqat diagramma vidjetlari; slayser, to'r.
	dash := map[string]any{"title": "Mening panelim", "folder": "Savdo", "filters": []map[string]any{{"field": "region"}},
		"params": []map[string]any{{"name": "period", "type": "period"}},
		"widgets": []map[string]any{{"chart": "MyPie", "layout": map[string]any{"x": 0, "y": 0, "w": 6, "h": 4}},
			{"chart": "ByRegion", "layout": map[string]any{"x": 6, "y": 0, "w": 6, "h": 4}}}}
	if code, b := put(author, "dashboard", "MyDash", map[string]any{"spec": dash}); code != http.StatusCreated {
		t.Fatalf("dashbord: %d %v", code, b)
	}
	if code, _ := put(author, "dashboard", "KpiDash", map[string]any{"spec": map[string]any{"widgets": []map[string]any{{"dataset": "Sales", "view": "kpi", "value": "revenue"}}}}); code != http.StatusBadRequest {
		t.Errorf("diagrammasiz vidjet: %d", code)
	}
	code, d := rbacCall(t, "GET", base+"/bi/dashboards/MyDash", author, nil)
	ws, _ := d["widgets"].([]any)
	if code != http.StatusOK || d["source"] != "db" || len(ws) != 2 || ws[0].(map[string]any)["chart"].(map[string]any)["type"] != "pie" ||
		ws[1].(map[string]any)["layout"].(map[string]any)["x"].(float64) != 6 || len(d["filters"].([]any)) != 1 {
		t.Fatalf("dashbord GET: %d %v", code, d)
	}
	if code, _ := rbacCall(t, "GET", base+"/bi/dashboards/MyDash", viewer, nil); code != http.StatusNotFound {
		t.Errorf("viewer dashbord (shared emas): %d", code)
	}
	if code, _ := rbacCall(t, "GET", base+"/bi/dashboards/D", viewer, nil); code != http.StatusForbidden {
		t.Errorf("viewer sxemadagi dashbord (run huquqi yo'q): %d", code)
	}
	// Katalog.
	_, cat := rbacCall(t, "GET", base+"/bi/catalog", author, nil)
	names := func(list any) string {
		var out []string
		for _, x := range list.([]any) {
			m := x.(map[string]any)
			out = append(out, fmt.Sprint(m["name"], ":", m["source"]))
		}
		return strings.Join(out, " ")
	}
	if !strings.Contains(names(cat["charts"]), "MyPie:db") || !strings.Contains(names(cat["charts"]), "ByRegion:config") ||
		!strings.Contains(names(cat["dashboards"]), "MyDash:db") || cat["can_author"] != true || cat["can_publish"] != false {
		t.Errorf("katalog (author): %v", cat)
	}
	_, cat = rbacCall(t, "GET", base+"/bi/catalog", viewer, nil)
	if strings.Contains(names(cat["dashboards"]), "MyDash") || !strings.Contains(names(cat["charts"]), "MyPie:db") || cat["can_author"] != false {
		t.Errorf("katalog (viewer): %v", cat)
	}
	// O'çiriş: dashbordda işlatilgan diagramma - 409; boşqa yasovçi - 403.
	if code, _ := rbacCall(t, "DELETE", base+"/bi/objects/chart/MyPie", author, nil); code != http.StatusConflict {
		t.Errorf("işlatilgan diagramma: %d", code)
	}
	if code, _ := put(author, "chart", "Tmp", map[string]any{"spec": pie}); code != http.StatusCreated {
		t.Fatal("tmp")
	}
	if code, _ := rbacCall(t, "DELETE", base+"/bi/objects/chart/Tmp", author2, nil); code != http.StatusNotFound {
		t.Errorf("boşqa yasovçi o'çiriş (ko'rinmaydi): %d", code)
	}
	if code, _ := rbacCall(t, "DELETE", base+"/bi/objects/chart/Tmp", author, nil); code != http.StatusNoContent {
		t.Errorf("o'çiriş: %d", code)
	}
	// Naşr: faqat admin; dashbord o'z diagrammasi bilan YAML'ga, sxema qayta yuklanadi, bazadagi yozuvlar o'çadi.
	if code, _ := rbacCall(t, "POST", base+"/bi/objects/dashboard/MyDash/publish", author, nil); code != http.StatusForbidden {
		t.Errorf("yasovçi naşri: %d", code)
	}
	code, pb := rbacCall(t, "POST", base+"/bi/objects/dashboard/MyDash/publish", boss, nil)
	if code != http.StatusOK || !strings.Contains(fmt.Sprint(pb["published"]), "bi_charts/MyPie.yaml") {
		t.Fatalf("naşr: %d %v", code, pb)
	}
	reg := srv.reg()
	md := reg.Dashboards["MyDash"]
	if reg.Charts["MyPie"] == nil || md == nil || md.Widgets[1].Layout.X != 6 || md.Folder != "Savdo" || len(md.Filters) != 1 || md.Period == nil {
		t.Fatalf("naşrdan keyin sxema: %+v %+v", reg.Charts["MyPie"], md)
	}
	if code, b := rbacCall(t, "GET", base+"/bi/objects/chart/MyPie", boss, nil); code != http.StatusNotFound {
		t.Errorf("bazadagi yozuv qolgan: %d %v", code, b)
	}
	if _, err := os.Stat(filepath.Join(dir, "dashboards", "MyDash.yaml")); err != nil {
		t.Errorf("fayl: %v", err)
	}
}
