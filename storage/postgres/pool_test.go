package postgres

import (
	"database/sql"
	"testing"
)

func TestConfigurePool(t *testing.T) {
	db, err := sql.Open("postgres", "postgres://x@127.0.0.1:1/x") // ulanmaydi, faqat pul sozlamasi
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	configurePool(db)
	if got := db.Stats().MaxOpenConnections; got != defaultMaxOpenConns {
		t.Fatalf("standart MaxOpen=%d, kutilgan %d", got, defaultMaxOpenConns)
	}

	t.Setenv("IRMOQ_PG_MAX_CONNS", "4")
	configurePool(db)
	if got := db.Stats().MaxOpenConnections; got != 4 {
		t.Fatalf("env bilan MaxOpen=%d, kutilgan 4", got)
	}

	t.Setenv("IRMOQ_PG_MAX_CONNS", "abc") // noto'g'ri qiymat — standartga qaytadi
	configurePool(db)
	if got := db.Stats().MaxOpenConnections; got != defaultMaxOpenConns {
		t.Fatalf("noto'g'ri env: MaxOpen=%d", got)
	}
}
