package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Yetişmagan tovarlarning HAMMASI bitta javobda (0.61): avval `info.shortage` da faqat birinçisi bor edi, foydalanuvçi har
// tuzatişdan keyin navbatdagisini bilardi. `shortage` (birinçisi) eski mijozlar uçun qoladi.
func shortagesOf(t *testing.T, b map[string]any) []map[string]any {
	t.Helper()
	info, _ := b["info"].(map[string]any)
	var out []map[string]any
	list, _ := info["shortages"].([]any)
	for _, x := range list {
		out = append(out, x.(map[string]any))
	}
	return out
}

// shortKey - "registr/resurs/yetişmayapti/ölçov qiymatlari" - tartib va mazmunni bitta qatorda soliştiriş uçun.
func shortKey(m map[string]any) string {
	s := fmt.Sprintf("%v/%v/%v", m["register"], m["resource"], trimDec(m["missing"].(string)))
	for _, d := range m["dims"].([]any) {
		s += fmt.Sprintf("/%v", d.(map[string]any)["value"])
	}
	return s
}

func TestShortages_AllReported(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		e := pastServer(t, pg, errInfoFS())
		un, sut, choy := e.item("Un"), e.item("Sut"), e.item("Çoy")
		receipt, _ := e.post("Receipt", "2026-03-01T10:00:00Z", un, "5", sut, "5", choy, "5")

		over := e.mk("documents/Sale", e.body("2026-03-20T10:00:00Z", un, "7", sut, "1", choy, "9"))
		b := e.call("POST", "documents/Sale/"+over+"/post", map[string]any{}, http.StatusUnprocessableEntity)
		want := []string{"Stock/quantity/2/" + e.place + "/" + un, "Stock/quantity/4/" + e.place + "/" + choy}
		got := shortagesOf(t, b)
		if b["code"] != "insufficient_stock" || len(got) != 2 || shortKey(got[0]) != want[0] || shortKey(got[1]) != want[1] {
			t.Fatalf("hamma yetişmovçilik kutilgan %v: %v", want, b)
		}
		if first := b["info"].(map[string]any)["shortage"].(map[string]any); shortKey(first) != want[0] {
			t.Errorf("shortage - birinçisi: %v", first)
		}

		// Bittasi yetmasa avvalgi şakl: röyxat yöq.
		one := e.mk("documents/Sale", e.body("2026-03-20T10:00:00Z", un, "6", sut, "1"))
		b = e.call("POST", "documents/Sale/"+one+"/post", map[string]any{}, http.StatusUnprocessableEntity)
		if info := b["info"].(map[string]any); info["shortages"] != nil || shortKey(info["shortage"].(map[string]any)) != "Stock/quantity/1/"+e.place+"/"+un {
			t.Errorf("bitta yetişmovçilik: %v", b)
		}

		// Tahrirlab qayta ötkaziş: kirim ikki tovarda kamaytirildi va biri qatordan olib taşlandi.
		if _, w := e.post("Sale", "2026-03-20T10:00:00Z", un, "4", sut, "4", choy, "4"); len(w) != 0 {
			t.Fatalf("sotuv: %v", w)
		}
		b = e.call("POST", "documents/Receipt/"+receipt+"/repost", e.body("2026-03-01T10:00:00Z", un, "1", sut, "4"), http.StatusUnprocessableEntity)
		if got := shortagesOf(t, b); len(got) != 2 || shortKey(got[0]) != "Stock/quantity/3/"+e.place+"/"+un || shortKey(got[1]) != "Stock/quantity/4/"+e.place+"/"+choy {
			t.Errorf("qayta ötkaziş: %v", b)
		}
	})
}

