package postgres

import (
	"context"

	"github.com/Debetuz/irmoqdev/storage"
)

// Stats — ma'lumotlar bazasi hajmi. MovementRows hisoblanmaydi (0): PostgreSQL uchun "serverga o'tish"
// ogohlantirishi yo'q (storage.Assess), keraksiz count(*) qilinmaydi.
func (e *Engine) Stats(ctx context.Context) (storage.StorageStats, error) {
	var size int64
	if err := e.db.QueryRowContext(ctx, "SELECT pg_database_size(current_database())").Scan(&size); err != nil {
		return storage.StorageStats{}, translateError(err)
	}
	return storage.StorageStats{Backend: "postgres", SizeBytes: size}, nil
}

var _ storage.StatsProvider = (*Engine)(nil)
