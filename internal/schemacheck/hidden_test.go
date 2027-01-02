package schemacheck

import (
	"strings"
	"testing"
)

const (
	hiddenItems = "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: cost, type: decimal, precision: 12, scale: 2, optional: true}\n"
	hiddenOrder = "kind: document\nname: Order\nheader:\n  - {name: note, type: string, length: 50, optional: true}\n  - {name: cost, type: decimal, precision: 12, scale: 2, optional: true}\n" +
		"  - {name: item, type: ref, ref: Catalog.Items, optional: true}\n"
	hiddenBill = "kind: document\nname: Bill\nheader:\n  - {name: note, type: string, length: 50, optional: true}\n  - {name: cost, type: decimal, precision: 12, scale: 2, optional: true}\n" +
		"  - {name: item, type: ref, ref: Catalog.Items, optional: true}\n" +
		"tabular_sections:\n  rows:\n    - {name: sum, type: decimal, precision: 12, scale: 2}\n"
	hiddenRole = "kind: role\nname: Clerk\npermissions:\n  catalogs: {Items: [read, write]}\n  documents: {Order: [read, write, post], Bill: [read, write]}\n" +
		"hidden_fields:\n  catalogs: {Items: [cost]}\n  documents: {Order: [cost], Bill: [cost]}\n"
)

// hiddenCheck - files: yöl, matn juftliklari; asosiy sxemadagi fayl örniga ham.
func hiddenCheck(t *testing.T, files ...string) []Problem {
	t.Helper()
	m := map[string]string{"catalogs/items.yaml": hiddenItems, "documents/order.yaml": hiddenOrder, "documents/bill.yaml": hiddenBill, "roles/clerk.yaml": hiddenRole}
	for i := 0; i+1 < len(files); i += 2 {
		m[files[i]] = files[i+1]
	}
	return Check(fsOf(m))
}

func wantLeak(t *testing.T, ps []Problem, want ...string) {
	t.Helper()
	if len(ps) != 1 || ps[0].Severity != "warning" || ps[0].Line == 0 {
		t.Fatalf("bitta ogohlantiriş kutilgan: %+v", ps)
	}
	for _, w := range append(want, "Role.Clerk") {
		if !strings.Contains(ps[0].Message, w) {
			t.Errorf("%q yöq: %s", w, ps[0].Message)
		}
	}
}

func basedOn(src string) string {
	return "based_on:\n  - source: Order\n    script_inline: |\n      " + strings.ReplaceAll(src, "\n", "\n      ") + "\n"
}

// O119: yaşirin maydon qiymatini rolga körinadigan joyga çiqaradigan skript.
func TestCheck_HiddenFieldLeak(t *testing.T) {
	const order, bill = "documents/order.yaml", "documents/bill.yaml"
	for _, c := range []struct{ name, file, text, want string }{
		{"rad matni", order, hiddenOrder + block("before_write", `if object.cost > 5 { reject("narx " + string(object.cost)) }`), "object.cost"},
		{"til jadvali", order, hiddenOrder + block("before_write", `reject({ru: "цена", en: "price " + string(object.cost)})`), "object.cost"},
		{"format", order, hiddenOrder + block("before_write", `reject(format("narx %v", object.cost))`), "object.cost"},
		{"xabar, özgaruvçi", order, hiddenOrder + block("before_write", "c := object.cost * 2\nuser_message(\"narx \" + string(c))"), "object.cost"},
		{"savol", order, hiddenOrder + block("post_question", `ask("narx " + string(object.cost))`), "object.cost"},
		{"ötkaziş", order, hiddenOrder + block("script_inline", `if header.cost > 5 { reject(string(header.cost)) }`), "header.cost"},
		{"bekor qiliş", order, hiddenOrder + block("before_unpost", `reject(string(object.cost))`), "object.cost"},
		{"öçiriş", order, hiddenOrder + block("before_delete", `reject(string(object.cost))`), "object.cost"},
		{"oçiq maydonga", order, hiddenOrder + block("before_write", `set({note: string(object.cost)})`), "Document.Order.note"},
		{"maʼlumotnoma", "catalogs/items.yaml", hiddenItems + block("before_write", `set({title: string(object.cost)})`), "Catalog.Items.title"},
		{"asosida", bill, hiddenBill + basedOn(`fill.header.set({note: string(source.cost)})`), "Document.Bill.note"},
		{"fmt_num", order, hiddenOrder + block("before_write", `user_message(fmt_num(object.cost, 2))`), "object.cost"},
		{"özgaruvçidagi map", order, hiddenOrder + block("before_write", "patch := {note: string(object.cost)}\nset(patch)"), "Document.Order.note"},
		{"map kaliti", order, hiddenOrder + block("before_write", "patch := {}\npatch.note = string(object.cost)\nset(patch)"), "Document.Order.note"},
		{"modul funksiyasi", order, hiddenOrder + block("before_write", "text := import(\"text\")\nreject(text.join([string(object.cost)], \" \"))"), "object.cost"},
		{"asosida, qator", bill, hiddenBill + basedOn(`fill.rows.add({sum: source.cost})`), "Document.Bill.rows.sum"},
	} {
		t.Run(c.name, func(t *testing.T) { wantLeak(t, hiddenCheck(t, c.file, c.text), c.want) })
	}
}

