package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Hujjat qayta ötkaziş navbatiga kiradimi (0.59, DocumentDef.OrderDependent). Şubha bölsa - kiradi.
func TestDocumentOrderDependent(t *testing.T) {
	base := func() fstest.MapFS {
		f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
		return fstest.MapFS{
			"registers/batches.yaml": f("kind: register\nname: Batches\ntype: balance\ndimensions:\n  - {name: item, type: string, length: 9}\n  - {name: batch, type: string, length: 9}\nlock_order: [item, batch]\nlock_by: [item]\nresources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3}\n"),
			"registers/cash.yaml":    f("kind: register\nname: Cash\ntype: balance\ndimensions:\n  - {name: box, type: string, length: 9}\nlock_order: [box]\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n"),
			"modules/fifo.tengo":     f("export {take: func(balances) { return balances.Batches.list({}) }}\n"),
			"modules/deep.tengo":     f("fifo := import(\"fifo\")\nexport {take: fifo.take}\n"),
			"modules/cash.tengo":     f("export {left: func(balances) { return balances.Cash.get({box: \"a\"}) }}\n"),
			"modules/any.tengo":      f("export {left: func(b, n) { return b[n].get({box: \"a\"}) }}\n"),
		}
	}
	doc := func(extra, regs, script string) string {
		s := "kind: document\nname: D\n" + extra + "header:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\npost_registers: [" + regs + "]\n"
		if script != "" {
			s += "script_inline: |\n  " + strings.ReplaceAll(script, "\n", "\n  ") + "\n"
		}
		return s
	}
	const cash = `movements.Cash.add({movement_kind: "receipt", box: "a", amount: decimal(header.amount)})`
	for _, c := range []struct {
		name, yaml string
		want       bool
	}{
		{"partiyaga yozadi", doc("", "Batches, Cash", cash), true},
		{"faqat kassa", doc("", "Cash", cash), false},
		{"kassa qoldig'ini öqiydi", doc("", "Cash", "x := balances.Cash.get({box: \"a\"})\n"+cash), false},
		{"kassa moduli", doc("", "Cash", "m := import(\"cash\")\nx := m.left(balances)\n"+cash), false},
		{"partiyani öqiydi", doc("", "Cash", "x := balances.Batches.list({})\n"+cash), true},
		{"partiyani modul orqali öqiydi", doc("", "Cash", "m := import(\"deep\")\nx := m.take(balances)\n"+cash), true},
		{"registr nomi özgaruvçida", doc("", "Cash", "n := \"Cash\"\nx := balances[n].get({box: \"a\"})\n"+cash), true},
		{"registr nomi modulga beriladi", doc("", "Cash", "m := import(\"any\")\nx := m.left(balances, \"Cash\")\n"+cash), true},
		{"provodka qoldig'ini öqiydi", doc("", "Cash", "x := ledger_balances\n"+cash), true},
		{"sörov: maʼlumotnoma", doc("", "Cash", "x := query.run(`SELECT a.id AS id FROM Catalog.Items AS a`, {})\ny := query.get(\"Catalog.Items\", \"1\")\n"+cash), false},
		{"sörov: partiya registri", doc("", "Cash", "x := query.run(\"SELECT 1 AS n FROM register.batches AS b\", {})\n"+cash), true},
		{"sörov: provodka", doc("", "Cash", "x := query.run(\"SELECT 1 AS n FROM Ledger.Journal AS b\", {})\n"+cash), true},
		{"sörov: nomi yiğiladi", doc("", "Cash", "n := \"Cash\"\nx := query.run(\"SELECT 1 AS n FROM Register.\" + n, {})\n"+cash), true},
		{"izohda registr nomi", doc("", "Cash", "// balances.Batches va ledger_balances öqilmaydi\nx := 1 /* Batches */\n"+cash), false},
		{"satr içidagi // izoh emas", doc("", "Cash", "x := \"http://a\"; y := balances.Batches.list({})\n"+cash), true},
		{"davr yopadi", doc("closes_period: true\n", "Cash", cash), true},
		{"qölda: ha", doc("sequence: true\n", "Cash", cash), true},
		{"qölda: yöq", doc("sequence: false\n", "Cash", "x := ledger_balances\n"+cash), false},
	} {
		fs := base()
		fs["documents/d.yaml"] = &fstest.MapFile{Data: []byte(c.yaml)}
		reg, err := LoadFS(fs, ".")
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := reg.Documents["D"].OrderDependent(reg); got != c.want {
			t.Errorf("%s: %v, kutilgan %v", c.name, got, c.want)
		}
	}
	fs := base()
	fs["documents/d.yaml"] = &fstest.MapFile{Data: []byte(doc("sequence: false\n", "Batches", cash))}
	if _, err := LoadFS(fs, "."); err == nil || !strings.Contains(err.Error(), "sequence") || !strings.Contains(err.Error(), "Batches") {
		t.Errorf("partiyaga yozadigan hujjatda sequence: false rad etilişi kerak: %v", err)
	}
}
