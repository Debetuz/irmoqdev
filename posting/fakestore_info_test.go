package posting

import (
	"context"

	"github.com/Debetuz/irmoqdev/storage"
)

// Ma'lumot registri metodlari (2026-09-14) — posting ularni ATAYLAB
// ishlatmaydi; chaqirilsa kutilmagan yangi bog'liqlik degani.

func (s *fakeStore) Upsert(ctx context.Context, rec storage.Record, keyColumns []string) error {
	panic("posting storage.Engine.Upsert'ni chaqirmasligi kerak")
}

func (s *fakeStore) SliceLast(ctx context.Context, q storage.SliceLastQuery) ([]storage.Record, error) {
	panic("posting storage.Engine.SliceLast'ni chaqirmasligi kerak")
}
