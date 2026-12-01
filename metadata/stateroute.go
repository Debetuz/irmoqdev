package metadata

import (
	"fmt"
	"slices"
	"strings"
)

// Hujjat bosqichlari marshruti (B71, 2026-12-02; OneBase "Этапы объекта: маршрут, гарантия переходов").
//
//	states: [draft, review, approved, rejected]
//	state_route:
//	  transitions:                         # ro'yxatda yo'q o'tish - marshrutdan tashqari
//	    - {from: draft,  to: [review]}
//	    - {from: review, to: [approved, rejected], roles: [Manager]}   # faqat shu rollar (admin - har doim)
//	    - {from: rejected, to: [draft]}
//	  deadline_days: {review: 2}           # bosqichda shuncha kundan ortiq turgan hujjat - muddati o'tgan
//	  enforce: strict                      # warn (standart) | strict
//
// `warn` - marshrutdan tashqari o'tish yoziladi, lekin javobda ogohlantirish va tarixda belgi bo'ladi (ishlab turgan
// bazada marshrutni yoqish hech narsani buzmasin). `strict` - rad etiladi (409 state_transition). Rol cheklovi ikkala
// rejimda ham qat'iy. Bazaga yangi jadval yoki ustun qo'shilmaydi (o'tishlar tarixi - irmoq_events).

const (
	StateEnforceWarn   = "warn"
	StateEnforceStrict = "strict"
)

// StateTransition — bitta bosqichdan ruxsat etilgan o'tishlar.
type StateTransition struct {
	From  string
	To    []string
	Roles []string // bo'sh - hujjatni yozish huquqi bor har kim
}

// StateRoute — hujjat bosqichlari marshruti (`state_route:`).
type StateRoute struct {
	Transitions  []StateTransition
	DeadlineDays map[string]int
	Enforce      string
}

// Strict — marshrutdan tashqari o'tish rad etiladimi.
func (r *StateRoute) Strict() bool { return r != nil && r.Enforce == StateEnforceStrict }

// Allowed — from -> to o'tishi marshrutda bormi. Marshrut e'lon qilinmagan bo'lsa - har doim ha. Bir xil bosqich
// (o'zgarishsiz) - ha.
func (r *StateRoute) Allowed(from, to string) bool {
	if r == nil || from == to {
		return true
	}
	return r.find(from, to) != nil
}

// RolesFor — from -> to o'tishi uchun talab qilinadigan rollar (bo'sh - cheklov yo'q). Marshrutda yo'q o'tish uchun
// nil.
func (r *StateRoute) RolesFor(from, to string) []string {
	if t := r.find(from, to); t != nil {
		return t.Roles
	}
	return nil
}

func (r *StateRoute) find(from, to string) *StateTransition {
	if r == nil {
		return nil
	}
	for i := range r.Transitions {
		t := &r.Transitions[i]
		if t.From == from && slices.Contains(t.To, to) {
			return t
		}
	}
	return nil
}

// Next — from bosqichidan marshrut bo'yicha mumkin bo'lgan bosqichlar (e'lon tartibida).
func (r *StateRoute) Next(from string) []string {
	var out []string
	if r == nil {
		return out
	}
	for _, t := range r.Transitions {
		if t.From == from {
			for _, to := range t.To {
				if !slices.Contains(out, to) {
					out = append(out, to)
				}
			}
		}
	}
	return out
}

type rawStateTransition struct {
	From  string     `yaml:"from"`
	To    stringList `yaml:"to"`
	Roles stringList `yaml:"roles"`
}

type rawStateRoute struct {
	Transitions  []rawStateTransition `yaml:"transitions"`
	DeadlineDays map[string]int       `yaml:"deadline_days"`
	Enforce      string               `yaml:"enforce"`
}

