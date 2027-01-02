package api

import (
	"net/http"
	"strings"

	"github.com/Debetuz/irmoqdev/internal/selfupdate"
)

// Sörov tanasi çegarasi (2027-01-02): har yöl tanani töliq xotiraga oladi, çegarasiz bitta 100 MB li JSON (parolsiz
// yöllarda ham) serverni xotirasiz qoldirişi mumkin edi. Öz çegarasi kiçikroq yöllar uni özi qöyadi; bu yerda umumiy
// yuqori çegara va undan kattasi kerak bölgan yöllar.
const (
	bodyLimit       = 16 << 20
	bodyLimitImport = 64 << 20 // jadval qatorlari JSON'da: 10 MB li xlsx bir neça baravar kattalaşadi
)

func bodyLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil && r.Body != http.NoBody {
			r.Body = http.MaxBytesReader(w, r.Body, bodyLimitFor(r.URL.Path))
		}
		next.ServeHTTP(w, r)
	})
}

// bodyLimitFor - yöl böyiça çegara. Öz çegarasi bor yöllarda zaxira bilan: xato matnini şu yölning özi yozadi.
func bodyLimitFor(path string) int64 {
	rest, ok := strings.CutPrefix(path, "/api/v1/")
	if !ok {
		return bodyLimit
	}
	switch {
	case rest == "update/upload": // yangilaş fayli - butun dastur, 50 MB dan katta (O201)
		return selfupdate.MaxUpload + 1<<20
	case strings.HasPrefix(rest, "exchange/"):
		return exchangeBodyLimit + 1<<20
	case strings.HasPrefix(rest, "configurator/"):
		return layerArchiveMax + 2<<20
	case strings.HasSuffix(rest, "/attachments"):
		return maxAttachmentSize + 2<<20
	case strings.HasSuffix(rest, "/import"), strings.HasSuffix(rest, "/import-rows"):
		return bodyLimitImport
	}
	return bodyLimit
}
