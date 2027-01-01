package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// Taşqi tizim tasdig'i (post_external result_fields, O125): kassir formasida maydon yopiq va saqlaşga xalaqit bermaydi, nusxaga esa
// administratorda ham ötmaydi - aks holda nusxa provayderga bormasdan "tasdiqlangan" bölib qolardi.
func TestUI_ExternalResultField(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		for name, text := range map[string]string{
			"documents/cheque.yaml": `kind: document
name: Cheque
header:
  - {name: title, type: string, length: 50}
  - {name: fiscal_sign, type: string, length: 40, optional: true}
post_external:
  result_fields: [fiscal_sign]
  prepare: |
    result({fiscal_sign: "FS-" + object.title})
  finish: |
    x := 1
script_inline: |
  x := 1
`,
			"roles/till.yaml": "kind: role\nname: Till\npermissions:\n  documents: {Cheque: [read, write, post]}\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	id := a.create("/documents/Cheque", map[string]any{"header": map[string]any{"title": "bir"}})
	a.call("POST", "/documents/Cheque/"+id+"/post", map[string]any{}, nil)
	tokens := a.users([][2]string{{"boss", "admin"}, {"till", "Till"}})
	input := func(i string) string { // 0 - title, 1 - fiscal_sign
		return `[...document.querySelectorAll("main .doc-form input")].filter((e) => e.type === "text")[` + i + `]`
	}
	title, sign := input("0"), input("1")
	p := newPage(t, a.url)
	p.expectError("401") // birinçi oçilişda kiriş belgisi hali yöq
	for _, u := range []struct {
		name   string
		closed bool
	}{{"till", true}, {"boss", false}} {
		p.open("/")
		p.do(`localStorage.setItem("irmoq_token", ` + js(tokens[u.name]) + `)`)
		p.open("/#/document/Cheque/" + id)
		p.until(u.name+": tasdiq körinadi", sign+`?.value === "FS-bir"`)
		p.click(u.name+": nusxa", byText("button", `t("doc.copy")`))
		p.until(u.name+": nusxada tasdiq yöq", `location.hash === "#/document/Cheque/new" && `+title+`?.value === "bir" && `+sign+`.value === ""`)
		want := "false"
		if u.closed {
			want = "true"
		}
		p.until(u.name+": maydon yopiqligi", sign+`.disabled === `+want)
		p.click(u.name+": saqlaş", byText("button", `t("common.save")`))
		p.until(u.name+": nusxa saqlandi", `/^#\/document\/Cheque\/[0-9a-f-]{36}$/.test(location.hash) && !location.hash.endsWith("`+id+`")`)
	}
}
