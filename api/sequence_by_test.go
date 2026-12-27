package api

import (
	"fmt"
	"math/rand"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Ketma-ketlik ölçov böyiça (`sequence_by: [warehouse]`, 0.59): bitta ombordagi orqa sanali hujjat faqat şu omborga boğliq
// hujjatlarni eskirtiradi, qayta ötkaziş ham faqat şularga tegadi. Notögri tomonga xato bölmasligi kerak: tuşib qolgan
// hujjat eskirgan tannarx bilan jimgina qoladi - şuning uçun oxirida tasodifiy hujjatlarda töliq qayta ötkaziş bilan soliştiriladi.
func sequenceByFS() fstest.MapFS {
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	cat := func(name string) *fstest.MapFile {
		return f("kind: catalog\nname: " + name + "\nattributes:\n  - {name: title, type: string, length: 50}\n")
	}
	ref := func(names ...string) string {
		out := "header:\n"
		for _, n := range names {
			target := "Catalog.Warehouses"
			if n == "item" {
				target = "Catalog.Items"
			}
			out += "  - {name: " + n + ", type: ref, ref: " + target + ", optional: " + fmt.Sprint(n == "second") + "}\n"
		}
		return out + "  - {name: quantity, type: decimal, precision: 18, scale: 3}\n  - {name: note, type: string, length: 36, optional: true}\n"
	}
	doc := func(name, head, regs, script string) *fstest.MapFile {
		return f("kind: document\nname: " + name + "\n" + head + "post_registers: [" + regs + "]\nscript_inline: |\n  " + strings.ReplaceAll(script, "\n", "\n  ") + "\n")
	}
	take := func(wh, each string) string { // FIFO: partiya nomi böyiça birinçisidan boşlab
		return "left := decimal(header.quantity)\nfor b in balances.Batches.list({warehouse: " + wh + ", item: header.item}) {\n" +
			"    if left <= decimal(\"0\") || b.quantity <= decimal(\"0\") { continue }\n    q := left\n    if q > b.quantity { q = b.quantity }\n" +
			"    movements.Batches.add({movement_kind: \"expense\", warehouse: " + wh + ", item: header.item, batch: b.batch, quantity: q})\n" + each +
			"    left = left - q\n}\nif left > decimal(\"0\") { reject(\"partiya yetmadi\") }"
	}
	return fstest.MapFS{
		"catalogs/items.yaml":      cat("Items"),
		"catalogs/warehouses.yaml": cat("Warehouses"),
		"registers/batches.yaml": f("kind: register\nname: Batches\ntype: balance\ndimensions:\n  - {name: warehouse, type: ref, ref: Catalog.Warehouses}\n" +
			"  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: batch, type: string, length: 36}\nlock_order: [warehouse, item, batch]\nlock_by: [warehouse, item]\n" +
			"sequence_by: [warehouse]\nresources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3, non_negative: true}\n"),
		"registers/cash.yaml": f("kind: register\nname: Cash\ntype: balance\ndimensions:\n  - {name: box, type: string, length: 10}\nlock_order: [box]\n" +
			"resources:\n  - {name: amount, type: decimal, precision: 18, scale: 3}\n"),
		"documents/receipt.yaml": doc("Receipt", ref("warehouse", "item"), "Batches",
			`movements.Batches.add({movement_kind: "receipt", warehouse: header.warehouse, item: header.item, batch: header.note, quantity: decimal(header.quantity)})`),
		"documents/sale.yaml": doc("Sale", ref("warehouse", "item"), "Batches", take("header.warehouse", "")),
		"documents/transfer.yaml": doc("Transfer", ref("warehouse", "second", "item"), "Batches",
			take("header.warehouse", "    movements.Batches.add({movement_kind: \"receipt\", warehouse: header.second, item: header.item, batch: b.batch, quantity: q})\n")),
		// Birinçi omborda yetmasa ikkinçisidan oladi: qayta ötkazilganda boşqa omborga yozişi mumkin.
		"documents/flexible.yaml": doc("Flexible", ref("warehouse", "second", "item"), "Batches", "wh := header.warehouse\nsum := decimal(\"0\")\n"+
			"for b in balances.Batches.list({warehouse: wh, item: header.item}) { sum = sum + b.quantity }\nif sum < decimal(header.quantity) { wh = header.second }\n"+take("wh", "")),
		// Hamma ombor qoldiğini sörov bilan öqiydi: bitta guruhga ajratib bölmaydi.
		"documents/stats.yaml": doc("Stats", ref("warehouse", "item"), "Cash",
			"n := 0\nfor r in query.run(`SELECT b.quantity AS q FROM Register.Batches AS b`, {}) { n += 1 }\nmovements.Cash.add({movement_kind: \"receipt\", box: \"n\", amount: decimal(string(n))})"),
	}
}

type groupEnv struct {
	*repostEnv
	wh map[string]string
}

func newGroupEnv(t *testing.T, open groupServer) *groupEnv {
	t.Helper()
	reg, err := metadata.LoadFS(sequenceByFS(), ".")
	if err != nil {
		t.Fatal(err)
	}
	var srv *Server
	ts := open(t, reg, func(s *Server) { srv = s })
	e := &groupEnv{repostEnv: newRepostEnv(t, ts, srv), wh: map[string]string{}}
	for _, n := range []string{"A", "B", "C"} {
		e.wh[n] = e.create("catalogs/Warehouses", map[string]any{"title": "Ombor " + n})
	}
	return e
}

type groupServer func(*testing.T, *metadata.SchemaRegistry, func(*Server)) *httptest.Server

// at - yanvarning day-kuni, soat 09:00 (kasr - keyinroq); wh - "A" yoki "A>B" (köçiriş, ikkinçi ombor).
func (e *groupEnv) post(doc, wh, qty string, day int, batch string) string {
	e.t.Helper()
	first, second, two := strings.Cut(wh, ">")
	head := map[string]any{"warehouse": e.wh[first], "item": e.item, "quantity": qty, "note": batch, "date": fmt.Sprintf("2026-01-%02dT09:00:00Z", day)}
	if two {
		head["second"] = e.wh[second]
	}
	id := e.create("documents/"+doc, map[string]any{"header": head})
	if code, b := e.call("POST", "documents/"+doc+"/"+id+"/post", map[string]any{}); code != 200 {
		e.t.Fatalf("%s %s %d: %d %v", doc, wh, day, code, b)
	}
	return id
}

// moves - hujjat harakatlari: "A 01 -5" (ombor, partiya, miqdor), tartiblangan.
func (e *groupEnv) moves(id string) string {
	e.t.Helper()
	recs, err := e.srv.Store.Find(e.t.Context(), storage.Query{Table: "register_batches", Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}})
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, r := range recs {
		sign := "+"
		if r.Fields["movement_kind"] == "expense" {
			sign = "-"
		}
		name := "?"
		for n, id := range e.wh {
			if r.Fields["warehouse"] == id {
				name = n
			}
		}
		qty, _, _ := strings.Cut(fmt.Sprint(r.Fields["quantity"]), ".")
		out = append(out, fmt.Sprintf("%s %v %s%s", name, r.Fields["batch"], sign, qty))
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

// groups - holatdagi buzilgan guruhlar: "A 01-05" (ombor, sana) yoki "*" (hammasi).
func (e *groupEnv) groups() string {
	e.t.Helper()
	_, st := e.call("GET", "repost", nil)
	if st["sequence_from"] == nil {
		return ""
	}
	list, _ := st["sequence_keys"].([]any)
	if len(list) == 0 {
		return "*"
	}
	var out []string
	for _, k := range list {
		k := k.(map[string]any)
		dims, _ := k["dims"].([]any)
		if len(dims) == 0 {
			out = append(out, fmt.Sprintf("%v hammasi %s", k["register"], fmt.Sprint(k["from"])[5:10]))
			continue
		}
		d := dims[0].(map[string]any)
		out = append(out, strings.TrimPrefix(fmt.Sprint(d["title"]), "Ombor ")+" "+fmt.Sprint(k["from"])[5:10])
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

func (e *groupEnv) repost(body map[string]any, want int) map[string]any {
	e.t.Helper()
	code, res := e.call("POST", "repost", body)
	if code != 200 || res["done"] != true {
		e.t.Fatalf("qayta ötkaziş %v: %d %v", body, code, res)
	}
	if want >= 0 && res["reposted"] != float64(want) {
		e.t.Errorf("qayta ötkaziş %v: %v ta, kutilgan %d", body, res["reposted"], want)
	}
	return res
}

func (e *groupEnv) want(what, got, want string) {
	e.t.Helper()
	if got != want {
		e.t.Errorf("%s = %q, kutilgan %q", what, got, want)
	}
}

func sqliteGroup(t *testing.T, reg *metadata.SchemaRegistry, use func(*Server)) *httptest.Server {
	return testServerSQLiteReg(t, reg, nil, use)
}

func postgresGroup(t *testing.T, reg *metadata.SchemaRegistry, use func(*Server)) *httptest.Server {
	return testServerPostgresReg(t, reg, nil, use)
}

func TestSQLite_SequenceBy(t *testing.T)      { runSequenceBy(t, sqliteGroup) }
func TestIntegration_SequenceBy(t *testing.T) { runSequenceBy(t, postgresGroup) }

func runSequenceBy(t *testing.T, open groupServer) {
	base := func(t *testing.T) *groupEnv { // ikki omborda bir xil qoldiq
		e := newGroupEnv(t, open)
		e.post("Receipt", "A", "100", 2, "02")
		e.post("Receipt", "B", "100", 2, "02")
		return e
	}

	t.Run("boşqa omborga tegilmaydi", func(t *testing.T) {
		e := base(t)
		a, b := e.post("Sale", "A", "5", 10, ""), e.post("Sale", "B", "5", 10, "")
		version := e.get("Sale", b)["version"]
		e.want("belgi yöq", e.groups(), "")
		e.post("Receipt", "A", "3", 1, "01")
		e.want("guruh", e.groups(), "A 01-01")
		e.post("Receipt", "B", "3", 3, "00")
		e.want("ikki guruh, har biri öz sanasidan", e.groups(), "A 01-01, B 01-03")
		e.repost(map[string]any{"from": "2026-01-01T09:00:00Z"}, 5) // B dan 3-yanvardan oldingi kirimga tegilmaydi
		e.want("A sotuvi", e.moves(a), "A 01 -3, A 02 -2")
		e.want("B sotuvi", e.moves(b), "B 00 -3, B 02 -2")
		e.want("tiklandi", e.groups(), "")
		version = e.get("Sale", b)["version"]
		e.post("Receipt", "A", "1", 1, "00")
		e.repost(map[string]any{}, 4)
		e.want("A sotuvi yana", e.moves(a), "A 00 -1, A 01 -3, A 02 -1")
		if got := e.get("Sale", b)["version"]; got != version {
			t.Errorf("B sotuviga tegildi: %v -> %v", version, got)
		}
	})

	t.Run("köçiriş ikkinçi omborni ham eskirtiradi", func(t *testing.T) {
		e := base(t)
		early := e.post("Sale", "B", "1", 5, "")
		tr := e.post("Transfer", "A>B", "4", 10, "")
		late := e.post("Sale", "B", "2", 12, "")
		e.post("Receipt", "C", "1", 13, "01") // A va B ga aloqasiz
		version := e.get("Sale", early)["version"]
		e.post("Receipt", "A", "4", 1, "01")
		e.want("guruh", e.groups(), "A 01-01")
		e.repost(map[string]any{}, 4) // ikki kirim, köçiriş, 12-yanvar sotuvi
		e.want("köçiriş", e.moves(tr), "A 01 -4, B 01 +4")
		e.want("keyingi B sotuvi", e.moves(late), "B 01 -2")
		if got := e.get("Sale", early)["version"]; got != version {
			t.Error("köçirişdan oldingi B sotuviga tegildi")
		}
		e.want("tiklandi", e.groups(), "")
	})

	t.Run("hamma guruhni öqiydigan hujjat", func(t *testing.T) {
		e := base(t)
		a := e.post("Sale", "A", "5", 10, "")
		e.post("Stats", "A", "1", 11, "")
		e.post("Sale", "B", "5", 12, "") // Stats dan keyin: u öqiydigan qoldiqqa kiradi
		before := e.post("Sale", "B", "5", 9, "")
		version := e.get("Sale", before)["version"]
		if e.groups() != "" {
			e.repost(map[string]any{}, -1)
			version = e.get("Sale", before)["version"]
		}
		e.post("Receipt", "A", "3", 1, "01")
		e.repost(map[string]any{}, 5) // 2 kirim, A sotuvi, Stats, 12-yanvar B sotuvi
		e.want("A sotuvi", e.moves(a), "A 01 -3, A 02 -2")
		if got := e.get("Sale", before)["version"]; got != version {
			t.Error("Stats dan oldingi B sotuviga tegildi")
		}
	})

	t.Run("sanagaça", func(t *testing.T) {
		e := base(t)
		one, two := e.post("Sale", "A", "2", 10, ""), e.post("Sale", "A", "2", 20, "")
		b := e.post("Sale", "B", "2", 15, "")
		version := e.get("Sale", b)["version"]
		e.post("Receipt", "A", "3", 1, "01")
		e.repost(map[string]any{"to": "2026-01-12"}, 3)
		e.want("birinçi", e.moves(one), "A 01 -2")
		e.want("keyingisi hali eski", e.moves(two), "A 02 -2")
		e.want("belgi A ning keyingi hujjatiga suriladi", e.groups(), "A 01-20")
		e.repost(map[string]any{}, 1)
		e.want("ikkinçi", e.moves(two), "A 01 -1, A 02 -1")
		e.want("tiklandi", e.groups(), "")
		if got := e.get("Sale", b)["version"]; got != version {
			t.Error("B ga tegildi")
		}
	})

	t.Run("guruhlar nomaʼlum bölsa butun baza", func(t *testing.T) {
		for name, edit := range map[string]map[string]string{
			"eski belgi":               {storage.SettingSequenceKeys: ""},
			"belgi boşqa sana bilan":   {storage.SettingSequenceFrom: "2026-01-01T08:00:00Z"},
			"yozuv buzilgan":           {storage.SettingSequenceKeys: "{"},
			"ölçov almaştirilgan":      {storage.SettingSequenceKeys: `{"from":"2026-01-01T09:00:00Z","keys":[{"register":"Batches","dims":{"item":"x"},"from":"2026-01-01T09:00:00Z"}]}`},
			"registr olib taşlangan":   {storage.SettingSequenceKeys: `{"from":"2026-01-01T09:00:00Z","keys":[{"register":"Old","dims":{"warehouse":"x"},"from":"2026-01-01T09:00:00Z"}]}`},
			"guruh erta sana bilan":    {storage.SettingSequenceKeys: `{"from":"2026-01-01T09:00:00Z","keys":[]}`},
			"foydalanuvçi hammasini":   nil,
			"foydalanuvçi oldingi kun": nil,
		} {
			e := base(t)
			e.post("Sale", "A", "2", 10, "")
			e.post("Sale", "B", "2", 10, "")
			e.post("Receipt", "A", "3", 1, "01")
			for k, v := range edit {
				if err := e.srv.Store.(storage.SettingsStore).SetSetting(t.Context(), k, v); err != nil {
					t.Fatal(err)
				}
			}
			body := map[string]any{}
			switch name {
			case "foydalanuvçi hammasini":
				body["all"] = true
			case "foydalanuvçi oldingi kun":
				body["from"] = "2025-12-31T00:00:00Z"
			}
			if edit != nil {
				e.want(name, e.groups(), "*")
			}
			e.repost(body, 5)
			e.want(name+": tiklandi", e.groups(), "")
		}
	})

	// Qayta ötkazilgan hujjat boşqa omborga yozib yubordi: u yerdagi keyingi hujjatlar endi eskirdi, belgi şularga qoladi.
	t.Run("harakat boşqa guruhga ötdi", func(t *testing.T) {
		e := newGroupEnv(t, open)
		e.post("Receipt", "A", "10", 2, "02")
		e.post("Receipt", "B", "4", 2, "01")
		e.post("Receipt", "B", "100", 3, "02")
		fl, late := e.post("Flexible", "A>B", "4", 10, ""), e.post("Sale", "B", "4", 12, "")
		e.want("avval A dan", e.moves(fl), "A 02 -4")
		// Orqa sanali çiqimdan keyin A da 4 ta qoladi, 10-yanvardagi hujjatga esa endi 7 ta kerak (keyin tahrirlangan).
		e.post("Sale", "A", "6", 5, "")
		e.want("guruh", e.groups(), "A 01-05")
		if err := e.srv.Store.Update(t.Context(), "document_flexible", fl, map[string]any{"quantity": "7"}, -1); err != nil {
			t.Fatal(err)
		}
		e.repost(map[string]any{}, -1)
		e.want("endi B dan, keyingi sotuv yeb qöygan partiyasiz", e.moves(fl), "B 02 -7")
		e.want("B dagi keyingisi eskirdi", e.groups(), "B 01-10")
		e.repost(map[string]any{}, 2)
		e.want("öz partiyasini oldi", e.moves(fl), "B 01 -4, B 02 -3")
		e.want("B sotuvi", e.moves(late), "B 02 -4")
		e.want("tiklandi", e.groups(), "")
	})

	t.Run("töxtaş va davom ettiriş", func(t *testing.T) {
		e := base(t)
		stuck, after := e.post("Sale", "A", "2", 10, ""), e.post("Sale", "A", "2", 20, "")
		b := e.post("Sale", "B", "2", 15, "")
		version := e.get("Sale", b)["version"]
		e.post("Receipt", "A", "3", 1, "01")
		if err := e.srv.Store.Update(t.Context(), "document_sale", stuck, map[string]any{"quantity": "5000"}, -1); err != nil {
			t.Fatal(err)
		}
		code, res := e.call("POST", "repost", map[string]any{})
		if code != 200 || res["done"] != false || res["pending"] != float64(1) {
			t.Fatalf("töxtaşi kerak edi: %d %v", code, res)
		}
		e.want("belgi faqat A da", e.groups(), "A 01-10")
		if err := e.srv.Store.Update(t.Context(), "document_sale", stuck, map[string]any{"quantity": "2"}, -1); err != nil {
			t.Fatal(err)
		}
		e.repost(map[string]any{"continue": true}, 2)
		e.want("tuzatilgani", e.moves(stuck), "A 01 -2")
		e.want("keyingisi", e.moves(after), "A 01 -1, A 02 -1")
		e.want("tiklandi", e.groups(), "")
		if got := e.get("Sale", b)["version"]; got != version {
			t.Error("B ga tegildi")
		}
	})

	t.Run("bekor qiliş", func(t *testing.T) {
		e := base(t)
		e.post("Receipt", "A", "3", 1, "01")
		first := e.post("Sale", "A", "3", 10, "") // 01 partiyani töliq oldi
		next := e.post("Sale", "A", "2", 12, "")
		e.post("Sale", "B", "2", 12, "")
		if code, b := e.call("POST", "documents/Sale/"+first+"/unpost", nil); code != 204 {
			t.Fatalf("bekor qiliş: %d %v", code, b)
		}
		e.want("guruh", e.groups(), "A 01-10")
		e.repost(map[string]any{}, 1)
		e.want("A sotuvi", e.moves(next), "A 01 -2")
	})
}

// Bir vaqtda ötkazilgan hujjatlar bir-birining belgisini öçirib yubormaydi: tuşib qolgan guruh jimgina eskirgan qolardi.
func TestSQLite_SequenceByParallel(t *testing.T)      { runSequenceByParallel(t, sqliteGroup) }
func TestIntegration_SequenceByParallel(t *testing.T) { runSequenceByParallel(t, postgresGroup) }

func runSequenceByParallel(t *testing.T, open groupServer) {
	e := newGroupEnv(t, open)
	const n = 12
	var ids []string
	for i := range n {
		name := fmt.Sprintf("P%02d", i)
		e.wh[name] = e.create("catalogs/Warehouses", map[string]any{"title": "Ombor " + name})
		e.post("Receipt", name, "9", 2, "02")
		e.post("Sale", name, "1", 10, "")
		ids = append(ids, e.create("documents/Receipt", map[string]any{"header": map[string]any{"warehouse": e.wh[name], "item": e.item, "quantity": "1", "note": "01", "date": "2026-01-01T09:00:00Z"}}))
	}
	done := make(chan int, n)
	for _, id := range ids {
		go func() {
			resp, _ := doJSON(t, "POST", e.ts.URL+"/api/v1/documents/Receipt/"+id+"/post", map[string]any{})
			done <- resp.StatusCode
		}()
	}
	for range n {
		if code := <-done; code != 200 {
			t.Errorf("ötmadi: %d", code)
		}
	}
	if got := strings.Count(e.groups(), "01-01"); got != n {
		t.Errorf("belgilangan guruhlar %d ta, kutilgan %d: %s", got, n, e.groups())
	}
}

// Tasodifiy hujjatlar: guruh böyiça qayta ötkaziş natijasi butun bazani qayta ötkaziş bilan bir xil bölişi kerak.
func TestSQLite_SequenceBySame(t *testing.T)      { runSequenceBySame(t, sqliteGroup, 8) }
func TestIntegration_SequenceBySame(t *testing.T) { runSequenceBySame(t, postgresGroup, 2) }

func runSequenceBySame(t *testing.T, open groupServer, rounds int) {
	for seed := range rounds {
		type op struct {
			doc, wh, qty, batch string
			day                 int
		}
		rnd := rand.New(rand.NewSource(int64(seed)))
		names := []string{"A", "B", "C"}
		var ops []op
		for _, w := range names {
			ops = append(ops, op{"Receipt", w, "1000", "20", 2})
		}
		for range 40 {
			w, second := names[rnd.Intn(3)], names[rnd.Intn(3)]
			o := op{doc: "Sale", wh: w, qty: fmt.Sprint(1 + rnd.Intn(6)), day: 3 + rnd.Intn(25)}
			switch r := rnd.Intn(10); {
			case r < 3:
				o.doc, o.batch = "Receipt", fmt.Sprintf("%02d", rnd.Intn(20))
			case r < 5 && second != w:
				o.doc, o.wh = "Transfer", w+">"+second
			case r == 5 && seed%2 == 1:
				o.doc = "Stats"
			}
			ops = append(ops, o)
		}
		backDay := 5 + rnd.Intn(2) // ikkala yugurişda bir xil (tasodifiy son sikl içida olinsa ssenariylar farq qilardi)
		var results [2][]string
		var count [2]float64
		for i := range results {
			e := newGroupEnv(t, open)
			var ids []string
			for _, o := range ops {
				ids = append(ids, e.post(o.doc, o.wh, o.qty, o.day, o.batch))
			}
			// Tartibga keltirib, bitta omborga orqa sanali kirim.
			if e.groups() != "" {
				e.repost(map[string]any{"all": true}, -1)
			}
			ids = append(ids, e.post("Receipt", names[seed%3], "7", backDay, "00"))
			body := map[string]any{}
			if i == 1 {
				body["all"] = true
			}
			if e.groups() == "" {
				t.Fatalf("%d: belgi qöyilmadi", seed)
			}
			count[i] = e.repost(body, -1)["reposted"].(float64)
			e.want("tiklandi", e.groups(), "")
			for _, id := range ids {
				results[i] = append(results[i], e.moves(id))
			}
		}
		if !slices.Equal(results[0], results[1]) {
			t.Errorf("%d: guruh böyiça natija boşqaça\n%q\n%q", seed, results[0], results[1])
		}
		if count[0] > count[1] || seed%2 == 0 && count[0] == count[1] {
			t.Errorf("%d: guruh böyiça %v ta, hammasi %v ta", seed, count[0], count[1])
		}
	}
}
