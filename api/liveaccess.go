package api

import (
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Debetuz/irmoqdev/internal/auth"
)

// Oçiq jonli oqimning huquqi (2026-12-27, Codex topilmasi). Oqim bir marta oçilib soatlab turadi, withAuth esa faqat
// oçilişda tekşiradi: foydalanuvçi öçirilsa, çiqsa, paroli almaşsa yoki roli toraysa ham hodisalar kelaverardi.
//
// Endi har hodisadan oldin (publish), har signalda (livePing) va kiriş maʼlumoti özgargan zahoti (recheckLive) token
// egasining hozirgi huquqi qayta aniqlanadi. Kiriş bekor bölgan yoki huquq özgargan bölsa oqim yopiladi: UI qayta ulanadi,
// röyxatini yangilaydi va yangi huquq bilan davom etadi; kirişi yöq bölsa 401 oladi.

// check - oqimlarni qayta tekşiradi, yaroqsizini yopadi (only nil - hammasini). h.mu uşlangan bölişi kerak.
func (h *liveHub) check(only *liveSub) {
	if h.who == nil || len(h.subs) == 0 {
		return
	}
	who := h.who()
	var gone []*liveSub
	for s := range h.subs {
		if only != nil && s != only {
			continue
		}
		if p, ok := who(s.token); !ok || !sameRights(s.p, p) {
			gone = append(gone, s)
		}
	}
	for _, s := range gone {
		delete(h.subs, s)
		close(s.gone)
		s.conn.stop()
	}
	for _, s := range gone { // tahrir belgisi ham ketadi: qayta ulangan UI formani yangi huquq bilan özi bildiradi
		if !h.connected(s.key) { // şu yorliqning boşqa yaroqli oqimi bölsa forma hali oçiq
			h.dropForm(s.key)
		}
	}
}

func (h *liveHub) recheck(only *liveSub) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.check(only)
}

// recheckLive - kiriş maʼlumoti özgardi (foydalanuvçi, sessiya, token): taʼsir qilgan oqimlar darhol yopiladi.
func (s *Server) recheckLive() { s.live.recheck(nil) }

// liveWho - token egasining hozirgi huquqi; false - kiriş yöq. auth.json öqilmasa ham false: oqim yopiladi, UI qayta ulanadi.
func (s *Server) liveWho() func(token string) (*principal, bool) {
	cfg, err := s.authView.load(s.authFile())
	return func(token string) (*principal, bool) {
		if err != nil {
			return nil, false
		}
		if !cfg.enabled() {
			return nil, true // oçiq rejim
		}
		var name string
		var ses auth.Session
		apiToken := strings.HasPrefix(token, apiTokenPrefix)
		if apiToken {
			u, ok := apiTokenUser(cfg, token)
			if !ok {
				return nil, false
			}
			name = u
		} else {
			var ok bool
			if ses, ok = sessionManager.Peek(token); !ok {
				return nil, false
			}
			name = ses.Username
		}
		u, ok := cfg.Users[name]
		if !ok || u.Disabled || !apiToken && !ses.Holds(u.stamp()) {
			return nil, false
		}
		return s.newPrincipal(name, u), true
	}
}

// sameAccount - ikkalasi bitta hisob. Nom yetarli emas: öçirilgan foydalanuvçi nomi boşqa odamga berilişi mumkin.
func (p *principal) sameAccount(q *principal) bool { return q != nil && p.isAccount(q.Name, q.id) }

// isAccount - saqlangan narsaning egasi (nomi va hisob belgisi) şu foydalanuvçimi. Belgisi yöq eski yozuv belgisi yöq
// eski hisobniki: keyin şu nom bilan yaratilgan hisobda belgi albatta bor.
func (p *principal) isAccount(name, id string) bool { return p != nil && p.Name == name && p.id == id }

// sameRights - bitta hisobning ikki paytdagi huquqi bir xil: rollari, ularning sxemadagi taʼrifi va atributlari.
func sameRights(a, b *principal) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.sameAccount(b) && a.Admin == b.Admin && slices.Equal(a.Roles, b.Roles) && maps.Equal(a.Attrs, b.Attrs) &&
		reflect.DeepEqual(a.defs, b.defs)
}

// authSaves - saveAuthConfig necha marta yozgani: bir lahzada ikki marta yozilsa fayl vaqti bir xil qolişi mumkin.
var authSaves atomic.Uint64

// authView - auth.json ning xotiradagi nusxasi: huquq har hodisada tekşiriladi, faylni har safar öqiş ortiqça. Fayl
// taşqaridan özgarsa vaqti va hajmidan bilinadi.
type authView struct {
	mu    sync.Mutex
	valid bool
	saves uint64
	mod   time.Time
	size  int64
	cfg   *AuthConfig
}

func (v *authView) load(path string) (*AuthConfig, error) {
	if path == "" {
		return nil, nil
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	saves := authSaves.Load()
	st, err := os.Stat(path)
	if os.IsNotExist(err) {
		v.valid = false
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if v.valid && v.saves == saves && v.mod.Equal(st.ModTime()) && v.size == st.Size() {
		return v.cfg, nil
	}
	v.valid = false
	cfg, err := loadAuthConfig(path)
	if err != nil {
		return nil, err
	}
	v.valid, v.saves, v.mod, v.size, v.cfg = true, saves, st.ModTime(), st.Size(), cfg
	return cfg, nil
}
