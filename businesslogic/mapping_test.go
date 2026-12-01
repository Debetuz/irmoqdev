package businesslogic

import (
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

func mappingSchema(t *testing.T, script string) *metadata.ChartOfAccountsMappingDef {
	t.Helper()
	body := "kind: chart_of_accounts_mapping\nname: M\nsource_chart: A\ntarget_chart: B\nentries:\n  - source: [a1]\n    target: b1\n"
	if script != "" {
		body += "    script_inline: |\n"
		for _, l := range splitLines(script) {
			body += "      " + l + "\n"
		}
	}
	body += "  - source: [a2]\n    target: b2\n"
	reg, err := metadata.LoadFS(fstest.MapFS{
		"a.yaml": &fstest.MapFile{Data: []byte("kind: chart_of_accounts\nname: A\naccounts:\n  - {name: a1, code: \"1\", title: x}\n  - {name: a2, code: \"2\", title: y}\n")},
		"b.yaml": &fstest.MapFile{Data: []byte("kind: chart_of_accounts\nname: B\naccounts:\n  - {name: b1, code: \"10\", title: x}\n  - {name: b2, code: \"20\", title: y}\n  - {name: b3, code: \"30\", title: z}\n")},
		"m.yaml": &fstest.MapFile{Data: []byte(body)},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	m, _ := reg.ChartOfAccountsMapping("M")
	return m
}

func splitLines(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == '\n' {
			out = append(out, cur)
			cur = ""
			continue
		}
		cur += string(r)
	}
	return append(out, cur)
}

func TestTranslateEntry_Default(t *testing.T) {
	m := mappingSchema(t, "")
	out, err := TranslateEntry(m, TranslateInput{Debit: "a1", Credit: "a2", Resources: map[string]string{"amount": "10.50"}})
	if err != nil || len(out) != 1 || out[0].Debit != "b1" || out[0].Credit != "b2" || out[0].Resources["amount"] != "10.50" || out[0].FromScript {
		t.Fatalf("%+v %v", out, err)
	}
	if _, err := TranslateEntry(m, TranslateInput{Debit: "zzz", Credit: "a2"}); err == nil {
		t.Error("mapping'da yo'q hisob rad etilishi kerak")
	}
}

func TestTranslateEntry_ScriptSplit(t *testing.T) {
	// 60/40 bo'lish: bitta provodka ikkiga; ikkinchisi b3 hisobiga.
	m := mappingSchema(t, `a := entry.amount * decimal("0.6")
emit({amount: a})
emit({credit: "b3", amount: entry.amount - a})`)
	out, err := TranslateEntry(m, TranslateInput{Debit: "a1", Credit: "a2", Resources: map[string]string{"amount": "100"}})
	if err != nil || len(out) != 2 {
		t.Fatalf("%+v %v", out, err)
	}
	if out[0].Resources["amount"] != "60" || out[0].Credit != "b2" || out[1].Resources["amount"] != "40" || out[1].Credit != "b3" || !out[1].FromScript {
		t.Errorf("%+v", out)
	}
}

func TestTranslateEntry_ScriptErrors(t *testing.T) {
	for name, script := range map[string]string{
		"noma'lum nishon hisob": `emit({debit: "yoq"})`,
		"noma'lum maydon":       `emit({zzz: 1})`,
		"float":                 `emit({amount: 1.5})`,
		"reject":                `reject("mumkin emas")`,
	} {
		m := mappingSchema(t, script)
		if _, err := TranslateEntry(m, TranslateInput{Debit: "a1", Credit: "a2", Resources: map[string]string{"amount": "1"}}); err == nil {
			t.Errorf("%s: xato kutilgandi", name)
		}
	}
}

// O5 (2026-12-01): mapping skripti sxemaning umumiy modullarini ko'radi (TranslateEntryWith).
func TestTranslateEntryWith_Modules(t *testing.T) {
	m := mappingSchema(t, `sp := import("split")
emit({amount: sp.part(entry.amount, decimal("0.5"))})`)
	reg := &metadata.SchemaRegistry{Modules: map[string]string{"split": `export { part: func(x, k) { return x * k } }`}}
	out, err := TranslateEntryWith(reg, m, TranslateInput{Debit: "a1", Credit: "a2", Resources: map[string]string{"amount": "10"}})
	if err != nil || len(out) != 1 || out[0].Resources["amount"] != "5" {
		t.Fatalf("%+v %v", out, err)
	}
	if _, err := TranslateEntry(m, TranslateInput{Debit: "a1", Credit: "a2", Resources: map[string]string{"amount": "10"}}); err == nil {
		t.Error("modulsiz import xato bermadi")
	}
}
