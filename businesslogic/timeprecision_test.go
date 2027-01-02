package businesslogic

import (
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Registr kaliti: skriptga sarlavhadan vaqt, query.run'dan şu vaqtning matni keladi - ikkalasi bitta kalit bölişi şart. SQLite'da
// `created_at` nanosekundli: bittasi yaxlitlansa, çiqim kirim partiyasini topmaydi.
func TestScriptTimeSameKey(t *testing.T) {
	at := time.Date(2026, 9, 14, 10, 30, 0, 123456700, time.UTC)
	f := metadata.FieldDef{Name: "at", Type: metadata.TypeTimestamp}
	fromHeader, err1 := convertFieldValue(f, at)
	fromQuery, err2 := convertFieldValue(f, at.Format(time.RFC3339Nano))
	if err1 != nil || err2 != nil || fromHeader != fromQuery {
		t.Fatalf("sarlavhadan %v (%v), sörovdan %v (%v)", fromHeader, err1, fromQuery, err2)
	}
}
