package api

import (
	"context"
	"errors"
	"sync"
)

// Bazalar almaşuvi (exchange.go) va vaqtinça bekor qilingan hujjatni tiklaş (unposted.go) uç tranzaksiya: bekor qiliş, yoziş,
// ötkaziş. Orada hujjat bazada "qoralama": boşqa odam uni saqlasa, ötkazsa yoki belgilasa, u ötkazilmay qolardi (0.59). Şuning
// uçun ular hujjatni yolg'iz oladi (edit): boşlangan amal tugaşini kutadi, keyingilari errDocBusy bilan rad etiladi, bitta
// hujjatni öqiş esa tugaşini kutadi. Boşqa hujjatlarga taʼsir qilmaydi. Çegara: bitta server jarayoni içida. Foydalanuvçi
// tahriri bitta tranzaksiyada (doc_edit.go): unga oddiy amal (use) yetadi, oraliq holat yöq.
//
// Tartib: avval s.gate (qayta ötkazişdan himoya), keyin s.docs. Hujjatni band qilib turib s.gate ni kutgan amal qotib qoladi:
// qayta ötkaziş boşlangan amallarni, ulardan biri esa şu hujjatni kutadi (TestLockOrder_BulkPostExchangeRepost).
var errDocBusy = errors.New("hujjat hozir qayta o'tkazilmoqda - bir ozdan keyin urinib ko'ring")

type docGate struct {
	mu   sync.Mutex
	docs map[string]*docUse
}

type docUse struct {
	users   int           // oddiy amallar (saqlaş, ötkaziş, ...)
	free    chan struct{} // nil emas - edit ketmoqda; tugaganda yopiladi
	idle    chan struct{} // edit users == 0 ni kutmoqda
	readers int           // read içidagi öqişlar: ular bor ekan yozuv, demak edits ham öçmaydi
	edits   int           // boşlangan edit'lar soni
}

func (g *docGate) get(id string) *docUse {
	if g.docs == nil {
		g.docs = map[string]*docUse{}
	}
	u := g.docs[id]
	if u == nil {
		u = &docUse{}
		g.docs[id] = u
	}
	return u
}

func (g *docGate) drop(id string, u *docUse) {
	if u.users == 0 && u.free == nil && u.readers == 0 {
		delete(g.docs, id)
	}
}

// use - hujjat ustida oddiy amal; kimdir uni yolg'iz olgan bölsa errDocBusy.
func (g *docGate) use(id string) (release func(), err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	u := g.get(id)
	if u.free != nil {
		return nil, errDocBusy
	}
	u.users++
	return sync.OnceFunc(func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if u.users--; u.users == 0 && u.idle != nil {
			close(u.idle)
			u.idle = nil
		}
		g.drop(id, u)
	}), nil
}

// edit - hujjatni yolg'iz oladi; boşqasi olgan bölsa errDocBusy.
func (g *docGate) edit(id string) (release func(), err error) {
	g.mu.Lock()
	u := g.get(id)
	if u.free != nil {
		g.mu.Unlock()
		return nil, errDocBusy
	}
	u.free = make(chan struct{})
	u.edits++
	var idle chan struct{}
	if u.users > 0 {
		idle = make(chan struct{})
		u.idle = idle
	}
	g.mu.Unlock()
	if idle != nil {
		<-idle
	}
	return sync.OnceFunc(func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		close(u.free)
		u.free = nil
		g.drop(id, u)
	}), nil
}

// read - fn hujjatni öqiydi, almaşuvning oraliq holatisiz: uning tugaşi kutiladi, öqiş davomida yangisi boşlangan
// bölsa (tugab ulgurgan bölsa ham) fn qayta çaqiriladi. Sanoq şu hujjatniki: boşqa hujjatlar buni qayta öqitmaydi.
func (g *docGate) read(ctx context.Context, id string, fn func() error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	u := g.get(id)
	u.readers++
	defer func() {
		u.readers--
		g.drop(id, u)
	}()
	unlocked := func(fn func() error) error {
		g.mu.Unlock()
		defer g.mu.Lock()
		return fn()
	}
	for {
		if free := u.free; free != nil {
			if err := unlocked(func() error {
				select {
				case <-free:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}); err != nil {
				return err
			}
			continue
		}
		edits := u.edits
		if err := unlocked(fn); err != nil || u.edits == edits {
			return err
		}
	}
}

// wait - öqişdan oldin: tahrir ketayotgan bölsa tugaşini kutadi (ctx bekor bölsa kutmaydi). Natija: kutildimi.
func (g *docGate) wait(ctx context.Context, id string) bool {
	g.mu.Lock()
	var free chan struct{}
	if u := g.docs[id]; u != nil {
		free = u.free
	}
	g.mu.Unlock()
	if free == nil {
		return false
	}
	select {
	case <-free:
	case <-ctx.Done():
	}
	return true
}
