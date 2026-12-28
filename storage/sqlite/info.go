package sqlite

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Ma'lumot registri (InformationRegister) runtime'i — 2026-09-14,
// `storage/postgres/info.go` bilan bir xil semantika.

// checkUpsert — postgres paketidagi bilan bir xil cheklovlar (ataylab nusxa).
func checkUpsert(rec storage.Record, keyColumns []string) error {
	if !strings.HasPrefix(rec.Table, "info_") {
		return fmt.Errorf("sqlite: Upsert faqat ma'lumot registri (info_) jadvallari uchun, berilgan: %q", rec.Table)
	}
	if rec.ID != "" {
		return fmt.Errorf("sqlite: Upsert: %q jadvalida sintetik id yo'q — Record.ID bo'sh bo'lishi kerak", rec.Table)
	}
	if len(keyColumns) == 0 {
		return fmt.Errorf("sqlite: Upsert: keyColumns bo'sh")
	}
	for _, k := range keyColumns {
		if strings.EqualFold(k, colPeriod) {
			return fmt.Errorf("sqlite: Upsert: %q — periodik registr tarixi qayta yozilmaydi: %w", rec.Table, storage.ErrAppendOnly)
		}
		if _, ok := rec.Fields[k]; !ok {
			return fmt.Errorf("sqlite: Upsert: kalit ustun %q Record.Fields'da yo'q", k)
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
func (e *Engine) upsertOn(ctx context.Context, x execQuerier, rec storage.Record, keyColumns []string) error {
	cols, err := e.tableColumns(ctx, x, rec.Table)
	if err != nil {
		return err
	}

	isKey := make(map[string]bool, len(keyColumns))
	keys := make([]string, len(keyColumns))
	for i, k := range keyColumns {
		keys[i] = sqliteColumnName(k)
		isKey[keys[i]] = true
	}

	var colNames, set []string
	var args []any
	for _, f := range sortedKeys2(rec.Fields) {
		col, err := lookupColumn(cols, rec.Table, f)
		if err != nil {
			return err
		}
		v, err := toDBValue(col, rec.Fields[f])
		if err != nil {
			return fmt.Errorf("%s.%s: %w", rec.Table, sqliteColumnName(f), err)
		}
		name := sqliteColumnName(f)
		colNames = append(colNames, name)
		args = append(args, v)
		if !isKey[name] {
			set = append(set, fmt.Sprintf("%s = excluded.%s", name, name))
		}
	}
	now := formatTime(time.Now())
	for _, c := range []string{colCreatedAt, colUpdatedAt} {
		if _, ok := cols[c]; ok {
			if _, given := rec.Fields[c]; !given {
				colNames = append(colNames, c)
				args = append(args, now)
			}
		}
	}
	if _, ok := cols[colUpdatedAt]; ok {
		set = append(set, colUpdatedAt+" = excluded."+colUpdatedAt)
	}
	if len(set) == 0 {
		return fmt.Errorf("sqlite: Upsert: %q — yangilanadigan ustun yo'q", rec.Table)
	}

	q := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) ON CONFLICT (%s) DO UPDATE SET %s",
		rec.Table, strings.Join(colNames, ", "), strings.TrimSuffix(strings.Repeat("?, ", len(colNames)), ", "),
		strings.Join(keys, ", "), strings.Join(set, ", "))
	_, err = x.ExecContext(ctx, q, args...)
	return translateError(err)
}

// SliceLast — postgres'dagi bilan bir xil korrelyatsiyali so'rov. period
// qat'iy formatlangan matn (timeLayout) — MAX va <= xronologik to'g'ri.
func (e *Engine) SliceLast(ctx context.Context, q storage.SliceLastQuery) ([]storage.Record, error) {
	return e.sliceLastOn(ctx, e.db, q)
}

func (e *Engine) sliceLastOn(ctx context.Context, conn execQuerier, q storage.SliceLastQuery) ([]storage.Record, error) {
	if len(q.Dimensions) == 0 {
		return nil, fmt.Errorf("sqlite: SliceLast: Dimensions bo'sh")
	}
	table := InfoRegisterTable(q.Register)
	cols, err := e.tableColumns(ctx, conn, table)
	if err != nil {
		return nil, err
	}
	dimKinds := make([]column, len(q.Dimensions))
	corr := make([]string, len(q.Dimensions))
	outer := make([]string, len(q.Dimensions))
	for i, d := range q.Dimensions {
		col, err := lookupColumn(cols, table, d)
		if err != nil {
			return nil, err
		}
		name := sqliteColumnName(d)
		dimKinds[i] = col
		corr[i] = fmt.Sprintf("t2.%s = t.%s", name, name)
		outer[i] = "t." + name
	}

	var args []any
	sub := fmt.Sprintf("SELECT MAX(t2.%s) FROM %s t2 WHERE %s", colPeriod, table, strings.Join(corr, " AND "))
	if q.AsOf != nil {
		sub += fmt.Sprintf(" AND t2.%s <= ?", colPeriod)
		args = append(args, formatTime(*q.AsOf))
	}
	where := fmt.Sprintf("t.%s = (%s)", colPeriod, sub)

	if len(q.Keys) > 0 {
		dimSet := make([]string, len(q.Dimensions))
		copy(dimSet, q.Dimensions)
		tuples := make([]string, len(q.Keys))
		for ki, k := range q.Keys {
			if !sameKeySet(dimSet, k.Dims) {
				return nil, fmt.Errorf("sqlite: SliceLast: Keys[%d] registrning o'lchovlar to'plamiga (%v) mos emas", ki, q.Dimensions)
			}
			for di, d := range q.Dimensions {
				v, err := toDBValue(dimKinds[di], k.Dims[d])
				if err != nil {
					return nil, fmt.Errorf("sqlite: SliceLast: %s.%s: %w", table, d, err)
				}
				args = append(args, v)
			}
			tuples[ki] = "(" + strings.TrimSuffix(strings.Repeat("?, ", len(q.Dimensions)), ", ") + ")"
		}
		if len(q.Dimensions) == 1 {
			where += fmt.Sprintf(" AND %s IN (%s)", outer[0], strings.TrimSuffix(strings.Repeat("?, ", len(q.Keys)), ", "))
		} else {
			where += fmt.Sprintf(" AND (%s) IN (VALUES %s)", strings.Join(outer, ", "), strings.Join(tuples, ", "))
		}
	}

	query := fmt.Sprintf("SELECT t.* FROM %s t WHERE %s ORDER BY %s", table, where, strings.Join(outer, ", "))
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	return scanRecords(rows, table)
}
