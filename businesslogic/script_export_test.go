package businesslogic

import "testing"

// MarkCallLines faqat platformaning `assert` iga tegadi (2026-12-28, Codex topilmasi): avval funksiya parametri yoki mahalliy
// özgaruvçi ham almaştirilib, skript boşqa obyektga murojaat qilardi.
func TestMarkCallLines_Scope(t *testing.T) {
	for name, c := range map[string][2]string{
		"oddiy":                 {"assert.ok(1)\nassert[\"ok\"](2)", "at(1).ok(1)\nat(2)[\"ok\"](2)"},
		"funksiya içida":        {"f := func(x) { assert.ok(x) }", "f := func(x) { at(1).ok(x) }"},
		"parametr":              {"f := func(assert) { return assert.x }\nassert.ok(f({x: 1}))", "f := func(assert) { return assert.x }\nat(2).ok(f({x: 1}))"},
		"köp parametr":          {"f := func(a, ...assert) { return assert[0] }", "f := func(a, ...assert) { return assert[0] }"},
		"iç funksiya":           {"f := func(assert) { return func() { return assert.x } }", "f := func(assert) { return func() { return assert.x } }"},
		"mahalliy":              {"f := func() {\nassert.ok(1)\nassert := {x: 1}\nreturn assert.x\n}\nassert.ok(2)", "f := func() {\nat(2).ok(1)\nassert := {x: 1}\nreturn assert.x\n}\nat(6).ok(2)"},
		"özidan olingan":        {"f := func() { assert := assert.ok; assert.x() }", "f := func() { assert := at(1).ok; assert.x() }"},
		"özini çaqiruvçi":       {"f := func() { assert := func() { return assert.x } }", "f := func() { assert := func() { return assert.x } }"},
		"if boşi":               {"if assert := g(); assert.x { assert.y() } else { assert.z() }\nassert.ok(1)", "if assert := g(); assert.x { assert.y() } else { assert.z() }\nat(2).ok(1)"},
		"if içi":                {"if a { assert := g(); assert.x() } else { assert.ok(1) }", "if a { assert := g(); assert.x() } else { at(1).ok(1) }"},
		"for in":                {"for assert in assert.list { assert.x() }\nfor k, assert in m { assert.x() }\nassert.ok(1)", "for assert in at(1).list { assert.x() }\nfor k, assert in m { assert.x() }\nat(3).ok(1)"},
		"for":                   {"for assert := a; assert.x; assert = assert.next { assert.y() }\nassert.ok(1)", "for assert := a; assert.x; assert = assert.next { assert.y() }\nat(2).ok(1)"},
		"mahalliyga qiymat":     {"f := func(assert) { assert = 1; assert.x = 2 }\nassert.ok(1)", "f := func(assert) { assert = 1; assert.x = 2 }\nat(2).ok(1)"},
		"maydon va kalit nomi":  {"m := {assert: 1}\nm.assert.x()\nm[assert.k] = 1", "m := {assert: 1}\nm.assert.x()\nm[at(3).k] = 1"},
		"umumiysi almaştirilsa": {"assert.ok(1)\nassert = {x: 1}\nassert.x()", "assert.ok(1)\nassert = {x: 1}\nassert.x()"},
		"umumiysiga yoziş":      {"assert.x = assert.y", "assert.x = at(1).y"},
		"xato matn":             {"assert.ok(", "assert.ok("},
	} {
		if got := MarkCallLines(c[0], "assert", "at"); got != c[1] {
			t.Errorf("%s:\n%s\nkutilgan:\n%s", name, got, c[1])
		}
	}
}
