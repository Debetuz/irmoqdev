package api

import (
	"context"
	"errors"
	"sync"
)

// Ötkazilgan hujjatni tahrirlaş (doc_repost.go) uç tranzaksiya: bekor qiliş, yoziş, ötkaziş. Orada hujjat bazada "qoralama":
// boşqa odam uni saqlasa, ötkazsa yoki belgilasa, tahrir yöqolardi yoki hujjat ötkazilmay qolardi (0.59). Şuning uçun
// tahrir hujjatni yolg'iz oladi: boşlangan amal tugaşini kutadi, keyingilari errDocBusy bilan rad etiladi, bitta hujjatni
// öqiş esa tugaşini kutadi. Boşqa hujjatlarga taʼsir qilmaydi. Çegara: bitta server jarayoni içida.
//
// Tartib: avval s.gate (qayta ötkazişdan himoya), keyin s.docs. Hujjatni band qilib turib s.gate ni kutgan amal qotib qoladi:
// qayta ötkaziş boşlangan amallarni, ulardan biri esa şu hujjatni kutadi (TestLockOrder_BulkPostExchangeRepost).
var errDocBusy = errors.New("hujjat hozir qayta o'tkazilmoqda - bir ozdan keyin urinib ko'ring")

type docGate struct {
	mu   sync.Mutex
	docs map[string]*docUse
}

type docUse struct {
	users int           // oddiy amallar (saqlaş, ötkaziş, ...)
	free  chan struct{} // nil emas - tahrir ketmoqda; tugaganda yopiladi
	idle  chan struct{} // tahrir users == 0 ni kutmoqda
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
	if u.users == 0 && u.free == nil {
		delete(g.docs, id)
	}
}

// use - hujjat ustida oddiy amal; tahrir ketayotgan bölsa errDocBusy.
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

// edit - hujjatni yolg'iz oladi; boşqa tahrir ketayotgan bölsa errDocBusy.
func (g *docGate) edit(id string) (release func(), err error) {
	g.mu.Lock()
	u := g.get(id)
	if u.free != nil {
		g.mu.Unlock()
		return nil, errDocBusy
	}
	u.free = make(chan struct{})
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
