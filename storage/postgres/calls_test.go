package postgres

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

func TestIntegration_Calls(t *testing.T) {
	db := testDB(t)
	freshSchema(t, db, mustLoadIntegrationSchema(t))
	for _, q := range []string{"DROP TABLE IF EXISTS irmoq_calls", "DROP TABLE IF EXISTS irmoq_phone_lease"} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	testutil.RunCallStoreContract(t, NewEngine(db))
}

// TestIntegration_BasePlaceOrdinaryUser - baza joyini oddiy (superuser bölmagan) foydalanuvçi ham biladi, boşqa bazada u boşqa.
func TestIntegration_BasePlaceOrdinaryUser(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	own, err := NewEngine(db).BasePlace(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.ExecContext(ctx, "DROP ROLE IF EXISTS irmoq_oddiy"); err != nil {
		t.Skip("rol öçirilmadi:", err)
	}
	if _, err := c.ExecContext(ctx, "CREATE ROLE irmoq_oddiy"); err != nil {
		t.Skip("rol oçilmadi:", err)
	}
	defer c.ExecContext(ctx, "RESET ROLE; DROP ROLE irmoq_oddiy")
	if _, err := c.ExecContext(ctx, "SET ROLE irmoq_oddiy"); err != nil {
		t.Fatal(err)
	}
	var place string
	if err := c.QueryRowContext(ctx, placeSQL).Scan(&place); err != nil || place != own {
		t.Fatalf("%q %q %v", place, own, err)
	}
	u, err := url.Parse(os.Getenv("IRMOQ_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/postgres"
	other, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if p, err := NewEngine(other).BasePlace(ctx); err != nil || p == own || p == "" {
		t.Fatalf("boşqa baza joyi: %q %v", p, err)
	}
}
