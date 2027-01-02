package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Yopilgan davrdagi hujjat öçirişga belgilangan bölsa ham butunlay öçmaydi, fayli qoladi; davr oçilgaç öçadi (O204).
func TestSQLite_TrashClosedPeriod(t *testing.T) {
	runTrashClosedPeriod(t, testServerSQLiteDemo(t, nil))
}
func TestIntegration_TrashClosedPeriod(t *testing.T) {
	runTrashClosedPeriod(t, testServerPostgresDemo(t, nil))
}

func runTrashClosedPeriod(t *testing.T, ts *httptest.Server) {
	api := ts.URL + "/api/v1/"
	do := func(method, path string, body any, want int) map[string]any {
		t.Helper()
		resp, m := doJSON(t, method, api+path, body)
		if resp.StatusCode != want {
			t.Fatalf("%s %s: %d %v", method, path, resp.StatusCode, m)
		}
		return m
	}
	create := func(path string, body map[string]any) string {
		t.Helper()
		return fmt.Sprint(do(http.MethodPost, path, body, http.StatusCreated)["id"])
	}
	partner := create("catalogs/Counterparties", map[string]any{"title": "T", "tin": "100000001"})
	unit := create("catalogs/Units", map[string]any{"title": "dona"})
	item := create("catalogs/Items", map[string]any{"title": "Un", "unit": unit, "price": "100.00"})
	draft := func(date string) string {
		t.Helper()
		id := create("documents/Receipt", map[string]any{"header": map[string]any{"supplier": partner, "date": date},
			"sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": "5", "price": "100.00"}}}})
		if resp, m := uploadFile(t, api+"documents/Receipt/"+id+"/attachments", "skan.png", "image/png", []byte("x")); resp.StatusCode != http.StatusCreated {
			t.Fatalf("fayl: %d %v", resp.StatusCode, m)
		}
		do(http.MethodPost, "documents/Receipt/"+id+"/deletion-mark", map[string]any{"deleted": true}, http.StatusNoContent)
		return id
	}
	closed, open := draft("2026-08-10T09:00:00Z"), draft("2026-09-10T09:00:00Z")
	do(http.MethodPut, "settings/lock-date", map[string]any{"date": "2026-08-31"}, http.StatusOK)
	purge := func() (deleted, blocked []any) {
		t.Helper()
		var items []map[string]any
		for _, id := range []string{closed, open} {
			items = append(items, map[string]any{"kind": "document", "name": "Receipt", "id": id})
		}
		m := do(http.MethodPost, "trash/delete", map[string]any{"items": items}, http.StatusOK)
		deleted, _ = m["deleted"].([]any)
		blocked, _ = m["blocked"].([]any)
		return
	}

	deleted, blocked := purge()
	if len(deleted) != 1 || deleted[0].(map[string]any)["id"] != open {
		t.Errorf("faqat oçiq davrdagisi öçişi kerak: %v", deleted)
	}
	if len(blocked) != 1 || blocked[0].(map[string]any)["id"] != closed || blocked[0].(map[string]any)["code"] != "period_locked" {
		t.Errorf("yopilgan davrdagisi sababi bilan qolişi kerak: %v", blocked)
	}
	do(http.MethodGet, "documents/Receipt/"+closed, nil, http.StatusOK)
	if _, files := doJSONArray(t, http.MethodGet, api+"documents/Receipt/"+closed+"/attachments", nil); len(files) != 1 {
		t.Errorf("fayli qolişi kerak: %v", files)
	}

	do(http.MethodPut, "settings/lock-date", map[string]any{"date": ""}, http.StatusOK)
	if deleted, _ = purge(); len(deleted) != 1 {
		t.Errorf("davr oçilgaç öçişi kerak: %v", deleted)
	}
}
