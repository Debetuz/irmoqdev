package conftest

import (
	"context"
	"strings"
	"testing"
)

// O149: testga özini öz içiga olgan qiymat berilsa, test qatori bilan yiqiladi, `irmoq test` dasturi yopilmaydi.
func TestRun_SelfReference(t *testing.T) {
	head := "a := {n: 1}\na.x = a\n"
	dir := copySchema(t, map[string]string{
		"a_equal":  head + `assert.equal(a, {n: 1}, "teng")`,
		"b_create": head + `catalogs.Items.create({title: "Tea", price: a})`,
		"c_query":  head + `query("SELECT 1", {p: a})`,
		"d_ok":     head + `assert.equal(a.x.n, 1, "öqiladi")`,
	})
	results, err := Run(context.Background(), Options{SchemaDir: dir})
	if err != nil || len(results) != 4 {
		t.Fatalf("%v %+v", err, results)
	}
	for _, r := range results[:3] {
		if !strings.Contains(r.Error, "özini öz içiga olgan") || !strings.Contains(r.Error, ":3:") {
			t.Errorf("%s: %q", r.Name, r.Error)
		}
	}
	if r := results[3]; r.Error != "" || !r.Checks[0].OK {
		t.Errorf("%+v", r)
	}
}
