package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Xato maʼlumoti (0.58, errinfo.go): har xato turi uçun `info`, `error` va `code` özgarmagani, huquqi yöq
// foydalanuvçiga nom va son oçilmasligi.
func errInfoFS() fstest.MapFS {
	doc := func(name, kind string) string {
		return "kind: document\nname: " + name + "\nnumbering: {prefix: \"" + name[:1] + "-\", length: 4}\n" +
			"header:\n  - {name: place, type: ref, ref: Catalog.Places}\n  - {name: secret, type: string, length: 20}\n" +
			"tabular_sections:\n  rows:\n    - {name: item, type: ref, ref: Catalog.Items}\n    - {name: quantity, type: decimal, precision: 18, scale: 3}\n" +
			"post_registers: [Stock]\nscript_inline: |\n  for row in rows {\n      movements.Stock.add({movement_kind: \"" + kind + "\", place: header.place, item: row.item, quantity: decimal(row.quantity)})\n  }\n"
	}
	role := func(name, extra string) string {
		return "kind: role\nname: " + name + "\npermissions:\n  catalogs:\n    Items: [read, write]\n  documents:\n    Sale: [read, write, post]\n    Receipt: [write, post]\n" + extra
	}
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	return fstest.MapFS{
		"catalogs/items.yaml":  f("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: kind, type: enum, values: [goods, service]}\n"),
		"catalogs/places.yaml": f("kind: catalog\nname: Places\nattributes:\n  - {name: title, type: string, length: 50}\n"),
		"registers/stock.yaml": f("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - {name: place, type: ref, ref: Catalog.Places}\n  - {name: item, type: ref, ref: Catalog.Items}\n" +
			"sequence: true\nlock_order: [place, item]\nresources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3, non_negative: true}\n"),
		"documents/receipt.yaml": f(doc("Receipt", "receipt")),
		"documents/sale.yaml":    f(doc("Sale", "expense")),
		// Registrni körmaydi; Receipt'ni öqiy olmaydi; sotuvdagi secret maydoni yaşirin.
		"roles/blind.yaml": f(role("Blind", "hidden_fields:\n  documents:\n    Sale: [secret]\n")),
		// Registrni köradi, lekin Places maʼlumotnomasini - yöq.
		"roles/half.yaml": f(role("Half", "  registers:\n    Stock: [read]\n")),
		// Registrda faqat öz tovari qatorlari.
		"roles/rowed.yaml": f(role("Rowed", "  registers:\n    Stock: [read]\nrow_access:\n  registers:\n    Stock:\n      - {field: item, user_attr: item}\n")),
	}
}

func errInfoReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(errInfoFS(), ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_ErrorInfo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runErrorInfo(t, testServerSQLiteReg(t, errInfoReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func TestIntegration_ErrorInfo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runErrorInfo(t, testServerPostgresReg(t, errInfoReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func runErrorInfo(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/"
	const pw = "correct-horse-1"
	token := ""
	call := func(method, path string, body any) (int, map[string]any) {
		t.Helper()
		return rbacCall(t, method, base+path, token, body)
	}
	part := func(b map[string]any, key string) map[string]any {
		t.Helper()
		info, _ := b["info"].(map[string]any)
		m, _ := info[key].(map[string]any)
		if m == nil {
			t.Fatalf("info.%s yöq: %v", key, b)
		}
		return m
	}
	mk := func(path string, body map[string]any) string {
		t.Helper()
		code, b := call("POST", path, body)
		if code != http.StatusCreated {
			t.Fatalf("%s: %d %v", path, code, b)
		}
		return b["id"].(string)
	}
	place := mk("catalogs/Places", map[string]any{"title": "Asosiy"})
	item := mk("catalogs/Items", map[string]any{"title": "Un", "kind": "goods"})
	docBody := func(qty string) map[string]any {
		return map[string]any{"header": map[string]any{"place": place, "secret": "x"}, "sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": qty}}}}
	}

	// Töldirilmagan maydonlar: sarlavha, qator, maʼlumotnoma.
	code, b := call("POST", "documents/Sale", map[string]any{"header": map[string]any{"place": place}, "sections": map[string]any{}})
	if f := part(b, "field"); code != 400 || b["code"] != "invalid_request" || !strings.Contains(b["error"].(string), `header maydoni "secret" berilmagan`) ||
		f["group"] != "documents" || f["object"] != "Sale" || f["field"] != "secret" || f["reason"] != "required" || f["row"] != nil {
		t.Errorf("sarlavha maydoni: %d %v", code, b)
	}
	rows := []map[string]any{{"item": item, "quantity": "1"}, {"item": item, "quantity": "1"}, {"item": item}}
	_, b = call("POST", "documents/Sale", map[string]any{"header": map[string]any{"place": place, "secret": "x"}, "sections": map[string]any{"rows": rows}})
	if f := part(b, "field"); f["section"] != "rows" || f["row"] != 3.0 || f["field"] != "quantity" || f["reason"] != "required" || !strings.Contains(b["error"].(string), `rows[2]: maydon "quantity" berilmagan`) {
		t.Errorf("qator maydoni: %v", b)
	}
	_, b = call("POST", "catalogs/Items", map[string]any{"kind": "goods"})
	if f := part(b, "field"); f["group"] != "catalogs" || f["object"] != "Items" || f["field"] != "title" || b["error"] != `maydon "title" berilmagan` {
		t.Errorf("maʼlumotnoma maydoni: %v", b)
	}
	// Notögri qiymat va yöq yozuvga havola.
	_, b = call("POST", "catalogs/Items", map[string]any{"title": "x", "kind": "boşqa"})
	if f := part(b, "field"); f["field"] != "kind" || f["reason"] != "invalid" {
		t.Errorf("notögri qiymat: %v", b)
	}
	bad := docBody("1")
	bad["header"].(map[string]any)["place"] = "01900000-0000-7000-8000-000000000001"
	_, b = call("POST", "documents/Sale", bad)
	if f := part(b, "field"); b["code"] != "bad_reference" || f["object"] != "Sale" || f["field"] != "place" || f["reason"] != "bad_ref" {
		t.Errorf("yöq yozuvga havola: %v", b)
	}

	// Yetişmovçilik.
	receipt := mk("documents/Receipt", docBody("5"))
	if code, b := call("POST", "documents/Receipt/"+receipt+"/post", map[string]any{"period": "2026-03-01T10:00:00Z"}); code != 200 {
		t.Fatalf("kirim: %d %v", code, b)
	}
	over := mk("documents/Sale", docBody("7.5"))
	overPost := func() (int, map[string]any) {
		t.Helper()
		return call("POST", "documents/Sale/"+over+"/post", map[string]any{"period": "2026-03-02T10:00:00Z"})
	}
	code, b = overPost()
	sh := part(b, "shortage")
	dims, _ := sh["dims"].([]any)
	if code != 422 || b["code"] != "insufficient_stock" || !strings.Contains(b["error"].(string), "(non_negative)") || sh["register"] != "Stock" || sh["resource"] != "quantity" ||
		trimDec(sh["missing"].(string)) != "2.5" || len(dims) != 2 {
		t.Fatalf("yetişmovçilik: %d %v", code, b)
	}
	if d := dims[0].(map[string]any); d["name"] != "place" || d["value"] != place {
		t.Errorf("ölçovlar registr tartibida bölişi kerak: %v", dims)
	}

	// Tösiq bölgan keyingi hujjat.
	sale := mk("documents/Sale", docBody("1"))
	if code, b := call("POST", "documents/Sale/"+sale+"/post", map[string]any{"period": "2026-03-03T10:00:00Z"}); code != 200 {
		t.Fatalf("sotuv: %d %v", code, b)
	}
	code, b = call("POST", "documents/Receipt/"+receipt+"/unpost", nil)
	if d := part(b, "document"); code != 409 || b["code"] != "later_document" || d["name"] != "Sale" || d["id"] != sale || d["number"] == nil || d["date"] == nil {
		t.Errorf("keyingi hujjat: %d %v", code, b)
	}

	// Yopilgan davr.
	if code, b := call("PUT", "settings/lock-date", map[string]any{"date": "2026-01-31"}); code != 200 {
		t.Fatalf("lock-date: %d %v", code, b)
	}
	locked := docBody("1")
	locked["header"].(map[string]any)["date"] = "2026-01-15T10:00:00Z"
	_, b = call("POST", "documents/Receipt", locked)
	if b["id"] != nil { // qoralama saqlanadi, ötkaziş rad etiladi
		_, b = call("POST", "documents/Receipt/"+b["id"].(string)+"/post", map[string]any{})
	}
	info, _ := b["info"].(map[string]any)
	if b["code"] != "period_locked" || info["lock_date"] != "2026-01-31" || info["doc_date"] != "2026-01-15" {
		t.Errorf("yopilgan davr: %v", b)
	}

	// Huquqlar.
	call("POST", "users", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, ts.URL, "boss", pw)
	token = admin
	other := mk("catalogs/Items", map[string]any{"title": "Guruç", "kind": "goods"})
	login := func(role string, attrs map[string]string) string {
		t.Helper()
		token = admin
		if code, b := call("POST", "users", map[string]any{"name": "u" + role, "password": pw, "roles": []string{role}, "attrs": attrs}); code != http.StatusCreated {
			t.Fatalf("user: %d %v", code, b)
		}
		token = rbacLogin(t, ts.URL, "u"+role, pw)
		return token
	}
	restricted := func(what string, b map[string]any, keys ...string) {
		t.Helper()
		info, _ := b["info"].(map[string]any)
		if info["restricted"] != true {
			t.Errorf("%s: restricted kutilgandi: %v", what, b)
		}
		for _, k := range keys {
			if info[k] != nil {
				t.Errorf("%s: info.%s oçilib qoldi: %v", what, k, info[k])
			}
		}
	}

	login("Blind", nil)
	_, b = overPost()
	if b["code"] != "insufficient_stock" {
		t.Fatalf("Blind: %v", b)
	}
	restricted("registr körinmaydi", b, "shortage")
	// Hisobot formasi: şu xatoning matni ham berilmaydi, kodi esa bor.
	_, sup := call("GET", "support/info?incident="+b["incident"].(string), nil)
	if in, _ := sup["incident"].(map[string]any); in == nil || in["message"] != "" || in["code"] != b["incident"] {
		t.Errorf("support/info: %v", sup["incident"])
	}
	noSecret := docBody("1")
	delete(noSecret["header"].(map[string]any), "secret")
	_, b = call("POST", "documents/Sale", noSecret)
	restricted("yaşirin maydon", b)
	if f := part(b, "field"); f["field"] != nil || f["reason"] != "required" {
		t.Errorf("yaşirin maydon nomi oçildi: %v", f)
	}

	// O164: xato matnini uni olgan foydalanuvçi va administrator köradi, boşqa foydalanuvçi uçun kod yöqdek.
	_, b = call("GET", "documents/Sale/00000000-0000-0000-0000-00000000000a", nil)
	own, _ := b["incident"].(string)
	lost := incidents.add(incident{Status: 500, Message: "sirli", Stack: "goroutine 1"}) // kimniki ekani nomaʼlum (panic)
	incidentText := func(code string) any {
		_, sup := call("GET", "support/info?incident="+code, nil)
		in, _ := sup["incident"].(map[string]any)
		return in["message"]
	}
	if got := incidentText(own); got == nil || got == "" {
		t.Errorf("öz xatosi matni berilmadi: %v (%v)", got, b)
	}
	if got := incidentText(lost); got != "" {
		t.Errorf("egasi nomaʼlum xato matni: %v", got)
	}

	login("Half", nil)
	if got := incidentText(own); got != nil {
		t.Errorf("boşqa foydalanuvçining xatosi oçildi: %v", got)
	}
	half := token
	token = admin
	if incidentText(own) == nil || incidentText(lost) != "sirli" {
		t.Error("administrator hamma xatoni körişi kerak")
	}
	token = half
	_, b = overPost()
	if ds := part(b, "shortage")["dims"].([]any); len(ds) != 1 || ds[0].(map[string]any)["name"] != "item" {
		t.Errorf("körinmaydigan maʼlumotnoma ölçovi tuşib qolişi kerak: %v", ds)
	}

	login("Rowed", map[string]string{"item": other})
	_, b = overPost()
	restricted("begona qator", b, "shortage")

	token = admin
	if _, b = overPost(); b["info"].(map[string]any)["restricted"] != nil {
		t.Errorf("administratorga hammasi oçiq: %v", b)
	}
}

// Qayta ötkaziş natijasida ham (late, failed_list) `info` bor; reject() matni özgarişsiz.
func TestSQLite_ErrorInfoRepost(t *testing.T) {
	fs := errInfoFS()
	fs["documents/sale.yaml"].Data = []byte(strings.Replace(string(fs["documents/sale.yaml"].Data), "script_inline: |\n", "script_inline: |\n  if header.secret == \"stop\" {\n      reject(\"Muallif matni\")\n  }\n", 1))
	reg, err := metadata.LoadFS(fs, ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, nil, nil)
	base := ts.URL + "/api/v1/"
	mk := func(path string, body map[string]any) string {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, base+path, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", path, resp.StatusCode, b)
		}
		return b["id"].(string)
	}
	place := mk("catalogs/Places", map[string]any{"title": "Asosiy"})
	item := mk("catalogs/Items", map[string]any{"title": "Un", "kind": "goods"})
	doc := func(kind, date, qty string) string {
		t.Helper()
		id := mk("documents/"+kind, map[string]any{"header": map[string]any{"place": place, "secret": "x", "date": date}, "sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": qty}}}})
		if resp, b := doJSON(t, http.MethodPost, base+"documents/"+kind+"/"+id+"/post", map[string]any{}); resp.StatusCode != 200 {
			t.Fatalf("%s: %d %v", kind, resp.StatusCode, b)
		}
		return id
	}
	doc("Receipt", "2026-03-10T15:00:00Z", "5")
	early := doc("Sale", "2026-03-10T10:00:00Z", "4")                                                                // kirimdan oldin: joriy qoldiq yetadi
	_, res := doJSON(t, http.MethodPost, base+"repost", map[string]any{"from": "2026-03-01T00:00:00Z", "all": true}) // Stock - oddiy qoldiq, tor navbatga kirmaydi
	late, _ := res["late"].([]any)
	if len(late) != 1 {
		t.Fatalf("late: %v", res)
	}
	l := late[0].(map[string]any)
	info, _ := l["info"].(map[string]any)
	if sh, _ := info["shortage"].(map[string]any); l["id"] != early || l["code"] != "insufficient_stock" || sh == nil || trimDec(sh["missing"].(string)) != "4" {
		t.Errorf("late info: %v", l)
	}
	// Saqlangan oxirgi natijada ham.
	_, st := doJSON(t, http.MethodGet, base+"repost", nil)
	if ls := st["last"].(map[string]any)["late"].([]any); ls[0].(map[string]any)["info"] == nil {
		t.Errorf("last.late info: %v", ls)
	}
	stop := mk("documents/Sale", map[string]any{"header": map[string]any{"place": place, "secret": "stop"}, "sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": "1"}}}})
	if _, b := doJSON(t, http.MethodPost, base+"documents/Sale/"+stop+"/post", map[string]any{}); b["code"] != "rejected" || b["error"] != "Muallif matni" {
		t.Errorf("reject matni özgardi: %v", b)
	}
}

