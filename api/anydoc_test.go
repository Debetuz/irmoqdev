package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// P10 (2026-12-02): "Har qanday hujjat" tarkibiy havolasi (`ref: Document.*`).
func TestSQLite_AnyDocRef_P10(t *testing.T) {
	fsys := fstest.MapFS{
		"catalogs/counterparties.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: Counterparties\nattributes:\n  - name: title\n    type: string\n    length: 100\n")},
		"registers/settlements.yaml": &fstest.MapFile{Data: []byte(
			"kind: register\nname: Settlements\ntype: balance\ndimensions:\n" +
				"  - name: counterparty\n    type: ref\n    ref: Catalog.Counterparties\n" +
				"  - name: document\n    type: ref\n    ref: Document.*\n" +
				"lock_order: [counterparty, document]\ntotals:\n  enabled: false\nresources:\n" +
				"  - name: amount\n    type: decimal\n    precision: 18\n    scale: 2\n")},
		"documents/sale.yaml": &fstest.MapFile{Data: []byte(
			"kind: document\nname: Sale\nheader:\n" +
				"  - name: customer\n    type: ref\n    ref: Catalog.Counterparties\n" +
				"  - name: amount\n    type: decimal\n    precision: 18\n    scale: 2\n" +
				"post_registers: [Settlements]\nscript_inline: |\n" +
				"  movements.Settlements.add({movement_kind: \"receipt\", counterparty: header.customer, document: \"Document.Sale:\" + document_id, amount: decimal(header.amount)})\n")},
		"documents/service_act.yaml": &fstest.MapFile{Data: []byte(
			"kind: document\nname: ServiceAct\nheader:\n" +
				"  - name: customer\n    type: ref\n    ref: Catalog.Counterparties\n" +
				"  - name: amount\n    type: decimal\n    precision: 18\n    scale: 2\n" +
				"  - name: bad_ref\n    type: string\n    length: 100\n    optional: true\n" +
				"post_registers: [Settlements]\nscript_inline: |\n" +
				"  docRef := \"Document.ServiceAct:\" + document_id\n" +
				"  if header.bad_ref != \"\" { docRef = header.bad_ref }\n" +
				"  movements.Settlements.add({movement_kind: \"receipt\", counterparty: header.customer, document: docRef, amount: decimal(header.amount)})\n")},
	}
	reg, err := metadata.LoadFS(fsys, ".")
	if err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "p10.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := sqlite.ApplyDDL(ctx, eng.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	srv := NewServer(reg, eng)
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)

	resp, cp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Counterparties", map[string]any{"title": "Mijoz"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("cp: %d %v", resp.StatusCode, cp)
	}
	cpID := cp["id"].(string)

	// 1. Sale hujjatini yaratish va o'tkazish
	resp, saleDoc := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale", map[string]any{
		"header": map[string]any{"customer": cpID, "amount": "100.00"},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Sale create: %d %v", resp.StatusCode, saleDoc)
	}
	saleID := saleDoc["id"].(string)
	resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+saleID+"/post", map[string]any{"period": "2026-12-02T10:00:00Z"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Sale post: %d %v", resp.StatusCode, got)
	}

	// 2. ServiceAct hujjatini yaratish va o'tkazish
	resp, actDoc := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/ServiceAct", map[string]any{
		"header": map[string]any{"customer": cpID, "amount": "250.00"},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("ServiceAct create: %d %v", resp.StatusCode, actDoc)
	}
	actID := actDoc["id"].(string)
	resp, got = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/ServiceAct/"+actID+"/post", map[string]any{"period": "2026-12-02T11:00:00Z"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ServiceAct post: %d %v", resp.StatusCode, got)
	}

	// 3. Bazada ikki xil hujjat turi yozilganini tekshirish
	var cnt int
	if err := eng.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM "register_settlements" WHERE document_type IN ('Document.Sale', 'Document.ServiceAct')`).Scan(&cnt); err != nil {
		t.Fatal(err)
	}
	if cnt != 2 {
		t.Fatalf("register_settlements da 2 ta harakat kutilgan edi, olindi: %d", cnt)
	}

	// 4. Mavjud bo'lmagan hujjatga havola rad etilishi kerak
	resp, badDoc := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/ServiceAct", map[string]any{
		"header": map[string]any{"customer": cpID, "amount": "50.00", "bad_ref": "Document.Sale:00000000-0000-0000-0000-000000000000"},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("badDoc create: %d %v", resp.StatusCode, badDoc)
	}
	badID := badDoc["id"].(string)
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/ServiceAct/"+badID+"/post", map[string]any{"period": "2026-12-02T12:00:00Z"})
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("mavjud bo'lmagan hujjatga havola rad etilishi kerak edi")
	}
}
