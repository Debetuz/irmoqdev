package api

import (
	"fmt"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// A7 (2026-12-26): belgilanganlarni öçirişda havolalar töliq tekşiriladi, sabab aniq yozuvlar bilan aytiladi, bir-biriga
// havola qilgan belgilanganlar birga öçadi.

func trashRefsReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/partners.yaml": f("kind: catalog\nname: Partners\nattributes:\n  - {name: title, type: string, length: 100}\n" +
			"  - {name: main_contract, type: ref, ref: Catalog.Contracts, optional: true}\n" +
			"  - {name: head, type: ref, ref: Catalog.Partners, optional: true}\n"),
		"catalogs/contracts.yaml": f("kind: catalog\nname: Contracts\nowner: Partners\nattributes:\n  - {name: title, type: string, length: 100}\n"),
		"catalogs/brands.yaml":    f("kind: catalog\nname: Brands\nattributes:\n  - {name: title, type: string, length: 100}\n"),
		"charts_of_characteristics/props.yaml": f("kind: chart_of_characteristics\nname: Props\ncharacteristics:\n" +
			"  - {name: brand, type: ref, ref: Catalog.Brands}\n"),
		"catalogs/items.yaml": f("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 100}\n" +
			"  - {name: props, type: ref, ref: ChartOfCharacteristics.Props}\n"),
		"constants/constants.yaml": f("kind: constants\nconstants:\n  - {name: our_partner, type: ref, ref: Catalog.Partners}\n"),
		"registers/debts.yaml": f("kind: register\nname: Debts\ntype: balance\ndimensions:\n  - {name: document, type: ref, ref: \"Document.*\"}\n" +
			"lock_order: [document]\ntotals:\n  enabled: false\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n"),
		"documents/order.yaml": f("kind: document\nname: Order\nnumbering: {prefix: \"B-\", length: 4, period: none}\nheader:\n" +
			"  - {name: partner, type: ref, ref: Catalog.Partners, optional: true}\n" +
			"  - {name: basis, type: ref, ref: Document.Order, optional: true}\n"),
		"documents/payment.yaml": f("kind: document\nname: Payment\nnumbering: {prefix: \"T-\", length: 4, period: none}\nheader:\n" +
			"  - {name: order_id, type: string, length: 60}\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n" +
			"post_registers: [Debts]\nscript_inline: |\n" +
			"  movements.Debts.add({movement_kind: \"receipt\", document: \"Document.Order:\" + header.order_id, amount: decimal(header.amount)})\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_TrashRefs(t *testing.T) {
	runTrashRefs(t, testServerSQLiteReg(t, trashRefsReg(t), nil, nil))
}
func TestIntegration_TrashRefs(t *testing.T) {
	runTrashRefs(t, testServerPostgresReg(t, trashRefsReg(t), nil, nil))
}

