package api

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// B55 taşqi kontur: hisobot, işlov va bosma şakl asos fayllarga tegmasdan qöşiladi, öçiriladi, yoqiladi, yuklab olinadi.
func TestExtFiles_Lifecycle(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	metaHas := func(group, name string) bool {
		_, m := doJSON(t, "GET", ts.URL+"/api/v1/metadata", nil)
		for _, x := range m[group].([]any) {
			if x.(map[string]any)["name"] == name {
				return true
			}
		}
		return false
	}
	saleForms := func() []string {
		_, m := doJSON(t, "GET", ts.URL+"/api/v1/metadata", nil)
		var out []string
		for _, d := range m["documents"].([]any) {
			dm := d.(map[string]any)
			if dm["name"] != "Sale" {
				continue
			}
			for _, pf := range dm["print_forms"].([]any) {
				out = append(out, pf.(map[string]any)["name"].(string))
			}
		}
		return out
	}
	baseSale, _ := os.ReadFile(filepath.Join(dir, "documents", "sale.yaml"))

	report := "kind: report\nname: ClientStock\nquery: |\n  SELECT s.item AS item, s.quantity_balance AS qty FROM Register.Stock.Balance(&AsOf) AS s\n"
	resp, body := doJSON(t, "POST", ts.URL+"/api/v1/ext-files", map[string]any{"content": report})
	if resp.StatusCode != 200 {
		t.Fatalf("hisobot: %d %v", resp.StatusCode, body)
	}
	if !metaHas("reports", "ClientStock") {
		t.Fatal("taşqi hisobot /metadata da yöq")
	}
	if _, err := os.Stat(filepath.Join(dir, "external", "ClientStock.yaml")); err != nil {
		t.Fatalf("fayl external/ ga yozilmadi: %v", err)
	}

	pf := "kind: document_extension\nname: SalePrint\nextends: Sale\nprint_forms:\n  - name: ClientAct\n    title: Akt\n"
	if resp, body := doJSON(t, "POST", ts.URL+"/api/v1/ext-files", map[string]any{"content": pf}); resp.StatusCode != 200 {
		t.Fatalf("bosma şakl: %d %v", resp.StatusCode, body)
	}
	if f := saleForms(); !contains(f, "ClientAct") || !contains(f, "Invoice") {
		t.Fatalf("Sale bosma şakllari: %v", f)
	}
	if now, _ := os.ReadFile(filepath.Join(dir, "documents", "sale.yaml")); string(now) != string(baseSale) {
		t.Fatal("asos hujjat fayli özgarib qoldi")
	}

	// Rad etiladiganlar: asos obyekt nomi, skriptli kengaytma, katalog turi, bor bosma şakl nomi. Fayl qolmasligi kerak.
	bad := map[string]string{
		"StockByItem": "kind: report\nname: StockByItem\nquery: |\n  SELECT s.item AS item FROM Register.Stock.Balance(&AsOf) AS s\n",
		"SaleHack":    "kind: document_extension\nname: SaleHack\nextends: Sale\nscript_inline: |\n  x := 1\nprint_forms:\n  - name: P2\n    title: P\n",
		"Things":      "kind: catalog\nname: Things\n",
		"SaleDup":     "kind: document_extension\nname: SaleDup\nextends: Sale\nprint_forms:\n  - name: Invoice\n    title: X\n",
	}
	for file, content := range bad {
		resp, body := doJSON(t, "POST", ts.URL+"/api/v1/ext-files", map[string]any{"file": file, "content": content})
		if resp.StatusCode != 400 {
			t.Fatalf("%s: kutilgan 400, %d %v", file, resp.StatusCode, body)
		}
		if _, err := os.Stat(filepath.Join(dir, "external", file+".yaml")); err == nil {
			t.Fatalf("%s: rad etilgan fayl qolib ketdi", file)
		}
	}
	if !metaHas("reports", "StockByItem") {
		t.Fatal("asos hisobot yöqolib qoldi")
	}

	// Öçiriş va yoqiş.
	if resp, body := doJSON(t, "POST", ts.URL+"/api/v1/ext-files/ClientStock/enabled", map[string]any{"enabled": false}); resp.StatusCode != 200 {
		t.Fatalf("öçiriş: %d %v", resp.StatusCode, body)
	}
	if metaHas("reports", "ClientStock") {
		t.Fatal("öçirilgan hisobot hamon körinadi")
	}
	_, list := doJSONArray(t, "GET", ts.URL+"/api/v1/ext-files", nil)
	if len(list) != 2 || list[0]["file"] != "ClientStock" || list[0]["enabled"] != false || list[1]["kind"] != "document_extension" {
		t.Fatalf("röyxat: %v", list)
	}
	if resp, _ := doJSON(t, "POST", ts.URL+"/api/v1/ext-files/ClientStock/enabled", map[string]any{"enabled": true}); resp.StatusCode != 200 || !metaHas("reports", "ClientStock") {
		t.Fatal("qayta yoqilmadi")
	}

	// Yuklab oliş (boşqa bazaga köçiriş).
	r, err := http.Get(ts.URL + "/api/v1/ext-files/ClientStock")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if string(got) != report || !strings.Contains(r.Header.Get("Content-Disposition"), "ClientStock.yaml") {
		t.Fatalf("yuklab oliş: %q %v", got, r.Header)
	}

	// Öçiriş.
	req, _ := http.NewRequest("DELETE", ts.URL+"/api/v1/ext-files/SalePrint", nil)
	dr, err := http.DefaultClient.Do(req)
	if err != nil || dr.StatusCode != 204 {
		t.Fatalf("delete: %v %v", err, dr)
	}
	if contains(saleForms(), "ClientAct") {
		t.Fatal("öçirilgan bosma şakl qolib ketdi")
	}
	if resp, _ := doJSON(t, "GET", ts.URL+"/api/v1/ext-files/Nope", nil); resp.StatusCode != 404 {
		t.Fatalf("yöq fayl: %d", resp.StatusCode)
	}
}
