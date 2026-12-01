package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// TestMetadata_FieldDefinitions — GET /api/v1/metadata veb-interfeys uchun
// kerakli to'liq ta'riflarni beradi: maydon turi/aniqligi, hal qilingan
// havola, tabel qismlari, post_* ro'yxatlari, registr turlari; ro'yxatlar
// nom bo'yicha tartiblangan (2026-09-14). DB'siz.
func TestMetadata_FieldDefinitions(t *testing.T) {
	h := NewServer(testAPISchema(t), nil).Routes()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/metadata", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	var body struct {
		Catalogs []struct {
			Name   string      `json:"name"`
			Fields []fieldJSON `json:"fields"`
		} `json:"catalogs"`
		Documents []struct {
			Name     string      `json:"name"`
			Header   []fieldJSON `json:"header"`
			Sections []struct {
				Name   string      `json:"name"`
				Fields []fieldJSON `json:"fields"`
			} `json:"sections"`
			PostRegisters     []string `json:"post_registers"`
			PostLedgers       []string `json:"post_ledgers"`
			PostInfoRegisters []string `json:"post_info_registers"`
		} `json:"documents"`
		Registers []struct {
			Name       string      `json:"name"`
			Kind       string      `json:"kind"`
			Dimensions []fieldJSON `json:"dimensions"`
		} `json:"registers"`
		InfoRegisters []struct {
			Name     string `json:"name"`
			Periodic bool   `json:"periodic"`
			Recorder bool   `json:"recorder"`
		} `json:"info_registers"`
		Charts []struct {
			Name string `json:"name"`
		} `json:"charts"`
		Ledgers []struct {
			Name  string `json:"name"`
			Chart string `json:"chart"`
		} `json:"ledgers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("JSON: %v\n%s", err, rec.Body.String())
	}

	if len(body.Catalogs) != 1 || !reflect.DeepEqual(body.Catalogs[0].Fields, []fieldJSON{{Name: "title", Type: "string", Length: 100}}) {
		t.Fatalf("catalogs noto'g'ri: %+v", body.Catalogs)
	}

	if len(body.Documents) != 2 || body.Documents[0].Name != "PriceSetting" || body.Documents[1].Name != "Sale" {
		t.Fatalf("documents (nom bo'yicha tartiblangan) noto'g'ri: %+v", body.Documents)
	}
	sale := body.Documents[1]
	if len(sale.Header) != 3 || !reflect.DeepEqual(sale.Header[2], fieldJSON{Name: "amount", Type: "decimal", Precision: 18, Scale: 2}) {
		t.Fatalf("Sale.header noto'g'ri: %+v", sale.Header)
	}
	if len(sale.Sections) != 1 || sale.Sections[0].Name != "rows" || len(sale.Sections[0].Fields) != 2 ||
		!reflect.DeepEqual(sale.Sections[0].Fields[0], fieldJSON{Name: "item", Type: "ref", RefKind: "catalog", RefName: "Items"}) {
		t.Fatalf("Sale.sections noto'g'ri: %+v", sale.Sections)
	}
	if !reflect.DeepEqual(sale.PostRegisters, []string{"Stock"}) || !reflect.DeepEqual(sale.PostLedgers, []string{"JournalEntry"}) ||
		sale.PostInfoRegisters == nil || len(sale.PostInfoRegisters) != 0 {
		t.Fatalf("Sale post_* noto'g'ri: %+v", sale)
	}
	if !reflect.DeepEqual(body.Documents[0].PostInfoRegisters, []string{"SetPrices"}) {
		t.Fatalf("PriceSetting.post_info_registers noto'g'ri: %+v", body.Documents[0])
	}

	if len(body.Registers) != 1 || body.Registers[0].Kind != "balance" || len(body.Registers[0].Dimensions) != 2 {
		t.Fatalf("registers noto'g'ri: %+v", body.Registers)
	}
	wantInfo := []string{"ItemWarehouse/false/false", "Prices/true/false", "SetPrices/true/true"}
	var gotInfo []string
	for _, ir := range body.InfoRegisters {
		gotInfo = append(gotInfo, ir.Name+"/"+boolText(ir.Periodic)+"/"+boolText(ir.Recorder))
	}
	if !reflect.DeepEqual(gotInfo, wantInfo) {
		t.Fatalf("info_registers (nom/periodic/recorder) = %v, kutilgan %v", gotInfo, wantInfo)
	}
	if len(body.Charts) != 1 || body.Charts[0].Name != "Main" || len(body.Ledgers) != 1 || body.Ledgers[0].Chart != "Main" {
		t.Fatalf("charts/ledgers noto'g'ri: %+v %+v", body.Charts, body.Ledgers)
	}
}

func boolText(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