func runTrashRefs(t *testing.T, ts *httptest.Server) {
	call := func(method, path string, body map[string]any) map[string]any {
		t.Helper()
		resp, got := doJSON(t, method, ts.URL+"/api/v1/"+path, body)
		if resp.StatusCode >= 300 {
			t.Fatalf("%s %s: %d %v", method, path, resp.StatusCode, got)
		}
		return got
	}
	mkCat := func(name string, body map[string]any) string {
		t.Helper()
		return call("POST", "catalogs/"+name, body)["id"].(string)
	}
	mkDoc := func(name string, header map[string]any) string {
		t.Helper()
		return call("POST", "documents/"+name, map[string]any{"header": header, "sections": map[string]any{}})["id"].(string)
	}
	put := func(name, id string, body map[string]any) {
		t.Helper()
		body["version"] = call("GET", "catalogs/"+name+"/"+id, nil)["version"]
		call("PUT", "catalogs/"+name+"/"+id, body)
	}
	mark := func(kind, name, id string) map[string]any {
		t.Helper()
		call("POST", kind+"s/"+name+"/"+id+"/deletion-mark", map[string]any{"deleted": true})
		return map[string]any{"kind": kind, "name": name, "id": id}
	}
	del := func(items ...map[string]any) (deleted int, blocked map[string]map[string]any) {
		t.Helper()
		got := call("POST", "trash/delete", map[string]any{"items": items})
		blocked = map[string]map[string]any{}
		for _, b := range got["blocked"].([]any) {
			m := b.(map[string]any)
			blocked[m["id"].(string)] = m
		}
		return len(got["deleted"].([]any)), blocked
	}
	// wantRef - bloklangan yozuvning sababi: qaysi obyekt va undagi qaysi aniq yozuv (label) havola qiladi.
	wantRef := func(b map[string]any, object, label string) {
		t.Helper()
		if b == nil {
			t.Errorf("%s: bloklanmadi", object)
			return
		}
		for _, r := range asList(b["refs"]) {
			m := r.(map[string]any)
			if m["object"] != object {
				continue
			}
			if label == "" {
				return
			}
			for _, s := range asList(m["samples"]) {
				if fmt.Sprint(s.(map[string]any)["label"]) == label {
					return
				}
			}
		}
		t.Errorf("sabab %s (%s) aytilmadi: %v", object, label, b)
	}

	// 1. Konstanta: öçirişga bazaning xatosi emas, konstantaning özi sabab qilib aytiladi.
	own := mkCat("Partners", map[string]any{"title": "Biz"})
	call("PUT", "constants", map[string]any{"values": map[string]any{"our_partner": own}})
	n, blocked := del(mark("catalog", "Partners", own))
	if n != 0 {
		t.Errorf("konstanta havola qilgan yozuv öçdi")
	}
	wantRef(blocked[own], "Constant.our_partner", "")

	// 2. Xususiyat qiymati (JSON, bazada FK yöq): ilgari sezilmay öçib, tovarda uzilgan havola qolardi.
	brand := mkCat("Brands", map[string]any{"title": "Yulduz"})
	mkCat("Items", map[string]any{"title": "Choynak", "props": map[string]any{"brand": brand}})
	n, blocked = del(mark("catalog", "Brands", brand))
	if n != 0 {
		t.Errorf("xususiyatda turgan yozuv öçdi")
	}
	wantRef(blocked[brand], "Catalog.Items", "Choynak")

	// 3. "Har qanday hujjat" ölçovi (FK yöq): registrda uzilgan havola qolardi.
	order := mkDoc("Order", map[string]any{})
	pay := mkDoc("Payment", map[string]any{"order_id": order, "amount": "10.00"})
	call("POST", "documents/Payment/"+pay+"/post", map[string]any{"period": "2026-12-01T09:00:00Z"})
	n, blocked = del(mark("document", "Order", order))
	if n != 0 {
		t.Errorf("registr havola qilgan hujjat öçdi")
	}
	wantRef(blocked[order], "Register.Debts", "T-0001")

	// 4. Hujjatdan havola: qaysi hujjat ekani raqami bilan. Şu hujjat ham belgilansa - ikkalasi ham öçadi.
	client := mkCat("Partners", map[string]any{"title": "Mijoz"})
	o2 := mkDoc("Order", map[string]any{"partner": client})
	cl := mark("catalog", "Partners", client)
	n, blocked = del(cl)
	if n != 0 {
		t.Errorf("hujjat havola qilgan yozuv öçdi")
	}
	wantRef(blocked[client], "Document.Order", "B-0002")
	if n, blocked = del(cl, mark("document", "Order", o2)); n != 2 {
		t.Errorf("zanjir öçmadi: %v", blocked)
	}

	// 5. Doira: kontragentning asosiy şartnomasi, şartnomaning egasi - şu kontragent. Ikkalasi belgilangan bölsa öçadi.
	p := mkCat("Partners", map[string]any{"title": "Doira"})
	c := mkCat("Contracts", map[string]any{"title": "1-şartnoma", "owner": p})
	put("Partners", p, map[string]any{"main_contract": c})
	pm := mark("catalog", "Partners", p)
	n, blocked = del(pm)
	if n != 0 {
		t.Errorf("şartnomasi qolgan kontragent öçdi")
	}
	wantRef(blocked[p], "Catalog.Contracts", "1-şartnoma")
	if n, blocked = del(pm, mark("catalog", "Contracts", c)); n != 2 {
		t.Errorf("bir-biriga havola qilgan ikki yozuv öçmadi: %v", blocked)
	}

	// 6. Öziga havola qilgan yozuv.
	self := mkCat("Partners", map[string]any{"title": "Özi"})
	put("Partners", self, map[string]any{"head": self})
	if n, blocked = del(mark("catalog", "Partners", self)); n != 1 {
		t.Errorf("öziga havola qilgan yozuv öçmadi: %v", blocked)
	}

	// 7. Doiraga taşqaridan havola bölsa, hammasi qoladi va hammasining sababi aytiladi.
	p = mkCat("Partners", map[string]any{"title": "Doira 2"})
	c = mkCat("Contracts", map[string]any{"title": "2-şartnoma", "owner": p})
	put("Partners", p, map[string]any{"main_contract": c})
	mkDoc("Order", map[string]any{"partner": p})
	if n, blocked = del(mark("catalog", "Partners", p), mark("catalog", "Contracts", c)); n != 0 || len(blocked) != 2 {
		t.Errorf("taşqaridan havolasi bor doira: öçdi %d, qoldi %v", n, blocked)
	}
	wantRef(blocked[p], "Document.Order", "B-0003")
	wantRef(blocked[c], "Catalog.Partners", "Doira 2")
	if got := call("GET", "catalogs/Partners/"+p, nil); got["main_contract"] != c {
		t.Errorf("öçmagan yozuvning rekviziti özgardi: %v", got)
	}

	// 8. Belgilanmagan va topilmagan yozuv - sabab kodi bilan.
	live := mkCat("Brands", map[string]any{"title": "Tirik"})
	_, blocked = del(map[string]any{"kind": "catalog", "name": "Brands", "id": live},
		map[string]any{"kind": "catalog", "name": "Brands", "id": "019b0000-0000-7000-8000-000000000001"})
	if blocked[live]["reason"] != "not_marked" || blocked["019b0000-0000-7000-8000-000000000001"]["reason"] != "not_found" {
		t.Errorf("sabab kodi: %v", blocked)
	}
}

