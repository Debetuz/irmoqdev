package api

import (
	"net/http"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Forma taymeri (form_commands: every): brauzer jadvalni /metadata dan oladi, töxtaşni skript javobidan. Taymerning
// öz sörovi sessiyani uzaytirmaydi: oçiq qoldirilgan forma egasini çeksiz kirgan holda uşlab turmasin.
func TestSQLite_FormTimer(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{"documents/watch.yaml": &fstest.MapFile{Data: []byte(`kind: document
name: Watch
header:
  - {name: note, type: string, length: 50, optional: true}
form_commands:
  - {name: tick, every: 10s, button: false, script: 'set_header({note: "t"})'}
  - {name: last, every: 1m, script: 'stop_timer()'}
  - {name: plain, script: 'stop_timer()'}
`)}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteReg(t, reg, fixedNow, func(s *Server) { s.AuthPath = authPath })
	const pw = "correct-horse-1"
	rbacCall(t, "POST", ts.URL+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	token := rbacLogin(t, ts.URL, "boss", pw)

	_, meta := rbacCall(t, "GET", ts.URL+"/api/v1/metadata", token, nil)
	cmds := map[string]map[string]any{}
	for _, d := range meta["documents"].([]any) {
		if dm := d.(map[string]any); dm["name"] == "Watch" {
			for _, c := range dm["form_commands"].([]any) {
				cm := c.(map[string]any)
				cmds[cm["name"].(string)] = cm
			}
		}
	}
	if c := cmds["tick"]; c["every"] != 10000.0 || c["button"] != false {
		t.Errorf("tick: %v", c)
	}
	if c := cmds["last"]; c["every"] != 60000.0 || c["button"] != nil {
		t.Errorf("last: %v", c)
	}
	if c := cmds["plain"]; c == nil || c["every"] != nil || c["button"] != nil {
		t.Errorf("plain: %v", c)
	}

	run := func(query, name string) (int, map[string]any) {
		t.Helper()
		return rbacCall(t, "POST", ts.URL+"/api/v1/documents/Watch/command"+query, token, map[string]any{"command": name, "header": map[string]any{}})
	}
	if code, b := run("", "last"); code != http.StatusOK || b["stop_timer"] != true {
		t.Errorf("last: %d %v", code, b)
	}
	if code, b := run("", "plain"); code == http.StatusOK {
		t.Errorf("taymersiz buyruqda stop_timer rad etilişi kerak: %v", b)
	}

	before, _ := sessionManager.Peek(token)
	if code, b := run("?timer=1", "tick"); code != http.StatusOK || b["stop_timer"] != nil || b["header"].(map[string]any)["note"] != "t" {
		t.Errorf("tick: %d %v", code, b)
	}
	if s, ok := sessionManager.Peek(token); !ok || !s.ExpiresAt.Equal(before.ExpiresAt) {
		t.Errorf("taymer sessiya muddatini uzaytirdi: %v -> %v", before.ExpiresAt, s.ExpiresAt)
	}
	run("", "tick") // tugma - foydalanuvçi özi
	if s, _ := sessionManager.Peek(token); !s.ExpiresAt.After(before.ExpiresAt) {
		t.Error("tugma sörovi sessiyani uzaytirişi kerak")
	}
	if code, _ := rbacCall(t, "POST", ts.URL+"/api/v1/documents/Watch/command?timer=1", "yolgon", map[string]any{"command": "tick"}); code != http.StatusUnauthorized {
		t.Errorf("notögri token taymer sörovida ham rad etiladi: %d", code)
	}
}
