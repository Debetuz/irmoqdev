package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Taşqi tizim natijasi hujjat maydoniga yoziladi; maydon foydalanuvçidan yaşirin bölsa (hidden_fields) u /external
// holatida, /finish javobida va amallar tarixida ham körinmaydi (2026-12-28).
func TestExternalResult_HiddenField(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		fp := newFakeProvider(t)
		reg, err := metadata.LoadFS(fstest.MapFS{
			"documents/receipt.yaml":  &fstest.MapFile{Data: []byte(fmt.Sprintf(externalDocTpl, "Receipt", "server", fp.srv.URL))},
			"documents/receiptc.yaml": &fstest.MapFile{Data: []byte(fmt.Sprintf(externalDocTpl, "ReceiptC", "client", fp.srv.URL))},
			"roles/till.yaml": &fstest.MapFile{Data: []byte("kind: role\nname: Till\npermissions:\n  documents:\n    Receipt: [read, write, post]\n    ReceiptC: [read, write, post]\n" +
				"hidden_fields:\n  documents:\n    Receipt: [fiscal_sign]\n    ReceiptC: [fiscal_sign]\n")},
			"roles/chief.yaml": &fstest.MapFile{Data: []byte("kind: role\nname: Chief\npermissions:\n  documents:\n    Receipt: [read, write, post]\n    ReceiptC: [read, write, post]\n")},
		}, ".")
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(testutil.TempDir(t), "auth.json")
		set := func(s *Server) { s.AuthPath = path }
		base := ""
		if pg {
			base = testServerPostgresReg(t, reg, nil, set).URL
		} else {
			base = testServerSQLiteReg(t, reg, nil, set).URL
		}
		call := func(method, p, token string, body any, want int) map[string]any {
			t.Helper()
			code, m := rbacCall(t, method, base+"/api/v1/"+p, token, body)
			if code != want {
				t.Fatalf("%s %s: %d %v, kutilgan %d", method, p, code, m, want)
			}
			return m
		}
		const pw = "correct-horse-1"
		call("POST", "users", "", map[string]any{"name": "ehboss", "password": pw}, http.StatusCreated)
		admin := rbacLogin(t, base, "ehboss", pw)
		user := func(name, role string) string {
			call("POST", "users", admin, map[string]any{"name": name, "password": pw, "roles": []string{role}}, http.StatusCreated)
			return rbacLogin(t, base, name, pw)
		}
		till, chief := user("ehtill", "Till"), user("ehchief", "Chief")

		for _, name := range []string{"Receipt", "ReceiptC"} {
			doc := "documents/" + name + "/" + call("POST", "documents/"+name, admin, map[string]any{"header": map[string]any{"title": "a", "amount": "10"}}, http.StatusCreated)["id"].(string)
			var finish map[string]any
			if name == "Receipt" {
				call("POST", doc+"/post", till, map[string]any{}, http.StatusOK)
			} else {
				call("POST", doc+"/external/prepare", till, nil, http.StatusOK)
				finish = call("POST", doc+"/external/finish", till, map[string]any{"status": 200, "body": `{"error": false, "message": {"fiscalSign": "FS77", "qrCodeURL": "https://qr"}}`}, http.StatusOK)
			}
			for _, u := range []struct {
				who, token string
				sees       bool
			}{{"yaşirin maydonli", till, false}, {"töliq", chief, true}, {"administrator", admin, true}} {
				state, _ := json.Marshal(call("GET", doc+"/external", u.token, nil, http.StatusOK))
				_, events := rbacCallList(t, base+"/api/v1/history/document/"+strings.TrimPrefix(doc, "documents/"), u.token)
				hist, _ := json.Marshal(events)
				for what, raw := range map[string]string{"holat": string(state), "tarix": string(hist)} {
					if strings.Contains(raw, "fiscal_sign") != u.sees {
						t.Errorf("%s, %s, %s: %s", name, u.who, what, raw)
					}
				}
				if !strings.Contains(string(hist), `"external"`) || !strings.Contains(string(state), "https://") {
					t.Errorf("%s, %s: oçiq qism yöqolgan: %s %s", name, u.who, state, hist)
				}
			}
			if raw, _ := json.Marshal(finish); strings.Contains(string(raw), "fiscal_sign") {
				t.Errorf("%s, finish javobi: %s", name, raw)
			}
		}
	})
}
