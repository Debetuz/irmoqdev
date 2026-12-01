package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// B67: `before_write` (tekshiruv + set) va `post_question` (ask) - ikkala backend.

func hookSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/parties.yaml": &fstest.MapFile{Data: []byte(`kind: catalog
name: Parties
attributes:
  - {name: title, type: string, length: 50}
  - {name: code, type: string, length: 20, optional: true}
  - {name: credit, type: decimal, precision: 18, scale: 2}
before_write: |
  if object.title == "x" { reject("nom x bo'lmasin") }
  if object.credit < decimal("0") { reject("kredit manfiy") }
  if object.code == "" { set({code: "P-" + object.title}) }
  if !is_new && object.title == "blok" { reject("tahrirda blok: " + id) }
`)},
		"registers/turn.yaml": &fstest.MapFile{Data: []byte(`kind: register
name: Turn
type: turnover
dimensions:
  - {name: party, type: ref, ref: Catalog.Parties}
resources:
  - {name: amount, type: decimal, precision: 18, scale: 2}
`)},
		"documents/order.yaml": &fstest.MapFile{Data: []byte(`kind: document
name: Order
header:
  - {name: party, type: ref, ref: Catalog.Parties}
  - {name: note, type: string, length: 50, optional: true}
tabular_sections:
  rows:
    - {name: amount, type: decimal, precision: 18, scale: 2}
post_registers: [Turn]
before_write: |
  total := decimal("0")
  for r in rows { total = total + r.amount }
  if total.is_zero() { reject("qatorlar summasi nol") }
  if object.note == "" { set({note: "jami " + string(total)}) }
post_question: |
  total := decimal("0")
  for r in rows { total = total + r.amount }
  if total > decimal("1000") { ask("Summa katta: " + string(total) + ". O'tkazilsinmi?") }
script_inline: |
  for r in rows { movements.Turn.add({party: header.party, amount: decimal(r.amount), movement_kind: "receipt"}) }
`)},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_BeforeWriteAndPostQuestion(t *testing.T) {
	runHooks(t, testServerSQLiteReg(t, hookSchema(t), nil, nil))
}

func TestIntegration_BeforeWriteAndPostQuestion(t *testing.T) {
	runHooks(t, testServerPostgresReg(t, hookSchema(t), nil, nil))
}

func runHooks(t *testing.T, ts *httptest.Server) {
	cat := ts.URL + "/api/v1/catalogs/Parties"
	// reject - 422, skript matni o'zgarishsiz.
	for body, want := range map[string]string{`{"title":"x","credit":"1.00"}`: "nom x bo'lmasin", `{"title":"y","credit":"-1.00"}`: "kredit manfiy"} {
		resp, b := doJSONRaw(t, http.MethodPost, cat, body)
		if resp.StatusCode != http.StatusUnprocessableEntity || b["code"] != "rejected" || b["error"] != want {
			t.Fatalf("%s: %d %v", body, resp.StatusCode, b)
		}
	}
	// set() - yoziladigan qiymatni to'ldiradi.
	resp, b := doJSON(t, http.MethodPost, cat, map[string]any{"title": "Acme", "credit": "5.00"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("yaratish: %d %v", resp.StatusCode, b)
	}
	party := b["id"].(string)
	if _, got := doJSON(t, http.MethodGet, cat+"/"+party, nil); got["code"] != "P-Acme" {
		t.Fatalf("set(): %v", got)
	}
	// Tahrir: object = bazadagi + yangi (credit berilmagan, lekin skript uni ko'radi), id va is_new.
	resp, b = doJSON(t, http.MethodPut, cat+"/"+party, map[string]any{"title": "blok", "version": 1})
	if resp.StatusCode != http.StatusUnprocessableEntity || b["error"] != "tahrirda blok: "+party {
		t.Fatalf("tahrir reject: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPut, cat+"/"+party, map[string]any{"title": "Acme2", "version": 1}); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("tahrir: %d %v", resp.StatusCode, b)
	}
	// Import ham tekshiriladi: xato qator raqami bilan, hech narsa yozilmaydi.
	resp, b = doJSON(t, http.MethodPost, cat+"/import", map[string]any{"rows": []map[string]string{{"title": "Ok", "credit": "1"}, {"title": "x", "credit": "1"}}})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(jsonText(b), "nom x bo'lmasin") {
		t.Fatalf("import: %d %v", resp.StatusCode, b)
	}

	// Hujjat: tabel qismi skriptda, set() sarlavhaga.
	docs := ts.URL + "/api/v1/documents/Order"
	resp, b = doJSON(t, http.MethodPost, docs, map[string]any{"header": map[string]any{"party": party}, "sections": map[string]any{"rows": []map[string]any{{"amount": "0.00"}}}})
	if resp.StatusCode != http.StatusUnprocessableEntity || b["error"] != "qatorlar summasi nol" {
		t.Fatalf("hujjat reject: %d %v", resp.StatusCode, b)
	}
	resp, b = doJSON(t, http.MethodPost, docs, map[string]any{"header": map[string]any{"party": party}, "sections": map[string]any{"rows": []map[string]any{{"amount": "700.00"}, {"amount": "800.50"}}}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("hujjat: %d %v", resp.StatusCode, b)
	}
	id := b["id"].(string)
	if _, got := doJSON(t, http.MethodGet, docs+"/"+id, nil); got["header"].(map[string]any)["note"] != "jami 1500.5" {
		t.Fatalf("hujjat set(): %v", got["header"])
	}
	// Tahrirda tabel qismi berilmasa bazadagisi ko'rinadi (summa nol emas - o'tadi).
	if resp, b := doJSON(t, http.MethodPut, docs+"/"+id, map[string]any{"header": map[string]any{"note": "yangi"}}); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("hujjat tahriri: %d %v", resp.StatusCode, b)
	}

	// post_question: interfeys (interactive) - savol; REST - savolsiz.
	post := docs + "/" + id + "/post"
	resp, b = doJSON(t, http.MethodPost, post, map[string]any{"period": "2026-12-01T10:00:00Z", "interactive": true})
	if resp.StatusCode != http.StatusConflict || b["code"] != "confirm_required" || !strings.Contains(b["question"].(string), "1500.5") || b["incident"] != nil {
		t.Fatalf("savol: %d %v", resp.StatusCode, b)
	}
	if _, d := doJSON(t, http.MethodGet, docs+"/"+id, nil); d["header"].(map[string]any)["posted"] != false {
		t.Fatal("savoldan keyin hujjat o'tkazilmagan bo'lishi kerak")
	}
	if resp, b := doJSON(t, http.MethodPost, post, map[string]any{"period": "2026-12-01T10:00:00Z", "interactive": true, "confirmed": true}); resp.StatusCode != http.StatusOK {
		t.Fatalf("tasdiq bilan: %d %v", resp.StatusCode, b)
	}
	// REST (interactive yo'q) - savolsiz.
	resp, b = doJSON(t, http.MethodPost, docs, map[string]any{"header": map[string]any{"party": party}, "sections": map[string]any{"rows": []map[string]any{{"amount": "5000.00"}}}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("%d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, docs+"/"+b["id"].(string)+"/post", map[string]any{"period": "2026-12-01T10:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("REST o'tkazish: %d %v", resp.StatusCode, b)
	}
}

func doJSONRaw(t *testing.T, method, url, body string) (*http.Response, map[string]any) {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatal(err)
	}
	return doJSON(t, method, url, m)
}
