package api

import (
	"net/http"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

// 1C hujjatini tanlaş oynasi "bu hujjat oldin olingan" deb uning id'si, raqami va holatini beradi. Olingan hujjat boşqa
// hududniki bölsa çeklangan foydalanuvçi faqat olinganini biladi, hujjatning özini emas (2026-12-28).
func TestOneCChoices_ClosedDocument(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
		reg, err := metadata.LoadFS(fstest.MapFS{
			"app.yaml": f("kind: app\nonec_sources:\n  - {name: buh, synonyms: {en: Accounting}}\n"),
			"documents/ship.yaml": f("kind: document\nname: Ship\nheader:\n  - {name: region, type: string, length: 5}\n  - {name: onec_id, type: string, length: 36, optional: true}\n  - {name: cost, type: int64, optional: true}\n" +
				"based_on:\n  - onec: buh\n    object: Document_Ship\n    list: {number: Number, date: Date}\n    key: onec_id\n    script_inline: |\n      fill.header.set({region: \"N\", cost: 7})\n"),
			"roles/north.yaml": f("kind: role\nname: North\npermissions:\n  documents: {Ship: [read, write]}\nrow_access:\n  documents:\n    Ship:\n      - {field: region, user_attr: region}\nhidden_fields:\n  documents: {Ship: [cost]}\n"),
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
		api := base + "/api/v1/"
		call := func(method, p, token string, body any, want int) map[string]any {
			t.Helper()
			code, m := rbacCall(t, method, api+p, token, body)
			if code != want {
				t.Fatalf("%s %s: %d %v, kutilgan %d", method, p, code, m, want)
			}
			return m
		}
		const pw = "correct-horse-1"
		call("POST", "users", "", map[string]any{"name": "ocboss", "password": pw}, http.StatusCreated)
		admin := rbacLogin(t, base, "ocboss", pw)
		call("POST", "users", admin, map[string]any{"name": "ocnorth", "password": pw, "roles": []string{"North"}, "attrs": map[string]string{"region": "N"}}, http.StatusCreated)
		north := rbacLogin(t, base, "ocnorth", pw)

		data := &fake1CData{rows: map[string][]map[string]any{}}
		var rows []map[string]any
		for i := 1; i <= 3; i++ {
			rows = append(rows, map[string]any{"Ref_Key": g(i), "Number": "1", "Date": "2026-02-01T10:00:00", "Posted": true, "DeletionMark": false})
		}
		data.set("Document_Ship", rows...)
		call("PUT", "onec/sources/buh", admin, map[string]any{"url": fake1CSync(t, data).URL + "/Buh"}, http.StatusOK)
		ids := map[string]string{} // 1C GUID -> hujjat; g(3) olinmagan
		for i, region := range []string{"N", "S"} {
			ids[g(i+1)], _ = call("POST", "documents/Ship", admin, map[string]any{"header": map[string]any{"region": region, "onec_id": g(i + 1)}, "sections": map[string]any{}}, http.StatusCreated)["id"].(string)
		}

		for _, u := range []struct {
			who, token string
			sees       map[string]bool
		}{{"çeklangan", north, map[string]bool{g(1): true}}, {"administrator", admin, map[string]bool{g(1): true, g(2): true}}} {
			list, _ := call("GET", "documents/Ship/onec-choices?onec=buh&object=Document_Ship", u.token, nil, http.StatusOK)["rows"].([]any)
			if len(list) != 3 {
				t.Fatalf("%s: 1C röyxati %v", u.who, list)
			}
			for _, x := range list {
				row := x.(map[string]any)
				key := row["key"].(string)
				im, taken := row["imported"].([]any)
				if taken != (ids[key] != "") { // olingani hammaga maʼlum: hujjat ikkinçi marta kiritilmasin
					t.Errorf("%s, %s: olingan belgisi %v", u.who, key, row["imported"])
				}
				if (len(im) == 1) != u.sees[key] || len(im) == 1 && im[0].(map[string]any)["id"] != ids[key] {
					t.Errorf("%s, %s: %v", u.who, key, im)
				}
				draft := call("POST", "documents/Ship/based-on", u.token, map[string]any{"onec": "buh", "object": "Document_Ship", "key": key}, http.StatusOK)
				if _, ok := draft["header"].(map[string]any)["cost"]; ok != (u.token == admin) { // hidden_fields
					t.Errorf("%s, %s qoralamasi: %v", u.who, key, draft["header"])
				}
				if dup, _ := draft["duplicates"].([]any); (len(dup) == 1) != u.sees[key] {
					t.Errorf("%s, %s qoralamasi: takror hujjatlar %v", u.who, key, dup)
				}
			}
		}
	})
}
