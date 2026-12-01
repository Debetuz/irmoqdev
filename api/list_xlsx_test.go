package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
)

// B21 (2026-12-01): ma'lumotnoma va hujjatlar ro'yxati `?format=xlsx` — joriy filtr bilan.

func TestSQLite_ListXLSX(t *testing.T)      { runListXLSX(t, testServerSQLiteSavdo(t)) }
func TestIntegration_ListXLSX(t *testing.T) { runListXLSX(t, testServerPostgresSavdo(t)) }

func runListXLSX(t *testing.T, ts *httptest.Server) {
	mk := func(cat string, body map[string]any) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/"+cat, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, resp.StatusCode, got)
		}
		return got["id"].(string)
	}
	sheet := func(path string) [][]string {
		t.Helper()
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", path, resp.StatusCode, data)
		}
		if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "spreadsheetml") {
			t.Fatalf("%s: Content-Type = %q", path, ct)
		}
		rows, err := xlsx.Read(data, 1000)
		if err != nil {
			t.Fatalf("%s: xlsx o'qilmadi: %v", path, err)
		}
		return rows
	}
	col := func(rows [][]string, name string) int {
		for i, h := range rows[0] {
			if h == name {
				return i
			}
		}
		t.Fatalf("ustun %q yo'q: %v", name, rows[0])
		return -1
	}

	unit := mk("Units", map[string]any{"title": "dona"})
	mk("Items", map[string]any{"title": "Daftar", "sku": "D-1", "unit": unit})
	mk("Items", map[string]any{"title": "Ruchka", "sku": "R-1", "unit": unit})
	wh := mk("Warehouses", map[string]any{"title": "Asosiy"})
	sup := mk("Counterparties", map[string]any{"title": "Ta'minotchi", "tin": "100000001"})
	item := mk("Items", map[string]any{"title": "Qalam", "sku": "Q-1", "unit": unit})
	resp, p := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Purchase", map[string]any{
		"header": map[string]any{"supplier": sup, "warehouse": wh}, "sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": "1", "price": "100.00", "amount": "100.00"}}}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Purchase: %d %v", resp.StatusCode, p)
	}

	// Ma'lumotnoma: barcha elementlar, havola — nomi bilan.
	rows := sheet("/api/v1/catalogs/Items?format=xlsx&lang=ru")
	if len(rows) != 4 {
		t.Fatalf("Items qatorlari = %d: %v", len(rows), rows)
	}
	if u := col(rows, "Единица измерения"); rows[1][u] != "dona" {
		t.Errorf("birlik nomi = %q", rows[1][u])
	}
	// Filtr va qidiruv saqlanadi.
	if rows := sheet("/api/v1/catalogs/Items?format=xlsx&lang=ru&q=Ruchka"); len(rows) != 2 {
		t.Errorf("q=Ruchka: %v", rows)
	}
	// B25: `columns` - foydalanuvchi tanlagan ustunlar, berilgan tartibda; noma'lum nomlar e'tiborsiz.
	rows = sheet("/api/v1/catalogs/Items?format=xlsx&lang=en&columns=title,sku")
	if len(rows) != 4 || len(rows[0]) != 2 || rows[0][0] != "Name" || rows[0][1] != "SKU" {
		t.Errorf("columns=title,sku: %v", rows)
	}
	rows = sheet("/api/v1/catalogs/Items?format=xlsx&lang=en&columns=sku,nope,title,sku")
	if len(rows[0]) != 2 || rows[0][0] != "SKU" || rows[0][1] != "Name" {
		t.Errorf("columns=sku,nope,title,sku: %v", rows[0])
	}
	rows = sheet("/api/v1/documents/Purchase?format=xlsx&lang=en&columns=posted,number")
	if len(rows[0]) != 2 || rows[0][0] != "Posted" || rows[0][1] != "Number" {
		t.Errorf("hujjat columns: %v", rows[0])
	}
	// JSON ro'yxatda `columns` noma'lum parametr sifatida rad etilmaydi.
	if resp, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items?columns=title,sku", nil); resp.StatusCode != http.StatusOK || len(list) != 3 {
		t.Errorf("JSON columns: %d %v", resp.StatusCode, list)
	}
	if resp, _ := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/documents/Purchase?columns=number", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("JSON hujjat columns: %d", resp.StatusCode)
	}
	// Hujjatlar: raqam, sana, kontragent nomi, o'tkazilgan belgisi.
	rows = sheet("/api/v1/documents/Purchase?format=xlsx&lang=en")
	if len(rows) != 2 {
		t.Fatalf("Purchase qatorlari: %v", rows)
	}
	if n := col(rows, "Number"); rows[1][n] == "" {
		t.Errorf("raqam bo'sh: %v", rows[1])
	}
	if d := rows[1][col(rows, "Date")]; !regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$`).MatchString(d) {
		t.Errorf("sana formati: %q", d)
	}
	col(rows, "Posted")
	found := false
	for _, c := range rows[1] {
		if c == "Ta'minotchi" {
			found = true
		}
	}
	if !found {
		t.Errorf("kontragent nomi chiqmadi: %v", rows[1])
	}
	if rows := sheet("/api/v1/documents/Purchase?format=xlsx&posted=true"); len(rows) != 1 {
		t.Errorf("posted=true filtri: %v", rows)
	}
	// format=xlsx'siz — JSON o'zgarmagan.
	if _, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items", nil); len(list) != 3 {
		t.Errorf("JSON ro'yxat: %v", list)
	}
}
