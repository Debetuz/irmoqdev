package api

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

func imageAccessReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	const img = "type: string, format: image, optional: true}\n"
	reg, err := metadata.LoadFS(fstest.MapFS{
		"constants/main.yaml": f("kind: constants\nconstants:\n  - {name: logo, type: string, format: image}\n"),
		"charts_of_characteristics/props.yaml": f("kind: chart_of_characteristics\nname: Props\ncharacteristics:\n  - {name: color, type: string, length: 40}\n" +
			"  - {name: scan, type: string, format: image}\n"),
		"catalogs/goods.yaml": f("kind: catalog\nname: Goods\nhistory: true\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: region, type: string, length: 5}\n" +
			"  - {name: kind, type: string, length: 5, optional: true}\n  - {name: photo, " + img + "  - {name: secret, " + img +
			"  - {name: props, type: ref, ref: ChartOfCharacteristics.Props}\n"),
		"documents/act.yaml": f("kind: document\nname: Act\nhistory: true\nheader:\n  - {name: region, type: string, length: 5}\n  - {name: photo, " + img + "  - {name: stamp, " + img +
			"tabular_sections:\n  rows:\n    - {name: note, type: string, length: 40}\n    - {name: photo, " + img +
			"    - {name: props, type: ref, ref: ChartOfCharacteristics.Props}\n    - {name: stamp, type: string, length: 40, optional: true}\n"),
		"information_registers/shelf.yaml": f("kind: information_register\nname: Shelf\ndimensions:\n  - {name: region, type: string, length: 5}\nfields:\n  - {name: plan, " + img),
		"processors/pick.yaml": f("kind: processor\nname: Pick\nparams:\n  - {name: own, type: string, format: image, optional: true}\nresult:\n  - {name: pic, type: string, format: image}\n" +
			"  - {name: mine, type: string, format: image}\nscript_inline: |\n  for r in query.privileged.run(\"SELECT g.photo AS photo FROM Catalog.Goods AS g WHERE g.title = 'Hidden'\", {}) {\n" +
			"    result.add(\"1\", {pic: r.photo, mine: params.own})\n  }\n"),
		"tasks/check.yaml": f("kind: task\nname: Check\nheader:\n  - {name: title, type: string, length: 20}\n  - {name: photo, " + img),

		"roles/reader.yaml": f("kind: role\nname: Reader\npermissions:\n  catalogs: {Goods: [read]}\n  documents: {Act: [read]}\n  info_registers: {Shelf: [read]}\n  tasks: {Check: [read]}\n"),
		"roles/writer.yaml": f("kind: role\nname: Writer\npermissions:\n  catalogs: {Goods: [write]}\n"),
		// Yozadi, lekin rasm maydonlari undan yaşirin - qöyadigan joyi yöq.
		"roles/blind.yaml": f("kind: role\nname: Blind\npermissions:\n  info_registers: {Shelf: [read, write]}\nhidden_fields:\n  info_registers: {Shelf: [plan]}\n"),
		"roles/none.yaml":  f("kind: role\nname: Nobody\npermissions:\n  charts: {}\n"),
		"roles/mask.yaml": f("kind: role\nname: Masked\npermissions:\n  catalogs: {Goods: [read]}\n  documents: {Act: [read]}\n  info_registers: {Shelf: [read]}\n" +
			"hidden_fields:\n  catalogs: {Goods: [secret]}\n  documents: {Act: [photo]}\n  info_registers: {Shelf: [plan]}\n"),
		"roles/north.yaml": f("kind: role\nname: North\npermissions:\n  catalogs: {Goods: [read]}\n  documents: {Act: [read]}\n  info_registers: {Shelf: [read]}\n  processors: {Pick: [run]}\nrow_access:\n" +
			"  catalogs: {Goods: [{field: region, value: N}]}\n  documents: {Act: [{field: region, value: N}]}\n  info_registers: {Shelf: [{field: region, value: N}]}\n"),
		// North bilan birga - ikki xil maydon böyiça YOKI: uni bitta SQL şartiga aylantirib bölmaydi.
		"roles/kindk.yaml": f("kind: role\nname: KindK\npermissions:\n  catalogs: {Goods: [read]}\nrow_access:\n  catalogs: {Goods: [{field: kind, value: K}]}\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_ImageAccess(t *testing.T) {
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	runImageAccess(t, testServerSQLiteReg(t, imageAccessReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func TestIntegration_ImageAccess(t *testing.T) {
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	runImageAccess(t, testServerPostgresReg(t, imageAccessReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

// Rasm faqat u turgan yozuv va maydonni köra oladigan foydalanuvçiga beriladi (O113): idʼni bilişning özi yetmaydi.
func runImageAccess(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/"
	const pw = "correct-horse-1"
	call := func(what, method, p, token string, body any) map[string]any {
		t.Helper()
		code, m := rbacCall(t, method, base+p, token, body)
		if code >= 300 {
			t.Fatalf("%s: %d %v", what, code, m)
		}
		return m
	}
	call("administrator", "POST", "users", "", map[string]any{"name": "imboss", "password": pw})
	admin := rbacLogin(t, ts.URL, "imboss", pw)
	user := func(name string, roles ...string) string {
		t.Helper()
		call(name, "POST", "users", admin, map[string]any{"name": name, "password": pw, "roles": roles})
		return rbacLogin(t, ts.URL, name, pw)
	}
	tokens := map[string]string{"admin": admin, "reader": user("imreader", "Reader"), "nobody": user("imnobody", "Nobody"),
		"masked": user("immasked", "Masked"), "north": user("imnorth", "North"), "mixed": user("immixed", "North", "KindK")}
	png := pngBytes(t)
	post := func(token string) (int, []byte) {
		t.Helper()
		req, _ := http.NewRequest("POST", base+"images", bytes.NewReader(png))
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b
	}
	upload := func(token string) string {
		t.Helper()
		code, b := post(token)
		var m map[string]any
		if _ = jsonUnmarshal(b, &m); code != http.StatusCreated {
			t.Fatalf("yuklaş: %d %s", code, b)
		}
		return m["id"].(string)
	}
	get := func(token, id string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest("GET", base+"images/"+id, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp
	}
	check := func(what, id string, allowed ...string) {
		t.Helper()
		ok := map[string]bool{"admin": true}
		for _, a := range allowed {
			ok[a] = true
		}
		for who, token := range tokens {
			want := http.StatusNotFound
			if ok[who] {
				want = http.StatusOK
			}
			if got := get(token, id).StatusCode; got != want {
				t.Errorf("%s, %s: %d, kutilgan %d", what, who, got, want)
			}
		}
	}
	good := func(region, kind, field, id string) {
		t.Helper()
		body := map[string]any{"title": "T", "region": region, "kind": kind}
		if field == "scan" {
			body["props"] = map[string]any{"scan": id}
		} else {
			body[field] = id
		}
		call("tovar", "POST", "catalogs/Goods", admin, body)
	}
	act := func(region, header, row string, more ...map[string]any) string {
		t.Helper()
		h := map[string]any{"region": region}
		if header != "" {
			h["photo"] = header
		}
		r := map[string]any{"note": "x", "props": map[string]any{}}
		if row != "" {
			r["photo"] = row
		}
		for _, m := range more {
			maps.Copy(r, m)
		}
		return call("hujjat", "POST", "documents/Act", admin, map[string]any{"header": h, "sections": map[string]any{"rows": []any{r}}})["id"].(string)
	}

	id := upload(admin)
	check("heç qayerda turmagan rasm", id, "reader") // hamma joyni köra oladigan uçun qidirilmaydi
	good("N", "", "photo", id)
	check("öz hududidagi tovar", id, "reader", "masked", "north", "mixed")

	id = upload(admin)
	good("S", "", "photo", id)
	check("begona hududdagi tovar", id, "reader", "masked")
	good("N", "", "photo", id) // şu rasm öz hududidagi boşqa kartoçkada ham bor
	check("ikki kartoçkadagi rasm", id, "reader", "masked", "north", "mixed")

	id = upload(admin)
	good("S", "K", "photo", id)
	check("ikki rol, ikki xil maydon", id, "reader", "masked", "mixed")

	id = upload(admin)
	good("N", "", "secret", id)
	check("yaşirin maydon", id, "reader", "north", "mixed")

	id = upload(admin)
	good("S", "", "scan", id)
	check("xususiyatdagi rasm", id, "reader", "masked")

	id = upload(admin)
	act("N", id, "")
	check("hujjat sarlavhasi", id, "reader", "north", "mixed")
	id = upload(admin)
	act("S", "", id)
	check("begona hujjat qatori", id, "reader", "masked")
	act("N", "", id)
	check("öz hujjati qatori", id, "reader", "masked", "north", "mixed")
	id = upload(admin)
	act("N", "", "", map[string]any{"props": map[string]any{"scan": id}})
	check("öz hujjati qatoridagi xususiyat", id, "reader", "masked", "north", "mixed")
	id = upload(admin)
	plain := act("N", "", "", map[string]any{"note": id, "stamp": id, "props": map[string]any{"color": id, "scan": upload(admin)}})
	check("rasm bölmagan maydon va xususiyatdagi id", id, "reader")
	call("tarix", "GET", "history/document/Act/"+plain+"/versions", tokens["north"], nil)
	check("tarixda ham faqat rasm maydoni oçiladi", id, "reader")

	id = upload(admin)
	call("registr", "POST", "info-registers/Shelf", admin, map[string]any{"region": "S", "period": "2026-12-01T00:00:00Z", "plan": id})
	check("maʼlumot registri", id, "reader")

	id = upload(admin)
	call("vazifa", "POST", "tasks/Check", admin, map[string]any{"title": "a", "photo": id})
	check("vazifa", id, "reader")

	id = upload(admin)
	call("konstanta", "PUT", "constants", admin, map[string]any{"values": map[string]any{"logo": id}, "version": 0})
	check("konstanta hammaga oçiq", id, "reader", "nobody", "masked", "north", "mixed")

	// O167: rasm qöyadigan joyi yöq hisob (faqat öqiydi yoki maydon yaşirin) bazaga rasm ham yoza olmaydi.
	tokens["writer"], tokens["blind"] = user("imwriter", "Writer"), user("imblind", "Blind")
	for who, want := range map[string]int{"reader": 403, "nobody": 403, "masked": 403, "blind": 403, "writer": 201, "north": 201, "admin": 201} {
		if code, b := post(tokens[who]); code != want { // north - rasm parametrli işlovni yurita oladi
			t.Errorf("yuklaş, %s: %d %s, kutilgan %d", who, code, b, want)
		}
	}

	id = upload(tokens["writer"]) // forma hali saqlanmagan: yuklagan kişi rasmni körişi kerak
	check("yuklagan kişi", id, "reader", "writer")
	if v := get(tokens["writer"], id).Header.Get("Vary"); !strings.Contains(v, "Authorization") {
		t.Errorf("Vary: %q - brauzer keşi rasmni boşqa foydalanuvçiga bermasin", v)
	}

	// Brauzer saqlagan nusxa ham har safar huquqdan ötadi: özgarmagan bölsa 304, huquq yöqolsa 404.
	id = upload(admin)
	card := call("tovar", "POST", "catalogs/Goods", admin, map[string]any{"title": "T", "region": "N", "photo": strings.ToUpper(id)})
	north := tokens["north"]
	first := get(north, strings.ToUpper(id)) // katta harfli id ham şu rasm
	if first.StatusCode != http.StatusOK || !strings.Contains(first.Header.Get("Cache-Control"), "no-cache") {
		t.Fatalf("birinçi oliş: %d, %q", first.StatusCode, first.Header.Get("Cache-Control"))
	}
	again := func() int {
		t.Helper()
		req, _ := http.NewRequest("GET", base+"images/"+id, nil)
		req.Header.Set("Authorization", "Bearer "+north)
		req.Header.Set("If-None-Match", first.Header.Get("ETag"))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := again(); code != http.StatusNotModified {
		t.Errorf("özgarmagan rasm: %d, kutilgan 304", code)
	}
	cardPath := "catalogs/Goods/" + card["id"].(string)
	call("rasm almaşdi", "PUT", cardPath, admin, map[string]any{"photo": "", "version": 1})
	if code := again(); code != http.StatusNotFound {
		t.Errorf("rasm kartoçkadan olingan: %d, kutilgan 404", code)
	}
	// Tarixdagi eski rasm: versiyani körgan hisobgagina oçiladi.
	call("tarix", "GET", "history/catalog/Goods/"+card["id"].(string)+"/versions", north, nil)
	if code := again(); code != http.StatusNotModified {
		t.Errorf("tarixda körsatilgan rasm: %d, kutilgan 304", code)
	}
	if code := get(tokens["masked"], id).StatusCode; code != http.StatusNotFound {
		t.Errorf("tarixni oçmagan hisob: %d, kutilgan 404", code)
	}

	// Huquq almaşsa, tarix bergan vaqtinça ruxsat ham tugaydi.
	call("rol almaşdi", "PUT", "users/imnorth", admin, map[string]any{"roles": []string{"Nobody"}})
	if code := again(); code != http.StatusNotFound {
		t.Errorf("huquqi olingan hisob: %d, kutilgan 404", code)
	}
	call("rol qaytdi", "PUT", "users/imnorth", admin, map[string]any{"roles": []string{"North"}})

	// Işlov natijasi: skript bergan rasm körinadi, foydalanuvçi özi yuborgan id esa qaytib kelgani uçun oçilmaydi.
	id, own := upload(admin), upload(admin)
	call("yopiq tovar", "POST", "catalogs/Goods", admin, map[string]any{"title": "Hidden", "region": "S", "photo": id})
	if code := get(north, id).StatusCode; code != http.StatusNotFound {
		t.Errorf("işlovgaça: %d, kutilgan 404", code)
	}
	out := call("işlov", "POST", "processors/Pick/run", north, map[string]any{"params": map[string]any{"own": own}, "mode": "preview"})
	if rows, _ := out["rows"].([]any); len(rows) != 1 {
		t.Fatalf("işlov natijasi: %v", out)
	}
	if code := get(north, id).StatusCode; code != http.StatusOK {
		t.Errorf("işlov natijasidagi rasm: %d, kutilgan 200", code)
	}
	if code := get(north, own).StatusCode; code != http.StatusNotFound {
		t.Errorf("foydalanuvçi özi yuborgan id: %d, kutilgan 404", code)
	}
}

// Vaqtinça ruxsatlar soni çegaradan oşmaydi: bitta javobda undan köp rasm kelsa ham.
func TestImageGrants_Limit(t *testing.T) {
	var g imageGrants
	now := time.Now()
	add := func(p *principal, from, n int) {
		ids := map[string]bool{}
		for i := range n {
			ids[strconv.Itoa(from+i)] = true
		}
		g.add(p, ids, now)
	}
	a, b := &principal{Name: "a"}, &principal{Name: "b"}
	add(a, 0, 10)
	add(b, 0, imageGrantMax-10)
	add(b, 0, imageGrantMax-10) // takrori joy olmaydi
	if !g.has(a, "5", now) || len(g.m) != imageGrantMax {
		t.Errorf("takroriy ruxsat boşqalarnikini öçirdi: %d", len(g.m))
	}
	now = now.Add(imageGrantTTL / 2)
	add(a, 5, 1) // keş töla: bor ruxsat uzayadi
	if !g.has(a, "5", now.Add(imageGrantTTL*3/4)) {
		t.Error("qayta berilgan ruxsat uzaymadi")
	}
	add(b, 0, imageGrantMax+50)
	if len(g.m) > imageGrantMax {
		t.Errorf("çegara %d, ruxsat %d ta", imageGrantMax, len(g.m))
	}
}

// Maydon nomi javob tuzilişidagi kalit bilan bir xil bölişi mumkin.
func TestImageNames_FieldNamedLikeWrapper(t *testing.T) {
	img := func(names ...string) (out []metadata.FieldDef) {
		for _, n := range names {
			out = append(out, metadata.FieldDef{Name: n, Type: metadata.TypeString, Format: metadata.FormatImage})
		}
		return out
	}
	id := func(n int) string { return fmt.Sprintf("00000000-0000-0000-0000-%012d", n) }
	doc := docImageNames(&metadata.DocumentDef{HeaderFields: img("fields", "header", "sections", "photo"), TabularOrder: []string{"rows"},
		TabularSections: map[string][]metadata.FieldDef{"rows": img("scan", "rows")}})
	rows := map[string][]map[string]any{"rows": {{"scan": id(3), "photo": id(4)}}}
	head := map[string]any{"photo": id(1), "fields": id(2), "note": id(5)}
	change := map[string]any{"rows": map[string]any{"replace": true, "rows": rows["rows"]}}
	want := map[string]bool{id(1): true, id(2): true, id(3): true}
	for what, v := range map[string]any{"versiya": versionData{Fields: head, Sections: rows}, "asosida kiritiş": map[string]any{"header": head, "sections": rows},
		"forma": map[string]any{"header": head, "sections": change}} {
		if got := doc.recordIDs(v); !maps.Equal(got, want) {
			t.Errorf("%s: %v", what, got)
		}
	}
	if got := doc.recordIDs([]map[string]any{head}); !maps.Equal(got, map[string]bool{id(1): true, id(2): true}) {
		t.Errorf("qatorlar: %v", got)
	}
}

// Rasm maydoni bölişi mumkin bölgan har bir obyekt turi hisobga olinadi: tuşib qolgani rasmni hammadan yaşiradi.
func TestImageSites_EveryKind(t *testing.T) {
	img := []metadata.FieldDef{{Name: "p", Type: metadata.TypeString, Format: metadata.FormatImage}}
	reg := &metadata.SchemaRegistry{
		Catalogs:             map[string]*metadata.CatalogDef{"A": {Name: "A", Attributes: img}},
		Documents:            map[string]*metadata.DocumentDef{"A": {Name: "A", HeaderFields: img, TabularOrder: []string{"r"}, TabularSections: map[string][]metadata.FieldDef{"r": img}}},
		InformationRegisters: map[string]*metadata.InformationRegisterDef{"A": {Name: "A", Dimensions: img, Fields: img}},
		Tasks:                map[string]*metadata.TaskDef{"A": {Name: "A", HeaderFields: img}},
		Registers:            map[string]*metadata.RegisterDef{"A": {Name: "A", Dimensions: img, Resources: img, Attributes: img}},
		AccountingRegisters:  map[string]*metadata.AccountingRegisterDef{"A": {Name: "A", Resources: img, Attributes: img}},
		CalculationRegisters: map[string]*metadata.CalculationRegisterDef{"A": {Name: "A", Resources: img, Attributes: img}},
	}
	got := map[string]int{}
	for _, st := range imageSites(reg, "x") {
		got[st.group]++
	}
	for group, want := range map[string]int{metadata.PermCatalogs: 1, metadata.PermDocuments: 2, metadata.PermInfoRegisters: 2, metadata.PermTasks: 1,
		metadata.PermRegisters: 3, metadata.PermAccountingRegisters: 2, metadata.PermCalcRegisters: 2} {
		if got[group] != want {
			t.Errorf("%s: %d ta joy, kutilgan %d", group, got[group], want)
		}
	}
}
