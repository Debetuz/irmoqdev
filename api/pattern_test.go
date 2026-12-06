package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

func TestSQLite_FieldPattern(t *testing.T) {
	var store storage.Engine
	runFieldPattern(t, testServerSQLiteSavdoWith(t, func(s *Server) { store = s.Store }), &store)
}

func TestIntegration_FieldPattern(t *testing.T) {
	var store storage.Engine
	runFieldPattern(t, testServerPostgresSavdoWith(t, func(s *Server) { store = s.Store }), &store)
}

// B61: Savdo kontragent STIR formati - API, import, HTTP servis; eski noto'g'ri qiymat o'qiladi.
func runFieldPattern(t *testing.T, ts *httptest.Server, store *storage.Engine) {
	cps := ts.URL + "/api/v1/catalogs/Counterparties"
	// Korxona ИНН - 9 raqam; jismoniy shaxs ПИНФЛ - 14 raqam; ikkalasi ixtiyoriy.
	for _, c := range []struct {
		field, v, msg string
		want          int
	}{
		{"tin", "123456789", "", 201}, {"tin", "", "", 201}, {"tin", "1", "STIR - 9 raqam", 400},
		{"tin", "12345678a", "STIR - 9 raqam", 400}, {"tin", "12345678901234", "STIR - 9 raqam", 400},
		{"pinfl", "12345678901234", "", 201}, {"pinfl", "123456789", "JŞŞIR - 14 raqam", 400},
	} {
		resp, b := doJSON(t, http.MethodPost, cps, map[string]any{"title": "K " + c.field + c.v, c.field: c.v})
		if resp.StatusCode != c.want {
			t.Errorf("%s %q: %d %v", c.field, c.v, resp.StatusCode, b)
		}
		if c.want == 400 && !strings.Contains(b["error"].(string), c.msg) {
			t.Errorf("%s %q xato matni: %v", c.field, c.v, b["error"])
		}
	}
	if resp, b := doJSON(t, http.MethodPost, cps, map[string]any{"title": "Chakana xaridor"}); resp.StatusCode != http.StatusCreated {
		t.Errorf("ИНН ва ПИНФЛsiz kontragent: %d %v", resp.StatusCode, b)
	}
	// /metadata UI uchun pattern va xabarni beradi.
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	found := false
	for _, c := range meta["catalogs"].([]any) {
		cm := c.(map[string]any)
		if cm["name"] != "Counterparties" {
			continue
		}
		for _, f := range cm["fields"].([]any) {
			fm := f.(map[string]any)
			if fm["name"] == "tin" && fm["pattern"] == "^([0-9]{9})?$" && fm["pattern_message"].(map[string]any)["ru"] != nil {
				found = true
			}
		}
	}
	if !found {
		t.Error("/metadata da tin pattern yo'q")
	}
	// Import: noto'g'ri STIR qator xatosi, hech narsa yozilmaydi.
	resp, b := doJSON(t, http.MethodPost, cps+"/import", map[string]any{"rows": []map[string]string{
		{"title": "A", "tin": "200000001"}, {"title": "B", "tin": "12"},
	}})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(strings.ToLower(jsonText(b)), "stir") {
		t.Fatalf("import: %d %v", resp.StatusCode, b)
	}
	// Eski baza: formatga mos kelmaydigan qiymat (format qo'shilishidan oldin yozilgan) o'qiladi.
	if err := (*store).Insert(context.Background(), storage.Record{Table: postgres.CatalogTable("Counterparties"), ID: "01a23190-0000-7000-8000-000000000001",
		Fields: map[string]any{"title": "Eski", "tin": "1", "pinfl": "", "phone": "", "address": "", "onec_id": ""}}); err != nil {
		t.Fatal(err)
	}
	if resp, b := doJSON(t, http.MethodGet, cps+"/01a23190-0000-7000-8000-000000000001", nil); resp.StatusCode != http.StatusOK || b["tin"] != "1" {
		t.Fatalf("eski qiymat o'qilmadi: %d %v", resp.StatusCode, b)
	}
}

func jsonText(v any) string {
	var sb strings.Builder
	var walk func(any)
	walk = func(x any) {
		switch y := x.(type) {
		case string:
			sb.WriteString(y + " ")
		case map[string]any:
			for _, e := range y {
				walk(e)
			}
		case []any:
			for _, e := range y {
				walk(e)
			}
		}
	}
	walk(v)
	return sb.String()
}
