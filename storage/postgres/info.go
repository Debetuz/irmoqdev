package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/storage"
)

// Ma'lumot registri (InformationRegister) runtime'i — 2026-09-14. Dizayn:
// CLAUDE.md "InformationRegisterDef" va "Ma'lumot registri storage".

// checkUpsert — Upsert'ning backend'dan mustaqil cheklovlari (storage.Engine.
// Upsert doc-izohi; sqlite paketida ataylab nusxa).
func checkUpsert(rec storage.Record, keyColumns []string) error {
	if !strings.HasPrefix(rec.Table, "info_") {
		return fmt.Errorf("postgres: Upsert faqat ma'lumot registri (info_) jadvallari uchun, berilgan: %q", rec.Table)
	}
	if rec.ID != "" {
		return fmt.Errorf("postgres: Upsert: %q jadvalida sintetik id yo'q — Record.ID bo'sh bo'lishi kerak", rec.Table)
	}
	if len(keyColumns) == 0 {
		return fmt.Errorf("postgres: Upsert: keyColumns bo'sh")
	}
	for _, k := range keyColumns {
		if strings.EqualFold(k, colPeriod) {
			return fmt.Errorf("postgres: Upsert: %q — periodik registr tarixi qayta yozilmaydi: %w", rec.Table, storage.ErrAppendOnly)
		}
		if _, ok := rec.Fields[k]; !ok {
			return fmt.Errorf("postgres: Upsert: kalit ustun %q Record.Fields'da yo'q", k)
		}
	}
	return nil
}

func (e *Engine) Upsert(ctx context.Context, rec storage.Record, keyColumns []string) error {
	if err := checkUpsert(rec, keyColumns); err != nil {
		return err
	}
	if e.cfg().audited[rec.Table] {
		return e.auditedUpsert(ctx, rec, keyColumns)
	}
	return e.upsertOn(ctx, e.db, rec, keyColumns)
}

// upsertOn — UPSERT'ni berilgan ijrochida (e.db yoki tranzaksiya) bajaradi.
func (e *Engine) upsertOn(ctx context.Context, x interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}, rec storage.Record, keyColumns []string) error {
	cols, args := recordColumns(rec)
	placeholders := make([]string, len(args))
	for i := range args {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
	}
	isKey := make(map[string]bool, len(keyColumns))
	keys := make([]string, len(keyColumns))
	for i, k := range keyColumns {
		keys[i] = pgColumnName(k)
		isKey[keys[i]] = true
	}
	var set []string
	for _, c := range cols {
		if !isKey[c] {
			set = append(set, fmt.Sprintf("%s = EXCLUDED.%s", c, c))
		}
	}
	set = append(set, colUpdatedAt+" = now()")

	q := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) ON CONFLICT (%s) DO UPDATE SET %s",
		rec.Table, strings.Join(cols, ", "), strings.Join(placeholders, ", "), strings.Join(keys, ", "), strings.Join(set, ", "))
	_, err := x.ExecContext(ctx, q, args...)
	return writeError(err, rec.Table, storage.Record{Fields: rec.Fields})
}

// SliceLast — korrelyatsiyali so'rov: har qator uchun "shu o'lchovlar
// bo'yicha period <= AsOf bo'lgan eng katta period"ga teng qatorlar. PK
// (o'lchovlar..., period) indeksi aynan shu so'rovga mos.
func (e *Engine) SliceLast(ctx context.Context, q storage.SliceLastQuery) ([]storage.Record, error) {
	return e.sliceLastOn(ctx, e.db, q)
}

func (e *Engine) sliceLastOn(ctx context.Context, conn execQuerier, q storage.SliceLastQuery) ([]storage.Record, error) {
	if len(q.Dimensions) == 0 {
		return nil, fmt.Errorf("postgres: SliceLast: Dimensions bo'sh")
	}
	table := InfoRegisterTable(q.Register)
	dimCols := make([]string, len(q.Dimensions))
	corr := make([]string, len(q.Dimensions))
	outer := make([]string, len(q.Dimensions))
	for i, d := range q.Dimensions {
		dimCols[i] = pgColumnName(d)
		corr[i] = fmt.Sprintf("t2.%s = t.%s", dimCols[i], dimCols[i])
		outer[i] = "t." + dimCols[i]
	}

	var args []any
	sub := fmt.Sprintf("SELECT MAX(t2.%s) FROM %s t2 WHERE %s", colPeriod, table, strings.Join(corr, " AND "))
	if q.AsOf != nil {
		args = append(args, *q.AsOf)
		sub += fmt.Sprintf(" AND t2.%s <= $%d", colPeriod, len(args))
	}
	where := fmt.Sprintf("t.%s = (%s)", colPeriod, sub)

	if len(q.Keys) > 0 {
		tuples := make([]string, len(q.Keys))
		for ki, k := range q.Keys {
			if !sameKeySet(sortedStrings(q.Dimensions), k.Dims) {
				return nil, fmt.Errorf("postgres: SliceLast: Keys[%d] registrning o'lchovlar to'plamiga (%v) mos emas", ki, q.Dimensions)
			}
			ph := make([]string, len(q.Dimensions))
			for di, d := range q.Dimensions {
				args = append(args, k.Dims[d])
				ph[di] = fmt.Sprintf("$%d", len(args))
			}
			tuples[ki] = "(" + strings.Join(ph, ", ") + ")"
		}
		where += fmt.Sprintf(" AND (%s) IN (%s)", strings.Join(outer, ", "), strings.Join(tuples, ", "))
	}

	query := fmt.Sprintf("SELECT t.* FROM %s t WHERE %s ORDER BY %s", table, where, strings.Join(outer, ", "))
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		err = translateError(err)
		if keys, ok := possibleKeys(ctx, conn, table, q.Keys, err); ok {
			if len(keys) == 0 { // bo'sh Keys "hammasi" degani - bu yerda esa hech biri yo'q
				return nil, nil
			}
			q.Keys = keys
			return e.sliceLastOn(ctx, conn, q)
		}
		return nil, err
	}
	defer rows.Close()
	return scanRecords(rows, table)
}

func sortedStrings(in []string) []string {
	m := make(map[string]any, len(in))
	for _, s := range in {
		m[s] = nil
	}
	return sortedMapKeys(m)
}
