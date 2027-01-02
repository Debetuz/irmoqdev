package api

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Bitta UUID'ning PostgreSQL qabul qiladigan yozuvlari: katta harf, defissiz, qavsli. Hamma joyda bitta yozuvga aylanadi (O236):
// SQLite id'ni, ikkala baza esa fayl egasi va hujjat qulfini matn sifatida soliştiradi.
func uuidForms(id string) map[string]string {
	return map[string]string{
		"katta harf": strings.ToUpper(id),
		"defissiz":   strings.ReplaceAll(id, "-", ""),
		"qavsli":     "{" + id + "}",
	}
}

func TestUUIDForms(t *testing.T) {
	onExchangeBasesWith(t, func(fs fstest.MapFS) {
		fs["documents/cashout.yaml"].Data = append(fs["documents/cashout.yaml"].Data, "based_on:\n  - source: CashIn\n    script_inline: |\n      fill.header.set({amount: source.amount})\n"...)
		fs["documents/cashin.yaml"].Data = append(fs["documents/cashin.yaml"].Data, "on_open: |\n  if is_new { set_header({amount: \"7\"}) }\n"...)
		fs["catalogs/items.yaml"].Data = bytes.Replace(fs["catalogs/items.yaml"].Data, []byte("attributes:\n"), []byte("attributes:\n  - {name: photo, type: string, format: image, optional: true}\n"), 1)
		fs["exchange/branches.yaml"] = rvFile("kind: exchange_plan\nname: Branches\ncontent: [Catalog.Items, Document.Receipt, Document.CashIn, Document.CashOut]\n")
	}, func(t *testing.T, hq, br *repostEnv) {
		br.item = br.create("catalogs/Items", map[string]any{"title": "Un"})
		in := br.doc("CashIn", "10", "2026-05-01T00:00:00Z", false)
		code, file := uploadAs(t, br.ts.URL+"/api/v1/documents/CashIn/"+in+"/attachments", "", "asos.txt", []byte("x"))
		if code != http.StatusCreated {
			t.Fatalf("fayl: %d %v", code, file)
		}
		aid := file["id"].(string)
		for what, form := range uuidForms(in) {
			path := "documents/CashIn/" + url.PathEscape(form)
			if code, b := br.call("GET", path, nil); code != 200 || b["header"].(map[string]any)["id"] != in {
				t.Errorf("%s, öqiş: %d %v", what, code, b)
			}
			if code, b := uploadAs(t, br.ts.URL+"/api/v1/"+path+"/attachments", "", what+".txt", []byte("x")); code != http.StatusCreated {
				t.Errorf("%s, fayl: %d %v", what, code, b)
			}
			if code, b := br.call("POST", "documents/CashIn/on-open", map[string]any{"id": form, "header": map[string]any{}, "sections": map[string]any{}}); code != 200 {
				t.Errorf("%s, on_open: %d %v", what, code, b)
			}
			based := map[string]any{"source": "CashIn", "source_id": form}
			if code, b := br.call("POST", "documents/CashOut/based-on", based); code != 200 || b["based_on"].(map[string]any)["source_id"] != in {
				t.Errorf("%s, asosida toldiriş: %d %v", what, code, b)
			}
			if code, b := br.call("POST", "documents/CashOut", map[string]any{"header": map[string]any{"amount": "1"}, "sections": map[string]any{}, "based_on": based}); code != 201 {
				t.Errorf("%s, asosida: %d %v", what, code, b)
			}
		}
		if _, files := rbacCallList(t, br.ts.URL+"/api/v1/documents/CashIn/"+in+"/attachments", ""); len(files) != 4 {
			t.Errorf("hujjatda %d ta fayl, kutilgan 4", len(files))
		}
		if got := structureText(br.ok("GET", "documents/CashIn/"+in+"/structure", nil)["roots"].([]any)); strings.Count(got, "CashOut") != 3 {
			t.Errorf("bog'lanişlar: %s", got)
		}
		for what, form := range uuidForms(aid) {
			if resp, _ := doJSON(t, "GET", br.ts.URL+"/api/v1/documents/CashIn/"+in+"/attachments/"+url.PathEscape(form), nil); resp.StatusCode != 200 {
				t.Errorf("%s, fayl id: %d", what, resp.StatusCode)
			}
		}
		code, raw := rawCall(t, http.MethodPost, br.ts.URL+"/api/v1/images", "image/png", pngBytes(t))
		img := map[string]any{}
		if _ = jsonUnmarshal(raw, &img); code != http.StatusCreated {
			t.Fatalf("rasm: %d %s", code, raw)
		}
		for what, form := range uuidForms(img["id"].(string)) {
			if resp, _ := doJSON(t, "GET", br.ts.URL+"/api/v1/images/"+url.PathEscape(form), nil); resp.StatusCode != 200 {
				t.Errorf("%s, rasm: %d", what, resp.StatusCode)
			}
			if code, b := br.call("POST", "catalogs/Items", map[string]any{"title": what, "photo": form}); code != http.StatusCreated || br.ok("GET", "catalogs/Items/"+b["id"].(string), nil)["photo"] != img["id"] {
				t.Errorf("%s, rasm maydoni: %d %v", what, code, b)
			}
		}
		for what, form := range uuidForms(br.item) { // tanadagi havola
			code, b := br.call("POST", "documents/Receipt", map[string]any{"header": map[string]any{"item": form, "quantity": "1", "date": "2026-05-01T00:00:00Z"}})
			if code != http.StatusCreated {
				t.Errorf("%s, havola: %d %v", what, code, b)
				continue
			}
			if h := br.get("Receipt", b["id"].(string)); h["item"] != br.item {
				t.Errorf("%s, havola %v, kutilgan %s", what, h["item"], br.item)
			}
			if _, rows := rbacCallList(t, br.ts.URL+"/api/v1/documents/Receipt?item="+url.QueryEscape(form), ""); len(rows) == 0 {
				t.Errorf("%s, filtr heç narsa topmadi", what)
			}
		}
	})
}

