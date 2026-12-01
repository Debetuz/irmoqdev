package sqlite

import (
	"context"
	"database/sql"
)

// stmtPreparer — *sql.DB va *sql.Tx ikkalasi ham qondiradi.
type stmtPreparer interface {
	PrepareContext(ctx context.Context, query string) (*sql.Stmt, error)
}

// totalsStmt — jamlanma yangilashidagi takroriy so'rov: ko'p delta bo'lsa BIR marta
// tayyorlanadi (SQL matni har deltada qayta tahlil qilinmaydi — Post'dagi jamlanma
// xarajatining asosiy qismi shu edi, docs/bench), kam bo'lsa oddiy chaqiruv.
type totalsStmt struct {
	conn execQuerier
	q    string
	st   *sql.Stmt
}

const totalsPrepareMin = 3

func newTotalsStmt(ctx context.Context, conn execQuerier, q string, uses int) *totalsStmt {
	s := &totalsStmt{conn: conn, q: q}
	if uses >= totalsPrepareMin {
		if p, ok := conn.(stmtPreparer); ok {
			if st, err := p.PrepareContext(ctx, q); err == nil {
				s.st = st
			}
		}
	}
	return s
}

func (s *totalsStmt) exec(ctx context.Context, args ...any) (sql.Result, error) {
	if s.st != nil {
		return s.st.ExecContext(ctx, args...)
	}
	return s.conn.ExecContext(ctx, s.q, args...)
}

func (s *totalsStmt) queryRow(ctx context.Context, args ...any) *sql.Row {
	if s.st != nil {
		return s.st.QueryRowContext(ctx, args...)
	}
	return s.conn.QueryRowContext(ctx, s.q, args...)
}

func (s *totalsStmt) close() {
	if s.st != nil {
		_ = s.st.Close()
	}
}
