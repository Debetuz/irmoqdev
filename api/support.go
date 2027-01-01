package api

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"sync"
	"time"

	"github.com/Debetuz/irmoqdev/version"
)

// Xato haqida xabar berish (B47, 2026-12-01; OneBase `internal/bugreport` namunasi, 1C "Сообщить об ошибке").
//
// Har bir xato javobi qisqa kod oladi (`E-3F7A2C`): u xato matni bilan birga ko'rsatiladi, foydalanuvchi uni
// telefonda aytib berishi yoki hisobot formasida tanlashi mumkin. Kodlar jarayon xotirasida (oxirgi
// incidentLimit ta), server qayta ishga tushsa ro'yxat bo'sh.
//
// GET /api/v1/support/info?incident=E-XXXXXX - hisobot uchun muhit (platforma, konfiguratsiya, OS, baza
// turi), qo'llab-quvvatlash aloqasi (app.yaml `support:`), GitHub issues manzili va kod bo'yicha xato
// tafsiloti. Hisobot matnini UI foydalanuvchi tilida tuzadi.
//
// Dastur O'ZI tarmoqqa hech narsa yubormaydi: na token, na telemetriya. Foydalanuvchi matnni ko'rib,
// tuzatib, o'zi yuboradi (fayl, nusxa yoki GitHub'da o'z akkaunti bilan) - xato matnida korxona
// ma'lumoti bo'lishi mumkin, ommaviy issue'ga jim tushmasligi kerak.

const incidentLimit = 200

// errInternal - so'rovdagi kutilmagan ichki xato (panic): 500 "internal" (B47).
var errInternal = errors.New("ichki xato")

type incident struct {
	Code    string    `json:"code"`
	Time    time.Time `json:"time"`
	Status  int       `json:"status"`
	ErrCode string    `json:"error_code,omitempty"`
	Message string    `json:"message"`
	Detail  string    `json:"detail,omitempty"`
	Stack   string    `json:"stack,omitempty"`
	// Restricted - matnda foydalanuvçi köra olmaydigan nom bor: matn faqat administratorga beriladi (0.58).
	Restricted bool `json:"restricted,omitempty"`
	// Owner - xatoni olgan hisob (principal.accountKey); "" - nomaʼlum (panic, kirişdan oldin) yoki oçiq rejim.
	Owner string `json:"-"`
}

type incidentLog struct {
	mu    sync.Mutex
	items []incident // eng yangisi oxirida
}

var incidents = &incidentLog{}

// incidentCode - "E-" + 6 ta katta hex belgi (3 tasodifiy bayt).
func incidentCode() string {
	var b [3]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("E-%06X", time.Now().UnixNano()&0xFFFFFF)
	}
	return fmt.Sprintf("E-%02X%02X%02X", b[0], b[1], b[2])
}

func (l *incidentLog) add(in incident) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	for {
		in.Code = incidentCode()
		dup := false
		for _, x := range l.items {
			if x.Code == in.Code {
				dup = true
				break
			}
		}
		if !dup {
			break
		}
	}
	in.Time = time.Now().UTC()
	l.items = append(l.items, in)
	if len(l.items) > incidentLimit {
		l.items = append([]incident(nil), l.items[len(l.items)-incidentLimit:]...)
	}
	return in.Code
}

func (l *incidentLog) get(code string) (incident, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := len(l.items) - 1; i >= 0; i-- {
		if l.items[i].Code == code {
			return l.items[i], true
		}
	}
	return incident{}, false
}

// noIncident - kirish oqimining odatiy javoblari: ular xato emas, kod va yozuv kerak emas.
var noIncident = map[string]bool{"confirm_required": true, "auth_required": true, "login_failed": true, "totp_required": true, "rate_limited": true}

// IssuesURL - platforma xatolari uchun GitHub manzili (yangi issue sahifasi).
const IssuesURL = "https://github.com/Debetuz/irmoqdev/issues/new"

func (s *Server) handleSupportInfo(w http.ResponseWriter, r *http.Request) {
	reg := s.reg()
	out := map[string]any{
		"platform":         "IRMOQ",
		"platform_version": version.Version,
		"schema_version":   reg.Version,
		"backend":          s.Backend,
		"os":               runtime.GOOS + "/" + runtime.GOARCH,
		"go":               runtime.Version(),
		"issues_url":       IssuesURL,
		"support":          "",
		"incident":         nil,
	}
	if a := reg.App; a != nil {
		out["support"] = a.Support
		out["app"] = map[string]any{
			"title":   synJSON(a.Synonyms),
			"vendor":  a.Vendor,
			"version": a.Version,
			"edition": synJSON(a.Edition),
		}
	}
	if code := r.URL.Query().Get("incident"); code != "" {
		if in, ok := incidents.get(code); ok {
			p := principalOf(r)
			all := p == nil || p.Admin
			if !all && (in.Restricted || in.Owner == "") {
				in.Message, in.Detail, in.Stack = "", "", ""
			}
			if all || in.Owner == "" || in.Owner == p.accountKey() { // boşqa odamniki bölsa - kod topilmagandek javob
				out["incident"] = in
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}
