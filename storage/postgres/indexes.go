package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// E'lon qilingan indekslar (B66, `indexes:`): DDL va ishga tushishdagi sinxronlash (storage.IndexSyncer).

func indexNaming() storage.IndexNaming {
	return storage.IndexNaming{CatalogTable: CatalogTable, DocumentTable: DocumentTable, Column: pgColumnName, Ident: safeIdent}
}

// SyncIndexes — storage.IndexSyncer.
func (e *Engine) SyncIndexes(ctx context.Context, reg *metadata.SchemaRegistry, keepExtra bool) ([]storage.IndexProblem, error) {
	want := storage.DeclaredIndexes(reg, indexNaming())
	have, err := e.declaredIndexNames(ctx)
	if err != nil {
		return nil, err
	}
	wanted := map[string]bool{}
	for _, d := range want {
		wanted[d.Name] = true
	}
	if !keepExtra {
		// Faqat sxemada bor jadvallar bo'yicha: noma'lum jadval indeksiga tegilmaydi.
		tables := map[string]bool{}
		for name := range reg.Catalogs {
			tables[CatalogTable(name)] = true
		}
		for name := range reg.Documents {
			tables[DocumentTable(name)] = true
		}
		for name, table := range have {
			if !wanted[name] && tables[table] {
				if _, err := e.db.ExecContext(ctx, "DROP INDEX IF EXISTS "+name); err != nil {
					return nil, fmt.Errorf("indeks %s o'chirilmadi: %w", name, translateError(err))
				}
			}
		}
	}
	var problems []storage.IndexProblem
	for _, d := range want {
		if _, ok := have[d.Name]; ok {
			continue
		}
		if d.Unique {
			samples, err := e.duplicateValues(ctx, d)
			if err != nil {
				return nil, fmt.Errorf("indeks %s: takrorlar tekshirilmadi: %w", d.Name, err)
			}
			if len(samples) > 0 {
				problems = append(problems, storage.IndexProblem{Index: d, Samples: samples})
				continue
			}
		}
		if _, err := e.db.ExecContext(ctx, d.SQL()); err != nil {
			return nil, fmt.Errorf("indeks %s yaratilmadi: %w", d.Name, translateError(err))
		}
	}
	return problems, nil
}

// duplicateValues — noyob indeksga xalaqit beradigan takrorlangan qiymatlar (ko'pi bilan 3 ta namuna).
func (e *Engine) duplicateValues(ctx context.Context, d storage.DeclaredIndex) ([]string, error) {
	cols := strings.Join(d.Columns, ", ")
	var conds []string
	for i, c := range d.Columns {
		conds = append(conds, c+" IS NOT NULL")
		if !d.NonText[i] {
			conds = append(conds, c+" <> ''")
		}
	}
	q := fmt.Sprintf("SELECT %s, COUNT(*) FROM %s WHERE %s GROUP BY %s HAVING COUNT(*) > 1 LIMIT 3", cols, d.Table, strings.Join(conds, " AND "), cols)
	rows, err := e.db.QueryContext(ctx, q)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		vals := make([]sql.NullString, len(d.Columns))
		var n int64
		dest := make([]any, 0, len(vals)+1)
		for i := range vals {
			dest = append(dest, &vals[i])
		}
		if err := rows.Scan(append(dest, &n)...); err != nil {
			return nil, translateError(err)
		}
		parts := make([]string, len(vals))
		for i, v := range vals {
			parts[i] = v.String
		}
		out = append(out, fmt.Sprintf("%s (%d ta)", strings.Join(parts, " / "), n))
	}
	return out, translateError(rows.Err())
}

// declaredIndexNames — bazadagi e'lon qilingan (uq_/dix_) indekslar: nom -> jadval.
func (e *Engine) declaredIndexNames(ctx context.Context) (map[string]string, error) {
	rows, err := e.db.QueryContext(ctx, "SELECT indexname, tablename FROM pg_indexes WHERE schemaname = current_schema() AND (left(indexname,3) = $1 OR left(indexname,4) = $2)",
		storage.IndexPrefixUnique, storage.IndexPrefixPlain)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var n, t string
		if err := rows.Scan(&n, &t); err != nil {
			return nil, translateError(err)
		}
		out[n] = t
	}
	return out, translateError(rows.Err())
}
