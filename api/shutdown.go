package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"runtime/debug"
	"sort"
	"strings"
	"time"
)

// Dasturni yopiş (O80, 2026-12-31): baza yopilişidan OLDIN boşlangan yozuvlar tugaydi. standalone.Run va server buyrug'i
// (internal/apicmd) uçun bitta yöl.

// JobShutdownGrace - ketayotgan reglament va fon işiga tugaş uçun beriladigan muddat.
const JobShutdownGrace = 10 * time.Second

// answerGrace - iş tugagaç uning sörovi javobini yozib böliş uçun eng kam muddat.
const answerGrace = 2 * time.Second

var (
	errJobsStopping = errors.New("dastur yopilmoqda, yangi iş boşlanmaydi")
	errJobShutdown  = errors.New("dastur yopilgani uçun iş tugamay töxtatildi")
	errWorkRunning  = errors.New("reglament yoki fon işi bajarilmoqda, tugaşini kuting")
)

// Shutdown - yangi sörov va işlarni töxtatadi, boşlanganini kutadi: oçiq sörovlarni grace, reglament va fon işlarini jobGrace
// (ikkalasi yopiliş boşlangan paytdan). Undan keyin iş bekor qilinadi: hisoblayotgan skript heç narsa yozmaydi, reglament
// tarixida sababi qoladi. Eksport darhol bekor böladi: fayli xotirada, dastur bilan birga baribir yöqoladi. Yozayotgani va
// qayta ötkaziş RepostShutdownWait gaça kutiladi: yarmida uzilsa hujjatlar ötkazilmagan holda qoladi. Şundan keyin ham
// tugamagan iş bölsa - xato. Bazani çaqiruvçi yopadi.
func (s *Server) Shutdown(hs *http.Server, grace, jobGrace time.Duration, logf func(string, ...any)) error {
	return s.shutdown(hs, grace, jobGrace, RepostShutdownWait, logf)
}

func (s *Server) shutdown(hs *http.Server, grace, jobGrace, limit time.Duration, logf func(string, ...any)) error {
	end := time.Now().Add(limit)
	s.jobs().refuse()
	s.jobs().cancelKind(bgKindExport, errJobShutdown)
	s.jobs().cancelKind("phone", errJobShutdown) // mijoz kutib qolmasin: göşak darhol qöyiladi
	phones := s.stopPhone()
	defer func() { // liniya ijarasi bazaga qaytariladi, operator röyxatidan öçiladi
		select {
		case <-phones:
		case <-time.After(6 * time.Second):
		}
	}()
	stopJobs := time.AfterFunc(jobGrace, func() { s.jobs().cancelAll(errJobShutdown) })
	defer stopJobs.Stop()
	wait := func(grace time.Duration) error {
		ctx, cancel := context.WithTimeout(context.Background(), min(grace, time.Until(end))) // umumiy muddatdan oşmaydi
		defer cancel()
		return hs.Shutdown(ctx)
	}
	shut := func(grace time.Duration) error {
		err := wait(grace)
		if errors.Is(err, context.DeadlineExceeded) && s.closeUnused() > 0 {
			err = wait(answerGrace)
		}
		return err
	}
	had := len(s.unfinished()) > 0 // iş grace tugagan paytda tugasa ham uning sörovi qayta tekşirilsin
	err := shut(grace)
	left := s.unfinished()
	if len(left) == 0 && !had {
		return err
	}
	if len(left) > 0 {
		logf("boşlangan iş tugaşi kutilmoqda: %s", strings.Join(left, ", "))
	}
	for len(left) > 0 && time.Now().Before(end) {
		time.Sleep(20 * time.Millisecond)
		left = s.unfinished()
	}
	if len(left) > 0 {
		return errors.Join(fmt.Errorf("%v ötdi, tugamagan iş qoldi: %s", limit, strings.Join(left, ", ")), err)
	}
	if err != nil { // sörovni şu iş uşlab turgan bölişi mumkin: endi javobi yoziladi. Boşqa sörov qolsa - xato qaytadi
		err = shut(max(grace, answerGrace))
	}
	return err
}

// TrackConns - sörov yuborilmagan ulanişlar hisobi (brauzer ularni ehtiyot uçun oçadi): http.Server ularni yopilişda 5
// soniyagaça band hisoblaydi, biz esa ajratib yopamiz (closeUnused). Hamma ulanişni birdan yopiş mumkin emas: javobi hali
// yozilayotgani ham uzilardi. hs.Serve dan OLDIN çaqiriladi.
func (s *Server) TrackConns(hs *http.Server) {
	next := hs.ConnState
	hs.ConnState = func(c net.Conn, st http.ConnState) {
		if st == http.StateNew {
			s.unused.Store(c, true)
		} else {
			s.unused.Delete(c)
		}
		if next != nil {
			next(c, st)
		}
	}
}

