package launcher

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/Debetuz/irmoqdev/internal/webguard"
)

// guard - Launcher faqat öz sahifasidan va şu kompyuterdagi dasturlardan boşqariladi (O142). U baza qöşadi, jarayon işga tuşiradi
// va parol qöyadi, parolsiz holati esa standart: foydalanuvçi kirgan istalgan sayt bularni 127.0.0.1 ga yuborişi mumkin edi.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !webguard.OwnHost(r.Host) {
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

var (
	dsnKeyRe  = regexp.MustCompile(`(?i)((?:^|\s)(?:ssl)?password\s*=\s*)(?:'(?:\\.|[^'\\])*'|(?:\\.|[^\s\\])+)`)
	dsnUserRe = regexp.MustCompile(`(?i)^(postgres(?:ql)?://[^:@/?#]*:)[^/?#]*@`) // oxirgi @ gaça: parolda @ bölişi mumkin
	dsnArgRe  = regexp.MustCompile(`(?i)([?&](?:ssl)?password=)[^&#]*`)
)

// public - brauzerga beriladigan yozuv: PostgreSQL ulaniş satridagi parol yaşirilgan. SQLite'da db - fayl yöli, özgarmaydi.
func (b Base) public() Base {
	if b.Backend != "postgres" {
		return b
	}
	if l := strings.ToLower(b.DB); strings.HasPrefix(l, "postgres://") || strings.HasPrefix(l, "postgresql://") {
		b.DB = dsnArgRe.ReplaceAllString(dsnUserRe.ReplaceAllString(b.DB, "${1}"+secretMask+"@"), "${1}"+secretMask)
	} else {
		b.DB = dsnKeyRe.ReplaceAllString(b.DB, "${1}"+secretMask)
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
	if strings.Contains(b.DB, secretMask) && b.public().DB == b.DB {
		return errMaskedPassword
	}
	return nil
}