// Bir neça registr va bir neça qoida: ötkazişda ham, bekor qilişda ham hammasi yig'iladi. Ixtiyoriy ölçov (NULL), sana
// ölçovi va bir sörovga sig'maydigan sondagi kalitlar ham töğri topiladi.
func shortagesFS() fstest.MapFS {
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	doc := func(name, kind string) string {
		return "kind: document\nname: " + name + "\nheader:\n  - {name: note, type: string, length: 20, optional: true}\n" +
			"tabular_sections:\n  rows:\n    - {name: item, type: ref, ref: Catalog.Items}\n    - {name: lot, type: ref, ref: Catalog.Items, optional: true}\n    - {name: due, type: timestamp}\n    - {name: quantity, type: decimal, precision: 18, scale: 3}\n" +
			"post_registers: [Goods, Lots]\nscript_inline: |\n  for row in rows {\n" +
			"      movements.Goods.add({movement_kind: \"" + kind + "\", item: row.item, lot: row.lot, quantity: decimal(row.quantity)})\n" +
			"      movements.Lots.add({movement_kind: \"" + kind + "\", item: row.item, due: row.due, quantity: decimal(row.quantity)})\n  }\n"
	}
	res := "resources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3, non_negative: true}\n"
	return fstest.MapFS{
		"catalogs/items.yaml": f("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"),
		"registers/goods.yaml": f("kind: register\nname: Goods\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: lot, type: ref, ref: Catalog.Items, optional: true}\n" +
			"lock_order: [item, lot]\ntotals: {enabled: true}\n" + res),
		"registers/lots.yaml": f("kind: register\nname: Lots\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: due, type: timestamp}\n" +
			"lock_order: [item, due]\n" + res),
		"documents/receipt.yaml": f(doc("Receipt", "receipt")),
		"documents/sale.yaml":    f(doc("Sale", "expense")),
		// Goods'ni köradi, Lots'ni - yöq.
		"roles/half.yaml": f("kind: role\nname: Half\npermissions:\n  catalogs:\n    Items: [read]\n  documents:\n    Sale: [read, write, post]\n  registers:\n    Goods: [read]\n"),
		// Ikkala registrni köradi, lekin faqat öz tovarining qatorlarini.
		"roles/rowed.yaml": f("kind: role\nname: Rowed\npermissions:\n  catalogs:\n    Items: [read]\n  documents:\n    Sale: [read, write, post]\n  registers:\n    Goods: [read]\n    Lots: [read]\n" +
			"row_access:\n  registers:\n    Goods:\n      - {field: item, user_attr: item}\n    Lots:\n      - {field: item, user_attr: item}\n"),
		// Registrlarni köradi, tovarlar maʼlumotnomasini - yöq: tovar id'si ham aytilmaydi.
		"roles/noitems.yaml": f("kind: role\nname: NoItems\npermissions:\n  documents:\n    Sale: [read, write, post]\n  registers:\n    Goods: [read]\n    Lots: [read]\n"),
	}
}

