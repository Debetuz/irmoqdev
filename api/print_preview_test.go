package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/storage"
)

func printPreviewFS() fstest.MapFS {
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	return fstest.MapFS{
		"catalogs/clients.yaml": f("kind: catalog\nname: Clients\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: tin, type: string, length: 20}\n"),
		"documents/bill.yaml": f("kind: document\nname: Bill\nnumbering: {prefix: \"B-\", length: 4}\nheader:\n  - {name: region, type: string, length: 10}\n  - {name: agent, type: string, length: 20}\n" +
			"  - {name: client, type: ref, ref: Catalog.Clients}\n  - {name: base, type: ref, ref: Document.Bill, optional: true}\n  - {name: total, type: decimal, precision: 18, scale: 2}\n" +
			"tabular_sections:\n  rows:\n    - {name: title, type: string, length: 50}\n    - {name: qty, type: decimal, precision: 15, scale: 2}\n" +
			"print_forms:\n  - {name: Saved, heading: \"Bill {number}\"}\n"),
		"roles/north.yaml": f("kind: role\nname: North\npermissions:\n  documents: {Bill: [read]}\n  catalogs: {Clients: [read]}\nrow_access:\n  documents:\n    Bill:\n      - {field: region, user_attr: region}\n" +
			"hidden_fields:\n  documents: {Bill: [agent, total]}\n  catalogs: {Clients: [tin]}\n"),
		"roles/none.yaml": f("kind: role\nname: None\npermissions:\n  catalogs: {Clients: [read]}\n"),
	}
}

