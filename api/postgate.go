package api

import (
	"context"
	"sync"
)

// Qayta ötkaziş va boşqa ötkazişlar bir vaqtda işlamaydi (0.59). Qayta ötkaziş avval hujjatlarni bekor qiladi, keyin sana
// tartibida ötkazadi; orada qoldiqlar töliq emas va navbatdagi hujjat "ötkazilmagan" bölib turadi. Şu payt boşqa hujjat
// ötkazilsa u notögri qoldiqni köradi, navbatdagisi tahrirlansa yoki belgilansa jimgina özgarib qoladi.
//
// Oddiy amallar (ötkaziş, bekor qiliş, ötkazilganni tahrirlaş, belgilaş, almaşuv) birga kiradi, qayta ötkaziş yolg'iz:
// boşlangan amallar tugaşini kutadi, yangilari esa foydalanuvçiga darhol rad etiladi (errRepostRunning), fon işlarida
// (reglament, bot, fon işlovi) tugaşini kutadi - u yerda xabarni öqiydigan odam yöq.
//
// Çegara: himoya bitta server jarayoni içida. Bitta PostgreSQL bazaga ulangan boşqa server bu holatni körmaydi.
type postGate struct {
	mu      sync.Mutex
	active  int             // hozir bajarilayotgan oddiy amallar
	running bool            // qayta ötkaziş boşlangan (yoki boşlanişni kutmoqda)
	closed  bool            // dastur yangilanmoqda: qayta ötkaziş boşlanmaydi (Server.ReserveRestart)
	free    chan struct{}   // qayta ötkaziş tugaganda yopiladi
	idle    chan struct{}   // qayta ötkaziş active == 0 ni kutmoqda
	queued  map[string]bool // navbatdagi hujjatlar id'lari
}

type (
	gateHeldKey   struct{}
	gateNoWaitKey struct{}
)

// noGateWait - foydalanuvçi javob kutayotgan sörov: qayta ötkaziş paytida kutilmaydi, errRepostRunning qaytadi.
func noGateWait(ctx context.Context) context.Context {
	return context.WithValue(ctx, gateNoWaitKey{}, true)
}

// outsideGate - çaqiruvçidan uzoqroq yaşaydigan fon işi: undan meros qolgan ruxsat ham, noGateWait ham hisoblanmaydi -
// enter ga özi kiradi va kutadi.
func outsideGate(ctx context.Context) context.Context {
	return context.WithValue(context.WithValue(ctx, gateHeldKey{}, nil), gateNoWaitKey{}, nil)
}

// enter - oddiy amal boşlanişi. Qaytgan ctx amalning içki qadamlariga beriladi (ular qayta kirmaydi), release bir marta
// çaqiriladi. Tranzaksiya oçişdan OLDIN çaqirilsin: kutayotgan amal bazani band qilib turmasin.
func (g *postGate) enter(ctx context.Context) (context.Context, func(), error) {
	if ctx.Value(gateHeldKey{}) != nil {
		return ctx, func() {}, nil
	}
	for {
		g.mu.Lock()
		if !g.running {
			g.active++
			g.mu.Unlock()
			return context.WithValue(ctx, gateHeldKey{}, true), sync.OnceFunc(g.leave), nil
		}
		free := g.free
		g.mu.Unlock()
		if ctx.Value(gateNoWaitKey{}) != nil {
			return ctx, nil, errRepostRunning
		}
		select {
		case <-free:
		case <-ctx.Done():
			return ctx, nil, ctx.Err()
		}
	}
}

func (g *postGate) leave() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.active--
	if g.active == 0 && g.idle != nil {
		close(g.idle)
		g.idle = nil
	}
}

// reserve - qayta ötkazişni taqiqlaydi (on) yoki yana ruxsat beradi; u ketayotgan bölsa taqiqlamaydi, false.
func (g *postGate) reserve(on bool) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if on && g.running {
		return false
	}
	g.closed = on
	return true
}

// begin - qayta ötkaziş boşlanişi: boşlangan amallar tugaşini kutadi. Xato - boşqasi bajarilmoqda yoki dastur yangilanmoqda.
func (g *postGate) begin() error {
	g.mu.Lock()
	if g.running || g.closed {
		defer g.mu.Unlock()
		if g.closed {
			return errJobsStopping
		}
		return errRepostRunning
	}
	g.running, g.free = true, make(chan struct{})
	var idle chan struct{}
	if g.active > 0 {
		idle = make(chan struct{})
		g.idle = idle
	}
	g.mu.Unlock()
	if idle != nil {
		<-idle
	}
	return nil
}

// hold - navbatdagi hujjatlar: qayta ötkaziş tugaguniça ularni oddiy saqlaş ham rad etiladi (blocked).
func (g *postGate) hold(items []repostItem) {
	ids := make(map[string]bool, len(items))
	for _, it := range items {
		ids[it.ID] = true
	}
	g.mu.Lock()
	g.queued = ids
	g.mu.Unlock()
}

func (g *postGate) end() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.running, g.queued = false, nil
	close(g.free)
}

func (g *postGate) busy() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.running
}

// blocked - hujjat hozir navbatda (vaqtinça bekor qilingan): mazmunini özgartirib bölmaydi.
func (g *postGate) blocked(id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.queued[id] {
		return errRepostRunning
	}
	return nil
}
