package api

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
)

func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func richFS(t *testing.T) fstest.MapFS {
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	var tpl bytes.Buffer
	if err := xlsx.Write(&tpl, "Blank", []string{"X"}, [][]xlsx.Cell{{{Text: "{sum:rows.amount}"}}}); err != nil {
		t.Fatal(err)
	}
	return fstest.MapFS{
		"img/logo.png":          &fstest.MapFile{Data: pngOf(t, 60, 20)},
		"img/blank.xlsx":        &fstest.MapFile{Data: tpl.Bytes()},
		"constants/main.yaml":   f("kind: constants\nconstants:\n  - {name: stamp, type: string, format: image}\n"),
		"catalogs/clients.yaml": f("kind: catalog\nname: Clients\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: photo, type: string, format: image}\n"),
		"documents/bill.yaml": f(`kind: document
name: Bill
header:
  - {name: client, type: ref, ref: Catalog.Clients, optional: true}
  - {name: sign, type: string, format: image, optional: true}
tabular_sections:
  rows:
    - {name: title, type: string, length: 50}
    - {name: amount, type: decimal, precision: 18, scale: 2}
print_forms:
  - {name: Text, heading: "Jami {sum:rows.amount}"}
  - {name: Blank, template: img/blank.xlsx}
  - name: Sheet
    layout:
      columns: [30, 60, 40]
      areas:
        - name: head
          rows:
            - cells: [{image: img/logo.png}, {image: "{const.stamp}"}, {image: "{client.photo}"}]
            - cells: [{image: "{sign}"}]
        - name: cap
          repeat: true
          rows:
            - cells: [{text: "Nomi", rowspan: 2, span: 2, border: all}, {text: "Summa", border: all}]
            - cells: [{text: "söm", border: all}]
        - name: row
          each: rows
          rows:
            - cells: [{text: "{title}", span: 2, border: all}, {text: "{amount}", border: all, align: right}]
        - name: total
          rows:
            - cells: [{text: "Jami", span: 2}, {text: "{sum:rows.amount}", align: right}]
`),
		"roles/seller.yaml": f("kind: role\nname: Seller\npermissions:\n  documents: {Bill: [read]}\n  catalogs: {Clients: [read]}\nhidden_fields:\n  documents: {Bill: [sign]}\n  catalogs: {Clients: [photo]}\n"),
	}
}

