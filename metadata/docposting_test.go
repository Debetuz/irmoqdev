package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Ötkazilmaydigan hujjat turi (0.59, A4): ötkaziş heç narsa yozmasa va heç kim `posted` ni sörab qaramasa, interfeys ötkaziş
// tugmalarini körsatmaydi. `posting: true|false` xulosani almaştiradi.
func TestDocumentPostable(t *testing.T) {
	const plain = "kind: document\nname: Memo\nheader:\n  - {name: note, type: string, length: 20}\n"
	order := func(extra string) string {
		return "kind: document\nname: Order\nheader:\n  - {name: memo, type: ref, ref: Document.Memo, optional: true}\nscript_inline: |\n" + extra
	}
	proc := func(script string) string {
		return "kind: processor\nname: Do\nscript_inline: |\n  " + strings.ReplaceAll(script, "\n", "\n  ") + "\n"
	}
	report := func(q string) string { return proc("rows := query.run(`" + q + "`, {})") } // sörov matni qayerda bölişi farqsiz
	for _, c := range []struct {
		what  string
		files map[string]string
		want  bool
	}{
		{"oddiy", map[string]string{"m": plain}, false},
		{"böş skript", map[string]string{"m": plain + "script_inline: \"  \"\n"}, false},
		{"posting: true", map[string]string{"m": plain + "posting: true\n"}, true},
		{"skript bor", map[string]string{"m": plain + "script_inline: |\n  x := 1\n"}, true},
		{"skript bor, posting: false", map[string]string{"m": plain + "script_inline: |\n  x := 1\nposting: false\n"}, false},
		{"davr yopuvçi", map[string]string{"m": plain + "closes_period: true\n"}, true},
		{"ötkaziş savoli", map[string]string{"m": plain + "post_question: |\n  result = \"?\"\n"}, true},
		{"bekor qilişdan oldingi tekşiruv", map[string]string{"m": plain + "before_unpost: |\n  x := 1\n"}, true},
		{"öçirişdan oldingi tekşiruv va forma oçilişi", map[string]string{"m": plain + "before_delete: |\n  x := 1\non_open: |\n  x := 1\n"}, false},
		{"kengaytma skripti", map[string]string{"m": plain, "x": "kind: document_extension\nname: X\nextends: Memo\nscript_inline: |\n  x := 1\n"}, true},
		{"öz faylida posted", map[string]string{"m": plain + "list_format:\n  - when: [{field: posted, equals: false}]\n    style: muted\n"}, true},
		{"hisobot posted ni söraydi", map[string]string{"m": plain, "r": report("SELECT m.note AS note FROM Document.Memo AS m WHERE m.posted = TRUE")}, true},
		{"hisobot faqat öqiydi", map[string]string{"m": plain, "r": report("SELECT m.note AS note FROM Document.Memo AS m")}, false},
		{"hisobot boşqa hujjatniki", map[string]string{"m": plain, "o": order("  x := 1\n"), "r": report("SELECT o.number AS n FROM Document.Order AS o WHERE o.posted = TRUE")}, false},
		{"havola orqali", map[string]string{"m": plain, "o": order("  x := 1\n"), "r": report("SELECT o.date AS n FROM Document.Order AS o WHERE o.memo.posted = TRUE")}, true},
		{"işlov posted ni sörovda köradi", map[string]string{"m": plain, "p": proc(`rows := query.run("SELECT m.id AS id, m.posted AS p FROM Document.Memo AS m", {})`)}, true},
	} {
		fs := fstest.MapFS{}
		for name, text := range c.files {
			fs[name+".yaml"] = &fstest.MapFile{Data: []byte(text)}
		}
		reg, err := LoadFS(fs, ".")
		if err != nil {
			t.Errorf("%s: %v", c.what, err)
			continue
		}
		if got := reg.Documents["Memo"].Postable; got != c.want {
			t.Errorf("%s: Postable %v, kutilgan %v", c.what, got, c.want)
		}
	}

	// `posting: false` harakat yozadigan hujjatni jimgina öçirib qöymaydi.
	const reg = "kind: register\nname: Stock\ntype: balance\ndimensions:\n  - {name: place, type: string, length: 10}\nlock_order: [place]\nresources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3}\n"
	for what, extra := range map[string]string{
		"post_registers": "post_registers: [Stock]\nscript_inline: |\n  x := 1\n",
		"closes_period":  "closes_period: true\n",
		"before_unpost":  "before_unpost: |\n  x := 1\n",
	} {
		_, err := LoadFS(fstest.MapFS{"m.yaml": {Data: []byte(plain + extra + "posting: false\n")}, "s.yaml": {Data: []byte(reg)}}, ".")
		if err == nil || !strings.Contains(err.Error(), "posting: false") || !strings.Contains(err.Error(), what) {
			t.Errorf("%s: %v", what, err)
		}
	}
}
