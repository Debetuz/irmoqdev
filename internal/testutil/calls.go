package testutil

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// RunCallStoreContract - telefon roboti jurnali va ijarasi (O148): ikkala backend bir xil işlaydi.
func RunCallStoreContract(t *testing.T, s storage.CallStore) {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// Jadval hali oçilmagan: oqiş xato emas, böş.
	if l, err := s.ListCalls(ctx, storage.PhoneCallFilter{}); err != nil || len(l) != 0 {
		t.Fatalf("jadvalsiz röyxat: %v %v", l, err)
	}
	if u, err := s.CallUsage(ctx, "sales", nil, time.Time{}); err != nil || u.Calls != 0 || u.Cost != "0" {
		t.Fatalf("jadvalsiz sarf: %+v %v", u, err)
	}
	if _, err := s.GetCall(ctx, "yöq"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("jadvalsiz yozuv: %v", err)
	}
	if n, err := s.PurgeCalls(ctx, "sales", time.Now()); err != nil || n != 0 {
		t.Fatalf("jadvalsiz tozalaş: %d %v", n, err)
	}
	must(s.EnsureCalls(ctx))
	must(s.EnsureCalls(ctx))

	t0 := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	save := func(id, line, phone string, at time.Duration, sec int64, cost string, test bool) {
		t.Helper()
		must(s.SaveCall(ctx, storage.PhoneCallRecord{ID: id, Line: line, Phone: phone, StartedAt: t0.Add(at), Seconds: sec, EndReason: "caller", Cost: cost, Test: test, Detail: `{"a":1}`}))
	}
	save("a", "Sales", "998901234567", 0, 60, "0.1", false)
	save("b", "sales", "998901234567", time.Hour, 0, "", false) // göşak kötarilmagan
	save("c", "sales", "", 2*time.Hour, 30, "0.2", false)
	save("d", "sales", "", 3*time.Hour, 10, "0.000001", true)
	save("e", "other", "998901234567", 4*time.Hour, 500, "9", false)

	rec := storage.PhoneCallRecord{ID: "a", Line: "sales", Phone: "998901234567", StartedAt: t0, Seconds: 65, EndReason: "robot", Orders: 2, AudioIn: 1 << 40, TextIn: 2, AudioOut: 3, TextOut: 4, Cost: "0.3", Detail: "ʼş"}
	must(s.SaveCall(ctx, rec))
	got, err := s.GetCall(ctx, "a")
	if must(err); *got != rec {
		t.Fatalf("yangilaş:\n%+v\n%+v", *got, rec)
	}
	if _, err := s.GetCall(ctx, "yöq"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("yöq yozuv: %v", err)
	}

	list := func(want string, f storage.PhoneCallFilter) {
		t.Helper()
		l, err := s.ListCalls(ctx, f)
		must(err)
		ids := ""
		for _, c := range l {
			ids += c.ID
			if c.Detail != "" {
				t.Fatal("röyxatda suhbat matni bor")
			}
		}
		if ids != want {
			t.Fatalf("%+v: %q, kutilgan %q", f, ids, want)
		}
	}
	list("edcba", storage.PhoneCallFilter{})
	list("dcba", storage.PhoneCallFilter{Line: "SALES"})
	list("ba", storage.PhoneCallFilter{Line: "sales", Phone: "+998 90-123"})
	list("cb", storage.PhoneCallFilter{Line: "sales", From: t0.Add(time.Hour), To: t0.Add(3 * time.Hour)})
	list("dc", storage.PhoneCallFilter{Limit: 2, Offset: 1})
	list("edcba", storage.PhoneCallFilter{Phone: "%_'"}) // raqamsiz filtr - filtr emas

	phone, hidden := "998901234567", ""
	usage := func(p *string, since time.Duration, want string) {
		t.Helper()
		u, err := s.CallUsage(ctx, "Sales", p, t0.Add(since))
		must(err)
		if g := fmt.Sprintf("%d %d %s", u.Calls, u.Seconds, u.Cost); g != want {
			t.Fatalf("sarf: %s, kutilgan %s", g, want)
		}
	}
	usage(nil, 0, "3 105 0.500001")
	usage(&phone, 0, "1 65 0.3")
	usage(&phone, time.Minute, "0 0 0")
	usage(&hidden, 0, "1 30 0.2") // sinov qönğirogi yaşirin raqam hisobiga kirmaydi

	if n, err := s.PurgeCalls(ctx, "sales", t0.Add(90*time.Minute)); err != nil || n != 2 {
		t.Fatalf("tozalaş: %d %v", n, err)
	}
	for id, want := range map[string]string{"a": "", "c": `{"a":1}`, "e": `{"a":1}`} {
		if c, err := s.GetCall(ctx, id); err != nil || c.Detail != want || c.Seconds == 0 {
			t.Fatalf("tozalaşdan keyin %s: %+v %v", id, c, err)
		}
	}

	lease := func(holder string, now, until time.Duration, want bool) {
		t.Helper()
		if ok, err := s.LeaseLine(ctx, "Sales", holder, t0.Add(now), t0.Add(until)); err != nil || ok != want {
			t.Fatalf("ijara %s: %v %v", holder, ok, err)
		}
	}
	lease("A", 0, time.Minute, true)
	lease("B", 30*time.Second, 90*time.Second, false)
	lease("A", 30*time.Second, 90*time.Second, true)
	lease("B", 80*time.Second, 3*time.Minute, false)
	lease("B", 91*time.Second, 3*time.Minute, true)
	lease("A", 92*time.Second, 3*time.Minute, false)
	must(s.ReleaseLine(ctx, "sales", "A")) // begona ijara boşamaydi
	lease("A", 92*time.Second, 3*time.Minute, false)
	must(s.ReleaseLine(ctx, "SALES", "B"))
	lease("A", 92*time.Second, 3*time.Minute, true)
	must(s.ReleaseLine(ctx, "sales", "A"))

	// Böş liniyaga birdan köp talabgor: faqat bittasi oladi.
	var wg sync.WaitGroup
	won := make(chan int, 8)
	for i := range 8 {
		wg.Go(func() {
			if ok, err := s.LeaseLine(ctx, "sales", fmt.Sprint("h", i), t0, t0.Add(time.Minute)); err != nil {
				t.Error(err)
			} else if ok {
				won <- i
			}
		})
	}
	if wg.Wait(); len(won) != 1 {
		t.Fatalf("%d ta ega", len(won))
	}

	place, err := s.BasePlace(ctx)
	if must(err); place == "" {
		t.Fatal("baza joyi böş")
	}
}
