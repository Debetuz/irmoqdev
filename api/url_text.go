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

var errURLQuery = errors.New("manzildagi parametr notöğri kodlangan (% dan keyingi belgi yoki ajratilmagan ;) - matnni qaytadan yozing")

// urlTextMiddleware - manzil va parametrlardagi buzuq matn (NUL yoki notöğri UTF-8) bazagaça yetmaydi: 400. PostgreSQL bunday
// parametrni xato bilan rad etadi (500 bölib körinardi), SQLite esa jim "topilmadi" deydi. Notöğri kodlangan parametr ham
// 400: Go'ning URL.Query() si uni jim taşlab yuboradi va filtr hisobga olinmagan javob qaytardi. /hs/ (konfiguratsiya HTTP
// servislari) tekşirilmaydi: manzilni skript özi öqiydi.
func urlTextMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			err := checkURLText(r.URL.Path)
			if err == nil {
				err = checkURLQuery(r.URL.RawQuery)
			}
			if err != nil {
				writeError(w, err)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// checkURLQuery - har kalit va qiymat alohida: bittasi buzuq bölsa ham qolgani tekşiruvsiz ötmaydi.
func checkURLQuery(raw string) error {
	q, err := url.ParseQuery(raw)
	if err != nil {
		return errURLQuery
	}
	for k, vals := range q {
		if err := checkURLText(k); err != nil {
			return err
		}
		for _, v := range vals {
			if err := checkURLText(v); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkURLText(s string) error {
	if !utf8.ValidString(s) {
		return errURLText
	}
	return metadata.CheckText(s)
}
