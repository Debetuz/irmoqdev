package api

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Amallar tarixi ham qator doirasi böyiça (Codex topilmasi, 2026-12-27): yozuv boşqa hududda bölgan paytdagi bosqiçlar,
// ötkaziş sanasi va kim nima qilgani çeklangan foydalanuvçiga körinmaydi. Avval faqat joriy yozuv tekşirilardi. Doirasi
// yozilmagan eski hodisa tafsilotsiz beriladi.
func TestHistory_RowAccess(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
		const fields = "  - {name: region, type: string, length: 5}\n  - {name: note, type: string, length: 20, optional: true}\n"
		const scope = "      - {field: region, user_attr: region}\n"
		reg, err := metadata.LoadFS(fstest.MapFS{
			"catalogs/clients.yaml": f("kind: catalog\nname: Clients\nattributes:\n" + fields),
			"registers/turn.yaml":   f("kind: register\nname: Turn\ntype: turnover\ndimensions:\n  - {name: region, type: string, length: 5}\nresources:\n  - {name: qty, type: decimal, precision: 15, scale: 2}\n"),
			"documents/deal.yaml": f("kind: document\nname: Deal\nstates: [new, secret, open]\nheader:\n" + fields + "post_registers: [Turn]\n" +
				"script_inline: |\n  movements.Turn.add({region: header.region, qty: decimal(\"1\"), movement_kind: \"receipt\"})\n"),
			"roles/north.yaml": f("kind: role\nname: North\npermissions:\n  catalogs: {Clients: [read]}\n  documents: {Deal: [read]}\nrow_access:\n  catalogs:\n    Clients:\n" + scope + "  documents:\n    Deal:\n" + scope),
			"roles/all.yaml":   f("kind: role\nname: All\npermissions:\n  catalogs: {Clients: [read]}\n  documents: {Deal: [read]}\n"),
		}, ".")
		if err != nil {
			t.Fatal(err)
		}
		var srv *Server
		path := filepath.Join(testutil.TempDir(t), "auth.json")
		set := func(s *Server) { srv, s.AuthPath = s, path }
		base := ""
		if pg {
			base = testServerPostgresReg(t, reg, nil, set).URL
		} else {
			base = testServerSQLiteReg(t, reg, nil, set).URL
		}
		const pw = "correct-horse-1"
		call := func(method, p, token string, body any, want int) map[string]any {
			t.Helper()
			code, m := rbacCall(t, method, base+"/api/v1/"+p, token, body)
			if code != want {
				t.Fatalf("%s %s: %d %v, kutilgan %d", method, p, code, m, want)
			}
			return m
		}
		call("POST", "users", "", map[string]any{"name": "hsboss", "password": pw}, http.StatusCreated)
		admin := rbacLogin(t, base, "hsboss", pw)
		user := func(name, role string) string {
			t.Helper()
			call("POST", "users", admin, map[string]any{"name": name, "password": pw, "roles": []string{role}, "attrs": map[string]string{"region": "N"}}, http.StatusCreated)
			return rbacLogin(t, base, name, pw)
		}
		north, all := user("hsnorth", "North"), user("hsall", "All")
		history := func(token, kind, name, id string) string { // eng eskisi birinçi: "create update state:new → open"
			t.Helper()
			code, list := rbacCallList(t, base+"/api/v1/history/"+kind+"/"+name+"/"+id, token)
			if code != http.StatusOK {
				t.Fatalf("tarix: %d", code)
			}
			var out []string
			for i := len(list) - 1; i >= 0; i-- {
				s, _ := list[i]["action"].(string)
				if d, _ := list[i]["detail"].(string); d != "" {
					s += ":" + d
				}
				out = append(out, s)
			}
			if raw, _ := json.Marshal(list); strings.Contains(string(raw), "region") || strings.Contains(string(raw), "scope") {
				t.Errorf("doira qiymati javobda: %s", raw)
			}
			return strings.Join(out, " | ")
		}
		check := func(what, token, kind, name, id, want string) {
			t.Helper()
			if got := history(token, kind, name, id); got != want {
				t.Errorf("%s:\n  keldi    %s\n  kutilgan %s", what, got, want)
			}
		}

		// Hujjat S hududida yaratildi, ötkazildi va bosqiçi özgardi, keyin N ga berildi.
		id, _ := call("POST", "documents/Deal", admin, map[string]any{"header": map[string]any{"region": "S"}, "sections": map[string]any{}}, http.StatusCreated)["id"].(string)
		doc := "documents/Deal/" + id
		call("POST", doc+"/state", admin, map[string]any{"state": "secret"}, http.StatusOK)
		call("POST", doc+"/post", admin, map[string]any{"period": "2026-11-01T10:00:00Z"}, http.StatusOK)
		call("POST", doc+"/unpost", admin, nil, http.StatusNoContent)
		call("PUT", doc, admin, map[string]any{"header": map[string]any{"region": "N"}}, http.StatusNoContent)
		call("POST", doc+"/state", admin, map[string]any{"state": "open"}, http.StatusOK)
		const full = "create | state:new → secret | post:2026-11-01T10:00:00Z | unpost | update | state:secret → open"
		check("administrator", admin, "document", "Deal", id, full)
		check("çeklovsiz rol", all, "document", "Deal", id, full)
		check("çeklangan rol", north, "document", "Deal", id, "update | state:secret → open")

		// Doirasi yozilmagan (0.61 dan oldingi) hodisa: tafsiloti yaşiriladi.
		if err := srv.Store.(storage.EventLog).AppendEvent(context.Background(), storage.ObjectEvent{Kind: "document", Object: "Deal", ObjectID: id, Action: "post", User: "x", Detail: "2026-10-01T00:00:00Z"}); err != nil {
			t.Fatal(err)
		}
		check("administrator, eski hodisa", admin, "document", "Deal", id, full+" | post:2026-10-01T00:00:00Z")
		check("çeklangan rol, eski hodisa", north, "document", "Deal", id, "update | state:secret → open | post")

		// Maʼlumotnoma.
		cl, _ := call("POST", "catalogs/Clients", admin, map[string]any{"region": "S"}, http.StatusCreated)["id"].(string)
		call("PUT", "catalogs/Clients/"+cl, admin, map[string]any{"note": "a", "version": 1}, http.StatusNoContent)
		call("PUT", "catalogs/Clients/"+cl, admin, map[string]any{"region": "N", "version": 2}, http.StatusNoContent)
		check("maʼlumotnoma, administrator", admin, "catalog", "Clients", cl, "create | update | update")
		check("maʼlumotnoma, çeklangan rol", north, "catalog", "Clients", cl, "update")

		// Butunlay öçirilgan begona yozuv: qatorning özi yöq, tarixi esa qoladi.
		gone, _ := call("POST", "catalogs/Clients", admin, map[string]any{"region": "S"}, http.StatusCreated)["id"].(string)
		call("POST", "catalogs/Clients/"+gone+"/deletion-mark", admin, map[string]any{"deleted": true}, http.StatusOK)
		call("POST", "trash/delete", admin, map[string]any{"items": []map[string]any{{"kind": "catalog", "name": "Clients", "id": gone}}}, http.StatusOK)
		check("öçirilgan, administrator", admin, "catalog", "Clients", gone, "create | mark | delete")
		check("öçirilgan, çeklangan rol", north, "catalog", "Clients", gone, "")
	})
}
