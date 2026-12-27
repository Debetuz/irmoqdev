package conftest

import (
	"context"
	"testing"
)

// assert.ok mantiqiy `false` da yiqiladi; is_true / is_false - `true` / `false` ning yoziladigan nomlari
// (Tengo'da ular kalit söz). 2026-12-27 sinovi: `assert.ok(len(x) == 3, ...)` heç qaçon yiqilmas edi.
func TestAssertOkAndBoolNames(t *testing.T) {
	dir := copySchema(t, map[string]string{"asserts": `
assert.ok(1 == 2, "false - yiqiladi")
assert.ok(1 == 1, "true - ötadi")
assert.ok(undefined, "qiymatsiz natija - ötadi")
assert.ok(error("x"), "xato - yiqiladi")
assert.is_true(2 > 1, "is_true ötadi")
assert.is_true(2 < 1, "is_true yiqiladi")
assert.is_false(2 < 1, "is_false ötadi")
assert.is_false(2 > 1, "is_false yiqiladi")
`})
	results, err := Run(context.Background(), Options{SchemaDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Error != "" {
		t.Fatalf("natija: %+v", results)
	}
	want := []bool{false, true, true, false, true, false, true, false}
	checks := results[0].Checks
	if len(checks) != len(want) {
		t.Fatalf("tekşiruvlar soni %d, kutilgan %d: %+v", len(checks), len(want), checks)
	}
	for i, c := range checks {
		if c.OK != want[i] {
			t.Errorf("%d-tekşiruv (%s): OK=%v, kutilgan %v", i+1, c.Name, c.OK, want[i])
		}
	}
}
