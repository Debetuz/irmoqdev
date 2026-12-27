package api

import (
	"context"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Xabar kimga (2026-12-27): skriptda login matni yoziladi, xabar esa bitta hisobga boradi. Ilgari login katta-kiçik harfni
// farqlamay soliştirilardi: `ali` ga yozilgan xabarni `Ali` ham olardi. Endi login kirişdagi kabi aynan mos kelişi kerak -
// jonli oqimda (live.go) ham, Telegram'da ham.

// notifyRole - "role:Nom" xabari shu foydalanuvçigami (administrator boşqa rol xabarini olmaydi).
func notifyRole(p *principal, role string) bool {
	if strings.EqualFold(role, metadata.AdminRole) && p.Admin {
		return true
	}
	for _, r := range p.Roles {
		if strings.EqualFold(r, role) {
			return true
		}
	}
	return false
}

// notifyFilter - notify(to, ...) qaysi oçiq oqimlarga boradi.
func notifyFilter(cfg *AuthConfig, to string) func(p *principal) bool {
	if role, ok := strings.CutPrefix(to, "role:"); ok {
		return func(p *principal) bool { return p == nil || notifyRole(p, role) }
	}
	id := ""
	if cfg != nil {
		id = cfg.Users[to].ID
	}
	return func(p *principal) bool { // p nil - oçiq rejim (autentifikatsiyasiz): hammaga
		return p == nil || to == "*" || p.isAccount(to, id)
	}
}

// tgReceiver - xabar yuborsa böladigan bog'langan çat.
type tgReceiver struct {
	tgLink
	who *principal // `link: users` boti: çat egasi; nil - oçiq rejim yoki mijoz boti
}

// tgAudience - botning hozir xabar olişi mumkin bölgan çatlari. Xodimlar botida çat hisobga bog'langan: hisobi öçirilgan,
// töxtatilgan yoki şu nom bilan qayta yaratilgan çat bu yerda yöq.
type tgAudience struct {
	list  []tgReceiver
	users bool // manzil - login; aks holda element id'si (harf farqisiz)
}

// key - manzilni bog'laniş (tgLink.Target) bilan soliştiriş uçun.
func (a *tgAudience) key(to string) string {
	if a.users {
		return to
	}
	return strings.ToLower(to)
}

// notifyFilter - notify(to, ...) qaysi çatlarga boradi.
func (a *tgAudience) notifyFilter(to string) func(r tgReceiver) bool {
	if role, ok := strings.CutPrefix(to, "role:"); ok {
		return func(r tgReceiver) bool { return r.who == nil || notifyRole(r.who, role) }
	}
	key := a.key(to)
	return func(r tgReceiver) bool { return to == "*" || a.key(r.Target) == key }
}

func (s *Server) tgAudience(ctx context.Context, def *metadata.TelegramBotDef) (*tgAudience, error) {
	links, err := s.tgLinks(ctx, def.Name)
	if err != nil {
		return nil, err
	}
	a := &tgAudience{users: def.LinkCatalog == ""}
	var cfg *AuthConfig
	if a.users {
		if cfg, err = loadAuthConfig(s.authFile()); err != nil {
			return nil, err
		}
	}
	for _, l := range links {
		r := tgReceiver{tgLink: l}
		if cfg.enabled() {
			var ok bool
			if r.who, ok = s.tgAccount(cfg, &l); !ok {
				continue
			}
		}
		a.list = append(a.list, r)
	}
	return a, nil
}

// tgAccount - xodimlar botidagi çatning egasi. Bog'laniş nom va hisob belgisi bilan: nom keyin boşqa odamga berilsa,
// eski çat uning huquqini ham, xabarini ham olmaydi.
func (s *Server) tgAccount(cfg *AuthConfig, l *tgLink) (*principal, bool) {
	u, ok := cfg.Users[l.Target]
	if !ok || u.Disabled || u.ID != l.Account {
		return nil, false
	}
	return s.newPrincipal(l.Target, u), true
}
