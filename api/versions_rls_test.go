package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

func versionsRLSReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	const fields = "  - {name: region, type: string, length: 5}\n  - {name: note, type: string, length: 20}\n"
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/clients.yaml": file("kind: catalog\nname: Clients\nhistory: true\nattributes:\n" + fields),
		"documents/deal.yaml": file("kind: document\nname: Deal\nhistory: true\nheader:\n" + fields +
			"tabular_sections:\n  rows:\n    - {name: item, type: string, length: 20}\n"),
		"roles/north.yaml": file("kind: role\nname: North\npermissions:\n  catalogs: {Clients: [read]}\n  documents: {Deal: [read]}\n" +
			"row_access:\n  catalogs:\n    Clients:\n      - {field: region, user_attr: region}\n  documents:\n    Deal:\n      - {field: region, user_attr: region}\n" +
			"hidden_fields:\n  documents: {Deal: [region]}\n"), // qoida maydonining özi yaşirin bölsa ham doira işlaydi
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_VersionsRowAccess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runVersionsRowAccess(t, testServerSQLiteReg(t, versionsRLSReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func TestIntegration_VersionsRowAccess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runVersionsRowAccess(t, testServerPostgresReg(t, versionsRLSReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

// Qator doirasi (row_access) tarixning har nusxasiga özining maydonlari böyiça qöllanadi (Codex topilmasi, 2026-12-27): yozuv
// begona hududda bölgan paytdagi holati va undan kelgan "eski qiymat" körinmaydi. Avval faqat joriy yozuv tekşirilardi.
func runVersionsRowAccess(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/"
	const pw = "correct-horse-1"
	call := func(method, p, token string, body any, want int) map[string]any {
		t.Helper()
		code, m := rbacCall(t, method, base+p, token, body)
		if code != want {
			t.Fatalf("%s %s: %d %v, kutilgan %d", method, p, code, m, want)
		}
		return m
	}
	call("POST", "users", "", map[string]any{"name": "vrboss", "password": pw}, http.StatusCreated)
	admin := rbacLogin(t, ts.URL, "vrboss", pw)
	call("POST", "users", admin, map[string]any{"name": "vrnorth", "password": pw, "roles": []string{"North"}, "attrs": map[string]string{"region": "N"}}, http.StatusCreated)
	north := rbacLogin(t, ts.URL, "vrnorth", pw)

	// Holatlar: 1-2 begona, 3-4 öziniki, 5 begona, 6 öziniki.
	states := []struct{ region, note string }{{"S", "sir-1"}, {"S", "sir-2"}, {"N", "bor-3"}, {"N", "bor-4"}, {"S", "sir-5"}, {"N", "bor-6"}}
	var client, deal string
	for i, st := range states {
		f := map[string]any{"region": st.region, "note": st.note}
		doc := map[string]any{"header": f, "sections": map[string]any{"rows": []any{map[string]any{"item": "qator-" + st.note}}}}
		if i == 0 {
			client, _ = call("POST", "catalogs/Clients", admin, f, http.StatusCreated)["id"].(string)
			deal, _ = call("POST", "documents/Deal", admin, doc, http.StatusCreated)["id"].(string)
			continue
		}
		call("PUT", "documents/Deal/"+deal, admin, doc, http.StatusNoContent)
		call("PUT", "catalogs/Clients/"+client, admin, map[string]any{"region": st.region, "note": st.note, "version": i}, http.StatusNoContent)
	}

	for _, o := range []struct{ kind, path string }{{"catalog", "history/catalog/Clients/" + client}, {"document", "history/document/Deal/" + deal}} {
		list := func(token string) (string, []map[string]any) {
			t.Helper()
			m := call("GET", o.path+"/versions", token, nil, http.StatusOK)
			raw, _ := json.Marshal(m)
			var out struct{ Versions []map[string]any }
			if err := json.Unmarshal(raw, &out); err != nil {
				t.Fatal(err)
			}
			return string(raw), out.Versions
		}
		nums := func(vs []map[string]any) string {
			var b []string
			for _, v := range vs {
				b = append(b, fmt.Sprintf("%v/%v", v["version"], v["created"]))
			}
			return strings.Join(b, " ")
		}
		raw, vs := list(north)
		if got := nums(vs); got != "6/false 4/false 3/false" {
			t.Errorf("%s: körinadigan nusxalar: %s", o.kind, got)
		}
		if strings.Contains(raw, "sir-") {
			t.Errorf("%s: begona holat qiymati tarixda: %s", o.kind, raw)
		}
		for _, want := range []string{"bor-3", "bor-4", "bor-6"} {
			if !strings.Contains(raw, want) {
				t.Errorf("%s: %s tarixda yöq: %s", o.kind, want, raw)
			}
		}
		if raw, vs = list(admin); nums(vs) != "6/false 5/false 4/false 3/false 2/false 1/true" || !strings.Contains(raw, "sir-5") {
			t.Errorf("%s: administrator: %s %s", o.kind, nums(vs), raw)
		}
		for n, st := range states {
			code, m := rbacCall(t, "GET", fmt.Sprintf("%s%s/versions/%d", base, o.path, n+1), north, nil)
			if want := map[string]int{"S": http.StatusNotFound, "N": http.StatusOK}[st.region]; code != want {
				t.Errorf("%s: %d-nusxa: %d %v, kutilgan %d", o.kind, n+1, code, m, want)
			}
		}
	}
}
