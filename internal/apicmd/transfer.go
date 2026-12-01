package apicmd

import (
	"context"
	"fmt"
	"log"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/transfer"
)

// runTransfer — `-transfer-to <PostgreSQL DSN>` buyrug'i (2026-09-19): SQLite faylidagi butun ma'lumotni
// BO'SH PostgreSQL bazasiga ko'chiradi. Bajarilgach dastur to'xtaydi (server ishga tushmaydi).
func runTransfer(ctx context.Context, reg *metadata.SchemaRegistry, backend, sqlitePath, pgDSN string) error {
	if backend != "sqlite" {
		return fmt.Errorf("-transfer-to faqat -backend sqlite bilan ishlaydi (manba — SQLite fayli)")
	}
	return transfer.FromFile(ctx, reg, sqlitePath, pgDSN, log.Printf)
}
