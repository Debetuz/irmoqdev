package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/storage"
)

// storage.TxEngine ning PostgreSQL tomoni: kutmaydigan qulf, COMMIT dan oldingi yozuvlar, tranzaksiya raqami va yakuni.

// TxLimits - storage.TxLimiter. Yozuvçilar bir-birini faqat umumiy kalitda kutadi, şuning uçun Hold SQLite'dagidan uzun.
func (e *Engine) TxLimits() storage.TxLimits {
	return storage.TxLimits{Wait: 10 * time.Second, Hold: 15 * time.Second, Commit: 10 * time.Second, Total: 30 * time.Second}
}

// Bound - storage.TxBounder. Ikkala muddat ham faqat şu tranzaksiyaga: statement_timeout - baza dastur ketganini bilmay sörovni
// bajarayotgan yoki qulf kutayotgan payt, idle_in_transaction_session_timeout - javobni yuborib, keyingi buyruqni kutayotgan
// payt. Bazada bundan qisqa muddat qöyilgan bölsa, öşa qoladi.
func (t *pgTx) Bound(ctx context.Context, d time.Duration) error {
	ms := max(d.Milliseconds(), 1)
	_, err := t.tx.ExecContext(ctx, fmt.Sprintf("SELECT set_config(n, '%dms', true) FROM unnest(ARRAY['statement_timeout', 'idle_in_transaction_session_timeout']) AS n "+
		"WHERE current_setting(n) = '0' OR current_setting(n)::interval > '%dms'::interval", ms, ms))
	return translateError(err)
}

// TryLock - storage.TxLocker: hamma kalit bitta sörovda.
func (t *pgTx) TryLock(ctx context.Context, keys []storage.LockKey) ([]storage.LockKey, error) {
	byID := make(map[string]storage.LockKey, len(keys))
	ids := make([]string, 0, len(keys))
	for _, k := range keys {
		id := k.Register + "|" + k.Key.Hash()
		if _, ok := byID[id]; !ok {
			byID[id] = k
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, strings.Compare)
	nums := make([]int64, len(ids))
	for i, id := range ids {
		nums[i] = advisoryLockKey(id)
	}
	rows, err := t.tx.QueryContext(ctx, "SELECT n, pg_try_advisory_xact_lock(k) FROM unnest($1::bigint[]) WITH ORDINALITY AS u(k, n) ORDER BY n", pq.Array(nums))
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var busy []storage.LockKey
	for rows.Next() {
		var n int
		var ok bool
		if err := rows.Scan(&n, &ok); err != nil {
			return nil, translateError(err)
		}
		if !ok {
			busy = append(busy, byID[ids[n-1]])
		}
	}
	return busy, translateError(rows.Err())
}

// PrepareCommit - storage.TxPreparer.
func (t *pgTx) PrepareCommit(ctx context.Context) error {
	err := t.e.writeVersions(ctx, t.tx, t.hist)
	t.hist = nil
	return err
}

// TxID - storage.TxOutcome.
func (t *pgTx) TxID(ctx context.Context) (string, error) {
	var id string
	err := t.tx.QueryRowContext(ctx, "SELECT txid_current()::text").Scan(&id)
	return id, translateError(err)
}

// TxStatus - storage.TxStatuser. known false - raqam juda eski, natijasi saqlanmagan.
func (e *Engine) TxStatus(ctx context.Context, id string) (committed, running, known bool, err error) {
	var st sql.NullString
	if err := e.db.QueryRowContext(ctx, "SELECT txid_status($1::bigint)", id).Scan(&st); err != nil {
		return false, false, false, translateError(err)
	}
	return st.String == "committed", st.String == "in progress", st.Valid, nil
}
