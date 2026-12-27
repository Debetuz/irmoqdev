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

// Obyekt tarixi (irmoq_events): 0.61 gaça yaratilgan jadvalga `scope` ustuni qöşiladi, eski yozuvlar saqlanadi va doirasi
// nomaʼlum bölib qoladi.
func TestIntegration_EventsScopeColumn(t *testing.T) {
	db := testDB(t)
	freshSchema(t, db, historytest.Schema(t))
	for _, q := range append([]string{"DROP TABLE IF EXISTS irmoq_events"}, historytest.OldEvents("TIMESTAMPTZ")...) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	historytest.RunEvents(t, NewEngine(db))
	historytest.RunEventsAgain(t, NewEngine(db)) // ustun bor: qayta işga tuşiş
}
