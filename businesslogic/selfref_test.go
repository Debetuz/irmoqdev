package businesslogic

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

const selfRefVars = "a := {n: 1}\na.x = a\nl := [1]\nl[0] = l\np := {id: 1, name: \"b\", kids: []}\nk := {id: 2, name: \"a\", parent: p}\np.kids = append(p.kids, k)\n"

// O149: özini öz içiga olgan qiymat matnga ögirilsa yoki Go'ga berilsa, qatori bilan xato çiqadi. Ilgari stek tölib, butun
// dastur yopilardi: şu test yiqilmaydi, test dasturining özi töxtaydi.
func TestScript_SelfReference(t *testing.T) {
	reg := &metadata.SchemaRegistry{Modules: map[string]string{"m": "export {text: func(v) { return string(v) }, sum: func(v) { return \"v: \" + v }}"}}
	for _, expr := range []string{
		`string(a)`, `string(l)`, `string([{q: a}])`, `string(error(a))`, `string(p)`, `string(k)`, `string(immutable(a))`,
		`format("%v", a)`, `format("%v %s", decimal("1"), l)`, `copy(a)`, `copy(k)`, `"a: " + a`, `"a: " + 1 + " " + l`, `string(1) + a`, `("a" + "b") + k.parent`,
		`import("json").encode(a)`, `import("json").encode({rows: p.kids})`, `import("text").contains(a, "x")`, `import("text").re_compile("x").match(a)`,
		`import("irmoq").reject(a)`, `index_by([{k: a}], "k")`, `group_sum([{k: a, v: 1}], "k", "v")`, `value_table(["k", "v"]).add({k: a}).k == 1 || string(a)`,
		`import("m").text(a)`, `import("m").sum(l)`, `log(a)`, `user_message(a)`, `log("x", p)`, `query.run("SELECT 1", {p: a})`,
	} {
		_, err := RunProcessor(reg, ProcessorContext{Processor: &metadata.ProcessorDef{Name: "P", TengoScript: selfRefVars + "v := " + expr}, Query: func(string, map[string]interface{}) ([]QueryRow, error) { return nil, nil }})
		if err == nil || !strings.Contains(err.Error(), "özini öz içiga olgan") || !strings.Contains(err.Error(), "(main):8:") {
			t.Errorf("%s: %v", expr, err)
		}
	}
	// Funksiya qiymat bölib berilsa ham, nomi band bölsa - tegilmaydi.
	if _, err := safeRun(reg, selfRefVars+"f := string\nv := f(a)"); err == nil || !strings.Contains(err.Error(), "özini öz içiga olgan") {
		t.Errorf("f := string: %v", err)
	}
	if _, err := safeRun(reg, selfRefVars+"g := func(copy) { return copy.n }\nreject(string(g(a)))"); err == nil || !strings.Contains(err.Error(), "rad etdi: 1\n") {
		t.Errorf("öz nomi: %v", err)
	}
}

// Ota havolasi bor daraxt bilan işlaş mumkin, oddiy qiymatlar esa avvalgidek.
func TestScript_SelfReferenceAllowed(t *testing.T) {
	for expr, want := range map[string]string{
		`k.parent.name`: "b", `p.kids[0].parent.kids[0].name`: "a", `len(a)`: "2", `is_filled(a)`: "true", `is_undefined(a.y)`: "true",
		`sort_by([p, k], "name")[0].id`: "2", `find_rows([p, k], {id: 2})[0].name`: "a", `index_by([p, k], "id")["2"].name`: "a", `group_sum([p, k], "name", "id")[0].id`: "1",
		`value_table(["id", "node"]).add({id: 7, node: p}).id`: "7", `calc_formula("id * 2", k)`: "4", `append([], a)[0].n`: "1",
		// Bir qiymat ikki joyda turgani aylana emas.
		`string([[1, 2], [1, 2]])`: "[[1, 2], [1, 2]]", `string(append([l2, l2], l2))`: "[[3], [3], [3]]", `string(copy(l2))`: "[3]", `"n: " + l2 + "."`: "n: [3].",
		`string(deep)`: strings.Repeat("[", 40) + "[3]" + strings.Repeat("]", 40), `import("json").encode([l2, l2])`: "[[3],[3]]",
		`"a" + 1 + 2`: "a12", `1 + 2`: "3", `[1] + [2] == [1, 2]`: "true",
	} {
		_, err := safeRun(&metadata.SchemaRegistry{}, selfRefVars+"l2 := [3]\ndeep := l2\nfor i := 0; i < 40; i++ { deep = [deep] }\nx := "+expr+"\nreject(string(x))")
		if err == nil || !strings.Contains(err.Error(), "rad etdi: "+want+"\n") {
			t.Errorf("%s: %v, kutilgan %q", expr, err, want)
		}
	}
}

