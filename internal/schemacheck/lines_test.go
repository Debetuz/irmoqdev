package schemacheck

import (
	"strings"
	"testing"
)

// C-F37: qoida xatosi ham (faqat yozuv xatosi emas) qatori bilan; C-F45: `write` siz `edit_posted` - ogohlantiriş.
func TestCheck_RuleErrorsHaveLines(t *testing.T) {
	ps := Check(fsOf(map[string]string{
		"catalogs/items.yaml": "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 100}\n  - name: n\n    type: string\n    length: 5.5\n",
	}))
	one(t, ps, "catalogs/items.yaml", 7, 1, "error", "butun son")
	ps = Check(fsOf(map[string]string{
		"catalogs/items.yaml": "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 100}\n  - name: ctid\n    type: string\n    length: 9\n",
	}))
	one(t, ps, "catalogs/items.yaml", 5, 5, "error", "tizim ustuni")
}

func TestCheck_EditPostedWithoutWrite(t *testing.T) {
	base := map[string]string{
		"catalogs/items.yaml": itemsYAML,
		"documents/a.yaml":    "kind: document\nname: A\nheader:\n  - {name: note, type: string, length: 20}\n",
		"documents/b.yaml":    "kind: document\nname: B\nheader:\n  - {name: note, type: string, length: 20}\n",
		"roles/r.yaml":        "kind: role\nname: R\npermissions:\n  documents:\n    A: [read, edit_posted]\n    B: [read, write, edit_posted]\n",
	}
	one(t, Check(fsOf(base)), "roles/r.yaml", 5, 5, "warning", "`write` ham kerak")
	base["roles/r.yaml"] = strings.Replace(base["roles/r.yaml"], "    A:", "    \"*\": [write]\n    A:", 1)
	if ps := Check(fsOf(base)); len(ps) != 0 {
		t.Fatalf("\"*\" qatori write beradi, ogohlantiriş kerak emas: %+v", ps)
	}
}

// O240: rolga manbasi yopiq `query:` hisoboti oçilmaydi - sababi `irmoq check` da hisobot qatori bilan aytiladi.
func TestCheck_ReportWithoutSourceRight(t *testing.T) {
	ps := Check(fsOf(map[string]string{
		"catalogs/items.yaml":  itemsYAML,
		"registers/stock.yaml": "kind: register\nname: Stock\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\nlock_order: [item]\nresources:\n  - {name: pcs, type: int}\n",
		"reports/a.yaml":       "kind: report\nname: A\nquery: |\n  SELECT s.item.title AS title, s.pcs AS pcs FROM Register.Stock AS s\n",
		"reports/b.yaml":       "kind: report\nname: B\nquery: |\n  SELECT i.title AS title FROM Catalog.Items AS i\n",
		"roles/r.yaml":         "kind: role\nname: R\npermissions:\n  catalogs:\n    Items: [read]\n  reports:\n    A: [run]\n    B: [run]\n",
		"roles/all.yaml":       "kind: role\nname: All\npermissions:\n  catalogs: {\"*\": [read]}\n  registers: {\"*\": [read]}\n  reports: {\"*\": [run]}\n",
	}))
	one(t, ps, "roles/r.yaml", 7, 5, "warning", "Role.R: A hisoboti körinmaydi, manbasiga `read` huquqi yöq: Register.Stock (")
}
