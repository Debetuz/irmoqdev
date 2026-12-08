package api

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/internal/llm"
	"github.com/Debetuz/irmoqdev/metadata"
)

// cannedAI - soxta SI: har so'rovga navbatdagi tayyor javob, so'rovni eslab qoladi.
type cannedAI struct {
	answers []string
	reqs    []llm.Request
}

func (c *cannedAI) Run(_ context.Context, req llm.Request) (*llm.Result, error) {
	c.reqs = append(c.reqs, req)
	a := ""
	if len(c.answers) > 0 {
		a, c.answers = c.answers[0], c.answers[1:]
	}
	return &llm.Result{Text: a}, nil
}

var aiScriptFS = fstest.MapFS{
	"processors/classify.yaml": &fstest.MapFile{Data: []byte(`kind: processor
name: Classify
params:
  - {name: t, type: string, length: 200}
script_inline: |
  log(ai.ask("Turkumla", {text: params.t, choices: ["payment", "support"]}))
`)},
	"processors/prices.yaml": &fstest.MapFile{Data: []byte(`kind: processor
name: Prices
params:
  - {name: file, type: file}
script_inline: |
  rows := ai.extract(params.file, {many: true, instruction: "Server narxlari", fields: {name: "string", cores: "int", price: "decimal", since: "date"}})
  for r in rows {
    log(r.name + " " + string(r.cores) + " " + string(r.price + decimal("0.01")) + " " + (is_undefined(r.since) ? "-" : r.since))
  }
`)},
}

func TestSQLite_AIScript(t *testing.T) {
	reg, err := metadata.LoadFS(aiScriptFS, ".")
	if err != nil {
		t.Fatal(err)
	}
	fake := &cannedAI{}
	ts := testServerSQLiteReg(t, reg, func() time.Time { return time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC) }, func(s *Server) {
		s.AIClient = func(llm.Config) (llm.Client, error) { return fake, nil }
	})
	base := ts.URL + "/api/v1"
	run := func(name string, params map[string]any) (int, map[string]any) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, base+"/processors/"+name+"/run", map[string]any{"params": params})
		return resp.StatusCode, b
	}
	// SI o'chiq - aniq xato.
	if code, b := run("Classify", map[string]any{"t": "pul o'tkazdim"}); code == http.StatusOK || !strings.Contains(b["error"].(string), "sozlanmagan") {
		t.Fatalf("o'chiq: %d %v", code, b)
	}
	if resp, b := doJSON(t, http.MethodPut, base+"/ai/settings", map[string]any{"enabled": true, "protocol": "gemini", "model": "gemini-x", "api_key": "k"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("settings: %v", b)
	}
	fake.answers = []string{" Payment "}
	if code, b := run("Classify", map[string]any{"t": "pul o'tkazdim"}); code != http.StatusOK || b["log"].([]any)[0] != "payment" {
		t.Fatalf("ask: %d %v", code, b)
	}
	if sys := fake.reqs[0].System; !strings.Contains(sys, "payment | support") || len(fake.reqs[0].Tools) != 0 {
		t.Fatalf("ask so'rovi: %+v", fake.reqs[0])
	}
	if !strings.Contains(fake.reqs[0].Messages[0].Text, "<input>\npul o'tkazdim\n</input>") {
		t.Fatalf("ask matni: %q", fake.reqs[0].Messages[0].Text)
	}
	fake.answers = []string{"bilmayman"}
	if code, b := run("Classify", map[string]any{"t": "x"}); code == http.StatusOK || !strings.Contains(b["error"].(string), "variantlardan emas") {
		t.Fatalf("variantdan tashqari: %d %v", code, b)
	}
	// extract: fayl ilova bo'lib ketadi, javob schema bo'yicha (ortiqcha kalit tashlanadi, decimal aniq).
	fake.answers = []string{"Mana:\n```json\n[{\"name\":\"P1\",\"cores\":\"8\",\"price\":\"4 500 000,50\",\"since\":\"2026-12-01\",\"extra\":1},{\"name\":\"P2\",\"cores\":16,\"price\":7000000.10,\"since\":null}]\n```"}
	file := map[string]any{"name": "narxlar.pdf", "data": base64.StdEncoding.EncodeToString([]byte("%PDF-1.4 test"))}
	code, b := run("Prices", map[string]any{"file": file})
	if code != http.StatusOK {
		t.Fatalf("extract: %d %v", code, b)
	}
	log := b["log"].([]any)
	if len(log) != 2 || log[0] != "P1 8 4500000.51 2026-12-01" || log[1] != "P2 16 7000000.11 -" {
		t.Fatalf("extract log: %v", log)
	}
	last := fake.reqs[len(fake.reqs)-1]
	if at := last.Messages[0].Attachments; len(at) != 1 || at[0].MIME != "application/pdf" || at[0].Name != "narxlar.pdf" {
		t.Fatalf("ilova: %+v", at)
	}
	// Noto'g'ri javob - bir marta qayta so'raladi, keyin xato.
	fake.answers = []string{"yo'q", "hali ham yo'q"}
	if code, b := run("Prices", map[string]any{"file": file}); code == http.StatusOK || !strings.Contains(b["error"].(string), "shaklda emas") {
		t.Fatalf("noto'g'ri javob: %d %v", code, b)
	}
}

func TestParseAIExtract(t *testing.T) {
	f := map[string]string{"a": "decimal", "n": "int", "ok": "bool", "t": "timestamp"}
	rows, err := parseAIExtract(`{"a": 0.1, "n": 2, "ok": true, "t": "2026-12-08T10:00:00+05:00"}`, f, false)
	if err != nil || len(rows) != 1 || rows[0]["n"] != int64(2) || rows[0]["t"] != "2026-12-08T05:00:00Z" {
		t.Fatalf("%v %v", rows, err)
	}
	if d := rows[0]["a"]; d == nil || d.(interface{ String() string }).String() != "0.1" {
		t.Fatalf("decimal: %v", d)
	}
	for _, bad := range []string{`{"n": 1.5}`, `{"ok": "ha"}`, `{"a": "x"}`, `salom`} {
		if _, err := parseAIExtract(bad, f, false); err == nil {
			t.Errorf("qabul qilindi: %s", bad)
		}
	}
}
