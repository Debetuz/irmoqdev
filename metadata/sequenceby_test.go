package metadata

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// `sequence_by` (0.59): ketma-ketlik ölçov böyiça. Notögri eʼlon jimgina yaroqsiz natija bermasin - sxema xatosi.
func TestRegisterSequenceBy(t *testing.T) {
	load := func(tail string) (*SchemaRegistry, error) {
		return LoadFS(fstest.MapFS{"registers/b.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: B\ntype: balance\ndimensions:\n" +
			"  - {name: wh, type: string, length: 9}\n  - {name: item, type: string, length: 9}\n  - {name: at, type: timestamp}\n  - {name: src, type: ref, ref: \"Document.*\", optional: true}\n" +
			"lock_order: [wh, item, at, src]\nresources:\n  - {name: q, type: decimal, precision: 18, scale: 3}\n" + tail)}}, ".")
	}
	reg, err := load("lock_by: [wh, item]\nsequence_by: [wh]\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := reg.Registers["B"].SequenceDims(map[string]any{"wh": "a", "item": "x"}); len(got) != 1 || got["wh"] != "a" {
		t.Errorf("guruh = %v", got)
	}
	if got := reg.Registers["B"].SequenceDims(map[string]any{"wh": nil}); got["wh"] != nil || len(got) != 1 {
		t.Errorf("böş ölçov = %v", got)
	}
	if _, err := load("sequence: true\nsequence_by: [wh, item]\n"); err != nil { // lock_by siz: hamma ölçov
		t.Error(err)
	}
	for tail, want := range map[string]string{
		"lock_by: [item]\nsequence_by: [wh]\n":                "lock_by",
		"lock_by: [wh]\nsequence_by: [no]\n":                  "no",
		"lock_by: [wh, item]\nsequence_by: [wh, wh]\n":        "takror",
		"sequence_by: [wh]\n":                                 "sequence",
		"lock_by: [wh]\nsequence: false\nsequence_by: [wh]\n": "sequence",
		"sequence: true\nsequence_by: [at]\n":                 "at",
		"sequence: true\nsequence_by: [src]\n":                "src",
	} {
		if _, err := load(tail); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, kutilgan %q", tail, err, want)
		}
	}
}

// Hujjat turi qaysi registrni butunligiça öqiydi: bunday hujjat guruhga ajratilmaydi.
func TestSequenceScopes(t *testing.T) {
	const cash = "\nmovements.Cash.add({movement_kind: \"receipt\", box: \"a\", amount: decimal(\"1\")})"
	for _, c := range []struct{ name, extra, script, want string }{
		{"faqat öz guruhi", "post_registers: [Batches]\n", "x := balances.Batches.list({wh: \"a\", item: \"b\"})", ""},
		{"guruhga yozadi, sörov bilan hammasini öqiydi", "post_registers: [Batches]\n", "x := query.run(`SELECT b.q AS q FROM register.batches AS b`, {})", "Batches"},
		{"yozmaydi, lekin öqiydi", "post_registers: [Cash]\n", "x := balances.Batches.list({wh: \"a\", item: \"b\"})" + cash, "Batches"},
		{"provodka qoldiği", "post_registers: [Batches]\n", "x := ledger_balances", "*"},
		{"registr nomi özgaruvçida", "post_registers: [Batches]\n", "n := \"Batches\"\nx := balances[n].get({})", "*"},
		{"davr yopadi", "closes_period: true\npost_registers: [Cash]\n", cash, "*"},
		{"qölda: ha", "sequence: true\npost_registers: [Cash]\n", cash, "*"},
		// LastCost ni navbatdagi boşqa hujjat (Writer) yozadi: natija şu orqali ötadi.
		{"boşqa hujjat yozgan maʼlumot registri", "post_registers: [Batches]\n", "x := query.slice_last(\"InfoRegister.LastCost\", {}, period)", "InfoRegister.LastCost"},
		{"heç kim yozmaydigan maʼlumot registri", "post_registers: [Batches]\n", "x := query.slice_last(\"InfoRegister.Prices\", {}, period)", ""},
		{"boşqa hujjat yozgan oddiy registr, sörov", "post_registers: [Batches]\n", "x := query.run(`SELECT b.amount AS q FROM Register.Cash AS b`, {})", "Cash"},
		{"oddiy registr qoldiği", "post_registers: [Batches, Cash]\n", "x := balances.Cash.get({box: \"a\"})" + cash, ""},
	} {
		f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
		fs := fstest.MapFS{
			"registers/batches.yaml":            f("kind: register\nname: Batches\ntype: balance\ndimensions:\n  - {name: wh, type: string, length: 9}\n  - {name: item, type: string, length: 9}\nlock_order: [wh, item]\nlock_by: [wh, item]\nsequence_by: [wh]\nresources:\n  - {name: q, type: decimal, precision: 18, scale: 3}\n"),
			"registers/cash.yaml":               f("kind: register\nname: Cash\ntype: balance\ndimensions:\n  - {name: box, type: string, length: 9}\nlock_order: [box]\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n"),
			"information_registers/last.yaml":   f("kind: information_register\nname: LastCost\nrecorder: true\nperiodic: true\ndimensions:\n  - {name: item, type: string, length: 9}\nfields:\n  - {name: cost, type: decimal, precision: 18, scale: 2}\n"),
			"information_registers/prices.yaml": f("kind: information_register\nname: Prices\nperiodic: true\ndimensions:\n  - {name: item, type: string, length: 9}\nfields:\n  - {name: cost, type: decimal, precision: 18, scale: 2}\n"),
			"documents/writer.yaml":             f("kind: document\nname: Writer\nheader:\n  - {name: note, type: string, length: 9}\npost_registers: [Batches, Cash]\npost_info_registers: [LastCost]\nscript_inline: |\n  x := 1\n"),
			"documents/d.yaml":                  f("kind: document\nname: D\nheader:\n  - {name: note, type: string, length: 9}\n" + c.extra + "script_inline: |\n  " + strings.ReplaceAll(c.script, "\n", "\n  ") + "\n"),
		}
		reg, err := LoadFS(fs, ".")
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		scopes := reg.SequenceScopes()
		got := strings.Join(slices.Sorted(maps.Keys(scopes["D"].Regs)), ",")
		if scopes["D"].All {
			got = "*"
		}
		if got != c.want {
			t.Errorf("%s: %q, kutilgan %q", c.name, got, c.want)
		}
		if w := scopes["Writer"]; strings.HasPrefix(c.want, "InfoRegister.") && !w.Regs[c.want] {
			t.Errorf("%s: yozuvçi ham boğlanişi kerak: %v", c.name, w)
		}
		reg.Registers["Batches"].SequenceBy = nil
		if reg.SequenceScopes() != nil {
			t.Errorf("%s: sequence_by yöq bölsa guruhlaş ham yöq", c.name)
		}
	}
}
