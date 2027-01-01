package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Ötkazilgan hujjat faylini öçirib bölmaydi, qöşiş mumkin; yopilgan davrda ikkalasi ham yopiq; hammasi tarixda (O135).
func TestSQLite_PostedAttachments(t *testing.T) {
	runPostedAttachments(t, testServerSQLiteDemo(t, nil))
}
func TestIntegration_PostedAttachments(t *testing.T) {
	runPostedAttachments(t, testServerPostgresDemo(t, nil))
}

func runPostedAttachments(t *testing.T, ts *httptest.Server) {
	api := ts.URL + "/api/v1/"
	must := func(what string, resp *http.Response, body map[string]any, want int, code string) {
		t.Helper()
		if resp.StatusCode != want || (code != "" && fmt.Sprint(body["code"]) != code) {
			t.Errorf("%s: %d %v, kutilgan %d %s", what, resp.StatusCode, body, want, code)
		}
	}
	create := func(path string, body map[string]any) string {
		t.Helper()
		resp, m := doJSON(t, http.MethodPost, api+path, body)
		id, _ := m["id"].(string)
		if id == "" {
			t.Fatalf("%s: %d %v", path, resp.StatusCode, m)
		}
		return id
	}
	unit := create("catalogs/Units", map[string]any{"title": "dona"})
	item := create("catalogs/Items", map[string]any{"title": "Un", "unit": unit, "price": "100.00"})
	partner := create("catalogs/Counterparties", map[string]any{"title": "T", "tin": "100000001"})
	doc := create("documents/Receipt", map[string]any{"header": map[string]any{"supplier": partner, "date": "2026-08-10T09:00:00Z"},
		"sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": "5", "price": "100.00"}}}})
	files := api + "documents/Receipt/" + doc + "/attachments"
	upload := func(name string) (*http.Response, map[string]any) {
		return uploadFile(t, files, name, "image/png", []byte(name))
	}
	del := func(id string) (*http.Response, map[string]any) {
		return doJSON(t, http.MethodDelete, files+"/"+id, nil)
	}
	lock := func(date string) {
		t.Helper()
		resp, m := doJSON(t, http.MethodPut, api+"settings/lock-date", map[string]any{"date": date})
		must("taqiqlaş sanasi", resp, m, 200, "")
	}

	resp, draft := upload("qoralama.png")
	must("qoralamaga qöşiş", resp, draft, 201, "")
	resp, m := del(draft["id"].(string))
	must("qoralamadan öçiriş", resp, m, 204, "")

	resp, scan := upload("nakladnoy.png")
	must("qöşiş", resp, scan, 201, "")
	resp, m = doJSON(t, http.MethodPost, api+"documents/Receipt/"+doc+"/post", map[string]any{})
	must("ötkaziş", resp, m, 200, "")
	resp, m = upload("keyin-kelgan.png")
	must("ötkazilganga qöşiş", resp, m, 201, "")
	resp, m = del(scan["id"].(string))
	must("ötkazilgandan öçiriş", resp, m, 409, "already_posted")

	lock("2026-08-31")
	resp, m = upload("yopiq.png")
	must("yopilgan davrga qöşiş", resp, m, 409, "period_locked")
	lock("")
	resp, m = doJSON(t, http.MethodPost, api+"documents/Receipt/"+doc+"/unpost", map[string]any{})
	must("bekor qiliş", resp, m, 204, "")
	lock("2026-08-31")
	resp, m = del(scan["id"].(string))
	must("yopilgan davrdagi qoralamadan öçiriş", resp, m, 409, "period_locked")
	lock("")
	resp, m = del(scan["id"].(string))
	must("bekor qilingandan keyin öçiriş", resp, m, 204, "")

	_, list := doJSONArray(t, http.MethodGet, files, nil)
	if len(list) != 1 || list[0]["file_name"] != "keyin-kelgan.png" {
		t.Errorf("qolgan fayllar: %v", list)
	}
	var got []string
	_, events := doJSONArray(t, http.MethodGet, api+"history/document/Receipt/"+doc, nil)
	for _, e := range events {
		if a := fmt.Sprint(e["action"]); strings.HasPrefix(a, "file_") {
			got = append(got, a+" "+strings.SplitN(fmt.Sprint(e["detail"]), " ", 2)[0])
		}
	}
	for _, want := range []string{"file_add nakladnoy.png", "file_add keyin-kelgan.png", "file_delete nakladnoy.png", "file_delete qoralama.png"} {
		if !strings.Contains(strings.Join(got, "|"), want) {
			t.Errorf("tarixda %q yöq: %v", want, got)
		}
	}
	if len(got) != 5 {
		t.Errorf("tarixda 5 ta fayl amali kutilgan (rad etilganlari yozilmaydi): %v", got)
	}
}
