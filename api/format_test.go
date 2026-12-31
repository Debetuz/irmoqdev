package api

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/businesslogic"
)

// O90: tekislaş endpointi va namunalar langref'da; har namunaning hamma tilda nomi bor.
func TestFormatAndSnippets(t *testing.T) {
	onDebugServers(t, func(e debugEnv, _, _ string) {
		b, _ := e.ok("tekislaş", http.MethodPost, "configurator/format", map[string]any{"text": "if true {\nx := 1\n}\n"})
		if b["text"] != "if true {\n  x := 1\n}\n" {
			t.Errorf("tekislandi: %q", b["text"])
		}
		status, bad := doJSON(t, http.MethodPost, e.ts.URL+"/api/v1/configurator/format", map[string]any{"text": "if {"})
		if status.StatusCode != http.StatusBadRequest || !strings.Contains(fmt.Sprint(bad["error"]), "tahlil") {
			t.Errorf("buzuq skript: %d %v", status.StatusCode, bad)
		}
		ref, _ := e.ok("langref", http.MethodGet, "configurator/langref", nil)
		var ids []string
		for _, s := range ref["snippets"].([]any) {
			ids = append(ids, fmt.Sprint(s.(map[string]any)["id"]))
		}
		en := loadCore(t, "en")
		for _, s := range businesslogic.Snippets {
			if !slices.Contains(ids, s.ID) {
				t.Errorf("langref'da yöq: %s", s.ID)
			}
			if en["cfg.snip_"+s.ID] == "" {
				t.Errorf("nomi yöq: cfg.snip_%s", s.ID)
			}
		}
	})
}
