package conftest

import (
	"bytes"
	"context"
	"encoding/xml"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// copySchema - demo sxemani vaqtinchalik papkaga ko'chiradi va tests/ fayllarini qo'shadi.
func copySchema(t *testing.T, tests map[string]string) string {
	t.Helper()
	src := filepath.Join("..", "..", "cmd", "irmoqdemo", "schema")
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(tests) > 0 {
		_ = os.MkdirAll(filepath.Join(dst, Dir), 0o755)
	}
	for name, src := range tests {
		if err := os.WriteFile(filepath.Join(dst, Dir, name+".tengo"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

// B78: test o'z bazasida ishlaydi (testlar bir-biriga ta'sir qilmaydi), muvaffaqiyatsiz tekshiruv va skript xatosi
// natijada ko'rinadi, rol cheklovi foydalanuvchi nomidan tekshiriladi, testlar filtri va hisobot ko'rinishlari.
func TestRun(t *testing.T) {
	dir := copySchema(t, map[string]string{
		"a_receipt": `
unit := catalogs.Units.create({title: "pcs"})
item := catalogs.Items.create({title: "Tea", unit: unit, price: "10.00"})
assert.ok(item, "element")
sup := catalogs.Counterparties.create({title: "Supplier", tin: "123"})
doc := documents.Receipt.create({supplier: sup}, {rows: [{item: item, quantity: "2.5", price: "4.00"}]})
assert.ok(documents.Receipt.post(doc), "post")
assert.equal(registers.Stock.balance({item: item}).quantity, "2.500", "qoldiq")
assert.equal(registers.Stock.balance({item: item}).quantity, 2.5, "son bilan")
rows := query("SELECT COUNT(*) AS n FROM Catalog.Items AS i")
assert.equal(rows[0].n, 1, "so'rov")
assert.equal(len(documents.Receipt.list()), 1, "ro'yxat")
assert.fails(documents.Receipt.post("00000000-0000-0000-0000-000000000000"), "", "mavjud bo'lmagan hujjat")
`,
		"b_isolated": `
// Oldingi testning ma'lumoti bu yerda yo'q (har test - yangi baza).
assert.equal(len(catalogs.Items.list()), 0, "toza baza")
assert.equal(1, 2, "ataylab xato")
assert.fails(catalogs.Items.list(), "", "xato kutilgan, lekin yo'q")
assert.role_can("NoSuchRole", "documents", "Sale", "post")
`,
		"c_broken": `x := undefined_name + 1`,
		"d_roles": `
assert.role_can("Storekeeper", "catalogs", "Items", "read")
users.add("keeper", ["Storekeeper"])
login("keeper")
assert.ok(catalogs.Items.list(), "o'qiydi")
logout()
assert.ok(catalogs.Units.create({title: "kg"}), "admin yozadi")
// Qator cheklovi (RLS): hududiy sotuvçi faqat öz xaridorining sotuvlarini köradi.
unit := catalogs.Units.create({title: "pcs"})
item := catalogs.Items.create({title: "Tea", unit: unit, price: "10.00"})
a := catalogs.Counterparties.create({title: "A", tin: "1"})
b := catalogs.Counterparties.create({title: "B", tin: "2"})
sa := documents.Sale.create({customer: a}, {rows: [{item: item, quantity: "1", price: "10.00"}]})
documents.Sale.create({customer: b}, {rows: [{item: item, quantity: "1", price: "10.00"}]})
users.add("reg", ["RegionalSeller"], {customer: a})
login("reg")
list := documents.Sale.list()
assert.equal(len(list), 1, "faqat öz xaridori")
assert.equal(list[0].id, sa, "aynan A sotuvi")
assert.fails(documents.Sale.create({customer: b}, {rows: [{item: item, quantity: "1", price: "10.00"}]}), "", "begona xaridorga yozolmaydi")
logout()
assert.equal(len(documents.Sale.list()), 2, "admin hammasini köradi")
`,
	})
	results, err := Run(context.Background(), Options{SchemaDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 4 {
		t.Fatalf("natijalar: %d", len(results))
	}
	byName := map[string]Result{}
	for _, r := range results {
		byName[r.Name] = r
	}
	if r := byName["a_receipt"]; !r.Passed() || len(r.Checks) != 7 {
		t.Fatalf("a_receipt: %+v", r)
	}
	b := byName["b_isolated"]
	if b.Passed() || len(b.Checks) != 4 || !b.Checks[0].OK || b.Checks[1].OK || b.Checks[2].OK || b.Checks[3].OK {
		t.Fatalf("b_isolated: %+v", b)
	}
	if !strings.Contains(b.Checks[1].Message, `kutilgan 2, olingan 1`) || !strings.Contains(b.Checks[3].Message, "NoSuchRole") {
		t.Fatalf("xabarlar: %+v", b.Checks)
	}
	if c := byName["c_broken"]; c.Passed() || !strings.Contains(c.Error, "undefined_name") {
		t.Fatalf("c_broken: %+v", c)
	}
	if d := byName["d_roles"]; !d.Passed() || len(d.Checks) != 7 {
		t.Fatalf("d_roles: %+v", d)
	}

	// Filtr.
	only, err := Run(context.Background(), Options{SchemaDir: dir, Run: regexp.MustCompile("^d_")})
	if err != nil || len(only) != 1 || only[0].Name != "d_roles" {
		t.Fatalf("filtr: %v %+v", err, only)
	}
	if _, err := Run(context.Background(), Options{SchemaDir: dir, Run: regexp.MustCompile("zzz")}); err == nil {
		t.Fatal("mos test yo'q - xato kutilgan")
	}

	// Hisobot ko'rinishlari.
	var buf bytes.Buffer
	if err := Write(&buf, "pretty", results); err != nil || !strings.Contains(buf.String(), "Jami: 4 test (2 xato)") {
		t.Fatalf("pretty: %v\n%s", err, buf.String())
	}
	buf.Reset()
	_ = Write(&buf, "tap", results)
	if !strings.HasPrefix(buf.String(), "TAP version 13\n1..19\n") || !strings.Contains(buf.String(), "not ok") {
		t.Fatalf("tap:\n%s", buf.String())
	}
	buf.Reset()
	_ = Write(&buf, "junit", results)
	var js junitSuites
	if err := xml.Unmarshal(buf.Bytes(), &js); err != nil || js.Tests != 19 || js.Failures != 4 || len(js.Suites) != 4 {
		t.Fatalf("junit: %v %+v", err, js)
	}
	if err := Write(&buf, "html", results); err == nil {
		t.Fatal("noma'lum ko'rinish qabul qilindi")
	}
}

// Testlar papkasi yo'q - aniq xato.
func TestRun_NoTests(t *testing.T) {
	dir := copySchema(t, nil)
	if _, err := Run(context.Background(), Options{SchemaDir: dir}); err == nil || !strings.Contains(err.Error(), "testlar topilmadi") {
		t.Fatalf("xato: %v", err)
	}
}

// Savdo konfiguratsiyasining o'z testlari (configs/savdo/tests) doim o'tishi kerak.
func TestSavdoConfigTests(t *testing.T) {
	results, err := Run(context.Background(), Options{SchemaDir: filepath.Join("..", "..", "configs", "savdo")})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	_ = Write(&buf, "pretty", results)
	for _, r := range results {
		if !r.Passed() {
			t.Fatalf("Savdo testi o'tmadi:\n%s", buf.String())
		}
	}
	if len(results) < 2 {
		t.Fatalf("Savdo testlari: %d", len(results))
	}
}

// Kassa paketi (packages/kassa, packages/fiscal) eng kiçik dasturda (examples/kassa-mini) - paket boşqa
// konfiguratsiyada ham işlaşi (şartnoma yetarli) tekşiriladi.
func TestKassaMiniConfigTests(t *testing.T) {
	results, err := Run(context.Background(), Options{SchemaDir: filepath.Join("..", "..", "examples", "kassa-mini")})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	_ = Write(&buf, "pretty", results)
	for _, r := range results {
		if !r.Passed() {
			t.Fatalf("kassa-mini testi o'tmadi:\n%s", buf.String())
		}
	}
	if len(results) < 1 {
		t.Fatalf("kassa-mini testlari: %d", len(results))
	}
}

// Naşr qatlami (-overlay): sxema qatlam bilan yuklanadi, asos va qatlam testlari birga bajariladi;
// qatlamsiz işga tuşirişda qatlam maydoni yöq.
func TestRun_Overlay(t *testing.T) {
	base := copySchema(t, map[string]string{"a_base": `assert.ok(catalogs.Units.create({title: "pcs"}), "asos")`})
	layer := t.TempDir()
	for name, src := range map[string]string{
		"catalogs/grades.yaml": "kind: catalog\nname: Grades\nattributes:\n  - {name: title, type: string, length: 50}\n",
		"tests/b_layer.tengo":  `assert.ok(catalogs.Grades.create({title: "Oliy"}), "qatlam maʼlumotnomasi")`,
	} {
		p := filepath.Join(layer, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Run(context.Background(), Options{SchemaDir: base, Overlays: []string{layer}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || res[0].Name != "a_base" || res[1].Name != "b_layer" {
		t.Fatalf("asos va qatlam testlari kutilgan: %+v", res)
	}
	for _, r := range res {
		if !r.Passed() {
			t.Errorf("%s ötmadi: %+v", r.Name, r)
		}
	}
	if res, err = Run(context.Background(), Options{SchemaDir: base}); err != nil || len(res) != 1 {
		t.Fatalf("qatlamsiz faqat asos testi kutilgan: %v %+v", err, res)
	}
}