// Taşqi dastur katta harf bilan yuborgan xabar: obyekt röyxatda bor, oçilganda esa topilmasdi.
func TestUUIDForms_Exchange(t *testing.T) {
	onExchangeBasesWith(t, func(fs fstest.MapFS) {
		fs["exchange/branches.yaml"] = rvFile("kind: exchange_plan\nname: Branches\ncontent: [Catalog.Items, Document.Receipt]\n")
	}, func(t *testing.T, hq, br *repostEnv) {
		hq.item = hq.create("catalogs/Items", map[string]any{"title": "Un"})
		id := hq.doc("Receipt", "3", "2026-05-01T00:00:00Z", true)
		msg := hq.ok("GET", "exchange/Branches/nodes/B1/export", nil)
		for _, o := range msg["objects"].([]any) {
			o := o.(map[string]any)
			o["id"] = "{" + strings.ToUpper(o["id"].(string)) + "}"
			if f := o["fields"].(map[string]any); f["item"] != nil {
				f["item"] = strings.ReplaceAll(f["item"].(string), "-", "")
			}
		}
		if res := br.ok("POST", "exchange/Branches/nodes/HQ/import", msg); res["applied"] != float64(2) {
			t.Fatalf("qabul: %v", res)
		}
		if h := br.get("Receipt", id); h["item"] != hq.item || h["posted"] != true {
			t.Errorf("hujjat: %v", h)
		}
		br.ok("GET", "catalogs/Items/"+hq.item, nil)
		if res := br.ok("POST", "exchange/Branches/nodes/HQ/import", hq.ok("GET", "exchange/Branches/nodes/B1/export?full=true", nil)); res["applied"] != float64(0) {
			t.Errorf("öz yozuvidagi xabar yana yozildi: %v", res)
		}
	})
}

// Foydalanuvçi xususiyati ham havola: yozuvi boşqaça bölsa ham öz qatorlari körinadi.
func TestUUIDForms_RowRule(t *testing.T) {
	const id = "01a2d60b-05bd-72ed-9115-c928766b2fa4"
	reg := rvLoad(t, fstest.MapFS{
		"catalogs/regions.yaml": rvFile("kind: catalog\nname: Regions\nattributes:\n  - {name: title, type: string, length: 50}\n"),
		"catalogs/items.yaml":   rvFile("kind: catalog\nname: Items\nattributes:\n  - {name: region, type: ref, ref: Catalog.Regions}\n"),
		"roles/rowed.yaml":      rvFile("kind: role\nname: Rowed\npermissions:\n  catalogs: {Items: [read]}\nrow_access:\n  catalogs:\n    Items: [{field: region, user_attr: region}]\n"),
	})
	for what, form := range uuidForms(id) {
		p := &principal{Attrs: map[string]string{"region": form}, defs: []*metadata.RoleDef{reg.Roles["Rowed"]}}
		if !p.scope(metadata.PermCatalogs, "Items", metadata.ActionRead).matches(map[string]any{"region": id}) {
			t.Errorf("%s: öz qatori yopiq", what)
		}
	}
}