func TestCheck_HiddenFieldNoFalseAlarm(t *testing.T) {
	const order, bill, role = "documents/order.yaml", "documents/bill.yaml", "roles/clerk.yaml"
	for name, files := range map[string][]string{
		"hisob-kitob":                       {order, hiddenOrder + block("before_write", "c := object.cost * 2\nif c > 100 { reject(\"narx juda katta\") }\nset({cost: c})")},
		"solişturiş natijasi":               {order, hiddenOrder + block("before_write", `user_message(object.cost > 5 ? "qimmat" : "arzon")`)},
		"nişonda ham yaşirin":               {bill, hiddenBill + basedOn(`fill.header.set({cost: source.cost, note: source.note})`)},
		"oçiq maydon":                       {order, hiddenOrder + block("before_write", `reject(object.note)`)},
		"forma: yaşirin qiymat kelmaydi":    {order, hiddenOrder + block("on_open", `user_message(string(header.cost))`)},
		"rol ötkazmaydi":                    {order, hiddenOrder + block("post_question", `ask(string(object.cost))`), role, strings.Replace(hiddenRole, ", post]", "]", 1)},
		"rol yangi hujjatni yarata olmaydi": {bill, hiddenBill + basedOn(`fill.header.set({note: string(source.cost)})`), role, strings.Replace(hiddenRole, "Bill: [read, write]", "Bill: [read]", 1)},
		"heç kim yaşirmagan":                {order, hiddenOrder + block("before_write", `reject(string(object.cost))`), role, strings.Split(hiddenRole, "hidden_fields:")[0]},
		"öz map'idagi funksiya":             {order, hiddenOrder + block("before_write", "clean := {round: func(v) { return 0 }, abs: func(v) { return 0 }}\nuser_message(string(clean.abs(object.cost)))")},
		"öz funksiyasi":                     {order, hiddenOrder + block("before_write", "reject2 := func(x) { return 1 }\nreject2(object.cost)")},
	} {
		t.Run(name, func(t *testing.T) {
			if ps := hiddenCheck(t, files...); len(ps) != 0 {
				t.Errorf("ortiqça: %+v", ps)
			}
		})
	}
}

func TestCheck_HiddenFieldInDataset(t *testing.T) {
	const rights = "permissions:\n"
	role := strings.Replace(hiddenRole, rights, rights+"  datasets: {Costs: [read]}\n", 1)
	rule := role + "row_access:\n  datasets:\n    Costs:\n      - {field: title, user_attr: title}\n"
	ds := func(q string) string { return "kind: dataset\nname: Costs\nsource: query\nquery: " + q + "\n" }
	for name, q := range map[string]string{
		"ustun":                  "SELECT i.title AS title, i.cost AS price FROM Catalog.Items AS i",
		"yig'indi":               "SELECT i.title AS title, SUM(i.cost * 2) AS price FROM Catalog.Items AS i GROUP BY i.title",
		"birlaştiriş":            "SELECT i.title AS title, i.cost AS price FROM Document.Bill AS o JOIN Catalog.Items AS i ON o.item = i.id",
		"havola":                 "SELECT o.item.title AS title, o.item.cost AS price FROM Document.Bill AS o",
		"nomi takror içki sörov": "SELECT a.title AS title, (SELECT a.cost FROM (SELECT a.cost AS cost FROM Catalog.Items AS i LIMIT 1) AS a LIMIT 1) AS price FROM Catalog.Items AS a",
		"içki sörov":             "SELECT s.title AS title, s.c AS price FROM (SELECT i.title AS title, i.cost AS c FROM Catalog.Items AS i) AS s",
	} {
		t.Run(name, func(t *testing.T) {
			wantLeak(t, hiddenCheck(t, "roles/clerk.yaml", rule, "datasets/costs.yaml", ds(q)), "Dataset.Costs", "price", "Items.cost")
		})
	}
	for name, files := range map[string][]string{
		"faqat şartda":                 {"roles/clerk.yaml", rule, "datasets/costs.yaml", ds("SELECT i.title AS title, COUNT(i.cost) AS n FROM Catalog.Items AS i WHERE i.cost > 5 GROUP BY i.title")},
		"COALESCE birinçisida tugaydi": {"roles/clerk.yaml", rule, "datasets/costs.yaml", ds("SELECT i.title AS title, COALESCE(0, i.cost) AS price FROM Catalog.Items AS i")},
		"qoidasiz rolga berilmaydi":    {"roles/clerk.yaml", role, "datasets/costs.yaml", ds("SELECT i.title AS title, i.cost AS price FROM Catalog.Items AS i")},
	} {
		t.Run(name, func(t *testing.T) {
			if ps := hiddenCheck(t, files...); len(ps) != 0 {
				t.Errorf("ortiqça: %+v", ps)
			}
		})
	}
}

