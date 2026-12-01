package businesslogic

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// `records.<Nom>.add` — hujjatga bo'ysunuvchi ma'lumot registri (2026-09-14).

func recordsRegistry(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n")},
		"information_registers/set.yaml": &fstest.MapFile{Data: []byte("kind: information_register\nname: SetPrices\nrecorder: true\n" +
			"dimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
			"fields:\n  - name: price\n    type: decimal\n    precision: 18\n    scale: 2\n")},
		"information_registers/plain.yaml": &fstest.MapFile{Data: []byte("kind: information_register\nname: Plain\n" +
			"dimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
			"fields:\n  - name: note\n    type: string\n")},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

func TestRun_RecordsAdd_Collected(t *testing.T) {
	reg := recordsRegistry(t)
	res, err := Run(reg, `records.SetPrices.add({item: "item-1", price: decimal("10.5")})`, ScriptContext{})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Records) != 1 || res.Records[0].Register != "SetPrices" {
		t.Fatalf("Records = %+v", res.Records)
	}
	if res.Records[0].Fields["item"] != "item-1" || res.Records[0].Fields["price"] != "10.5" {
		t.Errorf("Fields = %#v", res.Records[0].Fields)
	}
	if len(res.Movements) != 0 || len(res.Entries) != 0 {
		t.Errorf("records harakat/provodka sifatida to'planmasligi kerak: %+v", res)
	}
}

func TestRun_RecordsAdd_Rejections(t *testing.T) {
	reg := recordsRegistry(t)
	cases := []struct{ script, want string }{
		{`records.Plain.add({item: "a", note: "x"})`, "recorder: true"},
		{`records.Yoq.add({})`, "noma'lum InformationRegister"},
		{`records.SetPrices.add({item: "a"})`, "berilmagan"},
		{`records.SetPrices.add({item: "a", price: decimal("1"), period: "x"})`, "PostDocument avtomatik"},
		{`records.SetPrices.add({item: "a", price: decimal("1"), yoq: 1})`, "o'lchov yoki maydon yo'q"},
		{`records.SetPrices.add({item: "a", price: 1.5})`, "price"},
		{`records.SetPrices.remove({})`, "noma'lum metod"},
	}
	for _, c := range cases {
		res, err := Run(reg, c.script, ScriptContext{})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %q o'z ichiga olgan xato kutilgandi, olingani: %v (res=%+v)", c.script, c.want, err, res)
		}
	}
}
