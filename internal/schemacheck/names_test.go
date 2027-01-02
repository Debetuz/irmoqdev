package schemacheck

import "testing"

// C-F34: yöq konstanta YAML içidagi skriptda öz qatori bilan ogohlantiriladi.
func TestCheck_UnknownConstantName(t *testing.T) {
	ps := Check(fsOf(map[string]string{
		"catalogs/items.yaml": itemsYAML,
		"constants/main.yaml": "kind: constants\nconstants:\n  - {name: rate, type: string, length: 5}\n",
		"processors/p.yaml":   "kind: processor\nname: P\nscript_inline: |\n  x := constants.rate\n  y := constants.rato\n",
	}))
	one(t, ps, "processors/p.yaml", 5, 0, "warning", "constants.rato")
}

// SI asbobi `mode: read` bilan taşqi tizimga yozolmaydi (O143): rad etilişi bajarilganda emas, tekşiruvda körinadi.
func TestCheck_AIToolReadExternal(t *testing.T) {
	proc := func(mode string) map[string]string {
		return map[string]string{
			"app.yaml": "kind: app\nhttp_endpoints:\n  - {name: bank}\n  - {name: pay, changes_data: true}\n",
			"processors/p.yaml": "kind: processor\nname: P\nai_tool: {description: d, mode: " + mode + "}\nscript_inline: |\n  http.call(\"bank\", \"get\", \"/a\")\n" +
				"  http.get(\"https://a\")\n  http.call(\"bank\", \"PUT\", \"/a\", {})\n",
		}
	}
	one(t, Check(fsOf(proc("read"))), "processors/p.yaml", 7, 3, "warning", "mode: read")
	// Özgartiradigan manzil (O241): GET ham, metodi özgaruvçida bölgan çaqiruv ham.
	changing := proc("read")
	changing["processors/p.yaml"] = "kind: processor\nname: P\nai_tool: {description: d, mode: read}\nscript_inline: |\n  m := \"GET\"\n  http.call(\"bank\", m, \"/a\")\n  http.call(\"PAY\", m, \"/a\")\n"
	one(t, Check(fsOf(changing)), "processors/p.yaml", 7, 3, "warning", "changes_data")
	if ps := Check(fsOf(proc("write"))); len(ps) != 0 {
		t.Errorf("write: %+v", ps)
	}
}