// Hamma tayyor funksiya va modul: aylana qiymat qaysi argumentda kelsa ham dastur yopilmaydi.
func TestScript_SelfReferenceEveryFunction(t *testing.T) {
	var names []string
	for n := range stdlibFuncs() {
		names = append(names, n, `import("irmoq").`+n)
	}
	for mod, attrs := range map[string][]string{"text": nil, "json": {"encode", "decode"}, "irmoq": {"decimal", "reject", "allocate"}} {
		for n := range tengoModules[mod] {
			attrs = append(attrs, n)
		}
		for _, n := range attrs {
			names = append(names, fmt.Sprintf("import(%q).%s", mod, n))
		}
	}
	for _, n := range []string{"append", "bool", "bytes", "char", "copy", "decimal", "error", "float", "format", "int", "is_map", "len", "string", "time", "type_name"} {
		names = append(names, n)
	}
	for _, n := range names {
		for _, args := range []string{"a", "l", "a, a", "[p, k], a", `[p, k], "parent"`, `[p, k], "parent", "id"`, `"a", a`, `"x", a`, "a, a, a", `"a", "a", a`, "a, a, a, a"} {
			_, _ = safeRun(&metadata.SchemaRegistry{}, selfRefVars+"v := "+n+"("+args+")")
		}
	}
	if len(names) < 100 {
		t.Errorf("funksiyalar röyxati qisqa: %d", len(names))
	}
}

// Har tur skript: nomlar orqali çaqiriladigan funksiyalar ham himoyalangan.
func TestScript_SelfReferenceInEveryContext(t *testing.T) {
	reg := testRegistry(t)
	check := func(what string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "özini öz içiga olgan") {
			t.Errorf("%s: %v", what, err)
		}
	}
	_, err := Run(reg, selfRefVars+"notify(\"ali\", a)", ScriptContext{})
	check("ötkaziş", err)
	for name := range reg.Registers {
		_, err = Run(reg, selfRefVars+"movements."+name+".add(a)", ScriptContext{})
		check("movements."+name, err)
	}
	for name := range reg.Catalogs {
		_, err = safeRun(reg, selfRefVars+"catalogs."+name+".add(a)")
		check("catalogs."+name, err)
	}
	for name, d := range reg.Documents {
		_, err = RunFill(reg, selfRefVars+"fill.header.set(a)", FillContext{Target: d})
		check("fill "+name, err)
		_, err = RunOnChange(reg, selfRefVars+"set_header(a)", OnChangeContext{Target: d})
		check("on_change "+name, err)
	}
	_, err = RunHTTPService(reg, HTTPServiceContext{Service: &metadata.HTTPServiceDef{Name: "S"}, Handler: &metadata.HTTPHandlerDef{TengoScript: selfRefVars + "respond(200, a)"}})
	check("http", err)
	for _, src := range []string{`migrate.fill_null("Catalog.X", "y", a)`, `import("fmt").println(a)`, `v := string(a)`, `reject(a)`} {
		check("migratsiya "+src, RunMigration(context.Background(), reg, selfRefVars+src, MigrationCallbacks{FillNull: func(string, string, interface{}) (int64, error) { return 0, nil }}))
	}
}