// Huquq hamma roldan yiğiladi: bir rol yaşiradi, boşqasi natijaga yöl oçadi.
func TestCheck_HiddenFieldRolesTogether(t *testing.T) {
	const bill, role, second = "documents/bill.yaml", "roles/clerk.yaml", "roles/second.yaml"
	one := func(perms, hidden string) string {
		return "kind: role\nname: Clerk\npermissions:\n" + perms + "hidden_fields:\n" + hidden
	}
	two := func(text string) string { return "kind: role\nname: Second\npermissions:\n" + text }
	based := hiddenBill + basedOn(`fill.header.set({note: string(source.cost)})`)
	question := hiddenOrder + block("post_question", `ask(string(object.cost))`)
	const hideOrder = "  documents: {Order: [cost]}\n"
	const costs = "name: Costs\nsource: query\nquery: SELECT i.title AS title, i.cost AS price FROM Catalog.Items AS i\n" // kind papkadan
	for _, c := range []struct {
		name  string
		files []string
		leak  bool
	}{
		{"asosida: yozişni boşqa rol beradi", []string{bill, based, role, one("  documents: {Order: [read], Bill: [read]}\n", hideOrder), second, two("  documents: {Bill: [write]}\n")}, true},
		{"asosida: nişonni boşqa rol oçadi", []string{bill, based, role, one("  documents: {Order: [read], Bill: [write]}\n", "  documents: {Order: [cost], Bill: [note]}\n"),
			second, two("  documents: {Bill: [read]}\n")}, true},
		{"asosida: nişonni heç kim oçmaydi", []string{bill, based, role, one("  documents: {Order: [read], Bill: [read, write]}\n", "  documents: {Order: [cost], Bill: [note]}\n")}, false},
		{"ikkinçi rol maydonning özini ham oçadi", []string{bill, based, role, one("  documents: {Order: [read], Bill: [read]}\n", hideOrder), second, two("  documents: {Order: [read], Bill: [write]}\n")}, false},
		{"qayta ötkaziş", []string{"documents/order.yaml", question, role, one("  documents: {Order: [read, write, edit_posted]}\n", hideOrder)}, true},
		{"faqat ötkaziş", []string{"documents/order.yaml", question, role, one("  documents: {Order: [read, post_only]}\n", hideOrder)}, true},
		{"dataset boşqa roldan, kind yozilmagan", []string{"datasets/costs.yaml", costs, role, one("  catalogs: {Items: [read]}\n", "  catalogs: {Items: [cost]}\n"),
			second, two("  datasets: {Costs: [read]}\nrow_access:\n  datasets:\n    Costs:\n      - {field: title, user_attr: title}\n")}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ps := hiddenCheck(t, c.files...)
			if c.leak {
				wantLeak(t, ps)
			} else if len(ps) != 0 {
				t.Errorf("ortiqça: %+v", ps)
			}
		})
	}
}

// Har qatorda sakkiz karra köpayadigan ifoda: bitta maydon bir marta hisoblanadi, aks holda tekşiruv xotirani tugatardi.
func TestCheck_HiddenFieldNoBlowup(t *testing.T) {
	src, prev := "v0 := object.cost\n", "v0"
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"} {
		src += n + " := [" + strings.Repeat(prev+", ", 7) + prev + "]\n"
		prev = n
	}
	wantLeak(t, hiddenCheck(t, "documents/order.yaml", hiddenOrder+block("before_write", src+"user_message(string("+prev+"))")), "object.cost")
}
