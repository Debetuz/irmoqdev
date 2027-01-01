package launcher

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Debetuz/irmoqdev/internal/webguard"
)

// guard - Launcher faqat öz sahifasidan va şu kompyuterdagi dasturlardan boşqariladi (O142). U baza qöşadi, jarayon işga tuşiradi
// va parol qöyadi, parolsiz holati esa standart: foydalanuvçi kirgan istalgan sayt bularni 127.0.0.1 ga yuborişi mumkin edi.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !webguard.OwnHost(r.Host, s.Addr) {
			writeErr(w, http.StatusForbidden, errors.New("Launcher begona nom orqali oçilmaydi. Manzil satriga http://127.0.0.1 va portni (yoki kompyuterning IP manzilini) yozing"))
			return
		}
		if webguard.Changes(r) && webguard.CrossOrigin(r) {
			writeErr(w, http.StatusForbidden, errors.New("boşqa saytdan kelgan sörov rad etildi"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// secretMask - javobda parol örnida turadi.
const secretMask = "***"

// secret - ulaniş satridagi bitta parol qiymati: satrdagi örni va özi (qöştirnoq va kodlaşlarsiz).
type secret struct {
	from, to int
	value    string
}

// dsnSecrets - satrdagi hamma parollar, böşlari hisobga olinmaydi. Qoidalar lib/pq niki bilan bir xil (ParseURL va parseOpts): u nimani parol
// deb oqisa, şu yaşiriladi. ok=false - satrni tuşunib bölmadi yoki qaysi qismi parol ekani noaniq.
func dsnSecrets(dsn string) (list []secret, ok bool) {
	if l := strings.ToLower(dsn); strings.HasPrefix(l, "postgres://") || strings.HasPrefix(l, "postgresql://") {
		return urlSecrets(dsn)
	}
	return keywordSecrets(dsn)
}

func isPasswordKey(key string) bool { return strings.Contains(strings.ToLower(key), "password") }

func urlSecrets(dsn string) (list []secret, ok bool) {
	u, err := url.Parse(dsn)
	if err != nil || strings.Contains(dsn, "#") { // # dan keyingisi - kodlanmagan parolning davomi bölişi mumkin
		return nil, false
	}
	pos := strings.Index(dsn, "://") + 3
	end := len(dsn)
	if i := strings.IndexAny(dsn[pos:], "/?"); i >= 0 {
		end = pos + i
	}
	if at := strings.LastIndex(dsn[pos:end], "@"); at >= 0 {
		if colon := strings.Index(dsn[pos:pos+at], ":"); colon >= 0 && colon+1 < at {
			v, _ := u.User.Password()
			list = append(list, secret{pos + colon + 1, pos + at, v})
		}
	}
	if head, _, _ := strings.Cut(dsn[end:], "="); strings.Contains(head, "@") { // parolda / yoki ? bor: u yöl bölib körinyapti
		return nil, false
	}
	q := strings.Index(dsn, "?")
	if q < 0 {
		return list, true
	}
	for pos = q + 1; pos <= len(dsn); {
		part, _, _ := strings.Cut(dsn[pos:], "&")
		key, val, _ := strings.Cut(part, "=")
		name, kerr := url.QueryUnescape(key)
		value, verr := url.QueryUnescape(val)
		if kerr != nil || verr != nil || strings.Contains(part, ";") {
			return nil, false
		}
		if isPasswordKey(name) && val != "" {
			list = append(list, secret{pos + len(key) + 1, pos + len(part), value})
		}
		pos += len(part) + 1
	}
	return list, true
}

func keywordSecrets(dsn string) (list []secret, ok bool) {
	pos := 0
	next := func() (r rune, size int) { return utf8.DecodeRuneInString(dsn[pos:]) } // size 0 - satr tugadi
	spaces := func() {
		for r, n := next(); n > 0 && unicode.IsSpace(r); r, n = next() {
			pos += n
		}
	}
	for {
		if spaces(); pos == len(dsn) {
			return list, true
		}
		start := pos
		for r, n := next(); n > 0 && r != '=' && !unicode.IsSpace(r); r, n = next() {
			pos += n
		}
		key := dsn[start:pos]
		if spaces(); pos == len(dsn) || dsn[pos] != '=' {
			return nil, false
		}
		pos++
		spaces()
		start = pos
		quoted := strings.HasPrefix(dsn[pos:], "'")
		if quoted {
			pos++
		}
		var value []rune
		for {
			r, n := next()
			if n == 0 && quoted {
				return nil, false
			}
			if n == 0 || !quoted && unicode.IsSpace(r) {
				break
			}
			pos += n
			if quoted && r == '\'' {
				break
			}
			if r == '\\' {
				if r, n = next(); n == 0 {
					return nil, false
				}
				pos += n
			}
			value = append(value, r)
		}
		if isPasswordKey(key) && len(value) > 0 {
			list = append(list, secret{start, pos, string(value)})
		}
	}
}

// public - brauzerga beriladigan yozuv: PostgreSQL ulaniş satridagi parol yaşirilgan, tuşunarsiz satr esa butunlay. SQLite'da db -
// fayl yöli, özgarmaydi.
func (b Base) public() Base {
	if b.Backend != "postgres" {
		return b
	}
	list, ok := dsnSecrets(b.DB)
	if !ok {
		b.DB = secretMask
		return b
	}
	for i := len(list) - 1; i >= 0; i-- {
		b.DB = b.DB[:list[i].from] + secretMask + b.DB[list[i].to:]
	}
	return b
}

var errMaskedPassword = errors.New("ulaniş satri özgardi: parolni " + secretMask + " örniga qaytadan yozing")

// keepPassword - forma parolni körmaydi va satrni yaşirilgan holda qaytaradi: satr özgarmagan bölsa saqlangani qoladi. Özgargan
// bölsa parol qaytadan soraladi - aks holda eski parol yangi yozilgan serverga yuborilardi.
func (b *Base) keepPassword(saved Base) error {
	if b.Backend != "postgres" {
		return nil
	}
	if saved.Backend == "postgres" && b.DB == saved.public().DB {
		b.DB = saved.DB
		return nil
	}
	list, _ := dsnSecrets(b.DB)
	if strings.TrimSpace(b.DB) == secretMask || slices.ContainsFunc(list, func(s secret) bool { return s.value == secretMask }) {
		return errMaskedPassword
	}
	return nil
}
