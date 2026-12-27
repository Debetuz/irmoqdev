package api

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/Debetuz/irmoqdev/metadata"
)

var errURLText = errors.New("manzilda yoki qidiruvda buzuq belgi bor (UTF-8 emas) - matnni qaytadan yozing")

// urlTextMiddleware - manzil va parametrlardagi buzuq matn (NUL yoki notöğri UTF-8) bazagaça yetmaydi: 400. PostgreSQL bunday
// parametrni xato bilan rad etadi (500 bölib körinardi), SQLite esa jim "topilmadi" deydi. /hs/ (konfiguratsiya HTTP
// servislari) tekşirilmaydi: manzilni skript özi öqiydi.
func urlTextMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			err := checkURLText(r.URL.Path)
			if q, qerr := url.QueryUnescape(r.URL.RawQuery); err == nil && qerr == nil {
				err = checkURLText(q)
			}
			if err != nil {
				writeError(w, err)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func checkURLText(s string) error {
	if !utf8.ValidString(s) {
		return errURLText
	}
	return metadata.CheckText(s)
}
