package postgres

import (
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// B64: SQLite bilan bir xil kontrakt ssenariysi (storage/sqlite/configlayer_test.go).
func TestIntegration_ConfigLayer(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	testutil.RunConfigLayerContract(t, NewEngine(db))
}
