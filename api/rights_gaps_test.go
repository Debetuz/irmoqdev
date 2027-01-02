package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Global tahlil (2027-01-01) topgan huquq teşiklari: X7, X19, X20 (O134).

func rightsGapsReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	reg, err := metadata.LoadFS(fstest.MapFS{
		"items.yaml": f("kind: catalog\nname: Items\nhistory: true\nattributes:\n  - {name: title, type: string, length: 50}\n" +
			"  - {name: purchasePrice, type: int64, optional: true}\n  - {name: cost, type: int64, optional: true}\n"),
		"secrets.yaml": f("kind: catalog\nname: Secrets\nattributes:\n  - {name: codeword, type: string, length: 50}\n"),
		"note.yaml": f("kind: document\nname: Note\nheader:\n  - {name: text, type: string, length: 50}\n  - {name: innerMemo, type: string, length: 50, optional: true}\n" +
			"  - {name: branch, type: string, length: 20, optional: true}\n"),
		"clerk.yaml": f("kind: role\nname: Clerk\npermissions:\n  catalogs: {Items: [read, write]}\n  documents: {Note: [read, write]}\n" +
			"hidden_fields:\n  catalogs: {Items: [purchasePrice, cost]}\n  documents: {Note: [innerMemo]}\n" +
			"row_access:\n  documents:\n    Note:\n      - {field: branch, user_attr: branch}\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_RightsGaps(t *testing.T) {
	runRightsGaps(t, testServerSQLiteReg(t, rightsGapsReg(t), nil, withAuthFile(t)))
}

func TestIntegration_RightsGaps(t *testing.T) {
	runRightsGaps(t, testServerPostgresReg(t, rightsGapsReg(t), nil, withAuthFile(t)))
}

func runRightsGaps(t *testing.T, ts *httptest.Server) {
	api := ts.URL + "/api/v1/"
	tok := gapUsers(t, ts, map[string][]string{"clerk": {"Clerk"}, "guest": {}}, map[string]string{"branch": "north"})
	raw := func(user, method, path string, body any, want int) string {
		t.Helper()
		var rd *strings.Reader
		if body == nil {
			rd = strings.NewReader("")
		} else {
			b, _ := json.Marshal(body)
			rd = strings.NewReader(string(b))
		}
		req, _ := http.NewRequest(method, api+path, rd)
		req.Header.Set("Authorization", "Bearer "+tok[user])
		req.Header.Set(clientHdr, "tab-"+user)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var v any
		_ = json.NewDecoder(resp.Body).Decode(&v)
		b, _ := json.Marshal(v)
		if resp.StatusCode != want {
			t.Fatalf("%s %s %s: %d %s, kutilgan %d", user, method, path, resp.StatusCode, b, want)
		}
		return string(b)
	}
	id := func(s string) string {
		var m map[string]any
		_ = json.Unmarshal([]byte(s), &m)
		return fmt.Sprint(m["id"])
	}

	t.Run("katta harfli yaşirin maydon", func(t *testing.T) {
		item := id(raw("boss", "POST", "catalogs/Items", map[string]any{"title": "a", "purchasePrice": 777001, "cost": 777002}, 201))
		note := id(raw("boss", "POST", "documents/Note", map[string]any{"header": map[string]any{"text": "t", "innerMemo": "777003", "branch": "north"}}, 201))
		for _, path := range []string{"catalogs/Items", "catalogs/Items/" + item, "history/catalog/Items/" + item + "/versions", "documents/Note", "documents/Note/" + note} {
			if s := raw("clerk", "GET", path, nil, 200); strings.Contains(s, "77700") {
				t.Errorf("%s: yaşirin qiymat körindi: %s", path, s)
			}
			if s := raw("boss", "GET", path, nil, 200); !strings.Contains(s, "77700") {
				t.Errorf("%s: administratorga körinmadi: %s", path, s)
			}
		}
	})

	t.Run("API tavsifi", func(t *testing.T) {
		for _, path := range []string{"openapi.json", "schema"} {
			if s := raw("guest", "GET", path, nil, 200); strings.Contains(s, "Items") || strings.Contains(s, "Note") || strings.Contains(s, "codeword") || strings.Contains(s, "Secrets") {
				t.Errorf("%s: rolsiz foydalanuvçi obyekt nomini kördi: %s", path, s)
			}
			s := raw("clerk", "GET", path, nil, 200)
			if !strings.Contains(s, "Items") || !strings.Contains(s, "Note") || strings.Contains(s, "Secrets") || strings.Contains(s, "purchasePrice") || strings.Contains(s, "innerMemo") {
				t.Errorf("%s: %s", path, s)
			}
			if s := raw("boss", "GET", path, nil, 200); !strings.Contains(s, "Secrets") {
				t.Errorf("%s: administratorga hammasi körinadi: %s", path, s)
			}
		}
		if s := raw("clerk", "GET", "openapi.json", nil, 200); strings.Contains(s, "/documents/Note/{id}/post") || !strings.Contains(s, `"put"`) {
			t.Errorf("ötkaziş huquqi yöq, yoziş bor: %s", s)
		}
		if s := raw("boss", "GET", "openapi.json", nil, 200); !strings.Contains(s, "purchasePrice") || !strings.Contains(s, "/documents/Note/{id}/post") {
			t.Errorf("administrator: %s", s)
		}
	})

	t.Run("katta harfli id", func(t *testing.T) {
		south := id(raw("boss", "POST", "documents/Note", map[string]any{"header": map[string]any{"text": "begona", "branch": "south"}}, 201))
		north := id(raw("boss", "POST", "documents/Note", map[string]any{"header": map[string]any{"text": "öziniki", "branch": "north"}}, 201))
		for _, doc := range []string{south, north} {
			raw("boss", "POST", "documents/Note/"+doc+"/editing", map[string]any{"state": "edit"}, 200)
		}
		for _, doc := range []string{south, strings.ToUpper(south)} {
			raw("clerk", "POST", "documents/Note/"+doc+"/editing", map[string]any{"state": "open"}, 404)
			raw("clerk", "GET", "documents/Note/"+doc, nil, 404)
		}
		for _, doc := range []string{north, strings.ToUpper(north)} {
			if s := raw("clerk", "POST", "documents/Note/"+doc+"/editing", map[string]any{"state": "open"}, 200); !strings.Contains(s, "boss") {
				t.Errorf("öz hujjatida kim tahrirlayotgani körinadi: %s", s)
			}
			raw("clerk", "GET", "documents/Note/"+doc, nil, 200)
		}
	})
}
