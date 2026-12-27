package sqlite

import (
	"context"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// SchemaTables - şu sxema uçun yaratiladigan jadvallar nomi (platformaning irmoq_ xizmat jadvallarisiz).
func SchemaTables(reg *metadata.SchemaRegistry) ([]string, error) {
	ddl, err := GenerateDDL(reg)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, stmt := range ddl.CreateTables {
		if t := strings.ToLower(wordAfter(stmt, "CREATE TABLE ")); t != "" && !strings.HasPrefix(t, "irmoq_") {
			out = append(out, t)
		}
	}
	return out, nil
}

// DataTables - bazadagi hamma jadval (platformaning irmoq_ xizmat jadvallarisiz), nom tartibida. SchemaTables bilan
// soliştirib, sxemaning birorta jadvali yöq baza (yangi yoki begona) işdan oldin aniqlanadi.
func (e *Engine) DataTables(ctx context.Context) ([]string, error) {
	rows, err := e.db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite!_%' ESCAPE '!' ORDER BY name`)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, translateError(err)
		}
		if n = strings.ToLower(n); !strings.HasPrefix(n, "irmoq_") {
			out = append(out, n)
		}
	}
	return out, translateError(rows.Err())
}
