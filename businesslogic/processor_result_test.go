package businesslogic

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Ishlovning natija jadvali (2026-12-08): result.add, selected, preview.

func processorResultSchema(t *testing.T, script string) (*metadata.SchemaRegistry, *metadata.ProcessorDef) {
	t.Helper()
	p := "kind: processor\nname: P\nresult:\n  - {name: title, type: string, length: 30}\n  - {name: amount, type: decimal, precision: 15, scale: 2}\n" +
		"script_inline: |\n" + indentScript(script)
	reg, err := metadata.LoadFS(fstest.MapFS{"p.yaml": &fstest.MapFile{Data: []byte(p)}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	pd, _ := reg.Processor("P")
	return reg, pd
}

func TestRunProcessor_ResultRows(t *testing.T) {
	script := `result.add("a", {title: "A", amount: "10.5"})
result.add("b", {title: "B"}, {status: "exists", note: "bor"})
result.add(3, {title: "C"}, {status: "attention"})
result.add("e", {title: "E"}, {status: "error", mark: true})
result.add("m", {title: "M"}, {status: "exists", mark: true})
for k in ["a", "b", "3", "e", "m", "yoq"] {
    if selected(k) { log("sel " + k) }
}
if preview { log("preview") }`
	reg, p := processorResultSchema(t, script)

	res, err := RunProcessor(reg, ProcessorContext{Processor: p, Preview: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 5 || strings.Join(res.Log, ",") != "preview" {
		t.Fatalf("preview: rows %+v log %v", res.Rows, res.Log)
	}
	marks := map[string]bool{"a": true, "b": false, "3": true, "e": false, "m": true}
	for _, r := range res.Rows {
		if r.Mark != marks[r.Key] {
			t.Errorf("%s: mark %v", r.Key, r.Mark)
		}
	}
	if a := res.Rows[0]; a.Status != "new" || a.Fields["amount"] != "10.50" {
		t.Errorf("a: %+v", a)
	}
	if b := res.Rows[1]; b.Status != "exists" || b.Note != "bor" {
		t.Errorf("b: %+v", b)
	}

	// Bajarish: xato qator belgilangan bo'lsa ham selected false; mavjud bo'lmagan kalit - false.
	res, err = RunProcessor(reg, ProcessorContext{Processor: p, Selected: map[string]bool{"a": true, "3": true, "e": true}})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(res.Log, ","); got != "sel a,sel 3" {
		t.Errorf("selected log: %q", got)
	}
}

func TestRunProcessor_ResultErrors(t *testing.T) {
	for script, want := range map[string]string{
		`result.add("a", {title: "A"}); result.add("a", {title: "B"})`: "takrorlangan",
		`result.add("", {title: "A"})`:                                 "kalit bo'sh",
		`result.add("a", {nomi: "A"})`:                                 `"nomi" ustuni yo'q`,
		`result.add("a", {title: "A"}, {status: "ok"})`:                "status",
		`result.add("a", {title: "A"}, {rang: "red"})`:                 "noma'lum kalit",
		`result.add("a", {amount: 1.5})`:                               "amount",
		`result.add("a")`:                                              "2 yoki 3",
		`selected()`:                                                   "1 ta argument",
	} {
		reg, p := processorResultSchema(t, script)
		if _, err := RunProcessor(reg, ProcessorContext{Processor: p, Preview: true}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %q kutilgan, olingani %v", script, want, err)
		}
	}
}

// result: e'lon qilinmagan ishlovda `result` nomi bo'sh - eski skriptlar o'z o'zgaruvchisini ishlata oladi.
func TestRunProcessor_ResultNameFreeWithoutTable(t *testing.T) {
	reg, p := processorDocSchema(t, `result := 5
log(result)`)
	res, err := RunProcessor(reg, ProcessorContext{Processor: p})
	if err != nil || len(res.Log) != 1 || res.Log[0] != "5" || res.Rows != nil {
		t.Fatalf("%v %+v", err, res)
	}
}
