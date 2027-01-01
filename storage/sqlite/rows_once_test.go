package sqlite

import (
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage/sqlgen"
)

// Jadval parametri (`FROM &Rows(...)`) neça joyda bölsa ham JSON bir marta öqiladi: boğlangan içki sörovda har qator uçun qayta
// öqilsa, 1000 qatorda sörov 12 marta sekinlaşadi. Vaqt ölçanmaydi: u kompyuterga va `-race` ga boğliq.
func TestRows_ReadOnce(t *testing.T) {
	plan, err := query.Prepare(`SELECT COUNT(*) AS c FROM &A(n int) AS a WHERE a.n = (SELECT MAX(b.n) FROM &A(n int) AS b WHERE b.n >= a.n)`, &metadata.SchemaRegistry{})
	if err != nil {
		t.Fatal(err)
	}
	vals, err := sqlgen.BindArgs(plan.Params, map[string]any{"A": []any{map[string]any{"n": 1}}})
	if err != nil {
		t.Fatal(err)
	}
	q, err := sqlgen.Generate(plan, sqliteDialect{}, vals)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(q.SQL, "json_each(") != 1 || !strings.Contains(q.SQL, " AS MATERIALIZED (") {
		t.Errorf("JSON bir marta öqilişi kerak:\n%s", q.SQL)
	}
}
