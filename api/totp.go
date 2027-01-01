package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Ikki bosqichli autentifikatsiya — TOTP (RFC 6238, 2026-10-02): 6 raqam, 30 soniya, SHA-1 (Google Authenticator,
// Authy, 2FAS va h.k. bilan mos). Faqat standart kutubxona. Foydalanuvchi o'zi yoqadi (setup -> kod bilan enable);
// yoqilgach login `code` talab qiladi. Bir xil kod qayta ishlatilmaydi (oxirgi ishlatilgan qadam eslab qolinadi).
// Admin `PUT /users/{nom} {"reset_totp": true}` bilan qurilmasi yo'qolgan foydalanuvchini tiklaydi.

const (
	totpPeriod = 30
	totpDigits = 6
	totpSkew   = 1 // ±1 qadam (soat farqi uchun)
)

// totpCode — counter qadami uchun kod.
func totpCode(secret []byte, counter uint64) string {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)
	mac := hmac.New(sha1.New, secret)
	mac.Write(buf[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := (uint32(sum[off]&0x7f) << 24) | (uint32(sum[off+1]) << 16) | (uint32(sum[off+2]) << 8) | uint32(sum[off+3])
	return fmt.Sprintf("%0*d", totpDigits, v%1000000)
}

func decodeTOTPSecret(secretB32 string) ([]byte, error) {
	return base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimSpace(secretB32)))
}

// totpVerify — kod to'g'rimi; to'g'ri bo'lsa mos qadam (replay tekshiruvi uchun).
func totpVerify(secretB32, code string, now time.Time) (step uint64, ok bool) {
	secret, err := decodeTOTPSecret(secretB32)
	if err != nil || len(code) != totpDigits {
		return 0, false
	}
	cur := now.Unix() / totpPeriod
	for d := int64(-totpSkew); d <= totpSkew; d++ {
		st := uint64(cur + d)
		if subtle.ConstantTimeCompare([]byte(totpCode(secret, st)), []byte(code)) == 1 {
			return st, true
		}
	}
	return 0, false
}

func newTOTPSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b), nil
}

// totpUsed — foydalanuvchi bo'yicha oxirgi ishlatilgan qadam (replay himoyasi; xotirada).
type totpUsed struct {
	mu   sync.Mutex
	last map[string]uint64
}

// accept — qadam shu foydalanuvchi uchun yangi bo'lsagina true (va eslab qoladi).
func (t *totpUsed) accept(user string, step uint64) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.last == nil {
		t.last = map[string]uint64{}
	}
	if prev, ok := t.last[user]; ok && step <= prev {
		return false
	}
	t.last[user] = step
	return true
}

// checkTOTP — foydalanuvchi kodini tekshiradi (replay bilan).
func (s *Server) checkTOTP(user, secret, code string) bool {
	step, ok := totpVerify(secret, code, s.loginNow())
	return ok && s.totp.accept(user, step)
}

func otpauthURL(user, secret string) string {
	label := url.PathEscape("IRMOQ:" + user)
	return fmt.Sprintf("otpauth://totp/%s?secret=%s&issuer=IRMOQ&digits=%d&period=%d", label, secret, totpDigits, totpPeriod)
}

// POST /api/v1/auth/totp/setup — yangi (hali yoqilmagan) maxfiy kalit; yoqish — /enable bilan.
func (s *Server) handleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	if p == nil {
		badRequest(w, "autentifikatsiya sozlanmagan")
		return
	}
	authFileMu.Lock()
	defer authFileMu.Unlock()
	cfg, ok := s.loadUsersOr500(w)
	if !ok {
		return
	}
	u := cfg.Users[p.Name]
	if u.TOTPSecret != "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "ikki bosqichli kirish allaqachon yoqilgan", "code": "duplicate"})
		return
	}
	secret, err := newTOTPSecret()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	u.TOTPPending = secret
	cfg.Users[p.Name] = u
	if err := saveAuthConfig(s.authFile(), cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"secret": secret, "otpauth_url": otpauthURL(p.Name, secret)})
}

// POST /api/v1/auth/totp/enable {code} — kod to'g'ri bo'lsa kalit faollashadi.
func (s *Server) handleTOTPEnable(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	if p == nil {
		badRequest(w, "autentifikatsiya sozlanmagan")
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, loginBodyLimit)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "noto'g'ri so'rov tanasi")
		return
	}
	slot, ok := s.beginAccount(w, r, p.Name) // eski parol yoki kodni taxmin qilish ham cheklanadi
	if !ok {
		return
	}
	defer slot.release()
	authFileMu.Lock()
	defer authFileMu.Unlock()
	cfg, ok := s.loadUsersOr500(w)
	if !ok {
		return
	}
	u := cfg.Users[p.Name]
	if u.TOTPPending == "" {
		badRequest(w, "avval /auth/totp/setup chaqiring")
		return
	}
	if !s.checkTOTP(p.Name, u.TOTPPending, req.Code) {
		slot.fail(s.loginNow())
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "kod noto'g'ri", "code": "login_failed"})
		return
	}
	slot.success()
	u.TOTPSecret, u.TOTPPending = u.TOTPPending, ""
	cfg.Users[p.Name] = u
	if err := saveAuthConfig(s.authFile(), cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/v1/auth/totp/disable {password, code} — o'chirish parol VA joriy kodni talab qiladi.
func (s *Server) handleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	if p == nil {
		badRequest(w, "autentifikatsiya sozlanmagan")
		return
	}
	var req struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, loginBodyLimit)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "noto'g'ri so'rov tanasi")
		return
	}
	slot, ok := s.beginAccount(w, r, p.Name) // eski parol yoki kodni taxmin qilish ham cheklanadi
	if !ok {
		return
	}
	defer slot.release()
	authFileMu.Lock()
	defer authFileMu.Unlock()
	cfg, ok := s.loadUsersOr500(w)
	if !ok {
		return
	}
	u := cfg.Users[p.Name]
	if u.TOTPSecret == "" {
		badRequest(w, "ikki bosqichli kirish yoqilmagan")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.Hash), []byte(req.Password)) != nil || !s.checkTOTP(p.Name, u.TOTPSecret, req.Code) {
		slot.fail(s.loginNow())
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "parol yoki kod noto'g'ri", "code": "login_failed"})
		return
	}
	slot.success()
	u.TOTPSecret, u.TOTPPending = "", ""
	cfg.Users[p.Name] = u
	if err := saveAuthConfig(s.authFile(), cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
