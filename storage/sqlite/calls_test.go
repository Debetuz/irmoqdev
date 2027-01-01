package sqlite

import (
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

func TestSQLite_Calls(t *testing.T) {
	e, _ := testEngine(t)
	testutil.RunCallStoreContract(t, e)
}