// closeUnused - sörov yuborilmagan ulanişlarni yopadi, neçtaligini qaytaradi.
func (s *Server) closeUnused() (n int) {
	s.unused.Range(func(c, _ any) bool {
		_ = c.(net.Conn).Close()
		n++
		return true
	})
	return n
}

// unfinished - yopilişda kutiladigan işlar: reglament va fon işlari, dataset yangilaş, hujjatlarni qayta ötkaziş.
func (s *Server) unfinished() []string {
	out := s.jobs().names()
	if s.RepostRunning() {
		out = append(out, "hujjatlarni qayta ötkaziş")
	}
	return out
}

// WorkRunning - reglament, dataset, qayta ötkaziş yoki fon işi ketmoqda: dasturni yangilaş (qayta işga tuşiriş) mumkin emas.
func (s *Server) WorkRunning() bool { return len(s.unfinished()) > 0 }

// ReserveRestart - dasturni yangilaş (qayta işga tuşiriş) oldidan: iş ketmayotgan bölsa yangisi ham boşlanmaydi, bitta qulf
// ostida. Alohida tekşirilsa, tekşiruv bilan fayl almaşişi orasida iş boşlanib, yarmida uzilardi. Yangilaş yiqilsa release.
func (s *Server) ReserveRestart() (release func(), err error) {
	st := s.jobs()
	if err := st.reserve(); err != nil {
		return nil, err
	}
	if !s.gate.reserve(true) {
		st.unreserve()
		return nil, errRepostRunning
	}
	return func() { s.gate.reserve(false); st.unreserve() }, nil
}

func (st *jobState) reserve() error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.stopping || st.reserved {
		return errJobsStopping
	}
	if len(st.running) > 0 {
		return errWorkRunning
	}
	st.reserved = true
	return nil
}

func (st *jobState) unreserve() {
	st.mu.Lock()
	st.reserved = false
	st.mu.Unlock()
}

type jobCtxKey struct{}

// recoverJob - işdagi panic (skriptdan taşqarida) xatoga aylanadi: aks holda jadval goroutine'i butun dasturni yiqitardi.
func recoverJob(name string, err *error) {
	if p := recover(); p != nil {
		log.Printf("%s: panic: %v\n%s", name, p, debug.Stack())
		*err = fmt.Errorf("%w: %v", errInternal, p)
	}
}

// begin - iş (yoki dataset yangilaş) boşlandi: end çaqirilgunça u ketayotgan hisoblanadi. Qaytgan ctx yopilişda bekor bölişi
// mumkin (sababi errJobShutdown).
func (st *jobState) begin(ctx context.Context, name string) (_ context.Context, end func(), err error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.stopping || st.reserved {
		return nil, nil, errJobsStopping
	}
	if st.running[name] != nil {
		return nil, nil, errJobRunning
	}
	ctx, cancel := context.WithCancelCause(context.WithValue(ctx, jobCtxKey{}, true))
	st.running[name] = cancel
	return ctx, func() {
		cancel(nil)
		st.mu.Lock()
		delete(st.running, name)
		st.mu.Unlock()
	}, nil
}

// beginBackground - foydalanuvçi sörovi bilan fonda boşlangan iş (begin): sörov tugasa ham davom etadi, foydalanuvçi va
// ruxsatlar ctx da qoladi. Bir xil iş bir neçta bölişi mumkin, şuning uçun nomida id ham bor.
func (s *Server) beginBackground(r *http.Request, kind, object, id string) (context.Context, func(), error) {
	return s.jobs().begin(context.WithoutCancel(r.Context()), kind+":"+object+"#"+id)
}

// cancelKind - şu turdagi fon işlari bekor qilinadi (beginBackground). refuse dan keyin çaqirilsa birortasi qolmaydi.
func (st *jobState) cancelKind(kind string, cause error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for name, cancel := range st.running {
		if strings.HasPrefix(name, kind+":") {
			cancel(cause)
		}
	}
}

func (st *jobState) refuse() {
	st.mu.Lock()
	st.stopping = true
	st.mu.Unlock()
}

func (st *jobState) isRunning(name string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.running[name] != nil
}

func (st *jobState) names() []string {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make([]string, 0, len(st.running))
	for n := range st.running {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func (st *jobState) cancelAll(cause error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, cancel := range st.running {
		cancel(cause)
	}
}
