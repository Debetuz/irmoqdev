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
