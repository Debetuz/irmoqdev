package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

// "Еще больше возможностей" (2026-12-12): öçiq opsiya yaşirgan obyekt va maydonlar /metadata'da yöq,
// yoqilgandan keyin bor; API obyektning özini rad etmaydi.
func TestSQLite_Features_HideAndShow(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/c.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Chars\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"documents/d.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Sale\nheader:\n" +
			"  - {name: note, type: string, length: 20, optional: true}\n  - {name: total, type: string, length: 20}\n" +
			"form:\n  groups:\n    - {title: Main, fields: [note, total]}\n" +
			"tabular_sections:\n  rows:\n    - {name: ch, type: ref, ref: Catalog.Chars, optional: true}\n    - {name: qty, type: decimal, precision: 10, scale: 2}\n")},
		"constants/c.yaml": &fstest.MapFile{Data: []byte("kind: constants\nconstants:\n  - name: use_chars\n    type: bool\n    default: false\n" +
			"    feature:\n      group: {ru: \"Товары\"}\n      hides: [Catalog.Chars, Document.Sale.rows.ch, Document.Sale.note]\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, nil, nil)
	base := ts.URL + "/api/v1"
	look := func() (catalogs int, header, rows []string, groupFields []any, feat map[string]any) {
		t.Helper()
		_, m := doJSON(t, http.MethodGet, base+"/metadata", nil)
		catalogs = len(m["catalogs"].([]any))
		d := m["documents"].([]any)[0].(map[string]any)
		for _, f := range d["header"].([]any) {
			header = append(header, f.(map[string]any)["name"].(string))
		}
		for _, f := range d["sections"].([]any)[0].(map[string]any)["fields"].([]any) {
			rows = append(rows, f.(map[string]any)["name"].(string))
		}
		groupFields = d["form"].(map[string]any)["groups"].([]any)[0].(map[string]any)["fields"].([]any)
		feat = m["features"].([]any)[0].(map[string]any)
		return
	}
	c, hdr, rows, gf, feat := look()
	if c != 0 || len(hdr) != 1 || hdr[0] != "total" || len(rows) != 1 || rows[0] != "qty" || len(gf) != 1 || feat["value"] != false {
		t.Fatalf("öçiq: catalogs=%d header=%v rows=%v form=%v feat=%v", c, hdr, rows, gf, feat)
	}
	// ?all=1 - faqat Konfigurator bor serverda (bu yerda SchemaDir yöq): oddiy foydalanuvçiga yaşirilgan holiça qoladi.
	if _, m := doJSON(t, http.MethodGet, base+"/metadata?all=1", nil); len(m["catalogs"].([]any)) != 0 {
		t.Fatalf("all=1 Konfiguratorsiz: %v", m["catalogs"])
	}
	// Faqat interfeys: ma'lumotnoma API orqali işlaydi.
	if resp, b := doJSON(t, http.MethodPost, base+"/catalogs/Chars", map[string]any{"title": "Qizil"}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("API: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPut, base+"/constants", map[string]any{"values": map[string]any{"use_chars": true}, "version": 0}); resp.StatusCode != http.StatusOK {
		t.Fatalf("yoqiş: %d %v", resp.StatusCode, b)
	}
	c, hdr, rows, gf, feat = look()
	if c != 1 || len(hdr) != 2 || len(rows) != 2 || len(gf) != 2 || feat["value"] != true {
		t.Fatalf("yoqiq: catalogs=%d header=%v rows=%v form=%v feat=%v", c, hdr, rows, gf, feat)
	}
}

// Konfigurator uçun (2026-12-26): GET /metadata?all=1 öçiq opsiya yaşirgan obyekt va maydonlarni ham beradi.
func TestFeatures_AllForConfigurator(t *testing.T) {
	dir := testutil.TempDir(t)
	for p, c := range map[string]string{
		"catalogs/c.yaml":  "kind: catalog\nname: Chars\nattributes:\n  - {name: title, type: string, length: 50}\n",
		"documents/d.yaml": "kind: document\nname: Sale\nheader:\n  - {name: note, type: string, length: 20, optional: true}\n  - {name: total, type: string, length: 20}\n",
		"constants/c.yaml": "kind: constants\nconstants:\n  - name: use_chars\n    type: bool\n    default: false\n" +
			"    feature:\n      group: {ru: \"Товары\"}\n      hides: [Catalog.Chars, Document.Sale.note]\n",
	} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, nil, func(s *Server) { s.SchemaDir = dir })
	for q, want := range map[string]int{"": 0, "?all=1": 1} {
		_, m := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata"+q, nil)
		if got := len(m["catalogs"].([]any)); got != want {
			t.Errorf("%q: catalogs %d, kutilgani %d", q, got, want)
		}
		if got := len(m["documents"].([]any)[0].(map[string]any)["header"].([]any)); got != want+1 {
			t.Errorf("%q: header %d, kutilgani %d", q, got, want+1)
		}
	}
}

// Registr ölçovi va hisobot ustuni (0.58): öçiq opsiyada /metadata'da ham, hisobot javobi va filtrida ham yöq.
func TestSQLite_Features_RegisterAndReport(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/c.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Orgs\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"registers/r.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Cash\ntype: balance\ndimensions:\n  - {name: org, type: ref, ref: Catalog.Orgs}\n" +
			"  - {name: place, type: string, length: 20}\nlock_order: [org, place]\nresources:\n  - {name: amount, type: decimal, precision: 10, scale: 2}\n")},
		"reports/a.yaml": &fstest.MapFile{Data: []byte("kind: report\nname: Src\nsource: Register.Cash\ncolumns: [org, place, amount]\n")},
		"reports/b.yaml": &fstest.MapFile{Data: []byte("kind: report\nname: Qry\nquery: |\n  SELECT c.org AS org, c.place AS place FROM Register.Cash AS c\n")},
		"information_registers/i.yaml": &fstest.MapFile{Data: []byte("kind: information_register\nname: Rates\nperiodic: true\nrecorder: true\ndimensions:\n" +
			"  - {name: org, type: ref, ref: Catalog.Orgs}\n  - {name: place, type: string, length: 20}\nfields:\n  - {name: v, type: decimal, precision: 10, scale: 2}\n")},
		"constants/c.yaml": &fstest.MapFile{Data: []byte("kind: constants\nconstants:\n  - name: use_orgs\n    type: bool\n    default: false\n" +
			"    feature:\n      hides: [Register.Cash.org, Report.Qry.org, InformationRegister.Rates.org]\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, nil, nil)
	base := ts.URL + "/api/v1"
	has := func(list any) bool {
		for _, f := range list.([]any) {
			if f.(map[string]any)["name"] == "org" {
				return true
			}
		}
		return false
	}
	check := func(want bool) {
		t.Helper()
		_, m := doJSON(t, http.MethodGet, base+"/metadata", nil)
		if got := has(m["registers"].([]any)[0].(map[string]any)["dimensions"]); got != want {
			t.Errorf("registr ölçovi: %v, kutilgan %v", got, want)
		}
		if got := has(m["info_registers"].([]any)[0].(map[string]any)["dimensions"]); got != want {
			t.Errorf("maʼlumot registri ölçovi: %v, kutilgan %v", got, want)
		}
		for _, r := range m["reports"].([]any) {
			if rm := r.(map[string]any); rm["name"] == "Src" && has(rm["filters"]) != want {
				t.Errorf("hisobot filtri: kutilgan %v, %v", want, rm["filters"])
			}
		}
		for _, n := range []string{"Src", "Qry"} {
			_, r := doJSON(t, http.MethodGet, base+"/reports/"+n, nil)
			if got := has(r["columns"]); got != want {
				t.Errorf("%s ustuni: %v, kutilgan %v", n, got, want)
			}
		}
	}
	check(false)
	if resp, b := doJSON(t, http.MethodPut, base+"/constants", map[string]any{"values": map[string]any{"use_orgs": true}, "version": 0}); resp.StatusCode != http.StatusOK {
		t.Fatalf("yoqiş: %d %v", resp.StatusCode, b)
	}
	check(true)
}

// Opsiya işlatilib öçirilgan: ustunda ikki xil qiymat bölsa u qoladi - aks holda qatorlar farqlanmaydi.
func TestSQLite_Features_ReportColumnWithValues(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/c.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Prices\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: tier, type: string, length: 10}\n")},
		"reports/r.yaml":  &fstest.MapFile{Data: []byte("kind: report\nname: List\nquery: |\n  SELECT p.title AS title, p.tier AS tier FROM Catalog.Prices AS p\n")},
		"constants/c.yaml": &fstest.MapFile{Data: []byte("kind: constants\nconstants:\n  - name: use_tiers\n    type: bool\n    default: false\n" +
			"    feature:\n      hides: [Report.List.tier]\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	base := testServerSQLiteReg(t, reg, nil, nil).URL + "/api/v1"
	for i, c := range []struct {
		tier string
		cols int
	}{{"a", 1}, {"a", 1}, {"b", 2}} {
		if resp, b := doJSON(t, http.MethodPost, base+"/catalogs/Prices", map[string]any{"title": "x", "tier": c.tier}); resp.StatusCode != http.StatusCreated {
			t.Fatalf("yozuv: %d %v", resp.StatusCode, b)
		}
		_, r := doJSON(t, http.MethodGet, base+"/reports/List", nil)
		if got := len(r["columns"].([]any)); got != c.cols {
			t.Errorf("%d-yozuvdan keyin ustunlar %d, kutilgan %d", i+1, got, c.cols)
		}
	}
}
