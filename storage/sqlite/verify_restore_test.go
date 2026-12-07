package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
)

// Zaxirani tiklab tekşirish (B77): to'g'ri nusxa o'tadi (jamlanmalar harakatlar bilan mos); jamlanmasi buzilgan
// nusxa va tashqi kaliti buzilgan nusxa o'tmaydi; asl nusxa fayli o'zgarmaydi.
func TestSQLite_VerifyRestore(t *testing.T) {
	ctx := context.Background()
	reg := mustLoadDDLTestdata(t)
	dir := testutil.TempDir(t)
	src := filepath.Join(dir, "src.db")
	a, err := Open(src)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	ddl, err := GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyDDL(ctx, a.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	if err := a.ConfigureTotals(reg); err != nil {
		t.Fatal(err)
	}
	wh, p1 := seedWarehouseAndItem(t, ctx, a)
	r := stockRow(newUUID(), 1, utc(2026, 9, 5, 0, 0, 0, 0), wh, p1, "10.000", "100.00")
	r.Fields["movement_kind"] = "receipt"
	bulkInsertCommit(t, ctx, a, RegisterTable("Stock"), []storage.Record{r})

	good, err := Backup(ctx, src, filepath.Join(dir, "good.db"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rep, err := VerifyRestore(ctx, good, reg)
	if err != nil || !rep.OK || !rep.TotalsChecked || rep.TotalsBad != 0 || rep.Movements != 1 || rep.Tables == 0 {
		t.Fatalf("to'g'ri nusxa: %+v %v", rep, err)
	}
	if !strings.Contains(rep.Summary(), "jamlanmalar mos") {
		t.Fatalf("summary: %s", rep.Summary())
	}

	// Jamlanma buzilgan: harakat bilan mos emas.
	if _, err := a.DB().ExecContext(ctx, `UPDATE `+RegisterTotalsTable("Stock")+` SET quantity = '999.000'`); err != nil {
		t.Fatal(err)
	}
	bad, err := Backup(ctx, src, filepath.Join(dir, "bad-totals.db"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rep, err = VerifyRestore(ctx, bad, reg)
	if err == nil || rep.OK || rep.TotalsBad == 0 {
		t.Fatalf("buzilgan jamlanma o'tdi: %+v %v", rep, err)
	}

	// Tashqi kalit buzilgan: harakat mavjud bo'lmagan omborga ishora qiladi.
	if _, err := a.DB().ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB().ExecContext(ctx, `UPDATE `+RegisterTotalsTable("Stock")+` SET quantity = '10.000'`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB().ExecContext(ctx, `UPDATE `+RegisterTable("Stock")+` SET warehouse = ?`, newUUID()); err != nil {
		t.Fatal(err)
	}
	fk, err := Backup(ctx, src, filepath.Join(dir, "bad-fk.db"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rep, err = VerifyRestore(ctx, fk, nil)
	if err == nil || rep.OK || rep.FKViolations == 0 {
		t.Fatalf("buzilgan tashqi kalit o'tdi: %+v %v", rep, err)
	}
}
