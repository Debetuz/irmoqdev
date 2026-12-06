package postgres

import (
	"testing"

	"github.com/Debetuz/irmoqdev/storage/historytest"
)

// O'zgarishlar tarixi (2026-12-07): storage/historytest ssenariysi PostgreSQL'da.
func TestIntegration_History(t *testing.T) {
	db := testDB(t)
	reg := historytest.Schema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	e.ConfigureTotals(reg)
	historytest.Run(t, e, CatalogTable("Items"), CatalogTable("Units"), DocumentTable("Sale"), DocumentSectionTable("Sale", "rows"))
}
