package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Hujjat tarixi (D-F13): nima özgargani (eski va yangi qiymat) va ötkazişdan çiqarilgan harakatlar registr nomi va
// odatdagi ustunlari bilan - jadval nomi ("register_stock") va xom JSON emas.
func TestUI_DocumentHistory(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		path := filepath.Join(dir, "documents", "receipt.yaml")
		b, err := os.ReadFile(path)
		if err == nil {
			err = os.WriteFile(path, []byte(strings.Replace(string(b), "name: Receipt", "name: Receipt\nhistory: true", 1)), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	})
	r := a.seed()
	body := func(q string) map[string]any {
		return map[string]any{"header": map[string]any{"supplier": r.partner, "date": "2026-01-10T09:00:00Z"},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": q, "price": "4000.00"}}}}
	}
	id := a.create("/documents/Receipt", body("10"))
	a.call("POST", "/documents/Receipt/"+id+"/post", map[string]any{}, nil)
	a.call("POST", "/documents/Receipt/"+id+"/unpost", map[string]any{}, nil)
	var doc struct{ Header struct{ Version int } }
	a.call("GET", "/documents/Receipt/"+id, nil, &doc)
	upd := body("7")
	upd["version"] = doc.Header.Version
	a.call("PUT", "/documents/Receipt/"+id, upd, nil)

	p := newPage(t, a.url)
	p.open("/#/document/Receipt/" + id)
	p.until("forma", `!!document.querySelector(".doc-aside-hist")`)
	p.eval(`historyButton("document", "Receipt", "`+id+`").click()`, nil)
	p.until("tarix", `!!document.querySelector(".overlay .versions") && !!document.querySelector(".overlay .unpost-log")`)
	if old, now := p.str(`[...document.querySelectorAll(".overlay .ver-old")].map((e) => e.textContent).join("|")`), p.str(`[...document.querySelectorAll(".overlay .ver-new")].map((e) => e.textContent).join("|")`); !strings.Contains(old, "10") || !strings.Contains(now, "7") {
		t.Errorf("özgariş körinmadi: edi %q, böldi %q", old, now)
	}
	log := p.str(`document.querySelector(".overlay .unpost-log").textContent`)
	if strings.Contains(log, "register_") || strings.Contains(log, "ledger_") || strings.Contains(log, "{") {
		t.Errorf("jadval nomi yoki xom JSON körindi: %s", log)
	}
	if want := p.str(`lbl(metaOf("registers", "Stock"))`); !strings.Contains(log, want+": 1") {
		t.Errorf("registr nomi %q yöq: %s", want, log)
	}
	p.eval(`document.querySelector(".overlay .unpost-log").open = true`, nil)
	p.screenshot("history")
}
