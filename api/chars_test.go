package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// ПВХ (xususiyatlar rejasi, 2026-10-02): Items.properties -> ItemProperties (JSON ustun, FK emas).

func TestSQLite_Characteristics(t *testing.T) { runCharacteristics(t, testServerSQLiteDemo(t, nil)) }

func TestIntegration_Characteristics(t *testing.T) {
	runCharacteristics(t, testServerPostgresDemo(t, nil))
}

// Xususiyatdagi katta butun son öqişda yaxlitlanmaydi (float64 da 2^53 dan katta son özgarib ketadi): maʼlumotnoma, hujjat
// sarlavhasi va tabel qismi.
func TestCharacteristics_BigInt(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"chars.yaml": rvFile("kind: chart_of_characteristics\nname: Props\ncharacteristics:\n  - {name: serial, type: int}\n"),
		"cat.yaml":   rvFile("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: props, type: ref, ref: ChartOfCharacteristics.Props}\n"),
		"doc.yaml": rvFile("kind: document\nname: Doc\nheader:\n  - {name: props, type: ref, ref: ChartOfCharacteristics.Props}\n" +
			"tabular_sections:\n  rows:\n    - {name: props, type: ref, ref: ChartOfCharacteristics.Props}\nscript_inline: |\n  x := 1\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	const big = "9007199254740993"
	run := func(t *testing.T, ts *httptest.Server) {
		props := map[string]any{"serial": json.Number(big)}
		for path, body := range map[string]map[string]any{
			"catalogs/Items": {"title": "A", "props": props},
			"documents/Doc":  {"header": map[string]any{"props": props}, "sections": map[string]any{"rows": []map[string]any{{"props": props}}}},
		} {
			resp, made := doJSON(t, http.MethodPost, ts.URL+"/api/v1/"+path, body)
			if resp.StatusCode != http.StatusCreated {
				t.Fatalf("%s: %d %v", path, resp.StatusCode, made)
			}
			r, err := http.Get(ts.URL + "/api/v1/" + path + "/" + made["id"].(string))
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := io.ReadAll(r.Body)
			r.Body.Close()
			if strings.Contains(path, "Doc") && !strings.Contains(string(raw), `"props":"{\"serial\":`) {
				t.Errorf("tabel qismidagi xususiyatlar JSON matn bölişi kerak: %s", raw) // taşqi dasturlar şu şaklga tayangan
			}
			if want := strings.Count(path, "Doc") + 1; strings.Count(string(raw), big) != want {
				t.Errorf("%s: %d marta %s kutilgan: %s", path, want, big, raw)
			}
		}
	}
	t.Run("SQLite", func(t *testing.T) { run(t, testServerSQLiteReg(t, reg, nil, nil)) })
	t.Run("PostgreSQL", func(t *testing.T) { run(t, testServerPostgresReg(t, reg, nil, nil)) })
}

func runCharacteristics(t *testing.T, ts *httptest.Server) {
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	base := ts.URL + "/api/v1/catalogs/Items"
	item := map[string]any{"title": "Stakan", "unit": unit["id"], "price": "5.00"}

	// Xususiyatlarsiz yaratish mumkin (ixtiyoriy, standart — bo'sh obyekt).
	resp, plain := doJSON(t, http.MethodPost, base, item)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("xususiyatsiz: %d %v", resp.StatusCode, plain)
	}
	if props, ok := plain["properties"].(map[string]any); !ok || len(props) != 0 {
		t.Errorf("standart properties: %v", plain["properties"])
	}

	// Xususiyatlar bilan: enum, decimal (MATN), string, bool; null — berilmagan.
	resp, created := doJSON(t, http.MethodPost, base, map[string]any{"title": "Kosa", "unit": unit["id"], "price": "9.00",
		"properties": map[string]any{"color": "red", "weight": "0.250", "size": "M", "fragile": true}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %v", resp.StatusCode, created)
	}
	props := created["properties"].(map[string]any)
	if props["color"] != "red" || props["weight"] != "0.250" || props["size"] != "M" || props["fragile"] != true {
		t.Errorf("properties: %v", props)
	}
	_, got := doJSON(t, http.MethodGet, base+"/"+created["id"].(string), nil)
	if p := got["properties"].(map[string]any); p["weight"] != "0.250" || p["color"] != "red" {
		t.Errorf("get: %v", p)
	}
	_, list := doJSONArray(t, http.MethodGet, base, nil)
	if len(list) != 2 {
		t.Fatalf("list: %d", len(list))
	}
	for _, it := range list {
		if _, ok := it["properties"].(map[string]any); !ok {
			t.Errorf("ro'yxatda properties obyekt bo'lishi kerak: %v", it["properties"])
		}
	}

	// Yangilash: faqat properties.
	if resp, b := doJSON(t, http.MethodPut, base+"/"+created["id"].(string), map[string]any{"version": got["version"], "properties": map[string]any{"color": "blue"}}); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("update: %d %v", resp.StatusCode, b)
	}
	_, got = doJSON(t, http.MethodGet, base+"/"+created["id"].(string), nil)
	if p := got["properties"].(map[string]any); p["color"] != "blue" || len(p) != 1 {
		t.Errorf("yangilangan: %v", p)
	}

	// Xatolar: noma'lum xususiyat, noto'g'ri enum, decimal SON (matn emas), obyekt emas.
	bad := map[string]any{
		"noma'lum":       map[string]any{"zzz": "1"},
		"noto'g'ri enum": map[string]any{"color": "green"},
		"decimal son":    map[string]any{"weight": 1.5},
		"obyekt emas":    "red",
	}
	for name, v := range bad {
		resp, b := doJSON(t, http.MethodPost, base, map[string]any{"title": "X", "unit": unit["id"], "price": "1.00", "properties": v})
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d %v (400 kutilgan)", name, resp.StatusCode, b)
		}
	}

	// /metadata: maydon ta'rifida xususiyatlar.
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	found := false
	for _, c := range meta["catalogs"].([]any) {
		m := c.(map[string]any)
		if m["name"] != "Items" {
			continue
		}
		for _, f := range m["fields"].([]any) {
			fm := f.(map[string]any)
			if fm["name"] == "properties" {
				found = fm["ref_kind"] == "chart_of_characteristics" && len(fm["chars"].([]any)) == 4
			}
		}
	}
	if !found {
		t.Error("/metadata'da properties xususiyatlari yo'q")
	}

	// Xususiyat bo'yicha filtr (?properties.color=...): enum, decimal (matn), bool, string.
	mk := func(title string, props map[string]any) {
		if resp, b := doJSON(t, http.MethodPost, base, map[string]any{"title": title, "unit": unit["id"], "price": "1.00", "properties": props}); resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", title, resp.StatusCode, b)
		}
	}
	mk("F1", map[string]any{"color": "black", "weight": "2.500", "fragile": true, "size": "L"})
	mk("F2", map[string]any{"color": "black", "weight": "1.000", "fragile": false})
	mk("F3", map[string]any{"color": "white", "fragile": true})
	count := func(q string) int {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodGet, base+"?"+q, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d", q, resp.StatusCode)
		}
		return len(rows)
	}
	for q, want := range map[string]int{
		"properties.color=black": 2, "properties.color=white": 1, "properties.fragile=true": 2, "properties.fragile=false": 1,
		"properties.weight=2.500": 1, "properties.size=L": 1, "properties.color=black&properties.fragile=true": 1,
	} {
		if got := count(q); got != want {
			t.Errorf("%s: %d (kutilgan %d)", q, got, want)
		}
	}
	for _, q := range []string{"properties.zzz=1", "properties.color=green", "title.x=1", "nope.color=red"} {
		if resp, _ := doJSON(t, http.MethodGet, base+"?"+q, nil); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d (400 kutilgan)", q, resp.StatusCode)
		}
	}
}