func TestShortages_ManyRegistersAndKeys(t *testing.T) {
	bothBackends(t, func(t *testing.T, pg bool) {
		reg, err := metadata.LoadFS(shortagesFS(), ".")
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "auth.json")
		set := func(s *Server) { s.AuthPath = path }
		e := &pastEnv{t: t}
		if pg {
			e.base = testServerPostgresReg(t, reg, nil, set).URL
		} else {
			e.base = testServerSQLiteReg(t, reg, nil, set).URL
		}
		const n = 250 // bir sörovdagi kalitlar çegarasidan köp
		items := make([]string, n)
		for i := range items {
			items[i] = e.mk("catalogs/Items", map[string]any{"title": fmt.Sprintf("T%03d", i)})
		}
		body := func(qty func(i int) string) map[string]any {
			rows := make([]map[string]any, n)
			for i := range rows {
				rows[i] = map[string]any{"item": items[i], "due": "2026-05-01T05:00:00+05:00", "quantity": qty(i)}
				if i%2 == 1 {
					rows[i]["lot"] = items[0]
				}
			}
			return map[string]any{"header": map[string]any{}, "sections": map[string]any{"rows": rows}}
		}
		same := func(q string) func(int) string { return func(int) string { return q } }
		period := map[string]any{"period": "2026-03-01T10:00:00Z"}
		receipt := e.mk("documents/Receipt", body(same("5")))
		e.call("POST", "documents/Receipt/"+receipt+"/post", period, 200)

		// Faqat uçta tovar yetmaydi (biri birinçi, biri oxirgi bölakda): ikkala registrda, ortiqçasi yöq.
		short := map[int]string{0: "6", 3: "7", n - 1: "8"}
		over := e.mk("documents/Sale", body(func(i int) string {
			if q, ok := short[i]; ok {
				return q
			}
			return "5"
		}))
		b := e.call("POST", "documents/Sale/"+over+"/post", period, http.StatusUnprocessableEntity)
		got := shortagesOf(t, b)
		if len(got) != 6 {
			t.Fatalf("6 ta yetişmovçilik kutilgan (3 tovar, 2 registr): %d ta %v", len(got), b["info"])
		}
		for j, i := range []int{0, 3, n - 1} {
			missing := map[int]string{0: "1", 3: "2", n - 1: "3"}[i]
			for r, name := range []string{"Goods", "Lots"} {
				g := got[r*3+j]
				if g["register"] != name || trimDec(g["missing"].(string)) != missing || g["dims"].([]any)[0].(map[string]any)["value"] != items[i] {
					t.Errorf("%s, %d-tovar: %v", name, i, g)
				}
			}
		}

		// Aynan yetadi - ötadi; keyin kirimni bekor qiliş hamma tovarni manfiyga tuşiradi: röyxat çegaralangan, soni töliq.
		ok := e.mk("documents/Sale", body(same("5")))
		e.call("POST", "documents/Sale/"+ok+"/post", period, 200)
		b = e.call("POST", "documents/Receipt/"+receipt+"/unpost", nil, http.StatusUnprocessableEntity)
		if got := shortagesOf(t, b); len(got) != 100 || b["info"].(map[string]any)["shortages_total"] != float64(2*n) {
			t.Errorf("bekor qiliş: %d ta, jami %v", len(got), b["info"].(map[string]any)["shortages_total"])
		}
		if len(b["error"].(string)) > 5000 {
			t.Errorf("texnik matn çegaralanmagan: %d belgi", len(b["error"].(string)))
		}

		// Registrning biri yaşirin foydalanuvçi: köradigani bor, yaşirinining nomi ham, soni ham yöq.
		const pw = "correct-horse-1"
		e.call("POST", "users", map[string]any{"name": "boss", "password": pw}, http.StatusCreated)
		e.token = rbacLogin(t, e.base, "boss", pw)
		e.call("POST", "users", map[string]any{"name": "half", "password": pw, "roles": []string{"Half"}}, http.StatusCreated)
		e.token = rbacLogin(t, e.base, "half", pw)
		b = e.call("POST", "documents/Sale/"+over+"/post", period, http.StatusUnprocessableEntity)
		info := b["info"].(map[string]any)
		got = shortagesOf(t, b)
		if info["restricted"] != true || len(got) != 100 || info["shortages_total"] != float64(n) {
			t.Fatalf("yarim huquq: restricted=%v, %d ta, jami %v", info["restricted"], len(got), info["shortages_total"])
		}
		for _, g := range got {
			if g["register"] != "Goods" {
				t.Fatalf("yaşirin registr oçildi: %v", g)
			}
		}
		// Texnik matnda ham yaşirin narsa yöq (Codex topilmasi, 2026-12-27): javobning butun JSON'i tekşiriladi.
		asJSON := func(b map[string]any) string {
			raw, err := json.Marshal(b)
			if err != nil {
				t.Fatal(err)
			}
			return string(raw)
		}
		// Yaşirin son - matndagi "yana N ta": yalang'oç "490" tasodifiy id içida ham uçraydi, test sababsiz yiqilardi.
		hidden := fmt.Sprintf("yana %d ta", 2*n-10)
		if raw := asJSON(b); strings.Contains(raw, "Lots") || strings.Contains(raw, hidden) || !strings.Contains(b["error"].(string), "Goods") {
			t.Errorf("yarim huquq: yaşirin registr javobda yoki köradigani yöq: %.600s", raw)
		}
		as := func(name, role string, attrs map[string]string) {
			t.Helper()
			e.token = rbacLogin(t, e.base, "boss", pw)
			e.call("POST", "users", map[string]any{"name": name, "password": pw, "roles": []string{role}, "attrs": attrs}, http.StatusCreated)
			e.token = rbacLogin(t, e.base, name, pw)
		}
		as("rowed", "Rowed", map[string]string{"item": items[6]})
		b = e.call("POST", "documents/Sale/"+over+"/post", period, http.StatusUnprocessableEntity)
		raw := asJSON(b)
		for i, id := range items {
			if i != 6 && strings.Contains(raw, id) {
				t.Errorf("begona qator javobda (%d-tovar): %.600s", i, raw)
				break
			}
		}
		if !strings.Contains(b["error"].(string), items[6]) {
			t.Errorf("öz qatori texnik matnda yöq: %v", b["error"])
		}
		as("nothing", "Rowed", map[string]string{"item": "yöq"})
		b = e.call("POST", "documents/Sale/"+over+"/post", period, http.StatusUnprocessableEntity)
		if raw := asJSON(b); b["code"] != "insufficient_stock" || b["error"] == "" || strings.Contains(raw, "Goods") || strings.Contains(raw, "Lots") || strings.Contains(raw, items[0]) {
			t.Errorf("hammasi yaşirin: %.600s", raw)
		}
		as("noitems", "NoItems", nil)
		b = e.call("POST", "documents/Sale/"+over+"/post", period, http.StatusUnprocessableEntity)
		if raw := asJSON(b); strings.Contains(raw, items[0]) || !strings.Contains(raw, "Goods") {
			t.Errorf("yaşirin maʼlumotnoma id'si javobda: %.600s", raw)
		}
		// Töliq matn administratorga - xatolar jurnalida.
		code, _ := b["incident"].(string)
		if raw := asJSON(e.call("GET", "support/info?incident="+code, nil, 200)); strings.Contains(raw, items[0]) {
			t.Errorf("xato kodi orqali yaşirin id körindi: %.600s", raw)
		}
		e.token = rbacLogin(t, e.base, "boss", pw)
		if inc := asJSON(e.call("GET", "support/info?incident="+code, nil, 200)); code == "" || !strings.Contains(inc, items[0]) {
			t.Errorf("administrator töliq matnni körmaydi (%q): %.600s", code, inc)
		}
		b = e.call("POST", "documents/Sale/"+over+"/post", period, http.StatusUnprocessableEntity)
		if raw := b["error"].(string); !strings.Contains(raw, "Goods") || !strings.Contains(raw, items[0]) {
			t.Errorf("administratorga matn avvalgidek: %.300s", raw)
		}
	})
}