// O108: rasm, rowspan, takrorlanadigan şapka va {sum:...} - haqiqiy hujjatda, ikkala bazada.
func TestPrintLayoutRich(t *testing.T) {
	onServers(t, richFS(t), true, func(t *testing.T, ts *httptest.Server, _ *Server) {
		base := ts.URL + "/api/v1/"
		const pw = "correct-horse-1"
		if code, m := rbacCall(t, "POST", base+"auth/setup", "", map[string]any{"username": "rcboss", "password": pw}); code >= 300 {
			t.Fatal(m)
		}
		admin := rbacLogin(t, ts.URL, "rcboss", pw)
		must := func(method, path string, body any) map[string]any {
			t.Helper()
			code, m := rbacCall(t, method, base+path, admin, body)
			if code >= 300 {
				t.Fatalf("%s %s: %d %v", method, path, code, m)
			}
			return m
		}
		must("POST", "users", map[string]any{"name": "rcseller", "password": pw, "roles": []string{"Seller"}})
		seller := rbacLogin(t, ts.URL, "rcseller", pw)
		upload := func(w int) string {
			req, _ := http.NewRequest("POST", base+"images", bytes.NewReader(pngOf(t, w, 10)))
			req.Header.Set("Authorization", "Bearer "+admin)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			var m map[string]any
			_ = json.NewDecoder(resp.Body).Decode(&m)
			return m["id"].(string)
		}
		must("PUT", "constants", map[string]any{"values": map[string]any{"stamp": upload(31)}})
		client := must("POST", "catalogs/Clients", map[string]any{"title": "Acme", "photo": upload(32)})["id"]
		var rows []map[string]any
		for i := 0; i < 60; i++ {
			rows = append(rows, map[string]any{"title": "Non", "amount": "1000.50"})
		}
		id := must("POST", "documents/Bill", map[string]any{"header": map[string]any{"client": client, "sign": upload(33)}, "sections": map[string]any{"rows": rows}})["id"].(string)

		type sheet struct {
			Rows []struct {
				Height    float64
				PageBreak bool `json:"page_break"`
				Repeated  bool
				Cells     []struct {
					Text     string
					Col      int
					ImageKey string `json:"image_key"`
				}
			}
			Images map[string]struct{ Type string }
		}
		get := func(token string) (s sheet) {
			t.Helper()
			code, m := rbacCall(t, "GET", base+"documents/Bill/"+id+"/print-sheet?form=Sheet&lang=ru", token, nil)
			if code != http.StatusOK {
				t.Fatalf("print-sheet: %d %v", code, m)
			}
			b, _ := json.Marshal(m)
			_ = json.Unmarshal(b, &s)
			return s
		}
		s := get(admin)
		if len(s.Images) != 4 {
			t.Errorf("administrator: %d rasm, 4 kutilgandi", len(s.Images))
		}
		breaks, repeated := 0, 0
		for i, r := range s.Rows {
			if r.PageBreak {
				breaks++
				if !r.Repeated {
					t.Errorf("%d-qator: yangi sahifa şapkasiz", i)
				}
			}
			if r.Repeated {
				repeated++
			}
		}
		if breaks == 0 || repeated != 2*breaks {
			t.Errorf("sahifalar %d, takrorlangan qatorlar %d", breaks+1, repeated)
		}
		if last := s.Rows[len(s.Rows)-1]; last.Cells[1].Text != "60 030,00" {
			t.Errorf("yiğindi: %+v", last)
		}
		// Yaşirin rasm maydonlari: faqat logotip va konstanta qoladi.
		if s = get(seller); len(s.Images) != 2 || s.Rows[0].Cells[2].ImageKey != "" || s.Rows[1].Cells[0].ImageKey != "" {
			t.Errorf("sotuvçi: %d rasm, %+v", len(s.Images), s.Rows[:2])
		}
		if m := must("GET", "documents/Bill/"+id+"/print-values?form=Text&lang=en", nil); m["values"].(map[string]any)["sum:rows.amount"] != "60 030.00" {
			t.Errorf("print-values: %v", m)
		}
		file := func(path string) []byte {
			req, _ := http.NewRequest("GET", base+path, nil)
			req.Header.Set("Authorization", "Bearer "+admin)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			b, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("%s: %d %s", path, resp.StatusCode, b)
			}
			return b
		}
		if b := file("documents/Bill/" + id + "/print.pdf?form=Sheet"); bytes.Count(b, []byte("/Type /Page\n")) != breaks+1 || !bytes.Contains(b, []byte("/Subtype /Image")) {
			t.Error("PDF: sahifalar soni yoki rasm")
		}
		// Excel blankda yiğindi SON bölib qoladi (matn emas).
		if got, err := xlsx.Read(file("documents/Bill/"+id+"/print/Blank.xlsx?lang=ru"), 10); err != nil || got[1][0] != "60030" && got[1][0] != "60030.00" {
			t.Errorf("Excel: %v %v", got, err)
		}
	})
}

func TestPrintLayoutRich_SchemaErrors(t *testing.T) {
	src := string(richFS(t)["documents/bill.yaml"].Data)
	for from, c := range map[string]struct{ to, want string }{
		"{image: img/logo.png}":              {"{image: img/yoq.png}", "topilmadi"},
		"{image: \"{sign}\"}":                {"{image: \"{client}\"}", "rasm maydoni emas"},
		"{image: \"{const.stamp}\"}":         {"{image: \"{const.stamp} x\"}", "bitta örinbosar"},
		"{image: \"{client.photo}\"}":        {"{image: ../a.png}", "nisbiy"},
		"{text: \"Nomi\", rowspan: 2,":       {"{text: \"Nomi\", rowspan: 3,", "rowspan 3"},
		"- cells: [{text: \"söm\",":          {"- cells: [{text: a}, {text: \"söm\",", "joy yöq"},
		"{sum:rows.amount}\", align":         {"{sum:rows.title}\", align", "son ustun"},
		"repeat: true":                       {"repeat: true\n          each: rows", "birga bölmaydi"},
		"{text: \"Jami\", span: 2}":          {"{text: \"Jami\", image: img/logo.png, span: 2}", "text va image"},
		"{name: Text, heading: \"Jami {sum:": {"{name: Text, heading: \"Jami {sum:zzz.", "zzz"},
	} {
		if strings.Count(src, from) == 0 {
			t.Fatalf("namunada yöq: %s", from)
		}
		fs := richFS(t)
		fs["documents/bill.yaml"] = &fstest.MapFile{Data: []byte(strings.Replace(src, from, c.to, 1))}
		if _, err := metadata.LoadFS(fs, "."); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v (%q kutilgandi)", c.to, err, c.want)
		}
	}
	fs := richFS(t)
	fs["img/logo.png"] = &fstest.MapFile{Data: []byte("salom")}
	if _, err := metadata.LoadFS(fs, "."); err == nil || !strings.Contains(err.Error(), "PNG yoki JPEG emas") {
		t.Errorf("rasm emas: %v", err)
	}
}

