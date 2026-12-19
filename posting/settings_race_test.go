package posting

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// settingsFakeStore - sozlamalarni ham saqlaydigan soxta Engine (taqiqlaş sanasi poygasi uçun).
type settingsFakeStore struct {
	*fakeStore
	settings map[string]string
	guards   int
}

func (s *settingsFakeStore) Setting(ctx context.Context, key string) (string, bool, error) {
	v, ok := s.settings[key]
	return v, ok, nil
}

func (s *settingsFakeStore) SetSetting(ctx context.Context, key, value string) error {
	s.settings[key] = value
	return nil
}

func (s *settingsFakeStore) BeginTx(ctx context.Context) (storage.Tx, error) {
	tx, err := s.fakeStore.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	return &settingsFakeTx{fakeTx: tx.(*fakeTx), s: s}, nil
}

type settingsFakeTx struct {
	*fakeTx
	s *settingsFakeStore
}

func (t *settingsFakeTx) Setting(ctx context.Context, key string) (string, bool, error) {
	return t.s.Setting(ctx, key)
}

func (t *settingsFakeTx) SetSetting(ctx context.Context, key, value string) error {
	return t.s.SetSetting(ctx, key, value)
}

func (t *settingsFakeTx) GuardSettings(ctx context.Context, exclusive bool) error {
	t.s.guards++
	return nil
}

// Tekşiruv №9 (2026-12-20): taqiqlaş sanasi tranzaksiyadan oldin tekşirilib, Commit'gaça özgarsa, hujjat yopilgan
// davrga ötib ketardi. Endi tranzaksiya içida qayta tekşiriladi.
func TestPost_PeriodLockRecheckedInsideTx(t *testing.T) {
	reg := testSchema(t)
	doc := testDocument(t, reg, saleScriptWithCheck)
	store := &settingsFakeStore{fakeStore: newFakeStore(), settings: map[string]string{}}
	dims := map[string]any{"item": "item-1", "warehouse": "wh-1"}
	store.setBalance("Stock", dims, map[string]string{"quantity": "10"})
	period := time.Date(2026, 3, 15, 10, 0, 0, 0, time.UTC)
	// Qulf olingandan keyin (tranzaksiya içida) boşqa foydalanuvçi davrni yopadi.
	store.onLock = func() { store.settings["lock_date"] = "2026-03-31" }

	_, err := Post(context.Background(), reg, store, newCountingEngine(), Input{
		Document:   doc,
		DocumentID: "doc-lock",
		Period:     period,
		Sections:   map[string][]map[string]interface{}{"rows": {{"item": "item-1", "warehouse": "wh-1", "qty": "4"}}},
		Prefetch: []storage.BalanceQuery{
			{Register: "Stock", Resources: []string{"quantity"}, Keys: []storage.BalanceKey{{Dims: dims}}},
		},
	})
	if !errors.Is(err, storage.ErrPeriodLocked) {
		t.Fatalf("ErrPeriodLocked kutilgan edi, keldi: %v", err)
	}
	if len(store.committed) != 0 || len(store.updateCalls) != 0 {
		t.Fatalf("hech narsa yozilmasligi kerak edi: %v %v", store.committed, store.updateCalls)
	}
	if store.guards == 0 {
		t.Fatal("GuardSettings çaqirilmadi")
	}
}
