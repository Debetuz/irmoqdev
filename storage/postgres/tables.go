package postgres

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
	rows, err := e.db.QueryContext(ctx, `SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'p', 'f') AND pg_table_is_visible(c.oid) AND n.nspname NOT IN ('pg_catalog', 'information_schema') ORDER BY c.relname`)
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
