package transfer

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// FromFile — buyruq qatoridan ishlatish uchun: SQLite FAYLini ochib (yo'q bo'lsa xato — Open jim yaratib
// yubormasligi uchun), nishon PostgreSQL DSN'iga ulanib, SQLiteToPostgres'ni bajaradi va natijani logf bilan yozadi.
// `cmd/irmoqapi -transfer-to` va `standalone` (`-transfer-to`) shu funksiyani chaqiradi.
func FromFile(ctx context.Context, reg *metadata.SchemaRegistry, sqlitePath, pgDSN string, logf func(string, ...any)) error {
	if _, err := os.Stat(sqlitePath); err != nil {
		return fmt.Errorf("manba SQLite fayli topilmadi: %s", sqlitePath)
	}
	src, err := sqlite.Open(sqlitePath)
	if err != nil {
		return fmt.Errorf("SQLite faylini ochib bo'lmadi: %w", err)
	}
	defer src.Close()
	dst, err := postgres.Open(pgDSN)
	if err != nil {
		return fmt.Errorf("PostgreSQL'ga ulanib bo'lmadi: %w", err)
	}
	defer dst.Close()

	logf("ko'chirish boshlandi: %s -> PostgreSQL (ilova to'xtatilgan bo'lishi kerak)", sqlitePath)
	rep, err := SQLiteToPostgres(ctx, reg, src, dst, Options{Logf: logf})
	if err != nil {
		return err
	}
	logf("KO'CHIRISH TUGADI: %d jadval, %d qator, %s. Tekshiruv (qatorlar soni, decimal yig'indilari, jamlanmalar) o'tdi.",
		len(rep.Tables), rep.Rows, rep.Duration.Round(time.Millisecond))
	logf("Endi PostgreSQL bilan ishga tushiring: irmoqapi -schema <sxema papkasi> -backend postgres -db \"<DSN>\"; eski SQLite fayli o'zgarishsiz qoldi.")
	return nil
}
