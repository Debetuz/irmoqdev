package api

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// `query:` hisobotining havola ustuni bilan solishtirilgan parametri (2026-12-15) /metadata filtrlarida havola maydoni
// bo'lib chiqadi (ref_kind/ref_name) — UI uni ro'yxatdan tanlatadi (akt sverkada kontragent).
func TestReportQueryParam_RefFilter(t *testing.T) {
	dir := copySchemaToTemp(t)
	src := `kind: report
name: CustomerSales
title: Xaridor sotuvlari
query: |
  SELECT s.number AS n
  FROM Document.Sale AS s
  WHERE s.customer = &Customer AND s.created_at >= &From
`
	if err := os.WriteFile(filepath.Join(dir, "reports", "customer_sales.yaml"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]fieldJSON{}
	for _, f := range reportFilterFields(reg.Reports["CustomerSales"]) {
		got[f.Name] = f
	}
	if f := got["Customer"]; f.RefKind != "catalog" || f.RefName != "Counterparties" {
		t.Errorf("Customer: ref_kind=%q ref_name=%q, kutilgan catalog/Counterparties (%+v)", f.RefKind, f.RefName, f)
	}
	if f := got["From"]; f.Type != "timestamp" || f.RefKind != "" {
		t.Errorf("From: %+v", f)
	}
}
