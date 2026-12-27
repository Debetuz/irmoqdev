package conftest

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// C-F36: yiqilgan tekşiruvda qator, tekşiruvsiz test, ost papka, nomida xato bölgan rol tekşiruvi.
func TestRun_StrictChecks(t *testing.T) {
	dir := copySchema(t, map[string]string{
		"empty": "x := 1\n",
		"lines": "f := func(v) {\n  assert.equal(v, 2, \"yordamçi\")\n}\nassert.is_true(true, \"ötadi\")\nf(1)\nassert[\"true\"](false, \"indeks\"); assert.ok(false, \"bir qatorda\")\n",
		"own": "f := func(assert) {\n  return assert.total\n}\n" +
			"\nassert.equal(f({total: 5}), 5, \"parametr\")\n" +
			"g := func() {\n  assert := {total: 7}\n  return assert.total\n}; assert.equal(g(), 7, \"mahalliy\")\n",
		"roles": "assert.role_cannot(\"Seller\", \"documents\", \"Zzz\", \"read\", \"obyekt\")\nassert.role_cannot(\"Seller\", \"zzz\", \"Sale\", \"read\", \"guruh\")\nassert.role_cannot(\"Seller\", \"documents\", \"Sale\", \"zzz\", \"amal\")\nassert.role_can(\"Seller\", \"documents\", \"Sale\", \"read\", \"bor\")\n",
	})
	if err := os.MkdirAll(filepath.Join(dir, "roles"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "roles", "seller.yaml"), []byte("kind: role\nname: Seller\npermissions:\n  documents: {Sale: [read]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, Dir, "sales"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, Dir, "sales", "nested.tengo"), []byte("assert.ok(true, \"bor\")\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), Options{SchemaDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Result{}
	for _, r := range res {
		by[r.Name] = r
	}
	if r := by["empty"]; r.Passed() || !strings.Contains(r.Error, "birorta ham tekşiruv") {
		t.Errorf("tekşiruvsiz test ötmasligi kerak: %+v", r)
	}
	if r, ok := by["sales/nested"]; !ok || !r.Passed() {
		t.Errorf("ost papkadagi test topilmadi: %+v", res)
	}
	lines := by["lines"]
	if len(lines.Checks) != 4 || lines.Checks[0].Line != 4 || lines.Checks[1].Line != 2 || lines.Checks[2].Line != 6 || lines.Checks[3].Line != 6 {
		t.Errorf("qatorlar 4, 2, 6, 6 kutilgan: %+v %s", lines.Checks, lines.Error)
	}
	if own := by["own"]; !own.Passed() || len(own.Checks) != 2 || own.Checks[0].Line != 5 || own.Checks[1].Line != 9 {
		t.Errorf("skriptning öz `assert` nomi platformaniki bilan almaşdi: %+v %s", own.Checks, own.Error)
	}
	for i, want := range []string{"\"Zzz\" obyekti", "\"zzz\" guruhi", "\"zzz\" amali", ""} {
		c := by["roles"].Checks[i]
		if c.OK != (want == "") || !strings.Contains(c.Message, want) {
			t.Errorf("rol tekşiruvi %d: %q kutilgan, olindi %+v", i, want, c)
		}
	}
	for _, f := range Formats {
		var b bytes.Buffer
		if err := Write(&b, f, res); err != nil || !strings.Contains(b.String(), "tests/lines.tengo:2") {
			t.Errorf("%s: qator körinmaydi (%v)\n%s", f, err, b.String())
		}
	}
}