// Köriş (O107): saqlanmagan şakl haqiqiy hujjat bilan çiziladi, sxema özgarmaydi; foydalanuvçi nomidan körilganda uning
// öqiş huquqi, qator doirasi va yaşirin maydonlari haqiqiy çop etişdagidek işlaydi.
func TestPrintPreview(t *testing.T) {
	onServers(t, printPreviewFS(), true, func(t *testing.T, ts *httptest.Server, srv *Server) {
		base := ts.URL + "/api/v1/"
		const pw = "correct-horse-1"
		must := func(token, method, path string, body map[string]any) map[string]any {
			t.Helper()
			code, m := rbacCall(t, method, base+path, token, body)
			if code >= 300 {
				t.Fatalf("%s %s: %d %v", method, path, code, m)
			}
			return m
		}
		must("", "POST", "auth/setup", map[string]any{"username": "pvboss", "password": pw})
		admin := rbacLogin(t, ts.URL, "pvboss", pw)
		for name, u := range map[string]map[string]any{
			"pvnorth": {"roles": []string{"North"}, "attrs": map[string]string{"region": "N"}},
			"pvnone":  {"roles": []string{"None"}},
		} {
			u["name"], u["password"] = name, pw
			must(admin, "POST", "users", u)
		}
		north := rbacLogin(t, ts.URL, "pvnorth", pw)
		client := must(admin, "POST", "catalogs/Clients", map[string]any{"title": "Acme", "tin": "305111222"})["id"]
		bill := func(region string) string {
			return must(admin, "POST", "documents/Bill", map[string]any{"header": map[string]any{"region": region, "agent": "Sirli", "client": client, "total": "1234.50"},
				"sections": map[string]any{"rows": []map[string]any{{"title": "Non", "qty": "2.00"}, {"title": "Suv", "qty": "3.00"}}}})["id"].(string)
		}
		n, south := bill("N"), bill("S")

		// Konfigurator öçiq (sxema fayllari yöq) - köriş ham yöq.
		if code, m := rbacCall(t, "POST", base+"configurator/print-preview/document/Bill/"+n, admin, map[string]any{"form": map[string]any{"name": "New"}}); code != http.StatusNotImplemented {
			t.Errorf("sxema papkasisiz: %d %v", code, m)
		}
		srv.SchemaDir = t.TempDir()

		cell := func(s string) map[string]any { return map[string]any{"text": s} }
		area := func(script string) map[string]any {
			l := map[string]any{"columns": []int{60, 60, 60}, "areas": []any{
				map[string]any{"name": "h", "rows": []any{map[string]any{"cells": []any{cell("{number} {region}"), cell("[{agent}|{total}]"), cell("{client} [{client.tin}]")}}}},
				map[string]any{"name": "r", "each": "rows", "rows": []any{map[string]any{"cells": []any{cell("{n}"), cell("{title}"), cell("{qty}")}}}}}}
			if script != "" {
				l["script"] = script
			}
			return l
		}
		forms := map[string]map[string]any{
			"maket":  {"name": "New", "layout": area("")},
			"skript": {"name": "New", "layout": area("sheet.put(layout.area(\"h\", {number: header.number, region: header.region, agent: is_undefined(header.agent) ? \"\" : header.agent, total: is_undefined(header.total) ? \"\" : header.total, client: \"\"}))\nfor r in rows { sheet.put(layout.area(\"r\", {title: r.title})) }\n")},
			"html":   {"name": "New", "html": "<h1>{{.Header.number}}</h1><p>[{{.Header.agent}}|{{.Header.total}}] {{index .Header \"client.tin\"}}</p>{{range .Sections.rows}}<i>{{.title}}</i>{{end}}"},
			"oddiy":  {"name": "New", "heading": "{number} {client.tin}", "fields": []string{"agent", "client"}, "footer": "{words:total}"},
		}
		run := func(token, user, id, format string, form map[string]any) (int, map[string]any) {
			t.Helper()
			return rbacCall(t, "POST", base+"configurator/print-preview/document/Bill/"+id+"?lang=ru&format="+format, token, map[string]any{"form": form, "user": user})
		}
		for what, form := range forms {
			code, m := run(admin, "", n, "", form)
			b, _ := json.Marshal(m)
			text := string(b)
			if code != http.StatusOK || !strings.Contains(text, "Sirli") || !strings.Contains(text, "305111222") && what != "skript" || !strings.Contains(text, "Non") || !strings.Contains(text, "Suv") {
				t.Errorf("%s, administrator: %d %s", what, code, text)
			}
			code, m = run(admin, "pvnorth", n, "", form)
			b, _ = json.Marshal(m)
			text = string(b)
			if code != http.StatusOK || !strings.Contains(text, "Non") || !strings.Contains(text, "B-") {
				t.Errorf("%s, foydalanuvçi: %d %s", what, code, text)
			}
			for _, secret := range []string{"Sirli", "305111222", "1234", "1 234", "тысяч"} {
				if strings.Contains(text, secret) {
					t.Errorf("%s: yaşirin qiymat %q köriniş ornida: %s", what, secret, text)
				}
			}
			// Boşqa hududdagi hujjat va öqiş huquqi yöq foydalanuvçi.
			if code, m = run(admin, "pvnorth", south, "", form); code != http.StatusNotFound {
				t.Errorf("%s, begona hudud: %d %v", what, code, m)
			}
			if code, m = run(admin, "pvnone", n, "", form); code != http.StatusForbidden {
				t.Errorf("%s, huquqsiz: %d %v", what, code, m)
			}
		}
		// Oddiy şakldagi havola nomlari öşa foydalanuvçiniki: boşqa hududdagi hujjat nomi yuborilmaydi.
		link := must(admin, "POST", "documents/Bill", map[string]any{"header": map[string]any{"region": "N", "agent": "x", "client": client, "total": "1.00", "base": south}})["id"].(string)
		number := must(admin, "GET", "documents/Bill/"+south, nil)["header"].(map[string]any)["number"].(string)
		for user, want := range map[string]bool{"": true, "pvnorth": false} {
			_, m := run(admin, user, link, "", forms["oddiy"])
			refs, _ := json.Marshal(m["refs"])
			if strings.Contains(string(refs), number) != want || !strings.Contains(string(refs), "Acme") {
				t.Errorf("havola nomlari (%q): %s", user, refs)
			}
		}
		// Tekşiruvdan keyin boşqa doiraga ötgan yozuv: çop etiş qatlamining özi ham rad etadi.
		req := httptest.NewRequest("GET", "/", nil)
		if req, err := srv.previewAs(req, "pvnorth"); err != nil {
			t.Fatal(err)
		} else {
			doc, _ := srv.reg().Document("Bill")
			if _, err := srv.printSource(req, doc.PrintOwner(), south); !errors.Is(err, storage.ErrNotFound) {
				t.Errorf("printSource begona hududni berdi: %v", err)
			}
			if _, err := srv.documentView(req, doc, south); !errors.Is(err, storage.ErrNotFound) {
				t.Errorf("documentView begona hududni berdi: %v", err)
			}
		}
		// Köriş - faqat administrator uçun; yöq foydalanuvçi va notöğri şakl rad etiladi.
		if code, m := run(north, "", n, "", forms["maket"]); code != http.StatusForbidden {
			t.Errorf("administrator emas: %d %v", code, m)
		}
		if code, m := run(admin, "yoq", n, "", forms["maket"]); code != http.StatusBadRequest {
			t.Errorf("yöq foydalanuvçi: %d %v", code, m)
		}
		for want, form := range map[string]map[string]any{
			"zzz":        {"name": "New", "heading": "{zzz}"},
			"client.zzz": {"name": "New", "layout": map[string]any{"columns": []int{50}, "areas": []any{map[string]any{"name": "h", "rows": []any{map[string]any{"cells": []any{cell("{client.zzz}")}}}}}}},
			"headr":      {"name": "New", "headr": "x"},
			"yoq.xlsx":   {"name": "New", "template": "blank/yoq.xlsx"},
			"pdf":        forms["html"],
		} {
			format := ""
			if want == "pdf" {
				format = "pdf"
			}
			if code, m := run(admin, "", n, format, form); code != http.StatusBadRequest || !strings.Contains(fmt.Sprint(m["error"]), want) {
				t.Errorf("notöğri şakl %s: %d %v", want, code, m)
			}
		}
		// PDF ham saqlanmagan maketdan.
		b, _ := json.Marshal(map[string]any{"form": forms["maket"]})
		req, _ = http.NewRequest("POST", base+"configurator/print-preview/document/Bill/"+n+"?format=pdf", strings.NewReader(string(b)))
		req.Header.Set("Authorization", "Bearer "+admin)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/pdf" || !strings.Contains(resp.Header.Get("Content-Disposition"), "New-B-") {
			t.Errorf("pdf: %d %v", resp.StatusCode, resp.Header)
		}
		if fs := srv.reg().Documents["Bill"].PrintForms; len(fs) != 1 || fs[0].Name != "Saved" {
			t.Errorf("registr özgardi: %v", fs)
		}
	})
}
