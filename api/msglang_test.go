package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Q2 (2027-01-02): reject, user_message va ask matni {til: matn} bölsa, xabar amalni bajarayotgan foydalanuvçi tilida çiqadi.

const msgLangMap = `{ru: "Русский " + %s, "uz-Cyrl": "Ўзбекча " + %[1]s, en: "English " + %[1]s}`

func msgLangSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	say := func(what string) string { return fmt.Sprintf(msgLangMap, `"`+what+`"`) }
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	reg, err := metadata.LoadFS(fstest.MapFS{
		"modules/msg.tengo": f("export {bad: func(reject, what) { reject(" + fmt.Sprintf(msgLangMap, "what") + ") }}\n"),
		"catalogs/items.yaml": f("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\nbefore_write: |\n" +
			"  if object.title == \"bad\" { reject(" + say("write") + ") }\n  user_message(" + say("saved") + ")\n" +
			"before_delete: |\n  reject(" + say("delete") + ")\n"),
		"documents/in.yaml": f("kind: document\nname: In\nheader:\n  - {name: memo, type: string, length: 20}\nbased_on:\n  - source: In\n    script_inline: |\n" +
			"      reject(" + say("fill") + ")\n" +
			"post_question: |\n  if object.memo == \"ask\" { ask(" + say("ask") + ") }\n" +
			"on_change:\n  memo: |\n    if header.memo == \"bad\" { import(\"msg\").bad(reject, \"form\") }\n    user_message(" + say("changed") + ")\n" +
			"script_inline: |\n  if header.memo == \"bad\" { reject(" + say("post") + ") }\n  user_message(" + say("posted") + ")\n"),
		"processors/job.yaml": f("kind: processor\nname: Job\nparams:\n  - {name: bad, type: bool}\nresult:\n  - {name: a, type: string, length: 5}\nscript_inline: |\n" +
			"  if params.bad { reject(" + say("run") + ") }\n  user_message(" + say("done") + ")\n  result.add(\"1\", {a: \"x\"})\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_MessageLang(t *testing.T) {
	runMessageLang(t, testServerSQLiteReg(t, msgLangSchema(t), nil, nil))
}

func TestIntegration_MessageLang(t *testing.T) {
	runMessageLang(t, testServerPostgresReg(t, msgLangSchema(t), nil, nil))
}

func runMessageLang(t *testing.T, ts *httptest.Server) {
	type answer struct {
		code int
		body map[string]any
		msgs []string
	}
	call := func(lang, method, p string, body any) answer {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, ts.URL+"/api/v1/"+p, bytes.NewReader(b))
		req.Header.Set("Accept-Language", lang)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		a := answer{code: resp.StatusCode, msgs: headerMsgs(t, resp)}
		_ = json.Unmarshal(raw, &a.body)
		inBody, _ := a.body["messages"].([]any) // körib çiqişda xabar faqat javob tanasida
		for _, m := range inBody {
			a.msgs = append(a.msgs, fmt.Sprint(m))
		}
		return a
	}
	// uz-Latn jadvalda yöq - özbekçaning boşqa yozuvi; fr umuman yöq va til aytilmagan sörov - dastur tili (ru).
	for lang, word := range map[string]string{"ru": "Русский", "uz-Cyrl": "Ўзбекча", "uz-Latn": "Ўзбекча", "en-US,ru;q=0.5": "English", "fr": "Русский", "": "Русский"} {
		t.Run("til="+lang, func(t *testing.T) {
			bad := func(what string, a answer, code int) {
				t.Helper()
				if want := word + " " + what; a.code != code || a.body["error"] != want {
					t.Errorf("%s: %d %v, kutilgan %d %q", what, a.code, a.body["error"], code, want)
				}
				if d, ok := a.body["detail"].(string); ok && !strings.Contains(d, word+" "+what) {
					t.Errorf("%s: texnik tafsilot boşqa tilda: %s", what, d)
				}
			}
			note := func(what string, a answer) {
				t.Helper()
				if want := word + " " + what; a.code >= 300 || !slices.Contains(a.msgs, want) {
					t.Errorf("%s: %d %v %v, kutilgan %q", what, a.code, a.msgs, a.body, want)
				}
			}
			bad("write", call(lang, "POST", "catalogs/Items", map[string]any{"title": "bad"}), 422)
			item := call(lang, "POST", "catalogs/Items", map[string]any{"title": "x"})
			note("saved", item)
			bad("delete", call(lang, "POST", "catalogs/Items/"+item.body["id"].(string)+"/deletion-mark", map[string]any{"deleted": true}), 422)

			doc := func(memo string) string {
				a := call(lang, "POST", "documents/In", map[string]any{"header": map[string]any{"memo": memo}, "sections": map[string]any{}})
				id, _ := a.body["id"].(string)
				if id == "" {
					t.Fatalf("hujjat: %d %v", a.code, a.body)
				}
				return id
			}
			ok := doc("ok")
			note("posted", call(lang, "POST", "documents/In/"+ok+"/post", nil))
			bad("post", call(lang, "POST", "documents/In/"+doc("bad")+"/post", nil), 422)
			if a := call(lang, "POST", "documents/In/"+doc("ask")+"/post", map[string]any{"interactive": true}); a.body["question"] != word+" ask" {
				t.Errorf("savol: %d %v", a.code, a.body)
			}
			bad("fill", call(lang, "POST", "documents/In/based-on", map[string]any{"source": "In", "source_id": ok}), 422)
			form := func(memo string) answer {
				return call(lang, "POST", "documents/In/on-change", map[string]any{"field": "memo", "header": map[string]any{"memo": memo}, "sections": map[string]any{}})
			}
			bad("form", form("bad"), 422)
			note("changed", form("ok"))
			for k, v := range map[string]any{"mode": "preview", "selected": []string{"1"}} { // körib çiqiş va bajariş
				run := func(bad bool) answer {
					return call(lang, "POST", "processors/Job/run", map[string]any{"params": map[string]any{"bad": bad}, k: v})
				}
				bad("run", run(true), 422)
				note("done", run(false))
			}
		})
	}
}
