// 0.60.0 töliq sinovidan (2026-12-27) qolgan regressiya testlari: ötkaziş, registr va sonlar toğriligi. Har biri şu sinovda
// topilgan kamçilikni (CHANGELOG 0.60.2) yoki mustaqil hisob bilan soliştirişni ikkala bazada takrorlaydi.
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

type rvBackend struct {
	name string
	open func(*testing.T, *metadata.SchemaRegistry, func(*Server)) *httptest.Server
}

func rvBackends() []rvBackend {
	return []rvBackend{
		{"sqlite", func(t *testing.T, r *metadata.SchemaRegistry, m func(*Server)) *httptest.Server {
			return testServerSQLiteReg(t, r, nil, m)
		}},
		{"postgres", func(t *testing.T, r *metadata.SchemaRegistry, m func(*Server)) *httptest.Server {
			return testServerPostgresReg(t, r, nil, m)
		}},
	}
}

type rvChecker interface {
	CheckTotals(ctx context.Context) ([]storage.TotalsMismatch, error)
}

func rvFile(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

func rvLoad(t *testing.T, fs fstest.MapFS) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fs, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func rvTry(u string) (int, any) {
	resp, err := http.Get(u)
	if err != nil {
		return -1, err.Error()
	}
	defer resp.Body.Close()
	var v any
	_ = json.NewDecoder(resp.Body).Decode(&v)
	return resp.StatusCode, v
}
