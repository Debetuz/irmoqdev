package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Ichki topshiriq (Task, 2026-10-02): CRUD, bajarilgan holati, o'chirish belgisi — demo FollowUp.

func TestSQLite_Tasks(t *testing.T) { runTasks(t, testServerSQLiteDemo(t, nil)) }

func TestIntegration_Tasks(t *testing.T) { runTasks(t, testServerPostgresDemo(t, nil)) }

func runTasks(t *testing.T, ts *httptest.Server) {
	cp := demoCounterparty(t, ts, "Mijoz")
	base := ts.URL + "/api/v1/tasks/FollowUp"
	body := map[string]any{"title": "Qo'ng'iroq", "customer": cp, "priority": "high", "due": "2026-10-10T09:00:00Z"}

	resp, created := doJSON(t, http.MethodPost, base, body)
	if resp.StatusCode != http.StatusCreated || created["completed"] != false {
		t.Fatalf("create: %d %v", resp.StatusCode, created)
	}
	id := created["id"].(string)
	if resp, b := doJSON(t, http.MethodPost, base, map[string]any{"title": "x"}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("to'liq bo'lmagan tana: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, base, map[string]any{"title": "x", "customer": cp, "priority": "urgent", "due": "2026-10-10T09:00:00Z"}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri enum: %d %v", resp.StatusCode, b)
	}

	// Bitta vazifa.
	if resp, got := doJSON(t, http.MethodGet, base+"/"+id, nil); resp.StatusCode != http.StatusOK || got["id"] != id || got["title"] != "Qo'ng'iroq" {
		t.Errorf("get: %d %v", resp.StatusCode, got)
	}
	if resp, _ := doJSON(t, http.MethodGet, base+"/00000000-0000-0000-0000-000000000000", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("yöq vazifa: %d", resp.StatusCode)
	}

	// Yangilash (optimistic concurrency).
	if resp, b := doJSON(t, http.MethodPut, base+"/"+id, map[string]any{"version": created["version"], "title": "Yangi"}); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("update: %d %v", resp.StatusCode, b)
	}
	if resp, _ := doJSON(t, http.MethodPut, base+"/"+id, map[string]any{"version": created["version"], "title": "Eski version"}); resp.StatusCode != http.StatusConflict {
		t.Errorf("eskirgan version: %d", resp.StatusCode)
	}

	// Bajarilgan holati va filtr.
	resp, done := doJSON(t, http.MethodPost, base+"/"+id+"/complete", nil)
	if resp.StatusCode != http.StatusOK || done["completed"] != true || done["title"] != "Yangi" {
		t.Fatalf("complete: %d %v", resp.StatusCode, done)
	}
	if _, again := doJSON(t, http.MethodPost, base+"/"+id+"/complete", nil); again["version"] != done["version"] {
		t.Errorf("takroriy complete versionni o'zgartirmasligi kerak")
	}
	_, rows := doJSONArray(t, http.MethodGet, base+"?completed=false", nil)
	if len(rows) != 0 {
		t.Errorf("bajarilmaganlar: %d", len(rows))
	}
	_, rows = doJSONArray(t, http.MethodGet, base+"?completed=true", nil)
	if len(rows) != 1 {
		t.Errorf("bajarilganlar: %d", len(rows))
	}
	if _, reopened := doJSON(t, http.MethodPost, base+"/"+id+"/complete", map[string]any{"completed": false}); reopened["completed"] != false {
		t.Errorf("qayta ochish: %v", reopened)
	}

	// O'chirish belgisi.
	if resp, b := doJSON(t, http.MethodPost, base+"/"+id+"/deletion-mark", map[string]any{"deleted": true}); resp.StatusCode != http.StatusOK || b["deleted"] != true {
		t.Fatalf("deletion-mark: %d %v", resp.StatusCode, b)
	}
	if _, rows = doJSONArray(t, http.MethodGet, base, nil); len(rows) != 0 {
		t.Errorf("belgilangan ro'yxatda ko'rinmasligi kerak: %d", len(rows))
	}
	if _, rows = doJSONArray(t, http.MethodGet, base+"?include_deleted=true", nil); len(rows) != 1 {
		t.Errorf("include_deleted: %d", len(rows))
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/tasks/Yoq", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("noma'lum task: %d", resp.StatusCode)
	}
}
