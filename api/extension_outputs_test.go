package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Hujjat kengaytmasidagi user_message(...) foydalanuvçiga, outbox.send(...) navbatga yetib boradi (2026-12-31):
// ilgari faqat asos skriptniki olinardi, kengaytmaniki xatosiz yöqolardi.
func extensionOutputsSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"app.yaml":               &fstest.MapFile{Data: []byte("kind: app\noutbox_endpoints:\n  - {name: soliq, synonyms: {ru: \"Налоговая\"}}\n")},
		"documents/invoice.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Invoice\nheader:\n  - {name: title, type: string, length: 50}\nscript_inline: |\n  user_message(\"asos\")\n")},
		"extensions/a.yaml": &fstest.MapFile{Data: []byte("kind: document_extension\nname: A\nextends: Invoice\nscript_inline: |\n" +
			"  if header.title == \"fail\" { reject(\"rad\") }\n  user_message(\"kengaytma A\")\n  outbox.send(\"soliq\", {path: \"/a\", body: {title: header.title}, key: \"a-\" + document_id})\n")},
		"extensions/b.yaml": &fstest.MapFile{Data: []byte("kind: document_extension\nname: B\nextends: Invoice\nscript_inline: |\n  user_message(\"kengaytma B\")\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_ExtensionOutputs(t *testing.T) {
	runExtensionOutputs(t, testServerSQLiteReg(t, extensionOutputsSchema(t), nil, nil))
}

func TestIntegration_ExtensionOutputs(t *testing.T) {
	runExtensionOutputs(t, testServerPostgresReg(t, extensionOutputsSchema(t), nil, nil))
}

func runExtensionOutputs(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1"
	post := func(title string) (*http.Response, map[string]any) {
		t.Helper()
		resp, d := doJSON(t, http.MethodPost, base+"/documents/Invoice", map[string]any{"header": map[string]any{"title": title}, "sections": map[string]any{}})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("yoziş: %d %v", resp.StatusCode, d)
		}
		return doJSON(t, http.MethodPost, base+"/documents/Invoice/"+d["id"].(string)+"/post", map[string]any{"period": "2026-12-07T10:00:00Z"})
	}
	queued := func() int {
		t.Helper()
		resp, err := http.Get(base + "/outbox")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out []map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return len(out)
	}

	// Rad etilgan ötkazişda na xabar, na navbat.
	resp, _ := post("fail")
	if resp.StatusCode != http.StatusUnprocessableEntity || headerMsgs(t, resp) != nil || queued() != 0 {
		t.Errorf("rad: %d, xabar %v, navbatda %d", resp.StatusCode, headerMsgs(t, resp), queued())
	}

	resp, res := post("ok")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ötkaziş: %d %v", resp.StatusCode, res)
	}
	const want = `["asos","kengaytma A","kengaytma B"]`
	if b, _ := json.Marshal(res["messages"]); string(b) != want {
		t.Errorf("javobdagi xabarlar %s, kutilgan %s", b, want)
	}
	if b, _ := json.Marshal(headerMsgs(t, resp)); string(b) != want {
		t.Errorf("sarlavhadagi xabarlar %s, kutilgan %s", b, want)
	}
	if n := queued(); n != 1 {
		t.Errorf("kengaytma outbox.send: navbatda %d, kutilgan 1", n)
	}
}