// Import qatorlari: qiymat xatosi - barqaror kod, boşqa xato (skript, davr, maydon) - `cause`; matn avvalgidek.
func TestSQLite_ErrorInfoImport(t *testing.T) {
	ts := testServerSQLiteReg(t, errInfoReg(t), nil, nil)
	imp := func(rows ...map[string]string) []map[string]any {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items/import", map[string]any{"rows": rows, "key": "title"})
		if resp.StatusCode != http.StatusBadRequest || b["code"] != "invalid_request" {
			t.Fatalf("import: %d %v", resp.StatusCode, b)
		}
		var out []map[string]any
		for _, e := range b["errors"].([]any) {
			out = append(out, e.(map[string]any))
		}
		return out
	}
	got := imp(map[string]string{"title": "Un", "kind": "goods"}, map[string]string{"title": "Un", "kind": "goods"},
		map[string]string{"title": "Guruç", "kind": "yoq"}, map[string]string{"title": "Şakar"}, map[string]string{"boşqa": "1"})
	want := []struct {
		row         float64
		field, code string
	}{{2, "title", "duplicate"}, {3, "kind", "not_enum"}, {4, "kind", "required"}, {5, "boşqa", "unknown_field"}}
	if len(got) != len(want) {
		t.Fatalf("xatolar: %v", got)
	}
	for i, w := range want {
		if g := got[i]; g["row"] != w.row || g["field"] != w.field || g["code"] != w.code || g["error"] == "" {
			t.Errorf("%d: %v, kutilgan %+v", i, g, w)
		}
	}
	if got[0]["same"] != 1.0 {
		t.Errorf("takror qator raqami: %v", got[0])
	}
}
