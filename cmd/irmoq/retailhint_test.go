package main

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

func TestRetailHint(t *testing.T) {
	load := func(files map[string]string) *metadata.SchemaRegistry {
		t.Helper()
		m := fstest.MapFS{}
		for k, v := range files {
			m[k] = &fstest.MapFile{Data: []byte(v)}
		}
		reg, err := metadata.LoadFS(m, ".")
		if err != nil {
			t.Fatal(err)
		}
		return reg
	}
	doc := func(name, syn string) string {
		return "kind: document\nname: " + name + "\nsynonyms: {ru: \"" + syn + "\"}\nheader:\n  - {name: note, type: string, length: 10}\n"
	}
	cases := []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"savdo soha", map[string]string{"app.yaml": "kind: app\ncategory: savdo\n", "documents/a.yaml": doc("Order", "Заказ")}, true},
		{"chek nomi", map[string]string{"documents/a.yaml": doc("SalesReceipt", "Продажа")}, true},
		{"kassa sinonimi", map[string]string{"documents/a.yaml": doc("Sell", "Касса")}, true},
		{"boşqa soha", map[string]string{"app.yaml": "kind: app\ncategory: kochmas_mulk\n", "documents/a.yaml": doc("Deal", "Сделка")}, false},
		{"paket ulangan", map[string]string{"app.yaml": "kind: app\ncategory: savdo\npackages: [kassa]\n", "documents/a.yaml": doc("Order", "Заказ")}, false},
	}
	for _, c := range cases {
		var buf bytes.Buffer
		retailHint(&buf, load(c.files))
		if got := strings.Contains(buf.String(), "MASLAHAT"); got != c.want {
			t.Errorf("%s: maslahat %v (%v kutilgan): %s", c.name, got, c.want, buf.String())
		}
	}
}

// Bir nechta hujjat kassaga öxşasa, maslahatda har safar bir xil nom çiqadi: map tartibi tasodifiy.
func TestRetailHint_SameNameEveryRun(t *testing.T) {
	reg := &metadata.SchemaRegistry{Documents: map[string]*metadata.DocumentDef{}}
	for _, n := range []string{"kassa_out", "kassa_in", "pos_sale", "receipt", "retail_return"} {
		reg.Documents[n] = &metadata.DocumentDef{}
	}
	for i := 0; i < 50; i++ {
		var b strings.Builder
		retailHint(&b, reg)
		if !strings.Contains(b.String(), "(hujjat kassa_in)") {
			t.Fatalf("%d-urinişda boşqa nom: %s", i, strings.SplitN(b.String(), "\n", 2)[0])
		}
	}
}
