package api

import (
	"net/http"
	"testing"
)

// deadline_warn (2026-12-17): /metadata maydon tavsifida daqiqalar soni (demo: FollowUp.due - 1d).
func TestMetadata_DeadlineWarn(t *testing.T) {
	ts := testServerSQLiteDemo(t, fixedNow)
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	for _, tk := range meta["tasks"].([]any) {
		task := tk.(map[string]any)
		if task["name"] != "FollowUp" {
			continue
		}
		for _, f := range task["fields"].([]any) {
			fm := f.(map[string]any)
			if fm["name"] == "due" {
				if fm["deadline_warn"] != float64(1440) {
					t.Fatalf("due.deadline_warn: %v", fm["deadline_warn"])
				}
				return
			}
		}
	}
	t.Fatal("FollowUp.due topilmadi")
}
