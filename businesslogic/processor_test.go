package businesslogic

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

func processorSchema(t *testing.T, script string) (*metadata.SchemaRegistry, *metadata.ProcessorDef) {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 30\n  - name: price\n    type: decimal\n    precision: 18\n    scale: 2\n")},
		"p.yaml":     &fstest.MapFile{Data: []byte("kind: processor\nname: P\nparams:\n  - name: n\n    type: int\nscript_inline: |\n" + indentScript(script))},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	p, _ := reg.Processor("P")
	return reg, p
}

func indentScript(s string) string {
	var b strings.Builder
	for _, l := range strings.Split(s, "\n") {
		b.WriteString("  " + l + "\n")
	}
	return b.String()
}

func TestRunProcessor_CreatesAndLog(t *testing.T) {
	reg, p := processorSchema(t, `for i := 1; i <= params.n; i++ {
    catalogs.Items.add({title: "T" + string(i), price: decimal("1.5") * decimal("2")})
}
log("tayyor", params.n)`)
	res, err := RunProcessor(reg, ProcessorContext{Processor: p, Params: map[string]interface{}{"n": int64(2)}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Creates) != 2 || res.Creates[1].Fields["title"] != "T2" || res.Creates[0].Fields["price"] != "3" {
		t.Errorf("creates: %+v", res.Creates)
	}
	if len(res.Log) != 1 || res.Log[0] != "tayyor 2" {
		t.Errorf("log: %v", res.Log)
	}
}

func TestRunProcessor_Errors(t *testing.T) {
	cases := map[string]string{
		"noma'lum katalog":  `catalogs.Nope.add({title: "x"})`,
		"noma'lum rekvizit": `catalogs.Items.add({title: "x", price: decimal("1"), zzz: 1})`,
		"yetishmagan":       `catalogs.Items.add({title: "x"})`,
		"float rad":         `catalogs.Items.add({title: "x", price: 1.5})`,
		"movements yo'q":    `movements.Stock.add({})`,
	}
	for name, script := range cases {
		reg, p := processorSchema(t, script)
		res, err := RunProcessor(reg, ProcessorContext{Processor: p, Params: map[string]interface{}{"n": int64(1)}})
		if err == nil || res != nil {
			t.Errorf("%s: xato kutilgandi (res=%v)", name, res)
		}
	}
}
