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
