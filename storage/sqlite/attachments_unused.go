package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// UnusedAttachments - storage.UnusedAttachments. Bitta öqiş tranzaksiyasi: qidiruv paytida boşqa jadvalga köçgan rasm ham
// körinadi, yozuvçilar esa kutmaydi (WAL).
func (e *Engine) UnusedAttachments(ctx context.Context, table string, before time.Time) ([]storage.Attachment, error) {
	if err := e.EnsureAttachments(ctx); err != nil {
		return nil, err
	}
	conn, err := e.db.Conn(ctx)
	if err != nil {
		return nil, translateError(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN DEFERRED"); err != nil { // BeginTx - IMMEDIATE, yozuvçilarni töxtatardi
		return nil, translateError(err)
	}
	defer func() { _, _ = conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK") }()

	rows, err := conn.QueryContext(ctx, "SELECT "+attachmentCols+" FROM irmoq_attachments WHERE owner_table = ?", table)
	if err != nil {
		return nil, translateError(err)
	}
	var old []storage.Attachment
	for rows.Next() {
		a, err := scanAttachment(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		if a.CreatedAt.Before(before) { // ustun - matn: nanosoniya qismi har xil uzunlikda, SQLda soliştirib bölmaydi
			old = append(old, a)
		}
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}
	sw := storage.NewUnusedSweep(old)
	if sw.Done() {
		return nil, nil
	}
	cols, err := sweepableColumns(ctx, conn)
	if err != nil {
		return nil, err
	}
	for _, c := range cols {
		if err := sweepTable(ctx, conn, c.table, c.cols, sw); err != nil {
			return nil, err
		}
		if sw.Done() {
			return nil, nil
		}
	}
	return sw.Left(), nil
}

func closeRows(rows *sql.Rows) error {
	err := rows.Err()
	if cerr := rows.Close(); err == nil {
		err = cerr
	}
	return translateError(err)
}

type sweepColumns struct {
	table string
	cols  []string
}

// sweepableColumns - irmoq_attachments'dan boşqa jadvallarning matn saqlaşi mumkin bölgan ustunlari (butun sonlilari emas).
func sweepableColumns(ctx context.Context, conn *sql.Conn) ([]sweepColumns, error) {
	rows, err := conn.QueryContext(ctx, `SELECT m.name, c.name, upper(c.type) FROM sqlite_master m, pragma_table_info(m.name) c
		WHERE m.type = 'table' AND m.name NOT LIKE 'sqlite!_%' ESCAPE '!' AND lower(m.name) <> 'irmoq_attachments' ORDER BY m.name, c.cid`)
	if err != nil {
		return nil, translateError(err)
	}
	var out []sweepColumns
	for rows.Next() {
		var table, col, typ string
		if err := rows.Scan(&table, &col, &typ); err != nil {
			rows.Close()
			return nil, translateError(err)
		}
		if strings.Contains(typ, "INT") {
			continue
		}
		if n := len(out); n == 0 || out[n-1].table != table {
			out = append(out, sweepColumns{table: table})
		}
		t := &out[len(out)-1]
		t.cols = append(t.cols, quoteIdent(col))
	}
	return out, closeRows(rows)
}

func sweepTable(ctx context.Context, conn *sql.Conn, table string, cols []string, sw *storage.UnusedSweep) error {
	rows, err := conn.QueryContext(ctx, "SELECT "+strings.Join(cols, ", ")+" FROM "+quoteIdent(table))
	if err != nil {
		return fmt.Errorf("sqlite: %s: %w", table, translateError(err))
	}
	vals, dst := make([]sql.RawBytes, len(cols)), make([]any, len(cols))
	for i := range vals {
		dst[i] = &vals[i]
	}
	versions := strings.EqualFold(table, storage.VersionsTable)
	for rows.Next() && !sw.Done() {
		if err := rows.Scan(dst...); err != nil {
			rows.Close()
			return fmt.Errorf("sqlite: %s: %w", table, translateError(err))
		}
		for _, v := range vals {
			if versions { // siqilgan versiya: oçilmasa - xato, rasm tarixda turgan bölişi mumkin
				plain, err := unpackVersion(v)
				if err != nil {
					rows.Close()
					return err
				}
				v = plain
			}
			sw.Seen(v)
		}
	}
	return closeRows(rows)
}

var _ storage.UnusedAttachments = (*Engine)(nil)
