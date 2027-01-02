package postgres

import (
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// B66: SQLite bilan bir xil kontrakt.
func TestIntegration_SyncIndexes(t *testing.T) {
	db := testDB(t)
	plain, withUnique := testutil.IndexSchemas(t)
	freshSchema(t, db, plain)
	testutil.RunIndexSyncContract(t, NewEngine(db), CatalogTable("Parts"), plain, withUnique)
}

// O171: SQLite bilan bir xil kontrakt.
func TestIntegration_SyncIndexes_Section(t *testing.T) {
	db := testDB(t)
	plain, indexed := testutil.SectionIndexSchemas(t)
	freshSchema(t, db, plain)
	testutil.RunSectionIndexContract(t, NewEngine(db), plain, indexed, func() []string {
		rows, err := db.Query(`SELECT indexname || ' ' || tablename || substring(indexdef FROM '\(.*\)') FROM pg_indexes
			WHERE schemaname = current_schema() AND indexname LIKE 'dix\_%' ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		return out
	})
}
