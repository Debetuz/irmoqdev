package api

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Menyu, "А" va "Б" variantlari (2026-12-06): /metadata subsystems[].important, documents[].can_write
// ("Создать" bloki) va nav_problems (bir bo'limda bir xil nomli elementlar - faqat administratorga).
func TestSQLite_MetadataNavigation(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"documents/sub.yaml":  &fstest.MapFile{Data: []byte("kind: document\nname: Sub\nsynonyms: {ru: \"Оформление подписки\"}\nheader:\n  - {name: title, type: string, length: 50}\n")},
		"documents/memo.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Memo\nheader:\n  - {name: title, type: string, length: 50}\n")},
		"information_registers/subs.yaml": &fstest.MapFile{Data: []byte("kind: information_register\nname: Subs\nsynonyms: {ru: \"Оформление подписки\"}\n" +
			"dimensions:\n  - {name: code, type: string, length: 10}\nperiodic: false\nfields:\n  - {name: note, type: string, length: 50}\n")},
		"subsystems/ops.yaml": &fstest.MapFile{Data: []byte("kind: subsystem\nname: Ops\nimportant: [InformationRegister.Subs]\ngroups:\n" +
			"  - name: g\n    items: [Document.Sub, Document.Memo, InformationRegister.Subs]\n")},
		"roles/reader.yaml": &fstest.MapFile{Data: []byte("kind: role\nname: Reader\npermissions:\n  documents: {Sub: [read], Memo: [read, write]}\n  info_registers: {\"*\": [read]}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteReg(t, reg, nil, func(s *Server) { s.AuthPath = authPath })
	base := ts.URL
	const pw = "correct-horse-1"
	if code, b := rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw}); code != http.StatusCreated {
		t.Fatalf("admin: %d %v", code, b)
	}
	admin := rbacLogin(t, base, "boss", pw)
	if code, b := rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": "ann", "password": pw, "roles": []string{"Reader"}}); code != http.StatusCreated {
		t.Fatalf("user: %d %v", code, b)
	}
	reader := rbacLogin(t, base, "ann", pw)

	_, meta := rbacCall(t, "GET", base+"/api/v1/metadata", admin, nil)
	subs, _ := meta["subsystems"].([]any)
	if len(subs) != 1 {
		t.Fatalf("subsystems: %v", meta["subsystems"])
	}
	imp, _ := subs[0].(map[string]any)["important"].([]any)
	if len(imp) != 1 || imp[0].(map[string]any)["kind"] != "info" || imp[0].(map[string]any)["name"] != "Subs" {
		t.Fatalf("important: %v", subs[0])
	}
	probs, _ := meta["nav_problems"].([]any)
	if len(probs) != 1 || !strings.Contains(probs[0].(string), "Document.Sub va InformationRegister.Subs") {
		t.Fatalf("nav_problems (admin): %v", meta["nav_problems"])
	}

	_, meta = rbacCall(t, "GET", base+"/api/v1/metadata", reader, nil)
	if p, _ := meta["nav_problems"].([]any); len(p) != 0 {
		t.Fatalf("nav_problems oddiy foydalanuvchiga ko'rinmasligi kerak: %v", p)
	}
	write := map[string]any{}
	for _, d := range meta["documents"].([]any) {
		m := d.(map[string]any)
		write[m["name"].(string)] = m["can_write"]
	}
	if write["Sub"] != false || write["Memo"] != true {
		t.Fatalf("can_write: %v", write)
	}
}
