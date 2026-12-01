package sqlite

import (
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// B64: konfiguratsiya qatlami - yozish, almashtirish, o'chirish, tartib, ikkilik mazmun, versiyalar.
func TestSQLite_ConfigLayer(t *testing.T) {
	e, _ := testEngine(t)
	testutil.RunConfigLayerContract(t, e)
}
