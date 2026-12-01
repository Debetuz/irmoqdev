package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Sinonimlar (2026-09-19): /api/v1/metadata va hisobot natijasi ko'rinadigan
// nomlarni tillar bo'yicha beradi; sinonimsiz obyektda kalit umuman yo'q
// (UI identifikatorga tushadi). Demo sxema ustida, DB'siz.
func TestMetadata_Synonyms(t *testing.T) {
	h := NewServer(demoSchema(t), nil).Routes()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/metadata", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Documents []struct {
			Name     string            `json:"name"`
			Synonyms map[string]string `json:"synonyms"`
			Header   []fieldJSON       `json:"header"`
			Sections []struct {
				Name     string            `json:"name"`
				Synonyms map[string]string `json:"synonyms"`
				Fields   []fieldJSON       `json:"fields"`
			} `json:"sections"`
		} `json:"documents"`
		Catalogs []struct {
			Name     string            `json:"name"`
			Synonyms map[string]string `json:"synonyms"`
		} `json:"catalogs"`
		Reports []struct {
			Name     string            `json:"name"`
			Synonyms map[string]string `json:"synonyms"`
		} `json:"reports"`
		Dashboards []struct {
			Name     string            `json:"name"`
			Synonyms map[string]string `json:"synonyms"`
		} `json:"dashboards"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("JSON: %v\n%s", err, rec.Body.String())
	}

	var sale bool
	for _, d := range body.Documents {
		if d.Name != "Sale" {
			continue
		}
		sale = true
		if d.Synonyms["uz-Latn"] != "Sotuv" || d.Synonyms["ru"] != "Продажа" || d.Synonyms["en"] != "Sale" {
			t.Errorf("Sale.synonyms: %v", d.Synonyms)
		}
		var customer bool
		for _, f := range d.Header {
			if f.Name == "customer" {
				customer = true
				if f.Synonyms["uz-Latn"] != "Xaridor" {
					t.Errorf("customer.synonyms: %v", f.Synonyms)
				}
			}
		}
		if !customer {
			t.Error("Sale.customer topilmadi")
		}
		if len(d.Sections) == 0 || d.Sections[0].Synonyms["ru"] != "Строки" {
			t.Errorf("tabel qismi sinonimi: %+v", d.Sections)
		}
	}
	if !sale {
		t.Fatal("Sale metadata'da yo'q")
	}
	if len(body.Catalogs) == 0 || len(body.Reports) == 0 || len(body.Dashboards) == 0 {
		t.Fatal("metadata to'liq emas")
	}
	for _, c := range body.Catalogs {
		if c.Name == "Items" && c.Synonyms["uz-Cyrl"] == "" {
			t.Errorf("Items.synonyms: %v", c.Synonyms)
		}
	}
	for _, r := range body.Reports {
		if r.Name == "StockByItem" && r.Synonyms["en"] != "Stock by item" {
			t.Errorf("StockByItem.synonyms: %v", r.Synonyms)
		}
	}
	for _, d := range body.Dashboards {
		if d.Name == "Main" && d.Synonyms["uz-Latn"] != "Boş panel" {
			t.Errorf("Main dashboard.synonyms: %v", d.Synonyms)
		}
	}
}

// Sinonimsiz sxemada "synonyms" kaliti chiqmasligi kerak (yoki null).
func TestMetadata_NoSynonymsIsNull(t *testing.T) {
	h := NewServer(testAPISchema(t), nil).Routes()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/metadata", nil))
	var body struct {
		Catalogs []map[string]any `json:"catalogs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, c := range body.Catalogs {
		if v, ok := c["synonyms"]; ok && v != nil {
			t.Errorf("%v: sinonimsiz obyektda synonyms=%v", c["name"], v)
		}
	}
}

// Holat va enum sinonimlari /metadata'da (2026-09-19); demo: Expense.states.
func TestMetadata_StateSynonyms(t *testing.T) {
	h := NewServer(demoSchema(t), nil).Routes()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/metadata", nil))
	var body struct {
		Documents []struct {
			Name          string                       `json:"name"`
			States        []string                     `json:"states"`
			StateSynonyms map[string]map[string]string `json:"state_synonyms"`
		} `json:"documents"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, d := range body.Documents {
		switch d.Name {
		case "Expense":
			if len(d.States) != 2 || d.StateSynonyms["draft"]["uz-Latn"] != "Qoralama" || d.StateSynonyms["approved"]["ru"] != "Утверждён" {
				t.Errorf("Expense: states=%v syn=%v", d.States, d.StateSynonyms)
			}
		case "Sale":
			if d.StateSynonyms != nil {
				t.Errorf("Sale: sinonimsiz hujjatda state_synonyms=%v", d.StateSynonyms)
			}
		}
	}
}

// 2026-12-01: subkonto turi nomi - o'z sinonimi, yo'q bo'lsa yagona ma'lumotnomaning sinonimi.
func TestMetadata_SubcontoTypeSynonyms(t *testing.T) {
	ts := testServerSQLiteDemo(t, fixedNow)
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	got := map[string]any{}
	for _, x := range meta["subconto_types"].([]any) {
		m := x.(map[string]any)
		got[m["name"].(string)] = m["synonyms"]
	}
	syn, ok := got["Items"].(map[string]any)
	if !ok || syn["ru"] == nil || syn["ru"] == "Items" {
		t.Fatalf("Items subkonto sinonimi ma'lumotnomadan olinmadi: %v", got)
	}
}
