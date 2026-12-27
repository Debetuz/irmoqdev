package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// lateReader - ustunlar röyxati bazadan öqilgan, lekin hali keşga yozilmagan paytda after bajariladi.
type lateReader struct {
	execQuerier
	after func()
}

func (l lateReader) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	rows, err := l.execQuerier.QueryContext(ctx, q, args...)
	l.after()
	return rows, err
}

// Konfiguratorda ▶ bosilganda sörovlar töxtamaydi: registrni birinçi marta öqiyotgan sörov migratsiya tozalagan keşga eski
// ustunlarni qayta yozmasligi kerak - aks holda yangi resurs dastur qayta oçilgunça "nomaʼlum ustun" bölib qolardi.
func TestTableColumns_MigrationDuringRead(t *testing.T) {
	ctx := context.Background()
	schema := func(extra string) *metadata.SchemaRegistry {
		reg, err := metadata.LoadFS(fstest.MapFS{"registers/s.yaml": {Data: []byte("kind: register\nname: S\ntype: balance\ndimensions:\n  - {name: item, type: string, length: 20}\n" +
			"lock_order: [item]\nresources:\n  - {name: qty, type: int}\n" + extra)}}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return reg
	}
	e, err := Open(filepath.Join(testutil.TempDir(t), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	ddl, err := GenerateDDL(schema(""))
	if err == nil {
		err = ApplyDDL(ctx, e.DB(), ddl.Statements())
	}
	if err != nil {
		t.Fatal(err)
	}
	old, err := e.tableColumns(ctx, lateReader{e.db, func() {
		if _, err := MigrateSchema(ctx, e, schema("  - {name: fee, type: int}\n"), false); err != nil {
			t.Fatal(err)
		}
	}}, RegisterTable("S"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := old["fee"]; ok {
		t.Fatal("test şarti: öqiş migratsiyadan oldingi ustunlarni köriş kerak edi")
	}
	if _, err := e.ListBalances(ctx, storage.ListBalancesQuery{Register: "S", Dimensions: []string{"item"}, Resources: []string{"qty", "fee"}}); err != nil {
		t.Errorf("yangi resurs: %v", err)
	}
}