func asList(v any) []any { l, _ := v.([]any); return l }

// TestTrashSitesCoverDDL - reyestr böyiça: bazadagi har FK va FK'siz har havola turi trashSites röyxatida bölişi şart.
// Yangi obyekt turi yoki maydon guruhi qöşilsa, şu test tekşiruvdan tuşib qolganini körsatadi.
func TestTrashSitesCoverDDL(t *testing.T) {
	fk := regexp.MustCompile(`(?s)ALTER TABLE (\w+)\s.*FOREIGN KEY \((\w+)\)\s+REFERENCES (\w+)`)
	for name, reg := range map[string]*metadata.SchemaRegistry{"demo": demoSchema(t), "savdo": savdoSchema(t), "refs": trashRefsReg(t)} {
		ddl, err := postgres.GenerateDDL(reg)
		if err != nil {
			t.Fatal(err)
		}
		covered := map[string]bool{}
		targets := map[string]bool{}
		add := func(kind string, names []string, table func(string) string) {
			for _, n := range names {
				targets[table(n)] = true
				for _, site := range trashSites(reg, trashItem{Kind: kind, Name: n, ID: "x"}) {
					covered[strings.ToLower(site.table+"."+site.where[0].Column+">"+table(n))] = true
				}
			}
		}
		add("catalog", sortedKeys(reg.Catalogs), postgres.CatalogTable)
		add("document", sortedKeys(reg.Documents), postgres.DocumentTable)
		checked := 0
		for _, st := range ddl.Statements() {
			m := fk.FindStringSubmatch(st)
			if m == nil || !targets[m[3]] || m[2] == "doc_id" { // doc_id - hujjatning öz qatorlari
				continue
			}
			checked++
			if !covered[strings.ToLower(m[1]+"."+m[2]+">"+m[3])] {
				t.Errorf("%s: %s.%s -> %s havolasi öçirişda tekşirilmaydi", name, m[1], m[2], m[3])
			}
		}
		if checked == 0 {
			t.Errorf("%s: DDL'dan birorta FK öqilmadi", name)
		}
	}
	reg := trashRefsReg(t)
	has := func(it trashItem, table, column string) {
		t.Helper()
		for _, s := range trashSites(reg, it) {
			if s.table == table && s.where[0].Column == column {
				return
			}
		}
		t.Errorf("%s.%s: %s.%s tekşirilmaydi", it.Kind, it.Name, table, column)
	}
	has(trashItem{Kind: "document", Name: "Order"}, postgres.RegisterTable("Debts"), "document")
	has(trashItem{Kind: "catalog", Name: "Brands"}, postgres.CatalogTable("Items"), "props")
	has(trashItem{Kind: "catalog", Name: "Partners"}, metadata.ConstantsTable, "our_partner")
}
