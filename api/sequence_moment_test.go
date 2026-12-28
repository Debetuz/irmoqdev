package api

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

// beginStore - keyingi birinçi BeginTx'dan oldin on çaqiriladi (skript işlab bölgan, harakat raqamlari berilgan, qulf hali yöq).
type beginStore struct {
	storage.Engine
	storage.SettingsStore
	on atomic.Pointer[func()]
}

func (b *beginStore) BeginTx(ctx context.Context) (storage.Tx, error) {
	if on := b.on.Swap(nil); on != nil {
		(*on)()
	}
	return b.Engine.BeginTx(ctx)
}

// Bir xil sana-vaqt: kirim harakatlari raqam olgaç, lekin yozilişidan oldin öşa lahzaga sotuv ötdi. Qayta ötkazişda sotuv
// kirimdan keyin turadi (tartib - sana, keyin raqam), demak uning tannarxi eskirgan. Avval faqat keyingi SANA qaralardi.
func TestSequence_SameMomentLater(t *testing.T) {
	const at = "2026-01-10T09:00:00Z"
	onRepostBases(t, func(t *testing.T, e *repostEnv) {
		e.doc("Receipt", "10", at, true)
		late, sale := e.doc("Receipt", "10", at, false), e.doc("Sale", "5", at, false)
		post := func(doc, id string) { e.ok("POST", "documents/"+doc+"/"+id+"/post", map[string]any{}) }
		if got := e.ok("GET", "repost", nil)["sequence_from"]; got != nil {
			t.Fatalf("boşida belgi: %v", got)
		}
		real := e.srv.Store
		bs := &beginStore{Engine: real, SettingsStore: real.(storage.SettingsStore)}
		hook := func() { e.srv.Store = real; post("Sale", sale) }
		bs.on.Store(&hook)
		e.srv.Store = bs
		post("Receipt", late)
		e.srv.Store = real
		if got := e.ok("GET", "repost", nil)["sequence_from"]; got != at {
			t.Errorf("belgi: %v, kutilgan %s", got, at)
		}
		// Teskarisi: öşa lahzaga eng oxirida ötgan hujjat heç kimdan oldin emas.
		if r := e.ok("POST", "repost", map[string]any{"from": "2026-01-01T00:00:00Z"}); r["done"] != true || r["sequence_from"] != nil {
			t.Fatalf("qayta ötkaziş: %v", r)
		}
		if got := e.ok("GET", "repost", nil)["sequence_from"]; got != nil {
			t.Fatalf("qayta ötkazişdan keyin belgi qoldi: %v", got)
		}
		e.doc("Receipt", "1", at, true)
		if got := e.ok("GET", "repost", nil)["sequence_from"]; got != nil {
			t.Errorf("öz navbatida ötgan hujjat belgi qöydi: %v", got)
		}
	})
}

// Bekor qilingan hujjat bilan ham şunday: bir lahzadagi ikki sotuvning birinçisi olib taşlansa, ikkinçisi boşqa partiyadan
// olişi kerak edi. Avval harakat raqami yöqolib, faqat keyingi SANA qaralardi.
func TestSequence_SameMomentUnposted(t *testing.T) {
	const at = "2026-01-10T09:00:00Z"
	onRepostBases(t, func(t *testing.T, e *repostEnv) {
		e.doc("Receipt", "5", "2026-01-05T09:00:00Z", true)
		e.doc("Receipt", "5", "2026-01-06T09:00:00Z", true)
		first, second := e.doc("Sale", "5", at, true), e.doc("Sale", "5", at, true)
		e.ok("POST", "documents/Sale/"+second+"/unpost", nil)
		if got := e.ok("GET", "repost", nil)["sequence_from"]; got != nil {
			t.Fatalf("oxirgi sotuvdan keyin heç kim yöq, belgi: %v", got)
		}
		e.ok("POST", "documents/Sale/"+second+"/post", map[string]any{})
		e.ok("POST", "documents/Sale/"+first+"/unpost", nil)
		if got := e.ok("GET", "repost", nil)["sequence_from"]; got != at {
			t.Errorf("belgi: %v, kutilgan %s", got, at)
		}
	})
}