// parseStateRoute — `state_route:` bo'limi (Parse bosqichi). Rol nomlari linkStateRoutes'da tekshiriladi.
func parseStateRoute(el errorList, doc string, raw *rawStateRoute, states []string) *StateRoute {
	if raw == nil {
		return nil
	}
	if len(states) == 0 {
		el.addf("state_route", "Document.%s: state_route faqat states bilan birga e'lon qilinadi", doc)
		return nil
	}
	known := func(path, s string) bool {
		if slices.Contains(states, s) {
			return true
		}
		el.addf(path, "Document.%s: state_route: %q bosqichi states ro'yxatida yo'q (mumkin: %s)", doc, s, strings.Join(states, ", "))
		return false
	}
	r := &StateRoute{Enforce: StateEnforceWarn, DeadlineDays: map[string]int{}}
	switch raw.Enforce {
	case "", StateEnforceWarn:
	case StateEnforceStrict:
		r.Enforce = StateEnforceStrict
	default:
		el.addf("state_route.enforce", "Document.%s: state_route.enforce %q noma'lum (warn yoki strict)", doc, raw.Enforce)
	}
	if len(raw.Transitions) == 0 {
		el.addf("state_route.transitions", "Document.%s: state_route.transitions bo'sh - hech bir o'tish e'lon qilinmagan", doc)
	}
	seen := map[string]bool{}
	for i, rt := range raw.Transitions {
		p := fmt.Sprintf("state_route.transitions[%d]", i)
		if rt.From == "" {
			el.addf(p+".from", "Document.%s: %s.from bo'sh", doc, p)
			continue
		}
		if !known(p+".from", rt.From) {
			continue
		}
		if len(rt.To) == 0 {
			el.addf(p+".to", "Document.%s: %s.to bo'sh", doc, p)
		}
		t := StateTransition{From: rt.From}
		for _, to := range rt.To {
			if !known(p+".to", to) {
				continue
			}
			switch {
			case to == rt.From:
				el.addf(p+".to", "Document.%s: %s: %q bosqichidan o'ziga o'tish e'lon qilinmaydi", doc, p, to)
			case seen[rt.From+"\x00"+to]:
				el.addf(p+".to", "Document.%s: %s: %s -> %s o'tishi takrorlangan", doc, p, rt.From, to)
			default:
				seen[rt.From+"\x00"+to] = true
				t.To = append(t.To, to)
			}
		}
		for _, role := range rt.Roles {
			if role = strings.TrimSpace(role); role != "" && !slices.Contains(t.Roles, role) {
				t.Roles = append(t.Roles, role)
			}
		}
		r.Transitions = append(r.Transitions, t)
	}
	for _, s := range sortedKeys(raw.DeadlineDays) {
		if !known("state_route.deadline_days", s) {
			continue
		}
		d := raw.DeadlineDays[s]
		if d <= 0 || d > 3650 {
			el.addf("state_route.deadline_days", "Document.%s: state_route.deadline_days[%s] = %d (1..3650 kun)", doc, s, d)
			continue
		}
		r.DeadlineDays[s] = d
	}
	return r
}

// linkStateRoutes — o'tishlardagi rollar sxemada borligi (Link bosqichi; rollar ham shu sxemada e'lon qilinadi).
func linkStateRoutes(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.Documents) {
		r := reg.Documents[name].StateRoute
		if r == nil {
			continue
		}
		fel := el.withFile(fileOf["Document."+name])
		for i, t := range r.Transitions {
			for _, role := range t.Roles {
				if strings.EqualFold(role, AdminRole) {
					fel.addf(fmt.Sprintf("state_route.transitions[%d].roles", i), "Document.%s: %q roli ko'rsatilmaydi - administrator har doim o'tkaza oladi", name, role)
					continue
				}
				if _, ok := reg.Roles[role]; !ok {
					fel.addf(fmt.Sprintf("state_route.transitions[%d].roles", i), "Document.%s: state_route: %q roli sxemada yo'q", name, role)
				}
			}
		}
	}
}
