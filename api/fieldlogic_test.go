package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Forma mantig'i (2026-12-07): hisoblanadigan maydonlar (formula) va shartlar API orqali - /metadata, /compute,
// saqlashda qayta hisoblash, ma'lumotnomada required_when.

const flSchemaDoc = `kind: document
name: Inv
header:
  - {name: kind, type: enum, values: [goods, service]}
  - {name: note, type: string, length: 50, optional: true, visible_when: [{field: kind, equals: goods}], required_when: [{field: kind, equals: goods}]}
  - {name: total, type: decimal, precision: 18, scale: 2, formula: "sum(rows.amount)"}
tabular_sections:
  rows:
    - {name: quantity, type: decimal, precision: 15, scale: 3}
    - {name: price, type: decimal, precision: 15, scale: 2}
    - {name: amount, type: decimal, precision: 18, scale: 2, formula: "round(quantity * price, 2)"}
`

const flSchemaCat = `kind: catalog
name: Partners
attributes:
  - {name: title, type: string, length: 50}
  - {name: legal, type: bool}
  - {name: tin, type: string, length: 9, optional: true, required_when: [{field: legal, equals: true}], readonly_when: [{field: legal, equals: false}]}
`

func flRegistry(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{"documents/inv.yaml": {Data: []byte(flSchemaDoc)}, "catalogs/p.yaml": {Data: []byte(flSchemaCat)}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_FieldLogic(t *testing.T) {
	runFieldLogic(t, testServerSQLiteReg(t, flRegistry(t), nil, nil))
}

func TestIntegration_FieldLogic(t *testing.T) {
	runFieldLogic(t, testServerPostgresReg(t, flRegistry(t), nil, nil))
}

func runFieldLogic(t *testing.T, ts *httptest.Server) {
	// /metadata: formula va shartlar.
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	var inv map[string]any
	for _, d := range meta["documents"].([]any) {
		if m := d.(map[string]any); m["name"] == "Inv" {
			inv = m
		}
	}
	hdr := inv["header"].([]any)
	if hdr[2].(map[string]any)["formula"] != "sum(rows.amount)" || hdr[1].(map[string]any)["visible_when"] == nil {
		t.Fatalf("metadata header: %v", hdr)
	}

	// /compute: hech narsa saqlanmaydi, faqat hisoblangan maydonlar qaytadi; bo'sh katak - nol.
	resp, out := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Inv/compute", map[string]any{
		"header": map[string]any{"kind": "goods"},
		"sections": map[string]any{"rows": []any{
			map[string]any{"quantity": "1.5", "price": "3.33"},
			map[string]any{"quantity": "", "price": ""},
		}},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("compute: %d %v", resp.StatusCode, out)
	}
	rows := out["sections"].(map[string]any)["rows"].([]any)
	if out["header"].(map[string]any)["total"] != "5.00" || rows[0].(map[string]any)["amount"] != "5.00" || rows[1].(map[string]any)["amount"] != "0.00" || len(rows[0].(map[string]any)) != 1 {
		t.Errorf("compute: %v", out)
	}
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Inv/compute", map[string]any{"sections": map[string]any{"rows": []any{map[string]any{"quantity": "x"}}}}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("son emas: %d", resp.StatusCode)
	}

	// Saqlash: mijoz yuborgan total/amount e'tiborsiz, server hisoblaydi.
	resp, out = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Inv", map[string]any{
		"header":   map[string]any{"kind": "service", "total": "1.00"},
		"sections": map[string]any{"rows": []any{map[string]any{"quantity": "2", "price": "10.50", "amount": "7"}}},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %v", resp.StatusCode, out)
	}
	id := out["id"].(string)
	_, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Inv/"+id, nil)
	if got["header"].(map[string]any)["total"] != "21.00" {
		t.Errorf("saqlangan: %v", got)
	}
	// required_when: kind=goods, note bo'sh - 400.
	if resp, out := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Inv", map[string]any{"header": map[string]any{"kind": "goods"}, "sections": map[string]any{}}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("required_when hujjat: %d %v", resp.StatusCode, out)
	}

	// Ma'lumotnoma: legal=true bo'lsa tin shart; tahrirda joriy qiymat bilan birlashtiriladi.
	if resp, out := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Partners", map[string]any{"title": "A", "legal": true}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("required_when ma'lumotnoma: %d %v", resp.StatusCode, out)
	}
	resp, p := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Partners", map[string]any{"title": "B", "legal": false})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("partner: %d %v", resp.StatusCode, p)
	}
	_, cur := doJSON(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Partners/"+p["id"].(string), nil)
	if resp, out := doJSON(t, http.MethodPut, ts.URL+"/api/v1/catalogs/Partners/"+p["id"].(string), map[string]any{"legal": true, "version": cur["version"]}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("tahrir required_when: %d %v", resp.StatusCode, out)
	}
	if resp, out := doJSON(t, http.MethodPut, ts.URL+"/api/v1/catalogs/Partners/"+p["id"].(string), map[string]any{"legal": true, "tin": "123456789", "version": cur["version"]}); resp.StatusCode/100 != 2 {
		t.Errorf("tahrir to'g'ri: %d %v", resp.StatusCode, out)
	}
}

// Nolga böliş (C-F54): /compute xato bermaydi - böluvçi hali kiritilmagan formada qolgan hisob körinib turadi, saqlaş esa
// majburiy maydonda sababi va maydoni bilan rad etiladi.
func TestSQLite_FormulaDivByZeroAPI(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{"documents/deal.yaml": {Data: []byte(`kind: document
name: Deal
header:
  - {name: amount, type: decimal, precision: 18, scale: 2}
  - {name: months, type: int}
  - {name: monthly, type: decimal, precision: 18, scale: 2, formula: "amount / months"}
  - {name: share, type: decimal, precision: 18, scale: 2, optional: true, formula: "amount / months"}
  - {name: tax, type: decimal, precision: 18, scale: 2, formula: "amount * 12 / 100"}
`)}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, nil, func(*Server) {})
	resp, out := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Deal/compute", map[string]any{"header": map[string]any{"amount": "100.00"}})
	h, _ := out["header"].(map[string]any)
	if resp.StatusCode != http.StatusOK || h["monthly"] != nil || h["share"] != nil || h["tax"] != "12.00" {
		t.Errorf("/compute: %d %v", resp.StatusCode, out)
	}
	resp, out = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Deal", map[string]any{"header": map[string]any{"amount": "100.00", "months": 0}})
	info, _ := out["info"].(map[string]any)
	f, _ := info["field"].(map[string]any)
	if resp.StatusCode != http.StatusBadRequest || out["code"] != "invalid_request" || f["field"] != "monthly" || f["object"] != "Deal" || f["reason"] != "div_by_zero" {
		t.Errorf("saqlaş: %d %v", resp.StatusCode, out)
	}
}
