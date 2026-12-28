package api

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// listedStore - flakyStore, sozlamalar röyxati bilan (davriy tiklaş yozuvlarni şundan topadi).
type listedStore struct {
	flakyStore
	storage.SettingsLister
}

// Baza javob bermay qoldi, fonda tiklaşni boşlaş paytida esa qulf band: tiklaş unutilmaydi, qulf boşaguniça kutiladi
// (tekşiruv, 12-topilma).
func TestRestoreInBackground_Busy(t *testing.T) {
	const jan2, jan5 = "2026-01-02T09:00:00Z", "2026-01-05T09:00:00Z"
	// flaky - baza 300 ms javob bermaydi (boşlanişi - qaytgan funksiya).
	flaky := func(e *repostEnv) (start func()) {
		var until time.Time
		real := e.srv.Store
		e.srv.Store = &listedStore{flakyStore{Engine: real, SettingsStore: real.(storage.SettingsStore), down: func() bool { return time.Now().Before(until) }},
			real.(storage.SettingsLister)}
		return func() { until = time.Now().Add(300 * time.Millisecond) }
	}
	// restored - hujjat 5 soniya içida ötkaziladi va yozuvi yöqoladi.
	restored := func(e *repostEnv, id string) {
		e.t.Helper()
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if e.get("CashOut", id)["posted"] == true {
				break
			}
		}
		e.want("CashOut", id, "posted=true amount=4.00")
		e.clean("baza qaytgaç")
		if n, failed := e.status(); n != 0 || len(failed) != 0 {
			e.t.Errorf("navbat: %d %v", n, failed)
		}
	}

	t.Run("almaşuv tugaşini qayta ötkaziş kutib turibdi", func(t *testing.T) {
		onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
			hq.doc("CashIn", "10", jan2, true)
			out := hq.doc("CashOut", "4", jan5, true)
			send(hq, br)
			hq.ok("POST", "documents/CashOut/"+out+"/repost", map[string]any{"header": map[string]any{"amount": "6"}})
			m := hq.ok("GET", "exchange/Branches/nodes/B1/export", nil)
			down, began := flaky(br), make(chan bool, 1)
			br.srv.editPause = func() {
				go func() { began <- br.srv.gate.begin() }()
				for !br.srv.gate.busy() {
					time.Sleep(time.Millisecond)
				}
				down()
			}
			br.call("POST", exImport, m)
			br.srv.editPause = nil
			if !<-began {
				t.Fatal("qayta ötkaziş boşlanmadi")
			}
			br.want("CashOut", out, "posted=false amount=4.00")
			br.srv.gate.end()
			restored(br, out)
		})
	})

	t.Run("davriy tiklaş", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			e.doc("CashIn", "10", jan2, true)
			out := e.doc("CashOut", "4", jan5, true)
			e.srv.editPause = runtime.Goexit
			e.direct(context.Background(), "POST", "documents/CashOut/"+out+"/repost", map[string]any{"header": map[string]any{"amount": "1"}})
			peer := e.peer()
			flaky(peer)()
			peer.srv.sweepUnposted(context.Background(), 0, t.Logf)
			restored(peer, out)
			if !peer.srv.gate.begin() { // fondagi iş qulfni özi olgan va boşatgan
				t.Fatal("qulf band qoldi")
			}
			peer.srv.gate.end()
		})
	})
}

// Fondagi iş çaqiruvçidan na ruxsatni, na "kutmasdan rad et" belgisini meros oladi: qayta ötkaziş ketayotganda kutadi.
func TestPostGate_Outside(t *testing.T) {
	var g postGate
	held, release, err := g.enter(noGateWait(t.Context()))
	if err != nil {
		t.Fatal(err)
	}
	release()
	if !g.begin() {
		t.Fatal("begin")
	}
	ctx, cancel := context.WithTimeout(outsideGate(held), 50*time.Millisecond)
	defer cancel()
	if _, _, err := g.enter(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("kutmadi: %v", err)
	}
	g.end()
	if _, release, err := g.enter(outsideGate(held)); err != nil {
		t.Error(err)
	} else {
		release()
	}
}