// Rasm va blank yuklaş: sxema papkasidan taşqariga çiqmaydi, mavjud fayl almaşmaydi.
func TestConfiguratorAsset(t *testing.T) {
	fs := richFS(t)
	reg, err := metadata.LoadFS(fs, ".")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	dir := filepath.Join(root, "schema")
	ts := testServerSQLiteReg(t, reg, nil, func(s *Server) { s.SchemaDir = dir })
	send := func(path string, data []byte) (int, string) {
		t.Helper()
		resp, err := http.Post(ts.URL+"/api/v1/configurator/assets?path="+url.QueryEscape(path), "application/octet-stream", bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var m map[string]string
		_ = json.NewDecoder(resp.Body).Decode(&m)
		return resp.StatusCode, m["path"] + m["error"]
	}
	logo, blank := pngOf(t, 5, 5), fs["img/blank.xlsx"].Data
	for _, c := range []struct {
		path string
		data []byte
		code int
		want string
	}{
		{"templates/Logotip rasmi.PNG", logo, 200, "templates/Logotip_rasmi.png"},
		{"templates/Logotip rasmi.png", logo, 200, "templates/Logotip_rasmi.png"},             // bir xil mazmun
		{"templates/Logotip rasmi.png", pngOf(t, 6, 5), 200, "templates/Logotip_rasmi_2.png"}, // boşqa mazmun
		{"../../taşqari.png", logo, 200, "templates/ta_qari.png"},                             // ".." taşlanadi
		{"C:\\Windows\\логотип.png", logo, 200, "C/Windows/fayl.png"},                         // disk yöli ham sxema içida
		{"hisob.xlsx", blank, 200, "templates/hisob.xlsx"},
		{"a.png", []byte("salom"), 400, "PNG yoki JPEG emas"},
		{"a.xlsx", logo, 400, "Excel fayli öqilmadi"},
		{"documents/bill.yaml", []byte("kind: x"), 400, "faqat .xlsx"},
		{"templates/con.png", logo, 200, "templates/con_.png"}, // Windows qurilma nomi
		{"chala.png", logo[:len(logo)-20], 400, "rasm buzilgan"},
		{"a.svg", []byte("<svg/>"), 400, "faqat .xlsx"},
		{"big.png", make([]byte, maxAssetSize+1), 400, "5 MB"},
	} {
		if code, got := send(c.path, c.data); code != c.code || !strings.Contains(got, c.want) {
			t.Errorf("%s: %d %q (%d %q kutilgandi)", c.path, code, got, c.code, c.want)
		}
	}
	// Blankdan maket: heç narsa yozilmaydi, natija sxema tekşiruvidan ötadi.
	draft := func(kind, name, tpl string) (int, map[string]any) {
		t.Helper()
		resp, err := http.Post(ts.URL+"/api/v1/configurator/print-layout/"+kind+"/"+name, "application/json", strings.NewReader(`{"template":"`+tpl+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var m map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&m)
		return resp.StatusCode, m
	}
	code, m := draft("document", "Bill", "templates/hisob.xlsx")
	if code != 200 || m["layout"] == nil {
		t.Fatalf("blankdan maket: %d %v", code, m)
	}
	o := reg.Documents["Bill"].PrintOwner()
	if _, err := metadata.ParsePrintForm(reg, o, map[string]any{"name": "New", "layout": m["layout"]}, nil); err != nil {
		t.Errorf("maket: %v", err)
	}
	for _, c := range []struct {
		name, tpl string
		code      int
	}{{"Bill", "templates/yoq.xlsx", 404}, {"Bill", "../taşqari.xlsx", 400}, {"Bill", "templates/Logotip_rasmi.png", 400}, {"Yoq", "templates/hisob.xlsx", 404}} {
		if code, m := draft("document", c.name, c.tpl); code != c.code {
			t.Errorf("%s %s: %d %v", c.name, c.tpl, code, m)
		}
	}
	for path, want := range map[string]int{"templates/hisob.xlsx": 200, "templates/yoq.xlsx": 404, "../a.xlsx": 400, "documents/bill.yaml": 400} {
		resp, err := http.Get(ts.URL + "/api/v1/configurator/assets?path=" + url.QueryEscape(path))
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != want || want == 200 && !bytes.Equal(data, blank) {
			t.Errorf("%s: %d", path, resp.StatusCode)
		}
	}
	if ents, _ := os.ReadDir(root); len(ents) != 1 {
		t.Errorf("sxema papkasidan taşqarida fayl: %v", ents)
	}
}
